import { BoxGeometry, DynamicDrawUsage, Group, InstancedMesh, type Material, Mesh, MeshBasicMaterial, Object3D } from "three";
import { painted, voxelMaterial } from "./materials.ts";

/**
 * A fire that burns: the tongues of its flames flicker, its light with them, sparks fly up, and a little
 * smoke goes away over it. Everything is a pure function of the world's time, so it stands still with it.
 * It lives in the part of the model that is only seen while the fire burns. In a stove, whose model has a
 * `pipe`, the flames stay behind the door: no sparks, and a thin wisp over the pipe that is soon gone.
 */

const TONGUE = /^tongue_\d+$/;
const PUFFS = 7, SPARKS = 9;
const PUFF_SECONDS = 3.6, SPARK_SECONDS = 1.3;
/** Where the smoke leaves the flames, how much higher it gets, how far it spreads and how large its puffs are, in metres. */
const OPEN = { from: 0.85, rises: 1.7, wide: 0.12, drifts: 0.45, puff: 0.07 };
/** The same over a stove's pipe. It must not fill the room that the stove warms. */
const PIPED = { from: 0, rises: 0.42, wide: 0.03, drifts: 0.07, puff: 0.03 };
const TAU = Math.PI * 2;
/** Flames are as bright at noon as at night. No other light falls on them. */
const flames = new MeshBasicMaterial({ name: "flames", vertexColors: true });

/** A number from 0 to 1 that belongs to these two, and always the same one. */
function chance(a: number, b: number): number {
  const s = Math.sin(a * 127.1 + b * 311.7) * 43758.5453;
  return s - Math.floor(s);
}

/** An uneven flicker from -1 to 1. */
const flicker = (seconds: number, way: number) => 0.5 * Math.sin(seconds * 9.1 + way * 2.4) + 0.3 * Math.sin(seconds * 15.7 + way * 4.1) + 0.2 * Math.sin(seconds * 23.3 + way * 1.3);

function cubes(name: string, hex: string, count: number, material: Material): InstancedMesh {
  const mesh = new InstancedMesh(painted(new BoxGeometry(1, 1, 1), hex), material, count);
  mesh.name = name;
  mesh.instanceMatrix.setUsage(DynamicDrawUsage);
  // They move, and are few.
  mesh.frustumCulled = false;
  return mesh;
}

export class Fire {
  /** How bright the light is now, around 1. */
  glow = 1;
  /** It burns behind a door. */
  readonly closed: boolean;
  readonly #burning: Object3D;
  readonly #tongues: Object3D[];
  readonly #air = new Group();
  readonly #smoke = cubes("smoke", "#d8d4cc", PUFFS, voxelMaterial({ fx: false }));
  readonly #sparks = cubes("sparks", "#ffc46a", SPARKS, flames);
  readonly #pose = new Object3D();

  /** The fire of a model that has flames, or nothing. */
  static of(model: Object3D): Fire | undefined {
    const burning = model.getObjectByName("working");
    const tongues = burning?.children.filter((o) => TONGUE.test(o.name)) ?? [];
    return burning && tongues.length ? new Fire(burning, tongues, burning.getObjectByName("pipe")) : undefined;
  }

  private constructor(burning: Object3D, tongues: Object3D[], pipe: Object3D | undefined) {
    this.closed = pipe !== undefined;
    this.#burning = burning;
    this.#tongues = tongues;
    for (const t of tongues) t.traverse((o) => {
      if (!(o instanceof Mesh)) return;
      o.material = flames;
      // They throw no shadow, in the sun or in their own light.
      o.castShadow = o.receiveShadow = false;
    });
    this.#air.add(this.#smoke);
    if (!pipe) this.#air.add(this.#sparks);
    (pipe ?? burning).add(this.#air);
  }

  update(simMillis: number): void {
    if (!this.#burning.visible) return;
    const s = simMillis / 1000, o = this.#pose;
    this.glow = 1 + 0.1 * flicker(s * 0.8, 0);
    this.#tongues.forEach((t, i) => {
      const f = flicker(s, i + 1);
      t.scale.set(1 - 0.08 * f, 0.92 + 0.24 * f, 1 - 0.08 * f);
      t.rotation.set(0.09 * flicker(s * 0.7, i + 7), 0, 0.09 * flicker(s * 0.7, i + 13));
    });
    const { from, rises, wide: spreads, drifts, puff } = this.closed ? PIPED : OPEN;
    for (let i = 0; i < PUFFS; i++) {
      const at = s / PUFF_SECONDS + i / PUFFS, round = Math.floor(at), t = at - round, way = chance(i, round) * TAU;
      // It goes up in a loose line, the more to one side the higher it is.
      o.position.set(Math.sin(way) * spreads * (0.4 + t) + drifts * t * t, from + rises * t, Math.cos(way) * spreads * (0.4 + t) + drifts * 0.55 * t * t);
      o.rotation.set(0, way + t, 0);
      o.scale.setScalar(puff * (1 + 1.15 * chance(i + 40, round)) * Math.sin(Math.PI * t) ** 0.7 || 1e-4);
      o.updateMatrix();
      this.#smoke.setMatrixAt(i, o.matrix);
    }
    this.#smoke.instanceMatrix.needsUpdate = true;
    if (this.closed) return;
    for (let i = 0; i < SPARKS; i++) {
      const at = s / SPARK_SECONDS + i * 0.618, round = Math.floor(at), t = at - round, way = chance(i + 80, round) * TAU;
      const wide = 0.08 + 0.3 * t * chance(i + 120, round);
      o.position.set(Math.sin(way + 2 * t) * wide, 0.45 + (0.9 + 0.7 * chance(i + 160, round)) * t, Math.cos(way + 2 * t) * wide);
      o.rotation.set(0, way, 0);
      // Now and then one is missing.
      o.scale.setScalar(chance(i + 200, round) < 0.35 ? 1e-4 : 0.034 * (1 - t) + 1e-4);
      o.updateMatrix();
      this.#sparks.setMatrixAt(i, o.matrix);
    }
    this.#sparks.instanceMatrix.needsUpdate = true;
  }

  dispose(): void {
    for (const mesh of [this.#smoke, this.#sparks]) {
      mesh.geometry.dispose();
      mesh.dispose();
    }
  }
}
