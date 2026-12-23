import { LabLayerValues, WeatherRegionValues, type BlockPos, type LabFrame, type LabLayer, type LabRunInfo,
  type LabSite, type LabStart, type WeatherRegion } from "@symbios/contracts";
import { labSession } from "../stream/lab.ts";
import { loadLabStart, sameSupport } from "../stream/field-session.ts";
import { LAYER_LEGENDS, MISSING_LAYER_COLORS, sampleView } from "../render/field-overlay.ts";
import type { IslandScene } from "../render/island-scene.ts";
import {
  comparisonDelta, EventMarks, groups, HistoryWindow, measure, supportOf, traceSegments,
  type Group, type Metric, type Reading, type Selection,
} from "./lab-comparison.ts";
import { comparisonStyle } from "./comparison-style.ts";

type Session = ReturnType<typeof labSession> & { start: LabStart };

const number = new Intl.NumberFormat("en-US", { maximumFractionDigits: 3 }).format;
const decimal = new Intl.NumberFormat("en-US", { minimumFractionDigits: 1, maximumFractionDigits: 2 }).format;
const nameOf = (s: string) => s.replace(/^flora\./, "").replaceAll("_", " ");
const coords = (b: BlockPos) => [b.x, b.y, b.z].join(", ");
const side = (i: number) => i === 0 ? "A" : "B";

function node<K extends keyof HTMLElementTagNameMap>(tag: K, className = "", text = "") {
  const el = document.createElement(tag);
  el.className = className;
  el.textContent = text;
  return el;
}

function select(label: string) {
  const el = node("select");
  el.setAttribute("aria-label", label);
  return el;
}

function button(label: string, click: () => void) {
  const el = node("button", "", label);
  el.type = "button";
  el.onclick = click;
  return el;
}

function mapControls(root: HTMLElement, scene: IslandScene, start: LabStart, saved: Record<string, unknown>) {
  const map = node("div", "card lab-map");
  const picker = select("Map layer");
  const mode = select("Surface mode");
  const height = node("input");
  const scale = node("div", "lab-scale");
  const status = node("div", "lab-note");
  const legend = node("div", "lab-legend");
  picker.add(new Option("Natural view", ""));
  for (const key of LabLayerValues) picker.add(new Option(LAYER_LEGENDS[key].label, key));
  mode.add(new Option("Top surface", "top"));
  mode.add(new Option("Exact Y", "slice"));
  height.type = "number";
  height.min = "0";
  height.max = String(start.blocks.volume.size.y - 1);
  height.value = String(start.defaultSupport.y);
  if (typeof saved.layer === "string" && LabLayerValues.some(k => k === saved.layer)) picker.value = saved.layer;
  if (saved.mode === "slice") mode.value = "slice";
  if (typeof saved.height === "number" && Number.isInteger(saved.height) &&
      saved.height >= 0 && saved.height < start.blocks.volume.size.y) height.valueAsNumber = saved.height;
  height.setAttribute("aria-label", "Support height");
  for (const [key, title] of [["noSoil", "No soil"], ["unknown", "Unknown"], ["outside", "Outside"]] as const) {
    const box = node("i");
    box.style.background = MISSING_LAYER_COLORS[key];
    legend.append(box, title);
  }
  function apply() {
    const key = picker.value as LabLayer | "";
    const slice = mode.value === "slice";
    mode.hidden = !key;
    height.hidden = !key || !slice;
    status.hidden = scale.hidden = legend.hidden = !key;
    if (slice && (!height.value || !height.validity.valid)) {
      height.value = String(scene.fieldFrame ? supportOf(scene.fieldFrame).y : start.defaultSupport.y);
    }
    scene.setLabLayer(key || undefined, slice ? height.valueAsNumber : undefined);
    status.textContent = "";
    if (!key) return;
    const ramp = node("i");
    const spec = LAYER_LEGENDS[key];
    ramp.style.background = spec.gradient;
    scale.replaceChildren(spec.min, ramp, spec.max);
  }
  mode.onchange = () => {
    if (scene.fieldFrame) height.value = String(supportOf(scene.fieldFrame).y);
    apply();
  };
  height.onkeydown = event => { if (event.key === "Enter") apply(); };
  picker.onchange = height.onchange = apply;
  map.append(picker, mode, height, scale, legend, status);
  root.append(map);
  apply();
  return {
    preferences: () => ({ layer: picker.value, mode: mode.value, height: height.valueAsNumber }),
    refresh() {
      if (status.textContent !== scene.labLayerStatus) status.textContent = scene.labLayerStatus;
    },
  };
}

/** Both sides have their own verified Go snapshot and block mirror. Only
 * the selected one owns the WebGL scene and drives the shared clock. */
class Recording {
  readonly info: LabRunInfo;
  readonly history: HistoryWindow;
  readonly marks = new EventMarks();
  session?: Session;
  failed = "";
  pending: { tick: number } | undefined;

  constructor(info: LabRunInfo) {
    this.info = info;
    this.history = new HistoryWindow(info);
  }

  attach(session: Session) {
    this.session = session;
    session.driver.addListener({
      event: event => this.marks.event(event),
      eventBaseline: cursor => this.marks.eventBaseline(cursor),
    });
  }

  get frame() {
    if (!this.session) return;
    const { transport, sync, driver } = this.session;
    const f = transport.frame;
    if (f && !transport.error && sync.status.state === "live" && driver.info.phase === "live" &&
        f.epoch === sync.status.epoch && f.epoch === driver.store.epoch && f.tick === driver.store.tick &&
        f.eventCursor === sync.status.eventCursor && f.eventCursor === driver.info.eventCursor) return f;
  }

  follow(now: number, tick: number, bed: BlockPos) {
    if (!this.session) return;
    const { driver, transport, sync } = this.session;
    for (const message of transport.pump(now)) driver.receive(message, now);
    const state = sync.status.state;
    if (driver.info.phase === "fatal" || state === "fatal" || state === "stale" || state === "resyncing")
      transport.stop(driver.info.phase === "fatal" ? driver.info.detail : sync.status.detail);
    if (transport.error || tick > transport.end) return;
    if (!sameSupport(transport.resumeState().support, bed)) transport.probe(bed);
    if (!transport.busy && transport.destination !== tick && (transport.destination !== undefined || transport.requestedTick !== tick))
      transport.seek(tick);
    transport.advance(now, state === "live" && !document.hidden);
  }

  load(tick: number, refresh: () => void) {
    if (this.failed || this.pending?.tick === tick) return;
    if (!this.pending && this.history.contains(tick)) return;
    const request = this.pending = { tick };
    refresh();
    void this.history.seek(tick).catch((e: Error) => {
      if (e.name !== "AbortError" && this.pending === request) this.failed = e.message;
    }).finally(() => {
      if (this.pending !== request) return;
      this.pending = undefined;
      refresh();
    });
  }
}

function printCell(cell: HTMLElement, key: string, value: number | undefined, unit: string, pending: boolean) {
  cell.dataset.value = key;
  if (value === undefined || pending) {
    cell.textContent = pending ? "…" : "—";
    delete cell.dataset.raw;
    return;
  }
  cell.dataset.raw = String(value);
  const display = unit === "%" || unit === "pp" ? decimal(value) : number(value);
  cell.textContent = (key === "delta" && value > 0 ? "+" : "") + display;
  if (unit) cell.append(node("small", "", (unit === "%" || unit === "‰" ? "" : " ") + unit));
}

function drawPlot(plot: HTMLElement, lines: (Reading | undefined)[][], ticks: number[], seek: (tick: number) => void) {
  const points = lines.flat().filter(p => p !== undefined);
  if (!points.length || !ticks.length) {
    plot.textContent = "No recorded readings for this selection";
    return () => {};
  }
  const first = ticks[0]!, last = ticks.at(-1)!;
  const low = Math.min(...points.map(p => p.value), 0), high = Math.max(...points.map(p => p.value), 0);
  const x = (tick: number) => 5 + 990 * (tick - first) / (last - first || 1);
  const y = (p: Reading) => 94 - 88 * (p.value - low) / (high - low || 1);
  const paths = lines.map((line, i) => traceSegments(ticks, line).map(segment => {
    const d = segment.map(p => [x(p.tick), y(p)].join(",")).join(" ");
    return `<polyline class="line-${side(i)}" points="${d}" fill="none" stroke-width="2" vector-effect="non-scaling-stroke"/>` +
      (segment.length === 1 ? `<circle class="dot-${side(i)}" cx="${x(segment[0]!.tick)}" cy="${y(segment[0]!)}" r="3"/>` : "");
  }).join("")).join("");
  plot.innerHTML = `<svg viewBox="0 0 1000 100" preserveAspectRatio="none" role="img">
    <path d="M0 6H1000M0 50H1000M0 94H1000" stroke="var(--side)" vector-effect="non-scaling-stroke"/>
    ${paths}<line y1="0" y2="100" stroke="var(--ink)" stroke-width="1.4" vector-effect="non-scaling-stroke"/></svg>`;
  const svg = plot.querySelector("svg")!;
  const cursor = svg.querySelector("line")!;
  const scale = number(low) + " – " + number(high) + " " + points[0]!.unit;
  svg.setAttribute("aria-label", `Ticks ${first} to ${last}, range ${scale}`);
  svg.onclick = event => {
    const box = svg.getBoundingClientRect();
    const t = first + ((event.clientX - box.left) / box.width) * (last - first);
    seek(ticks.reduce((a, b) => Math.abs(t - b) < Math.abs(t - a) ? b : a));
  };
  const axis = node("div", "lab-axis");
  axis.append(number(first), node("span", "", scale), number(last));
  plot.append(axis);
  return (tick: number) => {
    cursor.style.display = tick < first || tick > last ? "none" : "";
    cursor.setAttribute("x1", String(x(tick)));
    cursor.setAttribute("x2", String(x(tick)));
  };
}

export function mountComparison(root: HTMLElement, scene: IslandScene, initial: Session, activate: (session: Session) => void, restored?: unknown) {
  const { start } = initial;
  const saved = restored && typeof restored === "object" ? restored as Record<string, unknown> : {};
  const sides = start.runs!.map(info => new Recording(info));
  let active = sides.find(r => r.info.runDigest === start.runDigest)!;
  active.attach(initial);
  let disposed = false;
  const style = node("style", "", comparisonStyle);
  document.head.append(style);
  root.classList.add("recording");
  const map = start.capabilities?.includes("layers") ? mapControls(root, scene, start, saved) : undefined;
  const panel = node("details", "card comparison");
  panel.id = "lab-comparison";
  panel.open = typeof saved.open === "boolean" ? saved.open : !matchMedia("(max-width: 820px)").matches;
  const summary = node("summary", "", sides.length > 1 ? "Compare runs" : "Run history");
  const heading = node("div", "lab-heading");
  const status = node("div", "lab-note");
  const title = node("strong");
  const chartHeading = node("div", "lab-plot-heading");
  chartHeading.append(title, status);
  status.setAttribute("role", "status");
  const groupsBar = node("div", "lab-groups");
  const sites = select("Recorded site");
  const regions = select("Population region");
  const species = select("Biomass share species");
  const weather = select("Weather region");
  const subject = node("div", "lab-subject");
  const locationText = node("span");
  subject.append(sites, locationText, weather, regions, species);
  const chart = node("div", "lab-chart");
  const table = node("table");
  const caption = node("div", "lab-note");
  const events = node("div", "lab-events");
  const timeline = node("input", "lab-timeline");
  timeline.type = "range";
  timeline.min = "0";
  timeline.step = "1";
  timeline.setAttribute("aria-label", "Seek tick");
  const time = node("output");
  summary.append(time);
  panel.append(summary, heading, groupsBar, subject, chartHeading, chart, timeline, events, table, caption);
  root.append(panel);

  const pins: LabSite[] = [];
  sites.add(new Option("Picked block", ""));
  sites.options[0]!.disabled = true;
  for (const s of sides.flatMap(r => r.info.sites)) {
    if (pins.some(p => p.name === s.name && sameSupport(p.support, s.support))) continue;
    const duplicate = pins.some(p => p.name === s.name);
    pins.push(s);
    sites.add(new Option(nameOf(s.name) + (duplicate ? " · " + coords(s.support) : ""),
      duplicate ? s.name + "-" + pins.length : s.name));
  }
  sites.disabled = !pins.length;
  for (const w of WeatherRegionValues) weather.add(new Option(w, w));
  let group: Group = pins.length ? "Site" : "Water";
  let metric: Metric = pins.length ? "water" : "soil";
  const selected: Selection = {
    bed: start.defaultSupport, site: undefined, weather: "northwest", region: "global", species: "",
  };
  let cells = new Map<Metric, HTMLTableCellElement[]>();
  let cursor: (tick: number) => void = () => {};
  let autoPlot = true;
  if (typeof saved.group === "string" && Object.hasOwn(groups, saved.group) &&
      typeof saved.metric === "string" && Object.hasOwn(groups[saved.group as Group], saved.metric)) {
    group = saved.group as Group;
    metric = saved.metric as Metric;
    autoPlot = saved.autoPlot === true;
  }
  if (typeof saved.region === "string") selected.region = saved.region;
  if (typeof saved.species === "string") selected.species = saved.species;
  if (typeof saved.weather === "string" && WeatherRegionValues.some(k => k === saved.weather)) {
    selected.weather = saved.weather as WeatherRegion;
    weather.value = saved.weather;
    weather.dataset.bed = coords(initial.transport.resumeState().support);
  }
  function preferences() {
    return { open: panel.open, group, metric, autoPlot, region: selected.region, species: selected.species,
      weather: selected.weather, ...map?.preferences() };
  }
  let redraw = true;
  let dirty = true;
  const buttons = sides.map((s, i) => {
    const { key } = s.info;
    const same = sides.some(other => other !== s && other.info.key.arm === key.arm);
    const label = same ? key.arm + " · " + s.info.runDigest.slice(0, 6) :
      key.arm === "single" ? key.caseId : key.arm;
    const el = button(side(i) + " · " + nameOf(label), () => switchTo(i));
    el.title = `${key.family} · ${key.caseId} · seed ${key.seed} · ${s.info.runDigest.slice(0, 12)}`;
    el.title += " · Key " + (i + 1);
    el.dataset.side = side(i);
    el.setAttribute("aria-keyshortcuts", String(i + 1));
    heading.append(el);
    return el;
  });
  const tabs = (Object.keys(groups) as Group[]).map(name => {
    const el = button(name, () => {
      group = name;
      autoPlot = name === "Site";
      metric = Object.keys(groups[name])[0] as Metric;
      rebuild();
    });
    groupsBar.append(el);
    return el;
  });

  function rebuild() {
    tabs.forEach(tab => tab.setAttribute("aria-pressed", String(tab.textContent === group)));
    sites.hidden = locationText.hidden = group !== "Site";
    weather.hidden = group !== "Weather";
    species.hidden = regions.hidden = group !== "Plants";
    subject.hidden = group === "Water";
    const labels = sides.length > 1 ? ["A", "B", "B − A"] : ["A"];
    table.replaceChildren();
    const head = table.createTHead().insertRow();
    for (const title of ["Plot", ...labels]) head.append(node("th", "", title));
    const body = table.createTBody();
    cells = new Map();
    for (const [key, name] of Object.entries(groups[group])) {
      const row = body.insertRow();
      const item = key as Metric;
      const control = button(name, () => {
        autoPlot = false;
        metric = item;
        rebuild();
        table.querySelector<HTMLButtonElement>("[aria-pressed=true]")?.focus({ preventScroll: true });
      });
      control.setAttribute("aria-pressed", String(item === metric));
      control.title = "Plot " + name.toLowerCase();
      if (item === metric) title.textContent = name;
      row.dataset.metric = item;
      row.insertCell().append(control);
      cells.set(item, labels.map(() => row.insertCell()));
    }
    redraw = dirty = true;
  }

  function seek(tick: number) {
    const run = active.session!.transport;
    if (!run.error && tick >= 0 && tick <= run.end) {
      run.seek(tick);
      dirty = true;
    }
  }
  sites.onchange = () => {
    const pin = pins[sites.selectedIndex - 1];
    if (!pin) return;
    active.session!.transport.probe(pin.support);
    selected.site = pin;
    scene.rig.go(sampleView(active.session!.start, scene.fieldFrame?.tiles, pin.support));
    redraw = dirty = true;
  };
  regions.onchange = weather.onchange = species.onchange = () => {
    selected.region = regions.value;
    selected.species = species.value;
    selected.weather = weather.value as WeatherRegion;
    redraw = dirty = true;
  };
  timeline.oninput = () => { time.textContent = "Tick " + number(timeline.valueAsNumber); };
  timeline.onchange = () => seek(timeline.valueAsNumber);
  const refresh = () => { redraw = dirty = true; };
  const other = sides.find(r => r !== active);
  if (other) {
    void loadLabStart(other.info.runDigest).then(second => {
      if (disposed) return;
      if (second.runDigest !== other.info.runDigest || JSON.stringify(second.runs) !== JSON.stringify(start.runs) ||
          JSON.stringify(second.matchedRegions) !== JSON.stringify(start.matchedRegions))
        throw Error("Comparison recordings changed. Reconnect to reload.");
      other.attach({ ...labSession(second), start: second });
      refresh();
    }).catch((e: Error) => { other.failed = e.message; refresh(); });
  }

  function switchTo(index: number) {
    const next = sides[index];
    if (!next?.session || next === active || buttons[index]!.disabled) return;
    const previous = active.session!;
    const { start, transport } = next.session;
    const current = scene.fieldFrame;
    if (!current || next.frame?.tick !== current.tick || previous.transport.probing || transport.probing ||
        !sameSupport(supportOf(next.frame), supportOf(current))) return;
    const tick = current.tick;
    const playing = previous.transport.playing;
    previous.transport.pause();
    transport.speed = previous.transport.speed;
    transport.playing = playing;
    // A different authored world must rebuild its mesh and asset library.
    if (JSON.stringify(start.manifest) !== JSON.stringify(previous.start.manifest) ||
        JSON.stringify(start.assetManifest) !== JSON.stringify(previous.start.assetManifest)) {
      history.replaceState({ lab: transport.resumeState(tick), recording: start.runDigest, camera: scene.rig.goal, comparison: preferences() }, "");
      location.reload();
      return;
    }
    scene.attach(next.session.driver, next.session.sync);
    active = next;
    activate(next.session);
    refresh();
  }

  function options(el: HTMLSelectElement, names: string[], value: string) {
    el.replaceChildren();
    for (const name of new Set(names)) el.add(new Option(nameOf(name), name, false, value === name));
    return el.value;
  }

  function plot(tick: number) {
    const visible = sides.map(s => !s.failed && s.history.contains(Math.min(tick, s.info.durationTicks))
      ? s.history.samples : []);
    const samples = visible.flat();
    const ticks = [...new Set(samples.map(s => s.tick))].sort((a, b) => a - b);
    // Every sample retains the region and species catalogue, including zeros.
    // Keep the controls stable while a distant seek replaces the plot pages.
    const catalogue = sides.flatMap(s => s.history.samples[0]?.regions ?? []);
    if (catalogue.length && sides.every(s => s.history.samples.length || s.failed)) {
      selected.region = options(regions, ["global", ...catalogue.map(r => r.region)], selected.region);
      selected.species = options(species, catalogue.filter(r => r.region === selected.region)
        .flatMap(r => r.species.map(sp => sp.species)), selected.species);
    }
    const lines = visible.map((rows, index) => rows.map((row, i) =>
      measure(metric, selected, row, rows[i - 1] ?? sides[index]!.history.previous)));
    chart.setAttribute("aria-label", metric);
    cursor = drawPlot(chart, lines, ticks, seek);
    cursor(tick);
  }

  function showEvents(tick: number) {
    const marks = scene.fieldFrame?.tick === tick ? active.marks.at(tick) : [];
    events.replaceChildren();
    const history = active.history;
    const samples = history.contains(tick) ? history.samples : [];
    const early = samples.filter(s => s.tick > 0 && s.tick < 3000 && !marks.some(m => m.tick === s.tick));
    const jumps = [...marks, ...early.slice(0, 5).map(s => ({ tick: s.tick, label: "" }))];
    const prior = samples.findLast(s => s.tick < tick)?.tick ?? (samples.length ? history.previous?.tick : undefined);
    const next = samples.find(s => s.tick > tick)?.tick;
    for (const [label, at] of [["‹", prior], ["›", next]] as const) {
      const jump = button(label, () => { if (at !== undefined) seek(at); });
      jump.title = label === "‹" ? "Previous sample" : "Next sample";
      jump.disabled = at === undefined;
      events.append(jump);
    }
    for (const mark of jumps) {
      const jump = button((mark.label ? mark.label + " · " : "") + number(mark.tick), () => seek(mark.tick));
      jump.title = "Seek to " + (mark.label || "sample") + " at tick " + number(mark.tick);
      jump.dataset.tick = String(mark.tick);
      events.append(jump);
    }
  }

  function render(tick: number, bed: BlockPos, frames: (LabFrame | undefined)[]) {
    const current = active.session!;
    const run = current.transport;
    const waiting: string[] = [];
    const failures: string[] = [];
    const ready = sides.every((s, i) => frames[i] && s.history.contains(tick) && !s.failed);
    panel.dataset.ready = String(ready);
    panel.dataset.tick = String(tick);
    panel.dataset.active = side(sides.indexOf(active));
    timeline.max = String(run.end);
    if (!timeline.matches(":active")) {
      time.textContent = "Tick " + number(tick);
      timeline.value = String(tick);
    }
    sides.forEach((s, i) => {
      const error = s.failed || s.session?.transport.error;
      if (error) failures.push(side(i) + " · " + error);
      else if (tick > s.info.durationTicks) waiting.push(side(i) + " ended at " + number(s.info.durationTicks));
      else if (!frames[i] || !s.history.contains(tick)) waiting.push(side(i) + " pending");
      buttons[i]!.setAttribute("aria-pressed", String(active === s));
      buttons[i]!.disabled = s !== active && (!frames[i] || !scene.fieldFrame || run.busy || !!error);
    });
    const clock = tick * current.start.manifest.clock.stepMillis / 1000;
    const duration = clock < 60 ? number(clock) + " s" : number(clock / 3600) + " h";
    status.textContent = [...failures, ...waiting, duration + " simulated"].join(" · ");
    status.classList.toggle("warn", failures.length > 0);
    const pin = selected.site && sameSupport(bed, selected.site.support) ? selected.site :
      pins.find(p => sameSupport(bed, p.support));
    if (!sameSupport(bed, selected.bed) || pin !== selected.site) redraw = true;
    const probe = scene.fieldFrame?.probe;
    if (probe?.status === "ok" && probe.weather.region && (weather.dataset.bed !== coords(bed))) {
      selected.weather = weather.value = probe.weather.region;
      weather.dataset.bed = coords(bed);
      redraw = true;
    }
    selected.bed = bed;
    selected.site = pin;
    sites.selectedIndex = pin ? pins.indexOf(pin) + 1 : 0;
    locationText.textContent = "(" + coords(bed) + ")";
    if (autoPlot && group === "Site" && probe?.status === "ok" && sameSupport(probe.sample.support, bed)) {
      const suggested = probe.sample.soil ? "water" : "depth";
      if (suggested !== metric) { metric = suggested; rebuild(); }
    }
    if (redraw) plot(tick);
    redraw = false;
    cursor(tick);
    showEvents(tick);
    for (const [key, row] of cells) {
      const values = sides.map((s, i) => {
        const frame = frames[i];
        const { samples, previous } = s.history;
        const j = samples.findIndex(sample => sample.tick === tick);
        const pinned = !pin || s.info.sites.some(p => p.name === pin.name && sameSupport(p.support, bed));
        const p = frame && !s.failed ? measure(key, pinned ? selected : { ...selected, site: undefined },
          samples[j], samples[j - 1] ?? previous, frame) : undefined;
        printCell(row[i]!, side(i), p?.value, p?.unit ?? "", !frame && tick <= s.info.durationTicks && !s.failed);
        return p;
      });
      if (sides.length === 2) {
        const unit = values[0]?.unit;
        printCell(row[2]!, "delta", comparisonDelta(values[0], values[1], start.matchedRegions), unit === "%" ? "pp" : unit ?? "", false);
      }
    }
    const unmatched = sides.length === 2 && selected.region !== "global" && !start.matchedRegions?.includes(selected.region);
    const description = group === "Plants" ? (unmatched ? "Regional differences require the same ground in A and B." :
      "Births and deaths span the previous sample interval.") :
      group === "Site" ? (pin ? "Root uptake is cumulative." : "This block has no recorded site history.") :
      group === "Water" ? "World stocks and cumulative transfers." : "Weather in the selected region.";
    const missing = group === "Site" ? frames.flatMap((f, i) => {
      if (!f) return [];
      const why = f.probe.status === "outside" ? "outside map" : f.probe.status === "unknown" ? "unknown surface" :
        !f.probe.sample.soil ? "no soil" : "";
      return why ? [side(i) + " · " + why] : [];
    }) : [];
    caption.textContent = (missing.length ? missing.join(", ") + ". " : "") + description + "  — Unobserved or unmatched.";
  }

  rebuild();
  let probeStarted: number | undefined;
  let previousTick = -1;
  let previousBed: BlockPos | undefined;
  let previousFrames: (LabFrame | undefined)[] = [];
  return {
    update(now: number) {
      const run = active.session!.transport;
      const frame = run.probing ? scene.fieldFrame : run.frame;
      const tick = run.destination ?? (run.playing ? frame?.tick : undefined) ?? run.requestedTick;
      const bed = run.resumeState().support;
      const peer = sides.find(r => r !== active);
      peer?.follow(now, tick, bed);
      scene.updateLabLayer(run);
      map?.refresh();
      // Present the marker, coordinates and both readings together, including
      // when a rapid second click goes back to the already displayed block.
      const pending = previousTick === tick && scene.fieldFrame?.tick === tick && !run.playing &&
        run.destination === undefined && sides.some(s => s.session?.transport.probing) &&
        !sides.some(s => s.failed || s.session?.transport.error);
      scene.showFields(pending ? scene.fieldFrame : frame);
      if (pending && scene.fieldFrame) {
        probeStarted ??= now;
        if (now - probeStarted > 150) {
          const message = "Reading block (" + coords(bed) + ")…";
          if (status.textContent !== message) status.textContent = message;
          dirty = true;
        }
        return;
      }
      probeStarted = undefined;
      for (const s of sides) {
        if (!s.pending || !run.playing) s.load(Math.min(s.info.durationTicks, tick), refresh);
        const sample = s.history.samples.find(row => row.tick === tick);
        if (sample && s.frame?.tick === tick && s.frame.eventCursor !== sample.eventCursor)
          s.failed = "Snapshot and history cursors disagree";
      }
      const frames = sides.map(s => {
        const frame = s.frame;
        if (frame && (s !== active || frame === scene.fieldFrame) && frame.tick === tick &&
            sameSupport(supportOf(frame), bed)) return frame;
      });
      if (dirty || previousTick !== tick || !previousBed || !sameSupport(previousBed, bed) || frames.some((f, i) => f !== previousFrames[i])) {
        dirty = false;
        previousTick = tick;
        previousBed = bed;
        previousFrames = frames;
        render(tick, bed, frames);
      }
    },
    switchTo,
    preferences,
    dispose() {
      disposed = true;
      for (const s of sides) {
        s.history.cancel();
        if (s !== active) s.session?.transport.stop("Page closed");
      }
    },
  };
}
