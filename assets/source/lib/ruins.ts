// Ruins kit: weathered stone for the stone circle's standing stones. The other ruins are block
// templates (../terrain/templates/ruins.ts).
// Style rules (original designs, made to read well from the game camera):
// - big readable masses first, then chipped edges at 2–4 voxel scale (never
//   per-voxel noise on large faces: it reads as static from the game camera);
// - colour in clusters: pick(..., scale 3–4) for stone, darker toward the base;
// - moss climbs from the ground on the shaded north (-Z) side, lichen on tops;
// - carvings use rune.dim with a few rune.glow voxels (emissive: they glow at night).
import type { BuildContext } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol } from "./kit.ts";

/** A 9 × 9 spiral glyph (1 = carved), shared by the stones so the circle reads as one culture. */
const SPIRAL = ["011111110", "100000001", "101111101", "101000101", "101011101", "101000001", "100111111", "100000000", "011111110"];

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
// Helpers for the fallen stone. standingStone above does not use them, so its
// look stays fixed.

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
