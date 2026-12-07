/**
 * Dense voxel grid with palette indices (0 = empty) and a small modeling DSL
 * used by the procedural asset sources in assets/source. Coordinates are
 * integer voxels; ranges are inclusive on both ends.
 */
export type Paint = number | ((x: number, y: number, z: number) => number);

export class VoxelGrid {
  readonly sx: number;
  readonly sy: number;
  readonly sz: number;
  readonly data: Uint8Array;

  constructor(sx: number, sy: number, sz: number) {
    if (sx < 1 || sy < 1 || sz < 1 || sx * sy * sz > 16_000_000) throw new Error(`grid: bad size ${sx}x${sy}x${sz}`);
    this.sx = sx;
    this.sy = sy;
    this.sz = sz;
    this.data = new Uint8Array(sx * sy * sz);
  }

  inBounds(x: number, y: number, z: number): boolean {
    return x >= 0 && y >= 0 && z >= 0 && x < this.sx && y < this.sy && z < this.sz;
  }

  get(x: number, y: number, z: number): number {
    return this.inBounds(x, y, z) ? this.data[x + this.sx * (y + this.sy * z)]! : 0;
  }

  set(x: number, y: number, z: number, c: number): void {
    if (this.inBounds(x, y, z)) this.data[x + this.sx * (y + this.sy * z)] = c;
  }

  #paint(x: number, y: number, z: number, p: Paint): void {
    const c = typeof p === "number" ? p : p(x, y, z);
    if (c >= 0) this.set(x, y, z, c);
  }

  box(x0: number, y0: number, z0: number, x1: number, y1: number, z1: number, p: Paint): this {
    for (let z = Math.min(z0, z1); z <= Math.max(z0, z1); z++)
      for (let y = Math.min(y0, y1); y <= Math.max(y0, y1); y++)
        for (let x = Math.min(x0, x1); x <= Math.max(x0, x1); x++) this.#paint(x, y, z, p);
    return this;
  }

  /** Ellipsoid centred on (cx, cy, cz) (may be fractional). */
  ellipsoid(cx: number, cy: number, cz: number, rx: number, ry: number, rz: number, p: Paint): this {
    for (let z = Math.floor(cz - rz); z <= Math.ceil(cz + rz); z++)
      for (let y = Math.floor(cy - ry); y <= Math.ceil(cy + ry); y++)
        for (let x = Math.floor(cx - rx); x <= Math.ceil(cx + rx); x++) {
          const dx = (x + 0.5 - cx) / rx;
          const dy = (y + 0.5 - cy) / ry;
          const dz = (z + 0.5 - cz) / rz;
          if (dx * dx + dy * dy + dz * dz <= 1) this.#paint(x, y, z, p);
        }
    return this;
  }

  /** Vertical cylinder (axis +Y) from y0 to y1 inclusive. */
  cylinderY(cx: number, cz: number, r: number, y0: number, y1: number, p: Paint): this {
    for (let z = Math.floor(cz - r); z <= Math.ceil(cz + r); z++)
      for (let x = Math.floor(cx - r); x <= Math.ceil(cx + r); x++) {
        const dx = x + 0.5 - cx;
        const dz = z + 0.5 - cz;
        if (dx * dx + dz * dz <= r * r) for (let y = y0; y <= y1; y++) this.#paint(x, y, z, p);
      }
    return this;
  }

  /** Recolours or removes existing voxels. Return the new index, 0 to clear, or -1 to keep. */
  recolor(fn: (x: number, y: number, z: number, c: number) => number): this {
    for (let z = 0; z < this.sz; z++)
      for (let y = 0; y < this.sy; y++)
        for (let x = 0; x < this.sx; x++) {
          const c = this.get(x, y, z);
          if (c === 0) continue;
          const n = fn(x, y, z, c);
          if (n >= 0) this.set(x, y, z, n);
        }
    return this;
  }

  /** True when the voxel is set and at least one face is exposed. */
  exposed(x: number, y: number, z: number): boolean {
    return (
      this.get(x, y, z) !== 0 &&
      (this.get(x + 1, y, z) === 0 ||
        this.get(x - 1, y, z) === 0 ||
        this.get(x, y + 1, z) === 0 ||
        this.get(x, y - 1, z) === 0 ||
        this.get(x, y, z + 1) === 0 ||
        this.get(x, y, z - 1) === 0)
    );
  }

  count(): number {
    let n = 0;
    for (const v of this.data) if (v !== 0) n++;
    return n;
  }

  /** Tight bounds of the set voxels, or undefined when empty. */
  bounds(): { min: [number, number, number]; max: [number, number, number] } | undefined {
    let min: [number, number, number] = [Infinity, Infinity, Infinity];
    let max: [number, number, number] = [-Infinity, -Infinity, -Infinity];
    for (let z = 0; z < this.sz; z++)
      for (let y = 0; y < this.sy; y++)
        for (let x = 0; x < this.sx; x++)
          if (this.get(x, y, z) !== 0) {
            min = [Math.min(min[0], x), Math.min(min[1], y), Math.min(min[2], z)];
            max = [Math.max(max[0], x), Math.max(max[1], y), Math.max(max[2], z)];
          }
    return Number.isFinite(min[0]) ? { min, max } : undefined;
  }
}

/** Deterministic PRNG (mulberry32). */
export function rng(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** Stable hash of integer coordinates to [0, 1). */
export function hash3(x: number, y: number, z: number, seed = 0): number {
  let h = Math.imul(x | 0, 0x27d4eb2d) ^ Math.imul(y | 0, 0x165667b1) ^ Math.imul(z | 0, 0x9e3779b1) ^ Math.imul(seed | 0, 0x85ebca77);
  h = Math.imul(h ^ (h >>> 15), 0x2c1b3c6d);
  h = Math.imul(h ^ (h >>> 12), 0x297a2d39);
  h ^= h >>> 15;
  return (h >>> 0) / 4294967296;
}

/** Smooth 2D value noise in [0, 1), for terrain and colour clusters. */
export function valueNoise2(x: number, z: number, seed = 0): number {
  const xi = Math.floor(x);
  const zi = Math.floor(z);
  const fx = x - xi;
  const fz = z - zi;
  const sx = fx * fx * (3 - 2 * fx);
  const sz = fz * fz * (3 - 2 * fz);
  const a = hash3(xi, 0, zi, seed);
  const b = hash3(xi + 1, 0, zi, seed);
  const c = hash3(xi, 0, zi + 1, seed);
  const d = hash3(xi + 1, 0, zi + 1, seed);
  return a + (b - a) * sx + (c - a) * sz + (a - b - c + d) * sx * sz;
}

export function fbm2(x: number, z: number, seed: number, octaves = 4): number {
  let sum = 0;
  let amp = 0.5;
  let freq = 1;
  let norm = 0;
  for (let i = 0; i < octaves; i++) {
    sum += valueNoise2(x * freq, z * freq, seed + i * 101) * amp;
    norm += amp;
    amp *= 0.5;
    freq *= 2;
  }
  return sum / norm;
}
