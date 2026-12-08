// A carrot in tilled soil, one variant per growth stage (the renderer shows the
// highest authored stage not beyond the current one): seed, sprout, young,
// mature (also used for fruiting), withered.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  // Soil mound shared by every stage.
  const mound = new Vol(ctx, [-4, 0, -4], [3, 1, 3]);
  mound.ell(0, 0, 0, 4.2, 1.6, 4.2, (x, y, z) => c(ctx.hash3(x, y, z, 61) < 0.5 ? "soil.tilled_dark" : "soil.wet"));

  const stage = (fill: (v: Vol) => void) => {
    const v = new Vol(ctx, [-8, 0, -8], [8, 20, 8]);
    fill(v);
    return v;
  };
  /** A feathery frond: a stalk with alternating leaflets, leaning outward. */
  const frond = (v: Vol, a: number, len: number, lean: number, light: boolean) => {
    const dx = Math.cos(a);
    const dz = Math.sin(a);
    for (let i = 0; i < len; i++) {
      const out = (i * i * lean) / len;
      const x = Math.round(dx * out);
      const z = Math.round(dz * out);
      v.set(x, 2 + i, z, c(light && i > len / 2 ? "carrot.leaf_light" : "carrot.leaf"));
      if (i > 1 && i % 2 === 0) {
        const s = i % 4 === 0 ? 1 : -1;
        v.set(x + Math.round(-dz * s), 2 + i, z + Math.round(dx * s), c("carrot.leaf_light"));
      }
    }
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
    for (let i = 0; i < 4; i++) frond(v, (i / 4) * Math.PI * 2 + 0.4, 6, 0.4, i % 2 === 0);
  });
  const mature = stage((v) => {
    v.box(-2, 1, -2, 1, 3, 1, c("carrot.orange"));
    v.box(-2, 2, -2, 1, 2, 1, c("carrot.dark"));
    v.box(-1, 4, -1, 0, 4, 0, c("carrot.orange"));
    for (let i = 0; i < 6; i++) frond(v, (i / 6) * Math.PI * 2 + 0.2, 9 + (i % 3), 0.6, i % 2 === 0);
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
      mature.part("stage_mature", { sway, hints: { variant: { growthStage: "mature" } } }),
      withered.part("stage_withered", { hints: { variant: { growthStage: "withered" } } }),
    ],
  };
}

export default {
  assetId: "flora.carrot",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
