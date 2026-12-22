// A small dark-faced sheep, one metre long. The viewer shows its fleece by the wool left on
// it: grown, thin, or none at all when it is shorn.
import type { AssetSource, BuildContext, BuildResult, ClipDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { hold, pos, rot, type V3, Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  // The shorn body: narrow, pale, with a little belly.
  const body = new Vol(ctx, [-3, -1, -7], [2, 5, 5]);
  body.box(-3, 0, -6, 2, 4, 5, c("sand.light"));
  body.box(-2, 5, -5, 1, 5, 4, c("sand.light"));
  body.box(-2, -1, -5, 1, -1, 3, c("sand.mid"));
  body.box(-1, 3, -7, 0, 4, -7, c("sand.mid"));

  // The fleece, in clustered locks: a thin coat with one part of the wool left, and a
  // rounded one, a voxel thicker all round, when it is grown.
  const wool = ctx.ramp(["cloth.cream", "cloth.cream", "sail.cloth"], 11, 2);
  const thin = new Vol(ctx, [-4, -1, -7], [3, 6, 5]);
  thin.box(-4, 0, -6, 3, 5, 4, wool);
  thin.box(-3, 6, -5, 2, 6, 3, wool);
  const grown = new Vol(ctx, [-5, -2, -8], [4, 7, 5]);
  grown.box(-4, -1, -7, 3, 6, 4, wool);
  grown.box(-5, 0, -6, 4, 5, 4, wool);
  grown.box(-3, 7, -6, 2, 7, 3, wool);
  grown.box(-3, 0, -8, 2, 5, -8, wool);
  grown.box(-3, 2, 5, 2, 7, 5, wool);
  grown.box(-3, -2, -5, 2, -2, 2, c("trim.cream"));

  const head = new Vol(ctx, [-4, -2, 0], [3, 4, 6]);
  head.box(-2, -1, 0, 1, 3, 3, c("birch.mark"));
  head.box(-2, -2, 3, 1, 1, 5, c("birch.mark"));
  head.box(-1, -1, 6, 0, 0, 6, c("nose.mid"));
  head.box(-4, 1, 1, -3, 1, 2, c("bark.dark"));
  head.box(2, 1, 1, 3, 1, 2, c("bark.dark"));
  for (const x of [-2, 1]) head.set(x, 2, 3, c("eye.glint"));
  const cap = new Vol(ctx, [-2, 3, -1], [1, 5, 2]);
  cap.box(-2, 3, -1, 1, 4, 2, wool);
  cap.box(-1, 5, 0, 0, 5, 1, wool);

  const leg = new Vol(ctx, [-1, -6, -1], [0, 0, 0]);
  leg.box(-1, -5, -1, 0, 0, 0, c("birch.mark"));
  leg.box(-1, -6, -1, 0, -6, 0, c("bark.dark"));
  const at = (x: number, z: number): V3 => [x, 0, z];
  return {
    parts: [
      // The viewer darkens the ground under these, before and behind.
      { name: "sole_l", at: [0.5, 0, 3.5] },
      { name: "sole_r", at: [0.5, 0, -4] },
      body.part("body", {
        at: [0, 6, 0],
        children: [
          thin.part("fleece_partial", { hints: { variant: { fill: "partial" } } }),
          grown.part("fleece_full", { hints: { variant: { fill: "full" } } }),
          head.part("head", { at: [0, 4, 5], children: [cap.part("cap")] }),
          leg.part("leg_fr", { at: at(-1.5, 4) }),
          leg.part("leg_fl", { at: at(2.5, 4) }),
          leg.part("leg_br", { at: at(-1.5, -4) }),
          leg.part("leg_bl", { at: at(2.5, -4) }),
        ],
      }),
    ],
    clips: clips(),
  };
}

const LEGS = ["leg_fr", "leg_fl", "leg_br", "leg_bl"] as const;
const standing = LEGS.map((leg) => rot(leg, hold([0, 0, 0])));
/** Lying down: the body on the grass and the legs folded along it. */
const lying = [
  pos("body", hold([0, -4.5, 0])),
  rot("leg_fr", hold([-86, 0, 0])), rot("leg_fl", hold([-86, 0, 0])),
  rot("leg_br", hold([82, 0, 0])), rot("leg_bl", hold([82, 0, 0])),
];
/** A four-beat walk: each pair of legs across from each other swings together, `reach` degrees. */
const stride = (reach: number) => LEGS.map((leg, i) => {
  const first = i === 0 || i === 3 ? 1 : -1;
  return rot(leg, [[0, [-reach * first, 0, 0]], [0.5, [reach * first, 0, 0]]]);
});

function clips(): ClipDef[] {
  return [
    {
      name: "idle",
      loop: true,
      durationMillis: 4200,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.5, [0, -0.15, 0]]]),
        rot("head", [[0, [-6, 0, 0]], [0.4, [-8, 9, 0]], [0.5, [-8, 9, 3]], [0.7, [-5, -5, 0]]]),
        pos("head", hold([0, 0.5, 0])),
        ...standing,
      ],
    },
    {
      name: "graze",
      loop: true,
      durationMillis: 5200,
      tracks: [
        pos("body", hold([0, 0, 0])),
        rot("body", hold([5, 0, 0])),
        pos("head", [[0, [0, -3.4, 1]], [0.45, [-0.8, -3.4, 1]], [0.8, [0.8, -3.1, 1]]]),
        rot("head", [[0, [52, 0, 0]], [0.12, [56, 3, 0]], [0.24, [51, 0, 0]], [0.36, [56, -3, 0]], [0.5, [51, -8, 0]], [0.62, [56, -6, 0]], [0.75, [51, 6, 0]], [0.88, [56, 5, 0]]]),
        ...LEGS.map((leg) => rot(leg, hold([-5, 0, 0]))),
      ],
    },
    {
      // About 0.5 m a cycle: the viewer scales it with the speed.
      name: "walk",
      loop: true,
      durationMillis: 900,
      tracks: [
        pos("body", [[0, [0, -0.2, 0]], [0.25, [0, 0.2, 0]], [0.5, [0, -0.2, 0]], [0.75, [0, 0.2, 0]]]),
        rot("body", [[0, [0, 0, -1.5]], [0.5, [0, 0, 1.5]]]),
        rot("head", [[0, [4, 0, 0]], [0.25, [8, 0, 0]], [0.5, [4, 0, 0]], [0.75, [8, 0, 0]]]),
        ...stride(24),
      ],
    },
    {
      name: "rest",
      loop: true,
      durationMillis: 6000,
      tracks: [...lying, rot("head", [[0, [-4, 0, 0]], [0.3, [-2, 14, 0]], [0.6, [-6, -10, 0]]])],
    },
    {
      name: "sleep",
      loop: true,
      durationMillis: 5000,
      tracks: [
        ...lying,
        rot("body", [[0, [0, 0, 0]], [0.5, [0, 0, 1]]]),
        pos("head", hold([0, -1.5, 0])),
        rot("head", [[0, [24, 26, 0]], [0.5, [27, 26, 0]]]),
      ],
    },
  ];
}

export default {
  assetId: "animal.sheep",
  version: 1,
  category: "animal",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Original design: dark-faced island sheep." },
  build,
} satisfies AssetSource;
