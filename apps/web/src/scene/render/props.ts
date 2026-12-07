import { Group, InstancedMesh, Matrix4, type Mesh, type Object3D, Quaternion, Vector3 } from "three";
import { heightAt, type RampDir, type TerrainData } from "../terrain/terrain-data.ts";
import { AssetLibrary } from "./assets.ts";

/**
 * Static terrain props (cabin dressing, forests, boulders). Assets placed more
 * than once are drawn as one InstancedMesh per part mesh, so a forest of 60
 * pines costs a handful of draw calls. Props with light hints stay as clones
 * (each needs its own point light).
 */
export async function buildProps(t: TerrainData, lib: AssetLibrary, ramps: Map<number, RampDir>): Promise<Group> {
  const group = new Group();
  group.name = "props";
  const byAsset = new Map<string, typeof t.props>();
  for (const p of t.props) {
    const list = byAsset.get(p.assetId) ?? [];
    list.push(p);
    byAsset.set(p.assetId, list);
  }
  const place = new Matrix4();
  const q = new Quaternion();
  const up = new Vector3(0, 1, 0);
  const one = new Vector3(1, 1, 1);
  await Promise.all(
    [...byAsset].map(async ([assetId, list]) => {
      const tpl = await lib.get(assetId);
      let lit = false;
      tpl.scene.traverse((o) => {
        if ((o.userData as { symbios?: { light?: unknown } }).symbios?.light) lit = true;
      });
      const matrices = list.map((p) => {
        q.setFromAxisAngle(up, (p.rotation * Math.PI) / 2);
        return new Matrix4().compose(new Vector3(p.x, heightAt(t, p.x, p.z, ramps), p.z), q, one);
      });
      if (lit || list.length === 1 || tpl.placeholder) {
        for (const m of matrices) {
          const o = AssetLibrary.instantiate(tpl);
          o.applyMatrix4(m);
          o.name = `prop_${assetId}`;
          group.add(o);
        }
        return;
      }
      tpl.scene.updateMatrixWorld(true);
      const meshes: Mesh[] = [];
      tpl.scene.traverse((o: Object3D) => {
        if ((o as Mesh).isMesh) meshes.push(o as Mesh);
      });
      for (const mesh of meshes) {
        const inst = new InstancedMesh(mesh.geometry, mesh.material, matrices.length);
        inst.name = `props_${assetId}_${mesh.name}`;
        inst.castShadow = true;
        inst.receiveShadow = true;
        matrices.forEach((m, i) => inst.setMatrixAt(i, place.multiplyMatrices(m, mesh.matrixWorld)));
        inst.instanceMatrix.needsUpdate = true;
        inst.computeBoundingSphere();
        group.add(inst);
      }
    }),
  );
  return group;
}
