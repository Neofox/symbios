import { describe, expect, it } from "vitest";
import { Feet, type Floor, stepsAhead } from "./feet.ts";

const DT = 1 / 60;
const WALK = 1.2;

/** Ground along x with a floor of its own up to each `[x, y]`, found within 1.1 blocks as footY does. */
const ground = (...treads: [number, number][]): Floor => (x, y) => {
  const top = treads.find(([end]) => x < end)?.[1];
  return top !== undefined && Math.abs(top - y) <= 0.55 ? top : undefined;
};
const END = 1e9;
const up = ground([0, 0], [END, 0.5]);
const down = ground([0, 0.5], [END, 0]);

/** Walks from `x0` to `x1` at `speed` as the interpolator draws it, `lead` metres of the way known ahead, then stands for a second. */
function walk(floor: Floor, x0: number, x1: number, y: number, { speed = WALK, lead = 1, feet = new Feet(), dt = DT } = {}) {
  const dir = Math.sign(x1 - x0);
  const drawn: { x: number; y: number; floor: number }[] = [];
  const at = { x: x0, y, z: 0 };
  const step = (seconds: number) => {
    at.y = floor(at.x, at.y, 0) ?? at.y;
    const to = dir * Math.min(dir * x1, dir * at.x + lead);
    drawn.push({ x: at.x, y: feet.place(at, floor, to === at.x ? [] : [{ x: to, z: 0 }], seconds), floor: at.y });
  };
  step(0);
  while (dir * at.x < dir * x1) {
    at.x = dir * Math.min(dir * x1, dir * at.x + speed * dt);
    step(dt);
  }
  const walked = drawn.length;
  for (let i = 0; i < 60; i++) step(dt);
  return { drawn, walked: drawn.slice(0, walked), end: drawn.at(-1)!.y, feet };
}
const slopes = (d: { x: number; y: number }[]) => d.slice(1).map((p, i) => (p.y - d[i]!.y) / Math.abs(p.x - d[i]!.x));
const near = (d: { x: number; y: number }[], x: number) => d.reduce((a, b) => (Math.abs(b.x - x) < Math.abs(a.x - x) ? b : a)).y;

describe("stepsAhead", () => {
  it("lists the steps on the way, level by level, and stops at a wall or a drop it cannot take", () => {
    const stairs = ground([1, 0], [1.5, 0.5], [2, 1], [END, 3]);
    const steps = stepsAhead(stairs, { x: 0.8, y: 0, z: 0 }, [{ x: 1.2, z: 0 }, { x: 4, z: 0 }], 3);
    expect(steps.map((s) => s.y)).toEqual([0.5, 1]);
    // To the next look, a sixteenth of a metre on.
    for (const [i, edge] of [0.2, 0.7].entries()) expect(steps[i]!.at - edge).toBeGreaterThanOrEqual(0);
    for (const [i, edge] of [0.2, 0.7].entries()) expect(steps[i]!.at - edge).toBeLessThanOrEqual(1 / 16);
    expect(stepsAhead(stairs, { x: 0.8, y: 0, z: 0 }, [{ x: 0.9, z: 0 }])).toEqual([]);
    expect(stepsAhead(stairs, { x: 0.8, y: 0, z: 0 }, [])).toEqual([]);
  });
});

describe("Feet: one step", () => {
  it.each([WALK, 2.4])("climbs onto the block as the boots reach it, at %f m/s", (speed) => {
    const { drawn, walked, end } = walk(up, -1, 1, 0, { speed });
    expect(near(drawn, -0.3)).toBe(0);
    // Its boots neither stay in the block nor hang over the ground.
    expect(near(drawn, 0)).toBeGreaterThan(0.35);
    expect(near(drawn, 0.12)).toBe(0.5);
    expect(Math.max(...slopes(walked))).toBeLessThanOrEqual(1.6 + 1e-9);
    expect(Math.min(...slopes(walked))).toBeGreaterThanOrEqual(0);
    expect(end).toBe(0.5);
  });

  it.each([WALK, 2.4])("goes down only past the edge, never into the block it leaves, at %f m/s", (speed) => {
    const { drawn, walked, end } = walk(down, -1, 1, 0.5, { speed });
    for (const p of drawn) expect(p.y).toBeGreaterThanOrEqual(p.floor);
    expect(near(drawn, -0.05)).toBe(0.5);
    expect(near(drawn, 0.35)).toBe(0);
    expect(Math.min(...slopes(walked))).toBeGreaterThanOrEqual(-1.6 - 1e-9);
    expect(end).toBe(0);
  });

  it("draws the same slope at any frame rate", () => {
    const at = (dt: number) => [-0.1, 0, 0.1].map((x) => near(walk(up, -1, 1, 0, { dt }).drawn, x));
    // Apart by no more than the slope over one slow frame's walk and one look ahead.
    const apart = 1.6 * (WALK / 30 + 1 / 16);
    for (const dt of [1 / 30, 1 / 60, 1 / 144]) for (const [i, y] of at(dt).entries()) expect(Math.abs(y - at(1 / 240)[i]!), `${dt}`).toBeLessThan(apart);
  });

  it("without a view of the way ahead it climbs from the edge on", () => {
    const { drawn, end } = walk(up, -1, 1, 0, { lead: 0 });
    expect(near(drawn, -0.03)).toBe(0);
    expect(near(drawn, 0.4)).toBe(0.5);
    expect(end).toBe(0.5);
  });

  it("does not rise for a step it stops at, and settles where it stops halfway", () => {
    for (const p of walk(up, -1, -0.02, 0).drawn) expect(p.y).toBe(0);
    const { walked, end } = walk(down, -1, 0.1, 0.5);
    expect(walked.at(-1)!.y).toBeGreaterThan(0.3);
    expect(end).toBe(0);
  });

  it("goes back down when it turns round before the step", () => {
    const first = walk(up, -1, -0.1, 0, { lead: 1 });
    first.feet.place({ x: -0.1, y: 0, z: 0 }, up, [{ x: 1, z: 0 }], 0.1);
    const { drawn, end } = walk(up, -0.1, -1, 0, { feet: first.feet });
    expect(drawn[0]!.y).toBeGreaterThan(0);
    expect(end).toBe(0);
    for (const s of slopes(drawn.slice(0, 30))) expect(s).toBeLessThanOrEqual(0);
  });
});

describe("Feet: steps in a row", () => {
  const treads = (run: number, sign: 1 | -1) => ground(...Array.from({ length: 6 }, (_, i): [number, number] => [i === 5 ? END : i * run, 3 + sign * i * 0.5]));

  it.each([1, -1] as const)("takes stairs half a metre deep on one even slope (%i)", (sign) => {
    const { drawn, walked, end } = walk(treads(0.5, sign), -1, 4, 3);
    const between = slopes(walked).filter((_, i) => walked[i]!.x > 0.05 && walked[i]!.x < 1.9);
    for (const s of between) expect(s * sign).toBeCloseTo(1, 1);
    for (const p of drawn) expect(Math.abs(p.y - p.floor)).toBeLessThanOrEqual(0.5 + 1e-9);
    expect(end).toBe(3 + sign * 2.5);
  });

  it.each([1, -1] as const)("takes terraces a metre apart each in the same way, with none left over (%i)", (sign) => {
    const { drawn, end } = walk(treads(1, sign), -1, 6, 3);
    for (let i = 0; i < 4; i++) for (const x of [0, 0.1, 0.2]) expect(near(drawn, i + 1 + x) - near(drawn, i + x)).toBeCloseTo(sign * 0.5, 1);
    for (let i = 0; i < 5; i++) expect(near(drawn, i + 0.5)).toBe(3 + sign * (i + 1) * 0.5);
    expect(end).toBe(3 + sign * 2.5);
  });
});

describe("Feet: no slope", () => {
  it("is at its new place at once after a seek or a jump", () => {
    const feet = new Feet();
    const flat = ground([END, 0]);
    expect(feet.place({ x: 0, y: 0, z: 0 }, flat, [], DT)).toBe(0);
    feet.settle();
    expect(feet.place({ x: 0, y: 0.5, z: 0 }, ground([END, 0.5]), [], DT)).toBe(0.5);
    // Another place in one frame, or another floor.
    expect(feet.place({ x: 12, y: 0, z: 0 }, flat, [], DT)).toBe(0);
    expect(feet.place({ x: 12, y: 3, z: 0 }, ground([END, 3]), [], DT)).toBe(3);
  });

  it.each([1, -1])("follows a floor that changes twice under a creature that stands still (%i)", (sign) => {
    const feet = new Feet();
    const at = (y: number, seconds: number) => feet.place({ x: 0, y, z: 0 }, ground([END, y]), [], seconds);
    at(2, 0);
    // Two blocks dug, or placed, under it with no walking between.
    for (const y of [2 + sign * 0.5, 2 + sign, 2 + sign * 1.5]) for (const seconds of [0, DT]) expect(Number.isFinite(at(y, seconds)), `${y}`).toBe(true);
    for (let i = 0; i < 120; i++) at(2 + sign * 1.5, DT);
    expect(at(2 + sign * 1.5, DT)).toBe(2 + sign * 1.5);
  });

  it("follows its own height where nothing holds it, as in deep water", () => {
    const feet = new Feet();
    const none: Floor = () => undefined;
    for (const y of [2, 2.3, 1.9, 0.4]) expect(feet.place({ x: 0, y, z: 0 }, none, [{ x: 1, z: 0 }], DT)).toBe(y);
  });

  it("walks on from where a ladder held it", () => {
    const feet = new Feet();
    const flat = ground([END, 0]);
    feet.hold({ x: 0, y: 0.3, z: 0 });
    const y = feet.place({ x: 0.02, y: 0, z: 0 }, flat, [], DT);
    expect(y).toBeLessThan(0.3);
    expect(y).toBeGreaterThan(0.2);
  });

  it("stays still while no time is played", () => {
    const { feet } = walk(down, -1, 0.1, 0.5, { dt: 1 / 60 });
    const half = new Feet();
    half.hold({ x: 0.1, y: 0.3, z: 0 });
    for (let i = 0; i < 5; i++) expect(half.place({ x: 0.1, y: 0, z: 0 }, down, [], 0)).toBe(0.3);
    expect(feet.place({ x: 0.1, y: 0, z: 0 }, down, [], 0)).toBe(0);
  });
});
