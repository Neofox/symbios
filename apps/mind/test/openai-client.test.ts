// Tests fromOpenAI, the only code that touches the SDK, against a stubbed
// `responses.create` (no network). Errors are real SDK error instances.
import OpenAI, { APIConnectionError, APIConnectionTimeoutError, APIError, APIUserAbortError } from "openai";
import { describe, expect, it } from "vitest";
import { fromOpenAI, type ResponsesRequest, ResponsesError } from "../src/openai/client.ts";
import { strictDraftSchema } from "../src/openai/schema.ts";

type Captured = { body: Record<string, unknown>; options: Record<string, unknown> };

function stub(reply: () => unknown): { client: OpenAI; calls: Captured[] } {
  const calls: Captured[] = [];
  const fake = {
    responses: {
      create: async (body: Record<string, unknown>, options: Record<string, unknown>) => {
        calls.push({ body, options });
        return reply();
      },
    },
  };
  return { client: fake as unknown as OpenAI, calls };
}

const REQ: ResponsesRequest = {
  model: "example-deliberation-model",
  instructions: "instr",
  input: "{}",
  schemaName: "decision_draft",
  schema: strictDraftSchema(),
  maxOutputTokens: 800,
  reasoningEffort: "low",
};

function response(over: Record<string, unknown> = {}) {
  return {
    _request_id: "req_abc",
    status: "completed",
    output_text: '{"ok":true}',
    output: [{ type: "message", content: [{ type: "output_text", text: '{"ok":true}' }] }],
    usage: {
      input_tokens: 3000,
      input_tokens_details: { cached_tokens: 1024, cache_write_tokens: 512 },
      output_tokens: 200,
      output_tokens_details: { reasoning_tokens: 64 },
      total_tokens: 3200,
    },
    ...over,
  };
}

describe("fromOpenAI", () => {
  it("sends the fixed settings the ledger relies on", async () => {
    const { client, calls } = stub(() => response());
    const signal = new AbortController().signal;
    await fromOpenAI(client).create(REQ, { signal, timeoutMillis: 1234 });
    const { body, options } = calls[0]!;
    expect(options).toEqual({ signal, timeout: 1234, maxRetries: 0 });
    expect(body).toEqual({
      model: "example-deliberation-model",
      instructions: "instr",
      input: "{}",
      text: { format: { type: "json_schema", name: "decision_draft", schema: REQ.schema, strict: true } },
      max_output_tokens: 800,
      reasoning: { effort: "low" },
      store: false,
      service_tier: "default",
    });
  });

  it("omits reasoning when the grant sets no effort", async () => {
    const { client, calls } = stub(() => response());
    const { reasoningEffort: _, ...noEffort } = REQ;
    await fromOpenAI(client).create(noEffort, { signal: new AbortController().signal, timeoutMillis: 1 });
    expect(calls[0]!.body).not.toHaveProperty("reasoning");
  });

  it("maps usage, request id, refusals and incomplete status", async () => {
    const ok = await fromOpenAI(stub(() => response()).client).create(REQ, { signal: new AbortController().signal, timeoutMillis: 1 });
    expect(ok).toEqual({
      status: "completed",
      outputText: '{"ok":true}',
      requestId: "req_abc",
      usage: { inputTokens: 3000, cachedInputTokens: 1024, cacheWriteInputTokens: 512, outputTokens: 200, reasoningTokens: 64 },
    });

    const refused = await fromOpenAI(
      stub(() => response({ output_text: "", output: [{ type: "message", content: [{ type: "refusal", refusal: "no" }] }] })).client,
    ).create(REQ, { signal: new AbortController().signal, timeoutMillis: 1 });
    expect(refused.refusal).toBe("no");

    const cut = await fromOpenAI(
      stub(() => response({ status: "incomplete", incomplete_details: { reason: "max_output_tokens" }, usage: undefined })).client,
    ).create(REQ, { signal: new AbortController().signal, timeoutMillis: 1 });
    expect(cut).toMatchObject({ status: "incomplete", incompleteReason: "max_output_tokens" });
    expect(cut.usage).toBeUndefined();
  });

  it("normalizes real SDK errors without echoing provider bodies", async () => {
    const headers = new Headers({ "x-request-id": "req_err" });
    const cases: [unknown, ResponsesError["kind"]][] = [
      [new APIConnectionTimeoutError(), "timeout"],
      [new APIUserAbortError(), "aborted"],
      [new APIConnectionError({ message: "socket hang up" }), "server"],
      [APIError.generate(429, { error: { message: "secret prompt echo" } }, undefined, headers), "rate_limited"],
      [APIError.generate(500, { error: { message: "secret prompt echo" } }, undefined, headers), "server"],
      [APIError.generate(400, { error: { message: "secret prompt echo" } }, undefined, headers), "client"],
      [new Error("boom"), "server"],
    ];
    for (const [thrown, kind] of cases) {
      const { client } = stub(() => {
        throw thrown;
      });
      const err = await fromOpenAI(client)
        .create(REQ, { signal: new AbortController().signal, timeoutMillis: 1 })
        .catch((e: unknown) => e);
      expect(err).toBeInstanceOf(ResponsesError);
      expect((err as ResponsesError).kind).toBe(kind);
      expect((err as ResponsesError).message).not.toContain("secret");
      if (thrown instanceof APIError && thrown.status !== undefined) {
        expect((err as ResponsesError).requestId).toBe("req_err");
      }
    }
  });
});
