import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { birch } from "../lib/biomes.ts";

export default {
  assetId: "flora.birch.small",
  version: 1,
  category: "flora",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Young autumn birch, about 3.3 m (south-west birch wood)." },
  build: (ctx) => birch(ctx, 2302, 0.55),
} satisfies AssetSource;
