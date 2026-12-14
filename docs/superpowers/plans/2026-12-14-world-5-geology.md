# W5 Ground, Finite Deposits and Gathering Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Integrated into local main on 14 December 2026.** W5 uses current-format stores and a single live island observation fixture. See [the final development policy](#current-development-build).

**Goal:** Make the choice of where to dig matter, keep depleted ore gone and support legitimate renewable harvests.

**Architecture:** One Go generator transforms revision-zero block worlds at build time. Go edits, bounded sight, plant stocks and individual resource nodes remain authoritative. Test production behaviour through World Lab with real actions before assessing ecology.

**Tech Stack:** Go 1.27.4, generated JSON Schema contracts, Node 26.14.0, pnpm 12.27.0, Vitest, Three.js, file log and PostgreSQL.

**Spec:** [W5 design](../specs/2026-12-14-world-5-geology-design.md) at `d4304df`, approved for planning and implementation on 14 December. Read both this plan and that design. [World-first roadmap](2026-12-10-world-first.md) governs execution.

## Global Constraints

- Dedicated `codex/w5-geology` worktree, base `033e07e`. Preserve ignored evidence. One writer at a time, one fresh implementer per task, independent review on ★ and the whole branch. No Fable agents. Controller keeps the ledger and verifies results. Read AGENTS.md, architecture, ADRs and contracts/README.md.
- Pure Go world. Checked integer arithmetic, ordered traversal and `world.Rand` only. No hidden fixtures in laws. Determinism and restore tests for every new system. Protocol 7.0.0, generated types both ways, block format 2, checkpoint 14, resources law 1, actions law 4. Fresh disposable stores. Preserve earlier stores.
- Existing weather 1, rain 2, soil 4, liquids 8, vegetation 2. No ecology tuning, threshold changes, erosion, lava, stations, new creature actions, mind edits or live OpenAI calls. No migration. No live world writes.
- Use pinned tools and prefix shell commands with `rtk proxy`. Paths below are relative to the repo. In world tasks, Go files without a directory live under `internal/world/`. Every test command below must fail on the new assertion before implementation and exit zero afterwards. Keep each task commit focused. Record the red failure, green command, commit, limitations and review corrections below.

## Review Focus

1. A seam hits a wet chunk boundary. Adjacent contact, visibility, runs and both fingerprints must agree after editing and reloading. T2–T4.
2. A second actor replaces a dig target with harder rock. No cheaper mining or hidden material leak. T4.
3. A half-filled node becomes full just before gathering. Carry cannot bank while full or leak between forks. T5.
4. A named plant loses its last fruit while another product remains. Reject ambiguity and preserve paid reserves. T6.
5. A reconnected observer misses an intermediate transfer in the same fill band. Exact entity stock must converge without an unrelated terrain revision. T6–T7.

---

## Task 1 · Extend the generated contracts

**Files** — `contracts/v1/{VERSION,world-manifest.schema.json,action-definition.schema.json,observation.schema.json,geology.schema.json}`, OpenAPI, fixtures, generated bindings, `worlds/{island,fieldlab}/manifest.json`, `packages/contracts/test/geology.test.ts`, `contracts/README.md`.
**Interfaces** — Consume existing BlockPos, Slug, PlantProduct and GatherParams. Produce optional `WorldManifest.geology: GeologyConfig`, optional `resourceSupplies: ResourceSupply[]`, entity `products` and `gatherable` and target kind `entity_or_scenery`. Keep resource observations as type and apparent fill.

- [x] Pin valid and invalid fixture pairs in both bindings. In `geology.test.ts` assert `expect(parse("WorldManifest", island).protocolVersion).toBe("7.0.0")`. Reject missing hosts, empty regions, fractional layer sizes, oversized arrays and a ninth product. Keep a valid hand-built world without geology. Add Go checks to `tests/contracts/w5_test.go` and TypeScript checks to the new file in the contracts package.
- [x] Run `rtk proxy pnpm --filter @symbios/contracts test` and confirm red.
- [x] Define geology seed, ordered regions (id, surfaces, minY, maxY, layers of material/minThickness/maxThickness, base), deposits (id, material, hosts, minDepth, maxDepth, count, minSize, maxSize, exposedCount, attempts), protected inclusive boxes (min, max). Bound arrays at 64 regions, 16 layers per region, 32 rules, 16 hosts, 256 boxes. Cap counts, depths and sizes at 1,024, attempts per vein at 4,096. Allow zero minimum depth and exposed count, require positive sizes and budgets. Bound supplies to 64 records with a 1–60,000 ms duration. Define each supply by itemType, durationMillis and renewable. Keep `regenPerHour` on the entity. No second quantity. Update gathering metadata and all exact-version fixtures, preserving negative cases. Regenerate with `rtk proxy make gen`.
- [x] Repeat the red command. Run `rtk proxy make check-gen`, `rtk proxy go test ./tests/contracts/... ./tools/contractgen/...` and `rtk proxy pnpm -r run typecheck`. Confirm both installed manifests validate.
- [x] Commit `Define W5 geology, supply and gather contracts`.

## Task 2 · Generate deterministic layers and finite veins ★

**Files** — `geology.go`, `veins.go`, `geology_test.go`, `bundle.go`. Reuse `internal/blocks/volume.go`.
**Interfaces** — `GenerateGeology(m contracts.WorldManifest, catalog contracts.AssetManifest, template contracts.BlockWorld, entities []contracts.Entity) (contracts.BlockWorld, error)` consumes T1 and returns a complete validated opening world. `validateGeology(m contracts.WorldManifest) error` also runs at bundle load.

- [x] In `TestW5Geology` assert `reflect.DeepEqual(a,b)` on repeated generation, different cells on a changed seed, identical protected cells and masks, one connected component per vein and exactly exposedCount components with exposed faces. Verify the original input is unchanged, including on exhaustion. Test a rotated non-square asset whose support extends beyond its pivot and an occupied plant stage footprint. Test wet chunk seams, zero revisions, bad references, inverted boxes, overlapping exclusions, no candidates, depth/host mismatch and adversarial work bounds.
- [x] Run `rtk proxy go test ./internal/world -run TestW5Geology -count=1`. Confirm missing generator.
- [x] Decode through `blocks.NewVolume`. Validate complete opening and rule ranges, available material categories, unique ids, references and checked workload before generation. Cap the sum of count × attempts × maxSize at 16 million. Use a deterministic seed per rule with stable byte hashing, integer interpolation on a 16-column grid, ascending columns and first matching region. Top changes only on eligible bare ground. Use the catalog and the same rotated support logic as assetBox, propBox and entityBox in blocknav.go, including current plant stage extents. Skip protected areas, authored footprints, supports, paths, shore and submerged beds. Layer to bedrock. Grow a six-connected frontier in stable order and commit whole veins only. Fail with rule ID and shortfall. Recompute contact wet bits and `v.Chunks(nil)`, use `v.PublicFingerprint(w.Props,w.Plants)`, validate again. No runtime generation in NewBundle.
- [x] Repeat T2 red command plus `rtk proxy go test ./internal/blocks`. Inspect a cross-chunk reference volume against a slow independent flood fill.
- [x] Commit `Generate bounded regional geology in opening block worlds`.

## Task 3 · Install the new island and material chain

**Files** — `cmd/geology/main.go`, `apps/web/src/scene/pipeline/{geology.ts,build-assets.ts,island-blocks.test.ts}`, `assets/source/blocks/looks.ts`, `worlds/island/manifest.json`, `assets/runtime/world/island.blocks.json.gz`, `internal/blocks/island_test.go`, affected fingerprint fixtures and their producers, `internal/world/geology_island_test.go`.
**Interfaces** — Node-only `applyGeology(template: BlockWorld, manifest: WorldManifest, catalog: AssetManifest, entities: Entity[]): BlockWorld` passes validated generated inputs to T2 via a Go CLI. Pass the generated world manifest, asset catalog, block template and entities as separate JSON values on stdin, with one generated BlockWorld on stdout. No handwritten request object.

- [x] Test committed export equality after T2, two identical clean builds and `TestW5IslandMaterials`. Assert original indices including ore 15, intact geometry, no new resources on existing props, at least two separated exposed finds for iron and coal, all five minerals and `gems < min(iron,coal,salt,sulfur)`. Test the sorting and mosaic costs and place/re-dig the mosaic.
- [x] Run `rtk proxy go test ./internal/world -run TestW5IslandMaterials` and `rtk proxy pnpm --filter @symbios/web test -- island-blocks`. Confirm absent materials or generator.
- [x] Append the 14 design slugs in order. Supply full profiles, matching block yields and palette. For matching yields require mudEligible false and compostDose zero. Verify dry and saturated yields and repeated placement. Clear inherited geology when a test replaces the material table or volume with a synthetic one, including soiledit_test.go and the small runtime test worlds. blockstest.Rules inherits the island table. Replace synthetic material definitions by slug, keeping unique indices. Run `rtk proxy node tests/contracts/testdata/make-block-vectors.mjs` followed by `rtk proxy make gen` and `rtk proxy make check-gen` after the table changes. Copy soil eligibility as specified, leaving old profiles untouched. Configure the five regions, protected scripts, surface exclusions and independently seeded deposits. Inspect real candidate counts before fixing thickness, size and attempts. Add 1 ore → 1 iron ore and 1 iron ore + 1 cut stone → 1 mosaic to stationless recipes. Preserve the unmodified TS template for converter tests. Bound CLI output and validate both directions. Regenerate only world assets with `rtk proxy pnpm --filter @symbios/web assets -- --only world`. Rebuild genuine post-edit digests, never skip a fingerprint check.
- [x] Repeat red commands. Run `rtk proxy pnpm --filter @symbios/web assets:check`, `rtk proxy go test -count=1 -v -run '^TestIslandExportAgrees$' ./internal/blocks/` and the full web and internal/world tests. Gate gzip ≤2 MiB and Go decode ≤150 ms. Compare the browser parse/decode budgets and wet/dry looks on an actual cut.
- [x] Commit `Install layered island terrain and the iron mosaic chain`.

## Task 4 · Expose only visible faces and bind dig cost ★

**Files** — `exposure.go`, `cells.go`, `bundle.go`, `observe.go`, `actions.go`, `edit.go`, `state.go`, `step.go`, `copies.go`, `exposure_test.go`, `checkpoint_test.go`, runtime schedule and restart tests.
**Interfaces** — `(*State).nearestMaterials(from contracts.Vec3) ([]contracts.NearestMaterial, int)` retains its signature. Add `(*State).refreshExposure(c Cell)` and an accepted material index on private dig cursors. Bump actions to 4 and checkpoint to 14 once, retaining 14 through T5 before release.

- [x] Test `TestW5Exposure` against brute force on cliffs, wet cuts and a chunk boundary at opening, edit, clone and restore. With 33 visible slugs require `len(nearest)==32` and the closest late alphabetic slug present. In `TestW5Dig` compare the same refusal for two buried materials, visible underwater digging, a same-tick replacement and a corrupt or missing pin. Include repeated cover, exposure and water/nutrient budget closure.
- [x] Run `rtk proxy go test ./internal/world -run 'TestW5(Exposure|Dig)'` and verify hidden digs currently succeed or cliff faces are missing.
- [x] Build per-chunk derived exposure pages shared immutably until changed. Refresh the edited cell and six neighbours on solid changes. Use feet distance, volume index, line of sight and the 32 closest winners before slug order. Keep 64 nearby. Reuse sight checks before material checks at admission, start and completion. Persist, hash, copy and validate dig pins without treating a legitimate stale target as corrupt. Require a valid dig-only pin and DoneAt equal to AcceptedAt plus ticksFor the pinned DigMillis on restore. Preserve supports, transfer, field and wet edits.
- [x] Repeat red tests. Run `rtk proxy go test ./internal/world ./internal/runtime ./cmd/runtime`. Exercise original examples through legal actions and account for any fixture changes.
- [x] Commit `Reveal exposed faces and lock digging to the admitted material`.

## Task 5 · Simulate bounded resource renewal ★

**Files** — `resources.go`, `resources_test.go`, `bundle.go`, `state.go`, `step.go`, `copies.go`, `actions.go`, `internal/runtime/{runtime.go,systems_test.go}`, `cmd/runtime/main_test.go`, `docs/adr/0017-geology.md`.
**Interfaces** — `ResourceSystem{}` implements System and Scheduled. `(*State).initResources() error` validates nodes. `(*State).resourceOffer(id contracts.EntityID, item contracts.Slug, limit int64) (contracts.ItemStack, int64, contracts.ActionReasonCode)` returns one bounded offer and duration for T6.

- [x] In `TestW5Resources` use rates 0, 0.001, 0.5 and 1000. For a half-rate empty node assert zero after 7,199,900 simulated ms, one after the next 100 ms. Assert no carry on saturation, no full-time banking, off-grid rates rejected, no plant or mineral refills, predictable events for simultaneous renewals. Compare clone, restart and catch-up through changed step length in separate runs. Corrupt owner, ordered carries, range and full states must fail restore.
- [x] Run `rtk proxy go test ./internal/world -run TestW5Resources` and see missing law.
- [x] Compile T1 supplies and validate entity kinds, affordances, caps and rates. Keep ordered positive-rate nodes through insert/remove/restore. Advance after vegetation before actions every tick in `runtime.ProductionSystems` and Lab. Declare resources after vegetation and actions after resources via SystemSpec. Both systems must declare resource_changed when emitting it. Test ordering and transfers with ProductionSystems. Add milli-rate × stepMillis to checked integer carry. Divide by 3,600,000,000 and cap whole stock. Emit one `resource_changed` per actual increase. Hash, clone and checkpoint carries. Require zero for full nodes. Keep empty work constant. Record schedule, format and authority in ADR 0017.
- [x] Repeat red and `rtk proxy go test ./internal/world ./internal/runtime ./cmd/runtime ./cmd/worldlab`. Verify cadence and version on both paths.
- [x] Commit `Replenish declared resource nodes on the simulation clock`.

## Task 6 · Gather once from the correct owner ★

**Files** — `gather.go`, `scenery.go`, `harvest.go`, `plants.go`, `plantdiff.go`, `actions.go`, `observe.go`, `gather_test.go`, `scenery_test.go`, `internal/runtime/vegetation_restart_test.go`.
**Interfaces** — Resolve existing GatherParams to one owner. Generalize `(*State).gatherPlant(id contracts.PlantKey, item contracts.Slug, limit int64) (contracts.ItemStack,error)`. Use T5 for nodes and the existing inventory transfer and W4 plant diff for commits.

- [x] Test `TestW5Gather` against named flora, scenery plants, finite props and renewable nodes. Assert exactly one debit and one matching credit, no change on full inventory, occlusion, invalid selector, interruption, death or depletion. Assert one winner on last-unit contention. Verify ambiguous sap/fruit requests stay invalid after fruit loss. Check stock, projected primary product, reserves, event correlations and public changes across clone, duplicate command and restart.
- [x] Run `rtk proxy go test ./internal/world -run 'TestW5Gather|TestGather|TestClearAndGather'`. Reproduce entity refusal.
- [x] Share reach, visibility, gather eligibility, stage, selector, duration and capacity checks at admission, first step and commit. Keep static uses as authored one-unit operations. Reject double authorship. Default one unit or min(request, available). Keep clear scenery-only. Expose bounded obtainable products with visible fill and gatherability. Populate available gather targets only from the visible gatherable entities, in observation order up to maxActionTargets. Named plants debit the W4 pool once. Refresh primary resource and emit a plant batch only for actual public changes. Non-plant changes use existing resource and inventory events without terrain revision.
- [x] Repeat tests plus `rtk proxy go test ./internal/runtime -run 'Test.*(Gather|Vegetation|Restart)'`. Compare same-band and cross-band changes after restore.
- [x] Commit `Gather visible products from plants and resource entities`.

## Task 7 · Prove the trip and observer continuity ★

**Files** — `cmd/worldlab/{main.go,prospect.go,prospect_test.go,experiments.go}`, `internal/runtime/lab.go` only for missing observation access, `apps/web/src/scene/blocks/{events.test.ts,store.test.ts}`, `scripts/examples/prospect.json`.
**Interfaces** — `worldlab geology -case prospect|gather -seed N` uses `runtime.RunLabWithInputs`, its existing visitor, checkpoint and resume. Generalize commandAt for the selected actor. Lab measurements stay private. Record ordinary action commands and observations, with no new transport.

- [x] Add `TestW5Prospect` and `TestW5GatherTrip`. Require a sighting before each mineral target, valid reachable moves, exact terrain debit, travel between distinct deposits, finite props and no duplication after craft, build or re-dig. Check named berry, six twigs to a stool, and a separate lab node providing 0.5 logs/hour up to two plus a zero-rate control. Browser tests compare missed entity changes and plant parts after reconnect to a newly verified download.
- [x] Run `rtk proxy go test ./cmd/worldlab -run 'TestW5(Prospect|GatherTrip)'` before wiring. Verify the missing trip.
- [x] Load the installed island with its creature. Use a discovery pass with world.Observe to choose a legal route. Require a bounded sighting strictly before targeting a mineral. Record sighting, command, result and inventory. Freeze the complete ordered LabInputs.Commands before the verification pass and bind it to resumed checkpoints. The read-only visitor sees commands after admission and cannot submit new ones. Independently enumerate the seam and verify it emptied. Resume a checkpoint in the cut and compare event suffix, remaining cells, hash and stock to an uninterrupted walk. Revisit after a seasonal transition. Add the gathering case with isolated driftwood. Keep the external supply out of the island. Test incremental and cold viewer state.
- [x] Repeat red plus `rtk proxy pnpm --filter @symbios/web test` and run both long cases explicitly. Record hashes, replay cursor and visual checks in the ledger.
- [x] Commit `Demonstrate prospecting, permanent depletion and harvesting in World Lab`.

## Task 8 · Verify two years of scarcity

**Files** — `cmd/worldlab/{scarcity.go,scarcity_test.go,layouts.go,prospect.go}`, `docs/superpowers/evidence/2026-12-14-w5/`.
**Interfaces** — T7 runner with `-case scarcity`, island rules on a small template, T2 generation once before `runtime.NewLabWorld`. Keep the fieldlab defaults unchanged.

- [x] Add `TestW5Scarcity` and negative checks for a synthetic refill, an injected subsidy, all plants lost, no second source, no shortage and a false positive from stored inventory. Require `year2Harvest > 0` backed by paid new production.
- [x] Run `rtk proxy go test ./cmd/worldlab -run TestW5Scarcity` to expose missing verification.
- [x] Derive ticks from the clock and climate. Deplete seam one in year one. Attempt periodic harvests through two full years. Record refusals and prove a gap and later recovery. Reach seam two with seam one still empty. Track live population, product inputs, closing stocks and plant balance. No test-only replenishment. Keep raw runs under ignored `.data/w5`.
- [x] Repeat red. Run `rtk proxy go run ./cmd/worldlab geology -case scarcity -seed 20261207` twice and compare digests and balances. Keep actual outcome even on ecological failure.
- [x] Commit `Measure multi-year scarcity and renewed harvests`.

## Task 9 · Integrate, review and freeze W5

**Files** — `docs/reviews/2026-12-14-geology.md`, `README.md`, `docs/wiki/{roadmap.md,lab.md}`, `contracts/README.md`, this ledger and [world-first](2026-12-10-world-first.md).
**Interfaces** — Reuse existing suites and T7–T8 artifacts. Observe a running local viewer. Never copy production data.

- [x] Compare clean rebuild, asset sizes, sight cost, idle ticks, edited chunks and checkpoint/restore against `033e07e` on the same host. Include the input hash and settings. Reproduce digging, wall, breach, witnessed depletion, observer restart and resource transfers through real actions.
- [x] Run `rtk proxy make ci` (test and smoke), `rtk proxy make db-test` and `rtk proxy make race` with isolated PostgreSQL and `rtk proxy sh docs/wiki/run.sh build`. Assert clean generation, no live calls, no dropped verification failures. Record the reviewer findings from base through integration and fix defects test first.
- [x] Freeze the geology and publish exact checks, measured limits, release decision, any failures and deferred erosion and lava. Commit `Record W5 integration evidence and frozen settings`.

## Task 10 · Measure ecological effects afterwards

**Files** — `cmd/worldlab/{ground_comparison.go,ground_comparison_test.go,vegetation_cases.go}`, `docs/reviews/2026-12-14-ground-comparison.md`, small tables in the W5 evidence directory.
**Interfaces** — `worldlab geology -case ecology -seed N`, existing vegetation and hydrology readings. New arms use the same production engine. Preserve the original W4 verifier.

- [x] Test `TestW5GroundComparison` rejects shifted founders, weather, cut geometry, drainage or thresholds. Assert exact repeat within an arm and identical opening vegetation RNG across arms. Allow later population-driven draws to differ.
- [x] Run `rtk proxy go test ./cmd/worldlab -run TestW5GroundComparison` before implementing pairs.
- [x] Compare original and layered openings without a creature, then matching no-dig and single legal dig arms for two exposed beds with a fixed receiving valley. Distinguish untouched faces, outcrops and cuts. Record paired forcing, infiltration, drainage, pool area and duration, downstream moisture, mass, nutrient losses, establishment and succession. Report null effects and failures.
- [x] Repeat the test. Run three years per case across 20261207, 20261208, 20261211, 20261219 and 20261220. Check budgets, input identities and repeats independently. Recheck affected suites and retain W4 evidence without automatically changing any law or criterion.
- [x] Commit `Compare ecological effects of exposed W5 ground`.
- [x] Obtain final whole-branch review.

## Ledger

- **Baseline** · `033e07e` fast-forwarded into local main. `rtk proxy make test` on the branch and `rtk proxy make ci` on merged main passed with isolated PostgreSQL required. An early baseline run warned about Node 24. The repeat at `033e07e` on pinned Node 26.14.0 passed CI and smoke with PostgreSQL required. W4 acceptance stays open. Design and milestone records at `d4304df` and `7118266`. No push.
- **1 · Contracts** · `00c13cf`. The Go and TypeScript readers originally lacked W5 fields and version 7.0.0. Test fixtures now cover bounds and the hand-built case. `rtk proxy make gen` wrote 78 files for 310 contracts. The contract, generation, type and full `rtk proxy make test` checks passed.
- **2 · Generator** · `a58ac33`. Initial failures on seed, exclusions and rule validation. `rtk proxy go test ./internal/world -run TestW5Geology -count=1`, `rtk proxy go test ./internal/blocks` and `rtk proxy make test` passed. The independent review approved the generator and suggested an isolated interpolation test across grid boundaries.
- **3 · Island** · `c53e681`. Tests failed first on the old table and missing veins. The regenerated island matched two builds and passed the material, web, asset and full test suites. Go and the browser agreed on `1d3f4f1efe5e436b`. The viewer showed orange iron, coal in pale rock and wet gravel. The browser took 3.5 ms for validation and 25.1 ms to decode all chunks in the best of three trials. The export contains 666 coal, 594 iron ore, 136 salt, 51 sulfur and 6 gemstone cells.
- **4 · Faces and digging** · `f39aee0`. Red tests exposed missing faces, a wrong 32nd result, a buried dig, a replacement mined at the old cost and an invalid cursor restored. The exposure and dig tests, both original scripts and `rtk proxy make test` passed after separating the historical provider fixture from the W5 observation. The independent review approved this step and suggested a direct check of the exposure bit after resealing a fork.
- **5 · Resources** · `85340d8`. Invalid renewals were accepted and the schedule lacked a resource step. All ten `rtk proxy go test ./internal/world -run TestW5Resources -count=1 -v` cases passed. The four-package suite and `rtk proxy make test` passed after the restart fixture included resources law 1. Review verified the renewal order against movement. Task 6 checks renewal followed by a same-tick gather at capacity, which requires the new gather handler. See Task 9 for integration checks.
- **6 · Gathering** · `2f081d5`. The original handler refused visible entity gathers. `rtk proxy go test ./internal/world -run 'TestW5Gather|TestGather|TestClearAndGather'` and `rtk proxy go test ./internal/runtime -run 'Test.*(Gather|Vegetation|Restart)'` passed after the fix. Refreshed the stale W5 observation with `SYMBIOS_WRITE_FIXTURES=1 rtk proxy go test ./internal/runtime -run '^TestDigAndBuildObservationFixture$'` and `rtk proxy make gen`. Full `rtk proxy make test` passed. Independent review approved ownership, restart and the gather on the filling tick.
- **7 · Trips** · `36ba88c`. Missing example, trip and observation provenance checks failed first. `rtk proxy go test ./cmd/worldlab -run 'TestW5(Prospect|GatherTrip)'` passed. A stale reconnect snapshot and incorrect final use count failed the two viewer assertions. `rtk proxy pnpm --filter @symbios/web test` passed 566 tests with the correct inputs. The [walks and replay hashes](../../reviews/2026-12-14-geology.md#witnessed-trips) include the quarter-year return. Review requested stricter debit correlation and write-error checks, completed in Task 8.
- **7a · Inlay** · `2c272fa`. The [live placement](../../reviews/2026-12-14-geology.md#watch-the-cut) first showed plain faces. Three assertions failed in `rtk proxy pnpm --filter @symbios/web exec vitest run src/scene/blocks/mesher.test.ts`. All passed with the diamond, along with 569 web tests and 62 asset checks. The reviewed fix preserves distant geometry. A dense two-slab probe verified 32-bit indices.
- **8 · Scarcity** · `5a3cebf`. `rtk proxy go test ./cmd/worldlab -run TestW5Scarcity` first showed a missing command, accepted mismatch and lost write error. Negative cases also caught unsupported refills and income. `rtk proxy go test ./cmd/worldlab -run 'TestW5(Scarcity|Prospect|GatherTrip)'` and `rtk proxy make test` passed. Four pilot plots flooded. Fixed the missing-owner panic, then froze one draining ridge before [two identical full runs](../evidence/2026-12-14-w5/scarcity.md). One oak survived 120 daily attempts. Four harvests yielded 80 twigs, including 20 grown in year two. This result applies only to that demonstration.
- **9 · Integration** · `f0528f7` closed the two earlier review suggestions. A Go overlay truncating interpolation and leaving stale exposure bits failed both new assertions. `rtk proxy go test ./internal/world -run 'TestW5(Geology|Exposure)' -count=1` passed without mutations. [Frozen inputs, measurements, viewer, review and exact checks](../../reviews/2026-12-14-geology.md) cover the implementation through `5a3cebf`. Required PostgreSQL CI and smoke, the separate database suite, targeted race checks, web build and wiki build passed. VitePress warned about minified chunks over 500 kB. Task 10 used these settings.
- **10 · Ground comparison** · `4a24ccf` and `684c173`. `rtk proxy go test ./cmd/worldlab -run TestW5GroundComparison` first failed on the missing command, then accepted seven changed inputs and missed a downstream reading. All cases passed after implementation. The [comparison report](../../reviews/2026-12-14-ground-comparison.md) records the full commands and results. Five climates × six scenarios × two runs of 77,760,000 ticks produced 30 exact repeats. Independent checks covered 777,630 field readings, every balance, all evidence digests and 38,010 historical daily rows. The original and layered basins matched. No supporting outcrop changed. One peat cut met succession and zero scenarios passed the full W4 test. No ecological rule changed. Frozen source and binary hashes matched before and after `rtk proxy make ci` with PostgreSQL required and `rtk proxy go test -race -count=1 -timeout 15m -run '^(TestW5.*|TestW3FieldSocket.*)$' ./cmd/worldlab/`. Both passed.

## Whole-branch review

The independent review of `033e07e..b8dc4cc` checked the 169 changed files in passes, compared generated outputs and recalculated all 20 ecological contrasts. It identified one visibility problem and two documentation errors.

- At one metre of vision a creature could inspect a stone within reach but beyond its sight. `7f79a36` bounded the nearby search by both ranges. The test failed before the change and passed afterwards. The same commit documented the difference between a thinning buried layer and a depth-zero deposit, and captured both output streams in the experiment instructions. A 3,000-tick pilot recorded all six repeat results.
- A scoped review confirmed both documentation corrections and found a remaining discrepancy at the sight boundary. On arm64 the same distance squared rounded to 1 with fused arithmetic and 1.0000000000000002 with separate rounding. At feet (2.2485, 1.5, 1.2817553253438467), the observation revealed stone at (4, 2, 4) and the dig returned `unknown_target`. An independent test using a fresh state reproduced this. `271d583` made block reach use the same distance calculation as sight. The permanent regression failed before that change. The regression and the independent check passed afterwards. The controller verified this final correction directly.
- The Mind provider, rendering variants specific to the private comparison and any W4 calibration remain outside this review. The original research question about tree succession stays open.

### Verification after review

The two public sight regressions ran before and after each correction. The controller also tested the arm64 case independently with a Go overlay. `rtk proxy go test ./internal/world ./internal/runtime ./cmd/runtime -run 'TestW5Exposure|Test.*(Dig|Build|Observ)|TestEveryReasonCodeIsReachable' -count=1` passed.

```sh
rtk proxy go test ./internal/world -run '^TestW5Dig$/^out_of_vision_but_within_reach$' -count=1 -v
rtk proxy go test ./internal/world -run '^TestW5Dig$/^just_beyond_the_vision_boundary$' -count=1 -v
rtk proxy go test -race -count=1 -timeout 15m -run '^(TestW5.*|Test.*Observ.*)$' ./internal/world/ ./internal/runtime/
```

For the basin comparison, the only commanded action in each treatment is a single dig on the first day. Nothing issues actions on subsequent days. The [three-year record](../../reviews/2026-12-14-ground-comparison.md) comes from the original frozen build. After the distance fix, we ran all 30 cases for one day with both the frozen and corrected executables. Each case included its own repeat. For each executable and seed, we ran the command below with separate output directories.

```sh
GOMAXPROCS=1 rtk proxy "$worldlab" geology -case ecology -seed "$seed" -ticks 432000 -out "$root/$seed" >"$root/$seed.log" 2>&1
```

All 30 comparisons matched file by file, excluding throughput in the reports. Daily rows, fields, budgets, commands and checkpoint states also matched the first day of the original three-year records. A checkpoint's outer digest includes the experiment duration, so the equal-duration builds were compared on that digest and the cross-duration check used the underlying state and trace. The remaining 179 days were not rerun after review. The two-year scarcity and gathering logs matched the original runs byte for byte.

The final code at `271d583` passed `rtk proxy make ci` with PostgreSQL 18.7 required, `rtk proxy make db-test` and the W5 and observation race command above. CI covered 503 contract, 63 mock Mind and 569 web tests. Smoke restored tick 1,455 from checkpoint 1,200 and replayed 51 events. The [earlier race and build checks](../../reviews/2026-12-14-geology.md#verification) include the repository's targeted race suite and its timing exclusion. No operator store or live model was used.

```sh
GOMAXPROCS=1 rtk proxy go run ./cmd/worldlab geology -case prospect -seed 20261207
GOMAXPROCS=1 rtk proxy go run ./cmd/worldlab geology -case gather -seed 20261207
GOMAXPROCS=1 rtk proxy go run ./cmd/worldlab geology -case scarcity -seed 20261207
```

The prospecting log also matched byte for byte. The restored and uninterrupted walks ended at tick 6,491,000, event cursor 10,944, with 1,449 mineral cells and the same recovered mosaic. All three review findings are resolved. The W5 worktree retains the raw data. W4 acceptance remains open.

## Rulings I made

These decisions are in execution order. Each records the risk to check if the assumption changes.

| Decision | Risk or limit |
| --- | --- |
| 1. Use independent reviews for starred tasks and the complete branch, following the project roadmap. | A wiring issue could escape until integration. |
| 2. Keep the worktree with the W4 and W5 raw data. | Removing it would lose the original evidence. Only the compact results are in Git. |
| 3. Give the generator the validated asset manifest. | Positions alone could miss part of a rotated support. |
| 4. Discover the route first, then freeze commands and replay. | Acting on observations after command admission could change replay inputs. |
| 5. Give new materials matching drops and no mud conversion or compost dose. Reset inherited rules only in complete fixture replacements. | Wet digging could otherwise pay a different item or change nutrients. |
| 6. Check elapsed dig time against the pinned material on restore. | A shortened cursor could undercharge a dig. |
| 7. Declare stock changes from both renewal and actions. Run vegetation, renewal and actions in that order. | A conflicting writer would invalidate the schedule or credit a harvest at the wrong time. |
| 8. Begin under the implementation approval and apply the subsequent plan confirmation. | A change in direction during planning could have required rework. |
| 9. Derive invalid test indices from material count and select materials by name. | Expanding the table could turn a negative test into a valid case. |
| 10. Fix the gap, masks, sampling windows and probes from the original basin. Separate local wetness from global flows. | Moving the comparison could produce an apparent effect at a different site. |
| 11. Empty a known product and match subsequent debits to its owner, command and inventory. Count shortages only when harvest could otherwise proceed. | Opening inventory or another plant could mimic new production. |
| 12. Allow a layer to taper to zero within its range. Use block elevations and material slugs. | A zero thickness can put rock immediately below protected ground. |
| 13. Return `unknown_target` for concealed digs, including air and bedrock. | More specific refusals could disclose buried material. |
| 14. Reject enclosed digs in liquid fixtures, then seed the cavity and dig the accessible lip. | The flow tests assume the pit already exists. |
| 15. Initially separated the provider observation from the live W5 fixture. Decision 22 supersedes this. | Using the old fixture to describe current sight would hide a regression. The Mind provider still targets scenery for gathering. |
| 16. Define one season as a quarter of the installed year, 6,480,000 ticks. | A shorter sample could mistake temporary conditions for depletion. |
| 17. Keep unsorted surface ore and all five new minerals finite. Require explicit supplies on gatherable resource nodes. | An implicit refill would defeat scarcity. |
| 18. Use the exact installed island for seed 20261207 and keep its exported cells fixed under other climate seeds. | Other climates can change harvests. This does not sample new terrain. |
| 19. Select a drained ridge for the scarcity demonstration after flooded pilots. | Survival and regrowth on this one plot cannot establish landscape-wide resilience. |
| 20. Preserve the original basin, pond profiles and W4 verifier. Give the two comparison beds distinct local names and the W5 soil values. | No new supporting outcrop appeared there. The result covers intact caps and single cuts at this site. |
| 21. Use the same separately rounded squared distance for block reach and vision, including positions between cell centres. | At a one-metre boundary, a fused sum on arm64 could reveal a block the dig check rejected. |
| 22. Replace the two observation inputs with one current fixture under the development policy. The live surface ore sorting recipe stays. | Testing an obsolete view could hide integration failures. Removing a finite surface product would change the island economy. |
| 23. Version the integrated W5 change once against the preceding main. Require fresh development worlds after a breaking change. | An intermediate build with the same versions cannot be identified by its Git commit when loading a save. |

## Deferred minors

All three items deferred during task review were closed before the final review.

- Task 2. Check layer interpolation across nodes and chunk seams. Covered in `f0528f7`.
- Task 4. Check the exposure bit on both sides of a fork after resealing a cut. Covered in `f0528f7`.
- Task 7. Reject a mismatched debit and report an evidence write failure. Covered in `5a3cebf`.

The separate Task 7a dense mosaic check reached 87,048 vertices and verified 32-bit indices. GPU performance for very large walls remains unmeasured.

## Current development build

Local main advanced from `033e07e` to `48e96b7` and passed `rtk proxy make ci` including smoke and required PostgreSQL. The current-only direction supersedes any earlier suggestion to keep a parallel input for the provider. `6233b03` replaces the old observation in place and removes the duplicate. Go and the mocked Mind now share [one island observation](../../../contracts/v1/fixtures/valid/Observation/dig-and-build.json). The two affected rule tests check the newly visible gravel target. No model or provider code changed. `2420259` records the development rule in AGENTS.md and simplifies the recovery guide.

The old fixture first failed `rtk proxy go test ./internal/runtime/ -run '^TestDigAndBuildObservationFixture$' -count=1`. After updating the input and running `rtk proxy make gen`, two movement expectations failed. All 18 rule tests then passed with `rtk proxy pnpm --filter @symbios/mind test test/rule-based.test.ts`. The current suites have 502 contract tests and 63 Mind tests. `rtk proxy make check-gen` and `rtk proxy go test ./tests/contracts/... -count=1` passed.

W5 replaces main's protocol 6, checkpoint 13 and actions law 3 with protocol 7, checkpoint 14 and actions law 4. There is no save conversion, alternate reader or silent reset. The loader checks declared versions, bundle and schedule. Intermediate W5 commits shared these labels during development. Start fresh after breaking changes within a development cycle. Recovery between those commits is unsupported.
