import type { BlockMaterial, Vec3 } from "@symbios/contracts";
import { Box3, BufferAttribute, BufferGeometry, Data3DTexture, Group, type Material, Mesh, NearestFilter, Ray, RedFormat, UnsignedByteType, Vector3 } from "three";
import type { Ground } from "../blocks/ground.ts";
import { type BlockLooks, FACE_AXIS, FACE_SIGN, quadIndices } from "../blocks/mesher.ts";
import { screenDoor } from "./follow-occlusion.ts";
import { Cells, Indoors, type Room, type Sight } from "./indoors.ts";
import { voxelMaterial } from "./materials.ts";
import type { Shelter } from "./rain.ts";
import { patchOnce } from "./shader-patch.ts";

/**
 * Opens a house in the picture, and only there. The cells that indoors.ts names dissolve in the shader of the
 * block regions they lie in, which look up each pixel's block in a small map of the cells around. The block
 * meshes are hollow, so every kept block next to an opened one gets a face there, in its own colour and a
 * little darker than its outside.
 *
 * The world does not change by it. The sun and the lamps draw their shadows from the whole house, so an open
 * room stays as light or dark as it is, and what stands in it is lit as before.
 *
 * While nothing is open, no region uses that shader and nothing is worked out or drawn.
 */

/** Seconds for a block to go or to come back. */
export const OPENING_SECONDS = 0.45;
/** Blocks that the map holds, along x, y and z. */
const MAP = { x: 64, y: 48, z: 64 } as const;
/** The colour of a cut, as a share of the block's side, and the share of the sun that reaches it: no shadow falls on it, which would be that of the house itself. */
const CUT_SHADE = 0.85, CUT_SUN = 0.45;
/** A block that is this open is seen through, for a click and for the rain. */
const SEEN_THROUGH = 0.5;
const UP = { x: 0, y: 1, z: 0 } as const;

const openUniforms = {
  uOpenCells: { value: null as Data3DTexture | null },
  /** The map's least corner in the world, and blocks to a metre. */
  uOpenAt: { value: new Vector3() },
  uOpenBlocks: { value: 2 },
};

/** The blocks' material for regions with something open in them, and the same for the faces of a cut. */
export function openMaterial(cut: boolean): Material {
  const base = voxelMaterial({ fx: false }), material = base.clone(), key = cut ? "_cut" : "_open";
  material.name = base.name + key;
  material.customProgramCacheKey = () => base.customProgramCacheKey() + key;
  material.onBeforeCompile = (shader, renderer) => {
    base.onBeforeCompile(shader, renderer);
    Object.assign(shader.uniforms, openUniforms);
    // Taken at the middle of what a pixel covers of a face: at its corner may be the next block.
    shader.vertexShader = patchOnce(patchOnce(shader.vertexShader, "varying vec2 vCloudAt;", "varying vec2 vCloudAt;\ncentroid varying vec3 vOpenAt;\nuniform vec3 uOpenAt;\nuniform float uOpenBlocks;"),
      "#include <project_vertex>", "#include <project_vertex>\nvOpenAt = ((modelMatrix * vec4(transformed, 1.0)).xyz - uOpenAt) * uOpenBlocks;");
    shader.fragmentShader = patchOnce(patchOnce(shader.fragmentShader, "varying vec2 vCloudAt;", "varying vec2 vCloudAt;\ncentroid varying vec3 vOpenAt;\nuniform sampler3D uOpenCells;"),
      "void main() {", /* glsl */ `
float openAt(vec3 at) {
  ivec3 cell = ivec3(floor(at));
  bool inside = all(greaterThanEqual(cell, ivec3(0))) && all(lessThan(cell, ivec3(${MAP.x}, ${MAP.y}, ${MAP.z})));
  return inside ? texelFetch(uOpenCells, cell.xzy, 0).r : 0.0;
}
void main() {
  vec3 openOut = 0.25 * normalize(cross(dFdx(vOpenAt), dFdy(vOpenAt)));
  // The block that a face belongs to lies behind it.
  float openLeft = 1.0 - openAt(vOpenAt - openOut);
  ${screenDoor("openLeft")}`);
    // The sun's shadow begins a little way off what throws it, so along the foot of a wall runs a line of light. Nobody sees that in a closed room.
    shader.fragmentShader = cut
      ? patchOnce(shader.fragmentShader, "light.color = directionalLight.color * cloudLight(vCloudAt);", `light.color = directionalLight.color * cloudLight(vCloudAt) * ${CUT_SUN.toFixed(2)};`)
      : patchOnce(shader.fragmentShader, "directionalLightShadow.shadowBias", "directionalLightShadow.shadowBias * (1.0 - openAt(vOpenAt + openOut))");
  };
  return material;
}

/** A thing's material that dissolves as one: `left` is the share of it that is still there. */
export function veiled(base: Material, left: { value: number }): Material {
  const material = base.clone();
  material.customProgramCacheKey = () => `${base.customProgramCacheKey()}_veil`;
  material.onBeforeCompile = (shader, renderer) => {
    base.onBeforeCompile(shader, renderer);
    shader.uniforms.uLeft = left;
    shader.fragmentShader = patchOnce(patchOnce(shader.fragmentShader, "#include <common>", "#include <common>\nuniform float uLeft;"),
      "#include <clipping_planes_fragment>", `#include <clipping_planes_fragment>\n${screenDoor("uLeft")}`);
  };
  return material;
}

interface Cell {
  /** How open it is and is to be, 0 to 1. */
  now: number;
  goal: 0 | 1;
  /** Its place in the map. */
  readonly at: number;
}

/** What the cutaway needs of the blocks drawn: other material for the regions that a box touches. */
interface Regions {
  cut(material?: Material, box?: Box3): void;
}

export class Cutaway {
  /** The faces of the cut. */
  readonly group = new Group();
  readonly indoors = new Indoors();
  readonly materials = [openMaterial(false), openMaterial(true)] as const;
  readonly #map = new Data3DTexture(new Uint8Array(MAP.x * MAP.y * MAP.z), MAP.x, MAP.z, MAP.y);
  /** The map's least corner, in cells. */
  readonly #corner = { x: 0, y: 0, z: 0 };
  readonly #shown = new Map<number, Cell>();
  readonly #box = new Box3();
  readonly #places: Vector3[] = [];
  /** How open the room is, 0 to 1, its space in the world, and the ways from the eye. */
  #opened = 0;
  readonly #room = new Box3();
  readonly #way = new Ray();
  readonly #met = new Vector3();
  #faces: Mesh | undefined;
  #cells: Cells | undefined;
  #looks: BlockLooks | undefined;
  /** The blocks are others than at the last frame, or even those of another world. */
  #news: "blocks" | "world" | undefined;

  constructor() {
    this.group.name = "cutaway";
    Object.assign(this.#map, { format: RedFormat, type: UnsignedByteType, minFilter: NearestFilter, magFilter: NearestFilter, unpackAlignment: 1, name: "opened" });
    openUniforms.uOpenCells.value = this.#map;
    this.#map.needsUpdate = true;
  }

  /** Something is open, or on its way. */
  get active(): boolean {
    return this.#shown.size > 0;
  }

  /** Places in the open room, in its middle and near its corners: trees in front of them fade too. */
  get places(): readonly Vector3[] {
    return this.#places;
  }

  /** Takes the blocks as they are now. */
  ground(ground: Ground, materials: readonly BlockMaterial[], looks: BlockLooks): void {
    const was = this.#cells?.volume, is = ground.store.volume;
    this.#news = was && (was.size.x !== is.size.x || was.size.z !== is.size.z || was.origin.x !== is.origin.x || was.origin.y !== is.origin.y || was.origin.z !== is.origin.z) ? "world" : "blocks";
    this.#cells = new Cells(ground, materials);
    this.#looks = looks;
    this.indoors.ground(this.#cells);
  }

  /** Call once a frame, without a `sight` while nothing may open. */
  update(sight: Sight | undefined, seconds: number, regions: Regions): void {
    const cells = this.#cells;
    if (!cells || (!sight && !this.active)) return;
    // Nothing of another world goes on in this one.
    if (this.#news === "world") {
      for (const cell of this.#shown.values()) cell.now = cell.goal = 0;
      (this.#map.image.data as Uint8Array).fill(0);
      this.#map.needsUpdate = true;
    }
    if (this.indoors.update(sight, seconds) || (this.#news && this.active)) this.#aim(cells, regions);
    this.#news = undefined;
    this.#opened = Math.max(0, Math.min(1, this.#opened + (this.indoors.rooms.length ? seconds : -seconds) / OPENING_SECONDS));
    if (sight) this.#way.origin.set(sight.eye.x, sight.eye.y, sight.eye.z);
    this.#ease(seconds, regions);
  }

  /** Whether the block under a point of the drawn blocks is open. `out` is the way that the face looks. */
  seenThrough(point: Vec3, out: Vec3): boolean {
    const cells = this.#cells;
    if (!cells || !this.active) return false;
    const p = cells.from(point);
    const key = cells.key(Math.floor(p.x - out.x * 0.25), Math.floor(p.y - out.y * 0.25), Math.floor(p.z - out.z * 0.25));
    return (this.#shown.get(key)?.now ?? 0) >= SEEN_THROUGH;
  }

  /** For what comes from the sky. */
  readonly shelter: Shelter = {
    covers: (x, y, z) => this.seenThrough({ x, y, z }, UP),
    hides: (x, y, z) => {
      if (this.#opened < SEEN_THROUGH) return false;
      const { origin, direction } = this.#way, far = direction.set(x, y, z).sub(origin).length();
      direction.divideScalar(far);
      const met = this.#way.intersectBox(this.#room, this.#met);
      return met !== null && met.distanceTo(origin) > far;
    },
  };

  dispose(): void {
    this.#faces?.geometry.dispose();
    this.#map.dispose();
    for (const material of this.materials) material.dispose();
  }

  /** Takes over which cells are to be open. The free ones of the rooms count as well: the shader asks what a face looks into. */
  #aim(cells: Cells, regions: Regions): void {
    const { open, rooms } = this.indoors, keys = open.size ? [...open, ...rooms.flatMap(({ free }) => [...free])] : [];
    this.#center(cells, keys);
    const { origin: o, blockMeters: b } = cells.volume;
    openUniforms.uOpenAt.value.set(o.x + this.#corner.x * b, o.y + this.#corner.y * b, o.z + this.#corner.z * b);
    openUniforms.uOpenBlocks.value = 1 / b;
    for (const cell of this.#shown.values()) cell.goal = 0;
    for (const key of keys) {
      const at = this.#place(cells, key);
      if (at < 0) continue;
      const cell = this.#shown.get(key);
      if (cell) cell.goal = 1;
      else this.#shown.set(key, { now: 0, goal: 1, at });
    }
    this.#places.length = 0;
    if (rooms[0]) {
      bounds(cells, rooms[0], this.#room);
      const { min, max } = this.#room, y = min.y + 2 * b;
      this.#places.push(this.#room.getCenter(new Vector3()).setY(y));
      for (const x of [min.x + b / 2, max.x - b / 2]) for (const z of [min.z + b / 2, max.z - b / 2]) this.#places.push(new Vector3(x, y, z));
    }
    this.#cut(cells);
    this.#surround(cells);
    regions.cut(this.active ? this.materials[0] : undefined, this.#box);
  }

  #ease(seconds: number, regions: Regions): void {
    const step = seconds / OPENING_SECONDS, map = this.#map.image.data as Uint8Array;
    let moved = false;
    for (const [key, cell] of this.#shown) {
      if (cell.now === cell.goal) {
        if (cell.goal === 0) this.#shown.delete(key);
        continue;
      }
      cell.now = cell.goal ? Math.min(1, cell.now + step) : Math.max(0, cell.now - step);
      map[cell.at] = Math.round(cell.now * 255);
      moved = true;
      if (cell.now === 0) this.#shown.delete(key);
    }
    if (moved) this.#map.needsUpdate = true;
    if (this.active || !this.#faces) return;
    this.#faces.geometry.dispose();
    this.#faces.removeFromParent();
    this.#faces = undefined;
    regions.cut();
  }

  /** Lays the map around the cells that are to be open, if they are not all in it. */
  #center(cells: Cells, keys: readonly number[]): void {
    if (!keys.length || keys.every((key) => this.#place(cells, key) >= 0)) return;
    const low = { x: Infinity, y: Infinity, z: Infinity }, high = { x: -Infinity, y: -Infinity, z: -Infinity };
    for (const key of keys) {
      const p = cells.cell(key);
      for (const axis of ["x", "y", "z"] as const) {
        low[axis] = Math.min(low[axis], p[axis]);
        high[axis] = Math.max(high[axis], p[axis]);
      }
    }
    for (const axis of ["x", "y", "z"] as const) this.#corner[axis] = Math.floor((low[axis] + high[axis] + 1 - MAP[axis]) / 2);
    const map = this.#map.image.data as Uint8Array;
    map.fill(0);
    this.#map.needsUpdate = true;
    // What still closes elsewhere goes on in the new map, or is closed.
    for (const [key, { now, goal }] of [...this.#shown]) {
      const at = this.#place(cells, key);
      this.#shown.delete(key);
      if (at < 0) continue;
      this.#shown.set(key, { now, goal, at });
      map[at] = Math.round(now * 255);
    }
  }

  /** A cell's place in the map, or −1. */
  #place(cells: Cells, key: number): number {
    const p = cells.cell(key), x = p.x - this.#corner.x, y = p.y - this.#corner.y, z = p.z - this.#corner.z;
    return x < 0 || y < 0 || z < 0 || x >= MAP.x || y >= MAP.y || z >= MAP.z ? -1 : x + MAP.x * (z + MAP.z * y);
  }

  /** Gives each block next to one that opens, or opens further than it, a face there. */
  #cut(cells: Cells): void {
    const { origin: o, blockMeters: b } = cells.volume, looks = this.#looks!;
    const position: number[] = [], color: number[] = [];
    for (const [key, cell] of this.#shown) {
      const p = tuple(cells, key);
      if (!cells.solid(...p)) continue;
      for (let face = 0; face < 6; face++) {
        // The next block has this face on its other side.
        const axis = FACE_AXIS[face]!, next = [...p] as [number, number, number];
        next[axis]! += FACE_SIGN[face]!;
        const material = cells.material(...next);
        if (material < 0 || !cells.solid(...next)) continue;
        const other = this.#shown.get(cells.key(...next));
        if (other && (other.goal > cell.goal || (other.goal === cell.goal && other.now >= cell.now))) continue;
        const u = (axis + 1) % 3, v = (axis + 2) % 3, out = -FACE_SIGN[face]!;
        for (const [du, dv] of out > 0 ? [[0, 0], [1, 0], [1, 1], [0, 1]] : [[0, 0], [0, 1], [1, 1], [1, 0]]) {
          const corner = [...next] as [number, number, number];
          corner[axis]! += out > 0 ? 1 : 0;
          corner[u]! += du!;
          corner[v]! += dv!;
          position.push(o.x + corner[0] * b, o.y + corner[1] * b, o.z + corner[2] * b);
        }
        const tone = looks.side[material * 2]! * 3;
        for (let corner = 0; corner < 4; corner++) for (let k = 0; k < 3; k++) color.push(looks.toneLinear[tone + k]! * CUT_SHADE);
      }
    }
    const geometry = new BufferGeometry();
    geometry.setAttribute("position", new BufferAttribute(new Float32Array(position), 3));
    geometry.setAttribute("color", new BufferAttribute(new Float32Array(color), 3));
    geometry.setIndex(new BufferAttribute(quadIndices(position.length / 12), 1));
    this.#faces?.geometry.dispose();
    if (this.#faces) this.#faces.geometry = geometry;
    else {
      this.#faces = new Mesh(geometry, this.materials[1]);
      this.#faces.name = "cut_faces";
      this.group.add(this.#faces);
    }
  }

  #surround(cells: Cells): void {
    const { origin: o, blockMeters: b } = cells.volume, corner = new Vector3();
    this.#box.makeEmpty();
    for (const key of this.#shown.keys()) {
      const p = cells.cell(key);
      this.#box.expandByPoint(corner.set(o.x + p.x * b, o.y + p.y * b, o.z + p.z * b));
      this.#box.expandByPoint(corner.addScalar(b));
    }
  }
}

const tuple = (cells: Cells, key: number): [number, number, number] => {
  const { x, y, z } = cells.cell(key);
  return [x, y, z];
};

/** The space of a room, from wall to wall and up to the cut. */
function bounds(cells: Cells, { free, floor, top }: Room, into: Box3): void {
  const { origin: o, blockMeters: b } = cells.volume;
  into.makeEmpty();
  for (const key of free) {
    const { x, z } = cells.cell(key);
    into.min.set(Math.min(into.min.x, x), floor, Math.min(into.min.z, z));
    into.max.set(Math.max(into.max.x, x + 1), top, Math.max(into.max.z, z + 1));
  }
  for (const end of [into.min, into.max]) end.multiplyScalar(b).add(o as Vector3);
}
