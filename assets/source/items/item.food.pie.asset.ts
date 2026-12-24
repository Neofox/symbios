// A round pie with a lattice, and fruit showing through (heldItem "food.pie").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.pie",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, -2, -4], [3, 1, 3]);
    v.box(-3, -2, -4, 2, -1, 3, c("roof.mid")).box(-4, -2, -3, 3, -1, 2, c("roof.mid"));
    v.box(-3, 0, -4, 2, 0, 3, c("maple.orange")).box(-4, 0, -3, 3, 0, 2, c("maple.orange"));
    // The fruit, and two strips of dough each way over it.
    v.box(-3, 0, -3, 2, 0, 2, c("apple.fruit"));
    for (const at of [-2, 1]) v.box(at, 1, -3, at, 1, 2, c("roof.light")).box(-3, 1, at, 2, 1, at, c("roof.light"));
    return { parts: [v.part("pie")] };
  },
} satisfies AssetSource;
