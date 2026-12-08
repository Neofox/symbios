// A toppled standing stone of the same circle, broken in two and half sunk in
// the grass. The stone is built with standingStone (the same look as
// prop.standing_stone) and laid down in two pieces: the foot lies on its side,
// the upper piece on its back with the spiral glyph facing the sky, its broken
// end propped on the rubble of the break.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";
import { ruinStone, standingStone, weatherRuin } from "../lib/ruins.ts";

const SEED = 3111;
const BREAK = 17; // first stone row of the upper piece
const FOOT = 3; // rows below this were the rubble collar and the buried foot

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  // The upright stone, exactly as the circle's stones are made.
  const src = new Vol(ctx, [-12, 0, -9], [14, 44, 9]);
  standingStone(ctx, src, { height: 40, halfWidth: 7, halfDepth: 4, lean: 0.06, glyph: true, seed: SEED });

  const v = new Vol(ctx, [-24, -4, -8], [23, 15, 7]);
  const runes = new Set([c("rune.dim"), c("rune.glow")]);
  const stone = ruinStone(ctx, SEED + 20);
  const lift = (sy: number) => Math.round((1 - (sy - BREAK) / 22) * 4);
  for (let sz = -9; sz <= 9; sz++)
    for (let sy = FOOT; sy <= 44; sy++)
      for (let sx = -12; sx <= 14; sx++) {
        const col = src.get(sx, sy, sz);
        if (col === 0) continue;
        // Ragged break: rows near it lose 2-voxel bites.
        if (Math.abs(sy - BREAK + 0.5) < 2.5 && ctx.hash3(sx >> 1, sy, sz >> 1, SEED + 1) < 0.45) continue;
        const paint = runes.has(col) ? col : -2;
        if (sy < BREAK) {
          // Foot piece on its side: stone y → +x, stone x → up, stone z → -z.
          const x = sy - 27;
          const y = sx + 1;
          const z = -sz - 2;
          if (y >= -2) v.set(x, y, z, paint === -2 ? stone(x, y, z) : paint);
        } else {
          // Upper piece on its back (glyph up): stone y → +x, stone z → up, stone x → +z.
          const x = sy - 20;
          const y = sz + 2 + lift(sy);
          const z = sx - 1;
          if (y >= -2) v.set(x, y, z, paint === -2 ? stone(x, y, z) : paint);
        }
      }

  // Lying face-up, the carved groove would sit in deep shade: fill it flush
  // with the rune colour beneath, so the glyph reads from above.
  const fill: [number, number, number, number][] = [];
  for (let z = -8; z <= 7; z++)
    for (let y = -2; y <= 14; y++)
      for (let x = -24; x <= 23; x++) {
        const col = v.get(x, y, z);
        if (!runes.has(col) || v.get(x, y + 1, z) !== 0) continue;
        // Only real grooves: the hole is walled by the surface on at least two sides.
        const walls = [v.get(x + 1, y + 1, z), v.get(x - 1, y + 1, z), v.get(x, y + 1, z + 1), v.get(x, y + 1, z - 1)].filter((n) => n !== 0).length;
        if (walls >= 2) fill.push([x, y + 1, z, col]);
      }
  for (const [x, y, z, col] of fill) v.set(x, y, z, col);

  // Fresh, paler stone on the break faces.
  v.each((x, y, z, col) => {
    if (runes.has(col)) return -1;
    const breakFace = (x === -11 || x === -10) && v.get(x + 1, y, z) === 0 ? true : (x === -3 || x === -2) && v.get(x - 1, y, z) === 0;
    return breakFace && ctx.hash3(y >> 1, z >> 1, 0, SEED + 2) < 0.7 ? c("ruin.light") : -1;
  });

  // Rubble of the break under the propped end, and a few chips in the grass.
  const rubble: [number, number, number, number, string][] = [
    [-8, -2, 4, 3, "ruin.dark"],
    [-7, 3, 3, 2, "ruin.mid"],
    [-9, -6, 2, 2, "ruin.dark"],
    [-1, -7, 3, 2, "ruin.mid"],
    [21, 4, 2, 2, "ruin.dark"],
  ];
  for (const [x, z, s, hgt, col] of rubble) v.box(x, -1, z, x + s - 1, hgt - 1, z + s - 1, c(col));

  weatherRuin(ctx, v, {
    seed: SEED + 4,
    moss: 3,
    mossVar: 6,
    lichen: 0.62,
    y0: -2,
    foot: 2,
    // Keep the carved face clean of lichen.
    keep: (x, y, z) => x >= 1 && x <= 11 && z >= -6 && z <= 6 && y >= 4,
  });

  // Grass tufts where the stone meets the ground.
  for (let x = -23; x <= 22; x++)
    for (let z = -8; z <= 7; z++) {
      if (v.get(x, 0, z) !== 0 || ctx.hash3(x >> 1, 0, z >> 1, SEED + 5) < 0.75) continue;
      const touching = v.get(x + 1, 0, z) || v.get(x - 1, 0, z) || v.get(x, 0, z + 1) || v.get(x, 0, z - 1);
      if (!touching) continue;
      v.set(x, 0, z, c(ctx.hash3(x, 1, z, SEED + 5) < 0.5 ? "tuft.mid" : "tuft.light"));
      if (ctx.hash3(x, 2, z, SEED + 5) < 0.35) v.set(x, 1, z, c("tuft.light"));
    }

  return { parts: [v.part("stone")] };
}

export default {
  assetId: "prop.standing_stone.fallen",
  version: 1,
  category: "prop",
  footprint: { width: 6, depth: 2 },
  blocksNavigation: true,
  provenance: {
    author: "symbios-3d-lead",
    tool: "symbios-voxel-pipeline",
    notes: "Toppled stone-circle monolith (built with standingStone), broken in two and half sunk; the spiral glyph faces up on the upper piece.",
  },
  build,
} satisfies AssetSource;
