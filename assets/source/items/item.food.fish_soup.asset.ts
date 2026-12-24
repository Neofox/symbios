// A bowl of fish soup (heldItem "food.fish_soup").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { bowl, DISH } from "../lib/food.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.fish_soup",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [...DISH.min], [...DISH.max]);
    bowl(v, c, c("trim.cream"), [[-2, -1, c("glass.day")], [-1, -1, c("glass.day")], [0, 1, c("sprout.dark")], [1, -2, c("carrot.orange")]]);
    return { parts: [v.part("fish_soup")] };
  },
} satisfies AssetSource;
