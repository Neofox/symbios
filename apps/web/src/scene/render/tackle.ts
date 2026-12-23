import type { Slug, Vec3 } from "@symbios/contracts";
import { Box3, BoxGeometry, BufferAttribute, BufferGeometry, DynamicDrawUsage, Group, InstancedMesh, Mesh, type MeshStandardMaterial, Object3D, RingGeometry, Vector3 } from "three";
import { type Cast, RIPPLE_LIFE } from "../cast.ts";
import { VoxelGrid } from "../voxel/grid.ts";
import { meshVoxels } from "../voxel/mesher.ts";
import { buildPalette } from "../voxel/palette.ts";
import { AssetLibrary } from "./assets.ts";
import { painted, rippleMaterial, voxelMaterial } from "./materials.ts";

/**
 * What is beyond the tip of a fishing rod: the line, the float, the rings and drops on the water, and what
 * hangs on the line. cast.ts says what there is to see, and this puts it between the drawn rod and the real
 * surface. It holds no time of its own, so the same moment always looks the same. All of it takes the
 * island's light, a lantern's too.
 */

const VOXEL = 0.035;
/** The float from the bottom up: rows of three by three. Its middle layer floats. */
const FLOAT = ["w", "www", "www", "rrr", "r", "s"];
const FLOATS_AT = 2;
const PAINTS = buildPalette({ paletteId: "palette.tackle", version: 1, colors: [
  { name: "w", hex: "#f7f1e3" }, { name: "r", hex: "#d2402f" }, { name: "s", hex: "#e9dcc0" },
] });
const LINE = "#e9dcc0", FOAM = "#f7f1e3", DROP = "#cfe9f2";
/** Metres of line between the rod's tip and a float that hangs from it, and between the float and a catch. */
const HANGS = 0.5, LEADER = 0.1;
/** How deep the loose line sags, as a share of its length. */
const SAGS = 0.13;
const PIECES = 16;
/** Half the line's width in metres. */
const THIN = 0.007;
const RINGS = 3, DROPS = 9;
const GRAVITY = 6;
/** Just over the water, so that both are never drawn at the same depth. */
const OVER = 0.012;

function floatGeometry(): BufferGeometry {
  const grid = new VoxelGrid(3, FLOAT.length, 3);
  FLOAT.forEach((row, y) => {
    const wide = row.length === 3, paint = PAINTS.index(row[0]!);
    for (let x = 0; x < 3; x++) for (let z = 0; z < 3; z++) if (wide || (x === 1 && z === 1)) grid.set(x, y, z, paint);
  });
  const { positions, colors, indices } = meshVoxels(grid, PAINTS, { voxelSize: VOXEL, pivotVoxel: [1.5, FLOATS_AT, 1.5] });
  return new BufferGeometry().setAttribute("position", new BufferAttribute(positions, 3)).setAttribute("color", new BufferAttribute(colors, 3)).setIndex(new BufferAttribute(indices, 1));
}
const FLOAT_TOP = (FLOAT.length - FLOATS_AT) * VOXEL, FLOAT_FOOT = FLOATS_AT * VOXEL;

/** A thin tube of three sides, which `laid` moves. */
function lineGeometry(): BufferGeometry {
  const index: number[] = [];
  for (let i = 0; i < PIECES; i++) for (let k = 0; k < 3; k++) {
    const a = i * 3 + k, b = i * 3 + ((k + 1) % 3);
    index.push(b, a, a + 3, b, a + 3, b + 3);
  }
  const g = new BufferGeometry().setAttribute("position", new BufferAttribute(new Float32Array((PIECES + 1) * 9), 3).setUsage(DynamicDrawUsage)).setIndex(index);
  return painted(g, LINE);
}

/** The point at `part` of the way along the line. It sags, and lies on the water where it would hang into it. */
export function lineAt(part: number, tip: Vec3, end: Vec3, slack: number, water: number, out: Vector3): Vector3 {
  const sag = 4 * part * (1 - part) * slack * SAGS * Math.hypot(end.x - tip.x, end.y - tip.y, end.z - tip.z);
  const straight = tip.y + (end.y - tip.y) * part;
  return out.set(tip.x + (end.x - tip.x) * part, Math.max(straight - sag, Math.min(straight, water + OVER)), tip.z + (end.z - tip.z) * part);
}

/** Where the float is: under the tip, on the water, or on its way. */
export function floatAt(cast: Pick<Cast, "out" | "arc" | "under" | "afloat">, tip: Vec3, water: Vec3, out: Vector3): Vector3 {
  const hung = tip.y - HANGS, t = cast.afloat ?? 0;
  const bob = cast.afloat === undefined ? 0 : (0.014 * Math.sin(t * 2.1) + 0.007 * Math.sin(t * 4.7 + 1)) * Math.min(1, t) - 0.09 * Math.exp(-t * 3) * Math.cos(t * 9);
  out.set(tip.x + (water.x - tip.x) * cast.out, hung + (water.y - hung) * cast.out + cast.arc + bob - cast.under, tip.z + (water.z - tip.z) * cast.out);
  // The arc of a line that is drawn in follows the water. It does not go through it.
  if (cast.arc < 0) out.y = Math.max(out.y, Math.min(hung, water.y));
  return out;
}

export class Tackle {
  readonly group = new Group();
  readonly #line: Mesh;
  readonly #float: Mesh;
  readonly #rings: Mesh<BufferGeometry, MeshStandardMaterial>[] = [];
  readonly #drops: InstancedMesh;
  /** Holds what hangs on the line by its upper end. */
  readonly #hook = new Group();
  readonly #catches = new Map<Slug, Object3D>();
  readonly #at = new Vector3();
  readonly #end = new Vector3();
  readonly #pose = new Object3D();
  #gone = false;

  /** `catches` is everything that a line can bring up. The models are fetched now, so that they are there in time. */
  constructor(lib: AssetLibrary, catches: readonly Slug[]) {
    this.group.name = "tackle";
    this.group.visible = false;
    const matte = voxelMaterial({ fx: false });
    this.#line = new Mesh(lineGeometry(), matte);
    this.#float = new Mesh(floatGeometry(), matte);
    const ring = painted(new RingGeometry(0.86, 1, 20).rotateX(-Math.PI / 2), FOAM);
    for (let i = 0; i < RINGS; i++) {
      const mesh = new Mesh(ring, rippleMaterial());
      // Over the water, which is drawn last of all that is solid.
      mesh.renderOrder = 2;
      this.#rings.push(mesh);
    }
    this.#drops = new InstancedMesh(painted(new BoxGeometry(VOXEL, VOXEL, VOXEL), DROP), matte, DROPS);
    this.#drops.instanceMatrix.setUsage(DynamicDrawUsage);
    this.group.add(this.#line, this.#float, ...this.#rings, this.#drops, this.#hook);
    for (const o of [this.#line, this.#float, ...this.#rings, this.#drops]) {
      // They move, and are few.
      o.frustumCulled = false;
      o.receiveShadow = true;
    }
    for (const slug of catches) {
      if (!lib.definition(`item.${slug}`)) continue;
      void lib.get(`item.${slug}`).then((t) => {
        if (this.#gone || t.placeholder) return;
        const o = hungUp(AssetLibrary.instantiate(t));
        o.visible = false;
        this.#catches.set(slug, o);
        this.#hook.add(o);
      });
    }
  }

  /** Draws the cast between the rod's `tip` and `water`, the middle of the surface that it reaches. */
  show(cast: Cast, tip: Vector3, water: Vector3): void {
    this.group.visible = true;
    const float = floatAt(cast, tip, water, this.#float.position);
    // It leans over while it flies and as the water lifts it.
    const afloat = cast.afloat ?? 0;
    this.#float.rotation.set(cast.afloat === undefined ? 0 : 0.1 * Math.sin(afloat * 1.7), 0, cast.afloat === undefined ? cast.arc * 0.6 : 0.12 * Math.sin(afloat * 1.3 + 0.6));
    this.#layLine(tip, this.#end.set(float.x, float.y + FLOAT_TOP, float.z), cast.slack, water.y);

    const { caught } = cast;
    for (const [slug, o] of this.#catches) o.visible = slug === caught?.itemType;
    this.#hook.visible = caught !== undefined && caught.size > 0.02;
    if (caught) {
      this.#hook.position.set(float.x, float.y - FLOAT_FOOT - LEADER, float.z);
      this.#hook.scale.setScalar(Math.max(0.02, caught.size));
      // It swings, less and less, and turns about the line.
      this.#hook.rotation.set(0.45 * Math.exp(-caught.age * 0.9) * Math.sin(caught.age * 7), caught.age * 1.1, 0);
    }

    this.#rings.forEach((mesh, i) => {
      const ring = cast.rings[i];
      mesh.visible = ring !== undefined;
      if (!ring) return;
      const t = ring.age / RIPPLE_LIFE;
      mesh.position.set(water.x, water.y + OVER, water.z);
      mesh.scale.setScalar(0.07 + ring.size * 0.62 * Math.sqrt(t));
      mesh.material.opacity = 0.6 * (1 - t) ** 1.5;
    });
    this.#splash(cast, water);
  }

  hide(): void {
    this.group.visible = false;
  }

  #layLine(tip: Vector3, end: Vector3, slack: number, water: number): void {
    const at = this.#line.geometry.getAttribute("position") as BufferAttribute, p = this.#at;
    // Two edges to its sides, and one up and ahead: that is off its way whether it runs along the water or hangs down.
    const dx = end.x - tip.x, dz = end.z - tip.z, far = Math.hypot(dx, dz);
    const sx = far > 1e-4 ? (dz / far) * THIN : THIN, sz = far > 1e-4 ? (-dx / far) * THIN : 0;
    for (let i = 0; i <= PIECES; i++) {
      const { x, y, z } = lineAt(i / PIECES, tip, end, slack, water, p);
      at.setXYZ(i * 3, x + sx, y, z + sz);
      at.setXYZ(i * 3 + 1, x - sx, y, z - sz);
      at.setXYZ(i * 3 + 2, x - sz, y + THIN, z + sx);
    }
    at.needsUpdate = true;
  }

  /** Drops that jump up where something broke the water, each on its own way. */
  #splash({ splash }: Cast, water: Vector3): void {
    const o = this.#pose;
    let n = 0;
    if (splash && splash.age < 1) {
      for (let i = 0; i < DROPS; i++) {
        const way = i * 2.4, up = (0.75 + 0.5 * ((i * 0.618) % 1)) * splash.size, t = splash.age;
        const y = up * t - (GRAVITY / 2) * t * t;
        if (y < 0 || (splash.size < 1 && i > 4)) continue;
        const wide = 0.05 + t * (0.2 + 0.25 * ((i * 0.37) % 1)) * splash.size;
        o.position.set(water.x + Math.sin(way) * wide, water.y + y, water.z + Math.cos(way) * wide);
        o.updateMatrix();
        this.#drops.setMatrixAt(n++, o.matrix);
      }
    }
    this.#drops.count = n;
    this.#drops.visible = n > 0;
    if (n) this.#drops.instanceMatrix.needsUpdate = true;
  }

  dispose(): void {
    this.#gone = true;
    this.group.removeFromParent();
    // The voxels' own material is everybody's, and stays.
    for (const m of [this.#line, this.#float, this.#rings[0]!, this.#drops]) m.geometry.dispose();
    for (const { material } of this.#rings) material.dispose();
    this.#drops.dispose();
  }
}

/** Turns a model so that its longest side hangs down, with the end that points to + at the top, and puts that end at the origin. */
export function hungUp(model: Object3D): Object3D {
  const box = new Box3().setFromObject(model), size = box.getSize(new Vector3());
  if (size.x >= size.y && size.x >= size.z) model.rotation.z = Math.PI / 2;
  else if (size.z >= size.y) model.rotation.x = -Math.PI / 2;
  const turned = box.setFromObject(model), middle = turned.getCenter(new Vector3());
  model.position.set(-middle.x, -turned.max.y, -middle.z);
  const holder = new Group();
  holder.add(model);
  return holder;
}
