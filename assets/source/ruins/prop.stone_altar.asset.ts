// The altar at the centre of the stone circle: a table dolmen, a wide low
// capstone (2 m long, about 0.9 m high) laid on two squat uprights, with the
// circle's spiral glyph carved into its top (rune.dim, a few rune.glow voxels
// that glow at night). A worn ring of paving stones around its feet.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";
import { carveSpiral, chipEdges, ruinBase, ruinStone, weatherRuin } from "../lib/ruins.ts";

const SEED = 4401;
const CAP_Y0 = 10; // underside of the capstone
const CAP_T = 5; // capstone thickness at its centre

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-16, -4, -8], [15, 19, 7]);
  const stone = ruinStone(ctx, SEED);
  const base = ruinBase(ctx, SEED + 1);

  // Two squat uprights, slightly battered (narrower at the top) and unequal.
  const upright = (x0: number, x1: number, z0: number, z1: number, top: number) => {
    for (let y = -2; y <= top; y++) {
      const inset = y > top - 3 ? 1 : 0;
      v.box(x0 + inset, y, z0 + inset, x1 - inset, y, z1 - inset, y < 2 ? base : stone);
    }
  };
  upright(-14, -7, -6, 5, CAP_Y0 - 1);
  upright(6, 13, -5, 6, CAP_Y0 - 2);
  // A packing stone wedged under the lower end of the capstone.
  v.box(8, CAP_Y0 - 1, -3, 11, CAP_Y0 - 1, 3, c("ruin.dark"));

  // The capstone: a rounded slab, thickest in the middle, its ends chipped.
  for (let z = -8; z <= 7; z++)
    for (let x = -16; x <= 15; x++) {
      const ex = (x + 0.5) / 16;
      const ez = (z + 0.5) / 7.6;
      const r = ex ** 4 + ez ** 4;
      if (r > 1) continue;
      const t = CAP_T - (r > 0.55 ? 1 : 0) - (r > 0.85 ? 1 : 0);
      const sag = x > 8 ? 1 : 0; // the east end rests lower
      v.box(x, CAP_Y0 - sag, z, x, CAP_Y0 + t - 1 - sag, z, stone);
    }
  chipEdges(ctx, v, SEED + 2, 0.25, true);

  // Paving ring at the foot, flush with the turf, some stones missing.
  for (let gz = -8; gz <= 4; gz += 4)
    for (let gx = -16; gx <= 12; gx += 4) {
      if (v.get(gx + 1, 0, gz + 1) !== 0 || ctx.hash3(gx, 0, gz, SEED + 3) < 0.55) continue;
      const col = c(ctx.hash3(gx, 1, gz, SEED + 3) < 0.5 ? "ruin.dark" : "ruin.mid");
      for (let z = gz; z <= gz + 2; z++) for (let x = gx; x <= gx + 2; x++) if (v.get(x, 0, z) === 0) v.box(x, -1, z, x, 0, z, col);
    }

  const glyph = (x: number, y: number, z: number) => Math.abs(x + 0.5) <= 8 && Math.abs(z + 0.5) <= 7 && y >= CAP_Y0;
  weatherRuin(ctx, v, { seed: SEED + 4, moss: 3, mossVar: 6, lichen: 0.6, y0: -2, foot: 2, keep: glyph });
  // A shallow sunken panel on top, the glyph inlaid in its floor; its up points north (-Z).
  const top = CAP_Y0 + CAP_T - 1;
  v.box(-6, top, -6, 6, top, 6, 0);
  v.box(-6, top - 1, -6, 6, top - 1, 6, c("ruin.mid"));
  carveSpiral(ctx, v, [0, top - 1, 0], [1, 0, 0], [0, 0, -1], [0, 1, 0], SEED + 5, 0.18, true);
  // Inlay two voxels deep so the glyph still wins the 2× level of detail.
  for (let z = -6; z <= 6; z++)
    for (let x = -6; x <= 6; x++) {
      const col = v.get(x, top - 1, z);
      if (col === c("rune.dim") || col === c("rune.glow")) v.set(x, top - 2, z, c("rune.dim"));
    }

  return { parts: [v.part("altar")] };
}

export default {
  assetId: "prop.stone_altar",
  version: 1,
  category: "prop",
  footprint: { width: 4, depth: 2 },
  blocksNavigation: true,
  provenance: {
    author: "symbios-3d-lead",
    tool: "symbios-voxel-pipeline",
    notes: "Table dolmen at the centre of the stone circle (POI: stone_circle): capstone on two uprights, spiral glyph on top (rune.dim, rune.glow accents).",
  },
  build,
} satisfies AssetSource;
