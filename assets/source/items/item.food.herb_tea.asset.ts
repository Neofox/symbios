// A cup of tea with a leaf in it (heldItem "food.herb_tea").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { cup, DISH } from "../lib/food.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.herb_tea",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [...DISH.min], [...DISH.max]);
    cup(v, c, c("birch.leaf"));
    v.set(0, 1, 0, c("sprout.dark"));
    return { parts: [v.part("herb_tea")] };
  },
} satisfies AssetSource;
