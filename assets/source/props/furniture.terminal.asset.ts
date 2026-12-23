// A small old computer on a writing desk, for a creature to sit at: a chunky case that the sun has
// yellowed, a board of keys, a drawer or two, a mug and a notebook. The way to the computer behind it is
// the mind's own affair (ADR 0031); to the world it is a desk.
// Two parts are the renderer's to move (render/desk.ts): the glass of the `screen`, which is dark until
// somebody sits there, and the `stool`, which stands under the desk until then.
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
    // Two legs on the left, drawers on the right, and a board between them at the back.
    for (const z of [-4, 1]) v.box(-7, 0, z, -6, 8, z + 1, c("study_wood_9"));
    v.box(-5, 5, -4, 4, 8, -4, c("study_wood_9"));
    v.box(5, 0, -4, 7, 0, 1, c("study_wood_9")).box(5, 1, -4, 7, 8, 1, c("study_wood_9"));
    for (const y of [1, 5]) v.box(5, y, 2, 7, y + 2, 2, c("study_wood_8")).set(6, y + 1, 3, c("study_wood_10"));
    v.box(-8, 9, -4, 7, 9, 3, c("study_wood_9"));
    v.box(-8, 10, -4, 7, 10, 3, (_x, _y, z) => c(Math.floor((z + 4) / 3) % 2 ? "study_wood_8" : "study_wood_7"));

    // The case stands on a short foot. Its edges are blunt, and the back is narrower, as the tube is.
    v.box(-3, 11, -4, 2, 11, -1, c("study_clay_7"));
    v.box(-6, 12, -2, 5, 20, 0, c("study_clay_6")).box(-5, 21, -2, 4, 21, 0, c("study_clay_6"));
    v.box(-5, 12, -4, 4, 20, -3, c("study_clay_7"));
    for (const y of [14, 16, 18]) v.box(-5, y, -4, -5, y, -3, c("study_clay_9")).box(4, y, -4, 4, y, -3, c("study_clay_9"));
    // A dark frame around the glass, which lies one voxel deep.
    v.box(-5, 14, 0, 4, 20, 0, c("study_clay_9")).box(-4, 15, 0, 3, 19, 0, 0).box(-4, 15, -1, 3, 19, -1, 0);
    v.box(4, 12, 0, 4, 12, 0, c("study_clay_11")).box(-5, 12, 0, -2, 12, 0, c("study_clay_9"));

    // The board of keys: a long one in front, and a few of another colour at the side.
    v.box(-5, 11, 1, 4, 11, 3, (x, _y, z) => c(z === 3 ? (x > -3 && x < 2 ? "study_clay_6" : "study_clay_9") : x === 4 ? "study_clay_11" : (x + z) % 2 ? "study_clay_6" : "study_clay_7"));
    v.box(6, 11, -1, 7, 13, 0, c("study_clay_11"));
    v.box(-8, 11, 0, -7, 11, 3, c("study_clay_11")).box(-8, 11, 1, -7, 11, 1, c("study_clay_6"));

    const screen = new Vol(ctx, [-4, 15, -1], [3, 19, -1]);
    screen.box(-4, 15, -1, 3, 19, -1, c("study_stone_3"));

    const stool = new Vol(ctx, [-4, 0, -3], [3, 5, 2]);
    for (const x of [-4, 2]) for (const z of [-3, 1]) stool.box(x, 0, z, x + 1, 4, z + 1, c("study_wood_9"));
    stool.box(-4, 5, -3, 3, 5, 2, (x) => c(x === -4 || x === 3 ? "study_wood_8" : "study_wood_7"));
    return { parts: [v.part("desk"), screen.part("screen"), stool.part("stool")] };
  },
} satisfies AssetSource;
