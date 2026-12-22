import type { Vec3 } from "@symbios/contracts";
import { MathUtils } from "three";
import type { Stance } from "./perch.ts";

/**
 * The leaf of a door, which the viewer swings open for a creature and closes behind it. The kernel has no
 * open or closed door: it lets a creature walk through any. So the leaf follows where creatures are drawn
 * and where they walk, never a command or a name. Pure and cosmetic.
 *
 * The door's own frame: x along the doorway, z through it, the origin in its middle on the floor. A leaf
 * turned about its hinge alone would stand, open, in half of the doorway's width, where creatures walk.
 * It turns about an axis on the face of the wall instead, as on a wide-throw hinge, and folds back
 * against that wall.
 */

/** A leaf as authored: its hinge in the door's frame, and its box about that hinge, in metres. */
export interface Leaf {
  readonly hinge: { readonly x: number; readonly z: number };
  readonly min: Vec3;
  readonly max: Vec3;
}

export interface Doorway extends Stance {
  /** Half its width and half the depth of its wall, in metres. */
  readonly halfWidth: number;
  readonly halfDepth: number;
  readonly leaf: Leaf;
}

export interface Walker extends Vec3 {
  readonly yaw: number;
  /** Metres per second. */
  readonly speed: number;
  /** Where it walks from here (PoseInterpolator.way). One that stands goes nowhere. */
  readonly way: readonly { x: number; z: number }[];
}

/** Whether a world point is inside a block or another object. */
export type Solid = (x: number, y: number, z: number) => boolean;

/** Open all the way, 5 degrees off the wall. */
export const WIDE = (175 * Math.PI) / 180;
/** With less room than this on both sides the leaf stays shut. */
const LEAST = (80 * Math.PI) / 180;
/**
 * The axis stands this far beyond the hinge, on the face of the wall. Folded back, the leaf leaves twice as
 * much of the wall free beside the doorway: room for the shoulders of a creature in the nearer column.
 */
const SET_BACK = 0.17;
/** From a creature's middle to the farthest of its body, in metres. */
const BODY = 0.5;
/** Farther above or below the doorway's floor than this it is on another one. */
const FLOOR = 1.1;
/** A creature this near the wall's middle, between the jambs, stands in the doorway. */
const INSIDE = 0.3;
/** The seconds of walking at which a creature's way to the door counts, on top of its body. */
const AHEAD = 0.5;
/** A creature walks at least this fast, however slowly it has begun (m/s). */
const WALK = 1.2;
/** A creature nearer than it could have come since the last frame, at this speed (m/s) and this far off (metres), turned in. */
const HURRY = 3;
const LATE = 0.15;
/**
 * How long the leaf waits before it closes, opens and closes, in seconds. While it waits a creature walks out
 * of its swing, or turns to pass in front of it, and then the leaf has not begun to close.
 */
const HOLD = 1.1;
const OPENS = 0.45;
const CLOSES = 0.7;

/** The leaf's place in the door's frame, turned by `turn` radians: toward +Z when positive. */
export function leafAt({ hinge }: Leaf, halfDepth: number, turn: number): { x: number; z: number; yaw: number } {
  const ax = hinge.x + Math.sign(hinge.x) * SET_BACK, az = Math.sign(turn) * halfDepth;
  const dx = hinge.x - ax, dz = hinge.z - az;
  const sin = Math.sin(turn), cos = Math.cos(turn);
  return { x: ax + dx * cos - dz * sin, z: az + dx * sin + dz * cos, yaw: 0 - turn };
}

/** How far the leaf can open toward `side` before it meets something, up to WIDE. */
export function roomFor(door: Doorway, side: 1 | -1, solid: Solid): number {
  const { min, max } = door.leaf;
  const inset = 0.01, steps = 17;
  const along = [0, 0.25, 0.5, 0.75, 1].map((f) => MathUtils.lerp(min.x + inset, max.x - inset, f));
  const across = [min.z + inset, max.z - inset];
  const up: number[] = [];
  for (let y = min.y + 0.1; y < max.y; y += 0.45) up.push(y);
  const sin = Math.sin(door.yaw), cos = Math.cos(door.yaw);
  for (let i = 1; i <= steps; i++) {
    const at = leafAt(door.leaf, door.halfDepth, (side * WIDE * i) / steps);
    const s = Math.sin(at.yaw), c = Math.cos(at.yaw);
    for (const lx of along) for (const lz of across) {
      const x = at.x + lx * c + lz * s, z = at.z - lx * s + lz * c;
      const wx = door.x + x * cos + z * sin, wz = door.z - x * sin + z * cos;
      if (up.some((y) => solid(wx, door.y + y, wz))) return (WIDE * (i - 1)) / steps;
    }
  }
  return WIDE;
}

interface Local {
  x: number;
  z: number;
  /** Which way it faces through the doorway: 1 toward +Z. */
  facing: 1 | -1;
  /** Metres to go until it is in the doorway, on a way that leads through it. */
  coming: number;
  /** Metres since it was in the doorway, on a way that leads from it. */
  leaving: number;
  speed: number;
}

/** A creature in the door's frame, or undefined on another floor. */
function toLocal(door: Doorway, w: Walker): Local | undefined {
  if (Math.abs(w.y - door.y) > FLOOR) return undefined;
  const sin = Math.sin(door.yaw), cos = Math.cos(door.yaw);
  const local = (p: { x: number; z: number }) => ({ x: (p.x - door.x) * cos - (p.z - door.z) * sin, z: (p.x - door.x) * sin + (p.z - door.z) * cos });
  const at = local(w);
  const through = (x: number) => Math.abs(x) <= door.halfWidth;
  let coming = Infinity, leaving = Infinity, walked = 0, from = at;
  let facing: 1 | -1 = Math.cos(w.yaw - door.yaw) < 0 ? -1 : 1;
  for (const p of w.way) {
    const to = local(p), length = Math.hypot(to.x - from.x, to.z - from.z);
    if (length < 1e-6) continue;
    const dx = (to.x - from.x) / length, dz = (to.z - from.z) / length;
    const until = -from.z / dz; // metres along this leg to the middle of the wall
    if (from === at && until < 0 && through(from.x + dx * until)) {
      leaving = -until;
      facing = dz < 0 ? -1 : 1;
    }
    if (until >= 0 && until <= length && through(from.x + dx * until)) {
      coming = walked + until;
      facing = dz < 0 ? -1 : 1;
      break;
    }
    walked += length;
    from = to;
  }
  return { ...at, facing, coming, leaving, speed: Math.max(WALK, w.speed) };
}

/** How far along its way a creature matters to a door, in metres. */
export const DOOR_AHEAD = 3;

export class Door {
  /** From 0, shut, to 1, open as wide as it goes. */
  #open = 0;
  #side: 1 | -1 = 1;
  #wide = WIDE;
  #hold = 0;

  /** Whether the leaf stands in its frame. */
  get shut(): boolean {
    return this.#open === 0;
  }

  /**
   * The leaf's turn after `seconds` more: 0 is shut, positive open toward +Z. `atOnce` puts it where
   * the creatures as they are would have it, with no swing.
   */
  update(door: Doorway, walkers: readonly Walker[], solid: Solid, seconds: number, atOnce = false): number {
    if (atOnce) this.#open = this.#hold = 0;
    let wanted = false, soonest = Infinity;
    for (const w of walkers) {
      const l = toLocal(door, w);
      if (!l) continue;
      const inside = Math.abs(l.x) <= door.halfWidth && Math.abs(l.z) <= INSIDE;
      let reach = BODY + l.speed * AHEAD;
      if (this.#open === 0 && !wanted) {
        // Only one that comes or stands in it opens a shut door, away from itself when there is as much room there.
        const passed = atOnce && l.leaving <= this.#sweep(door) + BODY;
        if (!inside && !passed && l.coming > reach + this.#sweep(door)) continue;
        const away = roomFor(door, l.facing, solid), toward = roomFor(door, -l.facing as 1 | -1, solid);
        if (Math.max(away, toward) < LEAST) continue;
        // Toward it, the leaf has to be past before the body is there. For one that turned in nearer than that it
        // is too late: away from it, any room to open will do.
        const past = reach + this.#sweep(door), late = !atOnce && (inside || l.coming < past - LATE - seconds * HURRY);
        const back = away < toward && !(late && away >= LEAST);
        if (back) reach = past;
        if (!inside && !passed && l.coming > reach) continue;
        this.#side = back ? (-l.facing as 1 | -1) : l.facing;
        this.#wide = back ? toward : away;
        wanted = true;
      } else if (inside || l.coming <= reach || !this.#clear(door, l)) wanted = true;
      if (inside) soonest = 0;
      else if (l.coming < Infinity) soonest = Math.min(soonest, Math.max(0, l.coming - BODY) / l.speed);
    }
    this.#hold = wanted ? HOLD : Math.max(0, this.#hold - seconds);
    if (atOnce) this.#open = wanted ? 1 : 0;
    else if (this.#hold > 0 && (wanted || this.#open > 0)) {
      // One that turned in right at the door gets it open faster.
      this.#open = Math.min(1, this.#open + seconds / MathUtils.clamp(soonest, OPENS / 2, OPENS));
    } else this.#open = Math.max(0, this.#open - seconds / CLOSES);
    return this.shut ? 0 : this.#side * this.#wide * MathUtils.smoothstep(this.#open, 0, 1);
  }

  /** From the leaf's axis to its far corner, in metres. */
  #sweep({ leaf, halfDepth }: Doorway): number {
    return Math.hypot(leaf.max.x + SET_BACK, halfDepth - leaf.min.z);
  }

  /** Whether the leaf can close without touching a body there. */
  #clear(door: Doorway, { x, z }: Local): boolean {
    const { hinge, min, max } = door.leaf;
    const across = Math.max(0, hinge.x + min.x - x, x - hinge.x - max.x);
    const through = Math.max(0, hinge.z + min.z - z, z - hinge.z - max.z);
    if (Math.hypot(across, through) < BODY) return false;
    const ax = hinge.x + Math.sign(hinge.x) * SET_BACK;
    return z * this.#side < 0 || Math.hypot(x - ax, z - this.#side * door.halfDepth) >= this.#sweep(door) + BODY;
  }
}
