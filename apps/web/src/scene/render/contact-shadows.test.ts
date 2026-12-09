import { Group, Mesh, ShaderMaterial, Vector3 } from "three";
import { expect, it, vi } from "vitest";
import bench from "../../../../../assets/source/props/prop.potting_bench.asset.ts";
import { fixture, floor } from "../blocks/test-fixture.ts";
import { compileAsset } from "../pipeline/compile.ts";
import { islandPalette } from "../voxel/palette.ts";
import { AssetLibrary } from "./assets.ts";
import { GroundContacts } from "./contact-shadows.ts";

// Default fixture: origin (-4, -2, -4) m, 0.5 m blocks; the stone floor tops out at y = 0. A plank
// deck over x in [4, 6) tops out at 2.5 (blocks at layer 8).
const { ground } = fixture((set) => {
  floor(set);
  for (let x = 16; x < 20; x++) for (let z = 0; z < 32; z++) set(x, 8, z, "plank");
}, []);

const center = (m: Mesh) => (m.material as ShaderMaterial).uniforms.center!.value as Vector3;
/** The Y of every tile vertex of a patch. */
const tileYs = (m: Mesh) => {
  const a = m.geometry.getAttribute("position");
  return [...new Set(Array.from({ length: a.count }, (_, i) => Math.round(a.getY(i) * 1000) / 1000))];
};

function creature(x: number, y: number, z: number) {
  const entity = new Group();
  const model = new Group();
  entity.add(model);
  for (const [i, name] of ["sole_l", "sole_r"].entries()) {
    const sole = new Group();
    sole.name = name;
    sole.position.set(i / 4, 0, 0);
    model.add(sole);
  }
  entity.position.set(x, y, z);
  return entity;
}

it("rotates the two trestle shadows with the bench, on the block support, and tracks the animated boot soles", () => {
  const asset = compileAsset(bench, islandPalette, "bench.ts", "bench.glb");
  const lib = new AssetLibrary("/");
  vi.spyOn(lib, "definition").mockReturnValue(asset.definition);
  const contacts = new GroundContacts(lib);
  contacts.setGround(ground, [{ id: "scn_000001", x: 1, y: 0, z: 3, rotation: 1, assetId: bench.assetId }]);
  const trestles = [...contacts.group.children] as Mesh[];
  expect(trestles.map((m) => center(m).toArray())).toEqual([[1, 0, 3.5], [1, 0, 2.5]]);
  // Each patch lies on the exposed stone top, just above it.
  for (const m of trestles) expect(tileYs(m)).toEqual([0.002]);
  const entity = creature(2, 0, 4);
  contacts.update([entity]);
  const [left, right] = contacts.group.children.slice(trestles.length) as Mesh[];
  expect(center(left!).toArray()).toEqual([2, 0, 4]);
  expect(center(right!).toArray()).toEqual([2.25, 0, 4]);
  entity.children[0]!.getObjectByName("sole_r")!.position.y = 0.2;
  contacts.update([entity]);
  expect(center(right!).y).toBeCloseTo(0.2);
  expect(tileYs(right!)).toEqual([0.002]);
  contacts.update([]);
  expect([left!.visible, right!.visible]).toEqual([false, false]);
  expect(trestles.every((m) => m.visible)).toBe(true);
  contacts.dispose();
});

it("projects boot contacts onto the support at the creature's elevation: under the deck, then on it", () => {
  const contacts = new GroundContacts(new AssetLibrary("/"));
  contacts.setGround(ground, []);
  contacts.update([creature(4.9, 0, 2)]);
  const feet = (contacts.group.children as Mesh[]).filter((m) => m.visible);
  expect(feet).toHaveLength(2);
  for (const m of feet) expect(tileYs(m)).toEqual([0.002]);
  contacts.update([creature(4.9, 2.5, 2)]);
  for (const m of feet) expect(tileYs(m)).toEqual([2.502]);
  contacts.dispose();
});

it("draws no contact until a verified ground is set, then re-projects on a new one", () => {
  const contacts = new GroundContacts(new AssetLibrary("/"));
  contacts.update([creature(2, 0, 2)]);
  expect((contacts.group.children as Mesh[]).filter((m) => m.visible)).toEqual([]);
  contacts.setGround(ground, []);
  contacts.update([creature(2, 0, 2)]);
  expect((contacts.group.children as Mesh[]).filter((m) => m.visible)).toHaveLength(2);
  contacts.dispose();
});

it("gives every creature its own foot contacts", () => {
  const contacts = new GroundContacts(new AssetLibrary("/"));
  contacts.setGround(ground, []);
  const visibleFeet = () => (contacts.group.children as Mesh[]).filter((m) => m.visible).map((m) => center(m).x).sort((a, b) => a - b);
  contacts.update([creature(2, 0, 0), creature(6, 0, 0)]);
  expect(visibleFeet()).toEqual([2, 2.25, 6, 6.25]);
  contacts.update([creature(3, 0, 0)]);
  expect(visibleFeet()).toEqual([3, 3.25]);
  contacts.dispose();
});
