import type { AnimalDeed } from "@symbios/contracts";
import type { Done } from "../deeds.ts";

/**
 * The voice of a dog, made without a recording: two short barks from the chest, and a soft yip when it comes
 * or brings something. The flute's device sounds it (flute.ts), so it has the same switch. It is warm and
 * dull on purpose: whoever leaves the page open all day should be glad of it, and never start at it.
 */

export type Call = Pick<Done, "key" | "animalId" | "age"> & { readonly kind: "bark" | "yip" };

const SAYS: Partial<Record<AnimalDeed, Call["kind"]>> = { barked: "bark", came: "yip", fetched: "yip", brought: "yip" };
/** A deed older than this, in seconds, is not heard any more. */
const FRESH = 0.5;
/** Seconds from one call to the next that is heard. */
export const QUIET = 4;

/** Which of all that dogs just did is heard: one thing at a time, and then nothing for some seconds. */
export class Calls {
  #said: { key: string; at: number } | undefined;

  /** `now` is the world's time in seconds. The same call comes back as long as it is fresh. */
  next(done: readonly Done[], now: number): Call | undefined {
    // A seek back starts anew.
    if (this.#said && now < this.#said.at - 1) this.#said = undefined;
    for (const { key, deed, animalId, age } of done) {
      const kind = SAYS[deed], at = now - age;
      if (!kind || age >= FRESH) continue;
      if (this.#said?.key !== key) {
        if (this.#said && at - this.#said.at < QUIET) continue;
        this.#said = { key, at };
      }
      return { key, animalId, age, kind };
    }
    return undefined;
  }
}

/** One sound of a throat: how high it is at its start, at its height and at its end, in hertz, and how long it lasts, in seconds. */
export interface Throat {
  readonly pitch: readonly [number, number, number];
  readonly lasts: number;
  /** What the mouth lets through best, in hertz, with its share: the lower one is the chest, the upper one the open mouth. */
  readonly mouth: readonly (readonly [hertz: number, narrow: number, share: number])[];
  /** Nothing over this is heard, in hertz. */
  readonly dull: number;
  readonly breath: number;
  readonly loud: number;
  readonly wave: OscillatorType;
}
const BARK: Throat = { pitch: [165, 305, 150], lasts: 0.2, mouth: [[430, 2.2, 1.5], [860, 3, 0.75], [1500, 3, 0.16]], dull: 1900, breath: 0.5, loud: 0.3, wave: "sawtooth" };
const YIP: Throat = { pitch: [380, 610, 470], lasts: 0.13, mouth: [[620, 1.6, 1], [1250, 3, 0.2]], dull: 1800, breath: 0.12, loud: 0.17, wave: "triangle" };

/** When each sound of a call begins, in seconds after the deed, and its pitch beside the first one's. A bark is in time with the clip's jaws. */
export const SOUNDS: Record<Call["kind"], readonly (readonly [at: number, higher: number, loud: number])[]> = { bark: [[0.12, 1, 1], [0.52, 0.93, 0.85]], yip: [[0.05, 1, 1], [0.24, 1.08, 0.6]] };
/** One that should have begun longer ago than this, in seconds, is left out. */
const LATE = 0.12;

export function sound(ctx: BaseAudioContext, breath: AudioBuffer, into: AudioNode, throat: Throat, from: number, higher: number, loud: number): void {
  const { pitch: [low, high, end], lasts } = throat;
  const out = ctx.createGain(), dull = ctx.createBiquadFilter(), voice = ctx.createGain();
  dull.type = "lowpass";
  dull.frequency.value = throat.dull;
  dull.Q.value = 0.3;
  out.gain.setValueAtTime(0, from);
  out.gain.linearRampToValueAtTime(throat.loud * loud, from + 0.014);
  out.gain.setValueAtTime(throat.loud * loud, from + lasts * 0.4);
  out.gain.setTargetAtTime(0, from + lasts * 0.4, lasts * 0.2);
  dull.connect(out).connect(into);

  const cord = ctx.createOscillator();
  cord.type = throat.wave;
  cord.frequency.setValueAtTime(low * higher, from);
  cord.frequency.exponentialRampToValueAtTime(high * higher, from + lasts * 0.3);
  cord.frequency.exponentialRampToValueAtTime(end * higher, from + lasts * 1.3);
  cord.connect(voice);
  const air = ctx.createBufferSource(), puff = ctx.createGain();
  air.buffer = breath;
  puff.gain.setValueAtTime(throat.breath, from);
  puff.gain.setTargetAtTime(throat.breath * 0.15, from + 0.02, 0.03);
  air.connect(puff).connect(voice);
  for (const [hertz, narrow, share] of throat.mouth) {
    const formant = ctx.createBiquadFilter(), part = ctx.createGain();
    formant.type = "bandpass";
    // The mouth opens and shuts again.
    formant.frequency.setValueAtTime(hertz * 0.75, from);
    formant.frequency.linearRampToValueAtTime(hertz, from + lasts * 0.35);
    formant.frequency.linearRampToValueAtTime(hertz * 0.7, from + lasts * 1.3);
    formant.Q.value = narrow;
    part.gain.value = share;
    voice.connect(formant).connect(part).connect(dull);
  }
  for (const s of [cord, air]) {
    s.start(from);
    s.stop(from + lasts * 3);
  }
}

/** Lays a call out on the ear's clock. `age` is how long ago the deed was, and `loud` what the distance leaves of it. */
export function speak(ctx: BaseAudioContext, breath: AudioBuffer, into: AudioNode, { kind, age }: Pick<Call, "kind" | "age">, loud: number): void {
  for (const [at, higher, share] of SOUNDS[kind]) {
    const wait = at - age;
    if (wait > -LATE) sound(ctx, breath, into, kind === "bark" ? BARK : YIP, ctx.currentTime + Math.max(0.005, wait), higher, share * loud);
  }
}
