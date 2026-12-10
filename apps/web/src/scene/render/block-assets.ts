import type { AssetManifest, StaticProp, WorldManifest } from "@symbios/contracts";
import type { BlockStore } from "../blocks/store.ts";
import { liquidLook } from "./liquid-looks.ts";

const sameVolume = (a: BlockStore["volume"], b: BlockStore["volume"]): boolean =>
  a.blockMeters === b.blockMeters &&
  a.chunkSize === b.chunkSize &&
  a.origin.x === b.origin.x &&
  a.origin.y === b.origin.y &&
  a.origin.z === b.origin.z &&
  a.size.x === b.size.x &&
  a.size.y === b.size.y &&
  a.size.z === b.size.z;

/**
 * Checks a verified block world before the scene draws it: the asset catalog is the world
 * manifest's version and voxel size, the store is the manifest's world with its volume and
 * material table, every fluid material has a liquid look (plan 5, I33), every recipe station and
 * every exported prop names a catalog asset, and every prop's pivot lies inside the volume's
 * footprint. Throws on the first mismatch.
 */
export function validateBlockAssets(
  store: Pick<BlockStore, "worldId" | "volume" | "materials"> & { readonly props: readonly StaticProp[] },
  world: WorldManifest,
  catalog: AssetManifest,
): void {
  if (world.assetManifestVersion !== catalog.manifestVersion) {
    throw new Error(`blocks: catalog version ${catalog.manifestVersion} is not the world manifest's ${world.assetManifestVersion}`);
  }
  if (world.blocks.voxelMeters !== catalog.voxelSizeMeters) {
    throw new Error(`blocks: catalog voxel size ${catalog.voxelSizeMeters} m is not the world manifest's ${world.blocks.voxelMeters} m`);
  }
  if (store.worldId !== world.worldId) throw new Error(`blocks: the store is world ${store.worldId}, the manifest ${world.worldId}`);
  if (!sameVolume(store.volume, world.blocks.volume)) throw new Error("blocks: the store's volume is not the world manifest's");
  const slugs = world.blocks.materials.map((m) => m.slug);
  if (store.materials.length !== slugs.length || store.materials.some((m, i) => m !== slugs[i])) {
    throw new Error("blocks: the store's material table is not the world manifest's");
  }
  for (const m of world.blocks.materials) {
    if (m.category !== "fluid") continue;
    try {
      liquidLook(m.slug);
    } catch (e) {
      throw new Error(`blocks: fluid material "${m.slug}" has no liquid look`, { cause: e });
    }
  }
  const assets = new Set(catalog.assets.map((a) => a.assetId));
  if (assets.size !== catalog.assets.length) throw new Error("blocks: duplicate catalog asset id");
  for (const { stationAssetId } of world.recipes) {
    if (stationAssetId !== undefined && !assets.has(stationAssetId)) throw new Error(`blocks: unknown station asset ${stationAssetId}`);
  }
  const v = store.volume;
  const maxX = v.origin.x + v.size.x * v.blockMeters;
  const maxZ = v.origin.z + v.size.z * v.blockMeters;
  for (const p of store.props) {
    if (!assets.has(p.assetId)) throw new Error(`blocks: prop references unknown asset ${p.assetId}`);
    if (!(p.x >= v.origin.x && p.x < maxX && p.z >= v.origin.z && p.z < maxZ)) {
      throw new Error(`blocks: ${p.assetId} pivot (${p.x}, ${p.z}) is outside the block volume`);
    }
  }
}
