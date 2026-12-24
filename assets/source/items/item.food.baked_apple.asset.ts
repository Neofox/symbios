// An apple from the fire: brown, wrinkled and burst at the top (heldItem "food.baked_apple").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.baked_apple",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-2, -2, -2], [1, 2, 1]);
    v.box(-2, -2, -1, 1, 1, 0, c("roof.mid")).box(-1, -2, -2, 0, 1, 1, c("roof.mid")).box(-2, -1, -2, 1, 0, 1, c("roof.mid"));
    v.box(-1, -2, -1, 0, -2, 0, c("roof.dark")).box(1, -1, -1, 1, -1, 0, c("roof.dark"));
    v.box(-2, 0, -1, -2, 0, 0, c("maple.orange"));
    v.box(-1, 1, -1, 0, 1, 0, c("trim.cream"));
    v.set(0, 2, 0, c("bark.dark"));
    v.set(1, 0, -1, c("roof.ridge"));
    v.set(-1, -1, 1, c("roof.ridge"));
    return { parts: [v.part("baked_apple")] };
  },
} satisfies AssetSource;
