// Pegged square seat with a woven rush cushion and a low foot rail.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.stool",
  version: 1,
  category: "furniture",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 8, 3]);
    for (const x of [-3, 1]) for (const z of [-3, 1]) {
      v.box(x, 0, z, x + 1, 5, z + 1, c("beam.mid"));
      v.box(x, 0, z, x + 1, 0, z + 1, c("hull.dark"));
    }
    v.box(-2, 2, 2, 1, 2, 2, c("hull.light"));
    v.box(-4, 6, -4, 3, 6, 3, c("plank.dark")).box(-4, 7, -4, 3, 7, 3, c("plank.mid"));
    v.box(-3, 8, -3, 2, 8, 2, (x, _y, z) => c((x + z) % 2 ? "straw.dark" : "straw.mid"));
    return { parts: [v.part("stool")] };
  },
} satisfies AssetSource;
