// Syncs the installed island's data with its terrain source: the home
// entities' positions and the cottage's opening objects
// (worlds/island/entities.json), their founders' supports, the seed lots and
// the geology's protected boxes (worlds/island/manifest.json, copied to the
// WorldManifest contract fixture). It refuses, before writing anything, a
// plant stage whose box differs from its root footprint and a stand that
// does not stand clear on full support.
//
//   node tools/island-sync.ts
//
// Edits are textual, so the files keep their hand formatting; a second run
// changes nothing. Run the world export afterwards.
import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import terrain, { islandPlan } from "../assets/source/terrain/island.terrain.ts";
import { stampObjects } from "../assets/source/terrain/templates/template.ts";
import { footprintBox, islandStamps } from "../apps/web/src/scene/pipeline/island-stamps.ts";

const repo = fileURLToPath(new URL("..", import.meta.url));
const manifestPath = `${repo}worlds/island/manifest.json`;
const entitiesPath = `${repo}worlds/island/entities.json`;
const fixturePath = `${repo}contracts/v1/fixtures/valid/WorldManifest/island.json`;

const t = terrain.build();
const plan = islandPlan();
const stamps = islandStamps(t);
const manifest = JSON.parse(readFileSync(manifestPath, "utf8"));
const { origin, blockMeters } = manifest.blocks.volume as { origin: { x: number; y: number; z: number }; blockMeters: number };
const W = 256;
const cellH = (x: number, z: number) => plan.heights[Math.floor(z - origin.z) * W + Math.floor(x - origin.x)]!;
const block = (x: number, y: number, z: number) => ({ x: Math.floor((x - origin.x) / blockMeters), y: (y - origin.y) / blockMeters - 1, z: Math.floor((z - origin.z) / blockMeters) });
const num = (v: number) => (Number.isInteger(v) ? v.toFixed(1) : String(v));

// ---- Self-check: plant boxes and founders' ground ----
const catalog = JSON.parse(readFileSync(`${repo}assets/runtime/manifest.json`, "utf8")) as {
  assets: { assetId: string; footprint: { width: number; depth: number }; boundsMeters: { max: { y: number } } }[];
};
const assets = new Map(catalog.assets.map((a) => [a.assetId, a]));
const problems: string[] = [];
// A flower bank spreads across the hillside around a level 2 × 2 root bed.
// All other stems occupy their asset's full footprint.
function roots(asset: (typeof catalog.assets)[number]) {
  return asset.assetId === "prop.flower_bank" ? { width: 2, depth: 2 } : asset.footprint;
}
// Herb and mushroom stands keep one more layer than their models for growth.
for (const sp of manifest.vegetation.species as { slug: string; stages: { stage: string; assets: string[]; width: number; depth: number; height: number }[] }[]) {
  for (const st of sp.stages) {
    for (const id of st.assets) {
      const a = assets.get(id);
      if (!a) {
        problems.push(`${sp.slug} ${st.stage}: no asset ${id}`);
        continue;
      }
      const layers = Math.max(1, Math.ceil(a.boundsMeters.max.y / blockMeters)) + (sp.slug === "flora.herb" || sp.slug === "flora.mushroom" ? 1 : 0);
      const { width, depth } = roots(a);
      if (st.width !== width || st.depth !== depth || st.height !== layers) {
        problems.push(`${sp.slug} ${st.stage}: box ${st.width}×${st.depth}×${st.height}, ${id} needs ${width}×${depth}×${layers}`);
      }
    }
  }
}
// Every founder and stand stands on full support with its base layer clear:
// all blocks under its footprint on one cell height, dry, off the ramps, and
// no two plants share a block.
{
  const wet = new Set(t.ponds.flatMap((p) => p.cells));
  const ramps = new Set(t.ramps.map((r) => r.z * W + r.x));
  const plantAssets = new Set((manifest.scenery as { species?: string; assetIds: string[] }[]).filter((k) => k.species).flatMap((k) => k.assetIds));
  const ent = JSON.parse(readFileSync(entitiesPath, "utf8")) as { id: string; kind: string; assetId: string }[] | { entities: { id: string; kind: string; assetId: string }[] };
  const flora = (Array.isArray(ent) ? ent : ent.entities).filter((e) => e.kind === "flora");
  const homes: Record<string, [number, number]> = { ent_000010: plan.berry, ent_000011: plan.oak, ent_000031: plan.carrot };
  const founders = [
    ...t.props.map((p, i) => ({ id: `prop ${i + 1} ${p.assetId}`, assetId: p.assetId, x: p.x, z: p.z, rotation: p.rotation })),
    ...flora.map((e) => ({ id: e.id, assetId: e.assetId, x: homes[e.id]![0], z: homes[e.id]![1], rotation: 0 })),
  ].filter((f) => plantAssets.has(f.assetId));
  const owner = new Map<string, string>();
  for (const f of founders) {
    const { width, depth } = roots(assets.get(f.assetId)!);
    const [w, d] = f.rotation % 2 ? [depth, width] : [width, depth];
    const bx = Math.floor((f.x - origin.x) / blockMeters - w / 2 + 0.5);
    const bz = Math.floor((f.z - origin.z) / blockMeters - d / 2 + 0.5);
    const h = cellH(f.x, f.z);
    const bad: string[] = [];
    for (let z = bz; z < bz + d; z++)
      for (let x = bx; x < bx + w; x++) {
        const cell = Math.floor(z * blockMeters) * W + Math.floor(x * blockMeters);
        if (plan.heights[cell] !== h) bad.push(`block ${x},${z} at height ${plan.heights[cell]}, support ${h}`);
        else if (h < 1 || wet.has(cell)) bad.push(`block ${x},${z} under water`);
        else if (ramps.has(cell)) bad.push(`block ${x},${z} on a ramp`);
        const key = `${x},${z}`;
        if (owner.has(key)) bad.push(`block ${x},${z} shared with ${owner.get(key)}`);
        owner.set(key, f.id);
      }
    if (bad.length) problems.push(`${f.id} at ${f.x},${f.z}: ${bad.join("; ")}`);
  }
}
if (problems.length) throw new Error(`island sync: ${problems.length} problems\n${problems.join("\n")}`);

// Entities: positions of the home places, standing on their cell.
let entities = readFileSync(entitiesPath, "utf8");
const place = (id: string, x: number, z: number, y: number) => {
  const re = new RegExp(`("id": "${id}"[\\s\\S]*?"position": \\{\\s*"x": )[-0-9.]+(,\\s*"y": )[-0-9.]+(,\\s*"z": )[-0-9.]+`);
  if (!re.test(entities)) throw new Error(`entity ${id} not found`);
  entities = entities.replace(re, `$1${num(x)}$2${num(y)}$3${num(z)}`);
};
const ground = (x: number, z: number) => cellH(x, z) * 0.5;
place("ent_000001", plan.spawn[0], plan.spawn[1], ground(...plan.spawn));
place("ent_000010", plan.berry[0], plan.berry[1], ground(...plan.berry));
place("ent_000011", plan.oak[0], plan.oak[1], ground(...plan.oak));
place("ent_000014", plan.pond[0], plan.pond[1], plan.pondBank * 0.5);
place("ent_000031", plan.carrot[0], plan.carrot[1], ground(...plan.carrot));

// The cottage's opening objects, numbered from ent_000032 in a fixed order:
// the door, the windows by x then z, the bed, the table and the lantern. The
// kernel builds each entity with its own placement shape (cmd/islandobjects);
// they replace the entities from ent_000032 to ent_000099. The letter box
// follows them, in front of the cottage and left of its door. It has a name for
// an ID, so that it takes none from what a creature places. The animals from
// ent_000101 on stay as they are.
{
  const cottages = stamps.filter((s) => s.template.id === "cottage");
  if (cottages.length !== 1) throw new Error(`island sync: ${cottages.length} cottages`);
  const rank = ["furniture.door", "furniture.window", "furniture.bed", "furniture.table", "furniture.lantern"];
  const objects = stampObjects(cottages[0]!);
  for (const o of objects) if (!rank.includes(o.itemType)) throw new Error(`island sync: the cottage holds an unnumbered ${o.itemType}`);
  objects.sort((a, b) => rank.indexOf(a.itemType) - rank.indexOf(b.itemType) || a.x - b.x || a.z - b.z);
  const lines = objects.map((o, i) => JSON.stringify({ entityId: `ent_${String(32 + i).padStart(6, "0")}`, itemType: o.itemType, cell: { x: o.x, y: o.y, z: o.z }, rotation: o.rotation }));
  lines.push(JSON.stringify({ entityId: "ent_letterbox", itemType: "furniture.letter_box", cell: { x: 232, y: 29, z: 269 }, rotation: 2 }));
  lines.push(JSON.stringify({ entityId: "ent_terminal", itemType: "furniture.terminal", cell: { x: 238, y: 30, z: 274 }, rotation: 3 }));
  const out = execFileSync("go", ["run", "./cmd/islandobjects", "-manifest", manifestPath, "-catalog", `${repo}assets/runtime/manifest.json`], { cwd: repo, input: `${lines.join("\n")}\n`, encoding: "utf8" });
  const placed = out.trim().split("\n").map((l) => `    ${JSON.stringify(JSON.parse(l), null, 2).replaceAll("\n", "\n    ")}`);
  const first = entities.search(/,\n    \{\n      "id": "ent_0000(3[2-9]|[4-9]\d)"/);
  const head = first < 0 ? entities.replace(/\n  \]\n\}\n$/, "") : entities.slice(0, first);
  const animals = entities.search(/,\n    \{\n      "id": "ent_0001/);
  if (head === entities) throw new Error("island sync: entities.json does not end its entity list as expected");
  entities = `${head},\n${placed.join(",\n")}${animals < 0 ? "\n  ]\n}\n" : entities.slice(animals)}`;
}
writeFileSync(entitiesPath, entities);

// Founders' supports follow their entities.
let text = readFileSync(manifestPath, "utf8");
const support = (owner: string, x: number, z: number, y: number) => {
  const b = block(x, y, z);
  const re = new RegExp(`("ownerId": "${owner}",\\s*"species": "[a-z._]+",\\s*"support": \\{\\s*"x": )-?\\d+(,\\s*"y": )-?\\d+(,\\s*"z": )-?\\d+`);
  if (!re.test(text)) throw new Error(`founder ${owner} not found`);
  text = text.replace(re, `$1${b.x}$2${b.y}$3${b.z}`);
};
support("ent_000010", plan.berry[0], plan.berry[1], ground(...plan.berry));
support("ent_000011", plan.oak[0], plan.oak[1], ground(...plan.oak));
support("ent_000031", plan.carrot[0], plan.carrot[1], ground(...plan.carrot));

// Seed lots on the top block of their column.
const lots = plan.lots.map((l) => {
  const wx = origin.x + (l.bx + 0.5) * blockMeters;
  const wz = origin.z + (l.bz + 0.5) * blockMeters;
  const y = 15 + cellH(wx, wz);
  return `      { "support": { "x": ${l.bx}, "y": ${y}, "z": ${l.bz} }, "species": "${l.species}", "ageMs": 0, "count": ${l.count} }`;
});
text = text.replace(/"seedLots": \[\]|"seedLots": \[\n[\s\S]*?\n    \]/, `"seedLots": [\n${lots.join(",\n")}\n    ]`);

// Geology keeps the pipeline's subsoil at home and in the quarry, and leaves
// each stamp's footprint alone, from bedrock to its top, as it left the
// footprints of the props the ruins and rocks replace. A stamp inside home or
// the quarry (the cottage, one boulder) is already kept.
type Box = { min: { x: number; y: number; z: number }; max: { x: number; y: number; z: number } };
const areas: Box[] = [
  [-22, -14, 14, 22],
  [-22, -86, -2, -60],
].map(([x0, z0, x1, z1]) => {
  const a = block(x0!, 0, z0!);
  const b = block(x1! - 0.01, 0, z1! - 0.01);
  return { min: { x: a.x, y: 1, z: a.z }, max: { x: b.x, y: 79, z: b.z } };
});
const meets = (a: Box, b: Box) => a.min.x <= b.max.x && b.min.x <= a.max.x && a.min.z <= b.max.z && b.min.z <= a.max.z;
const within = (a: Box, b: Box) => a.min.x >= b.min.x && a.max.x <= b.max.x && a.min.z >= b.min.z && a.max.z <= b.max.z && a.max.y <= b.max.y;
const kept: Box[] = [];
let inside = 0;
for (const s of stamps) {
  const box = footprintBox(s);
  const area = areas.find((a) => meets(a, box));
  if (area && within(box, area)) {
    inside++;
    continue;
  }
  if (area) throw new Error(`island sync: the ${s.template.id} at ${box.min.x},${box.min.z} straddles a protected area's edge`);
  kept.push(box);
}
const pos = (p: Box["min"]) => `{"x": ${p.x}, "y": ${p.y}, "z": ${p.z}}`;
const boxes = [...areas, ...kept].map((b) => `      {"min": ${pos(b.min)}, "max": ${pos(b.max)}}`);
text = text.replace(/"protected": \[[\s\S]*?\n    \]/, `"protected": [\n${boxes.join(",\n")}\n    ]`);
JSON.parse(text);
writeFileSync(manifestPath, text);
writeFileSync(fixturePath, text);
console.log(`synced: ${plan.lots.length} seed lots; ${kept.length} stamps protected (${inside} inside home or the quarry); spawn at ${num(ground(...plan.spawn))} m; ${plan.log.length} terrain notes`);
