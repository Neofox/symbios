# W2.1 Four Seasons Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Four real seasons on the 60-day year (snow that melts, frozen ground, ice, winter dormancy, bare deciduous trees, fungi without light), proven in the World Lab, while the installed island behaves exactly as it does today.

**Architecture:** Weather law 2 aims each region at yearly curves from manifest data. Snow follows rain's lazy regional-depth path into a per-bed snowpack that melts into surface film. Frozen ground, ice and dormancy are thresholds on measured fields, never season names. All winter physics sits behind `climate.winter.enabled` and per-species traits, which the island leaves off. A new `worlds/seasonlab` manifest turns them on for the `seasons` lab case, which an independent `verify-seasons` replays.

**Tech Stack:** Go 1.27.4, Node 26.14.0, pnpm 12.27.0, JSON Schema and contractgen, Vitest, Three.js, file log and PostgreSQL 16+.

**Spec:** [W2.1 design](../specs/2026-12-17-world-2-1-four-seasons-design.md), approved by Jérôme on 17 December 2026 at `6f6efaf`. Read it alongside the [world-first plan](2026-12-10-world-first.md#w21--four-seasons).

## Global Constraints

- Execute on branch `four-seasons` from the plan commit. Read `AGENTS.md`, `docs/architecture.md`, the ADRs and `contracts/README.md`. Leave `apps/mind` alone. No Fable agents; reviews run on opus. Merging to `main` needs Jérôme's approval after he watches the seasons.
- Go alone changes world state. Pure kernel, checked integers, `world.Rand`, ascending IDs, fixed steps, no IO or map-order dependence. Trigonometry is rounded to permille in `CelestialAt` before any law uses it. Generate and validate Go and TS contracts at both boundaries. Use pnpm through `rtk proxy`, erasable TS and `.ts` imports.
- Protocol **9.1.0** (every change is an addition). Block format **3**. Checkpoint **18** with 17 sections. Replace obsolete fixtures in place and reject older saves. Start a fresh store after every bundle, schedule or format change, including between interim builds.
- Schedule at 100 ms, phase zero, in order: weather **2** / 3,000 → rain **3** / 5 → soil **5** / 3,000 → liquids **9** / 5 → vegetation **4** / 3,000 → resources 1 / 1 → workshop 1 / 1 → actions **8** / 1.
- **The installed island behaves exactly as today.** Its manifest gains the law-1 curves, `winter.enabled: false` and every species trait off. Its one-year `worldlab weather` CSV must match `main` (`b5cb279`) byte for byte, and the W6 trip must re-record with the same results.
- Seasons are emergent: plants respond to temperature, light, moisture and day length, never to a season name (world-first decision 6.2). Snow and ice never create or destroy water; `CheckFieldBalances` closes on every sample.
- Gate climates are weather seeds 20261207, 20261208, 20261211, 20261219 and 20261220. The held-out seed 20261231 runs once at the end; never tune against it.
- No leaf litter, creature cold effects, hail, sleet, blizzards or wind-blown snow, and no change to year length, latitude or tilt.

## Review Focus

1. A creature stands on a frozen pond when the thaw is due, or when the water drops a layer beneath the ice. It must never end up unsupported, and the thaw must not wait forever. T6 `TestThawWaitsForCreature`, `TestThawRelocatesAfterOneDay`, `TestIceLevelDropRelocates`.
2. Snow lies on a bed that is dug, built over or flooded by a rising pool. Every litre survives. T3 `TestSnowSurvivesEdit`.
3. A frozen pool merges with, or splits from, another body while it holds precipitation. The held credits follow the surviving bodies exactly. T6 `TestFrozenMergeKeepsHeldCredits`.
4. A warm spell in mid-autumn or late winter. Dormant trees must not wake on shortening days, and a tree woken in a late-winter thaw must re-harden before the next frost. T7 `TestWakeNeedsLengtheningDays`, `TestReentersOnColdShortDay`.
5. A restart lands mid-winter with snow, ice, held credits and dormant plants. The restored world must continue identically. T3 `TestSnowCheckpoint`, T6 `TestIceRestart`, T7 `TestDormancyRestart`, T11 day replays.

---

## File map and execution conventions

| Responsibility | Paths and tasks |
| --- | --- |
| Wire data | `contracts/v1`, `tests/contracts`, `packages/contracts`, generated peers, `worlds/{island,fieldlab}` · T1 |
| Climate and water | `internal/world` celestial, weather, rain, fields, soil, groundwater, budget, checkpoint · T2–T4 |
| Publication | `internal/blocks`, `packages/contracts` codec, `internal/world` snow cover and observation · T5 |
| Ice and navigation | `internal/world` liquids, cell writer, navigation, actions · T6 |
| Plants | `internal/world` vegetation, growth, roots, allocation, canopy, plants · T7 |
| Viewer and assets | `apps/web/src/scene`, `assets/source`, `assets/runtime` · T8 |
| World Lab | `cmd/worldlab`, `worlds/seasonlab` · T9–T11 |
| Island pins, release and docs | fixtures, evidence, `AGENTS.md`, `contracts/README.md`, `docs/{adr,wiki,reviews}`, plans · T12–T13 |

Paths start at the repository root. In T2–T7, unqualified Go filenames are under `internal/world/`. In Go snippets `c` is `symbios/generated/go/contracts`. Assertions are excerpts inside the named test after arranging the case.

Run `rtk proxy pnpm install --frozen-lockfile` once. Record the starting SHA and run `rtk proxy make check-gen` and `rtk proxy go test -count=1 ./internal/world ./cmd/worldlab`, noting baseline failures separately. For each task, run the stated red check and confirm the stated failure, implement, then repeat the same command. Green means exit zero with the named cases actually run. Keep fixture changes in the commit that changes the projection. Run `rtk proxy make gen` after schema or fixture edits and `rtk proxy make check-gen` before committing. Stage only the task's files by explicit path, check `rtk git diff --cached --check`, and use the given commit subject. Tasks marked ★ get an independent review.

### Task 1 · Define the W2.1 contracts

**Files** — Edit `contracts/v1/{VERSION,openapi/{mind,observer}.openapi.json}` and the `world-manifest`, `vegetation`, `block-world`, `world-event`, `observation`, `environment`, `lab-frame` and `lab-report` schemas. Create `tests/contracts/w21_test.go` and `packages/contracts/test/seasons.test.ts`. Update `contracts/v1/fixtures/{valid,invalid,streams}`, `worlds/{island,fieldlab}/manifest.json`, Go-literal test manifests in `internal/world` and `cmd/worldlab`, `tests/contracts/*_test.go` version checks, `contracts/README.md`, and the generated `generated/go/contracts` and `packages/contracts/src/generated`.

**Interfaces** — Produce:
- `ClimateRules` gains required `temperature` and `humidity: ClimateCurve` and `winter: WinterRules`.
- `ClimateCurve{mean, seasonal, daylight: int, harmonics: ClimateHarmonic[]}`, with at most 2 harmonics of unique `cycles`. Temperature is in deciC (mean −400…500) and humidity in permille (mean 0…1000). Coefficients are −1000…1000.
- `ClimateHarmonic{cycles: 1|2, sin: int, cos: int}`.
- `WinterRules`, all fields required:
  - `enabled: boolean`
  - `snowAtOrBelowDeciC` −400…100
  - `meltMmPerDegreeDay` 0…50, `meltMmPerSunDay` 0…100
  - `insulationMm` 0…1000
  - `coverDustingMm` 1…1000, `coverDeepMm` 1…10000
  - `iceFreezeAtOrBelowDeciC` and `iceThawAboveDeciC` −400…100
  - `iceFreezeAfterMs` and `iceThawAfterMs` 1…43,200,000
- `SpeciesProfile` gains required:
  - `dormancy: Dormancy{enterDayLengthPermille 0…1000 (0 = never), enterAtOrBelowDeciC, wakeAtOrAboveDeciC (−400…500), wakeAfterMs 0…43,200,000, frostLimitDeciC −400…500, maintenancePermille 0…1000}`
  - `deciduous: boolean`, `bareShadePermille` 0…1000, `lightIndependent: boolean`
- Optional additions, absent when false or empty:
  - `WaterBody.frozen: true` and `PublicPlant.bare: true`
  - `BlockWorld.snow: SnowPatch[]` (1…16,384, sorted by z then x)
  - `ObservedBlock.snowCover: "dusting" | "deep"` and `ObservedWater.frozen: true`
- `SnowPatch{x, z, level}`. `x` and `z` are local block columns, multiples of 4 inside the volume. Level is 1…2 in `BlockWorld` and 0…2 in events.
- New event `SnowCoverChangedEvent{type: "snow_cover_changed", patches: SnowPatch[] 1…4,096}`.
- Enum additions: `BlocksChangedEvent.cause` gains `ice`, and `SeasonalCondition` gains `freezing`.
- `LabWaterBudget` gains required `admittedSnowMl`, `excludedSnowMl`, `meltMl` and `snowMl`. The LabFrame probe's soil sample gains required `snowMm` and `frozen`.

- [x] Add `TestW21Contracts` and a mirrored `seasons.test.ts`.
  - Assert `parse("WorldManifest", island).protocolVersion` is `"9.1.0"` and a copy with `"9.0.0"` fails.
  - Reject: a harmonic with `cycles: 3`, duplicate cycles, three harmonics, `SnowPatch` level 3, `BlockWorld.snow` with level 0, `frozen: false`, and 4,097 event patches.
  - Accept: a 4,096-patch event, the `freezing` condition, and `cause: "ice"` with empty `changes` and `chunks`.
- [x] Run `rtk proxy pnpm --filter @symbios/contracts test -- seasons`. Expect the island manifest to report 9.0.0.
- [x] Set 9.1.0 everywhere the protocol appears, including both OpenAPI versions and the six stream recordings.
  - Give island and fieldlab the law-1 curves: temperature `{mean:130, seasonal:360, daylight:75, harmonics:[]}`, humidity `{mean:690, seasonal:-180, daylight:-100, harmonics:[]}`.
  - Give both `winter` with `enabled:false` and the seasonlab defaults below for the remaining values.
  - Turn every species trait off: `enterDayLengthPermille:0`, `deciduous:false`, `bareShadePermille:0`, `lightIndependent:false`, other dormancy values 0.
  - Keep valid `WorldManifest/island.json` byte-identical to the island manifest. Update Go-literal manifests to the same law-1 curves so their weather is unchanged.
  - Default winter values: snow at or below 0, melt 4 mm per °C-day and 6 mm per sunny day, insulation 20 mm, cover 2 / 20 mm, freeze at or below −20 after 43,200,000 ms, thaw above 10 after 21,600,000 ms.
- [x] Repeat the check. Require `rtk proxy go test ./tests/contracts/... ./tools/contractgen/...`, `rtk proxy pnpm -r run typecheck` and `rtk proxy make check-gen` green.
- [x] Commit `Define W2.1 climate, winter, species and snow contracts`.

### Task 2 · Weather law 2 from climate curves

**Files** — Modify `celestial.go`, `weather.go` and `bundle.go`. Test in `weather_test.go` and `celestial_test.go`.

**Interfaces** — Consume T1. Produce:
- `CelestialSample.DayLengthPermille int`: round(1000 × acos(clamp(−tan φ · tan δ)) / π).
- `CelestialSample.YearHarmonicPermille [2][2]int`: `[k-1][0]` = round(1000 sin 2πk·y) and `[k-1][1]` = round(1000 cos 2πk·y).
- `func (CelestialSample) DaysShortening() bool`: YearFraction in [0.25, 0.75).
- `func climateTarget(curve c.ClimateCurve, sky CelestialSample) int` and `weatherTargets(cl c.ClimateRules, sky CelestialSample) (temperature, humidity int)`.

- [x] Write the tests:
  - `TestClimateLaw1Targets`: on the island, at every weather tick of one year (k × 3,000), assert `weatherTargets(cl, sky) == (130+360*S/1000+75*L/1000, 690-180*S/1000-100*L/1000)` with S, L from `CelestialAt`.
  - `TestClimateHarmonicLag`: curve `{mean:100, harmonics:[{1,106,-106}]}`. The daily mean target is highest on day 22 or 23 and lowest on day 52 or 53.
  - `TestDayLength`: at 40° N and 25° tilt, day 0 gives 500±2, day 15 628±3 and day 45 372±3. `DaysShortening()` is true on day 20 and false on day 50.
  - `TestFreezingCondition`: `TemperatureMemory = -10*weatherMemory` yields `freezing`.
  - `TestWinterRulesRejected`: with winter enabled, the bundle rejects `coverDeepMm < coverDustingMm` and `iceThawAboveDeciC < iceFreezeAtOrBelowDeciC`.
- [x] Run `rtk proxy go test -count=1 -run '^Test(ClimateLaw1Targets|ClimateHarmonicLag|DayLength|FreezingCondition|WinterRulesRejected)$' ./internal/world`. Expect a compile failure.
- [x] Implement. Evaluate `climateTarget` exactly as `mean + seasonal*S/1000 + daylight*L/1000` then, per harmonic in order, `+ sin*Ys/1000 + cos*Yc/1000`, with truncating integer division per term. `WeatherSystem` becomes version 2. `condition()` checks `TemperatureMemory < 0` first and returns `freezing`. Keep `weather.v1/` RNG seeds and the 10-field record unchanged.
- [x] Repeat the check, plus `rtk proxy go test -count=1 -run 'Weather' ./internal/world`. `TestWeatherSeedVectors` must pass unchanged.
- [x] Commit `Weather law 2: climate curves from manifest data`.

### Task 3 · Snowfall and the snowpack ★

**Files** — Create `snow.go` and `snow_test.go`. Modify `rain.go`, `fieldrain.go`, `fieldstate.go`, `fieldterrain.go`, `waterbudget.go`, `ckpt_fields.go`, `ckpt_envelope.go`, `ckpttest/fixture.go`, `labmeasure.go` and `cmd/worldlab/report.go`.

**Interfaces** — Consume T1–T2. Produce:
- `fieldState.SnowMM [4]int64`, cumulative regional snow depth beside `RainMM`.
- `fieldPatch.AppliedSnowMM [4]int64` and `fieldPatch.Snow []bedSnow` (sparse, `compareBed` order), with `bedSnow{Bed Cell; ML, MeltRemainder int64}`.
- `(*State).admitSnow(region c.WeatherRegion, mm int64)` and `(*State).patchSnow(p *fieldPatch, apply bool) int64`.
- Ledger lines `AdmittedSnowML`, `ExcludedSnowML` and `MeltML`, and `WaterBudget.SnowML`.
- `(*State).LabSnowAt(x, z int) int64` and `(*State).LabPrecipitationMM() (rain, snow [4]int64)`.
- Checkpoint 18.

- [x] Write the tests:
  - `TestSnowAdmission`: winter enabled, region air −50, rain rate 10 mm/h. After one rain step, `b.SnowML > 0`, `b.FilmML` is unchanged, land snow equals `AdmittedSnowML`, and `CheckFieldBalances()` is nil.
  - `TestSnowWarmRegionStaysRain`: air 10 gives no snow.
  - `TestSnowDisabledIsland`: winter disabled with air forced to −50 still gives rain.
  - `TestSnowOnPoolAndSea`: a pool's `VolumeLiters` rises, and sea snow adds to `ExcludedSnowML`.
  - `TestSnowSurvivesEdit`: put snow on three beds, dig the first, place a block on the second, and flood the third with a rising pool. `StoredML` is unchanged after each edit and the balances close.
  - `TestSnowCheckpoint`: save and restore mid-snow. The state hash and budget match, and the envelope version is 18.
- [x] Run `rtk proxy go test -count=1 -run '^TestSnow' ./internal/world`. Expect a compile failure.
- [x] Implement `RainSystem` version 3. If `winter.enabled` and the region's air ≤ `snowAtOrBelowDeciC`, admit the step's whole millimetres with `admitSnow`; otherwise use `admitRain`.
  - Snow on a finite pool is credited to the pool as today's rain is, counted in `AdmittedSnowML`.
  - On sea or springs it is counted in `ExcludedSnowML`.
  - On land it rests on the same highest exposed bed `patchRain` would choose, applied lazily through `AppliedSnowMM`.
  - Snow never infiltrates, runs off or evaporates.
  - Before any edit rebuilds a patch, turn each affected bed's snow into film on that bed (adding to `MeltML`), so the existing film relocation conserves it.
  - Add `SnowML` to `StoredML` and `AdmittedSnowML` to the identity in `closeIdentities`. Encode `SnowMM`, `AppliedSnowMM` and `Snow` in the binary fields section. Add the four new `LabWaterBudget` lines.
- [x] Repeat the check, plus `rtk proxy go test ./internal/world ./internal/runtime ./cmd/worldlab`.
- [x] Commit `Rain law 3: snowfall and a snowpack in the water budget`.

### Task 4 · Melt, insulation and frozen ground ★

**Files** — Modify `snow.go`, `soil.go` and `groundwater.go`. Test in `snow_test.go` and `soil_test.go`.

**Interfaces** — Consume T3. Produce `(*State).meltSnow(p *fieldPatch, now [4]soilForcing, dtMS int64)`, called in `exchangeSoil` after the rain and snow flushes and before `absorb`. Produce `func (s *State) zoneFrozen(z *fieldZone) bool`, which is true when winter is enabled and `z.TempDeciC <= 0`.

- [x] Write the tests:
  - `TestMeltDegreeDay`: a bed with 10 mm of snow (2,500 mL), air 10 deciC, light 0 and 4 mm per °C-day. After one day of soil steps exactly 1,000 mL have melted into film, with remainders exact.
  - `TestMeltRunsOffFrozenGround`: on a zone at −10 deciC, melt leaves `WaterML` unchanged and raises `RunoffML` or `SurfaceToSeaML`.
  - `TestInsulationHoldsZero`: snow ≥ `insulationMm` and air −100 give zone temperature exactly 0 after 48 h. Without snow it falls below −50.
  - `TestFrozenGroundNoRecharge`: a frozen zone at capacity adds no `DrainageML` and no groundwater.
  - `TestThawResumes`: at 1 deciC infiltration resumes.
  - `TestSoilLaw5Determinism`: two identical three-day runs give equal state hashes.
- [x] Run `rtk proxy go test -count=1 -run '^Test(Melt|Insulation|FrozenGround|ThawResumes|SoilLaw5)' ./internal/world`. Expect failures.
- [x] Implement `SoilSystem` version 5.
  - Melt per bed is `(meltMmPerDegreeDay*max(0,air)/10 + meltMmPerSunDay*light/1000) * columnMLPerMM * dtMS / dayMillis`, carried in `MeltRemainder` and capped at the stock. It goes to film through `creditFilm` and adds to `MeltML`.
  - `target` returns 0 while the zone's mean snow over its beds ≥ `insulationMm`.
  - A frozen zone skips `absorb`, recharge in `exchangeGroundwater` and soil evaporation. A bed with snow ≥ `coverDustingMm` has no film or soil evaporation.
  - Lateral groundwater flow and seeps continue. Every rule is inert with winter disabled.
- [x] Repeat the check, plus `rtk proxy go test ./internal/world`.
- [x] Commit `Soil law 5: snowmelt, insulation and frozen ground`.

### Task 5 · Publish snow cover

**Files** — Modify `contracts/v1/block-world.schema.json` (format 3), `internal/blocks` (codec and fingerprint), the `packages/contracts/src` codec, and in `internal/world` `snow.go`, `soil.go`, the `/blocks` projection, the fingerprint and `observe.go`. Test in `internal/world/snow_test.go`, `internal/blocks` and `packages/contracts/test`. Regenerate fixtures.

**Interfaces** — Consume T3–T4. Produce:
- `fieldPatch.CoverLevel uint8`, checkpointed.
- `(*State).snowCover() []c.SnowPatch`, sorted by z then x.
- A patch's level is 2 when the mean snow over its top beds ≥ `coverDeepMm`, 1 when ≥ `coverDustingMm`, otherwise 0.
- `SoilSystem` declares `snow_cover_changed` and emits it at the end of a step for changed patches, in (z, x) order, at most 4,096 per event.
- The world fingerprint in format 3 covers `snow` and each body's `frozen`.

- [x] Write the tests:
  - `TestSnowCoverEvents`: snowfall over one island-sized quadrant flips 4,096 patches, giving one event. The next identical step emits nothing. Melting to bare emits level 0.
  - `TestSnowCoverChunking`: 4,097 changes give two events.
  - `TestBlocksSnowDownload`: `BlockWorld.snow` lists levels 1–2 and is absent when empty.
  - `TestFingerprintSnowParity` in Go and TS: the same snowy world with a frozen body gives identical fingerprints.
  - `TestObserveSnowCover`.
- [ ] Run `rtk proxy go test -count=1 -run 'SnowCover|BlocksSnow|FingerprintSnow|ObserveSnow' ./internal/world ./internal/blocks`. Expect failures.
- [x] Implement. Bump `BlockWorld.format` to 3 in both codecs and regenerate island fingerprints and stream fixtures.
- [x] Repeat the check, plus `rtk proxy pnpm --filter @symbios/contracts test` and `rtk proxy make check-gen`.
- [x] Commit `Publish snow cover in the block download and stream`.

### Task 6 · Ice on still water ★

**Files** — Create `ice.go` and `ice_test.go`. Modify `liquidstate.go`, `liquidpass.go`, `liquidmerge.go`, `liquidsplit.go`, `fieldrain.go`, `soil.go` (`evaporateWater`), `blocknav.go`, `cells.go`, `actions.go`, `observe.go` and the liquids checkpoint section.

**Interfaces** — Consume T1–T5. Produce:
- `liquidState.Ice []bodyIce`, sorted by body ID, with `bodyIce{Body c.WaterBodyID; ColdMS, WarmMS, DeferredMS int64; Frozen bool}`.
- `(*State).stepIce(dtMS int64) []c.WaterBodyID` (bodies that changed) and `(*State).bodyFrozen(id c.WaterBodyID) bool`.
- Derived `State.ice []*cellBits` per chunk, and `(*Bundle).buildPage(v *blocks.Volume, static, ice []*cellBits, i int) *standPage`.
- `LiquidSystem` version 9 and `ActionSystem` version 8.

- [x] Write the tests:
  - `TestPoolFreezesAfterColdSpell`: after air −50 for `iceFreezeAfterMs`, the pool is frozen. One `blocks_changed` with cause `ice` carries the body with `frozen: true`.
  - `TestSeaAndSpringNeverFreeze`.
  - `TestFrozenPoolNoEvaporation`: `OpenEvaporationML` is unchanged while frozen.
  - `TestFrozenPoolHoldsPrecipitation`: rain and snow on the frozen pool leave `VolumeLiters` unchanged, `TransitML` rises and the balances close. At the thaw the volume rises by the held amount.
  - `TestFlowContinuesUnderIce`: a spring-fed pool with a notch keeps raising downstream `SeaIn` while frozen.
  - `TestWalkOnIce`: a path across the frozen pond exists, and none once it thaws.
  - `TestThawWaitsForCreature`, `TestThawRelocatesAfterOneDay`, `TestIceLevelDropRelocates`, `TestFrozenMergeKeepsHeldCredits`.
  - `TestIceRestart`: a mid-freeze restore equals the uninterrupted run's hash.
- [x] Run `rtk proxy go test -count=1 -run '^Test(PoolFreezes|SeaAndSpring|FrozenPool|FlowContinues|WalkOnIce|Thaw|IceLevel|FrozenMerge|IceRestart)' ./internal/world`. Expect a compile failure.
- [x] Implement, with all rules inert when winter is disabled.
  - **Freeze and thaw.** Finite pools of the field water only, using the anchor region's air. Once per liquid step, after the pass: `ColdMS` accumulates while air ≤ `iceFreezeAtOrBelowDeciC` and otherwise resets, and `WarmMS` accumulates while air > `iceThawAboveDeciC` and otherwise resets. A pool freezes at `iceFreezeAfterMs` and thaws at `iceThawAfterMs`.
  - **Thaw with a creature on the ice.** The thaw is deferred while a creature's feet stand on the ice. After a full day of deferral (432,000 ticks), move that creature to the nearest standable non-ice cell, ordered by Manhattan distance, then y, z, x, then thaw. Apply the same move at once whenever the ice layer drops from under a creature.
  - **A frozen pool.** It skips `evaporateWater`. Its rain and snow credits stay in `PoolRain` undelivered until the thaw. Spill, falls and merges run as today.
  - **Merges and splits.** A merge keeps the surviving body's ice state. Split parts inherit the state and counters.
  - **Walkable ice.** Ice bits mark the top fluid layer of each frozen body. `buildPage` accepts a fluid floor that has an ice bit. The cell writer recomputes the bits and refreshes pages whenever it changes a frozen body's cells, and at every freeze and thaw.
  - **Publication.** Set `WaterBody.frozen`, `ObservedWater.frozen` and the liquids checkpoint state.
- [x] Repeat the check, plus `rtk proxy go test ./internal/world ./internal/runtime ./cmd/runtime`.
- [x] Commit `Liquids law 9: ice on still pools, walkable, with flow beneath`.

### Task 7 · Dormancy, leaf drop and fungi without light ★

**Files** — Create `dormancy.go` and `dormancy_test.go`. Modify `growth.go`, `roots.go`, `allocation.go`, `canopy.go`, `plants.go`, `plantstate.go`, `ckpt_plants.go`, `vegetation.go` and `plantmeasure.go`.

**Interfaces** — Consume T1–T2. Produce:
- `plantRecord.Dormant bool` and `plantRecord.WarmMS int64`, checkpointed.
- `(*State).stepDormancy(p *plantRecord, sp *speciesProfile, sky CelestialSample, dtMS int64) bool`, true on a change, run before `growPlant`.
- `LabPlantEvidence` gains `Dormant` and `Bare`.
- `VegetationSystem` version 4.

- [x] Write the tests:
  - `TestDormancyEntersBeforeFrost`: day 36 with air memory 40 deciC and an enter threshold of 60 is dormant. With memory 120 it stays awake.
  - `TestReentersOnColdShortDay`: a tree woken on day 55 re-enters dormancy when air memory falls below its threshold.
  - `TestDormantIgnoresColdAndDrought`: dormant with soil −50 (frost limit −300) and moisture 0 keeps condition after a day, and `StressMS` stays 0.
  - `TestDormantFrostLimit`: soil −350 lowers condition.
  - `TestWakeNeedsLengtheningDays`: warm soil for three days from day 38 keeps it dormant. From day 2 it wakes after `wakeAfterMs`.
  - `TestDormantMaintenance`: permille 0 keeps biomass for a day. Permille 100 pays a tenth of normal.
  - `TestDeciduousBareShade`: a bare oak's neighbour gets the bare-shade light, while a dormant pine keeps full shade. `PublicPlant.bare` toggles with one plant edit each way.
  - `TestLightIndependentMushroom`: a bed at light 0, moisture 600 and soil 150 is suitable, with productivity above 0 and limit `none`. At light 900 it is still suitable.
  - `TestDormancyRestart`.
- [x] Run `rtk proxy go test -count=1 -run '^Test(Dormancy|Reenters|Dormant|WakeNeeds|DeciduousBare|LightIndependent)' ./internal/world`. Expect a compile failure.
- [x] Implement.
  - **Enter** when `enterDayLengthPermille > 0`, `sky.DayLengthPermille <= enterDayLengthPermille` and the support region's `TemperatureMemory/weatherMemory <= enterAtOrBelowDeciC`.
  - **Wake** when `!sky.DaysShortening()` and soil `TempDeciC >= wakeAtOrAboveDeciC` for `wakeAfterMs` in a row (tracked in `WarmMS`).
  - **While dormant:**
    - no production, progress, fruiting progress or seed release;
    - no water or nutrient requests;
    - condition and stress are unchanged unless soil is below `frostLimitDeciC`, which applies the existing `cold` response;
    - maintenance is scaled by `maintenancePermille/1000`;
    - age keeps counting.
  - **Bare crowns.** A plant is bare when it is dormant and `deciduous`. It casts `min(stage.ShadePermille, bareShadePermille)` and sets `PublicPlant.bare`.
  - **Light-independent species.** `lightIndependent` sets the light term of `rootActivity` to 1000 and drops light from `suitableBed` and `limit`.
- [x] Repeat the check, plus `rtk proxy go test ./internal/world ./cmd/worldlab`. Existing vegetation tests pass unchanged.
- [x] Commit `Vegetation law 4: winter dormancy, leaf drop and light-independent fungi`.

### Task 8 · Viewer: snow, snowfall, ice and bare trees

**Files** — Modify `apps/web/src/scene/blocks/{store,events,sync,mesher}.ts`, `apps/web/src/scene/render/{rain,water,liquid-looks,vegetation}.ts`, `apps/web/src/scene/dev/readings.ts`, and `assets/source/lib/{trees,biomes}.ts`. Regenerate `assets/runtime/**`. Add tests beside each file.

**Interfaces** — Consume T1, T5, T6 and T7. Produce:
- The store's `snowLevel(x: number, z: number): 0 | 1 | 2`.
- `snow_cover_changed` and body `frozen` applied in `events.ts`.
- A top-face snow tint in the mesher (level 1 at half white, level 2 full white), remeshing touched chunks.
- `rain.ts` drawing slower, larger white flakes when the environment's `air_temperature ≤ 0`.
- A `liquidLooks` ice look for frozen bodies.
- Bare variants `<asset>.bare` (trunk plus a new `branches` part, no canopy) for oak, maple, birch, apple, round and plum, chosen when `PublicPlant.bare`.
- Lab readings showing `snowMm` and `frozen`.

- [x] Add Vitest cases:
  - `store.test.ts`: snow levels from the download and from events.
  - `mesher.test.ts`: tint per level.
  - `liquid-looks.test.ts`: ice look.
  - `vegetation.test.ts`: bare variant swap.
  - `rain.test.ts`: snow at 0 °C and rain at 0.1 °C.
- [x] Run `rtk proxy pnpm --filter @symbios/web test`. Expect the new cases to fail.
- [x] Implement. Build the assets with `rtk proxy pnpm --filter @symbios/web exec node src/scene/pipeline/build-assets.ts`. Add the branch part so trunk voxels removed by `hideInside` are not left as holes.
- [x] Repeat, plus `rtk proxy pnpm --filter @symbios/web run assets:check`, `fixtures:check`, `build` and `rtk proxy pnpm -r run typecheck`.
- [x] Commit `Viewer: snow cover, snowfall, ice and bare broadleaf trees`.

### Task 9 · No-trap check

**Files** — Create `cmd/worldlab/traps.go` and `traps_test.go`. Modify `cmd/worldlab/main.go`.

**Interfaces** — Produce:
- `func findTraps(v *blocks.Volume, bodies []c.WaterBody) trapReport`, with `trapReport{Columns [][2]int; Pools []poolTrap}` and `poolTrap{Body c.WaterBodyID; OutletY, BankY int}`.
- `func untrappedLand(v *blocks.Volume, bodies []c.WaterBody) map[[2]int]bool`.
- A subcommand `worldlab traps -world DIR | -case NAME` that prints the report and exits nonzero on any trap.

**Definitions.**
- A column's top is its highest solid cell, stone included.
- Priority-flood from the sea's columns. A column is trapped when its flood level is above its top.
- A finite pool is trapped unless its lowest rim column (the outlet) is at least one layer below every other rim column, and the outlet is itself untrapped.

- [x] Write `TestTrapsFlagPit` (a 0.5 m pit in a flat), `TestTrapsClosedHollow`, `TestTrapsStoneRim`, `TestTrapsPoolNotch` (a notch level with the bank fails; one layer below passes) and `TestTrapsOpenSlope` (no traps).
- [x] Run `rtk proxy go test -count=1 -run '^TestTraps' ./cmd/worldlab`. Expect a compile failure.
- [x] Implement with a deterministic heap ordered by height, then z, then x.
- [x] Repeat the check.
- [x] Commit `World Lab trap check for terrain and pool outlets`.

### Task 10 · The seasons world and its climate

**Files** — Create `worlds/seasonlab/{manifest.json,entities.json}`, `cmd/worldlab/{seasons.go,climate.go,seasons_test.go}`. Modify `cmd/worldlab/{layouts.go,vegetation_cases.go,main.go}`.

**Interfaces** — Consume T1–T9. Produce:
- `newPlotFrom(dir, name string, width, height, depth int, origin c.Vec3) (*terrain, error)`.
- `seasonsLayout() (*terrain, error)`.
- Vegetation cases `seasons` and `island-seasons`, arm `single`, running 180 × `gardenDay` with daily checkpoints like `forest-island`.
- `worldlab climate -world DIR -seed N -years N -out FILE`. It steps the production kernel on a 16 × 16 plot of the manifest and writes each region's season table: mean air, mean afternoon maximum, days below 0 °C, precipitation share and winter snow share.

**Layout and manifest.**
- The layout follows the [design](../specs/2026-12-17-world-2-1-four-seasons-design.md#world-lab):
  - a grove of deciduous trees and pine with mushrooms beneath;
  - a meadow of annuals, berries and shrubs;
  - a still pond with a notch;
  - a spring-fed stream stepping down to a sea strip;
  - a bare slope.
- `seasonlab` copies `fieldlab` with these changes:
  - `winter.enabled: true` and fitted curves;
  - dormancy for every tree, berry and shrub;
  - `deciduous` oak, maple, birch, apple, round and plum, with `bareShadePermille` 150;
  - a `lightIndependent` mushroom;
  - `viabilityMs` 3,888,000,000 (90 days) for flax, wheat, herb, carrot and mushroom, each with a recorded cause.

- [x] Write the tests:
  - `TestSeasonsLayoutHasNoTraps`: `findTraps` is empty.
  - `TestSeasonsCaseRepeats`: two two-day runs give equal hashes.
  - `TestClimateTableIsland`: the island shows no days below 0 °C, no snow, and at least 70% of its precipitation in autumn and winter, reproducing today's climate.
- [x] Run `rtk proxy go test -count=1 -run '^Test(SeasonsLayout|SeasonsCase|ClimateTable)' ./cmd/worldlab`. Expect a compile failure.
- [x] Implement.
  - Start the curves from temperature `{mean:90, seasonal:0, daylight:75, harmonics:[{1,106,-106}]}` and humidity `{mean:700, seasonal:0, daylight:-100}` with two harmonics.
  - Fit with `worldlab climate` until all five gate seeds fall inside the design's season table.
  - Then tune the melt, insulation, ice and dormancy values on one-year `seasons` runs.
  - Record every species value change and its cause in the ledger.
- [x] Repeat the check, plus `rtk proxy go test ./cmd/worldlab`.
- [x] Commit `Seasons lab world, cases and fitted four-season climate`.

### Task 11 · verify-seasons ★

**Files** — Create `cmd/worldlab/{seasons_verify.go,seasons_criteria.go,seasons_verify_test.go}`. Modify `cmd/worldlab/main.go`.

**Interfaces** — Consume T9–T10. Produce `func verifySeasons(dir string, repeat string) error`, run as `worldlab verify-seasons -out DIR [-repeat DIR2]`.
- It replays every recorded day from its checkpoint with the kernel, in parallel across days, and requires each day's end hash to equal the next checkpoint's.
- It samples weather every 3,000 ticks and fields, bodies and plants at each soil step.
- It writes `seasons-verify/{temperature,precipitation,snow,ice,ground,drying,water,plants,repeat}.csv` and `summary.json`, and returns an error naming each failed criterion.

**Criteria.** These follow the design table, judged per region over days 60–179.
- **Open land** is day-0 land that is untrapped (`untrappedLand`), not under a body and not covered.
- **Temperature.** A daily mean is the mean of the day's samples, and an afternoon is the 12:00–18:00 maximum. Each season's mean falls in its band, and summer afternoons average 28–32 °C. At least 10 winter days have a mean below 0 °C.
- **Precipitation.** Taken from `LabPrecipitationMM` day deltas. Summer is at most 12% of the year, and autumn is the largest season with at least 40%. Snow is at least 80% of winter precipitation.
- **Snow.** At 12:00, at least 90% of open beds hold snow ≥ `coverDustingMm` on at least 10 winter days. Less than 5% do on spring day 7.
- **Ice.** Every still pool is frozen at 12:00 on at least 8 winter days and thawed at 12:00 on spring day 5.
- **Frozen ground.** At 06:00, at least 80% of open zones are frozen on at least 8 winter days. At most 20% are frozen at 12:00 on spring day 7.
- **Summer drying.** Daily 12:00 root-zone fill on open land is in 200–900‰ on at least 60% of bed-days and below 200‰ on less than 5%.
- **Water.** `CheckFieldBalances` holds at every sample. Soil, groundwater, finite water and snow at the end of year 3 are within ±10% of year 2.
- **Plants.**
  - No perennial withers of cold, frost or starvation.
  - Every deciduous plant is bare at 12:00 on day 44 and leafed on day 22 of each year, and pine is never bare.
  - Every annual species germinates in each spring.
  - Mushrooms reach fruiting each year.
  - Heat losses are reported only.
- **Repeat.** All day replays match. With `-repeat`, every checkpoint hash of both runs is identical.

- [x] Write `TestSeasonCriteria*` (one per criterion, on synthetic series, each with a passing and a failing case), `TestVerifySeasonsRejectsTamperedCheckpoint` and `TestVerifySeasonsShortRun` (a recorded two-day run passes the repeat check).
- [x] Run `rtk proxy go test -count=1 -run '^Test(SeasonCriteria|VerifySeasons)' ./cmd/worldlab`. Expect a compile failure.
- [x] Implement. Read only checkpoints, the manifest and the kernel, never the run's own CSVs.
- [x] Repeat the check.
- [x] Commit `verify-seasons: independent four-season check`.

### Task 12 · Island pins and re-recordings

**Files** — Regenerate `contracts/v1/fixtures/streams`, the web day-stream fixture, and any island pins left stale by T1–T7. Create `docs/superpowers/evidence/<date>-w2-1/island.md` with its CSV comparisons.

- [x] Build `main` at `b5cb279` in a temporary worktree. On both builds run `go run ./cmd/worldlab weather -world worlds/island -ticks 25920000 -sample-every 3000 -csv <new> -summary <new>`. Require `cmp` of the two CSVs to report no difference.
- [x] Run `go run ./cmd/worldlab workshop -seed 20261207 -commands docs/superpowers/evidence/2026-12-15-w6/commands.jsonl -out <new dir>`, then `go run ./cmd/worldlab verify-workshop -out <dir>`, and require exit zero.
- [x] Compare the new `chains.csv` with the 2026-12-15 one, ignoring only columns that embed a bundle, schedule or state hash. Require the rest identical.
- [x] Run `go run ./cmd/worldlab geology -case crops -seed 20261207` and require the same inventory gains as the [pre-W6 walk](../evidence/2026-12-15-pre-w6/walk.md).
- [x] Require `rtk proxy make test` green.
- [x] Commit `Regenerate island pins and re-record the W6 trip under W2.1`.

### Task 13 · Release runs, documents and review

**Files** — Create `docs/adr/0022-four-seasons.md`, `docs/reviews/<date>-four-seasons.md` and the evidence files. Update `contracts/README.md` (protocol, schedule, winter rules, snow cover), `AGENTS.md` (version line, seasons commands), the wiki `weather`, `water`, `plants`, `lab` and `roadmap` pages with `.vitepress/reference.mjs`, and this plan's and the world-first plan's ledgers.

- [x] For each gate seed S, run `go run ./cmd/worldlab vegetation -case seasons -seed S -out ~/symbios-lab/w21/seasons-S` (in parallel), then `go run ./cmd/worldlab verify-seasons -out <dir>`. Require exit zero on all five. Repeat one seed into a second directory and pass `-repeat`.
- [x] Run seed 20261231 once, verify it, and report the result without retuning.
- [x] Record one year of `island-seasons` for viewing. Its result is reported, not gated.
- [x] Run `SYMBIOS_TEST_DATABASE_REQUIRED=1 SYMBIOS_TEST_DATABASE_URL=… make ci`, `make race` and `make smoke`. Report Postgres as skipped if no database is available.
- [x] Write ADR 0022 (climate law 2, winter physics, the lab manifest and the gate), the review record and the evidence, and refresh the docs above. Build the wiki with `sh docs/wiki/run.sh build`.
- [x] 2026-12-17 · Ask Jérôme to watch a year of `go run ./cmd/worldlab view -case seasons -results <dir>` with the lab viewer, and record his decision.
- [x] 2026-12-17 · Run a fresh whole-branch review on opus and fix its Critical and Important findings with tests.
- [x] Commit `Record W2.1: four seasons, ADR 0022 and release evidence`.

## Ledger

- [x] 2026-12-17 · Plan written from the approved design at `6f6efaf`. Jérôme chose subagent-driven execution.
- [x] Planning rulings (Claude's calls, for Jérôme to check):
  - **Leaf state follows dormancy.** A deciduous plant is bare exactly while it is dormant. It drops its leaves on the short, cool days that start dormancy and leafs out when warm soil on lengthening days wakes it, so there is one state machine instead of two. If wrong: leaf-out and wake could not be tuned apart.
  - **Dormancy entry uses short days, not falling ones.** A tree woken by a late-winter thaw can therefore re-harden.
  - **Winter physics sits behind one `winter.enabled` switch, and the island sets it false.** This guarantees the island behaves identically even if its weather ever dipped below 0 °C.
  - **The new public fields are optional and absent when false or empty.** The island's existing payloads keep their shape.
  - **Block format 3** puts snow cover and frozen flags in the world fingerprint.
  - **Actions law 8**, because walking over ice changes navigation.
  - **An edit turns a bed's snow into film**, so existing relocation conserves it.
  - **A thaw waits at most one day for a creature on the ice.** The creature then moves to the nearest standable cell.
  - **`worldlab climate`** fits the curves on a tiny plot, since weather does not depend on terrain.
- [x] 2026-12-17 · Tasks 1–12 built on `four-seasons` from `0c0f803` to `a2085b8`, one commit or more per task. Tasks 3, 4, 6, 7, 10 (its kernel commit) and 11 had an independent review. Each closed with no Critical or Important finding open, Tasks 4 and 7 after one fix round. Execution rulings, each with its cost if wrong, are in [ADR 0022](../../adr/0022-four-seasons.md#execution-rulings). Known departures from the steps above:
  - Task 5's tests were written with the code, so their first failing run was not captured. Its step stays unticked.
  - Task 8's follow-up (`09db5fa`, ice footing and the Snow label) has tests written with the code.
  - Task 10 fixed the annuals' return by moving their plots to the slope's top step on peat, not by species values, and added the frozen-seed rule to vegetation law 4 (`8e6a367`).
  - Task 11 judges the snow stock at the end of summer, and reports the end-of-winter snowpack.
  - Task 12 ran `main`'s weather without `-world`, which `main` lacks. The CSVs were byte-identical.
  - Task 13's viewer command needs `-arm single -seed S` and `-results <dir>/single`, as in the [review](../../reviews/2026-12-17-four-seasons.md#5-watch-a-year).
- [x] 2026-12-17 · Task 13 release runs at `a2085b8`. `verify-seasons` exited zero with 10 of 10 criteria on seeds 20261207, 20261208, 20261211, 20261219 and 20261220, and a second recording of 20261207 matched at all 181 checkpoints. Then held-out seed 20261231 ran once and also passed 10 of 10. Nothing was retuned. One 60-day `island-seasons` year recorded for viewing. [Release evidence](../evidence/2026-12-17-w2-1/release.md) · [review](../../reviews/2026-12-17-four-seasons.md)
- [x] 2026-12-17 · Task 13 checks at `a2085b8` on a disposable PostgreSQL 18.7 cluster with `SYMBIOS_TEST_DATABASE_REQUIRED=1`: `make ci` exit 0 (267 s; Postgres tests ran; 568 contract, 63 Mind and 627 web tests; smoke passed; eight unchanged Go packages from the test cache), `make race` exit 0 (186 s), `make smoke` exit 0 (137 s, 51 checks, no OpenAI key) and the wiki build exit 0.
- [x] 2026-12-17 · Jérôme approved a year of seasons in the private viewer: "Looks good !" ([review](../../reviews/2026-12-17-four-seasons.md#6-jérômes-viewer-decision)). Merging needs his separate approval, and the [rulings](../../reviews/2026-12-17-four-seasons.md#7-rulings-jérôme-signed-off) await his sign-off.
- [x] 2026-12-17 · Final-review fix wave. `d0a512a` stamps each `snow_cover_changed` seq as the block summary's revision. `dde3d67` hashes each plant's bare flag in the format 3 fingerprint, which moves the island's opening fingerprint to `7151226c4d8ae6a6`. The review record lists the rulings that need Jérôme's sign-off. All six seasons runs, the W6 trip, the crops walk, the island weather year and the island preview were recorded again at `dde3d67`, with the same events and criterion files. [Release evidence](../evidence/2026-12-17-w2-1/release.md)
- [x] 2026-12-17 · Final whole-branch review on opus: 0 Critical, 2 Important and 8 Minor findings, with Minor 8 (the rulings list) raised to Important. The fix wave above closed all three, and a scoped opus re-review found nothing new. [Review record](../../reviews/2026-12-17-four-seasons.md)
- [x] 2026-12-17 · Jérôme signed off the execution rulings ("Yes that's good") and asked for the last known issues to be fixed, the docs and wiki updated and the branch merged and pushed to `main`.
- [x] 2026-12-18 · Cleanup passes. A (`b7d1fb5`, `d18f638`, `ef8703e`, reviewed on opus, then A2 `e994245`) hardened winter checkpoints and ice footing, showed snow on frozen ponds, paused a dormant plant's flood clock and added the missing winter tests. Its runoff hold on frozen pools flooded the lab and was reverted by ruling. B (`eeb00d1`) tints only the snow the kernel covers and whitens snowy ice. C (`57dc1bf`) hardened `verify-seasons`. [Cleanup](../../reviews/2026-12-17-four-seasons.md#8-cleanup-after-the-sign-off)
- [x] 2026-12-18 · Re-verified at `e994245`. `verify-seasons` exited zero with 10 of 10 criteria on the five gate seeds, the repeat of 20261207 matched at all 181 checkpoints, and held-out seed 20261231 ran once and passed 10 of 10. Every criterion figure equals the `dde3d67` recordings. The installed island is unchanged: the same weather CSV, crops walk and W6 trip. [Release evidence](../evidence/2026-12-17-w2-1/release.md) · [island](../evidence/2026-12-17-w2-1/island.md)
