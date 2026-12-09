// Generates block-vectors.json, the shared Go/TypeScript test vectors for the
// block codec, fingerprints and world validation (ADR 0012). It also writes the
// tiny BlockWorld fixture and the three invalid BlockWorld fixtures derived
// from it.
//
// Everything here follows the byte layouts in ADR 0012 using node:crypto only.
// It never imports the codec under test. Worlds are painted from boxes, and
// their anchors are written by hand from those boxes. It is deterministic: no
// Math.random, a fixed seed for the pseudo-random case.
//
// Every world uses the island's material table (worlds/island/manifest.json);
// tests build their rules as the island rules with the world's volume.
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
function worldFp(chunkFps, bodies) {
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
  }
  return hex(sha8(Buffer.concat(parts)));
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
const M = Object.fromEntries(SLUGS.map((s, i) => [s, i]));
const WETTABLE = island.materials.map((m) => m.wettable);
const FLUID = island.materials.map((m) => m.category === "fluid");
if (FLUID.filter(Boolean).length !== 1 || !FLUID[M.water]) throw new Error("the island table must have water as its one fluid");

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
    // The starting-world wet rule: every wettable cell 6-adjacent to water is wet.
    wetBesideWater() {
      for (let y = 0; y < Y; y++) for (let z = 0; z < Z; z++) for (let x = 0; x < X; x++) {
        if (!WETTABLE[p.get(x, y, z)]) continue;
        const near = [[1, 0, 0], [-1, 0, 0], [0, 1, 0], [0, -1, 0], [0, 0, 1], [0, 0, -1]]
          .some(([dx, dy, dz]) => inside(x + dx, y + dy, z + dz) && FLUID[p.get(x + dx, y + dy, z + dz)]);
        if (near) wet[at(x, y, z)] = 1;
      }
      return p;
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

// Anchors are hand-written from the painted boxes; this only checks that each one is water.
function checkAnchors(p, water, name) {
  for (const b of water) {
    const { x, y, z } = b.anchor;
    if (!FLUID[p.get(x, y, z)]) throw new Error(`${name}: ${b.id} anchor ${x},${y},${z} is not water`);
  }
}

function worldOf(name, p, { volume, worldId = "wld_vectors", eventCursor = 0, revisions = {}, water, props = [], scatterSeed = 12345 }) {
  checkAnchors(p, water, name);
  const { chunks, fps } = chunksOf(p, revisions);
  const world = { format: 1, worldId, eventCursor, volume, materials: SLUGS, chunks, water, props, scatterSeed, fingerprint: worldFp(fps, water) };
  return { world, fps };
}

const V16 = volumeOf({ x: -8, y: -8, z: -8 }, { x: 32, y: 16, z: 32 });
const worldCases = [];
function worldCase(name, p, options, omitted) {
  const { world, fps } = worldOf(name, p, options);
  const got = fps.flatMap((f, i) => (f === "" ? [i] : []));
  if (JSON.stringify(got) !== JSON.stringify(omitted)) throw new Error(`${name}: omitted ${got}, want ${omitted}`);
  worldCases.push({ name, world, rulesVolume: options.volume, chunkFingerprints: fps, worldFingerprint: world.fingerprint, omitted });
  return world;
}

// W0. Chunk 0 is sea over sand; chunk 1 is empty and omitted; chunks 2 and 3 are land at block 8
// with a pool, one block deep, that pours into the sea through a notch at (5, z 16).
// Blocks y are world -8 + 0.5 y m: the sea (water 4..5) is at -5125 mm, the pool (water 8) at
// -3625 mm.
const w0 = (() => {
  const p = painter(V16.size);
  p.ground(0, 16, 0, 16, 3, "sand", "sand").water(0, 16, 4, 6, 0, 16);
  p.ground(0, 32, 16, 32, 8, "grass");
  p.ground(4, 8, 17, 21, 7, "pond_bed").ground(5, 6, 16, 17, 7, "pond_bed");
  p.water(4, 8, 8, 9, 17, 21).water(5, 6, 8, 9, 16, 17);
  p.wetBesideWater();
  return worldCase("4 chunks, one omitted, a sea and a pool with a fall and negative levels", p, {
    volume: V16,
    eventCursor: 42,
    revisions: { 2: 7, 3: 1 },
    water: [
      // 17 water blocks 375 mm deep: 17 * 375 / 4 L.
      { id: "wb_pool", kind: "pool", anchor: { x: 5, y: 8, z: 16 }, levelMm: -3625, volumeLiters: 1594, falls: [{ at: { x: 5, y: 8, z: 16 }, to: "wb_sea" }] },
      { id: "wb_sea", kind: "sea", anchor: { x: 0, y: 4, z: 0 }, levelMm: -5125, falls: [] },
    ],
  }, [1]);
})();

// W1. Everything in chunk 0; chunks 1..3 are omitted. Blocks y are world -4 + 0.5 y m. A spring
// (water 10, 1375 mm) in row z 8, x 3..6, pours into a U-shaped pool (water 7, level 0 mm) at
// (3, z 9) and (6, z 9), and into the sea (water 6..8, 375 mm; x 7..15, z 0..8) at (6, z 8): two
// falls share a cell.
const V16UP = volumeOf({ x: -8, y: -4, z: -8 }, { x: 32, y: 16, z: 32 });
const w1 = (() => {
  const p = painter(V16UP.size);
  p.ground(0, 16, 0, 16, 11, "grass");
  p.ground(7, 16, 0, 9, 5, "sand", "sand").water(7, 16, 6, 9, 0, 9);
  p.ground(3, 7, 8, 9, 9, "glade_moss").water(3, 7, 10, 11, 8, 9);
  p.ground(3, 7, 10, 11, 6, "pond_bed").ground(3, 4, 9, 10, 6, "pond_bed").ground(6, 7, 9, 10, 6, "pond_bed");
  p.water(3, 7, 7, 8, 10, 11).water(3, 4, 7, 8, 9, 10).water(6, 7, 7, 8, 9, 10);
  p.wetBesideWater();
  return worldCase("three chunks omitted, all three kinds, level 0, volume 0, inflow, fall ties", p, {
    volume: V16UP,
    eventCursor: 3,
    revisions: { 0: 3 },
    water: [
      { id: "wb_pool", kind: "pool", anchor: { x: 3, y: 7, z: 9 }, levelMm: 0, volumeLiters: 0, falls: [] },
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
// it through a notch at (300, z 6): the anchors and the fall have x >= 256, and the pool's
// volume needs the high word of its int64.
const VROW = volumeOf({ x: -128, y: -8, z: -8 }, { x: 512, y: 16, z: 16 });
worldCase("32 chunks in a row, 30 omitted, a fall and anchors at x >= 256, volumeLiters >= 2^32", (() => {
  const p = painter(VROW.size);
  p.ground(288, 320, 0, 16, 8, "grass");
  p.ground(288, 300, 0, 16, 3, "sand", "sand").water(288, 300, 4, 6, 0, 16);
  p.ground(301, 305, 4, 8, 6, "pond_bed").ground(300, 301, 6, 7, 6, "pond_bed");
  p.water(301, 305, 7, 8, 4, 8).water(300, 301, 7, 8, 6, 7);
  return p.wetBesideWater();
})(), {
  volume: VROW,
  water: [
    { id: "wb_pool", kind: "pool", anchor: { x: 301, y: 7, z: 4 }, levelMm: -4125, volumeLiters: 4294967301, falls: [{ at: { x: 300, y: 7, z: 6 }, to: "wb_sea" }] },
    { id: "wb_sea", kind: "sea", anchor: { x: 288, y: 4, z: 0 }, levelMm: -5125, falls: [] },
  ],
}, Array.from({ length: 32 }, (_, i) => i).filter((i) => i !== 18 && i !== 19));

// W4. 2 x 2 x 2 chunks holding one hooked pool and nothing else, so its region crosses chunk faces
// in the negative directions. From the anchor (20, 2, 20) a column rises through y 15/16 to y 18,
// a row runs -x along z 20 from x 20 to x 10 (through x 16/15), a row runs -z along x 10 from z 20
// to z 10 (through z 16/15), and a column falls at (10, z 10) from y 18 to y 10 (through y 16/15).
// A fill that never steps -x, -z or -y across a chunk face leaves orphan water. 45 blocks.
worldCase("2 x 2 x 2 chunks, a hooked region that crosses chunk faces toward -x, -z and -y", (() => {
  const p = painter(V32.size);
  p.water(20, 21, 2, 19, 20, 21).water(10, 21, 18, 19, 20, 21).water(10, 11, 18, 19, 10, 21).water(10, 11, 10, 19, 10, 11);
  return p;
})(), {
  volume: V32,
  water: [
    { id: "wb_hook", kind: "pool", anchor: { x: 20, y: 2, z: 20 }, levelMm: 1375, volumeLiters: 5625, falls: [] },
  ],
}, [1, 2, 5]);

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
  const c = { name, want, world, rulesVolume: caseOf(source).rulesVolume };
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
function wetten(w, i, [x, y, z]) {
  const c = chunkAt(w, i);
  const set = c.wet ? decodedValues(c.wet).flatMap((v, k) => (v ? [k] : [])) : [];
  set.push(cellIn(x, y, z));
  c.wet = encodeWet(set.sort((a, b) => a - b));
}
const body = (w, id) => w.water.find((b) => b.id === id);

// Rules agreement.
// The volume is compared field by field in schema order; numbers print as JavaScript's String(n)
// does, which Go reproduces (see numberTexts).
rejectWorld("volume origin differs from the rules", "volume origin (0,-8,-8) does not match the rules' origin (-8,-8,-8)", (w) => { w.volume.origin.x = 0; });
rejectWorld("volume origin differs by 1e-7 m", "volume origin (1e-7,-8,-8) does not match the rules' origin (-8,-8,-8)", (w) => { w.volume.origin.x = 1e-7; });
rejectWorld("volume blockMeters differs from the rules", "volume blockMeters 0.30000000000000004 does not match the rules' blockMeters 0.5", (w) => { w.volume.blockMeters = 0.1 + 0.2; });
rejectWorld("volume size differs from the rules", "volume size 32x32x32 does not match the rules' size 32x16x32", (w) => { w.volume.size.y = 32; });
rejectWorld("volume chunkSize differs from the rules (schema-invalid)", "volume chunkSize 32 does not match the rules' chunkSize 16", (w) => { w.volume.chunkSize = 32; }, w0, true);
rejectWorld("materials differ in a slug", "materials[13] is \"granite\", the rules say \"stone\"", (w) => { w.materials[13] = "granite"; });
rejectWorld("materials differ in length", "materials has 25 entries, the rules have 26", (w) => { w.materials.pop(); });
rejectWorld("materials differ in order", "materials[1] is \"water\", the rules say \"bedrock\"", (w) => { [w.materials[1], w.materials[2]] = [w.materials[2], w.materials[1]]; });
// Chunk list.
rejectWorld("chunks out of order", "chunk 2: index is not ascending (follows chunk 3)", (w) => { w.chunks.reverse(); });
rejectWorld("duplicate chunk index", "chunk 0: duplicate index", (w) => { w.chunks[1].i = 0; });
rejectWorld("chunk index outside the volume", "chunk 4: index is outside the chunk range [0, 4)", (w) => { w.chunks[2].i = 4; });
rejectWorld("chunk index far outside the volume", "chunk 5119: index is outside the chunk range [0, 4)", (w) => { w.chunks[2].i = 5119; });
rejectWorld("chunk with non-canonical data", "chunk 2: data: run 1 repeats material 1 of the previous run", (w) => { w.chunks[1].data = pairsToBase64([[1, 100], [1, 3996]]); });
rejectWorld("chunk with bad base64", "chunk 0: data: base64 character at offset 4 is outside the standard alphabet", (w) => { w.chunks[0].data = "AQAA-A=="; });
rejectWorld("chunk with a material outside the table", "chunk 3: data: run 0: material 26 is outside the table of 26", (w) => { w.chunks[2].data = pairsToBase64([[26, 4096]]); });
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
// Regions.
rejectWorld("anchor in another body's region", "water body \"wb_pool\": its region holds the anchor of water body \"wb_sea\"; bodies that touch are one body", (w) => { body(w, "wb_sea").anchor = { x: 6, y: 8, z: 17 }; });
rejectWorld("two bodies whose water touches", "water body \"wb_pool\": its region holds the anchor of water body \"wb_sea\"; bodies that touch are one body", (w) => { paint(w, 0, [7, 7, 9], "water"); }, w1);
rejectWorld("anchor not the smallest cell of its region", "water body \"wb_pool\": anchor (6,8,17) is not the smallest cell of its region; (5,8,16) is", (w) => { body(w, "wb_pool").anchor = { x: 6, y: 8, z: 17 }; });
rejectWorld("anchor not the smallest cell, below it", "water body \"wb_sea\": anchor (288,5,0) is not the smallest cell of its region; (288,4,0) is", (w) => { body(w, "wb_sea").anchor.y = 5; }, worldCases[3].world);
rejectWorld("water outside every region", "chunk 3: water cell (24,2,24) lies in no water body's region", (w) => { paint(w, 3, [24, 2, 24], "water"); });
rejectWorld("water of a removed body", "chunk 2: water cell (5,8,16) lies in no water body's region", (w) => { w.water.shift(); });
// Falls.
rejectWorld("fall to its own body", "water body \"wb_pool\": fall 0 targets its own body", (w) => { body(w, "wb_pool").falls[0].to = "wb_pool"; });
rejectWorld("fall to an unknown body", "water body \"wb_pool\": fall 0 targets unknown body \"wb_nowhere\"", (w) => { w.water[0].falls[0].to = "wb_nowhere"; });
rejectWorld("fall to a body at the same level", "water body \"wb_pool\": fall 0 targets \"wb_sea\" at -5125 mm, not below this body's -5125 mm", (w) => { body(w, "wb_pool").levelMm = -5125; });
rejectWorld("fall to a higher body", "water body \"wb_pool\": fall 0 targets \"wb_sea\" at -5125 mm, not below this body's -6000 mm", (w) => { body(w, "wb_pool").levelMm = -6000; });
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
console.log(`wrote ${chunkCases.length} chunk cases, ${worldCases.length} world cases, ${rejectedRuns.length + rejectedWet.length + rejectedWorlds.length + rejectedFingerprints.length} rejected inputs, tiny ${tiny.fingerprint}`);
