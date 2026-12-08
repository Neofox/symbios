import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { birch } from "../lib/biomes.ts";

export default {
  assetId: "flora.birch",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Autumn birch, about 6 m (south-west birch wood)." },
  build: (ctx) => birch(ctx, 2301, 1),
} satisfies AssetSource;
