// A jar of jam under a cloth (heldItem "food.jam").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.jam",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-2, -3, -2], [1, 2, 1]);
    v.box(-2, -3, -2, 1, 0, 1, c("study_stone_15"));
    v.box(-2, -2, -2, -2, -1, 1, c("apple.fruit")).box(-1, -2, 1, 0, -1, 1, c("cloth.cream"));
    v.box(-2, 1, -2, 1, 1, 1, c("cloth.cream")).box(-1, 2, -1, 0, 2, 0, c("cloth.cream"));
    for (const x of [-2, 1]) for (const z of [-2, 1]) v.set(x, 1, z, c("scarf.rust"));
    return { parts: [v.part("jam")] };
  },
} satisfies AssetSource;
