// Cut stone at the quarry: three dressed blocks on the ground, a long block
// across two of them with an iron wedge driven into its split line, a small
// block in front, chips on the ground and a pick leaning on the stack. Clean
// chisel faces (light, with a few dark tool marks) against a rough rind left
// on the back of the oldest block.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, type V3, Vol } from "../lib/kit.ts";

const SEED = 4501;

// [lo, hi] inclusive; even lo / odd hi so the 2-voxel joints survive the 2× LOD.
const BLOCKS: [V3, V3][] = [
  [[-14, 0, -14], [-3, 9, -3]],
  [[0, 0, -14], [13, 9, -5]],
  [[-14, 0, 0], [-1, 7, 9]],
  [[-10, 10, -12], [7, 19, -5]],
  [[4, 0, 2], [11, 5, 9]],
];

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-16, -4, -16], [15, 23, 15]);
  const cut = c("quarry.cut");
  const dark = c("quarry.cut_dark");
  for (const [lo, hi] of BLOCKS) {
    v.box(lo[0], lo[1], lo[2], hi[0], hi[1], hi[2], (x, y, z) => {
      // Bevelled vertical edges: drop the corner column.
      const ex = x === lo[0] || x === hi[0];
      const ez = z === lo[2] || z === hi[2];
      if (ex && ez) return -1;
      // A darker foot where the block meets the ground or the block below.
      if (y <= lo[1] + 1) return dark;
      return cut;
    });
    // A few chisel marks: short diagonal dashes on the front and side faces.
    for (let y = lo[1] + 3; y < hi[1] - 1; y += 3)
      for (let x = lo[0] + 2; x < hi[0] - 1; x += 3) {
        if (ctx.hash3(x, y, hi[2], SEED) > 0.3) continue;
        v.set(x, y, hi[2], dark);
        v.set(x + 1, y + 1, hi[2], dark);
      }
    for (let y = lo[1] + 3; y < hi[1] - 1; y += 3)
      for (let z = lo[2] + 2; z < hi[2] - 1; z += 3) {
        if (ctx.hash3(hi[0], y, z, SEED + 1) > 0.3) continue;
        v.set(hi[0], y, z, dark);
        v.set(hi[0], y + 1, z + 1, dark);
      }
  }

  // The oldest block keeps a rough rind on its back and left: stone lumps, not cut faces.
  const rind = pick(
    ctx,
    [
      ["stone.mid", 3],
      ["stone.dark", 2],
      ["stone.light", 1],
    ],
    SEED + 2,
    3,
  );
  for (let y = 0; y <= 9; y++)
    for (let x = -14; x <= -3; x++)
      if (ctx.hash3(x >> 1, y >> 1, 0, SEED + 3) < 0.55) v.box(x, y, -15, x, y, -15, rind);
  for (let y = 0; y <= 9; y++)
    for (let z = -14; z <= -3; z++)
      if (ctx.hash3(0, y >> 1, z >> 1, SEED + 4) < 0.55) v.box(-15, y, z, -15, y, z, rind);
  v.each((x, y, z, col) => (col === cut && (x === -14 || z === -14) && x <= -3 && z <= -3 && y <= 9 ? rind(x, y, z) : -1));

  // Split line across the top block: a dark groove with an iron wedge driven in.
  v.box(-1, 18, -12, 0, 19, -5, 0);
  v.box(-1, 17, -12, 0, 17, -5, dark);
  const iron = c("iron.mid");
  const ironLight = c("iron.light");
  v.box(-1, 18, -10, 0, 21, -8, iron);
  v.box(-1, 22, -10, 0, 22, -8, ironLight);
  // Drill holes waiting for more wedges.
  for (const z of [-12, -6]) v.box(-1, 18, z, 0, 19, z + 1, c("stone.deep"));

  // A pick leaning on the stack: handle from the ground up to the long block's top edge.
  const handle = c("beam.mid");
  const a: V3 = [12.5, 0, 5];
  const b: V3 = [9.5, 17, -3];
  v.line(a, b, 0.9, handle);
  // The head: a curved iron bar across the handle's top, points down at both ends.
  v.box(6, 17, -4, 13, 18, -3, iron);
  v.box(4, 16, -4, 5, 17, -3, iron);
  v.box(14, 16, -4, 15, 17, -3, iron);
  v.box(3, 15, -4, 3, 15, -3, ironLight);
  v.box(15, 15, -4, 15, 15, -3, ironLight);
  v.box(9, 17, -4, 10, 19, -3, c("beam.dark"));

  // Chips and spalls on the ground.
  const chips: [number, number, number, number][] = [
    [-6, 12, 2, 1],
    [2, 12, 2, 1],
    [-12, 13, 1, 1],
    [14, 12, 1, 2],
    [13, -1, 2, 1],
  ];
  for (const [x, z, w, h] of chips) v.box(x, 0, z, x + w - 1, h - 1, z + w - 1, ctx.hash3(x, 0, z, SEED + 5) < 0.5 ? cut : c("stone.light"));
  return { parts: [v.part("blocks")] };
}

export default {
  assetId: "prop.quarry_blocks",
  version: 1,
  category: "prop",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Stack of cut quarry blocks with an iron wedge and a pick (quarry resource node)." },
  build,
} satisfies AssetSource;
