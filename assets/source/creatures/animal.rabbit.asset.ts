// A brown rabbit, two hands long, with a white tail. It hops rather than walks.
import type { AssetSource, BuildContext, BuildResult, ClipDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { hold, pos, rot, Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const coat = ctx.ramp(["driftwood.mid", "driftwood.mid", "driftwood.dark"], 7, 2);
  const body = new Vol(ctx, [-2, -1, -4], [1, 3, 2]);
  body.box(-2, 0, -3, 1, 2, 2, coat);
  body.box(-1, 3, -3, 0, 3, 0, coat);
  body.box(-2, 0, -4, 1, 1, -4, coat);
  body.box(-1, -1, -2, 0, -1, 2, c("driftwood.light"));
  const tail = new Vol(ctx, [-1, 0, -1], [0, 1, 0]);
  tail.box(-1, 0, -1, 0, 1, 0, c("cloth.cream"));

  const head = new Vol(ctx, [-2, -1, 0], [1, 2, 4]);
  head.box(-2, 0, 0, 1, 2, 2, coat);
  head.box(-1, 0, 3, 0, 1, 3, c("driftwood.light"));
  head.set(-1, 1, 4, c("cheek.blush"));
  head.set(0, 1, 4, c("cheek.blush"));
  head.box(-1, -1, 1, 0, -1, 2, c("driftwood.light"));
  for (const x of [-2, 1]) head.set(x, 1, 2, c("eye.dark"));
  const ear = new Vol(ctx, [0, 0, 0], [0, 4, 1]);
  ear.box(0, 0, 0, 0, 4, 1, c("driftwood.dark"));
  ear.box(0, 1, 1, 0, 3, 1, c("cheek.blush"));

  const fore = new Vol(ctx, [0, -2, 0], [0, 0, 1]);
  fore.box(0, -2, 0, 0, 0, 0, coat);
  fore.set(0, -2, 1, c("driftwood.light"));
  const hind = new Vol(ctx, [0, -2, -1], [0, 1, 2]);
  hind.box(0, -1, -1, 0, 1, 1, c("driftwood.dark"));
  hind.box(0, -2, -1, 0, -2, 2, c("driftwood.light"));
  return {
    parts: [
      body.part("body", {
        at: [0, 2, 0],
        children: [
          // The viewer darkens the ground under this, less so in a leap.
          { name: "sole_l", at: [0, -2, -1] },
          tail.part("tail", { at: [0, 1, -4] }),
          head.part("head", {
            at: [0, 2, 2],
            children: [ear.part("ear_r", { at: [-2, 3, 0] }), ear.part("ear_l", { at: [1, 3, 0] })],
          }),
          fore.part("fore_r", { at: [-2, 0, 1] }),
          fore.part("fore_l", { at: [1, 0, 1] }),
          hind.part("hind_r", { at: [-3, 0, -2] }),
          hind.part("hind_l", { at: [2, 0, -2] }),
        ],
      }),
    ],
    clips: clips(),
  };
}

const both = (part: string, make: (part: string) => ClipDef["tracks"][number]) => [make(`${part}_r`), make(`${part}_l`)];
const loaf = [
  pos("body", hold([0, -1, 0])),
  ...both("fore", (p) => rot(p, hold([-70, 0, 0]))),
  ...both("hind", (p) => rot(p, hold([0, 0, 0]))),
];
/** One hop a cycle: gather, spring `up` voxels, land on the fore paws. */
const hop = (up: number, reach: number): ClipDef["tracks"] => [
  pos("body", [[0, [0, 0, 0]], [0.12, [0, -0.5, 0]], [0.4, [0, up, 0]], [0.7, [0, 0.3, 0]], [0.8, [0, 0, 0]]]),
  rot("body", [[0, [0, 0, 0]], [0.12, [-6, 0, 0]], [0.3, [-reach / 3, 0, 0]], [0.55, [reach / 3, 0, 0]], [0.8, [0, 0, 0]]]),
  ...both("fore", (p) => rot(p, [[0, [0, 0, 0]], [0.3, [-reach, 0, 0]], [0.6, [-reach / 2, 0, 0]], [0.8, [0, 0, 0]]])),
  ...both("hind", (p) => rot(p, [[0, [0, 0, 0]], [0.3, [reach, 0, 0]], [0.6, [-reach / 2, 0, 0]], [0.8, [0, 0, 0]]])),
];

function clips(): ClipDef[] {
  return [
    {
      // Sitting up, ears turning.
      name: "idle",
      loop: true,
      durationMillis: 2600,
      tracks: [
        rot("body", hold([-22, 0, 0])),
        pos("body", hold([0, 0.6, 0])),
        rot("head", [[0, [16, 0, 0]], [0.4, [14, 12, 0]], [0.7, [16, -10, 0]]]),
        rot("ear_r", [[0, [0, 0, 0]], [0.3, [0, -30, 0]], [0.5, [0, 0, 0]]]),
        rot("ear_l", [[0, [0, 0, 0]], [0.6, [0, 34, 0]], [0.8, [0, 0, 0]]]),
        ...both("fore", (p) => rot(p, hold([14, 0, 0]))),
        ...both("hind", (p) => rot(p, hold([22, 0, 0]))),
      ],
    },
    {
      name: "graze",
      loop: true,
      durationMillis: 1500,
      tracks: [
        rot("body", hold([8, 0, 0])),
        pos("head", hold([0, -1, 0])),
        rot("head", [[0, [26, 0, 0]], [0.2, [31, 0, 0]], [0.4, [26, 0, 0]], [0.6, [31, 0, 0]], [0.8, [26, 4, 0]]]),
        ...both("ear", (p) => rot(p, hold([-30, 0, 0]))),
        ...both("fore", (p) => rot(p, hold([-8, 0, 0]))),
        ...both("hind", (p) => rot(p, hold([-8, 0, 0]))),
      ],
    },
    { name: "walk", loop: true, durationMillis: 620, tracks: [...hop(1.6, 34), ...both("ear", (p) => rot(p, [[0, [-14, 0, 0]], [0.4, [-30, 0, 0]]]))] },
    { name: "run", loop: true, durationMillis: 360, tracks: [...hop(3.6, 42), ...both("ear", (p) => rot(p, hold([-58, 0, 0])))] },
    {
      name: "rest",
      loop: true,
      durationMillis: 3600,
      tracks: [...loaf, rot("head", [[0, [4, 0, 0]], [0.5, [2, 8, 0]]]), ...both("ear", (p) => rot(p, [[0, [-46, 0, 0]], [0.5, [-40, 0, 0]]]))],
    },
    {
      name: "sleep",
      loop: true,
      durationMillis: 4000,
      tracks: [...loaf, pos("head", hold([0, -1.4, 0])), rot("head", [[0, [10, 0, 0]], [0.5, [13, 0, 0]]]), ...both("ear", (p) => rot(p, hold([-84, 0, 0])))],
    },
  ];
}

export default {
  assetId: "animal.rabbit",
  version: 1,
  category: "animal",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Original design: brown island rabbit." },
  build,
} satisfies AssetSource;
