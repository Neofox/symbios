// Generates block-vectors.json, the shared Go/TypeScript test vectors for the
// block codec and fingerprints (ADR 0012), and writes the real fingerprints
// into the tiny BlockWorld fixture.
//
// Everything here follows the byte layouts in ADR 0012 using node:crypto only.
// It never imports the codec under test. It is deterministic: no Math.random,
// a fixed seed for the pseudo-random case.
//
// Run: node tests/contracts/testdata/make-block-vectors.mjs
import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const tinyPath = join(here, "../../../contracts/v1/fixtures/valid/BlockWorld/tiny.json");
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
function worldFp(chunkFps, bodies) {
  const parts = chunkFps.map((f) => Buffer.from(f === "" ? airFp : f, "hex"));
  for (const b of bodies) {
    parts.push(Buffer.from(b.id, "utf8"), Buffer.from([0, KIND[b.kind]]));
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
    for (const f of b.falls) {
      const at = Buffer.alloc(6);
      at.writeInt16LE(f.at.x, 0);
      at.writeInt16LE(f.at.y, 2);
      at.writeInt16LE(f.at.z, 4);
      parts.push(at, Buffer.from(f.to, "utf8"), Buffer.from([0]));
    }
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

// ---- world cases ----

const vol = { origin: { x: -8, y: -8, z: -8 }, blockMeters: 0.5, size: { x: 32, y: 16, z: 32 }, chunkSize: 16 };
const materialSlugs = ["air", "bedrock", "stone"];
const layers = [[1, 256], [2, 768], [0, 3072]];

function chunkOf(i, revision, runs, wetSet = []) {
  const values = expand(runs);
  const c = { i, revision, fingerprint: chunkFp(values, wetSet), data: encodeValues(values) };
  const wet = encodeWet(wetSet);
  if (wet !== null) c.wet = wet;
  return c;
}
function baseWorld(chunks, water) {
  const byIndex = new Map(chunks.map((c) => [c.i, c.fingerprint]));
  const fps = [0, 1, 2, 3].map((i) => byIndex.get(i) ?? "");
  return {
    world: {
      format: 1,
      worldId: "wld_vectors",
      eventCursor: 42,
      volume: vol,
      materials: materialSlugs,
      chunks,
      water,
      props: [],
      scatterSeed: 12345,
      fingerprint: worldFp(fps, water),
    },
    chunkFingerprints: fps,
  };
}

const worldCases = [];
{
  const water = [
    { id: "wb_pool", kind: "pool", levelMm: -1500, volumeLiters: 1000, falls: [{ at: { x: 10, y: 3, z: 10 }, to: "wb_sea" }] },
    { id: "wb_sea", kind: "sea", levelMm: 375, falls: [] },
  ];
  const chunks = [
    chunkOf(0, 0, layers, [0, 7, 8, 4095]),
    // chunk 1 is all air, dry, revision 0 and therefore omitted
    chunkOf(2, 7, [[1, 4095], [2, 1]]),
    chunkOf(3, 1, [[2, 4096]]),
  ];
  const { world, chunkFingerprints } = baseWorld(chunks, water);
  worldCases.push({ name: "4 chunks, one omitted, a sea and a pool with a fall and a negative level", world, chunkFingerprints, worldFingerprint: world.fingerprint, omitted: [1] });
}
{
  const water = [
    { id: "wb_pool", kind: "pool", levelMm: 0, volumeLiters: 0, falls: [] },
    { id: "wb_sea", kind: "sea", levelMm: 375, falls: [] },
    {
      id: "wb_spring", kind: "spring", levelMm: 250, inflowLitersPerTick: 5,
      falls: [
        { at: { x: 2, y: 3, z: 10 }, to: "wb_pool" },
        { at: { x: 10, y: 3, z: 10 }, to: "wb_pool" },
        { at: { x: 10, y: 3, z: 10 }, to: "wb_sea" },
      ],
    },
  ];
  const { world, chunkFingerprints } = baseWorld([], water);
  worldCases.push({ name: "every chunk omitted, all three kinds, level 0, volume 0, inflow, fall ties", world, chunkFingerprints, worldFingerprint: world.fingerprint, omitted: [0, 1, 2, 3] });
}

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
rr("padding missing", "AQAAEA", 3, "padding required");
rr("padding too short", "AQAAEA=", 3, "padding required");
rr("padding too long", "AQAAE===", 3, "padding is malformed");
rr("padding in the middle", "AQ==AEA=", 3, "padding is malformed");
rr("interior padding, two pad chars in total", "AQA=AAQ=", 3, "data after '='");
rr("only padding", "====", 3, "padding is malformed");
rr("url-safe minus", "AQAA-A==", 3, "alphabet");
rr("url-safe underscore", "AQAA_A==", 3, "alphabet");
rr("non-ascii character", "AQAAéA==", 3, "alphabet");
rr("space inside", "AQAA EA==", 3, "whitespace");
rr("trailing newline", A + "\n", 3, "whitespace");
rr("line break inside", "AQAA\r\nEA==", 3, "whitespace");
rr("tab", "AQAA\tEA==", 3, "whitespace");
rr("non-zero trailing bits, two pad chars", flipLast(A), 3, "trailing bits");
rr("non-zero trailing bits, one pad char", flipLast(pairsToBase64([[0, 1], [1, 4095]])), 3, "trailing bits");
// Run structure.
rr("empty data", "", 3, "empty");
rr("decoded length 2", Buffer.from([1, 0]).toString("base64"), 3, "decoded length 2 is not");
rr("decoded length 6", Buffer.from([1, 0, 0, 16, 1, 0]).toString("base64"), 3, "decoded length 6 is not");
rr("zero count first", pairsToBase64([[1, 0], [2, 4096]]), 3, "zero count");
rr("zero count last", pairsToBase64([[1, 4096], [2, 0]]), 3, "zero count");
rr("counts sum under (4095)", pairsToBase64([[1, 4095]]), 3, "sum to 4095");
rr("counts sum over (4097)", pairsToBase64([[1, 4096], [2, 1]]), 3, "sum to 4097");
rr("counts sum far over (uint16 max)", pairsToBase64([[1, 65535]]), 3, "sum to 65535");
rr("adjacent same material", pairsToBase64([[1, 100], [1, 3996]]), 3, "repeats material");
rr("adjacent same material, air", pairsToBase64([[0, 1], [1, 4094], [1, 1]]), 3, "repeats material");
rr("material equals table length", pairsToBase64([[3, 4096]]), 3, "outside the table");
rr("material far outside the table", pairsToBase64([[65535, 4096]]), 3, "outside the table");
rr("material 256 for a 256-entry table", pairsToBase64([[0, 1], [256, 4095]]), 256, "outside the table");

const rejectedWet = [];
const rw = (name, wet, want) => rejectedWet.push({ name, wet, want });
rw("wet value 2", pairsToBase64([[0, 100], [2, 3996]]), "not 0 or 1");
rw("wet value 255", pairsToBase64([[255, 4096]]), "not 0 or 1");
rw("wet as an empty string", "", "empty");
rw("wet that encodes all dry", pairsToBase64([[0, 4096]]), "all dry");
rw("wet with bad padding", "AQAAEA", "padding required");
rw("wet with adjacent same value", pairsToBase64([[0, 100], [0, 3996]]), "repeats material");
rw("wet with a zero count", pairsToBase64([[0, 0], [1, 4096]]), "zero count");
rw("wet counts sum under", pairsToBase64([[1, 4095]]), "sum to 4095");

// World-level rejections: each mutates one thing in a valid world.
const clone = (x) => JSON.parse(JSON.stringify(x));
const goodWorld = worldCases[0].world;
const goodBodies = worldCases[1].world;
const rejectedWorlds = [];
function rejectWorld(name, want, mutate, source = goodWorld, rules = {}) {
  const world = clone(source);
  mutate(world);
  rejectedWorlds.push({
    name, want, world,
    rulesVolume: rules.volume ?? vol,
    rulesMaterials: rules.materials ?? materialSlugs,
  });
}
// Chunk list.
rejectWorld("chunks out of order", "chunk 2: index is not ascending (follows chunk 3)", (w) => { w.chunks.reverse(); });
rejectWorld("duplicate chunk index", "chunk 0: duplicate index", (w) => { w.chunks[1].i = 0; });
rejectWorld("chunk index outside the volume", "chunk 4: index is outside the chunk range", (w) => { w.chunks[2].i = 4; });
rejectWorld("chunk index far outside the volume", "chunk 5119: index is outside the chunk range", (w) => { w.chunks[2].i = 5119; });
rejectWorld("chunk with non-canonical data", "chunk 2: data: run 1 repeats material 1", (w) => { w.chunks[1].data = pairsToBase64([[1, 100], [1, 3996]]); });
rejectWorld("chunk with bad base64", "chunk 0: data: base64 character", (w) => { w.chunks[0].data = "AQAA-A=="; });
rejectWorld("chunk with a material outside the table", "chunk 3: data: run 0: material 3", (w) => { w.chunks[2].data = pairsToBase64([[3, 4096]]); });
rejectWorld("chunk with wet value 2", "chunk 0: wet: run 1: wet value 2", (w) => { w.chunks[0].wet = pairsToBase64([[0, 100], [2, 3996]]); });
rejectWorld("chunk with wet as an empty string", "chunk 0: wet: wet is empty", (w) => { w.chunks[0].wet = ""; });
rejectWorld("chunk with wet that encodes all dry", "chunk 0: wet: wet is all dry", (w) => { w.chunks[0].wet = pairsToBase64([[0, 4096]]); });
// Bodies.
rejectWorld("duplicate body id", 'water body "wb_sea": duplicate id', (w) => { w.water[0].id = "wb_sea"; });
rejectWorld("bodies unsorted", 'water body "wb_pool" is out of order after "wb_sea"', (w) => { w.water.reverse(); });
rejectWorld("bodies unsorted by bytes, not length", 'water body "wb_sea" is out of order after "wb_zz"', (w) => { w.water[0].id = "wb_zz"; });
rejectWorld("fall to an unknown body", 'water body "wb_pool": fall 0 targets unknown body "wb_nowhere"', (w) => { w.water[0].falls[0].to = "wb_nowhere"; });
rejectWorld("fall at x beyond the volume", 'water body "wb_pool": fall 0 at (32,3,10) is outside the volume', (w) => { w.water[0].falls[0].at.x = 32; });
rejectWorld("fall at y beyond the volume", 'water body "wb_pool": fall 0 at (10,16,10) is outside the volume', (w) => { w.water[0].falls[0].at.y = 16; });
rejectWorld("fall at z beyond the volume", 'water body "wb_pool": fall 0 at (10,3,32) is outside the volume', (w) => { w.water[0].falls[0].at.z = 32; });
// Falls: spring falls are [(2,3,10)->pool, (10,3,10)->pool, (10,3,10)->sea].
const notCanonical = 'water body "wb_spring": fall 1 is not in canonical order';
rejectWorld("falls reversed", notCanonical, (w) => { w.water[2].falls.reverse(); }, goodBodies);
rejectWorld("falls descending by cell with equal target", notCanonical, (w) => { const f = w.water[2].falls; [f[0], f[1]] = [f[1], f[0]]; }, goodBodies);
rejectWorld("falls equal cell, descending target", 'water body "wb_spring": fall 2 is not in canonical order', (w) => { const f = w.water[2].falls; [f[1], f[2]] = [f[2], f[1]]; }, goodBodies);
rejectWorld("duplicate fall", 'water body "wb_spring": fall 1 duplicates fall 0', (w) => { w.water[2].falls[1] = clone(w.water[2].falls[0]); }, goodBodies);
// Rules agreement.
rejectWorld("volume size differs from the rules", "does not match the rules' volume", () => {}, goodWorld, { volume: { ...vol, size: { x: 32, y: 32, z: 32 } } });
rejectWorld("volume origin differs from the rules", "does not match the rules' volume", () => {}, goodWorld, { volume: { ...vol, origin: { x: 0, y: -8, z: -8 } } });
rejectWorld("materials differ in a slug", 'materials[2] is "stone", the rules say "granite"', () => {}, goodWorld, { materials: ["air", "bedrock", "granite"] });
rejectWorld("materials differ in length", "materials has 3 entries, the rules have 2", () => {}, goodWorld, { materials: ["air", "bedrock"] });
rejectWorld("materials differ in order", 'materials[1] is "bedrock", the rules say "stone"', () => {}, goodWorld, { materials: ["air", "stone", "bedrock"] });

// ---- tiny fixture: real fingerprints ----

const tiny = JSON.parse(readFileSync(tinyPath, "utf8"));
tiny.water.sort((a, b) => Buffer.compare(Buffer.from(a.id), Buffer.from(b.id)));
const tinyFps = new Map();
for (const c of tiny.chunks) {
  const values = expandDecoded(c.data);
  c.fingerprint = chunkFp(values, c.wet ? expandDecoded(c.wet).flatMap((v, i) => (v ? [i] : [])) : []);
  tinyFps.set(c.i, c.fingerprint);
}
tiny.fingerprint = worldFp([0, 1, 2, 3].map((i) => tinyFps.get(i) ?? ""), tiny.water);
writeFileSync(tinyPath, JSON.stringify(tiny, null, 2) + "\n");

// Independent decode of the (valid) tiny chunk data, for hashing only.
function expandDecoded(b64) {
  const b = Buffer.from(b64, "base64");
  const out = [];
  for (let i = 0; i < b.length; i += 4) for (let k = 0; k < b.readUInt16LE(i + 2); k++) out.push(b.readUInt16LE(i));
  return out;
}

const vectors = {
  note: "Generated by make-block-vectors.mjs from the ADR 0012 byte layouts using node:crypto only. Do not edit.",
  airFingerprint: airFp,
  chunkCases,
  worldCases,
  tiny: {
    chunkFingerprints: [0, 1, 2, 3].map((i) => tinyFps.get(i)),
    worldFingerprint: tiny.fingerprint,
  },
  rejectedRuns,
  rejectedWet,
  rejectedWorlds,
};
writeFileSync(join(here, "block-vectors.json"), JSON.stringify(vectors, null, 1) + "\n");
console.log(`wrote ${chunkCases.length} chunk cases, ${worldCases.length} world cases, ${rejectedRuns.length + rejectedWet.length + rejectedWorlds.length} rejected inputs`);
