// Prints an ASCII map of a terrain source: digits are height steps on grass,
// letters mark surfaces, R marks stairs, ~ the pond, . the sea.
//   node apps/web/src/scene/tools/terrain-map.ts [assets/source/terrain/island.terrain.ts]
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { SURFACES, type TerrainSource } from "../terrain/terrain-data.ts";

const file = resolve(process.argv[2] ?? new URL("../../../../../assets/source/terrain/island.terrain.ts", import.meta.url).pathname);
const t = ((await import(pathToFileURL(file).href)) as { default: TerrainSource }).default.build();
const glyph: Record<string, string> = { sand: "s", dirt: "d", path: "p", stone: "S", tilled: "T", pond_bed: "~" };
const lines = ["   " + Array.from({ length: t.gridWidth }, (_, x) => (x % 10 === 0 ? String(x / 10) : " ")).join("")];
for (let z = 0; z < t.gridDepth; z++) {
  let row = String(z).padStart(2) + " ";
  for (let x = 0; x < t.gridWidth; x++) {
    const i = z * t.gridWidth + x;
    const h = t.heights[i]!;
    const s = SURFACES[t.surface[i]!]!;
    if (t.ramps.some((r) => r.x === x && r.z === z)) row += "R";
    else if (h < 0) row += ".";
    else if (s === "grass" || s === "meadow") row += String(h);
    else row += glyph[s] ?? "?";
  }
  lines.push(row);
}
console.log(lines.join("\n"));
