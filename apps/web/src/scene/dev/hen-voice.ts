import type { Brought } from "../restoring.ts";
import { chance } from "../typing.ts";
import { sound, type Throat } from "./dog-voice.ts";

/**
 * Two small sounds that need no recording, on the flute's device (flute.ts) like the dog's voice: a hen that
 * talks to itself now and then, and blocks that are set down where somebody builds. A hen says nothing in the
 * world's record, so when it clucks follows from the world's time: a late viewer and a pause hear the right thing.
 */

export interface Cluck {
  readonly key: string;
  readonly henId: string;
  /** Seconds since it began. It is known a little ahead, so that a device that rests has the time to wake. */
  readonly age: number;
}

/** Seconds in which a hen clucks once or not at all, how often it does, and how long before and after its beginning it is told. */
const SLOT = 5, SAYS = 0.22, AHEAD = 0.5, FRESH = 0.3;

const numberOf = (id: string): number => [...id].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 997, 7);

/** What this hen says at a moment of the world, in seconds, if it does. */
export function cluckAt(henId: string, seconds: number): Cluck | undefined {
  const hen = numberOf(henId), shift = SLOT * chance(hen, 3), k = Math.floor((seconds + AHEAD - shift) / SLOT);
  if (chance(k, hen) >= SAYS) return undefined;
  const age = seconds - shift - (k + 0.6 * chance(k, hen + 1)) * SLOT;
  return age >= -AHEAD && age < FRESH ? { key: `${henId} ${k}`, henId, age } : undefined;
}

/** How loud a hen is over a distance in metres: one hears it beside the garden, and not from above the island. */
export function clucking(distance: number): number {
  const loud = 1 / (1 + (distance / 7) ** 2);
  return loud < 0.05 ? 0 : loud;
}

const HEN: Throat = { pitch: [250, 400, 235], lasts: 0.07, mouth: [[780, 2.4, 1.2], [1650, 3, 0.5]], dull: 2300, breath: 0.22, loud: 0.13, wave: "sawtooth" };
/** Each syllable of what it says: when, in seconds, how high beside the first one, and how loud. */
export const CLUCKS: readonly (readonly (readonly [at: number, higher: number, loud: number])[])[] = [
  [[0, 1, 0.8], [0.26, 1.04, 1]],
  [[0, 0.96, 0.7], [0.2, 1, 0.8], [0.52, 1.1, 1]],
  [[0, 1, 0.9], [0.17, 0.98, 0.7], [0.34, 1.02, 0.8], [0.62, 0.9, 0.6]],
];
/** A sound that should have begun longer ago than this, in seconds, is left out. */
const LATE = 0.12;

export function cluck(ctx: BaseAudioContext, breath: AudioBuffer, into: AudioNode, { key, age }: Pick<Cluck, "key" | "age">, loud: number): void {
  const says = CLUCKS[numberOf(key) % CLUCKS.length]!, voice = 0.94 + 0.12 * chance(numberOf(key.split(" ")[0]!), 5);
  for (const [at, higher, share] of says) if (at - age > -LATE) sound(ctx, breath, into, HEN, ctx.currentTime + Math.max(0.005, at - age), higher * voice, share * loud);
}

/** When blocks are set down, in seconds after something was brought, and how heavy each is. For a whole stage there are more. */
export const KNOCKS = { few: [[0.7, 0.7], [1.02, 1]], stage: [[0.55, 0.7], [0.78, 0.9], [0.94, 0.7], [1.15, 1], [1.42, 1.15]] } as const;

/** Stone on stone, dull and short. */
export function knock(ctx: BaseAudioContext, breath: AudioBuffer, into: AudioNode, { age, done }: Pick<Brought, "age" | "done">, loud: number): void {
  for (const [at, heavy] of KNOCKS[done ? "stage" : "few"]) {
    if (at - age <= -LATE) continue;
    const from = ctx.currentTime + Math.max(0.005, at - age);
    const body = ctx.createOscillator(), gone = ctx.createGain(), grit = ctx.createBufferSource(), stone = ctx.createBiquadFilter(), short = ctx.createGain();
    body.frequency.setValueAtTime(190 / heavy, from);
    body.frequency.setTargetAtTime(105 / heavy, from, 0.02);
    gone.gain.setValueAtTime(0, from);
    gone.gain.linearRampToValueAtTime(0.2 * heavy * loud, from + 0.004);
    gone.gain.setTargetAtTime(0, from + 0.006, 0.035);
    body.connect(gone).connect(into);
    grit.buffer = breath;
    stone.type = "bandpass";
    stone.frequency.value = 900 / heavy;
    stone.Q.value = 0.9;
    short.gain.setValueAtTime(0.22 * heavy * loud, from);
    short.gain.setTargetAtTime(0, from + 0.002, 0.018);
    grit.connect(stone).connect(short).connect(into);
    for (const s of [body, grit]) {
      s.start(from);
      s.stop(from + 0.4);
    }
  }
}
