// A small bundle of twigs (heldItem "material.twig").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.material.twig",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build: (ctx) => {
    const c = ctx.c;
    const v = new Vol(ctx, [-1, -1, -4], [1, 1, 4]);
    v.box(0, 0, -4, 0, 0, 4, c("bark.light"));
    v.box(-1, -1, -3, -1, -1, 3, c("bark.mid"));
    v.box(1, -1, -2, 1, -1, 4, c("bark.light"));
    v.box(-1, 0, 0, 1, 0, 0, c("cloth.cream"));
    return { parts: [v.part("twigs")] };
  },
} satisfies AssetSource;
