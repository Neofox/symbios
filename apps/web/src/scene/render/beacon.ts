import { AdditiveBlending, BufferAttribute, BufferGeometry, DoubleSide, Group, MathUtils, Mesh, PlaneGeometry, ShaderMaterial, Vector3, Vector4 } from "three";
import { wrapAngle } from "../stream/interpolation.ts";

/**
 * The light of a lighthouse that somebody built up again: a warm lamp over the tower and two soft beams,
 * one opposite the other, that turn slowly over the sea and the island from dusk to dawn. The world only
 * says that the tower stands. Where a beam is follows from the world's time, so everybody sees the same.
 *
 * - **In the air** a beam is a flat strip that turns its broad side to the eye. Hills hide it.
 * - **On the ground** it adds to the key light of what it passes over (materials.ts), in the same shadows. So
 *   it never gets under a roof or into a cave, and costs no light and no shadow map of its own. A tower that
 *   is not finished, and every day, cost a pixel one comparison.
 * - **The lamp** is a glow that one still sees from above the whole island. It flashes when a beam looks the
 *   viewer in the eye.
 */

/** Milliseconds of the world for one whole turn. Any place sees a beam twice in it. */
export const TURN_MILLIS = 12_000;
/** How far a beam reaches, how wide it leaves the lamp, how much wider it gets with each metre, and how far it sinks, in metres. */
const REACH = 165, NARROW = 0.55, SPREADS = 0.05, SINKS = 0.045;
/** The sines of the sun's height at which the lamp begins to burn, and from which on it burns whole. */
const DUSK = 0.04, DARK = -0.08;
/** What the hardest rain leaves of it. */
const IN_RAIN = 0.42;
/** Shares a second with which it comes on, once the tower is finished in the middle of a night. */
const COMES = 0.7;
/** How quickly a beam comes back to where the world's time has it, in shares a second. */
const TRUES = 2;
const PIECES = 14;
const TAU = Math.PI * 2;

/** How bright it burns at a height of the sun (a sine) and in so much rain (0 to 1). By day it is out. */
export function burning(sunElevation: number, rain: number): number {
  return (1 - MathUtils.smoothstep(sunElevation, DARK, DUSK)) * (1 - (1 - IN_RAIN) * MathUtils.clamp(rain, 0, 1));
}

/** Which way the first beam looks at a moment of the world, in radians from +x toward +z. The other one looks the other way. */
export const bearingAt = (simMillis: number): number => (MathUtils.euclideanModulo(simMillis, TURN_MILLIS) / TURN_MILLIS) * TAU;

/** What every lit material and exposed water know of it. */
export const beaconUniforms = {
  /** The lamp's x and z, and the unit vector along the beams. */
  uBeacon: { value: new Vector4(0, 0, 1, 0) },
  /** The light that it adds in the middle of a beam. Red is 0 when it is out. */
  uBeaconLight: { value: new Vector3() },
};

const f = (v: number) => v.toFixed(4);

/** `beaconOn(xz)`: the light of the beams and of the lamp at a place. Ask only while `uBeaconLight.r` is more than 0. */
export const BEACON_PARS = /* glsl */ `
uniform vec4 uBeacon;
uniform vec3 uBeaconLight;
vec3 beaconOn(vec2 xz) {
  vec2 way = xz - uBeacon.xy;
  float far = length(way);
  if (far > ${f(REACH)}) return vec3(0.0);
  float aside = dot(way, vec2(-uBeacon.w, uBeacon.z)) / (${f(NARROW)} + ${f(SPREADS)} * far) * 0.8;
  float beam = exp(-aside * aside) * smoothstep(3.0, 16.0, far) * smoothstep(${f(REACH)}, ${f(REACH * 0.12)}, far);
  return uBeaconLight * (beam + 0.55 * exp(-far * far / 90.0));
}`;

/** Along the beam from 0 to 1, across it from -1 to 1, and which of the two beams it is: 1 or -1. */
function strips(): BufferGeometry {
  const at: number[] = [], index: number[] = [];
  for (const beam of [1, -1]) {
    const first = at.length / 3;
    for (let i = 0; i <= PIECES; i++) for (const side of [-1, 1]) at.push((i / PIECES) ** 1.5, side, beam);
    for (let i = 0; i < PIECES; i++) {
      const k = first + 2 * i;
      index.push(k, k + 1, k + 2, k + 2, k + 1, k + 3);
    }
  }
  return new BufferGeometry().setAttribute("position", new BufferAttribute(Float32Array.from(at), 3)).setIndex(index);
}

const TO_EYE = /* glsl */ `
// The map's rays are parallel.
vec3 toEye(vec3 at) { return isOrthographic ? vec3(viewMatrix[0][2], viewMatrix[1][2], viewMatrix[2][2]) * 300.0 : cameraPosition - at; }`;

const BEAM_VERTEX = /* glsl */ `
uniform vec3 uLamp;
uniform vec4 uBeacon;
varying vec2 vAcross;
varying float vAlong;
varying float vNear;
#include <common>
#include <logdepthbuf_pars_vertex>
${TO_EYE}
void main() {
  vec3 way = normalize(vec3(uBeacon.z * position.z, -${f(SINKS)}, uBeacon.w * position.z));
  float far = position.x * ${f(REACH)}, wide = 2.0 * (${f(NARROW)} + ${f(SPREADS)} * far);
  vec3 at = uLamp + way * far, eye = toEye(at);
  // Its broad side to the eye.
  vec3 aside = cross(way, normalize(eye));
  float turned = length(aside);
  at += aside / max(turned, 1e-3) * position.y * wide;
  // The width goes along, so that a strip that gets wider has no seam between its triangles.
  vAcross = vec2(position.y * wide, wide);
  vAlong = position.x;
  // Whoever stands in it sees no strip, and whoever looks into it sees the lamp.
  vNear = smoothstep(4.0, 22.0, length(eye)) * smoothstep(0.03, 0.2, turned);
  gl_Position = projectionMatrix * viewMatrix * vec4(at, 1.0);
  #include <logdepthbuf_vertex>
}`;

const BEAM_FRAGMENT = /* glsl */ `
uniform vec3 uColor;
uniform float uBright;
varying vec2 vAcross;
varying float vAlong;
varying float vNear;
#include <common>
#include <logdepthbuf_pars_fragment>
void main() {
  #include <logdepthbuf_fragment>
  float across = vAcross.x / vAcross.y;
  float soft = (exp(-5.0 * across * across) - 0.0067) * (0.65 + 0.35 * exp(-40.0 * across * across));
  float left = 1.0 - vAlong;
  gl_FragColor = vec4(uColor * uBright * vNear * soft * left * sqrt(left) * (0.45 + 0.55 * exp(-6.0 * vAlong)), 1.0);
}`;

const GLOW_VERTEX = /* glsl */ `
uniform vec3 uLamp;
uniform vec4 uBeacon;
uniform float uPixel;
varying vec2 vAt;
varying float vFlash;
// The share of it that is the flame itself.
varying float vCore;
#include <common>
#include <logdepthbuf_pars_vertex>
${TO_EYE}
void main() {
  vec3 eye = toEye(uLamp), look = normalize(eye);
  // A beam that looks at the eye.
  float level = length(look.xz);
  vFlash = level > 1e-3 ? pow(abs(dot(look.xz / level, uBeacon.zw)), 90.0) * level : 0.0;
  // Before the lantern and its roof, which are around it.
  vec4 at = viewMatrix * vec4(uLamp + look * min(2.4, 0.5 * length(eye)), 1.0);
  float pixel = uPixel * (isOrthographic ? 1.0 : -at.z) / projectionMatrix[1][1];
  // From afar it stays a light that one can see.
  float wide = max(3.2 + 2.2 * vFlash, pixel * (17.0 + 12.0 * vFlash));
  at.xy += position.xy * wide;
  vCore = max(0.42 + 0.5 * vFlash, pixel * 4.5) / wide;
  vAt = position.xy;
  gl_Position = projectionMatrix * at;
  #include <logdepthbuf_vertex>
}`;

const GLOW_FRAGMENT = /* glsl */ `
uniform vec3 uColor;
uniform float uBright;
varying vec2 vAt;
varying float vFlash;
varying float vCore;
#include <common>
#include <logdepthbuf_pars_fragment>
void main() {
  #include <logdepthbuf_fragment>
  float away = length(vAt);
  if (away >= 1.0) discard;
  float halo = pow(1.0 - away, 3.0), core = smoothstep(vCore, 0.2 * vCore, away);
  gl_FragColor = vec4((uColor * halo * (0.5 + 0.6 * vFlash) + vec3(0.85, 0.78, 0.6) * core) * uBright, 1.0);
}`;

const WARM = [1, 0.8, 0.5] as const;
/** The same on the ground, where the moon's blue light is under it. */
const ON_GROUND = [1, 0.74, 0.44] as const;
/** How bright the air in a beam is at the lamp, as seen on the screen, and how much light falls on the ground. */
const IN_AIR = 0.5, GROUND = 2.3;

export interface Beacon {
  /** Where its lamp is, in metres. */
  readonly at: Vector3;
}

export class BeaconLight {
  readonly group = new Group();
  readonly #turns: boolean;
  #level = 0;
  #bearing = 0;
  #known = false;
  readonly #shared = { uLamp: { value: new Vector3() }, uBeacon: beaconUniforms.uBeacon, uColor: { value: new Vector3(...WARM) }, uPixel: { value: 1e-3 } };
  readonly #beams = this.#mesh("beacon_beams", strips(), BEAM_VERTEX, BEAM_FRAGMENT);
  readonly #glow = this.#mesh("beacon_glow", new PlaneGeometry(2, 2), GLOW_VERTEX, GLOW_FRAGMENT);

  /** For somebody whose system asks for less motion its beams stand still. */
  constructor(turns = true) {
    this.#turns = turns;
    this.group.name = "beacon";
    this.group.visible = false;
    this.group.add(this.#beams, this.#glow);
  }

  #mesh(name: string, geometry: BufferGeometry, vertexShader: string, fragmentShader: string): Mesh<BufferGeometry, ShaderMaterial> {
    const mesh = new Mesh(geometry, new ShaderMaterial({
      name, vertexShader, fragmentShader, transparent: true, depthWrite: false, side: DoubleSide, blending: AdditiveBlending, uniforms: { ...this.#shared, uBright: { value: 0 } },
    }));
    mesh.name = name;
    // Its corners are where the shader puts them.
    mesh.frustumCulled = false;
    // After the water, over which it lies.
    mesh.renderOrder = 5;
    return mesh;
  }

  /** How bright it is now, from 0 to 1. */
  get level(): number {
    return this.#level;
  }

  /** Which way the first beam looks now, in radians from +x toward +z. */
  get bearing(): number {
    return this.#bearing;
  }

  /**
   * Call it every frame. `beacon` is the one that is finished, if any, `simMillis` the world's time, `jumped` that it did
   * not run there, and `height` the picture's in device pixels.
   */
  update(beacon: Beacon | undefined, { simMillis, seconds, jumped, sunElevation, rain, height }: { simMillis: number; seconds: number; jumped: boolean; sunElevation: number; rain: number; height: number }): void {
    const want = beacon ? burning(sunElevation, rain) : 0, atOnce = jumped || !this.#known;
    this.#known = true;
    // It follows dusk and dawn as they are, and a tower that was just finished comes on slowly.
    const step = COMES * seconds;
    this.#level = atOnce ? want : MathUtils.clamp(want, this.#level - step, this.#level + step);
    const goal = this.#turns ? bearingAt(simMillis) : 0.6;
    if (this.#turns && !atOnce) {
      this.#bearing += (seconds * 1000 * TAU) / TURN_MILLIS;
      const off = wrapAngle(goal - this.#bearing);
      // The world's time comes in small steps, and a long beam would show each of them.
      this.#bearing += Math.abs(off) > 0.6 ? off : off * (1 - Math.exp(-TRUES * seconds));
      this.#bearing = MathUtils.euclideanModulo(this.#bearing, TAU);
    } else this.#bearing = goal;
    this.group.visible = this.#level > 0.002;
    if (!this.group.visible) return void beaconUniforms.uBeaconLight.value.set(0, 0, 0);
    if (beacon) this.#shared.uLamp.value.copy(beacon.at);
    const { x, z } = this.#shared.uLamp.value;
    beaconUniforms.uBeacon.value.set(x, z, Math.cos(this.#bearing), Math.sin(this.#bearing));
    beaconUniforms.uBeaconLight.value.set(...ON_GROUND).multiplyScalar(GROUND * this.#level);
    this.#shared.uPixel.value = 2 / height;
    this.#beams.material.uniforms.uBright!.value = IN_AIR * this.#level;
    this.#glow.material.uniforms.uBright!.value = Math.sqrt(this.#level);
  }

  dispose(): void {
    beaconUniforms.uBeaconLight.value.set(0, 0, 0);
    for (const mesh of [this.#beams, this.#glow]) {
      mesh.geometry.dispose();
      mesh.material.dispose();
    }
  }
}
