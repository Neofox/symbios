import { CHUNK_SIZE, type BlockVolumeSpec } from "@symbios/contracts";
import { Box3, BufferAttribute, BufferGeometry, type Camera, DoubleSide, Frustum, Group, type Material, Matrix4, Mesh, MeshBasicMaterial, type OrthographicCamera, type PerspectiveCamera, PlaneGeometry, Sphere, Vector3 } from "three";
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
 * The source is the verified block world: block regions (BlockTerrain, blocks/mesher.ts).
 */

export const SHADOW_LAYER = 1;
/** Fine level while a block covers this many pixels (the heightfield's 1/4 m tiles at 1.5 px). */
export const FINE_BLOCK_PX = 3;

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

/**
 * The sun's shadow is drawn from the blocks' far faces. There are none under the ground, which is
 * hollow, so from a room lamplight would slip out below the outer wall's foot. A lamp's shadow, the only
 * one with a perspective camera, takes the near faces too.
 */
const solidToLamps: Mesh["onBeforeShadow"] = (_renderer, _object, _camera, shadowCamera, _geometry, depthMaterial) => {
  if ((shadowCamera as PerspectiveCamera).isPerspectiveCamera) depthMaterial.side = DoubleSide;
};

/**
 * A dark floor under the whole block volume. The block meshes are hollow, so a camera inside a wall looks down
 * through it past the ground, and would see the bright sky below. From anywhere else the ground hides it.
 */
export function underground({ origin, size, blockMeters }: BlockVolumeSpec): Mesh {
  const w = size.x * blockMeters, d = size.z * blockMeters;
  const m = new Mesh(new PlaneGeometry(w, d).rotateX(-Math.PI / 2), new MeshBasicMaterial({ color: 0x1c1610, fog: false }));
  m.name = "underground";
  m.position.set(origin.x + w / 2, origin.y - 0.01, origin.z + d / 2);
  return m;
}

const now = (): number => (typeof performance === "undefined" ? Date.now() : performance.now());

/**
 * The block world's ground: exposed block faces in 32 m regions (blocks/mesher.ts), two levels
 * each, kept in step with the verified store the block sync publishes.
 *
 * Call `publish` for every BlockPublication, `update` once per frame with the view camera (level
 * choice, and the priority of pending work), and `process` with a time budget to mesh pending
 * chunks and upload the regions they complete. An edit swaps its regions together when they are
 * all rebuilt, disposing the superseded buffers.
 *
 * A replacement (a new baseline) keeps the old world's regions drawn while the new ones are built
 * aside, then swaps every region at once when the last is ready, so the ground never flashes away
 * and an edit that lands meanwhile is part of the same swap. Only the very first world, with
 * nothing to keep, shows region by region as it is meshed; edits are atomic once `ready`.
 */
export class BlockTerrain {
  readonly group = new Group();
  readonly #regions: BlockRegions;
  readonly #material: Material;
  readonly #shown = new Map<number, Region>();
  /** A replacement being built aside (region -> its geometry, or null when it has none). */
  #staged: Map<number, Region | null> | undefined;
  readonly #view = new View();
  #viewed = false;
  #changed = false;
  #fine = 0;
  #triangles = 0;
  #uploadMillis = 0;
  readonly #box = new Box3();
  /** Another material for the regions that touch a box (`cut`). */
  #cut: { material: Material; box: Box3 } | undefined;

  constructor(looks: BlockLooks, material: Material, options?: BlockRegionsOptions) {
    this.group.name = "blocks";
    this.#regions = new BlockRegions(looks, options);
    this.#material = material;
  }

  /** True once a store is published and every pending chunk is meshed, uploaded and drawn. */
  get ready(): boolean {
    return this.#regions.store !== undefined && this.#regions.pending === 0 && this.#staged === undefined;
  }

  /** True while a published store has chunks to mesh or a staged replacement to swap in: `process` has work. */
  get busy(): boolean {
    return this.#regions.store !== undefined && (this.#regions.pending > 0 || this.#staged !== undefined);
  }

  /** Takes a verified publication of the block sync. */
  publish(pub: BlockPublication): void {
    if (this.#regions.publish(pub) !== "replace") return;
    this.#dropStaged();
    // Keep the drawn world until the replacement is complete; with nothing drawn, show it as it comes.
    if (this.#shown.size > 0) this.#staged = new Map();
  }

  /**
   * Meshes pending chunks for about `budgetMillis` (at least one), visible and near ones first,
   * then uploads every region that is ready. Returns `ready`.
   */
  process(budgetMillis = Infinity): boolean {
    const batches = this.#regions.process(budgetMillis, this.#priority());
    const staged = this.#staged;
    if (batches.length > 0) {
      const t = now();
      for (const b of batches) {
        if (staged === undefined) this.#swap(b);
        else {
          const old = staged.get(b.region);
          if (old) this.#dispose(old);
          staged.set(b.region, this.#region(b) ?? null);
        }
      }
      this.#uploadMillis += now() - t;
      this.#changed = true;
    }
    if (staged !== undefined && this.#regions.pending === 0) {
      // The replacement is complete: every region goes at once.
      this.#clear();
      for (const [k, r] of staged) {
        if (r === null) continue;
        if (this.#viewed) choose(r, this.#view, this.#blockMeters(), FINE_BLOCK_PX);
        this.group.add(r.fine, r.coarse);
        this.#shown.set(k, r);
      }
      this.#staged = undefined;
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

  /** Draws the regions that touch `box` with `material` from now on, and all others as usual. Shadows stay as they are. */
  cut(material?: Material, box?: Box3): void {
    this.#cut = material && box && { material, box: box.clone() };
    for (const r of this.#shown.values()) r.fine.material = r.coarse.material = this.#materialFor(r.box);
  }

  #materialFor(box: Box3): Material {
    return this.#cut?.box.intersectsBox(box) ? this.#cut.material : this.#material;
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
    this.#dropStaged();
    this.#clear();
    this.#regions.clear();
  }

  #dropStaged(): void {
    if (this.#staged === undefined) return;
    for (const r of this.#staged.values()) if (r) this.#dispose(r);
    this.#staged = undefined;
  }

  #dispose(r: Region): void {
    r.fine.geometry.dispose();
    r.coarse.geometry.dispose();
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
    this.#dispose(r);
  }

  #swap(b: RegionBatch): void {
    const old = this.#shown.get(b.region);
    if (old !== undefined) {
      this.#drop(old);
      this.#shown.delete(b.region);
    }
    const r = this.#region(b);
    if (r === undefined) return;
    // Until a view chooses, draw the cheaper level.
    if (this.#viewed) choose(r, this.#view, this.#blockMeters(), FINE_BLOCK_PX);
    else {
      r.fine.visible = false;
      r.coarse.layers.enable(0);
    }
    this.group.add(r.fine, r.coarse);
    this.#shown.set(b.region, r);
  }

  /** The two meshes of a region batch, not yet drawn; undefined when it has no faces. */
  #region(b: RegionBatch): Region | undefined {
    if (b.fine.quadCount === 0) return undefined;
    const geometry = blockGeometry(b.fine), box = geometry.boundingBox!.clone(), material = this.#materialFor(box);
    const fine = new Mesh(geometry, material);
    fine.name = `blocks_${b.rx}_${b.rz}`;
    fine.receiveShadow = true;
    fine.matrixAutoUpdate = false;
    const coarse = new Mesh(blockGeometry(b.coarse), material);
    coarse.name = `blocks_${b.rx}_${b.rz}_coarse`;
    coarse.castShadow = true;
    coarse.receiveShadow = true;
    coarse.matrixAutoUpdate = false;
    coarse.layers.set(SHADOW_LAYER);
    coarse.onBeforeShadow = solidToLamps;
    // Until a view chooses, the cheaper level.
    fine.visible = false;
    coarse.layers.enable(0);
    return { rx: b.rx, rz: b.rz, box, fine, coarse };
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
