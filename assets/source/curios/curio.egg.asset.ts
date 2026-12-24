// A hen's egg in a bit of straw, still warm.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { egg } from "../lib/food.ts";
import { pick, Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.egg",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 5, 3]);
    const straw = pick(ctx, [["straw.mid", 5], ["straw.dark", 3], ["hive.dark", 1]], 73);
    // The nest is a ring with a bottom, and some stalks stick out of it.
    v.cyl(0, 0, 4.2, 0, 0, straw).cyl(0, 0, 3.8, 1, 1, straw).cyl(0, 0, 2.6, 1, 1, 0);
    for (const [x, y, z] of [[-4, 1, 0], [3, 1, -2], [-3, 2, -2], [2, 2, 2], [-1, 2, 3], [0, 2, -4]] as const) v.set(x, y, z, straw);
    v.box(-4, 0, 3, -3, 0, 3, c("straw.mid"));
    egg(v, c, 1);
    return { parts: [v.part("nest")] };
  },
} satisfies AssetSource;
