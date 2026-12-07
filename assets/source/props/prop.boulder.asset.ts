import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { boulder } from "../lib/trees.ts";

export default {
  assetId: "prop.boulder",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Cosmetic forest dressing (terrain prop)." },
  build: (ctx) => boulder(ctx, 1206, 1),
} satisfies AssetSource;
