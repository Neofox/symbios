// A few cut reeds (heldItem "material.reed"), also what a line brings up now and then.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.material.reed",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-1, -1, -5], [1, 1, 5]);
    v.box(0, 0, -5, 0, 0, 5, c("reed.mid")).box(0, 0, 3, 0, 0, 4, c("cattail.head"));
    v.box(-1, -1, -4, -1, -1, 3, c("reed.dry")).box(1, -1, -5, 1, -1, 2, c("reed.mid"));
    v.box(-1, 0, -1, 1, 0, -1, c("rope.mid"));
    return { parts: [v.part("reeds")] };
  },
} satisfies AssetSource;
