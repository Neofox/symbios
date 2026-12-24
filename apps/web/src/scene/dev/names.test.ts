import { expect, it } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { count, listed, ordinal, some } from "./names.ts";

it("has the right article and the right plural for what is new on the island", () => {
  const both = (slug: string) => `${some(slug)}, ${count(slug, 3)}`;
  expect(["food.egg", "food.fried_egg", "food.omelette", "food.cake", "food.dried_fish", "food.dried_berry"].map(both)).toEqual([
    "an egg, 3 eggs", "a fried egg, 3 fried eggs", "an omelette, 3 omelettes", "a cake, 3 cakes", "a dried fish, 3 dried fish", "a dried berry, 3 dried berries",
  ]);
  expect(["curio.map", "curio.treasure_box", "curio.sea_chest", "curio.crate", "curio.compass", "curio.figurine", "furniture.fence", "animal.hen"].map(both)).toEqual([
    "a map, 3 maps", "a treasure box, 3 treasure boxes", "a sea chest, 3 sea chests", "a crate, 3 crates", "a compass, 3 compasses", "a figurine, 3 figurines", "a fence, 3 fences", "a hen, 3 hens",
  ]);
  expect(["block.compost", "material.scraps"].map(both)).toEqual(["compost, 3 compost", "scraps, 3 scraps"]);
});

it("counts what the lighthouse wants as one would say it", () => {
  const { stages } = islandManifest.restorations[0]!;
  expect(stages.map((s) => listed(s.wants.toSorted((a, b) => (a.itemType < b.itemType ? -1 : 1))))).toEqual([
    "24 cobble and 3 mortar", "24 cut stone and 4 mortar", "24 planks, 6 ladders and 4 ropes", "12 charcoal, 8 glass and 2 iron ingots", "",
  ]);
  expect(count("tool.knife", 2)).toBe("2 knives");
  expect(count("tool.knife", 1)).toBe("1 knife");
  expect(count("curio.starfish", 2)).toBe("2 starfish");
});

it("keeps what it said of things before", () => {
  expect(["food.bread", "food.fish_soup", "curio.driftwood", "curio.sea_glass", "curio.pine_cone", "food.apple", "seed.wheat", "tool.rod"].map(some)).toEqual([
    "bread", "fish soup", "a piece of driftwood", "a piece of sea glass", "a pine cone", "an apple", "a wheat seed", "a fishing rod",
  ]);
  expect([1, 2, 4, 12].map(ordinal)).toEqual(["first", "second", "fourth", "12th"]);
});
