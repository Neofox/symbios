import type { WorldEvent } from "@symbios/contracts";
import { expect, it } from "vitest";
import islandManifest from "../../../../worlds/island/manifest.json" with { type: "json" };
import { broughtAt, isBeacon, isRestored } from "./restoring.ts";

const brought = (seq: number, simMillis: number, done: boolean) => ({ seq, simMillis, payload: { type: "restoration", entityId: "ent_lighthouse", assetId: "landmark.lighthouse_base", done, restoration: { stage: 1, stages: 4, wants: [] } } }) as unknown as WorldEvent;
const rules = islandManifest.restorations as Parameters<typeof isBeacon>[1];

it("tells what was brought a moment ago, and nothing old or yet to be drawn", () => {
  const events = [brought(1, 1000, false), brought(2, 4000, true), brought(3, 6000, false), { seq: 4, simMillis: 4000, payload: { type: "doze_changed" } } as unknown as WorldEvent];
  expect(broughtAt(events, 5000, 2)).toEqual([{ key: "2 brought", entityId: "ent_lighthouse", done: true, age: 1 }]);
  expect(broughtAt(events, 9000, 2)).toEqual([]);
});

it("is a light only when the last stage stands, and the rules make it one", () => {
  const at = (stage: number, assetId = "landmark.lighthouse") => ({ assetId, restoration: { stage, stages: 4, wants: [] } });
  expect([0, 3, 4].map((n) => isRestored(at(n)))).toEqual([false, false, true]);
  expect(isRestored({})).toBe(false);
  expect(isBeacon(at(4), rules)).toBe(true);
  expect(isBeacon(at(3, "landmark.lighthouse_room"), rules)).toBe(false);
  expect(isBeacon(at(4, "landmark.mill"), rules)).toBe(false);
  expect(isBeacon(at(4), undefined)).toBe(false);
  expect(isBeacon(at(4), rules!.map((r) => ({ ...r, light: false })))).toBe(false);
});
