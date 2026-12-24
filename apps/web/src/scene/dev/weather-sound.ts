import { hash3 } from "../voxel/grid.ts";

/**
 * The sound of rain and thunder, made from noise without a recording, and quiet enough to leave on. Rain
 * is a soft wash with single drops in it: a drizzle is mostly drops, a downpour mostly wash. Thunder is a
 * roll of low noise, and near lightning cracks first. Snow makes no sound.
 *
 * It shares the switch of the creature's flute (flute.ts), and like it waits for the first click or key.
 */

/** How loud the hardest rain is close by, and thunder overhead. */
const RAIN = 0.09, THUNDER = 0.26;
/** After this long without rain and thunder the audio device is given back, in seconds. */
const IDLE = 4;
/** Seconds of noise and of drops that go round. Their lengths keep the round from being heard. */
const WASH_SECONDS = 4.7, DROPS_SECONDS = 6.1;
/** Noise needs no high notes: half the usual rate is plenty. */
const RATE = 24_000;

/** How much of the rain is heard over a distance in metres: from high above the island still a little. */
export const rainHearing = (distance: number): number => 0.3 + 0.7 / (1 + (distance / 70) ** 2);

/** How loud the thunder of lightning at a distance in metres is, 0 to 1, how dark it sounds in hertz, and how many seconds it rolls. */
export function thunderAt(distance: number): { loud: number; dark: number; lasts: number } {
  const far = distance / 1000;
  return { loud: 1 / (1 + (far / 0.7) ** 1.25), dark: 130 + 700 / (1 + (far / 0.35) ** 1.5), lasts: 4 + 2.8 * Math.min(1, far / 2) };
}

/** The swells of a roll of thunder, as `n` steps from 0 to 1: it comes at once, and dies away in waves. */
export function rollShape(key: number, n = 96): Float32Array<ArrayBuffer> {
  const out = new Float32Array(n);
  for (let i = 0; i < n; i++) {
    const t = i / (n - 1), at = t * 9, k = Math.floor(at), way = at - k, soft = way * way * (3 - 2 * way);
    const wave = hash3(key, k, 1, 47) * (1 - soft) + hash3(key, k + 1, 1, 47) * soft;
    out[i] = Math.min(1, t * 22) * Math.exp(-2 * t) * (1 - t) ** 0.6 * (0.35 + 0.95 * wave);
  }
  out[0] = out[n - 1] = 0;
  return out;
}

export interface Rainfall {
  /** How hard it rains as it is shown, 0 to 1. */
  readonly rain: number;
  /** Metres from the eye to what it looks at. */
  readonly distance: number;
}

interface Bed {
  readonly wash: GainNode;
  readonly drops: GainNode;
  readonly noise: AudioBuffer;
}

function loop(ctx: AudioContext, buffer: AudioBuffer, ...through: AudioNode[]): void {
  const source = ctx.createBufferSource();
  source.buffer = buffer;
  source.loop = true;
  through.reduce((from: AudioNode, to) => from.connect(to), source).connect(ctx.destination);
  source.start();
}

/** White noise whose end goes over into its beginning. */
function noise(ctx: AudioContext): AudioBuffer {
  const length = Math.ceil(WASH_SECONDS * RATE), seam = RATE / 10;
  const buffer = ctx.createBuffer(2, length, RATE);
  for (let c = 0; c < 2; c++) {
    const data = buffer.getChannelData(c);
    for (let i = 0; i < length; i++) data[i] = Math.random() * 2 - 1;
    for (let i = 0; i < seam; i++) data[length - 1 - i] = data[length - 1 - i]! * Math.sqrt(i / seam) + data[i]! * Math.sqrt(1 - i / seam);
  }
  return buffer;
}

/** Single drops on leaves and grass, each a short dull tick at its own place. */
function drops(ctx: AudioContext): AudioBuffer {
  const length = Math.ceil(DROPS_SECONDS * RATE), buffer = ctx.createBuffer(2, length, RATE);
  const left = buffer.getChannelData(0), right = buffer.getChannelData(1);
  for (let n = 0; n < 340; n++) {
    const from = Math.floor(Math.random() * length), loud = 0.12 + 0.88 * Math.random() ** 4, side = Math.random();
    const pitch = (700 + 2600 * Math.random() ** 1.5) / RATE, lasts = RATE * (0.004 + 0.012 * Math.random());
    for (let i = 0; i < lasts * 6; i++) {
      const v = loud * Math.min(1, i / 12) * Math.exp(-i / lasts) * (0.7 * Math.sin(2 * Math.PI * pitch * i * (1 + i / RATE)) + 0.3 * (Math.random() * 2 - 1));
      const at = (from + i) % length;
      left[at]! += v * Math.sqrt(1 - side);
      right[at]! += v * Math.sqrt(side);
    }
  }
  return buffer;
}

function filter(ctx: AudioContext, type: BiquadFilterType, hertz: number, q = 0.5): BiquadFilterNode {
  const f = ctx.createBiquadFilter();
  f.type = type;
  f.frequency.value = hertz;
  f.Q.value = q;
  return f;
}

function bedOf(ctx: AudioContext): Bed {
  const wash = ctx.createGain(), single = ctx.createGain(), hiss = noise(ctx);
  wash.gain.value = single.gain.value = 0;
  loop(ctx, hiss, filter(ctx, "highpass", 380), filter(ctx, "lowpass", 2600), filter(ctx, "lowpass", 5200), wash);
  loop(ctx, drops(ctx), filter(ctx, "lowpass", 4200), single);
  return { wash, drops: single, noise: hiss };
}

function roll(ctx: AudioContext, { noise: hiss }: Bed, key: number, distance: number, pan: number): void {
  const now = ctx.currentTime, { loud, dark, lasts } = thunderAt(distance);
  const side = ctx.createStereoPanner(), shape = ctx.createGain(), low = filter(ctx, "lowpass", dark, 0.4), source = ctx.createBufferSource();
  // Low sound comes from everywhere.
  side.pan.value = pan * 0.4;
  side.connect(ctx.destination);
  low.frequency.setValueAtTime(dark * 1.6, now);
  low.frequency.setTargetAtTime(dark * 0.7, now + 0.1, lasts / 4);
  shape.gain.value = 0;
  // The less a filter lets through, the more it wants to be as loud.
  shape.gain.setValueCurveAtTime(rollShape(key).map((v) => (v * THUNDER * loud * 25) / Math.sqrt(dark)), now, lasts);
  source.buffer = hiss;
  source.loop = true;
  source.playbackRate.value = 0.5;
  source.connect(low).connect(filter(ctx, "lowpass", dark * 3, 0.4)).connect(filter(ctx, "highpass", 45)).connect(shape).connect(side);
  source.start(now, hash3(key, 0, 2, 47) * 2);
  source.stop(now + lasts);
  if (distance > 600) return;
  const crack = ctx.createBufferSource(), sharp = ctx.createGain(), near = 1 - distance / 600;
  crack.buffer = hiss;
  sharp.gain.setValueAtTime(0, now);
  sharp.gain.linearRampToValueAtTime(THUNDER * 0.55 * near, now + 0.015);
  sharp.gain.setTargetAtTime(0, now + 0.03, 0.09);
  crack.connect(filter(ctx, "bandpass", 900, 0.5)).connect(sharp).connect(side);
  crack.start(now);
  crack.stop(now + 0.8);
}

export class WeatherSound {
  readonly #make: () => AudioContext;
  #on: boolean;
  #ctx: AudioContext | undefined;
  #bed: Bed | undefined;
  #waking = false;
  #allowed = false;
  #heard = false;
  /** How loud the wash and the drops were set last. */
  #wash = 0;
  #drops = 0;
  #quietSince: number | undefined;
  /** Thunder rolls until then, on the ear's clock. */
  #rolls = 0;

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
    if (!this.#allowed || this.#heard) this.#resume(this.#ctx);
  }

  /** The page is out of sight, where no frames come any more and the last rain would go on for ever. The next frame takes the device again. */
  rest(): void {
    if (this.#ctx?.state === "running") void this.#ctx.suspend();
  }

  #resume(ctx: AudioContext): void {
    if (ctx.state === "running" || this.#waking) return;
    this.#waking = true;
    void ctx.resume().then(() => { this.#allowed = true; }, () => {}).finally(() => { this.#waking = false; });
  }

  /** Call it every frame, with the rain that is shown then. */
  frame({ rain, distance }: Rainfall): void {
    const ctx = this.#ctx;
    if (!ctx) return;
    const loud = this.#on ? Math.min(1, rain) * rainHearing(distance) : 0;
    this.#heard = loud > 0.002;
    if (this.#heard && ctx.state !== "running") return this.#resume(ctx);
    if (ctx.state !== "running") return;
    const now = ctx.currentTime;
    if (this.#heard || this.#bed) {
      const bed = (this.#bed ??= bedOf(ctx));
      // A drizzle is heard drop by drop, and in a downpour and from afar they run together.
      this.#wash = level(bed.wash, this.#wash, this.#heard ? RAIN * loud ** 1.15 : 0, now);
      this.#drops = level(bed.drops, this.#drops, this.#heard ? RAIN * 1.5 * loud ** 0.5 * (1 - 0.45 * loud) * rainHearing(distance) : 0, now);
    }
    if (this.#heard || now < this.#rolls) this.#quietSince = undefined;
    else if (now - (this.#quietSince ??= now) > IDLE) void ctx.suspend();
  }

  /** A roll of thunder that begins now, from lightning at a distance in metres. `pan` is -1 for left and 1 for right. */
  thunder(key: number, distance: number, pan: number): void {
    const ctx = this.#ctx;
    if (!ctx || !this.#on) return;
    // Its rain woke the device long ago. Thunder without rain has to wait for the next one.
    if (ctx.state !== "running") return this.#resume(ctx);
    roll(ctx, (this.#bed ??= bedOf(ctx)), key, distance, pan);
    this.#rolls = ctx.currentTime + thunderAt(distance).lasts;
  }
}

/** Sets a loudness if it changed enough to be heard, and tells what it is now. */
function level(node: GainNode, was: number, to: number, now: number): number {
  if (to === was || (to > 0 && Math.abs(to - was) < 0.02 * to)) return was;
  node.gain.setTargetAtTime(to, now, 0.35);
  return to;
}
