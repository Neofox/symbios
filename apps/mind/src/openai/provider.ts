import {
  type AttemptStatus,
  type CognitionFailureCode,
  type DecisionDraft,
  type DecisionProposal,
  type DecisionRequest,
  type DecisionResult,
  type UsageAttempt,
  validate,
} from "@symbios/contracts";
import { type Clock, failure, type MindProvider, truncateText } from "../provider.ts";
import { type ResponsesClient, ResponsesError, type ResponsesResult } from "./client.ts";
import { DraftError, fromDraft } from "./draft.ts";
import { buildInput, estimateInputTokens, INSTRUCTIONS } from "./prompt.ts";
import { strictDraftSchema } from "./schema.ts";

export interface OpenAIMindProviderOptions {
  client: ResponsesClient;
  now?: Clock;
  /** Reserved before the deadline for transport back to the runtime. */
  deadlineMarginMillis?: number;
}

/** Contract maximum for UsageReport.attempts and BudgetGrant.maxAttempts. */
const MAX_ATTEMPTS = 3;

/**
 * Inference provider. Obeys the runtime's BudgetGrant exactly: model,
 * reasoning effort, attempt count and per-attempt token caps. Reports every
 * attempt it made, with provider usage when the provider returned it; the
 * runtime charges unreported attempts at their upper bound.
 */
export class OpenAIMindProvider implements MindProvider {
  readonly name = "openai" as const;
  readonly #client: ResponsesClient;
  readonly #now: Clock;
  readonly #margin: number;

  constructor(opts: OpenAIMindProviderOptions) {
    this.#client = opts.client;
    this.#now = opts.now ?? Date.now;
    this.#margin = opts.deadlineMarginMillis ?? 250;
  }

  async decide(req: DecisionRequest, signal: AbortSignal): Promise<DecisionResult> {
    const started = this.#now();
    const elapsed = () => this.#now() - started;
    const grant = req.budget;
    if (grant === undefined) {
      return failure(req, this.name, "no_budget", "inference requires a budget grant", [], elapsed());
    }
    const input = buildInput(req);
    const schema = strictDraftSchema();
    const estimate = estimateInputTokens(INSTRUCTIONS, input, schema);
    if (estimate > grant.maxInputTokensPerAttempt) {
      return failure(
        req,
        this.name,
        "no_budget",
        `prompt may need ${estimate} input tokens; grant allows ${grant.maxInputTokensPerAttempt}`,
        [],
        elapsed(),
      );
    }

    const attempts: UsageAttempt[] = [];
    let code: CognitionFailureCode = "internal";
    let message = "no attempt made";
    const maxAttempts = Math.min(grant.maxAttempts, MAX_ATTEMPTS);

    for (let n = 1; n <= maxAttempts; n++) {
      const remaining = req.deadlineUnixMillis - this.#now() - this.#margin;
      if (remaining <= 0 || signal.aborted) {
        return failure(req, this.name, "deadline_exceeded", "deadline reached before the attempt", attempts, elapsed());
      }
      const t0 = this.#now();
      let res: ResponsesResult;
      try {
        res = await this.#client.create(
          {
            model: grant.model,
            instructions: INSTRUCTIONS,
            input,
            schemaName: "decision_draft",
            schema,
            maxOutputTokens: grant.maxOutputTokensPerAttempt,
            ...(grant.reasoningEffort !== undefined ? { reasoningEffort: grant.reasoningEffort } : {}),
          },
          { signal: AbortSignal.any([signal, AbortSignal.timeout(remaining)]), timeoutMillis: remaining },
        );
      } catch (err) {
        const e = err instanceof ResponsesError ? err : new ResponsesError("server", "provider call failed");
        const timedOut = e.kind === "timeout" || e.kind === "aborted";
        attempts.push(attempt(n, grant.model, timedOut ? "timeout" : "error", this.#now() - t0, undefined, e.requestId));
        code = timedOut ? "timeout" : e.kind === "rate_limited" ? "rate_limited" : "provider_error";
        message = e.message;
        if (e.kind === "server") continue; // transient: retry within the grant
        break;
      }

      const latency = this.#now() - t0;
      if (res.refusal !== undefined) {
        attempts.push(attempt(n, grant.model, "refused", latency, res));
        return failure(req, this.name, "refused", "model refused", attempts, elapsed());
      }
      if (res.status === "incomplete") {
        attempts.push(attempt(n, grant.model, "incomplete", latency, res));
        return failure(req, this.name, "incomplete", `incomplete: ${res.incompleteReason ?? "unknown"}`, attempts, elapsed());
      }
      if (res.status !== "completed") {
        attempts.push(attempt(n, grant.model, "error", latency, res));
        code = "provider_error";
        message = `response status ${res.status}`;
        continue;
      }

      const done = attempt(n, grant.model, "completed", latency, res);
      const proposal = this.#toProposal(req, res.outputText, [...attempts, done], elapsed());
      if (typeof proposal === "string") {
        attempts.push({ ...done, status: "invalid_output" });
        code = "invalid_output";
        message = proposal;
        continue;
      }
      return proposal;
    }
    return failure(req, this.name, code, message, attempts, elapsed());
  }

  /** Returns the validated proposal, or a reason string when output is unusable. */
  #toProposal(req: DecisionRequest, text: string, attempts: UsageAttempt[], latency: number): DecisionProposal | string {
    let raw: unknown;
    try {
      raw = JSON.parse(text);
    } catch {
      return "output is not JSON";
    }
    const draft = validate("DecisionDraft", raw);
    if (!draft.ok) return `output violates DecisionDraft: ${summarize(draft.issues)}`;
    let parts;
    try {
      parts = fromDraft(draft.value as DecisionDraft);
    } catch (e) {
      if (e instanceof DraftError) return e.message;
      throw e;
    }
    for (const action of parts.actions) {
      if (action.kind !== "gather") continue;
      const target = req.observation.scenery.find((s) => s.id === action.sceneryId);
      if (!target?.gatherable) return "gather: choose visible, gatherable scenery";
      if (target.stage === undefined && target.products === undefined && action.itemType === undefined) continue;
      if (!target.products?.some((p) => p.itemType === action.itemType && p.fill !== "empty")) {
        return "gather: choose an available product from the targeted plant";
      }
    }
    const proposal: DecisionProposal = {
      outcome: "proposal",
      requestId: req.requestId,
      provider: this.name,
      model: req.budget!.model,
      ...parts,
      rationale: truncateText((draft.value as DecisionDraft).rationale, 500),
      usage: { attempts },
      latencyMillis: Math.max(0, Math.round(latency)),
    };
    const checked = validate("DecisionProposal", proposal);
    if (!checked.ok) return `proposal violates DecisionProposal: ${summarize(checked.issues)}`;
    return proposal;
  }
}

function summarize(issues: readonly { path: string; message: string }[]): string {
  return issues
    .slice(0, 3)
    .map((i) => `${i.path || "/"} ${i.message}`)
    .join("; ");
}

function attempt(
  n: number,
  model: string,
  status: AttemptStatus,
  latencyMillis: number,
  res?: ResponsesResult,
  requestId?: string,
): UsageAttempt {
  // A partial provider response cannot establish the cost. Keep the attempt
  // unreported so the runtime charges its upper bound (ADR 0007).
  let u = res?.usage;
  if (u) {
    const counts = [u.inputTokens, u.cachedInputTokens, u.cacheWriteInputTokens, u.outputTokens, u.reasoningTokens];
    if (counts.some((n) => !validate("TokenCount", n).ok)) u = undefined;
  }
  const id = res?.requestId ?? requestId;
  return {
    attempt: n,
    model,
    ...(id !== undefined ? { providerRequestId: truncateText(id, 128) } : {}),
    status,
    usageReported: u !== undefined,
    inputTokens: u?.inputTokens ?? 0,
    cachedInputTokens: u?.cachedInputTokens ?? 0,
    cacheWriteInputTokens: u?.cacheWriteInputTokens ?? 0,
    outputTokens: u?.outputTokens ?? 0,
    reasoningTokens: u?.reasoningTokens ?? 0,
    latencyMillis: Math.max(0, Math.round(latencyMillis)),
  };
}
