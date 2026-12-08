import type { ResyncReason, StreamMessage, WorldEvent } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import island from "../../../../../assets/source/terrain/island.terrain.ts";
import { ObserverHttpError } from "../../observer.ts";
import { DayStream } from "../fixtures/day-stream.ts";
import { StreamDriver } from "./driver.ts";
import { ReplayTransport } from "./replay.ts";

const day = new DayStream(island.build());
const snapshot = day.snapshotAt(3_660_000); // 60 seconds into the day, after event 8
const event = (seq: number) => day.history[seq - 1]!;

function delayedTransport(cursor = 8) {
  const resyncs: ResyncReason[] = [];
  const requests: { after: number; resolve: (events: WorldEvent[]) => void; reject: (error: Error) => void }[] = [];
  const driver = new StreamDriver({
    backfill(after) {
      const request = Promise.withResolvers<WorldEvent[]>();
      requests.push({ after, ...request });
      return request.promise;
    },
    requestResync(reason) {
      resyncs.push(reason);
    },
  });
  const delivered: number[] = [];
  driver.addListener({ event: (e) => delivered.push(e.seq) });
  const receive = (msg: StreamMessage) => driver.receive(msg, 100);
  const sendSnapshot = (eventCursor: number) => receive({ type: "snapshot", snapshot: { ...snapshot, eventCursor } });
  const sendEvent = (seq: number) => receive({ type: "event", event: event(seq) });
  sendSnapshot(cursor);
  const restart = (epoch: string, eventCursor: number) => {
    const hello = day.messages[0]!;
    if (hello.type !== "hello") throw new Error("missing hello");
    receive({ ...hello, epoch, resume: "snapshot" });
    receive({ type: "snapshot", snapshot: { ...snapshot, epoch, eventCursor } });
  };
  return { driver, requests, resyncs, delivered, receive, sendSnapshot, sendEvent, restart };
}

describe("durable replay history", () => {
  it("serves and publishes only events committed by the reconnect time", async () => {
    let wall = 0;
    const transport: ReplayTransport = new ReplayTransport(day.from(snapshot.simMillis), {
      history: day.history,
      resyncSnapshot: () => day.snapshotAt(transport.simAt(wall)),
    });
    const driver = new StreamDriver(transport);
    const pump = (time: number) => {
      wall = time;
      for (const msg of transport.pump(wall)) driver.receive(msg, wall);
    };

    pump(0);
    pump(3_000);
    transport.disconnect(wall);
    driver.disconnected("socket closed");
    transport.reconnect(14_000, driver.resumeParams(), true);
    pump(14_000);
    pump(14_120);
    await Promise.resolve();

    expect(driver.info.eventCursor).toBe(11);
    expect(driver.store.recentEvents.map((e) => e.seq)).toEqual([9, 10, 11]);
    expect((await transport.backfill(8)).map((e) => e.seq)).toEqual([9, 10, 11]);
  });

  it("delivers overlapping live and fetched events exactly once through the advertised cursor", async () => {
    const { driver, receive, requests, sendEvent, delivered } = delayedTransport();
    sendEvent(11);
    sendEvent(12);
    sendEvent(15);
    sendEvent(11);
    receive({ type: "heartbeat", blocks: snapshot.blocks, epoch: snapshot.epoch, revision: snapshot.revision, tick: snapshot.tick, eventCursor: 16, serverUnixMillis: 100 });
    expect(delivered).toEqual([]);
    expect(driver.info.eventCursor).toBe(8);

    requests[0]!.resolve(day.history.slice(8)); // the HTTP log already has later events
    await Promise.resolve();
    expect(requests).toHaveLength(1);
    expect(delivered).toEqual([9, 10, 11, 12, 13, 14, 15, 16]);
    sendEvent(16);
    sendEvent(17);
    expect(driver.store.recentEvents.map((e) => e.seq)).toEqual([...delivered]);
    expect(delivered).toEqual([9, 10, 11, 12, 13, 14, 15, 16, 17]);
  });

  it("continues from the delivered sequence if a second gap opens during a fetch", async () => {
    const { requests, sendEvent, delivered } = delayedTransport();
    sendEvent(11);
    sendEvent(14);
    expect(requests).toHaveLength(1);
    requests[0]!.resolve([event(9), event(10)]);
    await Promise.resolve();
    expect(delivered).toEqual([9, 10, 11]);
    expect(requests.map((r) => r.after)).toEqual([8, 11]);
    requests[1]!.resolve([event(12), event(13)]);
    await Promise.resolve();
    expect(delivered).toEqual([9, 10, 11, 12, 13, 14]);
  });

  it("retries an incomplete backfill from the last delivered event, including cursor zero", async () => {
    const { driver, requests, resyncs, sendSnapshot, delivered } = delayedTransport(0);
    sendSnapshot(3);
    expect(requests.map((r) => r.after)).toEqual([0]);
    requests[0]!.resolve([event(1)]);
    await Promise.resolve();
    expect(driver.info.phase).toBe("resyncing");
    expect(driver.info.eventCursor).toBe(1);
    expect(resyncs).toEqual(["manual"]);

    sendSnapshot(3);
    requests[1]!.resolve([event(2), event(3)]);
    await Promise.resolve();
    expect(delivered).toEqual([1, 2, 3]);
    expect(driver.info.phase).toBe("live");
  });

  it("resumes interrupted history without letting a stale rejection invalidate the new connection", async () => {
    const { driver, requests, sendEvent, sendSnapshot, delivered } = delayedTransport();
    sendEvent(11);
    driver.disconnected("socket closed");
    sendSnapshot(11);
    requests[0]!.reject(new ObserverHttpError(409, undefined));
    await Promise.resolve();
    expect(driver.info.phase).toBe("live");
    requests[1]!.resolve(day.history.slice(8));
    await Promise.resolve();
    expect(delivered).toEqual([9, 10, 11]);
  });

  it("keeps the durable cursor across an epoch change and ignores the old reply", async () => {
    const { driver, receive, requests, sendEvent, delivered } = delayedTransport();
    sendEvent(11);
    const hello = day.messages[0]!;
    if (hello.type !== "hello") throw new Error("missing hello");
    const epoch = "ep_restarted";
    receive({ ...hello, epoch, resume: "snapshot" });
    receive({ type: "snapshot", snapshot: { ...snapshot, epoch, eventCursor: 12 } });
    requests[1]!.resolve(day.history.slice(8));
    await Promise.resolve();
    requests[0]!.resolve(day.history.slice(8));
    await Promise.resolve();
    expect(delivered).toEqual([9, 10, 11, 12]);
    expect(driver.info.eventCursor).toBe(12);
  });

  it("continues live when retransmissions close a gap before HTTP fails", async () => {
    const { driver, requests, sendEvent, delivered } = delayedTransport();
    sendEvent(11);
    sendEvent(10);
    sendEvent(9);
    requests[0]!.reject(new Error("connection timeout"));
    await Promise.resolve();
    expect(driver.info.phase).toBe("live");
    expect(delivered).toEqual([9, 10, 11]);
    expect(driver.info.resyncCount).toBe(0);
  });

  it("starts a new history when a restarted world reuses an old event sequence", async () => {
    const { driver, receive, requests, resyncs, restart } = delayedTransport();
    const send = (seq: number, tick: number) => receive({ type: "event", event: { ...event(seq), tick, simMillis: tick * 100 } });
    send(9, 3000);
    restart("ep_restarted", 8);
    send(9, 11);
    send(10, 12);

    // A read after 9 can already return 200 with event 10 on the new log.
    // Its success cannot establish that the old event 9 belongs to this log.
    for (const request of requests) request.resolve([{ ...event(10), tick: 12, simMillis: 1200 }]);
    await Promise.resolve();

    expect(driver.store.recentEvents.map((e) => [e.seq, e.tick])).toEqual([[9, 11], [10, 12]]);
    expect(requests).toHaveLength(0);
    expect(resyncs).toEqual([]);
    expect(driver.info.eventCursor).toBe(10);
  });

  it.each([9, 10])("drops pending events and old HTTP replies on restart at cursor %i", async (baseline) => {
    const { driver, requests, resyncs, restart, sendEvent, delivered } = delayedTransport();
    sendEvent(9);
    sendEvent(12); // 12 advertised, 9 delivered, HTTP still running
    restart("ep_restarted", baseline);
    sendEvent(baseline + 1);
    requests[0]!.resolve(day.history.slice(9));
    for (const request of requests.slice(1)) request.resolve([]);
    await Promise.resolve();
    expect(requests.map((r) => r.after)).toEqual([9]); // only the old request
    expect(resyncs).toEqual([]);
    expect(delivered).toEqual([9, baseline + 1]);
    expect(driver.store.recentEvents.map((e) => e.seq)).toEqual([baseline + 1]);
    expect(driver.info.eventCursor).toBe(baseline + 1);
  });

  it("keeps delivered history when a snapshot in the same epoch lags the stream", () => {
    const { driver, requests, sendEvent, sendSnapshot } = delayedTransport();
    sendEvent(9);
    sendSnapshot(3);
    sendEvent(10);
    expect(requests).toHaveLength(0);
    expect(driver.store.recentEvents.map((e) => e.seq)).toEqual([9, 10]);
    expect(driver.info.eventCursor).toBe(10);
  });

  it("requests a manual resync on a temporary backfill failure", async () => {
    const { driver, requests, resyncs, sendEvent } = delayedTransport();
    sendEvent(9);
    sendEvent(12);
    requests[0]!.reject(new ObserverHttpError(503, undefined));
    await Promise.resolve();
    expect(resyncs).toEqual(["manual"]);
    expect(driver.store.recentEvents.map((e) => e.seq)).toEqual([9]);
  });

  it("gives up on a gap whose retry also fails and continues from the next snapshot", async () => {
    const { driver, requests, resyncs, sendEvent, sendSnapshot, delivered } = delayedTransport();
    sendEvent(9);
    sendEvent(12);
    requests[0]!.reject(new ObserverHttpError(503, undefined));
    await Promise.resolve();
    sendSnapshot(12);
    expect(requests.map((r) => r.after)).toEqual([9, 9]);
    requests[1]!.reject(new ObserverHttpError(503, undefined));
    await Promise.resolve();
    expect(resyncs).toEqual(["manual", "manual"]);

    // The second resync's snapshot becomes the new baseline: no third fetch, no endless reload.
    sendSnapshot(12);
    expect(requests).toHaveLength(2);
    expect(driver.info.phase).toBe("live");
    expect(driver.info.eventCursor).toBe(12);
    sendEvent(13);
    expect(delivered).toEqual([9, 13]);
    expect(driver.store.recentEvents.map((e) => e.seq)).toEqual([9, 13]);
  });

  it("a conflicting log starts fresh at the replacement snapshot", async () => {
    const { driver, requests, resyncs, sendEvent, sendSnapshot, delivered } = delayedTransport();
    sendEvent(9);
    sendEvent(12);
    requests[0]!.reject(new ObserverHttpError(409, undefined));
    await Promise.resolve();
    expect(resyncs).toEqual(["history_conflict"]);
    sendSnapshot(2);
    sendEvent(3);
    expect(driver.info.eventCursor).toBe(3);
    expect(driver.store.recentEvents.map((e) => e.seq)).toEqual([3]);
    expect(delivered).toEqual([9, 3]);
  });
});
