import { MeshStandardMaterial, type Material, type WebGLProgramParametersWithUniforms } from "three";
import { BUBBLE_GLSL, bubbleUniforms } from "./sight-bubble.ts";

/**
 * Material factory. Every voxel surface in the scene uses one of these, so a
 * future WebGPU/TSL port replaces this file and the water/sky shaders only
 * (see src/scene/README.md, "WebGL2 vs WebGPU").
 *
 * Voxel material: matte vertex colours with flat shading (GLBs carry no
 * normals), plus two optional vertex effects read from the `_fx` attribute:
 * x = wind sway weight, y = emissive (windows, lanterns) scaled by night.
 *
 * What is seen through the bubble round the creature (sight-bubble.ts) is lit a little more, as if by a dim
 * lamp at the camera, so its faces tell apart in a dark room.
 */

/** That light, in the scene's linear units: a neutral fill by day, moonlight at night. */
const LIFT_DAY = [0.05, 0.05, 0.05] as const;
const LIFT_NIGHT = [0.05, 0.055, 0.07] as const;
const rgb = (c: readonly number[]): string => `vec3(${c.map((v) => v.toFixed(4)).join(", ")})`;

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
    shader.uniforms.uBubble = bubbleUniforms.uBubble;
    shader.uniforms.uBubbleWorld = bubbleUniforms.uBubbleWorld;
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
${BUBBLE_GLSL}
uniform float uNight;
${fx ? "varying float vEmissive;" : "const float vEmissive = 0.0;"}`,
      )
      .replace(
        "#include <color_fragment>",
        `#include <color_fragment>
// Moonlit grade: cooler and less saturated at night (emissive voxels keep their colour);
// lamps and windows read as a dim warm interior by day.
float lum = dot(diffuseColor.rgb, vec3(0.299, 0.587, 0.114));
diffuseColor.rgb = mix(diffuseColor.rgb, vec3(lum) * vec3(0.74, 0.86, 1.12), uNight * 0.6 * (1.0 - vEmissive));
diffuseColor.rgb *= mix(1.0, 0.62 + 0.38 * uNight, vEmissive);`,
      )
      .replace(
        "#include <emissivemap_fragment>",
        `#include <emissivemap_fragment>
totalEmissiveRadiance += diffuseColor.rgb * vEmissive * (0.12 + 2.6 * uNight);`,
      )
      .replace(
        "#include <lights_fragment_end>",
        `#include <lights_fragment_end>
reflectedLight.indirectDiffuse += diffuseColor.rgb * mix(${rgb(LIFT_DAY)}, ${rgb(LIFT_NIGHT)}, uNight)
  * (0.4 + 0.6 * saturate(dot(geometryNormal, geometryViewDir))) * bubbleLift(-vViewPosition);`,
      );
  };
  m.customProgramCacheKey = () => `voxel_${key}_v3`;
  cache.set(key, m);
  return m;
}

export function disposeMaterials(): void {
  for (const m of cache.values()) (m as Material).dispose();
  cache.clear();
}
