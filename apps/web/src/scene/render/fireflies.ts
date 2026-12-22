import { CHUNK_SIZE } from "@symbios/contracts";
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
  /** `height` is the picture's, in device pixels: a firefly keeps its size in the world. */
  update(dt: number, night: number, height: number): void;
  /**
   * Follows an edit of the ground: the fireflies over the columns of the changed chunks, and of
   * the chunks each changed body labels in `ground` or labelled in the Ground they last followed (a
   * level that moved without a cell, plan 5, V2; a body a merge removed, whose cells the survivor
   * took), take their height from `ground`, at the same place and hover; every other one stays.
   * None is added or removed (a column with no top left keeps its height).
   */
  reground(ground: Ground, changedChunks: readonly number[], changedBodies: readonly string[]): void;
  dispose(): void;
}

/** Hover height over the exterior top at (x, z), or over the water covering it; undefined without a top. */
function groundUnder(ground: Ground, x: number, z: number): { top: NonNullable<ReturnType<Ground["exterior"]>>; height: number } | undefined {
  const top = ground.exterior(x, z);
  if (top === undefined) return undefined;
  const pond = ground.waterAtCell({ x: top.block.x, y: top.block.y + 1, z: top.block.z });
  return { top, height: Math.max(top.topY, pond === undefined ? -Infinity : pond.levelMm / 1000) };
}

export function createFireflies(ground: Ground, count = 70): Fireflies {
  const store = ground.store;
  const v = store.volume;
  const seedBase = store.scatterSeed;
  const widthX = v.size.x * v.blockMeters;
  const widthZ = v.size.z * v.blockMeters;
  const pos: number[] = [];
  const seed: number[] = [];
  /** Each firefly's place (x, z, exact) and hover above its ground. */
  const place: number[] = [];
  const hover: number[] = [];
  for (let k = 0; pos.length / 3 < count && k < 20000; k++) {
    // One-metre cells over the volume's footprint, a random point inside each.
    const x = v.origin.x + Math.floor(hash3(k, 1, 0, seedBase) * widthX) + hash3(k, 4, 0, 1);
    const z = v.origin.z + Math.floor(hash3(k, 2, 0, seedBase) * widthZ) + hash3(k, 6, 0, 1);
    const under = groundUnder(ground, x, z);
    if (under === undefined) continue;
    const s = store.materials[under.top.material];
    if (s !== "meadow_grass" && s !== "pond_bed" && !(s === "grass" && hash3(k, 3, 0, 1) < 0.15)) continue;
    place.push(x, z);
    hover.push(0.35 + hash3(k, 5, 0, 1) * 0.9);
    pos.push(x, under.height + hover.at(-1)!, z);
    seed.push(hash3(k, 7, 0, 1) * 100);
  }
  const g = new BufferGeometry();
  g.setAttribute("position", new BufferAttribute(new Float32Array(pos), 3));
  g.setAttribute("seed", new BufferAttribute(new Float32Array(seed), 1));
  const uNight = { value: 0 };
  const uHeight = { value: 1080 };
  const mat = new ShaderMaterial({
    uniforms: { uTime: sceneUniforms.uTime, uNight, uHeight },
    vertexShader: /* glsl */ `
      attribute float seed;
      uniform float uTime;
      uniform float uHeight;
      varying float vA;
      varying float vFar;
      void main() {
        vec3 p = position;
        p.x += sin(uTime * 0.35 + seed) * 0.45;
        p.z += cos(uTime * 0.29 + seed * 1.7) * 0.45;
        p.y += sin(uTime * 0.8 + seed * 2.3) * 0.12;
        vA = 0.5 + 0.5 * sin(uTime * (1.2 + fract(seed) * 1.5) + seed * 5.0);
        vec4 mv = modelViewMatrix * vec4(p, 1.0);
        gl_Position = projectionMatrix * mv;
        // Nine centimetres wide, a voxel and a half. From afar, where that is less than a pixel and a half, it dims instead.
        float size = 0.09 * projectionMatrix[1][1] * 0.5 * uHeight / gl_Position.w;
        gl_PointSize = max(1.5, size);
        vFar = min(1.0, size / 1.5);
      }`,
    fragmentShader: /* glsl */ `
      uniform float uNight;
      varying float vA;
      varying float vFar;
      void main() {
        float a = smoothstep(0.35, 1.0, vA) * uNight * vFar;
        if (a < 0.02) discard;
        gl_FragColor = vec4(vec3(1.0, 0.78, 0.3) * (0.7 + 0.5 * vA), a);
      }`,
    transparent: true,
    depthWrite: false,
    blending: AdditiveBlending,
  });
  const points = new Points(g, mat);
  points.name = "fireflies";
  points.frustumCulled = false;
  const position = g.getAttribute("position") as BufferAttribute;
  /** The Ground the fireflies stand on: a removed body's chunks are known only to it. */
  let current = ground;
  return {
    points,
    update(_dt, night, height) {
      uNight.value = night;
      uHeight.value = height;
      points.visible = night > 0.05;
    },
    reground(next, changedChunks, changedBodies) {
      const nv = next.store.volume;
      const grid = next.store.chunkGrid;
      const before = current;
      current = next;
      const columns = new Set(changedChunks.map((i) => i % (grid.x * grid.z)));
      for (const id of changedBodies) {
        for (const i of before.bodyChunks(id)) columns.add(i % (grid.x * grid.z));
        for (const i of next.bodyChunks(id)) columns.add(i % (grid.x * grid.z));
      }
      if (columns.size === 0) return;
      let moved = false;
      for (let i = 0; i < hover.length; i++) {
        const x = place[2 * i]!;
        const z = place[2 * i + 1]!;
        const cx = Math.floor((x - nv.origin.x) / nv.blockMeters / CHUNK_SIZE);
        const cz = Math.floor((z - nv.origin.z) / nv.blockMeters / CHUNK_SIZE);
        if (!columns.has(cx + grid.x * cz)) continue;
        const under = groundUnder(next, x, z);
        if (under === undefined) continue;
        position.setY(i, under.height + hover[i]!);
        moved = true;
      }
      if (moved) position.needsUpdate = true;
    },
    dispose() {
      points.removeFromParent();
      g.dispose();
      mat.dispose();
    },
  };
}
