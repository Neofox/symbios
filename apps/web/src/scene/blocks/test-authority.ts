// Test support only: nothing outside *.test.ts imports this module.
//
// A stand-in for the Go authority of ADR 0012. It holds the true block world and its scenery,
// applies scripted edits with the shared codec (never with the viewer's own edit code), and serves
// the downloads, durable `blocks_changed` events and summaries a viewer would receive.

import {
  CHUNK_CELLS,
  CHUNK_SIZE,
  WET_BYTES,
  comparePlantKeys,
  type PlantEdits,
  type SnowColumn,
  type SnowPatch,
  cellIndex,
  chunkFingerprint,
  decodeRuns,
  decodeWet,
  encodeRuns,
  encodeWet,
  parse,
  worldFingerprint,
  type BlockCellChange,
  type BlockChangeCause,
  type BlockChunk,
  type BlockPos,
  type BlockRules,
  type BlockSummary,
  type BlockVolumeSpec,
  type BlockWorld,
  type Epoch,
  type StaticProp,
  type WaterBody,
  type WorldEvent,
  type WorldId,
} from "@symbios/contracts";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import tinyJson from "../../../../../contracts/v1/fixtures/valid/BlockWorld/tiny.json" with { type: "json" };
import type { BlockChange, CellWrite, ChunkStamp, SceneryWrite, WetWrite } from "./store.ts";

/** The contract's tiny world: 32 x 16 x 32 blocks, four chunks, a sea, a pool and a spring. */
export const tinyWorld = (): BlockWorld => parse("BlockWorld", structuredClone(tinyJson));

/** The island's material rules with tiny's own volume, as the contract tests use them. */
export function tinyRules(): BlockRules {
  const r = structuredClone(parse("WorldManifest", islandManifest).blocks);
  r.volume = structuredClone(tinyWorld().volume);
  return r;
}

/** A scripted edit. Materials are slugs; the authority fills in prior values and stamps. */
export interface Edit {
  /** The event's cause; "admin" when omitted. */
  readonly plants?: PlantEdits;
  readonly tick?: number;
  readonly cause?: BlockChangeCause;
  /** Cell writes in order; one that makes a cell liquid names its body (plan 5, I19). */
  readonly cells?: readonly { readonly pos: BlockPos; readonly to: string; readonly body?: string }[];
  readonly wet?: readonly WetWrite[];
  readonly bodies?: readonly WaterBody[];
  readonly removedBodies?: readonly string[];
  /** Scenery state after the edit; `gathersLeft` keeps the prop's value when omitted. */
  readonly scenery?: readonly { readonly id: string; readonly cleared: boolean; readonly gathersLeft?: number }[];
}

/** The creature every scripted edit is credited to. */
export const ACTOR = "ent_000001";

interface Chunk {
  values: Uint16Array;
  wet: Uint8Array;
  revision: number;
}

const byId = (a: WaterBody, b: WaterBody): number => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0);

export class Authority {
  readonly worldId: WorldId;
  readonly volume: BlockVolumeSpec;
  readonly materials: readonly string[];
  /** The props with their scenery state, as a download serves them (I14). */
  props: StaticProp[];
  plants: BlockWorld["plants"];
  readonly scatterSeed: number;
  epoch: Epoch | undefined;
  /** Last committed event, of any kind. */
  eventCursor: number;
  /** Seq of the last block, water or snow cover change (BlockSummary.revision). */
  blockRevision = 0;
  water: WaterBody[];
  /** The snowy 4 x 4 column patches, ascending by z then x (BlockWorld.snow). */
  snow: SnowColumn[];
  readonly #chunks: Chunk[];
  readonly #grid: { x: number; y: number; z: number };

  constructor(base: BlockWorld = tinyWorld(), epoch?: Epoch) {
    this.worldId = base.worldId;
    this.volume = structuredClone(base.volume);
    this.materials = [...base.materials];
    this.props = structuredClone(base.props);
    this.plants = structuredClone(base.plants);
    this.scatterSeed = base.scatterSeed;
    this.epoch = epoch ?? base.epoch;
    this.eventCursor = base.eventCursor;
    this.water = structuredClone(base.water).sort(byId);
    this.snow = structuredClone(base.snow ?? []);
    const s = base.volume.size;
    this.#grid = { x: s.x / CHUNK_SIZE, y: s.y / CHUNK_SIZE, z: s.z / CHUNK_SIZE };
    const count = this.#grid.x * this.#grid.y * this.#grid.z;
    this.#chunks = Array.from({ length: count }, () => ({ values: new Uint16Array(CHUNK_CELLS), wet: new Uint8Array(WET_BYTES), revision: 0 }));
    for (const c of base.chunks) {
      this.#chunks[c.i] = {
        values: decodeRuns(c.data, base.materials.length),
        wet: c.wet === undefined ? new Uint8Array(WET_BYTES) : decodeWet(c.wet),
        revision: c.revision,
      };
    }
  }

  material(slug: string): number {
    const m = this.materials.indexOf(slug);
    if (m < 0) throw new Error(`unknown material "${slug}"`);
    return m;
  }

  chunkIndexAt(pos: BlockPos): number {
    return (pos.x >> 4) + this.#grid.x * ((pos.z >> 4) + this.#grid.z * (pos.y >> 4));
  }

  materialAt(pos: BlockPos): number {
    return this.#chunks[this.chunkIndexAt(pos)]!.values[cellIndex(pos.x & 15, pos.y & 15, pos.z & 15)]!;
  }

  wetAt(pos: BlockPos): boolean {
    const i = cellIndex(pos.x & 15, pos.y & 15, pos.z & 15);
    return (this.#chunks[this.chunkIndexAt(pos)]!.wet[i >> 3]! & (1 << (i & 7))) !== 0;
  }

  chunkFingerprint(index: number): string {
    const c = this.#chunks[index]!;
    return chunkFingerprint(c.values, c.wet.some((b) => b !== 0) ? c.wet : null);
  }

  /** Commits an event that changes no block. */
  advance(seq: number): void {
    this.#commit(seq);
  }

  /**
   * Commits a snow_cover_changed event at `seq`: each patch sets its level (0 clears it). The world
   * fingerprint hashes snow cover, so the seq becomes the block summary's revision, as the runtime
   * stamps it. No chunk revision moves.
   */
  snowEvent(seq: number, patches: readonly SnowPatch[]): WorldEvent {
    this.#commit(seq);
    this.blockRevision = seq;
    const map = new Map(this.snow.map((p) => [p.z * 65536 + p.x, p.level]));
    for (const p of patches) {
      if (p.level === 0) map.delete(p.z * 65536 + p.x);
      else map.set(p.z * 65536 + p.x, p.level);
    }
    this.snow = [...map].sort((a, b) => a[0] - b[0]).map(([k, level]) => ({ x: k % 65536, z: Math.floor(k / 65536), level }));
    return { seq, worldId: this.worldId, tick: seq, simMillis: seq * 100, wallUnixMillis: 0, subjectIds: [],
      payload: { type: "snow_cover_changed", patches: structuredClone([...patches]) } };
  }

  /** Commits a block change at `seq` and returns it as the viewer receives it. */
  edit(seq: number, e: Edit): BlockChange {
    this.#commit(seq);
    const touched = this.#write(e);
    const chunks: ChunkStamp[] = [...touched].sort((a, b) => a - b).map((i) => {
      this.#chunks[i]!.revision = seq;
      return { i, revision: seq, fingerprint: this.chunkFingerprint(i) };
    });
    if (!e.plants || e.plants.part + 1 === e.plants.parts) this.blockRevision = seq;
    return { ...this.#lastWrites, chunks };
  }

  /** Commits a block change at `seq` and returns its durable `blocks_changed` event. */
  event(seq: number, e: Edit): WorldEvent {
    const change = this.edit(seq, e);
    const slug = (m: number): string => this.materials[m]!;
    const key = (p: BlockPos): string => `${p.x},${p.y},${p.z}`;
    // Every written cell, with its wet bit after the whole edit. A wet bit written without a
    // material change rides a change whose `from` equals its `to`.
    const changes: BlockCellChange[] = change.cells.map((w) => ({
      b: { ...w.pos }, from: slug(w.from), to: slug(w.to), wet: this.wetAt(w.pos), ...(w.body === undefined ? {} : { body: w.body }),
    }));
    const written = new Set(change.cells.map((w) => key(w.pos)));
    for (const w of change.wet) {
      if (written.has(key(w.pos))) continue;
      written.add(key(w.pos));
      const m = slug(this.materialAt(w.pos));
      changes.push({ b: { ...w.pos }, from: m, to: m, wet: this.wetAt(w.pos) });
    }
    return {
      seq,
      worldId: this.worldId,
      tick: e.tick ?? seq,
      simMillis: (e.tick ?? seq) * 100,
      wallUnixMillis: 0,
      actorId: ACTOR,
      subjectIds: [ACTOR],
      payload: {
        type: "blocks_changed",
        ...(e.plants ? { plants: structuredClone(e.plants) } : {}),
        cause: e.cause ?? "admin",
        changes,
        chunks: change.chunks.map((c) => ({ c: c.i, fingerprint: c.fingerprint })),
        scenery: (e.scenery ?? []).map((w) => ({ id: w.id, cleared: w.cleared, gathersLeft: this.props.find((p) => p.id === w.id)?.gathersLeft ?? 0 })),
        water: { bodies: change.bodies.map((b) => structuredClone(b)), removed: [...change.removedBodies] },
      },
    };
  }

  /**
   * Changes the world without an event or a revision: the drift a viewer finds only by comparing
   * a summary (or by a later change's stamps).
   */
  drift(e: Edit): void {
    this.#write(e);
  }

  /** The full download a viewer would receive now. */
  download(): BlockWorld {
    const chunks: BlockChunk[] = [];
    const fingerprints: string[] = [];
    this.#chunks.forEach((c, i) => {
      const dry = !c.wet.some((b) => b !== 0);
      const air = c.values.every((v) => v === 0);
      const fingerprint = chunkFingerprint(c.values, dry ? null : c.wet);
      fingerprints.push(fingerprint);
      if (air && dry && c.revision === 0) return;
      chunks.push({ i, revision: c.revision, fingerprint, data: encodeRuns(c.values), ...(dry ? {} : { wet: encodeWet(c.wet) }) });
    });
    return {
      format: 3, plants: structuredClone(this.plants),
      worldId: this.worldId,
      ...(this.epoch === undefined ? {} : { epoch: this.epoch }),
      eventCursor: this.eventCursor,
      volume: structuredClone(this.volume),
      materials: [...this.materials],
      chunks,
      water: structuredClone(this.water),
      props: structuredClone(this.props),
      ...(this.snow.length ? { snow: structuredClone(this.snow) } : {}),
      scatterSeed: this.scatterSeed,
      fingerprint: worldFingerprint(fingerprints, this.water, this.props, this.plants, this.snow),
    };
  }

  /** The block summary a snapshot or heartbeat would carry now. */
  summary(): BlockSummary {
    return { revision: this.blockRevision, fingerprint: this.download().fingerprint };
  }

  #lastWrites: Omit<BlockChange, "chunks"> = { cells: [], wet: [], bodies: [], removedBodies: [], scenery: [] };

  // Seqs between the last commit and this one were events that changed no block.
  #commit(seq: number): void {
    if (seq <= this.eventCursor) throw new Error(`authority: seq ${seq} is not after ${this.eventCursor}`);
    this.eventCursor = seq;
  }

  #write(e: Edit): Set<number> {
    const touched = new Set<number>();
    const cells: CellWrite[] = [];
    for (const w of e.cells ?? []) {
      const from = this.materialAt(w.pos);
      const to = this.material(w.to);
      this.#chunks[this.chunkIndexAt(w.pos)]!.values[cellIndex(w.pos.x & 15, w.pos.y & 15, w.pos.z & 15)] = to;
      touched.add(this.chunkIndexAt(w.pos));
      cells.push({ pos: { ...w.pos }, from, to, ...(w.body === undefined ? {} : { body: w.body }) });
    }
    for (const w of e.wet ?? []) {
      const i = cellIndex(w.pos.x & 15, w.pos.y & 15, w.pos.z & 15);
      const bits = this.#chunks[this.chunkIndexAt(w.pos)]!.wet;
      if (w.wet) bits[i >> 3]! |= 1 << (i & 7);
      else bits[i >> 3]! &= ~(1 << (i & 7));
      touched.add(this.chunkIndexAt(w.pos));
    }
    const removed = new Set(e.removedBodies ?? []);
    const replaced = new Map((e.bodies ?? []).map((b) => [b.id, structuredClone(b)]));
    this.water = [...this.water.filter((b) => !removed.has(b.id) && !replaced.has(b.id)), ...replaced.values()].sort(byId);
    const scenery: SceneryWrite[] = [];
    for (const w of e.scenery ?? []) {
      const k = this.props.findIndex((p) => p.id === w.id);
      if (k < 0) throw new Error(`authority: no prop "${w.id}"`);
      // A download names `cleared` only when true and `gathersLeft` only after the first gather.
      const { cleared: _, ...rest } = this.props[k]!;
      this.props[k] = { ...rest, ...(w.cleared ? { cleared: true } : {}), ...(w.gathersLeft !== undefined ? { gathersLeft: w.gathersLeft } : {}) };
      scenery.push({ ...w });
    }
    if (e.plants) {
      const map = new Map(this.plants.map(p => [p.ownerId, p]));
      for (const id of e.plants.removed) map.delete(id);
      for (const p of e.plants.upserts) map.set(p.ownerId, structuredClone(p));
      this.plants = [...map.values()].sort((a, b) => comparePlantKeys(a.ownerId, b.ownerId));
    }
    this.#lastWrites = {
      cells,
      wet: (e.wet ?? []).map((w) => ({ pos: { ...w.pos }, wet: w.wet })),
      bodies: [...replaced.values()].map((b) => structuredClone(b)),
      removedBodies: [...removed],
      scenery,
    };
    return touched;
  }

  /** The water cells of the region that contains `anchor` (6-connected, across chunks). */
  region(anchor: BlockPos): BlockPos[] {
    const fluid = new Set(this.materials.map((m, i) => (m === "water" ? i : -1)).filter((i) => i >= 0));
    const s = this.volume.size;
    const key = (p: BlockPos) => p.x + s.x * (p.z + s.z * p.y);
    const seen = new Set<number>([key(anchor)]);
    const out: BlockPos[] = [anchor];
    for (let head = 0; head < out.length; head++) {
      const p = out[head]!;
      for (const [dx, dy, dz] of [[-1, 0, 0], [1, 0, 0], [0, -1, 0], [0, 1, 0], [0, 0, -1], [0, 0, 1]] as const) {
        const q = { x: p.x + dx, y: p.y + dy, z: p.z + dz };
        if (q.x < 0 || q.y < 0 || q.z < 0 || q.x >= s.x || q.y >= s.y || q.z >= s.z) continue;
        if (seen.has(key(q)) || !fluid.has(this.materialAt(q))) continue;
        seen.add(key(q));
        out.push(q);
      }
    }
    return out;
  }
}

// ---- scripted operations on the tiny world ----

const dryIfWet = (a: Authority, cells: readonly BlockPos[]): WetWrite[] =>
  cells.filter((pos) => a.wetAt(pos)).map((pos) => ({ pos, wet: false }));

/** Digs a 2 x 2 x 2 hole into dry meadow in chunk 3. */
export function digAHole(a: Authority): Edit {
  const cells: BlockPos[] = [];
  for (const y of [13, 12]) for (const x of [24, 25]) for (const z of [24, 25]) cells.push({ x, y, z });
  return { cause: "dig", cells: cells.map((pos) => ({ pos, to: "air" })), wet: dryIfWet(a, cells) };
}

/** Builds a two-high cobble wall from x 14 to 17 at z 20, across the boundary of chunks 2 and 3. */
export function buildAWall(_a: Authority): Edit {
  const cells: { pos: BlockPos; to: string }[] = [];
  for (const y of [14, 15]) for (let x = 14; x <= 17; x++) cells.push({ pos: { x, y, z: 20 }, to: "cobble" });
  return { cause: "build", cells };
}

/**
 * Breaches the pond: its water drains, its wet bed and banks dry, the pool body is removed, and
 * the spring, whose falls fed the pool, now falls to the sea. A bank cell stays wet while another
 * face-neighbour still holds water (contact wetness, plan 5, W8). The dried cells are listed bed
 * first, then by ascending volume cell index.
 */
export function breachThePond(a: Authority): Edit {
  const pool = a.water.find((b) => b.id === "wb_pool");
  const spring = a.water.find((b) => b.id === "wb_spring");
  if (pool === undefined || spring === undefined) throw new Error("breachThePond: tiny has no pool or spring");
  const region = a.region(pool.anchor);
  const s = a.volume.size;
  const key = (p: BlockPos) => p.x + s.x * (p.z + s.z * p.y);
  const drained = new Set(region.map(key));
  const water = a.material("water");
  const inside = (p: BlockPos) => p.x >= 0 && p.y >= 0 && p.z >= 0 && p.x < s.x && p.y < s.y && p.z < s.z;
  const steps = [[-1, 0, 0], [1, 0, 0], [0, -1, 0], [0, 1, 0], [0, 0, -1], [0, 0, 1]] as const;
  const around = (p: BlockPos) => steps.map(([dx, dy, dz]) => ({ x: p.x + dx, y: p.y + dy, z: p.z + dz })).filter(inside);
  const stillWet = (p: BlockPos) => around(p).some((q) => !drained.has(key(q)) && a.materialAt(q) === water);
  const bed = region.map((p) => ({ x: p.x, y: p.y - 1, z: p.z })).filter((p) => a.wetAt(p) && !stillWet(p));
  const dried = new Set(bed.map(key));
  const banks = new Map<number, BlockPos>();
  for (const p of region) {
    for (const q of around(p)) {
      const k = key(q);
      if (!drained.has(k) && !dried.has(k) && a.wetAt(q) && !stillWet(q)) banks.set(k, q);
    }
  }
  const sides = [...banks].sort((x, y) => x[0] - y[0]).map(([, p]) => p);
  return {
    cells: region.map((pos) => ({ pos, to: "air" })),
    wet: [...bed, ...sides].map((pos) => ({ pos, wet: false })),
    removedBodies: ["wb_pool"],
    bodies: [{ ...structuredClone(spring), falls: spring.falls.map((f) => ({ at: { ...f.at }, to: "wb_sea" })) }],
  };
}

/** Two dirt cells south of the spring on x = 15, the last column of chunk 2; x = 16 is chunk 3. */
const SPRING_EDGE: readonly BlockPos[] = [{ x: 15, y: 12, z: 16 }, { x: 15, y: 12, z: 17 }];

/** Digs the two dirt cells of SPRING_EDGE; the first, beside the spring, was wet. */
export function digBesideTheSpring(a: Authority): Edit {
  return { cause: "dig", cells: SPRING_EDGE.map((pos) => ({ pos, to: "air" })), wet: dryIfWet(a, SPRING_EDGE) };
}

/**
 * The spring's next water step after digBesideTheSpring: one `flow` event that spreads the spring
 * into both dug cells (it keeps its level, so no body changes), then flips the contact wetness of
 * their neighbours (plan 5, W8, W11). The dirt at (16,12,17) becomes wet across the chunk edge, so
 * chunk 3 is stamped for a wet-only change (review focus 3).
 */
export function springSpreads(a: Authority): Edit {
  const water = a.material("water");
  const wettable = tinyRules().materials.map((m) => m.wettable);
  const s = a.volume.size;
  const key = (p: BlockPos) => p.x + s.x * (p.z + s.z * p.y);
  const filled = new Set(SPRING_EDGE.map(key));
  const steps = [[-1, 0, 0], [1, 0, 0], [0, -1, 0], [0, 1, 0], [0, 0, -1], [0, 0, 1]] as const;
  const inside = (p: BlockPos) => p.x >= 0 && p.y >= 0 && p.z >= 0 && p.x < s.x && p.y < s.y && p.z < s.z;
  const around = (p: BlockPos) => steps.map(([dx, dy, dz]) => ({ x: p.x + dx, y: p.y + dy, z: p.z + dz })).filter(inside);
  const flips = new Map<number, WetWrite>();
  for (const p of SPRING_EDGE) {
    for (const q of around(p)) {
      if (filled.has(key(q)) || !wettable[a.materialAt(q)]) continue;
      const wet = around(q).some((n) => filled.has(key(n)) || a.materialAt(n) === water);
      if (wet !== a.wetAt(q)) flips.set(key(q), { pos: q, wet });
    }
  }
  return {
    cause: "flow",
    cells: SPRING_EDGE.map((pos) => ({ pos, to: "water", body: "wb_spring" })),
    wet: [...flips].sort((x, y) => x[0] - y[0]).map(([, w]) => w),
  };
}
