import {
  BackSide,
  BufferGeometry,
  Color,
  DoubleSide,
  Float32BufferAttribute,
  Group,
  Mesh,
  type Object3D,
  type Raycaster,
  SphereGeometry,
  SRGBColorSpace,
  ShaderMaterial,
  Uint32BufferAttribute,
  UniformsLib,
  UniformsUtils,
  Vector3,
  Vector4,
} from "three";
import { type BlockPos, CHUNK_SIZE } from "@symbios/contracts";
import type { Ground } from "../blocks/ground.ts";
import { REGION_CHUNKS } from "../blocks/mesher.ts";
import { sameSurface } from "../blocks/store.ts";
import type { BlockPublication } from "../blocks/sync.ts";
import { covered, layerTopMm, levelLayer } from "./action-contact.ts";
import { AIR_PARS, AIR_THERE, airUniforms } from "./air.ts";
import { auroraUniforms, LIGHTS_PARS } from "./aurora.ts";
import { BEACON_PARS, beaconUniforms } from "./beacon.ts";
import { CLOUD_PARS, cloudUniforms, SKY_CLOUDS } from "./clouds.ts";
import type { LightingState } from "./daylight.ts";
import { liquidLook, type LiquidLook } from "./liquid-looks.ts";
import { sceneUniforms } from "./materials.ts";
import { onFace } from "./picking.ts";
import { stormUniforms } from "./phenomena.ts";

/**
 * Flat liquid from verified bodies, and the sky dome. Water is cosmetic: a body's surface is a flat
 * quad over the top cell of each column of its region (the cell above is not the body's), at
 * min(`levelMm`, that cell's top) / 1000, unless a solid directly above covers it there. A column
 * whose top cell lies below the level's layer is capped at its cell's top: a level may stand above
 * a region's highest cells while the water waits to spread upward (W2). Quads merge per 32 m render
 * region and per body, in its liquid's look (LIQUID_LOOKS, by the anchor's material). Nothing is
 * inferred from terrain. Water has no waves, time, reflection or refraction, and neither casts nor
 * receives shadows, except the clouds'. Falls are cube particles (`falls.ts`).
 */

/** Distance, in metres, the open sea reaches past the volume. */
const HORIZON_EXTENT = 1500;

/**
 * The world's own sea floor ends at the edge of its volume, and the far sea has none: there the water lies
 * over the sky's horizon colour. On its way to the edge the sea hides its floor behind that same colour, and
 * past the edge it hides the volume's side, so no edge shows.
 */
const openSea = {
  /** The volume's footprint: least x and z, then greatest. */
  uSeaEdge: { value: new Vector4() },
  /** The sea's surface, in metres. No other water changes. */
  uSeaLevel: { value: -Infinity },
  /** Metres from the edge at which the floor is seen as it is. */
  uSeaFade: { value: 1 },
  uSeaFar: { value: new Color() },
};
/** The fade on the island. A small world's is shorter, in proportion. */
const FLOOR_FADE = 30;

export interface WaterMeshData {
  /** The source cell layer for each pair of triangles. Levels can move and holes sit below the ice. */
  readonly layers: Uint16Array;
  readonly positions: Float32Array;
  readonly normals: Float32Array;
  readonly indices: Uint32Array;
  /** One per vertex. The beam reaches only the water with open sky above it. */
  readonly exposure: Float32Array;
}

class MeshBuilder {
  readonly layers: number[] = [];
  readonly positions: number[] = [];
  readonly normals: number[] = [];
  readonly indices: number[] = [];
  readonly exposure: number[] = [];

  /** A horizontal top face at y over the rectangle [x0,x1] x [z0,z1]. */
  top(x0: number, x1: number, y: number, z0: number, z1: number, exposed = true, layer = 0): void {
    this.layers.push(layer);
    const b = this.positions.length / 3;
    const sky = exposed ? 1 : 0;
    this.exposure.push(sky, sky, sky, sky);
    this.positions.push(x0, y, z0, x0, y, z1, x1, y, z1, x1, y, z0);
    this.normals.push(0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0);
    this.indices.push(b, b + 1, b + 2, b, b + 2, b + 3);
  }

  /** The four cut sides of a hole, facing into it, from the ice at `y` down by `deep`. */
  sides(x0: number, x1: number, y: number, z0: number, z1: number, deep: number, layer: number): void {
    const corners: [number, number][] = [[x0, z0], [x1, z0], [x1, z1], [x0, z1]];
    corners.forEach(([ax, az], k) => {
      this.layers.push(layer);
      const [bx, bz] = corners[(k + 1) % 4]!;
      const b = this.positions.length / 3;
      this.exposure.push(0, 0, 0, 0);
      this.positions.push(ax, y, az, ax, y - deep, az, bx, y - deep, bz, bx, y, bz);
      for (let n = 0; n < 4; n++) this.normals.push(0, 1, 0);
      this.indices.push(b, b + 2, b + 1, b, b + 3, b + 2);
    });
  }

  get empty(): boolean {
    return this.indices.length === 0;
  }

  build(): WaterMeshData {
    return { layers: Uint16Array.from(this.layers), positions: Float32Array.from(this.positions), normals: Float32Array.from(this.normals), indices: Uint32Array.from(this.indices), exposure: Float32Array.from(this.exposure) };
  }
}

interface Layout {
  readonly ground: Ground;
  readonly bm: number;
  /** Render regions along x and z. */
  readonly regions: { readonly x: number; readonly z: number };
  /** Body id to its 1-based index in the store's list, and its liquid's slug. */
  readonly bodyIndex: ReadonlyMap<string, number>;
  readonly liquid: ReadonlyMap<string, string>;
  /** Ids of the frozen bodies, drawn in the ice look (W2.1). */
  readonly frozen: ReadonlySet<string>;
  /** Snow level (0, 1 or 2) on each frozen body's ice: that of the patch holding its anchor. */
  readonly snow: ReadonlyMap<string, 0 | 1 | 2>;
  /** The holes in the ice (ADR 0033), as cells keyed by `cellKey`. */
  readonly holes: ReadonlySet<number>;
}

const cellKey = (ground: Ground, x: number, y: number, z: number): number => {
  const { size } = ground.store.volume;
  return x + size.x * (z + size.z * y);
};
/** Added to a body's mask key for a hole in its ice. */
const HOLE = 1 << 24;
/** Keep a surface under cover separate from the open water beside it when merging rectangles. */
const ROOF = 1 << 25;
/** How far the water in a hole stands below the ice around it, in metres. */
const HOLE_DEEP = 0.12;
/** The suffix of the open water in the holes of a frozen body. */
const HOLES = "_holes";

function layoutOf(ground: Ground): Layout {
  const store = ground.store;
  const bodyIndex = new Map<string, number>();
  const liquid = new Map<string, string>();
  const frozen = new Set<string>();
  const snow = new Map<string, 0 | 1 | 2>();
  const holes = new Set<number>();
  store.water.forEach((b, i) => {
    bodyIndex.set(b.id, i + 1);
    liquid.set(b.id, store.materials[store.materialAt(b.anchor)]!);
    if (b.frozen === true) {
      frozen.add(b.id);
      snow.set(b.id, store.snowLevel(b.anchor.x, b.anchor.z));
      for (const h of b.holes ?? []) holes.add(cellKey(ground, h.x, h.y, h.z));
    }
  });
  return {
    ground,
    bm: store.volume.blockMeters,
    regions: { x: Math.ceil(store.chunkGrid.x / REGION_CHUNKS), z: Math.ceil(store.chunkGrid.z / REGION_CHUNKS) },
    bodyIndex,
    liquid,
    frozen,
    snow,
    holes,
  };
}

/**
 * Where a level draws: its layer, and whether it sits exactly at the layer's top, where a solid
 * directly above hides the cell (`covered`). A level that keeps this key keeps its cells' surface:
 * the columns whose top cell lies in or above its layer draw at the level and move in place, and
 * the capped ones, below it, keep their cells' tops.
 */
function surfaceKey(ground: Ground, levelMm: number): number {
  const layer = levelLayer(ground, levelMm);
  return 2 * layer + (levelMm === layerTopMm(ground, layer) ? 1 : 0);
}

/** Render regions of the water, keyed `rx + regions.x * rz`, as in the terrain. */
function regionOfBlock(layout: Layout, bx: number, bz: number): number {
  const span = 16 * REGION_CHUNKS;
  return Math.floor(bx / span) + layout.regions.x * Math.floor(bz / span);
}

/** The render region holding chunk `index`. */
function regionOfChunk(layout: Layout, index: number): number {
  const g = layout.ground.store.chunkGrid;
  return Math.floor((index % g.x) / REGION_CHUNKS) + layout.regions.x * Math.floor((Math.floor(index / g.x) % g.z) / REGION_CHUNKS);
}

/**
 * Top faces of one region: per block layer, a greedy merge of the top cells of each body's columns
 * (the cell above is not the body's) at min(level, the cell's top), into `out` of the body's key
 * (its 1-based index in the store's list), whether the cells are capped below the level, and
 * whether they are holes in its ice. A hole's sides go to the ice.
 */
function regionSurfaces(layout: Layout, rx: number, rz: number, out: (key: number, capped: boolean, hole: boolean) => MeshBuilder): void {
  const { ground, bm } = layout;
  const store = ground.store;
  const v = store.volume;
  const g = store.chunkGrid;
  const span = 16 * REGION_CHUNKS;
  const x0 = rx * span, z0 = rz * span;
  const w = Math.min(span, v.size.x - x0), d = Math.min(span, v.size.z - z0);
  const bodies = store.water;
  const mask = new Int32Array(w * d);
  // Per label ordinal of the Ground: the body's mask key (its 1-based index in the store's list).
  const keys = new Int32Array(ground.labelOrdinals);
  for (let ord = 1; ord < keys.length; ord++) {
    const b = ground.labelBody(ord);
    keys[ord] = b === undefined ? 0 : layout.bodyIndex.get(b.id)!;
  }
  const baseMm = Math.round(v.origin.y * 1000), blockMm = Math.round(bm * 1000);
  const layerCells = CHUNK_SIZE * CHUNK_SIZE;
  for (let cy = 0; cy < g.y; cy++) {
    let labelled = false;
    for (let cz = z0 >> 4; cz < (z0 + d) >> 4 && !labelled; cz++)
      for (let cx = x0 >> 4; cx < (x0 + w) >> 4 && !labelled; cx++) labelled = ground.waterLabels(store.chunkIndex(cx, cy, cz)) !== undefined;
    if (!labelled) continue;
    for (let ly = 0; ly < CHUNK_SIZE; ly++) {
      const by = cy * CHUNK_SIZE + ly;
      const topMm = baseMm + (by + 1) * blockMm;
      // Redundant, since the greedy merge below clears every entry it consumes, but the refactor
      // step measured the island build slower without it (16.2 against 10.5 ms on the M1 Max),
      // and no faster with each chunk's labels fetched once per chunk layer: both stay as they are.
      mask.fill(0);
      let any = false;
      // Labels are read straight from the Ground: waterAtCell per cell, without its allocations.
      for (let cz = z0 >> 4; cz < (z0 + d) >> 4; cz++) {
        for (let cx = x0 >> 4; cx < (x0 + w) >> 4; cx++) {
          const labels = ground.waterLabels(store.chunkIndex(cx, cy, cz));
          if (labels === undefined) continue;
          const highest = ground.exteriorColumns(cx, cz);
          const above = ly < CHUNK_SIZE - 1 ? labels : cy + 1 < g.y ? ground.waterLabels(store.chunkIndex(cx, cy + 1, cz)) : undefined;
          const aboveLayer = layerCells * ((ly + 1) & 15);
          for (let lz = 0; lz < CHUNK_SIZE; lz++) {
            for (let lx = 0; lx < CHUNK_SIZE; lx++) {
              const k = lx + CHUNK_SIZE * lz;
              const ord = labels[k + layerCells * ly]!;
              if (ord === 0 || keys[ord] === 0 || above?.[k + aboveLayer] === ord) continue;
              const key = keys[ord]!;
              const x = (cx << 4) + lx, z = (cz << 4) + lz;
              if (covered(ground, x, by, z, Math.min(bodies[key - 1]!.levelMm, topMm))) continue;
              const hole = layout.holes.size > 0 && layout.holes.has(cellKey(ground, x, by, z));
              mask[x - x0 + w * (z - z0)] = key | (hole ? HOLE : 0) | (highest[k]! > by ? ROOF : 0);
              any = true;
            }
          }
        }
      }
      if (!any) continue;
      for (let z = 0; z < d; z++) {
        for (let x = 0; x < w; x++) {
          const key = mask[x + w * z]!;
          if (key === 0) continue;
          let ex = x + 1;
          while (ex < w && mask[ex + w * z] === key) ex++;
          let ez = z + 1;
          grow: for (; ez < d; ez++) for (let i = x; i < ex; i++) if (mask[i + w * ez] !== key) break grow;
          for (let j = z; j < ez; j++) for (let i = x; i < ex; i++) mask[i + w * j] = 0;
          const hole = (key & HOLE) !== 0, body = key & ~(HOLE | ROOF);
          const level = bodies[body - 1]!.levelMm, y = Math.min(level, topMm) / 1000;
          const ax = v.origin.x + (x0 + x) * bm, bx = v.origin.x + (x0 + ex) * bm, az = v.origin.z + (z0 + z) * bm, bz = v.origin.z + (z0 + ez) * bm;
          out(body, level > topMm, hole).top(ax, bx, hole ? y - HOLE_DEEP : y, az, bz, (key & ROOF) === 0, by);
          if (hole) out(body, level > topMm, false).sides(ax, bx, y, az, bz, HOLE_DEEP, by);
        }
      }
    }
  }
}

/**
 * The surfaces of region `key`, per mesh name suffix: a body's ID for the columns drawn at its
 * level, its ID plus `_capped` for the columns capped at their cells' tops, and either plus
 * `_holes` for the open water in its ice. Absent when empty.
 */
function regionBodies(layout: Layout, key: number): Map<string, { readonly id: string; readonly hole: boolean; readonly data: WaterMeshData }> {
  const builders = new Map<number, MeshBuilder>();
  const rx = key % layout.regions.x, rz = Math.floor(key / layout.regions.x);
  // Builder key: 4 * body key, plus 1 when capped and 2 in a hole.
  regionSurfaces(layout, rx, rz, (k, capped, hole) => {
    const b = 4 * k + (capped ? 1 : 0) + (hole ? 2 : 0);
    return builders.get(b) ?? builders.set(b, new MeshBuilder()).get(b)!;
  });
  const out = new Map<string, { id: string; hole: boolean; data: WaterMeshData }>();
  const bodies = layout.ground.store.water;
  for (const [k, b] of builders) {
    if (b.empty) continue;
    const id = bodies[(k >> 2) - 1]!.id, hole = (k & 2) !== 0;
    out.set(`${id}${(k & 1) === 1 ? CAPPED : ""}${hole ? HOLES : ""}`, { id, hole, data: b.build() });
  }
  return out;
}

/** The suffix of a body's capped surface: its columns drawn at their cells' tops, below its level. */
const CAPPED = "_capped";

/**
 * The surfaces of every render region, every body's merged, keyed `rx + regionsX * rz`; regions
 * without water are absent.
 */
export function waterRegions(ground: Ground): Map<number, WaterMeshData> {
  const layout = layoutOf(ground);
  const out = new Map<number, WaterMeshData>();
  for (let key = 0; key < layout.regions.x * layout.regions.z; key++) {
    const b = new MeshBuilder();
    regionSurfaces(layout, key % layout.regions.x, Math.floor(key / layout.regions.x), () => b);
    if (!b.empty) out.set(key, b.build());
  }
  return out;
}

/** The open sea past the volume's footprint at the sea body's level, or undefined without a sea. */
export function waterHorizon(ground: Ground): WaterMeshData | undefined {
  const sea = ground.store.water.find((b) => b.kind === "sea");
  if (!sea) return undefined;
  const v = ground.store.volume;
  const y = sea.levelMm / 1000;
  const minX = v.origin.x, maxX = v.origin.x + v.size.x * v.blockMeters;
  const minZ = v.origin.z, maxZ = v.origin.z + v.size.z * v.blockMeters;
  const e = HORIZON_EXTENT;
  const b = new MeshBuilder();
  b.top(minX - e, maxX + e, y, minZ - e, minZ);
  b.top(minX - e, maxX + e, y, maxZ, maxZ + e);
  b.top(minX - e, minX, y, minZ, maxZ);
  b.top(maxX, maxX + e, y, minZ, maxZ);
  return b.build();
}

const WATER_VERT = /* glsl */ `
attribute float exposure;
varying vec3 vAt;
varying float vExposure;
#include <common>
#include <fog_pars_vertex>
#include <logdepthbuf_pars_vertex>
void main() {
  vExposure = exposure;
  vAt = (modelMatrix * vec4(position, 1.0)).xyz;
  vec4 mvPosition = modelViewMatrix * vec4(position, 1.0);
  gl_Position = projectionMatrix * mvPosition;
  #include <logdepthbuf_vertex>
  #include <fog_vertex>
}`;

// Flat, translucent, in the light daylight.ts gives it. A cloud's shadow is half as deep as on the ground.
const WATER_FRAG = /* glsl */ `
uniform vec3 uColor;
uniform float uOpacity;
uniform vec3 uLight;
uniform vec4 uSeaEdge;
uniform float uSeaLevel;
uniform float uSeaFade;
uniform vec3 uSeaFar;
varying vec3 vAt;
varying float vExposure;
#include <common>
${CLOUD_PARS}
${AIR_PARS}
${LIGHTS_PARS}
${BEACON_PARS}
#include <fog_pars_fragment>
#include <logdepthbuf_pars_fragment>
void main() {
  #include <logdepthbuf_fragment>
  gl_FragColor = vec4(uColor * uLight * mix(1.0, cloudLight(vAt.xz), 0.5), uOpacity);
  // The one thing that water mirrors, drawn out toward the eye as on a surface that is never quite still.
  if (uLights > 0.0 && !isOrthographic) {
    vec3 up = normalize(vAt - cameraPosition) * vec3(1.0, -1.0, 1.0);
    gl_FragColor.rgb += mirroredLights(up) * (0.3 + 0.5 * pow(1.0 - clamp(up.y, 0.0, 1.0), 4.0));
  }
  // The beam passes over every exposed surface, including the lake and the ponds.
  if (uBeaconLight.r > 0.0 && vExposure > 0.5) gl_FragColor.rgb += beaconOn(vAt.xz) * (0.07 * uColor + 0.022);
  #include <tonemapping_fragment>
  #include <colorspace_fragment>
  #include <fog_fragment>
  if (abs(vAt.y - uSeaLevel) < 0.01) {
    vec4 off = vec4(vAt.xz - uSeaEdge.xy, uSeaEdge.zw - vAt.xz);
    vec2 shows = smoothstep(0.07 * uSeaFade, uSeaFade, min(off.xy, off.zw));
    float hides = 1.0 - shows.x * shows.y;
    // This water over the horizon's colour, as the sky is drawn, over what little is still seen of the floor.
    vec3 horizon = uSeaFar;
    #if defined( TONE_MAPPING )
      horizon = toneMapping(horizon);
    #endif
    horizon = linearToOutputTexel(vec4(horizon, 1.0)).rgb;
    float a = gl_FragColor.a, covers = 1.0 - (1.0 - a) * (1.0 - hides);
    gl_FragColor = vec4((gl_FragColor.rgb * a + horizon * (1.0 - a) * hides) / covers, covers);
  }
  ${AIR_THERE} gl_FragColor.rgb = airOver(gl_FragColor.rgb, vAt);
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
uniform vec3 uCloudLit;
uniform vec3 uCloudShade;
uniform float uOvercast;
uniform vec4 uFlash;
uniform float uStorm;
uniform vec2 uCloudDrift[3];
varying vec3 vDir;
${SKY_CLOUDS}
${AIR_PARS}
${LIGHTS_PARS}
float hash3(vec3 p) { return fract(sin(dot(p, vec3(12.9898, 78.233, 37.719))) * 43758.5453); }
void main() {
  vec3 d = normalize(vDir);
  float h = clamp(d.y, -0.2, 1.0);
  vec3 c = mix(uHorizon, uZenith, smoothstep(-0.05, 0.6, h));
  float sd = max(dot(d, uSunDir), 0.0);
  c += uSunColor * (pow(sd, 400.0) * 3.0 + pow(sd, 12.0) * 0.25) * (1.0 - uNight) * (1.0 - uOvercast);
  vec3 g = floor(d * 220.0);
  float star = step(0.9965, hash3(g)) * smoothstep(0.05, 0.4, d.y) * uNight * (1.0 - uOvercast);
  c += vec3(star) * (0.6 + 0.4 * hash3(g + 1.0));
  if (uLights > 0.0) c += northernLights(d);
  vec2 cloud = skyClouds(d);
  c = mix(c, mix(uCloudShade, uCloudLit, cloud.x), cloud.y);
  // The underside of a thunderstorm: heavy folds, which a flash lights from within.
  if (uStorm > 0.0) {
    vec2 over = d.xz / (max(d.y, 0.0) + 0.16);
    float folds = 0.6 * texture2D(uCloudMap, over * 0.045 + uCloudDrift[1]).g + 0.4 * texture2D(uCloudMap, over * 0.13 + uCloudDrift[1] * 2.0).r;
    float rises = smoothstep(0.0, 0.16, d.y);
    c *= 1.0 + uStorm * (0.52 * (folds - 0.62)) * (0.35 + 0.65 * rises);
    if (uFlash.w > 0.0) {
      float near = max(dot(d, uFlash.xyz), 0.0);
      float light = 0.05 + 0.16 * pow(near, 5.0) + 0.42 * pow(near, 40.0);
      c += vec3(0.6, 0.66, 1.0) * uFlash.w * light * mix(0.3, 1.5, smoothstep(0.32, 0.78, folds)) * (1.0 - 0.45 * uNight);
    }
  }
  gl_FragColor = vec4(c, 1.0);
  #include <tonemapping_fragment>
  #include <colorspace_fragment>
  ${AIR_THERE} gl_FragColor.rgb = airSky(gl_FragColor.rgb, d);
}`;

export interface WaterStats {
  /** Render regions rebuilt in the last apply. */
  regionsBuilt: number;
  /** Surface meshes the last apply moved in place: a level that changed within its layer. */
  moved: number;
  /** Meshes now in the scene, the horizon included. */
  meshes: number;
}

export interface WaterRig {
  /** The surface meshes and the horizon; add this to the scene. */
  readonly group: Group;
  readonly sky: Mesh;
  /** Water's material: every surface of a water body and the horizon use it. */
  readonly material: ShaderMaterial;
  readonly stats: WaterStats;
  /** First visible liquid or ice cell. The sea drawn past the volume has no block address. */
  pick(ray: Raycaster, maxDistance?: number): { target: BlockPos | "sea"; distance: number } | undefined;
  /**
   * Draws the verified bodies of `ground`, one mesh per render region and body, each in its
   * liquid's look. With no publication, or a baseline or a publication that does not follow the
   * last applied Ground's store, or a Ground that was not labelled incrementally, everything is
   * rebuilt. Otherwise (plan 5, V2):
   *
   * - a written cell whose material changed rebuilds its region (without the cells, a changed
   *   chunk rebuilds its region);
   * - a body that froze or thawed rebuilds every region it is labelled in, in its other look;
   * - a body whose surface did not change (`sameSurface`: a volume, inflow, anchor or pending
   *   change) rebuilds nothing;
   * - a body whose level moved within its layer moves its meshes in place, by the level's change;
   * - any other changed body (a new layer, added or removed) rebuilds every region it was or is
   *   labelled in;
   * - the horizon is rebuilt only when the sea's level did.
   *
   * A rebuilt region swaps only the meshes whose geometry changed.
   */
  apply(ground: Ground, publication?: Pick<BlockPublication, "kind" | "store" | "previous" | "changedChunks" | "changedBodies" | "changedCells">): void;
  update(l: LightingState): void;
  dispose(): void;
}

function sameData(a: WaterMeshData, b: WaterMeshData): boolean {
  const eq = (p: ArrayLike<number>, q: ArrayLike<number>): boolean => {
    if (p.length !== q.length) return false;
    for (let i = 0; i < p.length; i++) if (p[i] !== q[i]) return false;
    return true;
  };
  return eq(a.positions, b.positions) && eq(a.indices, b.indices) && eq(a.exposure, b.exposure) && eq(a.layers, b.layers);
}

function liquidMaterial(look: LiquidLook): ShaderMaterial {
  return new ShaderMaterial({
    fog: true,
    uniforms: {
      ...UniformsUtils.clone(UniformsLib.fog),
      uColor: { value: new Color().setRGB(look.color[0] / 255, look.color[1] / 255, look.color[2] / 255, SRGBColorSpace) },
      uOpacity: { value: look.opacity },
      uLight: { value: new Color(0, 0, 0) },
      ...openSea,
      ...cloudUniforms,
      ...beaconUniforms,
      ...airUniforms,
      ...auroraUniforms,
    },
    vertexShader: WATER_VERT,
    fragmentShader: WATER_FRAG,
    transparent: true,
    depthWrite: false,
    side: DoubleSide,
  });
}

/**
 * One drawn surface: a body's mesh in one region, built at `builtMm` and moved since by its offset;
 * a capped surface never moves.
 */
interface Surface {
  readonly id: string;
  readonly mesh: Mesh;
  readonly data: WaterMeshData;
  readonly builtMm: number;
}

export function createWater(): WaterRig {
  // One material per liquid, made on first use from its look; an unknown liquid throws (I33).
  const materials = new Map<string, ShaderMaterial>();
  const materialFor = (slug: string, frozen = false, snow: 0 | 1 | 2 = 0): ShaderMaterial => {
    const key = frozen ? `${slug}\u0000ice${snow}` : slug;
    let m = materials.get(key);
    if (m === undefined) {
      m = liquidMaterial(liquidLook(slug, frozen, snow));
      materials.set(key, m);
    }
    return m;
  };
  const material = materialFor("water");
  const group = new Group();
  group.name = "water";
  /** Region key, then the surface's name suffix (a body ID, or a body ID plus `_capped`). */
  const regions = new Map<number, Map<string, Surface>>();
  let horizon: Mesh | undefined;
  const layers = new WeakMap<Object3D, Uint16Array>();
  let applied: Ground | undefined;
  const stats: WaterStats = { regionsBuilt: 0, moved: 0, meshes: 0 };

  const make = (data: WaterMeshData, name: string, m: ShaderMaterial): Mesh => {
    const g = new BufferGeometry();
    g.setAttribute("position", new Float32BufferAttribute(data.positions, 3));
    g.setAttribute("normal", new Float32BufferAttribute(data.normals, 3));
    g.setAttribute("exposure", new Float32BufferAttribute(data.exposure, 1));
    g.setIndex(new Uint32BufferAttribute(data.indices, 1));
    const mesh = new Mesh(g, m);
    layers.set(mesh, data.layers);
    mesh.name = name;
    mesh.renderOrder = 1;
    mesh.castShadow = false;
    mesh.receiveShadow = false;
    mesh.frustumCulled = name !== "water_horizon";
    return mesh;
  };
  const drop = (m: Mesh): void => {
    group.remove(m);
    m.geometry.dispose();
  };
  const setHorizon = (ground: Ground): void => {
    if (horizon) drop(horizon);
    const sea = ground.store.water.find((b) => b.kind === "sea");
    const data = waterHorizon(ground);
    horizon = data && sea && make(data, "water_horizon", materialFor(ground.store.materials[ground.store.materialAt(sea.anchor)]!));
    if (horizon) group.add(horizon);
  };
  /** Rebuilds region `key`: a body's mesh whose geometry is unchanged is kept, with no offset. */
  const rebuild = (layout: Layout, key: number): void => {
    const fresh = regionBodies(layout, key);
    const current = regions.get(key) ?? new Map<string, Surface>();
    for (const [id, s] of current) {
      if (fresh.has(id)) continue;
      drop(s.mesh);
      current.delete(id);
    }
    const store = layout.ground.store;
    for (const [name, { id, hole, data }] of fresh) {
      const builtMm = store.water[layout.bodyIndex.get(id)! - 1]!.levelMm;
      const m = materialFor(layout.liquid.get(id)!, layout.frozen.has(id) && !hole, layout.snow.get(id) ?? 0);
      const old = current.get(name);
      if (old && old.mesh.material === m && sameData(old.data, data)) {
        old.mesh.position.y = 0;
        current.set(name, { ...old, builtMm });
        continue;
      }
      if (old) drop(old.mesh);
      const mesh = make(data, `water_region_${key}_${name}`, m);
      group.add(mesh);
      current.set(name, { id, mesh, data, builtMm });
    }
    if (current.size > 0) regions.set(key, current);
    else regions.delete(key);
  };

  const skyMat = new ShaderMaterial({
    uniforms: {
      uZenith: { value: new Color() },
      uHorizon: { value: new Color() },
      uSunDir: { value: new Vector3(0, 1, 0) },
      uSunColor: { value: new Color() },
      uNight: sceneUniforms.uNight,
      uOvercast: { value: 0 },
      uCloudLit: { value: new Color() },
      uCloudShade: { value: new Color() },
      ...cloudUniforms,
      ...airUniforms,
      ...auroraUniforms,
      ...stormUniforms,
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

  return {
    group,
    sky,
    material,
    stats,
    pick(ray, maxDistance = Infinity) {
      if (!applied || !group.visible) return undefined;
      const [hit] = ray.intersectObjects(group.children.filter(m => m.visible), false);
      if (!hit || hit.distance > maxDistance || !hit.face || hit.faceIndex == null) return undefined;
      const { object, distance, face } = hit;
      if (object === horizon) return { target: "sea", distance };
      const y = layers.get(object)?.[Math.floor(hit.faceIndex / 2)];
      if (y === undefined) return undefined;
      const { origin, blockMeters: b } = applied.store.volume;
      const point = onFace(hit);
      // The four inner edges of an ice hole are drawn by the same cell as its open water.
      const x = Math.floor((point.x - origin.x) / b - face.normal.x * 1e-4);
      const z = Math.floor((point.z - origin.z) / b - face.normal.z * 1e-4);
      const target = { x, y, z };
      return applied.waterAtCell(target) ? { target, distance } : undefined;
    },
    apply(ground, publication) {
      const layout = layoutOf(ground);
      const before = applied;
      const count = layout.regions.x * layout.regions.z;
      let moved = 0;
      // A Ground that was not labelled incrementally (a full build, or the fallback when the edit
      // pass gave up) reports no relabelled chunks: any part may have moved between bodies.
      if (
        publication === undefined || before === undefined || publication.kind === "baseline" ||
        publication.previous !== before.store || publication.store !== ground.store || !ground.stats.incremental
      ) {
        for (const [key, bodies] of [...regions]) {
          if (key < count) continue;
          for (const s of bodies.values()) drop(s.mesh);
          regions.delete(key);
        }
        for (let key = 0; key < count; key++) rebuild(layout, key);
        stats.regionsBuilt = count;
        setHorizon(ground);
      } else {
        const prev = before.store;
        const next = ground.store;
        const touched = new Set<number>();
        let sea = false;
        if (publication.changedCells !== undefined) {
          for (const p of publication.changedCells) if (prev.materialAt(p) !== next.materialAt(p)) touched.add(regionOfBlock(layout, p.x, p.z));
        } else for (const c of publication.changedChunks) touched.add(regionOfChunk(layout, c));
        const shift: { id: string; levelMm: number }[] = [];
        // Chunks whose labels the Ground's incremental pass (`#follow` or `#relabel`) wrote: a cut-off
        // part relabelled between two bodies whose surfaces did not change still changes which mesh
        // draws it (T10 M8, the final residual).
        for (const c of ground.relabelledChunks) touched.add(regionOfChunk(layout, c));
        // A frozen pool whose anchor's patch gained, lost or changed its snow is redrawn in the ice
        // look that level gives it, wherever the pool lies.
        const dusted = layout.frozen.size === 0 ? [] : [...layout.frozen].filter((id) => {
          const a = prev.waterBody(id), b = next.waterBody(id);
          return a !== undefined && b !== undefined && prev.snowLevel(a.anchor.x, a.anchor.z) !== next.snowLevel(b.anchor.x, b.anchor.z);
        });
        for (const id of dusted) {
          for (const c of before.bodyChunks(id)) touched.add(regionOfChunk(layout, c));
          for (const c of ground.bodyChunks(id)) touched.add(regionOfChunk(layout, c));
          for (const [key, surfaces] of regions) for (const s of surfaces.values()) if (s.id === id) touched.add(key);
        }
        for (const id of publication.changedBodies) {
          const a = prev.waterBody(id), b = next.waterBody(id);
          if (a !== undefined && b !== undefined && sameSurface(a, b)) continue;
          if ((a?.kind === "sea" || b?.kind === "sea") && a?.levelMm !== b?.levelMm) sea = true;
          // A body that froze or thawed is redrawn in its other look, wherever its level is, and
          // one with holes in its ice whenever it changes.
          const iced = a !== undefined && b !== undefined && ((a.frozen === true) !== (b.frozen === true) || a.holes !== undefined || b.holes !== undefined);
          if (a !== undefined && b !== undefined && !iced) {
            if (a.levelMm === b.levelMm) continue; // its falls only, which falls.ts draws
            if (surfaceKey(ground, a.levelMm) === surfaceKey(ground, b.levelMm)) {
              shift.push({ id, levelMm: b.levelMm });
              continue;
            }
          }
          for (const c of before.bodyChunks(id)) touched.add(regionOfChunk(layout, c));
          for (const c of ground.bodyChunks(id)) touched.add(regionOfChunk(layout, c));
          for (const [key, surfaces] of regions) for (const s of surfaces.values()) if (s.id === id) touched.add(key);
        }
        for (const key of touched) rebuild(layout, key);
        for (const { id, levelMm } of shift) {
          for (const [key, surfaces] of regions) {
            const s = surfaces.get(id); // the body's surface at its level; its capped one stays
            if (s === undefined || touched.has(key)) continue;
            s.mesh.position.y = (levelMm - s.builtMm) / 1000;
            moved++;
          }
        }
        stats.regionsBuilt = touched.size;
        if (sea) setHorizon(ground);
      }
      const { origin, size, blockMeters } = ground.store.volume, width = size.x * blockMeters, depth = size.z * blockMeters;
      openSea.uSeaEdge.value.set(origin.x, origin.z, origin.x + width, origin.z + depth);
      openSea.uSeaFade.value = Math.min(FLOOR_FADE, 0.12 * Math.min(width, depth));
      openSea.uSeaLevel.value = (ground.store.water.find((b) => b.kind === "sea")?.levelMm ?? -Infinity) / 1000;
      applied = ground;
      stats.moved = moved;
      stats.meshes = group.children.length;
    },
    update(l) {
      for (const m of materials.values()) (m.uniforms.uLight!.value as Color).setRGB(...l.waterLight);
      (skyMat.uniforms.uZenith!.value as Color).setRGB(...l.skyZenith, SRGBColorSpace);
      (skyMat.uniforms.uHorizon!.value as Color).setRGB(...l.skyHorizon, SRGBColorSpace);
      openSea.uSeaFar.value.copy(skyMat.uniforms.uHorizon!.value as Color);
      (skyMat.uniforms.uSunDir!.value as Vector3).set(...l.sunDir);
      (skyMat.uniforms.uSunColor!.value as Color).setRGB(...l.keyColor, SRGBColorSpace);
      (skyMat.uniforms.uCloudLit!.value as Color).setRGB(...l.cloudLit, SRGBColorSpace);
      (skyMat.uniforms.uCloudShade!.value as Color).setRGB(...l.cloudShade, SRGBColorSpace);
      skyMat.uniforms.uOvercast!.value = l.overcast;
    },
    dispose() {
      for (const bodies of regions.values()) for (const { mesh } of bodies.values()) mesh.geometry.dispose();
      regions.clear();
      horizon?.geometry.dispose();
      for (const m of materials.values()) m.dispose();
      skyMat.dispose();
      sky.geometry.dispose();
    },
  };
}
