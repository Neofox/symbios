import { AdditiveBlending, BufferAttribute, BufferGeometry, DynamicDrawUsage, Mesh, ShaderMaterial } from "three";
import { hash3 } from "../voxel/grid.ts";
import { type Meteor, MOST_METEORS, type Strike } from "./sky-events.ts";

/**
 * The thin bright things of the sky: a bolt of lightning, which stands in the world, and falling stars,
 * which are as far off as the other stars. Both are strips that always turn their flat side to the eye,
 * with a bright thread in a softer glow. Each mesh is made when there is a storm or a night for it, and given back after.
 */

const VERTEX = /* glsl */ `
// Four corners for each piece. 'position' is the end that a corner stands at, 'other' the other one.
attribute vec3 other;
// Across: -1 or 1. Along: 0 at the first end and 1 at the second. How bright, and how wide.
attribute vec4 strip;
uniform float uWide;
uniform float uSky;
uniform float uAspect;
// One pixel, in halves of the picture's height.
uniform float uPixel;
// Where a pixel is in widths: across, and along from the first end; and how long the piece is.
varying vec3 vPlace;
varying float vBright;
varying float vHeight;
#include <common>
#include <logdepthbuf_pars_vertex>
vec4 seen(vec3 at) {
  // Something in the sky has a direction and no place.
  return projectionMatrix * (uSky > 0.5 ? vec4(mat3(viewMatrix) * at, 1.0) : viewMatrix * vec4(at, 1.0));
}
void main() {
  vec4 a = seen(position), b = seen(other);
  float end = strip.y < 0.5 ? -1.0 : 1.0;
  vec2 way = (b.xy / b.w - a.xy / a.w) * vec2(uAspect, 1.0) * -end;
  float far = length(way);
  vec2 along = far > 1e-6 ? way / far : vec2(0.0, 1.0);
  // From afar it stays a line that one can see.
  float wide = max(uWide * strip.w * projectionMatrix[1][1] / a.w, uPixel * 6.0);
  vec2 aside = (vec2(-along.y, along.x) * strip.x + along * end) * wide;
  // What is behind the eye is not drawn.
  gl_Position = a.w <= 0.0 || b.w <= 0.0 ? vec4(2.0, 2.0, 2.0, 1.0) : vec4(a.xy + aside / vec2(uAspect, 1.0) * a.w, uSky > 0.5 ? a.w * 0.99999 : a.z, a.w);
  // It lies before what is as near as its glow is wide, or the ground would cut the glow off.
  if (uSky < 0.5 && gl_Position.w > 0.0) {
    vec4 nearer = seen(position + normalize(cameraPosition - position) * uWide * strip.w);
    gl_Position.z = nearer.z / nearer.w * a.w;
  }
  vPlace = vec3(strip.x, strip.y * far / wide + end, far / wide);
  vBright = strip.z;
  vHeight = position.y;
  #include <logdepthbuf_vertex>
}`;

const FRAGMENT = /* glsl */ `
uniform vec3 uThread;
uniform vec3 uGlow;
uniform float uBright;
uniform float uTaper;
uniform vec2 uFades;
varying vec3 vPlace;
varying float vBright;
varying float vHeight;
#include <common>
#include <logdepthbuf_pars_fragment>
void main() {
  #include <logdepthbuf_fragment>
  // How far from the thread, in widths: its ends are round, so that pieces join.
  float away = length(vec2(vPlace.x, vPlace.y - clamp(vPlace.y, 0.0, vPlace.z)));
  if (away >= 1.0) discard;
  // A piece without a length is only a glow.
  float thread = vPlace.z > 0.02 ? smoothstep(0.24, 0.1, away) : 0.0, halo = pow(1.0 - away, vPlace.z > 0.02 ? 2.5 : 3.5);
  // A bolt comes out of the clouds, so its upper end is lost in them.
  float cloud = uFades.y > uFades.x ? 1.0 - smoothstep(uFades.x, uFades.y, vHeight) : 1.0;
  gl_FragColor = vec4((uThread * thread + uGlow * halo) * uBright * pow(max(vBright, 0.0), uTaper) * cloud, 1.0);
  #include <colorspace_fragment>
}`;

/** The size of the drawing in pixels. */
export interface Picture {
  readonly width: number;
  readonly height: number;
}

/** A row of such strips in one draw call. */
class Strips {
  readonly mesh: Mesh<BufferGeometry, ShaderMaterial>;
  readonly #from: BufferAttribute;
  readonly #to: BufferAttribute;
  readonly #strip: BufferAttribute;
  #n = 0;

  constructor(name: string, most: number, sky: boolean) {
    const row = (of: number) => {
      const a = new BufferAttribute(new Float32Array(most * 4 * of), of);
      a.setUsage(DynamicDrawUsage);
      return a;
    };
    const g = new BufferGeometry();
    g.setAttribute("position", (this.#from = row(3)));
    g.setAttribute("other", (this.#to = row(3)));
    g.setAttribute("strip", (this.#strip = row(4)));
    g.setIndex(Array.from({ length: most }, (_, i) => [0, 1, 2, 2, 1, 3].map((k) => i * 4 + k)).flat());
    this.mesh = new Mesh(g, new ShaderMaterial({
      name, vertexShader: VERTEX, fragmentShader: FRAGMENT, transparent: true, depthWrite: false, side: 2, blending: AdditiveBlending,
      uniforms: { uWide: { value: 1 }, uSky: { value: sky ? 1 : 0 }, uAspect: { value: 1 }, uPixel: { value: 1e-3 }, uBright: { value: 0 }, uTaper: { value: 1 }, uThread: { value: [1, 1, 1] }, uGlow: { value: [1, 1, 1] }, uFades: { value: [0, 0] } },
    }));
    this.mesh.name = name;
    this.mesh.frustumCulled = false;
    this.mesh.visible = false;
  }

  begin(): void {
    this.#n = 0;
  }

  /** One piece from `a` to `b`, with the brightness and the width of each end. */
  add(a: readonly number[], b: readonly number[], bright: readonly [number, number], wide: readonly [number, number]): void {
    const at = this.#n++ * 4;
    for (let k = 0; k < 4; k++) {
      const second = k > 1, here = second ? b : a, there = second ? a : b, end = second ? 1 : 0;
      this.#from.setXYZ(at + k, here[0]!, here[1]!, here[2]!);
      this.#to.setXYZ(at + k, there[0]!, there[1]!, there[2]!);
      this.#strip.setXYZW(at + k, k % 2 ? 1 : -1, end, bright[end], wide[end]);
    }
  }

  end(): void {
    this.mesh.geometry.setDrawRange(0, this.#n * 6);
    for (const a of [this.#from, this.#to, this.#strip]) a.needsUpdate = true;
  }

  light(bright: number, { width, height }: Picture): void {
    const u = this.mesh.material.uniforms;
    u.uBright!.value = bright;
    u.uAspect!.value = width / height;
    u.uPixel!.value = 2 / height;
  }

  dispose(): void {
    this.mesh.removeFromParent();
    this.mesh.geometry.dispose();
    this.mesh.material.dispose();
  }
}

/** How high the clouds hang that a bolt comes from, in metres, and how far down they hide it. */
const CLOUDS = 190, HIDDEN = 70;
/** The straight pieces of a bolt, and the most that its branches have. */
const PIECES = 22, BRANCHES = 5, TWIGS = 6;

export type Point = readonly [number, number, number];

/** The way of a bolt from the clouds down to the sea at `sea`, and its branches. The same strike is always the same bolt. */
export function boltPath({ key, x, z }: Pick<Strike, "key" | "x" | "z">, sea: number): { trunk: Point[]; branches: Point[][] } {
  const roll = (i: number, of: number) => hash3(key, i, of, 43) - 0.5;
  // It leans, and wanders less and less before it strikes where it should.
  const leanX = roll(0, 9) * 110, leanZ = roll(1, 9) * 110;
  let wx = 0, wz = 0;
  const trunk = Array.from({ length: PIECES + 1 }, (_, i): Point => {
    const t = i / PIECES, up = 1 - t;
    wx = wx * 0.82 + roll(i, 1) * 17;
    wz = wz * 0.82 + roll(i, 2) * 17;
    const loose = Math.min(1, up * 5);
    return [x + leanX * up + wx * loose, sea + (CLOUDS - sea) * up ** 0.92, z + leanZ * up + wz * loose];
  });
  const branches: Point[][] = [];
  for (let b = 0; b < BRANCHES; b++) {
    const from = 4 + Math.floor((hash3(key, b, 3, 43) * (PIECES - 10))), start = trunk[from]!;
    const wayX = roll(b, 4) * 2, wayZ = roll(b, 5) * 2, long = 3 + Math.floor(hash3(key, b, 6, 43) * (TWIGS - 2.01));
    const twig: Point[] = [start];
    for (let k = 1; k <= long; k++) {
      const [px, py, pz] = twig[k - 1]!;
      twig.push([px + wayX * 9 + roll(b * 9 + k, 7) * 9, py - 5.5 - 3 * hash3(key, b * 9 + k, 10, 43), pz + wayZ * 9 + roll(b * 9 + k, 8) * 9]);
    }
    branches.push(twig);
  }
  return { trunk, branches };
}

/** A bolt over the sea. */
export class Bolt {
  #strips: Strips | undefined;
  #key: number | undefined;

  /** Makes its mesh, if there is none, before the first strike wants it. */
  make(): Mesh | undefined {
    if (this.#strips) return undefined;
    this.#strips = new Strips("lightning", PIECES + BRANCHES * TWIGS + 1, false);
    const { mesh } = this.#strips, u = mesh.material.uniforms;
    // Over the water, which leaves no trace in the depth.
    mesh.renderOrder = 3;
    u.uWide!.value = 3;
    u.uThread!.value = [1, 0.97, 1];
    u.uGlow!.value = [0.16, 0.17, 0.42];
    u.uFades!.value = [CLOUDS - HIDDEN, CLOUDS];
    return mesh;
  }

  /** Draws the bolt of a strike, `bright` from 0 to 1, or nothing. */
  update(strike: Strike | undefined, bright: number, sea: number, picture: Picture): void {
    const strips = this.#strips;
    if (!strips) return;
    if (!strike || bright <= 0) {
      strips.mesh.visible = false;
      return;
    }
    if (this.#key !== strike.key) {
      this.#key = strike.key;
      const { trunk, branches } = boltPath(strike, sea);
      strips.begin();
      trunk.slice(1).forEach((p, i) => strips.add(trunk[i]!, p, [1, 1], [1, 1]));
      for (const twig of branches) twig.slice(1).forEach((p, i) => {
        const left = (k: number) => 1 - k / (twig.length - 1);
        strips.add(twig[i]!, p, [0.7 * left(i), 0.7 * left(i + 1)], [0.4 + 0.3 * left(i), 0.4 + 0.3 * left(i + 1)]);
      });
      // Its light on the water where it strikes.
      const foot = trunk[PIECES]!;
      strips.add(foot, [foot[0], foot[1] + 0.1, foot[2]], [1.6, 1.6], [7, 7]);
      strips.end();
    }
    strips.mesh.visible = true;
    strips.light(bright, picture);
  }

  dispose(): void {
    this.#strips?.dispose();
    this.#strips = undefined;
  }
}

/** How quickly a falling star's trail fades behind it. */
const TAPER = 1.6;

/** The falling stars. */
export class FallingStars {
  #strips: Strips | undefined;

  /** Makes their mesh, if there is none, before the first one falls. */
  make(): Mesh | undefined {
    if (this.#strips) return undefined;
    this.#strips = new Strips("falling stars", MOST_METEORS, true);
    const { mesh } = this.#strips, u = mesh.material.uniforms;
    // Before the water, which covers the sky under the horizon.
    mesh.renderOrder = -0.5;
    u.uThread!.value = [1, 1, 1];
    u.uGlow!.value = [0.1, 0.17, 0.3];
    // Of a direction one long.
    u.uWide!.value = 0.0062;
    u.uTaper!.value = TAPER;
    return mesh;
  }

  update(meteors: readonly Meteor[], simMillis: number, strength: number, picture: Picture): void {
    const strips = this.#strips;
    if (!strips) return;
    if (!meteors.length || strength <= 0) {
      strips.mesh.visible = false;
      return;
    }
    strips.begin();
    for (const m of meteors) {
      const age = simMillis - m.at, head = Math.min(1, age / m.lasts), after = Math.max(0, age - m.lasts) / m.trail;
      // It lights up, burns brightest near its end and goes out, and its trail fades from behind.
      const burns = Math.min(1, head * 6) * (0.45 + 0.55 * head), left = (1 - after) ** 2;
      const tail = Math.max(0, head - 0.75) + 0.6 * after * (1 - Math.max(0, head - 0.75));
      const at = (t: number) => m.from.map((v, k) => v + (m.to[k]! - v) * t);
      strips.add(at(tail), at(head), [0, (m.bright * burns * left) ** (1 / TAPER)], [0.25, 0.55 + 0.6 * m.bright]);
    }
    strips.end();
    strips.mesh.visible = true;
    strips.light(strength, picture);
  }

  dispose(): void {
    this.#strips?.dispose();
    this.#strips = undefined;
  }
}
