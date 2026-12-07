import type { DecisionDraft, DecisionRequest } from "@symbios/contracts";
import { DecisionDraftFixtures, DecisionRequestFixtures } from "@symbios/contracts/fixtures";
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
    // The fixture grant (12k input tokens) fits the ~9.7k upper-bound estimate.
    patch(r);
  });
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
