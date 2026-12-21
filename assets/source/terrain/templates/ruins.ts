// Ruins (plan 6): the ruin wall, the watchtower, the ruined arch and the stone altar as block templates,
// so the creature can salvage, dig and climb them. Each keeps its old prop's frame, footprint and height,
// so the terrain source's placements and rotations carry over unchanged.
//
// Style, from the voxel-look study (BRIEF.md, analysis/style-guide.md, analysis/genesis-tuning.md):
// - whole blocks at one voxel per block, never smoothed: edges and broken tops step a block at a time;
// - the building grammar: wall panels broken by corner posts, with horizontal stone bands (courses)
//   repeating every few blocks;
// - few materials, one role each: stone_wall is the dominant mass, cut_stone the dressing (footing,
//   corner posts, courses, lintels, the arch ring, the altar's table), cobble the small accent (rubble
//   and fallen blocks);
// - the seed shapes only the silhouette and the rubble; materials follow the structure, with no
//   per-cell noise.
import { rng } from "../../../../apps/web/src/scene/voxel/grid.ts";
import { draft, finish, type BlockTemplate } from "./template.ts";

type Size = BlockTemplate["size"];

// Footprints and heights of the props these templates replace, from the asset catalog
// (assets/runtime/manifest.json) as it stood on 21 December 2026, before plan 6 deleted the props:
// the footprint is the catalog's, the height ceil(boundsMeters.max.y / 0.5 m).

/** prop.ruin_wall: footprint 6 × 2, bounds max y 1.625 m. */
export const RUIN_WALL: Readonly<Size> = { w: 6, h: 4, d: 2 };
/** prop.watchtower_ruin: footprint 10 × 10, bounds max y 7 m. */
export const WATCHTOWER: Readonly<Size> = { w: 10, h: 14, d: 10 };
/** prop.ruined_arch: footprint 12 × 4, bounds max y 4.625 m. */
export const RUINED_ARCH: Readonly<Size> = { w: 12, h: 10, d: 4 };
/** prop.stone_altar: footprint 4 × 2, bounds max y 0.9375 m. */
export const STONE_ALTAR: Readonly<Size> = { w: 4, h: 2, d: 2 };

/** The seed's stream for one kind of ruin; the salt keeps two kinds built from one seed apart. */
const stream = (seed: number, salt: number) => rng((seed ^ salt) >>> 0);

type Col = readonly [number, number];

/**
 * Broken tops over a set of masonry columns: the highest profile at or under `wish` in which any two
 * columns differ by at most their grid distance, so neighbours step by at most one block. `need` raises
 * it where a part must stand; it is first spread to the same one-block slope, so the result never drops
 * below it.
 */
function brokenTops(cols: Col[], wish: number[], need: number[]): number[] {
  const dist = (a: Col, b: Col) => Math.abs(a[0] - b[0]) + Math.abs(a[1] - b[1]);
  const floor = cols.map(a => Math.max(...cols.map((b, j) => need[j]! - dist(a, b))));
  const raised = cols.map((_, i) => Math.max(wish[i]!, floor[i]!));
  return cols.map(a => Math.min(...cols.map((b, j) => raised[j]! + dist(a, b))));
}

/**
 * A short broken stretch of field wall: one block thick on the back row, on a cut-stone footing between
 * cut-stone end posts. Its top is high at one end with a notch toward the other, and the blocks that fell
 * from the notch lie on the front row.
 */
export function ruinWall(seed: number): BlockTemplate {
  const r = stream(seed, 5201);
  const { w, h } = RUIN_WALL;
  const t = draft(RUIN_WALL);
  const cols = Array.from({ length: w }, (_, x): Col => [x, 0]);
  const high = r() < 0.5 ? 0 : w - 1;
  const notch = high === 0 ? 3 + Math.floor(r() * 2) : w - 4 - Math.floor(r() * 2);
  const wish = cols.map(([x]) => (x === high ? h : x === notch ? 1 + Math.floor(r() * 2) : h - (r() < 0.4 ? 1 : 0)));
  const tops = brokenTops(cols, wish, cols.map(() => 1)); // every column keeps its footing
  for (const [i, [x, z]] of cols.entries())
    for (let y = 0; y < tops[i]!; y++) t.set(x, y, z, y === 0 || x === 0 || x === w - 1 ? "cut_stone" : "stone_wall");
  // Fallen blocks at the foot of the notch.
  const fallen = [notch - 1, notch, notch + 1].filter(x => x >= 0 && x < w && r() < 0.6);
  for (const x of fallen.length > 0 ? fallen : [notch]) t.set(x, 0, 1, "cobble");
  return finish("ruin_wall", t);
}

/**
 * A ruined watchtower: walls one block thick on the ring x, z ∈ [1, 8], whose courses break away in a
 * diagonal from the full height at the north-west corner (−x, −z) down to a stub at the south-east,
 * where rubble has spilled inside and out. A doorway in the east wall drains the floor, an arrow slit
 * pierces the north wall and one the west. The ring stands one block in from the footprint's edge, so a
 * ladder against any outer face stands inside the footprint.
 *
 * The climb is the way up: every wall top is at least three blocks high and the rubble lies one block
 * deep, so no step of one block leads from the ground onto the walls. A ladder line on the outer face of
 * the top, the corner and its neighbour on the north wall, reaches it from the ground.
 */
export function watchtower(seed: number): BlockTemplate {
  const r = stream(seed, 7301);
  const { h } = WATCHTOWER;
  const t = draft(WATCHTOWER);
  const [A, B] = [1, 8];
  const LOW = 3;
  const door = { x: B, z0: 4, z1: 5, height: 4 }; // the creature's two-block footprint, four clear blocks
  const slits = [
    { x: 5, z: A, y0: 6 },
    { x: A, z: 5, y0: 6 },
  ];
  const cols: Col[] = [];
  for (let z = A; z <= B; z++) for (let x = A; x <= B; x++) if (x === A || x === B || z === A || z === B) cols.push([x, z]);

  // The break line: down about three blocks in five eastward and seven in ten southward, with notches
  // and now and then a standing tooth.
  const wish = cols.map(([x, z]) => {
    const notch = [-1, 0, 0, 1, 1, 2][Math.floor(r() * 6)]!;
    return Math.max(LOW, Math.min(h, h - Math.round(0.6 * (x - A) + 0.7 * (z - A)) - notch));
  });
  const need = cols.map(([x, z]) => {
    if (z === A && x <= A + 1) return h; // the top
    if (x === door.x && z >= door.z0 && z <= door.z1) return door.height + 1; // a lintel over the doorway
    const slit = slits.find(s => s.x === x && s.z === z);
    if (slit) return slit.y0 + 3; // a block over the slit
    return LOW;
  });
  const tops = brokenTops(cols, wish, need);

  const corner = (x: number, z: number) => (x === A || x === B) && (z === A || z === B);
  for (const [i, [x, z]] of cols.entries())
    for (let y = 0; y < tops[i]!; y++) t.set(x, y, z, corner(x, z) || y % 4 === 0 ? "cut_stone" : "stone_wall");
  for (let z = door.z0; z <= door.z1; z++) for (let y = 0; y < door.height; y++) t.set(door.x, y, z, undefined);
  for (const s of slits) for (let y = s.y0; y < s.y0 + 2; y++) t.set(s.x, y, s.z, undefined);

  // Rubble, one block deep: inside along the south wall, and outside the collapsed south-east corner,
  // clear of the doorway.
  for (let x = A + 1; x < B; x++) if (r() < 0.5) t.set(x, 0, B - 1, "cobble");
  for (let x = A + 2; x <= B + 1; x++) if (r() < 0.5) t.set(x, 0, B + 1, "cobble");
  for (let z = B - 1; z <= B; z++) if (r() < 0.5) t.set(B + 1, 0, z, "cobble");
  return finish("watchtower", t);
}

/**
 * A free-standing ruined arch: two pillars three blocks wide and two deep (z 1–2) on a four-block opening
 * (x 4–7), the passage running along z. A stepped round arch springs from an impost course, its ring two
 * cut-stone blocks thick, with six clear blocks under its ends and seven under its crown. The top is
 * highest over the west pillar and the arch and steps down over the cracked east pillar, with fallen
 * fragments at its foot; the front and back rows (z 0 and 3) hold only fragments.
 */
export function ruinedArch(seed: number): BlockTemplate {
  const r = stream(seed, 6201);
  const { w, h } = RUINED_ARCH;
  const t = draft(RUINED_ARCH);
  const SOFFIT = [6, 7, 7, 6]; // the lowest ring block over x 4–7
  const IMPOST = 5;
  const open = (x: number) => x >= 4 && x <= 7;
  const cols: Col[] = [];
  for (let z = 1; z <= 2; z++) for (let x = 1; x <= 10; x++) cols.push([x, z]);

  // Stepped outer edges, the west side and the arch high, the east pillar lower; one column reaches the
  // full height. Indexed by x; x 0 holds no masonry.
  const PROFILE = [0, 8, 9, 10, 10, 10, 9, 9, 8, 7, 6];
  const row = PROFILE.map(top => top - (r() < 0.4 ? 1 : 0));
  row[2 + Math.floor(r() * 4)] = h;
  const wish = cols.map(([x, z]) => row[x]! - (z === 1 && r() < 0.3 ? 1 : 0));
  const need = cols.map(([x]) => (open(x) ? SOFFIT[x - 4]! + 2 : x === 3 || x === 8 ? IMPOST + 3 : 1));
  const tops = brokenTops(cols, wish, need);

  for (const [i, [x, z]] of cols.entries()) {
    const springer = x === 3 || x === 8;
    for (let y = open(x) ? SOFFIT[x - 4]! : 0; y < tops[i]!; y++) {
      // The ring: two blocks over the soffit, starting on the pillars' inner columns just over the impost.
      const ring = open(x) ? y < SOFFIT[x - 4]! + 2 : springer && y > IMPOST && y <= IMPOST + 2;
      const course = !open(x) && (y === 0 || y === IMPOST);
      t.set(x, y, z, ring || course ? "cut_stone" : "stone_wall");
    }
  }
  // The crack in the east pillar's front face.
  t.set(9, 2 + Math.floor(r() * 3), 1, undefined);
  // Fragments at the east pillar's foot, and now and then one at the west pillar's.
  const east: Col[] = [[w - 1, 0], [w - 1, 1], [w - 1, 2], [w - 1, 3], [8, 0], [9, 0], [10, 0], [8, 3], [9, 3], [10, 3]];
  const fallen = east.filter(() => r() < 0.35);
  for (const [x, z] of fallen.length > 0 ? fallen : [east[1]!]) t.set(x, 0, z, "cobble");
  for (const z of [1, 2]) if (r() < 0.15) t.set(0, 0, z, "cobble");
  return finish("ruined_arch", t);
}

/**
 * A table dolmen: two stone-wall uprights at the ends under a cut-stone capstone over the whole footprint,
 * leaving a two-block gap under the table. Often a corner of the capstone has broken away.
 */
export function stoneAltar(seed: number): BlockTemplate {
  const r = stream(seed, 5301);
  const { w, d } = STONE_ALTAR;
  const t = draft(STONE_ALTAR);
  for (let z = 0; z < d; z++) {
    for (const x of [0, w - 1]) t.set(x, 0, z, "stone_wall");
    for (let x = 0; x < w; x++) t.set(x, 1, z, "cut_stone");
  }
  const chip = Math.floor(r() * 6); // 0–3 a corner, 4–5 whole
  if (chip < 4) t.set(chip & 1 ? w - 1 : 0, 1, chip >> 1, undefined);
  return finish("stone_altar", t);
}
