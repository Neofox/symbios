// Stand-in, until it is modelled.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.crate",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 7, 3]);
    v.box(-4, 0, -4, 3, 7, 3, c("driftwood.mid"));
    return { parts: [v.part("body")] };
  },
} satisfies AssetSource;
