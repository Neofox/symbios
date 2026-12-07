// Asset pipeline: assets/source/** (editable, procedural voxel sources) →
// assets/runtime/** (optimized GLB, terrain JSON, AssetManifest).
//
//   pnpm --filter @symbios/web assets          rebuild everything
//   pnpm --filter @symbios/web assets:check    fail if runtime exports drift from sources
//   ... assets -- --only terrain                 the terrain only (no asset compile, manifest untouched)
//   ... assets -- --only prop.a,prop.b           those assets only, merged into the existing manifest
//
// Output is deterministic, so --check can run in CI next to `make check-gen`.
import { mkdirSync, readFileSync, readdirSync, writeFileSync, existsSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { type AssetManifest, parse, parseJSON } from "@symbios/contracts";
import type { AssetSource } from "../voxel/asset.ts";
import { islandPalette } from "../voxel/palette.ts";
import { compileAsset, VOXEL_SIZE } from "./compile.ts";
import { type TerrainSource, validateTerrain, validateTerrainAssets } from "../terrain/terrain-data.ts";

export const MANIFEST_VERSION = "1.0.0";

const repo = fileURLToPath(new URL("../../../../../", import.meta.url));
const sourceRoot = join(repo, "assets/source");
const runtimeRoot = join(repo, "assets/runtime");
const check = process.argv.includes("--check");
const only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : undefined;
const onlyIds = only && only !== "terrain" ? new Set(only.split(",")) : undefined;

function walk(dir: string, suffix: string): string[] {
  const out: string[] = [];
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) out.push(...walk(p, suffix));
    else if (e.name.endsWith(suffix)) out.push(p);
  }
  return out.sort();
}

const world = parseJSON("WorldManifest", readFileSync(join(repo, "worlds/island/manifest.json"), "utf8"));
if (world.assetManifestVersion !== MANIFEST_VERSION) {
  throw new Error(`WorldManifest.assetManifestVersion is ${world.assetManifestVersion}, but the asset sources build catalog ${MANIFEST_VERSION}`);
}

const outputs = new Map<string, Uint8Array>();
const emit = (repoRelative: string, bytes: Uint8Array) => outputs.set(repoRelative, bytes);
const text = (s: string) => new TextEncoder().encode(s);

const definitions: AssetManifest["assets"] = [];
const rows: string[] = [];
const assetFiles = only === "terrain" ? [] : walk(sourceRoot, ".asset.ts").filter((f) => !onlyIds || onlyIds.has(f.slice(f.lastIndexOf("/") + 1, -".asset.ts".length)));
if (onlyIds && assetFiles.length !== onlyIds.size) throw new Error(`--only: no source for ${[...onlyIds].filter((id) => !assetFiles.some((f) => f.endsWith(`/${id}.asset.ts`))).join(", ")}`);
for (const file of assetFiles) {
  const mod = (await import(pathToFileURL(file).href)) as { default: AssetSource };
  const src = mod.default;
  const sourcePath = relative(repo, file).split("\\").join("/");
  const runtimePath = sourcePath.replace(/^assets\/source\//, "assets/runtime/").replace(/\.asset\.ts$/, ".glb");
  const t0 = performance.now();
  const compiled = compileAsset(src, islandPalette, sourcePath, runtimePath);
  emit(runtimePath, compiled.glb);
  definitions.push(compiled.definition);
  const d = compiled.definition.dimensionsVoxels;
  rows.push(
    `${src.assetId.padEnd(28)} ${`${d.x}x${d.y}x${d.z}`.padEnd(12)} ${String(compiled.stats.voxels).padStart(7)} vox ${String(compiled.stats.triangles).padStart(6)} tri ${String(compiled.glb.byteLength).padStart(7)} B ${(performance.now() - t0).toFixed(0).padStart(4)} ms`,
  );
}
const readCatalog = () => parseJSON("AssetManifest", readFileSync(join(runtimeRoot, "manifest.json"), "utf8"));
if (onlyIds) {
  // Keep every other entry of the committed manifest as it is.
  const current = readCatalog();
  if (current.manifestVersion !== MANIFEST_VERSION) {
    throw new Error(`Cannot merge catalog ${current.manifestVersion} into ${MANIFEST_VERSION} using --only. Run a full asset build.`);
  }
  definitions.push(...current.assets.filter((a) => !onlyIds.has(a.assetId)));
}
definitions.sort((a, b) => (a.assetId < b.assetId ? -1 : 1));
const manifest = only === "terrain" ? readCatalog() : parse("AssetManifest", {
  manifestVersion: MANIFEST_VERSION,
  voxelSizeMeters: VOXEL_SIZE,
  paletteId: islandPalette.id,
  assets: definitions,
});
if (only !== "terrain") emit("assets/runtime/manifest.json", text(`${JSON.stringify(manifest, null, 2)}\n`));

for (const file of onlyIds ? [] : walk(sourceRoot, ".terrain.ts")) {
  const mod = (await import(pathToFileURL(file).href)) as { default: TerrainSource };
  const terrain = validateTerrain(mod.default.build());
  validateTerrainAssets(terrain, world, manifest);
  const out = relative(repo, file).split("\\").join("/").replace(/^assets\/source\//, "assets/runtime/").replace(/\.terrain\.ts$/, ".json");
  emit(out, text(`${JSON.stringify(terrain)}\n`));
  rows.push(`${`terrain ${terrain.terrainId}`.padEnd(28)} ${`${terrain.gridWidth}x${terrain.gridDepth}`.padEnd(12)} cells`);
}

// A partial catalog update must also work with the terrain already installed.
if (onlyIds) {
  for (const file of walk(join(runtimeRoot, "terrain"), ".json")) {
    const terrain = validateTerrain(JSON.parse(readFileSync(file, "utf8")));
    validateTerrainAssets(terrain, world, manifest);
  }
}

let drift = 0;
for (const [rel, bytes] of outputs) {
  const abs = join(repo, rel);
  if (check) {
    const same = existsSync(abs) && Buffer.from(readFileSync(abs)).equals(Buffer.from(bytes));
    if (!same) {
      drift++;
      console.error(`drift: ${rel}`);
    }
  } else {
    mkdirSync(dirname(abs), { recursive: true });
    writeFileSync(abs, bytes);
  }
}
console.log(rows.join("\n"));
if (check) {
  if (drift) {
    console.error(`${drift} runtime file(s) drift from assets/source; run: pnpm --filter @symbios/web assets`);
    process.exit(1);
  }
  console.log(`assets: ${outputs.size} runtime files match their sources`);
} else console.log(`assets: wrote ${outputs.size} files under assets/runtime`);
