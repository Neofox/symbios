import { CHUNK_SIZE, type BlockMaterial, type BlockPos } from "@symbios/contracts";
import {
  AO_CURVE,
  BAND_LAYERS,
  BLOCK_LOOKS,
  LIP_VOXELS,
  PATCH_ALT,
  PATCH_BLOCKS,
  VOXELS_PER_BLOCK,
  type BlockLookSource,
} from "../../../../../assets/source/blocks/looks.ts";
import { valueNoise2 } from "../voxel/grid.ts";
import { aoMerge, cornerAo, flipsDiagonal, greedyMerge } from "../voxel/mesher.ts";
import { islandPalette, hexToLinear, type Palette } from "../voxel/palette.ts";
import type { BlockStore } from "./store.ts";
import type { BlockPublication } from "./sync.ts";

// Block mesher: exposed faces of solid blocks, per 16³ storage chunk, at two levels of detail.
//
// - A face is drawn where a solid block (ground, building, bedrock) meets a block that is not solid
//   (air or fluid), so banks against water are drawn and water never is. Outside the volume is air,
//   except below its floor, so the volume's sides are closed and the floor's underside never drawn.
// - Each chunk is meshed from its cells plus a one-cell halo from its 26 neighbours, so faces, AO
//   and the grass lip are continuous across chunk and region boundaries.
// - Coplanar faces merge greedily (voxel/mesher.ts rules) only where tone, lip, AO and wetness allow.
// - A brushed building material (looks.ts, plan 6) draws its world-anchored brush on every near face
//   and its first tone far; an edge role (edgeRole: corner, top, eave, ridge) draws the edge's tone at
//   both levels instead. A floor material's near top faces draw the brush laid flat, over its top edge.
//   Brushes and roles only choose the tone id in the face key's low ten bits, so
//   they merge like any other tone and every other bit keeps its meaning.
// - A motif (looks.ts) divides every near top and side of its material, voxel by voxel. The face key
//   then names the material in its low ten bits, and such faces never merge.
// - Every drawn face of a wet cell (ChunkView.wet, plan 5, V4) is WET_SHADE of its dry colour. The
//   face key's bit 28 carries the bit, so wet and dry faces never merge; tones are unchanged.
// - A top face is tinted by its 4 x 4 column patch's snow cover (W2.1): half way to white at level
//   1, white at level 2, before AO and wetness. The face key's bits 30 and 31 carry the level, so
//   snowy and bare tops never merge; tone ids are unchanged, only the vertex colour moves.
// - The near level bakes corner AO; the far level drops AO and coarsens top patches to 4 x 4 blocks.
//   Both levels cover exactly the same block faces, so switching never changes the silhouette.
// - Every normal is axis-aligned and every quad winds counter-clockwise seen from outside. Quads
//   are 4 vertices each in order; quadIndices() triangulates them (0 1 2, 0 2 3), and a quad whose
//   AO calls for the other diagonal starts at its second corner instead.
//
// Pure: no DOM, no WebGL. Positions are world metres.

/** Face directions: +x, -x, +y, -y, +z, -z. */
export const FACE_AXIS: readonly number[] = [0, 0, 1, 1, 2, 2];
export const FACE_SIGN: readonly number[] = [1, -1, 1, -1, 1, -1];
/** In-plane axes per face, chosen so that u x v is the outward normal. */
const FACE_U = [1, 2, 2, 0, 0, 1] as const;
const FACE_V = [2, 1, 0, 2, 1, 0] as const;
const TOP = 2;
const BOTTOM = 3;

/** Storage chunks per region side: a region is 4 x 4 chunk columns, every layer (32 m of 0.5 m blocks). */
export const REGION_CHUNKS = 4;

/** Wet ground's shade: every drawn face of a wet cell is this times its dry colour (plan 5, V4). */
export const WET_SHADE = 0.75;

const N = CHUNK_SIZE;
const P = N + 2; // padded edge
const PS = [1, P * P, P] as const; // padded strides along x, y, z
const CS = [1, N * N, N] as const; // chunk cell strides along x, y, z (cellIndex)
const PBASE = 1 + P + P * P; // padded index of cell (0, 0, 0)
const LIP_FROM = 1 - LIP_VOXELS / VOXELS_PER_BLOCK; // the lip's lower edge, in blocks above the block's bottom
const MAX_TONES = 1024; // tone ids fit 10 bits of a face key
const NO_AO = 0xff; // all four corners unoccluded
const WET_KEY = 1 << 28; // a face key's wet bit: the face's cell is wet
const MOTIF_KEY = 1 << 29; // the low ten bits name a material with a motif instead of a tone
const SNOW_SHIFT = 30; // a top face key's bits 30 and 31: the snow cover level (0, 1 or 2)
/** How far toward white a top face is mixed, by snow level. */
const SNOW_TINT = [0, 0.5, 1] as const;

/** Edge roles in BlockLooks.edge order; a face with none of its material's roles is "field". */
export const EDGE_ROLES = ["corner", "top", "eave", "ridge"] as const;
export type EdgeRole = (typeof EDGE_ROLES)[number] | "field";
const FIELD = -1;
/** Brush tones per brush and its width and height in blocks (looks.ts). */
const BRUSH_TONES = [2, 4] as const;
const BRUSH_PERIOD = [3, 8] as const;

// ---------------------------------------------------------------------------------------------
// Looks

/** The looks of a material table, compiled for meshing. Tone ids index `tones` (0 is none). */
export interface BlockLooks {
  /** Material slugs in table order. */
  readonly materials: readonly string[];
  /** 1 for a drawn solid (ground, building, bedrock), by material index; one extra entry, 1, for below the floor. */
  readonly solid: Uint8Array;
  /** 1 for a fluid material, by material index (a column under liquid takes no snow). */
  readonly fluid: Uint8Array;
  /** Tone names (palette names or "#rrggbb") by tone id. */
  readonly tones: readonly string[];
  /** Linear RGB, three per tone id. */
  readonly toneLinear: Float32Array;
  /** Top tone ids, two per material: base, alternate (the base again for a one-tone top). */
  readonly top: Uint16Array;
  /** Side and underside tone ids, two per material, by band parity. */
  readonly side: Uint16Array;
  /** Lip tone id per material, 0 for none. */
  readonly lip: Uint16Array;
  /** Near-level motif per material: the tone ids of its voxels, from the top left. */
  readonly motif: readonly (Uint16Array | undefined)[];
  /** Far-level top tone id per material, 0 when the far level follows the near pattern. */
  readonly farTop: Uint16Array;
  /** Top pattern per material: 0 one tone, 1 broad patches, 2 rows along z. */
  readonly pattern: Uint8Array;
  /** Patch seed per material. */
  readonly seed: Int32Array;
  /** 1 for a building material, by material index; one extra entry, 0, for below the floor. */
  readonly building: Uint8Array;
  /** 1 for a roof material (one with an eave or ridge tone), by material index; one extra entry, 0. */
  readonly roof: Uint8Array;
  /** 1 for a material with a brush or edges, by material index; one extra entry, 0. */
  readonly styled: Uint8Array;
  /** Edge tone ids, four per material in EDGE_ROLES order, 0 where the material has no such edge. */
  readonly edge: Uint16Array;
  /** Brush width and height in blocks per material, 0 without a brush. */
  readonly brushW: Uint8Array;
  readonly brushH: Uint8Array;
  /** Where each brushed material's tone ids start in `brush`. */
  readonly brushAt: Int32Array;
  /** Brush tone ids, brushW per row, rows[0] first, material after material. */
  readonly brush: Uint16Array;
  /** 1 for a material whose near top faces lay the brush flat (looks.ts `floor`), by material index. */
  readonly floor: Uint8Array;
}

/**
 * Compiles `source` (slug-keyed looks) against a material table. Every ground, building and
 * bedrock material needs a look; air and fluid materials must have none.
 */
export function compileLooks(
  materials: readonly Pick<BlockMaterial, "slug" | "category">[],
  source: Readonly<Record<string, BlockLookSource>> = BLOCK_LOOKS,
  palette: Palette = islandPalette,
): BlockLooks {
  const n = materials.length;
  const tones: string[] = [""];
  const ids = new Map<string, number>();
  const linear: number[] = [0, 0, 0];
  const tone = (name: string): number => {
    let id = ids.get(name);
    if (id !== undefined) return id;
    const hex = name.startsWith("#") ? name : palette.get(palette.index(name)).hex;
    if (!/^#[0-9a-f]{6}$/i.test(hex)) throw new Error(`block looks: tone "${name}" is not a palette name or #rrggbb`);
    id = tones.length;
    if (id >= MAX_TONES) throw new Error(`block looks: more than ${MAX_TONES - 1} tones`);
    tones.push(name);
    ids.set(name, id);
    linear.push(...hexToLinear(hex));
    return id;
  };
  const solid = new Uint8Array(n + 1);
  const fluid = new Uint8Array(n + 1);
  const top = new Uint16Array(n * 2);
  const side = new Uint16Array(n * 2);
  const lip = new Uint16Array(n);
  const motif = new Array<Uint16Array | undefined>(n);
  const farTop = new Uint16Array(n);
  const pattern = new Uint8Array(n);
  const seed = new Int32Array(n);
  const building = new Uint8Array(n + 1);
  const roof = new Uint8Array(n + 1);
  const styled = new Uint8Array(n + 1);
  const edge = new Uint16Array(n * 4);
  const brushW = new Uint8Array(n);
  const brushH = new Uint8Array(n);
  const brushAt = new Int32Array(n);
  const brush: number[] = [];
  const floor = new Uint8Array(n);
  solid[n] = 1; // below the floor
  materials.forEach((m, i) => {
    if (m.category === "building") building[i] = 1;
    const look = Object.hasOwn(source, m.slug) ? source[m.slug] : undefined;
    if (m.category === "air" || m.category === "fluid") {
      if (m.category === "fluid") fluid[i] = 1;
      if (look !== undefined) throw new Error(`block looks: "${m.slug}" is ${m.category} and is never drawn as a block, but has a look`);
      return;
    }
    if (look === undefined) throw new Error(`block looks: material "${m.slug}" has no look`);
    if (look.top.length < 1 || look.top.length > 2 || look.side.length < 1 || look.side.length > 2) {
      throw new Error(`block looks: "${m.slug}" needs one or two top tones and one or two side tones`);
    }
    solid[i] = 1;
    top[i * 2] = tone(look.top[0]);
    top[i * 2 + 1] = tone(look.top[1] ?? look.top[0]);
    side[i * 2] = tone(look.side[0]);
    side[i * 2 + 1] = tone(look.side[1] ?? look.side[0]);
    lip[i] = look.lip === undefined ? 0 : tone(look.lip);
    if (look.motif) {
      const { tones: names, rows } = look.motif;
      if (rows.length !== VOXELS_PER_BLOCK || rows.some((r) => r.length !== VOXELS_PER_BLOCK || [...r].some((c) => !(Number(c) < names.length)))) {
        throw new Error(`block looks: "${m.slug}" needs a motif of ${VOXELS_PER_BLOCK} rows of ${VOXELS_PER_BLOCK} tone indices`);
      }
      const ids = names.map(tone);
      motif[i] = Uint16Array.from(rows.join(""), (c) => ids[Number(c)]!);
    }
    farTop[i] = look.farTop === undefined ? 0 : tone(look.farTop);
    pattern[i] = look.top.length === 1 ? 0 : look.pattern === "rows" ? 2 : 1;
    seed[i] = look.patchSeed ?? 0;
    if (look.floor && look.brush === undefined) throw new Error(`block looks: "${m.slug}" is a floor without a brush to lay`);
    if (look.brush === undefined && look.edges === undefined) return;
    if (m.category !== "building" || look.motif !== undefined || look.lip !== undefined) {
      throw new Error(`block looks: "${m.slug}" has a brush or edges, which only a building material without a motif or a lip may have`);
    }
    styled[i] = 1;
    if (look.floor) floor[i] = 1;
    if (look.brush !== undefined) {
      const { tones: names, rows } = look.brush;
      const w = rows[0]?.length ?? 0;
      const fits = (v: number, [lo, hi]: readonly [number, number]) => v >= lo && v <= hi;
      if (!fits(names.length, BRUSH_TONES) || !fits(rows.length, BRUSH_PERIOD) || !fits(w, BRUSH_PERIOD) ||
          rows.some((r) => r.length !== w || [...r].some((c) => !/^\d$/.test(c) || Number(c) >= names.length))) {
        throw new Error(`block looks: "${m.slug}" needs a brush of 2–4 tones and 3–8 rows of 3–8 tone indices`);
      }
      const ids = names.map(tone);
      brushW[i] = w;
      brushH[i] = rows.length;
      brushAt[i] = brush.length;
      for (const r of rows) for (const c of r) brush.push(ids[Number(c)]!);
    }
    EDGE_ROLES.forEach((role, r) => {
      const name = look.edges?.[role];
      if (name !== undefined) edge[i * 4 + r] = tone(name);
    });
    if (look.edges?.eave !== undefined || look.edges?.ridge !== undefined) roof[i] = 1;
  });
  return {
    materials: materials.map((m) => m.slug), solid, fluid, tones, toneLinear: new Float32Array(linear), top, side, lip, motif, farTop, pattern, seed,
    building, roof, styled, edge, brushW, brushH, brushAt, brush: Uint16Array.from(brush), floor,
  };
}

/** Top tone id of material `m` at block column (bx, bz); `far` for the far level. */
export function topTone(looks: BlockLooks, m: number, bx: number, bz: number, far: boolean): number {
  if (far && looks.farTop[m] !== 0) return looks.farTop[m]!;
  switch (looks.pattern[m]) {
    case 0:
      return looks.top[m * 2]!;
    case 2:
      return looks.top[m * 2 + (bz & 1)]!;
    default: {
      // Broad soft patches; the far level samples one value per 4 x 4 blocks.
      const x = far ? bx & ~3 : bx;
      const z = far ? bz & ~3 : bz;
      return looks.top[m * 2 + (valueNoise2(x / PATCH_BLOCKS, z / PATCH_BLOCKS, looks.seed[m]) > PATCH_ALT ? 1 : 0)]!;
    }
  }
}

/** Side and underside tone id of material `m` at block layer `by`: level bands of BAND_LAYERS layers. */
function bandTone(looks: BlockLooks, m: number, by: number): number {
  return looks.side[m * 2 + (Math.floor(by / BAND_LAYERS) & 1)]!;
}

/**
 * Near tone id of material `m` on a face of block (bx, by, bz) across `axis` (FACE_AXIS: 0 x, 1 y,
 * 2 z), edges apart. A brushed material draws rows[by mod h][u mod w] of its brush, u = bz on ±X faces
 * and bx on the others, so the pattern is anchored to world blocks; any other material its level band.
 */
export function sideTone(looks: BlockLooks, m: number, bx: number, by: number, bz: number, axis: number): number {
  const w = looks.brushW[m]!;
  if (w === 0) return bandTone(looks, m, by);
  const h = looks.brushH[m]!;
  const u = axis === 0 ? bz : bx;
  return looks.brush[looks.brushAt[m]! + (((by % h) + h) % h) * w + (((u % w) + w) % w)]!;
}

/**
 * The nine-grid edge role of face `face` of the block at index `p` of `mats`, a chunk's materials padded
 * by its one-cell halo (CHUNK_SIZE + 2 cells a side; strides 1 along x, (CHUNK_SIZE + 2)² along y and
 * CHUNK_SIZE + 2 along z), among the edges its material has, first match first:
 * - corner: a side face whose neighbour along the wall (±z for a ±X face, ±x for a ±Z face) is not a
 *   building block on either side: the end of a wall or the jamb of an opening;
 * - top: no building block directly above;
 * - eave: air directly below;
 * - ridge: no roof block one layer up among the block's four horizontal neighbours.
 * Every cell it reads is within one block, inside the halo, so dirtyChunks covers its changes.
 */
export function edgeRole(looks: BlockLooks, mats: Uint16Array, p: number, face: number): EdgeRole {
  const r = roleOf(looks, mats, p, face);
  return r === FIELD ? "field" : EDGE_ROLES[r]!;
}

/**
 * Near and far tone ids of face `face` of the brushed or edged block at padded index `p` of padMat, world
 * block (bx, by, bz), packed as near | far << 16: its edge role's tone at both levels, else its brush
 * near and its plain tones far. A floor material's top face draws the brush near whatever its role, with
 * the rows along z, since every top face of a floor is on one layer and has nothing built above it.
 */
function styledTones(looks: BlockLooks, p: number, face: number, bx: number, by: number, bz: number): number {
  const m = padMat[p]!;
  const role = roleOf(looks, padMat, p, face);
  const laid = face === TOP && looks.floor[m] !== 0;
  if (role !== FIELD && !laid) return looks.edge[m * 4 + role]! * 0x10001;
  const far = role !== FIELD ? looks.edge[m * 4 + role]! : face === TOP ? topTone(looks, m, bx, bz, true) : bandTone(looks, m, by);
  return sideTone(looks, m, bx, laid ? bz : by, bz, FACE_AXIS[face]!) | (far << 16);
}

/** edgeRole as an index into EDGE_ROLES, FIELD for none. */
function roleOf(looks: BlockLooks, mats: Uint16Array, p: number, face: number): number {
  const e = looks.edge;
  const at = mats[p]! * 4;
  const building = looks.building;
  if (e[at] !== 0 && face !== TOP && face !== BOTTOM) {
    const t = FACE_AXIS[face] === 0 ? PS[2] : PS[0];
    if (building[mats[p - t]!] === 0 || building[mats[p + t]!] === 0) return 0;
  }
  const up = p + PS[1];
  if (e[at + 1] !== 0 && building[mats[up]!] === 0) return 1;
  if (e[at + 2] !== 0) {
    const below = mats[p - PS[1]]!;
    if (looks.solid[below] === 0 && looks.fluid[below] === 0) return 2;
  }
  if (e[at + 3] !== 0) {
    const roof = looks.roof;
    if (roof[mats[up - PS[0]]!] === 0 && roof[mats[up + PS[0]]!] === 0 && roof[mats[up - PS[2]]!] === 0 && roof[mats[up + PS[2]]!] === 0) return 3;
  }
  return FIELD;
}

// ---------------------------------------------------------------------------------------------
// Meshes

/** Quads of one level: 4 vertices each, in order. */
export interface BlockMesh {
  /** Vertex positions, world metres. */
  readonly positions: Float32Array;
  /** Linear RGB per vertex: the quad's base tone times its baked AO, and WET_SHADE for a wet cell. */
  readonly colors: Float32Array;
  /** Base tone id per quad (BlockLooks.tones), before AO and light. */
  readonly tones: Uint16Array;
  /** Face direction per quad (FACE_AXIS, FACE_SIGN). */
  readonly faces: Uint8Array;
  readonly quadCount: number;
  /** [minX, minY, minZ, maxX, maxY, maxZ] in world metres; infinite and inverted when empty. */
  readonly bounds: Float32Array;
}

/** One chunk's meshes. Both levels draw the same faces. */
export interface ChunkMeshes {
  readonly index: number;
  readonly fine: BlockMesh;
  readonly coarse: BlockMesh;
}

const emptyBounds = (): Float32Array => new Float32Array([Infinity, Infinity, Infinity, -Infinity, -Infinity, -Infinity]);

export const EMPTY_MESH: BlockMesh = Object.freeze({
  positions: new Float32Array(0),
  colors: new Float32Array(0),
  tones: new Uint16Array(0),
  faces: new Uint8Array(0),
  quadCount: 0,
  bounds: emptyBounds(),
});

/** Triangle indices for `quads` quads (0 1 2, 0 2 3 per quad); 16-bit when they fit. */
export function quadIndices(quads: number): Uint16Array | Uint32Array {
  const out = quads * 4 <= 65536 ? new Uint16Array(quads * 6) : new Uint32Array(quads * 6);
  for (let q = 0, i = 0; q < quads; q++, i += 6) {
    const v = q * 4;
    out[i] = v;
    out[i + 1] = v + 1;
    out[i + 2] = v + 2;
    out[i + 3] = v;
    out[i + 4] = v + 2;
    out[i + 5] = v + 3;
  }
  return out;
}

/** A growable quad buffer, reused between chunks. */
class Quads {
  pos = new Float32Array(12 * 1024);
  col = new Float32Array(12 * 1024);
  tone = new Uint16Array(1024);
  face = new Uint8Array(1024);
  n = 0;
  readonly bounds = emptyBounds();

  reset(): void {
    this.n = 0;
    this.bounds.set(EMPTY_MESH.bounds);
  }

  #grow(): void {
    const grow = <T extends Float32Array | Uint16Array | Uint8Array>(a: T): T => {
      const b = new (a.constructor as new (n: number) => T)(a.length * 2);
      b.set(a);
      return b;
    };
    this.pos = grow(this.pos);
    this.col = grow(this.col);
    this.tone = grow(this.tone);
    this.face = grow(this.face);
  }

  /**
   * Appends one quad. `c` holds the four corners (x y z each) in winding order, `s` their shades;
   * `flip` starts the quad at its second corner so the implicit split takes the other diagonal.
   */
  push(c: Float64Array, s: Float64Array, flip: boolean, tone: number, face: number, linear: Float32Array, tint = 0): void {
    if (this.n === this.tone.length) this.#grow();
    const q = this.n++;
    this.tone[q] = tone;
    this.face[q] = face;
    let r = linear[tone * 3]!, g = linear[tone * 3 + 1]!, b = linear[tone * 3 + 2]!;
    if (tint !== 0) {
      r += (1 - r) * tint;
      g += (1 - g) * tint;
      b += (1 - b) * tint;
    }
    const bd = this.bounds;
    for (let k = 0; k < 4; k++) {
      const src = (flip ? (k + 1) & 3 : k) * 3;
      const dst = q * 12 + k * 3;
      const x = c[src]!, y = c[src + 1]!, z = c[src + 2]!;
      this.pos[dst] = x;
      this.pos[dst + 1] = y;
      this.pos[dst + 2] = z;
      const sh = s[src / 3]!;
      this.col[dst] = r * sh;
      this.col[dst + 1] = g * sh;
      this.col[dst + 2] = b * sh;
      if (x < bd[0]!) bd[0] = x;
      if (y < bd[1]!) bd[1] = y;
      if (z < bd[2]!) bd[2] = z;
      if (x > bd[3]!) bd[3] = x;
      if (y > bd[4]!) bd[4] = y;
      if (z > bd[5]!) bd[5] = z;
    }
  }

  take(): BlockMesh {
    if (this.n === 0) return EMPTY_MESH;
    return {
      positions: this.pos.slice(0, this.n * 12),
      colors: this.col.slice(0, this.n * 12),
      tones: this.tone.slice(0, this.n),
      faces: this.face.slice(0, this.n),
      quadCount: this.n,
      bounds: this.bounds.slice(),
    };
  }
}

// Scratch state, reused by every call (meshing is synchronous).
const padMat = new Uint16Array(P * P * P);
const padSolid = new Uint8Array(P * P * P);
const fineMask = new Int32Array(N * N);
const coarseMask = new Int32Array(N * N);
const fineQuads = new Quads();
const coarseQuads = new Quads();
const corner = new Float64Array(12);
const split = new Float64Array(12);
const shades = new Float64Array(4);
const splitShades = new Float64Array(4);
const AO = Float64Array.from(AO_CURVE);

const NOTHING: ChunkMeshes = Object.freeze({ index: -1, fine: EMPTY_MESH, coarse: EMPTY_MESH });

const COLUMN_UNKNOWN = -2;
/** Per block column of the chunk being meshed: the highest block that is not air (-1: none), or COLUMN_UNKNOWN. */
const columnTops = new Int16Array(N * N);

/** The highest solid or fluid block of column (bx, bz), -1 when the column is air. */
function columnTop(store: BlockStore, looks: BlockLooks, bx: number, bz: number): number {
  const slot = (bx & (N - 1)) + N * (bz & (N - 1));
  const known = columnTops[slot]!;
  if (known !== COLUMN_UNKNOWN) return known;
  const g = store.chunkGrid;
  const solid = looks.solid, fluid = looks.fluid;
  let top = -1;
  for (let cy = g.y - 1; cy >= 0 && top < 0; cy--) {
    const view = store.chunk(store.chunkIndex(bx >> 4, cy, bz >> 4));
    if (view.uniform !== undefined) {
      if (solid[view.uniform] !== 0 || fluid[view.uniform] !== 0) top = cy * N + N - 1;
      continue;
    }
    const cells = view.cells!;
    for (let y = N - 1; y >= 0; y--) {
      const m = cells[(bx & (N - 1)) + N * ((bz & (N - 1)) + N * y)]!;
      if (solid[m] !== 0 || fluid[m] !== 0) {
        top = cy * N + y;
        break;
      }
    }
  }
  return (columnTops[slot] = top);
}

/**
 * The snow level the kernel gives the top face of block (bx, by, bz) (patchCover): the patch's own
 * when the block is its column's highest, so that nothing solid or liquid lies above it, else 0. A
 * cave floor, a roofed bed and a bed under water stay bare. The ice of a frozen pool is drawn by
 * the water rig, not here.
 */
function coveredLevel(store: BlockStore, looks: BlockLooks, bx: number, by: number, bz: number): number {
  const level = store.snowLevel(bx, bz);
  return level !== 0 && columnTop(store, looks, bx, bz) === by ? level : 0;
}

/** Whether the store's material table is the one the looks were compiled for. */
function sameTable(store: BlockStore, looks: BlockLooks): boolean {
  const a = store.materials;
  const b = looks.materials;
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return false;
  return true;
}

/**
 * Meshes the exposed block faces of chunk `index` at both levels, in world metres. The chunk is
 * read with a one-cell halo of its neighbours, so the result is final for this store.
 */
export function meshChunk(store: BlockStore, index: number, looks: BlockLooks): ChunkMeshes {
  if (!sameTable(store, looks)) throw new Error("block mesh: the store's material table differs from the looks'");
  const g = store.chunkGrid;
  const cx = index % g.x;
  const cz = Math.floor(index / g.x) % g.z;
  const cy = Math.floor(index / (g.x * g.z));
  const solid = looks.solid;
  const view = store.chunk(index);
  if (view.uniform !== undefined && solid[view.uniform] === 0) return { ...NOTHING, index };
  if (enclosed(store, looks, cx, cy, cz)) return { ...NOTHING, index };
  gather(store, looks, cx, cy, cz);
  const wet = view.wet;

  const v = store.volume;
  const bm = v.blockMeters;
  const base = [v.origin.x + cx * N * bm, v.origin.y + cy * N * bm, v.origin.z + cz * N * bm];
  const bx0 = cx * N, by0 = cy * N, bz0 = cz * N;
  fineQuads.reset();
  coarseQuads.reset();
  columnTops.fill(COLUMN_UNKNOWN);
  const styled = looks.styled;

  for (let f = 0; f < 6; f++) {
    const d = FACE_AXIS[f]!, u = FACE_U[f]!, w = FACE_V[f]!;
    const sd = PS[d]!, su = PS[u]!, sv = PS[w]!;
    const off = FACE_SIGN[f]! * sd;
    const side = f !== TOP && f !== BOTTOM;
    // Which slice coordinate is block y for side faces: u for +x and -z, v for -x and +z.
    const yOnU = u === 1;
    for (let i = 0; i < N; i++) {
      let any = false;
      for (let k = 0; k < N; k++)
        for (let j = 0; j < N; j++) {
          const m = j + k * N;
          const p = PBASE + i * sd + j * su + k * sv;
          if (padSolid[p] === 0 || padSolid[p + off] !== 0) {
            fineMask[m] = 0;
            coarseMask[m] = 0;
            continue;
          }
          any = true;
          const mat = padMat[p]!;
          let fineTone: number;
          let coarseTone: number;
          let lip = 0;
          if (styled[mat] !== 0) {
            // The face's block in world blocks: i runs along d, j along u and k along v.
            const both = styledTones(looks, p, f, bx0 + (d === 0 ? i : u === 0 ? j : k), by0 + (d === 1 ? i : u === 1 ? j : k), bz0 + (d === 2 ? i : u === 2 ? j : k));
            fineTone = both & 0xffff;
            coarseTone = both >>> 16;
          } else if (f === TOP) {
            // +y: u is z, v is x.
            fineTone = topTone(looks, mat, bx0 + k, bz0 + j, false);
            coarseTone = topTone(looks, mat, bx0 + k, bz0 + j, true);
          } else {
            const by = by0 + (side ? (yOnU ? j : k) : i);
            fineTone = coarseTone = bandTone(looks, mat, by);
            if (side && looks.lip[mat] !== 0 && padSolid[p + PS[1]] === 0) lip = looks.lip[mat]!;
          }
          const q = p + off;
          const a0 = cornerAo(padSolid[q - su]!, padSolid[q - sv]!, padSolid[q - su - sv]!);
          const a1 = cornerAo(padSolid[q + su]!, padSolid[q - sv]!, padSolid[q + su - sv]!);
          const a2 = cornerAo(padSolid[q + su]!, padSolid[q + sv]!, padSolid[q + su + sv]!);
          const a3 = cornerAo(padSolid[q - su]!, padSolid[q + sv]!, padSolid[q - su + sv]!);
          const ao = a0 | (a1 << 2) | (a2 << 4) | (a3 << 6);
          // The face's own cell is in this chunk, so its wet bit is too.
          const cell = i * CS[d]! + j * CS[u]! + k * CS[w]!;
          const wetKey = wet !== null && ((wet[cell >> 3]! >> (cell & 7)) & 1) === 1 ? WET_KEY : 0;
          const near = f !== BOTTOM && looks.motif[mat] ? MOTIF_KEY | mat : fineTone | (lip << 10);
          // +y: u is z, v is x, so the face's block column is (bx0 + k, bz0 + j).
          const snowKey = f === TOP ? coveredLevel(store, looks, bx0 + k, by0 + i, bz0 + j) << SNOW_SHIFT : 0;
          fineMask[m] = near | (ao << 20) | wetKey | snowKey;
          coarseMask[m] = coarseTone | (lip << 10) | (NO_AO << 20) | wetKey | snowKey;
        }
      if (!any) continue;
      const emit = (level: Quads) => (j: number, k: number, du: number, dv: number, key: number) =>
        emitFace(level, f, d, u, w, i, j, k, du, dv, key, base, bm, yOnU, looks);
      greedyMerge(fineMask, N, N, faceMerge, emit(fineQuads));
      greedyMerge(coarseMask, N, N, faceMerge, emit(coarseQuads));
    }
  }
  return { index, fine: fineQuads.take(), coarse: coarseQuads.take() };
}

// Each face has its own motif, even in a run of identical blocks.
const faceMerge = (key: number): number => key & MOTIF_KEY ? 0 : aoMerge((key >>> 20) & 0xff);

/** A piece of a motif: its corners as parts of the face, and its tone id. */
type MotifTile = readonly [u0: number, v0: number, u1: number, v1: number, tone: number];
const motifTiles = new WeakMap<Uint16Array, Map<number, MotifTile[]>>();

/**
 * A motif in as few rectangles as it takes, once for each way that a face lies. A face whose corners
 * are not equally bright has its rectangles cut along `diagonal` (1: from corner 0 to 2, 2: from corner
 * 1 to 3), so that its triangles blend the same shades as the undivided face.
 */
function tilesOf(motif: Uint16Array, yOnU: boolean, top: boolean, diagonal: 0 | 1 | 2): readonly MotifTile[] {
  let known = motifTiles.get(motif);
  if (!known) motifTiles.set(motif, (known = new Map()));
  const way = (yOnU ? 1 : 0) | (top ? 2 : 0) | (diagonal << 2);
  let tiles = known.get(way);
  if (tiles) return tiles;
  tiles = [];
  const e = VOXELS_PER_BLOCK, mask = new Int32Array(e * e);
  for (let v = 0; v < e; v++)
    for (let u = 0; u < e; u++) {
      // Seen from outside: the faces with y on u have their right end at a low v, and a top is read with its rows along x.
      const across = yOnU ? e - 1 - v : top ? v : u, down = yOnU ? e - 1 - u : top ? u : e - 1 - v;
      const part = diagonal === 0 ? 0 : 1 + Math.sign(diagonal === 1 ? u - v : u + v - e + 1);
      mask[u + v * e] = motif[across + down * e]! | (part << 10);
    }
  greedyMerge(mask, e, e, () => 3, (u, v, w, h, key) => tiles!.push([u / e, v / e, (u + w) / e, (v + h) / e, key & 1023]));
  known.set(way, tiles);
  return tiles;
}

/** Emits one merged face rectangle, darker when wet; a lipped face becomes its body and its lip band, and one with a motif its pieces. */
function emitFace(
  level: Quads,
  f: number,
  d: number,
  u: number,
  v: number,
  i: number,
  j: number,
  k: number,
  du: number,
  dv: number,
  key: number,
  base: readonly number[],
  bm: number,
  yOnU: boolean,
  looks: BlockLooks,
): void {
  const lin = looks.toneLinear;
  const tone = key & 1023;
  const accent = (key >>> 10) & 1023;
  const ao = (key >>> 20) & 0xff;
  const a0 = ao & 3, a1 = (ao >> 2) & 3, a2 = (ao >> 4) & 3, a3 = (ao >> 6) & 3;
  const wet = (key & WET_KEY) !== 0 ? WET_SHADE : 1;
  const tint = SNOW_TINT[(key >>> SNOW_SHIFT) & 3]!;
  const plane = base[d]! + (i + (FACE_SIGN[f]! > 0 ? 1 : 0)) * bm;
  const u0 = base[u]! + j * bm, u1 = u0 + du * bm;
  const v0 = base[v]! + k * bm, v1 = v0 + dv * bm;
  // Corners (u0 v0) (u1 v0) (u1 v1) (u0 v1): counter-clockwise seen from outside.
  const put = (c: Float64Array, n: number, uu: number, vv: number) => {
    c[n * 3 + d] = plane;
    c[n * 3 + u] = uu;
    c[n * 3 + v] = vv;
  };
  put(corner, 0, u0, v0);
  put(corner, 1, u1, v0);
  put(corner, 2, u1, v1);
  put(corner, 3, u0, v1);
  shades[0] = AO[a0]! * wet;
  shades[1] = AO[a1]! * wet;
  shades[2] = AO[a2]! * wet;
  shades[3] = AO[a3]! * wet;
  const flip = flipsDiagonal(a0, a1, a2, a3);
  if (key & MOTIF_KEY) {
    const vertex = (n: number, x: number, y: number) => {
      put(split, n, u0 + x * bm, v0 + y * bm);
      // Barycentric weights on the original pair of triangles, including wet shade.
      const w = flip ? Math.max(0, x + y - 1) : Math.min(x, y);
      splitShades[n] = shades[0]! * (1 - x - y + w) + shades[1]! * (x - w)
        + shades[2]! * w + shades[3]! * (y - w);
    };
    const even = a0 === a1 && a1 === a2 && a2 === a3;
    for (const [left, bottom, right, top, piece] of tilesOf(looks.motif[tone]!, yOnU, f === TOP, even ? 0 : flip ? 2 : 1)) {
      vertex(0, left, bottom);
      vertex(1, right, bottom);
      vertex(2, right, top);
      vertex(3, left, top);
      level.push(split, splitShades, flip, piece, f, lin, tint);
    }
    return;
  }
  if (accent === 0) {
    level.push(corner, shades, flip, tone, f, lin, tint);
    return;
  }
  const lip = accent;
  // The lip: the top LIP_VOXELS art voxels of the block's side, as colour only. A lipped face is
  // one block tall (the block above is open, the one below is covered), so the split is at
  // LIP_FROM of the face's height. Shades along the vertical edges are interpolated.
  const t = LIP_FROM;
  if (yOnU) {
    // u runs up: corners 0 and 3 are at the bottom, 1 and 2 at the top.
    const us = u0 + (u1 - u0) * t;
    const s1 = shades[0]! + (shades[1]! - shades[0]!) * t;
    const s2 = shades[3]! + (shades[2]! - shades[3]!) * t;
    put(split, 0, u0, v0);
    put(split, 1, us, v0);
    put(split, 2, us, v1);
    put(split, 3, u0, v1);
    splitShades.set([shades[0]!, s1, s2, shades[3]!]);
    level.push(split, splitShades, flip, tone, f, lin);
    put(split, 0, us, v0);
    put(split, 1, u1, v0);
    put(split, 2, u1, v1);
    put(split, 3, us, v1);
    splitShades.set([s1, shades[1]!, shades[2]!, s2]);
    level.push(split, splitShades, flip, lip, f, lin);
  } else {
    // v runs up: corners 0 and 1 are at the bottom, 2 and 3 at the top.
    const vs = v0 + (v1 - v0) * t;
    const s3 = shades[0]! + (shades[3]! - shades[0]!) * t;
    const s2 = shades[1]! + (shades[2]! - shades[1]!) * t;
    put(split, 0, u0, v0);
    put(split, 1, u1, v0);
    put(split, 2, u1, vs);
    put(split, 3, u0, vs);
    splitShades.set([shades[0]!, shades[1]!, s2, s3]);
    level.push(split, splitShades, flip, tone, f, lin);
    put(split, 0, u0, vs);
    put(split, 1, u1, vs);
    put(split, 2, u1, v1);
    put(split, 3, u0, v1);
    splitShades.set([s3, s2, shades[2]!, shades[3]!]);
    level.push(split, splitShades, flip, lip, f, lin);
  }
}

/**
 * Whether chunk (cx, cy, cz) is solid throughout and every face neighbour's touching plane is
 * solid too: then no face can be exposed. A plane below the floor counts as solid, one outside
 * the volume's sides or top as air.
 */
function enclosed(store: BlockStore, looks: BlockLooks, cx: number, cy: number, cz: number): boolean {
  const solid = looks.solid;
  const c = store.chunk(store.chunkIndex(cx, cy, cz));
  if (c.cells === undefined) {
    if (solid[c.uniform!] === 0) return false;
  } else {
    const cells = c.cells;
    for (let i = 0; i < cells.length; i++) if (solid[cells[i]!] === 0) return false;
  }
  const g = store.chunkGrid;
  // Neighbour (dx, dy, dz) and the plane of it that touches this chunk: fixed axis and layer.
  const planes: [number, number, number, number, number][] = [
    [1, 0, 0, 0, 0],
    [-1, 0, 0, 0, N - 1],
    [0, 1, 0, 1, 0],
    [0, -1, 0, 1, N - 1],
    [0, 0, 1, 2, 0],
    [0, 0, -1, 2, N - 1],
  ];
  for (const [dx, dy, dz, axis, layer] of planes) {
    const nx = cx + dx, ny = cy + dy, nz = cz + dz;
    if (ny < 0) continue; // below the floor
    if (nx < 0 || nz < 0 || nx >= g.x || ny >= g.y || nz >= g.z) return false;
    const n = store.chunk(store.chunkIndex(nx, ny, nz));
    if (n.cells === undefined) {
      if (solid[n.uniform!] === 0) return false;
      continue;
    }
    for (let a = 0; a < N; a++)
      for (let b = 0; b < N; b++) {
        const x = axis === 0 ? layer : a;
        const y = axis === 1 ? layer : axis === 0 ? a : b;
        const z = axis === 2 ? layer : b;
        if (solid[n.cells[x + N * (z + N * y)]!] === 0) return false;
      }
  }
  return true;
}

/** Fills padMat and padSolid with the chunk and its one-cell halo. */
function gather(store: BlockStore, looks: BlockLooks, cx: number, cy: number, cz: number): void {
  const g = store.chunkGrid;
  const solid = looks.solid;
  const floor = looks.materials.length; // the below-the-floor entry of `solid`
  for (let dy = -1; dy <= 1; dy++)
    for (let dz = -1; dz <= 1; dz++)
      for (let dx = -1; dx <= 1; dx++) {
        const nx = cx + dx, ny = cy + dy, nz = cz + dz;
        // Local ranges [lo, hi) in the neighbour, and the padded coordinate of its local 0.
        const xl = dx < 0 ? N - 1 : 0, xh = dx > 0 ? 1 : N;
        const yl = dy < 0 ? N - 1 : 0, yh = dy > 0 ? 1 : N;
        const zl = dz < 0 ? N - 1 : 0, zh = dz > 0 ? 1 : N;
        const px = 1 + dx * N, py = 1 + dy * N, pz = 1 + dz * N;
        let uniform: number | undefined;
        let cells: Uint16Array | undefined;
        if (ny < 0) uniform = floor;
        else if (nx < 0 || nz < 0 || nx >= g.x || ny >= g.y || nz >= g.z) uniform = 0;
        else {
          const c = store.chunk(store.chunkIndex(nx, ny, nz));
          uniform = c.uniform;
          cells = c.cells;
        }
        for (let y = yl; y < yh; y++)
          for (let z = zl; z < zh; z++) {
            const row = px + P * (pz + z + P * (py + y));
            if (cells === undefined) {
              const m = uniform!;
              const s = solid[m]!;
              for (let x = xl; x < xh; x++) {
                padMat[row + x] = m;
                padSolid[row + x] = s;
              }
            } else {
              const src = N * (z + N * y);
              for (let x = xl; x < xh; x++) {
                const m = cells[src + x]!;
                padMat[row + x] = m;
                padSolid[row + x] = solid[m]!;
              }
            }
          }
      }
}

// ---------------------------------------------------------------------------------------------
// Dirty chunks

/**
 * The chunks to remesh after a change, ascending. With the cells a change wrote, every chunk whose
 * one-cell halo holds a written cell (diagonal neighbours included, for AO); without them, as for
 * a whole-chunk replacement, every changed chunk's one-chunk neighbourhood. The chunks whose snow
 * tint changed (`changedSnow`) are remeshed as they are: a tint reads no neighbour.
 */
export function dirtyChunks(store: BlockStore, change: Pick<BlockPublication, "changedChunks" | "changedCells" | "changedSnow">): number[] {
  const out = new Set<number>(change.changedSnow);
  const g = store.chunkGrid;
  const s = store.volume.size;
  const span = (lo: number, hi: number, cells: number, chunks: number, f: (c: number) => void) => {
    for (let c = Math.max(0, lo) >> 4, e = Math.min(cells - 1, hi) >> 4; c <= e && c < chunks; c++) f(c);
  };
  if (change.changedCells !== undefined) {
    for (const c of change.changedChunks) out.add(c);
    for (const p of change.changedCells)
      span(p.y - 1, p.y + 1, s.y, g.y, (y) => span(p.z - 1, p.z + 1, s.z, g.z, (z) => span(p.x - 1, p.x + 1, s.x, g.x, (x) => out.add(store.chunkIndex(x, y, z)))));
  } else {
    for (const c of change.changedChunks) {
      const cx = c % g.x, cz = Math.floor(c / g.x) % g.z, cy = Math.floor(c / (g.x * g.z));
      for (let y = Math.max(0, cy - 1); y <= Math.min(g.y - 1, cy + 1); y++)
        for (let z = Math.max(0, cz - 1); z <= Math.min(g.z - 1, cz + 1); z++)
          for (let x = Math.max(0, cx - 1); x <= Math.min(g.x - 1, cx + 1); x++) out.add(store.chunkIndex(x, y, z));
    }
  }
  return [...out].sort((a, b) => a - b);
}

// ---------------------------------------------------------------------------------------------
// Regions

/** One region's batched meshes: every member chunk's quads, in ascending chunk order. */
export interface RegionBatch {
  readonly region: number;
  readonly rx: number;
  readonly rz: number;
  readonly fine: BlockMesh;
  readonly coarse: BlockMesh;
}

/** Mesh-generation cost, kept apart from upload and draws. */
export interface RegionStats {
  /** Chunks meshed since construction. */
  chunksMeshed: number;
  /** Milliseconds spent meshing chunks. */
  meshMillis: number;
  /** The slowest single chunk, and the last one. */
  maxChunkMillis: number;
  lastChunkMillis: number;
  /** Milliseconds spent concatenating chunk meshes into region batches. */
  batchMillis: number;
}

export interface BlockRegionsOptions {
  /** Called after each chunk is meshed, with its index and time in milliseconds. */
  readonly onChunk?: (index: number, millis: number) => void;
  /** Clock in milliseconds; performance.now by default. */
  readonly now?: () => number;
}

/** The part of a publication the regions read. */
export type RegionPublication = Pick<BlockPublication, "kind" | "store" | "previous" | "changedChunks" | "changedCells" | "changedSnow">;

const clock = (): number => (typeof performance === "undefined" ? Date.now() : performance.now());

/**
 * Per-chunk mesh cache and remesh queue, grouped into render regions of REGION_CHUNKS x
 * REGION_CHUNKS chunk columns (every layer). No Three.js: render/terrain-lod.ts uploads the
 * batches it returns.
 *
 * - A baseline, or a publication that does not follow the current store, replaces everything:
 *   pending work and cached meshes are dropped, every present chunk is queued, and regions are
 *   released as soon as all their chunks are meshed (visible ones first when a priority is given).
 * - Any other publication queues the chunks `dirtyChunks` names; duplicates coalesce. Its regions
 *   are released together once the queue is empty, so an edit that spans a region boundary never
 *   shows half applied.
 * - Every job meshes against the newest store.
 */
export class BlockRegions {
  readonly stats: RegionStats = { chunksMeshed: 0, meshMillis: 0, maxChunkMillis: 0, lastChunkMillis: 0, batchMillis: 0 };
  readonly #looks: BlockLooks;
  readonly #onChunk: ((index: number, millis: number) => void) | undefined;
  readonly #now: () => number;
  #store: BlockStore | undefined;
  #cache: (ChunkMeshes | undefined)[] = [];
  readonly #dirty = new Set<number>();
  /** Pending chunks per region. */
  #regionDirty = new Int32Array(0);
  /** Regions to release. */
  readonly #touched = new Set<number>();
  /** True from a replacement until its queue first empties: release regions one by one. */
  #progressive = false;
  #grid = { x: 0, z: 0 };

  constructor(looks: BlockLooks, options: BlockRegionsOptions = {}) {
    this.#looks = looks;
    this.#onChunk = options.onChunk;
    this.#now = options.now ?? clock;
  }

  /** The newest published store. */
  get store(): BlockStore | undefined {
    return this.#store;
  }

  /** Chunks queued for meshing. */
  get pending(): number {
    return this.#dirty.size;
  }

  /** Regions along x and z. */
  get regionGrid(): Readonly<{ x: number; z: number }> {
    return this.#grid;
  }

  /** The region holding chunk `index`. */
  regionOf(index: number): number {
    const g = this.#store!.chunkGrid;
    const cx = index % g.x;
    const cz = Math.floor(index / g.x) % g.z;
    return Math.floor(cx / REGION_CHUNKS) + this.#grid.x * Math.floor(cz / REGION_CHUNKS);
  }

  /** Queues the work a publication needs. Returns "replace" when every region is rebuilt. */
  publish(pub: RegionPublication): "replace" | "update" {
    const prev = this.#store;
    const replace = pub.kind === "baseline" || prev === undefined || pub.previous !== prev || !sameVolume(prev, pub.store);
    this.#store = pub.store;
    if (replace) {
      const s = pub.store;
      this.#grid = { x: Math.ceil(s.chunkGrid.x / REGION_CHUNKS), z: Math.ceil(s.chunkGrid.z / REGION_CHUNKS) };
      this.#cache = new Array<ChunkMeshes | undefined>(s.chunkCount).fill(undefined);
      this.#dirty.clear();
      this.#touched.clear();
      this.#regionDirty = new Int32Array(this.#grid.x * this.#grid.z);
      for (let i = 0; i < s.chunkCount; i++) if (s.isPresent(i)) this.#queue(i);
      for (let r = 0; r < this.#regionDirty.length; r++) this.#touched.add(r);
      this.#progressive = true;
      return "replace";
    }
    for (const c of dirtyChunks(pub.store, pub)) this.#queue(c);
    return "update";
  }

  /** Drops the store, the cache and all pending work. */
  clear(): void {
    this.#store = undefined;
    this.#cache = [];
    this.#dirty.clear();
    this.#touched.clear();
    this.#regionDirty = new Int32Array(0);
    this.#grid = { x: 0, z: 0 };
    this.#progressive = false;
  }

  /**
   * Meshes queued chunks, lowest `priority` first (then by index), until `budgetMillis` has passed;
   * at least one chunk is meshed when any is queued. Returns the regions ready to draw, ascending.
   */
  process(budgetMillis: number, priority?: (index: number) => number): RegionBatch[] {
    const store = this.#store;
    if (store === undefined) return [];
    const start = this.#now();
    if (this.#dirty.size > 0) {
      let order = [...this.#dirty];
      if (priority !== undefined) {
        const key = new Map(order.map((i) => [i, priority(i)]));
        order.sort((a, b) => key.get(a)! - key.get(b)! || a - b);
      } else order.sort((a, b) => a - b);
      for (const i of order) {
        const t = this.#now();
        const m = meshChunk(store, i, this.#looks);
        const ms = this.#now() - t;
        this.#cache[i] = m.fine.quadCount === 0 ? undefined : m;
        this.#dirty.delete(i);
        this.#regionDirty[this.regionOf(i)]!--;
        const st = this.stats;
        st.chunksMeshed++;
        st.meshMillis += ms;
        st.lastChunkMillis = ms;
        if (ms > st.maxChunkMillis) st.maxChunkMillis = ms;
        this.#onChunk?.(i, ms);
        if (this.#now() - start >= budgetMillis) break;
      }
    }
    const ready: number[] = [];
    if (this.#progressive) {
      for (const r of this.#touched) if (this.#regionDirty[r] === 0) ready.push(r);
    } else if (this.#dirty.size === 0) ready.push(...this.#touched);
    if (this.#dirty.size === 0) this.#progressive = false;
    ready.sort((a, b) => a - b);
    const t = this.#now();
    const out = ready.map((r) => {
      this.#touched.delete(r);
      return this.#batch(store, r);
    });
    this.stats.batchMillis += this.#now() - t;
    return out;
  }

  #queue(i: number): void {
    if (this.#dirty.has(i)) return;
    this.#dirty.add(i);
    const r = this.regionOf(i);
    this.#regionDirty[r]!++;
    this.#touched.add(r);
  }

  #batch(store: BlockStore, region: number): RegionBatch {
    const g = store.chunkGrid;
    const rx = region % this.#grid.x;
    const rz = Math.floor(region / this.#grid.x);
    const fine: BlockMesh[] = [];
    const coarse: BlockMesh[] = [];
    for (let cy = 0; cy < g.y; cy++)
      for (let cz = rz * REGION_CHUNKS; cz < Math.min(g.z, (rz + 1) * REGION_CHUNKS); cz++)
        for (let cx = rx * REGION_CHUNKS; cx < Math.min(g.x, (rx + 1) * REGION_CHUNKS); cx++) {
          const m = this.#cache[store.chunkIndex(cx, cy, cz)];
          if (m === undefined) continue;
          fine.push(m.fine);
          coarse.push(m.coarse);
        }
    return { region, rx, rz, fine: concat(fine), coarse: concat(coarse) };
  }
}

/** One mesh holding every quad of `parts`, in order. */
export function concat(parts: readonly BlockMesh[]): BlockMesh {
  if (parts.length === 0) return EMPTY_MESH;
  if (parts.length === 1) return parts[0]!;
  let n = 0;
  for (const p of parts) n += p.quadCount;
  const positions = new Float32Array(n * 12);
  const colors = new Float32Array(n * 12);
  const tones = new Uint16Array(n);
  const faces = new Uint8Array(n);
  const bounds = emptyBounds();
  let q = 0;
  for (const p of parts) {
    positions.set(p.positions, q * 12);
    colors.set(p.colors, q * 12);
    tones.set(p.tones, q);
    faces.set(p.faces, q);
    for (let k = 0; k < 3; k++) {
      bounds[k] = Math.min(bounds[k]!, p.bounds[k]!);
      bounds[k + 3] = Math.max(bounds[k + 3]!, p.bounds[k + 3]!);
    }
    q += p.quadCount;
  }
  return { positions, colors, tones, faces, quadCount: n, bounds };
}

function sameVolume(a: BlockStore, b: BlockStore): boolean {
  const p = a.volume, q = b.volume;
  return (
    p.origin.x === q.origin.x && p.origin.y === q.origin.y && p.origin.z === q.origin.z &&
    p.blockMeters === q.blockMeters && p.size.x === q.size.x && p.size.y === q.size.y && p.size.z === q.size.z
  );
}

/** Block coordinates of a chunk's minimum corner. */
export function chunkOrigin(store: BlockStore, index: number): BlockPos {
  const g = store.chunkGrid;
  return { x: (index % g.x) * N, y: Math.floor(index / (g.x * g.z)) * N, z: (Math.floor(index / g.x) % g.z) * N };
}
