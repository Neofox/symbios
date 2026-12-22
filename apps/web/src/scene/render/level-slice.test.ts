// The level-slice cutaway (plan 6): the cottage's own template on a test floor, and the island's stamped
// cottage, ladder line and trees.
import { parse, type BlockWorld, type Entity } from "@symbios/contracts";
import { readFileSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { gunzipSync } from "node:zlib";
import { Box3, type Material, Mesh, type Object3D, Raycaster, ShaderLib, Vector3, type WebGLProgramParametersWithUniforms, type WebGLRenderer } from "three";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import islandSeed from "../../../../../worlds/island/entities.json" with { type: "json" };
import { COTTAGE, cottage } from "../../../../../assets/source/terrain/templates/cottage.ts";
import { compileLooks } from "../blocks/mesher.ts";
import { Ground } from "../blocks/ground.ts";
import { BlockStore } from "../blocks/store.ts";
import { COTTAGE_AT, cottageFixture } from "../blocks/test-fixture.ts";
import { PoseInterpolator } from "../stream/interpolation.ts";
import { WorldStore } from "../stream/world-store.ts";
import { AssetLibrary } from "./assets.ts";
import { EntityRegistry } from "./entities.ts";
import { inSlice, LevelSliceControl, levelSlice, orbitFeet } from "./level-slice.ts";
import { voxelMaterial } from "./materials.ts";
import { BlockTerrain } from "./terrain-lod.ts";

const t = cottage();
const { w: W, d: D } = COTTAGE;
const ROOF = "clay_tile";
/** The eave over the front wall that the home trip's ladder reaches: local (1, 9, −1) (Task 7). */
const LADDER = { x: 1, z: -1 };
const eave = t.cells.find((c) => c.material === ROOF && c.x === LADDER.x && c.z === LADDER.z && !t.cells.some((o) => o.x === c.x && o.z === c.z && o.y === c.y - 1))!;
/** The ladder's rungs: from the ground to the highest cell with four clear body cells under the eave. */
const RUNG_TOP = eave.y - 4;

const f = cottageFixture((set) => {
  // A 3 × 3 block canopy, as wide as a small crown, four blocks above the open floor at x 25–27, z 4–6.
  for (let x = 25; x <= 27; x++) for (let z = 4; z <= 6; z++) set(x, 9, z, "plank");
  // A stone hill, its top at block 13 (4.5 m), at x 22–30, z 22–30.
  for (let x = 22; x <= 30; x++) for (let z = 22; z <= 30; z++) for (let y = 4; y <= 12; y++) set(x, y, z, "stone");
});
const { origin, blockMeters: bm } = f.store.volume;
/** The feet on block (bx, by, bz): the centre of its floor, in world metres. */
const feetAt = (bx: number, by: number, bz: number) => new Vector3(origin.x + (bx + 0.5) * bm, origin.y + by * bm, origin.z + (bz + 0.5) * bm);
/** The feet on the cottage's local cell (x, y, z). */
const local = (x: number, y: number, z: number) => feetAt(COTTAGE_AT.x + x, COTTAGE_AT.y + y, COTTAGE_AT.z + z);
/** The centre of the cottage's local cell (x, y, z), in world metres. */
const cellCentre = (x: number, y: number, z: number) => local(x, y, z).add(new Vector3(0, bm / 2, 0));
const inFootprint = (x: number, z: number) => x >= 0 && x < W && z >= 0 && z < D;
const interior: [number, number][] = [];
for (let z = 1; z < D - 1; z++) for (let x = 1; x < W - 1; x++) interior.push([x, z]);

// The island export and its stamped cottage, found from the door's anchor (the door is the template's first object).
const islandRules = parse("WorldManifest", islandManifest).blocks;
const island = (() => {
  const raw = gunzipSync(readFileSync(new URL("../../../../../assets/runtime/world/island.blocks.json.gz", import.meta.url))).toString("utf8");
  const store = BlockStore.fromFull(parse("BlockWorld", JSON.parse(raw)) as BlockWorld, islandRules);
  return Ground.fromStore(store, islandRules);
})();
const seed = islandSeed.entities.map((e) => parse("Entity", e) as Entity);
const door = seed.find((e) => e.assetId === "furniture.door")!.construction!.anchor;
const at = { x: door.x - t.objects[0]!.x, y: door.y - t.objects[0]!.y, z: door.z - t.objects[0]!.z };
const iv = island.store.volume;
const islandLocal = (x: number, y: number, z: number) =>
  new Vector3(iv.origin.x + (at.x + x + 0.5) * iv.blockMeters, iv.origin.y + (at.y + y) * iv.blockMeters, iv.origin.z + (at.z + z + 0.5) * iv.blockMeters);

describe("level slice", () => {
  it("slices above the head inside the cottage", () => {
    expect(t.objects[0]!.itemType).toBe("furniture.door");
    const roof = t.cells.filter((c) => c.material === ROOF);
    const below = t.cells.filter((c) => c.y < 5);
    for (const [x, z] of interior) {
      const feet = local(x, 1, z);
      const s = levelSlice(f.ground, feet);
      expect(s, `inside ${x},${z}`).toEqual({ x: feet.x, y: feet.y + 4 * bm, z: feet.z, radius: 6 });
      // The whole roof is cut from anywhere inside; nothing below the head is.
      for (const c of roof) expect(inSlice(s!, cellCentre(c.x, c.y, c.z)), `roof ${c.x},${c.y},${c.z} from ${x},${z}`).toBe(true);
      for (const c of below) expect(inSlice(s!, cellCentre(c.x, c.y, c.z)), `wall ${c.x},${c.y},${c.z} from ${x},${z}`).toBe(false);
    }
    // Twelve blocks (6 m) away the cut stops.
    const s = levelSlice(f.ground, local(3, 1, 4))!;
    expect(inSlice(s, new Vector3(s.x + 5.9, s.y + 1, s.z))).toBe(true);
    expect(inSlice(s, new Vector3(s.x + 6.1, s.y + 1, s.z))).toBe(false);

    // The island's cottage, stamped where the cabin stood: the bed's floor and the table's.
    for (const [x, z] of [[5, 6], [2, 2], [6, 8]] as const) {
      const feet = islandLocal(x, 1, z);
      expect(levelSlice(island, feet), `island ${x},${z}`).toEqual({ x: feet.x, y: feet.y + 2, z: feet.z, radius: 6 });
    }
  });

  it("cuts lower round a lying target, and leaves a standing one's cut and the enclosure as they are", () => {
    // Every column in and round the cottage, at the floor and up the ladder line, on its roof, in the open and in the hill.
    const spots: Vector3[] = [feetAt(3, 4, 3), feetAt(26, 4, 5), feetAt(26, 6, 26)];
    for (let z = -2; z <= D + 1; z++) for (let x = -2; x <= W + 1; x++) for (const y of [0, 1, 6]) spots.push(local(x, y, z));
    for (let y = 0; y <= RUNG_TOP; y++) spots.push(local(LADDER.x, y, LADDER.z));
    let enclosed = 0;
    for (const feet of spots) {
      const up = levelSlice(f.ground, feet);
      const lying = levelSlice(f.ground, feet, true);
      const at = `${feet.x},${feet.y},${feet.z}`;
      // The same decision for both, and the same cut but for its height: 2 m over the feet, 1 m lying.
      expect(levelSlice(f.ground, feet, false), at).toEqual(up);
      expect(lying === undefined, at).toBe(up === undefined);
      if (up === undefined) continue;
      enclosed++;
      expect(up.y, at).toBe(feet.y + 4 * bm);
      expect(lying, at).toEqual({ ...up, y: feet.y + 2 * bm });
    }
    expect(enclosed).toBeGreaterThanOrEqual(interior.length);
    expect(enclosed).toBeLessThan(spots.length);

    // The walls are cut down to the window sills, so a low camera sees over them.
    const s = levelSlice(f.ground, local(5, 1, 6), true)!;
    const walls = t.cells.filter((c) => c.x >= 0 && c.x < W && c.z >= 0 && c.z < D && (c.x === 0 || c.x === W - 1 || c.z === 0 || c.z === D - 1) && c.y >= 1 && c.y < 8);
    expect(walls.length).toBeGreaterThan(100);
    for (const c of walls) expect(inSlice(s, cellCentre(c.x, c.y, c.z)), `wall ${c.x},${c.y},${c.z}`).toBe(c.y >= 3);

    // The control passes the pose on, automatic or forced; a cleared slice stays cleared.
    const control = new LevelSliceControl();
    const inside = local(5, 1, 6), outside = feetAt(3, 4, 3);
    expect(control.update(f.ground, inside, inside, true)).toEqual(s);
    expect(control.update(f.ground, inside, inside)).toEqual(levelSlice(f.ground, inside));
    expect(control.update(f.ground, outside, outside, true)).toBeUndefined();
    control.toggle();
    expect(control.update(f.ground, outside, outside, true)?.y).toBe(outside.y + 2 * bm);
    control.toggle();
    expect(control.update(f.ground, inside, inside, true)).toBeUndefined();
  });

  it("does not slice in open air or under a tree", () => {
    expect(levelSlice(f.ground, feetAt(3, 4, 3))).toBeUndefined();
    // Beside the cottage, past its eaves.
    expect(levelSlice(f.ground, local(-2, 0, 4))).toBeUndefined();
    expect(levelSlice(f.ground, local(3, 0, -2))).toBeUndefined();
    // Under the 3 × 3 canopy: covered overhead and one block out, open two blocks out.
    for (let x = 25; x <= 27; x++) for (let z = 4; z <= 6; z++) expect(levelSlice(f.ground, feetAt(x, 4, z)), `canopy ${x},${z}`).toBeUndefined();

    // On the island: spawn, and under the crowns of the trees nearest it (props, not blocks).
    const spawn = seed.find((e) => e.kind === "creature")!.transform.position;
    expect(levelSlice(island, new Vector3(spawn.x, spawn.y, spawn.z))).toBeUndefined();
    const trees = island.store.props.filter((p) => p.assetId.startsWith("flora.tree.")).sort((a, b) => Math.hypot(a.x, a.z) - Math.hypot(b.x, b.z)).slice(0, 5);
    expect(trees).toHaveLength(5);
    for (const tree of trees)
      for (const [dx, dz] of [[0.75, 0], [-0.75, 0], [0, 0.75], [0, -0.75]] as const) {
        const top = island.supportBelow(tree.x + dx, tree.y + 1, tree.z + dz)!.topY;
        expect(levelSlice(island, new Vector3(tree.x + dx, top, tree.z + dz)), `${tree.id} ${dx},${dz}`).toBeUndefined();
      }
  });

  it("does not slice under the eave or on the cottage ladder", () => {
    // Every column of the overhang ring, at the ground.
    let ring = 0;
    for (let z = -1; z <= D; z++)
      for (let x = -1; x <= W; x++) {
        if (inFootprint(x, z)) continue;
        ring++;
        expect(levelSlice(f.ground, local(x, 0, z)), `eave ${x},${z}`).toBeUndefined();
      }
    expect(ring).toBe(2 * (W + 2) + 2 * D);
    // The doorway.
    for (const x of [3, 4]) expect(levelSlice(f.ground, local(x, 1, 0)), `door ${x}`).toBeUndefined();
    // Each rung of the ladder line, up to the top one under the eave, where the roof repair is done.
    expect(RUNG_TOP).toBe(5);
    for (let y = 0; y <= RUNG_TOP; y++) expect(levelSlice(f.ground, local(LADDER.x, y, LADDER.z)), `rung ${y}`).toBeUndefined();
    // Overhead the eave is there: the outward column alone keeps the roof drawn.
    expect(f.ground.exterior(local(LADDER.x, 0, LADDER.z).x, local(LADDER.x, 0, LADDER.z).z)!.topY).toBeGreaterThan(local(LADDER.x, RUNG_TOP, LADDER.z).y + 4 * bm);

    // The island's ladder line, from the ground under the eave to the top rung.
    const top = islandLocal(LADDER.x, RUNG_TOP, LADDER.z);
    const ground = island.supportBelow(top.x, top.y, top.z)!.topY;
    // The ground under the eave is level with the cottage's plinth, so the line has six rungs.
    expect(ground).toBe(islandLocal(LADDER.x, 0, LADDER.z).y);
    for (let y = 0; y <= RUNG_TOP; y++) expect(levelSlice(island, islandLocal(LADDER.x, y, LADDER.z)), `island rung ${y}`).toBeUndefined();
    for (const [x, z] of [[-1, 4], [8, 4], [3, 10], [-1, -1]] as const) {
      const p = islandLocal(x, 0, z);
      const feet = island.supportBelow(p.x, p.y + 2, p.z)!.topY;
      expect(levelSlice(island, new Vector3(p.x, feet, p.z)), `island eave ${x},${z}`).toBeUndefined();
    }
  });

  it("the manual toggle forces and clears the slice", () => {
    const control = new LevelSliceControl();
    const outside = feetAt(3, 4, 3);
    const inside = local(3, 1, 4);
    expect(control.mode).toBe("auto");
    expect(control.update(f.ground, outside, outside)).toBeUndefined();
    expect(control.update(f.ground, inside, inside)).toEqual(levelSlice(f.ground, inside));
    expect(control.drawn).toEqual(levelSlice(f.ground, inside));

    // A drawn slice: the toggle clears it, enclosed or not.
    control.toggle();
    expect(control.mode).toBe("cleared");
    expect(control.update(f.ground, inside, inside)).toBeUndefined();
    expect(control.drawn).toBeUndefined();
    // No slice drawn: the toggle forces one at the feet, in open air too.
    control.toggle();
    expect(control.mode).toBe("forced");
    expect(control.update(f.ground, outside, outside)).toEqual({ x: outside.x, y: outside.y + 4 * bm, z: outside.z, radius: 6 });
    // Forced without a focus (the camera far off), it centres on the orbit target's feet.
    expect(control.update(f.ground, undefined, inside)).toEqual({ x: inside.x, y: inside.y + 4 * bm, z: inside.z, radius: 6 });
    expect(control.update(undefined, inside, inside)).toBeUndefined();
    control.toggle();
    expect(control.mode).toBe("forced");
    expect(control.update(f.ground, inside, inside)).toBeDefined();
    control.toggle();
    expect(control.mode).toBe("cleared");
    // Without a focus, auto draws nothing.
    expect(new LevelSliceControl().update(f.ground, undefined, inside)).toBeUndefined();
  });

  it("stands an orbit target on the floor below it, or on top of the hill a pan buried it in", () => {
    const out = new Vector3();
    // In the cottage's air: its floor, where the close camera's slice is drawn.
    const inside = local(3, 1, 4);
    expect(orbitFeet(f.ground, new Vector3(inside.x, inside.y + 1.3, inside.z), out)).toEqual(inside);
    expect(levelSlice(f.ground, out)).toBeDefined();
    // A pan keeps the target's height, so it can end up inside a hill. Taken as feet there, it would cut
    // a 6 m hole in the hillside; it stands on the hill's top instead, under open sky.
    const buried = feetAt(26, 6, 26).add(new Vector3(0, 0.25, 0));
    expect(levelSlice(f.ground, buried)).toBeDefined();
    expect(orbitFeet(f.ground, buried, out)).toEqual(feetAt(26, 13, 26));
    expect(levelSlice(f.ground, out)).toBeUndefined();
    // Over the open floor, and in place (the scene reuses one vector).
    const air = feetAt(3, 9, 3);
    expect(orbitFeet(f.ground, air, air)).toEqual(feetAt(3, 4, 3));
    // Off the volume there is no support: the target is kept.
    const off = new Vector3(origin.x - 3, 1, origin.z - 3);
    expect(orbitFeet(f.ground, off, out)).toEqual(off);
  });

  it("cuts the terrain's own view material, so props keep theirs and shadows keep the roof", () => {
    const base = voxelMaterial({ fx: false });
    const terrain = new BlockTerrain(compileLooks(f.rules.materials), base);
    terrain.publish({ kind: "baseline", store: f.store, previous: undefined, changedChunks: [], changedBodies: [], changedCells: undefined, cellBodies: undefined, changedScenery: [] });
    terrain.process(Infinity);
    const meshes = terrain.group.children as Mesh[];
    expect(meshes.length).toBeGreaterThan(0);
    const material = meshes[0]!.material as Material;
    for (const m of meshes) {
      expect(m.material).toBe(material);
      // The shadow pass draws the default depth material, which no slice reaches.
      expect(m.customDepthMaterial).toBeUndefined();
    }
    expect(material).not.toBe(base);
    expect(material.customProgramCacheKey()).not.toBe(base.customProgramCacheKey());
    expect(meshes.filter((m) => m.name.endsWith("_coarse")).every((m) => m.castShadow)).toBe(true);

    const compile = () => {
      const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
      material.onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
      return shader;
    };
    const shader = compile();
    // The base material's own hooks still run (the moonlit grade), then the cut.
    expect(shader.fragmentShader).toContain("uNight");
    expect(shader.fragmentShader).toMatch(/discard/);
    const uniform = shader.uniforms.uSlice as { value: { toArray(): number[] } };
    expect(uniform.value.toArray()).toEqual([0, 0, 0, 0]);
    const s = levelSlice(f.ground, local(3, 1, 4))!;
    terrain.setSlice(s);
    expect(terrain.slice).toEqual(s);
    expect(uniform.value.toArray()).toEqual([s.x, s.y, s.z, s.radius]);
    // A program compiled later shares the same slice.
    expect((compile().uniforms.uSlice as typeof uniform).value).toBe(uniform.value);
    terrain.setSlice(undefined);
    expect(terrain.slice).toBeUndefined();
    expect(uniform.value.toArray()[3]).toBe(0);
    // The base voxel material is untouched.
    const plain = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
    base.onBeforeCompile(plain, undefined as unknown as WebGLRenderer);
    expect(plain.fragmentShader).not.toMatch(/uSlice/);
    terrain.dispose();
  });
});

describe("level slice on entities", () => {
  const base = "https://fixture.invalid/";
  const lib = new AssetLibrary(base);
  beforeAll(async () => {
    vi.stubGlobal("ProgressEvent", Event); // GLTFLoader reports fetch progress through this browser event.
    vi.stubGlobal("fetch", async (request: Request | string) => {
      const path = (typeof request === "string" ? request : request.url).slice(base.length);
      return new Response(new Uint8Array(await readFile(new URL("../../../../../assets/runtime/" + path, import.meta.url))));
    });
    await lib.loadManifest();
  });
  afterAll(() => vi.unstubAllGlobals());

  const seedDoor = seed.find((e) => e.assetId === "furniture.door")!;
  const seedBed = seed.find((e) => e.assetId === "furniture.bed")!;
  const seedCreature = seed.find((e) => e.kind === "creature")!;
  /** A placed object of the seed moved to block `anchor` of the fixture, its transform at its footprint's centre. */
  function placed(e: Entity, id: string, anchor: { x: number; y: number; z: number }, rotation: number): Entity {
    const { width, depth } = e.construction!.footprint;
    const [w, d] = rotation % 2 ? [depth, width] : [width, depth];
    const position = { x: origin.x + (anchor.x + w / 2) * bm, y: origin.y + anchor.y * bm, z: origin.z + (anchor.z + d / 2) * bm };
    return { ...structuredClone(e), id, transform: { position, yaw: (rotation * Math.PI) / 2 }, construction: { ...e.construction!, anchor, rotation } };
  }
  const doorway = t.objects[0]!;
  const bedPlace = t.objects.find((o) => o.itemType === "furniture.bed")!;
  /** The cottage's door, and the same door at the same height but 9 m from the slice's centre. */
  const inner = placed(seedDoor, "ent_000101", { x: COTTAGE_AT.x + doorway.x, y: COTTAGE_AT.y + doorway.y, z: COTTAGE_AT.z + doorway.z }, doorway.rotation);
  const outer = placed(seedDoor, "ent_000102", { x: 2, y: COTTAGE_AT.y + doorway.y, z: 28 }, doorway.rotation);
  const bed = placed(seedBed, "ent_000103", { x: COTTAGE_AT.x + bedPlace.x, y: COTTAGE_AT.y + bedPlace.y, z: COTTAGE_AT.z + bedPlace.z }, bedPlace.rotation);
  const feet = local(3, 1, 4);
  const standing: Entity = { ...structuredClone(seedCreature), id: "ent_000104", transform: { position: { x: feet.x, y: feet.y, z: feet.z }, yaw: 0 } };
  const bedTop = lib.definition("furniture.bed")?.boundsMeters.max.y ?? 0.625;
  const lying: Entity = { ...structuredClone(seedCreature), id: "ent_000105", transform: { position: { ...bed.transform.position, y: bed.transform.position.y + bedTop }, yaw: 0 } };

  async function scene() {
    const store = new WorldStore();
    for (const e of [inner, outer, bed, standing, lying]) store.entities.set(e.id, e);
    const registry = new EntityRegistry(lib, f.store.volume);
    registry.ground = f.ground;
    const interp = new PoseInterpolator();
    registry.sync(store, interp, 0, 0);
    await Promise.all([inner, bed, standing].map((e) => lib.get(e.assetId)));
    registry.sync(store, interp, 0, 0);
    registry.group.updateMatrixWorld(true);
    expect(registry.warnings).toEqual([]);
    return registry;
  }
  const meshes = (root: Object3D) => {
    const out: Mesh[] = [];
    root.traverse((o) => {
      if (o instanceof Mesh) out.push(o);
    });
    expect(out.length).toBeGreaterThan(0);
    return out;
  };
  /** The materials each mesh draws with, as a snapshot. */
  const drawn = (root: Object3D) => meshes(root).map((m) => m.material);
  /** Whether a mesh's view material is cut by a slice: its program reads the slice uniform. */
  const sliced = (m: Mesh) => {
    const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
    (m.material as Material).onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
    return (shader.uniforms.uSlice as { value: { toArray(): number[] } } | undefined)?.value.toArray();
  };

  it("cuts a door that spans the plane inside the radius, and not the same door outside it, shadows whole", async () => {
    const registry = await scene();
    const s = levelSlice(f.ground, feet)!;
    const door = registry.object(inner.id)!;
    const far = registry.object(outer.id)!;
    // The door spans the plane: its top is 0.8 m above it, its foot below it.
    const box = new Box3().setFromObject(door);
    expect(box.min.y).toBeLessThan(s.y);
    expect(box.max.y).toBeGreaterThan(s.y + 0.5);
    const before = { door: drawn(door), far: drawn(far) };

    registry.setSlice(s);
    for (const m of meshes(door)) {
      expect(sliced(m), m.name).toEqual([s.x, s.y, s.z, s.radius]);
      expect(m.castShadow).toBe(true);
      expect(m.customDepthMaterial).toBeUndefined();
    }
    expect(drawn(far)).toEqual(before.far);
    for (const m of meshes(far)) expect(sliced(m), m.name).toBeUndefined();
    // Only the part above the plane goes: the fragment rule is the terrain's.
    expect(inSlice(s, new Vector3(box.getCenter(new Vector3()).x, box.max.y - 0.1, box.max.z))).toBe(true);
    expect(inSlice(s, new Vector3(box.getCenter(new Vector3()).x, s.y - 0.1, box.max.z))).toBe(false);

    // A pick passes through the cut part, and still meets the part below the plane.
    const across = (y: number) => new Raycaster(new Vector3(box.getCenter(new Vector3()).x, y, box.min.z - 2), new Vector3(0, 0, 1));
    expect(registry.pick(across(s.y + 0.4))).toBeUndefined();
    expect(registry.pick(across(s.y - 0.4))).toBe(inner.id);
    registry.setSlice(undefined);
    expect(registry.pick(across(s.y + 0.4))).toBe(inner.id);
  });

  it("never cuts a creature, standing at the slice's centre or lying on the bed", async () => {
    const registry = await scene();
    const s = levelSlice(f.ground, feet)!;
    const up = registry.object(standing.id)!;
    const abed = registry.object(lying.id)!;
    // The standing creature's head reaches the plane by construction (2.06 m of body, 2 m of headroom).
    expect(new Box3().setFromObject(up).max.y).toBeGreaterThan(s.y);
    const before = { up: drawn(up), abed: drawn(abed), bed: drawn(registry.object(bed.id)!) };
    registry.setSlice(s);
    expect(drawn(up)).toEqual(before.up);
    expect(drawn(abed)).toEqual(before.abed);
    for (const m of [...meshes(up), ...meshes(abed)]) expect(sliced(m), m.name).toBeUndefined();
    // The bed lies wholly below the plane, so it is not cut either.
    expect(drawn(registry.object(bed.id)!)).toEqual(before.bed);
    // A pick at the standing creature's head still finds it.
    const head = new Box3().setFromObject(up);
    const ray = new Raycaster(new Vector3(feet.x, head.max.y + 1, feet.z), new Vector3(0, -1, 0));
    expect(registry.pick(ray)).toBe(standing.id);
  });

  it("keeps the bed and the sleeper whole under the lower cut", async () => {
    const registry = await scene();
    const s = levelSlice(f.ground, local(5, 1, 6), true)!;
    const bedObject = registry.object(bed.id)!;
    const abed = registry.object(lying.id)!;
    expect(new Box3().setFromObject(bedObject).max.y).toBeLessThan(s.y);
    // Part of the sleeper is over the cut; it is a creature, so it is drawn whole all the same.
    expect(new Box3().setFromObject(abed).max.y).toBeGreaterThan(s.y);
    const before = { bed: drawn(bedObject), abed: drawn(abed) };
    registry.setSlice(s);
    expect(drawn(bedObject)).toEqual(before.bed);
    expect(drawn(abed)).toEqual(before.abed);
    // The door, which stands taller, is cut.
    expect(sliced(meshes(registry.object(inner.id)!)[0]!)).toEqual([s.x, s.y, s.z, s.radius]);
  });

  it("restores every entity when the slice clears or the toggle clears it", async () => {
    const registry = await scene();
    const ids = [inner, outer, bed, standing, lying].map((e) => e.id);
    const snapshot = () => ids.map((id) => drawn(registry.object(id)!));
    const before = snapshot();
    const s = levelSlice(f.ground, feet)!;
    registry.setSlice(s);
    expect(snapshot()).not.toEqual(before);
    registry.setSlice(undefined);
    expect(snapshot()).toEqual(before);

    // Through the `c` toggle: auto slices inside, the toggle clears it, and forces it again.
    const control = new LevelSliceControl();
    registry.setSlice(control.update(f.ground, feet, feet));
    expect(sliced(meshes(registry.object(inner.id)!)[0]!)).toBeDefined();
    control.toggle();
    registry.setSlice(control.update(f.ground, feet, feet));
    expect(snapshot()).toEqual(before);
    control.toggle();
    registry.setSlice(control.update(f.ground, feet, feet));
    expect(sliced(meshes(registry.object(inner.id)!)[0]!)).toEqual([s.x, s.y, s.z, s.radius]);
    // The slice moving away from the door restores it as well.
    registry.setSlice(levelSlice(f.ground, feetAt(3, 4, 3)) ?? { x: origin.x + 1, y: 0.5, z: origin.z + 1, radius: 6 });
    expect(drawn(registry.object(inner.id)!)).toEqual(before[0]);
  });
});
