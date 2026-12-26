import { describe, expect, it, vi } from "vitest";
import { Ambience, type AmbienceFrame } from "./ambience.ts";

const calm: AmbienceFrame = { daylight: 1, wind: 0, shore: 0, water: 0, sheltered: false, cold: false };

function listener() {
  const level: number[] = [], pitches: number[] = [], ends: number[] = [];
  const connect = (to: AudioNode) => to;
  const context = {
    currentTime: 0,
    createBufferSource: vi.fn(() => ({ connect, playbackRate: {}, start() {} })),
    createBiquadFilter: () => ({ connect, frequency: {} }),
    createStereoPanner: () => ({ connect, pan: {} }),
    createGain: () => {
      const index = level.push(0) - 1;
      return { connect, gain: { setTargetAtTime(v: number) { level[index] = v; }, setValueAtTime() {}, linearRampToValueAtTime() {} } };
    },
    createOscillator: () => ({
      connect, start() {}, stop(t: number) { ends.push(t); },
      frequency: { setValueAtTime(v: number) { pitches.push(v); }, exponentialRampToValueAtTime() {} },
    }),
  };
  const sound = new Ambience(context as unknown as BaseAudioContext, {} as AudioNode, {} as AudioBuffer);
  const listen = (time: number, change: Partial<AmbienceFrame> = {}, rain = 0) => {
    context.currentTime = time;
    sound.frame({ ...calm, ...change }, rain);
    return level.slice(0, 3);
  };
  return { sound, context, listen, pitches, ends, level };
}

describe("island ambience", () => {
  it("has air even on a still day and lets the rain and shelter soften it", () => {
    const air = (change: Partial<AmbienceFrame>, rain = 0) => listener().listen(0, change, rain)[0]!;
    const still = air({});
    expect(still).toBeGreaterThan(0);
    expect(air({ wind: 8 })).toBeGreaterThan(still);
    expect(air({ wind: 200 })).toBe(air({ wind: 10 }));
    expect(air({}, 1)).toBeLessThan(still);
    expect(air({ sheltered: true })).toBeLessThan(still);
  });

  it("swells near the sea and burbles by fresh water without rebuilding the loops", () => {
    const { sound, context, listen, pitches, level } = listener();
    expect(listen(0).slice(1)).toEqual([0, 0]);
    const surf = listen(1, { shore: 1 })[1]!;
    expect(surf).toBeGreaterThan(0);
    expect(listen(4, { shore: 1 })[1]).toBeLessThan(surf);
    const pool = listen(5, { water: 1 });
    expect(pool[1]).toBe(0);
    expect(pool[2]).toBeGreaterThan(0);
    expect(pitches.at(-1)).toBeLessThan(1000);
    expect(context.createBufferSource).toHaveBeenCalledTimes(3);
    sound.quiet();
    expect(level.slice(0, 3)).toEqual([0, 0, 0]);
    expect(listen(5)[0]).toBeGreaterThan(0);
  });

  it("keeps calls apart on the audio clock, switches to crickets in the dark and rests in a downpour", () => {
    const { listen, pitches, ends } = listener();
    listen(0);
    expect(ends).toHaveLength(0);
    listen(1);
    expect(pitches[0]).toBeGreaterThan(1500);
    expect(pitches[0]).toBeLessThan(3000);
    expect(ends[0]).toBeLessThan(2);
    listen(2);
    listen(60, {}, 1);
    listen(80, { daylight: 0, cold: true });
    expect(ends).toHaveLength(1);
    listen(100, { daylight: 0 });
    expect(ends).toHaveLength(2);
    expect(pitches.at(-1)).toBeGreaterThan(3500);
    expect(ends[1]).toBeLessThan(100.25);
  });
});
