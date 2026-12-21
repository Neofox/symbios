// Board door in a timber frame, standing in a 2-block doorway. Walk-through: the creature passes
// the gap it stands in. A pale frame with a capped lintel contrasts with the dark boarded leaf,
// which hangs on two iron straps from its left edge and has a ring pull on the right.
// Voxel-look study: the wooden door (models/door.glb, 30 × 45 × 18 voxels; analysis/proportions.csv
// "door", 1.36 × the villager). The creature is 33 voxels tall like the study's villager, so the
// height carries over 1:1: 45 voxels, 5.6 blocks, 1.36 creature heights. The width is cut to the
// doorway (16, not 30) and the depth to the wall (8, not 18). Colours are the study ramp tones
// nearest the reference door's frame, board and iron colours.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

const HEIGHT = 45;
const LEAF_TOP = 37;

export default {
  assetId: "furniture.door",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const frame = new Vol(ctx, [-8, 0, -4], [7, HEIGHT - 1, 3]);
    for (const x of [-8, 5]) {
      frame.box(x, 0, -4, x + 2, LEAF_TOP, 3, c("study_wood_8"));
      frame.box(x, 0, -4, x + 2, 2, 3, c("study_wood_7"));
    }
    frame.box(-8, LEAF_TOP + 1, -4, 7, HEIGHT - 2, 3, c("study_wood_7"));
    frame.box(-8, HEIGHT - 1, -4, 7, HEIGHT - 1, 3, c("study_wood_3"));

    // The leaf, modelled about its hinge line at the frame's left jamb.
    const leaf = new Vol(ctx, [0, 0, -3], [9, LEAF_TOP, 2]);
    leaf.box(0, 0, -2, 9, LEAF_TOP, 1, (x) => c(x >= 3 && x <= 6 ? "study_wood_16" : "study_wood_9"));
    for (const y of [6, 30]) for (const z of [-3, 2]) leaf.box(0, y, z, 7, y + 1, z, c("study_stone_3"));
    leaf.box(8, 17, 2, 8, 19, 2, c("study_stone_1"));
    return { parts: [frame.part("frame"), leaf.part("leaf", { at: [-5, 0, 0] })] };
  },
} satisfies AssetSource;
