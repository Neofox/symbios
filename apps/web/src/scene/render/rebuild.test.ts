import { type InstancedMesh, Matrix4, Vector3 } from "three";
import { expect, it } from "vitest";
import type { Brought } from "../restoring.ts";
import { MOMENT, Rebuild, type Stand } from "./rebuild.ts";

const stand: Stand = { at: new Vector3(91.5, 5, 60.5), half: 1.4, high: 8 };
const moment = (age: number, done = true): Brought => ({ key: "7 brought", entityId: "ent_lighthouse", done, age });
/** The place and the size of each cube that is seen. */
function seen(mesh: InstancedMesh): { at: Vector3; size: number }[] {
  const m = new Matrix4(), out: { at: Vector3; size: number }[] = [];
  for (let i = 0; i < mesh.count; i++) {
    mesh.getMatrixAt(i, m);
    const size = new Vector3().setFromMatrixScale(m).x;
    if (size > 0.01) out.push({ at: new Vector3().setFromMatrixPosition(m), size });
  }
  return out;
}
const parts = (r: Rebuild) => r.group.children.map((c) => seen(c as InstancedMesh));

it("raises dust from the ground to the top and lets blocks hop, and is over after a moment", () => {
  const r = new Rebuild();
  r.update([moment(0.5)], () => stand);
  const [blocks, dust] = parts(r);
  expect(r.group.visible).toBe(true);
  expect(blocks!.length).toBeGreaterThan(8);
  expect(Math.max(...blocks!.map((b) => b.at.y))).toBeGreaterThan(6);
  expect(Math.max(...dust!.map((d) => d.at.y))).toBeGreaterThan(10);
  expect(Math.min(...dust!.map((d) => d.at.y))).toBeLessThan(6);
  for (const { at } of [...blocks!, ...dust!]) expect(Math.hypot(at.x - 91.5, at.z - 60.5)).toBeLessThan(3.2);
  r.update([moment(MOMENT)], () => stand);
  expect(r.group.visible).toBe(false);
  r.update([moment(MOMENT - 0.01)], () => stand);
  expect(parts(r).flat()).toEqual([]);
});

it("is small when something was only brought, and nothing for a thing that is not there", () => {
  const r = new Rebuild();
  r.update([moment(0.5, false)], () => stand);
  expect(parts(r)[0]!.length).toBeLessThan(6);
  expect(Math.max(...parts(r)[1]!.map((d) => d.at.y))).toBeLessThan(7);
  r.update([moment(0.5)], () => undefined);
  expect(r.group.visible).toBe(false);
});

it("shows a stage that is done rather than what was brought right after it", () => {
  const r = new Rebuild();
  r.update([moment(1), { ...moment(0.4, false), key: "8 brought" }], () => stand);
  expect(Math.max(...parts(r)[1]!.map((d) => d.at.y))).toBeGreaterThan(9);
});

it("shows only the dust to somebody who asks for less motion", () => {
  const r = new Rebuild(false);
  r.update([moment(0.5)], () => stand);
  expect(parts(r)[0]).toEqual([]);
  expect(parts(r)[1]!.length).toBeGreaterThan(8);
});
