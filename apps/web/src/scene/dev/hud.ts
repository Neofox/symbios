import type { AnimalMode, Entity, Environment, LabExperiment, LabFrame, ObjectRule, StationRule, WaterBody, WorkshopRules, WorldEvent } from "@symbios/contracts";
import { stationVariant } from "../render/entities.ts";
import { fieldReadings, readings } from "./readings.ts";
import type { ConnectionInfo } from "../stream/driver.ts";
import type { MetricsSnapshot } from "../render/metrics.ts";

/**
 * Small live activity HUD for the 0B slice (architecture §5). The real panels
 * (World, Mind, Journal, Timeline…) are Wave 1E; this stays deliberately small
 * and only shows what the stream says.
 */

// Original Symbios skin in a warm handcrafted spirit (timber frames, parchment,
// iron studs), drawn with CSS only: no game UI art is copied or referenced.
const CSS = `
.hud{position:fixed;inset:0;pointer-events:none;font:12px/1.4 "Iowan Old Style","Palatino Linotype",Palatino,Georgia,serif;color:#3a2a17}
.hud .card{pointer-events:auto;position:absolute;padding:11px 14px 10px;border-radius:7px;
  background:radial-gradient(120% 90% at 30% 0%,#fbf1d6 0%,#f1e0b8 62%,#e6cf9e 100%);
  border:3px solid #6b4426;box-shadow:inset 0 0 0 1px #c9a46b,inset 0 0 18px rgba(120,80,30,.22),0 0 0 2px #3d2512,0 6px 18px rgba(30,18,6,.35)}
.hud .card::before,.hud .card::after{content:"";position:absolute;top:4px;width:6px;height:6px;border-radius:50%;background:radial-gradient(circle at 35% 35%,#b9b3a7,#4a4540 70%)}
.hud .card::before{left:4px}.hud .card::after{right:4px}
.hud .tl{top:14px;left:14px;width:236px}
.hud .bl{bottom:max(14px,env(safe-area-inset-bottom));left:14px;display:flex;gap:6px;flex-wrap:wrap;align-items:center;max-width:min(520px,100vw - 60px);padding:9px 12px}
.hud .tools{position:absolute;bottom:calc(100% + 9px);left:-3px;min-width:calc(100% - 28px);width:max-content;max-width:min(480px,100vw - 64px);display:flex;gap:6px;flex-wrap:wrap;align-items:center}
.hud .tools[hidden],.hud .br[hidden]{display:none}
.hud .weather{display:grid;grid-template-columns:1fr 1fr;gap:5px 14px;border-top:1px solid #bba476;margin-top:7px;padding-top:7px}
.hud .weather div{display:flex;justify-content:space-between;align-items:baseline;color:#705330;gap:4px}
.hud .weather b{font:600 12px/1.5 system-ui,sans-serif;font-variant-numeric:tabular-nums;color:#3d2c19}
.hud .water{grid-column:1/-1}
.hud .tl{font-variant-numeric:tabular-nums;max-height:calc(100% - 144px);overflow:auto}
.hud .weather-head{margin-top:7px;text-transform:capitalize;font-weight:bold}
.hud .weather-head span:last-child{float:right}
.hud button:disabled{opacity:.55;cursor:default}
.hud .br{bottom:14px;right:14px;width:252px;font:10.5px/1.45 ui-monospace,Menlo,monospace;color:#4a3720;opacity:.92}
.hud .tr{top:14px;right:14px;width:224px}
.hud h1{font-size:15px;font-weight:700;margin:0 0 6px;letter-spacing:.01em;display:flex;justify-content:space-between;align-items:center;color:#4a2c12;border-bottom:1px solid rgba(107,68,38,.35);padding-bottom:5px;font-variant:small-caps}
.hud .badge{font:700 9.5px/1 ui-rounded,system-ui,sans-serif;padding:3px 7px;border-radius:4px;color:#fff8e6;text-transform:uppercase;letter-spacing:.08em;box-shadow:inset 0 -1px 0 rgba(0,0,0,.25)}
.hud .row{display:flex;gap:6px;justify-content:space-between;color:#6b5133;font-size:11px}
.hud .act{font-size:14px;font-weight:700;margin:7px 0 4px;color:#3a2a17;font-style:italic}
.hud .bar{height:7px;border-radius:2px;background:#d9c08e;box-shadow:inset 0 1px 2px rgba(60,35,10,.45);overflow:hidden;margin:2px 0 5px;border:1px solid rgba(107,68,38,.45)}
.hud .bar>i{display:block;height:100%;background:#c8792e;background-image:repeating-linear-gradient(90deg,rgba(255,255,255,.0) 0 9px,rgba(60,30,0,.18) 9px 10px)}
.hud .needs{display:grid;grid-template-columns:62px 1fr;gap:1px 8px;align-items:center;font-size:11.5px;color:#5b4224}
.hud .ev{font-size:11px;color:#5b4224;margin-top:6px;border-top:1px dashed rgba(107,68,38,.4);padding-top:5px}
.hud .ev div{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.hud button,.hud select{font:600 11px/1.2 "Iowan Old Style",Palatino,Georgia,serif;border:1px solid #3d2512;border-radius:4px;padding:4px 9px;cursor:pointer;color:#fbefd2;
  background:linear-gradient(#8a5a33,#6b4426);box-shadow:inset 0 1px 0 rgba(255,220,170,.35),0 1px 0 rgba(0,0,0,.3);text-shadow:0 1px 0 rgba(0,0,0,.35)}
.hud button:hover{background:linear-gradient(#9a6a3e,#7a4f2d)}
.hud button.on{background:linear-gradient(#e2a046,#b8742a);color:#fffaf0;border-color:#6b4426}
.hud select{color:#3a2a17;background:#f6e7c4;text-shadow:none}
.hud .warn{color:#9b3420}
.hud.hidden .card{display:none}
@media(max-width:870px){.hud .br{display:none}.hud .tr{top:auto;bottom:130px}}
@media(max-width:740px){
  .hud:not(.expanded) .needs{grid-template-columns:46px 1fr 52px 1fr;gap:1px 5px;font-size:10.5px}
  .hud:not(.expanded) .animation,.hud:not(.expanded) .ev:not(.warn),
  .hud:not(.expanded) .act ~ .weather .secondary{display:none}
  .hud:not(.expanded) .weather{gap:2px 14px;margin-top:5px;padding-top:5px}
  .hud:not(.expanded) .weather-head{margin-top:4px}
}
.hud.lab .tl{width:230px;padding:12px 15px;background:#fbf6e9f5;border:1px solid #bba98a;box-shadow:0 2px 12px #201c1830;color:#342d22}
.hud.lab .tl::before,.hud.lab .tl::after{display:none}
.hud.lab .tl h1{font:600 18px/1.3 Georgia,serif;letter-spacing:0;text-transform:capitalize;font-variant:normal}
.hud.lab .tl .row,.hud.lab dl{font:12px/1.35 system-ui,sans-serif}
.hud.lab .site{margin:12px 0 3px;font-weight:bold;font-size:15px;text-transform:capitalize}
.hud.lab .bed{color:#615a4e;font:12px/1.5 ui-monospace,monospace}
.hud.lab dl{display:grid;grid-template-columns:auto 1fr;column-gap:6px;row-gap:3px;margin:7px 0 2px}
.hud.lab dt{color:#635b50}.hud.lab dd{margin:0;text-align:right;font-variant-numeric:tabular-nums;font-weight:550}
.hud.lab .plant{border-top:1px solid #cdbfa6;margin-top:9px;padding-top:7px}
.hud.lab .plant strong{font:600 13px/1.25 system-ui,sans-serif}.hud.lab .plant .cond{float:right;color:#386341}
.hud.lab .hint{color:#615a4e;font:11px/1.4 system-ui,sans-serif;margin-top:8px}
.hud.lab .bl{background:#fbf6e9f5;border:1px solid #bba98a;box-shadow:0 2px 12px #201c1830}
.hud.lab .bl::before,.hud.lab .bl::after{display:none}
.hud.lab input{width:80px;border:1px solid #897c65;border-radius:4px;padding:4px;font:12px system-ui,sans-serif}
.hud.lab form{display:inline-flex;gap:4px}
@media(max-width:640px){
 .hud.lab .tl{width:calc(100% - 48px);max-height:28vh;top:8px;left:8px;padding:8px 14px}
 .hud.lab .tl h1{font-size:15px;margin-bottom:3px}
 .hud.lab .tl .site{display:inline-block;margin:4px 8px 1px 0;font-size:13px}
 .hud.lab .bed{display:inline}.hud.lab .plant .bed{display:block}
 .hud.lab dl{grid-template-columns:auto 1fr auto 1fr;font-size:11px;column-gap:6px;row-gap:1px}
 .hud.lab .plant{margin-top:4px;padding-top:3px}
 .hud.lab .bl{left:8px;bottom:8px;gap:4px;padding:6px}
}
.hud.lab .ecology{right:14px;top:14px;background:#fbf6e9f5;border:1px solid #bba98a;box-shadow:0 2px 12px #201c1830;width:278px;max-height:calc(100% - 74px);overflow:auto;font:12px/1.35 system-ui,sans-serif}
.hud.lab .ecology::before,.hud.lab .ecology::after{display:none}
.hud.lab .ecology summary{font:600 17px/1.4 Georgia,serif;cursor:pointer}
.hud.lab .ecology details summary{font:12px/1.4 system-ui,sans-serif;color:#615a4e}
.hud.lab .ecology select{margin:8px 6px 2px 0;text-transform:capitalize;max-width:46%;font:12px system-ui,sans-serif}
.hud.lab .ecology .row{font:12px/1.5 system-ui,sans-serif;margin-top:6px}
.hud.lab .ecology svg{display:block;width:100%;height:46px;background:#ede8d8;color:#236351;cursor:crosshair}
.hud.lab .ecology input{width:100%;accent-color:#236351;margin:5px 0 -5px;padding:0}
.hud.lab table{width:100%;text-align:right;border-collapse:collapse;font-variant-numeric:tabular-nums;margin:8px 0}
.hud.lab th,.hud.lab td{border-bottom:1px solid #e3d9c6;padding:3px 0}
.hud.lab tr>:first-child{text-align:left;text-transform:capitalize}
.hud.lab .tl summary{cursor:pointer;font:600 12px/1.6 system-ui,sans-serif;margin-top:6px}
.hud.lab .trace{font:11px/1.45 system-ui,sans-serif;margin:8px 0;color:#615a4e}
.hud.lab .trace b{color:#386341}
.hud.lab .trace div+div{margin-top:4px}
@media(max-width:760px){
 .hud.lab .ecology{right:8px;top:auto;bottom:134px;max-height:50vh;width:calc(100% - 46px);padding:7px 14px}
 .hud.lab .ecology:not([open]){width:auto}
 .hud.lab .ecology summary{font-size:15px}
 .hud.lab .ecology svg{height:32px}
}
@media(pointer:coarse){.hud select,.hud button{min-height:36px}}
@media(max-height:520px){.hud .tl{max-height:calc(100% - 120px)}.hud .br{display:none}}
`;

const PHASE_COLOR: Record<string, string> = {
  live: "#5a9a4a",
  connecting: "#b8952e",
  resyncing: "#c0762c",
  stale: "#9a7a4a",
  disconnected: "#8a4a3a",
  fatal: "#a2432c",
};

export interface HudButtons {
  [label: string]: { onClick(): void; active?(): boolean };
}

export class Hud {
  readonly root: HTMLDivElement;
  #head = "";
  #body = "";
  readonly #status: HTMLDivElement;
  readonly #creature: HTMLDivElement;
  readonly #metrics: HTMLDivElement;
  readonly #controls: HTMLDivElement;
  readonly #tools: HTMLDivElement;
  readonly #selected: HTMLDivElement;
  readonly #buttons: { el: HTMLButtonElement; active?: () => boolean }[] = [];

  constructor(parent: HTMLElement, lab = false) {
    const style = document.createElement("style");
    style.textContent = CSS;
    document.head.append(style);
    this.root = document.createElement("div");
    this.root.className = lab ? "hud lab" : "hud";
    this.#status = card("tl");
    this.#creature = document.createElement("div");
    this.#metrics = card("br");
    this.#controls = card("bl");
    this.#tools = card("tools");
    this.#tools.hidden = true;
    this.#metrics.hidden = true;
    this.#controls.append(this.#tools);
    this.#selected = card("tr");
    this.#selected.style.display = "none";
    this.#status.append(this.#creature);
    this.root.append(this.#status, this.#metrics, this.#controls, this.#selected);
    parent.append(this.root);
  }

  set visible(v: boolean) {
    this.root.classList.toggle("hidden", !v);
  }

  get visible(): boolean {
    return !this.root.classList.contains("hidden");
  }

  addControl(el: HTMLElement, tools = false): void {
    (tools ? this.#tools : this.#controls).append(el);
  }

  toggleTools(): void {
    this.#tools.hidden = !this.#tools.hidden;
    this.#metrics.hidden = this.#tools.hidden;
    this.root.classList.toggle("expanded", this.toolsOpen);
  }

  get toolsOpen(): boolean { return !this.#tools.hidden; }

  addButtons(b: HudButtons, tools = false): void {
    for (const [label, spec] of Object.entries(b)) {
      const el = document.createElement("button");
      el.textContent = label;
      el.onclick = () => {
        spec.onClick();
        this.refreshButtons();
      };
      this.addControl(el, tools);
      this.#buttons.push(spec.active ? { el, active: spec.active } : { el });
    }
  }

  refreshButtons(): void {
    for (const b of this.#buttons) if (b.active) {
      const on = b.active();
      b.el.classList.toggle("on", on);
      b.el.setAttribute("aria-pressed", String(on));
    }
  }

  update(args: {
    info: ConnectionInfo;
    tick: number;
    timeOfDay: number;
    creature: Entity | undefined;
    events: readonly WorldEvent[];
    metrics: MetricsSnapshot;
    clip: string | undefined;
    warnings: string[];
    selected: Entity | undefined;
    workshop: WorkshopRules;
    streamName: string;
    labState: "running" | "paused" | "stopped" | undefined;
    experiment?: LabExperiment;
    sample?: LabFrame;
    founders?: ReadonlySet<string>;
    plantStock?(id:string): string | undefined;
    plantLabel?(id: string): string | undefined;
    calendar: string | undefined;
    environment: Environment | undefined;
    water: readonly WaterBody[] | undefined;
  }): void {
    const { info, creature: c } = args;
    const hh = Math.floor(args.timeOfDay * 24);
    const mm = Math.floor((args.timeOfDay * 24 - hh) * 60);
    const clock = `${String(hh).padStart(2, "0")}:${String(mm).padStart(2, "0")}`;
    const badge = info.phase === "live" ? args.labState ?? (args.streamName === "live" ? "live" : "replay") : info.phase;
    const color = badge === "paused" ? "#956020" : badge === "stopped" ? "#943523" : PHASE_COLOR[info.phase];
    let head = `<h1><span>${args.labState ? "World Lab" : "Genesis Island"} · ${clock}</span><span class="badge" style="background:${color}">${badge}</span></h1>
<div class="row"><span>${esc(args.calendar ?? args.streamName)}</span><span>Tick ${args.tick.toLocaleString("en-US")}</span></div>`;
    let body = "";
    if (args.experiment) {
      const { caseId, arm } = args.experiment;
      head = `<h1><span>${esc(caseId.replaceAll("_", " "))}</span><span class="badge" style="background:${color}">${badge}</span></h1>
<div class="row"><span>${arm === "single" ? "World Lab" : esc(arm)}</span><span>Tick ${args.tick.toLocaleString("en-US")}</span></div>`;
      if (args.sample) {
        const r = fieldReadings(args.sample, args.founders);
        body = `<div class="site">${esc(r.material ?? r.status ?? "")}${r.region ? " · " + esc(r.region) : ""}</div>
<div class="bed">Block ${esc(r.location)}</div>`;
        if (!r.status && args.sample.vegetation && !r.plants.length) body += '<div class="plant"><strong>Empty bed</strong></div>';
        for (const p of r.plants) {
          const stock = args.plantStock?.(p.id);
          body += `<div class="plant"><strong>${esc(args.plantLabel?.(p.id) ?? p.name)} · ${esc(p.stage)}<span class="cond" title="Condition">${esc(p.condition)}</span></strong>
<div class="bed">${esc(p.id)} · ${esc(p.age)}</div>
${stock ? `<div class="bed">${esc(stock)}</div>` : ""}
${p.pending ? fieldList([["Biomass", p.mass]]) + '<div class="hint">Awaiting first root sample</div>' :
fieldList([["Strongest limit", p.limit],["Biomass",p.mass],["Light · before → after",p.light], ["Water grant / need", p.water], ["N grant / need", p.nutrients],["Rival demand",p.rivals]])}</div>`;
        }
        if (args.sample.vegetation && !r.status) {
          const wasOpen = this.#creature.querySelector("details")?.open ?? !matchMedia("(max-width:640px)").matches;
          body += fieldList(r.fields.slice(0,2)) +
            `<details ${wasOpen ? "open" : ""}><summary>Soil and weather</summary>${fieldList(r.fields.slice(2))}</details>`;
        } else body += fieldList(r.fields);
        if (args.sample.lineage?.length) {
          const entry = args.sample.lineage.at(-1)!;
          const source = entry.source;
          const bed = source.support;
          body += `<div class="trace"><b>Seed lineage · ${esc(entry.transition)}</b>
<div>Lot ${source.cohortTick} · ordinal ${source.ordinal} · (${bed.x}, ${bed.y}, ${bed.z})</div>
<div>${esc([entry.parentId,entry.ownerId].filter(Boolean).join(" → "))}</div>
<div>${args.sample.lineage.map(e=>esc(e.transition)).join(" → ")}</div></div>`;
        }
        body += '<div class="hint">Select ground or a plant to inspect its bed.</div>';
      } else body = '<div class="hint">Waiting for matching field readings.</div>';
    } else if (c) {
      const a = c.activity;
      const label = c.creature?.dozingSince !== undefined ? "dozing, its mind is away" : c.creature?.asleep ? "sleeping" : a ? `${a.kind.replace("_", " ")} · ${a.phase}` : "idle";
      body += `<div class="act">${esc(c.label ?? "the creature")} — ${label}</div>`;
      if (a) body += `<div class="bar"><i style="width:${Math.round(a.progress * 100)}%"></i></div>`;
      if (c.creature?.heldItem) body += `<div class="row"><span>Holding</span><span>${esc(itemLabel(c.creature.heldItem))}</span></div>`;
      const n = c.creature?.needs;
      if (n) {
        body += `<div class="needs">${(["satiety", "hydration", "energy", "health"] as const)
          .map((k) => `<span>${k}</span><div class="bar"><i style="width:${Math.round(n[k] * 100)}%;background:${needColor(n[k])}"></i></div>`)
          .join("")}</div>`;
      }
      body += `<div class="row animation"><span>animation</span><span>${args.clip ?? "–"}</span></div>`;
    }
    const r = args.experiment ? undefined : readings(args.environment, args.water);
    if (r?.region) {
      const field = (label: string, value?: string, style = "") => value === undefined ? "" :
        `<div class="${style}"><span>${label}</span><b>${esc(value)}</b></div>`;
      body += `<div class="weather-head"><span>${esc(r.region)}</span><span>${esc(r.condition ?? "")}</span></div>
<div class="weather">${field("Air", r.temp)}${field(r.precipitation, r.rain)}${field("Cloud", r.cloud, "secondary")}${field("Light", r.light, "secondary")}${field("Wind", r.wind, "secondary")}${field("Humidity", r.humidity, "secondary")}</div>
<div class="weather">${field("Pond", r.pond, "water")}${field("Lake", r.lake, "water")}${field("Breach pool", r.breach, "water")}</div>`;
    }
    const ev = args.events.filter(({ payload }) => payload.type !== "blocks_changed" || payload.cause !== "flow").slice(-2).reverse();
    if (!args.experiment && ev.length) body += `<div class="ev">${ev.map((e) => `<div>#${e.seq} ${esc(describe(e))}</div>`).join("")}</div>`;
    if (args.warnings.length) body += `<div class="ev warn">${args.warnings.slice(-2).map((w) => `<div title="${esc(w)}">${esc(w)}</div>`).join("")}</div>`;
    if (head !== this.#head || body !== this.#body) {
      const scroll = this.#status.scrollTop;
      this.#head = head;
      this.#body = body;
      this.#status.innerHTML = head;
      this.#creature.innerHTML = body;
      this.#status.append(this.#creature);
      this.#status.scrollTop = scroll;
    }
    const m = args.metrics;
    this.#metrics.innerHTML = `rev ${info.revision ?? "–"} · seq ${info.eventCursor} · resyncs ${info.resyncCount}<br>
${esc(info.detail)}<br>
frame p50 ${m.intervalP50.toFixed(1)} · p95 ${m.intervalP95.toFixed(1)} · p99 ${m.intervalP99.toFixed(1)} ms<br>
cpu   p50 ${m.cpuP50.toFixed(2)} · p95 ${m.cpuP95.toFixed(2)} ms${m.gpuP50 !== undefined ? `<br>gpu   p50 ${m.gpuP50.toFixed(2)} · p95 ${m.gpuP95!.toFixed(2)} ms` : ""}<br>
${m.calls} calls · ${(m.triangles / 1000).toFixed(0)}k tris · dpr ${m.pixelRatio.toFixed(2)}<br>
${m.width}×${m.height}${m.heapMB !== undefined ? ` · heap ${m.heapMB.toFixed(0)} MB` : ""}<br>
<span title="${esc(m.renderer)}">${esc(m.renderer.slice(0, 44))}</span>`;
    const s = args.selected;
    if (s) {
      this.#selected.style.display = "";
      const title = s.animal ? itemLabel(s.animal.species) : s.label ?? (s.placedItemType ? itemLabel(s.placedItemType) : s.assetId);
      const parts = [`<h1><span>${esc(title)}</span></h1>`, `<div class="row"><span>${s.id}</span><span>${s.kind}</span></div>`, `<div class="row"><span>asset</span><span>${esc(s.assetId)}</span></div>`];
      if (s.animal) parts.push(`<div class="act">${DOING[s.animal.mode]}</div>`);
      if (s.placedItemType && s.construction?.state === "complete") {
        const isPlaced = (rule: ObjectRule | StationRule) => rule.itemType === s.placedItemType && rule.assetId === s.assetId;
        const station = args.workshop.stations.find(isPlaced);
        if (station?.mode === "processing") {
          const status = { idle: "Idle", working: "Working", ready: "Ready to collect" }[stationVariant(s)];
          parts.push(`<div class="act">Batch · ${status}</div>`);
        }
        const object = args.workshop.objects.find(isPlaced);
        if (object?.lightPermille && object.lightRadiusMm) parts.push(`<div class="row"><span>Work light</span><span>${object.lightPermille}‰ · ${object.lightRadiusMm / 1000} m</span></div>`);
        if (object?.transmissionPermille) parts.push(`<div class="row"><span>Daylight transmission</span><span>${object.transmissionPermille / 10}%</span></div>`);
      }
      if (s.growth) parts.push(`<div class="row"><span>growth</span><span>${s.growth.stage} ${Math.round(s.growth.progress * 100)}%</span></div>`);
      if (s.resource) parts.push(`<div class="row"><span>${esc(itemLabel(s.resource.resourceType))}</span><span>${s.resource.quantity}/${s.resource.maxQuantity}</span></div>`);
      if (s.inventory) parts.push(`<div class="row"><span>carrying</span><span>${s.inventory.items.map((i) => `${i.quantity} ${i.itemType.split(".").pop()}`).join(", ") || "nothing"}</span></div>`);
      if (s.affordances?.length) parts.push(`<div class="row"><span>affords</span><span>${s.affordances.join(", ")}</span></div>`);
      this.#selected.innerHTML = parts.join("");
    } else this.#selected.style.display = "none";
  }
}

/** What an animal is doing, in words. */
const DOING: Record<AnimalMode, string> = {
  graze: "Grazing", walk: "Wandering", rest: "Resting", sleep: "Asleep", watch: "Watching the creature", flee: "Running away",
};

function fieldList(rows: [string, string][]): string {
  if (!rows.length) return "";
  return "<dl>" + rows.map(([k,v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join("") + "</dl>";
}

function card(pos: string): HTMLDivElement {
  const d = document.createElement("div");
  d.className = `card ${pos}`;
  return d;
}

function needColor(v: number): string {
  return v < 0.25 ? "#c0503a" : v < 0.5 ? "#d0a03c" : "#6aa04a";
}

function esc(s: string): string {
  return s.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]!);
}

function itemLabel(slug: string): string {
  const name = slug.split(".").at(-1)!.replaceAll("_", " ");
  return name.charAt(0).toUpperCase() + name.slice(1);
}

function describe(e: WorldEvent): string {
  const p = e.payload;
  switch (p.type) {
    case "blocks_changed":
      return p.cause === "flow" ? "Water changed" : p.cause.replaceAll("_", " ");
    case "action_status_changed":
      return `${p.kind.replace("_", " ")} ${p.status}`;
    case "station_job_changed":
      return `Batch ${p.transition} · ${p.stationEntityId}`;
    case "inventory_changed":
      return `${p.delta > 0 ? "+" : ""}${p.delta} ${p.itemType.split(".").pop()} (now ${p.quantityAfter})`;
    case "resource_changed":
      return `${p.resourceType.split(".").pop()} ${p.delta > 0 ? "+" : ""}${p.delta} → ${p.quantityAfter}`;
    case "growth_stage_changed":
      return `growth ${p.from} → ${p.to}`;
    case "need_band_changed":
      return `${p.need} ${p.band}`;
    case "mind_presence_changed":
      return p.presence === "connected" ? "its mind is here" : "its mind left";
    case "doze_changed":
      return p.dozing ? "dozed off" : "woke up";
    default:
      return p.type.replaceAll("_", " ");
  }
}
