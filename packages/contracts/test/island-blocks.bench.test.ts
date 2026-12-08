import { readFileSync } from "node:fs";
import { join } from "node:path";
import { gunzipSync } from "node:zlib";
import { describe, expect, it } from "vitest";
import islandManifest from "../../../worlds/island/manifest.json" with { type: "json" };
import { decodeRuns, decodeWet, validateWorld, verifyFingerprints } from "../src/blocks.ts";
import type { BlockRules, BlockWorld } from "../src/generated/types.ts";
import { parse } from "../src/validate.ts";

const exportPath = join(import.meta.dirname, "../../../assets/runtime/world/island.blocks.json.gz");

function bestOf(fn: () => void): number {
  let best = Infinity;
  for (let i = 0; i < 3; i++) {
    const start = performance.now();
    fn();
    best = Math.min(best, performance.now() - start);
  }
  return best;
}

describe("island block export", () => {
  it("the island export decodes and verifies within budget", () => {
    const gz = readFileSync(exportPath);
    const json = JSON.parse(gunzipSync(gz).toString("utf8")) as unknown;
    const rules = (islandManifest as unknown as { blocks: BlockRules }).blocks;

    let world!: BlockWorld;
    const ajvMs = bestOf(() => {
      world = parse("BlockWorld", json);
    });

    const decodeMs = bestOf(() => {
      for (const c of world.chunks) {
        decodeRuns(c.data, world.materials.length);
        if (c.wet !== undefined) decodeWet(c.wet);
      }
    });

    const validateMs = bestOf(() => validateWorld(world, rules));
    // verifyFingerprints throws unless the recomputed world fingerprint equals world.fingerprint.
    const verifyMs = bestOf(() => verifyFingerprints(world));

    console.log(`island export gzip size: ${gz.length} bytes`);
    console.log(`island export chunks present: ${world.chunks.length}`);
    console.log(`ts ajv parse (best of 3): ${ajvMs.toFixed(1)} ms`);
    console.log(`ts decode all chunks (best of 3): ${decodeMs.toFixed(1)} ms`);
    console.log(`ts validateWorld (best of 3): ${validateMs.toFixed(1)} ms`);
    console.log(`ts verifyFingerprints (best of 3): ${verifyMs.toFixed(1)} ms`);
    console.log(`world fingerprint: ${world.fingerprint}`);

    expect(gz.length).toBeLessThanOrEqual(2 * 1024 * 1024);
    expect(ajvMs).toBeLessThanOrEqual(500);
    expect(decodeMs).toBeLessThanOrEqual(150);
  });
});
