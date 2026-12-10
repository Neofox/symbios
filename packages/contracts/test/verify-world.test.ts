import { describe, expect, it } from "vitest";
import islandManifest from "../../../worlds/island/manifest.json" with { type: "json" };
import vectors from "../../../tests/contracts/testdata/block-vectors.json" with { type: "json" };
import tinyJson from "../../../contracts/v1/fixtures/valid/BlockWorld/tiny.json" with { type: "json" };
import { CHUNK_CELLS, decodeRuns, decodeWet, validateRules, validateWorld, verifyFingerprints, verifyingWorld, verifyWorld } from "../src/blocks.ts";
import type { BlockMaterial, BlockRules, BlockVolumeSpec, BlockWorld } from "../src/generated/types.ts";
import { parse } from "../src/validate.ts";

// verifyWorld is validateWorld then verifyFingerprints with each chunk decoded once and hashed
// once. It must throw exactly what the two calls in sequence throw, for every vector.

const islandRules = (): BlockRules => structuredClone(parse("WorldManifest", islandManifest).blocks);

function rulesWith(volume: BlockVolumeSpec, extra: readonly unknown[] = []): BlockRules {
  const r = islandRules();
  r.volume = structuredClone(volume);
  r.materials.push(...(structuredClone(extra) as BlockMaterial[]));
  validateRules(r);
  return r;
}

/** The island's rules on the world's own volume, or the island's when that volume is not valid. */
function rulesFor(volume: BlockVolumeSpec): BlockRules {
  try {
    return rulesWith(volume);
  } catch {
    return islandRules();
  }
}

function messageOf(fn: () => void): string {
  try {
    fn();
  } catch (e) {
    return (e as Error).message;
  }
  return "";
}

const sequence = (w: BlockWorld, r: BlockRules): string =>
  messageOf(() => {
    validateWorld(w, r);
    verifyFingerprints(w);
  });

type Case = { name: string; world: unknown; rules: BlockRules; schemaInvalid?: boolean; accepted?: boolean };

const cases: Case[] = [
  ...(vectors.worldCases as ((typeof vectors.worldCases)[number] & { extraMaterials?: unknown[] })[]).map((c) => ({
    name: c.name,
    world: c.world,
    rules: rulesWith(c.rulesVolume, c.extraMaterials),
    accepted: true,
  })),
  { name: "tiny", world: tinyJson, rules: rulesWith((tinyJson as unknown as BlockWorld).volume), accepted: true },
  ...(vectors.rejectedWorlds as ((typeof vectors.rejectedWorlds)[number] & { schemaInvalid?: boolean; extraMaterials?: unknown[] })[]).map((c) => ({
    name: c.name,
    world: c.world,
    rules: rulesWith(c.rulesVolume, c.extraMaterials),
    ...(c.schemaInvalid ? { schemaInvalid: true } : {}),
  })),
  ...vectors.rejectedFingerprints.map((c) => ({ name: c.name, world: c.world, rules: rulesFor((c.world as unknown as BlockWorld).volume), schemaInvalid: true })),
];

const worldOf = (c: Case): BlockWorld => structuredClone(c.world) as BlockWorld;

/** Tiny with a tampered chunk fingerprint and a second sea: validation must win. */
function bothBroken(): BlockWorld {
  const w = structuredClone(tinyJson) as unknown as BlockWorld;
  w.chunks[0]!.fingerprint = "0000000000000000";
  const pool = w.water.find((b) => b.kind === "pool")!;
  delete pool.volumeLiters;
  return w;
}

describe("verifyWorld", () => {
  for (const c of cases) {
    it(`throws what validateWorld then verifyFingerprints throw: ${c.name}`, () => {
      const want = sequence(worldOf(c), c.rules);
      // An accepted world passes both, so the comparison is not two equal refusals.
      if (c.accepted) expect(want).toBe("");
      else expect(want).not.toBe("");
      expect(messageOf(() => verifyWorld(worldOf(c), c.rules))).toBe(want);
    });
  }

  it("reports a validation error before a fingerprint mismatch", () => {
    const w = bothBroken();
    const r = rulesWith(w.volume);
    const message = sequence(w, r);
    expect(message).toMatch(/requires volumeLiters/);
    expect(messageOf(() => verifyWorld(w, r))).toBe(message);
  });

  it("returns every chunk decoded once, in download order, and the water region of every cell", () => {
    const w = parse("BlockWorld", tinyJson);
    const r = rulesWith(w.volume);
    const v = verifyWorld(w, r);
    expect(v.chunks.map((d) => d.chunk)).toEqual(w.chunks);
    const fluid = new Set(r.materials.flatMap((m, i) => (m.category === "fluid" ? [i] : [])));
    for (const d of v.chunks) {
      expect(Array.from(d.values)).toEqual(Array.from(decodeRuns(d.chunk.data, w.materials.length)));
      expect(d.wet === null ? null : Array.from(d.wet)).toEqual(d.chunk.wet === undefined ? null : Array.from(decodeWet(d.chunk.wet)));
      const labels = v.waterLabels[d.chunk.i];
      const water = d.values.some((m) => fluid.has(m));
      expect(labels !== undefined, `chunk ${d.chunk.i}`).toBe(water);
      if (labels === undefined) continue;
      expect(labels).toHaveLength(CHUNK_CELLS);
      for (let i = 0; i < CHUNK_CELLS; i++) {
        expect(labels[i] !== 0, `chunk ${d.chunk.i} cell ${i}`).toBe(fluid.has(d.values[i]!));
        expect(labels[i]).toBeLessThanOrEqual(w.water.length);
      }
    }
    // Each body's anchor carries its label, k + 1.
    const s = w.volume.size;
    const nx = s.x / 16, nz = s.z / 16;
    w.water.forEach((b, k) => {
      const c = (b.anchor.x >> 4) + nx * ((b.anchor.z >> 4) + nz * (b.anchor.y >> 4));
      const i = (b.anchor.x & 15) + 16 * ((b.anchor.z & 15) + 16 * (b.anchor.y & 15));
      expect(v.waterLabels[c]![i], b.id).toBe(k + 1);
    });
  });

  it("runs as a generator that yields between chunks, with the same result", () => {
    const w = parse("BlockWorld", tinyJson);
    const r = rulesWith(w.volume);
    const steps = verifyingWorld(w, r);
    let yields = 0;
    let next = steps.next();
    while (!next.done) {
      yields++;
      next = steps.next();
    }
    expect(yields).toBeGreaterThanOrEqual(2 * w.chunks.length); // a decode and a hash per chunk at least
    const whole = verifyWorld(w, r);
    expect(next.value.chunks.map((d) => Array.from(d.values))).toEqual(whole.chunks.map((d) => Array.from(d.values)));
    expect(next.value.waterLabels.map((l) => (l === undefined ? undefined : Array.from(l)))).toEqual(whole.waterLabels.map((l) => (l === undefined ? undefined : Array.from(l))));
  });
});
