import { CHUNK_CELLS, CHUNK_SIZE, type BlockPos, type BlockRules, type WaterBody } from "@symbios/contracts";
import type { BlockPublication } from "./sync.ts";
import type { BlockStore, CellBody } from "./store.ts";

// Spatial queries over a verified BlockStore. No Three.js: positions are world metres or block
// coordinates. Solid means a ground, building or bedrock material. Fluid materials are liquids;
// a water body's region holds cells of its anchor's liquid only (plan 5, L2).

const AIR = 0;
const SOLID = 1;
const FLUID = 2;

/** An exposed solid top: a solid block whose block above is not solid. */
export interface SolidHit {
  /** Block coordinates of the solid block. */
  readonly block: BlockPos;
  /** World Y of the block's top face, in metres. */
  readonly topY: number;
  /** Material index of the block. */
  readonly material: number;
}

/** Cost and size of the last label pass, for Task 8's measurements. */
export interface GroundStats {
  /** True when only the bodies a publication touched were relabelled. */
  readonly incremental: boolean;
  /**
   * True when an incremental pass gave up (`#follow` could not place a cell, or ordinals ran out)
   * and every body was labelled again (T10 M5). The scene records it as a `ground fallback`
   * measure; 0 such Grounds over the full breach replay.
   */
  readonly fallback: boolean;
  /** Milliseconds spent labelling water bodies. */
  readonly labelMillis: number;
  /** Water cells labelled. */
  readonly labeledCells: number;
  /** Bodies flood-filled in this pass. */
  readonly bodiesLabelled: number;
  /** Chunks holding at least one labelled cell, after the pass. */
  readonly labeledChunks: number;
  /** Fluid cells in a changed chunk that no body's region claims (an authority inconsistency). */
  readonly unlabeledWater: number;
  /**
   * Cells whose label this pass wrote: flooded, set from an edit's named bodies, renamed by a
   * merge, or cleared (plan 5, V1). Zero for a Ground that adopted verified labels.
   */
  readonly relabelledCells: number;
  /**
   * Cells the pass's floods and component searches entered, whether or not their label changed:
   * the work behind `relabelledCells` (T10 M2). Equal to `labeledCells` for a full or partial
   * relabel, zero for an adopted Ground.
   */
  readonly visitedCells: number;
}

const NO_COLUMN = -1;
const MAX_ORDINAL = 0xffff;
const now = (): number => (typeof performance === "undefined" ? Date.now() : performance.now());

/**
 * Read-only spatial queries shared by every viewer consumer. Immutable once built: `update`
 * returns the Ground for a new publication and leaves this one valid for its own store.
 *
 * - `supportBelow` finds the nearest exposed solid top at or below a probe (a creature under a
 *   bridge gets the bank, not the deck). The top water cell of a frozen body counts as a solid
 *   top (ice, W2.1: the kernel lets creatures stand on it); `exterior` and `solidAt` do not.
 * - `exterior` finds the highest exposed solid top of a column (sun bounds, scatter).
 * - `solidAt` says whether one block is solid.
 * - `waterAtCell` finds the body whose region (six-connected cells of its liquid from its anchor
 *   and pending seeds, across chunks) holds a block.
 *
 * Queries outside the volume in x or z, below its floor, or with no matching cell return undefined.
 * A probe above the volume's ceiling is allowed: it scans down from the top block.
 */
export class Ground {
  readonly store: BlockStore;
  readonly stats: GroundStats;
  readonly #rules: BlockRules;
  readonly #category: Uint8Array;
  /** Per chunk column: 256 cached exterior block heights (NO_COLUMN without one), or undefined until first asked. */
  readonly #columns: readonly (Int16Array | undefined)[];
  /** Per chunk: body ordinal of each cell (0 = none), allocated when a chunk holds water. */
  readonly #labels: readonly (Uint16Array | undefined)[];
  /** Chunks each body ordinal labels. */
  readonly #bodyChunks: ReadonlyMap<number, readonly number[]>;
  readonly #ordinals: ReadonlyMap<string, number>;
  readonly #ids: readonly string[]; // index = ordinal
  readonly #bodies: ReadonlyMap<string, WaterBody>;
  /** Whether any body is frozen: only then does `supportBelow` look for ice. */
  readonly #frozen: boolean;
  /**
   * The chunks, ascending, whose labels an incremental pass (`#follow`, or `#relabel` over the
   * changed chunks' bodies) wrote: a consumer that draws per body rebuilds them, since a cut-off
   * part relabelled between two bodies whose surfaces did not change still changes which body
   * draws it (T10 M8). Empty for a Ground that is not incremental (`stats.incremental` false: a
   * full build, an adopted one, or the fallback when `#follow` gives up), whose consumers rebuild
   * everything.
   */
  readonly relabelledChunks: readonly number[];

  private constructor(
    store: BlockStore,
    rules: BlockRules,
    category: Uint8Array,
    columns: readonly (Int16Array | undefined)[],
    labels: readonly (Uint16Array | undefined)[],
    bodyChunks: ReadonlyMap<number, readonly number[]>,
    ordinals: ReadonlyMap<string, number>,
    ids: readonly string[],
    stats: GroundStats,
    relabelledChunks: readonly number[] = [],
  ) {
    this.store = store;
    this.#rules = rules;
    this.#category = category;
    this.#columns = columns;
    this.#labels = labels;
    this.#bodyChunks = bodyChunks;
    this.#ordinals = ordinals;
    this.#ids = ids;
    this.#bodies = new Map(store.water.map((b) => [b.id, b]));
    this.#frozen = store.water.some((b) => b.frozen === true);
    this.stats = stats;
    this.relabelledChunks = relabelledChunks;
  }

  /**
   * Builds the Ground of a verified store. A store built from a full download carries the water
   * regions its verification labelled, which are adopted as they are; any other store has every
   * water body labelled once.
   */
  static fromStore(store: BlockStore, rules: BlockRules): Ground {
    return Ground.#build(store, rules, false);
  }

  /** fromStore, with `stats.fallback` set as given. */
  static #build(store: BlockStore, rules: BlockRules, fallback: boolean): Ground {
    const category = categories(store, rules);
    const verified = store.verifiedWaterLabels;
    if (verified !== undefined) return Ground.#adopt(store, rules, category, verified, fallback);
    const g = new Ground(
      store, rules, category,
      new Array<Int16Array | undefined>(store.chunkGrid.x * store.chunkGrid.z).fill(undefined),
      new Array<Uint16Array | undefined>(store.chunkCount).fill(undefined),
      new Map(), new Map(), [""],
      { incremental: false, fallback, labelMillis: 0, labeledCells: 0, bodiesLabelled: 0, labeledChunks: 0, unlabeledWater: 0, relabelledCells: 0, visitedCells: 0 },
    );
    return g.#relabel(store, undefined, undefined, fallback);
  }

  /**
   * The Ground of a store whose verification labelled every water cell k + 1 for `water[k]`, the
   * ordinals a full relabel assigns. The label arrays are shared, never written: a later relabel
   * copies a chunk before writing it.
   */
  static #adopt(store: BlockStore, rules: BlockRules, category: Uint8Array, labels: readonly (Uint16Array | undefined)[], fallback: boolean): Ground {
    const t0 = now();
    if (labels.length !== store.chunkCount) throw new Error(`water labels cover ${labels.length} chunks, the store has ${store.chunkCount}`);
    const ids = ["", ...store.water.map((b) => b.id)];
    const ordinals = new Map(store.water.map((b, k) => [b.id, k + 1]));
    const chunksOf: number[][] = ids.map(() => []);
    const last = new Int32Array(ids.length).fill(-1);
    let cells = 0;
    let labeledChunks = 0;
    for (let c = 0; c < labels.length; c++) {
      const l = labels[c];
      if (l === undefined) continue;
      labeledChunks++;
      for (let i = 0; i < CHUNK_CELLS; i++) {
        const ord = l[i]!;
        if (ord === 0) continue;
        cells++;
        if (last[ord] !== c) {
          last[ord] = c;
          chunksOf[ord]!.push(c);
        }
      }
    }
    const bodyChunks = new Map<number, readonly number[]>();
    for (let ord = 1; ord < ids.length; ord++) bodyChunks.set(ord, chunksOf[ord]!);
    return new Ground(
      store, rules, category,
      new Array<Int16Array | undefined>(store.chunkGrid.x * store.chunkGrid.z).fill(undefined),
      labels.slice(), bodyChunks, ordinals, ids,
      { incremental: false, fallback, labelMillis: now() - t0, labeledCells: cells, bodiesLabelled: 0, labeledChunks, unlabeledWater: 0, relabelledCells: 0, visitedCells: 0 },
    );
  }

  /**
   * The Ground for a publication of the sync. A baseline, or a publication that does not follow
   * this Ground's store, rebuilds everything.
   *
   * - An edit that lists its cells and the bodies they were made liquid for is labelled per cell
   *   (`#follow`, plan 5, V1): no body is flooded unless it is new, and a cell that cannot be placed
   *   that way labels everything again (`stats.fallback`).
   * - Any other publication (a reload) invalidates the columns above changed chunks and floods the
   *   bodies that changed, or that are labelled in or beside a changed chunk.
   */
  update(pub: BlockPublication): Ground {
    if (pub.kind === "baseline" || pub.previous !== this.store || !sameVolume(pub.store, this.store)) {
      return Ground.fromStore(pub.store, this.#rules);
    }
    if (pub.kind === "edit" && pub.changedCells !== undefined && pub.cellBodies !== undefined) {
      return this.#follow(pub.store, pub.changedCells, pub.cellBodies, pub.changedChunks) ?? Ground.#build(pub.store, this.#rules, true);
    }
    return this.#relabel(pub.store, pub.changedChunks, pub.changedBodies);
  }

  /**
   * Whether `pub`, an edit of this Ground's store, moved only liquid (plan 5, V5): every cell it
   * wrote is non-solid before and after (air or a liquid, becoming air or a liquid) unless its
   * material is unchanged, every wet bit is unchanged, and no prop was cleared or restored. Such
   * an edit changes no terrain mesh, no exterior column and no shadow caster. A solid that
   * becomes another solid is never one: its look changes.
   */
  movesOnlyLiquid(pub: Pick<BlockPublication, "kind" | "store" | "previous" | "changedCells" | "changedScenery">): boolean {
    if (pub.kind !== "edit" || pub.previous !== this.store || pub.changedCells === undefined || pub.changedScenery.length > 0) return false;
    const a = this.store, b = pub.store;
    if (a.plants !== b.plants) return false;
    return pub.changedCells.every((p) => {
      const was = a.materialAt(p), is = b.materialAt(p);
      const solid = this.#category[was] === SOLID || this.#category[is] === SOLID;
      return (!solid || was === is) && a.wetAt(p) === b.wetAt(p);
    });
  }

  /** The chunks, ascending, that hold a labelled cell of body `id`; empty for a body the store lacks. */
  bodyChunks(id: string): readonly number[] {
    const ord = this.#ordinals.get(id);
    return ord === undefined ? [] : (this.#bodyChunks.get(ord) ?? []);
  }

  /** Configured spill head for a verified liquid cell, in millimetres. */
  spillHeadMm(at: BlockPos): number | undefined {
    return this.#rules.materials[this.store.materialAt(at)]?.liquid?.spillHeadMm;
  }

  /**
   * The nearest exposed solid top at or below `y`, in the column holding (x, z), or undefined.
   * A solid block whose top lies above the probe is skipped, so a probe inside a block finds the
   * next exposed top below it.
   */
  supportBelow(x: number, y: number, z: number): SolidHit | undefined {
    const v = this.store.volume;
    const bm = v.blockMeters;
    const bx = Math.floor((x - v.origin.x) / bm);
    const bz = Math.floor((z - v.origin.z) / bm);
    const s = v.size;
    if (!Number.isFinite(y) || !Number.isFinite(bx) || !Number.isFinite(bz) || bx < 0 || bz < 0 || bx >= s.x || bz >= s.z) return undefined;
    // Cells whose top is at or below y: index <= floor((y - origin) / bm) - 1.
    const rel = Math.floor((y - v.origin.y) / bm) - 1;
    if (rel < 0) return undefined;
    const start = Math.min(rel, s.y - 1);
    const above = start + 1 < s.y && this.#cat(bx, start + 1, bz) === SOLID;
    const by = this.#scan(bx, bz, start, above);
    if (this.#frozen) {
      // Ice: the first water cell down the column that has no water above it. Open water ends the
      // search (the creature wades to the bed); a frozen body's top cell is the floor, but for a hole in its ice.
      for (let y = start; y > by; y--) {
        if (this.#cat(bx, y, bz) !== FLUID) continue;
        if (y + 1 < s.y && this.#cat(bx, y + 1, bz) === FLUID) continue;
        const body = this.waterAtCell({ x: bx, y, z: bz });
        if (body?.frozen === true && !body.holes?.some((h) => h.x === bx && h.y === y && h.z === bz)) return this.#hit(bx, y, bz);
        break;
      }
    }
    return by < 0 ? undefined : this.#hit(bx, by, bz);
  }

  /** The block immediately behind a drawn face, including walls and the underside of a roof. */
  solidAtFace(point: { x: number; y: number; z: number }, normal: { x: number; y: number; z: number }): BlockPos | undefined {
    const { origin, blockMeters: b } = this.store.volume;
    const inside = b * 1e-4;
    const p = { x: Math.floor((point.x - normal.x * inside - origin.x) / b),
      y: Math.floor((point.y - normal.y * inside - origin.y) / b),
      z: Math.floor((point.z - normal.z * inside - origin.z) / b) };
    return this.solidAt(p) ? p : undefined;
  }

  /** The supporting bed behind a terrain ray hit. A side face belongs to its
   * contiguous solid stack; a ceiling hit selects the bed in the space beneath. */
  supportAtFace(point: { x: number; y: number; z: number }, normal: { x: number; y: number; z: number }): BlockPos | undefined {
    if (normal.y < -0.5) return this.supportBelow(point.x, point.y, point.z)?.block;
    const p = this.solidAtFace(point, normal);
    if (!p) return undefined;
    while (this.solidAt({ ...p, y: p.y + 1 })) p.y++;
    return p;
  }

  /** Cycle from deck to bed, wrapping to the exterior once the bottom bed is reached. */
  nextLayer(bed: BlockPos): BlockPos | undefined {
    const { origin, blockMeters: b } = this.store.volume;
    const x = origin.x + (bed.x + 0.5) * b, z = origin.z + (bed.z + 0.5) * b;
    const other = this.supportBelow(x, origin.y + bed.y * b, z) ?? this.exterior(x, z);
    return other && other.block.y !== bed.y ? other.block : undefined;
  }

  /** The highest exposed solid top in the column holding (x, z), or undefined. */
  exterior(x: number, z: number): SolidHit | undefined {
    const v = this.store.volume;
    const bm = v.blockMeters;
    const bx = Math.floor((x - v.origin.x) / bm);
    const bz = Math.floor((z - v.origin.z) / bm);
    const s = v.size;
    if (!Number.isFinite(bx) || !Number.isFinite(bz) || bx < 0 || bz < 0 || bx >= s.x || bz >= s.z) return undefined;
    const by = this.exteriorColumns(bx >> 4, bz >> 4)[(bx & 15) + CHUNK_SIZE * (bz & 15)]!;
    return by < 0 ? undefined : this.#hit(bx, by, bz);
  }

  /**
   * The exterior block y (the highest solid block) of each of the 256 columns of chunk column
   * (cx, cz), at `x + 16 z` within it, or -1 for a column without one. Filled in one pass per
   * chunk column on first use and cached; treat it as read-only.
   */
  exteriorColumns(cx: number, cz: number): Int16Array {
    const g = this.store.chunkGrid;
    const col = cx + g.x * cz;
    let heights = this.#columns[col];
    if (heights === undefined) {
      heights = this.#fillColumns(cx, cz);
      (this.#columns as (Int16Array | undefined)[])[col] = heights;
    }
    return heights;
  }

  /**
   * The y of the highest solid block in the volume, or -1 without one. Scans chunk layers from the
   * top and stops at the first layer that holds a solid block, so it fills no column.
   */
  highestSolid(): number {
    const store = this.store;
    const g = store.chunkGrid;
    const layer = CHUNK_SIZE * CHUNK_SIZE;
    for (let cy = g.y - 1; cy >= 0; cy--) {
      let top = -1;
      for (let cz = 0; cz < g.z; cz++)
        for (let cx = 0; cx < g.x; cx++) {
          const c = store.chunk(store.chunkIndex(cx, cy, cz));
          if (c.cells === undefined) {
            if (this.#category[c.uniform!] === SOLID) return cy * CHUNK_SIZE + CHUNK_SIZE - 1;
            continue;
          }
          const cells = c.cells;
          for (let y = CHUNK_SIZE - 1; y > top; y--) {
            let found = false;
            for (let k = layer * y; k < layer * (y + 1); k++)
              if (this.#category[cells[k]!] === SOLID) {
                found = true;
                break;
              }
            if (found) {
              top = y;
              break;
            }
          }
        }
      if (top >= 0) return cy * CHUNK_SIZE + top;
    }
    return -1;
  }

  /** Scans a chunk column from the top: uniform chunks are crossed whole, others a column at a time. */
  #fillColumns(cx: number, cz: number): Int16Array {
    const store = this.store;
    const columns = CHUNK_SIZE * CHUNK_SIZE;
    const heights = new Int16Array(columns).fill(NO_COLUMN);
    let open = columns;
    for (let cy = store.chunkGrid.y - 1; cy >= 0 && open > 0; cy--) {
      const c = store.chunk(store.chunkIndex(cx, cy, cz));
      const low = cy * CHUNK_SIZE;
      if (c.cells === undefined) {
        if (this.#category[c.uniform!] !== SOLID) continue;
        for (let k = 0; k < columns; k++) if (heights[k] === NO_COLUMN) heights[k] = low + CHUNK_SIZE - 1;
        break;
      }
      const cells = c.cells;
      for (let k = 0; k < columns; k++) {
        if (heights[k] !== NO_COLUMN) continue;
        for (let y = CHUNK_SIZE - 1; y >= 0; y--) {
          if (this.#category[cells[k + columns * y]!] === SOLID) {
            heights[k] = low + y;
            open--;
            break;
          }
        }
      }
    }
    return heights;
  }

  /** The water body whose region holds the block `pos`, or undefined (not water, or outside). */
  waterAtCell(pos: BlockPos): WaterBody | undefined {
    if (!this.store.contains(pos)) return undefined;
    if (this.#cat(pos.x, pos.y, pos.z) !== FLUID) return undefined;
    const labels = this.#labels[this.store.chunkIndex(pos.x >> 4, pos.y >> 4, pos.z >> 4)];
    if (labels === undefined) return undefined;
    const ord = labels[cellIn(pos.x, pos.y, pos.z)]!;
    return ord === 0 ? undefined : this.#bodies.get(this.#ids[ord]!);
  }

  /**
   * The water labels of chunk `index`, one per cell: 0 for a cell in no body's region, otherwise an
   * ordinal that `labelBody` names. Only water cells carry one. Undefined for a chunk without
   * labelled water. Read-only: a fast path for consumers that sweep whole chunks.
   */
  waterLabels(index: number): Uint16Array | undefined {
    return this.#labels[index];
  }

  /** The number of label ordinals in use, plus one (0 is "no body"). */
  get labelOrdinals(): number {
    return this.#ids.length;
  }

  /** The body a water label ordinal names, or undefined (0, or a body that no longer exists). */
  labelBody(ordinal: number): WaterBody | undefined {
    const id = this.#ids[ordinal];
    return id === undefined || id === "" ? undefined : this.#bodies.get(id);
  }

  /** True when the block `pos` is inside the volume and made of a solid (ground, building or bedrock) material. */
  solidAt(pos: BlockPos): boolean {
    return this.store.contains(pos) && this.#cat(pos.x, pos.y, pos.z) === SOLID;
  }

  #hit(bx: number, by: number, bz: number): SolidHit {
    const v = this.store.volume;
    return {
      block: { x: bx, y: by, z: bz },
      topY: v.origin.y + (by + 1) * v.blockMeters,
      material: this.store.materialAt({ x: bx, y: by, z: bz }),
    };
  }

  /** Category of an in-volume block. */
  #cat(x: number, y: number, z: number): number {
    return this.#category[materialIn(this.store, x, y, z)]!;
  }

  /**
   * Scans column (bx, bz) downward from block `start` for the first exposed solid block and
   * returns its y, or -1. `aboveSolid` says whether the block above `start` is solid. Uniform
   * chunks are crossed without reading cells.
   */
  #scan(bx: number, bz: number, start: number, aboveSolid: boolean): number {
    const store = this.store;
    let above = aboveSolid;
    let y = start;
    while (y >= 0) {
      const cy = y >> 4;
      const c = store.chunk(store.chunkIndex(bx >> 4, cy, bz >> 4));
      const low = cy << 4;
      if (c.cells === undefined) {
        const cat = this.#category[c.uniform!]!;
        if (cat !== SOLID) above = false;
        else if (!above) return y; // the first block visited of a uniform solid chunk is exposed
        else above = true;
        y = low - 1;
        continue;
      }
      const base = (bx & 15) + CHUNK_SIZE * (bz & 15);
      for (; y >= low; y--) {
        const solid = this.#category[c.cells[base + CHUNK_SIZE * CHUNK_SIZE * (y & 15)]!]! === SOLID;
        if (solid && !above) return y;
        above = solid;
      }
    }
    return -1;
  }

  /** Builds the Ground of `next` from this one's caches; `changed*` undefined means everything. */
  #relabel(next: BlockStore, changedChunks: readonly number[] | undefined, changedBodies: readonly string[] | undefined, fallback = false): Ground {
    const t0 = now();
    const full = changedChunks === undefined || changedBodies === undefined;
    const g = next.chunkGrid;
    // Columns: drop every chunk column above or below a changed chunk.
    const columns = this.#columns.slice();
    if (full) columns.fill(undefined);
    else {
      for (const c of changedChunks) columns[(c % g.x) + g.x * (Math.floor(c / g.x) % g.z)] = undefined;
    }

    const labels = full ? new Array<Uint16Array | undefined>(next.chunkCount).fill(undefined) : this.#labels.slice();
    const bodyChunks = new Map(full ? [] : this.#bodyChunks);
    const ordinals = new Map(full ? [] : this.#ordinals);
    const ids = full ? [""] : this.#ids.slice();
    const own = new Set<number>();

    // Which bodies to flood again.
    const redo = new Set<string>();
    if (full) for (const b of next.water) redo.add(b.id);
    else {
      for (const id of changedBodies) redo.add(id);
      const seen = new Set<number>();
      const collect = (chunk: number): void => {
        if (chunk < 0 || chunk >= next.chunkCount || seen.has(chunk)) return;
        seen.add(chunk);
        const cells = this.#labels[chunk];
        if (cells === undefined) return;
        const ords = new Set<number>();
        for (let i = 0; i < CHUNK_CELLS; i++) if (cells[i] !== 0) ords.add(cells[i]!);
        for (const o of ords) redo.add(this.#ids[o]!);
      };
      for (const c of changedChunks) {
        collect(c);
        const cx = c % g.x, cz = Math.floor(c / g.x) % g.z, cy = Math.floor(c / (g.x * g.z));
        if (cx > 0) collect(c - 1);
        if (cx < g.x - 1) collect(c + 1);
        if (cz > 0) collect(c - g.x);
        if (cz < g.z - 1) collect(c + g.x);
        if (cy > 0) collect(c - g.x * g.z);
        if (cy < g.y - 1) collect(c + g.x * g.z);
      }
    }

    // Chunks whose labels this pass wrote: those cleared below and those flooded.
    const written = new Set<number>();
    // Clear the old labels of every body being redone, and of bodies that no longer exist.
    if (!full) {
      const live = new Set(next.water.map((b) => b.id));
      for (const [id, ord] of this.#ordinals) {
        if (!redo.has(id) && live.has(id)) continue;
        for (const chunk of this.#bodyChunks.get(ord) ?? []) {
          let cells = labels[chunk]!;
          if (!own.has(chunk)) {
            cells = cells.slice();
            labels[chunk] = cells;
            own.add(chunk);
          }
          for (let i = 0; i < CHUNK_CELLS; i++) if (cells[i] === ord) cells[i] = 0;
          written.add(chunk);
        }
        bodyChunks.delete(ord);
        if (!live.has(id)) ordinals.delete(id);
      }
    }

    // Ordinals for new bodies; a pass that runs out of ordinals starts over.
    for (const b of next.water) {
      if (ordinals.has(b.id)) continue;
      if (ids.length > MAX_ORDINAL) {
        if (full) throw new Error(`more than ${MAX_ORDINAL} water bodies`);
        return Ground.#build(next, this.#rules, true);
      }
      ordinals.set(b.id, ids.length);
      ids.push(b.id);
    }

    const flood = new Flooder(next, this.#category, labels, own);
    let cells = 0;
    let bodiesLabelled = 0;
    for (const b of next.water) {
      if (!redo.has(b.id)) continue;
      const ord = ordinals.get(b.id)!;
      const touched = flood.run([b.anchor, ...(b.pending ?? [])], ord);
      bodiesLabelled++;
      cells += flood.count;
      bodyChunks.set(ord, touched);
      for (const c of touched) written.add(c);
    }

    return new Ground(next, this.#rules, this.#category, columns, labels, bodyChunks, ordinals, ids, {
      incremental: !full,
      fallback,
      labelMillis: now() - t0,
      labeledCells: cells,
      bodiesLabelled,
      labeledChunks: countLabelled(labels),
      unlabeledWater: full ? 0 : unlabeledIn(next, this.#category, labels, changedChunks),
      relabelledCells: cells,
      visitedCells: cells,
    }, full ? [] : [...written].sort((a, b) => a - b));
  }

  /**
   * The Ground of an edit of this Ground's store, labelled from the cells it wrote (plan 5, V1).
   * Only cells the edit touched, the cells of bodies it removed and the regions of bodies it added
   * are read:
   *
   * - A written cell that is no longer liquid loses its label. One the edit made liquid takes the
   *   label of the body its write named, when that body still exists.
   * - A new body (a split's, a pour's) is flooded from its anchor and pending seeds over its
   *   liquid, whatever those cells were labelled: after the edit its region is exactly its cells.
   * - The rest of a removed body, and a cell written for a body the edit does not keep (a claimant
   *   a merge absorbed), join the live body their component touches: a merge renames the
   *   absorbed body's cells within its own chunks, and never floods the survivor.
   * - A part of a live body that a written cell joins to another body was cut off from its own
   *   (a split whose new body a merge took within the step): it can reach neither its body's
   *   anchor nor a pending seed, and takes the written cell's body.
   *
   * Returns undefined when a liquid cell cannot be placed so, when a write makes a cell liquid
   * without naming a body (I19), or when ordinals run out.
   */
  #follow(next: BlockStore, written: readonly BlockPos[], cellBodies: readonly CellBody[], changedChunks: readonly number[]): Ground | undefined {
    const t0 = now();
    const f = new FollowEdit(this.store, next, this.#category, this.#labels, this.#ordinals, this.#ids, this.#columns);
    if (!f.addFresh()) return undefined;
    if (!f.writeCells(written, cellBodies)) return undefined;
    f.floodFresh();
    f.collectRemoved(this.#bodyChunks);
    if (!f.placeOrphans()) return undefined;
    if (!f.joinCutOffParts(written)) return undefined;
    const bodyChunks = f.bodyChunks(this.#labels, this.#bodyChunks);
    const labels = f.labels.labels;
    return new Ground(next, this.#rules, this.#category, f.columns, labels, bodyChunks, f.ordinals, f.ids, {
      incremental: true,
      fallback: false,
      labelMillis: now() - t0,
      labeledCells: f.labels.changed.size,
      bodiesLabelled: f.fresh.length,
      labeledChunks: countLabelled(labels),
      unlabeledWater: unlabeledIn(next, this.#category, labels, changedChunks),
      relabelledCells: f.labels.changed.size,
      visitedCells: f.visited,
    }, [...f.labels.touched].sort((a, b) => a - b));
  }
}

/** The chunk labels holding at least one labelled cell. */
function countLabelled(labels: readonly (Uint16Array | undefined)[]): number {
  let n = 0;
  for (const l of labels) if (l !== undefined) n++;
  return n;
}

/** Fluid cells of `changed` chunks of `store` that no label claims: an authority inconsistency. */
function unlabeledIn(store: BlockStore, category: Uint8Array, labels: readonly (Uint16Array | undefined)[], changed: readonly number[]): number {
  let n = 0;
  for (const c of changed) {
    const chunk = store.chunk(c);
    if (chunk.cells === undefined && category[chunk.uniform!] !== FLUID) continue;
    const l = labels[c];
    for (let i = 0; i < CHUNK_CELLS; i++) {
      const m = chunk.cells === undefined ? chunk.uniform! : chunk.cells[i]!;
      if (category[m] === FLUID && (l === undefined || l[i] === 0)) n++;
    }
  }
  return n;
}

/** The index of block (x, y, z) within its chunk: x fastest, then z, then y. */
const cellIn = (x: number, y: number, z: number): number => (x & 15) + CHUNK_SIZE * ((z & 15) + CHUNK_SIZE * (y & 15));

/** The material of block (x, y, z), inside the volume of `store`. */
function materialIn(store: BlockStore, x: number, y: number, z: number): number {
  const c = store.chunk(store.chunkIndex(x >> 4, y >> 4, z >> 4));
  return c.cells === undefined ? c.uniform! : c.cells[cellIn(x, y, z)]!;
}

/** Volume indices, x + sx·(z + sz·y), and chunk arithmetic over one volume. */
class Grid {
  readonly sx: number;
  readonly sy: number;
  readonly sz: number;
  readonly #store: BlockStore;

  constructor(store: BlockStore) {
    this.#store = store;
    this.sx = store.volume.size.x;
    this.sy = store.volume.size.y;
    this.sz = store.volume.size.z;
  }

  index(x: number, y: number, z: number): number {
    return x + this.sx * (z + this.sz * y);
  }

  at(v: number): [number, number, number] {
    const x = v % this.sx, t = (v - x) / this.sx, z = t % this.sz;
    return [x, (t - z) / this.sz, z];
  }

  inside(x: number, y: number, z: number): boolean {
    return x >= 0 && y >= 0 && z >= 0 && x < this.sx && y < this.sy && z < this.sz;
  }

  chunkOf(x: number, y: number, z: number): number {
    return this.#store.chunkIndex(x >> 4, y >> 4, z >> 4);
  }

  /** The volume index of cell `i` of chunk `chunk`. */
  inChunk(chunk: number, i: number): number {
    const g = this.#store.chunkGrid;
    const cx = (chunk % g.x) << 4, cz = (Math.floor(chunk / g.x) % g.z) << 4, cy = Math.floor(chunk / (g.x * g.z)) << 4;
    return cx + (i & 15) + this.sx * (cz + ((i >> 4) & 15) + this.sz * (cy + (i >> 8)));
  }
}

/**
 * Copy-on-write writes to a new Ground's chunk labels: a chunk is copied (or allocated) before its
 * first write. Records the chunks and the volume cells whose labels it changed.
 */
class LabelWriter {
  readonly labels: (Uint16Array | undefined)[];
  /** Chunks whose labels it wrote. */
  readonly touched = new Set<number>();
  /** Volume indices whose labels it wrote. */
  readonly changed = new Set<number>();
  readonly #own = new Set<number>();
  readonly #grid: Grid;

  constructor(labels: readonly (Uint16Array | undefined)[], grid: Grid) {
    this.labels = labels.slice();
    this.#grid = grid;
  }

  get(x: number, y: number, z: number): number {
    return this.labels[this.#grid.chunkOf(x, y, z)]?.[cellIn(x, y, z)] ?? 0;
  }

  set(x: number, y: number, z: number, ord: number): void {
    const chunk = this.#grid.chunkOf(x, y, z);
    let l = this.labels[chunk];
    if (l === undefined) {
      if (ord === 0) return;
      l = new Uint16Array(CHUNK_CELLS);
      this.labels[chunk] = l;
      this.#own.add(chunk);
    } else if (!this.#own.has(chunk)) {
      l = l.slice();
      this.labels[chunk] = l;
      this.#own.add(chunk);
    }
    const i = cellIn(x, y, z);
    if (l[i] === ord) return;
    l[i] = ord;
    this.touched.add(chunk);
    this.changed.add(this.#grid.index(x, y, z));
  }
}

/**
 * Visits the six-connected cells of material `m` in `store` from the volume indices `starts`, while
 * `enter` accepts them. Returns the number of cells it entered.
 */
function component(store: BlockStore, grid: Grid, starts: readonly number[], m: number, enter: (v: number, x: number, y: number, z: number) => boolean): number {
  const seen = new Set<number>();
  const queue: number[] = [];
  for (const v of starts) {
    if (seen.has(v)) continue;
    seen.add(v);
    const [x, y, z] = grid.at(v);
    if (materialIn(store, x, y, z) === m && enter(v, x, y, z)) queue.push(v);
  }
  for (let head = 0; head < queue.length; head++) {
    const [x, y, z] = grid.at(queue[head]!);
    for (let k = 0; k < 6; k++) {
      const qx = x + STEP_X[k]!, qy = y + STEP_Y[k]!, qz = z + STEP_Z[k]!;
      if (!grid.inside(qx, qy, qz)) continue;
      const q = grid.index(qx, qy, qz);
      if (seen.has(q)) continue;
      seen.add(q);
      if (materialIn(store, qx, qy, qz) === m && enter(q, qx, qy, qz)) queue.push(q);
    }
  }
  return queue.length;
}

/** One run of `Ground.#follow`: its steps, in order, over the labels of a Ground it copies. */
class FollowEdit {
  readonly labels: LabelWriter;
  readonly columns: (Int16Array | undefined)[];
  readonly ordinals: Map<string, number>;
  readonly ids: string[];
  /** Bodies the edit added, in the store's order, each with a new ordinal. */
  readonly fresh: WaterBody[] = [];
  /** Cells the floods and searches entered. */
  visited = 0;
  readonly #prev: BlockStore;
  readonly #next: BlockStore;
  readonly #grid: Grid;
  readonly #category: Uint8Array;
  readonly #live: Set<string>;
  /** Ordinals of the bodies the edit removed. */
  readonly #removed = new Set<number>();
  /** A cell made liquid, by volume index, to the body its last liquid write named. */
  readonly #named = new Map<number, string>();
  /** Liquid cells to place by the live body their component touches. */
  readonly #orphans: number[] = [];
  /** A live body's anchor or pending seed, by volume index, to its ordinal: built on first use. */
  #sources: Map<number, number> | undefined;

  constructor(
    prev: BlockStore,
    next: BlockStore,
    category: Uint8Array,
    labels: readonly (Uint16Array | undefined)[],
    ordinals: ReadonlyMap<string, number>,
    ids: readonly string[],
    columns: readonly (Int16Array | undefined)[],
  ) {
    this.#prev = prev;
    this.#next = next;
    this.#grid = new Grid(next);
    this.#category = category;
    this.labels = new LabelWriter(labels, this.#grid);
    this.columns = columns.slice();
    this.ordinals = new Map(ordinals);
    this.ids = ids.slice();
    this.#live = new Set(next.water.map((b) => b.id));
    for (const [id, ord] of ordinals) {
      if (this.#live.has(id)) continue;
      this.#removed.add(ord);
      this.ordinals.delete(id);
    }
  }

  /** Gives each body the edit added a new ordinal; false when ordinals run out. */
  addFresh(): boolean {
    for (const b of this.#next.water) {
      if (this.ordinals.has(b.id)) continue;
      if (this.ids.length > MAX_ORDINAL) return false;
      this.ordinals.set(b.id, this.ids.length);
      this.ids.push(b.id);
      this.fresh.push(b);
    }
    return true;
  }

  /**
   * Labels the written cells. A cell written last as liquid takes the body its last liquid write
   * named, or becomes an orphan when that body is gone. False when a write makes a cell liquid
   * without naming a body (I19).
   */
  writeCells(written: readonly BlockPos[], cellBodies: readonly CellBody[]): boolean {
    const grid = this.#grid, category = this.#category, g = this.#next.chunkGrid;
    for (const c of cellBodies) this.#named.set(grid.index(c.pos.x, c.pos.y, c.pos.z), c.body);
    for (const p of written) {
      const was = materialIn(this.#prev, p.x, p.y, p.z), is = materialIn(this.#next, p.x, p.y, p.z);
      if ((category[was] === SOLID) !== (category[is] === SOLID)) this.columns[grid.chunkOf(p.x, p.y, p.z) % (g.x * g.z)] = undefined;
      if (category[is] !== FLUID) {
        this.labels.set(p.x, p.y, p.z, 0);
        continue;
      }
      const v = grid.index(p.x, p.y, p.z);
      const body = this.#named.get(v);
      if (body === undefined) {
        // Only a write that keeps its cell's liquid (a wet-only change) may name no body (I19).
        if (was !== is) return false;
        continue;
      }
      const ord = this.#live.has(body) ? this.ordinals.get(body)! : 0;
      this.labels.set(p.x, p.y, p.z, ord);
      if (ord === 0) this.#orphans.push(v);
    }
    return true;
  }

  /** Floods each new body's region from its anchor and pending seeds. */
  floodFresh(): void {
    const grid = this.#grid, next = this.#next;
    for (const b of this.fresh) {
      const ord = this.ordinals.get(b.id)!;
      if (!next.contains(b.anchor)) continue;
      const m = materialIn(next, b.anchor.x, b.anchor.y, b.anchor.z);
      if (this.#category[m] !== FLUID) continue;
      const sources = [b.anchor, ...(b.pending ?? [])].filter((p) => next.contains(p)).map((p) => grid.index(p.x, p.y, p.z));
      this.visited += component(next, grid, sources, m, (_v, x, y, z) => {
        this.labels.set(x, y, z, ord);
        return true;
      });
    }
  }

  /** Adds what is left of each removed body to the orphans. */
  collectRemoved(bodyChunks: ReadonlyMap<number, readonly number[]>): void {
    for (const r of this.#removed) {
      for (const chunk of bodyChunks.get(r) ?? []) {
        const l = this.labels.labels[chunk];
        if (l === undefined) continue;
        for (let i = 0; i < CHUNK_CELLS; i++) if (l[i] === r) this.#orphans.push(this.#grid.inChunk(chunk, i));
      }
    }
  }

  #sourceOf(v: number): number | undefined {
    if (this.#sources === undefined) {
      this.#sources = new Map();
      for (const b of this.#next.water) {
        for (const p of [b.anchor, ...(b.pending ?? [])]) if (this.#next.contains(p)) this.#sources.set(this.#grid.index(p.x, p.y, p.z), this.ordinals.get(b.id)!);
      }
    }
    return this.#sources.get(v);
  }

  /**
   * Gives each orphan's component the live body it touches: a live body's cell or one of its
   * sources. False when it touches none, or two.
   */
  placeOrphans(): boolean {
    const grid = this.#grid, labels = this.labels, removed = this.#removed;
    const placed = new Set<number>();
    for (const start of this.#orphans) {
      if (placed.has(start)) continue;
      const [x0, y0, z0] = grid.at(start);
      const m = materialIn(this.#next, x0, y0, z0);
      const o0 = labels.get(x0, y0, z0);
      if (this.#category[m] !== FLUID || (o0 !== 0 && !removed.has(o0))) continue; // a new body's flood placed it
      const cells: number[] = [];
      let owner = 0;
      let conflict = false;
      const claim = (o: number): void => {
        if (owner === 0) owner = o;
        else if (o !== owner) conflict = true;
      };
      this.visited += component(this.#next, grid, [start], m, (v, x, y, z) => {
        const o = labels.get(x, y, z);
        if (o !== 0 && !removed.has(o)) {
          claim(o); // a live body's cell: the owner, not part of the component
          return false;
        }
        const source = this.#sourceOf(v);
        if (source !== undefined) claim(source);
        cells.push(v);
        placed.add(v);
        return true;
      });
      if (owner === 0 || conflict) return false;
      for (const v of cells) labels.set(...grid.at(v), owner);
    }
    return true;
  }

  /**
   * Gives a cut-off part the label of the written liquid cell beside it: each written cell's
   * neighbours of its liquid must share its label. False when the part reaches its own body's
   * source, so two live bodies meet.
   */
  joinCutOffParts(written: readonly BlockPos[]): boolean {
    const grid = this.#grid, labels = this.labels;
    for (const p of written) {
      if (!this.#named.has(grid.index(p.x, p.y, p.z))) continue;
      const m = materialIn(this.#next, p.x, p.y, p.z);
      const mine = labels.get(p.x, p.y, p.z);
      if (this.#category[m] !== FLUID || mine === 0) continue;
      for (let k = 0; k < 6; k++) {
        const qx = p.x + STEP_X[k]!, qy = p.y + STEP_Y[k]!, qz = p.z + STEP_Z[k]!;
        if (!grid.inside(qx, qy, qz) || materialIn(this.#next, qx, qy, qz) !== m) continue;
        const o = labels.get(qx, qy, qz);
        if (o === 0 || o === mine) continue;
        const part: number[] = [];
        let rooted = false;
        this.visited += component(this.#next, grid, [grid.index(qx, qy, qz)], m, (v, x, y, z) => {
          if (rooted || labels.get(x, y, z) !== o) return false;
          if (this.#sourceOf(v) === o) rooted = true;
          part.push(v);
          return true;
        });
        if (rooted) return false; // two live bodies meet: not a state this edit can leave
        for (const v of part) labels.set(...grid.at(v), mine);
      }
    }
    return true;
  }

  /** Every body's chunk list, kept exact from each touched chunk's bodies before and after. */
  bodyChunks(before: readonly (Uint16Array | undefined)[], lists: ReadonlyMap<number, readonly number[]>): Map<number, readonly number[]> {
    const bodyChunks = new Map(lists);
    for (const r of this.#removed) bodyChunks.delete(r);
    const gained = new Map<number, number[]>();
    const lost = new Map<number, Set<number>>();
    const present = (l: Uint16Array | undefined): Set<number> => {
      const out = new Set<number>();
      if (l !== undefined) for (let i = 0; i < CHUNK_CELLS; i++) if (l[i] !== 0) out.add(l[i]!);
      return out;
    };
    for (const chunk of this.labels.touched) {
      const was = present(before[chunk]);
      const is = present(this.labels.labels[chunk]);
      for (const o of is) if (!was.has(o)) (gained.get(o) ?? gained.set(o, []).get(o)!).push(chunk);
      for (const o of was) if (!is.has(o) && !this.#removed.has(o)) (lost.get(o) ?? lost.set(o, new Set()).get(o)!).add(chunk);
    }
    for (const o of new Set([...gained.keys(), ...lost.keys()])) {
      const drop = lost.get(o);
      const list = (bodyChunks.get(o) ?? []).filter((c) => drop === undefined || !drop.has(c));
      bodyChunks.set(o, [...list, ...(gained.get(o) ?? [])].sort((a, b) => a - b));
    }
    return bodyChunks;
  }
}

const STEP_X = [-1, 1, 0, 0, 0, 0] as const;
const STEP_Y = [0, 0, -1, 1, 0, 0] as const;
const STEP_Z = [0, 0, 0, 0, -1, 1] as const;

function categories(store: BlockStore, rules: BlockRules): Uint8Array {
  if (rules.materials.length !== store.materials.length) {
    throw new Error(`rules have ${rules.materials.length} materials, the store ${store.materials.length}`);
  }
  const out = new Uint8Array(rules.materials.length);
  rules.materials.forEach((m, i) => {
    if (m.slug !== store.materials[i]) throw new Error(`materials[${i}] is "${store.materials[i]}", the rules say "${m.slug}"`);
    out[i] = m.category === "fluid" ? FLUID : m.category === "air" ? AIR : SOLID;
  });
  return out;
}

function sameVolume(a: BlockStore, b: BlockStore): boolean {
  const p = a.volume, q = b.volume;
  return (
    p.origin.x === q.origin.x && p.origin.y === q.origin.y && p.origin.z === q.origin.z &&
    p.blockMeters === q.blockMeters && p.size.x === q.size.x && p.size.y === q.size.y && p.size.z === q.size.z
  );
}

/**
 * Six-connected flood fill over the cells of one liquid, writing ordinals into copy-on-write chunk
 * labels.
 */
class Flooder {
  count = 0;
  readonly #store: BlockStore;
  readonly #category: Uint8Array;
  readonly #labels: (Uint16Array | undefined)[];
  readonly #own: Set<number>;
  #queue = new Uint32Array(1 << 16);

  constructor(store: BlockStore, category: Uint8Array, labels: (Uint16Array | undefined)[], own: Set<number>) {
    this.#store = store;
    this.#category = category;
    this.#labels = labels;
    this.#own = own;
  }

  /**
   * Labels with `ord` the region of the liquid at `sources[0]` (a body's anchor), flooded from
   * every source (its anchor and pending seeds), and returns the chunks it labelled.
   */
  run(sources: readonly BlockPos[], ord: number): number[] {
    const store = this.#store;
    const sx = store.volume.size.x, sy = store.volume.size.y, sz = store.volume.size.z;
    if (sx * sy * sz >= 2 ** 32) throw new Error("volume too large to label");
    const chunks = new Set<number>();
    this.count = 0;
    const anchor = sources[0];
    if (anchor === undefined || !store.contains(anchor)) return [];
    const liquid = store.materialAt(anchor);
    if (this.#category[liquid] !== FLUID) return [];
    let n = 0;
    const push = (x: number, y: number, z: number): void => {
      const chunk = store.chunkIndex(x >> 4, y >> 4, z >> 4);
      const c = store.chunk(chunk);
      const i = cellIn(x, y, z);
      const m = c.cells === undefined ? c.uniform! : c.cells[i]!;
      if (m !== liquid) return;
      let labels = this.#labels[chunk];
      if (labels === undefined) {
        labels = new Uint16Array(CHUNK_CELLS);
        this.#labels[chunk] = labels;
        this.#own.add(chunk);
      } else if (!this.#own.has(chunk)) {
        labels = labels.slice();
        this.#labels[chunk] = labels;
        this.#own.add(chunk);
      }
      if (labels[i] !== 0) return; // labelled already, by this body or another
      labels[i] = ord;
      chunks.add(chunk);
      if (n === this.#queue.length) {
        const bigger = new Uint32Array(n * 2);
        bigger.set(this.#queue);
        this.#queue = bigger;
      }
      this.#queue[n++] = x + sx * (z + sz * y);
    };
    for (const p of sources) if (store.contains(p)) push(p.x, p.y, p.z);
    for (let head = 0; head < n; head++) {
      const p = this.#queue[head]!;
      const x = p % sx, t = (p - x) / sx, z = t % sz, y = (t - z) / sz;
      if (x > 0) push(x - 1, y, z);
      if (x < sx - 1) push(x + 1, y, z);
      if (y > 0) push(x, y - 1, z);
      if (y < sy - 1) push(x, y + 1, z);
      if (z > 0) push(x, y, z - 1);
      if (z < sz - 1) push(x, y, z + 1);
    }
    this.count = n;
    return [...chunks].sort((a, b) => a - b);
  }
}
