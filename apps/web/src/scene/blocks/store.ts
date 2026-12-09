import {
  airFingerprint,
  CHUNK_CELLS,
  CHUNK_SIZE,
  cellIndex,
  chunkFingerprint,
  decodeRuns,
  decodeWet,
  validateRules,
  validateWorld,
  verifyFingerprints,
  worldFingerprint,
  type BlockChunk,
  type BlockPos,
  type BlockRules,
  type BlockVolumeSpec,
  type BlockWorld,
  type Epoch,
  type StaticProp,
  type WaterBody,
  type WorldId,
} from "@symbios/contracts";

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

/** An all-air, dry chunk at revision zero: what an omitted chunk means. */
let omitted: ChunkView | undefined;
const omittedChunk = (): ChunkView =>
  (omitted ??= { revision: 0, fingerprint: airFingerprint(), uniform: 0, cells: undefined, wet: null });

function slotOf(c: BlockChunk, materials: number, wettable: Uint8Array): Slot | undefined {
  const values = decodeRuns(c.data, materials);
  const wetBits = c.wet === undefined ? null : decodeWet(c.wet);
  if (wetBits !== null) {
    for (let byte = 0; byte < wetBits.length; byte++) {
      for (let bits = wetBits[byte]!, k = 0; bits !== 0; k++, bits >>= 1) {
        if ((bits & 1) !== 0 && wettable[values[(byte << 3) | k]!] === 0) {
          throw new Error(`chunk ${c.i}: cell ${(byte << 3) | k} is wet but its material is not wettable`);
        }
      }
    }
  }
  const got = chunkFingerprint(values, wetBits);
  if (got !== c.fingerprint) throw new Error(`chunk ${c.i}: fingerprint is "${c.fingerprint}", recomputed "${got}"`);
  const first = values[0]!;
  let uniform = true;
  for (let i = 1; i < CHUNK_CELLS; i++) {
    if (values[i] !== first) {
      uniform = false;
      break;
    }
  }
  const wet = wetBits !== null && wetBits.some((b) => b !== 0) ? wetBits : null;
  if (uniform && first === 0 && wet === null && c.revision === 0) return undefined; // omittable air
  return { revision: c.revision, fingerprint: c.fingerprint, uniform: uniform ? first : undefined, cells: uniform ? undefined : values, wet };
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
  /** World fingerprint of this store's chunks and water. */
  readonly fingerprint: string;
  readonly water: readonly WaterBody[];
  readonly props: readonly StaticProp[];
  readonly scatterSeed: number;
  readonly #chunks: readonly (Slot | undefined)[];
  readonly #fingerprints: readonly string[];
  readonly #wettable: Uint8Array;

  private constructor(
    base: Pick<BlockStore, "worldId" | "epoch" | "eventCursor" | "volume" | "materials" | "props" | "scatterSeed">,
    wettable: Uint8Array,
    chunks: readonly (Slot | undefined)[],
    water: readonly WaterBody[],
  ) {
    this.worldId = base.worldId;
    this.epoch = base.epoch;
    this.eventCursor = base.eventCursor;
    this.volume = base.volume;
    this.materials = base.materials;
    this.props = base.props;
    this.scatterSeed = base.scatterSeed;
    const s = base.volume.size;
    this.chunkGrid = { x: s.x / CHUNK_SIZE, y: s.y / CHUNK_SIZE, z: s.z / CHUNK_SIZE };
    this.chunkCount = chunks.length;
    this.#wettable = wettable;
    this.#chunks = chunks;
    // Every omitted slot is filled with the air fingerprint explicitly before hashing.
    const air = airFingerprint();
    this.#fingerprints = chunks.map((c) => c?.fingerprint ?? air);
    this.water = water;
    this.fingerprint = worldFingerprint(this.#fingerprints, water);
  }

  /**
   * Verifies a full download against the rules (rules, world and every fingerprint, in that order)
   * and builds the store. Nothing is returned for a world that fails any check.
   */
  static fromFull(world: BlockWorld, rules: BlockRules): BlockStore {
    validateRules(rules);
    validateWorld(world, rules);
    verifyFingerprints(world);
    const wettable = new Uint8Array(rules.materials.length);
    rules.materials.forEach((m, i) => {
      wettable[i] = m.wettable ? 1 : 0;
    });
    const s = world.volume.size;
    const count = (s.x / CHUNK_SIZE) * (s.y / CHUNK_SIZE) * (s.z / CHUNK_SIZE);
    const chunks: (Slot | undefined)[] = new Array<Slot | undefined>(count).fill(undefined);
    for (const c of world.chunks) chunks[c.i] = slotOf(c, world.materials.length, wettable);
    const water = world.water.map((b) => structuredClone(b));
    return new BlockStore(
      {
        worldId: world.worldId,
        epoch: world.epoch,
        eventCursor: world.eventCursor,
        volume: structuredClone(world.volume),
        materials: [...world.materials],
        props: structuredClone(world.props),
        scatterSeed: world.scatterSeed,
      },
      wettable,
      chunks,
      water,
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

  /**
   * Builds an isolated candidate: this store with `chunks` replacing their slots and `water`
   * replacing the whole body list. This store is untouched, and chunks not listed are shared.
   * Each chunk is decoded and checked against its own fingerprint; the candidate's `fingerprint`
   * is recomputed, so the caller compares it with the summary it expects before publishing. The
   * edit-event layer (Plan 4) owns the water-region invariants.
   */
  replaceChunks(chunks: readonly BlockChunk[], water: readonly WaterBody[]): BlockStore {
    const next = this.#chunks.slice();
    const seen = new Set<number>();
    for (const c of chunks) {
      if (!Number.isInteger(c.i) || c.i < 0 || c.i >= this.chunkCount) {
        throw new RangeError(`chunk ${c.i}: index is outside the chunk range [0, ${this.chunkCount})`);
      }
      if (seen.has(c.i)) throw new Error(`chunk ${c.i}: duplicate index`);
      seen.add(c.i);
      next[c.i] = slotOf(c, this.materials.length, this.#wettable);
    }
    const ids = new Set<string>();
    for (const b of water) {
      if (ids.has(b.id)) throw new Error(`water body "${b.id}": duplicate id`);
      ids.add(b.id);
    }
    const sorted = water.map((b) => structuredClone(b)).sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
    return new BlockStore(this, this.#wettable, next, sorted);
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
