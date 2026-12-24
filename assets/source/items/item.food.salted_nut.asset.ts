// Nuts with grains of salt on them (heldItem "food.salted_nut").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.salted_nut",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-3, -1, -1], [2, 1, 2]);
    v.box(-3, -1, -1, -1, 0, 0, c("roof.light")).box(0, -1, 0, 2, 0, 1, c("roof.mid")).box(-2, -1, 1, -1, 0, 2, c("roof.light"));
    for (const [x, z] of [[-3, -1], [-1, 0], [1, 0], [2, 1], [-2, 2]] as const) v.set(x, 1, z, c("flower.white"));
    return { parts: [v.part("salted_nut")] };
  },
} satisfies AssetSource;
