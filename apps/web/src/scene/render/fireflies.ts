import { AdditiveBlending, BufferAttribute, BufferGeometry, Points, ShaderMaterial } from "three";
import { hash3 } from "../voxel/grid.ts";
import { cellHeight, cellSurface, type TerrainData } from "../terrain/terrain-data.ts";
import { sceneUniforms } from "./materials.ts";

/**
 * Night-time fireflies over the meadow and pond: purely cosmetic, seeded,
 * animated on the GPU, invisible by day. Square sprites keep the voxel read.
 */
export interface Fireflies {
  points: Points;
  update(dt: number, night: number): void;
}

export function createFireflies(t: TerrainData, count = 70): Fireflies {
  const pos: number[] = [];
  const seed: number[] = [];
  let i = 0;
  for (let k = 0; pos.length / 3 < count && k < 20000; k++) {
    const cx = Math.floor(hash3(k, 1, 0, t.scatterSeed) * t.gridWidth);
    const cz = Math.floor(hash3(k, 2, 0, t.scatterSeed) * t.gridDepth);
    const s = cellSurface(t, cx, cz);
    if (s !== "meadow" && s !== "pond_bed" && !(s === "grass" && hash3(k, 3, 0, 1) < 0.15)) continue;
    const h = Math.max(cellHeight(t, cx, cz) * t.heightStepMeters, 0.4);
    pos.push(t.origin.x + cx + hash3(k, 4, 0, 1), h + 0.35 + hash3(k, 5, 0, 1) * 0.9, t.origin.z + cz + hash3(k, 6, 0, 1));
    seed.push(hash3(k, 7, 0, 1) * 100);
    i++;
  }
  const g = new BufferGeometry();
  g.setAttribute("position", new BufferAttribute(new Float32Array(pos), 3));
  g.setAttribute("seed", new BufferAttribute(new Float32Array(seed), 1));
  const uNight = { value: 0 };
  const mat = new ShaderMaterial({
    uniforms: { uTime: sceneUniforms.uTime, uNight: uNight },
    vertexShader: /* glsl */ `
      attribute float seed;
      uniform float uTime;
      varying float vA;
      void main() {
        vec3 p = position;
        p.x += sin(uTime * 0.35 + seed) * 0.45;
        p.z += cos(uTime * 0.29 + seed * 1.7) * 0.45;
        p.y += sin(uTime * 0.8 + seed * 2.3) * 0.12;
        vA = 0.5 + 0.5 * sin(uTime * (1.2 + fract(seed) * 1.5) + seed * 5.0);
        vec4 mv = modelViewMatrix * vec4(p, 1.0);
        gl_Position = projectionMatrix * mv;
        gl_PointSize = 4.0;
      }`,
    fragmentShader: /* glsl */ `
      uniform float uNight;
      varying float vA;
      void main() {
        float a = smoothstep(0.35, 1.0, vA) * uNight;
        if (a < 0.02) discard;
        gl_FragColor = vec4(vec3(1.0, 0.86, 0.42) * (1.2 + vA), a);
      }`,
    transparent: true,
    depthWrite: false,
    blending: AdditiveBlending,
  });
  const points = new Points(g, mat);
  points.name = "fireflies";
  points.frustumCulled = false;
  void i;
  return {
    points,
    update(_dt, night) {
      uNight.value = night;
      points.visible = night > 0.05;
    },
  };
}
