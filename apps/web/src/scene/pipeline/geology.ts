// Node-only bridge. The build sends four JSON values, never a private wire envelope.
import { execFileSync } from "node:child_process";
import {
  parse, parseJSON, validateGeologySurfaces, validateRules, validateWorld, verifyFingerprints,
  type AssetManifest, type BlockWorld, type Entity, type WorldManifest,
} from "@symbios/contracts";

export function applyGeology(template: BlockWorld, manifest: WorldManifest, catalog: AssetManifest, entities: Entity[]): BlockWorld {
  const rules = parse("WorldManifest", manifest).blocks;
  validateRules(rules);
  validateGeologySurfaces(manifest);
  validateWorld(parse("BlockWorld", template), rules);
  verifyFingerprints(template);
  const values = [manifest, parse("AssetManifest", catalog), template, entities.map((e) => parse("Entity", e))];
  const output = execFileSync("go", ["run", "./cmd/geology"], {
    cwd: new URL("../../../../../", import.meta.url),
    encoding: "utf8",
    maxBuffer: 64 << 20,
    input: values.map((v) => JSON.stringify(v)).join("\n"),
  });
  const world = parseJSON("BlockWorld", output);
  validateWorld(world, rules);
  verifyFingerprints(world);
  return world;
}
