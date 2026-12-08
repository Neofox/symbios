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
