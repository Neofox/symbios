import {
  airFingerprint,
  CHUNK_CELLS,
  CHUNK_SIZE,
  WET_BYTES,
  cellIndex,
  chunkFingerprint,
  comparePlantKeys,
  validateRules,
  verifyingWorld,
  worldFingerprint,
  type BlockPos,
  type BlockRules,
  type BlockVolumeSpec,
  type BlockWorld,
  type Epoch,
  type PlantEdits,
  type PlantKey,
  type PublicPlant,
  type SnowColumn,
  type SnowPatch,
  type StaticProp,
  type Vec3,
  type WaterBody,
  type WaterBodyId,
  type WorldId,
} from "@symbios/contracts";
import { measure } from "../timing.ts";

/**
 * One chunk as the store holds it. Treat `cells` and `wet` as read-only: they are shared with the
 * store and with every candidate derived from it.
 */
export interface ChunkView {
  /** Event cursor of the last event that changed the chunk; 0 in a starting world. */
  readonly revision: number;
  /** Chunk fingerprint (ADR 0012). */
  readonly fingerprint: string;
  /** The material of every cell when the chunk is uniform, else undefined. */
  readonly uniform: number | undefined;
  /** The 4,096 material indices, x fastest, then z, then y; undefined when `uniform` is set. */
  readonly cells: Uint16Array | undefined;
  /** Packed wet bits (cell i is bit i & 7 of byte i >> 3), or null when the chunk is dry. */
  readonly wet: Uint8Array | null;
}

type Slot = ChunkView;

/** One cell write: the block at `pos` held material `from` and now holds `to` (material indices). */
export interface CellWrite {
  readonly pos: BlockPos;
  readonly from: number;
  readonly to: number;
  /**
   * For a write that makes the cell liquid, and only then (plan 5, V1 and I19), the cell's owner
   * after the step's merges: one the store holds after the change. A same-tick split relabels after
   * the write, and the viewer floods each fresh body from its anchor. A body the viewer does not
   * find there is tolerated: Ground places the cell by the live body it touches, or labels
   * everything again.
   */
  readonly body?: WaterBodyId;
}

/** A cell a change made liquid, and the body its write named. */
export interface CellBody {
  readonly pos: BlockPos;
  readonly body: WaterBodyId;
}

/** One wet-bit write. */
export interface WetWrite {
  readonly pos: BlockPos;
  readonly wet: boolean;
}

/**
 * A gather supplies the new count. A clear preserves the existing gather overlay.
 */
export interface SceneryWrite {
  readonly id: string;
  readonly cleared: boolean;
  readonly gathersLeft?: number;
}

/** A chunk's revision and fingerprint after a change, as the authority states them. */
export interface ChunkStamp {
  readonly i: number;
  readonly revision: number;
  readonly fingerprint: string;
}

/**
 * One authoritative block change, applied and verified as a unit. This is a viewer-side seam, not
 * a wire message: `blocksChangedOf` (events.ts) decodes the durable `blocks_changed` payload into
 * it.
 *
 * - `cells` are applied in order; each write checks the value it replaces.
 * - `wet` writes are applied after the cells, in order.
 * - `bodies` replace the bodies with their IDs, or add them; `removedBodies` remove bodies.
 * - `chunks` stamps every chunk the cells or wet writes touch (and may stamp others).
 * - `scenery` sets props cleared or not; each names a prop of the store, once. A change may touch
 *   no chunk at all (a clear or a gather), and still moves the store to its seq.
 */
export interface BlockChange {
  /** A whole batch, assembled before any owner is made visible. */
  readonly plants?: Pick<PlantEdits, "upserts" | "removed">;
  readonly cells: readonly CellWrite[];
  readonly wet: readonly WetWrite[];
  readonly bodies: readonly WaterBody[];
  readonly removedBodies: readonly WaterBodyId[];
  readonly chunks: readonly ChunkStamp[];
  readonly scenery: readonly SceneryWrite[];
  /**
   * Snow cover (W2.1): each patch's new level, 0 clearing it. A patch's x and z are its smallest
   * block column, multiples of 4 inside the volume, ascending by z then x. Only a
   * `snow_cover_changed` event carries it.
   */
  readonly snow?: readonly SnowPatch[];
}

/** A verified change: the new store and what a renderer must rebuild. */
export interface AppliedChange {
  readonly store: BlockStore;
  /** Chunks whose fingerprint changed, ascending. */
  readonly changedChunks: readonly number[];
  /** Bodies added, replaced with different values, or removed, ascending by ID. */
  readonly changedBodies: readonly string[];
  /** Every position the change wrote (cells, then wet bits), once each, in order. */
  readonly changedCells: readonly BlockPos[];
  /** The writes that named a body (the cells the change made liquid), in write order. */
  readonly cellBodies: readonly CellBody[];
  /** Props whose `cleared` flipped, ascending by ID. A write that flips nothing is not listed. */
  readonly changedScenery: readonly string[];
  /**
   * Chunks, ascending, holding a column of a patch whose snow level changed (every layer of its
   * chunk column): their top faces take another tint, though no cell or fingerprint changed.
   */
  readonly changedSnow: readonly number[];
}

/** A change that does not fit the store: the store is unchanged and the mirror needs a reload. */
export class BlockMismatchError extends Error {
  /** The chunk that failed its check, when there is one. */
  readonly chunk: number | undefined;

  constructor(message: string, chunk?: number) {
    super(message);
    this.name = "BlockMismatchError";
    this.chunk = chunk;
  }
}

/** The authority snaps the rotated footprint around the authored pivot.
 * Only recruits use the centre of the supporting face. */
export function plantFootprint(v: BlockVolumeSpec, p: PublicPlant, pivot?: Pick<Vec3, "x" | "z">) {
  const [width, depth] = p.rotation % 2 ? [p.depth, p.width] : [p.width, p.depth];
  const x = pivot ? (pivot.x - v.origin.x) / v.blockMeters : p.support.x + 0.5;
  const z = pivot ? (pivot.z - v.origin.z) / v.blockMeters : p.support.z + 0.5;
  return { x: Math.floor(x - width / 2 + 0.5), z: Math.floor(z - depth / 2 + 0.5), width, depth };
}

const samePos = (p: BlockPos, q: BlockPos): boolean => p.x === q.x && p.y === q.y && p.z === q.z;

const sameFalls = (a: WaterBody, b: WaterBody): boolean =>
  a.falls.length === b.falls.length && a.falls.every((f, k) => f.to === b.falls[k]!.to && samePos(f.at, b.falls[k]!.at));

const sameHoles = (a: WaterBody, b: WaterBody): boolean =>
  (a.holes?.length ?? 0) === (b.holes?.length ?? 0) && (a.holes ?? []).every((h, k) => samePos(h, b.holes![k]!));

/** Whether two bodies are equal field by field, pending seeds included. */
export function sameBody(a: WaterBody, b: WaterBody): boolean {
  const p = a.pending ?? [], q = b.pending ?? [];
  return (
    a.id === b.id && a.kind === b.kind && samePos(a.anchor, b.anchor) &&
    a.levelMm === b.levelMm && a.volumeLiters === b.volumeLiters && a.inflowLitersPerTick === b.inflowLitersPerTick &&
    (a.frozen === true) === (b.frozen === true) && sameHoles(a, b) && sameFalls(a, b) && p.length === q.length && p.every((c, k) => samePos(c, q[k]!))
  );
}

/**
 * Whether two bodies draw the same surface (plan 5, V2): the same ID, kind, level, falls and
 * frozen state (W2.1: ice is another look) with the holes in it. A body's volume, inflow, anchor and pending seeds do
 * not show; its cells are the Ground's labels.
 */
export function sameSurface(a: WaterBody, b: WaterBody): boolean {
  return a.id === b.id && a.kind === b.kind && a.levelMm === b.levelMm && (a.frozen === true) === (b.frozen === true) && sameHoles(a, b) && sameFalls(a, b);
}

/** IDs, ascending, of bodies that differ between two lists (added, removed or changed). */
export function changedBodies(a: readonly WaterBody[], b: readonly WaterBody[]): string[] {
  const left = new Map(a.map((w) => [w.id, w]));
  const right = new Map(b.map((w) => [w.id, w]));
  const out: string[] = [];
  for (const [id, w] of left) {
    const other = right.get(id);
    if (other === undefined || !sameBody(w, other)) out.push(id);
  }
  for (const id of right.keys()) if (!left.has(id)) out.push(id);
  return out.sort(byId);
}

/** A snow patch's key in the store's map: its patch row and column, so ascending keys run by z then x. */
const SNOW_STRIDE = 1 << 16;
const snowKey = (x: number, z: number): number => (z >> 2) * SNOW_STRIDE + (x >> 2);

const byId = (a: string, b: string): number => (a < b ? -1 : a > b ? 1 : 0);

/** An all-air, dry chunk at revision zero: what an omitted chunk means. */
let omitted: ChunkView | undefined;
const omittedChunk = (): ChunkView =>
  (omitted ??= { revision: 0, fingerprint: airFingerprint(), uniform: 0, cells: undefined, wet: null });

/** The stored form of verified chunk data; undefined for omittable air (all air, dry, revision 0). */
function slotFrom(values: Uint16Array, wetBits: Uint8Array | null, revision: number, fingerprint: string): Slot | undefined {
  const first = values[0]!;
  let uniform = true;
  for (let i = 1; i < CHUNK_CELLS; i++) {
    if (values[i] !== first) {
      uniform = false;
      break;
    }
  }
  const wet = wetBits !== null && wetBits.some((b) => b !== 0) ? wetBits : null;
  if (uniform && first === 0 && wet === null && revision === 0) return undefined; // omittable air
  return { revision, fingerprint, uniform: uniform ? first : undefined, cells: uniform ? undefined : values, wet };
}

/** How `BlockStore.load` spreads verification over several tasks. */
export interface LoadOptions {
  /** Milliseconds of verification per slice; a slice runs at least one step. */
  readonly budgetMillis?: number;
  /** Waits between slices; defaults to yielding to the browser's other tasks. */
  readonly pause?: () => Promise<void>;
}

/** Verification per slice: well under a 16 ms frame, so the page keeps drawing while it runs. */
const LOAD_SLICE_MILLIS = 8;

/**
 * Yields to the event loop: other tasks, input and frames run before the next slice. Not
 * scheduler.yield, whose continuations run ahead of rendering, so the page would not draw while
 * the slices run.
 */
function yieldToTasks(): Promise<void> {
  if (typeof MessageChannel !== "undefined") {
    // Not setTimeout: nested timers are clamped to 4 ms.
    return new Promise((resolve) => {
      const channel = new MessageChannel();
      channel.port1.onmessage = () => {
        channel.port1.close();
        resolve();
      };
      channel.port2.postMessage(0);
    });
  }
  return new Promise((resolve) => setTimeout(resolve, 0));
}

/**
 * The viewer's copy of the block volume: sparse, immutable, verified. Uniform chunks are one value,
 * omitted chunks (all air, dry, revision 0) cost nothing, and only non-uniform chunks hold their
 * decoded cells. Every size is derived from the volume spec.
 */
export class BlockStore {
  readonly worldId: WorldId;
  /** Runtime epoch of the download; undefined for the starting-world export. */
  readonly epoch: Epoch | undefined;
  /** Last committed event reflected in the download. */
  readonly eventCursor: number;
  readonly volume: BlockVolumeSpec;
  /** The material table; a material's index is its position, 0 is air. */
  readonly materials: readonly string[];
  /** Chunks along x, y and z. */
  readonly chunkGrid: Readonly<{ x: number; y: number; z: number }>;
  /** Number of chunk slots in the volume. */
  readonly chunkCount: number;
  readonly water: readonly WaterBody[];
  readonly props: readonly StaticProp[];
  readonly plants: readonly PublicPlant[];
  readonly scatterSeed: number;
  readonly #chunks: readonly (Slot | undefined)[];
  readonly #fingerprints: readonly string[];
  readonly #wettable: Uint8Array;
  readonly #waterLabels: readonly (Uint16Array | undefined)[] | undefined;
  /** Index of each prop in `props`, by scenery ID; shared by every store derived from a download. */
  readonly #propIndex: ReadonlyMap<string, number>;
  /** Snow level (1 or 2) per patch with snow, by `snowKey`; a patch without snow is absent. */
  readonly #snow: ReadonlyMap<number, number>;
  #snowList: SnowColumn[] | undefined;
  readonly #owners: ReadonlyMap<PlantKey, PublicPlant>;
  readonly #supports: ReadonlyMap<number, PublicPlant>;
  #fingerprint: string | undefined;

  private constructor(
    base: Pick<BlockStore, "worldId" | "epoch" | "eventCursor" | "volume" | "materials" | "props" | "plants" | "scatterSeed">,
    wettable: Uint8Array,
    propIndex: ReadonlyMap<string, number>,
    chunks: readonly (Slot | undefined)[],
    water: readonly WaterBody[],
    fingerprints?: readonly string[],
    fingerprint?: string,
    waterLabels?: readonly (Uint16Array | undefined)[],
    previous?: BlockStore,
    snow: ReadonlyMap<number, number> = new Map(),
  ) {
    this.worldId = base.worldId;
    this.epoch = base.epoch;
    this.eventCursor = base.eventCursor;
    this.volume = base.volume;
    this.materials = base.materials;
    this.props = base.props;
    this.plants = base.plants;
    this.scatterSeed = base.scatterSeed;
    const s = base.volume.size;
    this.chunkGrid = { x: s.x / CHUNK_SIZE, y: s.y / CHUNK_SIZE, z: s.z / CHUNK_SIZE };
    this.chunkCount = chunks.length;
    this.#wettable = wettable;
    this.#propIndex = propIndex;
    this.#chunks = chunks;
    // Every omitted slot is filled with the air fingerprint explicitly before hashing.
    const air = airFingerprint();
    this.#fingerprints = fingerprints ?? chunks.map((c) => c?.fingerprint ?? air);
    this.water = water;
    this.#snow = snow;
    this.#fingerprint = fingerprint;
    this.#waterLabels = waterLabels;
    if (previous && this.plants === previous.plants) {
      this.#owners = previous.#owners;
      this.#supports = previous.#supports;
    } else {
      const owners = new Map<PlantKey, PublicPlant>();
      const supports = new Map<number, PublicPlant>();
      for (const p of this.plants) {
        this.#need(p.support);
        const key = this.#supportKey(p.support);
        if (supports.has(key) || this.isCleared(p.ownerId)) throw new BlockMismatchError("Invalid occupied plant support");
        supports.set(key, p);
        owners.set(p.ownerId, p);
      }
      this.#owners = owners;
      this.#supports = supports;
    }
  }

  #supportKey({ x, y, z }: BlockPos): number {
    const size = this.volume.size;
    return x + size.x * (z + size.z * y);
  }

  plant(ownerId: PlantKey): PublicPlant | undefined {
    return this.#owners.get(ownerId);
  }

  plantAt(support: BlockPos): PublicPlant | undefined {
    return this.contains(support) ? this.#supports.get(this.#supportKey(support)) : undefined;
  }

  /** A cleared or adopted prop no longer contributes its original mesh or collider. */
  visibleProp(id: string): boolean {
    return this.#propIndex.has(id) && !this.isCleared(id) && !this.plant(id);
  }

  /** Physical trunk envelope. For named entities pass the transform of the same projection. */
  plantContains(id: PlantKey, cell: BlockPos, entityPosition?: Vec3): boolean {
    const p = this.plant(id);
    if (!p || !this.contains(cell) || cell.y <= p.support.y || cell.y > p.support.y + p.height) return false;
    const index = this.#propIndex.get(id);
    if (id.startsWith("ent_") && !entityPosition) throw Error("Missing named plant pivot " + id);
    const b = plantFootprint(this.volume, p, index === undefined ? entityPosition : this.props[index]);
    return cell.x >= b.x && cell.x < b.x + b.width && cell.z >= b.z && cell.z < b.z + b.depth;
  }

  /** Dirty owners for both instance replacement and removal. Unchanged edits share records. */
  changedPlants(next: BlockStore): PlantKey[] {
    if (this.plants === next.plants) return [];
    const changed = this.plants.filter(p => p !== next.plant(p.ownerId)).map(p => p.ownerId);
    for (const p of next.plants) if (!this.plant(p.ownerId)) changed.push(p.ownerId);
    return changed.sort(comparePlantKeys);
  }

  /**
   * The water regions that verification labelled, by chunk index: 0 for a cell that is not water,
   * k + 1 for a cell in the region of `water[k]`; undefined for a chunk without water. Only a store
   * built from a full download has them; a store derived by an edit returns undefined. Read-only:
   * the arrays are shared.
   */
  get verifiedWaterLabels(): readonly (Uint16Array | undefined)[] | undefined {
    return this.#waterLabels;
  }

  /**
   * World fingerprint of this store's terrain, props and plants. Computed on first read and cached: it
   * hashes every chunk slot, so read it only where a summary is compared.
   */
  get fingerprint(): string {
    return (this.#fingerprint ??= worldFingerprint(this.#fingerprints, this.water, this.props, this.plants, this.#snowColumns()));
  }

  /** The snow-covered patches as the world fingerprint hashes them, in ascending patch order. Read-only: shared. */
  get snowColumns(): readonly SnowColumn[] {
    return this.#snowColumns();
  }

  /**
   * The snow cover level, 0 (bare), 1 (dusting) or 2 (deep), of the 4 x 4 column patch holding
   * block column (x, z). 0 outside the volume.
   */
  snowLevel(x: number, z: number): 0 | 1 | 2 {
    const s = this.volume.size;
    if (!(x >= 0 && z >= 0 && x < s.x && z < s.z)) return 0;
    return (this.#snow.get(snowKey(Math.floor(x), Math.floor(z))) ?? 0) as 0 | 1 | 2;
  }

  /** The snowy patches in the world fingerprint's order: ascending by z, then x. */
  #snowColumns(): SnowColumn[] {
    return (this.#snowList ??= [...this.#snow].sort((a, b) => a[0] - b[0])
      .map(([k, level]) => ({ x: (k % SNOW_STRIDE) * 4, z: Math.floor(k / SNOW_STRIDE) * 4, level })));
  }

  /** Chunk indices of every layer of the chunk column holding block column (x, z). */
  #snowChunks(x: number, z: number, into: Set<number>): void {
    for (let cy = 0; cy < this.chunkGrid.y; cy++) into.add(this.chunkIndex(x >> 4, cy, z >> 4));
  }

  /** Indices, ascending, of the chunks holding a patch whose snow level differs from `next`'s. Same volume only. */
  changedSnow(next: BlockStore): number[] {
    const out = new Set<number>();
    for (const key of new Set([...this.#snow.keys(), ...next.#snow.keys()])) {
      if (this.#snow.get(key) === next.#snow.get(key)) continue;
      this.#snowChunks((key % SNOW_STRIDE) * 4, Math.floor(key / SNOW_STRIDE) * 4, out);
    }
    return [...out].sort((a, b) => a - b);
  }

  /**
   * Verifies a full download against the rules (rules, world and every fingerprint, in that order)
   * and builds the store. Nothing is returned for a world that fails any check. Each chunk is
   * decoded once and hashed once.
   */
  static fromFull(world: BlockWorld, rules: BlockRules): BlockStore {
    const steps = BlockStore.#building(world, rules);
    for (;;) {
      const r = steps.next();
      if (r.done) return r.value;
    }
  }

  /**
   * fromFull, spread over several tasks: it verifies for about `budgetMillis`, awaits `pause`,
   * and repeats. The first slice runs before the first pause, and a load that paused pauses once
   * more before it resolves. The checks, their order, their messages and the store are fromFull's.
   */
  static async load(world: BlockWorld, rules: BlockRules, options: LoadOptions = {}): Promise<BlockStore> {
    const budget = options.budgetMillis ?? LOAD_SLICE_MILLIS;
    const pause = options.pause ?? yieldToTasks;
    const steps = BlockStore.#building(world, rules);
    for (let paused = false; ; paused = true) {
      const start = performance.now();
      let r = steps.next();
      while (!r.done && performance.now() - start < budget) r = steps.next();
      measure("block store slice", start);
      if (r.done) {
        // A sliced load hands its store over in a task of its own, apart from its last slice.
        if (paused) await pause();
        return r.value;
      }
      await pause();
    }
  }

  static *#building(world: BlockWorld, rules: BlockRules): Generator<void, BlockStore, void> {
    validateRules(rules);
    const verified = yield* verifyingWorld(world, rules);
    const s = world.volume.size;
    const count = (s.x / CHUNK_SIZE) * (s.y / CHUNK_SIZE) * (s.z / CHUNK_SIZE);
    const chunks: (Slot | undefined)[] = new Array<Slot | undefined>(count).fill(undefined);
    for (const d of verified.chunks) {
      chunks[d.chunk.i] = slotFrom(d.values, d.wet, d.chunk.revision, d.chunk.fingerprint);
      yield;
    }
    const wettable = new Uint8Array(rules.materials.length);
    rules.materials.forEach((m, i) => {
      wettable[i] = m.wettable ? 1 : 0;
    });
    const water = world.water.map((b) => structuredClone(b));
    const propIndex = new Map<string, number>();
    world.props.forEach((p, k) => {
      if (propIndex.has(p.id)) throw new Error(`prop ${k}: scenery id "${p.id}" is used twice`);
      propIndex.set(p.id, k);
    });
    return new BlockStore(
      {
        worldId: world.worldId,
        epoch: world.epoch,
        eventCursor: world.eventCursor,
        volume: structuredClone(world.volume),
        materials: [...world.materials],
        props: structuredClone(world.props),
        plants: structuredClone(world.plants),
        scatterSeed: world.scatterSeed,
      },
      wettable,
      propIndex,
      chunks,
      water,
      undefined,
      world.fingerprint, // verifyingWorld recomputed it
      verified.waterLabels,
      undefined,
      new Map((world.snow ?? []).map((p) => [snowKey(p.x, p.z), p.level])),
    );
  }

  /** Whether `pos` is an integer block coordinate inside the volume. */
  contains(pos: BlockPos): boolean {
    const s = this.volume.size;
    return (
      Number.isInteger(pos.x) && Number.isInteger(pos.y) && Number.isInteger(pos.z) &&
      pos.x >= 0 && pos.y >= 0 && pos.z >= 0 && pos.x < s.x && pos.y < s.y && pos.z < s.z
    );
  }

  /** Index of the chunk at chunk coordinates (cx, cy, cz): cx + nx * (cz + nz * cy). */
  chunkIndex(cx: number, cy: number, cz: number): number {
    return cx + this.chunkGrid.x * (cz + this.chunkGrid.z * cy);
  }

  /** Index of the chunk holding the in-volume block `pos`. */
  chunkIndexAt(pos: BlockPos): number {
    this.#need(pos);
    return this.chunkIndex(pos.x >> 4, pos.y >> 4, pos.z >> 4);
  }

  /** The chunk at `index`, an omitted chunk as all-air. Throws outside [0, chunkCount). */
  chunk(index: number): ChunkView {
    const c = this.#chunks[index];
    if (c !== undefined) return c;
    if (!Number.isInteger(index) || index < 0 || index >= this.chunkCount) {
      throw new RangeError(`chunk index ${index} is outside [0, ${this.chunkCount})`);
    }
    return omittedChunk();
  }

  /** Whether the store holds `index` explicitly (it is not an omitted all-air chunk). */
  isPresent(index: number): boolean {
    return this.#chunks[index] !== undefined;
  }

  chunkRevision(index: number): number {
    return this.chunk(index).revision;
  }

  chunkFingerprint(index: number): string {
    return this.chunk(index).fingerprint;
  }

  /** Material index of the in-volume block `pos`. Throws RangeError outside the volume. */
  materialAt(pos: BlockPos): number {
    this.#need(pos);
    const c = this.chunk(this.chunkIndex(pos.x >> 4, pos.y >> 4, pos.z >> 4));
    return c.cells === undefined ? c.uniform! : c.cells[cellIndex(pos.x & 15, pos.y & 15, pos.z & 15)]!;
  }

  /** Whether the in-volume block `pos` is wet. Throws RangeError outside the volume. */
  wetAt(pos: BlockPos): boolean {
    this.#need(pos);
    const c = this.chunk(this.chunkIndex(pos.x >> 4, pos.y >> 4, pos.z >> 4));
    if (c.wet === null) return false;
    const i = cellIndex(pos.x & 15, pos.y & 15, pos.z & 15);
    return (c.wet[i >> 3]! & (1 << (i & 7))) !== 0;
  }

  /** The water body with this id, if any. */
  waterBody(id: string): WaterBody | undefined {
    return this.water.find((b) => b.id === id);
  }

  /** Whether the prop with scenery ID `id` is cleared; false for an ID the store does not hold. */
  isCleared(id: string): boolean {
    const k = this.#propIndex.get(id);
    return k !== undefined && this.props[k]!.cleared === true;
  }

  /** IDs, ascending, of the cleared props. */
  clearedScenery(): string[] {
    return this.props.filter((p) => p.cleared === true).map((p) => p.id).sort(byId);
  }

  /**
   * Applies one authoritative change, as event `seq`, to an isolated candidate and verifies it:
   * every cell write checks the value it replaces, no cell is left wet on a material that is not
   * wettable, every touched chunk must match its stamp, and every scenery write names a prop of
   * the store once. Only touched chunks are hashed; the world fingerprint waits until it is read.
   * Props are copied on write. On any failure this throws BlockMismatchError and nothing is kept:
   * the change is applied whole or not at all, and this store never changes.
   */
  applyChange(change: BlockChange, seq: number): AppliedChange {
    if (!Number.isInteger(seq) || seq <= this.eventCursor) {
      throw new BlockMismatchError(`seq ${seq} is not after the store's cursor ${this.eventCursor}`);
    }
    const name = (m: number): string => (this.materials[m] === undefined ? `material ${m}` : `"${this.materials[m]}"`);
    const at = (p: BlockPos): string => `(${p.x},${p.y},${p.z})`;
    // Copy-on-write working chunks. Cells and wet bits of the store are shared and never written.
    const work = new Map<number, { cells: Uint16Array; wet: Uint8Array | null; ownWet: boolean }>();
    const open = (index: number) => {
      let w = work.get(index);
      if (w === undefined) {
        const c = this.chunk(index);
        const cells = c.cells !== undefined ? c.cells.slice() : new Uint16Array(CHUNK_CELLS).fill(c.uniform!);
        w = { cells, wet: c.wet, ownWet: false };
        work.set(index, w);
      }
      return w;
    };
    const written = new Map<string, BlockPos>();
    const locate = (p: BlockPos, what: string): [number, number] => {
      if (!this.contains(p)) throw new BlockMismatchError(`${what}: block ${at(p)} is outside the volume`);
      written.set(at(p), { x: p.x, y: p.y, z: p.z });
      return [this.chunkIndex(p.x >> 4, p.y >> 4, p.z >> 4), cellIndex(p.x & 15, p.y & 15, p.z & 15)];
    };

    const cellBodies: CellBody[] = [];
    change.cells.forEach((w, k) => {
      const [index, cell] = locate(w.pos, `write ${k}`);
      if (!Number.isInteger(w.to) || w.to < 0 || w.to >= this.materials.length) {
        throw new BlockMismatchError(`write ${k}: material ${w.to} is outside the table of ${this.materials.length}`, index);
      }
      const c = open(index);
      const now = c.cells[cell]!;
      if (now !== w.from) {
        throw new BlockMismatchError(`write ${k}: block ${at(w.pos)} is ${name(now)}, the change expects ${name(w.from)}`, index);
      }
      c.cells[cell] = w.to;
      if (w.body !== undefined) cellBodies.push({ pos: { x: w.pos.x, y: w.pos.y, z: w.pos.z }, body: w.body });
    });
    change.wet.forEach((w, k) => {
      const [index, cell] = locate(w.pos, `wet ${k}`);
      const c = open(index);
      if (!c.ownWet) {
        c.wet = c.wet === null ? new Uint8Array(WET_BYTES) : c.wet.slice();
        c.ownWet = true;
      }
      if (w.wet) c.wet![cell >> 3]! |= 1 << (cell & 7);
      else c.wet![cell >> 3]! &= ~(1 << (cell & 7));
    });

    const stamps = new Map<number, ChunkStamp>();
    for (const s of change.chunks) {
      if (!Number.isInteger(s.i) || s.i < 0 || s.i >= this.chunkCount) {
        throw new BlockMismatchError(`stamp: chunk ${s.i} is outside the chunk range [0, ${this.chunkCount})`);
      }
      if (stamps.has(s.i)) throw new BlockMismatchError(`stamp: chunk ${s.i} is stamped twice`, s.i);
      stamps.set(s.i, s);
    }

    const next = this.#chunks.slice();
    const fingerprints = this.#fingerprints.slice();
    const changed: number[] = [];
    for (const [index, w] of work) {
      const stamp = stamps.get(index);
      if (stamp === undefined) throw new BlockMismatchError(`chunk ${index} was written but the change states no fingerprint for it`, index);
      const wet = w.wet !== null && w.wet.some((b) => b !== 0) ? w.wet : null;
      if (wet !== null) {
        for (let byte = 0; byte < WET_BYTES; byte++) {
          for (let bits = wet[byte]!, k = 0; bits !== 0; k++, bits >>= 1) {
            const m = w.cells[(byte << 3) | k]!;
            if ((bits & 1) !== 0 && this.#wettable[m] === 0) {
              const i = (byte << 3) | k;
              const cx = index % this.chunkGrid.x, cz = Math.floor(index / this.chunkGrid.x) % this.chunkGrid.z;
              const cy = Math.floor(index / (this.chunkGrid.x * this.chunkGrid.z));
              const p = { x: cx * CHUNK_SIZE + (i & 15), y: cy * CHUNK_SIZE + (i >> 8), z: cz * CHUNK_SIZE + ((i >> 4) & 15) };
              throw new BlockMismatchError(`chunk ${index}: cell ${at(p)} is wet but ${name(m)} is not wettable`, index);
            }
          }
        }
      }
      const got = chunkFingerprint(w.cells, wet);
      if (got !== stamp.fingerprint) {
        throw new BlockMismatchError(`chunk ${index}: fingerprint after the change is "${got}", the change states "${stamp.fingerprint}"`, index);
      }
      next[index] = slotFrom(w.cells, wet, stamp.revision, got);
      if (got !== fingerprints[index]) changed.push(index);
      fingerprints[index] = got;
    }
    for (const stamp of stamps.values()) {
      if (work.has(stamp.i)) continue;
      // A stamped chunk the change did not write: its content must already match.
      if (fingerprints[stamp.i] !== stamp.fingerprint) {
        throw new BlockMismatchError(`chunk ${stamp.i}: fingerprint is "${fingerprints[stamp.i]}", the change states "${stamp.fingerprint}"`, stamp.i);
      }
      const c = this.chunk(stamp.i);
      if (c.revision !== stamp.revision) next[stamp.i] = stamp.revision === 0 && c.uniform === 0 && c.wet === null ? undefined : { ...c, revision: stamp.revision };
    }

    let water = this.water;
    const bodies: string[] = [];
    if (change.bodies.length > 0 || change.removedBodies.length > 0) {
      const map = new Map(this.water.map((b) => [b.id, b]));
      const removed = new Set<string>();
      for (const id of change.removedBodies) {
        if (removed.has(id)) throw new BlockMismatchError(`water body "${id}" is removed twice`);
        if (!map.delete(id)) throw new BlockMismatchError(`water body "${id}" is removed but the store has no such body`);
        removed.add(id);
        bodies.push(id);
      }
      const replaced = new Set<string>();
      for (const b of change.bodies) {
        if (removed.has(b.id)) throw new BlockMismatchError(`water body "${b.id}" is both replaced and removed`);
        if (replaced.has(b.id)) throw new BlockMismatchError(`water body "${b.id}" is replaced twice`);
        replaced.add(b.id);
        const old = map.get(b.id);
        if (old === undefined || !sameBody(old, b)) bodies.push(b.id);
        map.set(b.id, structuredClone(b));
      }
      water = [...map.values()].sort((a, b) => byId(a.id, b.id));
    }

    let ownProps: StaticProp[] | undefined;
    const scenery: string[] = [];
    const named = new Set<string>();
    change.scenery.forEach((w, k) => {
      const at = this.#propIndex.get(w.id);
      if (at === undefined) throw new BlockMismatchError(`scenery ${k}: the store has no prop "${w.id}"`);
      if (named.has(w.id)) throw new BlockMismatchError(`scenery "${w.id}" is written twice`);
      named.add(w.id);
      const p = this.props[at]!;
      const flipped = (p.cleared === true) !== w.cleared;
      const count = w.gathersLeft ?? p.gathersLeft;
      if (!flipped && count === p.gathersLeft) return;
      const { cleared: _, ...rest } = p;
      if (count !== undefined) rest.gathersLeft = count;
      (ownProps ??= this.props.slice())[at] = w.cleared ? { ...rest, cleared: true } : rest;
      if (flipped) scenery.push(w.id);
    });
    const props = ownProps ?? this.props;
    let plants = this.plants;
    if (change.plants) {
      // Remove first, even when upserts sorted before every old key on the wire.
      // Only the final population occupies supports and consumes active slots.
      const owners = new Map(this.#owners);
      for (const id of change.plants.removed) {
        if (!owners.delete(id)) throw new BlockMismatchError("Missing removed plant " + id);
        if (this.#propIndex.has(id) && !named.has(id)) throw new BlockMismatchError("Missing plant overlay " + id);
      }
      for (const p of change.plants.upserts) {
        owners.set(p.ownerId, structuredClone(p));
        if (owners.size > 32768) throw new BlockMismatchError("Too many active plants");
      }
      plants = [...owners.values()].sort((a, b) => comparePlantKeys(a.ownerId, b.ownerId));
    } else if (scenery.some(id => this.plant(id))) {
      throw new BlockMismatchError("Missing removal of adopted plant");
    }

    // Snow cover: each patch sets its level; a patch whose level does not change names no chunk.
    let snow = this.#snow;
    const snowChunks = new Set<number>();
    if (change.snow !== undefined && change.snow.length > 0) {
      const own = new Map(this.#snow);
      const s = this.volume.size;
      let last = -1;
      change.snow.forEach((p, k) => {
        if (!Number.isInteger(p.x) || !Number.isInteger(p.z) || p.x % 4 !== 0 || p.z % 4 !== 0 || p.x < 0 || p.z < 0 || p.x >= s.x || p.z >= s.z) {
          throw new BlockMismatchError(`snow ${k}: patch (${p.x},${p.z}) is not a multiple of 4 inside the ${s.x}x${s.z} columns of the volume`);
        }
        if (p.level !== 0 && p.level !== 1 && p.level !== 2) throw new BlockMismatchError(`snow ${k}: level ${p.level} is not 0, 1 or 2`);
        const key = snowKey(p.x, p.z);
        if (key <= last) throw new BlockMismatchError(`snow ${k}: patch (${p.x},${p.z}) is not after the one before it in z then x order`);
        last = key;
        if ((own.get(key) ?? 0) === p.level) return;
        if (p.level === 0) own.delete(key);
        else own.set(key, p.level);
        this.#snowChunks(p.x, p.z, snowChunks);
      });
      if (snowChunks.size > 0) snow = own;
    }

    changed.sort((a, b) => a - b);
    const store = new BlockStore(
      {
        worldId: this.worldId,
        epoch: this.epoch,
        eventCursor: seq,
        volume: this.volume,
        materials: this.materials,
        props,
        plants,
        scatterSeed: this.scatterSeed,
      },
      this.#wettable,
      this.#propIndex,
      next,
      water,
      fingerprints,
      undefined,
      undefined,
      this,
      snow,
    );
    return {
      store,
      changedChunks: changed,
      changedBodies: bodies.sort(byId),
      changedCells: [...written.values()],
      cellBodies,
      changedScenery: scenery.sort(byId),
      changedSnow: [...snowChunks].sort((a, b) => a - b),
    };
  }

  /** IDs, ascending, of the bodies that differ from `next`'s (added, removed or changed). */
  changedBodies(next: BlockStore): string[] {
    return changedBodies(this.water, next.water);
  }

  /** IDs, ascending, of the props whose `cleared` differs from `next`'s (an ID one store lacks counts as not cleared). */
  changedScenery(next: BlockStore): string[] {
    const ids = new Set([...this.props, ...next.props].map((p) => p.id));
    return [...ids].filter((id) => this.isCleared(id) !== next.isCleared(id)).sort(byId);
  }

  /** Indices, ascending, of the chunks whose fingerprint differs from `next`'s. Same volume only. */
  changedChunks(next: BlockStore): number[] {
    const a = this.volume;
    const b = next.volume;
    if (
      a.origin.x !== b.origin.x || a.origin.y !== b.origin.y || a.origin.z !== b.origin.z ||
      a.blockMeters !== b.blockMeters || a.chunkSize !== b.chunkSize ||
      a.size.x !== b.size.x || a.size.y !== b.size.y || a.size.z !== b.size.z
    ) {
      throw new Error("changedChunks: the stores have different volumes");
    }
    const out: number[] = [];
    for (let i = 0; i < this.chunkCount; i++) if (this.#fingerprints[i] !== next.#fingerprints[i]) out.push(i);
    return out;
  }

  #need(pos: BlockPos): void {
    if (!this.contains(pos)) throw new RangeError(`block (${pos.x},${pos.y},${pos.z}) is outside the volume`);
  }
}
