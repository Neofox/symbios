// A hen's egg (heldItem "food.egg").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { egg } from "../lib/food.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.egg",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    return { parts: [egg(new Vol(ctx, [-2, -2, -2], [1, 1, 1]), ctx.c, -2).part("egg")] };
  },
} satisfies AssetSource;
