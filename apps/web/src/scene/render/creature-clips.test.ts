import type { BlockVolumeSpec, Construction, Entity } from "@symbios/contracts";
import { EntityFixtures } from "@symbios/contracts/fixtures";
import { type AnimationClip, AnimationMixer, type Group, Matrix4, Vector3 } from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import { beforeAll, describe, expect, it } from "vitest";
import sprout from "../../../../../assets/source/creatures/creature.prototype.asset.ts";
import bedSource from "../../../../../assets/source/props/furniture.bed.asset.ts";
import ladderSource from "../../../../../assets/source/props/furniture.ladder.asset.ts";
import stoolSource from "../../../../../assets/source/props/furniture.stool.asset.ts";
import tableSource from "../../../../../assets/source/props/furniture.table.asset.ts";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { buildContext, compileAsset } from "../pipeline/compile.ts";
import type { AssetSource, PartDef } from "../voxel/asset.ts";
import { islandPalette } from "../voxel/palette.ts";
import { objectStance, perchFor, type Perch, type Stance, type Surroundings } from "./perch.ts";

// Every new clip against the furniture and the ground it is drawn on, voxel by voxel.

const V = 1 / 16;
const volume = islandManifest.blocks.volume as BlockVolumeSpec;

interface Part {
  def: PartDef;
  /** Centres of the filled voxels, in metres from the part's joint. */
  cells: Vector3[];
}

function parts(src: AssetSource): Map<string, Part> {
  const out = new Map<string, Part>();
  const add = (def: PartDef): void => {
    const cells: Vector3[] = [];
    const g = def.grid, [ox, oy, oz] = def.origin ?? [0, 0, 0];
    if (g) for (let z = 0; z < g.sz; z++) for (let y = 0; y < g.sy; y++) for (let x = 0; x < g.sx; x++) if (g.get(x, y, z) !== 0) cells.push(new Vector3(x - ox + 0.5, y - oy + 0.5, z - oz + 0.5).multiplyScalar(V));
    out.set(def.name, { def, cells });
    def.children?.forEach(add);
  };
  src.build(buildContext(islandPalette)).parts.forEach(add);
  return out;
}
/** Whether the point, in metres from the part's joint, is in one of its filled voxels. */
function filled({ grid: g, origin }: PartDef, p: Vector3): boolean {
  if (!g) return false;
  const [ox, oy, oz] = origin ?? [0, 0, 0];
  const x = Math.floor(p.x / V + ox), y = Math.floor(p.y / V + oy), z = Math.floor(p.z / V + oz);
  return g.inBounds(x, y, z) && g.get(x, y, z) !== 0;
}

const rig = parts(sprout);
const LIMBS = ["arm_l", "arm_r", "leg_l", "leg_r"];
let model: Group;
const clips = new Map<string, AnimationClip>();
beforeAll(async () => {
  const glb = compileAsset(sprout, islandPalette, "creature.ts", "creature.glb").glb;
  const g = await new GLTFLoader().parseAsync(Uint8Array.from(glb).buffer, "");
  model = g.scene;
  for (const c of g.animations) clips.set(c.name, c);
});

/** Calls `look` with the model posed at each of `steps` even times of the clip, standing at `at`. */
function sample(name: string, at: Partial<Stance>, look: (cells: (part: string) => Vector3[], t: number) => void, steps = 24): void {
  const clip = clips.get(name)!;
  const mixer = new AnimationMixer(model);
  mixer.clipAction(clip).play();
  for (let i = 0; i < steps; i++) {
    mixer.setTime((i / steps) * clip.duration);
    model.position.set(at.x ?? 0, at.y ?? 0, at.z ?? 0);
    model.rotation.y = at.yaw ?? 0;
    model.updateMatrixWorld(true);
    look((part) => {
      const m = model.getObjectByName(part)!.matrixWorld;
      return rig.get(part)!.cells.map((c) => c.clone().applyMatrix4(m));
    }, i / steps);
  }
  mixer.stopAllAction();
  mixer.uncacheRoot(model);
}
const all = (cells: (part: string) => Vector3[]) => [...rig.keys()].flatMap(cells);

/** The bed, stool or ladder at the head of the volume, unturned. */
function object(itemType: string, footprint: Construction["footprint"], affordances: Entity["affordances"]): { e: Entity; at: Stance } {
  const e: Entity = { ...EntityFixtures.bed!, id: "ent_000050", assetId: itemType, placedItemType: itemType, affordances: affordances!,
    construction: { anchor: { x: 40, y: 40, z: 40 }, footprint, rotation: 0, state: "complete", progress: 1 } };
  return { e, at: objectStance(e.construction!, volume) };
}
const around = (e: Entity): Surroundings => ({ volume, entities: new Map([[e.id, e]]), objects: islandManifest.workshop.objects as Surroundings["objects"], height: () => 9 * V });
/** The perch in the object's own frame, in metres from its pivot. */
const local = (p: Perch, at: Stance): Stance => ({ x: p.x - at.x, y: p.y - at.y, z: p.z - at.z, yaw: p.yaw - at.yaw });
const inObject = (src: AssetSource) => {
  const solid = [...parts(src).values()].map((p) => p.def);
  return (p: Vector3): boolean => solid.some((d) => filled(d, new Vector3(p.x - (d.at?.[0] ?? 0) * V, p.y - (d.at?.[1] ?? 0) * V, p.z - (d.at?.[2] ?? 0) * V)));
};

describe("asleep in the bed", () => {
  const { e, at } = object("furniture.bed", { width: 2, depth: 3 }, ["inspect", "sleep", "rest"]);
  const p = perchFor({ x: at.x + 0.75, y: at.y, z: at.z, yaw: 0, visualSpeed: 0, activity: undefined }, true, around(e))!;

  it("lies on the blanket, clear of the headboard, the frame and the wall behind it", () => {
    const solid = inObject(bedSource);
    sample("sleep", local(p, at), (cells, t) => {
      const body = all(cells);
      expect(body.filter(solid), `t ${t}`).toHaveLength(0);
      expect(Math.min(...body.map((c) => c.z)), `t ${t}`).toBeGreaterThan(-12 * V);
      const back = Math.min(...cells("body").map((c) => c.y));
      expect(back).toBeGreaterThan(7 * V);
      expect(back).toBeLessThan(8.5 * V);
      // The head is at the pillow, face up, and higher than the headboard's posts by its middle.
      const head = cells("head").reduce((a, c) => a.add(c), new Vector3()).divideScalar(rig.get("head")!.cells.length);
      expect(head.z).toBeLessThan(-2 * V);
      expect(head.y).toBeGreaterThan(10 * V);
    });
  });

  it("breathes slowly and moves nothing else far", () => {
    const heights: number[] = [];
    sample("sleep", {}, (cells) => heights.push(Math.max(...cells("body").map((c) => c.y))));
    expect(Math.max(...heights) - Math.min(...heights)).toBeGreaterThan(0.2 * V);
    expect(Math.max(...heights) - Math.min(...heights)).toBeLessThan(1.2 * V);
    expect(clips.get("sleep")!.duration).toBeGreaterThan(4);
  });

  it("sits on the bed's edge with its boots outside the frame", () => {
    const seat = perchFor({ x: at.x + 0.75, y: at.y, z: at.z, yaw: 0, visualSpeed: 0, activity: { commandId: "c", kind: "rest", phase: "perform", startedTick: 1, progress: 0, targetEntityId: e.id } }, false, around(e))!;
    const solid = inObject(bedSource);
    sample("sit", local(seat, at), (cells) => {
      for (const part of ["body", "head", ...LIMBS]) expect(cells(part).filter(solid).length, part).toBeLessThan(12);
    });
  });
});

it("sits on the stool, not in it", () => {
  const { e, at } = object("furniture.stool", { width: 1, depth: 1 }, ["inspect", "rest"]);
  const seat = perchFor({ x: at.x, y: at.y, z: at.z + 0.7, yaw: 0, visualSpeed: 0, activity: { commandId: "c", kind: "rest", phase: "perform", startedTick: 1, progress: 0, targetEntityId: e.id } }, false, around(e))!;
  const solid = inObject(stoolSource);
  sample("sit", local(seat, at), (cells, t) => {
    expect(all(cells).filter(solid).length, `t ${t}`).toBeLessThan(12);
    const hips = Math.min(...cells("body").map((c) => c.y));
    expect(Math.abs(hips - 9 * V)).toBeLessThan(1.1 * V);
    // The boots hang clear of the ground.
    expect(Math.min(...cells("leg_l").map((c) => c.y), ...cells("leg_r").map((c) => c.y))).toBeGreaterThan(2 * V);
  });
});

describe("on a ladder", () => {
  const { e, at } = object("furniture.ladder", { width: 1, depth: 1 }, ["inspect"]);
  const p = perchFor({ x: at.x, y: at.y + 1e-4, z: at.z, yaw: 0, visualSpeed: 0, activity: undefined }, false, around(e))!;
  const rails = [...parts(ladderSource).values()].flatMap(({ def, cells }) => cells.map((c) => c.z + (def.at?.[2] ?? 0) * V));
  const front = Math.max(...rails);

  it.each(["climb", "cling", "ladder_work"])("%s holds the rungs with a paw and a boot, and stays out of the wall", (name) => {
    sample(name, local(p, at), (cells, t) => {
      // The wall is the next cell: 4 voxels behind the ladder's middle. A paw may close round a rung.
      expect(Math.min(...all(cells).map((c) => c.z)), `t ${t}`).toBeGreaterThan(-4.5 * V);
      for (const pair of [["arm_l", "arm_r"], ["leg_l", "leg_r"]]) expect(Math.min(...pair.flatMap(cells).map((c) => c.z)), `${pair} at ${t}`).toBeLessThan(front + 0.5 * V);
      // The head and body keep off it.
      for (const part of ["body", "head"]) expect(Math.min(...cells(part).map((c) => c.z)), part).toBeGreaterThan(front - 2.5 * V);
    });
  });
});

it("takes hold of the edge of a table in the next cell, with its head over the top", () => {
  // The table is 3 cells deep, so it stands 14 voxels from the middle of the cell before it. Every object that can
  // be picked up is at least as high as the stool.
  const solid = inObject(tableSource), at = { z: -14 * V };
  // Its coat already touches the edge where it stands.
  let coat = 0, held = 0;
  sample("idle", at, (cells) => { coat = Math.max(coat, cells("body").filter(solid).length); });
  sample("pick_up", at, (cells, t) => {
    for (const part of ["head", "leg_l", "leg_r"]) expect(cells(part).filter(solid).length, `${part} at ${t}`).toBe(0);
    expect(cells("body").filter(solid).length, `body at ${t}`).toBeLessThanOrEqual(coat);
    if (["arm_l", "arm_r"].every((arm) => cells(arm).some(solid))) held++;
    for (const arm of ["arm_l", "arm_r"]) expect(Math.min(...cells(arm).map((c) => c.y)), `${arm} at ${t}`).toBeGreaterThan(4 * V);
  });
  expect(held).toBeGreaterThan(8);
});

it.each(["dig_ahead", "build_ahead"])("%s works on a wall in the next cell without putting its face in it", (name) => {
  // The wall starts 4 voxels ahead. The nose already touches it when the creature stands before one.
  const faceOf = (clip: string): number => {
    let front = -Infinity;
    sample(clip, {}, (cells) => { front = Math.max(front, ...cells("head").map((c) => c.z)); });
    return front;
  };
  expect(faceOf(name)).toBeLessThanOrEqual(faceOf("idle") + 0.1 * V);
  let front = -Infinity;
  sample(name, {}, (cells) => { front = Math.max(front, ...cells("arm_r").map((c) => c.z)); });
  expect(front).toBeGreaterThan(6 * V);
});

describe("on the ground", () => {
  it.each(["dig", "dig_ahead", "build", "build_ahead", "pick_up", "wake", "tired"])("%s keeps its boots on it and everything else over it", (name) => {
    sample(name, {}, (cells, t) => {
      expect(Math.min(...all(cells).map((c) => c.y)), `t ${t}`).toBeGreaterThan(-0.8 * V);
      for (const leg of ["leg_l", "leg_r"]) expect(Math.min(...cells(leg).map((c) => c.y)), `${leg} at ${t}`).toBeLessThan(1.6 * V);
    });
  });

  it("asleep without a bed, it lies on it", () => {
    sample("sleep", {}, (cells) => {
      const low = Math.min(...all(cells).map((c) => c.y));
      expect(low).toBeGreaterThan(0);
      expect(low).toBeLessThan(1.2 * V);
    });
  });

  it.each(["rest", "fish"])("%s sits on it, not over it", (name) => {
    sample(name, {}, (cells, t) => {
      for (const part of ["body", "leg_l", "leg_r"]) {
        const low = Math.min(...cells(part).map((c) => c.y));
        expect(low, `${part} at ${t}`).toBeGreaterThan(-0.8 * V);
        expect(low, `${part} at ${t}`).toBeLessThan(1.2 * V);
      }
    });
  });

  it("strikes low, and builds and digs ahead in front of its chest", () => {
    const reach = (name: string) => {
      let low = Infinity, front = -Infinity;
      sample(name, {}, (cells) => {
        for (const c of [...cells("arm_l"), ...cells("arm_r")]) {
          low = Math.min(low, c.y);
          front = Math.max(front, c.z);
        }
      });
      return { low: low / V, front: front / V };
    };
    expect(reach("dig").low).toBeLessThan(3);
    expect(reach("dig_ahead").low).toBeGreaterThan(4);
    expect(reach("build_ahead").low).toBeGreaterThan(4);
    for (const name of ["dig", "build"]) expect(reach(name).front, name).toBeGreaterThan(9);
  });
});

it("no new clip pushes a limb further into the head or the body than the older ones do", () => {
  const older = ["idle", "walk", "run", "gather", "eat", "drink", "rest", "plant", "water", "craft", "work", "inspect"];
  const deepest = (name: string): number => {
    let worst = 0;
    sample(name, {}, () => {
      for (const limb of LIMBS) for (const core of ["head", "body"]) {
        const to = new Matrix4().copy(model.getObjectByName(core)!.matrixWorld).invert().multiply(model.getObjectByName(limb)!.matrixWorld);
        worst = Math.max(worst, rig.get(limb)!.cells.filter((c) => filled(rig.get(core)!.def, c.clone().applyMatrix4(to))).length);
      }
    }, 16);
    return worst;
  };
  const limit = Math.max(...older.map(deepest));
  for (const name of clips.keys()) expect(deepest(name), name).toBeLessThanOrEqual(limit);
});

it("loops and one-shots end where they should: a loop on its first pose, the stretch upright", () => {
  // What it does with an animal lasts as long as the action, and what it threw leaves its paw at the end.
  const once = new Set(["wake", "call", "feed", "throw", "point"]);
  for (const [name, clip] of clips) {
    if (once.has(name)) continue;
    for (const track of clip.tracks) {
      const size = track.getValueSize(), n = track.values.length;
      for (let i = 0; i < size; i++) expect(track.values[n - size + i], `${name} ${track.name}`).toBeCloseTo(track.values[i]!, 3);
    }
  }
});
