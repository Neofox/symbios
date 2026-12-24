import type { AnimalDeed, WorldEvent } from "@symbios/contracts";
import { expect, it } from "vitest";
import { deedsAt, lastDeed } from "./deeds.ts";

const event = (seq: number, simMillis: number, deed: AnimalDeed, animalId = "ent_stray000001"): WorldEvent =>
  ({ seq, worldId: "wld_island", tick: simMillis / 100, simMillis, wallUnixMillis: 0, subjectIds: [animalId], payload: { type: "animal_deed", animalId, deed, creatureId: "ent_000001" } });

it("tells what animals did a moment ago, and neither what is over nor what is not drawn yet", () => {
  const events = [event(1, 1000, "came_ashore"), event(2, 9000, "barked"), event(3, 9500, "came", "ent_000210"), event(4, 10_400, "ate")];
  const done = deedsAt(events, 10_000, 5);
  expect(done.map((d) => [d.deed, d.age])).toEqual([["barked", 1], ["came", 0.5]]);
  expect(done[0]).toMatchObject({ animalId: "ent_stray000001", creatureId: "ent_000001" });
  expect(new Set(done.map((d) => d.key)).size).toBe(2);
  expect(lastDeed(done, "ent_stray000001")?.deed).toBe("barked");
  expect(lastDeed(done, "ent_stray000001", "came")).toBeUndefined();
  expect(lastDeed(done, "ent_none")).toBeUndefined();
});

it("leaves other events alone", () => {
  expect(deedsAt([{ ...event(1, 1000, "ate"), payload: { type: "letters_read", creatureId: "ent_000001", letterIds: [1] } }], 1000, 5)).toEqual([]);
});
