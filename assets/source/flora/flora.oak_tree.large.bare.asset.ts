import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { buildOak } from "./flora.oak_tree.large.asset.ts";

export default {
  assetId: "flora.oak_tree.large.bare",
  version: 1,
  category: "flora",
  footprint: { width: 4, depth: 4 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Leafless old oak: the trunk and its branches, no crown; the twig piles stay." },
  build: (ctx) => buildOak(ctx, true),
} satisfies AssetSource;
