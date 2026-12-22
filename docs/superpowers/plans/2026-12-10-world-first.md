# World-first plan — a living world before the creature mind

**Status · 21 December 2026. The world-first phases are complete.** Jérôme closed [W4](#w4--vegetation-lifecycle-one-species-first) on 21 December with its gate narrowed to the installed island. Jérôme ruled the basins map unworkable; it stays a standalone experiment. This plan puts the creature and mind phase next. Its scope is not decided yet; known entry work is in [§1.2](#12-architecture-follow-ups-from-the-december-11-review) and [§5](#5-deferred-to-the-creature-and-mind-phase-and-hooks-to-leave-now). [W2.1 · Four seasons](#w21--four-seasons) and the [island redesign (W2.2)](#w22--island-redesign) are complete: Jérôme approved the island's look, gate and merge on 19 December. [W7](2026-12-20-world-7-lab.md) passed [release review](../../reviews/2026-12-20-world-lab.md#release-review) after [179 runs](../../reviews/2026-12-20-world-lab.md#unrestricted-run). W0 through [W3.1](2026-12-12-world-3-1-foundation.md#final-review-and-verification), [W5](2026-12-14-world-5-geology.md#whole-branch-review) and [W6](../../reviews/2026-12-15-workshop.md) passed their phase checks. One [workshop trip](../evidence/2026-12-15-w6/trip.md) demonstrated all fourteen chains on the installed island. [Post-W6 corrections](2026-12-16-post-w6-fixes.md) closed the review findings. Use a fresh store for [protocol 9.3.0 and checkpoint 19](../../adr/0024-world-lab.md).

The W4 implementation, W4.1 and the [repository review](../../reviews/2026-12-13-repository-review.md) are on `main`. The ecological gate stayed open through [Freeze 2](2026-12-12-world-4-calibration.md#freeze-2-basins), the [nutrient study](../../reviews/2026-12-13-nutrients.md) and the [five-climate comparison](../../reviews/2026-12-14-ground-comparison.md) and W7, until Jérôme narrowed it to the island on 21 December. The [ledger](#8-ledger) records the drainage studies. World Lab supports [private experiments in 3D](../../wiki/lab.md). Jérôme approved the world-first direction on 10 December 2026.

> **For agentic workers:** this plan is an approved direction document, not an execution plan. Do not implement a phase from it directly: each phase W1-W7 first becomes its own execution plan in the style of plans 1-5 (spec, tasks with checkboxes, gate, ledger), run in task order with a fresh implementer per task. A task reviewer goes only to the tasks where a bug would stay silent (simulation core, merges and splits, incremental viewer state), not to schema, wiring or gate tasks. Every phase ends with a whole-branch review. No Fable agents. Every phase ends with `make test` and `make smoke` green. Phases that touch the store also run `make db-test` against a local Postgres.

**Sources** — `docs/architecture.md` §2, §4, §12; `docs/brainstorming/Symbios Cognitive Architecture and Emergent Intelligence.md`; `docs/brainstorming/Symbios Core Architecture and Agent Implementation Plan.md`; `docs/brainstorming/Symbios Universe Engine Ecology and World Lab.md`; `docs/superpowers/plans/2026-12-08-block-world-roadmap.md`; `docs/superpowers/plans/2026-12-10-block-world-5-water.md`; `docs/adr/0012-block-world.md`; `docs/adr/0011-shared-island-terrain.md`; `docs/adr/0004-action-lifecycle-and-determinism.md`; `worlds/island/manifest.json`; `worlds/island/entities.json`.

**Running today.** Production, replay and World Lab advance the same Go systems. Weather, soil and vegetation run every 3,000 ticks. Rain and liquids run every five. Resources, workshop and actions run in that order every tick. File and PostgreSQL stores recover checkpoints and replay the event log. Memory is ephemeral. The scripted creature has [fifteen world actions](../../wiki/actions.md). Production does not call `MindClient.Decide`.

## 1. Goal and ordering principle

**Goal** — Finish the world first, so it is complete, expansible, and gives creatures a lot of options, challenges, and things to do. The world must be living even without creatures in it: seasons, climate, vegetation, water, and soil that change on their own. Then, and only then, attack the creature and its mind.

**Ordering principle** — Living without creatures first (clock, water, climate, soil, vegetation), then resource depth, then crafting and combination depth. Do not start the mind scheduler until the world gates below are green. Each phase builds on the real interfaces of the previous one, not on guessed ones.

**Creative-first direction (agreed 2026-12-09)** — The world shows how an intelligence chooses to live and create, not whether it survives a demanding simulation. No scripted career, no survival challenge, no permanent death in Genesis. Humans are visitors only. Experiments run in isolated headless World Lab worlds, never in the live world.

### 1.1 What the mind will need later, and what the world must not do now

The mind background, from the cognitive architecture docs, so the world plan does not contradict it:

- Decision levels. Current Genesis baseline is 3 levels: deterministic survival and routine policy, deliberation with an inexpensive model, and occasional reflective reasoning with a more capable model, on sleep or a meaningful milestone. The future design expands this to 5 levels: L0 native programmatic reasoning, L1 acquired programmatic reasoning, L2 semantic decisions, L3 small inexpensive LLM, L4 large expensive LLM. Levels describe cost, generality, and typical use, not rigid steps every decision must traverse.
- The LLM is not the creature. It is a reasoning resource available to a persistent mind. An older creature should solve familiar problems more effectively and cheaply than a newborn using the same underlying models. Intelligence should accumulate through experience rather than repeatedly purchasing intelligence from a language model.
- Learning turns expensive episodes into validated skills, rules, and reasoning mechanisms: unfamiliar problem, hypothesis, test in bounded conditions, observe real outcomes, extract a reusable rule or skill, validate against varied and held-out cases, then a versioned personal reasoning library. States are candidate, experimental, validated, deprecated, revoked. Do not execute arbitrary model-generated Go or JavaScript in the main process.
- Specialization is emergent, not assigned. No hardcoded classes, roles, or careers. One individual might become a sculptor, a gardener, an inventor, or an explorer because of its history, skills, beliefs, and competence, not because the world assigned it a role.
- Communication is explicit, with provenance. An explorer can share a map, a builder can teach bridge construction, a gardener can describe crop conditions. The recipient receives testimony, an artifact, or a demonstration and may learn, practice, test, disagree, or adapt it. Do not silently copy the sender's full memory or grant its privileges.
- Adaptation means belief revision (contradictions revise, they do not silently overwrite), a fallible spatial model kept separate from ground truth, capability discovery (existence, perceptibility, knowledge, competence, and authorization are five different things), and a persistent goal graph that can be suspended, resumed, abandoned, and reconsidered without being reset on every model call.

**World rule that follows from this:** the world must expose perceptible affordances, bounded observations, typed events, and outcomes. It must not leak hidden ecological formulas, undiscovered recipes, omniscient maps, or optimal unexplored routes through prompts, action definitions, validation messages, or context retrieval. A creature's knowledge of a material, a recipe, a place, or a capability must be discoverable and learnable, not granted by a world dump.

### 1.2 Architecture follow-ups from the December 11 review

| When | Work and evidence |
| --- | --- |
| Implemented · perception | **Sight through solid blocks.** [Observation](../../../internal/world/observe.go) checks visibility for entities, scenery, nearby blocks and nearest materials. [Sight rays](../../../internal/world/sight.go) account for intervening solid blocks. [PR #1](https://github.com/Neofox/symbios/pull/1) also bounded resource and growth details. |
| After W1, before keeping a long-lived island | **Recover the bundle a save needs.** Restore checks the bundle ID. Preserve the exact bundle for a retained save and select it by that ID. Checkpoint on island A, install bundle B, then reopen A with its compatible runtime and recover the recorded hash. Moving A onto new rules or a new protocol needs a separate migration decision. W2 keeps the W1 store and starts its format 9 world in a fresh store. [W2 decisions](2026-12-11-world-2-weather.md#w2-decisions) **Deprioritized on 14 December 2026.** Jérôme: the project is a work in progress with no backward compatibility, so every law, format or bundle change simply starts a fresh store. Revisit only before keeping a long-lived island. |
| Closed · 15 December 2026 | **Compact checkpoints.** In the [format 14 study](2026-12-15-checkpoint-15.md#design), soil patches took 7.4–10.2 MB and repeated names accounted for 60–76% of all bytes. [Checkpoint 15](2026-12-15-checkpoint-15.md) compresses the field and plant records along with the other sections. On the [same island over 3,600 ticks](../evidence/2026-12-15-checkpoint-15/stores.md), the last checkpoint shrank from 11,345,846 to 80,319 bytes. At the default cadence the mean time for a tick with a checkpoint fell from 47.33 to 15.59 ms. State hashes matched across formats. |
| Closed · 23 December 2026, protocol 9.5.0 | **Align the draft scenery ID.** A draft now accepts every ID the world can give a plant. [decision-draft.schema.json](../../../contracts/v1/decision-draft.schema.json) accepts only `^scn_[0-9]{6}$`. [SceneryId in common.schema.json](../../../contracts/v1/common.schema.json) allows 7–15 digits above 999999. A recruit such as `scn_1000000` can exist in the world but cannot be named by a strict draft. [Review evidence](../../reviews/2026-12-13-repository-review.md#subsystems-architectural-boundaries-and-gaps) |
| Open · before vision above 18 m | **Align vision range with observed water counts.** [world-manifest.schema.json](../../../contracts/v1/world-manifest.schema.json) allows `visionRangeMeters` up to 200. [observation.schema.json](../../../contracts/v1/observation.schema.json) caps `cellsInRange` at 5,329, a 73 × 73 window, about 18 m. An earlier 200 m probe counted 97,136 sea cells. Never clip a true count. [Review evidence](../../reviews/2026-12-13-repository-review.md#subsystems-architectural-boundaries-and-gaps) |
| Open · before paid scheduling | **Persist the reservation price basis.** [`Ledger.Settle`](../../../internal/budget/ledger.go) checks only that the per-attempt ceiling still equals the reserved bound. Two price tables with equal ceilings and different rates pass. Record the exact rate snapshot with the reservation. |
| Open · before paid scheduling | **Wire the budget ledger.** [`cmd/runtime`](../../../cmd/runtime/main.go) builds the ledger and passes it to the admin API for status only. No production code calls `Reserve`, `Settle` or `ExpireOpen`. The periodic and startup `ExpireOpen` that [ADR 0007](../../adr/0007-credit-aware-usage-ledger.md) requires does not run. |
| W2, measured | At 100,000 ticks the file store sustained 468 ticks/s with 10,000 periodic checkpoints. The bounded runner sustained 308,303 ticks/s with identical events and end state. Its two-year run took 254.061 s on the M1 Max. [Measurements and retention](2026-12-11-world-2-weather.md#why-world-lab-streams) |
| Before enabling the mind scheduler | **Recover a retried decision.** Persist the status and completed result under the decision request ID. With a mock provider, retry concurrently, lose the response, and restart the worker. A completed request should return its recorded result with one provider call and one settlement. Also exercise a crash after dispatch but before recording the result and define how to recover an unknown outcome without automatically spending twice. |
| Creature phase, when projects persist | **Verify authorship and continuity.** Give the creature general building primitives and let it choose what to make. Interrupt the project, restore it on another simulated day, and inspect the artifact and action history for evidence that the creature recognized its work and chose to resume, revise, or abandon it. This exercises the [cognitive acceptance criteria](<../../brainstorming/Symbios Cognitive Architecture and Emergent Intelligence.md#18-acceptance-criteria-and-experiments>). |

## 2. Phases W0-W7

### W0 — Finish plan 5 water, tasks 3-12

**Goal** — Water actually flows, deterministically, under the already approved 3.0.0 contracts.

**Systems** — Liquid system I and II at 2 Hz (every 5 ticks); derived liquid index (cell to body, per-body layer counts, chunks and lips, top liquid per column); one batched cell writer that keeps navigation pages, wet bits, and the index in step; spill law, spread and drain, lips, falls, merges, splits via pending seeds (at most 64); build-into-liquid and splits; lake-breach wiring; `Observation.water` filled. W0 reserved an input hook for rain. W3.1 retired that hook.

**Tasks** — W0 is plan 5 itself: `docs/superpowers/plans/2026-12-10-block-world-5-water.md`, tasks 1-12, tracked in its own ledger. This plan does not restate them.

- [x] Tasks 1-5: contracts 3.0.0, codec, liquid index, batched cell writes, liquid system I (spill, rain inputs, ledger, checkpoint v7)
- [x] Task 6: spread, drain, falls, merges
- [x] Task 7: build into liquid, splits with pending seeds, a second test liquid (the generic core)
- [x] Task 8: lake breach and production wiring
- [x] Task 9: `Observation.water` (at most 8 bodies in sight, deterministic order). The mind prompt line (plan 5 O2) is dropped: the mind waits (§5.1).
- [x] Tasks 10-11: viewer labels, surfaces in place, fall particles, wet ground
- [x] Task 12: breach gate (stream, captures, live viewers, smoke, docs)
- [x] Final whole-branch review, one fix wave, and a behaviour-preserving cleanup and refactor step (2026-12-10). W0 completed.

**Materials unlocked** — None new. Water becomes a usable, visible, finite resource instead of frozen geometry. Wet ground becomes real state.

**Creature options unlocked** — Finite pools can supply a drink through W6’s water actions. Wet and dry ground constrain movement and construction. Breaches and falls produce observable changes.

**Contracts and version impact** — None new if tasks 1-2 are already in 3.0.0. Checkpoint moves to v7 as specified in plan 5. That is a breaking save change (old checkpoints refused), not a protocol break if no schema changes.

**Determinism and perf risks** — Fixed cell-visit budget per tick, so machine speed cannot change which tick publishes a split. Checkpointing mid-drain and mid-edit. The sea (271,220 cells) must never be scanned per event. Chunk-boundary dams. A stamp failure after `Append` leaves tick events in the log for a world never installed.

**Gate** — Plan 5 task-12 breach gate green, plus a conservation ledger check over a long run (finite volume accounted to the litre) and a determinism replay (same seed, same hash at same tick).

### W1 — Durable world and multi-rate kernel (Wave 1B, kernel extraction)

**Goal** — A long run survives restart, and systems run at their own cadences without breaking determinism.

**Systems** — Durable event log and checkpoint save and load in `cmd/runtime` (Wave 1B). Multi-rate kernel, built on the `Scheduled` interface plan 5 task 5 added in `internal/world/step.go` (a system declares its cadence and its dirty chunks), not on a new registry, from `docs/architecture.md:12` and Universe Engine §B: 10 Hz movement, 1 Hz bio and ecology, 2 Hz water, plus celestial and light, weather and climate, soil and fields, vegetation and growth, decomposition and populations. Each system declares cadence, phase and order, read and write sets, dependencies, and emitted events. Checkpoint must capture clock, RNG state, system phases and next-due ticks, universe and law versions, pending actions, active fields, and the durable cursor.

**Tasks** — Execution plan: [W1 durable world and multi-rate kernel](2026-12-11-world-1-durable-kernel.md), approved 2026-12-11.

- [x] Durable event log (Postgres and file parity) and checkpoint save and load (W1 Tasks 2, 4, 6, 7, 8: one commit per tick, checkpoint v8, `SYMBIOS_STORE`)
- [x] Multi-rate kernel: system registry, fixed order, per-system cadence and phase (W1 Task 1: `world.Kernel` over `Scheduled`)
- [x] Restart into a new epoch: restore, replay to the same hash (W1 Tasks 5 and 9: `TestBreachRestartMidDrain` on the file store and Postgres; two headed viewers converge after a restart mid-drain)
- [x] `make db-test` passed on PostgreSQL in the final W1 PR run, alongside `make test` and `make smoke`. [W1 CI](https://github.com/Neofox/symbios/actions/runs/48712136317/job/149737795526)

**Materials unlocked** — None directly. This unlocks time. Without it, seasons and ecology cannot be tested over multi-year runs.

**Creature options unlocked** — None directly. It unlocks a world that is still there tomorrow.

**Contracts and version impact** — `world-snapshot` and checkpoint version bump (v7 from W0, then v8 if fields are added). A save-format bump is breaking for old saves by design (`RestoreCheckpoint` refuses other versions). Do not bump the protocol version for a save-only change unless a schema changes.

**Determinism and perf risks** — Checkpoint-then-flow ordering. Mid-system checkpoint capture. Postgres versus file checkpoint parity. Replay determinism after restore (RNG state, pending split seeds, liquid inputs).

**Gate** — Stop the runtime mid-run, restart into a new epoch, replay to the same hash. Two viewers agree after restart. `make db-test` in CI.

### W2 — Celestial clock, seasons, climate, weather

**Goal** — The world has a day, a year, and weather that actually does something, with no creatures present.

Protocol 4.1.0 and checkpoint format 9 deliver four-region weather. Two creature-free 60-day years completed on the installed island. [W2 weather gate, CLI and measurements](2026-12-11-world-2-weather.md#two-year-weather-gate)

**Systems** — Celestial clock: sun and moon, axial tilt, latitude, day length, daylight curve, cloud cover to surface light. Season as a recurring condition derived from calendar plus climate, not four hardcoded themes. Seeded deterministic weather: regional temperature, humidity, precipitation, and wind conditioned on celestial forcing. Weather state and RNG persisted, so storms do not reroll on restart. W2 used `SetLiquidInputs`. Since W3.1, rain enters the fields directly. Prioritise rain, light, and temperature before snow, ice, and circulation, per Universe Engine §6.2.

**Tasks**

- [x] Celestial clock and daylight curve, persisted
- [x] Season as a field-derived condition (calendar plus climate)
- [x] Seeded deterministic weather, persisted RNG and state
- [x] Account for rain in litres (W2 used the retired input hook)
- [x] Accelerated lab clock (see §6, decision 1)
- [x] `environment` variables populated for real (temperature, humidity, precipitation, wind, season, daylight, cloud cover, with provenance and freshness)

**Materials unlocked** — Liquid rain supplies existing finite water bodies. Soil moisture, mud, puddles and runoff belong to W3. Snow, ice and phase changes await a cold-weather task.

**Creature observations** — Each creature receives light, air temperature, humidity, precipitation, cloud, wind and the rolling condition in its own quadrant. Shelter effects, scarcity and plans based on weather belong to later phases.

**Contracts and version impact** — Protocol 4.1.0 adds regional environment values and manifest climate parameters. World snapshots and deltas sample the installed spawn quadrant. Creature observations sample the creature's position. [ADR 0013](../../adr/0013-regional-weather-contract.md)

**Determinism and perf risks** — Weather RNG must be seeded and persisted. Per-tick cost of field updates: use coarse and sparse fields, not per-block updates. Season length versus testability: a 60-day year at 12 real hours per simulated day is untestable in real time, so the kernel needs an accelerated lab clock. Do not leak the weather formula to the mind, only perceptible values.

**Rain reaches bodies only until W3.** Plan 5 R1 adds rain to the finite water bodies under the rain area; rain on dry ground adds nothing and the sea gains nothing. Runoff, soil absorption and puddles on dry ground are W3. W2's rain gate is therefore measured over bodies.

**Split search under steady rain.** Liquid law 2 completes both the volume-only dam split and the split beside cells that rain fills. An opened dam reconnects the two components. Mid-search restore reproduces subsequent edits. [W2 dam regressions](2026-12-11-world-2-weather.md#reproducible-dam-experiment)

**Gate** — Headless multi-year run (accelerated) showing distinct seasons, rain events over bodies that add accounted litres, temperature and light curves that match the celestial model, and no reroll after restart. This is the Universe Engine §17 acceptance slice, minus vegetation (W4).

### W2.1 — Four seasons

**Goal** — Four real seasons on the 60-day year: spring (days 0–14), a dry, hot summer (15–29), a wet autumn (30–44) and a cold, snowy winter (45–59). The ecology then follows the year: some plants die in winter, and spring restores them. [Design](../specs/2026-12-17-world-2-1-four-seasons-design.md)

**Why now** — The island homeostasis pass failed after six candidates (branch `island-homeostasis`). Its water spike found the island's summer to be a net wet season, with rain about three times evaporation plus uptake. The root zone stays saturated whatever the terrain, and weather v1 never freezes. Jérôme chose to build the climate first and then redesign the island on it.

**Systems** — Weather law 2 aims temperature and humidity at a yearly curve from manifest data, with the temperature lagging the sun and humidity peaking in autumn. Rain becomes snow at or below 0 °C. A snowpack per bed melts into surface film, and snow insulates the soil. Frozen ground takes in no water. Finite pools freeze as a whole-body state that stops evaporation and carries the creature, while water still flows beneath. Perennials go dormant in the cold. Deciduous trees drop their leaves and cast bare-crown shade. The mushroom grows without light. Seasons still emerge from fields ([decision 6.2](#62-season-length-and-how-many-seasons)), and plants never respond to a season name.

**Tasks**

- [x] Weather law 2: climate curve in the manifest; the installed island reproduces law 1 to the bit
- [x] Snow: snowfall, snowpack per bed, melt, insulation, and snow in the water budget
- [x] Frozen ground in the soil law
- [x] Ice on finite pools, walkable while frozen
- [x] Dormancy, leaf drop and the light-independent mushroom in the vegetation law
- [x] Viewer: snow cover, snowfall, ice and bare broadleaf trees
- [x] `worlds/seasonlab`, the `seasons` and `island-seasons` lab cases and `verify-seasons`
- [x] No-trap check (no column without a downhill path to the sea, every outlet at least 0.5 m below its banks), reused by the island redesign
- [x] Species values with a recorded cause in `seasonlab`: seed life of 90 days for annuals and the mushroom

**Approach** — B: prove it in the World Lab. The installed island keeps today's climate values, so nothing on it behaves differently, until the island redesign installs the new climate with new terrain.

**Contracts and version impact** — Weather 2, rain 3, soil 5, liquids 9, vegetation 4, checkpoint 18 and a protocol bump. ADR 0022. Fresh store.

**Gate** — `verify-seasons` passes on five climates over three years, and the held-out climate is reported. The installed island's one-year weather CSV matches main byte for byte, and all fourteen W6 chains re-record with the same results. Jérôme approves a year of seasons in the private viewer.

**Result** — [ADR 0022](../../adr/0022-four-seasons.md). `verify-seasons` exited zero on all five gate climates over three years and on the held-out climate, run once at the end ([review](../../reviews/2026-12-17-four-seasons.md)). The island's weather CSV matched `main` byte for byte and all fourteen W6 chains re-recorded ([evidence](../evidence/2026-12-17-w2-1/island.md)). Jérôme approved the viewer look and signed off the execution rulings on 17 December 2026. The final whole-branch review found three Important issues, all fixed, and its re-review was clean. Three cleanup passes then fixed the known minors, and every run was recorded again at `e994245` with the same figures ([cleanup](../../reviews/2026-12-17-four-seasons.md#8-cleanup-after-the-sign-off)). W2.1 is complete. The island redesign is next.

### W2.2 — Island redesign

**Goal** — A pleasant habitat for every species, varied to look at and complete for the creature: every species lives through each year, spring repairs winter's losses, and the ground's shape and makeup handle the water with very little flooding. [Design](../specs/2026-12-17-island-redesign-design.md) · [Plan and ledger](2026-12-17-island-redesign.md)

**Why now** — The installed island failed both standards. Under its own climate 6 of 13 species died out on all five test climates. Under the four-season preview every annual and the mushroom were gone by day 40. It had 884 trapped columns and 6 trapped pools, and the meadow beside spawn flooded for good.

**Systems** — Same places, new shapes, no traps, every slope draining, the seasons lab's climate and species, the plum and a 125 mm spill head. The first gate showed that shape alone could not hold the 60-day year's rain, so three water rules were added: baseflow and the runoff router fix (soil law 6), transpiration (vegetation law 5) and land sheets that pour with no spill head (liquids law 10).

**Tasks**

- [x] Terrain, sites, soils, habitats and the opening, drafted in a spike and imported; a build check for traps
- [x] `verify-island` and the `island` lab case
- [x] Every island pin, example script, the W6 trip and the crops walk re-recorded
- [x] Baseflow, transpiration, land sheets and the router fix, with the W2.1 finite-water check on year means
- [x] The gate on five climates, with a repeat
- [x] The held-out climate, run once
- [x] Jérôme approves the look, the gate and the merge (19 December 2026)

**Contracts and version impact** — Soil 6, liquids 10, vegetation 5, checkpoint 19 and protocol 9.2.0 (two water-budget flows). ADR 0023. Fresh store.

**Gate** — `verify-island` passes its eight criteria on five climates over three years: build, climate, species (including perennial adults), spring (including spread), winter, flooding, stocks and repeat. The held-out climate is reported. All fourteen W6 chains verify. Jérôme approves the look, the gate and the merge.

**Result** — [ADR 0023](../../adr/0023-island-redesign.md). Candidate 3 (`82f0cff`) passed `verify-island` on all five gate climates, and a second recording of 20261207 matched all 181 checkpoints ([gate](../evidence/2026-12-18-island/gate.md), [review](../../reviews/2026-12-18-island-redesign.md)). At most 2 of 157,512 counted beds flooded. Summer drying is reported, not gated: in each climate's driest region 14.9–19.4% of open bed-days are dry at noon, against W2.1's 5%, mostly on the upper beds of stepped patches. All fourteen W6 chains verify on a re-scouted route of 298 commands that now ends on day 16.7. The held-out climate 20261231, run once at the end, also passed 8 of 8 ([gate](../evidence/2026-12-18-island/gate.md#held-out-climate-20261231)).

### W3 — Soil, fields, and hydrology coupling

**Goal** — Ground that remembers water, heat, and nutrients, and water that goes somewhere other than a pool.

**Completed 12 December 2026.** Independent whole-branch review approved the implementation through `d4deb76` after five fixes. The ten controlled trials and both fresh 51,840,000-tick single-arm runs passed. Island finished with 6,974,164 L over 39,359 m² and basins with 280,812 L over 276.5 m². Both closed to zero mL, remaining µL and nutrient units. The legal channel dig increased downstream carrot condition from 460‰ to 687‰. The private 3D film and plant readings matched Go. CI, file recovery, disposable PostgreSQL recovery and the production web build passed. [Release ledger](2026-12-11-world-3-soil-and-hydrology.md#final-release-review-and-repeat-experiments) · [Post-review measurements](2026-12-11-world-3-calibration.md#post-review-release-measurements)

**Systems** — Coarse and sparse fields, separate from solid occupancy: soil moisture, temperature, nutrients, light, water depth, later wind. Rain adds accounted water. Runoff guided by terrain. Soil absorbs and releases water. Evaporation removes surface and soil water. Plants consume it. Saturation can pool and flood.

**Contact and soil moisture.** A wettable block has the contact bit while a face touches wetting liquid. A bank loses that bit when the water recedes. The soil field can retain moisture and supply roots after contact ends. [Block-world decision](../../adr/0012-block-world.md)

**Tasks**

- [x] Field store: soil moisture, temperature, nutrients, light, water depth (coarse, sparse)
- [x] Rain, runoff, absorption, evaporation, plant consumption, pooling and flooding, all ledgered
- [x] Wetness ruling recorded as an amendment to the spec and ADR 0012
- [x] Rain pulse experiment in World Lab (see W7)

**Soil profiles.** The [Field garden](../../../worlds/fieldlab/manifest.json) includes loam, peat, gravel and compost. The [installed island](../../../worlds/island/manifest.json) assigns water and nutrient properties to its own surfaces.

**Creature options.** A dig can irrigate downstream soil through ordinary flow and absorption. Visible ground conditions can inform building choices. W6 lets a script choose where to sow and irrigate.

**Contracts and versions** — W3 moved from protocol 4.1.0, checkpoint format 9 and liquid law 2 to protocol 4.2.0, format 10 and liquid law 3. Go persists field state. Exact readings use private World Lab frames. The creature receives bounded visible ground and plant condition bands. Start W3 with fresh durable storage. Recovery validates the saved bundle, protocol and law schedule. A W2 save needs its matching runtime and bundle.

**Determinism and perf risks** — Field resolution versus perf (sparse and coarse, not per fine voxel). Evaporation and rain accounting must stay in the conservation ledger. Soil moisture must not become a hidden global the mind can query omnisciently.

**Gate** — Rain pulse experiment: rain, runoff, soil moisture rises, a pool forms in a hollow, evaporation drains it, all ledgered. A dug channel measurably wets downstream soil.

### W3.1 — One world foundation

[W3.1](2026-12-12-world-3-1-foundation.md#ledger) supersedes the earlier optional climate and soil rules. Protocol 5.0.0 requires both in all worlds. Rain enters the fields once. Explicit liquid sources remain separate. Runtime, replay and private experiments advance through the same scheduled kernel. The private viewer uses only the field socket. Keep W2 and W3 saves with their original runtimes and bundles and start 5.0.0 with empty storage. [ADR 0014](../../adr/0014-complete-worlds.md)

**Gate passed on 12 December 2026.** With liquid law 4 and rain law 2, all 96 CSVs and 24 event digests matched W3 across the controlled cases and two years in the alternate basins. The installed island matched through a 60,000-tick sample. The private viewer and both durable stores passed. The W2 and W3 measurements above describe their original versions. [Final checks](2026-12-12-world-3-1-foundation.md#final-review-and-verification)

### W4 — Vegetation lifecycle, one species first

**Closed · 21 December 2026.** Jérôme narrowed the gate to the installed island and closed W4. Under the current laws the [W7 suite](../../reviews/2026-12-20-world-lab.md#unrestricted-run) passed the lineage, grove and island forest runs; the island forest passed succession and establishment on two climates and an exact repeat. The basins map never passed. Its closed valleys flood and drowned the lower trees before they seeded in a [14 December study](../../reviews/2026-12-14-basins.md) on older laws; nobody rechecked the cause on the current ones. Jérôme ruled that the map cannot work, so `forest-basins` stays a standalone experiment outside the gate and the W7 full suite. This drops the second landscape after it failed: the forest is now proven only on the terrain it was tuned on, with no held-out climate for the island forest check. The original record follows.

**Release open · 13 December 2026.** Jérôme selected [natural colonization with competition](../specs/2026-12-12-world-4-vegetation-design.md). The [implementation and release review](2026-12-12-world-4-vegetation.md#release-decision) concluded with the original criteria intact. The six implementation tasks below have direct evidence. The [first release trials](2026-12-12-world-4-calibration.md#island-release-runs) failed on the island. The [second set](2026-12-12-world-4-calibration.md#freeze-2-basins) missed the basin establishment and succession requirements. The [integrated verifier](../../../cmd/worldlab/vegetation_verify_gates.go) now reports both failures together. In the 25 diagnostic runs, seven of the nine establishment failures coincided with failed succession.

**Goal** — Plants that live, grow, reproduce, and die without any creature touching them.

**Systems.** Species profiles govern germination, growth, reproduction, dispersal, death and nutrient return. A cleared grove can recover from viable seeds already in the ground or from nearby parents. [ADR 0015](../../adr/0015-vegetation.md) records how individual fine-voxel plants keep stable scenery IDs and how public changes enter the world fingerprint.

**Tasks**

- [x] Species definition format in the manifest and bundle
- [x] [One complete lifecycle](2026-12-12-world-4-calibration.md#freeze-2-controls) from seed through decomposition. A carrot produced a fertile child on another bed.
- [x] Birch needs at least 80‰ light and shrub 200‰. Under the same incident light a shaded birch received 193‰ effective light against 421‰ in the open. Only shrub met the [basin requirement](2026-12-12-world-4-calibration.md#freeze-2-basins) for established offspring at both year ends.
- [x] The isolated bank and nearby parents each repopulated a cleared grove. The control without either source had no recruits. Decomposing carrot litter returned nutrients to soil.
- [x] [ADR 0015](../../adr/0015-vegetation.md) keeps individual fine-voxel plants on the 0.5 m block grid.
- [x] The public fingerprint covers mutable scenery and visible plant state alongside chunks and water.

**Materials unlocked** — Seeds per species (`seed.oak`, `seed.apple`, `seed.berry`, `seed.flax`, `seed.wheat`), saplings, bark, sap and resin, fibre (`material.flax_fibre`), fruit (`food.plum`, `food.nut`), mushrooms, herbs (`material.herb`). The carrot sprout (`ent_000031`) now starts with 0.25 progress and explicit opening age. Its former future planting tick is gone.

**Creature interactions.** Scenery gather and clear actions respond to maturity and stock. All 21 [finite product trials](2026-12-12-world-4-calibration.md#freeze-2-controls) credited the expected inventory. W5 covers generic entity gathering. W6 covers creature planting and watering. W4 plants disperse seeds independently of the creature.

**Contracts and versions.** W4 used checkpoint 11. [W4.1](2026-12-13-world-4-1-nutrients.md) requires checkpoint 12 for fractional nutrient turnover. The [drainage correction](2026-12-13-nutrient-transport.md) advanced the liquid law from 4 to 5, [outlet ranking](../../reviews/2026-12-13-water.md) to 6 and [shared spill capacity](../../reviews/2026-12-13-shallow.md) to 7. [ADR 0016](../../adr/0016-w4-review-corrections.md) then moved liquids to law 8, soil to law 4 and the checkpoint to format 13. Both use protocol 6.0.0 and block format 2. The public fingerprint includes mutable scenery and visible plant state. The private lab can explain resource competition while creatures see only local cues and obtainable products. Start with a fresh store at the upgrade.

**Determinism and performance.** Plants advance at the soil cadence using local conditions and deterministic dispersal. Reversing IDs reproduced the same scarce-resource splits in the controlled trials. The [calibration record](2026-12-12-world-4-calibration.md) compares work as the population and map grow.

**Gate** — Headless multi-year run with no creatures showing germination, growth, seeding, dispersal, death, decomposition, and succession. A cleared grove regrows on a plausible timescale. Biomass and diversity charts are non-degenerate (not a monoculture, not extinction).

**Gate as closed · 21 December 2026** — The same criteria on the installed island (`forest-island`), with the `lineage` and `grove` controls. The basins forest no longer counts.

### W5 — Resource depth and geology (materials as a system, not a list)

**14 December 2026 · [Approved design](../specs/2026-12-14-world-5-geology-design.md) · [Execution plan](2026-12-14-world-5-geology.md).** The [integration record](../../reviews/2026-12-14-geology.md) pins the settings used in the [five-climate comparison](../../reviews/2026-12-14-ground-comparison.md). All 30 runs matched their repeats. None passed the full forest check. W4 acceptance remains open.

**Goal** — The island has places worth going to, and digging in the right place matters.

**Systems** — The Go build generates finite veins in the opening blocks. Digging requires a visible face and the admitted material. Named plants own their crops, finite props consume a use and only explicitly renewable non-plant nodes regenerate on the simulation clock.

**Tasks**

- [x] Seeded, finite mineral veins
- [x] Subsoil layers in the block volume
- [x] Entity gathering, including a private renewable driftwood source
- [x] Defer erosion and deposition. Moving beds must preserve support, water, nutrients, occupancy and durable history.
- [x] Compare intact layers and matched cuts into peat and gravel over three years.
- [x] Complete [whole-branch review](2026-12-14-world-5-geology.md#whole-branch-review) and verify the distance correction at `271d583`.

**Lava (deferred).** Plan 5's liquid core is generic: a liquid is a `BlockMaterial` with `liquid` rules (`minDepthMm`, `spillHeadMm`, `lipLitersPerTick`, `stepTicks`, `wets`), and plan 5 task 7 proves it with a second test liquid. Lava, if wanted, is a new material with its own rules (slower `stepTicks`, `wets` false) and its own look in `LIQUID_LOOKS`; contact with water (cooling to stone) would be a new rule, decided then.

**Materials unlocked** — Gravel, limestone, granite, sandstone, salt, sulfur, coal, metal ore (iron ore as a distinct ore, not generic `block.ore`), gemstone (rare, decorative only, no functional use, to test whether the mind invents a use). Clay variants and peat.

**Creature options unlocked** — Prospecting, quarrying and choosing between depleting a vein and travelling further. The [prospect replay](../../reviews/2026-12-14-geology.md#prospect-on-the-crop-island--15-december-2026) still reaches the same targets on the crop island.

**Contracts and version impact** — W4 already supplies species, nearest materials and visible resource fill. W5 adds geology and supply rules, gathers from entities and scenery, and visible product choices for named plants. Protocol 7.0.0, checkpoint 14, block format 2, resources law 1 and actions law 4 require a fresh store.

**Determinism and perf risks** — Finite veins must be accounted (no duplication through dig, build, and craft). Vein generation must be seeded and deterministic. Do not make the whole island uniform, or prospecting is meaningless.

**Gate** — A prospecting walk finds distinct deposits in distinct places. Depleting a vein is permanent in that world. `block.ore` has a downstream use through sorting to `block.iron_ore` and crafting `block.iron_mosaic`. W6 adds smelting with charcoal or coal.

### W6 — Crafting and combination depth (stations, tools, multi-step chains)

[Design](../specs/2026-12-15-world-6-crafting-design.md) · [Tasks and ledger](2026-12-15-world-6-crafting.md#ledger) · [Starting supplies and timing](../evidence/2026-12-15-w6/island.md)

**Starting point · 15 December 2026.** The [south trail](../evidence/2026-12-15-pre-w6/viewer.md) has 32 fruiting plants across four new species. On seed 20261207 the [ten-command walk](../evidence/2026-12-15-pre-w6/walk.md) gathered `material.mushroom` from `flora.mushroom` and `material.herb` from `flora.herb`. At each of two more stops it gathered seed before clearing the same plant. `flora.flax` yielded `seed.flax` and `material.flax_fibre`. `flora.wheat` yielded `seed.wheat` and grain (`material.wheat`). This proves one opening harvest for chains 8–10, 12 and 13. The unattended run on this seed lost all four wild crops and their seed banks by day 74 (last plant lost to shade at tick 31,899,000), which made the timing of the W6 harvest important. The W4 ecological gate remains open.

**Rules to reuse.** The `place` action checks reach and [sight](../../../internal/world/sight.go) for the entire rotated box before checking occupancy or support, extending the [build rule](../../adr/0018-pre-w6.md#decision). The [supply rule](../../../internal/world/resources.go) derives finite items from ground dig yields and soil profiles, including mud. A renewable node cannot supply any of them. The seasonal access example of a clay bank underwater in the wet season remains unproved. Defer that trial, erosion, deposition and lava.

**Completed 16 December 2026.** The [release review](../../reviews/2026-12-15-workshop.md) covers all six design gates through `7bd613d`. The [trip](../evidence/2026-12-15-w6/trip.md) used 297 commands from spawn on seed 20261207. A fresh replay matched all 65 checkpoint intervals and reached tick 5,919,305 at event cursor 11,843.

**Goal** — Combine materials in multiple steps. Tools and stations determine what the creature can make.

**Systems** — The bench, loom and mill require the creature throughout. Each kiln or still holds one paid batch. It becomes ready on its due tick, even if the creature is away or asleep. Collection must name the original load. A full pack leaves a ready batch at the station. A visible pickup stays in the observation even when the pack cannot hold it.

**Tasks**

- [x] Implement [timed world actions](../../wiki/actions.md) for `inspect`, `place`, `plant`, `water`, `eat`, `drink`, `rest`, `sleep` and `wait`.
- [x] Make the workbench, kiln, loom, mill and still placeable and [persistent](../../adr/0020-workshop.md).
- [x] Keep the axe, pick, spade and knife after use. [Tool rules](../../../internal/world/tools.go) shorten actions or unlock work. There is no wear.
- [x] Define nutrition, fuel, heat, hardness, buoyancy and edibility in the [manifest](../../../worlds/island/manifest.json).
- [x] Demonstrate all [fourteen chains](#4-combination-and-crafting-chains). Exercise every [recipe and missing input](../../../internal/world/workshop_recipes_test.go) separately.
- [x] Run the [knife, bench and stool script](../../../scripts/examples/workshop.json) through both the runtime and World Lab, including [negative controls](../../../cmd/worldlab/workshop_smoke_test.go).
- [x] [Clean up the code and check the illustrated guide](2026-12-15-world-6-crafting.md#task-19--clean-up-the-code-and-illustrate-the-workshop-guide). Follow the [kiln cycle](../../wiki/recipes.md) and compare [day and night](../../wiki/lab.md#the-workshop-by-day-and-night).

**Materials unlocked** — Charcoal, glass, mortar, thread, cloth, rope, flour, iron ingot, dye, glue, paper and candle. The [catalog audit](../../../internal/world/workshop_island_test.go) checks sources and uses across 86 items, including decorative endpoints.

**Creature options unlocked** — Work on another project while the kiln fires or juice ferments. Carry more with a bag. Build a shelter, let in daylight through a window and work at night by torchlight. [Local offers](../../../contracts/README.md#workshop) depend on the pack, tools, light and available stations in sight and reach.

**Contracts and recovery** — The [W6 schedule](../../adr/0020-workshop.md) adds workshop law 1 before the actions law, now [actions law 7 with vegetation law 3](../../adr/0021-post-w6-corrections.md). Protocol 9.0.0, block format 2 and checkpoint 17 (17 sections) require exact-match peers. Keep old saves with their original builds. The [current-only policy](../../../contracts/README.md#compatibility-policy) requires a new store after any bundle, schedule, protocol or save format change.

**Determinism and cost** — Recipe paths are acyclic and at most twelve crafts deep. The workshop processes due jobs by station ID and emits no progress events. The [idle check](../evidence/2026-12-15-w6/performance.md) allocated zero bytes.

**Gate** — All fourteen chains passed from the same fresh island. The independent verifier traced inputs, tools, batches, seed lineages and final inventory. [Separate controls](../evidence/2026-12-15-w6/trip.md#separate-scouts-and-controls) cover alternate uses and full packs.

### W7 — World Lab (in parallel from W2 onward, not after everything)

**Completed 21 December 2026** — [World Lab design](../specs/2026-12-20-world-7-lab-design.md) · [Execution plan and baseline](2026-12-20-world-7-lab.md). The first comparison follows a channel dig from command to downstream plant response. Jérôme closed W4 on the installed island on 21 December, and the full suite dropped the basins forest.

**Goal** — The world can be tested without a browser, a creature, or a human watching.

**Systems** — Isolated headless kernel runs, seeded experiments, run, pause, step, accelerate, field overlays (light, temperature, rainfall, moisture, water, nutrients, vegetation), charts (water balance, biomass, birth and death, diversity), fork-and-compare, replay, determinism checks. Minimal version is a CLI and headless runner plus structured JSON and CSV output (Universe Engine §13.2). Experiment catalog (§13.3): rain pulse, irrigation emergence, seasonal response, drought and recovery, long-run ecology, novel material, determinism and restore. Live-world law and field controls are lab-only. Nothing promotes experimental mutations into the live world.

**Tasks**

- [x] Run the installed island's seed through every fixed tick without waiting on wall time (`worldlab weather`), publishing regional CSV samples and a final JSON summary
- [x] Inspect layered supports, weather, water, soil and plants in the [private 3D viewer](../../wiki/lab.md). Pause, step, accelerate or replay to an earlier tick.
- [x] Export JSON and CSV for paired hydrology trials including rain pulse, irrigation, drought and recovery. Check conservation, determinism and restore.
- [x] Inspect lineage and charts of biomass, abundance, richness and species share in a [recorded vegetation experiment](../../wiki/lab.md#follow-a-carrot-lineage). Seek backwards to compare stages.
- [x] Record and verify the [workshop command log](../evidence/2026-12-15-w6/trip.md#reproduce-and-verify) and [replay its saved intervals in 3D](../../wiki/lab.md#replay-the-workshop).
- [x] Extend the probe views with full field overlays and time-series charts for the other fields
- [x] Fork arbitrary runs and replay from seed plus command log
- [x] Run controlled lineage, competition, habitat, grove and product experiments and three-year forest trials on two layouts.
- [x] Expand the catalog with new material experiments
- [x] Run every W2–W6 gate in the lab. [Full report](../evidence/2026-12-20-w7/full.json)

**Materials and options unlocked** — None directly. This unlocks confidence. It is the harness that makes the W2-W6 gates cheap.

**Contracts and version impact** — Headless runs write JSON and CSV. The private viewer uses the [generated lab contracts](../../../contracts/README.md#isolated-world-lab) and requires the current protocol.

**Determinism and perf risks** — Lab drift from live (same kernel, same bundle, or the lab proves nothing). The accelerated clock must not change outcomes except through the same tick rules.

**Gate** — Every W2-W6 gate above is run in the lab, and the lab can reproduce a failure from a seed plus command log.

**Order note** — Do not start plans 6 (buildings and nature), 7 (light, sky, camera), or 8 (integration) as written until W0-W2 are gated. Fold their flora-density and look-gate questions into W4 and W6 instead of leaving them as separate look gates. Roadmap relabelling from plan 5 task 12: plan 6 becomes 3.1.0, not 2.3.0, because plan 5 landed as 3.0.0.

## 3. Material and resource taxonomy

### 3.1 Original base materials (26 block materials)

Sections 3.1 and 3.2 preserve the 10 December inventory and proposals. For installed data see the [manifest](../../../worlds/island/manifest.json), [plant products](../../wiki/materials.md) and [workshop recipes](../../wiki/recipes.md). W5 added sorting for ore. W6 replaced direct hand firing of brick with wetting clay and loading a kiln.

The 10 December manifest held 26 slugs, 23 diggable and 11 placeable. All digs yielded one item. It had no separate item, nutrition, fuel or tool table.

- Air: `air` (not diggable, not placeable).
- Bedrock: `bedrock` (not diggable, not placeable).
- Fluid: `water` (liquid rules: `minDepthMm` 125, `spillHeadMm` 375, `lipLitersPerTick` 125, `stepTicks` 5, `wets` true).
- Ground: `grass`, `meadow_grass`, `forest_floor`, `autumn_floor`, `glade_moss`, `marsh`, `path`, `tilled_soil`, `pond_bed` (all dig in 2000 ms, yield `block.dirt`, not placeable, wettable); `dirt` (2000 ms, yields `block.dirt`, placeable, wettable); `sand`, `dune_sand` (1500 ms, yield `block.sand`, sand placeable, dune sand not, wettable); `clay` (3000 ms, yields `block.clay`, placeable, wettable); `stone`, `rock` (6000 ms, yield `block.stone`, stone placeable, rock not, not wettable); `ore` (8000 ms, yields `block.ore`, not placeable, not wettable).
- Building: `plank` (2000 ms), `log` (3000 ms), `cobble` (4000 ms), `cut_stone` (5000 ms), `brick` (4000 ms), `clay_tile` (3000 ms), `thatch` (1500 ms). All yield their own `block.<slug>` and are placeable.

The seven original recipes all ran by hand through `craft`.

- `recipe.twig_stool` (6x `material.twig` to 1x `furniture.stool`, 90,000 ms)
- `recipe.plank` (1x `block.log` to 4x `block.plank`, 2,000 ms)
- `recipe.cobble` (1x `block.stone` to 1x `block.cobble`, 2,000 ms)
- `recipe.cut_stone` (2x `block.stone` to 1x `block.cut_stone`, 2,000 ms)
- `recipe.brick` (1x `block.clay` to 1x `block.brick`, 2,000 ms)
- `recipe.clay_tile` (1x `block.clay` to 1x `block.clay_tile`, 2,000 ms)
- `recipe.thatch` (2x `material.reed` to 1x `block.thatch`, 2,000 ms).

These original chains took one craft step from raw materials to a usable item. At that point `block.ore` had no recipe and `brick`, `clay_tile` and `cut_stone` had no use beyond placement.

Scenery (13 kinds, all `support: ground`): `tree_small` (clear to 2x log), `tree` (3x log), `tree_large` (4x log), `apple_tree` (clear to 3x log; gather to 1x `food.apple`, 5 uses), `shrub` (clear to 2x `material.reed`; gather to 1x reed, 3 uses; does not block walking), `boulder` (clear to 4x stone), `boulder_small` (clear to 1x stone; does not block walking), `driftwood` (clear to 1x log), `quarry` (gather to 1x stone, 12 uses, no clear), `clay_mound` (gather to 1x clay, 8 uses, no clear), `ore_vein` (gather to 1x ore, 6 uses, no clear), `landmark` (16 assets, blocks walking and building, no clear or gather), `decor` (blocks building only, no clear or gather). Gather uses never regenerate (only decremented); clearing is permanent.

Entities (`worlds/island/entities.json`, 6 entities): `ent_000001` creature, needs satiety 0.62, hydration 0.31, energy 0.74, health 0.98, max speed 1.4 m/s, carry capacity 16, inventory 3x `food.berry`, 2x `seed.carrot`; `ent_000010` berry bush, affordances inspect, gather, eat, resource `food.berry` qty 7 of 12, `regenPerHour` 0.5, growth stage `fruiting`, progress 0.4; `ent_000011` oak tree, affordances inspect and gather, resource `material.twig` 20 of 20, `regenPerHour` 2; `ent_000014` pond, affordances inspect and drink; `ent_000020` cabin, affordances inspect, sleep, rest, construction anchor (232, 18, 272), footprint 8x10, rotation 2, state `complete`, progress 1; `ent_000031` carrot, affordances inspect and water, growth stage `sprout`, progress 0.25, `plantedTick` 30000.

Free-form item slugs already referenced (no table): `material.twig`, `material.reed`, `food.apple`, `food.berry`, `seed.carrot`, `furniture.stool`.

### 3.2 Proposed new materials, grouped by source

- Terrain and geology (W5): gravel, loam, peat, limestone, granite, sandstone, salt, sulfur, coal, metal ore (iron ore as a distinct ore, not generic `block.ore`), gemstone (rare, decorative only, no functional use, to test whether the mind invents a use).
- Vegetation (W4): seed per species (`seed.oak`, `seed.apple`, `seed.berry`, `seed.flax`, `seed.wheat`), sapling, bark, sap and resin, fibre (`material.flax_fibre`), fruit (`food.plum`, `food.nut`), mushroom, herb (`material.herb`).
- Water, climate, and season: W2 supplies rainwater to finite bodies. W3 covers soils, mud and compost. Snow and ice await the separate cold-weather task.
- Crafting intermediates (W6): charcoal, glass, mortar, thread, cloth, rope, flour, metal ingot, dye, glue, paper, candle.
- Animal and ecology: no fauna materials in the world phase. If fauna is added later, the candidates are bone, hide, feather, honey, and wax, but they require a fauna system that does not exist in any plan. Do not invent them as items without the system.

## 4. Combination and crafting chains

The [installed recipes](../../wiki/recipes.md) and [tool and station rules](../../../contracts/README.md#workshop) are data in the bundle. The [trip results](../evidence/2026-12-15-w6/trip.md#fourteen-results) and [action index](../evidence/2026-12-15-w6/chains.csv) show the payments and results for each chain. Every checked chain ran on the same opening with ordinary commands.

- [x] Chain 1, log to stool. Split `block.log` into four `block.plank` by hand. Use four planks and two `material.twig` at the workbench for `furniture.stool`. Place it and rest. The [six-twig hand recipe](../../reviews/2026-12-14-geology.md#witnessed-trips) remains available.
- [x] Chain 2, clay to brick wall. Mix `block.clay` and water into `material.wet_clay`. Fire four separate `block.brick` in the kiln. Combine with mortar and build `block.brick_wall`.
- [x] Chain 3, mortar. Mix `block.sand`, clay and water by hand. Pay separate `material.mortar` portions into the brick and stone walls.
- [x] Chain 4, stone to wall. Make two `block.cobble` from two `block.stone` by hand and add mortar. Build, recover and rebuild `block.stone_wall`.
- [x] Chain 5, sand to window. Fire sand with charcoal in the kiln for `material.glass`. Add a plank at the bench. Place `furniture.window` and measure daylight under the roof.
- [x] Chain 6, wood to charcoal to metal. Char a log in the kiln with separate kindling and restricted air. Smelt sorted `block.iron_ore` with `material.charcoal`. Add a plank to the `material.iron_ingot` at the bench for `tool.pick`. Dig coal and ore for the next ingot and use `tool.axe` to clear a pine.
- [x] Chain 7, reed to roof. Each pair of `material.reed` makes one `block.thatch`. Bind four thatch with rope and build `block.thatch_roof` above a bed. The roof receives the rain.
- [x] Chain 8, flax to bag. Sow `seed.flax` on tilled soil and water it. Clear the mature plants. Weave `material.flax_fibre` into `material.thread` and then `material.cloth` at the loom. Two cloth and rope make `item.bag`. Fill slot 17.
- [x] Chain 9, fibre to rope. Turn three flax fibres into `material.rope` for the mill. Make two more ropes from three reeds apiece for the bag and roof.
- [x] Chain 10, wheat to bread. Sow `seed.wheat` on tilled soil, irrigate it and clear mature wheat. Mill `material.wheat` into `material.flour`, bake with water and fuel in a kiln, then eat `food.bread`.
- [x] Chain 11, berry to drink. Mix three `food.berry` with water by hand for `food.juice`. Load the still, do other work, then collect and drink `food.fermented_drink` after one island day.
- [x] Chain 12, sap to torch and glue. Tap two `material.sap` with the knife. Add flax fibre to one for `material.torch`. Fire the other with a plank in the kiln for `material.glue`. Bind the second stone wall by torchlight. A glued stool was a separate trial.
- [x] Chain 13, mushroom and herb to dye. Mix `material.mushroom` and `material.herb` for two `material.dye`. Colour a plank and cloth at the bench. Build one and hang the other.
- [x] Chain 14, mud and reed to daub. Water a raised bed to capacity and dig `material.mud`. Mix with a reed for `material.daub`, add a plank and build `block.wattle_wall`. Its two-second hand dig is faster than either masonry wall.

## 5. Deferred to the creature and mind phase, and hooks to leave now

### 5.1 Deferred, explicitly

- **Ruled by Jérôme, 2026-12-10: the mind waits until the world is finished, and will probably be rewritten.** Do not change `apps/mind` during the world phase, not even to describe a new world feature in the prompt (plan 5 O2 was dropped for this reason). World features reach the creature through `Observation`, which the future mind reads.
- The scheduler and deliberation loop (`MindClient.Decide` has no caller in production; do not wire it in the world phase). The mind is exercised standalone and in smoke tests; that is enough until the world gates are green.
- L1 acquired reasoning, L2 semantic decisions, L3 and L4 LLM deliberation and reflection, the reasoning router, and metacognition. No learned mechanisms, no DSL execution, no skill promotion.
- Memory, journal, goals, and reflection as runtime systems. Schemas exist (`goal`, `memory`, `journal-entry`); no runtime consumer exists. Do not build a memory store in the world phase.
- Metabolism waits for the creature phase. Go now executes `eat`, `drink`, `rest` and `sleep`. Eating and drinking spend real servings. Sleep sets the asleep flag while running. Satiety, hydration, energy and health remain fixed.
- Social cognition, communication, teaching, trust and reputation, shared projects, and multi-creature support. Design for many from day one (namespace by creature ID, no private-memory reads), but Genesis stays one creature.
- Specialization as a mind system. The world must not assign roles or careers; it must provide the tools, stations, and materials that make specialization possible.
- Visitor and invention, IoT and device actuation, and physical devices. `docs/architecture.md` §7 sensor input is a future influence, not a world-phase system.
- Fauna, genetics, reproduction, natural selection, and evolution. Universe Engine §12 defers these. Do not add animals as a shortcut to a living world. (23 December 2026: Jérôme asked for sheep and rabbits. They came in without genetics, births or deaths, [ADR 0027](../../adr/0027-animals.md).)
- **For the new mind, since 23 December 2026: `gather` can name an entity.** The world lets the creature shear a sheep, a visible entity marked `gatherable`. The current mind only gathers from scenery (its prompt, and the check in `apps/mind/src/openai/provider.ts`), so it cannot choose to.

### 5.2 Hooks to leave in place now

- `Observation.water` reports nearby water surfaces within vision range. `KnownPlaces` and `RecentEvents` remain empty pending creature memory and event selection. Use only what the creature has learned. Preserve deterministic ordering and the bounds of 8 visible water bodies, 32 visible entities, 32 known places and 16 recent events.
- Events: one durable `blocks_changed` with cause `flow` per step (plan 5 W11), plus typed `WorldEvent` records with durable monotonic sequence, tick, wall time, world ID, actor and subject IDs, typed payload, and correlation ID, as specified in Architecture §3. Do not invent a second event shape in the world phase.
- The fifteen [action handlers](../../wiki/actions.md) validate targets, track time and report outcomes. `availableActions` reflects implemented world actions and usable local choices. Choosing when to act and extending the provider mapping wait for the creature phase.
- Affordances: keep entity and scenery affordances (inspect, gather, eat, drink, sleep, rest, water) as data in the bundle, and validate `gather` against the visible entity or scenery owner. Do not make an affordance decorative after W6.
- Recipes: show only recipes whose station and ingredients are perceptibly available, per the no-leak rule in §1.1. The material-property table (nutrition, fuel, heat, hardness, buoyancy, edibility) is world data; the mind's knowledge of a recipe is a learned belief, not a world dump.
- Capability registry: keep the authoritative registry shape from Cognitive §12 (typed inputs and outputs, effect class, version, allowed targets, quotas, approval rules) as a world-side registry, even if only one creature exists. Discovery is a mind event; existence is a world fact.
- Budget and grant shape: keep `DecisionRequest` and `DecisionProposal` contracts unchanged in the world phase. Do not change the mind interface to fit a world system.
- Clock, RNG, and checkpoint: keep the determinism invariants (fixed step, seeded `world.Rand`, ascending-ID iteration, `State.Hash()`, import ban on clock, randomness, IO, and network in `internal/world` and `internal/blocks`). Any new system must run behind the `System` interface, in fixed order, on `IsBioTick()` where appropriate, and must be checkpointed (clock, RNG, system phases and next-due ticks, universe and law versions, pending actions, active fields, durable cursor).

## 6. Open decisions

### 6.1 World size and time scale

- Options: (a) Keep 512x80x512 at 0.5 m blocks, 60-day year, 12 real hours per simulated day (the illustrative calendar in Universe Engine §5). (b) Shrink the playable island to a smaller, denser region for faster ecology iteration, keeping the full volume for terrain. (c) Keep the volume, but make the simulated day much shorter in the lab (accelerated clock) and keep 12 real hours per day only for the live world.
- Pick: (c). Keep the island and the calendar, but make the lab clock accelerated from W2 onward. The live world needs a slow, watchable day; the ecology needs multi-year runs that are impossible at 12 real hours per day. The accelerated clock must use the same tick rules, or lab results prove nothing.

### 6.2 Season length and how many seasons

- Options: (a) Four seasons, fixed calendar quarters, species respond to season name. (b) Seasons as recurring conditions derived from temperature, light, and moisture fields, no fixed names, species respond to the fields. (c) Two seasons (wet and dry) plus a cold snap, simpler to test.
- Pick: (b), as the Universe Engine doc already specifies ("seasons are recurring conditions from calendar plus climate, not four hardcoded themes"). It is more work in W2, but it is the only option that lets a species respond to a real field rather than a label, and it avoids hardcoding a temperate Northern Hemisphere year into a world that may later have other climates.

### 6.3 How deterministic versus stochastic should ecology be

- Options: (a) Fully deterministic: every ecological event is a function of seed plus state, replayable to the same hash. (b) Deterministic core with a seeded stochastic layer (weather, dispersal, mutation) that is persisted and replayable. (c) Stochastic with a best-effort seed, accepting that replays diverge.
- Pick: (b). The docs already require seeded deterministic weather with persisted state and RNG so storms do not reroll on restart, and the determinism hash is a core invariant. Pure determinism (a) makes ecology feel mechanical; pure stochasticity (c) breaks the replay and World Lab gates. Seeded stochasticity with persisted RNG is the documented compromise. Do not let a new system introduce unseeded randomness or wall-clock time.

### 6.4 Resource scarcity

- Options: (a) Abundant: resources regenerate fast, scarcity is never a real constraint, the world is a creative sandbox. (b) Real scarcity: finite veins, slow regrowth, seasonal gaps, multi-year runs show scarcity, succession, and collapse (Universe Engine §17 acceptance). (c) Abundant in the live world, scarce in World Lab experiments.
- Pick: (b) for the live world, with (c) as a lab mode. The goal is a world that gives creatures a lot of options and challenges; abundance removes the challenge and makes prospecting, planting, and storing meaningless. Scarcity must be real but not punishing: regrowth exists (W4), veins are finite but discoverable (W5), and the gate is a multi-year run that shows scarcity without total collapse. Do not make scarcity a survival challenge; make it a creative constraint (you cannot build a brick wall in winter if the clay bank is flooded).

### 6.5 Whether to add fauna or flora species now

- Options: (a) Add a minimal fauna system in the world phase (one herbivore, one pollinator, simple movement and eating). (b) Add flora species only in the world phase (W4), defer all fauna to the creature phase or later. (c) Add neither; make the world living through plants, water, and climate only.
- Pick: (b). W4 follows the Genesis Ecology proposal and starts with a complete lifecycle. The old `regenPerHour` and `plantedTick` fields have given way to founder ages and finite inventories. Fauna requires movement, eating, reproduction, and population dynamics that no plan specifies, and it would compete with the creature for the mind's attention. A world with seasons, water, soil, and plants that grow, seed, and die is already living without creatures; fauna can be the first creature-phase-adjacent extension, not a world-phase shortcut.

**23 December 2026.** Jérôme asked for sheep and rabbits. The first step is in: they live by the sun and change nothing but themselves ([ADR 0027](../../adr/0027-animals.md)). Food, births and deaths still need a plan.

## 7. Design questions recorded before W2

The following notes preserve the original questions and branch state. See the phase summaries above, [ADR 0014](../../adr/0014-complete-worlds.md), [ADR 0015](../../adr/0015-vegetation.md) and the ledger below for subsequent decisions. Record any remaining rulings in the relevant spec, ADR or roadmap.

1. Wetness decay versus contact rule (spec §6 versus plan 5 W8). Spec says wet ground decays over time and is used for plant growth. Plan 5 W8 plus the second-opinion doc replace this with contact wetness (wet only while touching water, dries instantly). Cost, noted in the second opinion: a drained bank dries immediately, plants lose the post-flood moisture interval, and the viewer loses the lingering dark shoreline. Resolution in W3: keep contact wetness, add a separate soil-moisture field for the post-flood interval.
2. Water event shape (spec §5 versus plan 4 and ADR 0012). Spec originally specified a separate `water_changed` event. Plan 4 settled one `blocks_changed` carrying water replacements and removals (ADR 0012, "Edits"). The spec carries an amendment note; consistent now, but the original §5 text is stale.
3. Flow cadence and ordering (spec §6 versus plan 5). Spec says "Flow, on each tick" and "bodies are processed in ascending ID". Plan 5 W9 says every 5 ticks; W3 says spill pass upstream-first (descending start-of-step level, ties by ID). Both are marked as amendments in plan 5.
4. "Everything outside the volume counts as sea" (spec §6) versus plan 5 I13: a liquid with no sea body has a wall at the volume edge. Marked as amending the spec.
5. Roadmap plan-5 gate versus plan 5 G: roadmap says "Breaching the pond lowers its level and opens a waterfall". Plan 5 proves the pond can never open a waterfall (pond sits at sea level, no lower ground within 30 m) and splits the gate (pond is level drop only, lake is waterfall). Roadmap text not yet updated.
6. Contract versions (roadmap versus plan 5 I22): roadmap rows say plan 5 is 2.2.0 and plan 6 is 2.3.0. Plan 5 rules 3.0.0 (deleting `holds_back_water` is a major removal under ADR 0012's change policy) and plan 6 becomes 3.1.0. Task 12 of plan 5 is assigned to relabel the roadmap.
7. One fluid versus many (ADR 0012 versus plan 5 L1 and L2): ADR 0012 originally required exactly one fluid material. Plan 5 amends it to "at least one" with per-material `liquid` rules and per-liquid regions. ADR 0012's text already carries the L1 and L2 amendments.
8. Architecture §2 versus the block-world plans (stale promises): `architecture.md` §2 asserts flora grows and resources replenish through deterministic ecological rules, 1 Hz bio and ecology updates, and `plant` and `water` actions, but no block-world plan implements any of them. Plan 4 explicitly excludes regrowth and species lifecycles, and ADR 0004 only provides the `IsBioTick` hook. The architecture text also still describes a "simple 2D navigation grid" (§2, World model) that ADR 0012 superseded with the 0.5 m block grid.
9. Trees: entities versus scenery (spec versus plan-4 amendment): spec "Decisions already made" says "trees and plants stay living entities". The 2026-12-09 plan-4 amendment (spec amendment plus D1-D3) makes them clearable scenery with persistent IDs, not entities, except the resource oak, which stays an entity. The two statements coexist in the spec file via the amendment note.
10. World Lab sequencing gap: the brainstorming doc says the next initiative "can start on 9 December 2026 if the block-world integration and review gates are met", but on this branch plan 3's look gate is still open, plans 6-8 have no plan files, and plan 5 is approved-but-unexecuted per the docs. The gate condition is not yet met in the docs.
11. Plan 5 R2 deferred how rain reaches the ground. W2 accounts for rain over finite water bodies. Runoff, dry-ground puddles and soil moisture belong to W3.
12. The block-world fingerprint originally covered chunks and water only. [ADR 0015](../../adr/0015-vegetation.md) resolves that gap in W4. The public fingerprint includes visible scenery and plant changes, including a clear or gather.
13. Lake-breach prediction gap (plan 5 G2): "What follows the cut has not been simulated". The predicted refill-and-return-to-5875 outcome is a prediction from §11.7.3, not a tested result. Resolved in plan 5: Jérôme chose gate option A (the breach is transient, the island is kept), and task 8 records the end state instead of matching a prediction.
14. W2 Task 5 closed the split-search regression for sustained rain and changing occupancy. See “Split search under steady rain” above.

## 8. Ledger

- [x] 2026-12-10: drafted for review.
- [x] 2026-12-10: Jérôme ruled the mind waits until the world is finished (§5.1). Status lines, W0 tasks, W1 kernel basis, W2 rain scope and split-search risk, the W5 lava option, the review policy and contradiction 14 updated after a controller read.
- [x] 2026-12-10: approved by Jérôme, with the edits above.
- [x] On approval, relabel the roadmap (plan 6 becomes 3.1.0, not 2.3.0). The [block-world roadmap](2026-12-08-block-world-roadmap.md) carries 3.1.0.
- [x] Split W0–W7 into execution plans. W0 is plan 5. W1, W2, W3, W3.1, W4, W4.1, W5, [W6](2026-12-15-world-6-crafting.md), [W2.1](2026-12-17-world-2-1-four-seasons.md) and [W2.2](2026-12-17-island-redesign.md) have their own plans. World Lab work has run inside these phases. The [W7 plan](2026-12-20-world-7-lab.md) tracks the current lab work.
- [x] 2026-12-11: W1 built on `world/w1-durable-kernel` ([W1 plan](2026-12-11-world-1-durable-kernel.md), Tasks 1–9). Its gate evidence (the restart test on the file store and Postgres, two headed viewers, measurements on the M1 Max) is in the W1 plan's Ledger. The final CI run passed before [PR #3](https://github.com/Neofox/symbios/pull/3) merged as `4023cf8`.
- [x] 2026-12-11: W2 completed two 51,840,000-tick weather runs on the installed island. Four regions reproduced longer, warmer summers, cloud attenuation and positive rain credits in both years. Finite water balanced to the litre. The streaming CSVs and state hashes matched byte for byte. A production file-store restart replayed the storm from tick 45,000 to 45,115. The regression passed on the file store and PostgreSQL 18.7 through tick 48,000. Local `make ci` and `make db-test` passed. [Commands, per-region results and crash recovery](2026-12-11-world-2-weather.md#two-year-weather-gate)
- [x] 2026-12-12 · [W3](2026-12-11-world-3-soil-and-hydrology.md#final-release-review-and-repeat-experiments) closed the water and nutrient budgets in ten trials and two-year runs on both layouts. A channel raised downstream carrot condition from 46.0% to 68.7%.
- [x] 2026-12-12 · [W3.1](2026-12-12-world-3-1-foundation.md#final-review-and-verification) made climate and soil mandatory and retired the second rain path and old lab transport. All 96 CSVs and 24 event digests matched the W3 baseline within the stated comparison runs.
- [x] 2026-12-12 · W4 design approved at `5aa7859`. Plants colonize suitable ground and compete for light, space, water and nutrients.
- [x] 2026-12-12 · W4 [execution plan](2026-12-12-world-4-vegetation.md) approved at `2fe06e3`.
- [x] 2026-12-12 · [W4 Freeze 1](2026-12-12-world-4-calibration.md#island-release-runs) recorded 135 passing arm executions and one failed held-out island. Both same-seed forest histories repeated exactly. Seed capacity and the pioneer interval both failed on the held-out island. The W4 gate remains open.
- [x] 2026-12-13 · [W4 Freeze 2](2026-12-12-world-4-calibration.md#freeze-2-basins) passed 130 controls and all three island runs. Both forest layouts repeated exactly. The three basin runs failed independent verification. In each basin only shrub sustained three established offspring at both year ends. The repeated basin gap also never recruited a tree.
- [x] 2026-12-13 · Preserved [25 follow-up basin trials](../evidence/2026-12-13-w4-basins.csv) across five opening stands. Eight passed and no stand passed every climate. The [original acceptance criteria remain in force](2026-12-12-world-4-vegetation.md#release-decision).
- [x] 2026-12-13 · [W4.1](2026-12-13-world-4-1-nutrients.md) aligned nutrient stress and production. All 130 controls and the establishment checks in all five known basins passed. Four basins missed local succession. Keep W5 on hold.
- [x] 2026-12-13 · [Transport and drainage](2026-12-13-nutrient-transport.md) corrected water spread and checked seed losses. Four known basins still miss local succession under liquid law 5.
- [x] 2026-12-13 · [Glade drainage](2026-12-13-glade-drainage.md) raised the mushroom glade floor so runoff steps down to the eastern shelf (`54114f4`) and pinned the new terrain-only digest (`d9b63a7`). Over [ten matched years](../../reviews/2026-12-13-glade.md) under liquid law 5, mean daily flooding fell 9.1% and flood deaths fell from 1,056 to 846. The new island bundle needs a fresh store.
- [x] 2026-12-13 · Liquid law 6 (`f5f11e7`) ranks competing runoff outlets by the height of their receiving surface. In a [matched 15-day island check](../../reviews/2026-12-13-water.md), mean newly flooded area fell from 168 to 61 m². Fresh store.
- [x] 2026-12-13 · Liquid law 7 (`bfcd6b7`) shares one spill allowance per step across falls, pours onto dry ground and merging pools. Laws 6 and 7 both ended the [first year](../../reviews/2026-12-13-shallow.md) with 41.5% of initially dry soil flooded on the tested island. Fresh store.
- [x] 2026-12-14 · [Faster surface routing](../../reviews/2026-12-14-routing.md) (`dde90ef`) cut wall time on five sampled island days by 35.1%, from 124.27 s to 80.59 s. Event digests, state hashes and checkpoint bytes matched the previous build. Existing law 7 saves stay compatible.
- [x] 2026-12-14 · [ADR 0016 basin rerun](../../reviews/2026-12-14-basins.md) under soil law 4 and liquid law 8. All five original basins missed succession. With an experimental outlet, lower birches dispersed seeds before they died and all five altered basins passed. The original W4 criteria remain unmet.
- [x] 2026-12-14 · Jérôme chose to proceed with W5 before further ecology work. The 13 December hold is lifted. Keep the original basin criteria and evidence.
- [x] 2026-12-21 · W4 · The release gate never passed on both landscapes. Jérôme narrowed it to the installed island and closed W4 (see [W4](#w4--vegetation-lifecycle-one-species-first)).
- [x] 2026-12-14 · Jérôme approved the [W5 design](../specs/2026-12-14-world-5-geology-design.md) at `d4304df` for planning and implementation. Follow the [execution plan](2026-12-14-world-5-geology.md).
- [x] 2026-12-14 · [W5 integration](../../reviews/2026-12-14-geology.md) froze the installed geology. A mined seam stayed empty after a season. A selected ridge supported a year-two twig harvest. The W4 gate remains open.
- [x] 2026-12-14 · W5 completed through `271d583`. [Review and final checks](2026-12-14-world-5-geology.md#whole-branch-review) covered the sight boundary, exact trip replays and the [ground comparison](../../reviews/2026-12-14-ground-comparison.md). The single successful clearing in ten cuts did not pass the whole forest test. No change to W4 criteria.
- [x] 2026-12-15 · Jérôme approved the [W6 design](../specs/2026-12-15-world-6-crafting-design.md) at `9f83083` for planning. He reviewed the [execution plan](2026-12-15-world-6-crafting.md) at `2cfe628` and requested the cleanup and illustrated guide in Task 19.
- [x] 2026-12-16 · [W6 release review](../../reviews/2026-12-15-workshop.md) through `7bd613d`. All fourteen chains passed in one trip. File and PostgreSQL recovery, two-client viewing, CI and targeted race checks passed. The W4 ecological gate remains open.
- [x] 2026-12-16 · [Post-W6 corrections](2026-12-16-post-w6-fixes.md) under [ADR 0021](../../adr/0021-post-w6-corrections.md): actions law 7, vegetation law 3 and checkpoint 17. The island checkpoint at tick 51,000 fell from 317 KB to 130 KB stored with unchanged state hashes.
- [x] 2026-12-17 · The island homeostasis pass stopped after six candidates, and the water spike found the island's summer net wet. Jérôme chose four real seasons on the 60-day year, a snowpack that melts, frozen ground, ice on ponds and lakes, bare deciduous trees, a mushroom that needs no light and approach B (prove it in the lab, then redesign the island). [W2.1 design](../specs/2026-12-17-world-2-1-four-seasons-design.md) drafted for review.
- [x] 2026-12-17 · [W2.1](2026-12-17-world-2-1-four-seasons.md) built on `four-seasons` under [ADR 0022](../../adr/0022-four-seasons.md): weather 2, rain 3, soil 5, liquids 9, vegetation 4, actions 8, block format 3 and checkpoint 18. `verify-seasons` passed 10 of 10 criteria on the five gate climates and on held-out seed 20261231, run once. The installed island is unchanged. [Release review](../../reviews/2026-12-17-four-seasons.md).
- [x] 2026-12-18 · W2.1 complete. Jérôme approved a year of seasons in the private viewer and signed off the rulings on 17 December. The final whole-branch review closed after one fix wave and a clean re-review, and three cleanup passes fixed the known minors. `verify-seasons` passed again on all five gate seeds and the held-out seed at `e994245`, and the installed island is unchanged. [Review](../../reviews/2026-12-17-four-seasons.md)
- [x] 2026-12-19 · [W2.2](2026-12-17-island-redesign.md) built on `island-redesign` under [ADR 0023](../../adr/0023-island-redesign.md): the four-season island, soil 6, liquids 10, vegetation 5, protocol 9.2.0 and checkpoint 19. Candidate 3 passed `verify-island` on the five gate climates after two earlier candidates; Jérôme ruled on sheet drain, the router fix, the W2.1 year means and the gate's narrowing. [Review](../../reviews/2026-12-18-island-redesign.md)
- [x] 2026-12-19 · Island redesign: Jérôme approved the look, the gate and the merge. `main` fast-forwarded to `0f7c64f`.
- [x] 2026-12-20 · Started [W7](2026-12-20-world-7-lab.md). Replayed the no-dig failure and [compared both channel histories](../../wiki/lab.md#compare-two-recordings). All 179 openings checked, 144 trajectories run with a duration ceiling. [Measured results and remaining checks](../../reviews/2026-12-20-world-lab.md).
- [x] 2026-12-21 · Completed the [unrestricted W7 matrix](../../reviews/2026-12-20-world-lab.md#unrestricted-run). All 179 trajectories finished and all 47 requested reproduction checks passed. Both basin seeds failed succession. W4 remains open.
- [x] 2026-12-21 · [W7 release review](../../reviews/2026-12-20-world-lab.md#release-review) passed through `507171c` after fixes to comparison, viewer state and suite verdicts. The W4 ecological gate remains open.
- [x] 2026-12-21 · **World-first complete.** Jérôme closed W4 on the installed island, which completes W0–W7. The W7 full suite drops the three basin runs and now has 176 trajectories. Against the 21 December report, the other 176 rows match the new matrix in order and the suite verdict exits 0. The creature and mind phase follows; its scope is not decided yet.
