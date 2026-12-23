import { parse, type CreaturePanel, type MindPanel, type PanelDeed } from "@symbios/contracts";
import { CreaturePanelFixtures, MindPanelFixtures } from "@symbios/contracts/fixtures";
import { expect, it } from "vitest";
import { demoMind, STATES } from "./mind-demo.ts";
import { costBlocks, dollars, emptyHtml, islandTime, knowsBlocks, memoryBlocks, mindState, nameOf, nowBlocks, storyBlocks, together, whoHtml } from "./mind-panel.ts";
import type { Block } from "./ui.ts";

const clock = { stepMillis: 100, dayLengthMillis: 43_200_000, startTimeOfDay: 0.25 };
type Shown = CreaturePanel & { panel: MindPanel };
const thinking = CreaturePanelFixtures.thinking as Shown;
const { panel } = thinking;
const newborn: Shown = { creatureId: "ent_000001", presence: "connected", panel: MindPanelFixtures.newborn! };
const html = (blocks: Block[]) => blocks.map((b) => b.html).join("\n");
const part = (blocks: Block[], key: string) => blocks.find((b) => b.key === key)?.html ?? "";
const pages = (p: Shown) => [nowBlocks(p, clock), storyBlocks(p.panel, clock), knowsBlocks(p.panel), memoryBlocks(p.panel, clock), costBlocks(p.panel)];
const everything = (p: Shown) => pages(p).map(html).join("\n");

it("says who it is, what it does, why, and which layer had the idea", () => {
  const doing = part(nowBlocks(thinking, clock), "doing");
  expect(nameOf(thinking)).toBe("Moss");
  expect(doing).toContain("Moss tastes plum");
  expect(doing).toContain("It supposes that plum is good to eat.");
  expect(doing).toContain('class="layer judgement">quick judgement<');
  expect(part(nowBlocks(newborn, clock), "doing")).toContain("The creature looks around");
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
  expect(part(blocks, "wonder")).toMatch(/Its last thought was at 06:59.*data-again/);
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
  expect(part(nowBlocks({ ...thinking, panel: { ...panel, next: ["a", "b", "c", "d", "e", "f"] } }, clock), "next")).toContain("and 2 more");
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
  expect(supposes).toContain("It only supposes <span>2</span>");
  expect(knows).not.toContain("resin and twig");
  expect(knows).toContain("Good to eat: berry.");
  expect(knows).toContain("Right 4 times, wrong never.");
  expect(part(blocks, "makes")).toContain("It can make <span>1</span>");
  expect(part(blocks, "makes")).not.toContain("Twine");
  expect(part(blocks, "ideas")).toContain("Twine");
});

it("remembers its notes, its moments and its past projects", () => {
  const all = html(memoryBlocks(panel, clock));
  for (const words of ["Reeds grow on the far side of the pond.", "Day 1, 06:03", "A stool for the yard", "Finished on day 1", "812 things"]) expect(all).toContain(words);
});

it("shows whether the mind is there, asleep, thinking or away", () => {
  const { asking: _, ...quiet } = panel;
  expect(mindState(thinking)).toBe("thinking");
  expect(mindState({ ...thinking, panel: quiet })).toBe("awake");
  expect(mindState({ ...thinking, panel: { ...quiet, asleep: true } })).toBe("asleep");
  expect(mindState({ ...thinking, presence: "away" })).toBe("away");
  expect(html(nowBlocks({ ...thinking, presence: "away" }, clock))).toContain("what it showed last");
  expect(emptyHtml(CreaturePanelFixtures["nobody-yet"]!)).toContain("No mind has come to it yet");
  expect(emptyHtml({ creatureId: "ent_000001", presence: "connected" })).toContain("just come in");
  expect(emptyHtml(undefined)).toContain("A script moves this creature");
});

it("tells what is empty instead of leaving a gap", () => {
  const born = everything(newborn);
  for (const words of ["looks around", "It has no words of its own", "Nothing at the moment.", "Nothing has happened to it yet.", "Nothing yet.", "Only its own body so far.", "Nothing that mattered yet.", "no key (OPENAI_API_KEY)"])
    expect(born).toContain(words);
  expect(html(nowBlocks({ ...newborn, panel: { ...newborn.panel, models: { on: true } } }, clock))).toContain("not put a thought into words yet");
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
      thoughts: [{ ...panel.thoughts[0]!, text: evil, about: evil, said: evil }],
      supposes: [{ text: evil, layer: "deep_thought" }], foods: [evil], rules: [{ text: evil }],
      makes: [{ makes: evil, needs: evil, worked: 1, failed: 0, canDo: false }], remembers: [said],
      models: { on: false, why: evil },
    },
  });
  expect(all).not.toContain("<img");
  expect(all).not.toContain('onerror="');
  // Each of the 26 places that a model can write to, and the asked question in a title as well.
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
