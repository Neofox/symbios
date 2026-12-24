import { type Entity, type RestorationRule, validate } from "@symbios/contracts";
import { EntityFixtures } from "@symbios/contracts/fixtures";
import { expect, it } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { WorldStore } from "../stream/world-store.ts";
import { hensAt, pretendBeacon, STAGE_SECONDS } from "./pretend-beacon.ts";

const rule = islandManifest.restorations[0] as RestorationRule;
const place = { floor: () => 6.5, anchor: () => ({ x: 10, y: 12, z: 10 }) };

function run(scene: string, seconds: number) {
  const store = new WorldStore(256), pretend = pretendBeacon(scene, [-16.5, 11], rule)!, looks: string[] = [];
  store.entities.set("ent_000001", { ...structuredClone(EntityFixtures["creature-with-inventory"]!), id: "ent_000001" });
  for (let t = 0; t < seconds * 1000; t += 100) {
    store.simMillis = t;
    store.tick = t / 100;
    let sent: Entity[] = [];
    pretend(store, place, (upserts) => { sent = upserts; });
    expect(sent).toHaveLength(4);
    if (t % 1000 === 0) for (const e of store.entities.values()) expect(validate("Entity", e), `${scene} ${t} ${e.id}`).toMatchObject({ ok: true });
    looks.push(store.entities.get("ent_lighthouse")!.assetId);
  }
  return { store, looks: [...new Set(looks)] };
}

it.each([["ruin", 0], ["base", 1], ["tower", 2], ["room", 3], ["lit", 4]] as const)("puts only what a server could send into the page's world: %s", (scene, stage) => {
  const { store, looks } = run(scene, 3);
  expect(looks).toEqual([rule.stages[stage]!.assetId]);
  expect(store.entities.get("ent_lighthouse")!.restoration).toEqual({ stage, stages: 4, wants: rule.stages[stage]!.wants });
  expect(store.recentEvents).toEqual([]);
});

it("builds one stage after the other, and tells of each thing that is brought", () => {
  const { store, looks } = run("build", STAGE_SECONDS * 5 - 0.5);
  expect(looks).toEqual(rule.stages.map((s) => s.assetId));
  for (const e of store.recentEvents) expect(validate("WorldEvent", e)).toMatchObject({ ok: true });
  const told = store.recentEvents.flatMap(({ payload: p }) => (p.type === "restoration" ? [[p.done, p.restoration.stage]] : []));
  expect(told.filter(([done]) => done).map(([, stage]) => stage)).toEqual([1, 2, 3, 4]);
  expect(told.some(([done]) => !done)).toBe(true);
});

it("moves its hens without a jump", () => {
  let last = hensAt(0);
  for (let t = 0.05; t < 60; t += 0.05) {
    const now = hensAt(t);
    now.forEach((hen, i) => expect(Math.hypot(hen.x - last[i]!.x, hen.z - last[i]!.z), `${t} ${i}`).toBeLessThan(0.12));
    last = now;
  }
});

it("is nothing without a scene that it knows, or in a world that has nothing to restore", () => {
  expect(pretendBeacon(null, [0, 0], rule)).toBeUndefined();
  expect(pretendBeacon("mill", [0, 0], rule)).toBeUndefined();
  expect(pretendBeacon("lit", [0, 0], undefined)).toBeUndefined();
});
