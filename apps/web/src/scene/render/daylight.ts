/**
 * Day/night model: pure functions from the authoritative Environment
 * (timeOfDay, daylight, cloud_cover) to light and sky parameters. The renderer
 * smooths the inputs; it never advances time on its own (no invented day cycle).
 *
 * The sun's height sets a clear day's light (KEYS). Clouds are not in it: what they take from the
 * sun is their shadow's (clouds.ts). Here they only turn the sky grey.
 */

export type RGB = [number, number, number];

export interface LightingState {
  /**
   * Unit vector from the ground toward the key light: the sun by day, the moon by night. A low sun's
   * light comes from a little higher than its disc, so that it still reaches level ground.
   */
  keyDir: [number, number, number];
  /** Unit vector toward the sun's disc. */
  sunDir: [number, number, number];
  keyColor: RGB;
  keyIntensity: number;
  hemiSky: RGB;
  hemiGround: RGB;
  hemiIntensity: number;
  /** Flat sky ambient, on top of the hemisphere (the voxel-look study's model). */
  ambientColor: RGB;
  ambientIntensity: number;
  skyZenith: RGB;
  skyHorizon: RGB;
  fog: RGB;
  /** What a level liquid's own colour is multiplied by, linear: the sky's light, in the horizon's hue at dusk. */
  waterLight: RGB;
  /** The clouds on the horizon: where the light meets them, and their undersides. */
  cloudLit: RGB;
  cloudShade: RGB;
  /** 0 = a clear or fair sky, 1 = all grey. */
  overcast: number;
  /** 0 = full day, 1 = deep night (emissive windows, stars, fireflies). */
  night: number;
  /** Sun elevation, sin of the angle above the horizon. */
  sunElevation: number;
  exposure: number;
}

const hex = (h: number): RGB => [((h >> 16) & 255) / 255, ((h >> 8) & 255) / 255, (h & 255) / 255];

interface Key {
  e: number;
  zenith: RGB;
  horizon: RGB;
  sun: RGB;
  sunI: number;
  hemiSky: RGB;
  hemiGround: RGB;
  hemiI: number;
  amb: RGB;
  ambI: number;
}

/**
 * Keyed on sun elevation (sin). By day the light values follow the voxel-look study's viewer (sun,
 * hemisphere and ambient); the hues of dusk and night, and the sky's, are ours. The key light is the
 * sun above SWITCH and the moon below it, and dark at SWITCH itself: it changes sides unseen.
 */
const SWITCH = -0.05;
const KEYS: Key[] = [
  { e: -1, zenith: hex(0x0a1430), horizon: hex(0x1b2a4c), sun: hex(0xa99aef), sunI: 1.0, hemiSky: hex(0x173454), hemiGround: hex(0x2a2340), hemiI: 0.58, amb: hex(0x1d4c86), ambI: 0.72 },
  { e: -0.26, zenith: hex(0x0e1938), horizon: hex(0x22305a), sun: hex(0xa99aef), sunI: 0.85, hemiSky: hex(0x20395f), hemiGround: hex(0x2a2340), hemiI: 0.62, amb: hex(0x24498c), ambI: 0.7 },
  // The blue hour.
  { e: -0.13, zenith: hex(0x22305f), horizon: hex(0x62588a), sun: hex(0xa99aef), sunI: 0.45, hemiSky: hex(0x55629a), hemiGround: hex(0x3a2e44), hemiI: 0.8, amb: hex(0x4a60a0), ambI: 0.66 },
  { e: SWITCH, zenith: hex(0x3a4a86), horizon: hex(0xd28672), sun: hex(0xff8a50), sunI: 0, hemiSky: hex(0x8a84b8), hemiGround: hex(0x4c3839), hemiI: 0.82, amb: hex(0x7a74a4), ambI: 0.56 },
  // The sun on the horizon.
  { e: 0.03, zenith: hex(0x5c6eac), horizon: hex(0xf6985c), sun: hex(0xff9a50), sunI: 2.1, hemiSky: hex(0xa29cc6), hemiGround: hex(0x5e4636), hemiI: 0.8, amb: hex(0x9a90ae), ambI: 0.52 },
  { e: 0.12, zenith: hex(0x5f89ca), horizon: hex(0xf8c088), sun: hex(0xffb36c), sunI: 2.6, hemiSky: hex(0xb2c0e0), hemiGround: hex(0x6b5238), hemiI: 0.68, amb: hex(0x9cabcc), ambI: 0.43 },
  { e: 0.3, zenith: hex(0x5494de), horizon: hex(0xe0e4e0), sun: hex(0xffdeb2), sunI: 2.5, hemiSky: hex(0xbfd8f2), hemiGround: hex(0x6b5a3f), hemiI: 0.58, amb: hex(0x9fc4ea), ambI: 0.35 },
  { e: 0.5, zenith: hex(0x4a96de), horizon: hex(0xd6edff), sun: hex(0xffe8c4), sunI: 2.35, hemiSky: hex(0xbfd8f2), hemiGround: hex(0x6b5a3f), hemiI: 0.55, amb: hex(0x9fc4ea), ambI: 0.33 },
  { e: 1, zenith: hex(0x4a96de), horizon: hex(0xd6edff), sun: hex(0xffe8c4), sunI: 2.35, hemiSky: hex(0xbfd8f2), hemiGround: hex(0x6b5a3f), hemiI: 0.55, amb: hex(0x9fc4ea), ambI: 0.33 },
];

const lerp = (a: number, b: number, t: number) => a + (b - a) * t;
const lerp3 = (a: RGB, b: RGB, t: number): RGB => [lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)];
const smooth = (a: number, b: number, x: number) => {
  const t = Math.min(1, Math.max(0, (x - a) / (b - a)));
  return t * t * (3 - 2 * t);
};

const unit = (x: number, y: number, z: number): [number, number, number] => {
  const n = Math.hypot(x, y, z);
  return [x / n, y / n, z / n];
};

const toLinear = (c: number) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
const lum = (c: RGB) => 0.2126 * toLinear(c[0]) + 0.7152 * toLinear(c[1]) + 0.0722 * toLinear(c[2]);

/** Sun path tilted toward +Z (south, the default camera side) so lit faces read. */
const TILT = (35 * Math.PI) / 180;

export function sunDirection(timeOfDay: number): [number, number, number] {
  const th = (timeOfDay - 0.25) * Math.PI * 2;
  return unit(Math.cos(th), Math.sin(th) * Math.cos(TILT), Math.sin(th) * Math.sin(TILT) + 0.25);
}

/** The share of a clear sky's light that full cloud cover keeps from the ground, as the kernel has it (weather.go, transmittedLight). */
export const CLOUD_DEPTH = 0.75;

/** How far a sun on the horizon is lifted as a light (sin of the angle), and the height it is its own again from. */
const LIFT = 0.2;
const LIFTED_BELOW = 0.35;

/**
 * What the world's `daylight` would be without its clouds. It holds the sun's height, the season, the
 * clouds and any sensor in one number, all of the same moment: take `cloud_cover` out before easing either.
 */
export function clearDaylight(daylight: number, cloud: number): number {
  return Math.min(1, Math.max(0, daylight) / (1 - CLOUD_DEPTH * Math.min(1, Math.max(0, cloud))));
}

/** The light of a moment, from its `clearDaylight` and its `cloud_cover`, 0 where the world does not say. */
export function lightingFor(timeOfDay: number, clear: number, cloud = 0): LightingState {
  const sun = sunDirection(timeOfDay);
  const e = sun[1];
  let i = 0;
  while (i < KEYS.length - 2 && KEYS[i + 1]!.e < e) i++;
  const a = KEYS[i]!;
  const b = KEYS[i + 1]!;
  const t = smooth(a.e, b.e, e);
  const night = 1 - smooth(-0.18, 0.03, e);
  const lifted = unit(sun[0], e + LIFT * (1 - smooth(0, LIFTED_BELOW, e)), sun[2]);
  const keyDir = e > SWITCH ? lifted : unit(-sun[0] * 0.6, 0.75, 0.35);

  // What is left to dim the day once the sun's height is out of it too: a season's lower sun, or a sensor
  // in the shade. It never brightens a day and never touches the night.
  const cover = Math.min(1, Math.max(0, cloud));
  const share = lerp(1, Math.min(1, Math.max(0, clear) / Math.max(e, 0.02)), smooth(0.02, 0.2, e));
  const keyI = lerp(a.sunI, b.sunI, t) * lerp(0.45, 1, share);
  const skyScale = lerp(0.7, 1, share);

  // A fair sky stays blue. From half cover on it greys, and the sky's own light with it.
  const overcast = smooth(0.45, 0.95, cover);
  const grey = (c: RGB, amount: number, level: number): RGB => {
    const v = (0.3 * c[0] + 0.55 * c[1] + 0.15 * c[2]) * lerp(1, level, overcast);
    return lerp3(c, [v * 0.97, v, v * 1.05], overcast * amount);
  };
  const zenith = grey(lerp3(a.zenith, b.zenith, t), 0.85, 0.95);
  const horizon = grey(lerp3(a.horizon, b.horizon, t), 0.85, 0.84);
  const ambientColor = grey(lerp3(a.amb, b.amb, t), 0.6, 1);
  // Water has no normal to light and no shadow to receive: it takes the ambient, by the height of the
  // light, which stands high all night, and at dusk the glow of the horizon it mirrors.
  const height = lerp(0.85, lifted[1], smooth(-0.15, 0.1, e));
  const water = Math.hypot(toLinear(ambientColor[0]), toLinear(ambientColor[1])) * (height * 0.5 + 0.5) * lerp(0.7, 1, smooth(-0.05, 0.3, e));
  const glow = 0.7 * (1 - smooth(0.1, 0.4, e)) * smooth(-0.2, -0.02, e);
  const bright = Math.max(1e-3, lum(horizon));
  const tint = (c: number) => water * lerp(1, toLinear(c) / bright, glow);
  // Clouds are white by day, take the sun's colour as it sinks and stand out faintly at night.
  const white = lerp3([1, 1, 1], lerp3(a.sun, b.sun, t), 0.75 * (1 - smooth(0.1, 0.45, e)));
  const cloudLit = lerp3(lerp3(horizon, white, lerp(0.8, 0.35, overcast)), lerp3(zenith, horizon, 0.8), night);
  return {
    keyDir,
    sunDir: sun,
    keyColor: grey(lerp3(a.sun, b.sun, t), 0.5, 1),
    keyIntensity: keyI,
    hemiSky: grey(lerp3(a.hemiSky, b.hemiSky, t), 0.6, 1),
    hemiGround: lerp3(a.hemiGround, b.hemiGround, t),
    hemiIntensity: lerp(a.hemiI, b.hemiI, t) * skyScale,
    ambientColor,
    ambientIntensity: lerp(a.ambI, b.ambI, t) * skyScale,
    skyZenith: zenith,
    skyHorizon: horizon,
    fog: horizon,
    waterLight: [tint(horizon[0]), tint(horizon[1]), tint(horizon[2])],
    cloudLit,
    cloudShade: lerp3(cloudLit, zenith, 0.4),
    overcast,
    night,
    sunElevation: e,
    exposure: lerp(1.0, 1.25, night),
  };
}

/**
 * Contrast of a lighting state, in linear luminance relative to a sunlit top:
 * a top face in cast shadow, and a vertical face turned away from the sun.
 */
export function shadeRatios(l: LightingState): { shadowTop: number; shadeSide: number } {
  const amb = l.ambientIntensity * lum(l.ambientColor);
  const shade = l.hemiIntensity * lum(l.hemiSky) + amb;
  const side = (l.hemiIntensity * (lum(l.hemiSky) + lum(l.hemiGround))) / 2 + amb;
  const lit = l.keyIntensity * Math.max(0, l.keyDir[1]) * lum(l.keyColor) + shade;
  return { shadowTop: shade / lit, shadeSide: side / lit };
}

/** Shortest-way smoothing of a cyclic [0,1) value. */
export function approachCyclic(current: number, target: number, rate: number, dt: number): number {
  let d = target - current;
  d -= Math.round(d);
  // A jump of more than 2 h of day is a resync or a scrub: snap.
  if (Math.abs(d) > 1 / 12) return ((target % 1) + 1) % 1;
  const next = current + d * (1 - Math.exp(-rate * dt));
  return ((next % 1) + 1) % 1;
}
