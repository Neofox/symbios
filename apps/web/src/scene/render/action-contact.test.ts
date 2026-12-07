import { describe, expect, it } from "vitest";
import { Group, Vector3 } from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import type { Activity } from "@symbios/contracts";
import { WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import sprout from "../../../../../assets/source/creatures/creature.prototype.asset.ts";
import island from "../../../../../assets/source/terrain/island.terrain.ts";
import { compileAsset } from "../pipeline/compile.ts";
import type { VisualPose } from "../stream/interpolation.ts";
import { pondLevelAt, worldToCell } from "../terrain/terrain-data.ts";
import { islandPalette } from "../voxel/palette.ts";
import { shoreContact } from "./action-contact.ts";
import { clipForActivity, CreatureController } from "./creature.ts";

const terrain = island.build();
const snapshot = WorldSnapshotFixtures["island-midmorning"]!;
const creature = snapshot.entities.find((e) => e.creature)!;
const pond = snapshot.entities.find((e) => e.kind === "water")!.transform.position;
const drink: Activity = { commandId: "sip-1", kind: "drink", phase: "perform", startedTick: 10, progress: 0.5 };
const bank: VisualPose = { x: 7.6, y: 0.5, z: 5.4, yaw: 0.9273, visualSpeed: 0, speed: 0, catchingUp: false, activity: drink };

describe("streamed action contact", () => {
  it("uses wet terrain within reach on the actual fixture bank", () => {
    const contact = shoreContact(terrain, bank, pond)!;
    expect(contact.inland).toBe(true);
    expect(contact.y).toBe(pondLevelAt(terrain, ...worldToCell(terrain, contact.x, contact.z)));
    expect(Math.hypot(contact.x - bank.x, contact.z - bank.z)).toBeLessThan(1.18);
    expect(shoreContact(terrain, { ...bank, x: 0.5, y: 1, z: 2.5 }, pond)).toBeUndefined();
  });

  it("touches the surface with the compiled muzzle and emits once per live command", async () => {
    const asset = compileAsset(sprout, islandPalette, "creature.ts", "creature.glb");
    const gltf = await new GLTFLoader().parseAsync(Uint8Array.from(asset.glb).buffer, "");
    const root = new Group();
    root.position.set(bank.x, bank.y, bank.z);
    root.rotation.y = bank.yaw;
    root.add(gltf.scene);
    const rig = new CreatureController(gltf.scene, gltf.animations);
    const muzzle = gltf.scene.getObjectByName("muzzle")!;
    const boots = ["sole_l", "sole_r"].map((name) => gltf.scene.getObjectByName(name)!);
    const position = new Vector3();
    const step = (activity: Activity, fresh: boolean, epoch = "island") => {
      const pose = { ...bank, activity };
      rig.update(1 / 60, creature, pose, 0);
      return rig.reachWater(pose, terrain, pond, epoch, fresh);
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
