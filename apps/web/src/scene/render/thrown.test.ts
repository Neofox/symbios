import type { AnimalPrey } from "@symbios/contracts";
import { Mesh, Vector3 } from "three";
import { describe, expect, it } from "vitest";
import { biteOf, flightAt, flightSeconds, inMouth, Thrown } from "./thrown.ts";

const paw = new Vector3(0, 0.8, 0), spot = { x: 3, y: 0, z: 4 };
const prey: AnimalPrey = { itemType: "material.twig", position: spot };

describe("a throw", () => {
  it("leaves the paw, goes over the straight way, and lies where the world says", () => {
    const at = new Vector3(), lasts = flightSeconds(5);
    flightAt(paw, spot, 0, at);
    expect(at.toArray()).toEqual([0, 0.8, 0]);
    flightAt(paw, spot, lasts / 2, at);
    expect(at.x).toBeCloseTo(1.5);
    expect(at.y).toBeGreaterThan(1.2);
    expect(flightAt(paw, spot, lasts + 0.1, at).lies).toBe(false);
    expect(at.y).toBeGreaterThan(0.02);
    const end = flightAt(paw, spot, lasts + 1, at);
    expect(at.toArray()).toEqual([3, 0, 4]);
    expect(end.lies).toBe(true);
    // It comes down the right way up.
    expect(Number.isInteger(end.turns)).toBe(true);
  });

  it("takes longer the farther it is, and never a second", () => {
    expect(flightSeconds(7)).toBeGreaterThan(flightSeconds(1));
    expect(flightSeconds(40)).toBeLessThan(1);
  });
});

it("holds a stick across its mouth and makes a pine cone small enough for it", () => {
  const box = (x: number, y: number, z: number) => ({ min: { x: -x / 2, y: 0, z: -z / 2 }, max: { x: x / 2, y, z: z / 2 } });
  expect(inMouth(box(0.1875, 0.125, 0.5625))).toMatchObject({ turn: "y" });
  expect(inMouth(box(0.4375, 0.625, 0.0625)).turn).toBe("z");
  expect(inMouth(box(0.5, 0.375, 0.25)).turn).toBe("none");
  expect(inMouth(box(0.375, 0.375, 0.375)).scale).toBeLessThan(0.65);
  for (const size of [box(2, 0.1, 0.1), box(0.1875, 0.125, 0.5625)]) {
    const { scale } = inMouth(size);
    expect(Math.max(size.max.x - size.min.x, size.max.z - size.min.z) * scale).toBeLessThan(0.75);
  }
});

describe("what lies there for an animal", () => {
  const made = () => new Thrown(async (slug) => biteOf(slug));
  const shown = (t: Thrown) => t.group.children.filter((o) => o.visible);
  const loaded = () => new Promise((done) => setTimeout(done));

  it("flies from the paw in the world's time, lies, and is gone when the world has it no longer", async () => {
    const t = made();
    t.update(prey, 1000, 0.016, () => paw, undefined);
    await loaded();
    t.update(prey, 1000, 0.016, undefined, undefined);
    expect(shown(t)[0]!.position.toArray()).toEqual([0, 0.8, 0]);
    // A lab that stands still holds it in the air.
    t.update(prey, 1200, 0, undefined, undefined);
    const held = shown(t)[0]!.position.clone();
    t.update(prey, 1200, 0, undefined, undefined);
    expect(shown(t)[0]!.position).toEqual(held);
    expect(held.y).toBeGreaterThan(0.8);
    t.update(prey, 3000, 0.016, undefined, undefined);
    expect(shown(t)[0]!.position.toArray()).toEqual([3, 0, 4]);
    expect(t.update(undefined, 3100, 0.016, undefined, undefined)).toBe(true);
    expect(shown(t)).toEqual([]);
  });

  it("lies there at once for whoever comes late, and after a seek", async () => {
    const t = made();
    t.update(prey, 1000, 0.016, undefined, undefined);
    await loaded();
    t.update(prey, 1010, 0.016, undefined, undefined);
    expect(shown(t)[0]!.position.toArray()).toEqual([3, 0, 4]);
    const other = made();
    other.update(prey, 1000, 0.016, () => paw, undefined);
    await loaded();
    other.settle();
    other.update(prey, 1010, 0.016, undefined, undefined);
    expect(shown(other)[0]!.position.toArray()).toEqual([3, 0, 4]);
  });

  it("is before the nose of one that eats, and gets less", async () => {
    const t = made(), nose = new Vector3(3.2, 0, 4.6);
    t.update({ ...prey, itemType: "food.bread" }, 1000, 0.016, undefined, undefined);
    await loaded();
    for (let i = 0; i < 20; i++) t.update({ ...prey, itemType: "food.bread" }, 1000 + i * 100, 0.1, undefined, nose);
    const [food] = shown(t);
    expect(food!.position.distanceTo(nose)).toBeLessThan(0.01);
    expect(food!.scale.x).toBeLessThan(0.7);
    expect(food!.scale.x).toBeGreaterThan(0.2);
  });

  it("goes from its mouth into a paw, and is then gone", async () => {
    const t = made(), mouth = new Vector3(1, 0.5, 0);
    t.give("curio.shell", mouth, 5000);
    await loaded();
    t.handOver(5000, paw);
    expect(shown(t)[0]!.position.x).toBeCloseTo(1);
    t.handOver(5300, paw);
    expect(shown(t)[0]!.position.x).toBeLessThan(0.4);
    t.handOver(5500, paw);
    expect(t.group.children).toEqual([]);
  });
});

it("has a bite for food that has no model, each of its own colour and small", () => {
  const colour = (slug: string) => [...(biteOf(slug).geometry.getAttribute("color").array as Float32Array)].slice(0, 3).join();
  expect(colour("food.bread")).not.toBe(colour("food.apple"));
  expect(biteOf("food.bread").geometry).toBe(biteOf("food.bread").geometry);
  const mesh = biteOf("food.whatever");
  expect(mesh).toBeInstanceOf(Mesh);
  mesh.geometry.computeBoundingBox();
  expect(mesh.geometry.boundingBox!.min.y).toBeCloseTo(0);
  expect(mesh.geometry.boundingBox!.max.x).toBeLessThan(0.2);
});
