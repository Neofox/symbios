// Test support only: nothing outside *.test.ts imports this module.
//
// Builds a verified BlockStore and Ground from a script of block writes, on the island's material
// rules with 0.5 m blocks. Block (bx, by, bz) has its minimum corner at origin + (bx, by, bz) / 2.

import {
  CHUNK_CELLS,
  WET_BYTES,
  baseMm,
  cellIndex,
  chunkFingerprint,
  encodeRuns,
  encodeWet,
  levelOf,
  litersAt,
  parse,
  worldFingerprint,
  type BlockChunk,
  type BlockMaterial,
  type BlockPos,
  type BlockRules,
  type BlockWorld,
  type WaterBody,
} from "@symbios/contracts";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { cottage } from "../../../../../assets/source/terrain/templates/cottage.ts";
import { stampCells } from "../../../../../assets/source/terrain/templates/template.ts";
import { Ground } from "./ground.ts";
import { BlockStore, type BlockChange, type CellWrite, type WetWrite } from "./store.ts";
import type { BlockPublication } from "./sync.ts";

export type Size = { x: number; y: number; z: number };
export type Setter = (x: number, y: number, z: number, slug: string) => void;

export interface Fixture {
  readonly store: BlockStore;
  readonly rules: BlockRules;
  readonly ground: Ground;
}

export const DEFAULT_SIZE: Size = { x: 32, y: 32, z: 32 };
export const DEFAULT_ORIGIN: BlockPos = { x: -4, y: -2, z: -4 };

/**
 * A second liquid for tests (plan 5, L4): it flows by its own rules, wets nothing and has no look
 * (LIQUID_LOOKS holds water only).
 */
export const TEST_SLURRY: BlockMaterial = {
  slug: "test_slurry", category: "fluid", diggable: false, placeable: false, wettable: false,
  liquid: { minDepthMm: 250, spillHeadMm: 250, lipLitersPerTick: 50, stepTicks: 10, wets: false },
};

/** The island's rules with this volume, and `extra` materials appended to its table. */
export function rulesFor(size: Size, origin: BlockPos, extra: readonly BlockMaterial[] = []): BlockRules {
  const r: BlockRules = structuredClone(parse("WorldManifest", islandManifest).blocks);
  r.volume = { origin, blockMeters: 0.5, size, chunkSize: 16 };
  r.materials.push(...structuredClone(extra));
  return r;
}

/**
 * A body of water at `levelMm` anchored at `anchor` (the caller keeps the anchor canonical). A
 * pool's volumeLiters is a placeholder: fixture() replaces it with the litres its region holds at
 * levelMm (plan 5, W1).
 */
export const body = (id: string, anchor: BlockPos, levelMm: number, kind: WaterBody["kind"] = "pool", falls: WaterBody["falls"] = []): WaterBody => ({
  id, kind, anchor, levelMm, ...(kind === "pool" ? { volumeLiters: 0 } : kind === "spring" ? { inflowLitersPerTick: 1 } : {}), falls,
});

const STEPS = [[-1, 0, 0], [1, 0, 0], [0, -1, 0], [0, 1, 0], [0, 0, -1], [0, 0, 1]] as const;

/**
 * Each pool's volumeLiters, from its region's cells per layer at its levelMm: the region is the
 * component of the anchor's liquid flooded from the anchor and the pending seeds. Throws when the
 * level is one levelOf cannot give back for that region, so a test picks a reachable level instead
 * of a volume being bent to fit.
 */
export function fillVolumes(water: WaterBody[], dense: Uint16Array, size: Size, rules: BlockRules): WaterBody[] {
  const at = (x: number, y: number, z: number) => x + size.x * (z + size.z * y);
  const inside = (x: number, y: number, z: number) => x >= 0 && y >= 0 && z >= 0 && x < size.x && y < size.y && z < size.z;
  const base = baseMm(rules.volume);
  return water.map((b) => {
    if (b.kind !== "pool") return b;
    const liquid = dense[at(b.anchor.x, b.anchor.y, b.anchor.z)]!;
    const seen = new Uint8Array(dense.length);
    const layers = new Int32Array(size.y);
    const queue: BlockPos[] = [b.anchor, ...(b.pending ?? [])];
    for (const p of queue) seen[at(p.x, p.y, p.z)] = 1;
    for (let head = 0; head < queue.length; head++) {
      const p = queue[head]!;
      layers[p.y]!++;
      for (const [dx, dy, dz] of STEPS) {
        const x = p.x + dx, y = p.y + dy, z = p.z + dz;
        if (!inside(x, y, z) || seen[at(x, y, z)] || dense[at(x, y, z)] !== liquid) continue;
        seen[at(x, y, z)] = 1;
        queue.push({ x, y, z });
      }
    }
    const volumeLiters = litersAt(base, layers, b.levelMm);
    const back = levelOf(base, layers, volumeLiters);
    if (back !== b.levelMm) throw new Error(`test fixture: ${b.id} at ${b.levelMm} mm holds ${volumeLiters} L, which give ${back} mm; pick a level levelOf reaches`);
    return { ...b, volumeLiters };
  });
}

/**
 * Contact wetness (plan 5, W8) over a dense volume (x fastest, then z, then y): a wettable cell is
 * wet when a face-neighbour inside the volume holds a liquid that wets.
 */
export function contactWet(dense: Uint16Array, size: Size, rules: BlockRules): (x: number, y: number, z: number) => boolean {
  const wettable = rules.materials.map((m) => m.wettable);
  const wets = rules.materials.map((m) => m.liquid?.wets === true);
  return (x, y, z) =>
    wettable[dense[x + size.x * (z + size.z * y)]!]! &&
    STEPS.some(([dx, dy, dz]) => {
      const qx = x + dx, qy = y + dy, qz = z + dz;
      return qx >= 0 && qy >= 0 && qz >= 0 && qx < size.x && qy < size.y && qz < size.z && wets[dense[qx + size.x * (qz + size.z * qy)]!]!;
    });
}

export function fixture(
  fill: (set: Setter) => void,
  water: WaterBody[],
  size: Size = DEFAULT_SIZE,
  origin: BlockPos = DEFAULT_ORIGIN,
  extra: readonly BlockMaterial[] = [],
  epoch?: string,
): Fixture {
  const rules = rulesFor(size, origin, extra);
  const slugs = rules.materials.map((m) => m.slug);
  const dense = new Uint16Array(size.x * size.y * size.z);
  fill((x, y, z, slug) => {
    const m = slugs.indexOf(slug);
    if (m < 0) throw new Error(`unknown material ${slug}`);
    dense[x + size.x * (z + size.z * y)] = m;
  });
  water = fillVolumes(water, dense, size, rules);
  const wetAt = contactWet(dense, size, rules);
  const nx = size.x / 16, ny = size.y / 16, nz = size.z / 16;
  const chunks: BlockChunk[] = [];
  const fps: string[] = [];
  for (let cy = 0; cy < ny; cy++)
    for (let cz = 0; cz < nz; cz++)
      for (let cx = 0; cx < nx; cx++) {
        const values = new Uint16Array(4096);
        const bits = new Uint8Array(WET_BYTES);
        let wet = false;
        for (let y = 0; y < 16; y++)
          for (let z = 0; z < 16; z++)
            for (let x = 0; x < 16; x++) {
              const k = x + 16 * (z + 16 * y);
              values[k] = dense[cx * 16 + x + size.x * (cz * 16 + z + size.z * (cy * 16 + y))]!;
              if (wetAt(cx * 16 + x, cy * 16 + y, cz * 16 + z)) {
                bits[k >> 3]! |= 1 << (k & 7);
                wet = true;
              }
            }
        const fingerprint = chunkFingerprint(values, wet ? bits : null);
        const i = cx + nx * (cz + nz * cy);
        fps[i] = fingerprint;
        chunks.push({ i, revision: 0, fingerprint, data: encodeRuns(values), ...(wet ? { wet: encodeWet(bits) } : {}) });
      }
  const world: BlockWorld = {
    format: 3, plants: [],
    worldId: "wld_test",
    ...(epoch === undefined ? {} : { epoch }),
    eventCursor: 0,
    volume: structuredClone(rules.volume),
    materials: slugs,
    chunks,
    water,
    props: [],
    scatterSeed: 1,
    fingerprint: worldFingerprint(fps, water, [], []),
  };
  const store = BlockStore.fromFull(world, rules);
  return { store, rules, ground: Ground.fromStore(store, rules) };
}

/** Stone floor at block layers 0..3 everywhere. */
export function floor(set: Setter, size: Size = DEFAULT_SIZE): void {
  for (let x = 0; x < size.x; x++) for (let z = 0; z < size.z; z++) for (let y = 0; y < 4; y++) set(x, y, z, "stone");
}

/** Where cottageFixture stamps the cottage: its footprint's minimum corner, on the floor's first free layer. */
export const COTTAGE_AT: BlockPos = { x: 10, y: 4, z: 10 };

/**
 * The cottage template (plan 6) stamped at quarter turn 0 at COTTAGE_AT on the stone floor, as the island
 * stamps it, then `extra` written over it. Its overhang ring reaches x 9–18 and z 9–20.
 */
export function cottageFixture(extra?: (set: Setter) => void, epoch?: string): Fixture {
  return fixture((set) => {
    floor(set);
    for (const c of stampCells({ template: cottage(), anchor: COTTAGE_AT, rotation: 0 })) set(c.x, c.y, c.z, c.material);
    extra?.(set);
  }, [], DEFAULT_SIZE, DEFAULT_ORIGIN, [], epoch);
}

/**
 * Writes `to` into each cell of a fixture as one edit, event `seq`, stamped with the shared codec,
 * and returns its edit publication with the Ground that follows it. A write may name a body. Wet
 * bits are kept as they are: the written cells must not change contact wetness, and a write that
 * would (on itself or a face-neighbour) throws (the Task 2 review's Minor 7).
 */
export function editFixture(f: Fixture, writes: readonly { pos: BlockPos; to: string; body?: string }[], seq = f.store.eventCursor + 1): { pub: BlockPublication; ground: Ground } {
  const store = f.store;
  const values = new Map<number, Uint16Array>();
  const cells: CellWrite[] = writes.map(({ pos, to, body }) => {
    const i = store.chunkIndexAt(pos);
    let v = values.get(i);
    if (v === undefined) {
      const c = store.chunk(i);
      v = c.cells !== undefined ? c.cells.slice() : new Uint16Array(CHUNK_CELLS).fill(c.uniform!);
      values.set(i, v);
    }
    const k = cellIndex(pos.x & 15, pos.y & 15, pos.z & 15);
    const from = v[k]!;
    v[k] = store.materials.indexOf(to);
    return { pos, from, to: v[k]!, ...(body === undefined ? {} : { body }) };
  });
  requireWetnessKept(f, values, writes.map((w) => w.pos));
  const chunks = [...values].sort((a, b) => a[0] - b[0]).map(([i, v]) => ({ i, revision: seq, fingerprint: chunkFingerprint(v, store.chunk(i).wet) }));
  const applied = store.applyChange({ cells, wet: [], bodies: [], removedBodies: [], chunks, scenery: [] }, seq);
  const pub: BlockPublication = { kind: "edit", previous: store, ...applied };
  return { pub, ground: f.ground.update(pub) };
}

/**
 * Throws when the edit `values` (chunk index to its cells after the edit) would change contact
 * wetness (W8) at a written cell or a face-neighbour of one: editFixture keeps the wet bits.
 */
function requireWetnessKept(f: Fixture, values: ReadonlyMap<number, Uint16Array>, written: readonly BlockPos[]): void {
  const store = f.store;
  const wettable = f.rules.materials.map((m) => m.wettable);
  const wets = f.rules.materials.map((m) => m.liquid?.wets === true);
  const after = (p: BlockPos): number => values.get(store.chunkIndexAt(p))?.[cellIndex(p.x & 15, p.y & 15, p.z & 15)] ?? store.materialAt(p);
  const near = (p: BlockPos): BlockPos[] => STEPS.map(([dx, dy, dz]) => ({ x: p.x + dx, y: p.y + dy, z: p.z + dz })).filter((q) => store.contains(q));
  for (const w of written) {
    for (const p of [w, ...near(w)]) {
      const wet = wettable[after(p)]! && near(p).some((q) => wets[after(q)]!);
      if (wet !== store.wetAt(p)) throw new Error(`editFixture: the write at (${w.x},${w.y},${w.z}) makes (${p.x},${p.y},${p.z}) ${wet ? "wet" : "dry"}; use editBetween`);
    }
  }
}

/** How `editBetween` names the body of each cell it makes liquid. */
export interface EditOptions {
  /** The event's seq; the store's next by default. */
  readonly seq?: number;
  /**
   * The body a cell that becomes liquid names; by default the body whose region holds it in the
   * after world, as its verification labelled it: the owner after the step's merges, which is the
   * contract (plan 5, V1; a same-tick split relabels after the write, and the viewer floods each
   * fresh body from its anchor). A test may name another one, such as a body the same
   * event removes, to check that the viewer tolerates it by placing the cell by adjacency or by
   * labelling everything again.
   */
  readonly body?: (pos: BlockPos) => string | undefined;
}

/**
 * The block change that turns `before` into `after` (two fixtures of one volume and rules), as
 * the authority would send it: every cell whose material differs, ascending by cell index, with
 * its wet bit after; then every cell whose wet bit alone flips; every body that differs, and
 * every body `after` lacks; every chunk either touches, stamped with `after`'s fingerprint.
 * `after` passed full verification, so its levels, volumes, wet bits and regions are the oracle.
 */
export function changeBetween(before: Fixture, after: Fixture, options: EditOptions = {}): BlockChange {
  const a = before.store, b = after.store;
  const seq = options.seq ?? a.eventCursor + 1;
  const s = a.volume.size;
  const fluid = before.rules.materials.map((m) => m.category === "fluid");
  const cells: CellWrite[] = [];
  const wet: WetWrite[] = [];
  const wetOnly: WetWrite[] = [];
  const chunks = new Set<number>();
  for (let y = 0; y < s.y; y++)
    for (let z = 0; z < s.z; z++)
      for (let x = 0; x < s.x; x++) {
        const pos = { x, y, z };
        const from = a.materialAt(pos), to = b.materialAt(pos);
        const w = b.wetAt(pos);
        if (from !== to) {
          const liquid = fluid[to] === true;
          const body = liquid ? (options.body?.(pos) ?? after.ground.waterAtCell(pos)?.id) : undefined;
          if (liquid && body === undefined) throw new Error(`changeBetween: (${x},${y},${z}) becomes liquid in no body`);
          cells.push({ pos, from, to, ...(body === undefined ? {} : { body }) });
          wet.push({ pos, wet: w });
          chunks.add(a.chunkIndexAt(pos));
        } else if (a.wetAt(pos) !== w) {
          wetOnly.push({ pos, wet: w });
          chunks.add(a.chunkIndexAt(pos));
        }
      }
  const same = (p: WaterBody, q: WaterBody | undefined) => q !== undefined && JSON.stringify(p) === JSON.stringify(q);
  return {
    cells,
    wet: [...wet, ...wetOnly],
    bodies: b.water.filter((w) => !same(w, a.waterBody(w.id))).map((w) => structuredClone(w)),
    removedBodies: a.water.filter((w) => b.waterBody(w.id) === undefined).map((w) => w.id),
    chunks: [...chunks].sort((p, q) => p - q).map((i) => ({ i, revision: seq, fingerprint: b.chunkFingerprint(i) })),
    scenery: [],
  };
}

/**
 * `changeBetween` applied to `before`'s store as an edit publication, with the Ground that
 * follows it from `before`'s. The applied store's world fingerprint must equal `after`'s.
 */
export function editBetween(before: Fixture, after: Fixture, options: EditOptions = {}): { change: BlockChange; pub: BlockPublication; ground: Ground } {
  const seq = options.seq ?? before.store.eventCursor + 1;
  const change = changeBetween(before, after, { ...options, seq });
  const applied = before.store.applyChange(change, seq);
  if (applied.store.fingerprint !== after.store.fingerprint) throw new Error("editBetween: the change does not reproduce the after world");
  const pub: BlockPublication = { kind: "edit", previous: before.store, ...applied };
  return { change, pub, ground: before.ground.update(pub) };
}
