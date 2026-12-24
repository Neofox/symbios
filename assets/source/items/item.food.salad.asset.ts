// A bowl of salad, heaped (heldItem "food.salad").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { bowl, DISH } from "../lib/food.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.salad",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [...DISH.min], [...DISH.max]);
    bowl(v, c, c("carrot.leaf"), [[1, 1, c("carrot.orange")]]).box(-2, 1, -1, 0, 1, 1, c("sprout.mid")).box(-1, 2, 0, 0, 2, 0, c("sprout.light"));
    v.set(0, 1, -1, c("apple.fruit"));
    v.set(-2, 1, 1, c("carrot.orange"));
    return { parts: [v.part("salad")] };
  },
} satisfies AssetSource;
