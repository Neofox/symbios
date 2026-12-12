// Root, leaves, seed umbels and litter share one mound.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  // Soil mound shared by every stage.
  const mound = new Vol(ctx, [-4, 0, -4], [3, 1, 3]);
  mound.box(-4, 0, -3, 3, 0, 3, c("soil.tilled_dark"));
  mound.box(-3, 1, -3, 2, 1, 2, c("soil.tilled"));

  const stage = (fill: (v: Vol) => void) => {
    const v = new Vol(ctx, [-8, 0, -8], [8, 20, 8]);
    fill(v);
    return v;
  };
  // Stepped flat blades with an exposed stem between the crown and leaf tips.
  const leaves = (v: Vol, y: number, reach: number) => {
    v.box(-1, y, -1, 1, y + 3, 1, c("carrot.leaf"));
    v.box(1, y + 2, -1, reach, y + 3, 1, c("carrot.leaf"));
    v.box(reach - 1, y + 4, -1, reach + 1, y + 5, 1, c("carrot.leaf_light"));
    v.box(-reach, y + 3, 0, -1, y + 4, 2, c("carrot.leaf"));
    v.box(-reach - 1, y + 5, 0, -reach + 1, y + 6, 1, c("carrot.leaf_light"));
    v.box(0, y + 2, -reach, 1, y + 5, -1, c("carrot.leaf"));
  };
  const seed = stage((v) => {
    v.set(0, 2, 0, c("straw.dark"));
    v.set(-1, 1, 1, c("soil.tilled"));
  });
  const sprout = stage((v) => {
    v.box(0, 2, 0, 0, 3, 0, c("carrot.leaf"));
    v.set(1, 4, 0, c("carrot.leaf_light"));
    v.set(-1, 4, 0, c("carrot.leaf_light"));
    v.set(0, 4, 1, c("carrot.leaf"));
  });
  const young = stage((v) => {
    v.box(-1, 1, -1, 0, 2, 0, c("carrot.orange"));
    leaves(v, 3, 2);
  });
  const mature = (v: Vol) => {
    v.box(-3, 1, -3, 3, 3, 3, c("carrot.dark"));
    v.box(-4, 3, -3, 3, 5, 3, c("carrot.orange"));
    v.box(-3, 3, -4, 2, 5, 4, c("carrot.orange"));
    v.box(-3, 6, -2, 2, 6, 2, c("carrot.dark"));
    leaves(v, 7, 4);
  };
  const fruiting = stage(v => {
    mature(v);
    v.box(0, 9, 0, 0, 13, 0, c("carrot.leaf_light"));
    for (const [x, z] of [[0, 0], [-2, 1], [2, 1], [0, -2]] as const) {
      v.box(x, 12, z, 0, 12, 0, c("carrot.leaf_light"));
      v.box(x - 1, 13, z - 1, x + 1, 13, z + 1, c("flower.white"));
      v.set(x, 13, z, c("flower.center"));
    }
  });
  const withered = stage((v) => {
    v.box(-1, 1, -1, 0, 2, 0, c("carrot.dark"));
    for (let i = 0; i < 4; i++) {
      const a = (i / 4) * Math.PI * 2;
      for (let s = 0; s < 6; s++) v.set(Math.round(Math.cos(a) * s * 0.9), 3 - Math.floor(s / 3), Math.round(Math.sin(a) * s * 0.9), c(s % 2 ? "straw.dark" : "bark.light"));
    }
  });
  const sway = { fromY: 2, ramp: 10 };
  return {
    parts: [
      mound.part("mound"),
      seed.part("stage_seed", { hints: { variant: { growthStage: "seed" } } }),
      sprout.part("stage_sprout", { sway, hints: { variant: { growthStage: "sprout" } } }),
      young.part("stage_young", { sway, hints: { variant: { growthStage: "young" } } }),
      fruiting.part("stage_fruiting", { sway, hints: { variant: { growthStage: "fruiting" } } }),
      stage(mature).part("stage_mature", { sway, hints: { variant: { growthStage: "mature" } } }),
      withered.part("stage_withered", { hints: { variant: { growthStage: "withered" } } }),
    ],
  };
}

export default {
  assetId: "flora.carrot",
  version: 3,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
