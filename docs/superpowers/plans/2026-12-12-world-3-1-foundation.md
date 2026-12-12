# W3.1 World foundation implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal** — Retire obsolete development interfaces before W4. Every loadable world has regional weather, ground fields and one way to advance the simulation.

**Architecture** — Require climate and soil configuration for every world, including generated fixtures. Route all precipitation through field accounting. Use the existing scheduled Go kernel for runtime, replay and experiments, and the private field stream for the 3D lab.

**Tech stack** — Go 1.27.4, JSON Schema and generated Go/TypeScript, pnpm 12.27.0, Vitest, Three.js, PostgreSQL.

**Spec** — Jérôme’s December 12 decision to drop pre-release compatibility supersedes the preservation clauses of [W3](2026-12-11-world-3-soil-and-hydrology.md) tasks 1, 5, 12 and 15. Keep the [W3 design](../specs/2026-12-11-world-3-hydrology-design.md) water and nutrient identities, [world-first roadmap](2026-12-10-world-first.md) gates and [ADR 0012](../../adr/0012-block-world.md) version policy.

## Global constraints

- Start at local main `bba6ffd`, dedicated worktree `codex/w31-foundation`. Use ordered owner handoffs and fresh implementers per roadmap, independent review for the engine and the complete branch. No concurrent changes to shared paths. Record evidence here. Keep W4 outside this change.
- Foundation authorizes the wire change under the in-place policy. Bump 4.2.0 to 5.0.0 once, regenerate all readers, require exact version and matching bundle/schedule for recovery. Start with empty storage. Never migrate, delete or overwrite saves. Reject unsupported checkpoints before writing.
- Both shipped worlds retain their clock, seed, origin, materials, geography and regional forcing. No simulation branches based on a map name, coordinate or body ID. Keep valid dry rock, open sky, unknown ground, empty worlds, zero groundwater capacity, ordinary external liquid sources and non-water fluids.
- Keep historical decisions and measured evidence. Git holds retired implementations. Keep weather diagnostics on the current engine. No operator data, actual AI calls, public lab streams, new dependencies or general W7 tooling.

## Review focus

1. Missing climate or soil must fail Go and TypeScript decoding, including nested lab starts. A solid with no root zone must still work.
2. Paused probes, playback, reconnect and alternate origins must work without the old socket or any fallback island load.
3. Coincident rain and weather ticks must credit once. Explicit liquid sources must remain independent, bounded and deterministic.
4. A restart mid-storm or mid-drain must reproduce events and balances. Missing state and an old protocol must fail before durable writes.
5. Deleting a fixture must never silently eliminate a regression check. Retain daily weather vectors, navigation, clone isolation, rollback and replay coverage.

### Task 1 · Retire the old lab transport

**Owner and files** — Lab, `cmd/worldlab/view{,_test}.go`. Integration, `scripts/verify-weather.py`. Foundation, `contracts/README.md`.

- [ ] Exercise the removed URL, four isolated field runs, excess connections and initial identity. Run `go test ./cmd/worldlab -run 'TestLabViewer|TestW3FieldSocket'` and verify the old endpoint still responds before removal.
- [ ] Migrate useful stream checks to the field protocol. Delete the scalar weather WebSocket, its separate island loader, parsing and loop. Remove the W2-only verifier and active instructions for it. Retain the headless weather diagnostics.
- [ ] Repeat the focused suite, including natural-weather parity, and commit the removal.

### Task 2 · Require complete worlds and migrate the fixtures ★

**Owners and files** — Foundation owns `contracts/v1`, `generated/go/contracts`, `packages/contracts`, `tests/contracts` and a new ADR. World owns `worlds/*/manifest.json`, `internal/blocks/blockstest`, `internal/world`. Runtime owns `internal/runtime`, `cmd/runtime` and Lab owns `cmd/worldlab`. Web owns `apps/web/src/scene/dev/main.ts`. Coordinate the generated value-type change as one cutover.

- [ ] Turn omission into a negative case for each field independently. Exercise direct Go construction and private lab starts. Verify failure against the optional schema with `go test ./tests/contracts`. Preserve the cause of existing invalid fixtures.
- [ ] Require `WorldManifest.climate` and `WorldManifest.soil` at 5.0.0. Run `make gen`. Update installed, synthetic and replay inputs. Use actual profiles or small explicit test worlds. A probe's local soil reading stays optional.
- [ ] Remove the constant-daylight environment and fallback observation argument. All observations sample the creature's actual region. Eliminate disabled-world branches, test helpers that strip required fields, and obsolete lab summary flags. Preserve rejection of corrupt or missing checkpoint records.
- [ ] Migrate the checkpoint, storm, breach and perception cases. Test small deterministic worlds for frequent checkpoints and installed worlds for real recovery. Compare uninterrupted and recovered state, event sequence and ledgers. Run `make check-gen`, `go test ./internal/world ./internal/runtime ./cmd/runtime ./cmd/worldlab ./tests/contracts`, `pnpm -r run typecheck` and `pnpm -r run test`. Commit by owner.

### Task 3 · Remove the second rain and tick paths ★

**Owners and files** — World, `internal/world/{rain,liquidinput,liquidstate,step,kernel}.go` and tests. Runtime, `internal/runtime/blocks_checkpoint_test.go`. Lab, `cmd/worldlab/main{,_test}.go`.

- [ ] Test 64 external inputs and a rejected 65th, caller slice isolation, a coincident weather boundary, mixed liquids and continuation across a rain credit. Run `go test ./internal/world -run 'Rain|Input|Kernel'` and verify the obsolete reservation or routing fails the new expectations.
- [ ] Eliminate weather-owned liquid inputs and their saved special cases. Keep only field admission for rain and explicit caller inputs for other sources. Review the rain law version and declared facets. Remove the production unscheduled State.Step API, retaining an independent reference in tests only where it verifies kernel parity. Remove unused callers and stale comments.
- [ ] Repeat focused tests plus runtime and lab parity, inspect callers for alternate paths, then commit. Review W3.1 engine and fixtures independently and fix findings before release.

### Task 4 · Release verification

**Owners and files** — Integration and Foundation, `README.md`, `contracts/README.md`, `docs/adr/README.md`, the roadmap and this ledger. Use fresh local output directories.

- [ ] Inspect the complete diff, trace old paths, update current instructions and record the breaking version. Keep archived measurements distinguishable from new runs.
- [ ] Run `make ci`, disposable PostgreSQL `make db-test`, `pnpm --filter @symbios/web build` and real private browser checks. Verify both installed and alternate worlds.
- [ ] Run the ten controlled hydrology cases and the two-year basins case. Independently compare numeric CSVs, water and nutrient balances, events, and an installed-island sample against W3. Compare hashes only within the same protocol and bundle. Resolve unexpected differences and independent whole-branch findings.
- [ ] Record actual commands, skipped checks, results and commits. Verify clean status and `git diff --check`. Keep integration separate from publication.

## Ledger

- Baseline on `bba6ffd` passed `rtk proxy mise exec -- pnpm install --frozen-lockfile`, `rtk proxy mise exec -- go mod download` and `rtk proxy mise exec -- env -u SYMBIOS_DATABASE_URL -u OPENAI_API_KEY -u SYMBIOS_TEST_DATABASE_URL make test`. Go, code generation, format, vet, types and 467 contract, 46 mind and 493 web tests passed. PostgreSQL tests skipped in this command.
