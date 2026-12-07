import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "deco.shell",
  version: 1,
  category: "prop",
  // Scatter draws deco only up close (scatter.ts), so no baked LODs.
  lods: [],
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build: (ctx) => {
    const v = new Vol(ctx, [-2, 0, -2], [1, 1, 1]);
    v.box(-1, 0, -1, 1, 0, 0, ctx.c("trim.cream"));
    v.set(0, 1, -1, ctx.c("cheek.blush"));
    v.set(-1, 0, 0, ctx.c("cheek.blush"));
    v.set(1, 0, -1, ctx.c("cloth.cream"));
    return { parts: [v.part("shell")] };
  },
} satisfies AssetSource;
