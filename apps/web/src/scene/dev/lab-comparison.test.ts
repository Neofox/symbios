import { expect, it, vi } from "vitest";
import { LabFrameFixtures, LabHistoryPageFixtures, streamFixtures } from "@symbios/contracts/fixtures";
import type { LabHistorySample, LabRunInfo } from "@symbios/contracts";
import {
  checkHistory, comparisonDelta, EventMarks, HistoryWindow, measure, traceSegments,
} from "./lab-comparison.ts";

const page = LabHistoryPageFixtures.bank!;
const observed = page.samples[0]!;
const frame = LabFrameFixtures["dry-bank"]!;
const site = observed.sites[0]!;
const origin = { ...observed, tick: 0 };
const end = { ...observed, tick: 6000, births: 5 };
const run: LabRunInfo = {
  runDigest: page.runDigest, sites: [{ name: site.name, support: site.support }], durationTicks: 6000,
  key: { family: "hydrology", caseId: "sites", arm: "control", seed: 1 },
};
const opening = { ...page, cursor: 0, nextCursor: 1, samples: [origin] };
const selection = { bed: site.support, site, weather: "northwest", region: "global", species: "pine" } as const;

it("rejects a wrong digest, cursor, order, absent site, unpinned height or missing final tick", () => {
  const middle = { ...page, samples: [origin, observed], cursor: 0 };
  checkHistory(middle, run, 3000);
  const high = { ...site.support, y: 5 };
  for (const edit of [
    { runDigest: "b".repeat(64) }, { cursor: 2 }, { nextCursor: 3 }, { samples: [origin, origin] },
    { samples: [origin, { ...observed, sites: [] }] },
    { samples: [origin, { ...observed, sites: [{ ...site, support: high }] }] },
    { samples: [origin, { ...observed, sites: [{ ...site, sample: { ...site.sample!, support: high } }] }] },
    { samples: [origin, { ...observed, sites: [{ ...site, plant: { ...frame.plants[0]!, support: high } }] }] },
    { samples: [origin, { ...observed, environments: Array(4).fill(observed.environments[0]) }] },
  ]) expect(() => checkHistory({ ...middle, ...edit }, run, 3000)).toThrow();
  expect(() => checkHistory({ runDigest: page.runDigest, samples: [origin], cursor: 0 }, run, 0)).toThrow();
  expect(() => checkHistory(middle, run, 6000)).toThrow();
  expect(() => checkHistory(page, run, 0)).toThrow();
  expect(() => checkHistory({ ...page, nextCursor: 2 }, run, 3000)).toThrow();
});

it("discards a late history page after a rewind and keeps the previous interval across pages", async () => {
  const waiting = Promise.withResolvers<Response>();
  const tail = { cursor: 1, runDigest: run.runDigest, samples: [observed, end] };
  const fetchPage = vi.fn().mockResolvedValueOnce(Response.json(opening))
    .mockReturnValueOnce(waiting.promise).mockResolvedValueOnce(Response.json(tail));
  vi.stubGlobal("fetch", fetchPage);
  try {
    const history = new HistoryWindow(run);
    await history.seek(0);
    const late = history.seek(6000);
    await history.seek(0);
    waiting.resolve(Response.json(tail));
    await late;
    expect(history.samples[0]?.tick).toBe(0);
    await history.seek(6000);
    expect(history.samples[0]?.tick).toBe(6000);
    expect(history.previous?.tick).toBe(3000);
    expect(fetchPage.mock.calls[0]?.[0]).toContain("cursor=0");
    expect(fetchPage.mock.calls[1]?.[0]).toContain("tick=6000");
    expect(fetchPage.mock.calls[1]?.[0]).toContain("count=256");
    expect(fetchPage.mock.calls[1]?.[0]).not.toContain("cursor");
  } finally {
    vi.unstubAllGlobals();
  }
});

it("shows a delta only at equal time, unit, metric, subject and exact elevation", () => {
  const a = measure("condition", selection, observed, undefined, frame)!;
  const b = measure("condition", selection, observed, undefined, {
    ...frame, plants: [{ ...frame.plants[0]!, conditionPermille: 687 }],
  })!;
  expect(comparisonDelta(a, b)).toBeCloseTo(23.7);
  expect(comparisonDelta(a, undefined)).toBeUndefined();
  for (const changed of [{ tick: 21 }, { unit: "‰" }, { metric: "moisture" as const }, { subject: "other" }]) {
    expect(comparisonDelta(a, { ...b, ...changed })).toBeUndefined();
  }
  const deck = { ...selection, bed: { ...site.support, y: 3 } };
  expect(measure("water", deck, observed, undefined, frame)).toBeUndefined();
  expect(measure("uptake", selection, { ...observed, sites: [{ ...site, uptakeMl: 33 }] }, undefined,
    { ...frame, eventCursor: 3 })).toBeUndefined();
  expect(measure("water", selection, undefined, undefined, frame)?.value).toBe(200000);
  expect(measure("water", selection, observed)).toBeUndefined(); // stone, no root zone
  expect(measure("film", selection, observed)?.value).toBe(0);
});

it("retains zero and splits a trace at a missing site or sample, including isolated points", () => {
  const high = { ...observed, tick: 6000, sites: [{ ...site, sample: { ...site.sample!, filmMl: 25 } }] };
  const series = [origin, { ...observed, sites: [{ ...run.sites[0]! }] }, high];
  const readings = series.map(row => measure("film", selection, row));
  const segments = traceSegments([0, 3000, 6000], readings);
  expect(segments.map(s => s.map(r => r.value))).toEqual([[0], [25]]);
  expect(traceSegments([0, 3000, 6000], [readings[0], readings[2]])).toEqual(segments);
});

it("counts interval births and deaths, rejects unlike windows and omits the opening interval", () => {
  const prior = { ...origin, births: 8, deaths: 9 };
  const later = { ...observed, births: 10, deaths: 12 };
  const born = measure("births", selection, later, prior)!;
  expect(born.value).toBe(2);
  expect(measure("deaths", selection, later, prior)?.value).toBe(3);
  expect(measure("births", selection, prior)).toBeUndefined();
  expect(comparisonDelta(born, measure("births", selection, later, { ...prior, tick: 1 }))).toBeUndefined();
});

it("compares actual regional weather and keeps zero when the whole population is absent", () => {
  expect(measure("precipitation", selection, observed)?.value).toBe(12);
  expect(measure("air", selection, observed)).toBeUndefined();
  expect(measure("abundance", selection, observed)?.value).toBe(0);
  const sterile: LabHistorySample = { ...observed, regions: [{ region: "global", eligibleFaces: 0, canopyFaces: 0, species: [] }] };
  expect(measure("richness", selection, sterile)?.value).toBe(0);
  expect(measure("share", selection, sterile)).toBeUndefined();
});

it("drops latest event labels on rewind and never calls a later flow the first after a checkpoint", () => {
  const message = streamFixtures["breach-the-lake"]!.find(m => m.type === "event" &&
    m.event.payload.type === "blocks_changed" && m.event.payload.cause === "flow");
  if (message?.type !== "event") throw Error("flow fixture");
  const marks = new EventMarks();
  marks.eventBaseline(1);
  marks.event({ ...message.event, tick: 25 });
  expect(marks.at(25)).toContainEqual({ label: "First flow", tick: 25 });
  expect(marks.at(20)).toEqual([]);
  marks.eventBaseline(20);
  expect(marks.at(20)).toEqual([]);
  expect(marks.at(72000)).toContainEqual({ label: "First flow", tick: 25 });
  const late = new EventMarks();
  late.eventBaseline(20);
  late.event({ ...message.event, tick: 500 });
  expect(late.at(500).some(mark => mark.label === "First flow")).toBe(false);
});

it("requires matching named supports for population deltas and keeps global counts independent", () => {
  const sample = { ...observed, regions: [{ region: "trial", eligibleFaces: 1, canopyFaces: 0, species: [] }] };
  const selected = { ...selection, region: "trial" };
  for (const metric of ["abundance", "mass", "richness"] as const) {
    const value = measure(metric, selected, sample);
    expect(value?.value).toBe(0);
    expect(comparisonDelta(value, value, [])).toBeUndefined();
    expect(comparisonDelta(value, value, ["trial"])).toBe(0);
  }
  const worldwide = measure("mass", selection, sample);
  expect(comparisonDelta(worldwide, worldwide, [])).toBe(0);
  const born = measure("births", selected, sample, origin);
  expect(comparisonDelta(born, born, [])).toBe(0);
});
