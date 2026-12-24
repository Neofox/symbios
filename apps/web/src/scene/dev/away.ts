import type { AnimalTrust, ClockRules, CreaturePanel, Entity, EventPage, FindRules, ItemStack, Letter, RestorationRule, WorldEvent } from "@symbios/contracts";
import { ObserverHttpError } from "../../observer.ts";
import { BOTTLE, MAP } from "../render/works.ts";
import { isBeacon, isRestored } from "../restoring.ts";
import { article, count, itemLabel, listed, ordinal, reward, some, workLabel } from "./names.ts";
import { partOfDay } from "./readings.ts";
import { upper } from "./ui.ts";

/**
 * What happened while nobody looked: the world's own record since the last visit in, a few lines out.
 * Every line follows from an event, from what the creature's mind shows, or from what stands on the
 * island now, and never from its character. There is no page in here. The card is away-card.ts.
 */

const MINUTE = 60_000, HOUR = 60 * MINUTE;
/** Whoever was gone for longer than this is told what he missed. */
const LONG = 30 * MINUTE;
/** Whoever has never been here is told of the last day. */
const LATELY = 24 * HOUR;
/** Milliseconds between two notes of the visit, and until the page asks again for what did not come. */
const NOTED = 10_000, AGAIN = 30_000;
/** So often it asks for one absence, before it lets it go. */
const TRIES = 3;
/** Events in one page, so few that checking them holds up no picture, and the milliseconds between two pages. */
const PAGE = 200, PAUSE = 50;
/** Of a longer absence only the last events are read. A day has some 10,000. */
export const MOST_EVENTS = 20_000;
export const MOST_LINES = 6;
/** Characters of a title or a name that fit into a line. */
const MOST_SHOWN = 44;
/** A shorter nap of a body without its mind is a restart, and no news. */
const DOZED = 10 * MINUTE;

// ---- the last visit

/** Where the last visit ended: on this browser's clock, on the island's, and at which event of its log. */
export interface Visit {
  readonly at: number;
  readonly tick: number;
  readonly seq: number;
  /** When that event was written. A world that was started anew has another one under this number, or none. */
  readonly wall: number;
  /** Deep snow lay somewhere. When it melts to a dusting, the log shows that like a fresh dusting. */
  readonly deep: boolean;
}

export function parseVisit(kept: string | null): Visit | undefined {
  try {
    const { at, tick, seq, wall, deep } = JSON.parse(kept ?? "null") ?? {};
    return [at, tick, seq, wall].every((n) => Number.isSafeInteger(n) && n >= 0) && seq > 0 ? { at, tick, seq, wall, deep: deep === true } : undefined;
  } catch {
    return undefined;
  }
}

/**
 * Milliseconds since the visit, if they are worth a word. A clock that was set back says too little, or less
 * than nothing. Then the island's own clock tells how long it was at least.
 */
export function awayFor(visit: Visit | undefined, now: number, tick: number, stepMillis: number): number | undefined {
  const away = visit ? Math.max(now - visit.at, (tick - visit.tick) * stepMillis) : 0;
  return away > LONG ? away : undefined;
}

/** "45 minutes", "14 hours", "3 days": days of the visitor's, not of the island's. */
export function howLong(millis: number): string {
  const [n, unit] = millis < 99.5 * MINUTE ? [millis / MINUTE, "minute"] : millis < 47.5 * HOUR ? [millis / HOUR, "hour"] : [millis / (24 * HOUR), "day"];
  const whole = Math.max(1, Math.round(n));
  return `${whole} ${unit}${whole === 1 ? "" : "s"}`;
}

export interface Since {
  /** In the order of the log, and only what a line can come from. */
  readonly events: readonly WorldEvent[];
  /** The world has another log than at the last visit, and all of this is from the new one. */
  readonly anew: boolean;
  /** From here on it is told: the last visit, the beginning of a new world, or the first event that was read. */
  readonly tick: number;
  /** When the first event that was read was written, if the absence had more of them than are read. */
  readonly cut?: number;
  /** No deep snow lay when it began, as far as the page knows. */
  readonly bare: boolean;
}

type Page = (after: number, limit: number) => Promise<EventPage>;

const TOLD: ReadonlySet<WorldEvent["payload"]["type"]> = new Set([
  "letter_posted", "letters_read", "animal_deed", "work_changed", "entity_created", "entity_removed", "fished", "doze_changed", "snow_cover_changed",
  "restoration", "traded", "tool_worn_out", "food_spoiled",
]);
/** What lies where a map leads. */
const TREASURES: ReadonlySet<string> = new Set(["curio.treasure_box", "curio.sea_chest"]);
/** What a hen's egg looks like where she laid it. */
const EGG = "curio.egg";
/** A pack changes all day long, and only a treasure in it is news. */
const isTold = ({ payload: p }: WorldEvent): boolean => TOLD.has(p.type) || (p.type === "inventory_changed" && p.delta > 0 && TREASURES.has(p.itemType));

/** Reads what the log has after the visit, page by page with a pause in between. `cursor` is its newest event. */
export async function readSince(visit: Visit, cursor: number, page: Page, pause: () => Promise<void>): Promise<Since> {
  const same = await page(visit.seq - 1, 1).then(({ events: [e] }) => e?.wallUnixMillis === visit.wall, (e: unknown) => {
    // The log is shorter than that.
    if (e instanceof ObserverHttpError && e.status === 409) return false;
    throw e;
  });
  const from = same ? visit.seq : 0, after = Math.max(from, cursor - MOST_EVENTS);
  const events: WorldEvent[] = [];
  let first: WorldEvent | undefined;
  for (let at = after, more = true; more;) {
    const read = await page(at, PAGE);
    first ??= read.events[0];
    events.push(...read.events.filter(isTold));
    ({ cursor: at, hasMore: more } = read);
    if (more) await pause();
  }
  return after > from && first
    ? { events, anew: !same, tick: first.tick, cut: first.wallUnixMillis, bare: false }
    : { events, anew: !same, tick: same ? visit.tick : 0, bare: !same || !visit.deep };
}

/** The first event of the log that is not older than a time, or its newest. */
async function firstSince(wall: number, cursor: number, page: Page): Promise<WorldEvent | undefined> {
  let low = 1, high = cursor, found: WorldEvent | undefined;
  while (low < high) {
    const middle = Math.floor((low + high) / 2), { events: [e] } = await page(middle - 1, 1);
    if (!e) return undefined;
    if (e.wallUnixMillis >= wall) high = middle;
    else low = middle + 1;
  }
  if (cursor > 0) found = (await page(low - 1, 1)).events[0];
  return found;
}

/** What the page knows of the world at the moment. */
export interface Here {
  readonly tick: number;
  /** The number of its newest event, and that event if the page still has it. */
  readonly cursor: number;
  readonly last: WorldEvent | undefined;
  readonly deep: boolean;
}

/** Keeps the last visit of one world in this browser, and tells what came after it once somebody looks in again. */
export class Visits {
  readonly #store: Pick<Storage, "getItem" | "setItem">;
  readonly #key: string;
  readonly #page: Page;
  readonly #stepMillis: number;
  readonly #tell: (visit: Visit, away: number, since: Since, first: boolean) => Promise<void>;
  readonly #pause: () => Promise<void>;
  #busy = false;
  #next = 0;
  #tries = 0;

  constructor(worldId: string, stepMillis: number, on: {
    store: Pick<Storage, "getItem" | "setItem">;
    page: Page;
    /** Shows what there is to tell. Until it is done the visit stays as it was, so a page that is closed before that loses nothing. */
    tell: (visit: Visit, away: number, since: Since, first: boolean) => Promise<void>;
    pause?: () => Promise<void>;
  }) {
    this.#key = `symbios.visit.${worldId}`;
    this.#stepMillis = stepMillis;
    this.#store = on.store;
    this.#page = on.page;
    this.#tell = on.tell;
    this.#pause = on.pause ?? (() => new Promise((resolve) => setTimeout(resolve, PAUSE)));
  }

  /**
   * Call it often while the page is open and seen. A page that was out of sight for long, or slept with its
   * computer, is a new visit too.
   */
  async look(now: number, here: Here): Promise<void> {
    // A clock that was set back must not keep it waiting.
    if (this.#busy || (now < this.#next && now >= this.#next - AGAIN)) return;
    this.#busy = true;
    this.#next = now + NOTED;
    try {
      const kept = parseVisit(this.#store.getItem(this.#key));
      const visit = kept ?? (this.#tries < TRIES ? await this.#dayAgo(now, here.cursor) : undefined);
      const away = this.#tries < TRIES ? awayFor(visit, now, here.tick, this.#stepMillis) : undefined;
      if (visit && away !== undefined) await this.#tell(visit, away, await readSince(visit, here.cursor, this.#page, this.#pause), !kept);
      await this.#note(now, here);
      this.#tries = 0;
    } catch (e) {
      console.warn("What happened since the last visit did not come through.", e);
      this.#tries++;
      this.#next = now + AGAIN;
    } finally {
      this.#busy = false;
    }
  }

  /** For one who was never here: as if he had looked in a day ago, or when the world began. */
  async #dayAgo(now: number, cursor: number): Promise<Visit | undefined> {
    const e = await firstSince(now - LATELY, cursor, this.#page);
    return e && { at: e.wallUnixMillis, tick: e.tick, seq: e.seq, wall: e.wallUnixMillis, deep: true };
  }

  async #note(at: number, { tick, cursor, last, deep }: Here): Promise<void> {
    const e = last?.seq === cursor ? last : cursor > 0 ? (await this.#page(cursor - 1, 1)).events[0] : undefined;
    if (e) this.#store.setItem(this.#key, JSON.stringify({ at, tick, seq: e.seq, wall: e.wallUnixMillis, deep } satisfies Visit));
  }
}

// ---- the lines

/** A piece of a line: the page's words, a title or a name that the creature gave, or how a visitor signs. */
export type Words = string | { readonly own: string } | { readonly signed: string };

/** Where a line leads. */
export type Goal = { readonly to: "song"; readonly id: string } | { readonly to: "letters" } | { readonly to: "story" } | { readonly to: "thing"; readonly id: string };

export interface Line {
  readonly words: readonly Words[];
  readonly goal?: Goal;
}

/** Somebody's text in one line, and short. What turns the direction of the text around it, or shows nothing, is left out. */
export function plain(text: string | undefined, most = MOST_SHOWN): string {
  const all = [...(text ?? "").replace(/[\u200b\u200e\u200f\u202a-\u202e\u2066-\u2069\ufeff]/g, "").replace(/[\s\p{Cc}]+/gu, " ").replace(/(\p{M}{3})\p{M}+/gu, "$1").trim()];
  if (all.length <= most) return all.join("");
  // It ends with a whole word, unless that would take too much of it.
  const cut = all.slice(0, most - 1).join(""), whole = cut.lastIndexOf(" ");
  return `${(whole > cut.length * 0.6 && all[most - 1] !== " " ? cut.slice(0, whole) : cut).replace(/[\s,;:.–-]+$/u, "")}…`;
}

const textOf = (words: readonly Words[]): string => words.map((w) => (typeof w === "string" ? w : "own" in w ? w.own : w.signed)).join("");

/** A sentence. It has one full stop, also after a title that ends with one. */
function line(words: readonly Words[], goal?: Goal): Line {
  return { words: /[.!?…]$/.test(textOf(words)) ? words : [...words, "."], ...(goal ? { goal } : {}) };
}

export interface Facts {
  readonly since: Since;
  readonly now: number;
  readonly creatureId: string;
  readonly panel: CreaturePanel | undefined;
  readonly letters: readonly Letter[];
  /** How many of the creature's letters nobody opened in this browser yet. */
  readonly unopened: number;
  /** How the visitor signs. */
  readonly visitor: string;
  /** What is on the island now. */
  readonly things: ReadonlyMap<string, Entity>;
  readonly finds: FindRules | undefined;
  readonly restorations: readonly RestorationRule[] | undefined;
  readonly clock: Pick<ClockRules, "dayLengthMillis" | "startTimeOfDay" | "stepMillis">;
}

const WHEN: Readonly<Record<string, string>> = { Night: "at night", Dawn: "at dawn", Morning: "in the morning", Midday: "at midday", Afternoon: "in the afternoon", Evening: "in the evening" };

/** "in the morning", and of which day if that is over. */
function when(tick: number, now: number, clock: Facts["clock"]): string {
  const days = (at: number) => (at * clock.stepMillis) / clock.dayLengthMillis + clock.startTimeOfDay;
  const day = Math.floor(days(tick)), part = WHEN[partOfDay(days(tick) % 1)]!;
  return day === Math.floor(days(now)) ? part : `${part} ${part.startsWith("in") ? "of" : "on"} day ${day + 1}`;
}

/** The last value of each key, in the order in which the keys were last seen. */
function lastOf<T>(all: readonly T[], key: (t: T) => string): T[] {
  const out = new Map<string, T>();
  for (const t of all) {
    out.delete(key(t));
    out.set(key(t), t);
  }
  return [...out.values()];
}

/** Kinds of food that one line names. */
const MOST_FOODS = 3;
/** Every kind once with all of it, the most first. */
function summed(stacks: readonly ItemStack[]): ItemStack[] {
  const all = new Map<string, number>();
  for (const { itemType, quantity } of stacks) all.set(itemType, (all.get(itemType) ?? 0) + quantity);
  return [...all].map(([itemType, quantity]) => ({ itemType, quantity })).sort((a, b) => b.quantity - a.quantity || (a.itemType < b.itemType ? -1 : 1));
}

/** What there is to tell, the most important first. */
export function newsLines(f: Facts): Line[] {
  const { since, things, creatureId, now, clock } = f;
  const named = plain(f.panel?.panel?.name), its: Words = named || "the creature", Its: Words = named || "The creature";
  const heard = <T extends WorldEvent["payload"]["type"]>(type: T) => since.events.flatMap((e) => (e.payload.type === type ? [{ ...e, payload: e.payload as Extract<WorldEvent["payload"], { type: T }> }] : []));
  const own = (text: string): Words => ({ own: text });
  /** A thing that is gone has no place. */
  const at = (id: string): Goal | undefined => (things.has(id) ? { to: "thing", id } : undefined);
  const lines: Line[] = [];
  const tell = (words: readonly Words[], goal?: Goal) => lines.push(line(words, goal));

  if (since.anew) tell(["The island was started anew"]);

  // ---- letters from it
  const posted = heard("letter_posted").filter((e) => e.payload.letter.from === "creature");
  const waiting = Math.min(posted.length, f.unopened);
  if (waiting) tell(waiting === 1 ? ["A letter from ", its, " is waiting"] : [`${waiting} letters from `, its, " are waiting"], { to: "letters" });

  // ---- an old thing that is whole again
  const stages = heard("restoration").filter((e) => e.payload.done), rebuilt = lastOf(stages, (e) => e.payload.entityId);
  const oldOf = (e: (typeof stages)[number]) => `old ${(plain(things.get(e.payload.entityId)?.label) || itemLabel(e.payload.assetId).toLowerCase()).replace(/^old /, "")}`;
  for (const e of rebuilt) if (isRestored(e.payload)) tell([`The ${oldOf(e)} ${isBeacon(e.payload, f.restorations) ? "shines" : "stands"} again`], at(e.payload.entityId));

  // One line for the boat, even over several visits. If it has sailed, leave out the link.
  const deliveries = heard("traded").filter((e) => e.payload.creatureId === creatureId);
  const delivery = (deliveries.findLast((e) => e.payload.done) ?? deliveries.at(-1))?.payload;
  if (delivery) {
    tell([Its, delivery.done ? ` got ${reward(delivery.trade.gives)} in trade from the boat` : " brought part of the order to the boat"], at(delivery.entityId));
  } else {
    const visit = since.events.findLast(({ payload: p }) =>
      (p.type === "entity_created" && p.assetId === f.finds?.trade?.assetId) || (p.type === "entity_removed" && p.reason === "sailed_away"))?.payload;
    if (visit?.type === "entity_created") tell(["A little boat landed on the beach"], at(visit.entityId));
    if (visit?.type === "entity_removed") tell(["The little boat sailed away"]);
  }

  // ---- an animal that came, got a name, or grew closer
  const deeds = heard("animal_deed");
  const kindOf = (id: string) => {
    const species = things.get(id)?.animal?.species;
    return species ? itemLabel(species).toLowerCase() : "animal";
  };
  const callOf = (id: string, first = false): Words => {
    const name = plain(things.get(id)?.animal?.name ?? deeds.findLast((e) => e.payload.animalId === id && e.payload.deed === "named")?.payload.name);
    return name ? own(name) : `${first ? "The" : "the"} ${kindOf(id)}`;
  };
  for (const { tick, payload: { animalId: id } } of lastOf(deeds.filter((e) => e.payload.deed === "came_ashore"), (e) => e.payload.animalId)) {
    const kind = things.get(id)?.animal?.species;
    tell([`${kind ? upper(some(kind)) : "An animal"} came ashore ${when(tick, now, clock)}`], at(id));
  }
  for (const { payload: { animalId: id, name } } of lastOf(deeds.filter((e) => e.payload.deed === "named"), (e) => e.payload.animalId)) {
    const given = plain(name);
    if (given) tell([Its, ` gave the ${kindOf(id)} a name: `, own(given)], at(id));
  }
  const CLOSER: Record<AnimalTrust, readonly Words[] | undefined> = { strange: undefined, used_to_it: [" has got used to ", its], friend: [" is a friend of ", its, " now"] };
  for (const { payload: { animalId: id, trust } } of lastOf(deeds.filter((e) => e.payload.deed === "grew_closer"), (e) => e.payload.animalId)) {
    // It can have lost that again since.
    const words = trust && (things.get(id)?.animal?.trust ?? trust) === trust ? CLOSER[trust] : undefined;
    if (words) tell([callOf(id, true), ...words], at(id));
  }

  // ---- what it finished, what it dug up, and what it made
  for (const e of rebuilt) {
    if (isRestored(e.payload)) continue;
    const n = stages.filter((s) => s.payload.entityId === e.payload.entityId).length;
    tell([e.actorId === creatureId ? Its : "Somebody", ` finished ${n === 1 ? `the ${ordinal(e.payload.restoration.stage)} stage` : `${n} stages`} of the ${oldOf(e)}`], at(e.payload.entityId));
  }
  const finished = (f.panel?.panel?.pastProjects ?? []).filter((p) => p.finished && p.tick > since.tick);
  const project = plain(finished[0]?.title);
  if (project) tell(finished.length === 1 ? [Its, " finished ", own(project)] : [Its, ` finished ${finished.length} projects, the last `, own(project)], { to: "story" });

  // What it takes out of a chest again, or had set up itself, is not dug up.
  const placed = new Set(heard("entity_created").filter((e) => e.actorId === creatureId).map((e) => e.payload.entityId));
  const picked = new Set(heard("entity_removed").filter((e) => e.payload.reason === "picked_up" && !placed.has(e.payload.entityId)).map((e) => e.correlationId));
  const dug = heard("inventory_changed").filter((e) => e.payload.entityId === creatureId && e.correlationId !== undefined && picked.has(e.correlationId)), treasure = dug.at(-1)?.payload.itemType;
  if (treasure) tell([Its, dug.length === 1 ? ` dug up ${some(treasure)}` : ` dug up ${dug.length} treasures, the last ${some(treasure)}`]);

  const played = heard("action_status_changed").filter(e => e.actorId === creatureId && e.payload.kind === "play" && e.payload.status === "completed");
  const latest = played.at(-1);
  if (latest) tell([Its, played.length === 1 ? " played a tune" : ` played ${played.length} tunes`], { to: "song", id: latest.payload.commandId });

  const works = lastOf(heard("work_changed").filter((e) => e.actorId === creatureId), (e) => e.payload.entityId);
  const last = works.at(-1)?.payload;
  if (last) {
    const title = plain(last.work.title), on = things.get(last.entityId)?.placedItemType, what = workLabel(last.work, on), goal = at(last.entityId);
    if (works.length > 1) tell([`${works.length} new works, the last ${what}`, ...(title ? [" called ", own(title)] : [])], goal);
    else tell([Its, ` ${last.work.picture ? "painted" : last.work.pages ? "wrote in" : last.work.shape ? "carved" : "wrote"} ${last.work.shape ? "a stone" : what}`, ...(title ? [": ", own(title)] : [])], goal);
  }

  // ---- its answer to a letter
  const read = heard("letters_read").flatMap((e) => e.payload.letterIds).flatMap((id) => f.letters.find((l) => l.id === id) ?? []);
  const yours = read.filter((l) => !l.name || l.name === f.visitor).length, by = plain(read[0]?.name);
  if (read.length) {
    tell([Its, " read ", ...(yours === read.length ? [read.length === 1 ? "your letter" : `${read.length} letters of yours`] : read.length === 1 ? ["a letter from ", by ? { signed: by } : "somebody"] : [`${read.length} letters`])], { to: "letters" });
  }

  // ---- its mind was away
  const dozing = things.get(creatureId)?.creature?.dozingSince;
  const lasted = (from: number, to: number) => Math.max(0, to - Math.max(from, since.tick)) * clock.stepMillis;
  const dozed = heard("doze_changed").reduce((sum, { tick, payload: d }) => sum + (d.dozing ? 0 : lasted(d.since, tick)), 0) + (dozing === undefined ? 0 : lasted(dozing, now));
  if (dozed >= DOZED) tell(dozing === undefined ? [Its, ` dozed for ${howLong(dozed)} while its mind was away`] : [Its, ` is dozing. Its mind has been away for ${howLong(dozed)}`]);

  // ---- what lies about, and what it set up
  const gone = new Set(heard("entity_removed").filter((e) => e.payload.reason === "washed_away").map((e) => e.payload.entityId));
  const made = heard("entity_created"), kinds = new Map(f.finds?.kinds.map((k) => [k.itemType, k]));
  const found = made.filter((e) => e.actorId === undefined && kinds.has(e.payload.assetId) && !gone.has(e.payload.entityId));
  // A map leads somewhere, and a bottle has a letter in it.
  const find = (found.findLast((e) => e.payload.assetId === MAP) ?? found.findLast((e) => e.payload.assetId === BOTTLE) ?? found.findLast((e) => things.has(e.payload.entityId)) ?? found.at(-1))?.payload;
  if (find) {
    const where = found.every((e) => kinds.get(e.payload.assetId)?.byTheSea) ? "washed up on the beach" : "turned up on the island";
    const which = found.length === 1 ? `: ${some(find.assetId)}` : find.assetId === BOTTLE || find.assetId === MAP ? `, ${some(find.assetId)} among them` : `, one of them ${some(find.assetId)}`;
    tell([`${found.length === 1 ? "Something" : `${found.length} things`} ${where}${which}`], at(find.entityId));
  }

  const { project: begun } = f.panel?.panel ?? {}, plan = plain(begun?.title);
  if (begun && plan && begun.since > since.tick) tell([Its, " has begun something new: ", own(plan)], { to: "story" });

  const bears = new Set(works.map((e) => e.payload.entityId));
  const stands = made.filter((e) => e.actorId === creatureId && things.get(e.payload.entityId)?.placedItemType && !bears.has(e.payload.entityId));
  const set = stands.at(-1)?.payload;
  if (set) {
    const what = some(things.get(set.entityId)!.placedItemType!);
    tell([Its, stands.length === 1 ? ` set up ${what}` : ` set up ${stands.length} things, the last ${what}`], at(set.entityId));
  }

  const brought = deeds.findLast((e) => e.payload.deed === "brought" && e.payload.itemType)?.payload;
  if (brought) tell([callOf(brought.animalId, true), " brought ", its, ` ${some(brought.itemType!)}`], at(brought.animalId));

  const fish = heard("fished").filter((e) => e.actorId === creatureId && e.payload.itemType?.startsWith("food.")).length;
  if (fish) tell([Its, fish === 1 ? " caught a fish" : ` caught ${fish} fish`]);

  const worn = lastOf(heard("tool_worn_out").filter((e) => e.payload.creatureId === creatureId), (e) => e.payload.itemType).map((e) => itemLabel(e.payload.itemType).toLowerCase());
  if (worn.length) tell([Its, worn.length < 3 ? `'s ${worn.join(" and ")} wore out` : ` wore out ${worn.length} tools, the last ${article(worn.at(-1)!)} ${worn.at(-1)}`]);

  const lost = summed(heard("food_spoiled").flatMap((e) => e.payload.spoiled));
  if (lost.length) tell([`Some food went off: ${lost.length > MOST_FOODS ? `${lost.slice(0, MOST_FOODS).map((s) => count(s.itemType, s.quantity)).join(", ")} and more` : listed(lost)}`]);

  const snow = snowLine(f, heard("snow_cover_changed"));
  if (snow) tell([snow]);

  const laid = made.filter((e) => e.actorId === undefined && e.payload.assetId === EGG), egg = laid.findLast((e) => things.has(e.payload.entityId));
  if (laid.length) tell([`The hens laid ${laid.length === 1 ? "an egg" : count(EGG, laid.length)}`], egg && at(egg.payload.entityId));

  return lines.slice(0, MOST_LINES);
}

/** The record has no snowfall in it, but where snow came to lie and when it was gone. */
function snowLine({ since, now, clock }: Facts, changes: readonly (Pick<WorldEvent, "tick"> & { readonly payload: Extract<WorldEvent["payload"], { type: "snow_cover_changed" }> })[]): string | undefined {
  const levels = new Map<string, number>(), white = new Set<string>();
  let falls = 0, first = 0, from = 0, ticks = 0;
  for (const { tick, payload } of changes) {
    const lay = white.size > 0;
    let fell = false;
    for (const { x, z, level } of payload.patches) {
      const key = `${x} ${z}`, before = levels.get(key) ?? (since.bare ? 0 : undefined);
      // Where nobody knows what lay before, only deep snow is sure to be new.
      fell ||= before === undefined ? level === 2 : level > before;
      levels.set(key, level);
      if (level > 0) white.add(key);
      else white.delete(key);
    }
    if (fell && !lay && !falls++) first = tick;
    if (!lay && white.size) from = tick;
    else if (lay && !white.size) ticks += tick - from;
  }
  if (!falls) return undefined;
  const fell = falls === 1 ? `Snow fell ${when(first, now, clock)}` : `Snow fell ${falls === 2 ? "twice" : `${falls} times`}`;
  return white.size ? `${fell} and still lies` : since.bare ? `${fell} and lay for ${howLong(ticks * clock.stepMillis)}${falls === 1 ? "" : " in all"}` : fell;
}
