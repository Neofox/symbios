import { parse, type BlocksChangedEvent } from "@symbios/contracts";
import { WorldEventFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { ObserverBlocksError } from "../../observer.ts";
import type { BlockPublication } from "../blocks/sync.ts";
import { islandBlocks } from "./island-export.ts";
import { RecordedBlocks } from "./recorded-blocks.ts";
import { REPLAY_STREAMS, replaySession } from "./replay-session.ts";

const flush = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

/** Replays a recording to its end on a simulated wall clock, letting downloads resolve between pumps. */
async function play(stream: string, rate: number, seekSeconds = 0) {
  const { world, rules } = islandBlocks();
  let wall = 0;
  const s = replaySession({ stream, world, rules, rate, seekSeconds, latencyMillis: 50, now: () => wall });
  const published: BlockPublication[] = [];
  s.sync.subscribe({ publish: (p) => published.push(p) });
  for (; wall < 200_000 && !(s.transport.done && wall > 2000); wall += 100) {
    for (const m of s.transport.pump(wall)) s.driver.receive(m, wall);
    await flush();
  }
  for (let k = 0; k < 20; k++) await flush();
  return { s, published };
}

describe("replay sessions publish the recorded block world in the stream's final epoch", () => {
  it.each(REPLAY_STREAMS.map((name) => ({ name })))("$name", async ({ name }) => {
    const { s, published } = await play(name, name === "day" ? 60 : 1);
    expect(s.stream).toBe(name);
    const last = published.at(-1);
    expect(last?.kind).toBe("baseline");
    expect(last!.store.epoch).toBe(s.driver.info.epoch);
    expect(last!.store.fingerprint).toBe(islandBlocks().world.fingerprint);
    expect(s.sync.status.state).toBe("live");
    expect(s.sync.status.epoch).toBe(s.driver.info.epoch);
    // Publications only: never a reload, so the recording never drifted from its summaries.
    expect(published.every((p) => p.kind === "baseline")).toBe(true);
    if (name === "epoch-change") expect(published.map((p) => p.store.epoch)).toEqual([...new Set(published.map((p) => p.store.epoch))]);
  }, 60_000);

  it("binds the blocks_changed decoder: a blocks_changed event reaches the store as an edit publication", async () => {
    const { s, published } = await play("island-walk", 1);
    expect(published.map((p) => p.kind)).toEqual(["baseline"]);
    const cursor = s.sync.status.eventCursor!;
    // No recording carries a block edit yet: the runtime's dig fixture, re-sequenced after the recording.
    const dig = parse("WorldEvent", { ...structuredClone(WorldEventFixtures["blocks-changed-dig"]!), seq: cursor + 1 });
    const b = (dig.payload as BlocksChangedEvent).changes[0]!.b;
    expect(s.sync.store!.materialAt(b)).toBe(s.sync.store!.materials.indexOf("stone"));
    s.driver.receive({ type: "event", event: dig }, 300_000);
    const edit = published.at(-1)!;
    expect(edit.kind).toBe("edit");
    expect(edit.previous).toBe(published[0]!.store);
    expect(edit.store).toBe(s.sync.store);
    expect(edit.changedChunks).toEqual([1489]);
    expect(edit.store.materialAt(b)).toBe(0);
    expect(s.sync.status).toMatchObject({ state: "live", eventCursor: cursor + 1, blockRevision: cursor + 1 });
  }, 60_000);

  it("seeks into the day and still publishes once", async () => {
    const { s, published } = await play("day", 60, 300);
    expect(published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(s.sync.status).toMatchObject({ state: "live", downloads: 1 });
  }, 60_000);
});

describe("RecordedBlocks", () => {
  const { world } = islandBlocks();
  const recorded = () => {
    const r = new RecordedBlocks(world, ["ep_0bday0000000000000000000001"]);
    let summary: ((epoch: string, cursor: number) => void) | undefined;
    r.attach({
      info: { phase: "connecting", detail: "", epoch: undefined, revision: undefined, eventCursor: 0, lastMessageWallMillis: 0, resyncCount: 0, backfillCount: 0 },
      addListener: (l) => {
        summary = (e, c) => l.blockSummary?.(e, c, { revision: 0, fingerprint: world.fingerprint }, 0);
        return () => {};
      },
    });
    return { r, summary: summary! };
  };

  it("stamps the export with the asked epoch and the newest summary's cursor, read when it answers", async () => {
    const { r, summary } = recorded();
    summary("ep_0bday0000000000000000000001", 3);
    const reply = r.blocks("wld_island", { epoch: "ep_0bday0000000000000000000001" });
    summary("ep_0bday0000000000000000000001", 7);
    const got = await reply;
    expect([got.epoch, got.eventCursor, got.fingerprint]).toEqual(["ep_0bday0000000000000000000001", 7, world.fingerprint]);
    expect(got.chunks).toBe(world.chunks);
  });

  it("is unreachable from live recovery: another epoch, a recording expectation or another world is refused", async () => {
    const { r, summary } = recorded();
    summary("ep_0bday0000000000000000000001", 3);
    await expect(r.blocks("wld_island", { epoch: "ep_01jf8yzz7q3m2w4k6t8v0b2n4p" })).rejects.toThrow(/not one of this recording's/);
    await expect(r.blocks("wld_island", { recording: true })).rejects.toBeInstanceOf(ObserverBlocksError);
    await expect(r.blocks("wld_island")).rejects.toBeInstanceOf(ObserverBlocksError);
    await expect(r.blocks("wld_other", { epoch: "ep_0bday0000000000000000000001" })).rejects.toMatchObject({ reason: "world" });
  });

  it("refuses a world that already carries an epoch", () => {
    expect(() => new RecordedBlocks({ ...world, epoch: "ep_0bday0000000000000000000001" }, [])).toThrow(/no epoch/);
  });
});
