import { readFileSync } from "node:fs";
import { CHUNK_SIZE, parse, type BlocksChangedEvent, type InventoryChangedEvent, type StreamMessage, type WorldEvent } from "@symbios/contracts";
import { WorldEventFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { REGION_CHUNKS } from "../blocks/mesher.ts";
import { BOOKMARKS } from "../render/camera.ts";
import { CodecBlocks, EDIT_STREAMS, editStreams, expectationOf, STREAMS_DIR } from "../tools/edit-streams.ts";
import { islandBlocks } from "./island-export.ts";

const lines = (name: string): string[] => readFileSync(new URL(`${name}.jsonl`, STREAMS_DIR), "utf8").trim().split("\n");
const expectations = JSON.parse(readFileSync(new URL("expectations.json", STREAMS_DIR), "utf8")) as Record<string, unknown>;

describe("recorded dig-a-hole and build-a-wall streams", () => {
  const { world, rules, store, ground } = islandBlocks();
  const base = lines("island-walk");
  const streams = editStreams(world, rules, base);
  const messages = (name: (typeof EDIT_STREAMS)[number]): StreamMessage[] => streams[name].map((l) => parse("StreamMessage", JSON.parse(l)));
  const events = (name: (typeof EDIT_STREAMS)[number]): WorldEvent[] => messages(name).flatMap((m) => (m.type === "event" ? [m.event] : []));
  const changesOf = (name: (typeof EDIT_STREAMS)[number]) =>
    events(name).flatMap((e) => (e.payload.type === "blocks_changed" ? [e.payload as BlocksChangedEvent] : []));
  const v = world.volume;
  const home = BOOKMARKS.home!.target;
  const homeCell = { x: (home[0] - v.origin.x) / v.blockMeters, z: (home[2] - v.origin.z) / v.blockMeters };
  const slug = (pos: { x: number; y: number; z: number }) => store.materials[store.materialAt(pos)]!;

  it("the committed dig-a-hole and build-a-wall streams equal the generator's output", () => {
    for (const name of EDIT_STREAMS) {
      expect(lines(name).map((l) => JSON.parse(l) as unknown), name).toEqual(streams[name].map((l) => JSON.parse(l) as unknown));
      expect(expectations[name], `${name} expectation`).toEqual(expectationOf(name, streams[name]));
    }
  });

  it("reuse island-walk's hello and snapshot, then commit each edit as blocks_changed and inventory_changed from seq 42, ending on a heartbeat", () => {
    for (const name of EDIT_STREAMS) {
      const msgs = messages(name);
      expect(streams[name].slice(0, 2), name).toEqual(base.slice(0, 2));
      const snapshot = msgs[1]!.type === "snapshot" ? msgs[1]!.snapshot : undefined;
      expect(snapshot?.eventCursor).toBe(41);
      const evs = events(name);
      expect(evs.map((e) => e.seq)).toEqual([42, 43, 44, 45, 46, 47, 48, 49]);
      for (let k = 0; k < evs.length; k += 2) {
        const [change, inventory] = [evs[k]!, evs[k + 1]!];
        expect([change.payload.type, inventory.payload.type]).toEqual(["blocks_changed", "inventory_changed"]);
        expect(change.actorId).toBe("ent_000001");
        expect(change.subjectIds).toContain("ent_000001");
        expect(change.correlationId).toMatch(/^cmd_/);
        expect(inventory.correlationId).toBe(change.correlationId);
        expect(inventory.tick).toBe(change.tick);
        expect((inventory.payload as InventoryChangedEvent).entityId).toBe("ent_000001");
      }
      // Never silent for longer than a heartbeat interval, so a replay stays live.
      const ticks = msgs.slice(1).map((m) => (m.type === "snapshot" ? m.snapshot.tick : m.type === "event" ? m.event.tick : m.type === "heartbeat" ? m.tick : -1));
      for (let i = 1; i < ticks.length; i++) expect(ticks[i]! - ticks[i - 1]!).toBeLessThanOrEqual(20);
      const last = msgs.at(-1)!;
      expect(last.type).toBe("heartbeat");
      if (last.type === "heartbeat") expect([last.revision, last.eventCursor, last.blocks.revision]).toEqual([snapshot!.revision, 49, 48]);
    }
  });

  it("dig-a-hole digs a 2 x 2 of exposed dry tops near the home bookmark, under no snapshot pose", () => {
    const changes = changesOf("dig-a-hole");
    expect(changes.map((c) => c.cause)).toEqual(["dig", "dig", "dig", "dig"]);
    const cells = changes.map((c) => {
      expect(c.changes).toHaveLength(1);
      expect(c.chunks).toHaveLength(1);
      return c.changes[0]!;
    });
    const xs = [...new Set(cells.map((c) => c.b.x))].sort();
    const zs = [...new Set(cells.map((c) => c.b.z))].sort();
    expect([xs.length, zs.length, xs[1]! - xs[0]!, zs[1]! - zs[0]!]).toEqual([2, 2, 1, 1]);
    expect(new Set(cells.map((c) => c.b.y)).size).toBe(1);
    for (const c of cells) {
      expect([c.to, c.wet]).toEqual(["air", false]);
      expect(c.from).toBe(slug(c.b));
      expect(rules.materials.find((m) => m.slug === c.from)?.diggable).toBe(true);
      // The column's exposed top, dry.
      expect(slug({ ...c.b, y: c.b.y + 1 })).toBe("air");
      expect(store.wetAt(c.b)).toBe(false);
      expect(ground.exterior(v.origin.x + (c.b.x + 0.5) * v.blockMeters, v.origin.z + (c.b.z + 0.5) * v.blockMeters)?.block).toEqual(c.b);
    }
    // Near home: the square is centred on the home bookmark's column.
    expect(Math.hypot(xs[0]! + 1 - homeCell.x, zs[0]! + 1 - homeCell.z)).toBeLessThan(4);
    // No snapshot entity stands in, or beside, the hole.
    const snapshot = messages("dig-a-hole")[1]!;
    if (snapshot.type !== "snapshot") throw new Error("line 2 is not a snapshot");
    for (const e of snapshot.snapshot.entities) {
      const bx = Math.floor((e.transform.position.x - v.origin.x) / v.blockMeters);
      const bz = Math.floor((e.transform.position.z - v.origin.z) / v.blockMeters);
      expect(bx >= xs[0]! - 2 && bx <= xs[1]! + 2 && bz >= zs[0]! - 2 && bz <= zs[1]! + 2, e.id).toBe(false);
    }
  });

  it("build-a-wall builds one cobble block in each chunk around the render-region corner nearest the home bookmark", () => {
    const changes = changesOf("build-a-wall");
    expect(changes.map((c) => c.cause)).toEqual(["build", "build", "build", "build"]);
    const region = REGION_CHUNKS * CHUNK_SIZE;
    const corner = { x: Math.round(homeCell.x / region) * region, z: Math.round(homeCell.z / region) * region };
    const cells = changes.map((c) => c.changes[0]!);
    expect(cells.map((c) => [c.b.x, c.b.z])).toEqual([[corner.x - 1, corner.z - 1], [corner.x, corner.z - 1], [corner.x - 1, corner.z], [corner.x, corner.z]]);
    expect(new Set(changes.map((c) => c.chunks[0]!.c)).size).toBe(4);
    for (const c of cells) {
      expect([c.from, c.to, c.wet]).toEqual(["air", "cobble", false]);
      // On the column's exposed dry top.
      const below = { ...c.b, y: c.b.y - 1 };
      expect(ground.exterior(v.origin.x + (c.b.x + 0.5) * v.blockMeters, v.origin.z + (c.b.z + 0.5) * v.blockMeters)?.block).toEqual(below);
      expect(store.wetAt(below)).toBe(false);
    }
    const inventory = events("build-a-wall").flatMap((e) => (e.payload.type === "inventory_changed" ? [e.payload as InventoryChangedEvent] : []));
    expect(inventory.map((i) => [i.itemType, i.delta, i.quantityAfter])).toEqual([["block.cobble", -1, 3], ["block.cobble", -1, 2], ["block.cobble", -1, 1], ["block.cobble", -1, 0]]);
  });

  it("stamps a chunk with the shared codec as the runtime does: Go's staged dig", () => {
    const dig = WorldEventFixtures["blocks-changed-dig"]!.payload as BlocksChangedEvent;
    const blocks = new CodecBlocks(world);
    const cell = dig.changes[0]!;
    expect(blocks.material(cell.b)).toBe(cell.from);
    blocks.write(cell.b, cell.to);
    expect(blocks.chunkFingerprint(dig.chunks[0]!.c)).toBe(dig.chunks[0]!.fingerprint);
    // Untouched, the world hashes to the export's fingerprint.
    expect(new CodecBlocks(world).worldFingerprint()).toBe(world.fingerprint);
  });
});
