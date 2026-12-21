# W4 Vegetation, Competition and Succession Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Closed · 21 December 2026.** Jérôme narrowed the release gate to the installed island and closed W4. The basins forest never passed and no longer counts, so the goal's "succession on unrelated terrain" was not shown. [World-first record](2026-12-10-world-first.md#w4--vegetation-lifecycle-one-species-first).

**Status · 13 December 2026.** The strict W4 release gate remains open. The implementation and checker are on the review branch. [Read the decision and preserved results](#release-decision).

**Goal:** Demonstrate a living, moving forest whose future depends on seed supply, light, space, water and nutrients, from one carrot lineage through verified multi-year succession on unrelated terrain.

**Architecture:** Go owns an indexed plant population. Soil allocates finite resources, vegetation settles competing changes, and actions consume the committed result. The live observer, private 3D viewer and chart reader use generated projections from the same kernel.

**Tech Stack:** Go 1.27.4, JSON Schema, generated Go and TypeScript, Node 26.14.0, pnpm 12.27.0, Vitest, Three.js, Playwright Core, file log and PostgreSQL.

**Spec:** [Approved W4 design at `5aa7859`](../specs/2026-12-12-world-4-vegetation-design.md). Read both documents. [Roadmap](2026-12-10-world-first.md) governs review. [W3.1](2026-12-12-world-3-1-foundation.md) is the baseline.

## Global Constraints

- **Approved for execution on 12 December 2026.** Work on `codex/w4-vegetation` from `36a9729` plus the approved spec and this plan. One integrated phase with sequential handoffs. The plant identity, batch, checkpoint and experiment formats change together.
- One fresh implementer per task, a fresh independent reviewer at each ★ and a whole-branch review after integration. Use Superpowers subagent-driven development. No Fable. No concurrent writers on the same paths. Respect AGENTS.md and the [block-world change policy](../../adr/0012-block-world.md#change-policy). Foundation owns schema, ADR, codegen and smoke changes. Hand off in the order listed.
- One in-place upgrade to protocol **6.0.0**, checkpoint **11** and block format **2**. Fresh disposable storage only. Keep existing saves untouched. No compatibility branches, old transport aliases, alternate simulation, timer regrowth or hidden test-only laws. No live AI, operator data or new services.
- The exact installed schedule is weather 1 / 3,000, rain 2 / 5, soil 2 / 3,000, liquids 4 / 5, vegetation 1 / 3,000, actions 3 / 1, all phase 0. Pairs are law version / ticks. Derive cadence from each manifest using existing weather and liquid rules. The soil interval is five simulated minutes on the installed 100 ms clock. Effective light and demand use the opening canopy and soil sample for this interval. Newly settled water affects exposure on the next one. Recheck physical occupancy after liquids and before actions.
- Pure `internal/world`, ascending entity iteration, canonical order for all writes and random draws, persisted `world.Rand`, checked integer quantities and fractional carries. Identical inputs must reproduce state hashes and ordered semantic events across restart. Use generated bindings, validate both directions. No hand-written wire DTOs. Erasable TypeScript with relative `.ts` imports.
- Keep the 0.5 m block support including height, natural weather, motion, authored visual variety, original IDs and existing scripted paths. No coordinate, layout, date, population or species-specific exceptions in laws. No planting or watering action, generic entity harvesting, mind scheduler, recipes or W7 fork system.
- Read [architecture](../../architecture.md), [ADRs](../../adr/README.md), [contracts](../../../contracts/README.md) and the spec. Before execution run `mise install`, `mise exec -- pnpm install --frozen-lockfile`, `mise exec -- go mod download`, `mise exec -- make test`. Record baseline failures separately. Use the pinned toolchain throughout. Skip PostgreSQL only outside recovery gates and report skips.

## Review Focus

1. A dig during rain splits a zone and reorders neighbours at a patch seam. Carried demand and debits must stay with the right plants and stock. T5 and T10.
2. Two roots have identical remainders under scarce water, while one has no nutrient demand. Rotating the water tie must never grant it nutrients. T5.
3. A late connection starts between vegetation segments and loses the final message. It must never publish half a grove. T12 and T17.
4. The creature stands just inside an enlarging trunk while a command targets a fruit that disappears. Neither displacement nor silent product substitution is allowed. T9 and T11.
5. Two sibling seed lots merge just before checkpoint. The selected ordinal must still identify the right child, without changing a single draw. T8 and T16.

---

## File structure and handoffs

| Owner | Location and responsibility |
| --- | --- |
| Foundation | `contracts/v1`, `tools/contractgen`, `generated/go/contracts`, `packages/contracts`, `tests/contracts`, ADR 0015. Define one vocabulary, version and byte order. |
| World | `internal/blocks` owns public byte encodings. `internal/world` owns catalog, population, roots, growth, competition, spatial indexes, stock transfers and state. `worlds/{island,fieldlab}` own input data. |
| Runtime | `internal/runtime`, `internal/api`, `cmd/runtime` own stamped delivery and recovery. Use existing transactional stores. |
| 3D | `assets/source`, `apps/web/src/scene/pipeline` author and validate the starting export. `blocks`, `stream`, `render` and `dev` beneath the scene directory verify, publish and display changes. |
| Lab | `cmd/worldlab` builds scenarios and streams results. The private viewer binds selections and charts to the same recorded run. |
| Integration | `scripts/smoke.sh`, `apps/web/scripts/smoke-check.ts`, wiki, guides and the ledger below carry release evidence. |

Use paths relative to the repo root. In the tasks, **W** = `internal/world`, **R** = `internal/runtime`, **L** = `cmd/worldlab`, **V** = `apps/web/src/scene`, **C** = `contracts/v1`. Brace lists expand under their stated directory. Test fragments below are the assertions to put inside the named tests. Define their local input variables from the stated fixtures. Each test must exercise the real boundary. A compiler error is acceptable on red only for a named missing symbol. Rerun for a behavioral failure once the seam exists.

## Shared decisions

### One contract and one source of truth

- Introduce `vegetation.schema.json` with named definitions referenced from the existing roots. Use `WorldManifest.vegetation` with required `species`, `founders` and `seedLots` arrays, empty on barren inputs. `SpeciesProfile` includes slug, allowed soil slugs, stage profiles, dispersal radius and wind bias, viability, reproductive mode, stage durations, maximum age, stress tolerance, decay, reserve costs, phenotype assets and yields. `PlantFounder` binds an owner, species, support, initial stage, age, progress, biomass, nutrient reserve and product counts. Provide explicit named founders. Species-bound props derive their opening state from the kind's profile and stage variant, with optional founder overrides. Reject duplicate, contradictory or unbound records. `SeedLot` carries support, species, age and count. Use per-species fixed seed costs to derive the opening balance.
- `PlantKey` accepts an EntityId or a canonical SceneryId. Existing six-digit scenery suffixes remain unchanged. Above 999,999 accept 7–15 decimal digits, no leading zero. Compare entity strings first, then numeric scenery suffixes. No wrap or reuse. `PublicPlant` carries `ownerId, species, support, assetId, stage, condition, width, depth, height, rotation, products`. Support is BlockPos, footprint and height in blocks, rotation in quarter turns, condition the current plant band. Products are ordered `{itemType, fill}` with empty, partial or full bands. At most 8 products. Existing owners use their authored pivots. A recruit stands centred on the support face. Keep exact public positions derivable. No hidden stores in observer projections.
- Require sorted `BlockWorld.plants` on full and partial downloads. Keep opening props and their mutable cleared/gather overlay. Suppress duplicate drawing, collision and harvesting of adopted props. A named entity's growth, resource and visual state project from the same owner. Remove the entity after withering finishes. Every recruit uses a fresh scenery ID, never one entity slot per tree.
- `BlocksChangedEvent` adds `cause=vegetation` and optional `plants: PlantEdits` with zero-based `part`, `parts`, sorted `upserts` and `removed`. Include plant changes on clear and gather in their own action event. One ordered diff per vegetation step. Split it in owner order into contiguous events of **64 owners** maximum, including their matching scenery changes. No empty diff, repeated owner or intervening event. Batch identity is epoch, tick and first seq. Only the last part advances the published block revision. Multiple action edits can follow in the same tick. The viewer stages through the matching summary. Preserve the existing 64 scenery changes, 8,192 props and 4,096 entity limits.
- Bound public plants at **32,768** active records, thus at most **65,536** distinct old/new keys or **1,024** parts in a replacement. Validate both the total and staged working size. Keep changes paginable across 500-event boundaries. Test a maximal batch with current queue, socket, backfill and private session limits. On overflow reject malformed input or reload from a verified full state. Never drop an edit or publish a prefix.
- Add `GatherParams.itemType` and visible `ObservedScenery.products` plus stage/condition. Multi-product species always require a selector. Hide unavailable alternatives. Never expose the seed bank or a remote stock through an error, prompt or action list.
- Private generated contracts extend LabStart, LabFrame and LabReport. `LabPlant.ownerId` replaces entity-only identity. Include support, age, stage, condition, light before and after shade, demands/grants, biomass, strongest constraint and competing demand. Selected-bed data includes litter, cohort counts and current owner or absence. Preserve 256 tiles and 64 nearby plants, with the selected one first. `LabVegetationSample` contains tick, per-species stage counts and mass, seed counts, births, losses by cause, harvest, canopy, nutrient transfers and residuals. Keep time series out of snapshots. `LabLineageEntry` records tick, source lot and ordinal, transition, parent and offspring references when present. Validate every external record.

### Population and accounting

Use one private `plantRecord` per owner plus sparse seed lots and litter grouped by W3 patch, then `compareBed` (Z, X, Y), species and release interval. Store progress and rates in permille, age in simulated milliseconds, water in mL with µL carry, mass in integer biomass units and nutrients in the current whole units. Persist every fractional accumulator. Use immutable opening reads and copy-on-write dirty pages in staged states. Rebuild derived spatial indexes on restore.

Limit a support to one stem, 64 viable seeds and 16 live cohorts. A patch holds at most 1,024 viable seeds. Merge only equivalent species and age lots, preserving ordinal intervals. Resolve up to eight releases per fruiting plant and a radius of 16 blocks. Cap queued work by these inputs, process every due individual exactly once. Unplaced seeds lose no mass silently. Export off-map losses, transfer expired or surplus on-site seeds to litter and count capacity denials separately. Reject invalid openings, stall recruitment at the global bound with a recorded capacity fault, and fail acceptance on **any technical saturation**, even if budgets balance.

Keep both identities exact after each batch. Soil + root uptake + excavation = opening soil + compost + returned litter nutrients. Soil + live (including crop) + seed + litter + exports = opening total + external additions. Returned litter and root uptake are internal transfers in the second equation. Biomass + harvested, respired, decomposed and exported mass = opening mass + photosynthetic production. A later compost placement is a new input. Preserve W3's separate whole and fractional water checks. Reject arithmetic overflow before mutation. Use one transaction to debit each transfer and credit its destination.

### Starting profiles for calibration

Numbers below are **proposed simulation parameters**. They are not measurements. Use the same species rules in both worlds. A world day is its manifest day. Times below are whole days at optimal conditions, represented internally in fixed point.

| Family | Sprout / young / mature days before next stage | First fruit window / max age / seed viability / litter days | Daily active water mL / nutrient units | Minimum light ‰ / mature shade ‰ / radius blocks | Seeds per release / reach blocks |
| --- | --- | --- | --- | --- | --- |
| Carrot, flax, wheat, herb | 1 / 2 / 2 | 2 / 24 / 45 / 3 | 2400 / 48 | 180 / 50 / 1 | 4 / 3 |
| Pioneer shrub, berry | 2 / 3 / 3 | 3 / 75 / 75 / 6 | 1200 / 6 | 300 / 160 / 2 | 5 / 6 |
| Oak, pine, birch, maple, round tree, apple, plum | 3 / 9 / 8 | 6 / 360 / 120 / 12 | 1800 / 4 | 100 / 540 / 4 | 4 / 10 |
| Mushroom | 1 / 1 / 2 | 1 / 18 / 30 / 2 | 400 / 2 | 30 / 0 / 0 | 3 / 2 |

- Seed cost 2 mass and 1 nutrient each. Germination needs 6 cumulative suitable hours. Suitable moisture bands in row order are 200–900, 180–900, 150–920, 450–940 permille. Use 12–32 °C for annuals, 6–34 for shrubs, 4–32 for trees, 8–25 for mushrooms. Mushroom light ceiling 350‰. Flood threshold 125 mm, grace 30 simulated minutes. Use W3's light and temperature activity curve and condition recovery as the starting point. Night pauses production. Let zero condition persist for two full days before lethal stress. Keep earlier submergence and dry intervals measurable.
- Potential production 24 mass/day at full activity, maintenance 1/day while alive, both with carry. Use the minimum resource satisfaction in permille, including effective light, suitability and actual grants. Zero demand imposes no grant penalty. Stage advancement requires accumulated productive time and at least 4, 12 and 24 mass at the three boundaries. A crop requires reserves in addition to retained stem mass. Reserve each seed once. A non-seed product costs 2 mass and 1 nutrient per item by default. Define explicit wood and reed costs in the same table in data. Charge once at reservation. On crop expiry release unharvested seed stock and move spoilage to litter. Trees and shrubs return to mature. Annuals and mushrooms wither. No withered uptake. Return litter linearly with carried remainders and settle the last quantum.
- Initial age, stage and reserves of founders are explicit opening stock, with age below the species limit. Retain the W3 carrot comparison starting condition and demand. Add variation through declared variants and initial cohorts. No deterministic mass death on the first anniversary. Use existing soil profiles, finite stocks and habitat limits. During pilots vary rate, duration, canopy radius and yield within ½–2×, germination thresholds within ±100‰ and thermal bounds within ±4 °C. Log each change. Expand those ranges only via a recorded design amendment.

## Execution

Run all commands in the worktree under `mise exec --` with `OPENAI_API_KEY`, operator database URLs and store paths unset. Run each named test on red and green. For combined commands, run both sides separately on red so the first failure cannot hide the second. A command with multiple checks must pass every check on green. After each task commit, record its SHA, exact commands, results, skips and review findings in the ledger and mark only completed boxes. Commit ledger updates separately by path. Stage only task paths and their generated outputs, run `git diff --cached --check` and use the specified commit subject. No milestone is complete on a protocol-only intermediate commit.

### Task 1 · Foundation · Freeze the public and private contracts

**Files.** Create `docs/adr/0015-vegetation.md`, `C/vegetation.schema.json`, `tests/contracts/w4_test.go`, `packages/contracts/test/vegetation.test.ts`. Modify `docs/adr/README.md`, `contracts/README.md`, `C/VERSION`, `C/{common,world-manifest,block-world,world-event,action-command,observation,lab-frame,lab-start,lab-request,lab-report}.schema.json`, `C/fixtures/`, `worlds/{island,fieldlab}/manifest.json`, `W/state.go`, `V/pipeline/island-blocks.ts`, the matching OpenAPI references and generated trees.

**Interfaces.** Consume protocol 5 definitions. Produce the shared types above, `VegetationConfig`, `StageProfile`, `PlantProduct`, `LabVegetationProbe`, `LabTraceSelection` and `LabVegetationPage` through the generator.

- [x] **Red.** `TestW4Boundary` and `W4 boundary` parse matching valid and invalid instances in both languages. Accept empty vegetation, mixed owner keys, the last 15-digit ID and an empty bed. Reject 5.0.0, missing arrays, ID aliases, 65 upserts and unknown fields in closed products. Parse ID boundaries in canonical order. Require `if validAlias || !validMillion { t.Fatal("scenery ID boundary") }` and `expect(accepted).toEqual(["scn_999999","scn_1000000"])` for the valid subset.

- [x] Run `go test ./tests/contracts -run W4 -count=1 && pnpm --filter @symbios/contracts exec vitest run -t W4`. Expect failure. 5.0.0 readers reject the new fixtures.

- [x] **Implement.** Record units, density, owner order, schedule, format and upgrade in ADR 0015. Define PlantKey by a pattern with the existing entity branch and canonical scenery branch. Use `itemType` slugs consistently. Specify private trace selection by support, species, cohort tick and ordinal. Generate with `make gen`. Migrate required shapes in manifests, literals, command examples, fixtures, schema registry and sample producers, including Go and TS block format checks in lockstep. Use empty arrays only for genuinely empty inputs or transient pre-activation builders. Define a bounded optional checkpoint tick in `LabRequest` and a results page with run digest, cursor and at most 256 generated samples. Do not enable the new law here.

- [x] **Green.** Repeat the focused command and require PASS. Run `make check-gen` and `pnpm -r run typecheck` too. Record old fingerprint fixtures for T2.

- [x] Commit `Define protocol 6 vegetation and experiment contracts`.

### Task 2 · Foundation and blocks · Verify every public mutation ★

**Files.** Create `internal/blocks/vegetation.go`, `internal/blocks/vegetation_test.go`. Modify `internal/blocks/{codec,volume}.go`, `packages/contracts/src/blocks.ts`, `packages/contracts/test/blocks.test.ts`, `tests/contracts/testdata/{make-block-vectors.mjs,block-vectors.json}`, `W/state.go`, `internal/blocks/format.go`, `V/blocks/store.ts`, `V/pipeline/island-blocks.ts`, `V/tools/{edit-streams,check-live-blocks}.ts` and all typed fingerprint call sites.

**Interfaces.** Consume `PublicPlant` and `StaticProp`. Produce `blocks.WorldFingerprint(chunks []string, bodies []contracts.WaterBody, props []contracts.StaticProp, plants []contracts.PublicPlant) string` and TS `worldFingerprint(chunks: readonly string[], bodies: readonly WaterBody[], props: readonly StaticProp[], plants: readonly PublicPlant[]): string`.

- [x] **Red.** `TestW4PublicDigest` and `W4 public digest` mutate only gathers left, cleared, stage, product band, footprint or owner membership, with identical chunk/water bytes. Each requires `expect(changed).not.toBe(original)`. Private mass changes leave it equal. Reject duplicate and descending IDs. Include a nonempty partial download.

- [x] Run `go test ./internal/blocks -run W4 -count=1 && pnpm --filter @symbios/contracts exec vitest run -t W4`. Expect failure. Scenery alone collides under the old hash.

- [x] **Implement.** Keep the old chunks+water computation private as the terrain digest. Feed SHA-256 the ASCII domain `symbios.w4` followed by a zero byte, raw eight terrain digest bytes and two counted arrays (props then plants). Use little-endian u32 counts, length-prefixed UTF-8 strings, signed little-endian i64 numbers and one-byte booleans. Per prop encode ID, cleared, gathers left (−1 absent). Per plant encode the T1 field order, support XYZ and counted product pairs. Prefix each array length and encode enum strings as text. Sort entity keys lexically before numeric scenery keys, and product slugs lexically. Reject unordered inputs before hashing. Use the first eight bytes as lowercase hex. Keep `Volume.Fingerprint()` terrain-only. Cache the combined digest on State by terrain digest and plant/prop mutation. Invalidate on any projection change. Update `RestoreVolume` and export constructors. Require full props and plants on partial merge. Regenerate independent vectors using `node tests/contracts/testdata/make-block-vectors.mjs` and current replay/export artifacts.

- [x] **Green.** Repeat the focused command and require PASS. Run `make check-gen` and `go test -count=1 -run TestIslandExportAgrees ./internal/blocks`. Verify both languages against the same fixed bytes.

- [x] Commit `Include scenery and plant state in world fingerprints`.

### Task 3 · World · Compile species and seed initial populations

**Files.** Create `W/{species,plants}.go`, `W/species_test.go`. Modify `W/{bundle,state,scenery,roots,fieldstate,copies,step}.go`, `R/worlddata.go`, `worlds/{fieldlab,island}/{manifest,entities}.json`, `L/layouts.go`, `V/pipeline/island-blocks.ts`.

**Interfaces.** Consume `contracts.VegetationConfig`. Produce `(*Bundle).compileSpecies() error`, `(*State).initPlants() error`, `(*State).plant(id contracts.PlantKey) (*plantRecord, bool)` and `(*State).publicPlants() []contracts.PublicPlant`.

- [x] **Red.** `TestW4Species` loads barren rock, the Field garden and named founders. Require one carrot per existing owner, `if ageMS < 0 || plantedTick > tick { t.Fatal("future founder") }`. Reject duplicate profiles, overlapping stems, unbound owners, cyclic stage errors, out-of-range products and seed-cost overflow.

- [x] Run `go test -count=1 ./internal/world -run TestW4Species`. Expect failure. Founders lack binding, or unsupported data loads.

- [x] **Implement.** Compile slug-indexed immutable profiles in `NewBundle`. Validate supports in `NewState` after volume, entities and fields exist. Use sorted plant records with one embedded root history. Adapt insertion, removal, cloning, hash and snapshot tests. Replace entity-only root storage, retain `RootAt` as the named-entity query into this one store. Project initial named plants in `V/pipeline/island-blocks.ts` and lab layouts. T14 factors this projection into its own file. Compare the download with the opening projection before returning `WorldData`. Fix the future carrot planting tick, bind oak and berry with explicit stage, stocks and age. Update generated fixtures from real starts. Keep the woodland data expansion in T14.

- [x] **Green.** Repeat the focused command and require PASS. Require exactly three named island plants and one Field garden founder. Verify any W3 cloned plot receives its own valid founder.

- [x] Commit `Compile vegetation profiles and bind initial plants`.

### Task 4 · World · Save full population and allocator state ★

**Files.** Create `W/{plantstate,plantstate_test}.go`. Modify `W/{copies,step,state,fieldstate,roots}.go`, `R/restore.go` and `cmd/runtime/main_test.go`.

**Interfaces.** Consume `plantRecord`. Produce `(*State).nextPlantID() (contracts.SceneryID, error)`, `(*State).validatePlants() error` and `(*plantState).clone() *plantState` using `MarshalCheckpoint`, `RestoreCheckpoint`, `Hash` and `Clone`.

- [x] **Red.** `TestW4PlantState` crosses the allocator boundary. Require `if got != "scn_1000000" { t.Fatal(got) }`. Mutate the clone’s lot, product and carry and prove the original hash is unchanged. Reject format 10, missing RNG, mixed owners, regressed allocator, invalid ages, duplicate supports and stocks out of balance.

- [x] Run `go test -count=1 ./internal/world -run TestW4PlantState`. Expect failure. The old checkpoint loses the new state.

- [x] **Implement.** Write format 11 including all continuation fields and a separate `NewRand(s.Seed ^ 0x57445f706c616e74)` stream. Store the next unused ordinal above all exports. Refuse exhaustion. Validate canonical order and references before rebuilding indexes. Preserve cleared original props and retire dynamic owners without growing tombstones. Include pending cohort and decay state. Save a single high-water ordinal so retired recruits need no permanent rows. Check every extant owner against its ceiling and prevent exhaustion at 999,999,999,999,999. Remove duplicate root checkpoint data. Extend serialization and corrupt-input tests whenever later tasks add state.

- [x] **Green.** Repeat the focused command and require PASS. Run `go test ./cmd/runtime -run Refus -count=1`. Require refusal before writes and equivalent hashes after restore.

- [x] Commit `Persist vegetation with checked ownership and allocation`.

### Task 5 · World · Divide scarce supplies by actual demand ★

**Files.** Create `W/{allocation,allocation_test}.go`. Modify `W/{roots,fields,soil,waterbudget,step,kernel}.go` and `W/soil_test.go`.

**Interfaces.** Consume `plantRecord`, `fieldPatch.zoneAt` and `rootDemand`. Produce `apportion(stock int64, demand []int64, interval uint64) []int64` and `(*State).allocateRoots(dtMS int64) error`.

- [x] **Red.** `TestW4Allocation` uses IDs in canonical order. Assert `slices.Equal(apportion(5, []int64{1,2,3}, 0), []int64{1,2,2})`. Equal demands `[2,2]` with stock 1 alternate `[1,0]`, `[0,1]`. Nutrient demands `[0,2]` give `[0,1]` either time. Reverse insertion, cross patch seams, split a zone and restore with a partial demand.

- [x] Run `go test ./internal/world -run "W4Allocation|Root|SoilExchange" -count=1`. Expect failure. An earlier ID takes the stock first.

- [x] **Implement.** Group by patch and current connected zone in `allocation.go`. Compute both demands from one opening sample before debiting. If oversubscribed use quotient and remainder of `stock*demand/total` with checked wide intermediates. Sort by descending remainder and rotate only tied eligible IDs by interval modulo tie size. Apply grants once, never exceed demand, preserve both carries, refresh activity and record per-owner limiting factors. Call this in place of `stepRoots` from `soil.go`. Propagate invalid arithmetic through `StepOutput.Err error` and `Kernel.Step` before commit. Until T7, store granted nutrients with the owner even if no growth system is installed.

- [x] **Green.** Repeat the focused command and require PASS. Require exact single-root W3 demand and no unexplained water or nutrient change.

- [x] Commit `Share each root zone fairly without a second withdrawal`.

### Task 6 · World · Budget biomass, crops, litter and soil return ★

**Files.** Create `W/{plantbudget,plantbudget_test}.go`. Modify `W/{waterbudget,fieldstate,plantstate,labmeasure}.go`.

**Interfaces.** Consume T5 grants. Produce `(*State).plantBudget() (plantBalance, error)`, `(*State).decayLitter(dtMS int64) error` and `(*State).checkPlantBalance() error` in `plantbudget.go`.

- [x] **Red.** `TestW4PlantBudget` starts with 7 soil nutrients, transfers 3 through root, crop, seed and litter, then returns 2 and exports 1. Assert `if soil != 6 || exports != 1 || residual != 0 { t.Fatal(balance) }`. Test exact last-quantum decay, stock overflow, duplicate transfer and checkpoint halfway through decay.

- [x] Run `go test ./internal/world -run "W4PlantBudget|WaterBudget" -count=1`. Expect failure. The old soil residual counts all uptake as permanently lost.

- [x] **Implement.** Introduce signed checked transfers with nonnegative source and destination balances. Include returned nutrients in both W3 stock-room checks and conservation. Add opening biomass, production, maintenance, decay, export, harvest and cause totals. Hold unavailable returns at the surviving bed. Use per-transfer counters for normal work and independent rescans in tests. Check each batch against these totals, including edits that occur outside a vegetation interval. Make each later mutation use this journal within the staged state.

- [x] **Green.** Repeat the focused command and require PASS. Verify every failure leaves the committed hash and ledgers untouched.

- [x] Commit `Reconcile plant biomass and returned nutrients`.

### Task 7 · World · Drive a carrot through the full lifecycle ★

**Files.** Create `W/{vegetation,growth,growth_test,seeds}.go`. Modify `W/{kernel,step,soil,actions,roots,plantstate}.go`.

**Interfaces.** Consume T5 opening samples and T6 transfers. Produce `VegetationSystem` implementing `Scheduled` with `Name() string` returning `vegetation`, `Spec() SystemSpec`, `Cadence(*State) int`, `Dirty(*State) []int` and `Step(*State, *StepOutput)`, `(*State).growPlant(p *plantRecord, dtMS int64) error` and `(*State).vegetationStep(out *StepOutput) error`.

- [x] **Red.** `TestW4Growth` steps the real kernel with a supplied viable carrot seed and five-minute intervals. Assert `slices.Equal(stages, []string{"seed","sprout","young","mature","fruiting","withered"})`. Cover paused growth at night, short versus prolonged flooding, blocked growth, gradual recovery, old age and no uptake after withering. Compare ordered events and state hashes for two runs with the same seed and inputs.

- [x] Run `go test ./internal/world -run "W4Growth|Kernel" -count=1`. Expect failure. Condition changes but stages do not advance.

- [x] **Implement.** Implement the profile and carry rules in `growth.go`. In `seeds.go` implement the suitable-hours counter and single uncontested germination used by T8. Hold mature crop for the declared window. Record finite release intents and separate remaining stem and crop stock. Process death once, transfer litter and remove the decayed owner. Add `FacetVegetation`, register it in `knownFacets`, declare reads of blocks, liquids, fields, entities, scenery and vegetation, writes to fields, entities, scenery, vegetation and blocks, and `blocks_changed` emission, set soil 2 after rain, vegetation 1 after soil and liquids, and actions 3 after liquids and vegetation, and use T5's step errors. Use `SoilSystem` cadence and dirty occupied patches. Test with the ordered kernel here. Activate production only in T13.

- [x] **Green.** Repeat the focused command and require PASS. Verify every transition including one mature return for a perennial fixture and deterministic restoration at each stage.

- [x] Commit `Advance growth and finite reproduction under the scheduled kernel`.

### Task 8 · World · Disperse seeds and arbitrate establishment ★

**Files.** Create `W/seeds_test.go`. Modify `W/{seeds,growth,vegetation,plantstate}.go`.

**Interfaces.** Consume release intents, T4 allocator and T6 journal. Produce `(*State).disperse(p *plantRecord, n int) error`, `(*State).settleRecruits(dtMS int64) error` and `(*State).seedTransitions() []seedTransition` for T16.

- [x] **Red.** `TestW4Seeds` checks a paid release of four seeds. Assert `if banked+lost+exported != 4 || sameStepBirths != 0 { t.Fatal(totals) }`. Check viability expiry, no sources, full bank, off-map losses, traversing a roof, stable winners under shuffled insertion, parent death, numeric rollover and a fertile second generation.

- [x] Run `go test ./internal/world -run "W4Seeds|W4Growth" -count=1`. Expect failure. No viable seed reaches an unoccupied bed.

- [x] **Implement.** Draw bounded offsets in owner then release order. Use the current scalar wind speed to bias distance within the configured radius, without inventing direction. Use integer block offsets, discard zero distance and cap the number of draws per release, including failed destinations. Clip trajectories at intervening solid faces and resolve the first exposed landing from the incoming side. Canonicalize candidates before drawing priority. Mature cohorts independently, allow only opening lots to germinate, preserve equivalence classes and retain losing viable seeds. Stage fresh IDs only for winners. Log compact ordinal ranges for release, merge, expiry, germination and loss, discarded after the lab observer reads the interval.

- [x] **Green.** Repeat the focused command and require PASS. Prove RNG, mass and event identity across checkpoint at release, including no descendants in an empty control.

- [x] Commit `Disperse finite seed lots and resolve simultaneous germination`.

### Task 9 · World · Apply crown shade and reserve solid growth ★

**Files.** Create `W/{canopy,canopy_test}.go`. Modify `W/{allocation,vegetation,seeds,blocknav,sight,walk_path,movement}.go`.

**Interfaces.** Consume the frozen population, existing `blockBox` and `FieldAt`. Produce `(*State).plantLight(bed Cell, height int, self contracts.PlantKey) int64` and `(*State).reserveGrowth(intents []growthIntent) []growthDecision`.

- [x] **Red.** `TestW4Canopy` starts with light 800‰, two taller contributions of 160‰ and 540‰ and expects `if got != 240 { t.Fatal(got) }`. Exclude self, equal-height crowns and separate roof layers. Include a dying tree until the next interval. Contest one support with a recruit and an expanding stem. Place a moving creature across the future trunk edge.

- [x] Run `go test ./internal/world -run "W4Canopy|Sight|Movement|Navigation" -count=1`. Expect failure. Crowns do not affect available light or changing clearance.

- [x] **Implement.** Use a patch index of intersecting crowns. Multiply opening light by `max(0,1000−sumShade)/1000`, flooring once. Shade only connected vertical space. Precompute light for seeds and roots in soil before grants. Reserve current occupants first, then all expansion and establishment intents together in `compareBed` order with seeded priority on equal claims. Reserve each entire footprint or deny the change. Losers keep their viable seeds or current size and pay normal costs. Recheck headroom on the settled terrain. Test actual current creature and structural volumes. Keep blocked plants at the old size. Atomically invalidate affected navigation, sight and path pages. Replan from the true moving pose.

- [x] **Green.** Repeat the focused command and require PASS. Require identical evaporation and rain credit with only plant shade changed and no partial trunk on denial.

- [x] Commit `Resolve canopy competition and physical growth on layered supports`.

### Task 10 · World · Transfer reserves through digs and building ★

**Files.** Create `W/{plantedits,plantedits_test}.go`. Modify `W/{edit,soiledit,fields,fieldterrain,plantstate,scenery}.go`.

**Interfaces.** Consume `plantBalance`, `Cell` and T9 occupancy. Produce `(*State).editPlantBed(bed Cell, excavated bool) error` in `plantedits.go` and hook it into accepted cell writes.

- [x] **Red.** `TestW4PlantBed` covers a buried lot with 3 nutrients, a deck and an overlapping zone split. Assert `if excavatedDelta != 3 || upperBedSeeds != 0 { t.Fatal(report) }` for a fixture with zero loose soil stock. Repeat an uncovered decay and an inventory rejection. Dig a supporting cell while a living trunk occupies it.

- [x] Run `go test ./internal/world -run "W4PlantBed|SoilEdit|Dig|Build" -count=1`. Expect failure. Edits orphan, duplicate or teleport stored nutrients.

- [x] **Implement.** Preserve surviving support identity and buried ages on cover. Disallow germination while covered. Hold inaccessible returns until uncovering. Debit seed and litter stock once on actual support excavation, separate from W3 soil exports. Preserve rejection of unsupported actors or props, clear living occupants through existing legal actions, and recompute affected zone memberships before the next grant.

- [x] **Green.** Repeat the focused command and require PASS. Verify split, rejoin, failed edit and checkpoint variants with independent ledgers.

- [x] Commit `Keep seed and litter balances attached to their support`.

### Task 11 · World · Expose and harvest only real stock ★

**Files.** Create `W/{harvest,harvest_test}.go`. Modify `W/{scenery,observe,inventory,lifecycle,actions,edit}.go`, `scripts/examples/dig-and-build.json` only if a product choice becomes necessary.

**Interfaces.** Consume `contracts.GatherParams`, T3 records and T6 costs. Produce `(*State).gatherPlant(id contracts.SceneryID, item contracts.Slug, limit int64) (contracts.ItemStack, error)` and `(*State).clearPlant(id contracts.SceneryID) error` inside the normal action transaction.

- [x] **Red.** `TestW4Harvest` admits fruit, deletes its availability by advancing the crop window, then finishes the action. Require `if sapAfter != sapBefore || credited != 0 { t.Fatal("substituted product") }`. Test sap selection, absent selector, stale ID at reused support, one visible of two products, wall/door, out-of-reach, capacity failure and duplicate command.

- [x] Run `go test ./internal/world -run "W4Harvest|Gather|Clear|Observe" -count=1`. Expect failure. The current scenery-only counters cannot select or deplete a real crop.

- [x] **Implement.** Resolve original and dynamic scenery through one owner lookup. Derive products and allowed actions only after visibility and reach filtering. Bind selected item and maximum quantity. For the internal helper use limit 1 if omitted, and the empty item slug only for an unambiguous target. Revalidate on start and completion. Transfer finite crop or sap once and update yield bands. Clearing exports its declared bundle and leaves the remaining litter and independent seeds. Keep ordinary quarry uses working. Do not reveal unseen stocks in errors. Remove inert regeneration for adopted plants and retain W5 boundaries.

- [x] **Green.** Repeat the focused command and require PASS. Repeat after a save mid-command. Require only the six implemented action kinds and identical observations when hidden fertility alone changes.

- [x] Commit `Select visible harvests and debit the chosen stock exactly once`.

### Task 12 · World · Publish complete, ordered plant edits ★

**Files.** Create `W/{plantdiff,plantdiff_test}.go`. Modify `W/{state,scenery,edit,vegetation,harvest,copies}.go` and `R/runtime.go`.

**Interfaces.** Consume T1 `PlantEdits`, T2 digest and T3 projections. Produce `(*State).emitPlantChanges(out *StepOutput) error` and extend `(*State).StampBlocks(seq contracts.EventSeq, e *contracts.BlocksChangedEvent) error`.

- [x] **Red.** `TestW4PlantDiff` changes 65 owners with 63 upserts and 2 removals. Require `if len(parts) != 2 || firstCount != 64 || lastCount != 1 { t.Fatal(parts) }`. Check interleaving with flow before and clear after, no public event for fractional progress, stock band and owner disappearance.

- [x] Run `go test ./internal/world -run "W4PlantDiff|Blocks|Scenery" -count=1`. Expect failure. A plant-only change leaves the summary unchanged.

- [x] **Implement.** Compare dirty owners against opening public values. Sort once and split per the shared format. Coalesce scenery effects with the same owner. Handle action plant changes in the corresponding action edit, never again on the next vegetation step. Advance summary only at a validated final segment. Synchronize named entity projections, full and partial downloads and cached fingerprints. Reject impossible segmentation or unsorted IDs before publication.

- [x] **Green.** Repeat the focused command and require PASS. Compare reconstructed and fresh downloads after each completed batch and require no changes to terrain-only revisions.

- [x] Commit `Publish fingerprinted plant replacements and removals atomically`.

### Task 13 · Runtime · Activate one schedule and prove recovery ★

**Files.** Create `R/vegetation_restart_test.go`, `cmd/runtime/vegetation_test.go`. Modify `R/{runtime,restore,lab,stream,worlddata,systems_test,worldlog_parity_test}.go`, `cmd/runtime/{main,breach_test,restart_test}.go`, `W/{kernel,step}.go` and `internal/api/stream.go` where frame delivery is bounded.

**Interfaces.** Consume T4 checkpoint and T12 batches. Produce `runtime.ProductionSystems() []world.System` in shared order before `withActions`, and the existing `RunLabWithInputs` and `Restore` paths using that exact schedule.

- [x] **Red.** `TestW4Restart` and `TestW4Schedule` compare uninterrupted and crash/replay hashes and semantic events through germination, cohort merge, harvest and decay. Require `if snapshotAfterFailure.Blocks != snapshotBefore.Blocks || framesPublished != 0 { t.Fatal("uncommitted publication") }`. Inject a failed commit with 65 changes, truncate a batch and corrupt each schedule field.

- [x] Run `go test -count=1 ./internal/runtime ./cmd/runtime -run "W4|Restart|Schedule|Parity"`. Expect failure. The production registry lacks vegetation.

- [x] **Implement.** Use only `ProductionSystems` in runtime and experiment paths, preserving pinned rain injection. Bind exact phases. Exercise the installed script on the 100 ms clock and a shifted test world at another allowed cadence. Validate event parts in `stampEvents` before commit. Reject a checkpoint cursor in a partial batch. Do not expose partial batches under slow-subscriber backpressure. Replay recorded commands and full inputs, allowing only epoch and wall metadata to differ. Verify store refusal before writes under a mismatched protocol, bundle or law and compare private run and production snapshots. Keep smoke deadlines and the revision-based pond check.

- [x] **Green.** Repeat the focused command and require PASS. Run `make db-test` on a disposable local PostgreSQL ≥16 instance with `GOFLAGS=-v` and verify no database skips. Run `TestW4Restart` in both stores, including scripted harvesting in a supported trial fixture. Require file/PostgreSQL parity plus restored event order.

- [x] Commit `Run vegetation on the shared kernel and replay entire batches`.

### Task 14 · 3D and World · Bind the woodland and preserve authored variants

**Files.** Create `V/pipeline/plant-founders.ts`, `V/pipeline/plant-founders.test.ts` and `R/woodland_test.go`. Modify `V/pipeline/{island-authoring,island-blocks,build-assets}.ts`, `assets/source/terrain/{island-sites.json,island.terrain.ts}`, `worlds/{island,fieldlab}/manifest.json`, `assets/runtime/world/island.blocks.json.gz` and generated asset catalog.

**Interfaces.** Consume T3 compiled bindings and T13 runtime. Produce `openingPlants(manifest: WorldManifest, props: readonly StaticProp[]): PublicPlant[]` in `plant-founders.ts` and opening parity through `runtime.LoadWorld`.

- [x] **Red.** `TestW4Woodland` and `W4 woodland` audit the input export. Require `if adopted != 1233 || named != 3 || duplicateStems != 0 { t.Fatal(audit) }`. Preserve small and tall pines, birch, maple, round trees, shrubs and apple trees. Six giant mushroom landmarks have no roots. A swapped species binding must fail.

- [x] Run `go test -count=1 ./internal/runtime -run W4Woodland && pnpm --filter @symbios/web exec vitest run -t "W4 woodland"`. Expect failure. Static trees consume no supplies.

- [x] **Implement.** Bind pioneer shrub and oak first. Split mixed kinds by species and stage without changing original IDs or static prop order. Retain pivots, look, collision and yields as far as legal. Audit supports and overlaps with the actual Go index. Fix invalid sites in authored data and record each before/after position. Never tune a law to a landmark. Adjust sequence fixtures where public ecological events change event counts. Keep the original physics assertions unless measured equilibrium actually changes. Rebuild through `pnpm --filter @symbios/web assets`. Require exact Go and TS opening values. Query each trunk once for placement, sight and root demand.

- [x] **Green.** Repeat the focused command and require PASS. Run `pnpm --filter @symbios/web assets:check` and `go test ./cmd/runtime -run "Script|Breach" -count=1`. Inspect changed starter placements and the oak path.

- [x] Commit `Adopt the authored woodland with stable species and supports`.

### Task 15 · Lab and World · Prove every material with a legal interaction

**Files.** Create `L/{harvest,harvest_test}.go`. Modify `L/{layouts,experiments}.go`, `worlds/fieldlab/manifest.json`, `assets/source/flora/` producer definitions and catalog registration in `V/pipeline/build-assets.ts`.

**Interfaces.** Consume `runtime.NewLabWorld`, `runtime.LabInputs` and T11 actions. Produce `harvestTrial(product contracts.Slug, arm string) (runtime.WorldData, runtime.LabInputs, error)` in `harvest.go`.

- [x] **Red.** `TestW4Products` enumerates the table below. For each item run an eligible, immature, depleted and inventory-full case. Require `if delta != expected || !balanced { t.Fatal(item, delta) }`. Re-run a harvested and untouched pair through seed release and compare viable offspring.

- [x] Run `go test ./cmd/worldlab -run TestW4Products -count=1`. Expect failure. The catalog lacks a playable source for one or more requested products.

- [x] **Implement.** Use ordinary species profiles in translated Field garden plots. Place a scripted actor in reach, advance to the declared window and gather or clear. Supply inventory through the opening fixture only. All subsequent edits require commands. Preserve finite tap and crop costs, stage visuals and supported product choices. Add each missing producer using an existing suitable model or an authored fine-voxel variant. Ensure all products are present in the loadable trial and usable by a real command.

- [x] **Green.** Repeat the focused command and require PASS. Require no misspelled or declaration-only yield, no clipping and no free output on repeat or removal.

- [x] Commit `Exercise the full vegetation material catalog through actions`.

### Task 16 · Lab · Trace one lineage without steering the world ★

**Files.** Create `W/seedtrace.go`, `R/{lineage,lineage_test}.go`. Modify `R/lab.go` and `W/seeds.go`.

**Interfaces.** Consume ordered `seedTransition` ranges from T8. Produce `(*State).VisitSeedTransfers(visit func(SeedTransfer))` and `(*lineage).advance(s *world.State) []contracts.LabLineageEntry`. Pass `contracts.LabTraceSelection` through `LabInputs` and save the trace cursor in `LabCheckpoint`.

- [x] **Red.** `TestW4Lineage` selects the second sibling, merges two equal-age lots, restores immediately, then loses the selected descendant. Assert `if hashOn != hashOff || eventsOn != eventsOff || !slices.Equal(trace, resumed) { t.Fatal("observer effect") }` using canonical digests and ordered trace IDs. Compare the next RNG word too.

- [x] Run `go test ./internal/runtime -run "W4Lineage|LabInputs" -count=1`. Expect failure. An ordinal cannot be recovered after a merge.

- [x] **Implement.** Expose detached, in-process ranges only. Hold the selected ordinal in a lab-only cursor, never in `State`. Use zero-based lot ordinal in parent and release order, remap the selected offset through stable splits, track first viable offspring even when it later fails, and terminate with a cause. Bound to 32 generations with an explicit limit marker. Bind selection and continuation to the lab checkpoint digest outside `State.Hash`. Reject a changed selection. Resume before emitting the first post-checkpoint sample.

- [x] **Green.** Repeat the focused command and require PASS. Verify the original world hash, event cursor, RNG and sibling results are identical with tracing disabled.

- [x] Commit `Follow a designated seed lineage across merges and restart`.

### Task 17 · 3D · Stage plant updates and resync atomically ★

**Files.** Create `V/blocks/{plant-batch,plant-batch.test}.ts`. Modify `V/blocks/{events,store,sync,ground}.ts`, `V/stream/{driver,world-store,field-session}.ts`, `V/render/publication-gate.ts`, `V/tools/{check-live-blocks,edit-streams}.ts` and adjacent sync tests.

**Interfaces.** Consume T12 and T13. Produce `PlantBatch.push(event: WorldEvent): readonly WorldEvent[] | undefined`, `PlantBatch.reset(): void` and `BlockStore.plant(ownerId: PlantKey): PublicPlant | undefined`.

- [x] **Red.** `W4 batch` and `W4 resync` replay a 65-owner batch across an event-page boundary. Require `expect(published).toHaveLength(0)` after part zero and exactly one coherent replacement at the matching summary. Lose or reorder part one, begin mid-batch, change epoch, queue a gather during download, or flip just one plant at the correct seq. Require verified reload and no partial drawing.

- [x] Run `pnpm --filter @symbios/web exec vitest run -t "W4 batch|W4 resync"`. Expect failure. The current event decoder discards plant data and gather counts.

- [x] **Implement.** Preserve all mutable overlay fields. Stage complete batches into a candidate mirror with spatial indexes, recompute the joined fingerprint and publish only through the matching snapshot cursor. Preserve action events after the vegetation batch. Wait for a missing tail only until a later cursor proves a gap or the existing stream timeout expires. Drop staging on reconnect. Update `V/blocks/test-authority.ts` with complete authoritative event data. Use the current verified reload and backfill paths, including partial downloads and late joins. Exercise 1,024 parts.

- [x] **Green.** Repeat the focused command and require PASS. Run `pnpm --filter @symbios/web run fixtures:check`. Verify a fresh store and an incrementally updated store give the same collision and visibility answers.

- [x] Commit `Verify complete vegetation batches before scene publication`.

### Task 18 · 3D · Show growth, fruit, canopy and death

**Files.** Create `V/render/{vegetation,vegetation.test}.ts`. Modify `V/render/{props,entities,island-scene,scatter,contact-shadows,follow-occlusion,shadow-refresh,field-overlay}.ts` and `assets/source/flora/` stage models.

**Interfaces.** Consume T17 `BlockStore.plant`. Produce `VegetationLayer.sync(store: BlockStore, changed: readonly PlantKey[]): void` and `VegetationLayer.dispose(): void`.

- [x] **Red.** `W4 growth visuals` loads each phase and asserts `expect(instances.filter(i => i.ownerId === owner)).toHaveLength(1)` using a count of logical instances in the actual scene graph, zero for retired individuals. Test a roof, overlapping crowns, a regrown ID, emptied fruit stock, camera cutaway and disposal.

- [x] Run `pnpm --filter @symbios/web exec vitest run -t "W4 growth visuals"`. Expect failure. Adopted originals are drawn twice or recruits never appear.

- [x] **Implement.** Use fine-voxel seedling leaves, young stems, mature silhouettes, visible fruit or seed heads and withered litter. Show an unoccupied seed bed via the private probe only, with no public seed marker. Use authored trunk stages and grouped, instanced crown variants. Preserve pivot, yaw and support. Hide original adopted meshes and decorative scatter at occupied supports. Patch dirty instance groups and shadow/occlusion caches only. Cosmetics may interpolate a committed state, never determine a transition.

- [x] **Green.** Repeat the focused command and require PASS. Run `pnpm --filter @symbios/web build` and `pnpm --filter @symbios/web assets:check`. Capture the same bed through emergence, fruiting and replacement.

- [x] Commit `Render individual plant stages from committed public state`.

### Task 19 · Lab · Run paired ecology cases and stream evidence

**Files.** Create `L/{vegetation,vegetation_cases,vegetation_csv,vegetation_test}.go`, `W/plantmeasure.go`. Modify `L/{main,layouts,experiments,report}.go`, `R/lab.go` and `W/labmeasure.go`.

**Interfaces.** Consume T13 `runtime.RunLabWithInputs`, T15 trials and T16 trace. Produce `runVegetation(args []string, progress io.Writer) error`, `vegetationCase(name, arm string, seed uint64) (runtime.WorldData, runtime.LabInputs, error)` and `(*world.State).VegetationSample() contracts.LabVegetationSample`.

- [x] **Red.** `TestW4Cases` runs the case matrix below. Assert `if tick != requested || residual != 0 || counted != observed { t.Fatal(row) }`. Detect a missing intermediate seed loss even when final totals agree. Require no new plants in the empty control, no loss hidden by averaging and no creature in reference runs.

- [x] Run `go test -count=1 ./cmd/worldlab -run "W4Cases|Hydrology"`. Expect failure. The CLI has no vegetation entry point.

- [x] **Implement.** Implement `worldlab vegetation -case NAME -seed N -out NEW_DIR` with optional `-ticks N`, `-sample-every N` and `-arm ARM`. Default to every arm and a 3,000-tick period. Pin tick zero, final tick and all boundaries. Write authenticated session checkpoints once per simulated day and at designated transitions. Bind each to the run, tick, cursor, law order and original inputs. Use an explicit immutable input manifest and SHA-256 file digests in the arm report. Record the configured comparison region and per-support occupancy rows used in T21. Validate before creating output, refuse overwrite. Use one Go kernel for all steps. Stream CSVs and validated JSON, checkpoints, causes and event digests. Include every transfer interval in balance checks even if sampling is coarser. A shortened run must say incomplete and cannot pass a release gate.

- [x] **Green.** Repeat the focused command and require PASS. Repeat a short case in a fresh directory and byte-compare deterministic result tables. Compare with and without instrumentation.

- [x] Commit `Run reproducible vegetation experiments and stream measured outcomes`.

### Task 20 · Lab and 3D · Inspect a pinned support and compare charts ★

**Files.** Create `L/{vegetation_view,vegetation_view_test}.go`, `V/dev/{vegetation-charts,vegetation-charts.test}.ts` and `V/tools/check-vegetation.ts`. Modify `L/{view,projection}.go`, `R/{worlddata,lab}.go`, `V/dev/{hud,main,readings}.ts`, `V/stream/{field-session,lab}.ts`.

**Interfaces.** Consume T17 verified store and T19 run identity. Produce `(*fieldView).projectVegetation(s *world.State, bed world.Cell, frame *contracts.LabFrame)` and `mountVegetationCharts(host: HTMLElement, samples: readonly LabVegetationSample[], seek: (tick: number) => void): () => void`.

- [x] **Red.** `TestW4FieldView` and `W4 charts` inspect birth, death, empty bed and new owner on one support with the same X/Z under a deck. Require `expect(selectedTick).toBe(72000)` after a chart pick at that sample. Reject another run’s curve, cursor mismatches, out-of-range seeks, malformed sample order and hidden data on the live endpoint.

- [x] Run `go test -count=1 ./cmd/worldlab -run W4FieldView && pnpm --filter @symbios/web exec vitest run -t "W4 charts"`. Expect failure. Current field probes identify only initial entities.

- [x] **Implement.** Extend `worldlab view` with `-case`, `-arm`, `-seed` and optional `-results DIR` for one pinned local arm. Validate bundle, run identity, inputs, laws, checksums and sample order. Serve paged generated records only from loopback under `/v1/lab/vegetation`, with no client filesystem path. Use the existing lab-only proxy. Do not expose results on the live server. Draw linked SVG biomass, abundance, richness and share curves with keyboard and pointer seeking, accessible numeric rows and explicit empty-state labels. Retain the four-tab limit, bundle validation and 8,192-event guard. Keep the 3,000-tick live request cap. For long jumps, load the nearest verified prior checkpoint on a new connection via the generated lab request, send a fresh baseline from that exact committed state and replay the tail. A backwards jump starts a new epoch. Never cross runs or accept a client path. Match all four identity fields before showing readings. Show the pinned bed, limiting factor, pre/post light, competitor demand, grants, cohort counts, litter and lineage. Preserve compact mobile controls and pause/step/reconnect.

- [x] **Green.** Repeat the focused command and require PASS. Run the real-browser procedure below on the normal lineage export, then the dry arm and the layered trial. Match probe, rendered identity and chart values to exported samples, including a failed lineage.

- [x] Commit `Link the private plant inspector and real ecology charts to replay`.

## Trial definitions and release gates

### Producers for T15

Every row needs a successful inventory delta and matching reserve debit. Species names are data. Preserve existing scenery action definitions on unrelated props.

| Source | Gather while available | Clear yield where applicable |
| --- | --- | --- |
| Carrot, wheat, flax | `seed.carrot`, `seed.wheat`, `seed.flax` from their respective crops | Yield `material.wheat` and `material.flax_fibre` from mature stems. |
| Shrub, berry, herb, understory fungus | `material.reed`, `seed.berry`, `food.berry`, `material.herb`, `material.mushroom` from the corresponding producer | Shrub retains reed yield. |
| Oak, apple, plum, pine | Oak gives `seed.oak`, `food.nut` and `material.sap`. Apple gives `seed.apple` and `food.apple`. Plum gives `food.plum`. Pine gives `material.resin`. | Young tree gives `material.sapling`. Mature trees give `block.log` and `material.bark` within declared stocks. |

For the selector test use two products on the same plant. Configure a finite fruit and sap combination in the trial. Use the species product definition for duration and stock costs. Verify ripe fruit is removed by harvest, unpicked seeds disperse and tapping never creates another crop.

### Cases for T19

Each arm fixes seed, opening stocks, geometry, forcing, actor input and sample region before tick zero. Vary only the named factor. Store the exact input digest, versioned schedule, roster and comparison ticks. Keep the installed island and Field garden clock. A short run is a diagnostic.

| Case | Arms and minimum proof |
| --- | --- |
| `lineage` | `seeded`, `empty`, `dry`, `untracked`. Follow one known carrot lot for 60 days. Require each lifecycle transition, a fertile descendant on another support, at least one failed seed, litter return and identical simulation history without tracing. |
| `competition` | Separate matched single/shared pairs for water and nutrients. Reverse IDs. Hold soil fixed across open/shaded and blocked/unblocked pairs. Record exact demands, grants, shade and denied expansions. Run 10 days. |
| `grove` | `bank`, `parents`, `both`, `neither`, `flood`. Run real clear commands against a mature stand before the next seed release. Start recording after the last successful clearance. Stop interventions. Leave the actor idle outside the gap. Bound parental reach and exclude other source paths from the controls. Use pre-existing groundwater and topography in the flooded comparison. Follow for 180 days. |
| `geometry` | Shift a small terrain across a patch boundary and rotate 90° with corresponding inputs. Compare budgets, habitat eligibility and recovery bounds. Exercise decks, new ground, edge loss, buried lots, a removed support and a bare world. Random paths may differ. |
| `products` | Run every T15 producer and rejection control, including later seed counts on a matched unharvested plant. |
| `forest-island`, `forest-basins` | Creature-free, no commands or pinned rainfall, 180 days each. Use the installed island and independently shaped basins. Fix an open 8 × 8 support region at setup with eligible parents in reach and an adjacent reference stand. Seed the independent catchment with shrub and tree parents in its opening data. Choose it by deterministic habitat and clearance criteria applied to the opening bundle. Save bed lists before running. Keep the existing opening geometry. If no eligible region exists, report that before calibration. |

Use stable arm slugs. In `competition` use `water-single`, `water-shared`, `water-swapped`, `nutrients-single`, `nutrients-shared`, `nutrients-swapped`, `open`, `shade`, `blocked`. In `geometry` use `base`, `shift`, `turn`, `deck`, `edge`, `burial`, `bare`. Product arm names are product slug plus case suffix. For `scale` use `sparse`, `dense`, `expanded`.

For every arm write `report.json`, `occupancy.csv`, `population.csv`, `budgets.csv`, `transfers.csv`, `samples.jsonl`, `lineage.jsonl`, `checkpoints.json` and a semantic event digest. Use the generated report, sample, lineage and checkpoint-reference contracts. Keep internal Go checkpoint bytes local and authenticate them against the original run. Stream stable rows in tick, region, species, stage order, include zero counts for extinct species, and keep elapsed time and memory outside comparable data. A failure records the first tick, bed and cause. Never overwrite a diagnostic directory.

### Freeze before validation

Proposed release thresholds below must be checked against measured pilots. T21 records the final values, profiles, exact region lists, scenario inputs and hashes in the ledger **before** T22 sees any held-out output. Keep old results, explain changes and rerun affected pilots. A failed frozen run is evidence. A new calibration requires a new freeze and unused validation seed.

- Use pilot seed **20261211** only. Freeze 1 used **20261207** twice from scratch and held-out **20261219** once per reference layout. After its failure, Freeze 2 uses **20261208** twice and **20261220** once on each layout, as recorded below. A 12-hour day at 100 ms gives 432,000 ticks. Three 60-day years give **77,760,000 ticks per run**, with **25,921** regular samples including tick zero. Stream all ticks. Ignore no drought or flood interval.
- Require pioneers by day 30, a fresh tree ID within the unassisted gap by day 90 and at least 25% of eligible gap ground covered by live tree crowns by day 150, sustained for 10 consecutive days. Use the same relative window following scripted clearance. Compute canopy as the union of the eligible support faces under living tree crowns per daily sample. In the `both` and reference runs the dominant gap group must change from pioneer to tree. Require each to hold over half of nonzero gap biomass for five consecutive daily samples in that order. Bank-only and parent-only must each recruit a tree. Neither-source control has zero recruits. Record any failed recovery in flooded ground. Require lower recruitment or prolonged stress versus the matched unflooded control.
- Globally on each reference layout require at least two species with independently established offspring and overlapping generations, each with at least three established individuals at the end of each of years 2 and 3. At least two species each hold ≥5% of live biomass on ≥30 days of the final year. Report local extinctions, immigration, raw counts, richness and shares. Require zero residuals at each check. Fail on artificial saturation, unobserved transfer, missing sample, forced respawn, loss of diversity or replay drift.
- Compare 100,000 ticks at equal settings on the W3.1 baseline and W4, then cold and mature vegetation at equal density on 1× and 4× empty surrounding area. Require identical active-support work for unchanged local conditions, zero full-world plant scans on quiet ticks, no retained history per tick and zero new roots for landmarks. Pilot ceilings on the same host are 2× baseline peak RSS and checkpoint bytes for the island, ≥50% of baseline headless throughput and warm p95 ≤33.3 ms at 1440 × 900 balanced. Measure throughput, p95/p99 frame interval, memory, serialized sizes, event bytes/day, maximum parts/tick and restore latency. Record machine and build. Use a comparable same-host W3.1 run for ratios. Never hide a breach by dropping samples.

### Task 21 · Lab and World · Pilot, measure and freeze the gate ★

**Files.** Create `W/plantcost_test.go`, `L/{vegetation_verify,vegetation_verify_test}.go`, `docs/superpowers/plans/2026-12-12-world-4-calibration.md`. Modify `W/labmeasure.go`, `L/{main,vegetation,vegetation_cases}.go`, calibrated profiles and this plan’s freeze record.

**Interfaces.** Consume T19 reports and T20 captures. Produce `verifyVegetation(dir string) error` and `worldlab verify-vegetation -out DIR` for a run directory with its arms. `worldlab vegetation -case scale` supplies the matched sparse/dense windows.

- [x] **Red.** `TestW4Verification` removes a middle row, zeros a failing final species, invents a seed, shifts a gap, swaps a digest and forces saturation separately. Every altered run requires `if err == nil { t.Fatal("accepted corrupt evidence") }`. `TestW4LocalWork` asserts `if localVisits != expandedVisits { t.Fatal("map-wide growth work") }` for an identical inhabited core.

- [x] Run `go test -count=1 ./internal/world ./cmd/worldlab -run "W4Verification|W4LocalWork"`. Expect failure. No independent verifier rejects these results.

- [x] **Implement.** Independently recompute all conservation totals, offspring links, gap occupancy, dominance durations and technical denials from exported rows. Include daily support occupancy and per-species mass in the fixed gap. Reject partial histories, invalid input digests or missing transitions. Run pilot commands below. Measure W3.1 by building from a clean `git archive 36a9729` export in a disposable directory. Use `worldlab weather -ticks 100000 -sample-every 3000 -csv FILE -summary FILE` with separate output files per version. Measure checkpoint bytes at that tick from identical test harnesses using `RunLabWithInputs`. The hydrology island case requires two complete years. Keep pilot observations separate from frozen gates.

- [x] **Green.** Repeat the focused command and require PASS. Use pilot subdirectories for tuning, retain failed receipts, and repeat every final pilot arm and the browser proof on the frozen candidate. Record the exact calibration, evidence paths, seed commitments and limits in both freeze locations. Require the ★ review to check the freeze before opening the validation inputs.

- [x] Commit `Freeze measurable succession and resource gates after pilots`.

### Task 22 · Integration · Verify the frozen multi-year runs and close W4

**Files.** Create `scripts/verify-vegetation.sh`. Modify `apps/web/scripts/smoke-check.ts`, `scripts/smoke.sh`, `README.md`, `docs/architecture.md`, `contracts/README.md`, `apps/web/src/scene/README.md`, `docs/wiki/{lab,roadmap,architecture,world,simulation,actions,materials}.md`, `docs/wiki/.vitepress/reference.mjs`, `docs/superpowers/plans/{2026-12-10-world-first,2026-12-12-world-4-calibration}.md` and this ledger.

**Interfaces.** Consume the T21 signed-off freeze and run verifier. Produce `bash scripts/verify-vegetation.sh DIR` with a nonzero exit for any missing or failed gate. Each directory holds the named validation arms and a freeze digest.

- [x] **Red.** Start with `empty="$(mktemp -d)"`. `if bash scripts/verify-vegetation.sh "$empty"; then exit 1; fi` must diagnose missing manifest, repetition or layout. Drop one event digest from a complete pilot copy and require a second failure.

- [x] Run `bash scripts/verify-vegetation.sh "$empty"`. Expect failure. Missing script, followed by a descriptive refusal after implementation.

- [x] **Implement.** Implement the final directory checker invoked by the release commands below. Run the commands separately. Verify the input freeze, both layouts and exact same-seed equivalence. Exercise a real observer through vegetation while retaining all existing breach checks. Include a late read after soil exchange. Re-run W3 gated cases, both stores, production build, private desktop/mobile viewer, and the current wiki. Report measured differences against W3.1. Keep old proof tables versioned. Update all six W4 roadmap boxes and W7 evidence only when proved.

- [ ] **Green.** Require the empty and corrupt inputs to fail for the right reasons and `bash scripts/verify-vegetation.sh "$out"` to pass. Record every exit and artifact. Commission the final independent whole-branch review from `36a9729`, resolve findings and rerun affected gates, including frozen runs after semantic changes. Check `git diff --check 36a9729..HEAD`. Keep this branch available for integration review.

- [ ] Commit `Record verified W4 ecology, replay and release evidence`.

## Reproduction commands

Use `rtk proxy` where required by the host. Run the following with the pinned tools on PATH and a dedicated local disposable PostgreSQL socket in `pgdir`. Use the [W3.1 disposable cluster procedure](2026-12-12-world-3-1-foundation.md#release-commands). Start a new empty cluster listening only on its private socket, stop it after the tests and remove only its own temporary directory. The file store must also be disposable. Fail fast, keep logs under the new output directory and record actual statuses.

### Pilot and browser proof

```sh
set -eu
unset OPENAI_API_KEY SYMBIOS_DATABASE_URL SYMBIOS_TEST_DATABASE_URL SYMBIOS_STORE_DIR
mkdir -p .data
out="$(mktemp -d .data/w4.XXXXXXXX)"
go build -o "$out/worldlab" ./cmd/worldlab
for name in lineage competition grove geometry products scale forest-island forest-basins
do
  "$out/worldlab" vegetation -case "$name" -seed 20261211 -out "$out/pilot-$name"
  "$out/worldlab" verify-vegetation -out "$out/pilot-$name"
done
```

For T20 and T21 start the following two servers in separate terminals from the same worktree, preserving `out`. For T20, run the T19 lineage export first, without the later `verify-vegetation` command. T21 repeats on the actual pilot including the grove. Give the browser verifier its own output directory.

```sh
"$out/worldlab" view -case lineage -arm seeded -seed 20261211 -results "$out/pilot-lineage/seeded"
pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174 --strictPort
node apps/web/src/scene/tools/check-vegetation.ts --url 'http://127.0.0.1:5174/?stream=lab&quality=balanced' --results "$out/pilot-lineage/seeded" --out "$out/chrome-lineage"
```

The verifier uses installed Chrome and Playwright Core with a real Go session. Read the expected ticks from the case files. Check emergence, fruiting, loss, replacement, shade, stock, selected support, matching series, backwards seeking, reconnect, disconnected state, four concurrent sessions and rejection of a fifth. Record desktop 1440 × 900 and mobile 390 × 844 captures. Repeat with `grove/both` and `geometry/deck`. Use the live observer to verify late join, bounded public information and lack of a private lab route. Compare displayed values and stage silhouettes at pinned ticks. Inspect captures and record the flora-density decision before closing the look gate.

### Validation after freeze

Use a new directory for validation. The checker writes the two precommitted input lists before any validation trial. It checks them again alongside the finished histories. Keep the separately recorded time, logs and exit status of each invocation, including each fresh repetition.

```sh
set -eu
unset OPENAI_API_KEY SYMBIOS_DATABASE_URL SYMBIOS_TEST_DATABASE_URL SYMBIOS_STORE_DIR
mkdir -p .data
out="$(mktemp -d .data/w4.XXXXXXXX)"
bash scripts/verify-vegetation.sh --freeze "$out"
make ci
GOFLAGS=-v SYMBIOS_TEST_DATABASE_URL="postgres:///postgres?host=${pgdir:?disposable socket required}&sslmode=disable" make db-test
go test -count=1 -race ./internal/world ./internal/runtime ./cmd/worldlab -run 'W4|W3FieldSocket'
pnpm --filter @symbios/web assets:check
pnpm --filter @symbios/web run fixtures:check
pnpm --filter @symbios/web build
sh docs/wiki/run.sh build
go build -o "$out/worldlab" ./cmd/worldlab
for trial in pulse flood wetland heat materials cover irrigation sites building seams
do
  "$out/worldlab" hydrology -case "$trial" -out "$out/w3-$trial"
done
for name in lineage competition grove geometry products
do
  "$out/worldlab" vegetation -case "$name" -seed 20261208 -out "$out/check-$name"
  "$out/worldlab" verify-vegetation -out "$out/check-$name"
done
for layout in forest-island forest-basins
do
  for label in first repeat held
  do
    seed=20261208
    if [ "$label" = held ]; then seed=20261220; fi
    dir="$out/$layout-$label"
    "$out/worldlab" vegetation -case "$layout" -seed "$seed" -ticks 77760000 -out "$dir"
    "$out/worldlab" verify-vegetation -out "$dir"
  done
done
bash scripts/verify-vegetation.sh "$out"
git diff --check
```

Match both repeated histories byte-for-byte on canonical series, event digests, checkpoint and final state hashes. Check all three runs against the frozen criteria independently. Count failed, truncated and skipped runs. Compare the same W3 sites and budgets, especially irrigation at 72,000 and pond disappearance and return. Do not assert a constant pond level after a breach. Check the built wiki links and browser captures after recording final numbers. If local release time is long, checkpoint progress, retain all artifacts and resume the outstanding gates.

## Ledger

- Design approved at `5aa7859`. Execution approved at `2fe06e3` on 12 December 2026. W4 is in progress.
- Baseline at `2fe06e3` on the dedicated branch passed `mise install`, `mise exec -- pnpm install --frozen-lockfile`, `mise exec -- go mod download` and `mise exec -- env -u SYMBIOS_DATABASE_URL -u SYMBIOS_TEST_DATABASE_URL -u SYMBIOS_STORE_DIR -u OPENAI_API_KEY make test`. Go passed, as did 469 contracts, 46 mind and 493 web tests. PostgreSQL skipped. Baseline log at `.data/w4/baseline.log`.
- Record per task the commit, red/green commands, actual outcomes, skips, ★ reviewer disposition and any fixes. A passing pilot alone cannot close a release task.
- **Freeze record (T21).** Before validation, append the calibration commit, input and region hashes, clock, threshold table, seed assignments, machine, baseline and pilot results here. T22 must refuse to run without this record.
- **Release record (T22).** Append the independent review, final commit under test, both store results, repeat digests, counts, measured performance and local evidence directory. Keep the release open on any missing proof.

### T1 · `cc26bc9..15e829a`

`go test ./tests/contracts -run W4 -count=1` and `pnpm --filter @symbios/contracts exec vitest run -t W4` failed on the old boundary and passed after generation. `node tests/contracts/testdata/make-block-vectors.mjs`, `make gen`, `pnpm --filter @symbios/web assets -- --only world`, `make check-gen`, `pnpm -r run typecheck` and `pnpm --filter @symbios/web assets:check -- --only world` passed. `make test` caught a shared gather selector. After copying it, `go test ./internal/world -run TestCopyCommandOwnsEveryParamsVariant -count=1`, `make test` (485 contracts, 46 mind, 493 web) and `go test -count=1 ./cmd/runtime -run TestDigAndBuildScriptCompletes` passed. PostgreSQL and smoke skipped.

Controller review approved the generated boundary, ID order, edit bounds and [ADR 0015](../../adr/0015-vegetation.md). The old island digest `70252d4ed62a11b0` and tiny digest `2de5fa3c326c95aa` are inputs to T2. The manifests and lab readings still need T3 and T20. No production law is active yet.

### T2 · `b3254cd..17e1ea3`

`go test ./internal/blocks -run W4 -count=1` and `pnpm --filter @symbios/contracts exec vitest run -t W4` reproduced collisions, then passed. Both languages match `7465bf8666833953`. Regenerated vectors, island, edit streams and breach. Kept the W3 terrain pin. `make check-gen`, `go test -count=1 -run TestIslandExportAgrees ./internal/blocks`, `make test`, `go test ./internal/world -run 'TestSceneryOverlayIsState|TestW3SurfacesContact' -count=1`, `pnpm --filter @symbios/web assets:check -- --only world` and `pnpm --filter @symbios/web fixtures:check` passed. PostgreSQL, browser and smoke skipped.

★ Independent review approved the byte layout, overlay changes, partial merges and order. T3 will replace the immutable opening projection and test a private mass change on a real owner.

### T3 · `56f81d1..c99616f`

`go test -count=1 ./internal/world -run TestW4Species` failed on missing founders and profiles, then passed. `pnpm --filter @symbios/web assets -- --only world`, `node apps/web/src/scene/tools/edit-streams.ts --write`, `SYMBIOS_WRITE_FIXTURES=1 go test ./internal/runtime/ -run TestBreachTheLakeStream`, `make gen` and `make test` passed after correcting the plateau fixture and refreshed observations. PostgreSQL, smoke and browser skipped.

Controller review approved species validation and all three named records. The Field garden supplies the four comparison clones, preserving channel support (19,3,7). Resolved the T2 minor with a real berry mass mutation in `internal/world/species_test.go`. The named island projection hashes to `13fe559b442987f2` before woodland adoption.

### T4 · `c9f6d54..5ba9523`

`go test -count=1 ./internal/world -run TestW4PlantState` and `go test ./cmd/runtime -run Refus -count=1` reproduced acceptance of corrupt or old records, then passed. `go test ./...` passed after a fixture and restore ordering fix. PostgreSQL skipped.

★ Review found overflow across multiple owners and a panic at the limit. Fixed in `5ba9523` with pre-debit checks and kernel errors brought forward from T5. `go test ./internal/world -run 'TestW4PlantStateUptake|TestKernelStepError' -count=1` went red then green. `go test -count=1 ./internal/world ./internal/runtime ./cmd/runtime -run 'TestW4PlantState|Kernel|Root|SoilExchange|Refus|FailedCommit'` and `go vet ./internal/world ./internal/runtime ./cmd/runtime` passed. Re-review approved. The largest representable ordinal denotes exhaustion.

### T5 · `c14167f..36c63fd`

`go test ./internal/world -run "W4Allocation|Root|SoilExchange" -count=1` went red then green. `go test ./internal/world -run W4AllocationSplit -count=1`, `go test -count=1 ./internal/world`, `go vet ./internal/world` and `go test -count=1 ./internal/world ./internal/runtime ./cmd/runtime -run "W4|Root|SoilExchange|Kernel|Refus|FailedCommit"` passed. PostgreSQL skipped.

★ Independent review approved proportional grants, tie rotation and debit checks. T4 provided the error path. Direct test callers now check it. T10 will exercise distinct carries across a zone split.

### T6 · `fd45493..f37eaab`

`go test ./internal/world -run "W4PlantBudget|WaterBudget" -count=1` went red then green. `make test` first stopped on formatting in three T5 test files. `d2c187f` corrected those, then `make test` passed. PostgreSQL and smoke skipped.

★ Review caught a corrupt checkpoint releasing fresh litter immediately. `f37eaab` validates age against total retained nutrients. The focused tests and `go test ./internal/world -run "W4|Root|SoilExchange|Kernel" -count=1` passed after repair. Re-review approved.

### T7 · `def671e..9e0d124`

`go test ./internal/world -run "W4Growth|Kernel" -count=1` failed on an empty scheduled pass, then passed through annual decomposition, perennial return and restoration. `make test` passed. PostgreSQL and smoke skipped.

★ Independent review approved growth, finite reserves, stress and scheduling. T8 replaces interim parent-bed releases and handles the viability boundary. T9 resolves overlapping growth constraints. T12 verifies ordered public changes. Activation remains in T13.

### T8 · `07f02cf..dc7a006`

`go test ./internal/world -run "W4Seeds|W4Growth" -count=1` reproduced failed dispersal, roof and timing cases, then passed with a fertile descendant. `go test ./internal/world -run W4PlantState -count=1` and `make test` passed after distinguishing tick-zero sibling ordinals. PostgreSQL and smoke skipped.

★ Review approved dispersal and ordinal remapping. Seeds completing germination exactly at expiry can establish. Failed attempts without a usable landing leave litter at the source. Off-map losses are exported. T9 checks additional capacity limits and joint space claims. T16 consumes the transition ranges.

### T9 · `b497630..5ed5558`

`go test ./internal/world -run "W4Canopy|Sight|Movement|Navigation" -count=1` went red then green. `go test ./internal/world -run "W4Seeds|W4Growth" -count=1` and `go test ./internal/world -run "W4|W3Occlusion|DynamicFootprints|Move|Walk|Replan" -count=1` passed after correcting ground visibility and asset checks. T7 and T8 follow-ups covered.

★ Review found that equal-size models could change a walkable stem into a blocker on death or return from fruiting. `5ed5558` rejects unsafe forced transitions. `go test ./internal/world -run "W4CanopyForcedVariants" -count=1` went red then green. `make test` passed. Re-review approved. PostgreSQL and smoke skipped.

### T10 · `e8c6e60..f2c935e`

`go test ./internal/world -run "W4PlantBed|SoilEdit|Dig|Build" -count=1` went red on omitted exports, invalid saved lots and a partial edit, then passed. `go test ./internal/world -run "W4AllocationSplit" -count=1` and `make test` passed. PostgreSQL and smoke skipped.

★ Independent review approved the support-specific edits, receipts, split and rejoin. T5 follow-up resolved with distinct carries. The existing W3 terrain rules remain in place. T11 handles clearing and T16 must read transitions on every tick, including excavation between growth steps.

### T11 · `923a50e..7392c3e`

`go test ./internal/world -run "W4Harvest|Gather|Clear|Observe" -count=1` went red then green. `go test ./...` found stale interaction flags. `SYMBIOS_WRITE_FIXTURES=1 go test ./internal/runtime -run '^TestDigAndBuildObservationFixture$' -count=1` refreshed only the observation. `make check-gen` and `make test` passed. PostgreSQL and smoke skipped.

★ Review approved selection, expiry, reach, inventory failure and replay. Existing inventory planning and action lifecycle remain shared. T12 adds plant data to action edits, including new recruits without static props. T14 must preserve paid clear products in the island script.

### T12 · `5a6a0af..d9e5014`

`go test ./internal/world -run "W4PlantDiff|Blocks|Scenery" -count=1` went red on unchanged bands and soil-driven condition changes, then green. `make test` passed. PostgreSQL and smoke skipped.

★ Independent review approved ordered batches and same-tick action changes. Capture happens before soil withdrawal. Existing edit construction, harvest invalidation and clone handling suffice. T13 will cover a fresh recruit in the reconstruction test and verify recovery.

### T13 · `3f33bf1..5b5b1c4`

`go test -count=1 ./internal/runtime ./cmd/runtime -run "W4|Restart|Schedule|Parity"` went red then green. `go test -count=1 ./internal/runtime ./internal/world -run "W4MaximumStream|W4PlantDiff|W4RestartFailure"` and `make test` passed. `GOFLAGS=-v bash .data/w4/db-test.sh` ran `make db-test` against a disposable PostgreSQL 18.7 socket. All four packages passed, including `TestW4Restart/file` and `/postgres`, zero skips in `.data/w4/db13.log`. Smoke skipped.

★ Review approved shared activation, refusal of partial checkpoints and replay of 65 births, a harvest, seed merge and decay. A synthetic 1,024-part stream backfilled in pages of 500, 500 and 24. The T12 insertion test now reconstructs a real recruit. T17 checks the received summary before publishing.

### T14 · `5ae74aa..b87c1f7`

`go test -count=1 ./internal/runtime -run W4Woodland` and `pnpm --filter @symbios/web exec vitest run -t "W4 woodland"` went red then green. `pnpm --filter @symbios/web assets:check`, `go test ./cmd/runtime -run "Script|Breach" -count=1` and `make test` passed. PostgreSQL skipped. The oak walk, two gathers, dig, clear and four builds completed.

Controller compared uncompressed exports. Only plants and fingerprint changed. All 1,446 prop positions, IDs and rotations remain identical. 1,233 adopted plus three named plants have unique supports. Six giant mushrooms remain landmarks. The passable garden fence now permits building on its perimeter so its hollow interior no longer obstructs the carrot. T15 retains both paid reed interactions on the same shrub.

### T15 · `bae173f..cbbc4cc`

`go test ./cmd/worldlab -run TestW4Products -count=1` went red then green across 21 products and 84 eligibility and rejection arms, repeats, seed comparisons and reed clearing. `make test` and `pnpm --filter @symbios/web assets:check` passed. PostgreSQL, smoke and visual checks skipped.

Controller verified matching paid stock, inventory deltas and refusal tests. `6ccd52c` adds a structural reserve on one product so the same shrub can yield three gathered reeds and two more on clear. Young pines retain two logs plus one sapling.

### T16 · `5c717a6..37208ce`

`go test ./internal/runtime -run "W4Lineage|LabInputs" -count=1` went red then green. `make test` passed. PostgreSQL and smoke skipped.

★ Review approved the private cursor, merged sibling ordinal and observation neutrality. The test tracked a release at tick 1,500 through a checkpoint to expiry at 2,100. T19 adds a resumed event digest comparison.

### T17 · `b8a8b05..5004685`

`pnpm --filter @symbios/web exec vitest run -t "W4 batch|W4 resync"` went red then green. `pnpm --filter @symbios/web run fixtures:check` and `make test` passed. The day fixture now changes its demo seedling so the recorded export stays coherent. T13 wire checks cover the received delta and heartbeat.

★ Review found a malformed length could force recovery to wait for a nonexistent event. Fixed in `5004685`. Both new regression tests went red then green at cursor 501, 23 focused and 520 web tests passed. Re-review approved. PostgreSQL and smoke skipped.

### T18 · `de7533c..40cd4be`

`pnpm --filter @symbios/web exec vitest run -t "W4 growth visuals"` went red then green. `make test`, `pnpm --filter @symbios/web build`, `pnpm --filter @symbios/web assets:check` and `pnpm --filter @symbios/web run fixtures:check` passed. PostgreSQL and smoke skipped.

Controller inspected Chrome captures at `.data/w4/t18-*.png` from `.data/w4/capture18.mjs`. The real scene showed the garden sprout, seed heads, withered state and replacement, and only the selected apple tree lost its fruit. These used staged store inputs. T20 repeats with Go experiments.

### T19 · `6aaa3b0..e2532ca`

`go test -count=1 ./cmd/worldlab -run "W4Cases|Hydrology"` went red then green. `go test ./cmd/worldlab -run W4PrivateSeeds` caught eight sterile profiles. `d71f2f5` adds paid dispersal-only stock, excluded from selectable and public products. `go test ./cmd/worldlab ./internal/world -run 'W4PrivateSeeds|W4Products|W4Species|W4Seeds'` and `make test` passed. Repeated tables and T16 resumed event digests matched. PostgreSQL, browser and smoke skipped.

Controller reviewed exports, input identity, checkpoints and transfer accounting. Diagnostics in `.data/w4/task-19-checks` include nutrient exhaustion and waterlogging. Four hours per day of controlled rain on fertile grass produced four children, two mature but none fruiting before drought. T21 must calibrate and prove fertility. The production island and independent catchment retain natural forcing. No release result yet.

### T20 · `468fc72..5a93a27`

`go test -count=1 ./cmd/worldlab -run W4FieldView` and `pnpm --filter @symbios/web exec vitest run -t "W4 charts"` went red then green. `make test`, the web build and `.data/w4.ZM9iy5YP/browser.sh` passed. Chrome captures in `final-{lineage,dry,deck,shade,grove}` show a marked oak bed at ticks 102, 181 and 864,000, from `scn_000002` through vacancy to `scn_000007`. The grove run was a three-day diagnostic. PostgreSQL and smoke skipped.

★ Review caught an unrecorded playback disconnect. `go test -count=1 ./cmd/worldlab -run W4FieldViewWithoutResults` reproduced the failure. After `5a93a27`, the Go tests, 13 TypeScript tests, `make test` and Chrome playback to 6,001 passed. Recorded playback still stops at the final sample. Re-review approved.

### T21 · Freeze 1 for independent review

The [calibration record](2026-12-12-world-4-calibration.md) at `36b7a60a4d70ea448a910a2a846fe7178730e24d` binds the full profiles, failed trials, exact support rows, input manifest, ordered checks and reproduction commands. The SHA-256 of that file at this commit is `ea88f79faffa9473603307e44d986f8efffb0a7e5de41f5db4e544a9ec99a7d8`. This record precedes all W4 validation output. T22 requires the independent approval below.

| Commitment | SHA-256 |
| --- | --- |
| 20261211 · 135 pilot arms | `e2a6c5861c9fcedbcc143828334aec534955bf1bcb659e31380a875a67b40536` |
| 20261207 · 132 validation arms, repeat both forests independently | `25b85b60e11b6c88c8b93bf703cd824b89e6ff393c48ed6bb9ec001d52490d3b` |
| 20261219 · both held-out forests | `3eac2196d6fba4b955c0ac5b78df2887f0b5309ad365026b29752515b7b0e6ba` |
| Grove regions | `38ec246f1b708c58b6a2eed38c32f6c875a3a70dc8676d0223c9d8b1a4223974` |
| Basin regions | `b60d51121f951f8a35834045690b0abc10190d873f8e8058c7305b469e2409ff` |
| Island regions | `af9eaeab9bcdc0a9d2567cf1e78b524638f7131a0fcf0e65b7d765c990b4a585` |

Clock and pass conditions are fixed by the [complete gate table](2026-12-12-world-4-calibration.md#gates-fixed-before-validation). Weather 1/3000, rain 2/5, soil 2/3000, liquids 4/5, vegetation 1/3000 and actions 3/1 all use phase zero. A 100 ms step and 12-hour day give 432,000 ticks per day.

| Gate | Threshold and pilot observation |
| --- | --- |
| Every forest | 180 days, 77,760,000 ticks, 25,921 regular samples. No capacity denial, resource imbalance, skipped interval or replay difference allowed. Both pilots completed with zero denials and residuals. Repetition is a separate validation gate. |
| Succession | Pioneer by d30, tree by d90, ≥16/64 eligible faces with fresh contribution for ten consecutive days by d150. Pioneer and then tree must each exceed 50% of live mass for five consecutive days. Island d7–70 then d71–180, 44 fresh faces d57–66. Basins d3–42 then d43–112, ≥42 fresh faces d36–45. |
| Diversity | Two species with parent and child overlap and ≥3 established offspring at both year ends 2 and 3. Two species with ≥5% biomass each for ≥30 days in year 3. Island qualified with seven and four species respectively, basins with three and three. |
| Controls | Require fertile descendant and trace parity, paired resource, space, shade, terrain and product checks. Grove must recover separately from bank and parents. With both sources the first pioneer must precede the first tree, and succession must pass. Neither source gives zero recruits. Flood must reduce recruitment or add ≥10 flooded days. All passed. One tree recruited in parents alone. Combined grove lost local oaks by day 149. |
| Cost | Same local work over 4× area. ≥50% throughput, ≤2× peak resident memory and checkpoint bytes vs W3.1. Balanced 1440 × 900 p95 ≤33.3 ms. Apple M2 Pro, Darwin 27.0.0, Go 1.27.4, six alternating pairs at 100,000 ticks measured 96.91% throughput and 101.74% RSS, checkpoint 11,536,118 vs 10,612,683 bytes. Chrome p95/p99 16.8/16.8 ms. |

Pilot tables are under `.data/w4.NZwidNOc`, with the accepted grove and all commitment lists under `fruiting/`. The separate two-year island hydrology check passed at 51,840,000 ticks in `.data/w4/hydro-t6.log`. The earlier overloaded comparison, failed ecological trials, cliff return verification fix and temporary local extinctions remain in the calibration record.

### T21 · `0d2c37a..96096de`

`go test -count=1 ./internal/world ./cmd/worldlab -run 'W4Verification|W4LocalWork'` went from missing verification and measurement to green. `make test` passed with 489 contract, 46 mind and 531 web tests. Web build, five Chrome comparisons, the cost checks and two-year hydrology passed. PostgreSQL and smoke were outside this task. All 135 pilot arms passed after calibration. See Freeze 1 above for inputs, measurements and failure history.

★ Independent review found three defects. The verifier now rejects tree-first or simultaneous recruitment in the combined grove, forged landing heights and reconstructed capacity breaches. A missing opening checkpoint fails before streaming. The forged basin history failed at tick 648,000. All eight pilot CSV comparisons reproduced 65,283 daily rows byte for byte. The reviewer confirmed each correction and approved **Freeze 1 at `96096de`** before any W4 validation output. This authorizes the release trials, with unchanged inputs and no relaxation of the gates.

### T22 · Freeze 1 failed at `dea46ee`

All 136 validation arms ran to their endpoints. The release checker correctly exited 1 after 135 passed. Both repeats matched, including all 193 canonical files apiece. The island under 20261219 had one refused shrub seed at tick 68,745,000, with 20 viable seeds from 16 releases occupying one support. Shrubs peaked at 53/485 gap biomass, so the required transition never occurred. Keep this failure in the [validation record](2026-12-12-world-4-calibration.md). No validation result from this set can certify another calibration.

CI, isolated PostgreSQL with no skips, race, assets, fixtures, production web, five browser arms, ten water trials and wiki build passed. Chrome checked 130 wiki links at desktop and mobile widths. Logs are in `.data/w4.WCauMXg3`. Large historical CSV and JSONL tables are gzip-compressed after an independent SHA-256 round trip. Restore them before historical verification and check against the adjacent checksum lists.

### T21 reopened · Calibration amendment before Freeze 2

A pilot peak of 14 cohorts left too little room for weather variation. At the actual refusal all 16 cohorts were shrub seeds from the previous 32 days. Test a shorter viable period for **all** short-lived pioneers, retaining the existing expiry and litter laws. This amendment extends only the pioneer viability lower bound from half to one quarter of the original 75 days, or 18.75 days. Older dormant stock may no longer bridge a long drought. Use the same profiles in every world, and rerun the full pilot and all recovery controls. Inspect the opening parent mix and delays on both layouts. Keep the original beds and geometry, natural weather, 16 cohorts, 64 seeds per support and all ecological and timing requirements. No intervention to rescue a gap.

Retain 20261211 as the sole pilot seed. Reserve the next integers after both prior validation seeds, **20261208** for the controls and both repeats, **20261220** for the two held-out histories. Generate only opening commitments until independent review. The failed 20261219 island may additionally be replayed as a recorded regression, never as an unused validation case. Freeze 1 and its checker remain reproducible at `dea46ee`. The final release script must bind only the reviewed replacement set.

### T21 · Freeze 2 for independent review · 13 December 2026

The [second calibration](2026-12-12-world-4-calibration.md#freeze-2-calibration-13-december-2026) at `3a4b0954f3704747017534fad20eae0960666be8` has file SHA-256 `631aae621b3f6813506f40ece9a7f80ec33307e60421f30a87f83f1b278b7982`. At `c53fb2d` the shared pioneer viability changed to 18.75 days and the mature tree interval to 144 simulated hours. No changes to the schedule, opening stocks, weather, eligibility, supports, inputs, verifier or pass conditions in the Freeze 1 tables above. Keep all three region hashes. No validation clock advanced before approval.

| Input commitment | Arms | SHA-256 |
| --- | ---: | --- |
| 20261211 pilot | 135 | `94db4db416b7cb45952379fa69cfe31686a3f67326e0f9a9b0d95a77cf06e68b` |
| 20261208 controls and independent forest repetitions | 132 | `aa3ba91a5067354d3666a6e5a9179cc69ac24e4397047894556e0d79c52a874f` |
| 20261220 held-out forests | 2 | `9f30b5ba709c7e2709bcda56ea5a1f3ecad56260afbb007dc8435b61d4f8fece` |

All 135 arms passed under `.data/w4.2ZM0jy4w`. The island had pioneer dominance on days 7–41, trees on days 42–180 and fresh canopy for 147 days. Peak pressure fell to 9/16 cohorts. Basin pioneers led days 3–122 and trees days 123–180. Two basin species met both diversity checks. One tree recruited from parents alone in the grove. The three-year **known** 20261219 regression in `.data/w4/ref-c53fb2d.v4rgbpuA/regression` passed with zero denials and 9 pioneer days followed by 153 tree days. This replay cannot count as fresh evidence.

The same M2 Pro and pinned tools measured 26,682 vs 26,570 ticks/s, 235,257,856 vs 235,814,912 bytes RSS and 10,612,683 vs 11,536,135 checkpoint bytes for the initial W3.1 / W4 pair. All six further pairs passed under variable load. Warm p95 and p99 were 16.8 ms. The 51,840,000-tick water run, five Chrome checks, `make test` and production build passed. The new release trials still require both stores and independent validation.

★ **Freeze 2 approved at `5fa1460`.** The independent reviewer checked all 269 opening inputs, 135 pilot reports, 65,283 daily observations, five browser proofs and the historical regression. Only the new, unused validation seeds above qualify for this release. The original region and success commitments still apply.

### T22 · Freeze 2 failed at `65ffc74` · 13 December 2026

All 136 arms finished, with 133 passes. The installed island passed three times, including the new weather. Both pairs matched 193 files and their canonical report values. All three independent basin trials failed the established population requirement. The 20261208 basin pair also lacked a new gap tree. The four nearby birches shared the same early maturity progress and drowned before a first release. Only one birch seed reached the gap during the entire run. Its one available footprint conflicted with neighboring shrubs at every attempt. Under 20261220 the gap recovered, but pine died out. Keep [the full history](2026-12-12-world-4-calibration.md) and original tables in `.data/w4.qoaHfaou`. Isolated reruns of the unchanged timing checks, CI and race passed after concurrent timeouts. PostgreSQL had no skips. Chrome verified seven lineage milestones and 131 internal wiki links.

### T21 reopened · Mixed-age basin stand before Freeze 3

Keep the shared laws and profiles at `c53fb2d`. The independent basin experiment currently gives every member of each stand and species exactly the same progress through maturity. Test a staggered mix of reproductive phases across those existing mature tree founders. This changes when the first crops can become available, without providing a seed bank, adding founders, changing their supports or moving the gap. Use one deterministic distribution by ordinal, independent of the climate seed and future events. Keep the original opening stages, biomass, nutrients, species counts, unassisted gap, weather, geometry and all thresholds. Keep the installed island and every other case unchanged. A demonstration from a mixed stand does not establish that an even-aged stand recovers. Retain both failed histories.

Retest the basin on pilot 20261211 and replay previously observed climates 20261207, 20261219, 20261208 and 20261220 as regressions before a new validation attempt. Require all five to pass. Repeat the full pilot and prove unchanged input identities for the unaffected cases. Independent review must precede validation on the next unused integers **20261209** for controls and repetitions and **20261221** for the held-out forests. No fresh validation run can replace a failed regression. Do not change the clock, allocation, seed caps, biological rules, measured supports or success conditions to pass this comparison.

### T21 · Upland reference stand amendment before Freeze 3

The two phase-only comparisons retained the same stems and failed in four of five prior climates each. Both let all eight lower trees release seed before all eight drowned in every run. Moving the release date could not supply a durable upland forest. Preserve those results and stop adjusting phase to individual runs.

Replace the independent trial's hand-placed woodland with an opening forest derived from the catchment’s exposed grass. This is a different initial population. The result will describe a mixed upland forest, and does not imply recovery for the earlier sparse valley stands. Keep the existing island, both landforms, spring heads, ponds, named plants, profiles and simulation code. No seed lots, commands, weather override or intervention.

- Use the upper half of the exposed grass elevation range, measured from the opening geometry. Require a level, exposed 2 × 2 footprint with clearance from other occupants. Skip unsuitable sites.
- Start each strip one crown radius from its edge and separate the two canopy rows by that radius. Use a pitch of three crown diameters so the open lane also fits at the boundary. Alternate birch and pine with one crown radius between neighbors along the strip. Place fruiting shrub margins one stem width outside, with the same along-row spacing. Use the second tested phase sequence 825–650‰ by ordinal, repeating within the strips, and 500‰ for fruiting shrubs.
- The planting function must have no dependency on the selected gap, weather, case seed or eventual outcome. The original shared opening-only selector chooses a new gap and adjacent reference stand after placement. Publish the exact roster and beds. No manual relocation or selection by results. Test the rule on another shape and elevation range.
- Require the same five previously observed climates to pass on this initial population, then a reviewed freeze before using fresh 20261209 and 20261221 validation. Keep all other criteria and inputs unchanged. Report any inability to find a qualifying unassisted region.

### T21 · Stand spacing and exposure correction

The first upland stand failed all five historical climates. A crown radius between stems let two adjacent taller pines completely shade every birch. The selected gap was the lower shelf, inundated from days 22–29 onward in all five runs. A southern observation window with eight uninterrupted rows cannot support the two-block sprout footprint on its ascending steps. Keep those outcomes.

Test a forest edge along the long axis of the plot. Reserve one full crown diameter of legal sprout supports from the boundary, including room for the positive-side extent of the last sprout. Space parallel rows and adjacent mature stems at the first block outside a crown radius, with a half-pitch inset. The pitch is five blocks. This retains upper terrace sources while keeping the stems outside each other’s shade. Use exposed grass above the valley floor under the stem and the normal footprint clearance check. A falling slope may clear the rest of the footprint. An uphill collision or occupant disqualifies the site. Alternate tree species with intervening shrub margins two blocks beyond the tree centers. Keep the same initial phases and the original shared selector. Check the gap and stand elevations and actual initial light before starting a trial. Apply the same rule to a different plot in tests. No special coordinates or manual movements. Results are conditional on the opening population. Preserve all climate comparisons and limits from the preceding amendment.

### T21 · Opening light check

The last diagnostic placed 13 of 16 light-demanding shrubs under two taller crowns. Additive shade reached 1,080‰, capped at 1,000‰, with no possibility of meeting the species minimum while those crowns remain. An independent calculation reproduced all 550 opening readings. Keep the shadowed diagnostic and the current reference checkout separate.

Before any further validation, test one deterministic admission check on the same candidate positions and phases. Process eligible shrub sites first, then canopy candidates in stable order. Admit a tree only if that addition allows every admitted founder to meet its minimum light under an unobstructed 1,000‰ sky using the common crown calculation. Alternate species by accepted tree ordinal to avoid a systematic species bias when a site is skipped. No relocation or thinning during simulation. Require actual opening potential light on each plant and both species in the upper population. Test the calculation against the simulation, on the original and an irregular plot. Keep all prior restrictions and the five-climate requirement. If unsuccessful, preserve the observed comparison without promoting it to a release or drawing any fresh seed.

### Release decision

On 13 December 2026 Jérôme chose to keep the strict gate open and preserve the results. The checker remains bound to Freeze 2. Its expected outcome on the recorded matrix is a nonzero exit. The two unused seeds reserved for a possible third validation have not been run. No third candidate was approved. Task 22’s failure checks and implementation are complete. The green gate and release sign-off remain unchecked.

[Freeze 2](2026-12-12-world-4-calibration.md#freeze-2-disposition) passed all 130 control executions and three island runs. The repeated basin and its independent weather run did not maintain two established populations. The separate [25 basin diagnostics](../evidence/2026-12-13-w4-basins.csv) held the same laws fixed. Every trial reached 77,760,000 ticks with zero accounting residuals. Eight passed the ecological checks. No opening passed in all five climates.

| Diagnostic starting stand | Passed out of five |
| --- | ---: |
| Valley with maturity starting at 950‰ | 1 |
| Valley with maturity starting at 825‰ | 1 |
| Upland strips | 0 |
| Forest edge | 3 |
| Forest edge screened for light | 3 |

These trials used previously seen weather. Their setup patches are archived separately from the active simulation. The [last comparison](2026-12-12-world-4-calibration.md#prospective-light-test-failed-on-opposite-outcomes) had both a tree-led gap and a shrub-led gap. An ecologically plausible local outcome can still fail the required succession test.

The CSV distinguishes the independent gate result from successful completion of the simulation. It records the first failed check, input and event digests, final state and checksum of the daily series. Its SHA-256 is `1ddb7095d8f197ab887310794efabf189e0900b961a43437a9667cb3ea4de70c`. All 4,935 files indexed under `.data/w4.qW55Xfnw` passed checksum verification. The local `.data/w4/W4-basin-results.zip` packages the index, source patches, 25 daily series, logs, manifests and report files. Its SHA-256 is `e4df906049f44c1baac3abe6b17b1b1de0ab772716e4bc81db95042cc419662f`. Full checkpoints and large raw tables stay in the local run directories.

### Verification after branch review

The whole-branch review covered `36a9729..7fa6cf7`. The independent follow-up on `135b6f3..84fa4ca` confirmed all four fixes. Both Mind decision paths can select a plant product. Opening and restored populations reject overlapping stem footprints. The lab now checks whether a seed could travel to the reported landing and compares each plant’s nutrient stock with its checkpoint. Only synthetic test fixtures needed different stem geometry. The installed profiles, climates and succession criteria stayed fixed.

The controller checked `84fa4ca` against the stored Freeze 2 exports. The [separate pilot repeat](2026-12-12-world-4-calibration.md#independent-island-repeat-and-disposition) in `b7f025a` used the earlier binary. No new validation seed was used.

- `make ci` exited 0, including smoke, with 489 contract, 51 Mind and 531 web tests. The default run skips database tests. `env GOFLAGS=-v bash .data/w4/db-test.sh` ran `make db-test` in an isolated PostgreSQL cluster and exited 0 with no skips.
- `go test -count=1 -race ./internal/world ./internal/runtime ./cmd/worldlab -run 'W4|W3FieldSocket'` exited 0 in all three packages.
- `bash scripts/verify-vegetation.sh .data/w4.qoaHfaou` exited 1 at the first basin succession failure. The controller also verified every directory separately so the remaining results were checked. All five control groups and all three island runs passed. Both repeated basin histories failed succession and the held-out basin fell short of two established species.
- All 11 independently computed daily files matched the originals byte for byte across 90,177 data rows. The three failed histories remain in that count. Local commands, individual exit codes, logs and copies of the daily summaries are in `.data/w4/integrity-review`.

The following commands show the separate verification for each directory. Use a new destination for any repeat. The failing checks leave complete daily files for comparison.

```bash
base=.data/w4.qoaHfaou
dest=.data/w4/integrity-review
mkdir "$dest" || exit 1
go build -o "$dest/worldlab" ./cmd/worldlab || exit 1
for folder in check-{lineage,competition,geometry,products,grove} forest-{basins,island}-{first,repeat,held}
do
  status=0
  "$dest/worldlab" verify-vegetation -out "$base/$folder" -csv "$dest/$folder.csv" || status=$?
  printf '%s exit=%s\n' "$folder" "$status"
  cmp "$dest/$folder.csv" "$base/$folder.csv" || exit 1
done
```
