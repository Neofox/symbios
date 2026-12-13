import { ContractValidationError, type BlockWorld, type ResyncReason, type StreamMessage, type WorldEvent } from "@symbios/contracts";
import { streamFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import type { BlocksExpectation } from "../../observer.ts";
import type { BlockPublication } from "../blocks/sync.ts";
import { Authority, digAHole, tinyRules, tinyWorld } from "../blocks/test-authority.ts";
import { WsTransport, liveSession, streamUrl, type WebSocketLike } from "./ws.ts";

const fixture = streamFixtures["island-walk"]!;
const [hello, snapshot, delta] = fixture as [StreamMessage, StreamMessage, StreamMessage];
const WORLD = "wld_island";
const flush = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

class FakeSocket implements WebSocketLike {
  static all: FakeSocket[] = [];
  readyState = 0;
  readonly sent: string[] = [];
  closeCalls = 0;
  onopen: (() => void) | null = null;
  onmessage: ((e: { data: unknown }) => void) | null = null;
  onclose: ((e: { code: number }) => void) | null = null;
  onerror: (() => void) | null = null;
  readonly url: string;
  constructor(url: string) {
    this.url = url;
    FakeSocket.all.push(this);
  }
  send(data: string): void {
    this.sent.push(data);
  }
  close(): void {
    this.closeCalls++;
    this.readyState = 2;
  }
  // test controls
  open(): void {
    this.readyState = 1;
    this.onopen?.();
  }
  receive(data: unknown): void {
    this.onmessage?.({ data: typeof data === "string" ? data : JSON.stringify(data) });
  }
  drop(code = 1006): void {
    this.readyState = 3;
    this.onclose?.({ code });
  }
}

function setup(opts: { params?: () => Record<string, string>; maxQueued?: number } = {}) {
  FakeSocket.all = [];
  const timers: { run: () => void; millis: number; cancelled: boolean }[] = [];
  const backfills: number[] = [];
  const transport = new WsTransport({
    url: "ws://127.0.0.1:5173/v1/worlds/wld_island/stream",
    resumeParams: opts.params ?? (() => ({})),
    ...(opts.maxQueued !== undefined ? { maxQueued: opts.maxQueued } : {}),
    source: {
      async backfill(_w, after) {
        backfills.push(after);
        return [] as WorldEvent[];
      },
    },
    worldId: WORLD,
    createSocket: (url) => new FakeSocket(url),
    schedule: (run, millis) => {
      const t = { run, millis, cancelled: false };
      timers.push(t);
      return () => {
        t.cancelled = true;
      };
    },
  });
  const live = () => timers.filter((t) => !t.cancelled);
  const runTimer = () => {
    const t = live().at(-1)!;
    t.cancelled = true;
    t.run();
  };
  const sock = (k = -1) => FakeSocket.all.at(k)!;
  return { transport, timers, backfills, live, runTimer, sock };
}

describe("streamUrl", () => {
  it("maps http(s) origins to ws(s) and appends the resume parameters", () => {
    expect(streamUrl("http://127.0.0.1:5173", WORLD)).toBe("ws://127.0.0.1:5173/v1/worlds/wld_island/stream");
    expect(streamUrl("https://x.example", WORLD)).toBe("wss://x.example/v1/worlds/wld_island/stream");
  });
});

describe("WsTransport", () => {
  it("connects with the tracker's resume parameters", () => {
    const t = setup({ params: () => ({ epoch: "ep_x", revision: "7" }) });
    t.transport.start();
    expect(t.sock().url).toBe("ws://127.0.0.1:5173/v1/worlds/wld_island/stream?epoch=ep_x&revision=7");
  });

  it("delivers validated frames in order through pump", () => {
    const t = setup();
    t.transport.start();
    t.sock().open();
    t.sock().receive(hello);
    t.sock().receive(snapshot);
    t.sock().receive(delta);
    expect(t.transport.pump(0).map((m) => m.type)).toEqual(["hello", "snapshot", "delta"]);
    expect(t.transport.pump(0)).toEqual([]);
  });

  it.each(["snapshot", "delta", "event"] as const)("rejects %s frames before the socket's hello", (type) => {
    const t = setup();
    t.transport.start();
    t.sock().open();
    t.sock().receive(fixture.find((m) => m.type === type)!);
    expect(t.transport.pump(0)).toEqual([]);
    expect(t.sock().closeCalls).toBe(1);
    expect(t.live()).toHaveLength(1);
  });

  it("rejects a second hello on the same socket instead of renewing the snapshot deadline", () => {
    const t = setup();
    t.transport.start();
    t.sock().open();
    t.sock().receive(hello);
    t.transport.pump(0);
    t.sock().receive(hello);
    expect(t.transport.pump(5000)).toEqual([]);
    expect(t.sock().closeCalls).toBe(1);
    expect(t.live()).toHaveLength(1);
  });

  it.each(["hello", "snapshot", "delta", "event"] as const)("refuses a valid %s for another world", (type) => {
    const frame = structuredClone(fixture.find((m) => m.type === type)!);
    const wrong = "wld_other";
    switch (frame.type) {
      case "hello": frame.worldId = wrong; break;
      case "snapshot": frame.snapshot.worldId = wrong; break;
      case "delta": frame.delta.worldId = wrong; break;
      case "event": frame.event.worldId = wrong; break;
      default: throw Error("fixture");
    }
    const t = setup();
    t.transport.start();
    t.sock().open();
    if (type !== "hello") t.sock().receive(hello);
    t.transport.pump(0);
    t.sock().receive(frame);
    expect(t.transport.pump(1)).toEqual([]);
    expect(t.sock().closeCalls).toBe(1);
    expect(t.live()).toHaveLength(1);
  });

  it.each([
    ["bad json", "{nope"],
    ["schema violation", { type: "delta", delta: { revision: "x" } }],
    ["unknown type", { type: "mystery" }],
    ["binary frame", new ArrayBuffer(4)],
  ])("a malformed frame (%s) closes, never reaches the driver and reconnects", (_n, frame) => {
    const t = setup();
    t.transport.start();
    const first = t.sock();
    first.open();
    first.receive(hello);
    first.onmessage?.({ data: frame instanceof ArrayBuffer ? frame : typeof frame === "string" ? frame : JSON.stringify(frame) });
    first.receive(snapshot); // a late frame of the closed socket is ignored
    expect(first.closeCalls).toBe(1);
    expect(t.transport.pump(0).map((m) => m.type)).toEqual(["hello"]);
    expect(t.live()).toHaveLength(1);
    t.runTimer();
    expect(FakeSocket.all).toHaveLength(2);
  });

  it("requestResync sends the resync message on the open socket only", () => {
    const t = setup();
    t.transport.start();
    t.transport.requestResync("revision_gap");
    expect(t.sock().sent).toEqual([]);
    t.sock().open();
    t.transport.requestResync("decode_error");
    expect(t.sock().sent.map((s) => JSON.parse(s))).toEqual([{ type: "resync", reason: "decode_error" }]);
  });

  it("validates the resync message against the ClientMessage contract and never sends an invalid one", () => {
    const t = setup();
    t.transport.start();
    t.sock().open();
    expect(() => t.transport.requestResync("bogus" as ResyncReason)).toThrow(ContractValidationError);
    expect(t.sock().sent).toEqual([]);
  });

  it("backfill uses the event pages of its world", async () => {
    const t = setup();
    await t.transport.backfill(12);
    expect(t.backfills).toEqual([12]);
  });

  it("reconnects after a close with bounded, growing backoff that a hello resets", () => {
    const t = setup();
    t.transport.start();
    const waits: number[] = [];
    for (let k = 0; k < 8; k++) {
      t.sock().drop();
      waits.push(t.live().at(-1)!.millis);
      t.runTimer();
    }
    expect(waits.slice(0, 3)).toEqual([500, 1000, 2000]);
    expect(Math.max(...waits)).toBe(8000);
    expect(waits.at(-1)).toBe(8000);
    t.sock().open();
    t.sock().receive(hello);
    t.sock().drop();
    expect(t.live().at(-1)!.millis).toBe(500);
  });

  it("reports closes to its listeners and a stop prevents reconnecting", () => {
    const t = setup();
    const closed: string[] = [];
    t.transport.onClosed((d) => closed.push(d));
    t.transport.start();
    t.sock().open();
    t.sock().drop(1006);
    expect(closed).toHaveLength(1);
    expect(t.transport.status.state).toBe("reconnecting");
    t.transport.stop();
    expect(t.live()).toHaveLength(0);
    expect(t.transport.status.state).toBe("stopped");
  });

  it("an incompatible_version error is delivered, closes the socket and never reconnects", () => {
    const t = setup();
    t.transport.start();
    t.sock().open();
    t.sock().receive({ type: "error", fatal: true, error: { code: "incompatible_version", message: "server speaks 3.0.0" } });
    expect(t.transport.pump(0).map((m) => m.type)).toEqual(["error"]);
    expect(t.sock().closeCalls).toBe(1);
    expect(t.live()).toHaveLength(0);
    expect(t.transport.status.state).toBe("stopped");
    expect(FakeSocket.all).toHaveLength(1);
  });

  describe("a page that does not pump (a hidden tab draws no animation frames)", () => {
    it("holds at most maxQueued frames: past that it drops them, closes the socket and reconnects at the next pump", () => {
      const t = setup({ maxQueued: 10, params: () => ({ epoch: "ep_x", revision: "100" }) });
      const closed: string[] = [];
      t.transport.onClosed((d) => closed.push(d));
      t.transport.start();
      const first = t.sock();
      first.open();
      first.receive(hello);
      first.receive(snapshot);
      for (let k = 0; k < 50; k++) first.receive(delta);
      expect(first.closeCalls).toBe(1);
      expect(closed).toEqual(["page not drawing: more than 10 frames queued"]);
      expect(t.live()).toHaveLength(0); // nobody would read a new socket either
      expect(t.transport.status.state).toBe("paused");
      expect(FakeSocket.all).toHaveLength(1);
      // The page draws again: nothing piled up, and a new socket resumes at once.
      expect(t.transport.pump(0)).toEqual([]);
      expect(FakeSocket.all).toHaveLength(2);
      expect(t.sock().url).toBe("ws://127.0.0.1:5173/v1/worlds/wld_island/stream?epoch=ep_x&revision=100");
      expect(t.transport.status.state).toBe("connecting");
      t.sock().open();
      t.sock().receive(hello);
      t.sock().receive(snapshot);
      expect(t.transport.pump(0).map((m) => m.type)).toEqual(["hello", "snapshot"]);
      expect(FakeSocket.all).toHaveLength(2);
    });

    it("by default holds about a minute of 10 Hz ticks, however long the page stays hidden", () => {
      const t = setup();
      t.transport.start();
      const first = t.sock();
      first.open();
      first.receive(hello);
      first.receive(snapshot);
      for (let k = 0; k < 5000; k++) first.receive(delta); // over 8 minutes of deltas
      expect(first.closeCalls).toBe(1);
      expect(t.transport.pump(0)).toEqual([]);
      expect(FakeSocket.all).toHaveLength(2);
    });

    it("still delivers a fatal error that arrives with the queue full, and stops for good", () => {
      const t = setup({ maxQueued: 3 });
      t.transport.start();
      t.sock().open();
      t.sock().receive(hello);
      t.sock().receive(snapshot);
      t.sock().receive(delta);
      t.sock().receive({ type: "error", fatal: true, error: { code: "incompatible_version", message: "server speaks 3.0.0" } });
      expect(t.transport.pump(0).map((m) => m.type)).toEqual(["hello", "snapshot", "delta", "error"]);
      expect(t.transport.status.state).toBe("stopped");
      t.transport.pump(0);
      expect(FakeSocket.all).toHaveLength(1);
    });

    it("never reconnects at a pump after stop", () => {
      const t = setup({ maxQueued: 2 });
      t.transport.start();
      t.sock().open();
      t.sock().receive(hello);
      t.sock().receive(snapshot);
      for (let k = 0; k < 5; k++) t.sock().receive(delta);
      expect(t.transport.status.state).toBe("paused");
      t.transport.stop();
      expect(t.transport.pump(0)).toEqual([]);
      expect(FakeSocket.all).toHaveLength(1);
      expect(t.transport.status.state).toBe("stopped");
    });
  });

  it("reconnect replaces the current socket through the backoff, and leaves a scheduled attempt alone", () => {
    const t = setup();
    const closed: string[] = [];
    t.transport.onClosed((d) => closed.push(d));
    t.transport.start();
    const first = t.sock();
    first.open();
    first.receive(hello);
    t.transport.reconnect("no message for 5000 ms");
    expect(first.closeCalls).toBe(1);
    expect(closed).toEqual(["no message for 5000 ms"]);
    expect(t.live().map((x) => x.millis)).toEqual([500]);
    // No socket between attempts: the scheduled attempt stands, and no second socket is opened.
    t.transport.reconnect("no message for 5000 ms");
    expect(closed).toHaveLength(1);
    expect(t.live()).toHaveLength(1);
    t.runTimer();
    expect(FakeSocket.all).toHaveLength(2);
    expect(t.live()).toHaveLength(0);
  });

  it("a non-fatal error frame is delivered and the stream continues", () => {
    const t = setup();
    t.transport.start();
    t.sock().open();
    t.sock().receive({ type: "error", fatal: false, error: { code: "invalid_contract", message: "x" } });
    expect(t.sock().closeCalls).toBe(0);
    t.sock().receive(hello);
    t.sock().receive(snapshot);
    expect(t.transport.pump(0).map((m) => m.type)).toEqual(["error", "hello", "snapshot"]);
  });
});

describe("liveSession", () => {
  /** `history`: the runtime's durable events, served by backfill. */
  function session(history: readonly WorldEvent[] = []) {
    FakeSocket.all = [];
    const downloads: (BlocksExpectation | undefined)[] = [];
    const backfills: number[] = [];
    const client = {
      async backfill(_w: string, after: number) {
        backfills.push(after);
        return history.filter((e) => e.seq > after);
      },
      blocks(_w: string, expect?: BlocksExpectation) {
        downloads.push(expect);
        return new Promise<BlockWorld>(() => {});
      },
    };
    const timers: (() => void)[] = [];
    const s = liveSession({
      worldId: WORLD,
      client,
      rules: tinyRules(),
      origin: "http://127.0.0.1:5173",
      createSocket: (url) => new FakeSocket(url),
      schedule: (run) => {
        timers.push(run);
        return () => {};
      },
      syncSchedule: () => () => {},
    });
    /** One animation frame at `wall`, as dev/main.ts and the scene run it. */
    const deliver = (wall = 0) => {
      for (const m of s.transport.pump(wall)) s.driver.receive(m, wall);
      s.driver.tick(wall);
    };
    return { ...s, downloads, backfills, timers, deliver };
  }

  const snap = (snapshot as Extract<StreamMessage, { type: "snapshot" }>).snapshot;
  const event = (seq: number): WorldEvent => ({
    seq,
    worldId: WORLD,
    tick: snap.tick,
    simMillis: snap.simMillis,
    wallUnixMillis: 0,
    subjectIds: [],
    payload: { type: "simulation_state_changed", state: "running", reason: `event ${seq}` },
  });

  it.each(["upgrade", "hello", "snapshot", "resync"])("reconnects when waiting indefinitely for %s", (phase) => {
    const s = session();
    s.transport.start();
    const a = FakeSocket.all.at(-1)!;
    if (phase !== "upgrade") a.open();
    if (phase === "snapshot" || phase === "resync") a.receive(hello);
    if (phase === "resync") {
      a.receive(snapshot);
      a.receive(streamFixtures["revision-gap"]![3]);
    }
    s.deliver(0);
    if (phase === "resync") expect(s.driver.info.phase).toBe("resyncing");
    s.deliver(100);
    // Traffic while awaiting a snapshot cannot satisfy or renew its deadline.
    if (phase === "snapshot" || phase === "resync") a.receive(delta);
    s.deliver(15_000);
    expect(a.closeCalls).toBe(0);
    s.deliver(15_101);
    expect(a.closeCalls).toBe(1);
    expect(s.driver.info.phase).toBe("disconnected");
    expect(s.timers).toHaveLength(1);
    s.timers[0]!();
    const b = FakeSocket.all.at(-1)!;
    b.open();
    b.receive(hello);
    b.receive(snapshot);
    s.deliver(16_000);
    expect(s.driver.info.phase).toBe("live");
    expect(b.closeCalls).toBe(0);
  });

  it("reconnects even when every overdue pump receives a stale snapshot", () => {
    const s = session();
    s.transport.start();
    const a = FakeSocket.all.at(-1)!;
    a.open();
    const gap = streamFixtures["revision-gap"]!;
    for (const m of gap) a.receive(m);
    s.deliver(0);
    s.deliver(100);
    expect(s.driver.info).toMatchObject({ phase: "resyncing", revision: 101 });
    a.receive(gap[1]); // revision 100, ignored by the tracker
    s.deliver(15_101);
    expect(s.driver.info.phase).toBe("resyncing");
    a.receive(gap[1]);
    s.deliver(15_117);
    expect(s.driver.info.phase).toBe("disconnected");
    expect(a.closeCalls).toBe(1);
    expect(s.timers).toHaveLength(1);
  });

  it("accepts the waiting snapshot on the first pump after a hidden interval", () => {
    const s = session();
    s.transport.start();
    const a = FakeSocket.all.at(-1)!;
    a.open();
    a.receive(hello);
    s.deliver(0);
    s.deliver(50);
    a.receive(snapshot);
    s.deliver(120_000);
    s.deliver(120_016);
    expect(a.closeCalls).toBe(0);
    expect(s.driver.info.phase).toBe("live");
  });

  it("allows a new socket to resume with deltas after its own hello", () => {
    const s = session();
    s.transport.start();
    const a = FakeSocket.all.at(-1)!;
    a.open();
    a.receive(hello);
    a.receive(snapshot);
    s.deliver(0);
    a.drop();
    s.timers[0]!();
    const b = FakeSocket.all.at(-1)!;
    b.open();
    b.receive({ ...hello, resume: "deltas" });
    b.receive(delta);
    s.deliver(600);
    expect(s.driver.info).toMatchObject({ phase: "live", revision: 101 });
    expect(b.closeCalls).toBe(0);
  });

  it("a silent socket: the driver goes stale, and the socket is closed and replaced through the backoff", async () => {
    const s = session();
    s.transport.start();
    const a = FakeSocket.all.at(-1)!;
    a.open();
    a.receive(hello);
    a.receive(snapshot);
    s.deliver(0);
    expect(s.driver.info.phase).toBe("live");
    s.deliver(5000); // 2.5 heartbeats of silence: not yet
    expect(a.closeCalls).toBe(0);
    s.deliver(5001); // a half-open socket: no close ever arrives
    expect(s.driver.info.phase).toBe("disconnected");
    expect(a.closeCalls).toBe(1);
    expect(s.timers).toHaveLength(1);
    s.timers.at(-1)!();
    const b = FakeSocket.all.at(-1)!;
    expect(b).not.toBe(a);
    expect(b.url).toContain(`epoch=${s.driver.info.epoch}&revision=${s.driver.info.revision}`);
    a.receive(delta); // the replaced socket is ignored
    b.open();
    b.receive(hello);
    b.receive(snapshot);
    s.deliver(5600);
    await flush();
    expect(s.driver.info.phase).toBe("live");
    expect(FakeSocket.all).toHaveLength(2);
  });

  it("a driver that goes stale while a reconnect is already scheduled opens no second socket", () => {
    const s = session();
    s.transport.start();
    const a = FakeSocket.all.at(-1)!;
    a.open();
    a.receive(hello);
    a.receive(snapshot);
    s.deliver(0);
    a.receive(delta); // queued before the close
    a.drop(1006);
    s.deliver(0); // the queued delta sets the driver back to live
    expect(s.driver.info.phase).toBe("live");
    expect(s.timers).toHaveLength(1);
    s.deliver(6000); // stale, but no socket to replace: the scheduled attempt stands
    expect(s.timers).toHaveLength(1);
    expect(FakeSocket.all).toHaveLength(1);
    s.timers[0]!();
    expect(FakeSocket.all).toHaveLength(2);
  });

  it("a page hidden for longer than the queue holds resumes from a fresh snapshot, its missed events backfilled", async () => {
    const missed = [42, 43, 44, 45, 46, 47].map(event);
    const s = session(missed);
    s.transport.start();
    const a = FakeSocket.all.at(-1)!;
    a.open();
    a.receive(hello);
    a.receive(snapshot); // revision 100, events through 41
    s.deliver(0);
    // Hidden: no animation frame runs, frames keep arriving.
    for (const e of missed) a.receive({ type: "event", event: e });
    for (let k = 0; k < 1000; k++) a.receive(delta);
    expect(a.closeCalls).toBe(1);
    expect(s.driver.info.phase).toBe("disconnected");
    // Visible again: the first frame reconnects with the cursor the driver holds.
    s.deliver(120_000);
    const b = FakeSocket.all.at(-1)!;
    expect(b).not.toBe(a);
    expect(b.url).toContain(`epoch=${snap.epoch}&revision=100`);
    b.open();
    b.receive(hello);
    b.receive({ type: "snapshot", snapshot: { ...snap, revision: 1300, eventCursor: 47 } });
    s.deliver(120_016);
    await flush();
    expect(s.backfills).toEqual([41]);
    expect(s.driver.info).toMatchObject({ phase: "live", revision: 1300, eventCursor: 47 });
  });

  it("attaches the sync before the first message: the stream's hello and snapshot start the block download", async () => {
    const s = session();
    s.transport.start();
    expect(FakeSocket.all.at(-1)!.url).toBe("ws://127.0.0.1:5173/v1/worlds/wld_island/stream");
    FakeSocket.all.at(-1)!.open();
    FakeSocket.all.at(-1)!.receive(hello);
    FakeSocket.all.at(-1)!.receive(snapshot);
    s.deliver();
    await flush();
    expect(s.driver.info.phase).toBe("live");
    expect(s.downloads).toHaveLength(1);
    expect(s.downloads[0]).toMatchObject({ epoch: s.driver.info.epoch });
  });

  it("a close marks the driver disconnected and the reconnect resumes with the tracker's parameters", async () => {
    const s = session();
    s.transport.start();
    const a = FakeSocket.all.at(-1)!;
    a.open();
    a.receive(hello);
    a.receive(snapshot);
    s.deliver();
    a.drop(1006);
    expect(s.driver.info.phase).toBe("disconnected");
    s.timers.at(-1)!();
    const b = FakeSocket.all.at(-1)!;
    expect(b).not.toBe(a);
    expect(b.url).toContain(`epoch=${s.driver.info.epoch}&revision=${s.driver.info.revision}`);
    b.open();
    b.receive(hello);
    b.receive(snapshot);
    s.deliver();
    await flush();
    expect(s.driver.info.phase).toBe("live");
  });

  it("binds the blocks_changed decoder: a blocks_changed frame reaches the store as an edit publication", async () => {
    FakeSocket.all = [];
    const authority = new Authority(tinyWorld(), snap.epoch);
    authority.advance(8);
    const s = liveSession({
      worldId: authority.worldId,
      client: { backfill: async () => [], blocks: async () => authority.download() },
      rules: tinyRules(),
      origin: "http://127.0.0.1:5173",
      createSocket: (url) => new FakeSocket(url),
      schedule: () => () => {},
      syncSchedule: () => () => {},
    });
    const published: BlockPublication[] = [];
    s.sync.subscribe({ publish: (p) => published.push(p) });
    s.transport.start();
    const a = FakeSocket.all.at(-1)!;
    a.open();
    a.receive({ ...hello, worldId: authority.worldId });
    a.receive({ type: "snapshot", snapshot: { ...snap, worldId: authority.worldId, eventCursor: 8, blocks: authority.summary() } });
    for (const m of s.transport.pump(0)) s.driver.receive(m, 0);
    for (let k = 0; k < 10 && published.length === 0; k++) await flush();
    expect(published.map((p) => p.kind)).toEqual(["baseline"]);
    // The frame is parsed as a StreamMessage by the transport, then decoded by the sync.
    a.receive({ type: "event", event: authority.event(9, digAHole(authority)) });
    for (const m of s.transport.pump(16)) s.driver.receive(m, 16);
    expect(published.map((p) => p.kind)).toEqual(["baseline", "edit"]);
    const edit = published[1]!;
    expect(edit.previous).toBe(published[0]!.store);
    expect(edit.changedChunks).toEqual([3]);
    expect(edit.store).toBe(s.sync.store);
    expect(edit.store.materialAt({ x: 24, y: 13, z: 24 })).toBe(0);
    expect(s.sync.status).toMatchObject({ state: "live", eventCursor: 9, blockRevision: 9 });
    s.detach();
  });

  it("an incompatible_version error ends in the driver's fatal phase without reconnecting", () => {
    const s = session();
    s.transport.start();
    const a = FakeSocket.all.at(-1)!;
    a.open();
    a.receive({ type: "error", fatal: true, error: { code: "incompatible_version", message: "no" } });
    s.deliver();
    expect(s.driver.info.phase).toBe("fatal");
    a.drop(1000);
    expect(FakeSocket.all).toHaveLength(1);
    expect(s.timers).toHaveLength(0);
  });
});
