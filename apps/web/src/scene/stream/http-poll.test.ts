import { parse, type BlockWorld, type WorldEvent, type WorldSnapshot } from "@symbios/contracts";
import { WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { ObserverHttpError, ObserverProtocolError, type BlocksExpectation } from "../../observer.ts";
import type { BlockPublication } from "../blocks/sync.ts";
import { Authority, tinyRules } from "../blocks/test-authority.ts";
import { HttpPollTransport, liveSession } from "./http-poll.ts";

const EPOCH = "ep_01jf8yzz7q3m2w4k6t8v0b2n4p";
const EPOCH_2 = "ep_01jf8yzz7q3m2w4k6t8v0b2n4q";
const WORLD = "wld_tiny";
const base: WorldSnapshot = WorldSnapshotFixtures["island-midmorning"]!;
const POLL = 700;
const flush = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

function event(seq: number): WorldEvent {
  return {
    seq,
    worldId: WORLD,
    tick: base.tick,
    simMillis: base.simMillis,
    wallUnixMillis: 0,
    subjectIds: [],
    payload: { type: "simulation_state_changed", state: "running", reason: `event ${seq}` },
  };
}

/**
 * A runtime over the tiny block world: every snapshot, event page and block download is a
 * controlled promise the test settles; the poll timer is a list the test runs.
 */
function runtime() {
  const authority = new Authority(undefined, EPOCH);
  authority.advance(8);
  const snapshots: { resolve: (s: WorldSnapshot) => void; reject: (e: unknown) => void }[] = [];
  const downloads: { expect: BlocksExpectation | undefined; resolve: (w: BlockWorld) => void; reject: (e: unknown) => void }[] = [];
  const backfills: number[] = [];
  const timers: { run: () => void; millis: number; cancelled: boolean }[] = [];
  const client = {
    snapshot(worldId: string) {
      expect(worldId).toBe(WORLD);
      const d = Promise.withResolvers<WorldSnapshot>();
      snapshots.push(d);
      return d.promise;
    },
    async backfill(worldId: string, after: number) {
      expect(worldId).toBe(WORLD);
      backfills.push(after);
      const out: WorldEvent[] = [];
      for (let seq = after + 1; seq <= authority.eventCursor; seq++) out.push(event(seq));
      return out;
    },
    blocks(_worldId: string, expect?: BlocksExpectation) {
      const d = Promise.withResolvers<BlockWorld>();
      downloads.push({ expect, resolve: d.resolve, reject: d.reject });
      return d.promise;
    },
  };
  const schedule = (run: () => void, millis: number) => {
    const t = { run, millis, cancelled: false };
    timers.push(t);
    return () => {
      t.cancelled = true;
    };
  };
  const snapshot = (over: Partial<WorldSnapshot> = {}): WorldSnapshot => ({
    ...structuredClone(base),
    worldId: WORLD,
    epoch: authority.epoch!,
    eventCursor: authority.eventCursor,
    blocks: authority.summary(),
    ...over,
  });
  /** Answers the oldest unanswered snapshot request. */
  const answer = async (over: Partial<WorldSnapshot> = {}) => {
    const k = snapshots.findIndex((s) => s !== undefined);
    snapshots[k]!.resolve(snapshot(over));
    snapshots[k] = undefined as never;
    await flush();
  };
  /** Fails the oldest unanswered snapshot request. */
  const fail = async (e: unknown) => {
    const k = snapshots.findIndex((s) => s !== undefined);
    snapshots[k]!.reject(e);
    snapshots[k] = undefined as never;
    await flush();
  };
  /** Runs the newest pending poll timer (the sync's retry delays are never POLL). */
  const tick = async () => {
    const t = timers.filter((x) => !x.cancelled && x.millis === POLL).at(-1)!;
    t.cancelled = true;
    t.run();
    await flush();
  };
  const pending = () => snapshots.filter((s) => s !== undefined).length;
  return { authority, client, snapshots, downloads, backfills, timers, schedule, snapshot, answer, fail, tick, pending };
}

function session(r: ReturnType<typeof runtime>) {
  const s = liveSession({ worldId: WORLD, client: r.client, rules: tinyRules(), intervalMillis: POLL, schedule: r.schedule, syncSchedule: r.schedule });
  const published: BlockPublication[] = [];
  s.sync.subscribe({ publish: (p) => published.push(p) });
  let wall = 0;
  /** Delivers what the transport received, as the frame loop does. */
  const pump = async () => {
    wall += 16;
    for (const m of s.transport.pump(wall)) s.driver.receive(m, wall);
    await flush();
  };
  return { ...s, published, pump };
}

describe("HttpPollTransport", () => {
  it("selects the epoch from the first validated snapshot with a schema-valid hello, then the snapshot", async () => {
    const r = runtime();
    const t = new HttpPollTransport({ worldId: WORLD, source: r.client, intervalMillis: POLL, schedule: r.schedule });
    t.start();
    expect(r.pending()).toBe(1);
    await r.answer();
    const msgs = t.pump(0);
    expect(msgs.map((m) => m.type)).toEqual(["hello", "snapshot"]);
    const hello = parse("StreamMessage", msgs[0]);
    expect(hello).toMatchObject({ type: "hello", epoch: EPOCH, worldId: WORLD, resume: "snapshot", heartbeatIntervalMillis: POLL });
    // The next poll is scheduled after the interval; a same-epoch snapshot comes without a hello.
    expect(r.timers.at(-1)!.millis).toBe(POLL);
    await r.tick();
    await r.answer();
    expect(t.pump(0).map((m) => m.type)).toEqual(["snapshot"]);
    expect(t.status).toMatchObject({ ok: true, failures: 0, polls: 2 });
  });

  it("serializes polls: a second poll or a resync request joins the one in flight, then polls once more", async () => {
    const r = runtime();
    const t = new HttpPollTransport({ worldId: WORLD, source: r.client, intervalMillis: POLL, schedule: r.schedule });
    t.start();
    const again = t.poll();
    t.requestResync("revision_gap");
    t.requestResync("manual");
    expect(r.pending()).toBe(1);
    await r.answer();
    await again;
    // The resync asked during the poll runs right after it, not after the interval: one request, not two.
    expect(r.pending()).toBe(1);
    await r.answer();
    expect(r.pending()).toBe(0);
    expect(t.pump(0).map((m) => m.type)).toEqual(["hello", "snapshot", "snapshot"]);
  });

  it("reports a failed fetch, delivers nothing for it and keeps polling", async () => {
    const r = runtime();
    const t = new HttpPollTransport({ worldId: WORLD, source: r.client, intervalMillis: POLL, schedule: r.schedule });
    t.start();
    await r.fail(new TypeError("fetch failed"));
    expect(t.pump(0)).toEqual([]);
    expect(t.status).toMatchObject({ ok: false, failures: 1 });
    expect(t.status.detail).toMatch(/fetch failed/);
    await r.tick();
    await r.answer();
    expect(t.pump(0).map((m) => m.type)).toEqual(["hello", "snapshot"]);
    expect(t.status).toMatchObject({ ok: true, failures: 0 });
  });

  it("backfills events through the event pages of the world it polls", async () => {
    const r = runtime();
    const t = new HttpPollTransport({ worldId: WORLD, source: r.client, intervalMillis: POLL, schedule: r.schedule });
    expect((await t.backfill(6)).map((e) => e.seq)).toEqual([7, 8]);
    expect(r.backfills).toEqual([6]);
  });
});

describe("liveSession", () => {
  it("goes live: version-checked snapshot, one download for its epoch, baseline once the summary agrees", async () => {
    const r = runtime();
    const s = session(r);
    s.transport.start();
    await r.answer();
    await s.pump();
    expect(s.driver.info).toMatchObject({ phase: "live", epoch: EPOCH, eventCursor: 8 });
    expect(r.downloads.map((d) => d.expect)).toEqual([{ epoch: EPOCH }]);
    r.downloads[0]!.resolve(r.authority.download());
    await flush();
    expect(s.published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(s.sync.status).toMatchObject({ state: "live", epoch: EPOCH, eventCursor: 8 });
    // Later polls keep feeding same-epoch summaries; a live mirror is never reloaded by a poll.
    for (let k = 0; k < 3; k++) {
      await r.tick();
      await r.answer();
      await s.pump();
    }
    expect(r.downloads).toHaveLength(1);
    expect(s.sync.status.state).toBe("live");
  });

  it("an HTTP-only restart with a longer log keeps durable history and loads the new epoch", async () => {
    const r = runtime();
    const s = session(r);
    s.transport.start();
    await r.answer();
    await s.pump();
    r.downloads[0]!.resolve(r.authority.download());
    await flush();
    await r.tick();
    r.authority.epoch = EPOCH_2;
    r.authority.advance(12);
    await r.answer();
    await s.pump();
    await s.pump();
    expect(s.driver.info).toMatchObject({ phase: "live", epoch: EPOCH_2, eventCursor: 12, resyncCount: 0 });
    expect(r.backfills).toEqual([8]);
    expect(s.driver.store.recentEvents.map((e) => e.seq)).toEqual([9, 10, 11, 12]);
    // The old epoch's store stays drawn while the new epoch downloads.
    expect(s.sync.status.state).toBe("loading");
    expect(s.sync.store?.epoch).toBe(EPOCH);
    expect(r.downloads.map((d) => d.expect)).toEqual([{ epoch: EPOCH }, { epoch: EPOCH_2 }]);
    r.downloads[1]!.resolve(r.authority.download());
    await flush();
    expect(s.published.map((p) => [p.kind, p.store.epoch])).toEqual([["baseline", EPOCH], ["baseline", EPOCH_2]]);
  });

  it("an HTTP-only restart with a shorter log resets history (ADR 0005)", async () => {
    const r = runtime();
    const s = session(r);
    s.transport.start();
    await r.answer();
    await s.pump();
    const baselines: string[] = [];
    s.driver.addListener({ eventBaseline: (cursor, reason) => baselines.push(`${reason}@${cursor}`) });
    await r.tick();
    r.authority.epoch = EPOCH_2;
    r.authority.eventCursor = 3;
    await r.answer();
    await s.pump();
    expect(baselines).toEqual(["reset@3"]);
    expect(s.driver.info).toMatchObject({ epoch: EPOCH_2, eventCursor: 3 });
    expect(r.backfills).toEqual([]);
  });

  it("an incompatible snapshot version ends in the driver's fatal phase and stops polling", async () => {
    const r = runtime();
    const s = session(r);
    s.transport.start();
    await r.fail(new ObserverProtocolError("3.0.0"));
    await s.pump();
    expect(s.driver.info.phase).toBe("fatal");
    expect(s.driver.info.detail).toMatch(/incompatible_version/);
    expect(r.timers.filter((t) => !t.cancelled)).toEqual([]);
  });

  it("a sync that gave up is reloaded by the next successful poll, never while it retries", async () => {
    const r = runtime();
    const s = session(r);
    s.transport.start();
    await r.answer();
    await s.pump();
    // Six failed downloads: the sync backs off between them, then gives up and shows stale.
    for (let k = 0; k < 6; k++) {
      r.downloads[k]!.reject(new ObserverHttpError(503, undefined));
      await flush();
      if (k < 5) {
        // A poll while the sync waits to retry joins that recovery: no extra download.
        await r.tick();
        await r.answer();
        await s.pump();
        expect(r.downloads).toHaveLength(k + 1);
        const retry = r.timers.filter((t) => !t.cancelled && t.millis !== POLL).at(-1)!;
        retry.cancelled = true;
        retry.run();
        await flush();
      }
    }
    expect(s.sync.status).toMatchObject({ state: "stale" });
    expect(s.sync.status.detail).toMatch(/gave up/);
    expect(s.sync.store).toBeUndefined();
    await r.tick();
    await r.answer();
    await s.pump();
    expect(r.downloads).toHaveLength(7);
    r.downloads[6]!.resolve(r.authority.download());
    await flush();
    expect(s.published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(s.sync.status.state).toBe("live");
  });
});
