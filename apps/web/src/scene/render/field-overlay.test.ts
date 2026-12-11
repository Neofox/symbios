import { expect, it } from "vitest";
import { LabFrameFixtures, LabStartFixtures } from "@symbios/contracts/fixtures";
import { Group, Matrix4, Vector3 } from "three";
import { EntityRegistry } from "./entities.ts";
import { AssetLibrary } from "./assets.ts";
import { PoseInterpolator } from "../stream/interpolation.ts";
import { WorldStore } from "../stream/world-store.ts";
import { FieldOverlay, sampleView } from "./field-overlay.ts";

const frame = LabFrameFixtures["dry-bank"]!;
const start = LabStartFixtures.plot!;

it("shows a moist bank without a wet bit", () => {
  const overlay = new FieldOverlay(start.blocks.volume);
  overlay.apply(frame);
  expect(frame.tiles[0]!.wet).toBe(false);
  expect(overlay.tiles.visible).toBe(true);
  expect(overlay.tiles.count).toBe(1);
  const matrix = new Matrix4();
  overlay.tiles.getMatrixAt(0, matrix);
  const position = new Vector3().setFromMatrixPosition(matrix);
  expect(position.x).toBe(-1.25);
  expect(position.y).toBeCloseTo(0, 2);
  expect(position.z).toBe(-0.25);
  expect(sampleView(start).target).toEqual([-1.25, 0, -0.25]);
  overlay.dispose();
});

it("raises the view over a high bank beside the probe", () => {
  const bed = start.defaultSupport;
  const bank = { ...frame.tiles[0]!, support: { ...bed, y: bed.y + 4, z: bed.z + 1 } };
  expect(sampleView(start, [bank]).pitch).toBeGreaterThan(1.4);
  expect(sampleView(start, []).pitch).toBeLessThan(1.1);
});

it("bends the crop from Go condition and keeps its soil mound anchored", async () => {
  const model = new Group(), stem = new Group(), mound = new Group();
  stem.name = "shoot";
  stem.userData.symbios = { variant: { growthStage: "young" } };
  mound.name = "soil";
  model.add(stem, mound);
  const assets = new AssetLibrary(".");
  assets.get = async () => ({ def: undefined, scene: model, clips: [], placeholder: false, levels: new Map() });
  const registry = new EntityRegistry(assets, start.blocks.volume);
  const plant = frame.plants[0]!;
  const store = new WorldStore(), poses = new PoseInterpolator();
  store.entities.set(plant.entityId, { id: plant.entityId, kind: "flora", assetId: "flora.carrot",
    transform: { position: { x: 0, y: 0, z: 0 }, yaw: 0 } });
  registry.setPlantConditions([plant]);
  registry.sync(store, poses, 0, 0);
  await Promise.resolve();
  registry.sync(store, poses, 0, 0);
  const root = registry.object(plant.entityId)!;
  const shoot = root.getObjectByName("shoot")!;
  const droop = shoot.rotation.z;
  expect(droop).toBeGreaterThan(0);
  expect(root.rotation.z).toBe(0);
  expect(root.getObjectByName("soil")!.rotation.z).toBeCloseTo(0);
  registry.setPlantConditions([{ ...plant, conditionPermille: 800 }]);
  registry.sync(store, poses, 0, 0);
  expect(shoot.rotation.z).toBeLessThan(droop);
  registry.setPlantConditions([]);
  registry.sync(store, poses, 0, 0);
  expect(shoot.rotation.z).toBe(0);
  expect(shoot.scale.y).toBe(1);
});

it("clears a stale bundle", () => {
  const overlay = new FieldOverlay(start.blocks.volume);
  overlay.apply(frame);
  const oldTile = overlay.tiles;
  const buffers = oldTile.geometry;
  for (let i = 0; i < 100; i++) overlay.apply({ ...frame, tick: frame.tick + i });
  expect(overlay.tiles.geometry).toBe(buffers);
  expect(overlay.group.children).toHaveLength(2);
  overlay.clear();
  expect(oldTile.visible).toBe(false);
  expect(overlay.marker.visible).toBe(false);
  overlay.apply(LabFrameFixtures.outside!);
  expect(overlay.tiles.count).toBe(0);
  overlay.dispose();
});
