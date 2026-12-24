// A ship's compass in a brass case, its lid open. The red end of the needle points north.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.compass",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 7, 3]);
    const brass = c("brass.worn"), bright = c("gold.light");
    v.cyl(0, 0, 4.2, 0, 1, brass).cyl(0, 0, 4.2, 2, 2, bright).cyl(0, 0, 3.2, 2, 2, 0).cyl(0, 0, 3.2, 1, 1, c("cloth.cream"));
    // Marks for the four winds, and the needle between them.
    for (const [x, z] of [[-3, -1], [2, 0], [0, 2]] as const) v.set(x, 1, z, c("iron.mid"));
    v.set(-1, 2, -1, bright).set(0, 2, 0, bright);
    v.box(0, 2, -2, 0, 2, -1, c("giant.cap")).set(1, 2, -3, c("giant.cap")).set(-1, 2, 0, c("iron.mid")).set(-1, 2, 1, c("iron.mid")).set(-2, 2, 2, c("iron.mid"));
    // The lid stands up behind it, with a ring on top.
    v.box(-3, 3, -4, 2, 6, -4, brass).box(-2, 2, -4, 1, 7, -4, brass).box(-2, 3, -4, 1, 6, -4, bright).box(-1, 4, -4, 0, 5, -4, brass);
    return { parts: [v.part("compass")] };
  },
} satisfies AssetSource;
