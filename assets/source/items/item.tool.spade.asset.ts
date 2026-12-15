// Paw-scale spade with a wrapped grip. The handle rises from the bottom-centre pivot.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.tool.spade",
  version: 1,
  category: "item",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 15, 3]);
    v.box(-1, 0, -1, 0, 9, 0, c("hull.light"));
    v.box(-1, 1, -1, 0, 3, 0, c("boot.leather")).box(-1, 9, -1, 0, 9, 0, c("rope.mid"));
    v.box(-3, 10, -1, 2, 13, 0, c("rock.mid")).box(-2, 14, -1, 1, 14, 0, c("rock.light"));
    v.box(-1, 15, -1, 0, 15, 0, c("quarry.cut")).box(-1, 10, 1, 0, 12, 1, c("rock.dark"));
    v.box(-3, 10, -1, 2, 10, 0, c("iron.mid"));
    return {
      parts: [v.part("spade")],
      attachments: [{ name: "grip", at: [0, 2, 0], yaw: 0 }],
    };
  },
} satisfies AssetSource;
