// A chair with a cushion and a high back that has a small window in it. One sits facing its front.
// `seat` is where a sitter is drawn, as high as the stool's.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.chair",
  version: 1,
  category: "furniture",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 21, 3]);
    for (const x of [-4, 3]) v.box(x, 0, -4, x, 20, -4, c("beam.mid")).set(x, 21, -4, c("beam.dark"));
    for (const x of [-4, 2]) v.box(x, 0, 2, x + 1, 5, 3, c("beam.mid")).box(x, 0, 2, x + 1, 0, 3, c("hull.dark"));
    v.box(-4, 0, -4, -4, 0, -4, c("hull.dark")).box(3, 0, -4, 3, 0, -4, c("hull.dark"));
    v.box(-3, 2, -4, 2, 2, -4, c("hull.light")).box(-4, 3, -3, -4, 3, 1, c("hull.light")).box(3, 3, -3, 3, 3, 1, c("hull.light"));
    v.box(-4, 6, -4, 3, 7, 3, (_x, y) => c(y === 6 ? "plank.dark" : "plank.mid"));
    v.box(-3, 8, -3, 2, 8, 3, (x, _y, z) => c(x === -3 || x === 2 || z === -3 || z === 3 ? "scarf.rust" : "scarf.sun"));
    v.box(-3, 12, -4, 2, 19, -4, (_x, y) => c(y === 19 || y === 12 ? "plank.dark" : "plank.mid"));
    v.box(-1, 15, -4, 0, 17, -4, 0).box(-2, 16, -4, 1, 16, -4, 0);
    return { parts: [v.part("chair")], attachments: [{ name: "seat", at: [0, 9, 1], yaw: 0 }] };
  },
} satisfies AssetSource;
