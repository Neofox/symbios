# W2 · Weather and the first World Lab experiment

> **Historical W2 run.** The commands and measurements below describe that release. [W3.1](2026-12-12-world-3-1-foundation.md#release-commands) requires protocol 5.0.0 and empty storage. Use the [current World Lab guide](../../wiki/lab.md) for the supported viewer and reproduction steps.

> **Implementation status, 11 December 2026.** W2 is complete with protocol 4.1.0, checkpoint format 9 and liquid law 2. Both 51,840,000-tick island runs finished with identical results. The [weather gate](#two-year-weather-gate) records the measurements. Local CI, PostgreSQL recovery and the whole-branch review passed.

**Goal.** Run the island through two years without a creature. Day length and temperature vary through the year, rain adds measurable water to finite bodies, and restarting during a storm reproduces the weather and water that would have followed.

**Architecture.** Go owns the calendar, regional weather and rain. The observer reads the existing Environment projection. A headless CLI takes the same fixed steps as production and samples the result. W7 can later extend this CLI with new experiments.

**Stack and spec.** Repo-pinned Go, generated Go and TS contracts, pnpm. Read [world-first W2 and W7](2026-12-10-world-first.md) (sections W2, W7 and 6.1–6.3), the [W1 checkpoint and replay contract](2026-12-11-world-1-durable-kernel.md), [ADR 0004](../../adr/0004-action-lifecycle-and-determinism.md) and [ADR 0012](../../adr/0012-block-world.md).

## Pre-W2 findings

- Before W2, `worlds/island/manifest.json` set a 100 ms tick, an 86,400,000 ms day and a 06:00 start. At 60 days per year, two years took 103,680,000 ticks. The existing `TimeScale` setting changes wall pacing. A tight loop still has to do the simulation work.
- On the M1 Max, three runs of `BenchmarkIslandLiquidStep/rest` measured 15.51–15.62 μs per **water step**, due every fifth tick. Multiplying by 20,736,000 water steps gives about 5.4 minutes for that operation alone on that calendar. The full-run measurements below include weather, storm flows and sampling. M2 throughput is still unmeasured.
- `internal/world/liquidinput.go` adds volume. `internal/world/cells.go` restarts a split search when a material write changes a cell belonging to a body. A temporary test over the existing two-basin dam kept rain falling throughout a multi-step search. The split completed at water step 21 (tick 165), with 84 L credited to the ledger. Task 5 consequently tested repeated occupancy changes during rainfall.
- `WorldSnapshot`, `Observation`, and the observer delta already carry Environment. The pre-W2 runtime supplied daylight 0.5 and an empty variable list. Protocol 4.1.0 added rain, cloud cover, wind and a seasonal condition. The renderer already consumes effective daylight.

## W2 decisions

| Question | Adopted scope |
| --- | --- |
| How long is a day? | At 1× pacing, one day lasts 12 hours. The 100 ms step and 24-hour clock face give 25,920,000 ticks per 60-day year. The island starts at 06:00. |
| How much spatial detail? | Four rectangular regions meet at the block midpoints. Each has its own persisted RNG. The island uses 25° axial tilt and 40° north latitude. The moon repeats every 28 simulated days. Tides are deferred. |
| What is a seasonal condition? | Each region classifies an exponential mean of temperature and humidity as warm or cool and wet or dry. Weather law 1 fixes the coefficients, memory and thresholds. |
| Which materials change? | Liquid rain reaches finite water bodies. W3 owns soil moisture, mud, puddles and runoff. Ice, accumulated snow and their phase changes need a separate cold-weather task. |
| What happens to a W1 save? | Start W2 in a fresh store. Preserve the W1 store with its compatible bundle and runtime. Format 9 rejects format 8, and the schedule and bundle are checked on restart. |

## Global constraints and review focus

Follow repo ownership for implementation. Foundation owns contract changes. W1’s single-executor exception was scoped to W1. Each system uses the fixed-step kernel with declared order, cadence, facets and emitted events. Keep RNG, fractional rain, seasonal averages, and any fairness cursor in the state hash, clone and checkpoint. Keep wall clock, filesystem, and host randomness out of the world. Human sensor input stays outside this phase. All lab runs use an isolated bundle and store.

Review five boundaries: midnight and the year seam (Task 2), stage/restore isolation of RNG (Task 3), low rain rates and region edges (Task 4), split progress and body starvation (Task 5), and a restart during a partly accumulated rain pulse (Task 7).

## Implementation tasks

### Implementation handoff, December 11

W2 started from `main` at `4b85b36`. The island uses four regions, 12-hour day, 60-day year, 25° axial tilt and 40° north latitude. W2 covers liquid rain. Experiments use a fresh store. The two-year gate covers 51,840,000 fixed 100 ms ticks.

Foundation owns the additive 4.1.0 wire contract. The world engine owns the calendar, regional weather streams and rain remainders. It projects the environment at a position and saves its state in the world checkpoint. The runtime uses the spawn region for world snapshots and the creature’s own region for its observations and commits the checkpoint through the existing W1 store interface. World Lab samples the same schedule and projections from its isolated island.

Each task starts with its named tests, runs them to establish the missing behavior, and ends with a focused commit once they pass. Keep the calendar fixtures small in unit tests. Use the island calendar for the multi-year gate.

### 1. Define calendar, climate and projection contracts

- [x] Foundation adds calendar and climate parameters in `contracts/v1/world-manifest.schema.json` and configures `worlds/island/manifest.json`. Validate region bounds, positive year length and parameter ranges. Bind the configuration into the existing bundle ID.
- [x] Extend `environment.schema.json` and the referenced units in `sensor-reading.schema.json` for precipitation rate (mm/hour), cloud cover (0–1) and wind speed (m/s). Define a typed seasonal condition separately from numeric sensor values. Reuse existing temperature, humidity, normalized daylight, source, freshness and updated-tick fields. Keep existing schema alternatives valid. Document what region a world-level Environment describes.
- [x] Use valid and invalid fixtures under `contracts/v1/fixtures`, including a legacy Environment, a complete weather projection and out-of-range configuration. Review exhaustive enum consumers. For additive weather fields on the 4.0.0 baseline, target 4.1.0. Regenerate bindings and fixtures and verify exact-version clients. Run `make gen`, `make check-gen`, and `make test`.

### 2. Compute celestial forcing from the fixed clock

- [x] Add `internal/world/celestial.go` and `celestial_test.go`. Derive fractional day and year from the same tick, clock offset and manifest rules as `State.TimeOfDay()`. Compute sun elevation from latitude, axial tilt, annual phase and hour angle. Clamp clear-sky daylight to [0,1]. Derive moon phase from a stated period in simulated days. Weather law v1 records the phase origins and period.
- [x] Test midnight and noon on the equinox, longer summer daylight than winter in the northern fixture, continuous passage through year end, zero tilt and polar latitude. A restored state gives identical samples at the same tick. Quantize the values used by climate before saving or hashing. Run `go test ./internal/world/ -run Celestial`.

### 3. Step regional weather, persist it, and project it

- [x] In `internal/world/weather.go`, give each region a `world.Rand` derived from the manifest seed and a stable region key. Update weather at fixed simulated intervals with a bounded seeded perturbation and a pull toward a temperature and humidity baseline driven by sunlight and season. Cloud cover attenuates clear-sky light. Humidity and cloud cover drive precipitation. Pin v1 coefficients, thresholds, clamps, units and update interval with fixed-seed vectors; record them alongside the law.
- [x] Add the weather facet and `WeatherSystem` through W1’s `Scheduled` interface. Update `state.go`, `copies.go`, and `step.go` in `internal/world/` so a staged tick cannot advance the original RNG or mutate its regional arrays. Persist all region state and independent streams. Bump the checkpoint format once for W2 (v9), and report incompatible saves before writing.
- [x] Project one deterministic baseline region for the world snapshot (the southeast spawn region), and the creature’s actual region for `Observe`. Use the same helper for the same position and tick. Carry simulated/fresh provenance with the tick of the underlying sample. Exercise snapshots, observations and stream deltas in `internal/runtime/`. Run `go test ./internal/world/ ./internal/runtime/ -run 'Weather|Environment|Celestial'` for regional differences, bounds, cloud attenuation, seasonal response, seed isolation and checkpoint continuity.

### 4. Convert precipitation to the existing liquid input

- [x] Add a scheduled `RainSystem` in `internal/world/rain.go`. Order world systems as weather → rain → liquids → actions, with explicit dependencies, including the liquid reader’s dependency on the rain writer. Compute rain for the water material on its actual water-step ticks. On coincident weather and rain boundaries, apply the rate for the elapsed interval and use the new rate going forward.
- [x] Integrate each region’s rate using integer arithmetic. Save sub-millimetre remainders through dry intervals and restarts. At 6 mm/hour, 1,200 half-second steps give 1 mm. Rain owns stable regional input IDs. `SetLiquidInputs` replaces the full slice, so preserve any non-weather inputs. The liquid system owns the existing per-body rounding and ledger. Each surface column belongs to exactly one rain region.
- [x] In `rain_test.go`, cover the 1,199/1,200-step boundary, adjoining regions, cloud clearing halfway through an interval, other input IDs, dry ground, sea and spring. Use a body with known column counts and assert the actual credited litres. Test checkpoint/restore with a partial remainder and exact subsequent flow events. Run `go test ./internal/world/ -run 'Rain|WaterConservationLedger'`.

### 5. Prove split progress and fair water work

- [x] Add the dam regression to `internal/world/liquidsplit_test.go`: use `damWorld(t, "pool")`, build the dam with a 512-visit limit, then rain 1 mm per water step on inclusive columns (2,2)–(5,5). Expect 4 L per step, a split while it is still raining, and conserved volume. The preflight completed in 21 steps. Treat the exact step as a schedule compatibility check only if the chosen law promises it.
- [x] Add a second fixture where rain causes real cell writes beside one basin while a disconnected component awaits classification. Check the final connected components against a full flood fill, and compare an uninterrupted run with restoration during the search. A real reconnection must invalidate stale reachability. Change invalidation only if this fixture demonstrates a failure.
- [x] Address W1’s per-body share of the 256-write budget. In `liquidpass.go` and its queue tests, put two bodies under sustained demand at opposite index extremes. Verify each gets service within a declared bound, unused slots can be used by the other, cell/chunk caps still hold, and checkpoint continuation gives identical edits. Record the bound and tie-break rule with the liquid law version. Rerun the W0 breach fixtures and explain any changed flow sequence before updating expectations. Run `go test ./internal/world/ ./internal/runtime/ ./cmd/runtime/`.

### 6. Build the first W7 runner and measure the real cost

- [x] Create `cmd/worldlab/main.go` and `main_test.go`. First experiment: `worldlab weather`, with tick limit and sample period. Load the production bundle through `runtime.LoadWorld`, omit creatures from the isolated initial population, and share the production system builder. Use W1’s runtime tick path directly without waiting on the wall clock. Start with an isolated store; never inherit an operator database or store directory.
- [x] Produce compact CSV samples by region (tick, daylight, temperature, humidity, rain rate, wind, condition) and a JSON run summary (seed, bundle, schedule, ticks, water ledger, final hash, elapsed time). Keep sampling outside the world. Prove that changing the sample period leaves events and final hash identical, and a short lab run agrees with a normal runtime given identical initial entities, commands and clock.
- [x] Run 100,000 ticks, including a storm, and record actual ticks/s, peak RSS, checkpoint cost and store growth. W1’s 10-tick default would produce 5,184,000 checkpoint writes over two years under the installed calendar. Choose an explicit lab retention and checkpoint policy from those measurements. If history size or throughput is excessive, add a measured streaming lab path with bounded history and parity tests for stamps, events and final state. Keep a shorter W1 durable-store run for recovery. Skipping fixed ticks or shortening the day changes the experiment.
- [x] Run `go test ./cmd/worldlab/ ./internal/runtime/`. Leave interactive pause/step, fork comparison, overlays and the other experiments on W7’s backlog.

### 7. Run the weather gate and record the evidence

- [x] Run two full 60-day years with no creatures and the approved island clock. Record the exact CLI, seed, bundle, schedule, elapsed time, and compact per-region seasonal summaries. Check recurring temperature/daylight differences across both years, daytime cloud attenuation, at least one storm over finite water, and the liquid conservation identity. A constant environment, a rain rate rounded to zero, or a calendar seam discontinuity must fail.
- [x] Reproduce a storm interval on W1’s file store. Kill and restore during a fractional rain pulse after a checkpoint. Replayed state must hash equally at the resume point. Later compare weather, ledger and water bodies tick for tick and allow W1’s extra restored-start event and shifted sequence numbers. Repeat the short parity case on Postgres when a test database is available.
- [x] Confirm the observer and local observation, keep the mind mocked, run `make ci` and `make db-test` with the test database, record skipped checks and machine details, and update the world-first ledger.
- [x] Complete the whole-branch review. The reviewer approved the simulation and recovery implementation. The final review at `0ebdd53` confirmed three corrections. The compatibility guide names checkpoint format 9, the verifier accepts signed net spring flow, and the island decoder runs its existing 150 ms check in isolation before the remaining Go tests.

## Two-year weather gate

The isolated island ran its complete production schedule twice on an Apple M1 Max (macOS 27.0.1, arm64, Go 1.27.4). Each run kept the five installed non-creature entities, used seed `20261207` and loaded bundle `1b226f084a77c2e76d0c5e8cc3b9ee2e6fa724f14dc61860a06a815a09d3ba79`. In execution order, the phase-zero schedule was weather v1 every 3,000 ticks, rain v1 every 5, liquids v2 every 5 and actions v1 every tick.

Run from the repository root. The measured output directory was `.data/worldlab/w2-weather-20261211/verified`. **Historical.** W3.1 deleted `scripts/verify-weather.py` in `826640c`. To run the last line, check out `ac8a7dd`, the last commit that has it. Use a new directory to repeat the experiment because the CLI creates its output files exclusively.

```sh
run_dir=.data/worldlab/w2-weather-20261211/verified
mkdir -p "$run_dir"
mise exec -- go build -o "$run_dir/worldlab" ./cmd/worldlab
/usr/bin/caffeinate -i /usr/bin/time -l "$run_dir/worldlab" weather -ticks 51840000 -sample-every 3000 -progress-every 100000 \
  -csv "$run_dir/weather.csv" -summary "$run_dir/summary.json"
python3 scripts/verify-weather.py "$run_dir/weather.csv" "$run_dir/summary.json"
```

The final run used the clean binary at `285a1b8`. It took **254.061 s** inside the experiment (204,046 ticks/s), 254.57 s including startup and 99,172,352 bytes peak RSS. The first run took 288.153 s. Each produced **69,124 regional observations** and 3,113 stamped events. The two 9,437,557-byte CSVs matched byte for byte (SHA-256 `211273153828d94054d3bc072c45729e0753e1e6f93574861a3692e95a9c2443`). Both final state hashes were `17a4ff9910736ff9ee2aa3ad1186e4514ddb8c6c9d705e667364ee329950619a`.

Summer and winter means cover the quarter-year windows centred on the northern solstices. The cloud counts use daytime samples with clear light and cloud cover both above 0.1 and effective light below clear light.

| Region | Summer / winter °C, year 1 | Summer / winter °C, year 2 | Peak rain mm/h, years 1 / 2 | Cloud-attenuated samples, years 1 / 2 |
| --- | ---: | ---: | ---: | ---: |
| Northwest | 24.51 / 4.92 | 24.47 / 5.15 | 44 / 43 | 3,833 / 3,787 |
| Northeast | 24.50 / 5.13 | 24.37 / 5.13 | 42 / 41 | 3,798 / 3,797 |
| Southwest | 24.41 / 4.97 | 24.42 / 5.05 | 44 / 44 | 3,817 / 3,836 |
| Southeast | 24.48 / 5.19 | 24.40 / 5.02 | 44 / 44 | 3,815 / 3,816 |

In both years each region was sunlit for 61.3% of summer samples and 38.7% of winter samples. All four rolling conditions occurred in each region each year. The verifier checks day and year phase against elapsed milliseconds, quantized clear light against solar declination and hour angle, and effective light against measured cloud cover, including both calendar seams. It checks positive rain credits during measured precipitation in both years. The independently summed final finite water agrees with the cumulative ledger exactly.

| Initial finite L | Spring out L | Sea out L | Rain in L | Sea in L | Final finite L |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 814,875 | +2,073,600,000 | +0 | +11,432,837 | −2,083,832,462 | **2,015,250** |

### Why World Lab streams

At 100,000 ticks, a normal file runtime checkpointing every ten ticks and the streaming runner both produced seven events and state hash `458bf7c0b3d054e4b2a4fb96d391df978a5d981311d3765414b1608dadd52658`. Both credited 108 L of rain. The durable store wrote 10,000 periodic checkpoints totalling 67,701,541 bytes. These counts and write latencies exclude the separate startup checkpoint. The retained directory size includes it. At that cadence two years would write 5,184,000 periodic checkpoints. The lab retains the current state and event cursor, streams selected CSV samples and publishes the summary after conservation succeeds. Shorter runs exercise the recoverable stores.

| 100,000 ticks, M1 Max | W1 file store | Streaming lab |
| --- | ---: | ---: |
| Elapsed seconds | 213.861 | 0.324 |
| Ticks/s | 468 | 308,303 |
| Peak process RSS, bytes | 88,752,128 | 88,735,744 |
| Checkpoint-bearing store commit median / p99, ms | 19.860 / 37.807 | — |
| Retained store bytes | 1,409,600 | 0 |

### Storm recovery and projection

A production runtime using a private file store received SIGKILL after tick 45,117. On reopening it replayed one logged pond pulse from checkpoint 45,000 and resumed in a new epoch at 45,115. The two later event-free ticks had not reached storage. At checkpoint the southeast remainder was 3,300,000/3,600,000 mm. The next whole millimetre reached 72 pond columns and credited 18 L.

`TestStormRestartParity` exercises this crash on a temporary file store and on a fresh PostgreSQL schema with `SYMBIOS_TEST_DATABASE_URL` set. The file and PostgreSQL cases passed. The file run recorded the independent uninterrupted hash at resume (`2dc86d0174970c316acf01efce2309a04e4d87a403283092c32d2cffaca1dcfc`). It compared all four environments, the ledger, the complete water bodies and their block fingerprint on each subsequent tick through 48,000. Two later flow events matched after allowing the one extra restored-start sequence. `TestWeatherSnapshotObservationAndDelta` validated a southeast observer snapshot and delta and a northeast creature's own six readings on the installed climate. The ordinary HTTP runtime also returned a fresh simulated southeast environment. Mind and sensor input were absent from the experiments.

```sh
mise exec -- go test -count=1 -v ./internal/runtime/ ./cmd/worldlab/ \
  -run 'StormRestartParity|WeatherSnapshotObservationAndDelta|WeatherSamplingAndDurableStormParity'
```

### Local release checks

`make ci` passed on the M1 Max, including generated drift, vet, Go tests, typechecks, 451 contract tests, 46 mocked mind tests, 464 web tests and the runtime restart smoke. The smoke observed 133 gapless events across the breach restart and matching block fingerprints from two observers. Its ordinary Go invocation had no test database URL and skipped PostgreSQL cases. A separate `make db-test` ran with `SYMBIOS_TEST_DATABASE_URL` pointing at a fresh socket-only PostgreSQL 18.7 cluster with `wal_sync_method=fsync_writethrough`. Store, filelog, runtime and command packages passed in 3.196, 2.421, 28.383 and 47.683 s respectively, including the PostgreSQL storm and breach recoveries.

## Reproducible dam experiment

Task 5's production regressions cover the earlier volume-only preflight and the changing-occupancy case. Under the 512-visit cap, the dam split at tick 165 after 21 water steps and 84 L of rain. With real cell writes and the two-visit fixture, the still-disconnected component split on step 13. Opening the dam reconnected the components on step 6. Both branches compared the components to a flood fill and checked continuation after a mid-search restore.

The per-material queue gives each of N competing bodies a first write within N eligible water steps, retaining oldest denied work across checkpoints. Under the 256-write cap, two continuously writable bodies received 128 writes each. The earlier upstream pours changed the formed ID at the W0 breach's final dug cell and its fall targets. The final geometry, levels, volumes and directed falls stayed equal after accounting for that ID.

```sh
mise exec -- go test -count=1 -v ./internal/world/ -run 'TestDamSplitsUnderVolumeOnlyRain|TestRainSpreadsDuringSplit'
```

## Preflight ledger

- [x] M1 Max benchmark on main at `f6897c5`: `rtk proxy mise exec -- go test ./internal/world/ -run '^$' -bench '^BenchmarkIslandLiquidStep$' -benchtime=1s -count=3`. Passed in 7.836 s. Rest: 15,570 / 15,620 / 15,511 ns. Spill: 23,316 / 22,972 / 22,560 ns.
- [x] Temporary Go test overlay using the Task 5 dam setup: `mise exec -- go test -overlay <temporary-overlay.json> -count=1 -v ./internal/world/ -run '^TestW2RainProbe$'`. Passed; split at tick 165 after 21 water steps, with 84 L added. This exercised volume-only rainfall. Task 5 subsequently covered changing occupancy.
- [x] The implementation used the decisions above. Tasks 1–6 and the two-year experiment are recorded in this plan. See Task 7 for the release gates.
