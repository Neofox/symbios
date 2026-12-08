import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { giantMushroom } from "../lib/biomes.ts";

export default {
  assetId: "flora.giant_mushroom",
  version: 1,
  category: "flora",
  footprint: { width: 4, depth: 4 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Giant mushroom, landmark of the glowing mushroom glade (POI: mushroom_glade)." },
  build: (ctx) => giantMushroom(ctx, 2331),
} satisfies AssetSource;
