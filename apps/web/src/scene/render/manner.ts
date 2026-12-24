import type { AnimalTrust } from "@symbios/contracts";
import { Euler, MathUtils, type Object3D, Quaternion } from "three";
import type { AnimalClip } from "./animal.ts";

/**
 * How an animal that can be won over holds itself. Its clips say what it does, and this says how it feels
 * about it: a strange dog carries its tail low and its ears laid back, one that is used to a creature
 * hardly lifts them, and a friend wags. It comes on top of whatever clip plays. Cosmetic only.
 */
export interface Manner {
  /** Degrees that the tail is raised over the place where the clip holds it, and its end beside that. */
  readonly tail: number;
  readonly tip: number;
  /** Degrees that it wags to each side, and how often a second. */
  readonly wag: number;
  readonly beats: number;
  /** Degrees that the ears stand forward of the place where the clip has them. Laid back is less than nothing. */
  readonly ears: number;
  /** Degrees that the head hangs, and voxels that the body crouches. */
  readonly head: number;
  readonly low: number;
  /** Degrees that the mouth is open. */
  readonly jaw: number;
  /** From 0 to 1: it lets its tongue hang out, and its breath goes quickly. */
  readonly pants: number;
}

const NOTHING: Manner = { tail: 0, tip: 0, wag: 0, beats: 0, ears: 0, head: 0, low: 0, jaw: 0, pants: 0 };

/** On its feet, and seated or lying, where the tail is on the ground and can only sweep over it. */
const MOODS: Record<AnimalTrust, { readonly up: Partial<Manner>; readonly down: Partial<Manner> }> = {
  strange: { up: { tail: -80, tip: -26, ears: -56, head: 9, low: 0.8 }, down: { ears: -46, head: 5 } },
  used_to_it: { up: { tail: -20, tip: -8, wag: 7, beats: 1.1, ears: -12 }, down: { wag: 6, beats: 0.8, ears: -8 } },
  friend: { up: { tail: 26, tip: 18, wag: 22, beats: 2.3, ears: 5 }, down: { wag: 20, beats: 1.5, ears: 5 } },
};
/** Running away: the tail between its legs. */
const AFRAID: Partial<Manner> = { tail: -78, tip: -40, ears: -70, head: 4, low: 0.3 };
/** Something good just happened to it. The whole rear goes with the tail. */
const GLAD: Partial<Manner> = { wag: 36, beats: 3.8, ears: -14 };
const DOWN: ReadonlySet<AnimalClip> = new Set(["sit", "stroked", "rest"]);
/** How far its teeth are apart with something between them. */
const HOLDS = 15;

export interface Mood {
  readonly trust: AnimalTrust;
  /** It runs from somebody. */
  readonly flees?: boolean;
  readonly glad?: boolean;
  /** There is something in its mouth. */
  readonly carries?: boolean;
  /** It ran a moment ago. */
  readonly ran?: boolean;
}

export function mannerOf(clip: AnimalClip, { trust, flees = false, glad = false, carries = false, ran = false }: Mood): Manner {
  if (clip === "sleep") return NOTHING;
  const jaw = carries ? HOLDS : 0;
  if (flees) return { ...NOTHING, ...AFRAID, jaw };
  const down = DOWN.has(clip), mood = MOODS[trust][down ? "down" : "up"];
  const calm: Manner = { ...NOTHING, ...mood, jaw, ...(clip === "eat" ? { head: 0 } : {}) };
  // In a gallop the tail flies behind it, even a low one.
  if (clip === "run") return { ...calm, wag: 0, tail: Math.max(calm.tail, -50) };
  if (clip === "bark") return { ...calm, wag: 0, tail: Math.max(calm.tail, 0), tip: Math.max(calm.tip, 0), ears: 8, head: 0, low: 0 };
  const happy = glad ? { ...calm, ...GLAD, tail: down ? calm.tail : Math.max(calm.tail, 8), tip: Math.max(calm.tip, 0), head: 0, low: 0 } : calm;
  const still = clip === "sit" || clip === "rest" || clip === "watch" || clip === "idle";
  return { ...happy, pants: trust !== "strange" && ran && still && !carries ? 1 : 0 };
}

const TURN = new Quaternion(), ANGLES = new Euler();
const TAU = Math.PI * 2;
/** Shares of the wag that its rear and the end of its tail take, and how much later the end is, in radians. */
const REAR = 0.16, TIP = 0.8, LATER = 0.9;
/** How quickly one manner goes over into the next, in shares a second. */
const EASE = 6;
/** Breaths a second while it pants. */
const BREATHS = 3.4;

const LEGS = ["fore_l", "fore_r", "hind_l", "hind_r"] as const;
type Part = "tail" | "tail_tip" | "hips" | "ear_l" | "ear_r" | "head" | "jaw" | "tongue" | "body" | (typeof LEGS)[number];

/** Puts a manner on the parts of a model, on top of where its clips left them. */
export class Bearing {
  readonly #parts = new Map<Part, { node: Object3D; turned: Quaternion; y: number; z: number }>();
  #now: Manner = NOTHING;
  #wagged = 0;
  #breathed = 0;
  #settled = false;

  /** The bearing of a model with a tail to wag, or nothing. */
  static of(model: Object3D): Bearing | undefined {
    return model.getObjectByName("tail_tip") && model.getObjectByName("jaw") ? new Bearing(model) : undefined;
  }

  private constructor(model: Object3D) {
    for (const name of ["tail", "tail_tip", "hips", "ear_l", "ear_r", "head", "jaw", "tongue", "body", ...LEGS] as const) {
      const node = model.getObjectByName(name);
      if (node) this.#parts.set(name, { node, turned: new Quaternion(), y: 0, z: 0 });
    }
    this.#keep();
  }

  /** The next manner is there at once. */
  settle(): void {
    this.#settled = false;
  }

  /** Before the clips move on: every part back to where they had it. The mixer does not write a value that did not change. */
  lift(): void {
    for (const { node, turned, y, z } of this.#parts.values()) {
      node.quaternion.copy(turned);
      node.position.y = y;
      node.position.z = z;
    }
  }

  #keep(): void {
    for (const p of this.#parts.values()) {
      p.turned.copy(p.node.quaternion);
      p.y = p.node.position.y;
      p.z = p.node.position.z;
    }
  }

  /** After the clips. */
  lay(want: Manner, dt: number): void {
    this.#keep();
    const share = this.#settled ? 1 - Math.exp(-dt * EASE) : 1, was = this.#now;
    this.#settled = true;
    const to = (key: keyof Manner) => MathUtils.lerp(was[key], want[key], share);
    const m = this.#now = { tail: to("tail"), tip: to("tip"), wag: to("wag"), beats: to("beats"), ears: to("ears"), head: to("head"), low: to("low"), jaw: to("jaw"), pants: to("pants") };
    this.#wagged = (this.#wagged + dt * m.beats * TAU) % TAU;
    this.#breathed = (this.#breathed + dt * BREATHS * TAU) % TAU;
    const side = Math.sin(this.#wagged), breath = 0.5 + 0.5 * Math.sin(this.#breathed);
    this.#raise("tail", m.tail);
    this.#aside("tail", m.wag * side);
    this.#raise("tail_tip", m.tip);
    this.#aside("tail_tip", m.wag * TIP * Math.sin(this.#wagged - LATER));
    this.#aside("hips", -m.wag * REAR * side);
    this.#raise("ear_r", m.ears);
    // The folded one is heavier.
    this.#raise("ear_l", m.ears * 0.6);
    this.#raise("head", m.head);
    this.#raise("jaw", Math.max(m.jaw, m.pants * (13 + 5 * breath)));
    const tongue = this.#parts.get("tongue")?.node, body = this.#parts.get("body")?.node;
    if (tongue) {
      tongue.position.z += (m.pants * (1.6 + 0.5 * breath)) / 16;
      this.#raise("tongue", m.pants * 16);
    }
    if (body) body.position.y -= (m.low + m.pants * 0.12 * breath) / 16;
    // It crouches with bent legs. Its paws stay where they are.
    for (const leg of LEGS) {
      const node = this.#parts.get(leg)?.node;
      if (node) node.position.y += m.low / 16;
    }
  }

  /** Turns a part about its own cross axis: up behind, down in front. */
  #raise(part: Part, degrees: number): void {
    if (degrees) this.#parts.get(part)?.node.quaternion.premultiply(TURN.setFromEuler(ANGLES.set(degrees * MathUtils.DEG2RAD, 0, 0)));
  }

  #aside(part: Part, degrees: number): void {
    if (degrees) this.#parts.get(part)?.node.quaternion.multiply(TURN.setFromEuler(ANGLES.set(0, degrees * MathUtils.DEG2RAD, 0)));
  }
}
