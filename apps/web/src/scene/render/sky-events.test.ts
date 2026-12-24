import { describe, expect, it } from "vitest";
import { islandBlocks } from "../fixtures/island-export.ts";
import { FLASH_APART, FLASH_LIFE, flashShape, type Meteor, MOST_METEORS, meteorsAt, type Strike, strikeAt, thunderBetween } from "./sky-events.ts";

/** Every flash that somebody sees who looks 50 times a second. */
function flashes(from: number, seconds: number): Strike[] {
  const seen = new Map<number, Strike>();
  for (let t = from; t < from + seconds * 1000; t += 20) {
    const s = strikeAt(t);
    if (s) seen.set(s.key, s);
  }
  return [...seen.values()];
}

describe("lightning", () => {
  // An hour of storm, some months into a world.
  const from = 90 * 86_400_000, seen = flashes(from, 3600);

  it("never flashes twice within six seconds, and not much less than once in twenty", () => {
    expect(FLASH_APART).toBeGreaterThanOrEqual(6000);
    const gaps = seen.slice(1).map((s, i) => s.at - seen[i]!.at);
    expect(Math.min(...gaps)).toBeGreaterThanOrEqual(FLASH_APART);
    expect(seen.length).toBeGreaterThan(3600 / 20);
    expect(FLASH_LIFE).toBeLessThan(FLASH_APART);
  });

  it("is one soft swell and no flicker", () => {
    const values = Array.from({ length: FLASH_LIFE / 5 + 3 }, (_, i) => flashShape((i - 1) * 5));
    const top = values.indexOf(Math.max(...values));
    expect(values[top]).toBeGreaterThan(0.85);
    expect(values[top]).toBeLessThanOrEqual(1);
    values.forEach((v, i) => {
      if (i > 0) expect(i <= top ? v >= values[i - 1]! : v <= values[i - 1]!, `at ${i * 5} ms`).toBe(true);
    });
    // It takes some frames to come, so it never jumps.
    expect(top * 5).toBeGreaterThan(90);
    expect(flashShape(0)).toBe(0);
    expect(flashShape(FLASH_LIFE)).toBe(0);
  });

  it("is sometimes a bolt and sometimes inside the clouds, and a bolt never strikes the land", () => {
    const bolts = seen.filter((s) => s.bolt), { ground } = islandBlocks();
    expect(bolts.length / seen.length).toBeGreaterThan(0.35);
    expect(bolts.length / seen.length).toBeLessThan(0.65);
    for (const { x, z, distance } of bolts) {
      expect(Math.hypot(x, z)).toBeCloseTo(distance, 6);
      const hit = ground.exterior(x, z);
      if (hit) expect(ground.waterAtCell({ ...hit.block, y: hit.block.y + 1 }), `${x}, ${z}`).toBeDefined();
    }
  });

  it("is followed by its thunder after the time that sound takes, once", () => {
    const heard: Strike[] = [];
    for (let t = from; t < from + 3_600_000; t += 50) heard.push(...thunderBetween(t, t + 50));
    expect(new Set(heard.map((s) => s.key)).size).toBe(heard.length);
    for (const s of heard) expect((s.heard - s.at) / 1000).toBeCloseTo(s.distance / 340, 6);
    const keys = new Set(heard.map((s) => s.key));
    for (const s of seen) if (s.heard < from + 3_600_000) expect(keys.has(s.key)).toBe(true);
  });
});

describe("falling stars", () => {
  const from = 90 * 86_400_000, hour = new Map<number, Meteor>();
  let most = 0;
  for (let t = from; t < from + 3_600_000; t += 50) {
    const now = meteorsAt(t);
    most = Math.max(most, now.length);
    for (const m of now) hour.set(m.key, m);
  }
  const all = [...hour.values()];

  it("falls the same for two viewers, whenever they came", () => {
    for (const t of [0, 4_005_900, from + 12_345]) expect(meteorsAt(t)).toEqual(meteorsAt(t));
    for (const m of all.slice(0, 40)) expect(meteorsAt(m.at + 1).find((n) => n.key === m.key)).toEqual(m);
  });

  it("shows one every few seconds to half a minute, whichever way a view looks", () => {
    for (let k = 0; k < 8; k++) {
      const middle = (k / 8) * Math.PI * 2;
      const here = all.filter((m) => Math.cos(Math.atan2(m.from[0], -m.from[2]) - middle) > Math.cos(0.55));
      expect(3600 / here.length, `toward ${k * 45} degrees`).toBeGreaterThan(5);
      expect(3600 / here.length, `toward ${k * 45} degrees`).toBeLessThan(30);
    }
    expect(most).toBeLessThanOrEqual(MOST_METEORS);
  });

  it("crosses a part of the sky over the horizon, quickly, and mostly faintly", () => {
    for (const m of all) {
      for (const end of [m.from, m.to]) {
        expect(Math.hypot(...end)).toBeCloseTo(1, 6);
        expect(end[1]).toBeGreaterThan(0);
      }
      const long = Math.acos(m.from[0] * m.to[0] + m.from[1] * m.to[1] + m.from[2] * m.to[2]);
      expect(long).toBeGreaterThan(0.02);
      expect(long).toBeLessThan(0.6);
      expect(m.lasts).toBeLessThan(1300);
    }
    expect(all.filter((m) => m.bright > 0.7).length / all.length).toBeLessThan(0.3);
    expect(Math.max(...all.map((m) => m.bright))).toBeGreaterThan(0.9);
  });
});
