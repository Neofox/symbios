// A bare board on an easel, to paint on. The viewer paints the picture on the face.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.easel",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 21, 3]);
    for (const x of [-6, 4]) v.box(x, 0, -1, x + 1, 20, -1, c("plank.dark"));
    v.box(-1, 0, -4, 0, 0, -3, c("plank.dark")).box(-1, 1, -3, 0, 12, -2, c("plank.dark"));
    v.box(-8, 4, 0, 7, 4, 2, c("beam.mid"));
    v.box(-8, 5, 0, 7, 20, 0, c("hull.dark")).box(-7, 6, 1, 6, 19, 1, c("cloth.cream"));
    return { parts: [v.part("easel")], attachments: [{ name: "face", at: [0, 13, 2], yaw: 0 }] };
  },
} satisfies AssetSource;
