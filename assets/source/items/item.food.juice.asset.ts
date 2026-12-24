// A cup of juice (heldItem "food.juice").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { cup, DISH } from "../lib/food.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.juice",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [...DISH.min], [...DISH.max]);
    cup(v, c, c("apple.fruit"));
    return { parts: [v.part("juice")] };
  },
} satisfies AssetSource;
