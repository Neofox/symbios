// A plump russet hen with a cream breast, a red comb and a short dark tail. Always a little surprised.
//
// Everything on it is an odd number of voxels wide, so that comb, beak and tail stand in the middle. The
// eyes are parts of their own at the front corners of the head: one sees them from the side and from the
// front, and the viewer shuts them.
import type { AssetSource, BuildContext, BuildResult, ClipDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { hold, type K, pos, rot, type V3, Vol } from "../lib/kit.ts";

/** The middle of the voxel at 0. The joints are set so that the whole hen measures whole voxels, as the catalog wants it. */
const MID: V3 = [0.5, 0, 0.5];

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const russet = ctx.ramp(["scarf.rust", "clay.mid", "scarf.rust"], 5, 2), sunny = c("clay.brick"), dark = c("roof.dark");
  const cream = c("cloth.cream"), red = c("giant.cap"), horn = c("hive.mid");

  const body = new Vol(ctx, [-2, 0, -4], [2, 4, 3]);
  body.box(-1, 0, -2, 1, 0, 2, c("sand.light"));
  body.box(-2, 1, -3, 2, 2, 2, russet).box(-1, 1, 3, 1, 2, 3, cream);
  body.box(-2, 3, -3, 2, 3, 1, russet).box(-1, 3, -4, 1, 3, -4, russet);
  body.box(-1, 4, -3, 1, 4, 0, sunny);
  // The cream runs down over the breast in tufts, and the fluff behind is light as well.
  body.box(-2, 1, 2, 2, 2, 2, cream).box(-2, 1, 1, -2, 1, 1, cream).box(2, 1, 1, 2, 1, 1, cream);
  body.box(-1, 1, -3, 1, 1, -3, c("sand.light"));

  const tail = new Vol(ctx, [-1, 0, -2], [1, 3, 0]);
  tail.box(-1, 0, -1, 1, 1, 0, dark).box(-1, 1, -2, 1, 2, -1, dark).box(0, 3, -2, 0, 3, -1, c("hood.lining"));
  tail.box(-1, 2, -2, -1, 2, -2, c("hood.lining")).box(1, 2, -2, 1, 2, -2, c("hood.lining"));

  const head = new Vol(ctx, [-1, -1, -1], [1, 5, 2]);
  head.box(-1, -1, -1, 1, 0, 1, russet).box(-1, -1, 1, 1, 0, 1, cream);
  head.box(-1, 1, -1, 1, 3, 1, russet).box(-1, 3, -1, 1, 3, 1, sunny);
  for (const x of [-1, 1]) head.set(x, 1, 1, c("cheek.blush"));
  head.set(0, 2, 2, horn);
  head.set(0, 1, 2, red);
  // Three points, the middle one the highest.
  head.box(0, 4, -1, 0, 4, 1, red).set(0, 5, 0, red);
  const eye = new Vol(ctx, [0, 0, 0], [0, 0, 0]);
  eye.set(0, 0, 0, c("eye.dark"));

  const wing = new Vol(ctx, [0, -2, -4], [0, 0, 0]);
  wing.box(0, -2, -3, 0, 0, 0, dark).box(0, -1, -4, 0, 0, -4, c("hood.lining")).box(0, 0, -2, 0, 0, 0, sunny).set(0, -2, 0, 0);

  const leg = new Vol(ctx, [-1, -2, -1], [1, 0, 1]);
  leg.box(0, -2, 0, 0, 0, 0, horn).set(0, -2, 1, horn);

  return {
    parts: [
      body.part("body", {
        at: [0, 1.5, 0],
        children: [
          // The viewer darkens the ground under this.
          { name: "sole_l", at: [0, -1.5, 0] },
          tail.part("tail", { at: [0, 3, -3.5] }, MID),
          head.part("head", {
            at: [0, 2.5, 1.4],
            children: [
              // Out over both corners by a little.
              eye.part("eye_r", { at: [-1.12, 2.5, 1.12] }, [0.5, 0.5, 0.5]),
              eye.part("eye_l", { at: [1.12, 2.5, 1.12] }, [0.5, 0.5, 0.5]),
            ],
          }, MID),
          wing.part("wing_r", { at: [-2.5, 3.4, 1] }, MID),
          wing.part("wing_l", { at: [2.5, 3.4, 1] }, MID),
          leg.part("leg_r", { at: [-1, 0.5, -0.2] }, MID),
          leg.part("leg_l", { at: [1, 0.5, -0.2] }, MID),
        ],
      }, [0.5, 0, 0]),
    ],
    clips: clips(),
  };
}

type Track = ClipDef["tracks"][number];
/** Both wings lifted off the flanks by so many degrees, and swept back by so many. */
const wings = (...keys: [t: number, out: number, back?: number][]): Track[] => [
  rot("wing_l", keys.map(([t, out, back = 0]): K => [t, [back, 0, out]])),
  rot("wing_r", keys.map(([t, out, back = 0]): K => [t, [back, 0, -out]])),
];
const legs = (right: K[], left: K[]): Track[] => [rot("leg_r", right), rot("leg_l", left)];
const stand = legs(hold([0, 0, 0]), hold([0, 0, 0]));
/** Down on its belly with the feet drawn in, all feathers on end. */
const fluffed: Track[] = [
  ...legs(hold([0, 0, 0]), hold([0, 0, 0])),
  pos("leg_r", hold([0, 1.4, 0])), pos("leg_l", hold([0, 1.4, 0])),
  pos("wing_r", hold([-0.35, -0.5, 0])), pos("wing_l", hold([0.35, -0.5, 0])),
  rot("tail", hold([-14, 0, 0])),
];

function clips(): ClipDef[] {
  return [
    {
      // It looks here, it looks there, and never slowly.
      name: "idle",
      loop: true,
      durationMillis: 3200,
      tracks: [
        ...stand, ...wings([0, 0], [0.62, 0], [0.66, 14], [0.7, 0], [0.74, 12], [0.78, 0]),
        pos("body", [[0, [0, 0, 0]], [0.5, [0, 0.12, 0]]]),
        rot("head", [[0, [0, 0, 0]], [0.18, [0, 0, 0]], [0.21, [0, 34, 0]], [0.36, [0, 34, 0]], [0.39, [-4, -26, 6]], [0.56, [-4, -26, 6]], [0.6, [0, 0, 0]]]),
        rot("tail", [[0, [0, 0, 0]], [0.6, [0, 0, 0]], [0.66, [0, 10, 0]], [0.72, [0, -10, 0]], [0.78, [0, 0, 0]]]),
      ],
    },
    {
      // Two scratches with the right foot, a step back to look, and then it pecks: three quick ones and a gulp.
      name: "graze",
      loop: true,
      durationMillis: 3400,
      tracks: [
        rot("body", [[0, [6, 0, 0]], [0.04, [14, 0, 0]], [0.28, [14, 0, 0]], [0.36, [34, 0, 0]], [0.74, [34, 0, 0]], [0.82, [-6, 0, 0]], [0.94, [-6, 0, 0]]]),
        pos("body", [[0, [0, 0, 0]], [0.26, [0, 0, 0.3]], [0.36, [0, -0.4, -0.4]], [0.74, [0, -0.4, -0.4]], [0.82, [0, 0, 0]]]),
        rot("head", [[0, [16, 0, 0]], [0.28, [26, 14, 0]], [0.38, [30, 0, 0]], [0.42, [60, 0, 0]], [0.46, [30, 0, 0]], [0.5, [60, 6, 0]], [0.54, [30, 0, 0]], [0.6, [30, -8, 0]], [0.64, [60, -8, 0]], [0.7, [34, 0, 0]], [0.82, [-22, 0, 0]], [0.88, [-10, 0, 0]], [0.94, [-20, 0, 0]]]),
        rot("leg_r", [[0, [-6, 0, 0]], [0.05, [-46, 0, 0]], [0.1, [40, 0, 0]], [0.15, [-46, 0, 0]], [0.2, [40, 0, 0]], [0.28, [-14, 0, 0]], [0.36, [-34, 0, 0]], [0.74, [-34, 0, 0]], [0.82, [6, 0, 0]], [0.94, [6, 0, 0]]]),
        rot("leg_l", [[0, [-6, 0, 0]], [0.04, [-14, 0, 0]], [0.28, [-14, 0, 0]], [0.36, [-34, 0, 0]], [0.74, [-34, 0, 0]], [0.82, [6, 0, 0]], [0.94, [6, 0, 0]]]),
        rot("tail", [[0, [6, 0, 0]], [0.1, [6, 12, 0]], [0.2, [6, -12, 0]], [0.36, [16, 0, 0]], [0.74, [16, 0, 0]], [0.82, [0, 0, 0]]]),
        ...wings([0, 0], [0.08, 12], [0.2, 12], [0.3, 0]),
      ],
    },
    {
      // With each step the head shoots forward and then waits for the body to come after.
      name: "walk",
      loop: true,
      durationMillis: 560,
      tracks: [
        ...legs([[0, [-32, 0, 0]], [0.5, [32, 0, 0]], [0.75, [8, 0, 0]]], [[0, [32, 0, 0]], [0.25, [8, 0, 0]], [0.5, [-32, 0, 0]]]),
        pos("leg_r", [[0, [0, 0, 0]], [0.5, [0, 0, 0]], [0.75, [0, 0.7, 0]]]),
        pos("leg_l", [[0, [0, 0, 0]], [0.25, [0, 0.7, 0]], [0.5, [0, 0, 0]]]),
        pos("body", [[0, [0, 0.25, 0]], [0.25, [0, 0.5, 0]], [0.5, [0, 0.25, 0]], [0.75, [0, 0.5, 0]]]),
        rot("body", [[0, [3, 0, -5]], [0.5, [3, 0, 5]]]),
        pos("head", [[0, [0, 0.1, 1]], [0.38, [0, 0, -0.7]], [0.5, [0, 0.1, 1]], [0.88, [0, 0, -0.7]]]),
        rot("head", [[0, [6, 0, 5]], [0.38, [-6, 0, 0]], [0.5, [6, 0, -5]], [0.88, [-6, 0, 0]]]),
        rot("tail", [[0, [0, 9, 0]], [0.5, [0, -9, 0]]]),
        ...wings([0, 2]),
      ],
    },
    {
      // Off it goes, neck out, wings half open, from one foot to the other.
      name: "run",
      loop: true,
      durationMillis: 340,
      tracks: [
        ...legs([[0, [-58, 0, 0]], [0.5, [52, 0, 0]]], [[0, [52, 0, 0]], [0.5, [-58, 0, 0]]]),
        pos("body", [[0, [0, 0.3, 0]], [0.25, [0, 1.1, 0]], [0.5, [0, 0.3, 0]], [0.75, [0, 1.1, 0]]]),
        rot("body", [[0, [14, 5, -10]], [0.5, [14, -5, 10]]]),
        pos("head", [[0, [0, -0.3, 1]], [0.25, [0, -0.1, 0.5]], [0.5, [0, -0.3, 1]], [0.75, [0, -0.1, 0.5]]]),
        rot("head", [[0, [2, 0, 8]], [0.5, [2, 0, -8]]]),
        rot("tail", [[0, [10, 14, 0]], [0.5, [10, -14, 0]]]),
        ...wings([0, 68, 14], [0.25, 44, 14], [0.5, 68, 14], [0.75, 44, 14]),
      ],
    },
    {
      // Tall and stock-still on one foot, its head on one side and then on the other.
      name: "watch",
      loop: true,
      durationMillis: 4200,
      tracks: [
        rot("body", hold([-8, 0, 0])),
        pos("body", hold([0, 0.1, 0])),
        pos("head", hold([0, 0.7, 0.2])),
        rot("head", [[0, [8, 12, -28]], [0.42, [8, 12, -28]], [0.46, [4, -6, 0]], [0.52, [8, -14, 30]], [0.9, [8, -14, 30]], [0.95, [4, 6, 0]]]),
        rot("leg_l", hold([8, 0, 0])),
        rot("leg_r", [[0, [8, 0, 0]], [0.1, [8, 0, 0]], [0.16, [-34, 0, 0]], [0.44, [-34, 0, 0]], [0.5, [8, 0, 0]]]),
        pos("leg_r", [[0, [0, 0, 0]], [0.1, [0, 0, 0]], [0.16, [0, 0.8, 0]], [0.44, [0, 0.8, 0]], [0.5, [0, 0, 0]]]),
        rot("tail", hold([12, 0, 0])),
        ...wings([0, 0]),
      ],
    },
    {
      name: "rest",
      loop: true,
      durationMillis: 5200,
      tracks: [
        ...fluffed, ...wings([0, 15], [0.5, 19]),
        pos("body", [[0, [0, -1.5, 0]], [0.5, [0, -1.35, 0]]]),
        pos("head", hold([0, -0.9, -0.2])),
        rot("head", [[0, [-4, 0, 0]], [0.3, [-4, 0, 0]], [0.33, [-4, 30, 0]], [0.55, [-4, 30, 0]], [0.58, [0, -18, 8]], [0.85, [0, -18, 8]], [0.88, [-4, 0, 0]]]),
      ],
    },
    {
      // A ball of feathers with its beak in its back.
      name: "sleep",
      loop: true,
      durationMillis: 4400,
      tracks: [
        ...fluffed, ...wings([0, 19], [0.45, 25]),
        pos("body", [[0, [0, -1.5, 0]], [0.45, [0, -1.3, 0]]]),
        pos("head", hold([0, -1.3, -0.7])),
        rot("head", [[0, [12, 148, 0]], [0.45, [9, 148, 0]]]),
      ],
    },
  ];
}

export default {
  assetId: "animal.hen",
  version: 1,
  category: "animal",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Original design: a russet hen with a cream breast." },
  build,
} satisfies AssetSource;
