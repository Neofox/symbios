import { parse, type CreaturePanel, type Entity, type EventPage, type FindRules, type Letter, type RestorationRule, type WorldEvent } from "@symbios/contracts";
import { CreaturePanelFixtures } from "@symbios/contracts/fixtures";
import { expect, it, vi } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { ObserverHttpError } from "../../observer.ts";
import { awayFor, type Facts, howLong, type Line, MOST_EVENTS, MOST_LINES, newsLines, parseVisit, plain, readSince, type Since, type Visit, Visits } from "./away.ts";

const PIP = "ent_000001", DOG = "ent_000200", SIGN = "ent_000300", BOTTLE = "ent_find000001";
const clock = { dayLengthMillis: 43_200_000, startTimeOfDay: 0.25, stepMillis: 100 };
const finds = islandManifest.finds as unknown as FindRules, restorations = islandManifest.restorations as RestorationRule[];
/** Ticks: an hour of the island, which is half of a real one, and the last visit, on day 2 at 06:00. */
const HOUR = 18_000, SEEN = 432_000, NOW = SEEN + 10 * HOUR;

let seq = 0;
type Payload = WorldEvent["payload"];
const event = (hour: number, payload: Payload, actorId?: string): WorldEvent => ({
  seq: ++seq, worldId: "wld_island", tick: SEEN + hour * HOUR, simMillis: (SEEN + hour * HOUR) * 100, wallUnixMillis: 1_798_000_000_000 + seq, subjectIds: [], payload, ...(actorId ? { actorId } : {}),
}) as WorldEvent;
const thing = (id: string, item: string, more: object = {}) => ({ id, kind: "furniture", assetId: item, placedItemType: item, transform: { position: { x: 1, y: 2, z: 3 }, yaw: 0 }, ...more }) as unknown as Entity;
const dog = (more: object = {}) => ({ id: DOG, kind: "animal", assetId: "animal.dog", transform: { position: { x: 1, y: 2, z: 3 }, yaw: 0 }, animal: { species: "animal.dog", mode: "sit", ...more } }) as unknown as Entity;
const panelWith = (more: object = {}, name: string | undefined = "Pip"): CreaturePanel => {
  const { name: _, project: __, ...panel } = CreaturePanelFixtures.thinking!.panel!;
  return { ...CreaturePanelFixtures.thinking!, panel: { ...panel, ...(name ? { name } : {}), pastProjects: [], ...more } } as CreaturePanel;
};
const facts = (events: WorldEvent[], more: Omit<Partial<Facts>, "since"> & { since?: Partial<Since>; stands?: Entity[] } = {}): Facts => {
  const { since, stands = [], ...rest } = more;
  return {
    now: NOW, creatureId: PIP, panel: panelWith(), letters: [], unopened: 9, visitor: "", finds, restorations, clock, things: new Map(stands.map((e) => [e.id, e])), ...rest,
    since: { events, anew: false, tick: SEEN, bare: true, ...since },
  };
};
const say = ({ words }: Line) => words.map((w) => (typeof w === "string" ? w : "own" in w ? w.own : w.signed)).join("");
const told = (f: Facts) => newsLines(f).map(say);

const letter = (id: number, from: Letter["from"], more: Partial<Letter> = {}): Letter => ({ id, from, words: "Hello.", writtenTick: SEEN + id, ...more });
const posted = (l: Letter) => event(1, { type: "letter_posted", letter: l } as Payload, l.from === "creature" ? PIP : undefined);
const made = (entityId: string, work: object) => event(2, { type: "work_changed", entityId, work } as Payload, PIP);
const deed = (hour: number, more: object) => event(hour, { type: "animal_deed", animalId: DOG, ...more } as Payload);
const created = (entityId: string, assetId: string, actorId?: string) => event(3, { type: "entity_created", entityId, kind: "prop", assetId, transform: { position: { x: 0, y: 0, z: 0 }, yaw: 0 } } as Payload, actorId);
const snow = (hour: number, ...levels: number[]) => event(hour, { type: "snow_cover_changed", patches: levels.map((level, i) => ({ x: i * 4, z: 0, level })) } as Payload);
const doze = (hour: number, dozing: boolean, since = hour) => event(hour, { type: "doze_changed", creatureId: PIP, dozing, since: SEEN + since * HOUR } as Payload);

// ---- what is told

it("tells nothing when nothing happened, or only what it did all day", () => {
  expect(told(facts([]))).toEqual([]);
  expect(told(facts([
    event(1, { type: "action_status_changed", commandId: "cmd_1", kind: "eat", status: "completed", issuer: "mind" } as Payload, PIP),
    event(1, { type: "letters_read", creatureId: PIP, letterIds: [7] } as Payload, PIP), // a letter that the world no longer keeps
    posted(letter(3, "visitor")), deed(2, { deed: "barked" }), doze(1, true), doze(1.1, false, 1),
  ]))).toEqual([]);
});

it("counts only finished tunes, and leads to the latest performance", () => {
  const played = (commandId: string, status: "completed" | "running", actor = PIP) =>
    event(1, { type: "action_status_changed", commandId, kind: "play", status, issuer: "mind" } as Payload, actor);
  const lines = newsLines(facts([played("cmd_a", "completed"), played("cmd_b", "completed"), played("cmd_c", "running"), played("cmd_d", "completed", DOG)]));
  expect(lines.map(say)).toEqual(["Pip played 2 tunes."]);
  expect(lines[0]?.goal).toEqual({ to: "song", id: "cmd_b" });
});

it("has a line for each kind of news, with the place that it leads to", () => {
  const one = (events: WorldEvent[], more?: Parameters<typeof facts>[1]) => newsLines(facts(events, more)).map((l) => [say(l), l.goal && ("id" in l.goal ? l.goal.id : l.goal.to)]);
  expect(one([posted(letter(4, "creature"))])).toEqual([["A letter from Pip is waiting.", "letters"]]);
  expect(one([posted(letter(4, "creature")), posted(letter(5, "creature"))])).toEqual([["2 letters from Pip are waiting.", "letters"]]);
  expect(one([deed(2, { deed: "came_ashore" })], { stands: [dog()] })).toEqual([["A dog came ashore in the morning.", DOG]]);
  expect(one([deed(4, { deed: "named", creatureId: PIP, name: "Moss" })], { stands: [dog({ name: "Moss" })] })).toEqual([["Pip gave the dog a name: Moss.", DOG]]);
  expect(one([deed(4, { deed: "grew_closer", creatureId: PIP, trust: "used_to_it" })], { stands: [dog({ trust: "used_to_it" })] })).toEqual([["The dog has got used to Pip.", DOG]]);
  expect(one([deed(4, { deed: "grew_closer", creatureId: PIP, trust: "friend" })], { stands: [dog({ name: "Moss", trust: "friend" })] })).toEqual([["Moss is a friend of Pip now.", DOG]]);
  expect(one([deed(5, { deed: "brought", creatureId: PIP, itemType: "curio.shell" })], { stands: [dog({ name: "Moss" })] })).toEqual([["Moss brought Pip a shell.", DOG]]);
  expect(one([], { panel: panelWith({ pastProjects: [{ title: "The Rabbit's Window", tick: SEEN + 5, finished: true }] }) })).toEqual([["Pip finished The Rabbit's Window.", "story"]]);
  expect(one([], { panel: panelWith({ project: { title: "A long table", why: "For guests.", since: SEEN + 5, steps: [] } }) })).toEqual([["Pip has begun something new: A long table.", "story"]]);
  expect(one([made(SIGN, { title: "The Woodpile", words: "Take one." })], { stands: [thing(SIGN, "furniture.sign")] })).toEqual([["Pip wrote a sign: The Woodpile.", SIGN]]);
  expect(one([made(SIGN, { title: "Pine", shape: [["d"]] })], { stands: [thing(SIGN, "furniture.plinth")] })).toEqual([["Pip carved a stone: Pine.", SIGN]]);
  expect(one([made(SIGN, { picture: ["b"] })], { stands: [thing(SIGN, "furniture.flag")] })).toEqual([["Pip painted a flag.", SIGN]]);
  expect(one([made(SIGN, { title: "Days", pages: ["One."] })])).toEqual([["Pip wrote in a book: Days.", undefined]]); // it is gone since
  expect(one([event(3, { type: "letters_read", creatureId: PIP, letterIds: [3] } as Payload, PIP)], { letters: [letter(3, "visitor", { name: "Ada" })], visitor: "Ada" })).toEqual([["Pip read your letter.", "letters"]]);
  expect(one([event(3, { type: "letters_read", creatureId: PIP, letterIds: [3] } as Payload, PIP)], { letters: [letter(3, "visitor", { name: "Ada" })] })).toEqual([["Pip read a letter from Ada.", "letters"]]);
  expect(one([created(BOTTLE, "curio.bottle")], { stands: [thing(BOTTLE, "curio.bottle")] })).toEqual([["Something washed up on the beach: a bottle.", BOTTLE]]);
  expect(one([created(BOTTLE, "curio.feather")])).toEqual([["Something turned up on the island: a feather.", undefined]]);
  expect(one([created(SIGN, "furniture.stool", PIP)], { stands: [thing(SIGN, "furniture.stool")] })).toEqual([["Pip set up a stool.", SIGN]]);
  expect(one([event(1, { type: "fished", bodyId: "wb_lake", cell: { x: 0, y: 0, z: 0 }, itemType: "food.fish" } as Payload, PIP), event(1, { type: "fished", bodyId: "wb_lake", cell: { x: 0, y: 0, z: 0 } } as Payload, PIP)])).toEqual([["Pip caught a fish.", undefined]]);
  expect(one([doze(1, true), doze(4, false, 1)])).toEqual([["Pip dozed for 90 minutes while its mind was away.", undefined]]);
});

const LIGHT = "ent_lighthouse";
const lighthouse = thing(LIGHT, "landmark.lighthouse", { label: "old lighthouse", placedItemType: undefined });
const restored = (hour: number, stage: number, done = true, actorId: string | undefined = PIP) => event(hour, { type: "restoration", entityId: LIGHT, assetId: restorations[0]!.stages[stage]!.assetId, done, restoration: { stage, stages: 4, wants: [] } } as Payload, actorId);
const pickedUp = (hour: number, itemType: string, id = "ent_box", command = `cmd_${id}`) => [
  { ...event(hour, { type: "entity_removed", entityId: id, reason: "picked_up" } as Payload, PIP), correlationId: command },
  { ...event(hour, { type: "inventory_changed", entityId: PIP, itemType, delta: 1, quantityAfter: 1 } as Payload, PIP), correlationId: command },
] as WorldEvent[];
const wornOut = (itemType: string) => event(4, { type: "tool_worn_out", creatureId: PIP, itemType } as Payload, PIP);
const spoiled = (...stacks: [string, number][]) => event(5, { type: "food_spoiled", holderId: PIP, spoiled: stacks.map(([itemType, quantity]) => ({ itemType, quantity })) } as Payload);

it("tells of the lighthouse, a treasure, a tool that wore out, food that went off, and eggs", () => {
  const one = (events: WorldEvent[], more?: Parameters<typeof facts>[1]) => newsLines(facts(events, more)).map((l) => [say(l), l.goal && ("id" in l.goal ? l.goal.id : l.goal.to)]);
  const stands = [lighthouse];
  expect(one([restored(1, 1, false), restored(2, 2)], { stands })).toEqual([["Pip finished the second stage of the old lighthouse.", LIGHT]]);
  expect(one([restored(1, 1), restored(2, 2), restored(3, 3)], { stands })).toEqual([["Pip finished 3 stages of the old lighthouse.", LIGHT]]);
  expect(one([restored(2, 3), restored(3, 4)], { stands })).toEqual([["The old lighthouse shines again.", LIGHT]]);
  expect(one([restored(3, 4)], { stands, restorations: undefined })).toEqual([["The old lighthouse stands again.", LIGHT]]);
  expect(one([restored(1, 1, false)], { stands })).toEqual([]);
  expect(one(pickedUp(1, "curio.treasure_box"))).toEqual([["Pip dug up a treasure box.", undefined]]);
  expect(one([...pickedUp(1, "curio.treasure_box"), ...pickedUp(2, "curio.sea_chest", "ent_chest")])).toEqual([["Pip dug up 2 treasures, the last a sea chest.", undefined]]);
  expect(one([wornOut("tool.knife")])).toEqual([["Pip's knife wore out.", undefined]]);
  expect(one([wornOut("tool.knife"), wornOut("tool.axe")])).toEqual([["Pip's knife and axe wore out.", undefined]]);
  expect(one([wornOut("tool.knife"), wornOut("tool.rod"), wornOut("tool.axe")])).toEqual([["Pip wore out 3 tools, the last an axe.", undefined]]);
  expect(one([spoiled(["food.fish", 1]), spoiled(["food.fish", 1])])).toEqual([["Some food went off: 2 fish.", undefined]]);
  expect(one([spoiled(["food.fish", 2], ["food.egg", 1])])).toEqual([["Some food went off: 2 fish and 1 egg.", undefined]]);
  expect(one([spoiled(["food.berry", 9], ["food.fish", 2], ["food.egg", 1], ["food.bread", 3])])).toEqual([["Some food went off: 9 berries, 3 bread, 2 fish and more.", undefined]]);
  expect(one([created("ent_egg1", "curio.egg"), created("ent_egg2", "curio.egg")], { stands: [thing("ent_egg1", "food.egg")] })).toEqual([["The hens laid 2 eggs.", "ent_egg1"]]);
  expect(one([created("ent_egg1", "curio.egg")])).toEqual([["The hens laid an egg.", undefined]]);
  expect(told(facts([wornOut("tool.knife")], { panel: undefined }))).toEqual(["The creature's knife wore out."]);
  expect(one([created("ent_find1", "curio.bottle"), created("ent_find2", "curio.map")])).toEqual([["2 things washed up on the beach, a map among them.", undefined]]);
});

it("does not take a treasure for dug up that it had set up itself, or took out of a chest", () => {
  const [, inPack] = pickedUp(2, "curio.sea_chest", "ent_mine");
  expect(told(facts([inPack!]))).toEqual([]);
  expect(told(facts([created("ent_mine", "curio.sea_chest", PIP), ...pickedUp(2, "curio.sea_chest", "ent_mine")]))).toEqual([]);
});

it("keeps to six lines, with the light among the first and the eggs only where there is room", () => {
  const all = [posted(letter(4, "creature")), spoiled(["food.fish", 2]), wornOut("tool.knife"), created("ent_egg1", "curio.egg"), restored(3, 4), ...pickedUp(1, "curio.treasure_box"), event(6, { type: "fished", bodyId: "wb_pond", cell: { x: 1, y: 2, z: 3 }, itemType: "food.fish" } as Payload, PIP)];
  const lines = told(facts(all, { stands: [lighthouse] }));
  expect(lines).toEqual(["A letter from Pip is waiting.", "The old lighthouse shines again.", "Pip dug up a treasure box.", "Pip caught a fish.", "Pip's knife wore out.", "Some food went off: 2 fish."]);
  expect(told(facts(all.slice(1), { stands: [lighthouse] })).at(-1)).toBe("The hens laid an egg.");
});

it("counts what happened more than once, and names the last", () => {
  const works = [made("ent_1", { title: "Gate", words: "Come in." }), made("ent_2", { picture: ["b"] }), made("ent_1", { title: "Gate", words: "Go away." }), made("ent_3", { title: "Pine in Still Water", shape: [["d"]] })];
  expect(told(facts(works))).toEqual(["3 new works, the last a carving called Pine in Still Water."]);
  expect(told(facts([], { panel: panelWith({ pastProjects: [{ title: "New", tick: NOW - 1, finished: true }, { title: "Dropped", tick: NOW - 2, finished: false }, { title: "Old", tick: SEEN + 1, finished: true }, { title: "Before", tick: SEEN, finished: true }] }) }))).toEqual(["Pip finished 2 projects, the last New."]);
  const shore = [created("ent_find1", "curio.shell"), created("ent_find2", "curio.bottle"), created("ent_find3", "curio.shell")];
  expect(told(facts(shore))).toEqual(["3 things washed up on the beach, a bottle among them."]);
  expect(told(facts([...shore, created("ent_find4", "curio.feather")]))).toEqual(["4 things turned up on the island, a bottle among them."]);
  expect(told(facts([shore[0]!, event(9, { type: "entity_removed", entityId: "ent_find1", reason: "washed_away" } as Payload)]))).toEqual([]);
});

it("tells the most important first, and no more than six", () => {
  const lines = newsLines(facts([
    snow(1, 1), snow(2, 0), created(BOTTLE, "curio.bottle"), created("ent_7", "furniture.stool", PIP), made(SIGN, { title: "Pine", shape: [["d"]] }),
    deed(2, { deed: "came_ashore" }), deed(4, { deed: "named", creatureId: PIP, name: "Moss" }), deed(5, { deed: "grew_closer", creatureId: PIP, trust: "friend" }), posted(letter(4, "creature")),
  ], { stands: [dog({ name: "Moss", trust: "friend" }), thing("ent_7", "furniture.stool")], panel: panelWith({ pastProjects: [{ title: "A roof", tick: NOW, finished: true }] }) }));
  expect(lines).toHaveLength(MOST_LINES);
  expect(lines.map(say)).toEqual([
    "A letter from Pip is waiting.", "A dog came ashore in the morning.", "Pip gave the dog a name: Moss.", "Moss is a friend of Pip now.", "Pip finished A roof.", "Pip carved a stone: Pine.",
  ]);
});

it("does not call a letter waiting that was opened here, nor trust that is lost again", () => {
  expect(told(facts([posted(letter(4, "creature"))], { unopened: 0 }))).toEqual([]);
  expect(told(facts([deed(4, { deed: "grew_closer", creatureId: PIP, trust: "friend" })], { stands: [dog({ trust: "used_to_it" })] }))).toEqual([]);
});

it("says which day it was once that day is over, and has a word for a creature without a name", () => {
  expect(told(facts([deed(20, { deed: "came_ashore" })], { now: SEEN + 50 * HOUR, stands: [dog()], panel: undefined }))).toEqual(["A dog came ashore at night on day 3."]);
  expect(told(facts([deed(26, { deed: "came_ashore" })], { now: SEEN + 50 * HOUR, stands: [dog()] }))).toEqual(["A dog came ashore in the morning of day 3."]);
  expect(told(facts([made(SIGN, { words: "Hm." })], { panel: undefined }))).toEqual(["The creature wrote a sign."]);
  expect(told(facts([posted(letter(4, "creature"))], { panel: undefined }))).toEqual(["A letter from the creature is waiting."]);
});

it("reads from the cover of the ground that it snowed, and takes no thaw for a snowfall", () => {
  expect(told(facts([snow(1, 1, 1), snow(2, 1, 0), snow(5, 0, 0)]))).toEqual(["Snow fell in the morning and lay for 2 hours."]);
  expect(told(facts([snow(1, 1, 1), snow(2, 2, 1)]))).toEqual(["Snow fell in the morning and still lies."]);
  expect(told(facts([snow(1, 1), snow(3, 0), snow(5, 1), snow(7, 0)]))).toEqual(["Snow fell twice and lay for 2 hours in all."]);
  // Snow that lay before melts from deep to a dusting, and then away.
  expect(told(facts([snow(1, 1), snow(2, 0)], { since: { bare: false } }))).toEqual([]);
  expect(told(facts([snow(2, 0)]))).toEqual([]);
  expect(told(facts([snow(1, 1), snow(2, 0), snow(3, 1), snow(4, 0)], { since: { bare: false } }))).toEqual(["Snow fell in the morning."]);
});

it("tells of a mind that is still away, from the visit on", () => {
  const body = { id: PIP, creature: { dozingSince: SEEN - 5 * HOUR } } as unknown as Entity;
  expect(told(facts([], { stands: [body] }))).toEqual(["Pip is dozing. Its mind has been away for 5 hours."]);
});

it("makes strange text short and harmless, and leaves it apart from its own words", () => {
  expect(plain(" two\n\nlines\t\u0000\u202egnp.exe\u202c ")).toBe("two lines gnp.exe");
  expect(plain("\u200b \ufeff")).toBe("");
  expect([...plain("🦊".repeat(80))]).toHaveLength(44);
  expect(plain(`e${"\u0301".repeat(50)}`)).toHaveLength(4);
  expect(plain("A very long wall of round stones, all the way from the pond")).toBe("A very long wall of round stones, all the…");
  expect(plain("A wall of round stones, all the way from here, and back")).toBe("A wall of round stones, all the way from…");
  const title = `<img src=x onerror=alert(1)> ${"very long ".repeat(5)}`;
  const [l] = newsLines(facts([made(SIGN, { title, words: "x" })]));
  expect(l!.words).toEqual(["Pip", " wrote a sign", ": ", { own: "<img src=x onerror=alert(1)> very long very…" }]);
  // One full stop, whatever the title ends with, and a title of nothing is none.
  expect(told(facts([made(SIGN, { title: "Where am I?", words: "x" })]))).toEqual(["Pip wrote a sign: Where am I?"]);
  expect(told(facts([made(SIGN, { title: "\u200b", words: "x" })]))).toEqual(["Pip wrote a sign."]);
});

// ---- the last visit and the log

const log = (count: number, birth: number, kind = "letter_posted"): WorldEvent[] => Array.from({ length: count }, (_, i) => ({
  seq: i + 1, worldId: "wld_island", tick: i * 10, simMillis: i * 1000, wallUnixMillis: birth + i * 1000, subjectIds: [], payload: { type: kind, letter: letter(i + 1, "creature") } as Payload,
}) as WorldEvent);
const pages = (events: WorldEvent[]) => vi.fn(async (after: number, limit: number): Promise<EventPage> => {
  if (after > events.length) throw new ObserverHttpError(409, undefined);
  const some = events.slice(after, after + limit);
  return { worldId: "wld_island", events: some, cursor: some.at(-1)?.seq ?? after, hasMore: after + limit < events.length } as EventPage;
});
const visitAt = (e: WorldEvent, at = 0): Visit => ({ at, tick: e.tick, seq: e.seq, wall: e.wallUnixMillis, deep: false });
const soon = async () => {};

it("reads every event after the visit once, page by page, and keeps only what it can tell of", async () => {
  const all = log(1000, 5_000);
  all[700] = { ...all[700]!, payload: { type: "action_status_changed", commandId: "cmd_1", kind: "eat", status: "completed", issuer: "mind" } as Payload };
  const page = pages(all);
  const since = await readSince(visitAt(all[499]!), 1000, page, soon);
  expect(since).toMatchObject({ anew: false, tick: 4_990, bare: true });
  expect(since.cut).toBeUndefined();
  expect(since.events.map((e) => e.seq)).toEqual(all.slice(500).filter((e) => e.seq !== 701).map((e) => e.seq));
  for (const [, limit] of page.mock.calls) expect(limit).toBeLessThanOrEqual(500); // what the runtime gives at most
});

it("begins at the first event of a world that was started anew, whether its log is shorter or longer by now", async () => {
  const old = visitAt(log(600, 5_000).at(-1)!);
  for (const count of [40, 900]) {
    const since = await readSince({ ...old, deep: true }, count, pages(log(count, 9_000_000)), soon);
    expect(since).toMatchObject({ anew: true, tick: 0, bare: true });
    expect(since.events).toHaveLength(count);
    expect(told(facts([], { since }))[0]).toBe("The island was started anew.");
  }
});

it("reads only the end of a very long absence, and says so", async () => {
  const all = log(MOST_EVENTS + 500, 5_000);
  const since = await readSince(visitAt(all[9]!), all.length, pages(all), soon);
  expect(since.events).toHaveLength(MOST_EVENTS);
  expect(since).toMatchObject({ anew: false, cut: all[500]!.wallUnixMillis, tick: all[500]!.tick, bare: false });
});

it("counts from half an hour on, and by the island's clock when the browser's was set back", () => {
  const visit: Visit = { at: 10_000_000, tick: 1000, seq: 5, wall: 1, deep: false };
  expect(awayFor(undefined, 1e12, 1000, 100)).toBeUndefined();
  expect(awayFor(visit, visit.at + 30 * 60_000, 1000, 100)).toBeUndefined();
  expect(awayFor(visit, visit.at + 31 * 60_000, 1000, 100)).toBe(31 * 60_000);
  expect(awayFor(visit, visit.at - 60_000, 1100, 100)).toBeUndefined();
  expect(awayFor(visit, visit.at - 60_000, 1000 + 2 * 36_000, 100)).toBe(2 * 3_600_000);
  // A world that was started anew counts from nothing again.
  expect(awayFor(visit, visit.at - 60_000, 20, 100)).toBeUndefined();
  expect([31, 99, 100, 14 * 60, 47 * 60, 48 * 60, 6 * 1440].map((m) => howLong(m * 60_000))).toEqual(["31 minutes", "99 minutes", "2 hours", "14 hours", "47 hours", "2 days", "6 days"]);
});

it("reads back only a visit that it wrote itself", () => {
  const visit: Visit = { at: 1, tick: 2, seq: 3, wall: 4, deep: true };
  expect(parseVisit(JSON.stringify(visit))).toEqual(visit);
  for (const kept of [null, "", "null", "7", "{", "[]", '{"at":1}', '{"at":"1","tick":2,"seq":3,"wall":4}', '{"at":1,"tick":2,"seq":0,"wall":4}', '{"at":1e99,"tick":2,"seq":3,"wall":4}']) expect(parseVisit(kept)).toBeUndefined();
});

function browser(events: () => WorldEvent[]) {
  const kept = new Map<string, string>(), tell = vi.fn(async (_: Visit, _away: number, _since: Since, _first: boolean) => {});
  const store = { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) };
  let asked = 0;
  const page = async (after: number, limit: number) => (asked++, pages(events())(after, limit));
  const open = () => new Visits("wld_island", 100, { store, page, tell, pause: soon });
  const here = () => ({ tick: events().at(-1)!.tick, cursor: events().length, last: events().at(-1), deep: false });
  return { open, here, tell, visit: () => parseVisit(kept.get("symbios.visit.wld_island") ?? null), asked: () => asked };
}
const MIN = 60_000, START = 1_798_000_000_000;

it("tells nothing on the first visit to a new world, nor on a reload, and once after a long absence", async () => {
  const all = log(900, START);
  let shown = 300;
  const b = browser(() => all.slice(0, shown));
  let page = b.open();
  await page.look(START, b.here());
  expect(b.visit()).toEqual({ at: START, tick: 2990, seq: 300, wall: all[299]!.wallUnixMillis, deep: false });
  shown = 310;
  for (let t = 0; t < 40 * MIN; t += 250) await page.look(START + t, b.here());
  page = b.open();
  await page.look(START + 41 * MIN, b.here());
  expect(b.tell).not.toHaveBeenCalled();

  shown = 900;
  page = b.open();
  await page.look(START + 14 * 60 * MIN, b.here());
  expect(b.tell).toHaveBeenCalledOnce();
  const [visit, away, since] = b.tell.mock.calls[0]!;
  expect(visit.seq).toBe(310);
  expect(howLong(away)).toBe("13 hours");
  expect(since.events.map((e) => e.seq)).toEqual(all.slice(310).map((e) => e.seq));
  // The second visit begins where this one ended, and a page that stayed open out of sight counts as one too.
  await page.look(START + 14 * 60 * MIN + MIN, b.here());
  expect(b.tell).toHaveBeenCalledOnce();
  await page.look(START + 20 * 60 * MIN, b.here());
  expect(b.tell).toHaveBeenCalledTimes(2);
  expect(b.tell.mock.calls[1]![2].events).toEqual([]);
});

it("tells one who was never here of the last day, once", async () => {
  // An event every ten minutes for three days.
  const HALF = 10 * MIN, all = log(432, START).map((e, i) => ({ ...e, wallUnixMillis: START + i * HALF, tick: i * 6000 })), now = START + 431 * HALF;
  const b = browser(() => all), page = b.open();
  await page.look(now, b.here());
  expect(b.tell).toHaveBeenCalledOnce();
  const [visit, away, since, first] = b.tell.mock.calls[0]!;
  expect([visit.seq, howLong(away), first]).toEqual([288, "24 hours", true]);
  expect(since.events.map((e) => e.seq)).toEqual(all.slice(288).map((e) => e.seq));
  expect(b.visit()!.seq).toBe(432);
  await b.open().look(now + MIN, b.here());
  expect(b.tell).toHaveBeenCalledOnce();
  // On a world that is younger than that it is told from the beginning.
  const young = browser(() => all.slice(0, 7));
  await young.open().look(START + 6 * HALF, young.here());
  expect(young.tell.mock.calls[0]![0].seq).toBe(1);
});

it("keeps the visit until it was told, asks again a few times, and then lets it go", async () => {
  const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
  const b = browser(() => log(50, START));
  await b.open().look(START, b.here());
  const before = b.visit();
  b.tell.mockRejectedValue(new Error("no answer"));
  const page = b.open(), back = START + 60 * MIN;
  await page.look(back, b.here());
  expect(b.visit()).toEqual(before);
  await page.look(back + 1000, b.here());
  expect(b.tell).toHaveBeenCalledTimes(1);
  await page.look(back + MIN, b.here());
  await page.look(back + 2 * MIN, b.here());
  await page.look(back + 3 * MIN, b.here());
  expect(b.tell).toHaveBeenCalledTimes(3);
  expect(b.visit()!.at).toBe(back + 3 * MIN);
  warn.mockRestore();
});

it("starts a new note when the clock was set back, and does not wait for the old time to come", async () => {
  const b = browser(() => log(50, START)), page = b.open();
  await page.look(START, b.here());
  await page.look(START - 5 * 60 * MIN, b.here());
  expect(b.visit()!.at).toBe(START - 5 * 60 * MIN);
  expect(b.tell).not.toHaveBeenCalled();
});

it("holds what the contract calls an event", () => {
  for (const e of [posted(letter(4, "creature")), snow(1, 1), deed(2, { deed: "came_ashore" }), created(BOTTLE, "curio.bottle"), made(SIGN, { words: "x" }), doze(1, true), restored(1, 4), wornOut("tool.knife"), spoiled(["food.fish", 2])]) expect(() => parse("WorldEvent", e)).not.toThrow();
});

it("keeps one line about the boat, preferring the reward over a delivery or a sailing", () => {
  const id = "ent_boat", rules = finds.trade!, boat = thing(id, rules.assetId, { placedItemType: undefined });
  const land = created(id, rules.assetId), sail = event(7, { type: "entity_removed", entityId: id, reason: "sailed_away" });
  const { words, wants, gives } = rules.orders.find((o) => o.gives[0]!.itemType === "furniture.kite")!;
  const delivery = (done: boolean) => event(5, { type: "traded", entityId: id, creatureId: PIP, trade: { words, wants: done ? [] : wants.slice(1), gives }, done }, PIP);
  const one = (events: WorldEvent[], stands: Entity[] = []) => newsLines(facts(events, { stands })).map((l) => [say(l), l.goal]);
  const here = { to: "thing", id };
  expect(one([land], [boat])).toEqual([["A little boat landed on the beach.", here]]);
  expect(one([land, sail])).toEqual([["The little boat sailed away.", undefined]]);
  expect(one([land, delivery(false)], [boat])).toEqual([["Pip brought part of the order to the boat.", here]]);
  expect(one([land, delivery(false), delivery(true), sail])).toEqual([["Pip got a kite in trade from the boat.", undefined]]);
  expect(one([sail, land], [boat])).toEqual([["A little boat landed on the beach.", here]]);
  expect(one([created(id, "curio.not_a_boat")])).toEqual([]);
});
