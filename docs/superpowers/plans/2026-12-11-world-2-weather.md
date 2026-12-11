# W2 · Weather and the first World Lab experiment

> **Draft for Jérôme’s review.** The preflight below used `f6897c5` and the W1 kernel at `62e8d1e`. After review, branch from current `main`, which includes W1 (`4023cf8`) and protocol 4.0.0 (`3436aed`). Use the world-first plan’s task-by-task execution and review process.

**Goal.** Run the island through two years without a creature. Day length and temperature vary through the year, rain adds measurable water to finite bodies, and restarting during a storm reproduces the weather and water that would have followed.

**Architecture.** Go owns the calendar, regional weather and rain. The observer reads the existing Environment projection. A headless CLI takes the same fixed steps as production and samples the result. W7 can later extend this CLI with new experiments.

**Stack and spec.** Repo-pinned Go, generated Go and TS contracts, pnpm. Read [world-first W2 and W7](2026-12-10-world-first.md) (sections W2, W7 and 6.1–6.3), the [W1 checkpoint and replay contract](2026-12-11-world-1-durable-kernel.md), [ADR 0004](../../adr/0004-action-lifecycle-and-determinism.md) and [ADR 0012](../../adr/0012-block-world.md).

## Findings from the current island

- `worlds/island/manifest.json` sets a 100 ms tick, an 86,400,000 ms day and a 06:00 start. At 60 days per year, two years take 103,680,000 ticks. The existing `TimeScale` setting changes wall pacing. A tight loop still has to do the simulation work.
- On the M1 Max, three runs of `BenchmarkIslandLiquidStep/rest` measured 15.51–15.62 μs per **water step**, due every fifth tick. Multiplying by 20,736,000 water steps gives about 5.4 minutes for that operation alone on the current calendar. This is a cost illustration. New weather, storm flows, runtime staging, checkpoints, logging and sampling need their own measurements. The M2 has no timing evidence here.
- `internal/world/liquidinput.go` adds volume. `internal/world/cells.go` restarts a split search when a material write changes a cell belonging to a body. A temporary test over the existing two-basin dam kept rain falling throughout a multi-step search. The split completed at water step 21 (tick 165), with 84 L credited to the ledger. The regression worth pursuing is repeated **occupancy changes** during rainfall. Changing split invalidation for every rain input would address the wrong case.
- `WorldSnapshot`, `Observation`, and the observer delta already carry Environment. The runtime currently supplies daylight 0.5 and an empty variable list. Rain, cloud cover, wind and a season representation need contract work. The renderer already consumes effective daylight.

## Decisions proposed for review

| Question | Proposed default and consequence |
| --- | --- |
| How does a live day take 12 hours? | Set the island’s day length to 43,200,000 simulated ms at 1× wall pacing. Keep the 100 ms step, existing action durations and the normalized 24-hour clock face. A 60-day year then takes 25,920,000 ticks. This changes the island’s authored day length and bundle identity. An alternative is 2× pacing of the current bundle, which also doubles the wall speed of actions and water. |
| How much spatial detail? | Four rectangular island regions, split at the volume’s horizontal midpoints. Give each its own reproducible weather stream. Start with a 60-day year, 25° tilt and 40° north latitude. These are proposed fictional parameters. Choose a simple periodic moon phase and leave tides for later. |
| What does season mean? | Publish a descriptive condition derived from rolling temperature and moisture in each region, alongside continuous measured values. Freeze the thresholds and averaging interval as part of weather law v1. Ecological consumers can use the underlying fields. |
| What about snow, ice and mud? | The roadmap lists them as materials and gives the W2 acceptance gate to rain, light and temperature. Proposed split for approval: W2 ships liquid rain, W3 owns mud and meltwater accounting, and a separate cold-weather task owns ice, snow accumulation and phase changes. If frozen materials are required in W2, add their mass balance, collision, thaw and checkpoint tests before implementation. |
| What happens to a W1 save? | Weather adds authority state and changes the schedule. Default to a new W2 store and retain the W1 store intact. If continuing the same live world is required, add a versioned migration and replay proof before rolling out W2. |

## Global constraints and review focus

Follow repo ownership for implementation. Foundation owns contract changes. W1’s single-executor exception was scoped to W1. Each system uses the fixed-step kernel with declared order, cadence, facets and emitted events. Keep RNG, fractional rain, seasonal averages, and any fairness cursor in the state hash, clone and checkpoint. Keep wall clock, filesystem, and host randomness out of the world. Human sensor input stays outside this phase. All lab runs use an isolated bundle and store.

Review five boundaries: midnight and the year seam (Task 2), stage/restore isolation of RNG (Task 3), low rain rates and region edges (Task 4), split progress and body starvation (Task 5), and a restart during a partly accumulated rain pulse (Task 7).

## Implementation tasks

### Implementation handoff, December 11

W2 started from `main` at `4b85b36`. The island uses the proposed four regions, 12-hour day, 60-day year, 25° axial tilt and 40° north latitude. W2 covers liquid rain. Experiments use a fresh store. The two-year gate covers 51,840,000 fixed 100 ms ticks.

Foundation owns the additive 4.1.0 wire contract. The world engine owns the calendar, regional weather streams and rain remainders. It projects the environment at a position and saves its state in the world checkpoint. The runtime uses the spawn region for world snapshots and the creature’s own region for its observations and commits the checkpoint through the existing W1 store interface. World Lab samples the same schedule and projections from its isolated island.

Each task starts with its named tests, runs them to establish the missing behavior, and ends with a focused commit once they pass. Keep the calendar fixtures small in unit tests. Use the island calendar for the multi-year gate.

### 1. Define calendar, climate and projection contracts

- [ ] Foundation adds calendar and climate parameters in `contracts/v1/world-manifest.schema.json` and configures `worlds/island/manifest.json`. Validate region bounds, positive year length and parameter ranges. Bind the configuration into the existing bundle ID.
- [ ] Extend `environment.schema.json` and the referenced units in `sensor-reading.schema.json` for precipitation rate (mm/hour), cloud cover (0–1) and wind speed (m/s). Define a typed seasonal condition separately from numeric sensor values. Reuse existing temperature, humidity, normalized daylight, source, freshness and updated-tick fields. Keep existing schema alternatives valid. Document what region a world-level Environment describes.
- [ ] Use valid and invalid fixtures under `contracts/v1/fixtures`, including a legacy Environment, a complete weather projection and out-of-range configuration. Review exhaustive enum consumers. For additive weather fields on the 4.0.0 baseline, target 4.1.0. Regenerate bindings and fixtures and verify exact-version clients. Run `make gen`, `make check-gen`, and `make test`.

### 2. Compute celestial forcing from the fixed clock

- [ ] Add `internal/world/celestial.go` and `celestial_test.go`. Derive fractional day and year from the same tick, clock offset and manifest rules as `State.TimeOfDay()`. Compute sun elevation from latitude, axial tilt, annual phase and hour angle. Clamp clear-sky daylight to [0,1]. Derive moon phase from a stated period in simulated days. Weather law v1 records the phase origins and period.
- [ ] Test midnight and noon on the equinox, longer summer daylight than winter in the northern fixture, continuous passage through year end, zero tilt and polar latitude. A restored state gives identical samples at the same tick. Quantize the values used by climate before saving or hashing. Run `go test ./internal/world/ -run Celestial`.

### 3. Step regional weather, persist it, and project it

- [ ] In `internal/world/weather.go`, give each region a `world.Rand` derived from the manifest seed and a stable region key. Update weather at fixed simulated intervals with a bounded seeded perturbation and a pull toward a temperature and humidity baseline driven by sunlight and season. Cloud cover attenuates clear-sky light. Humidity and cloud cover drive precipitation. Pin v1 coefficients, thresholds, clamps, units and update interval with fixed-seed vectors; record them alongside the law.
- [ ] Add the weather facet and `WeatherSystem` through W1’s `Scheduled` interface. Update `state.go`, `copies.go`, and `step.go` in `internal/world/` so a staged tick cannot advance the original RNG or mutate its regional arrays. Persist all region state and independent streams. Bump the checkpoint format once for W2 (expected v9), and report incompatible saves before writing.
- [ ] Project one deterministic baseline region for the world snapshot (proposed: the region containing island spawn), and the creature’s actual region for `Observe`. Use the same helper for the same position and tick. Carry simulated/fresh provenance with the tick of the underlying sample. Exercise snapshots, observations and stream deltas in `internal/runtime/`. Run `go test ./internal/world/ ./internal/runtime/ -run 'Weather|Environment|Celestial'` for regional differences, bounds, cloud attenuation, seasonal response, seed isolation and checkpoint continuity.

### 4. Convert precipitation to the existing liquid input

- [ ] Add a scheduled `RainSystem` in `internal/world/rain.go`. Order world systems as weather → rain → liquids → actions, with explicit dependencies, including the liquid reader’s dependency on the rain writer. Compute rain for the water material on its actual water-step ticks. On coincident weather and rain boundaries, apply the rate for the elapsed interval and use the new rate going forward.
- [ ] Integrate each region’s rate using integer arithmetic. Save sub-millimetre remainders through dry intervals and restarts. At 6 mm/hour, 1,200 half-second steps give 1 mm. Rain owns stable regional input IDs. `SetLiquidInputs` replaces the full slice, so preserve any non-weather inputs. The liquid system owns the existing per-body rounding and ledger. Each surface column belongs to exactly one rain region.
- [ ] In `rain_test.go`, cover the 1,199/1,200-step boundary, adjoining regions, cloud clearing halfway through an interval, other input IDs, dry ground, sea and spring. Use a body with known column counts and assert the actual credited litres. Test checkpoint/restore with a partial remainder and exact subsequent flow events. Run `go test ./internal/world/ -run 'Rain|WaterConservationLedger'`.

### 5. Prove split progress and fair water work

- [ ] Add the dam regression to `internal/world/liquidsplit_test.go`: use `damWorld(t, "pool")`, build the dam with a 512-visit limit, then rain 1 mm per water step on inclusive columns (2,2)–(5,5). Expect 4 L per step, a split while it is still raining, and conserved volume. The preflight completed in 21 steps. Treat the exact step as a schedule compatibility check only if the chosen law promises it.
- [ ] Add a second fixture where rain causes real cell writes beside one basin while a disconnected component awaits classification. Check the final connected components against a full flood fill, and compare an uninterrupted run with restoration during the search. A real reconnection must invalidate stale reachability. Change invalidation only if this fixture demonstrates a failure.
- [ ] Address W1’s per-body share of the 256-write budget. In `liquidpass.go` and its queue tests, put two bodies under sustained demand at opposite index extremes. Verify each gets service within a declared bound, unused slots can be used by the other, cell/chunk caps still hold, and checkpoint continuation gives identical edits. Record the bound and tie-break rule with the liquid law version. Rerun the W0 breach fixtures and explain any changed flow sequence before updating expectations. Run `go test ./internal/world/ ./internal/runtime/ ./cmd/runtime/`.

### 6. Build the first W7 runner and measure the real cost

- [ ] Create `cmd/worldlab/main.go` and `main_test.go`. First experiment: `worldlab weather`, with tick limit and sample period. Load the production bundle through `runtime.LoadWorld`, omit creatures from the isolated initial population, and share the production system builder. Use W1’s runtime tick path directly without waiting on the wall clock. Start with an isolated store; never inherit an operator database or store directory.
- [ ] Produce compact CSV samples by region (tick, daylight, temperature, humidity, rain rate, wind, condition) and a JSON run summary (seed, bundle, schedule, ticks, water ledger, final hash, elapsed time). Keep sampling outside the world. Prove that changing the sample period leaves events and final hash identical, and a short lab run agrees with a normal runtime given identical initial entities, commands and clock.
- [ ] Run 100,000 ticks, including a storm, and record actual ticks/s, peak RSS, checkpoint cost and store growth. W1’s 10-tick default would produce 5,184,000 checkpoint writes over two years under the proposed calendar. Choose an explicit lab retention and checkpoint policy from those measurements. If history size or throughput is excessive, add a measured streaming lab path with bounded history and parity tests for stamps, events and final state. Keep a shorter W1 durable-store run for recovery. Skipping fixed ticks or shortening the day changes the experiment.
- [ ] Run `go test ./cmd/worldlab/ ./internal/runtime/`. Leave interactive pause/step, fork comparison, overlays and the other experiments on W7’s backlog.

### 7. Run the weather gate and record the evidence

- [ ] Run two full 60-day years with no creatures and the approved island clock. Record the exact CLI, seed, bundle, schedule, elapsed time, and compact per-region seasonal summaries. Check recurring temperature/daylight differences across both years, daytime cloud attenuation, at least one storm over finite water, and the liquid conservation identity. A constant environment, a rain rate rounded to zero, or a calendar seam discontinuity must fail.
- [ ] Reproduce a storm interval on W1’s file store. Kill and restore during a fractional rain pulse after a checkpoint. Replayed state must hash equally at the resume point. Later compare weather, ledger and water bodies tick for tick and allow W1’s extra restored-start event and shifted sequence numbers. Repeat the short parity case on Postgres when a test database is available.
- [ ] Confirm the observer and a local observation show the correct environment; keep the mind mocked. Run `make ci` and `make db-test` with the test database, record skipped checks and machine details, complete the whole-branch review, and update the world-first ledger. W2 completion requires the actual long run.

## Reproducible dam experiment

This Go test runs in package `world` against the existing dam fixture. Load it as `internal/world/w2_rain_probe_test.go` with a Go test overlay. It checks every step for cell writes, so the result isolates the volume-only case.

```go
package world

import "testing"

func TestW2RainProbe(t *testing.T) {
	s := damWorld(t, "pool")
	water := LiquidSystem{limits: liquidLimits{Visits: 512}}
	damBuild(t, s, water)
	rain := LiquidInput{ID: "rain", Material: "water", MmPerStep: 1,
		Area: ColumnArea{X0: 2, Z0: 2, X1: 5, Z1: 5}}
	if err := s.SetLiquidInputs([]LiquidInput{rain}); err != nil {
		t.Fatal(err)
	}
	for step := 1; step <= 64; step++ {
		out := stepWaterWith(t, s, water)
		for _, event := range out.Events {
			if change := event.Payload.BlocksChangedEvent; change != nil && len(change.Changes) > 0 {
				t.Fatalf("step %d changed %d cells", step, len(change.Changes))
			}
		}
		added := s.LiquidLedger("water").InputIn
		if added != int64(step*4) {
			t.Fatalf("step %d: rain %d L", step, added)
		}
		if _, split := s.liquids.index.slotOf("wb_f000001"); split {
			a := bodyOf(t, s, "wb_pool")
			b := bodyOf(t, s, "wb_f000001")
			if step < 2 || *a.VolumeLiters+*b.VolumeLiters != damTotal+added {
				t.Fatalf("unexpected split at step %d: %v + %v L", step, *a.VolumeLiters, *b.VolumeLiters)
			}
			t.Logf("split at water step %d, tick %d, rain added %d L", step, s.Tick, added)
			return
		}
	}
	t.Fatal("no split under sustained rain")
}
```

## Preflight ledger

- [x] M1 Max benchmark on main at `f6897c5`: `rtk proxy mise exec -- go test ./internal/world/ -run '^$' -bench '^BenchmarkIslandLiquidStep$' -benchtime=1s -count=3`. Passed in 7.836 s. Rest: 15,570 / 15,620 / 15,511 ns. Spill: 23,316 / 22,972 / 22,560 ns.
- [x] Temporary Go test overlay using the Task 5 dam setup: `mise exec -- go test -overlay <temporary-overlay.json> -count=1 -v ./internal/world/ -run '^TestW2RainProbe$'`. Passed; split at tick 165 after 21 water steps, with 84 L added. This exercised volume-only rainfall. The changing-occupancy fixture remains open.
- [ ] Decision review, implementation, multi-year experiment and recovery gates.
