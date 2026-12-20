import {
  parse, type BlockPos, type Environment, type LabFrame, type LabHistoryPage, type LabHistorySample,
  type LabRunInfo, type LabSite, type SensorUnit, type WeatherRegion, type WorldEvent,
} from "@symbios/contracts";
import { DEFAULT_BLOCKS_TIMEOUT_MILLIS } from "../../observer.ts";
import { sameSupport } from "../stream/field-session.ts";
import { population } from "./vegetation-charts.ts";

type Boundary = Pick<LabHistorySample, "tick" | "births" | "deaths" | "eventCursor">;

export function checkHistory(page: LabHistoryPage, run: LabRunInfo, tick: number) {
  const { cursor, samples, nextCursor } = page;
  const first = samples[0], last = samples.at(-1);
  if (!first || !last || page.runDigest !== run.runDigest || cursor > first.tick ||
      (cursor === 0) !== (first.tick === 0) || last.tick < tick || (tick ? first.tick >= tick : cursor !== 0) ||
      (nextCursor !== undefined && nextCursor !== cursor + samples.length))
    throw Error("Wrong history page or cursor");
  let previous: Boundary | undefined;
  for (const s of samples) {
    if (s.tick > run.durationTicks || (previous && (s.tick <= previous.tick ||
        s.eventCursor < previous.eventCursor || s.births < previous.births || s.deaths < previous.deaths)))
      throw Error("Unordered history");
    if (s.environments.some(e => !e.region) || new Set(s.environments.map(e => e.region)).size !== 4 ||
        new Set(s.regions.map(r => r.region)).size !== s.regions.length)
      throw Error("Mismatched history regions");
    if (s.sites.length !== run.sites.length || s.sites.some((site, i) => {
      const pin = run.sites[i]!;
      return pin.name !== site.name || !sameSupport(pin.support, site.support) ||
        (site.sample && !sameSupport(pin.support, site.sample.support)) ||
        (site.plant && (!site.sample || !sameSupport(pin.support, site.plant.support)));
    })) throw Error("Mismatched history support");
    previous = s;
  }
  if ((last.tick === run.durationTicks) !== (nextCursor === undefined))
    throw Error("Incomplete history");
}

/** Keep one plot window per recording. The server centers late seeks by
 * absolute tick, so a winter seek need not transfer every summer sample. */
export class HistoryWindow {
  readonly run: LabRunInfo;
  samples: LabHistorySample[] = [];
  previous: Boundary | undefined;
  #loading: AbortController | undefined;
  #center = -1;

  constructor(run: LabRunInfo) {
    this.run = run;
  }

  contains(tick: number) {
    const end = this.samples.at(-1)?.tick ?? -1;
    // Recenter at the right edge to make the next sample reachable.
    return tick > (this.previous?.tick ?? -1) &&
      (tick < end || tick === this.#center || tick === end && tick === this.run.durationTicks);
  }

  cancel() { this.#loading?.abort(); }

  async seek(tick: number): Promise<void> {
    this.cancel();
    if (this.contains(tick)) return;
    const request = this.#loading = new AbortController();
    const params = new URLSearchParams({ runDigest: this.run.runDigest, count: "256" });
    if (tick === 0) params.set("cursor", "0");
    else params.set("tick", String(tick));
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(DEFAULT_BLOCKS_TIMEOUT_MILLIS)]);
    const res = await fetch(`/v1/lab/history?${params}`, { cache: "no-store", signal });
    if (!res.ok) throw Error(`History returned HTTP ${res.status}`);
    const page = parse("LabHistoryPage", await res.json());
    if (request.signal.aborted) return;
    checkHistory(page, this.run, tick);
    this.#center = tick;
    // A non-opening window includes a predecessor for interval changes.
    this.previous = page.cursor ? page.samples[0] : undefined;
    this.samples = page.cursor ? page.samples.slice(1) : page.samples;
  }
}

export const groups = {
  Site: {
    water: "Soil water", uptake: "Root uptake", condition: "Condition", moisture: "Moisture",
    depth: "Water depth", film: "Surface film", groundwater: "Groundwater", temperature: "Soil temp.",
    nutrients: "Nutrients", light: "Light", snow: "Snow water",
  },
  Water: {
    soil: "Soil water", finite: "Pools", aquifer: "Groundwater", rain: "Rain admitted", snowfall: "Snow admitted",
    infiltration: "Infiltration", drainage: "Drainage", evaporation: "Evaporation", transpiration: "Transpiration",
    totalUptake: "Root uptake", runoff: "Runoff",
  },
  Weather: {
    air: "Air temp.", precipitation: "Precipitation", daylight: "Daylight", humidity: "Humidity",
    cloud: "Cloud cover", wind: "Wind",
  },
  Plants: {
    mass: "Biomass", abundance: "Live plants", richness: "Species", share: "Mass share",
    births: "Births · global", deaths: "Deaths · global",
  },
} as const;
export type Group = keyof typeof groups;
export type Metric = { [K in Group]: keyof typeof groups[K] }[Group];
export interface Selection {
  bed: BlockPos;
  site: LabSite | undefined;
  weather: WeatherRegion;
  region: string;
  species: string;
}

export function supportOf(frame: LabFrame) {
  return frame.probe.status === "ok" ? frame.probe.sample.support : frame.probe.support;
}

function channel(weather: Environment | undefined, name: string, unit: SensorUnit, scale = 1) {
  const reading = weather?.variables.find(v => v.variable === name && v.unit === unit && v.freshness === "fresh");
  return reading && reading.value * scale;
}

/** With a frame, show current probe results and only the exact matching
 * history row. Without one, read a recorded trace point, never an estimate. */
export function measure(metric: Metric, select: Selection, sample?: LabHistorySample, prior?: Boundary, frame?: LabFrame) {
  const { bed, site, region } = select;
  if (frame && !sameSupport(supportOf(frame), bed)) return;
  if (frame && (frame.tick !== sample?.tick || frame.eventCursor !== sample.eventCursor)) sample = undefined;
  const tick = frame?.tick ?? sample?.tick;
  if (tick === undefined) return;
  const result = (value: number | undefined, unit = "mL", subject = "global") =>
    value === undefined ? undefined : { value, tick, unit, metric, subject,
      region: metric === "abundance" || metric === "mass" || metric === "richness" || metric === "share" ? region : undefined };

  if (Object.hasOwn(groups.Site, metric)) {
    const pin = site && sample?.sites.find(s => s.name === site.name && sameSupport(s.support, bed));
    const surface = frame ? (frame.probe.status === "ok" ? frame.probe.sample : undefined) : pin?.sample;
    if (!surface) return;
    const soil = surface.soil;
    const subject = [bed.x, bed.y, bed.z, site?.name].join(",");
    const local = (value?: number, unit?: string) => result(value, unit, subject);
    switch (metric) {
      case "water": return local(soil?.waterMl);
      case "depth": return local(surface.depthMm, "mm");
      case "film": return local(surface.filmMl);
      case "groundwater": return local(surface.groundwaterMl);
      case "light": return local(surface.lightPermille, "‰");
      case "moisture": return local(soil?.moisturePermille, "‰");
      case "nutrients": return local(soil?.nutrients, "units");
      case "temperature": return local(soil && soil.temperatureDeciC / 10, "°C");
      case "snow": return local(soil?.snowMm, "mm");
      case "uptake": return local(pin?.uptakeMl);
      case "condition": {
        const plant = frame ? frame.plants.find(p => sameSupport(p.support, bed)) : pin?.plant;
        return plant && result(plant.conditionPermille / 10, "%", subject + "/" + plant.species + "/" + plant.ownerId);
      }
    }
  }
  if (Object.hasOwn(groups.Weather, metric)) {
    const probe = frame?.probe;
    const weather = probe?.status === "ok" && probe.weather.region === select.weather ? probe.weather :
      sample?.environments.find(e => e.region === select.weather);
    const regional = (value: number | undefined, unit: string) => result(value, unit, select.weather);
    switch (metric) {
      case "air": return regional(channel(weather, "air_temperature", "celsius"), "°C");
      case "precipitation": return regional(channel(weather, "precipitation_rate", "millimeters_per_hour"), "mm/h");
      case "daylight": return regional(weather && weather.daylight * 100, "%");
      case "humidity": return regional(channel(weather, "humidity", "percent"), "%");
      case "cloud": return regional(channel(weather, "cloud_cover", "relative", 100), "%");
      case "wind": return regional(channel(weather, "wind_speed", "meters_per_second"), "m/s");
    }
  }
  if (!sample) return;
  const w = sample.water;
  switch (metric) {
    case "soil": return result(w.soilMl);
    case "finite": return result(w.finiteMl);
    case "aquifer": return result(w.groundwaterMl);
    case "rain": return result(w.admittedRainMl);
    case "snowfall": return result(w.admittedSnowMl);
    case "infiltration": return result(w.infiltrationMl);
    case "drainage": return result(w.drainageMl);
    case "evaporation": return result(w.openEvaporationMl + w.soilEvaporationMl + w.filmEvaporationMl);
    case "transpiration": return result(w.transpirationMl);
    case "totalUptake": return result(w.uptakeMl);
    case "runoff": return result(w.runoffMl);
    case "births": case "deaths":
      return prior && result(sample[metric] - prior[metric], "", "global/" + prior.tick);
    case "abundance": case "mass": case "richness": case "share": {
      if (region === "global" && metric === "mass") return result(sample.biomass, "");
      if (region === "global" && metric === "abundance") return result(sample.abundance, "");
      const row = sample.regions.find(r => r.region === region);
      if (!row) return;
      const live = population(row);
      if (metric === "share") {
        const species = live.species.find(sp => sp.name === select.species);
        return species && live.mass ? result(100 * species.biomass / live.mass, "%", region + "/" + species.name) : undefined;
      }
      return result(metric === "abundance" ? live.count : live[metric], "", region);
    }
  }
}

export type Reading = NonNullable<ReturnType<typeof measure>>;

export function comparisonDelta(a: Reading | undefined, b: Reading | undefined, matchedRegions: readonly string[] = []) {
  if (!a || !b || a.tick !== b.tick || a.unit !== b.unit || a.metric !== b.metric || a.subject !== b.subject) return;
  if (a.region && a.region !== "global" && !matchedRegions.includes(a.region)) return;
  return b.value - a.value;
}

/** A missing observation splits the line, even when only the other run sampled that tick. */
export function traceSegments(ticks: number[], points: (Reading | undefined)[]) {
  const byTick = new Map(points.filter(p => p !== undefined).map(p => [p.tick, p]));
  const segments: Reading[][] = [];
  let segment: Reading[] | undefined;
  for (const tick of ticks) {
    const p = byTick.get(tick);
    if (!p) { segment = undefined; continue; }
    if (!segment || segment[0]!.subject !== p.subject && p.metric !== "births" && p.metric !== "deaths")
      segments.push(segment = []);
    segment.push(p);
  }
  return segments;
}

/** Only accepted events since the most recent baseline. A late checkpoint
 * cannot establish the first occurrence in a run. */
export class EventMarks {
  #start = false;
  #first: { tick: number; label: string } | undefined;
  #latest = new Map<string, number>();

  eventBaseline(cursor: number) {
    this.#start = cursor === 1;
    // The first flow is immutable for this recording. It remains a jump
    // target once reached again, even after skipping ahead by checkpoint.
    this.#latest.clear();
  }

  event(e: WorldEvent) {
    const p = e.payload;
    if (p.type === "blocks_changed" && p.cause === "flow" && this.#start)
      this.#first ??= { label: "First flow", tick: e.tick };
    const label = p.type === "blocks_changed" ? p.cause : p.type === "action_status_changed" ?
      p.kind + " " + p.status : p.type === "station_job_changed" ? p.transition : p.type;
    this.#latest.set(label.replaceAll("_", " "), e.tick);
  }

  at(tick: number) {
    const latest = [...this.#latest].map(([label, at]) => ({ label, tick: at }))
      .filter(m => m.tick <= tick && !(m.label === "flow" && m.tick === this.#first?.tick))
      .sort((a, b) => b.tick - a.tick).slice(0, 3);
    return this.#first && this.#first.tick <= tick ? [this.#first, ...latest] : latest;
  }
}
