// The prototype creature: a small cream-furred, moss-mantled critter with a
// seedling growing from its head. Original Symbios design. Block-built rigid
// segments (body, head, eyes, sprout, arms, legs, tail) so every pose stays
// crisp voxels. ~1.06 m to the crown, 1.375 m to the sprout tip.
//
// Conventions (ADR 0003): faces +Z, +Y up, pivot between the feet. The
// creature's right side is -X. Eyes squash on Y for blinks (renderer), the
// sprout droops on Z with low energy (renderer), the head turns on Y for gaze.
import type { AssetSource, BuildContext, BuildResult, ClipDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const fur = c("fur.mid");
  const mantle = c("mantle.mid");

  // ---- body (torso + mantle). Joint at the hips, 3 voxels above the ground.
  const body = new Vol(ctx, [-6, 0, -6], [5, 6, 4]);
  body.box(-4, 0, -3, 3, 5, 2, fur);
  // Round the bottom edges.
  body.each((x, y, z) => (y === 0 && (x === -4 || x === 3 || z === -3 || z === 2) ? 0 : -1));
  body.each((x, y, z) => (y === 5 && (x === -4 || x === 3) && (z === -3 || z === 2) ? 0 : -1));
  // Belly patch.
  body.box(-2, 1, 2, 1, 4, 2, c("fur.belly"));
  body.box(-1, 0, 2, 0, 0, 2, c("fur.belly"));
  // Mossy mantle: a cape down the back with a jagged leafy hem...
  body.box(-4, 1, -4, 3, 5, -4, mantle);
  for (let x = -4; x <= 3; x++) if ((x & 1) === 0) body.set(x, 0, -4, c("mantle.dark"));
  // ...wrapping the sides of the shoulders...
  body.box(-5, 3, -4, -5, 5, -2, mantle);
  body.box(4, 3, -4, 4, 5, -2, mantle);
  // ...a collar ring and shoulder pads above the arms.
  for (let z = -4; z <= 3; z++)
    for (let x = -5; x <= 4; x++) if (x === -5 || x === 4 || z === -4 || z === 3) body.set(x, 5, z, mantle);
  body.box(-6, 5, -2, -5, 5, 1, mantle);
  body.box(4, 5, -2, 5, 5, 1, mantle);
  // A folded neckerchief, knotted off-centre so the creature reads even in a small portrait.
  body.box(-4, 4, 3, 3, 5, 3, c("scarf.rust"));
  body.box(2, 3, 3, 3, 4, 4, c("scarf.sun"));
  body.box(3, 1, 3, 4, 2, 3, c("scarf.rust"));
  // Little leaf sprigs on the cape.
  body.set(-2, 4, -5, c("sprout.mid"));
  body.set(-2, 5, -5, c("sprout.dark"));
  body.set(1, 3, -5, c("sprout.mid"));
  body.set(2, 3, -5, c("sprout.dark"));

  // ---- head. Joint at the neck (top of the torso). Big, round, expressive.
  const head = new Vol(ctx, [-8, 0, -5], [7, 8, 6]);
  head.box(-5, 0, -4, 4, 7, 4, fur);
  head.each((x, y, z) => {
    const ex = (x === -5 || x === 4 ? 1 : 0) + (y === 0 || y === 7 ? 1 : 0) + (z === -4 || z === 4 ? 1 : 0);
    return ex >= 2 ? 0 : -1;
  });
  // Shade under the jaw, lighter crown.
  head.each((x, y, z, col) => (y <= 1 && z < 4 && col === c("fur.mid") ? c("fur.shade") : -1));
  // Muzzle and nose.
  head.box(-2, 1, 4, 1, 2, 5, c("fur.belly"));
  head.box(-1, 2, 5, 0, 2, 5, c("nose.mid"));
  head.set(-1, 1, 5, c("fur.shade"));
  head.set(0, 1, 5, c("fur.shade"));
  // Cheeks.
  head.box(-4, 2, 4, -3, 2, 4, c("cheek.blush"));
  head.box(2, 2, 4, 3, 2, 4, c("cheek.blush"));
  // Eye sockets (the eye parts fill them; the lids show when they squash).
  head.box(-4, 3, 4, -3, 5, 4, 0);
  head.box(2, 3, 4, 3, 5, 4, 0);
  head.box(-4, 3, 3, -3, 5, 3, c("fur.shade"));
  head.box(2, 3, 3, 3, 5, 3, c("fur.shade"));
  // Brow tufts.
  head.box(-4, 6, 4, -3, 6, 4, c("fur.belly"));
  head.box(2, 6, 4, 3, 6, 4, c("fur.belly"));
  // Soft rounded ears with blush insides, angled out and down.
  for (const s of [-1, 1]) {
    const ox = s < 0 ? -6 : 5;
    head.box(ox, 4, -2, ox, 6, 1, c("fur.shade"));
    head.box(ox + s, 3, -2, ox + s, 5, 0, c("fur.shade"));
    head.set(ox + s * 2, 3, -1, c("fur.shade"));
    head.box(ox, 5, 1, ox, 5, 1, c("cheek.blush"));
    head.set(ox + s, 4, 0, c("cheek.blush"));
  }
  // A small fur tuft at the back of the crown.
  head.box(-1, 7, -3, 0, 7, -2, c("fur.mid"));

  // ---- eyes: 2x3, dark with a catch-light; joint at their centre so a Y squash blinks.
  const eye = () => {
    const v = new Vol(ctx, [-1, 0, 0], [0, 2, 0]);
    v.box(-1, 0, 0, 0, 2, 0, c("eye.dark"));
    v.set(-1, 2, 0, c("eye.shine"));
    return v;
  };

  // ---- sprout: a seedling with two leaves; joint at the stem base.
  const sprout = new Vol(ctx, [-3, 0, 0], [3, 4, 0]);
  sprout.box(0, 0, 0, 0, 2, 0, c("sprout.dark"));
  for (const s of [-1, 1]) {
    sprout.box(s, 2, 0, s * 2, 2, 0, c("sprout.mid"));
    sprout.box(s, 3, 0, s * 3, 3, 0, c("sprout.mid"));
    sprout.box(s * 2, 4, 0, s * 3, 4, 0, c("sprout.mid"));
    sprout.set(s, 2, 0, c("sprout.dark"));
  }

  // ---- short sleeves with a block mitten at the wrist; joint at the shoulder.
  const arm = () => {
    const v = new Vol(ctx, [-1, -4, -1], [1, -1, 1]);
    v.box(-1, -2, -1, 0, -1, 0, c("mantle.dark"));
    v.box(-1, -4, -1, 1, -3, 1, c("fur.mid"));
    v.box(-1, -4, -1, 0, -4, 0, c("paw.mid"));
    v.set(-1, -1, -1, c("fur.shade"));
    v.set(0, -1, -1, c("fur.shade"));
    return v;
  };

  // ---- legs: 3x3x3 with a toe; joint at the hip.
  const leg = () => {
    const v = new Vol(ctx, [0, -3, 0], [2, -1, 3]);
    v.box(0, -2, 0, 2, -1, 2, c("fur.shade"));
    v.box(0, -3, 0, 2, -3, 3, c("paw.mid"));
    v.set(0, -3, 0, 0);
    v.set(2, -3, 0, 0);
    v.box(0, -3, 3, 0, -3, 3, 0);
    v.box(2, -3, 3, 2, -3, 3, 0);
    return v;
  };

  // ---- tail: a mossy tuft.
  const tail = new Vol(ctx, [-1, 0, -3], [0, 2, 0]);
  tail.box(-1, 0, -1, 0, 1, 0, mantle);
  tail.box(-1, 1, -2, 0, 2, -2, c("mantle.light"));
  tail.set(-1, 2, -3, c("sprout.mid"));

  return {
    parts: [
      body.part("body", {
        at: [0, 3, 0],
        children: [
          head.part("head", {
            at: [0, 6, 0],
            children: [
              eye().part("eye_r", { at: [-3, 4.5, 4] }, [0, 1.5, 0]),
              eye().part("eye_l", { at: [3, 4.5, 4] }, [0, 1.5, 0]),
              sprout.part("sprout", { at: [0, 8, 0.5], sway: { fromY: 1, ramp: 4 } }, [0.5, 0, 0.5]),
            ],
          }),
          arm().part("arm_r", { at: [-5, 5, 0] }),
          arm().part("arm_l", { at: [5, 5, 0] }),
          leg().part("leg_r", { at: [-2.5, 0, 0] }, [1.5, 0, 1.5]),
          leg().part("leg_l", { at: [2.5, 0, 0] }, [1.5, 0, 1.5]),
          tail.part("tail", { at: [0, 1, -5] }, [0, 0, 0]),
        ],
      }),
    ],
    clips: clips(),
    attachments: [
      { name: "hand_r", at: [-5, 4, 1.5] as [number, number, number], yaw: 0 },
      { name: "head", at: [0, 17, 0.5] as [number, number, number], yaw: 0 },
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
        pos("body", hold([0, -1.4, 0])),
        rot("body", hold([34, 0, 0])),
        rot("leg_l", hold([-52, 0, 6])),
        rot("leg_r", hold([-52, 0, -6])),
        rot("head", [[0, [18, 0, 0]], [0.5, [28, 0, 0]]]),
        rot("arm_r", hold([-58, 0, -10])),
        rot("arm_l", hold([-58, 0, 10])),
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
      // Planting, watering, crafting: a tamping, digging motion.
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
  version: 1,
  category: "creature",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Original design: moss-mantled sprout critter." },
  build,
} satisfies AssetSource;
