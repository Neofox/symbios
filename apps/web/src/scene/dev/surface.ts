import type { BlockPos, WaterBody, WorldManifest } from "@symbios/contracts";
import type { Ground } from "../blocks/ground.ts";
import { itemLabel, listed, usedFor } from "./names.ts";
import { type Block, esc, fieldList } from "./ui.ts";

type Row = [string, string];
export type Surface = BlockPos | "sea";

function waterName(body: WaterBody): string {
  if (body.kind === "sea") return "Sea";
  if (body.kind === "spring") return "Spring";
  if (body.id === "wb_pond") return "Pond";
  if (body.id === "wb_lake") return "Lake";
  if (body.id.startsWith("wb_brook_")) return "Brook";
  if (body.id.startsWith("wb_creek_")) return "Creek";
  return "Pool";
}

// Count only the contiguous water under the clicked surface. The distant sea has no cell.
function waterRows(body: WaterBody, pos: BlockPos | undefined, world: WorldManifest, ground: Ground, rows: Row[], details: Row[]): void {
  const { origin, blockMeters } = ground.store.volume;
  const hole = pos && body.holes?.some(h => h.x === pos.x && h.y === pos.y && h.z === pos.z);
  const ice = body.frozen && !hole;
  if (body.frozen) {
    const snow = ground.store.snowLevel(body.anchor.x, body.anchor.z);
    rows.push(["Surface", hole ? "Open hole" : snow ? "Snow on ice" : "Ice"]);
  }
  if (pos) {
    let bottom = pos.y;
    while (bottom > 0 && ground.waterAtCell({ ...pos, y: bottom - 1 })?.id === body.id) bottom--;
    const mm = body.levelMm - Math.round((origin.y + bottom * blockMeters) * 1000);
    if (mm > 0) rows.push(["Depth here", mm < 100 ? `${mm / 10} cm` : `${mm / 1000} m`]);
  }
  const fishing = world.workshop.fishing;
  if (fishing) {
    const tooSmall = body.kind !== "sea" && body.volumeLiters !== undefined && body.volumeLiters < fishing.minLiters;
    if (ice || tooSmall) rows.push(["Fishing", ice ? "Break the ice first" : "Too little water"]);
    else rows.push(["Gear", itemLabel("tool.rod")]);
    if (tooSmall) details.push(["Minimum for a bite", `${fishing.minLiters.toLocaleString("en-US")} L`]);
  }
  if (body.volumeLiters !== undefined) details.push(["Volume", `${body.volumeLiters.toLocaleString("en-US")} L`]);
  details.push(["Surface level", `${body.levelMm / 1000} m`], ["Body", body.id]);
}

/** A named water feature may have decoration above a bank, with no wet cell beneath the pointer. */
export function waterBodyBlocks(id: string, world: WorldManifest, ground: Ground): Block[] | undefined {
  const body = ground.store.waterBody(id);
  if (!body) return undefined;
  const rows: Row[] = [], details: Row[] = [];
  waterRows(body, undefined, world, ground, rows, details);
  return card(id, waterName(body), rows, details);
}

function snowCover({ x, y, z }: BlockPos, ground: Ground): number {
  const level = ground.store.snowLevel(x, z);
  if (!level) return 0;
  // The snow patch covers only the highest surface, never a room under a snowy roof.
  for (let i = y + 1; i < ground.store.volume.size.y; i++) {
    const above = { x, y: i, z };
    if (ground.solidAt(above) || ground.waterAtCell(above)) return 0;
  }
  return level;
}

/** Re-read the selected cell after edits. A dug-out block no longer has a card. */
export function surfaceBlocks(target: Surface, world: WorldManifest, ground: Ground): Block[] | undefined {
  const { store } = ground;
  const pos = target === "sea" ? undefined : target;
  if (pos && !store.contains(pos)) return undefined;
  const rows: Row[] = [], details: Row[] = [];
  const key = pos ? [pos.x, pos.y, pos.z].join(", ") : "sea";
  if (pos) details.push(["Cell", key]);
  const body = pos ? ground.waterAtCell(pos) : store.water.find(b => b.kind === "sea");
  let title: string;
  if (body) {
    title = waterName(body);
    waterRows(body, pos, world, ground, rows, details);
  } else if (pos && ground.solidAt(pos)) {
    const material = world.blocks.materials[store.materialAt(pos)];
    if (!material) return undefined;
    title = itemLabel(material.slug);
    const snow = snowCover(pos, ground);
    const conditions = [material.category === "building" && "Building block", snow === 2 ? "Deep snow" : snow === 1 && "Snow", store.wetAt(pos) && "Wet"].filter(Boolean);
    if (conditions.length) rows.push(["Surface", conditions.join(" · ")]);
    if (!material.diggable) rows.push(["Digging", "Cannot be dug"]);
    if (material.yields) {
      const item = material.yields;
      rows.push(itemLabel(item) === title ? ["Digging", "Recovers the block"] : ["Yields", itemLabel(item)]);
      if (material.category === "building") {
        const recipe = world.recipes.find(r => r.outputs.length === 1 && r.outputs[0]!.itemType === item);
        if (recipe) {
          const n = recipe.outputs[0]!.quantity;
          rows.push([n === 1 ? "Recipe" : `Recipe for ${n}`, listed(recipe.inputs)]);
        }
      } else {
        const uses = usedFor(world.recipes, item);
        if (uses) rows.push(["Used for", uses]);
      }
    }
    for (const tool of world.workshop.tools) {
      const use = tool.uses.find(u => u.action === "dig" && u.target === material.slug);
      if (use && (use.required || use.speedDivisor > 1)) rows.push([use.required ? "Requires" : "Faster with", itemLabel(tool.itemType)]);
    }
    if (material.digMillis) details.push(["Base dig time", `${material.digMillis / 1000} s`]);
    details.push(["Placeable", material.placeable ? "Yes" : "No"]);
  } else return undefined;
  return card(key, title, rows, details);
}

function card(key: string, title: string, rows: Row[], details: Row[]): Block[] {
  return [
    { key: "surface " + key, html: `<h1>${esc(title)}</h1>${fieldList(rows)}` },
    { key: "raw " + key, html: `<details><summary>Details</summary>${fieldList(details)}</details>` },
  ];
}
