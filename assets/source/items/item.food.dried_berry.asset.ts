// Dried berries on a string (heldItem "food.dried_berry").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.dried_berry",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-5, -2, -1], [4, 1, 1]);
    v.box(-5, -1, 0, 4, -1, 0, c("rope.mid")).set(-5, 0, 0, c("rope.mid")).set(4, 0, 0, c("rope.mid"));
    // They have shrunk, each in its own way, and hang a little lower in the middle.
    for (const [x, y, name] of [[-4, -1, "study_stone_15"], [-1, -2, "giant.cap_dark"], [2, -1, "study_stone_15"]] as const) {
      v.box(x, y, -1, x + 1, y + 1, 1, c(name)).set(x, y + 1, 1, c("giant.cap")).set(x + 1, y, -1, 0).set(x + 1, y + 1, 1, 0);
    }
    return { parts: [v.part("dried_berries")] };
  },
} satisfies AssetSource;
