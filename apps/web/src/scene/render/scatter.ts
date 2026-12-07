import { Group, InstancedMesh, Matrix4, type Mesh, Quaternion, Vector3 } from "three";
import { hash3, valueNoise2 } from "../voxel/grid.ts";
import { cellSurface, heightAt, type RampDir, type TerrainData } from "../terrain/terrain-data.ts";
import { TILES_PER_CELL } from "../terrain/terrain-mesher.ts";
import type { AssetLibrary } from "./assets.ts";

/**
 * Seeded cosmetic scatter (grass tufts, flowers, pebbles, shells). It never
 * affects simulation and is regenerated from TerrainData.scatterSeed, so the
 * same island always looks the same. Instanced: one draw call per asset mesh.
 * Instances snap to the 1/4 m tile grid and turn only by quarter turns, so the
 * voxel grid stays consistent (no scaling).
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
  { assetId: "deco.tuft", surfaces: ["grass", "meadow"], density: 0.085, patch: 0.5, seed: 1 },
  { assetId: "deco.tuft_tall", surfaces: ["meadow", "grass"], density: 0.05, patch: 0.62, seed: 2 },
  { assetId: "deco.flower_yellow", surfaces: ["meadow", "grass"], density: 0.07, patch: 0.74, seed: 3 },
  { assetId: "deco.flower_white", surfaces: ["grass", "meadow"], density: 0.05, patch: 0.75, seed: 4 },
  { assetId: "deco.flower_pink", surfaces: ["meadow"], density: 0.09, patch: 0.68, seed: 5 },
  { assetId: "deco.flower_blue", surfaces: ["grass"], density: 0.05, patch: 0.78, seed: 6 },
  { assetId: "deco.pebble", surfaces: ["stone", "path", "sand"], density: 0.035, patch: 0.5, seed: 7 },
  { assetId: "deco.shell", surfaces: ["sand"], density: 0.01, patch: 0.4, seed: 8 },
  { assetId: "deco.mushroom", surfaces: ["grass"], density: 0.02, patch: 0.8, seed: 9 },
];

export interface Scatter extends Group {
  hideCells?(cells: Set<number>): void;
}

export async function buildScatter(t: TerrainData, lib: AssetLibrary, ramps: Map<number, RampDir>): Promise<Scatter> {
  const group: Scatter = new Group();
  group.name = "scatter";
  const tw = t.gridWidth * TILES_PER_CELL;
  const td = t.gridDepth * TILES_PER_CELL;
  const tile = t.cellSizeMeters / TILES_PER_CELL;
  const taken = new Uint8Array(tw * td);
  const all: { mesh: InstancedMesh; cells: Int32Array; matrices: Float32Array }[] = [];
  for (const rule of RULES) {
    if (!lib.definition(rule.assetId)) continue;
    const tpl = await lib.get(rule.assetId);
    if (tpl.placeholder) continue;
    const placements: { x: number; y: number; z: number; rot: number; cell: number }[] = [];
    for (let tz = 0; tz < td; tz++)
      for (let tx = 0; tx < tw; tx++) {
        const cx = Math.floor(tx / TILES_PER_CELL);
        const cz = Math.floor(tz / TILES_PER_CELL);
        if (taken[tz * tw + tx]) continue;
        if (!rule.surfaces.includes(cellSurface(t, cx, cz))) continue;
        if (ramps.has(cz * t.gridWidth + cx)) continue;
        const patch = valueNoise2(tx / 10, tz / 10, t.scatterSeed + rule.seed * 31);
        if (patch < rule.patch) continue;
        if (hash3(tx, rule.seed, tz, t.scatterSeed) > rule.density * (0.5 + patch)) continue;
        const x = t.origin.x + (tx + 0.5) * tile;
        const z = t.origin.z + (tz + 0.5) * tile;
        const y = heightAt(t, x, z, ramps);
        if (y < t.seaLevelMeters + 0.05) continue;
        taken[tz * tw + tx] = 1;
        placements.push({ x, y, z, rot: Math.floor(hash3(tx, 9, tz, rule.seed) * 4), cell: cz * t.gridWidth + cx });
      }
    if (!placements.length) continue;
    tpl.scene.updateMatrixWorld(true);
    tpl.scene.traverse((o) => {
      if (!(o as Mesh).isMesh) return;
      const src = o as Mesh;
      const local = src.matrixWorld.clone();
      const inst = new InstancedMesh(src.geometry, src.material, placements.length);
      inst.name = `scatter_${rule.assetId}`;
      inst.castShadow = false;
      inst.receiveShadow = true;
      const m = new Matrix4();
      const q = new Quaternion();
      const up = new Vector3(0, 1, 0);
      const one = new Vector3(1, 1, 1);
      const cells = new Int32Array(placements.length);
      placements.forEach((p, i) => {
        q.setFromAxisAngle(up, (p.rot * Math.PI) / 2);
        m.compose(new Vector3(p.x, p.y, p.z), q, one).multiply(local);
        inst.setMatrixAt(i, m);
        cells[i] = p.cell;
      });
      inst.instanceMatrix.needsUpdate = true;
      inst.computeBoundingSphere();
      group.add(inst);
      all.push({ mesh: inst, cells, matrices: new Float32Array(inst.instanceMatrix.array) });
    });
  }
  const zero = new Matrix4().makeScale(0, 0, 0);
  group.hideCells = (cells) => {
    for (const a of all) {
      let changed = false;
      const m = new Matrix4();
      for (let i = 0; i < a.cells.length; i++) {
        if (cells.has(a.cells[i]!)) a.mesh.setMatrixAt(i, zero);
        else a.mesh.setMatrixAt(i, m.fromArray(a.matrices, i * 16));
        changed = true;
      }
      if (changed) a.mesh.instanceMatrix.needsUpdate = true;
    }
  };
  return group;
}
