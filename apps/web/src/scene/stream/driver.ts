import {
  type EntityDelta,
  type ResyncReason,
  type StreamAction,
  type StreamMessage,
  StreamTracker,
  type WorldEvent,
  type WorldSnapshot,
} from "@symbios/contracts";
import { WorldStore } from "./world-store.ts";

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

export interface StreamListener {
  /** A (re)connection was established; server clock estimates restart. */
  hello?(wallMillis: number): void;
  snapshot?(s: WorldSnapshot, wallMillis: number): void;
  delta?(d: EntityDelta, wallMillis: number): void;
  event?(e: WorldEvent, wallMillis: number): void;
  heartbeat?(simMillis: number, wallMillis: number): void;
  connection?(info: ConnectionInfo): void;
}

/**
 * Feeds StreamMessages through the reference StreamTracker (ADR 0005) and
 * applies only what the tracker accepts. Holds the WorldStore projection and
 * fans out to listeners (interpolator, scene, HUD).
 */
export class StreamDriver {
  readonly tracker: StreamTracker;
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
  /** Log of tracker decisions, for tests and the HUD. */
  readonly decisions: { type: StreamMessage["type"]; action: StreamAction["kind"] }[] = [];

  constructor(transport: StreamTransport, protocolVersion?: string) {
    this.#transport = transport;
    this.tracker = new StreamTracker(protocolVersion);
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
    return this.tracker.resumeParams();
  }

  receive(msg: StreamMessage, wallMillis: number): StreamAction {
    if (this.#info.phase === "fatal") return { kind: "ignore" };
    const action = this.tracker.accept(msg);
    this.decisions.push({ type: msg.type, action: action.kind });
    this.#info.lastMessageWallMillis = wallMillis;
    switch (action.kind) {
      case "apply":
        this.#apply(msg, wallMillis);
        break;
      case "ignore":
        if (this.#info.phase === "stale" || this.#info.phase === "disconnected") this.#setPhase("live", "messages resumed");
        break;
      case "resync":
        this.#info.resyncCount++;
        this.#setPhase("resyncing", action.reason);
        this.#transport.requestResync(action.reason);
        break;
      case "backfill":
        this.#info.backfillCount++;
        // Snapshot and heartbeat backfills still carry state to apply now; an
        // event that skipped seqs is applied after the gap is filled.
        if (msg.type === "snapshot") this.#apply(msg, wallMillis);
        void this.#backfill(action.afterSeq, msg.type === "event" ? msg.event : undefined, wallMillis);
        break;
      case "fatal":
        this.#setPhase("fatal", `${action.error.code}: ${action.error.message}`);
        break;
    }
    this.#syncCursors();
    return action;
  }

  /** Call every frame (or timer) to detect a silent connection. */
  tick(wallMillis: number): void {
    const p = this.#info.phase;
    if (p !== "live") return;
    const threshold = this.#heartbeatMillis * 2.5;
    if (wallMillis - this.#info.lastMessageWallMillis > threshold) this.#setPhase("stale", `no message for ${Math.round(threshold)} ms`);
  }

  /** Transport closed. Transient state stays drawn but frozen until reconnect. */
  disconnected(reason: string): void {
    if (this.#info.phase === "fatal") return;
    this.#setPhase("disconnected", reason);
  }

  #apply(msg: StreamMessage, wall: number): void {
    switch (msg.type) {
      case "hello":
        this.#stepMillis = msg.stepMillis;
        this.#heartbeatMillis = msg.heartbeatIntervalMillis;
        for (const l of this.#listeners) l.hello?.(wall);
        if (this.tracker.awaitingSnapshot) this.#setPhase(this.#info.resyncCount > 0 ? "resyncing" : "connecting", `hello (${msg.resume})`);
        else this.#setPhase("live", "resumed with deltas");
        break;
      case "snapshot":
        this.store.applySnapshot(msg.snapshot);
        for (const l of this.#listeners) l.snapshot?.(msg.snapshot, wall);
        this.#setPhase("live", `snapshot r${msg.snapshot.revision}`);
        break;
      case "delta":
        this.store.applyDelta(msg.delta);
        for (const l of this.#listeners) l.delta?.(msg.delta, wall);
        if (this.#info.phase !== "live") this.#setPhase("live", "deltas");
        break;
      case "event":
        this.store.applyEvent(msg.event);
        for (const l of this.#listeners) l.event?.(msg.event, wall);
        break;
      case "heartbeat":
        for (const l of this.#listeners) l.heartbeat?.(msg.tick * this.#stepMillis, wall);
        break;
      case "lifecycle":
      case "error":
        break;
    }
  }

  async #backfill(afterSeq: number, pending: WorldEvent | undefined, wall: number): Promise<void> {
    try {
      const events = await this.#transport.backfill(afterSeq);
      for (const e of events) {
        if (pending && e.seq >= pending.seq) break;
        this.store.applyEvent(e);
        for (const l of this.#listeners) l.event?.(e, wall);
      }
    } catch {
      // A failed backfill (e.g. 409: cursor from another log) voids history: resync.
      this.tracker.invalidate();
      this.#info.resyncCount++;
      this.#setPhase("resyncing", "backfill failed");
      // ResyncReason has no history-conflict value yet (proposal P6); "manual" is the closest.
      this.#transport.requestResync("manual");
      return;
    }
    if (pending) {
      this.store.applyEvent(pending);
      for (const l of this.#listeners) l.event?.(pending, wall);
    }
  }

  #syncCursors(): void {
    this.#info.epoch = this.tracker.epoch;
    this.#info.revision = this.tracker.revision;
    this.#info.eventCursor = this.tracker.eventCursor;
    for (const l of this.#listeners) l.connection?.(this.#info);
  }

  #setPhase(phase: ConnectionPhase, detail: string): void {
    this.#info.phase = phase;
    this.#info.detail = detail;
  }
}
