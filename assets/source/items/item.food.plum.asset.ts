// A plum (heldItem "food.plum").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.plum",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-2, -2, -1], [1, 2, 1]);
    v.box(-1, -2, -1, 0, 1, 1, c("study_stone_7")).box(-2, -1, -1, 1, 0, 1, c("study_stone_7"));
    v.box(-1, -2, 0, 0, -2, 0, c("study_stone_6")).box(0, -1, 1, 0, 1, 1, c("study_stone_8"));
    v.set(-2, 0, 0, c("cloth.blue_light"));
    v.set(0, 2, 0, c("bark.dark"));
    return { parts: [v.part("plum")] };
  },
} satisfies AssetSource;
