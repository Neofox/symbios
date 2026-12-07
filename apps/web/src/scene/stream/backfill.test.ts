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
    receive({ type: "heartbeat", epoch: snapshot.epoch, revision: snapshot.revision, tick: snapshot.tick, eventCursor: 16, serverUnixMillis: 100 });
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

  it("checks a regressed snapshot after restart and resyncs a confirmed replacement log", async () => {
    const { driver, requests, resyncs, restart, sendEvent, delivered } = delayedTransport();
    sendEvent(9);
    restart("ep_restarted", 1);
    sendEvent(10); // a reused sequence cannot be delivered before the probe returns
    expect(delivered).toEqual([9]);
    expect(requests.map((r) => r.after)).toEqual([9]);
    requests[0]!.reject(new ObserverHttpError(409, undefined));
    await Promise.resolve();
    expect(resyncs).toEqual(["history_conflict"]);
    expect(driver.store.recentEvents).toEqual([]);
    restart("ep_restarted", 10);
    sendEvent(11);
    expect(driver.store.recentEvents.map((e) => e.seq)).toEqual([11]);
  });

  it("retries a cursor check after an HTTP failure without clearing history", async () => {
    const { driver, requests, resyncs, restart, receive, sendEvent, delivered } = delayedTransport();
    sendEvent(9);
    const epoch = "ep_restarted";
    restart(epoch, 3);
    requests[0]!.reject(new ObserverHttpError(503, undefined));
    await Promise.resolve();
    expect(resyncs).toEqual(["manual"]);
    expect(driver.store.recentEvents.map((e) => e.seq)).toEqual([9]);
    receive({ type: "snapshot", snapshot: { ...snapshot, epoch, eventCursor: 3 } });
    expect(requests.map((r) => r.after)).toEqual([9, 9]);
    requests[1]!.resolve([]);
    await Promise.resolve();
    sendEvent(10);
    expect(delivered).toEqual([9, 10]);
  });

  it("keeps a verified cursor and ignores a superseded rollback check", async () => {
    const { driver, requests, resyncs, restart, sendEvent, delivered } = delayedTransport();
    sendEvent(9);
    restart("ep_first_restart", 3);
    driver.disconnected("socket closed");
    restart("ep_next_restart", 2);
    sendEvent(10);
    expect(requests.map((r) => r.after)).toEqual([9, 9]);
    requests[0]!.reject(new ObserverHttpError(409, undefined));
    await Promise.resolve();
    expect(resyncs).toEqual([]);
    expect(delivered).toEqual([9]);
    requests[1]!.resolve([]);
    await Promise.resolve();
    expect(delivered).toEqual([9, 10]);
    expect(driver.info.eventCursor).toBe(10);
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
