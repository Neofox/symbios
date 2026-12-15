import { parse } from "@symbios/contracts";
import { createHash } from "node:crypto";
import { describe, expect, it, vi } from "vitest";
import catalog from "../../../../../assets/runtime/manifest.json" with { type: "json" };
import terrain, { SITES } from "../../../../../assets/source/terrain/island.terrain.ts";
import { validateTerrainAssets } from "./island-authoring.ts";
import island from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { islandBlocks } from "../fixtures/island-export.ts";
import { AssetLibrary } from "../render/assets.ts";
import { buildScatter } from "../render/scatter.ts";
import { openingPlants } from "./plant-founders.ts";

const { world, ground } = islandBlocks();

describe("W4 woodland", () => {
  it("preserves the IDs, assets, rotations and positions of every pre-crop prop", () => {
    // JSON.stringify of the complete props array in the c2e5c7d export.
    expect(createHash("sha256").update(JSON.stringify(world.props.slice(0, 1446))).digest("hex"))
      .toBe("e093f35e7a227a2eb964770629971f227ac84889c0a8db3b63ad11753baceddb");
  });

  it.each(["flora.flax", "flora.wheat", "flora.herb"])("places %s relative to the authored fields", species => {
    const fields = SITES.find(site => site.id === "fields")!;
    const patch = world.plants.filter(p => p.species === species);
    expect(patch.length).toBeGreaterThanOrEqual(4);
    for (const { ownerId } of patch) {
      const { x, z } = world.props.find(p => p.id === ownerId)!;
      const inFields = Math.hypot(x - fields.x, z - fields.z) <= fields.r;
      expect(inFields, ownerId).toBe(species !== "flora.herb");
    }
  });

  it("never includes herb or mushroom crop assets in cosmetic scatter", async () => {
    const lib = new AssetLibrary("");
    // Record every scatter layer, even if no tiles pass its density test.
    const layers = vi.spyOn(lib, "definition");
    const scatter = await buildScatter(ground, lib);
    scatter.dispose();
    const assets = layers.mock.calls.map(([asset]) => asset);
    expect(assets).toContain("deco.tuft");
    const crops = parse("WorldManifest", island).scenery
      .filter(k => k.species === "flora.herb" || k.species === "flora.mushroom");
    expect(crops).toHaveLength(2);
    for (const asset of crops.flatMap(k => k.assetIds)) expect(assets).not.toContain(asset);
  });

  it("retains every variant, stage and prop pivot in the sealed opening", () => {
    const plants = openingPlants(parse("WorldManifest", island), world.props);
    expect(plants).toHaveLength(1265);
    expect(plants).toStrictEqual(world.plants.slice(3));
    expect(new Set(plants.map(p => JSON.stringify(p.support))).size).toBe(1265);
    const counts: Record<string, number> = {};
    for (const p of plants) counts[p.assetId] = (counts[p.assetId] ?? 0) + 1;
    expect(counts).toEqual({
      "flora.pine.small": 340, "flora.pine.tall": 320, "flora.birch": 53, "flora.birch.small": 36,
      "flora.maple": 34, "flora.tree.round": 138, "flora.tree.round_small": 73,
      "flora.apple_tree": 23, "flora.shrub": 216,
      "flora.flax": 9, "flora.wheat": 11, "deco.flower_white": 8, "deco.mushroom": 4,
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
