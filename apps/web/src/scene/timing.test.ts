import { describe, expect, it } from "vitest";
import { MAX_MEASURES, measure, timed } from "./timing.ts";

const ours = () => performance.getEntriesByType("measure").filter((e) => e.name.startsWith("symbios:"));

describe("timing", () => {
  it("records a span as a symbios: measure, whether the run returns or throws", () => {
    performance.clearMeasures();
    expect(timed("ok", () => 7)).toBe(7);
    expect(() => timed("fails", () => { throw new Error("boom"); })).toThrow("boom");
    expect(ours().map((e) => e.name)).toEqual(["symbios:ok", "symbios:fails"]);
  });

  it("keeps a bounded number of symbios: measures however long the page records, and leaves other measures alone", () => {
    performance.clearMeasures();
    performance.measure("someone else", { start: 0, end: 1 });
    // Observer downloads record their spans directly (observer.ts); they are cleared with ours.
    performance.measure("symbios:blocks fetch", { start: 0, end: 1 });
    for (let frame = 0; frame < 20_000; frame++) measure(frame % 2 ? "render" : "terrain mesh", 0, 1);
    expect(ours().length).toBeLessThan(20_000);
    expect(ours().length).toBeLessThanOrEqual(MAX_MEASURES);
    expect(ours().length).toBeGreaterThan(0);
    expect(performance.getEntriesByName("someone else")).toHaveLength(1);
  });
});
