// A brass telescope on three legs. It looks up over its front, and its eyepiece is as high as the
// creature's eyes.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.telescope",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -8], [7, 31, 7]);
    for (const [x, z] of [[-6, 5], [6, 5], [0, -6]] as const) {
      for (let y = 0; y < 18; y++) {
        const left = 1 - y / 18, at = Math.round(x * left), to = Math.round(z * left);
        v.box(at - 1, y, to - 1, at, y, to, c(y < 2 ? "beam.dark" : "beam.mid"));
      }
    }
    v.box(-1, 17, -1, 0, 20, 0, c("beam.dark")).box(-2, 8, -2, 1, 8, 1, c("beam.dark"));
    // The tube, thicker toward the sky, in three pieces with rings between them.
    const along = (t: number) => [0, 19 + 9.5 * t, -7 + 13 * t] as [number, number, number];
    v.line(along(0), along(0.24), 1.1, c("iron.mid"));
    v.line(along(0.26), along(0.6), 1.6, c("brass.worn"));
    v.line(along(0.62), along(1), 2.1, c("boot.leather"));
    v.line(along(0.6), along(0.62), 2.1, c("ore.gold")).line(along(0.96), along(1), 2.5, c("brass.worn")).line(along(1.09), along(1.1), 1.6, c("glass.day"));
    v.line(along(0.24), along(0.26), 1.6, c("ore.gold"));
    return { parts: [v.part("telescope")] };
  },
} satisfies AssetSource;
