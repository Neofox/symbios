import { AnimationClip, Euler, MathUtils, type Object3D, Quaternion, QuaternionKeyframeTrack, VectorKeyframeTrack } from "three";
import { BURSTS, ROUND, STROKES, type Stroke } from "../typing.ts";

/**
 * The clips that belong to a thing in the creature's paws as much as to the creature, and so stand here and
 * not in its asset: the flute hangs on its mouth and the drum before its belly (entities.ts), and the machine's screen shows what its
 * paws strike (desk.ts).
 */

/** Degrees about x, y and z. */
type Turn = readonly [x: number, y: number, z: number];
type Key = readonly [seconds: number, turn: Turn];

/** Puts a clip together, and leaves out the parts that the model has not. */
class Posing {
  readonly #root: Object3D;
  readonly #seconds: number;
  readonly #tracks: (QuaternionKeyframeTrack | VectorKeyframeTrack)[] = [];

  constructor(root: Object3D, seconds: number) {
    this.#root = root;
    this.#seconds = seconds;
  }

  /** It ends as it began. */
  keys(name: string, keys: readonly Key[]): void {
    if (!this.#root.getObjectByName(name)) return;
    const all = [...keys, [this.#seconds, keys[0]![1]] as const];
    this.#tracks.push(new QuaternionKeyframeTrack(`${name}.quaternion`, all.map(([at]) => at),
      all.flatMap(([, [x, y, z]]) => new Quaternion().setFromEuler(new Euler(x * MathUtils.DEG2RAD, y * MathUtils.DEG2RAD, z * MathUtils.DEG2RAD)).toArray())));
  }

  /** Evenly spread over the loop. */
  turn(name: string, ...turns: Turn[]): void {
    this.keys(name, turns.map((t, i) => [(i / turns.length) * this.#seconds, t]));
  }

  /** Voxels from where it hangs, for the whole clip. */
  move(name: string, x: number, y: number, z: number): void {
    const at = this.#root.getObjectByName(name)?.position;
    if (at) this.#tracks.push(new VectorKeyframeTrack(`${name}.position`, [0], [at.x + x / 16, at.y + y / 16, at.z + z / 16]));
  }

  clip(name: string): AnimationClip {
    return new AnimationClip(name, this.#seconds, this.#tracks);
  }
}

/**
 * Playing the flute, which lies across its mouth: both paws up at it, and the body sways from side to
 * side while a boot beats the time. Two beats a loop, and the renderer sets the tempo from the tune.
 */
export function playingClip(root: Object3D): AnimationClip {
  const p = new Posing(root, 2);
  p.turn("body", [0, 0, 3], [0, 0, 0], [0, 0, -3], [0, 0, 0]);
  p.turn("leg_l", [0, 0, -3], [0, 0, 0], [0, 0, 3], [0, 0, 0]);
  p.turn("leg_r", [0, 0, -3], [-16, 0, 0], [0, 0, 3], [-16, 0, 0]);
  p.turn("head", [3, 5, 4], [-2, 0, 0], [3, -5, -4], [-2, 0, 0]);
  p.turn("arm_r", [-106, 0, 4], [-103, 0, 4], [-106, 0, 4], [-103, 0, 4]);
  p.turn("arm_l", [-103, 0, -26], [-106, 0, -26], [-103, 0, -26], [-106, 0, -26]);
  p.move("arm_r", 0, 0, 1);
  p.move("arm_l", 0, 0, 1);
  p.turn("tail", [0, -18, 0], [0, 0, 0], [0, 18, 0], [0, 0, 0]);
  p.turn("sprout", [0, 0, 6], [-6, 0, 0], [0, 0, -6], [-6, 0, 0]);
  return p.clip("play");
}
/** Eighths of a tune in one loop of that clip: two beats. */
export const PLAYED_EIGHTHS = 8;

/**
 * Drumming: the paws wait over the skin, and each beat of the tune brings one of them down on it
 * (creature.ts). The clip is the rest of it, in the same time as the flute's: it rocks over the drum, nods
 * on the beat and stamps with one boot and then the other.
 */
export function drummingClip(root: Object3D): AnimationClip {
  const p = new Posing(root, 2);
  p.turn("body", [7, 4, 3], [2, 0, 0], [7, -4, -3], [2, 0, 0]);
  p.turn("leg_l", [-7, -4, -3], [-20, 0, 0], [-7, 4, 3], [-2, 0, 0]);
  p.turn("leg_r", [-7, -4, -3], [-2, 0, 0], [-7, 4, 3], [-20, 0, 0]);
  p.turn("head", [9, 0, 5], [-5, 0, 0], [9, 0, -5], [-5, 0, 0]);
  p.turn("arm_r", [-80, 0, 34]);
  p.turn("arm_l", [-80, 0, -34]);
  p.move("arm_r", 0, 0, 1);
  p.move("arm_l", 0, 0, 1);
  p.turn("tail", [0, -20, 0], [0, 0, 0], [0, 20, 0], [0, 0, 0]);
  p.turn("sprout", [8, 0, 7], [-8, 0, 0], [8, 0, -7], [-8, 0, 0]);
  return p.clip("drum");
}
/** Degrees that an arm comes down from where that clip holds it to the skin of the drum. */
export const BEAT = 11;

/** An arm over the keys, on a key, and at rest on the edge of the desk, in degrees forward from hanging down. */
const OVER = -92, STRUCK = -82, IDLE = -84;
/** How far the arms turn in to the keys, and how much farther or less for a key at the side. */
const INWARD = 24, ASIDE = 7;
/** Seconds that a paw goes down before the stroke, and up after it. */
const DOWN = 0.05, UP = 0.06;

/** One arm's strokes of a round: `side` is 1 for the right one. */
function arm(side: 1 | -1, strokes: readonly Stroke[]): Key[] {
  const over = (aside: number): Turn => [OVER, 0, side * (INWARD + ASIDE * aside)], still: Turn = [IDLE, 0, side * INWARD];
  const keys: Key[] = [[0, still]];
  for (const [from, to] of BURSTS) {
    const mine = strokes.filter((s) => s.at >= from && s.at < to);
    for (const { at, aside } of mine) keys.push([at - DOWN, over(aside)], [at, [STRUCK, 0, side * (INWARD + ASIDE * aside)]], [at + UP, over(aside)]);
    // Up from the edge of the desk before the first one, and back after the last.
    if (mine.length) keys.push([mine[0]!.at - 0.3, still], [mine.at(-1)!.at + 0.4, still]);
  }
  return keys.sort((a, b) => a[0] - b[0]);
}

/**
 * Sitting at its machine: a row of quick strokes, a look at the screen, and another one. While it reads
 * what the machine wrote it holds its head aside. The pivot is the top of the stool.
 */
export function typingClip(root: Object3D): AnimationClip {
  const p = new Posing(root, ROUND);
  p.move("body", 0, -4.5, 0);
  p.keys("body", [[0, [2, 0, 0]], [2.5, [4, 0, 0]], [5.4, [-3, 0, 1]], [7, [-3, 0, 1]], [7.7, [4, 0, 0]], [12, [3, 0, 0]], [13, [-2, 0, 0]]]);
  p.keys("head", [
    [0, [5, 0, 0]], [1.2, [8, -3, 0]], [2.4, [3, 0, 0]], [3.2, [8, 3, 0]], [4.3, [2, 0, 0]],
    [5.1, [0, 4, 12]], [6.5, [1, 4, 13]], [7.2, [4, 0, 0]], [8.6, [8, -4, 0]], [10.1, [3, 0, 0]], [11, [8, 2, 0]],
    [12.3, [1, 0, 0]], [12.9, [0, -4, -10]], [13.5, [1, -4, -9]],
  ]);
  p.keys("arm_r", arm(1, STROKES.filter((s) => s.paw === "right")));
  p.keys("arm_l", arm(-1, STROKES.filter((s) => s.paw === "left")));
  p.move("arm_r", 0, 0, 1);
  p.move("arm_l", 0, 0, 1);
  p.move("leg_l", 0, 0.5, 2);
  p.move("leg_r", 0, 0.5, 2);
  p.turn("leg_l", [-46, 0, 6], [-40, 0, 6], [-46, 0, 6], [-38, 0, 6]);
  // A boot beats while it reads.
  p.keys("leg_r", [[0, [-42, 0, -6]], [4.8, [-42, 0, -6]], [5.1, [-54, 0, -6]], [5.4, [-42, 0, -6]], [5.7, [-54, 0, -6]], [6, [-42, 0, -6]], [6.3, [-54, 0, -6]], [6.6, [-42, 0, -6]]]);
  p.turn("tail", ...[8, -8, 8, -8, 14, -14].map((y): Turn => [-20, y, 0]));
  p.turn("sprout", [0, 0, -4], [-4, 0, 2], [0, 0, 5], [-4, 0, -2]);
  return p.clip("type");
}
