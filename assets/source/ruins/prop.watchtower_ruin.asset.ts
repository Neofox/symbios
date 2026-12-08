// A ruined stone watchtower high on the mountain. A square tower of coursed
// blocks (about 4 × 3.75 m, walls half a metre thick) whose upper courses
// break away in a jagged diagonal: 7 m at the north-west corner, down to a
// stub at the south-east. The south (+Z) wall has collapsed into a rubble
// slope, so the hollow interior shows from above and from the front: joist
// pockets and the stumps of the timber floor at 3 m, a fallen beam on the
// rubble inside. A doorway on the east side, an arrow slit west and one north.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";
import { ashlar, ashlarBlock, chipEdges, dropBlock, topAt, weatherRuin, type AshlarOptions } from "../lib/ruins.ts";

// Outer faces of the tower (inclusive) and wall thickness, in voxels.
const X0 = -32;
const X1 = 31;
const Z0 = -36;
const Z1 = 23;
const T = 8;
const PEAK = 122; // break line at the north-west corner (the top is capped at TOP)
const TOP = 112; // 7 m
const FLOOR = 46; // underside of the timber floor joists (about 3 m)
const SEED = 7301;

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-40, -4, -40], [39, 119, 39]);
  const mason: AshlarOptions = { course: 6, len: 12, seed: SEED, y0: -2, footing: 4 };
  const outer = ashlar(ctx, mason);
  const innerTones = [c("ruin.dark"), c("ruin.mid"), c("ruin.dark"), c("ruin.deep")];
  // The inside face: the same blocks, darker and without joints (it is seen in shade, from above).
  const inner = (x: number, y: number, z: number) => {
    const [bx, by, bz] = ashlarBlock(mason, x, y, z);
    return innerTones[Math.floor(ctx.hash3(bx, by, bz, SEED + 1) * innerTones.length)]!;
  };

  // Jagged diagonal break: each block survives while its course is under the
  // sloping break line at the block's centre, with a hashed step per block.
  const blockCentre = (b: number, course: number) => {
    const off = (course & 1) * Math.floor(mason.len / 2) + (((course % 3) + 3) % 3) * 2;
    return b * mason.len - off + mason.len / 2;
  };
  const breakLine = (x: number, z: number) => PEAK - 0.72 * (x - X0 + (z - Z0));
  const southStub = (x: number) => 16 + Math.round(ctx.noise2(x / 9, 3.5, SEED + 2) * 12);

  for (let z = Z0; z <= Z1; z++)
    for (let x = X0; x <= X1; x++) {
      const d = Math.min(x - X0, X1 - x, z - Z0, Z1 - z);
      if (d >= T) continue;
      for (let y = -2; y <= TOP; y++) {
        const [bx, course, bz] = ashlarBlock(mason, x, y, z);
        // The collapsed south wall, cut back raggedly into the side walls.
        const south = z > Z1 - T - (ctx.hash3(bx, course, x < 0 ? 1 : 2, SEED + 9) < 0.5 ? 6 : 1);
        const cx = Math.min(X1, Math.max(X0, blockCentre(bx, course)));
        const cz = Math.min(Z1, Math.max(Z0, blockCentre(bz, course)));
        const top = -2 + (course + 1) * mason.course;
        const jitter = (ctx.hash3(bx, course, bz, SEED + 3) - 0.5) * 14;
        let limit = breakLine(cx, cz) + jitter;
        if (south) limit = Math.min(limit, southStub(cx) + jitter * 0.5);
        if (top > limit) break;
        v.set(x, y, z, d >= T - 2 ? inner(x, y, z) : outer(x, y, z));
      }
    }
  // Plinth: a proud footing course all round, sunk into the slope.
  for (let z = Z0 - 2; z <= Z1 + 2; z++)
    for (let x = X0 - 2; x <= X1 + 2; x++) {
      const d = Math.min(x - X0, X1 - x, z - Z0, Z1 - z);
      if (d >= T || d >= 0) continue;
      v.box(x, -2, z, x, 3, z, outer);
    }

  // Doorway on the east (+X) side with a long lintel stone.
  const DZ0 = -21;
  const DZ1 = -8;
  v.box(X1 - T + 1, 0, DZ0, X1, 27, DZ1, 0);
  v.box(X1 - T + 1, 28, DZ0 - 3, X1 + 1, 33, DZ1 + 3, c("ruin.light"));
  v.box(X1 - T + 1, 28, DZ0 - 3, X1 + 1, 28, DZ1 + 3, c("ruin.mid"));
  v.box(X1 - T + 1, -1, DZ0, X1 + 2, 0, DZ1, c("ruin.dark")); // worn threshold
  // Dressed quoins framing the doorway, one voxel proud, long and short in turn.
  for (let k = 0; k < 4; k++) {
    const w = k % 2 === 0 ? 3 : 5;
    const col = c(k % 2 === 0 ? "ruin.light" : "ruin.mid");
    v.box(X1 + 1, k * 7, DZ0 - w, X1 + 1, k * 7 + 6, DZ0 - 1, col);
    v.box(X1 + 1, k * 7, DZ1 + 1, X1 + 1, k * 7 + 6, DZ1 + w, col);
  }

  // Arrow slits: narrow outside, splayed inside.
  const slit = (axis: "x" | "z", face: number, inward: number, centre: number, y0: number, y1: number) => {
    for (let k = 0; k < T; k++) {
      const half = 1 + Math.floor((k * 3) / T);
      const w = face + inward * k;
      for (let a = centre - half; a <= centre + half; a++)
        for (let y = y0 - (k > 4 ? 1 : 0); y <= y1 + (k > 4 ? 1 : 0); y++) (axis === "x" ? v.set(w, y, a, 0) : v.set(a, y, w, 0));
    }
    // Sill stone under the slit.
    for (let a = centre - 3; a <= centre + 3; a++) (axis === "x" ? v.set(face - inward, y0 - 1, a, c("ruin.light")) : v.set(a, y0 - 1, face - inward, c("ruin.light")));
  };
  slit("x", X0, 1, -10, 62, 77);
  slit("z", Z0, 1, -2, 60, 75);

  // Timber floor remains: joist pockets in the north wall, two joist stumps
  // (one sagging), their ends poking through the outside, a few loose boards.
  const iz0 = Z0 + T;
  for (const px of [-22, -14, -6, 2, 10, 18]) v.box(px - 2, FLOOR, iz0 - 3, px + 2, FLOOR + 4, iz0 - 1, 0);
  const beamCol = (x: number, y: number, z: number) => c(ctx.hash3(x >> 2, y >> 2, z >> 3, SEED + 4) < 0.7 ? "beam.dark" : "beam.mid");
  const joist = (px: number, len: number, sag: number) => {
    for (let z = Z0 - 3; z <= iz0 + len; z++) {
      const dy = z > iz0 ? -Math.floor(((z - iz0) * sag) / 8) : 0;
      const ragged = z > iz0 + len - 3 ? ctx.hash3(px, z, 0, SEED + 5) : 1;
      for (let x = px - 2; x <= px + 2; x++)
        for (let y = FLOOR; y <= FLOOR + 4; y++) if (ragged > 0.35 || (x + y) % 2 === 0) v.set(x, y + dy, z, beamCol(x, y, z));
    }
  };
  joist(-14, 16, 0);
  joist(10, 26, 1);
  for (const [z, x0, x1] of [
    [iz0, -18, 15],
    [iz0 + 5, -17, 13],
    [iz0 + 12, -16, -6],
  ] as [number, number, number][])
    for (let zz = z; zz <= z + 3; zz++)
      for (let x = x0; x <= x1; x++) v.set(x, FLOOR + 5 - (x > 6 ? Math.floor((zz - iz0) / 8) : 0), zz, c((x >> 3) % 2 === 0 ? "plank.dark" : "beam.mid"));

  chipEdges(ctx, v, SEED + 6, 0.3, true);

  // Rubble: the collapsed south wall spills out in a slope (and inward in a
  // lower heap). A lumpy mound of 4 × 4 single-colour cells, then loose blocks.
  const tones = [c("ruin.mid"), c("ruin.light"), c("ruin.dark"), c("ruin.mid"), c("ruin.deep"), c("ruin.dark")];
  const mound = (x: number, z: number) => {
    const across = 1 - Math.abs(x - 2) / 44;
    const lump = (ctx.noise2(x / 10, z / 10, SEED + 10) - 0.5) * 8;
    if (z > Z1) return (20 - (z - Z1) * 1.25) * across + lump;
    if (z > Z1 - T) return 20 * across + lump;
    return (20 - (Z1 - T - z) * 0.75) * across + lump;
  };
  for (let gz = Z1 - T - 28; gz <= 36; gz += 4)
    for (let gx = X0 - 2; gx <= X1 + 2; gx += 4) {
      const h = Math.round(mound(gx + 2, gz + 2) / 2) * 2;
      if (h < 1) continue;
      const col = tones[Math.floor(ctx.hash3(gx, 0, gz, SEED + 11) * tones.length)]!;
      for (let z = gz; z < gz + 4; z++)
        for (let x = gx; x < gx + 4; x++) {
          const base = Math.max(-2, topAt(v, x, z, -2, h) + 1);
          if (base <= h - 1) v.box(x, base, z, x, h - 1, z, col);
        }
    }
  const r = ctx.rng(SEED + 7);
  for (let i = 0; i < 46; i++) {
    const s = 4 + Math.floor(r() * 4);
    const sx = s + Math.floor(r() * 3);
    const z = Math.min(38 - s, Math.round(Z1 - 22 + r() * 54));
    // Inside the tower keep clear of the side walls (no blocks perched on them).
    const x = z > Z1 - T ? Math.round(X0 - 2 + r() * (X1 - X0 - sx + 4)) : Math.round(X0 + T + r() * (X1 - X0 - 2 * T - sx));
    dropBlock(v, x, z, sx, s - 1 - Math.floor(r() * 2), s, tones[i % tones.length]!, 1, 40);
  }
  // Worn flagstones on the clear (north) half of the floor.
  for (let gz = Z0 + T; gz < Z1 - T - 18; gz += 6)
    for (let gx = X0 + T; gx <= X1 - T; gx += 6) {
      if (ctx.hash3(gx, 1, gz, SEED + 12) < 0.3) continue;
      const col = c(ctx.hash3(gx, 2, gz, SEED + 12) < 0.5 ? "ruin.dark" : "ruin.deep");
      v.box(gx, -1, gz, Math.min(X1 - T, gx + 4), 0, Math.min(Z1 - T, gz + 4), col);
    }
  // A floor joist that came down with the floor, lying across the inner heap.
  for (let x = -20; x <= 8; x++) {
    const z = 2 + Math.floor((x + 20) / 7);
    const y = topAt(v, x, z, -1, 60) + 1;
    v.box(x, y, z, x, y + 3, z + 3, beamCol(x, 0, z));
  }

  weatherRuin(ctx, v, { seed: SEED + 8, moss: 8, mossVar: 18, lichen: 0.6, y0: -2, foot: 3 });

  // Moss streaks run down the shaded north face from the broken top.
  for (let x = X0; x <= X1; x += 2) {
    if (ctx.noise2(x / 7, 1.5, SEED + 13) < 0.58) continue;
    const top = topAt(v, x, Z0, -2, TOP);
    const len = 8 + Math.floor(ctx.hash3(x >> 1, 0, 0, SEED + 14) * 18);
    for (let y = top; y > top - len && y > 0; y--)
      for (const xx of [x, x + 1]) if (v.get(xx, y, Z0) !== 0 && v.get(xx, y, Z0 - 1) === 0) v.set(xx, y, Z0, c("ruin.moss"));
  }
  // Grass on the rubble and the low wall stubs.
  const tufts = [c("tuft.mid"), c("tuft.light"), c("tuft.dark")];
  for (let z = -38; z <= 38; z += 2)
    for (let x = -38; x <= 38; x += 2) {
      if (ctx.noise2(x / 6, z / 6, SEED + 15) < 0.66 || ctx.hash3(x, 1, z, SEED + 15) < 0.55) continue;
      const y = topAt(v, x, z, -2, TOP);
      if (y < 0 || y > 26) continue;
      const col = tufts[Math.floor(ctx.hash3(x, 2, z, SEED + 15) * tufts.length)]!;
      v.set(x, y + 1, z, col);
      if (ctx.hash3(x, 3, z, SEED + 15) < 0.4) v.set(x, y + 2, z, c("tuft.light"));
    }

  return { parts: [v.part("tower")] };
}

export default {
  assetId: "prop.watchtower_ruin",
  version: 1,
  category: "prop",
  footprint: { width: 10, depth: 10 },
  blocksNavigation: true,
  provenance: {
    author: "symbios-3d-lead",
    tool: "symbios-voxel-pipeline",
    notes: "Ruined mountain watchtower: 4 × 3.75 m, 7 m at its highest corner, collapsed south side and rubble slope inside the 5 × 5 footprint; hollow inside.",
  },
  build,
} satisfies AssetSource;
