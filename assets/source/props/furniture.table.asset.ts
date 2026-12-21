// Square plank table: a thick top of five boards on an inset apron, four chunky legs and a low
// H stretcher.
// Voxel-look study: the dining table (models/table.glb; analysis/proportions.csv "table",
// 20 × 12 × 20 voxels, "low, chunky silhouette"). The creature is 33 voxels tall like the study's
// villager, so the size carries over 1:1: 20 × 12 × 20 voxels. Colours are the study wood ramp
// tones nearest the reference table's top, base and shadow colours.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.table",
  version: 1,
  category: "furniture",
  footprint: { width: 3, depth: 3 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-10, 0, -10], [9, 11, 9]);
    for (const x of [-8, 5]) {
      for (const z of [-8, 5]) v.box(x, 0, z, x + 2, 8, z + 2, c("study_wood_9"));
      v.box(x + 1, 2, -5, x + 1, 2, 4, c("study_wood_16"));
    }
    v.box(-6, 2, -1, 5, 2, 0, c("study_wood_16"));
    v.box(-8, 8, -8, 7, 8, 7, c("study_wood_9"));
    v.box(-10, 9, -10, 9, 10, 9, c("study_wood_8"));
    v.box(-10, 11, -10, 9, 11, 9, (x) => c(Math.floor((x + 10) / 4) % 2 ? "study_wood_8" : "study_wood_7"));
    return { parts: [v.part("table")] };
  },
} satisfies AssetSource;
