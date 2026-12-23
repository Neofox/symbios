import { readFileSync } from "node:fs";
import { expect, it } from "vitest";
import { validFixtures } from "../src/generated/fixtures.ts";
import { validatePlantEdits } from "../src/blocks.ts";
import { validate } from "../src/validate.ts";

it("W4 boundary accepts a barren manifest only at protocol 9", () => {
  const vegetation = { species: [], founders: [], seedLots: [] };
  const manifest = { ...validFixtures.WorldManifest.island, protocolVersion: "9.6.0", vegetation };
  expect(validate("WorldManifest", manifest).ok).toBe(true);
  expect(validate("WorldManifest", { ...manifest, protocolVersion: "8.0.0" }).ok).toBe(false);
  for (const field of Object.keys(vegetation)) {
    expect(validate("VegetationConfig", { ...vegetation, [field]: undefined }).ok).toBe(false);
  }
});

it("W4 boundary preserves canonical IDs", () => {
  for (const name of ["SceneryId", "PlantKey"] as const) {
    const accepted = ["scn_999999", "scn_01000000", "scn_1000000", "scn_1000000000000000"]
      .filter(id => validate(name, id).ok);
    expect(accepted).toEqual(["scn_999999","scn_1000000"]);
    expect(validate(name, "scn_999999999999999").ok).toBe(true);
  }
});

it("a decision can name every scenery ID the world can give", () => {
  const draft = JSON.parse(readFileSync(new URL("../../../contracts/v1/decision-draft.schema.json", import.meta.url), "utf8"));
  const common = JSON.parse(readFileSync(new URL("../../../contracts/v1/common.schema.json", import.meta.url), "utf8"));
  expect(draft.$defs.DraftAction.properties.sceneryId.pattern).toBe(common.$defs.SceneryId.pattern);
});

it("W4 boundary accepts an empty bed and bounded edits with mixed owners", () => {
  const support = { x: 1, y: 2, z: 3 };
  expect(validate("LabVegetationProbe", { support, cohorts: [], litterMass: 0, litterNutrients: 0 }).ok).toBe(true);
  const edits = { part: 0, parts: 1, upserts: [], removed: ["ent_abc", "scn_999999", "scn_1000000", "scn_999999999999999"] };
  expect(validate("PlantEdits", edits).ok).toBe(true);
  const plant = { ownerId: "ent_abc", species: "berry", support, assetId: "flora.berry", stage: "young",
    condition: "healthy", width: 1, depth: 1, height: 1, rotation: 0, products: [] };
  expect(validate("PublicPlant", plant).ok).toBe(true);
  expect(validate("PlantEdits", { ...edits, removed: [], upserts: Array(65).fill(plant) }).ok).toBe(false);
  expect(validate("PlantProduct", { itemType: "food.berry", fill: "full", stock: 1 }).ok).toBe(false);
});

it("W4 boundary checks combined limits and numeric order after decoding", () => {
  const edits = validFixtures.PlantEdits.mixed!;
  expect(() => validatePlantEdits(edits)).not.toThrow();
  const removed = Array.from({ length: 64 }, (_, i) => "scn_" + String(i).padStart(6, "0"));
  for (const ids of [removed, ["scn_1000000", "scn_999999"], ["ent_abc"],
    ["scn_000001", "scn_000001"], ["scn_000001", "ent_def"]]) {
    expect(() => validatePlantEdits({ ...edits, removed: ids })).toThrow();
  }
  expect(() => validatePlantEdits({ ...edits, upserts: [], removed })).not.toThrow();
  expect(() => validatePlantEdits({ ...edits, part: 1 })).toThrow();
  expect(() => validatePlantEdits({ ...edits, upserts: [], removed: [] })).toThrow();
});
