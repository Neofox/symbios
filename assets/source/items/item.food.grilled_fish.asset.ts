// A fish grilled on a twig (heldItem "food.grilled_fish"), lying like the fresh one.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.grilled_fish",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, -2, -1], [6, 2, 1]);
    // The twig goes through it from end to end.
    v.box(-8, 0, 0, 6, 0, 0, c("bark.light"));
    v.box(-3, -1, -1, 2, 0, 1, c("roof.light")).box(-2, -2, 0, 1, -2, 0, c("birch.leaf_light"));
    v.box(-3, 1, 0, 2, 1, 0, c("roof.mid")).box(-1, 2, 0, 0, 2, 0, c("roof.dark"));
    v.box(3, -1, -1, 3, 0, 1, c("roof.mid")).box(4, -1, 0, 4, 0, 0, c("roof.mid"));
    // The marks of the fire.
    for (const x of [-2, 0, 2]) v.box(x, -1, -1, x, 0, 1, c("beam.dark")).set(x, 1, 0, c("beam.dark"));
    v.box(-4, -1, 0, -4, 0, 0, c("roof.mid"));
    for (const [y0, y1] of [[1, 2], [-2, -1]] as const) v.box(-6, y0, 0, -5, y1, 0, c("roof.dark"));
    return { parts: [v.part("grilled_fish")] };
  },
} satisfies AssetSource;
