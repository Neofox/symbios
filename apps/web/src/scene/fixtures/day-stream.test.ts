import { readFileSync } from "node:fs";
import { parse } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { clipForActivity } from "../render/creature.ts";
import { StreamDriver } from "../stream/driver.ts";
import { ReplayTransport } from "../stream/replay.ts";
import { DayStream } from "./day-stream.ts";
import { islandBlocks } from "./island-export.ts";

const day = new DayStream();

function replay(msgs = day.messages) {
  const t = new ReplayTransport(msgs, { history: day.history, rate: 50 });
  const d = new StreamDriver(t);
  for (let wall = 0; !t.done && wall < 10_000_000; wall += 50) for (const m of t.pump(wall)) d.receive(m, wall);
  return d;
}

describe("synthetic day stream", () => {
  it("every message validates against the contracts", () => {
    expect(day.messages.length).toBeGreaterThan(1000);
    for (const m of day.messages) parse("StreamMessage", m);
  });

  it("replays through StreamTracker with no resync, gap or backfill", () => {
    const d = replay();
    expect(d.info.resyncCount).toBe(0);
    expect(d.info.backfillCount).toBe(0);
    expect(d.info.phase).toBe("live");
    expect(d.decisions.filter((x) => x.action === "resync" || x.action === "fatal")).toEqual([]);
    expect(d.store.entities.get("ent_000002")?.assetId).toBe("flora.carrot"); // the planted carrot
    expect(d.store.entities.get("ent_000032")?.assetId).toBe("furniture.door"); // the opening door, untouched
  });

  it("every pose, action target and planted entity stands on block support at its own elevation", () => {
    // supportBelow at the pose's Y, not the column's exterior: a creature under a bridge stands on
    // the ground below it. A top exactly at the probe counts.
    const { ground } = islandBlocks();
    const off: string[] = [];
    const check = (what: string, q: { x: number; y: number; z: number }) => {
      const top = ground.supportBelow(q.x, q.y, q.z)?.topY;
      if (top === undefined || Math.abs(top - q.y) > 1e-9) off.push(`${what} at (${q.x}, ${q.y}, ${q.z}): support ${top}`);
    };
    let poses = 0;
    for (const m of day.messages) {
      if (m.type === "delta")
        for (const p of m.delta.poses ?? []) {
          poses++;
          check(`pose ${p.entityId}`, p.transform.position);
          if (p.activity?.targetPosition) check(`${p.activity.kind} target`, p.activity.targetPosition);
        }
      if (m.type === "event" && m.event.payload.type === "entity_created") check(`created ${m.event.payload.entityId}`, m.event.payload.transform.position);
    }
    expect(poses).toBeGreaterThan(1000);
    expect(off.slice(0, 12), `${off.length} positions off their block support`).toEqual([]);
  });

  it("keeps the sprout's walking footprint clear of the potting bench", () => {
    const manifest = parse("AssetManifest", JSON.parse(readFileSync(new URL("../../../../../assets/runtime/manifest.json", import.meta.url), "utf8")));
    const bench = islandBlocks().world.props.find(p => p.assetId === "prop.potting_bench")!;
    const bounds = manifest.assets.find(a => a.assetId === bench.assetId)!.boundsMeters;
    const feet = manifest.assets.find(a => a.assetId === "creature.prototype")!.footprint;
    const clearance = Math.hypot(feet.width, feet.depth) * islandManifest.blocks.volume.blockMeters / 2;
    const yaw = bench.rotation * Math.PI / 2;
    let nearest = Infinity;
    for (const m of day.messages) {
      if (m.type !== "delta") continue;
      for (const p of m.delta.poses ?? []) {
        if (p.entityId !== "ent_000001") continue;
        const dx = p.transform.position.x - bench.x;
        const dz = p.transform.position.z - bench.z;
        const x = dx * Math.cos(yaw) - dz * Math.sin(yaw);
        const z = dx * Math.sin(yaw) + dz * Math.cos(yaw);
        nearest = Math.min(nearest, Math.hypot(
          Math.max(bounds.min.x - x, 0, x - bounds.max.x),
          Math.max(bounds.min.z - z, 0, z - bounds.max.z),
        ));
      }
    }
    expect(nearest).toBeGreaterThan(clearance);
  });

  it("covers the four required transitions and a full day/night cycle", () => {
    const clips = new Set<string>();
    const kinds = new Set<string>();
    const tods: number[] = [];
    let asleep = true;
    for (const m of day.messages) {
      if (m.type !== "delta") continue;
      for (const u of m.delta.upserts ?? []) if (u.creature) asleep = u.creature.asleep;
      for (const p of m.delta.poses ?? []) {
        clips.add(clipForActivity(p.activity, p.speedMetersPerSecond, asleep));
        if (p.activity) kinds.add(`${p.activity.kind}/${p.activity.phase}`);
      }
      if (m.delta.environment) tods.push(m.delta.environment.timeOfDay);
    }
    for (const c of ["idle", "walk", "gather", "sleep"]) expect(clips, c).toContain(c);
    for (const k of ["water/perform", "eat/perform", "drink/perform", "rest/perform", "plant/perform", "inspect/perform"]) expect(kinds, k).toContain(k);
    expect(Math.max(...tods)).toBeGreaterThan(0.95);
    expect(tods.some((t) => t > 0.45 && t < 0.55)).toBe(true);
    expect(tods.some((t) => t > 0.0 && t < 0.2)).toBe(true);
  });

  it("can seek: a mid-day snapshot validates and the rest replays cleanly", () => {
    const first = day.messages[1]!;
    if (first.type !== "snapshot") throw new Error("expected snapshot");
    const at = first.snapshot.simMillis + 300_000;
    const snap = day.snapshotAt(at);
    parse("WorldSnapshot", snap);
    const d = replay(day.from(at));
    expect(d.info.resyncCount).toBe(0);
    expect(d.store.revision).toBe(replay().store.revision);
  });

  it("recovers from a dropped socket with skipped messages in one resync (snapshot built at send time)", () => {
    let transport: ReplayTransport;
    transport = new ReplayTransport(day.messages, {
      history: day.history,
      latencyMillis: 120,
      resyncSnapshot: () => day.snapshotAt(transport.simAt(wall)),
    });
    const d = new StreamDriver(transport);
    let wall = 0;
    const run = (until: number) => {
      for (; wall < until; wall += 16) {
        for (const m of transport.pump(wall)) d.receive(m, wall);
        d.tick(wall);
      }
    };
    run(60_000);
    transport.disconnect(wall);
    d.disconnected("socket closed");
    run(66_000);
    transport.reconnect(wall, d.resumeParams(), true);
    run(90_000);
    expect(d.info.phase).toBe("live");
    expect(d.info.resyncCount).toBeLessThanOrEqual(1);
    expect(d.decisions.slice(-40).filter((x) => x.action === "resync")).toEqual([]);
    // The store caught up with the server clock, not with the moment of the drop.
    expect(d.store.simMillis).toBeGreaterThan(day.snapshotAt(transport.simAt(66_000)).simMillis);
  });
});
