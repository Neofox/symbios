import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { AwayCard, spanWords } from "./away-card.ts";
import type { Line, Since, Visit } from "./away.ts";
import { type FakeDocument, type FakeElement, fakeDocument } from "./test-dom.ts";

const clock = { dayLengthMillis: 43_200_000, startTimeOfDay: 0.25, stepMillis: 100 };
let page: FakeDocument;
beforeEach(() => {
  page = fakeDocument();
  vi.stubGlobal("document", page);
  vi.stubGlobal("HTMLElement", class {});
});
afterEach(() => vi.unstubAllGlobals());

const lines: Line[] = [
  { words: ["A letter from ", "Pip", " is waiting."], goal: { to: "letters" } },
  { words: ["Pip finished ", { own: "<b>A roof</b>" }, "."], goal: { to: "story" } },
  { words: ["Snow fell at dawn and still lies."] },
];

it("shows somebody's words as text only, and makes a block to press of a line that leads somewhere", () => {
  const go = vi.fn(), changed = vi.fn(), card = new AwayCard({ go, changed }), at = card.el as unknown as FakeElement;
  card.prepare("14 hours", lines);
  card.open = true;
  expect(at.all("li").map((li) => li.textContent)).toEqual(["A letter from Pip is waiting.", "Pip finished <b>A roof</b>.", "Snow fell at dawn and still lies."]);
  expect(page.markup.join()).not.toContain("roof");
  expect(at.all("own").map((e) => [e.tagName, e.textContent])).toEqual([["bdi", "<b>A roof</b>"]]);
  const [close, ...ways] = at.all("button");
  expect(ways).toHaveLength(2);
  (ways[1]!.onclick as () => void)();
  expect(go).toHaveBeenCalledExactlyOnceWith({ to: "story" });
  (close!.onclick as () => void)();
  expect(card.open).toBe(false);
  card.open = true;
  expect([card.open, at.all("li")]).toMatchObject([true, { length: 3 }]);
});

it("waits behind the hourglass, takes no focus and only opens with something to tell", () => {
  const card = new AwayCard({ go() {}, changed() {} });
  const field = page.createElement("textarea");
  page.activeElement = field;
  card.open = true;
  expect([card.open, card.tells]).toEqual([false, false]);
  card.prepare("14 hours", lines);
  expect([card.open, card.tells]).toEqual([false, true]);
  card.open = true;
  expect(card.open).toBe(true);
  expect(page.activeElement).toBe(field);
  card.open = false;
  expect(page.activeElement).toBe(field);
});

it("says how long it was, and how much of a very long absence it tells", () => {
  const HOUR = 3_600_000, visit = { tick: 180_000 } as Visit;
  const words = (since: Partial<Since>, away = 14 * HOUR) => spanWords(visit, away, since as Since, 100 * HOUR, clock);
  expect(words({ anew: false })).toBe("14 hours, since day 1, 16:00");
  expect(words({ anew: true })).toBe("14 hours");
  expect(words({ anew: false, cut: 50 * HOUR }, 144 * HOUR)).toBe("6 days, since day 1, 16:00. This is from the last 2 days.");
});
