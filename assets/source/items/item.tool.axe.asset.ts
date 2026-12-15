// Paw-scale axe with a wrapped grip. The handle rises from the bottom-centre pivot.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.tool.axe",
  version: 1,
  category: "item",
  footprint: { width: 1, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -8], [3, 15, 7]);
    v.box(-1, 0, -1, 0, 9, 0, c("hull.light"));
    v.box(-1, 1, -1, 0, 3, 0, c("boot.leather")).box(-1, 9, -1, 0, 9, 0, c("rope.mid"));
    v.box(-1, 10, -3, 0, 13, 3, c("iron.mid"));
    v.box(-1, 9, 2, 0, 13, 4, c("iron.light")).box(-1, 8, 5, 0, 13, 5, c("fieldstone.edge"));
    v.box(-1, 9, 6, 0, 12, 6, c("ruin.light")).set(0, 11, 0, c("brass.worn"));
    return {
      parts: [v.part("axe")],
      attachments: [{ name: "grip", at: [0, 2, 0], yaw: 0 }],
    };
  },
} satisfies AssetSource;
