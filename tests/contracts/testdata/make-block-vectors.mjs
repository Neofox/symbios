// Generates block-vectors.json, the shared Go/TypeScript test vectors for the
// block codec, fingerprints and world validation (ADR 0012). It also writes the
// tiny BlockWorld fixture and the three invalid BlockWorld fixtures derived
// from it.
//
// Everything here follows the byte layouts in ADRs 0012 and 0015 using node:crypto only.
// It never imports the codec under test. Worlds are painted from boxes, and
// their anchors are written by hand from those boxes. It is deterministic: no
// Math.random, a fixed seed for the pseudo-random case.
//
// Every world uses the island's material table (worlds/island/manifest.json);
// tests build their rules as the island rules with the world's volume, plus the
// case's extraMaterials appended when it has them (the test_slurry liquid).
// Accepted worlds keep plan 5's rules: each pool's level derives from its volume
// over its region (levelCases pin LevelOf and LitersAt), and wet cells are
// exactly the wettable cells beside a liquid that wets. fingerprintCases are
// hashed without validation.
//
// Every rejection's want is the full message, so Go and TypeScript must print
// the same text. Go adds "blocks: " to world and fingerprint messages; run and
// wet messages carry no prefix in either language.
//
// Run: node tests/contracts/testdata/make-block-vectors.mjs
// Check: node tests/contracts/testdata/make-block-vectors.mjs --check
// --check writes nothing and exits 1 if any file it would write differs (make check-gen runs it).
import { createHash } from "node:crypto";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const check = process.argv.includes("--check");
const drifted = [];
// Every output goes through here, so --check sees exactly what a normal run would write.
function emit(path, text) {
  if (!check) return writeFileSync(path, text);
  if (!existsSync(path) || readFileSync(path, "utf8") !== text) drifted.push(path);
}
const repo = join(here, "../../..");
const tinyPath = join(repo, "contracts/v1/fixtures/valid/BlockWorld/tiny.json");
const invalidDir = join(repo, "contracts/v1/fixtures/invalid/BlockWorld");
const CELLS = 4096;

// ---- layout, straight from the ADR ----

const sha8 = (buf) => createHash("sha256").update(buf).digest().subarray(0, 8);
const hex = (buf) => Buffer.from(buf).toString("hex");

function expand(runs) {
  const out = [];
  for (const [m, c] of runs) for (let k = 0; k < c; k++) out.push(m);
  return out;
}
function pairsToBase64(pairs) {
  const b = Buffer.alloc(pairs.length * 4);
  pairs.forEach(([m, c], i) => {
    b.writeUInt16LE(m, i * 4);
    b.writeUInt16LE(c, i * 4 + 2);
  });
  return b.toString("base64");
}
function runsOf(values) {
  const runs = [];
  for (const v of values) {
    if (runs.length && runs[runs.length - 1][0] === v) runs[runs.length - 1][1]++;
    else runs.push([v, 1]);
  }
  return runs;
}
const encodeValues = (values) => pairsToBase64(runsOf(values));
function wetValues(setCells) {
  const v = new Array(CELLS).fill(0);
  for (const i of setCells) v[i] = 1;
  return v;
}
const encodeWet = (setCells) => (setCells.length === 0 ? null : encodeValues(wetValues(setCells)));
function wetBytes(setCells) {
  const b = Buffer.alloc(512);
  for (const i of setCells) b[i >> 3] |= 1 << (i & 7);
  return b;
}
function chunkFp(values, setCells) {
  const b = Buffer.alloc(CELLS * 2);
  values.forEach((v, i) => b.writeUInt16LE(v, i * 2));
  return hex(sha8(Buffer.concat([b, wetBytes(setCells)])));
}
const airFp = chunkFp(new Array(CELLS).fill(0), []);

const KIND = { sea: 0, spring: 1, pool: 2 };
const int16 = (...xs) => {
  const b = Buffer.alloc(2 * xs.length);
  xs.forEach((x, i) => b.writeInt16LE(x, 2 * i));
  return b;
};
// Bodies are hashed in ascending id byte order; every world here lists them so.
function terrainDigest(chunkFps, bodies) {
  const parts = chunkFps.map((f) => Buffer.from(f === "" ? airFp : f, "hex"));
  for (const b of bodies) {
    parts.push(Buffer.from(b.id, "utf8"), Buffer.from([0, KIND[b.kind]]));
    parts.push(int16(b.anchor.x, b.anchor.y, b.anchor.z));
    const lvl = Buffer.alloc(4);
    lvl.writeInt32LE(b.levelMm);
    parts.push(lvl);
    const vol = Buffer.alloc(8);
    vol.writeBigInt64LE(BigInt(b.volumeLiters ?? -1));
    parts.push(vol);
    const inf = Buffer.alloc(4);
    inf.writeInt32LE(b.inflowLitersPerTick ?? -1);
    parts.push(inf);
    const n = Buffer.alloc(2);
    n.writeUInt16LE(b.falls.length);
    parts.push(n);
    for (const f of b.falls) parts.push(int16(f.at.x, f.at.y, f.at.z), Buffer.from(f.to, "utf8"), Buffer.from([0]));
    // The pending seeds follow the falls: a uint16 count, then each cell (plan 5, I17).
    const pending = b.pending ?? [];
    const k = Buffer.alloc(2);
    k.writeUInt16LE(pending.length);
    parts.push(k);
    for (const s of pending) parts.push(int16(s.x, s.y, s.z));
    // Format 3: a frozen body ends with a 1 byte, any other with a 0 byte.
    // One with holes in its ice ends with a 2, their count and each cell.
    parts.push(Buffer.from([b.holes ? 2 : b.frozen ? 1 : 0]));
    if (b.holes) {
      const n = Buffer.alloc(2);
      n.writeUInt16LE(b.holes.length);
      parts.push(n, ...b.holes.map((h) => int16(h.x, h.y, h.z)));
    }
  }
  return sha8(Buffer.concat(parts));
}

function worldFp(chunks, water, props = [], plants = [], snow = []) {
  const hash = createHash("sha256").update("symbios.w5\0").update(terrainDigest(chunks, water));
  const count = n => {
    const b = Buffer.alloc(4);
    b.writeUInt32LE(n);
    hash.update(b);
  };
  const text = s => {
    count(Buffer.byteLength(s));
    hash.update(s);
  };
  const number = n => {
    const b = Buffer.alloc(8);
    b.writeBigInt64LE(BigInt(n));
    hash.update(b);
  };
  count(props.length);
  for (const p of props) {
    text(p.id);
    hash.update(Buffer.from([Number(p.cleared ?? false)]));
    number(p.gathersLeft ?? -1);
  }
  count(plants.length);
  for (const p of plants) {
    [p.ownerId, p.species].forEach(text);
    [p.support.x, p.support.y, p.support.z].forEach(number);
    [p.assetId, p.stage, p.condition].forEach(text);
    [p.width, p.depth, p.height, p.rotation].forEach(number);
    count(p.products.length);
    for (const { itemType, fill } of p.products) [itemType, fill].forEach(text);
    // Format 3: each plant ends with one byte, 1 when bare and 0 otherwise.
    hash.update(Buffer.from([p.bare ? 1 : 0]));
  }
  // Format 3: the snow list, ascending by z then x, as a count and then x, z and level of each.
  count(snow.length);
  for (const p of snow) {
    count(p.x);
    count(p.z);
    hash.update(Buffer.from([p.level]));
  }
  return hash.digest("hex").slice(0, 16);
}

// ---- liquid units, straight from the plan 5 formula block (W1, I4) ----
//
// bottom(y) = baseMm + 500 y; only layers with cells count. LevelOf fills the lower layers and
// spreads the rest over the top layer, rounded half up; LitersAt is its inverse, rounded once.
const LAYER_MM = 500;
const BLOCK_LITERS = 125;
const baseMmOf = (volume) => Math.round(1000 * volume.origin.y);
function levelOf(baseMm, counts, liters) {
  const layers = counts.flatMap((n, y) => (n > 0 ? [y] : []));
  let below = 0;
  for (const [k, y] of layers.entries()) {
    const n = counts[y];
    if (liters <= below + BLOCK_LITERS * n || k === layers.length - 1) return baseMm + LAYER_MM * y + Math.floor((8 * (liters - below) + n) / (2 * n));
    below += BLOCK_LITERS * n;
  }
  throw new Error("levelOf: no layer holds a cell");
}
function litersAt(baseMm, counts, levelMm) {
  const top = counts.findLastIndex((n) => n > 0);
  let x = 0;
  counts.forEach((n, y) => {
    if (n === 0) return;
    const d = Math.max(levelMm - (baseMm + LAYER_MM * y), 0);
    x += n * (y === top ? d : Math.min(d, LAYER_MM));
  });
  return Math.floor((x + 2) / 4);
}

// ---- chunk cases ----

function mulberry32(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
function seededRuns(seed, materials) {
  const rnd = mulberry32(seed);
  const runs = [];
  let left = CELLS;
  let prev = -1;
  while (left > 0) {
    let m;
    do m = Math.floor(rnd() * materials);
    while (m === prev);
    const c = Math.min(left, 1 + Math.floor(rnd() * 40));
    runs.push([m, c]);
    left -= c;
    prev = m;
  }
  return runs;
}

const chunkCases = [];
function chunkCase(name, materials, runs, wetSet = []) {
  const values = expand(runs);
  if (values.length !== CELLS) throw new Error(`${name}: ${values.length} cells`);
  const c = { name, materials, runs, wetSet, data: encodeValues(values) };
  const wet = encodeWet(wetSet);
  if (wet !== null) c.wet = wet;
  c.fingerprint = chunkFp(values, wetSet);
  chunkCases.push(c);
}

chunkCase("all-air single run of 4096", 3, [[0, 4096]]);
chunkCase("all-stone single run of 4096", 3, [[2, 4096]]);
chunkCase("run of length 1 first, then 4095", 3, [[0, 1], [1, 4095]]);
chunkCase("last run ends exactly at cell 4095", 3, [[1, 4095], [2, 1]]);
chunkCase("alternating 0/1, 4096 single-cell runs", 2, Array.from({ length: CELLS }, (_, i) => [i % 2, 1]));
chunkCase("highest material 255 alone", 256, [[255, 4096]]);
chunkCase("material 0 then highest material 255 at the end", 256, [[0, 4095], [255, 1]]);
chunkCase("three layers", 3, [[1, 256], [2, 768], [0, 3072]]);
chunkCase("seeded pseudo-random runs", 16, seededRuns(0x5eed1234, 16));
chunkCase("wet cell 0", 3, [[1, 256], [2, 768], [0, 3072]], [0]);
chunkCase("wet cell 7", 3, [[1, 256], [2, 768], [0, 3072]], [7]);
chunkCase("wet cell 8", 3, [[1, 256], [2, 768], [0, 3072]], [8]);
chunkCase("wet cell 4095", 3, [[1, 256], [2, 768], [0, 3072]], [4095]);
chunkCase("wet cells 0, 7, 8 and 4095", 3, [[1, 256], [2, 768], [0, 3072]], [0, 7, 8, 4095]);
chunkCase("fully wet", 3, [[1, 256], [2, 768], [0, 3072]], Array.from({ length: CELLS }, (_, i) => i));
chunkCase("all dry (no wet string)", 3, [[1, 256], [2, 768], [0, 3072]], []);

// ---- painted worlds ----

const island = JSON.parse(readFileSync(join(repo, "worlds/island/manifest.json"), "utf8")).blocks;
const SLUGS = island.materials.map((m) => m.slug);
if (island.materials.filter((m) => m.category === "fluid").map((m) => m.slug).join() !== "water") throw new Error("the island table must have water as its one fluid");
// A second liquid that wets nothing (plan 5, L4). Vectors share the island rules, so a world that
// uses it carries extraMaterials, which the harnesses append to the rules' table.
const SLURRY = {
  slug: "test_slurry", category: "fluid", diggable: false, placeable: false, wettable: false,
  liquid: { minDepthMm: 250, spillHeadMm: 250, lipLitersPerTick: 50, stepTicks: 10, wets: false },
};
const TABLE = [...island.materials, SLURRY];
const M = Object.fromEntries(TABLE.map((m, i) => [m.slug, i]));
const WETTABLE = TABLE.map((m) => m.wettable);
const FLUID = TABLE.map((m) => m.category === "fluid");
const WETS = TABLE.map((m) => m.category === "fluid" && m.liquid.wets);
const STEPS = [[1, 0, 0], [-1, 0, 0], [0, 1, 0], [0, -1, 0], [0, 0, 1], [0, 0, -1]];

const volumeOf = (origin, size) => ({ origin, blockMeters: 0.5, size, chunkSize: 16 });

// A dense volume painted with half-open boxes [x0, x1) × [y0, y1) × [z0, z1).
function painter(size) {
  const { x: X, y: Y, z: Z } = size;
  const m = new Uint16Array(X * Y * Z);
  const wet = new Uint8Array(X * Y * Z);
  const at = (x, y, z) => x + X * (z + Z * y);
  const inside = (x, y, z) => x >= 0 && y >= 0 && z >= 0 && x < X && y < Y && z < Z;
  const p = {
    size, m, wet, at,
    get: (x, y, z) => m[at(x, y, z)],
    box(x0, x1, y0, y1, z0, z1, slug) {
      for (let y = y0; y < y1; y++) for (let z = z0; z < z1; z++) for (let x = x0; x < x1; x++) m[at(x, y, z)] = M[slug];
      return p;
    },
    // Columns with bedrock at 0, stone up to top - 2, `under` at top - 1, `surface` at top and air
    // above.
    ground(x0, x1, z0, z1, top, surface, under = "dirt") {
      p.box(x0, x1, top + 1, Y, z0, z1, "air");
      p.box(x0, x1, 0, 1, z0, z1, "bedrock");
      p.box(x0, x1, 1, top - 1, z0, z1, "stone");
      p.box(x0, x1, top - 1, top, z0, z1, under);
      return p.box(x0, x1, top, top + 1, z0, z1, surface);
    },
    water(x0, x1, y0, y1, z0, z1) {
      return p.box(x0, x1, y0, y1, z0, z1, "water");
    },
    // Contact wetness (plan 5, W8): a wettable cell is wet exactly when a face-neighbour holds a
    // liquid that wets.
    contactWet: (x, y, z) => WETTABLE[p.get(x, y, z)] && STEPS.some(([dx, dy, dz]) => inside(x + dx, y + dy, z + dz) && WETS[p.get(x + dx, y + dy, z + dz)]),
    wetBesideWater() {
      for (let y = 0; y < Y; y++) for (let z = 0; z < Z; z++) for (let x = 0; x < X; x++) if (p.contactWet(x, y, z)) wet[at(x, y, z)] = 1;
      return p;
    },
    // The region of a body: its anchor's material, flooded from the anchor and its pending seeds,
    // with the region's cell count per layer.
    region(b) {
      const material = p.get(b.anchor.x, b.anchor.y, b.anchor.z);
      const counts = new Array(Y).fill(0);
      const seen = new Set();
      const queue = [b.anchor, ...(b.pending ?? [])].filter((c) => p.get(c.x, c.y, c.z) === material);
      for (const c of queue) seen.add(at(c.x, c.y, c.z));
      for (let head = 0; head < queue.length; head++) {
        const c = queue[head];
        counts[c.y]++;
        for (const [dx, dy, dz] of STEPS) {
          const x = c.x + dx, y = c.y + dy, z = c.z + dz;
          if (!inside(x, y, z) || p.get(x, y, z) !== material || seen.has(at(x, y, z))) continue;
          seen.add(at(x, y, z));
          queue.push({ x, y, z });
        }
      }
      return { material, counts, cells: seen };
    },
  };
  return p;
}

function chunkOf(i, revision, values, wetSet = []) {
  const c = { i, revision, fingerprint: chunkFp(values, wetSet), data: encodeValues(values) };
  const wet = encodeWet(wetSet);
  if (wet !== null) c.wet = wet;
  return c;
}

// Every chunk of the painted volume, ascending; an all-air, dry chunk at revision 0 is omitted.
function chunksOf(p, revisions = {}) {
  const { x: X, y: Y, z: Z } = p.size;
  const CX = X / 16, CZ = Z / 16, count = CX * (Y / 16) * CZ;
  const chunks = [];
  const fps = [];
  for (let i = 0; i < count; i++) {
    const cx = i % CX, cz = Math.floor(i / CX) % CZ, cy = Math.floor(i / (CX * CZ));
    const values = new Array(CELLS);
    const wetSet = [];
    for (let c = 0; c < CELLS; c++) {
      const at = p.at(cx * 16 + (c & 15), cy * 16 + (c >> 8), cz * 16 + ((c >> 4) & 15));
      values[c] = p.m[at];
      if (p.wet[at]) wetSet.push(c);
    }
    const revision = revisions[i] ?? 0;
    if (revision === 0 && wetSet.length === 0 && values.every((v) => v === 0)) {
      fps.push("");
      continue;
    }
    const c = chunkOf(i, revision, values, wetSet);
    chunks.push(c);
    fps.push(c.fingerprint);
  }
  return { chunks, fps };
}

// Anchors, pending seeds and volumes are hand-written from the painted boxes; this checks that an
// accepted world keeps every plan 5 rule: anchors and seeds on their body's liquid, seeds
// ascending, regions apart, no orphan liquid, each pool's level derived from its volume, and
// contact wetness.
function checkWorld(p, water, materials, volume, name) {
  const { x: X, y: Y, z: Z } = p.size;
  const owner = new Map();
  for (const b of water) {
    const { x, y, z } = b.anchor;
    if (!FLUID[p.get(x, y, z)]) throw new Error(`${name}: ${b.id} anchor ${x},${y},${z} is not a liquid`);
    const seeds = b.pending ?? [];
    seeds.forEach((s, j) => {
      if (p.get(s.x, s.y, s.z) !== p.get(x, y, z)) throw new Error(`${name}: ${b.id} pending ${j} is not its anchor's liquid`);
      if (j > 0 && p.at(s.x, s.y, s.z) <= p.at(seeds[j - 1].x, seeds[j - 1].y, seeds[j - 1].z)) throw new Error(`${name}: ${b.id} pending ${j} is not ascending`);
    });
    const r = p.region(b);
    for (const c of r.cells) {
      if (owner.has(c)) throw new Error(`${name}: ${b.id} shares cell ${c} with ${owner.get(c)}`);
      owner.set(c, b.id);
    }
    if (b.kind === "pool" && levelOf(baseMmOf(volume), r.counts, b.volumeLiters) !== b.levelMm) {
      throw new Error(`${name}: ${b.id} holds ${b.volumeLiters} L at ${b.levelMm} mm; its region gives ${levelOf(baseMmOf(volume), r.counts, b.volumeLiters)} mm`);
    }
  }
  for (let y = 0; y < Y; y++) for (let z = 0; z < Z; z++) for (let x = 0; x < X; x++) {
    const m = p.get(x, y, z);
    if (m >= materials.length) throw new Error(`${name}: cell ${x},${y},${z} is material ${m}, outside its table`);
    if (FLUID[m] && !owner.has(p.at(x, y, z))) throw new Error(`${name}: liquid ${x},${y},${z} lies in no region`);
    if ((p.wet[p.at(x, y, z)] === 1) !== p.contactWet(x, y, z)) throw new Error(`${name}: cell ${x},${y},${z} breaks contact wetness`);
  }
}

function worldOf(name, p, { volume, worldId = "wld_vectors", eventCursor = 0, revisions = {}, water, extraMaterials = [], props = [], plants = [], snow = [], scatterSeed = 12345 }) {
  const materials = [...SLUGS, ...extraMaterials.map((m) => m.slug)];
  checkWorld(p, water, materials, volume, name);
  const { chunks, fps } = chunksOf(p, revisions);
  const world = { format: 3, worldId, eventCursor, volume, materials, chunks, water, props, plants, ...(snow.length ? { snow } : {}), scatterSeed, fingerprint: worldFp(fps, water, props, plants, snow) };
  return { world, fps };
}

const V16 = volumeOf({ x: -8, y: -8, z: -8 }, { x: 32, y: 16, z: 32 });
const worldCases = [];
function worldCase(name, p, options, omitted) {
  const { world, fps } = worldOf(name, p, options);
  const got = fps.flatMap((f, i) => (f === "" ? [i] : []));
  if (JSON.stringify(got) !== JSON.stringify(omitted)) throw new Error(`${name}: omitted ${got}, want ${omitted}`);
  const c = { name, world, rulesVolume: options.volume, chunkFingerprints: fps, worldFingerprint: world.fingerprint, omitted };
  if (options.extraMaterials) c.extraMaterials = options.extraMaterials;
  worldCases.push(c);
  return world;
}

// W0. Chunk 0 is sea over sand; chunk 1 is empty and omitted; chunks 2 and 3 are land at block 8
// with a pool, one block deep, that pours into the sea through a notch at (5, z 16).
// Blocks y are world -8 + 0.5 y m: the sea (water 4..5) is at -5125 mm, the pool (water 8) at
// -3625 mm.
const w0Painter = () => {
  const p = painter(V16.size);
  p.ground(0, 16, 0, 16, 3, "sand", "sand").water(0, 16, 4, 6, 0, 16);
  p.ground(0, 32, 16, 32, 8, "grass");
  p.ground(4, 8, 17, 21, 7, "pond_bed").ground(5, 6, 16, 17, 7, "pond_bed");
  p.water(4, 8, 8, 9, 17, 21).water(5, 6, 8, 9, 16, 17);
  return p.wetBesideWater();
};
const w0Water = (poolAnchor) => [
  // 17 water blocks 375 mm deep: 17 * 375 / 4 L, whose level is -3625 mm.
  { id: "wb_pool", kind: "pool", anchor: poolAnchor, levelMm: -3625, volumeLiters: 1594, falls: [{ at: { x: 5, y: 8, z: 16 }, to: "wb_sea" }] },
  { id: "wb_sea", kind: "sea", anchor: { x: 0, y: 4, z: 0 }, levelMm: -5125, falls: [] },
];
const w0 = worldCase("4 chunks, one omitted, a sea and a pool with a fall and negative levels", w0Painter(), {
  volume: V16,
  eventCursor: 42,
  revisions: { 2: 7, 3: 1 },
  water: w0Water({ x: 5, y: 8, z: 16 }),
}, [1]);

// W1. Everything in chunk 0; chunks 1..3 are omitted. Blocks y are world -4 + 0.5 y m. A spring
// (water 10, 1375 mm) in row z 8, x 3..6, pours into a U-shaped pool (water 8, level 0 mm, the
// bottom of its one layer, so 0 L) at (3, z 9) and (6, z 9), and into the sea (water 6..8,
// 375 mm; x 7..15, z 0..8) at (6, z 8): two falls share a cell.
const V16UP = volumeOf({ x: -8, y: -4, z: -8 }, { x: 32, y: 16, z: 32 });
const w1 = (() => {
  const p = painter(V16UP.size);
  p.ground(0, 16, 0, 16, 11, "grass");
  p.ground(7, 16, 0, 9, 5, "sand", "sand").water(7, 16, 6, 9, 0, 9);
  p.ground(3, 7, 8, 9, 9, "glade_moss").water(3, 7, 10, 11, 8, 9);
  p.ground(3, 7, 10, 11, 7, "pond_bed").ground(3, 4, 9, 10, 7, "pond_bed").ground(6, 7, 9, 10, 7, "pond_bed");
  p.water(3, 7, 8, 9, 10, 11).water(3, 4, 8, 9, 9, 10).water(6, 7, 8, 9, 9, 10);
  p.wetBesideWater();
  return worldCase("three chunks omitted, all three kinds, level 0, volume 0, inflow, fall ties", p, {
    volume: V16UP,
    eventCursor: 3,
    revisions: { 0: 3 },
    water: [
      { id: "wb_pool", kind: "pool", anchor: { x: 3, y: 8, z: 9 }, levelMm: 0, volumeLiters: 0, falls: [] },
      { id: "wb_sea", kind: "sea", anchor: { x: 7, y: 6, z: 0 }, levelMm: 375, falls: [] },
      {
        id: "wb_spring", kind: "spring", anchor: { x: 3, y: 10, z: 8 }, levelMm: 1375, inflowLitersPerTick: 5,
        falls: [
          { at: { x: 3, y: 10, z: 8 }, to: "wb_pool" },
          { at: { x: 6, y: 10, z: 8 }, to: "wb_pool" },
          { at: { x: 6, y: 10, z: 8 }, to: "wb_sea" },
        ],
      },
    ],
  }, [1, 2, 3]);
})();

// W2. 2 x 2 x 2 chunks, so chunk indices reach cy = 1. Blocks y are world -8 + 0.5 y m. Land at
// block 19; a sea (water 16..17, 875 mm) along x 0..7 and a pool (water 18..19, 1875 mm) at
// x 20..23, z 20..23, both in the upper chunk layer.
const V32 = volumeOf({ x: -8, y: -8, z: -8 }, { x: 32, y: 32, z: 32 });
worldCase("2 x 2 x 2 chunks, water in the upper chunk layer", (() => {
  const p = painter(V32.size);
  p.ground(0, 32, 0, 32, 19, "grass");
  p.ground(0, 8, 0, 32, 15, "sand", "sand").water(0, 8, 16, 18, 0, 32);
  p.ground(20, 24, 20, 24, 17, "pond_bed").water(20, 24, 18, 20, 20, 24);
  return p.wetBesideWater();
})(), {
  volume: V32,
  eventCursor: 9,
  revisions: { 5: 9 },
  water: [
    // 16 columns, one full block and one 375 mm deep: 16 * 875 / 4 L.
    { id: "wb_pool", kind: "pool", anchor: { x: 20, y: 18, z: 20 }, levelMm: 1875, volumeLiters: 3500, falls: [] },
    { id: "wb_sea", kind: "sea", anchor: { x: 0, y: 16, z: 0 }, levelMm: 875, falls: [] },
  ],
}, []);

// W3. 32 chunks in a row; only chunks 18 and 19 (x 288..319) hold blocks. A sea (water 4..5,
// -5125 mm) at x 288..299 and a pool (water 7, -4125 mm) at x 301..304, z 4..7 that pours into
// it through a notch at (300, z 6): the anchors and the fall have x >= 256. The pool holds its
// derived 17 * 375 / 4 L; volumeLiters >= 2^32 lives in fingerprintCases, which no validator
// reads.
const VROW = volumeOf({ x: -128, y: -8, z: -8 }, { x: 512, y: 16, z: 16 });
const w3Painter = () => {
  const p = painter(VROW.size);
  p.ground(288, 320, 0, 16, 8, "grass");
  p.ground(288, 300, 0, 16, 3, "sand", "sand").water(288, 300, 4, 6, 0, 16);
  p.ground(301, 305, 4, 8, 6, "pond_bed").ground(300, 301, 6, 7, 6, "pond_bed");
  p.water(301, 305, 7, 8, 4, 8).water(300, 301, 7, 8, 6, 7);
  return p.wetBesideWater();
};
const w3Water = (poolLiters, seaAnchor) => [
  { id: "wb_pool", kind: "pool", anchor: { x: 301, y: 7, z: 4 }, levelMm: -4125, volumeLiters: poolLiters, falls: [{ at: { x: 300, y: 7, z: 6 }, to: "wb_sea" }] },
  { id: "wb_sea", kind: "sea", anchor: seaAnchor, levelMm: -5125, falls: [] },
];
const VROW_OMITTED = Array.from({ length: 32 }, (_, i) => i).filter((i) => i !== 18 && i !== 19);
const w3 = worldCase("32 chunks in a row, 30 omitted, a fall and anchors at x >= 256", w3Painter(), {
  volume: VROW,
  water: w3Water(1594, { x: 288, y: 4, z: 0 }),
}, VROW_OMITTED);

// W4. 2 x 2 x 2 chunks holding one hooked pool and nothing else, so its region crosses chunk faces
// in the negative directions. From the anchor (20, 2, 20) a column rises through y 15/16 to y 18,
// a row runs -x along z 20 from x 20 to x 10 (through x 16/15), a row runs -z along x 10 from z 20
// to z 10 (through z 16/15), and a column falls at (10, z 10) from y 18 to y 10 (through y 16/15).
// A fill that never steps -x, -z or -y across a chunk face leaves orphan water. 45 blocks: 24 full
// below y 18 and 21 in layer 18, 375 mm deep, so (24 * 500 + 21 * 375) / 4 L, rounded half up.
worldCase("2 x 2 x 2 chunks, a hooked region that crosses chunk faces toward -x, -z and -y", (() => {
  const p = painter(V32.size);
  p.water(20, 21, 2, 19, 20, 21).water(10, 21, 18, 19, 20, 21).water(10, 11, 18, 19, 10, 21).water(10, 11, 10, 19, 10, 11);
  return p;
})(), {
  volume: V32,
  water: [
    { id: "wb_hook", kind: "pool", anchor: { x: 20, y: 2, z: 20 }, levelMm: 1375, volumeLiters: 4969, falls: [] },
  ],
}, [1, 2, 5]);

// W5, W6. The anchor need only be a water cell of its region (plan 5, W7): W0 with the pool
// anchored inside its basin, and W3 with the sea anchored above its region's smallest cell.
worldCase("an anchor that is not its region's smallest cell", w0Painter(), {
  volume: V16,
  eventCursor: 42,
  revisions: { 2: 7, 3: 1 },
  water: w0Water({ x: 6, y: 8, z: 17 }),
}, [1]);
worldCase("an anchor above its region's smallest cell", w3Painter(), {
  volume: VROW,
  water: w3Water(1594, { x: 288, y: 5, z: 0 }),
}, VROW_OMITTED);

// W7. One pool in two basins that grass keeps apart, the second across a chunk face: its pending
// seed joins them into one region (plan 5, W6). 32 water blocks at -3625 mm, so 32 * 375 / 4 L;
// the level counts both basins.
const wPending = worldCase("two components joined by a pending seed", (() => {
  const p = painter(V16.size);
  p.ground(0, 32, 0, 32, 8, "grass");
  p.ground(4, 8, 4, 8, 7, "pond_bed").ground(20, 24, 4, 8, 7, "pond_bed");
  p.water(4, 8, 8, 9, 4, 8).water(20, 24, 8, 9, 4, 8);
  return p.wetBesideWater();
})(), {
  volume: V16,
  water: [
    { id: "wb_pool", kind: "pool", anchor: { x: 4, y: 8, z: 4 }, levelMm: -3625, volumeLiters: 3000, falls: [], pending: [{ x: 20, y: 8, z: 4 }] },
  ],
}, []);

// W8. A water pool and a test_slurry pool face to face in one basin (x 4..7 water, x 8..11
// slurry): two regions, because a region floods its anchor's liquid only (plan 5, L2), and wet
// cells only beside the water, because slurry does not wet. 16 blocks each at -3625 mm.
const wSlurry = worldCase("a water body and a slurry body face to face", (() => {
  const p = painter(V16.size);
  p.ground(0, 32, 0, 32, 8, "grass");
  p.ground(4, 12, 4, 8, 7, "pond_bed");
  p.water(4, 8, 8, 9, 4, 8).box(8, 12, 8, 9, 4, 8, "test_slurry");
  return p.wetBesideWater();
})(), {
  volume: V16,
  extraMaterials: [SLURRY],
  water: [
    { id: "wb_slurry", kind: "pool", anchor: { x: 8, y: 8, z: 4 }, levelMm: -3625, volumeLiters: 1500, falls: [] },
    { id: "wb_water", kind: "pool", anchor: { x: 4, y: 8, z: 4 }, levelMm: -3625, volumeLiters: 1500, falls: [] },
  ],
}, []);

// W9. Contact wetness across x and z chunk faces (plan 5, W8): a pool sunk one block into grass
// at x 12..15, z 12..15, in chunk 0, wets the grass beside it at x 16, in chunk 1, and at z 16, in
// chunk 2. 16 water blocks at -3625 mm, so 16 * 375 / 4 L.
const wWetFaces = worldCase("contact wetness across x and z chunk faces", (() => {
  const p = painter(V16.size);
  p.ground(0, 32, 0, 32, 8, "grass");
  p.ground(12, 16, 12, 16, 7, "pond_bed").water(12, 16, 8, 9, 12, 16);
  return p.wetBesideWater();
})(), {
  volume: V16,
  water: [
    { id: "wb_pool", kind: "pool", anchor: { x: 12, y: 8, z: 12 }, levelMm: -3625, volumeLiters: 1500, falls: [] },
  ],
}, []);

const berry = {
  ownerId: "ent_abc", species: "berry", support: { x: 1, y: 2, z: 3 }, assetId: "flora.berry",
  stage: "young", condition: "healthy", width: 2, depth: 3, height: 4, rotation: 1,
  products: [{ itemType: "food.berry", fill: "partial" }, { itemType: "seed.berry", fill: "empty" }],
};
worldCase("W4 public digest with mixed owners and mutable scenery", w0Painter(), {
  volume: w0.volume, water: w0.water,
  props: [
    { id: "scn_000001", assetId: "tree.oak", x: 2, y: 3, z: 4, rotation: 0, cleared: true },
    { id: "scn_999999", assetId: "flora.berry", x: 4, y: 3, z: 4, rotation: 1, gathersLeft: 0 },
    { id: "scn_1000000", assetId: "flora.berry", x: 6, y: 3, z: 4, rotation: 2, gathersLeft: 257 },
  ],
  plants: [berry, { ...berry, ownerId: "scn_999999", support: { x: 4, y: 2, z: 3 }, products: [] },
    { ...berry, ownerId: "scn_1000000", support: { x: 6, y: 2, z: 3 } }],
}, worldCases[0].omitted);

// Format 3: the same plant bare and in leaf on the W0 terrain. Each plant ends with one byte, 1 when
// bare and 0 otherwise, so the bare flag alone changes the fingerprint.
worldCase("format 3 a bare plant", w0Painter(), {
  volume: w0.volume, water: w0.water, plants: [{ ...berry, bare: true }],
}, worldCases[0].omitted);
worldCase("format 3 the same plant in leaf", w0Painter(), {
  volume: w0.volume, water: w0.water, plants: [berry],
}, worldCases[0].omitted);

// Format 3: four snow patches on the W0 terrain, with its pool frozen. The patch list is ascending
// by z then x. A world with no snow omits the member, and no frozen body writes a 0 byte.
const wSnow = worldCase("format 3 snow cover and a frozen body", w0Painter(), {
  volume: w0.volume,
  water: w0.water.map((b) => (b.id === "wb_pool" ? { ...b, frozen: true } : b)),
  snow: [{ x: 0, z: 0, level: 1 }, { x: 4, z: 0, level: 2 }, { x: 0, z: 4, level: 1 }, { x: 28, z: 28, level: 2 }],
}, worldCases[0].omitted);

// Fingerprints only: the world fingerprint hashes volumeLiters as an int64, so a volume that needs
// its high word is pinned here, on W3's chunks. No validator reads these.
const fingerprintCases = [];
{
  const c = worldCases.find((k) => k.world === w3);
  const water = w3Water(4294967301, { x: 288, y: 4, z: 0 });
  fingerprintCases.push({ name: "volumeLiters >= 2^32, on W3's chunks", chunkFingerprints: c.chunkFingerprints, water, worldFingerprint: worldFp(c.chunkFingerprints, water) });
}

{
  // The snow list and the frozen flag alone change the fingerprint of the same chunks.
  const c = worldCases.find((k) => k.world === wSnow);
  fingerprintCases.push({ name: "snow patches and a frozen body, on W0's chunks", chunkFingerprints: c.chunkFingerprints, water: wSnow.water, snow: wSnow.snow, worldFingerprint: wSnow.fingerprint });
  fingerprintCases.push({ name: "the same chunks and bodies without snow", chunkFingerprints: c.chunkFingerprints, water: wSnow.water, worldFingerprint: worldFp(c.chunkFingerprints, wSnow.water) });
  const holed = wSnow.water.map((b) => (b.frozen ? { ...b, holes: [{ x: 5, y: 3, z: 6 }, { x: 260, y: 3, z: 6 }] } : b));
  fingerprintCases.push({ name: "the same chunks, snow and bodies with two holes in the ice", chunkFingerprints: c.chunkFingerprints, water: holed, snow: wSnow.snow, worldFingerprint: worldFp(c.chunkFingerprints, holed, [], [], wSnow.snow) });
  fingerprintCases.push({ name: "the same chunks, snow and bodies with the pool thawed", chunkFingerprints: c.chunkFingerprints, water: w0.water, snow: wSnow.snow, worldFingerprint: worldFp(c.chunkFingerprints, w0.water, [], [], wSnow.snow) });
}

// ---- level and volume (plan 5, W1) ----
//
// Each case gives a region's cells per layer: LevelOf(baseMm, counts, liters) is levelMm and
// LitersAt(baseMm, counts, levelMm) is litersAtLevel. The plan's pinned rows are literals here;
// the generator's own formulas must reproduce them.
const levelCases = [];
function levelCase(name, baseMm, layers, liters, levelMm, litersAtLevel) {
  const counts = new Array(Math.max(...Object.keys(layers).map(Number)) + 1).fill(0);
  for (const [y, n] of Object.entries(layers)) counts[Number(y)] = n;
  const got = [levelOf(baseMm, counts, liters), litersAt(baseMm, counts, levelMm)];
  if (got[0] !== levelMm || got[1] !== litersAtLevel) throw new Error(`level case ${name}: got ${got}, want ${levelMm},${litersAtLevel}`);
  levelCases.push({ name, baseMm, counts, liters, levelMm, litersAtLevel });
}
const LAKE = { 25: 896, 26: 2608, 27: 3332 };
const DUG_LAKE = { 25: 896, 26: 2609, 27: 3332 };
levelCase("lake at rest", -8000, LAKE, 750375, 5875, 750375);
levelCase("lake at 5375", -8000, LAKE, 356500, 5375, 356500);
levelCase("lake after G2's dig", -8000, DUG_LAKE, 750375, 5875, 750500);
levelCase("lake after G2's dig, at its spill level", -8000, DUG_LAKE, 356594, 5375, 356594);
levelCase("pond, bank dug (G3)", -8000, { 16: 73 }, 6750, 370, 6753);
levelCase("pond, bed dug (G3)", -8000, { 15: 1, 16: 72 }, 6750, 368, 6749);
levelCase("wb_river_13 with a pit (W5)", -8000, { 26: 1, 27: 1, 28: 108 }, 10125, 6366, 10132);
[1400, 1200, 1133, 1100].forEach((level, i) => levelCase(`workWorld pool over ${i + 1} cell(s) (I23)`, 0, { 2: i + 1 }, 100, level, 100));
[1300, 1282, 1267, 1253, 1240].forEach((level, i) => levelCase(`slurryWorld wb_low over ${16 + i} cells (L4)`, 0, { 2: 16 + i }, 1200, level, [1200, 1199, 1202, 1202, 1200][i]));
levelCase("no litres: the lowest layer's bottom", -8000, { 3: 4, 4: 4 }, 0, -6500, 0);
levelCase("a full layer gives its top, not the next layer's bottom", 0, { 2: 4, 5: 4 }, 500, 1500, 500);
levelCase("the rest spreads over the next layer", 0, { 2: 4, 3: 2 }, 600, 1700, 600);
levelCase("overfilled: above the highest layer's top", 0, { 2: 1 }, 200, 1800, 200);
levelCase("a half millimetre rounds up", 0, { 0: 8 }, 1, 1, 2);
levelCase("a level below every layer holds nothing", 0, { 2: 4 }, 0, 1000, 0);
levelCase("negative base, odd count", -8000, { 16: 3 }, 1, 1, 1);

// ---- rejected inputs ----

const A = "AQAAEA=="; // [[1,4096]]
const rejectedRuns = [];
const rr = (name, data, materials, want) => rejectedRuns.push({ name, data, materials, want });
// Alphabet, padding and trailing bits.
const flipLast = (s) => {
  const abc = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  const body = s.replace(/=+$/, "");
  return body.slice(0, -1) + abc[abc.indexOf(body.at(-1)) + 1] + s.slice(body.length);
};
rr("padding missing", "AQAAEA", 3, "base64 length 6 is not a multiple of 4 (padding required)");
rr("padding too short", "AQAAEA=", 3, "base64 length 7 is not a multiple of 4 (padding required)");
rr("padding too long", "AQAAE===", 3, "base64 padding is malformed: 3 '=' characters");
rr("padding in the middle", "AQ==AEA=", 3, "base64 padding is malformed: data after '=' at offset 4");
rr("interior padding, two pad chars in total", "AQA=AAQ=", 3, "base64 padding is malformed: data after '=' at offset 4");
rr("only padding", "====", 3, "base64 padding is malformed: 4 '=' characters");
rr("url-safe minus", "AQAA-A==", 3, "base64 character at offset 4 is outside the standard alphabet");
rr("url-safe underscore", "AQAA_A==", 3, "base64 character at offset 4 is outside the standard alphabet");
rr("non-ascii character", "AQAAéA==", 3, "base64 character at offset 4 is outside the standard alphabet");
rr("space inside", "AQAA EA==", 3, "base64 contains whitespace at offset 4");
rr("trailing newline", A + "\n", 3, "base64 contains whitespace at offset 8");
rr("line break inside", "AQAA\r\nEA==", 3, "base64 contains whitespace at offset 4");
rr("tab", "AQAA\tEA==", 3, "base64 contains whitespace at offset 4");
rr("non-zero trailing bits, two pad chars", flipLast(A), 3, "base64 trailing bits are not zero");
rr("non-zero trailing bits, one pad char", flipLast(pairsToBase64([[0, 1], [1, 4095]])), 3, "base64 trailing bits are not zero");
// Run structure.
rr("empty data", "", 3, "empty run data");
rr("decoded length 2", Buffer.from([1, 0]).toString("base64"), 3, "decoded length 2 is not a non-zero multiple of 4");
rr("decoded length 6", Buffer.from([1, 0, 0, 16, 1, 0]).toString("base64"), 3, "decoded length 6 is not a non-zero multiple of 4");
rr("zero count first", pairsToBase64([[1, 0], [2, 4096]]), 3, "run 0 has a zero count");
rr("zero count last", pairsToBase64([[1, 4096], [2, 0]]), 3, "run 1 has a zero count");
rr("counts sum under (4095)", pairsToBase64([[1, 4095]]), 3, "run counts sum to 4095, want 4096");
rr("counts sum over (4097)", pairsToBase64([[1, 4096], [2, 1]]), 3, "run counts sum to 4097, want 4096");
rr("counts sum far over (uint16 max)", pairsToBase64([[1, 65535]]), 3, "run counts sum to 65535, want 4096");
rr("adjacent same material", pairsToBase64([[1, 100], [1, 3996]]), 3, "run 1 repeats material 1 of the previous run");
rr("adjacent same material, air", pairsToBase64([[1, 1], [0, 100], [0, 3995]]), 3, "run 2 repeats material 0 of the previous run");
rr("material equals table length", pairsToBase64([[3, 4096]]), 3, "run 0: material 3 is outside the table of 3");
rr("material far outside the table", pairsToBase64([[65535, 4096]]), 3, "run 0: material 65535 is outside the table of 3");
rr("material 256 for a 256-entry table", pairsToBase64([[0, 1], [256, 4095]]), 256, "run 1: material 256 is outside the table of 256");

const rejectedWet = [];
const rw = (name, wet, want) => rejectedWet.push({ name, wet, want });
rw("wet value 2", pairsToBase64([[0, 100], [2, 3996]]), "run 1: wet value 2 is not 0 or 1");
rw("wet value 255", pairsToBase64([[255, 4096]]), "run 0: wet value 255 is not 0 or 1");
rw("wet as an empty string", "", "wet is empty; a dry chunk omits wet");
rw("wet that encodes all dry", pairsToBase64([[0, 4096]]), "wet is all dry; a dry chunk omits wet");
rw("wet with bad padding", "AQAAEA", "base64 length 6 is not a multiple of 4 (padding required)");
rw("wet with adjacent same value", pairsToBase64([[0, 100], [0, 3996]]), "run 1 repeats material 0 of the previous run");
rw("wet with a zero count", pairsToBase64([[0, 0], [1, 4096]]), "run 0 has a zero count");
rw("wet counts sum under", pairsToBase64([[1, 4095]]), "run counts sum to 4095, want 4096");

// World-level rejections: each is one mutation of a valid world case, checked by ValidateWorld
// against the island rules with the case's volume. Fingerprints are left as they were: only
// VerifyFingerprints reads them. want is the full message (Go adds "blocks: "). A schemaInvalid
// world breaks the schema on purpose: tests decode it without schema validation.
const clone = (x) => JSON.parse(JSON.stringify(x));
const caseOf = (world) => worldCases.find((c) => c.world === world);
const rejectedWorlds = [];
function rejectWorld(name, want, mutate, source = w0, schemaInvalid = false) {
  const world = clone(source);
  mutate(world);
  const from = caseOf(source);
  const c = { name, want, world, rulesVolume: from.rulesVolume };
  if (from.extraMaterials) c.extraMaterials = from.extraMaterials;
  if (schemaInvalid) c.schemaInvalid = true;
  rejectedWorlds.push(c);
}
function decodedValues(b64) {
  const b = Buffer.from(b64, "base64");
  const out = [];
  for (let i = 0; i < b.length; i += 4) for (let k = 0; k < b.readUInt16LE(i + 2); k++) out.push(b.readUInt16LE(i));
  return out;
}
const cellIn = (x, y, z) => (x & 15) + 16 * ((z & 15) + 16 * (y & 15));
const chunkAt = (w, i) => w.chunks.find((c) => c.i === i);
function paint(w, i, [x, y, z], slug) {
  const c = chunkAt(w, i);
  const values = decodedValues(c.data);
  values[cellIn(x, y, z)] = M[slug];
  c.data = encodeValues(values);
}
function wetten(w, i, [x, y, z], wet = true) {
  const c = chunkAt(w, i);
  const set = (c.wet ? decodedValues(c.wet).flatMap((v, k) => (v ? [k] : [])) : []).filter((k) => k !== cellIn(x, y, z));
  if (wet) set.push(cellIn(x, y, z));
  const encoded = encodeWet(set.sort((a, b) => a - b));
  if (encoded === null) delete c.wet;
  else c.wet = encoded;
}
const dry = (w, i, cell) => wetten(w, i, cell, false);
const body = (w, id) => w.water.find((b) => b.id === id);

// Rules agreement.
// The volume is compared field by field in schema order; numbers print as JavaScript's String(n)
// does, which Go reproduces (see numberTexts).
// Snow patches (format 3): corners multiples of 4, inside the volume, strictly ascending by z then x.
rejectWorld("snow x not a multiple of 4", "snow[0]: x 2 is not a multiple of 4", (w) => { w.snow = [{ x: 2, z: 0, level: 1 }]; });
rejectWorld("snow z not a multiple of 4", "snow[1]: z 6 is not a multiple of 4", (w) => { w.snow = [{ x: 0, z: 0, level: 1 }, { x: 0, z: 6, level: 1 }]; });
rejectWorld("snow patch outside the volume in x", "snow[0]: patch (32, 0) is outside the 32x32 columns of the volume", (w) => { w.snow = [{ x: 32, z: 0, level: 1 }]; });
rejectWorld("snow patch outside the volume in z", "snow[1]: patch (4, 32) is outside the 32x32 columns of the volume", (w) => { w.snow = [{ x: 0, z: 0, level: 2 }, { x: 4, z: 32, level: 1 }]; });
rejectWorld("snow patches out of x order", "snow[1]: patch (0, 0) is not after patch (4, 0) in z then x order", (w) => { w.snow = [{ x: 4, z: 0, level: 1 }, { x: 0, z: 0, level: 1 }]; });
rejectWorld("snow patches out of z order", "snow[1]: patch (4, 0) is not after patch (0, 4) in z then x order", (w) => { w.snow = [{ x: 0, z: 4, level: 1 }, { x: 4, z: 0, level: 1 }]; });
rejectWorld("snow patch listed twice", "snow[1]: patch (0, 0) is not after patch (0, 0) in z then x order", (w) => { w.snow = [{ x: 0, z: 0, level: 1 }, { x: 0, z: 0, level: 2 }]; });
rejectWorld("volume origin differs from the rules", "volume origin (0,-8,-8) does not match the rules' origin (-8,-8,-8)", (w) => { w.volume.origin.x = 0; });
rejectWorld("volume origin differs by 1e-7 m", "volume origin (1e-7,-8,-8) does not match the rules' origin (-8,-8,-8)", (w) => { w.volume.origin.x = 1e-7; });
rejectWorld("volume blockMeters differs from the rules", "volume blockMeters 0.30000000000000004 does not match the rules' blockMeters 0.5", (w) => { w.volume.blockMeters = 0.1 + 0.2; });
rejectWorld("volume size differs from the rules", "volume size 32x32x32 does not match the rules' size 32x16x32", (w) => { w.volume.size.y = 32; });
rejectWorld("volume chunkSize differs from the rules (schema-invalid)", "volume chunkSize 32 does not match the rules' chunkSize 16", (w) => { w.volume.chunkSize = 32; }, w0, true);
rejectWorld("materials differ in a slug", "materials[13] is \"granite\", the rules say \"stone\"", (w) => { w.materials[13] = "granite"; });
rejectWorld("materials differ in length", `materials has ${SLUGS.length - 1} entries, the rules have ${SLUGS.length}`, (w) => { w.materials.pop(); });
rejectWorld("materials differ in order", "materials[1] is \"water\", the rules say \"bedrock\"", (w) => { [w.materials[1], w.materials[2]] = [w.materials[2], w.materials[1]]; });
// Chunk list.
rejectWorld("chunks out of order", "chunk 2: index is not ascending (follows chunk 3)", (w) => { w.chunks.reverse(); });
rejectWorld("duplicate chunk index", "chunk 0: duplicate index", (w) => { w.chunks[1].i = 0; });
rejectWorld("chunk index outside the volume", "chunk 4: index is outside the chunk range [0, 4)", (w) => { w.chunks[2].i = 4; });
rejectWorld("chunk index far outside the volume", "chunk 5119: index is outside the chunk range [0, 4)", (w) => { w.chunks[2].i = 5119; });
rejectWorld("chunk with non-canonical data", "chunk 2: data: run 1 repeats material 1 of the previous run", (w) => { w.chunks[1].data = pairsToBase64([[1, 100], [1, 3996]]); });
rejectWorld("chunk with bad base64", "chunk 0: data: base64 character at offset 4 is outside the standard alphabet", (w) => { w.chunks[0].data = "AQAA-A=="; });
rejectWorld("chunk with a material outside the table", `chunk 3: data: run 0: material ${SLUGS.length} is outside the table of ${SLUGS.length}`, (w) => { w.chunks[2].data = pairsToBase64([[SLUGS.length, 4096]]); });
rejectWorld("chunk with wet value 2", "chunk 0: wet: run 1: wet value 2 is not 0 or 1", (w) => { w.chunks[0].wet = pairsToBase64([[0, 100], [2, 3996]]); });
rejectWorld("chunk with wet as an empty string", "chunk 0: wet: wet is empty; a dry chunk omits wet", (w) => { w.chunks[0].wet = ""; });
rejectWorld("chunk with wet that encodes all dry", "chunk 0: wet: wet is all dry; a dry chunk omits wet", (w) => { w.chunks[0].wet = pairsToBase64([[0, 4096]]); });
// Wet bits only on wettable materials.
rejectWorld("chunk with a wet air cell", "chunk 0: wet cell (0,10,0) is \"air\", which is not wettable", (w) => { wetten(w, 0, [0, 10, 0]); });
rejectWorld("chunk with a wet water cell", "chunk 0: wet cell (0,4,0) is \"water\", which is not wettable", (w) => { wetten(w, 0, [0, 4, 0]); });
rejectWorld("chunk with a wet stone cell", "chunk 3: wet cell (24,2,24) is \"stone\", which is not wettable", (w) => { wetten(w, 3, [24, 2, 24]); });
// The body list.
rejectWorld("duplicate body id", "water body \"wb_sea\": duplicate id", (w) => { w.water[0].id = "wb_sea"; });
rejectWorld("bodies unsorted", "water body \"wb_pool\" is out of order after \"wb_sea\": bodies are ascending by id bytes", (w) => { w.water.reverse(); });
rejectWorld("bodies unsorted by bytes, not length", "water body \"wb_sea\" is out of order after \"wb_zz\": bodies are ascending by id bytes", (w) => { w.water[0].id = "wb_zz"; });
rejectWorld("a second sea", "water body \"wb_spring\": a second sea after \"wb_sea\"; at most one body is a sea", (w) => { body(w, "wb_spring").kind = "sea"; }, w1);
// Kind fields.
rejectWorld("a sea with volumeLiters", "water body \"wb_sea\": kind sea forbids volumeLiters", (w) => { body(w, "wb_sea").volumeLiters = 1000; });
rejectWorld("a sea with inflow", "water body \"wb_sea\": kind sea forbids inflowLitersPerTick", (w) => { body(w, "wb_sea").inflowLitersPerTick = 5; });
rejectWorld("a spring with volumeLiters", "water body \"wb_spring\": kind spring forbids volumeLiters", (w) => { body(w, "wb_spring").volumeLiters = 1000; }, w1);
rejectWorld("a spring without inflow", "water body \"wb_spring\": kind spring requires inflowLitersPerTick", (w) => { delete body(w, "wb_spring").inflowLitersPerTick; }, w1);
rejectWorld("a pool without volumeLiters", "water body \"wb_pool\": kind pool requires volumeLiters", (w) => { delete body(w, "wb_pool").volumeLiters; });
rejectWorld("a pool with inflow", "water body \"wb_pool\": kind pool forbids inflowLitersPerTick", (w) => { body(w, "wb_pool").inflowLitersPerTick = 5; });
// Anchors.
rejectWorld("anchor outside the volume", "water body \"wb_pool\": anchor (32,8,16) is outside the volume", (w) => { body(w, "wb_pool").anchor.x = 32; });
rejectWorld("anchor on ground", "water body \"wb_pool\": anchor (5,7,16) is not a water cell", (w) => { body(w, "wb_pool").anchor.y = 7; });
rejectWorld("anchor in an omitted chunk", "water body \"wb_sea\": anchor (20,4,0) is not a water cell", (w) => { body(w, "wb_sea").anchor.x = 20; });
// Pending seeds (plan 5, W6, I17): inside the volume, on the anchor's liquid, ascending and unique.
const pendingOf = (w, id, cells) => { body(w, id).pending = cells; };
rejectWorld("pending outside the volume", "water body \"wb_pool\": pending (32,8,16) is outside the volume", (w) => pendingOf(w, "wb_pool", [{ x: 32, y: 8, z: 16 }]));
rejectWorld("pending on ground", "water body \"wb_pool\": pending (5,7,16) is not a water cell", (w) => pendingOf(w, "wb_pool", [{ x: 5, y: 7, z: 16 }]));
rejectWorld("pending on another liquid", "water body \"wb_water\": pending (8,8,4) is \"test_slurry\", not its anchor's \"water\"", (w) => pendingOf(w, "wb_water", [{ x: 8, y: 8, z: 4 }]), wSlurry);
rejectWorld("pending not ascending", "water body \"wb_pool\": pending 1 is not ascending by cell index", (w) => pendingOf(w, "wb_pool", [{ x: 20, y: 8, z: 4 }, { x: 5, y: 8, z: 4 }]), wPending);
rejectWorld("duplicate pending", "water body \"wb_pool\": pending 1 duplicates pending 0", (w) => pendingOf(w, "wb_pool", [{ x: 20, y: 8, z: 4 }, { x: 20, y: 8, z: 4 }]), wPending);
// Regions: each floods its anchor's liquid from the anchor and every pending seed (plan 5, W7, L2).
rejectWorld("anchor in another body's region", "water body \"wb_pool\": its region holds the anchor of water body \"wb_sea\"; bodies that touch are one body", (w) => { body(w, "wb_sea").anchor = { x: 6, y: 8, z: 17 }; });
rejectWorld("two bodies whose water touches", "water body \"wb_pool\": its region holds the anchor of water body \"wb_sea\"; bodies that touch are one body", (w) => { paint(w, 0, [7, 8, 9], "water"); }, w1);
rejectWorld("pending in another body's region", "water body \"wb_pool\": its region holds pending (6,8,17) of water body \"wb_sea\"; bodies that touch are one body", (w) => pendingOf(w, "wb_sea", [{ x: 6, y: 8, z: 17 }]));
rejectWorld("a component without a pending seed", "chunk 1: water cell (20,8,4) lies in no water body's region", (w) => { delete body(w, "wb_pool").pending; }, wPending);
rejectWorld("water outside every region", "chunk 3: water cell (24,2,24) lies in no water body's region", (w) => { paint(w, 3, [24, 2, 24], "water"); });
rejectWorld("water of a removed body", "chunk 2: water cell (5,8,16) lies in no water body's region", (w) => { w.water.shift(); });
rejectWorld("slurry outside every region", "chunk 3: water cell (24,9,24) lies in no water body's region", (w) => { paint(w, 3, [24, 9, 24], "test_slurry"); }, wSlurry);
// Levels: a pool's levelMm is LevelOf its volume over its region's layers (plan 5, W1).
const levelWant = (id, level, liters, gives) => `water body "${id}": levelMm ${level} does not match volumeLiters ${liters} over its region, which give ${gives}`;
const regionCounts = (p, b) => p.region(b).counts;
{
  const counts = regionCounts(w0Painter(), w0.water[0]);
  rejectWorld("pool level off its volume", levelWant("wb_pool", -3600, 1594, levelOf(-8000, counts, 1594)), (w) => { body(w, "wb_pool").levelMm = -3600; });
  rejectWorld("pool volume off its level", levelWant("wb_pool", -3625, 1700, levelOf(-8000, counts, 1700)), (w) => { body(w, "wb_pool").volumeLiters = 1700; });
}
// Falls.
rejectWorld("fall to its own body", "water body \"wb_pool\": fall 0 targets its own body", (w) => { body(w, "wb_pool").falls[0].to = "wb_pool"; });
rejectWorld("fall to an unknown body", "water body \"wb_pool\": fall 0 targets unknown body \"wb_nowhere\"", (w) => { w.water[0].falls[0].to = "wb_nowhere"; });
rejectWorld("fall to a body of another liquid", "water body \"wb_water\": fall 0 targets \"wb_slurry\", a body of another liquid", (w) => { body(w, "wb_water").falls = [{ at: { x: 7, y: 8, z: 4 }, to: "wb_slurry" }]; }, wSlurry);
rejectWorld("fall to a body at the same level", "water body \"wb_pool\": fall 0 targets \"wb_sea\" at -3625 mm, not below this body's -3625 mm", (w) => { body(w, "wb_sea").levelMm = -3625; });
rejectWorld("fall to a higher body", "water body \"wb_pool\": fall 0 targets \"wb_sea\" at -3000 mm, not below this body's -3625 mm", (w) => { body(w, "wb_sea").levelMm = -3000; });
rejectWorld("fall at x beyond the volume", "water body \"wb_pool\": fall 0 at (32,8,16) is outside the volume", (w) => { w.water[0].falls[0].at.x = 32; });
rejectWorld("fall at y beyond the volume", "water body \"wb_pool\": fall 0 at (5,16,16) is outside the volume", (w) => { w.water[0].falls[0].at.y = 16; });
rejectWorld("fall at z beyond the volume", "water body \"wb_pool\": fall 0 at (5,8,32) is outside the volume", (w) => { w.water[0].falls[0].at.z = 32; });
rejectWorld("fall at an air cell", "water body \"wb_pool\": fall 0 at (5,9,16) is not a cell of this body's region", (w) => { w.water[0].falls[0].at.y = 9; });
rejectWorld("fall at a cell of the target's region", "water body \"wb_pool\": fall 0 at (5,5,15) is not a cell of this body's region", (w) => { w.water[0].falls[0].at = { x: 5, y: 5, z: 15 }; });
// Fall order: the spring's falls are [(3,10,8)->pool, (6,10,8)->pool, (6,10,8)->sea].
const notCanonical = "water body \"wb_spring\": fall 1 is not in canonical order (by cell of at, then by to)";
rejectWorld("falls reversed", notCanonical, (w) => { w.water[2].falls.reverse(); }, w1);
rejectWorld("falls descending by cell with equal target", notCanonical, (w) => { const f = w.water[2].falls; [f[0], f[1]] = [f[1], f[0]]; }, w1);
rejectWorld("falls equal cell, descending target", "water body \"wb_spring\": fall 2 is not in canonical order (by cell of at, then by to)", (w) => { const f = w.water[2].falls; [f[1], f[2]] = [f[2], f[1]]; }, w1);
rejectWorld("duplicate fall", "water body \"wb_spring\": fall 1 duplicates fall 0", (w) => { w.water[2].falls[1] = clone(w.water[2].falls[0]); }, w1);
// Contact wetness (plan 5, W8, L1): a wettable cell is wet exactly when a face-neighbour holds a
// liquid that wets; the first offending chunk, then cell, ascending, is reported. W0's chunk 0 has
// sand at y 1..3 under the sea's y 4.
rejectWorld("a wet cell with no water face-neighbour", "chunk 0: wet cell (0,2,0) has no water face-neighbour", (w) => { wetten(w, 0, [0, 2, 0]); });
rejectWorld("a dry wettable cell beside water", "chunk 0: wettable cell (0,3,0) touches a wetting liquid and is not wet", (w) => { dry(w, 0, [0, 3, 0]); });
rejectWorld("the first offending cell wins", "chunk 0: wet cell (0,2,0) has no water face-neighbour", (w) => { dry(w, 0, [1, 3, 0]); wetten(w, 0, [0, 2, 0]); });
rejectWorld("the first offending chunk wins", "chunk 0: wettable cell (0,3,0) touches a wetting liquid and is not wet", (w) => { wetten(w, 3, [24, 8, 24]); dry(w, 0, [0, 3, 0]); });
rejectWorld("dry sand under the sea, across a chunk face", "chunk 0: wettable cell (0,15,0) touches a wetting liquid and is not wet", (w) => { dry(w, 0, [0, 15, 0]); }, worldCases[2].world);
rejectWorld("dry grass beside water, across an x chunk face", "chunk 1: wettable cell (16,8,12) touches a wetting liquid and is not wet", (w) => { dry(w, 1, [16, 8, 12]); }, wWetFaces);
rejectWorld("dry grass beside water, across a z chunk face", "chunk 2: wettable cell (12,8,16) touches a wetting liquid and is not wet", (w) => { dry(w, 2, [12, 8, 16]); }, wWetFaces);
rejectWorld("a wet cell beside slurry only", "chunk 0: wet cell (8,7,4) has no water face-neighbour", (w) => { wetten(w, 0, [8, 7, 4]); }, wSlurry);

// VerifyFingerprints guards the volume before it sizes anything. Some of these volumes are
// schema-invalid on purpose: tests decode them without schema validation.
const rejectedFingerprints = [];
function rejectFingerprints(name, want, mutate, source = w0) {
  const world = clone(source);
  mutate(world);
  rejectedFingerprints.push({ name, want, world });
}
rejectFingerprints("size not a multiple of chunkSize", "volume size 40x16x32 is not a positive multiple of chunkSize 16", (w) => { w.volume.size.x = 40; });
rejectFingerprints("size zero (schema-invalid)", "volume size 32x0x32 is not a positive multiple of chunkSize 16", (w) => { w.volume.size.y = 0; });
rejectFingerprints("chunkSize 48 (schema-invalid)", "volume chunkSize is 48, the codec fixes it at 16", (w) => { w.volume.chunkSize = 48; });
rejectFingerprints("chunkSize 0 (schema-invalid)", "volume chunkSize is 0, the codec fixes it at 16", (w) => { w.volume.chunkSize = 0; });
// A fingerprint that does not match is named with both values.
rejectFingerprints("chunk fingerprint tampered", `chunk 2: fingerprint is "0000000000000000", recomputed "${w0.chunks[1].fingerprint}"`, (w) => { w.chunks[1].fingerprint = "0000000000000000"; });
rejectFingerprints("world fingerprint tampered", `world fingerprint is "0000000000000000", recomputed "${w0.fingerprint}"`, (w) => { w.fingerprint = "0000000000000000"; });

// ---- tiny fixture ----
//
// A coherent small world on the island's table. Blocks y are world -4 + 0.5 y m, so the sea's
// 375 mm surface sits inside block 8. Land at block 13 (grass); a sea (water 6..8) along x 0..7;
// a pool basin (water 10, 1375 mm) at x 9..12, z 12..15 with a notch at (8, z 13) that pours
// into the sea; a spring basin (water 12, 2375 mm) at x 13..16, z 12..15 that pours into the
// pool along x 13. An oak stands on the land.
const TINY = volumeOf({ x: -8, y: -4, z: -8 }, { x: 32, y: 16, z: 32 });
const tinyWorld = (() => {
  const p = painter(TINY.size);
  p.ground(0, 32, 0, 32, 13, "grass");
  p.ground(0, 8, 0, 32, 5, "sand", "sand").water(0, 8, 6, 9, 0, 32);
  p.ground(9, 13, 12, 16, 9, "pond_bed").ground(8, 9, 13, 14, 9, "pond_bed");
  p.water(9, 13, 10, 11, 12, 16).water(8, 9, 10, 11, 13, 14);
  p.ground(13, 17, 12, 16, 11, "glade_moss").water(13, 17, 12, 13, 12, 16);
  p.wetBesideWater();
  return worldOf("tiny", p, {
    volume: TINY,
    worldId: "wld_tiny",
    water: [
      // 17 water blocks 375 mm deep: 17 * 375 / 4 L.
      { id: "wb_pool", kind: "pool", anchor: { x: 9, y: 10, z: 12 }, levelMm: 1375, volumeLiters: 1594, falls: [{ at: { x: 8, y: 10, z: 13 }, to: "wb_sea" }] },
      { id: "wb_sea", kind: "sea", anchor: { x: 0, y: 6, z: 0 }, levelMm: 375, falls: [] },
      {
        id: "wb_spring", kind: "spring", anchor: { x: 13, y: 12, z: 12 }, levelMm: 2375, inflowLitersPerTick: 40,
        falls: [12, 13, 14, 15].map((z) => ({ at: { x: 13, y: 12, z }, to: "wb_pool" })),
      },
    ],
    // On block (24, 13, 24): x -8 + 0.5 * 24, top face -4 + 0.5 * 14.
    props: [{ id: "scn_000001", assetId: "tree.oak", x: 4, y: 3, z: 4, rotation: 1 }],
  });
})();
const tiny = tinyWorld.world;
emit(tinyPath, JSON.stringify(tiny, null, 2) + "\n");

// The invalid fixtures: the tiny world with one schema violation each.
const invalid = [
  ["bad-fingerprint.json", "a chunk fingerprint must be 16 lowercase hex characters", "/chunks/0/fingerprint", (w) => { w.chunks[0].fingerprint = "ABCDEF0123456789"; }],
  ["chunk-index-out-of-range.json", "a chunk index above 1048575 is out of range", "/chunks/0/i", (w) => { w.chunks[0].i = 1048576; }],
  ["unknown-field.json", "unknown members are rejected", "", (w) => { w.extra = 1; }],
];
for (const [file, description, expectPath, mutate] of invalid) {
  const data = clone(tiny);
  mutate(data);
  emit(join(invalidDir, file), JSON.stringify({ description, expectPath, data }, null, 2) + "\n");
}

// Messages print numbers as JavaScript's String(n) does. Go reproduces it; these pin every branch:
// integers, fixed point, small and large exponents, shortest round-trip digits, the extremes.
const numberTexts = [
  0, 0.5, -8, 0.0625, 4, -10000, 10000, 0.1, 0.30000000000000004, -7.9999999, 123456789, 123456789.125,
  1e-6, 1.5e-6, 1e-7, -1e-7, 1.5e-7, 0.000123, 2 ** 53, 2 ** 53 + 2, 1e20, 123456789012345680000,
  1e21, -1e21, 1.2345e21, 9.999999999999999e20, 1e300, -1.5e300, 5e-324, 2.2250738585072014e-308,
  1.7976931348623157e308,
].map((value) => ({ value, text: String(value) }));

const vectors = {
  note: "Generated by make-block-vectors.mjs from the ADR 0012 byte layouts using node:crypto only. Do not edit.",
  numberTexts,
  airFingerprint: airFp,
  chunkCases,
  worldCases,
  fingerprintCases,
  levelCases,
  tiny: {
    rulesVolume: TINY,
    chunkFingerprints: tiny.chunks.map((c) => c.fingerprint),
    worldFingerprint: tiny.fingerprint,
  },
  rejectedRuns,
  rejectedWet,
  rejectedWorlds,
  rejectedFingerprints,
};
emit(join(here, "block-vectors.json"), JSON.stringify(vectors, null, 1) + "\n");
if (check) {
  if (drifted.length) {
    for (const p of drifted) console.error(`drift: ${p.slice(repo.length + 1)}`);
    console.error("block vectors drift from make-block-vectors.mjs; run: node tests/contracts/testdata/make-block-vectors.mjs");
    process.exit(1);
  }
  console.log("block vectors: generated files match make-block-vectors.mjs");
  process.exit(0);
}
console.log(`wrote ${chunkCases.length} chunk cases, ${worldCases.length} world cases, ${fingerprintCases.length} fingerprint cases, ${levelCases.length} level cases, ${rejectedRuns.length + rejectedWet.length + rejectedWorlds.length + rejectedFingerprints.length} rejected inputs, tiny ${tiny.fingerprint}`);
