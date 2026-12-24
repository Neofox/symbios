import { BufferAttribute, type BufferGeometry, MeshStandardMaterial, ShaderChunk, type Texture, Vector2, type WebGLProgramParametersWithUniforms } from "three";
import { hexToLinear } from "../voxel/palette.ts";
import { AIR_PARS, AIR_THERE, airUniforms } from "./air.ts";
import { BEACON_PARS, beaconUniforms } from "./beacon.ts";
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
 * Clouds pass over the key light (clouds.ts), a lighthouse adds to it (beacon.ts), and mist and rainbows lie before it all (air.ts). Lamps (lamp-rig.ts) light a voxel in its own colour, at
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
  /** The bright lantern lights a pale tower that shows even the shadow filter’s sampling noise. */
  steadyShadow?: boolean;
}

const cache = new Map<string, MeshStandardMaterial>();

/**
 * Whether a lamp's shadow leaves `way`, the vector from the lamp, in the light: three's getPointShadow
 * with one lookup, which the GPU filters over four texels, instead of five.
 */
const LAMP_SHADOW = /* glsl */ `
#if defined( USE_SHADOWMAP ) && NUM_POINT_LIGHT_SHADOWS > 0
float lampShadow( samplerCubeShadow map, vec3 way, float bias, float near, float far ) {
  vec3 axes = abs( way );
  float depth = max( max( axes.x, axes.y ), axes.z );
  if ( depth < near || depth > far ) return 1.0;
  return texture( map, vec4( way, far / ( far - near ) + bias - near * far / ( ( far - near ) * depth ) ) );
}
#endif`;

/**
 * Lamplight, in place of the point light section of three's light loop: matte, in a voxel's own colour
 * (`lampAlbedo`). Every pixel of the island goes through it, so a light that is out, too far or behind the
 * face costs next to nothing, and none pays for the highlight that these surfaces do not show.
 */
const LAMP_LIGHTS = ((): string => {
  const chunk = ShaderChunk.lights_fragment_begin;
  const from = chunk.indexOf("#if ( NUM_POINT_LIGHTS > 0 )"), to = chunk.indexOf("#if ( NUM_SPOT_LIGHTS > 0 )");
  if (from < 0 || to < from) throw new Error("shader patch: three's point light section has moved");
  return `${chunk.slice(0, from)}
#if NUM_POINT_LIGHTS > 0
  vec3 lampWay, lampLight;
  float lampFar, lampFacing;
  #pragma unroll_loop_start
  for ( int i = 0; i < NUM_POINT_LIGHTS; i ++ ) {
    if ( pointLights[ i ].color.r > 0.0 ) {
      lampWay = pointLights[ i ].position - geometryPosition;
      lampFar = length( lampWay );
      lampFacing = dot( geometryNormal, lampWay );
      if ( lampFar < pointLights[ i ].distance && lampFacing > 0.0 ) {
        lampLight = pointLights[ i ].color * getDistanceAttenuation( lampFar, pointLights[ i ].distance, pointLights[ i ].decay );
        #if defined( USE_SHADOWMAP ) && ( UNROLLED_LOOP_INDEX < NUM_POINT_LIGHT_SHADOWS )
        if ( receiveShadow ) lampLight *= lampShadow( pointShadowMap[ i ], vPointShadowCoord[ i ].xyz, pointLightShadows[ i ].shadowBias, pointLightShadows[ i ].shadowCameraNear, pointLightShadows[ i ].shadowCameraFar );
        #endif
        reflectedLight.directDiffuse += lampLight * ( lampFacing / lampFar ) * BRDF_Lambert( lampAlbedo );
      }
    }
  }
  #pragma unroll_loop_end
#endif
${chunk.slice(to)}`;
})();

export function voxelMaterial(opts: VoxelMaterialOptions): MeshStandardMaterial {
  const key = `${opts.fx ? "fx" : "plain"}${opts.steadyShadow ? "_steady" : ""}`;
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
    Object.assign(shader.uniforms, cloudUniforms, airUniforms, beaconUniforms);
    shader.vertexShader = patchOnce(patchOnce(shader.vertexShader, "#include <common>", "#include <common>\nvarying vec2 vCloudAt;"),
      "#include <project_vertex>", `#include <project_vertex>
vec4 cloudAt = vec4(transformed, 1.0);
#ifdef USE_INSTANCING
cloudAt = instanceMatrix * cloudAt;
#endif
vCloudAt = (modelMatrix * cloudAt).xz;`);
    shader.fragmentShader = patchOnce(patchOnce(shadeSunlight(shader.fragmentShader), "#include <lights_fragment_begin>", LAMP_LIGHTS),
      "#include <shadowmap_pars_fragment>", `#include <shadowmap_pars_fragment>\n${LAMP_SHADOW}`);
    // Three rotates its five PCF taps randomly at every pixel. On the bright white tower that
    // stipples every shadow. Keep the same five bilinear taps, in a fixed pattern on this model.
    if (opts.steadyShadow) {
      const steady = patchOnce(ShaderChunk.shadowmap_pars_fragment,
        "float theta = float( sampleIndex ) * goldenAngle + phi;", "float theta = float( sampleIndex ) * goldenAngle;");
      shader.fragmentShader = patchOnce(shader.fragmentShader, "#include <shadowmap_pars_fragment>", steady);
    }
    // The beams go where the moon's light goes, so its shadows keep them out of houses and caves.
    shader.fragmentShader = patchOnce(shader.fragmentShader, "* cloudLight(vCloudAt);", "* cloudLight(vCloudAt);\n if (uBeaconLight.r > 0.0) light.color += beaconOn(vCloudAt);");
    // Its place comes from the view, which every pixel has: one more varying would cost something on every day.
    shader.fragmentShader = patchOnce(shader.fragmentShader, "#include <fog_fragment>", `#include <fog_fragment>\n${AIR_THERE} gl_FragColor.rgb = airOver(gl_FragColor.rgb, cameraPosition - vViewPosition * mat3(viewMatrix));`);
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
${AIR_PARS}
${BEACON_PARS}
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
  m.customProgramCacheKey = () => `voxel_${key}_v8`;
  cache.set(key, m);
  return m;
}

/** Gives a plain geometry one colour, which the voxels' shader reads at every corner. */
export function painted<G extends BufferGeometry>(g: G, hex: string): G {
  const n = g.getAttribute("position").count, linear = hexToLinear(hex);
  g.setAttribute("color", new BufferAttribute(Float32Array.from({ length: n * 3 }, (_, i) => linear[i % 3]!), 3));
  return g;
}

/** How much of the light each kind of glass keeps: a window's panes next to nothing, and a bottle's green glass more. */
const GLASS = { glass: 0.3, tinted: 0.55 } as const;
export type Glass = keyof typeof GLASS;
export const isGlass = (name: string | undefined): name is Glass => name !== undefined && Object.hasOwn(GLASS, name);

/** Glass: thin, a little coloured, and nothing to a shadow. */
export function glassMaterial(kind: Glass = "glass"): MeshStandardMaterial {
  const hit = cache.get(kind);
  if (hit) return hit;
  const m = voxelMaterial({ fx: false }).clone();
  const { onBeforeCompile, customProgramCacheKey } = voxelMaterial({ fx: false });
  Object.assign(m, { name: `voxel_${kind}`, transparent: true, opacity: GLASS[kind], depthWrite: false, onBeforeCompile, customProgramCacheKey });
  cache.set(kind, m);
  return m;
}

/** What the wind does to every cloth now (render/wind.ts): each wave's turn and its radians a metre, and how strong it blows. */
export const clothWave = {
  uWaves: { value: [new Vector2(0, 8.6), new Vector2(0, 14.2), new Vector2(0, 3.1)] },
  uStrength: { value: 0.5 },
};

/**
 * A cloth that hangs at x = 0 of its own frame and moves the more the farther out it is. Its shadow and the
 * shadows on it are those of the flat cloth, so that it does not darken itself between two shadow maps.
 */
export function clothMaterial(): MeshStandardMaterial {
  const hit = cache.get("cloth");
  if (hit) return hit;
  const plain = voxelMaterial({ fx: false }), m = plain.clone();
  m.name = "voxel_cloth";
  m.onBeforeCompile = (shader, renderer) => {
    plain.onBeforeCompile(shader, renderer);
    Object.assign(shader.uniforms, clothWave);
    let v = patchOnce(shader.vertexShader, "#include <common>", "#include <common>\nuniform vec2 uWaves[ 3 ];\nuniform float uStrength;");
    v = patchOnce(v, "#include <begin_vertex>", `#include <begin_vertex>
vec4 pole = modelMatrix * vec4(0.0, 0.0, 0.0, 1.0);
float apart = pole.x * 0.7 + pole.z * 1.1, far = position.x;
float wave = sin(far * uWaves[0].y - uWaves[0].x + position.y * 1.4 + apart)
  + 0.38 * sin(far * uWaves[1].y - uWaves[1].x - position.y * 2.3 + apart * 1.7)
  + 0.7 * sin(far * uWaves[2].y - uWaves[2].x + apart * 0.6);
transformed.z += 0.115 * uStrength * wave * far;
transformed.y -= (0.16 - 0.12 * uStrength) * far * far * (1.0 + 0.2 * wave);
transformed.x -= 0.05 * far;`);
    shader.vertexShader = patchOnce(v, "#include <shadowmap_vertex>", "#ifdef USE_SHADOWMAP\nworldPosition = modelMatrix * vec4(position, 1.0);\n#endif\n#include <shadowmap_vertex>");
  };
  m.customProgramCacheKey = () => "voxel_cloth_v1";
  cache.set("cloth", m);
  return m;
}

/** Paint on a board, in the light of the voxels around it. It belongs to whoever asked for it. */
export function letteringMaterial(paint: Texture): MeshStandardMaterial {
  const m = voxelMaterial({ fx: false }).clone();
  const { onBeforeCompile, customProgramCacheKey } = voxelMaterial({ fx: false });
  return Object.assign(m, { name: "voxel_lettering", map: paint, transparent: true, depthWrite: false, polygonOffset: true, polygonOffsetFactor: -1, polygonOffsetUnits: -4, onBeforeCompile, customProgramCacheKey });
}

/** A ring on the water. Each has its own, which fades as the ring goes out, and it belongs to whoever asked for it. */
export function rippleMaterial(): MeshStandardMaterial {
  const m = voxelMaterial({ fx: false }).clone();
  const { onBeforeCompile, customProgramCacheKey } = voxelMaterial({ fx: false });
  return Object.assign(m, { name: "voxel_ripple", transparent: true, depthWrite: false, onBeforeCompile, customProgramCacheKey });
}
