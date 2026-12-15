// A block print of the island at sunrise, propped on a double-footed easel.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.print",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 16, 3]);
    for (const x of [-5, 3]) {
      v.box(x, 0, -4, x + 1, 0, 3, c("beam.dark"));
      v.box(x, 1, -1, x + 1, 14, 0, c("hull.light"));
    }
    v.box(-8, 3, 0, 7, 16, 1, c("hull.dark")).box(-7, 4, 1, 6, 15, 1, c("cloth.cream"));
    v.box(-8, 3, 2, 7, 3, 2, c("plank.light"));
    v.box(1, 10, 1, 4, 13, 1, c("carrot.orange")).box(2, 13, 1, 3, 14, 1, c("carrot.orange"));
    for (let x = -6; x <= 5; x++) {
      const ridge = Math.max(7, 12 - Math.abs(x + 2), 10 - Math.abs(x - 3));
      v.box(x, 7, 1, x, ridge, 1, c(x >= 0 ? "rune.dim" : "cloth.blue"));
      v.box(x, 5, 1, x, 6, 1, c("cloth.blue_light"));
    }
    v.box(0, 6, 1, 2, 6, 1, c("cloth.cream"));
    return { parts: [v.part("print")] };
  },
} satisfies AssetSource;
