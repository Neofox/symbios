import { expect, it } from "vitest";
import type { Done } from "../deeds.ts";
import { Calls, QUIET, SOUNDS } from "./dog-voice.ts";

const did = (key: string, deed: Done["deed"], age = 0): Done => ({ key, animalId: "ent_stray000001", deed, age });

it("barks at what it barks at, and yips when it comes or brings something", () => {
  const kind = (deed: Done["deed"]) => new Calls().next([did("1", deed)], 100)?.kind;
  expect(["barked", "came", "fetched", "brought"].map((deed) => kind(deed as Done["deed"]))).toEqual(["bark", "yip", "yip", "yip"]);
  for (const deed of ["ate", "enjoyed", "flinched", "named", "grew_closer", "came_ashore"] as const) expect(kind(deed)).toBeUndefined();
});

it("is heard at most once every few seconds, however much goes on", () => {
  const calls = new Calls();
  expect(calls.next([did("1", "barked")], 100)?.key).toBe("1");
  // As long as it is fresh the same one is asked for in each frame.
  expect(calls.next([did("1", "barked", 0.3)], 100.3)?.key).toBe("1");
  expect(calls.next([did("1", "barked", 1), did("2", "barked")], 101)).toBeUndefined();
  expect(calls.next([did("3", "came")], 100 + QUIET - 0.1)).toBeUndefined();
  expect(calls.next([did("4", "came")], 100 + QUIET + 0.1)?.key).toBe("4");
});

it("does not sound what is over, and starts anew after a seek back", () => {
  const calls = new Calls();
  expect(calls.next([did("1", "barked", 2)], 100)).toBeUndefined();
  expect(calls.next([did("2", "barked")], 100)?.key).toBe("2");
  expect(calls.next([did("3", "barked")], 40)?.key).toBe("3");
});

it("barks in time with its jaws", () => {
  // The clip (animal.dog.asset.ts) lasts 1.1 seconds and opens the mouth at 0.14 and 0.5 of it.
  const opens = [0.14 * 1.1, 0.5 * 1.1];
  SOUNDS.bark.forEach(([at], i) => expect(Math.abs(at - opens[i]!)).toBeLessThan(0.05));
});
