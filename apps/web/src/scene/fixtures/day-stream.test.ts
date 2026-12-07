import { parse } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import island from "../../../../../assets/source/terrain/island.terrain.ts";
import { clipForActivity } from "../render/creature.ts";
import { StreamDriver } from "../stream/driver.ts";
import { ReplayTransport } from "../stream/replay.ts";
import { heightAt, rampIndex } from "../terrain/terrain-data.ts";
import { DayStream } from "./day-stream.ts";

const terrain = island.build();
const ramps = rampIndex(terrain);
const day = new DayStream(terrain);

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
    expect(d.store.entities.has("ent_000032")).toBe(true); // the planted carrot
  });

  it("every pose stands on the shared terrain", () => {
    for (const m of day.messages)
      if (m.type === "delta")
        for (const p of m.delta.poses ?? []) {
          const q = p.transform.position;
          expect(heightAt(terrain, q.x, q.z, ramps)).toBeCloseTo(q.y, 5);
        }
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
});
