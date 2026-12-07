// Genesis Island terrain source. Deterministic: the same code always produces
// the same assets/runtime/terrain/island.json. Heights are integer 0.5 m steps
// on the 64 × 64 navigation grid (origin −32, 0, −32), so Go's navigation and
// the renderer read identical numbers.
//
// Hard constraints come from the shared fixtures (contracts/v1/fixtures):
// the creature stands at y 1.0 around (0.5, 2.5) and at y 0.5 at (7.6, 5.4),
// the old oak at y 1.5 on (−6, −8), the berry bush and carrot at 1.0, the pond
// bank at 0.5 on (8, 6), and the cabin's 4 × 5 cells from anchor (20, 40) are
// level at 1.0. src/scene/terrain/terrain.test.ts checks every one of them.
import type { TerrainData, TerrainSource, Surface, RampDir, PropPlacement } from "../../../apps/web/src/scene/terrain/terrain-data.ts";
import { readFileSync } from "node:fs";

/** The world manifest's navigation grid: construction anchors are its cells. */
const WORLD = (JSON.parse(readFileSync(new URL("../../../worlds/island/manifest.json", import.meta.url), "utf8")) as { spatial: { origin: { x: number; y: number; z: number }; gridWidth: number; gridDepth: number } }).spatial;

const W = 64;
const D = 64;
const ORIGIN = { x: -32, y: 0, z: -32 };
const SURFACE_INDEX: Record<Surface, number> = { grass: 0, meadow: 1, sand: 2, dirt: 3, path: 4, stone: 5, tilled: 6, pond_bed: 7 };

function hash(x: number, z: number, seed: number): number {
  let h = Math.imul(x | 0, 0x27d4eb2d) ^ Math.imul(z | 0, 0x165667b1) ^ Math.imul(seed | 0, 0x85ebca77);
  h = Math.imul(h ^ (h >>> 15), 0x2c1b3c6d);
  h = Math.imul(h ^ (h >>> 12), 0x297a2d39);
  return ((h ^ (h >>> 15)) >>> 0) / 4294967296;
}

function noise(x: number, z: number, seed: number): number {
  const xi = Math.floor(x);
  const zi = Math.floor(z);
  const fx = x - xi;
  const fz = z - zi;
  const sx = fx * fx * (3 - 2 * fx);
  const sz = fz * fz * (3 - 2 * fz);
  const a = hash(xi, zi, seed);
  const b = hash(xi + 1, zi, seed);
  const c = hash(xi, zi + 1, seed);
  const d = hash(xi + 1, zi + 1, seed);
  return a + (b - a) * sx + (c - a) * sz + (a - b - c + d) * sx * sz;
}

const inEllipse = (x: number, z: number, cx: number, cz: number, rx: number, rz: number) => ((x - cx) / rx) ** 2 + ((z - cz) / rz) ** 2 <= 1;

function build(): TerrainData {
  const heights = new Array<number>(W * D).fill(0);
  const surface = new Array<number>(W * D).fill(0);
  const set = (x: number, z: number, h: number, s: Surface) => {
    heights[z * W + x] = h;
    surface[z * W + x] = SURFACE_INDEX[s];
  };
  const get = (x: number, z: number) => heights[z * W + x]!;
  const setSurface = (x: number, z: number, s: Surface) => (surface[z * W + x] = SURFACE_INDEX[s]);
  const surf = (x: number, z: number) => surface[z * W + x]!;

  // Highland shape helpers (world metres). Tier heights are in 0.5 m steps.
  const coastAt = (wx: number, wz: number) => {
    const ang = Math.atan2(wz, wx);
    return 28.4 + 2.0 * (noise(Math.cos(ang) * 2.4 + 7, Math.sin(ang) * 2.4 + 3, 11) - 0.5) * 2 + (wz > 0 ? 0.5 : 0);
  };
  // Superellipse distance: fills the square grid better than a disc.
  const radius = (wx: number, wz: number) => (Math.abs(wx) ** 2.7 + Math.abs(wz) ** 2.7) ** (1 / 2.7);
  /** Northern ridge: terraces rising to 6 m, with a lower valley in the middle. */
  const ridge = (wx: number, wz: number) => {
    const valley = Math.max(0, 1 - Math.abs(wx - 1) / 7) * 4.5;
    const d = -wz - 16.8 + 3.2 * (noise(wx * 0.13 + 4, 2, 21) - 0.5) - valley;
    if (d < 0) return 0;
    const tiers = [5, 9, 12];
    const bands = [0, 4.2, 8.4];
    let h = 0;
    for (let i = 0; i < tiers.length; i++) if (d >= bands[i]! + (noise(wx * 0.2, i * 5, 22) - 0.5) * 1.6) h = tiers[i]!;
    return h;
  };
  /** Western forest plateau behind the cabin. */
  const west = (wx: number, wz: number) => {
    const edge = -16.5 + 2.4 * (noise(wz * 0.14, 1, 23) - 0.5) * 2 - (wz > 14 ? (wz - 14) * 0.6 : 0);
    if (wx > edge) return 0;
    return wx < edge - 5.5 + 2 * (noise(wz * 0.2, 9, 24) - 0.5) ? 6 : 3;
  };
  /** Eastern pine plateau behind the meadow. */
  const east = (wx: number, wz: number) => {
    if (wz > 13 || inEllipse(wx, wz, 9, 7, 7.6, 6.6)) return 0;
    const edge = 17.2 + 2.4 * (noise(wz * 0.15, 3, 25) - 0.5) * 2 + (wz > 6 ? (wz - 6) * 0.7 : 0);
    if (wx < edge) return 0;
    return wx > edge + 5 + 2 * (noise(wz * 0.2, 7, 26) - 0.5) ? 7 : 4;
  };

  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      // Cell centre in world metres.
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      const coast = coastAt(wx, wz);
      const r = radius(wx * 1.0, wz * 0.98);
      if (r > coast + 3) {
        set(x, z, -2, "sand");
        continue;
      }
      if (r > coast) {
        set(x, z, -1, "sand");
        continue;
      }
      set(x, z, 2, "grass");
      // South-east meadow, one step down, holding the pond.
      if (inEllipse(wx, wz, 9, 7, 6.5, 5.5)) set(x, z, 1, "meadow");
      // North-west hill: the old oak's terrace (1.5 m), a knoll (2.0 m) and a crown (2.5 m).
      if (inEllipse(wx, wz, -9, -11, 7.6, 6.8)) set(x, z, 3, "grass");
      if (inEllipse(wx, wz, -12.5, -14.5, 4.4, 3.8)) set(x, z, 4, "grass");
      if (inEllipse(wx, wz, -13.5, -15.5, 2.2, 1.9)) set(x, z, 5, "stone");
      // North-east rocky outcrop.
      if (inEllipse(wx, wz, 13, -12.5, 3.6, 3.0)) set(x, z, 3, "stone");
      if (inEllipse(wx, wz, 13.6, -13.2, 1.7, 1.4)) set(x, z, 4, "stone");
      // Highlands around the pinned core.
      const hh = Math.max(ridge(wx, wz), west(wx, wz), east(wx, wz));
      if (hh > get(x, z)) set(x, z, hh, hh >= 10 && noise(wx * 0.3, wz * 0.3, 27) > 0.35 ? "stone" : "grass");
      // Beach only where the land is low; highlands meet the sea as cliffs.
      const beachWidth = wz > 4 ? 3.6 : 2.0;
      if (get(x, z) <= 2 && r > coast - beachWidth) set(x, z, 1, "sand");
    }

  // Rocky shoulders where the hill meets the coast.
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const h = get(x, z);
      if (h < 3) continue;
      let maxDrop = 0;
      for (const [dx, dz] of [
        [1, 0],
        [-1, 0],
        [0, 1],
        [0, -1],
      ] as const) {
        const nx = x + dx;
        const nz = z + dz;
        if (nx < 0 || nz < 0 || nx >= W || nz >= D) continue;
        maxDrop = Math.max(maxDrop, h - get(nx, nz));
      }
      if (maxDrop >= 3 && surf(x, z) === SURFACE_INDEX.grass && noise(x * 0.35, z * 0.35, 5) > 0.58) setSurface(x, z, "stone");
    }

  // Pond: bed at 0 m, water at 0.375 m, one step below the 0.5 m meadow bank.
  const pondCells: number[] = [];
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      if (inEllipse(wx, wz, 10, 7.6, 2.6, 2.2)) {
        set(x, z, 0, "pond_bed");
        pondCells.push(z * W + x);
      }
    }

  // A sea stack and a pair of tidal rocks for the southern view.
  const stack = (cx: number, cz: number, h: number) => {
    const x = cx - ORIGIN.x;
    const z = cz - ORIGIN.z;
    set(x, z, h, "stone");
  };
  stack(-27, 26, 4);
  stack(-26, 26, 2);
  stack(-27, 27, 1);
  stack(26, 27, 2);
  stack(27, 27, 1);
  stack(28, -27, 7);
  stack(28, -26, 3);

  // Garden: tilled beds around the carrot (2.5, 9.5), on the 1.0 m plateau.
  for (let z = 40; z <= 42; z++) for (let x = 33; x <= 36; x++) setSurface(x, z, "tilled");

  // Cabin plot: anchor (20, 40), 4 × 5 cells, level at 1.0 m, plus a porch strip to the north.
  for (let z = 39; z <= 44; z++) for (let x = 19; x <= 24; x++) set(x, z, 2, z === 39 || x === 19 || x === 24 ? "dirt" : "grass");

  // Paths (dirt), as cell polylines.
  const path = (pts: [number, number][]) => {
    for (let i = 1; i < pts.length; i++) {
      let [x0, z0] = pts[i - 1]!;
      const [x1, z1] = pts[i]!;
      while (x0 !== x1 || z0 !== z1) {
        const s = surf(x0, z0);
        if (s !== SURFACE_INDEX.tilled && s !== SURFACE_INDEX.pond_bed && s !== SURFACE_INDEX.stone) setSurface(x0, z0, "path");
        if (Math.abs(x1 - x0) >= Math.abs(z1 - z0)) x0 += Math.sign(x1 - x0);
        else z0 += Math.sign(z1 - z0);
      }
      setSurface(x1, z1, "path");
    }
  };
  path([
    [21, 38],
    [25, 37],
    [29, 35],
    [32, 35],
    [35, 35],
    [36, 35],
    [38, 37],
  ]);
  path([
    [32, 35],
    [33, 38],
    [33, 39],
  ]);
  path([
    [32, 35],
    [34, 31],
    [35, 29],
  ]);
  path([
    [29, 35],
    [27, 30],
    [27, 26],
  ]);

  // Stairs. The meadow step on the creature's route to the pond, and the hill terrace.
  const ramps: { x: number; z: number; dir: RampDir }[] = [
    { x: 36, z: 35, dir: "w" },
    { x: 27, z: 26, dir: "w" },
  ];
  for (const r of ramps) setSurface(r.x, r.z, "path");

  // Make sure every ramp spans exactly one step (validated again by the pipeline).
  for (const r of ramps) {
    const d = r.dir === "w" ? [-1, 0] : r.dir === "e" ? [1, 0] : r.dir === "n" ? [0, -1] : [0, 1];
    const hi = get(r.x + d[0]!, r.z + d[1]!);
    if (hi !== get(r.x, r.z) + 1) throw new Error(`island: ramp ${r.x},${r.z} spans ${get(r.x, r.z)}→${hi}`);
  }

  const props: PropPlacement[] = [
    { assetId: "prop.fence.garden", x: 3, z: 9.5, rotation: 0 },
    { assetId: "prop.woodpile", x: -7.5, z: 12, rotation: 1 },
    { assetId: "prop.lantern_post", x: -11.5, z: 7.5, rotation: 0 },
    { assetId: "prop.stump_seat", x: 1.5, z: 4.5, rotation: 0 },
    { assetId: "prop.signpost", x: 3.5, z: 2.5, rotation: 3 },
    { assetId: "prop.crate_stack", x: -7.5, z: 9.5, rotation: 0 },
  ];
  props.push(...forest(get, surf));

  return {
    terrainId: "terrain.island",
    version: 1,
    origin: ORIGIN,
    worldGrid: { origin: WORLD.origin, gridWidth: WORLD.gridWidth, gridDepth: WORLD.gridDepth },
    cellSizeMeters: 1,
    heightStepMeters: 0.5,
    gridWidth: W,
    gridDepth: D,
    seaLevelMeters: 0.25,
    heights,
    surface,
    ponds: [{ id: "pond", levelMeters: 0.375, cells: pondCells }],
    ramps,
    props,
    scatterSeed: 20261207,
  };
}

/**
 * Cosmetic forests, shrubs and boulders on the highlands and the outer
 * plateau, never inside the pinned core where the fixtures and the synthetic
 * day walk (proposal P1: make these world entities so navigation sees them).
 */
function forest(get: (x: number, z: number) => number, surf: (x: number, z: number) => number): PropPlacement[] {
  const out: PropPlacement[] = [];
  const placed: [number, number, number][] = [];
  const core = (wx: number, wz: number) =>
    (wx > -15 && wx < 11 && wz > -9 && wz < 22) || inEllipse(wx, wz, 10, 7.6, 5, 4.5) || inEllipse(wx, wz, -6, -8, 5, 5) || (wx > -8 && wx < 5 && wz > -14 && wz < -4);
  const flat = (x: number, z: number) => {
    const h = get(x, z);
    for (const [dx, dz] of [
      [1, 0],
      [-1, 0],
      [0, 1],
      [0, -1],
    ] as const) {
      const nx = x + dx;
      const nz = z + dz;
      if (nx < 0 || nz < 0 || nx >= W || nz >= D || get(nx, nz) !== h) return false;
    }
    return true;
  };
  const clear = (wx: number, wz: number, r: number) => placed.every(([px, pz, pr]) => Math.hypot(px - wx, pz - wz) >= Math.max(r, pr));
  for (let z = 1; z < D - 1; z++)
    for (let x = 1; x < W - 1; x++) {
      const wx = ORIGIN.x + x + 0.5 + (hash(x, z, 41) - 0.5) * 0.5;
      const wz = ORIGIN.z + z + 0.5 + (hash(x, z, 42) - 0.5) * 0.5;
      if (core(wx, wz)) continue;
      const h = get(x, z);
      const s = surf(x, z);
      if (h < 2) continue;
      const rot = Math.floor(hash(x, z, 43) * 4);
      const roll = hash(x, z, 44);
      const grove = noise(wx * 0.11, wz * 0.11, 31);
      if (s === SURFACE_INDEX.stone) {
        if (roll < 0.06 && clear(wx, wz, 2.4)) {
          out.push({ assetId: hash(x, z, 45) < 0.5 ? "prop.boulder" : "prop.boulder_small", x: wx, z: wz, rotation: rot });
          placed.push([wx, wz, 1.6]);
        }
        continue;
      }
      if (s !== SURFACE_INDEX.grass && s !== SURFACE_INDEX.meadow) continue;
      const density = grove > 0.52 ? 0.34 : grove > 0.4 ? 0.1 : 0.025;
      if (roll < density && flat(x, z)) {
        const high = h >= 6;
        const kind = hash(x, z, 46);
        const assetId = high
          ? kind < 0.62 ? "flora.pine.tall" : "flora.pine.small"
          : h >= 4
            ? kind < 0.45 ? "flora.pine.tall" : kind < 0.75 ? "flora.pine.small" : "flora.tree.round"
            : kind < 0.5 ? "flora.tree.round" : kind < 0.75 ? "flora.tree.round_small" : "flora.pine.small";
        const r = assetId === "flora.tree.round" || assetId === "flora.pine.tall" ? 2.6 : 2.0;
        if (clear(wx, wz, r)) {
          out.push({ assetId, x: wx, z: wz, rotation: rot });
          placed.push([wx, wz, r]);
          continue;
        }
      }
      if (roll > 0.955 && clear(wx, wz, 1.6)) {
        out.push({ assetId: hash(x, z, 47) < 0.75 ? "flora.shrub" : "prop.boulder_small", x: wx, z: wz, rotation: rot });
        placed.push([wx, wz, 1.2]);
      }
    }
  for (const p of out) {
    p.x = Math.round(p.x * 16) / 16;
    p.z = Math.round(p.z * 16) / 16;
  }
  return out;
}

export default { build } satisfies TerrainSource;
