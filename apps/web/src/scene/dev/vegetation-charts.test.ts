import { LabTransport } from "../stream/lab.ts";
import { StreamDriver } from "../stream/driver.ts";
import type { WebSocketLike } from "../stream/ws.ts";

import { describe, expect, it, vi } from "vitest";
import { LabFrameFixtures, LabStartFixtures, LabVegetationPageFixtures, streamFixtures } from "@symbios/contracts/fixtures";
import type { LabVegetationSample } from "@symbios/contracts";
import { FieldSession, resumeLab } from "../stream/field-session.ts";
import { fieldReadings } from "./readings.ts";
import { checkPage, hasVegetationSamples, loadCharts, pickSample } from "./vegetation-charts.ts";

const start = LabStartFixtures.plot!;
const frame = LabFrameFixtures["dry-bank"]!;
const page = LabVegetationPageFixtures.empty!;
describe("W4 charts", () => {
  it("times out a results page stalled after the headers", async () => {
    const checkpoints = [{tick:0,eventCursor:1,runDigest:page.runDigest,inputDigest:page.runDigest,hash:page.runDigest,fileDigest:page.runDigest,file:"local"}];
    vi.stubGlobal("fetch", (_url: string, { signal }: RequestInit) => new Response(new ReadableStream({
      start(controller) {
        controller.enqueue(new TextEncoder().encode("{"));
        signal?.addEventListener("abort", () => controller.error(signal.reason));
      },
    })));
    try {
      await expect(loadCharts({} as HTMLElement, {...start, runDigest:page.runDigest, checkpoints}, () => {}, 20))
        .rejects.toMatchObject({ name: "TimeoutError" });
    } finally {
      vi.unstubAllGlobals();
    }
  }, 1000);
  it("charts only a recording whose server has samples, and still reports one it cannot read", async () => {
    expect(hasVegetationSamples({ runDigest: page.runDigest, capabilities: ["vegetation"] })).toBe(true);
    // The home and workshop trips are recordings without samples. A live experiment is no recording.
    expect(hasVegetationSamples({ runDigest: page.runDigest })).toBe(false);
    expect(hasVegetationSamples({ runDigest: page.runDigest, capabilities: ["history", "layers"] })).toBe(false);
    expect(hasVegetationSamples({})).toBe(false);
    const checkpoints = [{tick:0,eventCursor:1,runDigest:page.runDigest,inputDigest:page.runDigest,hash:page.runDigest,fileDigest:page.runDigest,file:"local"}];
    vi.stubGlobal("fetch", async () => new Response("", { status: 500 }));
    try {
      await expect(loadCharts({} as HTMLElement, {...start, runDigest:page.runDigest, checkpoints}, () => {})).rejects.toThrow("Cannot read vegetation samples");
    } finally {
      vi.unstubAllGlobals();
    }
  });
  it("selects a real sample and rejects wrong runs, gaps and misordered samples", () => {
    let selectedTick = -1;
    const samples = [0,72000,144000].map(tick => ({tick} as LabVegetationSample));
    pickSample(samples, 0.5, tick => { selectedTick = tick; });
    expect(selectedTick).toBe(72000);
    for (const fraction of [-1, 2, NaN]) expect(() => pickSample(samples, fraction, () => {})).toThrow();
    for (const bad of [{runDigest:"b".repeat(64)}, {cursor:2}, {nextCursor:1}, {samples: samples.toReversed()}])
      expect(() => checkPage({...page,samples,...bad},page.runDigest,0,-1)).toThrow();
  });
  it("rejects wrong resume and field cursors", () => {
    const saved = {...start.experiment,bundleId:start.bundleId,tick:0,support:start.defaultSupport,speed:1,playing:false};
    expect(resumeLab({...start,runDigest:page.runDigest}, saved)).toBeUndefined();
    const session = new FieldSession(start);
    session.receive({...streamFixtures["island-walk"]!.find(m=>m.type==="hello")!,worldId:start.manifest.worldId,epoch:frame.epoch});
    expect(() => session.receive({...frame,tick:0,eventCursor:2})).toThrow();
  });
  it("keeps replacement and death on the pinned elevation", () => {
    const p = frame.plants[0]!;
    const deck = {...p,support:{...p.support,y:p.support.y+4}};
    for (const ownerId of ["scn_000001",undefined,"scn_000002"]) {
      const plants=ownerId?[deck,{...p,ownerId}]:[deck];
      expect(fieldReadings({...frame,plants}).plants.map(x=>x.id)).toEqual(ownerId?[ownerId]:[]);
    }
  });
});

it("W4 charts reset history without backfill, reject stale sockets and out-of-range seeks", () => {
  const makeSocket = (): WebSocketLike => ({
    readyState: 1, onopen: null, onmessage: null, onclose: null, onerror: null, close() {}, send() {},
  });
  const { runDigest } = page;
  const checkpoints = [0,72000].map(tick => ({tick,eventCursor:tick+1,runDigest,inputDigest:runDigest,hash:runDigest,fileDigest:runDigest,file:"local"}));
  const old = makeSocket();
  const lab = new LabTransport(old,{...start,runDigest,checkpoints});
  lab.reopen = makeSocket;
  expect(() => lab.seek(72001)).toThrow();
  lab.seek(72000);
  old.onmessage!({data:"malformed"});
  old.onclose!({code:1006});
  expect(lab.error).toBeUndefined();
  const driver = new StreamDriver(lab);
  const initial = streamFixtures["island-walk"]!.find(m=>m.type==="snapshot")!.snapshot;
  driver.receive({type:"snapshot",snapshot:{...initial,eventCursor:1}},0);
  driver.restartLabHistory();
  driver.receive({type:"snapshot",snapshot:{...initial,epoch:"ep_00000000000000000002",eventCursor:4000}},1);
  expect(driver.info.backfillCount).toBe(0);
  expect(driver.info.eventCursor).toBe(4000);
  expect(lab.error).toBeUndefined();
});


it("W4 charts distinguish a newborn without root data from measured darkness", () => {
  const plant = {...frame.plants[0]!,ageMs:0,lightPermille:0,effectiveLightPermille:0};
  const birth = {...frame,tick:3000,plants:[plant]};
  expect(fieldReadings(birth).plants[0]?.pending).toBe(true);
  expect(fieldReadings(birth,new Set([plant.ownerId])).plants[0]?.pending).toBe(false);
  const later = fieldReadings({...birth,plants:[{...plant,ageMs:300000}]}).plants[0]!;
  expect(later.pending).toBe(false);
  expect(later.light).toBe("0% → 0%");
});
