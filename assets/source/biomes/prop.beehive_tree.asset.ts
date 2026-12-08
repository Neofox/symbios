import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { beehiveTree } from "../lib/biomes.ts";

export default {
  assetId: "prop.beehive_tree",
  version: 1,
  category: "prop",
  footprint: { width: 4, depth: 4 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Old hollow tree with a wild hive, landmark of the wildflower meadow (POI: beehive_meadow)." },
  build: (ctx) => beehiveTree(ctx, 2341),
} satisfies AssetSource;
