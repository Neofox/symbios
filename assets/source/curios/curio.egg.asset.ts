// Stand-in, until it is modelled.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.egg",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-2, 0, -2], [1, 3, 1]);
    v.box(-2, 0, -2, 1, 3, 1, c("cloth.cream"));
    return { parts: [v.part("body")] };
  },
} satisfies AssetSource;
