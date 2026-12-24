import { MathUtils, type Object3D } from "three";

/** The lid of a chest. It is up while somebody puts something in or takes something out, and a moment longer. */

/** How far back it opens, in degrees, and the seconds up and down again. */
const OPEN = 68, UP = 0.32, DOWN = 0.5;
/** Seconds that it waits for a second pawful before it falls shut. */
const WAITS = 0.7;

export class Lid {
  readonly #node: Object3D;
  /** What shows that the chest holds something. */
  readonly #contents: Object3D | undefined;
  #up = 0;
  #alone = Infinity;

  /** The lid of a model that has one, or nothing. */
  static of(model: Object3D): Lid | undefined {
    const node = model.getObjectByName("lid");
    return node && new Lid(node, model.getObjectByName("contents"));
  }

  private constructor(node: Object3D, contents: Object3D | undefined) {
    this.#node = node;
    this.#contents = contents;
  }

  /** `busy` while somebody is at it, and `full` when there is something in it. Returns whether the lid moved. */
  update(busy: boolean, full: boolean, dt: number, atOnce: boolean): boolean {
    this.#alone = busy ? 0 : atOnce ? Infinity : this.#alone + dt;
    const goal = this.#alone <= WAITS ? 1 : 0;
    this.#up = atOnce ? goal : MathUtils.clamp(goal, this.#up - dt / DOWN, this.#up + dt / UP);
    if (this.#contents) this.#contents.visible = full && this.#up > 0;
    const turn = -OPEN * MathUtils.DEG2RAD * MathUtils.smoothstep(this.#up, 0, 1);
    if (this.#node.rotation.x === turn) return false;
    this.#node.rotation.x = turn;
    return true;
  }
}
