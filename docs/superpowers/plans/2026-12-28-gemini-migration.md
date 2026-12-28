# Symbios Gemini API Migration Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace `github.com/openai/openai-go/v4` in `symbios` with `google.golang.org/genai`, migrating `internal/mind/models` to Gemini Decisions (`gemini-decision-2` on `v1beta`) and Gemini Interactions (`gemini-helium` / `gemini-4-neon` on `v1`).

**Architecture:** Swap the Go module dependency, replace `internal/mind/models/openai.go` with `internal/mind/models/gemini.go` implementing `Judger` and `Writer` with strict endpoint/env isolation and zero retries, update default model IDs and `GEMINI_API_KEY` loading in `models.go`/`settings.go`, and update all tests, `scripts/smoke.sh`, `.env.example`, `config/pricing.example.json`, `Makefile`, and `AGENTS.md`.

**Tech Stack:** Go, `google.golang.org/genai`, `symbios/internal/mind/budget`.

**Spec:** [`docs/superpowers/specs/2026-12-28-gemini-migration-design.md`](../specs/2026-12-28-gemini-migration-design.md)

## Global Constraints

- Full replacement: remove `github.com/openai/openai-go/v4` from `go.mod`/`go.sum`; leave zero OpenAI runtime imports or env lookups.
- Single-file SDK boundary: `internal/mind/models/gemini.go` is the only file that imports `google.golang.org/genai` (tests configure `NewGemini` via package options).
- Zero automatic retries; ignore ambient `GEMINI_API_KEY`, `GOOGLE_API_KEY`, `GOOGLE_GEMINI_BASE_URL`, `GOOGLE_GENAI_API_VERSION`, `GOOGLE_GENAI_USE_VERTEXAI` env vars.
- `budget.Usage.Output` MUST equal `total_output_tokens + total_thought_tokens`, with `Reasoning = total_thought_tokens`, `Input = total_input_tokens`, `Cached = total_cached_tokens`.
- No live provider calls in tests, CI, or `make smoke`.
- Never log secrets, prompts, or raw provider error bodies.

## Review Focus

- Ambient environment variable hijacking (`GEMINI_API_KEY`, `GOOGLE_API_KEY`, `GOOGLE_GEMINI_BASE_URL`, `GOOGLE_GENAI_API_VERSION`, `GOOGLE_GENAI_USE_VERTEXAI`): `TestTheKeyGoesToGeminiAlone` must prove `Judge` hits `https://generativelanguage.googleapis.com/v1beta/decisions` and `Write` hits `https://generativelanguage.googleapis.com/v1/interactions` with `x-goog-api-key: made-up-key` regardless of shell env.
- Thinking token accounting: when `total_output_tokens=40` and `total_thought_tokens=60`, `budget.Usage` must report `Output: 100, Reasoning: 60` so `u.sane()` holds and thinking tokens are billed.
- Retry suppression: HTTP 500, 429, and 408 must result in exactly 1 HTTP call (`p.calls.Load() == 1`), never automatic SDK retries.
- Refusal handling on `Interaction`: safety/prohibited errors in `Interaction.Errors` or `model_output` step error must set `WriteResult.Refused = true` and return `a.Failed == "refused"` while settling `Usage`.
- Error classification & secret safety: HTTP 429 with quota/limit exhaustion maps to `ErrNoMoney` (`failed: "no_money"`, reservation released); generic 429 maps to `ErrBusy` (`failed: "busy"`, reservation released); 400/401/403 map to `ErrTurnedAway` (`failed: "error"`, reservation released); 500/408 keep reservation charged; logs must never contain key, secret, or prompt text.

---

### Task 1: Swap Go SDK Dependency & Implement `internal/mind/models/gemini.go`

**Files:**
- Modify: `go.mod`, `go.sum`
- Delete: `internal/mind/models/openai.go`
- Create: `internal/mind/models/gemini.go`
- Modify: `internal/mind/models/models.go`
- Modify: `internal/mind/models/settings.go`
- Modify: `internal/mind/models/models_test.go`
- Modify: `internal/mind/models/settings_test.go`

- [ ] **Step 1: Add `google.golang.org/genai` and inspect exact Go SDK types**

Run: `go get google.golang.org/genai@latest` and verify Decisions & Interactions package paths and options with `go doc`.

- [ ] **Step 2: Update `models_test.go` and `settings_test.go` for Gemini (RED)**

Update `provider` to verify `x-goog-api-key: made-up-key`, Gemini Decisions `/v1beta/decisions` request/response (`noul`, `choice` with `criteria` map, keyed `answers`), Gemini Interactions `/v1/interactions` request/response (`store: false`, `system_instruction`, `generation_config.thinking_level`, `generation_config.max_output_tokens`, `response_format`, `steps`, `errors`, `usage` with `total_input_tokens`, `total_cached_tokens`, `total_output_tokens`, `total_thought_tokens`), `TestTheKeyGoesToGeminiAlone`, and `GEMINI_API_KEY` + Gemini default model IDs in `settings_test.go`.

- [ ] **Step 3: Implement `gemini.go`, update `models.go` & `settings.go`, remove `openai.go`, run `go mod tidy` (GREEN)**

Run: `go test -v ./internal/mind/models/...`
Expected: PASS (all tests green).

- [ ] **Step 4: Commit Task 1**

---

### Task 2: Update Smoke Script, Config Examples, Docs & Full Verification

**Files:**
- Modify: `scripts/smoke.sh`
- Modify: `.env.example`
- Modify: `config/pricing.example.json`
- Modify: `Makefile`
- Modify: `AGENTS.md`

- [ ] **Step 1: Update `scripts/smoke.sh`, `.env.example`, `config/pricing.example.json`, `Makefile`, and `AGENTS.md`**

Replace `OPENAI_API_KEY` → `GEMINI_API_KEY`, `gpt-6-luna` / `gpt-6.2-sol` → `gemini-decision-2` / `gemini-helium` / `gemini-4-neon`, and OpenAI wording → Gemini wording.

- [ ] **Step 2: Run full verification**

Run:
- `go test -count=1 ./internal/mind/...`
- `make test`
- `make smoke`
Expected: all pass (reporting any Postgres tests skipped if `SYMBIOS_TEST_DATABASE_URL` is unset).

- [ ] **Step 3: Commit Task 2**
