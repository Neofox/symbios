// The island's block templates (plan 6): the cottage on the yard and the ruins and large rocks the terrain
// places where their props stood. islandStamps turns the terrain's stamp placements into world stamps;
// convertIsland stamps them, and tools/island-sync.ts protects the rocks' columns and places the
// cottage's furniture from the same list.
import manifestFile from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { cottage } from "../../../../../assets/source/terrain/templates/cottage.ts";
import { boulder, seaStack } from "../../../../../assets/source/terrain/templates/rocks.ts";
import { ruinedArch, ruinWall, stoneAltar, watchtower } from "../../../../../assets/source/terrain/templates/ruins.ts";
import { stampCells, type BlockTemplate, type Rotation, type Stamp } from "../../../../../assets/source/terrain/templates/template.ts";
import type { StampTemplate, TerrainData } from "./island-authoring.ts";

const TEMPLATES: Readonly<Record<StampTemplate, (seed: number) => BlockTemplate>> = {
  cottage: () => cottage(),
  ruin_wall: ruinWall,
  watchtower,
  ruined_arch: ruinedArch,
  stone_altar: stoneAltar,
  boulder,
  sea_stack: seaStack,
};

/**
 * The material that fills a stamped column below its base layer down to the ground, so nothing floats
 * where the ground falls away under the footprint: the rocks stand on their own stone, the ruins on
 * rubble walling and the cottage on its cobble plinth.
 */
const FOUNDATION: Readonly<Record<StampTemplate, string>> = {
  cottage: "cobble",
  ruin_wall: "stone_wall",
  watchtower: "stone_wall",
  ruined_arch: "stone_wall",
  stone_altar: "stone_wall",
  boulder: "stone",
  sea_stack: "stone",
};

/** The rocks: natural stone whose columns geology must leave alone (manifest geology.protected). */
export const ROCK_TEMPLATES: readonly string[] = ["boulder", "sea_stack"];

/** The volume of the island's block world. */
const volume = manifestFile.blocks.volume;

/**
 * Each terrain stamp as a world stamp. Its anchor is the minimum corner of its turned footprint, centred
 * on the pivot as internal/world/blocknav.go's assetBox centres a prop's, on the layer above the pivot's
 * ground, where the prop it replaces stood.
 */
export function islandStamps(t: TerrainData): Stamp[] {
  const bm = volume.blockMeters;
  return t.stamps.map((s) => {
    const template = TEMPLATES[s.template](s.seed);
    const rotation = s.rotation as Rotation;
    const [fw, fd] = rotation % 2 ? [template.size.d, template.size.w] : [template.size.w, template.size.d];
    const cx = Math.floor((s.x - t.origin.x) / t.cellSizeMeters);
    const cz = Math.floor((s.z - t.origin.z) / t.cellSizeMeters);
    if (cx < 0 || cz < 0 || cx >= t.gridWidth || cz >= t.gridDepth) throw new Error(`island stamps: ${s.template} at ${s.x},${s.z} is outside the terrain`);
    const ground = t.origin.y + t.heights[cz * t.gridWidth + cx]! * t.heightStepMeters;
    const anchor = {
      x: Math.floor((s.x - volume.origin.x) / bm - fw / 2 + 0.5),
      y: (ground - volume.origin.y) / bm,
      z: Math.floor((s.z - volume.origin.z) / bm - fd / 2 + 0.5),
    };
    if (!Number.isInteger(anchor.y)) throw new Error(`island stamps: ${s.template} at ${s.x},${s.z} stands at ${ground} m, not on a block face`);
    return { template, anchor, rotation, foundation: FOUNDATION[s.template] };
  });
}

/** A box of world blocks, both corners inclusive. */
export interface StampBox {
  min: { x: number; y: number; z: number };
  max: { x: number; y: number; z: number };
}

/**
 * The columns a stamp writes, from the volume's floor to its highest cell: the x and z extent of its cells
 * (the cottage's eaves overhang its footprint), which holds every foundation block too.
 */
export function stampBox(s: Stamp): StampBox {
  const cells = stampCells(s);
  if (cells.length === 0) throw new Error(`island stamps: template ${s.template.id} has no cells`);
  const min = { x: Infinity, y: 0, z: Infinity };
  const max = { x: -Infinity, y: -Infinity, z: -Infinity };
  for (const c of cells) {
    min.x = Math.min(min.x, c.x);
    min.z = Math.min(min.z, c.z);
    max.x = Math.max(max.x, c.x);
    max.y = Math.max(max.y, c.y);
    max.z = Math.max(max.z, c.z);
  }
  return { min, max };
}

/**
 * A rock's geology.protected box: its whole turned footprint, from bedrock to its top layer, as its prop's
 * footprint kept geology off those columns before.
 */
export function rockProtection(s: Stamp): StampBox {
  const [fw, fd] = s.rotation % 2 ? [s.template.size.d, s.template.size.w] : [s.template.size.w, s.template.size.d];
  return {
    min: { x: s.anchor.x, y: 0, z: s.anchor.z },
    max: { x: s.anchor.x + fw - 1, y: s.anchor.y + s.template.size.h - 1, z: s.anchor.z + fd - 1 },
  };
}
