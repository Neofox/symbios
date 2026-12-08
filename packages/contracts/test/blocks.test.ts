import { createHash } from "node:crypto";
import { describe, expect, it } from "vitest";
import islandManifest from "../../../worlds/island/manifest.json" with { type: "json" };
import vectors from "../../../tests/contracts/testdata/block-vectors.json" with { type: "json" };
import tinyJson from "../../../contracts/v1/fixtures/valid/BlockWorld/tiny.json" with { type: "json" };
import {
  airFingerprint,
  cellIndex,
  chunkFingerprint,
  decodeRuns,
  decodeWet,
  encodeRuns,
  encodeWet,
  validateRules,
  validateWorld,
  verifyFingerprints,
  worldFingerprint,
} from "../src/blocks.ts";
import { sha256 } from "../src/sha256.ts";
import type { BlockRules, BlockVolumeSpec, BlockWorld } from "../src/generated/types.ts";
import { parse } from "../src/validate.ts";

const WET_BYTES = 512;

function expandRuns(runs: number[][]): Uint16Array {
  const out: number[] = [];
  for (const [m, c] of runs) for (let k = 0; k < c!; k++) out.push(m!);
  return Uint16Array.from(out);
}

function wetFromSet(set: number[]): Uint8Array {
  const b = new Uint8Array(WET_BYTES);
  for (const i of set) b[i >> 3]! |= 1 << (i & 7);
  return b;
}

function rulesFor(volume: BlockVolumeSpec, slugs: string[]): BlockRules {
  return {
    volume,
    materials: slugs.map((slug, i) => ({
      slug,
      category: i === 0 ? "air" : slug === "bedrock" ? "bedrock" : "ground",
      diggable: false,
      placeable: false,
      wettable: false,
    })),
  };
}

const worldRules = (w: BlockWorld): BlockRules => rulesFor(w.volume, w.materials);

describe("vectors", () => {
  it("airFingerprint matches", () => {
    expect(airFingerprint()).toBe(vectors.airFingerprint);
  });

  for (const c of vectors.chunkCases) {
    it(`chunk: ${c.name}`, () => {
      const values = expandRuns(c.runs);
      const wet = wetFromSet(c.wetSet);
      expect(encodeRuns(values)).toBe(c.data);
      expect(Array.from(decodeRuns(c.data, c.materials))).toEqual(Array.from(values));
      expect(encodeWet(wet)).toBe(c.wet ?? "");
      if (c.wet !== undefined) expect(Array.from(decodeWet(c.wet))).toEqual(Array.from(wet));
      expect(chunkFingerprint(values, wet)).toBe(c.fingerprint);
      if (c.wetSet.length === 0) expect(chunkFingerprint(values, null)).toBe(c.fingerprint);
    });
  }

  for (const c of vectors.worldCases) {
    it(`world: ${c.name}`, () => {
      const w = parse("BlockWorld", c.world);
      validateWorld(w, worldRules(w));
      verifyFingerprints(w);
      const chunks: string[] = c.chunkFingerprints.map(() => "");
      for (const ch of w.chunks) chunks[ch.i] = ch.fingerprint;
      for (const i of c.omitted) expect(chunks[i]).toBe("");
      expect(chunks).toEqual(c.chunkFingerprints);
      expect(worldFingerprint(chunks, w.water)).toBe(c.worldFingerprint);
    });
  }
});

it("tiny fixture verifies", () => {
  const w = parse("BlockWorld", tinyJson);
  validateWorld(w, worldRules(w));
  verifyFingerprints(w);
  expect(w.fingerprint).toBe(vectors.tiny.worldFingerprint);
  expect(w.chunks.map((c) => c.fingerprint)).toEqual(vectors.tiny.chunkFingerprints);
});

describe("rejects non-canonical input", () => {
  for (const c of vectors.rejectedRuns) {
    it(`runs: ${c.name}`, () => {
      expect(() => decodeRuns(c.data, c.materials)).toThrow(c.want);
    });
  }
  for (const c of vectors.rejectedWet) {
    it(`wet: ${c.name}`, () => {
      expect(() => decodeWet(c.wet)).toThrow(c.want);
    });
  }
  for (const c of vectors.rejectedWorlds) {
    it(`world: ${c.name}`, () => {
      const w = parse("BlockWorld", c.world);
      const rules = rulesFor(c.rulesVolume as BlockVolumeSpec, c.rulesMaterials);
      expect(() => validateWorld(w, rules)).toThrow(c.want);
    });
  }
  it("chunk errors name the chunk", () => {
    for (const c of vectors.rejectedWorlds.filter((x) => x.name.startsWith("chunk with"))) {
      const w = parse("BlockWorld", c.world);
      expect(() => validateWorld(w, rulesFor(c.rulesVolume as BlockVolumeSpec, c.rulesMaterials)), c.name).toThrow(/chunk \d/);
    }
  });
});

// The schema already refuses negative numbers, so the vectors cannot carry
// them. The codec must still refuse them on its own.
it("rejects negative indices", () => {
  const w = parse("BlockWorld", vectors.worldCases[0]!.world);
  const rules = worldRules(w);
  const badChunk = structuredClone(w);
  badChunk.chunks[0]!.i = -1;
  expect(() => validateWorld(badChunk, rules)).toThrow("chunk range");
  const badFall = structuredClone(w);
  badFall.water[0]!.falls[0]!.at.z = -1;
  expect(() => validateWorld(badFall, rules)).toThrow("outside the volume");
});

it("an empty wet is dry", () => {
  const zeros = new Uint8Array(WET_BYTES);
  expect(encodeWet(zeros)).toBe("");
  const values = expandRuns([[1, 256], [2, 768], [0, 3072]]);
  expect(chunkFingerprint(values, null)).toBe(chunkFingerprint(values, zeros));
});

it("cellIndex puts x fastest, then z, then y", () => {
  expect(cellIndex(0, 0, 0)).toBe(0);
  expect(cellIndex(1, 0, 0)).toBe(1);
  expect(cellIndex(0, 0, 1)).toBe(16);
  expect(cellIndex(0, 1, 0)).toBe(256);
  expect(cellIndex(15, 15, 15)).toBe(4095);
  expect(cellIndex(3, 2, 5)).toBe(3 + 16 * (5 + 16 * 2));
});

it("verifyFingerprints names the mismatch", () => {
  const w = parse("BlockWorld", vectors.worldCases[0]!.world);
  const badChunk = structuredClone(w);
  badChunk.chunks[1]!.fingerprint = "0000000000000000";
  expect(() => verifyFingerprints(badChunk)).toThrow("chunk 2");
  const badWorld = structuredClone(w);
  badWorld.fingerprint = "0000000000000000";
  expect(() => verifyFingerprints(badWorld)).toThrow("world");
  const badBody = structuredClone(w);
  badBody.water[0]!.levelMm += 1;
  expect(() => verifyFingerprints(badBody)).toThrow("world");
});

describe("sha256 matches node:crypto", () => {
  // A seeded generator keeps the test deterministic.
  function seededBytes(n: number, seed: number): Uint8Array {
    const out = new Uint8Array(n);
    let a = seed >>> 0;
    for (let i = 0; i < n; i++) {
      a = (a + 0x6d2b79f5) >>> 0;
      let t = a;
      t = Math.imul(t ^ (t >>> 15), t | 1);
      t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
      out[i] = (t ^ (t >>> 14)) & 0xff;
    }
    return out;
  }
  for (const n of [0, 1, 55, 56, 63, 64, 65, 119, 120, 128, 100_000]) {
    it(`${n} bytes`, () => {
      const data = seededBytes(n, 0xc0ffee + n);
      const want = new Uint8Array(createHash("sha256").update(data).digest());
      expect(Array.from(sha256(data))).toEqual(Array.from(want));
    });
  }
});

describe("validateRules", () => {
  const island = (): BlockRules => structuredClone(parse("WorldManifest", islandManifest).blocks);
  const index = (r: BlockRules, slug: string): number => {
    const i = r.materials.findIndex((m) => m.slug === slug);
    if (i < 0) throw new Error(`island has no ${slug} material`);
    return i;
  };

  it("accepts the island rules", () => {
    expect(() => validateRules(island())).not.toThrow();
  });

  const cases: [string, string, (r: BlockRules) => void][] = [
    ["air not first", "material 0 must be air", (r) => { r.materials.unshift(r.materials.splice(1, 1)[0]!); }],
    ["air slug on a non-air category", "material 0 must be air", (r) => { r.materials[0]!.category = "ground"; }],
    ["second air category", "only index 0 may", (r) => { r.materials[index(r, "grass")]!.category = "air"; }],
    ["duplicate slug", "repeats slug", (r) => { r.materials[index(r, "dirt")]!.slug = "grass"; }],
    ["two bedrocks", "exactly one bedrock", (r) => { r.materials[index(r, "water")]!.category = "bedrock"; }],
    ["no bedrock", "exactly one bedrock", (r) => { r.materials[index(r, "bedrock")]!.category = "fluid"; }],
    ["diggable without digMillis", "has no digMillis", (r) => { delete r.materials[index(r, "dirt")]!.digMillis; }],
    ["diggable without yields", "has no yields", (r) => { delete r.materials[index(r, "dirt")]!.yields; }],
    ["fluid placeable", "cannot be placeable", (r) => { r.materials[index(r, "water")]!.placeable = true; }],
    ["fluid diggable", "cannot be diggable", (r) => {
      const m = r.materials[index(r, "water")]!;
      m.diggable = true;
      m.digMillis = 1000;
      m.yields = "block.dirt";
    }],
    ["size not divisible by chunkSize", "not divisible by chunkSize", (r) => { r.volume.size.x = 500; }],
    ["chunkSize zero", "chunkSize must be positive", (r) => { r.volume.chunkSize = 0; }],
  ];
  for (const [name, want, mutate] of cases) {
    it(`rejects: ${name}`, () => {
      const r = island();
      mutate(r);
      expect(() => validateRules(r)).toThrow(want);
    });
  }
});

it("worldFingerprint ignores body order", () => {
  const c = vectors.worldCases[1]!;
  const w = parse("BlockWorld", c.world);
  const chunks = c.chunkFingerprints.map(() => "");
  expect(worldFingerprint(chunks, w.water)).toBe(c.worldFingerprint);
  const shuffled = [w.water[2]!, w.water[0]!, w.water[1]!];
  expect(worldFingerprint(chunks, shuffled)).toBe(c.worldFingerprint);
  expect(shuffled.map((b) => b.id)).toEqual([w.water[2]!.id, w.water[0]!.id, w.water[1]!.id]);
});

it("verifyFingerprints guards chunkSize first", () => {
  for (const size of [0, 48]) {
    const w = structuredClone(parse("BlockWorld", vectors.worldCases[0]!.world));
    w.volume.chunkSize = size;
    expect(() => verifyFingerprints(w)).toThrow("chunkSize");
  }
});
