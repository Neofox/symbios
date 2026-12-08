// Screenshots the asset preview page (src/scene/dev/preview.html) for one or
// more voxel sources, compiled live from assets/source. Prints the stats as
// JSON and exits non-zero if the source fails to compile or render.
//
//   pnpm --filter @symbios/web dev        # in another terminal (127.0.0.1:5173)
//   pnpm --filter @symbios/web preview-asset prop.standing_stone [more ids]
//        [--lod 1|2|4|all] [--time 0.42] [--out apps/web/.captures/preview] [--base http://127.0.0.1:5173]
//
// Headless Chrome through playwright-core: fine for a still image (frame
// times from this page mean nothing; use capture.ts for those).
import { mkdirSync, readdirSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import manifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { parse } from "@symbios/contracts";
import { chromium } from "playwright-core";
import { compileAsset } from "../pipeline/compile.ts";
import type { AssetSource } from "../voxel/asset.ts";
import { islandPalette } from "../voxel/palette.ts";

const args = process.argv.slice(2);
const opt = (name: string, def: string) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? args[i + 1]! : def;
};
const ids = args.filter((a, i) => !a.startsWith("--") && !(i > 0 && args[i - 1]!.startsWith("--")));
if (!ids.length) {
  console.error("usage: preview-asset <assetId> [more ids] [--lod 1|2|4|all] [--time 0.42] [--out dir]");
  process.exit(2);
}
const repo = fileURLToPath(new URL("../../../../../", import.meta.url));
const base = opt("base", "http://127.0.0.1:5173");
const out = join(repo, opt("out", "apps/web/.captures/preview"));
const lod = opt("lod", "1");
const time = opt("time", "0.42");
mkdirSync(out, { recursive: true });

// First the checks the real build makes: Node's type stripping must load the
// source, and the compiled definition must validate as an AssetManifest entry.
function find(dir: string, name: string): string | undefined {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) {
      const hit = find(p, name);
      if (hit) return hit;
    } else if (e.name === name) return p;
  }
  return undefined;
}
const files: string[] = [];
for (const id of ids) {
  const file = find(join(repo, "assets/source"), `${id}.asset.ts`);
  if (!file) {
    console.error(`${id}: no assets/source/**/${id}.asset.ts`);
    process.exit(1);
  }
  files.push(file);
  const src = ((await import(pathToFileURL(file).href)) as { default: AssetSource }).default;
  if (src.assetId !== id) {
    console.error(`${id}: the source's assetId is "${src.assetId}"; it must match the file name`);
    process.exit(1);
  }
  const sourcePath = relative(repo, file).split("\\").join("/");
  const compiled = compileAsset(src, islandPalette, sourcePath, sourcePath.replace(/^assets\/source\//, "assets/runtime/").replace(/\.asset\.ts$/, ".glb"), manifest.blocks.voxelMeters);
  parse("AssetManifest", { manifestVersion: "0.0.0-preview", voxelSizeMeters: manifest.blocks.voxelMeters, paletteId: islandPalette.id, assets: [compiled.definition] });
}

const browser = await chromium.launch({ channel: "chrome", headless: true, args: ["--hide-scrollbars", "--use-angle=metal", "--enable-unsafe-swiftshader"] });
try {
  const page = await browser.newPage({ viewport: { width: 1600, height: 800 }, deviceScaleFactor: 1 });
  const errors: string[] = [];
  page.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text());
  });
  page.on("pageerror", (e) => errors.push(e.message));
  const url = `${base}/src/scene/dev/preview.html?assets=${encodeURIComponent(ids.join(","))}&files=${encodeURIComponent(files.join(","))}&lod=${lod}&time=${time}`;
  await page.goto(url);
  await page.waitForFunction(() => window.previewReady === true || window.previewError !== undefined, undefined, { timeout: 60_000 });
  const failure = await page.evaluate(() => window.previewError);
  const file = join(out, `${ids.join("+")}${lod !== "1" ? `.lod-${lod}` : ""}${time !== "0.42" ? `.t${time}` : ""}.png`);
  await page.screenshot({ path: file });
  if (failure) {
    console.error(failure);
    process.exitCode = 1;
  } else {
    console.log(JSON.stringify({ screenshot: file, assets: await page.evaluate(() => window.previewInfo) }, null, 2));
  }
  if (errors.length) {
    console.error(`console errors:\n${errors.join("\n")}`);
    process.exitCode = 1;
  }
} finally {
  await browser.close();
}
