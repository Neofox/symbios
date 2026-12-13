import { parse, type BlockRules, type ResyncReason, type ResyncRequest, type StreamMessage, type WorldEvent, type WorldId } from "@symbios/contracts";
import { blocksChangedOf } from "../blocks/events.ts";
import { BlockSync, type BlockSource } from "../blocks/sync.ts";
import { StreamDriver, type StreamTransport } from "./driver.ts";

/** The slice of the browser WebSocket this transport uses; tests provide a fake. */
export interface WebSocketLike {
  readonly readyState: number;
  onopen: (() => void) | null;
  onmessage: ((e: { data: unknown }) => void) | null;
  onclose: ((e: { code: number }) => void) | null;
  onerror: (() => void) | null;
  send(data: string): void;
  close(): void;
}

const OPEN = 1;
const MIN_BACKOFF_MILLIS = 500;
const MAX_BACKOFF_MILLIS = 8000;
const STREAM_SETUP_TIMEOUT_MILLIS = 15_000;
/** Frames held for the next pump: about a minute of 10 Hz deltas and 2 s heartbeats. */
export const MAX_QUEUED_FRAMES = 600;

/** `ws[s]://<origin host>/v1/worlds/<id>/stream` for a page or API origin. */
export function streamUrl(origin: string, worldId: WorldId): string {
  const u = new URL(`/v1/worlds/${encodeURIComponent(worldId)}/stream`, origin);
  u.protocol = u.protocol === "https:" ? "wss:" : "ws:";
  return u.toString();
}

export interface WsTransportOptions {
  readonly worldId: WorldId;
  /** The stream URL without a query; resume parameters are appended on every connect. */
  readonly url: string;
  /** StreamTracker.resumeParams(), read at every (re)connect. */
  readonly resumeParams: () => Record<string, string>;
  /** After hello, is the driver still waiting for an initial or replacement snapshot? */
  readonly awaitingSnapshot?: () => boolean;
  /** HTTP event pages for backfill (ObserverClient provides it). */
  readonly source: { backfill(worldId: WorldId, after: number): Promise<WorldEvent[]> };
  readonly createSocket?: (url: string) => WebSocketLike;
  /** Runs `run` after `millis`; returns a cancel function. Defaults to setTimeout. */
  readonly schedule?: (run: () => void, millis: number) => () => void;
  /** Frames held between pumps before the transport pauses; defaults to MAX_QUEUED_FRAMES. */
  readonly maxQueued?: number;
}

export interface WsStatus {
  /** paused: nobody pumped for maxQueued frames; the socket is closed until the next pump. */
  readonly state: "idle" | "connecting" | "open" | "reconnecting" | "paused" | "stopped";
  /** Connection attempts since the last hello. */
  readonly attempts: number;
  readonly detail: string;
}

const defaultSchedule = (run: () => void, millis: number): (() => void) => {
  const id = setTimeout(run, millis);
  return () => clearTimeout(id);
};

function frameWorld(msg: StreamMessage): WorldId | undefined {
  switch (msg.type) {
    case "hello": return msg.worldId;
    case "snapshot": return msg.snapshot.worldId;
    case "delta": return msg.delta.worldId;
    case "event": return msg.event.worldId;
    default: return undefined;
  }
}

/**
 * The live stream transport (ADR 0005): one WebSocket to `/v1/worlds/{id}/stream`.
 *
 * - Every frame is parsed and validated against the generated StreamMessage schema before it is
 *   queued. A malformed frame (bad JSON, schema violation, binary) closes the socket and
 *   reconnects; it is never delivered, and frames of a closed socket are ignored.
 * - Every close, handshake failure included, reconnects with bounded exponential backoff
 *   (500 ms doubling to 8 s). A hello resets the backoff. Each connect carries the tracker's
 *   resume parameters. Each socket requires exactly one hello before any data frames.
 * - `error { fatal: true }` is delivered, closes the socket and stops for good.
 * - The only client message is `resync`, validated against the generated ClientMessage schema
 *   before it is sent. It is sent on an open socket only: a socket that is not open is replaced by
 *   one whose first answer is a fresh snapshot anyway.
 *
 * Messages are collected as they arrive and delivered by `pump`, like ReplayTransport. The page
 * pumps once per animation frame, and a hidden tab draws none while its socket keeps receiving. So
 * the transport holds at most `maxQueued` frames: past that it drops them, closes the socket and
 * reports the close (the driver holds its poses), and connects again at the next pump. That
 * connection's hello and snapshot replace the dropped transient frames, and backfill brings the
 * durable events the dropped frames carried (ADR 0005: a gap costs one snapshot).
 */
export class WsTransport implements StreamTransport {
  readonly #o: WsTransportOptions;
  readonly #schedule: (run: () => void, millis: number) => () => void;
  readonly #create: (url: string) => WebSocketLike;
  readonly #maxQueued: number;
  readonly #outbox: StreamMessage[] = [];
  readonly #closeListeners: ((detail: string) => void)[] = [];
  #ws: WebSocketLike | undefined;
  #cancelTimer: (() => void) | undefined;
  #attempts = 0;
  #awaitingHello = true;
  #waiting: { since: number; triedLateSnapshot: boolean } | undefined;
  #stopped = false;
  #started = false;
  /** The queue overflowed: no socket until the next pump. */
  #paused = false;
  #status: WsStatus = { state: "idle", attempts: 0, detail: "not started" };

  constructor(o: WsTransportOptions) {
    this.#o = o;
    this.#schedule = o.schedule ?? defaultSchedule;
    this.#create = o.createSocket ?? ((url) => new WebSocket(url) as unknown as WebSocketLike);
    this.#maxQueued = o.maxQueued ?? MAX_QUEUED_FRAMES;
  }

  get status(): WsStatus {
    return this.#status;
  }

  /** Called whenever a connection is lost or refused. Returns the unsubscribe function. */
  onClosed(listener: (detail: string) => void): () => void {
    this.#closeListeners.push(listener);
    return () => {
      const k = this.#closeListeners.indexOf(listener);
      if (k >= 0) this.#closeListeners.splice(k, 1);
    };
  }

  start(): void {
    if (this.#started || this.#stopped) return;
    this.#started = true;
    this.#connect();
  }

  /** Closes the socket and never reconnects. */
  stop(): void {
    this.#stopped = true;
    this.#paused = false;
    this.#cancelTimer?.();
    this.#cancelTimer = undefined;
    const ws = this.#ws;
    this.#ws = undefined;
    ws?.close();
    this.#setStatus("stopped", "stopped");
  }

  /**
   * Closes the current socket and connects again through the backoff, as for a lost connection.
   * For a socket that is open but silent (half-open after a sleep, or a path that died without a
   * reset). Without a current socket an attempt is already scheduled (or paused), and this does
   * nothing.
   */
  reconnect(detail: string): void {
    if (this.#stopped || this.#ws === undefined) return;
    this.#lost(detail, true);
  }

  /** Messages received since the last pump, in order. A paused transport connects again here. */
  pump(wallMillis: number): StreamMessage[] {
    if (this.#paused) {
      this.#paused = false;
      this.#connect();
    }
    // The driver's heartbeat timeout applies only once live. Count the wait for
    // hello and for a usable snapshot separately, even if deltas keep arriving.
    if (this.#ws && (this.#awaitingHello || this.#o.awaitingSnapshot?.())) {
      this.#waiting ??= { since: wallMillis, triedLateSnapshot: false };
      if (wallMillis - this.#waiting.since > STREAM_SETUP_TIMEOUT_MILLIS) {
        // A hidden tab may have queued the snapshot. Give the driver one pump
        // to accept it, so a stream of stale snapshots cannot extend the wait.
        if (!this.#waiting.triedLateSnapshot && this.#outbox.some((m) => m.type === "snapshot")) {
          this.#waiting.triedLateSnapshot = true;
        } else {
          this.#outbox.length = 0;
          this.reconnect(`timed out waiting for ${this.#awaitingHello ? "hello" : "snapshot"}`);
        }
      }
    } else this.#waiting = undefined;
    return this.#outbox.splice(0, this.#outbox.length);
  }

  /** Throws ContractValidationError, sending nothing, if the message breaks the ClientMessage contract. */
  requestResync(reason: ResyncReason): void {
    const ws = this.#ws;
    if (ws?.readyState !== OPEN) return;
    const request: ResyncRequest = { type: "resync", reason };
    ws.send(JSON.stringify(parse("ClientMessage", request)));
  }

  backfill(afterSeq: number): Promise<WorldEvent[]> {
    return this.#o.source.backfill(this.#o.worldId, afterSeq);
  }

  #connect(): void {
    this.#cancelTimer = undefined;
    if (this.#stopped) return;
    const query = new URLSearchParams(this.#o.resumeParams()).toString();
    const ws = this.#create(query === "" ? this.#o.url : `${this.#o.url}?${query}`);
    this.#ws = ws;
    this.#awaitingHello = true;
    this.#waiting = undefined;
    this.#setStatus("connecting", "connecting");
    ws.onopen = () => {
      if (this.#ws === ws) this.#setStatus("open", "connected");
    };
    ws.onmessage = (e) => {
      if (this.#ws === ws) this.#receive(ws, e.data);
    };
    ws.onerror = () => {};
    ws.onclose = (e) => {
      if (this.#ws === ws) this.#lost(`socket closed (${e.code})`, false);
    };
  }

  #receive(ws: WebSocketLike, data: unknown): void {
    let msg: StreamMessage;
    try {
      if (typeof data !== "string") throw new Error("binary frame");
      msg = parse("StreamMessage", JSON.parse(data));
      const world = frameWorld(msg);
      if (world !== undefined && world !== this.#o.worldId) throw new Error(`expected world ${this.#o.worldId}, got ${world}`);
      if (this.#awaitingHello && msg.type !== "hello" && msg.type !== "error") throw new Error("expected hello before stream data");
      if (!this.#awaitingHello && msg.type === "hello") throw new Error("duplicate hello");
    } catch (e) {
      this.#lost(`malformed frame: ${e instanceof Error ? e.message : String(e)}`, true);
      return;
    }
    // A fatal error is always delivered: the transport stops after it, so nothing follows it.
    if (this.#outbox.length >= this.#maxQueued && !(msg.type === "error" && msg.fatal)) {
      this.#pause(`page not drawing: more than ${this.#maxQueued} frames queued`);
      return;
    }
    this.#outbox.push(msg);
    if (msg.type === "hello") {
      this.#attempts = 0;
      this.#awaitingHello = false;
      this.#waiting = undefined;
    } else if (msg.type === "error" && msg.fatal) {
      this.#stopped = true;
      this.#ws = undefined;
      ws.close();
      this.#setStatus("stopped", `${msg.error.code}: ${msg.error.message}`);
    }
  }

  /** Nobody is pumping: drop the queue and the socket, tell listeners, wait for the next pump. */
  #pause(detail: string): void {
    const ws = this.#ws;
    this.#ws = undefined;
    ws?.close();
    this.#outbox.length = 0;
    this.#paused = true;
    for (const l of [...this.#closeListeners]) l(detail);
    this.#setStatus("paused", `${detail}; reconnecting when the page draws again`);
  }

  /** The current socket is gone (or must go): tell listeners, schedule the next attempt. */
  #lost(detail: string, closeIt: boolean): void {
    const ws = this.#ws;
    this.#ws = undefined;
    if (closeIt) ws?.close();
    for (const l of [...this.#closeListeners]) l(detail);
    if (this.#stopped) return;
    const wait = Math.min(MAX_BACKOFF_MILLIS, MIN_BACKOFF_MILLIS * 2 ** this.#attempts);
    this.#attempts++;
    this.#setStatus("reconnecting", `${detail}; retrying in ${wait} ms`);
    this.#cancelTimer = this.#schedule(() => this.#connect(), wait);
  }

  #setStatus(state: WsStatus["state"], detail: string): void {
    this.#status = { state, attempts: this.#attempts, detail };
  }
}

export interface LiveSessionOptions {
  /** Explicit: the observer never guesses which world it shows. */
  readonly worldId: WorldId;
  /** The runtime's HTTP surface (ObserverClient): event pages and `/blocks`. */
  readonly client: BlockSource & { backfill(worldId: WorldId, after: number): Promise<WorldEvent[]> };
  readonly rules: BlockRules;
  /** The page's origin; the stream is `ws[s]://` on the same host. */
  readonly origin: string;
  readonly createSocket?: (url: string) => WebSocketLike;
  /** The reconnect timer; defaults to setTimeout. */
  readonly schedule?: (run: () => void, millis: number) => () => void;
  /** The block sync's retry timer; defaults to setTimeout. */
  readonly syncSchedule?: (run: () => void, millis: number) => () => void;
}

export interface LiveSession {
  readonly transport: WsTransport;
  readonly driver: StreamDriver;
  readonly sync: BlockSync;
  detach(): void;
}

/**
 * The live observer: a WebSocket transport feeds a StreamDriver, and a BlockSync, attached before
 * the driver receives anything, downloads `/blocks` for the epoch the stream selects.
 *
 * - On every (re)connect the stream's hello revives a block recovery that gave up and re-issues a
 *   `/blocks` request still outstanding. A same-epoch reconnect does not download again: the
 *   snapshot's block summary re-checks the mirror, and backfill brings the missed events.
 * - A closed socket marks the driver disconnected (poses hold).
 * - A stale driver (no message for 2.5 heartbeats) closes and replaces the socket through the
 *   reconnect backoff: an open socket can be silent for good (half-open after a sleep, or a path
 *   that died without a reset).
 * - A fatal driver phase stops the transport.
 *
 * Call `transport.start()` to connect.
 */
export function liveSession(o: LiveSessionOptions): LiveSession {
  let driver: StreamDriver | undefined;
  const transport = new WsTransport({
    worldId: o.worldId,
    url: streamUrl(o.origin, o.worldId),
    resumeParams: () => driver?.resumeParams() ?? {},
    awaitingSnapshot: () => driver?.info.phase === "connecting" || driver?.info.phase === "resyncing",
    source: o.client,
    ...(o.createSocket ? { createSocket: o.createSocket } : {}),
    ...(o.schedule ? { schedule: o.schedule } : {}),
  });
  const d = (driver = new StreamDriver(transport));
  const sync = new BlockSync({
    worldId: o.worldId,
    rules: o.rules,
    source: o.client,
    changeOf: blocksChangedOf(o.rules),
    ...(o.syncSchedule ? { schedule: o.syncSchedule } : {}),
  });
  const detachSync = sync.attach(d);
  const closed = transport.onClosed((detail) => d.disconnected(detail));
  const detachPhase = d.addListener({
    connection: (info) => {
      if (info.phase === "fatal") transport.stop();
      else if (info.phase === "stale") transport.reconnect(info.detail);
    },
  });
  return {
    transport,
    driver: d,
    sync,
    detach() {
      transport.stop();
      closed();
      detachPhase();
      detachSync();
    },
  };
}
