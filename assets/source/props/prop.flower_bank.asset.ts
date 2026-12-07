// Low turf shelves and two broad-headed wildflowers beside the cottage path.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "prop.flower_bank",
  version: 1,
  category: "prop",
  footprint: { width: 3, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const v = new Vol(ctx, [-24, 0, -16], [23, 12, 15]);
    const tiles = [
      [-3, -1, 2, "grass.dark"], [-2, -1, 3, "grass.warm"], [-1, -1, 3, "grass.mid"],
      [-2, 0, 3, "grass.mid"], [-1, 0, 5, "grass.light"], [0, 0, 4, "grass.warm"],
      [1, 0, 2, "grass.mid"], [0, 1, 2, "grass.dark"], [2, 0, 2, "grass.light"],
    ] as const;
    for (const [col, row, height, tone] of tiles) {
      const x = col * 8, z = row * 8;
      v.box(x, 0, z, x + 7, height - 2, z + 7, ctx.c("dirt.mid"));
      v.box(x, height - 1, z, x + 7, height, z + 7, ctx.c(tone));
    }
    for (const [x, y, z, bloom] of [[-13, 4, -5, "scarf.rust"], [3, 5, 4, "flower.yellow"]] as const) {
      v.box(x, y, z, x + 1, y + 4, z + 1, ctx.c("tuft.dark"));
      v.box(x - 2, y + 1, z, x, y + 2, z + 1, ctx.c("tuft.mid"));
      v.box(x - 2, y + 4, z - 1, x + 3, y + 5, z + 2, ctx.c(bloom));
    }
    return { parts: [v.part("bank")] };
  },
} satisfies AssetSource;
