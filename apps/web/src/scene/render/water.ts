import {
  BackSide,
  BufferGeometry,
  Color,
  DoubleSide,
  Float32BufferAttribute,
  Group,
  Mesh,
  SphereGeometry,
  SRGBColorSpace,
  ShaderMaterial,
  Uint32BufferAttribute,
  UniformsLib,
  UniformsUtils,
  Vector3,
} from "three";
import { CHUNK_SIZE } from "@symbios/contracts";
import type { Ground } from "../blocks/ground.ts";
import { REGION_CHUNKS } from "../blocks/mesher.ts";
import { sameSurface } from "../blocks/store.ts";
import type { BlockPublication } from "../blocks/sync.ts";
import { covered, levelLayer } from "./action-contact.ts";
import type { LightingState } from "./daylight.ts";
import { liquidLook, type LiquidLook } from "./liquid-looks.ts";
import { sceneUniforms } from "./materials.ts";

/**
 * Flat liquid from verified bodies, and the sky dome. Water is cosmetic: a body's surface is a flat
 * quad set at `levelMm / 1000` over the cells of its region that hold the level, merged per 32 m
 * render region and per body, in its liquid's look (LIQUID_LOOKS, by the anchor's material).
 * Nothing is inferred from terrain. Water has no waves, time, reflection or refraction, and
 * neither casts nor receives shadows. Falls are static sheets at the authored lip.
 */

/** Distance, in metres, the open sea reaches past the volume. */
const HORIZON_EXTENT = 1500;

export interface WaterMeshData {
  readonly positions: Float32Array;
  readonly normals: Float32Array;
  readonly indices: Uint32Array;
}

class MeshBuilder {
  readonly positions: number[] = [];
  readonly normals: number[] = [];
  readonly indices: number[] = [];

  /** A rectangle given by four corners in order around its edge, all sharing one normal. */
  quad(c: readonly (readonly [number, number, number])[], n: readonly [number, number, number]): void {
    const b = this.positions.length / 3;
    for (const p of c) {
      this.positions.push(p[0], p[1], p[2]);
      this.normals.push(n[0], n[1], n[2]);
    }
    this.indices.push(b, b + 1, b + 2, b, b + 2, b + 3);
  }

  /** A horizontal top face at y over the rectangle [x0,x1] x [z0,z1]. */
  top(x0: number, x1: number, y: number, z0: number, z1: number): void {
    this.quad([[x0, y, z0], [x0, y, z1], [x1, y, z1], [x1, y, z0]], [0, 1, 0]);
  }

  get empty(): boolean {
    return this.indices.length === 0;
  }

  build(): WaterMeshData {
    return { positions: Float32Array.from(this.positions), normals: Float32Array.from(this.normals), indices: Uint32Array.from(this.indices) };
  }
}

interface Layout {
  readonly ground: Ground;
  readonly bm: number;
  /** Render regions along x and z. */
  readonly regions: { readonly x: number; readonly z: number };
  /** Distinct block layers that hold a body's level, ascending. */
  readonly layers: readonly number[];
  /** Body id to its 1-based index in the store's list, the layer of its level, and its liquid's slug. */
  readonly bodyIndex: ReadonlyMap<string, number>;
  readonly bodyLayer: ReadonlyMap<string, number>;
  readonly liquid: ReadonlyMap<string, string>;
}

function layoutOf(ground: Ground): Layout {
  const store = ground.store;
  const bodyIndex = new Map<string, number>();
  const bodyLayer = new Map<string, number>();
  const liquid = new Map<string, string>();
  const layers = new Set<number>();
  store.water.forEach((b, i) => {
    bodyIndex.set(b.id, i + 1);
    const layer = levelLayer(ground, b.levelMm);
    bodyLayer.set(b.id, layer);
    liquid.set(b.id, store.materials[store.materialAt(b.anchor)]!);
    if (layer >= 0 && layer < store.volume.size.y) layers.add(layer);
  });
  return {
    ground,
    bm: store.volume.blockMeters,
    regions: { x: Math.ceil(store.chunkGrid.x / REGION_CHUNKS), z: Math.ceil(store.chunkGrid.z / REGION_CHUNKS) },
    layers: [...layers].sort((a, b) => a - b),
    bodyIndex,
    bodyLayer,
    liquid,
  };
}

/**
 * Where a level draws: its layer, and whether it sits exactly at the layer's top, where a solid
 * directly above hides the cell (`covered`). A level that keeps this key keeps its cells' surface,
 * so its meshes can move in place.
 */
function surfaceKey(ground: Ground, levelMm: number): number {
  const v = ground.store.volume;
  const layer = levelLayer(ground, levelMm);
  const top = Math.round(v.origin.y * 1000) + (layer + 1) * Math.round(v.blockMeters * 1000);
  return 2 * layer + (levelMm === top ? 1 : 0);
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
 * Top faces of one region: per layer, a greedy merge of the cells holding a body's exposed level,
 * into `out` of the body's key (its 1-based index in the store's list).
 */
function regionSurfaces(layout: Layout, rx: number, rz: number, out: (key: number) => MeshBuilder): void {
  const { ground, bm } = layout;
  const store = ground.store;
  const v = store.volume;
  const span = 16 * REGION_CHUNKS;
  const x0 = rx * span, z0 = rz * span;
  const w = Math.min(span, v.size.x - x0), d = Math.min(span, v.size.z - z0);
  const bodies = store.water;
  const mask = new Int32Array(w * d);
  // Per label ordinal of the Ground: the body's mask key (its 1-based index in the store's list)
  // when its level lies in the layer, else 0.
  const keys = new Int32Array(ground.labelOrdinals);
  for (const by of layout.layers) {
    mask.fill(0);
    let any = false;
    for (let ord = 1; ord < keys.length; ord++) {
      const b = ground.labelBody(ord);
      keys[ord] = b !== undefined && layout.bodyLayer.get(b.id) === by ? layout.bodyIndex.get(b.id)! : 0;
    }
    // Labels are read straight from the Ground: waterAtCell per cell, without its allocations.
    const layer = CHUNK_SIZE * CHUNK_SIZE * (by & 15);
    for (let cz = z0 >> 4; cz < (z0 + d) >> 4; cz++) {
      for (let cx = x0 >> 4; cx < (x0 + w) >> 4; cx++) {
        const labels = ground.waterLabels(store.chunkIndex(cx, by >> 4, cz));
        if (labels === undefined) continue;
        for (let lz = 0; lz < CHUNK_SIZE; lz++) {
          for (let lx = 0; lx < CHUNK_SIZE; lx++) {
            const ord = labels[lx + CHUNK_SIZE * lz + layer]!;
            if (ord === 0) continue;
            const key = keys[ord]!;
            const x = (cx << 4) + lx, z = (cz << 4) + lz;
            if (key === 0 || covered(ground, x, by, z, bodies[key - 1]!.levelMm)) continue;
            mask[x - x0 + w * (z - z0)] = key;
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
        out(key).top(v.origin.x + (x0 + x) * bm, v.origin.x + (x0 + ex) * bm, bodies[key - 1]!.levelMm / 1000, v.origin.z + (z0 + z) * bm, v.origin.z + (z0 + ez) * bm);
      }
    }
  }
}

const DIRECTIONS = [[1, 0], [-1, 0], [0, 1], [0, -1]] as const;

/**
 * A static sheet for every authored fall, hung one voxel outside the lip cell's face that looks
 * toward the downstream body, from the lip's level down to that body's level, all into `builder`.
 */
function fallSheets(layout: Layout, builder: MeshBuilder): void {
  const { ground, bm } = layout;
  const store = ground.store;
  const v = store.volume;
  const out = bm / 8;
  for (const b of store.water) {
    for (const fall of b.falls) {
      const to = store.waterBody(fall.to);
      if (!to || to.levelMm >= b.levelMm) continue;
      let dir: readonly [number, number] | undefined;
      // The face whose neighbour column holds the downstream body below the lip.
      for (const d of DIRECTIONS) {
        for (let y = fall.at.y; y >= 0 && !dir; y--) {
          if (ground.waterAtCell({ x: fall.at.x + d[0], y, z: fall.at.z + d[1] })?.id === fall.to) dir = d;
        }
        if (dir) break;
      }
      dir ??= DIRECTIONS.find((d) => !ground.solidAt({ x: fall.at.x + d[0], y: fall.at.y, z: fall.at.z + d[1] })) ?? DIRECTIONS[0];
      const top = b.levelMm / 1000;
      const base = to.levelMm / 1000;
      const x0 = v.origin.x + fall.at.x * bm;
      const z0 = v.origin.z + fall.at.z * bm;
      const n: [number, number, number] = [dir[0], 0, dir[1]];
      if (dir[0] !== 0) {
        const x = dir[0] > 0 ? x0 + bm + out : x0 - out;
        builder.quad([[x, top, z0], [x, base, z0], [x, base, z0 + bm], [x, top, z0 + bm]], n);
      } else {
        const z = dir[1] > 0 ? z0 + bm + out : z0 - out;
        builder.quad([[x0, top, z], [x0, base, z], [x0 + bm, base, z], [x0 + bm, top, z]], n);
      }
    }
  }
}

/** The surfaces of region `key`, per body ID; bodies with no surface there are absent. */
function regionBodies(layout: Layout, key: number): Map<string, WaterMeshData> {
  const builders = new Map<number, MeshBuilder>();
  const rx = key % layout.regions.x, rz = Math.floor(key / layout.regions.x);
  regionSurfaces(layout, rx, rz, (k) => builders.get(k) ?? builders.set(k, new MeshBuilder()).get(k)!);
  const out = new Map<string, WaterMeshData>();
  const bodies = layout.ground.store.water;
  for (const [k, b] of builders) if (!b.empty) out.set(bodies[k - 1]!.id, b.build());
  return out;
}

/**
 * The surfaces of every render region, every body's merged, keyed `rx + regionsX * rz`; regions
 * without water are absent. Falls are not included (`waterFalls`).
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

/** Every fall's static sheet, as one mesh, or undefined without a fall to draw. */
export function waterFalls(ground: Ground): WaterMeshData | undefined {
  const b = new MeshBuilder();
  fallSheets(layoutOf(ground), b);
  return b.empty ? undefined : b.build();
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
varying vec3 vNormal;
#include <common>
#include <fog_pars_vertex>
#include <logdepthbuf_pars_vertex>
void main() {
  vNormal = normal;
  vec4 mvPosition = modelViewMatrix * vec4(position, 1.0);
  gl_Position = projectionMatrix * mvPosition;
  #include <logdepthbuf_vertex>
  #include <fog_vertex>
}`;

// Flat, translucent, lit by the shared ambient and key direction only.
const WATER_FRAG = /* glsl */ `
uniform vec3 uColor;
uniform float uOpacity;
uniform vec3 uKeyDir;
uniform vec3 uAmbient;
varying vec3 vNormal;
#include <common>
#include <fog_pars_fragment>
#include <logdepthbuf_pars_fragment>
void main() {
  #include <logdepthbuf_fragment>
  float intensity = length(uAmbient.rg) * (dot(vNormal, uKeyDir) * 0.5 + 0.5);
  gl_FragColor = vec4(uColor * intensity, uOpacity);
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


export interface WaterStats {
  /** Render regions rebuilt in the last apply. */
  regionsBuilt: number;
  /** Surface meshes the last apply moved in place: a level that changed within its layer. */
  moved: number;
  /** Meshes now in the scene, falls and horizon included. */
  meshes: number;
}

export interface WaterRig {
  /** The surface meshes, the falls and the horizon; add this to the scene. */
  readonly group: Group;
  readonly sky: Mesh;
  /** Water's material: every surface of a water body, the falls and the horizon use it. */
  readonly material: ShaderMaterial;
  readonly stats: WaterStats;
  /**
   * Draws the verified bodies of `ground`, one mesh per render region and body, each in its
   * liquid's look. With no publication, or a baseline or a publication that does not follow the
   * last applied Ground's store, everything is rebuilt. Otherwise (plan 5, V2):
   *
   * - a written cell whose material changed rebuilds its region (without the cells, a changed
   *   chunk rebuilds its region);
   * - a body whose surface did not change (`sameSurface`: a volume, inflow, anchor or pending
   *   change) rebuilds nothing;
   * - a body whose level moved within its layer moves its meshes in place, by the level's change;
   * - any other changed body (a new layer, added or removed) rebuilds every region it was or is
   *   labelled in;
   * - the falls are rebuilt when a cell or a surface changed, the horizon only when the sea's
   *   level did.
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
  return eq(a.positions, b.positions) && eq(a.indices, b.indices);
}

function liquidMaterial(look: LiquidLook): ShaderMaterial {
  return new ShaderMaterial({
    fog: true,
    uniforms: {
      ...UniformsUtils.clone(UniformsLib.fog),
      uColor: { value: new Color().setRGB(look.color[0] / 255, look.color[1] / 255, look.color[2] / 255, SRGBColorSpace) },
      uOpacity: { value: look.opacity },
      uKeyDir: { value: new Vector3(0, 1, 0) },
      uAmbient: { value: new Color(0, 0, 0) },
    },
    vertexShader: WATER_VERT,
    fragmentShader: WATER_FRAG,
    transparent: true,
    depthWrite: false,
    side: DoubleSide,
  });
}

/** One drawn surface: a body's mesh in one region, built at `builtMm` and moved since by its offset. */
interface Surface {
  readonly mesh: Mesh;
  readonly data: WaterMeshData;
  readonly builtMm: number;
}

export function createWater(): WaterRig {
  // One material per liquid, made on first use from its look; an unknown liquid throws (I33).
  const materials = new Map<string, ShaderMaterial>();
  const materialFor = (slug: string): ShaderMaterial => {
    let m = materials.get(slug);
    if (m === undefined) {
      m = liquidMaterial(liquidLook(slug));
      materials.set(slug, m);
    }
    return m;
  };
  const material = materialFor("water");
  const group = new Group();
  group.name = "water";
  /** Region key, then body ID. */
  const regions = new Map<number, Map<string, Surface>>();
  let falls: { mesh: Mesh; data: WaterMeshData } | undefined;
  let horizon: Mesh | undefined;
  let applied: Ground | undefined;
  const stats: WaterStats = { regionsBuilt: 0, moved: 0, meshes: 0 };

  const make = (data: WaterMeshData, name: string, m: ShaderMaterial): Mesh => {
    const g = new BufferGeometry();
    g.setAttribute("position", new Float32BufferAttribute(data.positions, 3));
    g.setAttribute("normal", new Float32BufferAttribute(data.normals, 3));
    g.setIndex(new Uint32BufferAttribute(data.indices, 1));
    const mesh = new Mesh(g, m);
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
  const setFalls = (ground: Ground): void => {
    const data = waterFalls(ground);
    if (falls && data && sameData(falls.data, data)) return;
    if (falls) drop(falls.mesh);
    falls = data && { mesh: make(data, "water_falls", material), data };
    if (falls) group.add(falls.mesh);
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
    for (const [id, data] of fresh) {
      const builtMm = store.water[layout.bodyIndex.get(id)! - 1]!.levelMm;
      const m = materialFor(layout.liquid.get(id)!);
      const old = current.get(id);
      if (old && old.mesh.material === m && sameData(old.data, data)) {
        old.mesh.position.y = 0;
        current.set(id, { ...old, builtMm });
        continue;
      }
      if (old) drop(old.mesh);
      const mesh = make(data, `water_region_${key}_${id}`, m);
      group.add(mesh);
      current.set(id, { mesh, data, builtMm });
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
    apply(ground, publication) {
      const layout = layoutOf(ground);
      const before = applied;
      const count = layout.regions.x * layout.regions.z;
      let moved = 0;
      if (
        publication === undefined || before === undefined || publication.kind === "baseline" ||
        publication.previous !== before.store || publication.store !== ground.store
      ) {
        for (const [key, bodies] of [...regions]) {
          if (key < count) continue;
          for (const s of bodies.values()) drop(s.mesh);
          regions.delete(key);
        }
        for (let key = 0; key < count; key++) rebuild(layout, key);
        stats.regionsBuilt = count;
        setFalls(ground);
        setHorizon(ground);
      } else {
        const prev = before.store;
        const next = ground.store;
        const touched = new Set<number>();
        let surfaces = false;
        let sea = false;
        if (publication.changedCells !== undefined) {
          for (const p of publication.changedCells) if (prev.materialAt(p) !== next.materialAt(p)) touched.add(regionOfBlock(layout, p.x, p.z));
        } else for (const c of publication.changedChunks) touched.add(regionOfChunk(layout, c));
        if (touched.size > 0) surfaces = true;
        const shift: { id: string; levelMm: number }[] = [];
        for (const id of publication.changedBodies) {
          const a = prev.waterBody(id), b = next.waterBody(id);
          if (a !== undefined && b !== undefined && sameSurface(a, b)) continue;
          surfaces = true;
          if ((a?.kind === "sea" || b?.kind === "sea") && a?.levelMm !== b?.levelMm) sea = true;
          if (a !== undefined && b !== undefined) {
            if (a.levelMm === b.levelMm) continue; // its falls only
            if (surfaceKey(ground, a.levelMm) === surfaceKey(ground, b.levelMm)) {
              shift.push({ id, levelMm: b.levelMm });
              continue;
            }
          }
          for (const c of before.bodyChunks(id)) touched.add(regionOfChunk(layout, c));
          for (const c of ground.bodyChunks(id)) touched.add(regionOfChunk(layout, c));
          for (const [key, bodies] of regions) if (bodies.has(id)) touched.add(key);
        }
        for (const key of touched) rebuild(layout, key);
        for (const { id, levelMm } of shift) {
          for (const [key, bodies] of regions) {
            const s = bodies.get(id);
            if (s === undefined || touched.has(key)) continue;
            s.mesh.position.y = (levelMm - s.builtMm) / 1000;
            moved++;
          }
        }
        stats.regionsBuilt = touched.size;
        if (surfaces) setFalls(ground);
        if (sea) setHorizon(ground);
      }
      applied = ground;
      stats.moved = moved;
      stats.meshes = group.children.length;
    },
    update(l) {
      for (const m of materials.values()) {
        (m.uniforms.uKeyDir!.value as Vector3).set(...l.keyDir);
        (m.uniforms.uAmbient!.value as Color).setRGB(...l.ambientColor, SRGBColorSpace);
      }
      (skyMat.uniforms.uZenith!.value as Color).setRGB(...l.skyZenith, SRGBColorSpace);
      (skyMat.uniforms.uHorizon!.value as Color).setRGB(...l.skyHorizon, SRGBColorSpace);
      (skyMat.uniforms.uSunDir!.value as Vector3).set(...l.keyDir);
      (skyMat.uniforms.uSunColor!.value as Color).setRGB(...l.keyColor, SRGBColorSpace);
    },
    dispose() {
      for (const bodies of regions.values()) for (const { mesh } of bodies.values()) mesh.geometry.dispose();
      regions.clear();
      falls?.mesh.geometry.dispose();
      horizon?.geometry.dispose();
      for (const m of materials.values()) m.dispose();
      skyMat.dispose();
      sky.geometry.dispose();
    },
  };
}
