import { expect, it } from "vitest";
import { MOMENT } from "../render/rebuild.ts";
import { cluckAt, clucking, CLUCKS, KNOCKS } from "./hen-voice.ts";

const HENS = ["ent_000121", "ent_000122", "ent_000123", "ent_000124"];

it("clucks now and then, each hen for itself, and the same for everybody", () => {
  const said = (id: string) => {
    const keys = new Map<string, number[]>();
    for (let t = 1000; t < 1600; t += 1 / 30) {
      const c = cluckAt(id, t);
      if (c) keys.set(c.key, [...(keys.get(c.key) ?? []), c.age]);
    }
    return keys;
  };
  const all = HENS.map(said);
  // Two or three times a minute.
  for (const keys of all) {
    expect(keys.size).toBeGreaterThan(8);
    expect(keys.size).toBeLessThan(50);
    // It is told before it is heard, and its age only grows.
    for (const ages of keys.values()) {
      expect(ages[0]).toBeLessThan(0);
      expect(ages).toEqual(ages.toSorted((a, b) => a - b));
    }
  }
  expect(cluckAt(HENS[0]!, 1234.5)).toEqual(cluckAt(HENS[0]!, 1234.5));
  const starts = all.map((keys) => [...keys.keys()].map((k) => k.split(" ")[1]).join());
  expect(new Set(starts).size).toBe(HENS.length);
});

it("is heard beside the garden, and not from above the island", () => {
  expect(clucking(3)).toBeGreaterThan(0.8);
  expect(clucking(14)).toBeLessThan(0.25);
  expect(clucking(60)).toBe(0);
});

it("is short, and blocks land while the dust is still there", () => {
  for (const says of CLUCKS) expect(says.at(-1)![0]).toBeLessThan(0.8);
  for (const knocks of Object.values(KNOCKS)) for (const [at] of knocks) expect(at).toBeLessThan(MOMENT - 0.5);
});
