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

const islandRules = (): BlockRules => structuredClone(parse("WorldManifest", islandManifest).blocks);

/** The island's rules with the given volume: every world uses the manifest's material table. */
function rulesWith(volume: BlockVolumeSpec): BlockRules {
  const r = islandRules();
  r.volume = structuredClone(volume);
  validateRules(r);
  return r;
}

/** The full message fn throws, or "" when it accepts. Go and TypeScript print the same text. */
function messageOf(fn: () => void): string {
  try {
    fn();
  } catch (e) {
    return (e as Error).message;
  }
  return "";
}

type RejectedWorld = (typeof vectors.rejectedWorlds)[number] & { schemaInvalid?: boolean };

/** A rejected world: parsed with schema validation, unless it breaks the schema on purpose. */
const rejectedWorld = (c: RejectedWorld): BlockWorld =>
  c.schemaInvalid ? (structuredClone(c.world) as unknown as BlockWorld) : parse("BlockWorld", c.world);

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
      validateWorld(w, rulesWith(c.rulesVolume));
      verifyFingerprints(w);
      const chunks: string[] = c.chunkFingerprints.map(() => "");
      for (const ch of w.chunks) chunks[ch.i] = ch.fingerprint;
      for (const i of c.omitted) expect(chunks[i]).toBe("");
      expect(chunks).toEqual(c.chunkFingerprints);
      expect(worldFingerprint(chunks, w.water)).toBe(c.worldFingerprint);
    });
  }
});

// tiny.json is a coherent small world on the island's material table: its tests use the island
// rules with tiny's own volume.
it("tiny fixture verifies", () => {
  const w = parse("BlockWorld", tinyJson);
  validateWorld(w, rulesWith(w.volume));
  verifyFingerprints(w);
  expect(w.fingerprint).toBe(vectors.tiny.worldFingerprint);
  expect(w.chunks.map((c) => c.fingerprint)).toEqual(vectors.tiny.chunkFingerprints);
  expect(w.eventCursor).toBe(0);
  expect(w.chunks.every((c) => c.revision === 0)).toBe(true);
  expect(w.chunks.some((c) => c.wet !== undefined)).toBe(true);
  expect(w.water.filter((b) => b.kind === "sea").length).toBe(1);
  expect(w.water.some((b) => b.kind === "spring")).toBe(true);
  expect(w.water.some((b) => b.kind === "pool")).toBe(true);
  expect(w.water.some((b) => b.falls.length > 0)).toBe(true);
});

describe("rejects non-canonical input", () => {
  for (const c of vectors.rejectedRuns) {
    it(`runs: ${c.name}`, () => {
      expect(messageOf(() => decodeRuns(c.data, c.materials))).toBe(c.want);
    });
  }
  for (const c of vectors.rejectedWet) {
    it(`wet: ${c.name}`, () => {
      expect(messageOf(() => decodeWet(c.wet))).toBe(c.want);
    });
  }
  for (const c of vectors.rejectedWorlds as RejectedWorld[]) {
    it(`world: ${c.name}`, () => {
      const w = rejectedWorld(c);
      expect(messageOf(() => validateWorld(w, rulesWith(c.rulesVolume)))).toBe(c.want);
    });
  }
  // Some of these volumes break the schema on purpose; verifyFingerprints must refuse them on its
  // own, so they are not parsed.
  for (const c of vectors.rejectedFingerprints) {
    it(`fingerprints: ${c.name}`, () => {
      expect(messageOf(() => verifyFingerprints(structuredClone(c.world) as unknown as BlockWorld))).toBe(c.want);
    });
  }
  it("world errors name their subject: a chunk index, a body id, or the rules", () => {
    for (const c of vectors.rejectedWorlds as RejectedWorld[]) {
      const w = rejectedWorld(c);
      const message = messageOf(() => validateWorld(w, rulesWith(c.rulesVolume)));
      expect(message, c.name).not.toBe("");
      if (/chunk \d+/.test(c.want)) expect(message, c.name).toMatch(/chunk \d+/);
      else if (c.want.includes('water body "')) expect(message, c.name).toContain('water body "wb_');
      else expect(c.want, c.name).toContain("the rules");
    }
  });
});

// The schema already refuses negative numbers, so the vectors cannot carry
// them. The codec must still refuse them on its own.
it("rejects negative indices", () => {
  const w = parse("BlockWorld", vectors.worldCases[0]!.world);
  const rules = rulesWith(w.volume);
  const badChunk = structuredClone(w);
  badChunk.chunks[0]!.i = -1;
  expect(messageOf(() => validateWorld(badChunk, rules))).toBe("chunk -1: index is outside the chunk range [0, 4)");
  const badFall = structuredClone(w);
  badFall.water[0]!.falls[0]!.at.z = -1;
  expect(messageOf(() => validateWorld(badFall, rules))).toBe('water body "wb_pool": fall 0 at (5,8,-1) is outside the volume');
  const badAnchor = structuredClone(w);
  badAnchor.water[0]!.anchor.x = -1;
  expect(messageOf(() => validateWorld(badAnchor, rules))).toBe('water body "wb_pool": anchor (-1,8,16) is outside the volume');
});

// The schema bounds water at 256 bodies, so the vectors cannot carry more. The region labels rely
// on the bound, so the codec checks it on its own.
it("rejects more than 256 bodies", () => {
  const w = structuredClone(parse("BlockWorld", vectors.worldCases[0]!.world));
  while (w.water.length <= 256) w.water.push(structuredClone(w.water[0]!));
  expect(messageOf(() => validateWorld(w, rulesWith(w.volume)))).toBe("water has 257 bodies, more than 256");
});

// Messages print numbers with String(n); Go reproduces it against the same table.
it("numberTexts are what String(n) prints", () => {
  expect(vectors.numberTexts.length).toBeGreaterThan(0);
  for (const { value, text } of vectors.numberTexts) expect(`${value}`).toBe(text);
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
  const badAnchor = structuredClone(w);
  badAnchor.water[0]!.anchor.z += 1;
  expect(() => verifyFingerprints(badAnchor)).toThrow("world");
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
  const index = (r: BlockRules, slug: string): number => {
    const i = r.materials.findIndex((m) => m.slug === slug);
    if (i < 0) throw new Error(`island has no ${slug} material`);
    return i;
  };
  // Gives a material a new category and makes it neither diggable, placeable nor wettable, which
  // every category allows.
  const recategorize = (r: BlockRules, slug: string, category: BlockRules["materials"][number]["category"]) => {
    const m = r.materials[index(r, slug)]!;
    m.category = category;
    m.diggable = false;
    m.placeable = false;
    m.wettable = false;
  };

  it("accepts the island rules", () => {
    expect(() => validateRules(islandRules())).not.toThrow();
  });

  // Each case breaks one invariant and nothing else, so its error is its own. want is the full
  // message; Go's rules_test.go holds the same texts.
  const cases: [string, string, (r: BlockRules) => void][] = [
    ["air not first", 'material 0 must be air (slug "bedrock", category "bedrock")', (r) => { r.materials.unshift(r.materials.splice(1, 1)[0]!); }],
    ["air slug on a non-air category", 'material 0 must be air (slug "air", category "ground")', (r) => { r.materials[0]!.category = "ground"; }],
    ["second air category", 'material 3 ("grass") has category air; only index 0 may', (r) => { recategorize(r, "grass", "air"); }],
    ["duplicate slug", 'material 9 repeats slug "grass" of material 3', (r) => { r.materials[index(r, "dirt")]!.slug = "grass"; }],
    ["two bedrocks", "want exactly one bedrock material, have 2", (r) => { recategorize(r, "marsh", "bedrock"); }],
    ["no bedrock", "want exactly one bedrock material, have 0", (r) => { recategorize(r, "bedrock", "ground"); }],
    ["two fluids", "want exactly one fluid material, have 2", (r) => { recategorize(r, "marsh", "fluid"); }],
    ["no fluid", "want exactly one fluid material, have 0", (r) => { recategorize(r, "water", "ground"); }],
    ["diggable without digMillis", 'diggable material 9 ("dirt") has no digMillis', (r) => { delete r.materials[index(r, "dirt")]!.digMillis; }],
    ["diggable without yields", 'diggable material 9 ("dirt") has no yields', (r) => { delete r.materials[index(r, "dirt")]!.yields; }],
    ["fluid placeable", 'material 2 ("water") is fluid and cannot be placeable', (r) => { r.materials[index(r, "water")]!.placeable = true; }],
    ["fluid diggable", 'material 2 ("water") is fluid and cannot be diggable', (r) => {
      const m = r.materials[index(r, "water")]!;
      m.diggable = true;
      m.digMillis = 1000;
      m.yields = "block.dirt";
    }],
    ["air wettable", 'material 0 ("air") is air and cannot be wettable', (r) => { r.materials[index(r, "air")]!.wettable = true; }],
    ["fluid wettable", 'material 2 ("water") is fluid and cannot be wettable', (r) => { r.materials[index(r, "water")]!.wettable = true; }],
    ["bedrock wettable", 'material 1 ("bedrock") is bedrock and cannot be wettable', (r) => { r.materials[index(r, "bedrock")]!.wettable = true; }],
    ["chunkSize zero", "chunkSize is 0, the codec fixes it at 16", (r) => { r.volume.chunkSize = 0; }],
    ["chunkSize 8, which divides the size", "chunkSize is 8, the codec fixes it at 16", (r) => { r.volume.chunkSize = 8; }],
    ["size not divisible by chunkSize", "size 500x80x512 is not divisible by chunkSize 16", (r) => { r.volume.size.x = 500; }],
  ];
  for (const [name, want, mutate] of cases) {
    it(`rejects: ${name}`, () => {
      const r = islandRules();
      mutate(r);
      expect(messageOf(() => validateRules(r))).toBe(want);
    });
  }
});

it("worldFingerprint ignores body order", () => {
  const c = vectors.worldCases[1]!;
  const w = parse("BlockWorld", c.world);
  const chunks = [...c.chunkFingerprints];
  expect(worldFingerprint(chunks, w.water)).toBe(c.worldFingerprint);
  const shuffled = [w.water[2]!, w.water[0]!, w.water[1]!];
  expect(worldFingerprint(chunks, shuffled)).toBe(c.worldFingerprint);
  expect(shuffled.map((b) => b.id)).toEqual([w.water[2]!.id, w.water[0]!.id, w.water[1]!.id]);
});

it("worldFingerprint treats unassigned slots as omitted chunks", () => {
  // new Array(1) has a hole; forEach would skip it and hash nothing.
  expect(worldFingerprint(new Array<string>(1), [])).toBe("6cb89f0feb4b78f3");
  expect(worldFingerprint([""], [])).toBe("6cb89f0feb4b78f3");
});
