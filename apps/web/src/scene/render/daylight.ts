/**
 * Day/night model: pure functions from the authoritative Environment
 * (timeOfDay, daylight) to light and sky parameters. The renderer smooths the
 * inputs; it never advances time on its own (no invented day cycle).
 */

export type RGB = [number, number, number];

export interface LightingState {
  /** Unit vector from the ground toward the key light (sun by day, moon by night). */
  keyDir: [number, number, number];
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

// Keyed on sun elevation (sin). Light values follow the voxel-look study's
// viewer (sun, hemisphere and ambient); sky colours are ours.
const KEYS: Key[] = [
  { e: -1, zenith: hex(0x0a1430), horizon: hex(0x1b2a4c), sun: hex(0xa99aef), sunI: 1.1, hemiSky: hex(0x173454), hemiGround: hex(0x2a2340), hemiI: 0.58, amb: hex(0x1d4c86), ambI: 0.72 },
  { e: -0.12, zenith: hex(0x16224a), horizon: hex(0x3a3f6a), sun: hex(0xa99aef), sunI: 0.62, hemiSky: hex(0x173454), hemiGround: hex(0x2a2340), hemiI: 0.36, amb: hex(0x1d3f6a), ambI: 0.44 },
  { e: 0.0, zenith: hex(0x3e5a95), horizon: hex(0xf09a62), sun: hex(0xff9a55), sunI: 1.2, hemiSky: hex(0x8a8fc0), hemiGround: hex(0x4a3a30), hemiI: 0.38, amb: hex(0x7d7a9e), ambI: 0.38 },
  { e: 0.14, zenith: hex(0x5d8fd6), horizon: hex(0xf7c891), sun: hex(0xffc98a), sunI: 2.2, hemiSky: hex(0xbfd8f2), hemiGround: hex(0x6b5a3f), hemiI: 0.5, amb: hex(0x9fc4ea), ambI: 0.33 },
  { e: 0.4, zenith: hex(0x5f9ee8), horizon: hex(0xc6e2f2), sun: hex(0xffe8c4), sunI: 2.35, hemiSky: hex(0xbfd8f2), hemiGround: hex(0x6b5a3f), hemiI: 0.55, amb: hex(0x9fc4ea), ambI: 0.33 },
  { e: 1, zenith: hex(0x5a9ce8), horizon: hex(0xcbe6f5), sun: hex(0xffe8c4), sunI: 2.35, hemiSky: hex(0xbfd8f2), hemiGround: hex(0x6b5a3f), hemiI: 0.55, amb: hex(0x9fc4ea), ambI: 0.33 },
];

const lerp = (a: number, b: number, t: number) => a + (b - a) * t;
const lerp3 = (a: RGB, b: RGB, t: number): RGB => [lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)];
const smooth = (a: number, b: number, x: number) => {
  const t = Math.min(1, Math.max(0, (x - a) / (b - a)));
  return t * t * (3 - 2 * t);
};

/** Sun path tilted toward +Z (south, the default camera side) so lit faces read. */
const TILT = (35 * Math.PI) / 180;

export function sunDirection(timeOfDay: number): [number, number, number] {
  const th = (timeOfDay - 0.25) * Math.PI * 2;
  const x = Math.cos(th);
  const y = Math.sin(th) * Math.cos(TILT);
  const z = Math.sin(th) * Math.sin(TILT) + 0.25;
  const n = Math.hypot(x, y, z);
  return [x / n, y / n, z / n];
}

export function lightingFor(timeOfDay: number, daylight: number): LightingState {
  const sun = sunDirection(timeOfDay);
  const e = sun[1];
  let i = 0;
  while (i < KEYS.length - 2 && KEYS[i + 1]!.e < e) i++;
  const a = KEYS[i]!;
  const b = KEYS[i + 1]!;
  const t = smooth(a.e, b.e, e);
  const night = 1 - smooth(-0.14, 0.06, e);
  // Key light: the sun above the horizon, the moon (opposite side, raised) below it.
  let keyDir: [number, number, number] = sun;
  if (e < 0) {
    const m: [number, number, number] = [-sun[0] * 0.6, 0.75, 0.35];
    const n = Math.hypot(...m);
    keyDir = [m[0] / n, m[1] / n, m[2] / n];
  }
  // Effective daylight from the world (sensor-mapped) dims the day lighting;
  // it never brightens the night.
  const dl = Math.min(1, Math.max(0, daylight));
  const dayScale = lerp(0.45, 1, dl);
  const keyI = lerp(b.sunI, a.sunI, 1 - t) * (e > 0 ? dayScale : 1);
  const skyScale = e > 0 ? lerp(0.7, 1, dl) : 1;
  const horizon = lerp3(a.horizon, b.horizon, t);
  return {
    keyDir,
    keyColor: lerp3(a.sun, b.sun, t),
    keyIntensity: keyI,
    hemiSky: lerp3(a.hemiSky, b.hemiSky, t),
    hemiGround: lerp3(a.hemiGround, b.hemiGround, t),
    hemiIntensity: lerp(a.hemiI, b.hemiI, t) * skyScale,
    ambientColor: lerp3(a.amb, b.amb, t),
    ambientIntensity: lerp(a.ambI, b.ambI, t) * skyScale,
    skyZenith: lerp3(a.zenith, b.zenith, t),
    skyHorizon: horizon,
    fog: horizon,
    night,
    sunElevation: e,
    exposure: lerp(1.0, 1.25, night),
  };
}

const toLinear = (c: number) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
const lum = (c: RGB) => 0.2126 * toLinear(c[0]) + 0.7152 * toLinear(c[1]) + 0.0722 * toLinear(c[2]);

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
