import type { CreaturePanel, MindPanel, PanelDesk, PanelThought } from "@symbios/contracts";
import { CreaturePanelFixtures, MindPanelFixtures } from "@symbios/contracts/fixtures";

/**
 * A made-up mind to look at the interface with, on the dev server only: `?mind=demo` thinks something
 * new every 25 seconds, and `?mind=<name>` holds one of `STATES` still.
 */

const base = CreaturePanelFixtures.thinking!;
const thinking = base.panel!;
const NOW = 432_000 + 9_400;

const THOUGHTS: readonly PanelThought[] = ([
  ["small_thought", "what just happened", "The rabbit is gone again. Fine. The wall will not run away from me.", "Run, then! I have walls to build."],
  ["judgement", "the weather", "Cloud over the hills. I would like a roof before that arrives.", undefined],
  ["deep_thought", "what it could make", "A sharp stone cuts, but it cuts my paw as much as the reed. If I tie it to a stick with something that holds, the paw stays far from the edge. Resin holds when it is cold. Twine holds always. So first I need twine, and for twine I need flax, and flax grows by the old field where I was yesterday and did not look twice.", "Flax. It was flax all along."],
  ["small_thought", "its evening", "Nobody has ever sat on this bank before me. I am almost sure of it.", "Good evening, pond."],
  ["small_thought", "the taste of plum", "Plum! Better than berry. Better than most things.", "Oh! This one is good."],
  ["deep_thought", "its day", "I set out to find planks and came back with a pocket full of reeds and one good stone. The hut has twelve blocks and no door. Still, when I stand inside it the wind goes around me instead of through me, and that is already a kind of house.", undefined],
] as const).map(([layer, about, text, said], i) => ({ tick: NOW - 120 - i * 4_700, layer, about, text, ...(said ? { said } : {}) }));

const { asking: _, ...quiet } = thinking;
const rich: MindPanel = {
  ...quiet,
  tick: NOW,
  feels: "mild in the sun, 17 °C",
  doing: { tick: NOW - 40, what: "gathers reeds by the pond", why: "It needs four more bundles for the roof of the hut.", layer: "small_thought" },
  lately: [
    { tick: NOW - 200, what: "runs after the rabbit", why: "It makes a dash for the rabbit, for fun.", layer: "rules", came: "it got away" },
    ...[0, 1, 2].map((i) => ({ tick: NOW - 900 - i * 90, what: "walks about", why: "It has never been over there.", layer: "rules", came: "went well" }) as const),
    { tick: NOW - 5_200, what: "tastes plum", why: "It supposes that plum is good to eat.", layer: "judgement", came: "went well" },
    { tick: NOW - 9_800, what: "tries resin and twig together", why: "Something may come of it.", layer: "deep_thought", came: "nothing came of it" },
  ],
  next: ["get 4 planks", "build on the hut by the pond", "eat something", "rest in the shade of the old oak", "look for flax"],
  thoughts: [...THOUGHTS],
  notes: [
    { tick: NOW - 3_000, text: "Reeds grow on the far side of the pond." },
    { tick: NOW - 90_000, text: "Do not dig under the lake's edge. It empties." },
  ],
  pastProjects: [
    { title: "A stool for the yard", tick: NOW - 60_000, finished: true },
    { title: "Catch the rabbit", tick: NOW - 200_000, finished: false },
  ],
  supposes: [
    ...["wheat", "pine", "flax", "small boulder", "shrub"].map((w) => ({ text: `The ${w} is not good to eat.`, layer: "judgement" }) as const),
    { text: "Something comes of resin and twig together.", layer: "deep_thought" },
    { text: "One gets twig from the oak.", layer: "experience" },
    { text: "A picked berry bush has berries again after about 9 hours.", layer: "experience" },
  ],
  foods: ["apple", "berry", "plum"],
  makes: [...thinking.makes, { makes: "twine", needs: "3 flax", worked: 1, failed: 2, canDo: false }],
  remembers: [
    { tick: NOW - 5_100, text: "It tasted plum, and it was good." },
    { tick: NOW - 70_000, text: "It slept outside, and it was cold." },
    { tick: 900, text: "It tasted berry, and it was good." },
  ],
};
const typing: PanelDesk = {
  there: true, strokes: 312, making: "A little program that counts the sheep for me, so that I can fall asleep before it is done.",
  lines: [
    { tick: NOW - 60, do: "run", typed: "python3 sheep.py", shown: "baa 1\nbaa 2\nbaa 3\n(nobody is asleep yet)\n", exit: 0 },
    { tick: NOW - 260, do: "write", typed: "sheep.py\nimport time\n\nfor n in range(1, 4):\n\tprint('baa', n)\n\ttime.sleep(1)\nprint('(nobody is asleep yet)')\n", shown: "" },
    { tick: NOW - 420, do: "run", typed: "python3 sheep.py", shown: "Traceback (most recent call last):\n  File \"/home/pip/sheep.py\", line 3, in <module>\n    prnt('baa', n)\n    ^^^^\nNameError: name 'prnt' is not defined. Did you mean: 'print'?\n", exit: 1 },
    { tick: NOW - 700, do: "run", typed: "curl https://example.org", shown: "", refused: "unusable" },
    { tick: NOW - 900, do: "read", typed: "stories/the-pond.txt", shown: "The pond does not know that it is a pond. I told it. It rippled a little.\n" },
    { tick: NOW - 430_000, do: "run", typed: "while true; do echo hello; done", shown: "hello\n".repeat(120), refused: "late" },
  ],
  files: [{ path: "sheep.py", bytes: 118 }, { path: "stories/the-pond.txt", bytes: 2_412 }, { path: "stories/what-the-rabbit-thinks-of-me-and-why-it-is-wrong.txt", bytes: 18_090 }, { path: "drawings/hut.svg", bytes: 1_204_811 }],
};
/** What a program or a page could write to trouble a viewer. */
const hostile: PanelDesk = {
  there: false, strokes: 1, making: "<b>bold</b> <img src=x onerror=alert(1)>",
  lines: [
    { tick: NOW - 60, do: "run", typed: "echo '</pre><script>alert(1)</script>'", shown: "</pre><script>alert(1)</script><img src=x onerror=alert(1)>\n<a href=\"https://example.org\">https://example.org</a>\n", exit: 0 },
    { tick: NOW - 90, do: "run", typed: "x".repeat(600), shown: "-".repeat(1200), exit: 137 },
    { tick: NOW - 120, do: "run", typed: "printf '\u001b[2J\u0007'", shown: "\u001b[31mred\u001b[0m \u202Eolleh\u202C \u0000\u007f\u009b end\n\ttab", exit: 0 },
  ],
  files: [{ path: "<img src=x onerror=alert(1)>.html", bytes: 12 }, { path: "a/".repeat(99) + "b", bytes: 1 }],
};
const connected = (panel: MindPanel): CreaturePanel => ({ ...base, panel });
const long = "I keep walking past that stone and every time it looks a little more like it wants to be moved, which is a silly thing to think about a stone. ".repeat(3).trim();

export const STATES: Readonly<Record<string, CreaturePanel | undefined>> = {
  rich: connected(rich),
  thinking: connected({ ...rich, asking: { tick: NOW - 20, layer: "small_thought", about: "What is this, and what could it try: resin and twig, or resin and reed?" } }),
  long: connected({
    ...rich,
    name: "Bartholomew of the Far Side of the Pond",
    mood: "torn between the cold, a good idea and a very long list of things that it would rather do first",
    thoughts: [{ ...THOUGHTS[0]!, text: long, said: `${long.slice(0, 180)}!` }, ...THOUGHTS.slice(1)],
    project: { ...thinking.project!, title: "A long wall from the old oak to the pond, with a gate that opens by itself", why: long.slice(0, 200), steps: Array.from({ length: 12 }, (_, i) => ({ text: `carry the stones of row ${i + 1} from the quarry to the wall`, done: i < 5 })), blocks: { placed: 3, all: 960 } },
  }),
  asleep: connected({ ...rich, asleep: true, doing: { tick: NOW - 900, what: "sleeps", why: "It is tired, and it is dark.", layer: "rules" } }),
  quiet: connected({ ...rich, quiet: true, feels: "cool by the water, 11 °C", doing: { tick: NOW - 1_300, what: "fishes in the pond", why: "It likes to sit by the water and think of nothing.", layer: "rules" } }),
  machine: connected({ ...rich, desk: typing, doing: { tick: NOW - 1_300, what: "sits at its machine", why: "It wants to see whether the sheep can be counted.", layer: "small_thought" } }),
  hostile: connected({ ...rich, desk: hostile }),
  away: { ...base, presence: "away", panel: rich },
  newborn: connected(MindPanelFixtures.newborn!),
  nobody: CreaturePanelFixtures["nobody-yet"]!,
  waking: { creatureId: base.creatureId, presence: "connected" },
  script: undefined,
};

/** Answers like the server would. An unknown name, such as `silent`, does not answer. */
export function demoMind(name: string): () => Promise<CreaturePanel | undefined> {
  const start = performance.now();
  return async () => {
    if (name !== "demo") {
      if (!Object.hasOwn(STATES, name)) throw new Error("no answer (made up)");
      return STATES[name];
    }
    const seconds = (performance.now() - start) / 1000;
    const round = Math.floor(seconds / 25);
    // Each round's thought keeps its own time, as a real one would.
    const thoughts = THOUGHTS.map((_, i) => ({ ...THOUGHTS.at((i - round) % THOUGHTS.length)!, tick: NOW + (round - i) * 250 }));
    const placed = 12 + round;
    const { doing } = [rich, STATES.thinking!.panel!][round % 2]!;
    return connected({
      ...rich, tick: NOW + Math.floor(seconds * 10), thoughts, doing: { ...doing!, what: ["gathers reeds by the pond", "walks to the oak", "builds on the hut by the pond"][Math.floor(seconds / 7) % 3]! },
      project: { ...rich.project!, blocks: { placed: Math.min(46, placed), all: 46 } },
      desk: { ...typing, lines: typing.lines.slice(Math.max(0, 2 - round)), strokes: typing.strokes + round },
      ...(seconds % 25 > 20 ? { asking: STATES.thinking!.panel!.asking! } : {}),
    });
  };
}
