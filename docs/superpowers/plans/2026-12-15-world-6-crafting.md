# W6 Crafting and Workshop Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a workshop from the installed island's own resources and demonstrate all fourteen crafting chains in one continuous trip.

**Architecture:** Go owns a bounded recipe graph, retained tools, station entities and timed world actions. Only the kiln and still progress unattended, one batch per station. Production, replay and World Lab use one kernel and generated contracts, with the observer consuming committed changes.

**Tech Stack:** Go 1.27.4, Node 26.14.0, pnpm 12.27.0, JSON Schema and contractgen, Vitest, Three.js, file log and PostgreSQL 16+.

**Spec:** [Approved W6 design](../specs/2026-12-15-world-6-crafting-design.md) at `9f83083`, approved for planning on 15 December 2026. Read it alongside the [survey](../evidence/2026-12-15-w6/island.md) and [world-first roadmap](2026-12-10-world-first.md). **Reviewed with a closing task added on 15 December.** All 20 tasks passed their W6 checks on 16 December. See the [release decision](../../reviews/2026-12-15-workshop.md) and [verified trip](../evidence/2026-12-15-w6/trip.md). The W4 ecology gate stays open.

## Global Constraints

- On authorization, create a separate `codex/w6-crafting` worktree from the reviewed plan commit, including `9f83083`. Runtime comparison base `83c534a`. Preserve ignored studies and existing stores. Read `AGENTS.md`, architecture, ADRs and `contracts/README.md`.
- One fresh implementer at a time, in order. The controller verifies each commit, requests independent review on ★ tasks, records corrections and keeps the [ledger](#ledger). No Fable agents. Finish with a fresh whole-branch review. No publication implied.
- Go alone changes world state. Pure kernel, checked integers, `world.Rand`, ascending IDs, fixed steps, no IO or map-order dependence. Generate and validate Go and TS contracts at both boundaries. Use pnpm, erasable TS and `.ts` imports.
- Protocol **9.0.0**, block format **2**, checkpoint **16** with 17 sections. Replace obsolete fixtures and reject incompatible saves. Start fresh after bundle, schedule or format changes, including between interim builds.
- Phase zero at 100 ms. Weather 1 / 3,000 ticks → rain 2 / 5 → soil 4 / 3,000 → liquids 8 / 5 → vegetation 2 / 3,000 → resources 1 / 1 → workshop 1 / 1 → actions 6 / 1. Record any necessary change to an existing scheduled law before freezing evidence.
- Seed 20261207. One day is 432,000 ticks. Start with 3 berries, 2 carrot seeds and 16 slots, no other grants. Keep climate, biological thresholds and the W4 verdict independent of W6.
- Leave `apps/mind`, strict draft, decision envelopes, needs, memory, scheduling and paid calls alone. No wear, automation queues, dismantling, spoilage, simulated offline time or general fluid containers.
- Use the design's [recipe table](../specs/2026-12-15-world-6-crafting-design.md#fourteen-demonstrations) and [action table](../specs/2026-12-15-world-6-crafting-design.md#actions-and-perception) as acceptance data. No recipe ID or island coordinate switches in the kernel.

## Review Focus

1. A stale pickup arrives after someone has taken the first batch and loaded an identical second one. The new batch stays intact. T7.
2. A placement spans a hidden occupied cell and an earlier visible unsupported cell. Moving the hidden blocker cannot change the refusal, inventory or next ID. T5.
3. A one-litre pool has an outstanding 1 mL soil claim. Neither gathering nor drinking may spend the litre. T8, T10.
4. A natural seed lands just before the creature sows the same species on the same support. Preserve unique ordinals and account for the refused sow exactly once. T9, T16.
5. A nearly full pack gains its first bag in a single transfer and later tries to lose its last one. Repack with the final capacity, including after restore. T3.

---

## File map and execution conventions

| Responsibility | Paths and tasks |
| --- | --- |
| Wire data and bundle rules | `contracts/v1`, `tests/contracts`, `packages/contracts`, generated peers, `internal/world/bundle.go` and new `workshop_rules.go` · T1–T2 |
| Transfers and time | `internal/world` inventory, cursors, checkpoint, placement, due jobs, craft, water, seed and other handlers · T3–T10 |
| Perception and content | `internal/world/observe.go`, `worlds/island`, `assets/source`, `assets/runtime` and `apps/web/src/scene` · T11–T13 |
| Delivery and proof | `scripts`, `cmd/runtime`, `internal/runtime`, `cmd/worldlab`, `docs/superpowers/evidence/2026-12-15-w6` · T14–T18 |
| Cleanup, documentation and release | W6 changes above, `README.md`, `AGENTS.md`, `contracts/README.md`, `docs/{architecture.md,adr,wiki,reviews}` and both plans · T19–T20 |

Paths start at the repository root. In T2–T11 unqualified Go filenames are under `internal/world/`. In Go snippets `c` denotes `symbios/generated/go/contracts`. Assertions are excerpts inside the named test after arranging the case. Use existing `workWorldWith`, `workCommand`, `stepActions` and `scheduledSteps` in `work_test.go`. Use the production schedule for integration and recovery.

Install pinned tools and run `rtk proxy pnpm install --frozen-lockfile` once in the execution tree. Save the starting SHA and run `rtk proxy make check-gen` and `rtk proxy go test -count=1 ./internal/world ./cmd/worldlab`. Record baseline failures separately. Keep intermediate builds testable by using small complete test catalogs until T12 installs the island content. Do not publish intermediate saves.

For each task, run the indicated red check, confirm the stated failure, then repeat the identical command after implementing. Green means exit zero with the named cases actually run. Keep any fixture changes in the commit that changes the projection. Run `rtk proxy make gen` after fixture or schema edits and `rtk proxy make check-gen` before committing them. For every commit stage only the task's listed files and its generated outputs by explicit path, check `rtk git diff --cached --check` and use the indicated commit subject. For the first cycle after T1, also run `rtk proxy go test ./... -run '^$'` to catch generated binding drift in test-only constructors. Record actual commands, outcomes, SHA, review and remaining limits. Resolve a failed gate at its cause before continuing.

### Task 1 · Define the current contracts

**Files** — Create `contracts/v1/workshop.schema.json`, `tests/contracts/w6_test.go` and `packages/contracts/test/workshop.test.ts`. Edit `contracts/v1/{VERSION,openapi/{mind,observer}.openapi.json}` and the `world-manifest`, `action-definition`, `action-command`, `entity`, `creature-body`, `observation`, `world-event`, `lab-start` and `lab-report` schemas there. Update `contracts/v1/fixtures/{valid,invalid,streams}`, `worlds/{island,fieldlab}/manifest.json`, `internal/world/{navigation,work}_test.go`, `tests/contracts/{invariants,w3,w4,w5}_test.go`, `packages/contracts/test/{geology,vegetation}.test.ts`, `contracts/README.md` and generated `generated/go/contracts` and `packages/contracts/src/generated`.

**Interfaces** — Produce `WorldManifest.workshop: WorkshopRules` with required arrays `items: ItemRule[]`, `tools: ToolRule[]`, `stations: StationRule[]` and `objects: ObjectRule[]`. Keep existing `Recipe.stationAssetId` and `CraftParams.stationEntityId`. Use named bounded definitions per [contract subset](../../../contracts/README.md).

- [x] Add `TestW6Contracts` and a mirrored TS fixture test. Assert `expect(parse("WorldManifest", island).protocolVersion).toBe("9.0.0")`, `expect(validate("WorldManifest", {...island,protocolVersion:"8.0.0"}).ok).toBe(false)`. Round-trip a valid load, collection, source draw, planted bed, ready entity, inspection and job event. Reject double targets, duration zero, ninth slot in a recipe, 129 recipes and every table limit + 1.
- [x] Run `rtk proxy pnpm --filter @symbios/contracts test -- workshop`. Expect the manifest to report 8.0.0 when the test requests 9.0.0.
- [x] Set 9.0.0, including both OpenAPI versions, the exact protocol patterns in WorldManifest, LabStart and LabReport and the six stream recordings. Keep valid WorldManifest/island.json byte-identical to the island manifest. Set the inventory and carry limits to 64 and describe capacity after bonuses. Cap the four tables at 256 items, 16 tools, 32 station types and 64 objects. Key by `itemType`. Require nutrition, fuel, heat, hardness 0–1,000, buoyancy −1,000…1,000 and edible. Bound optional stack limit, slot bonus, drinkability, seed species and sowing soils. Tools declare action, target slug, speed divisor and requirement. Stations declare asset, hands-on or processing mode, heat limit and restricted air capability. Objects declare asset, kind, affordances and optional light or transmission. Author current material rows for both worlds, including Field Lab mud. Empty capability arrays are valid.
- [x] Require 1–8 inputs and outputs, positive actor duration, optional `toolItemType`, `fuelItemType`, `heatRequired`, `restrictedAir`, `minLightPermille` and `processMillis` (1–43,200,000). Add optional `toolItemType` to dig, clear, gather and craft, `collectLoadId` to craft and target ID to rest. Use `WaterSource{bodyId,cell}` as `source`. Gather chooses one entity, scenery or source. Drink chooses one entity, source or item. Water chooses an entity or support cell. Extend ActionTargetKind with `entity_scenery_or_source`, `entity_item_or_source`, `entity_or_cell` and `optional_entity`. Use them for island gather, drink, water and optional rest, sleep and craft targets at T12. Bind named water entities via optional `Entity.waterBodyId`. Preserve all 15 kinds.
- [x] Add optional `Entity.placedItemType`, `Entity.job: StationJob` with `recipeId, loadCommandId, loadedTick, dueTick, state` (running/ready). Add typed `station_job_changed` (station, recipe, load, transition), `inspected` (observed entity) and `water_transferred` (body or bed, operation and mL) payloads, and eat/drink edit causes. Add optional `Observation.workshop: WorkshopView` containing recipe offers (128 with ≤32 station IDs each), ready pickups (32), tools (16), object choices (64) and work light. Use `WorkshopView.{recipes,pickups,tools,objects,lightPermille}`. Each recipe offer names recipe, input and output stacks, tool when needed and ordered station IDs. A pickup names station, recipe and load. Add apparent idle/running/ready state to visible station entries and usable finite source information to observed water. Allow 64 block choices. Add opening carried, carried, drawn, consumed and irrigated mL to `LabWaterBudget` and added mass/nutrients to `LabVegetationBudget`. Use required bounded integers and revise fixtures.
- [x] Regenerate with `rtk proxy make gen`. Keep invalid samples invalid for their intended reason. Update version comparisons without changing the strict draft, decision schema shapes or unrelated lockfile numbers. Use explicit empty slices for new tables in `internal/world/navigation_test.go` and populate the small `internal/world/work_test.go` catalog. Verify `rtk proxy pnpm --filter @symbios/contracts test` includes the fixture suite. Update the synthetic world and island invariants in `tests/contracts/invariants_test.go`.
- [x] Repeat the check. Require `rtk proxy go test ./tests/contracts/... ./tools/contractgen/...`, `rtk proxy pnpm -r run typecheck` and `rtk proxy make check-gen` green.
- [x] Commit `Define W6 workshop, action and observation contracts`.

### Task 2 · Compile a bounded catalog ★

**Files** — Create `workshop_rules.go`, `recipe_graph.go` and `workshop_rules_test.go`. Modify `bundle.go`, `work_test.go`, `bundle_test.go`, `navigation_test.go`, `inventory_test.go`, `soiledit_test.go`, `harvest_test.go`, `resources_test.go` and `cmd/worldlab/prospect.go`.

**Interfaces** — Consume T1. Produce `(*Bundle).compileWorkshop() error`, `(*Bundle).itemRule(c.Slug) (c.ItemRule, bool)` and `(*Bundle).recipeByID(c.Slug) (c.Recipe, bool)`. Keep ordered slices for publication and indexes for lookup only.

- [x] Use `bundleError` in `TestW6Catalog`. Assert `if err == nil { t.Fatal("accepted cyclic kiln") }` for a brick-built kiln and for a tool that requires itself. Assert `if depth != 12 { t.Fatal(depth) }` on a legal 12-step path. Reject 13, duplicate IDs/stacks, free output, dangling species, asset or station, insufficient heat and impossible actor durations.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6Catalog$' ./internal/world`. Expect the cycle to load or the compiler to be absent.
- [x] Call the compiler after scenery and species initialization. Validate catalog references, kind-specific tool groups, unique station assets, complete object bindings, light bounds, legal fuel costs and one explicit fuel input per hot recipe. Reject fuel or processing time on a bench, recipes that generate raw water, and renewable supply of finite inputs. Keep synthetic test catalogs explicit, including `test.bench` in `workBundleProps`, generated filler item slugs in `fullStacks`, artificial soil yields and the Lab driftwood log. Never infer missing rows in production.
- [x] Implement `recipeDepth(rules c.WorkshopRules, recipes []c.Recipe) (int, error)` in `recipe_graph.go`. Index every producer of each input, required tool and station item. Traverse in sorted order with visiting marks and memoized maximum depth. Follow alternatives, exclude passive uses and never credit retained tools. Validate installed supply separately in T12.
- [x] Repeat the check. Require `rtk proxy go test ./internal/world ./tests/contracts ./cmd/worldlab` green, including the field garden and renamed-recipe equivalence.
- [x] Commit `Compile bounded workshop rules and reject circular prerequisites`.

### Task 3 · Make inventory capacity and saves agree ★

**Files** — Modify `inventory.go`, `bundle.go`, `gather.go`, `scenery.go`, `state.go`, `copies.go`, `step.go`, `ckpt_{envelope,json}.go` and `internal/world/ckpttest/fixture.go`. Test in `inventory_test.go`, `copies_test.go`, `checkpoint_test.go`, `ckpt_envelope_test.go` and `internal/runtime/systems_test.go`.

**Interfaces** — Keep `(*State).planTransfer(*c.Entity, []c.ItemStack, []c.ItemStack) ([]c.ItemStack, []c.InventoryChangedEvent, c.ActionReasonCode)`. Add `(*Bundle).capacityFor([]c.ItemStack) int64` and `(*State).commitInventory(*c.Entity, []c.ItemStack)`. Use T2 rules.

- [x] Add `TestW6Packing` with 16 distinct stacks then a bag. Assert `if len(inv.Items) != 17 || inv.Capacity != 24 || actor.Creature.CarryCapacity != 24 { t.Fatal(inv) }`. Try a second bag, losing the last bag with 17 other stacks, five juices vs five fermented drinks, full-stack merges and a corrupt saved capacity. In `TestW6Envelope` assert `if CheckpointVersion != 16 { t.Fatal(CheckpointVersion) }`.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6(Packing|Envelope)$' ./internal/world`. Expect the 17th stack or version check to fail.
- [x] Normalize by item slug with each stack limit capped by the manifest maximum. Derive one +8 bonus from final bag presence, capped by 64 slots and 10,000 units. Reject unaffordable takes before adds, preserve sorted deltas, and commit capacity and items through one helper in transfer, gather and clear. Apply the identical derivation on opening and restore.
- [x] Set `envelopeVersion = 16` and `SYMB\x10` in writers, tests and corruption helpers. Keep the 17 tags, CRC, 64 KiB header and 256 MiB ceilings. Preserve the 10-tick checkpoint period and last three saves. Reject format 15 before inflation. Update `copyCommand` and `copyEntity` for every new pointer, nested source and job. Mutate the original command and one clone to prove complete separation. Verify decoder list limits against the new records.
- [x] Repeat the check. Run `rtk proxy go test ./internal/world ./internal/runtime ./cmd/runtime`, including cold rejection and the existing size gate.
- [x] Commit `Derive pack capacity atomically and pin checkpoint 16`.

### Task 4 · Bind tool use to the timed action ★

**Files** — Create `tools.go` and `tools_test.go`. Modify `actions.go`, `edit.go`, `gather.go`, `scenery.go`, `copies.go`, `actions_test.go`, `craft_test.go`, `kernel_test.go`, `internal/runtime/{systems,vegetation_restart}_test.go`.

**Interfaces** — Add `(*State).toolDuration(actor *c.Entity, kind c.ActionKind, target c.Slug, tool *c.Slug, baseMS int64) (int64, c.ActionReasonCode)` and `(*State).validateTiming(a activeAction, cmd c.ActionCommand) error`. Consume T2 and existing `ticksFor`.

- [x] In `TestW6ToolTiming` assert `if gotMS != 1001 || s.ticksFor(gotMS) != 11 { t.Fatal(gotMS) }` for 2,001 ms divided by two. Cover a cleared target on reload, forged duration, unsuitable tool, a missing knife for sap in a tiny typed catalog, changing tools after admission and a lost tool on the first craft tick.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6ToolTiming$' ./internal/world`. Expect unadjusted timing or unrestricted sap.
- [x] Pin the selected item through the immutable command and pin target group and base milliseconds on the private cursor where they cannot be recovered from the command. Compute ceiling division before tick rounding. Resolve bare-hand, required and accelerated cases from rules. Knife halves reed gathering, axe halves woody clear, pick halves rock/ore digs, spade halves soft ground. Debit no tool. Show the selected tool through `Creature.HeldItem` during work and clear it on every terminal path.
- [x] Set actions law 6. Replace the four-kind start whitelist in `stepTimed` with revalidation for every timed handler, including craft. Recheck at completion, comparing accepted identity and duration. For T5–T11 add each handler and its compiled duration to the validation switch in the same commit. When registration changes a fixture, perform the T11 refresh in that task. Validate immutable pins, cursor shape and timing during restore without treating a legitimately lost target as save corruption. Keep move timeout semantics. Keep declarations and schedule tests exact as subsequent tasks add emissions.
- [x] Repeat the check. Run `rtk proxy go test ./internal/world ./internal/runtime ./cmd/runtime`. Confirm the original stationless plank still takes 20 ticks and earlier geology trips still work bare-handed.
- [x] Commit `Pin tool effects and revalidate every timed action`.

### Task 5 · Place complete constructions without hidden probes ★

**Files** — Create `place.go` and `place_test.go`. Modify `actions.go`, `blocknav.go`, `state.go`, `step.go`, `kernel_test.go`, `actions_test.go` and `blocknav_test.go`. Reuse `sight.go`, `edit.go` and `scenery.go`.

**Interfaces** — Produce `(*State).planPlacement(actor *c.Entity, p c.PlaceParams) (c.Entity, c.ActionReasonCode)` and `(*State).checkPlaced(e c.Entity) error`. Use `assetBox`, `rotated` and T3. Register `place` through the existing `actionHandler`.

- [x] In `TestW6Placement` compare both hidden-blocker worlds at admission, start and completion. Assert `if why != c.ActionReasonCodeUnknownTarget || s.nextEntity != before { t.Fatal(why) }`. Exercise a 2 × 3 asset in four orientations, reach just over 2 m, missing support, plant/body overlap, water, station 65 and entity 4,097.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6Placement$' ./internal/world`. Expect the absent handler or wrong refusal.
- [x] Compute the whole rotated box and validate inclusive bounds. Check reach to cell centres with `dist2` then `seesCell` across the box before any support or occupancy query. Require air and a solid below every base cell. Use the minimum rotated base corner, original footprint, centred transform, quarter-turn yaw, complete state and progress 1. Restore validates geometry and definitions independently of current actor sight.
- [x] At 3 s commit ID allocation, `Insert` and debit as one staged mutation, then emit `entity_created` and inventory changes before completion. Register event types. Preserve terrain revision. Check routing around the footprint, invalidated active moves, protected supports and subsequent build/plant collisions. Reject later removal of an occupied processing station.
- [x] Repeat the check. Require `rtk proxy go test ./internal/world -run 'Test(W6Placement|W5Dig|.*Navigation|.*Build)'` green. Inspect snapshot and clone geometry.
- [x] Commit `Place supported workshop objects behind a complete sight check`.

### Task 6 · Schedule one unattended batch per station ★

**Files** — Create `workshop.go` and `workshop_test.go`. Modify `state.go`, `step.go`, `copies.go`, `actions.go`, `kernel_test.go`, `internal/runtime/{runtime.go,systems_test.go,vegetation_restart_test.go}`, `cmd/runtime/main_test.go`. Create `docs/adr/0020-workshop.md` and index it in `docs/adr/README.md`.

**Interfaces** — Produce `WorkshopSystem{}` implementing `System` and `Scheduled`, `(*State).startJob(station *c.Entity, recipe c.Recipe, cmd c.ActionCommand, out *StepOutput)` and `(*State).restoreJobs() error`. Consume T1 jobs and T5 placed identities.

- [x] In `TestW6JobClock` load at tick 40 and assert `if job.DueTick != 640 || job.State != "running" { t.Fatal(job) }` for a 60 s firing. Expect one ready event at 640, none at 639 or 641, exact ID order for ties, and `if readyCount != 1 { t.Fatal(readyCount) }` after either boundary restore. Test 1,200 and 432,000 process ticks too.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6JobClock$' ./internal/world`. Expect the missing system.
- [x] Store one job only on the entity. Maintain a derived sorted due list by tick then ID, isolated on clone, rebuilt and cross-checked against job, recipe, station, load ID, tick and state on restore. Bound all tick additions. Reject duplicate jobs and impossible ready states. Never require a pruned load record. Leave ready output implicit in the pinned recipe.
- [x] Register workshop 1 in `ProductionSystems` after resources and before actions. Order its entity conflicts after vegetation and resources and add workshop to the actions predecessors. Declare `station_job_changed` in both producers. Emit readiness once, correlated to the load, without changing its terminal status. No idle enumeration or progress traffic. Document schedule, save and event ordering in ADR 0020.
- [x] Repeat the check. Run `rtk proxy go test ./internal/runtime -run 'Test(W4Schedule|W5ResourceOrder|RuntimeRegistersActionsOnce)'` and `rtk proxy go test ./cmd/runtime ./cmd/worldlab`. Confirm normal and resumed systems match.
- [x] Commit `Advance single-batch stations in simulation tick order`.

### Task 7 · Make craft admission and collection share the same rules ★

**Files** — Create `craft_offer.go`, `work_light.go`, `station_craft_test.go` and `work_light_test.go`. Modify `craft.go`, `actions.go`, `craft_test.go` and `step.go`.

**Interfaces** — Add `(*State).craftOffer(actor *c.Entity, p c.CraftParams, visible []c.ObservedEntity, own c.CommandID) (c.Recipe, c.ActionReasonCode)` and `(*State).workLight(actor *c.Entity) int64`. Use T3–T6. Return one eligibility result for both the action and its observation.

- [x] In `TestW6StationCraft` reserve a bench with one actor, contest it and interrupt the first. Collect load A, start identical B, submit pickup A. Assert `if station.Job.LoadCommandID != idB || itemCount(actor.Inventory, product) != before { t.Fatal(station.Job) }`. Try early pickup, full pack, simultaneous collection and duplicate submission. In `TestW6WorkLight` assert `if day != 200 || night != 0 || lit != 300 { t.Fatal(day, night, lit) }` for a sheltered 400-per-mille day, darkness and a torch.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6(StationCraft|WorkLight)$' ./internal/world`. Expect station rejection and no light measurement.
- [x] Use the capped visible entities, 2 m box reach, declared placed type, exact station asset, ingredients, fuel, retained tool and light. Hand recipes forbid a station. Derive exclusive station reservations from active cursors, skipping only the same command on recheck. Reject duplicates on restore. Return uniform `unknown_target` and zero disclosed duration for invisible, missing or ineligible recipes. Test a decorative model sharing a station mesh.
- [x] Use regional open-sky daylight or half daylight through an oriented window within 3 m from its inside, with a clear segment and open exterior column. Take the maximum with unobstructed torch 300 / 3 m and candle 150 / 1.5 m. Clip to 0–1,000. Test 99/100, opaque stems, solid walls, rotation and unchanged plant light. Include the same work measurement after a checkpoint restore.
- [x] At hands-on completion swap all stacks atomically. On a 2 s load debit inputs including fuel, start T6's job and finish the actor immediately. For a 1 s collection recheck the exact ready load, station and recipe without checking spent inputs. Credit all outputs and clear the job together. Emit correlated inventory and station events before the terminal status. A blocked pickup preserves readiness.
- [x] Repeat the check. Run `rtk proxy go test ./internal/world -run 'Test(.*Craft|W6.*|Timed.*)'`. Check replayed event order and that a second actor can work at another station while the kiln runs.
- [x] Commit `Guard hands-on work, kiln loading and exact batch pickup`.

### Task 8 · Draw a litre without spending a pending claim ★

**Files** — Create `water_action.go` and `water_action_test.go`. Edit `water_observe.go`, `gather.go`, `craft.go`, `waterbudget.go`, `liquidstate.go`, `waterbounds.go`, `ckpt_fields.go`, `fieldstate.go`, `state.go`, `step.go`, `labmeasure.go`, `actions.go`, `kernel_test.go`, `water_observe_test.go` and `cmd/worldlab/{report,vegetation_verify_balance,vegetation_verify_test}.go`.

**Interfaces** — Add `(*State).checkDraw(actor *c.Entity, source c.WaterSource, kind c.ActionKind) (bodySlot, c.ActionReasonCode)` and `(*State).drawLitre(slot bodySlot, cmd c.ActionCommand, out *StepOutput)`. Use T1 `source` and T3 transfer. Add `liquidLedger.DrawOut` in litres and `fieldLedger.{OpeningCarriedML,ConsumedML,IrrigatedML}`.

- [x] Write `TestW6Draw` for two actors competing for the last litre with and without 1 mL already promised. Assert `if granted != 0 || before != after { t.Fatal(granted) }` on refusal and `if drawnML != 1000 || carriedML != 1000 || b.ResidualML != 0 || b.ResidualUL != 0 { t.Fatal(b) }` after success. Include empty pools, hidden columns, false IDs, full pack, lost reach, dry markers, layer crossings and a closed fall.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6Draw$' ./internal/world`. Expect an unsupported source or a failed balance.
- [x] Check sight for each top water cell before counting or ranking. Match the visible body and cell, actual waterline and reach. Exclude fixed levels and pending credits. Sum existing absorption and evaporation per current source slot in local `fieldReservations`, never mutate via `beginSoilPass` in admission. Require `reserveLiquidML` to grant 1,000. Recheck full inventory and arithmetic first. A gather is 2 s at 2.5 m and allows only one water unit.
- [x] At completion take the pre-edit body copy. Debit exactly one litre with `setBody`, `relevel`, indexed body/fall refresh, `redirtyClosed` and `setWater` as in `editCell`. Preserve earlier claims. Publish `bodyChange` and a typed transfer even for unchanged rounded level. Let normal drainage run next. Do not write a fake cell. Restore immediately before withdrawal and after reaching zero.
- [x] Include opening carried stock once, current held litres in stored mL and consumed mL on the sink side. Subtract drawn mL in finite-body net only. Meter recipe water when the hand swap or load commits, never at readiness or pickup. Prevent other grants or deletion of held water. Recount inventory independently at audit/restore. Bound DrawOut by `maxLedgerLiters` and mL totals by `fieldLimit`. Wire `fieldWork` codec, hash, `WaterBudget`, `CheckFieldBalances`, `LabTickReading`, `wireBudgets` and independent CSV equations. Reject ledger tampering and non-water draws.
- [x] Repeat the check. Run `rtk proxy go test ./internal/world ./cmd/worldlab ./internal/runtime`. Refresh the real quarry observation if the sight correction changes it, following T11's fixture command.
- [x] Commit `Account for finite water from surface to pack to consumption`.

### Task 9 · Sow a paid seed and irrigate a bed ★

**Files** — Create `garden.go` and `garden_test.go`. Modify `actions.go`, `kernel_test.go`, `actions_test.go`, `plantstate.go`, `plantbudget.go`, `plantmeasure.go`, `seeds.go`, `seedtrace.go`, `fieldterrain.go`, `runoff.go` and `cmd/worldlab/vegetation_verify_{balance,receipts,test}.go`.

**Interfaces** — Add `(*State).sow(seed c.Slug, support c.BlockPos) (c.LabTraceSelection, error)` and `(*State).irrigate(bed Cell, ml int64) error`. Consume T8 and expose a sow receipt through `VisitSeedTransfers` only in the Lab. Reuse existing seed cohort order and plant accounts.

- [x] In `TestW6Garden` assert `if !s.HasSeed(selection) || p.AddedMass != m0+2 || p.AddedNutrients != n0+1 { t.Fatal(selection) }` on one flax sow. Reject a second age-zero lot after natural arrival, the 65th seed, 17th cohort and patch seed 1,025. Test near-full soil, a pending withdrawal, a carrot target, bare support and a failed late sight check. Assert `if absorbedML + runoffML != 1000 || b.ResidualUL != 0 { t.Fatal(b) }`.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6Garden$' ./internal/world`. Expect missing plant and water handlers.
- [x] Register both 2 s actions at 1.5 m. Plant targets the base air cell, water targets the supporting solid directly or resolves an eligible visible plant to its support. Check beds, clearance, oversowing, imported stock capacity and species eligibility at all phases. Require tilled soil for deliberate flax and wheat sowing only. Keep the uniform unavailable refusal for private bank limits.
- [x] Atomically spend one seed, journal its catalog mass and nutrients as additions, increase `seedPool` and insert the ordered age-zero cohort with its release tick and ordinal. Keep transitions separate from natural parent releases. Preserve clone isolation and checkpoint ordering. Extend population reports and independent verifier input sides by added mass/nutrients. Test germination and expiry without editing any stage or changing a weather threshold.
- [x] Spend one litre only if the zone has space after pending absorption and µL credits. Admit the fitting portion and deposit surplus in local runoff, updating dirty and active indexes and T8 counters. Check the exact capacity needed for mud plus the 950-per-mille negative case. No terrain event for a private seed or field transfer.
- [x] Repeat the check. Run `rtk proxy go test ./internal/world ./cmd/worldlab -run 'Test(W6Garden|Seed.*|.*PlantBudget.*|.*Vegetation.*|.*Soil.*)'`. Check independent budget rejection on a one-unit discrepancy.
- [x] Commit `Sow into real cohorts and irrigate with measured water`.

### Task 10 · Complete the remaining six world actions ★

**Files** — Create `personal_actions.go` and `personal_actions_test.go`. Modify `actions.go`, `harvest.go`, `plantdiff.go`, `step.go`, `observe.go`, `actions_test.go`, `reasons_test.go`, `kernel_test.go` and `plantdiff_test.go` and `worlds/island/entities.json`.

**Interfaces** — Register admit and complete functions with the signatures of `actionHandler`. Add `(*State).checkPersonal(actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode)` and `(*State).checkSleepCursor(a activeAction) error`. Use T4 timing and T8 draws.

- [x] In `TestW6Personal` assert `if actor.Creature.Needs != opening || actor.Creature.Asleep { t.Fatal(actor.Creature) }` after each terminal outcome. Test sleep restore while running, explicit and unrelated interruption, paid berry loss, an ineligible entity, drink against the T8 one-mL claim, carried juice away from shore and both duration boundaries. Verify one terminal event.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6Personal$' ./internal/world`. Expect the six kinds to be refused.
- [x] Inspect at 2 m for 1 s using the visible entity projection and an `inspected` payload. Eat or drink for 2 s at 1.5 m. Debit one carried portion, the named plant's single paid edible product through `gatherPlant`, or a visible finite litre. Bind the named pond to `wb_pond` via `worlds/island/entities.json` and its generated fixture if present. Resolve the nearest visible reachable surface on admission and pin its body and cell. Reject a decorative marker alone. Gate the drink kind on an actionable source or held serving immediately on registration. Account raw water on consumption and avoid a second debit for juice. Permit one plant upsert for eat only if public bands change, preserving batch order and exact named entity state.
- [x] Implement rest 1–3,600 s, sleep 60–43,200 s (default 3,600) and wait 0.1–600 s. Validate eligible object targets at 2 m or act in place. Let only running sleep own the asleep flag. Exempt its own step and a valid explicit supersession from the generic asleep refusal. Validate the replacement before waking, clear on every terminal path and cross-check flags on restore. Continue other systems throughout.
- [x] Replace obsolete unimplemented-kind pins with a genuinely undefined manifest action. Declare all new event types, preserve action status order, needs, dedupe and exactly-once side effects. Assert no plant revision for a within-band transfer.
- [x] Repeat the check. Require `rtk proxy go test ./internal/world ./internal/runtime ./cmd/runtime` green. Keep the staged observation current with T11's method as new handlers become visible.
- [x] Commit `Implement inspection, meals, sleep, rest and waiting without changing needs`.

### Task 11 · Expose only local choices ★

**Files** — Create `workshop_observe.go` and `workshop_observe_test.go`. Edit `observe.go`, `observe_test.go`, `water_observe_test.go`, `internal/runtime/observe_test.go`, `contracts/v1/fixtures/valid/Observation/{dig-and-build,workshop}.json` and generated fixtures. Update `docs/wiki/.vitepress/reference.mjs`.

**Interfaces** — Produce `(*State).workshopView(actor *c.Entity, visible []c.ObservedEntity) c.WorkshopView` from T7. Build `availableActions` after local water, scenery and inventory are known. Reuse `Observe(*State, c.EntityID) (c.Observation, error)`.

- [x] In `TestW6Observation` hide the only station, place it 33rd in the ranked set, remove one input and guess an unknown ID. Assert `if !reflect.DeepEqual(refusalHidden, refusalUnknown) { t.Fatal("disclosed recipe") }` after normalizing request IDs. Require `if len(offers) != 0 || len(pickups) != 1 { t.Fatal(view) }` when the sole loaded job is ready and inputs spent. Mutate the returned arrays and re-observe.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6Observation$' ./internal/world`. Expect missing offers or distinguishable refusals.
- [x] Keep 18 m, 8 water, 32 visible entities, 16 scenery, 64 nearby and 32 nearest blocks on the island. Never populate the 32 known or 16 recent slots. Group up to 128 eligible offers by recipe ID, each with ≤32 suitable station IDs sorted by squared distance then ID before rounding. Omit hidden jobs and ingredients. Include the exact visible pickup key, selected tools, object choices and up to 64 held block kinds. Keep work bounded to the visible set and catalog.
- [x] List implemented manifest kinds in enum order. Keep the established multi-step dig/build and scenery capabilities, with target lists limited to usable visible targets. Require a usable source or held serving for drink. Set a declared source reach of 1.5 m and never infer eligibility from a rounded distance. Keep the named pond visible as a destination in the dry quarry case. Prove a positive nearby drink and verify the wiki derives handler coverage independently of local availability.
- [x] Refresh from real Go state with `rtk proxy env SYMBIOS_WRITE_FIXTURES=1 go test -count=1 -run '^Test(DigAndBuildObservationFixture|StagedEditEventFixtures|BreachTheLakeStream)$' ./internal/runtime/`. Compare before/after, regenerate and rerun with writes disabled. Preserve the single shared quarry fixture, no drink, real exposed stone and unchanged mocked provider tests.
- [x] Repeat the check. Run `rtk proxy go test ./internal/runtime -run TestDigAndBuildObservationFixture` and `rtk proxy pnpm --filter @symbios/mind test` with no OpenAI key. Confirm the fixture fits the existing token ceiling.
- [x] Commit `Project usable station, tool and water choices without recipe leaks`.

### Task 12 · Install the five stations and all island recipes

**Files** — Edit `worlds/island/manifest.json` and `contracts/v1/fixtures/valid/WorldManifest/island.json` together. Create `workshop_island_test.go` under `internal/world/`. Modify `tests/contracts/{invariants,w5}_test.go`, `packages/contracts/test/geology.test.ts`, `assets/source/blocks/looks.ts` and `apps/web/src/scene/pipeline/{island-authoring.ts,build-assets.test.ts,island-blocks.test.ts}`. Add the asset sources named below and commit regenerated `assets/runtime`, contract vectors and fixtures.

**Interfaces** — Consume T1–T11. In `internal/world/workshop_island_test.go` create `auditIslandUses(t *testing.T, m c.WorldManifest, opening c.BlockWorld)`. Reuse `AssetSource` and `Vol`. Produce a complete island bundle for runtime and Lab.

- [x] In `TestW6IslandCatalog` check `if stations != 5 || tools != 4 || len(deadEnds) != 0 { t.Fatal(stations, tools, deadEnds) }`. Match a table of exact quantities, station, tool, fuel and result for each numbered recipe and both binding alternatives. Reject a hand brick, missing fuel and a kiln requiring fired bricks. Include the six-twig stool and ore sorting as positive controls.
- [x] Run `rtk proxy go test ./internal/world -count=1 -run '^TestW6IslandCatalog$'`. Expect missing stations and a direct brick recipe.
- [x] Author `assets/source/props/{station.workbench,station.kiln,station.loom,station.mill,station.still,furniture.stool,furniture.window,material.torch,material.candle,furniture.hanging,furniture.print}.asset.ts` and `assets/source/items/item.tool.{knife,axe,spade,pick}.asset.ts`. Use bottom-centred pivots facing +Z, original wood, clay and metal detailing, calibrated solid footprints and named idle/working/ready parts. Test bounds and placement from legal cells at all rotations. Validate declared objects and held assets in the pipeline.
- [x] Append `brick_wall, stone_wall, thatch_roof, wattle_wall, dyed_plank, yellow_tile` with unique looks, self-only dig yields and zero root capacity. Keep existing indices including ore 15. Hand dig costs are 5,000, 6,000, 1,500, 2,000, 2,000 and 3,000 ms respectively. Give wattle/brick/stone hardness 2/5/6. Give dyed cloth the hanging placement. Check stronger walls, direct roof interception over an air gap, runoff and light comparisons.
- [x] Install every [bootstrap cost](../specs/2026-12-15-world-6-crafting-design.md#the-first-tools-and-stations), every row 1–14 and the paper/print, candle, sapling, nut and tile uses. Keep existing legal hand durations. Set new hands-on recipes to 2 s except 5 s for station assembly and 4 s for bench tools. Use the seed-to-species mapping from gatherable yields and keep sap tapping on the installed oak behind the knife rule. Weaving cloth and making the window require light 100. Bind knife to sap and bench. Set fuel points 1/2/4/4 for twig/plank/charcoal/coal, kiln capacity 2, two points per heat unit. For each low-heat product author two exact recipes (2 twigs or 1 plank, 60 s), including restricted-air charcoal with an additional log. For glass and smelting use charcoal or coal (120 s). Still takes 43,200 s. Bind pond, all target enums, 2 m station reach, edibility, one bag bonus, juice and drink limits. Keep Field Lab's distinct resources.
- [x] Seed reachability from actual inventory, ground, paid plants, props and liquid access. Traverse craftable items with station and tool dependencies. Check every output reaches an actionable use or an explicit decorative reason. Exclude dispersal-only entries. Mutate the source set to prove a missing bootstrap item is detected. Keep quantity and timing proof in T17.
- [x] Run `rtk proxy node tests/contracts/testdata/make-block-vectors.mjs`, `rtk proxy make gen` and `rtk proxy pnpm --filter @symbios/web assets`. Refresh T11 recordings from the rebuilt export, regenerate and verify byte equality of the manifest fixture. Keep original pre-W6 evidence untouched.
- [x] Repeat the check. Require `rtk proxy pnpm --filter @symbios/web assets:check`, `rtk proxy go test -count=1 -run '^TestIslandExportAgrees$' ./internal/blocks`, `rtk proxy go test ./internal/world ./tests/contracts ./cmd/worldlab` and contract checks green. Preserve the 2 MiB gzip and 150 ms decode limits.
- [x] Commit `Install workshop models, construction materials and reachable island recipes`.

### Task 13 · Keep the observer consistent across edits and reconnects ★

**Files** — Under `apps/web/src/scene/` modify `render/{entities,island-scene,creature,action-contact,rain}.ts`, `dev/hud.ts`, `stream/{world-store.ts,stream.test.ts,backfill.test.ts}`, `blocks/{events,plant-batch}.ts` and `blocks/{events,plant-batch,mesher,sync}.test.ts`. Create `render/entities.test.ts`. Modify `internal/runtime/{stream.go,stream_test.go}`.

**Interfaces** — Consume T1 entities, T4 held tools and T6–T10 events. In `render/entities.ts` produce `stationVariant(entity: Entity): "idle" | "working" | "ready"`, applied in `EntityRegistry`. Preserve `diff(prev, next *projection) contracts.EntityDelta`.

- [x] Add `TestW6StationStream` and TS cases for a delayed model load after readiness, rotated selection, collection, gap, resync and epoch reset. Assert `expect(stationVariant(placed)).toBe("ready")` and `expect(reconnected).toEqual(fresh)` on the same tick. Test a same-tick vegetation batch followed by eat and a volume-only gather with unchanged level.
- [x] Run `rtk proxy pnpm --filter @symbios/web test -- entities plant-batch events`. Expect the missing variant or rejected plant action.
- [x] Include the variant in the renderer's cache key. Update picks, job label, work light and attached tool from authoritative state, including when models finish loading out of order. Separate carried drinks from water reach animation using a sourced activity target. Show verified regional rain in the matching quadrant or capture it via a matching real Lab probe. Never advance job state locally.
- [x] Apply one paid eat upsert after complete vegetation parts. Reject mixed plant/terrain edits. Distinguish surface equality from full water body equality. Test changed falls, body-only updates, coloured blocks at both mesh detail levels, replay and fresh download fingerprints. Preserve delta upserts for all changed non-pose fields. If any delta list exceeds 1,024, send a bounded fresh snapshot and keep the event cursor continuous. Test 64 simultaneous ready jobs and a synthetic over-limit delta.
- [x] Repeat the check. Run `rtk proxy go test ./internal/runtime -run 'Test(W6StationStream|Stream.*)'` and `rtk proxy pnpm --filter @symbios/web test`, then `rtk proxy pnpm --filter @symbios/web typecheck`, `rtk proxy pnpm --filter @symbios/web fixtures:check` and `rtk proxy pnpm --filter @symbios/web build`.
- [x] Commit `Render authoritative workshop variants and replay plant and water edits`.

### Task 14 · Prove the fast tool → station → stool path

**Files** — Create `scripts/examples/workshop.json` and `cmd/worldlab/workshop_smoke_test.go`. Modify `cmd/runtime/script_island_test.go`, `scripts/smoke.sh` and `tools/smokecheck/main.go`.

**Interfaces** — Consume `loadCommands(path string) ([]contracts.ActionCommand, error)`, `runtime.NewCommandScript` and `runtime.RunLabWithInputs`. Add `TestWorkshopScript` in cmd/runtime and `TestWorkshopSmoke` in cmd/worldlab.

- [x] Assert `if placedID != "ent_000002" || knives != 1 || stools != 1 { t.Fatal(placedID, knives, stools) }` before placing the stool. Test a missing knife, wrong station and no bench separately. Reject a script which only makes the six-twig stool.
- [x] Run `rtk proxy go test -count=1 -run '^TestWorkshop(Script|Smoke)$' ./cmd/runtime ./cmd/worldlab`. Expect the missing workshop example.
- [x] Scout in a fresh world via observations. Gather one stone and three twigs, clear two driftwoods, make the knife, cut both logs into eight planks, require the knife to make the bench, place it, then use its exact ID with four planks and two twigs. Verify the creation event, retained knife, stool debit on placement and a successful rest. Confirm the first free ID in the actual export before pinning it. Use only generated commands, unique IDs and positions witnessed in the survey.
- [x] Replay the same actions in Lab as ordered `LabCommand` entries and through `CommandScript.Pump` with real restamping. Stop on the first failure. Add a separate temporary file-store runtime and configurable `SMOKE_WORKSHOP_PORT` (default 18083) to smoke. Verify correlated statuses and inventory and shut it down through existing cleanup. Preserve earlier cases and unset live credentials.
- [x] Repeat the check. Run `rtk proxy env -u OPENAI_API_KEY -u SYMBIOS_DATABASE_URL make smoke`. Require the new proof and all existing smoke cases green.
- [x] Commit `Exercise a real workshop from spawn in smoke and World Lab`.

### Task 15 · Recover across every ownership change ★

**Files** — Create `cmd/runtime/workshop_restart_test.go` and `internal/runtime/workshop_replay_test.go`. Extend `internal/world/{checkpoint,ckpt_envelope}_test.go` and `internal/runtime/{restore,worldlog_parity}_test.go`. Fix observed recovery defects in `internal/runtime/{restore,runtime}.go` or `internal/world/{step,actions,workshop}.go`.

**Interfaces** — Use the file/PostgreSQL opener pattern of `cmd/runtime/restart_test.go`, T6 schedule, `runtime.Restore` and the production command book. Preserve store interfaces. Before the first check select a new disposable local PostgreSQL ≥16 database via `SYMBIOS_TEST_DATABASE_URL` and export `SYMBIOS_TEST_DATABASE_REQUIRED=1`. Keep operator stores disconnected.

- [x] Add `TestW6WorkshopRestart` and `TestW6WorkshopReplay`. Assert `if restoredHash != committedHash || !retry.Replayed || credits != 1 { t.Fatal(restoredHash, retry, credits) }`. As a negative control inject a stale collection ID and a mismatched due tick. Verify that omitting the workshop system or corrupting the job prevents recovery.
- [x] Run `rtk proxy env SYMBIOS_TEST_DATABASE_REQUIRED=1 go test -count=1 -v -run '^TestW6Workshop(Restart|Replay)$' ./cmd/runtime ./internal/runtime`. Expect the negative controls to detect corruption, with any working positive cases recorded as green.
- [x] Exercise file and Postgres recovery while loading, at due−1, ready, blocked pickup, successful pickup, pending seed, irrigation and sleep. Force a durable checkpoint on a quiet boundary when needed. Also replay a log tail. Compare the state before `Start` and normalize only the documented restart marker and resulting sequence offsets after start.
- [x] Shorten command retention in the controlled test, prune, retry through the durable runtime and prove no second charge or credit. Reject format 15, wrong protocol/bundle/schedule, invalid cursor or capacity, duplicate station reservations, impossible flags, job corruption with a valid CRC and a false ready transition. Inject a failed append and compare the original live state, events, job index and water totals.
- [x] Repeat the check. Run `rtk proxy make db-test` with the required URL. Inspect both file and postgres subtests. A missing URL or a skip cannot satisfy this gate.
- [x] Commit `Prove durable batch collection, planting and sleep recovery`.

### Task 16 · Audit commands, crop lineage and replay windows ★

**Files** — Create `cmd/worldlab/{workshop,workshop_audit,workshop_replay,workshop_test}.go`. Modify `cmd/worldlab/{main,main_test}.go`. Reuse `internal/runtime/lab.go` and `cmd/worldlab/{crops,prospect,vegetation}.go`.

**Interfaces** — Add `runWorkshop(args []string, log io.Writer) error`, `(*workshopAudit).visit(s *world.State, events []c.WorldEvent) error` and `(*workshopAudit).finish() error`. Read generated `LabCommand` JSONL and capture generated `WorldEvent` records. Use CSV for private measurements and SHA-256 digests. No handwritten transport.

- [x] Write `TestW6WorkshopAudit` and `TestW6Window`. Assert `if audit.finish() == nil { t.Fatal("accepted wild grain") }` on a substituted owner. Test deleted debit, repeated credit, reused glue, wrong load ID, busy-time overlap missing, sorted but changed future command, mismatched closing hash and a truncated log. Require `if resumedDigest != suffixDigest { t.Fatal(resumedDigest) }` on the valid T14 prefix.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6(WorkshopAudit|Window)$' ./cmd/worldlab`. Expect missing audit or undetected substitution.
- [x] Add `worldlab workshop -seed 20261207 -commands FILE -out DIR` and `worldlab verify-workshop -out DIR`. Reject an existing destination, invalid contract, duplicate ID, zero or unordered tick, >4,096 entries or wrong seed. Use `loadLayout("island")`, `vegetationNow`, `runtime.RunLabWithInputs` and the production schedule. Bind the complete lists, seed, bundle, measurement sites and absolute end tick via input identity and `RunDigest`. Keep snapshots and raw logs under ignored `.data`.
- [x] Record observations at submit−1, expected and actual inventory by item, actor and object changes, loading and collection correlations, autonomous ready ticks, actions finished strictly inside a processing interval, transfer receipts and block events. Reconcile actual recipes and final stacks independently. Use `MeasureTransfers: true` and `VisitSeedTransfers` each tick, tracking (support, species, cohort tick, ordinal), remap offsets, germination owner, irrigation and mature clear. Never use tick-zero `Trace` for a sowing. Count individual sap from plant receipts even when the displayed twig count stays constant. Check `LabDebits` and field/plant residuals.
- [x] Use predeclared `LabInputs.Checkpoints` at the T17 boundaries. Record auditor state at the same boundaries after visiting that tick. Restore each checkpoint with the same complete input lists. Skip the empty initial callback, compare events in (start, end] with `digestEvent` and check ending hash, cursor, stock and crop provenance. Bind any cached audit state to the same checkpoint and inputs. Verify-workshop must independently replay from spawn, reject mismatches and return nonzero on any missing proof. Add `-window N` for one indexed interval only, printing a partial result with no release verdict.
- [x] Repeat the check. Require `rtk proxy go test ./cmd/worldlab ./internal/runtime` green. Check the valid short prefix passes its window and fails full acceptance.
- [x] Commit `Verify workshop transfers, planted owners and checkpoint windows`.

### Task 17 · Freeze the continuous island proof

**Files** — Create `cmd/worldlab/{workshop_route,workshop_route_test}.go`, `docs/superpowers/evidence/2026-12-15-w6/{commands.jsonl,chains.csv,trip.md}`. Extend `cmd/worldlab/workshop.go`. Only if justified by a failed survey, edit `assets/source/terrain/island.terrain.ts` and corresponding island data and exports in a separate measured commit.

**Interfaces** — Produce `surveyWorkshop(data runtime.WorldData, seed uint64, out io.Writer) error` using `actorCommandAt` and T16. Add `worldlab workshop -survey -seed 20261207 -out DIR` to emit validated commands and measurement boundaries. In frozen mode take the commands from disk and derive the same boundaries from the command schedule and recorded ticks.

- [x] Add `TestW6RouteCoverage` with `if len(verdicts) != 14 || passed != 14 { t.Fatal(verdicts) }` over the evidence index. Remove one chain and substitute a wild harvest in negative cases. Require `if lastWildTick >= 864000 || peakSlotsBeforeBag > 16 { t.Fatal(lastWildTick, peakSlotsBeforeBag) }`. Keep the full multi-day run outside routine unit tests.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6RouteCoverage$' ./cmd/worldlab`. Expect the missing route and evidence.
- [x] Survey a fresh island through perceived actions. Gather mushroom and herb, make dye early to free a slot, gather both crop seeds and gather wild fibre for one rope. Avoid wild grain. Survey the two 2 × 2 garden sites around (258,17,272) and (260,17,272), sow and water both species, and grow enough flax for two cloth, a torch and a hanging. Log inventory after each action. Build and place components as materials arrive. Use no injected items, clocks, rain or hidden-state targeting.
- [x] Use T14's bootstrap. Spend distinct rope portions for mill, bag and roof and show both sources. Reserve two mortars, six clay and six litres for chains 2–4 alone, four brick firings, two glass/metal charcoal uses at minimum and a coal alternative. Stay within the measured twig budget by substituting plank fuel. Make juice and load the still, work during firing and fermentation, collect by witnessed IDs. Harvest the actual recruits. Revisit the oak for two paid sap, then torch and glue. Irrigate an eligible bed to full and dig for mud. Place and use all required results. Consult the [survey](../evidence/2026-12-15-w6/island.md) for timing, never assume success on day 14.
- [x] Scout adaptively in a separate pass. `RunLabWithInputs` freezes commands at entry. Discover each next leg with prefix replays or an isolated in-process runtime scout, then validate the complete list cold. After `actorCommandAt`, set `ObservedTick = SubmitTick - 1` on the new entry. Freeze unique IDs and ordered submission ticks, recording the final observation one tick before each command. Finish with a 1,000 ms wait and end at its submission tick + 10. For a window plan, derive absolute boundaries from a preliminary frozen pass and save them with the report. Rerun with that boundary list fixed before the first tick. Capture loading, due−1, ready, sowing, irrigation, sleeping and harvest boundaries. Use a separate adverse run for blocked pickup. Test the first and last windows, change a later command to invalidate an earlier checkpoint, then verify the saved inputs unmodified. Run the commands below. Commit small evidence, including per-chain input and result IDs, ticks, event ranges, water and inventory reconciliation, versions, bundle and log digests, peak slots, closing hash and cursor. On the continuous route require both iron tools, both rope sources, placed hanging and coloured plank, the extra slot used, a window and night torch, one glued construction, sheltered bed, bread eaten and a collected drink consumed. Verify one distinct paid output for every use. Keep the second glue binding, second bag, five-serving comparison and adverse timing in short controls.
- [x] On failure record the first failed transfer and its observed context. Check capacity, timing and route before changing terrain. If a specific physical obstacle warrants a layout change, preserve the failed evidence, rerun affected crop, visibility, water and ecology comparisons and rebuild the export. Refreeze from spawn. Keep all fourteen verdicts open until independently verified.
- [x] Repeat the check. Require the T16 verifier to exit zero, 14 distinct passing chains on one opening, identical replay and suffix results and no budget residual. Confirm an edited copy fails verification.
- [x] Commit `Record all fourteen chains in one fresh island history`.

Run from the execution worktree. `mktemp` supplies a new parent for each study. The survey and frozen trial must produce separate child directories. Run the command blocks in the same shell and preserve `run_dir` through T20.

~~~sh
set -eu
rtk proxy mkdir -p .data
run_dir="$(rtk proxy mktemp -d "$PWD/.data/w6-XXXXXXXX")"
rtk proxy go build -o "$run_dir/worldlab" ./cmd/worldlab
rtk proxy env GOMAXPROCS=1 "$run_dir/worldlab" workshop -survey -seed 20261207 -out "$run_dir/scout"
rtk proxy env GOMAXPROCS=1 "$run_dir/worldlab" workshop -seed 20261207 -commands "$run_dir/scout/commands.jsonl" -out "$run_dir/trip"
rtk proxy env GOMAXPROCS=1 "$run_dir/worldlab" verify-workshop -out "$run_dir/trip" -window 1
rtk proxy env GOMAXPROCS=1 "$run_dir/worldlab" verify-workshop -out "$run_dir/trip"
~~~

### Task 18 · Verify real views and measure the cost

**Files** — Create `apps/web/src/scene/tools/check-workshop.ts`, `internal/world/workshop_cost_test.go`, `cmd/worldlab/workshop_view.go` and `docs/superpowers/evidence/2026-12-15-w6/{viewer,performance}.md`. Modify `cmd/worldlab/{view,view_test}.go`. Reuse `apps/web/src/scene/tools/check-live-blocks.ts`, `render/metrics.ts` and `scripts/replay-forest-day.sh`.

**Interfaces** — Add `workshopView(dir string) (fieldView, runtime.WorldData, error)` behind `worldlab view -case workshop -results DIR`. Consume the verified T17 recording privately. Add `BenchmarkW6Workshop(b *testing.B)` for idle, processing, due and pickup and `TestW6Idle` for no-change steps.

- [x] In `TestW6Idle` assert `if len(out.Events) != 0 || before != after { t.Fatal(out.Events) }` comparing station state across an idle step. In `TestW6WorkshopView` reject a wrong bundle or corrupt checkpoint and compare a ready entity from a recorded tick with a fresh snapshot. In the two-client check fail on `viewerFingerprint !== runtimeFingerprint` or a divergent job.
- [x] Run `rtk proxy go test -count=1 -run '^TestW6(Idle|WorkshopView)$' ./internal/world ./cmd/worldlab`. Expect the missing recorded case.
- [x] Route `-case workshop` before the generic `-results` vegetation branch in `view`. Reuse the private view transport and T16 windows for real day, night, rain, growing crops and working/ready stations. Use a short, separately labeled matched weather experiment if the main trip lacks rain. The tool also starts two browser contexts on an isolated live file runtime with T14 commands, restarts that runtime and verifies both clients converge. Check rotation, picks, tool contact, coloured outputs and shelter. Never serve private readings on the live observer. Save labelled frames, ticks and frame-time percentiles. For T19 retain a sequence from one kiln load through collection, a daylight view of bench work and a night view of the lit workshop in `$run_dir/views`. Record the load ID, ticks, camera and playback speed in `viewer.md`.
- [x] Run `rtk proxy pnpm --dir apps/web exec node src/scene/tools/check-workshop.ts --results "$run_dir/trip" --out "$run_dir/views"`. The tool owns loopback services, temporary store and cleanup. Create `apps/web/src/scene/tools/check-workshop.ts` as a Node CLI taking absolute `--results` and `--out` paths. Review actual screenshots alongside the numerical checks. Preserve captures and visual limitations for Jérôme.
- [x] Run `rtk proxy go test -run '^$' -bench '^BenchmarkW6Workshop$' -benchmem -count=5 ./internal/world`. Report allocations and time for each case, checkpoint bytes and event counts. In separate clean worktrees build World Lab at 83c534a and the candidate. Use the paired commands below. Compare two measurements per build in opposite order, including setup on both sides. Investigate repeatable idle slowdown before sign-off. Check a fresh matching one-day replay. Old recordings cannot verify W6.
- [x] Repeat the check. Require both clients to match after reconnect, all captures reviewed, no per-tick job progress events and a recorded measurement table. Report the [earlier 8.53 s window](../evidence/2026-12-15-w6/island.md#rechecking-the-baseline) only with its distinct timing boundary.
- [x] Commit `Measure workshop performance and verify the live and recorded views`.

Reuse `run_dir` from T17 with the trial preserved. `base_dir` is a temporary detached checkout of the comparison revision. The old binary must run against its own data.

~~~sh
base_dir="$run_dir/base"
rtk git worktree add --detach "$base_dir" 83c534a
(cd "$base_dir" && rtk proxy go build -o "$run_dir/base-lab" ./cmd/worldlab)
rtk proxy go build -o "$run_dir/candidate-lab" ./cmd/worldlab
candidate_dir="$PWD"
for pair in base-1 candidate-1 candidate-2 base-2; do
  root="$candidate_dir"
  case "$pair" in base-*) root="$base_dir" ;; esac
  (cd "$root" && rtk proxy env GOMAXPROCS=1 /usr/bin/time -p "$run_dir/${pair%-*}-lab" vegetation -case forest-island -seed 20261207 -ticks 432000 -sample-every 3000 -out "$run_dir/$pair") 2>"$run_dir/$pair.log" || exit 1
done
rtk proxy bash scripts/replay-forest-day.sh "$run_dir/candidate-1" 1
rtk git worktree remove "$base_dir"
~~~

### Task 19 · Clean up the code and illustrate the workshop guide

**Files** — Limit cleanup to W6 source and tests changed in T1–T18. Update `README.md`, `AGENTS.md`, `contracts/README.md`, `docs/architecture.md`, `docs/adr/0020-workshop.md` and `docs/superpowers/evidence/2026-12-15-w6/viewer.md`. Keep `CLAUDE.md` a symlink. Under `docs/wiki/` update `{architecture,how-it-works,roadmap,lab,actions,materials,recipes,plants,water}.md` and `.vitepress/reference.mjs`. Create `public/media/workshop.mp4`, `public/media/workshop.jpg` and `public/media/workshop-{day,night}.jpg`.

**Interfaces** — Use T14 smoke tests, T17's verified trip and T18's viewer captures. Deliver a tested cleanup and a guide that shows what the creature does while a batch runs. Reuse [Clip.vue](../../wiki/components/Clip.vue) and the [water guide](../../wiki/water.md) layout.

- [x] Inspect `rtk git diff --stat 83c534a...HEAD` and the changed source. List temporary probes, obsolete branches and duplicated rules in admission, completion and perception. Run `rtk proxy go test -count=1 -run '^TestWorkshop(Script|Smoke)$' ./cmd/runtime ./cmd/worldlab` before editing. Require both cases to pass. Check `rtk proxy test -s docs/wiki/public/media/workshop.mp4` and confirm the guide still lacks its clip.
- [x] Remove unused scaffolding and consolidate duplicate checks where semantics match. Preserve the independent verifier, visibility boundaries, deterministic order, regression cases and raw evidence. Repeat both smoke cases and the owning tasks' tests. For simulation changes rerun the T17 build and full verification commands against the frozen trip. Require identical hashes, cursor and 14 verdicts. Refresh affected T18 measurements and captures. Investigate any difference before proceeding. Commit code changes separately as `Clean up W6 workshop code without changing replay`, or record why none were needed.
- [x] Document the final schedule, protocol and checkpoint, fresh store, command semantics, reach, source limits and an example using the actual load ID for pickup. Include the quick script, full trial, window replay and viewer commands with their distinct purposes. Check examples against T14 and T17.
- [x] Explain the five stations, tool and light requirements, planted harvests and water costs. In the wiki generator derive recipe quantities, fuel, limits and separate actor and process times from the manifest. Keep the full reference distinct from local offers. Verify the tick diagram and prose show resources → workshop → actions. Leave `.generated/` to the build.
- [x] In `recipes.md` embed a short muted loop with a poster using `Clip`. Show the creature loading the kiln, working elsewhere, returning to the ready kiln and collecting that batch. In `lab.md` pair the day and night screenshots with a link to the walkthrough. Use real T18 frames, descriptive alt text and captions identifying ticks and any time compression. Record source revision, seed, load ID, frame ranges and encoding command in `viewer.md`. Keep raw footage in `.data`.
- [x] Repeat the file check and run `rtk proxy sh docs/wiki/run.sh build`. Require exit zero, all four nonempty assets in `docs/wiki/.vitepress/dist/media/` and no broken links. Run `rtk proxy sh docs/wiki/run.sh dev --host 127.0.0.1`. Check the guide on desktop and mobile. Test pause and resume, confirm reduced motion starts paused, and follow the recipe and Lab links. Record results and stop the server.
- [x] Commit `Update W6 documentation and illustrate the workshop with verified island footage`.

### Task 20 · Whole-branch review and release evidence

**Files** — Create `docs/reviews/2026-12-15-workshop.md`. Update the [world-first roadmap](2026-12-10-world-first.md), `docs/wiki/roadmap.md` and this ledger.

**Interfaces** — Consume the frozen T17 digests and independent verdicts, T18 visual and cost measurements, T19 cleanup and illustrated guide, T15 store results and earlier task reviews. Produce a linked, reproducible release decision.

- [x] Request a fresh review of the entire change from `83c534a` through the T19 candidate HEAD. Include hidden-information refusals, controlled material sources, ordered jobs, save corruption, cross-language parity, cleanup and the guide's claims against recorded ticks. Fix confirmed findings in focused commits with failing regression cases first. Recheck affected proofs from the earliest changed inputs and refresh dependent documentation and media. Record any unresolved issue and stop release if it invalidates a gate.
- [x] With a fresh disposable database, run the checks below on the reviewed revision. Require exit zero for all, an actual PostgreSQL run, no changes to `apps/mind` or the three decision schemas, no generated drift and no unexplained files. `make ci` covers `make test` and `make smoke`. Run all W6 concurrency regressions explicitly because `make race` only selects certain packages and names.
- [x] Reconcile each [design gate](../specs/2026-12-15-world-6-crafting-design.md#what-counts-as-passing) against artifacts and exact revisions. Document skipped or incomplete evidence honestly. A changed bundle, schedule or protocol voids earlier candidate recordings. Do not rerun multi-year ecology for routine CI. Use matched full runs for claims about ecological change or affected landscape comparisons.
- [x] Refresh the W6 and chain checkboxes and wiki roadmap only from the final evidence. Keep W4 and unrelated W7 work open. Rerun `rtk proxy sh docs/wiki/run.sh build` and require exit zero with no broken links.
- [x] Commit `Document W6 evidence and record the release decision`. Verify `rtk git diff --check 83c534a...HEAD`, `rtk git status -sb` and the final commit ID. Report local and remote status separately. Integration and publication require authorization for this phase.

~~~sh
set -eu
unset OPENAI_API_KEY SYMBIOS_DATABASE_URL
export SYMBIOS_TEST_DATABASE_REQUIRED=1
test -n "${SYMBIOS_TEST_DATABASE_URL:-}" || exit 1
rtk proxy make check-gen
rtk proxy pnpm --filter @symbios/web assets:check
rtk proxy pnpm --filter @symbios/web fixtures:check
rtk proxy pnpm --filter @symbios/web build
rtk proxy make ci
rtk proxy make db-test
rtk proxy make race
rtk proxy go test -race -count=1 -timeout 15m -run '^Test(W6|Workshop)' ./internal/world ./internal/runtime ./cmd/runtime ./cmd/worldlab
rtk git diff --exit-code 83c534a HEAD -- apps/mind contracts/v1/decision-request.schema.json contracts/v1/decision-proposal.schema.json contracts/v1/decision-draft.schema.json
~~~

## Ledger

- **15 December 2026 · Planning.** Baseline `83c534a`. [Ingredient and replay survey](../evidence/2026-12-15-w6/island.md) at `db9c8cd` and `f9366b0`. Jérôme chose hands-on bench, loom and mill work, with one unattended batch at each kiln or still. Approved [design](../specs/2026-12-15-world-6-crafting-design.md) at `9f83083` for planning only. No implementation verdict.
- **15 December 2026 · Plan review.** Jérôme reviewed `2cfe628` and requested code cleanup, documentation and an illustrated wiki update at the end of W6. T19 covers all three before final review in T20.
- **2026-12-15 · Task 1** · `b37db49` · `34b77dc` introduced [protocol 9](../../../contracts/v1/workshop.schema.json). `pnpm --filter @symbios/contracts test -- workshop` first failed on 8.0.0, then passed 530 tests after `make gen`. `go test ./tests/contracts/... ./tools/contractgen/...`, `pnpm -r run typecheck`, `make check-gen`, `go test ./... -run '^$'` and `pnpm --filter @symbios/mind test` (63 mocked tests) passed. `go test -count=1 ./internal/world ./cmd/worldlab` exposed copy aliases and W5 digest drift. Pulled the copy changes forward from T3. Reproduced the previous digest across all six arms by reversing only catalog and version in audit bytes. `go test -count=1 -run '^Test(CopyCommandOwnsEveryParamsVariant|CopyEntityOwnsEveryComponent|W5GroundComparison(Inputs)?)$' ./internal/world ./cmd/worldlab` failed then passed. Full rerun follows in T2. Controller checked spec and code, scope clear.
- **2026-12-15 · Task 2** · `0c70fd7` · `go test -count=1 -run '^TestW6Catalog$' ./internal/world` failed on absent graph and lookup APIs then passed. `go test ./internal/world ./tests/contracts ./cmd/worldlab`, `go test ./... -run '^$'`, `go vet ./internal/world` and `make check-gen` passed on `b406f3c`. Review exposed a 500 ms craft limit that stranded pickups. The focused catalog check failed then passed after enforcing both processing deadlines, and `go test -count=1 -run 'Test(.*Craft|W6.*|Timed.*)' ./internal/world` passed. See [catalog tests](../../../internal/world/workshop_rules_test.go). Independent review approved on recheck, synthetic palette cleanup tracked for T19.
- **2026-12-15 · Task 3** · `01ae62e` · `go test -count=1 -run '^TestW6(Packing|Envelope)$' ./internal/world` failed on capacity and checkpoint 15, then passed with [capacity derived from final contents](../../../internal/world/inventory.go) and format 16. `go test ./internal/world ./internal/runtime ./cmd/runtime` and `go test -count=1 -v -run '^TestWorldLogRefusesCheckpoint' ./internal/store` passed with mandatory disposable PostgreSQL 18.7. `go test -count=1 ./cmd/worldlab` passed. The existing insertion check covers opening and restore. T1 supplied the pointer copies. No migration. Independent spec and quality review approved.
- **2026-12-16 · Task 4** · `2a74d56` · `go test -count=1 -run '^TestW6ToolTiming$' ./internal/world` initially showed unrestricted sap and incorrect durations, then passed with [tool timing](../../../internal/world/tools.go). `go test ./internal/world ./internal/runtime ./cmd/runtime` passed on disposable PostgreSQL after the schedule pins changed. Ground audit reproduced T1 by reverting only actions 6 to 5. Review found a valid initial hand attachment could break restore. `go test -count=1 -run '^TestW6ToolAdmission$' ./internal/world` failed on accepted gather and running walk, then passed. Rejected and replayed commands keep the attachment. Independent review approved after correction.
- **2026-12-16 · Task 5** · `c670d43` · `go test -count=1 -run '^TestW6Placement$' ./internal/world` failed on `not_permitted` then passed. `go test ./internal/world -run 'Test(W6Placement|W5Dig|.*Navigation|.*Build)'` and `go test -race -count=1 -run '^TestW6Placement$' ./internal/world` passed. [Placement tests](../../../internal/world/place_test.go) cover concealed cells, retired founder IDs, later flooding and recovery. PostgreSQL skipped for this task. Independent review approved with two follow-ups for external inserts and station navigation.
- **2026-12-16 · Task 6** · `327617e` · `go test -count=1 -run '^TestW6JobClock$' ./internal/world` failed on the missing system, then passed with ordered due events, pruned load recovery and clone isolation. `go test -count=1 ./internal/world ./internal/runtime ./cmd/runtime ./cmd/worldlab` passed with disposable PostgreSQL 18.7. Removing only workshop 1 from the audit schedules reproduced the prior six-arm digest. [ADR 0020](../../adr/0020-workshop.md) records the new schedule. Independent spec and quality review approved.
- **2026-12-16 · Task 7** · `d990637` · `go test -count=1 -run '^TestW6(StationCraft|WorkLight)$' ./internal/world` failed on station admission then passed. Additional red cases exposed mismatched displayed targets and retained tools. `go test ./internal/world -run 'Test(.*Craft|W6.*|Timed.*)'` and `go test -count=1 ./internal/world` passed. [Exact collection and lighting](../../../internal/world/station_craft_test.go) required matching updates in `tools.go`, `workshop.go`, `kernel_test.go` and `work_test.go`. The installed reach changes in T12. Independent review approved.
- **2026-12-16 · Task 8** · `3a29ffd` · `go test -count=1 -run '^TestW6Draw$' ./internal/world` failed on the unsupported source, then passed. The [quarry fixture](../../../contracts/v1/fixtures/valid/Observation/dig-and-build.json) now sees 16 pond columns at 17.02 m. Reproduced three pre-change checkpoint hashes by excluding only four new zero counters in an audit. `make test` with disposable PostgreSQL and the focused draw race check passed. Direct drinking follows in T10. Independent review approved.
- **2026-12-16 · Task 9** · `23cb2b3` · `go test -count=1 -run '^TestW6Garden$' ./internal/world` failed on absent sowing and irrigation, then passed. `go test -count=1 -run '^TestW6GardenBudget$' ./cmd/worldlab` rejected valid nutrient additions, then passed after verifier updates. Two PostgreSQL-backed `make test` runs passed. [Garden tests](../../../internal/world/garden_test.go) include natural competition and germination at tick 507,000 on the draining test plot. No installed crop claim yet. Independent review approved, count-only tampering test queued for T16.
- **2026-12-16 · Task 10** · `30bc01f` · `go test -count=1 -run '^TestW6Personal$' ./internal/world` exercised the six missing actions and now passes. `make test` passed with disposable PostgreSQL at `dd7600d`, including 63 mocked Mind tests. [Personal action tests](../../../internal/world/personal_actions_test.go) include crossed water IDs, the T8 follow-up. Review found different errors for guessed carried servings. `go test -count=1 -run '^TestW6Personal$/^absent_servings$' ./internal/world` failed then passed with possession checked first. Full personal suite green again. Independent review approved after correction.
- **2026-12-16 · Task 11** · `3ad95b2` · `go test -count=1 -run '^TestW6Observation$' ./internal/world` failed on missing offers and unrestricted sap, then passed. `go test ./internal/runtime -run TestDigAndBuildObservationFixture` and `pnpm --filter @symbios/mind test` passed at 18,246/24,000 for the quarry. PostgreSQL skipped. `go test -count=1 -run '^TestW6(BuildCapacity|ObservationCatalogLimit)$' ./internal/world` failed then passed. `go test -run '^$' -bench '^BenchmarkW6WorkshopCatalog$' -benchtime=100x ./internal/world` on 128 recipes and 48 benches fell from 37,903 to 1,431 allocations for just the workshop projection. [Coverage](../../../internal/world/workshop_observe_test.go). Independent review approved both fixes.
- **2026-12-16 · Task 12** · `00c3351` · `go test ./internal/world -count=1 -run '^TestW6IslandCatalog$'` failed on hand brick, prices, bindings and station count, then passed on [58 recipes and 86 items](../../../worlds/island/manifest.json). `pnpm --filter @symbios/web assets:check`, `go test -count=1 -run '^TestIslandExportAgrees$' ./internal/blocks` and `make test` with PostgreSQL passed. All 44 placements (11 objects, four rotations) passed. Only the appended palette changed the block export, the opening fingerprint stays `c69d8b939535e816`. Structural access only, amounts and timing require T17. Controller checked catalog, source audit, station visuals and blocking regression.
- **2026-12-16 · Task 13** · `ae8a04f` · `pnpm --filter @symbios/web test -- entities plant-batch events` exposed stale variants, lighting and grip issues, then passed. `go test ./internal/runtime -run 'Test(W6StationStream|Stream.*)'` passed including 64 simultaneous completions and snapshot fallback. The review probe caught a newer tool attached to an older pose. `pnpm --filter @symbios/web exec vitest run src/scene/render/entities.test.ts src/scene/stream/stream.test.ts` failed then passed. Web `test` (596), `typecheck`, `fixtures:check` and `build` passed. Synthetic Chrome checks only, T18 owns recorded views. Independent review reproduced the corrected spade, empty hand and pick sequence.
- **2026-12-16 · Task 14** · `05155eb` · `go test -count=1 -run '^TestWorkshop(Script|Smoke)$' ./cmd/runtime ./cmd/worldlab` failed on the missing example, then passed with [17 ordinary commands](../../../scripts/examples/workshop.json). Runtime rest ended at tick 5,464, Lab at 5,481. Five refusal controls passed including the six-twig shortcut. `env -u OPENAI_API_KEY -u SYMBIOS_DATABASE_URL make smoke` passed with the retained knife and both creation events. Controller checked script, witnessed offers, correlations and isolated store.
- **2026-12-16 · Task 15** · `4f6c333` · `env SYMBIOS_TEST_DATABASE_REQUIRED=1 go test -count=1 -v -run '^TestW6Workshop(Restart|Replay)$' ./cmd/runtime ./internal/runtime` on file and disposable PostgreSQL 18.7 exposed orphan activity, then passed at `3941467` alongside `make db-test`. Review controls lost or revived paid batches with valid CRCs on both stores. Focused checks failed then passed after [history validation](../../../internal/world/workshop.go), including [pruned retries and the next batch](../../../internal/runtime/workshop_replay_test.go). Full DB suite repeats in T20. Once history expires, job invariants are the remaining check. Independent review approved on recheck.
- **2026-12-16 · Task 16** · `706faeb` · `go test -count=1 -run '^TestW6(WorkshopAudit|Window)$' ./cmd/worldlab` failed then passed, including future-input and truncated recording refusals. `go test ./cmd/worldlab ./internal/runtime` passed with required PostgreSQL at `5925dfa`. The T14 prefix resumed at 5,429. Five crop windows matched and incomplete trials failed acceptance. Gross seed count tampering now fails. Review found unrelated inputs could get credit and actual young trees could fail. `go test -count=1 -run '^TestWorkshop(Provenance|YoungTree|Mud)$' ./cmd/worldlab` and the audit checks passed after [new controls](../../../cmd/worldlab/workshop_provenance_test.go) for window, iron, actual harvest stock and water-funded mud. Independent review approved all three corrections.
- **2026-12-16 · Task 17** · `6c1f8d9` · `go test -count=1 -run '^TestW6RouteCoverage$' ./cmd/worldlab` and `go test -count=1 -v -run '^TestW6BlockedPickup$' ./cmd/worldlab` failed on missing evidence, then passed. Ran the T17 survey, recording and `verify-workshop` block plus `-window 65`. [All 14 chains](../evidence/2026-12-15-w6/trip.md) verified over 297 commands, 65 windows, 5,919,305 ticks and cursor 11,843. Zero residuals, 16 → 17 occupied slots. The lower bed lost wheat. Sowing on higher garden soil worked on unchanged terrain. Edited inputs failed. The blocked pickup, second glue choice and bag controls are separate. Controller checked route, links to receipts, all 13 stream digests and replayed the final window in 1.19 s wall time.
- **2026-12-16 · Task 18** · `5811c18` · `go test -count=1 -run '^TestW6(Idle|WorkshopView)$' ./internal/world ./cmd/worldlab` failed then passed. Added T16/18 changed-byte controls. Both runs of [the two-client viewer check](../evidence/2026-12-15-w6/viewer.md#reproduce-the-views) passed. `make test` passed with PostgreSQL skipped. The T18 [paired commands and five benchmarks](../evidence/2026-12-15-w6/performance.md) gave 9.465 s before and 9.658 s with W6 including setup across four pairs. CPU profiling found no workshop samples. Matching W6 day-one replay alone measured 7.402 s. No long-term ecological inference. Controller reviewed the live and recorded results, ten real stills and samples of all five shots, including brief overlap of hat and chimney.
- **2026-12-16 · Task 19** · `a7ddf15` · `go test -count=1 -run '^TestWorkshop(Script|Smoke)$' ./cmd/runtime ./cmd/worldlab` passed before and after `5791d9c`. Tests exposed duplicate fixture items and invalid placement overlaps before cleanup. All owned suites passed. Repeating T17 from disk produced identical files and full verification, T18 viewer and bench repeats passed. `test -s docs/wiki/public/media/workshop.mp4` failed then passed. `sh docs/wiki/run.sh build` and `sh docs/wiki/run.sh dev --host 127.0.0.1` passed with [recorded video and screenshots](../evidence/2026-12-15-w6/viewer.md), 1,119 local targets, desktop, mobile, reduced motion and playback checks. The existing separate 993 kB model viewer chunk still warns. Controller checked all four built assets, 416 video frames, guide captures, symlink and byte-identical replay.
### W6 verdicts

The [release checks](../../reviews/2026-12-15-workshop.md) cover the reviewed code at `7bd613d`. The last production change was `276d42c`. Its fresh survey, recording and full replay matched the [original evidence](../evidence/2026-12-15-w6/trip.md) including state `02c52f3bde4142a48589575af85faca3d17af96701ba0f36d94741d6a37f280b` at tick 5,919,305 and cursor 11,843.

| Chain | Result on that history |
| --- | --- |
| 1 | Passed · made and placed a bench stool, then rested |
| 2 | Passed · fired four bricks and built the wall |
| 3 | Passed · paid for two separate portions of mortar |
| 4 | Passed · recovered the stone wall and rebuilt it |
| 5 | Passed · used charcoal glass in the window and measured daylight inside |
| 6 | Passed · used sorted and mined ore, charcoal and coal, then worked with both iron tools |
| 7 | Passed · thatch intercepted rain over soil |
| 8 | Passed · planted flax supplied the cloth for a bag and slot 17 was used |
| 9 | Passed · spent flax and reed ropes on the mill, bag and roof |
| 10 | Passed · milled planted wheat, baked the bread and ate it |
| 11 | Passed · worked during fermentation, collected the result and drank it |
| 12 | Passed · two sap paid for a torch and one glue-bound wall |
| 13 | Passed · hung the dyed cloth and built with a coloured plank |
| 14 | Passed · irrigated to full capacity, dug mud and built wattle |

The [action index](../evidence/2026-12-15-w6/chains.csv) lists the IDs, ticks and debits. These are W6 results on one seed. W4 long-term ecology and the remaining W7 work are separate. At sign-off the branch was local, with no integration or publication included.

| Gate | Owning tasks | 16 December 2026 |
| --- | --- | --- |
| Generated contracts, catalog and capacity | 1–3 | Passed |
| Actions, jobs, water, crops and perception | 4–11 | Passed |
| Installed content and observer | 12–13 | Passed |
| Quick path and durable recovery | 14–15 | Passed |
| Continuous trip and independent replay | 16–17 | Passed |
| Viewer captures and performance | 18 | Passed |
| Code cleanup, documentation and illustrated wiki | 19 | Passed |
| CI and whole-branch review | 20 | Passed |
