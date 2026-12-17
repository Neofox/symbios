import {
  baseMm,
  chunkFingerprint,
  CURRENT_PROTOCOL_VERSION,
  litersAt,
  parse,
  worldFingerprint,
  type BlocksChangedEvent,
  type BlockRules,
  type BlockSummary,
  type BlockWorld,
  type PublicPlant,
  type ResyncReason,
  type StreamMessage,
  type WorldEvent,
  type WorldSnapshot,
} from "@symbios/contracts";
import { WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it, vi } from "vitest";
import { ObserverBlocksError, ObserverClient, ObserverHttpError, type BlocksExpectation } from "../../observer.ts";
import { StreamDriver } from "../stream/driver.ts";
import { blocksChangedOf } from "./events.ts";
import { BlockStore, sameBody, sameSurface } from "./store.ts";
import { BlockSync, type BlockPublication, type BlockSyncState } from "./sync.ts";
import { Authority, breachThePond, buildAWall, digAHole, tinyRules, tinyWorld, type Edit } from "./test-authority.ts";

// Count the hashes: the world fingerprint must not run per event, pose or heartbeat, and chunk
// fingerprints only for chunks an edit touches. The wrappers call the real functions.
vi.mock("@symbios/contracts", async (importOriginal) => {
  const real = await importOriginal<typeof import("@symbios/contracts")>();
  return { ...real, worldFingerprint: vi.fn(real.worldFingerprint), chunkFingerprint: vi.fn(real.chunkFingerprint) };
});

const EPOCH = "ep_01jf8yzz7q3m2w4k6t8v0b2n4p";
const EPOCH_2 = "ep_01jf8yzz7q3m2w4k6t8v0b2n4q";
const WORLD = "wld_tiny";
const base: WorldSnapshot = WorldSnapshotFixtures["island-midmorning"]!;

/** Status states with consecutive repeats removed (status also reports detail changes). */
const transitions = (states: readonly BlockSyncState[]) => states.filter((s, k) => k === 0 || states[k - 1] !== s);

/** Lets every pending promise reaction run. */
const flush = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

/**
 * A StreamDriver and a BlockSync over a test authority. Every HTTP reply (block downloads and
 * event backfills) is a controlled promise the test settles; the backoff timer is a list.
 */
function harness(start = 8, onListenerError?: (error: unknown) => void, verify?: (world: BlockWorld, rules: BlockRules) => Promise<BlockStore>) {
  const authority = new Authority(tinyWorld(), EPOCH);
  authority.advance(start); // events 1..start changed no block
  const downloads: { expect: BlocksExpectation | undefined; resolve: (w: BlockWorld) => void; reject: (e: unknown) => void }[] = [];
  const backfills: { after: number; resolve: (e: WorldEvent[]) => void; reject: (e: unknown) => void }[] = [];
  const resyncs: ResyncReason[] = [];
  const driver = new StreamDriver({
    backfill(after) {
      const d = Promise.withResolvers<WorldEvent[]>();
      backfills.push({ after, resolve: d.resolve, reject: d.reject });
      return d.promise;
    },
    requestResync(reason) {
      resyncs.push(reason);
    },
  });
  const timers: { run: () => void; millis: number; cancelled: boolean }[] = [];
  const sync = new BlockSync({
    worldId: WORLD,
    rules: tinyRules(),
    source: {
      blocks(_worldId, expect) {
        const d = Promise.withResolvers<BlockWorld>();
        downloads.push({ expect, resolve: d.resolve, reject: d.reject });
        return d.promise;
      },
    },
    // The production decoder: every edit rides a durable blocks_changed event.
    changeOf: blocksChangedOf(tinyRules()),
    ...(onListenerError ? { onListenerError } : {}),
    // One slice: verification finishes before the next task, whatever this machine's speed.
    verify: verify ?? ((world, rules) => BlockStore.load(world, rules, { budgetMillis: Infinity })),
    schedule: (run, millis) => {
      const t = { run, millis, cancelled: false };
      timers.push(t);
      return () => {
        t.cancelled = true;
      };
    },
  });
  sync.attach(driver);
  const published: BlockPublication[] = [];
  const states: BlockSyncState[] = [];
  sync.subscribe({ publish: (p) => published.push(p), status: (s) => states.push(s.state) });

  const receive = (m: StreamMessage) => driver.receive(m, 0);
  const hello = (epoch = EPOCH) =>
    receive({ type: "hello", protocolVersion: CURRENT_PROTOCOL_VERSION, worldId: WORLD, epoch, serverUnixMillis: 0, stepMillis: 100, heartbeatIntervalMillis: 2000, resume: "snapshot" });
  const snapshot = (over: Partial<WorldSnapshot> = {}) =>
    receive({
      type: "snapshot",
      snapshot: { ...structuredClone(base), worldId: WORLD, epoch: authority.epoch!, eventCursor: authority.eventCursor, blocks: authority.summary(), ...over },
    });
  /** An equal-revision heartbeat: StreamTracker ignores it for motion unless its cursor is ahead. */
  const heartbeat = (over: { epoch?: string; eventCursor?: number; blocks?: BlockSummary } = {}) =>
    receive({
      type: "heartbeat",
      serverUnixMillis: 0,
      epoch: over.epoch ?? authority.epoch!,
      tick: base.tick,
      revision: base.revision,
      eventCursor: over.eventCursor ?? authority.eventCursor,
      blocks: over.blocks ?? authority.summary(),
    });
  const event = (seq: number): WorldEvent => ({
    seq,
    worldId: WORLD,
    tick: base.tick,
    simMillis: base.simMillis,
    wallUnixMillis: 0,
    subjectIds: [],
    payload: { type: "simulation_state_changed", state: "running", reason: `event ${seq}` },
  });
  /** Commits an event that changes no block. */
  const quiet = (seq: number) => {
    authority.advance(seq);
    return event(seq);
  };
  /** Commits a block change as the blocks_changed event `seq`. */
  const commit = (seq: number, edit: Edit | ((a: Authority) => Edit)): WorldEvent =>
    authority.event(seq, typeof edit === "function" ? edit(authority) : edit);
  const send = (e: WorldEvent) => receive({ type: "event", event: e });
  const serve = (k = downloads.length - 1, world: BlockWorld = authority.download()) => downloads[k]!.resolve(world);
  /** Connects, serves the first download and returns once the baseline is published. */
  const live = async () => {
    hello();
    snapshot();
    serve();
    await flush();
    expect(published.map((p) => p.kind)).toEqual(["baseline"]);
  };
  return { authority, downloads, backfills, resyncs, driver, sync, timers, published, states, receive, hello, snapshot, heartbeat, event, quiet, commit, send, serve, live };
}

const truth = (a: Authority) => BlockStore.fromFull(a.download(), tinyRules());

describe("BlockSync: first baseline", () => {
  it("drives the sync with contract-valid events: a quiet one and a blocks_changed naming its actor", () => {
    const { event, commit } = harness();
    expect(() => parse("WorldEvent", event(9))).not.toThrow();
    const e = parse("WorldEvent", commit(10, digAHole));
    expect(e.payload.type).toBe("blocks_changed");
    expect(e.subjectIds).toEqual(["ent_000001"]);
    expect((e.payload as BlocksChangedEvent).changes.every((c) => typeof c.wet === "boolean")).toBe(true);
    // The pond breach dries bed cells it does not rewrite: wet-only changes whose from equals to.
    const breach = parse("WorldEvent", commit(11, breachThePond)).payload as BlocksChangedEvent;
    expect(breach.changes.some((c) => c.from === c.to && c.from === "pond_bed" && !c.wet)).toBe(true);
  });

  it("subscribes before fetching, downloads after a version-checked snapshot and publishes once reconciled", async () => {
    const h = harness();
    expect(h.sync.status.state).toBe("loading");
    h.hello();
    expect(h.downloads).toHaveLength(0);
    h.snapshot();
    expect(h.downloads.map((d) => d.expect)).toEqual([{ epoch: EPOCH }]);
    expect(h.published).toEqual([]);
    h.serve();
    await flush();
    const [p] = h.published;
    expect(p!.kind).toBe("baseline");
    expect(p!.store.fingerprint).toBe(h.authority.download().fingerprint);
    expect(p!.changedChunks).toEqual([0, 1, 2, 3]);
    expect(p!.changedBodies).toEqual(["wb_pool", "wb_sea", "wb_spring"]);
    expect(p!.changedCells).toBeUndefined();
    expect(h.sync.store).toBe(p!.store);
    expect(h.sync.status).toMatchObject({ state: "live", epoch: EPOCH, eventCursor: 8, blockRevision: 0, attempts: 0, downloads: 1 });
    expect(transitions(h.states)).toEqual(["loading", "live"]);
  });

  it("refuses to attach after the stream has chosen an epoch", () => {
    const h = harness();
    h.hello();
    const late = new BlockSync({ worldId: WORLD, rules: tinyRules(), source: { blocks: () => new Promise(() => {}) }, changeOf: blocksChangedOf(tinyRules()) });
    expect(() => late.attach(h.driver)).toThrow(/attach before the stream selects an epoch/);
  });

  describe("a download racing an unrelated event (blocks.revision stays 0)", () => {
    it("download at the snapshot's cursor: compared there, then the event is applied", async () => {
      const h = harness();
      h.hello();
      h.snapshot();
      const at8 = h.authority.download();
      h.send(h.quiet(9));
      h.serve(0, at8);
      await flush();
      expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
      expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 0 });
    });

    it("download that already includes the event: waits for a summary at or after it", async () => {
      const h = harness();
      h.hello();
      h.snapshot();
      h.send(h.quiet(9));
      h.serve(); // eventCursor 9; the snapshot summary at 8 cannot describe it
      await flush();
      expect(h.published).toEqual([]);
      expect(h.sync.status.state).toBe("loading");
      expect(h.heartbeat().kind).toBe("ignore");
      expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
      expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 0 });
    });

    it("download ahead of the stream: later events up to its cursor are skipped", async () => {
      const h = harness();
      h.hello();
      h.snapshot();
      h.authority.advance(9);
      h.authority.advance(10);
      h.serve(); // eventCursor 10, the stream is still at 8
      await flush();
      h.send(h.event(9));
      h.send(h.event(10));
      expect(h.published).toEqual([]);
      h.heartbeat();
      expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
      expect(h.sync.status).toMatchObject({ eventCursor: 10, blockRevision: 0 });
    });
  });

  describe("a late HTTP reply from the previous epoch never makes the scene ready", () => {
    it("arriving after hello(new) but before the new snapshot", async () => {
      const h = harness();
      h.hello();
      h.snapshot();
      const old = h.authority.download();
      h.hello(EPOCH_2);
      expect(h.sync.status).toMatchObject({ state: "loading", epoch: EPOCH_2 });
      h.serve(0, old);
      await flush();
      expect(h.published).toEqual([]);
      expect(h.sync.store).toBeUndefined();
      expect(h.sync.status.state).toBe("loading");
      h.authority.epoch = EPOCH_2;
      h.snapshot();
      expect(h.downloads.map((d) => d.expect)).toEqual([{ epoch: EPOCH }, { epoch: EPOCH_2 }]);
      h.serve(1);
      await flush();
      expect(h.published.map((p) => [p.kind, p.store.epoch])).toEqual([["baseline", EPOCH_2]]);
    });

    it("arriving while the new epoch's download is in flight, and again after it is live", async () => {
      const h = harness();
      h.hello();
      h.snapshot();
      const old = h.authority.download();
      h.hello(EPOCH_2);
      h.authority.epoch = EPOCH_2;
      h.snapshot();
      h.serve(0, old);
      await flush();
      expect(h.published).toEqual([]);
      h.serve(1);
      await flush();
      h.downloads[0]!.resolve(old); // settling twice is a no-op; the reply is long expired
      await flush();
      expect(h.published.map((p) => p.store.epoch)).toEqual([EPOCH_2]);
      expect(h.sync.status).toMatchObject({ state: "live", epoch: EPOCH_2 });
    });
  });
});

describe("BlockSync: listeners", () => {
  it("a throwing publish listener neither keeps the sync from going live nor escapes driver.receive", async () => {
    const errors: unknown[] = [];
    const h = harness(8, (e) => errors.push(e));
    h.sync.subscribe({
      publish: () => {
        throw new Error("scene refused the publication");
      },
    });
    const after: string[] = [];
    h.sync.subscribe({ publish: (p) => after.push(p.kind) });
    h.hello();
    h.snapshot();
    h.serve();
    await flush();
    // The baseline arrives through the download's promise: the sync is live and later listeners ran.
    expect(h.sync.status.state).toBe("live");
    expect(after).toEqual(["baseline"]);
    expect(errors.map((e) => (e as Error).message)).toEqual(["scene refused the publication"]);
    // An edit publishes inside driver.receive: the throw must not escape it, nor skip the driver's flush.
    const e9 = h.commit(9, digAHole);
    expect(() => h.send(e9)).not.toThrow();
    expect(after).toEqual(["baseline", "edit"]);
    expect(h.driver.info.eventCursor).toBe(9);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
    expect(errors).toHaveLength(2);
  });

  it("reports the state before the publication, so a listener reading status sees it live", async () => {
    const h = harness();
    const seen: string[] = [];
    h.sync.subscribe({ publish: () => seen.push(h.sync.status.state) });
    await h.live();
    expect(seen).toEqual(["live"]);
  });
});

describe("BlockSync: durable events", () => {
  it("applies edits in seq order through a dropped event and its backfill", async () => {
    const h = harness();
    await h.live();
    const e9 = h.commit(9, buildAWall);
    // Event 10 removes a block the wall placed: applied before 9, its prior-value check would fail.
    const e10 = h.commit(10, { cells: [{ pos: { x: 14, y: 15, z: 20 }, to: "air" }] });
    h.send(e10);
    expect(h.backfills.map((b) => b.after)).toEqual([8]);
    expect(h.published).toHaveLength(1);
    h.backfills[0]!.resolve([e9, e10]);
    await flush();
    expect(h.published.map((p) => [p.kind, p.changedChunks])).toEqual([["baseline", [0, 1, 2, 3]], ["edit", [2, 3]], ["edit", [2]]]);
    expect(h.published[2]!.changedCells).toEqual([{ x: 14, y: 15, z: 20 }]);
    expect(h.sync.store!.changedChunks(truth(h.authority))).toEqual([]);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 10, blockRevision: 10 });
    expect(h.downloads).toHaveLength(1);
  });

  it("applies a duplicate event once", async () => {
    const h = harness();
    await h.live();
    const e9 = h.commit(9, digAHole);
    h.send(e9);
    h.send(e9);
    expect(h.published.map((p) => p.kind)).toEqual(["baseline", "edit"]);
    expect(h.downloads).toHaveLength(1);
    expect(h.sync.status.state).toBe("live");
  });

  it("breaches the pond: cells, wet bits and bodies arrive as one verified edit", async () => {
    const h = harness();
    await h.live();
    h.send(h.commit(9, breachThePond));
    const p = h.published.at(-1)!;
    expect(p.kind).toBe("edit");
    expect(p.changedChunks).toEqual([0]);
    expect(p.changedBodies).toEqual(["wb_pool", "wb_spring"]);
    expect(p.store.waterBody("wb_pool")).toBeUndefined();
    h.heartbeat();
    expect(h.downloads).toHaveLength(1); // the next summary agrees
    expect(h.sync.status).toMatchObject({ state: "live", blockRevision: 9 });
  });

  it("does not reload for a lagging same-epoch snapshot after a later edit", async () => {
    const h = harness();
    await h.live();
    const before = h.authority.summary();
    h.send(h.commit(9, digAHole));
    h.snapshot({ eventCursor: 8, blocks: before });
    h.heartbeat({ eventCursor: 8, blocks: before }); // a summary is never compared to a newer state
    expect(h.downloads).toHaveLength(1);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
  });

  it("holds a summary that is ahead of the mirror until the mirror catches up", async () => {
    const h = harness();
    await h.live();
    const e9 = h.commit(9, digAHole);
    const ahead = h.authority.summary();
    h.heartbeat({ eventCursor: 9, blocks: ahead }); // the event is still on its way
    expect(h.downloads).toHaveLength(1);
    h.send(e9);
    expect(h.sync.status).toMatchObject({ state: "live", blockRevision: 9 });
    expect(h.downloads).toHaveLength(1);
  });

  it("a blocks_changed the decoder cannot read reloads the blocks", async () => {
    const h = harness();
    await h.live();
    const e9 = h.commit(9, buildAWall);
    const sent = e9.payload as BlocksChangedEvent;
    h.send({ ...e9, payload: { ...sent, changes: sent.changes.map((c) => ({ ...c, to: "unobtainium" })) } });
    expect(h.published).toHaveLength(1);
    expect(h.sync.status.state).toBe("resyncing");
    expect(h.sync.status.detail).toMatch(/event 9: unreadable block change: .*unknown material "unobtainium"/);
    expect(h.downloads).toHaveLength(2);
    h.serve();
    await flush();
    h.heartbeat();
    const p = h.published.at(-1)!;
    expect(p.kind).toBe("reload");
    expect(p.changedChunks).toEqual([2, 3]);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
  });
});

describe("BlockSync: scenery", () => {
  const OAK = "scn_000001";
  const clearOak: Edit = { cause: "clear", scenery: [{ id: OAK, cleared: true }] };

  it("a baseline lists the cleared scenery", async () => {
    const h = harness();
    h.commit(9, clearOak); // before the viewer connects
    h.hello();
    h.snapshot();
    h.serve();
    await flush();
    const p = h.published.at(-1)!;
    expect(p.kind).toBe("baseline");
    expect(p.changedScenery).toEqual([OAK]);
    expect(p.store.isCleared(OAK)).toBe(true);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
  });

  it("publishes a clear as an edit that touches no chunk", async () => {
    const h = harness();
    await h.live();
    expect(h.published[0]!.changedScenery).toEqual([]);
    h.send(h.commit(9, clearOak));
    const p = h.published.at(-1)!;
    expect(p).toMatchObject({ kind: "edit", changedChunks: [], changedBodies: [], changedCells: [], changedScenery: [OAK] });
    expect(p.previous).toBe(h.published[0]!.store);
    expect(p.store.isCleared(OAK)).toBe(true);
    h.heartbeat(); // revision 9, new scenery fingerprint
    expect(h.downloads).toHaveLength(1);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
  });

  it("follows snow cover and ice against the authority's world fingerprint, and a snow event moves the block revision", async () => {
    const h = harness();
    await h.live();
    h.send(h.authority.snowEvent(9, [{ x: 28, z: 0, level: 1 }, { x: 4, z: 8, level: 2 }]));
    const snow = h.published.at(-1)!;
    expect(snow).toMatchObject({ kind: "edit", changedChunks: [], changedBodies: [], changedCells: [], changedScenery: [] });
    expect(snow.changedSnow).toEqual([0, 1]);
    expect([snow.store.snowLevel(5, 9), snow.store.snowLevel(29, 3), snow.store.snowLevel(8, 8)]).toEqual([2, 1, 0]);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
    h.heartbeat(); // block revision 9 (the snow event stamps it), fingerprint with snow
    expect(h.downloads).toHaveLength(1);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
    const pool = h.authority.water.find((b) => b.id === "wb_pool")!;
    h.send(h.commit(10, { cause: "ice", bodies: [{ ...pool, frozen: true }] }));
    const ice = h.published.at(-1)!;
    expect(ice).toMatchObject({ kind: "edit", changedChunks: [], changedBodies: ["wb_pool"], changedSnow: [] });
    expect(ice.store.waterBody("wb_pool")!.frozen).toBe(true);
    h.heartbeat();
    h.send(h.authority.snowEvent(11, [{ x: 4, z: 8, level: 0 }]));
    h.heartbeat();
    expect(h.downloads).toHaveLength(1);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 11, blockRevision: 11 });
    // A reload that finds different snow recolours the chunks it changed.
    h.authority.snow = [...h.authority.snow, { x: 0, z: 28, level: 1 }];
    h.heartbeat();
    expect(h.sync.status.state).toBe("resyncing");
    expect(h.downloads).toHaveLength(2);
    h.serve();
    await flush();
    const reload = h.published.at(-1)!;
    expect(reload.kind).toBe("reload");
    expect(reload.changedSnow).toEqual([2]);
    expect(reload.store.snowLevel(1, 29)).toBe(1);
  });

  it("a download taken before a snow event and served after it goes live: the event stamps the summary", async () => {
    const h = harness();
    h.hello();
    h.snapshot();
    const at8 = h.authority.download(); // the download is held at cursor 8
    h.send(h.authority.snowEvent(9, [{ x: 4, z: 8, level: 2 }]));
    h.heartbeat(); // (event 9, revision 9, the fingerprint with snow): it cannot describe cursor 8
    h.serve(0, at8);
    await flush();
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(h.published[0]!.store.snowLevel(5, 9)).toBe(2);
    expect(h.downloads).toHaveLength(1);
  });

  it("publishes a gather that changes only the count, and the next edit follows its store", async () => {
    const h = harness();
    await h.live();
    h.send(h.commit(9, { cause: "gather", scenery: [{ id: OAK, cleared: false, gathersLeft: 2 }] }));
    const g = h.published.at(-1)!;
    expect(g).toMatchObject({ kind: "edit", changedChunks: [], changedBodies: [], changedCells: [], changedScenery: [] });
    expect(g.store.eventCursor).toBe(9);
    expect(g.store.props[0]!.gathersLeft).toBe(2);
    expect(g.store.fingerprint).toBe(h.authority.summary().fingerprint);
    expect(h.sync.status).toMatchObject({ eventCursor: 9, blockRevision: 9 });
    h.send(h.commit(10, digAHole));
    const d = h.published.at(-1)!;
    expect(d.kind).toBe("edit");
    expect(d.previous).toBe(g.store);
    h.heartbeat();
    expect(h.downloads).toHaveLength(1);
  });

  it("a missed clear is caught by the summary revision", async () => {
    const h = harness(4);
    await h.live();
    expect(h.sync.status).toMatchObject({ eventCursor: 4, blockRevision: 0 });
    const { fingerprint } = h.authority.summary();
    const e5 = h.commit(5, clearOak); // dropped: never delivered
    expect(h.authority.summary().revision).toBe(5);
    expect(h.authority.summary().fingerprint).not.toBe(fingerprint);
    expect(h.heartbeat().kind).toBe("backfill");
    expect(h.backfills.map((b) => b.after)).toEqual([4]);
    // Held, not compared: the mirror has not reached the summary's revision.
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 4, blockRevision: 0 });
    expect(h.published).toHaveLength(1);
    h.backfills[0]!.resolve([e5]);
    await flush();
    const p = h.published.at(-1)!;
    expect(p.kind).toBe("edit");
    expect(p.changedScenery).toEqual([OAK]);
    expect(p.changedChunks).toEqual([]);
    expect(p.store.isCleared(OAK)).toBe(true);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 5, blockRevision: 5, downloads: 1 });
  });

  it("a reload restores cleared scenery from the download", async () => {
    const h = harness();
    await h.live();
    h.commit(9, clearOak); // lost with the old log
    h.send(h.quiet(10));
    h.backfills[0]!.reject(new ObserverHttpError(409, undefined));
    await flush();
    expect(h.resyncs).toEqual(["history_conflict"]);
    h.snapshot();
    expect(h.sync.status.state).toBe("resyncing");
    expect(h.downloads).toHaveLength(2);
    h.serve();
    await flush();
    const p = h.published.at(-1)!;
    expect(p.kind).toBe("reload");
    expect(p.changedChunks).toEqual([]);
    expect(p.changedScenery).toEqual([OAK]);
    expect(p.previous!.isCleared(OAK)).toBe(false);
    expect(p.store.isCleared(OAK)).toBe(true);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 10, blockRevision: 9 });
  });
});

describe("BlockSync: drift and reload()", () => {
  it("an equal-revision heartbeat with another fingerprint reloads, and only the corrupt chunk is rebuilt", async () => {
    const h = harness();
    await h.live();
    const pos = { x: 2, y: 1, z: 2 };
    expect(h.authority.wetAt(pos)).toBe(false);
    const pool = h.authority.water.find((b) => b.id === "wb_pool")!;
    // A pool's level derives from its volume (plan 5, W1): the drift moves both.
    const layers = new Array<number>(h.authority.volume.size.y).fill(0);
    for (const c of h.authority.region(pool.anchor)) layers[c.y]!++;
    const volumeLiters = litersAt(baseMm(h.authority.volume), layers, 1250);
    h.authority.drift({ cells: [{ pos, to: "ore" }], bodies: [{ ...pool, levelMm: 1250, volumeLiters }] });
    expect(h.heartbeat().kind).toBe("ignore"); // nothing for motion, but the summary still counts
    expect(h.sync.status.state).toBe("resyncing");
    expect(h.downloads).toHaveLength(2);
    expect(h.sync.store).toBe(h.published[0]!.store); // the last verified store stays drawn
    h.serve();
    await flush();
    const p = h.published.at(-1)!;
    expect(p.kind).toBe("reload");
    expect(p.previous).toBe(h.published[0]!.store);
    expect(p.changedChunks).toEqual([0]);
    expect(p.changedBodies).toEqual(["wb_pool"]);
    expect(p.store.materialAt(pos)).toBe(h.authority.material("ore"));
    expect(p.store.waterBody("wb_pool")!.levelMm).toBe(1250);
    expect(p.store.fingerprint).toBe(h.authority.download().fingerprint);
    expect(p.store.changedChunks(truth(h.authority))).toEqual([]);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 8, blockRevision: 0, downloads: 2 });
    expect(transitions(h.states)).toEqual(["loading", "live", "resyncing", "live"]);
  });

  it("a corrupt edit rolls back whole, reloads, and recovers the authority's bytes", async () => {
    const h = harness();
    await h.live();
    const e9 = h.commit(9, buildAWall);
    const sent = e9.payload as BlocksChangedEvent;
    h.send({ ...e9, payload: { ...sent, changes: sent.changes.filter((c) => c.b.x !== 17 || c.b.y !== 15) } });
    expect(h.published).toHaveLength(1); // nothing of the candidate is shown
    expect(h.sync.store!.materialAt({ x: 14, y: 14, z: 20 })).toBe(0);
    expect(h.sync.status.state).toBe("resyncing");
    expect(h.downloads).toHaveLength(2);
    h.serve();
    await flush();
    expect(h.published).toHaveLength(1); // the reload waits for a summary at its cursor
    h.heartbeat();
    const p = h.published.at(-1)!;
    expect(p.kind).toBe("reload");
    expect(p.changedChunks).toEqual([2, 3]);
    expect(p.store.changedChunks(truth(h.authority))).toEqual([]);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
  });

  it("two mismatch notices before the first reload returns cause one reload", async () => {
    const h = harness();
    await h.live();
    h.authority.drift({ cells: [{ pos: { x: 2, y: 1, z: 2 }, to: "ore" }] });
    h.heartbeat(); // first mismatch
    const first = h.sync.reload(); // second notice, explicit
    h.heartbeat(); // a third, from the next heartbeat
    const second = h.sync.reload();
    expect(second).toBe(first);
    expect(h.downloads).toHaveLength(2);
    h.serve();
    await flush();
    await first;
    expect(h.published.map((p) => p.kind)).toEqual(["baseline", "reload"]);
    expect(h.downloads).toHaveLength(2);
    expect(h.sync.status.state).toBe("live");
  });

  it.each([
    ["before the buffered events", 8],
    ["between them", 9],
    ["after all of them", 11],
  ])("a reload arriving while events are buffered (cursor %s) skips those at or below it", async (_, at) => {
    const h = harness();
    await h.live();
    h.authority.drift({ cells: [{ pos: { x: 2, y: 1, z: 2 }, to: "ore" }] });
    h.heartbeat(); // mismatch: reload in flight
    const replies = new Map<number, BlockWorld>([[8, h.authority.download()]]);
    h.send(h.commit(9, buildAWall));
    replies.set(9, h.authority.download());
    h.send(h.quiet(10));
    h.send(h.commit(11, digAHole));
    replies.set(11, h.authority.download());
    expect(h.published).toHaveLength(1);
    h.serve(1, replies.get(at)!);
    await flush();
    if (at === 11) expect(h.published).toHaveLength(1); // the pending summary at 8 cannot describe 11
    h.heartbeat();
    const p = h.published.at(-1)!;
    expect(p.kind).toBe("reload");
    expect(p.changedChunks).toEqual([0, 2, 3]);
    expect(p.store.changedChunks(truth(h.authority))).toEqual([]);
    expect(p.store.fingerprint).toBe(h.authority.download().fingerprint);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 11, blockRevision: 11, downloads: 2 });
  });

  it("an epoch change drops the mirror, its buffered changes and the outstanding reload", async () => {
    const h = harness();
    await h.live();
    h.authority.drift({ cells: [{ pos: { x: 2, y: 1, z: 2 }, to: "ore" }] });
    h.heartbeat();
    h.send(h.commit(9, digAHole)); // buffered by the reload
    const reload = h.sync.reload();
    h.hello(EPOCH_2);
    await reload; // superseded
    expect(h.sync.status).toMatchObject({ state: "loading", epoch: EPOCH_2 });
    h.serve(1);
    await flush();
    expect(h.published).toHaveLength(1);
    h.authority.epoch = EPOCH_2;
    h.snapshot();
    h.serve(2);
    await flush();
    const p = h.published.at(-1)!;
    expect(p.kind).toBe("baseline");
    expect(p.store.epoch).toBe(EPOCH_2);
    expect(p.changedChunks).toEqual([0, 1, 2, 3]);
    expect(h.sync.status).toMatchObject({ state: "live", epoch: EPOCH_2, eventCursor: 9 });
  });

  it("a gap that backfill cannot close reloads the blocks even though the driver accepts a snapshot", async () => {
    const h = harness();
    await h.live();
    h.send(h.quiet(9));
    h.authority.advance(10);
    h.authority.advance(11);
    h.send(h.commit(12, buildAWall));
    h.backfills[0]!.reject(new ObserverHttpError(503, undefined));
    await flush();
    h.snapshot();
    h.backfills[1]!.reject(new ObserverHttpError(503, undefined));
    await flush();
    expect(h.downloads).toHaveLength(1);
    h.snapshot(); // the driver gives the gap up and continues from this snapshot
    expect(h.driver.info.phase).toBe("live");
    expect(h.sync.status.state).toBe("resyncing");
    expect(h.downloads).toHaveLength(2);
    h.serve();
    await flush();
    const p = h.published.at(-1)!;
    expect(p.kind).toBe("reload");
    expect(p.changedChunks).toEqual([2, 3]);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 12, blockRevision: 12 });
  });

  it("a 409 history conflict reloads the blocks from the new log", async () => {
    const h = harness();
    await h.live();
    h.send(h.quiet(9));
    h.authority.advance(10);
    h.authority.advance(11);
    h.send(h.quiet(12));
    h.backfills[0]!.reject(new ObserverHttpError(409, undefined));
    await flush();
    expect(h.resyncs).toEqual(["history_conflict"]);
    h.snapshot();
    expect(h.sync.status.state).toBe("resyncing");
    expect(h.downloads).toHaveLength(2);
    h.serve();
    await flush();
    expect(h.published.map((p) => [p.kind, p.changedChunks])).toEqual([["baseline", [0, 1, 2, 3]], ["reload", []]]);
  });
  it("a 409 whose new log restarts lower forgets the old log's held summary", async () => {
    const h = harness();
    await h.live();
    h.send(h.quiet(9));
    // A summary from the old log, ahead of the mirror: held, and it starts a backfill.
    expect(h.heartbeat({ eventCursor: 12, blocks: { revision: 12, fingerprint: "0123456789abcdef" } }).kind).toBe("backfill");
    h.backfills[0]!.reject(new ObserverHttpError(409, undefined));
    await flush();
    h.snapshot({ eventCursor: 2 }); // the replacement log is shorter
    expect(h.sync.status.state).toBe("resyncing");
    h.serve(h.downloads.length - 1, { ...h.authority.download(), eventCursor: 2 });
    await flush();
    expect(h.published.map((p) => p.kind)).toEqual(["baseline", "reload"]);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 2, blockRevision: 0 });
  });
});

describe("BlockSync: failures", () => {
  it("retries a failed download with growing, capped delays, shows stale, then gives up", async () => {
    const h = harness();
    h.hello();
    h.snapshot();
    for (let k = 0; k < 6; k++) {
      h.downloads[k]!.reject(new Error("connection refused"));
      await flush();
      expect(h.sync.status.state).toBe("stale");
      if (k < 5) {
        expect(h.timers).toHaveLength(k + 1);
        h.timers[k]!.run();
        expect(h.downloads).toHaveLength(k + 2);
      }
    }
    expect(h.timers.map((t) => t.millis)).toEqual([500, 1000, 2000, 4000, 8000]);
    expect(h.sync.status).toMatchObject({ state: "stale", attempts: 6, downloads: 6 });
    expect(h.sync.status.detail).toMatch(/connection refused; gave up after 6 attempts/);
    h.heartbeat(); // summaries do not restart a recovery that gave up
    expect(h.downloads).toHaveLength(6);
    const again = h.sync.reload();
    expect(h.downloads).toHaveLength(7);
    h.serve();
    await again;
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(h.sync.status).toMatchObject({ state: "live", attempts: 0 });
  });

  it("never presents a download that fails verification, and retries it", async () => {
    const h = harness();
    h.hello();
    h.snapshot();
    const bad = h.authority.download();
    bad.chunks[0]!.fingerprint = "0000000000000000";
    h.serve(0, bad);
    await flush();
    expect(h.published).toEqual([]);
    expect(h.sync.store).toBeUndefined();
    expect(h.sync.status.state).toBe("stale");
    expect(h.sync.status.detail).toMatch(/chunk 0: fingerprint/);
    h.timers[0]!.run();
    h.serve();
    await flush();
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
  });

  it("counts a verified download that disagrees with the summary as a failed attempt, not a new reload", async () => {
    const h = harness();
    h.hello();
    h.snapshot();
    const other = new Authority(tinyWorld(), EPOCH);
    other.advance(8);
    other.drift({ cells: [{ pos: { x: 2, y: 1, z: 2 }, to: "ore" }] });
    h.serve(0, other.download());
    await flush();
    expect(h.published).toEqual([]);
    expect(h.sync.status).toMatchObject({ state: "stale", attempts: 1 });
    expect(h.downloads).toHaveLength(1); // waits for the backoff timer
    h.timers[0]!.run();
    h.serve();
    await flush();
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
  });

  it("treats a download for another world as fatal and a stream fatal as fatal", async () => {
    const h = harness();
    h.hello();
    h.snapshot();
    h.downloads[0]!.reject(new ObserverBlocksError("world", "block download is for wld_other, expected wld_tiny"));
    await flush();
    expect(h.sync.status).toMatchObject({ state: "fatal", detail: "block download is for wld_other, expected wld_tiny" });
    expect(h.timers).toHaveLength(0);

    const g = harness();
    await g.live();
    g.receive({ type: "error", error: { code: "incompatible_version", message: "server speaks 9.0.0" }, fatal: true });
    expect(g.sync.status.state).toBe("fatal");
  });
});

describe("BlockSync: a reconnection's hello", () => {
  it("revives a recovery that gave up", async () => {
    const h = harness();
    h.hello();
    h.snapshot();
    for (let k = 0; k < 6; k++) {
      h.downloads[k]!.reject(new Error("connection refused"));
      await flush();
      if (k < 5) h.timers[k]!.run();
    }
    expect(h.sync.status.detail).toMatch(/gave up after 6 attempts/);
    expect(h.downloads).toHaveLength(6);
    h.hello(); // same epoch
    expect(h.downloads).toHaveLength(7);
    expect(h.downloads[6]!.expect).toEqual({ epoch: EPOCH });
    h.snapshot();
    h.serve();
    await flush();
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(h.sync.status).toMatchObject({ state: "live", attempts: 0, downloads: 7 });
  });

  it("re-issues a download still in flight under a new generation, and drops the old request's late reply", async () => {
    const h = harness();
    h.hello();
    h.snapshot();
    expect(h.downloads).toHaveLength(1);
    h.hello(); // same epoch: the socket was replaced while the request hung
    expect(h.downloads).toHaveLength(2);
    expect(h.downloads[1]!.expect).toEqual({ epoch: EPOCH });
    h.snapshot();
    expect(h.downloads).toHaveLength(2); // the snapshot joins the running recovery
    h.serve(0); // the hung request answers after all
    await flush();
    expect(h.published).toEqual([]);
    expect(h.sync.status.state).toBe("loading");
    h.serve(1);
    await flush();
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(h.sync.status).toMatchObject({ state: "live", attempts: 0, downloads: 2 });
  });

  it("leaves a recovery waiting for its backoff timer to the timer", async () => {
    const h = harness();
    h.hello();
    h.snapshot();
    h.downloads[0]!.reject(new Error("connection refused"));
    await flush();
    expect(h.timers).toHaveLength(1);
    h.hello();
    expect(h.downloads).toHaveLength(1);
    h.timers[0]!.run();
    expect(h.downloads).toHaveLength(2);
    h.serve();
    await flush();
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
  });
});

describe("BlockSync: hashing budget", () => {
  it("hashes no world fingerprint for unrelated events and equal heartbeats, and only touched chunks per edit", async () => {
    const h = harness();
    await h.live();
    const quiet = Array.from({ length: 50 }, (_, k) => h.quiet(9 + k));
    const summary = h.authority.summary();
    vi.mocked(worldFingerprint).mockClear();
    vi.mocked(chunkFingerprint).mockClear();
    for (const e of quiet) h.send(e);
    for (let k = 0; k < 20; k++) h.heartbeat({ eventCursor: 58, blocks: summary });
    expect(vi.mocked(worldFingerprint)).not.toHaveBeenCalled(); // the verified download's hash is reused
    expect(vi.mocked(chunkFingerprint)).not.toHaveBeenCalled();
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 58 });

    const dig = h.commit(59, digAHole);
    const after = h.authority.summary();
    vi.mocked(worldFingerprint).mockClear();
    vi.mocked(chunkFingerprint).mockClear();
    h.send(dig);
    expect(vi.mocked(chunkFingerprint)).toHaveBeenCalledTimes(1); // chunk 3 only
    expect(vi.mocked(worldFingerprint)).not.toHaveBeenCalled();
    for (let k = 0; k < 20; k++) h.heartbeat({ eventCursor: 59, blocks: after });
    expect(vi.mocked(worldFingerprint)).toHaveBeenCalledTimes(1); // once, at the first summary
    expect(h.downloads).toHaveLength(1);
  });
});

describe("BlockSync: verification spread over several tasks", () => {
  /** Verifications the test finishes: each download's store is held until `finish(k)`. */
  function held() {
    const pending: { world: BlockWorld; resolve: (s: BlockStore) => void; reject: (e: unknown) => void }[] = [];
    return {
      pending,
      verify(world: BlockWorld): Promise<BlockStore> {
        const d = Promise.withResolvers<BlockStore>();
        pending.push({ world, resolve: d.resolve, reject: d.reject });
        return d.promise;
      },
      finish(k = pending.length - 1) {
        pending[k]!.resolve(BlockStore.fromFull(pending[k]!.world, tinyRules()));
      },
    };
  }

  it("publishes a download verified one step per task, between which events arrive", async () => {
    const h = harness(8, undefined, (world, rules) => BlockStore.load(world, rules, { budgetMillis: 0 }));
    h.hello();
    h.snapshot();
    h.serve();
    await flush();
    h.send(h.quiet(9));
    for (let k = 0; k < 200 && h.published.length === 0; k++) await flush();
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 0 });
    // The verified store itself, with the water regions its verification labelled.
    expect(h.sync.store!.verifiedWaterLabels).toBeDefined();
  });

  it("does not re-issue a download whose verification is running when a hello arrives", async () => {
    const v = held();
    const h = harness(8, undefined, (w) => v.verify(w));
    h.hello();
    h.snapshot();
    h.serve();
    await flush();
    expect(v.pending).toHaveLength(1);
    h.hello();
    expect(h.downloads).toHaveLength(1);
    h.snapshot();
    v.finish();
    await flush();
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(h.downloads).toHaveLength(1);
  });

  it("buffers an edit that arrives during verification, then applies it once", async () => {
    const v = held();
    const h = harness(8, undefined, (w) => v.verify(w));
    h.hello();
    h.snapshot();
    h.serve();
    await flush();
    expect(v.pending).toHaveLength(1);
    expect(h.published).toEqual([]);
    h.send(h.commit(9, digAHole));
    v.finish();
    await flush();
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
    expect(h.sync.store!.fingerprint).toBe(truth(h.authority).fingerprint);
    expect(h.downloads).toHaveLength(1);
  });

  it("drops a verification that finishes after the epoch changed", async () => {
    const v = held();
    const h = harness(8, undefined, (w) => v.verify(w));
    h.hello();
    h.snapshot();
    h.serve();
    await flush();
    h.hello(EPOCH_2);
    v.finish();
    await flush();
    expect(h.published).toEqual([]);
    expect(h.sync.store).toBeUndefined();
    expect(h.sync.status).toMatchObject({ state: "loading", epoch: EPOCH_2 });
  });

  it("drops a verification overtaken by a restarted recovery, then verifies the new download", async () => {
    const v = held();
    const h = harness(8, undefined, (w) => v.verify(w));
    h.hello();
    h.snapshot();
    h.serve();
    await flush();
    h.send(h.quiet(9));
    h.authority.advance(10);
    h.authority.advance(11);
    h.send(h.quiet(12));
    h.backfills[0]!.reject(new ObserverHttpError(409, undefined));
    await flush();
    h.snapshot(); // the new log: the recovery restarts with a second download
    expect(h.downloads).toHaveLength(2);
    v.finish(0);
    await flush();
    expect(h.published).toEqual([]);
    h.serve();
    await flush();
    v.finish(1);
    await flush();
    expect(h.published.map((p) => p.kind)).toEqual(["baseline"]);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 12 });
  });

  it("stays fatal when a verification finishes after the stream died", async () => {
    const v = held();
    const h = harness(8, undefined, (w) => v.verify(w));
    h.hello();
    h.snapshot();
    h.serve();
    await flush();
    h.receive({ type: "error", error: { code: "incompatible_version", message: "server speaks 9.0.0" }, fatal: true });
    v.finish();
    await flush();
    expect(h.published).toEqual([]);
    expect(h.sync.status.state).toBe("fatal");
  });

  it("counts a failed verification as a failed attempt and retries", async () => {
    const v = held();
    const h = harness(8, undefined, (w) => v.verify(w));
    h.hello();
    h.snapshot();
    h.serve();
    await flush();
    v.pending[0]!.reject(new Error("chunk 1: fingerprint mismatch"));
    await flush();
    expect(h.published).toEqual([]);
    expect(h.sync.status).toMatchObject({ state: "stale", attempts: 1 });
    expect(h.timers).toHaveLength(1);
  });
});

describe("W4 resync", () => {
  const grove = (h: ReturnType<typeof harness>) => {
    const upserts = Array.from({ length: 65 }, (_, i): PublicPlant => ({
      ownerId: "scn_" + String(i + 2).padStart(6, "0"), species: "oak", stage: "young", assetId: "tree.oak",
      support: { x: i % 32, y: 5, z: Math.floor(i / 32) }, width: 1, height: 3, depth: 1, rotation: 0,
      condition: "healthy", products: [],
    }));
    return [0, 1].map(part => parse("WorldEvent", h.commit(500 + part, {
      cause: "vegetation", tick: 3000, plants: { part, parts: 2, upserts: upserts.slice(part * 64, part * 64 + 64), removed: [] },
    })));
  };

  it("publishes one joined replacement only after the summary, including the same-tick gather", async () => {
    const h = harness(499);
    await h.live();
    const previous = h.sync.store!;
    h.published.length = 0;
    const [first, last] = grove(h);
    h.send(first!);
    expect(h.published).toHaveLength(0);
    expect(h.sync.status.eventCursor).toBe(499);
    h.send(last!);
    h.send(h.commit(502, { cause: "gather", tick: 3000, scenery: [{ id: "scn_000001", cleared: false, gathersLeft: 1 }] }));
    expect(h.published).toHaveLength(0);
    h.heartbeat();
    expect(h.published).toHaveLength(1);
    expect(h.published[0]!.kind).toBe("edit");
    expect(h.published[0]!.previous).toBe(previous);
    expect(h.sync.store!.props).toEqual(h.authority.props);
    expect(h.sync.store!.plants).toEqual(h.authority.plants);
    expect(h.sync.status.blockRevision).toBe(502);
    expect(previous.plants).toEqual([]);
  });

  it("a level 0 snow event for a deleted patch clears the patch's snow and names its chunks", async () => {
    const h = harness();
    await h.live();
    h.send(h.authority.snowEvent(9, [{ x: 4, z: 8, level: 2 }]));
    expect(h.published.at(-1)!.store.snowLevel(5, 9)).toBe(2);
    h.send(h.authority.snowEvent(10, [{ x: 4, z: 8, level: 0 }]));
    const cleared = h.published.at(-1)!;
    expect(cleared).toMatchObject({ kind: "edit", changedChunks: [], changedBodies: [], changedCells: [] });
    expect(cleared.changedSnow).toEqual([0]);
    expect(h.sync.store!.snowLevel(5, 9)).toBe(0);
    expect(h.sync.store!.fingerprint).toBe(h.authority.download().fingerprint);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 10, blockRevision: 10 });
  });

  it("a snow event after a staged batch moves the block revision the summary names", async () => {
    const h = harness(499);
    await h.live();
    h.published.length = 0;
    const [first, last] = grove(h);
    h.send(first!);
    h.send(last!);
    h.send(h.authority.snowEvent(502, [{ x: 4, z: 8, level: 1 }]));
    expect(h.published).toHaveLength(0);
    h.heartbeat(); // (event 502, revision 502): the staged batch and the snow are both in it
    expect(h.downloads).toHaveLength(1);
    expect(h.published.map((p) => p.kind)).toEqual(["edit"]);
    expect(h.sync.store!.plants).toEqual(h.authority.plants);
    expect(h.sync.store!.snowLevel(5, 9)).toBe(1);
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 502, blockRevision: 502 });
  });

  it("joins a 65-owner diff across the observer page ending at 500", async () => {
    const h = harness(400);
    await h.live();
    const events = [...Array.from({ length: 99 }, (_, i) => h.quiet(401 + i)), ...grove(h)];
    const cursors: number[] = [];
    const client = new ObserverClient("", async url => {
      const q = new URL(String(url), "http://localhost").searchParams;
      const after = Number(q.get("after"));
      const page = events.filter(e => e.seq > after).slice(0, Number(q.get("limit")));
      const cursor = page.at(-1)!.seq;
      cursors.push(cursor);
      return Response.json({ worldId: WORLD, events: page, cursor, hasMore: cursor < 501 });
    });
    h.published.length = 0;
    h.heartbeat();
    h.backfills[0]!.resolve(await client.backfill(WORLD, 400));
    await flush();
    expect(cursors).toEqual([500, 501]);
    expect(h.published).toHaveLength(1);
    expect(h.sync.store!.plants).toEqual(h.authority.plants);
  });

  it("requires a new summary after replaying a batch and a gather over a pending download", async () => {
    const h = harness(499);
    h.hello();
    h.snapshot();
    const opening = h.authority.download();
    grove(h).forEach(h.send);
    const tree = h.authority.plants[1]!;
    h.send(h.commit(502, { cause: "gather", tick: 3000, plants: { part: 0, parts: 1, removed: [],
      upserts: [{ ...tree, products: [{ itemType: "apple", fill: "empty" }] }] } }));
    h.serve(0, opening);
    await flush();
    expect(h.published).toHaveLength(0);
    h.heartbeat();
    expect(h.published).toHaveLength(1);
    expect(h.sync.store?.fingerprint).toBe(truth(h.authority).fingerprint);
  });

  it.each(["flip", "mid-batch", "reorder", "lost tail", "disconnect", "epoch", "interrupted"])("holds the old grove on %s until verified recovery", async failure => {
    const h = harness(499);
    await h.live();
    const old = h.sync.store;
    h.published.length = 0;
    const [first, last] = grove(h) as [WorldEvent, WorldEvent];
    if (failure === "mid-batch") {
      h.send(h.event(500));
      h.send(last);
    } else {
      h.send(first);
      switch (failure) {
        case "flip":
          (last.payload as BlocksChangedEvent).plants!.upserts[0]!.height++;
          h.send(last);
          break;
        case "reorder":
          (last.payload as BlocksChangedEvent).plants!.part = 0;
          h.send(last);
          break;
        case "lost tail": h.driver.tick(5001); break;
        case "disconnect": h.send(last); h.driver.disconnected("socket lost"); h.hello(); h.snapshot(); break;
        case "epoch": h.authority.epoch = EPOCH_2; h.hello(EPOCH_2); h.snapshot(); break;
        case "interrupted": h.send(h.event(501)); break;
      }
    }
    h.heartbeat();
    expect(h.sync.store).toBe(old);
    expect(h.published).toHaveLength(0);
    // On hello the existing recovery path replaces a still-outstanding HTTP request.
    expect(h.downloads).toHaveLength(failure === "disconnect" ? 3 : 2);
    h.serve();
    await flush();
    expect(h.published).toHaveLength(1);
    expect(h.sync.store?.plants).toEqual(h.authority.plants);
  });

  it.each(["rejected", "interrupted"])("recovers at the last observed event when the %s batch overstates its length", async failure => {
    const h = harness(499);
    await h.live();
    const [first, last] = grove(h) as [WorldEvent, WorldEvent];
    if (failure === "interrupted") (first.payload as BlocksChangedEvent).plants!.parts = 3;
    (last.payload as BlocksChangedEvent).plants!.parts = 3;
    h.send(first);
    h.send(last);
    if (failure === "interrupted") h.driver.tick(5001);
    expect(h.published).toHaveLength(1);
    expect(h.sync.status.state).toBe("resyncing");
    expect(h.authority.eventCursor).toBe(501);
    h.heartbeat();
    h.serve();
    await flush();
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 501, blockRevision: 501, downloads: 2 });
    expect(h.published.map(p => p.kind)).toEqual(["baseline", "reload"]);
    expect(h.sync.store?.plants).toEqual(h.authority.plants);
  });

  it("times out an unfinished batch even if older heartbeats keep arriving", async () => {
    const h = harness(499);
    await h.live();
    h.send(grove(h)[0]!);
    h.driver.receive({ type: "heartbeat", epoch: EPOCH, revision: base.revision, serverUnixMillis: 0,
      tick: base.tick, eventCursor: 499, blocks: { revision: 0, fingerprint: h.sync.store!.fingerprint } }, 4000);
    h.driver.tick(5001);
    expect(h.sync.status.state).toBe("resyncing");
    expect(h.downloads).toHaveLength(2);
  });

  it("retains authored collision and visibility through an adopted clear and replacement", async () => {
    const h = harness(499);
    const id = "scn_000001";
    const tree: PublicPlant = { ownerId: id, species: "oak", assetId: "tree.oak", stage: "young",
      support: { x: 24, y: 13, z: 24 }, rotation: 1, width: 2, depth: 1, height: 2, condition: "healthy", products: [] };
    h.authority.plants.push(tree);
    await h.live();
    const old = h.sync.store!;
    const at = { x: 24, y: 15, z: 23 };
    expect(old.plantContains(id, at)).toBe(true);
    expect(old.visibleProp(id)).toBe(false);
    const recruit = { ...tree, ownerId: "scn_999999" };
    h.send(h.commit(500, { cause: "vegetation", tick: 3000, plants: { part: 0, parts: 1,
      upserts: [recruit], removed: [id] }, scenery: [{ id, cleared: true }] }));
    h.heartbeat();
    const store = h.sync.store!, fresh = truth(h.authority);
    expect(store).not.toBe(old);
    expect(store.plantAt(tree.support)).toEqual(recruit);
    expect(store.plantContains(recruit.ownerId, at)).toBe(false);
    expect(store.plantContains(recruit.ownerId, { ...at, z: 25 })).toBe(true);
    for (const owner of [id, recruit.ownerId]) {
      expect(store.plantContains(owner, at)).toBe(fresh.plantContains(owner, at));
      expect(store.visibleProp(owner)).toBe(fresh.visibleProp(owner));
      expect(store.plant(owner)).toEqual(fresh.plant(owner));
    }
    expect(store.isCleared(id)).toBe(true);
    expect(store.visibleProp(id)).toBe(false);
    expect(h.published.at(-1)?.changedPlants).toEqual([id, recruit.ownerId]);
  });

  it("accepts an ahead download over a partial stream and continues after the skipped tail", async () => {
    const h = harness(499);
    h.hello();
    h.snapshot();
    const [first, last] = grove(h);
    h.send(first!);
    h.serve();
    await flush();
    h.heartbeat();
    expect(h.sync.store?.plants).toHaveLength(65);
    h.send(last!);
    h.send(h.quiet(502));
    expect(h.sync.status).toMatchObject({ state: "live", eventCursor: 502, downloads: 1 });
  });

  it("does not reveal a prefix in a download, even before the tail arrives", async () => {
    const h = harness(499);
    h.hello();
    h.snapshot();
    const [first, last] = grove(h);
    h.send(first!);
    h.serve(0, { ...h.authority.download(), eventCursor: 500 });
    await flush();
    expect(h.sync.status.state).toBe("stale");
    expect(h.published).toHaveLength(0);
    h.send(last!);
    h.heartbeat();
    h.timers[0]!.run();
    h.serve();
    await flush();
    expect(h.sync.store?.plants).toHaveLength(65);
  });

  it("uses one reload for an orphaned suffix", async () => {
    const h = harness(499);
    await h.live();
    const [first, last] = grove(h);
    for (const [i, e] of [first!, last!].entries()) {
      const p = (e.payload as BlocksChangedEvent).plants!;
      p.part = i + 1;
      p.parts = 3;
      h.send(e);
    }
    h.heartbeat();
    expect(h.downloads).toHaveLength(2);
    h.serve();
    await flush();
    expect(h.sync.store?.plants).toHaveLength(65);
  });

  it.each([false, true])("joins a named tree's delta at its summary (divergent entity %s)", async divergent => {
    const h = harness(499);
    await h.live();
    const tree = h.driver.store.entities.get("ent_000010")!;
    const updated = structuredClone(tree);
    updated.growth!.stage = "withered";
    const plant: PublicPlant = { ownerId: tree.id, species: "oak", assetId: tree.assetId, stage: divergent ? "mature" : updated.growth!.stage,
      support: { x: 5, y: 2, z: 6 }, width: 2, height: 3, depth: 1, rotation: 0, condition: "wilted", products: [] };
    h.send(h.commit(500, { cause: "vegetation", tick: 3000, plants: { part: 0, parts: 1,
      upserts: [plant], removed: [] } }));
    const revision = base.revision + 1;
    h.receive({ type: "delta", delta: { epoch: EPOCH, worldId: WORLD, revision, baseRevision: base.revision,
      tick: 3000, simMillis: 300000, upserts: [updated] } });
    expect(h.driver.store.entities.get(tree.id)).toEqual(tree);
    h.receive({ type: "heartbeat", epoch: EPOCH, revision, serverUnixMillis: 0, tick: 3000,
      eventCursor: 500, blocks: h.authority.summary() });
    if (divergent) {
      expect(h.sync.status.state).toBe("resyncing");
      expect(h.driver.store.entities.get(tree.id)).toEqual(tree);
      return;
    }
    expect(h.driver.store.entities.get(tree.id)).toEqual(updated);
    expect(h.sync.store!.plant(tree.id)).toEqual(plant);
  });

  it("backfills only the missing final part when a later heartbeat proves the gap", async () => {
    const h = harness(499);
    await h.live();
    const [a, b] = grove(h);
    h.send(a!);
    h.heartbeat();
    expect(h.backfills[0]!.after).toBe(500);
    expect(h.sync.store!.plants).toHaveLength(0);
    h.backfills[0]!.resolve([b!]);
    await flush();
    expect(h.sync.store!.plants).toHaveLength(65);
    expect(h.published.map(p => p.kind)).toEqual(["baseline", "edit"]);
  });
});

it("publishes a same-tick meal after all vegetation parts and the matching entity upsert", async () => {
  const h = harness();
  await h.live();
  const actor = structuredClone(base.entities.find(e => e.id === "ent_000010")!);
  const berry: PublicPlant = { ownerId: actor.id, species: "berry", stage: actor.growth!.stage, assetId: actor.assetId,
    support: { x: 8, y: 5, z: 8 }, width: 1, height: 2, depth: 1, rotation: 0,
    condition: "healthy", products: [{ itemType: "food.berry", fill: "full" }] };
  const tick = 39000;
  for (const [part, plant] of [berry, { ...berry, ownerId: "scn_000010", support: { ...berry.support, x: 16 } }].entries()) {
    h.send(parse("WorldEvent", h.commit(9 + part, { cause: "vegetation", tick,
      plants: { part, parts: 2, upserts: [plant], removed: [] } })));
  }
  const eaten = { ...berry, products: [{ itemType: "food.berry", fill: "partial" as const }] };
  h.send(parse("WorldEvent", h.commit(11, { cause: "eat", tick,
    plants: { part: 0, parts: 1, upserts: [eaten], removed: [] } })));
  actor.resource!.quantity--;
  h.receive({ type: "delta", delta: { worldId: WORLD, epoch: EPOCH, baseRevision: base.revision, revision: base.revision + 1,
    tick, simMillis: tick * 100, upserts: [actor] } });
  expect(h.published).toHaveLength(1);
  expect(h.driver.store.entities.get(actor.id)).not.toEqual(actor);
  h.receive({ type: "heartbeat", epoch: EPOCH, revision: base.revision + 1, tick, eventCursor: 11,
    serverUnixMillis: 0, blocks: h.authority.summary() });
  expect(h.downloads).toHaveLength(1);
  expect(h.published).toHaveLength(2);
  expect(h.driver.store.entities.get(actor.id)).toEqual(actor);
  expect(h.sync.store!.plant(actor.id)).toEqual(eaten);
  expect(h.sync.status.blockRevision).toBe(11);
  expect(h.sync.store!.fingerprint).toBe(truth(h.authority).fingerprint);
});

it("publishes volume-only gather at the same rounded level, then a change to falls", async () => {
  const h = harness();
  await h.live();
  const pool = h.authority.water.find(w => w.id === "wb_pool")!;
  const less = { ...pool, volumeLiters: pool.volumeLiters! - 1 };
  const previous = h.sync.store!.fingerprint;
  expect(sameBody(pool, less)).toBe(false);
  expect(sameSurface(pool, less)).toBe(true);
  const draw = parse("WorldEvent", h.commit(9, { cause: "gather", bodies: [less] }));
  h.send(draw);
  h.send(draw);
  h.heartbeat();
  expect(h.published).toHaveLength(2);
  expect(h.published[1]!.changedBodies).toEqual([pool.id]);
  expect(h.published[1]!.changedChunks).toEqual([]);
  expect(h.sync.store!.fingerprint).not.toBe(previous);
  expect(h.sync.store!.fingerprint).toBe(truth(h.authority).fingerprint);
  const closed = { ...less, falls: [] };
  expect(sameSurface(less, closed)).toBe(false);
  h.send(parse("WorldEvent", h.commit(10, { cause: "flow", bodies: [closed] })));
  h.heartbeat();
  expect(h.published[2]!.changedBodies).toEqual([pool.id]);
  expect(h.sync.store!.water).toEqual(h.authority.water);
  expect(h.sync.store!.fingerprint).toBe(truth(h.authority).fingerprint);
});
