# Symbios

Symbios is a persistent artificial-life platform: a voxel world where a creature controlled by a language model lives, changes its environment, adapts, and creates. The world keeps running with no browser open and no human prompts, and the observer is meant to be compelling enough to leave open as a live digital nature documentary.

The direction is creative first. Symbios shows how an intelligence chooses to live and create, not whether it survives a demanding simulation. Building, drawing, writing, communication, exploration, and rest come before survival or technological optimization. There is no scripted career, no productivity target, and no permanent death in Genesis. Humans are visitors only: they may observe and later leave bounded words or drawings, but never move creatures, edit blocks, spawn resources, change time or laws, or assign goals.

## Illustrated project wiki

The [Symbios field guide](docs/wiki/index.md) covers the project roadmap, interactive 3D models, the runtime and cognition architecture, a recorded lake breach, and the island's actions, materials, recipes and settings. Its catalog is built from the checkout. Action availability comes from a cold-start Go observation.

After `mise install` and `pnpm install --frozen-lockfile`, run `mise exec -- sh docs/wiki/run.sh dev --host 127.0.0.1 --port 4174` and open [the local wiki](http://127.0.0.1:4174/). The launcher fetches the pinned VitePress CLI on first use. The dev server watches this checkout's inputs and refreshes the reference as they change. Agents can read the same generated Markdown under `docs/wiki/.generated/` while the server runs or after a build. Update `docs/wiki/roadmap.md` when a milestone changes. Use `mise exec -- sh docs/wiki/run.sh build` for a searchable static site in `docs/wiki/.vitepress/dist`.

## Status

- [W3.1](docs/superpowers/plans/2026-12-12-world-3-1-foundation.md) requires regional weather and ground fields in every world. The Go kernel runs the same laws for live ticks, recovery and private experiments.
- **Protocol 5.0.0 breaks compatibility with 4.2.0.** Upgrade the runtime, mind and viewer together. Reload open viewers. Start with a new file store or a new PostgreSQL database. Keep older saves with their matching runtime and bundle. There is no migration. [Recovery rules](contracts/README.md#compatibility-policy)
- The [world-first roadmap](docs/superpowers/plans/2026-12-10-world-first.md) covers the block world, durable history, weather and hydrology. Vegetation is the next phase.
- The creature mind is **not wired up yet**. The mind service exists and works standalone, but the runtime does not call it in production, so the creature currently acts from scripted command files only.

## How it works

The Go runtime owns the deterministic simulation and the voxel world. At the installed 100 ms step, actions run every tick, rain and water every five ticks, and weather and soil every 3,000 ticks. The TypeScript mind service turns bounded observations into decisions, using OpenAI when a key is configured and a deterministic rule-based fallback otherwise. The web app streams world state and renders it in Three.js. A file store or PostgreSQL keeps durable history. With no store or database configured, the runtime keeps history in memory until shutdown. All processes use Go or TypeScript bindings generated from `contracts/v1` and require an exact protocol match.

```
Browser (observer) <-- HTTP + WebSocket --> Go runtime (authoritative world)
                                              |  HTTP POST /v1/decisions
                                              v
                                    TypeScript mind --> OpenAI Responses API
                                              |
                                              v
                                          PostgreSQL
```

| Service | Address |
| --- | --- |
| Go runtime | `127.0.0.1:8080` |
| Mind | `127.0.0.1:8090` |
| Web observer (Vite dev) | `127.0.0.1:5173` |
| PostgreSQL (Docker Compose) | `127.0.0.1:5432` |

Genesis Island (`worlds/island`) has 512 × 80 × 512 half-metre blocks and 26 materials. The smaller Field garden (`worlds/fieldlab`) supplies the seed data for controlled World Lab layouts.

## Quickstart

Prerequisites: [mise](https://mise.jdx.dev/) (it provisions Go 1.27.4, Node 26, and pnpm 12 from `mise.toml`), and Docker for PostgreSQL.

```sh
mise install
cp .env.example .env   # fill in values; never commit real secrets
make setup             # pnpm install --frozen-lockfile
docker compose -f infra/compose.yaml --env-file .env up -d   # PostgreSQL
```

Run the pieces (each in its own terminal):

```sh
go run ./cmd/runtime
SYMBIOS_MIND_TOKEN=... node apps/mind/src/main.ts
pnpm --filter @symbios/web dev
```

For a durable W3.1 file store, start with a fresh directory and leave `SYMBIOS_DATABASE_URL` unset. The checkpoint interval accepts 1–600 ticks. At 10 Hz the default of 10 saves once a second. A 600-tick interval saves once a minute and reduces serialized checkpoint traffic by a factor of 60 at equal snapshot size. A restart can then replay up to 599 ticks of journaled history. Quiet ticks after the last durable record can be lost on a crash. The file store retains three checkpoints and keeps its event journal.

```sh
mkdir -p .data
store="$(mktemp -d .data/w31-store.XXXXXX)"
echo "$store"
SYMBIOS_STORE=file SYMBIOS_STORE_DIR="$store" \
  SYMBIOS_CHECKPOINT_EVERY_TICKS=600 go run ./cmd/runtime
```

Keep the chosen directory path for subsequent restarts. See the [historical W3 checkpoint costs](docs/superpowers/plans/2026-12-11-world-3-calibration.md#default-file-checkpoint-cadence).

Watch the scripted creature walk to the oak, or dig and build:

```sh
SYMBIOS_COMMAND_FILE=scripts/examples/walk-to-oak.json go run ./cmd/runtime
SYMBIOS_COMMAND_FILE=scripts/examples/dig-and-build.json go run ./cmd/runtime
```

Then look at the snapshot and event stream at `http://127.0.0.1:8080/v1/worlds/wld_island/snapshot` and `http://127.0.0.1:8080/v1/worlds/wld_island/events?after=0`.

### Private World Lab

In separate terminals, start the lab and its local viewer from the repository root.

```sh
go run ./cmd/worldlab view -case irrigation -arm treatment
pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open the [3D lab](http://127.0.0.1:5174/?stream=lab&quality=balanced), go to tick 72,000 and select the carrot bed at block (19, 3, 7). To inspect natural weather instead, restart the lab with `-case island` and reconnect. The viewer reads `/v1/lab/start` and uses only the private `/v1/lab/fields` socket. See the [headless weather and hydrology commands](docs/superpowers/plans/2026-12-12-world-3-1-foundation.md#release-commands).

### Tests and checks

```sh
make test      # check-gen, fmt-check, vet, Go tests, TS typecheck, TS tests
make smoke     # runtime + mind end to end, no OpenAI calls
make db-test   # Postgres store tests; needs SYMBIOS_TEST_DATABASE_URL
make ci        # make test plus make smoke
```

Without `SYMBIOS_TEST_DATABASE_URL`, the Postgres tests are skipped, not passed. No live OpenAI calls happen in tests, CI, or the smoke test.

## Project layout

| Path | What lives there |
| --- | --- |
| `cmd/runtime` | Go runtime entry point |
| `internal/world` | Pure simulation: state, steps, actions, navigation, observation, checkpoints |
| `internal/blocks` | Voxel codec, volume, liquid and block rules |
| `internal/runtime` | Simulation loop, scripts, mind client, budget |
| `internal/api` | HTTP and WebSocket transport, validation, streaming |
| `internal/store` | PostgreSQL persistence, migrations |
| `internal/budget` | LLM spend ledger, grants, settlement |
| `apps/mind` | TypeScript cognition worker: OpenAI provider and rule-based fallback |
| `apps/web` | Observer client: protocol client and Three.js voxel renderer |
| `contracts/v1` | Versioned JSON Schemas, the single source of truth (protocol 5.0.0) |
| `generated`, `packages/contracts` | Generated Go and TypeScript bindings, never hand-written |
| `worlds/island`, `worlds/fieldlab` | Island and field experiment inputs |
| `cmd/worldlab` | Private viewer, weather diagnostics and hydrology trials |
| `docs` | Architecture (the specification), ADRs, brainstorming, and plans |
| `tools/contractgen` | Contract code generator (`make gen`, `make check-gen`) |

## Roadmap: world first, then the mind

The world-first plan is [docs/superpowers/plans/2026-12-10-world-first.md](docs/superpowers/plans/2026-12-10-world-first.md). In order:

- **W0** Finish plan 5 water: water actually flows, deterministically.
- **W1** Durable world and multi-rate kernel: events and checkpoints survive restart.
- **W2** Celestial clock, seasons, climate, weather: a day, a year, and weather that does something.
- **W3** Soil, fields, and hydrology: ground that remembers water, heat, and nutrients.
- **W3.1** Require climate, soil, field-based rain and scheduled ticks in every world.
- **W4** Vegetation lifecycle: plants that grow, seed, and die with no creature touching them.
- **W5** Resource depth and geology: seeded, finite mineral veins worth prospecting for.
- **W6** Crafting and combination depth: stations, tools, and multi-step chains that turn materials into new things.
- **W7** World Lab, in parallel from W2: isolated headless experiments, accelerated runs, and determinism checks.

Only when the world gates are green does the creature and mind phase start: multi-level decisions (deterministic routine, cheap deliberation, occasional reflection, and later acquired reasoning and semantic decisions), learning that turns expensive episodes into validated skills, specialization that emerges from history rather than assigned roles, communication by explicit testimony and teaching, and adaptation through belief revision and a persistent goal graph. The full design is in [docs/brainstorming/Symbios Cognitive Architecture and Emergent Intelligence.md](docs/brainstorming/Symbios%20Cognitive%20Architecture%20and%20Emergent%20Intelligence.md).

## Key invariants

These come from [AGENTS.md](AGENTS.md) and [docs/architecture.md](docs/architecture.md). They are load-bearing, not style preferences.

- A tick is a transaction. Weather and fields can change without a block edit.
- Every change is validated, deterministic, and costed. The world package has no dependency on networking, databases, AI, wall clocks, or map-order dependence.
- Simulation state is never copied into the mind or the web. The mind proposes; the world validates and decides.
- Scripts are data, never executed.
- Contracts are generated, never hand-written. If you edit `contracts/v1`, run `make gen` and `make check-gen`.
- Secrets come from the environment only. Never commit `.env`, keys, or real tokens. Never log secrets, prompts, or model output.
- Report honestly: give the exact commands you ran and their real results. Never claim a test passed if you did not run it.

## Working in this repo

Read [AGENTS.md](AGENTS.md), [docs/architecture.md](docs/architecture.md), the ADRs in [docs/adr](docs/adr), and [contracts/README.md](contracts/README.md) before changing anything. The architecture document is the specification. This is a private project; the docs are the spec, and the plans in [docs/superpowers/plans](docs/superpowers/plans) are the record of what is decided, in progress, and done. CI runs on push to `main` and on pull requests (`.github/workflows/ci.yml`): `make test`, `make db-test`, and `make smoke`.
