import { BoxGeometry, BufferAttribute, Color, DynamicDrawUsage, Euler, Group, InstancedMesh, Matrix4, MeshBasicMaterial, SRGBColorSpace } from "three";
import { CHUNK_SIZE, type Environment, type EnvironmentVariable } from "@symbios/contracts";
import type { Ground } from "../blocks/ground.ts";
import { hash3 } from "../voxel/grid.ts";
import type { CameraRig } from "./camera.ts";
import { DOWNWIND } from "./clouds.ts";
import type { LightingState, RGB } from "./daylight.ts";

/**
 * Rain and snow, drawn as little blocks that fall wherever the camera looks. The island has one weather,
 * so the measured `precipitation_rate`, `air_temperature` and `wind_speed` hold everywhere. Without a
 * fresh rate nothing falls. At or below 0 °C it snows, and a missing temperature reads as rain.
 *
 * - **Size.** What falls is made for a view of 2, 4, 8 … 512 metres: its box around the camera's target,
 *   the size and the speed of a drop. A view between two of them mixes both, so a drop is a few pixels
 *   wide on the creature and over the whole island, and none slides while the camera zooms or pans.
 * - **Landing.** Each drop falls on a slanted line, with the wind, onto the highest block of a column or
 *   the water over it. A roof or a cliff upwind catches it, so it is dry in a room and under an eave.
 *   A drop splashes where it lands, and a flake lies there for a moment.
 * - **Time.** Where a drop is depends on the clock that is passed in, the view, the wind and the ground.
 *   Only the change from one weather to the next is eased, over about two seconds.
 */

/** Celsius. */
const FREEZING = 0;
/** The hardest rain that the world has, in mm/h. More does not show. */
const HARDEST = 40;
/** How fast the weather shown follows the world's, per second. */
const WEATHER_RATE = 2.2;
/** The box around the target, in heights of the view. */
const WIDE = 2.6, HIGH = 0.75;
/** In shares of the way from the eye to the target: nearer than the first a drop grows no more on the screen, and nearer than the second it is gone. */
const NEAR = 0.7, GONE = 0.2;
/** A wide view is given more, by this share for each doubling, for each piece looks smaller there. */
const MORE = 0.13, MOST_MORE = 1 + 6 * MORE;
/** The greatest view, as a power of two, in which a splash is worth drawing. */
const SPLASH_UNTIL = 5;
const TAU = Math.PI * 2;

const clamp01 = (v: number) => Math.min(1, Math.max(0, v));

/** How much falls for a rate, 0 to 1. Drizzle shows, and a downpour is still a lot more. */
export const amountOf = (mmPerHour: number): number => clamp01(mmPerHour / HARDEST) ** 0.6;

/** What differs between a drop and a flake. `view` is the height of the view it is made for, in metres. */
interface Kind {
  readonly name: string;
  readonly seed: number;
  /** Pieces in the hardest weather, for a view of four metres. */
  readonly most: number;
  /** Metres per second. The far ones fall faster, or from high above they would seem to hang in the air. */
  speed(view: number): number;
  /** Metres aside for each metre down. */
  lean(wind: number): number;
  /** Seconds that it is seen where it landed. */
  rests(view: number): number;
  readonly day: RGB;
  readonly night: RGB;
  readonly opacity: number;
}

export const RAIN: Kind = {
  name: "rain", seed: 11, most: 4600,
  speed: (view) => 8 * (view / 4) ** 0.55,
  lean: (wind) => Math.min(0.6, 0.05 * wind),
  rests: (view) => (view <= 2 ** SPLASH_UNTIL ? 0.22 : 0),
  day: [0.8, 0.9, 1], night: [0.46, 0.57, 0.8], opacity: 0.46,
};

export const SNOW: Kind = {
  name: "snow", seed: 23, most: 5200,
  speed: (view) => 1.1 * (view / 4) ** 0.55,
  lean: (wind) => Math.min(1, 0.12 * wind),
  rests: () => 0.9,
  day: [1, 1, 1], night: [0.6, 0.68, 0.88], opacity: 0.95,
};

/** One box for every piece. It stands on its place, its top is bright and its sides are darker, so that a white one shows before snow. */
function block(): BoxGeometry {
  const g = new BoxGeometry(1, 1, 1);
  g.translate(0, 0.5, 0);
  // In the order of its faces: +x, -x, +y, -y, +z, -z.
  const shades: RGB[] = [[0.86, 0.91, 1], [0.86, 0.91, 1], [1, 1, 1], [0.5, 0.58, 0.72], [0.66, 0.74, 0.88], [0.66, 0.74, 0.88]];
  g.setAttribute("color", new BufferAttribute(Float32Array.from(shades.flatMap((c) => [...c, ...c, ...c, ...c])), 3));
  return g;
}

/** The ways a flake may be turned, each as the nine numbers of a rotation. */
const TURNS = 32;
const turns = ((): Float32Array => {
  const out = new Float32Array(TURNS * 9), m = new Matrix4(), e = new Euler();
  for (let i = 0; i < TURNS; i++) {
    m.makeRotationFromEuler(e.set(hash3(i, 0, 5) * TAU, hash3(i, 1, 5) * TAU, hash3(i, 2, 5) * TAU));
    for (let k = 0; k < 9; k++) out[i * 9 + k] = m.elements[k + Math.floor(k / 3)]!;
  }
  return out;
})();

/** The tops of the island, for anything that comes from the sky. */
class Roofs {
  ground: Ground | undefined;
  #sea = Infinity;

  /** Returns whether the ground is another one. */
  follow(ground: Ground): boolean {
    if (this.ground === ground) return false;
    this.ground = ground;
    const sea = ground.store.water.find((b) => b.kind === "sea");
    this.#sea = sea ? sea.levelMm / 1000 : Infinity;
    return true;
  }

  /** The top of the highest block in a column, in metres. Around the island it is the sea, and around a world without one nothing falls: Infinity. */
  top(x: number, z: number): number {
    const { origin, size, blockMeters } = this.ground!.store.volume;
    const bx = Math.floor((x - origin.x) / blockMeters), bz = Math.floor((z - origin.z) / blockMeters);
    if (bx < 0 || bz < 0 || bx >= size.x || bz >= size.z) return this.#sea;
    const by = this.ground!.exteriorColumns(bx >> 4, bz >> 4)[(bx & 15) + CHUNK_SIZE * (bz & 15)]!;
    return by < 0 ? this.#sea : origin.y + (by + 1) * blockMeters;
  }

  /** The same, or the water that stands on it. */
  surface(x: number, z: number): number {
    const top = this.top(x, z);
    const hit = this.ground!.exterior(x, z);
    if (!hit) return top;
    const { x: bx, y, z: bz } = hit.block;
    const water = this.ground!.waterAtCell({ x: bx, y: y + 1, z: bz });
    return water ? Math.max(top, water.levelMm / 1000) : top;
  }
}

/** An open house (cutaway.ts): nothing is to be seen that lands on its roof, which is not in the picture, or that falls in front of its room. */
export interface Shelter {
  covers(x: number, y: number, z: number): boolean;
  hides(x: number, y: number, z: number): boolean;
}

/** What each piece of one size is doing: its round of falling, its place in the pattern, and where it lands. */
class Pieces {
  /** The power of two of the view that they are made for. */
  level = NaN;
  readonly round: Float64Array;
  /** The place in the pattern, which repeats with the box. */
  readonly px: Float64Array;
  readonly pz: Float64Array;
  /** That place in the world, and the landing that was worked out for it. */
  readonly x: Float64Array;
  readonly z: Float64Array;
  readonly landX: Float64Array;
  readonly landY: Float64Array;
  readonly landZ: Float64Array;

  constructor(most: number) {
    const row = () => new Float64Array(most).fill(NaN);
    [this.round, this.px, this.pz, this.x, this.z, this.landX, this.landY, this.landZ] = [row(), row(), row(), row(), row(), row(), row(), row()];
  }
}

/** All the rain, or all the snow, in one draw call. */
class Falling {
  readonly mesh: InstancedMesh;
  /** How much of it is shown, on its way to what the world says. */
  shown = 0;
  readonly #kind: Kind;
  readonly #roofs: Roofs;
  /** The two sizes that a view mixes. */
  readonly #sizes: readonly [Pieces, Pieces];
  /** What a piece keeps: how fast it is among the others, when it sets out, and how big it is. */
  readonly #pace: Float32Array;
  readonly #start: Float32Array;
  readonly #big: Float32Array;
  readonly #sent = { start: 0, count: 0 };
  #caught = NaN;

  constructor(kind: Kind, geometry: BoxGeometry, roofs: Roofs) {
    this.#kind = kind;
    this.#roofs = roofs;
    const { seed } = kind, most = Math.ceil(kind.most * MOST_MORE);
    this.#sizes = [new Pieces(most), new Pieces(most)];
    const row = (of: number) => Float32Array.from({ length: most }, (_, i) => hash3(i, of, 0, seed));
    this.#pace = row(1).map((v) => 0.85 + 0.3 * v);
    this.#start = row(2);
    this.#big = row(3);
    const material = new MeshBasicMaterial({ name: kind.name, vertexColors: true, transparent: true, opacity: kind.opacity, depthWrite: false });
    // A splash is three pieces.
    this.mesh = new InstancedMesh(geometry, material, kind.most * 2);
    this.mesh.name = kind.name;
    this.mesh.instanceMatrix.setUsage(DynamicDrawUsage);
    // Always visible: with nothing in it there is no draw call, and its shader is ready before the first drop.
    this.mesh.count = 0;
    this.mesh.frustumCulled = false;
    // Over the water, which leaves no trace in the depth.
    this.mesh.renderOrder = 2;
  }

  /** Puts every piece where it is at `seconds`. `moved` says that the ground is another one than before. */
  update(seconds: number, rig: CameraRig, wind: number, moved: boolean, open?: Shelter): void {
    if (this.shown <= 0) {
      this.#caught = NaN;
      this.mesh.count = 0;
      return;
    }
    const kind = this.#kind, roofs = this.#roofs, snow = kind === SNOW;
    const m = this.mesh.instanceMatrix.array as Float32Array;
    const lean = kind.lean(wind), leanX = DOWNWIND.x * lean, leanZ = DOWNWIND.z * lean;
    // While the wind turns, what stands in the way is looked for only now and then.
    const caught = Math.round(lean * 24) / 24;
    const stale = moved || this.#caught !== caught;
    this.#caught = caught;
    const { target, perspective } = rig.cur, eye = rig.persp.position;
    const { distance } = rig;
    const zoom = Math.max(1, Math.log2(rig.tall)), low = Math.floor(zoom), pieces = kind.most * this.shown;
    let n = 0;
    for (let level = low; level <= low + 1; level++) {
      const p = this.#sizes[level & 1]!;
      const again = stale || p.level !== level;
      if (p.level !== level) p.round.fill(NaN);
      p.level = level;
      const view = 2 ** level, wide = WIDE * view, high = HIGH * view + 1, speed = kind.speed(view), rests = kind.rests(view);
      const left = target[0] - wide / 2, back = target[2] - wide / 2;
      const count = Math.round(pieces * Math.min(MOST_MORE, 1 + MORE * (level - 2)) * (level === low ? 1 - (zoom - low) : zoom - low));
      // When two sizes overlap, cap the larger streaks at the current view height.
      // Keep the paths and timing tied to their original layer as the camera zooms.
      const rainScale = Math.min(view, rig.tall) / 4;
      const thick = 0.009 * rainScale ** 0.96 * (0.75 + 0.25 * this.shown);
      const long = 0.24 * rainScale ** 0.72 * (0.55 + 0.5 * this.shown);
      const flake = 0.034 * (view / 4) ** 0.72, sways = 0.12 * (view / 4) ** 0.7, splash = 0.016 * rainScale ** 0.6;
      for (let i = 0; i < count; i++) {
        const pace = speed * this.#pace[i]!, falls = high / pace, lasts = falls + rests;
        const s = seconds / lasts + this.#start[i]!, round = Math.floor(s), age = (s - round) * lasts;
        const anew = p.round[i] !== round;
        if (anew) {
          p.round[i] = round;
          p.px[i] = hash3(i, round, 1, kind.seed + level) * wide;
          p.pz[i] = hash3(i, round, 2, kind.seed + level) * wide;
        }
        // The pattern stands still in the world, and repeats around the target.
        const x0 = p.px[i]! + wide * Math.ceil((left - p.px[i]!) / wide), z0 = p.pz[i]! + wide * Math.ceil((back - p.pz[i]!) / wide);
        if (again || anew || p.x[i] !== x0 || p.z[i] !== z0) this.#land(p, i, x0, z0, caught, high);
        const landY = p.landY[i]!;
        if (landY === Infinity || open?.covers(p.landX[i]!, landY, p.landZ[i]!)) continue;
        let x = p.landX[i]!, z = p.landZ[i]!, y = landY, scale = 1;
        const up = high - pace * age;
        if (up > 0) {
          x -= leanX * up;
          z -= leanZ * up;
          y += up;
          if (snow) {
            // It lands where it should: near the ground it sways no more.
            const sway = sways * Math.min(1, (4 * up) / high), turn = seconds * (0.8 + 0.9 * this.#big[i]!) + TAU * this.#start[i]!;
            x += sway * Math.sin(turn);
            z += sway * Math.cos(0.8 * turn);
          }
          if (roofs.top(x, z) > y) continue;
          scale = Math.min(1, (10 * (high - up)) / high);
        }
        if (perspective) {
          const ex = x - eye.x, ey = y - eye.y, ez = z - eye.z, away = Math.sqrt(ex * ex + ey * ey + ez * ez) / distance;
          if (away <= GONE) continue;
          if (away < NEAR) scale *= Math.min(away / NEAR, 4 * (away - GONE));
        }
        if (n + 3 > this.mesh.instanceMatrix.count) break;
        if (open?.hides(x, y, z)) continue;
        if (snow) {
          const lies = up > 0 ? 1 : 1 - (age - falls) / rests;
          const size = flake * (0.55 + 1.1 * this.#big[i]! ** 2) * scale * lies, o = n++ * 16, t = (i % TURNS) * 9;
          for (let k = 0; k < 3; k++) {
            m[o + 4 * k] = turns[t + 3 * k]! * size;
            m[o + 4 * k + 1] = turns[t + 3 * k + 1]! * size;
            m[o + 4 * k + 2] = turns[t + 3 * k + 2]! * size;
          }
          m[o + 12] = x;
          m[o + 13] = y;
          m[o + 14] = z;
        } else if (up > 0) {
          const w = thick * scale, l = long * scale * (0.75 + 0.5 * this.#big[i]!);
          box(m, n++, x, y, z, w, l, -leanX * l, -leanZ * l);
        } else {
          // A block that flattens, and two that hop out of it.
          const t = (age - falls) / rests, w = splash * scale, way = TAU * this.#big[i]!, out = 4 * w * t, hop = 11 * w * t * (1 - t);
          const c = Math.cos(way) * out, d = Math.sin(way) * out, small = w * (1 - 0.6 * t);
          box(m, n++, x, y, z, w * (1 + 5 * t * (1 - t)), w * 0.7 * (1 - t), 0, 0);
          box(m, n++, x + c, y + hop, z + d, small, small, 0, 0);
          box(m, n++, x - d, y + 0.7 * hop, z + c, small, small, 0, 0);
        }
      }
    }
    this.mesh.count = n;
    const { instanceMatrix } = this.mesh;
    this.#sent.count = n * 16;
    if (!instanceMatrix.updateRanges.length) instanceMatrix.updateRanges.push(this.#sent);
    instanceMatrix.needsUpdate = true;
  }

  /** Finds where the line down to a place ends: there, or on the last thing upwind that stands higher than the line. */
  #land(p: Pieces, i: number, x0: number, z0: number, lean: number, high: number): void {
    const roofs = this.#roofs, y0 = roofs.surface(x0, z0);
    p.x[i] = p.landX[i] = x0;
    p.z[i] = p.landZ[i] = z0;
    p.landY[i] = y0;
    if (y0 === Infinity || lean === 0) return;
    // From one column to the next. Over a wide view a dozen looks have to do.
    const step = Math.max(roofs.ground!.store.volume.blockMeters / lean, high / 12);
    for (let up = step; up < high; up += step) {
      const x = x0 - DOWNWIND.x * lean * up, z = z0 - DOWNWIND.z * lean * up, top = roofs.top(x, z);
      if (top === Infinity || top <= y0 + up - step / 2) continue;
      p.landX[i] = x;
      p.landY[i] = top;
      p.landZ[i] = z;
    }
  }

  light({ night }: LightingState): void {
    const { day, night: dark } = this.#kind, at = (c: 0 | 1 | 2) => day[c] + (dark[c] - day[c]) * night;
    ((this.mesh.material as MeshBasicMaterial).color as Color).setRGB(at(0), at(1), at(2), SRGBColorSpace);
  }

  dispose(): void {
    this.mesh.dispose();
    (this.mesh.material as MeshBasicMaterial).dispose();
  }
}

/** A straight box, `w` wide and `h` high, whose top is moved aside. The zeros of its matrix never change. */
function box(m: Float32Array, n: number, x: number, y: number, z: number, w: number, h: number, topX: number, topZ: number): void {
  const o = n * 16;
  m[o] = m[o + 10] = w;
  m[o + 4] = topX;
  m[o + 5] = h;
  m[o + 6] = topZ;
  m[o + 12] = x;
  m[o + 13] = y;
  m[o + 14] = z;
}

const fresh = (env: Environment, name: EnvironmentVariable): number | undefined =>
  env.variables.find((v) => v.variable === name && v.freshness === "fresh")?.value;

export class Rain {
  readonly group = new Group();
  readonly rain: Falling;
  readonly snow: Falling;
  readonly #geometry = block();
  readonly #roofs = new Roofs();
  #wind = 0;
  /** Whether there was a weather to go on from. */
  #known = false;

  constructor() {
    this.rain = new Falling(RAIN, this.#geometry, this.#roofs);
    this.snow = new Falling(SNOW, this.#geometry, this.#roofs);
    this.group.name = "precipitation";
    this.group.add(this.rain.mesh, this.snow.mesh);
  }

  /** How hard it rains or snows as it is shown, 0 to 1. */
  get amount(): number {
    return Math.max(this.rain.shown, this.snow.shown);
  }

  /**
   * `seconds` is the clock that the drops fall by, and `passed` the time since the last frame, by which
   * one weather gives way to the next: Infinity shows it as it is, at once.
   */
  update(seconds: number, passed: number, rig: CameraRig, env: Environment | undefined, ground: Ground | undefined, light: LightingState, open?: Shelter): void {
    const rate = env && fresh(env, "precipitation_rate");
    if (!env || !ground || rate === undefined) {
      this.#known = false;
      this.rain.shown = this.snow.shown = this.rain.mesh.count = this.snow.mesh.count = 0;
      return;
    }
    const follow = this.#known ? 1 - Math.exp(-WEATHER_RATE * passed) : 1;
    this.#known = true;
    const air = fresh(env, "air_temperature"), snows = air !== undefined && air <= FREEZING, amount = amountOf(rate);
    const ease = (from: number, to: number) => (Math.abs(to - from) < 0.004 ? to : from + (to - from) * follow);
    this.rain.shown = ease(this.rain.shown, snows ? 0 : amount);
    this.snow.shown = ease(this.snow.shown, snows ? amount : 0);
    this.#wind = ease(this.#wind, fresh(env, "wind_speed") ?? 0);
    const moved = this.#roofs.follow(ground);
    for (const kind of [this.rain, this.snow]) {
      kind.update(seconds, rig, this.#wind, moved, open);
      kind.light(light);
    }
  }

  dispose(): void {
    this.rain.dispose();
    this.snow.dispose();
    this.#geometry.dispose();
  }
}
