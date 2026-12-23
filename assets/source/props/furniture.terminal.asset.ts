// A small old computer on a writing desk, for a creature to sit at: a chunky case with a lit
// screen, and a board of keys before it. The way to the computer behind it is the mind's own
// affair (ADR 0031); to the world it is a desk.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.terminal",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 21, 3]);
    for (const x of [-7, 5]) for (const z of [-4, 1]) v.box(x, 0, z, x + 1, 8, z + 1, c("study_wood_9"));
    v.box(-7, 7, -4, 6, 8, -3, c("study_wood_9"));
    v.box(-8, 9, -4, 7, 10, 3, (x) => c(Math.floor((x + 8) / 4) % 2 ? "study_wood_8" : "study_wood_7"));
    v.box(-5, 11, -4, 4, 20, 0, c("study_stone_3")).box(-4, 21, -4, 3, 21, -1, c("study_stone_3"));
    v.box(-4, 13, 0, 3, 19, 0, c("study_stone_1"));
    v.box(-4, 11, 1, 3, 11, 3, c("study_stone_3")).box(-3, 11, 2, 2, 11, 2, c("study_stone_1"));
    const screen = new Vol(ctx, [-3, 14, 1], [2, 18, 1]);
    screen.box(-3, 14, 1, 2, 18, 1, c("glass.glow"));
    return { parts: [v.part("desk"), screen.part("screen")] };
  },
} satisfies AssetSource;
