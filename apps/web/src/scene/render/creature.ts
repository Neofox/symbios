import type { Activity, AnimalHandling, Entity, Vec3 } from "@symbios/contracts";
import { type AnimationAction, type AnimationClip, AnimationMixer, Euler, LoopOnce, LoopRepeat, MathUtils, type Object3D, Quaternion, Vector3 } from "three";
import { type VisualPose, wrapAngle } from "../stream/interpolation.ts";
import type { Ground } from "../blocks/ground.ts";
import type { Paws } from "../tune.ts";
import { ROUND } from "../typing.ts";
import { shoreContact, type WaterContact } from "./action-contact.ts";
import { BEAT, drummingClip, PLAYED_EIGHTHS, playingClip, typingClip } from "./clips.ts";
import type { Perch, Stance } from "./perch.ts";

/**
 * Creature animation: picks a clip from the authoritative activity (kind,
 * phase) and from how far the visual pose actually moved, then crossfades.
 * It eases the model onto the bed, seat, stool at a desk or rungs it is given (perch.ts) and
 * back to the entity's own position. Procedural layers on top: gaze toward the
 * action target, blinking and drowsy eyes, sprout droop from the energy need, the
 * rod that is raised to throw its line and to draw it in, and the beats of a drum.
 * Cosmetic only: nothing here decides that an action happened; a held pose
 * plays idle, never a walk.
 */

export type ClipName = "idle" | "walk" | "run" | "gather" | "eat" | "drink" | "sleep" | "rest" | "plant" | "water" | "craft" | "work" | "inspect"
  | "climb" | "cling" | "ladder_work" | "dig" | "dig_ahead" | "build" | "build_ahead" | "pick_up" | "sit" | "wake" | "tired" | "play" | "drum" | "fish" | "type"
  | "call" | "feed" | "stroke" | "throw" | "point";

/** What the clip depends on besides the activity itself. */
export interface Around {
  /** What the creature lies, sits or hangs on. */
  perch?: Perch["kind"] | undefined;
  /** Between two steps of a ladder, or moving up or down it. */
  climbing?: boolean;
  /** The block it digs stands above its feet. */
  ahead?: boolean;
  /** It just woke. */
  waking?: boolean;
  tired?: boolean;
  /** What it plays on is a drum. */
  drums?: boolean;
  /** It holds something that it has just picked up. */
  finds?: boolean;
}

/**
 * Whether a creature lies down: it is asleep, or it performs a sleep. Resting sits up. The sleep clip
 * follows this.
 */
export function liesDown(asleep: boolean | undefined, activity: Activity | undefined): boolean {
  return asleep === true || (activity?.kind === "sleep" && activity.phase === "perform");
}

/**
 * Whether a creature dozes: its mind is away, and its body waits for it where it is. It lies down on
 * the spot, never in a bed beside it, and on a ladder it holds on.
 */
export function dozes(creature: Entity["creature"], perch?: Perch): boolean {
  return creature?.dozingSince !== undefined && perch?.kind !== "ladder";
}

/** Whether a height, as a part of a block, is a whole step of a ladder: the first pose of the climb, where its paws and boots hold. */
export function onStep(rung: number): boolean {
  return Math.min(rung, 1 - rung) <= 0.04;
}

/** Clip for an activity, before checking which clips the asset actually has. */
export function clipForActivity(activity: Activity | undefined, visualSpeed: number, asleep: boolean, around: Around = {}): ClipName {
  if (asleep) return "sleep";
  if (around.perch === "ladder") return around.climbing ? "climb" : worksOnLadder(activity) ? "ladder_work" : "cling";
  if (visualSpeed > 1.7) return "run";
  if (visualSpeed > 0.12) return "walk";
  const clip = activity?.phase === "perform" ? performClip(activity, around) : "idle";
  return clip !== "idle" ? clip : around.waking ? "wake" : around.finds ? "inspect" : around.tired ? "tired" : "idle";
}

/** Whether the action takes a paw off the rungs. */
function worksOnLadder(activity: Activity | undefined): boolean {
  if (activity?.phase !== "perform") return false;
  const { kind } = activity;
  return kind === "dig" || kind === "build_block" || kind === "place" || kind === "pick_up" || kind === "clear" || kind === "gather" || kind === "fish";
}

/** What it does with an animal. */
const HANDLING: Record<AnimalHandling, ClipName> = { call: "call", feed: "feed", stroke: "stroke", throw: "throw", name: "point" };

function performClip(activity: Activity, around: Around): ClipName {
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
      return around.perch === "desk" ? "type" : around.perch === "seat" ? "sit" : "rest";
    case "plant":
    case "water":
    case "craft":
      return activity.kind;
    case "dig":
    case "break_ice":
      return around.ahead ? "dig_ahead" : "dig";
    case "place":
    case "build_block":
      return around.ahead ? "build_ahead" : "build";
    case "pick_up":
      return "pick_up";
    case "clear":
    case "inscribe":
    case "post_letter":
      return "work";
    case "put_in":
    case "take_out":
      // Both paws are in the chest.
      return "gather";
    case "play":
      return around.drums ? "drum" : "play";
    case "fish":
      return "fish";
    case "inspect":
      return "inspect";
    case "handle_animal":
      return activity.how ? HANDLING[activity.how] : "inspect";
    case "move_to":
    case "wait":
      return "idle";
  }
}

/** The clips that turn the body toward the action's target, or toward the fire that it rests at. */
const AIMED: ReadonlySet<ClipName> = new Set(["rest", "work", "craft", "gather", "plant", "water", "dig", "dig_ahead", "build", "build_ahead", "pick_up", "fish", "call", "feed", "throw", "point"]);
/** The clips that last as long as their action. What leaves the paw at the end of one leaves it at the end of the other. */
const TIMED: ReadonlySet<string> = new Set(["call", "feed", "stroke", "throw", "point"]);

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
  climb: ["walk", "idle"],
  cling: ["idle"],
  ladder_work: ["work", "gather", "idle"],
  dig: ["work", "gather", "idle"],
  dig_ahead: ["dig", "work", "gather", "idle"],
  build: ["work", "gather", "idle"],
  build_ahead: ["build", "work", "gather", "idle"],
  pick_up: ["work", "gather", "idle"],
  sit: ["rest", "idle"],
  wake: ["idle"],
  tired: ["idle"],
  play: ["eat", "gather", "idle"],
  drum: ["gather", "idle"],
  fish: ["rest", "idle"],
  type: ["sit", "rest", "idle"],
  call: ["idle"],
  feed: ["gather", "idle"],
  stroke: ["gather", "idle"],
  throw: ["gather", "idle"],
  point: ["inspect", "idle"],
};

/** Below this energy it stands slumped. */
const TIRED = 0.3;
/** A block whose middle is this far over the feet is struck ahead, not down at (metres). */
const AHEAD = 0.5;
/** Faster than this up or down a ladder it climbs (m/s). */
const CLIMB_SPEED = 0.1;
/** Seconds to move onto a perch and off it, and the height of the hop on the way (metres). */
const EASE: Record<Perch["kind"], { seconds: number; hop: number }> = { bed: { seconds: 0.9, hop: 0.14 }, seat: { seconds: 0.7, hop: 0.1 }, desk: { seconds: 0.7, hop: 0.1 }, rug: { seconds: 0.8, hop: 0.06 }, ladder: { seconds: 0.2, hop: 0 }, beside: { seconds: 0.5, hop: 0 } };
/** When the eyes are shut in the stretch and the yawn, as parts of the clip. */
const SHUT: Partial<Record<ClipName, readonly [number, number]>> = { wake: [0.36, 0.66], tired: [0.53, 0.73] };
/** How far a tired creature's eyes open. */
const DROWSY = 0.55;
/** What moves when a rod is raised, and its share: the arm that holds it, the other paw on it, and the back. */
const RAISES = [["arm_r", -1], ["arm_l", -0.8], ["body", -0.12]] as const;
const ACROSS = new Vector3(1, 0, 0), TURN = new Quaternion();

/** Seconds of the crossfade into `next`. Lying down and getting up take as long as the way to the bed. */
function fadeSeconds(prev: string | undefined, next: string): number {
  if (prev === "sleep" || next === "sleep") return 0.65;
  // The arm swings on after what it threw.
  if (prev === "throw" || prev === "feed") return 0.45;
  const rungs = (n: string | undefined) => n === "climb" || n === "cling" || n === "ladder_work";
  return rungs(prev) || rungs(next) ? 0.18 : 0.28;
}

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
  /** The overlaid nodes as the clips left them: the mixer does not write a value that did not change. */
  readonly #headClip = { position: new Vector3(), rotation: new Euler() };
  #sproutClip = 0;
  readonly #raises: { node: Object3D; share: number; clip: Quaternion }[] = [];
  /** Where its paws are over the drum that it plays (tune.ts). */
  paws: Paws | undefined;
  /** It has just picked up what is in its paw. */
  finds = false;
  /** Degrees that it raises its fishing rod over the place where the clip holds it (cast.ts). */
  lift = 0;
  /** Seconds of the world's time. Its paws strike the keys by them, and its machine writes by them (typing.ts). */
  clock = 0;
  /** Seconds since its action began, by the same time. */
  into = 0;
  readonly #muzzle: Object3D | undefined;
  readonly #restPosition: Vector3;
  readonly #restYaw: number;
  readonly #offset = new Vector3();
  #yawOffset = 0;
  /** From the entity's own stance to where the model is drawn, on the world's axes: now, and as its last ease began. */
  readonly #shift: Stance = { x: 0, y: 0, z: 0, yaw: 0 };
  readonly #shiftFrom: Stance = { x: 0, y: 0, z: 0, yaw: 0 };
  #perch: Perch | undefined;
  #ease = EASE.bed;
  #eased = Infinity;
  /** Unset until the first frame, and after a seek: then the next frame is drawn in place, with no ease. */
  #seen: { y: number; asleep: boolean } | undefined;
  #rise = 0;
  /** Seconds left of the stretch after a sleep. */
  #waking = 0;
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
    // Only the creature has a mouth to play with and paws to type with. Whatever else has clips keeps to its own.
    for (const c of this.#muzzle ? [...clips, playingClip(root), drummingClip(root), typingClip(root)] : clips) {
      const a = this.mixer.clipAction(c);
      a.setLoop(c.name === "wake" ? LoopOnce : LoopRepeat, Infinity);
      a.clampWhenFinished = true;
      this.#actions.set(c.name, a);
    }
    this.#head = root.getObjectByName("head");
    this.#sprout = root.getObjectByName("sprout");
    for (const [name, share] of RAISES) {
      const node = root.getObjectByName(name);
      if (node) this.#raises.push({ node, share: share * MathUtils.DEG2RAD, clip: new Quaternion() });
    }
    root.traverse((o) => {
      if (o.name === "eye_l" || o.name === "eye_r") this.#eyes.push(o);
    });
    this.#keepClipPose();
    this.play("idle", 0);
  }

  get current(): string | undefined {
    return this.#current;
  }

  resolve(want: ClipName): string | undefined {
    for (const n of [want, ...FALLBACK[want]]) if (this.#actions.has(n)) return n;
    return undefined;
  }

  play(want: ClipName, seconds?: number): void {
    const name = this.resolve(want);
    if (!name || name === this.#current) return;
    const fade = seconds ?? fadeSeconds(this.#current, name);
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
   * @param targetLocalYaw yaw of the action target relative to the entity, if any
   * @param perch the bed, seat or rungs the model is drawn on, if any
   * @param targetRise height of the action target over the entity's feet, in metres
   */
  update(dt: number, entity: Entity, pose: VisualPose, targetLocalYaw: number | undefined, perch?: Perch, targetRise = 0): void {
    const asleep = liesDown(entity.creature?.asleep, pose.activity) || dozes(entity.creature, perch);
    const energy = entity.creature?.needs.energy ?? 1;
    const seen = this.#seen;
    if (seen?.asleep && !asleep) this.#waking = this.#actions.get("wake")?.getClip().duration ?? 0;
    else if (asleep || !seen) this.#waking = 0;
    if (dt > 0) this.#rise += ((seen ? (pose.y - seen.y) / dt : 0) - this.#rise) * Math.min(1, dt * 10);
    const want = clipForActivity(pose.activity, pose.visualSpeed, asleep, {
      perch: perch?.kind,
      // The climb's walk ends on a whole step. Held between two, as in a paused replay, it keeps the climb's pose there.
      climbing: Math.abs(this.#rise) > CLIMB_SPEED || (perch?.rung !== undefined && !onStep(perch.rung)),
      ahead: targetRise > AHEAD,
      waking: this.#waking > 0,
      tired: energy < TIRED,
      drums: this.paws !== undefined,
      finds: this.finds,
    });
    // One stretch: anything else it does ends it.
    this.#waking = want === "wake" ? this.#waking - dt : 0;
    this.#movePerch(dt, perch, seen !== undefined);
    this.#seen = { y: pose.y, asleep };
    // Aim the animated clone at the sampled work target. The entity root
    // keeps the server's yaw. Ease back as the work or water clip fades.
    const aim = AIMED.has(want) && targetLocalYaw !== undefined && perch === undefined ? targetLocalYaw : 0;
    const release = Math.exp(-dt * 14);
    this.#offset.multiplyScalar(release);
    this.#yawOffset = wrapAngle(this.#yawOffset + wrapAngle(aim - this.#yawOffset) * (1 - release));
    this.#placeModel();
    this.play(want, seen ? undefined : 0);
    const cur = this.#current ? this.#actions.get(this.#current) : undefined;
    if (cur && (this.#current === "walk" || this.#current === "run")) {
      const nominal = this.#current === "run" ? 2.2 : 1.0;
      cur.timeScale = MathUtils.clamp(pose.visualSpeed / nominal, 0.6, 1.8);
    } else if (cur && this.#current === "climb" && perch?.rung !== undefined) {
      // One loop is one block of rungs, so the paws and boots stay on theirs at any speed, up or down.
      cur.timeScale = 0;
      cur.time = perch.rung * cur.getClip().duration;
    } else if (cur && TIMED.has(this.#current!)) {
      cur.timeScale = 0;
      cur.time = MathUtils.clamp(this.into, 0, cur.getClip().duration - 1e-3);
    } else if (cur && this.#current === "type") {
      cur.timeScale = 0;
      cur.time = MathUtils.euclideanModulo(this.clock, ROUND);
    } else if (cur && (this.#current === "play" || this.#current === "drum") && pose.activity?.tune) {
      cur.timeScale = (cur.getClip().duration * 1000) / (PLAYED_EIGHTHS * pose.activity.tune.eighthMillis);
    } else if (cur) cur.timeScale = 1;
    // Overlays are additive on top of the clip: put back what the clips left first, so
    // values the mixer does not write again do not accumulate.
    if (this.#head) {
      this.#head.position.copy(this.#headClip.position);
      this.#head.rotation.copy(this.#headClip.rotation);
    }
    if (this.#sprout) this.#sprout.rotation.z = this.#sproutClip;
    for (const r of this.#raises) r.node.quaternion.copy(r.clip);
    this.mixer.update(dt);
    this.#keepClipPose();
    if (this.#current === "fish" && this.lift) for (const r of this.#raises) r.node.quaternion.premultiply(TURN.setFromAxisAngle(ACROSS, r.share * this.lift));
    if (this.#current === "drum" && this.paws) {
      const { right, left } = this.paws;
      for (const { node } of this.#raises) {
        const over = node.name === "arm_r" ? right : node.name === "arm_l" ? left : 1;
        node.quaternion.premultiply(TURN.setFromAxisAngle(ACROSS, (1 - over) * BEAT * MathUtils.DEG2RAD));
      }
    }

    // Gaze: turn the head toward the target, limited, and only when awake and not walking fast.
    const sleeping = this.#current === "sleep";
    const seated = perch !== undefined && perch.kind !== "ladder" && perch.kind !== "beside";
    const turned = this.#yawOffset + this.#shift.yaw;
    const g = targetLocalYaw !== undefined && !sleeping && !seated && want !== "drink" ? MathUtils.clamp(wrapAngle(targetLocalYaw - turned), -0.7, 0.7) : 0;
    this.#gaze += (g - this.#gaze) * Math.min(1, dt * 4);
    if (this.#head) this.#head.rotation.y += this.#gaze;
    // Blink (eyes squash), never while asleep (eyes stay closed by the clip).
    this.#blinkTimer -= dt;
    if (this.#blinkTimer <= 0) {
      this.#blink = 0.14;
      this.#blinkTimer = 2.2 + Math.random() * 3.5;
    }
    if (this.#blink > 0) this.#blink -= dt;
    const shut = SHUT[this.#current as ClipName];
    const at = cur ? cur.time / cur.getClip().duration : 0;
    const closed = sleeping || this.#blink > 0 || (shut !== undefined && at > shut[0] && at < shut[1]);
    for (const e of this.#eyes) e.scale.y = closed ? 0.2 : this.#current === "tired" ? DROWSY : 1;
    // Sprout droops as energy falls.
    if (this.#sprout) {
      this.#sprout.rotation.z += (1 - energy) * 0.5 + (sleeping ? 0.35 : 0);
    }
  }

  /** What the overlays move, as the clips alone pose it. */
  #keepClipPose(): void {
    if (this.#head) {
      this.#headClip.position.copy(this.#head.position);
      this.#headClip.rotation.copy(this.#head.rotation);
    }
    if (this.#sprout) this.#sproutClip = this.#sprout.rotation.z;
    for (const r of this.#raises) r.clip.copy(r.node.quaternion);
  }

  /** Moves the drawn model on toward `perch`, or toward the entity's own stance without one. */
  #movePerch(dt: number, perch: Perch | undefined, ease: boolean): void {
    if (perch?.id !== this.#perch?.id) {
      Object.assign(this.#shiftFrom, this.#shift);
      this.#ease = EASE[(perch ?? this.#perch)!.kind];
      this.#eased = 0;
    }
    this.#perch = perch;
    if (!ease) this.#eased = Infinity;
    this.#eased += dt;
  }

  /** The model under its entity: on or on its way to its perch, plus the reach and aim of its action. */
  #placeModel(): void {
    const { root } = this;
    const parent = root.parent;
    const perch = this.#perch, a = this.#shiftFrom, s = this.#shift;
    const { seconds, hop } = this.#ease;
    const f = MathUtils.smoothstep(this.#eased, 0, seconds);
    const px = parent?.position.x ?? 0, py = parent?.position.y ?? 0, pz = parent?.position.z ?? 0, pyaw = parent?.rotation.y ?? 0;
    const to = (from: number, goal: number) => from + (goal - from) * f;
    s.x = to(a.x, perch ? perch.x - px : 0);
    s.y = to(a.y, perch ? perch.y - py : 0) + hop * Math.sin(Math.PI * f);
    s.z = to(a.z, perch ? perch.z - pz : 0);
    s.yaw = wrapAngle(a.yaw + wrapAngle((perch ? wrapAngle(perch.yaw - pyaw) : 0) - a.yaw) * f);
    const sin = Math.sin(pyaw), cos = Math.cos(pyaw);
    root.position.copy(this.#restPosition).add(this.#offset);
    root.position.x += s.x * cos - s.z * sin;
    root.position.y += s.y;
    root.position.z += s.x * sin + s.z * cos;
    root.rotation.y = this.#restYaw + this.#yawOffset + s.yaw;
  }

  /** After a seek or on a new stream: the next frame draws the creature in place, with no ease and no stretch. */
  settle(): void {
    this.#seen = undefined;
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
