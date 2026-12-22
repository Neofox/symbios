import type { AssetManifest, WorldManifest } from "@symbios/contracts";

// The island's offline authoring input (ADR 0012, Consequences). A heightfield that
// assets/source/terrain/island.terrain.ts builds and pipeline/island-blocks.ts converts to the
// block world. Private to the asset pipeline: no runtime, viewer or contract reads it, and it is
// never exported as a file. Plan 6 reworks the island authoring.

export type RampDir = "n" | "s" | "e" | "w";

export interface TerrainPoint {
  x: number;
  y: number;
  z: number;
}

export interface TerrainPond {
  id: string;
  levelMeters: number;
  cells: number[];
}

/** The low cell with stairs rising one height step towards dir. */
export interface TerrainRamp {
  x: number;
  z: number;
  dir: RampDir;
}

/** A straight span beginning at the first deck cell. Deck height is measured in height steps. */
export interface TerrainBridge {
  x: number;
  z: number;
  dir: RampDir;
  length: number;
  deck: number;
}

/** An authored asset pivot in world metres with a quarter-turn rotation. An omitted y places the asset on the ground. */
export interface PropPlacement {
  assetId: string;
  x: number;
  y?: number;
  z: number;
  rotation: number;
}

/** The block templates a terrain can stamp (assets/source/terrain/templates). */
export const STAMP_TEMPLATES = ["cottage", "ruin_wall", "watchtower", "ruined_arch", "stone_altar", "boulder", "sea_stack"] as const;
export type StampTemplate = (typeof STAMP_TEMPLATES)[number];

/**
 * A block template the export stamps into the terrain (plan 6), placed as a prop is: its footprint
 * centred on the pivot (x, z) in world metres, turned by a quarter turn, standing on the pivot's
 * column. `seed` shapes the template (island-stamps.ts builds it).
 */
export interface TerrainStamp {
  template: StampTemplate;
  x: number;
  z: number;
  rotation: number;
  seed: number;
}

/** Heights and surfaces use row-major cell indices; surfaces index SURFACES. */
export interface TerrainData {
  terrainId: string;
  version: number;
  origin: TerrainPoint;
  worldGrid: { origin: TerrainPoint; gridWidth: number; gridDepth: number };
  cellSizeMeters: number;
  heightStepMeters: number;
  gridWidth: number;
  gridDepth: number;
  seaLevelMeters: number;
  heights: number[];
  surface: number[];
  ponds: TerrainPond[];
  ramps: TerrainRamp[];
  bridges: TerrainBridge[];
  props: PropPlacement[];
  stamps: TerrainStamp[];
  scatterSeed: number;
}

// Append only: TerrainData stores indices into this list.
export const SURFACES = ["grass", "meadow", "sand", "dirt", "path", "stone", "tilled", "pond_bed", "forest", "autumn", "clay", "marsh", "rock", "dune", "glade", "peat", "loam", "gravel"] as const;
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

/** Check the relationships between cells once, before conversion. */
export function validateTerrain(value: TerrainData): TerrainData {
  const t = value as TerrainData;
  if (t.surface.some((s) => !Number.isInteger(s) || s < 0 || s >= SURFACES.length)) throw new Error(`terrain ${t.terrainId}: unknown surface index`);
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
  return t;
}

/** Cross-file checks before conversion. */
export function validateTerrainAssets(t: TerrainData, world: WorldManifest, catalog: AssetManifest): void {
  if (world.assetManifestVersion !== catalog.manifestVersion || world.blocks.voxelMeters !== catalog.voxelSizeMeters) {
    throw new Error("terrain: catalog version and voxel size must match the world manifest");
  }
  const assets = new Map(catalog.assets.map((a) => [a.assetId, a]));
  if (assets.size !== catalog.assets.length) throw new Error("terrain: duplicate catalog asset id");
  for (const sp of world.vegetation.species) {
    for (const stage of sp.stages) {
      for (const asset of stage.assets) {
        if (!assets.has(asset)) throw new Error(`terrain: ${sp.slug} ${stage.stage} references unknown asset ${asset}`);
      }
    }
  }
  // Stations block walking. Every other placed object follows its asset (a door or ladder is walk-through).
  const stationAssets = new Set(world.workshop.stations.map(s => s.assetId));
  for (const { assetId, kind } of world.workshop.objects) {
    const a = assets.get(assetId);
    if (!a?.runtime || a.category !== kind) throw new Error(`terrain: expected ${kind} asset ${assetId}`);
    if (stationAssets.has(assetId) && !a.blocksNavigation) throw new Error(`terrain: expected solid station asset ${assetId}`);
    const { min, max } = a.boundsMeters;
    const half = world.blocks.volume.blockMeters / 2;
    if (min.y !== 0 || max.y <= 0 ||
      Math.max(-min.x, max.x) > a.footprint.width * half ||
      Math.max(-min.z, max.z) > a.footprint.depth * half) throw new Error(`terrain: invalid pivot or footprint for ${assetId}`);
  }
  for (const { itemType, assetId } of world.workshop.stations) {
    if (!world.workshop.objects.some(o => o.itemType === itemType && o.assetId === assetId)) {
      throw new Error(`terrain: station ${itemType} requires a matching placed object for ${assetId}`);
    }
  }
  for (const { itemType } of world.workshop.tools) {
    const a = assets.get(`item.${itemType}`);
    if (!a?.runtime || a.category !== "item" || a.blocksNavigation) throw new Error(`terrain: invalid held asset item.${itemType}`);
  }
  for (const { stationAssetId } of world.recipes) {
    if (stationAssetId !== undefined && !assets.has(stationAssetId)) throw new Error(`terrain: unknown station asset ${stationAssetId}`);
  }
  for (const p of t.props) {
    const asset = assets.get(p.assetId);
    if (!asset) throw new Error(`terrain: prop references unknown asset ${p.assetId}`);
    if (!inBounds(t, ...worldToCell(t, p.x, p.z))) throw new Error(`terrain: ${p.assetId} pivot outside grid`);
  }
  for (const s of t.stamps) {
    if (!STAMP_TEMPLATES.includes(s.template)) throw new Error(`terrain: unknown stamp template ${String(s.template)}`);
    if (!Number.isInteger(s.rotation) || s.rotation < 0 || s.rotation > 3) throw new Error(`terrain: ${s.template} at ${s.x},${s.z} is not turned by a quarter turn`);
    if (!inBounds(t, ...worldToCell(t, s.x, s.z))) throw new Error(`terrain: ${s.template} pivot outside grid`);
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

export function worldToCell(t: TerrainData, wx: number, wz: number): [number, number] {
  return [Math.floor((wx - t.origin.x) / t.cellSizeMeters), Math.floor((wz - t.origin.z) / t.cellSizeMeters)];
}
