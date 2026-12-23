// A small fresh fish (heldItem "food.fish"), its head toward +X: it lies across the paws at the mouth.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.fish",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-6, -2, -1], [4, 2, 1]);
    v.box(-3, -1, -1, 2, 0, 1, c("glass.day")).box(-2, -2, 0, 1, -2, 0, c("cloth.cream"));
    v.box(-3, 1, 0, 2, 1, 0, c("ore.verdigris")).box(-1, 2, 0, 0, 2, 0, c("scarf.sun"));
    v.box(-2, 0, -1, 1, 0, 1, c("ore.verdigris"));
    // The head, with an eye on each side.
    v.box(3, -1, 0, 4, 0, 0, c("glass.day")).box(3, -1, -1, 3, 0, 1, c("glass.day"));
    for (const z of [-1, 1]) v.set(3, 0, z, c("eye.dark"));
    // The tail.
    v.box(-4, -1, 0, -4, 0, 0, c("ore.verdigris"));
    for (const [y0, y1] of [[1, 2], [-2, -1]] as const) v.box(-6, y0, 0, -5, y1, 0, c("scarf.sun"));
    v.set(-5, 0, 0, c("scarf.sun"));
    return { parts: [v.part("fish")] };
  },
} satisfies AssetSource;
