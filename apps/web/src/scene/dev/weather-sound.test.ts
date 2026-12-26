import { describe, expect, it, vi } from "vitest";
import { SoundDevice } from "./sound-device.ts";
import { rainHearing, rollShape, thunderAt, WeatherSound } from "./weather-sound.ts";

/** An audio device whose clock the test turns. It remembers how loud each gain was set last, and each sound that ends. */
function device() {
  const gains: { value: number }[] = [], ends: number[] = [];
  const param = () => {
    const p = { value: 0, setValueAtTime() {}, linearRampToValueAtTime() {}, setValueCurveAtTime() {}, setTargetAtTime(v: number) { p.value = v; } };
    return p;
  };
  const outputs = new Map<unknown, unknown>();
  const node = () => ({ connect(to: unknown) { outputs.set(this, to); return to; }, gain: param(), pan: param(), Q: param(), frequency: param(), playbackRate: param() });
  const ctx = {
    currentTime: 100, state: "suspended", destination: {},
    createGain: () => {
      const n = node();
      gains.push(n.gain);
      return n;
    },
    createStereoPanner: node, createBiquadFilter: node,
    createBufferSource: vi.fn(() => ({ ...node(), start() {}, stop(t: number) { ends.push(t); } })),
    createBuffer: (_: number, length: number) => ({ getChannelData: () => new Float32Array(length) }),
    close: vi.fn(async () => { ctx.state = "closed"; }),
    resume: vi.fn(async () => { ctx.state = "running"; }),
    suspend: vi.fn(async () => { ctx.state = "suspended"; }),
  };
  const reachesOutput = (node: unknown): boolean => {
    const seen = new Set();
    while (outputs.has(node) && !seen.has(node)) {
      seen.add(node);
      node = outputs.get(node);
    }
    return node === ctx.destination;
  };
  return { ctx, gains, ends, reachesOutput, make: vi.fn(() => ctx as unknown as AudioContext) };
}
const woken = async (d: ReturnType<typeof device>, on = true) => {
  const audio = new SoundDevice(on, d.make);
  const sound = new WeatherSound(audio);
  audio.wake();
  await new Promise((done) => setTimeout(done));
  return { sound, audio };
};
const near = 10;

describe("the sound of the weather", () => {
  it("makes no device before somebody clicked, and none while the sound is off", async () => {
    const d = device(), sound = new WeatherSound(new SoundDevice(true, d.make));
    sound.frame({ rain: 1, distance: near });
    sound.thunder(1, 300, 0);
    expect(d.make).not.toHaveBeenCalled();
    await woken(d, false);
    expect(d.make).not.toHaveBeenCalled();
  });

  it("leaves the device quiet before there is an island or rain", async () => {
    const d = device(), { sound } = await woken(d);
    for (let k = 0; k < 100; k++) sound.frame({ rain: 0, distance: near });
    expect(d.ctx.createBufferSource).not.toHaveBeenCalled();
  });

  it("routes a clear day, rain and thunder to the speakers and lowers them under the Songbook", async () => {
    const d = device(), { sound } = await woken(d);
    const ambience = { daylight: 1, wind: 1, shore: 1, water: 0, sheltered: false, cold: false };
    sound.frame({ rain: 0, distance: near, ambience });
    expect(d.ctx.createBufferSource).toHaveBeenCalledTimes(5);
    expect(d.gains[3]!.value).toBeGreaterThan(0);
    sound.frame({ rain: 1, distance: near, ambience, listening: true });
    expect(d.gains[0]!.value).toBeLessThan(0.5);
    sound.thunder(1, 150, 0);
    for (const { value } of d.ctx.createBufferSource.mock.results) expect(d.reachesOutput(value)).toBe(true);
    sound.frame({ rain: 0, distance: near, ambience });
    expect(d.gains[0]!.value).toBe(1);
  });

  it("follows the rain quietly, and the switch", async () => {
    const d = device(), { sound, audio } = await woken(d);
    const loud = (rain: number, distance = near) => {
      sound.frame({ rain, distance });
      return d.gains.reduce((sum, g) => sum + g.value, 0);
    };
    const drizzle = loud(0.1), rain = loud(0.4), downpour = loud(1), above = loud(1, 410);
    expect(drizzle).toBeGreaterThan(0);
    expect(rain).toBeGreaterThan(drizzle);
    expect(downpour).toBeGreaterThan(rain);
    // The flute is 0.2.
    expect(downpour).toBeLessThan(0.2);
    expect(above).toBeLessThan(downpour / 2);
    // Two sources go round for all of it.
    expect(d.ctx.createBufferSource).toHaveBeenCalledTimes(2);
    expect(loud(0)).toBe(0);
    audio.enabled = false;
    expect(d.ctx.close).toHaveBeenCalledOnce();
    sound.frame({ rain: 1, distance: near });
    expect(d.ctx.createBufferSource).toHaveBeenCalledTimes(2);
  });

  it("is silent while the page is out of sight, and comes back with it", async () => {
    const d = device(), { sound, audio } = await woken(d);
    sound.frame({ rain: 1, distance: near });
    audio.visibility(true);
    expect(d.ctx.state).toBe("suspended");
    audio.visibility(false);
    sound.frame({ rain: 1, distance: near });
    await new Promise((done) => setTimeout(done));
    expect(d.ctx.state).toBe("running");
  });

  it("rolls once for each thunder, and gives the device back when all is quiet", async () => {
    const d = device(), { sound, audio } = await woken(d);
    sound.frame({ rain: 1, distance: near });
    sound.thunder(3, 2500, 0.5);
    // A far one only rolls, and a near one cracks too.
    expect(d.ends).toHaveLength(1);
    sound.thunder(4, 200, 0);
    expect(d.ends).toHaveLength(3);
    sound.frame({ rain: 0, distance: near });
    d.ctx.currentTime += 3;
    sound.frame({ rain: 0, distance: near });
    expect(d.ctx.suspend).not.toHaveBeenCalled();
    for (let k = 0; k < 3; k++) {
      d.ctx.currentTime += 4;
      sound.frame({ rain: 0, distance: near });
    }
    expect(d.ctx.state).toBe("suspended");
    audio.enabled = false;
    sound.thunder(5, 200, 0);
    expect(d.ends).toHaveLength(3);
  });
});

it("makes far thunder softer, darker and longer", () => {
  const near = thunderAt(200), far = thunderAt(3000);
  expect(far.loud).toBeLessThan(near.loud / 3);
  expect(far.dark).toBeLessThan(near.dark / 2);
  expect(far.lasts).toBeGreaterThan(near.lasts);
  expect(rainHearing(410)).toBeLessThan(0.4);
  const shape = rollShape(7);
  expect(shape).toEqual(rollShape(7));
  expect(shape).not.toEqual(rollShape(8));
  expect([shape[0], shape.at(-1)]).toEqual([0, 0]);
  expect(Math.max(...shape)).toBeLessThanOrEqual(1.3);
  // Most of it is in its first half.
  const sum = (a: Float32Array) => a.reduce((x, y) => x + y, 0);
  expect(sum(shape.slice(0, 48))).toBeGreaterThan(2 * sum(shape.slice(48)));
});
