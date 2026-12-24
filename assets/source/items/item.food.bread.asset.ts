// A loaf with three cuts across its crust (heldItem "food.bread").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.bread",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, -2, -2], [3, 1, 1]);
    v.box(-4, -2, -1, 3, 0, 0, c("roof.light")).box(-3, -2, -2, 2, 0, 1, c("roof.light"));
    v.box(-3, 1, -1, 2, 1, 0, c("maple.orange")).box(-3, -2, -2, 2, -2, 1, c("roof.mid"));
    for (const x of [-2, 0, 2]) v.box(x, 1, -1, x, 1, 0, c("trim.cream"));
    return { parts: [v.part("bread")] };
  },
} satisfies AssetSource;
