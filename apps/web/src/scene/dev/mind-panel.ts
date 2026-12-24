import type { ClockRules, CreaturePanel, MindLayer, MindPanel, PanelDeed, PanelProject } from "@symbios/contracts";
import { DeskPage } from "./desk-view.ts";
import { esc, meter, picture, put, upper, type Block } from "./ui.ts";

/**
 * What the creature's mind shows of itself (ADR 0028), for reading only. The mind writes the
 * sentences, and this only lays them out. Its own words are set in a typeface of their own (`own`),
 * and everything that is told about it in the plain one. Its character is sealed, and the card says so.
 */

const LAYER: Record<MindLayer, string> = {
  rules: "built-in rules",
  experience: "own experience",
  judgement: "quick judgement",
  small_thought: "small thought",
  deep_thought: "deep thought",
};

type Clock = Pick<ClockRules, "dayLengthMillis" | "startTimeOfDay" | "stepMillis">;

function onIsland(tick: number, clock: Clock): { day: number; time: string } {
  const days = (tick * clock.stepMillis) / clock.dayLengthMillis + clock.startTimeOfDay;
  const minutes = Math.floor((days % 1) * 1440);
  const two = (n: number) => String(n).padStart(2, "0");
  return { day: Math.floor(days) + 1, time: `${two(Math.floor(minutes / 60))}:${two(minutes % 60)}` };
}

/** "day 2, 07:40" on the island's clock. */
export function islandTime(tick: number, clock: Clock): string {
  const { day, time } = onIsland(tick, clock);
  return `day ${day}, ${time}`;
}

/** The time of day of `tick`, and its day unless that is today. */
function whenIn(tick: number, now: number, clock: Clock): string {
  const at = onIsland(tick, clock);
  return at.day === onIsland(now, clock).day ? at.time : upper(islandTime(tick, clock));
}

/** Millionths of a dollar as a price. Small ones keep the digits that say something. */
export function dollars(micros: number): string {
  const value = micros / 1e6;
  if (micros === 0) return "$0";
  return value >= 0.1 ? `$${value.toFixed(2)}` : value < 0.0001 ? "under $0.0001" : `$${value.toFixed(4).replace(/0+$/, "")}`;
}

export const nameOf = (p: CreaturePanel | undefined): string => p?.panel?.name ?? "The creature";

/** One word for the state of the mind. */
export function mindState(p: CreaturePanel): "away" | "waking" | "thinking" | "asleep" | "awake" {
  if (p.presence === "away") return "away";
  if (!p.panel) return "waking";
  if (p.panel.asking) return "thinking";
  return p.panel.asleep ? "asleep" : "awake";
}

const times = (n: number) => (n === 1 ? "once" : n === 2 ? "twice" : `${n} times`);
const stop = (s: string) => (/[.!?…]$/.test(s) ? s : `${s}.`);
const layer = (l: MindLayer) => `<span class="layer ${l}">${LAYER[l]}</span>`;
const list = (items: readonly string[], kind = "", tag = "ul") => `<${tag}${kind && ` class="${kind}"`}>${items.map((i) => `<li>${i}</li>`).join("")}</${tag}>`;
const none = (what: string) => `<p class="soft">${what}</p>`;
const heading = (title: string, count?: number) => `<h2>${title}${count ? ` <span>${count}</span>` : ""}</h2>`;

/** Its name and its mood, in its own words, and what its body feels. */
export function whoHtml(name: string, panel: Pick<MindPanel, "mood" | "feels"> | undefined, own: boolean): string {
  return `<h1${own ? ' class="own"' : ""}>${esc(name)}</h1><p class="own mood">${esc(panel?.mood ?? "")}</p>${panel?.feels ? `<p class="feels">${esc(upper(panel.feels))}</p>` : ""}`;
}

/** What there is to read before there is a mind to show. */
export function emptyHtml(p: CreaturePanel | undefined): string {
  if (!p) return "<p>A script moves this creature, so there is no mind to show.</p>";
  return p.presence === "away"
    ? "<p>No mind has come to it yet. Its body dozes until one does.</p>"
    : "<p>Its mind has just come in. It will show itself in a moment.</p>";
}

function project(p: PanelProject): string {
  const now = p.steps.findIndex((s) => !s.done);
  const steps = p.steps.map((s, i) => `<li class="${s.done ? "done" : i === now ? "current" : "later"}">${esc(upper(s.text))}<span class="unseen">${s.done ? " (done)" : i === now ? " (now)" : ""}</span></li>`);
  const built = p.blocks && `${p.blocks.placed} of ${p.blocks.all} blocks placed`;
  return `${heading("What it has set itself to do")}<p class="title">${esc(p.title)}</p><p class="own why">${esc(p.why)}</p>${
    p.blocks ? `<div class="built">${meter("Building", p.blocks.placed / p.blocks.all, built!, "plain", 20)}<span>${built}</span></div>` : ""}${
    steps.length ? `<ul class="steps">${steps.join("")}</ul>` : ""}`;
}

/** At a glance: its last words or that it has none now, what it is doing and why, its project, and what comes after. */
export function nowBlocks(p: CreaturePanel & { panel: MindPanel }, clock: Clock): Block[] {
  const { doing, asking, thoughts, next, models } = p.panel;
  const [last] = thoughts;
  // Its last thought is an old one then. It stays in its story.
  const quiet = p.panel.quiet && p.presence !== "away";
  const when = last && onIsland(last.tick, clock).time;
  const blocks: Block[] = [];
  if (p.presence === "away") blocks.push({ key: "away", html: '<p class="notice">Its mind is away, and its body dozes. This is what it showed last.</p>' });
  blocks.push(quiet ? { key: "quiet", html: '<p class="title">Its thoughts are at rest</p><p class="soft">It has put them aside for a while.</p>' } : {
    key: "voice",
    html: last
      ? `${last.said ? `<p class="own said"><span class="unseen">It said: </span>${esc(last.said)}</p>` : ""}<p class="own thought"><span class="unseen">It thought: </span>${esc(last.text)}</p>`
      : models.on
        ? none("It has not put a thought into words yet.")
        : none("It has no words of its own. It lives by its built-in rules and by what it learns."),
  });
  // One line that is always there, so that nothing below it moves when a question goes out.
  blocks.push({
    key: "wonder",
    html: asking
      ? `<p class="line"><span class="cubes" aria-hidden="true"><i></i><i></i><i></i></span><span class="cut" title="${esc(asking.about)}">Wondering: ${esc(asking.about)}</span></p>`
      : last ? `<p class="line">${quiet ? `<span>Its last thought was at ${when}</span>` : `${layer(last.layer)}<span>${when}</span>`}<button type="button" data-again title="Shows its last words above its head once more (R)">Say it again</button></p>` : "",
  });
  blocks.push({
    key: "doing",
    html: doing
      ? `<p class="title">${esc(nameOf(p))} ${esc(doing.what)}</p><p>${esc(doing.why)}</p><p class="line">${layer(doing.layer)}</p>`
      : `<p class="title">${esc(nameOf(p))} looks around</p>`,
  });
  blocks.push({ key: "project", html: p.panel.project ? project(p.panel.project) : heading("What it has set itself to do") + none("Nothing at the moment.") });
  if (next.length) {
    const rest = next.length - 4;
    blocks.push({ key: "next", html: heading("After this it means to") + list(next.slice(0, 4).map(esc), "next", "ol") + (rest > 0 ? none(`and ${rest} more`) : "") });
  }
  return blocks;
}

/** The same thing done again and again is told once, with how often. Newest first, as they come. */
export function together(deeds: readonly PanelDeed[]): { deed: PanelDeed; first: number; times: number }[] {
  const out: { deed: PanelDeed; first: number; times: number }[] = [];
  for (const deed of deeds) {
    const last = out.at(-1);
    if (last && last.deed.what === deed.what && last.deed.came === deed.came && last.deed.layer === deed.layer) {
      last.times++;
      last.first = deed.tick;
    } else out.push({ deed, first: deed.tick, times: 1 });
  }
  return out;
}

/** Its train of thought, with what it did in between. Newest first, and a line where a day begins. */
export function storyBlocks(p: MindPanel, clock: Clock): Block[] {
  const entries = [
    ...p.thoughts.map((t) => ({
      key: `thought ${t.tick}`, tick: t.tick,
      html: `${t.said ? `<p class="own said"><span class="unseen">It said: </span>${esc(t.said)}</p>` : ""}<p class="own thought">${esc(t.text)}</p><p class="line">${layer(t.layer)}<span>on ${esc(t.about)}</span></p>`,
    })),
    ...together(p.lately).map(({ deed: d, first, times: n }) => ({
      key: `deed ${first}`, tick: d.tick,
      html: `<p>${esc(upper(d.what))}${n > 1 ? `, ${n} times` : ""}${d.came ? `. <span class="soft">${esc(stop(upper(d.came)))}</span>` : ""}</p><p class="soft">${esc(d.why)}</p>${d.layer === "rules" ? "" : `<p class="line">${layer(d.layer)}</p>`}`,
    })),
  ].sort((a, b) => b.tick - a.tick);
  const blocks: Block[] = [];
  if (p.asking) blocks.push({ key: "asking", html: `<div class="entry"><time>${onIsland(p.asking.tick, clock).time}</time><div><p>Wondering: ${esc(p.asking.about)}</p><p class="line">${layer(p.asking.layer)}</p></div></div>` });
  const seen = new Set<string>();
  let today = onIsland(p.tick, clock).day;
  for (const e of entries) {
    const { day, time } = onIsland(e.tick, clock);
    if (day !== today) blocks.push({ key: `day ${day}`, html: `<h2>Day ${day}</h2>` });
    today = day;
    let key = e.key;
    while (seen.has(key)) key += "'";
    seen.add(key);
    blocks.push({ key, html: `<div class="entry"><time>${time}</time><div>${e.html}</div></div>` });
  }
  return blocks.length ? blocks : [{ key: "none", html: none("Nothing has happened to it yet.") }];
}

/** What it is sure of comes first. What it only supposes stands apart, under where the idea came from. */
export function knowsBlocks(p: MindPanel): Block[] {
  const right = (r: MindPanel["rules"][number]) => (r.right === undefined ? "" : ` <span class="soft">Right ${times(r.right)}, wrong ${r.wrong ? times(r.wrong) : "never"}.</span>`);
  const sure = [...(p.foods.length ? [`Good to eat: ${p.foods.map(esc).join(", ")}.`] : []), ...p.rules.map((r) => esc(r.text) + right(r))];
  const make = (m: MindPanel["makes"][number]) => `${esc(upper(m.makes))} <span class="soft">from ${esc(m.needs)}. Worked ${m.worked ? times(m.worked) : "never"}, failed ${m.failed ? times(m.failed) : "never"}.</span>`;
  const can = p.makes.filter((m) => m.canDo);
  const ideas = p.makes.filter((m) => !m.canDo);
  const guesses = Map.groupBy(p.supposes, (g) => g.layer);
  const blocks: Block[] = [
    { key: "knows", html: heading("It knows", sure.length) + (sure.length ? list(sure, "sure") : none("Only its own body so far.")) },
    { key: "makes", html: heading("It can make", can.length) + (can.length ? list(can.map(make), "sure") : none("Nothing yet.")) },
  ];
  if (ideas.length) blocks.push({ key: "ideas", html: heading("It is still trying to make", ideas.length) + list(ideas.map(make), "maybe") });
  blocks.push({
    key: "supposes",
    html: heading("It only supposes", p.supposes.length) + (p.supposes.length
      ? [...guesses].map(([from, all]) => `<p class="line">${layer(from)}</p>${list(all.map((g) => esc(g.text)), "maybe")}`).join("")
      : none("Nothing that it has not tried.")),
  });
  return blocks;
}

/** What stays with it: its notes, the moments that mattered, and what it had set itself before. */
export function memoryBlocks(p: MindPanel, clock: Clock): Block[] {
  const dated = (items: MindPanel["notes"], own = "") => `<ul class="dated">${items.map((m) => `<li${own}>${esc(m.text)} <time>${upper(islandTime(m.tick, clock))}</time></li>`).join("")}</ul>`;
  const { counts: c } = p;
  return [
    { key: "notes", html: heading("What it wants to keep in mind", p.notes.length) + (p.notes.length ? dated(p.notes, ' class="own"') : none("It has not noted anything down.")) },
    { key: "remembers", html: heading("Moments that mattered", p.remembers.length) + (p.remembers.length ? dated(p.remembers) : none("Nothing that mattered yet.")) },
    {
      key: "past",
      html: heading("What it had set itself before", p.pastProjects.length) + (p.pastProjects.length
        ? `<ul class="dated">${p.pastProjects.map((o) => `<li>${esc(o.title)} <span class="soft">${o.finished ? "Finished" : "Let go of"} on ${islandTime(o.tick, clock)}</span></li>`).join("")}</ul>`
        : none("Nothing before this.")),
    },
    { key: "counts", html: none(`In all it has met ${c.kinds} kinds of things, remembers ${c.places} places and ${c.moments} moments, and has set out to do ${c.deeds} things.`) },
  ];
}

const KINDS: Record<string, string> = { judgement: "quick judgements", small_thought: "small thoughts", deep_thought: "deep thoughts" };

export function costBlocks({ spending: s, models }: MindPanel): Block[] {
  if (!models.on) return [{ key: "cost", html: `<p class="title">Its thoughts cost nothing</p><p>${esc(models.why ?? "No model is asked.")}</p>` }];
  if (!s) return [{ key: "cost", html: none("Nothing has been told about it yet.") }];
  const row = (label: string, value: string) => `<div><dt>${label}</dt><dd>${value}</dd></div>`;
  const { trial } = s;
  return [
    { key: "cost", html: `${heading("What its thoughts cost")}<dl class="big">${row("Today", dollars(s.todayMicrodollars))}${row("This month", dollars(s.settledMicrodollars + s.reservedMicrodollars))}</dl>` },
    ...(trial ? [{
      key: "trial",
      html: `${heading(`Trial “${esc(trial.name)}”`)}<div class="built">${meter("Trial spent", trial.chargedMicrodollars / trial.limitMicrodollars, `${dollars(trial.chargedMicrodollars)} of ${dollars(trial.limitMicrodollars)}`, "plain", 20)}<span>${dollars(trial.chargedMicrodollars)} of ${dollars(trial.limitMicrodollars)}</span></div>`,
    }] : []),
    ...(s.byModel.length ? [{ key: "kinds", html: `${heading("By kind")}<dl>${s.byModel.map((m) => row(`${m.requests.toLocaleString("en-US")} ${KINDS[m.mode] ?? esc(m.mode)}`, dollars(m.chargedMicrodollars))).join("")}</dl>` }] : []),
  ];
}

/** Reads the panel once a second while the page is seen, and tells what came or that nothing did. */
export function watchMind(read: () => Promise<CreaturePanel | undefined>, tell: (p: CreaturePanel | undefined | Error) => void): void {
  let busy = false;
  const look = async () => {
    if (busy || document.hidden) return;
    busy = true;
    try {
      tell(await read());
    } catch (e) {
      tell(e as Error);
    } finally {
      busy = false;
    }
  };
  setInterval(() => void look(), 1000);
  void look();
}

const TABS = ["Now", "Story", "Knows", "Memory", "Machine", "Cost"] as const;
type Tab = (typeof TABS)[number];

/** The card: who it is on top, always there, and the ways to look closer. The machine is one once it has sat down at it. */
export class MindCard {
  readonly el = document.createElement("section");
  readonly #clock: Clock;
  readonly #head = document.createElement("header");
  readonly #empty = document.createElement("div");
  readonly #sealed = document.createElement("footer");
  readonly #tablist = document.createElement("div");
  readonly #tabs = new Map<Tab, { tab: HTMLButtonElement; panel: HTMLElement }>();
  readonly #desk: DeskPage;
  readonly #changed: () => void;
  readonly #parts = { who: "", state: "" };

  constructor(root: HTMLElement, clock: Clock, on: { again(): void; changed(): void }) {
    this.#clock = clock;
    this.#changed = on.changed;
    this.el.className = "card mind";
    this.el.setAttribute("aria-label", "The creature's mind");
    const grow = document.createElement("button");
    grow.type = "button";
    grow.className = "grow";
    grow.innerHTML = picture("grow");
    const tall = (v: boolean) => {
      this.el.classList.toggle("tall", v);
      grow.setAttribute("aria-label", v ? "Make the card smaller" : "Make the card taller");
      on.changed();
    };
    grow.onclick = () => tall(!this.el.classList.contains("tall"));
    this.#tablist.className = "tabs";
    this.#tablist.setAttribute("role", "tablist");
    this.#tablist.setAttribute("aria-label", "Its mind");
    this.#tablist.onkeydown = (e) => {
      const there = TABS.filter((t) => !this.#tabs.get(t)!.tab.hidden);
      const at = there.findIndex((t) => this.#tabs.get(t)!.tab === document.activeElement);
      const to = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: there.length - 1 }[e.key];
      if (to === undefined) return;
      e.preventDefault();
      this.#select(there.at(to % there.length)!, true);
    };
    this.#sealed.textContent = "Its character is sealed. Watch, and learn who it is.";
    this.#empty.className = "page empty";
    this.el.append(grow, this.#head, this.#tablist, this.#empty);
    for (const name of TABS) {
      const tab = document.createElement("button");
      tab.type = "button";
      tab.id = `mind-${name}`;
      tab.textContent = name;
      tab.setAttribute("role", "tab");
      tab.onclick = () => this.#select(name);
      const panel = document.createElement("div");
      panel.className = `page ${name.toLowerCase()}`;
      panel.tabIndex = 0;
      panel.setAttribute("role", "tabpanel");
      panel.setAttribute("aria-labelledby", tab.id);
      this.#tabs.set(name, { tab, panel });
      this.#tablist.append(tab);
      this.el.append(panel);
    }
    this.#desk = new DeskPage(this.#tabs.get("Machine")!.panel);
    this.#offer(false);
    this.el.append(this.#sealed);
    this.el.addEventListener("click", (e) => {
      if ((e.target as Element).closest("[data-again]")) on.again();
    });
    root.append(this.el);
    tall(false);
    this.#select("Now");
    this.open = localStorage.getItem("symbios.mind") !== "closed";
  }

  /** Shows the machine's tab, or takes it away and whoever reads there back to the first one. */
  #offer(machine: boolean): void {
    const { tab, panel } = this.#tabs.get("Machine")!;
    tab.hidden = !machine;
    if (!machine && !panel.hidden) this.#select("Now", document.activeElement === tab);
  }

  #select(name: Tab, focus = false): void {
    for (const [other, { tab, panel }] of this.#tabs) {
      tab.setAttribute("aria-selected", String(other === name));
      tab.tabIndex = other === name ? 0 : -1;
      panel.hidden = other !== name;
    }
    if (focus) this.#tabs.get(name)!.tab.focus();
  }

  get open(): boolean {
    return !this.el.hidden;
  }

  set open(v: boolean) {
    this.el.hidden = !v;
    this.#changed();
  }

  /** Opens the card at one of its tabs, for somebody who asked for that. */
  turnTo(name: Exclude<Tab, "Machine">): void {
    this.open = true;
    this.#select(name, true);
    this.#tabs.get(name)!.panel.scrollTop = 0;
  }

  toggle(): void {
    this.open = !this.open;
    localStorage.setItem("symbios.mind", this.open ? "open" : "closed");
  }

  show(p: CreaturePanel | undefined | Error): void {
    // What it showed last stays readable while no word comes.
    if (p instanceof Error) {
      if (!this.#head.childElementCount) this.#who("The creature", undefined);
      this.#state("silent", "No word", p.message);
      if (!this.el.dataset.mind) this.#bare("<p>No word comes from its mind. The page asks again every second.</p>");
      return;
    }
    this.#who(nameOf(p), p?.panel, p?.panel?.name !== undefined);
    const state = p ? mindState(p) : "none";
    this.#state(state, state === "none" ? "No mind" : upper(state));
    // Without a mind there is no character either.
    this.#sealed.hidden = !p;
    const panel = p?.panel;
    if (!panel) return this.#bare(emptyHtml(p));
    this.el.dataset.mind = "shown";
    this.#offer(!!panel.desk);
    if (panel.desk) this.#desk.show(panel.desk, (tick) => whenIn(tick, panel.tick, this.#clock));
    const pages: Record<Exclude<Tab, "Machine">, Block[]> = {
      Now: nowBlocks({ ...p, panel }, this.#clock),
      Story: storyBlocks(panel, this.#clock),
      Knows: knowsBlocks(panel),
      Memory: memoryBlocks(panel, this.#clock),
      Cost: costBlocks(panel),
    };
    for (const [name, blocks] of Object.entries(pages)) put(this.#tabs.get(name as Tab)!.panel, blocks);
  }

  /** Only a sentence, with nothing to look closer at. */
  #bare(html: string): void {
    delete this.el.dataset.mind;
    put(this.#empty, [{ key: "empty", html }]);
  }

  #who(name: string, panel: Pick<MindPanel, "mood" | "feels"> | undefined, own = false): void {
    this.#parts.who = whoHtml(name, panel, own);
    this.#putHead();
  }

  #state(state: string, word: string, detail = ""): void {
    this.#parts.state = `<span class="state ${state}" title="${esc(detail)}">${word}</span>`;
    this.#putHead();
  }

  #putHead(): void {
    put(this.#head, [{ key: "who", html: this.#parts.who }, { key: "state", html: this.#parts.state }]);
  }
}
