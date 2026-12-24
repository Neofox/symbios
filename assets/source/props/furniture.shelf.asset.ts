// Two shelves and a top to put things on, with its back to a wall: jars, books that lean on each other,
// a shell and a plant that hangs down.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.shelf",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 23, 2]);
    v.box(-7, 1, -4, 6, 18, -4, (x) => c(Math.floor((x + 8) / 3) % 2 ? "plank.dark" : "beam.mid"));
    for (const x of [-8, 7]) v.box(x, 0, -4, x, 18, 1, c("beam.dark"));
    for (const y of [1, 9, 18]) v.box(-8, y, -4, 7, y, 1, c("plank.mid")).box(-8, y, 1, 7, y, 1, c("plank.light"));
    // Below: a crock with a lid, and a basket.
    v.cyl(-4, -1, 2.3, 2, 5, c("clay.mid")).cyl(-4, -1, 1.6, 6, 6, c("clay.light")).set(-4, 7, -1, c("clay.dark"));
    v.box(1, 2, -3, 5, 4, 0, (x, y) => c((x + y) % 2 ? "straw.dark" : "straw.mid")).box(2, 5, -2, 4, 5, -1, c("apple.fruit"));
    // In the middle: books, one of them leaning, and a small bottle.
    for (const [x, high, name] of [[-7, 5, "scarf.rust"], [-6, 6, "cloth.blue"], [-5, 5, "mantle.mid"], [-4, 6, "trim.cream"], [-3, 4, "hull.light"]] as const) v.box(x, 10, -3, x, 9 + high, 0, c(name)).set(x, 10 + (high >> 1), 0, c("brass.worn"));
    v.box(-2, 10, -3, -2, 12, 0, c("rune.dim")).box(-1, 12, -3, -1, 13, 0, c("rune.dim"));
    v.box(3, 10, -2, 5, 12, 0, c("glass.day")).box(4, 13, -1, 4, 14, -1, c("glass.day")).set(4, 15, -1, c("bark.light"));
    // On top: a shell and a potted plant.
    v.box(-6, 19, -2, -3, 19, 0, c("cloth.cream")).box(-5, 20, -2, -4, 20, -1, c("cheek.blush"));
    v.box(2, 19, -3, 5, 21, 0, c("clay.brick"));
    v.box(1, 22, -3, 6, 22, 1, c("fern.mid")).box(2, 23, -2, 5, 23, 0, c("fern.light"));
    v.box(1, 20, 1, 1, 21, 1, c("fern.mid")).box(6, 17, 2, 6, 21, 2, c("fern.mid")).box(6, 22, 1, 6, 22, 2, c("fern.light")).box(4, 20, 1, 4, 21, 1, c("fern.light"));
    return { parts: [v.part("shelf")] };
  },
} satisfies AssetSource;
