// Asset pipeline: assets/source/** (editable, procedural voxel sources) →
// assets/runtime/** (optimized GLB, AssetManifest, the starting block world).
//
// The block world export also reads and extends the scenery id ledger,
// assets/source/terrain/scenery-ids.json (scenery-ids.ts): a build writes it back, and --check
// fails if the export would change it, like any other drift.
//
//   pnpm --filter @symbios/web assets          rebuild everything
//   pnpm --filter @symbios/web assets:check    fail if runtime exports drift from sources
//   ... assets -- --only world                   the block world export only (world/*.blocks.json.gz)
//   ... assets -- --only prop.a,prop.b           those assets only, merged into the existing manifest
//
// Output is deterministic, so --check can run in CI next to `make check-gen`. The block world file is
// compared by its uncompressed JSON, not its gz bytes: those depend on the deflate implementation.
// (island-blocks.test.ts makes the same comparison, so `make test` catches a stale export too.)
import { mkdirSync, readFileSync, readdirSync, writeFileSync, existsSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { gunzipSync, gzipSync } from "node:zlib";
import { type AssetManifest, decodeWet, parse, parseJSON } from "@symbios/contracts";
import type { AssetSource } from "../voxel/asset.ts";
import { islandPalette } from "../voxel/palette.ts";
import { compileAsset } from "./compile.ts";
import { type TerrainSource, validateTerrain, validateTerrainAssets } from "./island-authoring.ts";
import { applyGeology } from "./geology.ts";
import { convertIsland, type StampWrites } from "./island-blocks.ts";
import { islandStamps } from "./island-stamps.ts";
import { assignSceneryIds, formatSceneryLedger, parseSceneryLedger } from "./scenery-ids.ts";

export const MANIFEST_VERSION = "2.0.0";

const repo = fileURLToPath(new URL("../../../../../", import.meta.url));
const sourceRoot = join(repo, "assets/source");
const runtimeRoot = join(repo, "assets/runtime");
const sceneryLedger = "assets/source/terrain/scenery-ids.json";
const check = process.argv.includes("--check");
const only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : undefined;
// --only world rebuilds the block world export without compiling the asset catalog.
const catalogKept = only === "world";
const onlyIds = only && !catalogKept ? new Set(only.split(",")) : undefined;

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
// `plain` is what --check compares for a gzip output: the uncompressed bytes.
const plains = new Map<string, Uint8Array>();
const emit = (repoRelative: string, bytes: Uint8Array, plain?: Uint8Array) => {
  outputs.set(repoRelative, bytes);
  if (plain) plains.set(repoRelative, plain);
};
const text = (s: string) => new TextEncoder().encode(s);
// gzip writes the platform into its header (and may write a time). Clear both, so the bytes are
// the same on every machine: MTIME (bytes 4-7) is 0 and OS (byte 9) is 0xff, "unknown".
const gzip = (bytes: Uint8Array) => {
  const out = gzipSync(bytes, { level: 9 });
  out.fill(0, 4, 8);
  out[9] = 0xff;
  return out;
};

const definitions: AssetManifest["assets"] = [];
const rows: string[] = [];
const assetFiles = catalogKept ? [] : walk(sourceRoot, ".asset.ts").filter((f) => !onlyIds || onlyIds.has(f.slice(f.lastIndexOf("/") + 1, -".asset.ts".length)));
if (onlyIds && assetFiles.length !== onlyIds.size) throw new Error(`--only: no source for ${[...onlyIds].filter((id) => !assetFiles.some((f) => f.endsWith(`/${id}.asset.ts`))).join(", ")}`);
for (const file of assetFiles) {
  const mod = (await import(pathToFileURL(file).href)) as { default: AssetSource };
  const src = mod.default;
  const sourcePath = relative(repo, file).split("\\").join("/");
  const runtimePath = sourcePath.replace(/^assets\/source\//, "assets/runtime/").replace(/\.asset\.ts$/, ".glb");
  const t0 = performance.now();
  const compiled = compileAsset(src, islandPalette, sourcePath, runtimePath, world.blocks.voxelMeters);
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
  if (current.voxelSizeMeters !== world.blocks.voxelMeters) throw new Error("Cannot combine assets baked with different voxel sizes. Run a full asset build.");
  definitions.push(...current.assets.filter((a) => !onlyIds.has(a.assetId)));
}
definitions.sort((a, b) => (a.assetId < b.assetId ? -1 : 1));
const manifest = catalogKept ? readCatalog() : parse("AssetManifest", {
  manifestVersion: MANIFEST_VERSION,
  voxelSizeMeters: world.blocks.voxelMeters,
  paletteId: islandPalette.id,
  assets: definitions,
});
if (!catalogKept) emit("assets/runtime/manifest.json", text(`${JSON.stringify(manifest, null, 2)}\n`));

// The island heightfield is an offline authoring input (island-authoring.ts); only its block world is written.
for (const file of walk(sourceRoot, ".terrain.ts")) {
  const mod = (await import(pathToFileURL(file).href)) as { default: TerrainSource };
  const terrain = validateTerrain(mod.default.build());
  validateTerrainAssets(terrain, world, manifest);
  // A partial catalog update only checks that the authoring still resolves against the new catalog.
  if (onlyIds) continue;
  const out = relative(repo, file).split("\\").join("/").replace(/^assets\/source\/terrain\//, "assets/runtime/world/").replace(/\.terrain\.ts$/, ".blocks.json.gz");
  // The starting block world (ADR 0012). It must validate and verify before it is written.
  const t0 = performance.now();
  const { entities } = JSON.parse(readFileSync(join(repo, "worlds/island/entities.json"), "utf8"));
  const seed = entities.map((e: unknown) => parse("Entity", e));
  // One ledger numbers the props of one terrain.
  if (outputs.has(sceneryLedger)) throw new Error(`${sceneryLedger} serves one terrain source, and there are several`);
  const ledger = parseSceneryLedger(readFileSync(join(repo, sceneryLedger), "utf8"));
  const stamps = islandStamps(terrain);
  let writes: StampWrites[] = [];
  const blocks = applyGeology(convertIsland(terrain, world, seed, ledger, stamps, (w) => (writes = w)), world, manifest, seed);
  const ms = performance.now() - t0;
  const json = text(JSON.stringify(blocks));
  const gz = gzip(json);
  emit(out, gz, json);
  // The ledger this export leaves: assigning over the exported props, in id order, gives each its
  // id again, and adds the keys new in this export.
  const issued = assignSceneryIds(blocks.props, ledger);
  if (issued.ids.some((id, i) => id !== blocks.props[i]!.id)) throw new Error(`${out}: the props' scenery ids disagree with ${sceneryLedger}`);
  emit(sceneryLedger, text(formatSceneryLedger(issued.ledger)));
  let wet = 0;
  for (const c of blocks.chunks) if (c.wet !== undefined) for (let b of decodeWet(c.wet)) for (; b; b &= b - 1) wet++;
  const { size, chunkSize } = blocks.volume;
  const omitted = (size.x / chunkSize) * (size.y / chunkSize) * (size.z / chunkSize) - blocks.chunks.length;
  rows.push(
    `${`world ${blocks.worldId}`.padEnd(28)} ${`${blocks.chunks.length} chunks`.padEnd(12)} ${omitted} omitted, ${wet} wet, ${blocks.water.length} bodies, ${blocks.plants.length} plants, ${json.byteLength} B json, ${gz.byteLength} B gz, ${ms.toFixed(0)} ms`,
  );
  // The blocks the cover rule left out of each stamp (stampTemplates), for the look to check.
  stamps.forEach((s, i) => {
    const { kept, left } = writes[i]!;
    if (left.length === 0) return;
    const at = `${s.anchor.x},${s.anchor.y},${s.anchor.z}`;
    rows.push(`  cover rule: ${s.template.id} r${s.rotation} at ${at} leaves out ${left.length} of ${kept.length + left.length} blocks: ${left.map((w) => `${w.x},${w.y},${w.z}`).join(" ")}`);
  });
}

let drift = 0;
// Vite copies the whole runtime directory, including exports whose sources
// were removed. Partial builds have no inventory of the other assets.
if (check && !only && existsSync(runtimeRoot)) {
  for (const file of walk(runtimeRoot, "")) {
    if (!file.endsWith(".glb") && !file.endsWith(".blocks.json.gz")) continue;
    const rel = relative(repo, file).split("\\").join("/");
    if (!outputs.has(rel)) {
      drift++;
      console.error(`orphaned export: ${rel}`);
    }
  }
}
for (const [rel, bytes] of outputs) {
  const abs = join(repo, rel);
  if (check) {
    const plain = plains.get(rel);
    const same = existsSync(abs) && (plain
      ? Buffer.from(gunzipSync(readFileSync(abs))).equals(Buffer.from(plain))
      : Buffer.from(readFileSync(abs)).equals(Buffer.from(bytes)));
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
    console.error(`${drift} file(s) drift from assets/source; remove orphaned exports and run: pnpm --filter @symbios/web assets`);
    process.exit(1);
  }
  console.log(`assets: ${outputs.size} files match their sources`);
} else console.log(`assets: wrote ${outputs.size} files`);
