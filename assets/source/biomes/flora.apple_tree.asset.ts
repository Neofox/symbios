import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { appleTree } from "../lib/biomes.ts";

export default {
  assetId: "flora.apple_tree",
  version: 1,
  category: "flora",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Orchard apple tree with fruit and a few blossoms, about 3.5 m." },
  build: (ctx) => appleTree(ctx, 2321),
} satisfies AssetSource;
