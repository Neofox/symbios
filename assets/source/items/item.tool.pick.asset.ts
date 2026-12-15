// Paw-scale pick with a wrapped grip. The handle rises from the bottom-centre pivot.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.tool.pick",
  version: 1,
  category: "item",
  footprint: { width: 1, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -8], [3, 15, 7]);
    v.box(-1, 0, -1, 0, 11, 0, c("hull.light"));
    v.box(-1, 1, -1, 0, 3, 0, c("boot.leather")).box(-1, 11, -1, 0, 11, 0, c("rope.mid"));
    v.box(-1, 12, -4, 0, 14, 3, c("iron.mid")).box(-1, 14, -3, 0, 14, 2, c("iron.light"));
    for (const z of [-6, 4]) v.box(-1, 11, z, 0, 13, z + 1, c("iron.light"));
    for (const z of [-7, 6]) v.box(-1, 10, z, 0, 11, z, c("fieldstone.edge"));
    v.box(-1, 11, -1, 0, 14, 0, c("brass.worn"));
    return {
      parts: [v.part("pick")],
      attachments: [{ name: "grip", at: [0, 2, 0], yaw: 0 }],
    };
  },
} satisfies AssetSource;
