import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { birch } from "../lib/biomes.ts";

export default {
  assetId: "flora.birch.small.bare",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Leafless young birch: the trunk and its branches, no crown." },
  build: (ctx) => birch(ctx, 2302, 0.55, true),
} satisfies AssetSource;
