import { CHUNK_SIZE } from "@symbios/contracts";
import { ClampToEdgeWrapping, DataTexture, DataUtils, HalfFloatType, LinearFilter, RGBAFormat, Vector3, Vector4 } from "three";
import type { Ground } from "../blocks/ground.ts";

/**
 * What hangs in the air between the eye and the island: ground mist, and the light of a rainbow. Both
 * belong to the world. Every pixel of ground, water and sky works out how much of them lies on its own
 * way to the eye, so a hill hides what is behind it and any camera sees them in the right place.
 *
 * - **Mist** lies as a soft layer over water and low ground, deeper in hollows, in slow patches. Its
 *   upper side follows the lowest ground nearby (`mistFloor`), so hills and trees stand out of it.
 * - **A rainbow** stands 42 degrees around the point opposite the sun, and a fainter one, the other way
 *   round, at 51 degrees. The more rain lies in front of a thing, the more of the bow does too: the sky
 *   has all of it, a far hill some, and the ground before the camera nothing.
 *
 * With neither, a pixel asks one number and goes on.
 */

/** Metres over which the mist thins out above its upper side. */
const MIST_SOFT = 1.5;
/** Texels a side of the map of the low ground. */
const FLOOR = 128;
/** Nearer than this, in metres, there is too little rain before a thing to show a bow, and after so many more it shows most of it. */
const BOW_NEAR = 90, BOW_REACH = 530;

export const airUniforms = {
  /** Mist per metre of the way through it, or 0 for none. */
  uMist: { value: 0 },
  /** Red is the height of its upper side in metres, and green how much of it there is. */
  uMistFloor: { value: null as DataTexture | null },
  /** The map's corner, least x and z, and one over its size. */
  uMistArea: { value: new Vector4(0, 0, 1, 1) },
  /** How far the two patterns of its patches have drifted. */
  uMistDrift: { value: new Vector4() },
  /** As it is seen on the screen, away from the sun and toward it. */
  uMistColor: { value: new Vector3() },
  uMistGlow: { value: new Vector3() },
  /** Toward the sun's disc. */
  uAirSun: { value: new Vector3(0, 1, 0) },
  /** How bright the rainbow is, or 0 for none. */
  uBow: { value: 0 },
};

/** The radius of each bow in degrees, from its violet to its red. */
export const BOWS = { inner: [40.4, 42.6], outer: [53.8, 50.2] } as const;

const f = (v: number) => v.toFixed(4);

/** Before a call of either function below: whether there is anything in the air. */
export const AIR_THERE = "if (uMist + uBow > 0.0)";

/** `airOver(colour, at)`: a thing at `at` as it looks through the air, and `airSky(colour, ray)`: the same for the sky. Both want CLOUD_PARS' `uCloudMap`. */
export const AIR_PARS = /* glsl */ `
uniform float uMist;
uniform sampler2D uMistFloor;
uniform vec4 uMistArea;
uniform vec4 uMistDrift;
uniform vec3 uMistColor;
uniform vec3 uMistGlow;
uniform vec3 uAirSun;
uniform float uBow;
// How much mist lies under a height, in metres of full mist, counted from its upper side.
float mistUnder(float over) {
  return over < 0.0 ? over : ${f(MIST_SOFT)} * (1.0 - exp(-over / ${f(MIST_SOFT)}));
}
vec3 mistLight(vec3 ray) {
  float toSun = max(dot(ray, uAirSun), 0.0);
  return mix(uMistColor, uMistGlow, 0.35 * toSun * toSun + 0.65 * pow(toSun, 10.0));
}
// The colours of a bow from violet at 0 to red at 1, and how much there is of them.
vec4 bowHue(float t) {
  vec3 c = mix(vec3(0.5, 0.3, 0.86), vec3(0.24, 0.5, 0.98), smoothstep(0.0, 0.24, t));
  c = mix(c, vec3(0.3, 0.84, 0.52), smoothstep(0.24, 0.44, t));
  c = mix(c, vec3(1.0, 0.92, 0.36), smoothstep(0.44, 0.62, t));
  c = mix(c, vec3(1.0, 0.56, 0.24), smoothstep(0.62, 0.78, t));
  c = mix(c, vec3(0.98, 0.25, 0.28), smoothstep(0.78, 0.95, t));
  return vec4(c, smoothstep(-0.28, 0.2, t) * smoothstep(1.2, 0.84, t));
}
// Seen through 'share' of the rain, 0 to 1.
vec3 bowOver(vec3 color, vec3 ray, float share) {
  // Most of what one sees is far from it: 23 to 56 degrees are left.
  float near = -dot(ray, uAirSun);
  if (near < 0.556 || near > 0.92) return color;
  float away = degrees(acos(near));
  // Rain is never even: parts of the bow are fainter.
  float patches = texture2D(uCloudMap, vec2(atan(ray.x, -ray.z) * 0.31, ray.y * 0.35) + uMistDrift.xy).g;
  float strength = uBow * share * (0.6 + 0.4 * patches);
  // Inside the bow the sky is lighter, and between the two darker.
  color = 1.0 - (1.0 - color) * (1.0 - 0.15 * strength * smoothstep(41.6, 39.5, away) * smoothstep(23.0, 40.0, away));
  color *= 1.0 - 0.075 * strength * smoothstep(42.3, 43.6, away) * smoothstep(50.8, 49.0, away);
  float a = (away - ${f(BOWS.inner[0])}) / ${f(BOWS.inner[1] - BOWS.inner[0])};
  // Fine pink and green seams under the violet.
  if (a < -0.1 && a > -1.5) color += vec3(0.04, 0.026, 0.04) * strength * cos((a + 0.3) * 11.0 + vec3(0.0, 3.1, 0.7)) * smoothstep(-1.5, -0.2, a) * smoothstep(-0.1, -0.3, a);
  if (away < 46.0) {
    vec4 inner = bowHue(a);
    return mix(color, inner.rgb, 0.56 * inner.a * strength);
  }
  vec4 outer = bowHue((away - ${f(BOWS.outer[0])}) / ${f(BOWS.outer[1] - BOWS.outer[0])});
  return mix(color, outer.rgb, 0.15 * outer.a * strength);
}
vec3 airOver(vec3 color, vec3 at) {
  vec3 eye = cameraPosition;
  // The map's rays are parallel: its eye is as far off as it likes to be.
  if (isOrthographic) eye = at + vec3(viewMatrix[0][2], viewMatrix[1][2], viewMatrix[2][2]) * 400.0;
  vec3 way = at - eye;
  float far = length(way);
  vec3 ray = way / far;
  if (uMist > 0.0) {
    vec2 ground = texture2D(uMistFloor, (at.xz - uMistArea.xy) * uMistArea.zw).rg;
    float patches = 0.62 * texture2D(uCloudMap, at.xz / 170.0 + uMistDrift.xy).r + 0.38 * texture2D(uCloudMap, at.xz / 61.0 + uMistDrift.zw).g;
    float top = ground.r + (patches - 0.5) * 2.6;
    float under = mistUnder(at.y - top), over = mistUnder(eye.y - top), rise = eye.y - at.y;
    float through = far * (abs(rise) > 0.05 ? (over - under) / rise : exp(-max(at.y - top, 0.0) / ${f(MIST_SOFT)}));
    float veil = 1.0 - exp(-uMist * ground.g * mix(0.45, 1.5, patches) * through);
    color = mix(color, mistLight(ray), 0.94 * veil);
  }
  if (uBow > 0.0 && far > ${f(BOW_NEAR)}) color = bowOver(color, ray, 1.0 - exp((${f(BOW_NEAR)} - far) / ${f(BOW_REACH)}));
  return color;
}
vec3 airSky(vec3 color, vec3 ray) {
  // The mist over the far sea, and what rises from it.
  if (uMist > 0.0) color = mix(color, mistLight(ray), min(1.0, uMist * 14.0) * (0.72 * exp(-max(ray.y, 0.0) * 16.0) + 0.2 * exp(-max(ray.y, 0.0) * 5.0)));
  if (uBow > 0.0) color = bowOver(color, ray, 1.0);
  return color;
}`;

/** One pass of a sliding least value or mean along rows of `n`, `wide` texels to each side. */
function slide(from: Float32Array, n: number, wide: number, least: boolean): Float32Array {
  // It also turns the map on its side, so that two passes cover both ways.
  const out = new Float32Array(from.length);
  for (let z = 0; z < n; z++)
    for (let x = 0; x < n; x++) {
      let v = least ? Infinity : 0;
      for (let k = -wide; k <= wide; k++) {
        const at = from[Math.min(n - 1, Math.max(0, x + k)) + n * z]!;
        v = least ? Math.min(v, at) : v + at;
      }
      out[z + n * x] = least ? v : v / (2 * wide + 1);
    }
  return out;
}
const both = (map: Float32Array, wide: number, least = false) => slide(slide(map, FLOOR, wide, least), FLOOR, wide, least);

/**
 * Where mist lies on this ground: the height of its upper side and how much there is, in FLOOR × FLOOR
 * places. It follows the lowest ground or water within some ten metres. Low ground has more of it, a
 * hollow more than a plain, and water the most.
 */
export function mistFloor(ground: Ground): { top: Float32Array; amount: Float32Array } {
  const { origin, size, blockMeters } = ground.store.volume;
  const low = new Float32Array(FLOOR * FLOOR), mean = new Float32Array(FLOOR * FLOOR), wet = new Float32Array(FLOOR * FLOOR);
  const stepX = size.x / FLOOR, stepZ = size.z / FLOOR;
  const sea = (ground.store.water.find((b) => b.kind === "sea")?.levelMm ?? origin.y * 1000) / 1000;
  for (let z = 0; z < FLOOR; z++)
    for (let x = 0; x < FLOOR; x++) {
      const i = x + FLOOR * z;
      let sum = 0, n = 0, least = Infinity, at: { x: number; y: number; z: number } | undefined;
      for (let bz = Math.floor(z * stepZ); bz < Math.max((z + 1) * stepZ, Math.floor(z * stepZ) + 1); bz++)
        for (let bx = Math.floor(x * stepX); bx < Math.max((x + 1) * stepX, Math.floor(x * stepX) + 1); bx++) {
          const by = ground.exteriorColumns(bx >> 4, bz >> 4)[(bx & 15) + CHUNK_SIZE * (bz & 15)]!;
          const y = by < 0 ? sea : origin.y + (by + 1) * blockMeters;
          if (y < least) {
            least = y;
            at = by < 0 ? undefined : { x: bx, y: by + 1, z: bz };
          }
          sum += y;
          n++;
        }
      // Water stands in the lowest place, or in none.
      const water = at && ground.waterAtCell(at), over = water ? Math.max(0, water.levelMm / 1000 - least) : 0;
      if (!at || water) wet[i] = 1;
      low[i] = least + over;
      mean[i] = Math.max(sum / n, least + over);
    }
  const lowest = both(both(low, 4, true), 4), around = both(mean, 9), damp = both(wet, 3);
  const amount = new Float32Array(FLOOR * FLOOR);
  const top = lowest.map((y, i) => {
    const hollow = Math.min(1, Math.max(0, (around[i]! - y) / 5)), high = Math.min(1, Math.max(0, (y - sea - 3) / 12));
    amount[i] = (0.6 + 0.5 * hollow + 0.5 * damp[i]!) * (1 - 0.8 * high * high * (3 - 2 * high));
    return y + 1 + 1.6 * hollow + 0.7 * damp[i]!;
  });
  return { top, amount };
}

/** The same as a texture, laid over the volume by `uMistArea`. Around the volume its edge goes on. */
export function mistFloorTexture(ground: Ground): DataTexture {
  const { top, amount } = mistFloor(ground);
  const data = new Uint16Array(FLOOR * FLOOR * 4);
  for (let i = 0; i < FLOOR * FLOOR; i++) {
    data[4 * i] = DataUtils.toHalfFloat(top[i]!);
    data[4 * i + 1] = DataUtils.toHalfFloat(amount[i]!);
  }
  const map = new DataTexture(data, FLOOR, FLOOR, RGBAFormat, HalfFloatType);
  map.wrapS = map.wrapT = ClampToEdgeWrapping;
  map.minFilter = map.magFilter = LinearFilter;
  map.name = "mist floor";
  map.needsUpdate = true;
  const { origin, size, blockMeters } = ground.store.volume;
  airUniforms.uMistArea.value.set(origin.x, origin.z, 1 / (size.x * blockMeters), 1 / (size.z * blockMeters));
  return map;
}
