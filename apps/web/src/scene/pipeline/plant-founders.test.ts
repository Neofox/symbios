import { parse } from "@symbios/contracts";
import { readFileSync } from "node:fs";
import { gunzipSync } from "node:zlib";
import { describe, expect, it } from "vitest";
import catalog from "../../../../../assets/runtime/manifest.json" with { type: "json" };
import terrain from "../../../../../assets/source/terrain/island.terrain.ts";
import { validateTerrainAssets } from "./island-authoring.ts";
import island from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { openingPlants } from "./plant-founders.ts";

const world = parse("BlockWorld", JSON.parse(gunzipSync(readFileSync(
  new URL("../../../../../assets/runtime/world/island.blocks.json.gz", import.meta.url),
)).toString()));

describe("W4 woodland", () => {
  it("retains every variant, stage and prop pivot in the sealed opening", () => {
    const plants = openingPlants(parse("WorldManifest", island), world.props);
    expect(plants).toHaveLength(1233);
    expect(plants).toStrictEqual(world.plants.slice(3));
    expect(new Set(plants.map(p => JSON.stringify(p.support))).size).toBe(1233);
    const counts: Record<string, number> = {};
    for (const p of plants) counts[p.assetId] = (counts[p.assetId] ?? 0) + 1;
    expect(counts).toEqual({
      "flora.pine.small": 340, "flora.pine.tall": 320, "flora.birch": 53, "flora.birch.small": 36,
      "flora.maple": 34, "flora.tree.round": 138, "flora.tree.round_small": 73,
      "flora.apple_tree": 23, "flora.shrub": 216,
    });
    expect(plants.find(p => p.ownerId === "scn_000232")).toMatchObject({
      species: "flora.pine", stage: "young", products: expect.arrayContaining([{ itemType: "block.log", fill: "partial" }]),
    });
  });

  it("checks even future stage variants against the asset catalog", () => {
    const m = structuredClone(parse("WorldManifest", island));
    m.vegetation.species[0]!.stages[5]!.assets = ["flora.missing"];
    expect(() => validateTerrainAssets(terrain.build(), m, parse("AssetManifest", catalog))).toThrow(/flora.missing/);
  });

  it("rejects unbound scenery founders", () => {
    const m = structuredClone(parse("WorldManifest", island));
    m.vegetation.founders.push({ ...m.vegetation.founders[0]!, ownerId: "scn_999999" });
    expect(() => openingPlants(m, world.props)).toThrow(/unbound founder/);
  });

  it("rejects a swapped species", () => {
    const m = structuredClone(parse("WorldManifest", island));
    m.scenery.find(k => k.assetIds.includes("flora.pine.small"))!.species = "flora.birch";
    expect(() => openingPlants(m, world.props)).toThrow(/opening/);
  });
});
