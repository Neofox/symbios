// Ruins kit: weathered stone for the stone circle, the watchtower, the arch.
// Style rules shared by every ruin (original designs, Stonehearth-inspired
// readability, not copied):
// - big readable masses first, then chipped edges at 2–4 voxel scale (never
//   per-voxel noise on large faces: it reads as static from the game camera);
// - colour in clusters: pick(..., scale 3–4) for stone, darker toward the base;
// - moss climbs from the ground on the shaded north (-Z) side, lichen on tops;
// - carvings use rune.dim with a few rune.glow voxels (emissive: they glow at night).
import type { BuildContext } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol, type LPaint, type V3 } from "./kit.ts";

/** A 9 × 9 spiral glyph (1 = carved), shared by the stones so the circle reads as one culture. */
export const SPIRAL = ["011111110", "100000001", "101111101", "101000101", "101011101", "101000001", "100111111", "100000000", "011111110"];

export interface StandingStoneOptions {
  /** Height in voxels (16 per metre). */
  height: number;
  /** Half width at the base, in voxels. */
  halfWidth: number;
  /** Half depth at the base, in voxels. */
  halfDepth: number;
  /** Lean toward +X, in voxels per voxel of height. */
  lean: number;
  /** Carve the spiral glyph on the front (+Z) face. */
  glyph: boolean;
  seed: number;
}

/** A tapering monolith on a rubble collar; the pivot is at the base centre. */
export function standingStone(ctx: BuildContext, v: Vol, o: StandingStoneOptions): void {
  const c = ctx.c;
  const stone = pick(
    ctx,
    [
      ["ruin.mid", 5],
      ["ruin.light", 3],
      ["ruin.dark", 2],
    ],
    o.seed,
    4,
  );
  const base = pick(
    ctx,
    [
      ["ruin.dark", 3],
      ["ruin.deep", 2],
      ["ruin.mid", 1],
    ],
    o.seed + 1,
    3,
  );
  // The body: rows that taper, lean and wobble at the 4-voxel scale.
  for (let y = 0; y < o.height; y++) {
    const t = y / o.height;
    const wob = (ctx.noise2(y / 6, 0.5, o.seed) - 0.5) * 2;
    const hw = Math.max(2, Math.round(o.halfWidth * (1 - 0.28 * t) + wob));
    const hd = Math.max(2, Math.round(o.halfDepth * (1 - 0.2 * t)));
    const sx = Math.round(y * o.lean);
    v.box(sx - hw, y, -hd, sx + hw - 1, y, hd - 1, y < 4 ? base : stone);
  }
  // A broken, sloping top.
  const top = o.height - 1;
  v.each((x, y, z) => {
    const cut = top - Math.round((x + o.halfWidth) * 0.35) - (ctx.hash3(x >> 2, 0, z >> 2, o.seed + 2) < 0.4 ? 2 : 0);
    return y > cut ? 0 : -1;
  });
  // Chipped vertical edges: 2–3 voxel bites out of the corners.
  v.each((x, y, z) => {
    const corner = (v.get(x + 1, y, z) === 0 || v.get(x - 1, y, z) === 0) && (v.get(x, y, z + 1) === 0 || v.get(x, y, z - 1) === 0);
    return corner && ctx.hash3(x >> 1, y >> 2, z >> 1, o.seed + 3) < 0.45 ? 0 : -1;
  });
  // Weathering: moss from the ground on the north face, lichen on tops, a darker foot.
  v.each((x, y, z) => {
    const up = v.get(x, y + 1, z) === 0;
    const north = v.get(x, y, z - 1) === 0;
    const mossLine = 6 + Math.round(ctx.noise2(x / 5, z / 5, o.seed + 4) * 10);
    if (north && y < mossLine) return c("ruin.moss");
    if (up && ctx.noise2(x / 3, z / 3, o.seed + 5) > 0.55) return c(ctx.hash3(x, y, z, o.seed) < 0.5 ? "ruin.lichen" : "ruin.moss");
    if (y < 2) return c("ruin.deep");
    return -1;
  });
  if (o.glyph) {
    // Carve one voxel deep into the front face, centred at 60% height.
    const cy = Math.round(o.height * 0.6);
    for (let gy = 0; gy < 9; gy++)
      for (let gx = 0; gx < 9; gx++) {
        if (SPIRAL[8 - gy]![gx] !== "1") continue;
        const y = cy - 4 + gy;
        const x = Math.round(y * o.lean) - 4 + gx;
        let z = o.halfDepth + 2;
        while (z > -o.halfDepth && v.get(x, y, z) === 0) z--;
        if (v.get(x, y, z) === 0) continue;
        v.set(x, y, z, 0);
        v.set(x, y, z - 1, c(ctx.hash3(gx, gy, 0, o.seed + 6) < 0.25 ? "rune.glow" : "rune.dim"));
      }
  }
  // Rubble collar around the foot.
  for (let i = 0; i < 7; i++) {
    const a = (i / 7) * Math.PI * 2 + ctx.hash3(i, 0, 0, o.seed + 7);
    const r = o.halfWidth + 1 + ctx.hash3(i, 1, 0, o.seed + 7) * 2;
    const x = Math.round(Math.cos(a) * r);
    const z = Math.round(Math.sin(a) * (o.halfDepth + 2));
    const s = 1 + Math.floor(ctx.hash3(i, 2, 0, o.seed + 7) * 2);
    v.box(x - s, 0, z - s, x + s - 1, s - 1, z + s - 1, base);
  }
}

// ---------------------------------------------------------------------------
// Shared helpers for the rest of the ruins set (the fallen stone, the altar,
// the watchtower, the arch, the field walls). standingStone above does not use
// them, so its look stays fixed.

/** The clustered weathered-stone mix of the standing stones (scale 4). */
export function ruinStone(ctx: BuildContext, seed: number, scale = 4): (x: number, y: number, z: number) => number {
  return pick(
    ctx,
    [
      ["ruin.mid", 5],
      ["ruin.light", 3],
      ["ruin.dark", 2],
    ],
    seed,
    scale,
  );
}

/** The darker mix used for feet, footings and fallen rubble (scale 3). */
export function ruinBase(ctx: BuildContext, seed: number, scale = 3): (x: number, y: number, z: number) => number {
  return pick(
    ctx,
    [
      ["ruin.dark", 3],
      ["ruin.deep", 2],
      ["ruin.mid", 1],
    ],
    seed,
    scale,
  );
}

export interface AshlarOptions {
  /** Course height in voxels. */
  course: number;
  /** Block length in voxels (courses are offset by about half a block). */
  len: number;
  seed: number;
  /** Height of the first course's bed. */
  y0?: number;
  /** Courses below this height use the darker base mix. */
  footing?: number;
  /** Colour of the bed joint (the bottom row of each course); "" for none. Default ruin.dark. */
  joint?: string;
}

/** Block index of coursed masonry at (x, y, z): one id per dressed block. */
export function ashlarBlock(o: AshlarOptions, x: number, y: number, z: number): [number, number, number] {
  const course = Math.floor((y - (o.y0 ?? 0)) / o.course);
  const off = (course & 1) * Math.floor(o.len / 2) + (((course % 3) + 3) % 3) * 2;
  return [Math.floor((x + off) / o.len), course, Math.floor((z + off) / o.len)];
}

/**
 * Coursed masonry paint: each block takes one stone colour and each course
 * sits on a darker bed joint, so the walls read as big dressed blocks at a
 * distance (and greedy meshing merges each block face into one quad).
 */
export function ashlar(ctx: BuildContext, o: AshlarOptions): (x: number, y: number, z: number) => number {
  const c = ctx.c;
  const upper = [c("ruin.mid"), c("ruin.light"), c("ruin.mid"), c("ruin.light"), c("ruin.mid"), c("ruin.dark")];
  const lower = [c("ruin.dark"), c("ruin.dark"), c("ruin.mid"), c("ruin.deep")];
  const joint = o.joint === "" ? 0 : c(o.joint ?? "ruin.dark");
  const footJoint = c("ruin.deep");
  return (x, y, z) => {
    const [bx, by, bz] = ashlarBlock(o, x, y, z);
    const foot = o.footing !== undefined && y < o.footing;
    if (joint && (((y - (o.y0 ?? 0)) % o.course) + o.course) % o.course === 0) return foot ? footJoint : joint;
    const set = foot ? lower : upper;
    // Neighbouring blocks in a course alternate tone, with a hashed shift.
    const k = (bx + bz + Math.floor(ctx.hash3(bx, by, bz, o.seed) * 3)) % set.length;
    return set[(k + set.length) % set.length]!;
  };
}

export interface WeatherOptions {
  seed: number;
  /** Base height of the moss band on north (-Z) faces, in voxels. */
  moss?: number;
  /** Extra moss height from noise, in voxels. */
  mossVar?: number;
  /** Noise threshold for lichen and moss on exposed tops (higher = less). */
  lichen?: number;
  /** Rows below this height turn ruin.deep (a darker, damp foot). */
  foot?: number;
  /** Lowest row of the asset (sunk bases start below 0). */
  y0?: number;
  /** Skip voxels for which this returns true (carvings, timber). */
  keep?: (x: number, y: number, z: number, c: number) => boolean;
}

/**
 * Weathering as on the standing stones: moss climbs from the ground on north
 * faces, clustered lichen and moss on exposed tops, a damp darker foot. The
 * moss line and the top patches are quantised to 2-voxel steps so their edges
 * stay chunky (and cheap to mesh).
 */
export function weatherRuin(ctx: BuildContext, v: Vol, o: WeatherOptions): void {
  const c = ctx.c;
  const moss = c("ruin.moss");
  const lichen = c("ruin.lichen");
  const deep = c("ruin.deep");
  const stones = new Set(["ruin.light", "ruin.mid", "ruin.dark", "ruin.deep"].map((n) => c(n)));
  const base = o.moss ?? 6;
  const vary = o.mossVar ?? 10;
  const thr = o.lichen ?? 0.55;
  const foot = (o.y0 ?? 0) + (o.foot ?? 2);
  v.each((x, y, z, col) => {
    if (!stones.has(col) || o.keep?.(x, y, z, col)) return -1;
    const qx = x >> 1;
    const qz = z >> 1;
    const up = v.get(x, y + 1, z) === 0;
    const north = v.get(x, y, z - 1) === 0;
    const mossLine = base + 2 * Math.round((ctx.noise2(qx / 2.5, qz / 2.5, o.seed + 4) * vary) / 2);
    if (north && y < mossLine) return moss;
    if (up && ctx.noise2(qx / 1.6, qz / 1.6, o.seed + 5) > thr) return ctx.hash3(x >> 2, y >> 2, z >> 2, o.seed) < 0.5 ? lichen : moss;
    if (y < foot) return deep;
    return -1;
  });
}

/** Bites 2–3 voxels out of exposed vertical edges (and, with `tops`, top edges). */
export function chipEdges(ctx: BuildContext, v: Vol, seed: number, p = 0.45, tops = false): void {
  v.each((x, y, z) => {
    const ex = v.get(x + 1, y, z) === 0 || v.get(x - 1, y, z) === 0;
    const ez = v.get(x, y, z + 1) === 0 || v.get(x, y, z - 1) === 0;
    const ey = v.get(x, y + 1, z) === 0;
    const corner = (ex && ez) || (tops && ey && (ex || ez));
    return corner && ctx.hash3(x >> 1, y >> 2, z >> 1, seed + 3) < p ? 0 : -1;
  });
}

/**
 * Carves the spiral glyph one voxel deep into a face. `n` is the face's
 * outward normal, `u` the glyph's right and `w` its up direction, `at` the
 * glyph centre on (or just outside) the face. The carved floor takes rune.dim
 * with `glow` of its voxels in rune.glow. With `inlay`, the glyph is painted
 * flush into the surface instead (reads better on top faces, where a 1-voxel
 * groove sits in deep ambient occlusion).
 */
export function carveSpiral(ctx: BuildContext, v: Vol, at: V3, u: V3, w: V3, n: V3, seed: number, glow = 0.25, inlay = false): void {
  const c = ctx.c;
  for (let gy = 0; gy < 9; gy++)
    for (let gx = 0; gx < 9; gx++) {
      if (SPIRAL[8 - gy]![gx] !== "1") continue;
      const p: V3 = [0, 1, 2].map((i) => at[i]! + u[i]! * (gx - 4) + w[i]! * (gy - 4) + n[i]! * 3) as V3;
      let k = 0;
      while (k < 10 && v.get(p[0], p[1], p[2]) === 0) {
        p[0] -= n[0];
        p[1] -= n[1];
        p[2] -= n[2];
        k++;
      }
      if (v.get(p[0], p[1], p[2]) === 0) continue;
      const rune = c(ctx.hash3(gx, gy, 0, seed + 6) < glow ? "rune.glow" : "rune.dim");
      if (inlay) {
        v.set(p[0], p[1], p[2], rune);
        continue;
      }
      v.set(p[0], p[1], p[2], 0);
      v.set(p[0] - n[0], p[1] - n[1], p[2] - n[2], rune);
    }
}

/** Highest filled row in the column (x, z) between y0 and y1, or y0 - 1. */
export function topAt(v: Vol, x: number, z: number, y0: number, y1: number): number {
  for (let y = y1; y >= y0; y--) if (v.get(x, y, z) !== 0) return y;
  return y0 - 1;
}

/**
 * Drops a rough block so it rests on whatever is below it (or on the ground,
 * sunk by `sink`): stacked drops build rubble piles and slopes.
 */
export function dropBlock(v: Vol, x: number, z: number, sx: number, sy: number, sz: number, paint: LPaint, sink = 1, ceil = 200): void {
  let rest = -sink;
  for (let zz = z; zz < z + sz; zz++) for (let xx = x; xx < x + sx; xx++) rest = Math.max(rest, topAt(v, xx, zz, -sink, ceil) + 1);
  v.box(x, rest, z, x + sx - 1, rest + sy - 1, z + sz - 1, paint);
}
