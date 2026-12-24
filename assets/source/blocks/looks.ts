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
 * - a motif divides each near top and side of its material in art voxels, the same on every block: the
 *   flush diamond of inlaid masonry, the boards of painted wood and the joints of glazed tiles. The far
 *   level keeps the plain tones;
 * - no per-block noise; lighting detail is baked corner AO only.
 *
 * Building brushes and nine-grid edges (Plan 6), for the building materials of the island's templates
 * (the cottage and the ruins; the rocks are natural stone and keep its strata, like the terrain):
 * - a brush is a tile of 2–4 tones (edges included) that repeats every 3–8 blocks, anchored to world block coordinates
 *   so it runs on across blocks, chunks and regions: rows[by mod h][u mod w], rows[0] the layer where
 *   by mod h is 0, u = bx on ±Z, +Y and −Y faces and bz on ±X faces. Wall brushes are 8 × 7 and roof
 *   brushes 6 × 3, as in the voxel-look study (source/INDEX.csv);
 * - edges are the nine-grid's border tones, chosen per face from the block's neighbours (mesher.ts
 *   edgeRole): on walls the corner (a side face whose neighbour along the wall is not a building block,
 *   so wall ends and the jambs of openings) and the top (no building block above); on roofs the eave
 *   (air directly below) and the ridge (no roof block one layer up beside it). An edge outranks the brush;
 *   corner outranks top and eave outranks ridge;
 * - a floor material (plank) lays its brush flat on near top faces, rows along z (rows[bz mod h][bx mod w])
 *   and over the top edge: a floor is one layer with nothing built above it, so by its layer or its edge
 *   it would be one flat colour;
 * - the brush is near-level detail, like a motif: the far level draws the brush's first tone, the
 *   material's `top` and `side`, and the edges at both levels;
 * - every tone is a ramp tone of the study (study_<ramp>_<n>, assets/source/blocks/study-ramps.json),
 *   and `ramp` holds the lightest and darkest tones drawn, which differ in hue as well as value.
 *
 * Tones are names of the Symbios palette (assets/source/palette.json) or "#rrggbb" literals.
 * Ground materials keep the tones the heightfield terrain was approved with. The other building
 * materials, which the heightfield never drew, use original two-stop ramps whose light and dark ends
 * differ in hue as well as value.
 */

/** A building material's tile pattern: rows of tone-index digits, rows[0] the bottom one. */
export interface BlockBrush {
  readonly tones: readonly string[];
  readonly rows: readonly string[];
}

/** A building material's nine-grid edge tones by role; walls draw corner and top, roofs eave and ridge. */
export interface BlockEdges {
  readonly corner?: string;
  readonly top?: string;
  readonly eave?: string;
  readonly ridge?: string;
}

/** A picture of VOXELS_PER_BLOCK x VOXELS_PER_BLOCK tone-index digits, the top row first, as one sees a wall. */
export interface BlockMotif {
  readonly tones: readonly string[];
  readonly rows: readonly string[];
}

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
  /** Near-level picture on each top and side. */
  readonly motif?: BlockMotif;
  /** Near-level tile pattern of a building material, on every face. */
  readonly brush?: BlockBrush;
  /** Edge tones of a building material, at both levels. */
  readonly edges?: BlockEdges;
  /** Near top faces lay the brush flat, rows along z, instead of drawing the top edge. */
  readonly floor?: true;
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

/** Original two-stop ramps for the built materials without a brush: light end, dark end (hue-shifted). */
const RAMPS = {
  brick: ["#c07a52", "#7d3f33"], // fired orange to oxblood
  iron_mosaic: ["#e19e63", "#474960"], // copper inlay on blue slate
  brick_wall: ["#dc8758", "#873b3c"], // coral firebrick to plum clay
  thatch_roof: ["#efce74", "#926344"], // new straw to russet reeds
  dyed_plank: ["#58a4a1", "#395077"], // lagoon green to indigo
  felt: ["#f6eedd", "#b3968a"], // cream fleece to warm taupe
  dyed_felt: ["#7fa6d0", "#44558c"], // cornflower to indigo
  thatch: ["#d2bc72", "#7f6a4a"], // straw to weathered brown
} as const satisfies Record<string, readonly [string, string]>;

const built = (r: readonly [string, string]): BlockLookSource => ({ top: [r[0]], side: [r[0], r[1]], ramp: r });

/** An inlay flush with its backing. */
const DIAMOND = ["11100111", "11000011", "10011001", "00100100", "00100100", "10011001", "11000011", "11100111"];
/** Two boards, with a groove under each. */
const BOARDS = ["00000000", "00000000", "00000000", "11111111", "00000000", "00000000", "00000000", "11111111"];
/** One tile with a joint around it on two sides, which its neighbours complete, and a glint of its glaze. */
const TILE = ["10000000", "10220000", "10200000", "10000000", "10000000", "10000000", "10000000", "11111111"];

/**
 * The six colours of the dye pots, on wood, felt and tile. Somebody paints pictures with these blocks. So
 * each is one plain colour on every side, with no bands, and a block of one colour stands off a block of any
 * other in lightness as well as in hue, which is what is left of a colour in the evening. The wood shows its
 * boards, the tile its joints and its shine, and the felt nothing at all.
 */
const painted = (paint: string, groove: string): BlockLookSource => ({ top: [paint], side: [paint], ramp: [paint, groove], motif: { tones: [paint, groove], rows: BOARDS } });
const dyed = (wool: string, fold: string): BlockLookSource => ({ top: [wool], side: [wool], ramp: [wool, fold] });
const tile = (glaze: string, joint: string, glint: string): BlockLookSource => ({ top: [glaze], side: [glaze], ramp: [glaze, joint], motif: { tones: [glaze, joint, glint], rows: TILE } });

/**
 * A brushed building material: the brush near, its first tone far (top and side), the edges at both
 * levels, and the ramp ends, its lightest and darkest tones drawn.
 */
const brushed = (brush: BlockBrush, edges: BlockEdges, ramp: readonly [string, string]): BlockLookSource => ({
  top: [brush.tones[0]!],
  side: [brush.tones[0]!],
  ramp,
  brush,
  edges,
});

// The template materials' brushes, each an original layout in the study's tones. Rows are listed
// bottom first (rows[0] is the layer where by mod h is 0). The timber frame (log posts, the ends of plank
// walls) shares one post tone, study_wood_13; the jambs and sills of wattle openings are a light trim, so
// only the frame is dark.
const POST = "study_wood_13"; // #5a3d2d: the wood ramp's warm dark brown

/**
 * Cottage infill: pale daub (study clay ramp, cream end) with a few warmer and worn patches, and limewashed
 * grey jambs and sills round its openings.
 */
const WATTLE_WALL = brushed(
  {
    tones: ["study_clay_6", "study_clay_7", "study_clay_8"], // #dccaa3 daub, #d0b884 warm, #c1a975 worn
    rows: ["00000220", "00000000", "11000000", "00000100", "00000000", "00110002", "00000000"],
  },
  { corner: "study_clay_5", top: "study_clay_5" }, // #979492 limewashed jambs and sills
  ["study_clay_6", "study_clay_5"],
);

/** Cottage frame: dark olive timber with lighter grain runs (study wood ramp, dark end). */
const LOG = brushed(
  {
    tones: ["study_wood_8", "study_wood_7"], // #4e442f, #65573a
    rows: ["00011100", "00000000", "11000001", "00000000", "00000110", "00000000", "00110000"],
  },
  { corner: POST, top: "study_wood_7" },
  ["study_wood_7", POST],
);

/**
 * Cottage floor and gables: boards two blocks wide, each with one butt joint at its own height; vertical on
 * walls and laid along z on the floor.
 */
const PLANK: BlockLookSource = { ...brushed(
  {
    tones: ["study_wood_1", "study_wood_2", "study_wood_3"], // #a59465, #958455, #86764a joint
    rows: ["00110011", "22110011", "00110022", "00110011", "00220011", "00110011", "00112211"],
  },
  { corner: POST, top: "study_wood_2" },
  ["study_wood_1", POST],
), floor: true };

/** Cottage plinth and ruin rubble: grey cobbles with blue-grey ones set two blocks long. */
const COBBLE = brushed(
  {
    tones: ["study_rock_3", "study_stone_5"], // #82807b, #676d74
    rows: ["00110000", "00000011", "01100000", "00001100", "10000001", "00011000", "00000110"],
  },
  { corner: "study_stone_10", top: "study_rock_4" }, // #644f46 brown-grey ends, #918d86 lit tops
  ["study_rock_4", "study_stone_10"],
);

/** Ruin dressing: khaki ashlar (study stone ramp, khaki stones) with lighter stones and one weathered brown-grey. */
const CUT_STONE = brushed(
  {
    tones: ["study_stone_13", "study_stone_14", "study_stone_11"], // #9b8f6d, #a69c7f, #69534a
    rows: ["00000110", "00000000", "10000001", "00000000", "00110000", "00000000", "00000200"],
  },
  { corner: "study_stone_12", top: "study_stone_14" }, // #8e8260 darker quoins, #a69c7f cap
  ["study_stone_14", "study_stone_11"],
);

/**
 * Ruin walling: coursed blue-grey rubble with darker and brown-grey stones. A broken wall one block
 * thick has a corner at every step of its top, so its ends draw the brush's own darker blue-grey,
 * close to the field, and its lit broken top carries the outline; four tones in all.
 */
const STONE_WALL = brushed(
  {
    tones: ["study_stone_5", "study_stone_4", "study_stone_11"], // #676d74, #575e67, #69534a
    rows: ["11100000", "00000222", "00110000", "20000011", "00022200", "11000000", "00001100"],
  },
  { corner: "study_stone_4", top: "study_rock_4" }, // #575e67, #918d86
  ["study_rock_4", "study_stone_11"],
);

/**
 * Cottage roof: muted terracotta courses (study clay ramp, rust end), every third one darker, a few
 * darker tiles between; a dark eave and a pale ridge cap (the clay ramp's cream end) so both lines read.
 */
const CLAY_TILE = brushed(
  {
    tones: ["study_clay_10", "study_clay_11"], // #864e31, #7a452a
    rows: ["000100", "111111", "010000"],
  },
  { eave: "study_clay_13", ridge: "study_clay_9" }, // #592e18, #b5a37b
  ["study_clay_9", "study_clay_13"],
);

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
  // Dark earth, with a row of old straw over every other one, so that even a heap of four blocks shows both.
  compost: { top: ["#3f3026", "#6a5231"], side: ["#4a3826", "#33271f"], patchSeed: 58, pattern: "rows", farTop: "#4b3927" },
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
  iron_mosaic: { ...built(RAMPS.iron_mosaic), motif: { tones: RAMPS.iron_mosaic, rows: DIAMOND } },
  ore: { top: ["ore.iron"], side: ["ore.iron", "ore.iron_dark"] },
  path: { top: ["path.mid"], side: SOIL },
  tilled_soil: { top: ["soil.tilled", "soil.wet"], side: SOIL, pattern: "rows", farTop: "soil.tilled_dark" },
  pond_bed: { top: ["soil.wet", "sand.wet"], side: STRATA, patchSeed: 47 },
  plank: PLANK,
  log: LOG,
  cobble: COBBLE,
  cut_stone: CUT_STONE,
  brick: built(RAMPS.brick),
  clay_tile: CLAY_TILE,
  thatch: built(RAMPS.thatch),
  brick_wall: built(RAMPS.brick_wall),
  stone_wall: STONE_WALL,
  thatch_roof: built(RAMPS.thatch_roof),
  wattle_wall: WATTLE_WALL,
  dyed_plank: built(RAMPS.dyed_plank),
  yellow_tile: tile("#f5c945", "#c98a2f", "#ffe9a0"),
  felt: built(RAMPS.felt),
  dyed_felt: built(RAMPS.dyed_felt),
  red_plank: painted("#bd463b", "#8d3339"),
  red_felt: dyed("#c55a5c", "#7f3350"),
  red_tile: tile("#d63a30", "#8f2642", "#f7a184"),
  blue_plank: painted("#30568c", "#2b3f74"),
  blue_felt: dyed("#4166a8", "#34407f"),
  blue_tile: tile("#204ea2", "#232f70", "#7fb4ea"),
  yellow_plank: painted("#e4b645", "#c08338"),
  yellow_felt: dyed("#ecc968", "#b98443"),
  green_plank: painted("#5a9652", "#3b7252"),
  green_felt: dyed("#78b069", "#3f7a62"),
  green_tile: tile("#2f9a62", "#1c6460", "#a0e6b0"),
  black_plank: painted("#3a363f", "#26262f"),
  black_felt: dyed("#403d49", "#23283a"),
  black_tile: { ...tile("#25252e", "#524e5c", "#7d86a0"), ramp: ["#524e5c", "#25252e"] },
  white_plank: painted("#ece7dc", "#c4bebf"),
  white_felt: dyed("#f1f0ee", "#b4bacb"),
  white_tile: tile("#f8f8f4", "#b9c6d2", "#ffffff"),
};
