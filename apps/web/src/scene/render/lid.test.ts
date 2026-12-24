import { Group, Object3D } from "three";
import { expect, it } from "vitest";
import { Lid } from "./lid.ts";

function chest() {
  const model = new Group(), lid = new Object3D(), contents = new Object3D();
  lid.name = "lid";
  contents.name = "contents";
  model.add(lid, contents);
  return { lid: Lid.of(model)!, up: () => (-lid.rotation.x * 180) / Math.PI, contents };
}

it("opens while somebody is at it, waits for a second pawful and falls shut", () => {
  const { lid, up, contents } = chest();
  const run = (busy: boolean, seconds: number) => { for (let t = 0; t < seconds; t += 0.05) lid.update(busy, true, 0.05, false); };
  expect(lid.update(false, true, 0.05, true)).toBe(false);
  expect(up()).toBeCloseTo(0);
  expect(contents.visible).toBe(false);
  run(true, 0.15);
  expect(up()).toBeGreaterThan(5);
  run(true, 1);
  expect(up()).toBeCloseTo(68);
  expect(contents.visible).toBe(true);
  run(false, 0.5);
  expect(up()).toBeCloseTo(68);
  run(false, 1);
  expect(Math.abs(up())).toBeLessThan(1e-9);
  expect(contents.visible).toBe(false);
});

it("shows nothing in an empty chest, and is where it belongs at once after a seek", () => {
  const { lid, up, contents } = chest();
  expect(lid.update(true, false, 0, true)).toBe(true);
  expect(up()).toBeCloseTo(68);
  expect(contents.visible).toBe(false);
  // A paused world holds it.
  expect(lid.update(true, false, 0, false)).toBe(false);
  lid.update(false, false, 0, true);
  expect(Math.abs(up())).toBeLessThan(1e-9);
});

it("is on no model without a lid", () => {
  expect(Lid.of(new Group())).toBeUndefined();
});
