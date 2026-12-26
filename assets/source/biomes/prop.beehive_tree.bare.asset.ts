import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { beehiveTree } from "../lib/biomes.ts";

export default {
  assetId: "prop.beehive_tree.bare",
  version: 1,
  category: "prop",
  footprint: { width: 4, depth: 4 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline", notes: "The same hollow trunk and hanging hive through winter." },
  build: (ctx) => beehiveTree(ctx, 2341, true),
} satisfies AssetSource;
