import type { Entity, Environment, PublicPlant, ResourceFill, StaticProp, WorldManifest } from "@symbios/contracts";
import type { BlockStore } from "../blocks/store.ts";
import { flyingWeather, HIVE } from "../render/bees.ts";
import { itemLabel, listed, some } from "./names.ts";
import { type Block, esc, fieldList, upper } from "./ui.ts";

type Row = [string, string];
const stock: Record<ResourceFill, string> = { full: "Full", partial: "Some left", empty: "Empty" };
const labels: Record<string, string> = {
  "flora.round": "Round tree", "flora.apple": "Apple tree", "flora.plum": "Plum tree", "flora.berry": "Berry bush",
  "scenery.standing_stone.fallen": "Fallen standing stone", "scenery.boulder_small": "Small boulder",
};

function section(title: string, rows: Row[], note?: string): string {
  if (!rows.length && !note) return "";
  return `<div class="stock"><h2>${esc(title)}</h2>${fieldList(rows)}${note ? `<p>${esc(note)}</p>` : ""}</div>`;
}

function card(id: string, kind: string, asset: string, content: string, facts: Row[], title?: string): Block[] {
  return [
    { key: "facts " + id, html: `<h1>${esc(title ?? labels[kind] ?? itemLabel(kind))}</h1>${content}` },
    { key: "raw " + id, html: `<details><summary>Details</summary>${fieldList([["Id", id], ["Kind", kind], ["Asset", asset], ...facts])}</details>` },
  ];
}

function equipment(world: WorldManifest, action: "gather" | "clear", target: string) {
  for (const tool of world.workshop.tools) {
    const use = tool.uses.find(u => u.action === action && u.target === target);
    if (use?.required) return { required: true, note: `Needs ${some(tool.itemType)}` };
    if (use && use.speedDivisor > 1) return { required: false, note: `Faster with ${some(tool.itemType)}` };
  }
  return undefined;
}

function landmark(world: WorldManifest, p: StaticProp): Block[] | undefined {
  const kind = world.scenery.find(k => k.assetIds.includes(p.assetId));
  if (!kind || kind.species || p.cleared) return undefined;
  const { gather, clear } = kind;
  const facts: Row[] = [];
  let content = "";
  if (gather) {
    const item = gather.yields[0]!.itemType, left = p.gathersLeft ?? gather.uses;
    content += section("Gathering", [[itemLabel(item), left ? `${left} of ${gather.uses} left` : "Depleted"]], equipment(world, "gather", item)?.note);
    facts.push(["Time per gather", `${gather.durationMillis / 1000} s`]);
  }
  if (clear) {
    const warning = gather && (p.gathersLeft ?? gather.uses) > 0 ? " Ungathered supplies are lost." : "";
    content += section("Dismantling", [], `Recovers ${listed(clear.yields)} and removes the ${(labels[kind.kind] ?? itemLabel(kind.kind)).toLowerCase()}.${warning}`);
    facts.push(["Time to dismantle", `${clear.durationMillis / 1000} s`]);
  }
  return card(p.id, kind.kind, p.assetId, content, facts);
}

function plant(world: WorldManifest, p: PublicPlant, e: Entity | undefined, env: Environment | undefined): Block[] | undefined {
  const sp = world.vegetation.species.find(s => s.slug === p.species);
  if (!sp) return undefined;
  const facts: Row[] = [], gather: Row[] = [], clear: Row[] = [];
  if (e?.growth) facts.push(["Growth", `${Math.round(e.growth.progress * 100)}%`]);
  if (e?.resource) facts.push([itemLabel(e.resource.resourceType), `${e.resource.quantity} of ${e.resource.maxQuantity}`]);
  const living = p.stage !== "withered";
  const named = p.ownerId.startsWith("ent_");
  const woody = sp.yields.some(y => y.itemType === "block.log");
  let content = `<p class="soft">${[upper(p.stage), living && p.condition, p.bare && "leafless"].filter(Boolean).join(" · ")}</p>`;
  if (living && p.assetId === HIVE) {
    const out = !p.bare && (p.stage === "mature" || p.stage === "fruiting") && flyingWeather(env);
    content += `<p>${out ? "Bees are flying." : "The hive is quiet."}</p>`;
  }
  for (const y of sp.yields) {
    if (y.mode === "disperse") continue;
    const fill = p.products.find(t => t.itemType === y.itemType)?.fill;
    const label = itemLabel(y.itemType);
    if (living && y.mode === "gather" && (!named || e?.affordances?.includes("gather"))) {
      if (fill && y.stages.includes(p.stage)) {
        // The public band includes structural stock. A partial shrub may hold only the reserved reeds.
        const band = y.clearReserve && fill === "partial" ? "Shared stock" : stock[fill];
        const tool = equipment(world, "gather", y.itemType);
        gather.push([tool?.required ? `${label} · ${tool.note.toLowerCase()}` : label, band]);
        if (tool && !tool.required) facts.push([label, tool.note]);
      } else if (!y.stages.includes(p.stage)) {
        gather.push([label, `When ${y.stages[0]}`]);
      }
    }
    // Only scenery can be cleared. Named plants remain entity targets, even if they share a species.
    if (!named && fill && fill !== "empty" && y.stages.includes(p.stage) && (y.mode === "clear" || y.clearReserve)) {
      clear.push([label, stock[fill]]);
    }
  }
  if (e?.affordances?.includes("water")) content += "<p>Can be watered</p>";
  content += section("Gathering", gather, p.assetId === HIVE && gather.length ? "Honeycomb can be eaten, baked into a cake or made into a candle." : undefined);
  if (clear.length) {
    const tool = equipment(world, "clear", p.species);
    if (tool) facts.push([woody ? "Felling" : "Clearing", tool.note]);
    content += section(woody ? "Felling" : "Clearing", clear, p.assetId === HIVE ? "The hive goes with the tree." : undefined);
  }
  return card(p.ownerId, p.species, p.assetId, content, facts, e?.label && upper(e.label));
}

/** Read the same immutable store that supplied the drawn meshes. Never keep a selection's old stock. */
export function sceneryBlocks(id: string, world: WorldManifest, store: Pick<BlockStore, "plant" | "props" | "visibleProp">,
    entity?: Entity, env?: Environment): Block[] | undefined {
  const owner = store.plant(id);
  if (owner) return plant(world, owner, entity, env);
  if (!store.visibleProp(id)) return undefined;
  const prop = store.props.find(p => p.id === id);
  return prop && landmark(world, prop);
}
