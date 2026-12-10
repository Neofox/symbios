import { readFileSync } from "node:fs";
import { parse } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { TEST_SLURRY } from "../blocks/test-fixture.ts";
import { islandBlocks } from "../fixtures/island-export.ts";
import { validateBlockAssets } from "./block-assets.ts";

const world = parse("WorldManifest", islandManifest);
const catalog = parse("AssetManifest", JSON.parse(readFileSync(new URL("../../../../../assets/runtime/manifest.json", import.meta.url), "utf8")));
const { store } = islandBlocks();
const like = (over: Partial<Pick<typeof store, "worldId" | "volume" | "materials" | "props">>) => ({
  worldId: store.worldId,
  volume: store.volume,
  materials: store.materials,
  props: store.props,
  ...over,
});

describe("validateBlockAssets: the verified world against the world manifest and the asset catalog", () => {
  it("accepts the committed island export", () => {
    expect(() => validateBlockAssets(store, world, catalog)).not.toThrow();
  });

  it("rejects a catalog of another version or voxel size", () => {
    expect(() => validateBlockAssets(store, world, { ...catalog, manifestVersion: "9.9.9" })).toThrow(/catalog version/);
    expect(() => validateBlockAssets(store, world, { ...catalog, voxelSizeMeters: 0.125 })).toThrow(/voxel size/);
  });

  it("rejects a store of another world, volume or material table", () => {
    expect(() => validateBlockAssets(like({ worldId: "wld_other" }), world, catalog)).toThrow(/wld_other/);
    expect(() => validateBlockAssets(like({ volume: { ...store.volume, blockMeters: 1 } }), world, catalog)).toThrow(/volume/);
    expect(() => validateBlockAssets(like({ materials: [...store.materials].reverse() }), world, catalog)).toThrow(/material table/);
  });

  it("rejects a prop of an unknown asset, or with its pivot outside the volume", () => {
    const p = store.props[0]!;
    expect(() => validateBlockAssets(like({ props: [{ ...p, assetId: "prop.nowhere" }] }), world, catalog)).toThrow(/prop\.nowhere/);
    const v = store.volume;
    const far = v.origin.x + v.size.x * v.blockMeters + 1;
    expect(() => validateBlockAssets(like({ props: [{ ...p, x: far }] }), world, catalog)).toThrow(/outside the block volume/);
  });

  it("a fluid material with no look is refused", () => {
    // Plan 5, L3 and I33: a world whose rules hold a liquid LIQUID_LOOKS lacks is an asset refusal,
    // which PublicationFeed never reloads.
    const slurry = { ...world, blocks: { ...world.blocks, materials: [...world.blocks.materials, TEST_SLURRY] } };
    expect(() => validateBlockAssets(like({ materials: [...store.materials, "test_slurry"] }), slurry, catalog)).toThrow(/"test_slurry"/);
  });
});
