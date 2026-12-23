import type { ClockRules, CreaturePanel, MindLayer, MindPanel, PanelDeed } from "@symbios/contracts";

/**
 * What the creature's mind shows of itself (ADR 0028), for reading only. The mind writes the
 * sentences, and this only lays them out. Its character is sealed, and the card says so.
 */

const CSS = `
.hud .mind{top:14px;right:14px;width:300px;max-height:calc(100% - 56px);overflow:auto;overscroll-behavior:contain;font-size:12.5px;scrollbar-width:thin;scrollbar-color:#a98553 transparent}
.hud.minding .tr{right:356px}
.hud .mind .now{font-size:16px;font-weight:700;font-style:italic;line-height:1.25;margin:8px 0 3px;color:#3a2a17}
.hud .mind .why{margin:0 0 6px;color:#5b4224}
.hud .mind .chip{display:inline-block;font:600 10px/1 system-ui,sans-serif;padding:3px 7px;border-radius:9px;color:#fff;vertical-align:1px;white-space:nowrap}
.hud .mind .rules{background:#75603f}.hud .mind .experience{background:#4d7340}.hud .mind .judgement{background:#33708a}
.hud .mind .small_thought{background:#6a549b}.hud .mind .deep_thought{background:#98436f}
.hud .mind .asks{margin:7px 0;padding:6px 9px;border-radius:5px;background:#fff7e0;border:1px solid #c9a46b}
.hud .mind h2{font-size:12.5px;margin:11px 0 3px;color:#4a2c12;font-weight:700}
.hud .mind ol,.hud .mind ul{list-style:none;margin:0;padding:0}
.hud .mind li{padding:3px 0;border-top:1px dotted rgba(107,68,38,.35);color:#4b3820}
.hud .mind li:first-child{border-top:0}
.hud .mind li small,.hud .mind .note{color:#6b5133;font-size:11px}
.hud .mind blockquote{margin:0;padding:5px 0 5px 9px;border-left:3px solid #c9a46b}
.hud .mind blockquote+blockquote{margin-top:6px}
.hud .mind summary{cursor:pointer;font-weight:700;color:#4a2c12;padding:5px 0;border-top:1px solid rgba(107,68,38,.35);margin-top:3px}
.hud .mind summary span{font-weight:400;color:#6b5133}
.hud .mind .row b{font-variant-numeric:tabular-nums;color:#3d2c19}
.hud .mind .sealed{margin-top:8px;padding-top:7px;border-top:1px solid rgba(107,68,38,.35);font-style:italic;color:#6b5133}
.hud .mind :focus-visible{outline:2px solid #33708a;outline-offset:1px}
@media(max-width:870px){.hud .mind{top:auto;bottom:130px;right:14px;width:min(300px,calc(100% - 60px));max-height:46vh}.hud.minding .tr{display:none!important}}
`;

const LAYER: Record<MindLayer, string> = {
  rules: "built-in rules",
  experience: "own experience",
  judgement: "quick judgement",
  small_thought: "small thought",
  deep_thought: "deep thought",
};

type Clock = Pick<ClockRules, "dayLengthMillis" | "startTimeOfDay" | "stepMillis">;

/** "day 2, 07:40" on the island's clock. */
export function islandTime(tick: number, clock: Clock): string {
  const days = (tick * clock.stepMillis) / clock.dayLengthMillis + clock.startTimeOfDay;
  const minutes = Math.floor((days % 1) * 1440);
  const two = (n: number) => String(n).padStart(2, "0");
  return `day ${Math.floor(days) + 1}, ${two(Math.floor(minutes / 60))}:${two(minutes % 60)}`;
}

/** Millionths of a dollar as a price. Small ones keep the digits that say something. */
export function dollars(micros: number): string {
  const value = micros / 1e6;
  if (micros === 0) return "$0";
  return value >= 0.1 ? `$${value.toFixed(2)}` : value < 0.0001 ? "under $0.0001" : `$${value.toFixed(4).replace(/0+$/, "")}`;
}

/** One word for the state of the mind, and its colour. */
export function mindState(p: CreaturePanel): [string, string] {
  if (p.presence === "away") return ["away", "#8a4a3a"];
  if (!p.panel) return ["waking", "#87651f"];
  if (p.panel.asking) return ["thinking", "#6a549b"];
  return p.panel.asleep ? ["asleep", "#4f6480"] : ["awake", "#47793a"];
}

const chip = (layer: MindLayer) => `<span class="chip ${layer}">${LAYER[layer]}</span>`;
const list = (items: string[], tag = "ul") => `<${tag}>${items.map((i) => `<li>${i}</li>`).join("")}</${tag}>`;
const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** The part of the card that changes by the second. */
export function nowHtml(p: CreaturePanel, clock: Clock): string {
  if (!p.panel) {
    return p.presence === "away"
      ? '<p class="why">No mind has come to it yet. Its body dozes until one does.</p>'
      : '<p class="why">Its mind has just come in.</p>';
  }
  const { doing, asking } = p.panel;
  let html = "";
  if (p.presence === "away") html += '<p class="why">Its mind is away, and its body dozes. This is what it showed last.</p>';
  if (doing) html += `<p class="now">It ${esc(doing.what)}</p><p class="why">${esc(doing.why)}</p>${chip(doing.layer)}`;
  else html += '<p class="now">It looks around</p>';
  if (asking) html += `<div class="asks">${chip(asking.layer)} <small>asked on ${islandTime(asking.tick, clock)}</small><br>${esc(asking.about)}</div>`;
  return html;
}

const deed = (d: PanelDeed) => `<span title="${esc(d.why)}">${esc(upper(d.what))}</span> <small>· ${esc(d.came ?? "")}</small>${d.layer === "rules" ? "" : `<br>${chip(d.layer)}`}`;

/** The same thing done again and again is told once, with how often. */
export function together(deeds: readonly PanelDeed[]): string[] {
  const out: { d: PanelDeed; n: number }[] = [];
  for (const d of deeds) {
    const last = out.at(-1);
    if (last && last.d.what === d.what && last.d.came === d.came && last.d.layer === d.layer) last.n++;
    else out.push({ d, n: 1 });
  }
  return out.slice(0, 5).map(({ d, n }) => deed(d) + (n > 1 ? ` <small>× ${n}</small>` : ""));
}

/** The lists that open and close: their title, how many there are, and what is in them. */
export function sections(p: MindPanel, clock: Clock): { id: string; title: string; count: string; html: string }[] {
  const none = (what: string) => `<p class="note">${what}</p>`;
  const skills = p.makes.filter((m) => m.canDo).length;
  const make = (m: MindPanel["makes"][number]) => `${esc(upper(m.makes))} <small>· ${esc(m.needs)}<br>worked ${m.worked} ×, failed ${m.failed} ×${m.canDo ? "" : " · still an idea"}</small>`;
  return [
    {
      id: "supposes", title: "It supposes", count: String(p.supposes.length),
      html: p.supposes.length ? list(p.supposes.map((g) => `${esc(g.text)} ${chip(g.layer)}`)) : none("Nothing that it has not tried."),
    },
    {
      id: "knows", title: "It knows", count: String(p.rules.length + (p.foods.length ? 1 : 0)),
      html: p.rules.length || p.foods.length
        ? list([...(p.foods.length ? [`Good to eat: ${p.foods.map(esc).join(", ")}.`] : []),
          ...p.rules.map((r) => `${esc(r.text)}${r.right === undefined ? "" : ` <small>· right ${r.right} ×, wrong ${r.wrong ?? 0} ×</small>`}`)])
        : none("Only its own body so far."),
    },
    {
      id: "makes", title: "It can make", count: String(skills),
      html: p.makes.length ? list([...p.makes].sort((a, b) => Number(b.canDo) - Number(a.canDo)).map(make)) : none("Nothing yet."),
    },
    {
      id: "remembers", title: "It remembers", count: String(p.remembers.length),
      html: p.remembers.length ? list(p.remembers.map((m) => `${esc(m.text)} <small>· ${islandTime(m.tick, clock)}</small>`)) : none("Nothing that mattered yet."),
    },
  ];
}

export function thoughtsHtml(p: MindPanel, clock: Clock): string {
  if (!p.thoughts.length) return "";
  return `<h2>Its last thoughts</h2>${p.thoughts.slice(0, 3).map((t) => `<blockquote>${esc(t.text)}<br>${chip(t.layer)} <small>about ${esc(t.about)} · ${islandTime(t.tick, clock)}</small></blockquote>`).join("")}`;
}

export function costHtml(p: MindPanel): string {
  const { spending, models } = p;
  if (!models.on) return `<h2>What its thoughts cost</h2><p class="note">Nothing. ${esc(models.why ?? "")}</p>`;
  if (!spending) return "";
  const kinds: Record<string, string> = { judgement: "quick judgements", small_thought: "small thoughts", deep_thought: "deep thoughts" };
  const row = (label: string, value: string) => `<div class="row"><span>${label}</span><b>${value}</b></div>`;
  return `<h2>What its thoughts cost</h2>${row("Today", dollars(spending.todayMicrodollars))}${row("This month", dollars(spending.settledMicrodollars + spending.reservedMicrodollars))}${
    spending.trial ? row(`Trial “${esc(spending.trial.name)}”`, `${dollars(spending.trial.chargedMicrodollars)} of ${dollars(spending.trial.limitMicrodollars)}`) : ""}${
    spending.byModel.map((m) => `<div class="row"><span>${m.requests} ${kinds[m.mode] ?? esc(m.mode)}</span><span>${dollars(m.chargedMicrodollars)}</span></div>`).join("")}`;
}

/** The card. It reads the panel once a second while it is open and the page is seen. */
export class MindCard {
  readonly #root: HTMLElement;
  readonly #card = document.createElement("section");
  readonly #read: () => Promise<CreaturePanel | undefined>;
  readonly #clock: Clock;
  readonly #parts = new Map<string, HTMLElement>();
  readonly #html = new Map<string, string>();
  #busy = false;

  constructor(root: HTMLElement, clock: Clock, read: () => Promise<CreaturePanel | undefined>) {
    this.#root = root;
    this.#clock = clock;
    this.#read = read;
    const style = document.createElement("style");
    style.textContent = CSS;
    document.head.append(style);
    this.#card.className = "card mind";
    this.#card.setAttribute("aria-label", "The creature's mind");
    for (const id of ["head", "now", "lately", "thoughts"]) this.#part(id, document.createElement("div"));
    for (const id of ["supposes", "knows", "makes", "remembers"]) {
      const box = document.createElement("details");
      box.open = id === "supposes";
      this.#part(`${id}-title`, document.createElement("summary"), box);
      this.#part(id, document.createElement("div"), box);
      this.#card.append(box);
    }
    this.#part("cost", document.createElement("div"));
    const sealed = document.createElement("div");
    sealed.className = "sealed";
    sealed.textContent = "Its character is sealed. You learn who it is by watching.";
    this.#card.append(sealed);
    root.append(this.#card);
    this.open = localStorage.getItem("symbios.mind") !== "closed" && !matchMedia("(max-width:870px)").matches;
    setInterval(() => void this.refresh(), 1000);
  }

  #part(id: string, el: HTMLElement, parent: HTMLElement = this.#card): void {
    this.#parts.set(id, el);
    parent.append(el);
  }

  /** Changes a part only when its text changed, so that a selection or a scroll survives. */
  #set(id: string, html: string): void {
    if (this.#html.get(id) === html) return;
    this.#html.set(id, html);
    this.#parts.get(id)!.innerHTML = html;
  }

  get open(): boolean {
    return !this.#card.hidden;
  }

  set open(v: boolean) {
    this.#card.hidden = !v;
    this.#card.style.display = v ? "" : "none";
    this.#root.classList.toggle("minding", v);
    if (v) void this.refresh();
  }

  toggle(): void {
    this.open = !this.open;
    localStorage.setItem("symbios.mind", this.open ? "open" : "closed");
  }

  async refresh(): Promise<void> {
    if (this.#busy || !this.open || document.hidden) return;
    this.#busy = true;
    try {
      this.show(await this.#read());
    } catch {
      this.#head("unreachable", "#8a4a3a");
    } finally {
      this.#busy = false;
    }
  }

  #head(word: string, color: string): void {
    this.#set("head", `<h1><span>Its mind</span><span class="badge" style="background:${color}">${word}</span></h1>`);
  }

  show(p: CreaturePanel | undefined): void {
    if (!p) {
      this.#head("none", "#75603f");
      this.#set("now", '<p class="why">A script moves this creature, so there is no mind to show.</p>');
      return;
    }
    this.#head(...mindState(p));
    this.#set("now", nowHtml(p, this.#clock));
    if (!p.panel) return;
    this.#set("lately", p.panel.lately.length ? `<h2>Just before</h2>${list(together(p.panel.lately), "ol")}` : "");
    this.#set("thoughts", thoughtsHtml(p.panel, this.#clock));
    for (const s of sections(p.panel, this.#clock)) {
      this.#set(`${s.id}-title`, `${s.title} <span>${s.count}</span>`);
      this.#set(s.id, s.html);
    }
    this.#set("cost", costHtml(p.panel));
  }
}

function esc(s: string): string {
  return s.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]!);
}
