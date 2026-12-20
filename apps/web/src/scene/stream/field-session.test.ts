import { afterEach, describe, expect, it, vi } from "vitest";
import { LabFrameFixtures, LabLayerPageFixtures, LabStartFixtures, streamFixtures } from "@symbios/contracts/fixtures";
import type { LabStart } from "@symbios/contracts";
import { FieldSession, loadLabStart, resumeLab } from "./field-session.ts";
import { WsTransport, type WebSocketLike } from "./ws.ts";
import { islandPalette } from "../voxel/palette.ts";

const start = LabStartFixtures.plot!;
const base = LabFrameFixtures["dry-bank"]!;
const stream = streamFixtures["island-walk"]!;
const worldId = start.manifest.worldId;
const hello = { ...stream.find(m => m.type === "hello")!, worldId, epoch: base.epoch };
const snapshot = { ...stream.find(m => m.type === "snapshot")!.snapshot, worldId, epoch: base.epoch,
  tick: 0, simMillis: 0, revision: 1, eventCursor: 1, blocks: { revision: 0, fingerprint: start.blocks.fingerprint } };

describe("private field session", () => {
  it("publishes matching lab samples", () => {
    const session = new FieldSession(start);
    session.receive(hello);
    session.receive({ ...base, tick: 0 });
    expect(session.drain()).toEqual([]);
    expect(session.frame).toBeUndefined();
    session.receive({ type: "snapshot", snapshot });
    expect(session.drain().map(m => m.type)).toEqual(["hello", "snapshot"]);
    const reading = session.frame!;
    expect(reading.tick).toBe(snapshot.tick);
    expect(reading.eventCursor).toBe(snapshot.eventCursor);
    // Re-probing the paused tick never goes through StreamDriver again.
    const replacement = LabFrameFixtures.unknown!;
    if (replacement.probe.status !== "unknown") throw Error("fixture");
    session.request({ targetTick: 0, support: replacement.probe.support });
    session.receive({ ...replacement, tick: 0 });
    expect(session.drain()).toEqual([]);
    expect(session.frame?.probe.status).toBe("unknown");
  });

  it("rejects a missing, mismatched or unrequested probe before publishing", () => {
    for (const changed of [undefined, { bundleId: "a".repeat(64) }, { epoch: "ep_other" },
      { tick: 1 }, { eventCursor: 2 }, { probe: { status: "outside", support: { x: 30, y: 1, z: 7 } } }]) {
      const session = new FieldSession(start);
      session.receive(hello);
      expect(() => {
        if (changed) session.receive({ ...base, tick: 0, ...changed });
        session.receive({ type: "snapshot", snapshot });
      }).toThrow();
      expect(session.frame).toBeUndefined();
    }
  });

  it("accepts a snapshot whose block revision is a snow_cover_changed in the batch", () => {
    const session = new FieldSession(start);
    session.receive(hello);
    session.receive({ ...base, tick: 0 });
    session.receive({ type: "snapshot", snapshot });
    session.drain();
    session.request({ targetTick: 1 });
    const step = start.manifest.clock.stepMillis;
    session.receive({ type: "event", event: { seq: 2, worldId, tick: 1, simMillis: step, wallUnixMillis: 0, subjectIds: [],
      payload: { type: "snow_cover_changed", patches: [{ x: 0, z: 0, level: 1 }] } } });
    session.receive({ ...base, tick: 1, eventCursor: 2 });
    // The world fingerprint hashes snow cover, so the authority stamps the snow event's seq.
    session.receive({ type: "snapshot", snapshot: { ...snapshot, tick: 1, simMillis: step, revision: 2, eventCursor: 2,
      blocks: { revision: 2, fingerprint: "0".repeat(16) } } });
    expect(session.drain().map(m => m.type)).toEqual(["event", "snapshot"]);
    expect(session.frame?.tick).toBe(1);
  });

  it("accepts a snapshot whose block revision is a level 0 snow_cover_changed (a deleted patch)", () => {
    const session = new FieldSession(start);
    session.receive(hello);
    session.receive({ ...base, tick: 0 });
    session.receive({ type: "snapshot", snapshot });
    session.drain();
    session.request({ targetTick: 1 });
    const step = start.manifest.clock.stepMillis;
    session.receive({ type: "event", event: { seq: 2, worldId, tick: 1, simMillis: step, wallUnixMillis: 0, subjectIds: [],
      payload: { type: "snow_cover_changed", patches: [{ x: 0, z: 0, level: 0 }] } } });
    session.receive({ ...base, tick: 1, eventCursor: 2 });
    session.receive({ type: "snapshot", snapshot: { ...snapshot, tick: 1, simMillis: step, revision: 2, eventCursor: 2,
      blocks: { revision: 2, fingerprint: "0".repeat(16) } } });
    expect(session.drain().map(m => m.type)).toEqual(["event", "snapshot"]);
    expect(session.frame?.tick).toBe(1);
  });

  it("clears a stale bundle", () => {
    const saved = { ...start.experiment, bundleId: start.bundleId, tick: 81_000, support: start.defaultSupport, speed: 600, playing: false };
    expect(resumeLab(start, saved)).toEqual(saved);
    expect(resumeLab({ ...start, bundleId: "c".repeat(64) }, saved)).toBeUndefined();
    expect(resumeLab({ ...start, experiment: { ...start.experiment, arm: "treatment" } }, saved)).toBeUndefined();
  });
});

it("keeps private fields out of the live observer", () => {
  const socket: WebSocketLike = { readyState: 1, onopen: null, onclose: null, onmessage: null, onerror: null,
    close() {}, send() {} };
  const live = new WsTransport({ worldId, url: "ws://localhost/v1/worlds/wld_test/stream",
    createSocket: () => socket, schedule: () => () => {}, resumeParams: () => ({}), source: { backfill: async () => [] } });
  live.start();
  socket.onmessage!({ data: JSON.stringify(base) });
  expect(live.pump(1)).toEqual([]);
  expect(live.status.state).toBe("reconnecting");
  expect("probe" in live).toBe(false);
  live.stop();
});

describe("lab startup", () => {
  afterEach(() => vi.unstubAllGlobals());
  async function load(change?: (value: LabStart) => void) {
    const value = structuredClone(start);
    value.assetManifest.paletteId = islandPalette.id;
    change?.(value);
    vi.stubGlobal("fetch", vi.fn(async () => Response.json(value)));
    return loadLabStart();
  }
  it("validates an offset, non-island export before scene initialization", async () => {
    expect((await load()).blocks.volume.origin).toEqual({ x: -4, y: -1, z: -4 });
    expect(fetch).toHaveBeenCalledWith("/v1/lab/start", { cache: "no-store", signal: expect.any(AbortSignal) });
  });
  it.each(["request", "headers"])("times out a lab start stalled after the %s", async (after) => {
    vi.stubGlobal("fetch", (_url: string, { signal }: RequestInit) => {
      if (after === "request") {
        return new Promise<Response>((_, reject) => signal?.addEventListener("abort", () => reject(signal.reason)));
      }
      return Promise.resolve(new Response(new ReadableStream({
        start(controller) {
          controller.enqueue(new TextEncoder().encode("{"));
          signal?.addEventListener("abort", () => controller.error(signal.reason));
        },
      })));
    });
    await expect(loadLabStart(undefined, 20)).rejects.toMatchObject({ name: "TimeoutError" });
  }, 1000);
  it("rejects mismatched world, volume, material, catalog, palette and block fingerprint", async () => {
    for (const change of [
      (v: LabStart) => { v.blocks.worldId = "wld_wrong"; },
      (v: LabStart) => { v.manifest.blocks.volume.origin.x++; },
      (v: LabStart) => { v.blocks.materials.reverse(); },
      (v: LabStart) => { v.assetManifest.manifestVersion = "9.0.0"; },
      (v: LabStart) => { v.assetManifest.paletteId = "unavailable"; },
      (v: LabStart) => { v.blocks.fingerprint = "f".repeat(16); },
    ]) await expect(load(change)).rejects.toThrow();
  });
});

const dry = LabLayerPageFixtures.dry!;
const runDigest = dry.request.runDigest;
const inputDigest = "b".repeat(64);

function recording(): LabStart {
  const value = structuredClone(start);
  value.assetManifest.paletteId = islandPalette.id;
  value.runDigest = runDigest;
  value.inputDigest = inputDigest;
  value.checkpoints = [0, 3000].map(tick => ({ tick, eventCursor: 1, file: "start", fileDigest: runDigest,
    hash: runDigest, runDigest, inputDigest }));
  value.capabilities = ["history", "layers"];
  value.runs = [{ key: { ...value.experiment, family: "hydrology", seed: 1 }, runDigest, sites: [], durationTicks: 3000 }];
  return value;
}

describe("recording selection", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("binds a requested digest to the advertised run and its checkpoint span", async () => {
    const run = recording();
    vi.stubGlobal("fetch", vi.fn(async () => Response.json(run)));
    expect((await loadLabStart(runDigest)).runDigest).toBe(runDigest);
    expect(fetch).toHaveBeenLastCalledWith(`/v1/lab/start?runDigest=${runDigest}`, expect.anything());
    await expect(loadLabStart(inputDigest)).rejects.toThrow(/run/);
    run.runs![0]!.durationTicks++;
    await expect(loadLabStart(runDigest)).rejects.toThrow(/run/);
  });

  it("rejects an ambiguous comparison and the wrong default run", async () => {
    const run = recording();
    vi.stubGlobal("fetch", vi.fn(async () => Response.json(run)));
    run.capabilities!.push("comparison");
    run.runs!.unshift({ ...run.runs![0]! });
    await expect(loadLabStart()).rejects.toThrow(/run/);
    run.runs![0]!.runDigest = inputDigest;
    await expect(loadLabStart()).rejects.toThrow(/run/);
    expect((await loadLabStart(runDigest)).runDigest).toBe(runDigest);
  });
});

function pausedSession() {
  const session = new FieldSession(recording(), 3000);
  session.receive(hello);
  session.receive({ ...start.blocks, epoch: base.epoch, eventCursor: 1 });
  session.receive({ ...base, vegetation: { support: start.defaultSupport, ownerId: base.plants[0]!.ownerId,
    cohorts: [], litterMass: 0, litterNutrients: 0 } });
  session.receive({ type: "snapshot", snapshot: { ...snapshot, tick: 3000, revision: 3001, simMillis: 300000 } });
  session.drain();
  return session;
}

describe("private viewport pages", () => {
  it("drops stale identities, heights, and extents without acknowledging a frame or losing the probe", () => {
    const session = pausedSession(), frame = session.frame;
    session.request({ targetTick: 3000, layer: dry.request });
    for (const change of [{ runDigest: inputDigest }, { epoch: "ep_00000002" }, { tick: 3001 }, { eventCursor: 2 },
      { generation: 3 }, { layer: "light" }, { y: 2 }, { x: 4 }, { z: 6 }, { width: 2 }, { depth: 2 }]) {
      session.receive({ ...dry, request: { ...dry.request, ...change } });
      expect(session.takeLayer()).toBeUndefined();
    }
    session.receive(dry);
    expect(session.takeLayer()).toEqual(dry);
    expect(session.takeLayer()).toBeUndefined();
    expect(session.drain()).toEqual([]);
    expect(session.frame).toBe(frame);
  });

  it("refuses oversized queries and mismatched tile counts, order, supports and readings", () => {
    const session = pausedSession();
    expect(() => session.request({ targetTick: 3000, layer: { ...dry.request, depth: 2, width: 129 } })).toThrow();
    const tile = dry.tiles[0]!, sample = tile.sample!;
    const noReading = { x: tile.x, z: tile.z, status: "unknown" };
    for (const tiles of [[tile, tile], [{ ...tile, z: 8 }], [{ ...tile, sample: { ...sample,
      support: { ...sample.support, y: 2 } } }], [{ ...tile, status: "unknown" }], [{ ...noReading, ownerId: "ent_000010" }],
      [{ ...tile, weather: { ...tile.weather, region: "southwest" } }],
      [{ ...noReading, status: "ok" }], [{ ...noReading, status: "ok", sample }], [{ ...tile, extra: true }]]) {
      const paused = pausedSession();
      paused.request({ targetTick: 3000, layer: dry.request });
      expect(() => paused.receive({ ...dry, tiles })).toThrow();
      expect(paused.takeLayer()).toBeUndefined();
    }
  });

  it("keeps only one outstanding request while panning through many extents", () => {
    const session = pausedSession();
    session.request({ targetTick: 3000, layer: dry.request });
    session.cancelLayer();
    expect(session.layerPending).toBe(true);
    expect(() => session.request({ targetTick: 3000, layer: { ...dry.request, generation: 3 } })).toThrow();
    session.receive(dry);
    expect(session.layerPending).toBe(false);
    expect(session.takeLayer()).toBeUndefined();
    session.request({ targetTick: 3000, layer: { ...dry.request, generation: 3 } });
    session.receive(dry);
    expect(session.layerPending).toBe(true);
    expect(session.takeLayer()).toBeUndefined();
  });

  it("discards a canceled page arriving during a same-tick probe", () => {
    const session = pausedSession();
    session.request({ targetTick: 3000, layer: dry.request });
    session.cancelLayer();
    session.request({ targetTick: 3000, support: start.defaultSupport });
    session.receive(dry);
    expect(session.takeLayer()).toBeUndefined();
    expect(session.busy).toBe(true);
  });
});
