// A bell in a small frame with its own roof, and a cord to pull.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.bell",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 27, 3]);
    for (const x of [-7, 5]) v.box(x, 0, -1, x + 1, 22, 0, c("beam.mid")).box(x, 0, -4, x + 1, 1, 3, c("beam.dark")).box(x, 2, -3, x + 1, 3, -2, c("beam.dark")).box(x, 2, 1, x + 1, 3, 2, c("beam.dark"));
    v.box(-5, 3, -1, 4, 4, 0, c("beam.dark")).box(-7, 20, -1, 6, 21, 0, c("beam.mid"));
    v.box(-5, 18, -1, -5, 19, 0, c("beam.dark")).box(4, 18, -1, 4, 19, 0, c("beam.dark"));
    // The roof, in two steps.
    v.box(-8, 23, -4, 7, 23, 3, c("roof.dark")).box(-8, 24, -3, 7, 24, 2, c("roof.mid")).box(-8, 25, -2, 7, 25, 1, c("roof.light")).box(-7, 26, -1, 6, 26, 0, c("roof.ridge"));
    const bell = new Vol(ctx, [-4, -14, -4], [3, 0, 3]);
    const round = [1.2, 1.2, 1.6, 2.3, 2.9, 2.9, 3.1, 3.1, 3.6];
    bell.cyl(0, 0, (y) => round[-1 - y]!, -9, -1, (_x, y) => c(y === -9 ? "ore.gold" : y === -8 ? "brass.worn" : y === -4 || y === -1 ? "hive.dark" : "brass.worn"));
    bell.box(-1, 0, -1, 0, 0, 0, c("iron.mid")).cyl(0, 0, 2.3, -9, -9, 0).box(-1, -11, -1, 0, -9, 0, c("iron.mid"));
    bell.box(0, -14, 0, 0, -12, 0, c("rope.mid"));
    return { parts: [v.part("frame"), bell.part("bell", { at: [0, 20, 0] })] };
  },
} satisfies AssetSource;
