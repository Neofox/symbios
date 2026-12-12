import type { BlockVolumeSpec, Construction } from "@symbios/contracts";
import { Box3, type Camera, Frustum, Group, InstancedMesh, Matrix4, type OrthographicCamera, type PerspectiveCamera, Quaternion, Vector3 } from "three";
import type { Ground } from "../blocks/ground.ts";
import { hash3, valueNoise2 } from "../voxel/grid.ts";
import type { AssetLibrary, AssetPiece } from "./assets.ts";

/**
 * Seeded cosmetic scatter (grass tufts, flowers, pebbles, shells). It never
 * affects simulation and is a pure function of the verified block world: the
 * exported scatterSeed and the exposed, dry block tops (Ground.exterior), so the
 * same island always looks the same. Instances snap to a half-block tile grid
 * and turn only by quarter turns, so the voxel grid stays consistent (no scaling).
 * Nothing grows under water, on a wet block, on a covered block or on a block a
 * construction stands on.
 *
 * On a 256 m island most of it is sub-pixel most of the time, so it lives in
 * 16 m chunks generated on first sight and drawn only where a voxel still
 * covers about half a pixel and the chunk is in view.
 */

interface Rule {
  assetId: string;
  /** Block material slugs of the top block. */
  surfaces: string[];
  /** Probability per tile inside dense patches. */
  density: number;
  /** Noise threshold: lower means wider patches. */
  patch: number;
  seed: number;
}

const RULES: Rule[] = [
  { assetId: "deco.tuft", surfaces: ["grass", "meadow_grass", "forest_floor", "autumn_floor", "marsh"], density: 0.018, patch: 0.5, seed: 1 },
  { assetId: "deco.tuft_tall", surfaces: ["meadow_grass", "grass", "dune_sand", "marsh"], density: 0.012, patch: 0.62, seed: 2 },
  { assetId: "deco.flower_yellow", surfaces: ["meadow_grass", "grass"], density: 0.022, patch: 0.74, seed: 3 },
  { assetId: "deco.flower_white", surfaces: ["grass", "meadow_grass", "autumn_floor"], density: 0.015, patch: 0.75, seed: 4 },
  { assetId: "deco.flower_pink", surfaces: ["meadow_grass"], density: 0.035, patch: 0.68, seed: 5 },
  { assetId: "deco.flower_blue", surfaces: ["grass", "forest_floor"], density: 0.014, patch: 0.78, seed: 6 },
  { assetId: "deco.pebble", surfaces: ["stone", "path", "sand", "rock", "clay"], density: 0.035, patch: 0.5, seed: 7 },
  { assetId: "deco.shell", surfaces: ["sand"], density: 0.01, patch: 0.4, seed: 8 },
  { assetId: "deco.mushroom", surfaces: ["grass", "forest_floor", "autumn_floor"], density: 0.02, patch: 0.8, seed: 9 },
  { assetId: "deco.fern", surfaces: ["forest_floor", "glade_moss"], density: 0.025, patch: 0.58, seed: 10 },
  { assetId: "deco.glowcap", surfaces: ["glade_moss"], density: 0.06, patch: 0.45, seed: 11 },
  { assetId: "deco.reeds", surfaces: ["marsh"], density: 0.09, patch: 0.45, seed: 12 },
];

const VOXEL = 1 / 16;
/** Scatter chunk side in metres. */
const CHUNK = 16;
/** Scatter tiles per block side (1/4 m tiles on 0.5 m blocks, the heightfield's old grid). */
const TILES_PER_BLOCK = 2;
/** Chunks are drawn while one voxel at their nearest point covers this many pixels. */
const MIN_VOXEL_PX = 0.5;
/** New chunks generated per frame at most (spreads the cost when the view jumps). */
const BUILD_PER_FRAME = 10;

export interface Scatter {
  group: Group;
  update(camera: Camera, viewportHeightPx: number): void;
  hideCells(cells: Set<number>): void;
  /**
   * Follows a verified update: regenerates the scatter chunks over `changedChunks` (block chunk
   * indices), or all of them when it is undefined. The volume must not change.
   */
  setGround(ground: Ground, changedChunks?: readonly number[], changedPlants?: readonly string[]): void;
  stats(): { chunksBuilt: number; chunksVisible: number; instances: number };
  /** Removes the scatter and frees its instance buffers. */
  dispose(): void;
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

export async function buildScatter(initial: Ground, lib: AssetLibrary): Promise<Scatter> {
  let ground = initial;
  const volume = ground.store.volume;
  const group = new Group();
  group.name = "scatter";
  const layers: Layer[] = [];
  for (const rule of RULES) {
    if (!lib.definition(rule.assetId)) continue;
    const tpl = await lib.get(rule.assetId);
    if (tpl.placeholder) continue;
    layers.push({ rule, pieces: tpl.levels.get(1) ?? [], meshes: [] });
  }
  const bm = volume.blockMeters;
  const tile = bm / TILES_PER_BLOCK;
  const widthX = volume.size.x * bm;
  const widthZ = volume.size.z * bm;
  const tilesPerChunk = Math.round(CHUNK / tile);
  const cw = Math.ceil(widthX / CHUNK);
  const cd = Math.ceil(widthZ / CHUNK);
  const tilesX = volume.size.x * TILES_PER_BLOCK;
  const tilesZ = volume.size.z * TILES_PER_BLOCK;
  const chunks = new Map<number, Chunk>();
  const hidden = new Set<number>();

  /** The exterior top of the block column holding (x, z), inside the volume, or its floor. */
  const columnTop = (x: number, z: number): number => {
    const bx = Math.floor((x - volume.origin.x) / bm);
    const bz = Math.floor((z - volume.origin.z) / bm);
    const by = ground.exteriorColumns(bx >> 4, bz >> 4)[(bx & 15) + 16 * (bz & 15)]!;
    return by < 0 ? volume.origin.y : volume.origin.y + (by + 1) * bm;
  };
  /** Chunk bounds from the exterior block tops (computed up front for culling). */
  const boxOf = (cx: number, cz: number): Box3 => {
    let lo = Infinity;
    let hi = -Infinity;
    const x0 = volume.origin.x + cx * CHUNK;
    const z0 = volume.origin.z + cz * CHUNK;
    for (let z = z0 + bm / 2; z < Math.min(z0 + CHUNK, volume.origin.z + widthZ); z += bm)
      for (let x = x0 + bm / 2; x < Math.min(x0 + CHUNK, volume.origin.x + widthX); x += bm) {
        const h = columnTop(x, z);
        lo = Math.min(lo, h);
        hi = Math.max(hi, h);
      }
    return new Box3(new Vector3(x0, lo, z0), new Vector3(x0 + CHUNK, hi + 0.6, z0 + CHUNK));
  };
  const boxes: Box3[] = [];
  for (let cz = 0; cz < cd; cz++) for (let cx = 0; cx < cw; cx++) boxes.push(boxOf(cx, cz));

  const q = new Quaternion();
  const up = new Vector3(0, 1, 0);
  const one = new Vector3(1, 1, 1);
  const m = new Matrix4();
  function build(cx: number, cz: number): Chunk {
    const store = ground.store;
    const seed = store.scatterSeed;
    const slugs = store.materials;
    const mats: number[][] = layers.map(() => []);
    const cells: number[][] = layers.map(() => []);
    // Tile by tile, the layers in order: the first layer that places on a tile takes it. The
    // tile's exterior top is looked up once, not once per layer.
    for (let lz = 0; lz < tilesPerChunk; lz++)
      for (let lx = 0; lx < tilesPerChunk; lx++) {
        const tx = cx * tilesPerChunk + lx;
        const tz = cz * tilesPerChunk + lz;
        if (tx >= tilesX || tz >= tilesZ) continue;
        const x = volume.origin.x + (tx + 0.5) * tile;
        const z = volume.origin.z + (tz + 0.5) * tile;
        const top = ground.exterior(x, z);
        if (top === undefined || store.plantAt(top.block)) continue;
        const surface = slugs[top.material]!;
        let open: boolean | undefined;
        for (let li = 0; li < layers.length; li++) {
          const rule = layers[li]!.rule;
          if (!rule.surfaces.includes(surface)) continue;
          // Exposed to the air (not under water) and dry.
          if (open === undefined) {
            const above = { x: top.block.x, y: top.block.y + 1, z: top.block.z };
            open = !((above.y < volume.size.y && store.materialAt(above) !== 0) || store.wetAt(top.block));
          }
          if (!open) break;
          const patch = valueNoise2(tx / 10, tz / 10, seed + rule.seed * 31);
          if (patch < rule.patch) continue;
          // Open turf has occasional tufts; flowers cluster on the meadow and forest floor.
          const density = surface === "grass" ? rule.density * 0.28 : rule.density;
          if (hash3(tx, rule.seed, tz, seed) > density * (0.5 + patch)) continue;
          q.setFromAxisAngle(up, (Math.floor(hash3(tx, 9, tz, rule.seed) * 4) * Math.PI) / 2);
          m.compose(new Vector3(x, top.topY, z), q, one);
          mats[li]!.push(...m.elements);
          cells[li]!.push(scatterColumn(volume, x, z));
          break; // taken
        }
      }
    return {
      box: boxes[cz * cw + cx]!,
      layers: layers.map((_, li) => ({ matrices: new Float32Array(mats[li]!), cells: new Int32Array(cells[li]!) })),
    };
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

  // The meshes exist before the first update, so their shader programs can be compiled ahead of
  // the frame that first draws them.
  for (const layer of layers) ensureCapacity(layer, 0);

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
    setGround(next, changedChunks, changedPlants = []) {
      const previous = ground.store;
      ground = next;
      const g = next.store.chunkGrid;
      const chunkMeters = next.store.volume.chunkSize * bm;
      const redo = new Set<number>();
      if (changedChunks === undefined) for (let i = 0; i < boxes.length; i++) redo.add(i);
      else
        for (const c of changedChunks) {
          // The block chunk's x/z extent, mapped onto the scatter chunks it overlaps.
          const bx = (c % g.x) * chunkMeters;
          const bz = (Math.floor(c / g.x) % g.z) * chunkMeters;
          for (let sz = Math.floor(bz / CHUNK); sz <= Math.floor((bz + chunkMeters - 1e-6) / CHUNK); sz++)
            for (let sx = Math.floor(bx / CHUNK); sx <= Math.floor((bx + chunkMeters - 1e-6) / CHUNK); sx++)
              if (sx < cw && sz < cd) redo.add(sz * cw + sx);
        }
      // A plant edit need not write a single terrain chunk. Regenerate only
      // on occupancy changes, checking exact XYZ at generation time.
      for (const id of changedPlants) {
        const a = previous.plant(id)?.support, b = next.store.plant(id)?.support;
        if (a && b && a.x === b.x && a.y === b.y && a.z === b.z) continue;
        for (const bed of [a, b]) if (bed) redo.add(Math.floor(bed.z * bm / CHUNK) * cw + Math.floor(bed.x * bm / CHUNK));
      }
      if (!redo.size) return;
      for (const i of redo) {
        boxes[i] = boxOf(i % cw, Math.floor(i / cw));
        chunks.delete(i);
      }
      dirty = true;
    },
    stats: () => ({ chunksBuilt: chunks.size, chunksVisible: visible.length, instances }),
    dispose() {
      group.removeFromParent();
      for (const layer of layers) for (const mesh of layer.meshes) mesh.dispose();
    },
  };
}
