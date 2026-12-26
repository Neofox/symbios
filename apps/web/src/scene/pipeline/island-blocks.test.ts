import seed from "../../../../../worlds/island/entities.json" with { type: "json" };
import { baseMm, cellIndex, decodeRuns, decodeWet, levelOf, parse, validateRules, validateWorld, verifyFingerprints, type BlockWorld, type WaterBody } from "@symbios/contracts";
import { readFileSync } from "node:fs";
import { gunzipSync } from "node:zlib";
import { describe, expect, it } from "vitest";
import catalogFile from "../../../../../assets/runtime/manifest.json" with { type: "json" };
import manifestFile from "../../../../../worlds/island/manifest.json" with { type: "json" };
import island from "../../../../../assets/source/terrain/island.terrain.ts";
import { cellHeight, cellSurface, RAMP_DELTA, SURFACES, validateTerrain, validateTerrainAssets, worldToCell, type RampDir, type Surface, type TerrainData } from "./island-authoring.ts";
import { applyGeology } from "./geology.ts";
import { buildColumns, convertIsland, emitProps, mergeBodies, SEA_LEVEL_MM, SURFACE_MATERIAL } from "./island-blocks.ts";
import { footprintBox, islandStamps } from "./island-stamps.ts";
import { assignSceneryIds, formatSceneryLedger, parseSceneryLedger } from "./scenery-ids.ts";

// Every check below reads the converted world back through the contract codec, and derives what
// it expects from the terrain itself, not from the converter's internals.

const t = island.build();
const manifest = parse("WorldManifest", manifestFile);
const entities = seed.entities.map(e => parse("Entity", e));
const rules = manifest.blocks;
const worldId = manifest.worldId;
const assetManifest = parse("AssetManifest", catalogFile);
const ledgerFile = new URL("../../../../../assets/source/terrain/scenery-ids.json", import.meta.url);
// The island's scenery ids come from its committed ledger, as in build-assets.ts.
const committedLedger = () => parseSceneryLedger(readFileSync(ledgerFile, "utf8"));
let converted: BlockWorld | undefined;
// The island's stamps, as build-assets.ts passes them; the synthetic water cases below pass none, so a
// refusal they expect comes from their water, not from a stamp on their changed ground.
const stamps = islandStamps(t);
// The columns a stamp wrote a block into hold its blocks (and its foundation), not the heightfield's ground:
// the checks below that derive a column from the heightfield skip them, and only them. A footprint column
// without a cell, and a column whose every block the cover rule left out, keep their ground. The
// confinement overlay (docs/superpowers/evidence/2026-12-21-plan6/_confine) checks that stamping changes
// no cell outside the stamps' boxes. world() fills the set; every check that reads it decodes world() first.
const stampColumns = new Set<string>();
const stamped = (x: number, z: number) => stampColumns.has(`${x},${z}`);
const world = (): BlockWorld =>
  (converted ??= convertIsland(t, manifest, entities, committedLedger(), stamps, (writes) => {
    for (const { kept } of writes) for (const w of kept) stampColumns.add(`${w.x},${w.z}`);
  }));

const X = 512;
const Y = 80;
const Z = 512;
const index = (x: number, y: number, z: number) => x + X * (z + Z * y);
const inVolume = (x: number, y: number, z: number) => x >= 0 && y >= 0 && z >= 0 && x < X && y < Y && z < Z;
const blockBottom = (y: number) => -8 + 0.5 * y;

interface Decoded {
  materials: Record<string, number>;
  block(x: number, y: number, z: number): number;
  wet(x: number, y: number, z: number): boolean;
  /** Highest block of the column that is neither air nor water. */
  topSolid(x: number, z: number): number;
  /** Highest water block of the column, or -1. */
  topWater(x: number, z: number): number;
  isSolid(m: number): boolean;
  wetCount: number;
}

let decodedCache: Decoded | undefined;
function decoded(): Decoded {
  if (decodedCache) return decodedCache;
  const w = world();
  const values = new Uint16Array(X * Y * Z);
  const wet = new Uint8Array(X * Y * Z);
  let wetCount = 0;
  for (const c of w.chunks) {
    const cx = c.i % 32, cz = Math.floor(c.i / 32) % 32, cy = Math.floor(c.i / 1024);
    const v = decodeRuns(c.data, w.materials.length);
    const bits = c.wet === undefined ? null : decodeWet(c.wet);
    for (let y = 0; y < 16; y++) for (let z = 0; z < 16; z++) for (let x = 0; x < 16; x++) {
      const i = cellIndex(x, y, z);
      const at = index(cx * 16 + x, cy * 16 + y, cz * 16 + z);
      values[at] = v[i]!;
      if (bits && (bits[i >> 3]! >> (i & 7)) & 1) {
        wet[at] = 1;
        wetCount++;
      }
    }
  }
  const materials = Object.fromEntries(w.materials.map((m, i) => [m, i]));
  const AIR = materials.air!;
  const WATER = materials.water!;
  const block = (x: number, y: number, z: number) => (inVolume(x, y, z) ? values[index(x, y, z)]! : -1);
  const isSolid = (m: number) => m > 0 && m !== AIR && m !== WATER;
  decodedCache = {
    materials,
    block,
    wet: (x, y, z) => inVolume(x, y, z) && wet[index(x, y, z)] === 1,
    topSolid(x, z) {
      for (let y = Y - 1; y >= 0; y--) if (isSolid(block(x, y, z))) return y;
      return -1;
    },
    topWater(x, z) {
      for (let y = Y - 1; y >= 0; y--) if (block(x, y, z) === WATER) return y;
      return -1;
    },
    isSolid,
    wetCount,
  };
  return decodedCache;
}

const ground = (cx: number, cz: number) => t.origin.y + cellHeight(t, cx, cz) * t.heightStepMeters;
const pondOf = new Map<number, string>();
for (const p of t.ponds) for (const c of p.cells) pondOf.set(c, p.id);

// The body graph of today's island: river_12, rim_12 and sump_12 share the lake's 5.625 m and touch
// it, and inlet_06 the pond's 2.625 m, so each is one body under the site's name. Every other pond
// is its own body.
const MERGED: Record<string, string> = { river_12: "wb_lake", rim_12: "wb_lake", sump_12: "wb_lake", inlet_06: "wb_pond" };
/** The body of a block column, from the terrain: its pond, the sea below 0.375 m, or none. */
function bodyOfColumn(x: number, z: number): string | undefined {
  const cx = x >> 1, cz = z >> 1;
  const pond = pondOf.get(cz * t.gridWidth + cx);
  if (pond !== undefined) return MERGED[pond] ?? `wb_${pond}`;
  return ground(cx, cz) < 0.375 ? "wb_sea" : undefined;
}

// The exported bodies, by id: kind and level (mm). Every pool spills down a chain to the sea; the
// spring heads the river through the lake.
const BODIES: [string, WaterBody["kind"], number][] = [
  ["wb_brook_02", "pool", 625], ["wb_brook_04", "pool", 1625], ["wb_brook_05", "pool", 2125],
  ["wb_creek_07", "pool", 3125], ["wb_creek_08", "pool", 3625], ["wb_creek_09", "pool", 4125],
  ["wb_creek_10", "pool", 4625], ["wb_creek_14", "pool", 6625], ["wb_creek_15", "pool", 7125],
  ["wb_creek_16", "pool", 7625], ["wb_inlet_07", "pool", 3125], ["wb_lake", "pool", 5625],
  ["wb_pond", "pool", 2625], ["wb_rill_a_02", "pool", 625], ["wb_rill_a_03", "pool", 1125],
  ["wb_rill_a_04", "pool", 1625], ["wb_rill_b_02", "pool", 625], ["wb_rill_b_03", "pool", 1125],
  ["wb_rill_b_04", "pool", 1625], ["wb_rill_c_02", "pool", 625], ["wb_rill_c_04", "pool", 1625],
  ["wb_rill_d_02", "pool", 625], ["wb_rill_d_03", "pool", 1125], ["wb_rill_w_02", "pool", 625],
  ["wb_rill_w_03", "pool", 1125], ["wb_rim_16", "pool", 7625], ["wb_rim_18", "pool", 8625],
  ["wb_rim_19", "pool", 9125], ["wb_river_02", "pool", 625], ["wb_river_04", "pool", 1625],
  ["wb_river_05", "pool", 2125], ["wb_river_07", "pool", 3125], ["wb_river_08", "pool", 3625],
  ["wb_river_11", "pool", 5125], ["wb_river_16", "spring", 7625], ["wb_sea", "sea", 375],
  ["wb_sump_13", "pool", 6125],
];

// Each pool's falls land on one lower body: "upper>lower".
const PAIRS = [
  "wb_brook_02>wb_sea", "wb_brook_04>wb_brook_02", "wb_brook_05>wb_brook_04",
  "wb_creek_07>wb_sea", "wb_creek_08>wb_creek_07", "wb_creek_09>wb_creek_08", "wb_creek_10>wb_creek_09",
  "wb_creek_14>wb_creek_10", "wb_creek_15>wb_creek_14", "wb_creek_16>wb_creek_15",
  "wb_inlet_07>wb_pond", "wb_lake>wb_river_11", "wb_pond>wb_brook_05",
  "wb_rill_a_02>wb_sea", "wb_rill_a_03>wb_rill_a_02", "wb_rill_a_04>wb_rill_a_03",
  "wb_rill_b_02>wb_sea", "wb_rill_b_03>wb_rill_b_02", "wb_rill_b_04>wb_rill_b_03",
  "wb_rill_c_02>wb_sea", "wb_rill_c_04>wb_rill_c_02", "wb_rill_d_02>wb_sea", "wb_rill_d_03>wb_rill_d_02",
  "wb_rill_w_02>wb_sea", "wb_rill_w_03>wb_rill_w_02",
  "wb_rim_16>wb_lake", "wb_rim_18>wb_rim_16", "wb_rim_19>wb_rim_18",
  "wb_river_02>wb_sea", "wb_river_04>wb_river_02", "wb_river_05>wb_river_04", "wb_river_07>wb_river_05",
  "wb_river_08>wb_river_07", "wb_river_11>wb_river_08", "wb_river_16>wb_lake", "wb_sump_13>wb_lake",
];

function forEachColumn(f: (x: number, z: number) => void): void {
  for (let z = 0; z < Z; z++) for (let x = 0; x < X; x++) f(x, z);
}

describe("convertIsland", { timeout: 60_000 }, () => {
  it("validates as BlockWorld and against the manifest's rules", () => {
    const w = world();
    const wire = parse("BlockWorld", JSON.parse(JSON.stringify(w)));
    validateRules(rules);
    validateWorld(wire, rules);
    verifyFingerprints(wire);
    expect(wire.format).toBe(3);
    expect(wire.worldId).toBe(manifest.worldId);
    expect(wire.eventCursor).toBe(0);
    expect(wire.epoch).toBeUndefined();
    expect(wire.scatterSeed).toBe(t.scatterSeed);
    expect(wire.volume).toEqual(rules.volume);
    expect(wire.materials).toEqual(rules.materials.map((m) => m.slug));
    for (const c of wire.chunks) {
      expect(c.revision).toBe(0);
      // Only an all-air, dry chunk may be omitted; every one of those is.
      const allAir = decodeRuns(c.data, wire.materials.length).every((v) => v === 0);
      expect(allAir && c.wet === undefined, `chunk ${c.i}`).toBe(false);
    }
    expect(SEA_LEVEL_MM).toBe(375);
    expect(SURFACE_MATERIAL).toEqual({
      grass: "grass", meadow: "meadow_grass", forest: "forest_floor", autumn: "autumn_floor", glade: "glade_moss", marsh: "marsh",
      dirt: "dirt", path: "path", tilled: "tilled_soil", pond_bed: "pond_bed",
      sand: "sand", dune: "dune_sand", clay: "clay", stone: "stone", rock: "rock",
      peat: "peat", loam: "loam", gravel: "gravel",
    });
  });

  it("puts every column's top at its cell's ground height", () => {
    const d = decoded();
    let bad = 0;
    forEachColumn((x, z) => {
      if (stamped(x, z)) return;
      const top = blockBottom(d.topSolid(x, z) + 1);
      const want = ground(x >> 1, z >> 1);
      if (top !== want && bad++ < 5) expect(top, `column ${x},${z}`).toBe(want);
    });
    expect(bad).toBe(0);
  });

  it("keeps the mushroom glade below the forest with an open eastern spillway", () => {
    const d = decoded();
    // Check a two-metre-wide strip across the west glade's moss down to creek_15, its spillway.
    // A raised lip between the moss and the creek would trap runoff again.
    const column = (metres: number, origin: number) => Math.floor((metres - origin) / rules.volume.blockMeters);
    const x = (metres: number) => column(metres, rules.volume.origin.x);
    for (let z = column(-23, rules.volume.origin.z); z < column(-21, rules.volume.origin.z); z++) {
      const floor = d.topSolid(x(-76), z);
      expect(floor).toBeLessThan(d.topSolid(x(-88), z));
      let previous = floor;
      for (let i = x(-76); i < x(-68); i++) {
        const top = d.topSolid(i, z);
        expect(top, `uphill at block ${i},${z}`).toBeLessThanOrEqual(previous);
        previous = top;
      }
      expect(previous).toBeLessThan(floor);
      expect(d.topSolid(x(-68), z)).toBeLessThan(previous);
      expect(bodyOfColumn(x(-68), z)).toBe("wb_creek_15");
      expect(d.topWater(x(-68), z), `creek at block ${x(-68)},${z}`).toBeGreaterThan(d.topSolid(x(-68), z));
    }
  });

  it("keeps the coastline", () => {
    const d = decoded();
    const { air, water } = d.materials;
    let bad = 0;
    forEachColumn((x, z) => {
      if (stamped(x, z)) return;
      const cx = x >> 1, cz = z >> 1;
      const top = d.topSolid(x, z);
      const wet = pondOf.has(cz * t.gridWidth + cx) || ground(cx, cz) < 0.25;
      const ok = (d.block(x, top + 1, z) === water) === wet;
      // Above the top: water (if any), then only air.
      let y = top + 1;
      while (y < Y && d.block(x, y, z) === water) y++;
      let airAbove = true;
      for (; y < Y; y++) if (d.block(x, y, z) !== air) airAbove = false;
      if ((!ok || !airAbove) && bad++ < 5) expect({ ok, airAbove }, `column ${x},${z}`).toEqual({ ok: true, airAbove: true });
    });
    expect(bad).toBe(0);
  });

  it("turns ramps into one-block steps", () => {
    const d = decoded();
    expect(t.ramps.length).toBe(107);
    for (const r of t.ramps) {
      const [dx, dz] = RAMP_DELTA[r.dir];
      expect(ground(r.x + dx, r.z + dz) - ground(r.x, r.z)).toBe(0.5);
      for (const sx of [0, 1]) for (const sz of [0, 1]) {
        const x = 2 * r.x + sx, z = 2 * r.z + sz;
        expect(blockBottom(d.topSolid(x, z) + 1), `ramp ${r.x},${r.z}`).toBe(ground(r.x, r.z));
        // The column across the ramp's high edge is exactly one block up.
        const hx = dx === 1 ? 2 * r.x + 2 : dx === -1 ? 2 * r.x - 1 : x;
        const hz = dz === 1 ? 2 * r.z + 2 : dz === -1 ? 2 * r.z - 1 : z;
        expect(d.topSolid(hx, hz) - d.topSolid(x, z), `ramp ${r.x},${r.z} ${r.dir}`).toBe(1);
      }
    }
  });

  it("has no bridge", () => {
    expect(t.bridges).toEqual([]);
    expect(world().props.some((p) => p.assetId === "prop.bridge_span")).toBe(false);
  });

  it("layers the subsoil", () => {
    const d = decoded();
    const m = d.materials;
    const stack = (x: number, z: number) => {
      const out: number[] = [];
      for (let y = d.topSolid(x, z); y >= 0; y--) out.push(d.block(x, y, z));
      return out;
    };
    const first = (s: Surface) => {
      for (let cz = 0; cz < t.gridDepth; cz++) for (let cx = 0; cx < t.gridWidth; cx++) {
        if (cellSurface(t, cx, cz) === s) return [2 * cx, 2 * cz] as const;
      }
      throw new Error(`no ${s} cell`);
    };
    const [gx, gz] = first("grass");
    const grass = stack(gx, gz);
    expect(grass.slice(0, 4)).toEqual([m.grass, m.dirt, m.dirt, m.dirt]);
    expect(new Set(grass.slice(4, -1))).toEqual(new Set([m.stone]));
    expect(grass.at(-1)).toBe(m.bedrock);
    const [sx, sz] = first("sand");
    const sand = stack(sx, sz);
    expect(sand.slice(0, 5)).toEqual([m.sand, m.sand, m.sand, m.sand, m.stone]);
    expect(new Set(sand.slice(4, -1))).toEqual(new Set([m.stone]));
    const [rx, rz] = first("rock");
    const rock = stack(rx, rz);
    expect(new Set(rock.slice(0, -1))).toEqual(new Set([m.rock]));
    expect(rock.at(-1)).toBe(m.bedrock);

    // Every column: the surface material, three subsoil blocks, the base to layer 1, bedrock at 0.
    const under = (s: Surface) => (s === "sand" || s === "dune" ? "sand" : s === "clay" ? "clay" : s === "stone" ? "stone" : s === "rock" ? "rock" : s === "gravel" ? "gravel" : "dirt");
    let bad = 0;
    forEachColumn((x, z) => {
      const s = cellSurface(t, x >> 1, z >> 1);
      const top = 2 * ground(x >> 1, z >> 1) + 15;
      for (let y = 0; y <= top; y++) {
        const want = y === 0 ? m.bedrock : y === top ? m[SURFACE_MATERIAL[s]] : y >= top - 3 ? m[under(s)] : s === "rock" ? m.rock : m.stone;
        if (d.block(x, y, z) !== want && bad++ < 5) expect(d.block(x, y, z), `${s} column ${x},${z} y ${y}`).toBe(want);
      }
    });
    expect(bad).toBe(0);
  });

  it("fills the deepest and edge columns without overflow", () => {
    const d = decoded();
    const { water, air } = d.materials;
    // Level 375 mm lies in block 16 (0.0 to 0.5 m).
    const seaTop = Math.floor((SEA_LEVEL_MM / 1000 + 8) / 0.5);
    expect(seaTop).toBe(16);
    const checkSea = (x: number, z: number) => {
      const top = d.topSolid(x, z);
      expect(bodyOfColumn(x, z), `column ${x},${z}`).toBe("wb_sea");
      for (let y = top + 1; y <= seaTop; y++) expect(d.block(x, y, z), `${x},${y},${z}`).toBe(water);
      expect(d.block(x, seaTop + 1, z)).toBe(air);
    };
    for (let i = 0; i < 512; i++) for (const [x, z] of [[i, 0], [i, 511], [0, i], [511, i]] as const) checkSea(x, z);
    let deepest = 0;
    for (let cz = 0; cz < t.gridDepth; cz++) for (let cx = 0; cx < t.gridWidth; cx++) {
      if (ground(cx, cz) !== -1) continue;
      deepest++;
      for (const sx of [0, 1]) for (const sz of [0, 1]) {
        const x = 2 * cx + sx, z = 2 * cz + sz;
        // The sea stacks stand on the deepest seabed.
        if (stamped(x, z)) continue;
        expect(d.topSolid(x, z)).toBe(13);
        expect([14, 15, 16].map((y) => d.block(x, y, z))).toEqual([water, water, water]);
        expect(d.block(x, 17, z)).toBe(air);
      }
    }
    expect(deepest).toBeGreaterThan(0);
    expect(t.heights.reduce((a, b) => Math.min(a, b)) * t.heightStepMeters + t.origin.y).toBe(-1);
  });

  it("starts at rest, with falls where today's levels step down", () => {
    const w = world();
    const d = decoded();
    const { air, water } = d.materials;
    const bodies = new Map(w.water.map((b) => [b.id, b]));
    const summary = (b: WaterBody) => ({ id: b.id, kind: b.kind, levelMm: b.levelMm, volume: b.volumeLiters !== undefined, inflow: b.inflowLitersPerTick });
    expect(w.water.map(summary)).toEqual(BODIES.map(([id, kind, levelMm]) =>
      ({ id, kind, levelMm, volume: kind === "pool", inflow: kind === "spring" ? 40 : undefined })));

    // The falls a body must declare: one per column that faces a column of a lower body, at the
    // column's top water block. Two bodies never touch at the same level.
    const want = new Map<string, Set<string>>();
    const volume = new Map<string, number>();
    forEachColumn((x, z) => {
      const a = bodyOfColumn(x, z);
      if (a === undefined) return;
      const level = bodies.get(a)!.levelMm;
      const top = d.topWater(x, z);
      // The column's water blocks run down from its top water block (under a deck, below the plank).
      for (let y = top; d.block(x, y, z) === water; y--) volume.set(a, (volume.get(a) ?? 0) + Math.min(level, (blockBottom(y) + 0.5) * 1000) - blockBottom(y) * 1000);
      for (const [dx, dz] of [[1, 0], [-1, 0], [0, 1], [0, -1]] as const) {
        const b = inVolume(x + dx, 0, z + dz) ? bodyOfColumn(x + dx, z + dz) : undefined;
        if (b === undefined || b === a) continue;
        const other = bodies.get(b)!.levelMm;
        expect(other, `${a} and ${b} touch at ${x},${z}`).not.toBe(level);
        if (level > other) {
          const set = want.get(a) ?? new Set<string>();
          set.add(`${x},${top},${z}>${b}`);
          want.set(a, set);
        }
      }
    });
    const pairs = new Set<string>();
    for (const b of w.water) {
      const got = new Set(b.falls.map((f) => `${f.at.x},${f.at.y},${f.at.z}>${f.to}`));
      expect(got.size).toBe(b.falls.length);
      expect([...got].sort(), b.id).toEqual([...(want.get(b.id) ?? [])].sort());
      for (const f of b.falls) pairs.add(`${b.id}>${f.to}`);
      if (b.kind === "pool") expect(b.volumeLiters, b.id).toBe(Math.round(volume.get(b.id)! / 4));
    }
    expect([...pairs].sort()).toEqual(PAIRS);
    expect(bodies.get("wb_pond")!.volumeLiters).toBe(13125);

    // At rest: no pool or spring water block has air below it, it never touches water of another
    // body, and its only horizontal air contacts face a column of a lower body that this body
    // declares a fall from, at this column's top water block.
    const fallAt = new Set(w.water.flatMap((b) => b.falls.map((f) => `${b.id}:${f.at.x},${f.at.y},${f.at.z}>${f.to}`)));
    let bad = 0;
    forEachColumn((x, z) => {
      const a = bodyOfColumn(x, z);
      if (a === undefined || bodies.get(a)!.kind === "sea") return;
      const level = bodies.get(a)!.levelMm;
      const top = d.topWater(x, z);
      expect(top, `${a} column ${x},${z}`).toBeGreaterThan(0);
      for (let y = top; d.block(x, y, z) === water; y--) {
        if (d.block(x, y - 1, z) === air) bad++;
        for (const [dx, dz] of [[1, 0], [-1, 0], [0, 1], [0, -1]] as const) {
          const n = d.block(x + dx, y, z + dz);
          if (n === -1) bad++;
          if (n !== air && n !== water) continue;
          const b = bodyOfColumn(x + dx, z + dz);
          if (n === water && b === a) continue;
          const other = b === undefined ? undefined : bodies.get(b)!.levelMm;
          // Water of another body is never at rest beside this one, at any level.
          const lipped = n === air && other !== undefined && other < level && fallAt.has(`${a}:${x},${top},${z}>${b}`);
          if (!lipped && bad++ < 5) expect(`${a} ${x},${y},${z} faces ${b ?? "dry"} at ${x + dx},${z + dz}`).toBe("a declared lip");
        }
      }
    });
    expect(bad).toBe(0);
  });

  it("anchors each body at its water block with the smallest volume index, and no water touches another body's", () => {
    const w = world();
    const d = decoded();
    const { water } = d.materials;
    // Derived from the terrain: the body of each water block is the body of its column.
    const least = new Map<string, number>();
    let contacts = 0;
    forEachColumn((x, z) => {
      const a = bodyOfColumn(x, z);
      if (a === undefined) return;
      for (let y = d.topWater(x, z); d.block(x, y, z) === water; y--) {
        least.set(a, Math.min(least.get(a) ?? Infinity, index(x, y, z)));
        for (const [dx, dz] of [[1, 0], [0, 1]] as const) {
          if (d.block(x + dx, y, z + dz) === water && bodyOfColumn(x + dx, z + dz) !== a) contacts++;
        }
      }
    });
    expect(contacts).toBe(0);
    expect(w.water.map((b) => b.id).sort()).toEqual([...least.keys()].sort());
    for (const b of w.water) {
      const i = least.get(b.id)!;
      expect(b.anchor, b.id).toEqual({ x: i % X, y: Math.floor(i / (X * Z)), z: Math.floor(i / X) % Z });
    }
  });

  // Plan 5, W1: a pool's level derives from its volume over its region's water blocks per layer.
  // The layers are counted from the decoded blocks and the terrain's columns, not the converter.
  it("every pool's level is its volume's level", () => {
    const w = world();
    const d = decoded();
    const { water } = d.materials;
    const layers = new Map<string, Int32Array>();
    forEachColumn((x, z) => {
      const a = bodyOfColumn(x, z);
      if (a === undefined) return;
      const counts = layers.get(a) ?? new Int32Array(Y);
      layers.set(a, counts);
      for (let y = d.topWater(x, z); y >= 0 && d.block(x, y, z) === water; y--) counts[y]!++;
    });
    const pools = w.water.filter((b) => b.kind === "pool");
    expect(pools.map((b) => b.id)).toEqual(BODIES.filter(([, kind]) => kind === "pool").map(([id]) => id));
    for (const b of pools) expect(levelOf(baseMm(rules.volume), layers.get(b.id)!, b.volumeLiters!), b.id).toBe(b.levelMm);
  });

  it("marks every wettable block beside water wet, and nothing else", () => {
    const w = world();
    const d = decoded();
    const wettable = new Set(rules.materials.flatMap((m, i) => (m.wettable ? [i] : [])));
    const { water } = d.materials;
    let expected = 0;
    let bad = 0;
    for (const c of w.chunks) {
      const cx = c.i % 32, cz = Math.floor(c.i / 32) % 32, cy = Math.floor(c.i / 1024);
      for (let y = cy * 16; y < cy * 16 + 16; y++) for (let z = cz * 16; z < cz * 16 + 16; z++) for (let x = cx * 16; x < cx * 16 + 16; x++) {
        const m = d.block(x, y, z);
        const want = wettable.has(m) && [[1, 0, 0], [-1, 0, 0], [0, 1, 0], [0, -1, 0], [0, 0, 1], [0, 0, -1]].some(([dx, dy, dz]) => d.block(x + dx!, y + dy!, z + dz!) === water);
        if (want) expected++;
        if (want !== d.wet(x, y, z) && bad++ < 5) expect(d.wet(x, y, z), `${x},${y},${z}`).toBe(want);
      }
    }
    expect(bad).toBe(0);
    expect(d.wetCount).toBe(expected);
    expect(expected).toBeGreaterThan(0);
  });

  it("places every prop but the bridge spans on its column's top face", () => {
    const w = world();
    const d = decoded();
    const kept = t.props.filter((p) => p.assetId !== "prop.bridge_span");
    expect(kept.length).toBe(1323);
    expect(w.props.length).toBe(kept.length);
    const { ids } = assignSceneryIds(kept, committedLedger());
    const byId = new Map(w.props.map(p => [p.id, p]));
    kept.forEach((p, i) => {
      const x = Math.floor((p.x + 128) / 0.5), z = Math.floor((p.z + 128) / 0.5);
      const y = p.y ?? blockBottom(d.topSolid(x, z) + 1);
      expect(byId.get(ids[i]!), `${p.assetId} at ${p.x},${p.z}`).toEqual({ id: ids[i], assetId: p.assetId, x: p.x, y, z: p.z, rotation: p.rotation });
    });
  });

  it("gives every prop a scenery id in export order", () => {
    const ids = world().props.map((p) => p.id);
    expect(ids).toHaveLength(1323);
    expect(ids[0]).toBe("scn_000001");
    expect(ids.at(-1)).toBe("scn_001363");
    for (let i = 1; i < ids.length; i++) expect(ids[i]! > ids[i - 1]!).toBe(true);
    // The ledger numbers 1363 keys; the 40 it does not export are the ruins and big rocks plan 6 stamped
    // as blocks, retired.
    const ledger = committedLedger();
    const exported = new Set(ids.map((id) => Number(id.slice(4))));
    const retired: Record<string, number> = {};
    for (const [key, n] of Object.entries(ledger.ids)) if (!exported.has(n)) retired[key.split("@")[0]!] = (retired[key.split("@")[0]!] ?? 0) + 1;
    expect([ledger.next, Object.keys(ledger.ids).length]).toEqual([1364, 1363]);
    expect(retired).toEqual({ "prop.boulder": 28, "prop.ruin_wall": 6, "prop.sea_stack": 3, "prop.ruined_arch": 1, "prop.stone_altar": 1, "prop.watchtower_ruin": 1 });
    // The starting world carries no scenery state.
    expect(world().props.filter((p) => "cleared" in p || "gathersLeft" in p)).toEqual([]);
  });

  it("keeps every other scenery id when a re-export moves or removes one prop", () => {
    const columns = buildColumns(t, manifest);
    const ledger = committedLedger();
    const before = emitProps(t, columns, ledger);
    expect(before).toEqual(world().props);
    // A small boulder is removed and an oak moves by 1/16 m.
    const gone = before.find((p) => p.assetId === "prop.boulder_small")!;
    const moved = before.find((p) => p.assetId === "flora.oak_tree.large")!;
    const at = (p: { assetId: string; x: number; z: number }, q: typeof p) => p.assetId === q.assetId && p.x === q.x && p.z === q.z;
    const edited = { ...t, props: t.props.filter((p) => !at(p, gone)).map((p) => (at(p, moved) ? { ...p, x: p.x + 0.0625 } : p)) };
    const after = emitProps(edited, columns, ledger);
    // Every other prop keeps its id, in id order; the moved oak takes the next id, last.
    expect(after.slice(0, -1)).toEqual(before.filter((p) => p !== gone && p !== moved));
    expect(after.at(-1)).toEqual({ ...moved, id: "scn_001364", x: moved.x + 0.0625 });
    // The next ledger keeps the removed small boulder's and the oak's old keys, retired.
    const next = assignSceneryIds(after, ledger);
    expect(next.ids).toEqual(after.map((p) => p.id));
    expect(next.ledger.next).toBe(1365);
    expect(next.ledger.ids[`prop.boulder_small@${gone.x},${gone.z}`]).toBe(Number(gone.id.slice(4)));
    expect(next.ledger.ids[`flora.oak_tree.large@${moved.x},${moved.z}`]).toBe(Number(moved.id.slice(4)));
  });

  it("refuses a pool that is open to dry land", () => {
    const leaky: TerrainData = structuredClone(t);
    const lake = leaky.ponds.find((p) => p.id === "lake")!;
    // An interior lake cell becomes dry ground below the lake's level.
    const W = t.gridWidth;
    const inner = lake.cells.find((c) => [1, -1, W, -W].every((o) => lake.cells.includes(c + o)))!;
    lake.cells = lake.cells.filter((c) => c !== inner);
    const x = 2 * (inner % W), z = 2 * Math.floor(inner / W);
    expect(() => convertIsland(leaky, manifest, entities, committedLedger(), [])).toThrow(/wb_lake/);
    expect(() => convertIsland(leaky, manifest, entities, committedLedger(), [])).toThrow(new RegExp(`\\b(${x}|${x + 1}),\\d+,(${z}|${z + 1})\\b`));
  });

  it("refuses an inland sea", () => {
    // A dry inland cell, with dry land on every side, drops below the sea level: it fills with
    // sea water that cannot reach the sea.
    const inland: TerrainData = structuredClone(t);
    const W = t.gridWidth;
    const dry = (c: number) => !pondOf.has(c) && ground(c % W, Math.floor(c / W)) >= 1;
    const cell = Array.from({ length: W * t.gridDepth }, (_, c) => c).find((c) => dry(c) && [1, -1, W, -W].every((o) => dry(c + o)))!;
    inland.heights[cell] = -t.origin.y / t.heightStepMeters; // ground at 0 m, under the sea's 0.375 m
    const x = 2 * (cell % W), z = 2 * Math.floor(cell / W);
    expect(() => convertIsland(inland, manifest, entities, committedLedger(), [])).toThrow(new RegExp(`wb_sea water (${x}|${x + 1}),16,(${z}|${z + 1}) is not in its region.*inland sea`));
  });

  it("refuses water of two bodies that touch at different levels", () => {
    // Two ponds on the same ground, 0.5 m apart in level, side by side: the upper one's water
    // touches the lower one's.
    const flat: TerrainData = structuredClone(t);
    const W = t.gridWidth;
    flat.heights = flat.heights.map(() => 4);
    flat.ramps = [];
    flat.bridges = [];
    flat.props = [];
    const row = (z: number) => Array.from({ length: 8 }, (_, i) => z * W + 10 + i);
    for (const c of [...row(100), ...row(101)]) flat.heights[c] = 1;
    flat.ponds = [
      { id: "upper", levelMeters: 1.375, cells: row(100) },
      { id: "lower", levelMeters: 0.875, cells: row(101) },
    ];
    expect(() => convertIsland(flat, manifest, entities, committedLedger(), [])).toThrow(/wb_upper \(level 1375 mm\) water \d+,17,201 touches water \d+,17,202 of wb_lower/);
  });

  it("refuses more than 256 falls on one body", () => {
    // Two parallel ponds, 130 cells long: the upper one faces the lower one across 260 columns.
    const flat: TerrainData = structuredClone(t);
    const W = t.gridWidth;
    flat.heights = flat.heights.map(() => 4);
    flat.ramps = [];
    flat.bridges = [];
    flat.props = [];
    const row = (z: number) => Array.from({ length: 130 }, (_, i) => z * W + 10 + i);
    for (const c of row(100)) flat.heights[c] = 2;
    for (const c of row(101)) flat.heights[c] = 1;
    flat.ponds = [
      { id: "upper", levelMeters: 1.375, cells: row(100) },
      { id: "lower", levelMeters: 0.875, cells: row(101) },
    ];
    expect(() => convertIsland(flat, manifest, entities, committedLedger(), [])).toThrow(/wb_upper.*260 falls/);
    flat.ponds[0]!.cells = row(100).slice(0, 128);
    flat.ponds[1]!.cells = row(101).slice(0, 128);
    for (const c of row(100).slice(128)) flat.heights[c] = 4;
    for (const c of row(101).slice(128)) flat.heights[c] = 4;
    expect(convertIsland(flat, manifest, entities, committedLedger(), []).water.find((b) => b.id === "wb_upper")!.falls.length).toBe(256);
  });

  // Bodies that touch at the same level merge. Each case below lays rows of eight cells on flat
  // land at 2 m and reads, for every body before the merge, the id and kind of its merged group.
  const flatIsland = (): TerrainData => {
    const flat: TerrainData = structuredClone(t);
    flat.heights = flat.heights.map(() => 4);
    flat.ramps = [];
    flat.bridges = [];
    flat.props = [];
    flat.ponds = [];
    return flat;
  };
  const row = (z: number) => Array.from({ length: 8 }, (_, i) => z * t.gridWidth + 10 + i);
  const merged = (terrain: TerrainData) => {
    const columns = buildColumns(terrain, manifest);
    const { group } = mergeBodies(columns);
    return Object.fromEntries(columns.bodies.map((b, i) => [b.id, [group(i).id, group(i).kind]]));
  };

  it("the sea absorbs a body at sea level", () => {
    // A cove at the sea's 375 mm beside the open sea, both on ground at 0 m. The cove's id sorts
    // before the sea's, so only the sea's precedence keeps the sea's name.
    const flat = flatIsland();
    for (const c of [...row(0), ...row(1)]) flat.heights[c] = 0;
    flat.ponds = [{ id: "cove", levelMeters: 0.375, cells: row(1) }];
    expect(merged(flat)).toEqual({ wb_sea: ["wb_sea", "sea"], wb_cove: ["wb_sea", "sea"] });
  });

  it("a later, smaller id survives a same-level merge", () => {
    // Two place names at 875 mm side by side: the byte-smaller id names the body, first or not.
    const flat = flatIsland();
    for (const c of [...row(100), ...row(101)]) flat.heights[c] = 1;
    flat.ponds = [
      { id: "zeta", levelMeters: 0.875, cells: row(100) },
      { id: "alpha", levelMeters: 0.875, cells: row(101) },
    ];
    const want = { wb_sea: ["wb_sea", "sea"], wb_zeta: ["wb_alpha", "pool"], wb_alpha: ["wb_alpha", "pool"] };
    expect(merged(flat)).toEqual(want);
    flat.ponds.reverse();
    expect(merged(flat)).toEqual(want);
  });

  it("a merged spring promotes the group's kind", () => {
    // The only river pond is the spring. It joins the lake at the lake's level, after it: the
    // body keeps the lake's place name and becomes the spring.
    const flat = flatIsland();
    for (const c of [...row(100), ...row(101)]) flat.heights[c] = 1;
    flat.ponds = [
      { id: "lake", levelMeters: 0.875, cells: row(100) },
      { id: "river_03", levelMeters: 0.875, cells: row(101) },
    ];
    expect(merged(flat)).toEqual({ wb_sea: ["wb_sea", "sea"], wb_lake: ["wb_lake", "spring"], wb_river_03: ["wb_lake", "spring"] });
  });

  it("puts the island sea at 375 mm, in the converter and in the committed export", () => {
    // Pinned for the island only; the generic validators and shared vectors keep their own levels.
    expect(world().water.find((b) => b.id === "wb_sea")?.levelMm).toBe(375);
    const committed = JSON.parse(
      gunzipSync(readFileSync(new URL("../../../../../assets/runtime/world/island.blocks.json.gz", import.meta.url))).toString("utf8"),
    ) as { water: { id: string; levelMm: number }[] };
    expect(committed.water.find((b) => b.id === "wb_sea")?.levelMm).toBe(375);
  });

  it("converts deterministically", () => {
    const again = convertIsland(t, manifest, entities, committedLedger(), stamps);
    expect(again).toEqual(world());
    expect(JSON.stringify(again)).toBe(JSON.stringify(world()));
  });

  // gz bytes depend on the deflate implementation, so the committed export is compared as text.
  it("layers two fresh builds identically and matches the committed export", () => {
    expect(manifest.geology).toBeDefined();
    const ledger = committedLedger();
    const build = () => applyGeology(convertIsland(t, manifest, entities, ledger, stamps), manifest, assetManifest, entities);
    const layered = build();
    const plain = JSON.stringify(layered);
    expect(JSON.stringify(build()) === plain).toBe(true);
    expect(layered.fingerprint).not.toBe(world().fingerprint);
    expect(layered.props).toEqual(world().props);
    // Geology leaves the finite surface finds intact, including salvage sites.
    expect(manifest.scenery.flatMap((kind) => {
      if (!kind.gather) return [];
      const props = layered.props.filter((p) => kind.assetIds.includes(p.assetId));
      return [[kind.kind, props.length, kind.gather.uses, kind.gather.yields]];
    })).toEqual([
      ["scenery.quarry", 2, 12, [{ itemType: "block.stone", quantity: 1 }]],
      ["scenery.clay_mound", 2, 8, [{ itemType: "block.clay", quantity: 1 }]],
      ["scenery.ore_vein", 3, 6, [{ itemType: "block.ore", quantity: 1 }]],
      ["scenery.crystal_cluster", 2, 2, [{ itemType: "block.gemstone", quantity: 1 }]],
      ["scenery.shipwreck", 1, 1, [{ itemType: "curio.sea_chest", quantity: 1 }]],
      ["scenery.cave_mouth", 1, 5, [{ itemType: "block.coal", quantity: 1 }]],
      ["scenery.crate_stack", 1, 2, [{ itemType: "curio.crate", quantity: 1 }]],
      ["scenery.woodpile", 1, 5, [{ itemType: "block.log", quantity: 1 }]],
      ["scenery.potting_bench", 1, 3, [{ itemType: "block.compost", quantity: 1 }]],
    ]);
    expect(layered.plants).toEqual(world().plants);
    expect(layered.water).toEqual(world().water);
    expect(layered.chunks.map((c) => c.i)).toEqual(world().chunks.map((c) => c.i));
    const original = decoded();
    const waterTop = Int16Array.from({ length: X * Z }, (_, i) => original.topWater(i % X, Math.floor(i / X)));
    // Geology changes no cell the example scripts stand on, dig or build on: the spawn and oak
    // supports, the quarry dig and the wall's supports lie in the protected boxes (home, quarry),
    // and the pond bank and the lake breach at or below their columns' top water block, which the
    // loop below keeps too.
    for (const [x, y, z] of [[257, 28, 261], [236, 26, 236], [285, 20, 266], [393, 26, 168], [242, 29, 102], [228, 28, 132], [229, 28, 132]] as const) {
      const boxed = manifest.geology!.protected.some(({ min, max }) =>
        x >= min.x && x <= max.x && y >= min.y && y <= max.y && z >= min.z && z <= max.z);
      expect(boxed || y <= waterTop[x + X * z]!, `script cell ${x},${y},${z}`).toBe(true);
    }
    for (const chunk of layered.chunks) {
      const wet = chunk.wet === undefined ? null : decodeWet(chunk.wet);
      const after = decodeRuns(chunk.data, layered.materials.length);
      const cx = chunk.i % 32, cz = Math.floor(chunk.i / 32) % 32, cy = Math.floor(chunk.i / 1024);
      for (let y = 0; y < 16; y++) for (let z = 0; z < 16; z++) for (let x = 0; x < 16; x++) {
        const bx = cx * 16 + x, by = cy * 16 + y, bz = cz * 16 + z;
        const before = original.block(bx, by, bz);
        const i = cellIndex(x, y, z);
        const next = after[i]!;
        if (by <= waterTop[bx + X * bz]!) {
          const isWet = wet !== null && ((wet[i >> 3]! >> (i & 7)) & 1) !== 0;
          if (next !== before || isWet !== original.wet(bx, by, bz))
            throw new Error(`changed water or bed at ${bx},${by},${bz}`);
        }
        if (next === before) continue;
        if (rules.materials[before]!.category !== "ground" || rules.materials[next]!.category !== "ground")
          throw new Error(`geometry changed at ${bx},${by},${bz}`);
        for (const { min, max } of manifest.geology!.protected) {
          if (bx >= min.x && bx <= max.x && by >= min.y && by <= max.y && bz >= min.z && bz <= max.z)
            throw new Error(`changed protected cell at ${bx},${by},${bz}`);
        }
      }
    }
    const committed = gunzipSync(readFileSync(new URL("../../../../../assets/runtime/world/island.blocks.json.gz", import.meta.url))).toString("utf8");
    expect(committed === plain).toBe(true);
    // The committed ledger is the one this export leaves.
    expect(formatSceneryLedger(assignSceneryIds(layered.props, ledger).ledger)).toBe(readFileSync(ledgerFile, "utf8"));
  });
});

// The island heightfield is the converter's private offline input; these checks keep it valid and
// consistent with the world manifest, the catalog and the shared fixtures.
describe("island authoring", () => {
  it.each<[string, (data: TerrainData) => void, RegExp]>([
    ["an unrecognised surface", (d) => { d.surface[0] = SURFACES.length; }, /surface/],
    ["a short heightfield", (d) => { d.heights.pop(); }, /expected .* cells/],
    ["different grid origins", (d) => { d.worldGrid.origin = { ...d.origin, y: d.origin.y + 1 }; }, /origin/],
    ["a repeated pond id", (d) => { d.ponds[1]!.id = d.ponds[0]!.id; }, /duplicate pond id/],
    ["a cell shared by ponds", (d) => { d.ponds[1]!.cells.push(d.ponds[0]!.cells[0]!); }, /duplicate pond cell/],
    ["an out-of-grid pond", (d) => { d.ponds[0]!.cells.push(d.heights.length); }, /pond cell .* out of range/],
    ["a duplicate ramp", (d) => { d.ramps.push(d.ramps[0]!); }, /duplicate ramp/],
    ["a ramp leading off-grid", (d) => { d.ramps.push({ x: 0, z: 0, dir: "w" }); }, /ramp .* outside grid/],
    ["a level ramp", (d) => {
      const { x, z, dir } = d.ramps[0]!;
      const [dx, dz] = RAMP_DELTA[dir];
      d.heights[(z + dz) * d.gridWidth + x + dx] = cellHeight(d, x, z);
    }, /expected one step/],
    ["a bridge with an off-grid bank", (d) => { d.bridges.push({ x: 0, z: 0, dir: "s", length: 1, deck: 0 }); }, /bridge .* outside grid/],
  ])("rejects %s", (_case, change, expected) => {
    const data = structuredClone(t);
    change(data);
    expect(() => validateTerrain(data)).toThrow(expected);
  });

  it("allows an edge pond to discharge off the grid while checking the in-grid bank", () => {
    const pond: TerrainData = {
      ...t, gridWidth: 2, gridDepth: 1, worldGrid: { origin: t.origin, gridWidth: 2, gridDepth: 1 },
      heights: [0, 1], surface: [0, 0], seaLevelMeters: -3, ramps: [], bridges: [], props: [],
      ponds: [{ id: "outlet", levelMeters: 0.375, cells: [0] }],
    };
    expect(validateTerrain(pond)).toBe(pond);
    expect(() => validateTerrain({ ...pond, heights: [0, 0] })).toThrow(/leaks at 1,0/);
  });

  it("rejects submerged bridge banks even when they are flush with the deck", () => {
    const channel: TerrainData = {
      ...t, gridWidth: 3, gridDepth: 1, worldGrid: { origin: t.origin, gridWidth: 3, gridDepth: 1 },
      heights: [1, 0, 1], surface: [0, 0, 0], ramps: [], ponds: [], props: [],
      bridges: [{ x: 1, z: 0, dir: "e", length: 1, deck: 1 }],
    };
    expect(validateTerrain(channel)).toBe(channel);
    expect(() => validateTerrain({ ...channel, seaLevelMeters: 0.75 })).toThrow(/bridge bank/);
    // The island has no bridge, so overlapping decks are checked here.
    expect(() => validateTerrain({ ...channel, bridges: [channel.bridges[0]!, channel.bridges[0]!] })).toThrow(/duplicate bridge deck/);
  });

  it("checks the referenced catalog version and voxel size", () => {
    validateTerrainAssets(validateTerrain(t), manifest, assetManifest);
    for (const catalog of [{ ...assetManifest, manifestVersion: "9.9.9" }, { ...assetManifest, voxelSizeMeters: 0.125 }]) {
      expect(() => validateTerrainAssets(t, manifest, catalog)).toThrow(/version and voxel size/);
    }
  });

  it("requires solid stations, workshop object models and nonblocking held models", () => {
    const check = (id: string, remove = false) => {
      const assets = assetManifest.assets.flatMap(a =>
        a.assetId !== id ? [a] : remove ? [] : [{ ...a, blocksNavigation: !a.blocksNavigation }]);
      return () => validateTerrainAssets(t, manifest, { ...assetManifest, assets });
    };
    for (const id of ["station.still", "furniture.hanging", "item.tool.knife"]) expect(check(id, true)).toThrow(id);
    for (const id of ["station.still", "item.tool.knife"]) expect(check(id)).toThrow(id);
    // Other placed objects follow their asset: a walk-through door or ladder is valid.
    expect(check("furniture.hanging")).not.toThrow();
    const objects = manifest.workshop.objects.map(o =>
      o.assetId === "furniture.window" ? { ...o, assetId: "flora.oak_tree.large" } : o);
    expect(() => validateTerrainAssets(t, { ...manifest, workshop: { ...manifest.workshop, objects } }, assetManifest))
      .toThrow(/flora.oak_tree.large/);
  });

  it("requires a catalog entry for each recipe station", () => {
    const recipe = manifest.recipes[0]!;
    const check = (stationAssetId: string) =>
      validateTerrainAssets(t, { ...manifest, recipes: [{ ...recipe, stationAssetId }] }, assetManifest);
    expect(() => check("prop.potting_bench")).not.toThrow();
    expect(() => check("prop.missing")).toThrow(/unknown station asset/);
  });

  it.each([
    ["prop.missing", 0, 0, "unknown asset"],
    ["flora.tree.round", 128, 0, "pivot outside grid"],
  ] as const)("rejects %s at (%f, %f)", (assetId, x, z, message) => {
    expect(() => validateTerrainAssets({ ...t, props: [{ assetId, x, z, rotation: 1 }] }, manifest, assetManifest)).toThrow(message);
  });

  it("uses the grid and units of the island world manifest", () => {
    expect(t.worldGrid).toEqual({ origin: t.origin, gridWidth: t.gridWidth, gridDepth: t.gridDepth });
    const { size, origin, blockMeters } = rules.volume;
    expect([origin.x, origin.z]).toEqual([t.origin.x, t.origin.z]);
    expect([size.x * blockMeters, size.z * blockMeters]).toEqual([t.gridWidth * t.cellSizeMeters, t.gridDepth * t.cellSizeMeters]);
  });

  it("keeps the cottage's footprint level", () => {
    // The cottage stamps its plank floor on the layer above the yard, so every cell under its footprint
    // is at the yard's height and no foundation is needed.
    const cottage = stamps.find((s) => s.template.id === "cottage")!;
    const f = footprintBox(cottage);
    const ratio = rules.volume.blockMeters / t.cellSizeMeters;
    const hs = new Set<number>();
    for (let z = f.min.z; z <= f.max.z; z++) for (let x = f.min.x; x <= f.max.x; x++) hs.add(cellHeight(t, Math.floor(x * ratio), Math.floor(z * ratio)));
    expect([...hs]).toEqual([(rules.volume.origin.y + cottage.anchor.y * rules.volume.blockMeters) / t.heightStepMeters]);
  });

  it("gives the creature's route to the pond a walkable descent (one step at a time)", () => {
    // The W2.2 island drains its slopes on one-step aprons (0.5 m, one block), which the creature
    // walks without stairs; stairs are kept for the trails. No step on the route may be taller.
    // The route: off the spawn pad, down the yard's east steps along z 3.75 (the walk
    // TestPlanWalkIslandBanksAndRamps pins), then to the pond's west edge, where breach.json's
    // creature stands to dig the bank.
    const route = [{ x: 0.5, z: 2.5 }, { x: 0.5, z: 3.75 }, { x: 13.25, z: 3.75 }, { x: 14.25, z: 5.25 }];
    const from = route[0]!, to = route.at(-1)!;
    const [tx, tz] = worldToCell(t, to.x, to.z);
    expect(bodyOfColumn(2 * tx, 2 * tz)).toBe("wb_pond");
    let drops = 0;
    let prev = worldToCell(t, from.x, from.z);
    for (let leg = 1; leg < route.length; leg++) {
      const a = route[leg - 1]!, b = route[leg]!;
      for (let i = 1; i <= 200; i++) {
        const f = i / 200;
        const c = worldToCell(t, a.x + (b.x - a.x) * f, a.z + (b.z - a.z) * f);
        if (c[0] === prev[0] && c[1] === prev[1]) continue;
        const dh = cellHeight(t, c[0], c[1]) - cellHeight(t, prev[0], prev[1]);
        expect(dh, `step between ${prev} and ${c}`).toBeLessThanOrEqual(0);
        expect(dh, `step between ${prev} and ${c}`).toBeGreaterThanOrEqual(-1);
        if (dh < 0) drops++;
        prev = c;
      }
    }
    expect(cellHeight(t, ...worldToCell(t, from.x, from.z)) - cellHeight(t, tx, tz)).toBe(drops);
    expect(drops).toBe(8);
  });
});
