// Dressing for the small pond. The water itself is part of the terrain (the
// pond cells and level live in TerrainData, proposal P2); the entity pivot sits
// on the north-west bank, so this asset places reeds, lily pads and bank
// stones relative to it. Water surface: 0.125 m (2 voxels) below the pivot.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol } from "../lib/kit.ts";

const M = 16;
const WATER = -2;

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const reeds = new Vol(ctx, [-24, -9, -16], [80, 20, 56]);
  const clump = (mx: number, mz: number, n: number, seed: number) => {
    const cx = Math.round(mx * M);
    const cz = Math.round(mz * M);
    for (let i = 0; i < n; i++) {
      const x = cx + Math.round((ctx.hash3(i, 0, 0, seed) - 0.5) * 9);
      const z = cz + Math.round((ctx.hash3(i, 1, 0, seed) - 0.5) * 9);
      const hgt = 9 + Math.floor(ctx.hash3(i, 2, 0, seed) * 9);
      const lean = ctx.hash3(i, 3, 0, seed) < 0.5 ? 1 : -1;
      for (let y = -8; y <= hgt; y++) reeds.set(x + (y > hgt - 4 ? lean : 0), y, z, c(y > hgt - 3 && i % 3 === 0 ? "reed.head" : "reed.mid"));
      if (i % 3 === 0) reeds.set(x + lean, hgt + 1, z, c("reed.mid"));
    }
  };
  // Leave the north-west drinking bank open for the sprout and the ripple around its muzzle.
  clump(-0.4, 2.0, 9, 701);
  clump(2.0, -0.15, 7, 702);
  clump(4.3, 2.6, 8, 703);
  clump(2.8, -0.35, 5, 704);

  const pads = new Vol(ctx, [-8, -3, -8], [72, 2, 56]);
  const pad = (mx: number, mz: number, r: number, notch: number, flower: boolean) => {
    const cx = mx * M;
    const cz = mz * M;
    for (let z = Math.floor(cz - r); z <= Math.ceil(cz + r); z++)
      for (let x = Math.floor(cx - r); x <= Math.ceil(cx + r); x++) {
        const dx = x + 0.5 - cx;
        const dz = z + 0.5 - cz;
        if (dx * dx + dz * dz > r * r) continue;
        const a = Math.atan2(dz, dx);
        if (Math.abs(((a - notch + Math.PI * 3) % (Math.PI * 2)) - Math.PI) < 0.35) continue;
        pads.set(x, WATER, z, c("lily.pad"));
      }
    if (flower) {
      const fx = Math.round(cx) - 1;
      const fz = Math.round(cz);
      pads.box(fx - 1, WATER + 1, fz - 1, fx + 1, WATER + 1, fz + 1, c("flower.pink"));
      pads.set(fx, WATER + 2, fz, c("flower.center"));
      pads.set(fx, WATER + 1, fz, c("flower.white"));
    }
  };
  pad(2.0, 1.5, 3.6, 0.7, true);
  pad(3.2, 2.4, 2.8, 2.4, false);
  pad(1.2, 2.6, 2.6, -1.2, false);
  pad(2.6, 0.7, 2.2, 1.9, false);

  const stones = new Vol(ctx, [-20, -3, -20], [20, 6, 20]);
  const rock = pick(ctx, [["stone.mid", 4], ["stone.light", 3], ["stone.dark", 2], ["stone.moss", 2]], 705, 2);
  stones.ell(-6, 0, -5, 6, 4.5, 5, rock);
  stones.ell(1, -0.5, -9, 4, 3, 3.5, rock);
  stones.ell(-12, -0.5, 2, 3.5, 2.5, 3, rock);
  stones.each((x, y, z, col) => (y >= 2 && ctx.hash3(x, y, z, 706) < 0.35 ? c("stone.moss") : col === 0 ? -1 : -1));

  return {
    parts: [
      reeds.part("reeds", { sway: { fromY: 9, ramp: 20 } }),
      pads.part("lily_pads", { hints: { float: true } }),
      stones.part("bank_stones", { at: [32, 0, 0] }),
    ],
  };
}

export default {
  assetId: "water.pond.small",
  version: 3,
  category: "water",
  footprint: { width: 10, depth: 8 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Bank dressing; the water body is terrain." },
  build,
} satisfies AssetSource;
