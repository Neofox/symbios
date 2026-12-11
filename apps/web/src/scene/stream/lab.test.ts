import { describe, expect, it } from "vitest";
import { streamFixtures } from "@symbios/contracts/fixtures";
import type { WebSocketLike } from "./ws.ts";
import { LabTransport } from "./lab.ts";

function setup() {
  const requests: string[] = [];
  const socket: WebSocketLike = {
    readyState: 1, onopen: null, onmessage: null, onclose: null, onerror: null,
    send: (value) => requests.push(value), close: () => {},
  };
  const lab = new LabTransport(socket, "wld_island");
  const fixture = streamFixtures["island-walk"]!;
  const hello = fixture.find((m) => m.type === "hello")!;
  const initial = fixture.find((m) => m.type === "snapshot")!.snapshot;
  const event = fixture.find((m) => m.type === "event")!.event;
  const receive = (m: unknown) => socket.onmessage!({ data: JSON.stringify(m) });
  function snapshot(tick: number, eventCursor = 1) {
    receive({ type: "snapshot", snapshot: {
      ...initial, tick, simMillis: tick * 100, revision: tick + 1, eventCursor,
    } });
  }
  receive(hello);
  snapshot(0);
  return { lab, requests, receive, snapshot, event };
}

describe("browser-paced World Lab", () => {
  it("waits for the verified scene, never queues a second request and can step one tick while paused", () => {
    const { lab, requests, snapshot } = setup();
    expect(lab.pump(0).map((m) => m.type)).toEqual(["hello", "snapshot"]);
    lab.speed = 600;
    lab.advance(100, false);
    lab.advance(5000, true);
    expect(requests).toEqual([]);
    lab.advance(5100, true);
    lab.advance(5200, true);
    expect(requests).toEqual(["600"]);
    lab.playing = false;
    snapshot(600);
    lab.pump(5300);
    lab.advance(20000, true);
    expect(requests).toEqual(["600"]);
    lab.step();
    lab.step();
    expect(requests).toEqual(["600", "601"]);
    snapshot(601);
    lab.pump(20100);
    lab.advance(20200, true);
    expect(lab.playing).toBe(false);
    expect(requests).toHaveLength(2);
  });

  it("holds events for the matching snapshot and rejects events with inconsistent time", () => {
    for (const simMillis of [100, 200]) {
      const { lab, snapshot, receive, event } = setup();
      lab.pump(0);
      lab.step();
      receive({ type: "event", event: { ...event, tick: 1, seq: 2, simMillis } });
      expect(lab.pump(10)).toEqual([]);
      snapshot(1, 2);
      if (simMillis === 100) {
        expect(lab.pump(20).map((m) => m.type)).toEqual(["event", "snapshot"]);
      } else {
        expect(lab.error).toBeTruthy();
        expect(lab.pump(20)).toEqual([]);
      }
    }
  });

  it("stops on mismatched ticks and invalid frames instead of guessing a new baseline", () => {
    const { lab, snapshot } = setup();
    lab.pump(0);
    lab.step();
    snapshot(2);
    expect(lab.pump(10)).toEqual([]);
    expect(lab.error).toBeTruthy();
    const other = setup();
    other.lab.pump(0);
    other.lab.step();
    other.receive({});
    expect(other.lab.error).toBeTruthy();
  });

  it("only times out an outstanding request", () => {
    const { lab } = setup();
    lab.pump(0);
    lab.playing = false;
    lab.pump(50000);
    expect(lab.error).toBeUndefined();
    lab.step();
    lab.pump(50001);
    lab.pump(66000);
    expect(lab.error).toMatch(/timed out/);
  });
});
