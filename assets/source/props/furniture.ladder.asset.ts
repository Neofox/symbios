// Pegged plank ladder, one block of height. The rails stand against the cell's back (−Z) face,
// on the block the ladder is mounted on, and the rungs stand off that face so a paw can close
// round them. Two rungs per block, so a stacked run keeps one rhythm from bottom to top.
// Voxel-look study: the ladder prototype (source/INDEX.csv, 10 × 10 × 5 voxels at 10 per block,
// 3 colours) scaled to this pipeline's 8 voxels per block, 8 × 8 × 4. Colours are the study wood
// ramp tones nearest the prototype's rail, rung and peg colours.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.ladder",
  version: 1,
  category: "furniture",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 7, -1]);
    for (const x of [-4, 2]) v.box(x, 0, -4, x + 1, 7, -1, c("study_wood_7"));
    for (const y of [1, 5]) {
      v.box(-2, y, -3, 1, y + 1, -2, c("study_wood_8"));
      // Peg heads where each rung is wedged through the rails.
      for (const x of [-3, 2]) v.box(x, y, -1, x, y + 1, -1, c("study_wood_16"));
    }
    return { parts: [v.part("ladder")] };
  },
} satisfies AssetSource;
