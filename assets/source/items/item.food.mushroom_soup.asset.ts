// A bowl of mushroom soup (heldItem "food.mushroom_soup").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { bowl, DISH } from "../lib/food.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.mushroom_soup",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [...DISH.min], [...DISH.max]);
    bowl(v, c, c("giant.gill"), [[-1, -1, c("mushroom.cap")], [0, 0, c("mushroom.stem")], [-2, 1, c("mushroom.stem")]]);
    return { parts: [v.part("mushroom_soup")] };
  },
} satisfies AssetSource;
