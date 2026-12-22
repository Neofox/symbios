// Resource and coast kit: chunky rock masses (ore outcrops, the cave mouth,
// the sea stack), hexagonal crystal prisms and the shading passes they share.
// Style rules (original designs, made to read well from the game camera):
// - shapes are signed-distance unions filled in 2-voxel macro cells, so faces
//   step at the 2-voxel scale and survive the 2× LOD bake unchanged;
// - colour comes in clusters (pick scale 3–4) and in bands several voxels
//   deep, so the 2× and 4× majority-vote downsamples keep it;
// - lighter exposed tops, darker undersides and bases;
// - greens on rock use only non-sway palette entries (grass.*, *.moss).
import type { BuildContext } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, type LPaint, type V3, Vol } from "./kit.ts";

/** Signed distance in voxels: negative inside. */
export type Sdf = (x: number, y: number, z: number) => number;

/** Smooth value noise in 3D, 0..1, from the context's hash lattice. */
export function noise3(ctx: BuildContext, x: number, y: number, z: number, seed: number): number {
  const xi = Math.floor(x);
  const yi = Math.floor(y);
  const zi = Math.floor(z);
  const s = (t: number) => t * t * (3 - 2 * t);
  const fx = s(x - xi);
  const fy = s(y - yi);
  const fz = s(z - zi);
  const h = (a: number, b: number, c: number) => ctx.hash3(xi + a, yi + b, zi + c, seed);
  const l = (a: number, b: number, t: number) => a + (b - a) * t;
  return l(
    l(l(h(0, 0, 0), h(1, 0, 0), fx), l(h(0, 1, 0), h(1, 1, 0), fx), fy),
    l(l(h(0, 0, 1), h(1, 0, 1), fx), l(h(0, 1, 1), h(1, 1, 1), fx), fy),
    fz,
  );
}

/** Ellipsoid (approximate distance, good enough for filling). */
export function oell(c: V3, r: V3): Sdf {
  const k = Math.min(r[0], r[1], r[2]);
  return (x, y, z) => (Math.hypot((x - c[0]) / r[0], (y - c[1]) / r[1], (z - c[2]) / r[2]) - 1) * k;
}

export function union(...s: Sdf[]): Sdf {
  return (x, y, z) => {
    let d = Infinity;
    for (const f of s) d = Math.min(d, f(x, y, z));
    return d;
  };
}

/** Adds coarse 3D noise (amplitude `amp` voxels, feature size `size` voxels) to a distance. */
export function rough(ctx: BuildContext, s: Sdf, amp: number, size: number, seed: number): Sdf {
  return (x, y, z) => s(x, y, z) + (noise3(ctx, x / size, y / size, z / size, seed) - 0.5) * 2 * amp;
}

/**
 * Fills macro cells of m voxels (aligned to multiples of m) whose centre is inside `sdf`.
 * `ragged` drops that fraction of edge and corner cells for broken, chipped edges.
 */
export function fillSdf(ctx: BuildContext, v: Vol, sdf: Sdf, m: number, paint: LPaint, ragged = 0, seed = 0): void {
  const lo = v.min.map((a) => Math.floor(a / m));
  const hi = v.max.map((a) => Math.floor(a / m));
  for (let mz = lo[2]!; mz <= hi[2]!; mz++)
    for (let my = lo[1]!; my <= hi[1]!; my++)
      for (let mx = lo[0]!; mx <= hi[0]!; mx++) {
        const d = sdf((mx + 0.5) * m, (my + 0.5) * m, (mz + 0.5) * m);
        if (d > 0) continue;
        if (ragged > 0 && d > -m * 0.9 && ctx.hash3(mx, my, mz, seed + 11) < ragged) {
          // Chip only edges and corners (two or more open sides), not flat faces.
          const cx = (mx + 0.5) * m;
          const cy = (my + 0.5) * m;
          const cz = (mz + 0.5) * m;
          let open = 0;
          if (sdf(cx + m, cy, cz) > 0 || sdf(cx - m, cy, cz) > 0) open++;
          if (sdf(cx, cy + m, cz) > 0) open++;
          if (sdf(cx, cy, cz + m) > 0 || sdf(cx, cy, cz - m) > 0) open++;
          if (open >= 2) continue;
        }
        v.box(mx * m, my * m, mz * m, mx * m + m - 1, my * m + m - 1, mz * m + m - 1, paint);
      }
}

/** True if one of the `depth` voxels above is empty. */
export function openAbove(v: Vol, x: number, y: number, z: number, depth: number): boolean {
  for (let k = 1; k <= depth; k++) if (v.get(x, y + k, z) === 0) return true;
  return false;
}

export interface RockShade {
  seed: number;
  /** Only recolour voxels of this palette index (the placeholder the mass was filled with). */
  only: number;
  /** Ground height: the base band starts here. */
  ground?: number;
  /** Height of the darker base band above the ground (noisy). */
  baseBand?: number;
  /** Exposed-top colours (painted `topDepth` deep). */
  top?: [string, number][];
  topDepth?: number;
  body?: [string, number][];
  base?: [string, number][];
  under?: string;
  /** Moss/grass on exposed tops: fraction of the top area (0..1) and colours. */
  moss?: { amount: number; names: [string, number][] };
  /** Optional horizontal strata: returns colour weights for the body at height y, overriding `body`. */
  strata?: (y: number) => [string, number][];
  scale?: number;
}

/** Recolours a rock mass by exposure: light tops, clustered body, dark base and undersides, optional moss. */
export function shadeRock(ctx: BuildContext, v: Vol, o: RockShade): void {
  const sc = o.scale ?? 4;
  const top = pick(ctx, o.top ?? [["rock.light", 3], ["rock.mid", 1]], o.seed, 3);
  const body = pick(ctx, o.body ?? [["rock.mid", 5], ["rock.light", 1], ["rock.dark", 2]], o.seed + 1, sc);
  const base = pick(ctx, o.base ?? [["rock.dark", 3], ["rock.deep", 2]], o.seed + 2, 3);
  const moss = o.moss ? pick(ctx, o.moss.names, o.seed + 3, 3) : undefined;
  const under = ctx.c(o.under ?? "rock.deep");
  const strataCache = new Map<number, (x: number, y: number, z: number) => number>();
  const ground = o.ground ?? 0;
  const band = o.baseBand ?? 5;
  const td = o.topDepth ?? 2;
  v.each((x, y, z, c) => {
    if (c !== o.only) return -1;
    const up = openAbove(v, x, y, z, td);
    if (up) {
      if (moss && o.moss && ctx.noise2(x / 6, z / 6, o.seed + 4) < o.moss.amount) return moss(x, y, z);
      return top(x, y, z);
    }
    if (y > ground && v.get(x, y - 1, z) === 0) return under;
    const line = ground + band + Math.round((ctx.noise2(x / 7, z / 7, o.seed + 5) - 0.5) * band);
    if (y < line) return base(x, y, z);
    if (o.strata) {
      let f = strataCache.get(y);
      if (!f) {
        f = pick(ctx, o.strata(y), o.seed + 7, sc);
        strataCache.set(y, f);
      }
      return f(x, y, z);
    }
    return body(x, y, z);
  });
}


/**
 * Axis-aligned box between corners lo and hi (inclusive voxel bounds), with
 * 45° chamfers on the vertical edges (`side`), the top edges (`top`) and the
 * top corners (`corner`). Chamfers in steps of 2 keep the faces clean stairs.
 */
export function cbox(lo: V3, hi: V3, side: number, top: number, corner = 0): Sdf {
  const cx = (lo[0] + hi[0] + 1) / 2;
  const cy = (lo[1] + hi[1] + 1) / 2;
  const cz = (lo[2] + hi[2] + 1) / 2;
  const hx = (hi[0] + 1 - lo[0]) / 2;
  const hy = (hi[1] + 1 - lo[1]) / 2;
  const hz = (hi[2] + 1 - lo[2]) / 2;
  const r2 = Math.SQRT1_2;
  return (x, y, z) => {
    const a = Math.abs(x - cx);
    const b = y - cy;
    const c = Math.abs(z - cz);
    let d = Math.max(a - hx, Math.abs(b) - hy, c - hz);
    if (side > 0) d = Math.max(d, (a + c - (hx + hz - side)) * r2);
    if (top > 0) d = Math.max(d, (a + b - (hx + hy - top)) * r2, (c + b - (hz + hy - top)) * r2);
    if (corner > 0) d = Math.max(d, (a + b + c - (hx + hy + hz - corner)) / Math.sqrt(3));
    return d;
  };
}

/**
 * A sheared crystal prism: horizontal, hexagon-like cross-sections (a square
 * with cut corners) stacked upward and shifted by `lean` voxels per voxel of
 * height, ending in a stepped point. Shearing instead of rotating keeps every
 * layer crisp, so the tilt reads as clean 1-voxel steps.
 * paint(t, dx, dz, r, tip): t is the height above the base; dx, dz the offset
 * from the axis; r the layer's radius.
 */
export function crystalPrism(
  v: Vol,
  base: V3,
  lean: [number, number],
  r: number,
  height: number,
  paint: (t: number, dx: number, dz: number, r: number, tip: boolean) => number,
): void {
  const tipLen = Math.max(2, Math.round(r * 2));
  for (let t = 0; t < height; t++) {
    const tip = t >= height - tipLen;
    const rr = tip ? Math.max(0.5, (r * (height - 1 - t)) / tipLen) : r;
    const ox = Math.round(base[0] + lean[0] * t);
    const oz = Math.round(base[2] + lean[1] * t);
    const R = Math.ceil(rr);
    for (let dz = -R; dz < R; dz++)
      for (let dx = -R; dx < R; dx++) {
        const ax = Math.abs(dx + 0.5);
        const az = Math.abs(dz + 0.5);
        if (ax > rr || az > rr || ax + az > rr * 1.5) continue;
        v.set(ox + dx, base[1] + t, oz + dz, paint(t, dx + 0.5, dz + 0.5, rr, tip));
      }
  }
}
