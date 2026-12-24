import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { gunzipSync } from "node:zlib";
import {
  WET_BYTES,
  chunkFingerprint,
  encodeRuns,
  encodeWet,
  parse,
  worldFingerprint,
  type BlockChunk,
  type BlockPos,
  type BlockRules,
  type BlockWorld,
  type WaterBody,
} from "@symbios/contracts";
import vectors from "../../../../../tests/contracts/testdata/block-vectors.json" with { type: "json" };
import { Box3, PerspectiveCamera, Raycaster, Vector3 } from "three";
import { describe, expect, it } from "vitest";
import fieldManifest from "../../../../../worlds/fieldlab/manifest.json" with { type: "json" };
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import studyRamps from "../../../../../assets/source/blocks/study-ramps.json" with { type: "json" };
import { AO_CURVE, BAND_LAYERS, BLOCK_LOOKS, LIP_VOXELS, VOXELS_PER_BLOCK } from "../../../../../assets/source/blocks/looks.ts";
import { COTTAGE_MATERIALS, cottage } from "../../../../../assets/source/terrain/templates/cottage.ts";
import { ruinedArch, ruinWall, stoneAltar, watchtower } from "../../../../../assets/source/terrain/templates/ruins.ts";
import { voxelMaterial } from "../render/materials.ts";
import { BlockTerrain, SHADOW_LAYER, underground } from "../render/terrain-lod.ts";
import { islandPalette } from "../voxel/palette.ts";
import {
  BlockRegions,
  compileLooks,
  dirtyChunks,
  FACE_AXIS,
  FACE_SIGN,
  meshChunk,
  quadIndices,
  REGION_CHUNKS,
  topTone,
  WET_SHADE,
  type BlockLooks,
  type BlockMesh,
} from "./mesher.ts";
import { Ground } from "./ground.ts";
import { BlockStore } from "./store.ts";
import type { BlockPublication } from "./sync.ts";
import { contactWet, fillVolumes } from "./test-fixture.ts";

const islandRules = (): BlockRules => structuredClone(parse("WorldManifest", islandManifest).blocks);
const LOOKS: BlockLooks = compileLooks(islandRules().materials);
const SLUGS = islandRules().materials.map((m) => m.slug);
const mat = (slug: string): number => {
  const m = SLUGS.indexOf(slug);
  if (m < 0) throw new Error(`unknown material ${slug}`);
  return m;
};
const CATEGORY = islandRules().materials.map((m) => m.category);
const isSolid = (m: number): boolean => CATEGORY[m] === "ground" || CATEGORY[m] === "building" || CATEGORY[m] === "bedrock";
const BM = 0.5;

// ---- fixtures ----

type Vec = { x: number; y: number; z: number };

/** A dense test world: blocks by slug, built into a verified store. */
class Dense {
  readonly size: Vec;
  readonly origin: Vec;
  readonly data: Uint16Array;

  constructor(size: Vec, origin: Vec = { x: -4, y: -2, z: -4 }, data?: Uint16Array) {
    this.size = size;
    this.origin = origin;
    this.data = data ?? new Uint16Array(size.x * size.y * size.z);
  }

  clone(): Dense {
    return new Dense(this.size, this.origin, this.data.slice());
  }

  inside(x: number, y: number, z: number): boolean {
    return x >= 0 && y >= 0 && z >= 0 && x < this.size.x && y < this.size.y && z < this.size.z;
  }

  get(x: number, y: number, z: number): number {
    return this.data[x + this.size.x * (z + this.size.z * y)]!;
  }

  set(x: number, y: number, z: number, slug: string): this {
    this.data[x + this.size.x * (z + this.size.z * y)] = mat(slug);
    return this;
  }

  /** Fills the inclusive box with `slug`. */
  box(x0: number, y0: number, z0: number, x1: number, y1: number, z1: number, slug: string): this {
    for (let y = y0; y <= y1; y++) for (let z = z0; z <= z1; z++) for (let x = x0; x <= x1; x++) this.set(x, y, z, slug);
    return this;
  }

  /** Solid for meshing: outside the volume is air, except below its floor. */
  solidAt(x: number, y: number, z: number): boolean {
    if (y < 0) return true;
    if (!this.inside(x, y, z)) return false;
    return isSolid(this.get(x, y, z));
  }

  rules(): BlockRules {
    const r = islandRules();
    r.volume = { origin: this.origin, blockMeters: BM, size: this.size, chunkSize: 16 };
    return r;
  }

  /**
   * One pool body per call of `water`, anchored at the smallest water cell index, holding the
   * volume its level gives; wettable cells beside water are wet (plan 5, W1, W8).
   */
  store(levelMm = 0, rules = this.rules()): BlockStore {
    const s = this.size;
    const slugs = rules.materials.map((m) => m.slug);
    let water: WaterBody[] = [];
    const W = slugs.indexOf("water");
    for (let i = 0; i < this.data.length; i++) {
      if (this.data[i] === W) {
        const x = i % s.x;
        const z = Math.floor(i / s.x) % s.z;
        const y = Math.floor(i / (s.x * s.z));
        water.push({ id: "wb_pond", kind: "pool", anchor: { x, y, z }, levelMm, volumeLiters: 0, falls: [] });
        break;
      }
    }
    water = fillVolumes(water, this.data, s, rules);
    const wetAt = contactWet(this.data, s, rules);
    const n = { x: s.x / 16, y: s.y / 16, z: s.z / 16 };
    const chunks: BlockChunk[] = [];
    const fps: string[] = [];
    for (let cy = 0; cy < n.y; cy++)
      for (let cz = 0; cz < n.z; cz++)
        for (let cx = 0; cx < n.x; cx++) {
          const values = new Uint16Array(4096);
          const bits = new Uint8Array(WET_BYTES);
          let wet = false;
          for (let y = 0; y < 16; y++)
            for (let z = 0; z < 16; z++)
              for (let x = 0; x < 16; x++) {
                const k = x + 16 * (z + 16 * y);
                values[k] = this.get(cx * 16 + x, cy * 16 + y, cz * 16 + z);
                if (wetAt(cx * 16 + x, cy * 16 + y, cz * 16 + z)) {
                  bits[k >> 3]! |= 1 << (k & 7);
                  wet = true;
                }
              }
          const fingerprint = chunkFingerprint(values, wet ? bits : null);
          fps.push(fingerprint);
          if (values.every((v) => v === 0)) continue;
          chunks.push({ i: cx + n.x * (cz + n.z * cy), revision: 0, fingerprint, data: encodeRuns(values), ...(wet ? { wet: encodeWet(bits) } : {}) });
        }
    const world: BlockWorld = {
      format: 3, plants: [],
      worldId: "wld_test",
      eventCursor: 0,
      volume: structuredClone(rules.volume),
      materials: slugs,
      chunks,
      water,
      props: [],
      scatterSeed: 1,
      fingerprint: worldFingerprint(fps, water, [], []),
    };
    return BlockStore.fromFull(world, rules);
  }
}

const FACE_STEP: readonly Vec[] = [
  { x: 1, y: 0, z: 0 },
  { x: -1, y: 0, z: 0 },
  { x: 0, y: 1, z: 0 },
  { x: 0, y: -1, z: 0 },
  { x: 0, y: 0, z: 1 },
  { x: 0, y: 0, z: -1 },
];
const TOP = 2;
const isSide = (f: number): boolean => f === 0 || f === 1 || f === 4 || f === 5;

/** Every exposed face of a dense world, by `${face}|${x},${y},${z}` of its block. */
function exposedFaces(d: Dense): Set<string> {
  const out = new Set<string>();
  for (let y = 0; y < d.size.y; y++)
    for (let z = 0; z < d.size.z; z++)
      for (let x = 0; x < d.size.x; x++) {
        if (!isSolid(d.get(x, y, z))) continue;
        FACE_STEP.forEach((s, f) => {
          if (!d.solidAt(x + s.x, y + s.y, z + s.z)) out.add(`${f}|${x},${y},${z}`);
        });
      }
  return out;
}

function meshAll(store: BlockStore, looks = LOOKS): { fine: BlockMesh[]; coarse: BlockMesh[] } {
  const fine: BlockMesh[] = [];
  const coarse: BlockMesh[] = [];
  for (let i = 0; i < store.chunkCount; i++) {
    const m = meshChunk(store, i, looks);
    fine.push(m.fine);
    coarse.push(m.coarse);
  }
  return { fine, coarse };
}

interface Quad {
  readonly mesh: BlockMesh;
  readonly q: number;
  readonly face: number;
  readonly tone: number;
  /** Corners in block units relative to the volume origin. */
  readonly corners: readonly (readonly [number, number, number])[];
}

function* quads(meshes: readonly BlockMesh[], origin: Vec): Generator<Quad> {
  for (const mesh of meshes)
    for (let q = 0; q < mesh.quadCount; q++) {
      const corners: [number, number, number][] = [];
      for (let k = 0; k < 4; k++) {
        const p = (q * 4 + k) * 3;
        corners.push([(mesh.positions[p]! - origin.x) / BM, (mesh.positions[p + 1]! - origin.y) / BM, (mesh.positions[p + 2]! - origin.z) / BM]);
      }
      yield { mesh, q, face: mesh.faces[q]!, tone: mesh.tones[q]!, corners };
    }
}

/** For a quad: its plane coordinate and its [min, max] extents along the two in-plane axes. */
function extent(quad: Quad): { axis: number; plane: number; a: number; b: number; lo: [number, number]; hi: [number, number] } {
  const axis = FACE_AXIS[quad.face]!;
  const a = (axis + 1) % 3;
  const b = (axis + 2) % 3;
  const plane = quad.corners[0]![axis]!;
  const lo: [number, number] = [Infinity, Infinity];
  const hi: [number, number] = [-Infinity, -Infinity];
  for (const c of quad.corners) {
    lo[0] = Math.min(lo[0], c[a]!);
    lo[1] = Math.min(lo[1], c[b]!);
    hi[0] = Math.max(hi[0], c[a]!);
    hi[1] = Math.max(hi[1], c[b]!);
  }
  return { axis, plane, a, b, lo, hi };
}

/** The block faces a quad covers, with the area it covers on each (block units). */
function* cells(quad: Quad): Generator<[string, number]> {
  const e = extent(quad);
  const block = FACE_SIGN[quad.face]! > 0 ? e.plane - 1 : e.plane;
  for (let i = Math.floor(e.lo[0]); i < e.hi[0]; i++)
    for (let j = Math.floor(e.lo[1]); j < e.hi[1]; j++) {
      const w = Math.min(i + 1, e.hi[0]) - Math.max(i, e.lo[0]);
      const h = Math.min(j + 1, e.hi[1]) - Math.max(j, e.lo[1]);
      if (w <= 0 || h <= 0) continue;
      const p = [0, 0, 0];
      p[e.axis] = block;
      p[e.a] = i;
      p[e.b] = j;
      yield [`${quad.face}|${p[0]},${p[1]},${p[2]}`, w * h];
    }
}

/** Area covered per block face, keyed like exposedFaces, plus the tones painting each block face. */
function coverage(meshes: readonly BlockMesh[], origin: Vec): { area: Map<string, number>; tones: Map<string, Set<number>> } {
  const area = new Map<string, number>();
  const tones = new Map<string, Set<number>>();
  for (const quad of quads(meshes, origin))
    for (const [key, a] of cells(quad)) {
      area.set(key, (area.get(key) ?? 0) + a);
      let t = tones.get(key);
      if (!t) tones.set(key, (t = new Set()));
      t.add(quad.tone);
    }
  return { area, tones };
}

/** Baked shade of a quad's vertex k: its colour over its base tone. */
function shade(looks: BlockLooks, quad: Quad, k: number): number {
  const v = (quad.q * 4 + k) * 3;
  let best = 0;
  for (let c = 1; c < 3; c++) if (looks.toneLinear[quad.tone * 3 + c]! > looks.toneLinear[quad.tone * 3 + best]!) best = c;
  return quad.mesh.colors[v + best]! / looks.toneLinear[quad.tone * 3 + best]!;
}

const keyOf = (face: number, p: BlockPos): string => `${face}|${p.x},${p.y},${p.z}`;

function hue(hex: string): number {
  const v = Number.parseInt(hex.slice(1), 16);
  const r = (v >> 16) & 255, g = (v >> 8) & 255, b = v & 255;
  const max = Math.max(r, g, b), min = Math.min(r, g, b), d = max - min;
  if (d === 0) return 0;
  const h = max === r ? (g - b) / d : max === g ? 2 + (b - r) / d : 4 + (r - g) / d;
  return (h * 60 + 360) % 360;
}
const lum = (hex: string): number => {
  const v = Number.parseInt(hex.slice(1), 16);
  return 0.2126 * ((v >> 16) & 255) + 0.7152 * ((v >> 8) & 255) + 0.0722 * (v & 255);
};
const hexOf = (tone: string): string => (tone.startsWith("#") ? tone : islandPalette.get(islandPalette.index(tone)).hex);

/** `${face}|${x},${y},${z}` as [face, x, y, z]. */
const parseKey = (key: string): [number, number, number, number] => {
  const [face, at] = key.split("|") as [string, string];
  const [x, y, z] = at.split(",").map(Number) as [number, number, number];
  return [Number(face), x, y, z];
};
const mod = (a: number, n: number): number => ((a % n) + n) % n;

/** The study's ramp tones by palette name, study_<ramp>_<n> = ramps.<ramp>[n - 1], lower-case hex. */
const STUDY = new Map(Object.entries(studyRamps.ramps).flatMap(([ramp, hexes]) => hexes.map((hex, i) => [`study_${ramp}_${i + 1}`, hex.toLowerCase()] as const)));

/** The building materials of the island's templates, the cottage and the ruins (the rocks are ground stone). */
const TEMPLATE_BUILDING: readonly string[] = (() => {
  const out = new Set<string>();
  const seeds = [1, 2, 3, 4, 5, 6, 7, 8];
  for (const t of [cottage(), ...seeds.flatMap((s) => [ruinWall(s), watchtower(s), ruinedArch(s), stoneAltar(s)])])
    for (const c of t.cells) if (CATEGORY[mat(c.material)] === "building") out.add(c.material);
  return [...out].sort();
})();
const ROOF = COTTAGE_MATERIALS.roof;

/** Whether material `m` has a brush. */
const brushed = (m: number): boolean => BLOCK_LOOKS[SLUGS[m]!]?.brush !== undefined;
/** The tone id of a tone name in LOOKS, -1 when it was never compiled. */
const toneId = (name: string): number => LOOKS.tones.indexOf(name);
/** A brushed material's edge tone ids. */
const edgeIds = (m: number): number[] => Object.values(BLOCK_LOOKS[SLUGS[m]!]!.edges ?? {}).map(toneId);
/** A brushed material's brush tone ids. */
const brushIds = (m: number): number[] => BLOCK_LOOKS[SLUGS[m]!]!.brush!.tones.map(toneId);
/** What `slug`'s brush paints on face `f` of world block (x, y, z): rows[y mod h][u mod w], u = z on ±X faces and x on the others. */
function brushAt(slug: string, f: number, x: number, y: number, z: number): number {
  const { tones, rows } = BLOCK_LOOKS[slug]!.brush!;
  const u = FACE_AXIS[f] === 0 ? z : x;
  return toneId(tones[Number(rows[mod(y, rows.length)]![mod(u, rows[0]!.length)])]!);
}

/** What the floor material `slug`'s brush paints near on the top of a block at (x, z): the brush laid flat, its rows along z. */
const boardAt = (slug: string, x: number, z: number): number => brushAt(slug, TOP, x, z, 0);

// ---- looks ----

describe("block looks", () => {
  it("keeps the field garden soils distinct in the near and far meshes", () => {
    const rules = parse("WorldManifest", fieldManifest).blocks;
    const looks = compileLooks(rules.materials);
    const { size, origin } = rules.volume;
    const d = new Dense(size, origin);
    const soils = ["loam", "peat", "gravel", "compost", "dirt", "clay"];
    soils.forEach((slug, x) => {
      const index = looks.materials.indexOf(slug);
      expect(index, slug).toBeGreaterThan(0);
      d.data[2 * x + size.x * size.z] = index;
    });
    const meshes = meshChunk(d.store(0, rules), 0, looks);
    for (const mesh of [meshes.fine, meshes.coarse]) {
      const tops = [...quads([mesh], origin)].filter((q) => q.face === TOP);
      expect(tops).toHaveLength(soils.length);
      expect(new Set(tops.map((q) => hexOf(looks.tones[q.tone]!))).size).toBe(soils.length);
    }
  });

  it("gives every drawable manifest material one look of at most two top and two side tones, and 2–4 brush tones to brushed building materials only", () => {
    let brushes = 0;
    for (const m of islandRules().materials) {
      if (m.category === "air" || m.category === "fluid") {
        expect(BLOCK_LOOKS[m.slug], m.slug).toBeUndefined();
        continue;
      }
      const look = BLOCK_LOOKS[m.slug];
      expect(look, m.slug).toBeDefined();
      expect(look!.top.length, m.slug).toBeLessThanOrEqual(2);
      expect(look!.side.length, m.slug).toBeLessThanOrEqual(2);
      if (look!.brush === undefined) {
        expect(look!.edges, m.slug).toBeUndefined();
        continue;
      }
      brushes++;
      expect(m.category, m.slug).toBe("building");
      expect(look!.brush.tones.length, m.slug).toBeGreaterThanOrEqual(2);
      expect(look!.brush.tones.length, m.slug).toBeLessThanOrEqual(4);
    }
    expect(brushes).toBe(TEMPLATE_BUILDING.length);
  });

  it("keeps every building ramp hue-shifted from its light end to its dark end", () => {
    const building = islandRules().materials.filter((m) => m.category === "building");
    expect(building.length).toBeGreaterThan(5);
    for (const m of building) {
      const ramp = BLOCK_LOOKS[m.slug]!.ramp;
      expect(ramp, m.slug).toBeDefined();
      const [light, dark] = ramp!.map(hexOf) as [string, string];
      const dh = Math.abs(hue(light) - hue(dark));
      expect(Math.min(dh, 360 - dh), m.slug).toBeGreaterThanOrEqual(8);
      expect(lum(light), m.slug).toBeGreaterThan(lum(dark));
    }
  });

  it("refuses a drawable material without a look and a look for a fluid", () => {
    const r = islandRules();
    expect(() => compileLooks([...r.materials, { slug: "unpainted", category: "ground", diggable: false, placeable: false, wettable: false }])).toThrow(/unpainted/);
    expect(() => compileLooks(r.materials, { ...BLOCK_LOOKS, water: { top: ["#1cbfff"], side: ["#1cbfff"] } })).toThrow(/water/);
  });

  it("refuses a store whose material table differs from the looks'", () => {
    const d = new Dense({ x: 16, y: 16, z: 16 }).box(0, 0, 0, 15, 2, 15, "stone");
    const r = islandRules();
    const other = compileLooks([r.materials[0]!, r.materials[2]!, r.materials[1]!, ...r.materials.slice(3)]);
    expect(() => meshChunk(d.store(), 0, other)).toThrow(/material/);
  });
});

// ---- building brushes and edges ----

describe("building brushes and nine-grid edges (plan 6)", () => {
  const WALLS = TEMPLATE_BUILDING.filter((s) => s !== ROOF);

  it("each building brush has 2–4 tones and a 3–8 period", () => {
    expect(TEMPLATE_BUILDING).toEqual(["clay_tile", "cobble", "cut_stone", "log", "plank", "stone_wall", "wattle_wall"]);
    for (const slug of TEMPLATE_BUILDING) {
      const { brush, edges } = BLOCK_LOOKS[slug]!;
      expect(brush, slug).toBeDefined();
      const { tones, rows } = brush!;
      expect(tones.length, slug).toBeGreaterThanOrEqual(2);
      expect(tones.length, slug).toBeLessThanOrEqual(4);
      // Wall brushes 8 × 7, roof brushes 6 × 3: rows of tone-index digits, every tone used.
      const [w, h] = slug === ROOF ? [6, 3] : [8, 7];
      expect(rows.length, slug).toBe(h);
      for (const row of rows) expect(row, slug).toMatch(new RegExp(`^[0-${tones.length - 1}]{${w}}$`));
      expect(new Set(rows.join("")).size, slug).toBe(tones.length);
      // The pattern repeats every 3–8 blocks along each axis, and no sooner.
      const at = (r: number, c: number): string => rows[r % h]![c % w]!;
      const cells = rows.flatMap((_, r) => [...Array(w).keys()].map((c) => [r, c] as const));
      const period = (n: number, shift: (p: number, r: number, c: number) => string) =>
        [...Array(n).keys()].map((p) => p + 1).find((p) => n % p === 0 && cells.every(([r, c]) => at(r, c) === shift(p, r, c)))!;
      const across = period(w, (p, r, c) => at(r, c + p));
      const up = period(h, (p, r, c) => at(r + p, c));
      for (const p of [across, up]) {
        expect(p, slug).toBeGreaterThanOrEqual(3);
        expect(p, slug).toBeLessThanOrEqual(8);
      }
      // Walls draw corner posts and a top plate; roofs draw eaves and a ridge. With its edges, a
      // building pattern still has 2–4 colours.
      expect(Object.keys(edges ?? {}).sort(), slug).toEqual(slug === ROOF ? ["eave", "ridge"] : ["corner", "top"]);
      expect(new Set([...tones, ...Object.values(edges ?? {})]).size, slug).toBeLessThanOrEqual(4);
    }
  });

  it("brush tones come from study-ramps.json", () => {
    expect(studyRamps.source).toMatch(/voxel-look-reference\/analysis\/palette\.json$/);
    for (const slug of TEMPLATE_BUILDING) {
      const look = BLOCK_LOOKS[slug]!;
      const drawn = [...look.brush!.tones, ...Object.values(look.edges ?? {})];
      // Every tone the material draws at either level, and its ramp ends, is a study ramp tone.
      for (const t of [...drawn, ...look.top, ...look.side, ...look.ramp!]) {
        expect(STUDY.get(t), `${slug} ${t}`).toBeDefined();
        expect(hexOf(t).toLowerCase(), `${slug} ${t}`).toBe(STUDY.get(t));
      }
      // The far level draws the brush's first tone; the ramp ends are the lightest and darkest tones drawn.
      expect([...look.top, ...look.side], slug).toEqual([look.brush!.tones[0], look.brush!.tones[0]]);
      const lums = drawn.map((t) => lum(hexOf(t)));
      expect(lum(hexOf(look.ramp![0])), slug).toBe(Math.max(...lums));
      expect(lum(hexOf(look.ramp![1])), slug).toBe(Math.min(...lums));
    }
  });

  it("trims the wattle openings light, beside the dark log frame", () => {
    const level = (t: string): number => lum(hexOf(t));
    const wattle = BLOCK_LOOKS.wattle_wall!;
    const post = level(BLOCK_LOOKS.log!.edges!.corner!);
    const daub = level(wattle.brush!.tones[0]!);
    // The jambs (corner) and the sills (top) stand off the daub, but nearer to it than to the posts.
    for (const role of ["corner", "top"] as const) {
      const trim = level(wattle.edges![role]!);
      expect(trim, role).toBeLessThan(daub - 30);
      expect(trim, role).toBeGreaterThan((daub + post) / 2);
    }
  });

  it("a brush is anchored to world coordinates", () => {
    // A slab four blocks thick, x0 to x0 + 19 and y 10–21, across the x = 16 and y = 16 chunk boundaries,
    // placed at two offsets one brush period apart. Its field faces (no edge role: inside its ends, top
    // and bottom) show rows[y mod h][u mod w] of world blocks wherever the chunk seams fall, so the two
    // placements paint every world cell they share alike. The wall brush's height (7) and the roof
    // brush's width (6) do not divide the chunk size, so a chunk-local pattern would show.
    for (const slug of ["wattle_wall", ROOF]) {
      const w = BLOCK_LOOKS[slug]!.brush!.rows[0]!.length;
      const paint = (x0: number): Map<string, number> => {
        const d = new Dense({ x: 48, y: 32, z: 16 }).box(x0, 10, 6, x0 + 19, 21, 9, slug);
        const out = new Map<string, number>();
        const seen = { lowX: false, highX: false, lowY: false, highY: false };
        for (const [key, tones] of coverage(meshAll(d.store()).fine, d.origin).tones) {
          const [f, x, y, z] = parseKey(key);
          const field = y > 10 && y < 21 && (f >= 4 ? x > x0 && x < x0 + 19 : f <= 1 && z > 6 && z < 9);
          if (!field) continue;
          expect(tones, `${slug} ${key}`).toEqual(new Set([brushAt(slug, f, x, y, z)]));
          out.set(key, [...tones][0]!);
          seen.lowX ||= x < 16;
          seen.highX ||= x >= 16;
          seen.lowY ||= y < 16;
          seen.highY ||= y >= 16;
        }
        expect(seen, slug).toEqual({ lowX: true, highX: true, lowY: true, highY: true });
        return out;
      };
      const a = paint(2);
      const b = paint(2 + w);
      let shared = 0;
      for (const [key, tone] of a) {
        if (!b.has(key)) continue;
        shared++;
        expect(b.get(key), `${slug} ${key}`).toBe(tone);
      }
      expect(shared, slug).toBeGreaterThan(100);
    }
  });

  it("walls draw corner and top roles", () => {
    expect(WALLS.length).toBe(6);
    for (const slug of WALLS) {
      // A wall one block thick along x at z 5, x 10–21 across the x = 16 chunk boundary and y 3–9 on a
      // stone floor, with a doorway at x 17–18, y 3–6, under a lintel.
      const d = new Dense({ x: 32, y: 16, z: 16 }).box(0, 0, 0, 31, 2, 15, "stone").box(10, 3, 5, 21, 9, 5, slug).box(17, 3, 5, 18, 6, 5, "air");
      const { fine, coarse } = meshAll(d.store());
      const look = BLOCK_LOOKS[slug]!;
      const corner = toneId(look.edges!.corner!);
      const top = toneId(look.edges!.top!);
      const count = { corner: 0, top: 0, field: 0 };
      for (const [level, meshes] of [["fine", fine], ["coarse", coarse]] as const)
        for (const [key, tones] of coverage(meshes, d.origin).tones) {
          const [f, x, y, z] = parseKey(key);
          if (d.get(x, y, z) !== mat(slug)) continue;
          // A side face is a corner where its neighbour along the wall is not a building block: the
          // wall's ends and the doorway's jambs, and every end face of a wall one block thick. The top
          // course, with nothing built over it, is the top plate.
          const end = f <= 1 || x === 10 || x === 21 || (y <= 6 && (x === 16 || x === 19));
          const role = isSide(f) && end ? "corner" : y === 9 ? "top" : "field";
          if (level === "fine") count[role]++;
          // A floor material's near top faces lay the brush flat, whatever the role.
          const laid = look.floor && f === TOP && level === "fine";
          const want = laid ? boardAt(slug, x, z) : role === "corner" ? corner : role === "top" ? top : level === "fine" ? brushAt(slug, f, x, y, z) : toneId(look.brush!.tones[0]!);
          expect(tones, `${slug} ${level} ${key} ${role}`).toEqual(new Set([want]));
        }
      expect(count.corner, slug).toBeGreaterThan(40);
      expect(count.top, slug).toBeGreaterThan(20);
      expect(count.field, slug).toBeGreaterThan(40);
    }
  });

  it("roofs draw eave and ridge roles", () => {
    // The cottage's roof in small: log walls round x 13–18, z 4–9 up to y 5, under a stepped roof of four
    // rows, each one block in and one up and two deep on each slope, that overhangs a block on every side
    // and runs x 12–19 across the x = 16 chunk boundary. The eaves are the first rows' outer blocks (z 3
    // and 10, air under them), the ridge the top row (y 9, z 6–7), with nothing over it.
    const d = new Dense({ x: 32, y: 16, z: 16 }).box(0, 0, 0, 31, 2, 15, "stone").box(13, 3, 4, 18, 5, 9, "log").box(14, 3, 5, 17, 5, 8, "air");
    for (let k = 0; k < 4; k++) for (const z of [3 + k, 4 + k, 9 - k, 10 - k]) d.box(12, 6 + k, z, 19, 6 + k, z, ROOF);
    const { fine, coarse } = meshAll(d.store());
    const look = BLOCK_LOOKS[ROOF]!;
    const eave = toneId(look.edges!.eave!);
    const ridge = toneId(look.edges!.ridge!);
    const brush = new Set(brushIds(mat(ROOF)));
    const count = { eave: 0, ridge: 0, field: 0 };
    for (const [level, meshes] of [["fine", fine], ["coarse", coarse]] as const)
      for (const [key, tones] of coverage(meshes, d.origin).tones) {
        const [f, x, y, z] = parseKey(key);
        if (d.get(x, y, z) !== mat(ROOF)) continue;
        const tone = [...tones][0]!;
        expect(tones.size, `${level} ${key}`).toBe(1);
        if (level === "fine") count[tone === eave ? "eave" : tone === ridge ? "ridge" : "field"]++;
        // Every face of the eave and ridge lines draws its role.
        if (y === 6 && (z === 3 || z === 10)) expect(tone, `${level} ${key} eave`).toBe(eave);
        else if (y === 9) expect(tone, `${level} ${key} ridge`).toBe(ridge);
        // The steps between them (the outer block of rows 1 and 2) are field: the brush near, its first tone far.
        else if ((y === 7 && (z === 4 || z === 9)) || (y === 8 && (z === 5 || z === 8)))
          expect(tone, `${level} ${key} field`).toBe(level === "fine" ? brushAt(ROOF, f, x, y, z) : toneId(look.brush!.tones[0]!));
        // Elsewhere (the roof's underside over the room and past the gables) a face is an eave or field.
        else expect(tone === eave || (level === "fine" ? brush.has(tone) : tone === toneId(look.brush!.tones[0]!)), `${level} ${key}`).toBe(true);
      }
    expect(count.eave).toBeGreaterThan(40);
    expect(count.ridge).toBeGreaterThan(30);
    expect(count.field).toBeGreaterThan(40);
  });

  /** The cottage and one of each ruin but the altar, standing on a stone floor. */
  function village(): Dense {
    const d = new Dense({ x: 64, y: 32, z: 32 }).box(0, 0, 0, 63, 2, 31, "stone");
    for (const [t, x0] of [[cottage(), 4], [ruinWall(1), 16], [watchtower(1), 26], [ruinedArch(1), 40]] as const)
      for (const c of t.cells) d.set(x0 + c.x, 3 + c.y, 4 + c.z, c.material);
    return d;
  }
  /** The tone name of every top face of `d`'s buildings, near or far, as sorted `material x,y,z tone` lines. */
  const topLines = (d: Dense, level: "fine" | "coarse", looks: BlockLooks = LOOKS): string[] =>
    [...coverage(meshAll(d.store(), looks)[level], d.origin).tones].flatMap(([key, tones]) => {
      const [f, x, y, z] = parseKey(key);
      const m = d.get(x, y, z);
      return f === TOP && CATEGORY[m] === "building" ? [`${SLUGS[m]} ${x},${y},${z} ${[...tones].map((t) => looks.tones[t]).join("+")}`] : [];
    }).sort();
  const digest = (lines: string[]): string => createHash("sha256").update(lines.join("\n")).digest("hex").slice(0, 16);

  it("lays the plank floor in boards, near only", () => {
    // A floor two brush periods each way across the chunk boundaries, with a wall on part of it.
    const d = new Dense({ x: 32, y: 16, z: 32 }).box(0, 0, 0, 31, 2, 31, "stone").box(5, 3, 5, 24, 3, 24, "plank").box(5, 4, 5, 24, 6, 5, "wattle_wall");
    const { fine, coarse } = meshAll(d.store());
    const drawn = new Set<number>();
    for (const [level, meshes] of [["fine", fine], ["coarse", coarse]] as const)
      for (const [key, tones] of coverage(meshes, d.origin).tones) {
        const [f, x, y, z] = parseKey(key);
        if (f !== TOP || d.get(x, y, z) !== mat("plank")) continue;
        // The boards run along z, with the wall brush's layers laid down as rows of z.
        const want = level === "fine" ? boardAt("plank", x, z) : toneId(BLOCK_LOOKS.plank!.edges!.top!);
        expect(tones, `${level} ${key}`).toEqual(new Set([want]));
        if (level === "fine") drawn.add(want);
      }
    expect(drawn).toEqual(new Set(brushIds(mat("plank"))));
  });

  it("changes no top but the planks': the roof's and the ruins' are what they were", () => {
    const d = village();
    for (const level of ["fine", "coarse"] as const) {
      const others = topLines(d, level).filter((l) => !l.startsWith("plank "));
      expect(others.filter((l) => l.startsWith("clay_tile ")).length).toBeGreaterThan(50);
      expect(others.filter((l) => /^(cut_stone|stone_wall|cobble) /.test(l)).length).toBeGreaterThan(50);
      // Recorded from the mesher before the floor was laid in boards (1a04320).
      expect(digest(others), level).toBe({ fine: "494a8e534cf4c091", coarse: "a465f71754a8341e" }[level]);
    }
  });
});

// ---- geometry ----

describe("block mesh geometry", () => {
  // 48 x 32 x 48 blocks: 3 x 2 x 3 chunks. A stone floor, then shapes across chunk boundaries.
  const d = new Dense({ x: 48, y: 32, z: 48 }).box(0, 0, 0, 47, 3, 47, "stone");
  d.box(14, 4, 20, 17, 6, 21, "cobble"); // touching solids across the x = 16 chunk boundary
  d.box(20, 14, 20, 21, 17, 21, "plank"); // across the y = 16 boundary, floating (an overhang underneath)
  d.box(24, 4, 14, 25, 6, 17, "brick"); // across the z = 16 boundary
  d.box(28, 4, 28, 40, 10, 40, "rock").box(28, 5, 33, 40, 7, 34, "air"); // a tunnel through a rock mound along x
  d.box(0, 4, 40, 3, 8, 47, "dirt"); // against the world edge at x = 0, z >= 32
  d.box(44, 4, 0, 47, 5, 3, "grass"); // against the world edge at x = 47, z = 0
  d.box(8, 4, 8, 11, 4, 11, "stone").box(9, 4, 9, 10, 4, 10, "water"); // a pond in a stone rim
  const store = d.store(2000);
  const all = meshAll(store);

  it("emits exactly the exposed faces, once each, at both levels", () => {
    const want = exposedFaces(d);
    for (const level of [all.fine, all.coarse]) {
      const { area } = coverage(level, d.origin);
      const extra = [...area.keys()].filter((k) => !want.has(k));
      const missing = [...want].filter((k) => !area.has(k));
      expect(extra, "faces drawn that are not exposed").toEqual([]);
      expect(missing, "exposed faces not drawn").toEqual([]);
      for (const [k, a] of area) expect(a, k).toBeCloseTo(1, 9);
    }
  });

  it("has axis-aligned normals and outward winding on every triangle", () => {
    const idx = quadIndices(1);
    expect([...idx]).toEqual([0, 1, 2, 0, 2, 3]);
    for (const level of [all.fine, all.coarse])
      for (const quad of quads(level, d.origin)) {
        const axis = FACE_AXIS[quad.face]!;
        for (const [i0, i1, i2] of [[0, 1, 2], [0, 2, 3]] as const) {
          const p0 = quad.corners[i0]!, p1 = quad.corners[i1]!, p2 = quad.corners[i2]!;
          const u = [p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]];
          const v = [p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]];
          const n = [u[1]! * v[2]! - u[2]! * v[1]!, u[2]! * v[0]! - u[0]! * v[2]!, u[0]! * v[1]! - u[1]! * v[0]!];
          for (let k = 0; k < 3; k++) if (k !== axis) expect(Math.abs(n[k]!)).toBe(0);
          expect(Math.sign(n[axis]!)).toBe(FACE_SIGN[quad.face]);
        }
      }
  });

  it("draws no face between solids touching across x, y and z chunk boundaries", () => {
    const { area } = coverage(all.fine, d.origin);
    expect(area.has(keyOf(0, { x: 15, y: 5, z: 20 }))).toBe(false);
    expect(area.has(keyOf(1, { x: 16, y: 5, z: 20 }))).toBe(false);
    expect(area.has(keyOf(2, { x: 20, y: 15, z: 20 }))).toBe(false);
    expect(area.has(keyOf(3, { x: 20, y: 16, z: 20 }))).toBe(false);
    expect(area.has(keyOf(4, { x: 24, y: 5, z: 15 }))).toBe(false);
    expect(area.has(keyOf(5, { x: 24, y: 5, z: 16 }))).toBe(false);
    // The outer faces continue across the boundary.
    expect(area.get(keyOf(2, { x: 15, y: 6, z: 20 }))).toBe(1);
    expect(area.get(keyOf(2, { x: 16, y: 6, z: 20 }))).toBe(1);
  });

  it("draws a tunnel's floor, ceiling and walls and an overhang's underside", () => {
    const { area } = coverage(all.fine, d.origin);
    expect(area.get(keyOf(TOP, { x: 34, y: 4, z: 33 }))).toBe(1); // floor
    expect(area.get(keyOf(3, { x: 34, y: 8, z: 34 }))).toBe(1); // ceiling
    expect(area.get(keyOf(4, { x: 34, y: 6, z: 32 }))).toBe(1); // north wall faces +z
    expect(area.get(keyOf(5, { x: 34, y: 6, z: 35 }))).toBe(1); // south wall faces -z
    expect(area.get(keyOf(3, { x: 20, y: 14, z: 20 }))).toBe(1); // the floating plank's underside
  });

  it("closes the world edge at the sides and never draws the underside of the floor", () => {
    const { area } = coverage(all.fine, d.origin);
    expect(area.get(keyOf(1, { x: 0, y: 6, z: 40 }))).toBe(1);
    expect(area.get(keyOf(1, { x: 0, y: 2, z: 33 }))).toBe(1);
    expect(area.get(keyOf(0, { x: 47, y: 5, z: 0 }))).toBe(1);
    expect(area.get(keyOf(5, { x: 47, y: 5, z: 0 }))).toBe(1);
    for (const k of area.keys()) expect(k.startsWith("3|") && k.split("|")[1]!.split(",")[1] === "0", k).toBe(false);
  });

  it("draws banks against fluid and never draws the fluid", () => {
    const { area } = coverage(all.fine, d.origin);
    expect(area.get(keyOf(0, { x: 8, y: 4, z: 9 }))).toBe(1); // the rim's inner bank faces the water
    expect(area.get(keyOf(TOP, { x: 9, y: 3, z: 9 }))).toBe(1); // the pond floor under the water
    for (const quad of quads(all.fine, d.origin)) expect(LOOKS.tones[quad.tone]).not.toBe("water");
  });

  it("emits zero faces for a full chunk enclosed in solids, uniform or mixed", () => {
    const e = new Dense({ x: 48, y: 48, z: 48 }).box(0, 0, 0, 47, 47, 47, "stone");
    e.box(16, 16, 16, 31, 16, 31, "bedrock"); // the centre chunk mixes two solids
    const s = e.store();
    const centre = s.chunkIndex(1, 1, 1);
    expect(s.chunk(centre).cells).toBeDefined();
    expect(meshChunk(s, centre, LOOKS).fine.quadCount).toBe(0);
    expect(meshChunk(s, s.chunkIndex(1, 0, 1), LOOKS).fine.quadCount).toBe(0);
  });

  it("bakes AO across a chunk corner at the fine level only", () => {
    const e = new Dense({ x: 32, y: 32, z: 32 }).box(0, 0, 0, 31, 3, 31, "stone").set(15, 4, 15, "cobble");
    const s = e.store();
    const at = (meshes: BlockMesh[], looks: BlockLooks, x: number, y: number, z: number): number[] => {
      const out: number[] = [];
      for (const quad of quads(meshes, e.origin)) {
        if (quad.face !== TOP) continue;
        quad.corners.forEach((c, k) => {
          if (c[0] === x && c[1] === y && c[2] === z) out.push(shade(looks, quad, k));
        });
      }
      return out;
    };
    // The top face of block (16, 3, 16) sits in chunk (1, 0, 1); its corner (16, 4, 16) sees the
    // cobble at (15, 4, 15) in chunk (0, 0, 0) diagonally.
    const fine = meshChunk(s, s.chunkIndex(1, 0, 1), LOOKS);
    const coarse = fine.coarse;
    const near = at([fine.fine], LOOKS, 16, 4, 16);
    expect(near.length).toBeGreaterThan(0);
    for (const v of near) expect(v).toBeCloseTo(AO_CURVE[2], 6);
    for (const v of at([fine.fine], LOOKS, 17, 4, 17)) expect(v).toBeCloseTo(1, 6);
    for (const v of at([coarse], LOOKS, 16, 4, 16)) expect(v).toBeCloseTo(1, 6);
  });

  it("matches AO on both sides of every chunk seam", () => {
    // Every lattice vertex on a face plane gets one shade, whichever chunk drew it.
    const seen = new Map<string, number>();
    for (const quad of quads(all.fine, d.origin)) {
      const lip = LOOKS.tones[quad.tone] === "grass.lip";
      quad.corners.forEach((c, k) => {
        if (!c.every(Number.isInteger) || lip) return;
        const key = `${quad.face}|${c.join(",")}`;
        const s = shade(LOOKS, quad, k);
        const was = seen.get(key);
        if (was === undefined) seen.set(key, s);
        else expect(s, key).toBeCloseTo(was, 6);
      });
    }
    expect(seen.size).toBeGreaterThan(100);
  });

  it("keeps the far level cheaper with the same bounds per chunk", () => {
    let fine = 0;
    let coarse = 0;
    for (let i = 0; i < store.chunkCount; i++) {
      fine += all.fine[i]!.quadCount;
      coarse += all.coarse[i]!.quadCount;
      expect([...all.coarse[i]!.bounds]).toEqual([...all.fine[i]!.bounds]);
    }
    expect(coarse).toBeLessThan(fine);
  });
});

// ---- look ----

describe("block mesh look", () => {
  const solidTones = (looks: BlockLooks, m: number, kind: "top" | "side"): Set<number> => {
    const t = kind === "top" ? looks.top : looks.side;
    const out = new Set([t[m * 2]!, t[m * 2 + 1]!]);
    if (kind === "top" && looks.farTop[m] !== 0) out.add(looks.farTop[m]!);
    return out;
  };

  // Two terraced cliffs, one in region 0 (x < 64) and one in region 1, a buried grass block and
  // a one-block cut in a grass plateau. 80 x 32 x 32 blocks: 5 x 2 x 2 chunks, two regions.
  const d = new Dense({ x: 80, y: 32, z: 32 }).box(0, 0, 0, 79, 2, 31, "stone");
  d.box(4, 3, 4, 12, 13, 12, "stone").box(4, 14, 4, 12, 14, 12, "grass"); // cliff in region 0
  d.box(66, 3, 4, 74, 13, 12, "stone").box(66, 14, 4, 74, 14, 12, "grass"); // cliff in region 1
  d.box(20, 3, 20, 40, 5, 30, "dirt").box(20, 6, 20, 40, 6, 30, "grass").set(30, 6, 25, "air"); // a cut
  d.set(50, 3, 20, "grass").set(50, 4, 20, "stone"); // a buried grass block
  // A brushed building of every template material, clear of the grass: a cobble plinth and a plank floor,
  // wattle walls between log posts under a log plate with a doorway, a clay tile roof course overhanging
  // them, and a ruined stone wall on a cut-stone footing.
  d.box(46, 3, 6, 57, 3, 6, "cobble").box(47, 3, 7, 56, 3, 9, "plank").box(46, 4, 6, 57, 8, 6, "wattle_wall");
  d.box(46, 4, 6, 46, 9, 6, "log").box(57, 4, 6, 57, 9, 6, "log").box(46, 9, 6, 57, 9, 6, "log").box(51, 4, 6, 52, 6, 6, "air");
  d.box(45, 10, 5, 58, 10, 7, "clay_tile").box(45, 11, 6, 58, 11, 6, "clay_tile");
  d.box(46, 3, 13, 57, 3, 13, "cut_stone").box(46, 4, 13, 57, 7, 13, "stone_wall").box(46, 4, 13, 46, 8, 13, "cut_stone").box(53, 6, 13, 57, 7, 13, "air");
  const store = d.store();
  const all = meshAll(store);
  const fineCov = coverage(all.fine, d.origin);
  const coarseCov = coverage(all.coarse, d.origin);

  it("tiles each near mosaic top and side in two tones, without gaps, overlaps or raised edges", () => {
    const pos = [15, 4, 5] as const;
    const tile = new Dense({ x: 32, y: 16, z: 16 }).set(...pos, "iron_mosaic");
    const { fine, coarse } = meshChunk(tile.store(), 0, LOOKS);
    expect(fine.bounds).toEqual(coarse.bounds);
    expect(coarse.quadCount).toBe(6);
    const [iron, slate] = BLOCK_LOOKS.iron_mosaic!.ramp!;
    for (const f of [TOP, 0, 1, 4, 5]) {
      const pixels = new Array<string>(64).fill("");
      for (const quad of quads([fine], tile.origin)) {
        if (quad.face !== f) continue;
        const { axis, plane, a, b, lo, hi } = extent(quad);
        expect(plane).toBe(pos[axis]! + (FACE_SIGN[f]! > 0 ? 1 : 0));
        const x = (lo[0] - pos[a]!) * 8, y = (lo[1] - pos[b]!) * 8;
        const endX = (hi[0] - pos[a]!) * 8, endY = (hi[1] - pos[b]!) * 8;
        expect([x, y, endX, endY].every(Number.isInteger)).toBe(true);
        for (let v = y; v < endY; v++)
          for (let u = x; u < endX; u++) {
            expect(pixels[u + v * 8]).toBe("");
            pixels[u + v * 8] = LOOKS.tones[quad.tone]!;
          }
      }
      expect(new Set(pixels), `face ${f}`).toEqual(new Set([iron, slate]));
      expect(pixels.filter((tone) => tone === iron).length).toBeGreaterThanOrEqual(12);
      expect(pixels.filter((tone) => tone === slate).length).toBeGreaterThanOrEqual(12);
      for (let i = 0; i < 64; i++) expect(pixels[i]).toBe(pixels[(i % 8) * 8 + 7 - Math.floor(i / 8)]);
    }
  });

  it("repeats the inlay on adjacent blocks across a seam and leaves neighbouring stone alone", () => {
    const row = new Dense({ x: 32, y: 16, z: 16 }).box(14, 4, 5, 16, 4, 5, "iron_mosaic").set(17, 4, 5, "cut_stone");
    const store = row.store();
    const { fine, coarse } = meshAll(store);
    for (const level of [fine, coarse]) {
      const { area, tones } = coverage(level, row.origin);
      expect(new Set(area.keys())).toEqual(exposedFaces(row));
      for (const a of area.values()) expect(a).toBe(1);
      for (const x of [14, 15, 16, 17])
        expect(tones.get(keyOf(TOP, { x, y: 4, z: 5 }))!.size).toBe(level === fine && x !== 17 ? 2 : 1);
    }
    // Substitute a plain look without changing the world. Only the near mosaic should change.
    const { top, side } = BLOCK_LOOKS.iron_mosaic!;
    const plain = compileLooks(islandRules().materials, { ...BLOCK_LOOKS, iron_mosaic: { top, side } });
    const control = meshAll(store, plain);
    expect(coarse).toEqual(control.coarse);
    const stone = (meshes: BlockMesh[]) => [...quads(meshes, row.origin)]
      .filter((q) => q.corners.every(([x]) => x >= 17))
      .map((q) => [q.face, q.corners, q.mesh.colors.slice(q.q * 12, q.q * 12 + 12)]);
    expect(stone(fine)).toEqual(stone(control.fine));
  });

  it("shades the inlay with wet contact and corner AO from the next chunk", () => {
    const tile = new Dense({ x: 32, y: 16, z: 16 }).set(15, 4, 5, "iron_mosaic")
      .set(16, 4, 5, "water").set(16, 5, 6, "stone");
    const { fine } = meshChunk(tile.store(300), 0, LOOKS);
    const tones = new Set<number>();
    for (const quad of quads([fine], tile.origin)) {
      if (quad.face !== TOP) continue;
      tones.add(quad.tone);
      quad.corners.forEach(([x, , z], k) => {
        // Only (16, 6) is occluded. The other half beyond the bright diagonal stays clear.
        const occlusion = Math.max(0, x + z - 21) * (1 - AO_CURVE[2]);
        expect(shade(LOOKS, quad, k)).toBeCloseTo(WET_SHADE * (1 - occlusion), 6);
      });
    }
    expect(tones.size).toBe(2);
  });

  it("paints each block face one base tone per level, from its material's tones", () => {
    const seen = new Set<number>();
    for (const [label, cov] of [["fine", fineCov], ["coarse", coarseCov]] as const)
      for (const [key, tones] of cov.tones) {
        const [face, at] = key.split("|") as [string, string];
        const [x, y, z] = at.split(",").map(Number) as [number, number, number];
        const m = d.get(x, y, z);
        const f = Number(face);
        const lip = LOOKS.lip[m]!;
        const own = new Set([...tones].filter((t) => t !== lip));
        expect(own.size, `${label} ${key}`).toBe(1);
        // A brushed material draws its brush near and its plain tones far, and its edge tones at both levels.
        let allowed = solidTones(LOOKS, m, f === TOP ? "top" : "side");
        if (brushed(m)) {
          seen.add(m);
          allowed = new Set([...(label === "fine" ? brushIds(m) : allowed), ...edgeIds(m)]);
        }
        for (const t of own) expect(allowed.has(t), `${label} ${key} ${LOOKS.tones[t]}`).toBe(true);
      }
    expect([...seen].map((m) => SLUGS[m]).sort()).toEqual(TEMPLATE_BUILDING);
  });

  it("uses at most two top tones and two side tones per material at each level, lip apart, and up to four, edges included, for a brushed material", () => {
    for (const cov of [fineCov, coarseCov]) {
      const top = new Map<number, Set<number>>();
      const side = new Map<number, Set<number>>();
      for (const [key, tones] of cov.tones) {
        const [face, at] = key.split("|") as [string, string];
        const [x, y, z] = at.split(",").map(Number) as [number, number, number];
        const m = d.get(x, y, z);
        const bucket = Number(face) === TOP ? top : side;
        let s = bucket.get(m);
        if (!s) bucket.set(m, (s = new Set()));
        for (const t of tones) if (t !== LOOKS.lip[m]) s.add(t);
      }
      expect([...side.keys()].filter(brushed).length).toBe(TEMPLATE_BUILDING.length);
      for (const [m, s] of top) expect(s.size, SLUGS[m]).toBeLessThanOrEqual(brushed(m) ? 4 : 2);
      for (const [m, s] of side) expect(s.size, SLUGS[m]).toBeLessThanOrEqual(brushed(m) ? 4 : 2);
    }
  });

  it("puts a lip on the exposed sides of grass-type top blocks only, inside the block", () => {
    const lipTone = LOOKS.lip[mat("grass")]!;
    expect(LOOKS.tones[lipTone]).toBe("grass.lip");
    const lipH = LIP_VOXELS / VOXELS_PER_BLOCK;
    // Every exposed side of a grass-type block whose top is open, and nothing else.
    const want = new Set<string>();
    for (const k of exposedFaces(d)) {
      const [face, at] = k.split("|") as [string, string];
      const [x, y, z] = at.split(",").map(Number) as [number, number, number];
      if (isSide(Number(face)) && LOOKS.lip[d.get(x, y, z)] !== 0 && !d.solidAt(x, y + 1, z)) want.add(k);
    }
    expect(want.size).toBeGreaterThan(4 * 9 * 2);
    expect(want.has(keyOf(0, { x: 50, y: 3, z: 20 }))).toBe(false); // the buried grass block
    for (const level of [all.fine, all.coarse]) {
      const got = new Map<string, number>();
      for (const quad of quads(level, d.origin)) {
        if (quad.tone !== lipTone) continue;
        expect(isSide(quad.face)).toBe(true);
        const e = extent(quad);
        const yAxis = e.a === 1 ? 0 : 1;
        const block = Math.floor(e.lo[yAxis]);
        // The band spans the top LIP_VOXELS art voxels of one block, no more, no less.
        expect(e.hi[yAxis]).toBe(block + 1);
        expect(e.lo[yAxis]).toBeCloseTo(block + 1 - lipH, 9);
        for (const [key, a] of cells(quad)) got.set(key, (got.get(key) ?? 0) + a);
      }
      expect([...got.keys()].sort()).toEqual([...want].sort());
      for (const [k, a] of got) expect(a, k).toBeCloseTo(lipH, 9);
    }
    // The lip is decoration: the drawn faces are exactly the exposed block faces (tested above),
    // and every vertex lies on the art-voxel lattice of its block.
    for (const quad of quads(all.fine, d.origin)) for (const c of quad.corners) for (const v of c) expect(Number.isInteger(v * VOXELS_PER_BLOCK)).toBe(true);
  });

  it("bands stone sides every three layers by block y, level across regions and at both levels", () => {
    const stone = mat("stone");
    for (const cov of [fineCov, coarseCov]) {
      const byLayer = new Map<number, Set<number>>();
      let seenRegion0 = 0;
      let seenRegion1 = 0;
      for (const [key, tones] of cov.tones) {
        const [face, at] = key.split("|") as [string, string];
        const [x, y, z] = at.split(",").map(Number) as [number, number, number];
        if (!isSide(Number(face)) || d.get(x, y, z) !== stone) continue;
        if (x < 64) seenRegion0++;
        else seenRegion1++;
        let s = byLayer.get(y);
        if (!s) byLayer.set(y, (s = new Set()));
        for (const t of tones) s.add(t);
      }
      expect(seenRegion0).toBeGreaterThan(100);
      expect(seenRegion1).toBeGreaterThan(100);
      for (const [y, s] of byLayer) {
        expect(s.size, `layer ${y}`).toBe(1);
        expect([...s][0], `layer ${y}`).toBe(LOOKS.side[stone * 2 + (Math.floor(y / BAND_LAYERS) % 2)]);
      }
      // Bands change at multiples of three only.
      for (let y = 4; y <= 13; y++) {
        const same = [...byLayer.get(y)!][0] === [...byLayer.get(y - 1)!][0];
        expect(same, `layer ${y}`).toBe(y % BAND_LAYERS !== 0);
      }
    }
  });

  it("gives the isolated cut a lipped rim and banded soil walls", () => {
    const { tones } = fineCov;
    // The cut at (30, 6, 25): its neighbours' sides face into it.
    const walls = [keyOf(0, { x: 29, y: 6, z: 25 }), keyOf(1, { x: 31, y: 6, z: 25 }), keyOf(4, { x: 30, y: 6, z: 24 }), keyOf(5, { x: 30, y: 6, z: 26 })];
    for (const k of walls) {
      const t = tones.get(k)!;
      expect(t.has(LOOKS.lip[mat("grass")]!), k).toBe(true);
      expect(t.has(LOOKS.side[mat("grass") * 2 + (Math.floor(6 / BAND_LAYERS) % 2)]!), k).toBe(true);
    }
    expect(tones.get(keyOf(TOP, { x: 30, y: 5, z: 25 }))!.size).toBe(1); // the floor of the cut
  });

  it("keeps occupied silhouettes identical at both levels", () => {
    expect([...coarseCov.area.keys()].sort()).toEqual([...fineCov.area.keys()].sort());
  });
});

// ---- wet ground ----

describe("wet ground (plan 5, V4)", () => {
  // 16 x 16 x 16 blocks: stone below layer 3, a dirt layer at 3 and a trench along z at x = 8 that
  // holds water or air. Faces and AO are the same either way; with water, the dirt beside it is wet.
  const world = (water: boolean) =>
    new Dense({ x: 16, y: 16, z: 16 }).box(0, 0, 0, 15, 2, 15, "stone").box(0, 3, 0, 15, 3, 15, "dirt").box(8, 3, 0, 8, 3, 15, water ? "water" : "air");
  const wetWorld = world(true), dryWorld = world(false);
  const wet = wetWorld.store(-300), dry = dryWorld.store();
  const levels = (s: BlockStore) => {
    const m = meshChunk(s, 0, LOOKS);
    return { fine: m.fine, coarse: m.coarse };
  };
  const meshes = { wet: levels(wet), dry: levels(dry) };
  const isWet = (x: number, y: number, z: number): boolean => wet.wetAt({ x, y, z });
  /** The quad drawing block face `face` of (x, y, z), and the linear RGB of its four vertices. */
  const drawn = (mesh: BlockMesh, face: number, x: number, y: number, z: number): { quad: Quad; colors: number[][] } => {
    const want = keyOf(face, { x, y, z });
    for (const quad of quads([mesh], dryWorld.origin)) {
      if (quad.face !== face) continue;
      for (const [key] of cells(quad)) {
        if (key !== want) continue;
        const colors = [0, 1, 2, 3].map((k) => [...mesh.colors.slice((quad.q * 4 + k) * 3, (quad.q * 4 + k) * 3 + 3)]);
        return { quad, colors };
      }
    }
    throw new Error(`no quad draws ${want}`);
  };

  it("marks the dirt beside the water wet, and nothing else", () => {
    for (let z = 0; z < 16; z++)
      for (let x = 0; x < 16; x++) for (let y = 0; y < 5; y++) expect(isWet(x, y, z), `${x},${y},${z}`).toBe(y === 3 && (x === 7 || x === 9));
  });

  it("a wet top is 0.75× the dry colour", () => {
    expect(WET_SHADE).toBe(0.75);
    const dirt = mat("dirt");
    for (const level of ["fine", "coarse"] as const) {
      // Wetness changes no tone: the two-tone looks are intact.
      expect(coverage([meshes.wet[level]], dryWorld.origin).tones).toEqual(coverage([meshes.dry[level]], dryWorld.origin).tones);
      let wetTops = 0;
      for (let z = 0; z < 16; z++)
        for (const x of [5, 6, 7, 9, 10, 11]) {
          const a = drawn(meshes.wet[level], TOP, x, 3, z), b = drawn(meshes.dry[level], TOP, x, 3, z);
          expect(a.quad.tone).toBe(b.quad.tone);
          expect(a.quad.tone).toBe(topTone(LOOKS, dirt, x, z, level === "coarse"));
          // Nothing occludes these tops: one colour per quad, its tone's.
          for (const { colors } of [a, b]) for (const c of colors) expect(c).toEqual(colors[0]);
          for (let c = 0; c < 3; c++) expect(b.colors[0]![c]).toBeCloseTo(LOOKS.toneLinear[b.quad.tone * 3 + c]!, 6);
          const shade = isWet(x, 3, z) ? WET_SHADE : 1;
          if (shade !== 1) wetTops++;
          for (let c = 0; c < 3; c++) expect(a.colors[0]![c], `${level} ${x},${z}`).toBeCloseTo(b.colors[0]![c]! * shade, 6);
        }
      expect(wetTops).toBe(32);
    }
  });

  it("darkens every drawn face of a wet cell, at both levels", () => {
    // The dirt's sides that face the trench, against water or air: the same quads, wet or dry.
    for (const level of ["fine", "coarse"] as const)
      for (let z = 0; z < 16; z++)
        for (const [x, face] of [[7, 0], [9, 1]] as const) {
          const a = drawn(meshes.wet[level], face, x, 3, z), b = drawn(meshes.dry[level], face, x, 3, z);
          expect(a.quad.corners).toEqual(b.quad.corners);
          expect(a.quad.tone).toBe(b.quad.tone);
          for (let k = 0; k < 4; k++) for (let c = 0; c < 3; c++) expect(a.colors[k]![c]).toBeCloseTo(b.colors[k]![c]! * WET_SHADE, 6);
        }
  });

  it("wet and dry tops do not merge", () => {
    for (const level of ["fine", "coarse"] as const) {
      for (const quad of quads([meshes.wet[level]], dryWorld.origin)) {
        if (quad.face !== TOP) continue;
        const states = new Set([...cells(quad)].map(([key]) => {
          const [x, y, z] = key.split("|")[1]!.split(",").map(Number) as [number, number, number];
          return isWet(x, y, z);
        }));
        expect(states.size, `${level} quad ${quad.q}`).toBe(1);
      }
      // Dry, the same tops merge across x = 6 | 7: only the wet bit keeps them apart.
      const across = (mesh: BlockMesh) =>
        [...Array(16).keys()].some((z) => {
          const q = drawn(mesh, TOP, 6, 3, z).quad;
          return [...cells(q)].some(([key]) => key === keyOf(TOP, { x: 7, y: 3, z }));
        });
      expect(across(meshes.dry[level]), level).toBe(true);
      expect(across(meshes.wet[level]), level).toBe(false);
    }
  });
});

// ---- dirty chunks ----

describe("dirty chunks", () => {
  // 48 x 48 x 48: 3 x 3 x 3 chunks.
  const store = new Dense({ x: 48, y: 48, z: 48 }).box(0, 0, 0, 47, 20, 47, "stone").store();
  const ci = (x: number, y: number, z: number) => store.chunkIndex(x, y, z);
  const sorted = (xs: number[]) => [...xs].sort((a, b) => a - b);
  const cells = (...ps: [number, number, number][]): BlockPos[] => ps.map(([x, y, z]) => ({ x, y, z }));

  it("dirties only the chunk of an interior cell", () => {
    expect(dirtyChunks(store, { changedChunks: [ci(1, 1, 1)], changedCells: cells([24, 24, 24]) })).toEqual([ci(1, 1, 1)]);
  });

  it("adds every chunk whose halo holds the cell, diagonals included", () => {
    expect(dirtyChunks(store, { changedChunks: [ci(1, 1, 1)], changedCells: cells([16, 24, 24]) })).toEqual(sorted([ci(0, 1, 1), ci(1, 1, 1)]));
    expect(dirtyChunks(store, { changedChunks: [ci(0, 0, 0)], changedCells: cells([15, 4, 15]) })).toEqual(sorted([ci(0, 0, 0), ci(1, 0, 0), ci(0, 0, 1), ci(1, 0, 1)]));
    const corner = dirtyChunks(store, { changedChunks: [ci(0, 0, 0)], changedCells: cells([15, 15, 15]) });
    expect(corner).toEqual(sorted([0, 1].flatMap((y) => [0, 1].flatMap((z) => [0, 1].map((x) => ci(x, y, z))))));
  });

  it("stops at the volume edge", () => {
    expect(dirtyChunks(store, { changedChunks: [ci(0, 0, 0)], changedCells: cells([0, 0, 0]) })).toEqual([ci(0, 0, 0)]);
    expect(dirtyChunks(store, { changedChunks: [ci(2, 2, 2)], changedCells: cells([47, 47, 47]) })).toEqual([ci(2, 2, 2)]);
  });

  it("dirties the one-chunk neighbourhood of a whole-chunk replacement", () => {
    expect(dirtyChunks(store, { changedChunks: [ci(1, 1, 1)], changedCells: undefined })).toHaveLength(27);
    expect(dirtyChunks(store, { changedChunks: [ci(0, 0, 0)], changedCells: undefined })).toEqual(
      sorted([0, 1].flatMap((y) => [0, 1].flatMap((z) => [0, 1].map((x) => ci(x, y, z))))),
    );
  });

  it("lists each chunk once", () => {
    const out = dirtyChunks(store, { changedChunks: [ci(1, 1, 1), ci(1, 1, 1)], changedCells: cells([20, 20, 20], [21, 20, 20], [20, 20, 20]) });
    expect(out).toEqual([ci(1, 1, 1)]);
  });
});

// ---- regions ----

function publication(kind: BlockPublication["kind"], store: BlockStore, previous: BlockStore | undefined, changedCells?: BlockPos[]): BlockPublication {
  const changedChunks = previous === undefined || kind === "baseline" ? [] : previous.changedChunks(store);
  return { kind, store, previous, changedChunks, changedBodies: [], changedCells, cellBodies: changedCells === undefined ? undefined : [], changedScenery: [] };
}

describe("render regions", () => {
  // 80 x 32 x 32 blocks: 5 x 2 x 2 chunks, so two regions along x (chunks 0-3 and chunk 4).
  const base = new Dense({ x: 80, y: 32, z: 32 }).box(0, 0, 0, 79, 3, 31, "stone");
  const s0 = base.store();

  it("groups 4 x 4 chunk columns, all layers, into one region", () => {
    const r = new BlockRegions(LOOKS);
    r.publish(publication("baseline", s0, undefined));
    expect(REGION_CHUNKS).toBe(4);
    expect(r.regionGrid).toEqual({ x: 2, z: 1 });
    expect(r.regionOf(s0.chunkIndex(3, 1, 1))).toBe(0);
    expect(r.regionOf(s0.chunkIndex(4, 0, 0))).toBe(1);
  });

  it("batches a baseline into regions equal to their chunks' meshes", () => {
    const r = new BlockRegions(LOOKS);
    r.publish(publication("baseline", s0, undefined));
    expect(r.pending).toBe([...Array(s0.chunkCount).keys()].filter((i) => s0.isPresent(i)).length);
    const batches = r.process(Infinity);
    expect(r.pending).toBe(0);
    expect(batches.map((b) => b.region).sort()).toEqual([0, 1]);
    for (const b of batches) {
      let want = 0;
      for (let i = 0; i < s0.chunkCount; i++) if (r.regionOf(i) === b.region) want += meshChunk(s0, i, LOOKS).fine.quadCount;
      expect(b.fine.quadCount).toBe(want);
      expect(b.coarse.quadCount).toBeLessThanOrEqual(want);
      expect([...b.coarse.bounds]).toEqual([...b.fine.bounds]);
    }
  });

  it("swaps both regions of a corner edit together, with its face and diagonal AO", () => {
    const r = new BlockRegions(LOOKS);
    r.publish(publication("baseline", s0, undefined));
    r.process(Infinity);
    // A block placed at (63, 4, 15): the corner of chunk (3, 0, 0), the last chunk of region 0.
    // Its halo reaches chunks (4, 0, 0) and (3, 0, 1) and, diagonally, (4, 0, 1) in region 1.
    const s1 = base.clone().set(63, 4, 15, "cobble").store();
    r.publish(publication("edit", s1, s0, [{ x: 63, y: 4, z: 15 }]));
    expect(r.pending).toBe(4);
    const got: number[][] = [];
    for (let k = 0; k < 20 && r.pending > 0; k++) got.push(r.process(0).map((b) => b.region));
    const nonEmpty = got.filter((g) => g.length > 0);
    expect(nonEmpty).toEqual([[0, 1]]);
    expect(got[got.length - 1]).toEqual([0, 1]);
  });

  it("adopts an edit that touches no chunk (a clear), and the next edit stays incremental", () => {
    const r = new BlockRegions(LOOKS);
    r.publish(publication("baseline", s0, undefined));
    r.process(Infinity);
    const nothing = { cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [] };
    const s1 = s0.applyChange(nothing, s0.eventCursor + 1).store;
    expect(r.publish(publication("edit", s1, s0, []))).toBe("update");
    expect(r.pending).toBe(0);
    const s2 = base.clone().set(63, 4, 15, "cobble").store();
    expect(r.publish(publication("edit", s2, s1, [{ x: 63, y: 4, z: 15 }]))).toBe("update");
    expect(r.pending).toBe(4);
  });

  it("reflects the corner edit across the region boundary", () => {
    const r = new BlockRegions(LOOKS);
    r.publish(publication("baseline", s0, undefined));
    r.process(Infinity);
    const s1 = base.clone().set(63, 4, 15, "cobble").store();
    r.publish(publication("edit", s1, s0, [{ x: 63, y: 4, z: 15 }]));
    const batches = r.process(Infinity);
    const region1 = batches.find((b) => b.region === 1)!;
    // The top of block (64, 3, 16) lies in chunk (4, 0, 1), diagonal to the edit across both a
    // chunk corner and the region boundary; its corner (64, 4, 16) sees the cobble diagonally.
    const shades: number[] = [];
    for (const quad of quads([region1.fine], base.origin)) {
      if (quad.face !== TOP) continue;
      const e = extent(quad);
      // Quads holding block (64, 3, 16)'s top: x in [lo, hi) along FACE_U/V of +y (z, x).
      if (!(e.lo[0] <= 16 && 16 < e.hi[0] && e.lo[1] <= 64 && 64 < e.hi[1])) continue;
      quad.corners.forEach((c, k) => {
        if (c[0] === 64 && c[1] === 4 && c[2] === 16) shades.push(shade(LOOKS, quad, k));
      });
    }
    expect(shades).toHaveLength(1);
    expect(shades[0]).toBeCloseTo(AO_CURVE[2], 6);
    // Before the edit the same corner was unoccluded.
    const before = new BlockRegions(LOOKS);
    before.publish(publication("baseline", s0, undefined));
    const unlit = before.process(Infinity).find((b) => b.region === 1)!;
    for (const quad of quads([unlit.fine], base.origin))
      quad.corners.forEach((c, k) => {
        if (quad.face === TOP && c[0] === 64 && c[1] === 4 && c[2] === 16) expect(shade(LOOKS, quad, k)).toBeCloseTo(1, 6);
      });
    // The new block's +x face looks into region 1 but belongs to region 0.
    const region0 = batches.find((b) => b.region === 0)!;
    expect(coverage([region0.fine], base.origin).area.get(keyOf(0, { x: 63, y: 4, z: 15 }))).toBe(1);
  });

  it("meshes visible chunks first and coalesces repeated work", () => {
    const r = new BlockRegions(LOOKS);
    r.publish(publication("baseline", s0, undefined));
    r.process(Infinity);
    const meshed0 = r.stats.chunksMeshed;
    const s1 = base.clone().set(20, 4, 8, "cobble").store();
    const s2 = base.clone().set(20, 4, 8, "cobble").set(21, 4, 8, "cobble").store();
    r.publish(publication("edit", s1, s0, [{ x: 20, y: 4, z: 8 }]));
    r.publish(publication("edit", s2, s1, [{ x: 21, y: 4, z: 8 }]));
    expect(r.pending).toBe(1);
    r.process(Infinity);
    expect(r.stats.chunksMeshed - meshed0).toBe(1);

    const order: number[] = [];
    const visible = s0.chunkIndex(4, 0, 1);
    const q = new BlockRegions(LOOKS, { onChunk: (i) => order.push(i) });
    q.publish(publication("baseline", s0, undefined));
    q.process(0, (i) => (i === visible ? 0 : 1));
    expect(order).toEqual([visible]);
  });

  it("drops obsolete work and cached meshes when the world is replaced", () => {
    const r = new BlockRegions(LOOKS);
    r.publish(publication("baseline", s0, undefined));
    r.process(Infinity);
    const s1 = base.clone().set(20, 4, 8, "cobble").store();
    r.publish(publication("edit", s1, s0, [{ x: 20, y: 4, z: 8 }]));
    const other = new Dense({ x: 80, y: 32, z: 32 }).box(0, 0, 0, 79, 1, 31, "sand").store();
    r.publish(publication("baseline", other, s1));
    expect(r.store).toBe(other);
    expect(r.pending).toBe([...Array(other.chunkCount).keys()].filter((i) => other.isPresent(i)).length);
    const batches = r.process(Infinity);
    for (const b of batches) for (const quad of quads([b.fine], base.origin)) expect(LOOKS.tones[quad.tone]!.startsWith("sand")).toBe(true);
  });

  it("rebuilds everything when a publication does not follow its store", () => {
    const r = new BlockRegions(LOOKS);
    r.publish(publication("baseline", s0, undefined));
    r.process(Infinity);
    const s1 = base.clone().set(20, 4, 8, "cobble").store();
    const s2 = base.clone().set(21, 4, 8, "cobble").store();
    r.publish(publication("edit", s2, s1, [{ x: 21, y: 4, z: 8 }]));
    expect(r.pending).toBe([...Array(s2.chunkCount).keys()].filter((i) => s2.isPresent(i)).length);
  });
});

// ---- three.js regions ----

describe("block terrain", () => {
  const base = new Dense({ x: 80, y: 32, z: 32 }).box(0, 0, 0, 79, 3, 31, "stone");
  const s0 = base.store();

  it("draws each region at two levels, the far one always casting shadows", () => {
    const t = new BlockTerrain(LOOKS, voxelMaterial({ fx: false }));
    t.publish(publication("baseline", s0, undefined));
    expect(t.ready).toBe(false);
    t.process(Infinity);
    expect(t.ready).toBe(true);
    const meshes = t.group.children;
    expect(meshes).toHaveLength(4);
    const near = new PerspectiveCamera(35, 16 / 9, 0.1, 1000);
    near.position.set(4, 10, 20);
    near.lookAt(4, 0, 4);
    t.update(near, 900);
    let s = t.stats();
    expect(s.regions).toBe(2);
    expect(s.fine).toBeGreaterThanOrEqual(1);
    const far = new PerspectiveCamera(35, 16 / 9, 0.1, 5000);
    far.position.set(4, 2000, 2000);
    far.lookAt(4, 0, 4);
    t.update(far, 900);
    s = t.stats();
    expect(s.fine).toBe(0);
    for (const m of meshes) {
      if (!m.name.endsWith("_coarse")) {
        expect(m.visible).toBe(false);
        continue;
      }
      expect(m.castShadow).toBe(true);
      expect(m.layers.isEnabled(SHADOW_LAYER)).toBe(true);
      expect(m.layers.isEnabled(0)).toBe(true);
    }
    expect(s.meshMillis).toBeGreaterThan(0);
    expect(s.uploadMillis).toBeGreaterThanOrEqual(0);
    expect(s.chunksMeshed).toBeGreaterThan(0);
  });

  it("disposes superseded region buffers on a swap, a replacement and dispose", () => {
    const t = new BlockTerrain(LOOKS, voxelMaterial({ fx: false }));
    t.publish(publication("baseline", s0, undefined));
    t.process(Infinity);
    const disposed: string[] = [];
    const watched = new WeakSet<object>();
    const watch = () => {
      for (const m of t.group.children) {
        const g = (m as unknown as { geometry: { addEventListener(n: string, f: () => void): void } }).geometry;
        if (watched.has(g)) continue;
        watched.add(g);
        g.addEventListener("dispose", () => disposed.push(m.name));
      }
    };
    watch();
    const s1 = base.clone().set(70, 4, 8, "cobble").store();
    t.publish(publication("edit", s1, s0, [{ x: 70, y: 4, z: 8 }]));
    t.process(Infinity);
    expect(disposed.sort()).toEqual(["blocks_1_0", "blocks_1_0_coarse"]);
    expect(t.group.children).toHaveLength(4);
    disposed.length = 0;
    watch();
    const other = new Dense({ x: 80, y: 32, z: 32 }).box(0, 0, 0, 79, 1, 31, "sand").store();
    t.publish(publication("baseline", other, s1));
    // The old world stays drawn until its replacement is ready, then goes at once.
    expect(disposed).toHaveLength(0);
    expect(t.group.children).toHaveLength(4);
    t.process(Infinity);
    expect(disposed).toHaveLength(4);
    expect(t.group.children).toHaveLength(4);
    disposed.length = 0;
    watch();
    t.dispose();
    expect(disposed).toHaveLength(4);
    expect(t.group.children).toHaveLength(0);
  });
});

it("lays a dark floor under the whole volume, seen only from above it", () => {
  const { volume } = islandManifest.blocks;
  const floor = underground(volume);
  floor.updateMatrixWorld();
  const box = new Box3().setFromObject(floor);
  const { origin, size, blockMeters: bm } = volume;
  expect([box.min.x, box.max.x, box.min.z, box.max.z]).toEqual([origin.x, origin.x + size.x * bm, origin.z, origin.z + size.z * bm]);
  expect(box.max.y).toBeLessThan(origin.y);
  expect(origin.y - box.max.y).toBeLessThan(0.1);
  const from = (y: number, dy: number) => new Raycaster(new Vector3(3, y, 5), new Vector3(0, dy, 0)).intersectObject(floor).length;
  expect([from(10, -1), from(origin.y - 10, 1)]).toEqual([1, 0]);
  expect(floor.castShadow).toBe(false);
});

describe("block terrain replacement", () => {
  const first = new Dense({ x: 80, y: 32, z: 32 }).box(0, 0, 0, 79, 3, 31, "stone");
  const second = new Dense({ x: 80, y: 32, z: 32 }).box(0, 0, 0, 79, 1, 31, "sand");

  it("keeps the old world's regions drawn until every region of the replacement is ready, then swaps them at once", () => {
    const t = new BlockTerrain(LOOKS, voxelMaterial({ fx: false }));
    t.publish(publication("baseline", first.store(), undefined));
    t.process(Infinity);
    const old = [...t.group.children];
    expect(old).toHaveLength(4);
    const s1 = second.store();
    t.publish(publication("baseline", s1, undefined));
    expect(t.ready).toBe(false);
    // Mesh one chunk at a time: nothing of the new world shows, and nothing of the old one goes, until it is complete.
    let rounds = 0;
    while (!t.process(0)) {
      rounds++;
      expect(t.group.children).toEqual(old);
    }
    expect(rounds).toBeGreaterThan(1);
    expect(t.group.children).toHaveLength(4);
    expect(t.group.children.some((m) => old.includes(m))).toBe(false);
    expect(t.stats().regions).toBe(2);
  });

  it("an edit that lands while a replacement builds is part of the one swap", () => {
    const t = new BlockTerrain(LOOKS, voxelMaterial({ fx: false }));
    t.publish(publication("baseline", first.store(), undefined));
    t.process(Infinity);
    const old = [...t.group.children];
    const s1 = second.store();
    t.publish(publication("baseline", s1, undefined));
    t.process(0);
    // Across the region boundary (x = 64 blocks): both regions change.
    const s2 = second.clone().set(63, 2, 8, "cobble").set(64, 2, 8, "cobble").store();
    t.publish(publication("edit", s2, s1, [{ x: 63, y: 2, z: 8 }, { x: 64, y: 2, z: 8 }]));
    while (!t.process(0)) expect(t.group.children).toEqual(old);
    const tall = (name: string) => {
      const m = t.group.getObjectByName(name) as unknown as { geometry: { boundingBox: { max: { y: number } } } };
      return m.geometry.boundingBox.max.y;
    };
    // Origin y = -2 m: sand (layers 0..1) tops out at -1 m, the cobble (layer 2) at -0.5 m, in both regions.
    expect([tall("blocks_0_0"), tall("blocks_1_0")]).toEqual([-0.5, -0.5]);
  });

  it("shows the very first world region by region, as it is meshed", () => {
    const t = new BlockTerrain(LOOKS, voxelMaterial({ fx: false }));
    t.publish(publication("baseline", first.store(), undefined));
    let seen = 0;
    while (!t.process(0)) seen = Math.max(seen, t.group.children.length);
    expect(seen).toBeGreaterThan(0);
  });
});

// ---- the island ----

describe("island blocks", () => {
  const raw = gunzipSync(readFileSync(new URL("../../../../../assets/runtime/world/island.blocks.json.gz", import.meta.url))).toString("utf8");
  const store = BlockStore.fromFull(parse("BlockWorld", JSON.parse(raw)), islandRules());
  const ground = Ground.fromStore(store, islandRules());
  const o = store.volume.origin;
  const topMaterial = (x: number, z: number): number | undefined => ground.exterior(o.x + (x + 0.5) * BM, o.z + (z + 0.5) * BM)?.material;

  it("meshes the island in regions under budget with the same silhouette at both levels", () => {
    const r = new BlockRegions(LOOKS);
    r.publish(publication("baseline", store, undefined));
    const t0 = performance.now();
    const batches = r.process(Infinity);
    const total = performance.now() - t0;
    let fine = 0;
    let coarse = 0;
    const area = [new Float64Array(6), new Float64Array(6)];
    for (const b of batches) {
      fine += b.fine.quadCount * 2;
      coarse += b.coarse.quadCount * 2;
      expect([...b.coarse.bounds], `region ${b.region}`).toEqual([...b.fine.bounds]);
      [b.fine, b.coarse].forEach((m, level) => {
        for (const quad of quads([m], store.volume.origin)) {
          const e = extent(quad);
          area[level]![quad.face] = area[level]![quad.face]! + (e.hi[0] - e.lo[0]) * (e.hi[1] - e.lo[1]);
        }
      });
    }
    for (let f = 0; f < 6; f++) expect(area[1]![f], `face ${f}`).toBeCloseTo(area[0]![f]!, 6);
    expect(batches.length).toBe(64);
    expect(fine).toBeLessThan(400_000);
    expect(coarse * 2).toBeLessThan(fine);
    if (process.env.SYMBIOS_MEASURE) {
      const s = r.stats;
      console.info(
        `island: ${s.chunksMeshed} chunks in ${s.meshMillis.toFixed(1)} ms (max ${s.maxChunkMillis.toFixed(2)} ms/chunk), ` +
          `batch ${s.batchMillis.toFixed(1)} ms, process ${total.toFixed(1)} ms, triangles fine ${fine} coarse ${coarse}`,
      );
    }
  });

  it("keeps grass tops calm: two tones in broad patches, as the heightfield had them", () => {
    for (const slug of ["grass", "meadow_grass", "forest_floor"]) {
      const m = mat(slug);
      let pairs = 0;
      let changes = 0;
      let alt = 0;
      let blocks = 0;
      const base = LOOKS.top[m * 2]!;
      const s = store.volume.size;
      for (let z = 0; z < s.z; z++)
        for (let x = 0; x < s.x - 1; x++) {
          if (topMaterial(x, z) !== m) continue;
          blocks++;
          const tone = topTone(LOOKS, m, x, z, false);
          if (tone !== base) alt++;
          if (topMaterial(x + 1, z) !== m) continue;
          pairs++;
          if (topTone(LOOKS, m, x + 1, z, false) !== tone) changes++;
        }
      expect(blocks, slug).toBeGreaterThan(1000);
      expect(changes / pairs, slug).toBeLessThanOrEqual(0.06);
      expect(alt / blocks, slug).toBeGreaterThan(0.1);
      expect(alt / blocks, slug).toBeLessThan(0.5);
    }
  });
});

it("keeps dyed plank and yellow tile distinct from plain building blocks at both levels", () => {
  const d = new Dense({ x: 16, y: 16, z: 16 });
  const slugs = ["dyed_plank", "plank", "yellow_tile", "clay_tile"];
  slugs.forEach((slug, i) => d.set(1 + i * 3, 4, 3, slug));
  const { fine, coarse } = meshChunk(d.store(), 0, LOOKS);
  for (const mesh of [fine, coarse]) {
    const tops = [...quads([mesh], d.origin)].filter(q => q.face === TOP);
    expect(new Set(tops.map(q => hexOf(LOOKS.tones[q.tone]!))).size).toBeGreaterThanOrEqual(slugs.length);
  }
});

describe("motifs", () => {
  const COLOURS = ["black", "blue", "red", "green", "yellow", "white"] as const;
  const KINDS = ["plank", "felt", "tile"] as const;

  /** The tone names of one face of a lone block, the top row first, as one sees it from outside. */
  function seen(slug: string, face: number, beside: readonly (readonly [number, number, number])[] = []): string[][] {
    const at = [5, 5, 5] as const, d = new Dense({ x: 16, y: 16, z: 16 }).set(...at, slug);
    for (const [x, y, z] of beside) d.set(at[0] + x, at[1] + y, at[2] + z, "stone");
    const out = Array.from({ length: 8 }, () => Array<string>(8).fill(""));
    for (const quad of quads([meshChunk(d.store(), 0, LOOKS).fine], d.origin)) {
      const { axis, lo, hi } = extent(quad);
      if (quad.face !== face || lo.some((v, k) => [0, 1, 2].filter((i) => i !== axis)[k] === undefined || v < 0)) continue;
      const [a, b] = [0, 1, 2].filter((i) => i !== axis) as [number, number];
      const corners = quad.corners.map((c) => [(c[a]! - at[a]!) * 8, (c[b]! - at[b]!) * 8] as const);
      if (corners.some(([u, v]) => u < 0 || v < 0 || u > 8 || v > 8)) continue;
      const us = corners.map(([u]) => u), vs = corners.map(([, v]) => v);
      for (let v = Math.min(...vs); v < Math.max(...vs); v++) for (let u = Math.min(...us); u < Math.max(...us); u++) {
        // Sides: the height, and to the right as one faces them. Tops: along x, with z toward the eye.
        const [across, down] = axis === 0 ? [face === 0 ? 7 - v : v, 7 - u] : axis === 1 ? [u, v] : [face === 5 ? 7 - u : u, 7 - v];
        expect(out[down]![across]).toBe("");
        out[down]![across] = LOOKS.tones[quad.tone]!;
      }
    }
    return out;
  }

  it("shows the boards, the joints and the glint the right way up on every side, also in a corner", () => {
    for (const slug of ["red_plank", "blue_tile", "yellow_tile"]) {
      const { tones, rows } = BLOCK_LOOKS[slug]!.motif!;
      const want = rows.map((r) => [...r].map((c) => tones[Number(c)]!));
      for (const face of [0, 1, 2, 4, 5]) {
        expect(seen(slug, face), `${slug} ${face}`).toEqual(want);
        // Uneven contact shade cuts the pieces along the diagonal, one way or the other, and moves none.
        for (const beside of [[[1, 1, 1]], [[-1, 1, 1]], [[1, 1, -1], [1, -1, 1]], [[-1, -1, -1]]] as const) expect(seen(slug, face, beside), `${slug} ${face} ${beside}`).toEqual(want);
      }
    }
  });

  it("gives each colour one tone from afar and on every side, and tells it from the others by lightness alone", () => {
    for (const kind of KINDS) {
      const light = COLOURS.map((colour) => {
        const { top, side } = BLOCK_LOOKS[`${colour}_${kind}`]!;
        expect([top, side], `${colour} ${kind}`).toEqual([[top[0]], [top[0]]]);
        return lum(hexOf(top[0]));
      });
      light.slice(1).forEach((l, i) => expect(l - light[i]!, `${COLOURS[i]} and ${COLOURS[i + 1]} ${kind}`).toBeGreaterThan(12));
    }
  });

  it("tells wood, felt and tile of one colour apart", () => {
    for (const colour of COLOURS) {
      const [plank, felt, tile] = KINDS.map((kind) => new Set(seen(`${colour}_${kind}`, 4).flat()));
      expect([plank!.size, felt!.size, tile!.size], colour).toEqual([2, 1, 3]);
    }
  });

  it("refuses a motif that is not eight by eight", () => {
    const red_plank = { ...BLOCK_LOOKS.red_plank!, motif: { tones: ["#ffffff"], rows: ["0000"] } };
    expect(() => compileLooks(islandRules().materials, { ...BLOCK_LOOKS, red_plank })).toThrow(/red_plank.*motif/);
  });
});

// ---- snow cover ----

describe("snow tint", () => {
  const snowCase = (vectors.worldCases as unknown as { name: string; world: unknown; rulesVolume: BlockWorld["volume"] }[]).find((c) => c.name.startsWith("format 3 snow cover"))!;
  const rules = (): BlockRules => ({ ...islandRules(), volume: structuredClone(snowCase.rulesVolume) });
  // The vector's own patches lie over the sea, which the kernel never covers (patchCover), so the
  // fixture moves its snow onto the grass of z 16..31: dusting at (0,20) and (16,20), deep at (8,28) and (28,28).
  const edit = (store: BlockStore, snow: { x: number; z: number; level: 0 | 1 | 2 }[], seq: number) =>
    store.applyChange({ cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [], snow }, seq).store;
  const OWN = [{ x: 0, z: 0 }, { x: 4, z: 0 }, { x: 0, z: 4 }];
  const GRASS = [{ x: 0, z: 20, level: 1 as const }, { x: 16, z: 20, level: 1 as const }, { x: 8, z: 28, level: 2 as const }, { x: 28, z: 28, level: 2 as const }];
  const byZX = (a: { x: number; z: number }, b: { x: number; z: number }) => a.z - b.z || a.x - b.x;
  const snowy = edit(BlockStore.fromFull(parse("BlockWorld", snowCase.world), rules()),
    [...OWN.map((p) => ({ ...p, level: 0 as const })), ...GRASS].sort(byZX), 1);
  const bare = edit(snowy, GRASS.map((p) => ({ ...p, level: 0 as const })).sort(byZX), 2);
  const TOP_FACE = 2;

  /** Top quads of the whole volume with their patch's snow level and colour residual per level of tint. */
  function topQuads(store: BlockStore, far: boolean) {
    const out: { level: number; consistency: Record<0 | 1 | 2, number>; colors: number[]; quad: number }[] = [];
    const v = store.volume;
    for (let i = 0; i < store.chunkCount; i++) {
      const m = meshChunk(store, i, LOOKS)[far ? "coarse" : "fine"];
      for (let q = 0; q < m.quadCount; q++) {
        if (m.faces[q] !== TOP_FACE) continue;
        const cx = (m.positions[q * 12]! + m.positions[q * 12 + 6]!) / 2, cz = (m.positions[q * 12 + 2]! + m.positions[q * 12 + 8]!) / 2;
        const level = store.snowLevel(Math.floor((cx - v.origin.x) / v.blockMeters), Math.floor((cz - v.origin.z) / v.blockMeters));
        const lin = [0, 1, 2].map((c) => LOOKS.toneLinear[m.tones[q]! * 3 + c]!);
        const colors = Array.from(m.colors.subarray(q * 12, q * 12 + 3));
        // The shade s a tint t would imply on each channel; a right tint gives one s on all three.
        const spread = (t: number) => {
          const s = colors.map((c, k) => c / (lin[k]! + (1 - lin[k]!) * t));
          return Math.max(...s) - Math.min(...s);
        };
        out.push({ level, consistency: { 0: spread(0), 1: spread(0.5), 2: spread(1) }, colors, quad: q });
      }
    }
    return out;
  }

  for (const far of [false, true]) {
    it(`tints top faces by their patch's level, half white at level 1 and white at level 2 (${far ? "far" : "near"})`, () => {
      const quads = topQuads(snowy, far);
      for (const level of [0, 1, 2] as const) {
        const own = quads.filter((q) => q.level === level);
        expect(own.length, `level ${level}`).toBeGreaterThan(0);
        for (const q of own) expect(q.consistency[level], `level ${level}`).toBeLessThan(1e-5);
      }
      // Full white: the three channels are equal, and the untinted tones are not.
      for (const q of quads.filter((q) => q.level === 2)) expect(Math.max(...q.colors) - Math.min(...q.colors)).toBeLessThan(1e-6);
      expect(quads.some((q) => q.level === 1 && q.consistency[0] > 1e-3)).toBe(true);
      // The same world without snow draws every top untinted.
      for (const q of topQuads(bare, far)) expect(q.consistency[0]).toBeLessThan(1e-5);
    });
  }

  it("tints top faces only: sides and undersides keep their tone", () => {
    for (let i = 0; i < snowy.chunkCount; i++) {
      const a = meshChunk(snowy, i, LOOKS).fine, b = meshChunk(bare, i, LOOKS).fine;
      const sides = (m: BlockMesh) => Array.from({ length: m.quadCount }, (_, q) => q).filter((q) => m.faces[q] !== TOP_FACE)
        .map((q) => [m.faces[q], ...m.positions.subarray(q * 12, q * 12 + 12), ...m.colors.subarray(q * 12, q * 12 + 12)].join());
      expect(sides(a).sort()).toEqual(sides(b).sort());
    }
  });

  it("does not merge a snowy top with a bare one, and leaves a bare world's mesh unchanged", () => {
    const quads = topQuads(snowy, false);
    for (const level of [1, 2]) expect(quads.filter((q) => q.level === level).length).toBeGreaterThan(0);
    // No quad straddles two levels: each was classified by its centre, and a straddler would fail the tint check above.
    expect(topQuads(bare, false).every((q) => q.level === 0)).toBe(true);
  });

  // The kernel covers only a column's highest support with no liquid or roof above it (patchCover).
  describe("tints only what the kernel covers", () => {
    const SIZE = { x: 32, y: 32, z: 32 };
    const patch = (x: number, z: number) => ({ x, z, level: 2 as const });
    const build = () => {
      const d = new Dense(SIZE).box(0, 0, 0, 31, 7, 31, "stone");
      // Patch (0,0): an open top, a roofed bed (a slab at y 12 over x 0..1) and a hollow (floor at y 3, ceiling y 6..7).
      d.box(0, 12, 0, 1, 12, 3, "stone");
      d.box(8, 4, 0, 11, 5, 3, "air");
      // Patch (16,0): a pond, water at y 4..5 over a bed at y 3.
      d.box(16, 4, 0, 19, 5, 3, "water");
      const dry = d.store((d.origin.y + 6 * BM) * 1000);
      const snow = [patch(0, 0), patch(8, 0), patch(16, 0)];
      const snowy = dry.applyChange({ cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [], snow }, 1).store;
      const bare = snowy.applyChange({ cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [],
        snow: snow.map((p) => ({ ...p, level: 0 as const })) }, 2).store;
      return { snowy, bare };
    };
    const { snowy, bare } = build();
    const meshes = (store: BlockStore) => Array.from({ length: store.chunkCount }, (_, i) => meshChunk(store, i, LOOKS).fine);
    const fine = meshes(snowy), plain = meshes(bare);
    /** The brightness of the up-facing quad over block (x, y, z), or undefined when none is drawn. */
    const topBrightness = (all: BlockMesh[], x: number, y: number, z: number): number | undefined => {
      const v = snowy.volume;
      const cx = v.origin.x + (x + 0.5) * BM, cz = v.origin.z + (z + 0.5) * BM, plane = v.origin.y + (y + 1) * BM;
      for (const m of all)
        for (let q = 0; q < m.quadCount; q++) {
          if (m.faces[q] !== TOP_FACE) continue;
          const p = m.positions.subarray(q * 12, q * 12 + 12);
          const xs = [p[0]!, p[3]!, p[6]!, p[9]!], zs = [p[2]!, p[5]!, p[8]!, p[11]!];
          if (Math.abs(p[1]! - plane) > 1e-6) continue;
          if (cx < Math.min(...xs) || cx > Math.max(...xs) || cz < Math.min(...zs) || cz > Math.max(...zs)) continue;
          return m.colors[q * 12]! + m.colors[q * 12 + 1]! + m.colors[q * 12 + 2]!;
        }
      return undefined;
    };
    const tinted = (x: number, y: number, z: number): boolean => {
      const a = topBrightness(fine, x, y, z), b = topBrightness(plain, x, y, z);
      expect(a, `top at ${x},${y},${z}`).toBeDefined();
      return a! > b! + 1e-4;
    };
    it("tints an exposed top", () => {
      expect(tinted(3, 7, 3)).toBe(true);
      expect(tinted(0, 12, 0)).toBe(true); // a slab's own top is the highest in its column
    });
    it("leaves a roofed bed untinted", () => {
      expect(tinted(0, 7, 0)).toBe(false);
      expect(tinted(3, 7, 3)).toBe(true); // beside the slab, open to the sky
    });
    it("leaves a cave floor untinted, and the ground over it tinted", () => {
      expect(tinted(9, 3, 1)).toBe(false);
      expect(tinted(9, 7, 1)).toBe(true);
    });
    it("leaves a bed under water untinted", () => {
      expect(tinted(17, 3, 1)).toBe(false);
      expect(tinted(21, 7, 1)).toBe(false); // outside every snowy patch
    });
  });

  it("remeshes the chunk columns whose snow changed, and only those", () => {
    const store = new Dense({ x: 48, y: 48, z: 48 }).box(0, 0, 0, 47, 20, 47, "stone").store();
    const ci = (x: number, y: number, z: number) => store.chunkIndex(x, y, z);
    expect(dirtyChunks(store, { changedChunks: [], changedCells: [], changedSnow: [ci(2, 0, 1), ci(2, 1, 1)] })).toEqual([ci(2, 0, 1), ci(2, 1, 1)]);
    expect(dirtyChunks(store, { changedChunks: [], changedCells: undefined, changedSnow: [ci(1, 1, 1)] }))
      .toEqual([ci(1, 1, 1)]);
    expect(dirtyChunks(store, { changedChunks: [ci(0, 0, 0)], changedCells: [{ x: 0, y: 0, z: 0 }] })).toEqual([ci(0, 0, 0)]);
  });
});
