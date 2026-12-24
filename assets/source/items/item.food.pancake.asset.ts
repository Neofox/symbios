// Three pancakes on top of each other, with a berry (heldItem "food.pancake").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.pancake",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-3, -2, -3], [2, 2, 2]);
    for (const [y, name] of [[-2, "roof.mid"], [-1, "birch.leaf_light"], [0, "maple.orange"]] as const) v.box(-3, y, -2, 2, y, 1, c(name)).box(-2, y, -3, 1, y, 2, c(name));
    v.box(-2, 1, -1, 0, 1, 0, c("straw.mid"));
    v.set(-1, 2, 0, c("scarf.rust"));
    return { parts: [v.part("pancake")] };
  },
} satisfies AssetSource;
