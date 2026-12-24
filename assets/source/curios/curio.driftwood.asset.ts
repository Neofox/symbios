// A branch that the sea has bleached and bent, with two arms in the air.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.driftwood",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 6, 3]);
    v.box(-4, 0, 0, 0, 1, 1, c("driftwood.mid")).box(-1, 1, -1, 3, 2, 0, c("driftwood.mid")).box(0, 0, -1, 2, 0, 0, c("driftwood.dark"));
    // Bleached where the sun reaches it.
    v.box(-4, 1, 0, -2, 1, 1, c("driftwood.light")).box(-1, 2, -1, 3, 2, 0, c("driftwood.light")).box(-4, 0, 0, -4, 1, 1, c("driftwood.dark"));
    v.box(-2, 2, 1, -2, 3, 1, c("driftwood.light")).box(-3, 4, 1, -3, 5, 1, c("driftwood.light")).set(-3, 3, 1, c("driftwood.mid"));
    v.box(2, 3, -1, 2, 3, -1, c("driftwood.mid")).box(3, 4, -2, 3, 4, -2, c("driftwood.light")).set(3, 3, -1, c("driftwood.mid"));
    return { parts: [v.part("driftwood")] };
  },
} satisfies AssetSource;
