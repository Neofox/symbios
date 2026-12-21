// Standing lantern: a footed wooden box glazed on four sides between corner posts, under a
// stepped iron hood with a lifting knob. The glass is the warm flame colour and glows at night.
// Voxel-look study: the lantern (models/lantern.glb; source/INDEX.csv, 8 × 10 × 8 voxels,
// 5 colours). The creature is 33 voxels tall like the study's villager, so the size carries over
// 1:1: 8 × 10 × 8 voxels. The wood and the hood are the study ramp tones nearest the reference
// lantern's frame and roof colours; the glass is the palette's emissive flame (lantern.glow,
// glass.glow). Its light matches the placed torch's range.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.lantern",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 9, 3]);
    v.box(-3, 0, -3, 2, 0, 2, c("study_wood_9")).box(-3, 1, -3, 2, 1, 2, c("study_wood_8"));
    v.box(-3, 2, -3, 2, 6, 2, (_x, y) => c(y >= 5 ? "glass.glow" : "lantern.glow"));
    for (const x of [-3, 2]) for (const z of [-3, 2]) v.box(x, 2, z, x, 6, z, c("study_wood_9"));
    v.box(-4, 7, -4, 3, 7, 3, c("study_stone_3")).box(-3, 8, -3, 2, 8, 2, c("study_stone_3"));
    v.box(-1, 9, -1, 0, 9, 0, c("study_stone_1"));
    return {
      parts: [
        v.part("lantern"),
        { name: "flame", at: [0, 4, 0], hints: { light: { color: "#ffd37c", intensity: 2, distance: 3 } } },
      ],
    };
  },
} satisfies AssetSource;
