import { AdditiveBlending, BufferAttribute, BufferGeometry, Points, ShaderMaterial } from "three";
import type { Ground } from "../blocks/ground.ts";
import { hash3 } from "../voxel/grid.ts";
import { sceneUniforms } from "./materials.ts";

/**
 * Night-time fireflies over the meadow and pond: purely cosmetic, seeded by the
 * exported scatterSeed over the volume's footprint, animated on the GPU,
 * invisible by day. Square sprites keep the voxel read. Each hovers over the
 * exterior block top (Ground.exterior), or over the local water level where a
 * pond covers its bed.
 */
export interface Fireflies {
  points: Points;
  update(dt: number, night: number): void;
  dispose(): void;
}

export function createFireflies(ground: Ground, count = 70): Fireflies {
  const store = ground.store;
  const v = store.volume;
  const seedBase = store.scatterSeed;
  const widthX = v.size.x * v.blockMeters;
  const widthZ = v.size.z * v.blockMeters;
  const pos: number[] = [];
  const seed: number[] = [];
  for (let k = 0; pos.length / 3 < count && k < 20000; k++) {
    // One-metre cells over the volume's footprint, a random point inside each.
    const x = v.origin.x + Math.floor(hash3(k, 1, 0, seedBase) * widthX) + hash3(k, 4, 0, 1);
    const z = v.origin.z + Math.floor(hash3(k, 2, 0, seedBase) * widthZ) + hash3(k, 6, 0, 1);
    const top = ground.exterior(x, z);
    if (top === undefined) continue;
    const s = store.materials[top.material];
    if (s !== "meadow_grass" && s !== "pond_bed" && !(s === "grass" && hash3(k, 3, 0, 1) < 0.15)) continue;
    const pond = ground.waterAtCell({ x: top.block.x, y: top.block.y + 1, z: top.block.z });
    const h = Math.max(top.topY, pond === undefined ? -Infinity : pond.levelMm / 1000);
    pos.push(x, h + 0.35 + hash3(k, 5, 0, 1) * 0.9, z);
    seed.push(hash3(k, 7, 0, 1) * 100);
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
  return {
    points,
    update(_dt, night) {
      uNight.value = night;
      points.visible = night > 0.05;
    },
    dispose() {
      points.removeFromParent();
      g.dispose();
      mat.dispose();
    },
  };
}
