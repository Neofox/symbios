import type { Activity, Entity } from "@symbios/contracts";
import { WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { Group, Vector3 } from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import { beforeAll, describe, expect, it } from "vitest";
import sprout from "../../../../../assets/source/creatures/creature.prototype.asset.ts";
import { compileAsset } from "../pipeline/compile.ts";
import type { VisualPose } from "../stream/interpolation.ts";
import { ROUND } from "../typing.ts";
import { islandPalette } from "../voxel/palette.ts";
import { clipForActivity, CreatureController, dozes, liesDown } from "./creature.ts";
import type { Perch } from "./perch.ts";

const performing = (kind: Activity["kind"]): Activity => ({ commandId: "cmd_00000000000000000000000001", kind, phase: "perform", startedTick: 10, progress: 0.5 });

describe("clipForActivity", () => {
  it("digging, building, picking up and clearing each play their own clip", () => {
    for (const [kind, clip] of [["dig", "dig"], ["build_block", "build"], ["place", "build"], ["pick_up", "pick_up"], ["clear", "work"]] as const) {
      expect(clipForActivity(performing(kind), 0, false), kind).toBe(clip);
      // Walking to the block still walks, and a held approach idles.
      expect(clipForActivity(performing(kind), 1, false), kind).toBe("walk");
      expect(clipForActivity({ ...performing(kind), phase: "approach" }, 0, false), kind).toBe("idle");
    }
  });

  it("strikes and builds ahead at a block above its feet, and down at any other", () => {
    for (const kind of ["build_block", "place"] as const) {
      expect(clipForActivity(performing(kind), 0, false, { ahead: true }), kind).toBe("build_ahead");
      expect(clipForActivity(performing(kind), 0, false, { ahead: false }), kind).toBe("build");
    }
    expect(clipForActivity(performing("dig"), 0, false, { ahead: true })).toBe("dig_ahead");
    expect(clipForActivity(performing("dig"), 0, false, { ahead: false })).toBe("dig");
  });

  it("plays, and works at what it writes, paints, carves and posts", () => {
    expect(clipForActivity(performing("play"), 0, false)).toBe("play");
    expect(clipForActivity(performing("inscribe"), 0, false)).toBe("work");
    expect(clipForActivity(performing("post_letter"), 0, false)).toBe("work");
  });

  it("beats a drum, rummages in a chest and looks at what it found", () => {
    expect(clipForActivity(performing("play"), 0, false, { drums: true })).toBe("drum");
    for (const kind of ["put_in", "take_out"] as const) expect(clipForActivity(performing(kind), 0, false), kind).toBe("gather");
    expect(clipForActivity(undefined, 0, false, { finds: true, tired: true })).toBe("inspect");
    expect(clipForActivity(undefined, 1, false, { finds: true })).toBe("walk");
    expect(clipForActivity(performing("eat"), 0, false, { finds: true })).toBe("eat");
  });

  it("sits on a seat, types at a machine and rests on the ground", () => {
    expect(clipForActivity(performing("rest"), 0, false, { perch: "desk" })).toBe("type");
    expect(clipForActivity(performing("rest"), 0, true, { perch: "desk" })).toBe("sleep");
    expect(clipForActivity(performing("rest"), 0, false, { perch: "seat" })).toBe("sit");
    expect(clipForActivity(performing("rest"), 0, false)).toBe("rest");
  });

  it("on a ladder it climbs, clings or works with one paw", () => {
    expect(clipForActivity(undefined, 0, false, { perch: "ladder", climbing: true })).toBe("climb");
    expect(clipForActivity(performing("dig"), 0, false, { perch: "ladder", climbing: true })).toBe("climb");
    for (const kind of ["dig", "build_block", "place", "pick_up", "clear", "gather"] as const) expect(clipForActivity(performing(kind), 0, false, { perch: "ladder" }), kind).toBe("ladder_work");
    for (const kind of ["wait", "inspect", "move_to"] as const) expect(clipForActivity(performing(kind), 0, false, { perch: "ladder" }), kind).toBe("cling");
    expect(clipForActivity(undefined, 0, false, { perch: "ladder", tired: true, waking: true })).toBe("cling");
  });

  it("stretches after a sleep and slumps when tired, only while it stands idle", () => {
    expect(clipForActivity(undefined, 0, false, { waking: true, tired: true })).toBe("wake");
    expect(clipForActivity(undefined, 0, false, { tired: true })).toBe("tired");
    expect(clipForActivity(performing("wait"), 0, false, { tired: true })).toBe("tired");
    const about = { waking: true, tired: true };
    expect(clipForActivity(undefined, 1, false, about)).toBe("walk");
    expect(clipForActivity(performing("eat"), 0, false, about)).toBe("eat");
    expect(clipForActivity(undefined, 0, true, about)).toBe("sleep");
  });
});

describe("liesDown", () => {
  it("is the sleeping pose, from the creature's state or its performing sleep, and no other", () => {
    expect(liesDown(true, undefined)).toBe(true);
    expect(liesDown(false, performing("sleep"))).toBe(true);
    expect(liesDown(false, { ...performing("sleep"), phase: "approach" })).toBe(false);
    // Resting sits up, with its head at almost its standing height.
    expect(liesDown(false, performing("rest"))).toBe(false);
    expect(liesDown(false, undefined)).toBe(false);
    expect(liesDown(undefined, undefined)).toBe(false);
  });
});

describe("CreatureController", () => {
  let glb: ArrayBuffer;
  beforeAll(() => {
    glb = Uint8Array.from(compileAsset(sprout, islandPalette, "creature.ts", "creature.glb").glb).buffer;
  });
  const entity = WorldSnapshotFixtures["island-midmorning"]!.entities.find((e) => e.creature)!;
  const stand: VisualPose = { x: -9.75, y: 7, z: 11.75, yaw: Math.PI / 2, visualSpeed: 0, speed: 0, catchingUp: false, activity: undefined, heldItem: undefined };
  const inBed: Perch = { kind: "bed", id: "bed ent_000036", x: -9, y: 7.4375, z: 11.625, yaw: Math.PI };

  async function rig(without: string[] = []) {
    const g = await new GLTFLoader().parseAsync(glb.slice(0), "");
    const root = new Group();
    root.add(g.scene);
    const c = new CreatureController(g.scene, g.animations.filter((a) => !without.includes(a.name)));
    const at = new Vector3(), was = new Vector3(NaN);
    let step = 0;
    /** One frame, at the server's pose `p`; `step` keeps the longest move of the drawn body between frames. */
    const frame = (asleep: boolean, perch?: Perch, p: Partial<VisualPose> = {}, more: Partial<NonNullable<Entity["creature"]>> = {}, dt = 1 / 60) => {
      const pose = { ...stand, ...p };
      root.position.set(pose.x, pose.y, pose.z);
      root.rotation.y = pose.yaw;
      c.update(dt, { ...entity, creature: { ...entity.creature!, asleep, ...more } }, pose, undefined, perch);
      root.updateMatrixWorld(true);
      g.scene.getWorldPosition(at);
      if (!Number.isNaN(was.x)) step = Math.max(step, at.distanceTo(was));
      was.copy(at);
      return at.toArray();
    };
    const yaw = () => {
      const d = g.scene.getWorldDirection(new Vector3());
      return Math.atan2(d.x, d.z);
    };
    return { c, root, model: g.scene, frame, yaw, step: () => step, still: () => (step = 0) };
  }
  const near = (got: number[], want: number[], digits = 6) => got.forEach((v, i) => expect(v).toBeCloseTo(want[i]!, digits));

  it("is in bed at once when first seen asleep, or after a seek", async () => {
    const r = await rig();
    near(r.frame(true, inBed), [inBed.x, inBed.y, inBed.z]);
    expect(Math.abs(r.yaw())).toBeCloseTo(Math.PI, 5);
    // The entity stays where the server put it.
    expect(r.root.position.toArray()).toEqual([stand.x, stand.y, stand.z]);
    r.c.settle();
    near(r.frame(false), [stand.x, stand.y, stand.z]);
    r.c.settle();
    near(r.frame(true, inBed), [inBed.x, inBed.y, inBed.z]);
  });

  it("sways in the time of the tune that it plays, with its boots on the ground", async () => {
    const sways = async (eighthMillis: number) => {
      const r = await rig();
      const activity = { ...performing("play"), tune: { eighthMillis, notes: [{ pitch: 72, eighths: 16 }] } };
      const body = r.model.getObjectByName("body")!, sole = r.model.getObjectByName("sole_l")!, at = new Vector3();
      let turns = 0, was = 0;
      for (let i = 0; i < 480; i++) {
        r.frame(false, undefined, { activity });
        if (i < 60) continue;
        const lean = Math.sign(body.rotation.z);
        if (lean !== was && was) turns++;
        was = lean || was;
        expect(Math.abs(sole.getWorldPosition(at).y - stand.y)).toBeLessThan(0.03);
      }
      expect(r.c.current).toBe("play");
      return turns;
    };
    // Twice a loop, which is eight eighths, in seven seconds.
    expect(await sways(250)).toBe(7);
    expect(await sways(125)).toBe(14);
  });

  it("types by the world's clock, and stands still with it", async () => {
    const r = await rig(), atDesk: Perch = { kind: "desk", id: "desk ent_terminal", x: -9.5, y: 7.375, z: 11, yaw: 0 };
    const arm = r.model.getObjectByName("arm_r")!, held = (clock: number, frames: number) => {
      r.c.clock = clock;
      for (let i = 0; i < frames; i++) r.frame(false, atDesk, { activity: performing("rest") });
      return arm.quaternion.toArray();
    };
    const then = held(3.1, 60);
    expect(r.c.current).toBe("type");
    expect(held(3.1, 30)).toEqual(then);
    expect(held(5, 1)).not.toEqual(then);
    // A round later it does the same again.
    near(held(3.1 + ROUND, 1), then);
  });

  it("dozes where it stands while its mind is away, and holds on to a ladder", async () => {
    const r = await rig();
    near(r.frame(false, undefined, {}, { dozingSince: 50 }), [stand.x, stand.y, stand.z]);
    expect(r.c.current).toBe("sleep");
    r.c.settle();
    r.frame(false);
    expect(r.c.current).not.toBe("sleep");
    expect(dozes({ ...entity.creature!, dozingSince: 50 }, { ...inBed, kind: "ladder" })).toBe(false);
    expect(dozes({ ...entity.creature!, dozingSince: 0 })).toBe(true);
    expect(dozes(entity.creature)).toBe(false);
  });

  it("eases into bed and back to the server's position without a jump", async () => {
    const r = await rig();
    r.frame(false);
    for (let i = 0; i < 90; i++) r.frame(true, inBed);
    near(r.frame(true, inBed), [inBed.x, inBed.y, inBed.z]);
    expect(r.step()).toBeLessThan(0.05);
    r.still();
    for (let i = 0; i < 90; i++) r.frame(false);
    near(r.frame(false), [stand.x, stand.y, stand.z]);
    expect(r.yaw()).toBeCloseTo(stand.yaw, 5);
    expect(r.step()).toBeLessThan(0.05);
  });

  it("catches up with a creature that walks off while it gets up", async () => {
    const r = await rig();
    r.frame(true, inBed);
    let last: number[] = [];
    for (let i = 1; i <= 90; i++) last = r.frame(false, undefined, { z: stand.z - i * 0.02, visualSpeed: 1.2 });
    near(last, [stand.x, stand.y, stand.z - 1.8]);
    expect(r.step()).toBeLessThan(0.08);
    expect(r.c.clipLog).not.toContain("wake");
  });

  it("wakes with one stretch, then idles", async () => {
    const r = await rig();
    for (let i = 0; i < 30; i++) r.frame(true, inBed);
    for (let i = 0; i < 60; i++) r.frame(false);
    expect(r.c.current).toBe("wake");
    for (let i = 0; i < 180; i++) r.frame(false);
    expect(r.c.current).toBe("idle");
    expect(r.c.clipLog.filter((n) => n === "wake")).toHaveLength(1);
  });

  it("never stretches when it is first seen awake, or awake after a seek", async () => {
    const r = await rig();
    r.frame(false);
    expect(r.c.current).toBe("idle");
    r.frame(true);
    r.c.settle();
    r.frame(false);
    expect(r.c.current).toBe("idle");
  });

  it("slumps while its energy is low", async () => {
    const r = await rig();
    r.frame(false, undefined, {}, { needs: { ...entity.creature!.needs, energy: 0.1 } });
    expect(r.c.current).toBe("tired");
    r.frame(false, undefined, {}, { needs: { ...entity.creature!.needs, energy: 0.9 } });
    expect(r.c.current).toBe("idle");
  });

  it("climbs hand over hand with the height, up and down, and clings when it stops", async () => {
    const r = await rig();
    const perch = (y: number): Perch => ({ kind: "ladder", id: "ladder", x: 0, y, z: 0.3, yaw: Math.PI, rung: (y * 2) % 1 });
    const paws = (y: number) => {
      r.frame(false, perch(y), { x: 0, y, z: 0, yaw: 0 });
      return [r.model.getObjectByName("arm_l")!.rotation.x, r.model.getObjectByName("arm_r")!.rotation.x];
    };
    let y = 7.1;
    for (; y < 7.9; y += 0.02) paws(y);
    expect(r.c.current).toBe("climb");
    // Half a block apart, the paws have changed places; a whole block apart they are back.
    const a = paws(8), b = paws(8.25), c = paws(8.5), down = paws(8.25);
    expect(Math.abs(a[0]! - a[1]!)).toBeGreaterThan(0.5);
    expect(b[0]).toBeCloseTo(a[1]!, 1);
    expect(c[0]).toBeCloseTo(a[0]!, 1);
    expect(down[0]).toBeCloseTo(b[0]!, 1);
    // Held between two steps, it keeps that pose; on a whole step it clings.
    for (let i = 0; i < 60; i++) expect(paws(8.25)[0]).toBeCloseTo(b[0]!, 5);
    expect(r.c.current).toBe("climb");
    for (let i = 0; i < 60; i++) paws(8.5);
    expect(r.c.current).toBe("cling");
  });

  it("falls back to the older clips of an asset without the new ones", async () => {
    const r = await rig(["climb", "cling", "ladder_work", "dig", "dig_ahead", "build", "build_ahead", "pick_up", "sit", "wake", "tired"]);
    const want = { climb: "walk", cling: "idle", ladder_work: "work", dig: "work", dig_ahead: "work", build: "work", build_ahead: "work", pick_up: "work", sit: "rest", wake: "idle", tired: "idle" } as const;
    for (const [clip, older] of Object.entries(want)) expect(r.c.resolve(clip as keyof typeof want), clip).toBe(older);
    for (let i = 0; i < 30; i++) r.frame(true);
    r.frame(false);
    expect(r.c.current).toBe("idle");
  });
});
