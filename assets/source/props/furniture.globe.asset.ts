// A globe on a turned foot, in a ring of brass. Whoever drew the coasts had been to most of
// them.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.globe",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 18, 3]);
    const wood = c("hull.mid"), brass = c("brass.worn");
    // A turned foot.
    v.cyl(0, 0, 4.2, 0, 0, c("hull.dark")).cyl(0, 0, 3.2, 1, 1, wood).box(-1, 2, -1, 0, 7, 0, wood).box(-2, 4, -2, 1, 5, 1, c("hull.light")).box(-2, 7, -1, 1, 7, 0, wood);
    // Sea and land. The land lies in lumps of two voxels, so that it reads as coasts.
    const LAND = ["##..#...", "###.##..", ".#...##.", "##....#."];
    v.ell(0, 13, 0, 3.5, 4.2, 3.5, (x, y, z) => {
      if (y >= 16 || y < 9) return c("cloth.cream");
      const turn = Math.floor(((Math.atan2(x + 0.5, z + 0.5) / (2 * Math.PI) + 1) % 1) * 16);
      const row = LAND[Math.min(3, (15 - y) >> 1)]!;
      return c(row[Math.floor(turn / 2)] === "#" ? (y > 12 ? "lily.pad" : "hive.mid") : "cloth.blue");
    });
    // The ring goes over it from pole to pole, and one can turn it by the knobs.
    for (const x of [-4, 3]) v.box(x, 10, -1, x, 15, 0, brass);
    v.box(-3, 16, -1, -3, 16, 0, brass).box(2, 16, -1, 2, 16, 0, brass).box(-2, 17, -1, 1, 17, 0, brass).box(-1, 18, -1, 0, 18, 0, c("gold.light"));
    v.box(-3, 8, -1, -3, 9, 0, brass).box(2, 8, -1, 2, 9, 0, brass).box(-1, 8, -1, 0, 8, 0, brass);
    return { parts: [v.part("globe")] };
  },
} satisfies AssetSource;
