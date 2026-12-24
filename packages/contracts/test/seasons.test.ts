import { expect, it } from "vitest";
import island from "../../../worlds/island/manifest.json" with { type: "json" };
import { validFixtures as fixtures } from "../src/generated/fixtures.ts";
import { CURRENT_PROTOCOL_VERSION } from "../src/generated/registry.ts";
import { parse, validate } from "../src/index.ts";

type Obj = Record<string, unknown>;
const ok = (name: string, doc: unknown) => validate(name as never, doc).ok;
const without = (doc: Obj, field: string): Obj => {
  const { [field]: _, ...rest } = doc;
  return rest;
};
const patch = (x: number, z: number, level: number) => ({ x, z, level });
const patches = (n: number, level = (i: number) => i % 3) =>
  Array.from({ length: n }, (_, i) => patch(4 * (i % 1000), 4 * Math.floor(i / 1000), level(i)));
const manifest = parse("WorldManifest", island) as unknown as Obj;
const climate = manifest.climate as Obj;
const curve = climate.temperature as Obj;
const winter = climate.winter as Obj;

it("requires protocol 10.1.0", () => {
  expect(CURRENT_PROTOCOL_VERSION).toBe("10.1.0");
  expect(parse("WorldManifest", island).protocolVersion).toBe("10.1.0");
  expect(validate("WorldManifest", { ...island, protocolVersion: "9.0.0" }).ok).toBe(false);
});

it("requires both climate curves and the winter rules", () => {
  for (const field of ["temperature", "humidity", "winter"]) expect(ok("ClimateRules", without(climate, field))).toBe(false);
  expect(ok("ClimateCurve", curve)).toBe(true);
  for (const field of ["mean", "seasonal", "daylight", "harmonics"]) expect(ok("ClimateCurve", without(curve, field))).toBe(false);
});

it("bounds harmonics, cycles and coefficients", () => {
  const h = (cycles: number) => ({ cycles, sin: 106, cos: -106 });
  const accepts = (harmonics: unknown[]) => ok("ClimateCurve", { ...curve, harmonics });
  expect(accepts([])).toBe(true);
  expect(accepts([h(1)])).toBe(true);
  expect(accepts([h(1), h(2)])).toBe(true);
  expect(accepts([h(3)])).toBe(false);
  expect(accepts([h(0)])).toBe(false);
  expect(accepts([h(1), h(1)])).toBe(false);
  expect(accepts([h(1), h(2), h(1)])).toBe(false);
  for (const v of [-1001, 1001]) {
    expect(ok("ClimateCurve", { ...curve, seasonal: v })).toBe(false);
    expect(ok("ClimateCurve", { ...curve, daylight: v })).toBe(false);
    expect(ok("ClimateHarmonic", { cycles: 1, sin: v, cos: 0 })).toBe(false);
    expect(ok("ClimateHarmonic", { cycles: 1, sin: 0, cos: v })).toBe(false);
  }
  for (const [mean, want] of [[-401, false], [-400, true], [500, true]] as const) {
    expect(ok("ClimateCurve", { ...curve, mean })).toBe(want);
  }
  const humidity = climate.humidity as Obj;
  for (const [mean, want] of [[0, true], [1000, true], [1001, false]] as const) {
    expect(ok("ClimateCurve", { ...humidity, mean })).toBe(want);
  }
});

it("bounds every winter rule", () => {
  expect(ok("WinterRules", winter)).toBe(true);
  for (const field of Object.keys(winter)) expect(ok("WinterRules", without(winter, field))).toBe(false);
  const limits: Record<string, [number, number]> = {
    snowAtOrBelowDeciC: [-400, 100],
    meltMmPerDegreeDay: [0, 50],
    meltMmPerSunDay: [0, 100],
    insulationMm: [0, 1000],
    coverDustingMm: [1, 1000],
    coverDeepMm: [1, 10000],
    iceFreezeAtOrBelowDeciC: [-400, 100],
    iceThawAboveDeciC: [-400, 100],
    iceFreezeAfterMs: [1, 43_200_000],
    iceThawAfterMs: [1, 43_200_000],
  };
  for (const [field, [lo, hi]] of Object.entries(limits)) {
    expect(ok("WinterRules", { ...winter, [field]: lo })).toBe(true);
    expect(ok("WinterRules", { ...winter, [field]: hi })).toBe(true);
    expect(ok("WinterRules", { ...winter, [field]: lo - 1 })).toBe(false);
    expect(ok("WinterRules", { ...winter, [field]: hi + 1 })).toBe(false);
  }
  expect(ok("WinterRules", { ...winter, enabled: 1 })).toBe(false);
});

it("requires every species trait and bounds dormancy", () => {
  const species = (manifest.vegetation as { species: Obj[] }).species[0]!;
  expect(ok("SpeciesProfile", species)).toBe(true);
  for (const field of ["dormancy", "deciduous", "bareShadePermille", "lightIndependent"]) {
    expect(ok("SpeciesProfile", without(species, field))).toBe(false);
  }
  expect(ok("SpeciesProfile", { ...species, bareShadePermille: 1001 })).toBe(false);
  const dormancy = species.dormancy as Obj;
  const limits: Record<string, [number, number]> = {
    enterDayLengthPermille: [0, 1000],
    enterAtOrBelowDeciC: [-400, 500],
    wakeAtOrAboveDeciC: [-400, 500],
    wakeAfterMs: [0, 43_200_000],
    frostLimitDeciC: [-400, 500],
    maintenancePermille: [0, 1000],
  };
  for (const [field, [lo, hi]] of Object.entries(limits)) {
    expect(ok("Dormancy", without(dormancy, field))).toBe(false);
    expect(ok("Dormancy", { ...dormancy, [field]: lo })).toBe(true);
    expect(ok("Dormancy", { ...dormancy, [field]: hi })).toBe(true);
    expect(ok("Dormancy", { ...dormancy, [field]: lo - 1 })).toBe(false);
    expect(ok("Dormancy", { ...dormancy, [field]: hi + 1 })).toBe(false);
  }
});

it("bounds snow patches and the snow cover event", () => {
  for (const level of [0, 1, 2, 3]) expect(ok("SnowPatch", patch(8, 12, level))).toBe(level <= 2);
  expect(ok("SnowPatch", patch(-4, 0, 1))).toBe(false);
  expect(ok("SnowPatch", { x: 0, z: 0 })).toBe(false);
  const event = fixtures.WorldEvent["snow-cover-changed"] as unknown as Obj;
  const payload = event.payload as Obj;
  expect(ok("WorldEvent", event)).toBe(true);
  for (const [n, want] of [[0, false], [1, true], [4096, true], [4097, false]] as const) {
    expect(ok("WorldEvent", { ...event, payload: { ...payload, patches: patches(n) } })).toBe(want);
  }
});

it("bounds the snow of a block world", () => {
  const world = fixtures.BlockWorld.tiny as unknown as Obj;
  expect(ok("BlockWorld", world)).toBe(true);
  expect(ok("BlockWorld", { ...world, snow: [patch(0, 0, 1), patch(4, 0, 2)] })).toBe(true);
  expect(ok("BlockWorld", { ...world, snow: [patch(0, 0, 0)] })).toBe(false);
  expect(ok("BlockWorld", { ...world, snow: [patch(0, 0, 3)] })).toBe(false);
  expect(ok("BlockWorld", { ...world, snow: [] })).toBe(false);
  expect(ok("BlockWorld", { ...world, snow: patches(16384, () => 1) })).toBe(true);
  expect(ok("BlockWorld", { ...world, snow: patches(16385, () => 1) })).toBe(false);
});

it("accepts ice edits and optional frozen and bare flags only when true", () => {
  const flow = fixtures.WorldEvent["blocks-changed-flow"] as unknown as Obj;
  const payload = flow.payload as Obj;
  expect(ok("WorldEvent", { ...flow, payload: { ...payload, cause: "ice", changes: [], chunks: [] } })).toBe(true);
  expect(ok("WorldEvent", { ...flow, payload: { ...payload, cause: "melt" } })).toBe(false);

  const body = { id: "wb_pond", kind: "pool", anchor: { x: 1, y: 1, z: 1 }, levelMm: 100, volumeLiters: 125, falls: [] };
  expect(ok("WaterBody", body)).toBe(true);
  expect(ok("WaterBody", { ...body, frozen: true })).toBe(true);
  expect(ok("WaterBody", { ...body, frozen: false })).toBe(false);

  const observed = fixtures.ObservedWater.drawable as unknown as Obj;
  expect(ok("ObservedWater", { ...observed, frozen: true })).toBe(true);
  expect(ok("ObservedWater", { ...observed, frozen: false })).toBe(false);

  const block = { b: { x: 1, y: 1, z: 1 }, material: "grass" };
  for (const snowCover of ["dusting", "deep"]) expect(ok("ObservedBlock", { ...block, snowCover })).toBe(true);
  expect(ok("ObservedBlock", { ...block, snowCover: "none" })).toBe(false);

  const plant = (fixtures.BlockWorld.tiny as unknown as { plants: Obj[] }).plants[0];
  if (plant) {
    expect(ok("PublicPlant", { ...plant, bare: true })).toBe(true);
    expect(ok("PublicPlant", { ...plant, bare: false })).toBe(false);
  }
});

it("accepts the freezing condition", () => {
  for (const c of ["cool_dry", "cool_wet", "warm_dry", "warm_wet", "freezing"]) expect(ok("SeasonalCondition", c)).toBe(true);
  expect(ok("SeasonalCondition", "frozen")).toBe(false);
});

it("requires the lab's snow accounting", () => {
  const water = (fixtures.LabReport["rain-pulse"] as unknown as { water: Obj }).water;
  expect(ok("LabWaterBudget", water)).toBe(true);
  for (const field of ["admittedSnowMl", "excludedSnowMl", "meltMl", "snowMl"]) {
    const doc = without(water, field);
    expect(ok("LabWaterBudget", doc)).toBe(false);
    for (const v of [-1, 0.5, 2 ** 53]) expect(ok("LabWaterBudget", { ...doc, [field]: v })).toBe(false);
  }
  const frame = fixtures.LabFrame["dry-bank"] as unknown as { probe: { sample: { soil: Obj } } };
  const soil = frame.probe.sample.soil;
  expect(ok("LabSoil", soil)).toBe(true);
  for (const field of ["snowMm", "frozen"]) expect(ok("LabSoil", without(soil, field))).toBe(false);
  expect(ok("LabSoil", { ...soil, snowMm: -1 })).toBe(false);
  expect(ok("LabSoil", { ...soil, frozen: 1 })).toBe(false);
});
