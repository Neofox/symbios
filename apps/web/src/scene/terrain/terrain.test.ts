import { readFileSync } from "node:fs";
import { parse, type GridFootprint } from "@symbios/contracts";
import { streamFixtures, WorldSnapshotFixtures, WorldManifestFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import catalogFile from "../../../../../assets/runtime/manifest.json" with { type: "json" };
import seedFile from "../../../../../worlds/island/entities.json" with { type: "json" };
import manifestFile from "../../../../../worlds/island/manifest.json" with { type: "json" };
import island, { SITES } from "../../../../../assets/source/terrain/island.terrain.ts";
import { cellHeight, cellSurface, heightAt, pondLevelAt, RAMP_DELTA, SURFACES, rampIndex, validateTerrain, validateTerrainAssets, worldGridCellToTerrainCell, worldToCell, type RampDir, type TerrainData } from "./terrain-data.ts";
import { islandPalette } from "../voxel/palette.ts";
import { buildField, coarseColors, islandColors, meshTerrain, meshTerrainLevels, TILES_PER_CELL, VOXELS_PER_METER } from "./terrain-mesher.ts";

const t = island.build();
const ramps = rampIndex(t);
const world = parse("WorldManifest", manifestFile);
const seed = seedFile.entities.map((e) => parse("Entity", e));
const assetManifest = parse("AssetManifest", catalogFile);
const catalog = new Map(assetManifest.assets.map((a) => [a.assetId, a]));

describe("island terrain agrees with the shared fixtures", () => {
  it("uses the same grid and units as the island world manifest", () => {
    validateTerrainAssets(validateTerrain(t), world, assetManifest);
    expect(t.worldGrid).toEqual({ origin: t.origin, gridWidth: t.gridWidth, gridDepth: t.gridDepth });
    for (const m of [Object.values(WorldManifestFixtures)[0]!, world]) {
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
    const committed = validateTerrain(JSON.parse(readFileSync(new URL("../../../../../assets/runtime/terrain/island.json", import.meta.url), "utf8")));
    expect(committed).toEqual(JSON.parse(JSON.stringify(t)));
  });
});

describe("v3 terrain validation at load and export", () => {
  it.each<[string, (data: TerrainData) => void, RegExp]>([
    ["a future version", (d) => { d.version++; }, /version/],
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
    ["overlapping bridge decks", (d) => { d.bridges.push(d.bridges[0]!); }, /duplicate bridge deck/],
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
  });

  it("checks world units and the referenced catalog version and voxel size", () => {
    expect(() => validateTerrainAssets({ ...t, heightStepMeters: 1 }, world, assetManifest)).toThrow(/grid and units/);
    for (const catalog of [{ ...assetManifest, manifestVersion: "2.0.0" }, { ...assetManifest, voxelSizeMeters: 0.125 }]) {
      expect(() => validateTerrainAssets(t, world, catalog)).toThrow(/version and voxel size/);
    }
  });

  it.each([[0.2, true], [0.3, false]] as const)("checks whether a cell fits a whole number of %f m voxels", (size, fits) => {
    const w = { ...world, spatial: { ...world.spatial, voxelSizeMeters: size } };
    const check = () => validateTerrainAssets(t, w, { ...assetManifest, voxelSizeMeters: size });
    if (fits) expect(check).not.toThrow();
    else expect(check).toThrow(/whole number of voxels/);
  });

  it("requires a catalog entry for each recipe station", () => {
    const recipe = world.recipes[0]!;
    const check = (stationAssetId: string) =>
      validateTerrainAssets(t, { ...world, recipes: [{ ...recipe, stationAssetId }] }, assetManifest);
    expect(() => check("prop.potting_bench")).not.toThrow();
    expect(() => check("prop.missing")).toThrow(/unknown station asset/);
  });

  it.each([
    [{ x: 12, z: 9 }, { x: 11, z: 10 }],
    [{ x: 0, z: 0 }, { x: 10, z: t.gridDepth }],
  ])("requires ordered in-grid placement bounds %j through %j", (min, max) => {
    expect(() => validateTerrainAssets(t, { ...world, placement: { ...world.placement, min, max } }, assetManifest)).toThrow(/placement bounds/);
  });

  it.each([
    ["prop.missing", 0, 0, "unknown asset"],
    ["prop.ruin_wall", -127.5, -127.5, "footprint"], // rotated to 1 × 3, extends past the north edge
    ["prop.ruin_wall", -58.5, -67.25, "footprint"],  // misaligned along the rotated depth
    ["flora.tree.round", 128, 0, "pivot outside grid"],
  ] as const)("rejects %s at (%f, %f)", (assetId, x, z, message) => {
    expect(() => validateTerrainAssets({ ...t, props: [{ assetId, x, z, rotation: 1 }] }, world, assetManifest)).toThrow(message);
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

type Cell = [x: number, z: number];

function rotatedSize(footprint: GridFootprint, turns: number): Cell {
  const { width, depth } = footprint;
  return turns % 2 === 0 ? [width, depth] : [depth, width];
}

function footprintCells([ax, az]: Cell, [width, depth]: Cell): Cell[] {
  const cells: Cell[] = [];
  for (let z = az; z < az + depth; z++) {
    for (let x = ax; x < ax + width; x++) cells.push([x, z]);
  }
  return cells;
}

/** Reconstruct the reference obstacles from catalog footprints and the actual island seed. */
function islandBlockers(): Set<number> {
  const occupied = new Set<number>();
  function mark(anchor: Cell, size: Cell) {
    for (const [x, z] of footprintCells(anchor, size)) occupied.add(z * t.gridWidth + x);
  }
  function markPivot(assetId: string, x: number, z: number, rotation: number) {
    const asset = catalog.get(assetId)!;
    if (!asset.blocksNavigation) return;
    const size = rotatedSize(asset.footprint, rotation);
    if (size[0] === 1 && size[1] === 1) {
      mark(worldToCell(t, x, z), size);
      return;
    }
    const ax = (x - t.origin.x) / t.cellSizeMeters - size[0] / 2;
    const az = (z - t.origin.z) / t.cellSizeMeters - size[1] / 2;
    if (!Number.isInteger(ax) || !Number.isInteger(az)) throw new Error(`Off-grid footprint for ${assetId} at ${x},${z}`);
    mark([ax, az], size);
  }
  for (const p of t.props) markPivot(p.assetId, p.x, p.z, p.rotation);
  for (const e of seed) {
    const c = e.construction;
    if (c && catalog.get(e.assetId)!.blocksNavigation) {
      mark(worldGridCellToTerrainCell(t, c.anchor.x, c.anchor.z), rotatedSize(c.footprint, c.rotation));
    } else {
      const { x, z } = e.transform.position;
      // Both unconstructed seed blockers (bush and oak) have square footprints.
      markPivot(e.assetId, x, z, 0);
    }
  }
  return occupied;
}

// A reference flood fill for the shipped island. It checks connectivity without choosing a route.
function referenceGrid(terrain: TerrainData, blocked: Set<number>) {
  const { gridWidth: w, gridDepth: d, heightStepMeters } = terrain;
  const ramps = rampIndex(terrain);
  const opposite: Record<RampDir, RampDir> = { n: "s", s: "n", w: "e", e: "w" };
  const decks = new Map<number, { level: number; alongX: boolean }>();
  for (const b of terrain.bridges) {
    const [dx, dz] = RAMP_DELTA[b.dir];
    for (let i = 0; i < b.length; i++) decks.set((b.z + dz * i) * w + b.x + dx * i, { level: b.deck, alongX: dx !== 0 });
  }
  const level = (x: number, z: number) => decks.get(z * w + x)?.level ?? cellHeight(terrain, x, z);
  const dry = (x: number, z: number) =>
    pondLevelAt(terrain, x, z) === undefined && terrain.origin.y + cellHeight(terrain, x, z) * heightStepMeters >= terrain.seaLevelMeters;
  const passable = (x: number, z: number) =>
    x >= 0 && z >= 0 && x < w && z < d && !blocked.has(z * w + x) && (decks.has(z * w + x) || dry(x, z));
  function canStep(x: number, z: number, dir: RampDir): boolean {
    const [dx, dz] = RAMP_DELTA[dir];
    const nx = x + dx;
    const nz = z + dz;
    if (!passable(x, z) || !passable(nx, nz)) return false;
    for (const i of [z * w + x, nz * w + nx]) {
      const deck = decks.get(i);
      if (deck && deck.alongX !== (dx !== 0)) return false;
    }
    const rise = level(nx, nz) - level(x, z);
    if (rise === 0) return true;
    if (rise === 1) return ramps.get(z * w + x) === dir;
    return rise === -1 && ramps.get(nz * w + nx) === opposite[dir];
  }
  function reachableFrom(start: Cell): Uint8Array {
    const seen = new Uint8Array(w * d);
    if (!passable(...start)) return seen;
    seen[start[1] * w + start[0]] = 1;
    const stack = [start];
    const directions = Object.keys(RAMP_DELTA) as RampDir[];
    while (stack.length) {
      const [x, z] = stack.pop()!;
      for (const dir of directions) {
        const [dx, dz] = RAMP_DELTA[dir];
        const nx = x + dx;
        const nz = z + dz;
        const i = nz * w + nx;
        if (seen[i] || !canStep(x, z, dir)) continue;
        seen[i] = 1;
        stack.push([nx, nz]);
      }
    }
    return seen;
  }
  return { dry, level, decks, canStep, reachableFrom };
}

describe("island navigation reference", () => {
  const blocked = islandBlockers();
  const grid = referenceGrid(t, blocked);
  const spawn = seed.find((e) => e.kind === "creature")!.transform.position;
  const seen = grid.reachableFrom(worldToCell(t, spawn.x, spawn.z));
  const reachable = (x: number, z: number) => seen[z * t.gridWidth + x] === 1;

  it("reaches the mainland landmarks and leaves the lake islet isolated", () => {
    for (const site of SITES) {
      const near = seen.some((visited, i) => {
        if (!visited) return false;
        const x = t.origin.x + (i % t.gridWidth + 0.5) * t.cellSizeMeters;
        const z = t.origin.z + (Math.floor(i / t.gridWidth) + 0.5) * t.cellSizeMeters;
        return Math.hypot(x - site.x, z - site.z) <= site.r;
      });
      expect(near, site.id).toBe(site.id !== "lake_islet");
    }
  });

  it("reaches dry action endpoints and the porch while the seeded blockers stay solid", () => {
    for (const [x, z] of [[-5.6, -6.6], [7.6, 5.4], [4.5, -2.45], [-10, 7.4]] as Cell[]) {
      expect(reachable(...worldToCell(t, x, z)), `approach at ${x},${z}`).toBe(true);
    }
    const oak = seed.find((e) => e.assetId === "flora.oak_tree.large")!.transform.position;
    const gather = world.actions.find((a) => a.kind === "gather")!;
    expect(Math.hypot(-5.6 - oak.x, -6.6 - oak.z)).toBeLessThanOrEqual(gather.rangeMeters);
    expect(Math.hypot(-5.5 - oak.x, -6.5 - oak.z)).toBeGreaterThan(gather.rangeMeters);
    for (const [x, z] of [[132, 124], [121, 119], [122, 120], [118, 136], [117, 139]] as Cell[]) {
      expect(blocked.has(z * t.gridWidth + x)).toBe(true);
      expect(reachable(x, z)).toBe(false);
    }
    expect(reachable(136, 134)).toBe(false); // submerged home pond cell
  });

  it("occupies the rotated ruin wall and the pivot cell of an off-centre tree", () => {
    for (const z of [59, 60, 61]) expect(blocked.has(z * t.gridWidth + 69)).toBe(true);
    expect(blocked.has(60 * t.gridWidth + 68)).toBe(false);
    expect(blocked.has(145 * t.gridWidth + 113)).toBe(true);
    expect(blocked.has(144 * t.gridWidth + 113)).toBe(false);
  });

  it("crosses the pond approach step through the west ramp in both directions", () => {
    expect(grid.canStep(132, 131, "w")).toBe(true);
    expect(grid.canStep(131, 131, "e")).toBe(true);
    expect(grid.canStep(131, 131, "s")).toBe(false);
    expect(grid.canStep(131, 132, "n")).toBe(false);
  });

  it("walks at deck height and crosses only along the span", () => {
    expect(heightAt(t, 68.5, -35.5, ramps)).toBe(5.5);
    expect(grid.level(196, 92) * t.heightStepMeters).toBe(6);
    for (let z = 91; z < 97; z++) {
      expect(grid.canStep(196, z, "s")).toBe(true);
      expect(grid.canStep(196, z + 1, "n")).toBe(true);
    }
    // A flush, dry side bank isolates the axis rule from water and height checks.
    const terrain = { ...t, heights: [...t.heights] };
    terrain.heights[92 * t.gridWidth + 197] = 12;
    const side = referenceGrid(terrain, blocked);
    expect(side.dry(197, 92)).toBe(true);
    expect(side.canStep(196, 92, "e")).toBe(false);
    expect(side.canStep(197, 92, "w")).toBe(false);
  });

  it("compares dry ground with the sea surface in metres", () => {
    const terrain = { ...t, heights: [...t.heights] };
    terrain.heights[130 * t.gridWidth + 128] = 0;
    expect(pondLevelAt(terrain, 128, 130)).toBeUndefined();
    expect(referenceGrid(terrain, blocked).dry(128, 130)).toBe(false);
    expect(referenceGrid({ ...terrain, seaLevelMeters: 0 }, blocked).dry(128, 130)).toBe(true);
  });

  it.each<[string, Cell, number, number, boolean]>([
    ["structure.cabin.small", [150, 185], 0, 5.59375, true],
    ["structure.cabin.small", [116, 136], 0, 5.59375, false],
    ["structure.cabin.small", [112, 140], 0, 5.59375, true],
    ["structure.cabin.small", [112, 140], 1, 5.59375, false], // clips the seeded cabin at (116, 140)
    ["structure.cabin.small", [64, 41], 0, 27.59375, false],
    ["prop.driftwood", [64, 41], 0, 24, true],
  ])("checks the full footprint and finished height of %s at %j, rotation %i", (id, anchor, turns, expectedTop, fits) => {
    const asset = catalog.get(id)!;
    const cells = footprintCells(anchor, rotatedSize(asset.footprint, turns));
    const ground = cellHeight(t, ...anchor);
    const top = t.origin.y + ground * t.heightStepMeters + asset.boundsMeters.max.y;
    const { min, max, maxHeightMeters } = world.placement;
    const clear = cells.every(([x, z]) => {
      const i = z * t.gridWidth + x;
      return x >= min.x && x <= max.x && z >= min.z && z <= max.z && cellHeight(t, x, z) === ground
        && grid.dry(x, z) && cellSurface(t, x, z) !== "path" && !ramps.has(i) && !grid.decks.has(i) && !blocked.has(i);
    });
    expect(top).toBe(expectedTop);
    expect(clear && top <= maxHeightMeters).toBe(fits);
  });
});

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
  // Look pass: calm ground (docs/superpowers/plans/2026-12-08-look-pass.md, task 2).
  const field = buildField(t);
  const colors = islandColors(islandPalette);
  const tilesBySurface = new Map<string, [number, number][]>();
  for (let cz = 0; cz < t.gridDepth; cz++)
    for (let cx = 0; cx < t.gridWidth; cx++) {
      const s = cellSurface(t, cx, cz);
      let list = tilesBySurface.get(s);
      if (!list) tilesBySurface.set(s, (list = []));
      for (let iz = 0; iz < TILES_PER_CELL; iz++) for (let ix = 0; ix < TILES_PER_CELL; ix++) list.push([cx * TILES_PER_CELL + ix, cz * TILES_PER_CELL + iz]);
    }
  const topTiles = (s: string) => tilesBySurface.get(s) ?? [];
  const colorAt = (tx: number, tz: number) => colors.top(field, tx, tz, t);
  const sameSurface = (tx: number, tz: number, s: string) => cellSurface(t, tx >> 2, tz >> 2) === s;
  const mostCommon = (xs: number[]) => {
    const n = new Map<number, number>();
    for (const x of xs) n.set(x, (n.get(x) ?? 0) + 1);
    return [...n].sort((a, b) => b[1] - a[1])[0]![0];
  };
  const pathMid = islandPalette.index("path.mid");
  const pathDark = islandPalette.index("path.dark");

  it("paints every surface with at most two tones", () => {
    for (const s of SURFACES) {
      const tones = new Set(topTiles(s).map(([x, z]) => colorAt(x, z)));
      expect(tones.size, s).toBeLessThanOrEqual(2);
    }
  });

  it("changes grass tone only at broad patch edges", () => {
    for (const s of ["grass", "meadow", "forest"] as const) {
      let pairs = 0;
      let changes = 0;
      let alt = 0;
      let blocks = 0;
      const base = mostCommon(topTiles(s).map(([x, z]) => colorAt(x, z)));
      for (const [x, z] of topTiles(s)) {
        if (x % 2 || z % 2) continue; // one sample per 0.5 m block
        blocks++;
        if (colorAt(x, z) !== base) alt++;
        if (sameSurface(x + 2, z, s)) {
          pairs++;
          if (colorAt(x + 2, z) !== colorAt(x, z)) changes++;
        }
      }
      expect(changes / pairs, s).toBeLessThanOrEqual(0.06);
      expect(alt / blocks, s).toBeGreaterThan(0.1);
      expect(alt / blocks, s).toBeLessThan(0.5);
    }
  });

  it("keeps every half-metre grass block one colour", () => {
    for (const s of ["grass", "meadow"] as const)
      for (const [x, z] of topTiles(s)) {
        if (x % 2 || z % 2) continue;
        const tone = colorAt(x, z);
        expect(colorAt(x + 1, z)).toBe(tone);
        expect(colorAt(x, z + 1)).toBe(tone);
        expect(colorAt(x + 1, z + 1)).toBe(tone);
      }
  });

  it("draws paths in one tone with a darker outer edge", () => {
    const isPath = (cx: number, cz: number) => cellSurface(t, cx, cz) === "path";
    let interior = 0;
    let westEdge = 0;
    let narrow = 0;
    for (let cz = 1; cz < t.gridDepth - 1; cz++)
      for (let cx = 1; cx < t.gridWidth - 1; cx++) {
        if (!isPath(cx, cz)) continue;
        const tx = cx * TILES_PER_CELL;
        const tz = cz * TILES_PER_CELL;
        const n = isPath(cx, cz - 1);
        const sth = isPath(cx, cz + 1);
        const w = isPath(cx - 1, cz);
        const e = isPath(cx + 1, cz);
        if (n && sth && w && e) {
          interior++;
          for (let iz = 0; iz < 4; iz++) for (let ix = 0; ix < 4; ix++) expect(colorAt(tx + ix, tz + iz)).toBe(pathMid);
        }
        if (!w && n && sth) {
          westEdge++;
          for (let iz = 0; iz < 4; iz++) {
            expect(colorAt(tx, tz + iz)).toBe(pathDark);
            expect(colorAt(tx + 1, tz + iz)).toBe(pathMid);
            expect(colorAt(tx + 2, tz + iz)).toBe(pathMid);
          }
        }
        if (!w && !e) {
          narrow++;
          for (let iz = 1; iz < 3; iz++) for (const ix of [1, 2]) expect(colorAt(tx + ix, tz + iz)).toBe(pathMid);
        }
      }
    expect(interior).toBeGreaterThan(0);
    expect(westEdge).toBeGreaterThan(0);
    expect(narrow).toBeGreaterThan(0);
  });

  // Wall columns: a tile whose neighbour is at least two height steps lower.
  const seaVox = Math.round(t.seaLevelMeters * VOXELS_PER_METER);
  const wallColumns: { tx: number; tz: number; hin: number; hout: number; dx: number; dz: number }[] = [];
  {
    const tops = field.top;
    const step = Math.round(t.heightStepMeters * VOXELS_PER_METER);
    for (let tz = 1; tz < field.td - 1 && wallColumns.length < 500; tz += 7)
      for (let tx = 1; tx < field.tw - 1 && wallColumns.length < 500; tx += 3)
        for (const [dx, dz] of [[1, 0], [0, 1], [-1, 0], [0, -1]] as const) {
          const hin = tops[tz * field.tw + tx]!;
          const hout = tops[(tz + dz) * field.tw + tx + dx]!;
          if (hin - hout >= 2 * step) {
            wallColumns.push({ tx, tz, hin, hout, dx, dz });
            break;
          }
        }
  }

  it("keeps cliff strata without single-voxel speckles", () => {
    expect(wallColumns.length).toBe(500);
    for (const c of wallColumns) {
      const runs: number[] = [];
      let prev = -1;
      for (let y = c.hout; y < c.hin; y++) {
        const col = colors.wall(field, c.tx, c.tz, y, c.hin - 1 - y, seaVox);
        if (col === prev) runs[runs.length - 1]!++;
        else runs.push(1);
        prev = col;
      }
      for (const r of runs.slice(1, -1)) expect(r, `wall at ${c.tx},${c.tz}`).toBeGreaterThanOrEqual(2);
    }
  });

  it("keeps soil strata level across neighbouring columns", () => {
    let same = 0;
    let total = 0;
    for (const c of wallColumns) {
      // The next tile along the wall face, if it has the same top, surface and drop.
      const nx = c.tx + (c.dz !== 0 ? 1 : 0);
      const nz = c.tz + (c.dx !== 0 ? 1 : 0);
      if (field.top[nz * field.tw + nx] !== c.hin || field.top[(nz + c.dz) * field.tw + nx + c.dx] !== c.hout) continue;
      if (cellSurface(t, nx >> 2, nz >> 2) !== cellSurface(t, c.tx >> 2, c.tz >> 2)) continue;
      for (let y = c.hout; y < c.hin; y++) {
        total++;
        if (colors.wall(field, c.tx, c.tz, y, c.hin - 1 - y, seaVox) === colors.wall(field, nx, nz, y, c.hin - 1 - y, seaVox)) same++;
      }
    }
    expect(total).toBeGreaterThan(1000);
    expect(same / total).toBeGreaterThanOrEqual(0.9);
  });

  it("keeps the far view calm too", () => {
    const coarse = coarseColors(colors, islandPalette);
    for (const s of SURFACES) {
      const tones = new Set<number>();
      for (const [x, z] of topTiles(s)) if (field.top[z * field.tw + x]! > -16) tones.add(coarse.top(field, x, z, t));
      expect(tones.size, s).toBeLessThanOrEqual(2);
    }
  });

  it("keeps paths their middle tone in the far view, where the dark edge is under a pixel", () => {
    const coarse = coarseColors(colors, islandPalette);
    let total = 0;
    let dark = 0;
    for (const [x, z] of topTiles("path")) {
      if (field.top[z * field.tw + x]! <= -16) continue;
      total++;
      if (coarse.top(field, x, z, t) === pathDark) dark++;
    }
    expect(total).toBeGreaterThan(1000);
    expect(dark / total).toBeLessThan(0.05);
  });

  it("keeps the garden's far-view brightness at the mean of its furrows", () => {
    const coarse = coarseColors(colors, islandPalette);
    const lum = (i: number) => {
      const [r, g, b] = islandPalette.get(i).linear;
      return 0.2126 * r + 0.7152 * g + 0.0722 * b;
    };
    let fine = 0;
    let far = 0;
    const tiles = topTiles("tilled");
    for (const [x, z] of tiles) {
      fine += lum(colorAt(x, z));
      far += lum(coarse.top(field, x, z, t));
    }
    expect(tiles.length).toBeGreaterThan(100);
    expect(far / fine).toBeGreaterThan(0.85);
    expect(far / fine).toBeLessThan(1.15);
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
    // Calm ground merges well at both levels (look pass: fine 394,614 -> 210,812, coarse 85,440 -> 66,406).
    expect(fine).toBeLessThan(250_000);
    expect(coarse).toBeLessThan(80_000);
    expect(coarse * 3).toBeLessThan(fine);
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
