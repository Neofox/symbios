// A round berry bush built from 2-voxel leaf clumps, with berry clusters as
// fill variants: "partial" clusters show while any berries remain, "full"
// clusters only when the bush is mostly full (food.berry resource).
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { foliage, Vol, type V3 } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const bush = new Vol(ctx, [-11, 0, -11], [11, 16, 11]);
  const blobs: [V3, V3][] = [
    [[0, 6, 0], [9, 6.5, 8.5]],
    [[-4, 9, 2], [6, 5, 6]],
    [[4, 9.5, -2], [6, 5.5, 6]],
    [[1, 11, 3], [5, 4, 5]],
  ];
  const inside = (x: number, y: number, z: number) => {
    let best = Infinity;
    for (const [[cx, cy, cz], [rx, ry, rz]] of blobs) best = Math.min(best, ((x - cx) / rx) ** 2 + ((y - cy) / ry) ** 2 + ((z - cz) / rz) ** 2);
    return y < 0 ? 9 : best;
  };
  foliage(ctx, bush, 2, inside, { top: ["bush.light", "bush.light", "bush.mid"], mid: ["bush.mid", "bush.mid", "bush.light", "bush.dark"], under: ["bush.dark"] }, 41);
  // A short woody base.
  bush.box(-1, 0, -1, 0, 1, 0, c("bark.dark"));

  const berries = (seed: number, n: number) => {
    const v = new Vol(ctx, [-12, 0, -12], [12, 17, 12]);
    for (let i = 0; i < n; i++) {
      const a = ctx.hash3(i, 0, 0, seed) * Math.PI * 2;
      const e = 0.15 + ctx.hash3(i, 1, 0, seed) * 0.7;
      const dir: V3 = [Math.cos(a) * Math.cos(e), Math.sin(e), Math.sin(a) * Math.cos(e)];
      // March out from the centre until we leave the foliage.
      let p: V3 = [0, 7, 0];
      for (let s = 0; s < 30; s++) {
        const q: V3 = [Math.round(dir[0] * s), Math.round(7 + dir[1] * s), Math.round(dir[2] * s)];
        if (bush.get(...q) === 0) {
          p = q;
          break;
        }
      }
      // A cluster of three 1-voxel berries with a highlight, only in empty cells.
      const cells: [V3, string][] = [
        [[0, 0, 0], "berry.red"],
        [[1, 0, 0], "berry.dark"],
        [[0, -1, 0], "berry.red"],
        [[0, 0, 1], "berry.shine"],
      ];
      for (const [[dx, dy, dz], col] of cells) {
        const q: V3 = [p[0] + dx, p[1] + dy, p[2] + dz];
        if (bush.get(...q) === 0) v.set(...q, c(col));
      }
    }
    return v;
  };
  return {
    parts: [
      bush.part("bush", { sway: { fromY: 2, ramp: 14 } }, [0, 0, 0]),
      berries(501, 9).part("berries_partial", { sway: { fromY: 2, ramp: 14 }, hints: { variant: { fill: "partial" } } }),
      berries(502, 9).part("berries_full", { sway: { fromY: 2, ramp: 14 }, hints: { variant: { fill: "full" } } }),
    ],
  };
}

export default {
  assetId: "flora.berry_bush",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
