// Shared modelling kit for the procedural asset sources (not an asset itself:
// build-assets only compiles *.asset.ts). Everything here is deterministic:
// colour variation comes from hashed coordinates, never Math.random.
import type { BuildContext, ClipDef, PartDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import type { VoxelGrid } from "../../../apps/web/src/scene/voxel/grid.ts";

export type V3 = [number, number, number];
/** A palette index, 0 to clear, -1 to leave untouched; or a function of local voxel coordinates. */
export type LPaint = number | ((x: number, y: number, z: number) => number);

/**
 * A voxel volume addressed in local (joint-relative) integer cells, so parts
 * can be modelled around their joint instead of in grid space. Cell (x, y, z)
 * spans [x, x+1) relative to the joint unless `jointAt` shifts it.
 */
export class Vol {
  readonly grid: VoxelGrid;
  readonly min: V3;
  readonly max: V3;

  constructor(ctx: BuildContext, min: V3, max: V3) {
    this.min = min;
    this.max = max;
    this.grid = ctx.grid(max[0] - min[0] + 1, max[1] - min[1] + 1, max[2] - min[2] + 1);
  }

  get(x: number, y: number, z: number): number {
    return this.grid.get(x - this.min[0], y - this.min[1], z - this.min[2]);
  }

  set(x: number, y: number, z: number, p: LPaint): this {
    const c = typeof p === "number" ? p : p(x, y, z);
    if (c >= 0) this.grid.set(x - this.min[0], y - this.min[1], z - this.min[2], c);
    return this;
  }

  box(x0: number, y0: number, z0: number, x1: number, y1: number, z1: number, p: LPaint): this {
    for (let z = Math.min(z0, z1); z <= Math.max(z0, z1); z++)
      for (let y = Math.min(y0, y1); y <= Math.max(y0, y1); y++)
        for (let x = Math.min(x0, x1); x <= Math.max(x0, x1); x++) this.set(x, y, z, p);
    return this;
  }

  /** Ellipsoid through cell centres; (cx, cy, cz) may be fractional. */
  ell(cx: number, cy: number, cz: number, rx: number, ry: number, rz: number, p: LPaint): this {
    for (let z = Math.floor(cz - rz); z <= Math.ceil(cz + rz); z++)
      for (let y = Math.floor(cy - ry); y <= Math.ceil(cy + ry); y++)
        for (let x = Math.floor(cx - rx); x <= Math.ceil(cx + rx); x++) {
          const dx = (x + 0.5 - cx) / rx;
          const dy = (y + 0.5 - cy) / ry;
          const dz = (z + 0.5 - cz) / rz;
          if (dx * dx + dy * dy + dz * dz <= 1) this.set(x, y, z, p);
        }
    return this;
  }

  /** Vertical cylinder; radius may vary with height. */
  cyl(cx: number, cz: number, r: number | ((y: number) => number), y0: number, y1: number, p: LPaint): this {
    for (let y = y0; y <= y1; y++) {
      const rr = typeof r === "number" ? r : r(y);
      for (let z = Math.floor(cz - rr); z <= Math.ceil(cz + rr); z++)
        for (let x = Math.floor(cx - rr); x <= Math.ceil(cx + rr); x++) {
          const dx = x + 0.5 - cx;
          const dz = z + 0.5 - cz;
          if (dx * dx + dz * dz <= rr * rr) this.set(x, y, z, p);
        }
    }
    return this;
  }

  /** Thick line (capsule) between two points, radius r. */
  line(a: V3, b: V3, r: number | ((t: number) => number), p: LPaint): this {
    const len = Math.hypot(b[0] - a[0], b[1] - a[1], b[2] - a[2]);
    const steps = Math.max(1, Math.ceil(len * 2));
    for (let i = 0; i <= steps; i++) {
      const t = i / steps;
      const rr = typeof r === "number" ? r : r(t);
      this.ell(a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t, rr, rr, rr, p);
    }
    return this;
  }

  /** Recolour or clear set voxels: return a palette index, 0 to clear, -1 to keep. */
  each(fn: (x: number, y: number, z: number, c: number) => number): this {
    const [x0, y0, z0] = this.min;
    const [x1, y1, z1] = this.max;
    const out: [number, number, number, number][] = [];
    for (let z = z0; z <= z1; z++)
      for (let y = y0; y <= y1; y++)
        for (let x = x0; x <= x1; x++) {
          const c = this.get(x, y, z);
          if (c === 0) continue;
          const n = fn(x, y, z, c);
          if (n >= 0 && n !== c) out.push([x, y, z, n]);
        }
    for (const [x, y, z, n] of out) this.set(x, y, z, n);
    return this;
  }

  /** True when the voxel is set and the neighbour in direction (dx, dy, dz) is empty. */
  open(x: number, y: number, z: number, dx: number, dy: number, dz: number): boolean {
    return this.get(x, y, z) !== 0 && this.get(x + dx, y + dy, z + dz) === 0;
  }

  /** Part definition with the joint at local coordinate `jointAt` (default the local origin). */
  part(name: string, extra: Omit<PartDef, "name" | "grid" | "origin"> = {}, jointAt: V3 = [0, 0, 0]): PartDef {
    return {
      name,
      grid: this.grid,
      origin: [jointAt[0] - this.min[0], jointAt[1] - this.min[1], jointAt[2] - this.min[2]],
      ...extra,
    };
  }
}

/** One key of a clip track: its time from 0 to 1, then degrees or voxels. */
export type K = [number, V3];
export const rot = (part: string, keys: K[]): ClipDef["tracks"][number] => ({ part, path: "rotation", keys: keys.map(([t, v]) => ({ t, v })) });
export const pos = (part: string, keys: K[]): ClipDef["tracks"][number] => ({ part, path: "translation", keys: keys.map(([t, v]) => ({ t, v })) });
/** The same pose for the whole clip. */
export const hold = (v: V3): K[] => [[0, v]];

/** Stable weighted pick from palette names, clustered at `scale` voxels. */
export function pick(ctx: BuildContext, names: [string, number][], seed: number, scale = 1): (x: number, y: number, z: number) => number {
  const total = names.reduce((s, [, w]) => s + w, 0);
  const idx = names.map(([n, w]) => [ctx.c(n), w / total] as const);
  return (x, y, z) => {
    let h = ctx.hash3(Math.floor(x / scale), Math.floor(y / scale), Math.floor(z / scale), seed);
    for (const [c, w] of idx) {
      if (h < w) return c;
      h -= w;
    }
    return idx[idx.length - 1]![0];
  };
}

/** Fraction-of-hash helper for deterministic per-element choices. */
export function h01(ctx: BuildContext, a: number, b: number, c: number, seed: number): number {
  return ctx.hash3(a, b, c, seed);
}

/**
 * Chunky foliage: fills macro cells of `m` voxels whose centre passes `inside`,
 * then colours by exposure (sunlit tops, shaded undersides) and clustered noise.
 * Returns the set of filled macro cells for later decoration.
 */
export function foliage(
  ctx: BuildContext,
  v: Vol,
  m: number,
  inside: (x: number, y: number, z: number) => number,
  colors: { top: string[]; mid: string[]; under: string[] },
  seed: number,
): void {
  const [x0, y0, z0] = v.min;
  const [x1, y1, z1] = v.max;
  const mx0 = Math.floor(x0 / m);
  const my0 = Math.floor(y0 / m);
  const mz0 = Math.floor(z0 / m);
  const mx1 = Math.floor(x1 / m);
  const my1 = Math.floor(y1 / m);
  const mz1 = Math.floor(z1 / m);
  const filled = new Set<string>();
  const key = (a: number, b: number, c: number) => `${a},${b},${c}`;
  for (let mz = mz0; mz <= mz1; mz++)
    for (let my = my0; my <= my1; my++)
      for (let mx = mx0; mx <= mx1; mx++) {
        const d = inside((mx + 0.5) * m, (my + 0.5) * m, (mz + 0.5) * m);
        if (d > 1) continue;
        // Ragged silhouette: drop some boundary macro cells.
        if (d > 0.82 && ctx.hash3(mx, my, mz, seed + 7) < 0.4) continue;
        filled.add(key(mx, my, mz));
      }
  const top = colors.top.map((n) => ctx.c(n));
  const mid = colors.mid.map((n) => ctx.c(n));
  const under = colors.under.map((n) => ctx.c(n));
  for (const k of filled) {
    const [mx, my, mz] = k.split(",").map(Number) as V3;
    const up = !filled.has(key(mx, my + 1, mz));
    const down = !filled.has(key(mx, my - 1, mz));
    const n = ctx.noise2(mx * 0.45 + my * 0.3, mz * 0.45 - my * 0.2, seed);
    const hsh = ctx.hash3(mx, my, mz, seed);
    let set: number[];
    if (up) set = top;
    else if (down) set = under;
    else set = mid;
    const base = set[Math.min(set.length - 1, Math.floor((n * 0.7 + hsh * 0.3) * set.length))]!;
    for (let z = 0; z < m; z++)
      for (let y = 0; y < m; y++)
        for (let x = 0; x < m; x++) {
          let c = base;
          // Sun-lit rim on the very top layer of exposed tops.
          if (up && y === m - 1 && ctx.hash3(mx * m + x, my, mz * m + z, seed + 3) < 0.3) c = top[top.length - 1]!;
          v.set(mx * m + x, my * m + y, mz * m + z, c);
        }
  }
}
