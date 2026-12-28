# Symbios: Gemini API Migration Design

**Date:** 2026-12-28
**Repo:** `symbios`
**Status:** Approved

## Intent & Why

Switch the creature's mind (`internal/mind/models`) from the OpenAI API (`github.com/openai/openai-go/v4`) to Google's Gemini API (`google.golang.org/genai`) so live mind trials run on Gemini API credit, with a clean full replacement and no legacy OpenAI dependency or code left behind.

## Goals, Non-Goals & Anti-Goals

- **Goals:**
  - Replace `github.com/openai/openai-go/v4` with `google.golang.org/genai` in `go.mod` / `go.sum`.
  - Replace `internal/mind/models/openai.go` with `internal/mind/models/gemini.go` implementing `Judger` (`client.Decisions.Create` on `v1beta`) and `Writer` (`client.Interactions.Create` on `v1`).
  - Default models in `Defaults()`: `gemini-decision-2` (quick judgement), `gemini-helium` (`Effort: "low"`, small thought), and `gemini-4-neon` (`Effort: "high"`, deep thought).
  - Switch `OPENAI_API_KEY` → `GEMINI_API_KEY` in `internal/mind/models/settings.go`, `scripts/smoke.sh`, `.env.example`, `config/pricing.example.json`, `Makefile`, `AGENTS.md`, and tests.
- **Non-Goals:**
  - Modifying `internal/world`, `internal/mind/budget`, contracts, or operator `config/pricing.json` (gitignored; updated and verified by a human).
  - Adding a dual-provider toggle or fallback to OpenAI.
  - Making live Gemini API calls in tests, CI, or `make smoke`.
- **Anti-Goals:**
  - Letting ambient `GEMINI_API_KEY`, `GOOGLE_API_KEY`, or `GOOGLE_GEMINI_BASE_URL` env vars redirect `NewGemini`'s requests away from `https://generativelanguage.googleapis.com`.
  - Leaking API keys, prompts, or raw provider error bodies into logs or returned errors.
  - Under-counting thinking tokens in `budget.Usage.Output`.

## Constraints

- Ground rule 5: No live provider calls in tests, CI, or smoke; tests mock at `Judger`/`Writer` or serve synthetic replies to `NewGemini` on loopback.
- Zero automatic SDK retries: every call is paid for on its own.
- Usage accounting (`internal/mind/budget/budget.go`): `budget.Usage.Output` must be `total_output_tokens + total_thought_tokens` (matching Gemini pricing and `u.Reasoning <= u.Output`), with `Reasoning = total_thought_tokens`, `Input = total_input_tokens`, `Cached = total_cached_tokens`.
- Verification commands: `go test ./internal/mind/...`, `make test` (noting Postgres tests skipped when `SYMBIOS_TEST_DATABASE_URL` is unset), and `make smoke`.

## Approaches Considered

1. **Official Go SDK (`google.golang.org/genai`) for both Decisions (`v1beta`) and Interactions (`v1`) — Chosen**
   - Uses Google's official typed Go SDK with `client.Decisions.Create` and `client.Interactions.Create`, matching `symbios`'s single-file provider isolation (`internal/mind/models/gemini.go`).
2. **Hand-rolled `net/http` JSON client — Rejected**
   - Unnecessary boilerplate when `google.golang.org/genai` already ships typed `Decisions` and `Interactions` services.
3. **Dual-provider toggle — Rejected**
   - User explicitly chose a clean full replacement with no legacy OpenAI code left.

## Design

### 1. Client Isolation & Construction (`internal/mind/models/gemini.go`)
- `type Gemini struct` implements `Judger` and `Writer`.
- `NewGemini(key string, opts ...Option) *Gemini`:
  - Constructs explicit `genai.ClientConfig{APIKey: key, Backend: genai.BackendGeminiAPI, HTTPClient: ..., HTTPOptions: genai.HTTPOptions{BaseURL: "https://generativelanguage.googleapis.com", APIVersion: "v1"}}` (and a `v1beta` client or per-call `APIVersion: "v1beta"` for `Decisions`), overriding `BaseURL` only via explicit test options (`WithBaseURL`, `WithHTTPClient`), and disabling retries so ambient env vars (`GEMINI_API_KEY`, `GOOGLE_API_KEY`, `GOOGLE_GEMINI_BASE_URL`, `GOOGLE_GENAI_API_VERSION`, `GOOGLE_GENAI_USE_VERTEXAI`) can never hijack requests.

### 2. `Judge` (Gemini Decisions API, `v1beta`)
- Builds `CreateDecisionRequest{Model: q.Model, Input: q.Evidence, Questions: map[string]Question}`:
  - `len(j.Options) == 0` → `NoulQuestion` (`type: "noul"`, `instructions: j.Ask`).
  - `len(j.Options) > 0` → `ChoiceQuestion` (`type: "choice"`, `instructions: j.Ask`, `criteria: map[option]""`).
- Reads keyed `res.Answers`:
  - `noul` → `Permille: permille(a.Noul)`
  - `choice` → `Permille: permille(a.Confidence), Option: a.Choice`
- Maps `res.Usage` (`TotalInputTokens`, `TotalCachedTokens`, `TotalOutputTokens`, `TotalThoughtTokens`) to `*budget.Usage` (omitted if `res.Usage == nil`).

### 3. `Write` (Gemini Interactions API, `v1`)
- Calls `client.Interactions.Create` with:
  - `Model: q.Model`, `SystemInstruction: q.Instructions`, `Input: q.Input`, `Store: false`
  - `GenerationConfig`: `MaxOutputTokens: q.MaxOutput`, and `ThinkingLevel: q.Effort` when non-empty
  - `ResponseFormat`: `TextResponseFormat{MimeType: "application/json", Schema: q.Schema}`
- Inspects `res.Interaction`:
  - `Text`: `OutputText`
  - `Cut`: `status == "incomplete"`
  - `Refused`: non-completed status with safety/prohibited/refusal error in `Interaction.Errors` or `model_output` step error
  - `Usage`: `Input: total_input_tokens`, `Cached: total_cached_tokens`, `Output: total_output_tokens + total_thought_tokens`, `Reasoning: total_thought_tokens`
  - Non-completed, non-cut, non-refused status returns an error (preserving `Usage` for ledger settlement).

### 4. Error Mapping (`plainError`)
- Never echoes raw provider message or API key.
- HTTP `429`: if quota/spending/billing exhausted (e.g. `RESOURCE_EXHAUSTED` with quota/billing/credit/limit indicators or `quota_exceeded`), returns `ErrNoMoney`; otherwise `ErrBusy` (both wrap `ErrTurnedAway` so the ledger releases the reservation).
- Other `4xx` except `408`: wraps `ErrTurnedAway` with status code (so ledger releases reservation).
- `5xx` and `408`: returns non-`ErrTurnedAway` status error (reservation stays charged unless settled).
- Context errors (`DeadlineExceeded`, `Canceled`) pass through directly.
