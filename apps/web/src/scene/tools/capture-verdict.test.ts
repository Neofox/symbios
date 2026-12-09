import { describe, expect, it } from "vitest";
import { captureFailures, type CaptureOutcome } from "./capture-verdict.ts";

const clean: CaptureOutcome = { pageErrors: [], requestViolations: [], stepViolations: [], liveFailures: [], editFailures: [], trackerBlind: false };

describe("captureFailures (final fix F2): the exit decision of capture and capture --edit", () => {
  it("a clean run passes", () => {
    expect(captureFailures(clean)).toEqual([]);
  });

  it("a page error fails the run, and the output says so", () => {
    const failures = captureFailures({ ...clean, pageErrors: ["TypeError: x is undefined", "block world: the scene could not draw it"] });
    expect(failures).toEqual(["2 page errors during the run; the first: TypeError: x is undefined"]);
  });

  it("every other check still fails the run", () => {
    expect(captureFailures({ ...clean, requestViolations: ["a", "b"] })).toEqual(["2 request violations"]);
    expect(captureFailures({ ...clean, stepViolations: ["a"] })).toEqual(["1 pose step violation"]);
    expect(captureFailures({ ...clean, liveFailures: ["a"] })).toEqual(["1 live check failure"]);
    expect(captureFailures({ ...clean, editFailures: ["a", "b", "c"] })).toEqual(["3 edit check failures"]);
    expect(captureFailures({ ...clean, trackerBlind: true })).toEqual(["the tracker self-test reported no 0.5 m nudge"]);
  });
});
