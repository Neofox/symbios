import type { ResyncReason, StreamMessage, WorldEvent, WorldSnapshot } from "@symbios/contracts";
import type { StreamTransport } from "./driver.ts";

/** Server-time stamp of a message, or undefined when it has none (hello, lifecycle). */
export function messageSimMillis(m: StreamMessage, stepMillis: number): number | undefined {
  switch (m.type) {
    case "snapshot":
      return m.snapshot.simMillis;
    case "delta":
      return m.delta.simMillis;
    case "event":
      return m.event.simMillis;
    case "heartbeat":
      return m.tick * stepMillis;
    default:
      return undefined;
  }
}

export interface ReplayOptions {
  /** Simulated ms per wall ms. 1 replays at recorded speed. */
  rate?: number;
  /**
   * Answers a resync request with the snapshot a server would send. Return
   * undefined to leave the client waiting (the fixture ends at the resync).
   */
  resyncSnapshot?: ((reason: ResyncReason, attempt: number) => WorldSnapshot | undefined) | undefined;
  /** Durable history served to backfill requests. */
  history?: readonly WorldEvent[];
  /** Simulated round trip for resync and backfill answers (wall ms). */
  latencyMillis?: number;
}

interface Scheduled {
  t: number;
  msg: StreamMessage;
}

/**
 * Replays a recorded or synthetic StreamMessage sequence on its own sim-time
 * schedule, as a stand-in for the 1D WebSocket. It can drop the connection and
 * reconnect with resume parameters, so reconnection is testable without a
 * server. Deterministic: time comes only from `pump(wallMillis)`.
 */
export class ReplayTransport implements StreamTransport {
  readonly #queue: Scheduled[] = [];
  readonly #opts: Required<Omit<ReplayOptions, "resyncSnapshot">> & Pick<ReplayOptions, "resyncSnapshot">;
  /**
   * Answers waiting for delivery. Snapshots are built when they are sent
   * (`make`), like a server that snapshots at send time and streams the
   * following deltas on the same socket.
   */
  readonly #injected: { dueWall: number; msg?: StreamMessage; make?: () => WorldSnapshot | undefined }[] = [];
  #cursor = 0;
  #wall0 = 0;
  #sim0 = 0;
  #started = false;
  #connected = true;
  #resyncAttempts = 0;
  #pausedAtWall: number | undefined;
  #lastSnapshot: WorldSnapshot | undefined;
  /** Wall time of the latest pump; answers requested during it are stamped from here. */
  #lastWall = 0;

  constructor(messages: readonly StreamMessage[], opts: ReplayOptions = {}) {
    this.#opts = {
      rate: opts.rate ?? 1,
      history: opts.history ?? [],
      latencyMillis: opts.latencyMillis ?? 120,
      resyncSnapshot: opts.resyncSnapshot,
    };
    let step = 100;
    let t = 0;
    let first: number | undefined;
    for (const msg of messages) {
      if (msg.type === "hello") step = msg.stepMillis;
      const st = messageSimMillis(msg, step);
      if (st !== undefined) {
        t = Math.max(t, st);
        first ??= st;
      }
      if (msg.type === "snapshot") this.#lastSnapshot = msg.snapshot;
      this.#queue.push({ t, msg });
    }
    // Messages before the first stamped one (hello) are due at the start.
    for (const s of this.#queue) {
      if (s.t === 0 && first !== undefined) s.t = first;
      else break;
    }
    this.#sim0 = first ?? 0;
  }

  get done(): boolean {
    return this.#cursor >= this.#queue.length && this.#injected.length === 0;
  }

  get connected(): boolean {
    return this.#connected;
  }

  /** Sim time the replay has reached at `wallMillis`. */
  simAt(wallMillis: number): number {
    const wall = this.#pausedAtWall ?? wallMillis;
    return this.#sim0 + (wall - this.#wall0) * this.#opts.rate;
  }

  /** Returns messages due by `wallMillis`, in order. */
  pump(wallMillis: number): StreamMessage[] {
    this.#lastWall = wallMillis;
    if (!this.#started) {
      this.#started = true;
      this.#wall0 = wallMillis;
    }
    const out: StreamMessage[] = [];
    // Injected answers (resync snapshots) arrive regardless of the schedule.
    for (let i = 0; i < this.#injected.length; ) {
      const inj = this.#injected[i]!;
      if (inj.dueWall <= wallMillis && this.#connected) {
        this.#injected.splice(i, 1);
        if (inj.msg) out.push(inj.msg);
        const snap = inj.make?.();
        if (snap) {
          this.#lastSnapshot = snap;
          out.push({ type: "snapshot", snapshot: snap });
          // Everything recorded up to the snapshot is already in it.
          while (this.#cursor < this.#queue.length && this.#queue[this.#cursor]!.t <= snap.simMillis) this.#cursor++;
        }
      } else i++;
    }
    if (!this.#connected || this.#pausedAtWall !== undefined) return out;
    const now = this.simAt(wallMillis);
    while (this.#cursor < this.#queue.length && this.#queue[this.#cursor]!.t <= now) {
      out.push(this.#queue[this.#cursor]!.msg);
      this.#cursor++;
    }
    return out;
  }

  requestResync(reason: ResyncReason): void {
    const attempt = ++this.#resyncAttempts;
    const make = this.#opts.resyncSnapshot;
    if (!make) return;
    this.#injected.push({ dueWall: this.#nowWall() + this.#opts.latencyMillis, make: () => make(reason, attempt) });
  }

  async backfill(afterSeq: number): Promise<WorldEvent[]> {
    const now = this.simAt(this.#lastWall);
    return this.#opts.history.filter((e) => e.seq > afterSeq && e.simMillis <= now);
  }

  /** Simulates a dropped socket: nothing is delivered until reconnect. */
  disconnect(wallMillis: number): void {
    this.#connected = false;
    this.#pausedAtWall = wallMillis;
  }

  /**
   * Reconnects. With resume parameters for the current epoch the server
   * answers hello{resume: deltas} and the replay continues where it was;
   * otherwise it answers hello{resume: snapshot} followed by a snapshot.
   * Recorded messages scheduled during the outage are skipped, as a live
   * server would not buffer them.
   */
  reconnect(wallMillis: number, resume: Record<string, string>, skipMissed: boolean): void {
    const pausedAt = this.#pausedAtWall ?? wallMillis;
    this.#connected = true;
    this.#pausedAtWall = undefined;
    if (skipMissed) {
      // Time kept flowing on the server during the outage.
      const now = this.simAt(wallMillis);
      while (this.#cursor < this.#queue.length && this.#queue[this.#cursor]!.t <= now) this.#cursor++;
    } else {
      this.#wall0 += wallMillis - pausedAt;
    }
    const hello = this.#queue.find((s) => s.msg.type === "hello")?.msg;
    if (!hello || hello.type !== "hello") return;
    const canResume = resume.epoch === hello.epoch && !skipMissed;
    this.#injected.push({ dueWall: wallMillis, msg: { ...hello, resume: canResume ? "deltas" : "snapshot" } });
    if (!canResume) {
      const attempt = ++this.#resyncAttempts;
      const make = this.#opts.resyncSnapshot;
      const last = this.#lastSnapshot;
      this.#injected.push({ dueWall: wallMillis + this.#opts.latencyMillis, make: () => make?.("manual", attempt) ?? last });
    }
  }

  #nowWall(): number {
    return this.#lastWall;
  }
}
