import { hash3, valueNoise2 } from "../voxel/grid.ts";
import type { MeshData } from "../voxel/mesher.ts";
import { islandPalette, type Palette } from "../voxel/palette.ts";
import { cellHeight, cellSurface, RAMP_DELTA, SURFACES, type Surface, type TerrainData } from "./terrain-data.ts";

/**
 * Terrain mesher: the island as a voxel heightfield.
 *
 * Resolution: tiles of 1/4 m (4 per navigation cell) and heights in voxels of
 * 1/16 m (the asset voxel, ADR 0003), so 8 voxels per 0.5 m height step. Cell
 * heights come straight from TerrainData; tiles add only cosmetic relief
 * (stair treads, garden furrows). Tops and walls are greedy-merged per chunk.
 *
 * Look (Stonehearth-inspired, original palette):
 * - half-metre turf and path blocks, quarter-metre furrows;
 * - bands of earth beneath turf, with exposed rock on deeper cuts;
 * - a two-voxel grass cap at the top of turf edges;
 * - baked contact AO at wall bases and along the foot of each wall.
 *
 * Pure: no DOM, no WebGL. Output is in world metres.
 */

export const TILES_PER_CELL = 4;
export const VOXELS_PER_METER = 16;

export interface TerrainChunk {
  cx: number;
  cz: number;
  mesh: MeshData;
}

const AO = [0.6, 0.76, 0.89, 1];
/** Wall-foot darkening (bottom vertices of the lowest wall row). */
const WALL_FOOT = 0.7;

interface Field {
  tw: number;
  td: number;
  /** Tile top height in voxels (1/16 m). */
  top: Int16Array;
  /** Surface per tile. */
  surf: Uint8Array;
}

const SURF_ID = Object.fromEntries(SURFACES.map((n, i) => [n, i])) as Record<Surface, number>;
const SURF_NAMES = Object.keys(SURF_ID) as Surface[];

export function buildField(t: TerrainData): Field {
  const tw = t.gridWidth * TILES_PER_CELL;
  const td = t.gridDepth * TILES_PER_CELL;
  const top = new Int16Array(tw * td);
  const surf = new Uint8Array(tw * td);
  const vps = Math.round(t.heightStepMeters * VOXELS_PER_METER);
  const ramps = new Map<number, (typeof t.ramps)[number]>();
  for (const r of t.ramps) ramps.set(r.z * t.gridWidth + r.x, r);
  for (let tz = 0; tz < td; tz++)
    for (let tx = 0; tx < tw; tx++) {
      const cx = Math.floor(tx / TILES_PER_CELL);
      const cz = Math.floor(tz / TILES_PER_CELL);
      const ix = tx % TILES_PER_CELL;
      const iz = tz % TILES_PER_CELL;
      const s = cellSurface(t, cx, cz);
      let h = cellHeight(t, cx, cz) * vps;
      const ramp = ramps.get(cz * t.gridWidth + cx);
      if (ramp) {
        // Four treads rising toward the high neighbour; the last is level with it.
        const [dx, dz] = RAMP_DELTA[ramp.dir];
        const along = dx > 0 ? ix : dx < 0 ? TILES_PER_CELL - 1 - ix : dz > 0 ? iz : TILES_PER_CELL - 1 - iz;
        h += Math.round(((along + 1) / TILES_PER_CELL) * vps);
      } else if (s === "tilled" && iz % 2 === 0) {
        h += 1; // furrow ridges
      }
      top[tz * tw + tx] = h;
      surf[tz * tw + tx] = SURF_ID[s];
    }
  return { tw, td, top, surf };
}

function topAt(f: Field, tx: number, tz: number): number {
  const x = Math.min(f.tw - 1, Math.max(0, tx));
  const z = Math.min(f.td - 1, Math.max(0, tz));
  return f.top[z * f.tw + x]!;
}

function surfAt(f: Field, tx: number, tz: number): Surface {
  const x = Math.min(f.tw - 1, Math.max(0, tx));
  const z = Math.min(f.td - 1, Math.max(0, tz));
  return SURF_NAMES[f.surf[z * f.tw + x]!]!;
}

export interface TerrainColors {
  top(f: Field, tx: number, tz: number, t: TerrainData): number;
  wall(f: Field, tx: number, tz: number, yVox: number, depth: number, seaVox: number): number;
}

export function islandColors(p: Palette): TerrainColors {
  const c = (n: string) => p.index(n);
  const grass = [c("grass.dark"), c("grass.mid"), c("grass.mid"), c("grass.light"), c("grass.warm")];
  const meadow = [c("grass.mid"), c("grass.light"), c("grass.light"), c("grass.warm")];
  const sand = [c("sand.mid"), c("sand.mid"), c("sand.light"), c("sand.dark")];
  const path = [c("path.mid"), c("path.mid"), c("path.dark")];
  const stoneTop = [c("stone.mid"), c("stone.light"), c("stone.mid"), c("stone.dark")];
  const dirtBands = [c("dirt.light"), c("dirt.mid"), c("dirt.mid"), c("dirt.dark")];
  const stoneBands = [c("stone.mid"), c("stone.dark"), c("stone.mid"), c("stone.light")];
  const forest = [c("forest.floor_dark"), c("forest.floor"), c("forest.floor"), c("forest.moss")];
  const autumn = [c("grass.autumn"), c("grass.autumn"), c("grass.mid"), c("grass.warm")];
  const litter = [c("leaf.litter_orange"), c("leaf.litter_red"), c("leaf.litter_gold")];
  const clay = [c("clay.dark"), c("clay.mid"), c("clay.mid"), c("clay.light")];
  const clayBands = [c("clay.mid"), c("clay.dark"), c("clay.mid"), c("clay.light")];
  const marsh = [c("marsh.mud"), c("marsh.wet"), c("marsh.grass"), c("marsh.grass")];
  const rockTop = [c("rock.mid"), c("rock.light"), c("rock.mid"), c("rock.dark")];
  const rockBands = [c("rock.mid"), c("rock.dark"), c("rock.deep"), c("rock.dark"), c("rock.mid"), c("rock.light")];
  const dune = [c("dune.light"), c("sand.light"), c("dune.light"), c("sand.mid")];
  const glade = [c("glade.moss_dark"), c("glade.moss"), c("glade.moss"), c("forest.moss")];
  const pick = (arr: number[], v: number) => arr[Math.min(arr.length - 1, Math.floor(v * arr.length))]!;
  return {
    top(f, tx, tz) {
      const s = surfAt(f, tx, tz);
      // Give each block its own colour on the landscape. Tilled ridges use the finer tread grid.
      if (s !== "tilled") {
        const block = s === "grass" || s === "meadow" || s === "path" ? TILES_PER_CELL / 2 : TILES_PER_CELL;
        tx -= tx % block;
        tz -= tz % block;
      }
      const n = valueNoise2(tx / 13, tz / 13, 7) * 0.82 + hash3(tx, 0, tz, 3) * 0.18;
      const blockTone = hash3(tx, 0, tz, 17);
      switch (s) {
        case "grass":
          return pick(grass, blockTone);
        case "meadow":
          return pick(meadow, blockTone);
        case "sand":
          return pick(sand, n);
        case "dirt":
          return hash3(tx, 2, tz, 5) < 0.3 ? c("dirt.light") : c("dirt.mid");
        case "path": {
          return pick(path, blockTone);
        }
        case "stone":
          return hash3(tx, 4, tz, 2) < 0.12 ? c("stone.moss") : pick(stoneTop, n);
        case "tilled": {
          // Ridges crumbly and mixed, furrows dark and damp: reads as soil, not boards.
          const h = hash3(tx, 6, tz, 9);
          if (tz % 2 === 0) return h < 0.45 ? c("soil.tilled") : h < 0.85 ? c("soil.tilled_dark") : c("dirt.dark");
          return h < 0.6 ? c("soil.wet") : c("soil.tilled_dark");
        }
        case "pond_bed":
          return n < 0.5 ? c("soil.wet") : c("sand.wet");
        case "forest":
          return hash3(tx, 8, tz, 3) < 0.09 ? c("forest.needles") : pick(forest, n);
        case "autumn": {
          const l = hash3(tx, 9, tz, 4);
          return l < 0.2 ? litter[Math.floor(hash3(tx, 10, tz, 5) * 3)]! : pick(autumn, n);
        }
        case "clay":
          return pick(clay, n);
        case "marsh":
          return pick(marsh, n);
        case "rock":
          return hash3(tx, 11, tz, 6) < 0.06 ? c("stone.moss") : pick(rockTop, n);
        case "dune":
          return hash3(tx, 12, tz, 7) < 0.07 ? c("dune.grass") : pick(dune, n);
        case "glade":
          return hash3(tx, 13, tz, 8) < 0.05 ? c("glade.lichen") : pick(glade, n);
      }
    },
    wall(f, tx, tz, y, depth, seaVox) {
      const s = surfAt(f, tx, tz);
      const grassy = s === "grass" || s === "meadow" || s === "forest" || s === "autumn" || s === "marsh" || s === "glade";
      if (grassy || s === "dirt" || s === "path") {
        if (grassy && depth < 2) return c("grass.lip");
        const x = Math.floor(tx / TILES_PER_CELL);
        const z = Math.floor(tz / TILES_PER_CELL);
        const course = Math.floor(depth / 8);
        return depth < 24 ? pick(dirtBands, hash3(x, course, z, 18)) : pick(stoneBands, hash3(x, course, z, 19));
      }
      if (s === "sand") return y <= seaVox + 1 ? c("sand.wet") : depth < 2 ? c("sand.light") : c("sand.dark");
      if (s === "dune") return y <= seaVox + 1 ? c("sand.wet") : depth < 2 ? c("dune.light") : c("sand.mid");
      if (s === "clay") return clayBands[(((y >> 2) % 4) + 4) % 4]!;
      if (s === "rock") {
        // Cool basalt strata, 4-voxel bands with hand-cut offsets.
        const band = Math.floor((y + (hash3(tx, 5, tz, 4) < 0.3 ? 2 : 0)) / 4);
        return hash3(tx, y, tz, 14) < 0.04 ? c("rock.light") : rockBands[((band % 6) + 6) % 6]!;
      }
      if (y < 8 || s === "stone" || s === "pond_bed") {
        // Stone strata: 3-voxel bands, offset per strip so lines stay hand-cut.
        const band = Math.floor((y + (hash3(tx, 5, tz, 4) < 0.25 ? 1 : 0)) / 3);
        const pebble = hash3(tx, y, tz, 13) < 0.05;
        return pebble ? c("stone.light") : stoneBands[((band % 4) + 4) % 4]!;
      }
      const band = Math.floor((y + (hash3(tx, 6, tz, 8) < 0.3 ? 1 : 0)) / 4);
      if (hash3(tx, y >> 2, tz, 21) < 0.035) return c("stone.mid");
      return dirtBands[((band % 4) + 4) % 4]!;
    },
  };
}

/**
 * Far-view colours: two-metre patches within matching surfaces, wall
 * strata in 4-voxel bands, and the deep sea floor in one tone. Heights are
 * untouched, so the coarse mesh has exactly the fine mesh's silhouette (it
 * also serves as the shadow caster) with fewer than a quarter of the triangles.
 */
export function coarseColors(base: TerrainColors, palette: Palette, deepVox = -16): TerrainColors {
  const snap = (v: number) => v - (((v % TILES_PER_CELL) + TILES_PER_CELL) % TILES_PER_CELL);
  const deep = palette.index("sand.dark");
  return {
    top(f, tx, tz, t) {
      const x = snap(tx);
      const z = snap(tz);
      if (topAt(f, x, z) <= deepVox) return deep;
      const ax = x - x % (2 * TILES_PER_CELL);
      const az = z - z % (2 * TILES_PER_CELL);
      return surfAt(f, ax, az) === surfAt(f, x, z) ? base.top(f, ax, az, t) : base.top(f, x, z, t);
    },
    wall: (f, tx, tz, y, depth, seaVox) => base.wall(f, snap(tx), snap(tz), y & ~3, depth & ~3, seaVox),
  };
}

class Builder {
  pos: number[] = [];
  col: number[] = [];
  idx: number[] = [];
  readonly palette: Palette;
  constructor(palette: Palette) {
    this.palette = palette;
  }
  quad(corners: number[][], color: number, shade: [number, number, number, number], flipWinding: boolean): void {
    const lin = this.palette.get(color).linear;
    const base = this.pos.length / 3;
    for (let i = 0; i < 4; i++) {
      const p = corners[i]!;
      this.pos.push(p[0]!, p[1]!, p[2]!);
      const s = shade[i]!;
      this.col.push(lin[0] * s, lin[1] * s, lin[2] * s);
    }
    const flip = shade[0] + shade[2] < shade[1] + shade[3];
    const tri = flip ? [0, 1, 3, 1, 2, 3] : [0, 1, 2, 0, 2, 3];
    if (flipWinding) for (let k = 0; k < 6; k += 3) this.idx.push(base + tri[k]!, base + tri[k + 2]!, base + tri[k + 1]!);
    else for (const k of tri) this.idx.push(base + k);
  }
  finish(): MeshData {
    const n = this.pos.length / 3;
    const normals = new Float32Array(n * 3);
    return {
      positions: new Float32Array(this.pos),
      normals,
      colors: new Float32Array(this.col),
      fx: new Float32Array(n * 2),
      indices: new Uint32Array(this.idx),
      vertexCount: n,
      triangleCount: this.idx.length / 3,
    };
  }
}

/**
 * Meshes the terrain in square chunks of `chunkCells` cells. Chunks are
 * independent, so a future data change (digging, construction) re-meshes one.
 */
export function meshTerrain(t: TerrainData, chunkCells = 16, palette: Palette = islandPalette, colors = islandColors(palette)): TerrainChunk[] {
  const f = buildField(t);
  const out: TerrainChunk[] = [];
  for (let cz = 0; cz < t.gridDepth; cz += chunkCells)
    for (let cx = 0; cx < t.gridWidth; cx += chunkCells) {
      const mesh = meshChunk(t, f, colors, palette, cx * TILES_PER_CELL, cz * TILES_PER_CELL, chunkCells * TILES_PER_CELL);
      if (mesh.vertexCount) out.push({ cx: cx / chunkCells, cz: cz / chunkCells, mesh });
    }
  return out;
}

export interface TerrainChunkLevels {
  cx: number;
  cz: number;
  /** Per-tile colours, for near views. */
  fine: MeshData;
  /** Per-cell colours (coarseColors), for far views and the shadow pass. */
  coarse: MeshData;
}

/** Both colour levels per chunk, sharing one field. */
export function meshTerrainLevels(t: TerrainData, chunkCells = 32, palette: Palette = islandPalette): TerrainChunkLevels[] {
  const f = buildField(t);
  const fine = islandColors(palette);
  const coarse = coarseColors(fine, palette);
  const out: TerrainChunkLevels[] = [];
  const n = chunkCells * TILES_PER_CELL;
  for (let cz = 0; cz < t.gridDepth; cz += chunkCells)
    for (let cx = 0; cx < t.gridWidth; cx += chunkCells) {
      const a = meshChunk(t, f, fine, palette, cx * TILES_PER_CELL, cz * TILES_PER_CELL, n);
      if (!a.vertexCount) continue;
      const b = meshChunk(t, f, coarse, palette, cx * TILES_PER_CELL, cz * TILES_PER_CELL, n, false);
      out.push({ cx: cx / chunkCells, cz: cz / chunkCells, fine: a, coarse: b });
    }
  return out;
}

function meshChunk(t: TerrainData, f: Field, colors: TerrainColors, palette: Palette, tx0: number, tz0: number, n: number, bakeContactAO = true): MeshData {
  const b = new Builder(palette);
  const tile = t.cellSizeMeters / TILES_PER_CELL;
  const vox = 1 / VOXELS_PER_METER;
  const ox = t.origin.x;
  const oz = t.origin.z;
  const oy = t.origin.y;
  const seaVox = Math.round(t.seaLevelMeters * VOXELS_PER_METER);

  // ---- Tops: greedy over tiles with key = (height, colour, AO corners).
  const keys = new Float64Array(n * n);
  const aoAt = (tx: number, tz: number, h: number, cx: number, cz: number) => {
    // Lattice corner (cx, cz) ∈ {0,1}² of tile (tx, tz); neighbours in the corner's quadrant.
    const sx = cx ? 1 : -1;
    const sz = cz ? 1 : -1;
    const s1 = topAt(f, tx + sx, tz) > h ? 1 : 0;
    const s2 = topAt(f, tx, tz + sz) > h ? 1 : 0;
    const c = topAt(f, tx + sx, tz + sz) > h ? 1 : 0;
    return s1 && s2 ? 0 : 3 - (s1 + s2 + c);
  };
  for (let z = 0; z < n; z++)
    for (let x = 0; x < n; x++) {
      const tx = tx0 + x;
      const tz = tz0 + z;
      const h = topAt(f, tx, tz);
      const color = colors.top(f, tx, tz, t);
      // At island distance these quarter-metre contact shadows fall below the LOD pixel threshold.
      // A uniformly lit top can merge across the plateau while retaining every tread and ledge.
      const cornerBits = bakeContactAO
        ? aoAt(tx, tz, h, 0, 0) |
          (aoAt(tx, tz, h, 1, 0) << 2) |
          (aoAt(tx, tz, h, 1, 1) << 4) |
          (aoAt(tx, tz, h, 0, 1) << 6)
        : 0xff;
      // height offset keeps keys positive; colour < 256; AO 4 × 2 bits.
      keys[z * n + x] = (h + 512) * 2 ** 16 + color * 256 + cornerBits;
    }
  for (let z = 0; z < n; z++)
    for (let x = 0; x < n; ) {
      const key = keys[z * n + x]!;
      if (key < 0) {
        x++;
        continue;
      }
      const aoBits = key % 256;
      const a = [aoBits & 3, (aoBits >> 2) & 3, (aoBits >> 4) & 3, (aoBits >> 6) & 3] as const;
      const canX = a[0] === a[1] && a[3] === a[2];
      const canZ = a[0] === a[3] && a[1] === a[2];
      let w = 1;
      if (canX) while (x + w < n && keys[z * n + x + w] === key) w++;
      let d = 1;
      if (canZ)
        outer: while (z + d < n) {
          for (let k = 0; k < w; k++) if (keys[(z + d) * n + x + k] !== key) break outer;
          d++;
        }
      for (let zz = 0; zz < d; zz++) for (let xx = 0; xx < w; xx++) keys[(z + zz) * n + x + xx] = -1;
      const h = Math.floor(key / 2 ** 16) - 512;
      const color = Math.floor(key / 256) % 256;
      const y = oy + h * vox;
      const x0 = ox + (tx0 + x) * tile;
      const z0 = oz + (tz0 + z) * tile;
      const x1 = x0 + w * tile;
      const z1 = z0 + d * tile;
      // Corners (x0,z0) (x1,z0) (x1,z1) (x0,z1); facing +Y needs (x0,z0)→(x0,z1)→(x1,z1) CCW from above.
      b.quad(
        [
          [x0, y, z0],
          [x1, y, z0],
          [x1, y, z1],
          [x0, y, z1],
        ],
        color,
        [AO[a[0]]!, AO[a[1]]!, AO[a[2]]!, AO[a[3]]!],
        true,
      );
      x += w;
    }

  // ---- Walls: for each of four directions and each tile line, a (u, y) mask.
  const dirs = [
    { dx: 1, dz: 0 },
    { dx: -1, dz: 0 },
    { dx: 0, dz: 1 },
    { dx: 0, dz: -1 },
  ] as const;
  for (const { dx, dz } of dirs) {
    const alongX = dz !== 0; // wall runs along x when it faces ±z
    for (let line = 0; line < n; line++) {
      // Height range on this line.
      let lo = Infinity;
      let hi = -Infinity;
      for (let u = 0; u < n; u++) {
        const tx = tx0 + (alongX ? u : line);
        const tz = tz0 + (alongX ? line : u);
        const hin = topAt(f, tx, tz);
        const hout = topAt(f, tx + dx, tz + dz);
        if (hin > hout) {
          lo = Math.min(lo, hout);
          hi = Math.max(hi, hin);
        }
      }
      if (!Number.isFinite(lo)) continue;
      const rows = hi - lo;
      const mask = new Int32Array(n * rows);
      for (let u = 0; u < n; u++) {
        const tx = tx0 + (alongX ? u : line);
        const tz = tz0 + (alongX ? line : u);
        const hin = topAt(f, tx, tz);
        const hout = topAt(f, tx + dx, tz + dz);
        for (let y = hout; y < hin; y++) {
          const color = colors.wall(f, tx, tz, y, hin - 1 - y, seaVox);
          const foot = bakeContactAO && y === hout ? 256 : 0;
          mask[(y - lo) * n + u] = color + foot + 1;
        }
      }
      for (let r = 0; r < rows; r++)
        for (let u = 0; u < n; ) {
          const key = mask[r * n + u]!;
          if (key === 0) {
            u++;
            continue;
          }
          let w = 1;
          while (u + w < n && mask[r * n + u + w] === key) w++;
          let h = 1;
          const foot = (key - 1) & 256;
          if (!foot)
            outer: while (r + h < rows) {
              for (let k = 0; k < w; k++) if (mask[(r + h) * n + u + k] !== key) break outer;
              h++;
            }
          for (let rr = 0; rr < h; rr++) for (let k = 0; k < w; k++) mask[(r + rr) * n + u + k] = 0;
          const color = (key - 1) & 255;
          const y0 = oy + (lo + r) * vox;
          const y1 = y0 + h * vox;
          const shadeBottom = foot ? WALL_FOOT : 1;
          let corners: number[][];
          if (alongX) {
            const zPlane = oz + (tz0 + line + (dz > 0 ? 1 : 0)) * tile;
            const xa = ox + (tx0 + u) * tile;
            const xb = xa + w * tile;
            corners = [
              [xa, y0, zPlane],
              [xb, y0, zPlane],
              [xb, y1, zPlane],
              [xa, y1, zPlane],
            ];
            // Normal +z: (xa,y0)→(xb,y0)→(xb,y1) is CCW seen from +z.
            b.quad(corners, color, [shadeBottom, shadeBottom, 1, 1], dz < 0);
          } else {
            const xPlane = ox + (tx0 + line + (dx > 0 ? 1 : 0)) * tile;
            const za = oz + (tz0 + u) * tile;
            const zb = za + w * tile;
            corners = [
              [xPlane, y0, za],
              [xPlane, y0, zb],
              [xPlane, y1, zb],
              [xPlane, y1, za],
            ];
            // Normal +x: (za,y0)→(zb,y0)→(zb,y1) is CW seen from +x, so flip for +x.
            b.quad(corners, color, [shadeBottom, shadeBottom, 1, 1], dx > 0);
          }
          u += w;
        }
    }
  }
  return b.finish();
}
