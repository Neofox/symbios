// The chunk codec and fingerprints of ADR 0012. The byte layouts there are
// normative; the Go twin in internal/blocks/codec.go implements the same text,
// and both are pinned by tests/contracts/testdata/block-vectors.json.
//
// Decoders accept exactly what the encoders produce. They reject; they never
// repair.

import type { BlockMaterial, BlockRules, BlockVolumeSpec, BlockWorld, PlantEdits, PlantKey, PublicPlant, SnowColumn, StaticProp, WaterBody } from "./generated/types.ts";
import { sha256 } from "./sha256.ts";

export const CHUNK_SIZE = 16;
export const CHUNK_CELLS = 4096;
/** Size of a packed wet bitset: cell i is bit i & 7 (least significant first) of byte i >> 3. */
export const WET_BYTES = 512;

/** Index of cell (x, y, z) in a chunk: x fastest, then z, then y. Each argument is in [0, 16). */
export function cellIndex(x: number, y: number, z: number): number {
  return x + CHUNK_SIZE * (z + CHUNK_SIZE * y);
}

// ---- base64 ----

const ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
// Reads of the typed arrays in this file are in range, hence the non-null assertions.
const ALPHABET_VALUE = new Int8Array(256).fill(-1);
for (let i = 0; i < ALPHABET.length; i++) ALPHABET_VALUE[ALPHABET.charCodeAt(i)] = i;

function encodeBase64(raw: Uint8Array): string {
  let out = "";
  for (let i = 0; i < raw.length; i += 3) {
    const b0 = raw[i]!;
    const b1 = i + 1 < raw.length ? raw[i + 1]! : 0;
    const b2 = i + 2 < raw.length ? raw[i + 2]! : 0;
    out += ALPHABET.charAt(b0 >> 2) + ALPHABET.charAt(((b0 & 3) << 4) | (b1 >> 4));
    out += i + 1 < raw.length ? ALPHABET.charAt(((b1 & 15) << 2) | (b2 >> 6)) : "=";
    out += i + 2 < raw.length ? ALPHABET.charAt(b2 & 63) : "=";
  }
  return out;
}

// Standard padded base64 only: no whitespace, nothing outside RFC 4648 section 4,
// required padding, zero trailing bits. Table-driven, into one preallocated buffer.
function decodeBase64Strict(s: string): Uint8Array {
  const len = s.length;
  let pad = 0;
  for (let i = 0; i < len; i++) {
    const c = s.charCodeAt(i);
    if (c === 0x3d) pad++;
    else if (c > 255 || ALPHABET_VALUE[c]! < 0) {
      if (c === 0x20 || (c >= 0x09 && c <= 0x0d)) throw new Error(`base64 contains whitespace at offset ${i}`);
      throw new Error(`base64 character at offset ${i} is outside the standard alphabet`);
    } else if (pad > 0) throw new Error(`base64 padding is malformed: data after '=' at offset ${i}`);
  }
  if (len % 4 !== 0) throw new Error(`base64 length ${len} is not a multiple of 4 (padding required)`);
  if (pad > 2) throw new Error(`base64 padding is malformed: ${pad} '=' characters`);
  const dataLength = len - pad;
  const out = new Uint8Array((len >> 2) * 3 - pad);
  const full = dataLength >> 2;
  let o = 0;
  let i = 0;
  for (let g = 0; g < full; g++, i += 4) {
    const group =
      (ALPHABET_VALUE[s.charCodeAt(i)]! << 18) | (ALPHABET_VALUE[s.charCodeAt(i + 1)]! << 12) |
      (ALPHABET_VALUE[s.charCodeAt(i + 2)]! << 6) | ALPHABET_VALUE[s.charCodeAt(i + 3)]!;
    out[o++] = group >> 16;
    out[o++] = group >> 8;
    out[o++] = group;
  }
  const n = dataLength - i;
  if (n === 3) {
    const group =
      (ALPHABET_VALUE[s.charCodeAt(i)]! << 18) | (ALPHABET_VALUE[s.charCodeAt(i + 1)]! << 12) |
      (ALPHABET_VALUE[s.charCodeAt(i + 2)]! << 6);
    if ((group & 0xff) !== 0) throw new Error("base64 trailing bits are not zero");
    out[o++] = group >> 16;
    out[o++] = group >> 8;
  } else if (n === 2) {
    const group = (ALPHABET_VALUE[s.charCodeAt(i)]! << 18) | (ALPHABET_VALUE[s.charCodeAt(i + 1)]! << 12);
    if ((group & 0xffff) !== 0) throw new Error("base64 trailing bits are not zero");
    out[o++] = group >> 16;
  } else if (n !== 0) {
    throw new Error(`base64 padding is malformed: data length ${dataLength}`);
  }
  return out;
}

// ---- runs ----

function encodePairs(n: number, at: (i: number) => number): string {
  const raw: number[] = [];
  for (let i = 0; i < n; ) {
    const v = at(i);
    let j = i + 1;
    while (j < n && at(j) === v) j++;
    raw.push(v & 255, v >> 8, (j - i) & 255, (j - i) >> 8);
    i = j;
  }
  return encodeBase64(Uint8Array.from(raw));
}

/** Run-encodes a chunk's material indices. Throws unless values has exactly 4,096 entries. */
export function encodeRuns(values: Uint16Array): string {
  if (values.length !== CHUNK_CELLS) throw new Error(`encodeRuns wants ${CHUNK_CELLS} values, got ${values.length}`);
  return encodePairs(values.length, (i) => values[i]!);
}

interface RunPair { value: number; count: number }

// The run structure shared by chunk data and wet strings. valueError returns a
// message for an out-of-range value, or undefined.
function decodePairs(s: string, valueError: (v: number) => string | undefined): RunPair[] {
  if (s === "") throw new Error("empty run data");
  const raw = decodeBase64Strict(s);
  if (raw.length === 0 || raw.length % 4 !== 0) throw new Error(`decoded length ${raw.length} is not a non-zero multiple of 4`);
  const pairs: RunPair[] = [];
  let sum = 0;
  for (let i = 0; i < raw.length; i += 4) {
    const value = raw[i]! | (raw[i + 1]! << 8);
    const count = raw[i + 2]! | (raw[i + 3]! << 8);
    const n = i / 4;
    if (count === 0) throw new Error(`run ${n} has a zero count`);
    if (n > 0 && pairs[n - 1]!.value === value) throw new Error(`run ${n} repeats material ${value} of the previous run`);
    const problem = valueError(value);
    if (problem !== undefined) throw new Error(`run ${n}: ${problem}`);
    pairs.push({ value, count });
    sum += count;
  }
  if (sum !== CHUNK_CELLS) throw new Error(`run counts sum to ${sum}, want ${CHUNK_CELLS}`);
  return pairs;
}

/** Decodes run-encoded material indices; every index must be below the table length `materials`. */
export function decodeRuns(s: string, materials: number): Uint16Array {
  const pairs = decodePairs(s, (v) => (v >= materials ? `material ${v} is outside the table of ${materials}` : undefined));
  const out = new Uint16Array(CHUNK_CELLS);
  let i = 0;
  for (const p of pairs) {
    out.fill(p.value, i, i + p.count);
    i += p.count;
  }
  return out;
}

const anyNonZero = (b: Uint8Array): boolean => b.some((x) => x !== 0);

/**
 * Run-encodes a packed wet bitset (512 bytes). Returns "" when every bit is zero: a dry chunk
 * omits wet.
 */
export function encodeWet(bits: Uint8Array): string {
  if (bits.length !== WET_BYTES) throw new Error(`encodeWet wants ${WET_BYTES} bytes, got ${bits.length}`);
  if (!anyNonZero(bits)) return "";
  return encodePairs(CHUNK_CELLS, (i) => (bits[i >> 3]! >> (i & 7)) & 1);
}

/** Decodes a wet string to the packed 512-byte bitset. Never empty, never all dry. */
export function decodeWet(s: string): Uint8Array {
  if (s === "") throw new Error("wet is empty; a dry chunk omits wet");
  const pairs = decodePairs(s, (v) => (v > 1 ? `wet value ${v} is not 0 or 1` : undefined));
  const bits = new Uint8Array(WET_BYTES);
  let i = 0;
  for (const p of pairs) {
    if (p.value === 1) for (let k = 0; k < p.count; k++) bits[(i + k) >> 3]! |= 1 << ((i + k) & 7);
    i += p.count;
  }
  if (!anyNonZero(bits)) throw new Error("wet is all dry; a dry chunk omits wet");
  return bits;
}

// ---- fingerprints ----

const toHex = (b: Uint8Array): string => Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");

// Reused by chunkFingerprint: synchronous and never re-entered.
const FP_SCRATCH = new Uint8Array(CHUNK_CELLS * 2 + WET_BYTES);

/**
 * First 8 bytes, as 16 lowercase hex characters, of SHA-256 over the 4,096 little-endian uint16
 * material indices followed by the 512 packed wet bytes. wet may be null, meaning dry.
 */
export function chunkFingerprint(values: Uint16Array, wet: Uint8Array | null): string {
  if (values.length !== CHUNK_CELLS) throw new Error(`chunkFingerprint wants ${CHUNK_CELLS} values, got ${values.length}`);
  if (wet !== null && wet.length !== WET_BYTES) throw new Error(`chunkFingerprint wants ${WET_BYTES} wet bytes, got ${wet.length}`);
  const buf = FP_SCRATCH;
  for (let i = 0, o = 0; i < CHUNK_CELLS; i++, o += 2) {
    const v = values[i]!;
    buf[o] = v & 255;
    buf[o + 1] = v >> 8;
  }
  if (wet !== null) buf.set(wet, CHUNK_CELLS * 2);
  else buf.fill(0, CHUNK_CELLS * 2);
  return toHex(sha256(buf).subarray(0, 8));
}

let air: string | undefined;
/** Fingerprint of an all-air, dry chunk. */
export function airFingerprint(): string {
  air ??= chunkFingerprint(new Uint16Array(CHUNK_CELLS), null);
  return air;
}

const utf8 = new TextEncoder();

/**
 * The terrain digest of ADR 0012. `chunks` has one entry per chunk index of the volume,
 * ascending; "" stands for an omitted chunk. Bodies are hashed in ascending id byte order,
 * whatever order they are given in (the caller's array is not modified).
 */
function terrainDigest(chunks: readonly string[], bodies: readonly WaterBody[]): Uint8Array {
  const sorted = [...bodies].sort((a, b) => compareBytes(a.id, b.id));
  const parts: Uint8Array[] = [];
  // By index: forEach skips unassigned slots of a sparse array, which are omitted chunks too.
  for (let i = 0; i < chunks.length; i++) {
    const c = chunks[i] ?? "";
    const f = c === "" ? airFingerprint() : c;
    if (!/^[0-9a-f]{16}$/.test(f)) throw new Error(`chunk ${i} fingerprint "${c}" is not 16 lowercase hex characters`);
    parts.push(Uint8Array.from(f.match(/../g) ?? [], (h) => parseInt(h, 16)));
  }
  for (const b of sorted) {
    const head = utf8.encode(b.id);
    const fixed = new Uint8Array(head.length + 1 + 1 + 6 + 4 + 8 + 4 + 2);
    const v = new DataView(fixed.buffer);
    fixed.set(head, 0);
    let o = head.length + 1; // the 0x00 after the id is already zero
    v.setUint8(o, b.kind === "sea" ? 0 : b.kind === "spring" ? 1 : 2);
    o += 1;
    v.setInt16(o, b.anchor.x, true);
    v.setInt16(o + 2, b.anchor.y, true);
    v.setInt16(o + 4, b.anchor.z, true);
    o += 6;
    v.setInt32(o, b.levelMm, true);
    o += 4;
    v.setBigInt64(o, BigInt(b.volumeLiters ?? -1), true);
    o += 8;
    v.setInt32(o, b.inflowLitersPerTick ?? -1, true);
    o += 4;
    v.setUint16(o, b.falls.length, true);
    parts.push(fixed);
    for (const f of b.falls) {
      const at = new Uint8Array(6);
      const av = new DataView(at.buffer);
      av.setInt16(0, f.at.x, true);
      av.setInt16(2, f.at.y, true);
      av.setInt16(4, f.at.z, true);
      parts.push(at, utf8.encode(f.to), new Uint8Array(1));
    }
    // The pending seeds follow the falls: a uint16 count, then each cell (plan 5, I17).
    const pending = b.pending ?? [];
    const seeds = new Uint8Array(2 + 6 * pending.length);
    const sv = new DataView(seeds.buffer);
    sv.setUint16(0, pending.length, true);
    pending.forEach((p, k) => {
      sv.setInt16(2 + 6 * k, p.x, true);
      sv.setInt16(4 + 6 * k, p.y, true);
      sv.setInt16(6 + 6 * k, p.z, true);
    });
    parts.push(seeds);
    // Format 3: a frozen body ends with a 1 byte, any other with a 0 byte.
    // One with holes in its ice ends with a 2, their count and each cell.
    const holes = b.holes ?? [];
    const end = new Uint8Array(holes.length ? 3 + 6 * holes.length : 1);
    const ev = new DataView(end.buffer);
    ev.setUint8(0, holes.length ? 2 : b.frozen ? 1 : 0);
    if (holes.length) ev.setUint16(1, holes.length, true);
    holes.forEach((h, k) => {
      ev.setInt16(3 + 6 * k, h.x, true);
      ev.setInt16(5 + 6 * k, h.y, true);
      ev.setInt16(7 + 6 * k, h.z, true);
    });
    parts.push(end);
  }
  const total = parts.reduce((n, p) => n + p.length, 0);
  const buf = new Uint8Array(total);
  let off = 0;
  for (const p of parts) {
    buf.set(p, off);
    off += p.length;
  }
  return sha256(buf).subarray(0, 8);
}

/** ADR 0015. Inputs are schema-decoded. Reject unordered projections before hashing. */
export function worldFingerprint(
  chunks: readonly string[], bodies: readonly WaterBody[], props: readonly StaticProp[], plants: readonly PublicPlant[],
  snow: readonly SnowColumn[] = [],
): string {
  validateProjection(props, plants);
  validateSnow(snow);
  // Grow one buffer instead of retaining a typed array for each field of up to 32,768 plants.
  let bytes = new Uint8Array(1024);
  let view = new DataView(bytes.buffer);
  let offset = 0;
  function reserve(n: number): void {
    if (offset + n <= bytes.length) return;
    const next = new Uint8Array(Math.max(bytes.length * 2, offset + n));
    next.set(bytes);
    bytes = next;
    view = new DataView(bytes.buffer);
  }
  function count(n: number): void {
    reserve(4);
    view.setUint32(offset, n, true);
    offset += 4;
  }
  function integer(n: number): void {
    reserve(8);
    view.setBigInt64(offset, BigInt(n), true);
    offset += 8;
  }
  function string(s: string): void {
    reserve(4 + 3 * s.length); // at most three UTF-8 bytes per UTF-16 code unit
    const { written } = utf8.encodeInto(s, bytes.subarray(offset + 4));
    count(written);
    offset += written;
  }

  const domain = utf8.encode("symbios.w5\0");
  bytes.set(domain);
  bytes.set(terrainDigest(chunks, bodies), domain.length);
  offset = domain.length + 8;
  count(props.length);
  for (const p of props) {
    string(p.id);
    reserve(1);
    bytes[offset++] = p.cleared ? 1 : 0;
    integer(p.gathersLeft ?? -1);
  }
  count(plants.length);
  for (const p of plants) {
    string(p.ownerId);
    string(p.species);
    integer(p.support.x);
    integer(p.support.y);
    integer(p.support.z);
    string(p.assetId);
    string(p.stage);
    string(p.condition);
    integer(p.width);
    integer(p.depth);
    integer(p.height);
    integer(p.rotation);
    count(p.products.length);
    for (const product of p.products) {
      string(product.itemType);
      string(product.fill);
    }
    // Format 3: each plant ends with one byte, 1 when bare and 0 otherwise.
    reserve(1);
    bytes[offset++] = p.bare ? 1 : 0;
  }
  // Format 3: the snow list, as a count and then x, z and level of each.
  count(snow.length);
  for (const p of snow) {
    count(p.x);
    count(p.z);
    reserve(1);
    bytes[offset++] = p.level;
  }
  return toHex(sha256(bytes.subarray(0, offset)).subarray(0, 8));
}

// ---- worlds ----

/**
 * Checks that the volume is cut into whole chunks of the codec's size and returns the number of
 * chunks along x, y and z. Nothing is sized from the volume before this check.
 */
function volumeGrid(v: BlockVolumeSpec): [number, number, number] {
  if (v.chunkSize !== CHUNK_SIZE) throw new Error(`volume chunkSize is ${v.chunkSize}, the codec fixes it at ${CHUNK_SIZE}`);
  const s = v.size;
  if (!(s.x >= 1 && s.y >= 1 && s.z >= 1) || s.x % CHUNK_SIZE !== 0 || s.y % CHUNK_SIZE !== 0 || s.z % CHUNK_SIZE !== 0) {
    throw new Error(`volume size ${s.x}x${s.y}x${s.z} is not a positive multiple of chunkSize ${CHUNK_SIZE}`);
  }
  return [s.x / CHUNK_SIZE, s.y / CHUNK_SIZE, s.z / CHUNK_SIZE];
}

// Byte-wise order of UTF-8, which differs from JS string order outside the BMP.
function compareBytes(a: string, b: string): number {
  const x = utf8.encode(a);
  const y = utf8.encode(b);
  const n = Math.min(x.length, y.length);
  for (let i = 0; i < n; i++) if (x[i] !== y[i]) return x[i]! - y[i]!;
  return x.length - y.length;
}

type WireChunk = BlockWorld["chunks"][number];

// Checks the chunk list (ascending, unique, in range, decodable) and yields every chunk decoded,
// one at a time, so a check on one chunk runs before the next is decoded.
function* chunkWalk(w: BlockWorld): Generator<[WireChunk, Uint16Array, Uint8Array | null], void, void> {
  const [nx, ny, nz] = volumeGrid(w.volume);
  const count = nx * ny * nz;
  let prev = -1;
  for (const c of w.chunks) {
    if (c.i < 0 || c.i >= count) throw new Error(`chunk ${c.i}: index is outside the chunk range [0, ${count})`);
    if (c.i === prev) throw new Error(`chunk ${c.i}: duplicate index`);
    if (c.i < prev) throw new Error(`chunk ${c.i}: index is not ascending (follows chunk ${prev})`);
    prev = c.i;
    let values: Uint16Array;
    try {
      values = decodeRuns(c.data, w.materials.length);
    } catch (e) {
      throw new Error(`chunk ${c.i}: data: ${(e as Error).message}`);
    }
    let wet: Uint8Array | null = null;
    if (c.wet !== undefined) {
      try {
        wet = decodeWet(c.wet);
      } catch (e) {
        throw new Error(`chunk ${c.i}: wet: ${(e as Error).message}`);
      }
    }
    yield [c, values, wet];
  }
}

/** Runs a verification generator to the end, synchronously. */
function drain<T>(steps: Generator<void, T, void>): T {
  for (;;) {
    const r = steps.next();
    if (r.done) return r.value;
  }
}

/** The first wet cell of a chunk whose material is not wettable, or -1. */
function wetOnDry(values: Uint16Array, wet: Uint8Array, wettable: Uint8Array): number {
  for (let byte = 0; byte < WET_BYTES; byte++) {
    for (let bits = wet[byte]!, k = 0; bits !== 0; k++, bits >>= 1) {
      if ((bits & 1) !== 0 && wettable[values[(byte << 3) | k]!] === 0) return (byte << 3) | k;
    }
  }
  return -1;
}

/**
 * A chunk's region labels, or undefined when it holds no liquid: 0 for a cell that is not a
 * liquid, and `free[m]`, the unassigned label of its liquid, for a cell of liquid m.
 */
function liquidCells(values: Uint16Array, free: Uint16Array): Uint16Array | undefined {
  let first = 0;
  while (first < CHUNK_CELLS && free[values[first]!] === 0) first++;
  if (first === CHUNK_CELLS) return undefined;
  const cells = new Uint16Array(CHUNK_CELLS);
  for (let i = first; i < CHUNK_CELLS; i++) cells[i] = free[values[i]!]!;
  return cells;
}

/**
 * Labels `label` on the cells 6-connected to the queued volume cells (labelled by the caller) whose
 * label is `mine`, the unassigned label of the body's liquid, and counts the region's cells per
 * layer into `layers`. `slot` maps a chunk index to its `labels` entry, or -1 for a chunk without
 * liquid.
 */
function flood(queue: number[], mine: number, label: number, size: BlockVolumeSpec["size"], slot: Int32Array, labels: readonly Uint16Array[], layers: Int32Array): void {
  const X = size.x, Y = size.y, Z = size.z;
  const nx = X >> 4, nz = Z >> 4;
  for (let head = 0; head < queue.length; head++) {
    const p = queue[head]!;
    const x = p % X, t = (p - x) / X, z = t % Z, y = (t - z) / Z;
    for (let d = 0; d < 6; d++) {
      const qx = x + STEP_X[d]!, qy = y + STEP_Y[d]!, qz = z + STEP_Z[d]!;
      if (qx < 0 || qy < 0 || qz < 0 || qx >= X || qy >= Y || qz >= Z) continue;
      const s = slot[(qx >> 4) + nx * ((qz >> 4) + nz * (qy >> 4))]!;
      if (s < 0) continue;
      const cells = labels[s]!;
      const i = (qx & 15) + CHUNK_SIZE * ((qz & 15) + CHUNK_SIZE * (qy & 15));
      if (cells[i] !== mine) continue;
      cells[i] = label;
      queue.push(qx + X * (qz + Z * qy));
      layers[qy]!++;
    }
  }
}

/** The six face neighbours of a cell. */
const STEP_X = [-1, 1, 0, 0, 0, 0];
const STEP_Y = [0, 0, -1, 1, 0, 0];
const STEP_Z = [0, 0, 0, 0, -1, 1];
/** The schema's bound on water bodies. Region labels rely on it. */
const MAX_BODIES = 256;
/**
 * The label of a cell of the first fluid material that no body's region holds yet; the n-th
 * fluid's is UNASSIGNED - n. Every such label is above MAX_BODIES.
 */
const UNASSIGNED = 0xffff;

/**
 * Validates a full download against the rules, in this order (ADR 0012, "Decoding"):
 *
 * 1. The volume equals the rules', field by field: origin, blockMeters, size, chunkSize. The
 *    material table equals the rules', and every material's liquid rules hold (plan 5, L1, I27,
 *    I28).
 * 2. The chunk list is ascending, unique, in range and decodable, and wet bits are set only on
 *    cells whose material is wettable.
 * 3. There are at most 256 bodies, the schema's bound. Then, per body in order: its id is unique
 *    and ascending by bytes, and it is not a second sea.
 * 4. Kind fields: a sea has neither volumeLiters nor inflowLitersPerTick, a spring has
 *    inflowLitersPerTick only, a pool has volumeLiters only.
 * 5. Every anchor is a water cell (a cell whose material is fluid) inside the volume. The anchor's
 *    material is the body's liquid.
 * 6. Pending seeds: each lies inside the volume and is a cell of the body's liquid, and the list is
 *    ascending by volume cell index and unique.
 * 7. Each body's region, the 6-connected component of cells of its liquid flooded from its anchor
 *    and its pending seeds together, holds no other body's anchor or pending seed.
 * 8. Every water cell, of any liquid, lies in a region.
 * 9. Each pool's levelMm is levelOf its volumeLiters over its region's cells per layer (plan 5,
 *    W1).
 * 10. Falls: to is another body of the same liquid, which exists and has a lower level; at is a
 *     cell of this body's region; the list is strictly ascending in canonical order.
 * 11. Contact wetness: a wet cell has a face-neighbour holding a liquid that wets, and a wettable
 *     cell with one is wet (plan 5, W8). The first offending chunk, then cell, ascending, is
 *     reported.
 *
 * Fingerprints are checked by verifyFingerprints. The messages are internal/blocks/codec.go's
 * text: strings between double quotes without escaping, numbers as String(n) prints them (Go's
 * jsNumber), pinned in full by block-vectors.json.
 */
export function validateWorld(w: BlockWorld, r: BlockRules): void {
  drain(validating(w, r, undefined));
}

/**
 * validateWorld as a generator that yields after each chunk and each water body. It returns the
 * water region labels, by chunk index, and pushes every decoded chunk onto `keep` when given.
 */
function* validating(w: BlockWorld, r: BlockRules, keep: DecodedChunk[] | undefined): Generator<void, (Uint16Array | undefined)[], void> {
  if (w.format !== 3) throw new Error("blocks: unsupported format " + w.format);
  validateProjection(w.props, w.plants);
  validateSnow(w.snow ?? [], w.volume.size.x, w.volume.size.z);
  const a = w.volume;
  const b = r.volume;
  // Field by field, in schema order; the error names the first that differs.
  const origin = (o: typeof a.origin) => `(${o.x},${o.y},${o.z})`;
  const size = (s: typeof a.size) => `${s.x}x${s.y}x${s.z}`;
  if (a.origin.x !== b.origin.x || a.origin.y !== b.origin.y || a.origin.z !== b.origin.z) {
    throw new Error(`volume origin ${origin(a.origin)} does not match the rules' origin ${origin(b.origin)}`);
  }
  if (a.blockMeters !== b.blockMeters) {
    throw new Error(`volume blockMeters ${a.blockMeters} does not match the rules' blockMeters ${b.blockMeters}`);
  }
  if (a.size.x !== b.size.x || a.size.y !== b.size.y || a.size.z !== b.size.z) {
    throw new Error(`volume size ${size(a.size)} does not match the rules' size ${size(b.size)}`);
  }
  if (a.chunkSize !== b.chunkSize) {
    throw new Error(`volume chunkSize ${a.chunkSize} does not match the rules' chunkSize ${b.chunkSize}`);
  }
  if (w.materials.length !== r.materials.length) {
    throw new Error(`materials has ${w.materials.length} entries, the rules have ${r.materials.length}`);
  }
  w.materials.forEach((m, i) => {
    const rule = r.materials[i]!;
    if (m !== rule.slug) throw new Error(`materials[${i}] is "${m}", the rules say "${rule.slug}"`);
  });
  // Region labels: 0 for a cell that is not a liquid, the index + 1 of the body whose region holds
  // it, or, for a cell no region holds yet, a label of its own liquid above MAX_BODIES:
  // UNASSIGNED - its ordinal among the fluid materials. The schema bounds the table at 256.
  const wettable = new Uint8Array(r.materials.length);
  const wets = new Uint8Array(r.materials.length);
  const free = new Uint16Array(r.materials.length);
  const liquids: number[] = []; // the material of each free label, by ordinal
  r.materials.forEach((m, i) => {
    checkLiquid(i, m, r.volume);
    wettable[i] = m.wettable ? 1 : 0;
    if (m.category === "fluid") {
      free[i] = UNASSIGNED - liquids.length;
      liquids.push(i);
      wets[i] = m.liquid!.wets ? 1 : 0;
    }
  });
  const liquidOf = (l: number): number => liquids[UNASSIGNED - l]!;

  // Chunks: decode, check wet bits, label liquid cells.
  const [nx, ny, nz] = volumeGrid(w.volume);
  const X = a.size.x, Y = a.size.y, Z = a.size.z;
  const slot = new Int32Array(nx * ny * nz).fill(-1);
  const labels: Uint16Array[] = [];
  const labelled: number[] = []; // the chunk index of each labels entry, ascending
  const position = (c: number, i: number): [number, number, number] => {
    const cx = c % nx, cz = Math.floor(c / nx) % nz, cy = Math.floor(c / (nx * nz));
    return [cx * CHUNK_SIZE + (i & 15), cy * CHUNK_SIZE + (i >> 8), cz * CHUNK_SIZE + ((i >> 4) & 15)];
  };
  for (const [c, values, wet] of chunkWalk(w)) {
    keep?.push({ chunk: c, values, wet });
    const wrong = wet === null ? -1 : wetOnDry(values, wet, wettable);
    if (wrong >= 0) {
      const [x, y, z] = position(c.i, wrong);
      throw new Error(`chunk ${c.i}: wet cell (${x},${y},${z}) is "${w.materials[values[wrong]!]}", which is not wettable`);
    }
    const cells = liquidCells(values, free);
    if (cells !== undefined) {
      slot[c.i] = labels.length;
      labels.push(cells);
      labelled.push(c.i);
    }
    yield;
  }
  // The label slot of (x, y, z), which must lie inside the volume: labels entry * 4096 + cell
  // index, or -1 when its chunk holds no liquid. label() reads 0 (not a liquid) for -1.
  const slotOf = (x: number, y: number, z: number): number => {
    const s = slot[(x >> 4) + nx * ((z >> 4) + nz * (y >> 4))]!;
    return s < 0 ? -1 : s * CHUNK_CELLS + (x & 15) + CHUNK_SIZE * ((z & 15) + CHUNK_SIZE * (y & 15));
  };
  const label = (i: number): number => (i < 0 ? 0 : labels[Math.floor(i / CHUNK_CELLS)]![i % CHUNK_CELLS]!);
  const setLabel = (i: number, v: number): void => {
    labels[Math.floor(i / CHUNK_CELLS)]![i % CHUNK_CELLS] = v;
  };
  const inVolume = (p: { x: number; y: number; z: number }) => p.x >= 0 && p.x < X && p.y >= 0 && p.y < Y && p.z >= 0 && p.z < Z;
  const cellOf = (p: { x: number; y: number; z: number }) => p.x + X * (p.z + Z * p.y);

  // The body list.
  if (w.water.length > MAX_BODIES) throw new Error(`water has ${w.water.length} bodies, more than ${MAX_BODIES}`);
  const index = new Map<string, number>();
  let sea = -1;
  w.water.forEach((body, i) => {
    if (i > 0) {
      const prev = w.water[i - 1]!.id;
      const order = compareBytes(body.id, prev);
      if (order === 0) throw new Error(`water body "${body.id}": duplicate id`);
      if (order < 0) throw new Error(`water body "${body.id}" is out of order after "${prev}": bodies are ascending by id bytes`);
    }
    if (body.kind === "sea") {
      if (sea >= 0) throw new Error(`water body "${body.id}": a second sea after "${w.water[sea]!.id}"; at most one body is a sea`);
      sea = i;
    }
    index.set(body.id, i);
  });

  // Kind fields.
  for (const body of w.water) {
    const fields: [string, boolean, boolean][] = [
      ["volumeLiters", body.volumeLiters !== undefined, body.kind === "pool"],
      ["inflowLitersPerTick", body.inflowLitersPerTick !== undefined, body.kind === "spring"],
    ];
    for (const [name, has, want] of fields) {
      if (has && !want) throw new Error(`water body "${body.id}": kind ${body.kind} forbids ${name}`);
      if (!has && want) throw new Error(`water body "${body.id}": kind ${body.kind} requires ${name}`);
    }
  }

  // Anchors. own[k] is the unassigned label of body k's liquid.
  const own = w.water.map((body) => {
    const { x, y, z } = body.anchor;
    if (!inVolume(body.anchor)) throw new Error(`water body "${body.id}": anchor (${x},${y},${z}) is outside the volume`);
    const l = label(slotOf(x, y, z));
    if (l === 0) throw new Error(`water body "${body.id}": anchor (${x},${y},${z}) is not a water cell`);
    return l;
  });

  // Pending seeds: on the body's liquid, ascending and unique.
  w.water.forEach((body, k) => {
    let prev = -1;
    (body.pending ?? []).forEach((p, j) => {
      const { x, y, z } = p;
      if (!inVolume(p)) throw new Error(`water body "${body.id}": pending (${x},${y},${z}) is outside the volume`);
      const l = label(slotOf(x, y, z));
      if (l === 0) throw new Error(`water body "${body.id}": pending (${x},${y},${z}) is not a water cell`);
      if (l !== own[k]) throw new Error(`water body "${body.id}": pending (${x},${y},${z}) is "${w.materials[liquidOf(l)]}", not its anchor's "${w.materials[liquidOf(own[k]!)]}"`);
      const cell = cellOf(p);
      if (j > 0 && cell === prev) throw new Error(`water body "${body.id}": pending ${j} duplicates pending ${j - 1}`);
      if (j > 0 && cell < prev) throw new Error(`water body "${body.id}": pending ${j} is not ascending by cell index`);
      prev = cell;
    });
  });

  // Regions: a flood fill over 6-adjacent cells of the body's liquid from its anchor and its
  // pending seeds together. A region that reached another body's anchor or seed is refused at
  // once, so every fill starts on cells no earlier fill labelled. counts[k] holds body k's cells
  // per layer.
  const sources: { body: number; seed: number; slot: number }[] = []; // seed is -1 for the anchor
  w.water.forEach((body, k) => {
    sources.push({ body: k, seed: -1, slot: slotOf(body.anchor.x, body.anchor.y, body.anchor.z) });
    (body.pending ?? []).forEach((p, j) => sources.push({ body: k, seed: j, slot: slotOf(p.x, p.y, p.z) }));
  });
  const counts: Int32Array[] = [];
  const queue: number[] = [];
  for (let k = 0; k < w.water.length; k++) {
    const body = w.water[k]!;
    const mine = own[k]!;
    const layers = new Int32Array(Y);
    queue.length = 0;
    for (const s of sources) {
      if (s.body !== k || label(s.slot) !== mine) continue;
      setLabel(s.slot, k + 1);
      const p = s.seed < 0 ? body.anchor : body.pending![s.seed]!;
      queue.push(cellOf(p));
      layers[p.y]!++;
    }
    flood(queue, mine, k + 1, a.size, slot, labels, layers);
    for (const s of sources) {
      if (s.body === k || label(s.slot) !== k + 1) continue;
      const other = w.water[s.body]!;
      if (s.seed < 0) throw new Error(`water body "${body.id}": its region holds the anchor of water body "${other.id}"; bodies that touch are one body`);
      const { x, y, z } = other.pending![s.seed]!;
      throw new Error(`water body "${body.id}": its region holds pending (${x},${y},${z}) of water body "${other.id}"; bodies that touch are one body`);
    }
    counts.push(layers);
    yield;
  }

  // No orphan water, of any liquid.
  labels.forEach((cells, s) => {
    const i = cells.findIndex((l) => l > MAX_BODIES);
    if (i >= 0) {
      const [x, y, z] = position(labelled[s]!, i);
      throw new Error(`chunk ${labelled[s]}: water cell (${x},${y},${z}) lies in no water body's region`);
    }
  });

  // Levels: a pool's volume is authoritative and its level derives from it.
  const base = baseMm(w.volume);
  w.water.forEach((body, k) => {
    if (body.kind !== "pool") return;
    const level = levelOf(base, counts[k]!, body.volumeLiters!);
    if (level !== body.levelMm) {
      throw new Error(`water body "${body.id}": levelMm ${body.levelMm} does not match volumeLiters ${body.volumeLiters} over its region, which give ${level}`);
    }
  });

  // Falls.
  w.water.forEach((body, k) => {
    let prevCell = -1;
    let prevTo = "";
    body.falls.forEach((f, j) => {
      if (f.to === body.id) throw new Error(`water body "${body.id}": fall ${j} targets its own body`);
      const t = index.get(f.to);
      if (t === undefined) throw new Error(`water body "${body.id}": fall ${j} targets unknown body "${f.to}"`);
      if (own[t] !== own[k]) throw new Error(`water body "${body.id}": fall ${j} targets "${f.to}", a body of another liquid`);
      const level = w.water[t]!.levelMm;
      if (level >= body.levelMm) throw new Error(`water body "${body.id}": fall ${j} targets "${f.to}" at ${level} mm, not below this body's ${body.levelMm} mm`);
      const { x, y, z } = f.at;
      if (!inVolume(f.at)) throw new Error(`water body "${body.id}": fall ${j} at (${x},${y},${z}) is outside the volume`);
      if (label(slotOf(x, y, z)) !== k + 1) throw new Error(`water body "${body.id}": fall ${j} at (${x},${y},${z}) is not a cell of this body's region`);
      const cell = cellOf(f.at);
      if (j > 0 && cell === prevCell && f.to === prevTo) {
        throw new Error(`water body "${body.id}": fall ${j} duplicates fall ${j - 1}`);
      }
      if (j > 0 && (cell < prevCell || (cell === prevCell && compareBytes(f.to, prevTo) < 0))) {
        throw new Error(`water body "${body.id}": fall ${j} is not in canonical order (by cell of at, then by to)`);
      }
      prevCell = cell;
      prevTo = f.to;
    });
  });

  // Contact wetness (plan 5, W8): wet ⇔ wettable ∧ a face-neighbour holds a liquid that wets. The
  // face-neighbours of every cell of a wetting liquid are marked, then marks and wet bits are
  // compared in the chunks that hold either, in ascending order: never a scan of the neighbours of
  // every cell of the volume.
  const wetting = new Uint8Array(w.water.length + 1); // by region label
  own.forEach((l, k) => {
    wetting[k + 1] = wets[liquidOf(l)]!;
  });
  const marks: (Uint8Array | undefined)[] = new Array<Uint8Array | undefined>(nx * ny * nz);
  const set = (c: number, i: number): void => {
    (marks[c] ??= new Uint8Array(WET_BYTES))[i >> 3]! |= 1 << (i & 7);
  };
  // Marks (x, y, z) unless it lies outside the volume or is a liquid, which is never wettable.
  const mark = (x: number, y: number, z: number): void => {
    if (x < 0 || y < 0 || z < 0 || x >= X || y >= Y || z >= Z) return;
    if (label(slotOf(x, y, z)) !== 0) return;
    set((x >> 4) + nx * ((z >> 4) + nz * (y >> 4)), (x & 15) + CHUNK_SIZE * ((z & 15) + CHUNK_SIZE * (y & 15)));
  };
  for (let s = 0; s < labels.length; s++) {
    const cells = labels[s]!;
    const c = labelled[s]!;
    for (let i = 0; i < CHUNK_CELLS; i++) {
      if (wetting[cells[i]!] === 0) continue;
      const [x, y, z] = position(c, i);
      // Neighbours inside the chunk read its own labels; the others go through the volume.
      if ((i & 15) > 0) { if (cells[i - 1] === 0) set(c, i - 1); } else mark(x - 1, y, z);
      if ((i & 15) < 15) { if (cells[i + 1] === 0) set(c, i + 1); } else mark(x + 1, y, z);
      if (((i >> 4) & 15) > 0) { if (cells[i - 16] === 0) set(c, i - 16); } else mark(x, y, z - 1);
      if (((i >> 4) & 15) < 15) { if (cells[i + 16] === 0) set(c, i + 16); } else mark(x, y, z + 1);
      if (i >> 8 > 0) { if (cells[i - 256] === 0) set(c, i - 256); } else mark(x, y - 1, z);
      if (i >> 8 < 15) { if (cells[i + 256] === 0) set(c, i + 256); } else mark(x, y + 1, z);
    }
    yield;
  }
  // An omitted chunk is air and dry: its marks never land on a wettable cell.
  for (let j = 0; j < w.chunks.length; j++) {
    const ch = w.chunks[j]!;
    const m = marks[ch.i];
    if (m === undefined && ch.wet === undefined) continue;
    // verifyWorld kept every chunk chunkWalk decoded, in this order: read them. validateWorld alone
    // keeps none and decodes this chunk again; chunkWalk decoded it once, so that cannot fail.
    const kept = keep?.[j]?.chunk === ch ? keep[j] : undefined;
    const values = kept?.values ?? decodeRuns(ch.data, w.materials.length);
    const wet = kept !== undefined ? kept.wet : ch.wet === undefined ? null : decodeWet(ch.wet);
    for (let byte = 0; byte < WET_BYTES; byte++) {
      const wb = wet === null ? 0 : wet[byte]!;
      const mb = m === undefined ? 0 : m[byte]!;
      for (let bits = wb | mb, k = 0; bits !== 0; k++, bits >>= 1) {
        if ((bits & 1) === 0) continue;
        const i = (byte << 3) | k;
        const isWet = ((wb >> k) & 1) !== 0;
        const marked = ((mb >> k) & 1) !== 0;
        if (isWet && !marked) {
          const [x, y, z] = position(ch.i, i);
          throw new Error(`chunk ${ch.i}: wet cell (${x},${y},${z}) has no water face-neighbour`);
        }
        if (!isWet && marked && wettable[values[i]!] !== 0) {
          const [x, y, z] = position(ch.i, i);
          throw new Error(`chunk ${ch.i}: wettable cell (${x},${y},${z}) touches a wetting liquid and is not wet`);
        }
      }
    }
    yield;
  }

  // Every liquid cell now holds its body's label, k + 1.
  const out = new Array<Uint16Array | undefined>(nx * ny * nz).fill(undefined);
  labelled.forEach((c, k) => {
    out[c] = labels[k];
  });
  return out;
}

/**
 * Recomputes every chunk fingerprint and the world fingerprint of a full download. The volume is
 * checked first; the error names the first mismatching chunk index, or "world".
 */
export function verifyFingerprints(w: BlockWorld): void {
  const [nx, ny, nz] = volumeGrid(w.volume);
  const chunks: string[] = new Array<string>(nx * ny * nz).fill("");
  for (const [c, values, wet] of chunkWalk(w)) chunks[c.i] = checkChunk(c, values, wet);
  checkWorld(w, chunks);
}

/**
 * Merge a schema-decoded ?chunks= response into a verified full download.
 * Only chunks are incremental. Never fill in missing props or plants from the base.
 * Verify the result before publishing it. The caller checks the requested indices.
 */
export function mergePartial(base: BlockWorld, partial: BlockWorld): BlockWorld {
  if (partial.format !== 3 || partial.format !== base.format || partial.worldId !== base.worldId ||
      partial.epoch !== base.epoch || partial.eventCursor < base.eventCursor) throw new Error("incompatible partial download");
  const a = base.volume, b = partial.volume;
  if (a.chunkSize !== b.chunkSize || a.blockMeters !== b.blockMeters || base.scatterSeed !== partial.scatterSeed ||
      a.origin.x !== b.origin.x || a.origin.y !== b.origin.y || a.origin.z !== b.origin.z ||
      a.size.x !== b.size.x || a.size.y !== b.size.y || a.size.z !== b.size.z ||
      base.materials.length !== partial.materials.length || base.materials.some((m, i) => m !== partial.materials[i])) {
    throw new Error("partial download changed volume or palette");
  }
  const chunks = new Map(base.chunks.map(c => [c.i, c]));
  let previous = -1;
  for (const c of partial.chunks) {
    if (c.i <= previous) throw new Error("unordered partial download");
    chunks.set(c.i, c);
    previous = c.i;
  }
  const merged = { ...partial, chunks: [...chunks.values()].sort((a, b) => a.i - b.i) };
  verifyFingerprints(merged);
  return merged;
}

function checkChunk(c: WireChunk, values: Uint16Array, wet: Uint8Array | null): string {
  const got = chunkFingerprint(values, wet);
  if (got !== c.fingerprint) throw new Error(`chunk ${c.i}: fingerprint is "${c.fingerprint}", recomputed "${got}"`);
  return got;
}

function checkWorld(w: BlockWorld, chunks: readonly string[]): void {
  validateSnow(w.snow ?? [], w.volume.size.x, w.volume.size.z);
  const got = worldFingerprint(chunks, w.water, w.props, w.plants, w.snow ?? []);
  if (got !== w.fingerprint) throw new Error(`world fingerprint is "${w.fingerprint}", recomputed "${got}"`);
}

/** A chunk of a full download, decoded once by verifyWorld. */
export interface DecodedChunk {
  /** The chunk as downloaded; its fingerprint is verified. */
  readonly chunk: WireChunk;
  /** The 4,096 material indices, x fastest, then z, then y. */
  readonly values: Uint16Array;
  /** The packed wet bits, or null when the chunk omits wet. */
  readonly wet: Uint8Array | null;
}

/** A full download that passed validateWorld and verifyFingerprints. */
export interface VerifiedWorld {
  /** Every chunk of the download, in its (ascending) order, decoded. */
  readonly chunks: readonly DecodedChunk[];
  /**
   * The water region of every cell, by chunk index: 0 for a cell that is not water, k + 1 for a
   * cell in the region of `water[k]`. Undefined for a chunk that holds no water.
   */
  readonly waterLabels: readonly (Uint16Array | undefined)[];
}

/**
 * validateWorld, then verifyFingerprints, decoding each chunk once (contact wetness reads the
 * decoded chunks) and hashing it once: the same checks, in the same order, with the same messages
 * as the two calls in sequence. Returns the decoded chunks and the water regions validation
 * labelled.
 */
export function verifyWorld(w: BlockWorld, r: BlockRules): VerifiedWorld {
  return drain(verifyingWorld(w, r));
}

/**
 * verifyWorld as a generator: it yields after each chunk decoded, each water body labelled and
 * each chunk hashed, so a caller can run it a few milliseconds at a time.
 */
export function* verifyingWorld(w: BlockWorld, r: BlockRules): Generator<void, VerifiedWorld, void> {
  const chunks: DecodedChunk[] = [];
  const waterLabels = yield* validating(w, r, chunks);
  // verifyFingerprints over the decoded chunks: validation already checked the volume and decoded
  // every chunk, so only the comparisons remain, in the same order.
  const [nx, ny, nz] = volumeGrid(w.volume);
  const prints: string[] = new Array<string>(nx * ny * nz).fill("");
  for (const d of chunks) {
    prints[d.chunk.i] = checkChunk(d.chunk, d.values, d.wet);
    yield;
  }
  checkWorld(w, prints);
  return { chunks, waterLabels };
}

// ---- liquids ----

/**
 * The units of a liquid body (plan 5, W1, I4, I28). They belong to the 0.5 m block, not to a
 * liquid: a layer is 500 mm, a full block holds 125 L, and 1 mm over a 0.25 m² cell is 0.25 L.
 * validateRules refuses a fluid in a volume of any other block size. internal/blocks/liquid.go
 * implements the same formulas, and block-vectors.json pins both.
 */
export const LAYER_MM = 500;
export const BLOCK_LITERS = 125;
/** The only block edge a volume with a fluid may have. */
const LIQUID_BLOCK_METERS = 0.5;

/**
 * The world y, in millimetres, of the bottom of layer 0: Math.round(1000 · origin.y). Layer y's
 * bottom is baseMm + LAYER_MM · y.
 */
export function baseMm(v: BlockVolumeSpec): number {
  // Math.round returns -0 for -0.5; the + 0 makes it 0.
  return Math.round(1000 * v.origin.y) + 0;
}

/** The highest layer with cells, or -1. */
function topLayer(counts: ArrayLike<number>): number {
  for (let y = counts.length - 1; y >= 0; y--) if (counts[y]! > 0) return y;
  return -1;
}

/**
 * The level, in millimetres, of `liters` spread over a region whose cells per layer are `counts`
 * (counts[y] cells in layer y). The lower layers fill first; the top layer t holds the rest:
 * level = bottom(t) + round_half_up(4 · (V − 125 · cellsBelow(t)) / cells(t)), where t is the
 * lowest layer the volume does not overfill, or the highest layer with cells, so a level may rise
 * above the region's top. With no cell at all it returns baseMm. Every intermediate is an exact
 * integer below 2^53 for volumes the schema accepts.
 */
export function levelOf(baseMm: number, counts: ArrayLike<number>, liters: number): number {
  const top = topLayer(counts);
  let below = 0;
  for (let y = 0; y <= top; y++) {
    const n = counts[y]!;
    if (n <= 0) continue;
    if (liters <= below + BLOCK_LITERS * n || y === top) {
      return baseMm + LAYER_MM * y + Math.floor((8 * (liters - below) + n) / (2 * n));
    }
    below += BLOCK_LITERS * n;
  }
  return baseMm;
}

/**
 * The inverse of levelOf: the litres a region holds at `levelMm`. Each layer's cells hold the
 * depth of the level above the layer's bottom, between 0 and 500 mm, except the highest layer
 * with cells, which is not capped. The sum, in millimetres over 0.25 m² cells, is divided by 4
 * once per body, rounded half up.
 */
export function litersAt(baseMm: number, counts: ArrayLike<number>, levelMm: number): number {
  const top = topLayer(counts);
  let x = 0;
  for (let y = 0; y <= top; y++) {
    const n = counts[y]!;
    if (n <= 0) continue;
    let d = Math.max(levelMm - (baseMm + LAYER_MM * y), 0);
    if (y !== top) d = Math.min(d, LAYER_MM);
    x += n * d;
  }
  return Math.floor((x + 2) / 4);
}

/**
 * Checks material i's liquid rules (plan 5, L1, I27, I28): a fluid has them and nothing else does,
 * its spill head lies between its minimum depth and the block edge, and its volume is cut into
 * 0.5 m blocks.
 */
function checkLiquid(i: number, m: BlockMaterial, v: BlockVolumeSpec): void {
  const fluid = m.category === "fluid";
  if (fluid && m.liquid === undefined) throw new Error(`material ${i} ("${m.slug}") is fluid and has no liquid rules`);
  if (!fluid && m.liquid !== undefined) throw new Error(`material ${i} ("${m.slug}") is ${m.category} and cannot have liquid rules`);
  if (!fluid) return;
  const l = m.liquid!;
  if (l.spillHeadMm < l.minDepthMm) throw new Error(`material ${i} ("${m.slug}"): liquid spillHeadMm ${l.spillHeadMm} is below its minDepthMm ${l.minDepthMm}`);
  if (l.spillHeadMm > LAYER_MM) throw new Error(`material ${i} ("${m.slug}"): liquid spillHeadMm ${l.spillHeadMm} is above the block edge of ${LAYER_MM} mm`);
  if (v.blockMeters !== LIQUID_BLOCK_METERS) {
    throw new Error(`material ${i} ("${m.slug}") is fluid in a volume of blockMeters ${v.blockMeters}; liquids need blockMeters ${LIQUID_BLOCK_METERS}`);
  }
}

// ---- rules ----

/**
 * Cross-field invariants of the material table and volume that the schema cannot express. The
 * messages mirror internal/blocks/rules.go.
 */
export function validateRules(r: BlockRules): void {
  const ratio = r.volume.blockMeters / r.voxelMeters;
  if (ratio < 1 || !Number.isInteger(ratio)) throw new Error("block edge must fit a whole number of fine voxels");
  if (r.materials.length === 0) throw new Error("no materials");
  const first = r.materials[0]!;
  if (first.slug !== "air" || first.category !== "air") {
    throw new Error(`material 0 must be air (slug "${first.slug}", category "${first.category}")`);
  }
  const seen = new Map<string, number>();
  let bedrock = 0;
  let fluid = 0;
  r.materials.forEach((m, i) => {
    const j = seen.get(m.slug);
    if (j !== undefined) throw new Error(`material ${i} repeats slug "${m.slug}" of material ${j}`);
    seen.set(m.slug, i);
    if (m.category === "air" && i !== 0) throw new Error(`material ${i} ("${m.slug}") has category air; only index 0 may`);
    if (m.category === "bedrock") bedrock++;
    if (m.category === "fluid") fluid++;
    const editable = m.category === "ground" || m.category === "building";
    if (m.diggable && !editable) throw new Error(`material ${i} ("${m.slug}") is ${m.category} and cannot be diggable`);
    if (m.placeable && !editable) throw new Error(`material ${i} ("${m.slug}") is ${m.category} and cannot be placeable`);
    if (m.wettable && !editable) throw new Error(`material ${i} ("${m.slug}") is ${m.category} and cannot be wettable`);
    if (m.diggable && m.digMillis === undefined) throw new Error(`diggable material ${i} ("${m.slug}") has no digMillis`);
    if (m.diggable && m.yields === undefined) throw new Error(`diggable material ${i} ("${m.slug}") has no yields`);
    checkLiquid(i, m, r.volume);
  });
  if (bedrock !== 1) throw new Error(`want exactly one bedrock material, have ${bedrock}`);
  if (fluid < 1) throw new Error(`want at least one fluid material, have ${fluid}`);
  const c = r.volume.chunkSize;
  if (c !== CHUNK_SIZE) throw new Error(`chunkSize is ${c}, the codec fixes it at ${CHUNK_SIZE}`);
  const s = r.volume.size;
  if (s.x % c !== 0 || s.y % c !== 0 || s.z % c !== 0) {
    throw new Error(`size ${s.x}x${s.y}x${s.z} is not divisible by chunkSize ${c}`);
  }
}

/** Compare canonical scenery IDs by suffix width before comparing bytes. */
export function comparePlantKeys(a: PlantKey, b: PlantKey): number {
  if (a.startsWith("scn_") && b.startsWith("scn_") && a.length !== b.length) return a.length - b.length;
  return a < b ? -1 : a > b ? 1 : 0;
}

/** Check one decoded part before staging. The publisher checks the whole batch. */
export function validatePlantEdits(e: PlantEdits): void {
  if (e.part < 0 || e.part >= e.parts || e.parts > 1024) throw new Error("blocks: invalid plant part");
  const n = e.upserts.length + e.removed.length;
  if (n < 1 || n > 64) throw new Error("blocks: invalid plant edit size " + n);
  validatePublicPlants(e.upserts);
  let j = 0;
  for (const [i, key] of e.removed.entries()) {
    if (i && comparePlantKeys(e.removed[i - 1]!, key) >= 0) throw new Error("blocks: unordered plant removals");
    while (j < e.upserts.length && comparePlantKeys(e.upserts[j]!.ownerId, key) < 0) j++;
    if (e.upserts[j]?.ownerId === key) throw new Error("blocks: plant both removed and replaced");
  }
}

/**
 * Checks the snow patches of a format 3 download: each corner is a multiple of 4, inside a volume
 * of width by depth columns (when given), and the list is strictly ascending by z then x.
 */
function validateSnow(snow: readonly SnowColumn[], width?: number, depth?: number): void {
  snow.forEach((p, i) => {
    if (p.x % 4 !== 0) throw new Error(`snow[${i}]: x ${p.x} is not a multiple of 4`);
    if (p.z % 4 !== 0) throw new Error(`snow[${i}]: z ${p.z} is not a multiple of 4`);
    if (width !== undefined && depth !== undefined && (p.x >= width || p.z >= depth)) {
      throw new Error(`snow[${i}]: patch (${p.x}, ${p.z}) is outside the ${width}x${depth} columns of the volume`);
    }
    const q = snow[i - 1];
    if (q !== undefined && (p.z < q.z || (p.z === q.z && p.x <= q.x))) {
      throw new Error(`snow[${i}]: patch (${p.x}, ${p.z}) is not after patch (${q.x}, ${q.z}) in z then x order`);
    }
  });
}

function validateProjection(props: readonly StaticProp[], plants: readonly PublicPlant[]): void {
  if (props.length > 8192) throw new Error("blocks: too many props");
  for (let i = 1; i < props.length; i++) {
    if (comparePlantKeys(props[i - 1]!.id, props[i]!.id) >= 0) throw new Error("blocks: scenery ids out of order at " + props[i]!.id);
  }
  validatePublicPlants(plants);
}

function validatePublicPlants(plants: readonly PublicPlant[]): void {
  if (plants.length > 32768) throw new Error("blocks: too many plants");
  for (const [i, plant] of plants.entries()) {
    if (i && comparePlantKeys(plants[i - 1]!.ownerId, plant.ownerId) >= 0) throw new Error("blocks: unordered plants");
    if (plant.products.length > 8) throw new Error("blocks: too many products");
    for (let j = 1; j < plant.products.length; j++) {
      if (plant.products[j - 1]!.itemType >= plant.products[j]!.itemType) throw new Error("blocks: unordered products");
    }
  }
}
