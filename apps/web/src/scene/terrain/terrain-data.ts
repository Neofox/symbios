/**
 * Shared terrain data (proposal P1 in assets/proposals/contract-proposals.md).
 *
 * Heights are integer height steps per navigation cell, so art and simulation
 * read the same numbers: Go's navigation grid samples `heightAt`, the renderer
 * meshes the same cells. No contract carries terrain yet; until one does, this
 * format lives in assets/runtime/terrain/*.json and is generated from
 * assets/source/terrain/*.terrain.ts.
 */

// Append only: TerrainData stores indices into this list.
export const SURFACES = ["grass", "meadow", "sand", "dirt", "path", "stone", "tilled", "pond_bed", "forest", "autumn", "clay", "marsh", "rock", "dune", "glade"] as const;
export type Surface = (typeof SURFACES)[number];

export type RampDir = "n" | "s" | "e" | "w";

export interface PropPlacement {
  /** Asset slug from the AssetManifest. */
  assetId: string;
  /** Pivot position in world metres. */
  x: number;
  z: number;
  /** Pivot height in metres; omitted means on the terrain (bridge decks set it). */
  y?: number;
  /** Quarter turns (0–3), counter-clockwise seen from +Y (ADR 0003). */
  rotation: number;
}

export interface TerrainData {
  terrainId: string;
  version: number;
  /** World position of the minimum corner of terrain cell (0, 0). */
  origin: { x: number; y: number; z: number };
  /**
   * The world manifest's navigation grid (`spatial.origin`, `gridWidth`,
   * `gridDepth`). Construction anchors are cells of THIS grid, not of the
   * terrain. The terrain covers it, cell-aligned, and may extend beyond it:
   * land outside is art only until the manifest grows (proposal P7).
   */
  worldGrid: { origin: { x: number; y: number; z: number }; gridWidth: number; gridDepth: number };
  cellSizeMeters: number;
  heightStepMeters: number;
  gridWidth: number;
  gridDepth: number;
  seaLevelMeters: number;
  /** Row-major (index = z * gridWidth + x): top of each cell column, in height steps. */
  heights: number[];
  /** Row-major surface index into SURFACES. */
  surface: number[];
  ponds: { id: string; levelMeters: number; cells: number[] }[];
  /** Stairs built into the LOW cell, rising toward the neighbour in `dir` (one height step). */
  ramps: { x: number; z: number; dir: RampDir }[];
  /**
   * Footbridges: `length` cells from (x, z) stepping toward `dir` are walkable
   * at `deck` height steps, along the bridge only. The cells just before and
   * after the span are land at deck height (the banks it joins).
   */
  bridges: { x: number; z: number; dir: RampDir; length: number; deck: number }[];
  /** Authored static props (fences, woodpile, lantern). Proposed as world entities (P1). */
  props: PropPlacement[];
  /** Seed for cosmetic scatter (grass tufts, flowers, pebbles). Never affects simulation. */
  scatterSeed: number;
}

export interface TerrainSource {
  build(): TerrainData;
}

export const RAMP_DELTA: Record<RampDir, [number, number]> = { n: [0, -1], s: [0, 1], e: [1, 0], w: [-1, 0] };

export function validateTerrain(t: TerrainData): void {
  const n = t.gridWidth * t.gridDepth;
  if (t.heights.length !== n || t.surface.length !== n) throw new Error(`terrain ${t.terrainId}: expected ${n} cells`);
  for (const h of t.heights) if (!Number.isInteger(h) || h < -8 || h > 96) throw new Error(`terrain: bad height ${h}`);
  for (const s of t.surface) if (!Number.isInteger(s) || s < 0 || s >= SURFACES.length) throw new Error(`terrain: bad surface ${s}`);
  for (const r of t.ramps) {
    const [dx, dz] = RAMP_DELTA[r.dir];
    const lo = cellHeight(t, r.x, r.z);
    const hi = cellHeight(t, r.x + dx, r.z + dz);
    if (hi !== lo + 1) throw new Error(`terrain: ramp at ${r.x},${r.z} ${r.dir} spans ${lo}→${hi}, expected one step`);
  }
  for (const p of t.ponds) for (const c of p.cells) if (c < 0 || c >= n) throw new Error(`terrain: pond cell ${c} out of range`);
  // Water is held or falls: a pond's bed is under its surface, and every
  // neighbour is a bank at least as high, other water, or the sea below it.
  for (const p of t.ponds)
    for (const c of p.cells) {
      const x = c % t.gridWidth;
      const z = Math.floor(c / t.gridWidth);
      if (cellHeight(t, x, z) * t.heightStepMeters >= p.levelMeters) throw new Error(`terrain: ${p.id} bed at ${x},${z} is not under its water`);
      for (const [dx, dz] of Object.values(RAMP_DELTA)) {
        if (pondLevelAt(t, x + dx, z + dz) !== undefined) continue;
        const g = cellHeight(t, x + dx, z + dz) * t.heightStepMeters;
        if (g >= p.levelMeters || (g < t.seaLevelMeters && p.levelMeters >= t.seaLevelMeters)) continue;
        throw new Error(`terrain: ${p.id} leaks at ${x + dx},${z + dz} (ground ${g} m < water ${p.levelMeters} m)`);
      }
    }
  for (const b of t.bridges) {
    const [dx, dz] = RAMP_DELTA[b.dir];
    for (let i = -1; i <= b.length; i++) {
      const h = cellHeight(t, b.x + dx * i, b.z + dz * i);
      const end = i === -1 || i === b.length;
      if (end ? h !== b.deck : h >= b.deck) throw new Error(`terrain: bridge at ${b.x},${b.z} ${end ? "must land on banks at" : "must span lower ground than"} its deck (${b.deck})`);
    }
  }
  const g = t.worldGrid;
  const ox = (g.origin.x - t.origin.x) / t.cellSizeMeters;
  const oz = (g.origin.z - t.origin.z) / t.cellSizeMeters;
  if (!Number.isInteger(ox) || !Number.isInteger(oz) || ox < 0 || oz < 0 || ox + g.gridWidth > t.gridWidth || oz + g.gridDepth > t.gridDepth)
    throw new Error(`terrain ${t.terrainId}: must cover the world grid, cell-aligned`);
}

export function cellHeight(t: TerrainData, x: number, z: number): number {
  if (x < 0 || z < 0 || x >= t.gridWidth || z >= t.gridDepth) return -4;
  return t.heights[z * t.gridWidth + x]!;
}

export function cellSurface(t: TerrainData, x: number, z: number): Surface {
  if (x < 0 || z < 0 || x >= t.gridWidth || z >= t.gridDepth) return "sand";
  return SURFACES[t.surface[z * t.gridWidth + x]!]!;
}

/** World position (min corner) of a world-grid cell, e.g. a construction anchor. */
export function worldGridCellToWorld(t: TerrainData, x: number, z: number): [number, number] {
  return [t.worldGrid.origin.x + x * t.cellSizeMeters, t.worldGrid.origin.z + z * t.cellSizeMeters];
}

/** Terrain cell index of a world-grid cell (both grids share the cell size and are aligned). */
export function worldGridCellToTerrainCell(t: TerrainData, x: number, z: number): [number, number] {
  return [x + Math.round((t.worldGrid.origin.x - t.origin.x) / t.cellSizeMeters), z + Math.round((t.worldGrid.origin.z - t.origin.z) / t.cellSizeMeters)];
}

export function worldToCell(t: TerrainData, wx: number, wz: number): [number, number] {
  return [Math.floor((wx - t.origin.x) / t.cellSizeMeters), Math.floor((wz - t.origin.z) / t.cellSizeMeters)];
}

/**
 * Ground height in metres at a world position. Ramp cells interpolate across
 * the cell toward their high neighbour; every other cell is flat.
 */
export function heightAt(t: TerrainData, wx: number, wz: number, rampIndex?: Map<number, RampDir>): number {
  const [cx, cz] = worldToCell(t, wx, wz);
  const base = cellHeight(t, cx, cz) * t.heightStepMeters + t.origin.y;
  const dir = rampIndex?.get(cz * t.gridWidth + cx);
  if (!dir) return base;
  const fx = (wx - t.origin.x) / t.cellSizeMeters - cx;
  const fz = (wz - t.origin.z) / t.cellSizeMeters - cz;
  const f = dir === "e" ? fx : dir === "w" ? 1 - fx : dir === "s" ? fz : 1 - fz;
  // Four treads of a quarter step each; the last tread is level with the high cell.
  const k = Math.min(3, Math.max(0, Math.floor(f * 4)));
  return base + ((k + 1) / 4) * t.heightStepMeters;
}

export function rampIndex(t: TerrainData): Map<number, RampDir> {
  const m = new Map<number, RampDir>();
  for (const r of t.ramps) m.set(r.z * t.gridWidth + r.x, r.dir);
  return m;
}

const pondIndex = new WeakMap<TerrainData, Map<number, number>>();

export function pondLevelAt(t: TerrainData, x: number, z: number): number | undefined {
  let m = pondIndex.get(t);
  if (!m) {
    m = new Map();
    for (const p of t.ponds) for (const c of p.cells) m.set(c, p.levelMeters);
    pondIndex.set(t, m);
  }
  if (x < 0 || z < 0 || x >= t.gridWidth || z >= t.gridDepth) return undefined;
  return m.get(z * t.gridWidth + x);
}
