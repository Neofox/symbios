# AGENTS.md: working in the Symbios repository

Read this file, `docs/architecture.md`, `docs/adr/` and `contracts/README.md` before changing anything. The architecture document is the specification. The ADRs record how Wave 0A made it concrete.

## Ground rules

1. **Stay inside your paths** (ownership table below). If you need a change elsewhere, ask that path's owner. Contract changes always go to the foundation owner.
2. **Never hand-write a DTO.** Every cross-process message is a generated contract (`generated/go/contracts`, `@symbios/contracts`). Validate on receipt and before sending.
3. **Go is the only authority.** `internal/world` stays pure: no network, database, AI, wall clock, OS or map-order dependence. `internal/world/deps_test.go` enforces the import boundary.
4. **Determinism:** fixed step, `world.Rand` only, ascending entity-ID iteration, explicit inputs. Add a determinism test for every new system.
5. **No live OpenAI calls** in tests, CI or the smoke test. Mock at `ResponsesClient` (`apps/mind/src/openai/client.ts`). Model IDs and prices in the repo are synthetic. Real ones live in operator config (`config/pricing.json`, gitignored), with `verified: true` set by a human.
6. **Secrets** come from the environment only. Never commit `.env`, keys or real tokens. Never log secrets, prompts or model output.
7. **Report honestly.** Give the exact commands you ran and their real results. Never claim a test passed if you did not run it. Say what you skipped.
8. **JS tooling:** use pnpm (pinned in `mise.toml` and `packageManager`), not npm, yarn or bun. TS sources must stay erasable (no enums, no parameter properties) and use `.ts` relative imports.
9. **Work in a dedicated git worktree per task.** Make focused commits. Do not run two agents on the same paths.

## Block world base (2026-12-08)

The plans of the [block world roadmap](docs/superpowers/plans/2026-12-08-block-world-roadmap.md) are built by one executor, so the ownership table below and ground rule 1 ("Stay inside your paths", contract changes through the foundation owner) do not apply to them. Their contract changes are made in place under [ADR 0012](docs/adr/0012-block-world.md). Every other rule here still holds. The design is in the [block world spec](docs/superpowers/specs/2026-12-08-block-world-design.md).

## Commands

Run once: `mise install && pnpm install --frozen-lockfile`

| Goal | Command |
| - | - |
| Regenerate bindings after editing `contracts/v1` | `make gen` |
| Fail on generated drift | `make check-gen` |
| Everything CI runs, except Postgres and smoke | `make test` (check-gen, fmt-check, vet, `go test ./...`, `pnpm -r run typecheck`, `pnpm -r run test`) |
| Postgres tests (store, world log, runtime parity and restart) | `SYMBIOS_TEST_DATABASE_URL=postgres://… make db-test` runs `./internal/store/...`, `./internal/runtime/` and `./cmd/runtime/` against it, each test in a fresh schema (start Postgres with `docker compose -f infra/compose.yaml --env-file .env up -d`, or use any local Postgres ≥ 16) |
| End-to-end smoke (runtime + mind, no OpenAI) | `make smoke` |
| Full CI equivalent | `make ci`, plus `make db-test` |
| Download the block world | `curl --compressed http://127.0.0.1:8080/v1/worlds/wld_island/blocks` |
| Run the runtime | `go run ./cmd/runtime` (env: see `.env.example`) |
| Choose the world store | `SYMBIOS_STORE=postgres` (the default whenever `SYMBIOS_DATABASE_URL` is set), `SYMBIOS_STORE=file` with `SYMBIOS_STORE_DIR=<dir>` (development, World Lab, smoke), or `SYMBIOS_STORE=memory` (the default without a URL; lost on restart). A restart restores the durable store and replays its log tail into a new epoch. `SYMBIOS_CHECKPOINT_EVERY_TICKS` (1–600, default 10) sets the checkpoint period. |
| Start a world over (a durable world refuses to start on another bundle, schedule or protocol, or on a diverged replay) | Stop the runtime, then give it a fresh store: a new, empty `SYMBIOS_STORE_DIR`, or on Postgres `BEGIN; DELETE FROM world_events WHERE world_id = 'wld_island'; DELETE FROM commands WHERE world_id = 'wld_island'; DELETE FROM checkpoints WHERE world_id = 'wld_island'; COMMIT;` (the usage ledger is not world state and stays) |
| Walk to the oak on the installed island | `SYMBIOS_COMMAND_FILE=scripts/examples/walk-to-oak.json go run ./cmd/runtime`. Watch the creature in `/v1/worlds/wld_island/snapshot` and its action transitions in `/v1/worlds/wld_island/events?after=0`. |
| Dig and build on the island | `SYMBIOS_COMMAND_FILE=scripts/examples/dig-and-build.json go run ./cmd/runtime`. After the oak walk the creature gathers at the quarry, digs a stone, crafts cobble, clears a small tree, crafts planks and builds a 2 × 2 wall; each edit is one `blocks_changed` in `/v1/worlds/wld_island/events?after=0`. |
| Breach the pond and the lake | `SYMBIOS_COMMAND_FILE=scripts/examples/breach.json go run ./cmd/runtime`. The creature digs the pond's bank, then walks to the lake and digs under its edge. Watch `wb_lake` in `/v1/worlds/wld_island/blocks` and the `flow` events in `/v1/worlds/wld_island/events?after=0`. |
| Run the mind | `SYMBIOS_MIND_TOKEN=… node apps/mind/src/main.ts` |
| One Go package / one TS package | `go test ./internal/world/` / `pnpm --filter @symbios/mind test` |

Without `SYMBIOS_TEST_DATABASE_URL`, `go test ./...` **skips** the Postgres tests in every package `make db-test` runs (`internal/store`, `internal/runtime`'s world log parity test and `cmd/runtime`'s `TestBreachRestartMidDrain/postgres`). Report that as "skipped", not "passed".

On macOS, Postgres needs `wal_sync_method = fsync_writethrough` for its commits to survive power loss (the default skips `F_FULLFSYNC`); the Wave 2 host setup sets it on the M2.

## Ownership (non-overlapping paths)

| Paths | Owner | Notes |
| - | - | - |
| `contracts/**`, `generated/**`, `packages/contracts/**`, `tools/contractgen/**`, `tests/contracts/**` | Foundation / architecture owner | All contract edits. Others file a request. |
| `go.mod`, `go.sum`, `package.json`, `pnpm-workspace.yaml`, `pnpm-lock.yaml`, `tsconfig.base.json`, `mise.toml`, `Makefile`, `.github/**`, `.gitignore`, `.env.example`, `config/pricing.example.json` | Foundation | Request dependency additions here. Package-level `package.json` deps belong to the package owner, but lockfile changes are merged by the foundation owner. |
| `AGENTS.md` (and `CLAUDE.md`, a symlink to it), `docs/architecture.md`, `docs/adr/**` | Foundation | New ADRs come in through review. Edit `AGENTS.md` only; never replace the symlink with a copy. |
| `internal/world/**`, `worlds/**` | Wave 1A (world engine) | `worlds/island/manifest.json` spatial values need 3D-lead sign-off (ADR 0003). |
| `internal/store/**` | Wave 1B (persistence) | Add migrations as new files; never edit an applied migration. |
| `apps/mind/**` | Wave 1C (cognition) | `src/openai/client.ts` is the only SDK touchpoint. |
| `internal/runtime/**`, `internal/api/**`, `cmd/runtime/**`, `tools/smokecheck/**` | Wave 1D (runtime, transport, scheduler) | |
| `internal/budget/**` | Wave 1D | Policy and semantics changes (ADR 0007) need foundation review. The conformance suite must stay green for both stores. |
| `apps/web/src/scene/**`, `assets/**` | 3D lead (Wave 0B) | Renderer, camera, animation, asset pipeline. |
| `apps/web/package.json`, `apps/web/tsconfig.json`, `apps/web/vite.config.*`, `apps/web/index.html` | 3D lead during Wave 0B, then Wave 1E | 0B adds the renderer stack and build config. Ownership passes to 1E at the Wave 0 review. |
| `apps/web/scripts/smoke-check.ts` | Foundation (with `scripts/smoke.sh`) | Smoke test, not UI. |
| `apps/web/**` (everything else) | Wave 1E (observer UI) | `src/observer.ts` is the foundation-provided protocol client. |
| `internal/telemetry/**`, `firmware/**`, `infra/mosquitto/**` | Wave 1F (IoT) | |
| `internal/capabilities/**` | Foundation until Wave 3 | `CheckPolicy` invariants are security-critical (ADR 0009). |
| `tests/integration/**`, `infra/compose.yaml`, `infra/postgres/**`, `scripts/**` | Wave 2 (integration) | Foundation until then. 1F may add a `mosquitto` service to `infra/compose.yaml` through a request to the foundation owner. |

## Task breakdown after Wave 0A review

Each task lists its paths, its acceptance gate and its dependencies. Tasks in the same row group may run in parallel because their paths do not overlap.

### Wave 0B (3D lead): `apps/web/src/scene/**`, `assets/**`, and the `apps/web` build config

- Renderer vertical slice driven by `@symbios/contracts/fixtures` (`streamFixtures['island-walk']`, `WorldSnapshotFixtures`) through `StreamTracker`.
- Settle the ADR 0003 open items (voxel size, height step, pivot and forward, footprint rotation) and the `AssetManifest` shape. File the resulting contract change with the foundation owner.
- **Gate:** visual approval, measured frame times, pose interpolation under the `revision-gap` and `epoch-change` fixtures.

### Wave 0 review (foundation + 3D lead)

Foundation and the 3D lead froze `contracts/v1` at `1.0.0` on 2026-12-07. Wave 1A and the 3D lead agreed on the shared terrain input and obstacle rules in [ADR 0011](docs/adr/0011-shared-island-terrain.md). The Wave 1 tasks below may proceed under their listed dependencies.

### Wave 1 (parallel)

| Task | Paths | Scope | Gate |
| - | - | - | - |
| **1A** world engine | `internal/world/**`, `worlds/**` | Navigation grid with height sampling; metabolism (needs bands → `need_band_changed`); resources and growth; action systems implementing `Validator` and the lifecycle; placement bounds; perception → `Observation` projection. | Determinism tests (same seed and inputs give the same hash and events; checkpoint/restore continuity); all 12 actions covered; every reason code reachable. |
| **1B** persistence | `internal/store/**` | `EventLog` on `world_events`, command dedupe, checkpoints. One transaction per tick commit (ADR 0008). Startup restore. | Crash-around-commit tests, restart mid-action with no duplicate consumption, writer lock, migration idempotency. |
| **1C** cognition | `apps/mind/**` | Prompts per mode; reflection; memory and journal proposals; goal persistence; rule-fallback breadth. Keep `ResponsesClient` mocked. | Mocked success, refusal, timeout, invalid output and usage tests; no live calls; results validate. |
| **1D** runtime and transport | `internal/runtime/**`, `internal/api/**`, `cmd/runtime/**`, `internal/budget/**`, `tools/smokecheck/**` | Scheduler (one outstanding deliberation per creature, triggers, deadline, retry with backoff); grant sizing from the serialized request (ADR 0006); settle, expire and release wiring; WebSocket stream (ADR 0005, `coder/websocket` proposed); pause and resume admin; remaining read endpoints (§6 API). | Stream fixtures reproduced live; mind stopped or slowed → world still progresses; budget exhaustion → rules only. |
| **1E** observer UI | `apps/web/**` except `src/scene` | Panels (World, Mind, Journal, Observatory, Timeline, Admin), reconnect, version-mismatch, paused and stale states, "since last visit" from real events. | Screenshot tests against fixture streams. |
| **1F** telemetry | `internal/telemetry/**`, `firmware/**`, `infra/mosquitto/**` | MQTT ingest, synthetic device, `EnvironmentMapping` application, freshness decay. | Stale sensor falls back smoothly; mapping is a pure function (replayable). |

Dependencies:

- 1B's `EventLog` replaces `runtime.MemoryEventLog` behind the same interface.
- 1D consumes 1A's systems through `world.System` and 1B's stores through interfaces.
- Agree interface changes between 1A, 1B and 1D in a short design note **before** coding. Do not edit each other's paths.

### Wave 2 (integration): `tests/integration/**`, `infra/compose.yaml`, `infra/postgres/**`, `scripts/**`

Compose for the full stack, security review, recovery tests, and the §11 acceptance criteria. Host setup on the dedicated MacBook Pro M2 (ADR 0001; sleep is already disabled): launchd services, a stalled-tick alert, native Postgres, LAN bind with an admin token, and scheduled `pg_dump`.
