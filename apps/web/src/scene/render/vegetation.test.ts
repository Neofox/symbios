import { readFile } from "node:fs/promises";
import { parse, type Environment, type PublicPlant, type StaticProp } from "@symbios/contracts";
import field from "../../../../../worlds/fieldlab/manifest.json" with { type: "json" };
import { Group, Matrix4, InstancedMesh, OrthographicCamera, Raycaster, Vector2, Vector3 } from "three";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import { Ground } from "../blocks/ground.ts";
import { fixture, floor } from "../blocks/test-fixture.ts";
import { buildProps } from "./props.ts";
import { buildScatter } from "./scatter.ts";
import { BlockStore } from "../blocks/store.ts";
import { Authority, tinyRules, tinyWorld } from "../blocks/test-authority.ts";
import { readIslandExport } from "../fixtures/island-export.ts";
import { AssetLibrary } from "./assets.ts";
import { HIVE } from "./bees.ts";
import { BOOKMARKS, CameraRig } from "./camera.ts";
import { FollowSightline } from "./follow-occlusion.ts";
import { VegetationLayer } from "./vegetation.ts";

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

const owner = "scn_000001";
const root: PublicPlant = {
  ownerId: owner, assetId: "flora.carrot", species: "flora.carrot", support: { x: 16, y: 7, z: 16 },
  condition: "healthy", width: 2, depth: 2, height: 2, stage: "sprout", rotation: 1, products: [],
};
function store(plants: PublicPlant[], props: StaticProp[] = []) {
  return BlockStore.fromFull(new Authority({ ...tinyWorld(), plants, props }).download(), tinyRules());
}
const camera = new OrthographicCamera(-8, 8, 8, -8, 0.1, 100);
camera.position.set(0, 20, 0);
camera.lookAt(0, 0, 0);
function draws(layer: VegetationLayer, line?: FollowSightline) {
  layer.update(camera, 900, line, 0.5);
  const meshes: InstancedMesh[] = [];
  layer.group.traverseVisible(o => { if (o instanceof InstancedMesh && o.count) meshes.push(o); });
  return meshes;
}

describe("W4 growth visuals", () => {
  it("draws one logical instance at each committed phase, no seed bank and a fresh replacement", async () => {
    const layer = await VegetationLayer.load(lib, [root.assetId]);
    const scene = new Group();
    scene.add(layer.group);
    for (const stage of ["seed", "sprout", "young", "mature", "fruiting", "withered"] as const) {
      const p = { ...root, stage, products: [{ itemType: "seed.carrot", fill: "full" as const }] };
      layer.sync(store([p]), [owner]);
      const meshes = draws(layer);
      const instances = meshes.filter(m => m.userData.primary).flatMap(m =>
        Array.from({ length: m.count }, (_, i) => ({ ownerId: m.userData.owners[i] })));
      expect(instances.filter(i => i.ownerId === owner)).toHaveLength(1);
      expect(meshes.some(m => m.userData.part === "stage_" + stage)).toBe(true);
    }
    layer.sync(store([]), [owner]);
    expect(draws(layer)).toHaveLength(0);
    const child = { ...root, ownerId: "scn_1000000" };
    layer.sync(store([child]), [owner, child.ownerId]);
    const shoots = draws(layer);
    expect(shoots.every(m => m.userData.owners[0] === child.ownerId)).toBe(true);
    expect(layer.pick(new Raycaster(new Vector3(0.25, 2, 0.25), new Vector3(0, -1, 0)), 1)).toBeUndefined(); // roof
    expect(layer.pick(new Raycaster(new Vector3(0.25, 2, 0.25), new Vector3(0, -1, 0)), 3)).toBe(child.ownerId);
    const dispose = vi.spyOn(shoots[0]!, "dispose");
    layer.dispose();
    expect(dispose).toHaveBeenCalledOnce();
    expect(scene.children).toHaveLength(0);
  });

  it("keeps apple stock separate from seed stock and leaves the other batch intact", async () => {
    const apple = { ...root, species: "flora.apple", assetId: "flora.apple_tree", stage: "fruiting" as const };
    const layer = await VegetationLayer.load(lib, [apple.assetId, root.assetId]);
    const neighbor = { ...root, ownerId: "scn_000002", support: { ...root.support, y: 3 } };
    const fruit = (fill: "full" | "partial" | "empty") => ({ ...apple, products: [
      { itemType: "food.apple", fill }, { itemType: "seed.apple", fill: "full" as const },
    ] });
    layer.sync(store([fruit("full"), neighbor]), [owner, neighbor.ownerId]);
    const full = draws(layer);
    const stem = full.find(m => m.userData.part === "stage_sprout")!;
    expect(full.some(m => m.userData.part === "fruit_full")).toBe(true);
    for (const fill of ["partial", "empty"] as const) {
      layer.sync(store([fruit(fill), neighbor]), [owner]);
      const meshes = draws(layer);
      expect(meshes).toContain(stem);
      expect(meshes.some(m => m.userData.part === "fruit_full")).toBe(false);
      expect(meshes.some(m => m.userData.part === "fruit_partial")).toBe(fill === "partial");
      expect(meshes.some(m => m.userData.part === "canopy")).toBe(true);
    }
    const noSeeds = { ...fruit("full"), products: [{ itemType: "food.apple", fill: "full" as const }] };
    layer.sync(store([noSeeds, neighbor]), [owner]);
    const revision = layer.shadowRevision;
    const unchanged = draws(layer).find(m => m.userData.part === "fruit_full");
    expect(unchanged).toBeDefined();
    layer.sync(store([fruit("full"), neighbor]), [owner]);
    expect(draws(layer)).toContain(unchanged);
    expect(layer.shadowRevision).toBe(revision);
    layer.dispose();
  });

  it("retains an adopted pivot and fades intersecting overlapping crowns at a stationary camera", async () => {
    const tree = { ...root, species: "flora.round", assetId: "flora.tree.round", stage: "mature" as const };
    const prop = { id: owner, x: 0, y: 0, z: 0, rotation: 1, assetId: tree.assetId };
    const second = { ...tree, ownerId: "scn_000002", support: { ...tree.support, x: 18 } };
    const layer = await VegetationLayer.load(lib, [tree.assetId]);
    const opening = store([tree, second], [prop]);
    const originals = await buildProps(opening.props, lib, id => !!opening.plant(id));
    originals.update(camera, 900);
    expect(originals.stats().visible).toBe(0);
    originals.hide([owner]);
    expect(originals.stats().hidden).toBe(1);
    originals.dispose();
    layer.sync(opening, [owner, second.ownerId]);
    const line = new FollowSightline().update(camera, new Vector3());
    const meshes = draws(layer, line);
    const crown = meshes.find(m => m.userData.part === "canopy")!;
    const trunk = meshes.find(m => m.userData.part === "trunk")!;
    const piece = (await lib.get(tree.assetId)).levels.get(1)!.find(p => p.name.startsWith("trunk__"))!;
    const model = new Matrix4();
    trunk.getMatrixAt(0, model);
    const pivot = model.multiply(piece.matrix.clone().invert());
    expect(pivot.elements[12]).toBeCloseTo(prop.x);
    expect(pivot.elements[14]).toBeCloseTo(prop.z);
    expect(pivot.elements[8]).toBeCloseTo(1);
    expect(crown.count).toBe(2);
    expect(crown.geometry.getAttribute("canopyCoverage").getX(0)).toBeCloseTo(0.125);
    layer.sync(store([{ ...tree, stage: "withered" }, second], [prop]), [owner]);
    const remaining = draws(layer, line).find(m => m.userData.part === "canopy")!;
    expect(remaining.count).toBe(1);
    expect(remaining.userData.owners[0]).toBe(second.ownerId);
    layer.dispose();
  });

  it("retains a distinct authored silhouette for each phase of every installed family", async () => {
    const profiles = parse("WorldManifest", field).vegetation.species;
    const layer = await VegetationLayer.load(lib, profiles.flatMap(s => s.stages.flatMap(st => st.assets)));
    const failures: string[] = [];
    for (const profile of profiles) {
      const shapes = new Set<string>();
      for (const st of profile.stages) {
        const plant = { ...root, assetId: st.assets[0]!, species: profile.slug, stage: st.stage,
          products: profile.yields.filter(y => y.stages.includes(st.stage))
            .map(y => ({ itemType: y.itemType, fill: "full" as const }))
            .sort((a, b) => a.itemType.localeCompare(b.itemType)) };
        layer.sync(store([plant]), [owner]);
        const meshes = draws(layer);
        if (shapes.has(plant.assetId + meshes.map(m => m.userData.part).join())) failures.push(profile.slug + "/" + st.stage);
        shapes.add(plant.assetId + meshes.map(m => m.userData.part).join());
        for (const pixels of [900, 1]) {
          layer.update(camera, pixels);
          let count = 0;
          layer.group.traverseVisible(o => { if (o instanceof InstancedMesh && o.userData.primary) count += o.count; });
          expect(count, profile.slug + "/" + st.stage).toBe(1);
        }
      }
    }
    expect(failures).toEqual([]);
    layer.dispose();
  });

  const BROADLEAF = ["flora.oak_tree.large", "flora.maple", "flora.birch", "flora.birch.small", "flora.apple_tree", "flora.plum", "flora.tree.round", "flora.tree.round_small"];
  const partsOf = (layer: VegetationLayer) => [...new Set(draws(layer).map(m => m.userData.part as string))].sort();

  it.each(BROADLEAF)("swaps %s for its leafless variant when the owner is bare and back when it leafs", async (assetId) => {
    const tree = { ...root, species: "flora.test", assetId, stage: "mature" as const };
    const layer = await VegetationLayer.load(lib, [assetId]);
    layer.sync(store([tree]), [owner]);
    const leafy = partsOf(layer);
    expect(leafy).toContain("canopy");
    expect(leafy).toContain("trunk");
    expect(leafy).not.toContain("branches");
    const revision = layer.shadowRevision;
    layer.sync(store([{ ...tree, bare: true }]), [owner]);
    const bare = partsOf(layer);
    expect(bare).toEqual(expect.arrayContaining(["trunk", "branches"]));
    expect(bare.filter(p => /^(canopy|fruit_|windfalls)/.test(p))).toEqual([]);
    expect(layer.shadowRevision).toBeGreaterThan(revision);
    const instances = draws(layer).filter(m => m.userData.primary).reduce((n, m) => n + m.count, 0);
    expect(instances).toBe(1);
    layer.sync(store([tree]), [owner]);
    expect(partsOf(layer)).toEqual(leafy);
    layer.dispose();
  });

  it("keeps a conifer as it is when its owner is marked bare and no leafless asset exists", async () => {
    const pine = { ...root, species: "flora.pine", assetId: "flora.pine.small", stage: "mature" as const };
    const layer = await VegetationLayer.load(lib, [pine.assetId]);
    layer.sync(store([pine]), [owner]);
    const before = partsOf(layer);
    layer.sync(store([{ ...pine, bare: true }]), [owner]);
    expect(partsOf(layer)).toEqual(before);
    layer.dispose();
  });

  it("looks directly at the hanging hive, even if the tree is under stress", async () => {
    const island = readIslandExport();
    const tree = island.plants.find(p => p.assetId === HIVE)!;
    const pivot = island.props.find(p => p.id === tree.ownerId)!;
    const rig = new CameraRig();
    rig.go(BOOKMARKS.hive!, true);
    rig.update(0);
    const layer = await VegetationLayer.load(lib, [HIVE]);
    layer.sync(store([{ ...tree, support: root.support, condition: "wilted" }], [pivot]), [tree.ownerId]);
    layer.update(rig.active, 900);
    const ray = new Raycaster();
    ray.setFromCamera(new Vector2(), rig.active);
    expect(layer.pick(ray)).toBe(tree.ownerId);
    layer.dispose();
  });

  it("keeps one flight of bees at the rotated entrance, pauses with the island and retires with the tree", async () => {
    const tree = { ...root, species: "flora.beehive_tree", assetId: HIVE, stage: "mature" as const };
    const pivot = { id: owner, x: 1, y: 0, z: 2, rotation: 1, assetId: HIVE };
    const layer = await VegetationLayer.load(lib, [HIVE]);
    const apply = (patch: Partial<PublicPlant>) => layer.sync(store([{ ...tree, ...patch }], [pivot]), [owner]);
    const sunny: Environment = { timeOfDay: 0.5, daylight: 0.85, variables: [
      { variable: "air_temperature", value: 19, unit: "celsius", source: "simulated", freshness: "fresh", updatedTick: 2 },
    ] };
    const eye = new Vector3(6, 3, 2);
    apply({});
    const flight = layer.group.getObjectByName("hive flight") as InstancedMesh;
    expect(flight.position.x).toBeCloseTo(pivot.x + 21 / 16);
    expect(flight.position.z).toBeCloseTo(pivot.z - 24 / 16);
    layer.flyBees(eye, 100, sunny);
    expect(flight.visible).toBe(true);
    const frozen = flight.instanceMatrix.array.slice();
    layer.flyBees(eye, 100, sunny);
    expect(flight.instanceMatrix.array).toEqual(frozen);
    layer.flyBees(eye, 150, sunny);
    expect(flight.instanceMatrix.array).not.toEqual(frozen);
    apply({ condition: "drooping", products: [{ itemType: "food.honeycomb", fill: "empty" }] });
    expect(layer.group.children.filter(c => c.name === flight.name)).toEqual([flight]);
    for (const weather of [undefined, { ...sunny, daylight: 0 }, { ...sunny, seasonalCondition: "freezing" as const },
      { ...sunny, variables: [...sunny.variables, { ...sunny.variables[0]!, variable: "precipitation_rate" as const, unit: "millimeters_per_hour" as const }] }]) {
      layer.flyBees(eye, 100, weather);
      expect(flight.visible).toBe(false);
    }
    layer.flyBees(new Vector3(80, 50, 40), 100, sunny);
    expect(flight.visible).toBe(false);
    const dispose = vi.spyOn(flight.geometry, "dispose");
    apply({ bare: true });
    expect(dispose).toHaveBeenCalledOnce();
    expect(layer.group.getObjectByName("hive flight")).toBeUndefined();
    // This asset keeps the branches and the hive in its trunk mesh.
    expect(partsOf(layer)).toEqual(["trunk"]);
    apply({});
    expect(partsOf(layer)).toEqual(["canopy", "trunk"]);
    expect(layer.group.getObjectByName("hive flight")).toBeDefined();
    layer.sync(store([]), [owner]);
    expect(layer.group.children).toHaveLength(0);
    layer.dispose();
  });

  it("suppresses and restores scatter on the occupied face but leaves the roof intact", async () => {
    const world = fixture(set => {
      floor(set);
      for (let x = 0; x < 32; x++) for (let z = 0; z < 32; z++) set(x, 8, z, "meadow_grass");
    }, []);
    const scatter = await buildScatter(world.ground, lib);
    const positions = () => {
      scatter.update(camera, 900);
      const points: string[] = [];
      for (const mesh of scatter.group.children) if (mesh instanceof InstancedMesh) {
        for (let i = 0; i < mesh.count; i++) {
          const matrix = new Matrix4();
          mesh.getMatrixAt(i, matrix);
          const { x, z } = new Vector3().setFromMatrixPosition(matrix);
          points.push([Math.floor((x + 4) * 2), Math.floor((z + 4) * 2)].join());
        }
      }
      return points;
    };
    const original = positions();
    expect(original.length).toBeGreaterThan(0);
    const [x, z] = original[0]!.split(",").map(Number);
    for (const y of [3, 8]) {
      const plant = { ...root, support: { x: x!, y, z: z! } };
      const edited = world.store.applyChange({ plants: { upserts: [plant], removed: [] },
        cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [] }, 1);
      scatter.setGround(Ground.fromStore(edited.store, world.rules), [], [owner]);
      expect(positions().includes(original[0]!)).toBe(y === 3);
    }
    scatter.setGround(world.ground, [], [owner]);
    expect(positions()).toEqual(original);
    scatter.dispose();
  });
});
