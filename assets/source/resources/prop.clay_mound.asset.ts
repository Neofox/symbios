// A clay pit: a wet clay heap dug back to a vertical face that shows its
// layers and spade marks, a spade left standing in it, a pile of fresh clods,
// and a row of cut bricks drying beside a wooden mould.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol } from "../lib/kit.ts";
import { fillSdf, oell, openAbove, rough, union } from "../lib/resources.ts";

const SEED = 4601;

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-16, -4, -16], [15, 23, 15]);
  const CLAY = c("clay.mid");
  // The heap, its front half dug back to a vertical face (z = FACE) above a
  // low bench of spilled clay; a smaller heap of fresh clods to the left.
  const FACE = -2;
  const heap = rough(ctx, union(oell([-2, -2, -6], [13, 15, 9]), oell([-11, -2, 8], [5, 7, 5])), 1, 7, SEED);
  const dug = (x: number, y: number, z: number) => (x > -9 && x < 9 && z > FACE && y > 3 ? 1 : heap(x, y, z));
  fillSdf(ctx, v, (x, y, z) => (y < -3 ? 1 : dug(x, y, z)), 2, CLAY, 0, SEED);
  // Spade marks: vertical grooves one voxel deep across the face.
  // (2-voxel macro cells leave the face at z = FACE - 1.)
  for (let x = -7; x <= 7; x += 4)
    for (let y = 4; y < 16; y++) if (v.get(x, y, FACE - 1) !== 0 && v.get(x, y + 1, FACE - 1) !== 0) v.set(x, y, FACE - 1, 0);

  // Colour: drier light tops, wet dark foot; the dug face shows 2-voxel layers.
  const top = pick(
    ctx,
    [
      ["clay.light", 3],
      ["clay.mid", 1],
    ],
    SEED + 1,
    3,
  );
  const body = pick(
    ctx,
    [
      ["clay.mid", 4],
      ["clay.dark", 1],
    ],
    SEED + 2,
    4,
  );
  const layers = ["clay.dark", "clay.mid", "clay.light", "clay.mid"].map((n) => c(n));
  v.each((x, y, z, col) => {
    if (col !== CLAY) return -1;
    const onFace = z >= FACE - 3 && z <= FACE && x > -9 && x < 9 && y > 3;
    if (onFace) return layers[(y >> 1) % layers.length]!;
    if (openAbove(v, x, y, z, 2)) return top(x, y, z);
    if (y < 2) return c("clay.dark");
    return body(x, y, z);
  });

  // A spade standing in the upper bench.
  const iron = c("iron.mid");
  v.box(-6, 10, -8, -4, 14, -8, iron);
  v.box(-5, 15, -8, -5, 20, -8, c("beam.mid"));
  v.box(-6, 20, -8, -4, 20, -8, c("beam.dark"));

  // Fresh clods by the heap's foot.
  const clods: [number, number, number][] = [
    [-4, 0, 2],
    [2, 0, 3],
    [-2, 0, 13],
  ];
  for (const [x, y, z] of clods) v.box(x, y, z, x + 1, y + 1, z + 1, c("clay.light"));

  // Bricks drying in two rows along the right edge: 4 long on even starts with
  // 2-voxel gaps (so they stay separate at the 2× LOD); the newest is still wet.
  const brick = c("clay.brick");
  for (const zs of [8, 2, -4, -10]) v.box(12, 0, zs, 14, 1, zs + 3, brick);
  v.box(8, 0, 8, 10, 1, 11, brick);
  v.box(8, 0, 2, 10, 1, 5, c("clay.mid"));
  // The wooden mould: a two-cell frame lying on the ground in front.
  const plank = c("plank.mid");
  v.box(-1, 0, 12, 6, 1, 12, plank);
  v.box(-1, 0, 15, 6, 1, 15, plank);
  for (const x of [-1, 3, 6]) v.box(x, 0, 13, x, 1, 14, plank);
  // A wet puddle at the foot of the dug face.
  v.box(-2, 0, 5, 4, 0, 9, (x, y, z) => (v.get(x, y, z) === 0 && Math.abs(x - 1) + Math.abs(z - 7) < 5 ? c("soil.wet") : -1));
  return { parts: [v.part("clay")] };
}

export default {
  assetId: "prop.clay_mound",
  version: 1,
  category: "prop",
  footprint: { width: 4, depth: 4 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Clay pit: dug wet clay heap and drying bricks (clay resource node)." },
  build,
} satisfies AssetSource;
