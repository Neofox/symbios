// A rocking horse for somebody small: grey spots, a mane of red wool and a saddle with a golden edge. It looks
// to +X.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.rocking_horse",
  version: 1,
  category: "prop",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 18, 3]);
    const coat = pick(ctx, [["cloth.cream", 5], ["birch.bark", 3], ["ruin.light", 1]], 81, 2), wool = c("scarf.rust"), wood = c("roof.light");
    // Two runners, bent up at both ends, with two bars between them.
    for (const z of [-4, 3]) {
      v.box(-4, 0, z, 3, 0, z, wood).box(-6, 1, z, -4, 1, z, wood).box(3, 1, z, 5, 1, z, wood).box(-8, 2, z, -6, 2, z, wood).box(5, 2, z, 7, 2, z, wood).set(-8, 3, z, wood).set(7, 3, z, wood);
    }
    for (const x of [-5, 4]) v.box(x, 2, -4, x, 2, 3, c("beam.mid"));
    // Legs that stand apart, the body, and the neck forward and up.
    for (const z of [-3, 2]) v.box(-5, 3, z, -4, 6, z, coat).box(3, 3, z, 4, 6, z, coat).box(-5, 3, z, -4, 3, z, c("iron.mid")).box(3, 3, z, 4, 3, z, c("iron.mid"));
    v.box(-5, 7, -3, 4, 11, 2, coat).box(-4, 6, -2, 3, 6, 1, coat);
    v.box(2, 12, -2, 5, 13, 1, coat).box(3, 14, -2, 7, 17, 1, coat).box(7, 14, -2, 7, 15, 1, c("cheek.blush")).set(7, 14, -2, c("nose.mid")).set(7, 14, 1, c("nose.mid"));
    for (const z of [-2, 1]) v.set(5, 16, z, c("eye.dark")).box(3, 18, z, 3, 18, z, coat);
    // The mane, the tail and the bar to hold on to.
    v.box(1, 12, -1, 1, 15, 0, wool).box(2, 14, -1, 2, 18, 0, wool).box(3, 18, -1, 4, 18, 0, wool).box(5, 17, -1, 5, 18, 0, wool);
    v.box(-6, 9, -1, -6, 11, 0, wool).box(-7, 6, -1, -7, 10, 0, wool).box(-8, 5, -1, -8, 7, 0, wool);
    v.box(4, 13, -4, 4, 13, 3, c("beam.dark"));
    v.box(-3, 12, -3, 0, 12, 2, c("giant.cap")).box(-3, 13, -2, -3, 13, 1, c("giant.cap"));
    for (const z of [-4, 3]) v.box(-2, 9, z, -1, 12, z, c("giant.cap")).box(-3, 12, z, 0, 12, z, c("gold.light")).box(-2, 8, z, -1, 8, z, c("brass.worn"));
    return { parts: [v.part("horse")] };
  },
} satisfies AssetSource;
