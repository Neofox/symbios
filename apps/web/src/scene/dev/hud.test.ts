import type { Entity } from "@symbios/contracts";
import { EnvironmentFixtures } from "@symbios/contracts/fixtures";
import { expect, it } from "vitest";
import { pickedBlocks, worldBlocks, type HudState } from "./hud.ts";
import { meter, picture } from "./ui.ts";

const needs = { satiety: 0.62, hydration: 0.31, energy: 0.1, health: 0.98 };
const creature = {
  id: "ent_000001", kind: "creature", assetId: "creature.prototype", transform: { position: { x: 0, y: 0, z: 0 }, yaw: 0 },
  creature: { species: "creature.prototype", needs, maxSpeedMetersPerSecond: 1.4, carryCapacity: 16, asleep: false },
  activity: { commandId: "cmd_1", kind: "move_to", phase: "approach", progress: 0.3, startedTick: 1 },
  inventory: { capacity: 16, items: [{ itemType: "food.berry", quantity: 4 }, { itemType: "seed.apple", quantity: 1 }] },
} as Entity;
const state = {
  info: { phase: "live" }, streamName: "live", labState: undefined, tick: 3398, timeOfDay: 0.2583, creature, name: "Moss", minding: false,
  season: "Spring, day 1", environment: EnvironmentFixtures["regional-weather"], warnings: [], workshop: { stations: [], objects: [] },
} as unknown as HudState;
const html = (s: HudState) => worldBlocks(s).map((b) => b.html).join("\n");

it("tells the hour, the sky and the body in words, without raw numbers", () => {
  const all = html(state);
  for (const words of ["06:11", "Dawn", "Spring, day 1", "Live", "Food", "Thirsty", "Worn out", "Health", "Walking"]) expect(all).toContain(words);
  for (const raw of ["3398", "3,398", "move to", "approach"]) expect(all).not.toContain(raw);
  expect(html({ ...state, minding: true })).not.toContain("Walking");
});

it("shows what was clicked, and keeps ids and assets for its details", () => {
  const [facts, raw] = pickedBlocks(creature, state);
  expect(facts!.html).toContain("Moss");
  expect(facts!.html).toContain("Carries 4 berry, 1 apple seed");
  expect(facts!.html).not.toContain("ent_000001");
  expect(raw!.html).toContain("ent_000001");
});

it("tells what it plays, and that a sign is still bare", () => {
  const tune = { title: "<b>Dawn</b>", eighthMillis: 200, notes: [{ pitch: 72, eighths: 1 }] };
  const plays = html({ ...state, creature: { ...creature, activity: { ...creature.activity!, kind: "play", phase: "perform", tune } } });
  expect(plays).toContain("Playing “&lt;b&gt;Dawn&lt;/b&gt;”");
  const rule = { itemType: "furniture.sign", assetId: "furniture.sign", kind: "furniture", affordances: ["inspect"], bears: ["words"] };
  const sign = { id: "ent_000070", kind: "furniture", assetId: "furniture.sign", placedItemType: "furniture.sign", construction: { state: "complete" } } as Entity;
  const picked = (e: Entity) => pickedBlocks(e, { ...state, workshop: { stations: [], objects: [rule] } } as unknown as HudState)[0]!.html;
  expect(picked(sign)).toContain("Nothing is written on it yet");
  expect(picked({ ...sign, work: { words: "Hello" } })).not.toContain("Nothing");
});

it("escapes a label that the stream sends", () => {
  expect(pickedBlocks({ ...creature, creature: undefined, label: "<b>x" } as unknown as Entity, state)[0]!.html).not.toContain("<b>");
});

it("lays a block for the smallest share, and the last one only when it is all there", () => {
  const laid = (share: number) => meter("m", share, "").match(/--full:(\d+)/)![1];
  expect([0, 0.001, 0.5, 0.999, 1].map(laid)).toEqual(["0", "1", "5", "9", "10"]);
  expect(picture("moon")).toMatch(/^<svg class="pic" viewBox="0 0 9 9" aria-hidden="true"><path d="M3 0h3v1h-3z/);
});
