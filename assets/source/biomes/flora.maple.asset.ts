import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { maple } from "../lib/biomes.ts";

export default {
  assetId: "flora.maple",
  version: 1,
  category: "flora",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Autumn maple, about 5.5 m." },
  build: (ctx) => maple(ctx, 2311),
} satisfies AssetSource;
