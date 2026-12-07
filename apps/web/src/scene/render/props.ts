import { type Camera, Frustum, Group, InstancedMesh, Matrix4, type OrthographicCamera, type PerspectiveCamera, Quaternion, Sphere, Vector3 } from "three";
import { heightAt, type RampDir, type TerrainData } from "../terrain/terrain-data.ts";
import { AssetLibrary, type AssetPiece } from "./assets.ts";

/**
 * Static terrain props: forests, boulders, cabin dressing. Thousands of them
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
 */

const VOXEL = 1 / 16;
/** A level is used while one of its voxels covers at least this many pixels. */
const MIN_VOXEL_PX = 0.9;
/** Extra radius for culling, so off-screen trees still cast shadows into view. */
const SHADOW_MARGIN = 6;

interface Batch {
  level: number;
  meshes: { inst: InstancedMesh; local: Matrix4 }[];
  count: number;
}

interface InstancedAsset {
  base: Matrix4[];
  centers: Vector3[];
  radius: number;
  batches: Batch[];
}

export interface PropField {
  group: Group;
  /** Re-culls and re-picks LODs for the camera. Cheap when the camera has not moved. */
  update(camera: Camera, viewportHeightPx: number): void;
  stats(): { instances: number; visible: number; byLevel: Record<number, number> };
}

export async function buildProps(t: TerrainData, lib: AssetLibrary, ramps: Map<number, RampDir>): Promise<PropField> {
  const group = new Group();
  group.name = "props";
  const byAsset = new Map<string, typeof t.props>();
  for (const p of t.props) {
    const list = byAsset.get(p.assetId) ?? [];
    list.push(p);
    byAsset.set(p.assetId, list);
  }
  const q = new Quaternion();
  const up = new Vector3(0, 1, 0);
  const one = new Vector3(1, 1, 1);
  const instanced: InstancedAsset[] = [];
  let total = 0;

  await Promise.all(
    [...byAsset].map(async ([assetId, list]) => {
      const tpl = await lib.get(assetId);
      let lit = false;
      tpl.scene.traverse((o) => {
        if ((o.userData as { symbios?: { light?: unknown } }).symbios?.light) lit = true;
      });
      const base = list.map((p) => {
        q.setFromAxisAngle(up, (p.rotation * Math.PI) / 2);
        return new Matrix4().compose(new Vector3(p.x, p.y ?? heightAt(t, p.x, p.z, ramps), p.z), q, one);
      });
      total += base.length;
      if (lit || tpl.placeholder) {
        for (const m of base) {
          const o = AssetLibrary.instantiate(tpl);
          o.applyMatrix4(m);
          o.name = `prop_${assetId}`;
          group.add(o);
        }
        return;
      }
      const b = tpl.def?.boundsMeters;
      const mid = b ? new Vector3((b.min.x + b.max.x) / 2, (b.min.y + b.max.y) / 2, (b.min.z + b.max.z) / 2) : new Vector3(0, 0.5, 0);
      const radius = b ? Math.hypot(b.max.x - b.min.x, b.max.y - b.min.y, b.max.z - b.min.z) / 2 : 1;
      const centers = base.map((m) => mid.clone().applyMatrix4(m));
      const batches: Batch[] = [];
      for (const [level, pieces] of [...tpl.levels].sort((a, c) => a[0] - c[0])) {
        batches.push({ level, meshes: pieces.map((piece: AssetPiece) => meshFor(piece, base.length, `props_${assetId}_lod${level}`, group)), count: 0 });
      }
      instanced.push({ base, centers, radius, batches });
    }),
  );

  const frustum = new Frustum();
  const vp = new Matrix4();
  const tmp = new Matrix4();
  const sphere = new Sphere();
  const camPos = new Vector3();
  const lastKey: number[] = [];
  let visible = 0;
  const byLevel: Record<number, number> = {};

  return {
    group,
    update(camera, viewportHeightPx) {
      camera.updateMatrixWorld();
      // Skip the refill while neither the camera nor the viewport changed.
      const key = [...camera.matrixWorld.elements, ...camera.projectionMatrix.elements, viewportHeightPx];
      if (key.length === lastKey.length && key.every((v, i) => Math.abs(v - lastKey[i]!) < 1e-4)) return;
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
            tmp.multiplyMatrices(a.base[i]!, m.local);
            tmp.toArray(m.inst.instanceMatrix.array, pick.count * 16);
          }
          pick.count++;
          visible++;
          byLevel[pick.level] = (byLevel[pick.level] ?? 0) + 1;
        }
        for (const b of a.batches)
          for (const m of b.meshes) {
            m.inst.count = b.count;
            m.inst.visible = b.count > 0;
            m.inst.instanceMatrix.needsUpdate = true;
          }
      }
    },
    stats: () => ({ instances: total, visible, byLevel: { ...byLevel } }),
  };
}

function meshFor(piece: AssetPiece, capacity: number, name: string, group: Group): { inst: InstancedMesh; local: Matrix4 } {
  const inst = new InstancedMesh(piece.geometry, piece.material, capacity);
  inst.name = name;
  inst.castShadow = true;
  inst.receiveShadow = true;
  inst.count = 0;
  inst.visible = false;
  // Culling is done per instance above; the mesh-level bounding sphere would cover the island.
  inst.frustumCulled = false;
  group.add(inst);
  return { inst, local: piece.matrix };
}
