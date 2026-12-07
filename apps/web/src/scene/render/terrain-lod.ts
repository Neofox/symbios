import { Box3, BufferAttribute, BufferGeometry, type Camera, Frustum, Group, Matrix4, Mesh, type Material, type OrthographicCamera, type PerspectiveCamera, Vector3 } from "three";
import type { MeshData } from "../voxel/mesher.ts";
import { meshTerrainLevels, TILES_PER_CELL } from "../terrain/terrain-mesher.ts";
import type { TerrainData } from "../terrain/terrain-data.ts";

/**
 * Terrain chunks with two colour levels (terrain-mesher.ts, meshTerrainLevels).
 * Both levels have the same geometry, so switching never pops the silhouette:
 *
 * - near chunks retain fine contact shading, wall strata and path detail while a
 *   1/4 m tile covers FINE_TILE_PX pixels; farther chunks draw the coarse level;
 * - the coarse mesh is always the shadow caster: it lives on SHADOW_LAYER,
 *   which the key light's shadow camera renders and the view camera does not,
 *   and joins layer 0 when it is also the visible level.
 */

export const SHADOW_LAYER = 1;
const FINE_TILE_PX = 1.5;

export interface TerrainLod {
  group: Group;
  update(camera: Camera, viewportHeightPx: number): void;
  stats(): { chunks: number; fine: number; triangles: number };
}

interface Chunk {
  box: Box3;
  fine: Mesh;
  coarse: Mesh;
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
  const chunks: Chunk[] = [];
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

  const frustum = new Frustum();
  const vp = new Matrix4();
  const camPos = new Vector3();
  const lastKey: number[] = [];
  let fineCount = 0;
  let triangles = 0;
  const tile = t.cellSizeMeters / TILES_PER_CELL;

  return {
    group,
    update(camera, viewportHeightPx) {
      camera.updateMatrixWorld();
      const key = [...camera.matrixWorld.elements, ...camera.projectionMatrix.elements, viewportHeightPx];
      if (key.length === lastKey.length && key.every((v, i) => Math.abs(v - lastKey[i]!) < 1e-4)) return;
      lastKey.splice(0, lastKey.length, ...key);
      vp.multiplyMatrices(camera.projectionMatrix, camera.matrixWorldInverse);
      frustum.setFromProjectionMatrix(vp);
      camPos.setFromMatrixPosition(camera.matrixWorld);
      const persp = (camera as PerspectiveCamera).isPerspectiveCamera ? (camera as PerspectiveCamera) : undefined;
      const k = persp ? viewportHeightPx / (2 * Math.tan((persp.fov * Math.PI) / 360)) : 0;
      const o = camera as OrthographicCamera;
      const orthoPpm = persp ? 0 : viewportHeightPx / ((o.top - o.bottom) / o.zoom);
      fineCount = 0;
      triangles = 0;
      for (const c of chunks) {
        const ppm = persp ? k / Math.max(0.1, c.box.distanceToPoint(camPos)) : orthoPpm;
        const fine = tile * ppm >= FINE_TILE_PX && frustum.intersectsBox(c.box);
        c.fine.visible = fine;
        if (fine) c.coarse.layers.disable(0);
        else c.coarse.layers.enable(0);
        if (fine) fineCount++;
        if (frustum.intersectsBox(c.box)) triangles += ((fine ? c.fine : c.coarse).geometry.index!.count / 3) | 0;
      }
    },
    stats: () => ({ chunks: chunks.length, fine: fineCount, triangles }),
  };
}
