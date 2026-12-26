import { BoxGeometry, Mesh, MeshBasicMaterial, Raycaster, Vector3 } from "three";
import { expect, it } from "vitest";
import { compileLooks } from "../blocks/mesher.ts";
import { body, fixture, floor } from "../blocks/test-fixture.ts";
import { AssetLibrary } from "./assets.ts";
import { EntityRegistry } from "./entities.ts";
import { voxelMaterial } from "./materials.ts";
import { pickVisible } from "./picking.ts";
import { BlockTerrain } from "./terrain-lod.ts";
import { createWater } from "./water.ts";

it("selects a wall, deck, water, floor or nearer object according to the drawn faces", () => {
  const { store, ground, rules } = fixture(set => {
    floor(set);
    set(8, 4, 8, "water");
    set(8, 6, 8, "plank");
    set(8, 7, 8, "stone");
    set(9, 6, 8, "plank");
  }, [body("pond", { x: 8, y: 4, z: 8 }, 320)]);
  const terrain = new BlockTerrain(compileLooks(rules.materials), voxelMaterial({ fx: false }));
  terrain.publish({ kind: "baseline", store, previous: undefined, changedChunks: [], changedBodies: [], changedCells: undefined, cellBodies: undefined, changedScenery: [] });
  terrain.process(Infinity);
  terrain.group.updateMatrixWorld(true);
  const water = createWater();
  water.apply(ground);
  const entities = new EntityRegistry(new AssetLibrary("https://fixture.invalid/"), store.volume);
  const box = new Mesh(new BoxGeometry(0.1, 0.1, 0.1), new MeshBasicMaterial());
  box.userData.entityId = "ent_000001";
  box.position.set(0.25, 0.7, 0.25);
  entities.group.add(box);
  entities.group.updateMatrixWorld(true);
  const down = new Vector3(0, -1, 0);
  const pick = (x: number, y: number, direction = down) => {
    const ray = new Raycaster(new Vector3(x, y, 0.25), direction);
    const [hit] = ray.intersectObjects(terrain.group.children.filter(m => m.visible), false);
    return pickVisible(ray, hit, { entities, ground, water, props: undefined, vegetation: undefined });
  };
  expect(pick(0.25, 4)).toEqual({ x: 8, y: 7, z: 8 });
  expect(pick(-1, 1.25, new Vector3(1, 0, 0))).toEqual({ x: 8, y: 6, z: 8 });
  expect(pick(1, 4)).toEqual({ x: 9, y: 6, z: 8 }); // outer edge of the deck
  expect(pick(0.25, 0.9)).toBe("ent_000001");
  box.position.y = 0.15;
  box.updateMatrixWorld(true);
  expect(pick(0.25, 0.9)).toEqual({ x: 8, y: 4, z: 8 });
  expect(pick(0.75, 0.9)).toEqual({ x: 9, y: 3, z: 8 });
  expect(pick(0.25, 3, new Vector3(0, 1, 0))).toBeUndefined();
  box.geometry.dispose();
  box.material.dispose();
  terrain.dispose();
  water.dispose();
});
