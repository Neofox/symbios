import { Matrix4, Vector3 } from "three";
import { expect, it } from "vitest";
import type { Done } from "../deeds.ts";
import { Hearts, HEARTS, MOST } from "./hearts.ts";

const did = (deed: Done["deed"], key = deed as string, age = 0): Done => ({ key, animalId: "ent_000210", deed, age });
const over = (_: string, out: Vector3) => out.set(1, 2, 3);
const heights = (h: Hearts) => Array.from({ length: h.mesh.count }, (_, i) => {
  const m = new Matrix4();
  h.mesh.getMatrixAt(i, m);
  return new Vector3().setFromMatrixPosition(m).y;
});

it("lets hearts rise for a good deed, one after the other and once for each", () => {
  const h = new Hearts();
  for (let i = 0; i < 5; i++) h.follow([did("enjoyed")], over);
  expect(h.size).toBe(HEARTS.enjoyed);
  h.update(0.05, 0);
  expect(h.mesh.count).toBe(1);
  h.update(0.6, 0);
  expect(h.mesh.count).toBe(HEARTS.enjoyed);
  const first = heights(h)[0]!;
  h.update(0.3, 0);
  expect(heights(h)[0]).toBeGreaterThan(first);
  h.update(3, 0);
  expect(h.size).toBe(0);
  expect(h.mesh.visible).toBe(false);
});

it("has none for a bark, for what is long over, or for an animal that is not there", () => {
  const h = new Hearts();
  h.follow([did("barked"), did("flinched"), did("enjoyed", "old", 2)], over);
  h.follow([did("fetched", "gone")], () => undefined);
  expect(h.size).toBe(0);
  // Once it is drawn, it may still come.
  h.follow([did("fetched", "gone")], over);
  expect(h.size).toBe(HEARTS.fetched);
});

it("makes most of the day on which it grew closer, and never too many", () => {
  expect(HEARTS.grew_closer).toBeGreaterThan(HEARTS.enjoyed!);
  const h = new Hearts();
  for (let i = 0; i < 20; i++) h.follow([did("grew_closer", String(i))], over);
  expect(h.size).toBe(MOST);
});
