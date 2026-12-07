import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "deco.mushroom",
  version: 1,
  category: "flora",
  // Scatter draws deco only up close (scatter.ts), so no baked LODs.
  lods: [],
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build: (ctx) => {
    const c = ctx.c;
    const v = new Vol(ctx, [-2, 0, -2], [1, 4, 1]);
    v.box(0, 0, 0, 0, 1, 0, c("mushroom.stem"));
    v.box(-1, 2, -1, 1, 2, 1, c("mushroom.cap"));
    v.set(0, 3, 0, c("mushroom.cap"));
    v.set(1, 2, -1, c("mushroom.spot"));
    v.set(-2, 0, -2, c("mushroom.stem"));
    v.set(-2, 1, -2, c("mushroom.cap"));
    return { parts: [v.part("mushroom")] };
  },
} satisfies AssetSource;
