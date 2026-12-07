// A bleached driftwood log half sunk in the sand: a gently bent, tapering
// trunk with a gnarled root crown at one end, two broken branch stubs, a
// split along its back and a ragged broken tip showing end grain.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { type V3, Vol } from "../lib/kit.ts";
import { openAbove } from "../lib/resources.ts";

const SEED = 4801;
const X0 = -15;
const X1 = 21;

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-24, -4, -8], [23, 19, 7]);
  const WOOD = c("driftwood.mid");
  // Trunk: three straight segments (so faces merge along the grain), each a
  // little thinner and offset in z from the last: a taper and a slight bend.
  const segments: [number, number, number, number][] = [
    // [x0, x1, radius, axis z]
    [X0, -4, 4.8, 0],
    [-3, 9, 4.3, 1],
    [10, X1, 3.7, 0],
  ];
  for (const [xa, xb, r, cz] of segments) {
    const cy = r - 1.5;
    for (let x = xa; x <= xb; x++)
      for (let y = -4; y <= 10; y++)
        for (let z = -8; z <= 7; z++) if (Math.hypot(y + 0.5 - cy, z + 0.5 - cz) <= r) v.set(x, y, z, WOOD);
  }
  const axisZ = (x: number) => (x >= -3 && x <= 9 ? 1 : 0);
  // Root crown: a flared stump.
  v.box(X0 - 4, -2, -5, X0, 7, 4, WOOD);
  v.box(X0 - 3, 8, -3, X0 - 1, 9, 2, WOOD);
  // Roots: thick bent limbs (two straight links each) radiating up and out.
  const roots: [V3, V3, V3][] = [
    [[-18, 6, -2], [-21, 11, -4], [-23, 15, -5]],
    [[-18, 6, 1], [-21, 10, 3], [-22, 14, 5]],
    [[-18, 3, -3], [-21, 5, -6], [-23, 6, -7]],
    [[-18, 3, 2], [-21, 4, 5], [-23, 7, 6]],
    [[-16, 8, 0], [-17, 12, -1], [-16, 15, -1]],
  ];
  for (const [a, m, e] of roots) {
    v.line(a, m, 1.5, WOOD);
    v.line(m, e, 1.0, WOOD);
  }
  // Broken branch stubs: stepped 3-voxel-thick links (the far LODs keep them).
  for (const [x, y, z] of [
    [-1, 6, 2],
    [0, 8, 3],
    [1, 10, 4],
  ] as V3[])
    v.box(x, y, z, x + 2, y + 2, z + 2, WOOD);
  for (const [x, y, z] of [
    [11, 5, -3],
    [12, 7, -5],
  ] as V3[])
    v.box(x, y, z, x + 2, y + 2, z + 2, WOOD);
  // Ragged broken tip.
  v.each((x, y, z) => (x >= X1 - 1 && ctx.hash3(y >> 2, z >> 2, 0, SEED) < (x - X1 + 2) * 0.35 ? 0 : -1));

  // Colour: sun-bleached tops, mid flanks with long grain streaks, dark underside.
  const light = c("driftwood.light");
  const mid = c("driftwood.mid");
  const dark = c("driftwood.dark");
  v.each((x, y, z, col) => {
    if (col !== WOOD) return -1;
    const grain = ctx.hash3(Math.floor(x / 12), y >> 1, z >> 1, SEED + 1);
    if (y <= 0 || v.get(x, y - 1, z) === 0) return dark;
    if (openAbove(v, x, y, z, 2)) return grain < 0.12 ? mid : light;
    return grain < 0.06 ? dark : mid;
  });
  // A split running along the back of the trunk.
  for (let x = -9; x <= 9; x++) {
    const z = Math.round(axisZ(x)) + (x > 0 ? 1 : 0);
    let y = 12;
    while (y > 0 && v.get(x, y, z) === 0) y--;
    if (y > 0) {
      v.set(x, y, z, 0);
      v.set(x, y - 1, z, dark);
    }
  }
  // Exposed end grain on the stubs' broken tops and the tip: light core, dark ring.
  for (const [x, y, z] of [
    [2, 12, 5],
    [13, 9, -4],
  ] as V3[])
    v.set(x, y, z, light);
  return { parts: [v.part("log")] };
}

export default {
  assetId: "prop.driftwood",
  version: 1,
  category: "prop",
  footprint: { width: 3, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Bleached driftwood log with a root crown (beach dressing / wood source)." },
  build,
} satisfies AssetSource;
