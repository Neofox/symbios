// A cup with foam on top (heldItem "food.fermented_drink").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { cup, DISH } from "../lib/food.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.fermented_drink",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [...DISH.min], [...DISH.max]);
    cup(v, c, c("flower.white")).box(-1, 2, -1, 0, 2, 0, c("cloth.cream"));
    return { parts: [v.part("fermented_drink")] };
  },
} satisfies AssetSource;
