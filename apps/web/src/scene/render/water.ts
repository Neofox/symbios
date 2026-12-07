import {
  BackSide,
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
import { pondLevelAt, type TerrainData } from "../terrain/terrain-data.ts";
import { buildField, TILES_PER_CELL, VOXELS_PER_METER } from "../terrain/terrain-mesher.ts";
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
  ponds: Mesh[];
  sky: Mesh;
  update(l: LightingState): void;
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
uniform vec3 uShallow;
uniform vec3 uDeep;
uniform vec3 uFar;
uniform vec3 uFoam;
uniform vec3 uKeyDir;
uniform vec3 uKeyColor;
uniform float uKeyI;
uniform vec3 uHemiSky;
uniform float uHemiI;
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
  float depth = uLevel - ground;
  // Voxel-quantised ripples: the surface is sampled on a 1/8 m grid.
  vec2 q = floor(vWorld.xz * 8.0) / 8.0;
  float r = sin(q.x * 1.7 + uTime * 0.9) * sin(q.y * 1.3 - uTime * 0.7) + 0.5 * sin((q.x + q.y) * 3.1 + uTime * 1.6);
  float edge = length(vWorld.xz) / 70.0;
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
  vec3 light = uHemiSky * uHemiI * 0.55 + uKeyColor * uKeyI * ndl * 0.42;
  vec3 c = col * light;
  c = mix(c, uFoam * light * 1.15, max(foam, foam2 * 0.6));
  // Sparkles where the key light is strong.
  float glint = step(0.9985, hash2(q + floor(uTime * 2.0))) * smoothstep(0.1, 0.5, uKeyDir.y) * (1.0 - uNight);
  c += uKeyColor * glint * 0.6;
  float alpha = mix(0.5, 0.93, smoothstep(0.0, 0.9, depth));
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
      uShallow: { value: new Color(isSea ? 0x63cfc8 : 0x5fb8b0) },
      uDeep: { value: new Color(isSea ? 0x2a86a8 : 0x2f7f86) },
      uFar: { value: new Color(0x1f6890) },
      uFoam: { value: new Color(0xf4fbf6) },
      uKeyDir: { value: new Vector3(0, 1, 0) },
      uKeyColor: { value: new Color(1, 1, 1) },
      uKeyI: { value: 2.5 },
      uHemiSky: { value: new Color(1, 1, 1) },
      uHemiI: { value: 1 },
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

  const ponds: Mesh[] = [];
  for (const p of t.ponds) {
    let minX = Infinity;
    let minZ = Infinity;
    let maxX = -Infinity;
    let maxZ = -Infinity;
    for (const c of p.cells) {
      const x = c % t.gridWidth;
      const z = Math.floor(c / t.gridWidth);
      minX = Math.min(minX, x);
      maxX = Math.max(maxX, x + 1);
      minZ = Math.min(minZ, z);
      maxZ = Math.max(maxZ, z + 1);
    }
    const w = (maxX - minX) * t.cellSizeMeters;
    const d = (maxZ - minZ) * t.cellSizeMeters;
    const geo = new PlaneGeometry(w, d).rotateX(-Math.PI / 2);
    const pond = new Mesh(geo, waterMaterial(t, tex, p.levelMeters, false));
    ponds.push(pond);
    pond.position.set(t.origin.x + (minX * t.cellSizeMeters + w / 2), p.levelMeters, t.origin.z + (minZ * t.cellSizeMeters + d / 2));
    pond.renderOrder = 1;
    pond.name = `water_${p.id}`;
  }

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

  const mats = [seaMat, ...ponds.map((p) => p.material as ShaderMaterial)];
  return {
    sea,
    ponds,
    sky,
    update(l) {
      for (const m of mats) {
        (m.uniforms.uKeyDir!.value as Vector3).set(...l.keyDir);
        (m.uniforms.uKeyColor!.value as Color).setRGB(...l.keyColor, SRGBColorSpace);
        m.uniforms.uKeyI!.value = l.keyIntensity;
        (m.uniforms.uHemiSky!.value as Color).setRGB(...l.hemiSky, SRGBColorSpace);
        m.uniforms.uHemiI!.value = l.hemiIntensity;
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
      for (const p of ponds) p.geometry.dispose();
      sky.geometry.dispose();
    },
  };
}
