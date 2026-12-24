// Stand-in, until it is modelled.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "landmark.lighthouse_tower",
  version: 1,
  category: "structure",
  footprint: { width: 6, depth: 6 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-24, 0, -24], [23, 119, 23]);
    v.box(-22, 0, -22, 21, 119, 21, c("ruin.light"));
    return { parts: [v.part("body")] };
  },
} satisfies AssetSource;
