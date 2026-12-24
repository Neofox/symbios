import type { AnimalDeed } from "@symbios/contracts";
import { BufferAttribute, BufferGeometry, Color, DynamicDrawUsage, InstancedMesh, MathUtils, MeshBasicMaterial, Object3D, Vector3 } from "three";
import type { Done } from "../deeds.ts";
import { VoxelGrid } from "../voxel/grid.ts";
import { meshVoxels } from "../voxel/mesher.ts";
import { buildPalette } from "../voxel/palette.ts";

/**
 * Small voxel hearts that rise from an animal that something good happened to, like the notes from a flute
 * (notes.ts): a few when it was stroked or brought back a stick, and a whole ring of them on the day on which
 * it grew closer. They are no part of the island, so its light does not touch them.
 */

const HEART = [".#.#.", "#####", "#####", ".###.", "..#.."] as const;
const VOXEL = 0.03;
/** At most this many are in the air. */
export const MOST = 24;
const LIFE = 1.9, RISE = 0.75;
/** A deed older than this, in seconds, is not shown any more. */
const FRESH = 0.6;
/** Seconds between two hearts of one deed. */
const APART = 0.17;
/** How many hearts a deed is worth. */
export const HEARTS: Partial<Record<AnimalDeed, number>> = { enjoyed: 4, fetched: 2, grew_closer: 9 };
const COLOURS = ["#e8707e", "#f29aa0", "#dd5a6c"].map((hex) => new Color(hex));
const WHITE = buildPalette({ paletteId: "palette.heart", version: 1, colors: [{ name: "heart", hex: "#ffffff" }] });

function heartGeometry(): BufferGeometry {
  const grid = new VoxelGrid(5, 5, 1);
  HEART.forEach((row, y) => [...row].forEach((c, x) => c === "#" && grid.set(x, 4 - y, 0, 1)));
  const { positions, colors, indices } = meshVoxels(grid, WHITE, { voxelSize: VOXEL, pivotVoxel: [2.5, 2.5, 0.5] });
  return new BufferGeometry().setAttribute("position", new BufferAttribute(positions, 3)).setAttribute("color", new BufferAttribute(colors, 3)).setIndex(new BufferAttribute(indices, 1));
}

interface Flying {
  readonly x: number;
  readonly y: number;
  readonly z: number;
  /** Less than nothing until its turn comes. */
  age: number;
  /** Which way it drifts and sways, and how far out. */
  readonly way: number;
  readonly wide: number;
  readonly size: number;
  readonly colour: Color;
}

export class Hearts {
  readonly mesh: InstancedMesh;
  readonly #flying: Flying[] = [];
  readonly #seen = new Set<string>();
  readonly #pose = new Object3D();
  readonly #from = new Vector3();
  /** Without it a heart appears over the animal and fades there. */
  readonly #drifts: boolean;
  #count = 0;

  constructor(drifts = true) {
    this.#drifts = drifts;
    this.mesh = new InstancedMesh(heartGeometry(), new MeshBasicMaterial({ vertexColors: true, fog: false }), MOST);
    this.mesh.name = "hearts";
    this.mesh.instanceMatrix.setUsage(DynamicDrawUsage);
    this.mesh.setColorAt(0, COLOURS[0]!);
    this.mesh.count = 0;
    this.mesh.visible = false;
    // They move, and are few.
    this.mesh.frustumCulled = false;
  }

  /** How many are in the air, or about to be. */
  get size(): number {
    return this.#flying.length;
  }

  /** Lets hearts go for each good deed that is new. `over` is the place above an animal's head. */
  follow(done: readonly Done[], over: (animalId: string, out: Vector3) => Vector3 | undefined): void {
    for (const { key, deed, animalId, age } of done) {
      const n = HEARTS[deed];
      if (!n || age >= FRESH || this.#seen.has(key)) continue;
      const from = over(animalId, this.#from);
      if (!from) continue;
      this.#seen.add(key);
      // Only the newest are ever asked for again.
      if (this.#seen.size > 64) this.#seen.delete(this.#seen.values().next().value!);
      const all = deed === "grew_closer";
      for (let i = 0; i < n; i++) {
        if (this.#flying.length === MOST) this.#flying.shift();
        this.#flying.push({ x: from.x, y: from.y, z: from.z, age: -i * (all ? 0.05 : APART), way: this.#count++ * 2.4, wide: all ? 0.6 : 0.24, size: all ? 1.15 : i % 2 ? 0.8 : 1, colour: COLOURS[i % COLOURS.length]! });
      }
    }
  }

  /** Moves them on, turned to the camera. */
  update(dt: number, yaw: number): void {
    const o = this.#pose, { mesh } = this;
    for (const f of this.#flying) f.age += dt;
    for (let i = this.#flying.length - 1; i >= 0; i--) if (this.#flying[i]!.age >= LIFE) this.#flying.splice(i, 1);
    let n = 0;
    for (const f of this.#flying) {
      if (f.age < 0) continue;
      const t = f.age / LIFE, drift = this.#drifts ? 1 : 0;
      const out = f.wide * MathUtils.smoothstep(t, 0, 0.6) * (drift || 0.6), sway = Math.sin(f.age * 3 + f.way) * 0.05 * drift;
      o.position.set(f.x + Math.sin(f.way) * out + Math.cos(yaw) * sway, f.y + (drift ? RISE * t * (1.3 - 0.3 * t) : 0.3), f.z + Math.cos(f.way) * out - Math.sin(yaw) * sway);
      o.rotation.set(0, yaw, Math.sin(f.age * 2.4 + f.way) * 0.16 * drift, "YXZ");
      // It comes with a little beat.
      o.scale.setScalar(f.size * (MathUtils.smoothstep(f.age, 0, 0.16) + 0.25 * Math.sin(Math.PI * MathUtils.clamp(f.age / 0.32, 0, 1))) * (1 - MathUtils.smoothstep(t, 0.7, 1)) || 1e-4);
      o.updateMatrix();
      mesh.setMatrixAt(n, o.matrix);
      mesh.setColorAt(n++, f.colour);
    }
    mesh.count = n;
    mesh.visible = n > 0;
    if (!n) return;
    mesh.instanceMatrix.needsUpdate = true;
    mesh.instanceColor!.needsUpdate = true;
  }

  dispose(): void {
    this.mesh.geometry.dispose();
    (this.mesh.material as MeshBasicMaterial).dispose();
    this.mesh.dispose();
  }
}
