import { CURRENT_PROTOCOL_VERSION, type BlockWorld, type WorldSnapshot } from "@symbios/contracts";
import { WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { blocksChangedOf } from "../blocks/events.ts";
import { BlockStore } from "../blocks/store.ts";
import { BlockSync, type BlockPublication } from "../blocks/sync.ts";
import { Authority, buildAWall, digAHole, tinyRules, tinyWorld } from "../blocks/test-authority.ts";
import { StreamDriver } from "../stream/driver.ts";
import { PublicationFeed, PublicationGate } from "./publication-gate.ts";

/** A distinct verified store; the gate compares stores by identity. */
const store = (): BlockStore => BlockStore.fromFull(tinyWorld(), tinyRules());

const pub = (kind: BlockPublication["kind"], next: BlockStore, previous: BlockStore | undefined): BlockPublication => ({
  kind,
  store: next,
  previous,
  changedChunks: [],
  changedBodies: [],
  changedCells: kind === "edit" ? [] : undefined,
  changedScenery: [],
});

describe("PublicationGate (B-M1)", () => {
  it("an edit chained on a rejected baseline is not admitted", () => {
    const gate = new PublicationGate();
    const a = store();
    const first = pub("baseline", a, undefined);
    expect(gate.admit(first)).toBe(true);
    gate.accepted(first);
    // The scene refuses the next baseline (its assets do not fit, say) and keeps drawing `a`.
    const b = store();
    expect(gate.admit(pub("baseline", b, a))).toBe(true);
    gate.rejected();
    expect(gate.admit(pub("edit", store(), b))).toBe(false);
    // The same for a rejected reload.
    const c = store();
    expect(gate.admit(pub("reload", c, b))).toBe(true);
    gate.rejected();
    expect(gate.admit(pub("edit", store(), c))).toBe(false);
    // And for a gate that never accepted anything.
    expect(new PublicationGate().admit(pub("edit", store(), a))).toBe(false);
  });

  it("the next baseline after a rejection is admitted", () => {
    const gate = new PublicationGate();
    const a = store();
    expect(gate.admit(pub("baseline", a, undefined))).toBe(true);
    gate.rejected();
    const b = store();
    const next = pub("baseline", b, a);
    expect(gate.admit(next)).toBe(true);
    gate.accepted(next);
    expect(gate.admit(pub("edit", store(), b))).toBe(true);
    // A reload after a rejection is admitted too.
    gate.rejected();
    const c = store();
    const reload = pub("reload", c, b);
    expect(gate.admit(reload)).toBe(true);
    gate.accepted(reload);
    expect(gate.admit(pub("edit", store(), c))).toBe(true);
  });

  it("an edit whose previous is the accepted store is admitted and advances it", () => {
    const gate = new PublicationGate();
    const a = store();
    gate.accepted(pub("baseline", a, undefined));
    const b = store();
    const e1 = pub("edit", b, a);
    expect(gate.admit(e1)).toBe(true);
    gate.accepted(e1);
    const e2 = pub("edit", store(), b);
    expect(gate.admit(e2)).toBe(true);
    // The store before the accepted edit no longer heads an admissible edit.
    expect(gate.admit(pub("edit", store(), a))).toBe(false);
    gate.accepted(e2);
    // An edit the scene failed to draw stops the chain until a baseline or reload is accepted.
    const e3 = pub("edit", store(), e2.store);
    expect(gate.admit(e3)).toBe(true);
    gate.rejected();
    expect(gate.admit(pub("edit", store(), e3.store))).toBe(false);
    expect(gate.admit(pub("edit", store(), e2.store))).toBe(false);
  });
});

/**
 * A PublicationFeed over a stand-in scene: `failDraw` and `failCheck` pick the publications it
 * cannot draw, or whose assets do not fit; it records what it drew, the reloads and the rejections.
 */
function feed(opts: { failDraw?: (p: BlockPublication) => boolean; failCheck?: (p: BlockPublication) => boolean } = {}) {
  const t = { drawn: [] as BlockPublication[], reloads: 0, rejections: [] as string[] };
  const f = new PublicationFeed({
    check: (p) => {
      if (opts.failCheck?.(p)) throw new Error("the asset catalog does not fit this world");
    },
    draw: (p) => {
      if (opts.failDraw?.(p)) throw new Error("the scene could not draw it");
      t.drawn.push(p);
    },
    reload: () => {
      t.reloads++;
    },
    rejected: (detail) => {
      t.rejections.push(detail);
    },
  });
  return Object.assign(t, { feed: f });
}

describe("PublicationFeed (fix round 1: a rejected edit requests one reload)", () => {
  it("after a rejected edit the sync is asked to reload once, and the next reload is admitted and drawn as a full replace", () => {
    const a = store();
    let bad: BlockStore | undefined;
    const t = feed({ failDraw: (p) => p.store === bad });
    t.feed.receive(pub("baseline", a, undefined));
    const e1 = pub("edit", (bad = store()), a);
    t.feed.receive(e1);
    expect(t.reloads).toBe(1);
    expect(t.rejections).toHaveLength(1);
    // The sync keeps publishing edits on top of the store the scene refused: ignored, silently.
    const e2 = pub("edit", store(), e1.store);
    const e3 = pub("edit", store(), e2.store);
    t.feed.receive(e2);
    t.feed.receive(e3);
    expect(t.reloads).toBe(1);
    expect(t.rejections).toHaveLength(1);
    expect(t.drawn.map((p) => p.kind)).toEqual(["baseline"]);
    // The reload's diff is against the sync's store (e3), not what the scene drew: drawn whole.
    const r = store();
    t.feed.receive(pub("reload", r, e3.store));
    const full = t.drawn.at(-1)!;
    expect(full.kind).toBe("baseline");
    expect(full.store).toBe(r);
    expect(full.changedCells).toBeUndefined();
    expect(full.changedChunks).toEqual([...Array(r.chunkCount).keys()]);
    expect(full.changedBodies).toEqual(r.water.map((b) => b.id));
    expect(full.changedScenery).toEqual(r.clearedScenery());
    // The gate admitted it: the next edit follows it and is drawn as an edit.
    const e4 = pub("edit", store(), r);
    t.feed.receive(e4);
    expect(t.drawn.at(-1)).toBe(e4);
    expect(t.reloads).toBe(1);
  });

  it("a second rejection after that reload does not request another", () => {
    // The reload itself is rejected: hold with the error shown, whatever edits follow.
    {
      const a = store();
      let failing = new Set<BlockStore>();
      const t = feed({ failDraw: (p) => failing.has(p.store) });
      t.feed.receive(pub("baseline", a, undefined));
      const e1 = pub("edit", store(), a);
      failing = new Set([e1.store]);
      t.feed.receive(e1);
      const r = pub("reload", store(), e1.store);
      failing.add(r.store);
      t.feed.receive(r);
      expect(t.rejections).toHaveLength(2);
      t.feed.receive(pub("edit", store(), r.store));
      t.feed.receive(pub("edit", store(), store()));
      expect(t.reloads).toBe(1);
      expect(t.rejections).toHaveLength(2);
      expect(t.drawn.map((p) => p.kind)).toEqual(["baseline"]);
    }
    // The reload is drawn, but the very next edit fails again: no edit was drawn in between, so
    // the scene holds instead of reloading after every edit.
    {
      const a = store();
      const failing = new Set<BlockStore>();
      const t = feed({ failDraw: (p) => failing.has(p.store) });
      t.feed.receive(pub("baseline", a, undefined));
      const e1 = pub("edit", store(), a);
      failing.add(e1.store);
      t.feed.receive(e1);
      const r = store();
      t.feed.receive(pub("reload", r, e1.store));
      expect(t.drawn.at(-1)!.store).toBe(r);
      const e2 = pub("edit", store(), r);
      failing.add(e2.store);
      t.feed.receive(e2);
      t.feed.receive(pub("edit", store(), e2.store));
      expect(t.reloads).toBe(1);
      expect(t.rejections).toHaveLength(2);
    }
  });

  it("a reload the scene could not draw asks for one reload at the first edit ignored after it", () => {
    const a = store();
    const failing = new Set<BlockStore>();
    const t = feed({ failDraw: (p) => failing.has(p.store) });
    t.feed.receive(pub("baseline", a, undefined));
    const r1 = pub("reload", store(), a);
    failing.add(r1.store);
    t.feed.receive(r1);
    expect([t.reloads, t.rejections.length]).toEqual([0, 1]);
    const e1 = pub("edit", store(), r1.store);
    t.feed.receive(e1);
    t.feed.receive(pub("edit", store(), e1.store));
    expect([t.reloads, t.rejections.length]).toEqual([1, 1]);
    const r2 = store();
    t.feed.receive(pub("reload", r2, e1.store));
    expect(t.drawn.at(-1)).toMatchObject({ kind: "baseline", store: r2 });
  });

  it("a later baseline or reload the feed did not request restores the reload allowance", () => {
    // Quiet world: the requested reload is drawn, no edit follows, then a new epoch's baseline.
    {
      const a = store();
      const failing = new Set<BlockStore>();
      const t = feed({ failDraw: (p) => failing.has(p.store) });
      t.feed.receive(pub("baseline", a, undefined));
      const e1 = pub("edit", store(), a);
      failing.add(e1.store);
      t.feed.receive(e1);
      const r = store();
      t.feed.receive(pub("reload", r, e1.store)); // the reload the feed asked for
      expect(t.reloads).toBe(1);
      const b = store();
      t.feed.receive(pub("baseline", b, r)); // unrequested: a new epoch
      expect(t.drawn.at(-1)!.store).toBe(b);
      const e2 = pub("edit", store(), b);
      failing.add(e2.store);
      t.feed.receive(e2);
      expect(t.reloads).toBe(2);
    }
    // Holding: the first edit after the requested reload fails too (no second reload), then an
    // unrequested reload (a reconnect after the sync gave up) is drawn whole and lifts the hold.
    {
      const a = store();
      const failing = new Set<BlockStore>();
      const t = feed({ failDraw: (p) => failing.has(p.store) });
      t.feed.receive(pub("baseline", a, undefined));
      const e1 = pub("edit", store(), a);
      failing.add(e1.store);
      t.feed.receive(e1);
      const r = store();
      t.feed.receive(pub("reload", r, e1.store));
      const e2 = pub("edit", store(), r);
      failing.add(e2.store);
      t.feed.receive(e2);
      t.feed.receive(pub("edit", store(), e2.store));
      expect(t.reloads).toBe(1); // a second failure right after the requested reload: none
      const c = store();
      t.feed.receive(pub("reload", c, e2.store));
      expect(t.drawn.at(-1)).toMatchObject({ kind: "baseline", store: c });
      const e3 = pub("edit", store(), c);
      failing.add(e3.store);
      t.feed.receive(e3);
      expect(t.reloads).toBe(2);
      expect(t.rejections).toHaveLength(3);
    }
    // The requested reload is itself refused: it still answered the request, so a later
    // unrequested baseline drawn cleanly restores the allowance.
    {
      const a = store();
      const failing = new Set<BlockStore>();
      const t = feed({ failDraw: (p) => failing.has(p.store) });
      t.feed.receive(pub("baseline", a, undefined));
      const e1 = pub("edit", store(), a);
      failing.add(e1.store);
      t.feed.receive(e1);
      const r = pub("reload", store(), e1.store);
      failing.add(r.store);
      t.feed.receive(r);
      t.feed.receive(pub("edit", store(), r.store));
      expect(t.reloads).toBe(1);
      const b = store();
      t.feed.receive(pub("baseline", b, r.store));
      const e2 = pub("edit", store(), b);
      failing.add(e2.store);
      t.feed.receive(e2);
      expect(t.reloads).toBe(2);
    }
  });

  it("an edit drawn after the recovery allows one reload for the next rejection", () => {
    const a = store();
    const failing = new Set<BlockStore>();
    const t = feed({ failDraw: (p) => failing.has(p.store) });
    t.feed.receive(pub("baseline", a, undefined));
    const e1 = pub("edit", store(), a);
    failing.add(e1.store);
    t.feed.receive(e1);
    const r = store();
    t.feed.receive(pub("reload", r, e1.store));
    const e2 = pub("edit", store(), r);
    t.feed.receive(e2);
    expect(t.drawn.at(-1)).toBe(e2);
    const e3 = pub("edit", store(), e2.store);
    failing.add(e3.store);
    t.feed.receive(e3);
    expect(t.reloads).toBe(2);
  });

  it("an asset-validation failure never requests a reload", () => {
    const a = store();
    const unfit = new Set<BlockStore>();
    const t = feed({ failCheck: (p) => unfit.has(p.store) });
    t.feed.receive(pub("baseline", a, undefined));
    // A reload whose world the catalog cannot draw: refused, and retrying cannot help.
    const b = pub("reload", store(), a);
    unfit.add(b.store);
    t.feed.receive(b);
    expect(t.rejections).toHaveLength(1);
    const e1 = pub("edit", store(), b.store);
    t.feed.receive(e1);
    t.feed.receive(pub("edit", store(), e1.store));
    expect(t.reloads).toBe(0);
    expect(t.rejections).toHaveLength(1);
    // A later baseline is admitted and checked again; failing again, it still requests nothing.
    const c = pub("baseline", store(), e1.store);
    unfit.add(c.store);
    t.feed.receive(c);
    t.feed.receive(pub("edit", store(), c.store));
    expect(t.reloads).toBe(0);
    expect(t.rejections).toHaveLength(2);
    expect(t.drawn.map((p) => p.store)).toEqual([a]);
    // The first baseline itself unfit: the same.
    const u = feed({ failCheck: () => true });
    const first = store();
    u.feed.receive(pub("baseline", first, undefined));
    u.feed.receive(pub("edit", store(), first));
    expect(u.reloads).toBe(0);
    expect(u.rejections).toHaveLength(1);
  });

  it("with a real BlockSync: a rejected edit reloads the blocks once, and the reload is drawn whole", async () => {
    const EPOCH = "ep_01jf8yzz7q3m2w4k6t8v0b2n4p";
    const base: WorldSnapshot = WorldSnapshotFixtures["island-midmorning"]!;
    const authority = new Authority(tinyWorld(), EPOCH);
    authority.advance(8);
    const downloads: ((w: BlockWorld) => void)[] = [];
    const driver = new StreamDriver({ backfill: async () => [], requestResync: () => {} });
    const sync = new BlockSync({
      worldId: authority.worldId,
      rules: tinyRules(),
      source: {
        blocks: () => {
          const d = Promise.withResolvers<BlockWorld>();
          downloads.push(d.resolve);
          return d.promise;
        },
      },
      changeOf: blocksChangedOf(tinyRules()),
      verify: (world, rules) => BlockStore.load(world, rules, { budgetMillis: Infinity }),
      schedule: () => () => {},
    });
    sync.attach(driver);
    let failNextEdit = false;
    const t = { drawn: [] as BlockPublication[], rejections: [] as string[] };
    const f = new PublicationFeed({
      check: () => {},
      draw: (p) => {
        if (p.kind === "edit" && failNextEdit) {
          failNextEdit = false;
          throw new Error("the scene could not draw the edit");
        }
        t.drawn.push(p);
      },
      reload: () => void sync.reload(),
      rejected: (detail) => t.rejections.push(detail),
    });
    sync.subscribe({ publish: (p) => f.receive(p) });
    const flush = () => new Promise<void>((resolve) => setTimeout(resolve, 0));
    const heartbeat = () =>
      driver.receive({ type: "heartbeat", serverUnixMillis: 0, epoch: EPOCH, tick: base.tick, revision: base.revision, eventCursor: authority.eventCursor, blocks: authority.summary() }, 0);
    driver.receive({ type: "hello", protocolVersion: CURRENT_PROTOCOL_VERSION, worldId: authority.worldId, epoch: EPOCH, serverUnixMillis: 0, stepMillis: 100, heartbeatIntervalMillis: 2000, resume: "snapshot" }, 0);
    driver.receive({ type: "snapshot", snapshot: { ...structuredClone(base), worldId: authority.worldId, epoch: EPOCH, eventCursor: 8, blocks: authority.summary() } }, 0);
    downloads[0]!(authority.download());
    await flush();
    expect(t.drawn.map((p) => p.kind)).toEqual(["baseline"]);

    failNextEdit = true;
    driver.receive({ type: "event", event: authority.event(9, digAHole(authority)) }, 0);
    expect(t.rejections).toHaveLength(1);
    expect(downloads).toHaveLength(2); // the reload, requested from inside the sync's own publish
    expect(sync.status.state).toBe("resyncing");
    // An edit that arrives while the reload runs is buffered by the sync, not drawn.
    driver.receive({ type: "event", event: authority.event(10, buildAWall(authority)) }, 0);
    downloads[1]!(authority.download());
    await flush();
    heartbeat();
    const full = t.drawn.at(-1)!;
    expect(full.kind).toBe("baseline"); // the sync published a reload; the scene drew it whole
    expect(full.store).toBe(sync.store);
    expect(full.store.fingerprint).toBe(authority.download().fingerprint);
    expect(downloads).toHaveLength(2);
    // Edits flow again on top of the store the scene drew.
    driver.receive({ type: "event", event: authority.event(11, { cells: [{ pos: { x: 14, y: 15, z: 20 }, to: "air" }] }) }, 0);
    expect(t.drawn.at(-1)!.kind).toBe("edit");
    expect(t.drawn.at(-1)!.previous).toBe(full.store);
    expect(t.rejections).toHaveLength(1);
  });
});
