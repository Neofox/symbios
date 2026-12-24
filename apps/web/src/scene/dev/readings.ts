import type { ClockRules, Environment, LabFrame, Phenomenon, WaterBody } from "@symbios/contracts";
import type { Picture } from "./ui.ts";
import { sameSupport } from "../stream/field-session.ts";

const percent = (permille: number): string => `${permille / 10}%`;
const quantity = new Intl.NumberFormat("en-US").format;

export function fieldReadings(frame: LabFrame, founders?: ReadonlySet<string>) {
  const p = frame.probe;
  const bed = p.status === "ok" ? p.sample.support : p.support;
  const location = `${bed.x}, ${bed.y}, ${bed.z}`;
  const fields: [string, string][] = [];
  if (p.status !== "ok") return { location, status: p.status === "unknown" ? "No sampled surface" : "Outside map",
    region: undefined, material: undefined, fields, plants: [] };
  const plants = frame.plants.filter(plant => sameSupport(bed, plant.support)).map(plant => ({
    // Soil allocates before the germination step. Age-zero recruits
    // have no opening sample, unlike the authored starting owners.
    pending: plant.ageMs === 0 && frame.tick > 0 && !founders?.has(plant.ownerId),
    name: plant.species.replace(/^flora\./,"").replaceAll("_"," "),
    stage: plant.stage, mass: quantity(plant.biomass),
    age: quantity(plant.ageMs/3600000) + " h",
    light: percent(plant.lightPermille) + " → " + percent(plant.effectiveLightPermille),
    rivals: quantity(plant.competingWaterMl) + " mL · " + quantity(plant.competingNutrients) + " N",
    id: plant.ownerId, condition: percent(plant.conditionPermille), limit: plant.limitingFactor.replaceAll("_", " "),
    water: `${quantity(plant.waterUptakeMl)} / ${quantity(plant.waterRequestedMl)} mL`,
    nutrients: `${quantity(plant.nutrientsTaken)} / ${quantity(plant.nutrientsRequested)}`,
  }));
  const v = frame.vegetation;
  if (v && sameSupport(v.support,bed)) {
    const seeds = v.cohorts.reduce((n,c)=>n+c.count,0);
    fields.push(["Seed bank", `${seeds} seed${seeds===1?"":"s"} · ${v.cohorts.length} cohort${v.cohorts.length===1?"":"s"}`],
      ["Litter", `${quantity(v.litterMass)} mass · ${quantity(v.litterNutrients)} N`]);
  }
  const s = p.sample, soil = s.soil;
  fields.push(["Moisture", soil ? percent(soil.moisturePermille) : "No root zone"],
    ["Soil heat", soil ? `${(soil.temperatureDeciC / 10).toFixed(1).replace("-", "−")} °C` : "—"],
    ["Nutrients", soil ? quantity(soil.nutrients) : "—"], ["Light", percent(s.lightPermille)],
    ["Depth", `${quantity(s.depthMm)} mm`], ["Contact", s.wet ? "Wet" : "Dry"]);
  if (s.bodyId) fields.push(["Water body", s.bodyId]);
  if (soil) fields.push(["Snow", soil.snowMm ? `${quantity(soil.snowMm)} mm water` : "None"], ["Soil frost", soil.frozen ? "Frozen" : "Thawed"]);
  if (soil) fields.push(["Zone water", `${quantity(soil.waterMl)} / ${quantity(soil.capacityMl)} mL`]);
  fields.push(["Surface film", s.filmMl ? `${quantity(s.filmMl)} mL · uncommitted` : "0 mL"], ["Groundwater", `${quantity(s.groundwaterMl)} mL`]);
  if (s.pendingMl) fields.push(
    ["Pending depth", `${quantity(s.pendingDepthMm)} mm`],
    ["Pending volume", `${quantity(s.pendingMl)} mL`],
    ["Waiting", `${quantity(s.waitTicks)} ${s.waitTicks === 1 ? "tick" : "ticks"}`],
  );
  const rain = p.weather.variables.find(v => v.variable === "precipitation_rate");
  if (rain) fields.push([precipitationLabel(p.weather), `${rain.value} mm/h`]);
  return { location, status: undefined, region: p.weather.region, material: s.material, fields, plants };
}

/** "Snow" when the fresh air reading rain.ts uses is at or below 0 C, else "Rain". */
export function precipitationLabel(env: Environment | undefined): "Rain" | "Snow" {
  const air = env?.variables.find((v) => v.variable === "air_temperature" && v.freshness === "fresh")?.value;
  return air !== undefined && air <= 0 ? "Snow" : "Rain";
}

export function calendarLabel(millis: number, clock: Pick<ClockRules, "dayLengthMillis" | "startTimeOfDay">, yearDays: number): string {
  const days = Math.floor(millis / clock.dayLengthMillis + clock.startTimeOfDay);
  return `Year ${1 + Math.floor(days / yearDays)} · Day ${1 + days % yearDays}`;
}

/** "Spring, day 1": the year has four seasons of the same length, and begins with spring. */
export function seasonLabel(millis: number, clock: Pick<ClockRules, "dayLengthMillis" | "startTimeOfDay">, yearDays: number): string {
  const day = Math.floor(millis / clock.dayLengthMillis + clock.startTimeOfDay) % yearDays;
  const length = yearDays / 4;
  return `${["Spring", "Summer", "Autumn", "Winter"][Math.floor(day / length)]}, day ${1 + Math.floor(day % length)}`;
}

/** The hour in a word. */
export function partOfDay(timeOfDay: number): string {
  const hour = timeOfDay * 24;
  const parts: [number, string][] = [[5, "Night"], [7, "Dawn"], [11, "Morning"], [14, "Midday"], [18, "Afternoon"], [22, "Evening"]];
  return parts.find(([until]) => hour < until)?.[1] ?? "Night";
}

/** What there is to look up at, in the order it is told, with its words and its picture. */
const SIGHTS: readonly (readonly [Phenomenon, string, Picture])[] = [
  ["thunder", "thunderstorm", "storm"], ["fog", "fog", "fog"], ["rainbow", "a rainbow", "rainbow"],
  ["northern_lights", "northern lights", "lights"], ["shooting_stars", "shooting stars", "star"],
];

/** The weather over the creature in a few words, and the picture that goes with it. */
export function weatherWords(env: Environment | undefined, timeOfDay: number): { text: string; picture: Picture } {
  const values = new Map(env?.variables.map((v) => [v.variable, v.value]));
  const cloud = values.get("cloud_cover") ?? 0;
  const falls = values.get("precipitation_rate") ?? 0;
  const windy = (values.get("wind_speed") ?? 0) >= 8 ? ", windy" : "";
  const up = timeOfDay > 0.25 && timeOfDay < 0.75 ? "sun" : "moon";
  const seen = SIGHTS.filter(([p]) => env?.phenomena?.includes(p));
  const sights = seen.map(([, words]) => words).join(", "), picture = seen[0]?.[2];
  // What one looks up at says enough of the sky around it, and only a rainbow leaves the rain in doubt.
  if (picture) return { text: falls > 0 && picture === "rainbow" ? `${precipitationLabel(env).toLowerCase()}, ${sights}` : sights, picture };
  if (falls > 0) {
    const what = precipitationLabel(env).toLowerCase() as "rain" | "snow";
    const heavy = what === "rain" ? 8 : 4;
    return { text: `${falls < 1 ? "light " : falls >= heavy ? "heavy " : ""}${what}${windy}`, picture: what };
  }
  if (!env?.region) return { text: "", picture: up };
  return { text: `${cloud < 0.25 ? "clear sky" : cloud < 0.65 ? "some clouds" : "overcast"}${windy}`, picture: cloud < 0.65 ? up : "cloud" };
}

type Pool = Pick<WaterBody, "id" | "kind" | "volumeLiters" | "levelMm" | "falls">;

function levelAndVolume(pool: Pool | undefined): string | undefined {
  if (pool?.volumeLiters === undefined) return undefined;
  return `${(pool.levelMm / 1000).toFixed(3)} m · ${quantity(pool.volumeLiters)} L`;
}

// The breach bookmark follows the G2 dig. The ID assigned to a split pool
// depends on history, so identify it by its outlet, never by a generated ID.
function breachReading(water: readonly Pool[] | undefined, lake: Pool | undefined) {
  const pocket = water?.find((b) => b !== lake && b.falls.some(({ at }) => at.x === 419 && at.y === 26 && at.z === 202));
  if (pocket?.volumeLiters === undefined) return undefined;
  const feeds = (b: Pool) => b.falls.some((f) => f.to === pocket.id);
  const link = lake && feeds(lake) ? "linked to lake" : water?.some(feeds) ? "connected" : "isolated";
  return `${quantity(pocket.volumeLiters)} L · ${link}`;
}

/** Only observer projections. A missing weather channel isn't a zero reading. */
export function readings(env: Environment | undefined, water: readonly Pool[] | undefined) {
  const values = new Map(env?.variables.map((v) => [v.variable, v.value]));
  const cloud = values.get("cloud_cover");
  const temp = values.get("air_temperature");
  const rain = values.get("precipitation_rate");
  const wind = values.get("wind_speed");
  const humidity = values.get("humidity");
  const lake = water?.find((b) => b.id === "wb_lake");
  return {
    region: env?.region && env.region[0]!.toUpperCase() + env.region.slice(1),
    condition: env?.seasonalCondition?.replace("_", " & "),
    temp: temp !== undefined ? `${temp.toFixed(1)} °C` : undefined,
    rain: rain !== undefined ? `${rain} mm/h` : undefined,
    precipitation: precipitationLabel(env),
    cloud: cloud !== undefined ? `${Math.round(cloud * 100)}%` : undefined,
    wind: wind !== undefined ? `${wind} m/s` : undefined,
    humidity: humidity !== undefined ? `${humidity}%` : undefined,
    light: env ? `${Math.round(env.daylight * 100)}%` : undefined,
    lake: levelAndVolume(lake),
    pond: levelAndVolume(water?.find((b) => b.id === "wb_pond")),
    breach: breachReading(water, lake),
  };
}
