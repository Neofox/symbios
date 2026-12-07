import type OpenAI from "openai";
import { APIConnectionTimeoutError, APIError, APIUserAbortError } from "openai";

/**
 * The only surface of the OpenAI SDK the mind depends on. Keeping it this
 * narrow lets tests mock the provider without the network, and confines SDK
 * upgrades to fromOpenAI below.
 */
export interface ResponsesRequest {
  model: string;
  instructions: string;
  input: string;
  schemaName: string;
  schema: Record<string, unknown>;
  maxOutputTokens: number;
  reasoningEffort?: "none" | "minimal" | "low" | "medium" | "high";
}

export interface ResponsesUsage {
  inputTokens: number;
  cachedInputTokens: number;
  cacheWriteInputTokens: number;
  outputTokens: number;
  reasoningTokens: number;
}

export interface ResponsesResult {
  /** Provider request id (x-request-id) for support and reconciliation. */
  requestId?: string;
  status: "completed" | "incomplete" | "failed" | "cancelled" | "in_progress" | "queued";
  incompleteReason?: string;
  outputText: string;
  refusal?: string;
  usage?: ResponsesUsage;
}

export type ResponsesErrorKind = "timeout" | "aborted" | "rate_limited" | "server" | "client";

/** Normalized transport/provider failure. */
export class ResponsesError extends Error {
  readonly kind: ResponsesErrorKind;
  readonly requestId: string | undefined;
  constructor(kind: ResponsesErrorKind, message: string, requestId?: string) {
    super(message);
    this.name = "ResponsesError";
    this.kind = kind;
    this.requestId = requestId;
  }
}

export interface ResponsesClient {
  create(req: ResponsesRequest, opts: { signal: AbortSignal; timeoutMillis: number }): Promise<ResponsesResult>;
}

/**
 * Adapts the official SDK. Fixed choices: no SDK retries (the ledger prices
 * each attempt, so retries are ours and counted), store: false (no
 * server-side conversation state), default service tier (no priority
 * pricing), strict Structured Outputs.
 */
export function fromOpenAI(client: OpenAI): ResponsesClient {
  return {
    async create(req, opts) {
      try {
        const res = await client.responses.create(
          {
            model: req.model,
            instructions: req.instructions,
            input: req.input,
            text: { format: { type: "json_schema", name: req.schemaName, schema: req.schema, strict: true } },
            max_output_tokens: req.maxOutputTokens,
            ...(req.reasoningEffort ? { reasoning: { effort: req.reasoningEffort } } : {}),
            store: false,
            service_tier: "default",
          },
          { signal: opts.signal, timeout: opts.timeoutMillis, maxRetries: 0 },
        );
        let refusal: string | undefined;
        for (const item of res.output) {
          if (item.type !== "message") continue;
          for (const part of item.content) {
            if (part.type === "refusal") refusal = part.refusal;
          }
        }
        const u = res.usage;
        const result: ResponsesResult = {
          status: res.status ?? "completed",
          outputText: res.output_text,
          ...(res._request_id ? { requestId: res._request_id } : {}),
          ...(res.incomplete_details?.reason ? { incompleteReason: res.incomplete_details.reason } : {}),
          ...(refusal !== undefined ? { refusal } : {}),
          ...(u
            ? {
                usage: {
                  inputTokens: u.input_tokens,
                  cachedInputTokens: u.input_tokens_details?.cached_tokens ?? 0,
                  cacheWriteInputTokens: u.input_tokens_details?.cache_write_tokens ?? 0,
                  outputTokens: u.output_tokens,
                  reasoningTokens: u.output_tokens_details?.reasoning_tokens ?? 0,
                },
              }
            : {}),
        };
        return result;
      } catch (err) {
        throw normalizeError(err);
      }
    },
  };
}

function normalizeError(err: unknown): ResponsesError {
  if (err instanceof ResponsesError) return err;
  if (err instanceof APIConnectionTimeoutError) return new ResponsesError("timeout", "provider request timed out");
  if (err instanceof APIUserAbortError) return new ResponsesError("aborted", "provider request aborted");
  if (err instanceof APIError) {
    const id = err.requestID ?? undefined;
    const status = err.status ?? 0;
    // Never echo provider bodies: they can contain request content.
    if (status === 429) return new ResponsesError("rate_limited", "provider rate limit", id);
    if (status >= 500 || status === 0) return new ResponsesError("server", `provider error ${status}`, id);
    return new ResponsesError("client", `provider rejected request ${status}`, id);
  }
  return new ResponsesError("server", "provider call failed");
}
