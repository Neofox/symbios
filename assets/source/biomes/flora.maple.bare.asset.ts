import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { maple } from "../lib/biomes.ts";

export default {
  assetId: "flora.maple.bare",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Leafless maple: the trunk and its branches, no crown." },
  build: (ctx) => maple(ctx, 2311, true),
} satisfies AssetSource;
