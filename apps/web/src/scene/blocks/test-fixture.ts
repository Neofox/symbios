// Test support only: nothing outside *.test.ts imports this module.
//
// Builds a verified BlockStore and Ground from a script of block writes, on the island's material
// rules with 0.5 m blocks. Block (bx, by, bz) has its minimum corner at origin + (bx, by, bz) / 2.

import {
  CHUNK_CELLS,
  cellIndex,
  chunkFingerprint,
  encodeRuns,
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

/** A body of water at `levelMm` anchored at `anchor` (the caller keeps the anchor canonical). */
export const body = (id: string, anchor: BlockPos, levelMm: number, kind: WaterBody["kind"] = "pool", falls: WaterBody["falls"] = []): WaterBody => ({
  id, kind, anchor, levelMm, ...(kind === "sea" ? {} : { volumeLiters: 1 }), falls,
});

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
  const nx = size.x / 16, ny = size.y / 16, nz = size.z / 16;
  const chunks: BlockChunk[] = [];
  const fps: string[] = [];
  for (let cy = 0; cy < ny; cy++)
    for (let cz = 0; cz < nz; cz++)
      for (let cx = 0; cx < nx; cx++) {
        const values = new Uint16Array(4096);
        for (let y = 0; y < 16; y++)
          for (let z = 0; z < 16; z++)
            for (let x = 0; x < 16; x++)
              values[x + 16 * (z + 16 * y)] = dense[cx * 16 + x + size.x * (cz * 16 + z + size.z * (cy * 16 + y))]!;
        const fingerprint = chunkFingerprint(values, null);
        const i = cx + nx * (cz + nz * cy);
        fps[i] = fingerprint;
        chunks.push({ i, revision: 0, fingerprint, data: encodeRuns(values) });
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
 * Writes `to` into each cell of a dry fixture as one edit, event `seq`, stamped with the shared
 * codec, and returns its edit publication with the Ground that follows it.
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
  const chunks = [...values].sort((a, b) => a[0] - b[0]).map(([i, v]) => ({ i, revision: seq, fingerprint: chunkFingerprint(v, null) }));
  const applied = store.applyChange({ cells, wet: [], bodies: [], removedBodies: [], chunks, scenery: [] }, seq);
  const pub: BlockPublication = { kind: "edit", previous: store, ...applied };
  return { pub, ground: f.ground.update(pub) };
}
