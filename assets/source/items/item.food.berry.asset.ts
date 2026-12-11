// A handful of berries, held in the creature's paw (heldItem "food.berry").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.berry",
  version: 2,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build: (ctx) => {
    const c = ctx.c;
    const v = new Vol(ctx, [-1, -1, -1], [1, 1, 1]);
    v.box(-1, -1, -1, 0, -1, 0, c("berry.red"));
    v.set(1, -1, 0, c("berry.dark"));
    v.set(0, 0, 0, c("berry.red"));
    v.set(0, 0, -1, c("berry.shine"));
    v.set(-1, 0, 1, c("bush.light"));
    return { parts: [v.part("berries")] };
  },
} satisfies AssetSource;
