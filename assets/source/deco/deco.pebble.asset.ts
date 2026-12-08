import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "deco.pebble",
  version: 1,
  category: "prop",
  // Scatter draws deco only up close (scatter.ts), so no baked LODs.
  lods: [],
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build: (ctx) => {
    const v = new Vol(ctx, [-2, 0, -2], [1, 1, 1]);
    v.box(-2, 0, -1, -1, 0, 0, ctx.c("stone.light"));
    v.set(-2, 1, -1, ctx.c("stone.light"));
    v.box(0, 0, 0, 1, 0, 1, ctx.c("stone.mid"));
    v.set(1, 0, -2, ctx.c("stone.dark"));
    return { parts: [v.part("pebble")] };
  },
} satisfies AssetSource;
