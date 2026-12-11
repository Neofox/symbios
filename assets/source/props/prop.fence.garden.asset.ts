// Garden fence around the 4 x 3 tilled bed: posts every metre, two rails, a
// gate gap on the north side and a gap on the south side where the paths cross.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

const X0 = -30;
const X1 = 29;
const Z0 = -22;
const Z1 = 21;
/** Open spans along x (local voxels) on the north and south sides. */
const NORTH_GAP: [number, number] = [-24, -6];
const SOUTH_GAP: [number, number] = [5, 21];

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [X0 - 1, 0, Z0 - 1], [X1 + 1, 14, Z1 + 1]);
  const gap = (x: number, z: number) =>
    (z === Z0 && x >= NORTH_GAP[0] && x <= NORTH_GAP[1]) || (z === Z1 && x >= SOUTH_GAP[0] && x <= SOUTH_GAP[1]);
  const post = (x: number, z: number, tall: boolean) => {
    const top = tall ? 13 : 11;
    v.box(x, 0, z, x + 1, top, z + 1, (_x, y) => c(y === top ? "beam.dark" : "beam.mid"));
    if (tall) v.box(x, top + 1, z, x + 1, top + 1, z + 1, c("plank.light"));
  };
  const perim: [number, number][] = [];
  for (let x = X0; x <= X1; x++) perim.push([x, Z0], [x, Z1]);
  for (let z = Z0 + 1; z < Z1; z++) perim.push([X0, z], [X1, z]);
  for (const [x, z] of perim) {
    if (gap(x, z)) continue;
    for (const y of [4, 8]) v.set(x, y, z, c(ctx.hash3(x >> 3, y, z >> 3, 3) < 0.6 ? "plank.light" : "plank.mid"));
    if ((x - X0) % 16 === 0 && (z === Z0 || z === Z1)) post(x === X1 ? x - 1 : x, z === Z1 ? z - 1 : z, false);
    if ((z - Z0) % 16 === 0 && (x === X0 || x === X1)) post(x === X1 ? x - 1 : x, z === Z1 ? z - 1 : z, false);
  }
  for (const [a, b] of [NORTH_GAP, SOUTH_GAP] as [number, number][]) {
    const z = a === NORTH_GAP[0] ? Z0 : Z1 - 1;
    post(a - 2, z, true);
    post(b + 1, z, true);
  }
  post(X0, Z0, false);
  post(X1 - 1, Z0, false);
  post(X0, Z1 - 1, false);
  post(X1 - 1, Z1 - 1, false);
  // A watering can left by the north gate.
  v.box(-28, 0, Z0 + 2, -25, 3, Z0 + 4, c("iron.light"));
  v.box(-24, 2, Z0 + 3, -23, 2, Z0 + 3, c("iron.mid"));
  v.box(-27, 4, Z0 + 3, -26, 4, Z0 + 3, c("iron.mid"));
  return { parts: [v.part("fence")] };
}

export default {
  assetId: "prop.fence.garden",
  version: 2,
  category: "prop",
  footprint: { width: 8, depth: 6 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
