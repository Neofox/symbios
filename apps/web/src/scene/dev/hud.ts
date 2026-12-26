import type { ActionKind, AnimalBody, AnimalHandling, AnimalMode, AnimalTrust, Entity, Environment, FishedEvent, LabExperiment, LabFrame, ObjectRule, Recipe, Restoration, RestorationEvent, RestorationRule, StationRule, ToolWear, WaterBody, WorkKind, WorkshopRules, WorldEvent } from "@symbios/contracts";
import { stationVariant } from "../render/entities.ts";
import type { MetricsSnapshot } from "../render/metrics.ts";
import { BOTTLE, MAP } from "../render/works.ts";
import type { ConnectionInfo } from "../stream/driver.ts";
import { isBeacon, isRestored } from "../restoring.ts";
import { DRUM } from "../tune.ts";
import { article, count, itemLabel, listed, ordinal, reward, some, usedFor } from "./names.ts";
import { fieldReadings, partOfDay, readings, weatherWords } from "./readings.ts";
import { esc, fieldList, meter, PHONE, picture, put, upper, type Block, type Picture } from "./ui.ts";
import type { Rect } from "./voice.ts";

/**
 * The cards around the scene: the island at a glance, what was clicked, and the bar with the view and
 * the buttons. Everything that is a raw number waits in Tools. The World Lab uses the same cards.
 */

export interface Control {
  label: string;
  picture?: Picture;
  /** Shows only its picture. The label is for a screen reader then. */
  small?: true;
  /** Show only its picture on a phone's narrow bar. */
  phone?: "picture";
  /** The picture while it is not active, if another one tells that better than the button's colour. */
  off?: Picture;
  /** How many new things wait behind it, and what they are. */
  news?(): { count: number; what: string };
  /** Said when the pointer rests on it, with its key. */
  hint?: string | (() => string);
  /** Without it the button is always there. */
  there?(): boolean;
  onClick(): void;
  active?(): boolean;
}

export interface HudState {
  info: ConnectionInfo;
  tick: number;
  timeOfDay: number;
  creature: Entity | undefined;
  /** The thing that it does something with, if there is one. */
  at?: Entity | undefined;
  /** What the creature calls itself, or "The creature". */
  name: string;
  /** Its mind's card is open, and tells what it is doing. */
  minding: boolean;
  events: readonly WorldEvent[];
  metrics(): MetricsSnapshot;
  clip: string | undefined;
  warnings: string[];
  selected: Entity | undefined;
  scenery?: Block[] | undefined;
  workshop: WorkshopRules;
  recipes?: readonly Recipe[];
  restorations?: readonly RestorationRule[] | undefined;
  streamName: string;
  replayPaused?: boolean;
  labState: "running" | "paused" | "stopped" | undefined;
  experiment?: LabExperiment;
  sample?: LabFrame;
  founders?: ReadonlySet<string>;
  plantStock?(id: string): string | undefined;
  plantLabel?(id: string): string | undefined;
  /** The date in words, and in numbers for Tools. */
  season: string | undefined;
  calendar: string | undefined;
  environment: Environment | undefined;
  water: readonly WaterBody[] | undefined;
}

export class Hud {
  readonly root = document.createElement("div");
  readonly #left = document.createElement("div");
  readonly #world = card("world", "The island");
  readonly #overview = document.createElement("div");
  readonly #expand = document.createElement("button");
  readonly #picked = card("picked", "What you clicked");
  readonly #facts = document.createElement("div");
  readonly #tools = card("tools", "Tools");
  readonly #toolRow = document.createElement("div");
  readonly #numbers = document.createElement("div");
  readonly #diagnostics = document.createElement("details");
  readonly #dock = card("dock", "View and buttons");
  readonly #buttons: (() => void)[] = [];

  constructor(parent: HTMLElement, lab: boolean, unpick: () => void) {
    this.root.className = lab ? "hud lab" : "hud";
    this.#left.className = "left";
    if (!lab) {
      this.#expand.type = "button";
      this.#expand.className = "expand";
      this.#expand.title = "Weather and needs";
      this.#expand.setAttribute("aria-label", this.#expand.title);
      this.#expand.setAttribute("aria-expanded", "false");
      this.#expand.innerHTML = picture("grow");
      this.#expand.onclick = () => {
        this.#expand.setAttribute("aria-expanded", String(this.#world.classList.toggle("expanded")));
      };
      this.#world.append(this.#overview, this.#expand);
    }
    const close = document.createElement("button");
    close.type = "button";
    close.className = "close";
    close.title = "Close (Esc)";
    close.setAttribute("aria-label", "Close");
    close.innerHTML = picture("close");
    close.onclick = unpick;
    this.#picked.append(close, this.#facts);
    this.#toolRow.className = "row";
    this.#numbers.className = "numbers";
    this.#tools.append(this.#toolRow);
    if (lab) this.#tools.append(this.#numbers);
    else {
      const summary = document.createElement("summary");
      summary.textContent = "Diagnostics";
      this.#diagnostics.append(summary, this.#numbers);
      this.#tools.append(this.#diagnostics);
    }
    this.#tools.hidden = this.#picked.hidden = true;
    this.#left.append(this.#world, this.#picked, this.#tools, this.#dock);
    this.root.append(this.#left);
    parent.append(this.root);
  }

  set visible(v: boolean) {
    this.root.hidden = !v;
  }

  get visible(): boolean {
    return !this.root.hidden;
  }

  addControl(el: HTMLElement, tools = false): void {
    (tools ? this.#toolRow : this.#dock).append(el);
  }

  addButton(c: Control, tools = false): void {
    const button = document.createElement("button");
    button.type = "button";
    button.innerHTML = `${c.picture ? picture(c.picture) : ""}<span class="${c.small ? "unseen" : "label"}">${esc(c.label)}</span>`;
    const hint = c.hint;
    if (typeof hint === "function") this.#buttons.push(() => {
      const title = hint();
      if (button.title !== title) button.title = title;
    });
    else if (hint) button.title = hint;
    if (c.small) button.classList.add("small");
    if (c.phone) button.classList.add(`phone-${c.phone}`);
    button.onclick = () => {
      c.onClick();
      this.refreshButtons();
    };
    this.addControl(button, tools);
    if (c.there) this.#buttons.push(() => { button.hidden = !c.there!(); });
    if (c.active) this.#buttons.push(() => {
      const on = String(c.active!());
      if (button.getAttribute("aria-pressed") === on) return;
      button.setAttribute("aria-pressed", on);
      if (c.off && c.picture) button.querySelector(".pic")!.outerHTML = picture(on === "true" ? c.picture : c.off);
    });
    if (c.news) {
      const badge = document.createElement("span"), what = document.createElement("span");
      badge.className = "badge";
      what.className = "unseen";
      button.append(badge, what);
      this.#buttons.push(() => {
        const { count, what: words } = c.news!();
        const n = count ? String(count) : "";
        if (badge.textContent === n && badge.hidden === !n) return;
        badge.textContent = n;
        badge.hidden = !n;
        what.textContent = n && ` ${words}`;
      });
    }
    this.refreshButtons();
  }

  refreshButtons(): void {
    for (const refresh of this.#buttons) refresh();
  }

  collapseOverview(): void {
    this.#world.classList.remove("expanded");
    this.#expand.setAttribute("aria-expanded", "false");
  }

  /** Puts a card over the bar, where Tools stands too. */
  addCard(el: HTMLElement): void {
    this.#dock.before(el);
  }

  /** Puts a card right below the island's. */
  addNews(el: HTMLElement): void {
    this.#world.after(el);
  }

  toggleTools(): void {
    this.#tools.hidden = !this.#tools.hidden;
  }

  get toolsOpen(): boolean {
    return !this.#tools.hidden;
  }

  /** A part of Tools that never changes. */
  addNote(el: HTMLElement): void {
    if (this.#diagnostics.parentElement) this.#diagnostics.before(el);
    else this.#tools.append(el);
  }

  /** The part of the page that no card covers. It reads the layout, so ask only when a card or the page changed. */
  free(mind: HTMLElement | undefined, ...more: HTMLElement[]): Rect {
    const gap = 12;
    const all = { left: gap, top: gap, right: innerWidth - gap, bottom: innerHeight - gap };
    if (!this.visible) return all;
    const world = this.#world.getBoundingClientRect();
    const dock = this.#dock.getBoundingClientRect();
    const card = mind && !mind.hidden ? mind.getBoundingClientRect() : undefined;
    // One that is hidden, or has no room beside another one, has no height.
    const boxes = more.map((el) => el.getBoundingClientRect()).filter((r) => r.height > 0);
    return matchMedia(PHONE).matches
      ? { ...all, top: world.bottom + gap, bottom: Math.min((card ?? dock).top, ...boxes.map((r) => r.top)) - gap }
      : { ...all, left: Math.max(world.right, ...boxes.map((r) => r.right)) + gap, right: card ? card.left - gap : all.right };
  }

  /** Tells when a card grew, shrank, opened or closed. */
  onResize(changed: () => void, ...more: HTMLElement[]): void {
    const seen = new ResizeObserver(changed);
    for (const el of [document.body, this.#world, this.#dock, ...more]) seen.observe(el);
  }

  update(s: HudState): void {
    if (s.experiment) put(this.#world, labBlocks(s, s.experiment, this.#world));
    else put(this.#overview, worldBlocks(s, this.#world.classList.contains("expanded")));
    const picked = s.scenery ?? (s.selected && pickedBlocks(s.selected, s));
    this.#picked.hidden = !picked;
    if (picked) {
      if (this.#facts.firstElementChild?.getAttribute("data-key") !== picked[0]?.key) this.#picked.scrollTop = 0;
      put(this.#facts, picked);
    } else if (this.#facts.childElementCount) this.#facts.replaceChildren();
    if (this.toolsOpen && (s.experiment || this.#diagnostics.open)) put(this.#numbers, numberBlocks(s));
  }
}

function card(name: string, label: string): HTMLElement {
  const el = document.createElement("section");
  el.className = `card ${name}`;
  el.setAttribute("aria-label", label);
  return el;
}

/** Whether what is on screen is live, in a word. */
function stateMark(s: HudState): string {
  const paused = s.replayPaused && (s.info.phase === "live" || s.info.phase === "stale");
  const phase = paused ? "paused" : s.info.phase === "live" ? s.labState ?? (s.streamName === "live" ? "live" : "recording") : s.info.phase;
  return `<span class="state ${phase}">${upper(phase)}</span>`;
}

// ---- the island and the creature's body

const ACTS: Record<ActionKind, string> = {
  move_to: "Walking", inspect: "Looking closely", gather: "Gathering", eat: "Eating", drink: "Drinking", rest: "Resting", sleep: "Sleeping",
  plant: "Planting", water: "Watering", craft: "Making something", place: "Putting something down", wait: "Waiting", dig: "Digging",
  build_block: "Building", clear: "Clearing", pick_up: "Picking something up", inscribe: "Making a work", play: "Playing a tune", post_letter: "Posting a letter", fish: "Fishing", break_ice: "Breaking the ice",
  put_in: "Putting something away", take_out: "Taking something out", handle_animal: "Busy with an animal",
};

/** What it does with an animal. */
const HANDLING: Record<AnimalHandling, (who: string, kind: string, thing: string) => string> = {
  call: (who) => `Calling ${who}`, feed: (who) => `Feeding ${who}`, stroke: (who) => `Stroking ${who}`,
  throw: (who, _, thing) => `Throwing ${thing} for ${who}`, name: (_, kind) => `Giving the ${kind} a name`,
};
const kindOf = (animal: AnimalBody) => itemLabel(animal.species).toLowerCase();

/** What an object that bears a work says as long as there is none on it. */
const BARE: Record<WorkKind, string> = {
  words: "Nothing is written on it yet", picture: "Nothing is painted on it yet", shape: "The stone is still rough", pages: "All its pages are blank",
};

/** The same for what comes from the sea with words on it, and once without. */
const EMPTY: Readonly<Record<string, string>> = { [BOTTLE]: "There is no letter in it", [MAP]: "The sea has washed it clean" };

/** Each need, its picture, and what it is called when it is fine, low and very low. */
const NEEDS = [
  ["satiety", "food", "Food", "Hungry", "Very hungry"],
  ["hydration", "water", "Water", "Thirsty", "Very thirsty"],
  ["energy", "energy", "Energy", "Tired", "Very tired"],
] as const;
/** The reserve below which a need is low, and below which it is very low. */
const LOW = 0.3, VERY_LOW = 0.1;

/** Ticks for which the end of a cast is told, in place of the gap before the next one: four seconds. */
const TOLD_TICKS = 40;

/** What a line brought up, in words. */
function catchWords({ itemType }: FishedEvent): string {
  if (!itemType) return "Nothing bit";
  return itemType.startsWith("food.") ? `Caught a ${itemLabel(itemType).toLowerCase()}` : `Pulled out a ${itemLabel(itemType).toLowerCase()}`;
}

function activityWords(c: Entity, { events, tick, at }: Pick<HudState, "events" | "tick" | "at">): string {
  if (c.creature?.dozingSince !== undefined) return "Dozing, its mind is away";
  if (c.creature?.asleep) return "Sleeping";
  if (c.activity?.kind === "handle_animal" && c.activity.how && at?.animal) {
    const kind = kindOf(at.animal), held = c.creature?.heldItem;
    // Whatever is long and made of wood is a stick to a dog.
    return HANDLING[c.activity.how](at.animal.name ?? `the ${kind}`, kind, !held || held === "material.twig" || held === "curio.driftwood" ? "a stick" : some(held));
  }
  if (c.activity?.kind === "put_in" && at?.trade) return "Trading with the little boat";
  // What one puts into an old thing makes it whole again.
  if (c.activity?.kind === "put_in" && at?.restoration) return `Working on the ${at.label ?? "old thing"}`;
  if (c.activity?.kind === "rest" && at?.placedItemType === "furniture.terminal") return "Sitting at its machine";
  if (c.activity?.kind === "play" && !c.activity.tune?.title && c.creature?.heldItem === DRUM) return "Drumming";
  if (c.activity?.tune?.title) return `Playing “${c.activity.tune.title}”`;
  if (!c.activity || c.activity.kind === "fish") {
    const last = events.findLast((e) => e.actorId === c.id && e.payload.type === "fished");
    if (last?.payload.type === "fished" && tick - last.tick >= 0 && tick - last.tick < TOLD_TICKS) return catchWords(last.payload);
  }
  return c.activity ? ACTS[c.activity.kind] : "Standing still";
}

export function worldBlocks(s: HudState, expanded = false): Block[] {
  const hh = Math.floor(s.timeOfDay * 24);
  const mm = Math.floor((s.timeOfDay * 24 - hh) * 60);
  const air = s.environment?.variables.find((v) => v.variable === "air_temperature")?.value;
  const sky = weatherWords(s.environment, s.timeOfDay);
  const blocks: Block[] = [{
    key: "sky",
    html: `<p class="clock"><b>${String(hh).padStart(2, "0")}:${String(mm).padStart(2, "0")}</b>${picture(sky.picture)}${air === undefined ? "" : `<span>${String(Math.round(air)).replace("-", "−")}°</span>`}${stateMark(s)}</p>
<p class="soft season">${esc(s.season ?? (s.streamName === "live" ? "Genesis Island" : upper(s.streamName.replaceAll("-", " "))))}<span class="unseen">${partOfDay(s.timeOfDay)}</span>${sky.text ? ` · ${esc(sky.text)}` : ""}</p>`,
  }];
  if (expanded) {
    const r = readings(s.environment, undefined);
    const rows = ([[r.precipitation, r.rain], ["Wind", r.wind], ["Humidity", r.humidity], ["Daylight", r.light]] as const)
      .flatMap(([label, value]): [string, string][] => value === undefined ? [] : [[label, value]]);
    if (rows.length) blocks.push({ key: "weather", html: fieldList(rows) });
  }
  const c = s.creature;
  const n = c?.creature?.needs;
  if (c && n) {
    const needs = NEEDS.map(([key, pic, fine, low, bad]) => {
      const state = n[key] < VERY_LOW ? "bad" : n[key] < LOW ? "low" : "good";
      const word = { good: fine, low, bad }[state];
      return `<li class="${state}">${picture(pic)}<span>${word}</span>${meter(fine, n[key], `${Math.round(n[key] * 100)}%, ${word}`, state)}${expanded ? `<b>${Math.round(n[key] * 100)}%</b>` : ""}</li>`;
    }).join("");
    const held = c.creature?.heldItem, worn = c.creature?.wear?.find((w) => w.itemType === held);
    const fragile = worn && wearShare(worn) >= NEARLY;
    // With its mind's card open, that one tells what it is doing.
    blocks.push({
      key: "body",
      html: `${s.minding ? "" : `<div class="activity"><b>${esc(s.name)}</b><p class="title">${esc(activityWords(c, s))}</p></div>`}<ul class="needs">${needs}</ul>${held ? `<p class="${fragile ? "warn" : "soft"} held">Holding: ${esc(itemLabel(held).toLowerCase())}${fragile ? ", nearly worn out" : ""}</p>` : ""}`,
    });
  }
  return [...blocks, ...warningBlocks(s)];
}

/** The shares of its uses after which a tool looks used, and after which it will not last much longer. */
const USED = 1 / 3, NEARLY = 0.8;
const wearShare = ({ used, lasts }: ToolWear): number => used / lasts;

/** "Knife, nearly worn out", for each tool that one can see it on, the most worn first. */
export function wearWords(wear: readonly ToolWear[] = []): string[] {
  return wear.filter((w) => wearShare(w) >= USED).sort((a, b) => wearShare(b) - wearShare(a) || (a.itemType < b.itemType ? -1 : 1))
    .map((w) => `${itemLabel(w.itemType)}, ${wearShare(w) >= NEARLY ? "nearly worn out" : wearShare(w) >= 0.6 ? "well worn" : "a little worn"}`);
}

function warningBlocks({ warnings }: HudState): Block[] {
  return warnings.length ? [{ key: "warnings", html: warnings.slice(-2).map((w) => `<p class="warn">${esc(w)}</p>`).join("") }] : [];
}

// ---- what was clicked

/** What cooks on a campfire. Every other recipe of its, and all of a stove's, burn wood down to charcoal. */
const COOKS: Readonly<Record<string, string>> = {
  "recipe.grilled_fish_twig": "a fish", "recipe.grilled_fish_plank": "a fish", "recipe.campfire_soup": "a soup", "recipe.campfire_tea": "a tea",
};

/** What a fire is made in, as it is without one. */
const HEARTHS: Readonly<Record<string, string>> = { "station.campfire": "Cold, only a ring of stones", "station.stove": "Cold" };

function fireWords(cold: string, { job }: Entity): string {
  if (!job) return cold;
  const cooks = COOKS[job.recipeId];
  return job.state === "running" ? `Burning${cooks ? `, with ${cooks} on it` : ""}` : cooks ? `Burnt out, ${cooks} is ready on it` : "Burnt out, charcoal in it";
}

/** What an animal is doing, in words. What it watches is told with it. */
const DOING: Record<AnimalMode, string> = {
  graze: "Grazing", walk: "Wandering", rest: "Resting", sleep: "Asleep", watch: "Watching", flee: "Running away", sit: "Sitting", eat: "Eating", run: "Running",
};
/** A hen does it another way than a sheep. */
const PECKING: Partial<Record<AnimalMode, string>> = { graze: "Pecking at the ground", walk: "Strutting about", flee: "Running away with a flutter" };
/** How an animal that can be won over stands with the creature. */
const TRUST: Record<AnimalTrust, (its: string) => string> = {
  strange: () => "Keeps its distance", used_to_it: (its) => `Is used to ${its}`, friend: (its) => `A friend of ${its}`,
};

/** What there is to say about an animal, line by line. `name` is the creature's, or "The creature". */
export function animalWords(animal: AnimalBody, name: string): string[] {
  const { mode, trust, carries, after } = animal, its = name === "The creature" ? "the creature" : name;
  const does = mode === "watch" ? `${DOING.watch} ${its}`
    : mode === "eat" && after ? `Eating ${some(after.itemType)}`
    : mode === "run" && after ? `Running after ${some(after.itemType)}`
    : mode === "walk" && trust ? "Walking"
    : (animal.species === "animal.hen" && PECKING[mode]) || DOING[mode];
  return [
    ...(animal.name ? [upper(`${article(kindOf(animal))} ${kindOf(animal)}`)] : []),
    does,
    ...(carries ? [`Has ${some(carries)} in its mouth`] : []),
    ...(trust ? [TRUST[trust](its)] : []),
  ];
}

/** What there is to say about an old thing that can be built up again. */
export function restorationWords(r: Restoration): string[] {
  if (isRestored({ restoration: r })) return ["All of it is rebuilt"];
  return [`${r.stage} of ${r.stages} rebuilt`, ...(r.wants.length ? [`Still wants ${listed(r.wants)}`] : [])];
}

export function pickedBlocks(e: Entity, s: Pick<HudState, "workshop" | "recipes" | "restorations" | "name">): Block[] {
  const title = e.creature ? (e.inventory ? `${s.name}’s pack` : s.name)
    : e.animal ? e.animal.name ?? itemLabel(e.animal.species)
    : upper(e.label ?? itemLabel(e.placedItemType ?? e.assetId));
  const facts: string[] = [];
  const raw: [string, string][] = [["Id", e.id], ["Kind", e.kind.replaceAll("_", " ")], ["Asset", e.assetId]];
  // The activity already appears in the overview or the open mind. Inspecting the creature shows its pack.
  const uses: [string, string][] = [];
  if (e.animal) facts.push(...animalWords(e.animal, s.name));
  if (e.placedItemType && e.construction?.state === "complete") {
    const isPlaced = (rule: ObjectRule | StationRule) => rule.itemType === e.placedItemType && rule.assetId === e.assetId;
    const station = s.workshop.stations.find(isPlaced);
    const cold = station && HEARTHS[station.itemType];
    if (cold) facts.push(fireWords(cold, e));
    else if (station?.mode === "processing") facts.push({ idle: "Empty and ready for work", working: "Working", ready: "Done, ready to collect" }[stationVariant(e)]);
    const object = s.workshop.objects.find(isPlaced);
    if (object?.bears && !e.work) facts.push(...object.bears.map((kind) => (EMPTY[e.placedItemType!] ?? BARE[kind])));
    if (object?.climbable) facts.push("Climb between levels");
    if (object?.affordances.includes("rest")) facts.push(object.itemType === "furniture.terminal" ? "Computer access" :
      object.affordances.includes("sleep") ? "Sleep or rest" : "A place to rest");
    if (object?.lightPermille && object.lightRadiusMm) {
      uses.push([cold ? "Light when lit" : "Light radius", `${object.lightRadiusMm / 1000} m`]);
      raw.push(["Work light", `${object.lightPermille}‰`]);
    }
    if (object?.transmissionPermille) uses.push(["Daylight admitted", `${object.transmissionPermille / 10}%`]);
    if (s.recipes) {
      const products = usedFor(s.recipes, e.placedItemType);
      if (products) uses.push(["Used for", products]);
      const recipe = s.recipes.find(r => r.outputs.some(i => i.itemType === e.placedItemType));
      if (station) {
        const makes = new Set(s.recipes.filter(r => r.stationAssetId === e.assetId).flatMap(r => r.outputs.map(i => itemLabel(i.itemType))));
        if (makes.size) {
          const list = [...makes];
          uses.push(["Makes", list.slice(0, 3).join(", ") + (list.length > 3 ? ` +${list.length - 3}` : "")]);
          if (list.length > 3) raw.push(["Also makes", list.slice(3).join(", ")]);
        }
      }
      if (recipe && !e.trade && !e.restoration) {
        uses.push(["Recipe", listed(recipe.inputs)]);
        if (recipe.stationAssetId) raw.push(["Craft at", itemLabel(recipe.stationAssetId)]);
      }
    }
  }
  if (e.trade) {
    const { wants, gives } = e.trade;
    facts.push(wants.length ? `Still wants ${listed(wants)}` : "It has got everything", `${wants.length ? "Gives" : "Gave"} ${reward(gives)}`);
  }
  if (e.restoration) {
    facts.push(...restorationWords(e.restoration));
    if (isBeacon(e, s.restorations)) facts.push("Its lamp burns from dusk to dawn");
  }
  if (e.growth) facts.push(`${upper(e.growth.stage)}, ${Math.round(e.growth.progress * 100)}% of the way to the next stage`);
  if (e.resource) facts.push(`${itemLabel(e.resource.resourceType)}: ${e.resource.quantity} of ${e.resource.maxQuantity}`);
  let inventory = "";
  if (e.inventory && e.inventory.items.length > 3) {
    const { items, capacity } = e.inventory;
    inventory = `<div class="contents"><h2>${items.length} / ${capacity} slots</h2>` +
      fieldList(items.map(i => [itemLabel(i.itemType), String(i.quantity)])) + "</div>";
  } else if (e.inventory) {
    const things = e.inventory.items.map((i) => count(i.itemType, i.quantity)).join(", ");
    facts.push(e.creature ? things ? `Carries ${things}` : "Carries nothing" : things ? `In it: ${things}` : "There is nothing in it");
  }
  facts.push(...wearWords(e.creature?.wear));
  if (!facts.length && !uses.length && !inventory && e.placedItemType && !e.work) {
    const item = s.workshop.items?.find(i => i.itemType === e.placedItemType);
    if (item?.edible) facts.push("Edible");
    else if (e.placedItemType.startsWith("curio.")) facts.push("Collectible");
  }
  const board = e.trade ? `<blockquote class="order" dir="auto">${esc(e.trade.words)}</blockquote>` : "";
  return [
    { key: `facts ${e.id}`, html: `<h1>${esc(title)}</h1>${board}${facts.map((f) => `<p>${esc(f)}</p>`).join("")}${fieldList(uses)}${inventory}` },
    { key: `raw ${e.id}`, html: `<details><summary>Details</summary>${fieldList(raw)}</details>` },
  ];
}

// ---- Tools: the raw numbers

function numberBlocks(s: HudState): Block[] {
  const { info } = s;
  const m = s.metrics();
  const drawing: Block = {
    key: "drawing",
    html: `<h2>Stream and drawing</h2>${fieldList([
      ["Revision", String(info.revision ?? "–")], ["Event", String(info.eventCursor)], ["Resyncs", String(info.resyncCount)],
      ["Frame p50, p95, p99", `${m.intervalP50.toFixed(1)}, ${m.intervalP95.toFixed(1)}, ${m.intervalP99.toFixed(1)} ms`],
      ["CPU p50, p95", `${m.cpuP50.toFixed(2)}, ${m.cpuP95.toFixed(2)} ms`],
      ...(m.gpuP50 === undefined ? [] : [["GPU p50, p95", `${m.gpuP50.toFixed(2)}, ${m.gpuP95!.toFixed(2)} ms`] as [string, string]]),
      ["Draw calls", String(m.calls)], ["Triangles", `${(m.triangles / 1000).toFixed(0)}k`],
      ["Picture", `${m.width} × ${m.height}, ${m.pixelRatio.toFixed(2)}×`],
      ...(m.heapMB === undefined ? [] : [["Memory", `${m.heapMB.toFixed(0)} MB`] as [string, string]]),
    ])}<p class="soft">${esc(info.detail)}</p><p class="soft">${esc(m.renderer)}</p>`,
  };
  if (s.experiment) return [drawing];
  const r = readings(s.environment, s.water);
  const c = s.creature;
  const a = c?.activity;
  const n = c?.creature?.needs;
  const world = ([
    ["Tick", s.tick.toLocaleString("en-US")], ["Date", s.calendar], ["Region", r.region], ["Season so far", r.condition], ["Air", r.temp],
    [r.precipitation, r.rain], ["Cloud", r.cloud], ["Light", r.light], ["Wind", r.wind], ["Humidity", r.humidity],
    ["Pond", r.pond], ["Lake", r.lake], ["Breach pool", r.breach],
  ] as [string, string | undefined][]).filter((row): row is [string, string] => row[1] !== undefined);
  const body: [string, string][] = [
    ["Action", a ? `${a.kind.replaceAll("_", " ")}, ${a.phase}, ${Math.round(a.progress * 100)}%` : "none"], ["Animation", s.clip ?? "–"],
    ...(n ? NEEDS.map(([key]): [string, string] => [upper(key), `${Math.round(n[key] * 100)}%`]) : []),
  ];
  const events = s.events.filter(({ payload }) => payload.type !== "blocks_changed" || payload.cause !== "flow").slice(-5).reverse();
  return [
    { key: "world", html: `<h2>World</h2>${fieldList(world)}` },
    ...(c ? [{ key: "body", html: `<h2>Creature</h2>${fieldList(body)}` }] : []),
    ...(events.length ? [{ key: "events", html: `<h2>Latest events</h2>${fieldList(events.map((e) => [`#${e.seq}`, describe(e, s.name)]))}` }] : []),
    drawing,
  ];
}

// ---- World Lab

function labBlocks(s: HudState, { caseId, arm }: LabExperiment, host: HTMLElement): Block[] {
  const head: Block = {
    key: "head",
    html: `<h1>${esc(caseId.replaceAll("_", " "))}${stateMark(s)}</h1><p class="soft season"><span>${arm === "single" ? "World Lab" : esc(arm)}</span><span>Tick ${s.tick.toLocaleString("en-US")}</span></p>`,
  };
  const { sample } = s;
  if (!sample) return [head, { key: "field", html: '<p class="soft">Waiting for matching field readings.</p>' }, ...warningBlocks(s)];
  const r = fieldReadings(sample, s.founders);
  let field = `<div class="site">${esc(r.material ?? r.status ?? "")}${r.region ? `, ${esc(r.region)}` : ""}</div><p class="soft">Block ${esc(r.location)}</p>`;
  if (!r.status && sample.vegetation && !r.plants.length) field += '<div class="plant"><strong>Empty bed</strong></div>';
  for (const p of r.plants) {
    const stock = s.plantStock?.(p.id);
    field += `<div class="plant"><strong>${esc(s.plantLabel?.(p.id) ?? p.name)}, ${esc(p.stage)}<span class="cond" title="Condition">${esc(p.condition)}</span></strong>
<p class="soft">${esc(p.id)}, ${esc(p.age)}</p>${stock ? `<p class="soft">${esc(stock)}</p>` : ""}${
      p.pending
        ? `${fieldList([["Biomass", p.mass]])}<p class="soft">Awaiting first root sample</p>`
        : fieldList([["Strongest limit", p.limit], ["Biomass", p.mass], ["Light, before → after", p.light], ["Water grant / need", p.water], ["N grant / need", p.nutrients], ["Rival demand", p.rivals]])
    }</div>`;
  }
  if (sample.vegetation && !r.status) {
    const open = host.querySelector("details")?.open ?? !matchMedia("(max-width:640px)").matches;
    field += `${fieldList(r.fields.slice(0, 2))}<details${open ? " open" : ""}><summary>Soil and weather</summary>${fieldList(r.fields.slice(2))}</details>`;
  } else field += fieldList(r.fields);
  const entry = sample.lineage?.at(-1);
  if (entry) {
    const { support: bed, cohortTick, ordinal } = entry.source;
    field += `<div class="trace"><strong>Seed lineage, ${esc(entry.transition)}</strong><p>Lot ${cohortTick}, ordinal ${ordinal}, (${bed.x}, ${bed.y}, ${bed.z})</p>
<p>${esc([entry.parentId, entry.ownerId].filter(Boolean).join(" → "))}</p><p>${sample.lineage!.map((e) => esc(e.transition)).join(" → ")}</p></div>`;
  }
  return [head, { key: "field", html: `${field}<p class="soft">Select ground or a plant to inspect its bed.</p>` }, ...warningBlocks(s)];
}

function restoredWords({ entityId, restoration: r, done }: RestorationEvent): string {
  return !done ? `something was brought, ${entityId}` : isRestored({ restoration: r }) ? `all rebuilt, ${entityId}` : `${ordinal(r.stage)} stage done, ${entityId}`;
}

export function describe(e: WorldEvent, name = "The creature"): string {
  const p = e.payload;
  switch (p.type) {
    case "blocks_changed":
      return p.cause === "flow" ? "Water changed" : p.cause.replaceAll("_", " ");
    case "action_status_changed":
      return `${p.kind.replaceAll("_", " ")} ${p.status}`;
    case "station_job_changed":
      return `Batch ${p.transition}, ${p.stationEntityId}`;
    case "inventory_changed":
      return `${p.delta > 0 ? "+" : ""}${p.delta} ${p.itemType.split(".").pop()} (now ${p.quantityAfter})`;
    case "resource_changed":
      return `${p.resourceType.split(".").pop()} ${p.delta > 0 ? "+" : ""}${p.delta}, now ${p.quantityAfter}`;
    case "growth_stage_changed":
      return `growth ${p.from} → ${p.to}`;
    case "need_band_changed":
      return `${p.need} ${p.band}`;
    case "mind_presence_changed":
      return p.presence === "connected" ? "its mind is here" : "its mind left";
    case "doze_changed":
      return p.dozing ? "dozed off" : "woke up";
    case "fished":
      return catchWords(p).toLowerCase();
    case "animal_deed":
      return `${p.deed.replaceAll("_", " ")}${p.itemType ? ` ${some(p.itemType)}` : ""}, ${p.animalId}`;
    case "tool_worn_out":
      return `${itemLabel(p.itemType).toLowerCase()} wore out`;
    case "food_spoiled":
      return `went off: ${listed(p.spoiled)}`;
    case "entity_created":
      return p.assetId === "landmark.trade_boat" ? "a little boat landed" : "entity created";
    case "entity_removed":
      return p.reason === "sailed_away" ? "the boat sailed away" : "entity removed";
    case "traded":
      return p.done ? `${name} got ${reward(p.trade.gives)} in trade` : `delivery to the boat, still wants ${listed(p.trade.wants)}`;
    case "restoration":
      return restoredWords(p);
    default:
      return p.type.replaceAll("_", " ");
  }
}
