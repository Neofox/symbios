// Sprout companion. The bare figure is 26 voxels tall: 5 rows of legs,
// 10 of torso and 11 of head. Its seedling grows above the felt-like leaf hood.
// All joints are in the island's 1/16 m grid, facing +Z.
import type { AssetSource, BuildContext, BuildResult, ClipDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol, type V3 } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const body = new Vol(ctx, [-6, 0, -5], [5, 9, 4]);
  body.box(-4, 0, -3, 4, 7, 3, c("mantle.mid"));
  body.box(-5, 6, -3, 5, 9, 3, c("mantle.mid"));
  body.box(-4, 0, -3, 4, 1, 3, c("mantle.dark"));
  body.box(-4, 2, -4, 4, 8, -4, c("mantle.dark"));
  body.box(-1, 4, 3, 2, 7, 3, c("fur.belly"));
  // Folded collar and one short scarf end. The rusty knot is the lone bright accent.
  body.box(-5, 8, -3, 5, 9, 3, c("scarf.rust"));
  body.box(2, 7, 3, 4, 8, 4, c("scarf.sun"));
  body.box(3, 4, 4, 4, 6, 4, c("scarf.rust"));

  const head = new Vol(ctx, [-8, 0, -5], [8, 10, 5]);
  head.box(-5, 0, -3, 5, 0, 3, c("fur.shade"));
  head.box(-6, 1, -4, 6, 8, 4, c("fur.mid"));
  head.box(-5, 1, 4, 5, 2, 4, c("fur.belly"));
  // A blunt muzzle, set one row forward of the cheeks.
  head.box(-2, 2, 5, 2, 3, 5, c("fur.belly"));
  head.box(-1, 3, 5, 0, 3, 5, c("nose.mid"));
  // A leafy hood: low at the nape, swept high over one eye, with two exposed ears.
  head.box(-6, 3, -5, 6, 9, -3, c("mantle.dark"));
  head.box(-6, 7, -4, 6, 9, 4, c("mantle.mid"));
  head.box(-5, 10, -3, 5, 10, 3, c("mantle.light"));
  head.box(-6, 5, -2, -5, 7, 3, c("mantle.dark"));
  head.box(-5, 6, 4, -2, 7, 4, c("mantle.mid"));
  for (const side of [-1, 1]) {
    head.box(side * 7, 4, -1, side * 7, 6, 1, c("fur.mid"));
    head.set(side * 8, 5, 0, c("fur.shade"));
    head.box(side * 3, 4, 4, side * 4, 5, 4, 0);
    head.box(side * 3, 4, 3, side * 4, 5, 3, c("fur.shade"));
  }
  const eye = new Vol(ctx, [-1, 0, 0], [0, 1, 0]);
  eye.box(-1, 0, 0, 0, 1, 0, c("eye.dark"));
  // A warm glint keeps the eyes legible without washing out the two-row shape.
  eye.set(-1, 1, 0, c("eye.glint"));

  const sprout = new Vol(ctx, [-5, 0, -2], [4, 3, 2]);
  sprout.box(0, 0, 0, 0, 2, 0, c("sprout.dark"));
  sprout.box(-3, 1, -1, -1, 1, 1, c("sprout.dark"));
  sprout.box(-4, 2, -2, -2, 2, 1, c("sprout.mid"));
  sprout.box(-5, 3, -1, -4, 3, 0, c("sprout.mid"));
  sprout.box(1, 2, 0, 3, 2, 2, c("sprout.mid"));
  sprout.box(3, 3, 0, 4, 3, 1, c("sprout.light"));

  const arm = new Vol(ctx, [-1, -8, -2], [1, 0, 2]);
  arm.box(-1, -4, -2, 1, 0, 1, c("mantle.mid"));
  arm.box(-1, -5, -2, 1, -4, 1, c("mantle.dark"));
  arm.box(-1, -8, -2, 1, -6, 2, c("fur.mid"));
  const leg = new Vol(ctx, [-2, -5, -2], [1, -1, 3]);
  leg.box(-2, -4, -2, 1, -1, 1, c("fur.shade"));
  leg.box(-2, -5, -2, 1, -4, 3, c("paw.mid"));
  const tail = new Vol(ctx, [-2, 0, -3], [1, 2, 0]);
  tail.box(-2, 0, -2, 1, 2, 0, c("fur.shade"));
  tail.box(-1, 1, -3, 1, 2, -2, c("fur.belly"));

  const grip: V3 = [0, -7, 3];
  const shoulder: V3 = [-6, 8, 0];
  return {
    parts: [
      body.part("body", {
        at: [0, 5, 0],
        children: [
          head.part("head", {
            at: [0, 10, 0],
            children: [
              { name: "muzzle", at: [0.5, 3, 6] },
              eye.part("eye_r", { at: [-3, 5, 4] }, [0, 1, 0]),
              eye.part("eye_l", { at: [4, 5, 4] }, [0, 1, 0]),
              sprout.part("sprout", { at: [-1, 11, -1], sway: { fromY: 1, ramp: 2 } }),
            ],
          }),
          arm.part("arm_r", { at: shoulder, children: [{ name: "grip_r", at: grip }] }),
          arm.part("arm_l", { at: [6, 8, 0] }),
          leg.part("leg_r", { at: [-2.5, 0, 0], children: [{ name: "sole_r", at: [0, -5, 1] }] }),
          leg.part("leg_l", { at: [2.5, 0, 0], children: [{ name: "sole_l", at: [0, -5, 1] }] }),
          tail.part("tail", { at: [0, 2, -4] }),
        ],
      }),
    ],
    clips: clips(),
    attachments: [
      { name: "hand_r", at: [shoulder[0] + grip[0], 5 + shoulder[1] + grip[1], shoulder[2] + grip[2]], yaw: 0 },
      { name: "head", at: [-1, 26, -1], yaw: 0 },
    ],
  };
}

type K = [number, [number, number, number]];
const rot = (part: string, keys: K[]) => ({ part, path: "rotation" as const, keys: keys.map(([t, v]) => ({ t, v })) });
const pos = (part: string, keys: K[]) => ({ part, path: "translation" as const, keys: keys.map(([t, v]) => ({ t, v })) });
/** Same pose held for the whole clip. */
const hold = (v: [number, number, number]): K[] => [[0, v]];

function clips(): ClipDef[] {
  return [
    {
      name: "idle",
      loop: true,
      durationMillis: 3200,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.5, [0, -0.3, 0]]]),
        rot("head", [[0, [0, 0, 0]], [0.25, [3, 0, 3]], [0.5, [0, 0, 0]], [0.75, [3, 0, -3]]]),
        rot("arm_l", [[0, [0, 0, 5]], [0.5, [4, 0, 8]]]),
        rot("arm_r", [[0, [0, 0, -5]], [0.5, [4, 0, -8]]]),
        rot("tail", [[0, [0, -14, 0]], [0.5, [0, 14, 0]]]),
        rot("sprout", [[0, [0, 0, -3]], [0.5, [0, 0, 4]]]),
        rot("leg_l", hold([0, 0, 0])),
        rot("leg_r", hold([0, 0, 0])),
        rot("body", hold([0, 0, 0])),
      ],
    },
    {
      // Short-legged pitter-patter: ~0.45 m per cycle at 1 m/s (renderer scales by speed).
      name: "walk",
      loop: true,
      durationMillis: 460,
      tracks: [
        rot("leg_l", [[0, [-34, 0, 0]], [0.5, [34, 0, 0]]]),
        rot("leg_r", [[0, [34, 0, 0]], [0.5, [-34, 0, 0]]]),
        rot("arm_l", [[0, [28, 0, 6]], [0.5, [-28, 0, 6]]]),
        rot("arm_r", [[0, [-28, 0, -6]], [0.5, [28, 0, -6]]]),
        pos("body", [[0, [0, -0.5, 0]], [0.25, [0, 0.3, 0]], [0.5, [0, -0.5, 0]], [0.75, [0, 0.3, 0]]]),
        rot("body", [[0, [5, 5, -3]], [0.25, [5, 0, 0]], [0.5, [5, -5, 3]], [0.75, [5, 0, 0]]]),
        rot("head", [[0, [-4, -4, 3]], [0.5, [-4, 4, -3]]]),
        rot("tail", [[0, [0, 18, 0]], [0.5, [0, -18, 0]]]),
        rot("sprout", [[0, [0, 0, 6]], [0.5, [0, 0, -6]]]),
      ],
    },
    {
      name: "run",
      loop: true,
      durationMillis: 340,
      tracks: [
        rot("leg_l", [[0, [-55, 0, 0]], [0.5, [45, 0, 0]]]),
        rot("leg_r", [[0, [45, 0, 0]], [0.5, [-55, 0, 0]]]),
        rot("arm_l", [[0, [50, 0, 10]], [0.5, [-60, 0, 10]]]),
        rot("arm_r", [[0, [-60, 0, -10]], [0.5, [50, 0, -10]]]),
        pos("body", [[0, [0, -0.6, 0]], [0.25, [0, 1.4, 0]], [0.5, [0, -0.6, 0]], [0.75, [0, 1.4, 0]]]),
        rot("body", [[0, [14, 6, 0]], [0.5, [14, -6, 0]]]),
        rot("head", [[0, [-10, 0, 0]], [0.25, [-6, 0, 0]], [0.5, [-10, 0, 0]], [0.75, [-6, 0, 0]]]),
        rot("tail", [[0, [-25, 28, 0]], [0.5, [-25, -28, 0]]]),
        rot("sprout", [[0, [-20, 0, 8]], [0.5, [-20, 0, -8]]]),
      ],
    },
    {
      name: "gather",
      loop: true,
      durationMillis: 1300,
      tracks: [
        pos("body", hold([0, -0.6, 0])),
        rot("body", [[0, [18, 0, 0]], [0.5, [24, 0, 0]]]),
        rot("leg_l", [[0, [-18, 0, 0]], [0.5, [-24, 0, 0]]]),
        rot("leg_r", [[0, [-18, 0, 0]], [0.5, [-24, 0, 0]]]),
        rot("head", [[0, [12, 0, 0]], [0.5, [18, 0, 4]]]),
        rot("arm_r", [[0, [-50, 0, 8]], [0.3, [-82, 0, 12]], [0.6, [-45, 0, 8]]]),
        rot("arm_l", [[0, [-75, 0, -12]], [0.4, [-45, 0, -8]], [0.8, [-80, 0, -12]]]),
        rot("tail", [[0, [0, -10, 0]], [0.5, [0, 10, 0]]]),
      ],
    },
    {
      name: "eat",
      loop: true,
      durationMillis: 1000,
      tracks: [
        pos("body", hold([0, -0.3, 0])),
        rot("body", hold([-4, 0, 0])),
        rot("leg_l", hold([4, 0, 0])),
        rot("leg_r", hold([4, 0, 0])),
        rot("arm_r", [[0, [-100, 0, 28]], [0.5, [-112, 0, 30]]]),
        rot("arm_l", [[0, [-100, 0, -28]], [0.5, [-112, 0, -30]]]),
        rot("head", [[0, [8, 0, 0]], [0.25, [-2, 0, 2]], [0.5, [8, 0, 0]], [0.75, [-2, 0, -2]]]),
        rot("tail", [[0, [0, -20, 0]], [0.5, [0, 20, 0]]]),
      ],
    },
    {
      name: "drink",
      loop: true,
      durationMillis: 1500,
      tracks: [
        // Hinge from the hips over the bank. The boots counterrotate and
        // the paws brace beside the cheeks while the muzzle meets the water.
        pos("body", hold([0, 0, 1.5])),
        rot("body", hold([97.5, 0, 0])),
        rot("leg_l", hold([-97.5, 0, 0])),
        rot("leg_r", hold([-97.5, 0, 0])),
        rot("head", [[0, [-13, 0, 0]], [0.5, [-10, 0, 0]]]),
        rot("arm_r", hold([-166, 0, -9])),
        rot("arm_l", hold([-166, 0, 9])),
        rot("tail", [[0, [-15, -8, 0]], [0.5, [-15, 8, 0]]]),
      ],
    },
    {
      name: "rest",
      loop: true,
      durationMillis: 3600,
      tracks: [
        pos("body", [[0, [0, -2.4, 0]], [0.5, [0, -2.6, 0]]]),
        rot("body", hold([-6, 0, 0])),
        rot("leg_l", hold([-82, 0, 8])),
        rot("leg_r", hold([-82, 0, -8])),
        rot("arm_l", hold([-14, 0, 14])),
        rot("arm_r", hold([-14, 0, -14])),
        rot("head", [[0, [-4, -12, 3]], [0.5, [-4, 12, -3]]]),
        rot("tail", [[0, [0, -6, 0]], [0.5, [0, 6, 0]]]),
        rot("sprout", [[0, [0, 0, -4]], [0.5, [0, 0, 4]]]),
      ],
    },
    {
      name: "sleep",
      loop: true,
      durationMillis: 4200,
      tracks: [
        pos("body", [[0, [0, -1.0, 0]], [0.5, [0, -1.3, 0]]]),
        rot("body", hold([24, 0, 8])),
        rot("leg_l", hold([-84, 0, 6])),
        rot("leg_r", hold([-84, 0, -6])),
        rot("arm_l", hold([-70, 0, -12])),
        rot("arm_r", hold([-70, 0, 12])),
        rot("head", [[0, [22, 0, 16]], [0.5, [26, 0, 18]]]),
        rot("tail", hold([-30, 34, 0])),
        rot("sprout", hold([0, 0, 18])),
      ],
    },
    {
      // Open the furrow with one paw, lower the seed, then pat the soil.
      name: "plant",
      loop: true,
      durationMillis: 2200,
      tracks: [
        pos("body", [[0, [0, -1.6, 0]], [0.48, [0, -2.3, 1]], [0.78, [0, -2.1, 0.6]]]),
        rot("body", [[0, [40, -8, 0]], [0.48, [58, 4, 0]], [0.78, [50, 0, 0]]]),
        rot("leg_l", hold([-68, 0, 6])),
        rot("leg_r", hold([-68, 0, -6])),
        rot("head", [[0, [4, -4, 2]], [0.48, [14, 2, 0]]]),
        rot("arm_r", [[0, [-80, 0, 16]], [0.35, [-58, 0, 18]], [0.52, [-42, 0, 20]], [0.68, [-65, 0, 14]], [0.78, [-46, 0, 10]]]),
        rot("arm_l", [[0, [-32, 0, -8]], [0.35, [-78, 0, -20]], [0.56, [-54, 0, -19]], [0.86, [-40, 0, -12]]]),
      ],
    },
    {
      // Lift both paws together, tip them to pour, then draw them back.
      name: "water",
      loop: true,
      durationMillis: 2300,
      tracks: [
        pos("body", hold([0, -0.4, 0])),
        rot("body", [[0, [6, 0, 0]], [0.38, [15, -6, 8]], [0.72, [15, -6, 8]]]),
        rot("leg_l", hold([-7, 0, 0])),
        rot("leg_r", hold([-7, 0, 0])),
        rot("head", [[0, [8, 0, 0]], [0.4, [23, -8, 7]], [0.72, [23, -8, 7]]]),
        rot("arm_r", [[0, [-54, 0, 22]], [0.32, [-101, 0, 28]], [0.53, [-90, -19, 39]], [0.72, [-90, -19, 39]]]),
        rot("arm_l", [[0, [-46, 0, -22]], [0.32, [-86, 0, -30]], [0.53, [-57, -15, -28]], [0.72, [-57, -15, -28]]]),
      ],
    },
    {
      // The left paw steadies the work while the right makes two short strikes.
      name: "craft",
      loop: true,
      durationMillis: 1250,
      tracks: [
        rot("body", [[0, [12, -8, 0]], [0.30, [20, 7, 2]], [0.59, [12, -8, 0]], [0.76, [18, 5, 2]]]),
        rot("leg_l", hold([-12, 0, 0])),
        rot("leg_r", hold([-12, 0, 0])),
        rot("head", hold([16, 0, -4])),
        rot("arm_r", [[0, [-132, -8, 24]], [0.17, [-138, -8, 24]], [0.30, [-56, 0, 22]], [0.59, [-111, -6, 24]], [0.76, [-56, 0, 22]]]),
        rot("arm_l", hold([-64, 0, -26])),
      ],
    },
    {
      // General placement or handling for assets without a specialist clip.
      name: "work",
      loop: true,
      durationMillis: 900,
      tracks: [
        pos("body", hold([0, -0.5, 0])),
        rot("body", [[0, [14, 0, 0]], [0.45, [20, 0, 0]]]),
        rot("leg_l", [[0, [-14, 0, 0]], [0.45, [-20, 0, 0]]]),
        rot("leg_r", [[0, [-14, 0, 0]], [0.45, [-20, 0, 0]]]),
        rot("arm_r", [[0, [-40, 0, 6]], [0.35, [-100, 0, 10]], [0.55, [-15, 0, 4]]]),
        rot("arm_l", [[0, [-45, 0, -8]], [0.55, [-35, 0, -6]]]),
        rot("head", [[0, [16, 0, 0]], [0.55, [12, 0, 0]]]),
        rot("tail", [[0, [0, 10, 0]], [0.5, [0, -10, 0]]]),
      ],
    },
    {
      name: "inspect",
      loop: true,
      durationMillis: 2600,
      tracks: [
        rot("body", hold([8, 0, 0])),
        rot("leg_l", hold([-8, 0, 0])),
        rot("leg_r", hold([-8, 0, 0])),
        rot("head", [[0, [8, 0, 0]], [0.3, [10, 0, 16]], [0.6, [6, 0, -10]], [0.85, [10, 0, 10]]]),
        rot("arm_r", hold([-96, 0, 22])),
        rot("arm_l", hold([6, 0, 6])),
        rot("tail", [[0, [0, -20, 0]], [0.25, [0, 20, 0]], [0.5, [0, -20, 0]], [0.75, [0, 20, 0]]]),
        rot("sprout", [[0, [0, 0, -6]], [0.5, [0, 0, 6]]]),
      ],
    },
  ];
}

export default {
  assetId: "creature.prototype",
  version: 3,
  category: "creature",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Original design: moss-mantled sprout critter." },
  build,
} satisfies AssetSource;
