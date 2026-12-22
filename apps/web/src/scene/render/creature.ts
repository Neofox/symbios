import type { Activity, Entity, Vec3 } from "@symbios/contracts";
import { type AnimationAction, type AnimationClip, AnimationMixer, LoopOnce, LoopRepeat, MathUtils, type Object3D, Vector3 } from "three";
import { type VisualPose, wrapAngle } from "../stream/interpolation.ts";
import type { Ground } from "../blocks/ground.ts";
import { shoreContact, type WaterContact } from "./action-contact.ts";

/**
 * Creature animation: picks a clip from the authoritative activity (kind,
 * phase) and from how far the visual pose actually moved, then crossfades.
 * Procedural layers on top: gaze toward the action target, blinking, sprout
 * droop from the energy need. Cosmetic only: nothing here decides that an
 * action happened; a held pose plays idle, never a walk.
 */

export type ClipName = "idle" | "walk" | "run" | "gather" | "eat" | "drink" | "sleep" | "rest" | "plant" | "water" | "craft" | "work" | "inspect";

/**
 * Whether a creature lies down: it is asleep, or it performs a sleep. Resting sits up. The sleep clip and
 * the level slice's lower cut both follow this.
 */
export function liesDown(asleep: boolean | undefined, activity: Activity | undefined): boolean {
  return asleep === true || (activity?.kind === "sleep" && activity.phase === "perform");
}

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
      // Only a surface or bound marker calls for the deep shore dip.
      // A carried serving uses the authored hand-to-mouth movement.
      return activity.targetPosition || activity.targetEntityId ? "drink" : "eat";
    case "sleep":
      return "sleep";
    case "rest":
      return "rest";
    case "plant":
    case "water":
    case "craft":
      return activity.kind;
    case "place":
    case "pick_up":
    case "dig":
    case "build_block":
    case "clear":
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
  plant: ["work", "gather", "idle"],
  water: ["work", "gather", "idle"],
  craft: ["work", "gather", "idle"],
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
  readonly #muzzle: Object3D | undefined;
  readonly #restPosition: Vector3;
  readonly #restYaw: number;
  readonly #offset = new Vector3();
  #yawOffset = 0;
  readonly #mouthPosition = new Vector3();
  readonly #contactPosition = new Vector3();
  #bankSample: { ground: Ground | undefined; x: number; y: number; z: number; yaw: number; tx: number; ty: number; tz: number; body: string | undefined; contact: WaterContact | undefined } | undefined;
  #sipEpoch: string | undefined;
  #lastSipTick = -1;
  readonly #sipsAtTick = new Set<string>();
  readonly clipLog: string[] = [];

  constructor(root: Object3D, clips: AnimationClip[]) {
    this.root = root;
    this.#restPosition = root.position.clone();
    this.#restYaw = root.rotation.y;
    this.#muzzle = root.getObjectByName("muzzle");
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
    const want = clipForActivity(pose.activity, pose.visualSpeed, liesDown(entity.creature?.asleep, pose.activity));
    // Aim the animated clone at the sampled work target. The entity root
    // keeps the server's yaw. Ease back as the work or water clip fades.
    const working = want === "work" || want === "craft" || want === "gather" || want === "plant" || want === "water";
    const aim = working && targetLocalYaw !== undefined ? targetLocalYaw : 0;
    const release = Math.exp(-dt * 14);
    this.#offset.multiplyScalar(release);
    this.#yawOffset = wrapAngle(this.#yawOffset + wrapAngle(aim - this.#yawOffset) * (1 - release));
    this.root.position.copy(this.#restPosition).add(this.#offset);
    this.root.rotation.y = this.#restYaw + this.#yawOffset;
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
    const g = targetLocalYaw !== undefined && !sleeping && want !== "drink" ? MathUtils.clamp(wrapAngle(targetLocalYaw - this.#yawOffset), -0.7, 0.7) : 0;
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

  /** New playback/driver. A resync within a stream retains the consumed commands. */
  resetWaterContact(): void {
    this.#bankSample = undefined;
    this.#sipEpoch = undefined;
    this.#lastSipTick = -1;
    this.#sipsAtTick.clear();
    this.#offset.set(0, 0, 0);
    this.#yawOffset = 0;
  }

  /** Align the authored dip to the actual water surface. Return one impact at mouth contact. */
  reachWater(pose: VisualPose, ground: Ground | undefined, target: Vec3 | undefined, epoch: string | undefined, fresh: boolean, body?: string): WaterContact | undefined {
    const activity = pose.activity;
    const parent = this.root.parent;
    if (this.#current !== "drink" || activity?.kind !== "drink" || activity.phase !== "perform" || !target || !parent || !this.#muzzle) return;
    if (epoch !== this.#sipEpoch) {
      this.resetWaterContact();
      this.#sipEpoch = epoch;
    }
    const cached = this.#bankSample;
    if (!cached || cached.ground !== ground || cached.x !== pose.x || cached.y !== pose.y || cached.z !== pose.z || cached.yaw !== pose.yaw || cached.tx !== target.x || cached.ty !== target.y || cached.tz !== target.z || cached.body !== body) {
      this.#bankSample = { ground, x: pose.x, y: pose.y, z: pose.z, yaw: pose.yaw, tx: target.x, ty: target.y, tz: target.z, body, contact: ground ? shoreContact(ground, pose, target, body) : undefined };
    }
    const contact = this.#bankSample?.contact;
    if (!contact) return;
    const weight = this.#actions.get("drink")!.getEffectiveWeight();
    this.#yawOffset = wrapAngle(Math.atan2(contact.x - pose.x, contact.z - pose.z) - pose.yaw) * weight;
    this.root.rotation.y = this.#restYaw + this.#yawOffset;
    this.root.position.copy(this.#restPosition);
    // Align only the clone, in the entity's local frame. Keep the boots at
    // bank height through the bow, until the final centimetres of contact.
    parent.worldToLocal(this.#contactPosition.set(contact.x, contact.y, contact.z));
    parent.worldToLocal(this.#muzzle.getWorldPosition(this.#mouthPosition));
    this.#offset.subVectors(this.#contactPosition, this.#mouthPosition).clampLength(0, 0.30);
    const extend = MathUtils.smoothstep(weight, 0.45, 1);
    this.#offset.x *= extend;
    this.#offset.z *= extend;
    this.#offset.y *= MathUtils.smoothstep(weight, 0.94, 1);
    this.root.position.add(this.#offset);
    if (weight < 0.999 || this.#mouthPosition.add(this.#offset).distanceTo(this.#contactPosition) > 0.015) return;
    if (activity.startedTick < this.#lastSipTick) return;
    if (activity.startedTick > this.#lastSipTick) {
      this.#lastSipTick = activity.startedTick;
      this.#sipsAtTick.clear();
    }
    if (this.#sipsAtTick.has(activity.commandId)) return;
    this.#sipsAtTick.add(activity.commandId);
    return fresh ? contact : undefined;
  }
}
