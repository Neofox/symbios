import type { AnimalMode, EntityId } from "@symbios/contracts";
import { type AnimationAction, type AnimationClip, AnimationMixer, MathUtils, type Object3D } from "three";

/**
 * Animal animation: a clip from what the server says the animal does and from how fast it is seen to
 * move, crossfaded. Cosmetic only: an animal that stands never walks on the spot, whatever its mode,
 * and one that moves never slides.
 */

export type AnimalClip = "idle" | "graze" | "walk" | "run" | "rest" | "sleep";

/** Metres per second from which an animal walks, and from which one that can run does. */
const WALKS = 0.08;
const RUNS = 1.6;
/** The speeds at which the walk and the run play as authored. */
const PACE: Partial<Record<AnimalClip, number>> = { walk: 0.75, run: 3 };
const LYING: ReadonlySet<string> = new Set(["rest", "sleep"]);

export function animalClip(mode: AnimalMode, speed: number): AnimalClip {
  if (speed > RUNS) return "run";
  if (speed > WALKS) return "walk";
  return mode === "graze" || mode === "rest" || mode === "sleep" ? mode : "idle";
}

export class AnimalController {
  readonly mixer: AnimationMixer;
  readonly #actions = new Map<string, AnimationAction>();
  /** Where in a clip this animal starts, from 0 to 1, so a flock does not chew in step. */
  readonly #phase: number;
  #current: string | undefined;
  #settled = false;

  constructor(root: Object3D, clips: readonly AnimationClip[], id: EntityId) {
    this.mixer = new AnimationMixer(root);
    for (const c of clips) this.#actions.set(c.name, this.mixer.clipAction(c));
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
  }

  update(dt: number, mode: AnimalMode, speed: number): void {
    const want = animalClip(mode, speed);
    const name = this.#actions.has(want) ? want : want === "run" ? "walk" : "idle";
    const next = this.#actions.get(name);
    if (!next) return;
    if (name !== this.#current) {
      const last = this.#current === undefined ? undefined : this.#actions.get(this.#current);
      const fade = last && this.#settled ? (LYING.has(name) !== LYING.has(this.#current!) ? 0.8 : 0.3) : 0;
      if (!fade) this.mixer.stopAllAction();
      next.reset().play();
      next.time = this.#phase * next.getClip().duration;
      if (last && fade) last.crossFadeTo(next, fade, false);
      this.#current = name;
    }
    const pace = PACE[name as AnimalClip];
    next.timeScale = pace === undefined ? 1 : MathUtils.clamp(speed / pace, 0.5, 2);
    this.#settled = true;
    this.mixer.update(dt);
  }
}
