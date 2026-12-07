import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { shrub } from "../lib/trees.ts";

export default {
  assetId: "flora.shrub",
  version: 1,
  category: "flora",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Cosmetic forest dressing (terrain prop)." },
  build: (ctx) => shrub(ctx, 1205, 1),
} satisfies AssetSource;
