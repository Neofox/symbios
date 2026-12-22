import type { Vec3 } from "@symbios/contracts";

/**
 * How high a walking creature is drawn. The kernel changes its height at once where it crosses from one
 * block onto the next. The drawn body climbs and descends over some distance instead, so it keeps its pace,
 * stops where the walk stops and does the same at any replay speed. Pure and cosmetic.
 */

/** The world Y of the floor within about one block of `y`, or undefined without one. */
export type Floor = (x: number, y: number, z: number) => number | undefined;

/** Half a block before a step up the boots reach its edge: there the body starts to rise. */
export const STEP_LEAD = 0.25;
/** Metres up or down per metre walked, over a single step. */
const PACE = 1.6;
/** Steps in one direction no farther apart than this are stairs, climbed on one even slope. */
const STAIRS = 0.65;
/** How fast a creature that has stopped on a step goes the rest of the way, in metres per second. */
const SETTLE = 1;
/** A greater height than this, in metres, is no step but another place. */
const JUMP = 1.1;
/** Metres between two looks at the floor ahead. */
const STRIDE = 1 / 16;

/** How far ahead a creature's way matters to its height: to the next step up, and one step of a stair more. */
export const LOOK_AHEAD = STEP_LEAD + STAIRS;

/** The steps along `way` from `from`, whose Y is the floor there: how far off each is, and the floor behind it. */
export function stepsAhead(floor: Floor, from: Vec3, way: readonly { x: number; z: number }[], metres = LOOK_AHEAD): { at: number; y: number }[] {
  const steps: { at: number; y: number }[] = [];
  let { x, y, z } = from;
  let walked = 0, next = STRIDE;
  for (const p of way) {
    const length = Math.hypot(p.x - x, p.z - z);
    for (; next <= walked + length && next <= metres; next += STRIDE) {
      const f = (next - walked) / length;
      const here = floor(x + (p.x - x) * f, y, z + (p.z - z) * f);
      if (here === undefined) return steps;
      if (here !== y) steps.push({ at: next, y: here });
      y = here;
    }
    walked += length;
    ({ x, z } = p);
  }
  return steps;
}

export class Feet {
  #y: number | undefined;
  #x = 0;
  #z = 0;
  #floor = 0;
  #goal = 0;
  #pace = PACE;
  /** The last step it crossed: metres walked since, and whether it went up (1) or down (-1). */
  #since = Infinity;
  #way = 0;

  /** The next height is the floor's, with no slope to it: after a seek or on a new stream. */
  settle(): void {
    this.#y = undefined;
  }

  /** Something else holds the creature here, such as a ladder. It walks on from there. */
  hold({ x, y, z }: Vec3): void {
    this.#at(x, y, z, y);
  }

  /**
   * The height to draw a creature at that the server has at `at`. `way` is where it walks from there, and
   * `seconds` the time played since the last call.
   */
  place(at: Vec3, floor: Floor, way: readonly { x: number; z: number }[], seconds: number): number {
    const here = floor(at.x, at.y, at.z);
    if (here === undefined || this.#y === undefined) return this.#at(at.x, here ?? at.y, at.z, here ?? at.y);
    const walked = Math.hypot(at.x - this.#x, at.z - this.#z);
    const before = this.#since + walked;
    const ahead = stepsAhead(floor, { x: at.x, y: here, z: at.z }, way);
    const up = ahead[0] && ahead[0].at <= STEP_LEAD && ahead[0].y > here ? ahead[0] : undefined;
    const goal = up?.y ?? here;
    if (goal !== this.#goal) {
      const rise = goal - this.#goal, sign = Math.sign(rise), edge = up?.at ?? 0;
      const beyond = ahead.find((s) => s !== up);
      const run = Math.min(this.#way === sign ? before + edge : Infinity, beyond && Math.sign(beyond.y - goal) === sign ? beyond.at - edge : Infinity);
      // Two in one place, as where the ground is dug away under it, have no run.
      this.#pace = run <= STAIRS ? Math.abs(rise) / Math.max(run, STRIDE) : PACE;
      this.#goal = goal;
    }
    if (here !== this.#floor) {
      this.#way = Math.sign(here - this.#floor);
      this.#since = 0;
    } else this.#since = before;
    this.#floor = here;
    this.#x = at.x;
    this.#z = at.z;
    const gap = goal - this.#y, most = Math.max(walked * this.#pace, seconds * SETTLE);
    return (this.#y = Math.abs(gap) <= most || Math.abs(gap) > JUMP ? goal : this.#y + Math.sign(gap) * most);
  }

  #at(x: number, y: number, z: number, floor: number): number {
    this.#x = x;
    this.#z = z;
    this.#floor = this.#goal = floor;
    this.#since = Infinity;
    return (this.#y = y);
  }
}
