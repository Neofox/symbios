import { expect, it } from "vitest";
import island from "../../../worlds/island/manifest.json" with { type: "json" };
import fieldlab from "../../../worlds/fieldlab/manifest.json" with { type: "json" };
import ridge from "../../../contracts/v1/fixtures/valid/GeologyConfig/ridge.json" with { type: "json" };
import berry from "../../../contracts/v1/fixtures/valid/ObservedEntity/berry.json" with { type: "json" };
import supply from "../../../contracts/v1/fixtures/valid/ResourceSupply/driftwood.json" with { type: "json" };
import conflict from "../../../tests/contracts/testdata/GeologyConfig/fixed-surface-in-region.json" with { type: "json" };
import { parse, validate, validateGeologySurfaces } from "../src/index.ts";

it("accepts both installed manifests and keeps hand-built worlds valid", () => {
  expect(parse("WorldManifest", island).protocolVersion).toBe("10.2.0");
  for (const source of [island, fieldlab]) {
    const { actions, geology, resourceSupplies, ...rest } = parse("WorldManifest", source);
    expect(actions.find(a => a.kind === "gather")?.target).toBe(source === island ? "entity_scenery_or_source" : "entity_or_scenery");
    expect(actions.find(a => a.kind === "clear")?.target).toBe("scenery");
    expect(validate("WorldManifest", { actions, ...rest }).ok).toBe(true);
    expect(validate("WorldManifest", { ...source, protocolVersion: "8.0.0" }).ok).toBe(false);
  }
});

it("bounds the ordered geology rules in the manifest", () => {
  const accepts = (geology: unknown) => validate("WorldManifest", { ...fieldlab, geology }).ok;
  expect(accepts(ridge)).toBe(true);
  const region = ridge.regions[0]!;
  const deposit = ridge.deposits[0]!;
  const layer = region.layers[0]!;
  for (const override of [
    { regions: [] },
    { regions: Array(65).fill(region) },
    { regions: [{ ...region, surfaces: [] }] },
    { regions: [{ ...region, layers: Array(17).fill(layer) }] },
    { regions: [{ ...region, layers: [{ ...layer, minThickness: 1.5 }] }] },
    { deposits: Array(33).fill(deposit) },
    { deposits: [{ ...deposit, hosts: [] }] },
    { deposits: [{ ...deposit, hosts: Array(17).fill("stone") }] },
    { protected: Array(257).fill(ridge.protected[0]) },
  ]) expect(accepts({ ...ridge, ...override }), JSON.stringify(override)).toBe(false);
});

it("limits deposit work and requires block material names", () => {
  const rule = ridge.deposits[0]!;
  const accepts = (change: object) => validate("WorldManifest", {
    ...fieldlab, geology: { ...ridge, deposits: [{ ...rule, ...change }] },
  }).ok;
  expect(accepts({ maxDepth: 1024, count: 1024, maxSize: 1024, attempts: 4096 })).toBe(true);
  for (const change of [
    { material: "block.coal" }, { minDepth: -1 }, { maxDepth: 1025 }, { count: 0 }, { count: 1025 },
    { minSize: 0 }, { maxSize: 1025 }, { exposedCount: 1025 }, { attempts: 0 }, { attempts: 4097 },
  ]) expect(accepts(change), JSON.stringify(change)).toBe(false);
});

it("bounds supply duration and count without duplicating the resource quantity", () => {
  const accepts = (resourceSupplies: unknown[]) => validate("WorldManifest", { ...fieldlab, resourceSupplies }).ok;
  expect(accepts(Array(64).fill(supply))).toBe(true);
  expect(accepts(Array(65).fill(supply))).toBe(false);
  for (const durationMillis of [0, 1, 60000, 60001]) {
    expect(accepts([{ ...supply, durationMillis }])).toBe(durationMillis === 1 || durationMillis === 60000);
  }
  expect(accepts([{ ...supply, quantity: 1 }])).toBe(false);
});

it("exposes at most eight named plant products and hides exact resource stock", () => {
  const products = Array(8).fill(berry.products[0]);
  expect(validate("ObservedEntity", { ...berry, products }).ok).toBe(true);
  expect(validate("ObservedEntity", { ...berry, products: [...products, berry.products[0]] }).ok).toBe(false);
  expect(validate("ObservedEntity", { ...berry, resource: { ...berry.resource, quantity: 1 } }).ok).toBe(false);
});

it.each(["fixedSurfaces", "outcropSurfaces"] as const)("requires 0–64 unique material slugs in %s", field => {
  const { [field]: omitted, ...rest } = ridge;
  expect(omitted).toBeDefined();
  expect(validate("GeologyConfig", rest).ok).toBe(false);
  const names = Array.from({ length: 65 }, (_, i) => `rock_${i}`);
  const accepts = (values: string[]) => validate("GeologyConfig", { ...rest, [field]: values }).ok;
  expect(accepts([])).toBe(true);
  expect(accepts(names.slice(0, 64))).toBe(true);
  for (const bad of [names, ["rock", "rock"], ["block.rock"]]) expect(accepts(bad)).toBe(false);
});

it("checks the material table and disjoint fixed surfaces after schema validation", () => {
  const check = (geology: unknown) => validateGeologySurfaces(parse("WorldManifest", { ...island, geology }));
  expect(() => check(ridge)).not.toThrow();
  expect(() => check(conflict)).toThrow(/ridge.*path/);
  expect(() => check({ ...ridge, fixedSurfaces: ["limestone"] })).toThrow(/ridge\.coal.*limestone/);
  expect(() => check({ ...ridge, fixedSurfaces: ["path"], outcropSurfaces: ["path"] })).toThrow(/outcropSurfaces.*path/);
  for (const field of ["fixedSurfaces", "outcropSurfaces"]) {
    for (const name of ["unknown", "water", "plank"]) {
      expect(() => check({ ...ridge, [field]: [name] })).toThrow(new RegExp(`${field}.*${name}`));
    }
  }
});
