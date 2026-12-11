import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { broadleaf } from "../lib/trees.ts";

export default {
  assetId: "flora.tree.round_small",
  version: 3,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Cosmetic forest dressing (terrain prop)." },
  build: (ctx) => broadleaf(ctx, 1204, 0.72),
} satisfies AssetSource;
