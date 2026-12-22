import { type Material, Mesh, type Object3D, Raycaster, Vector3 } from "three";
import { voxelMaterial } from "./materials.ts";
import { bubbledMaterial, coverByAlpha, inBubble, type Point, type SightBubble } from "./sight-bubble.ts";
import { keepCompiled } from "./terrain-lod.ts";

/**
 * What the see-through bubble (sight-bubble.ts) does to a placed object. It is never drawn partly cut:
 *
 * - a door or a window is part of the wall it is fixed in, so the round hole goes through it as through the wall;
 * - anything else stays whole. When it really hides the creature, all of it fades to a ghost.
 *
 * Shadows keep every object whole.
 */

/** Assets fixed in a wall opening. */
const FIXED = new Set(["furniture.door", "furniture.window"]);
/** How much of a ghost is drawn: a little over one of the four samples of a pixel. */
export const GHOST_COVERAGE = 0.3;
/** Seconds an object takes to fade, like the hole. */
const FADE_SECONDS = 0.2;
/** Where a body is looked for, across and up from its middle as the camera sees it, in metres. */
const BODY_POINTS = [[0, 0], [0, 0.5], [0, -0.45], [0.4, 0], [-0.4, 0]] as const;
/** An object hides the creature when it covers this many of them, and until it covers fewer than `KEEPS`. */
const HIDES = 3;
const KEEPS = 2;

/** The cut copy of each view material, shared by every fixture that draws with it. */
const cutCopies = new WeakMap<Material, Material>();

function cutCopy(m: Material): Material {
  let copy = cutCopies.get(m);
  if (copy === undefined) cutCopies.set(m, (copy = bubbledMaterial(m)));
  return copy;
}

/**
 * Stands for a cut door or window before a bubble first opens (`keepCompiled`): the program with effects (panes
 * that glow at night). Without them it is the cut terrain's program.
 */
export function keepCutCompiled(): Mesh {
  return keepCompiled(cutCopy(voxelMaterial({ fx: true })), true);
}

/** A copy of `m` that covers its `opacity` of every pixel: an even veil, still opaque to the sorter. */
function ghostCopy(m: Material): Material {
  const copy = coverByAlpha(m.clone());
  copy.name = `${m.name}_ghost`;
  copy.onBeforeCompile = m.onBeforeCompile;
  copy.customProgramCacheKey = m.customProgramCacheKey;
  return copy;
}

const caster = new Raycaster();

/** How many points of the body `model` covers, seen from the bubble's camera. */
export function pointsCovered(model: Object3D, s: SightBubble): number {
  const { view: v, body } = s;
  const eye = new Vector3(v.x, v.y, v.z);
  const back = v.w === 1 ? eye.clone().sub(body as Vector3).normalize() : eye.clone().normalize();
  const right = new Vector3(0, 1, 0).cross(back).normalize();
  const up = back.clone().cross(right);
  let covered = 0;
  for (const [x, y] of BODY_POINTS) {
    const from = new Vector3(body.x, body.y, body.z).addScaledVector(right, x).addScaledVector(up, y);
    const to = v.w === 1 ? eye.clone().sub(from) : back.clone();
    caster.far = v.w === 1 ? to.length() : Infinity;
    caster.set(from, to.normalize());
    if (caster.intersectObject(model, true).some((h) => shown(h.object, model))) covered++;
  }
  return covered;
}

// Raycaster intersects hidden variants too.
function shown(o: Object3D | null, root: Object3D): boolean {
  for (; o; o = o.parent) {
    if (!o.visible) return false;
    if (o === root) return true;
  }
  return true;
}

/** One placed object as the bubble draws it. */
export class SeeThrough {
  readonly #model: Object3D;
  readonly #fixed: boolean;
  #hides = false;
  /** How much of an unfixed object is drawn: 1 whole, `GHOST_COVERAGE` faded. */
  #coverage = 1;
  /** The materials its meshes drew with before a cut or a fade. */
  #own: Map<Mesh, Material | Material[]> | undefined;
  /**
   * Its ghost copy of each material, for its own opacity. They are kept between fades: three.js drops a program
   * with the last material that uses it, so a new copy would compile it again.
   */
  readonly #ghosts = new Map<Material, Material>();

  constructor(model: Object3D, assetId: string) {
    this.#model = model;
    this.#fixed = FIXED.has(assetId);
  }

  update(s: SightBubble | undefined, dt: number): void {
    if (this.#fixed) {
      if ((s !== undefined) === (this.#own !== undefined)) return;
      if (s === undefined) this.#restore();
      else this.#draw(cutCopy);
      return;
    }
    this.#hides = s !== undefined && pointsCovered(this.#model, s) >= (this.#hides ? KEEPS : HIDES);
    const step = ((1 - GHOST_COVERAGE) * Math.max(0, dt)) / FADE_SECONDS;
    this.#coverage = this.#hides ? Math.max(GHOST_COVERAGE, this.#coverage - step) : Math.min(1, this.#coverage + step);
    if (this.#coverage === 1) return this.#restore();
    if (this.#own === undefined) this.#draw((m) => this.#ghost(m));
    for (const g of this.#ghosts.values()) g.opacity = this.#coverage;
  }

  /** Whether a pick at `point` passes through: what the hole cuts, and a ghost. */
  passes(s: SightBubble | undefined, point: Point): boolean {
    return this.#fixed ? s !== undefined && inBubble(s, point) : this.#coverage < 0.5;
  }

  dispose(): void {
    this.#restore();
    for (const g of this.#ghosts.values()) g.dispose();
    this.#ghosts.clear();
  }

  #ghost(m: Material): Material {
    let ghost = this.#ghosts.get(m);
    if (ghost === undefined) this.#ghosts.set(m, (ghost = ghostCopy(m)));
    return ghost;
  }

  #draw(copy: (m: Material) => Material): void {
    const own = (this.#own = new Map<Mesh, Material | Material[]>());
    this.#model.traverse((o) => {
      if (!(o instanceof Mesh)) return;
      const m = o.material as Material | Material[];
      own.set(o, m);
      o.material = Array.isArray(m) ? m.map(copy) : copy(m);
    });
  }

  #restore(): void {
    if (this.#own === undefined) return;
    for (const [mesh, material] of this.#own) mesh.material = material;
    this.#own = undefined;
  }
}
