import { readFileSync } from "node:fs";
import { streamFixtures, WorldSnapshotFixtures, WorldManifestFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import island, { SITES } from "../../../../../assets/source/terrain/island.terrain.ts";
import { cellHeight, cellSurface, heightAt, pondLevelAt, RAMP_DELTA, rampIndex, validateTerrain, worldGridCellToTerrainCell, worldToCell, type RampDir, type TerrainData } from "./terrain-data.ts";
import { islandPalette } from "../voxel/palette.ts";
import { buildField, islandColors, meshTerrain, meshTerrainLevels, TILES_PER_CELL, VOXELS_PER_METER } from "./terrain-mesher.ts";

const t = island.build();
const ramps = rampIndex(t);

describe("island terrain agrees with the shared fixtures", () => {
  it("uses the same grid and units as the island world manifest", () => {
    validateTerrain(t);
    expect(t.worldGrid).toEqual({ origin: t.origin, gridWidth: t.gridWidth, gridDepth: t.gridDepth });
    for (const m of [Object.values(WorldManifestFixtures)[0]!, JSON.parse(readFileSync(new URL("../../../../../worlds/island/manifest.json", import.meta.url), "utf8"))]) {
      expect(t.worldGrid).toEqual({ origin: m.spatial.origin, gridWidth: m.spatial.gridWidth, gridDepth: m.spatial.gridDepth });
      expect(t.cellSizeMeters).toBe(m.spatial.cellSizeMeters);
      expect(t.heightStepMeters).toBe(m.spatial.heightStepMeters);
    }
  });

  it("ground height equals y at every grounded entity in the snapshot fixtures", () => {
    for (const [name, snap] of Object.entries(WorldSnapshotFixtures)) {
      for (const e of snap.entities) {
        const p = e.transform.position;
        // A water entity's pivot is its bank (proposal P2): the highest cell touching the pivot.
        const ground =
          e.kind === "water"
            ? Math.max(...[-0.01, 0.01].flatMap((dx) => [-0.01, 0.01].map((dz) => heightAt(t, p.x + dx, p.z + dz, ramps))))
            : heightAt(t, p.x, p.z, ramps);
        expect(ground, `${name}/${e.id} ${e.assetId} at ${p.x},${p.z}`).toBeCloseTo(p.y, 6);
      }
    }
  });

  it("ground height equals y at every streamed pose", () => {
    for (const [name, msgs] of Object.entries(streamFixtures))
      for (const m of msgs) {
        if (m.type !== "delta") continue;
        for (const p of m.delta.poses ?? []) {
          const q = p.transform.position;
          expect(heightAt(t, q.x, q.z, ramps), `${name} r${m.delta.revision} ${q.x},${q.z}`).toBeCloseTo(q.y, 6);
        }
      }
  });

  it("the cabin's construction cells are level", () => {
    const snap = WorldSnapshotFixtures["island-midmorning"]!;
    for (const e of snap.entities) {
      if (!e.construction) continue;
      const { anchor, footprint, rotation } = e.construction;
      const w = rotation % 2 ? footprint.depth : footprint.width;
      const d = rotation % 2 ? footprint.width : footprint.depth;
      const hs = new Set<number>();
      const [ax, az] = worldGridCellToTerrainCell(t, anchor.x, anchor.z);
      for (let z = az; z < az + d; z++) for (let x = ax; x < ax + w; x++) hs.add(cellHeight(t, x, z));
      expect([...hs]).toEqual([e.transform.position.y / t.heightStepMeters]);
    }
  });

  it("the creature's route to the pond has a walkable descent (stairs, no bare step)", () => {
    // Straight line from the walk's start to the drinking spot: every height change crosses a ramp.
    const from = { x: 0.5, z: 2.5 };
    const to = { x: 7.6, z: 5.4 };
    let prev = worldToCell(t, from.x, from.z);
    for (let i = 1; i <= 200; i++) {
      const f = i / 200;
      const c = worldToCell(t, from.x + (to.x - from.x) * f, from.z + (to.z - from.z) * f);
      if (c[0] === prev[0] && c[1] === prev[1]) continue;
      const dh = cellHeight(t, c[0], c[1]) - cellHeight(t, prev[0], prev[1]);
      if (dh !== 0) {
        const lo = dh < 0 ? c : prev;
        expect(ramps.has(lo[1] * t.gridWidth + lo[0]), `step between ${prev} and ${c} without stairs`).toBe(true);
      }
      prev = c;
    }
  });

  it("the committed runtime terrain is what the source builds", () => {
    const committed = JSON.parse(readFileSync(new URL("../../../../../assets/runtime/terrain/island.json", import.meta.url), "utf8")) as TerrainData;
    expect(committed).toEqual(JSON.parse(JSON.stringify(t)));
  });
});

describe("water", () => {
  it("the river runs from the spring through the lake and over a waterfall to the sea", () => {
    const river = t.ponds.filter((p) => p.id.startsWith("river_"));
    expect(river.length).toBeGreaterThanOrEqual(3);
    // validateTerrain already holds every body in; here: the drops between bodies.
    let biggestFall = 0;
    let reachesSea = false;
    let joinsLake = false;
    for (const p of river)
      for (const c of p.cells) {
        const x = c % t.gridWidth;
        const z = Math.floor(c / t.gridWidth);
        for (const [dx, dz] of Object.values(RAMP_DELTA)) {
          const other = pondLevelAt(t, x + dx, z + dz);
          if (other !== undefined) biggestFall = Math.max(biggestFall, p.levelMeters - other);
          else if (cellHeight(t, x + dx, z + dz) < 0) reachesSea = true;
          if (t.ponds.find((q) => q.id === "lake")!.cells.includes((z + dz) * t.gridWidth + x + dx) && other === p.levelMeters) joinsLake = true;
        }
      }
    expect(biggestFall).toBeGreaterThanOrEqual(4);
    expect(reachesSea).toBe(true);
    expect(joinsLake).toBe(true);
  });
});

describe("reachability", () => {
  it("every landmark site is reachable on foot from home (the islet waits for a bridge)", () => {
    const seen = reachableFrom(t, ...worldToCellXZ(t, 0.5, 3.5));
    for (const s of SITES) {
      if (s.id === "lake_islet") continue;
      let near = false;
      for (let dz = -s.r - 2; dz <= s.r + 2 && !near; dz++)
        for (let dx = -s.r - 2; dx <= s.r + 2 && !near; dx++) {
          const [x, z] = worldToCellXZ(t, s.x + dx, s.z + dz);
          if (Math.hypot(dx, dz) <= s.r + 2 && seen[z * t.gridWidth + x]) near = true;
        }
      expect(near, `${s.id} unreachable`).toBe(true);
    }
  });
});

function worldToCellXZ(t: TerrainData, wx: number, wz: number): [number, number] {
  return [Math.floor((wx - t.origin.x) / t.cellSizeMeters), Math.floor((wz - t.origin.z) / t.cellSizeMeters)];
}

/**
 * Cells a walker reaches from (x0, z0): four-neighbour moves between dry cells
 * of equal height or across a ramp; bridge decks are walkable at deck height,
 * along the bridge only. A sketch of the navigation rules P1 proposes to 1A.
 */
function reachableFrom(t: TerrainData, x0: number, z0: number): Uint8Array {
  const W = t.gridWidth;
  const deckAxis = new Map<number, { deck: number; dx: number; dz: number }>();
  for (const b of t.bridges) {
    const [dx, dz] = RAMP_DELTA[b.dir];
    for (let i = 0; i < b.length; i++) deckAxis.set((b.z + dz * i) * W + b.x + dx * i, { deck: b.deck, dx, dz });
  }
  const ramps = new Map<number, string>();
  for (const r of t.ramps) ramps.set(r.z * W + r.x, r.dir);
  const dirOf = (dx: number, dz: number) => Object.entries(RAMP_DELTA).find(([, d]) => d[0] === dx && d[1] === dz)![0];
  const height = (x: number, z: number) => deckAxis.get(z * W + x)?.deck ?? cellHeight(t, x, z);
  const dry = (x: number, z: number) => deckAxis.has(z * W + x) || (pondLevelAt(t, x, z) === undefined && cellHeight(t, x, z) >= 0);
  const seen = new Uint8Array(W * t.gridDepth);
  const stack: [number, number][] = [[x0, z0]];
  seen[z0 * W + x0] = 1;
  while (stack.length) {
    const [x, z] = stack.pop()!;
    for (const [dx, dz] of Object.values(RAMP_DELTA)) {
      const nx = x + dx;
      const nz = z + dz;
      if (nx < 0 || nz < 0 || nx >= W || nz >= t.gridDepth || seen[nz * W + nx] || !dry(nx, nz)) continue;
      // On or onto a deck: only along its axis.
      const a = deckAxis.get(z * W + x) ?? deckAxis.get(nz * W + nx);
      if (a && (dx !== 0) !== (a.dx !== 0)) continue;
      const ha = height(x, z);
      const hb = height(nx, nz);
      const ok = ha === hb || (hb === ha + 1 && ramps.get(z * W + x) === dirOf(dx, dz)) || (ha === hb + 1 && ramps.get(nz * W + nx) === dirOf(-dx, -dz));
      if (!ok) continue;
      seen[nz * W + nx] = 1;
      stack.push([nx, nz]);
    }
  }
  return seen;
}

describe("stair contact height", () => {
  const field = buildField(t);
  it.each<[RampDir, number[]]>([
    ["e", [0.125, 0.25, 0.375, 0.5]],
    ["s", [0.125, 0.25, 0.375, 0.5]],
    ["w", [0.5, 0.375, 0.25, 0.125]],
    ["n", [0.5, 0.375, 0.25, 0.125]],
  ])("uses the rendered tread at each half-open boundary facing %s", (dir, rises) => {
    const { x, z } = t.ramps.find((r) => r.dir === dir)!;
    const base = cellHeight(t, x, z) * t.heightStepMeters;
    const alongX = dir === "e" || dir === "w";
    for (const [tile, rise] of rises.entries()) {
      const ix = alongX ? tile : 0;
      const iz = alongX ? 0 : tile;
      const top = field.top[(z * TILES_PER_CELL + iz) * field.tw + x * TILES_PER_CELL + ix]!;
      expect(top / VOXELS_PER_METER).toBe(base + rise);
      for (const within of [0, 0.125]) {
        const wx = t.origin.x + x + (alongX ? tile / 4 + within : 0.125);
        const wz = t.origin.z + z + (alongX ? 0.125 : tile / 4 + within);
        expect(heightAt(t, wx, wz, ramps)).toBe(base + rise);
      }
    }
  });
});

describe("terrain mesher", () => {
  it("keeps each half-metre turf block solid and distinguishes the cultivated furrows", () => {
    const field = buildField(t);
    const colors = islandColors(islandPalette);
    for (const surface of ["grass", "tilled"] as const) {
      const cells = t.surface.flatMap((_, i) => cellSurface(t, i % t.gridWidth, Math.floor(i / t.gridWidth)) === surface ? [i] : []);
      expect(cells.length).toBeGreaterThan(0);
      let variedGrassCell = false;
      for (const cell of cells.slice(0, 32)) {
        const tx = (cell % t.gridWidth) * TILES_PER_CELL;
        const tz = Math.floor(cell / t.gridWidth) * TILES_PER_CELL;
        if (surface === "tilled") {
          const tones = new Set<number>();
          for (let z = 0; z < TILES_PER_CELL; z++) for (let x = 0; x < TILES_PER_CELL; x++) tones.add(colors.top(field, tx + x, tz + z, t));
          expect(tones.size).toBeGreaterThan(1);
          continue;
        }
        const tones = new Set<number>();
        for (const dz of [0, 2]) for (const dx of [0, 2]) {
          const tone = colors.top(field, tx + dx, tz + dz, t);
          tones.add(tone);
          for (const z of [0, 1]) for (const x of [0, 1]) expect(colors.top(field, tx + dx + x, tz + dz + z, t)).toBe(tone);
        }
        if (tones.size > 1) variedGrassCell = true;
      }
      if (surface === "grass") expect(variedGrassCell).toBe(true);
    }
  });

  it("meshes the island in merged chunks well under one quad per cell face", () => {
    const chunks = meshTerrain(t, 32);
    let tris = 0;
    for (const c of chunks) tris += c.mesh.triangleCount;
    expect(chunks.length).toBeGreaterThan(4);
    expect(tris).toBeGreaterThan(1000);
    // A naive mesher emits at least 2 triangles per tile top (16 per cell): 2.1M here.
    expect(tris).toBeLessThan(500_000);
  });

  it("the coarse level keeps the fine silhouette with far fewer triangles", () => {
    const levels = meshTerrainLevels(t, 32);
    let fine = 0;
    let coarse = 0;
    for (const c of levels) {
      fine += c.fine.triangleCount;
      coarse += c.coarse.triangleCount;
      // Same heights, so the same bounds: the coarse mesh can stand in for shadows and far views.
      expect(bounds(c.coarse.positions)).toEqual(bounds(c.fine.positions));
    }
    expect(coarse).toBeLessThan(120_000);
    expect(coarse * 4).toBeLessThan(fine);
  });
});

function bounds(p: Float32Array): number[] {
  const b = [Infinity, Infinity, Infinity, -Infinity, -Infinity, -Infinity];
  for (let i = 0; i < p.length; i += 3)
    for (let k = 0; k < 3; k++) {
      b[k] = Math.min(b[k]!, p[i + k]!);
      b[k + 3] = Math.max(b[k + 3]!, p[i + k]!);
    }
  return b;
}
