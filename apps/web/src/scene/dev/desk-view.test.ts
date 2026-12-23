import { parse, type CreaturePanel, type PanelDesk, type PanelDeskLine } from "@symbios/contracts";
import { CreaturePanelFixtures } from "@symbios/contracts/fixtures";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { plain, sizeOf, troubleOf } from "./desk-view.ts";
import { STATES } from "./mind-demo.ts";
import { MindCard } from "./mind-panel.ts";
import { type FakeDocument, type FakeElement, fakeDocument } from "./test-dom.ts";

const clock = { stepMillis: 100, dayLengthMillis: 43_200_000, startTimeOfDay: 0.25 };
let page: FakeDocument;
beforeEach(() => {
  page = fakeDocument();
  vi.stubGlobal("document", page);
  vi.stubGlobal("localStorage", { getItem: () => null, setItem() {} });
});
afterEach(() => vi.unstubAllGlobals());

const base = CreaturePanelFixtures.thinking!;
const NOW = 30_000;
const line = (more: Partial<PanelDeskLine> = {}): PanelDeskLine => ({ tick: NOW - 100, do: "run", typed: "ls", shown: "sheep.py\n", exit: 0, ...more });
const desk = (more: Partial<PanelDesk> = {}): PanelDesk => ({ there: true, lines: [line()], files: [{ path: "sheep.py", bytes: 41 }], strokes: 3, ...more });
const withDesk = (d: PanelDesk | undefined): CreaturePanel => {
  const { desk: _, ...panel } = base.panel!;
  return parse("CreaturePanel", { ...base, panel: { ...panel, tick: NOW, ...(d ? { desk: d } : {}) } });
};

function card() {
  const root = page.createElement("div");
  const mind = new MindCard(root as unknown as HTMLElement, clock, { again() {}, changed() {} });
  const el = root.children[0]!;
  const tabs = el.all("tabs")[0]!, tab = (name: string) => tabs.children.find((t) => t.textContent === name)!;
  const machine = el.all("machine")[0]!;
  const press = (key: string) => (tabs.onkeydown as (e: unknown) => void)({ key, preventDefault() {} });
  return { mind, el, tabs, tab, machine, press, all: (what: string) => machine.all(what) };
}

it("has a tab for the machine only once the creature has sat down at one", () => {
  const c = card();
  expect(c.tab("Machine").hidden).toBe(true);
  c.mind.show(withDesk(undefined));
  expect(c.tab("Machine").hidden).toBe(true);
  // The arrows pass it by.
  c.tab("Memory").focus();
  c.press("ArrowRight");
  expect(page.activeElement).toBe(c.tab("Cost"));

  c.mind.show(withDesk(desk()));
  expect(c.tab("Machine").hidden).toBe(false);
  c.press("ArrowLeft");
  expect(page.activeElement).toBe(c.tab("Machine"));
  expect(c.machine.hidden).toBe(false);
  // Another life has none. Whoever read there is back at the start.
  c.mind.show(withDesk(undefined));
  expect([c.tab("Machine").hidden, c.machine.hidden, c.tab("Now").attributes.get("aria-selected")]).toEqual([true, true, "true"]);
  expect(page.activeElement).toBe(c.tab("Now"));
});

it("tells what it makes, whether it sits there, what it typed and what came of it, and its files", () => {
  const c = card();
  c.mind.show(withDesk(desk({
    making: "A program that counts sheep.", strokes: 1312,
    lines: [
      line({ typed: "python3 sheep.py", shown: "baa 1\nbaa 2\n" }), line({ tick: NOW - 200, typed: "python3 shep.py", shown: "No such file\n", exit: 2 }),
      line({ tick: NOW - 300, do: "write", typed: "sheep.py\nprint('baa')", shown: "" }), line({ tick: 200, typed: "sleep 900", shown: "", refused: "late" }),
      line({ tick: 100, typed: "true", shown: "" }),
    ],
    files: [{ path: "sheep.py", bytes: 41 }, { path: "stories/pond.txt", bytes: 2412 }],
  })));
  const text = c.machine.textContent;
  for (const words of ["It sits there now", "Typed 1,312 times so far", "A program that counts sheep.", "Its files 2"]) expect(text).toContain(words);
  expect(c.all("li").slice(0, 5).map((li) => li.children[0]!.textContent)).toEqual([
    "07:39Typed", "07:39TypedIt ended with an error (2)", "07:38Wrote a file", "06:00TypedIt took too long and was stopped", "06:00Typed",
  ]);
  expect(c.all("typed").map((e) => e.textContent)).toEqual(["python3 sheep.py", "python3 shep.py", "sheep.py\nprint('baa')", "sleep 900", "true"]);
  expect(c.all("shown").map((e) => e.textContent)).toEqual(["baa 1\nbaa 2", "No such file"]);
  // Only a command that worked can be said to have shown nothing.
  expect(text.match(/The screen showed nothing/g)).toHaveLength(1);
  expect(c.all("files")[0]!.children.map((f) => f.children.map((e) => e.textContent))).toEqual([["sheep.py", "41 bytes"], ["stories/pond.txt", "2.4 kB"]]);

  c.mind.show(withDesk({ there: false, lines: [], files: [], strokes: 0 }));
  for (const words of ["It is somewhere else now", "It has not said what.", "It has not typed anything yet.", "It has no files yet."]) expect(c.machine.textContent).toContain(words);
});

it("tells the day of what it typed on another one", () => {
  const c = card();
  const panel = withDesk(desk({ lines: [line({ tick: 440_000 }), line({ tick: 200 })] }));
  c.mind.show({ ...panel, panel: { ...panel.panel!, tick: 441_000 } });
  expect(c.all("time").map((t) => t.textContent)).toEqual(["06:26", "Day 1, 06:00"]);
});

it("puts in what a program or a model wrote as text, whatever it is", () => {
  const evil = '</pre><img src=x onerror="alert(1)"><script>alert(2)</script><a href="https://example.org">';
  const signs = "\u001b[2J\u0007\u0000\u009b\u202Eolleh\u202C\u007f";
  const c = card();
  const before = page.markup.length;
  c.mind.show(withDesk(desk({
    making: evil, lines: [line({ typed: evil, shown: `${evil}\n\tnext` }), line({ tick: 5, typed: signs, shown: `a\r\nb\rc${signs}` }), line({ tick: 4, typed: "x".repeat(600), shown: "y".repeat(1200) })],
    files: [{ path: evil, bytes: 1 }, { path: "two\nlines", bytes: 1 }],
  })));
  // None of it was ever markup, not even escaped.
  for (const html of page.markup.slice(before)) expect(html).not.toMatch(/onerror|alert|example\.org|\u001b|xxxx|yyyy/);
  expect(c.machine.textContent).toContain(evil);
  expect(["img", "script", "a"].flatMap((tag) => c.all(tag))).toEqual([]);
  expect(c.all("typed")[0]!.textContent).toBe(evil);
  expect(c.all("shown")[0]!.textContent).toBe(`${evil}\n\tnext`);
  const seen = "␛[2J␇␀��olleh�␡";
  expect(c.all("typed")[1]!.textContent).toBe(seen);
  expect(c.all("shown")[1]!.textContent).toBe(`a\nb\nc${seen}`);
  expect(c.all("typed")[2]!.textContent).toHaveLength(600);
  expect(c.all("code")[1]!.textContent).toBe("two�lines");
});

it("leaves whoever reads in peace while nothing changes, and when a new line comes", () => {
  const c = card(), first = line({ shown: "a long text\n".repeat(80) });
  c.mind.show(withDesk(desk({ lines: [first] })));
  const [screen] = c.all("console") as [FakeElement], [made] = c.all("own") as FakeElement[], [file] = c.all("files")[0]!.children;
  const [words] = c.all("shown") as [FakeElement], [list] = c.all("typing") as [FakeElement];
  screen.scrollTop = 300;
  c.machine.scrollTop = 120;
  // Every write to a text, even of the same words, would lose a selection.
  const written: string[] = [];
  for (const e of [words, list, ...c.machine.all("span"), ...c.machine.all("p")]) {
    const { textContent } = e;
    Object.defineProperty(e, "textContent", { get: () => textContent, set: (t: string) => written.push(t) });
  }
  c.mind.show(structuredClone(withDesk(desk({ lines: [first] }))));
  expect(written).toEqual([]);
  expect(c.all("console")).toEqual([screen]);
  expect(c.all("files")[0]!.children[0]).toBe(file);
  expect(made).toBe(c.all("own")[0]);

  c.mind.show(withDesk(desk({ strokes: 3, lines: [line({ tick: NOW - 50, typed: "pwd" }), first] })));
  expect(c.all("console")[1]).toBe(screen);
  expect([screen.scrollTop, c.machine.scrollTop, screen.textContent.length > 900]).toEqual([300, 120, true]);
  // What came of a command later is told in its place.
  c.mind.show(withDesk(desk({ lines: [line({ tick: NOW - 50, typed: "pwd", exit: 1 }), first] })));
  expect(c.all("trouble")).toHaveLength(1);
  expect(c.all("console")[1]).toBe(screen);
});

it("lets the keyboard into every piece of the screen, since a long one scrolls", () => {
  const c = card();
  c.mind.show(withDesk(desk()));
  expect(c.all("console").map((e) => [e.tabIndex, e.attributes.get("role"), e.attributes.get("aria-label")])).toEqual([[0, "group", "The screen, 07:39"]]);
});

it("has words for sizes and for what went wrong", () => {
  expect([0, 1, 999, 1000, 9_949, 41_200, 999_499, 999_500, 1_204_811, 3_000_000_000].map(sizeOf)).toEqual(["0 bytes", "1 byte", "999 bytes", "1.0 kB", "9.9 kB", "41 kB", "999 kB", "1.0 MB", "1.2 MB", "3.0 GB"]);
  expect([{}, { exit: 0 }, { exit: 137 }, { refused: "off" as const }, { exit: 124, refused: "late" as const }].map(troubleOf)).toEqual([
    undefined, undefined, "It ended with an error (137)", "The machine did not run", "It took too long and was stopped"]);
  expect(plain("Dawn 🌅 é \t\n")).toBe("Dawn 🌅 é \t\n");
});

it("makes up a machine that shows all of this", () => {
  expect(STATES.machine!.panel!.desk!.lines.map(troubleOf)).toContain("The machine cannot do that");
  expect(STATES.hostile!.panel!.desk!.lines[0]!.shown).toContain("<script>");
});
