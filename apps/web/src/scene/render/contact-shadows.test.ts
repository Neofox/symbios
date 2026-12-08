import { Group, Mesh, ShaderMaterial, Vector3 } from "three";
import { expect, it, vi } from "vitest";
import island from "../../../../../assets/source/terrain/island.terrain.ts";
import bench from "../../../../../assets/source/props/prop.potting_bench.asset.ts";
import { compileAsset } from "../pipeline/compile.ts";
import { rampIndex } from "../terrain/terrain-data.ts";
import { islandPalette } from "../voxel/palette.ts";
import { AssetLibrary } from "./assets.ts";
import { GroundContacts } from "./contact-shadows.ts";

it("rotates the two trestle shadows with the bench and tracks the animated boot soles", () => {
  const terrain = island.build();
  terrain.props = [{ x: 1, y: 2, z: 3, rotation: 1, assetId: bench.assetId }];
  const asset = compileAsset(bench, islandPalette, "bench.ts", "bench.glb");
  const lib = new AssetLibrary("/");
  vi.spyOn(lib, "definition").mockReturnValue(asset.definition);
  const contacts = new GroundContacts(terrain, rampIndex(terrain), lib);
  const trestles = [...contacts.group.children] as Mesh[];
  const center = (m: Mesh) => (m.material as ShaderMaterial).uniforms.center!.value as Vector3;
  expect(trestles.map(m => center(m).toArray())).toEqual([[1, 2, 3.5], [1, 2, 2.5]]);
  const entity = new Group();
  const model = new Group();
  entity.add(model);
  for (const [i, name] of ["sole_l", "sole_r"].entries()) {
    const sole = new Group();
    sole.name = name;
    sole.position.set(i / 4, 0, 0);
    model.add(sole);
  }
  entity.position.set(2, 1, 4);
  contacts.update([entity]);
  const [left, right] = contacts.group.children.slice(trestles.length) as Mesh[];
  expect(center(left!).toArray()).toEqual([2, 1, 4]);
  expect(center(right!).toArray()).toEqual([2.25, 1, 4]);
  model.getObjectByName("sole_r")!.position.y = 0.2;
  contacts.update([entity]);
  expect(center(right!).y).toBeCloseTo(1.2);
  contacts.update([]);
  expect([left!.visible, right!.visible]).toEqual([false, false]);
  expect(trestles.every(m => m.visible)).toBe(true);
  contacts.dispose();
});

it("gives every creature its own foot contacts", () => {
  const terrain = island.build();
  terrain.props = [];
  const contacts = new GroundContacts(terrain, rampIndex(terrain), new AssetLibrary("/"));
  const creature = (x: number) => {
    const entity = new Group();
    const model = new Group();
    entity.add(model);
    for (const name of ["sole_l", "sole_r"]) {
      const sole = new Group();
      sole.name = name;
      model.add(sole);
    }
    entity.position.set(x, 1, 0);
    return entity;
  };
  const center = (m: Mesh) => (m.material as ShaderMaterial).uniforms.center!.value as Vector3;
  const visibleFeet = () => (contacts.group.children as Mesh[]).filter((m) => m.visible).map((m) => center(m).x).sort((a, b) => a - b);
  contacts.update([creature(2), creature(6)]);
  expect(visibleFeet()).toEqual([2, 2, 6, 6]);
  contacts.update([creature(3)]);
  expect(visibleFeet()).toEqual([3, 3]);
  contacts.dispose();
});
