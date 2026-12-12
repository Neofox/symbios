# W3 Soil, Fields and Hydrology Implementation Plan

> **Historical W3 run.** The commands and measurements below describe that release. [W3.1](2026-12-12-world-3-1-foundation.md#release-commands) requires protocol 5.0.0 and empty storage. Use the [current World Lab guide](../../wiki/lab.md) for the supported viewer and reproduction steps.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the ground remember water, heat and nutrients, and prove that terrain, soil and water change what plants and a scripted creature can do.

**Architecture:** Go advances sparse root zones and one shallow groundwater reserve per patch alongside the existing block liquid system. A single liquid writer settles exchanges. The isolated lab runs the production kernel and projects selected readings to the 3D viewer.

**Tech Stack:** Go 1.27.4, generated JSON Schema bindings, TypeScript, Three.js, Vitest, Node 26.14.0, pnpm 12.27.0, existing file and PostgreSQL logs.

**Spec:** [Approved W3 design at 7c44e98](../specs/2026-12-11-world-3-hydrology-design.md) · [World-first roadmap](2026-12-10-world-first.md#w3--soil-fields-and-hydrology-coupling) · [W2 evidence](2026-12-11-world-2-weather.md#two-year-weather-gate)

## Global Constraints

- **Execution baseline · 11 December 2026.** The approved plan began with Task 1. Start from the dedicated `codex/w3-hydrology` checkout, based on `7960e1e` including the lab viewer. Preserve unrelated edits.
- Follow the approved roadmap. Use a fresh implementer per numbered task in order, respect AGENTS.md ownership, and use separate sequential owner handoffs where paths cross. No Fable agents. Independently review tasks marked ★ before continuing and the entire branch at the end.
- Read AGENTS.md, architecture, ADRs, contracts guide and the design first. This plan proposes the world/runtime interface agreement. Record owner agreement before coding those interfaces. Foundation owns schemas, generator, fixtures and ADRs. The 3D lead signs off on spatial values.
- From protocol 4.1.0, checkpoint 9 and liquid law 2, target additive 4.2.0, format 10 and liquid law 3. Preserve the compatible W2 runtime, bundle and stores. Use fresh W3 storage. Reject incompatible saves and review any breaking wire change separately.
- Go alone decides outcomes. Fixed ticks, integer arithmetic with checked intermediates, ascending entity IDs, stable coordinate order, no map-order effects, host inputs or new random draws. Keep weather law 1 and its streams. Add repeat-seed, staged isolation and restore checks to each new law.
- One water cell is 0.5 m on each side. Start with 2 m × 2 m patches, 16³ chunks, 5-tick water and 3,000-tick soil intervals on the 100 ms reference clock. Derive intervals from the bundle. Use elapsed simulated milliseconds, independent of playback speed.
- Keep the 256-body, 5,120-exported-chunk, 64-split-seed and shared per-tick 256-write, 192-chunk and 8,192-split-visit limits. Preserve every pending volume. At most one flow event per tick. No field-only block revisions.
- The island is a regression case. Never branch on a landmark, seed, body ID, current climate quadrant, shoreline or date in a law. Support valid different starting extents and origins. Expanding an active save and raising wire limits need separate versioned work.
- Validate generated contracts in both directions. Keep exact fields private to isolated lab runs. No changes to `apps/mind`, live AI, production time controls or privileged live edits. Leave species lifecycles to W4, geology to W5, planting and watering actions to W6, general lab tooling to W7.
- Commands below run from the worktree root inside the pinned mise environment. Use the host RTK prefix. Run `mise install` and `pnpm install --frozen-lockfile` if needed. Commit only named task files with the indicated subject. Record actual commands, results and skipped checks in the ledger.

## Review Focus

1. Digging a bridge while rain is waiting must preserve its catch and the independently flowing bed below. Test in Task 4.
2. A last litre split between evaporation and infiltration cannot be withdrawn twice, even across a rejected commit or a merge. Test in Tasks 5 and 8.
3. If slots stay full while another basin dries, only the residual waiting water can become a body. A route that is falsely passable must fail the run. Test in Task 8.
4. A soil block drying between dig admission and completion changes the output stack. Recheck capacity before mutating anything. Test in Task 10.
5. Reconnecting at the same tick on a different bundle must never reuse ground colours, plants or probe readings. Test in Tasks 15 and 16.

---

## File and ownership map

Paths in task entries are relative to the roots here. Braces mean each listed file. New tests live alongside their owners. Generated outputs always come from `make gen`.

| Root and owner | Responsibilities |
| --- | --- |
| Repository root · Foundation and spec owner | Contact ruling, version, configuration, private lab and perception schemas, shared fixtures, Go and TS generation |
| `internal/world/` · world engine | `fields.go` and `fieldstate.go` own sampling and persistence. `fieldterrain.go` owns the terrain index. `waterbudget.go`, `soil.go`, `groundwater.go`, `runoff.go`, `liquidfields.go` and `roots.go` own the laws. `soiledit.go` and `sight.go` own interactions. |
| `worlds/` · world engine, `assets/` and `apps/web/src/scene/` · 3D lead | Material data, playable terrain, assets, lab transport, scene and HUD |
| `internal/runtime/` · runtime, `cmd/worldlab/` · lab | Production scheduling, replay, isolated experiment inputs, measurements, loopback endpoint |
| `docs/superpowers/plans/` · integrator | This plan, calibration record, verification ledger and roadmap status |

### Shared decisions for review

**State and units.** Use `Cell` for the supporting solid. A patch key is the signed world-grid chunk pair plus local 4 × 4 patch offset. Use floor division including negative coordinates. A zone key adds its smallest supporting cell in (z,x,y) order. Split at disconnected beds, material and weather boundaries. Keep distinct heights for decks and beds. One reserve spans a patch. Physical edges are closed except explicit boundaries. Preserve pending work for temporarily unavailable neighbours.

**Ledger.** Store mL in signed 64-bit counters, use nonnegative balances and carry rate fractions at their owner. Count each credited quantity exactly once. Water waiting at its source stays there until accepted. Recompute totals independently from state at every experimental checkpoint and after each transfer in small tests.

```text
stored = 1000 × finite litres + films + soil + groundwater + transit + credited fractions
Δstored = admitted rain + other inputs + net spring release + sea out
          − liquid to sea − groundwater to sea − open evaporation − soil evaporation − uptake
Δfinite litres = InputIn + SpringOut + SeaOut − SeaIn + FieldIn − FieldOut
Δavailable nutrients = compost dose − root withdrawals − excavation losses
```

Count natural rain through fields in W3, including the whole litres transferred into an existing pool. Preserve `InputIn` for ordinary external liquid inputs and legacy bundles. A positive `SeaIn` means water entering the sea. A configured spring can absorb water. A finite seep is an internal transfer.

**Calibration.** Put coefficients, integer scales, input cases and fixed observation windows in `docs/superpowers/plans/2026-12-11-world-3-calibration.md` as the owning tasks land. Pin the initial comparisons before the final runs. Change a coefficient only with the small fixtures, a stated reason, recorded before/after and a full rerun of affected gates. These engineering choices are proposals.

### How to read the gates

| Approved outcome | Build | Demonstrate |
| --- | --- | --- |
| Persistent moisture, heat, nutrients, light and depth | 2–5, 9 | Thermal memory, nutrient history, cover and depth |
| Water cycle, contact ruling and conservation | 1, 3–8 | Rain pulse, flooding, lingering moisture, wetland and pond |
| Five resources and three local choices | 9–11, 13 | Material paths, irrigation, planting site and building access |
| Independent layouts and growing extents | 2–3, 6–8, 13, 17 | Translation, seam, coast, larger extent and load measurements |
| Observable world and durable state | 12–17 | End-to-end 3D comparison, two seasonal runs, replay, isolation and throughput |

Task 18 records all fifteen experiments from the design. A short fixture proves a particular cause. The seasonal comparisons must explain their own outcomes.

## Implementation tasks

Each red step names the test and its decisive assertion. Code fragments use test-local measurements. Write the setup in the named test file with existing builders. If a new symbol is missing, introduce its minimal signature and rerun until the assertion fails for the expected reason. Every green run must show the named tests actually ran.

### Task 1 · Settle wetness and define the additive boundary

**Foundation with the spec and manifest owners · repository root**

Modify `docs/superpowers/specs/2026-12-08-block-world-design.md` §6, `docs/adr/0012-block-world.md`, `contracts/README.md`, `contracts/v1/{VERSION,world-manifest.schema.json,observation.schema.json,openapi/mind.openapi.json,openapi/observer.openapi.json}`, `worlds/island/manifest.json`, `contracts/v1/fixtures/{valid,invalid,streams}/` and `tests/contracts/fixtures_test.go`. Create `contracts/v1/{lab-start,lab-request,lab-frame,lab-report}.schema.json` and `tests/contracts/w3_test.go`. Regenerate `generated/go/contracts/` and `packages/contracts/src/generated/`.

**Interfaces** Consume `BlockWorld`, `WorldManifest`, `WorldSnapshot`, `BlockPos`, `Tick` and `Observation`. Produce generated `SoilRules`, `SoilProfile`, `LabStart`, `LabRequest`, `LabFrame`, `LabReport`, `LabCommand`, `LabRainInterval` and optional observable ground and plant condition bands.

- [x] Write `TestW3Boundary` and shared valid and invalid fixtures per new root. Assert `contracts.CurrentProtocolVersion == "4.2.0"`, legacy manifest and observation shapes still decode at the new protocol, and `contracts.Validate("Observation", privateProbe) != nil` for an otherwise valid observation with an illicit groundwater field. Reject negative stored volumes, out-of-range permille, unknown fields and oversized tiles.
- [x] Run `go test -count=1 ./tests/contracts/ -run W3Boundary`. Expect 4.1.0 or missing lab roots.
- [x] Record the design’s wetness amendment in both governing documents first. Preserve six-face validation, wet-only flips, encoding, fingerprints and immediate clearing. Specify the separate soil field and the sub-litre balance after the last whole litre drains.
- [x] Add optional `soil` with `profiles` keyed by material slug via a bounded array of entries. Include capacity (mm), infiltration and drainage (mm/h), initial fill (‰), nutrients, mud eligibility and compost dose, plus patch groundwater capacity and initial fill. Add optional `groundCondition` on `ObservedBlock` and `plantCondition` on `ObservedEntity`. Keep the legacy contracts closed.
- [x] Define lab-only roots. `LabStart` carries protocol, bundle ID, experiment identity, default support cell, manifest, asset manifest and initial block world. `LabRequest` has absolute target tick and optional support cell. `LabFrame` uses a constant `type` of `lab_fields` and binds bundle, epoch, tick, event cursor, actual regional weather and probe status to a sample, at most 256 visible surface readings and 64 plants. Each reading uses a supporting cell and integer field values. `LabReport` carries the run identity, bounded input schedule, sample definitions, counters, checkpoint references, hash and verdict from Task 14. Use generated `LabCommand` with `submitTick` and an `ActionCommand`, and `LabRainInterval` with start, end, region and mm/h. Keep raw checkpoints and time series in separate files.
- [x] Set 4.2.0 consistently in version-bearing fixtures, streams, OpenAPI metadata and the installed manifest. Keep the without-climate fixture. Run `make gen` and check generated optional types and every exact-version reader before enabling writers.
- [x] Run `make check-gen && go test -count=1 ./tests/contracts/ && pnpm --filter @symbios/contracts test && pnpm -r run typecheck`. Expect all named checks to pass.
- [x] Commit `Define W3 soil, observation and private lab contracts`.

### Task 2 · Save sparse fields and sample the opening ground ★

**World engine · internal/world/**

Create `fields.go`, `fieldstate.go`, `fields_test.go`. Modify `bundle.go`, `state.go`, `copies.go`, `step.go`, `kernel.go`, `kernel_test.go` and `checkpoint_v8_test.go`. The runtime owner updates `cmd/runtime/main_test.go` from the repository root.

**Interfaces** Consume `contracts.SoilRules` in `NewBundle`. Produce `(*State).FieldAt(bed Cell) (FieldSample, bool)`, `(*State).initFields()`, `(*State).savedFields() *fieldRecord` and `(*State).restoreFields(*fieldRecord) error`. Return false if no supporting surface exists. Keep an impermeable surface queryable. `FieldSample` has `HasSoil bool` and `int64` values `WaterML`, `CapacityML`, `GroundML`, `TempDeciC`, `Nutrients`, `LightPermille`, `DepthMM`, `FilmML`.

- [x] Write `TestW3FieldState` with `liquidTestInputs` and `liquidTestState`. For sixteen 0.25 m² columns, 100 mm capacity and half fill assert `p.CapacityML == 400000 && p.WaterML == 200000`. Check signed origins, no soil, invalid profiles, palette permutation, repeat hashes and clone isolation.
- [x] Run `go test -count=1 ./internal/world/ -run W3FieldState`. Expect missing field state.
- [x] Compile unique profiles once by slug. Require climate and water when soil is configured. Validate safe products and bounds before allocation. Omitted soil disables W3. Start from connected support groups, sum covered area once and give groundwater a single opening balance per patch.
- [x] Register `FacetFields` in `step.go` and `knownFacets`. Store sorted copy-on-write patch pages, bed balances and active keys with sparse exceptions. Include records in `Hash`, clone and checkpoint 10. Keep rebuildable caches separate. Extend the record in each later task for new state.
- [x] Update checkpoint expectations to 10 in both packages. Keep the format 8 rejection and add format 9 row and payload rejections before writing. Reject duplicate keys, invalid support, negative or excessive storage, unsorted work and invalid remainders. Round-trip active and sleeping patches and compare future hashes. Ensure a read changes neither hash nor wet bits.
- [x] Run `go test -count=1 ./internal/world/ -run "W3FieldState|Checkpoint|Kernel|Clone" && go test -count=1 ./cmd/runtime/ -run Startup`. Expect all named checks to pass.
- [x] Commit `Persist sparse field state in checkpoint 10`.

### Task 3 · Index real terrain, light and water depth ★

**World engine · internal/world/**

Create `fieldterrain.go`, `fieldterrain_test.go`. Modify `fields.go`, `cells.go`, `edit.go` and `liquidcommit.go`.

**Interfaces** Consume `(*State).FieldAt` and `(*cellBatch).finish()`. Produce `(*State).rebuildBeds(changed []Cell)`, `(*State).rainSurface(x, z int) (Cell, bool)` and `(*State).downhill(bed Cell) []Cell`. Use the exposed water cell when it is the rain receiver.

- [x] Write `TestW3Surfaces`. Over a stream add a physical deck at noon. Assert `below.LightPermille == 0 && below.WaterML == before.WaterML && below.DepthMM > 0 && deck.DepthMM == 0`. Remove it and compare to a full index rebuild. Put water against a test material with contact but no storage. Require `wetBefore && !wetAfter && !sample.HasSoil` when its final wetting neighbour drains. Repeat with a nonblocking structure entity.
- [x] Run `go test -count=1 ./internal/world/ -run W3Surfaces`. Expect a single surface or stale samples.
- [x] Cache highest interceptors, all supported receiving elevations, face-connected paths, climate partitions and bed areas. Sample effective regional daylight once, screen it under physical cover and compute depth from the committed body level at the specific bed. Never interpolate between surfaces. The final terrain index stores supporting elevations and one-face links. The existing liquid index provides current levels when a probe reads depth.
- [x] Invalidate changed columns, neighbours and dependent routes after actual cell writes. Refresh liquid depths for level-only commits. Repartition affected zones by overlap, using stable remainder order. Move excess water to the local surface, preserve underlying beds beneath a roof and retain the site balance until a new receiver is resolved.
- [x] Compare a single-column trench, ridge, bridge, stacked supports, a region seam and a translated chunk seam against a slow reference. Clear caches, restore, and sample every surface again. Check Go and TS against the same contact fixture, including an immediate final wet-bit flip. Verify block fingerprints are unchanged by a field-only update.
- [x] Repeat the focused command and run `go test -count=1 ./internal/blocks/ && pnpm --filter @symbios/contracts test`. Expect all named checks to pass.
- [x] Commit `Track distinct receiving surfaces across terrain edits`.

### Task 4 · Admit each rain pulse once ★

**World engine · internal/world/**

Create `waterbudget.go`, `fieldrain.go`, `fieldrain_test.go`. Modify `rain.go`, `fields.go`, `fieldstate.go`, `fieldterrain.go`, `liquidstate.go`, `rain_test.go` and `kernel_test.go`.

**Interfaces** Consume `RainSystem.Step`, `rainSurface` and `weatherRegionAt`. Produce `(*State).admitRain(region contracts.WeatherRegion, mm int64)`, `(*State).WaterBudget() WaterBudget` and `(*State).CheckFieldBalances() error`. `WaterBudget` exposes the cumulative mL terms above, separate internal transfers and opening totals.

- [x] Write `TestW3RainPartition`. For 1 mm on four columns of land, pool, bridge over water and sea assert `admittedML == 750 && excludedML == 250 && underDeckML == 0`. Repeat with a fixed spring and a non-weather input. Dig the bridge before exchange and require exactly 250 mL relocated.
- [x] Run `go test -count=1 ./internal/world/ -run W3RainPartition`. Expect rain misses land or counts two surfaces.
- [x] Keep W2 elapsed-rate integration and regional remainder. Set rain version 2 and update the schedule assertion. Declare reads of blocks and liquids, plus fields in both reads and writes. Preserve existing weather and liquid-input dependencies. For enabled fields replace only the weather inputs with partitioned credits at the water cadence. Keep user inputs and the old non-soil path. Resolve pending rain on the pre-edit surface before invalidation.
- [x] Use regional cumulative pulses and exposure buckets with per-owner applied offsets. Keep unflushed rain in stored totals. Give open pools an exact mL credit pending liquid settlement, land its surface balance, and report excluded boundary rain. Verify 1,199 vs 1,200 half-second steps at 6 mm/h and the coincident weather boundary.
- [x] Add `FieldIn` and `FieldOut` in whole litres to the liquid ledger. Validate both identities independently. Save offsets, fractional credits, balances, counters and queue order. Test mid-pulse restart and a long dry gap.
- [x] Run `go test -count=1 ./internal/world/ -run "W3RainPartition|Rain|WaterConservationLedger|KernelSchedule"`. Expect all named checks to pass.
- [x] Commit `Partition rainfall and account for every admitted millilitre`.

### Task 5 · Exchange water and heat with soil ★

**World engine · internal/world/**

Create `soil.go`, `soil_test.go`. Extend `fields.go`, `fieldstate.go`, `waterbudget.go` and the calibration record.

**Interfaces** Consume `FieldAt`, `WaterBudget`, `WeatherSystem.Cadence` and `regionalWeather`. Produce `SoilSystem` implementing `Scheduled`, `(*State).exchangeSoil(dtMS int64)` and `(*State).requestBedWater(bed Cell, ml int64) int64`. The return value is reserved mL, bounded by the unreserved finite stock.

- [x] Write `TestW3SoilExchange` and `TestW3ThermalLag`. For a 1 L finite remainder shared by the bed and evaporation assert `absorbedML + evaporatedML <= 1000`. Test a dry film, high and low permeability, exposed vs roofed, and two beds preheated differently before identical weather.
- [x] Run `go test -count=1 ./internal/world/ -run "W3SoilExchange|W3ThermalLag"`. Expect no absorption, evaporation or heat memory.
- [x] Use soil version 1, phase zero, `After: rain`, weather cadence and the same off-cadence guard under `State.Step`. Read weather, blocks, liquids, entities and fields. Write fields and pending exchanges. With no soil, cadence is zero. Use a stable active-patch list and return sorted dirty chunks.
- [x] At soil cadence absorb up to spare capacity, permitted rate and supply. Reserve across all recipients of a body in stable order. Reserve receiving capacity. A request reduces free stock but stays in source storage until the liquid writer accepts it. Schedule accepted water for roots only once it is credited. Use actual elapsed time if water cadence differs.
- [x] Relax temperature toward air plus absorbed light. Begin with dry and saturated time constants of 1 and 4 simulated hours, interpolated by moisture. Retain signed fractional changes. After root demand, apply one exposure-limited evaporation demand per surface to water, film or soil. Pin the response curve, positive warm dry loss, zero under exhausted supply, slower wet warming and convergence under equal forcing.
- [x] Compare a fully awake reference with sleeping patches across rain, changes in light, neighbouring flow and terrain edits. Wake before any missed interaction. Persist work cursors and thermal and evaporation remainders. Task 17 extended the fully awake reference across every soil exchange after a terrain edit and a mid-queue restore.
- [x] Repeat the focused command. Expect all named checks to pass.
- [x] Commit `Model thermal lag, soil absorption and evaporation`.

### Task 6 · Recharge, drain and release shallow groundwater ★

**World engine · internal/world/**

Create `groundwater.go`, `groundwater_test.go`. Extend `soil.go`, `fieldstate.go` and `waterbudget.go`.

**Interfaces** Consume the post-evaporation soil state. Produce `(*State).exchangeGroundwater(dtMS int64)` and `(*State).headMM(bed Cell) int64` for the water-table elevation.

- [x] Write `TestW3Groundwater`. In a three-patch slope with only A charged and equal initial head at B and C, assert `afterB > beforeB && afterC == beforeC`. Reverse neighbour enumeration and require the same sorted grants and hash.
- [x] Run `go test -count=1 ./internal/world/ -run W3Groundwater`. Expect missing delayed recharge.
- [x] Bound downward drainage by the material rate, available soil excess and receiving capacity. Compute head from bed elevation, depth and reserve fill. Use a frozen head snapshot for cardinal permeable neighbours. Limit summed outgoing shares by donor stock and accepted inflow by receiver capacity. Keep rejected volume at the source.
- [x] Return water to dry roots or discharge at the lowest intersecting permeable bed. Debit each seep from its finite reserve. Stop it below the outlet. At positive head above an adjacent sea, debit a separately metered coastal loss. Test closed edges, impermeable banks, negative head, no direct spring exchange and no recharge from fixed bodies.
- [x] Compare a persistent wetland and a draining bed under equal forcing. Pin recharge, release, conductivity and capillary limits, then restore while transfer is pending. The restored state held half a millilitre of pending transfer entitlement on its east edge. The next exchange completed the transfer identically.
- [x] Repeat the focused command. Expect all named checks to pass.
- [x] Commit `Conserve finite groundwater through recharge, seeps and coast drainage`.

### Task 7 · Route runoff and fill hollows on any layout ★

**World engine · internal/world/**

Create `runoff.go`, `runoff_test.go`. Extend `fieldterrain.go`, `soil.go`, `fieldstate.go` and `waterbudget.go`.

**Interfaces** Consume `downhill` and the post-recharge balances. Produce `(*State).routeSurface(limit int) int` returning visits, and `(*State).queuePool(bed Cell, ml int64)` reserving local water for a liquid step.

- [x] Write `TestW3Runoff` on a dry hollow, flat saddle and two basins separated within one patch. Require `crossRidgeML == 0 && outletML > 0` only after overtopping the lower saddle. Translate the cut across a chunk seam with the same local forcing.
- [x] Run `go test -count=1 ./internal/world/ -run W3Runoff`. Expect no routed surface flow.
- [x] Route downhill by actual open faces, allowing drops and flow beneath bridges. On flats use a bounded priority flood ordered by spill elevation then coordinates to identify the lowest reachable saddle and connected basin. Fill by height and area before exporting excess. Keep sub-threshold films local. Recompute paths after a dig, fill, drain or obstruction.
- [x] Seed work after soil exchange. Start with 8,192 surface visits per water step and a saved round-robin cursor. Resume deferred walks without re-admitting rain. Keep queue keys spatial and revalidate against current support on settlement. Exercise a tiny budget, sleeping neighbours and a temporarily unavailable receiver. Require exact balances and eventual service.
- [x] Run the same enclosed catchment on 48 × 32 and 96 × 48 column maps, both 32 cells high. Translate by whole patches and vary the origin, then open the adjoining basin. Compare site traces, total transfer and work with identical local inputs.
- [x] Repeat the focused command. Expect all named checks to pass.
- [x] Commit `Route surface films and overflow across real block terrain`.

### Task 8 · Settle field exchanges through the liquid writer ★

**World engine · internal/world/**

Create `liquidfields.go`, `liquidfields_test.go`. Modify `liquid.go`, `liquidinput.go`, `liquidpass.go`, `liquidcommit.go`, `liquidmerge.go`, `liquidstate.go`, `fieldstate.go`, `waterbudget.go`, `water_test.go`, `kernel_test.go` and `checkpoint_v8_test.go`.

**Interfaces** Consume `queuePool`, `requestBedWater`, `liquidTick.levelPhases` and `liquidPass.admit`. Produce `(*liquidTick).settleFields(spec liquidSpec, run *liquidRun)` and `(*liquidPass).admitPool(bed Cell) bool`. Retain `(*State).LiquidLedger` and `FiniteLiquidLiters`.

- [x] Write `TestW3PoolLifecycle`, `TestW3FullTable` and `TestW3LastLitre`. With a 125 mm minimum, 31 L over one column gives 124 mm and 32 L gives 128 mm. Assert `bodiesAt31 == 0 && bodiesAt32 == 1`. Check contact on promotion, reversal and drainage. At the cap, assert `pendingBeforeML - lostML == promotedML && duplicateCredits == 0` after a slot opens.
- [x] Run `go test -count=1 ./internal/world/ -run "W3PoolLifecycle|W3FullTable|W3LastLitre"`. Expect no pool on initially dry land.
- [x] Set liquid version 3 with dependencies on rain and soil, reading and writing fields. Pin version 3 in kernel and checkpoint tests, retaining mismatch cases. On due water steps resume `routeSurface`, then settle reserved bed debits and open-water credits after loading volumes and ordinary inputs, before spill and relevel. Round at the whole-litre boundary only, return fractional change to the owning surface. Apply a matched debit and credit together. Recheck the actual receiver after merge, split or removal.
- [x] Use the existing dirty pass, formation IDs, batch, fairness and admission limits for new cells. Join a compatible contacting body when possible. Preserve level, lips, falls, seed processing, navigation and wet bits. Clear the last cell at zero whole litres only. Evaporate any local remainder. Emit one combined flow event and no empty event.
- [x] Fill all 256 slots. Let pending water soak in, overtop, evaporate and affect root exposure without inventing liquid cells. Measure pending depth, oldest wait and any disagreement with passability. Free one slot and verify exactly one residual credit. Exercise split starvation, a second non-water liquid, 64 seeds and rollback after a refused commit. Task 14 extended the passability check to the entire receiving body. Task 17 also tested competition for the last available slot.
- [x] Update `requireLedger` to count both field directions. Compare post-merge, last-litre, drying and rewetting totals to independent sums after each exchange. Verify an uninterrupted run and a restart inside a deferred transfer.
- [x] Run `go test -count=1 ./internal/world/ -run "W3|Rain|Liquid|Dam|Spill|Split|Ledger|Kernel|Checkpoint"`. Expect all named checks to pass.
- [x] Commit `Settle field transfers, create pools and drain the final litre`.

### Task 9 · Make plants respond to the five fields ★

**World engine · internal/world/**

Create `roots.go`, `roots_test.go`. Extend `soil.go`, `fieldstate.go`, `state.go`, `waterbudget.go` and the calibration record.

**Interfaces** Consume `FieldAt` and zone balances. Produce `(*State).stepRoots(dtMS int64)` and `(*State).RootAt(id contracts.EntityID) (RootSample, bool)`. `RootSample` uses `ConditionPermille int64` and records requested and actual water mL and nutrient units, condition in permille, submergence duration and limiting factor.

- [x] Write `TestW3RootResponse` and `TestW3RootCompetition`. Compare matched plants on dry, damp and waterlogged soils. Assert `damp.ConditionPermille > dry.ConditionPermille && damp.ConditionPermille > flooded.ConditionPermille`. Reverse insertion order with one scarce supply and require identical grants by ID.
- [x] Run `go test -count=1 ./internal/world/ -run W3Root`. Expect no environmental response.
- [x] Resolve each `flora` entity to the soil at its actual support. Require contact and keep separate beds isolated. Handle insertion, removal and lost support. Static props draw nothing. Step in ascending ID order between thermal update and evaporation. Limit withdrawal to available stock and count actual use once.
- [x] Test actual intake and growth-independent condition under identical air temperatures but different soil heat histories. Pin active temperature, light, moisture and submergence ranges, daily demand and bounded recovery rates in the calibration record. Compare single-factor controls for heat, shade, drought, nutrient limitation and sustained flooding. Require both decline and recovery over multiple steps. Preserve growth stages, quantities and scenery IDs.
- [x] Checkpoint condition, fractional demand, limiting history and uptake. Compare stage/restore hashes, balances, timed withdrawal and condition through a drying bank after the last contact bit clears.
- [x] Repeat the focused command. Expect all named checks to pass.
- [x] Commit `Give rooted plants measurable demand, stress and recovery`.

### Task 10 · Make all five materials usable ★

**World engine · internal/world/**

Create `soiledit.go`, `soiledit_test.go`. Modify `edit.go`, `actions.go`, `kernel_test.go`, `checkpoint_v8_test.go`, `fieldterrain.go` and `waterbudget.go`. Exercise existing `scenery.go` and `craft.go` through `SubmitAction`.

**Interfaces** Consume `checkDig`, `completeDig`, `completeBuild`, `FieldAt` and `RootAt`. Produce `(*State).digYieldAt(c Cell, m contracts.BlockMaterial) []contracts.ItemStack` and `(*State).applyAmendment(c Cell, units int64)`.

- [x] Write `TestW3SoilInventory`, `TestW3DigDries` and `TestW3Compost`. For a full inventory with room only in the mud stack, dry the target before completion. Assert `reason == contracts.ActionReasonCodeInventoryFull` and identical pre-completion inventory, terrain and nutrients.
- [x] Run `go test -count=1 ./internal/world/ -run "W3SoilInventory|W3DigDries|W3Compost"`. Expect a fixed yield or missing dose.
- [x] Use the same saturation-sensitive yield calculation for admission, completion and transfer. Eligible fully saturated exposed soil yields exactly one `material.mud`. Dry loam, peat and gravel return their own placeable block. Test the 1:1 station-free mud-to-dirt recipe and placement. Water remains at the dig site.
- [x] After a successful compost placement split one dose equally among distinct face-adjacent zones, distributing integer leftovers in key order. If isolated, credit only the new compost bed. Dig it back for dirt. Test a wall, a seam, a protected plant support, a depleted litter source and restore between gather and build.
- [x] Prove repeated dig/build cannot regenerate opening stock. Preserve site nutrients where any supporting soil remains, ledger the loss otherwise. Compare moisture retention, recharge and nutrient uptake among equal plots. Bump actions to version 2 and include `FacetFields` in its reads and writes. Update the schedule and checkpoint expectations for the action law. The owner also guarded the 5,120-chunk export limit at admission and completion. A buried compost placement without receiving soil returns `placement_blocked`.
- [x] Run `go test -count=1 ./internal/world/ -run "W3|Dig|Build|Gather|Craft|Kernel|Checkpoint"`. Expect all named checks to pass.
- [x] Commit `Make wet digs, soil placement and compost transactions atomic`.

### Task 11 · Expose only evidence a creature can see ★

**World engine · internal/world/**

Create `sight.go`, `sight_test.go`. Modify `observe.go` and `observe_test.go`.

**Interfaces** Consume `FieldAt`, `RootAt` and generated bands. Produce `(*State).lineOfSight(eye contracts.Vec3, target Cell) bool`. Preserve `Observe(s *State, creature contracts.EntityID, env contracts.Environment) (contracts.Observation, error)`.

- [x] Write `TestW3GroundChoice` and `TestW3Occlusion`. Use two otherwise identical states with different hidden aquifer and nutrient balances. Assert `reflect.DeepEqual(obsA, obsB)`. Include a visible and a concealed bush and distinctive material, then open a doorway.
- [x] Run `go test -count=1 ./internal/world/ -run "W3GroundChoice|W3Occlusion"`. Expect the concealed target leaks or local cues are absent.
- [x] Trace a bounded voxel ray from the creature’s eye to exposed target faces, including tied edge crossings. Opaque solids before the target block sight. Apply before ranking or truncation to entities, props, nearby blocks and nearest materials. Rebuild action targets only from visible candidates. Retain the original reach and list bounds.
- [x] Emit only dry, damp, saturated or standing-water evidence on visible in-reach ground and a visible plant posture band. Never include underground values, diagnostics or predictions. Test out-of-reach cues, stable ties, the nearest visible alternative and opening/closing a wall. Have a scripted selector choose the damp site from `Observation` alone and repeat with positions swapped. The legacy dig-and-build fixture is retained. The new visible-only fixture follows the staged runtime, and Task 12 added a covered-side cue check.
- [x] Run `go test -count=1 ./internal/world/ -run "W3GroundChoice|W3Occlusion|Observe|Observation"`. Expect all named checks to pass.
- [x] Commit `Filter occluded candidates and expose bounded ground cues`.

### Task 12 · Switch the shared kernel on and prove durable recovery ★

**World engine, runtime and Foundation in sequence · repository root**

Modify `worlds/island/manifest.json`, `contracts/v1/fixtures/valid/WorldManifest/island.json`, `internal/runtime/{runtime.go,systems_test.go,weather_test.go,weather_restart_test.go}`, `internal/world/{kernel_test.go,rain_test.go,water_island_test.go}`, `cmd/runtime/main_test.go`, `cmd/worldlab/{main.go,main_test.go,view_test.go}` and `contracts/README.md`. Create `internal/runtime/fields_restart_test.go`. Regenerate bindings.

**Interfaces** Consume Tasks 1–11. Keep `runtime.ProductionSystems() []world.System` and `withActions` as the single production builder. Continue using `world.RestoreCheckpoint` and `runtime.Restore` with the existing logs.

- [x] Write `TestW3Production` and `TestW3StormRestart`. Assert the exact installed order and cadences `weather/1/3000 → rain/2/5 → soil/1/3000 → liquids/3/5 → actions/2/1`, all at phase zero, and `world.CheckpointVersion == 10`.
- [x] Run `go test -count=1 ./internal/runtime/ -run W3Production`. Expect soil absent from the production sequence.
- [x] Activate profiles for installed ground by slug without changing island geometry or the weather law. Use the reviewed calibration for legacy soil, sand, clay and impervious surfaces. Keep additional finite material sources in the playable Task 13 bundle. Update the matching fixture and `make gen`. Preserve independent W2 tests on a manifest with `soil` omitted.
- [x] Wire soil into `ProductionSystems` and retain single action registration. Update `TestProductionWeatherSchedule` and `TestKernelSchedule`. Keep the 45,115-tick W2 storm contract on the legacy fixture. For the enabled lab derive expected cursors and checkpoints from an independent kernel trace. Check field rain instead of assuming every storm increments `InputIn` or emits a first event at that tick. Check the legacy `State.Step` guards and a soil interval not divisible by water cadence. Replace the finite-only verifier in `worldlab weather` with both identities. Retain W2 weather vectors and test the same rain rate and gross exposed-area credit separately from net pond change.
- [x] Interrupt the file-store run just after a checkpoint with fractional rain and queued work. Compare hash at replay, subsequent field readings, event payloads, cursors and inventory through a storm. Normalize only the extra restored-start event and sequence shift. Compare projections by cursor when a flow and weather delta share a tick. Repeat on PostgreSQL and inject a failed commit. Verify no hash, RNG or balance mutation escapes. Test version, schedule and bundle mismatch before any write. Cold instances have independently generated epochs. The replay test normalizes those, checks the restored-start event explicitly and accounts for its single sequence shift.
- [x] Run `make check-gen && go test -count=1 ./internal/world/ ./internal/runtime/ ./cmd/runtime/ ./cmd/worldlab/` and `make db-test` against a disposable PostgreSQL ≥16 via `SYMBIOS_TEST_DATABASE_URL`. Expect all named checks to pass.
- [x] Commit `Run W3 on the shared production kernel and recover storms`.

### Task 13 · Run pinned inputs on playable, independent layouts ★

**Lab with world, runtime and asset owners · repository root**

Create `cmd/worldlab/{layouts.go,layouts_test.go}`, `worlds/fieldlab/{manifest.json,entities.json}`, `internal/runtime/lab_inputs_test.go` and `internal/world/labinputs.go`. Modify `internal/runtime/{lab.go,worlddata.go}`, `internal/world/rain.go`, `assets/source/blocks/looks.ts` and `apps/web/src/scene/blocks/mesher.test.ts`.

**Interfaces** Consume `runtime.LoadWorld`, `world.NewBundle` and the existing lab callback. Produce `runtime.RunLabWithInputs(data WorldData, ticks contracts.Tick, now func() time.Time, inputs LabInputs, visit func(*world.State, []contracts.WorldEvent) error) ([]world.ScheduleEntry, error)` and `loadLayout(name string) (runtime.WorldData, error)` in `cmd/worldlab/layouts.go`. `LabInputs` is in-process only, with `Commands []contracts.LabCommand` in submit-tick and command-ID order and `Rain []contracts.LabRainInterval`. In `labinputs.go` expose `NewLabRain(intervals []contracts.LabRainInterval) (RainSystem, error)` for a copied, validated schedule attached only to the lab’s rain system. Use disjoint half-open intervals per region and the natural rate outside them.

- [x] Write `TestW3LabInputs` and `TestW3Layouts`. Assert `noInputHash == productionHash && cutHash != controlHash`. Load an empty inland hollow and an offset, non-square multi-basin map without any island IDs. Require the generated exports to validate and the playable layout to expose all five material paths.
- [x] Run `go test -count=1 ./internal/runtime/ ./cmd/worldlab/ -run "W3LabInputs|W3Layouts"`. Expect the lab has no input schedule or alternative layout.
- [x] Build the small layouts from their own manifest, placement bounds, entity seed and shared asset catalog. Use `blocks.EncodeRuns`, `EncodeWet`, `ChunkFingerprint`, `WorldFingerprint` and the same validated bundle identity as the loader. Expose the original catalog and initial block export through `runtime.LoadLabStart(data WorldData, assets string) (contracts.LabStart, error)` in `internal/runtime/worlddata.go`. Read the catalog from the same asset root and take the export from the untouched initial state. Check the identity and fingerprints before returning. Include finite litter scenery, diggable materials, an accessible one-block bank, comparable plants, two building approaches and a dry hollow. Give new materials distinct block looks. Use a separate coastal layout for boundary tests. Task 15 extended `LoadLabStart` with an optional preferred support and a deterministic fallback when a sparse layout has no centre support.
- [x] Keep `RunLab` as the empty-input wrapper. Use the production order and stamping path. After each kernel tick, submit commands due at that tick via `State.SubmitAction` before visiting the state. Stamp step events first, then admission events, matching runtime order. Disallow tick-zero commands so the initial snapshot contains only world start. An explicit lab rain schedule replaces regional rates for specified intervals, feeds the ordinary rain accumulator and leaves weather RNG unchanged. Pin the schedule and resume position in the experiment record. No direct pool or field writes.
- [x] Compare the same legal script against a short normal runtime run, with observations taken at different sample periods. Restore with identical pinned inputs and reject a different input identity. Keep operator stores and production endpoints out of the runner.
- [x] Repeat the focused command and run `pnpm --filter @symbios/web exec vitest run src/scene/blocks/mesher.test.ts` with each material palette. Expect all named checks to pass.
- [x] Commit `Run deterministic rain and actor trials on independent lab terrain`.

### Task 14 · Make the experiments executable and auditable

**Lab · cmd/worldlab/**

Create `hydrology.go`, `experiments.go`, `report.go`, `hydrology_test.go`. Modify `main.go`, `main_test.go` and the calibration record.

**Interfaces** Consume `loadLayout`, `RunLabWithInputs`, `FieldAt`, `RootAt` and both ledgers. Produce `runHydrology(args []string, progress io.Writer) error`, `experimentFor(name, arm string) (runtime.WorldData, runtime.LabInputs, error)` and `(*trial).observe(s *world.State, events []contracts.WorldEvent) error` on the local measurement accumulator `trial`.

- [x] Write `TestW3Experiments` and `TestW3Report`. Assert `waterResidualML == 0 && nutrientResidual == 0`, and that deleting an uptake credit or leaving an impassable depth unrepresented fails a run even between CSV samples.
- [x] Run `go test -count=1 ./cmd/worldlab/ -run "W3Experiments|W3Report"`. Expect missing experiment command or false success.
- [x] Add `worldlab hydrology -case NAME -out DIR [-ticks N] [-sample-every N]`. For the pulse start with 40 mm/h for one simulated hour, followed by zero rain. Use a known catchment area and pin the dry interval from the measured evaporative demand. Verify the pulse integrates to 40 mm including any fractional remainder. Use fresh output directories, default sampling at 3,000 ticks, include tick zero, the final tick and designated comparison ticks. Pin durations and evaluation windows in the experiment definitions. Reject inputs that truncate a required gate. Use the cases in Task 18. Define `control` and `treatment` for pairs, with the empty arm for single trials. Conserve chronological command order. Register `island` and `basins` as unforced seasonal cases. Paired cases write separate runs and a joint verdict. The CLI omits the arm for a single trial. Its validated report uses `single` to satisfy the generated nonempty wire field.
- [x] Stream site and regional CSV with units and cumulative counters. Report both water and nutrient identities, weather, covered area, all stores, all transfers, sub-threshold water, wait age, inundation, material, contact, five fields, uptake and condition. Distinguish dry, absent soil, unknown and outside. Aggregate area by contributing support area and report missing coverage. Track peaks and violations from tick deltas without retaining every state. Independently sum the stores at checkpoints and finalization. Save rare named checkpoints and hashes. Write validated `LabReport` JSON with original inputs, first violation, final verdict and throughput. Fail with a nonzero exit on unmet gates.
- [x] Test the verdicts against both valid and deliberately damaged traces. Follow a sample site through formation, split, merge, drying and rewetting. Compare repeated hashes and event digests with sample periods 1 and 3,000 on a short run. Keep elapsed time outside equality.
- [x] Repeat the focused command. Expect all named checks to pass.
- [x] Commit `Measure rain, irrigation and soil experiments with explicit verdicts`.

### Task 15 · Bind the private viewer to the selected run ★

**Lab · cmd/worldlab/**

Create `projection.go`, `projection_test.go`. Modify `view.go` and `view_test.go`.

**Interfaces** Consume `experimentFor`, `runtime.LoadLabStart` and generated lab roots. Produce `sampleFrame(s *world.State, epoch contracts.Epoch, bed world.Cell) contracts.LabFrame` and `watchFields(ctx context.Context, c *websocket.Conn, data runtime.WorldData, inputs runtime.LabInputs) error`.

- [x] Write `TestW3FieldSocket`. Assert `frame.Tick == snapshot.Tick && frame.EventCursor == snapshot.EventCursor` and compare samples to Task 14. Reject a mismatched bundle, malformed request, backward tick or more than 3,000 ticks of advance. Return distinct unknown and outside statuses for valid coordinates without a sample.
- [x] Run `go test -count=1 ./cmd/worldlab/ -run "W3FieldSocket|LabViewer"`. Expect the new loopback path is unavailable.
- [x] Preserve `/v1/lab/weather`. Add `worldlab view -case NAME` with optional `-arm control|treatment` for pairs. Default to the installed natural run for `view` without a case. Serve `GET /v1/lab/start` and a `/v1/lab/fields` WebSocket for that single server-selected case. Populate experiment identity and a default support cell in `LabStart`. Return probe status on every frame. Share loopback binding, origin checks, four-run limit and per-socket isolation. Bind the connection to the advertised bundle and experiment identity. The fields socket binds the advertised bundle, case and arm during the upgrade. Its projection and stream methods share that per-server configuration.
- [x] Use generated request bounds in place of the 64-byte scalar limit on this path. Send the normal hello and ordered events, then a validated `LabFrame` and the matching snapshot. Allow a same-tick probe refresh while paused without a kernel step or duplicate observer revision. Use a frame alone for that refresh. Bound tile size and replies. Never expose script submission.
- [x] On reconnect start a fresh epoch from the same pinned inputs. Rebuild the target tick by bounded batches, discarding stale frames. Compare a no-probe run, a probing run and a reconnect at equal ticks, including a different bundle at the same tick. Ensure probing cannot advance RNG or mutate state.
- [x] Repeat the focused command. Expect all named checks to pass.
- [x] Commit `Serve matching lab bundles, events and private field samples`.

### Task 16 · Inspect wet ground and plant condition in 3D ★

**3D lead · apps/web/src/scene/**

Create `stream/field-session.ts`, `stream/field-session.test.ts`, `render/field-overlay.ts` and `render/field-overlay.test.ts`. Modify `stream/{lab.ts,lab.test.ts}`, `dev/{main.ts,hud.ts,readings.ts,readings.test.ts}`, `render/{island-scene.ts,entities.ts}`, `blocks/ground.ts` and `README.md`.

**Interfaces** Consume Tasks 1 and 15. Produce `loadLabStart(): Promise<LabStart>` and `LabTransport.probe(bed: BlockPos): void`. In `render/field-overlay.ts` expose `FieldOverlay.apply(frame: LabFrame): void` and `FieldOverlay.dispose(): void`. Use generated TS types and `.ts` imports.

- [x] Write Vitest cases `publishes matching lab samples`, `clears a stale bundle` and `shows a moist bank without a wet bit`. Assert `expect(reading.tick).toBe(snapshot.tick)` and `expect(oldTile.visible).toBe(false)` before a replacement run publishes.
- [x] Run `pnpm --filter @symbios/web exec vitest run src/scene/stream/field-session.test.ts src/scene/render/field-overlay.test.ts`. Expect the session has no private fields.
- [x] Fetch and validate `LabStart` before scene initialization on the lab path. Verify world, volume, catalog, palette and fingerprint. Use the supplied export, bounds and sample area for framing. Remove pond and southeast assumptions from this path. Preserve live and recording modes. Propagate the selected layout to ground, lighting, camera and precipitation.
- [x] Pair events, sample and snapshot before publication. Permit multiple action events in a tick with a bounded message budget. Handle a paused probe without feeding a duplicate snapshot to `StreamDriver`. Suppress stale tiles on reconnect until the matching batch is verified.
- [x] Pick the actual supporting surface, including below a bridge. Replace the demo-specific logic in `dev/readings.ts` on the lab path. Show tick, location, local region, five fields, surface and shallow reserves and plant condition in the compact HUD. Tint moist ground independently of contact and show droop or recovery from Go state. Keep mesh disposal bounded. Check pause, step, playback, missing samples, reconnect and the live-mode privacy boundary. The final dry screenshot and comparisons on the reviewed solver are recorded in Task 18.
- [x] Run `pnpm --filter @symbios/web typecheck && pnpm --filter @symbios/web test && pnpm --filter @symbios/web build`. Expect all named checks to pass.
- [x] Commit `Show authoritative ground and plant changes in the 3D lab`.

### Task 17 · Bound active work and measure scale ★

**World engine, runtime and lab owners · repository root**

Create `internal/world/fieldcost_test.go`, `internal/runtime/fieldcost_test.go` and `cmd/worldlab/metrics.go`. Extend `internal/world/{fieldstate.go,fieldterrain.go,runoff.go}` and `cmd/worldlab/report.go`.

**Interfaces** Consume `WaterBudget`, `State.MarshalCheckpoint` and `RunLabWithInputs`. Produce `(*State).FieldWork() FieldWork` with counts for active patches, column inspections, route visits, waits, maximum wait and capacity limits. Keep measurement-only counters outside the state hash.

- [x] Write `TestW3WorkBounds` and `BenchmarkW3Catchment` in the world package plus `TestW3WorkBoundsStaged` and `BenchmarkW3CatchmentStaged` in runtime. Under the configured limit assert `visits <= 8192 && quietWaterColumnScans == 0`. Hold the active catchment fixed and vary total extent, then hold extent fixed and vary storm area.
- [x] Run `go test -count=1 ./internal/world/ -run W3WorkBounds`. Expect missing counters or global scans.
- [x] Count work at the owning loops. Retain cold and active data separately. Verify against the non-sleeping reference through a storm, an edit and a mid-queue restart. Make deferred work advance fairly. Confirm different camera and sample schedules leave hashes and event streams identical.
- [x] Benchmark 100,000 ticks with the same clock, seed, machine, build flags and history policy for W2 at `7960e1e` and W3. Use the existing W2 checkout while it matches that commit. Report elapsed time, peak RSS, active work, bytes per checkpoint, checkpoint cost, ticks/s, and p50/p95/max tick time. Test normal staged runtime separately including checkpoint writes. Require sustained ≥10 ticks/s without growing backlog.
- [x] Use measured throughput and retention to project time and space for both 51,840,000-tick runs. Preserve every step. Record parameter changes before starting the gates. The measured estimates remain in the calibration record alongside the subsequent complete run costs.
- [x] Run `go test -count=1 ./internal/world/ ./internal/runtime/ -run W3WorkBounds -bench W3Catchment -benchmem` and `go test -count=1 ./cmd/worldlab/`. Expect all named checks to pass.
- [x] Commit `Measure active hydrology cost and bound deferred work`.

### Task 18 · Run the acceptance experiments and review the whole branch

**Integrator · repository root**

Modify this plan’s ledger, the calibration record and `docs/superpowers/plans/2026-12-10-world-first.md` only after observing the results. Keep raw runs, screenshots, checkpoints and timing logs under ignored `.data/`. Never edit previous results.

**Interfaces** Use the Task 14 CLI and Task 15 viewer with the same case definitions. Task 17 supplies the measurements. The gate consumes evidence and has no new runtime API.

- [x] First run `go test -count=1 ./cmd/worldlab/ -run W3Report -v` with the negative fixtures. Require `corrupted.Passed == false` and a localized first failure. Freeze the calibration record and input hashes. Keep the same shell for both run blocks. Check that all prior task reviews and both wetness amendments are present.
- [x] Run the short cases below. For each paired trial make both arms consume the same forcing, duration, initial state and seed except the declared difference. Fail on any residual, missing required event, unbounded wait or capacity-induced false access. Preserve the first divergent tick.

```bash
mkdir -p .data
out=$(mktemp -d .data/w3.XXXXXXXX) || exit 1
for trial in pulse flood wetland heat materials cover irrigation sites building seams; do
  go run ./cmd/worldlab hydrology -case "$trial" -out "$out/$trial" || exit 1
done
```

| Case | Comparison and pass condition | Tasks |
| --- | --- | --- |
| `pulse` | A dry permeable slope drains into a closed impermeable hollow. Compute mL independently from exposed area and pulse. Soil gains water, runoff crosses the slope, a real pool forms. Once inflow stops, evaporation alone accounts for the pool and residual film reaching zero. Show separate soil evaporation. | 3–5, 7–8 |
| `flood` | A saturated hollow spills over its lowest saddle, increases inundated area and recedes. Contact clears immediately while the bank is damp and still supplies a root. A wettable soil-free solid holds no reserve. A dry area later receives finite discharge. | 1, 3, 5–9 |
| `wetland` | Under identical forcing a recharged basin stays saturated through the pinned dry interval while a draining pond loses its last cell. Refill that empty site without identifying the old body. | 6–8 |
| `heat` | After different heating histories, equalize forcing. Bed temperatures and root responses differ before convergence. A wet bed warms more slowly. | 5, 9 |
| `materials` | Dig and place loam, peat and gravel, compare retention and recharge, acquire and use mud and compost. One dose improves a depleted plot against an ordinary fill. Nutrient depletion survives restart and repeated edits close both balances. | 9–10 |
| `cover` | A roof changes light, rain and root activity. A deck stays dry while water flows beneath. Compare before and after removal. A structure entity alone intercepts nothing. | 3–5, 9 |
| `irrigation` | Only the treatment actor completes a legal channel dig. Trace action, cross-section flow, infiltration, downstream moisture, uptake and improved plant condition against the intact bank. | 7–10, 13 |
| `sites` | Match plants on dry, damp and persistently flooded plots. The damp plant fares best. The actor selects using only visible evidence. Swap sites and test the wall and doorway. | 9, 11 |
| `building` | Legally construct low and raised approaches. Shallow water is passable. Flood the second body cell along the low route while the actor stands clear. Only the raised route stays accessible. Recheck after recession. | 8, 10, 13 |
| `seams` | Check inland, coastal and multiple-source fixtures, translated non-square extents and shifted origin. Test sealed vs opened seam. Match local samples and transfers across equivalent layouts. Report active work and memory. | 2–8, 17 |

- [x] Run both seasonal cases for two 60-day years. Keep the installed clock, seed `20261207`, non-creature entities and natural weather. Use the unrelated multi-basin map with the same law versions. Include exact tick 19,883,743 in addition to periodic samples. Compare day 47, seasonal peaks, recession and inundated area to the W2 record. Explain changes from the budget. Either layout may retain water.

```bash
for trial in island basins; do
  go run ./cmd/worldlab hydrology -case "$trial" -ticks 51840000 -sample-every 3000 -out "$out/$trial" || exit 1
done
```

- [x] In at least one unforced run, trace daylight → regional weather → admitted rain → soil → observable plant condition by tick. Match final hash and stamped event digest for repeated short inputs, alternate sample periods and checkpoint continuation. Verify ledger totals, mixed liquid fairness, stable ID ordering and replay after production commit failure.
- [x] In separate terminals run `go run ./cmd/worldlab view -case pulse` and `pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174`. Open [the 3D lab](http://127.0.0.1:5174/?stream=lab&quality=balanced). Match the HUD against headless samples at filling, flood, damp-bank and dry ticks using the corresponding cases. Repeat with `-case irrigation -arm control` and `-case irrigation -arm treatment`. Capture the plant difference. Pause, step, reconnect, change terrain and verify the new run starts with the right bundle. Confirm private data is absent in normal observation and public streams.
- [x] Run `make test`, `make smoke`, `pnpm --filter @symbios/web build` and `make db-test` against a disposable PostgreSQL ≥16. Require successful commands, explicit database execution and zero generated drift. List skipped checks separately. Never log credentials.
- [x] Request a fresh whole-branch review from `7960e1e` through the final implementation. Resolve findings, repeat affected gates and run `git diff --check 7960e1e..HEAD`. Expect a clean diff check. Record actual results, unresolved limits and review outcome before marking W3 complete.
- [x] Commit `Record W3 experiments, calibration and release evidence`. Keep merge and publication separate from verification.

## Ledger

**Planning baseline · 11 December 2026.** Worktree `7c44e98`. W2 only. The command below passed the three world tests, file-store storm restart and lab viewer test. The PostgreSQL subtest skipped because the database URL was unset. The first southeast rain credit was 18 L at tick 45,115. The file store replayed from tick 45,000 and maintained parity through 48,000.

```bash
rtk proxy mise exec -- env -u SYMBIOS_TEST_DATABASE_URL go test -count=1 -v ./internal/world/ ./internal/runtime/ ./cmd/worldlab/ -run '^(TestRainHalfSecondBoundaryAndRestart|TestRainInstalledStormCreditsFiniteWater|TestWeatherStageAndCheckpointContinuity|TestStormRestartParity|TestLabViewer)$'
```

**Planning instructions, 11 December 2026.** Append the commit, owner, commands, actual outcomes and review findings for each task. Include machine, configuration, bundle and law identities, durations, input records, invariant residuals, hashes, visual evidence and artifact paths for the final gates. Leave an unchecked task open until its evidence is present.

### W3 execution ledger · 12 December 2026

The implementation branched from W2 at `7960e1e`. The design and plan were approved at `cac79fe`. The last simulation change was `ebfb425`. Task reports and the controller's review record supply the following history. Commit ranges include fixes made during each task. Each named test passed by its task handoff.

| Task | Owner and commits | Verified outcome |
| --- | --- | --- |
| 1 | Foundation, `8c4de48` | `W3Boundary`, Go and TS fixtures, generation and typechecks. The block-world design and ADR 0012 both pin immediate face contact and persistent root-zone moisture. Controller checked. |
| 2 | World, `9e78969…620c9b8` | `W3FieldState` restored sparse zones, pending films and fractional opening balances. |
| 3 | World, `628e901` | `W3Surfaces` distinguished physical cover, exposed beds, bridge layers and changing water depth. |
| 4 | World, `1f0a864` | `W3RainPartition` and the scheduler tests closed real, excluded and held rain separately, including a deck removed between credits. |
| 5 | World, `ecb3f01…564ab5f` | `W3SoilExchange` and `W3ThermalLag` covered finite withdrawals and evaporation on stacked surfaces. |
| 6 | World, `2ce7b07…6d62a99` | `W3Groundwater` demonstrated finite recharge, shared head, capillary return, coast drainage and stacked outlets. |
| 7 | World, `3d62d08…8380266` | `W3Runoff` covered translated slopes, flats, delayed offers and fair retry after a terrain change. |
| 8 | World, `a361655…411774d` | Pool lifecycle, full-table and last-litre tests closed the shared writer's exchanges including sub-litre floor evaporation. |
| 9 | World, `8f8bac0` | Root tests covered ordered grants, thermal memory, post-contact uptake and repeated-state parity. |
| 10 | World, `d29e2ff…00ca8cd` | Edit tests covered atomic digs, changed completion-time stock, material placement, compost and chunk export membership. The isolated growth-metadata comparison closed the Task 9 review item. |
| 11 | World then Foundation, `7f3e43d` | Occlusion, doorway, reach and observation fixtures verified visible-only targets and bounded ground cues. |
| 12 | World then runtime, `8a05d08` | W3 production and storm-restart tests verified the new island, guarded W2 compatibility, file/PostgreSQL replay and failed-commit isolation. |
| 13 | World, assets, runtime and lab, `adb094c` | `W3LabInputs` and `W3Layouts` covered ordered actors, authenticated checkpoints and independent, playable catchments. |
| 14 | Lab, world and runtime, `0292c8d…cf37f96` | Ten CLI cases and their negative fixtures. Extra review closed between-sample stock checks and passability checks across all funded, occupied receiving columns. |
| 15 | Lab then viewer transport, `c44c7e7` | `W3FieldSocket` and `LabViewer` matched private socket frames to the selected bundle, epoch and event cursor and found valid support in a sparse layout. |
| 16 | 3D lead, `f6a03bc` | 489 web tests, build, real Chrome pointer picks, deck layers, controls, privacy and desktop/mobile rendering. |
| 17 | World, runtime and lab, `12ed45f…ebfb425` | `W3WorkBounds` and `W3Catchment` verified local edit work, actual charged chunks, last-slot denial, stalled queues and checkpoint continuation. See the [measured cost and freeze](2026-12-11-world-3-calibration.md#task-17-measurements-and-seasonal-gate-freeze). |

The starred reviews and the extra Task 14 review closed before Task 18. The shared exposure helper from Task 3, invalid material guard from Task 4, temperature fixture from Task 9, covered cue from Task 11 and sparse initial support from Task 13 went to their later named owners. The public observer retained its existing wire boundary.

### Task 18 evidence

The acceptance root is `.data/w3.v1Q5xdMB/` in the W3 worktree. Raw CSVs, authenticated checkpoints, JSON verdicts, screenshots and timing logs are retained there. The machine was an Apple M2 Pro running macOS 27.0.1 arm64, Go 1.27.4, Node 26.14.0 and pnpm 12.27.0. Before the runs the calibration file's SHA-256 was `ac55f66b537dceaac68879d0389cdc561d1b966698ff5a419c79d23138b04f87`. All 19 main-arm input hashes reproduced the freeze. The two-year cases kept the installed 100 ms clock, 12-hour day, 60-day year, natural weather, seed 20261207 and non-creature inhabitants. The report for each arm records its bundle, clock, ordered interventions and five-law schedule.

- **Negative controls.** The first command was `rtk proxy mise exec -- go test -count=1 ./cmd/worldlab/ -run W3Report -v`. The deleted 8 mL grant and falsely walkable 640 mm bed at the body cap both returned `passed=false` at tick 2,999. Removing one mL at unsampled tick 3,000 was first detected at 3,000. The valid case passed.
- **Matched trials.** The ten short commands above returned success. All 23 final canonical hashes and stamped event digests reproduced the Task 17 runs, including the material and boundary variants. All seven paired verdicts passed. The independent CSV check summed credited stores and transfers at every recorded tick and obtained zero mL, zero residual µL and zero nutrient units. Maximum funded wait was four ticks. No false passage was accepted. The [short-case measurements](2026-12-11-world-3-calibration.md#measured-experiments) reproduced with frozen coefficients. Full per-arm digests and row counts are in `short-verification.txt`.
- **Replay.** Rerunning irrigation at a 997-tick sample period reproduced both 3,000-tick runs. Reloading the treatment's on-disk tick-100 checkpoint at cursor 7 gave 24 byte-identical subsequent event records, cursor 31 and hash `958b081e41aed66b8d23194a10301e4ea4a7b679eacc070f40452401dddab140` at tick 72,000. The reassembled event SHA-256 was `bb36b3cd0129a49f3b06e077070dbf552f456c20f59832f90f20885e17aad12f`. Focused tests also exercised mixed-liquid fairness, ascending root grants and observer sample schedules. The file and PostgreSQL storm tests restored four queued withdrawals at tick 6,006, replayed to 6,010, counted 96,000 mL and 14 subsequent events, and preserved state, RNGs, cursor and balances on the injected tick-8,580 commit failure.
- **Rendered evidence.** Real Chrome picked pulse support (16,3,8) at tick 36,000 and showed 147 mm of water, 156 mL of film and a body. At tick 16,632,000 the same support had zero depth, zero film, dry contact and no body. Natural rain resumed at the endpoint of the half-open forced-dry interval. The flood bank (8,3,7) was under 44 mm at 15,000. At 81,000 it had clear contact, 84,150 mL in the gravel and root uptake of 17 mL. At 72,000 the untouched and irrigated carrots showed 46.0% and 68.7% condition respectively. The taller treated plant and its wetted bed are visible in `view/irrigation-{control-hTtEtc,treatment-bGHJCd}/plant.png`. The dry endpoint is `view/pulse-single-nomq7g/inspection.png`. All eight screenshot readings and the second deck layer matched headless data, including zero depth on the plank and 143 mm underneath. Pause, single step, play, same-bundle reconnect and replacement terrain all worked. The public page used its production stream, exposed no private probe or time controls and received no lab frames. Capture commands used isolated ephemeral ports to preserve the running labs. `view-verification.txt` indexes the captures.
- **Release commands.** `rtk proxy mise exec -- make test`, `rtk proxy mise exec -- make smoke` and `rtk proxy mise exec -- pnpm --filter @symbios/web build` exited zero. Default test and smoke ran without database URLs or a model key. Generation had zero drift. The TypeScript suites passed 467 contract, 46 mind and 489 web tests. The PostgreSQL subtests skipped in the default run. Two fresh socket-only PostgreSQL 18.7 clusters each passed `make db-test`, the second with `GOFLAGS=-v` to record execution of both storm replay and mid-drain breach recovery on PostgreSQL. Live OpenAI calls were disabled throughout. The raw command logs are `{make-test,smoke,build,db-test,db-verbose,replay,continuation-pass}.log`.
- **Two unforced years.** Both cases reached 51,840,000 ticks. Island ended at 6,974,164 L over 39,359 m² after 2,715.19 s. Basins ended at 280,812 L over 276.5 m² after 40.42 s. Both closed at zero residual mL, residual µL and nutrient units. The maximum funded waits were 34 and zero ticks. The W2 and W3 island's 69,124 shared weather records matched. In year two the W3 island lost as much as 163,794 L from a sampled peak while its water footprint stayed constant. Seasonal peaks, summer and winter changes, the W2 comparison, checkpoint hashes, work, memory and signed balances are in the [two-year calibration results](2026-12-11-world-3-calibration.md#two-year-gate-on-the-reviewed-solver).
- **Natural plant response.** Rain over the unforced northeast island pushed a berry bush into waterlogging sooner. At tick 12,081,000 that bush was visibly drooping (597‰). Suppressing only regional rain after tick 11,700,000 left the matched bush healthy (801‰). The two arms had equal light at each reported comparison. See the [weather, soil and condition trace](2026-12-11-world-3-calibration.md#natural-rain-soil-and-visible-plant-condition).
- **Initial handoff.** The first acceptance record was committed at `1ee8e27`. The full branch then went to independent review.

### Final release review and repeat experiments

**W3 complete on `codex/w3-hydrology`, 12 December 2026.** The independent review of `7960e1e..1ee8e27` held the release for five findings. The reviewer approved the five fixes in `1ee8e27..d4deb76` and found no new breakage. `git diff --check 7960e1e..HEAD` passed. The [post-review measurements](2026-12-11-world-3-calibration.md#post-review-release-measurements) include both full single-arm outcomes, checkpoint restoration and default write costs.

| Finding | Fix and independent evidence |
| --- | --- |
| Displaced water under a deck could invalidate a checkpoint | `5f28ac2` restores water to physically connected receivers and preserves other pending entries. The two-height refill regression passed with the original restore checks. |
| Runoff could miss an existing liquid at the floor | `35ec153` handles sea, spring and finite pools over rock, water or an air cavity. The nine geometry and ledger cases passed. |
| The private view missed uncommitted film on dry stone and omitted pending depth | `f4ec66c` shades the support and labels film, committed depth, pending depth, volume and age. At tick 3,000 mean RGB over 81 selected stone pixels changed from (132,123,109) to (106,105,98) with the field layer visible. The 2,434 mL film had zero committed depth and dry contact. At tick 33,001 a separate pointer pick showed 32,578 mL pending, 130 mm projected depth and one tick of waiting. |
| Default file-store checkpoint costs were unmeasured | `cfa3dbf` measured real 10-tick writes over 6,000 ticks, reopened the store and documented the retention and replay trade-off. |
| A selected plant beyond the first 64 IDs could disappear | `d4deb76` prioritizes the selected and nearby supports. A live private viewer on the regression’s 82-plant orchard returned 64 sorted plants, including both remote IDs. Selecting `ent_remote1` displayed 70% condition. |

The fresh negative cases located the injected failures at ticks 2,999 and 3,000. All 23 short outputs matched their earlier canonical hashes and stamped events. All seven paired verdicts passed and the 11,235 budget rows closed. All 184 short-case CSV, checkpoint and binding files matched byte for byte. Both alternate 997-tick irrigation readings and the on-disk continuation reproduced the original tick-72,000 state and all 31 stamped events.

Nine standard Chrome captures and the lower deck reading matched headless CSV data. The irrigated carrot reached 68.7% condition against the intact control’s 46.0%. The selected plant’s green silhouette reached eight pixels higher under the same camera. The separate funded-water and 82-root captures used live private frames. Pause, step, reconnect, terrain replacement and public-stream isolation passed. Screenshots and machine-readable readings are in `.data/w3-release.GEffro7u/view/`, including `film-and-plants.jpg`, `funded/` and `orchard/`.

At `d4deb76`, `make ci` passed generated drift, format, vet, Go, TS typechecking, 467 contract tests, 46 mind tests, 491 web tests and smoke. The web production build passed. A separate verbose `make db-test` passed with disposable PostgreSQL 18.7, including W3 storm rollback and mid-drain recovery. The URL-free Go run skipped database tests. The release directory holds `ci-final.log`, `build-final.log`, `db-final.log`, `fix-replay.log` and `continuation.log`.

Start W3 on fresh durable storage. W2 saves use checkpoint format 9 and protocol 4.1.0. W3 format 10 persists the soil and water state under protocol 4.2.0 and a changed production bundle and law schedule. Recovery checks those identities. Keep an existing W2 store with its compatible runtime and bundle. The release experiments cover the two seeded layouts, shallow groundwater and stationary plant pivots. Deep groundwater, live expansion and later plant lifecycles remain outside W3. [Operator instructions](../../../README.md#quickstart)
