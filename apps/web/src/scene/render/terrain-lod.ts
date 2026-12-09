import { CHUNK_SIZE } from "@symbios/contracts";
import { Box3, BufferAttribute, BufferGeometry, type Camera, Frustum, Group, Matrix4, Mesh, type Material, type OrthographicCamera, type PerspectiveCamera, Sphere, Vector3 } from "three";
import type { MeshData } from "../voxel/mesher.ts";
import { meshTerrainLevels, TILES_PER_CELL } from "../terrain/terrain-mesher.ts";
import type { TerrainData } from "../terrain/terrain-data.ts";
import { BlockRegions, chunkOrigin, quadIndices, type BlockLooks, type BlockMesh, type BlockRegionsOptions, type RegionBatch, type RegionStats } from "../blocks/mesher.ts";
import type { BlockPublication } from "../blocks/sync.ts";

/**
 * Terrain drawn at two colour levels with identical geometry, so switching never pops the
 * silhouette:
 *
 * - near pieces draw the fine level (baked corner AO, exact patches) while its smallest feature
 *   covers enough pixels; farther pieces draw the coarse level;
 * - the coarse mesh is always the shadow caster: it lives on SHADOW_LAYER, which the key light's
 *   shadow camera renders and the view camera does not, and joins layer 0 when it is also the
 *   visible level.
 *
 * Two sources: the heightfield (buildTerrainLod, terrain-mesher.ts, retired by Plan 3 Task 7) and
 * block regions (BlockTerrain, blocks/mesher.ts).
 */

export const SHADOW_LAYER = 1;
/** Fine level while a heightfield 1/4 m tile covers this many pixels. */
const FINE_TILE_PX = 1.5;
/** Fine level while a block covers this many pixels: the same pixels per metre as FINE_TILE_PX. */
export const FINE_BLOCK_PX = 3;

export interface TerrainLod {
  group: Group;
  update(camera: Camera, viewportHeightPx: number): void;
  stats(): { chunks: number; fine: number; triangles: number };
}

interface Piece {
  box: Box3;
  fine: Mesh;
  coarse: Mesh;
}

/** The view a level choice is made for: frustum, eye and pixels per metre at a distance. */
class View {
  readonly frustum = new Frustum();
  readonly eye = new Vector3();
  #k = 0;
  #orthoPpm = 0;
  #persp = false;
  readonly #vp = new Matrix4();
  readonly #last: number[] = [];

  /** Takes the camera; false when it has not moved since the last call. */
  set(camera: Camera, viewportHeightPx: number): boolean {
    camera.updateMatrixWorld();
    const key = [...camera.matrixWorld.elements, ...camera.projectionMatrix.elements, viewportHeightPx];
    if (key.length === this.#last.length && key.every((v, i) => Math.abs(v - this.#last[i]!) < 1e-4)) return false;
    this.#last.splice(0, this.#last.length, ...key);
    this.#vp.multiplyMatrices(camera.projectionMatrix, camera.matrixWorldInverse);
    this.frustum.setFromProjectionMatrix(this.#vp);
    this.eye.setFromMatrixPosition(camera.matrixWorld);
    const persp = (camera as PerspectiveCamera).isPerspectiveCamera ? (camera as PerspectiveCamera) : undefined;
    this.#persp = persp !== undefined;
    this.#k = persp ? viewportHeightPx / (2 * Math.tan((persp.fov * Math.PI) / 360)) : 0;
    const o = camera as OrthographicCamera;
    this.#orthoPpm = persp ? 0 : viewportHeightPx / ((o.top - o.bottom) / o.zoom);
    return true;
  }

  /** Pixels per metre at the nearest point of `box`. */
  ppm(box: Box3): number {
    return this.#persp ? this.#k / Math.max(0.1, box.distanceToPoint(this.eye)) : this.#orthoPpm;
  }
}

/** Shows the fine or the coarse mesh of a piece. Returns the drawn triangle count when visible. */
function choose(p: Piece, view: View, featureMeters: number, featurePx: number): { fine: boolean; triangles: number } {
  const inView = view.frustum.intersectsBox(p.box);
  const fine = inView && featureMeters * view.ppm(p.box) >= featurePx;
  p.fine.visible = fine;
  if (fine) p.coarse.layers.disable(0);
  else p.coarse.layers.enable(0);
  const drawn = fine ? p.fine : p.coarse;
  return { fine, triangles: inView ? ((drawn.geometry.index!.count / 3) | 0) : 0 };
}

function geometry(m: MeshData): BufferGeometry {
  const g = new BufferGeometry();
  g.setAttribute("position", new BufferAttribute(m.positions, 3));
  g.setAttribute("color", new BufferAttribute(m.colors, 3));
  g.setIndex(new BufferAttribute(m.indices, 1));
  g.computeBoundingBox();
  g.computeBoundingSphere();
  return g;
}

export function buildTerrainLod(t: TerrainData, material: Material, chunkCells = 32): TerrainLod {
  const group = new Group();
  group.name = "terrain";
  const chunks: Piece[] = [];
  for (const c of meshTerrainLevels(t, chunkCells)) {
    const fine = new Mesh(geometry(c.fine), material);
    fine.name = `terrain_${c.cx}_${c.cz}`;
    fine.receiveShadow = true;
    const coarse = new Mesh(geometry(c.coarse), material);
    coarse.name = `terrain_${c.cx}_${c.cz}_coarse`;
    coarse.castShadow = true;
    coarse.receiveShadow = true;
    coarse.layers.set(SHADOW_LAYER);
    group.add(fine, coarse);
    chunks.push({ box: fine.geometry.boundingBox!.clone(), fine, coarse });
  }

  const view = new View();
  let fineCount = 0;
  let triangles = 0;
  const tile = t.cellSizeMeters / TILES_PER_CELL;

  return {
    group,
    update(camera, viewportHeightPx) {
      if (!view.set(camera, viewportHeightPx)) return;
      fineCount = 0;
      triangles = 0;
      for (const c of chunks) {
        const r = choose(c, view, tile, FINE_TILE_PX);
        if (r.fine) fineCount++;
        triangles += r.triangles;
      }
    },
    stats: () => ({ chunks: chunks.length, fine: fineCount, triangles }),
  };
}

// ---------------------------------------------------------------------------------------------
// Block regions

/** Counters for the perf report: geometry, mesh generation and upload, each timed apart. */
export interface BlockTerrainStats extends RegionStats {
  /** Regions with geometry. */
  regions: number;
  /** Regions drawing their fine level. */
  fine: number;
  /** Triangles of the visible levels of in-view regions. */
  triangles: number;
  /** Chunks waiting to be meshed. */
  pending: number;
  /**
   * Milliseconds spent building region geometries (CPU side). Three.js uploads the buffers to the
   * GPU at their first draw, which is timed with the draws, not here.
   */
  uploadMillis: number;
}

interface Region extends Piece {
  readonly rx: number;
  readonly rz: number;
}

function blockGeometry(m: BlockMesh): BufferGeometry {
  const g = new BufferGeometry();
  g.setAttribute("position", new BufferAttribute(m.positions, 3));
  g.setAttribute("color", new BufferAttribute(m.colors, 3));
  g.setIndex(new BufferAttribute(quadIndices(m.quadCount), 1));
  const b = m.bounds;
  g.boundingBox = new Box3(new Vector3(b[0], b[1], b[2]), new Vector3(b[3], b[4], b[5]));
  g.boundingSphere = g.boundingBox.getBoundingSphere(new Sphere());
  return g;
}

const now = (): number => (typeof performance === "undefined" ? Date.now() : performance.now());

/**
 * The block world's ground: exposed block faces in 32 m regions (blocks/mesher.ts), two levels
 * each, kept in step with the verified store the block sync publishes.
 *
 * Call `publish` for every BlockPublication, `update` once per frame with the view camera (level
 * choice, and the priority of pending work), and `process` with a time budget to mesh pending
 * chunks and upload the regions they complete. A replacement drops every region at once; an edit
 * swaps its regions together when they are all rebuilt, disposing the superseded buffers.
 */
export class BlockTerrain {
  readonly group = new Group();
  readonly #regions: BlockRegions;
  readonly #material: Material;
  readonly #shown = new Map<number, Region>();
  readonly #view = new View();
  #viewed = false;
  #changed = false;
  #fine = 0;
  #triangles = 0;
  #uploadMillis = 0;
  readonly #box = new Box3();

  constructor(looks: BlockLooks, material: Material, options?: BlockRegionsOptions) {
    this.group.name = "blocks";
    this.#regions = new BlockRegions(looks, options);
    this.#material = material;
  }

  /** True once a store is published and every pending chunk is meshed and uploaded. */
  get ready(): boolean {
    return this.#regions.store !== undefined && this.#regions.pending === 0;
  }

  /** Takes a verified publication of the block sync. */
  publish(pub: BlockPublication): void {
    if (this.#regions.publish(pub) === "replace") this.#clear();
  }

  /**
   * Meshes pending chunks for about `budgetMillis` (at least one), visible and near ones first,
   * then uploads every region that is ready. Returns `ready`.
   */
  process(budgetMillis = Infinity): boolean {
    const batches = this.#regions.process(budgetMillis, this.#priority());
    if (batches.length > 0) {
      const t = now();
      for (const b of batches) this.#swap(b);
      this.#uploadMillis += now() - t;
      this.#changed = true;
    }
    return this.ready;
  }

  /** Chooses each region's level for the view camera. */
  update(camera: Camera, viewportHeightPx: number): void {
    const moved = this.#view.set(camera, viewportHeightPx);
    this.#viewed = true;
    if (!moved && !this.#changed) return;
    this.#changed = false;
    this.#fine = 0;
    this.#triangles = 0;
    for (const r of this.#shown.values()) {
      const c = choose(r, this.#view, this.#blockMeters(), FINE_BLOCK_PX);
      if (c.fine) this.#fine++;
      this.#triangles += c.triangles;
    }
  }

  stats(): BlockTerrainStats {
    return {
      ...this.#regions.stats,
      regions: this.#shown.size,
      fine: this.#fine,
      triangles: this.#triangles,
      pending: this.#regions.pending,
      uploadMillis: this.#uploadMillis,
    };
  }

  /** Removes every region, disposes its buffers and drops the store. */
  dispose(): void {
    this.#clear();
    this.#regions.clear();
  }

  #blockMeters(): number {
    return this.#regions.store?.volume.blockMeters ?? 0.5;
  }

  #clear(): void {
    for (const r of this.#shown.values()) this.#drop(r);
    this.#shown.clear();
    this.#changed = true;
  }

  #drop(r: Region): void {
    this.group.remove(r.fine, r.coarse);
    r.fine.geometry.dispose();
    r.coarse.geometry.dispose();
  }

  #swap(b: RegionBatch): void {
    const old = this.#shown.get(b.region);
    if (old !== undefined) {
      this.#drop(old);
      this.#shown.delete(b.region);
    }
    if (b.fine.quadCount === 0) return;
    const fine = new Mesh(blockGeometry(b.fine), this.#material);
    fine.name = `blocks_${b.rx}_${b.rz}`;
    fine.receiveShadow = true;
    fine.matrixAutoUpdate = false;
    const coarse = new Mesh(blockGeometry(b.coarse), this.#material);
    coarse.name = `blocks_${b.rx}_${b.rz}_coarse`;
    coarse.castShadow = true;
    coarse.receiveShadow = true;
    coarse.matrixAutoUpdate = false;
    coarse.layers.set(SHADOW_LAYER);
    const r: Region = { rx: b.rx, rz: b.rz, box: fine.geometry.boundingBox!.clone(), fine, coarse };
    // Until a view chooses, draw the cheaper level.
    if (this.#viewed) choose(r, this.#view, this.#blockMeters(), FINE_BLOCK_PX);
    else {
      fine.visible = false;
      coarse.layers.enable(0);
    }
    this.group.add(fine, coarse);
    this.#shown.set(b.region, r);
  }

  /** Pending-work order for the last view: chunks in view first, then by distance. */
  #priority(): ((index: number) => number) | undefined {
    const store = this.#regions.store;
    if (!this.#viewed || store === undefined) return undefined;
    const v = store.volume;
    const edge = CHUNK_SIZE * v.blockMeters;
    return (index) => {
      const o = chunkOrigin(store, index);
      const min = new Vector3(v.origin.x + o.x * v.blockMeters, v.origin.y + o.y * v.blockMeters, v.origin.z + o.z * v.blockMeters);
      this.#box.set(min, min.clone().addScalar(edge));
      const d = this.#box.distanceToPoint(this.#view.eye);
      return (this.#view.frustum.intersectsBox(this.#box) ? 0 : 1e9) + d;
    };
  }
}
