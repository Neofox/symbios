// Syncs the installed island's data with its terrain source: the home
// entities' positions (worlds/island/entities.json), their founders' supports,
// the seed lots and the geology's protected boxes (worlds/island/manifest.json,
// copied to the WorldManifest contract fixture). It refuses, before writing
// anything, a plant stage whose box differs from its asset's and a founder or
// stand that does not stand clear on full support.
//
//   node tools/island-sync.ts
//
// Edits are textual, so the files keep their hand formatting. Run the world
// export afterwards.
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import terrain, { islandPlan } from "../assets/source/terrain/island.terrain.ts";

const repo = fileURLToPath(new URL("..", import.meta.url));
const manifestPath = `${repo}worlds/island/manifest.json`;
const entitiesPath = `${repo}worlds/island/entities.json`;
const fixturePath = `${repo}contracts/v1/fixtures/valid/WorldManifest/island.json`;

const plan = islandPlan();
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
// A stage's box is its asset's: the same footprint and as many layers as the
// model is tall. Herb and mushroom stands keep one more layer for growth.
for (const sp of manifest.vegetation.species as { slug: string; stages: { stage: string; assets: string[]; width: number; depth: number; height: number }[] }[]) {
  for (const st of sp.stages) {
    for (const id of st.assets) {
      const a = assets.get(id);
      if (!a) {
        problems.push(`${sp.slug} ${st.stage}: no asset ${id}`);
        continue;
      }
      const layers = Math.max(1, Math.ceil(a.boundsMeters.max.y / blockMeters)) + (sp.slug === "flora.herb" || sp.slug === "flora.mushroom" ? 1 : 0);
      if (st.width !== a.footprint.width || st.depth !== a.footprint.depth || st.height !== layers) {
        problems.push(`${sp.slug} ${st.stage}: box ${st.width}×${st.depth}×${st.height}, ${id} is ${a.footprint.width}×${a.footprint.depth}×${layers}`);
      }
    }
  }
}
// Every founder and stand stands on full support with its base layer clear:
// all blocks under its footprint on one cell height, dry, off the ramps, and
// no two plants share a block.
{
  const t = terrain.build();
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
    const a = assets.get(f.assetId)!;
    const [w, d] = f.rotation % 2 ? [a.footprint.depth, a.footprint.width] : [a.footprint.width, a.footprint.depth];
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
place("ent_000020", plan.cabin[0], plan.cabin[1], ground(...plan.cabin));
place("ent_000031", plan.carrot[0], plan.carrot[1], ground(...plan.carrot));
// The cabin's anchor: its footprint's north-west block, one above the ground.
{
  const cabinH = cellH(...plan.cabin);
  const re = /("anchor": \{\s*"x": )(-?\d+)(,\s*"y": )(-?\d+)(,\s*"z": )(-?\d+)/;
  entities = entities.replace(re, (_m, a, x, b, _y, c, z) => `${a}${x}${b}${16 + cabinH}${c}${z}`);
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

// Geology keeps the pipeline's subsoil at home and in the quarry.
const boxes = [
  [-22, -14, 14, 22],
  [-22, -86, -2, -60],
].map(([x0, z0, x1, z1]) => {
  const a = block(x0!, 0, z0!);
  const b = block(x1! - 0.01, 0, z1! - 0.01);
  return `      {\n        "min": {\n          "x": ${a.x},\n          "y": 1,\n          "z": ${a.z}\n        },\n        "max": {\n          "x": ${b.x},\n          "y": 79,\n          "z": ${b.z}\n        }\n      }`;
});
text = text.replace(/"protected": \[[\s\S]*?\n    \]/, `"protected": [\n${boxes.join(",\n")}\n    ]`);
JSON.parse(text);
writeFileSync(manifestPath, text);
writeFileSync(fixturePath, text);
console.log(`synced: ${plan.lots.length} seed lots; spawn at ${num(ground(...plan.spawn))} m; ${plan.log.length} terrain notes`);
