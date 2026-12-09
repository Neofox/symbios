// The exit decision of `capture` (and `capture --edit`), kept apart from the browser run so that a
// test can check it: capture.ts launches Chrome when it is imported.

/** What one capture run found; every list holds the lines the run already printed. */
export interface CaptureOutcome {
  /** Uncaught page errors and `console.error` messages, from every page the run opened. */
  readonly pageErrors: readonly string[];
  readonly requestViolations: readonly string[];
  readonly stepViolations: readonly string[];
  readonly liveFailures: readonly string[];
  readonly editFailures: readonly string[];
  /** The step check's self-test saw no 0.5 m nudge, so it could not have reported a real one. */
  readonly trackerBlind: boolean;
}

const count = (n: number, what: string): string => `${n} ${what}${n === 1 ? "" : "s"}`;

/** Why the run fails, one line per kind of failure; empty when it passes. */
export function captureFailures(o: CaptureOutcome): string[] {
  const out: string[] = [];
  if (o.pageErrors.length > 0) out.push(`${count(o.pageErrors.length, "page error")} during the run; the first: ${o.pageErrors[0]}`);
  if (o.requestViolations.length > 0) out.push(count(o.requestViolations.length, "request violation"));
  if (o.stepViolations.length > 0) out.push(count(o.stepViolations.length, "pose step violation"));
  if (o.liveFailures.length > 0) out.push(count(o.liveFailures.length, "live check failure"));
  if (o.editFailures.length > 0) out.push(count(o.editFailures.length, "edit check failure"));
  if (o.trackerBlind) out.push("the tracker self-test reported no 0.5 m nudge");
  return out;
}
