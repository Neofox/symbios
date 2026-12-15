import { describe, expect, it } from "vitest";
import { Group, Vector3 } from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import type { Activity, Vec3 } from "@symbios/contracts";
import { WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import sprout from "../../../../../assets/source/creatures/creature.prototype.asset.ts";
import { body, fixture, floor, type Fixture } from "../blocks/test-fixture.ts";
import { compileAsset } from "../pipeline/compile.ts";
import type { VisualPose } from "../stream/interpolation.ts";
import { islandPalette } from "../voxel/palette.ts";
import { shoreContact } from "./action-contact.ts";
import { clipForActivity, CreatureController } from "./creature.ts";

const snapshot = WorldSnapshotFixtures["island-midmorning"]!;
const creature = snapshot.entities.find((e) => e.creature)!;
const drink: Activity = { commandId: "sip-1", kind: "drink", phase: "perform", startedTick: 10, progress: 0.5 };

// Volume origin (-4, -2, -4) m at 0.5 m blocks. The stone bank tops out at y = 0 (layer 3); the pool
// fills x blocks 8..11 and z blocks 4..8 of layer 3, with its surface 0.1 m below the bank.
const pond = (originY = -2, bump = 0): Fixture =>
  fixture((set) => {
    floor(set);
    for (let x = 8; x < 12; x++) for (let z = 4; z < 9; z++) set(x, 3, z, "water");
  }, [body("pool_1", { x: 8, y: 3, z: 4 }, -100 + bump)], undefined, { x: -4, y: originY, z: -4 });
const bank: VisualPose = { x: -0.25, y: 0, z: -0.75, yaw: Math.PI / 2, visualSpeed: 0, speed: 0, catchingUp: false, activity: drink, heldItem: undefined };
const target: Vec3 = { x: 0.75, y: -0.1, z: -0.75 };

/** A sea cell column beside a one-block step: the bank is layer 4 (top 0.5 m), the sea level 0.375 m. */
const shore = (originY = -2, bump = 0): Fixture =>
  fixture((set) => {
    floor(set);
    for (let x = 0; x < 12; x++) for (let z = 0; z < 32; z++) set(x, 4, z, "water");
    for (let x = 12; x < 32; x++) for (let z = 0; z < 32; z++) set(x, 4, z, "stone");
  }, [body("sea", { x: 0, y: 4, z: 0 }, 375 + bump, "sea")], undefined, { x: -4, y: originY, z: -4 });

describe("streamed action contact", () => {
  it("uses the exposed pool surface within reach on the bank", () => {
    const f = pond();
    const contact = shoreContact(f.ground, bank, target)!;
    expect(contact.inland).toBe(true);
    expect(contact.y).toBe(-0.1);
    expect(contact.x).toBeGreaterThanOrEqual(0);
    expect(Math.hypot(contact.x - bank.x, contact.z - bank.z)).toBeLessThan(1.18);
    // Far from the pool, or standing too high or too low for its level, there is no contact.
    expect(shoreContact(f.ground, { ...bank, x: -3, z: 3.5 }, target)).toBeUndefined();
    expect(shoreContact(f.ground, { ...bank, y: 0.5 }, target)).toBeUndefined();
    expect(shoreContact(f.ground, { ...bank, y: -0.4 }, target)).toBeUndefined();
  });

  it("does not drink from water that a solid directly covers", () => {
    const covered = fixture((set) => {
      floor(set);
      for (let x = 8; x < 12; x++) for (let z = 4; z < 9; z++) set(x, 3, z, "water");
      for (let x = 8; x < 12; x++) for (let z = 4; z < 9; z++) set(x, 4, z, "plank");
    }, [body("pool_1", { x: 8, y: 3, z: 4 }, 0)]);
    expect(shoreContact(covered.ground, bank, target)).toBeUndefined();
  });

  it("finds the sea from the bank wherever the volume's base sits", () => {
    const f = shore();
    // Stand on the layer-4 bank column x = 12, facing -x toward the sea cells at x <= 11.
    const pose = { x: wx(12) + 0.25, y: 0.5, z: 0, yaw: -Math.PI / 2 };
    const contact = shoreContact(f.ground, pose)!;
    expect(contact.inland).toBe(false);
    expect(contact.y).toBe(0.375);
    const raised = shore(0, 2000);
    expect(shoreContact(raised.ground, { ...pose, y: pose.y + 2 })).toEqual({ ...contact, y: contact.y + 2 });
    // Facing inland: dry ground ahead is never water, however high the island sits.
    const inland = { ...pose, yaw: Math.PI / 2 };
    expect(shoreContact(f.ground, inland)).toBeUndefined();
    expect(shoreContact(raised.ground, { ...inland, y: inland.y + 2 })).toBeUndefined();
  });

  it("touches the surface with the compiled muzzle and emits once per live command", async () => {
    const asset = compileAsset(sprout, islandPalette, "creature.ts", "creature.glb");
    const gltf = await new GLTFLoader().parseAsync(Uint8Array.from(asset.glb).buffer, "");
    const root = new Group();
    root.position.set(bank.x, bank.y, bank.z);
    root.rotation.y = bank.yaw;
    root.add(gltf.scene);
    const rig = new CreatureController(gltf.scene, gltf.animations);
    const ground = pond().ground;
    const muzzle = gltf.scene.getObjectByName("muzzle")!;
    const boots = ["sole_l", "sole_r"].map((name) => gltf.scene.getObjectByName(name)!);
    const position = new Vector3();
    const step = (activity: Activity, fresh: boolean, epoch = "island") => {
      const pose = { ...bank, activity: { ...activity, targetPosition: target } };
      rig.update(1 / 60, creature, pose, 0);
      return rig.reachWater(pose, ground, target, epoch, fresh);
    };
    let rings = 0;
    for (let frame = 0; frame < 120; frame++) {
      const contact = step(drink, true);
      for (const boot of boots) expect(Math.abs(boot.getWorldPosition(position).y - bank.y)).toBeLessThan(0.04);
      if (!contact) continue;
      rings++;
      muzzle.getWorldPosition(position);
      expect(position.distanceTo(new Vector3(contact.x, contact.y, contact.z))).toBeLessThan(0.015);
    }
    expect(rings).toBe(1);
    const stale = { ...drink, startedTick: 12, commandId: "sip-2" };
    expect(step(stale, false)).toBeUndefined();
    expect(step(stale, true)).toBeUndefined();
    expect(step(drink, true)).toBeUndefined();
    expect(step(drink, true, "new-epoch")).toBeDefined();
    expect(step({ ...stale, phase: "approach" }, true, "new-epoch")).toBeUndefined();
    expect(root.position.toArray()).toEqual([bank.x, bank.y, bank.z]);

    for (const kind of ["plant", "water", "craft"] as const) {
      expect(clipForActivity({ ...drink, kind }, 0, false)).toBe(kind);
      expect(rig.resolve(kind)).toBe(kind);
    }
    const oldRig = new CreatureController(new Group(), gltf.animations.filter((clip) => clip.name === "work"));
    expect(oldRig.resolve("plant")).toBe("work");
    expect(oldRig.resolve("water")).toBe("work");
    expect(oldRig.resolve("craft")).toBe("work");
  });
});

function wx(bx: number): number {
  return -4 + bx / 2;
}

it("uses the hand-to-mouth clip for carried drinks even beside water", () => {
  expect(clipForActivity(drink, 0, false)).toBe("eat");
  expect(clipForActivity({ ...drink, targetPosition: target }, 0, false)).toBe("drink");
  expect(clipForActivity({ ...drink, targetEntityId: "ent_000014" }, 0, false)).toBe("drink");
  expect(shoreContact(pond().ground, bank, target, "wb_other")).toBeUndefined();
});
