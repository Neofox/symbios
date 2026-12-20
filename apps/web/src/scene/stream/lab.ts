import { parse, type BlockPos, type LabLayerRequest, type LabStart, type StreamMessage } from "@symbios/contracts";
import { blocksChangedOf } from "../blocks/events.ts";
import { BlockSync } from "../blocks/sync.ts";
import { StreamDriver, type StreamTransport } from "./driver.ts";
import { FieldSession, MAX_BATCH_TICKS, sameSupport, type LabResume } from "./field-session.ts";
import type { WebSocketLike } from "./ws.ts";

export type LayerArea = Omit<LabLayerRequest, "runDigest" | "epoch" | "tick" | "eventCursor">;

export class LabTransport implements StreamTransport {
  #socket: WebSocketLike;
  readonly #start: LabStart;
  #session: FieldSession;
  reopen?: () => WebSocketLike;
  get baseline() { return this.#session.baseline; }
  get end() { return this.#start.checkpoints?.at(-1)?.tick ?? Infinity; }
  #last: number | undefined;
  #remainderMillis = 0;
  #waitingSince: number | undefined;
  #destination: number | undefined;
  #selected: BlockPos;
  #lastRequested = 0;
  error: string | undefined;
  speed = 1800;
  playing = false;

  constructor(socket: WebSocketLike, start: LabStart) {
    this.#socket = socket;
    this.#start = start;
    this.#selected = start.defaultSupport;
    this.#session = new FieldSession(start);
    this.#listen(socket, 0);
  }

  #listen(socket: WebSocketLike, tick: number) {
    if (this.#start.runDigest) {
      const request = parse("LabRequest", { targetTick: tick, checkpointTick: tick, support: this.#selected });
      socket.onopen = () => { if (socket === this.#socket && !this.error) socket.send(JSON.stringify(request)); };
    }
    socket.onclose = () => socket === this.#socket && this.stop("Lab disconnected. Reconnect to replay this experiment.");
    socket.onerror = () => socket === this.#socket && this.stop("Cannot connect to the lab. Check the loopback server.");
    socket.onmessage = ({ data }) => {
      if (this.error || socket !== this.#socket) return;
      try {
        if (typeof data !== "string") throw Error("Expected text");
        this.#session.receive(JSON.parse(data));
      } catch (e) {
        this.stop(`Invalid lab stream: ${(e as Error).message}`);
      }
    };
  }

  get busy(): boolean { return this.#session.busy; }
  /** A new support is queued or in flight for the same verified snapshot.
   * Keep its old presentation intact, but never return it as the new probe. */
  get probing(): boolean {
    return !!this.#session.frame && this.#lastRequested === this.#session.tick && (this.busy || !this.frame);
  }
  get layerPending(): boolean { return this.#session.layerPending; }
  takeLayer() { return this.#session.takeLayer(); }
  cancelLayer(): void { this.#session.cancelLayer(); }

  requestLayer(area: LayerArea): void {
    const frame = this.frame;
    if (!frame || this.busy || this.error || this.playing || this.layerPending || this.destination !== undefined ||
      this.#socket.readyState !== 1 || !this.#start.capabilities?.includes("layers")) return;
    const { epoch, tick, eventCursor } = frame;
    const request = parse("LabRequest", { targetTick: tick, layer: {
      ...area, runDigest: this.#start.runDigest, epoch, tick, eventCursor,
    } });
    this.#session.request(request);
    this.#socket.send(JSON.stringify(request));
  }
  get frame() {
    const frame = this.#session.frame;
    if (!frame) return undefined;
    const p = frame.probe;
    return sameSupport(this.#selected, p.status === "ok" ? p.sample.support : p.support) ? frame : undefined;
  }
  get destination() { return this.#destination; }
  get requestedTick(): number { return this.#lastRequested; }
  resumeState(tick = this.#destination ?? this.#lastRequested): LabResume {
    return { ...this.#start.experiment, ...(this.#start.runDigest ? { runDigest: this.#start.runDigest } : {}), bundleId: this.#start.bundleId, tick, support: this.#selected, speed: this.speed, playing: this.playing };
  }

  pump(now: number): StreamMessage[] {
    const messages = this.#session.drain();
    if (!this.busy && !this.layerPending) this.#waitingSince = undefined;
    else {
      this.#waitingSince ??= now;
      if (now - this.#waitingSince > 15000) this.stop("Lab request timed out. Reconnect to replay.");
    }
    return messages;
  }

  advance(now: number, ready: boolean): void {
    if (!ready || this.error || this.busy || this.layerPending) {
      this.#last = undefined;
      return;
    }
    const tick = this.#session.tick;
    if (!sameSupport(this.#selected, this.#session.support)) {
      this.#request(tick);
      return;
    }
    if (this.#destination !== undefined) {
      if (this.#destination > tick) {
        this.#request(Math.min(tick + MAX_BATCH_TICKS, this.#destination));
        return;
      }
      this.#destination = undefined;
    }
    if (tick >= this.end) this.pause();
    if (!this.playing) {
      this.#last = undefined;
      return;
    }
    this.#last ??= now;
    const elapsed = now - this.#last;
    if (elapsed < 50) return;
    const { stepMillis } = this.#start.manifest.clock;
    const simulated = this.#remainderMillis + Math.min(elapsed, 250) * this.speed;
    const ticks = Math.floor(simulated / stepMillis);
    if (ticks < 1) return;
    // Keep sub-tick time across frames, without queuing work past the batch cap.
    this.#remainderMillis = simulated % stepMillis;
    this.#last = now;
    this.#request(Math.min(this.end,tick + Math.min(ticks, MAX_BATCH_TICKS)));
  }

  probe(bed: BlockPos): void {
    this.#selected = parse("BlockPos", bed);
    if (!this.error && !this.busy && !sameSupport(this.#selected, this.#session.support)) {
      if (this.layerPending) this.cancelLayer();
      else this.#request(this.#session.tick);
    }
  }

  seek(tick: number): void {
    parse("Tick", tick);
    if (tick > this.end) throw Error("Outside recorded run");
    this.cancelLayer();
    this.pause();
    this.#destination = tick;
    if (this.reopen && this.#start.runDigest && (tick < this.#lastRequested || tick > this.#lastRequested + MAX_BATCH_TICKS)) {
      const ref = this.#start.checkpoints!.findLast(r => r.tick <= tick)!;
      const previous = this.#socket;
      this.#session = new FieldSession(this.#start, ref.tick, this.#selected);
      this.#lastRequested = ref.tick;
      this.#waitingSince = undefined;
      previous.close();
      this.#socket = this.reopen();
      this.#listen(this.#socket, ref.tick);
    }
  }

  pause(): void {
    this.playing = false;
    this.#destination = undefined;
    this.#last = undefined;
    this.#remainderMillis = 0;
  }

  step(): void {
    this.pause();
    if (!this.busy && !this.error && this.#session.tick < this.end) {
      if (this.layerPending) this.seek(this.#session.tick + 1);
      else this.#request(this.#session.tick + 1);
    }
  }

  #request(targetTick: number): void {
    if (this.#socket.readyState !== 1) return;
    this.cancelLayer();
    const support = this.#selected;
    const request = parse("LabRequest", sameSupport(support, this.#session.support) ? { targetTick } : { targetTick, support });
    this.#session.request(request);
    this.#lastRequested = targetTick;
    this.#socket.send(JSON.stringify(request));
  }

  stop(reason: string): void {
    if (this.error) return;
    this.error = reason;
    this.#session.clear();
    this.#socket.close();
  }

  requestResync(): void { this.stop("Lab history diverged. Reconnect to replay."); }
  async backfill(): Promise<never> {
    this.requestResync();
    throw Error(this.error);
  }
}

export function labSession(start: LabStart) {
  const world = start.blocks, rules = start.manifest.blocks;
  const url = new URL("/v1/lab/fields", location.origin);
  url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
  url.search = new URLSearchParams({ bundleId: start.bundleId, caseId: start.experiment.caseId, arm: start.experiment.arm }).toString();
  if (start.runDigest) url.searchParams.set("runDigest",start.runDigest);
  const connect = () => new WebSocket(url) as unknown as WebSocketLike;
  const transport = new LabTransport(connect(), start);
  const driver = new StreamDriver(transport);
  transport.reopen = () => {
    driver.restartLabHistory();
    return connect();
  };
  const sync = new BlockSync({
    worldId: world.worldId, rules, changeOf: blocksChangedOf(rules),
    source: {
      async blocks(id, expect) {
        if (id !== world.worldId || !expect || !("epoch" in expect)) {
          throw Error("Reconnect for a fresh lab baseline");
        }
        if (start.runDigest) {
          const blocks = transport.baseline;
          if (!blocks || blocks.epoch !== expect.epoch) throw Error("Missing verified checkpoint baseline");
          return blocks;
        }
        if (driver.store.tick !== 0) throw Error("Expected the opening export");
        return { ...world, epoch: expect.epoch, eventCursor: 1 };
      },
    },
    retry: { attempts: 1, firstDelayMillis: 0, maxDelayMillis: 0 },
  });
  sync.attach(driver);
  return { transport, driver, sync };
}
