import { streamFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { ObserverBlocksError } from "../../observer.ts";
import { blocksChangedOf } from "../blocks/events.ts";
import { BlockSync, type BlockPublication } from "../blocks/sync.ts";
import { StreamDriver } from "../stream/driver.ts";
import { ReplayTransport } from "../stream/replay.ts";
import { islandBlocks } from "./island-export.ts";
import { RecordedBlocks } from "./recorded-blocks.ts";

const flush = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

describe("RecordedBlocks", () => {
  const { world } = islandBlocks();
  const recorded = () => {
    const r = new RecordedBlocks(world, ["ep_0bday0000000000000000000001"], undefined);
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
    expect(() => new RecordedBlocks({ ...world, epoch: "ep_0bday0000000000000000000001" }, [], undefined)).toThrow(/no epoch/);
  });

  it("finds a recording's first block edit", () => {
    expect(RecordedBlocks.firstEditOf(streamFixtures["build-a-wall"]!)).toBe(42);
    expect(RecordedBlocks.firstEditOf(streamFixtures["dig-a-hole"]!)).toBe(42);
    // island-walk's events change no block.
    expect(RecordedBlocks.firstEditOf(streamFixtures["island-walk"]!)).toBeUndefined();
  });

  it("serves the export at the cursor before the first recorded edit", async () => {
    const messages = streamFixtures["build-a-wall"]!;
    const firstEditSeq = RecordedBlocks.firstEditOf(messages)!;
    const epoch = RecordedBlocks.epochsOf(messages)[0]!;
    const r = new RecordedBlocks(world, [epoch], firstEditSeq);
    let summary: ((cursor: number) => void) | undefined;
    r.attach({
      info: { phase: "connecting", detail: "", epoch: undefined, revision: undefined, eventCursor: 0, lastMessageWallMillis: 0, resyncCount: 0, backfillCount: 0 },
      addListener: (l) => {
        summary = (c) => l.blockSummary?.(epoch, c, { revision: 0, fingerprint: world.fingerprint }, 0);
        return () => {};
      },
    });
    // The snapshot's summary, then the heartbeat after the edits: the download is asked after both.
    summary!(41);
    summary!(49);
    const got = await r.blocks("wld_island", { epoch });
    expect([got.epoch, got.eventCursor, got.fingerprint]).toEqual([epoch, firstEditSeq - 1, world.fingerprint]);
    // Before the first edit's cursor is reached, the newest summary's cursor still applies.
    const early = new RecordedBlocks(world, [epoch], firstEditSeq);
    early.attach({ info: { phase: "connecting", detail: "", epoch: undefined, revision: undefined, eventCursor: 0, lastMessageWallMillis: 0, resyncCount: 0, backfillCount: 0 }, addListener: (l) => {
      l.blockSummary?.(epoch, 30, { revision: 0, fingerprint: world.fingerprint }, 0);
      return () => {};
    } });
    expect((await early.blocks("wld_island", { epoch })).eventCursor).toBe(30);
  });

  it("a BlockSync on build-a-wall, its download asked after every edit arrived, ends on the post-edit store with zero reloads", async () => {
    const { rules } = islandBlocks();
    const messages = streamFixtures["build-a-wall"]!;
    const transport = new ReplayTransport(messages);
    const driver = new StreamDriver(transport);
    const blocks = new RecordedBlocks(world, RecordedBlocks.epochsOf(messages), RecordedBlocks.firstEditOf(messages));
    const sync = new BlockSync({ worldId: world.worldId, rules, source: blocks, changeOf: blocksChangedOf(rules) });
    blocks.attach(driver);
    sync.attach(driver);
    const published: BlockPublication[] = [];
    sync.subscribe({ publish: (p) => published.push(p) });
    // The whole recording at once: the download is answered after its last heartbeat.
    for (const wall of [0, 1e9]) for (const m of transport.pump(wall)) driver.receive(m, wall);
    for (let k = 0; k < 200 && sync.status.state !== "live"; k++) await flush();
    const last = messages.at(-1)!;
    if (last.type !== "heartbeat") throw new Error("build-a-wall must end on a heartbeat");
    expect(published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(published[0]!.store.fingerprint).toBe(last.blocks.fingerprint);
    expect(published[0]!.store.fingerprint).not.toBe(world.fingerprint);
    expect(sync.status).toMatchObject({ state: "live", eventCursor: 49, blockRevision: 48, downloads: 1 });
  });
});
