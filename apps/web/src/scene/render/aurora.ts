import { ClampToEdgeWrapping, GLSL3, LinearFilter, LinearMipmapLinearFilter, Mesh, OrthographicCamera, PlaneGeometry, RawShaderMaterial, type Texture, WebGLRenderTarget, type WebGLRenderer } from "three";
import { cloudUniforms } from "./clouds.ts";

/**
 * Northern lights: folded curtains of light a hundred kilometres up, over the northern sky. They are
 * worked out once a frame for a small map of that part of the sky, by going up through the air in thin
 * steps, and the sky and the water that mirrors it only read the map. A pure function of the world's time.
 */

/** Half the width of the part of the sky that they fill, and its height, in radians. */
export const LIGHTS_WIDE = 1.9, LIGHTS_HIGH = 1.05;
const WIDTH = 720, HEIGHT = 224;
/** Steps up through the lights. */
const STEPS = 72;

export const auroraUniforms = {
  /** How bright they are, or 0 for none. */
  uLights: { value: 0 },
  uLightsMap: { value: null as Texture | null },
};

/** `northernLights(ray)`: their light from a direction, linear, and `mirroredLights(ray)`: the same as still water throws it back, blurred and drawn out. */
export const LIGHTS_PARS = /* glsl */ `
uniform float uLights;
uniform sampler2D uLightsMap;
vec2 lightsAt(vec3 ray) {
  return vec2(atan(ray.x, -ray.z) / ${(2 * LIGHTS_WIDE).toFixed(4)} + 0.5, asin(clamp(ray.y, 0.0, 1.0)) / ${LIGHTS_HIGH.toFixed(4)});
}
vec3 northernLights(vec3 ray) {
  vec3 light = texture2D(uLightsMap, lightsAt(ray)).rgb;
  return light * light * uLights;
}
vec3 mirroredLights(vec3 ray) {
  vec2 at = lightsAt(ray);
  vec3 sum = vec3(0.0);
  for (int i = -2; i <= 2; i++) {
    vec3 light = textureLod(uLightsMap, at + vec2(0.0, float(i) * 0.04), 3.0).rgb;
    sum += light * light * (i == 0 ? 0.3 : i == -1 || i == 1 ? 0.22 : 0.13);
  }
  return sum * uLights;
}`;

const FRAGMENT = /* glsl */ `
precision highp float;
uniform sampler2D uCloudMap;
uniform vec4 uTime;
in vec2 vAt;
out vec4 light;
// A curtain hangs where the noise crosses its middle: long lines that fold and never end.
float curtains(vec2 p, float t) {
  vec2 bend = texture(uCloudMap, p * 0.052 + uTime.xy).rg - 0.5;
  vec2 fine = texture(uCloudMap, p * 0.19 - uTime.yx).gb - 0.5;
  vec2 q = p + 2.6 * bend + 0.5 * fine;
  float n = texture(uCloudMap, vec2(q.x * 0.034, q.y * 0.071) + uTime.zw).b - 0.5;
  // Sharp on one side and soft on the other, like a cloth against the light.
  float line = n > 0.0 ? exp(-n * 17.0) : exp(n * 52.0);
  // Fine rays along it. The bright ones reach higher.
  float rays = 0.55 * texture(uCloudMap, vec2(q.x * 0.42, q.y * 0.13) - uTime.zw * 3.0).r + 0.45 * texture(uCloudMap, vec2(q.x * 1.1, q.y * 0.21) + uTime.wz * 5.0).g;
  float shine = texture(uCloudMap, p * 0.023 - uTime.yx * 2.0).g;
  return line * exp(-t * mix(8.0, 1.6, rays)) * (0.25 + 1.5 * rays * rays) * (0.2 + 0.95 * smoothstep(0.15, 0.8, shine));
}
void main() {
  float azimuth = (vAt.x - 0.5) * ${(2 * LIGHTS_WIDE).toFixed(4)}, height = vAt.y * ${LIGHTS_HIGH.toFixed(4)};
  float up = sin(height);
  vec2 way = vec2(sin(azimuth), -cos(azimuth)) * cos(height);
  vec3 sum = vec3(0.0);
  for (int i = 0; i < ${STEPS}; i++) {
    float t = (float(i) + 0.5) / ${STEPS}.0;
    // In hundreds of kilometres, over a round earth: even at the horizon the lights end somewhere.
    float h = 1.0 + 1.35 * t * (0.35 + 0.65 * t);
    float far = sqrt(4096.0 * up * up + 128.0 * h + h * h) - 64.0 * up;
    vec3 hue = mix(vec3(0.07, 1.0, 0.36), vec3(0.05, 0.62, 0.68), smoothstep(0.12, 0.42, t));
    hue = mix(hue, vec3(0.62, 0.16, 1.0) * 1.5, smoothstep(0.3, 0.7, t));
    // A breath of pink under the green.
    hue = mix(vec3(1.0, 0.28, 0.55), hue, smoothstep(0.0, 0.09, t));
    // Of curtains behind the horizon one would see only the violet tops, like bars.
    float whole = mix(1.0, smoothstep(0.03, 0.24, vAt.y), smoothstep(0.2, 0.55, t));
    sum += hue * whole * smoothstep(0.0, 0.05, t) * (1.0 - smoothstep(0.45, 1.0, t)) * curtains(way * far + vec2(0.0, 4.0), t);
  }
  sum *= 23.0 / ${STEPS}.0;
  // They end softly at the sides, high up and in the haze over the horizon.
  float edge = smoothstep(0.0, 0.2, vAt.x) * smoothstep(1.0, 0.8, vAt.x) * smoothstep(1.0, 0.72, vAt.y) * smoothstep(0.0, 0.07, vAt.y);
  // Its root, so that eight bits are enough for the dark.
  light = vec4(sqrt(clamp(sum * edge, 0.0, 1.0)), 1.0);
}`;

const wrap = (v: number) => v - Math.floor(v);

/** How bright they are as a whole, 0.55 to 1: they come and go over minutes. */
export function lightsPulse(simMillis: number): number {
  const s = simMillis / 1000, turn = (seconds: number) => Math.sin((s % seconds) / seconds * Math.PI * 2);
  return 0.78 + 0.13 * turn(47) + 0.09 * turn(19);
}

/** Holds the map, which is there only while there are northern lights. */
export class NorthernLights {
  #target: WebGLRenderTarget | undefined;
  #quad: Mesh<PlaneGeometry, RawShaderMaterial> | undefined;
  readonly #camera = new OrthographicCamera(-1, 1, 1, -1, 0, 1);
  readonly #time = { value: [0, 0, 0, 0] };
  #drawn = NaN;

  /** Whether it holds anything on the GPU. */
  get made(): boolean {
    return this.#target !== undefined;
  }

  /** Draws the map for a moment of the world, or gives it back while `strength` is 0. */
  update(renderer: WebGLRenderer | undefined, simMillis: number, strength: number): void {
    auroraUniforms.uLights.value = strength * lightsPulse(simMillis);
    if (strength <= 0) return this.dispose();
    if (!renderer) return;
    if (!this.#target || !this.#quad) {
      this.#target = new WebGLRenderTarget(WIDTH, HEIGHT, { depthBuffer: false, generateMipmaps: true, minFilter: LinearMipmapLinearFilter, magFilter: LinearFilter, wrapS: ClampToEdgeWrapping, wrapT: ClampToEdgeWrapping });
      this.#target.texture.name = "northern lights";
      this.#quad = new Mesh(new PlaneGeometry(2, 2), new RawShaderMaterial({
        name: "northern lights", glslVersion: GLSL3, depthTest: false, depthWrite: false,
        uniforms: { uCloudMap: cloudUniforms.uCloudMap, uTime: this.#time },
        vertexShader: "in vec3 position;\nout vec2 vAt;\nvoid main() { vAt = position.xy * 0.5 + 0.5; gl_Position = vec4(position.xy, 0.0, 1.0); }",
        fragmentShader: FRAGMENT,
      }));
      this.#quad.frustumCulled = false;
      auroraUniforms.uLightsMap.value = this.#target.texture;
      this.#drawn = NaN;
    }
    if (this.#drawn === simMillis) return;
    this.#drawn = simMillis;
    // Whole tiles are left out, so every use of these below must be a whole multiple.
    const s = simMillis / 1000, t = this.#time.value;
    t[0] = wrap(s * 0.0008);
    t[1] = wrap(s * -0.0005);
    t[2] = wrap(s * 0.00065);
    t[3] = wrap(s * 0.0003);
    const before = renderer.getRenderTarget();
    renderer.setRenderTarget(this.#target);
    renderer.render(this.#quad, this.#camera);
    renderer.setRenderTarget(before);
  }

  dispose(): void {
    if (!this.#target) return;
    this.#target.dispose();
    this.#quad?.geometry.dispose();
    this.#quad?.material.dispose();
    this.#target = this.#quad = undefined;
    auroraUniforms.uLightsMap.value = null;
  }
}
