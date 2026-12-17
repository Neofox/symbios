// Syncs the installed island's data with its terrain source: the home
// entities' positions (worlds/island/entities.json), their founders' supports,
// the seed lots and the geology's protected boxes (worlds/island/manifest.json,
// copied to the WorldManifest contract fixture).
//
//   node tools/island-sync.ts
//
// Edits are textual, so the files keep their hand formatting. Run the world
// export afterwards.
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { islandPlan } from "../assets/source/terrain/island.terrain.ts";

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
