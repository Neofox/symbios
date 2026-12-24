// The boat that lands now and then: three metres long, its bow (+X) toward the land, its mast down to a short
// one with the striped sail rolled up along the yard. Whoever came in it is never seen. There are oars, two
// crates, a parcel, a coil of rope and a lantern in it, and in the bow stands a board.
//
// The board faces the boat's long side (+Z) and holds as much writing as a sign.
// The keel lies flat on the sand for most of its length.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

const STERN = -22, BOW = 21;
/** The lines of the hull change every three voxels, so that its planks are long. */
const step = (x: number) => Math.max(STERN, Math.min(BOW, Math.floor((x + 1) / 3) * 3));
/** Half its width at the rail, the rail's height and the keel's. */
const beam = (x: number) => (x > 0 ? 11.4 * (1 - (x / 23) ** 2.4) : 11.4 - 3.4 * (x / STERN) ** 3);
const rail = (x: number) => Math.round(11 + (x > 0 ? 4 : 2) * (x / 22) ** 2);
const keel = (x: number) => (x > 12 ? Math.round(((x - 12) / 9) ** 2 * 6) : 0);
/** Half its width at a height: narrow below and nearly upright above. */
function half(x: number, y: number): number {
  const up = Math.min(1, (y - keel(x) + 1) / 7);
  return Math.max(1, beam(x) * (0.55 + 0.45 * Math.sqrt(up)));
}
const inHull = (x: number, y: number, z: number) => x >= STERN && x <= BOW && y >= keel(step(x)) && y <= rail(step(x)) && Math.abs(z + 0.5) <= half(step(x), y);

function hull(ctx: BuildContext): Vol {
  const c = ctx.c;
  const v = new Vol(ctx, [-24, 0, -12], [23, 16, 11]);
  const floor = c("plank.dark"), inside = c("plank.mid"), wood = c("hull.light"), dark = c("hull.dark");
  v.box(STERN, 0, -12, BOW, 15, 11, (x, y, z) => {
    if (!inHull(x, y, z)) return -1;
    const at = step(x), low = y - keel(at), below = rail(at) - y;
    const outer = !inHull(x, y, z - 1) || !inHull(x, y, z + 1) || !inHull(x - 1, y, z) || !inHull(x + 1, y, z) || low === 0;
    const wall = outer || low < 2 || !inHull(x, y, z - 2) || !inHull(x, y, z + 2) || !inHull(x - 2, y, z) || !inHull(x + 2, y, z);
    if (!wall) return low === 2 ? ((z + 12) % 4 < 2 ? inside : floor) : -1;
    if (below === 0) return wood;
    if (!outer) return inside;
    // Dark below, blue planks, and a white one under the rail.
    return low < 2 ? dark : below < 4 ? c("cloth.cream") : c("cloth.blue");
  });
  // The stem, with a ring for the rope that hangs from it.
  v.box(22, 7, -1, 23, 15, 0, dark).box(20, 3, -1, 21, 6, 0, dark).box(22, 5, -1, 22, 6, 0, dark).box(22, 16, -1, 22, 16, 0, wood);
  v.box(23, 13, 1, 23, 13, 1, c("brass.worn"));
  // Two benches.
  for (const x of [-11, 4]) v.box(x, 8, -11, x + 2, 8, 10, (a, y, z) => (inHull(a, y, z - 2) && inHull(a, y, z + 2) ? wood : -1));
  return v;
}

function load(ctx: BuildContext): Vol {
  const c = ctx.c;
  const v = new Vol(ctx, [-24, 3, -12], [23, 25, 11]);
  const crate = (x: number, y: number, z: number, w: number, h: number, d: number) => {
    v.box(x, y, z, x + w - 1, y + h - 1, z + d - 1, (a, b, e) => {
      const edges = Number(a === x || a === x + w - 1) + Number(b === y || b === y + h - 1) + Number(e === z || e === z + d - 1);
      return c(edges > 1 ? "beam.mid" : (b - y) % 3 === 1 ? "plank.mid" : "plank.light");
    });
  };
  // The cargo rises above the rail.
  crate(-20, 3, -8, 8, 11, 8);
  crate(-19, 3, 2, 6, 7, 6);
  // A parcel on the smaller crate, in red cloth with a golden ribbon.
  v.box(-18, 10, 3, -15, 13, 6, c("giant.cap")).box(-17, 10, 3, -16, 13, 6, c("gold.light")).box(-18, 14, 4, -15, 14, 5, c("gold.light"));
  // Something under a cloth, between the mast and the bench.
  v.box(-3, 3, -8, 2, 10, -3, c("coat.linen")).box(-2, 11, -7, 1, 13, -4, c("coat.linen")).box(-3, 9, -8, 2, 9, -3, c("rope.mid"));
  // A coil of rope on the large crate, its end hanging down.
  for (const y of [14, 15, 16]) v.cyl(-16, -4, 3.4, y, y, c(y === 15 ? "straw.dark" : "rope.mid")).cyl(-16, -4, 1.4, y, y, 0);
  v.box(-12, 11, -4, -12, 14, -4, c("rope.mid"));
  // Nothing goes through the planks.
  v.each((x, y, z) => (y > rail(step(x)) || (inHull(x, y, z - 2) && inHull(x, y, z + 2) && inHull(x - 2, y, z)) ? -1 : 0));
  // The lantern hangs from a hook on the stern.
  const iron = c("iron.mid");
  v.box(-22, 12, -1, -21, 24, 0, c("beam.dark")).box(-20, 24, -1, -17, 24, 0, iron).box(-18, 23, -1, -18, 23, 0, iron);
  v.box(-20, 22, -2, -17, 22, 1, iron).box(-20, 17, -2, -17, 17, 1, iron);
  for (const x of [-20, -17]) for (const z of [-2, 1]) v.box(x, 18, z, x, 21, z, iron);
  v.box(-19, 18, -1, -18, 21, 0, c("lantern.glow")).box(-20, 19, -1, -17, 20, 0, c("glass.glow")).box(-19, 19, -2, -18, 20, 1, c("glass.glow"));
  return v;
}

function oars(ctx: BuildContext): Vol {
  const c = ctx.c;
  const v = new Vol(ctx, [-24, 12, -12], [23, 14, 11]);
  for (const z of [8, -9]) {
    v.box(-20, 13, z, 9, 13, z, c("wood.sap")).box(-24, 13, z - 1, -19, 13, z + 1, c("wood.sap")).box(-24, 13, z - 1, -23, 13, z + 1, c("giant.cap"));
    v.box(-1, 12, z, 0, 12, z, c("brass.worn"));
  }
  return v;
}

const MAST = -5;
function rig(ctx: BuildContext): Vol {
  const c = ctx.c;
  const v = new Vol(ctx, [-24, 3, -12], [23, 47, 11]);
  v.box(MAST, 3, -1, MAST + 1, 45, 0, (_, y) => c(y > 43 ? "wood.sap" : "beam.mid"));
  // The yard climbs from the bow to the stern, and the sail is rolled up along it: stripes of red and white.
  for (let i = 0; i < 9; i++) {
    const x = 11 - 4 * i, y = 30 + i;
    v.box(x - 3, y + 3, 1, x, y + 4, 2, c("hull.dark"));
    const stripe = c(i % 2 ? "cloth.cream" : "giant.cap"), full = i > 0 && i < 8;
    v.box(x - 3, y - 1, 0, x, y + 2, 3, stripe);
    if (full) v.box(x - 3, y - 2, 1, x, y - 2, 2, stripe).box(x - 3, y, -1, x, y + 1, 4, stripe);
    if (i % 2) v.box(x - 1, y - 2, 0, x - 1, y + 4, 3, c("rope.mid"));
  }
  // One corner has come loose and hangs down.
  v.box(-24, 32, 1, -21, 36, 2, c("giant.cap")).box(-23, 29, 1, -21, 31, 2, c("giant.cap")).box(-21, 27, 1, -21, 28, 2, c("giant.cap"));
  // The rope that holds the yard, and a pennant.
  v.box(MAST, 38, 1, MAST + 1, 42, 1, c("rope.mid")).box(MAST, 42, -2, MAST + 1, 42, 1, c("rope.mid"));
  v.box(MAST + 2, 44, 0, MAST + 4, 46, 0, c("hive.mid")).box(MAST + 5, 45, 0, MAST + 7, 46, 0, c("hive.mid")).box(MAST, 46, -1, MAST + 1, 47, 0, c("gold.light"));
  return v;
}

/** The board in the bow. The words of a sign take 15 × 10 voxels. */
const BOARD = { x: 7, y: 14 };
function board(ctx: BuildContext): Vol {
  const c = ctx.c;
  const v = new Vol(ctx, [-24, 3, -12], [23, 28, 11]);
  const { x, y } = BOARD;
  for (const post of [x + 2, x + 11]) v.box(post, 5, -1, post + 1, y + 11, 0, c("beam.dark"));
  v.box(x, y, 1, x + 15, y + 11, 1, (_, row) => c((row - y) % 4 === 3 ? "plank.mid" : "plank.light"));
  v.box(x, y + 12, -1, x + 15, y + 12, 2, c("hull.mid"));
  return v;
}

function build(ctx: BuildContext): BuildResult {
  // Let the oars rest in the rail and the posts pierce the deck. A shared
  // cell belongs to only one part so no two faces fight for the same pixel.
  const planks = hull(ctx), cargo = load(ctx), pair = oars(ctx), sign = board(ctx);
  cargo.each((x, y, z) => pair.get(x, y, z) ? 0 : -1);
  planks.each((x, y, z) => cargo.get(x, y, z) || pair.get(x, y, z) || sign.get(x, y, z) ? 0 : -1);
  return {
    parts: [
      planks.part("hull"), cargo.part("load"), pair.part("oars"), rig(ctx).part("rig"), sign.part("board"),
      { name: "lantern_light", at: [-18, 20, 0], hints: { light: { color: "#ffc874", intensity: 4.5, distance: 8 } } },
    ],
    attachments: [{ name: "face", at: [BOARD.x + 8, BOARD.y + 6, 2], yaw: 0 }],
  };
}

export default {
  assetId: "landmark.trade_boat",
  version: 1,
  category: "structure",
  footprint: { width: 6, depth: 3 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "The boat of somebody who wants to swap things. Its bow is +X, and the board's face looks to +Z." },
  build,
} satisfies AssetSource;
