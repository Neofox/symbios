import { Group, Mesh, ShaderMaterial, Vector3 } from "three";
import { expect, it, vi } from "vitest";
import bench from "../../../../../assets/source/props/prop.potting_bench.asset.ts";
import { editFixture, fixture, floor } from "../blocks/test-fixture.ts";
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
  contacts.trackFeet([entity]);
  const [left, right] = contacts.group.children.slice(trestles.length) as Mesh[];
  expect(center(left!).toArray()).toEqual([2, 0, 4]);
  expect(center(right!).toArray()).toEqual([2.25, 0, 4]);
  entity.children[0]!.getObjectByName("sole_r")!.position.y = 0.2;
  contacts.trackFeet([entity]);
  expect(center(right!).y).toBeCloseTo(0.2);
  expect(tileYs(right!)).toEqual([0.002]);
  contacts.trackFeet([]);
  expect([left!.visible, right!.visible]).toEqual([false, false]);
  expect(trestles.every((m) => m.visible)).toBe(true);
  contacts.dispose();
});

it("projects boot contacts onto the support at the creature's elevation: under the deck, then on it", () => {
  const contacts = new GroundContacts(new AssetLibrary("/"));
  contacts.setGround(ground, []);
  contacts.trackFeet([creature(4.9, 0, 2)]);
  const feet = (contacts.group.children as Mesh[]).filter((m) => m.visible);
  expect(feet).toHaveLength(2);
  for (const m of feet) expect(tileYs(m)).toEqual([0.002]);
  contacts.trackFeet([creature(4.9, 2.5, 2)]);
  for (const m of feet) expect(tileYs(m)).toEqual([2.502]);
  contacts.dispose();
});

it("draws no contact until a verified ground is set, then re-projects on a new one", () => {
  const contacts = new GroundContacts(new AssetLibrary("/"));
  contacts.trackFeet([creature(2, 0, 2)]);
  expect((contacts.group.children as Mesh[]).filter((m) => m.visible)).toEqual([]);
  contacts.setGround(ground, []);
  contacts.trackFeet([creature(2, 0, 2)]);
  expect((contacts.group.children as Mesh[]).filter((m) => m.visible)).toHaveLength(2);
  contacts.dispose();
});

it("gives every creature its own foot contacts", () => {
  const contacts = new GroundContacts(new AssetLibrary("/"));
  contacts.setGround(ground, []);
  const visibleFeet = () => (contacts.group.children as Mesh[]).filter((m) => m.visible).map((m) => center(m).x).sort((a, b) => a - b);
  contacts.trackFeet([creature(2, 0, 0), creature(6, 0, 0)]);
  expect(visibleFeet()).toEqual([2, 2.25, 6, 6.25]);
  contacts.trackFeet([creature(3, 0, 0)]);
  expect(visibleFeet()).toEqual([3, 3.25]);
  contacts.dispose();
});

it("update re-lays only patches over changed chunks and drops a cleared prop's patches", () => {
  const asset = compileAsset(bench, islandPalette, "bench.ts", "bench.glb");
  const lib = new AssetLibrary("/");
  vi.spyOn(lib, "definition").mockReturnValue(asset.definition);
  // A stone floor only (2 x 2 x 2 chunks of 16 blocks): one bench over each of chunk columns
  // (0, 0), (1, 1) and (1, 0).
  const f = fixture(floor, []);
  const at = (id: string, x: number, z: number) => ({ id, x, y: 0, z, rotation: 0, assetId: bench.assetId });
  const props = [at("scn_000001", 0, 0), at("scn_000002", 8, 8), at("scn_000003", 8, 0)];
  const contacts = new GroundContacts(lib);
  contacts.setGround(f.ground, props);
  const before = [...contacts.group.children] as Mesh[];
  expect(before).toHaveLength(6);
  const freed = new Set<Mesh>();
  for (const m of before) m.geometry.addEventListener("dispose", () => freed.add(m));
  // A creature's boots beside the first bench.
  const boots = creature(0, 0, 1);
  contacts.trackFeet([boots]);
  const feet = (contacts.group.children as Mesh[]).filter((m) => !before.includes(m));
  expect(feet).toHaveLength(2);
  for (const m of feet) expect(tileYs(m)).toEqual([0.002]);

  // Dig the top stone layer under the first bench and the boots: chunk 0 changes, nothing else.
  const writes: { pos: { x: number; y: number; z: number }; to: string }[] = [];
  for (let x = 6; x <= 10; x++) for (let z = 7; z <= 10; z++) writes.push({ pos: { x, y: 3, z }, to: "air" });
  const { pub, ground } = editFixture(f, writes);
  expect(pub.changedChunks).toEqual([0]);
  // The edit also clears the third bench.
  const after = props.map((p) => (p.id === "scn_000003" ? { ...p, cleared: true } : p));
  contacts.update(ground, after, pub.changedChunks);

  const statics = (contacts.group.children as Mesh[]).filter((m) => !feet.includes(m));
  const relaid = statics.filter((m) => !before.includes(m));
  // The props in changed chunks: one bench, two trestles.
  expect(relaid).toHaveLength(2);
  // Every other patch is the same object; the cleared bench's are gone.
  expect(statics.filter((m) => before.includes(m))).toEqual(before.slice(2, 4));
  expect([...freed]).toEqual([...before.slice(0, 2), ...before.slice(4)]);
  // Laid on the edited ground, as a fresh lay of that bench would be.
  const positions = (m: Mesh) => Array.from(m.geometry.getAttribute("position").array);
  const fresh = new GroundContacts(lib);
  fresh.setGround(ground, [props[0]!]);
  expect(relaid.map(positions)).toEqual((fresh.group.children as Mesh[]).map(positions));
  expect(relaid.map(positions)).not.toEqual(before.slice(0, 2).map(positions));
  // The boot contacts re-project onto the new ground at their next placement.
  contacts.trackFeet([boots]);
  expect(feet.flatMap(tileYs)).toContain(-0.498);
  fresh.dispose();
  contacts.dispose();
});
