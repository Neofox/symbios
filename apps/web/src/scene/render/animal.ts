import type { AnimalDeed, AnimalMode, AnimalTrust, EntityId, Slug } from "@symbios/contracts";
import { type AnimationAction, type AnimationClip, AnimationMixer, LoopOnce, LoopRepeat, MathUtils, type Object3D } from "three";
import type { Done } from "../deeds.ts";
import { wrapAngle } from "../stream/interpolation.ts";
import { Bearing, mannerOf } from "./manner.ts";

/**
 * Animal animation: a clip from what the server says the animal does and from how fast it is seen to
 * move, crossfaded. One that can be won over also shows what it just did, and how it feels (manner.ts).
 * Cosmetic only: an animal that stands never walks on the spot, whatever its mode, and one that moves
 * never slides.
 */

export type AnimalClip = "idle" | "graze" | "walk" | "run" | "rest" | "sleep" | "sit" | "eat" | "watch" | "bark" | "bow" | "shake" | "stroked";

/** What the clip and the bearing depend on besides the animal's mode and speed. */
export interface Company {
  readonly trust?: AnimalTrust | undefined;
  /** There is something in its mouth. */
  readonly carries?: boolean;
  /** Whoever strokes it is this far round from the way it faces, in radians. */
  readonly strokedFrom?: number | undefined;
  /** What it did last, a moment ago. */
  readonly done?: Done | undefined;
}

/** Metres per second from which an animal walks. */
const WALKS = 0.08;

/** From which speed an animal runs, and the speeds at which its walk and its run play as authored. */
interface Gait {
  readonly runs: number;
  readonly walk: number;
  readonly run: number;
}
const GAIT: Gait = { runs: 1.6, walk: 0.75, run: 3 };
/** Longer legs. It trots to its food, and that is a quick walk. */
const DOG: Gait = { runs: 2.3, walk: 1.1, run: 3.6 };
/** Short legs. */
const HEN: Gait = { runs: 1.1, walk: 0.5, run: 1.8 };

/** What it does once for a deed, and for how many seconds. */
const ONCE: Partial<Record<AnimalDeed, { clip: AnimalClip; seconds: number }>> = {
  barked: { clip: "bark", seconds: 1.1 }, came: { clip: "bow", seconds: 1.5 }, grew_closer: { clip: "bow", seconds: 1.5 }, came_ashore: { clip: "shake", seconds: 1.5 },
};
const ONCES: ReadonlySet<string> = new Set(["bark", "bow", "shake"]);
/** The deeds that it is glad about, and for how many seconds. */
const PLEASES: ReadonlySet<AnimalDeed> = new Set(["came", "ate", "enjoyed", "fetched", "brought", "named", "grew_closer"]);
export const GLAD_SECONDS = 6;
/** Seconds for which it pants after a run. */
const PANTS = 9;

/** A sheep has no clip for every word, and does the next best thing. */
const FALLBACK: Partial<Record<AnimalClip, AnimalClip>> = { run: "walk", eat: "graze", sit: "rest" };

const LYING: ReadonlySet<string> = new Set(["rest", "sleep"]), SEATED: ReadonlySet<string> = new Set(["sit", "stroked"]);
const height = (clip: string) => (LYING.has(clip) ? 0 : SEATED.has(clip) ? 1 : 2);

/** Seconds of the crossfade from one clip into the next: lying down and getting up take their time. */
function fadeSeconds(from: string, to: string): number {
  if (ONCES.has(to)) return 0.12;
  const far = Math.abs(height(from) - height(to));
  return far > 1 ? 0.8 : far ? 0.45 : to === "run" || from === "run" ? 0.18 : 0.3;
}

export function animalClip(mode: AnimalMode, speed: number, { strokedFrom, done }: Pick<Company, "strokedFrom" | "done"> = {}, runs = GAIT.runs): AnimalClip {
  if (speed > runs) return "run";
  if (speed > WALKS) return "walk";
  if (strokedFrom !== undefined) return "stroked";
  const once = done && ONCE[done.deed];
  // One that lies or eats stays at it.
  if (once && done.age < once.seconds && mode !== "rest" && mode !== "sleep" && mode !== "eat") return once.clip;
  return mode === "walk" || mode === "run" || mode === "flee" ? "idle" : mode;
}

/** Seconds between two blinks, and how long one takes. */
const BLINKS = 4.3, BLINK = 0.13;
const SHUT: ReadonlySet<string> = new Set(["sleep", "stroked"]);

export class AnimalController {
  readonly mixer: AnimationMixer;
  readonly #root: Object3D;
  readonly #actions = new Map<string, AnimationAction>();
  readonly #bearing: Bearing | undefined;
  readonly #eyes: Object3D[] = [];
  readonly #gait: Gait;
  /** Where in a clip this animal starts, from 0 to 1, so a flock does not chew in step. */
  readonly #phase: number;
  #current: string | undefined;
  #settled = false;
  #lived = 0;
  /** Seconds since it last ran. */
  #ran = Infinity;
  /** How far its model is turned to whoever strokes it. */
  #turned = 0;

  constructor(root: Object3D, clips: readonly AnimationClip[], id: EntityId, species?: Slug) {
    this.#root = root;
    this.mixer = new AnimationMixer(root);
    for (const c of clips) {
      const action = this.mixer.clipAction(c);
      action.setLoop(ONCES.has(c.name) ? LoopOnce : LoopRepeat, Infinity);
      action.clampWhenFinished = true;
      this.#actions.set(c.name, action);
    }
    this.#bearing = Bearing.of(root);
    this.#gait = this.#bearing ? DOG : species === "animal.hen" ? HEN : GAIT;
    for (const name of ["eye_l", "eye_r"]) {
      const eye = root.getObjectByName(name);
      if (eye) this.#eyes.push(eye);
    }
    let hash = 0;
    for (const char of id) hash = (hash * 31 + char.charCodeAt(0)) % 997;
    this.#phase = hash / 997;
  }

  get current(): string | undefined {
    return this.#current;
  }

  /** After a seek or on a new stream: the next pose is drawn at once. */
  settle(): void {
    this.#settled = false;
    this.#ran = Infinity;
    this.#bearing?.settle();
  }

  update(dt: number, mode: AnimalMode, speed: number, company: Company = {}): void {
    const { trust, carries, strokedFrom, done } = company;
    const want = animalClip(mode, speed, company, this.#gait.runs);
    const name = [want, FALLBACK[want]].find((n) => n && this.#actions.has(n)) ?? "idle";
    const next = this.#actions.get(name);
    if (!next) return;
    // Before any clip begins or ends: the mixer goes by what it wrote itself.
    this.#bearing?.lift();
    this.#lived += dt;
    this.#ran = want === "run" ? 0 : this.#ran + dt;
    if (name !== this.#current) {
      const last = this.#current === undefined ? undefined : this.#actions.get(this.#current);
      const fade = last && this.#settled ? fadeSeconds(this.#current!, name) : 0;
      if (!fade) this.mixer.stopAllAction();
      next.reset().play();
      next.time = ONCES.has(name) ? Math.min(done?.age ?? 0, next.getClip().duration) : this.#phase * next.getClip().duration;
      if (last && fade) last.crossFadeTo(next, fade, false);
      this.#current = name;
    }
    next.timeScale = name === "walk" || name === "run" ? MathUtils.clamp(speed / this.#gait[name], 0.5, 2) : 1;
    // It turns to the paw that strokes it, as the server has it do when that is over.
    const goal = trust === undefined ? 0 : strokedFrom ?? 0;
    this.#turned = this.#settled ? wrapAngle(this.#turned + wrapAngle(goal - this.#turned) * (1 - Math.exp(-dt * 7))) : goal;
    if (this.#bearing) this.#root.rotation.y = this.#turned;
    this.#settled = true;
    this.mixer.update(dt);
    if (this.#bearing && trust) {
      const glad = strokedFrom !== undefined || (done !== undefined && PLEASES.has(done.deed) && done.age < GLAD_SECONDS);
      this.#bearing.lay(mannerOf(name as AnimalClip, { trust, flees: mode === "flee", glad, carries: carries === true, ran: this.#ran < PANTS }), dt);
    }
    const blink = (this.#lived + this.#phase * BLINKS) % BLINKS < BLINK;
    for (const eye of this.#eyes) eye.scale.y = SHUT.has(name) || blink ? 0.18 : 1;
  }
}
