import bench from "../../../../../assets/source/props/prop.potting_bench.asset.ts";
import { compileAsset } from "./compile.ts";
import { islandPalette } from "../voxel/palette.ts";
import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { parseJSON } from "@symbios/contracts";
import { expect, it } from "vitest";

it("refuses to build or check a catalog for an incompatible world", () => {
  const root = mkdtempSync(join(tmpdir(), "symbios-asset-build-"));
  const repo = fileURLToPath(new URL("../../../../../", import.meta.url));
  try {
    // Run the real CLI against a temporary world and an empty asset source directory.
    symlinkSync(join(repo, "apps"), join(root, "apps"), "dir");
    mkdirSync(join(root, "assets/source"), { recursive: true });
    mkdirSync(join(root, "worlds/island"), { recursive: true });
    const worldPath = "worlds/island/manifest.json";
    const world = parseJSON("WorldManifest", readFileSync(join(repo, worldPath), "utf8"));
    const installed = world.assetManifestVersion;
    world.assetManifestVersion = "9.9.9";
    writeFileSync(join(root, worldPath), JSON.stringify(world));
    for (const args of [[], ["--check"]]) {
      const result = spawnSync(process.execPath, [
        "--preserve-symlinks-main", "apps/web/src/scene/pipeline/build-assets.ts", ...args,
      ], { cwd: root, encoding: "utf8" });
      expect(result.status).toBe(1);
      expect(result.stderr).toContain("9.9.9");
      expect(result.stderr).toContain(installed);
    }
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

it("scales geometry and bounds with the catalog voxel edge", () => {
  const bake = (edge: number) => compileAsset(bench, islandPalette, "bench.ts", "bench.glb", edge).definition;
  const fine = bake(0.0625);
  const coarse = bake(0.125);
  expect(coarse.dimensionsVoxels).toEqual(fine.dimensionsVoxels);
  expect(coarse.boundsMeters.max.y).toBe(fine.boundsMeters.max.y * 2);
});

it("keeps every workshop mesh inside its rotated footprint and exports the station variants", () => {
  const repo = fileURLToPath(new URL("../../../../../", import.meta.url));
  const { workshop, blocks } = parseJSON("WorldManifest", readFileSync(join(repo, "worlds/island/manifest.json"), "utf8"));
  const { assets } = parseJSON("AssetManifest", readFileSync(join(repo, "assets/runtime/manifest.json"), "utf8"));
  const stations = new Set(workshop.stations.map(s => s.assetId));
  const held = workshop.tools.map(t => `item.${t.itemType}`);
  const placed = workshop.objects.map(o => o.assetId);
  // One walks through a door and a ladder, under a parasol, and over a rug, a book and all that is found. Every other placed object blocks.
  const climbable = new Set(workshop.objects.filter(o => o.climbable).map(o => o.assetId));
  const finds = placed.filter(id => id.startsWith("curio."));
  const walkThrough = new Set(["furniture.door", "furniture.rug", "furniture.book", "furniture.parasol", ...climbable, ...finds]);
  expect(stations.size).toBe(7);
  expect(finds).toHaveLength(16);
  expect(placed).toHaveLength(63);
  expect([...climbable]).toEqual(["furniture.ladder"]);
  expect(held).toHaveLength(4);
  for (const assetId of [...placed, ...held]) {
    const def = assets.find(a => a.assetId === assetId);
    if (!def?.runtime) throw new Error(`Missing runtime for ${assetId}`);
    const { footprint, blocksNavigation, boundsMeters: { min, max } } = def;
    expect(blocksNavigation, assetId).toBe(placed.includes(assetId) && !walkThrough.has(assetId));
    const rule = workshop.objects.find(o => o.assetId === assetId);
    if (rule) expect(def.category, assetId).toBe(rule.kind);
    expect(min.y, assetId).toBe(0);
    expect(max.y, assetId).toBeGreaterThan(0);
    for (let turn = 0; turn < 4; turn++) {
      const w = turn % 2 ? footprint.depth : footprint.width;
      const d = turn % 2 ? footprint.width : footprint.depth;
      for (const x of [min.x, max.x]) for (const z of [min.z, max.z]) {
        const [rx, rz] = [[x, z], [z, -x], [-x, -z], [-z, x]][turn]!;
        expect(Math.abs(rx!), assetId).toBeLessThanOrEqual(w * blocks.volume.blockMeters / 2);
        expect(Math.abs(rz!), assetId).toBeLessThanOrEqual(d * blocks.volume.blockMeters / 2);
      }
    }
    if (!stations.has(assetId)) continue;
    // Inspect the emitted GLB. Names and extras must survive export for the observer.
    const glb = readFileSync(join(repo, def.runtime.path));
    const { nodes } = JSON.parse(glb.toString("utf8", 20, 20 + glb.readUInt32LE(12)));
    for (const station of ["idle", "working", "ready"]) {
      expect(nodes).toContainEqual(expect.objectContaining({
        name: station, extras: { symbios: { variant: { station } } },
      }));
      expect(nodes).toContainEqual(expect.objectContaining({ name: `${station}__geo`, mesh: expect.any(Number) }));
    }
  }
});
