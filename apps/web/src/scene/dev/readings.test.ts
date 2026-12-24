import { type Phenomenon, PhenomenonValues } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import { EnvironmentFixtures, LabFrameFixtures } from "@symbios/contracts/fixtures";
import { calendarLabel, fieldReadings, partOfDay, precipitationLabel, readings, seasonLabel, weatherWords } from "./readings.ts";

describe("private readings", () => {
  it("describes the selected local region, soil reserves and plant without landmark assumptions", () => {
    const r = fieldReadings(LabFrameFixtures["dry-bank"]!);
    expect(r.location).toBe("5, 1, 7");
    expect(r.region).toBe("northwest");
    expect(Object.fromEntries(r.fields)).toMatchObject({ Moisture: "50%", "Soil heat": "−0.9 °C",
      Light: "40%", Nutrients: "1,600", Depth: "0 mm", "Zone water": "200,000 / 400,000 mL", Groundwater: "150,000 mL" });
    expect(r.plants[0]?.condition).toBe("45%");
    expect(fieldReadings(LabFrameFixtures.unknown!).fields).toEqual([]);
    expect(fieldReadings(LabFrameFixtures.outside!).status).toBe("Outside map");
  });
});

it("shows no seed or litter stock on a missing support, even when the probe includes vegetation", () => {
  const frame = LabFrameFixtures.unknown!;
  if (frame.probe.status !== "unknown") throw Error("expected a removed bed");
  const vegetation = { support: frame.probe.support, cohorts: [], litterMass: 0, litterNutrients: 0 };
  const r = fieldReadings({ ...frame, vegetation });
  expect(r.status).toBe("No sampled surface");
  expect(r.fields).toEqual([]);
  expect(r.plants).toEqual([]);
});

it("reads snow water equivalent and frozen soil, and says so when there is none", () => {
  const f = LabFrameFixtures["dry-bank"]!;
  const probe = f.probe;
  if (probe.status !== "ok" || !probe.sample.soil) throw Error("expected a soil sample");
  const sample = probe.sample, base = probe.sample.soil;
  const at = (snowMm: number, frozen: boolean) =>
    Object.fromEntries(fieldReadings({ ...f, probe: { ...probe, sample: { ...sample, soil: { ...base, snowMm, frozen } } } }).fields);
  expect(at(0, false)).toMatchObject({ Snow: "None", "Soil frost": "Thawed" });
  expect(at(12, true)).toMatchObject({ Snow: "12 mm water", "Soil frost": "Frozen" });
  expect(at(1234, false)).toMatchObject({ Snow: "1,234 mm water" });
});

it.each([[1, "1 tick"], [35, "35 ticks"]] as const)("keeps %i pending ticks separate from committed depth and contact", (waitTicks, waiting) => {
  const f = LabFrameFixtures["dry-bank"]!;
  if (f.probe.status !== "ok") throw Error("expected sample");
  const sample = {...f.probe.sample, filmMl: 160000, pendingMl: 160000, pendingDepthMm: 640, waitTicks};
  const view = Object.fromEntries(fieldReadings({...f, probe: {...f.probe, sample}}).fields);
  expect(view).toMatchObject({ "Surface film": "160,000 mL · uncommitted", "Pending depth": "640 mm",
    "Pending volume": "160,000 mL", "Waiting": waiting, Depth: "0 mm", Contact: "Dry" });
});

describe("observer readings", () => {
  it("rolls day and year at local midnight, including the dawn offset", () => {
    const clock = { dayLengthMillis: 43200000, startTimeOfDay: 0.25 };
    expect(calendarLabel(0, clock, 60)).toBe("Year 1 · Day 1");
    expect(calendarLabel(32399999, clock, 60)).toBe("Year 1 · Day 1");
    expect(calendarLabel(32400000, clock, 60)).toBe("Year 1 · Day 2");
    expect(calendarLabel(2592000000 - 10800000, clock, 60)).toBe("Year 2 · Day 1");
  });

  it("shows measured regional weather, separates volume from level and omits absent readings", () => {
    const e = EnvironmentFixtures["regional-weather"]!;
    const report = readings(e, [{ id: "wb_lake", kind: "pool", volumeLiters: 94, levelMm: 5376, falls: [] }]);
    expect(report).toMatchObject({
      region: "Southeast", rain: "6 mm/h", cloud: "70%", wind: "3.5 m/s",
      humidity: "85%", lake: "5.376 m · 94 L",
    });
    expect(readings({ ...e, variables:[] }, undefined).rain).toBeUndefined();
    expect(readings(undefined, undefined).lake).toBeUndefined();
  });

  it("shows the pond and distinguishes a stranded breach from the same pool linked to the lake", () => {
    const pool = { kind: "pool" as const, falls: [], levelMm: 375, volumeLiters: 6750 };
    const pond = { ...pool, id: "wb_pond" };
    const lake = { ...pool, id: "wb_lake", levelMm: 5875 };
    const pocket = {
      ...pool, id: "split", levelMm: 5376, volumeLiters: 94,
      falls: [{ at: { x: 419, y: 26, z: 202 }, to: "wb_river_03" }],
    };
    expect(readings(undefined, [lake, pond])).toMatchObject({ pond: "0.375 m · 6,750 L", breach: undefined });
    expect(readings(undefined, [lake, pond, pocket]).breach).toBe("94 L · isolated");
    const refilled = { ...lake, falls: [{ at: { x: 418, y: 27, z: 202 }, to: pocket.id }] };
    expect(readings(undefined, [refilled, pocket]).breach).toBe("94 L · linked to lake");
  });
});

describe("precipitation label", () => {
  const withAir = (value: number | undefined, freshness: "fresh" | "stale" = "fresh") => {
    const e = structuredClone(EnvironmentFixtures["regional-weather"]!);
    const t = e.variables.find(v => v.variable === "air_temperature")!;
    if (value === undefined) e.variables = e.variables.filter(v => v !== t);
    else Object.assign(t, { value, freshness });
    return e;
  };

  it("says Snow at 0 °C or below and Rain above it or without a fresh air reading", () => {
    expect(precipitationLabel(withAir(0))).toBe("Snow");
    expect(precipitationLabel(withAir(-4))).toBe("Snow");
    expect(precipitationLabel(withAir(0.1))).toBe("Rain");
    expect(precipitationLabel(withAir(undefined))).toBe("Rain");
    expect(precipitationLabel(withAir(-4, "stale"))).toBe("Rain");
    expect(precipitationLabel(undefined)).toBe("Rain");
    expect(readings(withAir(-1), undefined).precipitation).toBe("Snow");
    expect(readings(withAir(12), undefined).precipitation).toBe("Rain");
  });

  it("labels the lab probe's precipitation row the same way", () => {
    const f = LabFrameFixtures["dry-bank"]!;
    if (f.probe.status !== "ok") throw Error("expected sample");
    const probe = f.probe;
    const row = (air: number) => fieldReadings({ ...f, probe: { ...probe, weather: withAir(air) } }).fields.find(([, v]) => v.endsWith(" mm/h") && !v.includes("·"));
    expect(row(-2)?.[0]).toBe("Snow");
    expect(row(9)?.[0]).toBe("Rain");
  });
});

describe("plain words", () => {
  const clock = { dayLengthMillis: 43200000, startTimeOfDay: 0.25 };
  it("names the season and its day", () => {
    const at = (days: number) => seasonLabel(days * clock.dayLengthMillis, clock, 60);
    expect([0, 14.9, 15, 44.7, 59.7, 60].map(at)).toEqual(["Spring, day 1", "Summer, day 1", "Summer, day 1", "Autumn, day 15", "Winter, day 15", "Spring, day 1"]);
  });

  it("names the hour and the sky", () => {
    expect([0.1, 0.25, 0.4, 0.5, 0.7, 0.85, 0.99].map(partOfDay)).toEqual(["Night", "Dawn", "Morning", "Midday", "Afternoon", "Evening", "Night"]);
    const e = EnvironmentFixtures["regional-weather"]!;
    const sky = (changes: Record<string, number>, timeOfDay = 0.5) =>
      weatherWords({ ...e, variables: e.variables.map((v) => ({ ...v, value: changes[v.variable] ?? 0 })) }, timeOfDay);
    expect(sky({ air_temperature: 12 })).toEqual({ text: "clear sky", picture: "sun" });
    expect(sky({ air_temperature: 12 }, 0.9).picture).toBe("moon");
    expect(sky({ cloud_cover: 0.9, air_temperature: 12 })).toEqual({ text: "overcast", picture: "cloud" });
    expect(sky({ precipitation_rate: 6, air_temperature: 4, wind_speed: 9 })).toEqual({ text: "rain, windy", picture: "rain" });
    expect(sky({ precipitation_rate: 8, air_temperature: 4 }).text).toBe("heavy rain");
    expect(sky({ precipitation_rate: 4, air_temperature: -2 }).text).toBe("heavy snow");
    expect(sky({ precipitation_rate: 0.4, air_temperature: -2 })).toEqual({ text: "light snow", picture: "snow" });
  });

  it("tells what there is to look up at", () => {
    const e = EnvironmentFixtures["regional-weather"]!;
    const sky = (phenomena: Phenomenon[], changes: Record<string, number> = {}) =>
      weatherWords({ ...e, phenomena, variables: e.variables.map((v) => ({ ...v, value: changes[v.variable] ?? (v.variable === "air_temperature" ? 12 : 0) })) }, 0.5);
    expect(sky(["thunder"], { precipitation_rate: 14 })).toEqual({ text: "thunderstorm", picture: "storm" });
    expect(sky(["thunder"], { precipitation_rate: 14, wind_speed: 9 }).text).toBe("thunderstorm");
    expect(sky(["fog"])).toEqual({ text: "fog", picture: "fog" });
    expect(sky(["rainbow"], { precipitation_rate: 0.5 })).toEqual({ text: "rain, a rainbow", picture: "rainbow" });
    expect(sky(["rainbow"]).text).toBe("a rainbow");
    expect(sky(["shooting_stars"])).toEqual({ text: "shooting stars", picture: "star" });
    expect(sky(["shooting_stars", "northern_lights"])).toEqual({ text: "northern lights, shooting stars", picture: "lights" });
    // One word for each that the world can name.
    for (const p of PhenomenonValues) expect(sky([p]).text).not.toBe("clear sky");
  });
});
