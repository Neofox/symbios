// Rope-lashed plank ladder, one block of height. The rails stand against the cell's back (−Z)
// face, on the block the ladder is mounted on, and the rungs sit at the rails' front, standing
// off that face so a paw can close round them. Two rungs per block, so a stacked run keeps one
// rhythm from bottom to top; each rung is lashed to the rails with the rope its recipe uses.
// Voxel-look study: the ladder prototype (source/INDEX.csv, 10 × 10 × 5 voxels at 10 per block,
// 3 colours), one block wide and tall at this pipeline's 8 voxels per block. Rails and rungs are
// the study wood ramp tones nearest the prototype's colours; the lashing is the study tone
// nearest the palette's rope (rope.mid, study_clay_8).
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
    const v = new Vol(ctx, [-4, 0, -4], [3, 7, -2]);
    for (const x of [-4, 2]) v.box(x, 0, -4, x + 1, 7, -2, c("study_wood_7"));
    for (const y of [1, 5]) {
      v.box(-2, y, -3, 1, y, -2, c("study_wood_8"));
      for (const x of [-4, 2]) v.box(x, y, -3, x + 1, y + 1, -2, c("study_clay_8"));
    }
    return { parts: [v.part("ladder")] };
  },
} satisfies AssetSource;
