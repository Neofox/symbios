import type {
  CognitionFailureCode,
  CognitionProvider,
  DecisionFailure,
  DecisionRequest,
  DecisionResult,
  UsageAttempt,
} from "@symbios/contracts";

/**
 * A MindProvider turns one DecisionRequest into one DecisionResult. It never
 * mutates the world: everything it returns is a proposal the Go runtime
 * validates and may reject.
 */
export interface MindProvider {
  readonly name: CognitionProvider;
  decide(req: DecisionRequest, signal: AbortSignal): Promise<DecisionResult>;
}

export type Clock = () => number;

// JSON Schema lengths count Unicode code points. Each uses at most two
// UTF-16 code units, so only the bounded prefix needs to be expanded.
export function truncateText(text: string, limit: number): string {
  if (text.length <= limit) return text.toWellFormed();
  return Array.from(text.slice(0, 2 * limit)).slice(0, limit).join("").toWellFormed();
}

export function failure(
  req: DecisionRequest,
  provider: CognitionProvider,
  code: CognitionFailureCode,
  message: string,
  attempts: UsageAttempt[],
  latencyMillis: number,
): DecisionFailure {
  return {
    outcome: "failure",
    requestId: req.requestId,
    provider,
    code,
    message: truncateText(message, 500),
    usage: { attempts },
    latencyMillis: Math.max(0, Math.round(latencyMillis)),
  };
}

/**
 * Routes a request: inference only when the runtime granted a budget and an
 * inference provider is configured; otherwise the deterministic rule-based
 * provider answers. A grant that goes unused is released by the runtime when
 * the result reports zero attempts.
 */
export class MindRouter implements MindProvider {
  readonly name: CognitionProvider = "rule_based";
  readonly #rules: MindProvider;
  readonly #inference: MindProvider | undefined;

  constructor(rules: MindProvider, inference?: MindProvider) {
    this.#rules = rules;
    this.#inference = inference;
  }

  decide(req: DecisionRequest, signal: AbortSignal): Promise<DecisionResult> {
    if (req.budget !== undefined && this.#inference !== undefined) {
      return this.#inference.decide(req, signal);
    }
    return this.#rules.decide(req, signal);
  }
}
