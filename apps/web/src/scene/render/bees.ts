import type { Environment, EnvironmentVariable } from "@symbios/contracts";
import { BoxGeometry, Color, DynamicDrawUsage, InstancedMesh, MathUtils, Matrix4, MeshLambertMaterial, Sphere, Vector3 } from "three";
import type { PlacementPose } from "./props.ts";

export const HIVE = "prop.beehive_tree";

/** A visual cue, independent of the plant's stock. The comb may be empty while the bees are out. */
export function flyingWeather(env: Environment | undefined): boolean {
  if (!env || env.daylight < 0.2 || env.seasonalCondition === "freezing") return false;
  const fresh = (name: EnvironmentVariable) => env.variables.find(v => v.variable === name && v.freshness === "fresh")?.value;
  return (fresh("precipitation_rate") ?? 0) === 0 && (fresh("air_temperature") ?? 0) >= 8 && (fresh("wind_speed") ?? 0) < 11;
}

const COUNT = 4;
const STRIPE = 0x402717, AMBER = 0xffb422, WING = 0xfff9de;
const COLOURS = [AMBER, STRIPE, STRIPE, WING, WING];

/** One small draw per active hive. All poses are functions of the frame's simulation time,
 * so a paused recording holds the wings still and a seek returns the bees to the same places. */
export class HiveFlight {
  readonly mesh = new InstancedMesh(new BoxGeometry(), new MeshLambertMaterial(), COUNT * COLOURS.length);
  readonly #bee = new Matrix4();
  readonly #part = new Matrix4();
  readonly #scale = new Vector3();

  constructor(pose: PlacementPose) {
    const mesh = this.mesh;
    mesh.name = "hive flight";
    mesh.visible = false;
    mesh.instanceMatrix.setUsage(DynamicDrawUsage);
    const inks = COLOURS.map(hex => new Color(hex));
    for (let i = 0; i < mesh.count; i++) mesh.setColorAt(i, inks[i % inks.length]!);
    // The two dark voxels on the +Z side of the hive in beehiveTree (assets/source/lib/biomes.ts).
    mesh.rotation.y = pose.yaw ?? pose.rotation * Math.PI / 2;
    mesh.position.set(24 / 16, 36 / 16, 21 / 16).applyEuler(mesh.rotation).add(pose);
    mesh.boundingSphere = new Sphere(new Vector3(0, 0, 0.45), 1.8);
  }

  update(eye: Vector3, millis: number, env: Environment | undefined): void {
    const mesh = this.mesh;
    const size = 1 - MathUtils.smoothstep(eye.distanceTo(mesh.position), 14, 22);
    mesh.visible = size > 0 && flyingWeather(env);
    if (!mesh.visible) return;
    const t = millis / 1000;
    let slot = 0;
    const part = (x: number, y: number, z: number, w: number, h: number, d: number, tilt = 0) => {
      this.#part.makeRotationZ(tilt).scale(this.#scale.set(w, h, d)).setPosition(x, y, z);
      mesh.setMatrixAt(slot++, this.#part.premultiply(this.#bee));
    };
    for (let i = 0; i < COUNT; i++) {
      // Each forager comes to rest in the entrance between loops.
      const phase = t * (0.93 + i * 0.098) + i * 1.64;
      const out = 0.5 - Math.cos(phase) * 0.5;
      const arc = phase * 2 + i, side = i % 2 ? -1 : 1;
      const x = side * out * (0.64 + Math.sin(arc) * 0.41);
      const y = out * (Math.sin(phase * 3 + i) * 0.32 + Math.cos(phase * 7) * 0.07 - i * 0.13);
      const z = out * (0.74 + Math.cos(arc) * 0.33) - 0.04;
      const speed = Math.sin(phase) * 0.5;
      const dx = side * (speed * (0.64 + Math.sin(arc) * 0.41) + out * Math.cos(arc) * 0.82);
      const dz = speed * (0.74 + Math.cos(arc) * 0.33) - out * Math.sin(arc) * 0.66;
      this.#bee.makeRotationY(Math.atan2(dx, dz)).scale(this.#scale.setScalar(size)).setPosition(x, y, z);
      part(0, 0, 0, 0.07, 0.067, 0.113);
      part(0, 0, -0.018, 0.074, 0.07, 0.024);
      part(0, 0, 0.068, 0.063, 0.057, 0.037);
      const flap = Math.sin(t * 48 + i) * 0.67;
      for (const sign of [-1, 1]) part(0.043 * sign, 0.042 + 0.023 * flap, 0, 0.065, 0.012, 0.046, sign * flap);
    }
    mesh.instanceMatrix.needsUpdate = true;
  }

  dispose(): void {
    this.mesh.removeFromParent();
    this.mesh.dispose();
    this.mesh.geometry.dispose();
    this.mesh.material.dispose();
  }
}
