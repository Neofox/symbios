// The island's stone census (plan 6): the stone a creature can obtain on the island before and after the
// ruins and big rocks became blocks, by material and by distance from the cottage door. A report, not a
// criterion (the plan 6 design, "Scarcity").
//
//   node docs/superpowers/evidence/2026-12-21-plan6/_census/stone-census.ts > docs/superpowers/evidence/2026-12-21-plan6/stone-census.json
//
// "Before" is the island at BEFORE (the export and manifest the confinement overlay compares with); "after"
// is the working tree's. Stone is every block whose dig yield is a stone item, and every scenery yield of
// one. A block counts as exposed when one of its six faces is open (air or water), the blocks a creature digs
// without tunnelling first; `blocks` counts them all. A prop counts its clear yield (times its uses) and its
// gather yield (times the gathers left), unless cleared.
import { cellIndex, decodeRuns } from "../../../../../packages/contracts/src/index.ts";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { gunzipSync } from "node:zlib";

const BEFORE = "4d231fe";
const STONE_ITEMS = ["block.stone", "block.cobble", "block.cut_stone", "block.stone_wall", "block.limestone", "block.granite", "block.sandstone"];
/** The cottage door's centre, world metres (ent_000032); the cabin's door stood on the same wall. */
const DOOR = { x: -10, z: 8.25 };
/** Upper bounds of the distance bands from the door, metres; the last band is open. */
const BANDS = [16, 32, 64, 128];

interface Material {
  slug: string;
  category: string;
  diggable?: boolean;
  yields?: string;
}
interface Yield {
  itemType: string;
  quantity: number;
}
interface Kind {
  assetIds: string[];
  clear?: { yields: Yield[]; uses?: number };
  gather?: { yields: Yield[]; uses: number };
}
interface Manifest {
  blocks: { materials: Material[] };
  scenery: Kind[];
}
interface World {
  volume: { origin: { x: number; y: number; z: number }; blockMeters: number; size: { x: number; y: number; z: number }; chunkSize: number };
  materials: string[];
  chunks: { i: number; data: string }[];
  props: { assetId: string; x: number; z: number; cleared?: boolean; gathersLeft?: number }[];
}
type ByBand = Record<string, number[]>;

const repo = new URL("../../../../../", import.meta.url);
const atBefore = (path: string) => execFileSync("git", ["-C", repo.pathname, "show", `${BEFORE}:${path}`], { maxBuffer: 1 << 30 });
const band = (x: number, z: number) => {
  const d = Math.hypot(x - DOOR.x, z - DOOR.z);
  const i = BANDS.findIndex((b) => d < b);
  return i < 0 ? BANDS.length : i;
};
const add = (to: ByBand, key: string, b: number, n: number) => {
  (to[key] ??= Array.from({ length: BANDS.length + 1 }, () => 0))[b]! += n;
};
const sorted = (o: ByBand): ByBand => Object.fromEntries(Object.entries(o).sort(([a], [b]) => (a < b ? -1 : 1)));

function census(manifest: Manifest, world: World) {
  const { origin, blockMeters, size, chunkSize } = world.volume;
  const [X, Y, Z] = [size.x, size.y, size.z];
  const rules = new Map(manifest.blocks.materials.map((m) => [m.slug, m]));
  // By exported material index: its slug if its dig yield is stone, whether it is open.
  const stone = world.materials.map((slug) => {
    const m = rules.get(slug);
    return m?.diggable && m.yields !== undefined && STONE_ITEMS.includes(m.yields) ? slug : undefined;
  });
  const open = world.materials.map((slug) => ["air", "fluid"].includes(rules.get(slug)?.category ?? ""));
  const AIR = world.materials.indexOf("air");
  const cells = new Uint16Array(X * Y * Z).fill(AIR);
  const at = (x: number, y: number, z: number) => x + X * (z + Z * y);
  const cx = X / chunkSize, cz = Z / chunkSize;
  for (const c of world.chunks) {
    const ox = (c.i % cx) * chunkSize, oz = (Math.floor(c.i / cx) % cz) * chunkSize, oy = Math.floor(c.i / (cx * cz)) * chunkSize;
    const v = decodeRuns(c.data, world.materials.length);
    for (let y = 0; y < chunkSize; y++) for (let z = 0; z < chunkSize; z++) for (let x = 0; x < chunkSize; x++) cells[at(ox + x, oy + y, oz + z)] = v[cellIndex(x, y, z)]!;
  }
  const blocks: ByBand = {}, exposed: ByBand = {};
  for (let z = 0; z < Z; z++)
    for (let x = 0; x < X; x++) {
      const b = band(origin.x + (x + 0.5) * blockMeters, origin.z + (z + 0.5) * blockMeters);
      for (let y = 0; y < Y; y++) {
        const slug = stone[cells[at(x, y, z)]!];
        if (slug === undefined) continue;
        add(blocks, slug, b, 1);
        const faces: [number, number, number][] = [[x + 1, y, z], [x - 1, y, z], [x, y + 1, z], [x, y - 1, z], [x, y, z + 1], [x, y, z - 1]];
        if (faces.some(([fx, fy, fz]) => fx >= 0 && fy >= 0 && fz >= 0 && fx < X && fy < Y && fz < Z && open[cells[at(fx, fy, fz)]!])) add(exposed, slug, b, 1);
      }
    }
  const scenery: ByBand = {};
  for (const p of world.props) {
    if (p.cleared) continue;
    const kind = manifest.scenery.find((k) => k.assetIds.includes(p.assetId));
    if (!kind) continue;
    const b = band(p.x, p.z);
    for (const y of kind.clear?.yields ?? []) if (STONE_ITEMS.includes(y.itemType)) add(scenery, y.itemType, b, y.quantity * (kind.clear!.uses ?? 1));
    for (const y of kind.gather?.yields ?? []) if (STONE_ITEMS.includes(y.itemType)) add(scenery, y.itemType, b, y.quantity * (p.gathersLeft ?? kind.gather!.uses));
  }
  return { exposedBlocks: sorted(exposed), blocks: sorted(blocks), sceneryYields: sorted(scenery) };
}

const before = census(JSON.parse(atBefore("worlds/island/manifest.json").toString("utf8")), JSON.parse(gunzipSync(atBefore("assets/runtime/world/island.blocks.json.gz")).toString("utf8")));
const after = census(
  JSON.parse(readFileSync(new URL("worlds/island/manifest.json", repo), "utf8")),
  JSON.parse(gunzipSync(readFileSync(new URL("assets/runtime/world/island.blocks.json.gz", repo))).toString("utf8")),
);
const bands = [...BANDS.map((b, i) => `${i ? BANDS[i - 1] : 0}–${b} m`), `${BANDS.at(-1)} m and beyond`];
console.log(JSON.stringify({ before: BEFORE, after: "working tree", door: DOOR, stoneItems: STONE_ITEMS, bands, census: { before, after } }, null, 2));
