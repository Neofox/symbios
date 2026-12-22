// Converts today's heightfield island into the starting block world of ADR 0012: 0.5 m blocks,
// water bodies at flat levels with falls between them, and wet cells. build-assets.ts exports the
// result as assets/runtime/world/island.blocks.json.gz.
//
// Pure: the same terrain, rules and scenery ledger always give a deep-equal, byte-equal BlockWorld. Every loop runs
// in ascending index order; nothing depends on Map or Set insertion order of computed keys.
import {
  CHUNK_SIZE,
  WET_BYTES,
  baseMm,
  chunkFingerprint,
  encodeRuns,
  encodeWet,
  levelOf,
  worldFingerprint,
  type BlockChunk,
  type BlockVolumeSpec,
  type Entity,
  type WorldManifest,
  type BlockWorld,
  type StaticProp,
  type WaterBody,
  type WaterFall,
} from "@symbios/contracts";
import { stampCells, type Stamp } from "../../../../../assets/source/terrain/templates/template.ts";
import { openingPlants } from "./plant-founders.ts";
import { RAMP_DELTA, SURFACES, type Surface, type TerrainData } from "./island-authoring.ts";
import { stampBox } from "./island-stamps.ts";
import { assignSceneryIds, type SceneryLedger } from "./scenery-ids.ts";

/** The block material of each terrain surface; the column's top block. */
export const SURFACE_MATERIAL: Record<Surface, string> = {
  grass: "grass",
  meadow: "meadow_grass",
  forest: "forest_floor",
  autumn: "autumn_floor",
  glade: "glade_moss",
  marsh: "marsh",
  dirt: "dirt",
  path: "path",
  tilled: "tilled_soil",
  pond_bed: "pond_bed",
  sand: "sand",
  dune: "dune_sand",
  clay: "clay",
  stone: "stone",
  rock: "rock",
  peat: "peat",
  loam: "loam",
  gravel: "gravel",
};

/** The sea: an infinite body whose surface sits inside block 16, 0.0 to 0.5 m. */
export const SEA_LEVEL_MM = 375;

const SPRING_INFLOW_LITERS_PER_TICK = 40;
const MAX_FALLS = 256;
const SUBSOIL_BLOCKS = 3;
const BODY_ID = /^wb_[a-z0-9_]{1,40}$/;

// Under the top block: three blocks of `under`, then `base` down to layer 1, then bedrock.
const SUBSOIL: Record<Surface, { under: string; base: string }> = {
  grass: { under: "dirt", base: "stone" },
  meadow: { under: "dirt", base: "stone" },
  forest: { under: "dirt", base: "stone" },
  autumn: { under: "dirt", base: "stone" },
  glade: { under: "dirt", base: "stone" },
  marsh: { under: "dirt", base: "stone" },
  dirt: { under: "dirt", base: "stone" },
  path: { under: "dirt", base: "stone" },
  tilled: { under: "dirt", base: "stone" },
  pond_bed: { under: "dirt", base: "stone" },
  sand: { under: "sand", base: "stone" },
  dune: { under: "sand", base: "stone" },
  clay: { under: "clay", base: "stone" },
  stone: { under: "stone", base: "stone" },
  rock: { under: "rock", base: "rock" },
  peat: { under: "dirt", base: "stone" },
  loam: { under: "dirt", base: "stone" },
  gravel: { under: "gravel", base: "stone" },
};

const NEIGHBOURS = [[-1, 0], [1, 0], [0, -1], [0, 1]] as const;
const STEPS = [[-1, 0, 0], [1, 0, 0], [0, -1, 0], [0, 1, 0], [0, 0, -1], [0, 0, 1]] as const;

// Byte-wise order of UTF-8, as ADR 0012 sorts ids.
const utf8 = new TextEncoder();
function compareBytes(a: string, b: string): number {
  const x = utf8.encode(a);
  const y = utf8.encode(b);
  const n = Math.min(x.length, y.length);
  for (let i = 0; i < n; i++) if (x[i] !== y[i]) return x[i]! - y[i]!;
  return x.length - y.length;
}

export interface Body {
  id: string;
  levelMm: number;
}

export interface Group {
  id: string;
  kind: WaterBody["kind"];
  levelMm: number;
  /** Σ of water depth in millimetres over the group's water blocks. */
  depthMm: number;
  /** Every fall found, with the volume cell index of `at`; sorted and deduplicated at the end. */
  falls: (WaterFall & { cell: number })[];
  /** The smallest volume cell index x + X·(z + Z·y) of the group's water blocks. */
  anchor: number;
  /** The number of the group's water blocks. */
  cells: number;
  /** The group's water blocks per layer y. */
  layers: Int32Array;
}

/**
 * The block volume under construction. buildColumns creates it; the later phases read it, and
 * write blocks and wet bits into it.
 */
export interface IslandBuild {
  volume: BlockVolumeSpec;
  X: number;
  Y: number;
  Z: number;
  /** World y of the bottom face of block layer y, in millimetres. */
  bottomMm: (y: number) => number;
  /** The rules' material slugs; a block holds its material's index. */
  slugs: string[];
  WATER: number;
  /** By material index: neither air nor fluid. */
  solid: boolean[];
  /** By material index: wettable. */
  wettable: boolean[];
  /** By material index: in the ground category, which geology layers and hosts veins in. */
  ground: boolean[];
  /** Block values and wet bits by chunk index; null until the chunk gets a block or a wet bit. */
  values: (Uint16Array | null)[];
  wetBits: (Uint8Array | null)[];
  chunkOf: (x: number, y: number, z: number) => number;
  cellOf: (x: number, y: number, z: number) => number;
  inVolume: (x: number, y: number, z: number) => boolean;
  get: (x: number, y: number, z: number) => number;
  set: (x: number, y: number, z: number, m: number) => void;
  /** The sea, then one body per pond, before merging. */
  bodies: Body[];
  /** The body index of the spring, or -1. */
  spring: number;
  /** By block column x + X·z: the highest ground block. */
  top: Int16Array;
  /** By block column: the highest water block, or -1. */
  waterTop: Int16Array;
  /** By block column: the body index before merging, or -1. */
  bodyOf: Int16Array;
  /** By block column: the bridge plank block, or -1. */
  plankTop: Int16Array;
}

/** The groups of bodies that touch at the same level. */
export interface Merged {
  /** Indexed by root body index, the group's smallest body index; undefined for any other index. */
  groups: (Group | undefined)[];
  /** The group of a body index. */
  group: (body: number) => Group;
}

const AIR = 0;

/**
 * Converts the island heightfield to its starting block world of the given world, at event cursor
 * 0 and revision 0. The phases below run in this order and share one IslandBuild.
 *
 * The props take their scenery ids from `ledger` (scenery-ids.ts). `stamps` (island-stamps.ts) are
 * block templates written into the ground before the water is measured.
 */
export function convertIsland(
  t: TerrainData, manifest: WorldManifest, entities: Entity[], ledger: SceneryLedger, stamps: Stamp[], stamped?: (writes: StampWrites[]) => void,
): BlockWorld {
  const island = buildColumns(t, manifest);
  const writes = stampTemplates(island, stamps);
  stamped?.(writes);
  const merged = mergeBodies(island);
  const water = fallsAndVolumes(island, merged);
  settleAtRest(island, merged, water);
  floodRegions(island, merged);
  markWet(island);
  const { chunks, fingerprints } = encodeChunks(island);
  const props = emitProps(t, island, ledger);
  const plants = openingPlants(manifest, props, entities);
  const v = island.volume;
  return {
    format: 3, plants,
    worldId: manifest.worldId,
    eventCursor: 0,
    volume: {
      origin: { x: v.origin.x, y: v.origin.y, z: v.origin.z },
      blockMeters: v.blockMeters,
      size: { x: island.X, y: island.Y, z: island.Z },
      chunkSize: v.chunkSize,
    },
    materials: island.slugs,
    chunks,
    water,
    props,
    scatterSeed: t.scatterSeed,
    fingerprint: worldFingerprint(fingerprints, water, props, plants),
  };
}

/**
 * Checks that the terrain covers the volume, then lays every column: bedrock, the base, three
 * subsoil blocks and the surface block, the water of its body (the sea, a pond or none) up to the
 * body's level, and a bridge plank.
 */
export function buildColumns(t: TerrainData, manifest: WorldManifest): IslandBuild {
  const rules = manifest.blocks;
  const v = rules.volume;
  const X = v.size.x, Y = v.size.y, Z = v.size.z;
  const bm = v.blockMeters;
  const perCell = t.cellSizeMeters / bm;
  if (v.chunkSize !== CHUNK_SIZE) throw new Error(`island blocks: chunkSize ${v.chunkSize}, the codec fixes ${CHUNK_SIZE}`);
  if (!Number.isInteger(perCell) || t.gridWidth * perCell !== X || t.gridDepth * perCell !== Z || t.origin.x !== v.origin.x || t.origin.z !== v.origin.z) {
    throw new Error("island blocks: the terrain grid must cover the block volume's x and z exactly");
  }
  const originMm = Math.round(v.origin.y * 1000);
  const blockMm = Math.round(bm * 1000);
  const bottomMm = (y: number) => originMm + y * blockMm;
  /** The block whose top face is at world y `m` metres. */
  const blockUnder = (m: number, what: string) => {
    const k = (m - v.origin.y) / bm;
    if (!Number.isInteger(k) || k < 1 || k > Y) throw new Error(`island blocks: ${what} at ${m} m is not a block face inside the volume`);
    return k - 1;
  };

  // ---- materials ----
  const slugs = rules.materials.map((m) => m.slug);
  const material = (slug: string) => {
    const i = slugs.indexOf(slug);
    if (i < 0) throw new Error(`island blocks: material "${slug}" is not in the rules`);
    return i;
  };
  if (rules.materials[0]?.category !== "air") throw new Error("island blocks: material 0 must be air");
  const WATER = material("water");
  const BEDROCK = material("bedrock");
  const PLANK = material("plank");
  const solid = rules.materials.map((m) => m.category !== "air" && m.category !== "fluid");
  const wettable = rules.materials.map((m) => m.wettable);
  const ground = rules.materials.map((m) => m.category === "ground");
  const layers = SURFACES.map((s) => ({ top: material(SURFACE_MATERIAL[s]), under: material(SUBSOIL[s].under), base: material(SUBSOIL[s].base) }));

  // ---- chunks ----
  const CX = X / CHUNK_SIZE, CY = Y / CHUNK_SIZE, CZ = Z / CHUNK_SIZE;
  const chunkCount = CX * CY * CZ;
  const values: (Uint16Array | null)[] = new Array<Uint16Array | null>(chunkCount).fill(null);
  const wetBits: (Uint8Array | null)[] = new Array<Uint8Array | null>(chunkCount).fill(null);
  const chunkOf = (x: number, y: number, z: number) => (x >> 4) + CX * ((z >> 4) + CZ * (y >> 4));
  const cellOf = (x: number, y: number, z: number) => (x & 15) + CHUNK_SIZE * ((z & 15) + CHUNK_SIZE * (y & 15));
  const inVolume = (x: number, y: number, z: number) => x >= 0 && y >= 0 && z >= 0 && x < X && y < Y && z < Z;
  const get = (x: number, y: number, z: number) => values[chunkOf(x, y, z)]?.[cellOf(x, y, z)] ?? AIR;
  const set = (x: number, y: number, z: number, m: number) => {
    const c = chunkOf(x, y, z);
    (values[c] ??= new Uint16Array(4096))[cellOf(x, y, z)] = m;
  };

  // ---- bodies: the sea, then one per pond ----
  const bodies: Body[] = [{ id: "wb_sea", levelMm: SEA_LEVEL_MM }];
  const W = t.gridWidth, D = t.gridDepth;
  const pondOf = new Int16Array(W * D).fill(-1);
  let spring = -1;
  t.ponds.forEach((p, i) => {
    const id = `wb_${p.id}`;
    const levelMm = p.levelMeters * 1000;
    if (!BODY_ID.test(id)) throw new Error(`island blocks: pond "${p.id}" gives body id "${id}", which is not a valid body id`);
    if (bodies.some((b) => b.id === id)) throw new Error(`island blocks: duplicate body id "${id}"`);
    if (!Number.isInteger(levelMm)) throw new Error(`island blocks: ${id} level ${p.levelMeters} m is not a whole number of millimetres`);
    bodies.push({ id, levelMm });
    for (const c of p.cells) {
      if (c < 0 || c >= W * D) throw new Error(`island blocks: ${id} cell ${c} is outside the grid`);
      if (pondOf[c] !== -1) throw new Error(`island blocks: cell ${c} belongs to two ponds`);
      pondOf[c] = i + 1;
    }
    // The highest river body is the spring that feeds the river.
    if (p.id.startsWith("river_") && (spring < 0 || levelMm > bodies[spring]!.levelMm)) spring = i + 1;
  });
  for (const b of bodies) {
    if ((b.levelMm - originMm) % blockMm === 0) throw new Error(`island blocks: ${b.id} level ${b.levelMm} mm lies on a block boundary`);
  }
  const levelTop = bodies.map((b) => Math.floor((b.levelMm - originMm) / blockMm));

  // ---- bridge decks ----
  const deckCell = new Uint8Array(W * D);
  const plankAt = new Int16Array(W * D).fill(-1);
  for (const b of t.bridges) {
    const [dx, dz] = RAMP_DELTA[b.dir];
    const plank = blockUnder(t.origin.y + b.deck * t.heightStepMeters, `bridge ${b.x},${b.z} deck`) + 1;
    for (let i = 0; i < b.length; i++) {
      const x = b.x + dx * i, z = b.z + dz * i;
      if (x < 0 || z < 0 || x >= W || z >= D) throw new Error(`island blocks: bridge ${b.x},${b.z} leaves the grid`);
      const c = z * W + x;
      deckCell[c] = 1;
      plankAt[c] = plank;
    }
  }

  // ---- columns: ground, water and planks ----
  const N = X * Z;
  const top = new Int16Array(N); // highest ground block
  const waterTop = new Int16Array(N).fill(-1); // highest water block, or -1
  const bodyOf = new Int16Array(N).fill(-1); // body index before merging, or -1
  const plankTop = new Int16Array(N).fill(-1);
  for (let cz = 0; cz < D; cz++) {
    for (let cx = 0; cx < W; cx++) {
      const c = cz * W + cx;
      const h = t.origin.y + t.heights[c]! * t.heightStepMeters;
      const ground = blockUnder(h, `ground of cell ${cx},${cz}`);
      if (ground < 1) throw new Error(`island blocks: ground of cell ${cx},${cz} at ${h} m leaves no block above bedrock`);
      const surface = t.surface[c]!;
      const layer = layers[surface];
      if (!layer) throw new Error(`island blocks: cell ${cx},${cz} has unknown surface ${surface}`);
      const body = pondOf[c]! >= 0 ? pondOf[c]! : h * 1000 < SEA_LEVEL_MM ? 0 : -1;
      const water = body < 0 ? -1 : levelTop[body]!;
      if (body >= 0 && water <= ground) throw new Error(`island blocks: ${bodies[body]!.id} cell ${cx},${cz} has its ground at ${h} m, not under its water`);
      if (water >= Y) throw new Error(`island blocks: ${bodies[body]!.id} rises above the volume`);
      const plank = plankAt[c]!;
      if (deckCell[c] && (plank <= Math.max(ground, water) || plank >= Y)) {
        throw new Error(`island blocks: bridge deck at ${cx},${cz} does not clear the ground and water below it`);
      }
      for (let sz = 0; sz < perCell; sz++) {
        for (let sx = 0; sx < perCell; sx++) {
          const x = cx * perCell + sx, z = cz * perCell + sz;
          const col = x + X * z;
          top[col] = ground;
          set(x, 0, z, BEDROCK);
          for (let y = 1; y <= ground; y++) set(x, y, z, y === ground ? layer.top : y >= ground - SUBSOIL_BLOCKS ? layer.under : layer.base);
          if (body >= 0) {
            bodyOf[col] = body;
            waterTop[col] = water;
            for (let y = ground + 1; y <= water; y++) set(x, y, z, WATER);
          }
          if (deckCell[c]) {
            plankTop[col] = plank;
            set(x, plank, z, PLANK);
          }
        }
      }
    }
  }

  return {
    volume: v, X, Y, Z, bottomMm, slugs, WATER, solid, wettable, ground, values, wetBits,
    chunkOf, cellOf, inVolume, get, set, bodies, spring, top, waterTop, bodyOf, plankTop,
  };
}

/** What the stamp phase reads and writes of an IslandBuild. */
export type StampTarget = Pick<IslandBuild, "X" | "slugs" | "WATER" | "solid" | "ground" | "inVolume" | "get" | "set" | "top" | "waterTop" | "bodyOf" | "plankTop">;

/** A block a stamp would write: a template cell or a foundation block under one. */
export interface StampWrite {
  x: number;
  y: number;
  z: number;
  material: string;
}

/** One stamp's blocks: those it wrote, and those the cover rule left out (stampTemplates). */
export interface StampWrites {
  kept: StampWrite[];
  left: StampWrite[];
}

/**
 * Writes each stamp's cells into the columns, and its foundation under every column that holds a cell
 * of the template's base layer, from the ground up to that layer, so nothing floats where the ground
 * falls away. Cells overwrite the ground they meet; nothing is written into an opening above the base
 * layer. A stamp in a body's water displaces it from the bottom up: the column's ground top rises to
 * the stamped run, and a column filled to its water's top leaves the body.
 *
 * A stamp never covers the open face of a ground block outside its columns (stampBox): a block that
 * would fill an open cell beside such a ground block is left out, with every block the stamp would
 * write above it in its column, so nothing stands on the gap. Geology (geology.ts) classifies each
 * ground block it may host a vein in as exposed or buried by its open faces, and picks veins across
 * the whole island from those lists, so covering one face outside a stamp would move veins everywhere.
 * The rule reads the volume before any stamp, so the result does not depend on the stamps' order.
 *
 * Refuses two stamps over the same columns, a stamp on a bridge, a cell outside the volume, an unknown
 * material, and water left under a stamped block. Returns, by stamp, the blocks it wrote and those the
 * rule left out.
 */
export function stampTemplates(island: StampTarget, stamps: Stamp[]): StampWrites[] {
  const { X, slugs, WATER, solid, ground, inVolume, get, set, top, waterTop, bodyOf, plankTop } = island;
  const boxes = stamps.map(stampBox);
  boxes.forEach((a, i) => {
    boxes.forEach((b, j) => {
      if (j <= i || a.max.x < b.min.x || b.max.x < a.min.x || a.max.z < b.min.z || b.max.z < a.min.z) return;
      throw new Error(`island blocks: stamps ${stamps[i]!.template.id} at ${a.min.x},${a.min.z} and ${stamps[j]!.template.id} at ${b.min.x},${b.min.z} share columns`);
    });
  });
  const material = (slug: string, what: string) => {
    const i = slugs.indexOf(slug);
    if (i < 0) throw new Error(`island blocks: ${what} material "${slug}" is not in the rules`);
    return i;
  };

  // ---- what each stamp writes, and what the rule leaves out, on the volume before any stamp ----
  const plans = stamps.map((s, i) => {
    const what = `stamp ${s.template.id} at ${s.anchor.x},${s.anchor.y},${s.anchor.z}`;
    const box = boxes[i]!;
    const cells = stampCells(s);
    const writes: StampWrite[] = [];
    for (const c of cells) {
      if (!inVolume(c.x, c.y, c.z)) throw new Error(`island blocks: ${what} cell ${c.x},${c.y},${c.z} is outside the volume`);
      if (plankTop[c.x + X * c.z]! >= 0) throw new Error(`island blocks: ${what} stands on a bridge at ${c.x},${c.z}`);
      material(c.material, what);
    }
    if (s.foundation !== undefined) {
      material(s.foundation, `${what} foundation`);
      for (const c of cells) {
        if (c.y !== s.anchor.y) continue;
        for (let y = top[c.x + X * c.z]! + 1; y < c.y; y++) writes.push({ x: c.x, y, z: c.z, material: s.foundation });
      }
    }
    writes.push(...cells);
    const outside = (x: number, z: number) => x < box.min.x || x > box.max.x || z < box.min.z || z > box.max.z;
    const covers = (w: StampWrite) =>
      !solid[get(w.x, w.y, w.z)] &&
      NEIGHBOURS.some(([dx, dz]) => {
        const nx = w.x + dx, nz = w.z + dz;
        return outside(nx, nz) && inVolume(nx, w.y, nz) && ground[get(nx, w.y, nz)]!;
      });
    // By column, the lowest block left out; every write at or above it is left out too.
    const gap = new Map<number, number>();
    for (const w of writes) {
      const col = w.x + X * w.z;
      if (covers(w) && w.y < (gap.get(col) ?? Infinity)) gap.set(col, w.y);
    }
    const kept: StampWrite[] = [];
    const left: StampWrite[] = [];
    for (const w of writes) (w.y >= (gap.get(w.x + X * w.z) ?? Infinity) ? left : kept).push(w);
    return { what, kept, left };
  });

  for (const { what, kept } of plans) {
    const columns = new Set<number>();
    for (const w of kept) {
      set(w.x, w.y, w.z, material(w.material, what));
      columns.add(w.x + X * w.z);
    }
    // The columns in ascending order, so the first refusal is always the same one.
    for (const col of [...columns].sort((a, b) => a - b)) {
      if (bodyOf[col]! < 0) continue;
      const x = col % X, z = Math.floor(col / X);
      let floor = top[col]!;
      while (floor < waterTop[col]! && get(x, floor + 1, z) !== WATER) floor++;
      for (let y = floor + 1; y <= waterTop[col]!; y++) {
        if (get(x, y, z) !== WATER) throw new Error(`island blocks: ${what} leaves water under its block ${x},${y},${z}`);
      }
      top[col] = floor;
      if (floor >= waterTop[col]!) {
        bodyOf[col] = -1;
        waterTop[col] = -1;
      }
    }
  }
  return plans.map(({ kept, left }) => ({ kept, left }));
}

/** Merges bodies that touch at the same level into groups, and names each group and its kind. */
export function mergeBodies(island: IslandBuild): Merged {
  const { X, Y, Z, bodies, spring, bodyOf } = island;
  const parent = bodies.map((_, i) => i);
  const find = (i: number): number => {
    while (parent[i] !== i) i = parent[i] = parent[parent[i]!]!;
    return i;
  };
  for (let z = 0; z < Z; z++) {
    for (let x = 0; x < X; x++) {
      const a = bodyOf[x + X * z]!;
      if (a < 0) continue;
      for (const [nx, nz] of [[x + 1, z], [x, z + 1]] as const) {
        if (nx >= X || nz >= Z) continue;
        const b = bodyOf[nx + X * nz]!;
        if (b < 0 || bodies[a]!.levelMm !== bodies[b]!.levelMm) continue;
        const ra = find(a), rb = find(b);
        if (ra !== rb) parent[Math.max(ra, rb)] = Math.min(ra, rb);
      }
    }
  }
  // A group is named by the sea if the sea is in it, otherwise by its site: a pond named for a
  // place (the pond, the lake) keeps its name when a generated segment (`<stream>_<bank>`, such
  // as inlet_06) joins it at the same level. Among names of one kind the smallest wins. A group
  // is a spring if the spring is in it.
  const segment = (id: string) => /_\d+$/.test(id);
  const names = (a: string, b: string) => (segment(a) !== segment(b) ? !segment(a) : compareBytes(a, b) < 0);
  const groupOf = bodies.map((_, i) => find(i));
  // Indexed by root body index; the root is the group's smallest body index, so the sea's group
  // is created by the sea.
  const groups: (Group | undefined)[] = [];
  bodies.forEach((b, i) => {
    const root = groupOf[i]!;
    const g = groups[root];
    const kind: WaterBody["kind"] = i === 0 ? "sea" : i === spring ? "spring" : "pool";
    if (!g) {
      groups[root] = { id: b.id, kind, levelMm: b.levelMm, depthMm: 0, falls: [], anchor: Infinity, cells: 0, layers: new Int32Array(Y) };
      return;
    }
    if (g.kind !== "sea" && (kind === "sea" || names(b.id, g.id))) g.id = b.id;
    if (kind === "sea" || (kind === "spring" && g.kind === "pool")) g.kind = kind;
  });
  const group = (body: number) => groups[groupOf[body]!]!;
  return { groups, group };
}

/**
 * Sums each group's water, anchor and layers, finds its falls to lower groups, and returns the
 * water bodies in id order. A pool's authored level must be the level its volume gives.
 */
export function fallsAndVolumes(island: IslandBuild, merged: Merged): WaterBody[] {
  const { volume: v, X, Z, bottomMm, top, waterTop, bodyOf } = island;
  const { groups, group } = merged;
  for (let z = 0; z < Z; z++) {
    for (let x = 0; x < X; x++) {
      const col = x + X * z;
      const a = bodyOf[col]!;
      if (a < 0) continue;
      const g = group(a);
      for (let y = top[col]! + 1; y <= waterTop[col]!; y++) g.depthMm += Math.min(g.levelMm, bottomMm(y + 1)) - bottomMm(y);
      // The column's lowest water block; every body column holds at least one.
      g.anchor = Math.min(g.anchor, x + X * (z + Z * (top[col]! + 1)));
      g.cells += waterTop[col]! - top[col]!;
      for (let y = top[col]! + 1; y <= waterTop[col]!; y++) g.layers[y]!++;
      for (const [dx, dz] of NEIGHBOURS) {
        const nx = x + dx, nz = z + dz;
        if (nx < 0 || nz < 0 || nx >= X || nz >= Z) continue;
        const b = bodyOf[nx + X * nz]!;
        if (b < 0) continue;
        const h = group(b);
        if (h === g || g.levelMm <= h.levelMm) continue;
        const y = waterTop[col]!;
        const cell = x + X * (z + Z * y);
        g.falls.push({ at: { x, y, z }, to: h.id, cell });
      }
    }
  }

  // A group without water (a terrain with no ground below the sea) is no body: spec section 6
  // removes a body that drains to nothing.
  return groups
    .filter((g): g is Group => g !== undefined && g.cells > 0)
    .sort((a, b) => compareBytes(a.id, b.id))
    .map((g) => {
      // Canonical order (ADR 0012): by the volume cell index of `at`, then by `to` bytes, each
      // (at, to) once.
      const falls = g.falls
        .sort((a, b) => a.cell - b.cell || compareBytes(a.to, b.to))
        .filter((f, i, all) => i === 0 || f.cell !== all[i - 1]!.cell || f.to !== all[i - 1]!.to);
      if (falls.length > MAX_FALLS) throw new Error(`island blocks: ${g.id} has ${falls.length} falls, more than ${MAX_FALLS}`);
      const anchor = { x: g.anchor % X, y: Math.floor(g.anchor / (X * Z)), z: Math.floor(g.anchor / X) % Z };
      const body: WaterBody = { id: g.id, kind: g.kind, anchor, levelMm: g.levelMm, falls: falls.map((f) => ({ at: f.at, to: f.to })) };
      if (g.kind === "pool") {
        body.volumeLiters = Math.round(g.depthMm / 4);
        // A pool's level derives from its volume (plan 5, W1): the authored level must be one that
        // levelOf reproduces, or the export would not validate. Never adjusted silently.
        const level = levelOf(baseMm(v), g.layers, body.volumeLiters);
        if (level !== g.levelMm) {
          throw new Error(`island blocks: ${g.id} level ${g.levelMm} mm holds ${body.volumeLiters} L over its water blocks, which give ${level} mm`);
        }
      }
      if (g.kind === "spring") body.inflowLitersPerTick = SPRING_INFLOW_LITERS_PER_TICK;
      return body;
    });
}

/** Refuses a world in which pool or spring water would move on the first tick. */
export function settleAtRest(island: IslandBuild, merged: Merged, water: WaterBody[]): void {
  const { X, Z, WATER, solid, inVolume, get, top, waterTop, bodyOf } = island;
  const { group } = merged;
  const byId = new Map(water.map((b) => [b.id, b]));
  const fallKeys = new Set(water.flatMap((b) => b.falls.map((f) => `${b.id} ${f.at.x},${f.at.y},${f.at.z} ${f.to}`)));
  const restless: string[] = [];
  const unrest = (s: string) => restless.push(s);
  for (let z = 0; z < Z; z++) {
    for (let x = 0; x < X; x++) {
      const col = x + X * z;
      const a = bodyOf[col]!;
      if (a < 0) continue;
      const g = byId.get(group(a).id)!;
      if (g.kind === "sea") continue; // open at the volume's edge
      const lip = waterTop[col]!;
      for (let y = top[col]! + 1; y <= lip; y++) {
        const here = `${g.id} (level ${g.levelMm} mm) water ${x},${y},${z}`;
        if (get(x, y, z) !== WATER) unrest(`${here} is not water`);
        const below = get(x, y - 1, z);
        if (!solid[below] && below !== WATER) unrest(`${here} has air below`);
        for (const [dx, dz] of NEIGHBOURS) {
          const nx = x + dx, nz = z + dz;
          if (!inVolume(nx, y, nz)) {
            unrest(`${here} is open to the volume's edge at ${nx},${y},${nz}`);
            continue;
          }
          const m = get(nx, y, nz);
          if (solid[m]) continue;
          const b = bodyOf[nx + X * nz]!;
          const other = b < 0 ? undefined : byId.get(group(b).id)!;
          if (m === WATER && other === g) continue;
          const what = other ? `${other.id} (level ${other.levelMm} mm)` : "no body";
          if (m === WATER) {
            // At any level: bodies whose water touches are one body (spec section 6).
            unrest(`${here} touches water ${nx},${y},${nz} of ${what}`);
          } else if (!(other !== undefined && other.levelMm < g.levelMm && fallKeys.has(`${g.id} ${x},${lip},${z} ${other.id}`))) {
            unrest(`${here} touches air at ${nx},${y},${nz}, whose column holds ${what}, without a declared lip`);
          }
        }
      }
    }
  }
  if (restless.length > 0) {
    throw new Error(`island blocks: the world is not at rest at ${restless.length} cell(s):\n  ${restless.slice(0, 40).join("\n  ")}${restless.length > 40 ? "\n  ..." : ""}`);
  }
}

/**
 * Refuses a group whose water is not the one 6-connected component of its anchor.
 *
 * The fill from each anchor must count exactly the body's cells. Fewer means water of the body
 * lies outside the component, such as an inland sea; more means the fill reached another body's
 * water. settleAtRest already refuses contact, but this check does not rely on it.
 */
export function floodRegions(island: IslandBuild, merged: Merged): void {
  const { X, Y, Z, WATER, inVolume, get, top, waterTop, bodyOf } = island;
  const { groups, group } = merged;
  const seen = new Uint32Array(Math.ceil((X * Y * Z) / 32));
  const isSeen = (i: number) => (seen[i >>> 5]! & (1 << (i & 31))) !== 0;
  const queue: number[] = [];
  for (const g of groups) {
    if (!g || g.cells === 0) continue;
    queue.length = 0;
    queue.push(g.anchor);
    seen[g.anchor >>> 5]! |= 1 << (g.anchor & 31);
    for (let head = 0; head < queue.length; head++) {
      const p = queue[head]!;
      const x = p % X, z = Math.floor(p / X) % Z, y = Math.floor(p / (X * Z));
      for (const [dx, dy, dz] of STEPS) {
        const nx = x + dx, ny = y + dy, nz = z + dz;
        if (!inVolume(nx, ny, nz) || get(nx, ny, nz) !== WATER) continue;
        const q = nx + X * (nz + Z * ny);
        if (isSeen(q)) continue;
        seen[q >>> 5]! |= 1 << (q & 31);
        queue.push(q);
      }
    }
    if (queue.length === g.cells) continue;
    const ax = g.anchor % X, ay = Math.floor(g.anchor / (X * Z)), az = Math.floor(g.anchor / X) % Z;
    for (let z = 0; z < Z; z++) {
      for (let x = 0; x < X; x++) {
        const col = x + X * z;
        if (bodyOf[col]! < 0 || group(bodyOf[col]!) !== g) continue;
        for (let y = top[col]! + 1; y <= waterTop[col]!; y++) {
          if (isSeen(x + X * (z + Z * y))) continue;
          const inland = g.kind === "sea" ? " (an inland sea)" : "";
          throw new Error(`island blocks: ${g.id} water ${x},${y},${z} is not in its region, the water 6-connected to its anchor ${ax},${ay},${az}${inland}`);
        }
      }
    }
    // Every cell of the body is in the region, so the fill reached water of another body.
    throw new Error(`island blocks: ${g.id} region from its anchor ${ax},${ay},${az} holds ${queue.length} water cells, but the body has ${g.cells}`);
  }
}

/** Marks every wettable solid block 6-adjacent to a column's water wet. */
export function markWet(island: IslandBuild): void {
  const { X, Z, solid, wettable, wetBits, chunkOf, cellOf, inVolume, get, top, waterTop } = island;
  const mark = (x: number, y: number, z: number) => {
    if (!inVolume(x, y, z)) return;
    const m = get(x, y, z);
    if (!solid[m] || !wettable[m]) return;
    const cell = cellOf(x, y, z);
    (wetBits[chunkOf(x, y, z)] ??= new Uint8Array(WET_BYTES))[cell >> 3]! |= 1 << (cell & 7);
  };
  for (let z = 0; z < Z; z++) {
    for (let x = 0; x < X; x++) {
      const col = x + X * z;
      for (let y = top[col]! + 1; y <= waterTop[col]!; y++) {
        mark(x - 1, y, z);
        mark(x + 1, y, z);
        mark(x, y - 1, z);
        mark(x, y + 1, z);
        mark(x, y, z - 1);
        mark(x, y, z + 1);
      }
    }
  }
}

/** Encodes every chunk but the all-air, dry ones, with each chunk's fingerprint ("" if omitted). */
export function encodeChunks(island: IslandBuild): { chunks: BlockChunk[]; fingerprints: string[] } {
  const { values, wetBits } = island;
  const chunks: BlockChunk[] = [];
  const fingerprints: string[] = [];
  for (let i = 0; i < values.length; i++) {
    const vals = values[i];
    const wet = wetBits[i] ?? null;
    if ((!vals || vals.every((m) => m === AIR)) && !wet) {
      fingerprints.push("");
      continue;
    }
    const data = vals ?? new Uint16Array(4096);
    const fingerprint = chunkFingerprint(data, wet);
    const chunk: BlockChunk = { i, revision: 0, fingerprint, data: encodeRuns(data) };
    if (wet) chunk.wet = encodeWet(wet);
    chunks.push(chunk);
    fingerprints.push(fingerprint);
  }
  return { chunks, fingerprints };
}

/**
 * Places the terrain's props, without the bridge spans, which became the plank deck. A prop
 * without a height stands on its column's top face: the plank, or else the ground.
 *
 * Each kept prop takes its persistent scenery id from the ledger, keyed by (assetId, x, z), so a
 * re-export keeps every other prop's id; a new key takes the ledger's next number. The props are
 * returned in id order.
 */
export function emitProps(t: TerrainData, island: IslandBuild, ledger: SceneryLedger): StaticProp[] {
  const { volume: v, X, Z, top, plankTop } = island;
  const bm = v.blockMeters;
  const placed: Omit<StaticProp, "id">[] = [];
  for (const p of t.props) {
    if (p.assetId === "prop.bridge_span") continue;
    let y = p.y;
    if (y === undefined) {
      const x = Math.floor((p.x - v.origin.x) / bm), z = Math.floor((p.z - v.origin.z) / bm);
      if (x < 0 || z < 0 || x >= X || z >= Z) throw new Error(`island blocks: ${p.assetId} at ${p.x},${p.z} is outside the volume`);
      const col = x + X * z;
      const face = plankTop[col]! >= 0 ? plankTop[col]! : top[col]!;
      y = v.origin.y + (face + 1) * bm;
    }
    placed.push({ assetId: p.assetId, x: p.x, y, z: p.z, rotation: p.rotation });
  }
  const { ids } = assignSceneryIds(placed, ledger);
  // Scenery ids compare by their numeric suffix (contracts/README.md).
  const n = (id: string) => Number(id.slice("scn_".length));
  return placed.map((p, i) => ({ id: ids[i]!, ...p })).sort((a, b) => n(a.id) - n(b.id));
}
