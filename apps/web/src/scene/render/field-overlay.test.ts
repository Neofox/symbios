import { expect, it } from "vitest";
import { LabFrameFixtures, LabLayerPageFixtures, LabStartFixtures } from "@symbios/contracts/fixtures";
import { Color, Group, Matrix4, Vector3, Ray } from "three";
import { EntityRegistry } from "./entities.ts";
import { AssetLibrary } from "./assets.ts";
import { PoseInterpolator } from "../stream/interpolation.ts";
import { WorldStore } from "../stream/world-store.ts";
import type { LabLayerPage, LabLayerRequest } from "@symbios/contracts";
import { CameraRig } from "./camera.ts";
import type { LayerArea } from "../stream/lab.ts";
import { FieldOverlay, layerReading, LAYER_LEGENDS, MISSING_LAYER_COLORS, sampleView } from "./field-overlay.ts";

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
  store.entities.set(plant.ownerId, { id: plant.ownerId, kind: "flora", assetId: "flora.carrot",
    transform: { position: { x: 0, y: 0, z: 0 }, yaw: 0 } });
  registry.setPlantConditions([plant]);
  registry.sync(store, poses, 0, 0);
  await Promise.resolve();
  registry.sync(store, poses, 0, 0);
  const root = registry.object(plant.ownerId)!;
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

it("shades the measured pulse hollow and deep waiting water on the stone face", () => {
  // World Lab pulse, tick 3000, hollow. Stone has no soil and no liquid contact.
  const stone = { support: {x: 16, y: 3, z: 8}, material: "stone", wet: false, groundwaterMl: 0,
    lightPermille: 523, depthMm: 0, filmMl: 2434, pendingMl: 0, pendingDepthMm: 0, waitTicks: 0 };
  const overlay = new FieldOverlay(start.blocks.volume);
  overlay.apply({...frame, tiles: [stone]});
  expect(overlay.tiles.count).toBe(1);
  const thin = new Color(), deep = new Color(), low = new Matrix4(), high = new Matrix4();
  overlay.tiles.getMatrixAt(0, low);
  overlay.tiles.getColorAt(0, thin);
  expect(thin.r).toBeLessThan(1);
  overlay.apply({...frame, tiles: [{...stone, filmMl: 160000, pendingMl: 160000, pendingDepthMm: 640}]});
  overlay.tiles.getColorAt(0, deep);
  overlay.tiles.getMatrixAt(0, high);
  expect(deep.r).toBeLessThan(thin.r);
  expect(high.elements).toEqual(low.elements);
  overlay.apply({...frame, tiles: [{...stone, filmMl: 0}]});
  expect(overlay.tiles.count).toBe(0);
  overlay.dispose();
});

const dry = LabLayerPageFixtures.dry!;
const stone = dry.tiles[0]!;

it("distinguishes dry zero, absent soil, stem occupancy, and unobserved regional weather", () => {
  expect(Object.keys(LAYER_LEGENDS)).toHaveLength(10);
  expect(layerReading("depth", stone)).toBe(0);
  expect(layerReading("moisture", stone)).toBe("noSoil");
  expect(layerReading("vegetation", stone)).toBe(0);
  expect(layerReading("vegetation", { ...stone, ownerId: "ent_000010" })).toBe(1);
  expect(layerReading("precipitation", stone)).toBe(12);
  expect(layerReading("air_temperature", stone)).toBe("unknown");
  expect(layerReading("light", { x: 3, z: 8, status: "outside" })).toBe("outside");
  const pulse = { ...stone, sample: { ...frame.tiles[0]!, filmMl: 180, pendingMl: 30 } };
  expect(layerReading("soil_temperature", pulse)).toBe(-0.9);
  expect(layerReading("film", pulse)).toBe(180);
  expect(layerReading("nutrients", pulse)).toBe(1600);
  expect(layerReading("groundwater", pulse)).toBe(150000);
  expect(layerReading("light", pulse)).toBe(400);
});

function pagedOverlay(size = 16) {
  const volume = { ...start.blocks.volume, size: { x: size, y: 16, z: size } };
  const overlay = new FieldOverlay(volume);
  const rig = new CameraRig();
  rig.go(sampleView(start), true);
  rig.update(0);
  overlay.apply(frame);
  const requests: LabLayerRequest[] = [];
  let page: LabLayerPage | undefined;
  const run = {
    frame, busy: false, probing: false, playing: false, destination: undefined,
    layerPending: false,
    cancelLayer() { page = undefined; this.layerPending = false; },
    requestLayer(area: LayerArea) {
      requests.push({ ...area, runDigest: dry.request.runDigest, epoch: frame.epoch, tick: frame.tick, eventCursor: frame.eventCursor });
      this.layerPending = true;
    },
    takeLayer() { const result = page; page = undefined; return result; },
  };
  function answer(request = requests.at(-1)!) {
    page = { type: "lab_layer", request, tiles: Array.from({ length: request.width * request.depth }, (_, i) => {
      const x = request.x + i % request.width, z = request.z + Math.floor(i / request.width);
      return { ...stone, x, z, sample: { ...stone.sample!, support: { x, z, y: request.y ?? 4 } } };
    }) };
    run.layerPending = false;
  }
  function update() { overlay.updateLayer(run, rig.active); }
  return { overlay, run, requests, answer, update, rig };
}

it("repaints on the same paused frame, invalidates the old height, and restores the local overlay", () => {
  const { overlay, update, answer, requests } = pagedOverlay();
  overlay.setLayer("depth");
  update();
  expect(requests[0]!.y).toBeUndefined();
  answer();
  update();
  expect(overlay.layerTiles!.count).toBe(256);
  expect(overlay.tiles.visible).toBe(false);
  const top = new Matrix4(), low = new Matrix4(), zero = new Color(), missing = new Color();
  overlay.layerTiles!.getMatrixAt(0, top);
  overlay.layerTiles!.getColorAt(0, zero);
  overlay.setLayer("moisture", 1);
  update();
  expect(overlay.layerTiles?.count ?? 0).toBe(0);
  expect(requests[1]!.generation).toBeGreaterThan(requests[0]!.generation);
  expect(requests[1]!.y).toBe(1);
  answer();
  update();
  overlay.layerTiles!.getMatrixAt(0, low);
  overlay.layerTiles!.getColorAt(0, missing);
  expect(top.elements[13]! - low.elements[13]!).toBeCloseTo(1.5);
  expect(missing.getHexString()).toEqual(MISSING_LAYER_COLORS.noSoil.slice(1));
  expect(missing.equals(zero)).toBe(false);
  expect(overlay.layerStatus).toContain("256 no soil");
  expect(overlay.sliceSupport(new Ray(new Vector3(-1.25, 5, -0.25), new Vector3(0, -1, 0)))).toEqual(start.defaultSupport);
  overlay.setLayer(undefined);
  expect(overlay.layerTiles?.visible ?? false).toBe(false);
  expect(overlay.tiles.visible).toBe(true);
  overlay.dispose();
});

it("keeps paused map pages through a probe, then drops them on a changed snapshot or run", () => {
  const { overlay, update, run, answer, requests, rig } = pagedOverlay();
  overlay.setLayer("moisture");
  update();
  answer();
  update();
  const mesh = overlay.layerTiles;
  expect(mesh?.count).toBe(256);
  run.busy = run.probing = true;
  update();
  expect(overlay.layerTiles).toBe(mesh);
  run.busy = run.probing = false;
  run.frame = { ...frame, probe: LabFrameFixtures.unknown!.probe };
  overlay.apply(run.frame);
  update();
  expect(overlay.layerTiles).toBe(mesh);
  expect(requests).toHaveLength(1);
  for (const change of [{ tick: frame.tick + 1 }, { eventCursor: frame.eventCursor + 1 }, { epoch: "ep_next" }]) {
    run.frame = { ...run.frame, ...change };
    overlay.apply(run.frame);
    update();
    expect(overlay.layerTiles).toBeUndefined();
    answer();
    update();
    expect(overlay.layerTiles?.count).toBe(256);
  }
  overlay.updateLayer({ ...run }, rig.active);
  expect(overlay.layerTiles).toBeUndefined();
  overlay.dispose();
});

it("pages only the camera footprint, discarding pending columns on pan and play", () => {
  const { overlay, run, rig, update, answer, requests } = pagedOverlay(512);
  overlay.setLayer("vegetation", 1);
  update();
  answer();
  update();
  expect(requests.length).toBe(2);
  expect(requests[0]!.generation).toBe(requests[1]!.generation);
  expect(overlay.layerTiles!.instanceMatrix.count).toBeLessThan(512 * 512);
  expect(overlay.layerTiles!.count).toBe(256);
  rig.go({ ...rig.cur, target: [64, 0, 64] }, true);
  rig.update(0);
  answer();
  update();
  expect(requests[2]!.generation).toBeGreaterThan(requests[1]!.generation);
  expect(overlay.layerTiles?.count ?? 0).toBe(0);
  expect(requests[2]!.x).toBeGreaterThan(64);
  answer();
  run.playing = true;
  update();
  expect(overlay.layerTiles?.count ?? 0).toBe(0);
  expect(overlay.layerStatus).toMatch(/pause/i);
  overlay.dispose();
});
