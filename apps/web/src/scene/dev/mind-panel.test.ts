import { parse, type CreaturePanel, type MindPanel, type PanelDeed } from "@symbios/contracts";
import { CreaturePanelFixtures, MindPanelFixtures } from "@symbios/contracts/fixtures";
import { afterEach, expect, it, vi } from "vitest";
import { demoMind, STATES } from "./mind-demo.ts";
import { MindCard, costBlocks, dollars, emptyHtml, islandTime, knowsBlocks, memoryBlocks, mindState, nameOf, nowBlocks, storyBlocks, together, whoHtml } from "./mind-panel.ts";
import { fakeDocument } from "./test-dom.ts";
import type { Block } from "./ui.ts";

const clock = { stepMillis: 100, dayLengthMillis: 43_200_000, startTimeOfDay: 0.25 };
type Shown = CreaturePanel & { panel: MindPanel };
const thinking = CreaturePanelFixtures.thinking as Shown;
const { panel } = thinking;
const newborn: Shown = { creatureId: "ent_000001", presence: "connected", panel: MindPanelFixtures.newborn! };
const html = (blocks: Block[]) => blocks.map((b) => b.html).join("\n");
const part = (blocks: Block[], key: string) => blocks.find((b) => b.key === key)?.html ?? "";
const pages = (p: Shown) => [nowBlocks(p, clock), storyBlocks(p.panel, clock), knowsBlocks(p.panel), memoryBlocks(p.panel, clock), costBlocks(p.panel)];
const everything = (p: Shown) => whoHtml(nameOf(p), p.panel, true) + pages(p).map(html).join("\n");

afterEach(() => vi.unstubAllGlobals());

it("starts with a clear view and restores the reader’s explicit choice", () => {
  const page = fakeDocument();
  const prefs = new Map<string, string>();
  vi.stubGlobal("document", page);
  vi.stubGlobal("localStorage", { getItem: (k: string) => prefs.get(k) ?? null, setItem: (k: string, value: string) => prefs.set(k, value) });
  const root = page.createElement("div");
  const create = () => new MindCard(root as unknown as HTMLElement, clock, { again() {}, changed() {} });
  const first = create();
  first.show(thinking);
  expect(first.open).toBe(false);
  expect(root.all("footer")).toHaveLength(0);
  expect(page.markup.join("")).toContain("Character sealed");
  first.toggle();
  expect(first.open).toBe(true);
  expect(create().open).toBe(true);
  first.toggle();
  expect(create().open).toBe(false);
  first.turnTo("Story");
  expect(first.open).toBe(true);
  expect(page.activeElement?.textContent).toBe("Story");
  expect(create().open).toBe(false);
});

it("shows sleep once, in the header, with its reason and source in Now", () => {
  const asleep = STATES.asleep as Shown;
  expect(mindState(asleep)).toBe("asleep");
  const doing = part(nowBlocks(asleep, clock), "doing");
  expect(doing).not.toContain("sleeps");
  expect(doing).toContain(asleep.panel.doing!.why);
  expect(doing).toContain("built-in rules");
});

it("keeps identical spoken and thought text just once in each view", () => {
  const text = "My own words.";
  const same = { ...panel, thoughts: [{ ...panel.thoughts[0]!, text, said: text }] };
  for (const blocks of [nowBlocks({ ...thinking, panel: same }, clock), storyBlocks(same, clock)]) {
    expect(html(blocks).split(text)).toHaveLength(2);
    expect(html(blocks)).toContain("own said");
  }
});

it("says who it is, what it does, why, and which layer had the idea", () => {
  const doing = part(nowBlocks(thinking, clock), "doing");
  expect(nameOf(thinking)).toBe("Moss");
  expect(doing).toContain("Tastes plum");
  expect(doing).not.toContain("Moss");
  expect(doing).toContain("It supposes that plum is good to eat.");
  expect(doing).toContain('class="layer judgement">quick judgement<');
  expect(part(nowBlocks(newborn, clock), "doing")).toBe("");
});

it("puts its last words first, and tells what it said aloud from what it thought", () => {
  const blocks = nowBlocks(thinking, clock);
  expect(blocks[0]!.key).toBe("voice");
  expect(blocks[0]!.html).toMatch(/own said">.*Run, then! I have walls to build\./);
  expect(blocks[0]!.html).toMatch(/own thought">.*The wall will not run away from me\./);
  expect(blocks[0]!.html).not.toContain("handle");
  const silent = nowBlocks({ ...thinking, panel: { ...panel, thoughts: panel.thoughts.slice(1) } }, clock)[0]!.html;
  expect(silent).toContain("A sharp stone needs a handle.");
  expect(silent).not.toContain("said");
});

it("shows what it wonders about in the line where the last thought's time stands otherwise", () => {
  expect(part(nowBlocks(thinking, clock), "wonder")).toContain("Wondering: What is this, and what could it try: resin and twig?");
  const { asking: _, ...quiet } = panel;
  expect(part(nowBlocks({ ...thinking, panel: quiet }, clock), "wonder")).toMatch(/small thought.*06:59.*data-again/);
});

it("says that its thoughts are at rest, and shows no old thought as if it had it now", () => {
  const { asking: _, ...calm } = panel;
  const [last] = panel.thoughts;
  const blocks = nowBlocks({ ...thinking, panel: { ...calm, quiet: true } }, clock);
  expect(blocks[0]!.html).toContain("Its thoughts are at rest");
  expect(html(blocks)).not.toContain(last!.text);
  expect(html(blocks)).not.toContain(last!.said!);
  expect(part(blocks, "wonder")).toMatch(/Last thought.*06:59.*data-again/);
  expect(part(blocks, "doing")).toBe(part(nowBlocks({ ...thinking, panel: calm }, clock), "doing"));
  expect(html(storyBlocks({ ...calm, quiet: true }, clock))).toContain("The wall will not run away from me.");
  // Without it, or with a mind that is away, everything is as before.
  expect(nowBlocks({ ...thinking, panel: { ...calm, quiet: false } }, clock)).toEqual(nowBlocks({ ...thinking, panel: calm }, clock));
  expect(html(nowBlocks({ ...thinking, presence: "away", panel: { ...calm, quiet: true } }, clock))).not.toContain("at rest");
  expect(html(nowBlocks({ ...newborn, panel: { ...newborn.panel, quiet: true } }, clock))).not.toContain("data-again");
});

it("tells beside its mood what its body feels, when that is known", () => {
  expect(whoHtml("Moss", { mood: "content", feels: "warm by the fire, 14 °C" }, true)).toMatch(/content<.*class="feels">Warm by the fire, 14 °C</);
  expect(whoHtml("Moss", { mood: "content" }, true)).not.toContain("feels");
  expect(whoHtml("Moss", { feels: "<b>cold" }, false)).toContain("&lt;b&gt;cold");
});

it("tells its project with the steps, the blocks and what comes next", () => {
  const blocks = nowBlocks(thinking, clock);
  const project = part(blocks, "project");
  for (const words of ["A hut by the pond", "I want to hear the water when I wake up.", "12 of 46 blocks placed", '<li class="done">Find a flat place', '<li class="current">Get planks', '<li class="later">Put up the walls'])
    expect(project).toContain(words);
  expect(part(blocks, "next")).toMatch(/get 4 planks.*build on the hut by the pond.*rest/);
  const long = part(nowBlocks({ ...thinking, panel: { ...panel, next: ["a", "b", "c", "d", "e", "f"] } }, clock), "next");
  expect(long).toMatch(/<details><summary>.*6.*<\/summary>.*<li>f<\/li>/);
  expect(part(nowBlocks({ ...thinking, panel: { ...panel, next: ["Get planks", "Put up the walls"] } }, clock), "next")).toBe("");
});

it("tells its days as a story, the newest first, with a line where a day begins", () => {
  const deed: PanelDeed = { tick: 17_850, what: "rests", why: "It is tired.", layer: "rules", came: "went well" };
  const blocks = storyBlocks({ ...panel, tick: 330_000, lately: [{ ...deed, tick: 329_000, what: "wakes up" }, deed] }, clock);
  expect(blocks.map((b) => b.key)).toEqual(["asking", "deed 329000", "day 1", "deed 17850", "thought 17800", "thought 12000"]);
  expect(blocks[3]!.html).toMatch(/Rests\..*Went well\..*It is tired\./s);
});

it("keeps what it supposes apart from what it knows", () => {
  const blocks = knowsBlocks({ ...panel, makes: [...panel.makes, { makes: "twine", needs: "3 flax", worked: 1, failed: 2, canDo: false }] });
  const supposes = part(blocks, "supposes");
  const knows = part(blocks, "knows");
  expect(supposes).toContain("Something comes of resin and twig together.");
  expect(supposes).toContain("deep thought");
  expect(supposes).toContain("Guesses <span>2</span>");
  expect(knows).not.toContain("resin and twig");
  expect(knows).toContain("Good to eat: berry.");
  expect(knows).toContain("4 right");
  expect(part(blocks, "makes")).toContain("Can make <span>1</span>");
  expect(part(blocks, "makes")).not.toContain("Twine");
  expect(part(blocks, "ideas")).toContain("Twine");
  expect(part(blocks, "ideas")).toContain("1 successful, 2 failed");
});

it("remembers its notes, its moments and its past projects", () => {
  const all = html(memoryBlocks(panel, clock));
  for (const words of ["Reeds grow on the far side of the pond.", "Day 1, 06:03", "A stool for the yard", "Finished on day 1", "Actions</dt><dd>812"]) expect(all).toContain(words);
});

it("shows whether the mind is there, asleep, thinking or away", () => {
  const { asking: _, ...quiet } = panel;
  expect(mindState(thinking)).toBe("thinking");
  expect(mindState({ ...thinking, panel: quiet })).toBe("awake");
  expect(mindState({ ...thinking, panel: { ...quiet, asleep: true } })).toBe("asleep");
  expect(mindState({ ...thinking, presence: "away" })).toBe("away");
  expect(html(nowBlocks({ ...thinking, presence: "away" }, clock))).toContain("Last update");
  expect(emptyHtml(CreaturePanelFixtures["nobody-yet"]!)).toContain("Waiting for a mind");
  expect(emptyHtml({ creatureId: "ent_000001", presence: "connected" })).toContain("Waiting for the first update");
  expect(emptyHtml(undefined)).toContain("Scripted");
});

it("uses one empty state per empty page and skips missing sections", () => {
  const now = nowBlocks(newborn, clock);
  expect(now).toHaveLength(1);
  expect(html(now)).toContain("built-in rules");
  expect(part(now, "project")).toBe("");
  expect(html(nowBlocks({ ...newborn, panel: { ...newborn.panel, models: { on: true } } }, clock))).toContain("No thoughts yet");
  expect(storyBlocks(newborn.panel, clock)).toHaveLength(1);
  expect(knowsBlocks(newborn.panel)).toHaveLength(1);
  expect(memoryBlocks(newborn.panel, clock)).toHaveLength(1);
  expect(html(costBlocks(newborn.panel))).toContain("no key (OPENAI_API_KEY)");
  expect(knowsBlocks({ ...newborn.panel, foods: ["apple"] }).map((b) => b.key)).toEqual(["knows"]);
  expect(memoryBlocks({ ...newborn.panel, notes: panel.notes }, clock).map((b) => b.key)).toEqual(["notes"]);
});

it("shows everything as text, whatever a model wrote", () => {
  const evil = '<img src=x onerror="alert(1)">';
  const said = { text: evil, tick: 1 };
  const all = everything({
    ...thinking,
    panel: {
      ...panel,
      name: evil, mood: evil,
      doing: { ...panel.doing!, what: evil, why: evil },
      lately: [{ ...panel.lately[0]!, what: evil, why: evil, came: evil }],
      next: [evil],
      project: { title: evil, why: evil, since: 1, steps: [{ text: evil, done: true }, { text: evil, done: false }], blocks: { placed: 1, all: 2 } },
      pastProjects: [{ title: evil, tick: 1, finished: true }],
      notes: [said],
      asking: { ...panel.asking!, about: evil },
      thoughts: [{ ...panel.thoughts[0]!, text: evil, about: evil, said: evil + "!" }],
      supposes: [{ text: evil, layer: "deep_thought" }], foods: [evil], rules: [{ text: evil }],
      makes: [{ makes: evil, needs: evil, worked: 1, failed: 0, canDo: false }], remembers: [said],
      models: { on: false, why: evil },
    },
  });
  expect(all).not.toContain("<img");
  expect(all).not.toContain('onerror="');
  // Include the name and mood from the header and the asked question in a title as well.
  expect(all.match(/&lt;img/g)!.length).toBeGreaterThanOrEqual(26);
  const trial = html(costBlocks({ ...panel, spending: { ...panel.spending!, trial: { ...panel.spending!.trial!, name: evil } } }));
  expect(trial).not.toContain("<img");
});

it("tells the same thing done again once", () => {
  const watch = { tick: 1, what: "watches the pond", why: "It does not know the pond yet.", layer: "rules", came: "went well" } as const;
  const lately = [{ ...watch, tick: 9 }, { ...watch, tick: 8 }, { ...watch, tick: 7 }, { ...watch, tick: 6, what: "rests" }, { ...watch, tick: 5 }];
  expect(together(lately).map((t) => [t.deed.what, t.times, t.first])).toEqual([["watches the pond", 3, 7], ["rests", 1, 6], ["watches the pond", 1, 5]]);
  const story = storyBlocks({ ...newborn.panel, tick: 9, lately }, clock);
  expect(story).toHaveLength(3);
  expect(story[0]!.html).toContain("Watches the pond, 3 times.");
  expect(story[2]!.html).not.toContain("times");
});

it("counts the island's days and small change", () => {
  expect(islandTime(0, clock)).toBe("day 1, 06:00");
  expect(islandTime(432_000, clock)).toBe("day 2, 06:00");
  expect(islandTime(324_000 + 300, clock)).toBe("day 2, 00:01");
  expect([0, 12, 145, 2159, 21_590, 410_000, 3_000_000].map(dollars)).toEqual(["$0", "under $0.0001", "$0.0001", "$0.0022", "$0.0216", "$0.41", "$3.00"]);
  const cost = html(costBlocks(panel));
  for (const words of ["$0.41 of $3.00", "$17.25", "812 small thoughts", "$14.10", "6 deep thoughts"]) expect(cost).toContain(words);
});

it("makes up only minds that the contract allows", async () => {
  for (const state of [...Object.values(STATES), await demoMind("demo")()]) if (state) parse("CreaturePanel", state);
  await expect(demoMind("silent")()).rejects.toThrow("made up");
});
