import { readFileSync } from "node:fs";
import { parse, type StreamMessage, type WorldSnapshot } from "@symbios/contracts";
import { EntityFixtures, streamFixtures, WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { StreamDriver } from "./driver.ts";
import { PoseInterpolator, defaultInterpolatorOptions } from "./interpolation.ts";
import { ReplayTransport } from "./replay.ts";

const expectations = JSON.parse(
  readFileSync(new URL("../../../../../contracts/v1/fixtures/streams/expectations.json", import.meta.url), "utf8"),
) as Record<string, { result: string; line?: number; reason?: string; finalRevision?: number; finalEventCursor?: number }>;

const CREATURE = "ent_000001";
const FRAME = 1000 / 60;

interface Frame {
  wall: number;
  x: number;
  y: number;
  z: number;
  phase: string;
}

/** Plays a stream through transport → driver → interpolator at 60 fps, like the renderer does. */
function play(messages: readonly StreamMessage[], opts: { seconds: number; resyncSnapshot?: (attempt: number) => WorldSnapshot | undefined }) {
  const transport = new ReplayTransport(messages, {
    resyncSnapshot: opts.resyncSnapshot ? (_r, n) => opts.resyncSnapshot!(n) : undefined,
    latencyMillis: 120,
  });
  const driver = new StreamDriver(transport);
  const interp = new PoseInterpolator();
  const received: { line: number; action: string }[] = [];
  driver.addListener({
    hello: () => interp.onHello(),
    snapshot: (s, w) => interp.onSnapshot(s, w),
    delta: (d, w) => interp.onDelta(d, w),
    heartbeat: (t, w) => interp.onHeartbeat(t, w),
  });
  const frames: Frame[] = [];
  let line = 0;
  const wall0 = 10_000;
  for (let wall = wall0; wall < wall0 + opts.seconds * 1000; wall += FRAME) {
    for (const m of transport.pump(wall)) {
      const action = driver.receive(m, wall);
      received.push({ line: ++line, action: action.kind });
    }
    driver.tick(wall);
    const phase = driver.info.phase;
    interp.setFrozen(phase !== "live");
    interp.update(wall, FRAME);
    const v = interp.visuals.get(CREATURE);
    if (v) frames.push({ wall, x: v.x, y: v.y, z: v.z, phase });
  }
  return { driver, interp, frames, received };
}

function maxStep(frames: Frame[]): number {
  let m = 0;
  for (let i = 1; i < frames.length; i++) {
    const a = frames[i - 1]!;
    const b = frames[i]!;
    m = Math.max(m, Math.hypot(b.x - a.x, b.y - a.y, b.z - a.z));
  }
  return m;
}

/** Largest per-frame move the speed cap allows for the fixtures' speeds (≤ 1.4 m/s). */
const CAP_PER_FRAME =
  (Math.max(defaultInterpolatorOptions.minCorrectionSpeed, 1.4 * defaultInterpolatorOptions.correctionSpeedFactor) * FRAME) / 1000 + 1e-9;

describe("fixture streams through StreamDriver", () => {
  it("every fixture message validates", () => {
    for (const [name, msgs] of Object.entries(streamFixtures)) {
      for (const m of msgs) expect(() => parse("StreamMessage", m), name).not.toThrow();
    }
  });

  it("retains a bounded decision tail during a long-running connection", () => {
    const msgs = streamFixtures["island-walk"]!;
    const driver = new StreamDriver(new ReplayTransport(msgs));
    for (const msg of msgs) driver.receive(msg, 0);
    const heartbeat = msgs.find((msg) => msg.type === "heartbeat")!;
    for (let i = 0; i < 10_000; i++) driver.receive(heartbeat, i);
    expect(driver.decisions.length).toBeLessThan(10_000);
    expect(driver.decisions.slice(-40)).toHaveLength(40);
    expect(driver.decisions.every((d) => d.type === "heartbeat")).toBe(true);
  });

  it("island-walk reaches the expected cursors with no resync", () => {
    const exp = expectations["island-walk"]!;
    const { driver, received } = play(streamFixtures["island-walk"]!, { seconds: 25 });
    expect(received.map((r) => r.action)).not.toContain("resync");
    expect(driver.info.revision).toBe(exp.finalRevision);
    expect(driver.info.eventCursor).toBe(exp.finalEventCursor);
    expect(driver.store.revision).toBe(exp.finalRevision);
    // The completing upsert clears the activity.
    expect(driver.store.entities.get(CREATURE)?.activity).toBeUndefined();
  });

  it("island-walk never teleports: the coalesced 5.8 s jump is caught up at a capped speed", () => {
    const { frames } = play(streamFixtures["island-walk"]!, { seconds: 25 });
    expect(maxStep(frames)).toBeLessThanOrEqual(CAP_PER_FRAME);
    const last = frames[frames.length - 1]!;
    expect(last.x).toBeCloseTo(13.75, 3);
    expect(last.y).toBeCloseTo(3, 3);
    expect(last.z).toBeCloseTo(5.25, 3);
  });

  for (const name of ["revision-gap", "epoch-change"] as const) {
    it(`${name}: resyncs at the expected line, holds the r101 pose and does not extrapolate`, () => {
      const exp = expectations[name]!;
      const { driver, frames, received } = play(streamFixtures[name]!, { seconds: 4 });
      const firstResync = received.find((r) => r.action === "resync");
      expect(firstResync?.line).toBe(exp.line);
      expect(driver.info.phase).toBe("resyncing");
      expect(driver.info.detail).toBe(exp.reason);
      // The delta after the gap was not applied.
      expect(driver.store.revision).toBe(101);
      const r101 = { x: 0.62, y: 6.5, z: 2.66 };
      const last = frames[frames.length - 1]!;
      expect(last.x).toBeCloseTo(r101.x, 6);
      expect(last.z).toBeCloseTo(r101.z, 6);
      // Hold: the final second shows no motion at all.
      const tail = frames.filter((f) => f.wall > last.wall - 1000);
      expect(maxStep(tail)).toBe(0);
    });

    it(`${name}: the resync snapshot blends back instead of popping`, () => {
      const base = WorldSnapshotFixtures["island-midmorning"]!;
      const hello = streamFixtures[name]!.filter((m) => m.type === "hello").at(-1)!;
      const epoch = hello.type === "hello" ? hello.epoch : base.epoch;
      const snap: WorldSnapshot = { ...structuredClone(base), epoch, revision: 110, tick: 36010, simMillis: 3601000 };
      parse("WorldSnapshot", snap);
      const { driver, frames } = play(streamFixtures[name]!, { seconds: 5, resyncSnapshot: () => snap });
      expect(driver.info.phase).toBe("live");
      expect(driver.info.epoch).toBe(epoch);
      expect(driver.store.revision).toBe(110);
      expect(maxStep(frames)).toBeLessThanOrEqual(CAP_PER_FRAME);
      const last = frames[frames.length - 1]!;
      expect(last.x).toBeCloseTo(0.5, 6);
      expect(last.z).toBeCloseTo(2.5, 6);
    });
  }

  it("a dropped connection holds poses, then resumes with deltas on the same epoch", () => {
    const msgs = streamFixtures["island-walk"]!;
    const transport = new ReplayTransport(msgs);
    const driver = new StreamDriver(transport);
    const interp = new PoseInterpolator();
    driver.addListener({ hello: () => interp.onHello(), snapshot: (s, w) => interp.onSnapshot(s, w), delta: (d, w) => interp.onDelta(d, w) });
    let wall = 0;
    const step = (until: number) => {
      for (; wall < until; wall += FRAME) {
        for (const m of transport.pump(wall)) driver.receive(m, wall);
        driver.tick(wall);
        interp.setFrozen(driver.info.phase !== "live");
        interp.update(wall, FRAME);
      }
    };
    step(300);
    expect(driver.info.revision).toBe(102);
    transport.disconnect(wall);
    driver.disconnected("socket closed");
    const held = { ...interp.visuals.get(CREATURE)! };
    step(3000);
    const v = interp.visuals.get(CREATURE)!;
    expect(driver.info.phase).toBe("disconnected");
    // Catch-up toward the last received sample is allowed; nothing beyond it.
    expect(v.x).toBeCloseTo(6.74, 6);
    expect(v.x).toBeGreaterThanOrEqual(held.x);
    transport.reconnect(wall, driver.resumeParams(), false);
    step(25_000);
    expect(driver.info.revision).toBe(105);
    expect(driver.info.resyncCount).toBe(0);
    expect(driver.decisions.filter((d) => d.type === "hello").map((d) => d.action)).toEqual(["apply", "apply"]);
  });

  it("tells its connection listeners, once, when a silent connection goes stale", () => {
    const msgs = streamFixtures["island-walk"]!;
    const driver = new StreamDriver(new ReplayTransport(msgs));
    const seen: { phase: string; detail: string }[] = [];
    driver.addListener({ connection: (info) => seen.push({ phase: info.phase, detail: info.detail }) });
    driver.receive(msgs[0]!, 0); // hello: heartbeat every 2000 ms
    driver.receive(msgs[1]!, 0); // snapshot: live
    seen.length = 0;
    driver.tick(5000); // 2.5 heartbeats, not more
    expect(seen).toEqual([]);
    driver.tick(5001);
    driver.tick(6000);
    expect(driver.info.phase).toBe("stale");
    expect(seen).toEqual([{ phase: "stale", detail: "no message for 5000 ms" }]);
  });
});

it("resyncs workshop jobs after a revision gap, collects by full upsert, and drops the prior epoch", () => {
  const base = WorldSnapshotFixtures["island-midmorning"]!;
  const driver = new StreamDriver(new ReplayTransport([]));
  const send = (m: StreamMessage) => driver.receive(parse("StreamMessage", m), 0);
  const kiln = EntityFixtures["ready-kiln"]!;
  const running = structuredClone(kiln);
  running.job!.state = "running";
  const opening = { ...base, tick: 629, simMillis: 62900, entities: [running] };
  send({ type: "snapshot", snapshot: opening });
  const ready = { ...opening, tick: 630, simMillis: 63000, revision: base.revision + 2, entities: [kiln] };
  const delta = { worldId: base.worldId, epoch: base.epoch, baseRevision: ready.revision - 1, revision: ready.revision,
    tick: ready.tick, simMillis: ready.simMillis, upserts: [kiln] };
  expect(send({ type: "delta", delta }).kind).toBe("resync");
  expect(driver.store.entities.get(kiln.id)).toEqual(running);
  send({ type: "snapshot", snapshot: ready });
  const reconnected = driver.store;
  const fresh = new StreamDriver(new ReplayTransport([])).store;
  fresh.applySnapshot(ready);
  expect(reconnected).toEqual(fresh);
  const idle = structuredClone(kiln);
  delete idle.job;
  send({ type: "delta", delta: { ...delta, baseRevision: ready.revision, revision: ready.revision + 1,
    tick: 640, simMillis: 64000, upserts: [idle] } });
  expect(driver.store.entities.get(kiln.id)).toEqual(idle);
  const epoch = "ep_restarted";
  const hello = streamFixtures["island-walk"]!.find(m => m.type === "hello")!;
  send({ ...hello, epoch, resume: "snapshot" });
  send({ type: "snapshot", snapshot: { ...base, epoch, revision: 0, eventCursor: 1 } });
  expect(driver.store.entities.has(kiln.id)).toBe(false);
});

it("samples tools with activities through pose-only updates, tool changes, stops and snapshots", () => {
  const interp = new PoseInterpolator();
  const base = WorldSnapshotFixtures["island-midmorning"]!;
  const idle = EntityFixtures["creature-with-inventory"]!;
  const spade = structuredClone(idle);
  spade.creature!.heldItem = "tool.spade";
  spade.activity = { commandId: "cmd_dig0spade", startedTick: 11, kind: "dig", phase: "perform", progress: 0.2 };
  const pick = structuredClone(spade);
  pick.creature!.heldItem = "tool.pick";
  pick.activity = { ...spade.activity, commandId: "cmd_dig0pick", startedTick: 13 };
  interp.onSnapshot({ ...base, tick: 10, simMillis: 1000, entities: [idle] }, 1000);
  const pose = { entityId: idle.id, transform: idle.transform, speedMetersPerSecond: 0 };
  const updates = [
    { upserts: [spade] },
    { poses: [{ ...pose, activity: { ...spade.activity, progress: 0.8 } }] },
    { upserts: [pick], poses: [{ ...pose, activity: pick.activity }] },
    { poses: [{ ...pose, activity: { ...pick.activity, progress: 0.8 } }] },
    { upserts: [idle], poses: [pose] },
  ];
  for (const [i, update] of updates.entries()) {
    const tick = 11 + i;
    const delta = parse("EntityDelta", { worldId: base.worldId, epoch: base.epoch, baseRevision: base.revision + i,
      revision: base.revision + i + 1, tick, simMillis: tick * 100, ...update });
    interp.onDelta(delta, delta.simMillis);
  }
  const sampled = (t: number) => {
    interp.update(t + interp.opts.delayMillis, 16);
    const v = interp.visuals.get(idle.id)!;
    return [v.activity?.commandId, v.activity?.progress, v.heldItem];
  };
  expect(sampled(1099)).toEqual([undefined, undefined, undefined]);
  expect(sampled(1100)).toEqual(["cmd_dig0spade", 0.2, "tool.spade"]);
  expect(sampled(1299)).toEqual(["cmd_dig0spade", 0.8, "tool.spade"]);
  expect(sampled(1300)).toEqual(["cmd_dig0pick", 0.2, "tool.pick"]);
  expect(sampled(1499)).toEqual(["cmd_dig0pick", 0.8, "tool.pick"]);
  expect(sampled(1500)).toEqual([undefined, undefined, undefined]);
  interp.onSnapshot({ ...base, tick: 16, simMillis: 1600, entities: [spade] }, 1600);
  expect(sampled(1600)).toEqual(["cmd_dig0spade", 0.2, "tool.spade"]);
});

it("replaces a paused lab pose immediately on attachment to an already running driver", () => {
  const first = streamFixtures["island-walk"]!.find(m => m.type === "snapshot")!.snapshot;
  const pose = new PoseInterpolator();
  pose.onSnapshot(first, 0);
  pose.update(0, FRAME);
  const entity = structuredClone(first.entities.find(e => e.id === CREATURE)!);
  entity.transform.position.x += 1;
  pose.switchLab(100, [entity], 50);
  pose.update(50, FRAME);
  expect(pose.visuals.get(CREATURE)?.x).toBe(entity.transform.position.x);
  expect(pose.visuals.size).toBe(1);
  expect(pose.renderTime).toBe(100);
});

it("holds a paused pose still: a seek leaves no walking speed behind", () => {
  const first = streamFixtures["island-walk"]!.find(m => m.type === "snapshot")!.snapshot;
  const pose = new PoseInterpolator();
  pose.onSnapshot(first, 0);
  pose.update(0, FRAME);
  const later = structuredClone(first);
  later.tick += 100;
  later.simMillis += 10_000;
  later.entities.find(e => e.id === CREATURE)!.transform.position.x += 3;
  pose.onSnapshot(later, 50);
  for (let i = 1; i < 10; i++) pose.update(50 + i * FRAME, FRAME);
  expect(pose.visuals.get(CREATURE)!.visualSpeed).toBeGreaterThan(1);
  // Paused, the lab draws with no time passing.
  pose.update(300, 0);
  const at = pose.visuals.get(CREATURE)!;
  expect(at.x).toBe(later.entities.find(e => e.id === CREATURE)!.transform.position.x);
  expect(at.visualSpeed).toBe(0);
});

it("tells a seek from the snapshots of a lab that plays", () => {
  const first = streamFixtures["island-walk"]!.find(m => m.type === "snapshot")!.snapshot;
  const pose = new PoseInterpolator();
  pose.onSnapshot(first, 0);
  const at = first.simMillis;
  // A playing lab answers each request with a snapshot, a tick or a few after the last one.
  for (const later of [0, 100, 400]) expect(pose.jumpsTo(at + later), String(later)).toBe(false);
  // Held on a tick for a while, the next tick still follows it.
  pose.update(30_000, FRAME);
  expect(pose.jumpsTo(at + 100)).toBe(false);
  for (const elsewhere of [-100, 10_000]) expect(pose.jumpsTo(at + elsewhere), String(elsewhere)).toBe(true);
});

describe("a walk over half-metre steps", () => {
  const base = WorldSnapshotFixtures["island-midmorning"]!;
  const body = base.entities.find((e) => e.id === CREATURE)!;
  /** One tick of a walk along x at 1.2 m/s, a step up at x = 1 and one at x = 2, and a stop at x = 2.4. */
  const at = (tick: number) => {
    const x = Math.min(2.4, tick * 0.12);
    return { position: { x, y: x < 1 ? 5 : x < 2 ? 5.5 : 6, z: 0 }, yaw: Math.PI / 2 };
  };
  const go = (tick: number, targetPosition?: { x: number; y: number; z: number }) => ({
    commandId: "cmd_walk0001", kind: "move_to" as const, phase: "approach" as const, progress: 0, startedTick: 1, ...(targetPosition ? { targetPosition } : {}),
  });
  function start() {
    const interp = new PoseInterpolator();
    interp.onSnapshot({ ...base, simMillis: 0, entities: [{ ...body, transform: at(0), activity: go(0) }] }, 0);
    let tick = 0;
    const to = (wall: number) => {
      for (; (tick + 1) * 100 <= wall; ) {
        tick++;
        const done = tick * 0.12 >= 2.4;
        interp.onDelta({ worldId: base.worldId, epoch: base.epoch, baseRevision: tick, revision: tick + 1, tick, simMillis: tick * 100,
          poses: [{ entityId: CREATURE, transform: at(tick), speedMetersPerSecond: done ? 0 : 1.2, ...(done ? {} : { activity: go(tick) }) }] }, tick * 100);
      }
      interp.update(wall, FRAME);
      return interp.visuals.get(CREATURE)!;
    };
    return { interp, to };
  }

  it("keeps its pace: the height a step adds takes only what the speed cap leaves", () => {
    const { to } = start();
    let last: { x: number; y: number } | undefined;
    for (let wall = 0; wall < 2600; wall += FRAME) {
      const { x, y } = to(wall);
      // Drawn 150 ms behind, from a standstill to the stop.
      if (last && wall > 300 && wall < 2050) {
        expect(((x - last.x) / FRAME) * 1000, `at ${x}`).toBeCloseTo(1.2, 3);
        expect(Math.hypot(x - last.x, y - last.y)).toBeLessThanOrEqual((2.4 * FRAME) / 1000 + 1e-9);
      }
      last = { x, y };
    }
    expect(last).toEqual({ x: 2.4, y: 6 });
  });

  it("does not run after a step when each tick comes as a snapshot, as in the lab", () => {
    const interp = new PoseInterpolator();
    let fastest = 0, tick = -1, behind = 0;
    for (let wall = 0; wall < 2600; wall += FRAME) {
      for (; (tick + 1) * 100 <= wall; tick++) interp.onSnapshot({ ...base, simMillis: (tick + 1) * 100, entities: [{ ...body, transform: at(tick + 1), activity: go(tick + 1) }] }, wall);
      interp.update(wall, FRAME);
      const v = interp.visuals.get(CREATURE)!;
      fastest = Math.max(fastest, v.visualSpeed);
      behind = Math.max(behind, at(tick).position.x - v.x);
    }
    expect(fastest).toBeLessThan(1.7); // above it the clip is a run
    expect(behind).toBeLessThan(0.121); // one tick's walk
    expect(interp.visuals.get(CREATURE)!.y).toBe(6);
  });

  it("knows the way ahead: the samples it has, then its heading while it is on its way", () => {
    const { interp, to } = start();
    for (let wall = 0; wall <= 1000; wall += FRAME) to(wall);
    const way = interp.way(CREATURE, 0.5);
    expect(way.length).toBeGreaterThan(1);
    expect(way.at(-1)!.x).toBeCloseTo(interp.tracks.get(CREATURE)!.latest()!.x + 0.5, 9);
    expect(way.every((p, i) => i === 0 || p.x > way[i - 1]!.x)).toBe(true);
    // Stopped, it goes nowhere.
    for (let wall = 1000; wall <= 2600; wall += FRAME) to(wall);
    expect(interp.way(CREATURE, 0.5)).toEqual([{ x: 2.4, z: 0 }]);
    expect(interp.way("ent_none", 0.5)).toEqual([]);
  });

  it("knows of an animal on its way only its heading, and only if it is told that it goes on", () => {
    const interp = new PoseInterpolator();
    interp.onSnapshot({ ...base, simMillis: 500, entities: [{ ...body, transform: { position: { x: 1, y: 6, z: 2 }, yaw: Math.PI / 2 } }] }, 0);
    expect(interp.way(CREATURE, 0.5)).toEqual([{ x: 1, z: 2 }]);
    expect(interp.way(CREATURE, 0.5, true).at(-1)!.x).toBeCloseTo(1.5, 9);
  });

  it("does not expect it past the place it goes to", () => {
    const interp = new PoseInterpolator();
    const e = { ...body, transform: at(5), activity: go(5, { x: 0.8, y: 5, z: 0 }) };
    interp.onSnapshot({ ...base, simMillis: 500, entities: [e] }, 0);
    expect(interp.way(CREATURE, 0.5).at(-1)!.x).toBeCloseTo(0.8, 9);
    // There, about to turn, it does not go on as it was heading.
    interp.onSnapshot({ ...base, simMillis: 550, entities: [{ ...e, activity: go(5, { x: 0.6, y: 5, z: 4 }) }] }, 50);
    expect(interp.way(CREATURE, 0.5).at(-1)!.x).toBeCloseTo(0.6, 9);
    // On a detour, away from it, the heading is all it knows.
    interp.onSnapshot({ ...base, simMillis: 600, entities: [{ ...e, activity: go(5, { x: -3, y: 5, z: 0 }) }] }, 100);
    expect(interp.way(CREATURE, 0.5).at(-1)!.x).toBeCloseTo(1.1, 9);
  });

  it("does not expect it past the object it goes to, which the action names without a place", () => {
    const interp = new PoseInterpolator();
    const object = { ...EntityFixtures["ready-kiln"]!, id: "ent_000050" };
    const e = { ...body, transform: at(5), activity: { ...go(5), targetEntityId: object.id } };
    const to = (x: number) => interp.onSnapshot({ ...base, simMillis: 500, entities: [e, { ...object, transform: { position: { x, y: 5, z: 0.3 }, yaw: 0 } }] }, 0);
    to(0.9);
    expect(interp.way(CREATURE, 0.5).at(-1)!.x).toBeCloseTo(0.9, 9);
    to(4);
    expect(interp.way(CREATURE, 0.5).at(-1)!.x).toBeCloseTo(1.1, 9);
    // One the stream does not show leaves only the heading.
    interp.onSnapshot({ ...base, simMillis: 500, entities: [e] }, 0);
    expect(interp.way(CREATURE, 0.5).at(-1)!.x).toBeCloseTo(1.1, 9);
  });
});
