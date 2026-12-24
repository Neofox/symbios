// An apple with its stalk and a leaf (heldItem "food.apple").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.apple",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-2, -2, -2], [1, 3, 1]);
    v.box(-2, -2, -1, 1, 1, 0, c("apple.fruit")).box(-1, -2, -2, 0, 1, 1, c("apple.fruit")).box(-2, -1, -2, 1, 0, 1, c("apple.fruit"));
    v.box(-1, -2, -1, 0, -2, 0, c("maple.dark")).box(1, -1, -1, 1, -1, 0, c("maple.dark"));
    v.box(-2, 0, -1, -2, 0, 0, c("cheek.blush"));
    v.set(0, 2, 0, c("bark.dark"));
    v.box(0, 3, 0, 1, 3, 0, c("sprout.dark"));
    return { parts: [v.part("apple")] };
  },
} satisfies AssetSource;
