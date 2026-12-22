import { MeshStandardMaterial, type Material, ShaderChunk, type WebGLProgramParametersWithUniforms } from "three";
import { CLOUD_PARS, cloudUniforms, shadeSunlight } from "./clouds.ts";
import { patchOnce } from "./shader-patch.ts";

/**
 * Material factory. Every voxel surface in the scene uses one of these, so a
 * future WebGPU/TSL port replaces this file and the water/sky shaders only
 * (see src/scene/README.md, "WebGL2 vs WebGPU").
 *
 * Voxel material: matte vertex colours with flat shading (GLBs carry no
 * normals), plus two optional vertex effects read from the `_fx` attribute:
 * x = wind sway weight, y = emissive (windows, lanterns) scaled by night.
 * Clouds pass over the key light (clouds.ts). Lamps (lamp-rig.ts) light a voxel in its own colour, at
 * night too: the moonlit grade is the sky's and the moon's alone.
 */

export interface SceneUniforms {
  uTime: { value: number };
  /** Wind direction (xz) times strength in metres. */
  uWind: { value: [number, number] };
  /** 0 by day, 1 at night: drives emissive voxels. */
  uNight: { value: number };
}

export const sceneUniforms: SceneUniforms = {
  uTime: { value: 0 },
  uWind: { value: [0.035, 0.02] },
  uNight: { value: 0 },
};

export interface VoxelMaterialOptions {
  fx: boolean;
  instanced?: boolean;
}

const cache = new Map<string, MeshStandardMaterial>();

/** The point light section of three's light loop: lit in `lampAlbedo`, and skipped for a light that does not reach. */
const LAMP_LIGHTS = ((): string => {
  const chunk = ShaderChunk.lights_fragment_begin;
  const from = chunk.indexOf("#if ( NUM_POINT_LIGHTS > 0 )"), to = chunk.indexOf("#if ( NUM_SPOT_LIGHTS > 0 )");
  if (from < 0 || to < from) throw new Error("shader patch: three's point light section has moved");
  const call = "RE_Direct( directLight, geometryPosition, geometryNormal, geometryViewDir, geometryClearcoatNormal, material, reflectedLight );";
  return `${chunk.slice(0, from)}
vec3 gradedAlbedo = material.diffuseContribution;
material.diffuseContribution = lampAlbedo;
${patchOnce(chunk.slice(from, to), call, `if (directLight.visible) { ${call} }`)}
material.diffuseContribution = gradedAlbedo;
${chunk.slice(to)}`;
})();

export function voxelMaterial(opts: VoxelMaterialOptions): MeshStandardMaterial {
  const key = `${opts.fx ? "fx" : "plain"}`;
  const hit = cache.get(key);
  if (hit) return hit;
  const m = new MeshStandardMaterial({
    vertexColors: true,
    flatShading: true,
    roughness: 0.92,
    metalness: 0,
    envMapIntensity: 0,
  });
  m.name = `voxel_${key}`;
  const fx = opts.fx;
  m.onBeforeCompile = (shader: WebGLProgramParametersWithUniforms) => {
    shader.uniforms.uTime = sceneUniforms.uTime;
    shader.uniforms.uWind = sceneUniforms.uWind;
    shader.uniforms.uNight = sceneUniforms.uNight;
    Object.assign(shader.uniforms, cloudUniforms);
    shader.vertexShader = patchOnce(patchOnce(shader.vertexShader, "#include <common>", "#include <common>\nvarying vec2 vCloudAt;"),
      "#include <project_vertex>", `#include <project_vertex>
vec4 cloudAt = vec4(transformed, 1.0);
#ifdef USE_INSTANCING
cloudAt = instanceMatrix * cloudAt;
#endif
vCloudAt = (modelMatrix * cloudAt).xz;`);
    shader.fragmentShader = patchOnce(shadeSunlight(shader.fragmentShader), "#include <lights_fragment_begin>", LAMP_LIGHTS);
    if (fx)
      shader.vertexShader = shader.vertexShader
        .replace(
          "#include <common>",
          `#include <common>
attribute vec2 _fx;
uniform float uTime;
uniform vec2 uWind;
varying float vEmissive;`,
        )
        .replace(
          "#include <begin_vertex>",
          `#include <begin_vertex>
vEmissive = _fx.y;
if (_fx.x > 0.0) {
  vec4 anchor = modelMatrix * vec4(0.0, 0.0, 0.0, 1.0);
  #ifdef USE_INSTANCING
  anchor = modelMatrix * instanceMatrix * vec4(0.0, 0.0, 0.0, 1.0);
  #endif
  float ph = anchor.x * 0.37 + anchor.z * 0.23;
  float gust = 0.6 + 0.4 * sin(uTime * 0.31 + ph * 0.5);
  float s = sin(uTime * 1.7 + ph + position.y * 1.3) * 0.7 + sin(uTime * 3.1 + ph * 1.7) * 0.3;
  transformed.xz += uWind * (s * gust * _fx.x);
  transformed.y -= abs(s) * 0.004 * _fx.x;
}`,
        );
    shader.fragmentShader = shader.fragmentShader
      .replace(
        "#include <common>",
        `#include <common>
uniform float uNight;
varying vec2 vCloudAt;
${CLOUD_PARS}
${fx ? "varying float vEmissive;" : "const float vEmissive = 0.0;"}`,
      )
      .replace(
        "#include <color_fragment>",
        `#include <color_fragment>
// Moonlit grade: cooler and less saturated at night (emissive voxels keep their colour);
// lamps and windows read as a dim warm interior by day.
vec3 lampAlbedo = diffuseColor.rgb;
float lum = dot(diffuseColor.rgb, vec3(0.299, 0.587, 0.114));
diffuseColor.rgb = mix(diffuseColor.rgb, vec3(lum) * vec3(0.74, 0.86, 1.12), uNight * 0.6 * (1.0 - vEmissive));
diffuseColor.rgb *= mix(1.0, 0.62 + 0.38 * uNight, vEmissive);`,
      )
      .replace(
        "#include <emissivemap_fragment>",
        `#include <emissivemap_fragment>
totalEmissiveRadiance += diffuseColor.rgb * vEmissive * (0.12 + 2.6 * uNight);`,
      );
  };
  m.customProgramCacheKey = () => `voxel_${key}_v4`;
  cache.set(key, m);
  return m;
}

/** A window's panes: thin, a little blue, and nothing to a shadow. */
export function glassMaterial(): MeshStandardMaterial {
  const hit = cache.get("glass");
  if (hit) return hit;
  const m = voxelMaterial({ fx: false }).clone();
  const { onBeforeCompile, customProgramCacheKey } = voxelMaterial({ fx: false });
  Object.assign(m, { name: "voxel_glass", transparent: true, opacity: 0.3, depthWrite: false, onBeforeCompile, customProgramCacheKey });
  cache.set("glass", m);
  return m;
}

export function disposeMaterials(): void {
  for (const m of cache.values()) (m as Material).dispose();
  cache.clear();
}
