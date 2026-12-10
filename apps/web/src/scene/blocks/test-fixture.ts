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
  type BlockPos,
  type BlockRules,
  type BlockWorld,
  type WaterBody,
} from "@symbios/contracts";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { Ground } from "./ground.ts";
import { BlockStore, type CellWrite } from "./store.ts";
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

export function rulesFor(size: Size, origin: BlockPos): BlockRules {
  const r: BlockRules = structuredClone(parse("WorldManifest", islandManifest).blocks);
  r.volume = { origin, blockMeters: 0.5, size, chunkSize: 16 };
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
): Fixture {
  const rules = rulesFor(size, origin);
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
    format: 1,
    worldId: "wld_test",
    eventCursor: 0,
    volume: structuredClone(rules.volume),
    materials: slugs,
    chunks,
    water,
    props: [],
    scatterSeed: 1,
    fingerprint: worldFingerprint(fps, water),
  };
  const store = BlockStore.fromFull(world, rules);
  return { store, rules, ground: Ground.fromStore(store, rules) };
}

/** Stone floor at block layers 0..3 everywhere. */
export function floor(set: Setter, size: Size = DEFAULT_SIZE): void {
  for (let x = 0; x < size.x; x++) for (let z = 0; z < size.z; z++) for (let y = 0; y < 4; y++) set(x, y, z, "stone");
}

/**
 * Writes `to` into each cell of a fixture as one edit, event `seq`, stamped with the shared codec,
 * and returns its edit publication with the Ground that follows it. Wet bits are kept as they are:
 * the written cells must not change contact wetness.
 */
export function editFixture(f: Fixture, writes: readonly { pos: BlockPos; to: string }[], seq = f.store.eventCursor + 1): { pub: BlockPublication; ground: Ground } {
  const store = f.store;
  const values = new Map<number, Uint16Array>();
  const cells: CellWrite[] = writes.map(({ pos, to }) => {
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
    return { pos, from, to: v[k]! };
  });
  const chunks = [...values].sort((a, b) => a[0] - b[0]).map(([i, v]) => ({ i, revision: seq, fingerprint: chunkFingerprint(v, store.chunk(i).wet) }));
  const applied = store.applyChange({ cells, wet: [], bodies: [], removedBodies: [], chunks, scenery: [] }, seq);
  const pub: BlockPublication = { kind: "edit", previous: store, ...applied };
  return { pub, ground: f.ground.update(pub) };
}
