import type { Entity, StationJob, WorldEvent } from "@symbios/contracts";
import { EnvironmentFixtures } from "@symbios/contracts/fixtures";
import { expect, it } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { animalWords, describe, pickedBlocks, wearWords, worldBlocks, type HudState } from "./hud.ts";
import { meter, picture } from "./ui.ts";

const needs = { satiety: 0.62, hydration: 0.31, energy: 0.05 };
const creature = {
  id: "ent_000001", kind: "creature", assetId: "creature.prototype", transform: { position: { x: 0, y: 0, z: 0 }, yaw: 0 },
  creature: { species: "creature.prototype", needs, maxSpeedMetersPerSecond: 1.4, carryCapacity: 16, asleep: false },
  activity: { commandId: "cmd_1", kind: "move_to", phase: "approach", progress: 0.3, startedTick: 1 },
  inventory: { capacity: 16, items: [{ itemType: "food.berry", quantity: 4 }, { itemType: "seed.apple", quantity: 1 }] },
} as Entity;
const state = {
  info: { phase: "live" }, streamName: "live", labState: undefined, tick: 3398, timeOfDay: 0.2583, creature, name: "Moss", minding: false,
  season: "Spring, day 1", environment: EnvironmentFixtures["regional-weather"], warnings: [], workshop: { stations: [], objects: [] }, events: [],
} as unknown as HudState;
const html = (s: HudState) => worldBlocks(s).map((b) => b.html).join("\n");

it("tells the hour, the sky, what it does and what it needs in words, without raw numbers", () => {
  const all = html(state);
  for (const words of ["06:11", "Dawn", "Spring, day 1", "Live", "Walking", "Food", "Water", "Very tired"]) expect(all).toContain(words);
  for (const raw of ["3398", "3,398", "move to", "approach"]) expect(all).not.toContain(raw);
  expect(html({ ...state, minding: true })).not.toContain("Walking");
});

it("has a word for each need when it is fine, low below 0.3 and very low below 0.1", () => {
  const said = (level: number) => {
    const at = { ...creature, creature: { ...creature.creature!, needs: { satiety: level, hydration: level, energy: level } } };
    return [...html({ ...state, creature: at }).matchAll(/<li class="(\w+)">.*?<span>([^<]*)<\/span>/g)].map((m) => `${m[1]}: ${m[2]}`);
  };
  expect(said(0.3)).toEqual(["good: Food", "good: Water", "good: Energy"]);
  for (const low of [0.299, 0.1]) expect(said(low)).toEqual(["low: Hungry", "low: Thirsty", "low: Tired"]);
  for (const low of [0.099, 0]) expect(said(low)).toEqual(["bad: Very hungry", "bad: Very thirsty", "bad: Very tired"]);
  // Its mind's card tells what it is doing, not how its body is.
  expect(html({ ...state, minding: true })).toContain("Very tired");
});

it("shows what was clicked, and keeps ids and assets for its details", () => {
  const [facts, raw] = pickedBlocks(creature, state);
  expect(facts!.html).toContain("Moss");
  expect(facts!.html).toContain("Carries 4 berries, 1 apple seed");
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

it("tells what lies in a chest, that a book is blank and a bottle empty, and that it drums", () => {
  const objects = [["furniture.chest", {}], ["furniture.book", { bears: ["pages"] }], ["curio.bottle", { bears: ["words"] }]].map(([item, more]) => ({ itemType: item, assetId: item, kind: "furniture", affordances: ["inspect"], ...(more as object) }));
  const said = (item: string, more: Partial<Entity> = {}) => pickedBlocks({ id: "ent_000071", kind: "furniture", assetId: item, placedItemType: item, construction: { state: "complete" }, ...more } as Entity,
    { ...state, workshop: { stations: [], objects } } as unknown as HudState)[0]!.html;
  expect(said("furniture.chest", { inventory: { capacity: 24, items: [{ itemType: "block.red_tile", quantity: 7 }] } })).toContain("In it: 7 red tiles");
  expect(said("furniture.chest", { inventory: { capacity: 24, items: [] } })).toContain("There is nothing in it");
  expect(said("furniture.book")).toContain("All its pages are blank");
  expect(said("furniture.book", { work: { pages: ["One"] } })).not.toContain("blank");
  expect(said("curio.bottle")).toContain("There is no letter in it");
  const plays = (heldItem: string) => html({ ...state, creature: { ...creature, creature: { ...creature.creature!, heldItem }, activity: { ...creature.activity!, kind: "play", phase: "perform" } } });
  expect(plays("tool.drum")).toContain("Drumming");
  expect(plays("tool.flute")).toContain("Playing a tune");
});

it("tells that it fishes, what came of a cast for a moment, and nothing about the gap between two", () => {
  const casts = { ...creature, activity: { ...creature.activity!, kind: "fish", phase: "perform" } } as Entity;
  const { activity: _, ...still } = casts;
  const fished = (itemType?: string): WorldEvent => ({ seq: 9, worldId: "wld_island", tick: 3390, simMillis: 339_000, wallUnixMillis: 0, actorId: creature.id, subjectIds: [creature.id],
    payload: { type: "fished", bodyId: "wb_pond", cell: { x: 1, y: 2, z: 3 }, ...(itemType ? { itemType } : {}) } });
  const said = (c: Entity, itemType?: string, tick = 3398) => html({ ...state, creature: c, tick, events: [fished(itemType)] }).match(/class="title">([^<]*)/)![1];
  expect(html({ ...state, creature: casts })).toContain("Fishing");
  expect(["food.fish", "material.reed", "material.twig", undefined].map((item) => said(casts, item))).toEqual(["Caught a fish", "Pulled out a reed", "Pulled out a twig", "Nothing bit"]);
  expect(said(still as Entity)).toBe("Nothing bit");
  expect(said(casts, "food.fish", 3440)).toBe("Fishing");
  // After something else it does not come back.
  expect(said(creature, "food.fish")).toBe("Walking");
  const held = { ...casts, creature: { ...casts.creature!, heldItem: "tool.rod" } };
  expect(html({ ...state, creature: held })).toContain("Holding: fishing rod");
  expect(pickedBlocks({ ...casts, inventory: { capacity: 16, items: [{ itemType: "food.grilled_fish", quantity: 2 }] } }, state)[0]!.html).toContain("2 grilled fish");
});

it("tells that it sits at its machine, and that it only rests anywhere else", () => {
  const rests = { ...creature, activity: { ...creature.activity!, kind: "rest", phase: "perform", targetEntityId: "ent_terminal" } } as Entity;
  const thing = (item: string) => ({ id: "ent_terminal", kind: "furniture", assetId: item, placedItemType: item }) as Entity;
  expect(html({ ...state, creature: rests, at: thing("furniture.terminal") })).toContain("Sitting at its machine");
  for (const at of [thing("furniture.stool"), undefined]) expect(html({ ...state, creature: rests, at })).toContain("Resting");
  expect(html({ ...state, at: thing("furniture.terminal") })).toContain("Walking");
});

it("tells whether a campfire burns, and what is in it", () => {
  const station = { itemType: "station.campfire", assetId: "station.campfire", mode: "processing", heatLimit: 1, restrictedAir: false };
  const fire = { id: "ent_000080", kind: "furniture", assetId: "station.campfire", placedItemType: "station.campfire", construction: { state: "complete" } } as Entity;
  const job = (recipeId: string, at: StationJob["state"]): Partial<Entity> => ({ job: { recipeId, loadCommandId: "cmd_fire0001", loadedTick: 1, dueTick: 2, state: at } });
  const words = (more: Partial<Entity> = {}) => pickedBlocks({ ...fire, ...more }, { ...state, workshop: { stations: [station], objects: [] } } as unknown as HudState)[0]!.html;
  expect(words()).toMatch(/Campfire.*Cold/);
  expect(words(job("recipe.fire_log", "running"))).toContain("<p>Burning</p>");
  expect(words(job("recipe.grilled_fish_twig", "running"))).toContain("Burning, with a fish on it");
  expect(words(job("recipe.fire_twig", "ready"))).toContain("Burnt out, charcoal in it");
  expect(words(job("recipe.campfire_soup", "ready"))).toContain("Burnt out, a soup is ready on it");
  const stove = { ...station, itemType: "station.stove", assetId: "station.stove" };
  const said = (more: Partial<Entity> = {}) => pickedBlocks({ ...fire, assetId: "station.stove", placedItemType: "station.stove", ...more }, { ...state, workshop: { stations: [stove], objects: [] } } as unknown as HudState)[0]!.html;
  expect(said()).toContain("<h1>Stove</h1><p>Cold</p>");
  expect(said(job("recipe.stove_log", "running"))).toContain("<p>Burning</p>");
  expect(said(job("recipe.stove_log", "ready"))).toContain("Burnt out, charcoal in it");
});

it("escapes a label that the stream sends", () => {
  expect(pickedBlocks({ ...creature, creature: undefined, label: "<b>x" } as unknown as Entity, state)[0]!.html).not.toContain("<b>");
});

it("lays a block for the smallest share, and the last one only when it is all there", () => {
  const laid = (share: number) => meter("m", share, "").match(/--full:(\d+)/)![1];
  expect([0, 0.001, 0.5, 0.999, 1].map(laid)).toEqual(["0", "1", "5", "9", "10"]);
  expect(picture("moon")).toMatch(/^<svg class="pic" viewBox="0 0 9 9" aria-hidden="true"><path d="M3 0h3v1h-3z/);
});

it("tells of a dog what it does and how it stands with the creature, in plain words", () => {
  const says = (animal: Partial<NonNullable<Entity["animal"]>>, name = "Pip") => animalWords({ species: "animal.dog", mode: "sit", trust: "friend", ...animal }, name);
  expect(says({})).toEqual(["Sitting", "A friend of Pip"]);
  expect(says({ trust: "used_to_it" })).toEqual(["Sitting", "Is used to Pip"]);
  expect(says({ trust: "strange", mode: "watch" }, "The creature")).toEqual(["Watching the creature", "Keeps its distance"]);
  expect(says({}, "The creature").at(-1)).toBe("A friend of the creature");
  expect(says({ mode: "eat", after: { itemType: "food.apple", position: { x: 0, y: 0, z: 0 } } })[0]).toBe("Eating an apple");
  expect(says({ mode: "eat", after: { itemType: "food.bread", position: { x: 0, y: 0, z: 0 } } })[0]).toBe("Eating bread");
  expect(says({ mode: "run", after: { itemType: "material.twig", position: { x: 0, y: 0, z: 0 } } })[0]).toBe("Running after a twig");
  expect(says({ mode: "run", carries: "curio.driftwood" }).slice(0, 2)).toEqual(["Running", "Has a piece of driftwood in its mouth"]);
  // It does not wander like a sheep: it goes somewhere.
  expect(says({ mode: "walk" })[0]).toBe("Walking");
  expect(animalWords({ species: "animal.sheep", mode: "walk" }, "Pip")).toEqual(["Wandering"]);
});

it("calls an animal by its name once it has one, and says what it is", () => {
  const card = (animal: NonNullable<Entity["animal"]>) => pickedBlocks({ id: "ent_stray000001", kind: "animal", assetId: animal.species, transform: creature.transform, animal }, { ...state, name: "Pip" })[0]!.html;
  expect(card({ species: "animal.dog", mode: "sit", trust: "friend", name: "Biscuit" })).toBe("<h1>Biscuit</h1><p>A dog</p><p>Sitting</p><p>A friend of Pip</p>");
  expect(card({ species: "animal.dog", mode: "sit", trust: "strange" })).toContain("<h1>Dog</h1><p>Sitting</p>");
  expect(card({ species: "animal.sheep", mode: "graze", name: "Cloud" })).toBe("<h1>Cloud</h1><p>A sheep</p><p>Grazing</p>");
});

it("tells what the creature does with an animal, and with which", () => {
  const dog = (name?: string) => ({ id: "ent_stray000001", kind: "animal", assetId: "animal.dog", animal: { species: "animal.dog", mode: "sit", ...(name ? { name } : {}) } }) as Entity;
  const said = (how: string, at: Entity | undefined, heldItem?: string) => html({ ...state, at, creature: { ...creature, creature: { ...creature.creature!, ...(heldItem ? { heldItem } : {}) }, activity: { ...creature.activity!, kind: "handle_animal", phase: "perform", how } } as unknown as Entity }).match(/class="title">([^<]*)/)![1];
  expect(["call", "feed", "stroke", "throw", "name"].map((how) => said(how, dog()))).toEqual(["Calling the dog", "Feeding the dog", "Stroking the dog", "Throwing a stick for the dog", "Giving the dog a name"]);
  expect(said("stroke", dog("Biscuit"))).toBe("Stroking Biscuit");
  expect(said("throw", dog("Biscuit"), "curio.pine_cone")).toBe("Throwing a pine cone for Biscuit");
  expect(said("stroke", undefined)).toBe("Busy with an animal");
});

it("tells how much of the old lighthouse stands and what it still wants", () => {
  const stages = islandManifest.restorations[0]!.stages;
  const card = (stage: number, wants = stages[stage]!.wants) => pickedBlocks({ id: "ent_lighthouse", kind: "structure", assetId: stages[stage]!.assetId, label: "old lighthouse", transform: creature.transform, restoration: { stage, stages: 4, wants } } as Entity,
    { ...state, restorations: islandManifest.restorations } as HudState)[0]!.html;
  expect(card(0)).toContain("<h1>Old lighthouse</h1><p>0 of 4 rebuilt</p><p>Still wants 24 cobble and 3 mortar</p>");
  expect(card(1, [{ itemType: "material.mortar", quantity: 1 }])).toContain("<p>1 of 4 rebuilt</p><p>Still wants 1 mortar</p>");
  expect(card(2)).toContain("Still wants 24 planks, 6 ladders and 4 ropes");
  expect(card(4)).toContain("<p>All of it is rebuilt</p><p>Its lamp burns from dusk to dawn</p>");
  expect(card(4)).not.toContain("wants");
  const brings = { ...creature, activity: { ...creature.activity!, kind: "put_in", phase: "perform", targetEntityId: "ent_lighthouse" } } as Entity;
  expect(html({ ...state, creature: brings, at: { id: "ent_lighthouse", label: "old lighthouse", restoration: { stage: 0, stages: 4, wants: [] } } as unknown as Entity })).toContain("Working on the old lighthouse");
  expect(html({ ...state, creature: brings })).toContain("Putting something away");
});

it("tells which of its tools are worn, and warns of the one in its paw", () => {
  const wear = [{ itemType: "tool.axe", used: 20, lasts: 40 }, { itemType: "tool.knife", used: 28, lasts: 30 }, { itemType: "tool.pick", used: 1, lasts: 80 }, { itemType: "tool.spade", used: 56, lasts: 80 }];
  expect(wearWords(wear)).toEqual(["Knife, nearly worn out", "Spade, well worn", "Axe, a little worn"]);
  expect(wearWords(undefined)).toEqual([]);
  const with_ = (heldItem: string) => ({ ...creature, creature: { ...creature.creature!, wear, heldItem } }) as Entity;
  expect(pickedBlocks(with_("tool.axe"), state)[0]!.html).toContain("<p>Knife, nearly worn out</p>");
  expect(html({ ...state, creature: with_("tool.knife") })).toContain("Holding: knife, nearly worn out");
  expect(html({ ...state, creature: with_("tool.axe") })).toMatch(/Holding: axe</);
});

it("tells of a hen what it is doing", () => {
  const says = (mode: string) => animalWords({ species: "animal.hen", mode } as NonNullable<Entity["animal"]>, "Pip");
  expect(["graze", "walk", "watch", "sleep", "flee", "rest"].map((mode) => says(mode).join())).toEqual(["Pecking at the ground", "Strutting about", "Watching Pip", "Asleep", "Running away with a flutter", "Resting"]);
  expect(pickedBlocks({ id: "ent_000121", kind: "animal", assetId: "animal.hen", label: "hen", transform: creature.transform, animal: { species: "animal.hen", mode: "graze" } }, state)[0]!.html).toContain("<h1>Hen</h1><p>Pecking at the ground</p>");
});

it("has words for what is new in the record", () => {
  const said = (payload: object) => describe({ payload } as WorldEvent);
  expect(said({ type: "tool_worn_out", creatureId: creature.id, itemType: "tool.knife" })).toBe("knife wore out");
  expect(said({ type: "food_spoiled", holderId: creature.id, spoiled: [{ itemType: "food.fish", quantity: 2 }, { itemType: "food.berry", quantity: 1 }] })).toBe("went off: 2 fish and 1 berry");
  const restored = (stage: number, done: boolean) => said({ type: "restoration", entityId: "ent_lighthouse", assetId: "x", done, restoration: { stage, stages: 4, wants: [] } });
  expect([restored(1, false), restored(2, true), restored(4, true)]).toEqual(["something was brought, ent_lighthouse", "second stage done, ent_lighthouse", "all rebuilt, ent_lighthouse"]);
});

it("reads the order from the board and updates only what is still missing and what changed hands", () => {
  const { assetId, label, orders } = islandManifest.finds.trade;
  const { words, wants, gives } = orders.find((o) => o.gives[0]!.itemType === "furniture.kite")!;
  const boat: Entity = { id: "ent_boat", kind: "structure", assetId, label, transform: creature.transform, trade: { words, wants, gives } };
  const card = (left = wants, text = words) => pickedBlocks({ ...boat, trade: { words: text, wants: left, gives } }, state)[0]!.html;
  expect(card()).toContain("<h1>Little boat</h1>");
  expect(card()).toContain(words);
  expect(card()).toContain("Still wants 3 cloth and 2 ropes");
  expect(card()).toContain("Gives a kite");
  expect(card(wants.slice(1))).toContain("Still wants 2 ropes");
  expect(card([])).toContain("It has got everything");
  expect(card([])).toContain("Gave a kite");
  expect(card([], "<i>test</i>")).toContain("&lt;i&gt;");
  const brings = { ...creature, activity: { ...creature.activity!, kind: "put_in", phase: "perform", targetEntityId: boat.id } } as Entity;
  expect(html({ ...state, creature: brings, at: boat })).toContain("Trading with the little boat");

  const said = (payload: object) => describe({ payload } as WorldEvent, "Moss");
  expect(said({ type: "entity_created", assetId })).toBe("a little boat landed");
  expect(said({ type: "entity_created", assetId: "curio.shell" })).toBe("entity created");
  expect(said({ type: "traded", done: false, trade: { wants: wants.slice(1), gives } })).toBe("delivery to the boat, still wants 2 ropes");
  expect(said({ type: "traded", done: true, trade: { wants: [], gives } })).toBe("Moss got a kite in trade");
  expect(said({ type: "entity_removed", reason: "sailed_away" })).toBe("the boat sailed away");
});

it("keeps the weather breakdown and precise need values behind one overview control", () => {
  expect(html(state)).not.toContain("<b>62%</b>");
  const expanded = worldBlocks(state, true).map(b => b.html).join("");
  for (const word of ["<b>62%</b>", "Daylight", "Humidity", "Wind"]) expect(expanded).toContain(word);
});

it("gives the pack its own list without repeating the activity on the island card", () => {
  const items = ["material.twig", "food.berry", "tool.rod", "material.thread"].map(itemType => ({ itemType, quantity: 1 }));
  const pack = pickedBlocks({ ...creature, inventory: { capacity: 16, items } }, state)[0]!.html;
  expect(pack).toContain("4 / 16 slots");
  expect(pack).toContain("<dt>Fishing rod</dt><dd>1</dd>");
  expect(pack).not.toContain("Walking");
});

it("shows practical uses, ingredients and light without listing internal action names", () => {
  const rules = islandManifest as unknown as Pick<HudState, "workshop" | "recipes">;
  const view = (asset: string) => pickedBlocks({ id: "ent_000071", kind: "furniture", assetId: asset, placedItemType: asset, construction: { state: "complete" } } as Entity, { ...state, ...rules })[0]!.html;
  expect(view("furniture.table")).toContain("4 planks and 2 twigs");
  expect(view("furniture.lantern")).toContain("3 m");
  expect(view("furniture.bed")).toContain("Sleep or rest");
  expect(view("curio.shell")).toContain("Wind chime");
  expect(view("station.workbench")).toContain("Makes");
  expect(view("station.workbench")).not.toContain("inspect");
});

it("distinguishes a paused recording from a stalled connection", () => {
  const stopped = { ...state, info: { ...state.info, phase: "stale" as const } };
  expect(html(stopped)).toContain("Stale");
  expect(html({ ...stopped, streamName: "day", replayPaused: true })).toContain("Paused");
  expect(html({ ...stopped, streamName: "day", replayPaused: true, info: { ...state.info, phase: "fatal" } })).toContain("Fatal");
});
