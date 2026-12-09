// Prints an ASCII map of the committed block export (assets/runtime/world/island.blocks.json.gz),
// one character per sampled column, from its exterior top (Ground.exterior): digits are the top's
// height in metres above zero (+ for 10 m and more) on grass and meadow, letters mark other top
// materials, ~ fresh water over the top, . the sea, and a blank a column with no solid block.
//   node apps/web/src/scene/tools/terrain-map.ts [--step <metres, default 4>] [--x0 <m> --x1 <m> --z0 <m> --z1 <m>]
import { islandBlocks } from "../fixtures/island-export.ts";

const args = process.argv.slice(2);
const num = (name: string, def: number): number => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] !== undefined ? Number(args[i + 1]) : def;
};
const { store, ground } = islandBlocks();
const v = store.volume;
const step = num("step", 4);
const x0 = num("x0", v.origin.x);
const x1 = num("x1", v.origin.x + v.size.x * v.blockMeters);
const z0 = num("z0", v.origin.z);
const z1 = num("z1", v.origin.z + v.size.z * v.blockMeters);
const glyph: Record<string, string> = {
  sand: "s",
  dune_sand: "u",
  dirt: "d",
  path: "p",
  stone: "S",
  rock: "R",
  cobble: "C",
  clay: "c",
  tilled_soil: "T",
  pond_bed: "b",
  marsh: "m",
  forest_floor: "f",
  autumn_floor: "a",
  glade_moss: "g",
  plank: "P",
};

const columns: number[] = [];
for (let x = x0; x < x1; x += step) columns.push(x);
const lines = [`step ${step} m; x ${x0}..${x1}, z ${z0}..${z1}; fingerprint ${store.fingerprint}`];
lines.push("      " + columns.map((x) => (Math.round(x) % (step * 10) === 0 ? "|" : " ")).join(""));
for (let z = z0; z < z1; z += step) {
  let row = String(z).padStart(5) + " ";
  for (const x of columns) {
    const top = ground.exterior(x + step / 2, z + step / 2);
    if (top === undefined) {
      row += " ";
      continue;
    }
    const water = ground.waterAtCell({ x: top.block.x, y: top.block.y + 1, z: top.block.z });
    const slug = store.materials[top.material]!;
    if (water !== undefined) row += water.kind === "sea" ? "." : "~";
    else if (slug === "grass" || slug === "meadow_grass") row += top.topY >= 10 ? "+" : top.topY < 0 ? "-" : String(Math.floor(top.topY));
    else row += glyph[slug] ?? "?";
  }
  lines.push(row);
}
console.log(lines.join("\n"));
