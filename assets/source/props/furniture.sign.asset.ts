// A board on two posts, to write on. The viewer writes the words on the face.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.sign",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 19, 3]);
    for (const x of [-6, 4]) v.box(x, 0, -2, x + 1, 17, -1, c("beam.dark"));
    v.box(-8, 8, 0, 7, 18, 0, (_x, y) => c(y % 4 === 1 ? "plank.mid" : "plank.light"));
    v.box(-8, 19, -2, 7, 19, 0, c("beam.mid"));
    return { parts: [v.part("sign")], attachments: [{ name: "face", at: [0, 13.5, 1], yaw: 0 }] };
  },
} satisfies AssetSource;
