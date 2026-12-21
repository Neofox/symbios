// The cottage (plan 6): the creature's home from day one, of ordinary blocks it can repair, extend or
// take apart, standing on the cabin's footprint with the door, windows, bed, table and lantern placed
// as objects.
//
// Style, from the voxel-look study (BRIEF.md "Props and architecture", analysis/style-guide.md §5,
// analysis/genesis-tuning.md §2C, analysis/geometry-water-light.md §1, and the brush sizes listed in
// source/INDEX.csv; nothing in models/ or source/qb/ was opened):
// - buildings are blocks at one voxel per block, with fixtures and furniture as separate objects;
// - the wall grammar: tiling wall panels between corner posts, under a top plate round the whole
//   perimeter. A side wall's panel is one 8 × 7 wall brush (8 between the posts, 7 from the floor to
//   the plate);
// - the roof grammar: stepped rows, each one block in and one up, overhanging the walls by one block
//   on all four sides, with eave and ridge lines that read. Each slope has six rows, two courses of the
//   6 × 3 roof brush;
// - door and windows are inset fixtures in wall gaps of their own size, under timber lintels.
//
// Materials, all existing building materials (no new one), one role each:
// - log: the frame, that is, corner posts, top plate and lintels (the wood ramp's dark, cool end);
// - wattle_wall: the infill panels, the dominant pale mass;
// - cobble: the plinth course, which lifts the walls off the ground;
// - plank: the floor and the boarded gables;
// - clay_tile: the roof, the study's muted terracotta and the cottage's accent.
// Every one is diggable and placeable and yields its own block, so the creature can take any block out
// and put it back as it was.
//
// Frame: x across (8), z deep (10), y up from the first layer above the ground; (0, 0, 0) is the
// footprint's minimum corner. The roof's overhang ring lies outside the footprint, at x −1 and 8 and z −1
// and 10. The door is in the −Z wall, so stamp the cottage at rotation 0: −Z then faces spawn, as the
// cabin's door did (the cabin's quarter turn 2 turned its +Z front to −Z).
//
// Plan at the floor (P corner post, W wall, D door, w window gap at y 3–5, B bed, T table, L lantern),
// x 0–7 left to right:
//
//   z 9   P W W w w W W P
//   z 8   W L . . . B B W
//   z 7   W . . . . B B W
//   z 6   W . . . . B B W
//   z 5   w T T T . . . w
//   z 4   w T T T . . . w
//   z 3   W T T T . . . W
//   z 2   W . . . . . . W
//   z 1   W . . . . . . W
//   z 0   P W W D D W W P
//
// Section through x 1 (R roof, = top plate, | wall, c cobble plinth, p plank floor), z −1 to 10 left
// to right; the eaves are the roof blocks at z −1 and 10, with open air under them:
//
//   y 14              R R
//   y 13            R R R R
//   y 12          R R . . R R
//   y 11        R R . . . . R R
//   y 10      R R . . . . . . R R
//   y  9    R R . . . . . . . . R R
//   y  8      = . . . . . . . . =
//   y 1–7     | . . . . . . . . |
//   y  0      c p p p p p p p p c
//
// On the gable walls (x 0 and 7) the gable fills the triangle between the plate and the roof.
import { draft, finish, type BlockTemplate, type TemplateObject } from "./template.ts";

type Size = BlockTemplate["size"];

/**
 * structure.cabin.small's footprint, 8 × 10 (the catalog's, as it stood on 21 December 2026, before plan 6
 * deleted the cabin), and the cottage's own height: plinth, seven wall courses, the plate and six roof rows.
 */
export const COTTAGE: Readonly<Size> = { w: 8, h: 15, d: 10 };

/** The material of each part. */
export const COTTAGE_MATERIALS = {
  plinth: "cobble",
  floor: "plank",
  frame: "log",
  panel: "wattle_wall",
  gable: "plank",
  roof: "clay_tile",
} as const;

/** The roof's overhang past the walls on every side. */
const OVER = 1;
/** The top plate's layer: the floor at y 0, then seven wall courses. */
const PLATE = 8;

/**
 * A fixture standing in a wall gap of its own box: its place cell (the box's minimum corner), its width
 * along the wall and height, and its quarter turn. The sizes are the catalog boxes Task 1 gave the door
 * (2 × 6 × 1, from 16 × 45 × 8 voxels) and the window (2 × 3 × 1); a quarter turn lays the width along z.
 */
interface Opening extends TemplateObject {
  width: number;
  height: number;
}
/** The door faces out at rotation 2 (its ring pull is on +Z at 0); a window's exterior sill is on +Z at 0. */
const DOOR: Opening = { itemType: "furniture.door", x: 3, y: 1, z: 0, rotation: 2, width: 2, height: 6 };
/** Sorted by x, then z: the −X wall, the +Z wall, the +X wall. Sills at y 2, lintels at y 6. */
const WINDOWS: Opening[] = [
  { itemType: "furniture.window", x: 0, y: 3, z: 4, rotation: 3, width: 2, height: 3 },
  { itemType: "furniture.window", x: 3, y: 3, z: 9, rotation: 0, width: 2, height: 3 },
  { itemType: "furniture.window", x: 7, y: 3, z: 4, rotation: 1, width: 2, height: 3 },
];
/** The bed's headboard is at −Z at rotation 0, so a half turn sets its head against the +Z wall. */
const FURNITURE: TemplateObject[] = [
  { itemType: "furniture.bed", x: 5, y: 1, z: 6, rotation: 2 },
  { itemType: "furniture.table", x: 1, y: 1, z: 3, rotation: 0 },
  { itemType: "furniture.lantern", x: 1, y: 1, z: 8, rotation: 0 },
];

/** The cottage, its objects in the opening order: the door, the windows by x then z, the bed, the table, the lantern. */
export function cottage(): BlockTemplate {
  const { w, h, d } = COTTAGE;
  const M = COTTAGE_MATERIALS;
  // Drawn on a grid padded by the overhang, then shifted back so (0, 0, 0) is the footprint's corner.
  const t = draft({ w: w + 2 * OVER, h, d: d + 2 * OVER });
  const put = (x: number, y: number, z: number, m: string | undefined) => t.set(x + OVER, y, z + OVER, m);
  const get = (x: number, y: number, z: number) => t.get(x + OVER, y, z + OVER);
  const wall = (x: number, z: number) => x === 0 || x === w - 1 || z === 0 || z === d - 1;
  const corner = (x: number, z: number) => (x === 0 || x === w - 1) && (z === 0 || z === d - 1);

  // The plinth under the walls and the floor inside, then the walls: corner posts and panels up to the plate.
  for (let z = 0; z < d; z++)
    for (let x = 0; x < w; x++) {
      if (!wall(x, z)) {
        put(x, 0, z, M.floor);
        continue;
      }
      put(x, 0, z, M.plinth);
      for (let y = 1; y <= PLATE; y++) put(x, y, z, y === PLATE || corner(x, z) ? M.frame : M.panel);
    }

  // Gaps for the door and the windows, each under a lintel.
  for (const o of [DOOR, ...WINDOWS]) {
    const [dx, dz] = o.rotation % 2 === 0 ? [1, 0] : [0, 1];
    for (let i = 0; i < o.width; i++) {
      const [x, z] = [o.x + dx * i, o.z + dz * i];
      for (let y = o.y; y < o.y + o.height; y++) put(x, y, z, undefined);
      put(x, o.y + o.height, z, M.frame);
    }
  }

  // The roof: row k lies k blocks in from each eave and k above the plate, two blocks deep on each slope,
  // so each row rests on the one below; it runs the whole length, one block past each gable wall.
  const rows = (d + 2 * OVER) / 2;
  for (let k = 0; k < rows; k++)
    for (let x = -OVER; x < w + OVER; x++) for (const z of [k - OVER, k - OVER + 1, d - 1 + OVER - k, d - 2 + OVER - k]) put(x, PLATE + 1 + k, z, M.roof);

  // The gables: the two side walls carried up from the plate to the roof.
  for (const x of [0, w - 1])
    for (let z = 1; z < d - 1; z++) for (let y = PLATE + 1; get(x, y, z) === undefined; y++) put(x, y, z, M.gable);

  const built = finish("cottage", t);
  return {
    id: built.id,
    size: { ...COTTAGE },
    cells: built.cells.map(c => ({ ...c, x: c.x - OVER, z: c.z - OVER })),
    objects: [DOOR, ...WINDOWS, ...FURNITURE].map(({ itemType, x, y, z, rotation }) => ({ itemType, x, y, z, rotation })),
  };
}
