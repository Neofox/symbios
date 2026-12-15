// A dyed wool hanging with a double diamond, stepped border and tassels.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.hanging",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 22, 3]);
    for (const x of [-7, 5]) {
      v.box(x, 0, -4, x + 1, 1, 3, c("hull.dark"));
      v.box(x, 2, -2, x + 1, 20, -1, c("plank.dark"));
    }
    v.box(-8, 20, -1, 7, 21, 0, c("hull.light"));
    for (const x of [-5, 3]) v.box(x, 19, -1, x + 1, 22, 1, c("trim.cream"));
    v.box(-6, 5, 0, 5, 19, 0, (x, y) => {
      const d = Math.abs(x + 0.5) + Math.abs(y - 12.5);
      if (d === 4 || y === 6 || y === 18) return c("cloth.cream");
      if (d <= 2 || y === 5) return c("brass.worn");
      return c(x < -4 || x > 3 || d === 5 ? "cloth.blue" : "rune.dim");
    });
    for (let x = -5; x <= 5; x += 2) v.box(x, 3, 0, x, 4, 0, c("rope.mid"));
    return { parts: [v.part("hanging")] };
  },
} satisfies AssetSource;
