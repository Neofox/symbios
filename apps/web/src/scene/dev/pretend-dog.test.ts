import { type Entity, validate } from "@symbios/contracts";
import { EntityFixtures } from "@symbios/contracts/fixtures";
import { expect, it } from "vitest";
import { WorldStore } from "../stream/world-store.ts";
import { playAt, pretendDog } from "./pretend-dog.ts";

const place = { floor: () => 6, anchor: () => ({ x: 10, y: 12, z: 10 }) };

it.each(["play", "poses", "finds", "moods", "fire", "run", "walk", "door"])("puts only what a server could send into the page's world: %s", (scene) => {
  const store = new WorldStore(), pretend = pretendDog(scene, [40, 20])!;
  store.entities.set("ent_000001", { ...structuredClone(EntityFixtures["creature-with-inventory"]!), id: "ent_000001" });
  for (let t = 0; t < 40_000; t += 100) {
    store.simMillis = t;
    store.tick = t / 100;
    let sent: Entity[] = [];
    pretend(store, place, (upserts) => { sent = upserts; });
    expect(sent.length).toBeGreaterThan(0);
    if (t % 1000 === 0) for (const e of sent) expect(validate("Entity", e), `${scene} ${t} ${e.id}`).toMatchObject({ ok: true });
  }
  for (const e of store.recentEvents) expect(validate("WorldEvent", e)).toMatchObject({ ok: true });
  expect(store.recentEvents.length > 0).toBe(scene === "play");
});

it("moves its dog without a jump", () => {
  let last = playAt(0).dogs[0]!;
  for (let t = 0.05; t < 34; t += 0.05) {
    const dog = playAt(t).dogs[0]!;
    expect(Math.hypot(dog.x - last.x, dog.z - last.z), String(t)).toBeLessThan(0.2);
    last = dog;
  }
});

it("is nothing without a scene that it knows", () => {
  expect(pretendDog(null, [0, 0])).toBeUndefined();
  expect(pretendDog("cat", [0, 0])).toBeUndefined();
});
