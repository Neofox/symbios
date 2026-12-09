// Node only (tests and offline tools): reads the committed starting-world export. The browser
// loads the same bytes through recorded-blocks.ts, and only in replay mode.
import { readFileSync } from "node:fs";
import { gunzipSync } from "node:zlib";
import { parse, type BlockRules, type BlockWorld } from "@symbios/contracts";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { Ground } from "../blocks/ground.ts";
import { BlockStore } from "../blocks/store.ts";

export const ISLAND_EXPORT = new URL("../../../../../assets/runtime/world/island.blocks.json.gz", import.meta.url);

/** The island's block rules, from its world manifest. */
export function islandRules(): BlockRules {
  return parse("WorldManifest", islandManifest).blocks;
}

/** The frozen starting-world export, contract-validated. It carries no epoch. */
export function readIslandExport(): BlockWorld {
  return parse("BlockWorld", JSON.parse(gunzipSync(readFileSync(ISLAND_EXPORT)).toString("utf8")));
}

export interface IslandBlocks {
  readonly world: BlockWorld;
  readonly rules: BlockRules;
  readonly store: BlockStore;
  readonly ground: Ground;
}

let cached: IslandBlocks | undefined;

/** The export verified into a store and its Ground; built once per process. */
export function islandBlocks(): IslandBlocks {
  if (cached === undefined) {
    const world = readIslandExport();
    const rules = islandRules();
    const store = BlockStore.fromFull(world, rules);
    cached = { world, rules, store, ground: Ground.fromStore(store, rules) };
  }
  return cached;
}
