import { describe, expect, it, vi } from "vitest";
import { crackling, Flute, hearing, hertz, skinHertz } from "./flute.ts";
import { KNOCKS } from "./hen-voice.ts";
import { tune } from "./test-tune.ts";

const near = { distance: 5, pan: 0 };

interface Source { frequency: { value: number }; from: number; until: number }

/** An audio device whose clock the test turns. It remembers every tone's first oscillator. */
function device() {
  const tones: Source[] = [];
  const param = () => ({ value: 0, setValueAtTime() {}, linearRampToValueAtTime() {}, exponentialRampToValueAtTime() {}, setTargetAtTime() {}, cancelAndHoldAtTime() {} });
  const node = (more = {}) => ({ connect: (to: unknown) => to, gain: param(), pan: param(), Q: param(), frequency: param(), detune: param(), ...more });
  const source = (more = {}): Source => {
    const s = node({ from: NaN, until: NaN, start(t: number) { s.from = t; }, stop(t: number) { s.until = t; }, ...more }) as unknown as Source;
    return s;
  };
  let made = 0;
  const ctx = {
    currentTime: 100, state: "suspended", sampleRate: 100, destination: {},
    createGain: node, createStereoPanner: node, createConvolver: node, createBiquadFilter: node, createBufferSource: vi.fn(() => source()),
    createBuffer: (_: number, length: number) => ({ getChannelData: () => new Float32Array(length) }),
    // A tone has four: the tremble, and its first, second and third part.
    createOscillator: vi.fn(() => {
      const s = source();
      if (made++ % 4 === 1) tones.push(s);
      return s;
    }),
    close: vi.fn(async () => { ctx.state = "closed"; }),
    resume: vi.fn(async () => { ctx.state = "running"; }),
    suspend: vi.fn(async () => { ctx.state = "suspended"; }),
  };
  const make = vi.fn(() => { ctx.state = "suspended"; return ctx as unknown as AudioContext; });
  /** Runs the flute's frames from `from` to `until` of the tune, with the clock beside it. */
  const run = (flute: Flute, from: number, until: number, key = "cmd_a", rate = 1) => {
    for (let at = from; at < until; at += 20) {
      flute.frame({ key, tune, at, ...near });
      ctx.currentTime += 0.02 / rate;
    }
  };
  const heard = () => tones.map((t) => [Math.round(t.frequency.value), Math.round((t.from - 100) * 1000)]);
  return { ctx, make, tones, run, heard };
}
const woken = async (d: ReturnType<typeof device>, on = true) => {
  const flute = new Flute(on, d.make);
  flute.wake();
  await new Promise((done) => setTimeout(done));
  return flute;
};

describe("Flute", () => {
  it("makes no device before somebody clicked, and none while the sound is off", async () => {
    const d = device();
    const flute = new Flute(true, d.make);
    d.run(flute, 0, 500);
    expect(d.make).not.toHaveBeenCalled();
    expect(await woken(d, false)).toMatchObject({ on: false });
    expect(d.make).not.toHaveBeenCalled();
  });

  it("plays each tone at its time and pitch", async () => {
    const d = device();
    d.run(await woken(d), 0, 1600);
    expect(d.heard()).toEqual([[440, 0], [523, 600], [659, 800]]);
  });

  it("joins a tune at the place where it is", async () => {
    const d = device();
    d.run(await woken(d), 700, 1600);
    // The first one is over, the second one sounds from now on, and the third one comes at its time.
    expect(d.heard()).toEqual([[523, 0], [659, 100]]);
  });

  it("stops within a moment when the creature does", async () => {
    const d = device();
    const flute = await woken(d);
    d.run(flute, 0, 900);
    const { currentTime } = d.ctx;
    flute.frame(undefined);
    expect(d.tones.at(-1)!.until - currentTime).toBeLessThan(0.5);
    // The next tune begins from its own start.
    d.run(flute, 0, 100, "cmd_b");
    expect(d.heard().at(-1)![0]).toBe(440);
  });

  it("stops when it is turned off, and comes back in the middle", async () => {
    const d = device();
    const flute = await woken(d);
    d.run(flute, 0, 300);
    flute.on = false;
    expect(d.ctx.close).toHaveBeenCalledOnce();
    d.run(flute, 300, 900);
    expect(d.tones).toHaveLength(1);
    flute.on = true;
    d.run(flute, 900, 1600);
    expect(d.heard().map(([hz]) => hz)).toEqual([440, 659]);
  });

  it("stops both a sounding tone and the next one already queued, on a pause", async () => {
    const d = device(), flute = await woken(d);
    d.run(flute, 0, 650);
    expect(d.tones).toHaveLength(3);
    const ends = d.tones.map(t => t.until);
    flute.frame(undefined);
    expect(d.tones[1]!.until).toBeLessThan(ends[1]!);
    expect(d.tones[2]!.until).toBeLessThan(ends[2]!);
  });

  it("gives the device back after a while without a tune, and takes it again", async () => {
    const d = device();
    const flute = await woken(d);
    flute.frame(undefined);
    d.ctx.currentTime += 2;
    flute.frame(undefined);
    expect(d.ctx.suspend).not.toHaveBeenCalled();
    d.ctx.currentTime += 2;
    flute.frame(undefined);
    expect(d.ctx.state).toBe("suspended");
    // A click elsewhere on the page is no reason to take it.
    flute.wake();
    expect(d.ctx.resume).toHaveBeenCalledTimes(1);
    flute.frame({ key: "cmd_a", tune, at: 0, ...near });
    await new Promise((done) => setTimeout(done));
    expect(d.ctx.state).toBe("running");
    d.run(flute, 20, 1600);
    expect(d.tones).toHaveLength(3);
  });

  it("plays each tone once, even in a world that runs faster than the ear's clock", async () => {
    const d = device();
    d.run(await woken(d), 0, 1600, "cmd_a", 4);
    expect(d.tones).toHaveLength(3);
  });
});

describe("the drum", () => {
  it("beats once for each note, at its time, and does not make up for a beat that it missed", async () => {
    const d = device(), flute = await woken(d), beats = () => d.ctx.createOscillator.mock.results.filter((_, i) => i % 4 === 0).map(({ value }) => Math.round(((value as Source).from - 100) * 1000));
    for (let at = 500; at < 1600; at += 20) {
      flute.frame({ key: "cmd_a", tune, at, drum: true, ...near });
      d.ctx.currentTime += 0.02;
    }
    // It came at 500 ms. The first beat was at 0, and the others are at 600 and 800.
    expect(beats()).toEqual([100, 300]);
  });

  it("follows the tune's ups and downs, deep for a low note, and never out of a drum's range", () => {
    const all = [48, 55, 60, 67, 72, 84, 96].map(skinHertz);
    expect(all).toEqual([...all].sort((a, b) => a - b));
    expect(all[0]).toBeGreaterThan(70);
    expect(all.at(-1)).toBeLessThan(260);
    expect(skinHertz(72)).toBeGreaterThan(1.4 * skinHertz(60));
  });
});

describe("the water", () => {
  const fishing = (key: string, age: number) => ({ ...near, splash: { key, age, size: 1 } });
  const plops = (d: ReturnType<typeof device>) => d.ctx.createOscillator.mock.calls.length;

  it("plops once for each splash, without a tune, and not for one that is over", async () => {
    const d = device();
    const flute = await woken(d);
    for (const age of [0.01, 0.03, 0.05]) flute.frame(undefined, fishing("a in", age));
    expect(plops(d)).toBe(1);
    flute.frame(undefined, fishing("b in", 3));
    expect(plops(d)).toBe(1);
    flute.frame(undefined, fishing("b out", 0.1));
    expect(plops(d)).toBe(2);
    flute.on = false;
    flute.frame(undefined, fishing("c in", 0.01));
    expect(plops(d)).toBe(2);
  });

  it("takes the device in time when a line is on its way, and gives it back while the float waits", async () => {
    const d = device();
    const flute = await woken(d);
    flute.frame(undefined);
    d.ctx.currentTime += 4;
    flute.frame(undefined);
    expect(d.ctx.state).toBe("suspended");
    flute.frame(undefined, { ...near, splash: undefined });
    await new Promise((done) => setTimeout(done));
    expect(d.ctx.state).toBe("running");
    expect(plops(d)).toBe(0);
  });
});

describe("the dog", () => {
  const says = (key: string, kind: "bark" | "yip", age = 0) => ({ ...near, key, kind, age, animalId: "ent_stray000001" });
  const throats = (d: ReturnType<typeof device>) => d.ctx.createOscillator.mock.calls.length;

  it("barks twice and once for each call, without a tune, and not with the sound off", async () => {
    const d = device();
    const flute = await woken(d);
    for (const age of [0, 0.02, 0.04]) flute.frame(undefined, undefined, undefined, says("1 barked", "bark", age));
    expect(throats(d)).toBe(2);
    // The first of the two is over already.
    flute.frame(undefined, undefined, undefined, says("2 barked", "bark", 0.4));
    expect(throats(d)).toBe(3);
    flute.on = false;
    flute.frame(undefined, undefined, undefined, says("3 came", "yip"));
    expect(throats(d)).toBe(3);
  });
});

describe("a fire near by", () => {
  const fire = { ...near, closed: false };
  /** What is played from the noise: the draught first, and then a piece for each crack. */
  const pieces = (d: ReturnType<typeof device>) => (d.ctx.createBufferSource.mock.results.map(({ value }) => value as Source));

  it("cracks now and then, each time once, and keeps the device while it burns", async () => {
    const d = device(), flute = await woken(d);
    for (let i = 0; i < 500; i++) {
      flute.frame(undefined, undefined, fire);
      d.ctx.currentTime += 0.02;
    }
    const [draught, ...cracks] = pieces(d), at = cracks.map((c) => c.from);
    expect(draught!.until).toBeNaN();
    // Two or three a second, never in a beat.
    expect(at.length).toBeGreaterThan(12);
    expect(at.length).toBeLessThan(40);
    expect(at).toEqual([...at].sort((a, b) => a - b));
    expect(new Set(at).size).toBe(at.length);
    expect(at[0]).toBeGreaterThanOrEqual(100);
    expect(d.ctx.suspend).not.toHaveBeenCalled();
    for (let i = 0; i < 200; i++) {
      flute.frame(undefined);
      d.ctx.currentTime += 0.02;
    }
    expect(pieces(d)).toHaveLength(at.length + 1);
    expect(d.ctx.state).toBe("suspended");
  });

  it("is softer from a stove, and heard only near by", () => {
    for (const distance of [0, 4, 10]) expect(crackling({ distance, closed: true })).toBeLessThan(0.5 * crackling({ distance, closed: false }));
    expect(crackling({ distance: 0, closed: false })).toBe(1);
    expect(crackling({ distance: 40, closed: false })).toBe(0);
    expect(crackling({ distance: 22, closed: true })).toBe(0);
  });
});

it("sounds each call once, also when another one comes in between", async () => {
  const d = device(), flute = await woken(d);
  const hen = { key: "ent_000121 7", henId: "ent_000121", age: -0.3, kind: "cluck" as const, ...near }, blocks = { key: "9 brought", entityId: "ent_lighthouse", done: false, age: 0, kind: "blocks" as const, ...near };
  const sounds = () => d.ctx.createOscillator.mock.calls.length;
  flute.frame(undefined, undefined, undefined, hen);
  const clucked = sounds();
  expect(clucked).toBeGreaterThan(1);
  flute.frame(undefined, undefined, undefined, blocks);
  const all = sounds();
  expect(all).toBe(clucked + KNOCKS.few.length);
  for (const call of [hen, blocks, hen]) flute.frame(undefined, undefined, undefined, call);
  expect(sounds()).toBe(all);
});

it("knows its pitches, and is not heard from above the island", () => {
  expect(hertz(69)).toBe(440);
  expect(hertz(81)).toBeCloseTo(880);
  expect(hearing(0)).toBe(1);
  expect(hearing(7)).toBeGreaterThan(0.9);
  expect(hearing(80)).toBeLessThan(0.15);
  expect(hearing(410)).toBe(0);
});
