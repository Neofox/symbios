/**
 * Block looks: the colours of every drawable block material, keyed by the slug of the world
 * manifest's material table (ADR 0012). The block mesher (apps/web/src/scene/blocks/mesher.ts)
 * compiles this table against the manifest's material order.
 *
 * The look grammar (Plan 3):
 * - one flat colour per block top, chosen from at most two tones in broad patches;
 * - sides and undersides in at most two tones, alternating in level bands of BAND_LAYERS block
 *   layers anchored to block y, so strata line up across columns, chunks and regions;
 * - grass-type top blocks carry a lip of LIP_VOXELS art voxels on their exposed sides, drawn as
 *   face colour only (it never adds geometry, so it cannot move feet or collision);
 * - inlaid masonry repeats a flush diamond on near tops and sides, keeping the plain far tones;
 * - no per-block noise; lighting detail is baked corner AO only.
 *
 * Tones are names of the Symbios palette (assets/source/palette.json) or "#rrggbb" literals.
 * Ground materials keep the tones the heightfield terrain was approved with. Building materials,
 * which the heightfield never drew, use original two-stop ramps whose light and dark ends differ
 * in hue as well as value. Nine-grid building brushes are Plan 6.
 */

export interface BlockLookSource {
  /** Top-face tones: a base and an optional alternate. */
  readonly top: readonly [string] | readonly [string, string];
  /** Side and underside tones, alternating every BAND_LAYERS layers of block y. */
  readonly side: readonly [string] | readonly [string, string];
  /** Grass-type tops: the lip tone on exposed sides. */
  readonly lip?: string;
  /** Seed of the broad top patches. The heightfield's seeds, so patches stay where they were approved. */
  readonly patchSeed?: number;
  /** How the two top tones alternate: broad patches (default) or block rows along z (furrows). */
  readonly pattern?: "patches" | "rows";
  /** The far level's top tone, when the near pattern would shimmer at a distance (furrows). */
  readonly farTop?: string;
  /** A building material's ramp ends, light then dark; the hue test reads these. */
  readonly ramp?: readonly [string, string];
  /** Near-level diamond, inlay then backing. */
  readonly diamond?: readonly [string, string];
}

/** Block layers per side band. */
export const BAND_LAYERS = 3;
/** Art voxels per block edge (ADR 0012) and the lip's height in them. */
export const VOXELS_PER_BLOCK = 8;
export const LIP_VOXELS = 2;
/** Top patches: noise period in blocks (about 12 m) and the threshold above which the alternate shows. */
export const PATCH_BLOCKS = 24;
export const PATCH_ALT = 0.6;
/** Brightness at corner-AO level 0..3 (3 = unoccluded), the heightfield's approved curve. */
export const AO_CURVE: readonly [number, number, number, number] = [0.6, 0.76, 0.89, 1];

/** Soil under grass-type tops: the lip sits on this. */
const SOIL: BlockLookSource["side"] = ["dirt.light", "dirt.mid"];
const STRATA: BlockLookSource["side"] = ["stone.mid", "stone.dark"];

/** Original two-stop ramps for built materials: light end, dark end (hue-shifted). */
const RAMPS = {
  plank: ["#a8995f", "#4f4538"], // olive tan to cool umber
  log: ["#8a7449", "#4a3b30"], // warm bark to cool brown
  cobble: ["#8d9196", "#5f5850"], // blue-grey to brown-grey
  cut_stone: ["#b9b6ab", "#6f747c"], // warm ashlar to cool slate
  brick: ["#c07a52", "#7d3f33"], // fired orange to oxblood
  clay_tile: ["#c98d5c", "#874135"], // terracotta to rust
  iron_mosaic: ["#e19e63", "#474960"], // copper inlay on blue slate
  brick_wall: ["#dc8758", "#873b3c"], // coral firebrick to plum clay
  stone_wall: ["#b3bccc", "#57596e"], // pearl granite to blue slate
  thatch_roof: ["#efce74", "#926344"], // new straw to russet reeds
  wattle_wall: ["#e3bf92", "#956449"], // pale daub to willow
  dyed_plank: ["#58a4a1", "#395077"], // lagoon green to indigo
  yellow_tile: ["#ffdc64", "#b25b32"], // saffron glaze to copper
  thatch: ["#d2bc72", "#7f6a4a"], // straw to weathered brown
} as const satisfies Record<string, readonly [string, string]>;

const built = (r: readonly [string, string]): BlockLookSource => ({ top: [r[0]], side: [r[0], r[1]], ramp: r });

export const BLOCK_LOOKS: Readonly<Record<string, BlockLookSource>> = {
  bedrock: { top: ["stone.deep"], side: ["stone.deep"] },
  grass: { top: ["grass.mid", "grass.light"], side: SOIL, lip: "grass.lip", patchSeed: 40 },
  meadow_grass: { top: ["grass.light", "grass.warm"], side: SOIL, lip: "grass.lip", patchSeed: 41 },
  forest_floor: { top: ["forest.floor", "forest.floor_dark"], side: SOIL, lip: "grass.lip", patchSeed: 48 },
  autumn_floor: { top: ["grass.autumn", "leaf.litter_orange"], side: SOIL, lip: "grass.lip", patchSeed: 49 },
  glade_moss: { top: ["glade.moss", "glade.moss_dark"], side: SOIL, lip: "grass.lip", patchSeed: 54 },
  marsh: { top: ["marsh.grass", "marsh.wet"], side: SOIL, lip: "grass.lip", patchSeed: 51 },
  dirt: { top: ["dirt.mid", "dirt.light"], side: SOIL, patchSeed: 43 },
  loam: { top: ["#a56240", "#b5754e"], side: ["#965637", "#744332"], patchSeed: 55 },
  peat: { top: ["#574136", "#644d3a"], side: ["#49382f", "#352d29"], patchSeed: 56 },
  gravel: { top: ["#aba799", "#bcb9a8"], side: ["#8f8e87", "#777b7b"], patchSeed: 57 },
  compost: { top: ["#72504e", "#81574e"], side: ["#5e4040", "#483337"], patchSeed: 58 },
  sand: { top: ["sand.mid", "sand.light"], side: ["sand.dark", "sand.mid"], patchSeed: 42 },
  dune_sand: { top: ["dune.light", "sand.light"], side: ["sand.mid", "sand.dark"], patchSeed: 53 },
  clay: { top: ["clay.mid", "clay.light"], side: ["clay.mid", "clay.dark"], patchSeed: 50 },
  stone: { top: ["stone.mid", "stone.light"], side: STRATA, patchSeed: 45 },
  rock: { top: ["rock.mid", "rock.dark"], side: ["rock.mid", "rock.dark"], patchSeed: 52 },
  grey_clay: { top: ["#98aca9", "#a8bbb7"], side: ["#849693", "#667978"], patchSeed: 59 },
  red_clay: { top: ["#cd714d", "#d8835c"], side: ["#b45c3f", "#943f34"], patchSeed: 60 },
  limestone: { top: ["#ece3bd", "#ded5b2"], side: ["#d7caa7", "#c6b893"], patchSeed: 61 },
  granite: { top: ["#898598", "#9e99a8"], side: ["#79768b", "#605e75"], patchSeed: 62 },
  sandstone: { top: ["#e8bb82", "#dfaa6d"], side: ["#d4a064", "#c08750"], patchSeed: 63 },
  salt: { top: ["#fff6f2"], side: ["#f6e3e2", "#ecc5ca"] },
  sulfur: { top: ["#f9e15c"], side: ["#eed141", "#d6a936"] },
  coal: { top: ["#363945"], side: ["#252836", "#161a26"] },
  iron_ore: { top: ["#ed9055"], side: ["#da7038", "#ba492d"] },
  gemstone: { top: ["#57f4d6"], side: ["#24c6b6", "#12849b"] },
  iron_mosaic: { ...built(RAMPS.iron_mosaic), diamond: RAMPS.iron_mosaic },
  ore: { top: ["ore.iron"], side: ["ore.iron", "ore.iron_dark"] },
  path: { top: ["path.mid"], side: SOIL },
  tilled_soil: { top: ["soil.tilled", "soil.wet"], side: SOIL, pattern: "rows", farTop: "soil.tilled_dark" },
  pond_bed: { top: ["soil.wet", "sand.wet"], side: STRATA, patchSeed: 47 },
  plank: built(RAMPS.plank),
  log: built(RAMPS.log),
  cobble: built(RAMPS.cobble),
  cut_stone: built(RAMPS.cut_stone),
  brick: built(RAMPS.brick),
  clay_tile: built(RAMPS.clay_tile),
  thatch: built(RAMPS.thatch),
  brick_wall: built(RAMPS.brick_wall),
  stone_wall: built(RAMPS.stone_wall),
  thatch_roof: built(RAMPS.thatch_roof),
  wattle_wall: built(RAMPS.wattle_wall),
  dyed_plank: built(RAMPS.dyed_plank),
  yellow_tile: { ...built(RAMPS.yellow_tile), diamond: RAMPS.yellow_tile },
};
