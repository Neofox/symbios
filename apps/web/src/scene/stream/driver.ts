import {
  type BlockSummary,
  type EntityDelta,
  type Epoch,
  type ResyncReason,
  type StreamAction,
  type StreamMessage,
  StreamTracker,
  type WorldEvent,
  type WorldSnapshot,
} from "@symbios/contracts";
import { ObserverHttpError } from "../../observer.ts";
import { WorldStore } from "./world-store.ts";

const MAX_RECENT_DECISIONS = 128;

/**
 * Connection phases shown to the observer.
 * - connecting: no usable snapshot yet.
 * - live: snapshot held, messages arriving.
 * - resyncing: local transient state is void; waiting for a fresh snapshot.
 * - stale: no message for longer than the stale threshold; poses hold.
 * - disconnected: transport closed; poses hold until reconnect.
 * - fatal: unrecoverable (e.g. incompatible_version); no auto-reconnect.
 */
export type ConnectionPhase = "connecting" | "live" | "resyncing" | "stale" | "disconnected" | "fatal";

export interface ConnectionInfo {
  phase: ConnectionPhase;
  detail: string;
  epoch: string | undefined;
  revision: number | undefined;
  /** Last contiguous durable sequence delivered to the observer. */
  eventCursor: number;
  lastMessageWallMillis: number;
  resyncCount: number;
  backfillCount: number;
}

/** What the driver needs from a transport (WebSocket in 1D, fixture replay in 0B). */
export interface StreamTransport {
  /** Ask the server for a fresh snapshot (sends ResyncRequest or reconnects). */
  requestResync(reason: ResyncReason): void;
  /** Durable events after `afterSeq`, gapless (GET /events?after=). */
  backfill(afterSeq: number): Promise<WorldEvent[]>;
}

/**
 * Why delivered events (re)start from a cursor.
 * - start: the first baseline.
 * - reset: a new log, after a 409 or a new epoch whose history is shorter (ADR 0005).
 * - gap_skipped: backfill could not close a gap twice; the events between the previous delivered
 *   cursor and this one will never be delivered.
 */
export type EventBaselineReason = "start" | "reset" | "gap_skipped";

export interface StreamListener {
  /**
   * The stream selected another epoch: at hello, or at a first snapshot without one. Transient
   * state of the previous epoch, and anything derived from it, is void. Called before hello.
   */
  epoch?(epoch: Epoch): void;
  /** A (re)connection was established; server clock estimates restart. */
  hello?(wallMillis: number): void;
  /**
   * Delivered events (re)start after `cursor`. Called before the snapshot that sets it. A
   * consumer that follows events across the break cannot trust what it built before it.
   */
  eventBaseline?(cursor: number, reason: EventBaselineReason): void;
  snapshot?(s: WorldSnapshot, wallMillis: number): void;
  delta?(d: EntityDelta, wallMillis: number): void;
  event?(e: WorldEvent, wallMillis: number): void;
  /** Test pending work against the same timeout even when unrelated frames arrive. */
  checkTimeout?(wallMillis: number, thresholdMillis: number): void;
  heartbeat?(simMillis: number, wallMillis: number): void;
  /**
   * A block summary (ADR 0012) of the epoch the driver holds a snapshot for: from every accepted
   * snapshot and every same-epoch heartbeat, including heartbeats that change no projection.
   * `eventCursor` is the message's: the last event the summary reflects.
   */
  blockSummary?(epoch: Epoch, eventCursor: number, blocks: BlockSummary, wallMillis: number): void;
  /** After every received message and backfill, and when `tick` finds the connection stale. */
  connection?(info: ConnectionInfo): void;
}

/**
 * Feeds StreamMessages through the reference StreamTracker (ADR 0005) and
 * applies only what the tracker accepts. Holds the WorldStore projection and
 * fans out to listeners (interpolator, scene, HUD).
 */
export class StreamDriver {
  #tracker: StreamTracker;
  readonly #protocolVersion: string | undefined;
  // The tracker follows the advertised cursor. Listeners follow the last
  // contiguous event, which can lag while HTTP fills a gap.
  #deliveredSeq: number | undefined;
  readonly #pending = new Map<number, WorldEvent>();
  #request: symbol | undefined;
  // Consecutive backfills that failed to close a gap. The second failure
  // gives the gap up: the next snapshot becomes the event baseline.
  #failedBackfills = 0;
  #skipGap = false;
  #announcedEpoch: string | undefined;
  #baselined = false;
  readonly store = new WorldStore();
  readonly #listeners: StreamListener[] = [];
  readonly #transport: StreamTransport;
  #stepMillis = 100;
  #heartbeatMillis = 2000;
  #info: ConnectionInfo = {
    phase: "connecting",
    detail: "waiting for hello",
    epoch: undefined,
    revision: undefined,
    eventCursor: 0,
    lastMessageWallMillis: 0,
    resyncCount: 0,
    backfillCount: 0,
  };
  /** Recent tracker decisions for diagnostics and capture. */
  readonly decisions: { type: StreamMessage["type"]; action: StreamAction["kind"] }[] = [];

  constructor(transport: StreamTransport, protocolVersion?: string) {
    this.#transport = transport;
    this.#protocolVersion = protocolVersion;
    this.#tracker = new StreamTracker(protocolVersion);
  }

  get info(): Readonly<ConnectionInfo> {
    return this.#info;
  }

  addListener(l: StreamListener): () => void {
    this.#listeners.push(l);
    return () => {
      const index = this.#listeners.indexOf(l);
      if (index >= 0) this.#listeners.splice(index, 1);
    };
  }

  /** Query parameters for (re)connecting with resume (ADR 0005 rule 5). */
  resumeParams(): Record<string, string> {
    return this.#tracker.resumeParams();
  }

  receive(msg: StreamMessage, wallMillis: number): StreamAction {
    if (this.#info.phase === "fatal") return { kind: "ignore" };
    if (msg.type === "hello") {
      this.#request = undefined;
      if (msg.epoch !== this.#tracker.epoch) this.#pending.clear();
    }
    const action = this.#tracker.accept(msg);
    const epoch = this.#tracker.epoch;
    if (epoch !== undefined && epoch !== this.#announcedEpoch) {
      this.#announcedEpoch = epoch;
      for (const l of this.#listeners) l.epoch?.(epoch);
    }
    if (this.decisions.length === MAX_RECENT_DECISIONS) this.decisions.shift();
    this.decisions.push({ type: msg.type, action: action.kind });
    this.#info.lastMessageWallMillis = wallMillis;
    if (action.kind === "reset_history") this.#clearHistory();
    switch (action.kind) {
      case "reset_history":
      case "apply":
      case "backfill":
        this.#apply(msg, wallMillis);
        break;
      case "ignore":
        // A live retransmission can close a gap even when the tracker has
        // already seen a higher sequence.
        if (msg.type === "event" && !this.#tracker.awaitingSnapshot) this.#queueEvent(msg.event);
        if (this.#info.phase === "stale" || this.#info.phase === "disconnected") this.#setPhase("live", "messages resumed");
        break;
      case "resync":
        this.#request = undefined;
        this.#info.resyncCount++;
        this.#setPhase("resyncing", action.reason);
        this.#transport.requestResync(action.reason);
        break;
      case "fatal":
        this.#request = undefined;
        this.#setPhase("fatal", `${action.error.code}: ${action.error.message}`);
        break;
    }
    this.#summarize(msg, action, wallMillis);
    if (action.kind !== "fatal" && !this.#tracker.awaitingSnapshot) {
      this.#flush(wallMillis);
      this.#requestMissing();
    }
    this.#syncCursors();
    return action;
  }

  /** Call every frame (or timer) to detect a silent connection. Listeners hear of the change. */
  tick(wallMillis: number): void {
    const p = this.#info.phase;
    if (p !== "live") return;
    const threshold = this.#heartbeatMillis * 2.5;
    if (wallMillis - this.#info.lastMessageWallMillis <= threshold) {
      for (const l of this.#listeners) l.checkTimeout?.(wallMillis, threshold);
      return;
    }
    this.#setPhase("stale", `no message for ${Math.round(threshold)} ms`);
    for (const l of [...this.#listeners]) l.connection?.(this.#info);
  }

  /** Transport closed. Transient state stays drawn but frozen until reconnect. */
  disconnected(reason: string): void {
    if (this.#info.phase === "fatal") return;
    this.#request = undefined;
    this.#setPhase("disconnected", reason);
    this.#syncCursors();
  }

  #apply(msg: StreamMessage, wall: number): void {
    switch (msg.type) {
      case "hello":
        this.#stepMillis = msg.stepMillis;
        this.#heartbeatMillis = msg.heartbeatIntervalMillis;
        for (const l of this.#listeners) l.hello?.(wall);
        if (this.#tracker.awaitingSnapshot) this.#setPhase(this.#info.resyncCount > 0 ? "resyncing" : "connecting", `hello (${msg.resume})`);
        else this.#setPhase("live", "resumed with deltas");
        break;
      case "snapshot": {
        let baseline: EventBaselineReason | undefined;
        if (this.#skipGap) {
          // History could not be filled twice in a row; the snapshot is the authority.
          this.#skipGap = false;
          this.#failedBackfills = 0;
          const before = this.#deliveredSeq;
          this.#deliveredSeq = Math.max(this.#deliveredSeq ?? 0, msg.snapshot.eventCursor);
          if (before !== undefined && this.#deliveredSeq > before) baseline = "gap_skipped";
          for (const seq of this.#pending.keys()) if (seq <= this.#deliveredSeq) this.#pending.delete(seq);
        }
        if (this.#deliveredSeq === undefined) {
          this.#deliveredSeq = msg.snapshot.eventCursor;
          baseline = this.#baselined ? "reset" : "start";
        }
        this.#baselined = true;
        if (baseline !== undefined) for (const l of this.#listeners) l.eventBaseline?.(this.#deliveredSeq, baseline);
        this.store.applySnapshot(msg.snapshot);
        for (const l of this.#listeners) l.snapshot?.(msg.snapshot, wall);
        this.#setPhase("live", `snapshot r${msg.snapshot.revision}`);
        break;
      }
      case "delta":
        this.store.applyDelta(msg.delta);
        for (const l of this.#listeners) l.delta?.(msg.delta, wall);
        if (this.#info.phase !== "live") this.#setPhase("live", "deltas");
        break;
      case "event":
        this.#queueEvent(msg.event);
        break;
      case "heartbeat":
        for (const l of this.#listeners) l.heartbeat?.(msg.tick * this.#stepMillis, wall);
        break;
      case "lifecycle":
      case "error":
        break;
    }
  }

  // Block summaries ride on snapshots and heartbeats. A heartbeat the tracker ignores (equal
  // revision, no new events) still carries a usable summary of the epoch the driver holds.
  #summarize(msg: StreamMessage, action: StreamAction, wall: number): void {
    let epoch: Epoch;
    let cursor: number;
    let blocks: BlockSummary;
    if (msg.type === "snapshot") {
      if (action.kind !== "apply" && action.kind !== "reset_history" && action.kind !== "backfill") return;
      ({ epoch, eventCursor: cursor, blocks } = msg.snapshot);
    } else if (msg.type === "heartbeat") {
      if (action.kind === "resync" || action.kind === "fatal" || this.#tracker.awaitingSnapshot) return;
      if (msg.epoch !== this.#tracker.epoch || msg.revision !== this.#tracker.revision) return;
      ({ epoch, eventCursor: cursor, blocks } = msg);
    } else {
      return;
    }
    for (const l of this.#listeners) l.blockSummary?.(epoch, cursor, blocks, wall);
  }

  /** A private Lab seek opens a new isolated log at a saved checkpoint.
   * Its snapshot establishes a baseline, with no live history to backfill. */
  restartLabHistory(): void {
    this.#tracker = new StreamTracker(this.#protocolVersion);
    this.#clearHistory();
  }

  #clearHistory(): void {
    this.#request = undefined;
    this.#failedBackfills = 0;
    this.#skipGap = false;
    this.#deliveredSeq = undefined;
    this.#pending.clear();
    this.store.recentEvents.length = 0;
  }

  #queueEvent(event: WorldEvent): void {
    if (this.#deliveredSeq !== undefined && event.seq > this.#deliveredSeq) this.#pending.set(event.seq, event);
  }

  #flush(wall: number): void {
    if (this.#deliveredSeq === undefined) return;
    let next: WorldEvent | undefined;
    while ((next = this.#pending.get(this.#deliveredSeq + 1))) {
      this.#pending.delete(next.seq);
      this.#deliveredSeq = next.seq;
      this.store.applyEvent(next);
      for (const l of this.#listeners) l.event?.(next, wall);
    }
  }

  #requestMissing(): void {
    if (this.#request || this.#deliveredSeq === undefined || this.#deliveredSeq >= this.#tracker.eventCursor) return;
    const request = Symbol();
    this.#request = request;
    this.#info.backfillCount++;
    void this.#backfill(request, this.#deliveredSeq, this.#tracker.eventCursor);
  }

  async #backfill(request: symbol, after: number, through: number): Promise<void> {
    let events: WorldEvent[];
    try {
      events = await this.#transport.backfill(after);
    } catch (error) {
      if (this.#request !== request) return;
      this.#request = undefined;
      if (error instanceof ObserverHttpError && error.status === 409) {
        // Sequences now belong to a different log. Its snapshot sets the
        // baseline, just as it does on the very first connection.
        this.#tracker = new StreamTracker(this.#protocolVersion);
        this.#clearHistory();
        this.#resyncHistory("history_conflict");
        return;
      }
      if ((this.#deliveredSeq ?? after) >= through) {
        // Retransmissions already supplied this request's missing events.
        this.#requestMissing();
        return;
      }
      this.#backfillFailed();
      return;
    }
    if (this.#request !== request) return;
    this.#request = undefined;
    // HTTP can be ahead of the stream. Only release events advertised by
    // the snapshot, heartbeat or live messages received so far.
    for (const event of events) {
      if (event.seq > this.#tracker.eventCursor) break;
      this.#queueEvent(event);
    }
    const wall = this.#info.lastMessageWallMillis;
    this.#flush(wall);
    if ((this.#deliveredSeq ?? after) < through) {
      this.#backfillFailed();
      return;
    }
    this.#failedBackfills = 0;
    // A newer gap may have opened after the request was sent.
    this.#requestMissing();
    this.#syncCursors();
  }

  #backfillFailed(): void {
    if (++this.#failedBackfills >= 2) this.#skipGap = true;
    this.#resyncHistory("manual");
  }

  #resyncHistory(reason: ResyncReason): void {
    this.#tracker.invalidate();
    this.#info.resyncCount++;
    this.#setPhase("resyncing", "backfill failed");
    this.#syncCursors();
    this.#transport.requestResync(reason);
  }

  #syncCursors(): void {
    this.#info.epoch = this.#tracker.epoch;
    this.#info.revision = this.#tracker.revision;
    this.#info.eventCursor = this.#deliveredSeq ?? 0;
    for (const l of this.#listeners) l.connection?.(this.#info);
  }

  #setPhase(phase: ConnectionPhase, detail: string): void {
    this.#info.phase = phase;
    this.#info.detail = detail;
  }
}
