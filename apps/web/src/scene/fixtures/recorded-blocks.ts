import { parse, type BlockWorld, type Epoch, type StreamMessage, type WorldId } from "@symbios/contracts";
import { ObserverBlocksError, type BlocksExpectation } from "../../observer.ts";
import type { BlockSource, BlockStream } from "../blocks/sync.ts";
import { measure, timed } from "../timing.ts";

/** Where the replay page finds the frozen starting-world export (assets/runtime is the site root). */
export const RECORDED_WORLD_PATH = "world/island.blocks.json.gz";

/** Keep the source selector available without downloading the recordings on the live island. */
export const REPLAY_STREAMS = ["day", "island-walk", "revision-gap", "epoch-change", "dig-a-hole", "build-a-wall", "breach-the-lake"] as const;

/**
 * The block download of a recorded stream: a fixture adapter, used by replay only.
 *
 * A recording (the synthetic day, the contract stream fixtures) has no runtime to download blocks
 * from. Its summaries name the frozen starting export's fingerprint until its first block edit, so
 * this adapter serves that export as the download of a recorded epoch: the export's bytes, stamped
 * with the epoch the sync asks for and the event cursor of the newest summary of that epoch, read
 * when the reply is made, but never past the event before the recording's first `blocks_changed`.
 * The export is the block state at every cursor up to that event; the sync replays the recorded
 * edits after it (BlockSync keeps the events delivered after its download's cursor).
 *
 * A recovery that asks from a cursor at or past the first edit (a reload once edits were drawn)
 * cannot be answered: the export is older than what it must reflect, and the sync refuses it.
 *
 * It is unreachable from live recovery: it answers only the explicit epochs of its recording, and
 * the live page never constructs it. BlockSync still verifies everything it serves.
 */
export class RecordedBlocks implements BlockSource {
  readonly #world: BlockWorld;
  readonly #epochs: ReadonlySet<Epoch>;
  readonly #latest = new Map<Epoch, number>();
  /** The newest cursor the export stands for: the event before the first recorded edit. */
  readonly #exportCursor: number;

  /** `firstEditSeq`: the recording's first block edit (firstEditOf), undefined when it has none. */
  constructor(world: BlockWorld, epochs: Iterable<Epoch>, firstEditSeq: number | undefined) {
    if (world.epoch !== undefined) throw new Error("RecordedBlocks serves the frozen export, which carries no epoch");
    this.#world = world;
    this.#epochs = new Set(epochs);
    this.#exportCursor = firstEditSeq === undefined ? Infinity : firstEditSeq - 1;
  }

  /** The seq of a recording's first `blocks_changed` event, or undefined when it edits no block. */
  static firstEditOf(messages: readonly StreamMessage[]): number | undefined {
    let first: number | undefined;
    for (const m of messages) {
      if (m.type !== "event" || m.event.payload.type !== "blocks_changed") continue;
      if (first === undefined || m.event.seq < first) first = m.event.seq;
    }
    return first;
  }

  /** Every epoch a recording names (hello, snapshot, delta and heartbeat), plus extras. */
  static epochsOf(messages: readonly StreamMessage[], ...extra: Epoch[]): Epoch[] {
    const out = new Set<Epoch>(extra);
    for (const m of messages) {
      if (m.type === "hello" || m.type === "heartbeat") out.add(m.epoch);
      else if (m.type === "snapshot") out.add(m.snapshot.epoch);
      else if (m.type === "delta") out.add(m.delta.epoch);
    }
    return [...out];
  }

  /** Follows the stream's accepted summaries. Attach before the stream delivers anything. */
  attach(stream: BlockStream): () => void {
    return stream.addListener({
      blockSummary: (epoch, cursor) => {
        if (cursor >= (this.#latest.get(epoch) ?? -1)) this.#latest.set(epoch, cursor);
      },
    });
  }

  async blocks(worldId: WorldId, expect?: BlocksExpectation): Promise<BlockWorld> {
    await Promise.resolve(); // answered later, like a request
    if (worldId !== this.#world.worldId) throw new ObserverBlocksError("world", `the recording holds ${this.#world.worldId}, not ${worldId}`);
    if (expect === undefined || "recording" in expect) throw new ObserverBlocksError("epoch", "a recorded download answers a recorded stream's epoch only");
    if (!this.#epochs.has(expect.epoch)) {
      throw new ObserverBlocksError("epoch", `epoch ${expect.epoch} is not one of this recording's: live recovery never reads the fixture`);
    }
    const latest = this.#latest.get(expect.epoch);
    if (latest === undefined) throw new ObserverBlocksError("epoch", `no summary of recorded epoch ${expect.epoch} yet`);
    return { ...this.#world, epoch: expect.epoch, eventCursor: Math.min(latest, this.#exportCursor) };
  }
}

/**
 * Fetches the frozen export (browser or Node) and validates it. The file is gzip; a server that
 * already decoded it (Content-Encoding) hands over plain JSON, which is read as is.
 */
export async function fetchRecordedWorld(url: string, fetchImpl: typeof fetch = (input, init) => fetch(input, init)): Promise<BlockWorld> {
  const start = performance.now();
  const res = await fetchImpl(url);
  if (!res.ok) throw new Error(`recorded block world: HTTP ${res.status} for ${url}`);
  let bytes = new Uint8Array(await res.arrayBuffer());
  if (bytes[0] === 0x1f && bytes[1] === 0x8b) {
    const stream = new Blob([bytes]).stream().pipeThrough(new DecompressionStream("gzip"));
    bytes = new Uint8Array(await new Response(stream).arrayBuffer());
  }
  measure("blocks fetch", start);
  const json: unknown = timed("blocks json", () => JSON.parse(new TextDecoder().decode(bytes)));
  const world = timed("blocks schema", () => parse("BlockWorld", json));
  if (world.epoch !== undefined) throw new Error("recorded block world: the export must carry no epoch");
  return world;
}
