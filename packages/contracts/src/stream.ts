import { CURRENT_PROTOCOL_VERSION } from "./generated/registry.ts";
import type { ApiError, ResyncReason, StreamMessage } from "./generated/types.ts";

/**
 * What the consumer must do after feeding one message to a StreamTracker.
 * - apply: the message advances local state; apply it.
 * - reset_history: discard the previous log's events and apply this snapshot as a fresh baseline.
 * - ignore: duplicate, stale or not yet applicable; drop it.
 * - resync: local state is unusable; send {type:"resync", reason} (or reconnect) and wait for a snapshot.
 * - backfill: durable events were missed; fetch GET /v1/worlds/{id}/events?after=afterSeq, then apply this message.
 * - fatal: stop; show the error (e.g. incompatible version) and do not auto-reconnect.
 */
export type StreamAction =
  | { readonly kind: "apply" }
  | { readonly kind: "reset_history" }
  | { readonly kind: "ignore" }
  | { readonly kind: "resync"; readonly reason: ResyncReason }
  | { readonly kind: "backfill"; readonly afterSeq: number }
  | { readonly kind: "fatal"; readonly error: ApiError };

/**
 * Reference consumer of the world stream protocol (docs/adr/0005). It tracks
 * only cursors, never world state, so renderers and panels can share it.
 *
 * Invariants:
 * - Transient deltas apply only on the exact baseRevision within one epoch.
 * - Durable events apply in seq order; gaps are backfilled over HTTP.
 * - An epoch change invalidates all held state.
 */
export class StreamTracker {
  #epoch: string | undefined;
  #snapshotEpoch: string | undefined;
  #revision: number | undefined;
  #eventCursor = 0;
  #awaitingSnapshot = true;

  readonly #protocolVersion: string;

  constructor(protocolVersion: string = CURRENT_PROTOCOL_VERSION) {
    this.#protocolVersion = protocolVersion;
  }

  get epoch(): string | undefined {
    return this.#epoch;
  }
  get revision(): number | undefined {
    return this.#revision;
  }
  get eventCursor(): number {
    return this.#eventCursor;
  }
  get awaitingSnapshot(): boolean {
    return this.#awaitingSnapshot;
  }

  /** Query parameters for (re)connecting, so the server can resume with deltas. */
  resumeParams(): Record<string, string> {
    if (this.#awaitingSnapshot || this.#epoch === undefined || this.#revision === undefined) return {};
    return { epoch: this.#epoch, revision: String(this.#revision) };
  }

  /** Marks local state unusable; the next snapshot re-establishes it. */
  invalidate(): void {
    this.#awaitingSnapshot = true;
  }

  accept(msg: StreamMessage): StreamAction {
    if (msg.type === "hello" || msg.type === "snapshot") {
      const version = msg.type === "hello" ? msg.protocolVersion : msg.snapshot.protocolVersion;
      if (version !== this.#protocolVersion) {
        return fatal("incompatible_version", `server speaks ${version}, observer expects ${this.#protocolVersion}`);
      }
    }
    switch (msg.type) {
      case "hello": {
        const epochChanged = this.#epoch !== undefined && msg.epoch !== this.#epoch;
        if (epochChanged) {
          this.#awaitingSnapshot = true;
          this.#epoch = msg.epoch;
          this.#revision = undefined;
          if (msg.resume === "deltas") return { kind: "resync", reason: "epoch_changed" };
        }
        this.#epoch = msg.epoch;
        if (msg.resume === "snapshot") this.#awaitingSnapshot = true;
        return { kind: "apply" };
      }
      case "snapshot": {
        const s = msg.snapshot;
        if (this.#epoch !== undefined && s.epoch !== this.#epoch) return this.#resync("epoch_changed");
        // A hello selects the connection epoch before its first snapshot.
        // Compare with the epoch that actually supplied our previous state.
        const newEpoch = this.#snapshotEpoch !== undefined && s.epoch !== this.#snapshotEpoch;
        if (!newEpoch && this.#revision !== undefined && s.revision < this.#revision) return { kind: "ignore" };
        this.#snapshotEpoch = s.epoch;
        this.#epoch = s.epoch;
        this.#revision = s.revision;
        this.#awaitingSnapshot = false;
        const prev = this.#eventCursor;
        if (newEpoch && s.eventCursor < prev) {
          this.#eventCursor = s.eventCursor;
          return { kind: "reset_history" };
        }
        if (s.eventCursor <= prev) return { kind: "apply" };
        this.#eventCursor = s.eventCursor;
        // First snapshot: history before it is loaded by the timeline, not the stream.
        return prev === 0 ? { kind: "apply" } : { kind: "backfill", afterSeq: prev };
      }
      case "delta": {
        const d = msg.delta;
        if (this.#awaitingSnapshot || this.#revision === undefined) return { kind: "ignore" };
        if (d.epoch !== this.#epoch) return this.#resync("epoch_changed");
        if (d.revision <= this.#revision) return { kind: "ignore" };
        if (d.baseRevision !== this.#revision) return this.#resync("revision_gap");
        this.#revision = d.revision;
        return { kind: "apply" };
      }
      case "event": {
        if (this.#awaitingSnapshot) return { kind: "ignore" };
        const seq = msg.event.seq;
        if (seq <= this.#eventCursor) return { kind: "ignore" };
        const after = this.#eventCursor;
        this.#eventCursor = seq;
        return seq === after + 1 ? { kind: "apply" } : { kind: "backfill", afterSeq: after };
      }
      case "heartbeat": {
        if (this.#awaitingSnapshot || this.#revision === undefined) return { kind: "ignore" };
        if (msg.epoch !== this.#epoch) return this.#resync("epoch_changed");
        if (msg.revision > this.#revision) return this.#resync("revision_gap");
        if (msg.eventCursor > this.#eventCursor) {
          const after = this.#eventCursor;
          this.#eventCursor = msg.eventCursor;
          return { kind: "backfill", afterSeq: after };
        }
        return { kind: "ignore" };
      }
      case "lifecycle":
        return { kind: "apply" };
      case "error":
        return msg.fatal ? { kind: "fatal", error: msg.error } : { kind: "ignore" };
    }
  }

  #resync(reason: ResyncReason): StreamAction {
    this.#awaitingSnapshot = true;
    return { kind: "resync", reason };
  }
}

function fatal(code: ApiError["code"], message: string): StreamAction {
  return { kind: "fatal", error: { code, message } };
}
