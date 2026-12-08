// An old wreck on the beach: an 8.25 m hull lying over on its starboard side
// (heeled 40° toward the sea, +Z), sunk past its bilge and half full of wet
// sand. The high (port, -Z) side has lost its planking aft, so a row of ribs
// stands up out of the hull, some snapped short; the stern has broken away to
// rib stumps. The bow is still whole and its stem rises highest. A snapped
// mast leans out amidships with its yard hanging askew and a torn, patched
// sail; rope, barnacles and seaweed along the sand line.
//
// The hull is modelled in ship-local coordinates (u along the keel, v across
// to starboard, w up from the keel) and rasterised through the heel in 2-voxel
// cells. Its lines change only every SEG voxels along the keel, so the planking
// greedy-meshes into long runs and the bow steps in chunky segments.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol, type V3 } from "../lib/kit.ts";

const SEED = 9601;
const L0 = -66; // stern
const L1 = 66; // bow
const B0 = 22; // max half-beam
const HEEL = (40 * Math.PI) / 180;
const CH = Math.cos(HEEL);
const SH = Math.sin(HEEL);
const Y_OFF = -8; // keel depth below the sand (the heel turns about the keel)
const Z_OFF = -11;
const SEG = 6; // hull segment length along the keel
const M = 2; // rasterisation cell
const MAST_U = 2;
const SAND_IN = 7; // sand level inside the hull

/** Keel line: the forefoot sweeps up into the stem. */
function keelW(u: number): number {
  return u > 28 ? ((u - 28) / 38) ** 2 * 24 : 0;
}
/** Gunwale height (sheer), rising toward the bow. */
function sheer(u: number): number {
  return 32 + 4 * (u / 66) ** 2 + 7 * Math.max(0, u / 66) ** 3;
}
/** Half-beam along the hull: fine bow, full stern. */
function beam(u: number): number {
  if (u > 22) return B0 * Math.max(0, 1 - ((u - 22) / 45) ** 1.7);
  if (u < -34) return B0 * (1 - 0.35 * ((-34 - u) / 32) ** 2);
  return B0;
}
/** Half-beam at height w: a rounded bilge over the lowest 14 voxels. */
function halfBeam(u: number, w: number): number {
  const k = Math.min(1, Math.max(0, (w - keelW(u)) / 14));
  return beam(u) * (0.3 + 0.7 * Math.sqrt(k));
}
/** World position of a ship-local point. */
function toWorld(u: number, v: number, w: number): V3 {
  return [u, -v * SH + w * CH + Y_OFF, v * CH + w * SH + Z_OFF];
}

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const h = ctx.hash3;
  const vol = new Vol(ctx, [-72, -4, -32], [71, 63, 31]);
  const strake = [c("hull.mid"), c("hull.light"), c("hull.mid"), c("hull.dark"), c("hull.light"), c("hull.mid")];
  const ribCol = c("hull.dark");
  const deckCol = [c("hull.light"), c("hull.mid"), c("hull.light")];
  const sandCol = [c("sand.dark"), c("sand.wet"), c("sand.dark")];

  // Planking gone from the high port side aft (ragged in whole planks), and the
  // stern broken away entirely.
  const portOpen = (u: number, w: number) => {
    if (u > 6) return false;
    const edge = Math.floor(h(Math.floor(u / SEG), 0, 0, SEED + 1) * 3) * 4;
    return w > 8 + edge - Math.max(0, -u - 40) * 0.3;
  };
  const sternGone = (u: number) => u < -52 + Math.floor(h(0, 1, 0, SEED) * 2) * SEG;

  for (let Z = -16; Z <= 15; Z++)
    for (let Y = -1; Y <= 31; Y++) {
      const yr = Y * M + 1 - Y_OFF;
      const zr = Z * M + 1 - Z_OFF;
      const v = zr * CH - yr * SH;
      const w = zr * SH + yr * CH;
      for (let X = -36; X <= 35; X++) {
        const u = X * M + 1;
        if (u < L0 || u > L1) continue;
        const us = Math.floor(u / SEG) * SEG + SEG / 2;
        const w0 = keelW(us);
        const top = sheer(us);
        const ribU = X % 6 === 0;
        let col = 0;
        // Keel and stem post.
        if (Math.abs(v) <= 2.6 && w >= w0 - 4 && w < w0 + 1 && !sternGone(u)) col = c("hull.dark");
        if (u > L1 - 6 && Math.abs(v) <= 2.6 && w >= w0 - 3 && w <= top + 7) col = c("hull.dark");
        if (!col && w >= w0 && w <= top) {
          const b = halfBeam(us, w);
          const av = Math.abs(v);
          if (av <= b) {
            const shell = av > b - 3.2 || w < w0 + 3.2;
            const rail = w >= top - 2.5;
            const gone = sternGone(u) || (v < 0 && portOpen(u, w));
            if (shell && !gone) {
              if (rail) col = c("hull.dark");
              else {
                const band = Math.floor((w - w0 + (v > 0 ? 0 : 2)) / 4);
                const seg = Math.floor((u + band * 11 + 200) / 32);
                col = strake[(band + (h(seg, band, v > 0 ? 1 : 0, SEED + 3) < 0.25 ? 1 : 0)) % strake.length]!;
              }
            } else if (ribU && av > b - 6 && !(sternGone(u) && u < L0 + 4)) {
              // Ribs line the planking; where it is gone they stand free, snapped
              // at a hashed height (the stern ones lowest).
              const k = h(X, 0, 0, SEED + 4);
              const snap = !gone ? top : (k < 0.5 ? top + 1 : k < 0.75 ? top * 0.72 : top * 0.5) - (sternGone(u) ? 12 : 0);
              if (w < snap) col = ribCol;
            } else if (!shell && u > 20 && w >= top - 6 && w < top - 3) {
              // Foredeck, with a hole stove in.
              if (ctx.noise2(Math.floor(u / 8) / 1.2, Math.floor(v / 8) / 1.2, SEED + 2) < 0.6) {
                const plank = Math.floor((v + 40) / 4);
                col = deckCol[Math.floor(h(plank, Math.floor((u + plank * 7 + 200) / 30), 0, SEED + 5) * deckCol.length)]!;
              }
            } else if (!shell && ribU && X % 12 === 0 && w >= top - 7 && w < top - 3 && u < 20 && u > -50) {
              col = ribCol; // a deck beam left spanning the open hull
            } else if (!shell && Y * M + 1 < SAND_IN) {
              col = sandCol[Math.floor(h(X >> 2, 0, Z >> 2, SEED + 6) * sandCol.length)]!;
            }
          }
        }
        if (col) vol.box(X * M, Y * M, Z * M, X * M + 1, Y * M + 1, Z * M + 1, col);
      }
    }
  vol.box(-72, -4, -32, 71, -3, 31, 0); // nothing below the sand bed

  // Mast: a square timber stepped on the keel amidships, leaning with the
  // heel (sheared in 2-voxel rows), snapped high with a splintered top.
  const deckW = sheer(MAST_U) - 4;
  const mastTop = deckW + 30;
  const mBase = toWorld(MAST_U, 0, 2);
  const mTip = toWorld(MAST_U, 0, mastTop);
  for (let y = Math.max(-2, Math.floor(mBase[1])); y <= Math.floor(mTip[1]); y++) {
    const t = (y - mBase[1]) / (mTip[1] - mBase[1]);
    const zc = Math.round((mBase[2] + (mTip[2] - mBase[2]) * t) / 2) * 2;
    const col = c(y > mTip[1] - 5 ? "driftwood.light" : (y >> 3) % 3 === 0 ? "driftwood.dark" : "driftwood.mid");
    vol.box(MAST_U - 2, y, zc - 2, MAST_U + 2, y, zc + 2, col);
  }
  const tipZ = Math.round(mTip[2] / 2) * 2;
  const tipY = Math.floor(mTip[1]);
  for (const [dx, dz, up] of [
    [-2, -2, 4],
    [0, -2, 2],
    [2, 0, 5],
    [-2, 2, 3],
    [1, 2, 1],
  ] as [number, number, number][])
    vol.box(MAST_U + dx, tipY + 1, tipZ + dz, MAST_U + dx, tipY + up, tipZ + dz, c("driftwood.light"));
  // The yard hangs askew from a parted halyard: one end high by the mast, the
  // other fouled on the rail. A square spar stepped in 4-voxel lengths.
  const yA = toWorld(MAST_U - 20, -4, mastTop - 6);
  const yB = toWorld(MAST_U + 24, 6, sheer(MAST_U + 24) - 1);
  const yardAt = (x: number): [number, number] => {
    const t = (Math.floor(x / 4) * 4 + 2 - yA[0]) / (yB[0] - yA[0]);
    return [Math.round(yA[1] + (yB[1] - yA[1]) * t), Math.round(yA[2] + (yB[2] - yA[2]) * t)];
  };
  for (let x = Math.round(yA[0]); x <= Math.round(yB[0]); x++) {
    const [yy, zz] = yardAt(x);
    vol.box(x, yy - 1, zz - 1, x, yy + 1, zz + 1, c("driftwood.dark"));
  }
  // The torn sail hangs from the yard (world -Y) down into the hull, in
  // 3-voxel folds, with a long rip, a few holes and a sewn patch.
  const sx0 = MAST_U - 19;
  const sx1 = MAST_U + 18;
  for (let x = sx0; x <= sx1; x++) {
    const [yy, zz] = yardAt(x);
    const yTop = yy - 2;
    const tear = 2 * Math.round((8 + (1 - (x - sx0) / (sx1 - sx0)) * 14 + (h(x >> 2, 0, 0, SEED + 8) - 0.5) * 6) / 2);
    const fold = Math.round(Math.sin(Math.floor(x / 3) * 1.7) * 1.2);
    for (let y = yTop; y >= yTop - tear; y--) {
      const z = zz + 2 + fold + Math.floor((yTop - y) / 8);
      if (vol.get(x, y, z) !== 0) break; // came to rest on the hull
      const rip = Math.abs(x - MAST_U + 2 + Math.floor((yTop - y) / 2)) < 1.3 && y < yTop - 3;
      if (rip || ctx.noise2(Math.floor(x / 2) / 2, Math.floor(y / 2) / 2, SEED + 9) > 0.8) continue;
      const patch = x >= MAST_U - 15 && x <= MAST_U - 9 && y <= yTop - 4 && y >= yTop - 11;
      vol.set(x, y, z, c(patch ? "sail.patch" : "sail.cloth"));
    }
  }

  // Rope: a stay from the masthead down to the high rail, a slack line to the sand, a coil.
  const rope = c("rope.mid");
  vol.line(toWorld(MAST_U, 0, mastTop - 2), toWorld(MAST_U + 22, -beam(MAST_U + 22) + 1, sheer(MAST_U + 22)), 0.9, rope);
  const a: V3 = toWorld(MAST_U, 0, mastTop - 4);
  const end: V3 = [MAST_U - 34, 0, -29];
  for (let i = 0; i <= 30; i++) {
    const t = i / 30;
    const p: V3 = [a[0] + (end[0] - a[0]) * t, a[1] + (end[1] - a[1]) * t - Math.sin(t * Math.PI) * 10, a[2] + (end[2] - a[2]) * t];
    vol.ell(p[0], Math.max(0.5, p[1]), p[2], 0.9, 0.9, 0.9, rope);
  }
  for (let ring = 0; ring < 2; ring++) {
    const r = 4 - ring * 1.5;
    for (let i = 0; i < 24; i++) {
      const ang = (i / 24) * Math.PI * 2;
      vol.set(Math.round(end[0] - 4 + Math.cos(ang) * r), ring, Math.round(end[2] + 1 + Math.sin(ang) * r * 0.8), rope);
    }
  }

  // Barnacle crusts (small proud clumps) and seaweed along the low port hull.
  const hullSet = new Set(["hull.mid", "hull.light", "hull.dark"].map((n) => c(n)));
  for (let x = -54; x <= 60; x += 3)
    for (let y = 1; y <= 12; y += 3) {
      if (ctx.noise2(x / 9, y / 5, SEED + 10) < 0.5 || h(x, y, 0, SEED + 11) < 0.35) continue;
      let z = -31;
      while (z < 20 && vol.get(x, y, z) === 0) z++;
      if (!hullSet.has(vol.get(x, y, z))) continue;
      const big = h(x, y, 1, SEED + 11) < 0.4;
      vol.box(x, y, z - 1, x + (big ? 1 : 0), y + (big ? 1 : 0), z - 1, c("barnacle"));
    }
  for (let x = -50; x <= 56; x += 2) {
    if (h(x >> 2, 1, 0, SEED + 12) < 0.4) continue;
    const y0 = 3 + Math.floor(h(x, 3, 0, SEED + 12) * 8);
    let z = -31;
    while (z < 20 && vol.get(x, y0, z) === 0) z++;
    if (!hullSet.has(vol.get(x, y0, z))) continue;
    for (let y = y0; y >= 0; y--) vol.set(x, y, z - 1, c("seaweed"));
    vol.set(x, 0, z - 2, c("seaweed"));
  }

  // A low drift of sand banked against the hull where it sinks in (4 × 4 cells).
  const sand = [c("sand.mid"), c("sand.dark"), c("sand.mid")];
  const touches = (x: number, z: number) => {
    const cc = vol.get(x, 0, z);
    return cc !== 0 && hullSet.has(cc);
  };
  for (let gz = -32; gz <= 28; gz += 4)
    for (let gx = -72; gx <= 68; gx += 4) {
      let near = 99;
      for (let dz = -8; dz <= 11; dz++)
        for (let dx = -8; dx <= 11; dx++) if (touches(gx + dx, gz + dz)) near = Math.min(near, Math.max(Math.abs(dx - 1.5), Math.abs(dz - 1.5)));
      if (near > 9) continue;
      const height = near < 3 ? 2 : near < 6 ? 1 : 0;
      if (height === 0) continue;
      const col = sand[Math.floor(h(gx, 1, gz, SEED + 13) * sand.length)]!;
      for (let z = gz; z < gz + 4; z++)
        for (let x = gx; x < gx + 4; x++) if (vol.get(x, 0, z) === 0) vol.box(x, -1, z, x, height - 1, z, col);
    }

  return { parts: [vol.part("wreck")] };
}

export default {
  assetId: "prop.shipwreck",
  version: 1,
  category: "prop",
  footprint: { width: 18, depth: 8 },
  blocksNavigation: true,
  provenance: {
    author: "symbios-3d-lead",
    tool: "symbios-voxel-pipeline",
    notes: "Beach wreck: 8.25 m hull lying over (heeled 40°) and half sunk in the sand, ribs standing free on the port side aft, snapped mast with a torn sail, rope, barnacles and seaweed. Includes a sand drift (sand.*) around and inside the hull.",
  },
  build,
} satisfies AssetSource;
