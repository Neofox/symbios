import { parse, type BlockRules, type ResyncReason, type StreamMessage, type WorldEvent, type WorldId, type WorldSnapshot } from "@symbios/contracts";
import { ObserverProtocolError } from "../../observer.ts";
import { BlockSync, type BlockSource } from "../blocks/sync.ts";
import { StreamDriver, type StreamTransport } from "./driver.ts";

/** What polling needs from the runtime's HTTP surface; ObserverClient provides it. */
export interface PollSource {
  snapshot(worldId: WorldId): Promise<WorldSnapshot>;
  backfill(worldId: WorldId, after: number): Promise<WorldEvent[]>;
}

export interface HttpPollOptions {
  readonly worldId: WorldId;
  readonly source: PollSource;
  /** Wait between the end of one poll and the start of the next. Default 1000 ms. */
  readonly intervalMillis?: number;
  /** Runs `run` after `millis`; returns a cancel function. Defaults to setTimeout. */
  readonly schedule?: (run: () => void, millis: number) => () => void;
}

export interface PollStatus {
  /** The last poll succeeded. */
  readonly ok: boolean;
  /** Consecutive failed polls. */
  readonly failures: number;
  /** Polls finished, successful or not. */
  readonly polls: number;
  readonly detail: string;
  /** Polling stopped for good (an incompatible protocol). */
  readonly stopped: boolean;
}

/**
 * Go's tick length. The hello needs one, but the driver uses it only to time heartbeats, which a
 * poll never delivers.
 */
const STEP_MILLIS = 100;

const defaultSchedule = (run: () => void, millis: number): (() => void) => {
  const id = setTimeout(run, millis);
  return () => clearTimeout(id);
};

const message = (e: unknown): string => (e instanceof Error ? e.message : String(e));

/**
 * The stream transport of the HTTP-only observer: until the runtime's WebSocket exists, it polls
 * `GET /v1/worlds/{id}/snapshot` and hands each validated snapshot to the StreamDriver, which keeps
 * the tracker's version, deduplication, ordering and backfill rules (ADR 0005).
 *
 * - Polls are serialized: one request at a time. A resync request during a poll runs one more
 *   poll right after it; otherwise the next poll waits `intervalMillis` after the previous ends.
 * - A poll has no hello, so the transport writes one, validated, before the first snapshot of each
 *   epoch, including an HTTP-only runtime restart. The tracker then keeps durable history across
 *   the new epoch unless its snapshot advertises a shorter log.
 * - Missed events are backfilled through the event pages (ObserverClient.backfill).
 * - Every snapshot carries a block summary, so the block sync keeps receiving same-epoch summaries.
 * - An incompatible protocol becomes a fatal stream error and stops polling. Other failures are
 *   reported in `status` and polling goes on; nothing is delivered for them.
 *
 * Messages are collected as polls complete and delivered by `pump`, like ReplayTransport.
 */
export class HttpPollTransport implements StreamTransport {
  readonly #worldId: WorldId;
  readonly #source: PollSource;
  readonly #interval: number;
  readonly #schedule: (run: () => void, millis: number) => () => void;
  readonly #outbox: StreamMessage[] = [];
  readonly #listeners: ((ok: boolean) => void)[] = [];
  #epoch: string | undefined;
  #inflight: Promise<void> | undefined;
  #again = false;
  #cancelTimer: (() => void) | undefined;
  #running = false;
  #status: PollStatus = { ok: false, failures: 0, polls: 0, detail: "not started", stopped: false };

  constructor(o: HttpPollOptions) {
    this.#worldId = o.worldId;
    this.#source = o.source;
    this.#interval = o.intervalMillis ?? 1000;
    this.#schedule = o.schedule ?? defaultSchedule;
  }

  get status(): PollStatus {
    return this.#status;
  }

  /** Called after every poll with whether it succeeded. Returns the unsubscribe function. */
  onPolled(listener: (ok: boolean) => void): () => void {
    this.#listeners.push(listener);
    return () => {
      const k = this.#listeners.indexOf(listener);
      if (k >= 0) this.#listeners.splice(k, 1);
    };
  }

  /** Starts polling now. */
  start(): void {
    if (this.#running || this.#status.stopped) return;
    this.#running = true;
    void this.poll();
  }

  /** Stops polling; a poll in flight still delivers. */
  stop(): void {
    this.#running = false;
    this.#cancelTimer?.();
    this.#cancelTimer = undefined;
  }

  /** One poll, or the one in flight. Never rejects. */
  poll(): Promise<void> {
    if (this.#inflight !== undefined) return this.#inflight;
    if (this.#status.stopped) return Promise.resolve();
    this.#cancelTimer?.();
    this.#cancelTimer = undefined;
    this.#inflight = this.#fetch().finally(() => {
      this.#inflight = undefined;
      if (!this.#running || this.#status.stopped) return;
      if (this.#again) {
        this.#again = false;
        void this.poll();
      } else {
        this.#cancelTimer = this.#schedule(() => {
          this.#cancelTimer = undefined;
          if (this.#running) void this.poll();
        }, this.#interval);
      }
    });
    return this.#inflight;
  }

  /** Messages received since the last pump, in order. */
  pump(_wallMillis: number): StreamMessage[] {
    return this.#outbox.splice(0, this.#outbox.length);
  }

  requestResync(_reason: ResyncReason): void {
    if (this.#inflight !== undefined) this.#again = true;
    else if (this.#running) void this.poll();
  }

  backfill(afterSeq: number): Promise<WorldEvent[]> {
    return this.#source.backfill(this.#worldId, afterSeq);
  }

  async #fetch(): Promise<void> {
    let snapshot: WorldSnapshot;
    try {
      snapshot = await this.#source.snapshot(this.#worldId);
      if (snapshot.worldId !== this.#worldId) throw new Error(`snapshot is for ${snapshot.worldId}, expected ${this.#worldId}`);
    } catch (e) {
      if (e instanceof ObserverProtocolError) {
        this.#outbox.push({ type: "error", fatal: true, error: { code: "incompatible_version", message: e.message } });
        this.#status = { ok: false, failures: this.#status.failures + 1, polls: this.#status.polls + 1, detail: e.message, stopped: true };
        this.stop();
      } else {
        this.#status = { ...this.#status, ok: false, failures: this.#status.failures + 1, polls: this.#status.polls + 1, detail: `snapshot poll failed: ${message(e)}` };
      }
      this.#notify(false);
      return;
    }
    if (snapshot.epoch !== this.#epoch) {
      // The epoch this observer follows comes from a validated snapshot: announce it as a server would.
      this.#outbox.push(
        parse("StreamMessage", {
          type: "hello",
          protocolVersion: snapshot.protocolVersion,
          worldId: snapshot.worldId,
          epoch: snapshot.epoch,
          serverUnixMillis: snapshot.wallUnixMillis,
          stepMillis: STEP_MILLIS,
          heartbeatIntervalMillis: Math.min(60_000, Math.max(100, Math.round(this.#interval))),
          resume: "snapshot",
        }),
      );
      this.#epoch = snapshot.epoch;
    }
    this.#outbox.push({ type: "snapshot", snapshot });
    this.#status = { ok: true, failures: 0, polls: this.#status.polls + 1, detail: `snapshot r${snapshot.revision} at event ${snapshot.eventCursor}`, stopped: false };
    this.#notify(true);
  }

  #notify(ok: boolean): void {
    for (const l of [...this.#listeners]) l(ok);
  }
}

export interface LiveSessionOptions {
  /** Explicit: the observer never guesses which world it shows. */
  readonly worldId: WorldId;
  /** The runtime's HTTP surface; ObserverClient provides all of it. */
  readonly client: PollSource & BlockSource;
  readonly rules: BlockRules;
  readonly intervalMillis?: number;
  readonly schedule?: (run: () => void, millis: number) => () => void;
  /** The block sync's retry timer; defaults to setTimeout. */
  readonly syncSchedule?: (run: () => void, millis: number) => () => void;
}

export interface LiveSession {
  readonly transport: HttpPollTransport;
  readonly driver: StreamDriver;
  readonly sync: BlockSync;
  detach(): void;
}

/**
 * The live observer over HTTP: snapshot polls feed a StreamDriver, and a BlockSync, attached
 * before the driver receives anything, downloads `/blocks` for the epoch the snapshots select.
 * Polling has no hello to restart a recovery that gave up, so a successful poll does it while the
 * sync is stale (never while it is live: a reload would drop a good mirror).
 */
export function liveSession(o: LiveSessionOptions): LiveSession {
  const transport = new HttpPollTransport({
    worldId: o.worldId,
    source: o.client,
    ...(o.intervalMillis !== undefined ? { intervalMillis: o.intervalMillis } : {}),
    ...(o.schedule ? { schedule: o.schedule } : {}),
  });
  const driver = new StreamDriver(transport);
  const sync = new BlockSync({ worldId: o.worldId, rules: o.rules, source: o.client, ...(o.syncSchedule ? { schedule: o.syncSchedule } : {}) });
  const detachSync = sync.attach(driver);
  const unpolled = transport.onPolled((ok) => {
    if (ok && sync.status.state === "stale") void sync.reload();
  });
  return {
    transport,
    driver,
    sync,
    detach() {
      transport.stop();
      unpolled();
      detachSync();
    },
  };
}
