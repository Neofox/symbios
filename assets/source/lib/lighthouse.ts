// The old lighthouse on the cliff, and what it becomes while it is built up again. Its five stages
// (../ruins/landmark.lighthouse*.asset.ts) are one tower: the same round wall, the same doorway in front (+Z)
// and the same broken edge, which stays to be seen as the seam between the old stone and the new.
//
//   ruin   the stump: dark old rubble, broken off in steps, ivy, and the first turn of its stair
//   base   the stump made whole with pale cobble, and a clean ring of dressed stone on top
//   tower  cut stone up to the full height, with a hoist on top, still open to the sky
//   room   a wooden gallery with a railing, and the bare frame of the lamp room
//   whole  whitewash, two red bands, glass, a red roof and the lamp
//
// No colour here may sway: the wind would bend the tower. So the ivy is made of the still greens.
import type { AssetSource, BuildContext, BuildResult, PartDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { type LPaint, pick, Vol } from "./kit.ts";

const STAGES = ["ruin", "base", "tower", "room", "whole"] as const;
export type Stage = (typeof STAGES)[number];

/** The ring of dressed stone lies on the mended stump, three metres up. */
const RING = 48;
/** Top of the masonry, where the gallery begins. */
const TOP = 152;
/** The tower draws in twice: at the ring, and where the upper red band begins. */
const WAIST = 104;
const DOOR = { half: 6, sill: 2, spring: 28 };
/** Half the width of the room inside, while one can still look into it. */
const INNER = 14.5;

const radius = (y: number) => (y < RING ? 20.6 : y < WAIST ? 19.3 : 17.6);

/** Everything round goes in steps of two voxels: chunky to look at, and half the faces. */
const mid = (a: number) => (a >> 1) * 2 + 1;
/** Full turns from the front over +X: 0 is the doorway, a quarter is +X, a half the back. */
const turnOf = (x: number, z: number) => (Math.atan2(mid(x), mid(z)) / (2 * Math.PI) + 1) % 1;
const far = (x: number, z: number) => Math.hypot(mid(x), mid(z));
/** A round slab, or with `inner` a ring. */
function disc(v: Vol, outer: number | ((y: number) => number), y0: number, y1: number, paint: LPaint, inner = 0): void {
  for (let y = y0; y <= y1; y++) {
    const r = typeof outer === "number" ? outer : outer(y);
    for (let z = v.min[2]; z <= v.max[2]; z++) for (let x = v.min[0]; x <= v.max[0]; x++) if (far(x, z) <= r && far(x, z) >= inner) v.set(x, y, z, paint);
  }
}

/** Rows of old stones that still stand, in 24 parts of a turn from the doorway over +X. */
const COURSE = 5;
const STANDING = [3, 3, 4, 3, 2, 3, 3, 4, 5, 5, 6, 8, 8, 7, 8, 7, 6, 6, 5, 6, 4, 5, 4, 4];
const stump = (x: number, z: number) => COURSE * STANDING[Math.floor(turnOf(x, z) * 24)]!;

/** An arched opening in front. */
const inDoor = (x: number, y: number, z: number) => {
  if (z < 0 || y < DOOR.sill || x < -DOOR.half || x >= DOOR.half) return false;
  const rise = [0, 0, 1, 2, 3, 4][DOOR.half - 1 - Math.floor(Math.abs(x + 0.5))]! + 1;
  return y < DOOR.spring + Math.min(rise, 4);
};
/** The frame of dressed stone around it. */
const byDoor = (x: number, y: number, z: number) =>
  !inDoor(x, y, z) && (inDoor(x - 2, y, z) || inDoor(x + 2, y, z) || inDoor(x, y - 2, z) || inDoor(x, Math.max(y - 1, DOOR.sill), z));

/** Small windows, each in the middle of a band: [middle row, which side]. */
const WINDOWS = [[65, "front"], [91, "left"], [91, "right"], [117, "front"], [117, "back"]] as const;
/** Across, up from the middle, and in from the wall's face, for a cell near a window. */
function atWindow(x: number, y: number, z: number): { across: number; up: number; deep: number } | undefined {
  for (const [row, side] of WINDOWS) {
    if (Math.abs(y - row) > 8) continue;
    const [across, out] = side === "front" ? [x, z] : side === "back" ? [x, -1 - z] : side === "right" ? [z, x] : [z, -1 - x];
    if (Math.abs(across + 0.5) > 5 || out < 0) continue;
    return { across, up: y - row, deep: Math.floor(radius(y)) - 1 - out };
  }
  return undefined;
}

/** Stones in rows: each is `wide` long and `high` high, and every other row is laid half a stone on. */
function masonry(ctx: BuildContext, names: [string, number][], high: number, wide: number, seed: number): LPaint {
  const colour = pick(ctx, names, seed);
  return (x, y, z) => {
    const row = Math.floor(y / high), around = Math.round((2 * Math.PI * radius(y)) / wide);
    return colour(Math.floor(turnOf(x, z) * around + (row % 2) / 2), row, 0);
  };
}

export function lighthouse(stage: Stage): (ctx: BuildContext) => BuildResult {
  const at = STAGES.indexOf(stage);
  return (ctx) => {
    // What only touches is a part of its own. That spares many small faces along the seams.
    const parts = walls(ctx, at);
    if (at >= 1) parts.push(trim(ctx, at).part("trim"));
    if (at === 2) parts.push(hoist(ctx).part("hoist"));
    if (at >= 3) parts.push(...gallery(ctx), ...lampRoom(ctx, at === 4));
    if (at < 4) return { parts };
    return { parts: [...parts, ...light(ctx)], attachments: [{ name: "light", at: [0, LAMP, 0], yaw: 0 }] };
  };
}

function walls(ctx: BuildContext, at: number): PartDef[] {
  const c = ctx.c;
  const v = new Vol(ctx, [-24, 0, -24], [23, at === 0 ? 44 : at === 1 ? RING : TOP, 23]);
  const old = masonry(ctx, [["ruin.dark", 5], ["ruin.mid", 3], ["ruin.deep", 3]], COURSE, 8, 11) as (x: number, y: number, z: number) => number;
  const cobble = masonry(ctx, [["ruin.light", 7], ["study_rock_6", 2], ["study_rock_5", 2]], 6, 8, 12) as typeof old;
  const cut = masonry(ctx, [["study_clay_6", 7], ["sand.dark", 2], ["sand.light", 1]], 8, 13, 13) as typeof old;
  const dressed = c("sand.light"), dark = c("cave.dark");
  const white = c("mushroom.spot"), red = c("giant.cap");
  const top = [0, RING, TOP - 5, TOP, TOP][at]!;
  const whole = at === 4;

  const wall = (x: number, y: number, z: number): number => {
    // Nobody sees the filling.
    if (at >= 2 && far(x, z) < radius(y) - 4.5 && (at > 2 || y < TOP - 20)) return c("ruin.deep");
    // The damp foot, and the plain inner face.
    if (y === 0) return c("ruin.deep");
    if (far(x, z) < INNER + 1.6 && at > 0 && y < RING) return y < stump(x, z) ? c("ruin.dark") : c("ruin.light");
    if (byDoor(x, y, z) && z > 0) return at === 0 ? c("ruin.mid") : dressed;
    const w = y > 52 ? atWindow(x, y, z) : undefined;
    // A sill below each window and a lintel over it.
    if (w && Math.abs(w.across + 0.5) < 5 && (w.up === -6 || w.up === 6 || w.up === 7)) return whole ? c("ruin.mid") : dressed;
    if (at === 2 && far(x, z) < 13.6) return c("sand.dark");
    // The wash leaves the foot of the tower bare, where the spray takes it off.
    if (whole && y >= Math.min(stump(x, z), 10 + (Math.floor(turnOf(x, z) * 24) % 3) * 2)) return (y >= RING && y < 78) || (y >= WAIST && y < 130) ? red : white;
    if (y < stump(x, z)) return old(x, y, z);
    return y < RING ? cobble(x, y, z) : cut(x, y, z);
  };

  for (let z = -24; z < 24; z++)
    for (let x = -24; x < 24; x++) {
      const r = far(x, z);
      const up = at === 0 ? stump(x, z) : top;
      for (let y = 0; y < up; y++) {
        // Old stones stand out a little, or have come loose.
        const rough = y >= 4 && y < stump(x, z) && at === 0 ? ctx.hash3(Math.floor(turnOf(x, z) * 16 + (Math.floor(y / COURSE) % 2) / 2), Math.floor(y / COURSE), 0, 21) : 0.5;
        if (r > radius(y) + (rough < 0.12 ? 1.5 : rough > 0.88 ? -1.5 : 0)) continue;
        // Open behind the doorway in the first two stages and on top of the third. The rest is filled: nobody sees into it.
        if (y >= 1 && r < INNER && at < 2) continue;
        if (at === 2 && y >= TOP - 20 && r < 12) continue;
        if (y >= DOOR.sill && z > 0 && inDoor(x, y, z) && (at < 2 || z > (at === 2 ? 5 : 15))) continue;
        // Its back is dark, and so is all that one sees through a window.
        if (at === 2 && z === 5 && inDoor(x, y, z)) {
          v.set(x, y, z, dark);
          continue;
        }
        const w = y > 52 && y < TOP ? atWindow(x, y, z) : undefined;
        if (w && Math.abs(w.across + 0.5) < 3 && w.up >= -5 && w.up <= (Math.abs(w.across + 0.5) < 2 ? 5 : 4) && w.deep < 3) {
          // In the end each has a frame with four panes.
          if (whole && w.deep === 2) v.set(x, y, z, c(w.across === 0 || w.across === -1 || w.up === 0 ? "plank.dark" : "glass.day"));
          else if (w.deep === 2) v.set(x, y, z, dark);
          continue;
        }
        v.set(x, y, z, wall(x, y, z));
      }
    }
  // A slit in the tallest piece of the old wall, until it is whitewashed.
  if (at < 4) for (let y = 21; y < 31; y++) for (let x = -2; x < 1; x++) for (let z = -24; z < -13; z++) if (at < 2 || z < -17) v.set(x, y, z, 0);
  floorAndStair(ctx, v, at, old);
  if (at >= 3) door(ctx, v);
  greenery(ctx, v, at);
  if (at === 0) fallen(ctx, v, old);
  if (at < 2) return [v.part("tower")];
  // Three lengths, cut where it draws in.
  return ([["foot", 0, RING - 1], ["shaft", RING, WAIST - 1], ["neck", WAIST, TOP - 1]] as const).map(([name, y0, y1]) => {
    const length = new Vol(ctx, [-24, y0, -24], [23, y1, 23]);
    length.box(-24, y0, -24, 23, y1, 23, (x, y, z) => v.get(x, y, z));
    return length.part(name);
  });
}

/** The ring on the mended stump, and the wider rows on which the gallery will lie. */
function trim(ctx: BuildContext, at: number): Vol {
  const v = new Vol(ctx, [-24, RING, -24], [23, TOP, 23]);
  const paint = ctx.c(at === 4 ? "ruin.mid" : "sand.light");
  disc(v, 21.6, RING, RING + 3, paint, at === 1 ? INNER : 0);
  if (at === 2) disc(v, 19.3, TOP - 5, TOP - 1, paint, 12);
  return v;
}

/** The stair that once wound up along the wall. What is left of it in the ruin, and one turn of it behind the open door. */
function floorAndStair(ctx: BuildContext, v: Vol, at: number, old: (x: number, y: number, z: number) => number): void {
  const c = ctx.c;
  if (at >= 2) {
    if (at === 2) for (let z = 6; z < 16; z++) for (let x = -DOOR.half; x < DOOR.half; x++) for (let y = 2; y < 2 + Math.max(0, 14 - z); y++) v.set(x, y, z, c(y % 2 ? "ruin.dark" : "ruin.mid"));
    return;
  }
  const last = at === 0 ? 14 : 19;
  for (let z = -15; z < 15; z++)
    for (let x = -15; x < 15; x++) {
      const r = far(x, z);
      if (r >= INNER) continue;
      v.set(x, 0, z, ctx.hash3(x >> 2, 0, z >> 2, 31) < 0.3 ? c("ruin.moss") : c("ruin.deep"));
      const step = Math.floor(turnOf(x, z) * 24) - 3;
      if (r < 8 || step < 0 || step > last - 3) continue;
      // Each tread is a slab let into the wall.
      const y = 3 + step * 3;
      v.box(x, at === 0 && step < 5 ? 1 : Math.max(1, y - 4), z, x, y, z, y > 30 ? c("ruin.light") : (a, b, d) => old(a, b, d));
      v.set(x, y, z, c(step % 2 ? "ruin.mid" : "ruin.light"));
    }
}

/** A door of planks with iron bands, and two steps up to it. */
function door(ctx: BuildContext, v: Vol): void {
  const c = ctx.c;
  for (let y = DOOR.sill; y < DOOR.spring + 5; y++)
    for (let x = -DOOR.half; x < DOOR.half; x++) {
      if (!inDoor(x, y, 1)) continue;
      // Two voxels thick, so that it is still blue from afar.
      for (const z of [16, 17]) v.set(x, y, z, c(y === 8 || y === 9 || y === 23 || y === 24 ? "iron.mid" : (x & 3) === 1 ? "cloth.blue" : "cloth.blue_light"));
    }
  v.box(3, 15, 18, 3, 17, 18, c("brass.worn"));
}

/** Moss from the ground up, and ivy that climbs the old wall. It is cut back as the work goes on. */
function greenery(ctx: BuildContext, v: Vol, at: number): void {
  const c = ctx.c;
  const leaves = pick(ctx, [["forest.floor", 4], ["ruin.moss", 4], ["glade.moss", 2]], 41, 2);
  // Where a plant stands, how wide it is and how high it has come.
  const ivy: [number, number, number][] = ([[0.6, 0.085, 42], [0.36, 0.05, 30], [0.86, 0.045, 27], [0.17, 0.05, 15]] as [number, number, number][])
    .slice(0, [4, 2, 1, 1, 1][at])
    .map(([turn, wide, high]) => [turn, wide * [1, 0.8, 0.7, 0.7, 0.6][at]!, high * [1, 0.9, 0.75, 0.7, 0.6][at]!]);
  const covers = (x: number, y: number, z: number) => {
    const t = turnOf(x, z);
    return ivy.some(([turn, wide, high]) => {
      if (y > high) return false;
      const from = Math.abs(t - turn) / wide, up = y / high;
      return from + (ctx.noise2(t * 40, y / 5, 43) - 0.5) * 0.9 < 1 - up * 0.65;
    });
  };
  const grow: [number, number, number][] = [];
  v.each((x, y, z) => {
    const r = far(x, z);
    if (r > radius(y) - 2.5 && y < 46 && covers(x >> 1 << 1, y >> 1 << 1, z >> 1 << 1) && !byDoor(x, y, z)) {
      grow.push([x, y, z]);
      return leaves(x, y, z);
    }
    const open = v.get(x, y + 1, z) === 0;
    if (at < 2 && open && y > 3 && y < stump(x, z) && (at === 0 || r < INNER) && ctx.noise2(x / 3, z / 3, 44) > 0.52) return c("ruin.moss");
    return -1;
  });
  // The leaves stand off the wall in bunches.
  for (const [x, y, z] of grow) {
    if (ctx.hash3(x >> 2, y >> 2, z >> 2, 45) > 0.5) continue;
    for (const [dx, dz] of [[1, 0], [-1, 0], [0, 1], [0, -1]] as const)
      if (v.get(x + dx, y, z + dz) === 0 && far(x + dx, z + dz) > far(x, z)) v.set(x + dx, y, z + dz, leaves(x, y, z));
  }
  // Tufts at its foot.
  for (let i = 0; i < (at < 3 ? 6 : 0); i++) {
    const a = ctx.hash3(i, 1, 0, 46) * Math.PI * 2, x = Math.round(Math.sin(a) * 21.5), z = Math.round(Math.cos(a) * 21.5);
    if (Math.abs(x) < 9 && z > 0) continue;
    v.box(x - 1, 0, z - 1, x, 1 + (i % 2), z, c(i % 3 ? "ruin.moss" : "forest.floor"));
  }
}

/** What came down: big stones in the grass around it, in the doorway and on the floor. */
function fallen(ctx: BuildContext, v: Vol, old: (x: number, y: number, z: number) => number): void {
  const c = ctx.c;
  const stones: [number, number, number, number, number, number][] = [
    [17, 0, 16, 6, 5, 7], [12, 0, 20, 5, 3, 4], [18, 5, 18, 4, 3, 4], [-23, 0, 17, 7, 4, 5], [-17, 0, 20, 4, 3, 4], [17, 0, -22, 6, 4, 5], [-22, 0, -21, 5, 5, 5],
    [-6, 1, 6, 6, 4, 5], [2, 1, 2, 5, 3, 4], [-3, 1, -4, 4, 3, 5], [-1, 4, 5, 4, 3, 3], [-9, 1, 1, 4, 3, 4],
  ];
  for (const [x, y, z, w, h, d] of stones) {
    const tone = old(x * 3, y * 5 + 7, z * 3);
    v.box(x, y, z, x + w - 1, y + h - 1, z + d - 1, (a, b, e) => {
      // A corner or two knocked off, and moss on some of the tops.
      const edge = Number(a === x || a === x + w - 1) + Number(b === y + h - 1) + Number(e === z || e === z + d - 1);
      if (edge >= 2 && ctx.hash3(a >> 1, b >> 1, e >> 1, 51) < 0.35) return -1;
      return b === y + h - 1 && ctx.noise2(a / 2, e / 2, 52) > 0.55 ? c("ruin.moss") : tone;
    });
  }
}

/** `n` places evenly around, at `r` from the middle. */
function around(n: number, r: number, each: (x: number, z: number, i: number) => void): void {
  for (let i = 0; i < n; i++) {
    const a = ((i + 0.5) / n) * 2 * Math.PI;
    each(Math.sin(a) * r, Math.cos(a) * r, i);
  }
}

/** A mast with an arm and a rope over it: how the stones come up. */
function hoist(ctx: BuildContext): Vol {
  const c = ctx.c;
  const v = new Vol(ctx, [-24, TOP - 13, -24], [23, TOP + 22, 23]);
  disc(v, 12.5, TOP - 13, TOP - 12, c("plank.dark"));
  const timber = c("beam.mid"), rope = c("rope.mid");
  v.box(-1, TOP - 11, -1, 0, TOP + 21, 0, timber).box(-8, TOP + 16, -1, 21, TOP + 17, 0, c("plank.mid"));
  for (let i = 0; i < 4; i++) v.box(1 + 2 * i, TOP + 8 + 2 * i, -1, 2 + 2 * i, TOP + 10 + 2 * i, 0, timber);
  // The rope runs over the end of the arm, with a cut stone on its way up. A weight on the other end holds it.
  v.box(20, TOP - 6, -1, 20, TOP + 18, -1, rope).box(-7, TOP + 11, -3, -3, TOP + 15, 2, c("ruin.dark"));
  v.box(17, TOP - 14, -4, 23, TOP - 7, 3, c("study_clay_6")).box(20, TOP - 14, -4, 20, TOP - 7, 3, rope);
  return v;
}

const RAIL = TOP + 16;

/** A deck of planks on struts, with a railing. */
function gallery(ctx: BuildContext): PartDef[] {
  const c = ctx.c;
  const deck = new Vol(ctx, [-24, TOP, -24], [23, TOP + 1, 23]);
  disc(deck, 23.4, TOP, TOP + 1, (x) => c(["plank.mid", "plank.light", "study_wood_1"][((x + 24) >> 2) % 3]!));
  const rails = new Vol(ctx, [-24, RAIL, -24], [23, RAIL, 23]);
  disc(rails, 23.4, RAIL, RAIL, c("plank.light"), 21);
  // Eight posts with thinner ones between them, and a strut in three steps under each.
  const posts = new Vol(ctx, [-24, TOP - 12, -24], [23, RAIL + 1, 23]);
  around(8, 1, (x, z) => {
    for (let i = 0; i < 3; i++) {
      const a = Math.round(x * (17 + 2 * i)), b = Math.round(z * (17 + 2 * i));
      posts.box(a - 1, TOP - 12 + 4 * i, b - 1, a, TOP - 1, b, c("beam.dark"));
    }
    const a = Math.round(x * 22), b = Math.round(z * 22);
    posts.box(a - 1, TOP + 2, b - 1, a, RAIL + 1, b, c("beam.mid"));
  });
  around(24, 22, (x, z, i) => i % 3 !== 1 && posts.box(Math.round(x - 0.5), TOP + 2, Math.round(z - 0.5), Math.round(x - 0.5), RAIL - 1, Math.round(z - 0.5), c("plank.mid")));
  return [deck.part("deck"), rails.part("rails"), posts.part("posts")];
}

/** The rows of the lamp room: the sill under the glass, the beam over it and the peak of its roof. */
const SILL = TOP + 6, BEAM = TOP + 30, PEAK = TOP + 46;
const LAMP = TOP + 18;

function lampRoom(ctx: BuildContext, whole: boolean): PartDef[] {
  const c = ctx.c;
  const beam = c(whole ? "iron.mid" : "plank.mid"), post = c(whole ? "iron.mid" : "beam.mid");
  // A low wall, eight posts and a ring of beams: open in the middle until there is a roof.
  const rings = new Vol(ctx, [-16, TOP + 2, -16], [15, BEAM + 1, 15]);
  disc(rings, 13.2, TOP + 2, SILL, whole ? c("giant.cap") : beam, whole ? 0 : 10.5);
  disc(rings, 13.2, BEAM, BEAM + 1, beam, whole ? 0 : 10.5);
  const frame = new Vol(ctx, [-16, SILL + 1, -16], [15, PEAK + 2, 15]);
  around(8, 11.4, (x, z) => frame.box(Math.round(x) - 1, SILL + 1, Math.round(z) - 1, Math.round(x), BEAM - 1, Math.round(z), post));
  if (!whole) {
    // Four rafters that meet over the middle.
    for (let i = 0; i < 6; i++) {
      const out = 12 - 2 * i, y = BEAM + 2 + 2 * i;
      for (const side of [out - 2, -out]) frame.box(side, y, -1, side + 1, y + 2, 0, c("beam.mid")).box(-1, y, side, 0, y + 2, side + 1, c("beam.mid"));
    }
    frame.box(-2, BEAM + 12, -2, 1, BEAM + 15, 1, c("plank.mid"));
    return [rings.part("rings"), frame.part("frame")];
  }
  // A red roof in steps, with wide eaves and a golden ball.
  const roof = new Vol(ctx, [-16, BEAM + 2, -16], [15, 207, 15]), dome = new Vol(ctx, [-16, BEAM + 2, -16], [15, PEAK, 15]);
  disc(roof, 15.4, BEAM + 2, BEAM + 3, c("giant.cap_dark"));
  disc(dome, 13.2, BEAM + 4, BEAM + 7, c("giant.cap"));
  disc(roof, 9.9, BEAM + 8, BEAM + 10, c("giant.cap"));
  disc(dome, 6, BEAM + 11, BEAM + 13, c("giant.cap"));
  roof.box(-2, BEAM + 14, -2, 1, PEAK, 1, c("giant.cap_dark"));
  roof.box(-1, PEAK + 1, -1, 0, PEAK + 9, 0, c("iron.mid")).box(-2, PEAK + 4, -2, 1, PEAK + 7, 1, c("gold.light"));
  return [rings.part("rings"), frame.part("frame"), roof.part("roof"), dome.part("dome")];
}

/** The glass, and the lamp: a lens as thick as Pip on a brass foot. */
function light(ctx: BuildContext): PartDef[] {
  const c = ctx.c;
  const lamp = new Vol(ctx, [-6, SILL + 1, -6], [5, BEAM - 1, 5]);
  lamp.box(-2, SILL + 1, -2, 1, BEAM - 1, 1, c("iron.mid"));
  disc(lamp, 5.2, LAMP - 8, LAMP + 7, (_, y) => {
    const up = Math.abs(y + 0.5 - LAMP);
    return c(up > 7 ? "brass.worn" : up < 3 ? "lantern.glow" : "glass.glow");
  });
  const glass = new Vol(ctx, [-14, SILL + 1, -14], [13, BEAM - 1, 13]);
  disc(glass, 11.9, SILL + 1, BEAM - 1, c("glass.day"), 10.5);
  around(8, 11.4, (x, z) => glass.box(Math.round(x) - 1, SILL + 1, Math.round(z) - 1, Math.round(x), BEAM - 1, Math.round(z), 0));
  return [lamp.part("lamp"), glass.part("glass")];
}

export const lighthouseSource = (assetId: string, stage: Stage, notes: string): AssetSource => ({
  assetId,
  version: 1,
  category: "structure",
  footprint: { width: 6, depth: 6 },
  blocksNavigation: true,
  // Its railing and its frame are gone at a quarter of the size.
  lods: [2],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes },
  build: lighthouse(stage),
});
