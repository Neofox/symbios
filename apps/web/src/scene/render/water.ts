import {
  BackSide,
  BufferGeometry,
  Float32BufferAttribute,
  UniformsLib,
  UniformsUtils,
  Color,
  DataTexture,
  DoubleSide,
  LinearFilter,
  Mesh,
  PlaneGeometry,
  RGBAFormat,
  SRGBColorSpace,
  ShaderMaterial,
  SphereGeometry,
  UnsignedByteType,
  Vector3,
  Vector4,
} from "three";
import { cellHeight, pondLevelAt, RAMP_DELTA, type TerrainData } from "../terrain/terrain-data.ts";
import { buildField, TILES_PER_CELL, VOXELS_PER_METER } from "../terrain/terrain-mesher.ts";
import type { WaterContact } from "./action-contact.ts";
import type { LightingState } from "./daylight.ts";
import { sceneUniforms } from "./materials.ts";

/**
 * Stylized water and sky. Water is cosmetic: it animates, but levels come from
 * TerrainData (sea level, pond level), never from the renderer.
 *
 * The terrain heightfield is uploaded once as an RGBA8 texture (R: ground
 * height, G: inland-water mask) so the shader can tint by depth, draw foam at
 * the shoreline and keep the sea out of the pond basin.
 */

const H_MIN = -1.5;
const H_RANGE = 24.0;

export interface WaterRig {
  sea: Mesh;
  /** Every inland water body (ponds, lake, river pools) in one mesh, clipped to its cells. */
  inland: Mesh;
  /** Waterfall sheets and their foam, wherever adjacent water levels differ. */
  falls: Mesh;
  sky: Mesh;
  update(l: LightingState): void;
  ripple(contact: WaterContact): void;
  clearRipple(): void;
  dispose(): void;
}

const WATER_VERT = /* glsl */ `
varying vec3 vWorld;
#include <common>
#include <fog_pars_vertex>
#include <logdepthbuf_pars_vertex>
void main() {
  vec4 w = modelMatrix * vec4(position, 1.0);
  vWorld = w.xyz;
  vec4 mvPosition = viewMatrix * w;
  gl_Position = projectionMatrix * mvPosition;
  #include <logdepthbuf_vertex>
  #include <fog_vertex>
}`;

const WATER_FRAG = /* glsl */ `
uniform sampler2D uHeight;
uniform vec4 uXform;
uniform float uLevel;
uniform float uTime;
uniform float uIsSea;
uniform vec4 uImpact; // xyz: mouth on surface, w: onset in uTime seconds
uniform float uFarRadius;
uniform vec3 uShallow;
uniform vec3 uDeep;
uniform vec3 uFar;
uniform vec3 uFoam;
uniform vec3 uKeyDir;
uniform vec3 uKeyColor;
uniform float uKeyI;
uniform vec3 uHemiSky;
uniform float uHemiI;
uniform vec3 uAmbient;
uniform float uAmbientI;
uniform float uNight;
varying vec3 vWorld;
#include <common>
#include <fog_pars_fragment>
#include <logdepthbuf_pars_fragment>

float hash2(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }

void main() {
  #include <logdepthbuf_fragment>
  vec2 uv = (vWorld.xz - uXform.xy) / uXform.zw;
  float inside = step(0.0, uv.x) * step(uv.x, 1.0) * step(0.0, uv.y) * step(uv.y, 1.0);
  vec4 hm = texture2D(uHeight, clamp(uv, 0.0, 1.0));
  if (uIsSea > 0.5 && inside > 0.5 && hm.g > 0.5) discard;
  float ground = mix(-4.0, hm.r * ${H_RANGE.toFixed(1)} + (${H_MIN.toFixed(1)}), inside);
  // Inland water carries its level in its own height (one mesh for all bodies).
  float level = uIsSea > 0.5 ? uLevel : vWorld.y;
  float depth = level - ground;
  // Voxel-quantised ripples: the surface is sampled on a 1/8 m grid.
  vec2 q = floor(vWorld.xz * 8.0) / 8.0;
  float r = sin(q.x * 1.7 + uTime * 0.9) * sin(q.y * 1.3 - uTime * 0.7) + 0.5 * sin((q.x + q.y) * 3.1 + uTime * 1.6);
  float edge = uIsSea * length(vWorld.xz) / uFarRadius;
  vec3 col = mix(uShallow, uDeep, smoothstep(0.02, 1.1, depth));
  col = mix(col, uFar, smoothstep(0.55, 1.6, edge));
  col *= 0.94 + 0.06 * r;
  // Shoreline foam: two animated bands on the 1/16 m grid.
  vec2 qf = floor(vWorld.xz * 16.0) / 16.0;
  float n = hash2(qf);
  float band = 0.05 + 0.035 * (0.5 + 0.5 * sin(uTime * 1.3 + qf.x * 1.9 + qf.y * 1.1));
  float foam = step(depth, band + n * 0.025) * step(-0.02, depth);
  float foam2 = step(abs(depth - 0.16 - 0.05 * sin(uTime * 0.8 + qf.x * 0.7)), 0.012 + n * 0.01);
  // Lighting: hemisphere + key, as the matte voxels get.
  float ndl = max(uKeyDir.y, 0.0);
  vec3 light = uHemiSky * uHemiI * 0.55 + uAmbient * uAmbientI * 0.55 + uKeyColor * uKeyI * ndl * 0.42;
  vec3 c = col * light;
  c = mix(c, uFoam * light * 1.15, max(foam, foam2 * 0.6));
  // A single glancing crest travels away from the mouth on this water level.
  float age = uTime - uImpact.w;
  if (age >= 0.0 && age < 1.65 && abs(level - uImpact.y) < 0.01) {
    float radius = 0.055 + 0.76 * age;
    float dist = length(qf + 0.03125 - uImpact.xz);
    float width = 0.045 + min(fwidth(length(vWorld.xz - uImpact.xz)), 0.065);
    float crest = 1.0 - smoothstep(width * 0.35, width, abs(dist - radius));
    c = mix(c, uFoam * light * 1.12, crest * 0.86 * (1.0 - smoothstep(0.4, 1.65, age)));
  }
  // Sparkles where the key light is strong.
  float glint = step(0.9985, hash2(q + floor(uTime * 2.0))) * smoothstep(0.1, 0.5, uKeyDir.y) * (1.0 - uNight);
  c += uKeyColor * glint * 0.6;
  // Deep open water covers the edge of the terrain mesh at every time of day.
  float alpha = mix(0.5, mix(0.93, 1.0, uIsSea), smoothstep(0.0, 0.9, depth));
  alpha = max(alpha, foam * 0.95);
  gl_FragColor = vec4(c, alpha);
  #include <tonemapping_fragment>
  #include <colorspace_fragment>
  #include <fog_fragment>
}`;

const SKY_VERT = /* glsl */ `
varying vec3 vDir;
void main() {
  vDir = normalize(position);
  vec4 p = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
  gl_Position = p.xyww;
}`;

const SKY_FRAG = /* glsl */ `
uniform vec3 uZenith;
uniform vec3 uHorizon;
uniform vec3 uSunDir;
uniform vec3 uSunColor;
uniform float uNight;
varying vec3 vDir;
float hash3(vec3 p) { return fract(sin(dot(p, vec3(12.9898, 78.233, 37.719))) * 43758.5453); }
void main() {
  vec3 d = normalize(vDir);
  float h = clamp(d.y, -0.2, 1.0);
  vec3 c = mix(uHorizon, uZenith, smoothstep(-0.05, 0.6, h));
  float sd = max(dot(d, uSunDir), 0.0);
  c += uSunColor * (pow(sd, 400.0) * 3.0 + pow(sd, 12.0) * 0.25) * (1.0 - uNight);
  vec3 g = floor(d * 220.0);
  float star = step(0.9965, hash3(g)) * smoothstep(0.05, 0.4, d.y) * uNight;
  c += vec3(star) * (0.6 + 0.4 * hash3(g + 1.0));
  gl_FragColor = vec4(c, 1.0);
  #include <tonemapping_fragment>
  #include <colorspace_fragment>
}`;

export function heightTexture(t: TerrainData): DataTexture {
  const f = buildField(t);
  const data = new Uint8Array(f.tw * f.td * 4);
  for (let tz = 0; tz < f.td; tz++)
    for (let tx = 0; tx < f.tw; tx++) {
      const i = tz * f.tw + tx;
      const h = f.top[i]! / VOXELS_PER_METER;
      const inland = pondLevelAt(t, Math.floor(tx / TILES_PER_CELL), Math.floor(tz / TILES_PER_CELL)) !== undefined;
      data[i * 4] = Math.round(Math.min(1, Math.max(0, (h - H_MIN) / H_RANGE)) * 255);
      data[i * 4 + 1] = inland ? 255 : 0;
      data[i * 4 + 3] = 255;
    }
  const tex = new DataTexture(data, f.tw, f.td, RGBAFormat, UnsignedByteType);
  tex.magFilter = LinearFilter;
  tex.minFilter = LinearFilter;
  tex.needsUpdate = true;
  return tex;
}

function waterMaterial(t: TerrainData, tex: DataTexture, level: number, isSea: boolean): ShaderMaterial {
  return new ShaderMaterial({
    fog: true,
    uniforms: {
      ...UniformsUtils.clone(UniformsLib.fog),
      uHeight: { value: tex },
      uXform: { value: new Vector4(t.origin.x, t.origin.z, t.gridWidth * t.cellSizeMeters, t.gridDepth * t.cellSizeMeters) },
      uLevel: { value: level },
      uTime: sceneUniforms.uTime,
      uIsSea: { value: isSea ? 1 : 0 },
      uImpact: { value: new Vector4(0, 0, 0, -10) },
      // Open-sea tint starts well past the coast (2.2 half-extents of the terrain).
      uFarRadius: { value: 1.1 * Math.max(t.gridWidth, t.gridDepth) * t.cellSizeMeters },
      uShallow: { value: new Color(isSea ? 0x63cfc8 : 0x5fb8b0) },
      uDeep: { value: new Color(isSea ? 0x2a86a8 : 0x2f7f86) },
      uFar: { value: new Color(0x1f6890) },
      uFoam: { value: new Color(0xf4fbf6) },
      uKeyDir: { value: new Vector3(0, 1, 0) },
      uKeyColor: { value: new Color(1, 1, 1) },
      uKeyI: { value: 2.5 },
      uHemiSky: { value: new Color(1, 1, 1) },
      uHemiI: { value: 1 },
      uAmbient: { value: new Color(0, 0, 0) },
      uAmbientI: { value: 0 },
      uNight: sceneUniforms.uNight,
    },
    vertexShader: WATER_VERT,
    fragmentShader: WATER_FRAG,
    transparent: true,
    depthWrite: false,
    side: DoubleSide,
  });
}

export function createWater(t: TerrainData): WaterRig {
  const tex = heightTexture(t);
  const seaMat = waterMaterial(t, tex, t.seaLevelMeters, true);
  // Large enough that its edge always sits deep in the haze.
  const seaGeo = new PlaneGeometry(3000, 3000, 1, 1).rotateX(-Math.PI / 2);
  const sea = new Mesh(seaGeo, seaMat);
  sea.position.y = t.seaLevelMeters;
  sea.renderOrder = 1;
  sea.name = "sea";

  const inlandMat = waterMaterial(t, tex, 0, false);
  const inland = new Mesh(inlandGeometry(t), inlandMat);
  inland.renderOrder = 1;
  inland.name = "water_inland";
  inland.frustumCulled = false;
  const fallsMat = fallsMaterial();
  const falls = new Mesh(fallsGeometry(t), fallsMat);
  falls.renderOrder = 2;
  falls.name = "water_falls";
  falls.frustumCulled = false;

  const skyMat = new ShaderMaterial({
    uniforms: {
      uZenith: { value: new Color() },
      uHorizon: { value: new Color() },
      uSunDir: { value: new Vector3(0, 1, 0) },
      uSunColor: { value: new Color() },
      uNight: sceneUniforms.uNight,
    },
    vertexShader: SKY_VERT,
    fragmentShader: SKY_FRAG,
    side: BackSide,
    depthWrite: false,
  });
  const sky = new Mesh(new SphereGeometry(900, 32, 16), skyMat);
  sky.name = "sky";
  sky.frustumCulled = false;
  sky.renderOrder = -1;

  const mats = [seaMat, inlandMat, fallsMat];
  return {
    sea,
    inland,
    falls,
    sky,
    ripple(contact) {
      const material = contact.inland ? inlandMat : seaMat;
      (material.uniforms.uImpact!.value as Vector4).set(contact.x, contact.y, contact.z, sceneUniforms.uTime.value);
    },
    clearRipple() {
      (inlandMat.uniforms.uImpact!.value as Vector4).w = -10;
      (seaMat.uniforms.uImpact!.value as Vector4).w = -10;
    },
    update(l) {
      for (const m of mats) {
        (m.uniforms.uKeyDir!.value as Vector3).set(...l.keyDir);
        (m.uniforms.uKeyColor!.value as Color).setRGB(...l.keyColor, SRGBColorSpace);
        m.uniforms.uKeyI!.value = l.keyIntensity;
        (m.uniforms.uHemiSky!.value as Color).setRGB(...l.hemiSky, SRGBColorSpace);
        m.uniforms.uHemiI!.value = l.hemiIntensity;
        (m.uniforms.uAmbient!.value as Color).setRGB(...l.ambientColor, SRGBColorSpace);
        m.uniforms.uAmbientI!.value = l.ambientIntensity;
      }
      (skyMat.uniforms.uZenith!.value as Color).setRGB(...l.skyZenith, SRGBColorSpace);
      (skyMat.uniforms.uHorizon!.value as Color).setRGB(...l.skyHorizon, SRGBColorSpace);
      (skyMat.uniforms.uSunDir!.value as Vector3).set(...l.keyDir);
      (skyMat.uniforms.uSunColor!.value as Color).setRGB(...l.keyColor, SRGBColorSpace);
    },
    dispose() {
      tex.dispose();
      seaGeo.dispose();
      for (const m of mats) m.dispose();
      skyMat.dispose();
      inland.geometry.dispose();
      falls.geometry.dispose();
      sky.geometry.dispose();
    },
  };
}

/** Inland water: one quad per row run of each body's cells, at the body's level. */
export function inlandGeometry(t: TerrainData): BufferGeometry {
  const pos: number[] = [];
  const idx: number[] = [];
  const cs = t.cellSizeMeters;
  for (const p of t.ponds) {
    const rows = new Map<number, number[]>();
    for (const c of p.cells) {
      const z = Math.floor(c / t.gridWidth);
      const list = rows.get(z) ?? [];
      list.push(c % t.gridWidth);
      rows.set(z, list);
    }
    for (const [z, xs] of rows) {
      xs.sort((a, b) => a - b);
      for (let i = 0; i < xs.length; ) {
        let j = i;
        while (j + 1 < xs.length && xs[j + 1] === xs[j]! + 1) j++;
        const x0 = t.origin.x + xs[i]! * cs;
        const x1 = t.origin.x + (xs[j]! + 1) * cs;
        const z0 = t.origin.z + z * cs;
        const z1 = z0 + cs;
        const b = pos.length / 3;
        pos.push(x0, p.levelMeters, z0, x1, p.levelMeters, z0, x1, p.levelMeters, z1, x0, p.levelMeters, z1);
        idx.push(b, b + 3, b + 2, b, b + 2, b + 1);
        i = j + 1;
      }
    }
  }
  const g = new BufferGeometry();
  g.setAttribute("position", new Float32BufferAttribute(pos, 3));
  g.setIndex(idx);
  return g;
}

/** Height of the water a cell holds: its pond's level, the sea over sea floor, else none. */
function waterLevelAt(t: TerrainData, x: number, z: number): number | undefined {
  const pond = pondLevelAt(t, x, z);
  if (pond !== undefined) return pond;
  return cellHeight(t, x, z) * t.heightStepMeters < t.seaLevelMeters ? t.seaLevelMeters : undefined;
}

/** Waterfalls: a sheet on every edge where a pond meets lower water, and churning foam at its foot. */
export function fallsGeometry(t: TerrainData): BufferGeometry {
  const pos: number[] = [];
  const kind: number[] = [];
  const top: number[] = [];
  const base: number[] = [];
  const u: number[] = [];
  const v: number[] = [];
  const idx: number[] = [];
  const cs = t.cellSizeMeters;
  /** Sheets stand one voxel out from the terrain wall behind them. */
  const OUT = 1 / 16;
  const FOAM = 0.9;
  const quad = (corners: number[][], k: number, lt: number, lb: number, us: number[], vs: number[]) => {
    const b = pos.length / 3;
    for (let i = 0; i < 4; i++) {
      pos.push(...corners[i]!);
      kind.push(k);
      top.push(lt);
      base.push(lb);
      u.push(us[i]!);
      v.push(vs[i]!);
    }
    idx.push(b, b + 1, b + 2, b, b + 2, b + 3);
  };
  for (const p of t.ponds)
    for (const c of p.cells) {
      const x = c % t.gridWidth;
      const z = Math.floor(c / t.gridWidth);
      for (const [dx, dz] of Object.values(RAMP_DELTA)) {
        const lower = waterLevelAt(t, x + dx, z + dz);
        if (lower === undefined || p.levelMeters - lower < 0.05) continue;
        // The shared edge, from (ax, az) to (bx, bz), and its outward normal (dx, dz).
        const ex = t.origin.x + (x + (dx > 0 ? 1 : 0)) * cs;
        const ez = t.origin.z + (z + (dz > 0 ? 1 : 0)) * cs;
        // Each sheet runs one voxel past both ends so stepped edges close at the corners.
        const [ax, az, bx, bz] = dx !== 0 ? [ex, ez - OUT, ex, ez + cs + OUT] : [ex - OUT, ez, ex + cs + OUT, ez];
        const ox = dx * OUT;
        const oz = dz * OUT;
        const ua = dx !== 0 ? az : ax;
        const ub = dx !== 0 ? bz : bx;
        quad(
          [
            [ax + ox, p.levelMeters, az + oz],
            [bx + ox, p.levelMeters, bz + oz],
            [bx + ox, lower, bz + oz],
            [ax + ox, lower, az + oz],
          ],
          0,
          p.levelMeters,
          lower,
          [ua, ub, ub, ua],
          [0, 0, 0, 0],
        );
        const fy = lower + 0.01;
        quad(
          [
            [ax + ox, fy, az + oz],
            [bx + ox, fy, bz + oz],
            [bx + dx * FOAM, fy, bz + dz * FOAM],
            [ax + dx * FOAM, fy, az + dz * FOAM],
          ],
          1,
          p.levelMeters,
          lower,
          [ua, ub, ub, ua],
          [0, 0, 1, 1],
        );
      }
    }
  const g = new BufferGeometry();
  g.setAttribute("position", new Float32BufferAttribute(pos, 3));
  g.setAttribute("aKind", new Float32BufferAttribute(kind, 1));
  g.setAttribute("aTop", new Float32BufferAttribute(top, 1));
  g.setAttribute("aBase", new Float32BufferAttribute(base, 1));
  g.setAttribute("aU", new Float32BufferAttribute(u, 1));
  g.setAttribute("aV", new Float32BufferAttribute(v, 1));
  g.setIndex(idx);
  return g;
}

const FALLS_VERT = /* glsl */ `
attribute float aKind;
attribute float aTop;
attribute float aBase;
attribute float aU;
attribute float aV;
varying vec3 vWorld;
varying float vKind;
varying float vTop;
varying float vBase;
varying float vU;
varying float vV;
#include <common>
#include <fog_pars_vertex>
#include <logdepthbuf_pars_vertex>
void main() {
  vec4 w = modelMatrix * vec4(position, 1.0);
  vWorld = w.xyz;
  vKind = aKind;
  vTop = aTop;
  vBase = aBase;
  vU = aU;
  vV = aV;
  vec4 mvPosition = viewMatrix * w;
  gl_Position = projectionMatrix * mvPosition;
  #include <logdepthbuf_vertex>
  #include <fog_vertex>
}`;

const FALLS_FRAG = /* glsl */ `
uniform float uTime;
uniform vec3 uWater;
uniform vec3 uFoam;
uniform vec3 uKeyDir;
uniform vec3 uKeyColor;
uniform float uKeyI;
uniform vec3 uHemiSky;
uniform float uHemiI;
uniform vec3 uAmbient;
uniform float uAmbientI;
varying vec3 vWorld;
varying float vKind;
varying float vTop;
varying float vBase;
varying float vU;
varying float vV;
#include <common>
#include <fog_pars_fragment>
#include <logdepthbuf_pars_fragment>

float hash2(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }

void main() {
  #include <logdepthbuf_fragment>
  vec3 light = uHemiSky * uHemiI * 0.6 + uAmbient * uAmbientI * 0.6 + uKeyColor * uKeyI * max(uKeyDir.y, 0.0) * 0.4;
  // Everything on the 1/16 m voxel grid, so the water reads as voxels too.
  float u = floor(vU * 16.0);
  vec3 c;
  float a;
  if (vKind < 0.5) {
    float fall = vTop - floor(vWorld.y * 16.0) / 16.0;
    float t = fall / max(vTop - vBase, 0.01);
    float lane = hash2(vec2(u, 7.0));
    float speed = 3.0 + 2.0 * lane;
    // Streaks: quarter-metre dashes per voxel column, sliding down.
    float streak = step(0.6, hash2(vec2(u, floor(fall * 4.0 - uTime * speed))));
    float white = clamp(streak * 0.65 + smoothstep(0.7, 1.0, t) * 0.85 + step(fall, 0.07) * 0.6, 0.0, 1.0);
    c = mix(uWater, uFoam, white);
    a = mix(0.8, 0.96, white);
  } else {
    float n = hash2(vec2(u, floor(vV * 14.0)) + floor(uTime * 8.0) * 0.37);
    float f = 1.0 - vV;
    a = step(1.0 - f, n * 0.55 + f * 0.55) * 0.92;
    if (a < 0.05) discard;
    c = uFoam;
  }
  gl_FragColor = vec4(c * light, a);
  #include <tonemapping_fragment>
  #include <colorspace_fragment>
  #include <fog_fragment>
}`;

function fallsMaterial(): ShaderMaterial {
  return new ShaderMaterial({
    fog: true,
    uniforms: {
      ...UniformsUtils.clone(UniformsLib.fog),
      uTime: sceneUniforms.uTime,
      uWater: { value: new Color(0x7fd3d0) },
      uFoam: { value: new Color(0xf4fbf6) },
      uKeyDir: { value: new Vector3(0, 1, 0) },
      uKeyColor: { value: new Color(1, 1, 1) },
      uKeyI: { value: 2.5 },
      uHemiSky: { value: new Color(1, 1, 1) },
      uHemiI: { value: 1 },
      uAmbient: { value: new Color(0, 0, 0) },
      uAmbientI: { value: 0 },
    },
    vertexShader: FALLS_VERT,
    fragmentShader: FALLS_FRAG,
    transparent: true,
    depthWrite: false,
    side: DoubleSide,
  });
}
