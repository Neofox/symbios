import {
  airFingerprint, mergePartial, parse, worldFingerprint, type BlockWorld, type PublicPlant, type WorldEvent,
} from "@symbios/contracts";
import { LabFrameFixtures, LabStartFixtures, streamFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { ObserverClient } from "../../observer.ts";
import { StreamDriver } from "../stream/driver.ts";
import { FieldSession } from "../stream/field-session.ts";
import { WsTransport, type WebSocketLike } from "../stream/ws.ts";
import { blocksChangedOf } from "./events.ts";
import { BlockStore } from "./store.ts";
import { BlockSync, type BlockPublication } from "./sync.ts";
import { tinyRules, tinyWorld } from "./test-authority.ts";
import { PlantBatch } from "./plant-batch.ts";

const start = LabStartFixtures.plot!;
const frame = LabFrameFixtures["dry-bank"]!;
const stream = streamFixtures["island-walk"]!;
const worldId = start.manifest.worldId, epoch = frame.epoch;
const hello = { ...stream.find(m => m.type === "hello")!, worldId, epoch };
const snapshot = { ...stream.find(m => m.type === "snapshot")!.snapshot, worldId, epoch,
  tick: 0, simMillis: 0, revision: 1, eventCursor: 1, blocks: { revision: 0, fingerprint: start.blocks.fingerprint } };

function stem(i: number): PublicPlant {
  return {
    ownerId: "scn_" + String(999990 + i), species: "oak", assetId: "tree.oak", rotation: 1, stage: "young",
    condition: "healthy", width: 1, depth: 1, height: 2, products: [],
    support: { x: i % 256, y: 2, z: (i >> 8) % 128 },
  };
}

function part(i: number, upserts: PublicPlant[], removed: string[], parts = 2): WorldEvent {
  return { seq: i + 2, worldId, tick: 3000, simMillis: 300000, wallUnixMillis: 0, subjectIds: [],
    payload: { type: "blocks_changed", cause: "vegetation", changes: [], scenery: [], chunks: [],
      water: { bodies: [], removed: [] }, plants: { part: i, parts, upserts, removed } } };
}

function privateSession() {
  const session = new FieldSession(start);
  session.receive(hello);
  session.receive({ ...frame, tick: 0 });
  session.receive({ type: "snapshot", snapshot });
  session.drain();
  session.request({ targetTick: 3000 });
  return session;
}

describe("W4 batch", () => {
  it("checks boundaries across upserts and removals, part identity, limits and interruption", () => {
    const batch = new PlantBatch();
    const first = part(0, [stem(0)], [stem(11).ownerId]);
    const last = part(1, [stem(12)], []);
    for (const bad of [part(1, [stem(1)], []), part(1, [], [stem(11).ownerId]), { ...last, tick: 3001 },
      { ...last, seq: 4 }, part(1, [stem(12)], [], 3), part(1, [], []),
      part(1, [stem(12)], [stem(12).ownerId]), part(1, Array.from({ length: 65 }, (_, i) => stem(i + 12)), [])]) {
      batch.reset();
      expect(batch.push(first)).toBeUndefined();
      expect(() => batch.push(bad)).toThrow();
    }
    batch.reset();
    batch.push(first);
    batch.reset();
    expect(() => batch.push(last)).toThrow();
    batch.reset();
    batch.push(first);
    expect(batch.push(last)).toEqual([first, last]);
    expect(() => batch.push(first)).toThrow();
  });

  it("refuses private fields that arrive inside an unfinished diff", () => {
    const session = privateSession();
    session.receive({ type: "event", event: part(0, [stem(0)], []) });
    expect(() => session.receive({ ...frame, tick: 3000, eventCursor: 2 })).toThrow();
    expect(session.drain()).toEqual([]);
  });

  it("replaces 32,768 owners with insertions first over 1,024 parts, real pages, queue overflow and private frames", async () => {
    const plants = Array.from({ length: 32768 }, (_, i) => stem(i));
    const old = plants.map((_, i) => stem(32768 + i));
    const events = Array.from({ length: 1024 }, (_, i) => i < 512
      ? part(i, plants.slice(64 * i, 64 * i + 64), [], 1024)
      : part(i, [], old.slice(64 * (i - 512), 64 * (i - 511)).map(p => p.ownerId), 1024));
    const rules = tinyRules();
    rules.volume.size = { x: 256, z: 128, y: 16 };
    const hash = (ps: PublicPlant[]) => worldFingerprint(Array(128).fill(airFingerprint()), [], [], ps);
    const opening: BlockWorld = { ...tinyWorld(), worldId, epoch, eventCursor: 1, volume: rules.volume,
      props: [], chunks: [], water: [], plants: old, fingerprint: hash(old) };
    const next = { ...opening, eventCursor: 1025, plants, fingerprint: hash(plants) };
    const final = { ...snapshot, tick: 3000, simMillis: 300000, revision: 3001, eventCursor: 1025,
      blocks: { revision: 1025, fingerprint: next.fingerprint } };
    const session = privateSession();
    const pages: number[] = [];
    const client = new ObserverClient("", async url => {
      const q = new URL(String(url), "http://localhost").searchParams;
      const after = Number(q.get("after"));
      const page = events.slice(after - 1, after - 1 + Number(q.get("limit")));
      const cursor = after + page.length;
      pages.push(page.length);
      return Response.json({ worldId, events: page, cursor, hasMore: cursor < 1025 });
    });
    const socket: WebSocketLike = { readyState: 1, onopen: null, onclose: null, onmessage: null, onerror: null, close() {}, send() {} };
    const transport = new WsTransport({ worldId, url: "ws://localhost", createSocket: () => socket,
      resumeParams: () => ({}), source: client });
    const driver = new StreamDriver(transport);
    const sync = new BlockSync({ worldId, rules, changeOf: blocksChangedOf(rules),
      source: { blocks: async () => opening }, verify: async w => BlockStore.fromFull(w, rules) });
    sync.attach(driver);
    const published: BlockPublication[] = [];
    sync.subscribe({ publish: p => published.push(p) });
    driver.receive(hello, 0);
    driver.receive({ type: "snapshot", snapshot: { ...snapshot, blocks: { revision: 0, fingerprint: opening.fingerprint } } }, 0);
    await sync.reload();
    expect(sync.store!.plants).toHaveLength(32768);
    const extra = blocksChangedOf(rules)(part(0, [stem(0)], [], 1))!;
    expect(() => sync.store!.applyChange(extra, 2)).toThrow(/too many active/i);
    const oversized = new PlantBatch();
    for (const e of events.slice(0, 512)) oversized.push(e);
    expect(() => oversized.push(part(512, [old[0]!], [], 1024))).toThrow(/oversized/i);
    published.length = 0;
    transport.start();
    socket.onmessage!({ data: JSON.stringify(hello) });
    for (const event of events) {
      const m = { type: "event", event };
      session.receive(m);
      socket.onmessage!({ data: JSON.stringify(m) });
    }
    expect(transport.status.state).toBe("paused");
    expect(transport.pump(1)).toEqual([]);
    driver.receive(hello, 1);
    driver.receive({ type: "snapshot", snapshot: final }, 1);
    expect(published).toHaveLength(0);
    session.receive({ ...frame, tick: 3000, eventCursor: 1025 });
    session.receive({ type: "snapshot", snapshot: final });
    expect(session.drain()).toHaveLength(1025);
    await new Promise(resolve => setTimeout(resolve, 0));
    expect(pages.reduce((a, b) => a + b, 0)).toBe(1024);
    expect(published).toHaveLength(1);
    const incremental = sync.store!;
    const fresh = BlockStore.fromFull(mergePartial(opening, next), rules);
    expect(incremental.fingerprint).toBe(fresh.fingerprint);
    for (const p of [plants[0]!, plants[32767]!]) {
      expect(incremental.plant(p.ownerId)).toEqual(p);
      expect(incremental.plantAt(p.support)).toEqual(fresh.plantAt(p.support));
    }
    expect(incremental.plant(old[0]!.ownerId)).toBeUndefined();
    transport.stop();
  }, 30000);
});

it("accepts a single paid eat upsert, of a named or a wild plant, only after the vegetation batch", () => {
  const batch = new PlantBatch();
  const berry = { ...stem(0), ownerId: "ent_000010" };
  const eat = part(0, [berry], [], 1);
  if (eat.payload.type !== "blocks_changed") throw Error("expected plant edit");
  eat.payload.cause = "eat";
  eat.seq = 4;
  const first = part(0, [berry], []);
  expect(batch.push(first)).toBeUndefined();
  expect(() => batch.push(eat)).toThrow();
  batch.reset();
  batch.push(first);
  const last = part(1, [stem(1)], []);
  expect(batch.push(last)).toEqual([first, last]);
  expect(batch.push(parse("WorldEvent", eat))).toEqual([eat]);
  const p = eat.payload;
  const wild = parse("WorldEvent", { ...eat, payload: { ...p, plants: { ...p.plants!, upserts: [stem(1)] } } });
  expect(new PlantBatch().push(wild)).toEqual([wild]);
  for (const changes of [
    { plants: undefined },
    { plants: { ...p.plants, upserts: [berry, stem(1)] } },
    { plants: { ...p.plants, upserts: [], removed: [berry.ownerId] } },
    { chunks: [{ c: 0, fingerprint: "0123456789abcdef" }] },
    { water: { bodies: [], removed: ["wb_pool"] } },
  ]) {
    const bad = parse("WorldEvent", JSON.parse(JSON.stringify({ ...eat, payload: { ...p, ...changes } })));
    expect(() => new PlantBatch().push(bad)).toThrow();
  }
});
