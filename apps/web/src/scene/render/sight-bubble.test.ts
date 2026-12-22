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
import { COTTAGE_AT, cottageFixture, DEFAULT_ORIGIN, DEFAULT_SIZE, editFixture, fixture, floor, type Setter } from "../blocks/test-fixture.ts";
import { PoseInterpolator } from "../stream/interpolation.ts";
import { WorldStore } from "../stream/world-store.ts";
import { AssetLibrary } from "./assets.ts";
import { CameraRig } from "./camera.ts";
import { EntityRegistry } from "./entities.ts";
import { bubbleAt, BubbleControl, bubbleUniforms, drawnHit, enclosed, hiddenByHouse, inBubble, MIDDLE_METERS, NEAR_HEIGHT_METERS, orbitFeet, RADIUS_METERS, standing, viewFrom, writeBubble, type SightBubble, type Subject } from "./sight-bubble.ts";
import { GHOST_COVERAGE, pointsCovered } from "./see-through.ts";
import { voxelMaterial } from "./materials.ts";
import { BlockTerrain, SHADOW_LAYER } from "./terrain-lod.ts";

const t = cottage();
const { w: W, d: D } = COTTAGE;
const ROOF = "clay_tile";
/** The eave over the front wall that the home trip's ladder reaches: local (1, 9, −1) (Task 7). */
const LADDER = { x: 1, z: -1 };
const eave = t.cells.find((c) => c.material === ROOF && c.x === LADDER.x && c.z === LADDER.z && !t.cells.some((o) => o.x === c.x && o.z === c.z && o.y === c.y - 1))!;
/** The ladder's rungs: from the ground to the highest cell with four clear body cells under the eave. */
const RUNG_TOP = eave.y - 4;

const scenery = (set: Setter): void => {
  // A 3 × 3 block canopy, as wide as a small crown, four blocks above the open floor at x 25–27, z 4–6.
  for (let x = 25; x <= 27; x++) for (let z = 4; z <= 6; z++) set(x, 9, z, "plank");
  // A stone hill, its top at block 13 (4.5 m), at x 22–30, z 22–30.
  for (let x = 22; x <= 30; x++) for (let z = 22; z <= 30; z++) for (let y = 4; y <= 12; y++) set(x, y, z, "stone");
};
const f = cottageFixture(scenery);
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
      const s = bubbleAt(f.ground, standing(feet), viewFrom(cam));
      const at = `perspective ${perspective}`;
      const ray = rayThrough(cam, s.body as Vector3);
      const terrain = drawnTerrain();
      const roof = ray.intersectObjects(terrain.group.children.filter((m) => m.visible), false)[0]!;
      expect(roof.point.y, at).toBeGreaterThan(feet.y + 3.5);
      expect(inBubble(s, roof.point), at).toBe(true);
      const aside = roof.point.clone().add(new Vector3(-2 * RADIUS_METERS, 0, 0));
      expect(inBubble(s, aside), at).toBe(false);
      terrain.dispose();
    }
  });

  it("is a round hole on screen, the same size at every depth, with a clean edge", () => {
    const feet = local(3, 1, 4);
    for (const perspective of [true, false]) {
      const cam = follow(feet, 0.45, 0.9, perspective);
      const s = bubbleAt(f.ground, standing(feet), viewFrom(cam));
      const right = new Vector3().setFromMatrixColumn(cam.matrixWorld, 0);
      const up = new Vector3().setFromMatrixColumn(cam.matrixWorld, 1);
      const eye = new Vector3().setFromMatrixPosition(cam.matrixWorld);
      const body = new Vector3().copy(s.body as Vector3);
      const room = new Box3(new Vector3().copy(s.rooms[0].min as Vector3), new Vector3().copy(s.rooms[0].max as Vector3)).expandByVector(new Vector3(-0.02, 0, -0.02));
      let cut = 0;
      for (const share of [0.3, 0.5]) // how far from the body to the camera: both above the roof or outside the walls
        for (let i = 0; i < 12; i++) {
          const out = right.clone().multiplyScalar(Math.cos((i * Math.PI) / 6)).addScaledVector(up, Math.sin((i * Math.PI) / 6));
          const put = (r: number) => {
            const at = body.clone().addScaledVector(out, r);
            const back = perspective ? eye.clone().sub(at).multiplyScalar(share) : new Vector3().setFromMatrixColumn(cam.matrixWorld, 2).multiplyScalar(4 + 4 * share);
            return at.add(back);
          };
          const at = `perspective ${perspective}, share ${share}, spoke ${i}`;
          expect(inBubble(s, put(RADIUS_METERS + 0.01)), at).toBe(false);
          if (perspective && share === 0.3) continue; // inside the room on the low spokes
          // Just within the edge a surface is cut when its sight line goes into the room, which is narrower than the hole.
          const p = put(RADIUS_METERS - 0.01);
          const away = perspective ? p.clone().sub(eye).normalize() : new Vector3().setFromMatrixColumn(cam.matrixWorld, 2).negate();
          const enters = new Raycaster(p, away).ray.intersectsBox(room);
          expect(inBubble(s, p), at).toBe(enters);
          if (enters) cut++;
        }
      expect(cut, `perspective ${perspective}`).toBeGreaterThan(perspective ? 6 : 12);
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
            const s = bubbleAt(f.ground, standing(feet), viewFrom(cam));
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
        const s = bubbleAt(f.ground, standing(feet), viewFrom(cam));
        for (const c of t.cells.filter((c) => c.y === 0 && c.x >= 1 && c.x < W - 1 && c.z >= 1 && c.z < D - 1))
          expect(inBubble(s, cellCentre(c.x, 1, c.z).setY(feet.y)), `floor ${c.x},${c.z} yaw ${yaw}`).toBe(false);
        const right = new Vector3().setFromMatrixColumn(cam.matrixWorld, 0);
        const up = new Vector3().setFromMatrixColumn(cam.matrixWorld, 1);
        for (let i = -6; i <= 6; i++)
          for (let j = -6; j <= 6; j++) {
            const p = new Vector3().copy(s.body as Vector3).addScaledVector(right, (i / 6.1) * RADIUS_METERS).addScaledVector(up, (j / 6.1) * RADIUS_METERS);
            const hits = rayThrough(cam, p).intersectObjects(drawn, false);
            const end = drawnHit(hits, s);
            const at = `yaw ${yaw} pitch ${pitch} ${i},${j}`;
            if (!inBubble(s, hits[0]?.point ?? s.body)) continue;
            // The sight line leaves the room through a surface, or through the doorway or a window.
            const box = new Box3(new Vector3().copy(s.rooms[0].min as Vector3), new Vector3().copy(s.rooms[0].max as Vector3));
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
      const [room] = bubbleAt(f.ground, standing(local(x, 1, z)), view).rooms;
      if (z > 8 || z < 1) continue;
      expect([room.min.x, room.min.y, room.min.z], `${x},${z}`).toEqual([lo.x - bm / 2, lo.y, lo.z - bm / 2]);
      expect([room.max.x, room.max.y, room.max.z], `${x},${z}`).toEqual([hi.x + bm / 2, lo.y + 4 * bm, hi.z + bm / 2]);
    }
    // On a bed (or a stool) the room still reaches down to the floor.
    const abed = local(5, 1, 6).add(new Vector3(0, 0.45, 0));
    expect(bubbleAt(f.ground, standing(abed), view).rooms[0].min.y).toBe(lo.y);
    // Only a room under a roof is lit through the hole.
    expect(bubbleAt(f.ground, standing(abed), view).rooms[0].indoors).toBe(true);
    expect(bubbleAt(f.ground, standing(feetAt(3, 4, 3)), view).rooms[0].indoors).toBe(false);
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
    for (let z = -1; z <= D; z++)
      for (let x = -1; x <= W; x++) {
        if (inFootprint(x, z)) continue;
        const p = islandLocal(x, 0, z);
        const feet = island.supportBelow(p.x, p.y + 2, p.z)!.topY;
        expect(enclosed(island, new Vector3(p.x, feet, p.z)), `island eave ${x},${z}`).toBe(false);
      }
  });

  it("opens at every standing cell inside the cottage", () => {
    expect(interior).toHaveLength(48);
    const homes = [
      { ground: f.ground, cell: local },
      { ground: island, cell: islandLocal },
    ];
    for (const [i, { ground, cell }] of homes.entries())
      for (const [x, z] of interior) {
        const feet = cell(x, 1, z);
        expect(enclosed(ground, feet), `cottage ${i}, cell ${x},${z}`).toBe(true);
        for (const yaw of YAWS)
          for (const pitch of [0.25, 0.48, 1.2]) {
            // A control that has seen nothing yet, as after a seek.
            const s = new BubbleControl().update(ground, standing(feet), feet, follow(feet, yaw, pitch), 4.2, 1);
            const at = `cottage ${i}, cell ${x},${z} yaw ${yaw} pitch ${pitch}`;
            expect(s?.radius, at).toBe(RADIUS_METERS);
            expect(s!.rooms.map((r) => r.indoors), at).toEqual([true]);
          }
      }
  });

  /**
   * A flat-roofed plank hut on the stone floor: `w` × `d` blocks inside, one-block walls, no overhang, and a
   * doorway two blocks wide in the middle of its −Z wall. `clear` blocks are free under the roof.
   */
  const hutFixture = (w: number, d: number, clear: number) => {
    const at = { x: 12, y: 4, z: 12 }, gap = Math.floor((w - 2) / 2);
    const doorway = (x: number) => x === gap || x === gap + 1;
    const built = fixture((set) => {
      floor(set);
      for (let x = -1; x <= w; x++)
        for (let z = -1; z <= d; z++) {
          set(at.x + x, at.y + clear, at.z + z, "plank");
          const wall = x < 0 || x === w || z < 0 || z === d;
          if (wall && !(z < 0 && doorway(x))) for (let y = 0; y < clear; y++) set(at.x + x, at.y + y, at.z + z, "plank");
        }
    }, []);
    const cells: [number, number][] = [];
    for (let z = 0; z < d; z++) for (let x = 0; x < w; x++) cells.push([x, z]);
    return { built, at, ground: built.ground, w, d, doorway, cells, feet: (x: number, z: number, y = 0) => feetAt(at.x + x, at.y + y, at.z + z) };
  };
  const HUTS = [[2, 3], [3, 3], [4, 4], [5, 5]].flatMap(([w, d]) => [4, 6].map((clear) => ({ name: `${w} × ${d}, ${clear} high`, ...hutFixture(w!, d!, clear) })));

  it("opens in a house without eaves too, at every cell and all along its walls", () => {
    for (const h of HUTS) {
      for (const [x, z] of h.cells) {
        const feet = h.feet(x, z);
        // A wall right beside the creature closes that side. Only the two cells that face the doorway stay open to it...
        expect(enclosed(h.ground, feet), `${h.name}, cell ${x},${z}`).toBe(!(z === 0 && h.doorway(x)));
        // ...and there the house behind the creature opens the bubble, as it does on the doorstep.
        for (const yaw of YAWS)
          for (const pitch of [0.25, 0.48, 1.2]) {
            const s = new BubbleControl().update(h.ground, standing(feet), feet, follow(feet, yaw, pitch), 4.2, 1);
            expect(s?.radius, `${h.name}, cell ${x},${z} yaw ${yaw} pitch ${pitch}`).toBe(RADIUS_METERS);
            expect(s!.rooms.at(-1)!.indoors, `${h.name}, cell ${x},${z}`).toBe(true);
          }
      }
      // In by the door, then along the walls: the hole opens in the doorway and never shuts.
      const door = h.w === 2 ? 0 : Math.floor((h.w - 2) / 2);
      const round = [...h.cells.filter(([x, z]) => x === 0 || z === 0 || x === h.w - 1 || z === h.d - 1)].sort(([ax, az], [bx, bz]) => Math.atan2(az - h.d / 2, ax - h.w / 2) - Math.atan2(bz - h.d / 2, bx - h.w / 2));
      const walk = [[door, -5], [door, -1], [door, 0], ...round].map(([x, z]) => h.feet(x!, z!));
      for (const yaw of YAWS) {
        const control = new BubbleControl();
        const open = walk.map((feet) => control.update(h.ground, standing(feet), feet, follow(feet, yaw), 4.2, 1) !== undefined);
        expect(open, `${h.name}, yaw ${yaw}`).toEqual(walk.map((_, i) => i > 0));
      }
    }
  });

  it("stays closed outside a house without eaves: beside its walls, on a ladder against them and on its roof", () => {
    for (const h of HUTS) {
      const closed = (feet: Vector3, at: string) => {
        expect(enclosed(h.ground, feet), `${h.name}, ${at}`).toBe(false);
        for (const yaw of YAWS) expect(new BubbleControl().update(h.ground, standing(feet), feet, follow(feet, yaw), 4.2, 1), `${h.name}, ${at} yaw ${yaw}`).toBeUndefined();
      };
      for (let z = -2; z <= h.d + 1; z++)
        for (let x = -2; x <= h.w + 1; x++) {
          if (x > -2 && x < h.w + 1 && z > -2 && z < h.d + 1) continue;
          if (z === -2 && h.doorway(x)) continue; // the doorstep
          for (let y = 0; y <= 6; y++) closed(h.feet(x, z, y), `outside ${x},${z} at ${y}`);
        }
      const roof = h.ground.exterior(h.feet(0, 1).x, h.feet(0, 1).z)!.topY;
      closed(h.feet(0, 1).setY(roof), "on the roof");
    }
  });

  /** A camera at `yaw` on the creature, then dragged so that it looks at a point `aside` metres to its right. */
  const panned = (at: Vector3, yaw: number, aside: number, height = 4.2) => {
    const right = new Vector3().setFromMatrixColumn(follow(at, yaw).matrixWorld, 0);
    return follow(at.clone().addScaledVector(right, aside), yaw, 0.48, true, height);
  };

  it("opens on the creature while it is indoors, wherever the camera looks, and never on the orbit target by itself", () => {
    const inside = local(3, 1, 4), outside = feetAt(3, 4, 3);
    for (const yaw of YAWS)
      for (const aside of [0, 1.2, -2.5]) {
        const cam = panned(inside, yaw, aside);
        const orbit = local(3, 1, 4).add(new Vector3(aside, 0, 0));
        const at = `yaw ${yaw} aside ${aside}`;
        expect(new BubbleControl().update(f.ground, standing(inside), orbit, cam, 4.2, 1), at).toEqual(bubbleAt(f.ground, standing(inside), viewFrom(cam)));
        // The camera looks into the cottage, but the creature is outdoors, or there is none.
        expect(new BubbleControl().update(f.ground, standing(outside), inside, cam, 4.2, 1), at).toBeUndefined();
        expect(new BubbleControl().update(f.ground, undefined, inside, cam, 4.2, 1), at).toBeUndefined();
      }
    // From the closest zoom out to where the creature is a few pixels tall.
    for (const height of [2.2, 4.2, 12, 20, NEAR_HEIGHT_METERS])
      expect(new BubbleControl().update(f.ground, standing(inside), inside, follow(inside, 0.45, 0.48, true, height), height, 1), `height ${height}`).toBeDefined();
    expect(new BubbleControl().update(f.ground, standing(inside), inside, follow(inside, 0.45, 0.48, true, 60), 60, 1)).toBeUndefined();
  });

  it("is centred on the drawn body, and asks the feet whether the creature is indoors", () => {
    // Lying on the bed: its body is drawn 1.4 m from where it stands.
    const feet = local(3, 1, 4), outside = feetAt(3, 4, 3);
    const body = local(5, 1, 6).add(new Vector3(0, 0.8, 0));
    const cam = follow(feet, 0.45);
    const abed: Subject = { feet, body };
    const s = new BubbleControl().update(f.ground, abed, feet, cam, 4.2, 1)!;
    expect(s.body).toEqual(body);
    expect(s.rooms).toEqual(bubbleAt(f.ground, standing(feet), viewFrom(cam)).rooms);
    expect(new BubbleControl().update(f.ground, { feet: outside, body }, feet, cam, 4.2, 1)).toBeUndefined();
    // Breathing does not move the hole, walking does.
    const control = new BubbleControl();
    const step = (dy: number) => control.update(f.ground, { feet, body: body.clone().add(new Vector3(0, dy, 0)) }, feet, cam, 4.2, 1)!.body;
    expect(step(0)).toEqual(body);
    expect(step(0.05)).toEqual(body);
    expect(step(1).y).toBeGreaterThan(body.y + 0.8);
  });

  it("stays open through the doorway until the house no longer hides the creature", () => {
    const terrain = drawnTerrain();
    const drawn = terrain.group.children.filter((m) => m.visible);
    // Out by the door in the −Z wall: two blocks inside, the doorway, then the open ground.
    const path = [3, 2, 1, 0.5, 0, -0.5, -1, -1.5, -2, -3, -4, -6].map((z) => {
      const x = COTTAGE_AT.x + 3, zz = COTTAGE_AT.z + z;
      return new Vector3(origin.x + (x + 1) * bm, origin.y + (COTTAGE_AT.y + (z >= -0.5 ? 1 : 0)) * bm, origin.z + (zz + 0.5) * bm);
    });
    expect(enclosed(f.ground, path[0]!)).toBe(true);
    expect(enclosed(f.ground, path[4]!)).toBe(false);
    const run = (yaw: number, pitch: number, steps: readonly Vector3[]) => {
      const control = new BubbleControl();
      return steps.map((feet) => {
        const cam = follow(feet, yaw, pitch);
        const s = control.update(f.ground, standing(feet), feet, cam, 4.2, 1);
        const p = feet.clone().setY(feet.y + MIDDLE_METERS);
        const ray = rayThrough(cam, p);
        ray.far = ray.ray.origin.distanceTo(p);
        return { open: s !== undefined, hidden: drawnHit(ray.intersectObjects(drawn, false), s) !== undefined, s };
      });
    };
    for (const pitch of [0.25, 0.48, 0.9])
      for (const yaw of [0, 0.5, -0.5]) {
        // The camera is behind the house, so the house hides the creature on its way out.
        const seen = run(yaw, pitch, path);
        const at = `yaw ${yaw} pitch ${pitch}`;
        expect(seen.map((x) => x.hidden), at).toEqual(path.map(() => false));
        expect(seen[4]!.open, at).toBe(true);
        expect(seen[4]!.s!.rooms.map((r) => r.indoors), at).toEqual([false, true]);
        // Once shut it stays shut: it never opens for a creature that is outdoors behind a house.
        const first = seen.findIndex((x) => !x.open);
        if (first >= 0) expect(seen.slice(first).some((x) => x.open), at).toBe(false);
        expect(run(yaw, pitch, path.slice(8)).some((x) => x.open), at).toBe(false);
        // On its way in it opens on the doorstep under the eave (the block before the wall), not two blocks inside.
        const back = run(yaw, pitch, path.toReversed());
        expect(back.map((x) => x.open), `in, ${at}`).toEqual(path.toReversed().map((_, i) => i >= path.length - 8));
        expect(back.slice(-8).map((x) => x.hidden), `in, ${at}`).toEqual(Array(8).fill(false));
      }
    // From the front nothing hides it any more once it is past the lintel, and the hole shuts.
    // (in the doorway itself the door still covers it).
    const front = run(Math.PI, 0.48, path);
    expect(front.map((x) => x.open)).toEqual(path.map((_, i) => i < 5));
    // From the side the edge of the wall must not cover half of it either.
    const [house] = bubbleAt(f.ground, standing(path[0]!), viewFrom(follow(path[0]!, 0))).rooms;
    const beside = path[6]!.clone().setZ(origin.z + (COTTAGE_AT.z - 0.1) * bm);
    expect(hiddenByHouse(f.ground, house, standing(beside).body, viewFrom(follow(beside, 1.4)))).toBe(true);
    const clear = path[8]!;
    expect(hiddenByHouse(f.ground, house, standing(clear).body, viewFrom(follow(clear, 1.8)))).toBe(false);
    terrain.dispose();
  });

  it("asks the walls, the roof and the eaves whether the house hides a body", () => {
    const [house] = bubbleAt(f.ground, standing(local(3, 1, 4)), viewFrom(follow(local(3, 1, 4), 0))).rooms;
    const outside = standing(local(3, 0, -3));
    expect(hiddenByHouse(f.ground, house, outside.body, viewFrom(follow(outside.feet as Vector3, 0, 0.3)))).toBe(true);
    expect(hiddenByHouse(f.ground, house, outside.body, viewFrom(follow(outside.feet as Vector3, 0, 0.3, false)))).toBe(true);
    expect(hiddenByHouse(f.ground, house, outside.body, viewFrom(follow(outside.feet as Vector3, Math.PI, 0.3)))).toBe(false);
    expect(hiddenByHouse(f.ground, house, outside.body, viewFrom(follow(outside.feet as Vector3, Math.PI, 0.3, false)))).toBe(false);
    // Another building in the way is not the house it left: the stone hill, seen across.
    const hill = standing(feetAt(26, 4, 20));
    expect(hiddenByHouse(f.ground, house, hill.body, viewFrom(follow(hill.feet as Vector3, 0, 0.2, true, 12)))).toBe(false);
  });

  it("clears and forces the bubble with the manual toggle", () => {
    const control = new BubbleControl();
    const outside = feetAt(3, 4, 3);
    const inside = local(3, 1, 4);
    const step = (creature: Vector3 | undefined, orbit: Vector3, cam = follow(creature ?? orbit, 0.45)) => ({ got: control.update(f.ground, creature && standing(creature), orbit, cam, 4.2, 1), full: (feet: Vector3) => bubbleAt(f.ground, standing(feet), viewFrom(cam)) });
    expect(control.mode).toBe("auto");
    expect(step(outside, outside).got).toBeUndefined();
    expect(control.open).toBe(false);
    let s = step(inside, inside);
    expect(s.got).toEqual(s.full(inside));
    expect(control.open).toBe(true);

    // Open by itself: the toggle clears it, and a second press hands it back to the automatic rule.
    control.toggle();
    expect(control.mode).toBe("cleared");
    expect(step(inside, inside).got).toBeUndefined();
    expect(control.open).toBe(false);
    control.toggle();
    expect(control.mode).toBe("auto");
    expect(step(inside, inside).got).toEqual(s.full(inside));
    // Closed where it would not open by itself: the toggle forces one on the creature, in open air too, also when
    // the camera looks beside it.
    expect(step(outside, outside).got).toBeUndefined();
    control.toggle();
    expect(control.mode).toBe("forced");
    s = step(outside, feetAt(5, 4, 3), panned(outside, 0.45, 1));
    expect(s.got).toEqual(s.full(outside));
    // Forced with no creature on screen, or none at all, it opens on the orbit target's feet.
    for (const creature of [outside, undefined]) {
      s = step(creature, inside, follow(inside, 0.45 + Math.PI));
      expect(s.got!.rooms).toEqual(s.full(inside).rooms);
    }
    expect(control.open).toBe(true);
    expect(control.update(undefined, standing(inside), inside, follow(inside, 0.45), 4.2, 1)).toBeUndefined();
    control.toggle();
    expect(control.mode).toBe("forced");
    expect(step(inside, inside).got).toBeDefined();
    control.toggle();
    expect(control.mode).toBe("cleared");
    // Closing a forced one where none would open by itself leaves nothing to clear: it is automatic again.
    const forced = new BubbleControl();
    const at = (creature: Vector3) => forced.update(f.ground, standing(creature), creature, follow(creature, 0.45), 4.2, 1);
    at(outside);
    forced.toggle();
    expect(at(outside)).toBeDefined();
    forced.toggle();
    expect(forced.mode).toBe("auto");
    expect(at(outside)).toBeUndefined();
    expect(at(inside)).toBeDefined();
    // A creature indoors but off screen holds no bubble open that a press would close: the press forces one here.
    const away = new BubbleControl();
    away.update(f.ground, standing(inside), feetAt(26, 4, 20), follow(feetAt(26, 4, 20), Math.PI), 4.2, 1);
    expect(away.open).toBe(false);
    away.toggle();
    expect(away.mode).toBe("forced");
  });

  it("has no mode a few presses cannot leave: one always leads to the automatic bubble", () => {
    const places = { indoors: local(3, 1, 4), outdoors: feetAt(3, 4, 3) };
    const visit = (control: BubbleControl, feet: Vector3) => control.update(f.ground, standing(feet), feet, follow(feet, 0.45), 4.2, 1);
    for (const mode of ["auto", "forced", "cleared"] as const)
      for (const [name, feet] of Object.entries(places)) {
        const control = new BubbleControl();
        control.mode = mode;
        visit(control, feet);
        const seen = [mode as string];
        for (let press = 0; press < 3; press++) {
          const was = control.open;
          control.toggle();
          visit(control, feet);
          // Every press does what it shows: it opens a closed one and closes an open one.
          expect(control.open, `${mode} ${name}, press ${press}`).toBe(!was);
          seen.push(control.mode);
        }
        expect(seen.slice(1), `${mode} ${name}`).toContain("auto");
      }
  });

  it("follows the review page: closed and opened again indoors, it still shuts once the creature has left", () => {
    // Asleep, C twice, then out by the door: the same as without a press.
    const path = [4, 3, 2, 1, 0, -1, -2, -3, -4, -6, -9].map((z) => local(3, z >= 0 ? 1 : 0, z));
    let shut = 0;
    for (const yaw of YAWS) {
      const run = (presses: number) => {
        const control = new BubbleControl();
        const update = (feet: Vector3) => control.update(f.ground, standing(feet), feet, follow(feet, yaw), 4.2, 1) !== undefined;
        update(path[0]!);
        for (let i = 0; i < presses; i++) {
          control.toggle();
          update(path[0]!);
        }
        return path.map(update);
      };
      expect(run(2), `yaw ${yaw}`).toEqual(run(0));
      expect(run(2)[0], `yaw ${yaw}`).toBe(true);
      if (!run(2).at(-1)) shut++; // the other cameras look over the house, which still hides it
      // Closed once, it stays closed.
      expect(run(1), `yaw ${yaw}`).toEqual(path.map(() => false));
      // Also when both presses come on the way out, while the house still hides the creature.
      const control = new BubbleControl();
      const open = path.map((feet) => {
        const cam = follow(feet, yaw);
        const update = () => control.update(f.ground, standing(feet), feet, cam, 4.2, 1) !== undefined;
        if (update()) for (let i = 0; i < 2; i++) {
          control.toggle();
          update();
        }
        return update();
      });
      expect(open, `yaw ${yaw}`).toEqual(run(0));
      expect(control.mode, `yaw ${yaw}`).toBe("auto");
    }
    expect(shut).toBeGreaterThan(YAWS.length / 2);
  });

  it("shuts at once, light and all, when its house is gone, and keeps still through any other change", () => {
    const inside = local(3, 1, 4), doorstep = local(3, 0, -1);
    const roof: { pos: { x: number; y: number; z: number }; to: string }[] = t.cells.filter((c) => c.y > 4).map((c) => ({ pos: { x: COTTAGE_AT.x + c.x, y: COTTAGE_AT.y + c.y, z: COTTAGE_AT.z + c.z }, to: "air" }));
    const unroofed = editFixture(f, roof).ground;
    const elsewhere = editFixture(f, [{ pos: { x: 2, y: 4, z: 2 }, to: "stone" }]).ground;
    // The runtime restarted: the same world in another epoch, or open ground.
    const restarted = cottageFixture(scenery, "epo_b").ground;
    const open = fixture((set) => floor(set), []).ground;
    const openRestarted = fixture((set) => floor(set), [], DEFAULT_SIZE, DEFAULT_ORIGIN, [], "epo_b").ground;
    const frame = 1 / 60;
    const lit = (s: SightBubble | undefined) => {
      writeBubble(s, follow(inside, 0));
      const u = bubbleUniforms.uBubble.value;
      return u[0]!.w > 0 && (u[3]!.w > 0 || (u[4]!.w > 0 && u[5]!.w > 0));
    };
    for (const yaw of YAWS)
      for (const feet of [inside, doorstep]) {
        const cam = follow(feet, yaw);
        const start = (elapsed = 1) => {
          const control = new BubbleControl();
          // In through the house, so that on the doorstep the bubble is open from inside.
          control.update(f.ground, standing(inside), inside, follow(inside, yaw), 4.2, 1);
          return { control, before: control.update(f.ground, standing(feet), feet, cam, 4.2, elapsed) };
        };
        const at = `yaw ${yaw} ${feet === inside ? "inside" : "doorstep"}`;
        const { control, before } = start();
        if (before === undefined) continue; // the camera sees the doorstep
        expect(lit(before), at).toBe(true);
        // An edit elsewhere, or a new epoch of the same house around the creature, changes nothing.
        expect(control.update(elsewhere, standing(feet), feet, cam, 4.2, frame), at).toEqual(before);
        if (feet === inside) expect(control.update(restarted, standing(feet), feet, cam, 4.2, frame), at).toEqual(before);
        for (const [name, gone] of [["roof taken off", unroofed], ["open ground", open], ["open ground in a new epoch", openRestarted]] as const) {
          const { control } = start();
          const after = control.update(gone, standing(feet), feet, cam, 4.2, frame);
          expect(after, `${name}, ${at}`).toBeUndefined();
          expect(lit(after), `${name}, ${at}`).toBe(false);
          expect(control.open, `${name}, ${at}`).toBe(false);
          // As a control that never saw the house.
          expect(new BubbleControl().update(gone, standing(feet), feet, cam, 4.2, 1), `${name}, ${at}`).toBeUndefined();
        }
      }
    // A hole that is still closing goes with its house too, but not for an edit elsewhere.
    const away = feetAt(3, 4, 3), cam = follow(away, 0.45);
    for (const [ground, stays] of [[elsewhere, true], [unroofed, false], [restarted, false]] as const) {
      const control = new BubbleControl();
      control.update(f.ground, standing(inside), inside, follow(inside, 0.45), 4.2, 1);
      expect(control.update(f.ground, standing(away), away, cam, 4.2, frame)!.radius).toBeLessThan(RADIUS_METERS);
      expect(control.update(ground, standing(away), away, cam, 4.2, frame) !== undefined).toBe(stays);
    }
    // A forced bubble stays, without the light of the room that is gone.
    const forced = new BubbleControl();
    forced.mode = "forced";
    const see = (g: typeof f.ground) => forced.update(g, standing(inside), inside, follow(inside, 0.45), 4.2, 1);
    expect(lit(see(f.ground))).toBe(true);
    expect(see(open)?.radius).toBe(RADIUS_METERS);
    expect(lit(see(open))).toBe(false);
    writeBubble(undefined, cam);
  });

  it("stays open while the creature works on the walls of a hut round it", () => {
    // It digs the wall block beside it and builds it back (the home trip's repair): two edits, no blink.
    const h = hutFixture(5, 5, 4);
    const feet = h.feet(4, 3);
    const cam = follow(feet, 0.45);
    const control = new BubbleControl();
    const update = (g: typeof h.built.ground) => control.update(g, standing(feet), feet, cam, 4.2, 1 / 60);
    for (let i = 0; i < 20; i++) update(h.built.ground);
    expect(update(h.built.ground)?.radius).toBe(RADIUS_METERS);
    const dug = editFixture(h.built, [{ pos: { x: h.at.x + 5, y: h.at.y + 1, z: h.at.z + 3 }, to: "air" }]);
    expect(enclosed(dug.ground, feet)).toBe(false);
    expect(update(dug.ground)?.radius).toBe(RADIUS_METERS);
    expect(update(h.built.ground)?.radius).toBe(RADIUS_METERS);
  });

  it("eases fully open and fully closed over about 0.2 s", () => {
    const control = new BubbleControl();
    const inside = local(3, 1, 4), outside = feetAt(3, 4, 3);
    const cam = follow(inside, 0.45);
    const update = (feet: Vector3 | undefined) => control.update(f.ground, feet && standing(feet), inside, cam, 4.2, 1 / 60);
    const run = (feet: Vector3 | undefined, frames: number) => Array.from({ length: frames }, () => update(feet)?.radius ?? 0);
    const opening = run(inside, 14);
    expect(opening[0]).toBeGreaterThan(0);
    expect(opening[0]).toBeLessThan(RADIUS_METERS / 4);
    for (let i = 1; i < opening.length; i++) expect(opening[i]!).toBeGreaterThanOrEqual(opening[i - 1]!);
    expect(opening[10]).toBeLessThan(RADIUS_METERS);
    expect(opening.at(-1)).toBe(RADIUS_METERS);
    // Closing keeps the place it was open at, also once there is no creature left.
    const closing = update(undefined)!;
    expect(control.open).toBe(false);
    expect(closing.body).toEqual(standing(inside).body);
    expect(closing.radius).toBeLessThan(RADIUS_METERS);
    const rest = run(outside, 13);
    expect(rest[4]).toBeGreaterThan(0);
    expect(rest.at(-1)).toBe(0);
    expect(update(outside)).toBeUndefined();
    // A press while it closes opens it again: the toggle follows the wanted state, not the radius.
    run(inside, 14);
    control.toggle();
    run(inside, 3);
    control.toggle();
    expect(control.mode).toBe("auto");
    expect(run(inside, 14).at(-1)).toBe(RADIUS_METERS);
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
    // Without a bubble the terrain draws the shared material, with no discard to pay for.
    expect([...new Set(meshes.map((m) => m.material))]).toEqual([base]);
    terrain.bubble = bubbleAt(f.ground, standing(local(3, 1, 4)), viewFrom(follow(local(3, 1, 4), 0.45)));
    const material = meshes[0]!.material as Material;
    for (const m of meshes) {
      expect(m.material).toBe(material);
      // The shadow pass draws the default depth material, which no bubble reaches.
      expect(m.customDepthMaterial).toBeUndefined();
    }
    expect(material).not.toBe(base);
    // Still opaque, so it sorts and writes depth as before; its edge is smoothed by the multisampling.
    expect(material.transparent).toBe(false);
    expect(material.alphaToCoverage).toBe(true);
    expect(material.customProgramCacheKey()).not.toBe(base.customProgramCacheKey());
    expect(meshes.filter((m) => m.name.endsWith("_coarse")).every((m) => m.castShadow)).toBe(true);

    const compile = (m: Material) => {
      const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
      m.onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
      return shader;
    };
    const shader = compile(material);
    // The base material's own hooks still run (the moonlit grade), then the cut, on the constants of the rule.
    expect(shader.fragmentShader).toContain("uNight");
    expect(shader.fragmentShader).toMatch(/if \(bubbleWhole <= 0\.0\) discard;/);
    const uniform = shader.uniforms.uBubble as { value: Vector4[] };
    writeBubble(undefined, follow(local(3, 1, 4), 0));
    const rows = () => uniform.value.map((v) => v.toArray());
    expect(rows()[0]![3]).toBe(0);
    const feet = local(3, 1, 4);
    const cam = follow(feet, 0.45);
    const s = bubbleAt(f.ground, standing(feet), viewFrom(cam));
    writeBubble(s, cam);
    // The body and the axis to it, in view space.
    const body = new Vector3().copy(s.body as Vector3).applyMatrix4(cam.matrixWorldInverse);
    [body.x, body.y, body.z, s.radius].forEach((x, i) => expect(rows()[0]![i]).toBeCloseTo(x, 6));
    [...body.normalize()].forEach((x, i) => expect(rows()[1]![i]).toBeCloseTo(x, 6));
    // One room, and it is indoors.
    expect([rows()[2]![3], rows()[3]![3], rows()[4]![3]]).toEqual([1, 1, 0]);
    expect(bubbleUniforms.uBubbleWorld.value).toEqual(cam.matrixWorld);
    // Every program shares the same bubble, also the base voxel material, which is lit by it but never cut.
    const plain = compile(base);
    for (const other of [compile(material), plain]) expect((other.uniforms.uBubble as typeof uniform).value).toBe(uniform.value);
    expect(plain.fragmentShader).toContain("bubbleLift(-vViewPosition)");
    expect(plain.fragmentShader).not.toMatch(/bubbleWhole/);
    writeBubble(undefined, cam);
    expect(rows()[0]![3]).toBe(0);
    terrain.bubble = undefined;
    expect([...new Set(meshes.map((m) => m.material))]).toEqual([base]);
    terrain.dispose();
  });

  it("draws every region by the state of the bubble, also those meshed while it is open", () => {
    const base = voxelMaterial({ fx: false });
    const terrain = drawnTerrain();
    const drawnWith = () => [...new Set((terrain.group.children as Mesh[]).map((m) => m.material))];
    const s = bubbleAt(f.ground, standing(local(3, 1, 4)), viewFrom(follow(local(3, 1, 4), 0.45)));
    terrain.bubble = s;
    const [cut] = drawnWith();
    expect(cut).not.toBe(base);
    // An edit meshes its regions anew.
    const { pub } = editFixture(f, [{ pos: { x: 2, y: 4, z: 2 }, to: "stone" }]);
    const before = [...terrain.group.children];
    terrain.publish(pub);
    terrain.process(Infinity);
    expect(terrain.group.children.some((m) => !before.includes(m))).toBe(true);
    expect(drawnWith()).toEqual([cut]);
    // A replacement is built aside while the bubble shuts, then swapped in.
    const other = fixture((set) => {
      floor(set);
      set(20, 4, 20, "stone");
    }, []);
    terrain.publish({ kind: "baseline", store: other.store, previous: undefined, changedChunks: [], changedBodies: [], changedCells: undefined, cellBodies: undefined, changedScenery: [] });
    terrain.process(0);
    expect(terrain.ready).toBe(false);
    terrain.bubble = undefined;
    expect(drawnWith()).toEqual([base]);
    terrain.process(Infinity);
    expect(terrain.ready).toBe(true);
    expect(drawnWith()).toEqual([base]);
    terrain.dispose();
  });

  it("keeps both of the terrain's programs compiled, whichever one it draws with", () => {
    const base = voxelMaterial({ fx: false });
    const terrain = drawnTerrain();
    const keepers = terrain.programs.children as Mesh[];
    const region = terrain.group.children[0] as Mesh;
    terrain.bubble = bubbleAt(f.ground, standing(local(3, 1, 4)), viewFrom(follow(local(3, 1, 4), 0.45)));
    expect(keepers.map((m) => m.material)).toEqual([base, region.material]);
    for (const m of keepers) {
      // Drawn in every frame and every shadow refresh, as the regions are, with the same vertex layout: the same programs.
      expect([m.visible, m.frustumCulled, m.castShadow, m.receiveShadow]).toEqual([true, false, true, true]);
      expect([m.layers.isEnabled(0), m.layers.isEnabled(SHADOW_LAYER)]).toEqual([true, true]);
      expect(Object.entries(m.geometry.attributes).map(([name, a]) => [name, a.itemSize])).toEqual(Object.entries(region.geometry.attributes).map(([name, a]) => [name, a.itemSize]));
      // It covers nothing.
      expect([...m.geometry.index!.array]).toEqual([0, 0, 0]);
    }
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
  /** A loom, 1.5 m or so tall, on the floor between the standing creature and a camera at yaw 0. */
  const loom = placed({ ...seedBed, assetId: "station.loom" }, "ent_000106", { x: COTTAGE_AT.x + 2, y: COTTAGE_AT.y + 1, z: COTTAGE_AT.z + 5 }, 0);
  const feet = local(3, 1, 3);
  const upright: Entity = { ...structuredClone(seedCreature), id: "ent_000104", transform: { position: { x: feet.x, y: feet.y, z: feet.z }, yaw: 0 } };
  const bedTop = lib.definition("furniture.bed")?.boundsMeters.max.y ?? 0.625;
  const lying: Entity = { ...structuredClone(seedCreature), id: "ent_000105", transform: { position: { ...bed.transform.position, y: bed.transform.position.y + bedTop }, yaw: 0 } };

  async function scene() {
    const store = new WorldStore();
    for (const e of [inner, outer, bed, loom, upright, lying]) store.entities.set(e.id, e);
    const registry = new EntityRegistry(lib, f.store.volume);
    registry.ground = f.ground;
    const interp = new PoseInterpolator();
    registry.sync(store, interp, 0, 0);
    await Promise.all([inner, bed, loom, upright].map((e) => lib.get(e.assetId)));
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
  /** Whether a mesh's view material is cut by the bubble: its program discards what the bubble cuts. */
  const bubbled = (m: Mesh) => {
    const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
    (m.material as Material).onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
    return /bubbleWhole/.test(shader.fragmentShader);
  };
  const opacity = (o: Object3D) => [...new Set(meshes(o).map((m) => (m.material as Material).opacity))];

  /** A bubble on a creature at `at`, seen from `yaw`. */
  const bubble = (at: Vector3, yaw: number, pitch = 0.48): SightBubble => bubbleAt(f.ground, standing(at), viewFrom(follow(at, yaw, pitch)));

  it("cuts the door as it cuts the wall it is fixed in, shadows whole", async () => {
    const registry = await scene();
    const door = registry.object(inner.id)!;
    const before = drawn(door);
    // The door is in the −Z wall: a camera at yaw π looks through it at the creature two blocks inside.
    const near = local(3, 1, 3);
    const s = bubble(near, Math.PI);
    registry.setBubble(s, 1);
    for (const m of meshes(door)) {
      expect(bubbled(m), m.name).toBe(true);
      expect(m.castShadow).toBe(true);
      expect(m.customDepthMaterial).toBeUndefined();
    }

    // A pick passes through what the bubble cuts, and meets the door again once it closes.
    const through = rayThrough(follow(near, Math.PI), new Vector3().copy(s.body as Vector3));
    through.far = 6;
    expect(registry.pick(through)).toBeUndefined();
    // The same door 9 m away is out of the hole.
    const far = registry.object(outer.id)!;
    const aim = new Box3().setFromObject(far).getCenter(new Vector3());
    expect(registry.pick(new Raycaster(aim.clone().add(new Vector3(0, 0, -2)), new Vector3(0, 0, 1)))).toBe(outer.id);
    registry.setBubble(undefined, 1);
    expect(drawn(door)).toEqual(before);
    expect(registry.pick(through)).toBe(inner.id);
    // Seen from the other side the door is behind the creature: a pick from beside the creature finds it, so it is drawn.
    registry.setBubble(bubble(near, 0), 1);
    expect(registry.pick(new Raycaster(near.clone().add(new Vector3(0, 0.8, 0)), new Vector3(0, 0, -1)))).toBe(inner.id);
  });

  it("never draws a piece of furniture partly cut: it is whole, or all of it is a ghost", async () => {
    const registry = await scene();
    const creatures = [upright, lying].map((e) => registry.object(e.id)!);
    const furniture = [bed, loom].map((e) => registry.object(e.id)!);
    const own = [...creatures, ...furniture].map(drawn);
    const abed = new Vector3(lying.transform.position.x, lying.transform.position.y, lying.transform.position.z);
    let ghosts = 0, whole = 0;
    for (const at of [local(3, 1, 3), local(4, 1, 6), abed])
      for (const yaw of [...YAWS, Math.PI / 2])
        for (const pitch of [0.18, 0.48, 1.2]) {
          registry.setBubble(bubble(at, yaw, pitch), 1);
          const where = `${at.toArray()} yaw ${yaw} pitch ${pitch}`;
          creatures.forEach((o, i) => expect(drawn(o), where).toEqual(own[i]));
          furniture.forEach((o, i) => {
            for (const m of meshes(o)) expect(bubbled(m), where).toBe(false);
            const [coverage, ...more] = opacity(o);
            expect(more, where).toEqual([]);
            if (coverage === 1) whole++;
            else {
              expect(coverage, where).toBe(GHOST_COVERAGE);
              ghosts++;
            }
            if (coverage === 1) expect(drawn(o), where).toEqual(own[2 + i]);
          });
        }
    expect(ghosts).toBeGreaterThan(0);
    expect(whole).toBeGreaterThan(ghosts);
  });

  it("fades a piece only when it hides the creature, and picks through the ghost", async () => {
    const registry = await scene();
    const o = registry.object(loom.id)!;
    const near = local(3, 1, 3);
    const front = bubble(near, 0, 0.2), back = bubble(near, Math.PI, 0.2);
    expect(pointsCovered(o, front)).toBeGreaterThanOrEqual(3);
    expect(pointsCovered(o, back)).toBe(0);
    registry.setBubble(back, 1);
    expect(opacity(o)).toEqual([1]);
    // It fades over 0.2 s, still opaque to the sorter, and casts its whole shadow.
    registry.setBubble(front, 0.05);
    expect(opacity(o)[0]).toBeGreaterThan(GHOST_COVERAGE);
    expect(opacity(o)[0]).toBeLessThan(1);
    registry.setBubble(front, 0.2);
    expect(opacity(o)).toEqual([GHOST_COVERAGE]);
    for (const m of meshes(o)) {
      expect((m.material as Material).transparent).toBe(false);
      expect((m.material as Material).alphaToCoverage).toBe(true);
      expect(m.castShadow).toBe(true);
    }
    const ray = rayThrough(follow(near, 0, 0.2), new Vector3().copy(front.body as Vector3));
    expect(registry.pick(ray)).toBe(upright.id);
    registry.setBubble(undefined, 1);
    expect(registry.pick(ray)).toBe(loom.id);
  });

  it("fades with the same ghost materials each time, and lets go of them with the object", async () => {
    const registry = await scene();
    const o = registry.object(loom.id)!;
    const front = bubble(local(3, 1, 3), 0, 0.2);
    const disposed: string[] = [];
    let ghosts: (Material | Material[])[] | undefined;
    for (let fade = 0; fade < 3; fade++) {
      registry.setBubble(front, 1);
      expect(opacity(o)).toEqual([GHOST_COVERAGE]);
      if (ghosts === undefined) {
        ghosts = drawn(o);
        for (const m of new Set(ghosts.flat())) m.addEventListener("dispose", () => disposed.push(m.name));
      }
      expect(drawn(o)).toEqual(ghosts);
      drawn(o).forEach((m, i) => expect(m).toBe(ghosts![i]));
      registry.setBubble(undefined, 1);
      expect(opacity(o)).toEqual([1]);
      expect(disposed).toEqual([]);
    }
    registry.sync(new WorldStore(), new PoseInterpolator(), 0, 0);
    expect(disposed).toHaveLength(new Set(ghosts!.flat()).size);
  });

  it("finds the drawn body where the rig puts it, not over the feet", async () => {
    const registry = await scene();
    const o = registry.object(upright.id)!;
    const out = new Vector3();
    expect(registry.drawnBody(upright.id, out)!.distanceTo(standing(o.position).body as Vector3)).toBeLessThan(0.1);
    // Laid down 1.4 m away, along +X.
    const body = o.getObjectByName("body")!;
    body.position.set(1.4, 0.4, 0);
    body.rotation.set(0, 0, -Math.PI / 2);
    const joint = body.getWorldPosition(new Vector3());
    expect(registry.drawnBody(upright.id, out)).toBe(out);
    expect(out.y).toBeCloseTo(joint.y, 5);
    expect(out.distanceTo(joint)).toBeCloseTo(0.65, 5);
    expect(Math.hypot(out.x - o.position.x, out.z - o.position.z)).toBeGreaterThan(1.9);
    expect(registry.drawnBody("ent_999999", out)).toBeUndefined();
  });

  it("restores every entity once the bubble has closed", async () => {
    const registry = await scene();
    const ids = [inner, outer, bed, loom, upright, lying].map((e) => e.id);
    const snapshot = () => ids.map((id) => drawn(registry.object(id)!));
    const before = snapshot();
    const near = local(3, 1, 3);
    const cam = follow(near, 0, 0.2);
    const control = new BubbleControl();
    const step = (dt: number) => registry.setBubble(control.update(f.ground, standing(near), near, cam, 4.2, dt), dt);
    step(1);
    expect(snapshot()).not.toEqual(before);
    expect(opacity(registry.object(loom.id)!)).toEqual([GHOST_COVERAGE]);
    control.toggle();
    step(0.05);
    // Still closing: the door keeps the cut copy until the hole is gone.
    expect(snapshot()).not.toEqual(before);
    step(0.2);
    step(0.2);
    expect(snapshot()).toEqual(before);
    control.toggle();
    step(1);
    expect(bubbled(meshes(registry.object(inner.id)!)[0]!)).toBe(true);
  });
});
