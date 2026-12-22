// Standing casement. The exterior sill and copper drip edge face +Z. The panes are a part of their own,
// `glass`: the viewer draws it see-through, and light passes it.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.window",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 23, 3]);
    v.box(-8, 0, -4, 7, 1, 3, c("hull.dark"));
    v.box(-7, 2, -2, 6, 21, 1, c("hull.mid")).box(-5, 4, -2, 4, 19, 1, 0);
    const panes = new Vol(ctx, [-5, 4, 0], [4, 19, 0]);
    panes.box(-5, 4, 0, 4, 19, 0, c("glass.day"));
    for (const x of [-5, 1]) for (const y of [5, 14]) {
      panes.box(x + 1, y + 2, 0, x + 1, y + 4, 0, c("glowcap.stem"));
      panes.set(x + 2, y + 4, 0, c("cloth.cream"));
    }
    v.box(-1, 4, -1, 0, 19, 1, c("plank.light")).box(-5, 11, -1, 4, 12, 1, c("plank.mid"));
    v.box(-8, 22, -2, 7, 22, 2, c("plank.dark")).box(-8, 23, -3, 7, 23, 3, c("ore.verdigris"));
    v.box(-8, 3, -2, 7, 4, 3, c("plank.light"));
    for (const x of [-7, 5]) v.box(x, 9, 2, x + 1, 12, 2, c("brass.worn"));
    return { parts: [v.part("casement"), panes.part("glass")] };
  },
} satisfies AssetSource;
