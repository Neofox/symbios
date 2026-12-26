import { parse } from "@symbios/contracts";
import { createHash } from "node:crypto";
import { describe, expect, it, vi } from "vitest";
import catalog from "../../../../../assets/runtime/manifest.json" with { type: "json" };
import terrain, { islandPlan } from "../../../../../assets/source/terrain/island.terrain.ts";
import { validateTerrainAssets } from "./island-authoring.ts";
import island from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { islandBlocks } from "../fixtures/island-export.ts";
import { AssetLibrary } from "../render/assets.ts";
import { buildScatter } from "../render/scatter.ts";
import { openingPlants } from "./plant-founders.ts";

const { world, ground } = islandBlocks();

describe("W4 woodland", () => {
  it("pins all pivots and the two flower banks replanted on level soil", () => {
    // Retire the two pivots that clipped the hillside. The ID ledger keeps both entries.
    expect(world.props.filter(p => p.assetId === "prop.flower_bank")).toEqual([
      { id: "scn_001364", assetId: "prop.flower_bank", x: -18.5, y: 6.5, z: 5, rotation: 0 },
      { id: "scn_001365", assetId: "prop.flower_bank", x: -19, y: 6.5, z: 16, rotation: 1 },
    ]);
    expect(createHash("sha256").update(JSON.stringify(world.props)).digest("hex"))
      .toBe("cdc3cc0d26c31cf57e3fd84ce4502e54255000acbc050b48e37fd32d380eaffe");
  });

  it.each(["flora.flax", "flora.wheat", "flora.herb"])("places %s on the authored plots", species => {
    // Each plot sows its species on the crown and puts two fruiting stands on its loam ring, all
    // inside the plot's box.
    const plots = islandPlan().plots;
    const patch = world.plants.filter(p => p.species === species);
    expect(patch.length).toBeGreaterThanOrEqual(4);
    for (const { ownerId } of patch) {
      const { x, z } = world.props.find(p => p.id === ownerId)!;
      const onPlot = plots.some(b => x >= b.x0 && x <= b.x1 && z >= b.z0 && z <= b.z1);
      expect(onPlot, ownerId).toBe(true);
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
    expect(plants).toHaveLength(1187);
    expect(plants).toStrictEqual(world.plants.slice(3));
    expect(new Set(plants.map(p => JSON.stringify(p.support))).size).toBe(1187);
    const counts: Record<string, number> = {};
    for (const p of plants) counts[p.assetId] = (counts[p.assetId] ?? 0) + 1;
    expect(counts).toEqual({
      "flora.pine.small": 263, "flora.pine.tall": 295, "flora.birch": 45, "flora.birch.small": 26,
      "flora.maple": 30, "flora.tree.round": 109, "flora.tree.round_small": 66,
      "flora.apple_tree": 13, "flora.plum": 15, "flora.oak_tree.large": 5, "flora.berry_bush": 28,
      "flora.shrub": 236, "flora.flax": 12, "flora.wheat": 12, "deco.flower_white": 12, "deco.mushroom": 11,
      "flora.giant_mushroom": 6, "prop.beehive_tree": 1, "prop.flower_bank": 2,
    });
    expect(plants.find(p => p.ownerId === "scn_000064")).toMatchObject({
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
