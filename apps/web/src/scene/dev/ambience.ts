/** What reaches the listener at the camera's focus. Everything but wind (m/s) and shelter is a fraction. */
export interface AmbienceFrame {
  readonly daylight: number;
  readonly wind: number;
  readonly shore: number;
  readonly water: number;
  readonly sheltered: boolean;
  readonly cold: boolean;
}

/** Let different parts of the same stereo noise pass, each running at its own speed. */
function wash(ctx: BaseAudioContext, out: AudioNode, noise: AudioBuffer, rate: number, low: number, high: number): GainNode {
  const source = ctx.createBufferSource(), bottom = ctx.createBiquadFilter(), top = ctx.createBiquadFilter(), level = ctx.createGain();
  source.buffer = noise;
  source.loop = true;
  source.playbackRate.value = rate;
  bottom.type = "highpass";
  bottom.frequency.value = low;
  top.type = "lowpass";
  top.frequency.value = high;
  level.gain.value = 0;
  source.connect(bottom).connect(top).connect(level).connect(out);
  source.start();
  return level;
}

/** A bubble rising, a bird sweeping up and away, or a cricket rubbing its wings in short pulses. */
function call(ctx: BaseAudioContext, out: AudioNode, kind: "bubble" | "bird" | "cricket", level: number): void {
  const side = ctx.createStereoPanner(), voice = ctx.createOscillator(), shape = ctx.createGain();
  side.pan.value = 1.5 * Math.random() - 0.75;
  voice.connect(shape).connect(side).connect(out);
  const bird = kind === "bird", bubble = kind === "bubble";
  const pitch = bird ? 1750 + 850 * Math.random() : bubble ? 350 + 500 * Math.random() : 3650 + 480 * Math.random();
  const count = bird ? 1 + Math.floor(Math.random() * 3) : bubble ? 1 : 5;
  let t = ctx.currentTime + 0.015;
  voice.start(t);
  for (let i = 0; i < count; i++) {
    const length = bird ? 0.09 + 0.085 * Math.random() : bubble ? 0.06 : 0.023;
    const hz = pitch * (1 + 0.06 * Math.random());
    voice.frequency.setValueAtTime(hz, t);
    voice.frequency.exponentialRampToValueAtTime(hz * (bird ? 1.35 : bubble ? 1.6 : 1.02), t + length * 0.35);
    voice.frequency.exponentialRampToValueAtTime(hz * (bird ? 0.8 : bubble ? 1.8 : 0.99), t + length);
    shape.gain.setValueAtTime(0, t);
    shape.gain.linearRampToValueAtTime(level * (0.6 + 0.4 * Math.random()), t + length * 0.2);
    shape.gain.linearRampToValueAtTime(0, t + length);
    t += length + (bird ? 0.05 + 0.06 * Math.random() : 0.009);
  }
  voice.stop(t);
}

/** Only the viewer's ear. No timers survive the audio device and no calls queue up while it sleeps. */
export class Ambience {
  readonly #ctx: BaseAudioContext;
  readonly #out: AudioNode;
  readonly #air: GainNode;
  readonly #surf: GainNode;
  readonly #pool: GainNode;
  #next = 0;
  #wildlife: number;
  #bubble = 0;

  constructor(ctx: BaseAudioContext, output: AudioNode, noise: AudioBuffer) {
    this.#ctx = ctx;
    this.#out = output;
    this.#air = wash(ctx, output, noise, 0.61, 120, 690);
    this.#surf = wash(ctx, output, noise, 0.83, 75, 1450);
    this.#pool = wash(ctx, output, noise, 1.17, 540, 2150);
    this.#wildlife = ctx.currentTime + 0.8;
  }

  frame({ daylight, wind, shore, water, sheltered, cold }: AmbienceFrame, rain: number): void {
    const t = this.#ctx.currentTime;
    if (t < this.#next) return;
    this.#next = t + 0.1;
    const breeze = Math.min(1, Math.max(0, wind) / 10);
    const outside = (sheltered ? 0.36 : 1) * (1 - 0.55 * rain);
    // Overlapping swells keep the waves from breaking on every beat. Nearer ripples move much faster.
    const gust = 0.8 + 0.14 * Math.sin(0.81 * t) + 0.06 * Math.sin(1.71 * t);
    const swell = 0.5 + 0.5 * Math.sin(1.08 * t + 0.8 * Math.sin(0.42 * t));
    const ripple = 0.76 + 0.15 * Math.sin(3.1 * t) + 0.09 * Math.sin(5.3 * t);
    this.#air.gain.setTargetAtTime(outside * (0.061 + 0.048 * breeze) * gust, t, 0.22);
    this.#surf.gain.setTargetAtTime(outside * shore * (0.018 + 0.065 * swell ** 2), t, 0.28);
    this.#pool.gain.setTargetAtTime(outside * water * 0.036 * ripple, t, 0.13);
    if (water > 0.15 && t >= this.#bubble) {
      call(this.#ctx, this.#out, "bubble", 0.017 * water * outside);
      this.#bubble = t + 0.5 + Math.random() ** 2 * 2.5;
    }
    const day = daylight > 0.3;
    if (t >= this.#wildlife && rain < 0.55 && (day || !cold)) {
      call(this.#ctx, this.#out, day ? "bird" : "cricket", (day ? 0.016 : 0.009) * outside * (1 - rain) * (1 - 0.6 * shore));
      this.#wildlife = t + (day ? 4 + 8 * Math.random() : 1.2 + 3.6 * Math.random());
    }
  }

  quiet(): void {
    if (!this.#next) return;
    for (const node of [this.#air, this.#surf, this.#pool]) node.gain.setTargetAtTime(0, this.#ctx.currentTime, 0.1);
    this.#next = 0;
  }
}
