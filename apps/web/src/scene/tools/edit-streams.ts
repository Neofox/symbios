// Generates the recorded block edit streams, contracts/v1/fixtures/streams/{dig-a-hole,build-a-wall}.jsonl,
// and their expectations.json entries, from the committed island export and island-walk's opening.
//
//   node apps/web/src/scene/tools/edit-streams.ts          # check: the committed files equal the output
//   node apps/web/src/scene/tools/edit-streams.ts --write  # rewrite them (or SYMBIOS_WRITE_FIXTURES=1), then `make gen`
//
// Both streams reuse island-walk's hello and snapshot (event cursor 41), so their seqs start at 42.
// Each edit is one `blocks_changed` by ent_000001 and then its `inventory_changed`, in the same tick,
// with the command's correlationId. A heartbeat every 2 s (the hello's interval) keeps a replay
// live; the last carries the post-edit summary. Chunk stamps and summaries are computed with the
// shared codec only, never with the viewer's edit code, which the fixtures then check.
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";
import {
  airFingerprint,
  CHUNK_CELLS,
  CHUNK_SIZE,
  cellIndex,
  chunkFingerprint,
  decodeRuns,
  decodeWet,
  parse,
  worldFingerprint,
  type BlockChunk,
  type BlockPos,
  type BlockRules,
  type BlockWorld,
  type StreamMessage,
  type WorldEvent,
  type WorldSnapshot,
} from "@symbios/contracts";
import { plantFootprint } from "../blocks/store.ts";
import { REGION_CHUNKS } from "../blocks/mesher.ts";
import { islandRules, readIslandExport } from "../fixtures/island-export.ts";
import { BOOKMARKS } from "../render/camera.ts";

export const EDIT_STREAMS = ["dig-a-hole", "build-a-wall"] as const;
export type EditStreamName = (typeof EDIT_STREAMS)[number];

export const STREAMS_DIR = new URL("../../../../../contracts/v1/fixtures/streams/", import.meta.url);
const ASSET_CATALOG = new URL("../../../../../assets/runtime/manifest.json", import.meta.url);

/** The creature every recorded edit is credited to. */
const ACTOR = "ent_000001";
/** Ticks after the snapshot of each edit, and of each heartbeat (every 2 s at 100 ms steps). */
const EDIT_TICKS = [50, 60, 70, 80] as const;
const HEARTBEAT_TICKS = [20, 40, 60, 80, 100] as const;
/** Cobble the builder is taken to carry: the reused snapshot shows none (see the report's rulings). */
const CARRIED_COBBLE = 4;
/** Columns this far around a prop's or a snapshot entity's footprint are never edited. */
const CLEARANCE = 1;

const NOTES: Record<EditStreamName, string> = {
  "dig-a-hole": "island-walk's hello and snapshot, then four digs of a 2 x 2 hole of exposed dry tops near the home bookmark (blocks_changed, then inventory_changed), with a heartbeat every 2 s; the last carries the post-edit summary",
  "build-a-wall": "island-walk's hello and snapshot, then four cobble builds, one in each chunk around the render-region corner nearest the home bookmark, with a heartbeat every 2 s; the builder is taken to carry four cobble",
};

/**
 * A block world edited with the shared codec only: chunks are decoded from the export when first
 * read, and a chunk's fingerprint is recomputed once it is written.
 */
export class CodecBlocks {
  readonly #world: BlockWorld;
  readonly #present = new Map<number, BlockChunk>();
  readonly #decoded = new Map<number, { values: Uint16Array; wet: Uint8Array | null }>();
  readonly #written = new Set<number>();
  readonly #grid: { x: number; y: number; z: number };

  constructor(world: BlockWorld) {
    this.#world = world;
    const s = world.volume.size;
    this.#grid = { x: s.x / CHUNK_SIZE, y: s.y / CHUNK_SIZE, z: s.z / CHUNK_SIZE };
    for (const c of world.chunks) this.#present.set(c.i, c);
  }

  contains(p: BlockPos): boolean {
    const s = this.#world.volume.size;
    return p.x >= 0 && p.y >= 0 && p.z >= 0 && p.x < s.x && p.y < s.y && p.z < s.z;
  }

  chunkIndexAt(p: BlockPos): number {
    return (p.x >> 4) + this.#grid.x * ((p.z >> 4) + this.#grid.z * (p.y >> 4));
  }

  material(p: BlockPos): string {
    return this.#world.materials[this.#chunk(this.chunkIndexAt(p)).values[cellIndex(p.x & 15, p.y & 15, p.z & 15)]!]!;
  }

  wet(p: BlockPos): boolean {
    const w = this.#chunk(this.chunkIndexAt(p)).wet;
    const k = cellIndex(p.x & 15, p.y & 15, p.z & 15);
    return w !== null && (w[k >> 3]! & (1 << (k & 7))) !== 0;
  }

  /** Writes material `slug` at `p`, keeping its wet bit. */
  write(p: BlockPos, slug: string): void {
    const m = this.#world.materials.indexOf(slug);
    if (m < 0) throw new Error(`unknown material "${slug}"`);
    const i = this.chunkIndexAt(p);
    this.#chunk(i).values[cellIndex(p.x & 15, p.y & 15, p.z & 15)] = m;
    this.#written.add(i);
  }

  chunkFingerprint(i: number): string {
    if (!this.#written.has(i)) return this.#present.get(i)?.fingerprint ?? airFingerprint();
    const c = this.#chunk(i);
    return chunkFingerprint(c.values, c.wet);
  }

  worldFingerprint(): string {
    const n = this.#grid.x * this.#grid.y * this.#grid.z;
    return worldFingerprint(Array.from({ length: n }, (_, i) => this.chunkFingerprint(i)), this.#world.water, this.#world.props, this.#world.plants);
  }

  /** The highest non-air block of column (x, z), or undefined. */
  top(x: number, z: number): BlockPos | undefined {
    for (let y = this.#world.volume.size.y - 1; y >= 0; y--) if (this.material({ x, y, z }) !== "air") return { x, y, z };
    return undefined;
  }

  #chunk(i: number): { values: Uint16Array; wet: Uint8Array | null } {
    let d = this.#decoded.get(i);
    if (d === undefined) {
      const c = this.#present.get(i);
      d = c === undefined
        ? { values: new Uint16Array(CHUNK_CELLS), wet: null }
        : { values: decodeRuns(c.data, this.#world.materials.length), wet: c.wet === undefined ? null : decodeWet(c.wet) };
      this.#decoded.set(i, d);
    }
    return d;
  }
}

interface CellEdit {
  readonly pos: BlockPos;
  readonly to: string;
}

/** Block columns ("x,z") covered by a prop or a snapshot entity, widened by CLEARANCE. */
function occupied(world: BlockWorld, snapshot: WorldSnapshot): Set<string> {
  const catalog = parse("AssetManifest", JSON.parse(readFileSync(ASSET_CATALOG, "utf8")));
  const footprint = new Map(catalog.assets.map((a) => [a.assetId, a.footprint]));
  const v = world.volume;
  const out = new Set<string>();
  const cover = (x0: number, z0: number, w: number, d: number) => {
    for (let x = x0 - CLEARANCE; x < x0 + w + CLEARANCE; x++) for (let z = z0 - CLEARANCE; z < z0 + d + CLEARANCE; z++) out.add(`${x},${z}`);
  };
  // As the runtime's assetBox: the rotated catalog footprint, centred on the pivot.
  const around = (assetId: string, px: number, pz: number, turns: number) => {
    const f = footprint.get(assetId) ?? { width: 1, depth: 1 };
    const [w, d] = turns % 2 ? [f.depth, f.width] : [f.width, f.depth];
    cover(Math.floor((px - v.origin.x) / v.blockMeters - w / 2 + 0.5), Math.floor((pz - v.origin.z) / v.blockMeters - d / 2 + 0.5), w, d);
  };
  const owners = new Set(world.plants.map(p => p.ownerId));
  const pivots = new Map(world.props.map(p => [p.id, { x: p.x, z: p.z }]));
  for (const e of snapshot.entities) pivots.set(e.id, e.transform.position);
  for (const p of world.plants) {
    const b = plantFootprint(v, p, pivots.get(p.ownerId));
    cover(b.x, b.z, b.width, b.depth);
  }
  for (const p of world.props) if (!p.cleared && !owners.has(p.id)) around(p.assetId, p.x, p.z, p.rotation);
  for (const e of snapshot.entities) {
    if (owners.has(e.id)) continue;
    const c = e.construction;
    if (c !== undefined) {
      const [w, d] = c.rotation % 2 ? [c.footprint.depth, c.footprint.width] : [c.footprint.width, c.footprint.depth];
      cover(c.anchor.x, c.anchor.z, w, d);
    } else around(e.assetId, e.transform.position.x, e.transform.position.z, ((Math.round(e.transform.yaw / (Math.PI / 2)) % 4) + 4) % 4);
  }
  return out;
}

/** The recorded edits of both streams, chosen on the export near the home bookmark. */
function chooseEdits(blocks: CodecBlocks, world: BlockWorld, rules: BlockRules, snapshot: WorldSnapshot): Record<EditStreamName, CellEdit[]> {
  const v = world.volume;
  const home = BOOKMARKS.home!.target;
  const hx = (home[0] - v.origin.x) / v.blockMeters;
  const hz = (home[2] - v.origin.z) / v.blockMeters;
  const kind = new Map(rules.materials.map((m) => [m.slug, m]));
  const taken = occupied(world, snapshot);
  const neighbours = (p: BlockPos): BlockPos[] => [
    p, { ...p, x: p.x - 1 }, { ...p, x: p.x + 1 }, { ...p, y: p.y - 1 }, { ...p, y: p.y + 1 }, { ...p, z: p.z - 1 }, { ...p, z: p.z + 1 },
  ];
  /** The exposed, dry, solid top of a free column with no water beside it, or undefined. */
  const dryTop = (x: number, z: number): BlockPos | undefined => {
    if (taken.has(`${x},${z}`)) return undefined;
    const top = blocks.top(x, z);
    if (top === undefined || blocks.wet(top)) return undefined;
    const category = kind.get(blocks.material(top))?.category;
    if (category !== "ground" && category !== "building") return undefined;
    const above = { ...top, y: top.y + 1 };
    if (!blocks.contains(above) || blocks.wet(above)) return undefined;
    if ([...neighbours(top), ...neighbours(above)].some((n) => blocks.contains(n) && blocks.material(n) === "water")) return undefined;
    return top;
  };

  // dig-a-hole: the flat 2 x 2 of diggable dry tops whose centre is nearest home.
  let hole: BlockPos[] | undefined;
  let best = Infinity;
  for (let z0 = Math.floor(hz) - 24; z0 <= Math.floor(hz) + 24; z0++)
    for (let x0 = Math.floor(hx) - 24; x0 <= Math.floor(hx) + 24; x0++) {
      const d = (x0 + 1 - hx) ** 2 + (z0 + 1 - hz) ** 2;
      if (d >= best) continue;
      const tops = [[x0, z0], [x0 + 1, z0], [x0, z0 + 1], [x0 + 1, z0 + 1]].map(([x, z]) => dryTop(x!, z!));
      if (tops.some((t) => t === undefined || t.y !== tops[0]!.y || kind.get(blocks.material(t))?.diggable !== true)) continue;
      best = d;
      hole = tops as BlockPos[];
    }
  if (hole === undefined) throw new Error("edit streams: no 2 x 2 of dry diggable tops near home");

  // build-a-wall: one block on the top of each column around the region corner nearest home.
  const region = REGION_CHUNKS * CHUNK_SIZE;
  const cx = Math.round(hx / region) * region;
  const cz = Math.round(hz / region) * region;
  const wall = [[cx - 1, cz - 1], [cx, cz - 1], [cx - 1, cz], [cx, cz]].map(([x, z]) => {
    const top = dryTop(x!, z!);
    if (top === undefined) throw new Error(`edit streams: column (${x}, ${z}) at the region corner has no free dry top`);
    return { ...top, y: top.y + 1 };
  });
  if (new Set(wall.map((p) => blocks.chunkIndexAt(p))).size !== 4) throw new Error("edit streams: the wall's blocks do not lie in four chunks");
  return {
    "dig-a-hole": hole.map((pos) => ({ pos, to: "air" })),
    "build-a-wall": wall.map((pos) => ({ pos, to: "cobble" })),
  };
}

/** Validated, as one line of a stream fixture. */
function line(m: StreamMessage): string {
  parse("StreamMessage", m);
  return JSON.stringify(m);
}

function stream(name: EditStreamName, edits: readonly CellEdit[], world: BlockWorld, rules: BlockRules, base: readonly string[]): string[] {
  const hello = parse("StreamMessage", JSON.parse(base[0]!));
  const opening = parse("StreamMessage", JSON.parse(base[1]!));
  if (hello.type !== "hello" || opening.type !== "snapshot") throw new Error("edit streams: the base must open with a hello and a snapshot");
  const snapshot = opening.snapshot;
  const blocks = new CodecBlocks(world);
  if (blocks.worldFingerprint() !== snapshot.blocks.fingerprint) throw new Error("edit streams: the snapshot does not name the export");
  const cause = name === "dig-a-hole" ? "dig" : "build";
  const counts = new Map((snapshot.entities.find((e) => e.id === ACTOR)?.inventory?.items ?? []).map((s) => [s.itemType as string, s.quantity]));
  if (cause === "build") counts.set("block.cobble", CARRIED_COBBLE);
  const at = (offset: number) => {
    const tick = snapshot.tick + offset;
    return { tick, simMillis: tick * hello.stepMillis, wallUnixMillis: snapshot.wallUnixMillis + offset * hello.stepMillis };
  };
  const out = [base[0]!, base[1]!];
  let cursor = snapshot.eventCursor;
  let blockRevision = snapshot.blocks.revision;
  const ticks = [...new Set<number>([...EDIT_TICKS, ...HEARTBEAT_TICKS])].sort((a, b) => a - b);
  for (const offset of ticks) {
    const k = EDIT_TICKS.indexOf(offset as (typeof EDIT_TICKS)[number]);
    if (k >= 0) {
      const { pos, to } = edits[k]!;
      const from = blocks.material(pos);
      const wet = blocks.wet(pos);
      if (wet) throw new Error(`edit streams: ${JSON.stringify(pos)} is wet`);
      blocks.write(pos, to);
      const command = `cmd_${name.replaceAll("-", "")}${String(k + 1).padStart(2, "0")}`;
      const envelope = { worldId: snapshot.worldId, ...at(offset), actorId: ACTOR, subjectIds: [ACTOR], correlationId: command };
      const changed: WorldEvent = {
        seq: ++cursor,
        ...envelope,
        payload: {
          type: "blocks_changed",
          cause,
          changes: [{ b: pos, from, to, wet: false }],
          chunks: [{ c: blocks.chunkIndexAt(pos), fingerprint: blocks.chunkFingerprint(blocks.chunkIndexAt(pos)) }],
          scenery: [],
          water: { bodies: [], removed: [] },
        },
      };
      blockRevision = changed.seq;
      const item = cause === "dig" ? rules.materials.find((m) => m.slug === from)?.yields : `block.${to}`;
      if (item === undefined) throw new Error(`edit streams: digging ${from} yields nothing`);
      const delta = cause === "dig" ? 1 : -1;
      const after = (counts.get(item) ?? 0) + delta;
      counts.set(item, after);
      const inventory: WorldEvent = {
        seq: ++cursor,
        ...envelope,
        payload: { type: "inventory_changed", entityId: ACTOR, itemType: item, delta, quantityAfter: after },
      };
      out.push(line({ type: "event", event: changed }), line({ type: "event", event: inventory }));
    }
    if ((HEARTBEAT_TICKS as readonly number[]).includes(offset)) {
      const { tick, wallUnixMillis } = at(offset);
      out.push(line({
        type: "heartbeat",
        serverUnixMillis: wallUnixMillis,
        epoch: hello.epoch,
        tick,
        revision: snapshot.revision,
        eventCursor: cursor,
        blocks: { revision: blockRevision, fingerprint: blocks.worldFingerprint() },
      }));
    }
  }
  return out;
}

/**
 * The recorded edit streams on `world`, one JSON StreamMessage per line. `base` is island-walk's
 * lines: its hello and snapshot open both streams.
 */
export function editStreams(world: BlockWorld, rules: BlockRules, base: readonly string[]): Record<EditStreamName, string[]> {
  const opening = parse("StreamMessage", JSON.parse(base[1]!));
  if (opening.type !== "snapshot") throw new Error("edit streams: line 2 of the base must be a snapshot");
  const edits = chooseEdits(new CodecBlocks(world), world, rules, opening.snapshot);
  return {
    "dig-a-hole": stream("dig-a-hole", edits["dig-a-hole"], world, rules, base),
    "build-a-wall": stream("build-a-wall", edits["build-a-wall"], world, rules, base),
  };
}

/** The expectations.json entry of an edit stream: an "ok" recording and its final cursors. */
export function expectationOf(name: EditStreamName, lines: readonly string[]): { result: "ok"; finalRevision: number; finalEventCursor: number; note: string } {
  let revision = 0;
  let cursor = 0;
  for (const l of lines) {
    const m = parse("StreamMessage", JSON.parse(l));
    if (m.type === "snapshot") [revision, cursor] = [m.snapshot.revision, m.snapshot.eventCursor];
    else if (m.type === "delta") revision = m.delta.revision;
    else if (m.type === "event") cursor = m.event.seq;
  }
  return { result: "ok", finalRevision: revision, finalEventCursor: cursor, note: NOTES[name] };
}

async function main(): Promise<void> {
  const write = process.argv.includes("--write") || process.env.SYMBIOS_WRITE_FIXTURES === "1";
  const base = readFileSync(new URL("island-walk.jsonl", STREAMS_DIR), "utf8").trim().split("\n");
  const streams = editStreams(readIslandExport(), islandRules(), base);
  const expectationsUrl = new URL("expectations.json", STREAMS_DIR);
  const expectations = JSON.parse(readFileSync(expectationsUrl, "utf8")) as Record<string, unknown>;
  const drift: string[] = [];
  for (const name of EDIT_STREAMS) {
    const url = new URL(`${name}.jsonl`, STREAMS_DIR);
    const expectation = expectationOf(name, streams[name]);
    if (write) {
      writeFileSync(url, `${streams[name].join("\n")}\n`);
      expectations[name] = expectation;
      console.log(`wrote ${fileURLToPath(url)} (${streams[name].length} lines)`);
      continue;
    }
    let committed: unknown[] = [];
    try {
      committed = readFileSync(url, "utf8").trim().split("\n").map((l) => JSON.parse(l) as unknown);
    } catch (e) {
      drift.push(`${name}: ${(e as Error).message}`);
    }
    if (JSON.stringify(committed) !== JSON.stringify(streams[name].map((l) => JSON.parse(l) as unknown))) drift.push(`${name}.jsonl differs from the generator's output`);
    if (JSON.stringify(expectations[name]) !== JSON.stringify(expectation)) drift.push(`expectations.json "${name}" differs from ${JSON.stringify(expectation)}`);
  }
  if (write) {
    writeFileSync(expectationsUrl, `${JSON.stringify(expectations, null, 2)}\n`);
    console.log(`wrote ${fileURLToPath(expectationsUrl)}; now run make gen`);
    return;
  }
  for (const d of drift) console.error(d);
  if (drift.length > 0) {
    console.error("rerun with --write, then make gen");
    process.exit(1);
  }
  console.log(`${EDIT_STREAMS.join(" and ")} match the generator`);
}

if (process.argv[1] !== undefined && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) await main();
