import { describe, expect, it, vi } from "vitest";
import { rainHearing, rollShape, thunderAt, WeatherSound } from "./weather-sound.ts";

/** An audio device whose clock the test turns. It remembers how loud each gain was set last, and each sound that ends. */
function device() {
  const gains: { value: number }[] = [], ends: number[] = [];
  const param = () => {
    const p = { value: 0, setValueAtTime() {}, linearRampToValueAtTime() {}, setValueCurveAtTime() {}, setTargetAtTime(v: number) { p.value = v; } };
    return p;
  };
  const node = () => ({ connect: (to: unknown) => to, gain: param(), pan: param(), Q: param(), frequency: param(), playbackRate: param() });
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
    resume: vi.fn(async () => { ctx.state = "running"; }),
    suspend: vi.fn(async () => { ctx.state = "suspended"; }),
  };
  return { ctx, gains, ends, make: vi.fn(() => ctx as unknown as AudioContext) };
}
const woken = async (d: ReturnType<typeof device>, on = true) => {
  const sound = new WeatherSound(on, d.make);
  sound.wake();
  await new Promise((done) => setTimeout(done));
  return sound;
};
const near = 10;

describe("the sound of the weather", () => {
  it("makes no device before somebody clicked, and none while the sound is off", async () => {
    const d = device(), sound = new WeatherSound(true, d.make);
    sound.frame({ rain: 1, distance: near });
    sound.thunder(1, 300, 0);
    expect(d.make).not.toHaveBeenCalled();
    await woken(d, false);
    expect(d.make).not.toHaveBeenCalled();
  });

  it("makes no sound without rain", async () => {
    const d = device(), sound = await woken(d);
    for (let k = 0; k < 100; k++) sound.frame({ rain: 0, distance: near });
    expect(d.ctx.createBufferSource).not.toHaveBeenCalled();
  });

  it("follows the rain quietly, and the switch", async () => {
    const d = device(), sound = await woken(d);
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
    sound.on = false;
    expect(loud(1)).toBe(0);
    sound.on = true;
    expect(loud(1)).toBeCloseTo(downpour);
    expect(loud(0)).toBe(0);
  });

  it("is silent while the page is out of sight, and comes back with it", async () => {
    const d = device(), sound = await woken(d);
    sound.frame({ rain: 1, distance: near });
    sound.rest();
    expect(d.ctx.state).toBe("suspended");
    sound.frame({ rain: 1, distance: near });
    await new Promise((done) => setTimeout(done));
    expect(d.ctx.state).toBe("running");
  });

  it("rolls once for each thunder, and gives the device back when all is quiet", async () => {
    const d = device(), sound = await woken(d);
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
    sound.on = false;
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
