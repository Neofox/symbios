# AGENTS.md: working in the Symbios repository

Read this file, `docs/architecture.md`, `docs/adr/` and `contracts/README.md` before changing anything. The architecture document is the specification. The ADRs record how Wave 0A made it concrete.

## Ground rules

1. **Stay inside your paths** (ownership table below). If you need a change elsewhere, ask that path's owner. Contract changes always go to the foundation owner.
2. **Never hand-write a DTO.** Every cross-process message is a generated contract (`generated/go/contracts`, `@symbios/contracts`). Validate on receipt and before sending.
3. **Go is the only authority.** `internal/world` stays pure: no network, database, AI, wall clock, OS or map-order dependence. `internal/world/deps_test.go` enforces the import boundary.
4. **Determinism:** fixed step, `world.Rand` only, ascending entity-ID iteration, explicit inputs. Add a determinism test for every new system.
5. **No live OpenAI calls** in tests, CI or the smoke test. Mock at `Judger` and `Writer` (`internal/mind/models`), or serve made-up replies to `models.NewOpenAI` on loopback. Model IDs and prices in the repo are synthetic. Real ones live in operator config (`config/pricing.json`, gitignored), with `verified: true` set by a human.
6. **Secrets** come from the environment only. Never commit `.env`, keys or real tokens. Never log secrets, prompts or model output.
7. **Report honestly.** Give the exact commands you ran and their real results. Never claim a test passed if you did not run it. Say what you skipped.
8. **JS tooling:** use pnpm (pinned in `mise.toml` and `packageManager`), not npm, yarn or bun. TS sources must stay erasable (no enums, no parameter properties) and use `.ts` relative imports.
9. **Work in a dedicated git worktree per task.** Make focused commits. Do not run two agents on the same paths.
10. **Pre-release support is current-only.** Replace obsolete formats and fixtures in place. Reject incompatible saves and start fresh. Do not add backward compatibility, fallback readers or save migrations.

## Block world base (2026-12-08) and world-first phases

The plans of the [block world roadmap](docs/superpowers/plans/2026-12-08-block-world-roadmap.md) and the phases of the [world-first plan](docs/superpowers/plans/2026-12-10-world-first.md) (W0–W7 and their execution plans; W1 through W7, W2.1 and W2.2 so far) are built by one executor. The latest is block world [plan 6](docs/superpowers/plans/2026-12-21-block-world-6-buildings.md): a home of blocks, ladders and `pick_up` ([ADR 0025](docs/adr/0025-buildings-ladders-pick-up.md)). For all of these plans, the ownership table below and ground rule 1 ("Stay inside your paths", contract changes through the foundation owner) do not apply. The [creature foundations](docs/superpowers/plans/2026-12-23-creature-foundations.md) are built the same way, on their own branch. Their contract changes are made in place under [ADR 0012](docs/adr/0012-block-world.md). Every other rule here still holds. The design is in the [block world spec](docs/superpowers/specs/2026-12-08-block-world-design.md).

## Commands

Run once: `mise install && pnpm install --frozen-lockfile`

| Goal | Command |
| - | - |
| Regenerate bindings after editing `contracts/v1` | `make gen` |
| Fail on generated drift | `make check-gen` |
| Everything CI runs, except Postgres and smoke | `make test` (check-gen, fmt-check, vet, `go test ./...`, `pnpm -r run typecheck`, `pnpm -r run test`). CI runs the World Lab's tests in a job of their own (`make test-lab`). |
| Postgres tests (store, world log, runtime parity and restart) | `SYMBIOS_TEST_DATABASE_URL=postgres://… make db-test` runs `./internal/store/...`, `./internal/runtime/`, `./cmd/runtime/` and the mind's `./internal/mind/db/` and `./internal/mind/live/` against it, each test in a fresh schema (start Postgres with `docker compose -f infra/compose.yaml --env-file .env up -d`, or use any local Postgres ≥ 16) |
| End-to-end smoke (runtime and the creature's mind, no OpenAI) | `make smoke` |
| Targeted race-detector tests (CI runs them in a parallel job) | `make race` |
| Full CI equivalent | `make ci` with `SYMBIOS_TEST_DATABASE_URL` set, plus `make race` |
| Download the block world | `curl --compressed http://127.0.0.1:8080/v1/worlds/wld_island/blocks` |
| Run the runtime | `go run ./cmd/runtime` (env: see `.env.example`) |
| Choose the world store | `SYMBIOS_STORE=postgres` (the default whenever `SYMBIOS_DATABASE_URL` is set), `SYMBIOS_STORE=file` with `SYMBIOS_STORE_DIR=<dir>` (development, World Lab, smoke), or `SYMBIOS_STORE=memory` (the default without a URL; lost on restart). A restart restores the durable store and replays its log tail into a new epoch. `SYMBIOS_CHECKPOINT_EVERY_TICKS` (1–600, default 10) sets the checkpoint period. |
| Start a world over (a durable world refuses to start on another bundle, schedule or protocol, or on a diverged replay) | Stop the runtime, then give it a fresh store: a new, empty `SYMBIOS_STORE_DIR`, or on Postgres `BEGIN; DELETE FROM world_events WHERE world_id = 'wld_island'; DELETE FROM commands WHERE world_id = 'wld_island'; DELETE FROM checkpoints WHERE world_id = 'wld_island'; COMMIT;` |
| Walk to the oak on the installed island | `SYMBIOS_COMMAND_FILE=scripts/examples/walk-to-oak.json go run ./cmd/runtime`. Watch the creature in `/v1/worlds/wld_island/snapshot` and its action transitions in `/v1/worlds/wld_island/events?after=0`. |
| Dig and build on the island | `SYMBIOS_COMMAND_FILE=scripts/examples/dig-and-build.json go run ./cmd/runtime`. After the oak walk the creature gathers at the quarry, digs a stone, crafts cobble, clears a small tree, crafts planks and builds a 2 × 2 wall; each edit is one `blocks_changed` in `/v1/worlds/wld_island/events?after=0`. |
| Breach the pond and the lake | `SYMBIOS_COMMAND_FILE=scripts/examples/breach.json go run ./cmd/runtime`. The creature digs the pond's bank, then walks to the lake and digs under its edge. Watch `wb_lake` in `/v1/worlds/wld_island/blocks` and the `flow` events in `/v1/worlds/wld_island/events?after=0`. |
| Make a knife, build a workbench, place a stool and rest | `SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/workshop.json go run ./cmd/runtime`. The 17-command script checks the first chain. For its test and negative controls run `go test -count=1 -run '^TestWorkshop' ./cmd/runtime ./cmd/worldlab`. |
| Record and verify all fourteen chains | `go run ./cmd/worldlab workshop -seed 20261207 -commands docs/superpowers/evidence/2026-12-15-w6/commands.jsonl -out <new dir>` then `go run ./cmd/worldlab verify-workshop -out <dir>`. Require exit zero on the full verification. Add `-window 36` only for a partial replay of the kiln becoming ready. [Reproduction and survey](docs/superpowers/evidence/2026-12-15-w6/trip.md#reproduce-and-verify) |
| Watch the recorded workshop | `go run ./cmd/worldlab view -case workshop -results <dir>` with the private web viewer below. Seek to tick 71,539 for the [kiln cycle](docs/wiki/recipes.md) or 7,215,700 for torchlight. |
| Record and verify the home trip | `go run ./cmd/worldlab home -seed 20261207 -commands docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl -out <new dir>` then `go run ./cmd/worldlab verify-home -out <dir>`. The creature sleeps in its bed, climbs the watchtower on ladders and repairs its cottage. Only a zero exit on the full verification counts. Add `-window 5` only for a partial replay of one climb. [Reproduction and survey](docs/superpowers/evidence/2026-12-21-plan6/home.md#reproduce-and-verify) |
| Watch the recorded home trip | `go run ./cmd/worldlab view -case home -results <dir>` with the private web viewer below. [Where to seek](docs/reviews/2026-12-21-buildings.md#3-watch-it) |
| Let a mind into the creature | Set the same `SYMBIOS_CREATURE_KEY` (24 characters or more) for `go run ./cmd/runtime` and `go run ./cmd/mind`, and give the mind a place for its life: a database of its own (`SYMBIOS_MIND_DATABASE_URL`) or a directory (`SYMBIOS_MIND_DIR`). Chance draws a newborn's character. That place is the creature: keep it, and the same one comes back. For a new life in the same database give it a new name (`SYMBIOS_LIFE`). Never drop that database to start over: it holds the ledger of what was spent. Without a mind the creature dozes. |
| Move a creature to a fresh island | Start its mind once with `go run ./cmd/mind -move`. It keeps its name, character, skills, memories, works and letters; what it built stays behind. Without `-move` a mind refuses to live in another world than its own. |
| Write to the creature | The letter button of the viewer, or `curl -H 'Content-Type: application/json' -d '{"name":"…","words":"…"}' http://127.0.0.1:8080/v1/worlds/wld_island/letters`. It hears the bell and reads the letter when it likes. `GET` the same address lists all letters. |
| Prove the creature foundations | `node scripts/creature-proofs.mjs` runs all eighteen proofs (some four minutes) and prints a line for each. Add numbers for some of them, and `--trips` to record both trips anew. Only a zero exit counts. |
| Watch from your other devices | Build the viewer (`pnpm --filter @symbios/web build`), start the runtime and `pnpm --filter @symbios/web preview` (port 4173) with the same `SYMBIOS_VIEWER_HOSTS=<name>.ts.net`, then `tailscale serve --bg --https=<free port> http://127.0.0.1:4173`. Never put the development server on a network: it hands out project files. |
| See what the creature thinks | Open the viewer on a live world and press M, or `curl http://127.0.0.1:8080/v1/worlds/wld_island/creatures/ent_000001/panel`. The panel is for reading only, and the character is never in it. |
| Live and prove a life in the lab | `go run ./cmd/worldlab life -seed 3 -hours 12 -out <new dir>` (one island day, about half a minute), then `go run ./cmd/worldlab verify-life -out <dir>`: it lives the record again and the whole life anew. Only a zero exit counts. |
| Let the mind ask language models (it costs money) | Besides its key it needs all three: its own database, `OPENAI_API_KEY`, and `SYMBIOS_PRICING_FILE=config/pricing.json` with prices that a person has confirmed. `SYMBIOS_TRIAL=<name>` with `SYMBIOS_TRIAL_USD=<dollars>` caps one whole trial. Without any of them it lives by its own rules. [Limits](docs/adr/0007-credit-aware-usage-ledger.md) |
| Measure what a thought costs (it costs money) | `go run ./cmd/worldlab questions -seed 3 -out <new file>` collects typical questions for free. `go run ./cmd/mind -ask <file>` puts them to the real models once and prints tokens, dollars and answers. |
| One Go package / one TS package | `go test ./internal/world/` / `pnpm --filter @symbios/mind test` |
| Record and compare two experiments | `go run ./cmd/worldlab suite -profile quick -out <new dir>` then `go run ./cmd/worldlab view -run <dir>/irrigation/treatment -compare <dir>/irrigation/control`. Use the Vite command below. [Forks and replay](docs/running.md#record-and-fork-an-experiment) |
| Inspect the W7 matrix (177 runs) | `go run ./cmd/worldlab suite -profile full -dry-run` or `-preflight`. Quick and `-max-ticks` runs are partial. Use `-workers N` for 1–8 independent groups. [Compressed recordings and native verification](docs/running.md#storage-and-full-runs) · [Checks and storage](docs/reviews/2026-12-20-world-lab.md) |
| Private World Lab viewer | `go run ./cmd/worldlab view -case irrigation -arm treatment` (flags `-case`, default `island`; `-arm`; `-seed`; `-results DIR` for a recorded vegetation arm, workshop trial or home trial; `-port`, default 8091), then in another terminal `pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174` and open `http://127.0.0.1:5174/?stream=lab&quality=balanced` |
| Headless vegetation run and its independent check | `go run ./cmd/worldlab vegetation -case lineage -seed 20261208 -out <new dir>` (cases `lineage`, `competition`, `grove`, `geometry`, `products`, `scale`, `forest-island`, `forest-basins`, `seasons`, `island`, `island-seasons`; optional `-arm`, `-ticks`, `-sample-every`, `-inputs-only`), then `go run ./cmd/worldlab verify-vegetation -out <dir>` (add `-csv <new file>` for daily metrics). Only a zero exit counts. |
| Headless geology and gathering | `go run ./cmd/worldlab geology -case prospect -seed 20261207` (also `gather` and `scarcity`). [Checks and viewer](docs/reviews/2026-12-14-geology.md) |
| Harvest six wild ingredients from spawn | `go run ./cmd/worldlab geology -case crops -seed 20261207` · [Commands, inventory and restart check](docs/superpowers/evidence/2026-12-15-pre-w6/walk.md) |
| Record and check three years of seasons | `go run ./cmd/worldlab vegetation -case seasons -seed 20261208 -out <new dir>` (gate seeds 20261207, 20261208, 20261211, 20261219 and 20261220; 20261231 is held out), then `go run ./cmd/worldlab verify-seasons -out <dir>` (add `-repeat <second dir of the same seed>` to compare two recordings). Only a zero exit counts. [Release runs](docs/superpowers/evidence/2026-12-17-w2-1/release.md) |
| Record and check three years on the island | `go run ./cmd/worldlab vegetation -case island -seed 20261208 -out <new dir>` (about an hour; the same gate climates and held-out seed), then `go run ./cmd/worldlab verify-island -out <dir>` (add `-repeat <second dir of the same seed>` to compare two recordings). Only a zero exit counts. [Gate evidence](docs/superpowers/evidence/2026-12-18-island/gate.md) |
| Watch a year on the island | `go run ./cmd/worldlab view -case island -arm single -seed 20261207 -results <dir>/single` with the private web viewer below. [Where to seek](docs/reviews/2026-12-18-island-redesign.md#5-watch-a-year) |
| Watch a year of seasons | `go run ./cmd/worldlab view -case seasons -arm single -seed 20261208 -results <dir>/single` with the private web viewer below. It takes about a minute and a half to start. [Where to seek](docs/reviews/2026-12-17-four-seasons.md#5-watch-a-year) |
| Seasons tools | `go run ./cmd/worldlab climate -world worlds/seasonlab -seed N -years 3 -out <new file>` (each region's season table), `go run ./cmd/worldlab season-probe -case seasons -seed N -days 180 -out <new file>` (daily snow, ice, frost and plant counts) and `go run ./cmd/worldlab traps -world worlds/seasonlab` (or `-world worlds/island`; nonzero exit on any trapped column or pool) |
| Other headless World Lab runs | `go run ./cmd/worldlab hydrology -case <name> -out <new dir>` and `go run ./cmd/worldlab weather -ticks N -sample-every N -csv <new file> -summary <new file>`. Run `go run ./cmd/worldlab` for the usage line and `<subcommand> -h` for flags. |
| Historical W4 Freeze 2 checker | `bash scripts/verify-vegetation.sh [--freeze \| --csv-dir <new dir>] <dir>`. It pins the Freeze 2 inputs; run it from checkout `1aa7485` as [Running Symbios](docs/running.md#private-world-lab) describes, not on current `main`. |
| Build or preview the wiki | `sh docs/wiki/run.sh build` (or `sh docs/wiki/run.sh dev`) |

**Use a fresh store for [fishing and warmth](docs/adr/0030-fishing-warmth-and-quiet-time.md)** ([works and letters](docs/adr/0029-works-and-letters.md) used protocol 9.7.0 and actions 12; [dozing and tasting](docs/adr/0028-a-mind-outside-the-world.md) used protocol 9.6.0, actions 11 and checkpoint 21; [animals](docs/adr/0027-animals.md) used protocol 9.5.0 and checkpoint 20; [block world plan 6](docs/adr/0025-buildings-ladders-pick-up.md) used protocol 9.4.0, actions 9 and checkpoint 19). Protocol 9.8.0, navigation rules `symbios-navigation-v3` (ladders), block format 3, checkpoint 22 (20 sections). Weather 2, rain 3, soil 6, liquids 10 and vegetation 5. Each 100 ms tick ends with resources 1 → workshop 1 → animals 1 → minds 1 → actions 13. The installed island has four seasons with winter on. Keep intermediate saves with their original binaries and data.

**A law bump needs a fresh store.** A durable world refuses another bundle, schedule or protocol. Every change to a system's law version or cadence, for example each liquid, soil or vegetation law bump, and every new island bundle therefore needs a fresh store (see "Start a world over"). `contracts/README.md` lists the current schedule.

Without `SYMBIOS_TEST_DATABASE_URL`, `go test ./...` **skips** the Postgres tests in every package `make db-test` runs (`internal/store`, `internal/mind/db`, a crash test in `internal/mind/live`, `internal/runtime`'s world log parity test and `cmd/runtime`'s `TestBreachRestartMidDrain/postgres`). Report that as "skipped", not "passed". Set `SYMBIOS_TEST_DATABASE_REQUIRED=1` (as CI does) to make a missing URL fail instead of skip.

On macOS, Postgres needs `wal_sync_method = fsync_writethrough` for its commits to survive power loss (the default skips `F_FULLFSYNC`); the Wave 2 host setup sets it on the M2.

## Ownership (non-overlapping paths)

| Paths | Owner | Notes |
| - | - | - |
| `contracts/**`, `generated/**`, `packages/contracts/**`, `tools/contractgen/**`, `tests/contracts/**` | Foundation / architecture owner | All contract edits. Others file a request. |
| `go.mod`, `go.sum`, `package.json`, `pnpm-workspace.yaml`, `pnpm-lock.yaml`, `tsconfig.base.json`, `mise.toml`, `Makefile`, `.github/**`, `.gitignore`, `.env.example`, `config/pricing.example.json` | Foundation | Request dependency additions here. Package-level `package.json` deps belong to the package owner, but lockfile changes are merged by the foundation owner. |
| `AGENTS.md` (and `CLAUDE.md`, a symlink to it), `docs/architecture.md`, `docs/adr/**` | Foundation | New ADRs come in through review. Edit `AGENTS.md` only; never replace the symlink with a copy. |
| `docs/wiki/**` | Integration (Wave 2) | VitePress field guide. Carries release evidence with the plan ledgers; refresh its roadmap and architecture pages when a plan lands. |
| `docs/reviews/**` | Integration (Wave 2) | Dated review and study records with their evidence links. |
| `internal/world/**`, `internal/blocks/**`, `worlds/**` | Wave 1A (world engine) | `worlds/**` covers the installed `worlds/island` and the World Lab layouts in `worlds/fieldlab`. `worlds/island/manifest.json` spatial values need 3D-lead sign-off (ADR 0003). `internal/blocks` implements the ADR 0012 codec and fingerprints; keep it in step with the TypeScript codec in `packages/contracts` (foundation). |
| `cmd/worldlab/**` | Lab (World Lab, W7) | Headless experiments and the private lab viewer server. Reuses the world kernel; never opens an operator store. |
| `internal/store/**` | Wave 1B (persistence) | Add migrations as new files; never edit an applied migration. |
| `internal/mind/**`, `cmd/mind/**` | Wave 1C (cognition) | `internal/mind/models/openai.go` is the only file that knows OpenAI's library. The mind may import the contracts and `internal/pg`, and nothing else of the world's. |
| `internal/runtime/**`, `internal/api/**`, `cmd/runtime/**`, `tools/smokecheck/**` | Wave 1D (runtime, transport, scheduler) | |
| `internal/mind/budget/**` | Wave 1C | Policy and semantics changes (ADR 0007) need foundation review. The conformance suite must stay green for both stores. |
| `apps/web/src/scene/**`, `assets/**` | 3D lead (Wave 0B) | Renderer, camera, animation, asset pipeline. |
| `apps/web/package.json`, `apps/web/tsconfig.json`, `apps/web/vite.config.*`, `apps/web/index.html` | 3D lead during Wave 0B, then Wave 1E | 0B adds the renderer stack and build config. Ownership passes to 1E at the Wave 0 review. |
| `apps/web/scripts/smoke-check.ts` | Foundation (with `scripts/smoke.sh`) | Smoke test, not UI. |
| `apps/web/**` (everything else) | Wave 1E (observer UI) | `src/observer.ts` is the foundation-provided protocol client. |
| `internal/telemetry/**`, `firmware/**`, `infra/mosquitto/**` | Wave 1F (IoT) | |
| `internal/capabilities/**` | Foundation until Wave 3 | `CheckPolicy` invariants are security-critical (ADR 0009). |
| `tests/integration/**`, `infra/compose.yaml`, `infra/postgres/**`, `scripts/**` | Wave 2 (integration) | Foundation until then. 1F may add a `mosquitto` service to `infra/compose.yaml` through a request to the foundation owner. |

## Current work

The [world-first plan](docs/superpowers/plans/2026-12-10-world-first.md) set the order: finish a living world (W0–W7) before the creature mind. All of W0–W7 are complete as of 21 December 2026; W4 closed with its gate narrowed to the installed island. Block world plan 6 (buildings, ladders and `pick_up`) followed them; its rulings and sign-offs are in the [review record](docs/reviews/2026-12-21-buildings.md). [Light and sky](docs/adr/0026-light-and-sky.md), the viewer's mirror check, 14 recipes and [sheep and rabbits](docs/adr/0027-animals.md) landed on 23 December 2026. Jérôme approved the light and the animals. The creature phase follows. Its first part, the [creature foundations](docs/superpowers/plans/2026-12-23-creature-foundations.md) ([ADR 0028](docs/adr/0028-a-mind-outside-the-world.md)), is being built on the branch `creature-foundations`. Each phase gets its own execution plan and ledger under `docs/superpowers/plans/`. Its §1.2 tracks open architecture follow-ups and its §5.1 lists what waits for the mind phase (scheduler, memory, journal, goals, reflection).

The Wave 0A task breakdown (Waves 0B, 1A–1F and 2) is historical: `git show 0bcb76d:AGENTS.md`. The ownership table keeps its wave names as owner labels: 0B 3D lead, 1A world engine, 1B persistence, 1C cognition, 1D runtime and transport, 1E observer UI, 1F telemetry, 2 integration. Still binding from it:

- When different agents own world, store and runtime work, agree interface changes in a short design note **before** coding.
- Wave 2 host setup on the dedicated MacBook Pro M2 has no artifacts in the repository yet: launchd services, a stalled-tick alert, native Postgres, LAN bind with an admin token and scheduled `pg_dump` ([ADR 0001](docs/adr/0001-topology-and-language-split.md)).
