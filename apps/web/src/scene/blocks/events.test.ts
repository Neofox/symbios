import { parse, type BlocksChangedEvent, type WorldEvent, type WorldEventPayload } from "@symbios/contracts";
import { WorldEventFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { islandBlocks } from "../fixtures/island-export.ts";
import { blocksChangedOf } from "./events.ts";
import { BlockMismatchError, BlockStore } from "./store.ts";
import { Authority, tinyRules } from "./test-authority.ts";

/** A contract-valid event of the tiny world carrying `payload`. */
const event = (seq: number, payload: WorldEventPayload): WorldEvent =>
  parse("WorldEvent", { seq, worldId: "wld_tiny", tick: 120, simMillis: 12_000, wallUnixMillis: 0, actorId: "ent_000001", subjectIds: ["ent_000001"], payload });

const blocksChanged = (over: Partial<BlocksChangedEvent> = {}): BlocksChangedEvent => ({
  type: "blocks_changed",
  cause: "dig",
  changes: [],
  chunks: [],
  scenery: [],
  water: { bodies: [], removed: [] },
  ...over,
});

const FINGERPRINT = "0123456789abcdef";

describe("blocksChangedOf", () => {
  const rules = tinyRules();
  const index = (slug: string) => rules.materials.findIndex((m) => m.slug === slug);
  const b = { x: 20, y: 9, z: 22 };

  it("decodes blocks_changed into ordered writes", () => {
    const e = event(12, blocksChanged({
      changes: [{ b, from: "stone", to: "air", wet: false }],
      chunks: [{ c: 3, fingerprint: FINGERPRINT }],
      scenery: [{ id: "scn_000001", cleared: true, gathersLeft: 0 }],
    }));
    expect(blocksChangedOf(rules)(e)).toEqual({
      cells: [{ pos: b, from: index("stone"), to: 0 }],
      wet: [{ pos: b, wet: false }],
      chunks: [{ i: 3, revision: 12, fingerprint: FINGERPRINT }],
      bodies: [],
      removedBodies: [],
      scenery: [{ id: "scn_000001", cleared: true }],
    });
  });

  it("keeps the event's order of changes, wet bits and water", () => {
    const c = { x: 21, y: 9, z: 22 };
    const e = event(13, blocksChanged({
      cause: "build",
      changes: [
        { b: c, from: "air", to: "cobble", wet: false },
        { b, from: "grass", to: "dirt", wet: true },
      ],
      chunks: [{ c: 3, fingerprint: FINGERPRINT }],
      water: { bodies: [], removed: ["wb_pool"] },
    }));
    const change = blocksChangedOf(rules)(e)!;
    expect(change.cells).toEqual([{ pos: c, from: 0, to: index("cobble") }, { pos: b, from: index("grass"), to: index("dirt") }]);
    expect(change.wet).toEqual([{ pos: c, wet: false }, { pos: b, wet: true }]);
    expect(change.removedBodies).toEqual(["wb_pool"]);
  });

  it("decodes snow_cover_changed into a change that only moves snow, and ice into body records", () => {
    const patches = [{ x: 8, z: 12, level: 1 }, { x: 8, z: 16, level: 0 }];
    expect(blocksChangedOf(rules)(event(14, { type: "snow_cover_changed", patches }))).toEqual({
      cells: [], wet: [], chunks: [], bodies: [], removedBodies: [], scenery: [], snow: patches, snowOnly: true,
    });
    const pool = { id: "wb_pool", kind: "pool" as const, anchor: b, levelMm: 4000, volumeLiters: 10, falls: [], frozen: true as const };
    const ice = blocksChangedOf(rules)(event(15, blocksChanged({ cause: "ice", water: { bodies: [pool], removed: [] } })))!;
    expect(ice.bodies).toEqual([pool]);
    expect(ice.snowOnly).toBeUndefined();
    expect(ice.snow).toBeUndefined();
  });

  it("other payloads decode to undefined", () => {
    const decode = blocksChangedOf(rules);
    const others = Object.entries(WorldEventFixtures).filter(([, e]) => e.payload.type !== "blocks_changed" && e.payload.type !== "snow_cover_changed");
    expect(others.length).toBeGreaterThan(3);
    for (const [name, e] of others) expect(decode(e), name).toBeUndefined();
  });

  it("an unknown material slug throws, which leads to a reload", () => {
    const decode = blocksChangedOf(rules);
    const to = event(14, blocksChanged({ changes: [{ b, from: "stone", to: "unobtainium", wet: false }], chunks: [{ c: 3, fingerprint: FINGERPRINT }] }));
    expect(() => decode(to)).toThrow(/event 14: change 0: unknown material "unobtainium"/);
    const from = event(15, blocksChanged({ changes: [{ b, from: "unobtainium", to: "air", wet: false }], chunks: [{ c: 3, fingerprint: FINGERPRINT }] }));
    expect(() => decode(from)).toThrow(/event 15: change 0: unknown material "unobtainium"/);
  });

  it("decodes body on a cell that becomes water", () => {
    // Plan 5, V1 and I19: a change that makes a cell liquid names its body; nothing else does.
    const decode = blocksChangedOf(rules);
    const e = event(16, blocksChanged({
      cause: "flow",
      changes: [
        { b, from: "air", to: "water", wet: false, body: "wb_pool" },
        { b: { x: 20, y: 8, z: 22 }, from: "dirt", to: "dirt", wet: true },
        { b: { x: 21, y: 9, z: 22 }, from: "water", to: "air", wet: false },
      ],
      chunks: [{ c: 3, fingerprint: FINGERPRINT }],
    }));
    const change = decode(e)!;
    expect(change.cells).toEqual([
      { pos: b, from: 0, to: index("water"), body: "wb_pool" },
      { pos: { x: 20, y: 8, z: 22 }, from: index("dirt"), to: index("dirt") },
      { pos: { x: 21, y: 9, z: 22 }, from: index("water"), to: 0 },
    ]);
    expect(change.cells.map((c) => "body" in c)).toEqual([true, false, false]);

    // A new water cell without a body is unreadable: the sync reloads.
    const bare = event(17, blocksChanged({ cause: "flow", changes: [{ b, from: "air", to: "water", wet: false }], chunks: [{ c: 3, fingerprint: FINGERPRINT }] }));
    expect(() => decode(bare)).toThrow(/event 17: change 0: \(20,9,22\) becomes "water" but names no body/);
  });

  it("a body on a change that does not make a cell liquid is unreadable", () => {
    // I19: `body` is present exactly when a change makes a cell liquid; the sync then reloads.
    const decode = blocksChangedOf(rules);
    const cases = [
      { from: "water", to: "air", wet: false }, // a drain
      { from: "dirt", to: "dirt", wet: true }, // a wet-only flip
      { from: "water", to: "water", wet: false }, // liquid before and after
      { from: "dirt", to: "cobble", wet: false }, // a build
    ];
    cases.forEach((c, k) => {
      const e = event(20 + k, blocksChanged({ cause: "flow", changes: [{ b, ...c, body: "wb_pool" }], chunks: [{ c: 3, fingerprint: FINGERPRINT }] }));
      expect(() => decode(e), `${c.from} -> ${c.to}`).toThrow(new RegExp(`event ${20 + k}: change 0: \\(20,9,22\\) names body "wb_pool" but does not become liquid`));
    });
  });

  it("applies the runtime's dig and build fixtures onto the island export", () => {
    // Review focus 3: the Go-produced events, verified by their chunk stamps on the TypeScript store.
    const { store, rules: island } = islandBlocks();
    const decode = blocksChangedOf(island);
    const digEvent = WorldEventFixtures["blocks-changed-dig"]!;
    const buildEvent = WorldEventFixtures["blocks-changed-build"]!;
    const digPayload = digEvent.payload as BlocksChangedEvent;
    const buildPayload = buildEvent.payload as BlocksChangedEvent;
    const dug = digPayload.changes[0]!.b;
    const built = buildPayload.changes[0]!.b;
    const stone = store.materials.indexOf("stone");
    const chunk = store.chunkIndexAt(dug);
    expect([digPayload.chunks, buildPayload.chunks].map((cs) => cs.map((c) => c.c))).toEqual([[chunk], [chunk]]);
    expect(store.materialAt(dug)).toBe(stone);
    expect(store.materialAt(built)).toBe(0);

    const afterDig = store.applyChange(decode(digEvent)!, digEvent.seq);
    expect(afterDig.store.materialAt(dug)).toBe(0);
    expect(afterDig.changedChunks).toEqual([chunk]);
    expect(afterDig.store.chunkRevision(chunk)).toBe(4);
    expect(afterDig.store.chunkFingerprint(chunk)).toBe(digPayload.chunks[0]!.fingerprint);

    const afterBuild = afterDig.store.applyChange(decode(buildEvent)!, buildEvent.seq);
    const s = afterBuild.store;
    expect(s.materialAt(built)).toBe(stone);
    expect(s.materialAt(dug)).toBe(0);
    expect(s.chunkRevision(chunk)).toBe(9);
    expect(s.chunkFingerprint(chunk)).toBe(buildPayload.chunks[0]!.fingerprint);
    expect(s.eventCursor).toBe(9);

    // A replay is refused whole: the same event by its seq, its payload at a later seq by the prior value.
    const fingerprint = s.chunkFingerprint(chunk);
    expect(() => s.applyChange(decode(digEvent)!, digEvent.seq)).toThrow(BlockMismatchError);
    expect(() => s.applyChange(decode(digEvent)!, digEvent.seq)).toThrow(/seq 4 is not after the store's cursor 9/);
    const again = parse("WorldEvent", { ...structuredClone(digEvent), seq: 10 });
    expect(() => s.applyChange(decode(again)!, 10)).toThrow(BlockMismatchError);
    expect(() => s.applyChange(decode(again)!, 10)).toThrow(/is "air", the change expects "stone"/);
    expect([s.eventCursor, s.chunkRevision(chunk), s.chunkFingerprint(chunk), s.materialAt(dug), s.materialAt(built)]).toEqual([9, 9, fingerprint, 0, stone]);
  });
});

it("keeps the last gather as an explicit zero in both the edit and the fresh download", () => {
  const a = new Authority();
  const rules = tinyRules();
  const id = a.props[0]!.id;
  a.props[0]!.gathersLeft = 1;
  const before = BlockStore.fromFull(a.download(), rules);
  const last = parse("WorldEvent", a.event(1, {
    cause: "gather", scenery: [{ id, cleared: false, gathersLeft: 0 }],
  }));
  const change = blocksChangedOf(rules)(last)!;
  const next = before.applyChange(change, last.seq).store;
  const fresh = BlockStore.fromFull(a.download(), rules);
  expect(next.props[0]!.gathersLeft).toBe(0);
  expect(next.props).toEqual(fresh.props);
  expect(next.fingerprint).toBe(fresh.fingerprint);
  expect(next.fingerprint).not.toBe(before.fingerprint);
});

it("rejects a mixed eat and terrain event even when decoded outside a batch", () => {
  const plants = { part: 0, parts: 1, upserts: [], removed: ["ent_000010"] };
  const mixed = blocksChanged({ cause: "eat", plants, water: { bodies: [], removed: ["wb_pool"] } });
  expect(() => blocksChangedOf(tinyRules())(event(1, mixed))).toThrow(/mixed/i);
});

it("preserves dyed blocks across build, dig, rebuild, replay and fresh download", () => {
  const a = new Authority();
  const rules = tinyRules();
  const opening = BlockStore.fromFull(a.download(), rules);
  const pos = { x: 20, y: 15, z: 22 };
  const events = ["dyed_plank", "air", "dyed_plank", "yellow_tile"].map((to, i) =>
    parse("WorldEvent", a.event(i + 1, { cause: to === "air" ? "dig" : "build",
      cells: [{ pos: { ...pos, x: i === 3 ? 21 : 20 }, to }] })));
  const decode = blocksChangedOf(rules);
  const replay = () => events.reduce((s, e) => s.applyChange(decode(e)!, e.seq).store, opening);
  const fresh = BlockStore.fromFull(a.download(), rules);
  const built = replay();
  expect(built.materialAt(pos)).toBe(a.material("dyed_plank"));
  expect(built.materialAt({ ...pos, x: 21 })).toBe(a.material("yellow_tile"));
  expect(built.fingerprint).toBe(fresh.fingerprint);
  expect(replay().fingerprint).toBe(fresh.fingerprint);
});
