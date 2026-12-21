import {
  airFingerprint,
  CHUNK_CELLS,
  chunkFingerprint,
  decodeRuns,
  encodeRuns,
  encodeWet,
  parse,
  worldFingerprint,
  type BlockChunk,
  type BlocksChangedEvent,
  type BlockRules,
  type BlockWorld,
  type PublicPlant,
  type WorldEvent,
} from "@symbios/contracts";
import { WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { StreamDriver } from "../stream/driver.ts";
import { BlockSync } from "./sync.ts";
import { readFileSync } from "node:fs";
import { gunzipSync } from "node:zlib";
import { describe, expect, it } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import tinyJson from "../../../../../contracts/v1/fixtures/valid/BlockWorld/tiny.json" with { type: "json" };
import vectors from "../../../../../tests/contracts/testdata/block-vectors.json" with { type: "json" };
import { blocksChangedOf } from "./events.ts";
import { BlockMismatchError, BlockStore, sameBody, sameSurface } from "./store.ts";
import { Authority, breachThePond, buildAWall, digAHole, digBesideTheSpring, springSpreads, tinyRules as authorityRules } from "./test-authority.ts";
import { body, fixture, floor } from "./test-fixture.ts";

const TINY_FINGERPRINT = "c28c708d4ca52985";
const islandRules = (): BlockRules => structuredClone(parse("WorldManifest", islandManifest).blocks);
const tiny = (): BlockWorld => parse("BlockWorld", structuredClone(tinyJson));
/** The island's material table with tiny's own volume, as the contract tests do. */
const tinyRules = (w: BlockWorld = tiny()): BlockRules => {
  const r = islandRules();
  r.volume = structuredClone(w.volume);
  return r;
};

/** Recomputes the world fingerprint after a test edited chunks or bodies (chunk hashes stay as given). */
function reseal(w: BlockWorld): BlockWorld {
  const n = (w.volume.size.x / 16) * (w.volume.size.y / 16) * (w.volume.size.z / 16);
  const fps: string[] = new Array<string>(n).fill("");
  for (const c of w.chunks) fps[c.i] = c.fingerprint;
  w.fingerprint = worldFingerprint(fps, w.water, w.props, w.plants);
  return w;
}

const airChunk = (i: number, revision: number): BlockChunk => ({
  i,
  revision,
  fingerprint: airFingerprint(),
  data: encodeRuns(new Uint16Array(4096)),
});

/** Tiny with chunk `i` turned into air, kept explicitly (at `revision`) or omitted. */
function withAir(i: number, revision: number, omit: boolean): BlockWorld {
  const w = tiny();
  const at = w.chunks.findIndex((c) => c.i === i);
  if (omit) w.chunks.splice(at, 1);
  else w.chunks[at] = airChunk(i, revision);
  return reseal(w);
}

describe("BlockStore.fromFull", () => {
  it("loads the tiny fixture and keeps its fingerprint", () => {
    const w = tiny();
    expect(w.fingerprint).toBe(TINY_FINGERPRINT);
    const s = BlockStore.fromFull(w, tinyRules(w));
    expect(s.fingerprint).toBe(TINY_FINGERPRINT);
    expect(s.worldId).toBe("wld_tiny");
    expect(s.chunkGrid).toEqual({ x: 2, y: 1, z: 2 });
    expect(s.chunkCount).toBe(4);
    expect(s.water.map((b) => b.id)).toEqual(["wb_pool", "wb_sea", "wb_spring"]);
    expect(s.waterBody("wb_sea")?.levelMm).toBe(375);
    expect(s.scatterSeed).toBe(w.scatterSeed);
    expect(s.props).toEqual(w.props);
  });

  it("reads cells and wet bits the way the codec wrote them", () => {
    const w = tiny();
    const s = BlockStore.fromFull(w, tinyRules(w));
    let wetSeen = 0;
    for (const c of w.chunks) {
      const values = decodeRuns(c.data, w.materials.length);
      const cx = c.i % 2, cz = Math.floor(c.i / 2) % 2, cy = Math.floor(c.i / 4);
      for (let i = 0; i < 4096; i += 7) {
        const pos = { x: cx * 16 + (i & 15), y: cy * 16 + (i >> 8), z: cz * 16 + ((i >> 4) & 15) };
        expect(s.materialAt(pos)).toBe(values[i]);
        if (s.wetAt(pos)) wetSeen++;
      }
      expect(s.chunkFingerprint(c.i)).toBe(c.fingerprint);
      expect(s.chunkRevision(c.i)).toBe(c.revision);
      expect(s.chunkIndexAt({ x: cx * 16, y: cy * 16, z: cz * 16 })).toBe(c.i);
    }
    expect(wetSeen).toBeGreaterThan(0);
  });

  it("throws outside the volume and for fractional blocks", () => {
    const w = tiny();
    const s = BlockStore.fromFull(w, tinyRules(w));
    expect(s.contains({ x: 31, y: 15, z: 31 })).toBe(true);
    for (const pos of [{ x: -1, y: 0, z: 0 }, { x: 32, y: 0, z: 0 }, { x: 0, y: 16, z: 0 }, { x: 0.5, y: 0, z: 0 }]) {
      expect(() => s.materialAt(pos)).toThrow(RangeError);
      expect(() => s.wetAt(pos)).toThrow(RangeError);
    }
    expect(() => s.chunk(4)).toThrow(RangeError);
  });

  it("keeps uniform chunks as one value", () => {
    const w = withAir(3, 0, false);
    const s = BlockStore.fromFull(w, tinyRules(w));
    expect(s.isPresent(3)).toBe(false); // revision-zero dry air is omittable, so it costs nothing
    expect(s.chunk(3).uniform).toBe(0);
    expect(s.chunk(3).cells).toBeUndefined();
    const solid = s.chunk(0);
    expect(solid.uniform).toBeUndefined();
    expect(solid.cells).toHaveLength(4096);
  });

  it("keeps explicit revised air, and treats an omitted chunk as air at revision zero", () => {
    const revised = withAir(3, 5, false);
    const a = BlockStore.fromFull(revised, tinyRules(revised));
    expect(a.isPresent(3)).toBe(true);
    expect(a.chunk(3)).toMatchObject({ revision: 5, uniform: 0, wet: null, fingerprint: airFingerprint() });
    expect(a.materialAt({ x: 16, y: 3, z: 16 })).toBe(0);

    const omitted = withAir(3, 0, true);
    const b = BlockStore.fromFull(omitted, tinyRules(omitted));
    expect(b.isPresent(3)).toBe(false);
    expect(b.chunk(3)).toMatchObject({ revision: 0, uniform: 0, wet: null });
    expect(b.chunkFingerprint(3)).toBe(airFingerprint());
    // Omitted and explicit revision-zero air hash identically, so the two worlds agree.
    expect(BlockStore.fromFull(withAir(3, 0, false), tinyRules()).fingerprint).toBe(b.fingerprint);
  });

  it("hashes unassigned slots as omitted chunks", () => {
    // Chunk 2, before the present chunk 3: omitting chunk 1 would take the water at (16,12,15)
    // and leave chunk 3's wet dirt (16,12,16) with no water face-neighbour (plan 5, W8).
    const w = withAir(2, 0, true);
    const s = BlockStore.fromFull(w, tinyRules(w));
    expect(s.fingerprint).toBe(w.fingerprint);
  });

  const reject: [string, (w: BlockWorld) => void, RegExp][] = [
    ["a corrupt chunk fingerprint", (w) => { w.chunks[0]!.fingerprint = "0000000000000000"; }, /chunk 0: fingerprint is "0000000000000000"/],
    ["a corrupt world fingerprint", (w) => { w.fingerprint = "0000000000000000"; }, /world fingerprint is "0000000000000000"/],
    ["a chunk edited without its fingerprint", (w) => {
      const v = decodeRuns(w.chunks[0]!.data, w.materials.length);
      v[0] = v[0] === 1 ? 3 : 1;
      w.chunks[0]!.data = encodeRuns(v);
    }, /chunk 0: fingerprint/],
    ["bad wet data", (w) => { w.chunks[0]!.wet = "AAAA"; }, /chunk 0: wet:/],
    ["wet bits on a non-wettable material", (w) => {
      const c = w.chunks[0]!;
      const v = decodeRuns(c.data, w.materials.length);
      const wet = new Uint8Array(512);
      wet[0] = 1; // cell 0 is bedrock
      expect(v[0]).toBe(1);
      c.wet = encodeWet(wet);
    }, /chunk 0: wet cell \(0,0,0\) is "bedrock", which is not wettable/],
    ["materials in the wrong order", (w) => { [w.materials[3], w.materials[4]] = [w.materials[4]!, w.materials[3]!]; }, /materials\[3\] is "meadow_grass", the rules say "grass"/],
    ["a volume that differs from the rules", (w) => { w.volume.blockMeters = 1; }, /blockMeters/],
    ["an unsorted chunk list", (w) => { w.chunks.reverse(); }, /not ascending/],
  ];
  for (const [name, mutate, want] of reject) {
    it(`rejects ${name}`, () => {
      const w = tiny();
      const rules = tinyRules(w);
      mutate(w);
      expect(() => BlockStore.fromFull(w, rules)).toThrow(want);
    });
  }

  it("rejects rules that fail validation before looking at the world", () => {
    const w = tiny();
    const r = tinyRules(w);
    r.materials[0]!.slug = "void";
    expect(() => BlockStore.fromFull(w, r)).toThrow(/material 0 must be air/);
  });

  it("rejects a fall whose target is not a body, so the viewer resyncs instead of drawing it", () => {
    expect(() =>
      fixture((set) => {
        floor(set);
        set(4, 5, 4, "water");
      }, [body("up", { x: 4, y: 5, z: 4 }, 1000, "pool", [{ at: { x: 4, y: 5, z: 4 }, to: "gone" }])]),
    ).toThrow(/targets unknown body "gone"/);
  });

  it("refuses a download that names a scenery id twice, and reads cleared props", () => {
    const w = tiny();
    w.props = [w.props[0]!, { ...w.props[0]!, x: 6 }];
    expect(() => BlockStore.fromFull(w, tinyRules(w))).toThrow(/scenery ids out of order at scn_000001/);
    const cleared = tiny();
    cleared.props = [{ ...cleared.props[0]!, cleared: true }];
    expect(() => BlockStore.fromFull(cleared, tinyRules(cleared))).toThrow(/world fingerprint/);
    const s = BlockStore.fromFull(reseal(cleared), tinyRules(cleared));
    expect(s.isCleared("scn_000001")).toBe(true);
    expect(s.clearedScenery()).toEqual(["scn_000001"]);
  });
});

describe("BlockStore.changedChunks", () => {
  const base = () => {
    const w = tiny();
    return { w, s: BlockStore.fromFull(w, tinyRules(w)) };
  };

  it("lists only the chunks whose fingerprint differs between two full loads", () => {
    const { s } = base();
    const full = tiny();
    full.chunks[3] = airChunk(3, 9);
    const next = BlockStore.fromFull(reseal(full), tinyRules(full));
    expect(next.fingerprint).not.toBe(s.fingerprint);
    expect(s.changedChunks(next)).toEqual([3]);
    expect(next.changedChunks(s)).toEqual([3]);
    expect(s.changedChunks(s)).toEqual([]);
    expect(next.chunkRevision(3)).toBe(9);
  });

  it("refuses to diff stores of different volumes", () => {
    const { s } = base();
    const other = tiny();
    other.volume.origin.x = 0;
    other.chunks = [];
    const rules = tinyRules(other);
    const stub = { ...other, water: [] as BlockWorld["water"] };
    expect(() => s.changedChunks(BlockStore.fromFull(reseal(stub), rules))).toThrow(/different volumes/);
  });
});

describe("island export", () => {
  it("loads sparse with the manifest rules", () => {
    const raw = gunzipSync(readFileSync(new URL("../../../../../assets/runtime/world/island.blocks.json.gz", import.meta.url))).toString("utf8");
    const w = parse("BlockWorld", JSON.parse(raw));
    const s = BlockStore.fromFull(w, islandRules());
    expect(s.fingerprint).toBe("066625d21cbeeda4");
    expect(s.chunkCount).toBe(5120);
    expect(s.chunkGrid).toEqual({ x: 32, y: 5, z: 32 });
    expect(w.chunks).toHaveLength(2295);
    let present = 0;
    for (let i = 0; i < s.chunkCount; i++) if (s.isPresent(i)) present++;
    expect(present).toBeLessThanOrEqual(2295);
    expect(s.water).toHaveLength(37);
    expect(s.waterBody("wb_sea")?.levelMm).toBe(375);
  });
});

describe("BlockStore.applyChange (test operations on generated before/after worlds)", () => {
  const start = () => {
    const a = new Authority();
    return { a, s: BlockStore.fromFull(a.download(), authorityRules()) };
  };
  /** The after-world as a fresh full load: an independent check of the edit. */
  const truth = (a: Authority) => BlockStore.fromFull(a.download(), authorityRules());

  it("digs a hole: ordered writes with checked prior values in one chunk", () => {
    const { a, s } = start();
    const change = a.edit(5, digAHole(a));
    const before = s.fingerprint;
    const r = s.applyChange(change, 5);
    expect(change.chunks.map((c) => c.i)).toEqual([3]);
    expect(r.changedChunks).toEqual([3]);
    expect(r.changedBodies).toEqual([]);
    expect(r.changedCells).toHaveLength(8);
    expect(r.store.materialAt({ x: 24, y: 13, z: 24 })).toBe(0);
    expect(s.materialAt({ x: 24, y: 13, z: 24 })).toBe(a.material("grass"));
    expect(r.store.chunkRevision(3)).toBe(5);
    expect(r.store.chunkFingerprint(3)).toBe(change.chunks[0]!.fingerprint);
    expect(r.store.eventCursor).toBe(5);
    expect(r.store.chunk(0)).toBe(s.chunk(0)); // untouched chunks are shared
    expect(r.store.fingerprint).toBe(a.download().fingerprint);
    expect(r.store.changedChunks(truth(a))).toEqual([]);
    expect(s.fingerprint).toBe(before);
  });

  it("builds a wall across a chunk boundary and stamps both chunks", () => {
    const { a, s } = start();
    const change = a.edit(1, buildAWall(a));
    const r = s.applyChange(change, 1);
    expect(r.changedChunks).toEqual([2, 3]);
    expect(r.store.materialAt({ x: 15, y: 15, z: 20 })).toBe(a.material("cobble"));
    expect(r.store.materialAt({ x: 16, y: 14, z: 20 })).toBe(a.material("cobble"));
    expect(r.store.fingerprint).toBe(a.download().fingerprint);
    expect(r.store.changedChunks(truth(a))).toEqual([]);
  });

  it("breaches the pond: water cells, wet bits, a removed body and a replaced body as one unit", () => {
    const { a, s } = start();
    const edit = breachThePond(a);
    expect(edit.wet!.length).toBeGreaterThan(0);
    const change = a.edit(3, edit);
    const r = s.applyChange(change, 3);
    const fresh = truth(a); // the after-world passes the full water-region validation
    expect(r.changedChunks).toEqual([0]);
    expect(r.changedBodies).toEqual(["wb_pool", "wb_spring"]);
    expect(r.store.waterBody("wb_pool")).toBeUndefined();
    expect(r.store.waterBody("wb_spring")!.falls.every((f) => f.to === "wb_sea")).toBe(true);
    expect(r.store.water.map((b) => b.id)).toEqual(["wb_sea", "wb_spring"]);
    const pool = s.waterBody("wb_pool")!;
    expect(r.store.materialAt(pool.anchor)).toBe(0);
    expect(r.store.wetAt(edit.wet![0]!.pos)).toBe(false);
    expect(s.wetAt(edit.wet![0]!.pos)).toBe(true);
    expect(r.store.fingerprint).toBe(fresh.fingerprint);
    expect(r.store.changedChunks(fresh)).toEqual([]);
    expect(s.waterBody("wb_pool")).toBeDefined();
  });

  it("a wet-only change in a stamped neighbour chunk applies with no mismatch", () => {
    // Review focus 3: the flow writes water at x = 15 (chunk 2), which wets the dirt at x = 16
    // across the chunk edge (chunk 3). That flip rides a wet-only change and chunk 3's stamp.
    const { a, s } = start();
    const rules = authorityRules();
    const decode = blocksChangedOf(rules);
    const dig = a.event(1, digBesideTheSpring(a));
    const dug = s.applyChange(decode(dig)!, 1);
    const flow = a.event(2, springSpreads(a));
    const p = flow.payload as BlocksChangedEvent;
    expect(p.cause).toBe("flow");
    const edge = { x: 16, y: 12, z: 17 };
    expect(p.changes.filter((c) => c.from === c.to).map((c) => c.b)).toContainEqual(edge);
    expect(p.chunks.map((c) => c.c)).toEqual([2, 3]);
    const r = dug.store.applyChange(decode(flow)!, 2);
    expect(r.changedChunks).toEqual([2, 3]);
    for (const c of p.chunks) expect(r.store.chunkFingerprint(c.c)).toBe(c.fingerprint);
    expect(dug.store.wetAt(edge)).toBe(false);
    expect(r.store.wetAt(edge)).toBe(true);
    expect(r.cellBodies).toEqual([
      { pos: { x: 15, y: 12, z: 16 }, body: "wb_spring" },
      { pos: { x: 15, y: 12, z: 17 }, body: "wb_spring" },
    ]);
    // The authority's world after the flow passes full verification, contact wetness included.
    const fresh = truth(a);
    expect(r.store.fingerprint).toBe(fresh.fingerprint);
    expect(r.store.changedChunks(fresh)).toEqual([]);
  });

  it("applies writes in order: a later write sees an earlier one", () => {
    const { a, s } = start();
    const pos = { x: 4, y: 14, z: 4 };
    const change = a.edit(2, { cells: [{ pos, to: "cobble" }, { pos, to: "plank" }] });
    expect(change.cells.map((w) => [w.from, w.to])).toEqual([[0, a.material("cobble")], [a.material("cobble"), a.material("plank")]]);
    const r = s.applyChange(change, 2);
    expect(r.store.materialAt(pos)).toBe(a.material("plank"));
    expect(r.store.fingerprint).toBe(a.download().fingerprint);
  });

  it("rolls back the whole change when a prior value does not match", () => {
    const { a, s } = start();
    const change = a.edit(1, buildAWall(a));
    const stale = { ...change, cells: change.cells.map((w, k) => (k === 5 ? { ...w, from: a.material("stone") } : w)) };
    expect(() => s.applyChange(stale, 1)).toThrow(BlockMismatchError);
    expect(() => s.applyChange(stale, 1)).toThrow(/write 5: block \(15,15,20\) is "air", the change expects "stone"/);
    expect(s.materialAt({ x: 14, y: 14, z: 20 })).toBe(0);
    expect(s.fingerprint).toBe(TINY_FINGERPRINT);
  });

  it("rolls back a corrupt chunk: the post-edit fingerprint differs from the stamp", () => {
    const { a, s } = start();
    const change = a.edit(1, buildAWall(a));
    const dropped = { ...change, cells: change.cells.filter((w) => w.pos.x !== 16 || w.pos.y !== 15) };
    let error: unknown;
    try {
      s.applyChange(dropped, 1);
    } catch (e) {
      error = e;
    }
    expect(error).toBeInstanceOf(BlockMismatchError);
    expect((error as BlockMismatchError).chunk).toBe(3);
    expect(String(error)).toMatch(/chunk 3: fingerprint after the change is "[0-9a-f]{16}", the change states "[0-9a-f]{16}"/);
    expect(s.materialAt({ x: 14, y: 14, z: 20 })).toBe(0); // chunk 2 was valid, and is rolled back too
    expect(s.fingerprint).toBe(TINY_FINGERPRINT);
  });

  it("refuses an unstamped chunk, a wet non-wettable cell, an unknown or doubled body", () => {
    const { a, s } = start();
    const wall = a.edit(1, buildAWall(a));
    expect(() => s.applyChange({ ...wall, chunks: wall.chunks.slice(0, 1) }, 1)).toThrow(/chunk 3 was written but the change states no fingerprint/);
    const wetCobble = { ...wall, wet: [{ pos: { x: 14, y: 14, z: 20 }, wet: true }] };
    expect(() => s.applyChange(wetCobble, 1)).toThrow(/cell \(14,14,20\) is wet but "cobble" is not wettable/);
    expect(() => s.applyChange({ ...wall, removedBodies: ["wb_lake"] }, 1)).toThrow(/water body "wb_lake" is removed but the store has no such body/);
    const sea = s.waterBody("wb_sea")!;
    expect(() => s.applyChange({ ...wall, bodies: [sea], removedBodies: ["wb_sea"] }, 1)).toThrow(/water body "wb_sea" is both replaced and removed/);
    expect(() => s.applyChange(wall, 0)).toThrow(/seq 0 is not after the store's cursor 0/);
    expect(s.fingerprint).toBe(TINY_FINGERPRINT);
  });

  it("checks a stamp on an unwritten chunk by fingerprint and takes its revision", () => {
    const { a, s } = start();
    const change = a.edit(4, { bodies: [{ ...s.waterBody("wb_pool")!, levelMm: 1250 }] });
    const stamped = { ...change, chunks: [{ i: 1, revision: 4, fingerprint: s.chunkFingerprint(1) }] };
    const r = s.applyChange(stamped, 4);
    expect(r.changedChunks).toEqual([]);
    expect(r.changedBodies).toEqual(["wb_pool"]);
    expect(r.store.chunkRevision(1)).toBe(4);
    expect(r.store.waterBody("wb_pool")!.levelMm).toBe(1250);
    expect(r.store.fingerprint).toBe(a.download().fingerprint); // revisions are not part of the fingerprint
    expect(() => s.applyChange({ ...stamped, chunks: [{ i: 1, revision: 4, fingerprint: "0000000000000000" }] }, 4)).toThrow(/chunk 1:/);
  });

  it("keeps an emptied chunk explicit once its revision is above zero", () => {
    const w = withAir(3, 0, true);
    const a = new Authority(w);
    const s = BlockStore.fromFull(a.download(), authorityRules());
    expect(s.isPresent(3)).toBe(false);
    const pos = { x: 20, y: 2, z: 20 };
    const r1 = s.applyChange(a.edit(1, { cells: [{ pos, to: "cobble" }] }), 1);
    expect(r1.store.isPresent(3)).toBe(true);
    const r2 = r1.store.applyChange(a.edit(2, { cells: [{ pos, to: "air" }] }), 2);
    expect(r2.store.isPresent(3)).toBe(true);
    expect(r2.store.chunk(3)).toMatchObject({ revision: 2, uniform: 0, wet: null, fingerprint: airFingerprint() });
    expect(r2.store.fingerprint).toBe(a.download().fingerprint);
  });

  it("applyChange marks scenery cleared and reports changedScenery", () => {
    const { a, s } = start();
    const id = "scn_000001";
    expect(s.props.map((p) => p.id)).toEqual([id]);
    expect(s.isCleared(id)).toBe(false);
    const change = a.edit(6, { cause: "clear", scenery: [{ id, cleared: true }] });
    expect(change.chunks).toEqual([]);
    expect(change.scenery).toEqual([{ id, cleared: true }]);
    const r = s.applyChange(change, 6);
    expect(r.changedScenery).toEqual([id]);
    expect(r.changedChunks).toEqual([]);
    expect(r.changedCells).toEqual([]);
    expect(r.store.eventCursor).toBe(6);
    expect(r.store.isCleared(id)).toBe(true);
    expect(r.store.props[0]).toEqual({ ...s.props[0], cleared: true });
    // Copy-on-write: the store it came from keeps its props.
    expect(s.isCleared(id)).toBe(false);
    expect(s.props[0]!.cleared).toBeUndefined();
    expect(r.store.fingerprint).not.toBe(s.fingerprint);
    expect(r.store.fingerprint).toBe(truth(a).fingerprint);
    expect(truth(a).isCleared(id)).toBe(true);
    expect(truth(a).props).toEqual(r.store.props);
    // A gather alters the digest but leaves draw visibility unchanged.
    const gather = a.edit(7, { cause: "gather", scenery: [{ id, cleared: true, gathersLeft: 2 }] });
    const g = r.store.applyChange(gather, 7);
    expect(g.changedScenery).toEqual([]);
    expect(g.store.props[0]!.gathersLeft).toBe(2);
    expect(g.store.fingerprint).not.toBe(r.store.fingerprint);
    expect(g.store.fingerprint).toBe(truth(a).fingerprint);
    expect(g.store.eventCursor).toBe(7);
    expect(s.isCleared("scn_999999")).toBe(false); // an unknown id is not cleared
  });

  it("a scenery write for an unknown id is a mismatch", () => {
    const { s } = start();
    const none = { cells: [], wet: [], bodies: [], removedBodies: [], chunks: [] };
    const unknown = { ...none, scenery: [{ id: "scn_999999", cleared: true }] };
    expect(() => s.applyChange(unknown, 1)).toThrow(BlockMismatchError);
    expect(() => s.applyChange(unknown, 1)).toThrow(/scenery 0: the store has no prop "scn_999999"/);
    const twice = { ...none, scenery: [{ id: "scn_000001", cleared: true }, { id: "scn_000001", cleared: true }] };
    expect(() => s.applyChange(twice, 1)).toThrow(/scenery "scn_000001" is written twice/);
    expect(s.isCleared("scn_000001")).toBe(false);
  });
});

describe("BlockStore.load", () => {
  it("verifies a few milliseconds at a time and builds the store fromFull builds", async () => {
    const w = tiny();
    let pauses = 0;
    const s = await BlockStore.load(w, tinyRules(w), {
      budgetMillis: 0, // one step per slice
      pause: async () => {
        pauses++;
      },
    });
    const whole = BlockStore.fromFull(w, tinyRules(w));
    expect(pauses).toBeGreaterThanOrEqual(2 * w.chunks.length); // a decode and a hash per chunk at least
    expect(s.fingerprint).toBe(whole.fingerprint);
    expect(s.chunkCount).toBe(whole.chunkCount);
    for (let i = 0; i < s.chunkCount; i++) {
      expect(s.chunkFingerprint(i)).toBe(whole.chunkFingerprint(i));
      expect(s.isPresent(i)).toBe(whole.isPresent(i));
      expect(s.chunk(i).cells === undefined ? s.chunk(i).uniform : Array.from(s.chunk(i).cells!)).toEqual(
        whole.chunk(i).cells === undefined ? whole.chunk(i).uniform : Array.from(whole.chunk(i).cells!),
      );
    }
  });

  it("runs the whole check in one slice when the budget allows, before its first pause", async () => {
    const w = tiny();
    let pauses = 0;
    await BlockStore.load(w, tinyRules(w), {
      budgetMillis: 1e9,
      pause: async () => {
        pauses++;
      },
    });
    expect(pauses).toBe(0);
  });

  it("rejects what fromFull rejects, with the same message", async () => {
    const w = tiny();
    w.chunks[1]!.fingerprint = "0000000000000000";
    const message = (() => {
      try {
        BlockStore.fromFull(w, tinyRules(w));
      } catch (e) {
        return (e as Error).message;
      }
      return "";
    })();
    expect(message).toMatch(/fingerprint is "0000000000000000"/);
    await expect(BlockStore.load(w, tinyRules(w), { budgetMillis: 0, pause: async () => {} })).rejects.toThrow(message);
  });
});

describe("BlockStore water labels", () => {
  it("keeps the regions verification labelled for a full download, and none for a derived store", () => {
    const w = tiny();
    const s = BlockStore.fromFull(w, tinyRules(w));
    const labels = s.verifiedWaterLabels;
    expect(labels).toBeDefined();
    w.water.forEach((b, k) => {
      const c = s.chunkIndexAt(b.anchor);
      const i = (b.anchor.x & 15) + 16 * ((b.anchor.z & 15) + 16 * (b.anchor.y & 15));
      expect(labels![c]![i], b.id).toBe(k + 1);
    });
    const nothing = { cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [] };
    expect(s.applyChange(nothing, 1).store.verifiedWaterLabels).toBeUndefined();
  });
});

describe("named harvest continuity", () => {
  it.each([false, true])("matches a cold load across same-band transfers and a plant batch (reconnect %s)", async reconnect => {
    const base = WorldSnapshotFixtures["island-midmorning"]!;
    const { epoch, protocolVersion } = base;
    const a = new Authority(tiny(), epoch);
    const worldId = a.worldId;
    const rules = tinyRules();
    const berry = base.entities.find(e => e.id === "ent_000010")!;
    const bush: PublicPlant = {
      ownerId: berry.id, assetId: berry.assetId, species: "flora.berry", stage: "fruiting", condition: "healthy",
      support: { x: 24, y: 13, z: 24 }, width: 2, depth: 2, height: 2, rotation: 0,
      products: [{ itemType: "food.berry", fill: "partial" }],
    };
    a.plants.push(bush);
    a.advance(1);
    const history: WorldEvent[] = [];
    const driver = new StreamDriver({
      backfill: async after => history.filter(e => e.seq > after),
      requestResync: reason => { throw Error(reason); },
    });
    const sync = new BlockSync({ worldId, rules, changeOf: blocksChangedOf(rules),
      source: { blocks: async () => a.download() }, verify: async w => BlockStore.fromFull(w, rules) });
    sync.attach(driver);
    const snap = (revision: number, quantity: number) => parse("WorldSnapshot", {
      ...base, epoch, worldId, revision, tick: revision, simMillis: revision * 100,
      eventCursor: a.eventCursor, blocks: a.summary(),
      entities: [{ ...berry, resource: { ...berry.resource!, quantity } }],
    });
    function connect(revision: number, quantity: number) {
      driver.receive({ type: "hello", epoch, protocolVersion, worldId, heartbeatIntervalMillis: 2000,
        serverUnixMillis: 0, stepMillis: 100, resume: "snapshot" }, 0);
      driver.receive({ type: "snapshot", snapshot: snap(revision, quantity) }, 0);
    }
    function delta(revision: number, quantity: number) {
      const s = snap(revision, quantity);
      driver.receive({ type: "delta", delta: { worldId, epoch, revision, baseRevision: revision - 1,
        tick: revision, simMillis: s.simMillis, upserts: s.entities } }, 1);
      driver.receive({ type: "heartbeat", epoch, revision, tick: revision, serverUnixMillis: 0,
        eventCursor: a.eventCursor, blocks: a.summary() }, 1);
    }
    connect(1, 7);
    await sync.reload();
    const original = sync.store!;
    expect(driver.store.entities.get(berry.id)?.resource?.quantity).toBe(7);
    for (const seq of [2, 3]) {
      a.advance(seq);
      const event = parse("WorldEvent", { worldId, seq, tick: seq, simMillis: seq * 100, wallUnixMillis: 0,
        subjectIds: ["ent_000001"], payload: { type: "inventory_changed", entityId: "ent_000001",
          itemType: "food.berry", delta: 1, quantityAfter: 2 + seq } });
      history.push(event);
      if (!reconnect) {
        driver.receive({ type: "event", event }, 1);
        delta(seq, 8 - seq);
        expect(driver.store.entities.get(berry.id)?.resource?.quantity).toBe(8 - seq);
      }
    }
    if (reconnect) connect(3, 5);
    await new Promise(resolve => setTimeout(resolve, 0));
    expect(driver.store.entities.get(berry.id)).toEqual(snap(3, 5).entities[0]);
    expect(sync.store).toBe(original);
    expect(sync.status.blockRevision).toBe(0);
    const changed: PublicPlant = { ...bush, products: [{ itemType: "food.berry", fill: "full" }] };
    const recruit: PublicPlant = { ...bush, ownerId: "scn_999999", support: { x: 27, y: 13, z: 24 } };
    for (const [part, plant] of [changed, recruit].entries()) {
      const event = parse("WorldEvent", a.event(4 + part, { cause: "vegetation", tick: 4,
        plants: { part, parts: 2, upserts: [plant], removed: [] } }));
      history.push(event);
      if (!reconnect) driver.receive({ type: "event", event }, 2);
      expect(sync.store).toBe(original);
    }
    if (reconnect) connect(4, 12);
    else delta(4, 12);
    await new Promise(resolve => setTimeout(resolve, 0));
    const cold = BlockStore.fromFull(a.download(), rules);
    expect(driver.store.entities.get(berry.id)).toEqual(snap(4, 12).entities[0]);
    expect(sync.store!.plants).toEqual(cold.plants);
    expect(sync.store!.fingerprint).toBe(cold.fingerprint);
    expect(sync.status.blockRevision).toBe(5);
    expect(sync.status.downloads).toBe(1);
  });
});

/** Format 3 (W2.1): snow cover per 4 x 4 column patch and frozen bodies, against the Go vectors. */
describe("snow cover and ice", () => {
  type Case = { name: string; world: unknown; rulesVolume: BlockWorld["volume"]; chunkFingerprints: string[] };
  const cases = vectors.worldCases as unknown as Case[];
  const snowCase = cases.find((c) => c.name.startsWith("format 3 snow cover"))!;
  const w0 = cases[0]!;
  const rulesOf = (c: Case): BlockRules => {
    const r = islandRules();
    r.volume = structuredClone(c.rulesVolume);
    return r;
  };
  const named = (prefix: string) => (vectors.fingerprintCases as { name: string; worldFingerprint: string }[]).find((c) => c.name.startsWith(prefix))!;
  const snowy = named("snow patches and a frozen body");
  const thawed = named("the same chunks, snow and bodies with the pool thawed");
  const event = (rules: BlockRules, seq: number, payload: unknown): ReturnType<ReturnType<typeof blocksChangedOf>> =>
    blocksChangedOf(rules)(parse("WorldEvent", { seq, worldId: "wld_vectors", tick: seq, simMillis: seq * 100, wallUnixMillis: 0, subjectIds: [], payload }));
  const patches = [{ x: 0, z: 0, level: 1 }, { x: 4, z: 0, level: 2 }, { x: 0, z: 4, level: 1 }, { x: 28, z: 28, level: 2 }];
  const iceEvent = (rules: BlockRules, seq: number, frozen: boolean) => {
    const pool = parse("BlockWorld", snowCase.world).water.find((b) => b.id === "wb_pool")!;
    const { frozen: _, ...rest } = pool;
    return event(rules, seq, { type: "blocks_changed", cause: "ice", changes: [], chunks: [], scenery: [],
      water: { bodies: [frozen ? { ...rest, frozen: true } : rest], removed: [] } });
  };

  it("reads the snow levels and frozen bodies of a download", () => {
    const store = BlockStore.fromFull(parse("BlockWorld", snowCase.world), rulesOf(snowCase));
    expect([[0, 0], [3, 3], [4, 0], [7, 3], [0, 4], [28, 28], [31, 31]].map(([x, z]) => store.snowLevel(x!, z!))).toEqual([1, 1, 2, 2, 1, 2, 2]);
    expect([[8, 8], [4, 4], [27, 28], [28, 27]].map(([x, z]) => store.snowLevel(x!, z!))).toEqual([0, 0, 0, 0]);
    expect(store.waterBody("wb_pool")!.frozen).toBe(true);
    expect(store.waterBody("wb_sea")!.frozen).toBeUndefined();
    expect(store.snowLevel(-1, 0)).toBe(0);
    expect(store.snowLevel(32, 0)).toBe(0);
  });

  it("exposes the snow columns its fingerprint hashes", () => {
    const store = BlockStore.fromFull(parse("BlockWorld", snowCase.world), rulesOf(snowCase));
    expect(store.snowColumns.length).toBeGreaterThan(0);
    const sums = Array.from({ length: store.chunkCount }, (_, i) => {
      const c = store.chunk(i);
      return chunkFingerprint(c.cells ?? new Uint16Array(CHUNK_CELLS).fill(c.uniform!), c.wet);
    });
    expect(worldFingerprint(sums, store.water, store.props, store.plants, store.snowColumns)).toBe(store.fingerprint);
    expect(worldFingerprint(sums, store.water, store.props, store.plants)).not.toBe(store.fingerprint);
  });

  it("applies snow_cover_changed, clears a patch at level 0 and names the chunks to recolour", () => {
    const rules = rulesOf(w0);
    const start = BlockStore.fromFull(parse("BlockWorld", w0.world), rules);
    expect(start.snowLevel(0, 0)).toBe(0);
    const added = start.applyChange(event(rules, 43, { type: "snow_cover_changed", patches })!, 43);
    expect(patches.map((p) => added.store.snowLevel(p.x + 1, p.z + 2))).toEqual([1, 2, 1, 2]);
    expect(added.changedSnow).toEqual([0, 3]);
    expect(added.changedChunks).toEqual([]);
    expect(start.snowLevel(0, 0)).toBe(0); // the old store is untouched
    const cleared = added.store.applyChange(event(rules, 44, { type: "snow_cover_changed", patches: [{ x: 0, z: 0, level: 0 }, { x: 4, z: 0, level: 1 }] })!, 44);
    expect([0, 4, 0, 28].map((x, k) => cleared.store.snowLevel(x, [0, 0, 4, 28][k]!))).toEqual([0, 1, 1, 2]);
    expect(cleared.changedSnow).toEqual([0]);
    const same = cleared.store.applyChange(event(rules, 45, { type: "snow_cover_changed", patches: [{ x: 0, z: 0, level: 0 }] })!, 45);
    expect(same.changedSnow).toEqual([]);
  });

  it("refuses a patch that is off the grid or outside the volume, keeping the store", () => {
    const rules = rulesOf(w0);
    const start = BlockStore.fromFull(parse("BlockWorld", w0.world), rules);
    for (const patch of [{ x: 2, z: 0, level: 1 }, { x: 0, z: 32, level: 1 }, { x: 32, z: 0, level: 2 }]) {
      expect(() => start.applyChange(event(rules, 43, { type: "snow_cover_changed", patches: [patch] })!, 43)).toThrow(BlockMismatchError);
    }
  });

  it("keeps the world fingerprint of the Go vectors through snow and ice events", () => {
    const rules = rulesOf(w0);
    const start = BlockStore.fromFull(parse("BlockWorld", w0.world), rules);
    const snow = start.applyChange(event(rules, 43, { type: "snow_cover_changed", patches })!, 43).store;
    expect(snow.fingerprint).toBe(thawed.worldFingerprint);
    const frozen = snow.applyChange(iceEvent(rules, 44, true)!, 44);
    expect(frozen.store.waterBody("wb_pool")!.frozen).toBe(true);
    expect(frozen.changedBodies).toEqual(["wb_pool"]);
    expect(frozen.store.fingerprint).toBe(snowy.worldFingerprint);
    const thaw = frozen.store.applyChange(iceEvent(rules, 45, false)!, 45);
    expect(thaw.store.waterBody("wb_pool")!.frozen).toBeUndefined();
    expect(thaw.store.fingerprint).toBe(thawed.worldFingerprint);
    // A store rebuilt from the snowy download and one that got there by events agree.
    const world = parse("BlockWorld", snowCase.world);
    expect(frozen.store.fingerprint).toBe(world.fingerprint);
    const rebuilt = BlockStore.fromFull(world, rulesOf(snowCase)).applyChange(event(rules, 43, { type: "snow_cover_changed", patches: [{ x: 28, z: 28, level: 0 }] })!, 43).store;
    expect(rebuilt.fingerprint).not.toBe(world.fingerprint);
    expect(rebuilt.applyChange(event(rules, 44, { type: "snow_cover_changed", patches: [{ x: 28, z: 28, level: 2 }] })!, 44).store.fingerprint).toBe(world.fingerprint);
  });

  it("a frozen flag is a surface change, a volume change is not", () => {
    const pool = parse("BlockWorld", w0.world).water.find((b) => b.id === "wb_pool")!;
    expect(sameSurface(pool, { ...pool, frozen: true })).toBe(false);
    expect(sameBody(pool, { ...pool, frozen: true })).toBe(false);
    expect(sameSurface(pool, { ...pool, volumeLiters: 5 })).toBe(true);
  });
});
