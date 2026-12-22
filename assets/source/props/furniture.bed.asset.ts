// Box bed on short legs. The tall headboard is at the back (−Z), so the bed stands with its head
// to a wall and faces the room; a blue blanket drapes over both side rails and is turned down
// below a pale pillow.
// Voxel-look study: the bed (models/bed.glb; source/INDEX.csv, 14 × 10 × 20 voxels, 7 colours).
// The creature is 33 voxels tall like the study's villager, so the size carries over 1:1:
// 14 × 10 × 20 voxels. Colours are the study ramp tones nearest the reference bed's frame,
// blanket and pillow colours; the blanket blue is the stone ramp's saturated accent.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.bed",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 3 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-7, 0, -10], [6, 9, 9]);
    for (const x of [-7, 5]) for (const z of [-10, 8]) v.box(x, 0, z, x + 1, 1, z + 1, c("study_wood_9"));
    // Frame: the box with a shaded lower band, the headboard and the lower footboard.
    v.box(-7, 2, -10, 6, 2, 9, c("study_wood_9")).box(-7, 3, -10, 6, 3, 9, c("study_wood_8"));
    v.box(-7, 4, -10, 6, 7, -9, c("study_wood_8"));
    for (const x of [-7, 5]) v.box(x, 4, -10, x + 1, 8, -9, c("study_wood_8")).box(x, 9, -10, x + 1, 9, -9, c("study_wood_7"));
    v.box(-7, 4, 8, 6, 4, 9, c("study_wood_8"));
    for (const x of [-7, 5]) v.box(x, 5, 8, x + 1, 5, 9, c("study_wood_7"));
    // Bedding: the sheeted mattress, the pillow, the blanket draped over the rails and turned down.
    v.box(-6, 4, -8, 5, 5, 7, c("study_rock_5"));
    v.box(-5, 6, -8, 4, 7, -6, c("study_rock_6"));
    v.box(-7, 3, -3, 6, 5, 7, c("study_stone_8")).box(-7, 6, -3, 6, 6, 7, c("study_stone_7"));
    v.box(-6, 6, -4, 5, 6, -4, c("study_rock_6"));
    return { parts: [v.part("bed")] };
  },
} satisfies AssetSource;
