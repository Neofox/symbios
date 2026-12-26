import type { StaticProp } from "@symbios/contracts";
import { BufferGeometry, type Camera, DynamicDrawUsage, Frustum, Group, InstancedBufferAttribute, InstancedMesh, type Material, Matrix4, Mesh, type Object3D, type OrthographicCamera, type PerspectiveCamera, Quaternion, type Raycaster, Sphere, Vector3 } from "three";
import { AssetLibrary, type AssetPiece, type AssetTemplate } from "./assets.ts";
import { approachCoverage, canopyMaterial, type FollowSightline, isCanopy, isCrownDetail, OCCLUDING_COVERAGE } from "./follow-occlusion.ts";

/**
 * Static props of the block world (BlockWorld.props: forests, small boulders,
 * garden dressing), placed at their exported position, Y and quarter turn. Thousands of them
 * on the 256 m island, so each asset is drawn as instanced meshes per level of
 * detail, refilled when the camera moves:
 *
 * - instances outside the view frustum (plus a shadow margin) are skipped;
 * - the rest pick the baked LOD whose voxel still covers about a pixel
 *   (full voxels near the camera, 2× and 4× downsamples further away).
 *
 * Props with light hints stay as plain clones (a point light per lantern).
 * One-off landmarks are instanced too: the batch costs nothing extra and they
 * get the same culling and LODs.
 *
 * A cleared prop (its scenery ID cleared by the backend) is hidden: built hidden when the
 * download says so, or hidden by ID when an edit clears it. Nothing un-hides one; a reload
 * rebuilds the field from its store.
 */

const VOXEL = 1 / 16;
/** A level is used while one of its voxels covers at least this many pixels. */
const MIN_VOXEL_PX = 0.9;
/** Extra radius for culling, so off-screen trees still cast shadows into view. */
const SHADOW_MARGIN = 6;

interface Batch {
  level: number;
  meshes: BatchMesh[];
  indices: number[];
  canopy?: BatchMesh;
  count: number;
}

interface BatchMesh {
  inst: InstancedMesh;
  local: Matrix4;
  coverage?: InstancedBufferAttribute;
  fadedMaterial?: Material;
  opaqueMaterial: Material;
}

interface InstancedAsset {
  ids: string[];
  base: Matrix4[];
  centers: Vector3[];
  radius: number;
  batches: Batch[];
  /** 1 for a cleared instance, by local index. */
  hidden: Uint8Array;
  canopy?: { opacity: Float64Array; blocked: Uint8Array };
}

/** Where a scenery ID is drawn: an instance of an asset, or a plain clone. */
type Placement = { asset: InstancedAsset; local: number } | { clone: Object3D };

export interface PropField {
  group: Group;
  /** Re-culls and re-picks LODs for the camera. Cheap when the camera has not moved. */
  update(camera: Camera, viewportHeightPx: number, sightline?: FollowSightline, dt?: number): void;
  /**
   * Hides the props with these scenery IDs (cleared ones). Idempotent; an ID the field does not
   * hold is ignored. The next update re-culls.
   */
  hide(ids: readonly string[]): void;
  /** `hidden` counts the hidden props, instanced and cloned. */
  stats(): { instances: number; visible: number; hidden: number; byLevel: Record<number, number> };
  /** Removes the field and frees what it made (instance buffers, canopy coverage and faded materials); the asset templates stay cached. */
  dispose(): void;
}

/** Resolve a click against the visible LODs of all fields together. Three's raycaster alone
 * also visits hidden clones, so walk visible children first. A faded crown lets the click through. */
export function pickScenery(ray: Raycaster, fields: (Group | undefined)[], maxDistance = Infinity): string | undefined {
  const drawn: Mesh[] = [];
  for (const field of fields) field?.traverseVisible(o => {
    if (o instanceof Mesh && (o.userData.owners || o.userData.scenery)) drawn.push(o);
  });
  for (const { distance, object, instanceId } of ray.intersectObjects(drawn, false)) {
    if (distance > maxDistance) break;
    if (object.userData.scenery) return object.userData.scenery;
    if (!(object instanceof InstancedMesh) || instanceId === undefined) continue;
    const coverage = object.geometry.getAttribute("canopyCoverage");
    if (coverage && coverage.getX(instanceId) < 0.5) continue;
    return object.userData.owners[instanceId];
  }
  return undefined;
}

export async function buildProps(props: readonly StaticProp[], lib: AssetLibrary, adopted?: (id: string) => boolean): Promise<PropField> {
  const byAsset = new Map<string, StaticProp[]>();
  const plants = new Set<string>();
  for (const p of props) {
    // Retain the ID for cleared-overlay counts, but allocate no duplicate meshes.
    if (adopted?.(p.id)) {
      plants.add(p.id);
      continue;
    }
    const list = byAsset.get(p.assetId) ?? [];
    list.push(p);
    byAsset.set(p.assetId, list);
  }
  return buildInstanceField(await Promise.all([...byAsset].map(async ([assetId, list]) => ({
    assetId, list, tpl: await lib.get(assetId),
  }))), plants);
}

export interface PlacementPose {
  id: string;
  x: number;
  y: number;
  z: number;
  rotation: number;
  yaw?: number;
  cleared?: boolean;
}

/** Synchronous for vegetation edits: all stage templates were loaded at baseline. */
export function buildInstanceField(groups: { assetId: string; list: PlacementPose[]; tpl: AssetTemplate }[], plants = new Set<string>()): PropField {
  const group = new Group();
  group.name = "props";
  const q = new Quaternion();
  const up = new Vector3(0, 1, 0);
  const one = new Vector3(1, 1, 1);
  const instanced: InstancedAsset[] = [];
  const placements = new Map<string, Placement>();
  let total = plants.size;
  let hidden = 0;

  for (const { assetId, list, tpl } of groups) {
    let lit = false;
    tpl.scene.traverse((o) => {
      if ((o.userData as { symbios?: { light?: unknown } }).symbios?.light) lit = true;
    });
    const base = list.map((p) => {
      q.setFromAxisAngle(up, p.yaw ?? (p.rotation * Math.PI) / 2);
      return new Matrix4().compose(new Vector3(p.x, p.y, p.z), q, one);
    });
    total += base.length;
    if (lit || tpl.placeholder) {
      for (const [i, m] of base.entries()) {
        const o = AssetLibrary.instantiate(tpl);
        o.applyMatrix4(m);
        o.name = `prop_${assetId}`;
        o.traverse(piece => { if (piece instanceof Mesh) piece.userData.scenery = list[i]!.id; });
        if (list[i]!.cleared === true) {
          o.visible = false;
          hidden++;
        }
        placements.set(list[i]!.id, { clone: o });
        group.add(o);
      }
      continue;
    }
    const b = tpl.def?.boundsMeters;
    const mid = b ? new Vector3((b.min.x + b.max.x) / 2, (b.min.y + b.max.y) / 2, (b.min.z + b.max.z) / 2) : new Vector3(0, 0.5, 0);
    const radius = b ? Math.hypot(b.max.x - b.min.x, b.max.y - b.min.y, b.max.z - b.min.z) / 2 : 1;
    const centers = base.map((m) => mid.clone().applyMatrix4(m));
    const batches: Batch[] = [];
    for (const [level, pieces] of [...tpl.levels].sort((a, c) => a[0] - c[0])) {
      const meshes = pieces.map((piece) => meshFor(piece, base.length, `props_${assetId}_lod${level}`, group));
      const canopy = meshes.find((_, i) => isCanopy(pieces[i]!.name));
      if (meshes.length) meshes[0]!.inst.userData.primary = true;
      batches.push({ level, meshes, indices: [], count: 0, ...(canopy && { canopy }) });
    }
    const asset: InstancedAsset = { ids: list.map(p => p.id), base, centers, radius, batches, hidden: new Uint8Array(base.length) };
    for (const [i, p] of list.entries()) {
      placements.set(p.id, { asset, local: i });
      if (p.cleared === true) {
        asset.hidden[i] = 1;
        hidden++;
      }
    }
    if (batches.some((b) => b.canopy)) {
      asset.canopy = { opacity: new Float64Array(base.length).fill(1), blocked: new Uint8Array(base.length) };
    }
    instanced.push(asset);
  }

  const frustum = new Frustum();
  const vp = new Matrix4();
  const tmp = new Matrix4();
  const sphere = new Sphere();
  const camPos = new Vector3();
  const lastKey: number[] = [];
  let lastSightRevision: number | undefined;
  let lastSightline: FollowSightline | undefined;
  let fading = false;
  let visible = 0;
  const byLevel: Record<number, number> = {};

  return {
    group,
    update(camera, viewportHeightPx, sightline, dt = 0) {
      camera.updateMatrixWorld();
      // Skip the refill while neither the camera nor the viewport changed.
      const key = [...camera.matrixWorld.elements, ...camera.projectionMatrix.elements, viewportHeightPx];
      const recull = key.length !== lastKey.length || key.some((v, i) => Math.abs(v - lastKey[i]!) >= 1e-4);
      const rayChanged = lastSightline !== sightline || lastSightRevision !== sightline?.revision;
      if (!recull && !rayChanged && !fading) return;
      lastSightRevision = sightline?.revision;
      lastSightline = sightline;
      if (recull) {
        lastKey.splice(0, lastKey.length, ...key);

        vp.multiplyMatrices(camera.projectionMatrix, camera.matrixWorldInverse);
        frustum.setFromProjectionMatrix(vp);
        camPos.setFromMatrixPosition(camera.matrixWorld);
        const persp = (camera as PerspectiveCamera).isPerspectiveCamera ? (camera as PerspectiveCamera) : undefined;
        const k = persp ? viewportHeightPx / (2 * Math.tan((persp.fov * Math.PI) / 360)) : 0;
        const orthoPpm = persp ? 0 : viewportHeightPx / (((camera as OrthographicCamera).top - (camera as OrthographicCamera).bottom) / (camera as OrthographicCamera).zoom);
        visible = 0;
        for (const l of Object.keys(byLevel)) delete byLevel[Number(l)];

        for (const a of instanced) {
          for (const b of a.batches) b.count = 0;
          const levels = a.batches;
          for (let i = 0; i < a.base.length; i++) {
            if (a.hidden[i]) continue;
            sphere.center.copy(a.centers[i]!);
            sphere.radius = a.radius + SHADOW_MARGIN;
            if (!frustum.intersectsSphere(sphere)) continue;
            const ppm = persp ? k / Math.max(0.1, camPos.distanceTo(a.centers[i]!) - a.radius) : orthoPpm;
            // Finest level whose voxel still covers MIN_VOXEL_PX (levels ascend: 1, 2, 4); the coarsest otherwise.
            const px1 = VOXEL * ppm;
            let pick = levels[levels.length - 1]!;
            for (const b of levels)
              if (b.level * px1 >= MIN_VOXEL_PX) {
                pick = b;
                break;
              }
            for (const m of pick.meshes) {
              m.inst.userData.owners[pick.count] = a.ids[i];
              tmp.multiplyMatrices(a.base[i]!, m.local);
              tmp.toArray(m.inst.instanceMatrix.array, pick.count * 16);
            }
            pick.indices[pick.count++] = i;
            visible++;
            byLevel[pick.level] = (byLevel[pick.level] ?? 0) + 1;
          }
          for (const b of a.batches)
            for (const m of b.meshes) {
              m.inst.userData.owners.length = b.count;
              m.inst.boundingSphere = null; // InstancedMesh.raycast caches the previous cull.
              m.inst.count = b.count;
              m.inst.visible = b.count > 0;
              m.inst.instanceMatrix.needsUpdate = true;
            }
        }
      }

      fading = false;
      for (const a of instanced) {
        const canopy = a.canopy;
        if (!canopy) continue;
        for (const batch of a.batches) {
          const crown = batch.canopy;
          if (!crown?.coverage) continue;
          let changed = recull;
          let hasFade = false;
          for (let slot = 0; slot < batch.count; slot++) {
            const i = batch.indices[slot]!;
            if (recull || rayChanged) {
              canopy.blocked[i] = sightline?.hits(crown.inst.geometry, tmp.multiplyMatrices(a.base[i]!, crown.local)) ? 1 : 0;
            }
            const blocked = canopy.blocked[i] === 1;
            const current = canopy.opacity[i]!;
            const next = approachCoverage(current, blocked, dt);
            hasFade ||= next < 1;
            fading ||= next !== (blocked ? OCCLUDING_COVERAGE : 1);
            if (!recull && current === next) continue;
            canopy.opacity[i] = next;
            for (const m of batch.meshes) m.coverage?.setX(slot, next);
            changed = true;
          }
          // The ordinary island pass can use early depth rejection across the dense forest.
          for (const m of batch.meshes) if (m.coverage) {
            m.inst.material = hasFade ? m.fadedMaterial! : m.opaqueMaterial;
            if (changed) m.coverage.needsUpdate = true;
          }
        }
      }
    },
    hide(ids) {
      for (const id of ids) {
        const at = placements.get(id);
        if (at === undefined) {
          if (plants.delete(id)) hidden++;
          continue;
        }
        if ("clone" in at) {
          if (!at.clone.visible) continue;
          at.clone.visible = false;
        } else {
          if (at.asset.hidden[at.local] === 1) continue;
          at.asset.hidden[at.local] = 1;
          // Re-cull at the next update, even with the camera still.
          lastKey.length = 0;
        }
        hidden++;
      }
    },
    stats: () => ({ instances: total, visible, hidden, byLevel: { ...byLevel } }),
    dispose() {
      group.removeFromParent();
      // The instance buffers, and each canopy mesh's own geometry and faded material. Vertex and
      // index buffers and the opaque materials belong to the cached asset templates.
      group.traverse((o) => {
        if (o instanceof InstancedMesh) o.dispose();
      });
      for (const a of instanced) for (const b of a.batches) for (const m of b.meshes) if (m.coverage) disposeCanopy(m);
    },
  };
}

/**
 * Frees what meshFor made for a canopy piece. The renderer frees every buffer a geometry holds when
 * it is disposed, so the template's attributes and index are detached first: only the coverage
 * buffer goes.
 */
function disposeCanopy(mesh: BatchMesh): void {
  const geometry = mesh.inst.geometry;
  for (const name of Object.keys(geometry.attributes)) if (geometry.getAttribute(name) !== mesh.coverage) geometry.deleteAttribute(name);
  geometry.setIndex(null);
  geometry.dispose();
  mesh.fadedMaterial?.dispose();
}

function meshFor(piece: AssetPiece, capacity: number, name: string, group: Group): BatchMesh {
  let { geometry } = piece;
  let fadedMaterial: Material | undefined;
  let coverage: InstancedBufferAttribute | undefined;
  const part = piece.name.split("__")[0]!;
  if (isCanopy(piece.name) || isCrownDetail(piece.name)) {
    // Isolate the per-batch instance attribute while sharing the asset's original GPU vertex/index buffers.
    geometry = new BufferGeometry();
    for (const [k, attr] of Object.entries(piece.geometry.attributes)) geometry.setAttribute(k, attr);
    geometry.setIndex(piece.geometry.index);
    coverage = new InstancedBufferAttribute(new Float32Array(capacity).fill(1), 1).setUsage(DynamicDrawUsage);
    geometry.setAttribute("canopyCoverage", coverage);
    fadedMaterial = canopyMaterial(piece.material, true);
  }
  const inst = new InstancedMesh(geometry, piece.material, capacity);
  inst.name = name;
  inst.userData = { part, owners: [] };
  inst.castShadow = true;
  inst.receiveShadow = true;
  inst.count = 0;
  inst.visible = false;
  // Culling is done per instance above; the mesh-level bounding sphere would cover the island.
  inst.frustumCulled = false;
  group.add(inst);
  return { inst, local: piece.matrix, opaqueMaterial: piece.material, ...(coverage && { coverage, fadedMaterial: fadedMaterial! }) };
}
