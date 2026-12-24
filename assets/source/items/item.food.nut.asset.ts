// Two nuts, one still in its cup (heldItem "food.nut").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.nut",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-3, -1, -1], [2, 2, 1]);
    v.box(-3, -1, -1, -1, 0, 1, c("roof.mid")).box(-3, 1, -1, -1, 1, 1, c("beam.dark"));
    v.set(-2, 2, 0, c("bark.dark"));
    v.box(0, -1, 0, 2, 0, 1, c("roof.light")).box(0, 0, 0, 0, 0, 1, c("trim.cream"));
    return { parts: [v.part("nut")] };
  },
} satisfies AssetSource;
