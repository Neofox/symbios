import type { Activity, Entity } from "@symbios/contracts";
import { type AnimationAction, type AnimationClip, AnimationMixer, LoopOnce, LoopRepeat, MathUtils, type Object3D } from "three";
import type { VisualPose } from "../stream/interpolation.ts";

/**
 * Creature animation: picks a clip from the authoritative activity (kind,
 * phase) and from how far the visual pose actually moved, then crossfades.
 * Procedural layers on top: gaze toward the action target, blinking, sprout
 * droop from the energy need. Cosmetic only: nothing here decides that an
 * action happened; a held pose plays idle, never a walk.
 */

export type ClipName = "idle" | "walk" | "run" | "gather" | "eat" | "drink" | "sleep" | "rest" | "work" | "inspect";

/** Clip for an activity, before checking which clips the asset actually has. */
export function clipForActivity(activity: Activity | undefined, visualSpeed: number, asleep: boolean): ClipName {
  if (asleep) return "sleep";
  if (visualSpeed > 1.7) return "run";
  if (visualSpeed > 0.12) return "walk";
  if (!activity || activity.phase !== "perform") return "idle";
  switch (activity.kind) {
    case "gather":
      return "gather";
    case "eat":
      return "eat";
    case "drink":
      return "drink";
    case "sleep":
      return "sleep";
    case "rest":
      return "rest";
    case "plant":
    case "water":
    case "craft":
    case "place":
      return "work";
    case "inspect":
      return "inspect";
    case "move_to":
    case "wait":
      return "idle";
  }
}

/** Falls back gracefully when an asset lacks a clip. */
const FALLBACK: Record<ClipName, ClipName[]> = {
  idle: [],
  walk: ["idle"],
  run: ["walk", "idle"],
  gather: ["work", "idle"],
  eat: ["gather", "idle"],
  drink: ["eat", "gather", "idle"],
  sleep: ["rest", "idle"],
  rest: ["idle"],
  work: ["gather", "idle"],
  inspect: ["idle"],
};

export class CreatureController {
  readonly root: Object3D;
  readonly mixer: AnimationMixer;
  readonly #actions = new Map<string, AnimationAction>();
  #current: string | undefined;
  #head: Object3D | undefined;
  #eyes: Object3D[] = [];
  #sprout: Object3D | undefined;
  #blinkTimer = 2;
  #blink = 0;
  #gaze = 0;
  #headRest = 0;
  #sproutRest = 0;
  readonly clipLog: string[] = [];

  constructor(root: Object3D, clips: AnimationClip[]) {
    this.root = root;
    this.mixer = new AnimationMixer(root);
    for (const c of clips) {
      const a = this.mixer.clipAction(c);
      a.setLoop(c.name === "wake" ? LoopOnce : LoopRepeat, Infinity);
      this.#actions.set(c.name, a);
    }
    this.#head = root.getObjectByName("head");
    this.#sprout = root.getObjectByName("sprout");
    root.traverse((o) => {
      if (o.name === "eye_l" || o.name === "eye_r") this.#eyes.push(o);
    });
    this.#headRest = this.#head?.rotation.y ?? 0;
    this.#sproutRest = this.#sprout?.rotation.z ?? 0;
    this.play("idle", 0);
  }

  get current(): string | undefined {
    return this.#current;
  }

  resolve(want: ClipName): string | undefined {
    for (const n of [want, ...FALLBACK[want]]) if (this.#actions.has(n)) return n;
    return undefined;
  }

  play(want: ClipName, fade = 0.28): void {
    const name = this.resolve(want);
    if (!name || name === this.#current) return;
    const next = this.#actions.get(name)!;
    const prev = this.#current ? this.#actions.get(this.#current) : undefined;
    next.reset();
    next.enabled = true;
    next.setEffectiveWeight(1);
    next.play();
    if (prev && fade > 0) prev.crossFadeTo(next, fade, false);
    else if (prev) prev.stop();
    this.#current = name;
    this.clipLog.push(name);
    if (this.clipLog.length > 32) this.clipLog.shift();
  }

  /**
   * @param targetLocalYaw yaw of the action target relative to the body, if any
   */
  update(dt: number, entity: Entity, pose: VisualPose, targetLocalYaw: number | undefined): void {
    const asleep = entity.creature?.asleep ?? false;
    const want = clipForActivity(pose.activity, pose.visualSpeed, asleep || pose.activity?.kind === "sleep" && pose.activity.phase === "perform");
    this.play(want);
    const cur = this.#current ? this.#actions.get(this.#current) : undefined;
    if (cur && (this.#current === "walk" || this.#current === "run")) {
      const nominal = this.#current === "run" ? 2.2 : 1.0;
      cur.timeScale = MathUtils.clamp(pose.visualSpeed / nominal, 0.6, 1.8);
    } else if (cur) cur.timeScale = 1;
    // Overlays are additive on top of the clip: restore rest values first, so
    // nodes the clip does not animate do not accumulate.
    if (this.#head) this.#head.rotation.y = this.#headRest;
    if (this.#sprout) this.#sprout.rotation.z = this.#sproutRest;
    this.mixer.update(dt);

    // Gaze: turn the head toward the target, limited, and only when awake and not walking fast.
    const sleeping = this.#current === "sleep";
    const g = targetLocalYaw !== undefined && !sleeping ? MathUtils.clamp(targetLocalYaw, -0.7, 0.7) : 0;
    this.#gaze += (g - this.#gaze) * Math.min(1, dt * 4);
    if (this.#head) this.#head.rotation.y += this.#gaze;
    // Blink (eyes squash), never while asleep (eyes stay closed by the clip).
    this.#blinkTimer -= dt;
    if (this.#blinkTimer <= 0) {
      this.#blink = 0.14;
      this.#blinkTimer = 2.2 + Math.random() * 3.5;
    }
    if (this.#blink > 0) this.#blink -= dt;
    const closed = sleeping ? 1 : this.#blink > 0 ? 1 : 0;
    for (const e of this.#eyes) e.scale.y = closed ? 0.2 : 1;
    // Sprout droops as energy falls.
    if (this.#sprout) {
      const energy = entity.creature?.needs.energy ?? 1;
      this.#sprout.rotation.z += (1 - energy) * 0.5 + (sleeping ? 0.35 : 0);
    }
  }
}
