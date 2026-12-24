import type { Environment, EnvironmentVariable } from "@symbios/contracts";
import { DataTexture, LinearFilter, MathUtils, RepeatWrapping, RGBAFormat, ShaderChunk, UnsignedByteType, Vector2, Vector3 } from "three";
import { hash3 } from "../voxel/grid.ts";
import { CLOUD_DEPTH } from "./daylight.ts";
import { patchOnce } from "./shader-patch.ts";

/**
 * Clouds: soft shadows drifting over the island, and blocky banks standing on the horizon. Nothing is
 * drawn between the camera and the island. Cosmetic, and a pure function of the world's time and of the
 * weather it sends (`cloud_cover`, `wind_speed`): the same moment shows the same clouds, however the
 * viewer came to it.
 *
 * - **Pattern.** Three tileable noises, ranked: a share `c` of each lies above `1 - c`, so a cover of
 *   `c` shades that share of the ground. A shadow takes CLOUD_DEPTH of the sun and nothing of the sky,
 *   which on average is the kernel's own law for `daylight`.
 * - **Drift.** The way a cloud has come depends on every wind before it, which the viewer does not
 *   know. So each noise drifts at its own fixed speed, and the wind sets how much of each shows.
 * - **Fast play.** Where shadows would streak, they fade into their average.
 */

/** Metres after which the pattern repeats. */
export const CLOUD_TILE = 384;
/** Texels a side. */
export const CLOUD_MAP = 128;
/** Metres per second of each noise. */
export const CLOUD_SPEEDS = [1.5, 4, 9] as const;
/** Half the soft edge of a shadow, in ranks. */
export const CLOUD_EDGE = 0.09;
/** The world has a wind speed and no direction: it always blows from the west-south-west. X is east, Z is south. */
export const DOWNWIND = { x: 0.92, z: -0.39 };
/** Metres the shadows may move in a second of watching before they begin to fade, and by when they have. */
const STREAKS = [40, 200] as const;
/** Blocks round the horizon, and how many a second the far and the near bank drift per metre per second of wind. */
const SKY_BLOCKS = 320;
const SKY_DRIFT = [0.006, 0.014] as const;
/** How fast the clouds shown follow the world's, per second. The world's change in steps. */
const WEATHER_RATE = 0.7;
/** More of the world's time than this between two frames, in seconds, with no playing to explain it, is a jump. */
const GAP = 5;

/** One octave of value noise with `cells` cells a tile. */
function octave(x: number, y: number, cells: number, seed: number): number {
  const fx = x * cells, fy = y * cells;
  const x0 = Math.floor(fx), y0 = Math.floor(fy);
  const at = (i: number, j: number) => hash3(((i % cells) + cells) % cells, ((j % cells) + cells) % cells, cells, seed);
  const u = MathUtils.smoothstep(fx - x0, 0, 1), v = MathUtils.smoothstep(fy - y0, 0, 1);
  return MathUtils.lerp(MathUtils.lerp(at(x0, y0), at(x0 + 1, y0), u), MathUtils.lerp(at(x0, y0 + 1), at(x0 + 1, y0 + 1), u), v);
}

/** The three noises in R, G and B, each value replaced by its rank. */
export function cloudPattern(): Uint8Array<ArrayBuffer> {
  const n = CLOUD_MAP * CLOUD_MAP;
  const out = new Uint8Array(n * 4).fill(255);
  const value = new Float64Array(n);
  for (let layer = 0; layer < CLOUD_SPEEDS.length; layer++) {
    for (let i = 0; i < n; i++) {
      const x = (i % CLOUD_MAP) / CLOUD_MAP, y = Math.floor(i / CLOUD_MAP) / CLOUD_MAP;
      value[i] = octave(x, y, 4, 71 + layer) + 0.5 * octave(x, y, 7, 81 + layer) + 0.2 * octave(x, y, 13, 91 + layer);
    }
    const order = Array.from(value.keys()).sort((a, b) => value[a]! - value[b]! || a - b);
    order.forEach((i, rank) => (out[i * 4 + layer] = Math.floor((rank * 256) / n)));
  }
  return out;
}

const wrap = (x: number, span: number) => x - Math.floor(x / span) * span;

/**
 * The rank at the middle of a shadow's edge for a cover: above it lies that share of the ground. At
 * the ends it moves half an edge further, so a clear sky has no trace of a cloud and a covered one no gap.
 */
export function cloudThreshold(cover: number): number {
  return 1 - cover + CLOUD_EDGE * (1 - 2 * cover) ** 9;
}

/** How much of each noise a wind shows; the shares add up to one. */
export function cloudMix(wind: number): [number, number, number] {
  const [slow, middle, fast] = CLOUD_SPEEDS;
  if (wind <= middle) {
    const t = MathUtils.clamp((wind - slow) / (middle - slow), 0, 1);
    return [1 - t, t, 0];
  }
  const t = MathUtils.clamp((wind - middle) / (fast - middle), 0, 1);
  return [0, 1 - t, t];
}

/** Where each noise has drifted to, in tiles, wrapped into [0, 1). */
export function cloudDrift(simMillis: number): { x: number; z: number }[] {
  return CLOUD_SPEEDS.map((speed) => {
    const tiles = (speed * simMillis) / 1000 / CLOUD_TILE;
    return { x: wrap(-DOWNWIND.x * tiles, 1), z: wrap(-DOWNWIND.z * tiles, 1) };
  });
}

export const cloudUniforms = {
  uCloudMap: { value: null as DataTexture | null },
  uCloudDrift: { value: CLOUD_SPEEDS.map(() => new Vector2()) },
  uCloudMix: { value: new Vector3(1, 0, 0) },
  uCloudCover: { value: 0 },
  uCloudThreshold: { value: cloudThreshold(0) },
  /** 0 = the pattern, 1 = its average. */
  uCloudBlur: { value: 0 },
  uCloudBanks: { value: new Vector2() },
};

/** `cloudLight(xz)`: the share of the sun's light that the clouds let through to a place. */
export const CLOUD_PARS = /* glsl */ `
uniform sampler2D uCloudMap;
uniform vec2 uCloudDrift[3];
uniform vec3 uCloudMix;
uniform float uCloudCover;
uniform float uCloudThreshold;
uniform float uCloudBlur;
float cloudLight(vec2 xz) {
  vec2 p = xz / ${CLOUD_TILE.toFixed(1)};
  // A wind shows two noises at most (cloudMix), and a clear sky none.
  if (uCloudCover <= 0.0) return 1.0;
  float low = uCloudThreshold - ${CLOUD_EDGE.toFixed(3)}, high = uCloudThreshold + ${CLOUD_EDGE.toFixed(3)};
  float shade = 0.0;
  if (uCloudMix.x > 0.0) shade += uCloudMix.x * smoothstep(low, high, texture2D(uCloudMap, p + uCloudDrift[0]).r);
  if (uCloudMix.y > 0.0) shade += uCloudMix.y * smoothstep(low, high, texture2D(uCloudMap, p + uCloudDrift[1]).g);
  if (uCloudMix.z > 0.0) shade += uCloudMix.z * smoothstep(low, high, texture2D(uCloudMap, p + uCloudDrift[2]).b);
  return 1.0 - ${CLOUD_DEPTH.toFixed(3)} * mix(shade, uCloudCover, uCloudBlur);
}`;

/** The key light of a lit material, seen through the clouds. The shader needs CLOUD_PARS and a `vec2 vCloudAt`. */
export function shadeSunlight(fragmentShader: string): string {
  return patchOnce(fragmentShader, "#include <lights_pars_begin>",
    patchOnce(ShaderChunk.lights_pars_begin, "light.color = directionalLight.color;", "light.color = directionalLight.color * cloudLight(vCloudAt);"));
}

/** `skyClouds(direction)`: colour share (0 = shaded base, 1 = lit top) and opacity of the banks on the horizon. */
export const SKY_CLOUDS = /* glsl */ `
uniform sampler2D uCloudMap;
uniform float uCloudCover;
uniform float uCloudBlur;
uniform vec2 uCloudBanks;
vec2 cloudBank(float azimuth, float height, float drift, float row, float base, float tall, float opacity) {
  float column = floor(azimuth + drift) + 0.5;
  float rank = texture2D(uCloudMap, vec2(column * 3.0 / ${SKY_BLOCKS.toFixed(1)}, row)).r;
  float over = clamp((rank - 1.0 + uCloudCover) / max(uCloudCover, 0.35), 0.0, 1.0);
  float blocks = floor(sqrt(over) * tall + 0.35);
  float level = floor(height) - base;
  float inside = step(0.0, level) * step(level + 0.5, blocks);
  return vec2(clamp((level + 1.0) / max(blocks, 1.0), 0.0, 1.0), inside * opacity);
}
vec2 skyClouds(vec3 d) {
  float height = asin(clamp(d.y, -1.0, 1.0)) * ${(SKY_BLOCKS / (2 * Math.PI)).toFixed(4)};
  if (height < 0.0 || height > 18.0 || uCloudCover <= 0.0) return vec2(0.0);
  float azimuth = atan(d.x, d.z) * ${(SKY_BLOCKS / (2 * Math.PI)).toFixed(4)};
  vec2 far = cloudBank(azimuth, height, uCloudBanks.x, 0.21, 1.0, 6.0, 0.5);
  vec2 near = cloudBank(azimuth, height, uCloudBanks.y, 0.68, 4.0, 9.0, 0.85);
  return mix(far, near, step(0.01, near.y)) * vec2(1.0, 1.0 - uCloudBlur);
}`;

const reading = (env: Environment, name: EnvironmentVariable): number =>
  env.variables.find((v) => v.variable === name && v.freshness === "fresh")?.value ?? 0;

/** The `cloud_cover` a moment of the world names. */
export const cloudCover = (env: Environment): number => MathUtils.clamp(reading(env, "cloud_cover"), 0, 1);

/** Follows the world's weather and time, and writes the uniforms every lit material shares. */
export class Clouds {
  /** `cloud_cover` as it is shown, eased. */
  cover = 0;
  #wind = 0;
  #rate = 0;
  #sim: number | undefined;

  constructor() {
    if (cloudUniforms.uCloudMap.value === null) {
      const map = new DataTexture(cloudPattern(), CLOUD_MAP, CLOUD_MAP, RGBAFormat, UnsignedByteType);
      map.wrapS = map.wrapT = RepeatWrapping;
      map.minFilter = map.magFilter = LinearFilter;
      map.name = "clouds";
      map.needsUpdate = true;
      cloudUniforms.uCloudMap.value = map;
    }
  }

  /**
   * `simMillis` is the world's time being drawn, `seconds` the time since the last frame. With `pace`
   * "still" the world does not play, and with "live" it plays no faster than it is watched: a change of
   * its time that this does not explain is a seek, or a gap in the stream. "free" plays at any speed.
   * Returns whether the moment was reached by a jump: the weather is then shown as it is, at once.
   */
  update(simMillis: number, env: Environment | undefined, seconds: number, pace: "still" | "live" | "free"): boolean {
    const moved = this.#sim === undefined ? 0 : (simMillis - this.#sim) / 1000;
    const sought = this.#sim === undefined || moved < 0 || (pace === "still" && moved > 0) || (pace === "live" && moved > GAP);
    this.#sim = simMillis;
    if (env) {
      const follow = sought ? 1 : 1 - Math.exp(-WEATHER_RATE * seconds);
      this.cover += (cloudCover(env) - this.cover) * follow;
      this.#wind += (reading(env, "wind_speed") - this.#wind) * follow;
    }
    // The lab's time comes in bursts, so its rate is taken over about half a second.
    const rate = pace !== "still" && !sought && seconds > 0 ? moved / seconds : 0;
    this.#rate += (rate - this.#rate) * (1 - Math.exp(-4 * seconds));

    const u = cloudUniforms;
    cloudDrift(simMillis).forEach((at, i) => u.uCloudDrift.value[i]!.set(at.x, at.z));
    u.uCloudMix.value.set(...cloudMix(this.#wind));
    u.uCloudCover.value = this.cover;
    u.uCloudThreshold.value = cloudThreshold(this.cover);
    u.uCloudBlur.value = MathUtils.smoothstep(MathUtils.clamp(this.#wind, CLOUD_SPEEDS[0], CLOUD_SPEEDS[2]) * this.#rate, STREAKS[0], STREAKS[1]);
    // The banks keep one speed each, for the same reason as the shadows.
    const drift = SKY_DRIFT.map((blocks) => wrap((-blocks * CLOUD_SPEEDS[1] * simMillis) / 1000, SKY_BLOCKS));
    u.uCloudBanks.value.set(drift[0]!, drift[1]!);
    return sought;
  }
}
