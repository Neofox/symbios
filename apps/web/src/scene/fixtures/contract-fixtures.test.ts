import type { BlockSummary, StreamMessage, Vec3 } from "@symbios/contracts";
import { WorldSnapshotFixtures, streamFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { blocksChangedOf } from "../blocks/events.ts";
import { BOOKMARKS } from "../render/camera.ts";
import { islandBlocks } from "./island-export.ts";

// The contract fixtures drive the viewer's interpolation and recovery tests against the island's
// block export, so they must describe that world: the export's blocks, and positions on its ground.
const STREAMS = ["island-walk", "revision-gap", "epoch-change", "dig-a-hole", "build-a-wall", "breach-the-lake"] as const;
/** The streams that record block edits; every other one leaves the export as it is. */
const EDITS = ["dig-a-hole", "build-a-wall", "breach-the-lake"] as const;
const SNAPSHOT = "island-midmorning";

describe("contract fixtures on the island export", () => {
  const { world, ground } = islandBlocks();

  it("name the export in every block summary before the first block edit", () => {
    const summaries: [string, BlockSummary][] = [[SNAPSHOT, WorldSnapshotFixtures[SNAPSHOT]!.blocks]];
    for (const name of STREAMS)
      for (const m of streamFixtures[name]!) {
        if (m.type === "event" && m.event.payload.type === "blocks_changed") break;
        const blocks = m.type === "snapshot" ? m.snapshot.blocks : m.type === "heartbeat" ? m.blocks : undefined;
        if (blocks) summaries.push([`${name} ${m.type}`, blocks]);
      }
    expect(summaries.length).toBeGreaterThan(STREAMS.length);
    expect(world.fingerprint).toBe("e4990e303d7b39b0");
    for (const [what, blocks] of summaries) expect(blocks, what).toEqual({ revision: 0, fingerprint: world.fingerprint });
  });

  it("stand every creature pose and snapshot entity on block support (a water entity on its body)", () => {
    // As the day stream's check: supportBelow at the position's Y, a top exactly at the probe.
    const off: string[] = [];
    let checked = 0;
    const check = (what: string, q: Vec3) => {
      checked++;
      const top = ground.supportBelow(q.x, q.y, q.z)?.topY;
      if (top === undefined || Math.abs(top - q.y) > 1e-9) off.push(`${what} at (${q.x}, ${q.y}, ${q.z}): support ${top}`);
    };
    // A water entity (the pond, a drink target) rests on its body's water, not on ground: the
    // block under its position is a water cell of a body, as the runtime's seed places it.
    const v = ground.store.volume;
    const onWater = (what: string, q: Vec3) => {
      checked++;
      const by = Math.round((q.y - v.origin.y) / v.blockMeters);
      const cell = { x: Math.floor((q.x - v.origin.x) / v.blockMeters), y: by - 1, z: Math.floor((q.z - v.origin.z) / v.blockMeters) };
      if (Math.abs(v.origin.y + by * v.blockMeters - q.y) > 1e-9 || ground.waterAtCell(cell) === undefined) off.push(`${what} at (${q.x}, ${q.y}, ${q.z}): not on a water body`);
    };
    const snapshotEntities = (name: string, entities: readonly { id: string; kind: string; transform: { position: Vec3 } }[]) => {
      for (const e of entities) (e.kind === "water" ? onWater : check)(`${name} ${e.kind} ${e.id}`, e.transform.position);
    };
    snapshotEntities(SNAPSHOT, WorldSnapshotFixtures[SNAPSHOT]!.entities);
    for (const name of STREAMS)
      for (const m of streamFixtures[name]! as readonly StreamMessage[]) {
        if (m.type === "snapshot") snapshotEntities(`${name} snapshot`, m.snapshot.entities);
        if (m.type === "delta") for (const p of m.delta.poses ?? []) check(`${name} pose ${p.entityId} r${m.delta.revision}`, p.transform.position);
        if (m.type === "event" && m.event.payload.type === "entity_created") check(`${name} created ${m.event.payload.entityId}`, m.event.payload.transform.position);
      }
    expect(checked).toBeGreaterThan(10);
    expect(off, `${off.length} of ${checked} positions off their block support`).toEqual([]);
  });

  it.each(EDITS.map((name) => ({ name })))("$name: its decoded blocks_changed events, applied onto the export, end at every later summary", ({ name }) => {
    const { store, rules } = islandBlocks();
    const decode = blocksChangedOf(rules);
    let mirror = store;
    let lastEdit = 0;
    let checked = 0;
    for (const m of streamFixtures[name]!) {
      if (m.type === "event") {
        const change = decode(m.event);
        if (change === undefined) continue;
        mirror = mirror.applyChange(change, m.event.seq).store;
        lastEdit = m.event.seq;
      }
      if (m.type === "heartbeat" && lastEdit > 0) {
        checked++;
        expect(m.blocks, `heartbeat at event ${m.eventCursor}`).toEqual({ revision: lastEdit, fingerprint: mirror.fingerprint });
      }
    }
    expect(checked).toBeGreaterThan(0);
    const last = streamFixtures[name]!.at(-1)!;
    expect(last.type).toBe("heartbeat");
    // The final heartbeat: the post-edit world, at the last blocks_changed seq.
    if (last.type === "heartbeat") expect(last.blocks).toEqual({ revision: lastEdit, fingerprint: mirror.fingerprint });
    expect(mirror.fingerprint).not.toBe(store.fingerprint);
  });

  it("the glade bookmark targets the moss surface", () => {
    const [x, y, z] = BOOKMARKS.glade!.target;
    expect(ground.exterior(x, z)?.topY).toBe(y);
  });

  it("the breach bookmark looks at breach-the-lake's dug cell", () => {
    const v = world.volume;
    const dug = streamFixtures["breach-the-lake"]!.flatMap((m) =>
      m.type === "event" && m.event.payload.type === "blocks_changed" && m.event.payload.cause === "dig" ? m.event.payload.changes.map((c) => c.b) : [],
    );
    expect(dug).toEqual([{ x: 393, y: 26, z: 168 }]);
    const at = dug[0]!;
    expect(BOOKMARKS.breach?.target).toEqual([v.origin.x + at.x * v.blockMeters, v.origin.y + at.y * v.blockMeters, v.origin.z + at.z * v.blockMeters]);
    expect(BOOKMARKS.breach?.target).toEqual([68.5, 5, -44]);
  });
});
