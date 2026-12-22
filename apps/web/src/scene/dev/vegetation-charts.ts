import { DEFAULT_BLOCKS_TIMEOUT_MILLIS } from "../../observer.ts";
import { parse, type LabRegionPopulation, type LabStart, type LabVegetationPage, type LabVegetationSample } from "@symbios/contracts";

export function checkPage(page: LabVegetationPage, digest: string, cursor: number, last: number) {
  if (page.runDigest !== digest || page.cursor !== cursor || !page.samples.length ||
    (page.nextCursor !== undefined && page.nextCursor !== cursor + page.samples.length))
    throw Error("Mismatched vegetation page");
  for (const s of page.samples) {
    if (s.tick <= last || (last < 0 && s.tick !== 0)) throw Error("Unordered vegetation samples");
    last = s.tick;
  }
}

// Drop budgets, transfers and individual stage records as each page arrives.
// The plot includes every sample but only live stages contribute to diversity.
export function population(r: LabRegionPopulation) {
  let mass = 0, count = 0, richness = 0;
  const species = r.species.map(sp => {
    let biomass = 0, abundance = 0;
    for (const stage of sp.stages) if (stage.stage !== "seed" && stage.stage !== "withered") {
      abundance += stage.count;
      biomass += stage.biomass;
    }
    mass += biomass;
    count += abundance;
    if (abundance) richness++;
    return { name: sp.species, biomass, abundance };
  });
  return { name: r.region, species, mass, count, richness };
}

function point(s: LabVegetationSample) {
  return { tick: s.tick, regions: s.regions.map(population) };
}
type Point = ReturnType<typeof point>;

/** Whether the lab server holds vegetation samples of this recording: it says so. A trip, for one, has none. */
export function hasVegetationSamples(start: Pick<LabStart, "runDigest" | "capabilities">): boolean {
  return start.runDigest !== undefined && start.capabilities?.includes("vegetation") === true;
}

export async function loadCharts(host: HTMLElement, start: LabStart, seek: (tick: number) => void, timeoutMillis = DEFAULT_BLOCKS_TIMEOUT_MILLIS) {
  const digest = start.runDigest!;
  const end = start.checkpoints!.at(-1)!.tick;
  let cursor: number | undefined = 0;
  const points: Point[] = [];
  while (cursor !== undefined) {
    const params = new URLSearchParams({runDigest:digest, cursor:String(cursor)});
    const res = await fetch(`/v1/lab/vegetation?${params}`, { cache:"no-store", signal:AbortSignal.timeout(timeoutMillis) });
    if (!res.ok) throw Error("Cannot read vegetation samples");
    const page: LabVegetationPage = parse("LabVegetationPage", await res.json());
    checkPage(page, digest, cursor, points.at(-1)?.tick ?? -1);
    if (page.samples.at(-1)!.tick > end) throw Error("Samples outside recorded run");
    points.push(...page.samples.map(point));
    cursor = page.nextCursor;
    host.textContent = `Reading samples · ${points.length.toLocaleString("en-US")}`;
  }
  if (points.at(-1)?.tick !== end) throw Error("Incomplete recorded run");
  return draw(host, points, seek);
}

function nearest(rows: readonly {tick:number}[], tick: number) {
  let lo = 0, hi = rows.length - 1;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (rows[mid]!.tick < tick) lo = mid+1;
    else hi = mid;
  }
  return lo && tick - rows[lo-1]!.tick < rows[lo]!.tick - tick ? lo-1 : lo;
}

export function pickSample(rows: readonly {tick:number}[], fraction: number, seek: (tick:number) => void) {
  if (!rows.length || !Number.isFinite(fraction) || fraction < 0 || fraction > 1) throw Error("Outside chart");
  seek(rows[nearest(rows, fraction * rows.at(-1)!.tick)]!.tick);
}

export function mountVegetationCharts(host: HTMLElement, samples: readonly LabVegetationSample[], seek: (tick: number) => void): () => void {
  return draw(host, samples.map(point), seek);
}

const number = new Intl.NumberFormat("en-US",{ maximumFractionDigits: 2 }).format;
const label = (slug:string) => slug.replace(/^flora\./,"").replaceAll("_"," ");

function draw(host: HTMLElement, points: readonly Point[], seek: (tick:number) => void) {
  host.replaceChildren();
  if (!points.length) {
    host.textContent = "No recorded samples";
    return () => host.replaceChildren();
  }
  const end = points.at(-1)!.tick;
  const x = (tick:number) => Math.round(1000 * tick / (end || 1));
  const region = document.createElement("select"), species = document.createElement("select");
  region.setAttribute("aria-label","Sample region");
  species.setAttribute("aria-label","Biomass share species");
  for (const r of points[0]!.regions) region.add(new Option(label(r.name), r.name));
  const plot = document.createElement("div"), axis = document.createElement("div"), sample = document.createElement("output");
  const other = document.createElement("details"), heading = document.createElement("summary");
  const unused = document.createElement("table"), present = new Set<string>();
  other.append(heading,unused);
  const table = document.createElement("table"), empty = document.createElement("div");
  const range = document.createElement("input");
  range.type = "range";
  range.min = "0";
  range.max = String(points.length-1);
  range.setAttribute("aria-label","Seek recorded sample");
  axis.className = "row";
  axis.append("0", sample, number(end));
  host.append(region,species,plot,range,axis,empty,table,other);
  const share = (p:Point) => {
    const r = p.regions[region.selectedIndex]!;
    return r.mass ? (r.species[species.selectedIndex]?.biomass ?? 0) * 100 / r.mass : 0;
  };
  const measures = [
    ["Total biomass", (p:Point) => p.regions[region.selectedIndex]!.mass],
    ["Total plants", (p:Point) => p.regions[region.selectedIndex]!.count],
    ["Species count", (p:Point) => p.regions[region.selectedIndex]!.richness],
    ["Mass share", share],
  ] as const;
  let displayed = -1;
  function update() {
    const index = nearest(points, Number(host.dataset.tick ?? 0));
    if (displayed === index) return;
    displayed = index;
    const row = points[index]!, r = row.regions[region.selectedIndex]!;
    sample.textContent = `Sample · ${number(row.tick)}`;
    range.value = String(index);
    range.setAttribute("aria-valuetext",`Tick ${row.tick}`);
    empty.textContent = r.count ? "" : "No living plants";
    plot.querySelectorAll("b").forEach((el,i) => {
      const value = measures[i]![1](row);
      el.textContent = i === 3 ? (r.mass ? number(value)+"%" : "No mass") : number(value);
    });
    plot.querySelectorAll("line").forEach(line => {
      line.setAttribute("x1",String(x(row.tick)));
      line.setAttribute("x2",String(x(row.tick)));
    });
    table.innerHTML = "<thead><tr><th>Species</th><th>Plants</th><th>Mass</th><th>Share</th></tr></thead>";
    unused.innerHTML = table.innerHTML;
    const body = table.createTBody(), zero = unused.createTBody();
    for (const sp of r.species) {
      const tr = (present.has(sp.name) ? body : zero).insertRow();
      for (const item of [label(sp.name),number(sp.abundance),number(sp.biomass),r.mass ? number(100*sp.biomass/r.mass)+"%" : "—"])
        tr.insertCell().textContent = item;
    }
  }
  function redraw() {
    plot.replaceChildren();
    for (const [title,measure] of measures) {
      const selected = label(species.value);
      const name = measure === share && selected ? selected[0]!.toUpperCase()+selected.slice(1)+" mass share" : title;
      const peak = measure === share ? 100 : points.reduce((n,p) => Math.max(n,measure(p)),0);
      const path = points.map(p => x(p.tick)+","+(96-Math.round(92*measure(p)/(peak||1)))).join(" ");
      const panel = document.createElement("div");
      panel.innerHTML = `<div class="row"><span></span><b></b></div>
        <svg viewBox="0 0 1000 100" preserveAspectRatio="none" role="img">
        <polyline points="${path}" fill="none" stroke="currentColor" stroke-width="1.6" vector-effect="non-scaling-stroke"/>
        <line y1="0" y2="100" stroke="#ad501d" stroke-width="2" vector-effect="non-scaling-stroke"/></svg>`;
      const svg = panel.querySelector("svg")!;
      panel.querySelector("span")!.textContent = name;
      svg.setAttribute("aria-label",name+" from zero to "+peak);
      svg.onclick = e => {
        const box = svg.getBoundingClientRect();
        pickSample(points,(e.clientX-box.left)/box.width,seek);
      };
      plot.append(panel);
    }
    displayed = -1;
    update();
  }
  region.onchange = () => {
    present.clear();
    species.replaceChildren();
    let peak = -1;
    for (const [i,sp] of points[0]!.regions[region.selectedIndex]!.species.entries()) {
      species.add(new Option(label(sp.name),sp.name));
      const high = points.reduce((m,p)=>Math.max(m,p.regions[region.selectedIndex]!.species[i]!.biomass),0);
      if (points.some(p=>p.regions[region.selectedIndex]!.species[i]!.abundance)) present.add(sp.name);
      if (high > peak) { peak = high; species.selectedIndex = i; }
    }
    const absent = species.options.length-present.size;
    other.hidden = absent===0;
    heading.textContent = `${absent} never present`;
    redraw();
  };
  species.onchange = redraw;
  range.onchange = () => seek(points[range.valueAsNumber]!.tick);
  host.addEventListener("sample",update);
  region.dispatchEvent(new Event("change"));
  return () => { host.removeEventListener("sample",update); host.replaceChildren(); };
}
