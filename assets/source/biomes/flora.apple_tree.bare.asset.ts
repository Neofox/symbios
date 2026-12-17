import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { appleTree } from "../lib/biomes.ts";

export default {
  assetId: "flora.apple_tree.bare",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Leafless orchard apple tree: the trunk and its branches, no crown, fruit or windfalls." },
  build: (ctx) => appleTree(ctx, 2321, true),
} satisfies AssetSource;
