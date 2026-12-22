// The see-through bubble (plan 6): the cottage's own template on a test floor, and the island's stamped
// cottage, ladder line and trees.
import { parse, type BlockWorld, type Entity } from "@symbios/contracts";
import { readFileSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { gunzipSync } from "node:zlib";
import { Box3, type Camera, type Material, Mesh, type Object3D, type PerspectiveCamera, Raycaster, ShaderLib, Vector2, Vector3, type Vector4, type WebGLProgramParametersWithUniforms, type WebGLRenderer } from "three";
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
import { CameraRig } from "./camera.ts";
import { EntityRegistry } from "./entities.ts";
import { bubbleAt, BubbleControl, cutAmount, drawnHit, enclosed, orbitFeet, RADIUS_METERS, RIM_METERS, viewFrom, type SightBubble } from "./sight-bubble.ts";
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

/** The follow camera on a target at `feet`: its height, yaw and pitch, in either projection. */
function follow(feet: Vector3, yaw: number, pitch = 0.48, perspective = true, height = 4.2): Camera {
  const rig = new CameraRig();
  rig.setAspect(16 / 9);
  rig.go({ target: [feet.x, feet.y + 0.9, feet.z], yaw, pitch, height, perspective }, true);
  rig.update(0);
  rig.active.updateMatrixWorld();
  return rig.active;
}
const YAWS = [0, 0.45, 1.2, 2, 2.9, -2.49, -1.57, -0.7];
/** The terrain of the fixture as it is drawn, to look at through the bubble. */
const drawnTerrain = () => {
  const terrain = new BlockTerrain(compileLooks(f.rules.materials), voxelMaterial({ fx: false }));
  terrain.publish({ kind: "baseline", store: f.store, previous: undefined, changedChunks: [], changedBodies: [], changedCells: undefined, cellBodies: undefined, changedScenery: [] });
  terrain.process(Infinity);
  terrain.group.updateMatrixWorld(true);
  return terrain;
};
/** A ray from the camera through a world point. */
const rayThrough = (cam: Camera, p: Vector3) => {
  const ndc = p.clone().project(cam);
  const ray = new Raycaster();
  ray.setFromCamera(new Vector2(ndc.x, ndc.y), cam as PerspectiveCamera);
  return ray;
};

describe("sight bubble", () => {
  it("cuts the roof on the sight line, and leaves the roof off to the side", () => {
    const feet = local(5, 1, 6);
    for (const perspective of [true, false]) {
      const cam = follow(feet, 0.45, 1.1, perspective);
      const s = bubbleAt(f.ground, feet, viewFrom(cam));
      const at = `perspective ${perspective}`;
      const ray = rayThrough(cam, s.body as Vector3);
      const terrain = drawnTerrain();
      const roof = ray.intersectObjects(terrain.group.children.filter((m) => m.visible), false)[0]!;
      expect(roof.point.y, at).toBeGreaterThan(feet.y + 3.5);
      expect(cutAmount(s, roof.point), at).toBe(1);
      const aside = roof.point.clone().add(new Vector3(-2 * RADIUS_METERS, 0, 0));
      expect(cutAmount(s, aside), at).toBe(0);
      terrain.dispose();
    }
  });

  it("is a round hole on screen, the same size at every depth, with a soft rim", () => {
    const feet = local(3, 1, 4);
    for (const perspective of [true, false]) {
      const cam = follow(feet, 0.45, 0.9, perspective);
      const s = bubbleAt(f.ground, feet, viewFrom(cam));
      const right = new Vector3().setFromMatrixColumn(cam.matrixWorld, 0);
      const up = new Vector3().setFromMatrixColumn(cam.matrixWorld, 1);
      const eye = new Vector3().setFromMatrixPosition(cam.matrixWorld);
      const body = new Vector3().copy(s.body as Vector3);
      for (const share of [0.3, 0.5]) // how far from the body to the camera: both above the roof or outside the walls
        for (let i = 0; i < 12; i++) {
          const out = right.clone().multiplyScalar(Math.cos((i * Math.PI) / 6)).addScaledVector(up, Math.sin((i * Math.PI) / 6));
          const put = (r: number) => {
            const at = body.clone().addScaledVector(out, r);
            const back = perspective ? eye.clone().sub(at).multiplyScalar(share) : new Vector3().setFromMatrixColumn(cam.matrixWorld, 2).multiplyScalar(4 + 4 * share);
            return at.add(back);
          };
          const at = `perspective ${perspective}, share ${share}, spoke ${i}`;
          expect(cutAmount(s, put(RADIUS_METERS + 0.01)), at).toBe(0);
          if (perspective && share === 0.3) continue; // inside the room on the low spokes
          const mid = cutAmount(s, put(RADIUS_METERS - RIM_METERS / 2));
          if (i <= 6) expect(mid, at).toBeCloseTo(0.5, 5);
          if (i <= 6) expect(cutAmount(s, put(RADIUS_METERS - RIM_METERS - 0.01)), at).toBe(1);
        }
    }
  });

  it("clears every sight line to the creature, standing or lying, and keeps the floor and the walls behind it", () => {
    const terrain = drawnTerrain();
    const drawn = terrain.group.children.filter((m) => m.visible);
    let cut = 0;
    for (const [x, z] of [[5, 6], [3, 4], [1, 1], [6, 8], [1, 8]] as const)
      for (const yaw of YAWS)
        for (const pitch of [0.25, 0.48, 1.2])
          for (const perspective of [true, false]) {
            const feet = local(x, 1, z);
            const cam = follow(feet, yaw, pitch, perspective);
            const s = bubbleAt(f.ground, feet, viewFrom(cam));
            const at = `${x},${z} yaw ${yaw} pitch ${pitch} perspective ${perspective}`;
            // The body's column, from the ankles to the head.
            for (const h of [0.3, 0.6, 0.9, 1.3, 1.8]) {
              const p = feet.clone().add(new Vector3(0, h, 0));
              const ray = rayThrough(cam, p);
              ray.far = ray.ray.origin.distanceTo(p);
              const hits = ray.intersectObjects(drawn, false);
              cut += hits.length;
              expect(drawnHit(hits, s), `${at} height ${h}`).toBeUndefined();
            }
          }
    expect(cut).toBeGreaterThan(200);

    let ended = 0;
    // Through the bubble nothing is hollow: every ray inside it ends on the floor or on a wall round the
    // creature's room, never past them, and the floor and inner faces are whole.
    for (const yaw of YAWS)
      for (const pitch of [0.25, 0.48, 1.2]) {
        const feet = local(5, 1, 6);
        const cam = follow(feet, yaw, pitch);
        const s = bubbleAt(f.ground, feet, viewFrom(cam));
        for (const c of t.cells.filter((c) => c.y === 0 && c.x >= 1 && c.x < W - 1 && c.z >= 1 && c.z < D - 1))
          expect(cutAmount(s, cellCentre(c.x, 1, c.z).setY(feet.y)), `floor ${c.x},${c.z} yaw ${yaw}`).toBe(0);
        const right = new Vector3().setFromMatrixColumn(cam.matrixWorld, 0);
        const up = new Vector3().setFromMatrixColumn(cam.matrixWorld, 1);
        for (let i = -6; i <= 6; i++)
          for (let j = -6; j <= 6; j++) {
            const p = new Vector3().copy(s.body as Vector3).addScaledVector(right, (i / 6) * RADIUS_METERS).addScaledVector(up, (j / 6) * RADIUS_METERS);
            const hits = rayThrough(cam, p).intersectObjects(drawn, false);
            const end = drawnHit(hits, s);
            const at = `yaw ${yaw} pitch ${pitch} ${i},${j}`;
            if (cutAmount(s, (hits[0]?.point ?? s.body) as Vector3) < 0.5) continue;
            // The sight line leaves the room through a surface, or through the doorway or a window.
            const box = new Box3(new Vector3().copy(s.room.min as Vector3), new Vector3().copy(s.room.max as Vector3));
            const far = p.clone().addScaledVector(rayThrough(cam, p).ray.direction, 20);
            const out = new Raycaster(far, rayThrough(cam, p).ray.direction.clone().negate()).ray.intersectBox(box, new Vector3());
            if (out === null) continue;
            const past = out.addScaledVector(rayThrough(cam, p).ray.direction, 0.01);
            const solid = f.ground.solidAt({ x: Math.floor((past.x - origin.x) / bm), y: Math.floor((past.y - origin.y) / bm), z: Math.floor((past.z - origin.z) / bm) });
            if (!solid) continue;
            ended++;
            expect(end, at).toBeDefined();
            expect(end!.point.distanceTo(past), at).toBeLessThan(0.05);
          }
      }
    expect(ended).toBeGreaterThan(1000);
    terrain.dispose();
  });

  it("measures the room round the creature, whatever door or window its cell faces", () => {
    const view = viewFrom(follow(local(3, 1, 4), 0.45));
    const lo = local(1, 1, 1), hi = local(W - 2, 1, D - 2);
    for (const [x, z] of interior) {
      const { room } = bubbleAt(f.ground, local(x, 1, z), view);
      if (z > 8 || z < 1) continue;
      expect([room.min.x, room.min.y, room.min.z], `${x},${z}`).toEqual([lo.x - bm / 2, lo.y, lo.z - bm / 2]);
      expect([room.max.x, room.max.y, room.max.z], `${x},${z}`).toEqual([hi.x + bm / 2, lo.y + 4 * bm, hi.z + bm / 2]);
    }
    // On a bed (or a stool) the room still reaches down to the floor.
    const abed = local(5, 1, 6).add(new Vector3(0, 0.45, 0));
    expect(bubbleAt(f.ground, abed, view).room.min.y).toBe(lo.y);
  });

  it("stays closed in open air or under a tree", () => {
    expect(enclosed(f.ground, feetAt(3, 4, 3))).toBe(false);
    // Beside the cottage, past its eaves.
    expect(enclosed(f.ground, local(-2, 0, 4))).toBe(false);
    expect(enclosed(f.ground, local(3, 0, -2))).toBe(false);
    // Under the 3 × 3 canopy: covered overhead and one block out, open two blocks out.
    for (let x = 25; x <= 27; x++) for (let z = 4; z <= 6; z++) expect(enclosed(f.ground, feetAt(x, 4, z)), `canopy ${x},${z}`).toBe(false);

    // On the island: spawn, and under the crowns of the trees nearest it (props, not blocks).
    const spawn = seed.find((e) => e.kind === "creature")!.transform.position;
    expect(enclosed(island, new Vector3(spawn.x, spawn.y, spawn.z))).toBe(false);
    const trees = island.store.props.filter((p) => p.assetId.startsWith("flora.tree.")).sort((a, b) => Math.hypot(a.x, a.z) - Math.hypot(b.x, b.z)).slice(0, 5);
    expect(trees).toHaveLength(5);
    for (const tree of trees)
      for (const [dx, dz] of [[0.75, 0], [-0.75, 0], [0, 0.75], [0, -0.75]] as const) {
        const top = island.supportBelow(tree.x + dx, tree.y + 1, tree.z + dz)!.topY;
        expect(enclosed(island, new Vector3(tree.x + dx, top, tree.z + dz)), `${tree.id} ${dx},${dz}`).toBe(false);
      }
  });

  it("stays closed under the eave and on the cottage ladder", () => {
    // Every column of the overhang ring, at the ground.
    let ring = 0;
    for (let z = -1; z <= D; z++)
      for (let x = -1; x <= W; x++) {
        if (inFootprint(x, z)) continue;
        ring++;
        expect(enclosed(f.ground, local(x, 0, z)), `eave ${x},${z}`).toBe(false);
      }
    expect(ring).toBe(2 * (W + 2) + 2 * D);
    // The doorway.
    for (const x of [3, 4]) expect(enclosed(f.ground, local(x, 1, 0)), `door ${x}`).toBe(false);
    // Each rung of the ladder line, up to the top one under the eave, where the roof repair is done.
    expect(RUNG_TOP).toBe(5);
    for (let y = 0; y <= RUNG_TOP; y++) expect(enclosed(f.ground, local(LADDER.x, y, LADDER.z)), `rung ${y}`).toBe(false);
    // Overhead the eave is there: the outward column alone keeps the roof drawn.
    expect(f.ground.exterior(local(LADDER.x, 0, LADDER.z).x, local(LADDER.x, 0, LADDER.z).z)!.topY).toBeGreaterThan(local(LADDER.x, RUNG_TOP, LADDER.z).y + 4 * bm);

    // The island's ladder line, from the ground under the eave to the top rung.
    const top = islandLocal(LADDER.x, RUNG_TOP, LADDER.z);
    const ground = island.supportBelow(top.x, top.y, top.z)!.topY;
    // The ground under the eave is level with the cottage's plinth, so the line has six rungs.
    expect(ground).toBe(islandLocal(LADDER.x, 0, LADDER.z).y);
    for (let y = 0; y <= RUNG_TOP; y++) expect(enclosed(island, islandLocal(LADDER.x, y, LADDER.z)), `island rung ${y}`).toBe(false);
    for (const [x, z] of [[-1, 4], [8, 4], [3, 10], [-1, -1]] as const) {
      const p = islandLocal(x, 0, z);
      const feet = island.supportBelow(p.x, p.y + 2, p.z)!.topY;
      expect(enclosed(island, new Vector3(p.x, feet, p.z)), `island eave ${x},${z}`).toBe(false);
    }
  });

  it("opens when enclosed, and the manual toggle forces and clears it", () => {
    const control = new BubbleControl();
    const outside = feetAt(3, 4, 3);
    const inside = local(3, 1, 4);
    const view = viewFrom(follow(inside, 0.45));
    const full = (feet: Vector3) => bubbleAt(f.ground, feet, view);
    const step = (focus: Vector3 | undefined, centre: Vector3 | undefined) => control.update(f.ground, focus, centre, view, 1);
    expect(control.mode).toBe("auto");
    expect(step(outside, outside)).toBeUndefined();
    expect(control.open).toBe(false);
    expect(step(inside, inside)).toEqual(full(inside));
    expect(control.open).toBe(true);

    // Open: the toggle clears it, enclosed or not.
    control.toggle();
    expect(control.mode).toBe("cleared");
    expect(step(inside, inside)).toBeUndefined();
    expect(control.open).toBe(false);
    // Closed: the toggle forces one, in open air too.
    control.toggle();
    expect(control.mode).toBe("forced");
    expect(step(outside, outside)).toEqual(full(outside));
    // Forced without a focus (the camera far off), it centres on the orbit target's feet.
    expect(step(undefined, inside)).toEqual(full(inside));
    expect(control.update(undefined, inside, inside, view, 1)).toBeUndefined();
    control.toggle();
    expect(control.mode).toBe("forced");
    expect(step(inside, inside)).toBeDefined();
    control.toggle();
    expect(control.mode).toBe("cleared");
    // Without a focus, auto draws nothing.
    expect(new BubbleControl().update(f.ground, undefined, inside, view, 1)).toBeUndefined();
  });

  it("eases fully open and fully closed over about 0.2 s", () => {
    const control = new BubbleControl();
    const inside = local(3, 1, 4), outside = feetAt(3, 4, 3);
    const view = viewFrom(follow(inside, 0.45));
    const run = (feet: Vector3 | undefined, frames: number) => Array.from({ length: frames }, () => control.update(f.ground, feet, feet, view, 1 / 60)?.radius ?? 0);
    const opening = run(inside, 14);
    expect(opening[0]).toBeGreaterThan(0);
    expect(opening[0]).toBeLessThan(RADIUS_METERS / 4);
    for (let i = 1; i < opening.length; i++) expect(opening[i]!).toBeGreaterThanOrEqual(opening[i - 1]!);
    expect(opening[10]).toBeLessThan(RADIUS_METERS);
    expect(opening.at(-1)).toBe(RADIUS_METERS);
    // Closing keeps the place it was open at, also once there is no focus left.
    const closing = control.update(f.ground, undefined, undefined, view, 1 / 60)!;
    expect(control.open).toBe(false);
    expect(closing.body).toEqual(bubbleAt(f.ground, inside, view).body);
    expect(closing.radius).toBeLessThan(RADIUS_METERS);
    const rest = run(outside, 13);
    expect(rest[4]).toBeGreaterThan(0);
    expect(rest.at(-1)).toBe(0);
    expect(control.update(f.ground, outside, outside, view, 1 / 60)).toBeUndefined();
    // A press while it closes opens it again: the toggle follows the wanted state, not the radius.
    run(inside, 14);
    control.toggle();
    run(inside, 3);
    control.toggle();
    expect(control.mode).toBe("forced");
  });

  it("stands an orbit target on the floor below it, or on top of the hill a pan buried it in", () => {
    const out = new Vector3();
    // In the cottage's air: its floor, where the close camera's bubble opens.
    const inside = local(3, 1, 4);
    expect(orbitFeet(f.ground, new Vector3(inside.x, inside.y + 1.3, inside.z), out)).toEqual(inside);
    expect(enclosed(f.ground, out)).toBe(true);
    // A pan keeps the target's height, so it can end up inside a hill. Taken as feet there, it would open
    // the hillside; it stands on the hill's top instead, under open sky.
    const buried = feetAt(26, 6, 26).add(new Vector3(0, 0.25, 0));
    expect(enclosed(f.ground, buried)).toBe(true);
    expect(orbitFeet(f.ground, buried, out)).toEqual(feetAt(26, 13, 26));
    expect(enclosed(f.ground, out)).toBe(false);
    // Over the open floor, and in place (the scene reuses one vector).
    const air = feetAt(3, 9, 3);
    expect(orbitFeet(f.ground, air, air)).toEqual(feetAt(3, 4, 3));
    // Off the volume there is no support: the target is kept.
    const off = new Vector3(origin.x - 3, 1, origin.z - 3);
    expect(orbitFeet(f.ground, off, out)).toEqual(off);
  });

  it("cuts the terrain's own view material, so props keep theirs and shadows keep the roof", () => {
    const base = voxelMaterial({ fx: false });
    const terrain = drawnTerrain();
    const meshes = terrain.group.children as Mesh[];
    expect(meshes.length).toBeGreaterThan(0);
    const material = meshes[0]!.material as Material;
    for (const m of meshes) {
      expect(m.material).toBe(material);
      // The shadow pass draws the default depth material, which no bubble reaches.
      expect(m.customDepthMaterial).toBeUndefined();
    }
    expect(material).not.toBe(base);
    expect(material.transparent).toBe(false);
    expect(material.customProgramCacheKey()).not.toBe(base.customProgramCacheKey());
    expect(meshes.filter((m) => m.name.endsWith("_coarse")).every((m) => m.castShadow)).toBe(true);

    const compile = () => {
      const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
      material.onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
      return shader;
    };
    const shader = compile();
    // The base material's own hooks still run (the moonlit grade), then the cut, on the constants of the rule.
    expect(shader.fragmentShader).toContain("uNight");
    expect(shader.fragmentShader).toMatch(/discard/);
    expect(shader.fragmentShader).toContain(`RIM = ${RIM_METERS / RADIUS_METERS}`);
    const uniform = shader.uniforms.uBubble as { value: Vector4[] };
    const rows = () => uniform.value.map((v) => v.toArray());
    expect(rows()[1]![3]).toBe(0);
    const feet = local(3, 1, 4);
    const s = bubbleAt(f.ground, feet, viewFrom(follow(feet, 0.45)));
    terrain.setBubble(s);
    expect(terrain.bubble).toEqual(s);
    expect(rows()[0]).toEqual([s.view.x, s.view.y, s.view.z, 1]);
    expect(rows()[1]).toEqual([s.body.x, s.body.y, s.body.z, s.radius]);
    // A program compiled later shares the same bubble.
    expect((compile().uniforms.uBubble as typeof uniform).value).toBe(uniform.value);
    terrain.setBubble(undefined);
    expect(terrain.bubble).toBeUndefined();
    expect(rows()[1]![3]).toBe(0);
    // The base voxel material is untouched.
    const plain = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
    base.onBeforeCompile(plain, undefined as unknown as WebGLRenderer);
    expect(plain.fragmentShader).not.toMatch(/uBubble/);
    terrain.dispose();
  });
});

describe("sight bubble on entities", () => {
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
  /** The cottage's door, and the same door at the same height but 9 m away. */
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
  /** Whether a mesh's view material is cut by the bubble: its program reads the bubble uniform. */
  const bubbled = (m: Mesh) => {
    const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
    (m.material as Material).onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
    return shader.uniforms.uBubble !== undefined;
  };

  /** A bubble on a creature at `at`, seen from `yaw`. */
  const bubble = (at: Vector3, yaw: number, pitch = 0.48): SightBubble => bubbleAt(f.ground, at, viewFrom(follow(at, yaw, pitch)));

  it("cuts the door in the way, not the same door elsewhere or behind the creature, shadows whole", async () => {
    const registry = await scene();
    const door = registry.object(inner.id)!;
    const far = registry.object(outer.id)!;
    const before = { door: drawn(door), far: drawn(far) };
    // The door is in the −Z wall: a camera at yaw π looks through it at the creature two blocks inside.
    const near = local(3, 1, 3);
    const s = bubble(near, Math.PI);
    registry.setBubble(s);
    for (const m of meshes(door)) {
      expect(bubbled(m), m.name).toBe(true);
      expect(m.castShadow).toBe(true);
      expect(m.customDepthMaterial).toBeUndefined();
    }
    expect(drawn(far)).toEqual(before.far);
    for (const m of meshes(far)) expect(bubbled(m), m.name).toBe(false);

    // A pick passes through what the bubble cuts, and meets the door again once it closes.
    const through = rayThrough(follow(near, Math.PI), new Vector3().copy(s.body as Vector3));
    through.far = 6;
    expect(registry.pick(through)).toBeUndefined();
    registry.setBubble(undefined);
    expect(drawn(door)).toEqual(before.door);
    expect(registry.pick(through)).toBe(inner.id);
    // Seen from the other side the door is behind the creature: a pick from beside the creature finds it, so it is drawn.
    registry.setBubble(bubble(near, 0));
    expect(registry.pick(new Raycaster(near.clone().add(new Vector3(0, 0.8, 0)), new Vector3(0, 0, -1)))).toBe(inner.id);
  });

  it("never cuts a creature nor its bed, but cuts tall furniture on the line to the body", async () => {
    const registry = await scene();
    const all = [standing, lying, bed].map((e) => registry.object(e.id)!);
    const before = all.map(drawn);
    const same = (at: string) => all.forEach((o, i) => drawn(o).forEach((m, j) => expect(m, at).toBe(before[i]![j])));
    // The sleeper on the floor beside the bed, and on the bed itself, from all round and as low as the camera goes.
    const abed = new Vector3(lying.transform.position.x, lying.transform.position.y, lying.transform.position.z);
    for (const at of [local(4, 1, 6), abed])
      for (const yaw of [...YAWS, Math.PI / 2])
        for (const pitch of [0.18, 0.48, 1.2]) {
          registry.setBubble(bubble(at, yaw, pitch));
          same(`${at.toArray()} yaw ${yaw} pitch ${pitch}`);
        }
    // A tall piece standing in the room: cut on the line to the body, whole beside it.
    const near = local(4, 1, 2);
    const tall = registry.object(inner.id)!;
    tall.position.copy(local(4, 1, 5));
    registry.setBubble(bubble(near, 0));
    for (const m of meshes(tall)) expect(bubbled(m), m.name).toBe(true);
    tall.position.x -= 1.2;
    registry.setBubble(bubble(near, 0));
    for (const m of meshes(tall)) expect(bubbled(m), m.name).toBe(false);
    // A pick at the standing creature's head still finds it.
    const head = new Box3().setFromObject(all[0]!);
    const ray = new Raycaster(new Vector3(feet.x, head.max.y + 1, feet.z), new Vector3(0, -1, 0));
    expect(registry.pick(ray)).toBe(standing.id);
  });

  it("restores every entity once the bubble has closed", async () => {
    const registry = await scene();
    const ids = [inner, outer, bed, standing, lying].map((e) => e.id);
    const snapshot = () => ids.map((id) => drawn(registry.object(id)!));
    const before = snapshot();
    const near = local(3, 1, 3);
    const view = viewFrom(follow(near, Math.PI));
    const control = new BubbleControl();
    const step = (dt: number) => registry.setBubble(control.update(f.ground, near, near, view, dt));
    step(1);
    expect(snapshot()).not.toEqual(before);
    control.toggle();
    step(0.05);
    // Still closing: the door keeps the cut copy until the hole is gone.
    expect(snapshot()).not.toEqual(before);
    step(0.2);
    expect(snapshot()).toEqual(before);
    control.toggle();
    step(1);
    expect(bubbled(meshes(registry.object(inner.id)!)[0]!)).toBe(true);
  });
});
