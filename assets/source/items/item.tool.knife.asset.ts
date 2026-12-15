// Paw-scale knife with a wrapped grip. The handle rises from the bottom-centre pivot.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.tool.knife",
  version: 1,
  category: "item",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 15, 3]);
    v.box(-1, 0, -1, 0, 4, 0, c("hull.light"));
    v.box(-1, 1, -1, 0, 3, 0, c("boot.leather")).box(-1, 4, -1, 0, 4, 0, c("rope.mid"));
    v.box(-1, 5, -1, 0, 7, 2, c("rock.dark")).box(-1, 8, -1, 0, 9, 1, c("rock.mid"));
    v.box(-1, 10, 0, 0, 10, 0, c("rock.light")).box(-1, 5, 2, 0, 7, 2, c("ruin.light"));
    return {
      parts: [v.part("knife")],
      attachments: [{ name: "grip", at: [0, 2, 0], yaw: 0 }],
    };
  },
} satisfies AssetSource;
