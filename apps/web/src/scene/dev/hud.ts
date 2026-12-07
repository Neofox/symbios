import type { Entity, WorldEvent } from "@symbios/contracts";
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
.hud .bl{bottom:14px;left:14px;display:flex;gap:5px;flex-wrap:wrap;max-width:520px;padding:9px 12px}
.hud .br{bottom:14px;right:14px;width:252px;font:10.5px/1.45 ui-monospace,Menlo,monospace;color:#4a3720;opacity:.92}
.hud .tr{top:14px;right:14px;width:224px}
.hud h1{font-size:15px;font-weight:700;margin:0 0 6px;letter-spacing:.01em;display:flex;justify-content:space-between;align-items:center;color:#4a2c12;border-bottom:1px solid rgba(107,68,38,.35);padding-bottom:5px;font-variant:small-caps}
.hud .badge{font:700 9.5px/1 ui-rounded,system-ui,sans-serif;padding:3px 7px;border-radius:4px;color:#fff8e6;text-transform:uppercase;letter-spacing:.08em;box-shadow:inset 0 -1px 0 rgba(0,0,0,.25)}
.hud .row{display:flex;justify-content:space-between;color:#6b5133;font-size:11px}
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
  readonly #status: HTMLDivElement;
  readonly #creature: HTMLDivElement;
  readonly #metrics: HTMLDivElement;
  readonly #controls: HTMLDivElement;
  readonly #selected: HTMLDivElement;
  readonly #buttons: { el: HTMLButtonElement; active?: () => boolean }[] = [];

  constructor(parent: HTMLElement) {
    const style = document.createElement("style");
    style.textContent = CSS;
    document.head.append(style);
    this.root = document.createElement("div");
    this.root.className = "hud";
    this.#status = card("tl");
    this.#creature = document.createElement("div");
    this.#metrics = card("br");
    this.#controls = card("bl");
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

  addControl(el: HTMLElement): void {
    this.#controls.append(el);
  }

  addButtons(b: HudButtons): void {
    for (const [label, spec] of Object.entries(b)) {
      const el = document.createElement("button");
      el.textContent = label;
      el.onclick = () => {
        spec.onClick();
        this.refreshButtons();
      };
      this.#controls.append(el);
      this.#buttons.push(spec.active ? { el, active: spec.active } : { el });
    }
  }

  refreshButtons(): void {
    for (const b of this.#buttons) if (b.active) b.el.classList.toggle("on", b.active());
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
    streamName: string;
  }): void {
    const { info, creature: c } = args;
    const hh = Math.floor(args.timeOfDay * 24);
    const mm = Math.floor((args.timeOfDay * 24 - hh) * 60);
    const clock = `${String(hh).padStart(2, "0")}:${String(mm).padStart(2, "0")}`;
    const head = `<h1><span>Genesis Island · ${clock}</span><span class="badge" style="background:${PHASE_COLOR[info.phase] ?? "#777"}">${info.phase}</span></h1>
<div class="row"><span>tick ${args.tick}</span><span>rev ${info.revision ?? "–"}</span><span>seq ${info.eventCursor}</span></div>
<div class="row"><span>${esc(info.detail)}</span><span>${info.epoch ? info.epoch.slice(0, 9) + "…" : ""}</span></div>
<div class="row"><span>stream: ${esc(args.streamName)}</span><span>resyncs ${info.resyncCount}</span></div>`;
    let body = "";
    if (c) {
      const a = c.activity;
      const label = c.creature?.asleep ? "sleeping" : a ? `${a.kind.replace("_", " ")} · ${a.phase}` : "idle";
      body += `<div class="act">${esc(c.label ?? "the creature")} — ${label}</div>`;
      if (a) body += `<div class="bar"><i style="width:${Math.round(a.progress * 100)}%"></i></div>`;
      const n = c.creature?.needs;
      if (n) {
        body += `<div class="needs">${(["satiety", "hydration", "energy", "health"] as const)
          .map((k) => `<span>${k}</span><div class="bar"><i style="width:${Math.round(n[k] * 100)}%;background:${needColor(n[k])}"></i></div>`)
          .join("")}</div>`;
      }
      body += `<div class="row"><span>animation</span><span>${args.clip ?? "–"}</span></div>`;
    }
    const ev = args.events.slice(-4).reverse();
    if (ev.length) body += `<div class="ev">${ev.map((e) => `<div>#${e.seq} ${esc(describe(e))}</div>`).join("")}</div>`;
    if (args.warnings.length) body += `<div class="ev warn">${args.warnings.slice(-2).map((w) => `<div title="${esc(w)}">${esc(w)}</div>`).join("")}</div>`;
    this.#status.innerHTML = head;
    this.#creature.innerHTML = body;
    this.#status.append(this.#creature);
    const m = args.metrics;
    this.#metrics.innerHTML = `frame p50 ${m.intervalP50.toFixed(1)} · p95 ${m.intervalP95.toFixed(1)} · p99 ${m.intervalP99.toFixed(1)} ms<br>
cpu   p50 ${m.cpuP50.toFixed(2)} · p95 ${m.cpuP95.toFixed(2)} ms${m.gpuP50 !== undefined ? `<br>gpu   p50 ${m.gpuP50.toFixed(2)} · p95 ${m.gpuP95!.toFixed(2)} ms` : ""}<br>
${m.calls} calls · ${(m.triangles / 1000).toFixed(0)}k tris · dpr ${m.pixelRatio.toFixed(2)}<br>
${m.width}×${m.height}${m.heapMB !== undefined ? ` · heap ${m.heapMB.toFixed(0)} MB` : ""}<br>
<span title="${esc(m.renderer)}">${esc(m.renderer.slice(0, 44))}</span>`;
    const s = args.selected;
    if (s) {
      this.#selected.style.display = "";
      const parts = [`<h1><span>${esc(s.label ?? s.assetId)}</span></h1>`, `<div class="row"><span>${s.id}</span><span>${s.kind}</span></div>`, `<div class="row"><span>asset</span><span>${esc(s.assetId)}</span></div>`];
      if (s.growth) parts.push(`<div class="row"><span>growth</span><span>${s.growth.stage} ${Math.round(s.growth.progress * 100)}%</span></div>`);
      if (s.resource) parts.push(`<div class="row"><span>${esc(s.resource.resourceType)}</span><span>${s.resource.quantity}/${s.resource.maxQuantity}</span></div>`);
      if (s.inventory) parts.push(`<div class="row"><span>carrying</span><span>${s.inventory.items.map((i) => `${i.quantity} ${i.itemType.split(".").pop()}`).join(", ") || "nothing"}</span></div>`);
      if (s.affordances?.length) parts.push(`<div class="row"><span>affords</span><span>${s.affordances.join(", ")}</span></div>`);
      this.#selected.innerHTML = parts.join("");
    } else this.#selected.style.display = "none";
  }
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

function describe(e: WorldEvent): string {
  const p = e.payload;
  switch (p.type) {
    case "action_status_changed":
      return `${p.kind.replace("_", " ")} ${p.status}`;
    case "inventory_changed":
      return `${p.delta > 0 ? "+" : ""}${p.delta} ${p.itemType.split(".").pop()} (now ${p.quantityAfter})`;
    case "resource_changed":
      return `${p.resourceType.split(".").pop()} ${p.delta > 0 ? "+" : ""}${p.delta} → ${p.quantityAfter}`;
    case "growth_stage_changed":
      return `growth ${p.from} → ${p.to}`;
    case "need_band_changed":
      return `${p.need} ${p.band}`;
    default:
      return p.type.replaceAll("_", " ");
  }
}
