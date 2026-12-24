// An omelette folded over mushrooms and herbs (heldItem "food.omelette").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.omelette",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, -2, -2], [3, 1, 2]);
    const egg = c("gold.light"), brown = c("hive.mid");
    // A half moon, the fold behind. What is in it shows along the open side.
    v.box(-4, -2, -2, 3, -2, 0, brown).box(-3, -2, 1, 2, -2, 1, brown).box(-2, -2, 2, 1, -2, 2, brown);
    v.box(-3, -1, -2, 2, -1, 0, brown).box(-3, -1, 1, 2, -1, 1, c("mushroom.stem"));
    for (const [x, name] of [[-3, "forest.moss"], [-1, "lily.pad"], [1, "roof.light"], [2, "forest.moss"]] as const) v.set(x, -1, 1, c(name));
    v.box(-4, 0, -2, 3, 0, 0, egg).box(-3, 0, 1, 2, 0, 1, egg).box(-3, 1, -2, 2, 1, -1, egg);
    v.set(-2, 1, -1, brown).box(1, 1, -2, 2, 1, -2, brown).set(0, 0, 1, brown);
    return { parts: [v.part("omelette")] };
  },
} satisfies AssetSource;
