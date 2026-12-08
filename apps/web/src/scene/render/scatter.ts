import type { BlockVolumeSpec, Construction } from "@symbios/contracts";
import { Box3, type Camera, Frustum, Group, InstancedMesh, Matrix4, type OrthographicCamera, type PerspectiveCamera, Quaternion, Vector3 } from "three";
import { hash3, valueNoise2 } from "../voxel/grid.ts";
import { cellHeight, cellSurface, heightAt, type RampDir, type TerrainData } from "../terrain/terrain-data.ts";
import { TILES_PER_CELL } from "../terrain/terrain-mesher.ts";
import type { AssetLibrary, AssetPiece } from "./assets.ts";

/**
 * Seeded cosmetic scatter (grass tufts, flowers, pebbles, shells). It never
 * affects simulation and is a pure function of TerrainData.scatterSeed, so the
 * same island always looks the same. Instances snap to the 1/4 m tile grid and
 * turn only by quarter turns, so the voxel grid stays consistent (no scaling).
 *
 * On a 256 m island most of it is sub-pixel most of the time, so it lives in
 * 16 m chunks generated on first sight and drawn only where a voxel still
 * covers about half a pixel and the chunk is in view.
 */

interface Rule {
  assetId: string;
  surfaces: string[];
  /** Probability per tile inside dense patches. */
  density: number;
  /** Noise threshold: lower means wider patches. */
  patch: number;
  seed: number;
}

const RULES: Rule[] = [
  { assetId: "deco.tuft", surfaces: ["grass", "meadow", "forest", "autumn", "marsh"], density: 0.018, patch: 0.5, seed: 1 },
  { assetId: "deco.tuft_tall", surfaces: ["meadow", "grass", "dune", "marsh"], density: 0.012, patch: 0.62, seed: 2 },
  { assetId: "deco.flower_yellow", surfaces: ["meadow", "grass"], density: 0.022, patch: 0.74, seed: 3 },
  { assetId: "deco.flower_white", surfaces: ["grass", "meadow", "autumn"], density: 0.015, patch: 0.75, seed: 4 },
  { assetId: "deco.flower_pink", surfaces: ["meadow"], density: 0.035, patch: 0.68, seed: 5 },
  { assetId: "deco.flower_blue", surfaces: ["grass", "forest"], density: 0.014, patch: 0.78, seed: 6 },
  { assetId: "deco.pebble", surfaces: ["stone", "path", "sand", "rock", "clay"], density: 0.035, patch: 0.5, seed: 7 },
  { assetId: "deco.shell", surfaces: ["sand"], density: 0.01, patch: 0.4, seed: 8 },
  { assetId: "deco.mushroom", surfaces: ["grass", "forest", "autumn"], density: 0.02, patch: 0.8, seed: 9 },
  { assetId: "deco.fern", surfaces: ["forest", "glade"], density: 0.025, patch: 0.58, seed: 10 },
  { assetId: "deco.glowcap", surfaces: ["glade"], density: 0.06, patch: 0.45, seed: 11 },
  { assetId: "deco.reeds", surfaces: ["marsh"], density: 0.09, patch: 0.45, seed: 12 },
];

const VOXEL = 1 / 16;
const CHUNK = 16;
/** Chunks are drawn while one voxel at their nearest point covers this many pixels. */
const MIN_VOXEL_PX = 0.5;
/** New chunks generated per frame at most (spreads the cost when the view jumps). */
const BUILD_PER_FRAME = 10;

export interface Scatter {
  group: Group;
  update(camera: Camera, viewportHeightPx: number): void;
  hideCells(cells: Set<number>): void;
  stats(): { chunksBuilt: number; chunksVisible: number; instances: number };
}

interface Layer {
  rule: Rule;
  pieces: AssetPiece[];
  meshes: InstancedMesh[];
}

interface Chunk {
  box: Box3;
  /** Per layer: placement matrices (16 floats each) and cell ids. */
  layers: { matrices: Float32Array; cells: Int32Array }[];
}

export function scatterColumn(volume: BlockVolumeSpec, x: number, z: number): number {
  const bx = Math.floor((x - volume.origin.x) / volume.blockMeters);
  const bz = Math.floor((z - volume.origin.z) / volume.blockMeters);
  return bz * volume.size.x + bx;
}

export function addConstructionColumns(cells: Set<number>, c: Pick<Construction, "anchor" | "rotation" | "footprint">, volume: BlockVolumeSpec): void {
  const odd = c.rotation % 2 === 1;
  const width = odd ? c.footprint.depth : c.footprint.width;
  const depth = odd ? c.footprint.width : c.footprint.depth;
  for (let z = c.anchor.z; z < c.anchor.z + depth; z++)
    for (let x = c.anchor.x; x < c.anchor.x + width; x++) cells.add(z * volume.size.x + x);
}

export async function buildScatter(t: TerrainData, lib: AssetLibrary, ramps: Map<number, RampDir>, volume: BlockVolumeSpec): Promise<Scatter> {
  const group = new Group();
  group.name = "scatter";
  const layers: Layer[] = [];
  for (const rule of RULES) {
    if (!lib.definition(rule.assetId)) continue;
    const tpl = await lib.get(rule.assetId);
    if (tpl.placeholder) continue;
    layers.push({ rule, pieces: tpl.levels.get(1) ?? [], meshes: [] });
  }
  const tile = t.cellSizeMeters / TILES_PER_CELL;
  const tilesPerChunk = CHUNK * TILES_PER_CELL;
  const cw = Math.ceil(t.gridWidth / CHUNK);
  const cd = Math.ceil(t.gridDepth / CHUNK);
  const chunks = new Map<number, Chunk>();
  const hidden = new Set<number>();

  // Chunk bounds from the terrain heights (cheap, computed up front for culling).
  const boxes: Box3[] = [];
  for (let cz = 0; cz < cd; cz++)
    for (let cx = 0; cx < cw; cx++) {
      let lo = Infinity;
      let hi = -Infinity;
      for (let z = cz * CHUNK; z < Math.min(t.gridDepth, cz * CHUNK + CHUNK); z++)
        for (let x = cx * CHUNK; x < Math.min(t.gridWidth, cx * CHUNK + CHUNK); x++) {
          const h = cellHeight(t, x, z) * t.heightStepMeters;
          lo = Math.min(lo, h);
          hi = Math.max(hi, h);
        }
      const x0 = t.origin.x + cx * CHUNK * t.cellSizeMeters;
      const z0 = t.origin.z + cz * CHUNK * t.cellSizeMeters;
      boxes.push(new Box3(new Vector3(x0, lo, z0), new Vector3(x0 + CHUNK * t.cellSizeMeters, hi + 0.6, z0 + CHUNK * t.cellSizeMeters)));
    }

  const q = new Quaternion();
  const up = new Vector3(0, 1, 0);
  const one = new Vector3(1, 1, 1);
  const m = new Matrix4();
  function build(cx: number, cz: number): Chunk {
    const taken = new Uint8Array(tilesPerChunk * tilesPerChunk);
    const out: Chunk = { box: boxes[cz * cw + cx]!, layers: [] };
    for (const layer of layers) {
      const rule = layer.rule;
      const mats: number[] = [];
      const cells: number[] = [];
      for (let lz = 0; lz < tilesPerChunk; lz++)
        for (let lx = 0; lx < tilesPerChunk; lx++) {
          const tx = cx * tilesPerChunk + lx;
          const tz = cz * tilesPerChunk + lz;
          const gx = Math.floor(tx / TILES_PER_CELL);
          const gz = Math.floor(tz / TILES_PER_CELL);
          if (gx >= t.gridWidth || gz >= t.gridDepth || taken[lz * tilesPerChunk + lx]) continue;
          const surface = cellSurface(t, gx, gz);
          if (!rule.surfaces.includes(surface)) continue;
          if (ramps.has(gz * t.gridWidth + gx)) continue;
          const patch = valueNoise2(tx / 10, tz / 10, t.scatterSeed + rule.seed * 31);
          if (patch < rule.patch) continue;
          // Open turf has occasional tufts; flowers cluster on the meadow and forest floor.
          const density = surface === "grass" ? rule.density * 0.28 : rule.density;
          if (hash3(tx, rule.seed, tz, t.scatterSeed) > density * (0.5 + patch)) continue;
          const x = t.origin.x + (tx + 0.5) * tile;
          const z = t.origin.z + (tz + 0.5) * tile;
          const y = heightAt(t, x, z, ramps);
          if (y < t.seaLevelMeters + 0.05) continue;
          taken[lz * tilesPerChunk + lx] = 1;
          q.setFromAxisAngle(up, (Math.floor(hash3(tx, 9, tz, rule.seed) * 4) * Math.PI) / 2);
          m.compose(new Vector3(x, y, z), q, one);
          mats.push(...m.elements);
          cells.push(scatterColumn(volume, x, z));
        }
      out.layers.push({ matrices: new Float32Array(mats), cells: new Int32Array(cells) });
    }
    return out;
  }

  const ensureCapacity = (layer: Layer, n: number) => {
    if (layer.meshes.length && layer.meshes[0]!.instanceMatrix.count >= n) return;
    const cap = Math.max(1024, 2 ** Math.ceil(Math.log2(n)));
    for (const old of layer.meshes) {
      old.removeFromParent();
      old.dispose();
    }
    layer.meshes = layer.pieces.map((p) => {
      const inst = new InstancedMesh(p.geometry, p.material, cap);
      inst.name = `scatter_${layer.rule.assetId}`;
      inst.castShadow = false;
      inst.receiveShadow = true;
      inst.frustumCulled = false;
      inst.count = 0;
      group.add(inst);
      return inst;
    });
  };

  const frustum = new Frustum();
  const vp = new Matrix4();
  const camPos = new Vector3();
  const base = new Matrix4();
  const tmp = new Matrix4();
  const lastKey: number[] = [];
  let dirty = true;
  let visible: number[] = [];
  let instances = 0;

  return {
    group,
    update(camera, viewportHeightPx) {
      camera.updateMatrixWorld();
      const key = [...camera.matrixWorld.elements, ...camera.projectionMatrix.elements, viewportHeightPx];
      const moved = !(key.length === lastKey.length && key.every((v, i) => Math.abs(v - lastKey[i]!) < 1e-4));
      if (!moved && !dirty) return;
      lastKey.splice(0, lastKey.length, ...key);
      dirty = false;

      vp.multiplyMatrices(camera.projectionMatrix, camera.matrixWorldInverse);
      frustum.setFromProjectionMatrix(vp);
      camPos.setFromMatrixPosition(camera.matrixWorld);
      const persp = (camera as PerspectiveCamera).isPerspectiveCamera ? (camera as PerspectiveCamera) : undefined;
      const k = persp ? viewportHeightPx / (2 * Math.tan((persp.fov * Math.PI) / 360)) : 0;
      const o = camera as OrthographicCamera;
      const orthoPpm = persp ? 0 : viewportHeightPx / ((o.top - o.bottom) / o.zoom);

      visible = [];
      let built = 0;
      for (let i = 0; i < boxes.length; i++) {
        const box = boxes[i]!;
        const ppm = persp ? k / Math.max(0.1, box.distanceToPoint(camPos)) : orthoPpm;
        if (VOXEL * ppm < MIN_VOXEL_PX || !frustum.intersectsBox(box)) continue;
        if (!chunks.has(i)) {
          if (built >= BUILD_PER_FRAME) {
            dirty = true; // finish next frame
            continue;
          }
          chunks.set(i, build(i % cw, Math.floor(i / cw)));
          built++;
        }
        visible.push(i);
      }
      instances = 0;
      layers.forEach((layer, li) => {
        let n = 0;
        for (const i of visible) n += chunks.get(i)!.layers[li]!.cells.length;
        ensureCapacity(layer, n);
        let c = 0;
        for (const i of visible) {
          const l = chunks.get(i)!.layers[li]!;
          for (let j = 0; j < l.cells.length; j++) {
            if (hidden.has(l.cells[j]!)) continue;
            base.fromArray(l.matrices, j * 16);
            layer.meshes.forEach((mesh, pi) => {
              tmp.multiplyMatrices(base, layer.pieces[pi]!.matrix);
              tmp.toArray(mesh.instanceMatrix.array, c * 16);
            });
            c++;
          }
        }
        for (const mesh of layer.meshes) {
          mesh.count = c;
          mesh.visible = c > 0;
          mesh.instanceMatrix.needsUpdate = true;
        }
        instances += c;
      });
    },
    hideCells(cells) {
      hidden.clear();
      for (const c of cells) hidden.add(c);
      dirty = true;
    },
    stats: () => ({ chunksBuilt: chunks.size, chunksVisible: visible.length, instances }),
  };
}
