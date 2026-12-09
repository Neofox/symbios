import { ContractValidationError, type BlockWorld, type ResyncReason, type StreamMessage, type WorldEvent } from "@symbios/contracts";
import { streamFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import type { BlocksExpectation } from "../../observer.ts";
import { tinyRules } from "../blocks/test-authority.ts";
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

function setup(opts: { params?: () => Record<string, string> } = {}) {
  FakeSocket.all = [];
  const timers: { run: () => void; millis: number; cancelled: boolean }[] = [];
  const backfills: number[] = [];
  const transport = new WsTransport({
    url: "ws://127.0.0.1:5173/v1/worlds/wld_island/stream",
    resumeParams: opts.params ?? (() => ({})),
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

  it("a non-fatal error frame is delivered and the stream continues", () => {
    const t = setup();
    t.transport.start();
    t.sock().open();
    t.sock().receive({ type: "error", fatal: false, error: { code: "invalid_contract", message: "x" } });
    expect(t.sock().closeCalls).toBe(0);
    expect(t.transport.pump(0)).toHaveLength(1);
  });
});

describe("liveSession", () => {
  function session() {
    FakeSocket.all = [];
    const downloads: (BlocksExpectation | undefined)[] = [];
    const client = {
      async backfill() {
        return [] as WorldEvent[];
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
    const deliver = () => {
      for (const m of s.transport.pump(0)) s.driver.receive(m, 0);
    };
    return { ...s, downloads, timers, deliver };
  }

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
