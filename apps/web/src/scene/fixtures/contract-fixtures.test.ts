import type { BlockSummary, StreamMessage, Vec3 } from "@symbios/contracts";
import { WorldSnapshotFixtures, streamFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { islandBlocks } from "./island-export.ts";

// The contract fixtures drive the viewer's interpolation and recovery tests against the island's
// block export, so they must describe that world: the export's blocks, and positions on its ground.
const STREAMS = ["island-walk", "revision-gap", "epoch-change"] as const;
const SNAPSHOT = "island-midmorning";

describe("contract fixtures on the island export", () => {
  const { world, ground } = islandBlocks();

  it("name the export in every block summary", () => {
    const summaries: [string, BlockSummary][] = [[SNAPSHOT, WorldSnapshotFixtures[SNAPSHOT]!.blocks]];
    for (const name of STREAMS)
      for (const m of streamFixtures[name]!) {
        const blocks = m.type === "snapshot" ? m.snapshot.blocks : m.type === "heartbeat" ? m.blocks : undefined;
        if (blocks) summaries.push([`${name} ${m.type}`, blocks]);
      }
    expect(summaries.length).toBeGreaterThan(STREAMS.length);
    expect(world.fingerprint).toBe("3e5df26d335c01ad");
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
});
