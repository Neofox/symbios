import type { VoxelGrid } from "./grid.ts";
import type { Palette } from "./palette.ts";

/**
 * Greedy voxel mesher with baked ambient occlusion. The corner AO, diagonal and greedy merge
 * rules below are shared with the block mesher (scene/blocks/mesher.ts).
 *
 * Only exposed faces are emitted, and coplanar neighbours with the same colour
 * and AO pattern merge into one quad (never one mesh per voxel). AO uses the
 * classic three-neighbour corner rule and is multiplied into the vertex colour,
 * so the voxel depth reads in any glTF viewer. A merge is allowed only along
 * the directions in which the face's AO pattern is constant, so merged quads
 * interpolate exactly as the unit faces would.
 *
 * Output is in metres, relative to `pivotVoxel` (the asset pivot: bottom
 * centre of the footprint, ADR 0003). Pure: no DOM, no WebGL.
 */
export interface MeshData {
  positions: Float32Array;
  normals: Float32Array;
  /** Linear RGB, 0..1, AO applied. */
  colors: Float32Array;
  /** Per vertex: [sway weight, emissive], 0..1. */
  fx: Float32Array;
  indices: Uint32Array;
  vertexCount: number;
  triangleCount: number;
}

export interface MeshOptions {
  voxelSize: number;
  /** Pivot in voxel units (may be fractional, e.g. 4.5 for a 9-wide footprint centre). */
  pivotVoxel: [number, number, number];
  /** Brightness at AO level 0..3 (3 = unoccluded). */
  aoCurve?: [number, number, number, number];
  /** Sway weight ramps from 0 at this voxel height to full at swayFromY + swayRamp. */
  swayFromY?: number;
  swayRamp?: number;
}

const DEFAULT_AO: [number, number, number, number] = [0.52, 0.7, 0.86, 1];

export function meshVoxels(grid: VoxelGrid, palette: Palette, opts: MeshOptions): MeshData {
  const ao = opts.aoCurve ?? DEFAULT_AO;
  const vs = opts.voxelSize;
  const [px, py, pz] = opts.pivotVoxel;
  const swayFrom = opts.swayFromY ?? 0;
  const swayRamp = Math.max(1, opts.swayRamp ?? grid.sy);
  const dims = [grid.sx, grid.sy, grid.sz] as const;

  const pos: number[] = [];
  const nor: number[] = [];
  const col: number[] = [];
  const fx: number[] = [];
  const idx: number[] = [];

  const solid = (x: number, y: number, z: number) => grid.get(x, y, z) !== 0;
  const p = [0, 0, 0];
  const q = [0, 0, 0];

  for (let d = 0; d < 3; d++) {
    const u = (d + 1) % 3;
    const v = (d + 2) % 3;
    const du = dims[u]!;
    const dv = dims[v]!;
    const mask = new Int32Array(du * dv);
    for (const s of [1, -1] as const) {
      for (let i = 0; i < dims[d]!; i++) {
        // Build the face mask for this slice.
        mask.fill(0);
        for (let k = 0; k < dv; k++)
          for (let j = 0; j < du; j++) {
            p[d] = i;
            p[u] = j;
            p[v] = k;
            const c = grid.get(p[0]!, p[1]!, p[2]!);
            if (c === 0) continue;
            q[0] = p[0]!;
            q[1] = p[1]!;
            q[2] = p[2]!;
            q[d] = i + s;
            if (solid(q[0]!, q[1]!, q[2]!)) continue;
            // AO at the four corners, sampled in the layer in front of the face.
            const a = [0, 0, 0, 0];
            const corners = [
              [-1, -1],
              [1, -1],
              [1, 1],
              [-1, 1],
            ] as const;
            for (let ci = 0; ci < 4; ci++) {
              const [cu, cv] = corners[ci]!;
              const t = [q[0]!, q[1]!, q[2]!];
              t[u] = t[u]! + cu;
              const s1 = solid(t[0]!, t[1]!, t[2]!) ? 1 : 0;
              const t2 = [q[0]!, q[1]!, q[2]!];
              t2[v] = t2[v]! + cv;
              const s2 = solid(t2[0]!, t2[1]!, t2[2]!) ? 1 : 0;
              const t3 = [q[0]!, q[1]!, q[2]!];
              t3[u] = t3[u]! + cu;
              t3[v] = t3[v]! + cv;
              const s3 = solid(t3[0]!, t3[1]!, t3[2]!) ? 1 : 0;
              a[ci] = cornerAo(s1, s2, s3);
            }
            mask[j + k * du] = c | (a[0]! << 8) | (a[1]! << 10) | (a[2]! << 12) | (a[3]! << 14);
          }
        greedyMerge(mask, du, dv, (key) => aoMerge(key >> 8), (j, k, w, h, key) =>
          emitQuad(d, u, v, s, i, j, k, w, h, key & 255, [(key >> 8) & 3, (key >> 10) & 3, (key >> 12) & 3, (key >> 14) & 3]),
        );
      }
    }
  }

  function emitQuad(
    d: number,
    u: number,
    v: number,
    s: 1 | -1,
    i: number,
    j: number,
    k: number,
    w: number,
    h: number,
    color: number,
    a: [number, number, number, number],
  ) {
    const plane = i + (s > 0 ? 1 : 0);
    const cornerUV = [
      [j, k],
      [j + w, k],
      [j + w, k + h],
      [j, k + h],
    ] as const;
    const entry = palette.get(color);
    const base = pos.length / 3;
    for (let ci = 0; ci < 4; ci++) {
      const c = [0, 0, 0];
      c[d] = plane;
      c[u] = cornerUV[ci]![0];
      c[v] = cornerUV[ci]![1];
      pos.push((c[0]! - px) * vs, (c[1]! - py) * vs, (c[2]! - pz) * vs);
      const n = [0, 0, 0];
      n[d] = s;
      nor.push(n[0]!, n[1]!, n[2]!);
      const f = ao[a[ci]!]!;
      // Emissive voxels keep their full colour: they are light sources.
      const g = entry.emissive > 0 ? 1 : f;
      col.push(entry.linear[0] * g, entry.linear[1] * g, entry.linear[2] * g);
      const sway = entry.sway * Math.min(1, Math.max(0, (c[1]! - swayFrom) / swayRamp));
      fx.push(sway, entry.emissive);
    }
    // Flip the diagonal to keep AO interpolation symmetric.
    const flip = flipsDiagonal(a[0], a[1], a[2], a[3]);
    const tri = flip ? [0, 1, 3, 1, 2, 3] : [0, 1, 2, 0, 2, 3];
    if (s < 0) {
      // Reverse winding for faces looking down the negative axis.
      for (let t = 0; t < 6; t += 3) idx.push(base + tri[t]!, base + tri[t + 2]!, base + tri[t + 1]!);
    } else for (const t of tri) idx.push(base + t);
  }

  return {
    positions: new Float32Array(pos),
    normals: new Float32Array(nor),
    colors: new Float32Array(col),
    fx: new Float32Array(fx),
    indices: new Uint32Array(idx),
    vertexCount: pos.length / 3,
    triangleCount: idx.length / 3,
  };
}

/**
 * Corner AO level from the two side neighbours and the corner neighbour of a vertex, each 1 when
 * solid, sampled in the layer in front of the face: 3 is unoccluded, 0 is an inside corner.
 */
export function cornerAo(side1: number, side2: number, corner: number): number {
  return side1 && side2 ? 0 : 3 - (side1 + side2 + corner);
}

/**
 * Which diagonal splits a quad with corner AO levels a0..a3 (corners in order around the quad):
 * true for the 1-3 diagonal. Splitting along the brighter pair keeps the interpolation symmetric.
 */
export function flipsDiagonal(a0: number, a1: number, a2: number, a3: number): boolean {
  return a0 + a2 < a1 + a3;
}

/**
 * Merge directions allowed by four corner AO levels packed as 2 bits each (corner 0 lowest):
 * bit 1 when they are constant along u (a0 = a1 and a3 = a2), bit 2 along v (a0 = a3, a1 = a2).
 * A merge is allowed only where the pattern is constant, so merged quads interpolate exactly as
 * the unit faces would.
 */
export function aoMerge(ao: number): number {
  const a0 = ao & 3;
  const a1 = (ao >> 2) & 3;
  const a2 = (ao >> 4) & 3;
  const a3 = (ao >> 6) & 3;
  return (a0 === a1 && a3 === a2 ? 1 : 0) | (a0 === a3 && a1 === a2 ? 2 : 0);
}

/**
 * Greedy rectangle merge over a du x dv mask of face keys (0 = no face, index j + k * du).
 * Equal neighbours merge along u first, then whole rows along v, each only where
 * `along(key)` allows it (bit 1: u, bit 2: v). Calls `emit` once per rectangle and clears the mask.
 */
export function greedyMerge(
  mask: Int32Array,
  du: number,
  dv: number,
  along: (key: number) => number,
  emit: (j: number, k: number, w: number, h: number, key: number) => void,
): void {
  for (let k = 0; k < dv; k++)
    for (let j = 0; j < du; ) {
      const key = mask[j + k * du]!;
      if (key === 0) {
        j++;
        continue;
      }
      const can = along(key);
      let w = 1;
      if (can & 1) while (j + w < du && mask[j + w + k * du] === key) w++;
      let h = 1;
      if (can & 2) {
        outer: while (k + h < dv) {
          for (let x = 0; x < w; x++) if (mask[j + x + (k + h) * du] !== key) break outer;
          h++;
        }
      }
      for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) mask[j + x + (k + y) * du] = 0;
      emit(j, k, w, h, key);
      j += w;
    }
}

/** Number of exposed unit faces (what a naive one-quad-per-face mesher would emit). */
export function countExposedFaces(grid: VoxelGrid): number {
  let n = 0;
  for (let z = 0; z < grid.sz; z++)
    for (let y = 0; y < grid.sy; y++)
      for (let x = 0; x < grid.sx; x++) {
        if (grid.get(x, y, z) === 0) continue;
        if (grid.get(x + 1, y, z) === 0) n++;
        if (grid.get(x - 1, y, z) === 0) n++;
        if (grid.get(x, y + 1, z) === 0) n++;
        if (grid.get(x, y - 1, z) === 0) n++;
        if (grid.get(x, y, z + 1) === 0) n++;
        if (grid.get(x, y, z - 1) === 0) n++;
      }
  return n;
}
