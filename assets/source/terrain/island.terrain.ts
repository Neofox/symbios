// Genesis Island terrain source. Deterministic: the same code always produces
// the same block world (assets/runtime/world/island.blocks.json.gz). Heights are integer 0.5 m steps
// per 1 m cell. This heightfield is an offline authoring input of the asset pipeline only.
//
// Terrain and construction share the world manifest's 256 × 256 grid
// at origin (−128, 0, −128).
//
// Hard constraints come from the shared fixtures (contracts/v1/fixtures), all
// inside the "home valley" core: the creature stands at y 1.0 around (0.5, 2.5)
// and at y 0.5 at (7.6, 5.4), the old oak at y 1.5 on (−6, −8), the berry bush
// and carrot at 1.0, the pond bank at 0.5 on (8, 6), and the cabin's 4 × 5
// cells from anchor (116, 136) are level at 1.0. src/scene/pipeline/island-blocks.test.ts
// checks every one of them. The core keeps the original 64 × 64 island's shapes;
// the world around it is new.
//
// Layout (world metres; +X east, −Z north; the default camera looks from the south-east):
//   north      the Spine: a terraced range with several summits (to 23 m), a spring, a cave mouth, a ruined watchtower
//   north-east an upland lake with an islet; a quarry on the mountain's east flank
//   east       the plateau, an orchard, a wildflower meadow, the stone-circle hill
//   south-east a cliff headland with a ruined arch
//   south      open fields (buildable), dunes, a beach cove with a shipwreck
//   south-west an autumn birch wood, a clay pit, a lagoon marsh
//   west       pine highlands with a sheltered mushroom terrace
import world from "../../../worlds/island/manifest.json" with { type: "json" };
import SITES from "./island-sites.json" with { type: "json" };
import { SURFACES, type PropPlacement, type RampDir, type Surface, type TerrainData, type TerrainSource } from "../../../apps/web/src/scene/pipeline/island-authoring.ts";

/** The authored terrain samples one column per metre, with heights relative to sea level. */
const { origin, size, blockMeters } = world.blocks.volume;
const WORLD = {
  gridWidth: size.x * blockMeters,
  gridDepth: size.z * blockMeters,
  origin: { x: origin.x, y: 0, z: origin.z },
};

const { gridWidth: W, gridDepth: D, origin: ORIGIN } = WORLD;
const S = Object.fromEntries(SURFACES.map((n, i) => [n, i])) as Record<Surface, number>;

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

/** Three-octave value noise in [0, 1). */
function fbm(x: number, z: number, seed: number): number {
  return (noise(x, z, seed) * 4 + noise(x * 2.03 + 17, z * 2.03 + 9, seed + 1) * 2 + noise(x * 4.1 + 3, z * 4.1 + 31, seed + 2)) / 7;
}

const inEllipse = (x: number, z: number, cx: number, cz: number, rx: number, rz: number) => ((x - cx) / rx) ** 2 + ((z - cz) / rz) ** 2 <= 1;
const ellipseD = (x: number, z: number, cx: number, cz: number, rx: number, rz: number) => Math.sqrt(((x - cx) / rx) ** 2 + ((z - cz) / rz) ** 2);

/** Position of the projection of (px, pz) along segment a→b, clamped to [0, 1]. */
function segParam(px: number, pz: number, ax: number, az: number, bx: number, bz: number): number {
  const vx = bx - ax;
  const vz = bz - az;
  return Math.max(0, Math.min(1, ((px - ax) * vx + (pz - az) * vz) / (vx * vx + vz * vz)));
}

function segDist(px: number, pz: number, ax: number, az: number, bx: number, bz: number): number {
  const vx = bx - ax;
  const vz = bz - az;
  const t = Math.max(0, Math.min(1, ((px - ax) * vx + (pz - az) * vz) / (vx * vx + vz * vz)));
  return Math.hypot(px - ax - vx * t, pz - az - vz * t);
}

// ---------------------------------------------------------------------------
// The home valley: the original 64 × 64 island's shapes, minus its coast.

/** Old island radius (superellipse) and coastline: the core is everything inside. */
const coreRadius = (wx: number, wz: number) => (Math.abs(wx) ** 2.7 + Math.abs(wz * 0.98) ** 2.7) ** (1 / 2.7);
const coreCoast = (wx: number, wz: number) => {
  const ang = Math.atan2(wz, wx);
  return 28.4 + 2.0 * (noise(Math.cos(ang) * 2.4 + 7, Math.sin(ang) * 2.4 + 3, 11) - 0.5) * 2 + (wz > 0 ? 0.5 : 0);
};
const inCore = (wx: number, wz: number) => coreRadius(wx, wz) <= coreCoast(wx, wz);
/** The pinned home area: fixture entities, the synthetic day's routes and the cabin. Never carved or forested. */
const pinned = (wx: number, wz: number) =>
  (wx > -16 && wx < 16 && wz > -16 && wz < 24) || inEllipse(wx, wz, 10, 7.6, 5, 4.5) || inEllipse(wx, wz, -6, -8, 5, 5);

/** Northern ridge: terraces rising to 6 m, with a lower notch in the middle (the way north). */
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
/** Western plateau behind the cabin. */
const westPlateau = (wx: number, wz: number) => {
  const edge = -16.5 + 2.4 * (noise(wz * 0.14, 1, 23) - 0.5) * 2 - (wz > 14 ? (wz - 14) * 0.6 : 0);
  if (wx > edge) return 0;
  return wx < edge - 5.5 + 2 * (noise(wz * 0.2, 9, 24) - 0.5) ? 6 : 3;
};
/** Eastern plateau behind the meadow. */
const eastPlateau = (wx: number, wz: number) => {
  if (wz > 13 || inEllipse(wx, wz, 9, 7, 7.6, 6.6)) return 0;
  const edge = 17.2 + 2.4 * (noise(wz * 0.15, 3, 25) - 0.5) * 2 + (wz > 6 ? (wz - 6) * 0.7 : 0);
  if (wx < edge) return 0;
  return wx > edge + 5 + 2 * (noise(wz * 0.2, 7, 26) - 0.5) ? 7 : 4;
};

function coreCell(wx: number, wz: number): [number, Surface] {
  let h = 2;
  let s: Surface = "grass";
  // South-east meadow, one step down, holding the pond.
  if (inEllipse(wx, wz, 9, 7, 6.5, 5.5)) [h, s] = [1, "meadow"];
  // North-west hill: the old oak's terrace (1.5 m), a knoll (2.0 m) and a crown (2.5 m).
  if (inEllipse(wx, wz, -9, -11, 7.6, 6.8)) [h, s] = [3, "grass"];
  if (inEllipse(wx, wz, -12.5, -14.5, 4.4, 3.8)) [h, s] = [4, "grass"];
  if (inEllipse(wx, wz, -13.5, -15.5, 2.2, 1.9)) [h, s] = [5, "stone"];
  // North-east rocky outcrop.
  if (inEllipse(wx, wz, 13, -12.5, 3.6, 3.0)) [h, s] = [3, "stone"];
  if (inEllipse(wx, wz, 13.6, -13.2, 1.7, 1.4)) [h, s] = [4, "stone"];
  const hh = Math.max(ridge(wx, wz), westPlateau(wx, wz), eastPlateau(wx, wz));
  if (hh > h) [h, s] = [hh, hh >= 10 && noise(wx * 0.3, wz * 0.3, 27) > 0.35 ? "stone" : "grass"];
  return [h, s];
}

// ---------------------------------------------------------------------------
// The world around it.

/** Island coastline: superellipse radius vs a noisy coast with two bays. */
const islandRadius = (wx: number, wz: number) => (Math.abs(wx) ** 2.4 + Math.abs(wz) ** 2.4) ** (1 / 2.4);
function coastAt(wx: number, wz: number): number {
  const ang = Math.atan2(wz, wx);
  const cx = Math.cos(ang);
  const sz = Math.sin(ang);
  let c = 113 + 9 * (fbm(cx * 1.6 + 5, sz * 1.6 + 5, 61) - 0.5) * 2 + 3 * (noise(cx * 6 + 2, sz * 6 + 8, 62) - 0.5);
  // South cove (beach and shipwreck) and the east estuary (river mouth).
  const bay = (a0: number, width: number, depth: number) => {
    const da = Math.atan2(Math.sin(ang - a0), Math.cos(ang - a0));
    return depth * Math.max(0, 1 - (da / width) ** 2);
  };
  c -= bay(Math.PI / 2 - 0.08, 0.32, 15);
  c -= bay(-0.05, 0.12, 9);
  return c;
}

/** Named sites kept clear of forests, for landmarks and future POIs. */
export { SITES };

/** The quarry's centre: a terraced cut, floor at 6.5 m, benches at 8 and 9.5 m. */
const QUARRY = { x: 54, z: -81 };

/**
 * Level pads for multi-cell landmarks: footprint `w × d` cells centred on the
 * pivot (x, z), plus a one-cell margin, at `h` height steps.
 */
const PADS: { id: string; x: number; z: number; w: number; d: number; h: number; surface?: Surface }[] = [
  { id: "watchtower", x: -51.5, z: -68.5, w: 5, d: 5, h: 16 },
  { id: "cave", x: -29.5, z: -61, w: 5, d: 2, h: 13 },
];

function outerCell(wx: number, wz: number): [number, Surface] {
  const n = (f: number, seed: number) => fbm(wx * f, wz * f, seed);
  let h = 2;
  let s: Surface = "grass";
  // Lowland: broad half-metre swells.
  const roll = n(0.022, 51);
  if (roll > 0.6) h = 4;
  else if (roll > 0.5) h = 3;
  if (n(0.03, 52) > 0.6) s = "meadow";

  // North upland (the lake shelf), level with the home valley's ridge.
  if (wz < -24 + 8 * (n(0.04, 53) - 0.5) && Math.abs(wx - 4) < 82 + 14 * (n(0.03, 54) - 0.5)) {
    h = 12;
    if (n(0.05, 55) > 0.64) h = 13;
    s = n(0.04, 56) > 0.55 ? "forest" : "grass";
  }
  // East plateau, stepping down toward the coast.
  if (wx > 18 && wz < 12 + 6 * (n(0.05, 57) - 0.5) && wz > -30) {
    const e = wx + 8 * (n(0.04, 58) - 0.5);
    const t = e < 46 ? 7 : e < 62 ? 5 : 0;
    if (t > h) [h, s] = [t, n(0.05, 59) > 0.62 ? "meadow" : "grass"];
  }
  // West highlands: three tiers of pine forest rising inland.
  const westCut = 24 + 10 * (n(0.03, 60) - 0.5); // the highlands give way to the birch hills in the south
  if (wz < westCut) {
    const e = -wx + 10 * (n(0.035, 63) - 0.5);
    const t = e > 86 ? 18 : e > 66 ? 14 : e > 44 ? 10 : e > 22 ? 6 : 0;
    if (t > h) [h, s] = [t, n(0.06, 64) > 0.3 ? "forest" : "grass"];
  }
  // South-west birch hills.
  const bw = ellipseD(wx, wz, -56, 48, 34, 28) + 0.25 * (n(0.05, 65) - 0.5);
  if (bw < 1) {
    const hill = n(0.045, 66);
    h = hill > 0.62 ? 7 : hill > 0.5 ? 5 : 4;
    s = "autumn";
  }
  // The Spine: a terraced range across the north. Several summits along the
  // ridge (the highest 23 m), spurs and gullies down its flanks, 1.5 m tiers;
  // bare rock only near the tops (and on cliffs, see the rocky shoulders),
  // alpine grass and forest on the terraces below.
  const along = segParam(wx, wz, -78, -82, 46, -96);
  const md = segDist(wx, wz, -78, -82, 46, -96) + 14 * (n(0.07, 81) - 0.5);
  const summits = 6 * Math.max(0, Math.sin(along * Math.PI * 3.2 + 0.6)) ** 2;
  const peak = Math.max(0, 1 - Math.hypot(wx + 14, wz + 92) / 26) * 10;
  const hm = 42 - md * 1.25 + 10 * (n(0.045, 67) - 0.5) + peak + summits;
  if (hm > 13) {
    const t = Math.min(46, 13 + Math.floor((hm - 13) / 3) * 3);
    const alpine = n(0.08, 68);
    const ts: Surface = t >= 43 ? "rock" : t >= 31 ? (alpine > 0.62 ? "rock" : alpine > 0.5 ? "stone" : "meadow") : n(0.06, 69) > 0.32 ? "forest" : "grass";
    if (t > h) [h, s] = [t, ts];
  }
  // Stone-circle hill: a flat crown inside a ring of terraces.
  const sc = Math.hypot(wx - 80, wz + 6) + 3 * (n(0.08, 70) - 0.5);
  if (sc < 9) [h, s] = [9, "meadow"];
  else if (sc < 14 && h < 7) [h, s] = [7, "grass"];
  // South-east headland: sea cliffs with a flat top.
  if (ellipseD(wx, wz, 92, 70, 24, 17) + 0.2 * (n(0.06, 71) - 0.5) < 1) [h, s] = [Math.max(h, 9), n(0.07, 72) > 0.6 ? "stone" : "grass"];
  // Mushroom glade. Keep the moss below the highland forest, one half-metre
  // step above the shelf to the east so runoff can leave the glade.
  const mg = ellipseD(wx, wz, -74, -22, 12, 10) + 0.25 * (n(0.08, 73) - 0.5);
  if (mg < 1) [h, s] = [11, mg < 0.8 ? "glade" : "forest"];
  // Open fields south of the valley: flat and buildable.
  if (ellipseD(wx, wz, 4, 58, 46, 26) + 0.15 * (n(0.04, 74) - 0.5) < 1) [h, s] = [2, n(0.05, 75) > 0.55 ? "meadow" : "grass"];
  // Orchard and the beehive meadow, on gentle shelves.
  if (ellipseD(wx, wz, 39, 25, 15, 11) < 1) [h, s] = [3, "grass"];
  if (ellipseD(wx, wz, 74, 40, 17, 13) + 0.2 * (n(0.07, 76) - 0.5) < 1) [h, s] = [3, "meadow"];
  // Clay pit: a shallow dig in the south-west lowland.
  if (ellipseD(wx, wz, -30, 86, 9, 5.5) < 1) [h, s] = [1, "clay"];
  else if (ellipseD(wx, wz, -30, 86, 12, 8) < 1 && h > 2) h = 2;
  return [h, s];
}

function build(): TerrainData {
  const heights = new Array<number>(W * D).fill(0);
  const surface = new Array<number>(W * D).fill(0);
  const idx = (x: number, z: number) => z * W + x;
  const set = (x: number, z: number, h: number, s: Surface) => {
    heights[idx(x, z)] = h;
    surface[idx(x, z)] = S[s];
  };
  const get = (x: number, z: number) => heights[idx(x, z)]!;
  const surf = (x: number, z: number) => surface[idx(x, z)]!;
  const setSurface = (x: number, z: number, s: Surface) => (surface[idx(x, z)] = S[s]);
  const cellOf = (wx: number, wz: number): [number, number] => [Math.floor(wx - ORIGIN.x), Math.floor(wz - ORIGIN.z)];
  const core = new Uint8Array(W * D);

  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      const r = islandRadius(wx, wz);
      const coast = coastAt(wx, wz);
      if (r > coast + 6) {
        set(x, z, -2, "sand");
        continue;
      }
      if (r > coast) {
        set(x, z, -1, "sand");
        continue;
      }
      if (inCore(wx, wz)) {
        core[idx(x, z)] = 1;
        const [h, s] = coreCell(wx, wz);
        set(x, z, h, s);
        continue;
      }
      let [h, s] = outerCell(wx, wz);
      // Beaches where the land is low; high ground meets the sea as cliffs.
      const south = wz > 60;
      const beachWidth = south ? 9 + 4 * fbm(wx * 0.05, 3, 77) : 4.5;
      if (h <= 4 && r > coast - beachWidth) [h, s] = [1, "sand"];
      else if (south && h <= 4 && r > coast - beachWidth - 10) [h, s] = [fbm(wx * 0.09, wz * 0.09, 78) > 0.52 ? 3 : 2, "dune"];
      set(x, z, h, s);
    }

  // Lagoon and marsh on the west coast: the sea comes in, reeds and mud around it.
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      const d = ellipseD(wx, wz, -96, 72, 16, 10) + 0.3 * (fbm(wx * 0.1, wz * 0.1, 79) - 0.5);
      if (d < 1) set(x, z, -1, "marsh");
      else if (d < 1.7 && get(x, z) >= 0 && !core[idx(x, z)]) set(x, z, 1, "marsh");
    }

  // Rocky shoulders where any land drops three steps or more.
  for (let z = 1; z < D - 1; z++)
    for (let x = 1; x < W - 1; x++) {
      const h = get(x, z);
      if (h < 3) continue;
      let maxDrop = 0;
      for (const [dx, dz] of [
        [1, 0],
        [-1, 0],
        [0, 1],
        [0, -1],
      ] as const)
        maxDrop = Math.max(maxDrop, h - get(x + dx, z + dz));
      const s = surf(x, z);
      // On the Spine's 3-step tiers only real cliffs (4+ steps) turn to rock.
      if (maxDrop >= (h >= 17 ? 4 : 3) && (s === S.grass || s === S.forest || s === S.meadow) && noise(x * 0.35, z * 0.35, 5) > 0.55) setSurface(x, z, h >= 17 ? "rock" : "stone");
    }

  // Upland lake: bed two steps below its banks, an islet with a landmark.
  const lakeCells: number[] = [];
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      const d = ellipseD(wx, wz, 50, -44, 19, 11.5) + 0.12 * (fbm(wx * 0.12, wz * 0.12, 80) - 0.5);
      if (d < 1.25 && d >= 1) set(x, z, 12, d < 1.1 ? "sand" : surf(x, z) === S.forest ? "grass" : (SURFACES[surf(x, z)] as Surface));
      if (d >= 1) continue;
      if (Math.hypot(wx - 57, wz + 45) < 3.4) {
        set(x, z, 13, Math.hypot(wx - 57, wz + 45) < 2.2 ? "meadow" : "stone");
        continue;
      }
      set(x, z, d < 0.6 ? 9 : 10, "pond_bed");
      lakeCells.push(idx(x, z));
    }

  // River: from the spring under the Spine into the lake, and from the lake
  // east to the estuary. Each channel has a bank profile that never rises
  // downstream; a run of equal bank is a pool at bank·0.5 − 0.125 m (the
  // lake's rule, so river and lake meet level) with its bed one step below,
  // and lower neighbours are raised into banks. Where pools of different
  // levels touch, the renderer draws a waterfall. At the coast the channel
  // opens into a sea inlet.
  const isLake = new Uint8Array(W * D);
  for (const c of lakeCells) isLake[c] = 1;
  const riverPools = new Map<number, number[]>();
  const inChannel = new Int16Array(W * D).fill(-99);
  const channel = (pts: [number, number, number][]) => {
    const samples: { x: number; z: number; r: number; bank: number }[] = [];
    for (let i = 1; i < pts.length; i++) {
      const [ax, az, ar] = pts[i - 1]!;
      const [bx, bz, br] = pts[i]!;
      const n = Math.max(1, Math.ceil(Math.hypot(bx - ax, bz - az) / 0.5));
      for (let k = i === 1 ? 0 : 1; k <= n; k++) samples.push({ x: ax + ((bx - ax) * k) / n, z: az + ((bz - az) * k) / n, r: ar + ((br - ar) * k) / n, bank: 0 });
    }
    let bank = Infinity;
    for (const s of samples) {
      const [cx, cz] = cellOf(s.x, s.z);
      const R = Math.ceil(s.r);
      let ground = Infinity;
      for (let z = cz - R; z <= cz + R; z++)
        for (let x = cx - R; x <= cx + R; x++)
          if (!isLake[idx(x, z)] && Math.hypot(ORIGIN.x + x + 0.5 - s.x, ORIGIN.z + z + 0.5 - s.z) <= s.r) ground = Math.min(ground, get(x, z));
      bank = Math.min(bank, ground);
      s.bank = bank;
    }
    // Each cell takes the bank of the nearest sample that covers it.
    const best = new Map<number, [number, number]>();
    for (const s of samples) {
      const [cx, cz] = cellOf(s.x, s.z);
      const R = Math.ceil(s.r);
      for (let z = cz - R; z <= cz + R; z++)
        for (let x = cx - R; x <= cx + R; x++) {
          const i = idx(x, z);
          const d = Math.hypot(ORIGIN.x + x + 0.5 - s.x, ORIGIN.z + z + 0.5 - s.z);
          if (d > s.r || isLake[i] || pinned(ORIGIN.x + x + 0.5, ORIGIN.z + z + 0.5)) continue;
          const b = best.get(i);
          if (!b || d < b[0]) best.set(i, [d, s.bank]);
        }
    }
    for (const [i, [, b]] of best) {
      if (inChannel[i]! !== -99 && inChannel[i]! <= b) continue; // a crossing channel keeps the lower pool
      inChannel[i] = b;
    }
  };
  channel([
    [4, -70, 3.2], // the spring pool at the mountain's foot
    [8, -66, 1.4],
    [15, -61, 1.5],
    [22, -56, 1.6],
    [30, -53, 1.8],
    [37, -51, 2],
  ]);
  channel([
    [62, -37, 2.2],
    [71, -32, 2],
    [79, -27, 2],
    [87, -21, 2.2],
    [95, -14, 2.4],
    [103, -8, 3],
    [116, -4, 4],
  ]);
  for (let i = 0; i < W * D; i++) {
    const b = inChannel[i]!;
    if (b === -99) continue;
    const x = i % W;
    const z = Math.floor(i / W);
    if (b <= 1) {
      set(x, z, -1, "sand"); // estuary: the sea comes in
      continue;
    }
    set(x, z, b - 1, "pond_bed");
    const list = riverPools.get(b) ?? [];
    list.push(i);
    riverPools.set(b, list);
  }
  // Banks: no dry neighbour may sit below the water it holds.
  for (const [b, cells] of riverPools)
    for (const i of cells) {
      const x = i % W;
      const z = Math.floor(i / W);
      for (let dz = -1; dz <= 1; dz++)
        for (let dx = -1; dx <= 1; dx++) {
          const j = idx(x + dx, z + dz);
          if (inChannel[j]! !== -99 || isLake[j] || get(x + dx, z + dz) < 0) continue;
          if (get(x + dx, z + dz) < b) set(x + dx, z + dz, b, SURFACES[surf(x + dx, z + dz)] as Surface);
        }
    }

  // Home pond: bed at 0 m, water at 0.375 m, one step below the 0.5 m meadow bank.
  const pondCells: number[] = [];
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      if (inEllipse(wx, wz, 10, 7.6, 2.6, 2.2)) {
        set(x, z, 0, "pond_bed");
        pondCells.push(idx(x, z));
      }
    }

  // Garden: tilled beds around the carrot (2.5, 9.5), on the 1.0 m plateau.
  const C = (wx: number, wz: number) => cellOf(wx, wz);
  {
    const [x0, z0] = C(1, 8);
    for (let z = z0; z <= z0 + 2; z++) for (let x = x0; x <= x0 + 3; x++) setSurface(x, z, "tilled");
  }
  // The cabin plot begins at (−12, 8) in world metres, with a porch strip to the north.
  {
    const [ax, az] = cellOf(-12, 8);
    for (let z = az - 1; z <= az + 4; z++) for (let x = ax - 1; x <= ax + 4; x++) set(x, z, 2, z === az - 1 || x === ax - 1 || x === ax + 4 ? "dirt" : "grass");
  }

  // Landmark groundwork (before the trails, which then stair into it).
  // Quarry: a terraced cut into the Spine's flank, floor level with the trail.
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      const d = ellipseD(wx, wz, QUARRY.x, QUARRY.z, 9, 7) + 0.12 * (noise(wx * 0.3, wz * 0.3, 9) - 0.5);
      if (d >= 1.25) continue;
      const cut = d < 0.62 ? 13 : d < 0.82 ? 16 : d < 1 ? 19 : 99;
      if (get(x, z) > cut) set(x, z, cut, "stone");
      else if (d >= 1 && get(x, z) > 19) setSurface(x, z, "stone");
    }
  // Level pads (footprint plus a one-cell margin) for multi-cell landmarks.
  for (const p of PADS) {
    const [x0, z0] = C(p.x - p.w / 2 - 1, p.z - p.d / 2 - 1);
    const [x1, z1] = C(p.x + p.w / 2 + 0.5, p.z + p.d / 2 + 0.5);
    for (let z = z0; z <= z1; z++) for (let x = x0; x <= x1; x++) set(x, z, p.h, p.surface ?? (SURFACES[surf(x, z)] as Surface));
  }
  // A rock knoll behind the cave mouth, as tall as its facade (4 m), so its back is buried.
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      if (wz > -62 || ellipseD(wx, wz, -30, -64.5, 6.5, 3.2) + 0.3 * (noise(wx * 0.4, wz * 0.4, 12) - 0.5) >= 1) continue;
      const top = Math.abs(wx + 29.5) < 3.5 && wz < -62 ? 21 : 20 - (noise(wx * 0.5, wz * 0.5, 13) > 0.5 ? 1 : 0);
      if (get(x, z) < top) set(x, z, top, "stone");
    }

  // Paths. Core paths are the original cell polylines (world metres here);
  // outer paths are carved: at most one height step per cell, with stairs.
  const ramps: TerrainData["ramps"] = [];
  const rampAt = new Set<number>();
  const paint = (x: number, z: number) => {
    const s = surf(x, z);
    if (s !== S.tilled && s !== S.pond_bed && s !== S.stone && s !== S.rock) setSurface(x, z, "path");
  };
  const walk = (pts: [number, number][], each: (x: number, z: number, px: number, pz: number) => void) => {
    let [x0, z0] = C(pts[0]![0], pts[0]![1]);
    each(x0, z0, x0, z0);
    for (let i = 1; i < pts.length; i++) {
      const [x1, z1] = C(pts[i]![0], pts[i]![1]);
      while (x0 !== x1 || z0 !== z1) {
        const [px, pz] = [x0, z0];
        if (Math.abs(x1 - x0) >= Math.abs(z1 - z0)) x0 += Math.sign(x1 - x0);
        else z0 += Math.sign(z1 - z0);
        each(x0, z0, px, pz);
      }
    }
  };
  const corePath = (pts: [number, number][]) => walk(pts, (x, z) => paint(x, z));
  corePath([
    [-10.5, 6.5],
    [-6.5, 5.5],
    [-2.5, 3.5],
    [0.5, 3.5],
    [3.5, 3.5],
    [4.5, 3.5],
    [6.5, 5.5],
  ]);
  corePath([
    [0.5, 3.5],
    [1.5, 6.5],
    [1.5, 7.5],
  ]);
  corePath([
    [0.5, 3.5],
    [2.5, -0.5],
    [3.5, -2.5],
  ]);
  corePath([
    [-2.5, 3.5],
    [-4.5, -1.5],
    [-4.5, -5.5],
  ]);
  // Core stairs: the meadow step on the creature's route to the pond, and the hill terrace.
  const addRamp = (x: number, z: number, dir: RampDir) => {
    ramps.push({ x, z, dir });
    rampAt.add(idx(x, z));
    setSurface(x, z, "path");
  };
  addRamp(...C(4.5, 3.5), "w");
  addRamp(...C(-4.5, -5.5), "w");

  /** Outer trail: paints a path and carves stairs so each cell differs by at most one step. */
  const trail = (pts: [number, number][]) => {
    walk(pts, (x, z, px, pz) => {
      if (x === px && z === pz) {
        paint(x, z);
        return;
      }
      if (get(x, z) < 0 || surf(x, z) === S.pond_bed) return; // fords are left to bridges
      const prev = get(px, pz);
      if (pinned(ORIGIN.x + x + 0.5, ORIGIN.z + z + 0.5)) {
        // Inside the pinned area heights never change; a one-step edge gets stairs.
        paint(x, z);
        const h = get(x, z);
        if (Math.abs(h - prev) === 1) {
          const [lx, lz, hx, hz] = h > prev ? [px, pz, x, z] : [x, z, px, pz];
          if (!rampAt.has(idx(lx, lz))) addRamp(lx, lz, hx > lx ? "e" : hx < lx ? "w" : hz > lz ? "s" : "n");
        }
        return;
      }
      let h = get(x, z);
      if (h > prev + 1) h = prev + 1;
      if (h < prev - 1) h = prev - 1;
      set(x, z, h, "path");
      if (h !== prev) {
        const [lx, lz, hx, hz] = h > prev ? [px, pz, x, z] : [x, z, px, pz];
        const dir: RampDir = hx > lx ? "e" : hx < lx ? "w" : hz > lz ? "s" : "n";
        if (!rampAt.has(idx(lx, lz))) addRamp(lx, lz, dir);
      }
    });
  };
  // North: up through the ridge's notch onto the upland, to the lake shore.
  trail([
    [3.5, -2.5],
    [2.5, -14.5],
    [1.5, -34.5],
    [14.5, -40.5],
    [30.5, -44.5],
  ]);
  // Lake south shore to the footbridge over the outflow, then on to the quarry:
  // the river and the lake would otherwise cut the north-east off from home.
  trail([
    [30.5, -44.5],
    [29.5, -36.5],
    [36.5, -30.5],
    [50.5, -28.5],
    [64.5, -29.5],
    [68.5, -30.5],
  ]);
  trail([
    [68.5, -36.5],
    [69.5, -42.5],
  ]);
  // Mountain trail to the watchtower, past the cave.
  trail([
    [1.5, -34.5],
    [-18.5, -46.5],
    [-30.5, -56.5],
    [-44.5, -60.5],
    [-52.5, -62.5],
    [-52.5, -65.5],
  ]);
  // Spring trail.
  trail([
    [1.5, -34.5],
    [3.5, -62.5],
  ]);
  // Lake to the quarry.
  trail([
    [69.5, -42.5],
    [62.5, -60.5],
    [54.5, -72.5],
    [54.5, -78.5],
  ]);
  // West: from the cabin to the highlands and the mushroom glade.
  trail([
    [-10.5, 6.5],
    [-22.5, 5.5],
    [-38.5, 2.5],
    [-54.5, -6.5],
    [-66.5, -14.5],
    [-70.5, -18.5],
  ]);
  // South-west: the birch wood, the clay pit.
  trail([
    [-38.5, 2.5],
    [-44.5, 26.5],
    [-52.5, 44.5],
    [-42.5, 66.5],
    [-32.5, 80.5],
  ]);
  // South: the fields and the beach cove.
  trail([
    [1.5, 7.5],
    [2.5, 20.5],
    [4.5, 44.5],
    [7.5, 72.5],
    [11.5, 96.5],
  ]);
  // East: orchard, wildflower meadow, stone-circle hill.
  trail([
    [6.5, 5.5],
    [15.5, 12.5],
    [27.5, 17.5],
    [38.5, 24.5],
    [58.5, 32.5],
    [72.5, 38.5],
  ]);
  trail([
    [58.5, 32.5],
    [70.5, 12.5],
    [76.5, 0.5],
    [79.5, -5.5],
  ]);
  // South-east headland.
  trail([
    [72.5, 38.5],
    [86.5, 58.5],
    [93.5, 70.5],
  ]);

  // Keep only stairs that still span exactly one step (a later trail may have
  // re-cut a neighbour); the pipeline validates the rest again.
  const spans = (r: TerrainData["ramps"][number]) => {
    const d = r.dir === "w" ? [-1, 0] : r.dir === "e" ? [1, 0] : r.dir === "n" ? [0, -1] : [0, 1];
    return get(r.x + d[0]!, r.z + d[1]!) === get(r.x, r.z) + 1;
  };
  for (let i = ramps.length - 1; i >= 0; i--) if (!spans(ramps[i]!)) rampAt.delete(idx(ramps[i]!.x, ramps[i]!.z)), ramps.splice(i, 1);

  // Footbridges: from a bank cell, across the water to the first land cell at the same height.
  const bridges: TerrainData["bridges"] = [];
  const bridgeProps: PropPlacement[] = [];
  const bridge = (wx: number, wz: number, dir: RampDir) => {
    const [x0, z0] = C(wx, wz);
    const deck = get(x0, z0);
    const [dx, dz] = dir === "s" ? [0, 1] : dir === "n" ? [0, -1] : dir === "e" ? [1, 0] : [-1, 0];
    let n = 1;
    while (get(x0 + dx * n, z0 + dz * n) !== deck) n++;
    bridges.push({ x: x0 + dx, z: z0 + dz, dir, length: n - 1, deck });
    for (let i = 1; i < n; i++)
      bridgeProps.push({ assetId: "prop.bridge_span", x: ORIGIN.x + x0 + dx * i + 0.5, z: ORIGIN.z + z0 + dz * i + 0.5, y: deck * 0.5, rotation: dz !== 0 ? 0 : 1 });
  };
  bridge(68.5, -36.5, "s");

  const props: PropPlacement[] = [
    { assetId: "prop.fence.garden", x: 3, z: 9.5, rotation: 0 },
    { assetId: "flora.tree.round", x: -14.5, z: 17, rotation: 3 },
    { assetId: "flora.pine.tall", x: -6.5, z: 15.5, rotation: 0 },
    { assetId: "prop.flower_bank", x: -13.5, z: 5, rotation: 0 },
    { assetId: "prop.flower_bank", x: -15, z: 10, rotation: 1 },
    { assetId: "prop.potting_bench", x: -6.75, z: 10.5, rotation: 1 },
    { assetId: "prop.woodpile", x: -7.5, z: 12, rotation: 1 },
    { assetId: "prop.lantern_post", x: -11.5, z: 7.5, rotation: 0 },
    { assetId: "prop.stump_seat", x: 1.5, z: 4.5, rotation: 0 },
    { assetId: "prop.signpost", x: 3.5, z: 2.5, rotation: 3 },
    { assetId: "prop.crate_stack", x: -7.5, z: 9.5, rotation: 0 },
  ];
  const onPath = new Uint8Array(W * D);
  for (let i = 0; i < W * D; i++) if (surface[i] === S.path) onPath[i] = 1;
  const marks = landmarks(get, surf, onPath, rampAt);
  props.push(...bridgeProps, ...marks, ...forest(get, surf, onPath, rampAt, marks));

  // Append after the forest so no existing scenery owner changes ID.
  // One-metre footprints on half-metre blocks, rotated independently.
  const patch = (assetId: string, pivots: [number, number][]) => {
    for (const [x, z] of pivots) props.push({ assetId, x, z, rotation: Math.floor(hash(2 * x, 2 * z, 81) * 4) });
  };
  // Loose drifts on opposite sides of the south trail. Keep the path and
  // the centre of the fields clear for walkers and future construction.
  patch("flora.flax", [
    [-1, 42], [0, 42], [-1.5, 43], [-0.5, 43], [0.5, 43],
    [-0.5, 44], [0.5, 44], [1.5, 44], [1, 45],
  ]);
  patch("flora.wheat", [
    [7, 43], [6.5, 44], [7.5, 44], [8.5, 44],
    [6, 45], [7, 45], [8, 45], [9, 45], [7.5, 46], [8.5, 46], [9, 47],
  ]);
  // Two clusters along the meadow's northern edge, west of the copse.
  patch("deco.flower_white", [
    [-10, 34.5], [-9, 34.5], [-9.5, 35.5], [-8.5, 35.5],
    [-7.5, 34.5], [-6.5, 34.5], [-6, 35.5], [-7, 35.5],
  ]);
  // Both flanks of the round tree on the ledge (scn_001151). Its lone
  // crown puts these supports in the mushroom light band at first noon.
  patch("deco.mushroom", [[-3.5, 29.5], [-3.5, 30.5], [-0.5, 29.5], [-0.5, 30.5]]);

  return {
    terrainId: "terrain.island",
    version: 3,
    origin: ORIGIN,
    worldGrid: { origin: WORLD.origin, gridWidth: WORLD.gridWidth, gridDepth: WORLD.gridDepth },
    cellSizeMeters: 1,
    heightStepMeters: 0.5,
    gridWidth: W,
    gridDepth: D,
    seaLevelMeters: 0.25,
    heights,
    surface,
    ponds: [
      { id: "pond", levelMeters: 0.375, cells: pondCells },
      { id: "lake", levelMeters: 5.875, cells: lakeCells },
      ...[...riverPools]
        .sort((a, b) => b[0] - a[0])
        .map(([b, cells]) => ({ id: `river_${String(b).padStart(2, "0")}`, levelMeters: b * 0.5 - 0.125, cells: cells.sort((p, q) => p - q) })),
    ],
    ramps,
    bridges,
    props,
    scatterSeed: 20261207,
  };
}

/**
 * Landmarks at the SITES: ruins, resources, giant flora. Every multi-cell
 * footprint must sit on flat, dry, path-free ground (the build fails otherwise),
 * so a creature can walk around it. Footprints are centred on the pivot
 * (ADR 0003): odd sizes at a cell centre, even sizes on a cell corner.
 */
function landmarks(
  get: (x: number, z: number) => number,
  surf: (x: number, z: number) => number,
  onPath: Uint8Array,
  rampAt: Set<number>,
): PropPlacement[] {
  const out: PropPlacement[] = [];
  const cell = (wx: number, wz: number): [number, number] => [Math.floor(wx - ORIGIN.x), Math.floor(wz - ORIGIN.z)];
  /** Cells under a footprint `w × d` (before rotation) centred on (wx, wz). */
  const cells = (wx: number, wz: number, w: number, d: number, rot: number) => {
    const [fw, fd] = rot % 2 ? [d, w] : [w, d];
    const [x0, z0] = cell(wx - fw / 2 + 0.01, wz - fd / 2 + 0.01);
    const list: [number, number][] = [];
    for (let z = z0; z < z0 + fd; z++) for (let x = x0; x < x0 + fw; x++) list.push([x, z]);
    return list;
  };
  const fits = (wx: number, wz: number, w: number, d: number, rot: number, opts: { path?: boolean; wet?: boolean } = {}) => {
    const list = cells(wx, wz, w, d, rot);
    const h = get(list[0]![0], list[0]![1]);
    return list.every(([x, z]) => {
      const i = z * W + x;
      if (get(x, z) !== h || rampAt.has(i) || surf(x, z) === S.pond_bed) return false;
      if (!opts.path && onPath[i]) return false;
      return opts.wet || h >= 1;
    });
  };
  const put = (assetId: string, wx: number, wz: number, rot: number, w = 1, d = 1, opts: { path?: boolean; wet?: boolean } = {}) => {
    if (!fits(wx, wz, w, d, rot, opts)) throw new Error(`landmark ${assetId} at ${wx},${wz}: footprint not flat, dry and clear`);
    out.push({ assetId, x: wx, z: wz, rotation: rot });
  };
  /** The nearest spot within `r` cells of (wx, wz) where the footprint fits (same parity as the pivot). */
  const near = (wx: number, wz: number, w: number, d: number, rot: number, r = 4, opts: { path?: boolean; wet?: boolean } = {}): [number, number] => {
    for (let k = 0; k <= r; k++)
      for (let dz = -k; dz <= k; dz++)
        for (let dx = -k; dx <= k; dx++) {
          if (Math.max(Math.abs(dx), Math.abs(dz)) !== k) continue;
          if (fits(wx + dx, wz + dz, w, d, rot, opts)) return [wx + dx, wz + dz];
        }
    throw new Error(`landmark near ${wx},${wz}: no flat ${w}×${d} ground within ${r} cells`);
  };
  const at = (id: string) => SITES.find((s) => s.id === id)!;

  // Stone circle: nine stones on the hill's crown, two of them fallen; broad faces to the centre.
  {
    const c = at("stone_circle");
    for (let k = 0; k < 9; k++) {
      const a = (k / 9) * Math.PI * 2 + 0.2;
      const wx = Math.floor(c.x + Math.cos(a) * 6.5) + 0.5;
      const wz = Math.floor(c.z + Math.sin(a) * 6.5) + 0.5;
      const radialX = Math.abs(Math.cos(a)) > Math.abs(Math.sin(a));
      if (k === 3 || k === 7) {
        // Toppled outward: the long axis lies along the radius.
        const rot = (radialX ? 0 : 1) + (k === 7 ? 2 : 0);
        put("prop.standing_stone.fallen", ...near(wx, wz, 3, 1, rot, 2), rot, 3, 1);
        continue;
      }
      const rot = radialX ? 1 : 0;
      put("prop.standing_stone", ...near(wx, wz, 1, 1, rot, 1), rot);
    }
    put("prop.stone_altar", ...near(c.x + 1, c.z - 0.5, 2, 1, 0, 2), 0, 2, 1);
  }
  // The lake islet: one stone, out of reach until someone builds a way across.
  put("prop.standing_stone", 57.5, -44.5, 1);
  // Watchtower on its pad, the collapsed side to the trail.
  {
    const p = PADS.find((q) => q.id === "watchtower")!;
    put("prop.watchtower_ruin", p.x, p.z, 0, p.w, p.d);
  }
  // Ruin walls: the old enclosure below the tower, and lone stretches on the uplands.
  for (const [wx, wz, rot] of [
    [-58.5, -67.5, 1],
    [-45.5, -69.5, 1],
    [-53.5, -59.5, 0],
    [-8.5, -52.5, 0],
    [24.5, -66.5, 1],
    [-36.5, -40.5, 0],
  ] as [number, number, number][])
    put("prop.ruin_wall", ...near(wx, wz, 3, 1, rot, 4), rot, 3, 1);
  // Mushroom glade: giant mushrooms around the terrace, glowcaps between (scatter).
  {
    const g = at("mushroom_glade");
    for (const [dx, dz] of [
      [-5, -3],
      [3, -5],
      [-2, 4],
      [6, 2],
      [-8, 1],
      [1, -1],
    ] as [number, number][])
      put("flora.giant_mushroom", ...near(g.x + dx, g.z + dz, 2, 2, 0, 2), (dx + dz + 8) % 4, 2, 2);
  }
  // Beehive tree in the wildflower meadow.
  {
    const b = at("beehive_meadow");
    put("prop.beehive_tree", ...near(b.x + 2, b.z + 2, 2, 2, 0, 3), 0, 2, 2);
  }
  // Quarry: ore veins at the foot of the back and west walls.
  put("prop.ore_vein", ...near(QUARRY.x - 2, QUARRY.z - 3, 2, 2, 0, 2), 0, 2, 2);
  put("prop.ore_vein", ...near(QUARRY.x + 3, QUARRY.z - 3, 2, 2, 0, 2), 0, 2, 2);
  put("prop.ore_vein", ...near(QUARRY.x - 5, QUARRY.z, 2, 2, 1, 2), 1, 2, 2);
  put("prop.crystal_cluster", ...near(QUARRY.x + 5, QUARRY.z - 2, 1, 1, 0, 2), 3);
  put("prop.quarry_blocks", ...near(QUARRY.x + 3, QUARRY.z + 2, 2, 2, 0, 2), 0, 2, 2);
  put("prop.quarry_blocks", ...near(QUARRY.x - 3, QUARRY.z + 1, 2, 2, 1, 2), 1, 2, 2);
  // Cave mouth on its pad, facing the mountain trail; a crystal at the threshold.
  {
    const p = PADS.find((q) => q.id === "cave")!;
    put("prop.cave_mouth", p.x, p.z, 0, p.w, p.d);
    put("prop.crystal_cluster", -26.5, -61.5, 2);
  }
  // Clay pit: heaps dug back to a face, bricks drying.
  {
    const c = at("clay_pit");
    put("prop.clay_mound", ...near(c.x - 4, c.z, 2, 2, 0, 2), 0, 2, 2);
    put("prop.clay_mound", ...near(c.x + 4, c.z - 1, 2, 2, 0, 2), 3, 2, 2);
  }
  // The arch on the headland, its opening toward the sea stacks (east).
  put("prop.ruined_arch", ...near(97, 67, 6, 2, 1, 4), 1, 6, 2);
  // The wreck on the cove beach, heeled toward the sea (+Z).
  {
    const w = at("shipwreck");
    put("prop.shipwreck", ...near(w.x + 0.5, w.z, 9, 4, 0, 4), 0, 9, 4);
  }
  // Sea stacks in the shallows off the south-east headland (their feet go 1.5 m down).
  for (const [wx, wz, rot] of [
    [109.5, 63.5, 0],
    [115.5, 74.5, 1],
    [103.5, 82.5, 2],
  ] as [number, number, number][]) {
    if (!cells(wx, wz, 3, 3, rot).every(([x, z]) => get(x, z) < 0 && get(x, z) >= -3)) throw new Error(`sea stack at ${wx},${wz}: not in the shallows`);
    out.push({ assetId: "prop.sea_stack", x: wx, z: wz, rotation: rot });
  }
  // Driftwood on the beaches: sand or dune at the waterline, 14 m apart at least.
  {
    const spots: [number, number][] = [];
    for (let z = 4; z < D - 4; z++)
      for (let x = 4; x < W - 4; x++) {
        if (spots.length >= 14 || hash(x, z, 91) > 0.03) continue;
        const s = surf(x, z);
        if ((s !== S.sand && s !== S.dune) || get(x, z) < 1 || get(x, z) > 2) continue;
        if (!(get(x, z + 2) < 0 || get(x, z - 2) < 0 || get(x + 2, z) < 0 || get(x - 2, z) < 0)) continue;
        const wx = ORIGIN.x + x + 0.5;
        const wz = ORIGIN.z + z + 0.5;
        const rot = hash(x, z, 92) < 0.5 ? 0 : 1;
        if (pinned(wx, wz) || spots.some(([a, b]) => Math.hypot(a - wx, b - wz) < 14) || !fits(wx, wz, 3, 1, rot)) continue;
        out.push({ assetId: "prop.driftwood", x: wx, z: wz, rotation: rot + 2 * Math.floor(hash(x, z, 93) * 2) });
        spots.push([wx, wz]);
      }
  }

  for (const p of out) {
    p.x = Math.round(p.x * 16) / 16;
    p.z = Math.round(p.z * 16) / 16;
  }
  return out;
}

/**
 * Cosmetic forests, shrubs and boulders by biome, never inside the pinned
 * core, on paths or on landmark sites (proposal P2: make these world entities
 * so navigation sees them).
 */
function forest(
  get: (x: number, z: number) => number,
  surf: (x: number, z: number) => number,
  onPath: Uint8Array,
  rampAt: Set<number>,
  marks: PropPlacement[],
): PropPlacement[] {
  const out: PropPlacement[] = [];
  // Spatial hash of placed trunks for spacing checks.
  const bucket = new Map<number, [number, number, number][]>();
  const key = (bx: number, bz: number) => bz * 1024 + bx;
  const clear = (wx: number, wz: number, r: number) => {
    const bx = Math.floor(wx / 4);
    const bz = Math.floor(wz / 4);
    for (let dz = -1; dz <= 1; dz++)
      for (let dx = -1; dx <= 1; dx++)
        for (const [px, pz, pr] of bucket.get(key(bx + dx, bz + dz)) ?? []) if (Math.hypot(px - wx, pz - wz) < Math.max(r, pr)) return false;
    return true;
  };
  const place = (assetId: string, wx: number, wz: number, rot: number, r: number) => {
    out.push({ assetId, x: wx, z: wz, rotation: rot });
    const k = key(Math.floor(wx / 4), Math.floor(wz / 4));
    const list = bucket.get(k) ?? [];
    list.push([wx, wz, r]);
    bucket.set(k, list);
  };
  const near = (x: number, z: number, m: Uint8Array, r: number) => {
    for (let dz = -r; dz <= r; dz++) for (let dx = -r; dx <= r; dx++) if (m[(z + dz) * W + x + dx]) return true;
    return false;
  };
  // Landmarks outside the sites (ruin walls, driftwood, sea stacks) keep trees off.
  for (const m of marks) {
    const k = key(Math.floor(m.x / 4), Math.floor(m.z / 4));
    bucket.set(k, [...(bucket.get(k) ?? []), [m.x, m.z, 3]]);
  }
  const flat = (x: number, z: number) => {
    const h = get(x, z);
    return get(x + 1, z) === h && get(x - 1, z) === h && get(x, z + 1) === h && get(x, z - 1) === h;
  };
  const onSite = (wx: number, wz: number) => SITES.some((s) => s.id !== "fields" && Math.hypot(wx - s.x, wz - s.z) < s.r + 2) || inEllipse(wx, wz, 4, 58, 40, 21);
  const pick = (table: [string, number][], v: number) => {
    let acc = 0;
    for (const [id, w] of table) if (v < (acc += w)) return id;
    return table[table.length - 1]![0];
  };
  const PINES: [string, number][] = [
    ["flora.pine.tall", 0.55],
    ["flora.pine.small", 0.45],
  ];
  const BIRCH: [string, number][] = [
    ["flora.birch", 0.45],
    ["flora.birch.small", 0.35],
    ["flora.maple", 0.2],
  ];
  const BROAD: [string, number][] = [
    ["flora.tree.round", 0.5],
    ["flora.tree.round_small", 0.35],
    ["flora.pine.small", 0.15],
  ];

  for (let z = 2; z < D - 2; z++)
    for (let x = 2; x < W - 2; x++) {
      const i = z * W + x;
      if (rampAt.has(i)) continue;
      const wx = ORIGIN.x + x + 0.5 + (hash(x, z, 41) - 0.5) * 0.5;
      const wz = ORIGIN.z + z + 0.5 + (hash(x, z, 42) - 0.5) * 0.5;
      const h = get(x, z);
      const s = surf(x, z);
      if (h < 2 || pinned(wx, wz) || onSite(wx, wz) || near(x, z, onPath, 1)) continue;
      const rot = Math.floor(hash(x, z, 43) * 4);
      const roll = hash(x, z, 44);
      const kind = hash(x, z, 46);
      const grove = noise(wx * 0.07, wz * 0.07, 31);
      if (s === S.stone || s === S.rock) {
        if (roll < 0.035 && clear(wx, wz, 2.4)) place(kind < 0.5 ? "prop.boulder" : "prop.boulder_small", wx, wz, rot, 1.6);
        continue;
      }
      if (s === S.forest) {
        // Pine forest: dense stands with clearings.
        const density = grove > 0.38 ? 0.3 : 0.08;
        if (roll < density && flat(x, z) && clear(wx, wz, 2.3)) {
          place(pick(PINES, kind), wx, wz, rot, 2.3);
          continue;
        }
        if (roll > 0.97 && clear(wx, wz, 1.5)) place(kind < 0.6 ? "flora.shrub" : "prop.boulder_small", wx, wz, rot, 1.2);
        continue;
      }
      if (s === S.autumn) {
        // Birch wood: white birches in groves, a red maple here and there.
        const density = grove > 0.4 ? 0.22 : 0.06;
        if (roll < density && flat(x, z) && clear(wx, wz, 2.4)) {
          place(pick(BIRCH, kind), wx, wz, rot, 2.4);
          continue;
        }
        if (roll > 0.975 && clear(wx, wz, 1.4)) place("flora.shrub", wx, wz, rot, 1.2);
        continue;
      }
      if (s === S.grass || s === S.meadow) {
        const density = s === S.meadow ? 0.004 : grove > 0.6 ? 0.2 : grove > 0.48 ? 0.05 : 0.008;
        if (roll < density && flat(x, z) && clear(wx, wz, 2.6)) {
          place(h >= 10 ? pick(PINES, kind) : pick(BROAD, kind), wx, wz, rot, 2.6);
          continue;
        }
        if (roll > 0.985 && clear(wx, wz, 1.6)) place(hash(x, z, 47) < 0.75 ? "flora.shrub" : "prop.boulder_small", wx, wz, rot, 1.2);
        continue;
      }
      if (s === S.marsh && roll > 0.97 && clear(wx, wz, 1.4)) place("flora.shrub", wx, wz, rot, 1.2);
    }
  // Orchard rows.
  for (let r = 0; r < 4; r++)
    for (let c = 0; c < 6; c++) {
      const wx = 29 + c * 4 + (r % 2) * 2;
      const wz = 19 + r * 4;
      if (ellipseD(wx, wz, 39, 25, 13, 9.5) < 1) place("flora.apple_tree", wx, wz, (r + c) % 4, 1.5);
    }
  for (const p of out) {
    p.x = Math.round(p.x * 16) / 16;
    p.z = Math.round(p.z * 16) / 16;
  }
  return out;
}

export default { build } satisfies TerrainSource;
