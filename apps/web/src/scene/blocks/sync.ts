import type { BlockPos, BlockRules, BlockSummary, BlockWorld, Entity, Epoch, PlantKey, WorldEvent, WorldId } from "@symbios/contracts";
import { ObserverBlocksError, type BlocksExpectation } from "../../observer.ts";
import type { ConnectionInfo, EventBaselineReason, StreamListener } from "../stream/driver.ts";
import { PlantBatch } from "./plant-batch.ts";
import { joinedChange } from "./events.ts";
import type { WorldStore } from "../stream/world-store.ts";
import { measure } from "../timing.ts";
import { BlockStore, type AppliedChange, type BlockChange, type CellBody } from "./store.ts";

/** The block download the sync needs; ObserverClient provides it. */
export interface BlockSource {
  blocks(worldId: WorldId, expect?: BlocksExpectation): Promise<BlockWorld>;
}

/** The stream the sync follows; StreamDriver provides it. */
export interface BlockStream {
  addListener(listener: StreamListener): () => void;
  readonly info: Readonly<ConnectionInfo>;
  readonly store?: WorldStore;
}

/**
 * What the block mirror can show.
 * - loading: no verified store for the stream's epoch yet.
 * - live: the published store is verified and follows durable events.
 * - resyncing: drift or an event-history break; publication is paused while one full download
 *   runs. The last verified store stays drawn.
 * - stale: a download or its verification failed; retrying after a delay, or given up.
 * - fatal: the stream is fatal, or the download is for another world. No retry.
 */
export type BlockSyncState = "loading" | "live" | "resyncing" | "stale" | "fatal";

export interface BlockSyncStatus {
  readonly state: BlockSyncState;
  readonly detail: string;
  /** The epoch the stream holds. */
  readonly epoch: Epoch | undefined;
  /** Last event, of any kind, the published store reflects; undefined while not live. */
  readonly eventCursor: number | undefined;
  /** Seq of the last block or water change in the published store, when known. */
  readonly blockRevision: number | undefined;
  /** Failed attempts of the current recovery. */
  readonly attempts: number;
  /** Full downloads started. */
  readonly downloads: number;
}

/**
 * A verified store handed to the scene. Rebuild only what is listed.
 * - baseline: the first store of an epoch. Every chunk and body is listed; replace everything.
 * - edit: one durable change verified by its chunk stamps, or a complete plant batch plus
 *   subsequent edits through its matching summary. Joined edits use whole-chunk diffs.
 * - reload: a full download that replaced the previous store of the same epoch, diffed by chunk
 *   fingerprint, by body and by cleared scenery.
 */
export interface BlockPublication {
  readonly kind: "baseline" | "edit" | "reload";
  readonly store: BlockStore;
  /** The store this one replaces, if any (from another epoch for a baseline). */
  readonly previous: BlockStore | undefined;
  /** Chunk indices to rebuild, ascending. */
  readonly changedChunks: readonly number[];
  /** Water body IDs to rebuild or remove, ascending. */
  readonly changedBodies: readonly string[];
  /** For an edit, the positions it wrote; undefined when whole chunks were replaced. */
  readonly changedCells: readonly BlockPos[] | undefined;
  /**
   * For an edit, the cells it made liquid, each with the body its write named, in write order
   * (plan 5, V1): what lets Ground label them without flooding a body. Undefined for a baseline
   * or a reload.
   */
  readonly cellBodies: readonly CellBody[] | undefined;
  /**
   * Scenery IDs to show or hide, ascending: for a baseline every cleared prop, for an edit or a
   * reload the props whose `cleared` flipped. Read the state from `store.isCleared`.
   */
  readonly changedScenery: readonly string[];
  /** Added, changed and retired owners. A baseline replaces the entire layer. */
  readonly changedPlants?: readonly PlantKey[];
  /**
   * Chunks, ascending, whose top faces take another snow tint (W2.1): every layer of the chunk
   * column of each patch whose level changed. Their cells and fingerprints may be the same.
   * Absent means none; a baseline already lists every chunk.
   */
  readonly changedSnow?: readonly number[];
}

export interface BlockSyncListener {
  publish?(publication: BlockPublication): void;
  status?(status: BlockSyncStatus): void;
}

/** Bounded recovery: `attempts` downloads, waiting first, 2 x first, ... up to max between them. */
export interface RetryPolicy {
  readonly attempts: number;
  readonly firstDelayMillis: number;
  readonly maxDelayMillis: number;
}

export const DEFAULT_RETRY: RetryPolicy = { attempts: 6, firstDelayMillis: 500, maxDelayMillis: 8000 };

export interface BlockSyncOptions {
  readonly worldId: WorldId;
  readonly rules: BlockRules;
  readonly source: BlockSource;
  /**
   * The block change an event carries, if any: `blocksChangedOf(rules)` (events.ts). Required, so
   * that no sync drops edits for want of a decoder. What it throws makes the event unreadable,
   * which reloads.
   */
  readonly changeOf: (event: WorldEvent) => BlockChange | undefined;
  readonly retry?: RetryPolicy;
  /** Runs `run` after `millis`; returns a cancel function. Defaults to setTimeout. */
  readonly schedule?: (run: () => void, millis: number) => () => void;
  /**
   * Receives what a listener threw. Listener failures never change the sync's state, never stop
   * the other listeners and never escape into the stream driver. Defaults to rethrowing it on a
   * fresh task, so it is reported as an uncaught error.
   */
  readonly onListenerError?: (error: unknown) => void;
  /**
   * Verifies a full download and builds its store. Defaults to BlockStore.load, which verifies a
   * few milliseconds per task so the page keeps drawing; any failure rejects.
   */
  readonly verify?: (world: BlockWorld, rules: BlockRules) => Promise<BlockStore>;
}

/** One recovery: a full download, retried until a candidate matches a summary. */
interface Recovery {
  readonly done: PromiseWithResolvers<void>;
  /** Changes of events delivered after `from`, kept until a candidate is published. */
  from: number;
  /** Hint for coalescing orphaned parts. Only delivered events can advance from. */
  readonly suffixThrough: number;
  readonly buffer: Map<number, BlockChange>;
  /** Cursors inside a completed batch are never valid download boundaries. */
  readonly prefixes: Set<number>;
  cancelTimer: (() => void) | undefined;
  /** A download request of the current generation is outstanding (not its verification). */
  downloading: boolean;
}

interface Summary {
  readonly eventCursor: number;
  readonly blocks: BlockSummary;
  readonly plants: ReadonlyMap<string, Entity> | undefined;
}

const message = (e: unknown): string => (e instanceof Error ? e.message : String(e));

const defaultSchedule = (run: () => void, millis: number): (() => void) => {
  const id = setTimeout(run, millis);
  return () => clearTimeout(id);
};

const rethrowLater = (error: unknown): void => {
  setTimeout(() => {
    throw error;
  }, 0);
};

/**
 * Keeps a verified block mirror in step with the stream (spec section 9, ADR 0005, ADR 0012).
 *
 * Cursors are kept apart: the stream's last contiguous event of any kind (`#stream`), the events
 * the mirror reflects (`#cursor`), and the mirror's last block change (`#blockRevision`, unknown
 * after a download until a summary vouches for it). The entity projection and history keep their
 * own cursors in the driver; only this mirror skips events a download already holds.
 *
 * A summary (E, revision R, fingerprint F) says the true block state is F for every event cursor
 * in [R, E]. It is compared when the mirror's cursor lies in that range, held while the mirror is
 * below R, and dropped when the mirror is past E. Any mismatch, of a summary or of an edit's
 * chunk stamps, leads to the one recovery path: reload().
 */
export class BlockSync {
  readonly #worldId: WorldId;
  readonly #rules: BlockRules;
  readonly #source: BlockSource;
  readonly #changeOf: (event: WorldEvent) => BlockChange | undefined;
  readonly #retry: RetryPolicy;
  readonly #schedule: (run: () => void, millis: number) => () => void;
  readonly #onListenerError: (error: unknown) => void;
  readonly #verify: (world: BlockWorld, rules: BlockRules) => Promise<BlockStore>;
  readonly #listeners: BlockSyncListener[] = [];

  #epoch: Epoch | undefined;
  /** The stream holds a version-checked snapshot of #epoch. */
  #ready = false;
  #fatal = false;
  /** Request generation: bumped by every request and every invalidation. */
  #gen = 0;
  #stream: number | undefined;

  readonly #batch = new PlantBatch();
  #lastPartWall = 0;
  /** The scene stays on these cursors while we stage a complete diff and later actions. */
  #staged: { cursor: number; revision: number | undefined } | undefined;
  #mirror: BlockStore | undefined;
  #cursor = 0;
  #blockRevision: number | undefined;
  /** #mirror is the published store and follows events. */
  #verified = false;
  /** The candidate matched a summary (only while replaying buffered events). */
  #matched = false;
  #replaying = false;
  #summary: Summary | undefined;
  #world: WorldStore | undefined;
  #matchedPlants: Summary["plants"];

  #recovery: Recovery | undefined;
  #gaveUp = false;
  #attempts = 0;
  #downloads = 0;
  #published: BlockStore | undefined;
  #state: BlockSyncState = "loading";
  #detail = "waiting for the stream";

  constructor(options: BlockSyncOptions) {
    this.#worldId = options.worldId;
    this.#rules = options.rules;
    this.#source = options.source;
    this.#changeOf = options.changeOf;
    this.#retry = options.retry ?? DEFAULT_RETRY;
    this.#schedule = options.schedule ?? defaultSchedule;
    this.#onListenerError = options.onListenerError ?? rethrowLater;
    this.#verify = options.verify ?? ((world, rules) => BlockStore.load(world, rules));
  }

  /** The last verified store; it stays drawn while loading a new epoch or resyncing. */
  get store(): BlockStore | undefined {
    return this.#published;
  }

  get status(): BlockSyncStatus {
    const live = this.#verified && this.#mirror !== undefined;
    return {
      state: this.#state,
      detail: this.#detail,
      epoch: this.#epoch,
      eventCursor: live ? this.#staged?.cursor ?? this.#cursor : undefined,
      blockRevision: live ? (this.#staged ? this.#staged.revision : this.#blockRevision) : undefined,
      attempts: this.#attempts,
      downloads: this.#downloads,
    };
  }

  subscribe(listener: BlockSyncListener): () => void {
    this.#listeners.push(listener);
    return () => {
      const k = this.#listeners.indexOf(listener);
      if (k >= 0) this.#listeners.splice(k, 1);
    };
  }

  /**
   * Follows a stream. Attach before it selects an epoch, so that no event or summary is missed
   * between subscribing and the first download. Returns the detach function.
   */
  attach(stream: BlockStream): () => void {
    if (stream.info.epoch !== undefined) {
      throw new Error("BlockSync.attach: attach before the stream selects an epoch, so no event or summary is missed");
    }
    this.#world = stream.store;
    this.#world?.stagePlants();
    return stream.addListener({
      epoch: (epoch) => this.#onEpoch(epoch),
      hello: () => this.#onHello(),
      eventBaseline: (cursor, reason) => this.#onBaseline(cursor, reason),
      snapshot: (s) => this.#onSnapshot(s.epoch),
      event: (e, wall) => {
        if (e.payload.type === "blocks_changed" && e.payload.plants) this.#lastPartWall = wall;
        this.#onEvent(e);
      },
      checkTimeout: (wall, threshold) => {
        if ((this.#batch.pending || this.#staged) && wall - this.#lastPartWall > threshold) this.#breakBatch();
      },
      blockSummary: (epoch, cursor, blocks) => this.observeSummary(epoch, cursor, blocks),
      connection: (info) => {
        if (info.phase === "fatal") this.#die(info.detail);
        if (info.phase === "stale" || info.phase === "disconnected" || info.phase === "resyncing") this.#breakBatch();
      },
    });
  }

  /** Consumes an accepted snapshot or heartbeat summary of `epoch`. */
  observeSummary(epoch: Epoch, eventCursor: number, blocks: BlockSummary): void {
    if (this.#fatal) return;
    if (this.#epoch === undefined) this.#onEpoch(epoch);
    if (epoch !== this.#epoch) return;
    this.#ready = true;
    this.#stream ??= eventCursor;
    if (this.#summary === undefined || eventCursor >= this.#summary.eventCursor) {
      this.#summary = { eventCursor, plants: this.#world?.plantProjection(), blocks: { revision: blocks.revision, fingerprint: blocks.fingerprint } };
    }
    this.#ensure();
    this.#check();
  }

  /**
   * The only recovery path: one full download for the current epoch, verified, caught up with the
   * buffered events after its cursor and published once a summary agrees. Calls while a recovery
   * runs join it. Resolves when it ends (published, given up or superseded); never rejects.
   */
  reload(): Promise<void> {
    if (this.#recovery !== undefined) return this.#recovery.done.promise;
    if (this.#fatal || !this.#ready || this.#stream === undefined) return Promise.resolve();
    this.#begin(this.#stream, "reload requested");
    return this.#recovery!.done.promise;
  }

  // ---- stream inputs ----

  #onEpoch(epoch: Epoch): void {
    if (epoch === this.#epoch) return;
    this.#batch.reset();
    this.#epoch = epoch;
    this.#ready = false;
    this.#gaveUp = false;
    this.#attempts = 0;
    this.#summary = undefined;
    this.#end();
    this.#dropMirror();
    this.#gen++;
    if (!this.#fatal) this.#setState("loading", `epoch ${epoch}: waiting for its snapshot`);
  }

  #breakBatch(): boolean {
    if (this.#fatal) return false;
    if (!this.#batch.pending && !this.#staged) {
      const r = this.#recovery;
      if (!r || ![...r.buffer.values()].some(change => change.plants)) return false;
    }
    this.#summary = undefined;
    this.#begin(this.#stream!, "interrupted plant batch", true, this.#batch.lastSeq);
    return true;
  }

  #onHello(): void {
    if (this.#fatal || this.#breakBatch()) return;
    // A reconnection is a fresh chance for a recovery that gave up.
    if (this.#gaveUp) {
      this.#gaveUp = false;
      this.#ensure();
      return;
    }
    // A download still outstanding may hang with the connection that was replaced (it times out,
    // but only after a long wait): ask again. The new generation drops the old request's reply. A
    // recovery waiting for its backoff timer, or verifying, is left to it.
    if (this.#recovery?.downloading === true) this.#request();
  }

  #onBaseline(cursor: number, reason: EventBaselineReason): void {
    this.#stream = cursor;
    if (reason === "start") return;
    // A new log's cursors are not comparable with the old one's: forget its summary. A skipped
    // gap is the same log, so its summary stays valid.
    if (reason === "reset") this.#summary = undefined;
    // Events between the old cursor and this one never reach the mirror: it cannot follow them.
    if (this.#ready && !this.#fatal) this.#begin(cursor, `event history restarted at ${cursor} (${reason})`, true);
  }

  #onSnapshot(epoch: Epoch): void {
    if (this.#fatal) return;
    if (epoch !== this.#epoch) this.#onEpoch(epoch);
    this.#ready = true;
    this.#ensure();
  }

  #onEvent(e: WorldEvent): void {
    if (this.#fatal || this.#stream === undefined || e.seq <= this.#stream) return;
    if (e.seq !== this.#stream + 1) {
      // A break the stream did not announce: the events in between are lost to the mirror.
      const missing = `events ${this.#stream + 1}..${e.seq - 1} were never delivered`;
      this.#stream = e.seq - 1;
      if (this.#ready) this.#begin(this.#stream, missing, true);
    }
    this.#stream = e.seq;
    // A verified download may already include the backfill, even starting mid-diff.
    if ((this.#mirror && e.seq <= this.#cursor) || (this.#recovery && e.seq <= this.#recovery.from)) return;
    let change: BlockChange | undefined;
    try {
      if (e.worldId !== this.#worldId) throw Error("wrong world");
      const events = this.#batch.push(e);
      if (!events) {
        this.#recovery?.prefixes.add(e.seq);
        return;
      }
      change = joinedChange(events, this.#changeOf);
      if (this.#mirror && events[0]!.seq === this.#cursor + 1) this.#advance(e.seq, change);
    } catch (err) {
      // Unreadable: no candidate can apply it, so the next download must already hold it.
      // One reload covers the entire orphaned suffix, including frames still in transit.
      const edits = e.payload.type === "blocks_changed" && e.payload.plants;
      const through = edits && edits.part > 0 && edits.part < edits.parts && edits.parts <= 1024
        ? e.seq + edits.parts - edits.part - 1 : e.seq;
      const r = this.#recovery;
      if (r && !this.#mirror && edits && edits.part > 0 && e.seq === r.from + 1 && e.seq <= r.suffixThrough) {
        r.from = e.seq;
        this.#batch.reset();
        return;
      }
      if (this.#ready) this.#begin(e.seq, `event ${e.seq}: unreadable block change: ${message(err)}`, true, through);
      return;
    }
    const r = this.#recovery;
    if (r !== undefined && change !== undefined && e.seq > r.from) r.buffer.set(e.seq, change);
    this.#check();
  }

  // ---- the mirror ----

  /** Moves the mirror over event `seq`. A failed change leaves the mirror as it was, then recovers. */
  #advance(seq: number, change: BlockChange | undefined): void {
    if (change === undefined) {
      this.#cursor = seq;
      return;
    }
    let applied: AppliedChange;
    try {
      applied = this.#mirror!.applyChange(change, seq);
    } catch (err) {
      const detail = `event ${seq}: ${message(err)}`;
      if (this.#verified) this.#begin(change.plants ? seq : seq - 1, detail);
      else this.#fail(detail);
      return;
    }
    if (change.plants) {
      this.#staged ??= { cursor: this.#cursor, revision: this.#blockRevision };
    }
    // A match earlier in the replay buffer cannot vouch for a later staged edit.
    if (this.#staged) this.#matched = false;
    const previous = this.#mirror;
    this.#mirror = applied.store;
    this.#cursor = seq;
    // Every block change moves the summary's revision, a snow_cover_changed included: the world
    // fingerprint hashes snow cover.
    this.#blockRevision = seq;
    if (this.#verified && !this.#staged) {
      this.#published = applied.store;
      this.#publish({
        kind: "edit",
        store: applied.store,
        previous,
        changedChunks: applied.changedChunks,
        changedBodies: applied.changedBodies,
        changedCells: applied.changedCells,
        cellBodies: applied.cellBodies,
        changedScenery: applied.changedScenery,
        changedSnow: applied.changedSnow,
      });
    }
  }

  /** Compares, holds or drops the pending summary against the mirror. */
  #check(): void {
    const s = this.#summary;
    const m = this.#mirror;
    if (s === undefined || m === undefined) return;
    if (s.blocks.revision > this.#cursor) return; // hold: the mirror has not reached its change
    if (s.eventCursor < this.#cursor) {
      this.#summary = undefined; // it describes an older state than the mirror's
      return;
    }
    if (this.#staged && s.eventCursor > this.#cursor) return;
    // The world hash runs here only, and once per store: BlockStore caches it.
    const mismatch = this.#staged && this.#blockRevision !== s.blocks.revision ? "block revision mismatch"
      : m.fingerprint !== s.blocks.fingerprint ? `world fingerprint ${m.fingerprint} differs from the summary's ${s.blocks.fingerprint}`
      : this.#namedMismatch(m, s.plants);
    if (!mismatch) {
      this.#summary = undefined;
      this.#blockRevision = s.blocks.revision;
      this.#matchedPlants = s.plants;
      if (!this.#verified || this.#staged) {
        this.#matched = true;
        if (!this.#replaying) this.#publishCandidate();
      } else {
        if (this.#matchedPlants) this.#world!.publishPlants(this.#matchedPlants);
        this.#matchedPlants = undefined;
      }
      return;
    }
    // Kept for the next candidate: it is the authority's statement to compare against.
    const detail = `${mismatch} (block revision ${s.blocks.revision}, event ${s.eventCursor})`;
    if (this.#verified) this.#begin(this.#stream ?? this.#cursor, detail);
    else this.#fail(detail);
  }

  #namedMismatch(store: BlockStore, projection: Summary["plants"]): string | undefined {
    if (!projection) return;
    // Entity keys form the leading run in canonical owner order.
    for (const p of store.plants) {
      if (!p.ownerId.startsWith("ent_")) break;
      const e = projection.get(p.ownerId);
      if (e?.growth?.stage !== p.stage || e.assetId !== p.assetId) return "named plant mismatch " + p.ownerId;
    }
    for (const id of projection.keys()) {
      if (this.#published?.plant(id) && !store.plant(id)) return "retired plant still visible " + id;
    }
  }

  #dropMirror(): void {
    this.#staged = undefined;
    this.#matchedPlants = undefined;
    this.#mirror = undefined;
    this.#verified = false;
    this.#matched = false;
    this.#blockRevision = undefined;
  }

  // ---- recovery ----

  /** Starts loading when the stream holds a snapshot and nothing else is running. */
  #ensure(): void {
    if (this.#fatal || !this.#ready || this.#gaveUp || this.#mirror !== undefined || this.#recovery !== undefined) return;
    if (this.#stream === undefined) return;
    this.#begin(this.#stream, "downloading blocks");
  }

  /**
   * Starts a recovery whose download must reflect at least event `from`. A recovery already
   * running absorbs the request, unless `restart` says its download can no longer be used.
   */
  #begin(from: number, detail: string, restart = false, suffixThrough = from): void {
    if (this.#recovery !== undefined && !restart) return;
    this.#end();
    this.#dropMirror();
    this.#gaveUp = false;
    this.#attempts = 0;
    this.#gen++;
    this.#batch.reset();
    this.#recovery = { suffixThrough, prefixes: new Set(), done: Promise.withResolvers<void>(), from, buffer: new Map(), cancelTimer: undefined, downloading: false };
    const resync = this.#published !== undefined && this.#published.epoch === this.#epoch;
    this.#setState(resync ? "resyncing" : "loading", detail);
    this.#request();
  }

  /** Ends the running recovery, if any: cancels its timer and resolves its promise. */
  #end(): void {
    const r = this.#recovery;
    if (r === undefined) return;
    r.cancelTimer?.();
    this.#recovery = undefined;
    r.done.resolve();
  }

  #request(): void {
    const r = this.#recovery!;
    const gen = ++this.#gen;
    const epoch = this.#epoch!;
    this.#downloads++;
    r.downloading = true;
    const start = performance.now();
    let reply: Promise<BlockWorld>;
    try {
      reply = this.#source.blocks(this.#worldId, { epoch });
    } catch (err) {
      reply = Promise.reject(err);
    }
    // Only this generation's reply ends the outstanding request; an older one is dropped below.
    const settled = () => {
      if (gen === this.#gen) r.downloading = false;
    };
    reply.then(
      (world) => {
        settled();
        measure("blocks download", start);
        this.#onDownload(gen, r, world);
      },
      (err: unknown) => {
        settled();
        this.#onDownloadError(gen, r, err);
      },
    );
  }

  #onDownload(gen: number, r: Recovery, world: BlockWorld): void {
    if (gen !== this.#gen || r !== this.#recovery) return; // expired: another epoch or request
    const start = performance.now();
    let verified: Promise<BlockStore>;
    try {
      if (world.worldId !== this.#worldId) throw new ObserverBlocksError("world", `block download is for ${world.worldId}, expected ${this.#worldId}`);
      if (world.epoch !== this.#epoch) throw new ObserverBlocksError("epoch", `block download is from epoch ${world.epoch}, the stream holds ${this.#epoch}`);
      verified = this.#verify(world, this.#rules);
    } catch (err) {
      this.#onDownloadError(gen, r, err);
      return;
    }
    // Events and summaries that arrive meanwhile are buffered by the recovery, as during the download.
    verified.then(
      (store) => {
        measure("block store", start);
        this.#onVerified(gen, r, store);
      },
      (err: unknown) => this.#onDownloadError(gen, r, err),
    );
  }

  #onVerified(gen: number, r: Recovery, store: BlockStore): void {
    if (gen !== this.#gen || r !== this.#recovery) return; // expired while it was verified
    if (r.prefixes.has(store.eventCursor)) {
      this.#fail("block download ends inside a plant batch");
      return;
    }
    if (store.eventCursor < r.from) {
      this.#fail(`block download at event ${store.eventCursor} is older than delivered event ${r.from}`);
      return;
    }
    // A download ahead of the delivered prefix must still match a summary.
    // Its cursor may be below a corrupt part count's predicted final seq.
    if (this.#batch.pending && store.eventCursor >= this.#batch.firstSeq!) this.#batch.reset();
    this.#mirror = store;
    this.#cursor = store.eventCursor;
    this.#verified = false;
    this.#matched = false;
    this.#blockRevision = undefined;
    // Catch up: skip buffered events the download holds, apply the later ones in seq order, and
    // compare with the pending summary at every step. Publish once, at the end.
    this.#replaying = true;
    try {
      this.#check();
      const through = this.#batch.pending ? this.#batch.firstSeq! - 1 : this.#stream ?? this.#cursor;
      for (let seq = this.#cursor + 1; seq <= through && this.#mirror !== undefined; seq++) {
        this.#advance(seq, r.buffer.get(seq));
        this.#check();
      }
    } finally {
      this.#replaying = false;
    }
    if (this.#mirror !== undefined && this.#matched) this.#publishCandidate();
  }

  #onDownloadError(gen: number, r: Recovery, err: unknown): void {
    if (gen !== this.#gen || r !== this.#recovery) return;
    if (err instanceof ObserverBlocksError && err.reason === "world") {
      this.#die(err.message);
      return;
    }
    this.#fail(`block download failed: ${message(err)}`);
  }

  /** One attempt of the running recovery failed: drop the candidate, then retry or give up. */
  #fail(detail: string): void {
    const r = this.#recovery;
    this.#dropMirror();
    if (r === undefined) return;
    this.#attempts++;
    if (this.#attempts >= this.#retry.attempts) {
      this.#end();
      this.#gaveUp = true;
      this.#setState("stale", `${detail}; gave up after ${this.#attempts} attempts`);
      return;
    }
    const delay = Math.min(this.#retry.maxDelayMillis, this.#retry.firstDelayMillis * 2 ** (this.#attempts - 1));
    this.#setState("stale", `${detail}; attempt ${this.#attempts + 1} of ${this.#retry.attempts} in ${delay} ms`);
    r.cancelTimer = this.#schedule(() => {
      r.cancelTimer = undefined;
      if (r === this.#recovery && !this.#fatal) this.#request();
    }, delay);
  }

  #publishCandidate(): void {
    const store = this.#mirror!;
    const previous = this.#published;
    let changedChunks: number[] | undefined;
    let changedBodies: string[] = [];
    let changedScenery: string[] = [];
    let changedSnow: number[] = [];
    if (previous !== undefined && previous.epoch === store.epoch) {
      try {
        changedChunks = previous.changedChunks(store);
        changedSnow = previous.changedSnow(store);
        changedBodies = previous.changedBodies(store);
        changedScenery = previous.changedScenery(store);
      } catch {
        changedChunks = undefined; // another volume: replace everything
      }
    }
    const kind = changedChunks === undefined ? "baseline" : this.#verified ? "edit" : "reload";
    const changedPlants = kind === "baseline" ? store.plants.map(p => p.ownerId) : previous!.changedPlants(store);
    if (changedChunks === undefined) {
      changedChunks = Array.from({ length: store.chunkCount }, (_, i) => i);
      const ids = new Set([...(previous?.water ?? []), ...store.water].map((b) => b.id));
      changedBodies = [...ids].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
      changedScenery = store.clearedScenery();
    }
    this.#staged = undefined;
    if (this.#matchedPlants) this.#world!.publishPlants(this.#matchedPlants);
    this.#matchedPlants = undefined;
    this.#published = store;
    this.#verified = true;
    this.#matched = false;
    this.#attempts = 0;
    this.#end();
    // State first: a listener that reads the status, or fails, sees the sync live.
    this.#setState("live", `${kind} verified at event ${this.#cursor}`);
    this.#publish({ kind, store, previous, changedChunks, changedBodies, changedCells: undefined, cellBodies: undefined, changedScenery, changedPlants, changedSnow });
  }

  #die(detail: string): void {
    if (this.#fatal) return;
    this.#fatal = true;
    this.#end();
    this.#batch.reset();
    this.#dropMirror();
    this.#gen++;
    this.#setState("fatal", detail);
  }

  // ---- output ----

  #publish(p: BlockPublication): void {
    for (const l of [...this.#listeners]) this.#call(() => l.publish?.(p));
  }

  #setState(state: BlockSyncState, detail: string): void {
    if (state === this.#state && detail === this.#detail) return;
    this.#state = state;
    this.#detail = detail;
    const status = this.status;
    for (const l of [...this.#listeners]) this.#call(() => l.status?.(status));
  }

  /** Runs one listener call; what it throws goes to onListenerError, never into the sync. */
  #call(run: () => void): void {
    try {
      run();
    } catch (error) {
      try {
        this.#onListenerError(error);
      } catch {
        // A failing error handler must not break the sync either.
      }
    }
  }
}
