// A small orchard dweller in a folded leaf hood, quilted tunic and field boots.
// All joints are in the island's 1/16 m grid, facing +Z.
import type { AssetSource, BuildContext, BuildResult, ClipDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { hold, pos, rot, type V3, Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const body = new Vol(ctx, [-6, 0, -5], [6, 9, 5]);
  // Short linen coat: a square shoulder yoke, inset waist and flared hem.
  body.box(-5, 0, -4, 5, 2, 3, c("coat.shadow"));
  body.box(-4, 2, -3, 4, 7, 3, c("coat.linen"));
  body.box(-5, 7, -3, 5, 9, 3, c("coat.linen"));
  body.box(-5, 2, -4, 5, 3, 4, c("boot.leather"));
  body.box(-1, 2, 4, 0, 3, 4, c("brass.worn"));
  body.box(-5, 8, -4, 5, 9, 4, c("scarf.rust"));
  body.box(2, 7, 4, 4, 8, 5, c("scarf.sun"));
  body.box(3, 4, 4, 4, 6, 5, c("scarf.rust"));

  // Rounded-square cheeks sit proud of the jaw. The hood wraps down the
  // nape and folds over one temple; the eyes sit under a projecting brow.
  const head = new Vol(ctx, [-10, 0, -7], [9, 13, 7]);
  head.box(-5, 0, -4, 5, 1, 5, c("fur.shade"));
  head.box(-7, 2, -5, 7, 9, 5, c("fur.mid"));
  head.box(-6, 3, 5, 6, 8, 6, c("fur.mid"));
  head.box(-4, 1, 5, 4, 3, 6, c("fur.belly"));
  head.box(-1, 3, 6, 1, 4, 7, c("fur.belly"));
  head.box(-1, 4, 7, 0, 4, 7, c("nose.mid"));
  head.box(-2, 2, 6, 0, 2, 6, c("fur.shade"));
  for (const side of [-1, 1]) {
    head.box(side * 8, 4, -1, side * 9, 7, 1, c("fur.shade"));
    head.box(side * 9, 5, 1, side * 9, 6, 2, c("fur.mid"));
    head.box(side * 4, 5, 6, side * 5, 8, 6, 0);
  }
  // Layered, angular chestnut forelock beneath a soft two-tone leaf crown.
  head.box(-7, 6, -6, 7, 10, -3, c("hood.lining"));
  head.box(-7, 9, -5, 7, 11, 5, c("hood.lining"));
  head.box(-7, 8, 4, -4, 10, 6, c("hood.lining"));
  head.box(-2, 9, 5, 1, 10, 6, c("hood.lining"));
  head.box(6, 6, 1, 7, 9, 5, c("hood.lining"));
  head.box(-8, 7, -6, 7, 10, -2, c("mantle.dark"));
  head.box(-8, 10, -6, 7, 12, 4, c("mantle.mid"));
  head.box(-7, 13, -5, 4, 13, 3, c("mantle.light"));
  head.box(-8, 8, -4, -6, 10, 3, c("mantle.mid"));
  head.box(-9, 9, -1, -7, 10, 4, c("mantle.light"));
  head.box(2, 10, 4, 7, 11, 6, c("mantle.dark"));

  const eye = new Vol(ctx, [-1, -1, 0], [0, 1, 0]);
  eye.box(-1, -1, 0, 0, 1, 0, c("eye.dark"));
  eye.set(-1, 1, 0, c("eye.glint"));

  // Two young leaves lie along the hood and curl up at their ends.
  const sprout = new Vol(ctx, [-5, 0, -2], [4, 3, 2]);
  sprout.box(-1, 0, -1, 0, 2, 0, c("sprout.dark"));
  sprout.box(-3, 1, -1, -1, 2, 1, c("sprout.mid"));
  sprout.box(-5, 2, -1, -3, 3, 0, c("sprout.light"));
  sprout.box(1, 1, 0, 3, 2, 2, c("sprout.mid"));
  sprout.box(3, 3, 0, 4, 3, 1, c("sprout.light"));

  const arm = new Vol(ctx, [-2, -8, -3], [2, 0, 3]);
  arm.box(-2, -4, -2, 2, 0, 2, c("coat.linen"));
  arm.box(-2, -5, -3, 2, -4, 2, c("coat.shadow"));
  arm.box(-2, -8, -2, 2, -6, 2, c("fur.mid"));
  arm.box(-1, -7, 3, 1, -6, 3, c("fur.belly"));
  const leg = new Vol(ctx, [-2, -5, -3], [2, -1, 4]);
  leg.box(-2, -3, -2, 1, -1, 1, c("mantle.dark"));
  leg.box(-2, -4, -3, 2, -3, 2, c("boot.leather"));
  leg.box(-2, -5, -3, 2, -4, 4, c("boot.leather"));
  leg.box(-2, -5, -3, 2, -5, 4, c("hood.lining"));
  const tail = new Vol(ctx, [-2, 0, -3], [1, 2, 0]);
  tail.box(-2, 0, -2, 1, 2, 0, c("fur.shade"));
  tail.box(-1, 1, -3, 1, 2, -2, c("fur.belly"));

  const grip: V3 = [0, -7, 3];
  const shoulder: V3 = [-7, 8, 0];
  return {
    parts: [
      body.part("body", {
        at: [0, 5, 0],
        children: [
          head.part("head", {
            at: [0, 10, 0],
            children: [
              { name: "muzzle", at: [0.5, 3, 8] },
              eye.part("eye_r", { at: [-4, 7, 6] }, [0, 1, 0]),
              eye.part("eye_l", { at: [5, 7, 6] }, [0, 1, 0]),
              sprout.part("sprout", { at: [-2, 14, -2], sway: { fromY: 1, ramp: 2 } }),
            ],
          }),
          arm.part("arm_r", { at: shoulder, children: [{ name: "grip_r", at: grip }] }),
          arm.part("arm_l", { at: [7, 8, 0] }),
          leg.part("leg_r", { at: [-3, 0, 0], children: [{ name: "sole_r", at: [0, -5, 1] }] }),
          leg.part("leg_l", { at: [3, 0, 0], children: [{ name: "sole_l", at: [0, -5, 1] }] }),
          tail.part("tail", { at: [0, 2, -4] }),
        ],
      }),
    ],
    clips: clips(),
    attachments: [
      { name: "hand_r", at: [shoulder[0] + grip[0], 5 + shoulder[1] + grip[1], shoulder[2] + grip[2]], yaw: 0 },
      { name: "head", at: [-2, 29, -2], yaw: 0 },
    ],
  };
}

/**
 * On the ladder, for a body that leans 4°: a paw on the rung 17.5 or 13.5 voxels up, or passing 15.5,
 * with the arms turned in to the ladder's width (`side` is 1 for the right arm); a sole on the rung 6
 * or 2 voxels up, or passing 4.
 */
const paw = (up: "high" | "mid" | "low", side: 1 | -1): V3 => [{ high: -146, mid: -120, low: -99 }[up], 0, 28 * side];
const STEP_HIGH: V3 = [-73, 0, 0];
const STEP_MID: V3 = [-53, 0, 0];
const STEP_LOW: V3 = [-32, 0, 0];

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
        rot("body", hold([87.5, 0, 0])),
        rot("leg_l", hold([-87.5, 0, 0])),
        rot("leg_r", hold([-87.5, 0, 0])),
        rot("head", [[0, [-13, 0, 0]], [0.5, [-10, 0, 0]]]),
        rot("arm_r", hold([-166, 0, -9])),
        rot("arm_l", hold([-166, 0, 9])),
        rot("tail", [[0, [-15, -8, 0]], [0.5, [-15, 8, 0]]]),
      ],
    },
    {
      // Sitting on the ground: the coat's hem and both legs lie on it.
      name: "rest",
      loop: true,
      durationMillis: 3600,
      tracks: [
        pos("body", [[0, [0, -4.5, 0]], [0.5, [0, -4.7, 0]]]),
        rot("body", hold([-6, 0, 0])),
        pos("leg_l", hold([0, 2.7, 2.4])),
        pos("leg_r", hold([0, 2.7, 2.4])),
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
      // Sitting at the water with the rod held out in both paws, its butt under the right one. How far the
      // rod is raised to throw and to draw in comes on top of this (render/creature.ts).
      name: "fish",
      loop: true,
      durationMillis: 4800,
      tracks: [
        pos("body", [[0, [0, -4.5, 0]], [0.5, [0, -4.7, 0]]]),
        rot("body", hold([-5, 0, 0])),
        pos("leg_l", hold([0, 2.7, 2.4])),
        pos("leg_r", hold([0, 2.7, 2.4])),
        rot("leg_l", [[0, [-83, 0, 9]], [0.3, [-79, 0, 9]], [0.6, [-83, 0, 9]]]),
        rot("leg_r", [[0, [-83, 0, -9]], [0.7, [-83, 0, -9]], [0.85, [-79, 0, -9]]]),
        rot("arm_r", [[0, [-52, 0, 14]], [0.5, [-53.5, 0, 14]]]),
        rot("arm_l", [[0, [-64, 0, -34]], [0.5, [-65.5, 0, -34]]]),
        rot("head", [[0, [5, -5, 0]], [0.4, [3, 5, -2]], [0.75, [6, 2, 2]]]),
        rot("tail", [[0, [0, -10, 0]], [0.5, [0, 10, 0]]]),
        rot("sprout", [[0, [0, 0, -4]], [0.5, [0, 0, 4]]]),
      ],
    },
    {
      // Curled up on its back: chin tucked, so the head rests on a pillow and clears the headboard,
      // boots over the hem and both paws on the belly, which rises with each slow breath. The crown
      // points along −Z, as a bed's head does, and the back lies on the pivot's plane.
      name: "sleep",
      loop: true,
      durationMillis: 5200,
      tracks: [
        pos("body", [[0, [0, -0.8, 10]], [0.45, [0, -0.4, 10]]]),
        rot("body", hold([-90, 2, 0])),
        pos("head", hold([0, -2, 2.5])),
        rot("head", [[0, [15, 5, 0]], [0.45, [13.5, 5, 0]]]),
        rot("leg_l", [[0, [-58, 0, 12]], [0.45, [-56, 0, 12]]]),
        rot("leg_r", [[0, [-74, 0, -8]], [0.45, [-72, 0, -8]]]),
        pos("leg_l", hold([0, 1, 0])),
        pos("leg_r", hold([0, 1, 0])),
        rot("arm_l", [[0, [-52, 0, -40]], [0.45, [-57, 0, -39]]]),
        rot("arm_r", [[0, [-44, 0, 34]], [0.45, [-49, 0, 33]]]),
        pos("arm_l", hold([0, 0, 1.5])),
        pos("arm_r", hold([0, 0, 1.5])),
        pos("tail", hold([0, 1, 2])),
        rot("tail", hold([80, 0, 0])),
        pos("sprout", hold([0, -2, 0])),
        rot("sprout", hold([-90, 0, 0])),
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
    {
      // One cycle is one block of ladder, two rungs a reach. The renderer sets the time from the
      // height, so each paw and boot stays on its rung while the body passes it (rungs are 4 voxels
      // apart, the first 1 voxel up the block). Left paw with right boot, then the other pair.
      name: "climb",
      loop: true,
      durationMillis: 420,
      tracks: [
        rot("body", [[0, [4, 0, 2]], [0.25, [4, 0, 0]], [0.5, [4, 0, -2]], [0.75, [4, 0, 0]]]),
        rot("head", [[0, [-20, -6, 0]], [0.5, [-20, 6, 0]]]),
        rot("arm_l", [[0, paw("high", -1)], [0.25, paw("mid", -1)], [0.5, paw("low", -1)], [0.75, paw("mid", -1)]]),
        rot("arm_r", [[0, paw("low", 1)], [0.25, paw("mid", 1)], [0.5, paw("high", 1)], [0.75, paw("mid", 1)]]),
        pos("arm_l", [[0, [0, 0, 2]], [0.25, [0, 0, 1]], [0.5, [0, 0, 0]], [0.75, [0, 0, -1.5]]]),
        pos("arm_r", [[0, [0, 0, 0]], [0.25, [0, 0, -1.5]], [0.5, [0, 0, 2]], [0.75, [0, 0, 1]]]),
        rot("leg_r", [[0, STEP_HIGH], [0.25, STEP_MID], [0.5, STEP_LOW], [0.75, STEP_MID]]),
        rot("leg_l", [[0, STEP_LOW], [0.25, STEP_MID], [0.5, STEP_HIGH], [0.75, STEP_MID]]),
        pos("leg_r", [[0, [0, 0, 1]], [0.5, [0, 0, 1]], [0.75, [0, 0, -1]]]),
        pos("leg_l", [[0, [0, 0, 1]], [0.25, [0, 0, -1]], [0.5, [0, 0, 1]]]),
        rot("tail", [[0, [-10, 16, 0]], [0.5, [-10, -16, 0]]]),
        rot("sprout", [[0, [0, 0, 5]], [0.5, [0, 0, -5]]]),
      ],
    },
    {
      // Holding still on a rung: the climb's first pose, breathing and looking about.
      name: "cling",
      loop: true,
      durationMillis: 3600,
      tracks: [
        rot("body", hold([4, 0, 2])),
        rot("head", [[0, [-20, -6, 0]], [0.3, [-17, -16, 2]], [0.7, [-18, 14, -2]]]),
        rot("arm_l", hold(paw("high", -1))),
        rot("arm_r", hold(paw("low", 1))),
        pos("arm_l", hold([0, 0, 2])),
        rot("leg_r", hold(STEP_HIGH)),
        pos("leg_l", hold([0, 0, 1])),
        pos("leg_r", hold([0, 0, 1])),
        rot("leg_l", hold(STEP_LOW)),
        rot("tail", [[0, [-10, 16, 0]], [0.5, [-10, -16, 0]]]),
        rot("sprout", [[0, [0, 0, 4]], [0.5, [0, 0, -4]]]),
      ],
    },
    {
      // Working from a rung: the left paw and both boots hold on while the right paw works overhead.
      name: "ladder_work",
      loop: true,
      durationMillis: 1000,
      tracks: [
        rot("body", [[0, [2, -6, 2]], [0.4, [5, 5, 2]], [0.6, [4, 3, 2]]]),
        rot("head", [[0, [-24, 0, 0]], [0.4, [-18, 0, 0]]]),
        rot("arm_l", hold(paw("high", -1))),
        pos("arm_l", hold([0, 0, 2])),
        rot("arm_r", [[0, [-146, 0, -22]], [0.18, [-154, 0, -24]], [0.4, [-100, 0, -2]], [0.6, [-108, 0, -4]]]),
        rot("leg_r", hold(STEP_HIGH)),
        pos("leg_l", hold([0, 0, 1])),
        pos("leg_r", hold([0, 0, 1])),
        rot("leg_l", hold(STEP_LOW)),
        rot("tail", [[0, [-10, 10, 0]], [0.5, [-10, -10, 0]]]),
      ],
    },
    {
      // A blow at the ground just ahead: both paws high, down between planted boots, then drag back.
      name: "dig",
      loop: true,
      durationMillis: 1000,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.22, [0, 0.3, -0.5]], [0.42, [0, -0.3, 1]], [0.62, [0, -0.3, 0]]]),
        rot("body", [[0, [18, 0, 0]], [0.22, [-4, -4, 0]], [0.42, [54, 3, 0]], [0.62, [40, 0, 0]]]),
        rot("leg_l", [[0, [-18, 0, 8]], [0.22, [4, 0, 8]], [0.42, [-54, 0, 8]], [0.62, [-40, 0, 8]]]),
        rot("leg_r", [[0, [-18, 0, -8]], [0.22, [4, 0, -8]], [0.42, [-54, 0, -8]], [0.62, [-40, 0, -8]]]),
        rot("head", [[0, [2, 0, 0]], [0.22, [10, 4, 0]], [0.42, [-14, -3, 0]], [0.62, [-8, 0, 0]]]),
        rot("arm_r", [[0, [-112, 0, 0]], [0.22, [-150, 0, -22]], [0.42, [-58, 0, 20]], [0.62, [-44, 0, 16]]]),
        rot("arm_l", [[0, [-106, 0, 0]], [0.22, [-142, 0, 22]], [0.42, [-54, 0, -22]], [0.62, [-40, 0, -16]]]),
        rot("tail", [[0, [0, 0, 0]], [0.22, [-20, 0, 0]], [0.42, [24, 0, 0]]]),
        rot("sprout", [[0, [0, 0, 0]], [0.22, [14, 0, 0]], [0.42, [-18, 0, 0]]]),
      ],
    },
    {
      // The same work on a block at body height, in the next cell: a step back, then a full swing from
      // over the right shoulder. The arm does the reaching, so the face stays out of the wall.
      name: "dig_ahead",
      loop: true,
      durationMillis: 1000,
      tracks: [
        pos("body", [[0, [0, 0, -3]], [0.25, [0, 0, -3.6]], [0.45, [0, -0.1, -2.6]], [0.62, [0, -0.1, -2.9]]]),
        rot("body", [[0, [2, -12, 0]], [0.25, [-6, -26, 0]], [0.45, [7, 14, 0]], [0.62, [5, 7, 0]]]),
        rot("leg_l", [[0, [-2, 12, 6]], [0.25, [6, 26, 6]], [0.45, [-7, -14, 6]], [0.62, [-5, -7, 6]]]),
        rot("leg_r", [[0, [-2, 12, -6]], [0.25, [6, 26, -6]], [0.45, [-7, -14, -6]], [0.62, [-5, -7, -6]]]),
        rot("head", [[0, [0, 10, 0]], [0.25, [4, 22, 0]], [0.45, [-1, -11, 0]], [0.62, [-1, -6, 0]]]),
        rot("arm_r", [[0, [-120, 0, 6]], [0.25, [-152, 0, -24]], [0.45, [-82, 0, 10]], [0.62, [-74, 0, 10]]]),
        rot("arm_l", [[0, [-64, 0, -14]], [0.25, [-78, 0, -20]], [0.45, [-56, 0, -8]], [0.62, [-58, 0, -10]]]),
        rot("tail", [[0, [0, 8, 0]], [0.25, [0, 20, 0]], [0.45, [0, -16, 0]]]),
        rot("sprout", [[0, [0, 0, 0]], [0.25, [8, 0, 4]], [0.45, [-12, 0, -4]]]),
      ],
    },
    {
      // Heave a block up in both paws, push it home in front, then two pats with the right paw.
      name: "build",
      loop: true,
      durationMillis: 1500,
      tracks: [
        pos("body", [[0, [0, -0.3, 0]], [0.2, [0, 0, -0.8]], [0.42, [0, -0.4, 1.4]], [0.86, [0, -0.3, 0.8]]]),
        rot("body", [[0, [32, 0, 0]], [0.2, [-8, 0, 0]], [0.42, [34, 0, 0]], [0.54, [26, 6, 0]], [0.62, [33, -3, 0]], [0.74, [26, 6, 0]], [0.82, [33, -3, 0]]]),
        rot("leg_l", [[0, [-32, 0, 6]], [0.2, [8, 0, 6]], [0.42, [-34, 0, 6]], [0.54, [-26, -6, 6]], [0.62, [-33, 3, 6]], [0.74, [-26, -6, 6]], [0.82, [-33, 3, 6]]]),
        rot("leg_r", [[0, [-32, 0, -6]], [0.2, [8, 0, -6]], [0.42, [-34, 0, -6]], [0.54, [-26, -6, -6]], [0.62, [-33, 3, -6]], [0.74, [-26, -6, -6]], [0.82, [-33, 3, -6]]]),
        rot("head", [[0, [0, 0, 0]], [0.2, [4, 0, 0]], [0.42, [-10, 0, 0]], [0.62, [-8, 3, 4]], [0.82, [-8, 3, 4]]]),
        rot("arm_r", [[0, [-52, 0, 8]], [0.2, [-104, 0, 12]], [0.42, [-86, 0, 12]], [0.54, [-128, 0, -8]], [0.62, [-80, 0, 14]], [0.74, [-128, 0, -8]], [0.82, [-80, 0, 14]]]),
        rot("arm_l", [[0, [-52, 0, -8]], [0.2, [-104, 0, -12]], [0.42, [-86, 0, -12]], [0.82, [-82, 0, -14]]]),
        rot("tail", [[0, [0, -8, 0]], [0.5, [0, 8, 0]]]),
        rot("sprout", [[0, [0, 0, -4]], [0.42, [-10, 0, 0]], [0.7, [0, 0, 4]]]),
      ],
    },
    {
      // The same with a block at body height: a step back, push it home at the chest, then the two pats.
      name: "build_ahead",
      loop: true,
      durationMillis: 1500,
      tracks: [
        pos("body", [[0, [0, 0, -3]], [0.2, [0, 0, -3.8]], [0.42, [0, -0.1, -2.6]], [0.86, [0, 0, -2.8]]]),
        rot("body", [[0, [2, 0, 0]], [0.2, [-7, 0, 0]], [0.42, [9, 0, 0]], [0.54, [4, 5, 0]], [0.62, [8, -4, 0]], [0.74, [4, 5, 0]], [0.82, [8, -4, 0]]]),
        rot("leg_l", [[0, [-2, 0, 6]], [0.2, [7, 0, 6]], [0.42, [-9, 0, 6]], [0.54, [-4, -5, 6]], [0.62, [-8, 4, 6]], [0.74, [-4, -5, 6]], [0.82, [-8, 4, 6]]]),
        rot("leg_r", [[0, [-2, 0, -6]], [0.2, [7, 0, -6]], [0.42, [-9, 0, -6]], [0.54, [-4, -5, -6]], [0.62, [-8, 4, -6]], [0.74, [-4, -5, -6]], [0.82, [-8, 4, -6]]]),
        rot("head", [[0, [0, 0, 0]], [0.2, [4, 0, 0]], [0.42, [-5, 0, 0]], [0.62, [-4, 3, 4]], [0.82, [-4, 3, 4]]]),
        rot("arm_r", [[0, [-58, 0, 8]], [0.2, [-80, 0, 12]], [0.42, [-86, 0, 12]], [0.54, [-112, 0, -6]], [0.62, [-80, 0, 12]], [0.74, [-112, 0, -6]], [0.82, [-80, 0, 12]]]),
        rot("arm_l", [[0, [-58, 0, -8]], [0.2, [-80, 0, -12]], [0.42, [-86, 0, -12]], [0.82, [-82, 0, -12]]]),
        rot("tail", [[0, [0, -8, 0]], [0.5, [0, 8, 0]]]),
        rot("sprout", [[0, [0, 0, -4]], [0.42, [-10, 0, 0]], [0.7, [0, 0, 4]]]),
      ],
    },
    {
      // Whatever can be picked up stands in the next cell, at least knee-high. Take hold of its near edge
      // with both paws, heave twice, then lift. One loop lasts the whole action.
      name: "pick_up",
      loop: true,
      durationMillis: 3000,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.08, [0, 0, -1.6]], [0.88, [0, 0, -1.6]]]),
        rot("body", [[0, [0, 0, 0]], [0.14, [13, 0, 0]], [0.34, [3, 0, 2]], [0.44, [12, 0, 0]], [0.62, [1, 0, -2]], [0.7, [9, 0, 0]], [0.88, [-9, 0, 0]]]),
        rot("leg_l", [[0, [0, 0, 0]], [0.14, [-13, 0, 5]], [0.34, [-3, 0, 5]], [0.44, [-12, 0, 5]], [0.62, [-1, 0, 5]], [0.7, [-9, 0, 5]], [0.88, [9, 0, 5]]]),
        rot("leg_r", [[0, [0, 0, 0]], [0.14, [-13, 0, -5]], [0.34, [-3, 0, -5]], [0.44, [-12, 0, -5]], [0.62, [-1, 0, -5]], [0.7, [-9, 0, -5]], [0.88, [9, 0, -5]]]),
        rot("head", [[0, [0, 0, 0]], [0.14, [-6, 0, 0]], [0.34, [6, 0, -3]], [0.44, [-5, 0, 0]], [0.62, [8, 0, 3]], [0.7, [-2, 0, 0]], [0.88, [6, 0, 0]]]),
        rot("arm_r", [[0, [0, 0, -5]], [0.14, [-64, 0, 4]], [0.34, [-68, 0, 4]], [0.44, [-63, 0, 4]], [0.62, [-70, 0, 4]], [0.7, [-64, 0, 4]], [0.88, [-96, 0, 10]]]),
        rot("arm_l", [[0, [0, 0, 5]], [0.14, [-64, 0, -4]], [0.34, [-68, 0, -4]], [0.44, [-63, 0, -4]], [0.62, [-70, 0, -4]], [0.7, [-64, 0, -4]], [0.88, [-96, 0, -10]]]),
        rot("tail", [[0, [0, 0, 0]], [0.34, [-18, 8, 0]], [0.62, [-18, -8, 0]], [0.88, [14, 0, 0]]]),
        rot("sprout", [[0, [0, 0, 0]], [0.34, [10, 0, 0]], [0.44, [-10, 0, 0]], [0.62, [10, 0, 0]], [0.88, [-14, 0, 0]]]),
      ],
    },
    {
      // To an animal that is some way off: the left paw at its mouth, and the right one waves twice, high up. This
      // and the next four last as long as the action, and the viewer keeps them in time with it.
      name: "call",
      loop: false,
      durationMillis: 1000,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.2, [0, 0.5, 0]], [0.45, [0, 0, 0]], [0.65, [0, 0.5, 0]], [0.9, [0, 0, 0]]]),
        rot("body", [[0, [0, 0, 0]], [0.15, [-5, 0, 3]], [0.4, [-3, 0, -3]], [0.65, [-5, 0, 3]], [0.9, [0, 0, 0]]]),
        rot("head", [[0, [0, 0, 0]], [0.15, [-10, 0, -3]], [0.8, [-10, 0, 3]]]),
        rot("arm_r", [[0, [-40, 0, -10]], [0.15, [-168, 0, -14]], [0.32, [-164, 0, -46]], [0.48, [-168, 0, -10]], [0.64, [-164, 0, -46]], [0.8, [-166, 0, -14]], [1, [-60, 0, -10]]]),
        rot("arm_l", [[0, [-40, 0, -4]], [0.15, [-112, 0, -36]], [0.8, [-110, 0, -36]], [1, [-50, 0, -6]]]),
        pos("arm_l", hold([0, 0, 1.5])),
        rot("leg_l", [[0, [0, 0, 0]], [0.15, [5, 0, -3]], [0.4, [3, 0, 3]], [0.65, [5, 0, -3]], [0.9, [0, 0, 0]]]),
        rot("leg_r", [[0, [0, 0, 0]], [0.15, [5, 0, -3]], [0.4, [3, 0, 3]], [0.65, [5, 0, -3]], [0.9, [0, 0, 0]]]),
        rot("tail", [[0, [0, -22, 0]], [0.25, [0, 22, 0]], [0.5, [0, -22, 0]], [0.75, [0, 22, 0]]]),
        rot("sprout", [[0, [0, 0, -5]], [0.3, [0, 0, 8]], [0.6, [0, 0, -8]]]),
      ],
    },
    {
      // Food goes underarm and gently: a look at the animal, the paw back, and forward. It leaves the paw at the end.
      name: "feed",
      loop: false,
      durationMillis: 1500,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.55, [0, -0.9, -0.4]], [0.8, [0, -0.9, 0]], [1, [0, -0.4, 0.6]]]),
        rot("body", [[0, [2, 0, 0]], [0.2, [6, 0, 0]], [0.55, [20, -10, 0]], [0.8, [20, -8, 0]], [1, [9, 6, 0]]]),
        rot("head", [[0, [2, 0, 0]], [0.25, [6, 0, 7]], [0.55, [-10, 8, 0]], [1, [-6, -4, 0]]]),
        rot("arm_r", [[0, [-54, 0, 8]], [0.25, [-66, 0, 14]], [0.55, [26, 0, -6]], [0.76, [30, 0, -6]], [1, [-74, 0, 2]]]),
        rot("arm_l", [[0, [-8, 0, 6]], [0.55, [-34, 0, 12]], [1, [6, 0, 16]]]),
        rot("leg_l", [[0, [-2, 0, 0]], [0.2, [-6, 0, 0]], [0.55, [-30, 0, 4]], [0.8, [-30, 0, 4]], [1, [-20, 0, 4]]]),
        rot("leg_r", [[0, [-2, 0, 0]], [0.2, [-6, 0, 0]], [0.55, [-4, 0, -4]], [0.8, [-4, 0, -4]], [1, [6, 0, -4]]]),
        rot("tail", [[0, [0, -8, 0]], [0.5, [0, 8, 0]]]),
        rot("sprout", [[0, [0, 0, 0]], [0.55, [10, 0, 0]], [1, [-10, 0, 0]]]),
      ],
    },
    {
      // A stick for it to run after: it shows it, winds up as far as it can, and swings it out from below.
      name: "throw",
      loop: false,
      durationMillis: 1500,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.18, [0, 0.6, 0]], [0.34, [0, 0, 0]], [0.62, [0, -1.4, -1.2]], [0.82, [0, -1.4, -1]], [1, [0, 0.4, 1]]]),
        rot("body", [[0, [0, 0, 0]], [0.18, [-6, 0, 0]], [0.34, [0, 0, 0]], [0.62, [26, -26, 0]], [0.82, [27, -28, 0]], [1, [-9, 18, 0]]]),
        rot("head", [[0, [0, 0, 0]], [0.18, [2, 0, 0]], [0.62, [-20, 22, 0]], [0.82, [-20, 24, 0]], [1, [-4, -14, 0]]]),
        rot("arm_r", [[0, [-50, 0, 6]], [0.1, [-120, 0, 0]], [0.18, [-128, 0, -14]], [0.26, [-120, 0, 6]], [0.62, [58, 0, -12]], [0.82, [64, 0, -12]], [0.92, [-20, 0, -4]], [1, [-128, 0, 4]]]),
        rot("arm_l", [[0, [0, 0, 5]], [0.18, [-10, 0, 18]], [0.62, [-62, 0, 12]], [0.82, [-66, 0, 12]], [1, [34, 0, 16]]]),
        rot("leg_l", [[0, [0, 0, 0]], [0.34, [0, 0, 0]], [0.62, [-46, 26, 5]], [0.82, [-47, 28, 5]], [1, [-14, -18, 5]]]),
        rot("leg_r", [[0, [0, 0, 0]], [0.34, [0, 0, 0]], [0.62, [4, 26, -5]], [0.82, [4, 28, -5]], [1, [32, -18, -5]]]),
        rot("tail", [[0, [0, 0, 0]], [0.18, [-20, 0, 0]], [0.62, [10, 20, 0]], [1, [-24, -10, 0]]]),
        rot("sprout", [[0, [0, 0, 0]], [0.62, [14, 0, 0]], [0.82, [14, 0, 0]], [1, [-20, 0, 0]]]),
      ],
    },
    {
      // The animal's head is under its right arm: three long strokes from the brow back to the neck.
      name: "stroke",
      loop: true,
      durationMillis: 3000,
      tracks: [
        pos("body", [[0, [0, -0.7, 0]], [0.16, [0, -1, 0]], [0.33, [0, -0.7, 0]], [0.5, [0, -1, 0]], [0.66, [0, -0.7, 0]], [0.83, [0, -1, 0]]]),
        rot("body", [[0, [4, 6, -4]], [0.16, [7, -4, -5]], [0.33, [4, 6, -4]], [0.5, [7, -4, -5]], [0.66, [4, 6, -4]], [0.83, [7, -4, -5]]]),
        rot("head", [[0, [8, -14, -6]], [0.3, [11, -20, -9]], [0.65, [8, -14, 4]], [0.85, [10, -18, -7]]]),
        rot("arm_r", [[0, [-116, 0, 6]], [0.05, [-104, 0, 6]], [0.22, [-108, 0, 0]], [0.28, [-122, 0, 0]], [0.33, [-116, 0, 6]], [0.38, [-104, 0, 6]], [0.55, [-108, 0, 0]], [0.61, [-122, 0, 0]], [0.66, [-116, 0, 6]], [0.71, [-104, 0, 6]], [0.88, [-108, 0, 0]], [0.94, [-122, 0, 0]]]),
        pos("arm_r", [[0, [0, 0, 0]], [0.05, [0, 0, -0.6]], [0.22, [0, 0, 2]], [0.33, [0, 0, 0]], [0.38, [0, 0, -0.6]], [0.55, [0, 0, 2]], [0.66, [0, 0, 0]], [0.71, [0, 0, -0.6]], [0.88, [0, 0, 2]]]),
        rot("arm_l", hold([-20, 0, 8])),
        rot("leg_l", hold([-22, 0, 7])),
        rot("leg_r", hold([10, 0, 0])),
        rot("tail", [[0, [0, -16, 0]], [0.17, [0, 16, 0]], [0.33, [0, -16, 0]], [0.5, [0, 16, 0]], [0.66, [0, -16, 0]], [0.83, [0, 16, 0]]]),
        rot("sprout", [[0, [4, 0, 5]], [0.5, [4, 0, -5]]]),
      ],
    },
    {
      // This one is called so and so: it points at the animal and nods.
      name: "point",
      loop: false,
      durationMillis: 1000,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.5, [0, -0.3, 0]]]),
        rot("body", [[0, [0, 0, 0]], [0.2, [6, 8, 0]], [0.85, [6, 8, 0]], [1, [2, 2, 0]]]),
        rot("head", [[0, [0, 0, 0]], [0.25, [-6, -6, 0]], [0.45, [14, -6, 0]], [0.6, [-4, -6, 0]], [0.78, [14, -6, 0]], [0.95, [0, 0, 0]]]),
        rot("arm_r", [[0, [-10, 0, -5]], [0.22, [-92, 0, 6]], [0.45, [-86, 0, 6]], [0.6, [-92, 0, 6]], [0.8, [-87, 0, 6]], [1, [-40, 0, 0]]]),
        rot("arm_l", [[0, [0, 0, 5]], [0.25, [8, 0, 22]], [0.85, [8, 0, 22]], [1, [2, 0, 8]]]),
        rot("leg_l", [[0, [0, 0, 0]], [0.2, [-6, -8, 0]], [0.85, [-6, -8, 0]], [1, [-2, -2, 0]]]),
        rot("leg_r", [[0, [0, 0, 0]], [0.2, [-6, -8, 0]], [0.85, [-6, -8, 0]], [1, [-2, -2, 0]]]),
        rot("tail", [[0, [0, -14, 0]], [0.5, [0, 14, 0]]]),
        rot("sprout", [[0, [0, 0, 0]], [0.45, [-10, 0, 0]], [0.6, [6, 0, 0]], [0.78, [-10, 0, 0]]]),
      ],
    },
    {
      // On a seat: the pivot is the top of the seat, and the boots swing over its front edge.
      name: "sit",
      loop: true,
      durationMillis: 4000,
      tracks: [
        pos("body", [[0, [0, -4.5, 0]], [0.5, [0, -4.7, 0]]]),
        rot("body", hold([-4, 0, 0])),
        rot("leg_l", [[0, [-86, 0, 6]], [0.25, [-70, 0, 6]], [0.5, [-86, 0, 6]], [0.75, [-76, 0, 6]]]),
        rot("leg_r", [[0, [-72, 0, -6]], [0.25, [-86, 0, -6]], [0.5, [-72, 0, -6]], [0.75, [-84, 0, -6]]]),
        pos("leg_l", hold([0, 0.5, 2])),
        pos("leg_r", hold([0, 0.5, 2])),
        rot("arm_l", [[0, [-34, 0, -4]], [0.5, [-31, 0, -4]]]),
        rot("arm_r", [[0, [-34, 0, 4]], [0.5, [-31, 0, 4]]]),
        rot("head", [[0, [2, -14, 2]], [0.4, [0, 10, -2]], [0.7, [4, 16, -3]]]),
        rot("tail", [[0, [-20, -8, 0]], [0.5, [-20, 8, 0]]]),
        rot("sprout", [[0, [0, 0, -4]], [0.5, [0, 0, 4]]]),
      ],
    },
    {
      // Once after a sleep: hunched, then a long stretch with both paws up, a shake of the head, awake.
      name: "wake",
      loop: false,
      durationMillis: 2600,
      tracks: [
        pos("body", [[0, [0, -0.6, 0]], [0.16, [0, -0.8, 0]], [0.42, [0, 0, 0]], [0.6, [0, 0, 0]], [0.76, [0, -0.4, 0]], [1, [0, 0, 0]]]),
        rot("body", [[0, [18, 0, 0]], [0.16, [22, 0, 0]], [0.42, [-14, 0, 3]], [0.6, [-14, 0, -3]], [0.76, [8, 0, 0]], [1, [0, 0, 0]]]),
        rot("leg_l", [[0, [-18, 0, 0]], [0.16, [-22, 0, 0]], [0.42, [14, 0, 3]], [0.6, [14, 0, 3]], [0.76, [-8, 0, 0]], [1, [0, 0, 0]]]),
        rot("leg_r", [[0, [-18, 0, 0]], [0.16, [-22, 0, 0]], [0.42, [14, 0, -3]], [0.6, [14, 0, -3]], [0.76, [-8, 0, 0]], [1, [0, 0, 0]]]),
        rot("head", [[0, [16, 0, 6]], [0.16, [18, 0, -4]], [0.42, [-16, 0, 4]], [0.6, [-16, 0, -4]], [0.76, [6, 0, 0]], [0.84, [2, 10, 0]], [0.92, [2, -8, 0]], [1, [0, 0, 0]]]),
        rot("arm_l", [[0, [-14, 0, 6]], [0.16, [-30, 0, 4]], [0.42, [-168, 0, 26]], [0.6, [-172, 0, 32]], [0.76, [-30, 0, 26]], [1, [0, 0, 5]]]),
        rot("arm_r", [[0, [-14, 0, -6]], [0.16, [-30, 0, -4]], [0.42, [-168, 0, -26]], [0.6, [-172, 0, -32]], [0.76, [-30, 0, -26]], [1, [0, 0, -5]]]),
        rot("tail", [[0, [10, 0, 0]], [0.42, [-24, 0, 0]], [0.6, [-24, 0, 0]], [0.8, [0, 20, 0]], [0.9, [0, -20, 0]], [1, [0, -14, 0]]]),
        rot("sprout", [[0, [0, 0, 18]], [0.42, [0, 0, -4]], [0.8, [0, 0, 10]], [0.9, [0, 0, -8]], [1, [0, 0, -3]]]),
      ],
    },
    {
      // Idle with little energy left: slumped, nodding off, and one yawn a loop behind the right paw.
      name: "tired",
      loop: true,
      durationMillis: 9000,
      tracks: [
        pos("body", [[0, [0, -0.3, 0]], [0.2, [0, -0.7, 0]], [0.4, [0, -0.3, 0]], [0.6, [0, 0, 0]], [0.78, [0, -0.4, 0]]]),
        rot("body", [[0, [12, 0, 0]], [0.2, [15, 0, 2]], [0.4, [12, 0, 0]], [0.6, [-4, 0, 0]], [0.7, [-2, 0, 0]], [0.8, [13, 0, 0]]]),
        rot("leg_l", [[0, [-12, 0, 0]], [0.2, [-15, 0, 0]], [0.4, [-12, 0, 0]], [0.6, [4, 0, 0]], [0.7, [2, 0, 0]], [0.8, [-13, 0, 0]]]),
        rot("leg_r", [[0, [-12, 0, 0]], [0.2, [-15, 0, 0]], [0.4, [-12, 0, 0]], [0.6, [4, 0, 0]], [0.7, [2, 0, 0]], [0.8, [-13, 0, 0]]]),
        rot("head", [[0, [8, 0, 3]], [0.24, [20, 0, 7]], [0.29, [6, 0, 0]], [0.45, [10, 0, -4]], [0.56, [-14, 0, 0]], [0.7, [-16, 0, 2]], [0.8, [8, 0, 3]]]),
        rot("arm_l", [[0, [-16, 0, -2]], [0.5, [-14, 0, -2]], [0.6, [-2, 0, 6]], [0.7, [-4, 0, 6]], [0.8, [-16, 0, -2]]]),
        rot("arm_r", [[0, [-16, 0, 2]], [0.48, [-14, 0, 2]], [0.57, [-124, 0, 34]], [0.7, [-128, 0, 34]], [0.8, [-16, 0, 2]]]),
        pos("arm_r", [[0, [0, 0, 0]], [0.48, [0, 0, 0]], [0.57, [2, 0, 4]], [0.7, [2, 0, 4]], [0.8, [0, 0, 0]]]),
        rot("tail", hold([14, 0, 0])),
        rot("sprout", [[0, [0, 0, 10]], [0.24, [0, 0, 18]], [0.6, [0, 0, 4]]]),
      ],
    },
  ];
}

export default {
  assetId: "creature.prototype",
  version: 7,
  category: "creature",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Original design: moss-mantled sprout critter." },
  build,
} satisfies AssetSource;
