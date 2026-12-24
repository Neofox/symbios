import { expect, it } from "vitest";
import island from "../../../worlds/island/manifest.json" with { type: "json" };
import { validFixtures as fixtures } from "../src/generated/fixtures.ts";
import { parse, parseJSON, validate } from "../src/index.ts";

it("requires protocol 9 and an explicit workshop even in a barren world", () => {
  expect(parse("WorldManifest", island).protocolVersion).toBe("10.4.0");
  expect(validate("WorldManifest", { ...island, protocolVersion: "8.0.0" }).ok).toBe(false);
  const { workshop, ...rest } = parse("WorldManifest", island);
  expect(validate("WorldManifest", rest).ok).toBe(false);
  expect(validate("WorkshopRules", { items: [], tools: [], stations: [], objects: [] }).ok).toBe(true);
  // Only fishing and what food becomes may be left out: a world needs no rods, and in some nothing goes off.
  for (const field of Object.keys(workshop).filter((k) => k !== "fishing" && k !== "spoiled")) {
    expect(validate("WorkshopRules", { ...workshop, [field]: undefined }).ok).toBe(false);
  }
});

it("round-trips work, planting, finite water, public inspection and exact pickup identity", () => {
  for (const [name, cases] of [
    ["ActionCommand", ["load", "collect", "draw", "plant", "irrigate"]],
    ["Entity", ["ready-kiln"]],
    ["WorldEvent", ["inspection", "station-ready", "water-drawn"]],
    ["WorkshopRules", ["kiln"]],
    ["WorkshopView", ["local"]],
  ] as const) {
    for (const key of cases) {
      const value = fixtures[name][key];
      expect(parseJSON(name, JSON.stringify(value))).toEqual(value);
    }
  }
});

it("requires one target for each gather, drink and irrigation", () => {
  const targetEntityId = "ent_000002";
  const cell = { x: 8, y: 2, z: 10 };
  const source = { bodyId: "wb_pond", cell };
  for (const [kind, targets] of [
    ["gather", [{ targetEntityId }, { sceneryId: "scn_000001" }, { source }]],
    ["drink", [{ targetEntityId }, { itemType: "material.water" }, { source }]],
    ["water", [{ targetEntityId }, { cell }]],
  ] as const) {
    const accepts = (fields: object) => validate("ActionParams", { kind, ...fields }).ok;
    expect(accepts({})).toBe(false);
    for (const target of targets) {
      expect(accepts(target)).toBe(true);
      for (const other of targets) {
        if (target !== other) expect(accepts({ ...target, ...other })).toBe(false);
      }
    }
  }
  expect(validate("WaterSource", { cell }).ok).toBe(false);
  expect(validate("WaterSource", { bodyId: "wb_pond" }).ok).toBe(false);
});

it("bounds recipe sides, work time, processing time and the number of recipes", () => {
  const recipe = island.recipes[0]!;
  const accepts = (changes: object) => validate("Recipe", { ...recipe, ...changes }).ok;
  for (const field of ["inputs", "outputs"] as const) {
    for (const n of [0, 1, 8, 9]) {
      expect(accepts({ [field]: Array(n).fill(recipe[field][0]) })).toBe(n >= 1 && n <= 8);
    }
  }
  expect(accepts({ durationMillis: 0 })).toBe(false);
  expect(accepts({ durationMillis: 1, processMillis: 43200000 })).toBe(true);
  for (const processMillis of [0, 43200001]) expect(accepts({ processMillis })).toBe(false);
  for (const n of [256, 257]) {
    expect(validate("WorldManifest", { ...island, recipes: Array(n).fill(recipe) }).ok).toBe(n === 256);
  }
});

it("bounds each catalog and the corresponding lists in local offers", () => {
  const rules = fixtures.WorkshopRules.kiln!;
  const view = fixtures.WorkshopView.local!;
  for (const [field, limit] of [["items", 256], ["tools", 16], ["stations", 32], ["objects", 96]] as const) {
    const accepts = (n: number) => validate("WorkshopRules", { ...rules, [field]: Array(n).fill(rules[field][0]) }).ok;
    expect(accepts(limit)).toBe(true);
    expect(accepts(limit + 1)).toBe(false);
  }
  for (const [field, limit] of [["recipes", 128], ["pickups", 32], ["tools", 16], ["objects", 64]] as const) {
    const accepts = (n: number) => validate("WorkshopView", { ...view, [field]: Array(n).fill(view[field][0]) }).ok;
    expect(accepts(limit)).toBe(true);
    expect(accepts(limit + 1)).toBe(false);
  }
  const offer = view.recipes[0]!;
  const ids = Array.from({ length: 33 }, (_, i) => "ent_100" + i);
  expect(validate("RecipeOffer", { ...offer, stationEntityIds: ids.slice(0, 32) }).ok).toBe(true);
  expect(validate("RecipeOffer", { ...offer, stationEntityIds: ids }).ok).toBe(false);
});

it("checks recipe refinements, carried slots, work light and transfer counters", () => {
  const recipe = fixtures.Recipe["brick-firing"]!;
  const body = fixtures.Observation["local-conditions"]!.self.body;
  const blocks = fixtures.Observation["local-conditions"]!.blocks;
  for (const n of [64, 65]) {
    expect(validate("Inventory", { capacity: n, items: [] }).ok).toBe(n === 64);
    expect(validate("CreatureBody", { ...body, carryCapacity: n }).ok).toBe(n === 64);
    const placeable = Array.from({ length: n }, (_, i) => "block.stone_" + i);
    expect(validate("ObservedBlocks", { ...blocks, placeable }).ok).toBe(n === 64);
  }
  for (const n of [-1, 0, 1000, 1001]) {
    expect(validate("Recipe", { ...recipe, minLightPermille: n }).ok).toBe(n >= 0 && n <= 1000);
    expect(validate("WorkshopView", { ...fixtures.WorkshopView.local, lightPermille: n }).ok).toBe(n >= 0 && n <= 1000);
  }
  for (const [name, budget, fields] of [
    ["LabVegetationBudget", fixtures.LabVegetationBudget.sown!, ["addedMass", "addedNutrients"]],
    ["LabWaterBudget", fixtures.LabReport["rain-pulse"]!.water,
      ["openingCarriedMl", "carriedMl", "drawnMl", "consumedMl", "irrigatedMl"]],
  ] as const) {
    for (const field of fields) {
      for (const invalid of [undefined, -1, 0.5, 2 ** 53]) {
        expect(validate(name, { ...budget, [field]: invalid }).ok).toBe(false);
      }
    }
  }
});
