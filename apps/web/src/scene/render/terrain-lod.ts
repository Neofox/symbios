import { CHUNK_SIZE } from "@symbios/contracts";
import { Box3, BufferAttribute, BufferGeometry, type Camera, Frustum, Group, Matrix4, Mesh, type Material, type OrthographicCamera, type PerspectiveCamera, Sphere, Vector3 } from "three";
import { BlockRegions, chunkOrigin, quadIndices, type BlockLooks, type BlockMesh, type BlockRegionsOptions, type RegionBatch, type RegionStats } from "../blocks/mesher.ts";
import type { BlockPublication } from "../blocks/sync.ts";
import { bubbledMaterial, type SightBubble } from "./sight-bubble.ts";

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
 *
 * Both levels draw with the shared voxel material, and only while the see-through bubble is open with the
 * terrain's own copy, which the bubble cuts (sight-bubble.ts): its discard costs time on every fragment. The
 * shadow pass draws the coarse mesh with three's depth material instead, so a roof with a hole in it still
 * shades the room below it.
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
 * A triangle without area that stands for `material` while it waits for the bubble to open or close; `fx` for a
 * voxel material that reads the `_fx` attribute. three.js compiles a program at its first draw, and again when
 * the number of lights changes. The scene compiles this one ahead for the view, in the background, and the
 * shadow pass draws it at every refresh, so nothing compiles when the bubble opens.
 */
export function keepCompiled(material: Material, fx = false): Mesh {
  const g = new BufferGeometry();
  g.setAttribute("position", new BufferAttribute(new Float32Array(3), 3));
  g.setAttribute("color", new BufferAttribute(new Float32Array(3), 3));
  if (fx) g.setAttribute("_fx", new BufferAttribute(new Float32Array(2), 2));
  g.setIndex([0, 0, 0]);
  const m = new Mesh(g, material);
  m.name = `keep_${material.name}`;
  m.frustumCulled = false;
  m.castShadow = m.receiveShadow = true;
  m.layers.set(SHADOW_LAYER);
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
  /** Stands for the terrain's two materials, whichever one it draws with (`keepCompiled`). The scene holds it. */
  readonly programs = new Group();
  readonly #regions: BlockRegions;
  readonly #plain: Material;
  readonly #cut: Material;
  #bubble: SightBubble | undefined;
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

  constructor(looks: BlockLooks, material: Material, options?: BlockRegionsOptions) {
    this.group.name = "blocks";
    this.#regions = new BlockRegions(looks, options);
    this.#plain = material;
    this.#cut = bubbledMaterial(material);
    this.programs.name = "blocks_programs";
    this.programs.add(keepCompiled(this.#plain), keepCompiled(this.#cut));
  }

  /** The bubble the terrain is seen through, if any. The drawn hole follows the shared uniforms (`writeBubble`). */
  get bubble(): SightBubble | undefined {
    return this.#bubble;
  }

  set bubble(s: SightBubble | undefined) {
    const before = this.#material;
    this.#bubble = s;
    if (this.#material === before) return;
    for (const r of [...this.#shown.values(), ...(this.#staged?.values() ?? [])]) if (r) r.fine.material = r.coarse.material = this.#material;
  }

  get #material(): Material {
    return this.#bubble === undefined ? this.#plain : this.#cut;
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

  /** Removes every region, disposes its buffers and the terrain's own material, and drops the store. */
  dispose(): void {
    this.#dropStaged();
    this.#clear();
    this.#regions.clear();
    for (const m of this.programs.children) (m as Mesh).geometry.dispose();
    this.programs.clear();
    this.#cut.dispose();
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
    // Until a view chooses, the cheaper level.
    fine.visible = false;
    coarse.layers.enable(0);
    return { rx: b.rx, rz: b.rz, box: fine.geometry.boundingBox!.clone(), fine, coarse };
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
