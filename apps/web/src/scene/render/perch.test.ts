import type { Activity, BlockVolumeSpec, Entity, QuarterTurns } from "@symbios/contracts";
import { EntityFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { wrapAngle } from "../stream/interpolation.ts";
import { ladderAt, objectStance, perchFor, type Surroundings } from "./perch.ts";

const volume = islandManifest.blocks.volume as BlockVolumeSpec;
const TURNS: QuarterTurns[] = [0, 1, 2, 3];
const V = 1 / 16;
const bed = EntityFixtures.bed!;

/** `e` on the same anchor, turned: an odd turn swaps the footprint's sides. */
function turned(e: Entity, rotation: QuarterTurns, footprint = e.construction!.footprint): Entity {
  const t = { ...e, construction: { ...e.construction!, rotation, footprint } };
  const at = objectStance(t.construction, volume);
  return { ...t, transform: { position: { x: at.x, y: at.y, z: at.z }, yaw: at.yaw } };
}
const stool = (rotation: QuarterTurns): Entity =>
  turned({ ...bed, id: "ent_000050", assetId: "furniture.stool", placedItemType: "furniture.stool", affordances: ["inspect", "rest"] }, rotation, { width: 1, depth: 1 });
const ladder = (rotation: QuarterTurns, y = 30): Entity => {
  const e = turned({ ...bed, id: `ent_0000${y + 30}`, assetId: "furniture.ladder", placedItemType: "furniture.ladder", affordances: ["inspect"] }, rotation, { width: 1, depth: 1 });
  return { ...e, construction: { ...e.construction!, anchor: { ...e.construction!.anchor, y } } };
};

const around = (entities: Entity[], more: Partial<Surroundings> = {}): Surroundings => ({
  volume,
  entities: new Map(entities.map((e) => [e.id, e])),
  objects: islandManifest.workshop.objects as Surroundings["objects"],
  height: (assetId) => (assetId === "furniture.stool" ? 9 * V : assetId === "furniture.bed" ? 10 * V : undefined),
  ...more,
});
const doing = (kind: Activity["kind"], targetEntityId?: string): Activity => ({ commandId: "cmd_1", kind, phase: "perform", startedTick: 1, progress: 0.2, ...(targetEntityId ? { targetEntityId } : {}) });
/** The point `(x, z)` metres to the object's own right and front. */
function beside(e: Entity, x: number, z: number) {
  const { x: ox, y, z: oz, yaw } = objectStance(e.construction!, volume);
  return { x: ox + x * Math.cos(yaw) + z * Math.sin(yaw), y, z: oz - x * Math.sin(yaw) + z * Math.cos(yaw), yaw: 0.3, visualSpeed: 0 };
}

describe("stroking an animal", () => {
  const dog = (x: number, z: number): Entity => ({ id: "ent_stray000001", kind: "animal", assetId: "animal.dog", transform: { position: { x, y: 6, z }, yaw: 0 }, animal: { species: "animal.dog", mode: "sit", trust: "friend" } });
  const from = (x: number, z: number, how: Activity["how"] = "stroke") => ({ x, y: 6, z, yaw: 0.2, visualSpeed: 0, activity: { ...doing("handle_animal", "ent_stray000001"), ...(how ? { how } : {}) } });

  it("goes so near that the head is under its right paw, and turns to it", () => {
    for (const far of [1, 1.4, 1.75]) {
      const p = perchFor(from(0, 0), false, around([dog(0, far)]))!;
      expect(p.kind).toBe("beside");
      expect(p.yaw).toBeCloseTo(0);
      expect(far - p.z).toBeCloseTo(0.95, 5);
      // The dog is on its right, which is -x for one that looks to +z.
      expect(p.x).toBeCloseTo(0.42, 5);
      expect(p.y).toBe(6);
    }
  });

  it("never steps farther than a pace, and stays where it is for anything else", () => {
    const p = perchFor(from(0, 0), false, around([dog(4, 0)]))!;
    expect(Math.hypot(p.x, p.z)).toBeCloseTo(1, 5);
    for (const how of ["call", "feed", "throw", "name"] as const) expect(perchFor(from(0, 0, how), false, around([dog(0, 1.5)]))).toBeUndefined();
    expect(perchFor(from(0, 0), false, around([]))).toBeUndefined();
  });
});

describe("sleeping", () => {
  it.each(TURNS)("lies on the bed with its head at the headboard, turned %i quarters", (rotation) => {
    const b = turned(bed, rotation);
    const at = objectStance(b.construction!, volume);
    for (const side of [-1, 1]) {
      const pose = beside(b, side * 0.75, 0.3);
      const p = perchFor({ ...pose, activity: doing("sleep", b.id) }, true, around([b]))!;
      expect(p.kind).toBe("bed");
      // The clip's crown points along −Z, as the headboard does.
      expect(wrapAngle(p.yaw - at.yaw)).toBeCloseTo(0, 9);
      expect(p.y).toBeCloseTo(at.y + 7 * V, 9);
      // On the bed's long axis, moved toward the foot by two voxels.
      expect(p.x - at.x).toBeCloseTo(2 * V * Math.sin(at.yaw), 9);
      expect(p.z - at.z).toBeCloseTo(2 * V * Math.cos(at.yaw), 9);
    }
  });

  it("uses the bed it stands next to when the activity names no target", () => {
    const far = { ...turned(bed, 0), id: "ent_000001" };
    far.construction = { ...far.construction!, anchor: { ...far.construction!.anchor, x: far.construction!.anchor.x + 6 } };
    const pose = beside(bed, -0.75, 0);
    expect(perchFor({ ...pose, activity: undefined }, true, around([far, bed]))?.id).toContain(bed.id);
    expect(perchFor({ ...pose, activity: doing("sleep") }, true, around([far, bed]))?.id).toContain(bed.id);
    // Out of reach, or on another floor, it sleeps where it stands.
    expect(perchFor({ ...beside(bed, -2, 0), activity: undefined }, true, around([bed]))).toBeUndefined();
    expect(perchFor({ ...pose, y: pose.y + 1.5, activity: undefined }, true, around([bed]))).toBeUndefined();
  });

  it("sleeps on the ground without a bed, or with a target that is none", () => {
    const pose = beside(bed, -0.75, 0);
    expect(perchFor({ ...pose, activity: doing("sleep") }, true, around([]))).toBeUndefined();
    expect(perchFor({ ...pose, activity: doing("sleep", "ent_000050") }, true, around([stool(0), bed]))).toBeUndefined();
    // A target the projection does not hold is not known.
    expect(perchFor({ ...pose, activity: doing("sleep", "ent_000099") }, true, around([bed]))?.kind).toBe("bed");
  });

  it("is off the bed as soon as it is awake", () => {
    const pose = beside(bed, -0.75, 0);
    expect(perchFor({ ...pose, activity: undefined }, false, around([bed]))).toBeUndefined();
    expect(perchFor({ ...pose, activity: { ...doing("sleep", bed.id), phase: "approach" } }, false, around([bed]))).toBeUndefined();
  });
});

describe("resting", () => {
  it.each(TURNS)("sits on the stool turned %i quarters, facing the side it came from", (rotation) => {
    const s = stool(rotation);
    const at = objectStance(s.construction!, volume);
    for (const quarter of TURNS) {
      const a = (quarter * Math.PI) / 2;
      const pose = { x: at.x + 0.7 * Math.sin(a + 0.3), y: at.y, z: at.z + 0.7 * Math.cos(a + 0.3), yaw: a + Math.PI, visualSpeed: 0, activity: doing("rest", s.id) };
      const p = perchFor(pose, false, around([s]))!;
      expect(p).toMatchObject({ kind: "seat", x: at.x, z: at.z });
      expect(p.y).toBeCloseTo(at.y + 9 * V, 9);
      expect(wrapAngle(p.yaw - a)).toBeCloseTo(0, 9);
    }
  });

  it.each(TURNS)("sits on the near edge of the bed turned %i quarters, facing out", (rotation) => {
    const b = turned(bed, rotation);
    const at = objectStance(b.construction!, volume);
    for (const side of [-1, 1]) {
      const p = perchFor({ ...beside(b, side * 0.75, 0.2), activity: doing("rest", b.id) }, false, around([b]))!;
      expect(p.kind).toBe("seat");
      expect(p.y).toBeCloseTo(at.y + 7 * V, 9);
      expect(wrapAngle(p.yaw - at.yaw - (side * Math.PI) / 2)).toBeCloseTo(0, 9);
      // Between the middle and the edge it faces.
      const out = (p.x - at.x) * Math.sin(p.yaw) + (p.z - at.z) * Math.cos(p.yaw);
      expect(out).toBeGreaterThan(0);
      expect(out).toBeLessThan(7 * V);
    }
  });

  it.each(TURNS)("sits before the screen of a machine, however it came there, turned %i quarters", (rotation) => {
    const d = turned({ ...bed, id: "ent_terminal", assetId: "furniture.terminal", placedItemType: "furniture.terminal", affordances: ["inspect", "rest"] }, rotation, { width: 2, depth: 1 });
    const at = objectStance(d.construction!, volume), tall = around([d], { height: () => 22 * V });
    for (const [x, z] of [[0, 0.8], [0.9, 0.2], [-0.9, -0.5]] as const) {
      const pose = { ...beside(d, x, z), activity: doing("rest", d.id) };
      const p = perchFor(pose, false, tall)!;
      expect(p).toMatchObject({ kind: "desk", id: "desk ent_terminal" });
      // Twelve voxels out from the middle of the desk, on the side of the screen, and facing it.
      expect(p.x - at.x).toBeCloseTo(12 * V * Math.sin(at.yaw), 9);
      expect(p.z - at.z).toBeCloseTo(12 * V * Math.cos(at.yaw), 9);
      expect(Math.abs(wrapAngle(p.yaw - at.yaw))).toBeCloseTo(Math.PI, 9);
      expect(p.y).toBeCloseTo(at.y + 6 * V, 9);
    }
    const pose = beside(d, 0, 0.8);
    expect(perchFor({ ...pose, activity: { ...doing("rest", d.id), phase: "approach" } }, false, tall)).toBeUndefined();
    expect(perchFor({ ...pose, activity: doing("inspect", d.id) }, false, tall)).toBeUndefined();
  });

  it.each(TURNS)("sits on a chair with its back to the chair's, turned %i quarters, wherever it came from", (rotation) => {
    const c = { ...stool(rotation), id: "ent_chair", assetId: "furniture.chair", placedItemType: "furniture.chair" };
    const at = objectStance(c.construction!, volume), room = around([c], { height: () => 22 * V, seat: (id) => (id === "furniture.chair" ? { x: 0, y: 9 * V, z: V } : undefined) });
    for (const [x, z] of [[0, 0.8], [0.7, 0], [0, -0.8]] as const) {
      const p = perchFor({ ...beside(c, x, z), activity: doing("rest", c.id) }, false, room)!;
      expect(p).toMatchObject({ kind: "seat", y: at.y + 9 * V, yaw: at.yaw });
      expect(p.x - at.x).toBeCloseTo(V * Math.sin(at.yaw), 9);
      expect(p.z - at.z).toBeCloseTo(V * Math.cos(at.yaw), 9);
    }
  });

  it("sits down in the middle of a rug, turned to where it came from", () => {
    const r = turned({ ...bed, id: "ent_rug", assetId: "furniture.rug", placedItemType: "furniture.rug", affordances: ["inspect", "rest"] }, 1, { width: 3, depth: 2 });
    const at = objectStance(r.construction!, volume), pose = beside(r, 0.9, 0.4);
    const p = perchFor({ ...pose, activity: doing("rest", r.id) }, false, around([r], { height: () => V }))!;
    expect(p).toMatchObject({ kind: "rug", x: at.x, y: at.y + V, z: at.z });
    expect(p.yaw).toBeCloseTo(Math.atan2(pose.x - at.x, pose.z - at.z), 9);
  });

  it("rests on the ground without a seat of sitting height", () => {
    const s = stool(0);
    const pose = beside(s, 0, 0.7);
    expect(perchFor({ ...pose, activity: doing("rest") }, false, around([s]))).toBeUndefined();
    for (const height of [undefined, 0.15, 1.4]) expect(perchFor({ ...pose, activity: doing("rest", s.id) }, false, around([s], { height: () => height })), String(height)).toBeUndefined();
    const { construction: _, ...log } = s;
    expect(perchFor({ ...pose, activity: doing("rest", s.id) }, false, around([log]))).toBeUndefined();
    expect(perchFor({ ...pose, activity: { ...doing("rest", s.id), phase: "approach" } }, false, around([s]))).toBeUndefined();
  });
});

describe("on a ladder", () => {
  it.each(TURNS)("hangs in front of the rungs and faces them, turned %i quarters", (rotation) => {
    const l = ladder(rotation);
    const at = objectStance(l.construction!, volume);
    const pose = { x: at.x, y: at.y + 0.2, z: at.z, yaw: 1.1, visualSpeed: 0, activity: undefined };
    const p = perchFor(pose, false, around([l], { support: () => at.y }))!;
    expect(p.kind).toBe("ladder");
    // The rungs hang on the object's −Z side: the creature looks at them from +Z, at its own height.
    expect(wrapAngle(p.yaw - at.yaw - Math.PI)).toBeCloseTo(0, 9);
    const out = (p.x - at.x) * Math.sin(at.yaw) + (p.z - at.z) * Math.cos(at.yaw);
    expect(out).toBeCloseTo(5.5 * V, 9);
    expect(p.y).toBe(pose.y);
  });

  it("keeps one perch up the whole column, and none once it stands on the floor or walks off", () => {
    const column = [30, 31, 32].map((y) => ladder(1, y));
    const at = objectStance(column[0]!.construction!, volume);
    const s = around(column, { support: () => at.y });
    const pose = { x: at.x, y: at.y + 0.3, z: at.z, yaw: 0, visualSpeed: 0, activity: undefined };
    const ids = new Set([0.3, 0.5, 0.9, 1.49].map((dy) => perchFor({ ...pose, y: at.y + dy }, false, s)!.id));
    expect(ids.size).toBe(1);
    expect(perchFor({ ...pose, y: at.y + 0.01 }, false, s)).toBeUndefined();
    expect(perchFor({ ...pose, y: at.y + 1.5 }, false, s)).toBeUndefined();
    // Crossing the cell on an upper floor, it walks; between two steps in the cell's middle it climbs, however
    // fast it came to the ladder.
    expect(perchFor({ ...pose, y: at.y + 0.5, visualSpeed: 0.8 }, false, s)).toBeUndefined();
    expect(perchFor({ ...pose, x: at.x + 0.2, visualSpeed: 0.8 }, false, s)).toBeUndefined();
    expect(perchFor({ ...pose, visualSpeed: 0.8 }, false, s)?.kind).toBe("ladder");
    expect(perchFor({ ...pose, x: at.x + 0.5 }, false, s)).toBeUndefined();
  });

  it("knows the ladder's cell from the workshop's rule, never from the model", () => {
    const l = ladder(0);
    const at = objectStance(l.construction!, volume);
    expect(ladderAt({ x: at.x, y: at.y + 0.2, z: at.z }, around([l]))).toBe(l);
    expect(ladderAt({ x: at.x, y: at.y + 0.2, z: at.z }, around([l], { objects: [] }))).toBeUndefined();
    expect(ladderAt({ x: at.x, y: at.y + 0.2, z: at.z }, around([{ ...l, construction: { ...l.construction!, state: "building" } }]))).toBeUndefined();
  });
});
