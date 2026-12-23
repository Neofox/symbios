import type { Activity, WorldEvent } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import { type Cast, castAt, type DrawnIn, drawsIn, lastDrawnIn, lingers } from "./cast.ts";

const STEP = 100;
const cell = { x: 294, y: 21, z: 266 };
const casting = (startedTick: number, commandId = "cmd_cast0002"): Activity => ({ commandId, kind: "fish", phase: "perform", progress: 0, startedTick, targetPosition: { x: 19.25, y: 2.75, z: 5.25 } });
const ended = (at: number, itemType?: string): DrawnIn => ({ key: "cmd_cast0001", at, cell, itemType });
/** The cast at each of `seconds` after it began. */
const seen = (seconds: number[], last?: DrawnIn, began = 1000) => seconds.map((s) => castAt(casting(began), last, began * STEP + s * 1000, STEP));

describe("a throw", () => {
  it("swings the rod back and forward, lets the float fly, and leaves it on the water", () => {
    const [start, back, flies, lands, waits] = seen([0, 0.5, 1, 1.35, 12]) as [Cast, Cast, Cast, Cast, Cast];
    expect(start).toMatchObject({ lift: 0, out: 0, afloat: undefined });
    expect(back.lift).toBeGreaterThan(55);
    expect(back.out).toBe(0);
    expect(flies.out).toBeGreaterThan(0.3);
    expect(flies.arc).toBeGreaterThan(0.5);
    expect(lands).toMatchObject({ out: 1, arc: 0 });
    expect(lands.splash!.age).toBeCloseTo(0.05);
    expect(lands.rings).toHaveLength(1);
    expect(waits.lift).toBeCloseTo(0);
    expect(waits).toMatchObject({ out: 1, under: 0, caught: undefined });
  });

  it("never lets anything tug at the float while nobody knows what is on it", () => {
    for (const c of seen(Array.from({ length: 200 }, (_, i) => i / 10))) expect(c).toMatchObject({ under: 0, caught: undefined });
  });

  it("moves without a jump from one frame to the next, from the throw to the next one", () => {
    for (const item of [undefined, "food.fish"]) {
      const last = ended(100_000, item);
      let was: Cast | undefined;
      for (let ms = 0; ms < 8000; ms += 10) {
        // The next cast begins 300 ms after the end of the last one.
        const now = 100_000 + ms;
        const c = castAt(ms < 300 ? { ...casting(1000), commandId: last.key } : casting(1003), last, now, STEP);
        if (was) {
          expect(Math.abs(c.lift - was.lift), `lift at ${ms}`).toBeLessThan(6);
          expect(Math.abs(c.out - was.out), `out at ${ms}`).toBeLessThan(0.05);
          expect(Math.abs(c.under - was.under), `under at ${ms}`).toBeLessThan(0.03);
        }
        was = c;
      }
      expect(was).toMatchObject({ key: "cmd_cast0002", out: 1 });
    }
  });
});

describe("the end of a cast", () => {
  it("draws an empty line in along the water, and shows nothing on it", () => {
    for (let s = 0; s < 1.4; s += 0.05) expect(castAt(casting(1000), ended(100_000), 100_000 + s * 1000, STEP)).toMatchObject({ under: 0, caught: undefined, splash: undefined });
  });

  it("dips, comes out with what the world says, holds it up and puts it away", () => {
    const at = (s: number, item = "material.reed") => castAt(casting(1002), ended(100_000, item), 100_000 + s * 1000, STEP);
    expect(at(0.11)).toMatchObject({ key: "cmd_cast0001", out: 1, caught: undefined });
    expect(at(0.11).under).toBeGreaterThan(0.1);
    expect(at(0.6).caught!.itemType).toBe("material.reed");
    expect(at(2)).toMatchObject({ out: 0, under: 0 });
    expect(at(2).caught!.size).toBe(1);
    expect(at(3.38).caught!.size).toBeCloseTo(0);
    // Only then the next one is thrown, although it began long ago.
    expect(at(3.5)).toMatchObject({ key: "cmd_cast0002", out: 0, caught: undefined });
    expect(at(6).out).toBe(1);
  });

  it("is what the same moment always looks like, whatever was looked at before", () => {
    const last = ended(100_000, "food.fish"), now = 101_300;
    const first = castAt(casting(1002), last, now, STEP);
    castAt(casting(1002), last, 109_000, STEP);
    expect(castAt(casting(1002), last, now, STEP)).toEqual(first);
  });

  it("lets it sit on for a next cast, and longer with a catch to show", () => {
    expect(lingers(ended(100_000), 102_000)).toBe(true);
    expect(lingers(ended(100_000), 103_000)).toBe(false);
    expect(lingers(ended(100_000, "food.fish"), 103_000)).toBe(true);
    expect(lingers(ended(100_000, "food.fish"), 104_000)).toBe(false);
    expect(drawsIn(ended(100_000), 102_000)).toBe(false);
    // Until then the float hangs still.
    expect(castAt({ ...casting(1000), commandId: "cmd_cast0001" }, ended(100_000), 102_000, STEP)).toMatchObject({ lift: 0, out: 0, rings: [] });
  });
});

it("finds the last cast of this creature that is over at the drawn moment", () => {
  const event = (seq: number, simMillis: number, itemType?: string, actorId = "ent_000001"): WorldEvent => ({
    seq, worldId: "wld_island", tick: simMillis / STEP, simMillis, wallUnixMillis: 0, actorId, subjectIds: [actorId], correlationId: `cmd_cast000${seq}`,
    payload: { type: "fished", bodyId: "wb_pond", cell, ...(itemType ? { itemType } : {}) },
  });
  const events = [event(1, 20_000), event(2, 40_000, "food.fish"), event(3, 40_100, "material.twig", "ent_000002")];
  expect(lastDrawnIn(events, "ent_000001", 50_000)).toEqual({ key: "cmd_cast0002", at: 40_000, cell, itemType: "food.fish" });
  // The stream is a little ahead of the picture, and after a seek back it can be far ahead.
  expect(lastDrawnIn(events, "ent_000001", 39_950)?.key).toBe("cmd_cast0001");
  expect(lastDrawnIn(events, "ent_000001", 10_000)).toBeUndefined();
});
