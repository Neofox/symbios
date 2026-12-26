import type { ItemStack, Recipe, Work } from "@symbios/contracts";
import { kindOf } from "../render/works.ts";
import { upper } from "./ui.ts";

/** What the page calls the things of the island. */

/** Items whose slug alone would say too little. */
const NAMES: Readonly<Record<string, string>> = { "tool.rod": "Fishing rod", "furniture.ship_clock": "Ship’s clock" };

/** "material.stone_axe" is a stone axe, and "seed.apple" is not an apple. */
export function itemLabel(slug: string): string {
  return NAMES[slug] ?? upper(slug.split(".").at(-1)!.replaceAll("_", " ")) + (slug.startsWith("seed.") ? " seed" : "");
}

export const article = (word: string): string => (/^[aeiou]/i.test(word) ? "an" : "a");
/** What one has a piece of. */
const PIECES: ReadonlySet<string> = new Set(["curio.driftwood", "curio.sea_glass"]);
/** Stuff that one cannot count, by the last word of its name: cut stone, fish soup, red clay. */
const STUFF: ReadonlySet<string> = new Set((
  "bark bread charcoal clay cloth coal cobble compost daub dirt driftwood dye felt fibre flour glass glue granite gravel honey jam juice " +
  "limestone loam mortar mud ore paper peat resin salad salt sand sandstone sap scraps soup stone sulfur tea thatch thread water wheat wool"
).split(" "));
const ODD: Readonly<Record<string, string>> = { knife: "knives", shelf: "shelves" };

const isStuff = (slug: string): boolean => !slug.startsWith("seed.") && STUFF.has(itemLabel(slug).toLowerCase().split(" ").at(-1)!);

function plural(name: string): string {
  const at = name.lastIndexOf(" ") + 1, last = name.slice(at);
  // Three fish, and three starfish.
  if (last.endsWith("fish")) return name;
  return name.slice(0, at) + (ODD[last] ?? (/[^aeiou]y$/.test(last) ? `${last.slice(0, -1)}ies` : `${last}${/(s|x|ch|sh)$/.test(last) ? "es" : "s"}`));
}

/** "a pine cone", "an apple", "bread" */
export function some(slug: string): string {
  const name = itemLabel(slug).toLowerCase();
  return PIECES.has(slug) ? `a piece of ${name}` : isStuff(slug) ? name : `${article(name)} ${name}`;
}

/** "1 egg", "24 planks", "3 mortar", "2 fish" */
export function count(slug: string, n: number): string {
  const name = itemLabel(slug).toLowerCase();
  return `${n} ${n === 1 || isStuff(slug) ? name : plural(name)}`;
}

/** "24 cobble and 3 mortar", "2 fish, 1 egg and 4 berries" */
export function listed(things: readonly ItemStack[]): string {
  const all = things.map((t) => count(t.itemType, t.quantity));
  return all.length < 2 ? all.join("") : `${all.slice(0, -1).join(", ")} and ${all.at(-1)}`;
}

/** The boat may give a single keepsake, a stack of goods, or several stacks. */
export function reward(gives: readonly ItemStack[]): string {
  return gives.length === 1 && gives[0]!.quantity === 1 ? some(gives[0]!.itemType) : listed(gives);
}

const PLACES = ["zeroth", "first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"] as const;
/** "second", and "11th" from there on. */
export const ordinal = (n: number): string => PLACES[n] ?? `${n}th`;

export const FLAG = "furniture.flag";
/** "a carving". `on` is the item that bears it. */
export function workLabel(work: Work, on?: string): string {
  const kind = kindOf(work);
  return on === FLAG ? "a flag" : kind ? { words: "a sign", picture: "a picture", shape: "a carving", pages: "a book" }[kind] : "a work";
}

/** A short list of distinct results, even when different fuels make the same product. */
export function usedFor(recipes: readonly Recipe[], ingredient: string): string | undefined {
  const products = new Set<string>();
  for (const r of recipes) {
    if (!r.inputs.some(i => i.itemType === ingredient)) continue;
    for (const item of r.outputs) if (item.itemType !== ingredient) products.add(itemLabel(item.itemType).toLowerCase());
  }
  if (!products.size) return undefined;
  const examples = [...products].slice(0, 3).join(", ");
  return upper(examples) + (products.size > 3 ? ` +${products.size - 3}` : "");
}
