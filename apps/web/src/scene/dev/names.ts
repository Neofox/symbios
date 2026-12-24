import type { Work } from "@symbios/contracts";
import { kindOf } from "../render/works.ts";
import { upper } from "./ui.ts";

/** What the page calls the things of the island. */

/** Items whose slug alone would say too little. */
const NAMES: Readonly<Record<string, string>> = { "tool.rod": "Fishing rod" };

/** "material.stone_axe" is a stone axe, and "seed.apple" is not an apple. */
export function itemLabel(slug: string): string {
  return NAMES[slug] ?? upper(slug.split(".").at(-1)!.replaceAll("_", " ")) + (slug.startsWith("seed.") ? " seed" : "");
}

export const article = (word: string): string => (/^[aeiou]/i.test(word) ? "an" : "a");
/** Things that one cannot count, or not so. */
const UNCOUNTED: Readonly<Record<string, string>> = {
  "food.bread": "bread", "food.fish_soup": "fish soup", "food.mushroom_soup": "mushroom soup", "curio.driftwood": "a piece of driftwood", "curio.sea_glass": "a piece of sea glass",
};
/** "a pine cone", "an apple", "bread" */
export const some = (slug: string): string => UNCOUNTED[slug] ?? `${article(itemLabel(slug))} ${itemLabel(slug).toLowerCase()}`;

export const FLAG = "furniture.flag";
/** "a carving". `on` is the item that bears it. */
export function workLabel(work: Work, on?: string): string {
  const kind = kindOf(work);
  return on === FLAG ? "a flag" : kind ? { words: "a sign", picture: "a picture", shape: "a carving", pages: "a book" }[kind] : "a work";
}
