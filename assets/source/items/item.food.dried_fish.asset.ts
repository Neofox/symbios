// A fish split open and dried in the wind, with the string that it hung on (heldItem "food.dried_fish").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.dried_fish",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-6, -1, -3], [6, 1, 2]);
    const skin = c("driftwood.dark"), flesh = c("fur.mid");
    // Both halves lie flat, with the bones between them.
    v.box(-3, -1, -2, 3, -1, 1, skin).box(-2, -1, -3, 1, -1, 2, skin).box(-3, 0, -2, 2, 0, 1, flesh);
    v.box(-3, 0, -1, 3, 0, 0, c("sand.light"));
    for (const x of [-2, 0, 2]) v.set(x, 0, -2, c("fur.shade")).set(x, 0, 1, c("fur.shade"));
    v.box(4, -1, -1, 5, 0, 0, skin).set(5, 0, 0, c("eye.dark")).set(5, 0, -1, c("eye.dark"));
    v.box(-4, -1, -1, -4, 0, 0, c("rope.mid")).box(-5, -1, -2, -5, -1, 1, skin).box(-6, -1, -3, -6, -1, -2, skin).box(-6, -1, 1, -6, -1, 2, skin);
    v.box(-5, 0, 0, -5, 1, 0, c("rope.mid"));
    return { parts: [v.part("dried_fish")] };
  },
} satisfies AssetSource;
