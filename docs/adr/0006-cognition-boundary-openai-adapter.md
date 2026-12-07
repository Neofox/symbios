# ADR 0006: Cognition boundary and the OpenAI adapter

**Status:** Accepted (Wave 0A). **Source:** docs/architecture.md §4. **Code:** `apps/mind/src/**`, `internal/runtime/mindclient.go`. **Tests:** `apps/mind/test/*`, `internal/runtime/runtime_test.go`.

## Decision

### Boundary

- The runtime sends `DecisionRequest` with:
  - `requestId` and `deadlineUnixMillis`;
  - a bounded `observation`, `identity`, `activeGoals` and `memoryContext`;
  - an optional `budget` (`BudgetGrant`).
- The mind returns a `DecisionResult`:
  - `DecisionProposal`: actions (≤ 8), goal changes, memory writes, an optional journal draft and proposed name, a ≤ 500-character `rationale`, `usage` and `latencyMillis`;
  - or `DecisionFailure`: `code`, `message` and `usage`.
- No hidden reasoning trace crosses the boundary.
- **Validation:**
  - `MindClient` (Go) validates the request before sending and the result after receiving, and rejects a result whose `requestId` differs.
  - The mind server validates the request and its own result before replying.
  - Go validates proposals again semantically before acting (1D/1A).
- **Absent `budget` means no inference.** `MindRouter` sends the request to `RuleBasedMindProvider`. An inference failure is returned as a `DecisionFailure` carrying its usage. The runtime then falls back to rules; the mind never invents a successful decision.

### Providers (`MindProvider`)

**`RuleBasedMindProvider`** is deterministic and needs-driven:

- thirst → drink, or walk to water;
- hunger → eat from inventory, or walk to food;
- exhaustion → sleep;
- otherwise wait 5 s.

It is used offline, without a budget, after a failure, and in tests.

**`OpenAIMindProvider`** depends on a narrow `ResponsesClient` interface (`src/openai/client.ts`). `fromOpenAI(client)` is the only code that touches the SDK. Its fixed request settings are:

| Setting | Why |
| - | - |
| `maxRetries: 0` | Retries are ours, bounded by `grant.maxAttempts` ≤ 3, and each one is reported as an attempt. |
| `store: false` | Symbios owns memory; provider conversation state is not authoritative. |
| `service_tier: "default"` | No priority-tier pricing surprises. |
| `text.format` = strict `json_schema` | The schema is the canonical `decision-draft.schema.json` with `$schema`, `$id`, `title` and `$comment` stripped. A test asserts that only allow-listed keywords remain, that every object is closed and that every property is required. |
| `max_output_tokens` = grant cap; `reasoning.effort` = grant effort; `model` = grant model | The ledger reserved exactly this. |
| `signal` / `timeout` | Each attempt gets the time left before `deadline − 250 ms`. |

### Attempt handling

| Provider outcome | Attempt status | Next step |
| - | - | - |
| Valid output | `completed` | Return the proposal. |
| JSON or draft or proposal fails validation | `invalid_output` | Retry if attempts remain. |
| Refusal content part | `refused` | Fail with `refused`; no retry. |
| `status: incomplete` (e.g. `max_output_tokens`) | `incomplete` | Fail with `incomplete`; no retry. |
| HTTP 5xx or transport error | `error`, usage unreported | Retry if attempts remain. |
| 429 | `error` | Fail with `rate_limited`; no retry inside one request. |
| Timeout or abort | `timeout`, usage unreported | Fail with `timeout`. |
| Deadline already passed, or prompt over the input cap | No call made | Fail with `deadline_exceeded` or `no_budget`. |

- **Usage:** every attempt reports `input_tokens`, `cached_tokens`, `cache_write_tokens`, `output_tokens` and `reasoning_tokens` when the provider returned them, otherwise `usageReported: false`. The ledger charges unreported attempts at their upper bound (ADR 0007).
- **Input cap:**
  - Before calling, the mind computes an upper bound on input tokens: the UTF-8 bytes of instructions + input + schema, plus 512. Byte-level BPE never emits more tokens than input bytes. It refuses to call if that bound exceeds `maxInputTokensPerAttempt`.
  - The fixture request measures about 9.7k by this bound, against roughly 3k real tokens.
  - Wave 1D must size grants from the serialized request (`len(json) + schema + instructions + 512`) and not from a guess.
- **Prompt hygiene:**
  - The instructions are static, so the prompt cache works.
  - World text is passed as JSON data and is never treated as instructions. The instructions say so explicitly.
  - No secrets, host data or sensor identifiers are included.
- **Logging:** the mind logs `requestId`, outcome, provider and attempt count. It never logs prompt text, output text or keys.

## Consequences

- Upgrading the SDK touches one function. Tests never need the network: no test calls the OpenAI API, and the smoke test forces `SYMBIOS_MIND_PROVIDER=rule_based` with `OPENAI_API_KEY` unset.
- The strict-output schema is a separate, flat contract. The model never has to satisfy `oneOf` unions or length keywords. The canonical proposal is validated after mapping.

## Alternatives

- Vercel AI SDK or an agent framework: the architecture rules these out.
- Function or tool calling instead of strict JSON output: unnecessary for a single structured proposal.

## Decided (operator, 2026-12-07)

| Mode | Model | Reasoning effort | Used for |
| - | - | - | - |
| `deliberation` | Terra 6.2 (`gpt-6.2-terra`, **ID to confirm**) | `low` | Routine decisions: action completed or failed, significant event, idle. |
| `reflection` | Sol 6.2 (`gpt-6.2-sol`) | `high` | Sleep and milestones: consolidate memories, reconsider goals, journal. |

- Survival and routine behaviour stays rule-based and needs no inference (§4).
- The scheduler (1D) reads these from `SYMBIOS_{DELIBERATION,REFLECTION}_{MODEL,EFFORT}` (`.env.example`).
- The installed SDK (openai 7.71.0) lists `gpt-6.2-sol` but not `gpt-6.2-terra`; its newest Terra entry is `gpt-6.1-terra`. Confirm the Terra ID against the provider's model list before filling `config/pricing.json`.
- Tests and fixtures keep synthetic model IDs.

## Open

- Output caps per mode. High-effort reflection spends reasoning tokens, which are billed as output, so its `maxOutputTokensPerAttempt` and therefore its reservation will be much larger than deliberation's.
- Whether to replace the byte bound with a tokenizer-based count or the provider's input-token counting endpoint. That would tighten reservations by about 3×.
- Reflection mode (sleep or milestone): same boundary, different model and prompt, owned by 1C.
