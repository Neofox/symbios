// A fried egg, brown at the edge (heldItem "food.fried_egg").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.fried_egg",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-3, -1, -3], [3, 1, 2]);
    v.box(-3, -1, -2, 2, -1, 1, c("roof.light")).box(-2, -1, -3, 1, -1, 2, c("roof.light")).set(3, -1, 0, c("roof.light"));
    v.box(-2, -1, -2, 1, -1, 1, c("cloth.cream")).box(-3, -1, -1, 2, -1, 0, c("cloth.cream")).box(-1, -1, -3, 0, -1, 2, c("cloth.cream"));
    v.box(-2, 0, -1, 1, 0, 1, c("mushroom.spot")).set(1, 0, 1, 0);
    v.box(-1, 0, -1, 0, 1, 0, c("hive.mid")).set(-1, 1, -1, c("gold.light"));
    return { parts: [v.part("fried_egg")] };
  },
} satisfies AssetSource;
