import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pine } from "../lib/trees.ts";

export default {
  assetId: "flora.pine.small",
  version: 3,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Cosmetic forest dressing (terrain prop)." },
  build: (ctx) => pine(ctx, 1202, 0.68),
} satisfies AssetSource;
