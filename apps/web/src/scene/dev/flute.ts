import type { Splash } from "../cast.ts";
import { type Playing, type Sound, soundsOf } from "../tune.ts";
import { chance } from "../typing.ts";
import type { Brought } from "../restoring.ts";
import { type Call, speak } from "./dog-voice.ts";
import { type Cluck, cluck, clucking, knock } from "./hen-voice.ts";

/**
 * The voice of the creature's flute and of its drum, made from oscillators and a little breath, without a recording.
 * It keeps time with the world: each frame says how far the tune is, and the tones of the next moment
 * are laid out from there. So whoever comes late, or turns the sound on, hears it from the right place.
 * The plop of a fishing float and of a catch that leaves the water come from the same device, and so do the
 * crackle of a fire near by, a dog's voice (dog-voice.ts), a hen's, and the blocks where somebody builds (hen-voice.ts).
 *
 * A browser lets a page sound only once somebody clicked or pressed a key: `wake` is for that moment.
 */

/** Seconds of the tune that are laid out ahead of the ear. */
const AHEAD = 0.25;
/** The world's clock and the ear's may drift this far apart, in seconds, before the tune is set right. */
const SLACK = 0.06;
/** A tone with less than this left is not worth beginning, in seconds. */
const SHORTEST = 0.08;
/** After this long without a tune the audio device is given back, in seconds. */
const IDLE = 3;
const LOUDNESS = 0.2;

export const hertz = (pitch: number): number => 440 * 2 ** ((pitch - 69) / 12);

/** How loud the flute is over a distance in metres: near by whole, over the yard still clear, and nothing from above the island. */
export function hearing(distance: number): number {
  const loud = 1 / (1 + (distance / 26) ** 2);
  return loud < 0.01 ? 0 : loud;
}

interface From {
  readonly distance: number;
  /** -1 is left and 1 is right. */
  readonly pan: number;
}

/** What is heard now, and from where. */
export interface Heard extends Playing, From {}

/** A line that is on its way through the air or out of the water, and what it stirred last. */
export interface Fishing extends From {
  readonly splash: Splash | undefined;
}

/** A fire that burns. */
export interface Burning extends From {
  /** In a stove, so that one hears it through the door. */
  readonly closed: boolean;
}

/** How loud a fire is over a distance in metres: whole beside it, faint across the yard, and nothing from farther off. A stove's is softer. */
export function crackling({ distance, closed }: Pick<Burning, "distance" | "closed">): number {
  const loud = (closed ? 0.4 : 1) / (1 + (distance / 5) ** 2);
  return loud < 0.03 ? 0 : loud;
}

/** A dog that calls, a hen that clucks, or blocks that are set down. */
export type Called = From & (Call | (Cluck & { readonly kind: "cluck" }) | (Brought & { readonly kind: "blocks" }));
/** So many of them are remembered, so that none is heard twice when another one comes in between. */
const REMEMBERED = 8;

/** A splash that is older than this, in seconds, is over. */
const FRESH = 0.25;

interface Tone {
  /** Lets it die away from this moment on. */
  end(at: number): void;
}

/** What the tones run through: how far away and where the player is, and a little of the air around it. */
interface Way {
  readonly into: AudioNode;
  readonly level: GainNode;
  readonly pan: StereoPannerNode;
  readonly breath: AudioBuffer;
}

function noise(ctx: BaseAudioContext, seconds: number, channels: number, shape: (t: number) => number): AudioBuffer {
  const buffer = ctx.createBuffer(channels, Math.ceil(seconds * ctx.sampleRate), ctx.sampleRate);
  for (let c = 0; c < channels; c++) {
    const data = buffer.getChannelData(c);
    for (let i = 0; i < data.length; i++) data[i] = (Math.random() * 2 - 1) * shape(i / data.length);
  }
  return buffer;
}

function wayTo(ctx: AudioContext): Way {
  const into = ctx.createGain(), level = ctx.createGain(), pan = ctx.createStereoPanner(), air = ctx.createConvolver(), wet = ctx.createGain();
  level.gain.value = 0;
  wet.gain.value = 0.3;
  air.buffer = noise(ctx, 1.4, 2, (t) => (1 - t) ** 4);
  into.connect(level);
  into.connect(air).connect(wet).connect(level);
  level.connect(pan).connect(ctx.destination);
  return { into, level, pan, breath: noise(ctx, 1, 1, () => 1) };
}

/** One tone: it swells, trembles a little once it stands, and has the breath in it that made it. */
function blow(ctx: AudioContext, way: Way, pitch: number, from: number, until: number): Tone {
  const f = hertz(pitch), length = until - from;
  const swell = ctx.createGain();
  // High tones pierce, and low ones hardly carry on small loudspeakers.
  const loud = Math.min(1.5, Math.max(0.5, (660 / f) ** 0.4));
  const attack = Math.min(0.07, length / 3);
  swell.gain.value = 0;
  swell.gain.setValueAtTime(0, from);
  swell.gain.linearRampToValueAtTime(loud, from + attack);
  swell.gain.setTargetAtTime(loud * 0.78, from + attack, 0.18);
  swell.connect(way.into);

  const sources: AudioScheduledSourceNode[] = [];
  const tremble = ctx.createOscillator(), depth = ctx.createGain();
  tremble.frequency.value = 5.1;
  depth.gain.setValueAtTime(0, from);
  depth.gain.setTargetAtTime(11, from + 0.22, 0.25);
  tremble.connect(depth);
  sources.push(tremble);
  for (const [times, share] of [[1, 0.8], [2, 0.15], [3, 0.06]] as const) {
    const osc = ctx.createOscillator(), part = ctx.createGain();
    osc.frequency.value = f * times;
    part.gain.value = share;
    depth.connect(osc.detune);
    osc.connect(part).connect(swell);
    sources.push(osc);
  }
  const breath = ctx.createBufferSource(), mouth = ctx.createBiquadFilter(), hiss = ctx.createGain();
  breath.buffer = way.breath;
  breath.loop = true;
  mouth.type = "bandpass";
  mouth.frequency.value = Math.min(6000, f * 2);
  mouth.Q.value = 0.9;
  hiss.gain.setValueAtTime(0.2, from);
  hiss.gain.setTargetAtTime(0.055, from + 0.03, 0.05);
  breath.connect(mouth).connect(hiss).connect(swell);
  sources.push(breath);

  const end = (at: number) => {
    swell.gain.setTargetAtTime(0, at, 0.045);
    for (const s of sources) s.stop(at + 0.4);
  };
  for (const s of sources) s.start(from);
  // A breath between two tones, so that the same one twice is heard as two.
  end(until - Math.min(0.05, length * 0.15));
  return {
    end(at) {
      if (at >= until) return;
      // Firefox cannot hold a gain where it is, and there the end can click softly.
      if ("cancelAndHoldAtTime" in swell.gain) swell.gain.cancelAndHoldAtTime(at);
      else (swell.gain as AudioParam).cancelScheduledValues(at);
      end(at);
    },
  };
}

/** Beats of a tune's lowest and highest note on the skin, in hertz: near the middle it is deep, and near the rim it is higher. */
const DEEP = 82, HIGH = 235;

/** How high a note of a tune sounds on a drum: it has the melody's ups and downs, and not its tones. */
export function skinHertz(pitch: number): number {
  return DEEP * (HIGH / DEEP) ** (Math.min(1, Math.max(0, (pitch - 55) / 34)));
}

/** One beat of a paw on the drum: the skin gives a little and comes back, the wood hums after it, and the paw itself is heard. */
function beat(ctx: AudioContext, way: Way, pitch: number, from: number): Tone {
  const f = skinHertz(pitch), rings = 0.42 * (DEEP / f) ** 0.45;
  const out = ctx.createGain();
  out.gain.value = 1;
  out.connect(way.into);
  const sources: AudioScheduledSourceNode[] = [];
  // A skin's own overtones. They also carry the beat on a loudspeaker that is too small for its depth.
  for (const [times, share, lasts] of [[1, 1.25, 1], [1.59, 0.45, 0.55], [2.14, 0.3, 0.36], [2.92, 0.12, 0.22]] as const) {
    const osc = ctx.createOscillator(), part = ctx.createGain();
    osc.frequency.setValueAtTime(f * times * 1.35, from);
    osc.frequency.setTargetAtTime(f * times, from, 0.022);
    part.gain.value = 0;
    part.gain.setValueAtTime(0, from);
    part.gain.linearRampToValueAtTime(share, from + 0.004);
    part.gain.setTargetAtTime(0, from + 0.006, (rings * lasts) / 2.2);
    osc.connect(part).connect(out);
    sources.push(osc);
  }
  const paw = ctx.createBufferSource(), soft = ctx.createBiquadFilter(), pat = ctx.createGain();
  paw.buffer = way.breath;
  soft.type = "bandpass";
  soft.frequency.value = 420 + 5 * f;
  soft.Q.value = 0.8;
  pat.gain.setValueAtTime(0.55, from);
  pat.gain.setTargetAtTime(0, from + 0.004, 0.014);
  paw.connect(soft).connect(pat).connect(out);
  sources.push(paw);
  for (const s of sources) {
    s.start(from);
    s.stop(from + 1.6);
  }
  return {
    end(at) {
      // A paw on the skin.
      out.gain.setTargetAtTime(0, at, 0.05);
    },
  };
}

/** Something breaks the water: a bubble that closes, and drops that fall back. */
function plop(ctx: AudioContext, { breath }: Way, size: number, { distance, pan }: From): void {
  const now = ctx.currentTime, loud = hearing(distance);
  const out = ctx.createStereoPanner(), bubble = ctx.createOscillator(), round = ctx.createGain();
  out.pan.value = pan * 0.7;
  out.connect(ctx.destination);
  bubble.frequency.setValueAtTime(330 / size, now);
  bubble.frequency.linearRampToValueAtTime(820 / size, now + 0.07);
  round.gain.setValueAtTime(0, now);
  round.gain.linearRampToValueAtTime(0.13 * loud, now + 0.012);
  round.gain.setTargetAtTime(0, now + 0.02, 0.03);
  bubble.connect(round).connect(out);
  bubble.start(now);
  bubble.stop(now + 0.3);
  const drops = ctx.createBufferSource(), wet = ctx.createBiquadFilter(), fall = ctx.createGain();
  drops.buffer = breath;
  wet.type = "bandpass";
  wet.frequency.value = 2600 / size;
  wet.Q.value = 0.7;
  fall.gain.setValueAtTime(0, now);
  fall.gain.linearRampToValueAtTime(0.05 * size * size * loud, now + 0.02);
  fall.gain.setTargetAtTime(0, now + 0.04, 0.06 * size);
  drops.connect(wet).connect(fall).connect(out);
  drops.start(now);
  drops.stop(now + 0.8);
}

/** Seconds in which a fire cracks once, or not at all, and how often it does. */
const SNAP = 0.085, SNAPS = 0.2;

/** A fire: a low breath that never stops, and now and then a piece of wood that cracks. */
class Hearth {
  readonly #ctx: AudioContext;
  readonly #breath: AudioBuffer;
  readonly #level: GainNode;
  readonly #door: BiquadFilterNode;
  readonly #pan: StereoPannerNode;
  #next = 0;

  constructor(ctx: AudioContext, { breath }: Way) {
    this.#ctx = ctx;
    this.#breath = breath;
    this.#level = ctx.createGain();
    this.#level.gain.value = 0;
    this.#door = ctx.createBiquadFilter();
    this.#door.type = "lowpass";
    this.#pan = ctx.createStereoPanner();
    this.#door.connect(this.#level).connect(this.#pan).connect(ctx.destination);
    const draught = ctx.createBufferSource(), low = ctx.createBiquadFilter(), soft = ctx.createGain();
    draught.buffer = breath;
    draught.loop = true;
    low.type = "lowpass";
    low.frequency.value = 210;
    soft.gain.value = 0.22;
    draught.connect(low).connect(soft).connect(this.#door);
    draught.start(ctx.currentTime);
  }

  /** Call it every frame, with the fire that is heard then or nothing. */
  burn(fire: Burning | undefined): void {
    const now = this.#ctx.currentTime;
    this.#level.gain.setTargetAtTime(fire ? 0.5 * crackling(fire) : 0, now, 0.25);
    if (!fire) return;
    this.#pan.pan.setTargetAtTime(fire.pan * 0.7, now, 0.1);
    this.#door.frequency.setTargetAtTime(fire.closed ? 1100 : 9000, now, 0.1);
    for (this.#next = Math.max(this.#next, Math.ceil(now / SNAP)); this.#next * SNAP < now + AHEAD; this.#next++) {
      if (chance(this.#next, 1) < SNAPS) this.#crack(this.#next * SNAP + SNAP * chance(this.#next, 2), chance(this.#next, 3));
    }
  }

  #crack(at: number, how: number): void {
    const snap = this.#ctx.createBufferSource(), wood = this.#ctx.createBiquadFilter(), gone = this.#ctx.createGain();
    snap.buffer = this.#breath;
    wood.type = "bandpass";
    // Small ones are high and short. Few are loud.
    wood.frequency.value = 900 + 3200 * (1 - how) ** 2;
    wood.Q.value = 1.6;
    gone.gain.setValueAtTime(0.35 + 2.1 * how ** 4, at);
    gone.gain.setTargetAtTime(0, at + 0.001, 0.004 + 0.016 * how);
    snap.connect(wood).connect(gone).connect(this.#door);
    snap.start(at, how * 0.8);
    snap.stop(at + 0.16);
  }
}

export class Flute {
  readonly #make: () => AudioContext;
  #on: boolean;
  #ctx: AudioContext | undefined;
  #way: Way | undefined;
  #hearth: Hearth | undefined;
  #waking = false;
  /** The browser has let it sound once, so it can take the device again by itself. */
  #allowed = false;
  /** There is something to hear now. */
  #heard = false;
  #key: string | undefined;
  #sounds: Sound[] = [];
  #next = 0;
  #at = 0;
  /** When the tune began, on the ear's clock. */
  #began = 0;
  /** A seek or pause must stop every tone already scheduled, including the ones still ahead. */
  readonly #tones: Tone[] = [];
  #quietSince: number | undefined;
  /** The splash that was heard last. */
  #splashed: string | undefined;
  /** The calls that were heard last. */
  readonly #called: string[] = [];

  constructor(on: boolean, make: () => AudioContext = () => new AudioContext()) {
    this.#on = on;
    this.#make = make;
  }

  get on(): boolean {
    return this.#on;
  }

  set on(v: boolean) {
    this.#on = v;
    this.wake();
  }

  /** Somebody clicked or pressed a key. */
  wake(): void {
    if (!this.#on) return;
    this.#ctx ??= this.#make();
    this.#way ??= wayTo(this.#ctx);
    // Later clicks leave a device alone that was given back for want of a tune.
    if (!this.#allowed || this.#heard) this.#resume(this.#ctx);
  }

  #resume(ctx: AudioContext): void {
    if (ctx.state === "running" || this.#waking) return;
    this.#waking = true;
    // It can be refused, and then the next click tries again.
    void ctx.resume().then(() => { this.#allowed = true; }, () => {}).finally(() => { this.#waking = false; });
  }

  /** Call it every frame, with what is heard then or nothing. */
  frame(heard: Heard | undefined, fishing?: Fishing, fire?: Burning, called?: Called): void {
    const ctx = this.#ctx, way = this.#way;
    this.#heard = (heard ?? fishing ?? fire ?? called) !== undefined && this.#on;
    if (!ctx || !way) return;
    if (!this.#heard) {
      this.#hush();
      this.#hearth?.burn(undefined);
      if (ctx.state !== "running") return;
      this.#quietSince ??= ctx.currentTime;
      if (ctx.currentTime - this.#quietSince > IDLE) void ctx.suspend();
      return;
    }
    this.#quietSince = undefined;
    if (ctx.state !== "running") return this.#resume(ctx);
    if (fire) this.#hearth ??= new Hearth(ctx, way);
    this.#hearth?.burn(fire);
    const splash = fishing?.splash;
    if (splash && splash.key !== this.#splashed) {
      this.#splashed = splash.key;
      if (splash.age < FRESH) plop(ctx, way, splash.size, fishing);
    }
    if (called && !this.#called.includes(called.key)) {
      this.#called.push(called.key);
      if (this.#called.length > REMEMBERED) this.#called.shift();
      const side = ctx.createStereoPanner();
      side.pan.value = called.pan * 0.7;
      side.connect(ctx.destination);
      if (called.kind === "cluck") cluck(ctx, way.breath, side, called, clucking(called.distance));
      else if (called.kind === "blocks") knock(ctx, way.breath, side, called, hearing(called.distance));
      else speak(ctx, way.breath, side, called, hearing(called.distance));
    }
    if (!heard) return this.#hush();
    const now = ctx.currentTime, at = heard.at / 1000;
    way.level.gain.setTargetAtTime(LOUDNESS * hearing(heard.distance), now, 0.08);
    way.pan.pan.setTargetAtTime(heard.pan * 0.7, now, 0.08);
    if (heard.key !== this.#key || at < this.#at - AHEAD) {
      this.#hush();
      this.#key = heard.key;
      this.#sounds = soundsOf(heard.tune);
      this.#began = now - at;
    }
    this.#at = at;
    if (Math.abs(now - at - this.#began) > SLACK) this.#began = now - at;
    for (let s = this.#sounds[this.#next]; s && s.from / 1000 <= at + AHEAD; s = this.#sounds[++this.#next]) {
      const from = Math.max(now, this.#began + s.from / 1000), until = this.#began + s.until / 1000;
      if (heard.drum) {
        // One that was missed is not made up for, and each rings on under the next.
        if (from - this.#began - s.from / 1000 < SHORTEST) this.#tones.push(beat(ctx, way, s.pitch, from));
        continue;
      }
      if (until - from < SHORTEST) continue;
      // It has one voice.
      this.#tones.at(-1)?.end(from);
      this.#tones.push(blow(ctx, way, s.pitch, from, until));
    }
  }

  #hush(): void {
    if (this.#ctx) for (const tone of this.#tones) tone.end(this.#ctx.currentTime);
    this.#tones.length = 0;
    this.#key = undefined;
    this.#next = 0;
  }
}
