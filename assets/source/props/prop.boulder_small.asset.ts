import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { boulder } from "../lib/trees.ts";

export default {
  assetId: "prop.boulder_small",
  version: 1,
  category: "prop",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Cosmetic forest dressing (terrain prop)." },
  build: (ctx) => boulder(ctx, 1207, 0.6),
} satisfies AssetSource;
