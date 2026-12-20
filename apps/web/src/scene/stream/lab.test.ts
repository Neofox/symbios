import { describe, expect, it } from "vitest";
import { LabFrameFixtures, LabLayerPageFixtures, LabStartFixtures, streamFixtures } from "@symbios/contracts/fixtures";
import type { WebSocketLike } from "./ws.ts";
import { LabTransport } from "./lab.ts";

function setup(start = LabStartFixtures.plot!) {
  const requests: string[] = [];
  const socket: WebSocketLike = {
    readyState: 1, onopen: null, onmessage: null, onclose: null, onerror: null,
    send: (value) => requests.push(value), close: () => {},
  };
  const lab = new LabTransport(socket, start);
  lab.playing = true;
  const fixture = streamFixtures["island-walk"]!;
  const hello = { ...fixture.find((m) => m.type === "hello")!, worldId: start.manifest.worldId };
  const initial = fixture.find((m) => m.type === "snapshot")!.snapshot;
  const event = fixture.find((m) => m.type === "event")!.event;
  const receive = (m: unknown) => socket.onmessage!({ data: JSON.stringify(m) });
  function snapshot(tick: number, eventCursor = 1) {
    receive({ ...LabFrameFixtures["dry-bank"]!, tick, eventCursor, epoch: hello.epoch });
    receive({ type: "snapshot", snapshot: {
      ...initial, worldId: hello.worldId, blocks: { revision: 0, fingerprint: start.blocks.fingerprint }, tick, simMillis: tick * 100, revision: tick + 1, eventCursor,
    } });
  }
  receive(hello);
  snapshot(0);
  return { lab, requests, receive, snapshot, event: { ...event, worldId: hello.worldId } };
}

describe("browser-paced World Lab", () => {
  it("plays and steps past the products trial duration without recorded results", () => {
    for (const step of [false, true]) {
      const { lab, snapshot, requests } = setup({
        ...LabStartFixtures.plot!, experiment: { caseId: "products", arm: "seed.carrot-eligible" },
      });
      lab.speed = 7200;
      lab.pump(0);
      lab.advance(0, true);
      lab.advance(100, true);
      snapshot(3000);
      lab.pump(101);
      if (step) lab.step();
      else lab.advance(200, true);
      const target = step ? 3001 : 6000;
      expect(requests).toEqual(['{"targetTick":3000}', JSON.stringify({ targetTick: target })]);
      snapshot(target);
      lab.pump(201);
      expect(lab.error).toBeUndefined();
      expect(lab.frame?.tick).toBe(target);
      expect(lab.playing).toBe(!step);
    }
  });

  it("distinguishes same-tick probes from advances and handles a second click before the first reply", () => {
    const { lab, requests, receive } = setup();
    lab.pump(0);
    lab.pause();
    const opening = lab.frame!;
    const replacement = LabFrameFixtures.unknown!;
    if (replacement.probe.status !== "unknown") throw Error("fixture");
    lab.probe(replacement.probe.support);
    expect(lab.probing).toBe(true);
    expect(lab.frame).toBeUndefined();
    lab.probe(LabStartFixtures.plot!.defaultSupport);
    receive({ ...replacement, tick: 0, epoch: opening.epoch });
    lab.pump(1);
    expect(lab.probing).toBe(true);
    expect(lab.frame).toBeUndefined();
    lab.advance(1, true);
    expect(requests).toHaveLength(2);
    receive(opening);
    lab.pump(2);
    expect(lab.probing).toBe(false);
    expect(lab.frame).toEqual(opening);
    lab.step();
    expect(lab.probing).toBe(false);
    lab.stop("Disconnected");
    expect(lab.frame).toBeUndefined();
    expect(lab.probing).toBe(false);
  });

  it("keeps fractional time across frames at 1× without catching up after a pause", () => {
    const { lab, snapshot } = setup();
    lab.speed = 1;
    lab.pump(0);
    lab.advance(0, true);
    lab.advance(160, true);
    expect(lab.requestedTick).toBe(1);
    snapshot(1);
    lab.pump(170);
    lab.advance(220, true);
    expect(lab.requestedTick).toBe(2);
    snapshot(2);
    lab.pump(230);
    lab.pause();
    lab.playing = true;
    lab.advance(10000, true);
    lab.advance(10090, true);
    expect(lab.requestedTick).toBe(2);
    lab.advance(10100, true);
    expect(lab.requestedTick).toBe(3);
  });

  it("waits for the verified scene, never queues a second request and can step one tick while paused", () => {
    const { lab, requests, snapshot } = setup();
    expect(lab.pump(0).map((m) => m.type)).toEqual(["hello", "snapshot"]);
    lab.speed = 600;
    lab.advance(100, false);
    lab.advance(5000, true);
    expect(requests).toEqual([]);
    lab.advance(5100, true);
    lab.advance(5200, true);
    expect(requests).toEqual(['{"targetTick":600}']);
    lab.playing = false;
    snapshot(600);
    lab.pump(5300);
    lab.advance(20000, true);
    expect(requests).toEqual(['{"targetTick":600}']);
    lab.step();
    lab.step();
    expect(requests).toEqual(['{"targetTick":600}', '{"targetTick":601}']);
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

  it("sends bounded batches to the requested tick and permits several events per tick", () => {
    const { lab, requests, receive, snapshot, event } = setup();
    lab.pump(0);
    lab.seek(3002);
    lab.advance(0, true);
    expect(requests).toEqual(['{"targetTick":3000}']);
    for (let i = 0; i < 3002; i++) receive({ type: "event", event: { ...event, tick: 1, simMillis: 100, seq: 2+i } });
    snapshot(3000, 3003);
    expect(lab.pump(1)).toHaveLength(3003);
    lab.advance(2, true);
    expect(requests[1]).toBe('{"targetTick":3002}');
    snapshot(3002, 3003);
    lab.pump(3);
    lab.advance(4, true);
    expect(lab.playing).toBe(false);
    expect(requests).toHaveLength(2);
  });

  it("rejects the 8,193rd event and discards the previous reading on failure", () => {
    const { lab, receive, event } = setup();
    lab.pump(0);
    lab.step();
    for (let i = 0; i < 8192; i++) receive({ type: "event", event: { ...event, tick: 1, simMillis: 100, seq: 2 + i } });
    expect(lab.error).toBeUndefined();
    receive({ type: "event", event: { ...event, tick: 1, simMillis: 100, seq: 8194 } });
    expect(lab.error).toMatch(/sequence/);
    expect(lab.frame).toBeUndefined();
    expect(lab.pump(1)).toEqual([]);
    expect(lab.resumeState().tick).toBe(1);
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

it("keeps paused pages out of the probe and ignores late replies on a replaced checkpoint socket", () => {
  const dry = LabLayerPageFixtures.dry!;
  const start = LabStartFixtures.plot!;
  const runDigest = dry.request.runDigest, inputDigest = "b".repeat(64);
  const requests: string[] = [];
  const open = (): WebSocketLike => ({
    readyState: 1, onopen: null, onmessage: null, onclose: null, onerror: null,
    send(value) { requests.push(value); }, close() {},
  });
  const first = open(), second = open();
  const lab = new LabTransport(first, {
    ...start, runDigest, inputDigest, capabilities: ["layers"],
    checkpoints: [0, 6000].map(tick => ({ tick, file: "lab", fileDigest: runDigest, eventCursor: 1, hash: runDigest,
      runDigest, inputDigest })),
  });
  lab.reopen = () => second;
  const frame = LabFrameFixtures["dry-bank"]!, stream = streamFixtures["island-walk"]!;
  const worldId = start.manifest.worldId;
  const send = (socket: WebSocketLike, value: unknown) => socket.onmessage!({ data: JSON.stringify(value) });
  const visit = (socket: WebSocketLike, epoch: string, tick: number) => {
    send(socket, { ...stream.find(m => m.type === "hello"), epoch, worldId });
    send(socket, { ...start.blocks, epoch, eventCursor: 1 });
    send(socket, { ...frame, tick, epoch, vegetation: { support: start.defaultSupport, ownerId: frame.plants[0]!.ownerId,
      cohorts: [], litterMass: 0, litterNutrients: 0 } });
    send(socket, { type: "snapshot", snapshot: { ...stream.find(m => m.type === "snapshot")!.snapshot, epoch, worldId,
      tick, simMillis: tick * 100, revision: tick + 1, eventCursor: 1, blocks: { revision: 0, fingerprint: start.blocks.fingerprint } } });
    lab.pump(tick);
    lab.advance(tick, true);
    lab.requestLayer({ layer: "depth", generation: 1, width: 1, depth: 1, x: 5, y: 1, z: 7 });
    return JSON.parse(requests.at(-1)!).layer;
  };
  const old = visit(first, "ep_00000001", 0);
  expect(old.tick).toBe(0);
  lab.seek(6000);
  const current = visit(second, "ep_00000002", 6000);
  expect(current.tick).toBe(6000);
  send(first, { ...dry, request: old });
  send(second, { ...dry, request: old });
  expect(lab.takeLayer()).toBeUndefined();
  expect(lab.layerPending).toBe(true);
  send(second, { ...dry, request: current });
  expect(lab.takeLayer()?.request).toEqual(current);
  expect(lab.frame?.tick).toBe(6000);
  expect(lab.pump(6001)).toEqual([]);
  lab.seek(0);
  const opening = visit(second, "ep_00000003", 0);
  lab.step();
  expect(lab.destination).toBe(1);
  lab.advance(6002, true);
  expect(JSON.parse(requests.at(-1)!).layer).toEqual(opening);
  send(second, { ...dry, request: opening });
  expect(lab.takeLayer()).toBeUndefined();
  lab.advance(6003, true);
  expect(JSON.parse(requests.at(-1)!)).toEqual({ targetTick: 1 });
  expect(lab.error).toBeUndefined();
});
