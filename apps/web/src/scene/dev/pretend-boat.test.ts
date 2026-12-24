import { parse } from "@symbios/contracts";
import { EntityFixtures } from "@symbios/contracts/fixtures";
import { expect, it } from "vitest";
import island from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { WorldStore } from "../stream/world-store.ts";
import { pretendBoat } from "./pretend-boat.ts";

const rules = parse("WorldManifest", island).finds!.trade;
const place = { floor: () => 0.5, anchor: () => ({ x: 45, y: 17, z: 332 }) };

it("previews a complete visit with contract-shaped events and no made-up changes to the creature", () => {
  const store = new WorldStore(), pretend = pretendBoat("visit", rules)!;
  const creature = structuredClone(EntityFixtures["creature-with-inventory"]!);
  store.entities.set(creature.id, creature);
  const left = [0, 2, 3, 9, 13, 18, 23, 26].map((s) => {
    store.simMillis = s * 1000;
    store.tick = s * 10;
    pretend(store, place, () => {});
    for (const e of store.entities.values()) parse("Entity", e);
    return store.entities.get("ent_pretendboat")?.trade?.wants.length;
  });
  expect(left).toEqual([undefined, 2, 2, 1, 0, undefined, undefined, 2]);
  expect(store.recentEvents.map((e) => parse("WorldEvent", e).payload.type)).toEqual(["entity_created", "traded", "traded", "entity_removed", "entity_created"]);
  expect(creature).toEqual(EntityFixtures["creature-with-inventory"]);
});

it("does not pretend without a known scene and a matching order", () => {
  expect(pretendBoat(null, rules)).toBeUndefined();
  expect(pretendBoat("landed", undefined)).toBeUndefined();
});
