import { parse, type AssetManifest, type TerrainData, type TerrainDir as RampDir, type TerrainPoint, type WorldManifest } from "@symbios/contracts";

export type { TerrainData, TerrainDir as RampDir, TerrainProp as PropPlacement } from "@symbios/contracts";

// Append only: TerrainData stores indices into this list.
export const SURFACES = ["grass", "meadow", "sand", "dirt", "path", "stone", "tilled", "pond_bed", "forest", "autumn", "clay", "marsh", "rock", "dune", "glade"] as const;
export type Surface = (typeof SURFACES)[number];

export interface TerrainSource {
  build(): TerrainData;
}

export const RAMP_DELTA: Record<RampDir, [number, number]> = { n: [0, -1], s: [0, 1], e: [1, 0], w: [-1, 0] };

function inBounds(t: TerrainData, x: number, z: number): boolean {
  return x >= 0 && z >= 0 && x < t.gridWidth && z < t.gridDepth;
}

function sameOrigin(a: TerrainPoint, b: TerrainPoint): boolean {
  return a.x === b.x && a.y === b.y && a.z === b.z;
}

/** Check the v3 disk contract and relationships between cells once, at the asset boundary. */
export function validateTerrain(value: unknown): TerrainData {
  const t = parse("TerrainData", value);
  const n = t.gridWidth * t.gridDepth;
  if (t.heights.length !== n || t.surface.length !== n) throw new Error(`terrain ${t.terrainId}: expected ${n} cells`);
  const g = t.worldGrid;
  if (g.gridWidth !== t.gridWidth || g.gridDepth !== t.gridDepth || !sameOrigin(g.origin, t.origin)) {
    throw new Error("terrain: terrain dimensions and origin must match its world grid");
  }
  const ramps = new Set<number>();
  for (const r of t.ramps) {
    const [dx, dz] = RAMP_DELTA[r.dir];
    if (!inBounds(t, r.x, r.z) || !inBounds(t, r.x + dx, r.z + dz)) throw new Error(`terrain: ramp at ${r.x},${r.z} leads outside grid`);
    const i = r.z * t.gridWidth + r.x;
    if (ramps.has(i)) throw new Error(`terrain: duplicate ramp cell ${i}`);
    ramps.add(i);
    const lo = cellHeight(t, r.x, r.z);
    const hi = cellHeight(t, r.x + dx, r.z + dz);
    if (hi !== lo + 1) throw new Error(`terrain: ramp at ${r.x},${r.z} ${r.dir} spans ${lo}→${hi}, expected one step`);
  }

  const pondIDs = new Set<string>();
  const water = new Map<number, number>();
  for (const p of t.ponds) {
    if (pondIDs.has(p.id)) throw new Error(`terrain: duplicate pond id ${p.id}`);
    pondIDs.add(p.id);
    for (const c of p.cells) {
      if (c >= n) throw new Error(`terrain: pond cell ${c} out of range`);
      if (water.has(c)) throw new Error(`terrain: duplicate pond cell ${c}`);
      water.set(c, p.levelMeters);
    }
  }
  // A pond's bed sits below its surface. Its neighbours hold the water or drain to lower water.
  const ground = (x: number, z: number) => t.origin.y + cellHeight(t, x, z) * t.heightStepMeters;
  for (const p of t.ponds) {
    for (const c of p.cells) {
      const x = c % t.gridWidth;
      const z = Math.floor(c / t.gridWidth);
      if (ground(x, z) >= p.levelMeters) throw new Error(`terrain: ${p.id} bed at ${x},${z} is not under its water`);
      for (const [dx, dz] of Object.values(RAMP_DELTA)) {
        const nx = x + dx, nz = z + dz;
        if (!inBounds(t, nx, nz) || water.has(nz * t.gridWidth + nx)) continue;
        const h = ground(nx, nz);
        if (h >= p.levelMeters || (h < t.seaLevelMeters && p.levelMeters >= t.seaLevelMeters)) continue;
        throw new Error(`terrain: ${p.id} leaks at ${nx},${nz} (ground ${h} m < water ${p.levelMeters} m)`);
      }
    }
  }

  const decks = new Set<number>();
  for (const b of t.bridges) {
    const [dx, dz] = RAMP_DELTA[b.dir];
    for (let i = -1; i <= b.length; i++) {
      const x = b.x + dx * i, z = b.z + dz * i;
      if (!inBounds(t, x, z)) throw new Error(`terrain: bridge at ${b.x},${b.z} extends outside grid`);
      const c = z * t.gridWidth + x;
      if (i === -1 || i === b.length) {
        if (t.heights[c] !== b.deck || water.has(c) || ground(x, z) < t.seaLevelMeters) {
          throw new Error(`terrain: bridge bank at ${x},${z} must be dry land at deck height`);
        }
      } else {
        if (decks.has(c)) throw new Error(`terrain: duplicate bridge deck cell ${c}`);
        if (t.heights[c]! >= b.deck) throw new Error(`terrain: bridge deck at ${x},${z} must span lower ground`);
        decks.add(c);
      }
    }
  }
  pondIndex.set(t, water);
  return t;
}

/** Cross-file checks shared by the asset exporter and the renderer before meshing. */
export function validateTerrainAssets(t: TerrainData, world: WorldManifest, catalog: AssetManifest): void {
  const s = world.spatial;
  if (!sameOrigin(t.origin, s.origin) || t.gridWidth !== s.gridWidth || t.gridDepth !== s.gridDepth ||
      t.cellSizeMeters !== s.cellSizeMeters || t.heightStepMeters !== s.heightStepMeters) {
    throw new Error("terrain: grid and units must match the world manifest");
  }
  if (world.assetManifestVersion !== catalog.manifestVersion || s.voxelSizeMeters !== catalog.voxelSizeMeters) {
    throw new Error("terrain: catalog version and voxel size must match the world manifest");
  }
  if (!Number.isInteger(s.cellSizeMeters / s.voxelSizeMeters)) throw new Error("terrain: each cell must fit a whole number of voxels");
  const { min, max } = world.placement;
  if (!inBounds(t, min.x, min.z) || !inBounds(t, max.x, max.z) || min.x > max.x || min.z > max.z) {
    throw new Error("terrain: placement bounds must be ordered and inside the grid");
  }
  const assets = new Map(catalog.assets.map((a) => [a.assetId, a]));
  if (assets.size !== catalog.assets.length) throw new Error("terrain: duplicate catalog asset id");
  for (const { stationAssetId } of world.recipes) {
    if (stationAssetId !== undefined && !assets.has(stationAssetId)) throw new Error(`terrain: unknown station asset ${stationAssetId}`);
  }
  for (const p of t.props) {
    const asset = assets.get(p.assetId);
    if (!asset) throw new Error(`terrain: prop references unknown asset ${p.assetId}`);
    if (!inBounds(t, ...worldToCell(t, p.x, p.z))) throw new Error(`terrain: ${p.assetId} pivot outside grid`);
    const { width, depth } = asset.footprint;
    if (!asset.blocksNavigation || (width === 1 && depth === 1)) continue;
    const [w, d] = p.rotation % 2 === 0 ? [width, depth] : [depth, width];
    const x = (p.x - t.origin.x) / t.cellSizeMeters - w / 2;
    const z = (p.z - t.origin.z) / t.cellSizeMeters - d / 2;
    if (!Number.isInteger(x) || !Number.isInteger(z) || !inBounds(t, x, z) || !inBounds(t, x + w - 1, z + d - 1)) {
      throw new Error(`terrain: ${p.assetId} footprint at ${p.x},${p.z} must align and fit inside the grid`);
    }
  }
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
 * Ground height in metres at a world position. Ramp cells rise in four treads
 * toward their high neighbour. Other cells are flat.
 */
export function heightAt(t: TerrainData, wx: number, wz: number, rampIndex?: Map<number, RampDir>): number {
  const [cx, cz] = worldToCell(t, wx, wz);
  const base = cellHeight(t, cx, cz) * t.heightStepMeters + t.origin.y;
  const dir = rampIndex?.get(cz * t.gridWidth + cx);
  if (!dir) return base;
  const fx = (wx - t.origin.x) / t.cellSizeMeters - cx;
  const fz = (wz - t.origin.z) / t.cellSizeMeters - cz;
  const fraction = dir === "e" || dir === "w" ? fx : fz;
  // The mesh assigns an exact boundary to the tile on its increasing axis.
  const tile = Math.floor(fraction * 4);
  const tread = dir === "w" || dir === "n" ? 3 - tile : tile;
  return base + ((tread + 1) / 4) * t.heightStepMeters;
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
