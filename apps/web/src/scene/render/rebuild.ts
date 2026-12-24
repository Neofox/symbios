import { BoxGeometry, DynamicDrawUsage, Group, InstancedMesh, MathUtils, Object3D, type Vector3 } from "three";
import type { Brought } from "../restoring.ts";
import { chance } from "../typing.ts";
import { painted, voxelMaterial } from "./materials.ts";

/**
 * The moment in which an old thing got something back. A few blocks hop to its foot, and a little dust goes
 * up. When a whole stage is done, blocks jump up all round it and dust hides it from the ground to the top,
 * while its new model takes the place of the old one (entities.ts). All of it is a pure function of the world's
 * time, so it stands still with it. Cosmetic only: what was brought, and what it became, is the world's.
 */

/** Seconds that such a moment lasts. */
export const MOMENT = 2.6;
/** Milliseconds of the world after which the new model stands there: the dust is thick then. */
export const VEILED_MILLIS = 450;
const BLOCKS = 22, PUFFS = 60;
/** Blocks and puffs when something was only brought. */
const FEW_BLOCKS = 5, FEW_PUFFS = 8;
const TAU = Math.PI * 2;

/** Where a thing stands: the middle of its foot, half its width and its height, in metres. */
export interface Stand {
  readonly at: Vector3;
  readonly half: number;
  readonly high: number;
}

function cubes(name: string, hex: string, count: number): InstancedMesh {
  const mesh = new InstancedMesh(painted(new BoxGeometry(1, 1, 1), hex), voxelMaterial({ fx: false }), count);
  mesh.name = name;
  mesh.instanceMatrix.setUsage(DynamicDrawUsage);
  // They move, and are few.
  mesh.frustumCulled = false;
  mesh.castShadow = false;
  mesh.count = 0;
  return mesh;
}

export class Rebuild {
  readonly group = new Group();
  readonly #blocks = cubes("rebuild_blocks", "#b9b2a4", BLOCKS);
  readonly #dust = cubes("rebuild_dust", "#d9d2c3", PUFFS);
  readonly #pose = new Object3D();
  /** Without it the blocks stay where they are, and only the dust is seen. */
  readonly #hops: boolean;

  constructor(hops = true) {
    this.#hops = hops;
    this.group.name = "rebuild";
    this.group.add(this.#blocks, this.#dust);
    this.group.visible = false;
  }

  /** Call it every frame, with what was brought a moment ago and where each thing stands. */
  update(brought: readonly Brought[], standOf: (entityId: string) => Stand | undefined): void {
    // One at a time: the last that is a whole stage, or else the last.
    const now = brought.findLast((b) => b.done && b.age < MOMENT) ?? brought.findLast((b) => b.age < MOMENT);
    const stand = now && standOf(now.entityId);
    this.group.visible = stand !== undefined;
    if (!now || !stand) return;
    this.#hop(now, stand);
    this.#puff(now, stand);
  }

  #hop({ done, age, key }: Brought, { at, half }: Stand): void {
    const o = this.#pose, n = done ? BLOCKS : FEW_BLOCKS, seed = key.length;
    this.#blocks.count = this.#hops ? n : 0;
    for (let i = 0; i < this.#blocks.count; i++) {
      const wait = 0.5 * chance(i, seed + 1), t = MathUtils.clamp((age - wait) / (0.75 + 0.35 * chance(i, seed + 2)), 0, 1);
      const way = ((i + 0.6 * chance(i, seed + 3)) / n) * TAU, out = half * (1.75 - 0.65 * t), up = (done ? 1.5 : 0.9) + 0.9 * chance(i, seed + 4);
      const side = 0.17 + 0.1 * chance(i, seed + 5);
      o.position.set(at.x + Math.sin(way) * out, at.y + side / 2 + 4 * up * t * (1 - t), at.z + Math.cos(way) * out);
      o.rotation.set(t * Math.PI, way, 0);
      // It comes out of the ground and goes into the wall.
      o.scale.setScalar(side * MathUtils.smoothstep(t, 0, 0.12) * (1 - MathUtils.smoothstep(t, 0.86, 1)) || 1e-4);
      o.updateMatrix();
      this.#blocks.setMatrixAt(i, o.matrix);
    }
    this.#blocks.instanceMatrix.needsUpdate = true;
  }

  #puff({ done, age, key }: Brought, { at, half, high }: Stand): void {
    const o = this.#pose, n = done ? PUFFS : FEW_PUFFS, seed = key.length + 50;
    this.#dust.count = n;
    for (let i = 0; i < n; i++) {
      const up = done ? chance(i, seed + 1) ** 1.4 : 0.05 * chance(i, seed + 1), wait = done ? 0.35 * up : 0.35 * chance(i, seed + 2);
      const t = MathUtils.clamp((age - wait) / (1.3 + 0.8 * chance(i, seed + 3)), 0, 1), way = chance(i, seed + 4) * TAU;
      const out = half * (0.85 + (done ? 0.75 : 0.5) * Math.sqrt(t));
      o.position.set(at.x + Math.sin(way) * out, at.y + 0.2 + up * high + (0.35 + 0.8 * chance(i, seed + 5)) * t, at.z + Math.cos(way) * out);
      o.rotation.set(0.3 * t, way + t, 0);
      o.scale.setScalar((done ? 0.78 : 0.28) * (0.6 + 0.6 * chance(i, seed + 6)) * MathUtils.smoothstep(t, 0, 0.14) * (1 - t) ** 0.7 || 1e-4);
      o.updateMatrix();
      this.#dust.setMatrixAt(i, o.matrix);
    }
    this.#dust.instanceMatrix.needsUpdate = true;
  }

  dispose(): void {
    for (const mesh of [this.#blocks, this.#dust]) {
      mesh.geometry.dispose();
      mesh.dispose();
    }
  }
}
