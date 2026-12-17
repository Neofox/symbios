import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { broadleaf } from "../lib/trees.ts";

export default {
  assetId: "flora.tree.round.bare",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Leafless round tree: the trunk and its branches, no crown." },
  build: (ctx) => broadleaf(ctx, 1203, 1, true),
} satisfies AssetSource;
