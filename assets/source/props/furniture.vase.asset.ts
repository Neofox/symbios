// A glazed vase with a slim neck, two small handles and blue squares painted around its belly.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.vase",
  version: 1,
  category: "furniture",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 13, 3]);
    const round = [2.3, 2.9, 3.6, 3.6, 3.6, 3.6, 2.9, 2.3, 1.2, 1.2, 1.2, 1.2, 2.3, 2.3];
    v.cyl(0, 0, (y) => round[y]!, 0, 13, (x, y, z) => {
      if (y === 0 || y === 6 || y === 8 || y === 13) return c("cloth.blue");
      // A square of four on each side, between two rings.
      if (y === 1) return c("cloth.blue_light");
      if (y > 2 && y < 5 && (Math.abs(x + 0.5) < 1 || Math.abs(z + 0.5) < 1)) return c("cloth.blue");
      return c("cloth.cream");
    });
    v.box(-1, 13, -1, 0, 13, 0, 0).box(-1, 12, -1, 0, 12, 0, c("cave.dark"));
    for (const [x, inner] of [[-3, -2], [2, 1]] as const) v.box(x, 7, -1, x, 10, 0, c("cloth.blue")).box(inner, 10, -1, inner, 10, 0, c("cloth.blue"));
    return { parts: [v.part("vase")] };
  },
} satisfies AssetSource;
