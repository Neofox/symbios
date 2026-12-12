import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { streamFixtures } from "../src/generated/fixtures.ts";
import { CURRENT_PROTOCOL_VERSION } from "../src/generated/registry.ts";
import type { StreamMessage } from "../src/generated/types.ts";
import { type StreamAction, StreamTracker } from "../src/stream.ts";
import { validate } from "../src/validate.ts";

interface Expectation {
  result: "ok" | "resync";
  line?: number;
  reason?: string;
  finalRevision?: number;
  finalEventCursor?: number;
}

const expectations = JSON.parse(
  readFileSync(join(import.meta.dirname, "../../../contracts/v1/fixtures/streams/expectations.json"), "utf8"),
) as Record<string, Expectation>;

function run(messages: readonly StreamMessage[]): { tracker: StreamTracker; actions: StreamAction[] } {
  const tracker = new StreamTracker();
  return { tracker, actions: messages.map((m) => tracker.accept(m)) };
}

describe("recorded stream fixtures", () => {
  it("cover every expectation", () => {
    expect(Object.keys(streamFixtures).sort()).toEqual(Object.keys(expectations).sort());
  });

  for (const [name, messages] of Object.entries(streamFixtures)) {
    const exp = expectations[name];
    it(`${name}: every line is a valid StreamMessage`, () => {
      for (const m of messages) expect(validate("StreamMessage", m).ok).toBe(true);
    });
    it(`${name}: tracker outcome matches expectation`, () => {
      expect(exp).toBeDefined();
      const { tracker, actions } = run(messages);
      const firstResync = actions.findIndex((a) => a.kind === "resync");
      if (exp?.result === "ok") {
        expect(actions.filter((a) => a.kind !== "apply" && a.kind !== "ignore")).toEqual([]);
        expect(tracker.revision).toBe(exp.finalRevision);
        expect(tracker.eventCursor).toBe(exp.finalEventCursor);
      } else {
        expect(firstResync + 1).toBe(exp?.line);
        expect(actions[firstResync]).toEqual({ kind: "resync", reason: exp?.reason });
      }
    });
  }
});

describe("StreamTracker edge cases", () => {
  const walk = streamFixtures["island-walk"] ?? [];
  const hello = walk[0] as Extract<StreamMessage, { type: "hello" }>;
  const snapshot = walk[1] as Extract<StreamMessage, { type: "snapshot" }>;
  const delta = walk[2] as Extract<StreamMessage, { type: "delta" }>;

  it("rejects a snapshot from the pre-freeze peer without adopting its cursors", () => {
    const tracker = new StreamTracker(CURRENT_PROTOCOL_VERSION);
    tracker.accept({ ...hello, protocolVersion: CURRENT_PROTOCOL_VERSION });
    const action = tracker.accept({ ...snapshot, snapshot: { ...snapshot.snapshot, protocolVersion: "1.0.0-draft.1" } });
    expect(action).toMatchObject({ kind: "fatal", error: { code: "incompatible_version" } });
    expect(tracker.revision).toBeUndefined();
    expect(tracker.eventCursor).toBe(0);
    expect(tracker.awaitingSnapshot).toBe(true);
  });

  it("rejects an incompatible protocol version as fatal", () => {
    const t = new StreamTracker();
    const action = t.accept({ ...hello, protocolVersion: "1.99.0" });
    expect(action.kind).toBe("fatal");
  });

  it("ignores duplicate deltas and events", () => {
    const t = new StreamTracker();
    t.accept(hello);
    t.accept(snapshot);
    expect(t.accept(delta)).toEqual({ kind: "apply" });
    expect(t.accept(delta)).toEqual({ kind: "ignore" });
  });

  it("ignores non-advancing deltas even when their base matches", () => {
    const { tracker } = run([hello, snapshot]);
    const baseRevision = snapshot.snapshot.revision;
    for (const revision of [baseRevision, baseRevision - 1]) {
      const message = { ...delta, delta: { ...delta.delta, baseRevision, revision } };
      expect(validate("StreamMessage", message).ok).toBe(true);
      expect(tracker.accept(message)).toEqual({ kind: "ignore" });
      expect(tracker.revision).toBe(baseRevision);
    }
    expect(tracker.accept(delta)).toEqual({ kind: "apply" });
  });

  it("cannot rewind a live projection with a delayed snapshot in the same epoch", () => {
    const { tracker } = run([hello, snapshot, delta]);
    expect(tracker.accept(snapshot)).toEqual({ kind: "ignore" });
    expect(tracker.revision).toBe(delta.delta.revision);
    expect(tracker.awaitingSnapshot).toBe(false);
  });

  it("ignores deltas until a snapshot arrives", () => {
    const t = new StreamTracker();
    t.accept(hello);
    expect(t.accept(delta)).toEqual({ kind: "ignore" });
  });

  it("requests backfill when a durable event is skipped", () => {
    const t = new StreamTracker();
    t.accept(hello);
    t.accept(snapshot);
    const ev = walk.find((m) => m.type === "event") as Extract<StreamMessage, { type: "event" }>;
    const skipped = { ...ev, event: { ...ev.event, seq: snapshot.snapshot.eventCursor + 3 } };
    expect(t.accept(skipped)).toEqual({ kind: "backfill", afterSeq: snapshot.snapshot.eventCursor });
  });

  it("drops the previous epoch's advertised sequence when a restarted log is shorter", () => {
    const t = new StreamTracker();
    t.accept(hello);
    t.accept(snapshot);
    const event = walk.find((m) => m.type === "event") as Extract<StreamMessage, { type: "event" }>;
    const baseline = snapshot.snapshot.eventCursor;
    t.accept({ ...event, event: { ...event.event, seq: baseline + 3 } });
    // A delayed snapshot within this epoch cannot rewind event delivery.
    expect(t.accept(snapshot).kind).toBe("apply");
    expect(t.eventCursor).toBe(baseline + 3);

    const epoch = "ep_restarted";
    t.accept({ ...hello, epoch, resume: "snapshot" });
    const restarted = { ...snapshot, snapshot: { ...snapshot.snapshot, epoch } };
    expect(t.accept(restarted)).toEqual({ kind: "reset_history" });
    expect(t.eventCursor).toBe(baseline);
    expect(t.accept({ ...event, event: { ...event.event, seq: baseline + 1 } })).toEqual({ kind: "apply" });
  });

  it("detects lost deltas from a heartbeat", () => {
    const t = new StreamTracker();
    t.accept(hello);
    t.accept(snapshot);
    const hb: StreamMessage = {
      type: "heartbeat",
      blocks: snapshot.snapshot.blocks,
      serverUnixMillis: 1,
      epoch: hello.epoch,
      tick: 1,
      revision: snapshot.snapshot.revision + 5,
      eventCursor: snapshot.snapshot.eventCursor,
    };
    expect(t.accept(hb)).toEqual({ kind: "resync", reason: "revision_gap" });
    expect(t.awaitingSnapshot).toBe(true);
  });

  it("offers resume parameters only with a usable state", () => {
    const t = new StreamTracker();
    expect(t.resumeParams()).toEqual({});
    t.accept(hello);
    t.accept(snapshot);
    expect(t.resumeParams()).toEqual({ epoch: hello.epoch, revision: String(snapshot.snapshot.revision) });
  });
});
