// A small shaggy stray, as long as a sheep and a good deal lower: ginger, with a light muzzle, belly and
// socks, a dark patch on its back, one ear up and one folded over.
//
// The clips hold its tail and its ears where a calm dog has them. How it feels comes on top of that: the
// viewer lowers them, lays them back or lets the tail wag (render/dog.ts). It also shuts the eyes.
import type { AssetSource, BuildContext, BuildResult, ClipDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { hold, type K, pos, rot, type V3, Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const ginger = c("roof.light"), sunny = c("scarf.sun"), shade = c("hull.light");
  const cream = c("cloth.cream"), pale = c("sand.light"), dark = c("hood.lining"), black = c("eye.dark");
  /** Ginger in soft locks, lit along the back and darker below. */
  const locks = ctx.ramp(["roof.light", "roof.light", "scarf.sun"], 5, 2);
  const lock = typeof locks === "number" ? () => locks : locks;
  const coat = (light: number, low: number) => (x: number, y: number, z: number) => (y >= light ? sunny : y <= low ? shade : lock(x, y, z));

  // Two halves, so that it can curl up and sit down: the chest with the neck, and the hips.
  const chest = new Vol(ctx, [-5, -3, -1], [4, 4, 8]);
  chest.box(-3, -2, 0, 2, 2, 5, coat(2, -1));
  chest.box(-2, 3, 1, 1, 3, 5, sunny);
  chest.box(-2, -3, 1, 1, -3, 5, pale);
  // The ruff: a light bib that hangs in tufts between the fore legs.
  chest.box(-3, -2, 6, 2, 1, 6, cream);
  chest.box(-2, -1, 7, 1, 0, 7, cream);
  chest.box(-4, 0, 3, 3, 1, 5, lock);
  chest.box(-4, 1, 1, -4, 1, 2, lock);
  chest.box(3, 1, 1, 3, 1, 2, lock);
  chest.set(-2, -3, 6, cream);
  chest.set(1, -3, 6, cream);

  const hips = new Vol(ctx, [-4, -4, -8], [3, 4, 1]);
  hips.box(-3, -2, -6, 2, 2, 0, coat(2, -1));
  hips.box(-2, -1, -7, 1, 1, -7, lock);
  hips.box(-2, -3, -4, 1, -3, 0, pale);
  hips.box(-1, 3, -4, 0, 3, -1, sunny);
  // Long hair hangs from its flanks.
  for (const [x, z] of [[-3, -1], [-3, -3], [2, -2], [2, 0]] as const) hips.set(x, -3, z, shade);
  // The patch: over the back and down its left side.
  hips.each((x, y, z) => (z >= -5 && z <= -1 && y >= (x > 0 ? 0 : 2) && !(z === -5 && y < 2) ? dark : -1));

  const head = new Vol(ctx, [-6, -1, -1], [5, 9, 9]);
  head.box(-4, 1, 0, 3, 5, 5, lock);
  head.box(-3, 0, 0, 2, 0, 5, shade);
  head.box(-3, 6, 0, 2, 6, 5, sunny);
  // Shaggy cheeks, and a tuft that no comb has ever seen.
  head.box(-5, 0, 2, -5, 2, 3, lock);
  head.box(4, 0, 2, 4, 2, 3, lock);
  head.box(-4, 0, 3, -4, 0, 4, pale);
  head.box(3, 0, 3, 3, 0, 4, pale);
  head.box(-1, 7, 2, 0, 7, 5, sunny);
  head.set(-1, 7, 6, sunny);
  head.set(0, 8, 4, sunny);
  // A light face: cheeks, muzzle and a blaze up between the eyes.
  head.box(-3, 0, 5, 2, 1, 5, cream);
  head.box(-2, 2, 5, 1, 2, 5, cream);
  head.box(-1, 3, 5, 0, 6, 5, cream);
  head.box(-2, 1, 6, 1, 2, 8, cream);
  head.box(-1, 2, 8, 0, 3, 9, black);
  // The eyes are parts of their own.
  for (const x of [-4, 2]) head.box(x, 2, 5, x + 1, 4, 5, 0);
  // The back of its head is shaggy too.
  head.box(-3, 1, -1, -2, 3, -1, lock);
  head.box(1, 2, -1, 2, 4, -1, lock);

  const eye = new Vol(ctx, [0, -1, 0], [1, 1, 0]);
  eye.box(0, -1, 0, 1, 1, 0, black);
  eye.set(0, 1, 0, c("eye.glint"));

  const jaw = new Vol(ctx, [-2, -1, 0], [1, 0, 3]);
  jaw.box(-2, -1, 0, 1, -1, 2, pale);
  // Shut away behind the teeth, until it hangs out.
  const tongue = new Vol(ctx, [-1, 0, 0], [0, 0, 1]);
  tongue.box(-1, 0, 0, 0, 0, 1, c("cheek.blush"));

  const earUp = new Vol(ctx, [-1, 0, -1], [1, 5, 0]);
  earUp.box(-1, 0, -1, 1, 1, 0, ginger);
  earUp.box(-1, 2, -1, 0, 3, 0, ginger);
  earUp.box(-1, 4, -1, -1, 4, 0, shade);
  earUp.box(0, 0, 0, 0, 1, 0, c("cheek.blush"));
  earUp.set(-1, 2, 0, c("cheek.blush"));
  // The other one rises a little too, and then folds over and hangs down beside its cheek.
  const earOver = new Vol(ctx, [-2, -4, -2], [2, 1, 2]);
  earOver.box(-2, 0, -1, 0, 0, 1, dark);
  earOver.box(-1, 1, -1, 1, 1, 1, dark);
  earOver.box(1, -2, -1, 1, 0, 1, dark);
  earOver.box(1, -3, 0, 1, -3, 1, dark);

  const fore = new Vol(ctx, [-1, -5, -1], [0, 1, 1]);
  fore.box(-1, -3, -1, 0, 1, 0, lock);
  fore.box(-1, -5, -1, 0, -3, 0, cream);
  fore.box(-1, -5, 1, 0, -5, 1, cream);
  const hind = new Vol(ctx, [-1, -5, -3], [0, 2, 2]);
  hind.box(-1, -2, -2, 0, 1, 1, lock);
  hind.box(-1, -3, -2, 0, -3, 0, shade);
  hind.box(-1, -5, -2, 0, -4, -1, cream);
  hind.box(-1, -5, 0, 0, -5, 0, cream);

  // A plume in two parts.
  const tail = new Vol(ctx, [-2, -1, -4], [1, 2, 0]);
  tail.box(-1, 0, -3, 0, 1, 0, ginger);
  tail.box(-2, -1, -3, 1, 1, -2, lock);
  const tip = new Vol(ctx, [-2, -2, -5], [1, 2, 0]);
  tip.box(-2, -1, -2, 1, 1, 0, lock);
  tip.box(-1, 2, -2, 0, 2, -1, sunny);
  tip.box(-1, -1, -4, 0, 1, -3, cream);

  return {
    parts: [
      // The viewer darkens the ground under these, before and behind.
      { name: "sole_l", at: [0, 0, 4] },
      { name: "sole_r", at: [0, 0, -4] },
      chest.part("body", {
        at: [0, 6, 0],
        children: [
          head.part("head", {
            at: [0, 2, 5],
            children: [
              eye.part("eye_r", { at: [-4, 3.5, 5] }, [0, 0.5, 0]),
              eye.part("eye_l", { at: [2, 3.5, 5] }, [0, 0.5, 0]),
              earUp.part("ear_r", { at: [-3, 6, 2] }),
              earOver.part("ear_l", { at: [3, 6, 2] }),
              jaw.part("jaw", { at: [0, 1, 6], children: [tongue.part("tongue")] }),
              // What it carries hangs here, between its teeth.
              { name: "mouth", at: [0, 0.7, 8.4] },
            ],
          }),
          // A little off the flanks, so that no two faces lie in one plane.
          fore.part("fore_r", { at: [-2.85, -1, 4] }),
          fore.part("fore_l", { at: [2.85, -1, 4] }),
          hips.part("hips", {
            children: [
              hind.part("hind_r", { at: [-3.1, -1, -4] }),
              hind.part("hind_l", { at: [3.1, -1, -4] }),
              tail.part("tail", { at: [0, 1, -6], children: [tip.part("tail_tip", { at: [0, 0, -3] })] }),
            ],
          }),
        ],
      }),
    ],
    clips: clips(),
  };
}

type Track = ClipDef["tracks"][number];
/** Evenly spread over the loop, or one turn for all of it. */
const turn = (part: string, ...turns: V3[]): Track => rot(part, turns.map((v, i): K => [i / turns.length, v]));
const legs = (fore: V3, hind: V3): Track[] => [turn("fore_r", fore), turn("fore_l", fore), turn("hind_r", hind), turn("hind_l", hind)];

/** The tail of a dog that thinks of nothing: out behind it and a little up. The ears are as they grew, and the mouth is shut. */
const calm = [turn("tail", [24, -5, 0], [24, 5, 0]), turn("tail_tip", [24, 0, 0]), ...face()];
function face(jaw = 0, ears = 0): Track[] {
  return [turn("ear_r", [ears, 0, 0]), turn("ear_l", [ears, 0, 0]), turn("jaw", [jaw, 0, 0])];
}
const straight = turn("hips", [0, 0, 0]);

/** On its rump: the chest up, the fore legs straight under it and the hind paws out before it. */
const seated = [
  pos("body", hold([0, -0.4, 0])),
  turn("hips", [-19, 0, 0]),
  ...legs([26, 0, 0], [-40, 0, 0]),
  pos("fore_r", hold([0, -1.5, 0])), pos("fore_l", hold([0, -1.5, 0])),
  turn("tail", [46, -14, 0], [46, 14, 0]), turn("tail_tip", [14, 0, 0]),
];
/** On its belly, the fore legs out before it and the hind ones drawn up beside it. */
const lying = [
  pos("body", hold([0, -3, 0])),
  pos("fore_r", hold([0, -1, 0])), pos("fore_l", hold([0, -1, 0])),
  ...legs([-88, 0, 0], [-86, 0, 0]),
];

function clips(): ClipDef[] {
  return [
    {
      name: "idle",
      loop: true,
      durationMillis: 3600,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.5, [0, -0.15, 0]]]),
        rot("head", [[0, [0, 0, 0]], [0.35, [-3, 10, 3]], [0.6, [2, -6, 0]]]),
        straight, ...calm, ...legs([0, 0, 0], [0, 0, 0]),
      ],
    },
    {
      // Wide awake and stock-still, a fore paw half raised, and after a while its head goes to one side.
      name: "watch",
      loop: true,
      durationMillis: 5200,
      tracks: [
        pos("body", [[0, [0, 0.45, 0]], [0.5, [0, 0.35, 0]]]),
        turn("body", [-3, 0, 0]),
        pos("head", hold([0, 0.6, 0])),
        rot("head", [[0, [-2, 0, 0]], [0.38, [-2, 0, 0]], [0.44, [2, 4, 20]], [0.68, [2, 4, 20]], [0.74, [-2, 0, 0]]]),
        straight, turn("tail", [30, 0, 0]), turn("tail_tip", [26, 0, 0]), ...face(),
        rot("fore_r", [[0, [3, 0, 0]], [0.1, [3, 0, 0]], [0.16, [-42, 0, 0]], [0.36, [-38, 0, 0]], [0.42, [3, 0, 0]]]),
        turn("fore_l", [3, 0, 0]), turn("hind_r", [3, 0, 0]), turn("hind_l", [3, 0, 0]),
      ],
    },
    {
      // The legs across from each other swing together, 0.6 m a cycle. The viewer scales it with the speed.
      name: "walk",
      loop: true,
      durationMillis: 540,
      tracks: [
        pos("body", [[0, [0, 0.1, 0]], [0.25, [0, 0.5, 0]], [0.5, [0, 0.1, 0]], [0.75, [0, 0.5, 0]]]),
        turn("body", [0, 2, -1.5], [0, 0, 0], [0, -2, 1.5], [0, 0, 0]),
        turn("hips", [0, -5, 3], [0, 0, 0], [0, 5, -3], [0, 0, 0]),
        turn("head", [3, -2, 1], [6, 0, 0], [3, 2, -1], [6, 0, 0]),
        turn("fore_r", [-26, 0, 0], [4, 0, 0], [26, 0, 0], [-10, 0, 0]),
        turn("fore_l", [26, 0, 0], [-10, 0, 0], [-26, 0, 0], [4, 0, 0]),
        turn("hind_r", [26, 0, 0], [-10, 0, 0], [-26, 0, 0], [4, 0, 0]),
        turn("hind_l", [-26, 0, 0], [4, 0, 0], [26, 0, 0], [-10, 0, 0]),
        turn("tail", [30, -8, 0], [30, 8, 0]), turn("tail_tip", [22, 0, 0]),
        turn("ear_r", [0, 0, 0], [-6, 0, 0], [0, 0, 0], [-6, 0, 0]),
        turn("ear_l", [0, 0, 0], [12, 0, 0], [0, 0, 0], [12, 0, 0]),
        turn("jaw", [0, 0, 0]),
      ],
    },
    {
      // A gallop, 1.5 m a bound: stretched out in the air, then all four paws gathered under it.
      name: "run",
      loop: true,
      durationMillis: 420,
      tracks: [
        pos("body", [[0, [0, 2.6, 0]], [0.2, [0, 1.3, 0]], [0.35, [0, 0.5, 0]], [0.55, [0, 1.5, 0]], [0.72, [0, 0.7, 0]]]),
        turn("body", [-2, 0, 0], [7, 0, 0], [3, 0, 0], [-9, 0, 0]),
        turn("hips", [8, 0, 0], [-4, 0, 0], [-26, 0, 0], [-6, 0, 0]),
        turn("head", [2, 0, 0], [-6, 0, 0], [-4, 0, 0], [7, 0, 0]),
        rot("fore_r", [[0, [-66, 0, 0]], [0.25, [-8, 0, 0]], [0.45, [48, 0, 0]], [0.7, [20, 0, 0]]]),
        rot("fore_l", [[0, [-58, 0, 0]], [0.18, [-30, 0, 0]], [0.5, [54, 0, 0]], [0.75, [4, 0, 0]]]),
        rot("hind_r", [[0, [62, 0, 0]], [0.25, [30, 0, 0]], [0.5, [-50, 0, 0]], [0.75, [4, 0, 0]]]),
        rot("hind_l", [[0, [56, 0, 0]], [0.3, [10, 0, 0]], [0.55, [-54, 0, 0]], [0.8, [16, 0, 0]]]),
        turn("tail", [26, 0, 0], [40, 0, 0], [46, 0, 0], [30, 0, 0]), turn("tail_tip", [-4, 0, 0], [14, 0, 0], [22, 0, 0], [4, 0, 0]),
        turn("ear_r", [-34, 0, 0], [-8, 0, 0], [-22, 0, 0], [-44, 0, 0]),
        turn("ear_l", [24, 0, 0], [-6, 0, 0], [10, 0, 0], [30, 0, 0]),
        turn("jaw", [0, 0, 0]),
      ],
    },
    {
      name: "sit",
      loop: true,
      durationMillis: 6400,
      tracks: [
        ...seated, ...face(),
        rot("body", [[0, [-26, 0, 0]], [0.5, [-27, 0, 0]]]),
        rot("head", [[0, [22, 0, 0]], [0.16, [22, -14, 0]], [0.32, [22, 0, 0]], [0.46, [24, 0, 0]], [0.52, [26, 0, -20]], [0.72, [26, 0, -20]], [0.78, [22, 0, 0]]]),
      ],
    },
    {
      name: "rest",
      loop: true,
      durationMillis: 7000,
      tracks: [
        ...lying, straight, ...face(),
        pos("head", [[0, [0, -0.6, 0]], [0.5, [0, -0.9, 0]]]),
        rot("body", [[0, [0, 0, 0]], [0.5, [-1, 0, 0]]]),
        rot("head", [[0, [0, 0, 0]], [0.25, [-3, 14, 2]], [0.5, [3, 4, 0]], [0.75, [0, -12, -3]]]),
        turn("tail", [6, 34, 0], [6, 40, 0]), turn("tail_tip", [0, 30, 0]),
      ],
    },
    {
      // Curled up, its nose in the plume of its tail. It breathes slowly, and sometimes an ear twitches.
      name: "sleep",
      loop: true,
      durationMillis: 4600,
      tracks: [
        pos("body", hold([1.5, -3, 0])),
        rot("body", [[0, [0, 0, 0]], [0.45, [0, 0, -2]]]),
        rot("hips", [[0, [0, 58, 0]], [0.45, [0, 58, 2]]]),
        pos("head", hold([0, -4.6, -1.5])),
        rot("head", [[0, [2, -82, 0]], [0.45, [0, -82, 2]]]),
        turn("fore_r", [0, 0, -84]), turn("fore_l", [0, 0, -84]),
        pos("fore_r", hold([0, -1, 0.5])), pos("fore_l", hold([-1.5, -1, -2])),
        turn("hind_r", [-86, 0, 0]), turn("hind_l", [-86, 0, 0]),
        turn("tail", [-4, 66, 0]), turn("tail_tip", [0, 52, 0]), pos("tail", hold([0, -1.6, 0])),
        rot("ear_r", [[0, [-26, 0, 0]], [0.78, [-26, 0, 0]], [0.81, [-6, 0, 0]], [0.84, [-30, 0, 0]], [0.88, [-26, 0, 0]]]),
        turn("ear_l", [0, 0, 0]), turn("jaw", [0, 0, 0]),
      ],
    },
    {
      // The paws a little apart and the nose in it, with quick bites and one long gulp.
      name: "eat",
      loop: true,
      durationMillis: 1900,
      tracks: [
        pos("body", hold([0, 0, -0.5])),
        turn("body", [13, 0, 0]),
        turn("hips", [-10, 0, 0]),
        pos("head", hold([0, 0.4, 0])),
        rot("head", [[0, [36, 0, 0]], [0.1, [42, 2, 0]], [0.2, [36, 0, 0]], [0.3, [42, -3, 0]], [0.4, [36, 0, 0]], [0.5, [42, 0, 4]], [0.62, [24, 0, 0]], [0.74, [22, 0, 0]], [0.86, [40, 0, 0]]]),
        rot("jaw", [[0, [18, 0, 0]], [0.1, [0, 0, 0]], [0.2, [18, 0, 0]], [0.3, [0, 0, 0]], [0.4, [18, 0, 0]], [0.5, [0, 0, 0]], [0.6, [10, 0, 0]], [0.66, [0, 0, 0]], [0.72, [10, 0, 0]], [0.8, [2, 0, 0]]]),
        turn("ear_r", [-14, 0, 0]), turn("ear_l", [0, 0, 0]),
        turn("fore_r", [-26, 0, 5]), turn("fore_l", [-26, 0, -5]), pos("fore_r", hold([0, 1, 0])), pos("fore_l", hold([0, 1, 0])), turn("hind_r", [-2, 0, 0]), turn("hind_l", [-2, 0, 0]),
        turn("tail", [20, -10, 0], [20, 10, 0]), turn("tail_tip", [20, 0, 0]),
      ],
    },
    {
      // Twice, from the chest: the fore paws leave the ground a little with each.
      name: "bark",
      loop: false,
      durationMillis: 1100,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.06, [0, -0.5, -0.4]], [0.14, [0, 0.7, 0.6]], [0.26, [0, 0, 0]], [0.42, [0, -0.5, -0.4]], [0.5, [0, 0.7, 0.6]], [0.62, [0, 0, 0]], [1, [0, 0, 0]]]),
        rot("body", [[0, [0, 0, 0]], [0.06, [3, 0, 0]], [0.14, [-9, 0, 0]], [0.26, [0, 0, 0]], [0.42, [3, 0, 0]], [0.5, [-9, 0, 0]], [0.62, [0, 0, 0]], [1, [0, 0, 0]]]),
        rot("head", [[0, [0, 0, 0]], [0.06, [8, 0, 0]], [0.14, [-15, 0, 0]], [0.26, [0, 0, 0]], [0.42, [8, 0, 0]], [0.5, [-15, 0, 0]], [0.62, [0, 0, 0]], [1, [0, 0, 0]]]),
        rot("jaw", [[0, [0, 0, 0]], [0.08, [4, 0, 0]], [0.14, [34, 0, 0]], [0.22, [22, 0, 0]], [0.28, [2, 0, 0]], [0.44, [4, 0, 0]], [0.5, [34, 0, 0]], [0.58, [22, 0, 0]], [0.66, [0, 0, 0]], [1, [0, 0, 0]]]),
        straight, turn("tail", [38, 0, 0]), turn("tail_tip", [30, 0, 0]), turn("ear_r", [6, 0, 0]), turn("ear_l", [0, 0, 0]),
        turn("hind_r", [0, 0, 0]), turn("hind_l", [0, 0, 0]),
        rot("fore_r", [[0, [0, 0, 0]], [0.14, [-14, 0, 0]], [0.26, [0, 0, 0]], [0.5, [-14, 0, 0]], [0.62, [0, 0, 0]], [1, [0, 0, 0]]]),
        rot("fore_l", [[0, [0, 0, 0]], [0.14, [-6, 0, 0]], [0.26, [0, 0, 0]], [0.5, [-6, 0, 0]], [0.62, [0, 0, 0]], [1, [0, 0, 0]]]),
      ],
    },
    {
      // Seated, leaning into the paw that strokes it and pushing its head up under it.
      name: "stroked",
      loop: true,
      durationMillis: 1500,
      tracks: [
        ...seated,
        turn("body", [-26, 0, 3], [-24, 0, 5]),
        // Its head sinks between its shoulders under the paw, and comes up again to meet it.
        pos("head", [[0, [0, -2, 0]], [0.3, [0, -1.4, 0]], [0.65, [0, -2.3, 0]]]),
        rot("head", [[0, [18, 3, 5]], [0.3, [12, 0, 9]], [0.65, [22, -3, 3]]]),
        turn("ear_r", [-42, 0, 0], [-30, 0, 0]), turn("ear_l", [-16, 0, 0]), turn("jaw", [4, 0, 0]),
      ],
    },
    {
      // Come and play: down in front, the rump up in the air, and a hop to one side.
      name: "bow",
      loop: false,
      durationMillis: 1500,
      tracks: [
        pos("body", [[0, [0, 0, 0]], [0.16, [0, -0.8, -0.5]], [0.5, [0, -0.9, -0.5]], [0.62, [0, 1.2, 0]], [0.74, [0, 0, 0]], [1, [0, 0, 0]]]),
        rot("body", [[0, [0, 0, 0]], [0.16, [24, 0, 0]], [0.5, [22, 0, 0]], [0.62, [-6, 8, 0]], [0.74, [0, 0, 0]], [1, [0, 0, 0]]]),
        rot("head", [[0, [0, 0, 0]], [0.16, [-24, 0, 0]], [0.3, [-24, 10, 0]], [0.5, [-22, -8, 0]], [0.62, [0, 0, 0]], [1, [0, 0, 0]]]),
        turn("hips", [0, 0, 0]),
        rot("fore_r", [[0, [0, 0, 0]], [0.1, [-70, 0, 0]], [0.16, [-90, 0, 0]], [0.5, [-88, 0, 0]], [0.62, [-20, 0, 0]], [0.74, [0, 0, 0]], [1, [0, 0, 0]]]),
        rot("fore_l", [[0, [0, 0, 0]], [0.1, [-70, 0, 0]], [0.16, [-90, 0, 0]], [0.5, [-88, 0, 0]], [0.62, [-20, 0, 0]], [0.74, [0, 0, 0]], [1, [0, 0, 0]]]),
        rot("hind_r", [[0, [0, 0, 0]], [0.16, [-24, 0, 0]], [0.5, [-22, 0, 0]], [0.62, [14, 0, 0]], [0.74, [0, 0, 0]], [1, [0, 0, 0]]]),
        rot("hind_l", [[0, [0, 0, 0]], [0.16, [-24, 0, 0]], [0.5, [-22, 0, 0]], [0.62, [14, 0, 0]], [0.74, [0, 0, 0]], [1, [0, 0, 0]]]),
        rot("jaw", [[0, [0, 0, 0]], [0.2, [14, 0, 0]], [0.5, [14, 0, 0]], [0.74, [0, 0, 0]], [1, [0, 0, 0]]]),
        turn("tail", [44, 0, 0]), turn("tail_tip", [26, 0, 0]), turn("ear_r", [0, 0, 0]), turn("ear_l", [0, 0, 0]),
      ],
    },
    {
      // Out of the water: it shakes itself from the ears to the tail.
      name: "shake",
      loop: false,
      durationMillis: 1500,
      tracks: [
        shaken("head", 24, 0), shaken("body", 13, 0.05), shaken("hips", 16, 0.1),
        pos("body", hold([0, -0.4, 0])), pos("head", hold([0, -0.5, 0])),
        shaken("tail", 26, 0.15, 14), turn("tail_tip", [10, 0, 0]),
        shaken("ear_r", 30, 0.03), shaken("ear_l", 30, 0.03), turn("jaw", [0, 0, 0]),
        turn("fore_r", [0, 0, 10]), turn("fore_l", [0, 0, -10]), turn("hind_r", [0, 0, 10]), turn("hind_l", [0, 0, -10]),
      ],
    },
  ];
}

/** Rolled from side to side, `degrees` far at the height of it, a little `later` the farther back. */
function shaken(part: string, degrees: number, later: number, up = 0): Track {
  const keys: K[] = [];
  for (let i = 0; i <= 14; i++) {
    const t = i / 14, on = Math.max(0, Math.min(1, (t - later) / 0.8));
    keys.push([t, [up, 0, i === 14 ? 0 : (i % 2 ? 1 : -1) * degrees * Math.sin(Math.PI * on)]]);
  }
  return rot(part, keys);
}

export default {
  assetId: "animal.dog",
  version: 1,
  category: "animal",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Original design: a ginger stray with one ear folded." },
  build,
} satisfies AssetSource;
