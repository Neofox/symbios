// Stand-in, until it is modelled.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.compass",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-3, 0, -3], [2, 1, 2]);
    v.box(-3, 0, -3, 2, 1, 2, c("brass.worn"));
    return { parts: [v.part("body")] };
  },
} satisfies AssetSource;
