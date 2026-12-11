import { parse, parseJSON, type BlockRules, type BlockWorld, type StreamMessage } from "@symbios/contracts";
import { blocksChangedOf } from "../blocks/events.ts";
import { BlockSync } from "../blocks/sync.ts";
import { StreamDriver, type StreamTransport } from "./driver.ts";
import type { WebSocketLike } from "./ws.ts";

const MAX_BATCH_TICKS = 3000;

/** The local weather experiment advances only on an absolute target tick.
 * Wait for the final snapshot before publishing a batch or requesting more.
 * A broken run stops, since another socket would start a different experiment. */
export class LabTransport implements StreamTransport {
  readonly #socket: WebSocketLike;
  #frames: StreamMessage[] = [];
  #epoch: string | undefined;
  #stepMillis = 100;
  #last: number | undefined;
  #waitingSince: number | undefined;
  #tick = -1;
  #target = 0;
  #seq = 1; // tick zero includes world_started
  #complete = false;
  error: string | undefined;
  speed = 1800;
  playing = true;

  constructor(socket: WebSocketLike, world: string) {
    this.#socket = socket;
    socket.onclose = () => this.stop("Lab disconnected. Restart to begin a fresh run.");
    socket.onerror = () => this.stop("Cannot connect. Start worldlab view and the lab dev server.");
    socket.onmessage = ({ data }) => {
      if (this.error) return;
      try {
        if (typeof data !== "string" || this.#complete || !this.busy) throw new Error();
        const m = parseJSON("StreamMessage", data);
        if (m.type === "hello" && !this.#epoch && m.worldId === world) {
          this.#epoch = m.epoch;
          this.#stepMillis = m.stepMillis;
        } else if (m.type === "snapshot") {
          const s = m.snapshot;
          if (s.worldId !== world || s.epoch !== this.#epoch || s.tick !== this.#target || s.revision !== s.tick + 1 ||
            s.simMillis !== s.tick * this.#stepMillis || s.eventCursor !== this.#seq) throw new Error();
          this.#complete = true;
        } else if (m.type === "event" && this.#tick >= 0) {
          const e = m.event;
          // Bound pending memory even if the final snapshot never arrives.
          const previous = this.#frames.at(-1);
          const earliest = previous?.type === "event" ? previous.event.tick : this.#tick + 1;
          if (this.#frames.length >= MAX_BATCH_TICKS || e.worldId !== world || e.tick < earliest || e.tick > this.#target ||
            e.simMillis !== e.tick * this.#stepMillis || e.seq !== this.#seq + 1) throw new Error();
          this.#seq = e.seq;
        } else throw new Error();
        this.#frames.push(m);
      } catch {
        this.stop("Invalid or incomplete lab stream. Restart the experiment.");
      }
    };
  }

  get busy(): boolean { return this.#target !== this.#tick; }

  pump(now: number): StreamMessage[] {
    if (!this.#complete) {
      if (this.busy) {
        this.#waitingSince ??= now;
        if (now - this.#waitingSince > 15000) this.stop("Lab timed out. Restart the experiment.");
      }
      return [];
    }
    this.#waitingSince = undefined;
    this.#complete = false;
    this.#tick = this.#target;
    const batch = this.#frames;
    this.#frames = [];
    return batch;
  }

  advance(now: number, ready: boolean): void {
    if (!ready || !this.playing || this.error) {
      this.#last = undefined;
      return;
    }
    if (this.busy) return;
    this.#last ??= now;
    const elapsed = now - this.#last;
    if (elapsed < 50) return;
    const ticks = Math.floor(Math.min(elapsed, 250) * this.speed / this.#stepMillis);
    if (ticks < 1) return;
    this.#last = now;
    this.#request(Math.min(ticks, MAX_BATCH_TICKS));
  }

  step(): void {
    this.playing = false;
    this.#last = undefined;
    if (!this.busy && !this.error) this.#request(1);
  }

  #request(count: number): void {
    if (this.#socket.readyState !== 1) return;
    this.#target = parse("Tick", this.#tick + count);
    this.#socket.send(JSON.stringify(this.#target));
  }

  stop(reason: string): void {
    if (this.error) return;
    this.error = reason;
    this.playing = false;
    this.#frames = [];
    this.#complete = false;
    this.#socket.close();
  }

  requestResync(): void { this.stop("Lab history diverged. Restart the experiment."); }
  async backfill(): Promise<never> {
    this.requestResync();
    throw new Error(this.error);
  }
}

export function labSession(world: BlockWorld, rules: BlockRules) {
  const url = new URL("/v1/lab/weather", location.origin);
  url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
  const transport = new LabTransport(new WebSocket(url) as unknown as WebSocketLike, world.worldId);
  const driver = new StreamDriver(transport);
  const sync = new BlockSync({
    worldId: world.worldId, rules, changeOf: blocksChangedOf(rules),
    source: {
      async blocks(id, expect) {
        // The installed export can only stand for the initial snapshot.
        if (id !== world.worldId || !expect || !("epoch" in expect) || driver.store.tick !== 0) {
          throw new Error("Restart for a fresh lab baseline");
        }
        return { ...world, epoch: expect.epoch, eventCursor: 1 };
      },
    },
    retry: { attempts: 1, firstDelayMillis: 0, maxDelayMillis: 0 },
  });
  sync.attach(driver);
  return { transport, driver, sync };
}
