import type { CreaturePanel, MindPanel } from "@symbios/contracts";
import { CreaturePanelFixtures, MindPanelFixtures } from "@symbios/contracts/fixtures";
import { expect, it } from "vitest";
import { costHtml, dollars, islandTime, mindState, nowHtml, sections, thoughtsHtml, together } from "./mind-panel.ts";

const clock = { stepMillis: 100, dayLengthMillis: 43_200_000, startTimeOfDay: 0.25 };
const thinking = CreaturePanelFixtures.thinking!;
const panel = thinking.panel!;
const everything = (p: CreaturePanel) => [nowHtml(p, clock), ...(p.panel ? [together(p.panel.lately).join(""), thoughtsHtml(p.panel, clock), costHtml(p.panel), ...sections(p.panel, clock).map((s) => s.title + s.count + s.html)] : [])].join("\n");

it("says what it does, why, and which layer had the idea", () => {
  const html = nowHtml(thinking, clock);
  expect(html).toContain("It tastes plum");
  expect(html).toContain("It supposes that plum is good to eat.");
  expect(html).toContain('class="chip judgement">quick judgement<');
  expect(html).toContain("resin and twig");
});

it("keeps what it supposes apart from what it knows", () => {
  const [supposes, knows, makes, remembers] = sections(panel, clock);
  expect(supposes!.html).toContain("Something comes of resin and twig together.");
  expect(supposes!.html).toContain("deep thought");
  expect(knows!.html).not.toContain("resin and twig");
  expect(knows!.html).toContain("Good to eat: berry.");
  expect(knows!.html).toContain("right 4 ×, wrong 0 ×");
  expect(makes!.count).toBe("1");
  expect(remembers!.html).toContain("day 1, 06:03");
});

it("shows whether the mind is there, asleep, thinking or away", () => {
  const state = (p: Partial<CreaturePanel>, m: Partial<MindPanel> = {}) => mindState({ ...thinking, panel: { ...panel, ...m }, ...p } as CreaturePanel)[0];
  expect(state({})).toBe("thinking");
  const { asking: _, ...quiet } = panel;
  expect(mindState({ ...thinking, panel: quiet })[0]).toBe("awake");
  expect(mindState({ ...thinking, panel: { ...quiet, asleep: true } })[0]).toBe("asleep");
  expect(state({ presence: "away" })).toBe("away");
  expect(nowHtml({ ...thinking, presence: "away" }, clock)).toContain("what it showed last");
  expect(nowHtml(CreaturePanelFixtures["nobody-yet"]!, clock)).toContain("No mind has come to it yet");
});

it("tells what is empty instead of leaving a gap", () => {
  const born = everything({ creatureId: "ent_000001", presence: "connected", panel: MindPanelFixtures.newborn! });
  for (const words of ["It looks around", "Nothing yet.", "Only its own body so far.", "Nothing that mattered yet.", "no key (OPENAI_API_KEY)"]) expect(born).toContain(words);
});

it("shows a thought as text, whatever a model wrote", () => {
  const evil = '<img src=x onerror="alert(1)">';
  const html = everything({
    ...thinking,
    panel: {
      ...panel,
      doing: { ...panel.doing!, what: evil, why: evil },
      lately: [{ ...panel.lately[0]!, what: evil, why: evil, came: evil }],
      asking: { ...panel.asking!, about: evil },
      thoughts: [{ ...panel.thoughts[0]!, text: evil, about: evil }],
      supposes: [{ text: evil, layer: "deep_thought" }], foods: [evil], rules: [{ text: evil }],
      makes: [{ makes: evil, needs: evil, worked: 1, failed: 0, canDo: false }], remembers: [{ tick: 1, text: evil }],
      models: { on: false, why: evil },
    },
  });
  expect(html).not.toContain("<img");
  expect(html).not.toContain('onerror="');
  expect(html.match(/&lt;img/g)!.length).toBeGreaterThan(11);
});

it("tells the same thing done again once", () => {
  const watch = { tick: 1, what: "watches the pond", why: "It does not know the pond yet.", layer: "rules", came: "went well" } as const;
  const told = together([watch, watch, watch, { ...watch, what: "rests" }, watch]);
  expect(told).toHaveLength(3);
  expect(told[0]).toContain("× 3");
  expect(told[2]).not.toContain("×");
});

it("counts the island's days and small change", () => {
  expect(islandTime(0, clock)).toBe("day 1, 06:00");
  expect(islandTime(432_000, clock)).toBe("day 2, 06:00");
  expect(islandTime(324_000 + 300, clock)).toBe("day 2, 00:01");
  expect([0, 12, 145, 2159, 21_590, 410_000, 3_000_000].map(dollars)).toEqual(["$0", "under $0.0001", "$0.0001", "$0.0022", "$0.0216", "$0.41", "$3.00"]);
});
