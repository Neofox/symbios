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
}

const NO_COLUMN = -1;
const MAX_ORDINAL = 0xffff;
const now = (): number => (typeof performance === "undefined" ? Date.now() : performance.now());

/**
 * Read-only spatial queries shared by every viewer consumer. Immutable once built: `update`
 * returns the Ground for a new publication and leaves this one valid for its own store.
 *
 * - `supportBelow` finds the nearest exposed solid top at or below a probe (a creature under a
 *   bridge gets the bank, not the deck).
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
    this.stats = stats;
    this.relabelledChunks = relabelledChunks;
  }

  /**
   * Builds the Ground of a verified store. A store built from a full download carries the water
   * regions its verification labelled, which are adopted as they are; any other store has every
   * water body labelled once.
   */
  static fromStore(store: BlockStore, rules: BlockRules): Ground {
    const category = categories(store, rules);
    const verified = store.verifiedWaterLabels;
    if (verified !== undefined) return Ground.#adopt(store, rules, category, verified);
    const g = new Ground(
      store, rules, category,
      new Array<Int16Array | undefined>(store.chunkGrid.x * store.chunkGrid.z).fill(undefined),
      new Array<Uint16Array | undefined>(store.chunkCount).fill(undefined),
      new Map(), new Map(), [""],
      { incremental: false, labelMillis: 0, labeledCells: 0, bodiesLabelled: 0, labeledChunks: 0, unlabeledWater: 0, relabelledCells: 0 },
    );
    return g.#relabel(store, undefined, undefined);
  }

  /**
   * The Ground of a store whose verification labelled every water cell k + 1 for `water[k]`, the
   * ordinals a full relabel assigns. The label arrays are shared, never written: a later relabel
   * copies a chunk before writing it.
   */
  static #adopt(store: BlockStore, rules: BlockRules, category: Uint8Array, labels: readonly (Uint16Array | undefined)[]): Ground {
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
      { incremental: false, labelMillis: now() - t0, labeledCells: cells, bodiesLabelled: 0, labeledChunks, unlabeledWater: 0, relabelledCells: 0 },
    );
  }

  /**
   * The Ground for a publication of the sync. A baseline, or a publication that does not follow
   * this Ground's store, rebuilds everything.
   *
   * - An edit that lists its cells and the bodies they were made liquid for is labelled per cell
   *   (`#follow`, plan 5, V1): no body is flooded unless it is new, and a cell that cannot be placed
   *   that way labels everything again.
   * - Any other publication (a reload) invalidates the columns above changed chunks and floods the
   *   bodies that changed, or that are labelled in or beside a changed chunk.
   */
  update(pub: BlockPublication): Ground {
    if (pub.kind === "baseline" || pub.previous !== this.store || !sameVolume(pub.store, this.store)) {
      return Ground.fromStore(pub.store, this.#rules);
    }
    if (pub.kind === "edit" && pub.changedCells !== undefined && pub.cellBodies !== undefined) {
      return this.#follow(pub.store, pub.changedCells, pub.cellBodies, pub.changedChunks) ?? Ground.fromStore(pub.store, this.#rules);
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
    return by < 0 ? undefined : this.#hit(bx, by, bz);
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
    const ord = labels[(pos.x & 15) + CHUNK_SIZE * ((pos.z & 15) + CHUNK_SIZE * (pos.y & 15))]!;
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
    const c = this.store.chunk(this.store.chunkIndex(x >> 4, y >> 4, z >> 4));
    const m = c.cells === undefined ? c.uniform! : c.cells[(x & 15) + CHUNK_SIZE * ((z & 15) + CHUNK_SIZE * (y & 15))]!;
    return this.#category[m]!;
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
  #relabel(next: BlockStore, changedChunks: readonly number[] | undefined, changedBodies: readonly string[] | undefined): Ground {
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
        return Ground.fromStore(next, this.#rules);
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

    let labeledChunks = 0;
    for (const l of labels) if (l !== undefined) labeledChunks++;
    let unlabeled = 0;
    if (!full) {
      for (const c of changedChunks) {
        const chunk = next.chunk(c);
        if (chunk.cells === undefined && this.#category[chunk.uniform!] !== FLUID) continue;
        const l = labels[c];
        for (let i = 0; i < CHUNK_CELLS; i++) {
          const m = chunk.cells === undefined ? chunk.uniform! : chunk.cells[i]!;
          if (this.#category[m] === FLUID && (l === undefined || l[i] === 0)) unlabeled++;
        }
      }
    }
    return new Ground(next, this.#rules, this.#category, columns, labels, bodyChunks, ordinals, ids, {
      incremental: !full,
      labelMillis: now() - t0,
      labeledCells: cells,
      bodiesLabelled,
      labeledChunks,
      unlabeledWater: unlabeled,
      relabelledCells: cells,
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
    const prev = this.store;
    const g = next.chunkGrid;
    const sx = next.volume.size.x, sy = next.volume.size.y, sz = next.volume.size.z;
    const category = this.#category;
    const columns = this.#columns.slice();
    const labels = this.#labels.slice();
    const own = new Set<number>();
    const ordinals = new Map(this.#ordinals);
    const ids = this.#ids.slice();
    const live = new Set(next.water.map((b) => b.id));
    const removed = new Set<number>();
    for (const [id, ord] of this.#ordinals) {
      if (live.has(id)) continue;
      removed.add(ord);
      ordinals.delete(id);
    }
    const fresh: WaterBody[] = [];
    for (const b of next.water) {
      if (ordinals.has(b.id)) continue;
      if (ids.length > MAX_ORDINAL) return undefined;
      ordinals.set(b.id, ids.length);
      ids.push(b.id);
      fresh.push(b);
    }

    const chunkOf = (x: number, y: number, z: number): number => next.chunkIndex(x >> 4, y >> 4, z >> 4);
    const cellOf = (x: number, y: number, z: number): number => (x & 15) + CHUNK_SIZE * ((z & 15) + CHUNK_SIZE * (y & 15));
    const materialOf = (store: BlockStore, x: number, y: number, z: number): number => {
      const c = store.chunk(chunkOf(x, y, z));
      return c.cells === undefined ? c.uniform! : c.cells[cellOf(x, y, z)]!;
    };
    const labelOf = (x: number, y: number, z: number): number => labels[chunkOf(x, y, z)]?.[cellOf(x, y, z)] ?? 0;
    const changed = new Set<number>(); // volume indices whose label this pass wrote
    const touched = new Set<number>(); // chunks whose labels this pass wrote
    const setLabel = (x: number, y: number, z: number, ord: number): void => {
      const chunk = chunkOf(x, y, z);
      let l = labels[chunk];
      if (l === undefined) {
        if (ord === 0) return;
        l = new Uint16Array(CHUNK_CELLS);
        labels[chunk] = l;
        own.add(chunk);
      } else if (!own.has(chunk)) {
        l = l.slice();
        labels[chunk] = l;
        own.add(chunk);
      }
      const i = cellOf(x, y, z);
      if (l[i] === ord) return;
      l[i] = ord;
      touched.add(chunk);
      changed.add(x + sx * (z + sz * y));
    };
    const at = (v: number): [number, number, number] => {
      const x = v % sx, t = (v - x) / sx, z = t % sz;
      return [x, (t - z) / sz, z];
    };
    /** Visits the six-connected cells of material `m` from `starts`, while `enter` accepts them. */
    const component = (starts: readonly number[], m: number, enter: (v: number, x: number, y: number, z: number) => boolean): void => {
      const seen = new Set<number>();
      const queue: number[] = [];
      for (const v of starts) {
        if (seen.has(v)) continue;
        seen.add(v);
        const [x, y, z] = at(v);
        if (materialOf(next, x, y, z) === m && enter(v, x, y, z)) queue.push(v);
      }
      for (let head = 0; head < queue.length; head++) {
        const [x, y, z] = at(queue[head]!);
        for (let k = 0; k < 6; k++) {
          const qx = x + STEP_X[k]!, qy = y + STEP_Y[k]!, qz = z + STEP_Z[k]!;
          if (qx < 0 || qy < 0 || qz < 0 || qx >= sx || qy >= sy || qz >= sz) continue;
          const q = qx + sx * (qz + sz * qy);
          if (seen.has(q)) continue;
          seen.add(q);
          if (materialOf(next, qx, qy, qz) === m && enter(q, qx, qy, qz)) queue.push(q);
        }
      }
    };

    // Written cells. A cell written last as liquid takes the body its last liquid write named.
    const named = new Map<number, string>();
    for (const c of cellBodies) named.set(c.pos.x + sx * (c.pos.z + sz * c.pos.y), c.body);
    const orphans: number[] = []; // liquid cells to place by the live body their component touches
    for (const p of written) {
      const was = category[materialOf(prev, p.x, p.y, p.z)]!;
      const is = category[materialOf(next, p.x, p.y, p.z)]!;
      if ((was === SOLID) !== (is === SOLID)) columns[chunkOf(p.x, p.y, p.z) % (g.x * g.z)] = undefined;
      if (is !== FLUID) {
        setLabel(p.x, p.y, p.z, 0);
        continue;
      }
      const v = p.x + sx * (p.z + sz * p.y);
      const body = named.get(v);
      if (body === undefined) {
        // Only a write that keeps its cell's liquid (a wet-only change) may name no body (I19).
        if (materialOf(prev, p.x, p.y, p.z) !== materialOf(next, p.x, p.y, p.z)) return undefined;
        continue;
      }
      const ord = live.has(body) ? ordinals.get(body)! : 0;
      setLabel(p.x, p.y, p.z, ord);
      if (ord === 0) orphans.push(v);
    }

    // New bodies: each region is flooded from its anchor and pending seeds.
    for (const b of fresh) {
      const ord = ordinals.get(b.id)!;
      if (!next.contains(b.anchor)) continue;
      const m = materialOf(next, b.anchor.x, b.anchor.y, b.anchor.z);
      if (category[m] !== FLUID) continue;
      const sources = [b.anchor, ...(b.pending ?? [])].filter((p) => next.contains(p)).map((p) => p.x + sx * (p.z + sz * p.y));
      component(sources, m, (_v, x, y, z) => {
        setLabel(x, y, z, ord);
        return true;
      });
    }

    // Removed bodies: what is left of them is placed with the orphans.
    for (const r of removed) {
      for (const chunk of this.#bodyChunks.get(r) ?? []) {
        const l = labels[chunk];
        if (l === undefined) continue;
        const cx = (chunk % g.x) << 4, cz = (Math.floor(chunk / g.x) % g.z) << 4, cy = Math.floor(chunk / (g.x * g.z)) << 4;
        for (let i = 0; i < CHUNK_CELLS; i++) {
          if (l[i] === r) orphans.push(cx + (i & 15) + sx * (cz + ((i >> 4) & 15) + sz * (cy + (i >> 8))));
        }
      }
    }
    // A live body's anchor or pending seed, by volume index: built on first use.
    let sources: Map<number, number> | undefined;
    const sourceOf = (v: number): number | undefined => {
      if (sources === undefined) {
        sources = new Map();
        for (const b of next.water) {
          for (const p of [b.anchor, ...(b.pending ?? [])]) if (next.contains(p)) sources.set(p.x + sx * (p.z + sz * p.y), ordinals.get(b.id)!);
        }
      }
      return sources.get(v);
    };
    if (orphans.length > 0) {
      const placed = new Set<number>();
      for (const start of orphans) {
        if (placed.has(start)) continue;
        const [x0, y0, z0] = at(start);
        const m = materialOf(next, x0, y0, z0);
        const o0 = labelOf(x0, y0, z0);
        if (category[m] !== FLUID || (o0 !== 0 && !removed.has(o0))) continue; // a new body's flood placed it
        const cells: number[] = [];
        let owner = 0;
        let conflict = false;
        const claim = (o: number): void => {
          if (owner === 0) owner = o;
          else if (o !== owner) conflict = true;
        };
        component([start], m, (v, x, y, z) => {
          const o = labelOf(x, y, z);
          if (o !== 0 && !removed.has(o)) {
            claim(o); // a live body's cell: the owner, not part of the component
            return false;
          }
          const source = sourceOf(v);
          if (source !== undefined) claim(source);
          cells.push(v);
          placed.add(v);
          return true;
        });
        if (owner === 0 || conflict) return undefined;
        for (const v of cells) setLabel(...at(v), owner);
      }
    }

    // Cut-off parts: a written liquid cell's neighbours of its liquid must share its label.
    for (const p of written) {
      if (!named.has(p.x + sx * (p.z + sz * p.y))) continue;
      const m = materialOf(next, p.x, p.y, p.z);
      const own = labelOf(p.x, p.y, p.z);
      if (category[m] !== FLUID || own === 0) continue;
      for (let k = 0; k < 6; k++) {
        const qx = p.x + STEP_X[k]!, qy = p.y + STEP_Y[k]!, qz = p.z + STEP_Z[k]!;
        if (qx < 0 || qy < 0 || qz < 0 || qx >= sx || qy >= sy || qz >= sz || materialOf(next, qx, qy, qz) !== m) continue;
        const o = labelOf(qx, qy, qz);
        if (o === 0 || o === own) continue;
        const part: number[] = [];
        let rooted = false;
        component([qx + sx * (qz + sz * qy)], m, (v, x, y, z) => {
          if (rooted || labelOf(x, y, z) !== o) return false;
          if (sourceOf(v) === o) rooted = true;
          part.push(v);
          return true;
        });
        if (rooted) return undefined; // two live bodies meet: not a state this edit can leave
        for (const v of part) setLabel(...at(v), own);
      }
    }

    // Each touched chunk's bodies, before and after: keep every body's chunk list exact.
    const bodyChunks = new Map(this.#bodyChunks);
    for (const r of removed) bodyChunks.delete(r);
    const gained = new Map<number, number[]>();
    const lost = new Map<number, Set<number>>();
    const present = (l: Uint16Array | undefined): Set<number> => {
      const out = new Set<number>();
      if (l !== undefined) for (let i = 0; i < CHUNK_CELLS; i++) if (l[i] !== 0) out.add(l[i]!);
      return out;
    };
    for (const chunk of touched) {
      const before = present(this.#labels[chunk]);
      const after = present(labels[chunk]);
      for (const o of after) if (!before.has(o)) (gained.get(o) ?? gained.set(o, []).get(o)!).push(chunk);
      for (const o of before) if (!after.has(o) && !removed.has(o)) (lost.get(o) ?? lost.set(o, new Set()).get(o)!).add(chunk);
    }
    for (const o of new Set([...gained.keys(), ...lost.keys()])) {
      const drop = lost.get(o);
      const list = (bodyChunks.get(o) ?? []).filter((c) => drop === undefined || !drop.has(c));
      bodyChunks.set(o, [...list, ...(gained.get(o) ?? [])].sort((a, b) => a - b));
    }

    let labeledChunks = 0;
    for (const l of labels) if (l !== undefined) labeledChunks++;
    let unlabeled = 0;
    for (const c of changedChunks) {
      const chunk = next.chunk(c);
      if (chunk.cells === undefined && category[chunk.uniform!] !== FLUID) continue;
      const l = labels[c];
      for (let i = 0; i < CHUNK_CELLS; i++) {
        const m = chunk.cells === undefined ? chunk.uniform! : chunk.cells[i]!;
        if (category[m] === FLUID && (l === undefined || l[i] === 0)) unlabeled++;
      }
    }
    return new Ground(next, this.#rules, category, columns, labels, bodyChunks, ordinals, ids, {
      incremental: true,
      labelMillis: now() - t0,
      labeledCells: changed.size,
      bodiesLabelled: fresh.length,
      labeledChunks,
      unlabeledWater: unlabeled,
      relabelledCells: changed.size,
    }, [...touched].sort((a, b) => a - b));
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
      const m = c.cells === undefined ? c.uniform! : c.cells[(x & 15) + CHUNK_SIZE * ((z & 15) + CHUNK_SIZE * (y & 15))]!;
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
      const i = (x & 15) + CHUNK_SIZE * ((z & 15) + CHUNK_SIZE * (y & 15));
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
