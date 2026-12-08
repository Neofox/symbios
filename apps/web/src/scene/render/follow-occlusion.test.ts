import { addConstructionColumns, scatterColumn } from "./scatter.ts";
import manifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { readFile } from "node:fs/promises";
import { WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { BoxGeometry, type Material, InstancedMesh, Matrix4, Mesh, OrthographicCamera, PerspectiveCamera, Raycaster, Vector3 } from "three";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import island from "../../../../../assets/source/terrain/island.terrain.ts";
import { PoseInterpolator } from "../stream/interpolation.ts";
import { WorldStore } from "../stream/world-store.ts";
import { AssetLibrary } from "./assets.ts";
import { EntityRegistry } from "./entities.ts";
import { FollowSightline, isCanopy, sightlineFocus } from "./follow-occlusion.ts";
import { buildProps } from "./props.ts";

const base = "https://fixture.invalid/";
const lib = new AssetLibrary(base);
beforeAll(async () => {
  vi.stubGlobal("ProgressEvent", Event); // GLTFLoader reports fetch progress through this browser event.
  vi.stubGlobal("fetch", async (request: Request | string) => {
    const path = (typeof request === "string" ? request : request.url).slice(base.length);
    const bytes = await readFile(new URL("../../../../../assets/runtime/" + path, import.meta.url));
    return new Response(new Uint8Array(bytes));
  });
  await lib.loadManifest();
});
afterAll(() => vi.unstubAllGlobals());

function cameraAt(eye: Vector3, feet: Vector3) {
  const cam = new PerspectiveCamera(65, 1.5, 0.1, 100);
  cam.position.copy(eye);
  cam.lookAt(feet.x, feet.y + 0.9, feet.z);
  return cam;
}

describe("sightline focus", () => {
  it("follows the creature, or the orbit target once the camera is close", () => {
    const out = new Vector3();
    const view = { target: [4, 1, -2] as [number, number, number], yaw: 0, pitch: 0.5, height: 5, perspective: true };
    const creature = new Vector3(9, 2, 9);
    expect(sightlineFocus(view, creature, out)).toBe(creature);
    expect(sightlineFocus(view, undefined, out)?.toArray()).toEqual([4, 1, -2]);
    expect(sightlineFocus({ ...view, height: 20 }, undefined, out)).toBeUndefined();
  });
});

describe("follow sightline", () => {
  it("uses a finite segment and parallel rays for off-centre orthographic targets", () => {
    const cam = new OrthographicCamera(-5, 5, 5, -5, 1, 100);
    cam.position.set(0, 1, 10);
    cam.lookAt(0, 1, 0);
    const line = new FollowSightline();
    line.update(cam, new Vector3(3, 0.1, 0));
    const box = new BoxGeometry(0.4, 0.4, 0.4);
    const hit = (x: number, z: number) => line.hits(box, new Matrix4().makeTranslation(x, 1, z));
    expect(hit(3, 5)).toBe(true);
    expect(hit(1.5, 5)).toBe(false);
    expect(hit(3, -1)).toBe(false);
    expect(hit(3, 10)).toBe(false);
    expect(line.update(cam, undefined)).toBeUndefined();
  });

  it("fades only the intersecting canopy instance at each LOD and restores it after follow ends", async () => {
    const terrain = island.build();
    terrain.props = [[0, 5], [6, 5], [0, -5]].map(([x, z]) => ({ x: x!, z: z!, y: 0, rotation: 0, assetId: "flora.tree.round" }));
    const props = await buildProps(terrain, lib, new Map());
    const feet = new Vector3(0, 5.1, 0);
    const cam = cameraAt(new Vector3(0, 6, 14), feet);
    const sightline = new FollowSightline().update(cam, feet)!;
    for (const [height, level] of [[1080, 1], [1, 4]]) {
      props.update(cam, height!, sightline, 0.5);
      const meshes = props.group.children.filter((m): m is InstancedMesh => m instanceof InstancedMesh && m.visible && m.name.endsWith("lod" + level));
      const leaves = meshes.find((m) => m.geometry.hasAttribute("canopyCoverage"))!;
      expect(leaves.count).toBe(3);
      expect(Array.from(leaves.geometry.getAttribute("canopyCoverage").array)).toEqual([0.125, 1, 1]);
      expect(meshes.filter((m) => !m.geometry.hasAttribute("canopyCoverage"))).toHaveLength(1);
    }
    props.update(cam, 1, undefined, 0.05);
    const active = props.group.children.find((m): m is InstancedMesh => m instanceof InstancedMesh && m.visible && m.geometry.hasAttribute("canopyCoverage"))!;
    const fadedMaterial = active.material;
    const attr = active.geometry.getAttribute("canopyCoverage");
    expect(attr.getX(0)).toBeCloseTo(0.325);
    for (let i = 0; i < 8; i++) props.update(cam, 1, undefined, 0.05);
    expect(attr.getX(0)).toBe(1);
    expect(active.material).not.toBe(fadedMaterial);
  });

  it("cuts away the entered or blocking cottage and keeps the global manual toggle independent", async () => {
    const store = new WorldStore();
    const orig = WorldSnapshotFixtures["island-midmorning"]!.entities.find((e) => e.construction)!;
    const other = structuredClone(orig);
    other.id = "ent_000099";
    other.construction!.anchor.x += 24;
    other.transform.position.x += 12;
    for (const e of [orig, other]) store.entities.set(e.id, e);
    const registry = new EntityRegistry(lib, island.build(), new Map(), manifest.blocks.volume);
    registry.sync(store, new PoseInterpolator(), 0, 0);
    await lib.get(orig.assetId);
    const cottage = registry.object(orig.id)!;
    const roof = cottage.getObjectByName("roof")!;
    const neighbor = registry.object(other.id)!.getObjectByName("roof")!;
    const line = new FollowSightline();
    const feet = cottage.position.clone();
    const cam = cameraAt(feet.clone().add(new Vector3(0, 4, 7)), feet);
    const update = () => registry.updateOcclusion(line.update(cam, feet), 0.1, true);
    update();
    expect([roof.visible, neighbor.visible]).toEqual([false, true]);
    feet.z -= 6;
    update(); // Behind the cottage, above the lower wall.
    expect([roof.visible, neighbor.visible]).toEqual([false, true]);
    feet.z += 12;
    update(); // Both cottage and neighbor are beyond the target.
    expect([roof.visible, neighbor.visible]).toEqual([true, true]);
    const revision = registry.shadowRevision;
    update();
    expect(registry.shadowRevision).toBe(revision);
    registry.setCutaway(true);
    registry.updateOcclusion(undefined, 0.1, false);
    expect([roof.visible, neighbor.visible]).toEqual([false, false]);
    registry.setCutaway(false);
    expect([roof.visible, neighbor.visible]).toEqual([true, true]);
  });

  it.each([
    { surface: "roof", direction: new Vector3(0, -1, 0) },
    { surface: "upper wall", direction: new Vector3(0, -0.3, -1).normalize() },
  ])("picks the sprout through the cutaway cottage $surface", async ({ direction }) => {
    const entities = WorldSnapshotFixtures["island-midmorning"]!.entities;
    const cabin = entities.find((e) => e.construction)!;
    const sprout = structuredClone(entities.find((e) => e.creature)!);
    sprout.transform.position = { ...cabin.transform.position };
    const store = new WorldStore();
    for (const e of [cabin, sprout]) store.entities.set(e.id, e);
    const registry = new EntityRegistry(lib, island.build(), new Map(), manifest.blocks.volume);
    registry.sync(store, new PoseInterpolator(), 0, 0);
    await Promise.all([lib.get(cabin.assetId), lib.get(sprout.assetId)]);
    registry.group.updateMatrixWorld(true);

    const muzzle = registry.object(sprout.id)!.getObjectByName("muzzle")!;
    const origin = muzzle.getWorldPosition(new Vector3()).addScaledVector(direction, -10);
    const ray = new Raycaster(origin, direction);
    expect(registry.pick(ray)).toBe(cabin.id);
    registry.setCutaway(true);
    expect(registry.pick(ray)).toBe(sprout.id);
    registry.group.visible = false;
    expect(registry.pick(ray)).toBeUndefined();
  });

  it("fades an entity oak without changing its trunk, resource variants, or a second oak", async () => {
    const store = new WorldStore();
    const oak = WorldSnapshotFixtures["island-midmorning"]!.entities.find((e) => e.assetId === "flora.oak_tree.large")!;
    const other = structuredClone(oak);
    other.id = "ent_000098";
    other.transform.position.x += 8;
    for (const e of [oak, other]) store.entities.set(e.id, e);
    const registry = new EntityRegistry(lib, island.build(), new Map(), manifest.blocks.volume);
    registry.sync(store, new PoseInterpolator(), 0, 0);
    await lib.get(oak.assetId);
    const root = registry.object(oak.id)!;
    const neighbor = registry.object(other.id)!;
    const { position } = root;
    const feet = position.clone().add(new Vector3(0, 5.1, -5));
    const cam = cameraAt(position.clone().add(new Vector3(0, 6, 5)), feet);
    const line = new FollowSightline();
    registry.updateOcclusion(line.update(cam, feet), 0.5, true);
    const opacity = (name: string) => ((root.getObjectByName(name) as Mesh).material as Material).opacity;
    expect(isCanopy("needles__lod4__geo")).toBe(true);
    expect(opacity("canopy__geo")).toBe(0.125);
    expect(opacity("trunk__geo")).toBe(1);
    expect(opacity("twigs_full__geo")).toBe(1);
    expect(((neighbor.getObjectByName("canopy__geo") as Mesh).material as Material).opacity).toBe(1);
    registry.updateOcclusion(undefined, 0.5, true);
    expect(opacity("canopy__geo")).toBe(1);

    // A replacement projection may move a surviving ID across the ray or remove it altogether.
    const moved = structuredClone(oak);
    moved.transform.position.x += 10;
    store.entities.set(oak.id, moved);
    store.entities.delete(other.id);
    registry.sync(store, new PoseInterpolator(), 0, 0);
    registry.updateOcclusion(line.update(cam, feet), 0.5, true);
    expect(opacity("canopy__geo")).toBe(1);
    expect(registry.object(other.id)).toBeUndefined();
  });
});

it("hides scatter only in the four block columns of an odd-anchored 2 by 2 footprint", () => {
  const volume = manifest.blocks.volume;
  const cells = new Set<number>();
  addConstructionColumns(cells, { anchor: { x: 1, y: 18, z: 1 }, footprint: { width: 2, depth: 2 }, rotation: 0 }, volume);
  const columnAt = (x: number, z: number) => scatterColumn(volume, volume.origin.x + x, volume.origin.z + z);
  expect(cells.size).toBe(4);
  expect(cells.has(columnAt(0.75, 0.75))).toBe(true);
  expect(cells.has(columnAt(1.25, 1.25))).toBe(true);
  expect(cells.has(columnAt(0.25, 0.75))).toBe(false);
  expect(cells.has(columnAt(1.5, 1.25))).toBe(false);
});
