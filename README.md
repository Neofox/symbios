# Symbios

Symbios is a persistent voxel world for artificial life. Its goal is a creature that can choose what to do, change its surroundings and learn from the results. The world keeps running with no browser open and no human prompts, and the observer is meant to be compelling enough to leave open as a live digital nature documentary.

The direction is creative first. Symbios shows how an intelligence chooses to live and create, not whether it survives a demanding simulation. Building, drawing, writing, communication, exploration, and rest come before survival or technological optimization. There is no scripted career, no productivity target, and no permanent death in Genesis. Humans are visitors only: they may observe and later leave bounded words or drawings, but never move creatures, edit blocks, spawn resources, change time or laws, or assign goals.

## Illustrated project wiki

The [Symbios field guide](docs/wiki/index.md) includes a [World Lab walkthrough](docs/wiki/lab.md), the project roadmap, interactive 3D models, the runtime and cognition architecture, and a recorded lake breach. Its action list comes from a fresh Go observation. Material, root zone and climate tables come from the installed island manifest.

After `mise install` and `pnpm install --frozen-lockfile`, run `mise exec -- sh docs/wiki/run.sh dev --host 127.0.0.1 --port 4174` and open [the local wiki](http://127.0.0.1:4174/). The launcher fetches the pinned VitePress CLI on first use. The dev server watches this checkout's inputs and refreshes the reference as they change. Agents can read the same generated Markdown under `docs/wiki/.generated/` while the server runs or after a build. Update `docs/wiki/roadmap.md` when a milestone changes. Use `mise exec -- sh docs/wiki/run.sh build` for a searchable static site in `docs/wiki/.vitepress/dist`.

## Status

**17 December 2026 · [Four seasons in World Lab](docs/reviews/2026-12-17-four-seasons.md).** The year now has a dry, hot summer, a wet autumn, a snowy winter and a spring thaw in the private seasons lab. Snow lies and melts, ponds and ground freeze, broadleaf trees go bare and perennials sleep through the frost. The independent check passed three years on five climates and on the held-out one. The installed island behaves exactly as before. Jérôme's viewer approval is pending. [ADR 0022](docs/adr/0022-four-seasons.md)

**16 December 2026 · [One workshop from spawn](docs/superpowers/evidence/2026-12-15-w6/trip.md).** A scripted creature gathered its own materials, grew flax and wheat and built five stations. All fourteen crafting chains passed on one island. The [illustrated guide](docs/wiki/recipes.md) follows one charcoal batch from loading through pickup. [Replay the trip](#building-a-workshop) or inspect the [day and night views](docs/wiki/lab.md#the-workshop-by-day-and-night). The W4 succession gate remains open.

**15 December 2026 · [Six ingredients in one walk](docs/superpowers/evidence/2026-12-15-pre-w6/walk.md).** From spawn the creature followed the [south trail](docs/superpowers/evidence/2026-12-15-pre-w6/viewer.md) to mushrooms, herbs, flax and wheat. It gathered both kinds of seed and cleared those same plants for fibre and grain. All six items were in inventory by tick 2,031. This proves one opening harvest.

**15 December 2026 · [Smaller checkpoints](docs/superpowers/evidence/2026-12-15-checkpoint-15/stores.md).** In six simulated minutes on the same island, the file store wrote 16.2 MB of periodic checkpoints at the default interval, down from 3.33 GB. A tick that saved the world took 15.59 ms on average, down from 47.33 ms. Both runs reopened to the expected state.

**14 December 2026 · [W5 geology and gathering](docs/reviews/2026-12-14-geology.md).** The scripted creature mined an iron seam, made a mosaic and found the cut empty a season later. A separate [two-year experiment](docs/superpowers/evidence/2026-12-14-w5/scarcity.md) recorded four twig harvests and 116 shortages.

In the [five-climate basin comparison](docs/reviews/2026-12-14-ground-comparison.md), buried layers had no measurable effect while the surface stayed intact. Removing one grass block added 19–29 days of standing water at that spot over three years. Only one of ten cuts met the clearing’s succession criteria. None of the 30 runs passed the full forest check. The W4 gate remains open.

**13 December 2026 · W4 vegetation is on `main`. Its ecological release gate remains open.** Freeze 2 passed all 130 controls and three island runs. All three basin runs missed the established offspring requirement. The first basin run and its repeat also failed to restore tree dominance in the gap. See the [release decision](docs/superpowers/plans/2026-12-12-world-4-vegetation.md#release-decision) and [basin evidence](docs/superpowers/plans/2026-12-12-world-4-calibration.md#freeze-2-basins).

**[Shallow pools through the wet season](docs/reviews/2026-12-13-shallow.md).** Liquid law 7 corrects uneven pours and prevents pools from exceeding their outlet capacity after a merge. Both laws ended the first year with 41.5% of initially dry soil flooded on the tested island. The pooled water had lower outlets, but the shelves retained enough water to flood roots.

**[What keeps the flats wet?](docs/reviews/2026-12-13-water.md)** Liquid law 6 compares the heights of competing runoff outlets. In a matched 15-day island check, mean newly flooded area fell from 168 to 61 m². The [water study](docs/wiki/lab.md#why-do-the-flats-stay-wet) separates rainfall, uptake, evaporation and drainage.

**[Genesis Island drainage](docs/reviews/2026-12-13-glade.md).** The mushroom glade now steps down to the eastern shelf. Across ten years of matched weather under liquid law 5, mean daily flooding fell 9.1% and flood deaths fell from 1,056 to 846. Broad flats still hold standing water.

**[Transport and drainage](docs/reviews/2026-12-13-transport.md).** Liquid law 5 fixes missed water spread in shallow pools and delayed settlement. The lab now checks the feasibility of seed losses. Lower outlets restored uphill nutrient movement in test landscapes. Four of five original basins still missed the three-year succession requirement.

**[W4.1 nutrient model](docs/reviews/2026-12-13-nutrients.md).** The [original study](docs/reviews/2026-12-13-ecosystem.md) found no trees or viable tree seeds after twenty years in five basins. With bounded reserves and local nutrient recycling, the same basins retained 77 trees and 266 viable tree seeds. All 130 controls passed. Only one basin met the three-year gap recovery requirement. High-ground nutrient stocks declined in all five. These results used liquid law 4. [Compare both models](docs/wiki/lab.md#what-survives-twenty-years).

The [repository review and prioritized plan](docs/reviews/2026-12-13-repository-review.md) covers recovery, stream handling, vegetation evidence and Mind accounting. The stricter verifier reproduced all 90,177 daily rows. Eight of the [25 follow-up basin comparisons](docs/superpowers/evidence/2026-12-13-w4-basins.csv) passed. The [benchmark data](docs/reviews/2026-12-13-benchmarks.csv) includes checkpoint and restart measurements.

In World Lab, [follow a carrot and its fertile offspring](docs/wiki/lab.md#follow-a-carrot-lineage) or [compare the same bed with and without irrigation](docs/wiki/lab.md#one-dig-two-outcomes). One dig raised the carrot’s condition from 46% to 68.7% after two simulated hours.

The historical [W3.1 checks](docs/superpowers/plans/2026-12-12-world-3-1-foundation.md#final-review-and-verification) matched W3 across 96 CSVs and 24 event digests. Water and nutrients balanced at every one of 28,517 samples. The repeat covered ten controlled cases, two years in the alternate basins and 60,000 ticks on Genesis Island.

- [W3.1](docs/superpowers/plans/2026-12-12-world-3-1-foundation.md) requires regional weather and ground fields in every world. The Go kernel runs the same laws for live ticks, recovery and private experiments.
- **Start a fresh store for [checkpoint 18](docs/adr/0022-four-seasons.md#versions).** W2.1 uses protocol 9.1.0, weather law 2, rain law 3, soil law 5, liquids law 9, vegetation law 4 and actions law 8. Deploy the runtime, mind and viewer together with block format 3. Reload open viewers. Earlier checkpoints and intermediate builds are incompatible. Keep old saves with their original runtime and bundle. [Recovery rules](contracts/README.md#compatibility-policy)
- The [world-first roadmap](docs/superpowers/plans/2026-12-10-world-first.md) covers the block world, durable history, weather and hydrology. The [W4 record](docs/superpowers/plans/2026-12-12-world-4-calibration.md) separates calibration from release evidence.
- The creature mind is **not wired up yet**. The mind service exists and works standalone, but the runtime does not call it in production, so the creature currently acts from scripted command files only.

## How it works

The Go runtime owns the deterministic simulation and the voxel world. At the installed 100 ms step, resources, workshop and actions run in that order every tick, rain and water every five ticks, and weather, soil and vegetation every 3,000 ticks. The soil step allocates water and nutrients among competing roots. Plants then grow, disperse seeds, wither or return litter to the soil. A gap can remain empty. The standalone TypeScript Mind uses deterministic rules unless an inference provider is enabled and the request carries a budget grant. A failed inference returns a failure with usage. The web app streams world state and renders it in Three.js. A file store or PostgreSQL keeps durable history. With no store or database configured, the runtime keeps history in memory until shutdown. All processes use Go or TypeScript bindings generated from `contracts/v1` and require an exact protocol match.

```
Live observer  <--- HTTP and WebSocket ---> Go runtime ---> memory, files or PostgreSQL
Scripted commands -------------------------> Go runtime
Private viewer <--- lab start and fields --> World Lab  ---> isolated Go simulation
Standalone Mind <--- decision requests ---- test clients
```

| Service | Address |
| --- | --- |
| Go runtime | `127.0.0.1:8080` |
| Mind | `127.0.0.1:8090` |
| Web observer (Vite dev) | `127.0.0.1:5173` |
| PostgreSQL (Docker Compose) | `127.0.0.1:5432` |

Genesis Island (`worlds/island`) has 512 × 80 × 512 half-metre blocks and 40 materials. The smaller Field garden (`worlds/fieldlab`) supplies the seed data for controlled World Lab layouts.

## Quickstart

[mise](https://mise.jdx.dev/) provisions Go, Node and pnpm from `mise.toml`. The in-memory runtime and World Lab work without Docker. Use Docker only if you want the bundled PostgreSQL service.

```sh
mise install
mise exec -- pnpm install --frozen-lockfile
mise exec -- go mod download
```

For a live observer, start the runtime and Vite in separate terminals. Open [the island](http://127.0.0.1:5173/). A fresh shell with no store or database settings starts a temporary world. The standalone mind service is optional.

```sh
mise exec -- go run ./cmd/runtime
mise exec -- pnpm --filter @symbios/web dev
```

To use local PostgreSQL, copy `.env.example` to a new `.env` if needed, configure the local password and start the database with `docker compose -f infra/compose.yaml --env-file .env up -d`. Set `SYMBIOS_DATABASE_URL` in the runtime shell to a fresh database before launching Go. Each running world uses one dedicated PostgreSQL writer connection in addition to the read pool. Keep credentials out of Git.

For a durable file store, start with a fresh directory and leave `SYMBIOS_DATABASE_URL` unset. The checkpoint interval accepts 1–600 ticks. At 10 Hz the default of 10 saves once a second. A 600-tick interval saves once a minute and reduces serialized checkpoint traffic by a factor of 60 at equal snapshot size. A restart can then replay up to 599 ticks of journaled history. Quiet ticks after the last durable record can be lost on a crash. The file store retains the newest three `checkpoints/<tick>.ckpt` files under the world ID and keeps its `journal.jsonl`.

```sh
mkdir -p .data
store="$(mktemp -d .data/island-store.XXXXXX)"
echo "$store"
SYMBIOS_STORE=file SYMBIOS_STORE_DIR="$store" \
  SYMBIOS_CHECKPOINT_EVERY_TICKS=600 mise exec -- go run ./cmd/runtime
```

Reuse that directory on subsequent restarts. If startup finds a legacy `.json` checkpoint, even alongside `.ckpt` files, it stops before journal repair or cleanup. Preserve the directory and start with a new empty one. For a damaged journal, keep the entire store intact for investigation. [Checkpoint and restart measurements](docs/superpowers/evidence/2026-12-15-checkpoint-15/stores.md)

Run one script per fresh world. The [prospecting walk](docs/reviews/2026-12-14-geology.md#watch-the-cut) ends by recovering the mosaic.

```sh
SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/prospect.json mise exec -- go run ./cmd/runtime
SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/walk-to-oak.json mise exec -- go run ./cmd/runtime
SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/dig-and-build.json mise exec -- go run ./cmd/runtime
```

Then look at the snapshot and event stream at `http://127.0.0.1:8080/v1/worlds/wld_island/snapshot` and `http://127.0.0.1:8080/v1/worlds/wld_island/events?after=0`.

### Building a workshop

The [short script](scripts/examples/workshop.json) gathers materials, crafts a retained knife, makes and places a workbench, then makes a stool on it, places the stool and rests. Its 17 commands exercise the first chain. The Lab test also checks the missing knife and bench cases.

```sh
mise exec -- go test -count=1 -run '^TestWorkshop(Script|Smoke)$' ./cmd/runtime ./cmd/worldlab
SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/workshop.json mise exec -- go run ./cmd/runtime
```

For all fourteen chains, run the [297 recorded commands](docs/superpowers/evidence/2026-12-15-w6/commands.jsonl) with the private Lab. The full verifier replays from spawn and checks each saved interval. Require exit zero and `verified 14 chains from spawn, 65 windows, cursor=11843`. The [trial record](docs/superpowers/evidence/2026-12-15-w6/trip.md#reproduce-and-verify) includes a fresh survey and the final hash.

```sh
out=$(mktemp -d)
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" workshop -seed 20261207 -commands docs/superpowers/evidence/2026-12-15-w6/commands.jsonl -out "$out/trip"
"$out/worldlab" verify-workshop -out "$out/trip"
```

For a quick partial replay, window 36 checks the one tick when the kiln becomes ready. To watch the recording, start the server in the same shell. Run the web command in a second terminal and open the [private viewer](http://127.0.0.1:5174/?stream=lab&quality=high&dpr=1&inspection=0). Seek to `72627` and play at 1×. The [shot list](docs/superpowers/evidence/2026-12-15-w6/viewer.md) identifies the loom placement and return for the same load.

```sh
"$out/worldlab" verify-workshop -out "$out/trip" -window 36
"$out/worldlab" view -case workshop -results "$out/trip"
```

```sh
mise exec -- pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

### Private World Lab

The [walkthrough](docs/wiki/lab.md) covers the control run, an 8 L pond that dries out and refills, and a probe under a bridge. In the built wiki, switch between both irrigation captures at the same tick.

To repeat the [crop walk](docs/superpowers/evidence/2026-12-15-pre-w6/walk.md) from the repository root, run the headless trial. It checks each harvest against the plant’s stock and repeats the end of the walk from a save made during the first gather. Look for `resume=true checkpoint=610` and `verified end=2100 cursor=43`.

```sh
mise exec -- go run ./cmd/worldlab geology -case crops -seed 20261207
```

In separate terminals, start the lab and its local viewer from the repository root.

```sh
mise exec -- go run ./cmd/worldlab view -case irrigation -arm treatment
mise exec -- pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open the [3D lab](http://127.0.0.1:5174/?stream=lab&quality=balanced), go to tick 72,000 and select the carrot bed at block (19, 3, 7). To inspect natural weather instead, restart the lab with `-case island` and reconnect. The viewer reads `/v1/lab/start` and uses the private `/v1/lab/fields` socket. Recorded vegetation runs add `/v1/lab/vegetation` for charts. See the [headless weather and hydrology commands](docs/superpowers/plans/2026-12-12-world-3-1-foundation.md#release-commands).

To reproduce one climate from the [ground comparison](docs/reviews/2026-12-14-ground-comparison.md#reproduce), allow about 5 GB in a fresh directory. Check for a zero exit and six `repeat=exact` lines. Each `forest` value reports the separate ecological result.

```sh
out=$(mktemp -d)
mise exec -- go run ./cmd/worldlab geology -case ecology -seed 20261219 -out "$out/20261219"
```

To inspect a recorded lineage, stop the previous lab server and leave the viewer open. Run these commands from the root, then choose **Tools → Reconnect**. Use tick 5,640,000 on (18, 4, 10) for the first fruit and tick 6,954,000 on (20, 4, 8) for its offspring.

```sh
mkdir -p .data
out="$(mktemp -d .data/w4.XXXXXXXX)"
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" vegetation -case lineage -seed 20261208 -out "$out/check-lineage"
"$out/worldlab" verify-vegetation -out "$out/check-lineage"
"$out/worldlab" view -case lineage -arm seeded -seed 20261208 -results "$out/check-lineage/seeded"
```

For the current vegetation checks, run each case and use `verify-vegetation` as above. The [matched trials](docs/reviews/2026-12-13-nutrients.md) used liquid law 4. See the [current drainage checks](docs/reviews/2026-12-13-transport.md#reproduction) for commands and results.

For a quick regression check against a recorded `forest-island` run, use `mise exec -- bash scripts/replay-forest-day.sh RESULTS_DIR 2`. Pass the directory originally given to `-out` and a one-based day. The script restores the previous morning, replays 432,000 ticks and compares all 144 samples and the closing checkpoint. It requires matching inputs and save format. [Timings and a two-day example](docs/reviews/2026-12-15-lab-speed.md) cover the development check. A full study still needs the independent verifier.

**Historical W4 only.** To reproduce Freeze 2, use checkout `1aa7485` and the [release commands](docs/superpowers/plans/2026-12-12-world-4-vegetation.md#validation-after-freeze) in a new directory. Run `bash scripts/verify-vegetation.sh --freeze "$out"` before the first trial. The checker binds Freeze 2 to seed 20261208 for the controls and both repeated forests, and 20261220 for the held-out forests. After the runs, use `bash scripts/verify-vegetation.sh "$out"` to check every arm and compare the repeat histories. To keep independent daily tables, use `bash scripts/verify-vegetation.sh --csv-dir "$out-daily" "$out"` with a new output directory. The checker reports all failed comparisons and exits nonzero if any failed. Invalid opening or replay evidence stops verification before comparisons begin.

### Tests and checks

```sh
make test      # check-gen, fmt-check, vet, Go tests, TS typecheck, TS tests
make smoke     # runtime + mind end to end, no OpenAI calls
make db-test   # store, runtime parity and restart tests with SYMBIOS_TEST_DATABASE_URL
make ci        # make test plus make smoke
```

Without `SYMBIOS_TEST_DATABASE_URL`, the Postgres tests are skipped, not passed. No live OpenAI calls happen in tests, CI, or the smoke test.

Smoke runs dig-and-build and breach on the installed opening, kills and restarts the breach runtime, then compares two post-soil reads with the journal. A third disposable file store uses one private age change so a carrot reaches its maximum age on the first vegetation step. A late observer verifies the resulting public edit. This smoke-only opening never enters a World Lab trial.

## Project layout

| Path | What lives there |
| --- | --- |
| `cmd/runtime` | Go runtime entry point |
| `internal/world` | Pure simulation: state, steps, actions, navigation, observation, checkpoints |
| `internal/blocks` | Voxel codec, volume, liquid and block rules |
| `internal/runtime` | Simulation loop, replay, scripts and Mind client |
| `internal/api` | HTTP and WebSocket transport, validation, streaming |
| `internal/store` | PostgreSQL persistence, migrations and the development file store |
| `internal/budget` | LLM spend ledger, grants, settlement |
| `apps/mind` | TypeScript cognition worker: OpenAI provider and rule-based fallback |
| `apps/web` | Observer client: protocol client and Three.js voxel renderer |
| `contracts/v1` | Versioned JSON Schemas, the single source of truth (protocol 9.1.0) |
| `generated`, `packages/contracts` | Generated Go and TypeScript bindings, never hand-written |
| `worlds/island`, `worlds/fieldlab`, `worlds/seasonlab` | Island, field experiment and four-season lab inputs |
| `cmd/worldlab` | Private viewer, weather diagnostics, hydrology, vegetation and workshop trials |
| `docs` | Architecture, ADRs, plans, repository reviews and the illustrated wiki |
| `tools/contractgen` | Contract code generator (`make gen`, `make check-gen`) |

## Roadmap: world first, then the mind

The [world-first roadmap](docs/superpowers/plans/2026-12-10-world-first.md) separates shipped work from upcoming experiments.

| Phase | Status | Outcome |
| --- | --- | --- |
| W0 · Water | Complete | Flow, spills, falls, merging and splitting |
| W1 · Persistence | Complete | One scheduled kernel, durable events and replay on restart |
| W2 · Weather | Complete | A celestial clock, seasons and regional rain |
| W2.1 · Four seasons | Lab gate passed; Jérôme's viewer approval and the final review pending | Snow, frozen ground, ice, winter dormancy and bare trees in World Lab. The installed island is unchanged until its redesign. |
| W3 · Hydrology | Complete | Soil, groundwater, runoff and plant response |
| W3.1 · Foundation | Complete | Required climate and soil, one rain budget and strict recovery |
| W4.1 · Vegetation | Nutrient model revised, basin gate open | Seed supply, growth, competition, harvests and forest succession |
| W5 · Geology | Ecological comparison complete | Ground layers, finite veins, prospecting and entity gathering |
| W6 · Crafting | Trip verified | [All fourteen chains](docs/superpowers/evidence/2026-12-15-w6/trip.md) on one island. Release review remains separate. |
| W7 · World Lab | In progress alongside the other phases | Experiments, replay and 3D inspection work. Vegetation charts track recorded samples. General charts and arbitrary forks remain. |

Only when the world gates are green does the creature and mind phase start: multi-level decisions (deterministic routine, cheap deliberation, occasional reflection, and later acquired reasoning and semantic decisions), learning that turns expensive episodes into validated skills, specialization that emerges from history rather than assigned roles, communication by explicit testimony and teaching, and adaptation through belief revision and a persistent goal graph. The full design is in [docs/brainstorming/Symbios Cognitive Architecture and Emergent Intelligence.md](docs/brainstorming/Symbios%20Cognitive%20Architecture%20and%20Emergent%20Intelligence.md).

## Key invariants

These come from [AGENTS.md](AGENTS.md) and [docs/architecture.md](docs/architecture.md). They are load-bearing, not style preferences.

- A tick is a transaction. Weather and fields can change without a block edit.
- Every change is validated, deterministic, and costed. The world package has no dependency on networking, databases, AI, wall clocks, or map-order dependence.
- Go owns simulation state. The mind can propose actions from bounded observations. The web displays snapshots and validated updates.
- Scripts are data, never executed.
- Contracts are generated, never hand-written. If you edit `contracts/v1`, run `make gen` and `make check-gen`.
- Secrets come from the environment only. Never commit `.env`, keys, or real tokens. Never log secrets, prompts, or model output.
- Report honestly: give the exact commands you ran and their real results. Never claim a test passed if you did not run it.

## Working in this repo

Read [AGENTS.md](AGENTS.md), [docs/architecture.md](docs/architecture.md), the ADRs in [docs/adr](docs/adr), and [contracts/README.md](contracts/README.md) before changing anything. The architecture document is the specification. This is a private project; the docs are the spec, and the plans in [docs/superpowers/plans](docs/superpowers/plans) are the record of what is decided, in progress, and done. CI runs on push to `main` and on pull requests via [the CI workflow](.github/workflows/ci.yml). It runs `make test`, `make db-test`, `make smoke` and the web package’s `assets:check`, `fixtures:check` and `build` scripts.
