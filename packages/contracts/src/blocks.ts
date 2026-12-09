// The chunk codec and fingerprints of ADR 0012. The byte layouts there are
// normative; the Go twin in internal/blocks/codec.go implements the same text,
// and both are pinned by tests/contracts/testdata/block-vectors.json.
//
// Decoders accept exactly what the encoders produce. They reject; they never
// repair.

import type { BlockRules, BlockVolumeSpec, BlockWorld, WaterBody } from "./generated/types.ts";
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
 * The world fingerprint of ADR 0012. `chunks` has one entry per chunk index of the volume,
 * ascending; "" stands for an omitted chunk. Bodies are hashed in ascending id byte order,
 * whatever order they are given in (the caller's array is not modified).
 */
export function worldFingerprint(chunks: readonly string[], bodies: readonly WaterBody[]): string {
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
  }
  const total = parts.reduce((n, p) => n + p.length, 0);
  const buf = new Uint8Array(total);
  let off = 0;
  for (const p of parts) {
    buf.set(p, off);
    off += p.length;
  }
  return toHex(sha256(buf).subarray(0, 8));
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

/** A chunk's region labels, UNASSIGNED on every water cell, or undefined when it holds none. */
function waterCells(values: Uint16Array, fluid: Uint8Array): Uint16Array | undefined {
  let first = 0;
  while (first < CHUNK_CELLS && fluid[values[first]!] === 0) first++;
  if (first === CHUNK_CELLS) return undefined;
  const cells = new Uint16Array(CHUNK_CELLS);
  for (let i = first; i < CHUNK_CELLS; i++) if (fluid[values[i]!] !== 0) cells[i] = UNASSIGNED;
  return cells;
}

/**
 * Labels `mine` on the unassigned water cells 6-connected to volume cell `start` (labelled by the
 * caller) and returns the smallest volume cell index of the region. `slot` maps a chunk index to
 * its `labels` entry, or -1 for a chunk without water.
 */
function flood(start: number, mine: number, size: BlockVolumeSpec["size"], slot: Int32Array, labels: readonly Uint16Array[], queue: number[]): number {
  const X = size.x, Y = size.y, Z = size.z;
  const nx = X >> 4, nz = Z >> 4;
  queue.length = 0;
  queue.push(start);
  let least = start;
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
      if (cells[i] !== UNASSIGNED) continue;
      cells[i] = mine;
      const q = qx + X * (qz + Z * qy);
      queue.push(q);
      if (q < least) least = q;
    }
  }
  return least;
}

/** The six face neighbours of a cell. */
const STEP_X = [-1, 1, 0, 0, 0, 0];
const STEP_Y = [0, 0, -1, 1, 0, 0];
const STEP_Z = [0, 0, 0, 0, -1, 1];
/** The schema's bound on water bodies. Region labels rely on it. */
const MAX_BODIES = 256;
/** Labels a water cell that no body's region holds yet. */
const UNASSIGNED = 0xffff;

/**
 * Validates a full download against the rules, in this order (ADR 0012, "Decoding"):
 *
 * 1. The volume equals the rules', field by field: origin, blockMeters, size, chunkSize. The
 *    material table equals the rules'.
 * 2. The chunk list is ascending, unique, in range and decodable, and wet bits are set only on
 *    cells whose material is wettable.
 * 3. There are at most 256 bodies, the schema's bound. Then, per body in order: its id is unique
 *    and ascending by bytes, and it is not a second sea.
 * 4. Kind fields: a sea has neither volumeLiters nor inflowLitersPerTick, a spring has
 *    inflowLitersPerTick only, a pool has volumeLiters only.
 * 5. Every anchor is a water cell (a cell whose material is fluid) inside the volume.
 * 6. Each body's region, the 6-connected component of water cells that contains its anchor, holds
 *    no other body's anchor, and the anchor is its smallest volume cell index.
 * 7. Every water cell lies in a region.
 * 8. Falls: to is another body, which exists and has a lower level; at is a cell of this body's
 *    region; the list is strictly ascending in canonical order.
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
  const fluid = new Uint8Array(r.materials.length);
  const wettable = new Uint8Array(r.materials.length);
  w.materials.forEach((m, i) => {
    const rule = r.materials[i]!;
    if (m !== rule.slug) throw new Error(`materials[${i}] is "${m}", the rules say "${rule.slug}"`);
    fluid[i] = rule.category === "fluid" ? 1 : 0;
    wettable[i] = rule.wettable ? 1 : 0;
  });

  // Chunks: decode, check wet bits, label water cells. A chunk with water gets one label per cell:
  // 0 for a cell that is not water, UNASSIGNED, or the index + 1 of the body whose region holds it.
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
    const cells = waterCells(values, fluid);
    if (cells !== undefined) {
      slot[c.i] = labels.length;
      labels.push(cells);
      labelled.push(c.i);
    }
    yield;
  }
  // The label slot of (x, y, z), which must lie inside the volume: labels entry * 4096 + cell
  // index, or -1 when its chunk holds no water. label() reads 0 (not water) for -1.
  const slotOf = (x: number, y: number, z: number): number => {
    const s = slot[(x >> 4) + nx * ((z >> 4) + nz * (y >> 4))]!;
    return s < 0 ? -1 : s * CHUNK_CELLS + (x & 15) + CHUNK_SIZE * ((z & 15) + CHUNK_SIZE * (y & 15));
  };
  const label = (i: number): number => (i < 0 ? 0 : labels[Math.floor(i / CHUNK_CELLS)]![i % CHUNK_CELLS]!);
  const setLabel = (i: number, v: number): void => {
    labels[Math.floor(i / CHUNK_CELLS)]![i % CHUNK_CELLS] = v;
  };
  const inVolume = (p: { x: number; y: number; z: number }) => p.x >= 0 && p.x < X && p.y >= 0 && p.y < Y && p.z >= 0 && p.z < Z;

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

  // Anchors.
  for (const body of w.water) {
    const { x, y, z } = body.anchor;
    if (!inVolume(body.anchor)) throw new Error(`water body "${body.id}": anchor (${x},${y},${z}) is outside the volume`);
    if (label(slotOf(x, y, z)) === 0) throw new Error(`water body "${body.id}": anchor (${x},${y},${z}) is not a water cell`);
  }

  // Regions: a flood fill from each anchor over 6-adjacent water cells. A region that reached an
  // earlier body's anchor would have been refused at that body, so every fill starts on an
  // unassigned cell. The fill is inlined: it visits every water cell of the world once.
  const queue: number[] = [];
  for (let k = 0; k < w.water.length; k++) {
    const body = w.water[k]!;
    const mine = k + 1;
    const { x: ax, y: ay, z: az } = body.anchor;
    const start = ax + X * (az + Z * ay);
    setLabel(slotOf(ax, ay, az), mine);
    const least = flood(start, mine, a.size, slot, labels, queue);
    w.water.forEach((other, j) => {
      if (j !== k && label(slotOf(other.anchor.x, other.anchor.y, other.anchor.z)) === mine) {
        throw new Error(`water body "${body.id}": its region holds the anchor of water body "${other.id}"; bodies that touch are one body`);
      }
    });
    if (least !== start) {
      const x = least % X, t = (least - x) / X, z = t % Z, y = (t - z) / Z;
      throw new Error(`water body "${body.id}": anchor (${ax},${ay},${az}) is not the smallest cell of its region; (${x},${y},${z}) is`);
    }
    yield;
  }

  // No orphan water.
  labels.forEach((cells, s) => {
    const i = cells.indexOf(UNASSIGNED);
    if (i >= 0) {
      const [x, y, z] = position(labelled[s]!, i);
      throw new Error(`chunk ${labelled[s]}: water cell (${x},${y},${z}) lies in no water body's region`);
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
      const level = w.water[t]!.levelMm;
      if (level >= body.levelMm) throw new Error(`water body "${body.id}": fall ${j} targets "${f.to}" at ${level} mm, not below this body's ${body.levelMm} mm`);
      const { x, y, z } = f.at;
      if (!inVolume(f.at)) throw new Error(`water body "${body.id}": fall ${j} at (${x},${y},${z}) is outside the volume`);
      if (label(slotOf(x, y, z)) !== k + 1) throw new Error(`water body "${body.id}": fall ${j} at (${x},${y},${z}) is not a cell of this body's region`);
      const cell = x + X * (z + Z * y);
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

  // Every water cell now holds its body's label, k + 1.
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

function checkChunk(c: WireChunk, values: Uint16Array, wet: Uint8Array | null): string {
  const got = chunkFingerprint(values, wet);
  if (got !== c.fingerprint) throw new Error(`chunk ${c.i}: fingerprint is "${c.fingerprint}", recomputed "${got}"`);
  return got;
}

function checkWorld(w: BlockWorld, chunks: readonly string[]): void {
  const got = worldFingerprint(chunks, w.water);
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
 * validateWorld, then verifyFingerprints, decoding each chunk once and hashing it once: the same
 * checks, in the same order, with the same messages as the two calls in sequence. Returns the
 * decoded chunks and the water regions validation labelled.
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
  });
  if (bedrock !== 1) throw new Error(`want exactly one bedrock material, have ${bedrock}`);
  if (fluid !== 1) throw new Error(`want exactly one fluid material, have ${fluid}`);
  const c = r.volume.chunkSize;
  if (c !== CHUNK_SIZE) throw new Error(`chunkSize is ${c}, the codec fixes it at ${CHUNK_SIZE}`);
  const s = r.volume.size;
  if (s.x % c !== 0 || s.y % c !== 0 || s.z % c !== 0) {
    throw new Error(`size ${s.x}x${s.y}x${s.z} is not divisible by chunkSize ${c}`);
  }
}
