import type { BlockSummary, BlocksChangedEvent } from "@symbios/contracts";
import { streamFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import type { BlockPublication } from "../blocks/sync.ts";
import { islandBlocks } from "./island-export.ts";
import { REPLAY_STREAMS, replaySession } from "./replay-session.ts";

const flush = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

/**
 * Replays a recording to its end on a simulated wall clock, letting downloads resolve between pumps.
 * The clock waits for a download in flight, so a slow machine never folds a recorded edit into the
 * baseline.
 */
async function play(stream: string, rate: number, seekSeconds = 0) {
  const { world, rules } = islandBlocks();
  let wall = 0;
  const s = replaySession({ stream, world, rules, rate, seekSeconds, latencyMillis: 50, now: () => wall });
  const published: BlockPublication[] = [];
  s.sync.subscribe({ publish: (p) => published.push(p) });
  for (; wall < 200_000 && !(s.transport.done && wall > 2000); wall += 100) {
    for (const m of s.transport.pump(wall)) s.driver.receive(m, wall);
    await flush();
    for (let k = 0; k < 200 && s.sync.status.state === "loading" && s.sync.status.downloads > 0; k++) await flush();
  }
  for (let k = 0; k < 20; k++) await flush();
  return { s, published };
}

/** The recording's block edits, and the block summary it ends on (the export's when it edits nothing). */
function recordedEdits(name: string): { edits: number; final: BlockSummary } {
  const messages = streamFixtures[name] ?? [];
  const summaries = messages.flatMap((m) => (m.type === "heartbeat" ? [m.blocks] : m.type === "snapshot" ? [m.snapshot.blocks] : []));
  const edits = messages.filter((m) => m.type === "event" && m.event.payload.type === "blocks_changed").length;
  return { edits, final: summaries.at(-1) ?? { revision: 0, fingerprint: islandBlocks().world.fingerprint } };
}

describe("replay sessions publish the recorded block world in the stream's final epoch", () => {
  it.each(REPLAY_STREAMS.map((name) => ({ name })))("$name", async ({ name }) => {
    const { s, published } = await play(name, name === "day" ? 60 : 1);
    expect(s.stream).toBe(name);
    const { edits, final } = recordedEdits(name);
    const last = published.at(-1);
    expect(last?.kind).toBe(edits > 0 ? "edit" : "baseline");
    expect(last!.store.epoch).toBe(s.driver.info.epoch);
    expect(last!.store.fingerprint).toBe(final.fingerprint);
    expect(s.sync.status.state).toBe("live");
    expect(s.sync.status.epoch).toBe(s.driver.info.epoch);
    // A baseline, then the recorded edits one by one; never a reload, so the recording never
    // drifted from its summaries.
    expect(published[0]?.kind).toBe("baseline");
    expect(published.filter((p) => p.kind === "edit")).toHaveLength(edits);
    expect(published.filter((p) => p.kind === "reload")).toEqual([]);
    if (edits > 0) expect(s.sync.status.downloads).toBe(1);
    if (name === "epoch-change") expect(published.map((p) => p.store.epoch)).toEqual([...new Set(published.map((p) => p.store.epoch))]);
  }, 60_000);

  it("binds the blocks_changed decoder: build-a-wall's recorded edits reach the store as edit publications", async () => {
    const { s, published } = await play("build-a-wall", 1);
    expect(published.map((p) => p.kind)).toEqual(["baseline", "edit", "edit", "edit", "edit"]);
    const recorded = streamFixtures["build-a-wall"]!.flatMap((m) => (m.type === "event" && m.event.payload.type === "blocks_changed" ? [m.event] : []));
    for (const [k, event] of recorded.entries()) {
      const edit = published[k + 1]!;
      const payload = event.payload as BlocksChangedEvent;
      expect(edit.previous).toBe(published[k]!.store);
      expect(edit.store.eventCursor).toBe(event.seq);
      expect(edit.changedChunks).toEqual(payload.chunks.map((c) => c.c));
      expect(edit.changedCells).toEqual(payload.changes.map((c) => c.b));
      for (const c of payload.changes) expect(edit.store.materials[edit.store.materialAt(c.b)]).toBe(c.to);
    }
    expect(s.sync.store).toBe(published.at(-1)!.store);
    expect(s.sync.status).toMatchObject({ state: "live", eventCursor: 49, blockRevision: 48, downloads: 1 });
  }, 60_000);

  it("seeks into the day and still publishes once", async () => {
    const { s, published } = await play("day", 60, 300);
    expect(published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(s.sync.status).toMatchObject({ state: "live", downloads: 1 });
  }, 60_000);
});
