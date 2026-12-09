import { writeFileSync } from "node:fs";
import type { DecisionDraft, DecisionRequest, Needs, Observation } from "@symbios/contracts";
import { DecisionDraftFixtures, DecisionRequestFixtures, ObservationFixtures } from "@symbios/contracts/fixtures";
import type { ResponsesClient, ResponsesRequest, ResponsesResult } from "../src/openai/client.ts";

export const NOW = 1_796_637_600_000;

export function request(name: string, patch: (r: DecisionRequest) => void = () => {}): DecisionRequest {
  const base = DecisionRequestFixtures[name];
  if (!base) throw new Error(`no DecisionRequest fixture ${name}`);
  const r = structuredClone(base) as DecisionRequest;
  r.deadlineUnixMillis = NOW + 30_000;
  patch(r);
  return r;
}

export function budgeted(patch: (r: DecisionRequest) => void = () => {}): DecisionRequest {
  return request("deliberation-with-budget", (r) => {
    // The fixture grant (12k input tokens) fits the ~10.4k upper-bound estimate;
    // "the budgeted fixture stays within its grant" guards it.
    patch(r);
  });
}

/** A fresh copy of a committed Observation fixture. */
export function observation(name: string): Observation {
  const base = ObservationFixtures[name];
  if (!base) throw new Error(`no Observation fixture ${name}`);
  return structuredClone(base) as Observation;
}

/** Needs above every rule threshold. */
export const SATISFIED: Needs = { satiety: 0.9, hydration: 0.9, energy: 0.9, health: 1 };

/** The rule-based request carrying Go's dig-and-build observation, patched. */
export function digAndBuild(patch: (o: Observation) => void = () => {}): DecisionRequest {
  return request("rule-based-no-budget", (r) => {
    r.observation = observation("dig-and-build");
    patch(r.observation);
  });
}

/**
 * With SYMBIOS_WRITE_FIXTURES=1, writes value over the committed valid fixture
 * at path (relative to contracts/v1/fixtures/valid) as pretty JSON and returns
 * true. Otherwise returns false and the caller compares against the generated
 * fixture map.
 */
export function writeFixture(path: string, value: unknown): boolean {
  if (process.env.SYMBIOS_WRITE_FIXTURES !== "1") return false;
  writeFileSync(new URL(`../../../contracts/v1/fixtures/valid/${path}`, import.meta.url), `${JSON.stringify(value, null, 2)}\n`);
  return true;
}

export function draft(name = Object.keys(DecisionDraftFixtures)[0]!): DecisionDraft {
  return structuredClone(DecisionDraftFixtures[name]!) as DecisionDraft;
}

export const USAGE = {
  inputTokens: 3000,
  cachedInputTokens: 1024,
  cacheWriteInputTokens: 0,
  outputTokens: 200,
  reasoningTokens: 64,
};

export function ok(text: string): ResponsesResult {
  return { requestId: "req_provider_1", status: "completed", outputText: text, usage: USAGE };
}

type Step = ResponsesResult | Error;

/** Scripted ResponsesClient: returns or throws the queued steps in order. */
export class MockClient implements ResponsesClient {
  readonly calls: { req: ResponsesRequest; timeoutMillis: number }[] = [];
  readonly #steps: Step[];
  constructor(...steps: Step[]) {
    this.#steps = steps;
  }
  async create(req: ResponsesRequest, opts: { signal: AbortSignal; timeoutMillis: number }): Promise<ResponsesResult> {
    this.calls.push({ req, timeoutMillis: opts.timeoutMillis });
    const step = this.#steps.shift();
    if (step === undefined) throw new Error("MockClient: unexpected call");
    if (step instanceof Error) throw step;
    return step;
  }
}
