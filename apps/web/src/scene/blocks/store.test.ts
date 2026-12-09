import {
  airFingerprint,
  chunkFingerprint,
  decodeRuns,
  encodeRuns,
  encodeWet,
  parse,
  worldFingerprint,
  type BlockChunk,
  type BlockRules,
  type BlockWorld,
} from "@symbios/contracts";
import { readFileSync } from "node:fs";
import { gunzipSync } from "node:zlib";
import { describe, expect, it } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import tinyJson from "../../../../../contracts/v1/fixtures/valid/BlockWorld/tiny.json" with { type: "json" };
import { BlockStore } from "./store.ts";

const TINY_FINGERPRINT = "7deea757ff5ba750";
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
  w.fingerprint = worldFingerprint(fps, w.water);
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
    const w = withAir(1, 0, true);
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
});

describe("BlockStore.replaceChunks and changedChunks", () => {
  const base = () => {
    const w = tiny();
    return { w, s: BlockStore.fromFull(w, tinyRules(w)) };
  };

  it("builds an isolated candidate and lists only the changed chunks", () => {
    const { w, s } = base();
    const stone = w.materials.indexOf("stone");
    const v = decodeRuns(w.chunks[1]!.data, w.materials.length);
    v[100] = stone;
    const edited: BlockChunk = { i: 1, revision: 7, fingerprint: chunkFingerprint(v, null), data: encodeRuns(v) };
    const next = s.replaceChunks([edited], s.water);
    expect(s.fingerprint).toBe(TINY_FINGERPRINT);
    expect(next.chunkRevision(1)).toBe(7);
    expect(s.chunkRevision(1)).toBe(0);
    expect(next.fingerprint).not.toBe(s.fingerprint);
    expect(s.changedChunks(next)).toEqual([1]);
    expect(next.changedChunks(s)).toEqual([1]);
    expect(s.changedChunks(s)).toEqual([]);
    expect(next.chunk(0)).toBe(s.chunk(0)); // unchanged chunks are shared
    expect(next.chunkFingerprint(1)).toBe(edited.fingerprint);
    expect(next.materialAt({ x: 16 + 4, y: 0, z: 6 })).toBe(v[100]); // cell 100: x 4, z 6, y 0
  });

  it("matches a fresh full load of the same data", () => {
    const { s } = base();
    const next = s.replaceChunks(
      [airChunk(3, 9)],
      s.water,
    );
    const full = tiny();
    full.chunks[3] = airChunk(3, 9);
    expect(next.fingerprint).toBe(reseal(full).fingerprint);
    const fresh = BlockStore.fromFull(full, tinyRules(full));
    expect(s.changedChunks(next)).toEqual(s.changedChunks(fresh));
    expect(next.changedChunks(fresh)).toEqual([]);
  });

  it("replaces water metadata and changes the world fingerprint without touching chunks", () => {
    const { s } = base();
    const water = s.water.map((b) => structuredClone(b));
    water.find((b) => b.id === "wb_pool")!.volumeLiters = 1;
    const next = s.replaceChunks([], water.reverse());
    expect(next.water.map((b) => b.id)).toEqual(["wb_pool", "wb_sea", "wb_spring"]);
    expect(next.waterBody("wb_pool")?.volumeLiters).toBe(1);
    expect(s.waterBody("wb_pool")?.volumeLiters).not.toBe(1);
    expect(next.fingerprint).not.toBe(s.fingerprint);
    expect(s.changedChunks(next)).toEqual([]);
  });

  it("refuses a chunk whose fingerprint does not match, an index outside the volume, and duplicates", () => {
    const { s } = base();
    const bad = { ...airChunk(3, 1), fingerprint: "0000000000000000" };
    expect(() => s.replaceChunks([bad], s.water)).toThrow(/chunk 3: fingerprint/);
    expect(() => s.replaceChunks([airChunk(4, 1)], s.water)).toThrow(/outside the chunk range/);
    expect(() => s.replaceChunks([airChunk(3, 1), airChunk(3, 2)], s.water)).toThrow(/duplicate/);
    expect(() => s.replaceChunks([], [s.water[0]!, s.water[0]!])).toThrow(/duplicate id/);
    expect(s.fingerprint).toBe(TINY_FINGERPRINT);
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
    expect(s.fingerprint).toBe("3e5df26d335c01ad");
    expect(s.chunkCount).toBe(5120);
    expect(s.chunkGrid).toEqual({ x: 32, y: 5, z: 32 });
    expect(w.chunks).toHaveLength(2258);
    let present = 0;
    for (let i = 0; i < s.chunkCount; i++) if (s.isPresent(i)) present++;
    expect(present).toBeLessThanOrEqual(2258);
    expect(s.water).toHaveLength(7);
    expect(s.waterBody("wb_sea")?.levelMm).toBe(375);
  });
});
