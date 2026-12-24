// Make a single offline page from existing saved performances. Only the named
// documents go in. The island, private desk and mind are never contacted.
import { createHash } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { build } from "vite";
import { parse } from "@symbios/contracts";
import island from "../../../worlds/island/manifest.json" with { type: "json" };
import { MAX_FILE_BYTES, readScore } from "../src/scene/dev/scores.ts";
import { esc } from "../src/scene/dev/ui.ts";

const [output, title, ...files] = process.argv.slice(2);
if (!output?.endsWith(".html") || !title || !files.length) throw new Error("Usage: node scripts/export-songbook.ts OUTPUT.html TITLE SCORE.json …");
const scores = [];
for (const file of files) {
  const bytes = await readFile(file);
  if (bytes.length > MAX_FILE_BYTES) throw new Error("Score too large");
  scores.push(readScore(bytes.toString("utf8")));
}
if (new Set(scores.map(s => s.commandId)).size !== scores.length) throw new Error("Repeated performance ID");
const clock = parse("ClockRules", island.clock);
const result = await build({
  configFile: false, publicDir: false, logLevel: "warn",
  build: { write: false, target: "es2024", lib: { entry: join(import.meta.dirname, "standalone.ts"), formats: ["iife"], name: "Songbook" } },
});
const outputs = (Array.isArray(result) ? result : [result]).flatMap(r => "output" in r ? r.output : []);
if (outputs.length !== 1 || outputs[0]?.type !== "chunk") throw new Error("Expected one self-contained player");
const code = outputs[0].code;
if (/<\/script/i.test(code)) throw new Error("Unsafe inline script");
const hash = createHash("sha256").update(code).digest("base64");
const style = await Promise.all(["ui", "songbook"].map(name => readFile(join(import.meta.dirname, "../src/scene/dev/" + name + ".css"), "utf8")));
// A title can contain HTML, including script end tags. Scores are inert data.
const data = JSON.stringify({ clock, scores }).replaceAll("<", "\\u003c");
// Only the bundled player can run. Its Ajv compiler uses Function for
// the fixed, generated contracts. File contents are never compiled.
const html = `<!doctype html>
<html lang="en" data-light="night">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'sha256-${hash}' 'unsafe-eval'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>${esc(title)}</title>
<style>
${style.join("\n")}
body{margin:0;background:#193736;color:var(--ink);font:500 16px var(--plain)}
main{height:100dvh;display:grid;align-content:center;justify-items:center;text-align:center}
main h1{font:700 34px var(--voice);margin:0}
main button{background:var(--glow);color:var(--on-glow);font:700 17px var(--plain);padding:.65em 1em;border:0;cursor:pointer}
</style>
<main><h1>${esc(title)}</h1><p>${scores.length} ${scores.length === 1 ? "performance" : "performances"} from ${esc(island.name)}</p><button type="button">Open Songbook</button></main>
<script type="application/json" id="collection">${data}</script>
<script>${code}</script></html>`;
await writeFile(output, html, { flag: "wx" });
console.log(`Saved ${scores.length} performances in a standalone Songbook.`);
