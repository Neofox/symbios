// Genesis Island terrain source. Deterministic: the same code always produces
// the same block world (assets/runtime/world/island.blocks.json.gz). Heights are integer 0.5 m steps
// per 1 m cell, relative to sea level. This heightfield is an offline authoring input of the asset
// pipeline only.
//
// Terrain and construction share the world manifest's 256 × 256 grid at origin (−128, 0, −128).
//
// Layout (world metres; +X east, −Z north):
//   home       spawn (0.5, 2.5) at 6.5 m: the yard, the one deliberate flat, with the cottage; the old
//              oak to the north-west on leaf mould; a kitchen garden knoll; a pond to the east fed by
//              a brook from the north, whose notched outlet starts the brook south; a stone outcrop
//              to the north-east
//   north      terraces up to the lake shelf; the Spine (summits to 23 m) with the spring at its
//              foot, a round quarry cut into its flank and drained by a sump, the cave and the
//              watchtower; the granite tor between home and the shelf
//   north-east the upland lake with an islet; the river runs from the spring into the lake and out
//              east to the estuary, a chain of level pools that fall into each other
//   east       the plateau: orchard (apples and plums), a wheat and flax knoll, the stone circle; two
//              rills cross its seaward slope
//   south-east the heath (berries, shrubs, the beehive tree) and the cliff headland with the arch
//   south      the fields: elliptical knolls of peat and loam in gravel, either side of the brook,
//              down to the dunes and the cove with the shipwreck
//   south-west the autumn wood with a mushroom glade by the creek, the clay bank, the lagoon marsh
//   west       pine highlands falling south; the creek runs from a tarn to the lagoon past the
//              mushroom glade
//
// Water never stands outside a body: every body is a pool whose banks are at least its bank
// height, its outlet a notch one layer lower into the next pool, down to the sea. Rain must not
// stand either: shape() gives every soil drop an apron and steps every flat down toward the sea
// or a channel within a few metres, because a formed body on a flat holds its minimum depth until
// it evaporates. A final priority flood raises any land a later edit left in a hollow.
import world from "../../../worlds/island/manifest.json" with { type: "json" };
import SITES from "./island-sites.json" with { type: "json" };
import catalog from "../../runtime/manifest.json" with { type: "json" };
import { SURFACES, type PropPlacement, type RampDir, type StampTemplate, type Surface, type TerrainData, type TerrainSource, type TerrainStamp } from "../../../apps/web/src/scene/pipeline/island-authoring.ts";
import { BOULDER, SEA_STACK } from "./templates/rocks.ts";
import { RUIN_WALL, RUINED_ARCH, STONE_ALTAR, WATCHTOWER } from "./templates/ruins.ts";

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

/**
 * The ruins and the large rocks are block templates stamped at export (plan 6), placed where their old
 * props stood: each keeps its prop's footprint (width × depth in blocks at quarter turn 0, held in its
 * template module), clearance and claims, so the forest, founders and plants around it do not move.
 */
const STAMPED: Readonly<Record<Exclude<StampTemplate, "cottage">, { w: number; d: number }>> = {
  ruin_wall: RUIN_WALL,
  watchtower: WATCHTOWER,
  ruined_arch: RUINED_ARCH,
  stone_altar: STONE_ALTAR,
  boulder: BOULDER,
  sea_stack: SEA_STACK,
};
/** A placement on the island: a prop, or a template stamped in place of one. */
type Placed = PropPlacement | TerrainStamp;
const isStamp = (p: Placed): p is TerrainStamp => "template" in p;
/** A stamp placed as a prop is; build() seeds it once its pivot is final. */
const stampAt = (template: Exclude<StampTemplate, "cottage">, x: number, z: number, rotation: number): TerrainStamp => ({ template, x, z, rotation, seed: 0 });
/** A stamp's footprint, width × depth in blocks at quarter turn 0: its old prop's. */
function stampFootprint(p: TerrainStamp): { width: number; depth: number } {
  if (p.template === "cottage") throw new Error("terrain: the cottage claims no prop's footprint");
  const { w, d } = STAMPED[p.template];
  return { width: w, depth: d };
}

/** The quarry's centre: a terraced cut into the Spine's flank, floor at 6.5 m, benches at 8 and 9.5 m. */
const QUARRY = { x: -12, z: -78 };

/**
 * Level pads for multi-cell landmarks: footprint `w × d` cells centred on the
 * pivot (x, z), plus a one-cell margin, at `h` height steps.
 */
const PADS: { id: string; x: number; z: number; w: number; d: number; h: number; surface?: Surface }[] = [
  { id: "watchtower", x: -51.5, z: -68.5, w: 5, d: 5, h: 16 },
  { id: "cave", x: -29.5, z: -61, w: 5, d: 2, h: 13 },
  { id: "wreck", x: -5.5, z: 92, w: 9, d: 4, h: 1 },
];

/** The home places (world metres). */
const HOME = {
  spawn: [0.5, 2.5] as [number, number],
  yard: { x0: -20, z0: 4, x1: -2, z1: 20, h: 7 },
  cottage: [-10, 10.5] as [number, number],
  oak: [-10, -10] as [number, number],
  berry: [12.5, 15.5] as [number, number],
  pond: { x0: 14, z0: 4, x1: 20, z1: 10, bank: 6 },
  meadow: { x0: 11, z0: -2, x1: 26, z1: 18, h: 6 },
};

/**
 * Annual plots: knolls with an elliptical crown (centre, radii and rotation in
 * world metres) one step above everything around it, so it is the top step of
 * its slope and drains first; `rings` loam terraces 2 m wide, a step down each,
 * following the crown's outline; then a stony margin 2–3.5 m wide of gravel and
 * sand, which no plant can root in, so berries and shrubs never reach the plot.
 * Trees stay 6 m off the margin. Each species takes a 2 × 2 m square of the
 * crown with four seed lots.
 */
const PLOTS: { id: string; cx: number; cz: number; rx: number; rz: number; rot: number; rings: number; band?: number; species: string[]; soil: Surface }[] = [
  { id: "kitchen", cx: 5.5, cz: 10.5, rx: 3.1, rz: 1.9, rot: 0.3, rings: 1, band: 2.5, species: ["flora.carrot", "flora.herb"], soil: "peat" },
  { id: "north", cx: 18, cz: -23, rx: 5.2, rz: 2.6, rot: -0.45, rings: 1, species: ["flora.wheat", "flora.flax", "flora.carrot", "flora.herb"], soil: "loam" },
  { id: "field_sw_a", cx: -20, cz: 44, rx: 5.8, rz: 2.7, rot: 0.6, rings: 2, species: ["flora.wheat", "flora.flax", "flora.carrot", "flora.herb"], soil: "peat" },
  { id: "field_sw_b", cx: -22, cz: 63, rx: 4.2, rz: 3.4, rot: -0.25, rings: 1, species: ["flora.flax", "flora.wheat", "flora.herb", "flora.carrot"], soil: "loam" },
  { id: "field_se_a", cx: 34, cz: 44, rx: 6.5, rz: 2.4, rot: -0.5, rings: 1, species: ["flora.wheat", "flora.flax", "flora.herb", "flora.carrot"], soil: "peat" },
  { id: "field_se_b", cx: 33, cz: 64, rx: 4.8, rz: 3, rot: 0.9, rings: 2, species: ["flora.flax", "flora.wheat", "flora.carrot", "flora.herb"], soil: "loam" },
  { id: "east_terrace", cx: 58, cz: 10, rx: 3.8, rz: 2, rot: 0.15, rings: 1, species: ["flora.wheat", "flora.flax"], soil: "peat" },
];
/** Distance in ellipse radii from (cx, cz), the ellipse turned by rot radians. */
const ellipseRot = (x: number, z: number, cx: number, cz: number, rx: number, rz: number, rot: number) => {
  const [dx, dz] = [x - cx, z - cz];
  const u = dx * Math.cos(rot) + dz * Math.sin(rot);
  const v = -dx * Math.sin(rot) + dz * Math.cos(rot);
  return Math.sqrt((u / rx) ** 2 + (v / rz) ** 2);
};

/**
 * Mushroom groves: terraced slopes, a step every 2 m, rising away from the water
 * (`fall` is the direction downhill). Deciduous trees stand 2.8 m apart in
 * staggered rows so their crowns overlap over the mushroom lots between them.
 */
const GROVES: { id: string; x0: number; z0: number; x1: number; z1: number; fall: RampDir; surface: Surface; trees: string[] }[] = [
  { id: "west_glade", x0: -84, z0: -30, x1: -72, z1: -18, fall: "e", surface: "glade", trees: ["flora.birch", "flora.maple", "flora.tree.round"] },
  { id: "sw_glade", x0: -84, z0: 34, x1: -72, z1: 46, fall: "e", surface: "autumn", trees: ["flora.maple", "flora.birch", "flora.tree.round"] },
  { id: "north_grove", x0: 8, z0: -60, x1: 20, z1: -50, fall: "n", surface: "glade", trees: ["flora.tree.round", "flora.birch", "flora.maple"] },
];

/**
 * The narrowest terrace (m); terraces run from this to 1.5 m more along a wavy
 * contour. Wider terraces flood in autumn: at 4.5 m about 11% of the ground
 * stood under 125 mm on day 50, at 3.5 m about 1.4%.
 */
const TERRACE_MIN = 3.5;
/** Up to h 8 (4 m) terraces start narrower: the lowlands catch the island's snowmelt. */
const LOW_GROUND = 8;
const TERRACE_LOW = 2.75;
/**
 * The south fields by the brook and the pond's surroundings hold the snowmelt
 * longest: there terraces run 2 to 3.5 m.
 */
const TERRACE_NARROW = 2;
const narrowGround = (wx: number, wz: number) => (wz >= 55 && wz <= 100 && wx >= -32 && wx <= 32) || Math.hypot(wx - 17, wz - 7) <= 16;

/** Rivers and brooks: Manhattan centre lines (world metres), width in cells. */
const RIVERS: { name: string; pts: ([number, number] | [number, number, number])[]; w: number; deep: boolean; startBank?: number; source?: { x0: number; z0: number; x1: number; z1: number } }[] = [
  // From the spring basin under the Spine east along the shelf and into the lake from the north.
  { name: "river", pts: [[4, -70, 3], [4, -64, 3], [24, -64, 2], [24, -60, 2], [40, -60, 2], [40, -52, 2]], w: 3, deep: true, startBank: 16, source: { x0: 2, z0: -74, x1: 6, z1: -70 } },
  // From the lake's east tip to the estuary.
  { name: "river", pts: [[69, -44, 3], [90, -44, 2], [90, -26, 3], [102, -26, 2], [102, -6, 3], [126, -6]], w: 3, deep: true },
  // The home brook: from the pond south between the fields to the cove, jogging every 12–18 m.
  { name: "brook", pts: [[17, 10, 2], [17, 22, 2], [13, 22, 1], [13, 36, 1], [17, 36, 3], [17, 52, 3], [14, 52, 2], [14, 70, 2], [18, 70, 1], [18, 86, 2], [15, 86, 2], [15, 120, 2]], w: 2, deep: false },
  // Rills: short rain-fed brooks across the east slope to the sea, and one from
  // the north into the pond, so no slope drains along a terrace for long.
  { name: "rill_a", pts: [[84, 12, 1], [94, 12, 1], [94, 16, 2], [118, 16, 2]], w: 1, deep: false },
  { name: "rill_b", pts: [[86, 34, 1], [97, 34, 1], [97, 30, 2], [118, 30, 2]], w: 1, deep: false },
  { name: "inlet", pts: [[12, -18, 1], [12, -6, 1], [16, -6, 1], [16, 3, 1]], w: 1, deep: false },
  // South-field rills: the lower fields shed the slope's snowmelt into the sea
  // instead of onto the flats by the brook.
  { name: "rill_c", pts: [[7, 62, 1], [7, 72, 1], [10, 72, 1], [10, 104, 2]], w: 1, deep: false },
  { name: "rill_d", pts: [[-24, 71, 1], [-24, 80, 1], [-20, 80, 1], [-20, 104, 2]], w: 1, deep: false },
  // The west rill: the west coast's long contour strips above the beach shed
  // into it instead of down a staircase of landings.
  { name: "rill_w", pts: [[-96, 24, 1], [-96, 28, 1], [-96, 32, 1], [-96, 36, 1], [-112, 36, 1]], w: 1, deep: false },
  // The rim rill: a channel along the quarry's rim, at the foot of the Spine's
  // cliffs, takes the bare rock's runoff around the bowl into the quarry rill
  // instead of down the quarry's stone rings.
  {
    name: "rim",
    pts: [[-26, -75, 1], [-26, -83, 1], [-25, -83, 1], [-25, -84, 1], [-24, -84, 1], [-24, -85, 1], [-22, -85, 1], [-22, -87, 1], [-21, -87, 1], [-21, -88, 1], [-17, -88, 1], [-17, -89, 1], [-8, -89, 1], [-8, -88, 1], [-5, -88, 1], [-5, -87, 1], [-3, -87, 1], [-3, -86, 1], [-2, -86, 1], [-2, -85, 1], [-1, -85, 1], [-1, -84, 1], [0, -84, 1], [0, -83, 1], [1, -83, 1], [1, -76, 1], [0, -76, 1], [0, -67, 1]],
    w: 1,
    deep: false,
  },
  // The quarry rill: a sump in the quarry floor drains the Spine's bare rock
  // down the quarry's mouth and east into the young river.
  { name: "sump", pts: [[-12, -77, 1], [-12, -66, 1], [2, -66, 1]], w: 1, deep: false, source: { x0: -13, z0: -79, x1: -10, z1: -76 } },
  // The creek: from a tarn in the west highlands south past both glades into the lagoon.
  { name: "creek", pts: [[-70, -36, 1], [-70, -24, 1], [-67, -24, 2], [-67, -6, 2], [-63, -6, 3], [-63, 14, 2], [-70, 14, 2], [-70, 30, 2], [-66, 30, 3], [-66, 48, 2], [-78, 48, 3], [-78, 66, 3], [-94, 66, 3]], w: 2, deep: false, source: { x0: -74, z0: -42, x1: -66, z1: -36 } },
];

/** Planned seed lots and the home entities' places, for tools/island-sync.ts. */
export interface IslandPlan {
  lots: { species: string; bx: number; bz: number; count: number }[];
  spawn: [number, number];
  oak: [number, number];
  berry: [number, number];
  carrot: [number, number];
  pond: [number, number];
  pondBank: number;
  heights: number[];
  plots: { id: string; x0: number; z0: number; x1: number; z1: number }[];
  log: string[];
}
let lastPlan: IslandPlan | undefined;
export function islandPlan(): IslandPlan {
  if (!lastPlan) build();
  return lastPlan!;
}

function natural(wx: number, wz: number): [number, Surface] {
  const r = islandRadius(wx, wz);
  const coast = coastAt(wx, wz);
  if (r > coast + 6) return [-2, "sand"];
  if (r > coast) return [-1, "sand"];
  const n = (f: number, seed: number) => fbm(wx * f, wz * f, seed);
  // Lowland: a terrace every 9 m inland, to 3.5 m. North of the home valley the
  // ground keeps rising, a step every 8 m, toward the north tier.
  const inland = coast - r + 6 * (n(0.04, 50) - 0.5);
  let h = Math.min(7, 2 + Math.floor(Math.max(0, inland) / 9));
  if (wz < -6) h = Math.min(9, h + Math.max(0, Math.floor((-wz - 6 + 4 * (n(0.05, 49) - 0.5)) / 8)));
  if (n(0.022, 51) > 0.64 && h >= 3) h += 1; // low swells
  let s: Surface = n(0.03, 52) > 0.6 ? "meadow" : "grass";
  const raise = (t: number, ts: Surface) => {
    if (t > h) [h, s] = [t, ts];
  };

  // North tier (5 m) and the lake shelf (6 m), level with the river's middle course.
  if (wz < -24 + 8 * (n(0.04, 53) - 0.5) && Math.abs(wx - 4) < 82 + 14 * (n(0.03, 54) - 0.5)) {
    const shelf = wz < -34 + 6 * (n(0.05, 48) - 0.5);
    raise(shelf ? (n(0.05, 55) > 0.66 ? 13 : 12) : 10, n(0.04, 56) > 0.55 ? "forest" : "grass");
  }
  // East plateau, stepping down toward the coast.
  if (wx > 22 && wz < 14 + 6 * (n(0.05, 57) - 0.5) && wz > -30) {
    const e = wx + 8 * (n(0.04, 58) - 0.5);
    raise(e < 50 ? 9 : e < 66 ? 8 : 0, n(0.05, 59) > 0.62 ? "meadow" : "grass");
  }
  // West highlands: tiers of pine forest rising inland and falling south, a
  // step every 12 m, toward the birch hills.
  const westCut = 24 + 10 * (n(0.03, 60) - 0.5);
  if (wz < westCut) {
    const e = -wx + 10 * (n(0.035, 63) - 0.5);
    let t = e > 86 ? 20 : e > 66 ? 16 : e > 44 ? 12 : e > 26 ? 9 : 0;
    if (t > 0) t -= Math.floor(Math.max(0, wz + 34) / 12);
    raise(t, n(0.06, 64) > 0.3 ? "forest" : "grass");
  }
  // South-west birch hills: the autumn wood.
  const bw = ellipseD(wx, wz, -56, 48, 34, 28) + 0.25 * (n(0.05, 65) - 0.5);
  if (bw < 1) {
    const hill = n(0.045, 66);
    [h, s] = [Math.max(h, hill > 0.62 ? 9 : hill > 0.5 ? 8 : 7), "autumn"];
  }
  // The Spine: a terraced range across the north. Several summits along the
  // ridge (the highest 23 m), spurs and gullies down its flanks, 1.5 m tiers;
  // bare rock only near the tops, alpine grass and forest on the terraces below.
  const along = segParam(wx, wz, -78, -82, 46, -96);
  const md = segDist(wx, wz, -78, -82, 46, -96) + 14 * (n(0.07, 81) - 0.5);
  const summits = 6 * Math.max(0, Math.sin(along * Math.PI * 3.2 + 0.6)) ** 2;
  const peak = Math.max(0, 1 - Math.hypot(wx + 14, wz + 92) / 26) * 10;
  const hm = 42 - md * 1.25 + 10 * (n(0.045, 67) - 0.5) + peak + summits;
  if (hm > 13) {
    const t = Math.min(46, 13 + Math.floor((hm - 13) / 3) * 3);
    const alpine = n(0.08, 68);
    const ts: Surface = t >= 43 ? "rock" : t >= 31 ? (alpine > 0.62 ? "rock" : alpine > 0.5 ? "stone" : "meadow") : n(0.06, 69) > 0.32 ? "forest" : "grass";
    raise(t, ts);
  }
  // The granite tor between home and the shelf: bare rock to 10 m.
  // A stepped cone, one step a ring, so its granite shows on every step and a walker can climb it.
  const tor = ellipseD(wx, wz, -22, -38, 13, 10) + 0.08 * (n(0.2, 82) - 0.5);
  if (tor < 1) {
    const t = Math.min(24, 11 + Math.round((1 - tor) * 14));
    raise(t, t >= 18 ? "rock" : "stone");
  }
  // Stone-circle hill: a flat crown inside a ring of terraces.
  const sc = Math.hypot(wx - 80, wz + 6) + 3 * (n(0.08, 70) - 0.5);
  if (sc < 9) [h, s] = [11, "meadow"];
  else if (sc < 14 && h < 10) [h, s] = [10, "grass"];
  // South-east headland: sea cliffs with a flat top.
  if (ellipseD(wx, wz, 92, 70, 24, 17) + 0.2 * (n(0.06, 71) - 0.5) < 1) [h, s] = [Math.max(h, 9), n(0.07, 72) > 0.6 ? "stone" : "grass"];
  // Orchard shelf and the heath, on gentle shelves.
  if (ellipseD(wx, wz, 39, 25, 15, 11) < 1) [h, s] = [8, "grass"];
  if (ellipseD(wx, wz, 74, 40, 17, 13) + 0.2 * (n(0.07, 76) - 0.5) < 1) [h, s] = [Math.max(h, 6), "meadow"];
  // Clay bank: an open slope of clay down to the beach.
  if (ellipseD(wx, wz, -30, 84, 12, 7) < 1) [h, s] = [Math.min(h, 3), "clay"];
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
  const C = cellOf;
  const inside = (x: number, z: number) => x >= 0 && z >= 0 && x < W && z < D;
  const N4 = [
    [1, 0],
    [-1, 0],
    [0, 1],
    [0, -1],
  ] as const;
  /** Cells later edits (trails, scatter) leave alone: plots, groves, the yard and every body's water. */
  const lock = new Uint8Array(W * D);
  /** Banks: the lowest height later edits may leave a cell at. */
  const minH = new Int16Array(W * D).fill(-99);
  /** Cells trees stay off: plots and their 6 m margins, groves, home. */
  const noTree = new Uint8Array(W * D);
  /** Index into `pools` of the pool whose water fills a cell, or −1. */
  const poolOf = new Int16Array(W * D).fill(-1);
  const pools: { id: string; bank: number; cells: number[] }[] = [];
  const log: string[] = [];

  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      const r = islandRadius(wx, wz);
      const coast = coastAt(wx, wz);
      let [h, s] = natural(wx, wz);
      if (h <= 0) {
        set(x, z, h, s);
        continue;
      }
      // Beaches where the land is low; high ground meets the sea as cliffs.
      const south = wz > 60;
      const beachWidth = south ? 9 + 4 * fbm(wx * 0.05, 3, 77) : 4.5;
      if (h <= 4 && r > coast - beachWidth) [h, s] = [1, s === "clay" ? "clay" : "sand"];
      else if (south && h <= 5 && r > coast - beachWidth - 10 && s !== "clay") [h, s] = [fbm(wx * 0.09, wz * 0.09, 78) > 0.52 ? 3 : 2, "dune"];
      set(x, z, h, s);
    }

  // Lagoon and marsh on the west coast: the sea comes in, reeds and mud around it.
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      const d = ellipseD(wx, wz, -96, 72, 16, 10) + 0.3 * (fbm(wx * 0.1, wz * 0.1, 79) - 0.5);
      if (d < 1) set(x, z, -1, "marsh");
      else if (d < 1.7 && get(x, z) >= 0) set(x, z, 1, "marsh");
    }

  // Rocky shoulders where any land drops three steps or more.
  for (let z = 1; z < D - 1; z++)
    for (let x = 1; x < W - 1; x++) {
      const h = get(x, z);
      if (h < 3) continue;
      let maxDrop = 0;
      for (const [dx, dz] of N4) maxDrop = Math.max(maxDrop, h - get(x + dx, z + dz));
      const s = surf(x, z);
      if (maxDrop >= (h >= 17 ? 4 : 3) && (s === S.grass || s === S.forest || s === S.meadow) && noise(x * 0.35, z * 0.35, 5) > 0.55) setSurface(x, z, h >= 17 ? "rock" : "stone");
    }

  /**
   * Drainage shaping, raising land only (pools, the sea and locked cells stay).
   * A: no land cell drops more than one step to a land neighbour; the foot of
   * every cliff gets a one-step-per-metre apron (water collects at the foot of a
   * higher drop, and the film there becomes a lasting pool). B: a priority flood
   * from the sea and every pool; walking up from a step, a flat may run 4.5–6 m
   * (a wavy contour) before the ground rises a step, so no open bed lies more
   * than about 6 m from a step down. B also fills any hollow.
   */
  const shape = (pass: string) => {
    const land = (i: number) => poolOf[i]! < 0 && heights[i]! > 0;
    // A: from the highest cells down, on the lowland's soil only (up to 7 m):
    // the mountains, rock and stone keep their faces.
    let raisedA = 0;
    {
      const soft = new Uint8Array(W * D);
      for (let i = 0; i < W * D; i++) soft[i] = land(i) && !lock[i] && heights[i]! <= 14 && surface[i] !== S.rock && surface[i] !== S.stone ? 1 : 0;
      let maxH = 0;
      for (let i = 0; i < W * D; i++) if (land(i)) maxH = Math.max(maxH, heights[i]!);
      const buckets: number[][] = Array.from({ length: maxH + 1 }, () => []);
      for (let i = 0; i < W * D; i++) if (land(i)) buckets[heights[i]!]!.push(i);
      for (let h = maxH; h > 1; h--) {
        const q = buckets[h]!;
        for (let k = 0; k < q.length; k++) {
          const i = q[k]!;
          if (heights[i] !== h) continue;
          const x = i % W;
          const z = Math.floor(i / W);
          for (const [dx, dz] of N4) {
            const nx = x + dx;
            const nz = z + dz;
            if (!inside(nx, nz)) continue;
            const j = idx(nx, nz);
            if (!soft[j] || heights[j]! >= h - 1) continue;
            heights[j] = h - 1;
            raisedA++;
            buckets[h - 1]!.push(j);
          }
        }
      }
    }
    // B: a heap of (level, run) from the sea and the pools.
    let raisedB = 0;
    {
      const done = new Uint8Array(W * D);
      const heap: number[] = [];
      // Key: level, then the run in tenths of a metre, then the cell. The run is
      // the straight distance from the cell where the level began (its origin),
      // so step lines follow round contours, not grid diagonals.
      const keyOf = (h: number, run10: number, i: number) => ((h + 64) * 1024 + Math.min(1023, run10)) * W * D + i;
      const best = new Float64Array(W * D).fill(Infinity);
      const origin = new Int32Array(W * D);
      const offer = (h: number, run10: number, j: number, o: number) => {
        const k = keyOf(h, run10, j);
        if (k >= best[j]!) return;
        best[j] = k;
        origin[j] = o;
        push(k);
      };
      const push = (k: number) => {
        heap.push(k);
        let c = heap.length - 1;
        while (c > 0) {
          const p = (c - 1) >> 1;
          if (heap[p]! <= k) break;
          heap[c] = heap[p]!;
          c = p;
        }
        heap[c] = k;
      };
      const pop = () => {
        const top = heap[0]!;
        const last = heap.pop()!;
        if (heap.length) {
          let c = 0;
          for (;;) {
            const a = 2 * c + 1;
            if (a >= heap.length) break;
            const b = a + 1 < heap.length && heap[a + 1]! < heap[a]! ? a + 1 : a;
            if (heap[b]! >= last) break;
            heap[c] = heap[b]!;
            c = b;
          }
          heap[c] = last;
        }
        return top;
      };
      for (let i = 0; i < W * D; i++) if (!land(i)) offer(Math.max(-63, heights[i]!), 0, i, i);
      while (heap.length) {
        const k = pop();
        const i = k % (W * D);
        if (done[i] || k !== best[i]) continue;
        done[i] = 1;
        const rest = Math.floor(k / (W * D));
        const h = Math.floor(rest / 1024) - 64;
        if (land(i) && !lock[i] && heights[i] !== h) {
          if (heights[i]! < h) raisedB++;
          heights[i] = h;
        }
        const o = origin[i]!;
        const [ox, oz] = [o % W, Math.floor(o / W)];
        const x = i % W;
        const z = Math.floor(i / W);
        for (const [dx, dz] of N4) {
          const nx = x + dx;
          const nz = z + dz;
          if (!inside(nx, nz)) continue;
          const j = idx(nx, nz);
          if (done[j] || !land(j)) continue;
          const hj = heights[j]!;
          if (hj > h) {
            offer(hj, 0, j, j);
            continue;
          }
          const run = Math.hypot(nx - ox, nz - oz);
          const wide = h <= LOW_GROUND ? TERRACE_LOW : TERRACE_MIN;
          const limit = (h <= LOW_GROUND && narrowGround(ORIGIN.x + nx + 0.5, ORIGIN.z + nz + 0.5) ? TERRACE_NARROW : wide) + 1.5 * noise((ORIGIN.x + nx) * 0.13, (ORIGIN.z + nz) * 0.13, 111);
          // A locked flat keeps its height; a locked hollow is left to the fill.
          if (!lock[j] && run >= limit) offer(h + 1, 0, j, j);
          else offer(h, Math.round(run * 10), j, o);
        }
      }
    }
    log.push(`shape ${pass}: aprons raised ${raisedA} cells, slopes raised ${raisedB}`);
  };

  // ---- Home ----
  const box = (wx0: number, wz0: number, wx1: number, wz1: number, each: (x: number, z: number) => void) => {
    const [x0, z0] = C(wx0, wz0);
    const [x1, z1] = C(wx1 - 0.5, wz1 - 0.5);
    for (let z = z0; z <= z1; z++) for (let x = x0; x <= x1; x++) each(x, z);
  };
  // The pond's meadow, one step down from the yard.
  {
    const m = HOME.meadow;
    box(m.x0, m.z0, m.x1, m.z1, (x, z) => set(x, z, m.h, "meadow"));
  }
  // The yard: flat, the cottage's plot with a dirt porch, and the spawn pad.
  {
    const y = HOME.yard;
    box(y.x0, y.z0, y.x1, y.z1, (x, z) => {
      set(x, z, y.h, "grass");
      noTree[idx(x, z)] = 1;
    });
    box(-13, 7, -7, 14, (x, z) => setSurface(x, z, "dirt"));
    box(-2, 0, 6, 4, (x, z) => {
      set(x, z, y.h, "path");
      noTree[idx(x, z)] = 1;
    });
  }
  // The old oak's knoll, its crown a low stone outcrop on the west. Under the
  // oak, deep leaf mould (peat) in a ring of loam holds water through summer:
  // on grass the oak died of drought on day 27 in one of three round-4 runs.
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      const k = Math.hypot(wx - HOME.oak[0], wz - HOME.oak[1]);
      if (k < 7.5 && get(x, z) < 8) set(x, z, 8, "grass");
      if (k < 3.6) set(x, z, 9, "grass");
      if (k < 4.5 && get(x, z) <= 9) setSurface(x, z, k < 2.5 ? "peat" : "loam");
      if (Math.hypot(wx + 15, wz + 12) < 2.6) set(x, z, 10, "stone");
      // The north-east outcrop: limestone under stone, where coal shows.
      const o = ellipseD(wx, wz, 20, -10, 4.5, 3.6) + 0.2 * (noise(wx * 0.4, wz * 0.4, 14) - 0.5);
      if (o < 1) set(x, z, o < 0.5 ? 11 : 10, "stone");
    }

  // ---- Landmark groundwork ----
  // Quarry: an amphitheatre cut into the Spine's flank, a step per metre from a
  // floor level with the shelf, so no face is higher than one step; stone
  // shows on every step. Its mouth: a valley south through the flank, its
  // floor at the quarry's, its sides rising a step per metre.
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      const d = ellipseD(wx, wz, QUARRY.x, QUARRY.z, 9, 7) + 0.12 * (noise(wx * 0.3, wz * 0.3, 9) - 0.5);
      if (d >= 1.6) continue;
      const cut = d < 0.62 ? 13 : 13 + Math.ceil((d - 0.62) * 7);
      // The floor is spoil (gravel), which takes up rain; the steps are stone.
      if (get(x, z) > cut) set(x, z, cut, d < 0.62 ? "gravel" : "stone");
      else if (d < 0.62 && get(x, z) < 13) set(x, z, 13, "gravel");
    }
  {
    const [cx, z0] = C(QUARRY.x, QUARRY.z);
    for (let z = z0; z < z0 + 30; z++) {
      let done = true;
      for (let x = cx - 12; x <= cx + 12; x++) {
        const side = Math.max(0, cx - 3 - x, x - (cx + 2));
        if (get(x, z) > 13 + side) set(x, z, 13 + side, side === 0 || SURFACES[surf(x, z)] !== "rock" ? "stone" : "rock"), (done = false);
      }
      if (done && z > z0 + 6) break;
    }
  }
  // ---- Water ----
  const addPool = (id: string, bank: number) => {
    pools.push({ id, bank, cells: [] });
    return pools.length - 1;
  };
  const fill = (x: number, z: number, p: number, bed: number) => {
    const i = idx(x, z);
    if (poolOf[i]! >= 0 && poolOf[i] !== p) throw new Error(`terrain: ${pools[p]!.id} overlaps ${pools[poolOf[i]!]!.id} at ${x},${z}`);
    if (poolOf[i]! < 0) pools[p]!.cells.push(i);
    poolOf[i] = p;
    set(x, z, bed, "pond_bed");
    lock[i] = 1;
    noTree[i] = 1;
  };
  /** Raise a bank cell to hold water at `bank` and keep it there. */
  const holdBank = (x: number, z: number, bank: number) => {
    const i = idx(x, z);
    if (poolOf[i]! >= 0 || get(x, z) <= 0) return;
    if (get(x, z) < bank) {
      log.push(`levee ${x},${z} ${get(x, z)}→${bank}`);
      heights[i] = bank;
    }
    minH[i] = Math.max(minH[i]!, bank);
  };

  // The upland lake: bank 12 (water at 5.625 m), bed two or three steps down, an islet.
  const LAKE_BANK = 12;
  const lake = addPool("lake", LAKE_BANK);
  for (let z = 0; z < D; z++)
    for (let x = 0; x < W; x++) {
      const wx = ORIGIN.x + x + 0.5;
      const wz = ORIGIN.z + z + 0.5;
      const d = ellipseD(wx, wz, 50, -44, 19, 11.5);
      if (d < 1.3 && d >= 1) {
        if (get(x, z) < LAKE_BANK) set(x, z, LAKE_BANK, d < 1.12 ? "sand" : "grass");
        else if (d < 1.12) setSurface(x, z, "sand");
        minH[idx(x, z)] = LAKE_BANK;
      }
      if (d >= 1) continue;
      if (Math.hypot(wx - 57, wz + 45) < 3.4) {
        set(x, z, 13, Math.hypot(wx - 57, wz + 45) < 2.2 ? "meadow" : "stone");
        lock[idx(x, z)] = 1;
        continue;
      }
      fill(x, z, lake, d < 0.6 ? LAKE_BANK - 3 : LAKE_BANK - 2);
    }

  // The home pond: bank 6 (water at 2.625 m), bed one step down at the edges, two in the middle.
  const P = HOME.pond;
  const pond = addPool("pond", P.bank);
  box(P.x0, P.z0, P.x1, P.z1, (x, z) => {
    const wx = ORIGIN.x + x;
    const wz = ORIGIN.z + z;
    const corner = (wx === P.x0 || wx === P.x1 - 1) && (wz === P.z0 || wz === P.z1 - 1);
    if (corner) return;
    const edge = wx === P.x0 || wx === P.x1 - 1 || wz === P.z0 || wz === P.z1 - 1;
    fill(x, z, pond, edge ? P.bank - 1 : P.bank - 2);
  });
  box(P.x0 - 1, P.z0 - 1, P.x1 + 1, P.z1 + 1, (x, z) => holdBank(x, z, P.bank));
  // Its west bank is bare dirt, wet enough for mud; a sand bar on the north.
  box(P.x0 - 2, P.z0 + 1, P.x0, P.z1 - 1, (x, z) => poolOf[idx(x, z)]! < 0 && setSurface(x, z, "dirt"));
  box(P.x0 + 1, P.z0 - 2, P.x1 - 1, P.z0, (x, z) => poolOf[idx(x, z)]! < 0 && setSurface(x, z, "sand"));

  /**
   * A river is a chain of level pools along a Manhattan centre line: one
   * rectangle per straight run (split every 8 m), the corner square with the
   * run that reaches it, so every pool meets the next along one straight edge.
   * A rectangle's bank is the lowest ground around it, never above the bank
   * upstream; rectangles at one bank are one pool. Its water stands 125 mm into
   * the bank layer (the spill head over a one-layer notch). Where the bank
   * drops, the lower pool's first row is its outlet notch and the upper pool's
   * last row keeps one layer of bed above the lower water: a waterfall. A bank
   * below 2 opens the rest of the channel to the sea.
   */
  const river = (r: (typeof RIVERS)[number], upstream: number) => {
    type Rect = { x0: number; z0: number; x1: number; z1: number; bank: number };
    const rects: Rect[] = [];
    // Segment i runs from point i to point i + 1 at that point's width (cells).
    const widths = r.pts.map((p) => p[2] ?? r.w);
    const lo = (c: number, w: number) => c - Math.floor(w / 2);
    const pts = r.pts.map(([wx, wz]) => C(wx, wz));
    for (let i = 0; i + 1 < pts.length; i++) {
      const [ax, az] = pts[i]!;
      const [bx, bz] = pts[i + 1]!;
      const last = i + 2 === pts.length;
      const w = widths[i]!;
      // The corner square belongs to the run that reaches it: this run starts
      // beyond the last run's channel and covers the next run's.
      const wp = widths[Math.max(0, i - 1)]!;
      const wn = widths[Math.min(widths.length - 1, i + 1)]!;
      if (az === bz) {
        const dir = Math.sign(bx - ax);
        const start = i === 0 ? ax : dir > 0 ? lo(ax, wp) + wp : lo(ax, wp) - 1;
        const end = last ? bx : dir > 0 ? lo(bx, wn) + wn - 1 : lo(bx, wn);
        for (let s = start; dir > 0 ? s <= end : s >= end; s += 8 * dir) {
          const e = dir > 0 ? Math.min(end, s + 7) : Math.max(end, s - 7);
          rects.push({ x0: Math.min(s, e), x1: Math.max(s, e) + 1, z0: lo(az, w), z1: lo(az, w) + w, bank: 0 });
        }
      } else {
        const dir = Math.sign(bz - az);
        const start = i === 0 ? az : dir > 0 ? lo(az, wp) + wp : lo(az, wp) - 1;
        const end = last ? bz : dir > 0 ? lo(bz, wn) + wn - 1 : lo(bz, wn);
        for (let s = start; dir > 0 ? s <= end : s >= end; s += 8 * dir) {
          const e = dir > 0 ? Math.min(end, s + 7) : Math.max(end, s - 7);
          rects.push({ z0: Math.min(s, e), z1: Math.max(s, e) + 1, x0: lo(ax, w), x1: lo(ax, w) + w, bank: 0 });
        }
      }
    }
    if (r.source) {
      const [x0, z0] = C(r.source.x0, r.source.z0);
      const [x1, z1] = C(r.source.x1, r.source.z1);
      rects.unshift({ x0, z0, x1, z1, bank: 0 });
    }
    const mine = new Set<number>();
    for (const q of rects) for (let z = q.z0; z < q.z1; z++) for (let x = q.x0; x < q.x1; x++) if (poolOf[idx(x, z)]! < 0) mine.add(idx(x, z));
    const ring = (q: Rect) => {
      const out: [number, number][] = [];
      for (let z = q.z0; z < q.z1; z++)
        for (let x = q.x0; x < q.x1; x++)
          for (const [dx, dz] of N4) {
            const nx = x + dx;
            const nz = z + dz;
            const j = idx(nx, nz);
            if (!inside(nx, nz) || mine.has(j) || poolOf[j]! >= 0 || get(nx, nz) <= 0) continue;
            out.push([nx, nz]);
          }
      return out;
    };
    let bank = upstream;
    let sea = false;
    for (const [k, q] of rects.entries()) {
      let low = 99;
      for (const [x, z] of ring(q)) low = Math.min(low, get(x, z));
      if (k === 0 && r.startBank !== undefined) bank = r.startBank;
      else bank = Math.min(bank, low);
      if (bank < 2) sea = true;
      q.bank = sea ? -1 : bank;
    }
    // Pools by bank; carve.
    const byBank = new Map<number, number>();
    const bankOf = new Map<number, number>();
    for (const q of rects) {
      if (q.bank < 0) {
        for (let z = q.z0; z < q.z1; z++) for (let x = q.x0; x < q.x1; x++) if (poolOf[idx(x, z)]! < 0) set(x, z, -1, "sand");
        continue;
      }
      let p = byBank.get(q.bank);
      if (p === undefined) {
        p = addPool(`${r.name}_${String(q.bank).padStart(2, "0")}`, q.bank);
        byBank.set(q.bank, p);
      }
      for (let z = q.z0; z < q.z1; z++)
        for (let x = q.x0; x < q.x1; x++) {
          if (poolOf[idx(x, z)]! >= 0) continue;
          bankOf.set(idx(x, z), q.bank);
          fill(x, z, p, q.bank - 1);
        }
      for (const [x, z] of ring(q)) holdBank(x, z, q.bank);
    }
    // Deep rivers: two layers of water away from any other body.
    if (r.deep)
      for (const [i, b] of bankOf) {
        const x = i % W;
        const z = Math.floor(i / W);
        const edge = N4.some(([dx, dz]) => {
          const j = idx(x + dx, z + dz);
          return poolOf[j]! >= 0 && (pools[poolOf[j]!]!.bank !== b || !bankOf.has(j)) || get(x + dx, z + dz) <= 0 && poolOf[j]! < 0;
        });
        if (!edge) heights[i] = b - 2;
      }
    return bank;
  };
  river(RIVERS[0]!, 99);
  river(RIVERS[1]!, LAKE_BANK - 1);
  river(RIVERS[2]!, P.bank - 1);
  for (const r of RIVERS.slice(3)) river(r, 99);
  // Every pool cell beside a lower body keeps one layer of bed above that
  // body's water: the lip it falls over.
  for (const [p, pool] of pools.entries())
    for (const i of pool.cells) {
      const x = i % W;
      const z = Math.floor(i / W);
      for (const [dx, dz] of N4) {
        const j = idx(x + dx, z + dz);
        const q = poolOf[j]!;
        const lower = (q >= 0 && q !== p && pools[q]!.bank < pool.bank) || (q < 0 && heights[j]! <= 0);
        if (lower && heights[i]! < pool.bank - 1) heights[i] = pool.bank - 1;
      }
    }

  // A clay bank on the brook's west side, below the kitchen garden.
  box(6, 22, 13, 36, (x, z) => {
    const d = ellipseD(ORIGIN.x + x + 0.5, ORIGIN.z + z + 0.5, 10, 29, 2.6, 5.8) + 0.3 * (noise(x * 0.5, z * 0.5, 15) - 0.5);
    if (d < 1 && poolOf[idx(x, z)]! < 0 && !lock[idx(x, z)]) setSurface(x, z, "clay");
  });

  // ---- Drainage: gentle slopes, no cliffs, no wide flats ----
  shape("terrain");

  // The yard and the spawn pad: one flat at the highest ground of their
  // footprint, so every edge drops away from it.
  {
    const y = HOME.yard;
    let yh = -99;
    box(y.x0, y.z0, y.x1, y.z1, (x, z) => (yh = Math.max(yh, get(x, z))));
    box(-2, 0, 6, 4, (x, z) => (yh = Math.max(yh, get(x, z))));
    box(y.x0, y.z0, y.x1, y.z1, (x, z) => {
      heights[idx(x, z)] = yh;
      lock[idx(x, z)] = 1;
    });
    box(-2, 0, 6, 4, (x, z) => {
      heights[idx(x, z)] = yh;
      lock[idx(x, z)] = 1;
    });
    log.push(`yard at ${yh}`);
  }

  // Pads: flat at the highest ground of their footprint after shaping, so they
  // drain over every edge. The cave's knoll behind its mouth stands as tall as
  // the facade (4 m, 8 steps), so its back is buried.
  const padH = new Map<string, number>();
  for (const p of PADS) {
    const [x0, z0] = C(p.x - p.w / 2 - 1, p.z - p.d / 2 - 1);
    const [x1, z1] = C(p.x + p.w / 2 + 0.5, p.z + p.d / 2 + 0.5);
    let h = -99;
    for (let z = z0; z <= z1; z++) for (let x = x0; x <= x1; x++) h = Math.max(h, get(x, z));
    padH.set(p.id, h);
    for (let z = z0; z <= z1; z++)
      for (let x = x0; x <= x1; x++) {
        set(x, z, h, p.surface ?? (SURFACES[surf(x, z)] as Surface));
        lock[idx(x, z)] = 1;
      }
  }
  {
    const base = padH.get("cave")!;
    for (let z = 0; z < D; z++)
      for (let x = 0; x < W; x++) {
        const wx = ORIGIN.x + x + 0.5;
        const wz = ORIGIN.z + z + 0.5;
        if (wz > -62 || ellipseD(wx, wz, -30, -64.5, 6.5, 3.2) + 0.3 * (noise(wx * 0.4, wz * 0.4, 12) - 0.5) >= 1) continue;
        const top = base + (Math.abs(wx + 29.5) < 3.5 && wz < -62 ? 8 : 7 - (noise(wx * 0.5, wz * 0.5, 13) > 0.5 ? 1 : 0));
        if (get(x, z) < top) set(x, z, top, "stone");
      }
  }

  // ---- Annual plots ----
  const plans: IslandPlan["lots"] = [];
  const plotBoxes: IslandPlan["plots"] = [];
  const blockOf = (wx: number) => Math.floor((wx - ORIGIN.x) / blockMeters);
  const plotStands: PropPlacement[] = [];
  let carrotAt: [number, number] = [0, 0];
  const crownCells = new Map<string, [number, number][]>();
  for (const [n, p] of PLOTS.entries()) {
    const reach = Math.max(p.rx, p.rz) + 2 * p.rings + 4;
    const jitter = (wx: number, wz: number) => 0.1 * (noise(wx * 0.4, wz * 0.4, 90 + n) - 0.5);
    // Terrace index: 0 crown, 1..rings loam, rings + 1 margin, −1 outside.
    const tier = (wx: number, wz: number) => {
      const j = jitter(wx, wz);
      for (let k = 0; k <= p.rings; k++) if (ellipseRot(wx, wz, p.cx, p.cz, p.rx + 2 * k, p.rz + 2 * k, p.rot) + j < 1) return k;
      const band = (p.band ?? 3.5) - 1.5 + 1.5 * noise(wx * 0.15, wz * 0.15, 95 + n);
      return ellipseRot(wx, wz, p.cx, p.cz, p.rx + 2 * p.rings + band, p.rz + 2 * p.rings + band, p.rot) + j < 1 ? p.rings + 1 : -1;
    };
    const cells: [number, number, number][] = [];
    box(p.cx - reach, p.cz - reach, p.cx + reach, p.cz + reach, (x, z) => {
      const t = tier(ORIGIN.x + x + 0.5, ORIGIN.z + z + 0.5);
      if (t >= 0 && poolOf[idx(x, z)]! < 0) cells.push([x, z, t]);
    });
    let top = -99;
    for (const [x, z] of cells) top = Math.max(top, get(x, z));
    const h0 = top + p.rings;
    const crown: [number, number][] = [];
    const ring1: [number, number][] = [];
    let [bx0, bz0, bx1, bz1] = [99, 99, -99, -99];
    for (const [x, z, t] of cells) {
      const [wx, wz] = [ORIGIN.x + x, ORIGIN.z + z];
      if (t === 0) set(x, z, h0, p.soil), crown.push([x, z]);
      else if (t <= p.rings) set(x, z, h0 - t, "loam"), t === 1 && ring1.push([x, z]);
      else set(x, z, Math.max(get(x, z), h0 - p.rings - 1), noise(wx * 0.3, wz * 0.3, 97) > 0.62 ? "sand" : "gravel");
      lock[idx(x, z)] = 1;
      [bx0, bz0, bx1, bz1] = [Math.min(bx0, wx), Math.min(bz0, wz), Math.max(bx1, wx + 1), Math.max(bz1, wz + 1)];
    }
    crownCells.set(p.id, crown);
    const clear = reach + 6;
    box(p.cx - clear, p.cz - clear, p.cx + clear, p.cz + clear, (x, z) => {
      if (inside(x, z) && ellipseRot(ORIGIN.x + x + 0.5, ORIGIN.z + z + 0.5, p.cx, p.cz, p.rx + 2 * p.rings + 9.5, p.rz + 2 * p.rings + 9.5, p.rot) < 1) noTree[idx(x, z)] = 1;
    });
    plotBoxes.push({ id: p.id, x0: bx0, z0: bz0, x1: bx1, z1: bz1 });
    // 2 × 2 m squares wholly on the crown, nearest the centre first, one per species.
    const onCrown = new Set(crown.map(([x, z]) => idx(x, z)));
    const squares: [number, number][] = [];
    for (const [x, z] of crown)
      if (onCrown.has(idx(x + 1, z)) && onCrown.has(idx(x, z + 1)) && onCrown.has(idx(x + 1, z + 1))) squares.push([x, z]);
    squares.sort((a, b) => Math.hypot(ORIGIN.x + a[0] + 1 - p.cx, ORIGIN.z + a[1] + 1 - p.cz) - Math.hypot(ORIGIN.x + b[0] + 1 - p.cx, ORIGIN.z + b[1] + 1 - p.cz) || a[1] - b[1] || a[0] - b[0]);
    const taken = new Set<number>();
    const usedRing = new Set<number>();
    for (const slug of p.species) {
      const sq = squares.find(([x, z]) => ![0, 1].some((dx) => [0, 1].some((dz) => taken.has(idx(x + dx, z + dz)))));
      if (!sq) throw new Error(`terrain: plot ${p.id} has no crown square left for ${slug}`);
      for (const dx of [0, 1]) for (const dz of [0, 1]) taken.add(idx(sq[0] + dx, sq[1] + dz));
      const [sx, sz] = [ORIGIN.x + sq[0], ORIGIN.z + sq[1]];
      for (const [dx, dz] of [
        [0, 0],
        [2, 0],
        [0, 2],
        [2, 2],
      ] as const)
        plans.push({ species: slug, bx: blockOf(sx) + dx, bz: blockOf(sz) + dz, count: 3 });
      // Two fruiting stands on the loam ring nearest its square (carrots have none).
      const asset = slug === "flora.flax" ? "flora.flax" : slug === "flora.wheat" ? "flora.wheat" : slug === "flora.herb" ? "deco.flower_white" : "";
      if (!asset) continue;
      const near = ring1
        .filter(([x, z]) => !usedRing.has(idx(x, z)))
        .sort((a, b) => Math.hypot(a[0] - sq[0] - 0.5, a[1] - sq[1] - 0.5) - Math.hypot(b[0] - sq[0] - 0.5, b[1] - sq[1] - 0.5) || a[1] - b[1] || a[0] - b[0]);
      for (const [x, z] of near.slice(0, 2)) {
        usedRing.add(idx(x, z));
        const [wx, wz] = [ORIGIN.x + x + 0.5, ORIGIN.z + z + 0.5];
        plotStands.push({ assetId: asset, x: wx, z: wz, rotation: Math.floor(hash(2 * wx, 2 * wz, 81) * 4) });
      }
    }
    // The kitchen garden's carrot founder: the crown cell farthest from the lots.
    if (n === 0) {
      const free = crown.filter(([x, z]) => !taken.has(idx(x, z)));
      free.sort((a, b) => Math.hypot(ORIGIN.x + b[0] + 0.5 - p.cx, ORIGIN.z + b[1] + 0.5 - p.cz) - Math.hypot(ORIGIN.x + a[0] + 0.5 - p.cx, ORIGIN.z + a[1] + 0.5 - p.cz) || a[1] - b[1] || a[0] - b[0]);
      const f = free.find(([x, z]) => {
        const j = jitter(ORIGIN.x + x + 0.5, ORIGIN.z + z + 0.5);
        return ellipseRot(ORIGIN.x + x + 0.5, ORIGIN.z + z + 0.5, p.cx, p.cz, p.rx, p.rz, p.rot) + j < 0.8;
      }) ?? free[0];
      if (!f) throw new Error("terrain: no room for the kitchen carrot");
      carrotAt = [ORIGIN.x + f[0] + 0.25, ORIGIN.z + f[1] + 0.25];
      // The tilled bed, where flax and wheat seed can be sown: the run of
      // three free crown cells along x nearest spawn. Surface only, on the
      // knoll's top step, which drains first.
      const open = new Set(free.filter((c) => c !== f).map(([x, z]) => idx(x, z)));
      let bed: [number, number] | undefined;
      let best = Infinity;
      for (const [x, z] of free) {
        if (![0, 1, 2].every((dx) => open.has(idx(x + dx, z)))) continue;
        const d = Math.hypot(ORIGIN.x + x + 1.5 - HOME.spawn[0], ORIGIN.z + z + 0.5 - HOME.spawn[1]);
        if (d < best) [best, bed] = [d, [x, z]];
      }
      if (!bed) throw new Error("terrain: no room for the kitchen's tilled bed");
      for (const dx of [0, 1, 2]) setSurface(bed[0] + dx, bed[1], "tilled");
      log.push(`kitchen tilled bed: x ${ORIGIN.x + bed[0]}..${ORIGIN.x + bed[0] + 3}, z ${ORIGIN.z + bed[1]}..${ORIGIN.z + bed[1] + 1}`);
    }
  }

  // ---- Mushroom groves ----
  const groveTrees: PropPlacement[] = [];
  for (const g of GROVES) {
    const [ux, uz] = g.fall === "e" ? [1, 0] : g.fall === "w" ? [-1, 0] : g.fall === "s" ? [0, 1] : [0, -1];
    // Distance uphill from the low edge, in metres.
    const lowEdge = (wx: number, wz: number) => (ux > 0 ? g.x1 - 1 - wx : ux < 0 ? wx - g.x0 : uz > 0 ? g.z1 - 1 - wz : wz - g.z0);
    let low = -99;
    box(g.x0, g.z0, g.x1, g.z1, (x, z) => {
      if (lowEdge(ORIGIN.x + x, ORIGIN.z + z) === 0) low = Math.max(low, get(x, z));
    });
    // Terraces follow a wavy contour: the step line shifts with the position
    // along the slope only, so every cell still has a lower or level
    // neighbour downhill. The glade floor is an irregular clearing; the rest
    // of the box keeps the wood's floor.
    const [gcx, gcz] = [(g.x0 + g.x1) / 2, (g.z0 + g.z1) / 2];
    const gi = GROVES.indexOf(g);
    box(g.x0, g.z0, g.x1, g.z1, (x, z) => {
      const [wx, wz] = [ORIGIN.x + x, ORIGIN.z + z];
      const up = lowEdge(wx, wz);
      const along = ux !== 0 ? wz : wx;
      const wave = 0.9 + 0.9 * Math.sin(along * 0.55 + gi * 2.1);
      const natural = SURFACES[surf(x, z)] as Surface;
      const blob = ellipseD(wx + 0.5, wz + 0.5, gcx, gcz, (g.x1 - g.x0) / 2 - 0.5, (g.z1 - g.z0) / 2 - 0.5) + 0.45 * (fbm(wx * 0.18, wz * 0.18, 101 + gi) - 0.5);
      const floor = blob < 0.95 ? g.surface : natural === "glade" || natural === "autumn" || natural === "forest" || natural === "grass" ? natural : "forest";
      if (poolOf[idx(x, z)]! >= 0) return;
      set(x, z, Math.max(get(x, z), low + Math.min(4, Math.floor(Math.max(0, up - wave + 0.9) / 2))), floor);
      lock[idx(x, z)] = 1;
      noTree[idx(x, z)] = 1;
    });
    box(g.x0 - 3, g.z0 - 3, g.x1 + 3, g.z1 + 3, (x, z) => (noTree[idx(x, z)] = 1));
    // Staggered rows across the slope: one row per terrace, trees 4 m apart
    // along it, the next row 2 m uphill and 2 m along.
    const span = ux !== 0 ? g.z1 - g.z0 : g.x1 - g.x0;
    const depth = ux !== 0 ? g.x1 - g.x0 : g.z1 - g.z0;
    const at = (u: number, v: number): [number, number] => {
      // u: metres uphill from the low edge; v: metres along it from the grove's west/north side.
      const wx = ux > 0 ? g.x1 - u : ux < 0 ? g.x0 + u : g.x0 + v;
      const wz = uz > 0 ? g.z1 - u : uz < 0 ? g.z0 + u : g.z0 + v;
      return ux !== 0 ? [wx, g.z0 + v] : [wx, wz];
    };
    let k = 0;
    for (let row = 0; 2 * row + 1 < depth - 1; row++) {
      for (let v = 1.5 + 2 * (row % 2); v < span - 1; v += 4) {
        const [wx, wz] = at(2 * row + 1, v);
        const asset = g.trees[k++ % g.trees.length]!;
        groveTrees.push({ assetId: asset, x: wx, z: wz, rotation: (row + k) % 4 });
        // A mushroom lot between this tree and its uphill neighbours.
        if (2 * row + 3 < depth - 1 && v + 2 < span - 1) {
          const [lx, lz] = at(2 * row + 2.25, v + 1);
          plans.push({ species: "flora.mushroom", bx: blockOf(lx), bz: blockOf(lz), count: 2 });
        }
        if ((row + k) % 3 === 0 && v + 2 < span - 1) {
          const [sx, sz] = at(2 * row + 1, v + 2);
          plotStands.push({ assetId: "deco.mushroom", x: sx, z: sz, rotation: k % 4 });
        }
      }
    }
  }

  // Aprons and slopes around the plots, groves and yard.
  shape("features");

  // ---- Trails ----
  const ramps: TerrainData["ramps"] = [];
  const rampAt = new Set<number>();
  const paint = (x: number, z: number) => {
    const s = surf(x, z);
    if (s !== S.tilled && s !== S.pond_bed && s !== S.stone && s !== S.rock && s !== S.sand && s !== S.clay) setSurface(x, z, "path");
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
  const addRamp = (x: number, z: number, dir: RampDir) => {
    ramps.push({ x, z, dir });
    rampAt.add(idx(x, z));
  };
  /** Outer trail: paints a path and carves stairs so each cell differs by at most one step. */
  const trail = (pts: [number, number][]) => {
    walk(pts, (x, z, px, pz) => {
      const i = idx(x, z);
      if (lock[i] || get(x, z) <= 0) return;
      if (x === px && z === pz) {
        paint(x, z);
        return;
      }
      const prev = get(px, pz);
      let h = get(x, z);
      if (!lock[idx(px, pz)] && poolOf[idx(px, pz)]! < 0) {
        if (h > prev + 1) h = prev + 1;
        if (h < prev - 1) h = prev - 1;
      }
      h = Math.max(h, minH[i]!);
      heights[i] = h;
      paint(x, z);
      noTree[i] = 1;
      if (Math.abs(h - prev) === 1 && !lock[idx(px, pz)] && poolOf[idx(px, pz)]! < 0) {
        const [lx, lz, hx, hz] = h > prev ? [px, pz, x, z] : [x, z, px, pz];
        const dir: RampDir = hx > lx ? "e" : hx < lx ? "w" : hz > lz ? "s" : "n";
        if (!rampAt.has(idx(lx, lz)) && !lock[idx(lx, lz)]) addRamp(lx, lz, dir);
      }
    });
  };
  // North: past the oak's knoll and the tor, up onto the shelf, to the quarry and the spring.
  trail([
    [0.5, 0.5],
    [0.5, -20.5],
    [-4.5, -30.5],
    [-4.5, -56.5],
    [-12.5, -66.5],
  ]);
  trail([
    [-4.5, -56.5],
    [-0.5, -60.5],
    [-0.5, -70.5],
  ]);
  // The shelf east to the north grove and the lake's south shore.
  trail([
    [-4.5, -44.5],
    [6.5, -44.5],
    [6.5, -48.5],
    [24.5, -48.5],
    [30.5, -40.5],
  ]);
  // The north garden.
  trail([
    [0.5, -14.5],
    [10.5, -14.5],
  ]);
  // Mountain trail to the watchtower, past the cave.
  trail([
    [-4.5, -56.5],
    [-18.5, -56.5],
    [-30.5, -58.5],
    [-44.5, -60.5],
    [-52.5, -62.5],
    [-52.5, -65.5],
  ]);
  // West: from the yard to the highlands and the glade (ford the creek).
  trail([
    [-20.5, 10.5],
    [-38.5, 6.5],
    [-54.5, -6.5],
    [-66.5, -14.5],
    [-68.5, -22.5],
  ]);
  // South-west: the birch wood, the glade, the clay bank.
  trail([
    [-38.5, 6.5],
    [-44.5, 26.5],
    [-56.5, 40.5],
    [-66.5, 40.5],
  ]);
  trail([
    [-56.5, 40.5],
    [-44.5, 62.5],
    [-32.5, 76.5],
  ]);
  // South: the fields and the cove.
  trail([
    [-6.5, 20.5],
    [-6.5, 50.5],
    [-4.5, 76.5],
    [-4.5, 86.5],
  ]);
  trail([
    [-6.5, 54.5],
    [-10.5, 54.5],
  ]);
  // East: the plateau, the orchard, the heath, the headland.
  trail([
    [6.5, 2.5],
    [8.5, -4.5],
    [28.5, -4.5],
    [40.5, 6.5],
    [38.5, 16.5],
  ]);
  trail([
    [40.5, 6.5],
    [50.5, 14.5],
    [60.5, 30.5],
    [72.5, 36.5],
  ]);
  trail([
    [60.5, 30.5],
    [70.5, 12.5],
    [76.5, 0.5],
    [79.5, -5.5],
  ]);
  trail([
    [72.5, 36.5],
    [86.5, 58.5],
    [93.5, 70.5],
  ]);
  // The east fields from the brook's east bank.
  trail([
    [20.5, 36.5],
    [20.5, 74.5],
  ]);
  trail([
    [28.5, -4.5],
    [20.5, 24.5],
    [20.5, 36.5],
  ]);

  // ---- Safety net: no land in a hollow ----
  // A priority flood from the sea over cell heights (water cells at their beds):
  // any land cell below its flood level is raised to it and logged.
  {
    const level = new Int16Array(W * D);
    const seen = new Uint8Array(W * D);
    const heap: [number, number][] = [];
    const push = (l: number, i: number) => {
      heap.push([l, i]);
      let k = heap.length - 1;
      while (k > 0) {
        const p = (k - 1) >> 1;
        if (heap[p]![0] < l || (heap[p]![0] === l && heap[p]![1] <= i)) break;
        [heap[p], heap[k]] = [heap[k]!, heap[p]!];
        k = p;
      }
    };
    const pop = () => {
      const top = heap[0]!;
      const last = heap.pop()!;
      if (heap.length) {
        heap[0] = last;
        let k = 0;
        for (;;) {
          const a = 2 * k + 1;
          const b = a + 1;
          let m = k;
          const lt = (u: number, v: number) => heap[u]![0] < heap[v]![0] || (heap[u]![0] === heap[v]![0] && heap[u]![1] < heap[v]![1]);
          if (a < heap.length && lt(a, m)) m = a;
          if (b < heap.length && lt(b, m)) m = b;
          if (m === k) break;
          [heap[m], heap[k]] = [heap[k]!, heap[m]!];
          k = m;
        }
      }
      return top;
    };
    for (let i = 0; i < W * D; i++)
      if (heights[i]! <= 0 && poolOf[i]! < 0) {
        seen[i] = 1;
        level[i] = heights[i]!;
        push(level[i]!, i);
      }
    let raised = 0;
    while (heap.length) {
      const [l, i] = pop();
      const x = i % W;
      const z = Math.floor(i / W);
      for (const [dx, dz] of N4) {
        const nx = x + dx;
        const nz = z + dz;
        if (!inside(nx, nz)) continue;
        const j = idx(nx, nz);
        if (seen[j]) continue;
        seen[j] = 1;
        if (poolOf[j]! < 0 && heights[j]! < l) {
          raised++;
          log.push(`fill ${lock[j] ? "locked " : ""}${ORIGIN.x + nx},${ORIGIN.z + nz} ${heights[j]}→${l}`);
          heights[j] = l;
        }
        level[j] = Math.max(heights[j]!, l);
        push(level[j]!, j);
      }
    }
    if (raised) log.push(`fill raised ${raised} cells`);
  }

  // ---- Check every pool's outlet (worldlab traps, on cells) ----
  {
    // Bodies at one bank that touch are one body.
    const group = new Int16Array(pools.length).map((_, i) => i);
    const find = (a: number): number => (group[a] === a ? a : (group[a] = find(group[a]!)));
    for (const [p, pool] of pools.entries())
      for (const i of pool.cells)
        for (const [dx, dz] of N4) {
          const q = poolOf[i + dx + dz * W]!;
          if (q >= 0 && q !== p && pools[q]!.bank === pool.bank) group[find(p)] = find(q);
        }
    // Flood levels as worldlab computes them (water columns at their beds).
    const flood = new Int16Array(W * D).fill(999);
    const heap: [number, number][] = [];
    for (let i = 0; i < W * D; i++) if (heights[i]! <= 0 && poolOf[i]! < 0) (flood[i] = heights[i]!), heap.push([flood[i]!, i]);
    // A simple bucket queue: heights are small integers.
    const buckets = new Map<number, number[]>();
    for (const [l, i] of heap) (buckets.get(l) ?? buckets.set(l, []).get(l)!).push(i);
    for (let l = -2; l <= 60; l++) {
      const q = buckets.get(l) ?? [];
      for (let k = 0; k < q.length; k++) {
        const i = q[k]!;
        if (flood[i] !== l) continue;
        const x = i % W;
        const z = Math.floor(i / W);
        for (const [dx, dz] of N4) {
          if (!inside(x + dx, z + dz)) continue;
          const j = idx(x + dx, z + dz);
          const f = Math.max(heights[j]!, l);
          if (f < flood[j]!) {
            flood[j] = f;
            (buckets.get(f) ?? buckets.set(f, []).get(f)!).push(j);
          }
        }
      }
    }
    const errors: string[] = [];
    const members = new Map<number, number[]>();
    for (const [p, pool] of pools.entries()) (members.get(find(p)) ?? members.set(find(p), []).get(find(p))!).push(...pool.cells);
    for (const [g, cells] of members) {
      const own = new Set(cells);
      const rim = new Set<number>();
      for (const i of cells)
        for (const [dx, dz] of N4) {
          const j = i + dx + dz * W;
          if (!own.has(j)) rim.add(j);
        }
      const sorted = [...rim].sort((a, b) => heights[a]! - heights[b]! || a - b);
      const outlet = heights[sorted[0]!]!;
      const notch = new Set([sorted[0]!]);
      const queue = [sorted[0]!];
      while (queue.length) {
        const i = queue.pop()!;
        for (const [dx, dz] of N4) {
          const j = i + dx + dz * W;
          if (!notch.has(j) && rim.has(j) && heights[j] === outlet) notch.add(j), queue.push(j);
        }
      }
      let bankY = 999;
      let open = false;
      for (const i of sorted) {
        if (notch.has(i)) open ||= flood[i]! <= heights[i]!;
        else bankY = Math.min(bankY, heights[i]!);
      }
      if (!open || outlet > bankY - 1) {
        const n = sorted[0]!;
        errors.push(`${pools[g]!.id}: outlet ${outlet} at ${n % W},${Math.floor(n / W)} (open ${open}), bank ${bankY}`);
      }
    }
    if (errors.length) throw new Error(`terrain: trapped pools\n${errors.join("\n")}`);
  }

  // Keep only stairs that still span exactly one step.
  const spans = (r: TerrainData["ramps"][number]) => {
    const d = r.dir === "w" ? [-1, 0] : r.dir === "e" ? [1, 0] : r.dir === "n" ? [0, -1] : [0, 1];
    return get(r.x + d[0]!, r.z + d[1]!) === get(r.x, r.z) + 1 && poolOf[idx(r.x, r.z)]! < 0 && poolOf[idx(r.x + d[0]!, r.z + d[1]!)]! < 0;
  };
  for (let i = ramps.length - 1; i >= 0; i--) if (!spans(ramps[i]!)) rampAt.delete(idx(ramps[i]!.x, ramps[i]!.z)), ramps.splice(i, 1);
  for (const r of ramps) setSurface(r.x, r.z, "path");

  const props: Placed[] = [
    { assetId: "prop.flower_bank", x: -19.5, z: 5, rotation: 0 },
    { assetId: "prop.flower_bank", x: -19.5, z: 16, rotation: 1 },
    { assetId: "prop.potting_bench", x: -5.75, z: 12.5, rotation: 1 },
    { assetId: "prop.woodpile", x: -15.5, z: 14, rotation: 1 },
    { assetId: "prop.lantern_post", x: -3.5, z: 4.5, rotation: 0 },
    { assetId: "prop.stump_seat", x: 2.5, z: 1.5, rotation: 0 },
    { assetId: "prop.signpost", x: 5.5, z: 0.5, rotation: 3 },
    { assetId: "prop.crate_stack", x: -6.5, z: 16.5, rotation: 0 },
  ];
  const onPath = new Uint8Array(W * D);
  for (let i = 0; i < W * D; i++) if (surface[i] === S.path) onPath[i] = 1;
  const marks = landmarks(get, surf, onPath, rampAt);
  const placed = hand(get, surf);
  // Home: the oak's knoll and the yard's surroundings keep only hand-placed trees.
  box(-24, -20, 28, 26, (x, z) => (noTree[idx(x, z)] = 1));
  props.push(...marks);
  props.push(...forest(get, surf, onPath, rampAt, [...marks, ...placed, ...groveTrees, ...plotStands, { assetId: "flora.oak_tree.large", x: HOME.oak[0], z: HOME.oak[1], rotation: 0 }, { assetId: "flora.berry_bush", x: HOME.berry[0], z: HOME.berry[1], rotation: 0 }], noTree, poolOf));
  props.push(...groveTrees, ...plotStands);
  props.push(...placed);
  for (const p of props) {
    p.x = Math.round(p.x * 16) / 16;
    p.z = Math.round(p.z * 16) / 16;
  }

  // ---- Founders and stands settle on flat ground ----
  // A plant's opening box must stand on full support with its base layer
  // clear: every block under its footprint on one cell height, dry, off the
  // ramps. A 2-block footprint on a whole metre, or any footprint over a
  // terrace step, straddles two heights and buries part of its base. Such a
  // plant moves to the nearest spot (half-metre steps, up to 3 m) that is flat
  // and clear of every other prop's footprint; otherwise it is dropped.
  {
    const plantAssets = new Set(world.scenery.filter((k) => k.species).flatMap((k) => k.assetIds));
    const sizes = new Map(catalog.assets.map((a) => [a.assetId, a.footprint]));
    // The two garden banks have a broad skirt of turf around a smaller living stem.
    // Only the roots need flat soil. Reserve the full art footprint when spacing props.
    const bankRoots = world.vegetation.species.find(sp => sp.slug === "flora.flower_bank")!.stages.find(st => st.stage === "mature")!;
    const blocksOf = (p: Placed, roots?: { width: number; depth: number }) => {
      // A stamp claims its template's footprint, as its old prop claimed the catalog's.
      const f = isStamp(p) ? stampFootprint(p) : roots ?? sizes.get(p.assetId);
      if (!f) throw new Error(`no catalogue footprint for ${isStamp(p) ? p.template : p.assetId}`);
      const [w, d] = p.rotation % 2 ? [f.depth, f.width] : [f.width, f.depth];
      const bx = Math.floor((p.x - ORIGIN.x) / blockMeters - w / 2 + 0.5);
      const bz = Math.floor((p.z - ORIGIN.z) / blockMeters - d / 2 + 0.5);
      const out: [number, number][] = [];
      for (let z = bz; z < bz + d; z++) for (let x = bx; x < bx + w; x++) out.push([x, z]);
      return out;
    };
    const cellOfBlock = (b: number) => Math.floor((b * blockMeters) / 1);
    const flat = (p: PropPlacement) => {
      const [px, pz] = [Math.floor(p.x - ORIGIN.x), Math.floor(p.z - ORIGIN.z)];
      if (!inside(px, pz)) return false;
      const h = get(px, pz);
      if (h < 1) return false;
      return blocksOf(p, p.assetId === "prop.flower_bank" ? bankRoots : undefined).every(([bx, bz]) => {
        const [x, z] = [cellOfBlock(bx), cellOfBlock(bz)];
        return inside(x, z) && get(x, z) === h && poolOf[idx(x, z)]! < 0 && !rampAt.has(idx(x, z));
      });
    };
    const taken = new Map<string, number>();
    const claim = (p: Placed, by: number) => blocksOf(p).forEach(([x, z]) => taken.set(`${x},${z}`, by));
    props.forEach((p, i) => claim(p, i));
    const offsets: [number, number][] = [];
    for (let dz = -6; dz <= 6; dz++) for (let dx = -6; dx <= 6; dx++) if (dx || dz) offsets.push([dx * 0.5, dz * 0.5]);
    offsets.sort((a, b) => Math.hypot(...a) - Math.hypot(...b) || a[1] - b[1] || a[0] - b[0]);
    const drop = new Set<number>();
    let moved = 0;
    props.forEach((p, i) => {
      if (isStamp(p) || !plantAssets.has(p.assetId) || flat(p)) return;
      blocksOf(p).forEach(([x, z]) => taken.get(`${x},${z}`) === i && taken.delete(`${x},${z}`));
      const to = offsets
        .map(([dx, dz]) => ({ ...p, x: p.x + dx, z: p.z + dz }))
        .find((q) => flat(q) && blocksOf(q).every(([x, z]) => !taken.has(`${x},${z}`)));
      if (!to) {
        drop.add(i);
        log.push(`founder dropped: ${p.assetId} at ${p.x},${p.z}`);
        return;
      }
      log.push(`founder moved: ${p.assetId} ${p.x},${p.z} → ${to.x},${to.z}`);
      p.x = to.x;
      p.z = to.z;
      claim(p, i);
      moved++;
    });
    for (const i of [...drop].sort((a, b) => b - a)) props.splice(i, 1);
    log.push(`founders settled: ${moved} moved, ${drop.size} dropped`);
  }

  // ---- Stamps ----
  // The cottage stands on the yard's plot, turned 0 so the door in its −Z wall faces spawn. The
  // ruins and rocks take their place in the placements above, so every clearance and claim holds;
  // each is seeded from its final pivot.
  const stamps: TerrainStamp[] = [{ template: "cottage", x: HOME.cottage[0], z: HOME.cottage[1], rotation: 0, seed: 0 }];
  for (const p of props) if (isStamp(p)) stamps.push({ ...p, seed: Math.floor(hash(Math.round(p.x * 16), Math.round(p.z * 16), 61) * 4294967296) });

  lastPlan = {
    lots: plans,
    spawn: HOME.spawn,
    oak: HOME.oak,
    berry: HOME.berry,
    carrot: carrotAt,
    pond: [(P.x0 + P.x1) / 2, (P.z0 + P.z1) / 2],
    pondBank: P.bank,
    heights: [...heights],
    plots: plotBoxes,
    log,
  };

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
    ponds: pools
      .filter((p) => p.cells.length > 0)
      .map((p) => ({ id: p.id, levelMeters: p.bank * 0.5 - 0.375, cells: [...p.cells].sort((a, b) => a - b) })),
    ramps,
    bridges: [],
    props: props.filter((p): p is PropPlacement => !isStamp(p)),
    stamps,
    scatterSeed: 20261207,
  };
}

/** Hand-placed perennials: the home parkland, the orchard, the heath, the east oaks, reeds. */
function hand(get: (x: number, z: number) => number, surf: (x: number, z: number) => number): PropPlacement[] {
  const out: PropPlacement[] = [];
  const add = (assetId: string, x: number, z: number, rotation = 0) => out.push({ assetId, x, z, rotation });
  // Home parkland: round trees and young pines west and south of the yard, two oaks.
  for (const [x, z] of [
    [-23.5, 3.5],
    [-25.5, 9.5],
    [-23.5, 17.5],
    [-14.5, 24.5],
    [-20.5, 26.5],
  ] as [number, number][])
    add("flora.pine.small", x, z, Math.floor(hash(x, z, 3) * 4));
  for (const [x, z] of [
    [-27.5, 13.5],
    [-9.5, 27.5],
    [28.5, 20.5],
  ] as [number, number][])
    add("flora.tree.round", x, z, Math.floor(hash(x, z, 4) * 4));
  add("flora.oak_tree.large", 26, -12, 1);
  add("flora.oak_tree.large", -30, 24, 2);
  // An apple and a plum by the yard.
  add("flora.apple_tree", -24.5, 21.5, 1);
  add("flora.plum", -27.5, 18.5, 2);
  // Orchard rows: apples and plums alternating.
  for (let r = 0; r < 4; r++)
    for (let c = 0; c < 6; c++) {
      const wx = 29 + c * 4 + (r % 2) * 2;
      const wz = 19 + r * 4;
      if (ellipseD(wx, wz, 39, 25, 13, 9.5) < 1) add((r + c) % 2 ? "flora.plum" : "flora.apple_tree", wx, wz, (r + c) % 4);
    }
  // Apples and plums in the south-west wood's clearing.
  add("flora.apple_tree", -48.5, 34.5, 0);
  add("flora.plum", -45.5, 37.5, 3);
  add("flora.plum", -51.5, 37.5, 1);
  // Oaks on the east plateau.
  add("flora.oak_tree.large", 44, -14, 0);
  add("flora.oak_tree.large", 60, -20, 3);
  add("flora.oak_tree.large", 66, 18, 1);
  // The heath: berries and shrubs in loose drifts.
  for (let k = 0; k < 18; k++) {
    const a = (k / 18) * Math.PI * 2;
    const rr = 5 + 6 * hash(k, 7, 11);
    const x = Math.round(74 + Math.cos(a) * rr * 1.3) + 0.5;
    const z = Math.round(40 + Math.sin(a) * rr) + 0.5;
    add(k % 3 === 0 ? "flora.shrub" : "flora.berry_bush", x, z, k % 4);
  }
  // Berries at the wood edges.
  for (const [x, z] of [
    [-34.5, 30.5],
    [-38.5, 52.5],
    [-62.5, -4.5],
    [8.5, -34.5],
    [-28.5, -20.5],
  ] as [number, number][])
    add("flora.berry_bush", x, z, Math.floor(hash(x, z, 5) * 4));
  const soil = new Set(["grass", "meadow", "forest", "autumn", "glade", "marsh", "dirt", "clay", "path", "tilled", "peat", "loam"].map((n) => S[n as Surface]));
  return out.filter((p) => {
    const [x, z] = [Math.floor(p.x - ORIGIN.x), Math.floor(p.z - ORIGIN.z)];
    return get(x, z) >= 1 && soil.has(surf(x, z));
  });
}

/**
 * Landmarks at the SITES: ruins, resources, giant flora. Every multi-cell
 * footprint must sit on flat, dry, path-free ground (the build fails otherwise),
 * so a creature can walk around it. Footprints are centred on the pivot
 * (ADR 0003): odd sizes at a cell centre, even sizes on a cell corner. The
 * ruins and the sea stacks are stamps (plan 6), placed as their props were.
 */
function landmarks(
  get: (x: number, z: number) => number,
  surf: (x: number, z: number) => number,
  onPath: Uint8Array,
  rampAt: Set<number>,
): Placed[] {
  const out: Placed[] = [];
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
  const stamp = (template: Exclude<StampTemplate, "cottage">, wx: number, wz: number, rot: number, w: number, d: number) => {
    if (!fits(wx, wz, w, d, rot)) throw new Error(`landmark ${template} at ${wx},${wz}: footprint not flat, dry and clear`);
    out.push(stampAt(template, wx, wz, rot));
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
        const rot = (radialX ? 0 : 1) + (k === 7 ? 2 : 0);
        put("prop.standing_stone.fallen", ...near(wx, wz, 3, 1, rot, 2), rot, 3, 1);
        continue;
      }
      const rot = radialX ? 1 : 0;
      put("prop.standing_stone", ...near(wx, wz, 1, 1, rot, 1), rot);
    }
    stamp("stone_altar", ...near(c.x + 1, c.z - 0.5, 2, 1, 0, 2), 0, 2, 1);
  }
  // The lake islet: one stone, out of reach until someone builds a way across.
  put("prop.standing_stone", 57.5, -44.5, 1);
  // Watchtower on its pad, the collapsed side to the trail.
  {
    const p = PADS.find((q) => q.id === "watchtower")!;
    stamp("watchtower", p.x, p.z, 0, p.w, p.d);
  }
  // Ruin walls: the old enclosure below the tower, and lone stretches on the uplands.
  for (const [wx, wz, rot] of [
    [-58.5, -67.5, 1],
    [-45.5, -69.5, 1],
    [-53.5, -59.5, 0],
    [-14.5, -48.5, 0],
    [24.5, -70.5, 1],
    [-36.5, -40.5, 0],
  ] as [number, number, number][])
    stamp("ruin_wall", ...near(wx, wz, 3, 1, rot, 10), rot, 3, 1);
  // Giant mushrooms around the west glade, glowcaps between.
  {
    const g = at("mushroom_glade");
    for (const [dx, dz] of [
      [-4, -10],
      [3, -10],
      [-8, 9],
      [2, 9],
      [8, -4],
      [9, 6],
    ] as [number, number][])
      put("flora.giant_mushroom", ...near(g.x + dx, g.z + dz, 2, 2, 0, 3), (((dx + dz) % 4) + 4) % 4, 2, 2);
  }
  // Beehive tree in the heath.
  {
    const b = at("beehive_meadow");
    put("prop.beehive_tree", ...near(b.x + 2, b.z + 2, 2, 2, 0, 3), 0, 2, 2);
  }
  // Quarry: ore veins at the foot of the back and west walls.
  put("prop.ore_vein", ...near(QUARRY.x - 2, QUARRY.z - 3, 2, 2, 0, 4), 0, 2, 2);
  put("prop.ore_vein", ...near(QUARRY.x + 3, QUARRY.z - 3, 2, 2, 0, 4), 0, 2, 2);
  put("prop.ore_vein", ...near(QUARRY.x - 5, QUARRY.z, 2, 2, 1, 4), 1, 2, 2);
  put("prop.crystal_cluster", ...near(QUARRY.x + 5, QUARRY.z - 2, 1, 1, 0, 4), 3);
  put("prop.quarry_blocks", ...near(QUARRY.x + 3, QUARRY.z + 2, 2, 2, 0, 4), 0, 2, 2);
  put("prop.quarry_blocks", ...near(QUARRY.x - 3, QUARRY.z + 1, 2, 2, 1, 4), 1, 2, 2);
  // Cave mouth on its pad, facing the mountain trail; a crystal at the threshold.
  {
    const p = PADS.find((q) => q.id === "cave")!;
    put("prop.cave_mouth", p.x, p.z, 0, p.w, p.d);
    put("prop.crystal_cluster", -26.5, -61.5, 2);
  }
  // Clay bank: heaps dug back to a face.
  {
    const c = at("clay_pit");
    put("prop.clay_mound", ...near(c.x - 4, c.z, 2, 2, 0, 3), 0, 2, 2);
    put("prop.clay_mound", ...near(c.x + 4, c.z - 1, 2, 2, 0, 3), 3, 2, 2);
  }
  // The arch on the headland, its opening toward the sea stacks (east).
  stamp("ruined_arch", ...near(97, 67, 6, 2, 1, 4), 1, 6, 2);
  // The wreck on the cove beach, heeled toward the sea (+Z).
  {
    const w = PADS.find((q) => q.id === "wreck")!;
    put("prop.shipwreck", w.x, w.z, 0, w.w, w.d);
  }
  // Sea stacks in the shallows off the south-east headland (their feet go 1.5 m down).
  for (const [wx, wz, rot] of [
    [109.5, 63.5, 0],
    [115.5, 74.5, 1],
    [103.5, 82.5, 2],
  ] as [number, number, number][]) {
    if (!cells(wx, wz, 3, 3, rot).every(([x, z]) => get(x, z) < 0 && get(x, z) >= -3)) throw new Error(`sea stack at ${wx},${wz}: not in the shallows`);
    out.push(stampAt("sea_stack", wx, wz, rot));
  }
  // Driftwood on the beaches: sand or dune at the waterline, 14 m apart at least.
  {
    const spots: [number, number][] = [];
    for (let z = 4; z < D - 4; z++)
      for (let x = 4; x < W - 4; x++) {
        if (spots.length >= 16 || hash(x, z, 91) > 0.03) continue;
        const s = surf(x, z);
        if ((s !== S.sand && s !== S.dune) || get(x, z) < 1 || get(x, z) > 2) continue;
        if (!(get(x, z + 2) < 0 || get(x, z - 2) < 0 || get(x + 2, z) < 0 || get(x - 2, z) < 0)) continue;
        const wx = ORIGIN.x + x + 0.5;
        const wz = ORIGIN.z + z + 0.5;
        const rot = hash(x, z, 92) < 0.5 ? 0 : 1;
        if (spots.some(([a, b]) => Math.hypot(a - wx, b - wz) < 14) || !fits(wx, wz, 3, 1, rot)) continue;
        out.push({ assetId: "prop.driftwood", x: wx, z: wz, rotation: rot + 2 * Math.floor(hash(x, z, 93) * 2) });
        spots.push([wx, wz]);
      }
  }
  return out;
}

/**
 * Forests, shrubs and boulders by biome, never on plots, groves, paths or
 * landmark sites. A large boulder is a stamp (plan 6), a small one a prop.
 */
function forest(
  get: (x: number, z: number) => number,
  surf: (x: number, z: number) => number,
  onPath: Uint8Array,
  rampAt: Set<number>,
  marks: { x: number; z: number }[],
  noTree: Uint8Array,
  poolOf: Int16Array,
): Placed[] {
  const out: Placed[] = [];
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
  const place = (what: string | Placed, wx: number, wz: number, rot: number, r: number) => {
    out.push(typeof what === "string" ? { assetId: what, x: wx, z: wz, rotation: rot } : what);
    const k = key(Math.floor(wx / 4), Math.floor(wz / 4));
    const list = bucket.get(k) ?? [];
    list.push([wx, wz, r]);
    bucket.set(k, list);
  };
  const near = (x: number, z: number, m: Uint8Array | Int16Array, r: number, v = 1) => {
    for (let dz = -r; dz <= r; dz++) for (let dx = -r; dx <= r; dx++) if (m[(z + dz) * W + x + dx]! >= v) return true;
    return false;
  };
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
  const wet = new Int16Array(poolOf.length);
  for (let i = 0; i < poolOf.length; i++) wet[i] = poolOf[i]! >= 0 ? 1 : 0;

  for (let z = 2; z < D - 2; z++)
    for (let x = 2; x < W - 2; x++) {
      const i = z * W + x;
      if (rampAt.has(i) || noTree[i]) continue;
      const wx = ORIGIN.x + x + 0.5 + (hash(x, z, 41) - 0.5) * 0.5;
      const wz = ORIGIN.z + z + 0.5 + (hash(x, z, 42) - 0.5) * 0.5;
      const h = get(x, z);
      const s = surf(x, z);
      if (h < 2 || onSite(wx, wz) || near(x, z, onPath, 1)) continue;
      const rot = Math.floor(hash(x, z, 43) * 4);
      const roll = hash(x, z, 44);
      const kind = hash(x, z, 46);
      const grove = noise(wx * 0.07, wz * 0.07, 31);
      // Reeds: shrubs on the banks of the brook, the creek and the pond.
      if (near(x, z, wet, 1) && (s === S.grass || s === S.meadow || s === S.marsh || s === S.dirt)) {
        if (roll < 0.12 && clear(wx, wz, 1.4)) place("flora.shrub", wx, wz, rot, 1.2);
        continue;
      }
      if (s === S.stone || s === S.rock) {
        if (roll < 0.035 && clear(wx, wz, 2.4)) place(kind < 0.5 ? stampAt("boulder", wx, wz, rot) : "prop.boulder_small", wx, wz, rot, 1.6);
        continue;
      }
      if (s === S.forest) {
        const density = grove > 0.38 ? 0.38 : 0.1;
        if (roll < density && flat(x, z) && clear(wx, wz, 2.3)) {
          place(pick(PINES, kind), wx, wz, rot, 2.3);
          continue;
        }
        if (roll > 0.97 && clear(wx, wz, 1.5)) place(kind < 0.6 ? "flora.shrub" : "prop.boulder_small", wx, wz, rot, 1.2);
        continue;
      }
      if (s === S.autumn) {
        const density = grove > 0.4 ? 0.27 : 0.07;
        if (roll < density && flat(x, z) && clear(wx, wz, 2.4)) {
          place(pick(BIRCH, kind), wx, wz, rot, 2.4);
          continue;
        }
        if (roll > 0.975 && clear(wx, wz, 1.4)) place(kind < 0.5 ? "flora.shrub" : "flora.berry_bush", wx, wz, rot, 1.2);
        continue;
      }
      if (s === S.grass || s === S.meadow) {
        const density = s === S.meadow ? 0.006 : grove > 0.6 ? 0.3 : grove > 0.48 ? 0.1 : 0.016;
        if (roll < density && flat(x, z) && clear(wx, wz, 2.6)) {
          place(h >= 13 ? pick(PINES, kind) : pick(BROAD, kind), wx, wz, rot, 2.6);
          continue;
        }
        if (roll > 0.985 && clear(wx, wz, 1.6)) place(hash(x, z, 47) < 0.75 ? "flora.shrub" : "prop.boulder_small", wx, wz, rot, 1.2);
        continue;
      }
      if (s === S.marsh && roll > 0.9 && clear(wx, wz, 1.4)) place("flora.shrub", wx, wz, rot, 1.2);
    }
  return out;
}

export default { build } satisfies TerrainSource;
