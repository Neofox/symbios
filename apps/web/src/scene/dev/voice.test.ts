import { expect, it } from "vitest";
import { linesOf, pieces, place, readingMillis, Telling } from "./voice.ts";

const free = { left: 292, top: 12, right: 900, bottom: 788 };
const size = { w: 320, h: 100 };

it("cuts a long thought into pieces at its sentences, and loses no word", () => {
  const text = "Cloud over the hills. I would like a roof before that arrives. Then again, a very long sentence that says everything at once and never seems to come to its end has to be cut somewhere between two words.";
  const cut = pieces(text, 80);
  expect(cut[0]).toBe("Cloud over the hills. I would like a roof before that arrives.");
  expect(Math.max(...cut.map((c) => c.length))).toBeLessThanOrEqual(80);
  expect(cut.join(" ")).toBe(text);
  expect(pieces("Fine.", 80)).toEqual(["Fine."]);
});

it("says aloud first, and then thinks", () => {
  const thought = { tick: 1, layer: "small_thought", about: "it", text: "The wall will not run away." } as const;
  expect(linesOf({ ...thought, said: "Run, then!" }).map((l) => l.kind)).toEqual(["said", "thought"]);
  expect(linesOf(thought).map((l) => l.kind)).toEqual(["thought"]);
  expect(linesOf(thought, 12).map((l) => l.text)).toEqual(["The wall …", "will not run …", "away."]);
});

it("keeps words up for as long as it takes to read them, and only while they can be seen", () => {
  const telling = new Telling();
  const said = { kind: "said", text: "Run, then! I have walls to build, and they do not build themselves." } as const;
  const thought = { kind: "thought", text: "Fine." } as const;
  telling.start([said, thought]);
  expect(readingMillis(said.text)).toBeGreaterThan(5000);
  expect(telling.after(readingMillis(said.text) - 1, true)).toBe(said);
  expect(telling.after(60_000, false)).toBe(said);
  expect(telling.after(1, true)).toBe(thought);
  expect(telling.after(readingMillis(thought.text), true)).toBeUndefined();
  telling.start([said]);
  expect(telling.after(100_000, false)).toBeUndefined();
});

it("puts the bubble above the head, and clamps it between the cards", () => {
  expect(place({ x: 600, y: 300, tall: 200 }, size, free)).toEqual({ x: 440, y: 184, side: "above", tail: 160 });
  const edge = place({ x: 880, y: 300, tall: 200 }, size, free)!;
  expect(edge.x + size.w).toBe(free.right);
  expect(edge.tail).toBe(size.w - 24);
});

it("goes beside the creature, or to its feet, rather than over its face", () => {
  const near = { x: 500, y: 60, tall: 200 };
  const beside = place(near, size, free)!;
  expect(beside.side).toBe("right");
  expect(beside.x).toBeGreaterThan(near.x + near.tall * 0.3);
  const huge = place({ x: 596, y: 40, tall: 740 }, size, free)!;
  expect(huge.side).toBe("under");
  expect(huge.y + size.h).toBe(free.bottom);
  expect(place(near, size, { ...free, bottom: 130 })).toBeUndefined();
});
