# Plan 4 · Digging and building implementation plan

**Status** — Approved for execution 2026-12-09 evening by the controller under Jérôme's handover ("you are in charge"; stop after plan 4). Jérôme reviews it with the results the next morning. Written against `block-world/base` at `2ebdc17`. It implements the controller's binding decisions of 2026-12-09 evening, which rest on Astra's and Jérôme's answers of the same evening.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. **Execution: subagent-driven.** Use a fresh implementer and a fresh reviewer per task, in task order, then a whole-branch review. No Fable agents; reviews run on Opus.

**Goal** — A creature can gather, clear, craft, dig and build on the island through validated, timed world actions. Every change is one durable `blocks_changed` stamped with its seq. The mocked mind and the rule fallback both choose to dig and build. Every viewer applies the edits live and agrees with the backend.

**Architecture** — `internal/world` gains:
- one timed-action machine, with `move_to` ported onto it unchanged;
- a slot inventory;
- a scenery overlay over the immutable bundle props;
- the dig and build validators;
- a bounded `Observe` projection.

The runtime stamps chunk and summary revisions with committed seqs and runs command files sequentially per creature. The mind maps the new kinds and falls back to them. The viewer decodes `blocks_changed` into Plan 3's store seam, hides cleared scenery, and redraws only the changed chunks.

**Tech stack** — The Go runtime and `tools/contractgen`, the generated `contracts` (Go) and `@symbios/contracts` (TS), erasable TypeScript, Vitest, Three.js and the Playwright capture harness. Use the mise pins and pnpm.

**Spec** — [Block world design](../specs/2026-12-08-block-world-design.md) §§3–5, 8, 9, 11 and Acceptance. Read it together with:
- [ADR 0012](../../adr/0012-block-world.md);
- [ADR 0005](../../adr/0005-durable-events-vs-transient-deltas.md) rule 4;
- [ADR 0008](../../adr/0008-persistence-and-migrations.md);
- `contracts/README.md`;
- `AGENTS.md`;
- the [roadmap](2026-12-08-block-world-roadmap.md) rows for plan 4;
- [plan 3](2026-12-08-block-world-3-viewer-on-blocks.md), for the viewer seams.

## Decisions (ruled 2026-12-09)

| ID | Ruling | Source |
| - | - | - |
| S1 | Build the world-side ground floor. It covers timed actions, inventory, `craft` for building materials, and scenery with persistent IDs. It covers `clear` (destructive) and `gather` (non-destructive) on scenery, then `dig`, `build_block`, seq-stamped `blocks_changed`, the Go `Observation`, the mind's prompts, draft and fallback, live viewer edits, sequential command files, and the gate. | Controller |
| S2 | Out of scope: a scheduler that calls the mind, species lifecycles, regrowth, and eating. Resource-entity `gather` is also out: `ent_000010` and `ent_000011` stay `not_permitted`. So are water flow (plan 5) and `place` of furniture and ladders (plan 6). | Controller |
| S3 | The gate is a committed fixture chain. Go writes the staged `Observation`. The mocked mind turns it into a validated `DecisionProposal`. Go submits the proposal's actions in order and checks the world, the inventory and every event. The rule fallback also digs and builds. | Controller |
| D1 | Materials, scenery kinds and species stay separate. Scenery kinds are a manifest table with these fields: kind ID, asset IDs, `blocksWalking`, `blocksBuilding`, `support` (`ground` or `none`), optional `clear` and `gather`, and a reserved `species`. | Astra |
| D2 | Props get `scn_NNNNNN` IDs in the export's prop order. IDs never change and are never reused. Later species and entities adopt them, and trees stay non-block objects with identity. | Astra, controller |
| D3 | `State` holds a sparse overlay, `{cleared, gathersLeft}` by ID, included in `Clone`, the hash and checkpoints. Navigation's static occupancy becomes a State-owned overlay over the bundle bitset, refreshed per affected chunk. | Controller |
| D4 | Kind values: see [World data](#world-data). | Controller |
| D5 | The inventory has 16 slots, with at most 32 of one item type per slot, as manifest values. A yield is all-or-nothing: if it does not fit, the action is refused or fails with `inventory_full` and nothing changes. Items are keyed by slug, never by palette index. | Jérôme, controller |
| D6 | Recipes: 1 `block.log` → 4 `block.plank`; 1 `block.stone` → 1 `block.cobble`; 2 `block.stone` → 1 `block.cut_stone`; 1 `block.clay` → 1 `block.brick`; 1 `block.clay` → 1 `block.clay_tile`; 2 `material.reed` → 1 `block.thatch`. Each takes 2,000 ms, the recipe's required `durationMillis`. | Jérôme, controller |
| D7 | Dig keeps the manifest's `digMillis` and `yields` for each material:<br>• stone and rock: 6,000 ms → `block.stone`;<br>• ore: 8,000 ms → `block.ore`, which is not placeable;<br>• grass: 2,000 ms → `block.dirt`.<br>Reach is 2.5 m from the creature's position to the block centre. | Jérôme (reach), controller |
| A1 | One generic timed-action machine in `internal/world`. It has an admission validator per kind, takes durations from data, and applies the whole effect in the completing tick. It handles interruption, supersession, `Activity`, restore and pruning. `move_to` moves onto it with no change in behaviour. | Controller |
| A2 | Kinds: `dig`, `build_block` and `clear` are new. `gather` targets scenery only, and `craft` is implemented. Dig and build target a `BlockPos`, clear and gather a scenery ID, and craft a recipe ID. | Controller |
| A3 | Refusals: see [Refusals](#refusals). Digging under standing scenery requires clearing it first. Digging next to water is refused until plan 5. | Astra, Jérôme, controller |
| A4 | Each `build_block` places one validated block. A decision carries at most 8 actions. The harness and command files submit the next action once the previous one is terminal. | Roadmap, controller |
| A5 | Command files run sequentially for each creature. | Controller |
| E1 | Every completed dig, build, clear and gather emits one durable `blocks_changed`: `{type, cause, changes[{b, from, to, wet}], chunks[{c, fingerprint}], scenery[{id, cleared, gathersLeft}], water{bodies, removed}}`. `wet` is explicit. The water fields exist and stay empty in plan 4. | Controller |
| E2 | A chunk's revision and `blocksRevision` equal the seq of the last `blocks_changed` that touched them, so `chunks[]` carries no revision. The runtime stamps the staged state at commit through an exported world method. World-only tests use a deterministic seq source. | Jérôme, controller |
| E3 | `inventory_changed` commits in the same tick, after `blocks_changed`, and both carry the command's `correlationId`. Events come before the delta (ADR 0005 rule 4). | Controller |
| E4 | `/blocks` serves props with `id`, `cleared` and `gathersLeft`. The world fingerprint still covers only blocks and water; `blocksRevision` catches scenery drift. This is recorded as a ruling, with its cost. | Controller |
| E5 | Wire 2.0.0 → **2.1.0**, additive. Because the export and manifest change, the bundle ID changes and old saves are orphaned, with no migration. | Controller |
| O1 | Go `Observe` is bounded and deterministic. It adds:<br>• `blocks`: origin, block size, the creature's cell, `nearby` (at most 64 exposed solids within reach, as `{b, material}`, nearest first), and `nearest` (one exposed surface block per diggable material within vision);<br>• `scenery`: at most 16 entries of `{id, kind, position, clearable, gatherable}`;<br>• the inventory.<br>It never scans the full volume. | Jérôme, controller |
| O2 | The mind needs prompt lines, `DraftActionKind`, `toAction`, validation, and mocked tests. The fallback, once needs are satisfied, builds with carried building items beside itself. Otherwise it clears, digs or gathers a reachable target, or else moves toward the nearest material. The budgeted fixture must stay within its grant. | Controller |
| V1 | The viewer binds `changeOf` for live and replay. Its decoder maps slugs to indices and `b` to its chunk, with explicit wet. It applies changes in order, verifies `from` and re-meshes within two frames; a mismatch triggers a reload. It also needs:<br>• cleared scenery hidden by ID;<br>• creature clips for the new activities;<br>• `RecordedBlocks` replaying recorded edits;<br>• `dig-a-hole` and `build-a-wall` streams. | Controller |
| V2 | Plan 3 carry-overs:<br>• B-M1: a rejected baseline is never drawn by a later edit;<br>• A-M6: delete `replaceChunks`;<br>• an edit must not re-lay every contact patch or rebuild the fireflies. | Plan 3 final review |
| V3 | `capture --edit` runs through the real decoder and `applyChange`, and asserts that each edit is drawn within two frames. | Controller |
| Gate | The plan is done when all of these hold:<br>• the fixture chain;<br>• the fallback digs and builds;<br>• every refusal is reachable;<br>• determinism and restore hold with in-flight work and cleared scenery;<br>• conservation;<br>• smoke: quarry, dig, cobble, tree, planks, wall;<br>• two live viewers agree;<br>• a two-frame edit;<br>• `make ci`. | Controller |

**Interpretations made in this draft** (Jérôme to check). Each applies the smallest reading that keeps E5 additive.
- **I1 (D5)** — The manifest's `inventory {slots: 16, maxStack: 32}` is authoritative.
  - `Inventory.capacity` is the slot count. `CreatureBody.carryCapacity` must equal it, and `NewState` rejects a mismatch.
  - Deleting `carryCapacity` would be a major bump, which contradicts E5, so the deletion is carried to the next major.
- **I2 (D1)** — `species: null` becomes an optional `Slug` that is omitted, because canonical contracts forbid `null`.
- **I3 (E1)** — `b` is a `BlockPos` and `c` the flat chunk index, as in `BlockChunk.i`. The lint forbids tuples.
- **I4 (A2)** — Scenery IDs get their own type:
  - a new `SceneryId` (`^scn_[0-9]{6}$`), with `ClearParams.sceneryId`;
  - `GatherParams` gains `sceneryId`, and `targetEntityId` becomes optional, with exactly one of the two (the `EatParams` pattern);
  - `DraftAction.sceneryId` is required and nullable.
  The loosening is labelled minor because peers deploy in lockstep.
- **I5 (O1)** — The signature is `Observe(s, creatureID, env)`. The environment is owned by the runtime and passed in. `recentEvents` and `knownPlaces` stay `[]` until the scheduler exists.
- **I6 (O1)** — The block size is named `blockMeters`, the existing schema name, rather than `blockSizeM`.
- **I7** — `build_block` takes the placed material's `digMillis`. No decision fixes a build duration.
- **I8 (O1, O2)** — `blocks.placeable` lists the carried item types that `build_block` accepts. "Diggable" means a material that appears in `blocks.nearest`. Together they keep world data out of the mind.
- **I9 (O2)** — The fallback order is gather, then dig, then clear: non-destructive first, after Astra.
- **I10 (D4)** — There are 13 kinds:
  - trees are split by yield;
  - the no-clear group is split into blocking and non-blocking, because `blocksWalking` must equal the catalog's `blocksNavigation`;
  - every kind has `blocksBuilding: true` and `support: ground`.
- **I11 (D2)** — IDs follow export order now. Plan 6's re-export must keep them, keyed by `(assetId, x, z)`, which is unique today, and allocate new IDs above the maximum.
- **I12** — `craft` uses no station. A `stationEntityId`, or a recipe with a `stationAssetId`, is refused with `not_permitted`. The `craft` definition becomes target `none` with range 0.
- **I13 (E3)** — Effect events are not linked into `ActionOutcome.eventSeqs`, which has at most 16 items. `correlationId` links them.
- **I14 (E4)** — `/blocks` emits `cleared` only when it is true, and `gathersLeft` only after the first gather, so a fresh `/blocks` lists the same props as the export. Events always carry both. The viewer mirrors `cleared` only.
- **I15 (A5)** — The script shifts a command's `observedTick` and `expiresAtTick` by the submission tick minus `observedTick`. Today's files carry `expiresAtTick: 0`.
- **I16** — Where Jérôme's defaults differ from the decisions, the decisions apply: dig times of 1–3 s (D7), offset `b` (O1), and the recipe list without clay tile (D6).

## Carried in

- **From the roadmap's plan 2 list:**
  - Stamp chunk revisions and `blocksRevision` with committed seqs, following `CommandBook.RecordEvent` (Task 6).
  - Give the `Observation` the volume origin and block cells, and teach the mind to convert them (Tasks 7–8).
  - Dig and build go through `State.setBlock` and refresh the affected index pages (Task 5).
- **From the roadmap, decided 2026-12-09:**
  - Each committed edit produces one `blocks_changed`, with water body replacements and removed IDs in the same record (Tasks 1, 5).
  - Clearing scenery must generalize, so trees are not baked deeper into the bundle (D1–D3, Task 4).
  - Items are keyed by slug, and the palette is append-only (Tasks 1, 3). Plan 4 adds no material.
  - `build_block` places one block per action, and a decision carries at most 8 actions (Task 5).
- **From plan 3's final review:**
  - B-M1 and A-M6 (Task 9).
  - Edit throughput (Task 10).
  - The two-frame edit gate through the real decoder (Task 10), and two live viewers that agree with no reload (Task 11).

## Global constraints

- Never hand-write a DTO. Every cross-process message is a generated contract, validated on receipt and before it is sent. After any edit to `contracts/v1`, run `make gen` and commit the output in the same change.
- `internal/world` stays pure: no network, database, AI, wall clock, OS or map-order dependence. `deps_test.go` enforces this.
- Determinism means a fixed step, `world.Rand` only, iteration in ascending entity and scenery ID, and explicit inputs. Every new system gets a determinism test.
- Make no live OpenAI calls. Tests mock `ResponsesClient`.
- TypeScript must stay erasable (no enums or parameter properties) and use `.ts` relative imports. Use pnpm.
- The wire protocol is **2.1.0**, and peers require an exact match. Contracts change in place in `contracts/v1` under ADR 0012.
- The material palette is append-only, and plan 4 appends nothing. Items are keyed by slug: `block.<material>`, `material.reed`, `food.apple`.
- The backend is the only source of truth. The viewer never predicts, derives or alters a block, a water level or a prop.
- Changing the bundle ID orphans checkpoints written against the 2.0.0 bundle. They are refused, never migrated.
- Report honestly. `go test ./...` skips the Postgres tests without `SYMBIOS_TEST_DATABASE_URL`; report them as skipped. Plan 4 does not touch `internal/store`.
- The voxel study's notice applies. Nothing from its `source/`, `models/` or `reference/` enters the repository, and the reference game is never named.

## Review focus

1. **Restore with work in flight.** A checkpoint taken mid-dig, mid-build, mid-clear or mid-craft, or right after a clear, restores and continues with the same hash and events. A pending command without its cursor is rejected, and so is a cursor without its command. Tests: Task 2 `TestRestoreRequiresOneCursorPerPendingCommand`; Task 3 `TestCheckpointRestoresInFlightCraft`; Task 4 `TestCheckpointRestoresInFlightClear`; Task 6 `TestIslandEditsRestoreContinuity`.
2. **A yield that only partly fits.** Four logs into an inventory with room for one, or craft outputs that need a slot the inputs do not free, change nothing: no block, scenery, inventory or effect event. This holds at admission and at completion. Tests: Task 3 `TestTransferIsAllOrNothing`; Task 4 `TestYieldThatDoesNotFitChangesNothing`.
3. **Viewer and backend disagree after a refused, failed or replayed edit.** A refusal emits no effect and leaves the hash unchanged. The Go-produced events apply onto the export in TypeScript. A replayed or mismatched event is rejected as a whole. Tests: Task 5 `TestDigRefusals` and `TestBuildRefusals` (hash unchanged); Task 9 "applies the runtime's dig and build fixtures onto the island export".
4. **Scenery drift that no fingerprint sees.** A missed clear or gather changes no chunk. The summary revision must still move and lead to recovery. Tests: Task 6 `TestStampBlocks` (the gather bumps the summary with no chunk); Task 9 "a missed clear is caught by the summary revision"; Task 11, where the live check compares cleared IDs.
5. **The bundle change meets old saves or a bad export.** A 2.0.0 or version-5 checkpoint, or an export with missing, duplicate or unordered prop IDs, fails loudly instead of half-loading. Tests: Task 2 `TestRestoreRejectsVersion5Checkpoint`; Task 4 `TestBundleValidatesScenery`.

## World data

Every kind has `blocksBuilding: true` and `support: "ground"`, with `species` omitted (I2, I10). "Walk" is `blocksWalking`, which equals the catalog's `blocksNavigation`. The kinds cover all 1,446 export props: 1,104 blocking, 342 open.

| `kind` | Assets | Walk | `clear`: ms → yields | `gather`: ms → yields × uses |
| - | - | - | - | - |
| `scenery.tree_small` | `flora.pine.small`, `flora.birch.small`, `flora.tree.round_small` | blocks | 6000 → `block.log` ×2 | — |
| `scenery.tree` | `flora.tree.round`, `flora.birch` | blocks | 8000 → `block.log` ×3 | — |
| `scenery.tree_large` | `flora.pine.tall`, `flora.maple` | blocks | 8000 → `block.log` ×4 | — |
| `scenery.apple_tree` | `flora.apple_tree` | blocks | 8000 → `block.log` ×3 | 2000 → `food.apple` ×1 × 5 |
| `scenery.shrub` | `flora.shrub` | open | 3000 → `material.reed` ×2 | 2000 → `material.reed` ×1 × 3 |
| `scenery.boulder` | `prop.boulder` | blocks | 6000 → `block.stone` ×4 | — |
| `scenery.boulder_small` | `prop.boulder_small` | open | 3000 → `block.stone` ×1 | — |
| `scenery.driftwood` | `prop.driftwood` | blocks | 3000 → `block.log` ×1 | — |
| `scenery.quarry` | `prop.quarry_blocks` | blocks | — | 4000 → `block.stone` ×1 × 12 |
| `scenery.clay_mound` | `prop.clay_mound` | blocks | — | 4000 → `block.clay` ×1 × 8 |
| `scenery.ore_vein` | `prop.ore_vein` | blocks | — | 6000 → `block.ore` ×1 × 6 |
| `scenery.landmark` | `flora.giant_mushroom`, `prop.standing_stone`, `prop.standing_stone.fallen`, `prop.sea_stack`, `prop.crystal_cluster`, `prop.ruin_wall`, `prop.watchtower_ruin`, `prop.signpost`, `prop.shipwreck`, `prop.lantern_post`, `prop.stone_altar`, `prop.cave_mouth`, `prop.beehive_tree`, `prop.crate_stack`, `prop.woodpile`, `prop.stump_seat` | blocks | — | — |
| `scenery.decor` | `prop.fence.garden`, `prop.potting_bench`, `prop.flower_bank`, `prop.ruined_arch` | open | — | — |

**Recipes** (D6) are `recipe.plank`, `recipe.cobble`, `recipe.cut_stone`, `recipe.brick`, `recipe.clay_tile` and `recipe.thatch`. Each takes `durationMillis: 2000` and has no `stationAssetId`. `recipe.twig_stool` stays.

**Action definitions** (manifest `actions`):

| Kind | Target | `rangeMeters` | `maxDurationMillis` | `paramsContract` |
| - | - | - | - | - |
| `dig` | `cell` | 2.5 | 30000 | `DigParams` |
| `build_block` | `cell` | 2.5 | 30000 | `BuildBlockParams` |
| `clear` | `scenery` (new `ActionTargetKind` value) | 2.5 | 30000 | `ClearParams` |
| `gather` | `scenery`, was `entity` | 2.5, was 1.5 | 60000 | — |
| `craft` | `none`, was `entity` | 0, was 2 | 120000 | — |

All five definitions are interruptible and exclusive.

**Inventory:** `{slots: 16, maxStack: 32}`. The seed creature `ent_000001` gets `capacity` 16 and `carryCapacity` 16.

## Refusals

Generic checks run first, for every kind and in this order. The check, its code and the test that reaches it:

| Check | Code | Test |
| - | - | - |
| wrong world | `invalid_params` | `TestEveryReasonCodeIsReachable/invalid_params` |
| `now > expiresAtTick` | `expired` | `TestEveryReasonCodeIsReachable/expired` |
| `observedTick > now` | `stale_observation` | `TestEveryReasonCodeIsReachable/stale_observation` |
| the world is paused | `world_paused` | `TestEveryReasonCodeIsReachable/world_paused` |
| unknown or non-creature actor | `unknown_creature` | `TestEveryReasonCodeIsReachable/unknown_creature` |
| the actor is asleep | `precondition_failed` | `TestEveryReasonCodeIsReachable/precondition_failed` |
| no manifest definition, or no handler | `not_permitted` | Task 2 `TestUnimplementedKindsAreNotPermitted` |
| active command and no valid `supersedesCommandId` | `busy` | Task 3 `TestTimedBusyAndSupersede` |
| stray `supersedesCommandId` | `precondition_failed` | Task 3 `TestTimedBusyAndSupersede` |

A command that supersedes another cancels it with `superseded` (Task 3 `TestTimedBusyAndSupersede`). Task 5's `TestEveryReasonCodeIsReachable` has one subtest per code. Today's move codes (`path_not_found`, `timeout`) are reached there through their existing scenarios.

The kind checks follow. "Reach" uses the kind's `rangeMeters` (2.5).

| Kind | Condition, in check order | Code | Test (subtest) |
| - | - | - | - |
| `dig` | cell outside the volume | `out_of_bounds` | `TestDigRefusals/outside` |
| | block centre more than 2.5 m from the creature's position | `target_out_of_range` | `TestDigRefusals/out_of_reach` |
| | material not diggable (air, water, bedrock) | `not_diggable` | `TestDigRefusals/{air,water,bedrock}` |
| | a face neighbour is a fluid cell | `holds_back_water` | `TestDigRefusals/beside_water` |
| | the cell is directly under a creature's feet cell, an entity box, or uncleared scenery with `support: ground` | `would_unsupport` | `TestDigRefusals/{under_creature,under_entity,under_scenery}` |
| | the yield does not fit | `inventory_full` | `TestDigRefusals/inventory_full` |
| `build_block` | cell outside `placement` (16,1,16)–(495,63,495); y 63 is the 24 m cap | `out_of_bounds` | `TestBuildRefusals/{outside_bounds,above_cap}` |
| | block centre beyond reach | `target_out_of_range` | `TestBuildRefusals/out_of_reach` |
| | `itemType` is not `block.<slug>` of a placeable material | `not_placeable` | `TestBuildRefusals/{ore,grass,apple}` |
| | none of the item is carried | `insufficient_resources` | `TestBuildRefusals/missing_item` |
| | cell is not air (plan 4 also refuses water) | `cell_not_empty` | `TestBuildRefusals/{stone,water}` |
| | no face neighbour is ground, building or bedrock | `no_support` | `TestBuildRefusals/floating` |
| | cell is in a creature's body cells (feet cell plus 3 above), an entity box, or an uncleared `blocksBuilding` scenery box | `placement_blocked` | `TestBuildRefusals/{own_body,other_creature,entity,scenery}` |
| `clear` | unknown scenery ID | `unknown_target` | `TestClearAndGatherRefusals/clear_unknown` |
| | already cleared | `already_cleared` | `…/clear_twice` |
| | the kind has no `clear` | `not_clearable` | `…/clear_rock` |
| | nearest point of its block box beyond reach | `target_out_of_range` | `…/clear_far` |
| | the yields do not fit | `inventory_full` | `…/clear_full` |
| `gather` | `targetEntityId` given (resource entity) | `not_permitted` | `…/gather_entity` |
| | unknown scenery ID | `unknown_target` | `…/gather_unknown` |
| | cleared | `already_cleared` | `…/gather_cleared` |
| | the kind has no `gather` | `not_gatherable` | `…/gather_tree` |
| | `gathersLeft` is 0 | `depleted` | `TestGatherTakesOneUse` |
| | beyond reach | `target_out_of_range` | `…/gather_far` |
| | the yields do not fit | `inventory_full` | `…/gather_full` |
| `craft` | unknown recipe | `unknown_target` | `TestCraftRefusals/unknown` |
| | `stationEntityId` given, or the recipe has a `stationAssetId` | `not_permitted` | `TestCraftRefusals/{station_param,station_recipe}` |
| | inputs missing | `insufficient_resources` | `TestCraftRefusals/missing` |
| | outputs do not fit once the inputs leave | `inventory_full` | `TestCraftRefusals/full` |

**New reason codes**, appended to `ActionReasonCode`: `not_diggable`, `holds_back_water`, `would_unsupport`, `not_placeable`, `cell_not_empty`, `no_support`, `not_clearable`, `already_cleared`, `not_gatherable`, `depleted`.

A timed action re-runs its kind checks at completion, except `busy`. A failure ends it `failed` with that code and changes nothing.

`TestEveryReasonCodeIsReachable` (Task 5) covers every code except three:
- `interrupted`: nothing interrupts in plan 4;
- `cancelled_by_issuer`: no path exists for an issuer to cancel;
- `internal_error`: a fault, not a rule.

## Shared interfaces

Generated names follow the existing convention (`EntityId` → `EntityID`).

| Task | Produces |
| - | - |
| 1 | **Contracts:**<br>• `DigParams{Cell BlockPos}`, `BuildBlockParams{ItemType Slug; Cell BlockPos}`, `ClearParams{SceneryID SceneryID}`, and `GatherParams{TargetEntityID *EntityID; SceneryID *SceneryID; MaxQuantity *int64}`.<br>• `BlocksChangedEvent{Cause BlockChangeCause; Changes []BlockCellChange; Chunks []BlockChunkStamp; Scenery []SceneryChange; Water WaterChange}`. Its parts are `BlockCellChange{B BlockPos; From, To BlockMaterialSlug; Wet bool}`, `BlockChunkStamp{C int64; Fingerprint string}`, `SceneryChange{ID SceneryID; Cleared bool; GathersLeft int64}` and `WaterChange{Bodies []WaterBody; Removed []WaterBodyID}`.<br>• `BlockChangeCause`: `dig, build, clear, gather, flow, admin`.<br>• `WorldManifest.Inventory InventoryRules{Slots, MaxStack}` and `WorldManifest.Scenery []SceneryKind{Kind Slug; AssetIDs []Slug; BlocksWalking, BlocksBuilding bool; Support ScenerySupport; Clear *SceneryClear; Gather *SceneryGather; Species *Slug}`, with `SceneryClear{DurationMillis; Yields []ItemStack}` and `SceneryGather{DurationMillis; Yields []ItemStack; Uses int64}`.<br>• `StaticProp{ID SceneryID; …; Cleared *bool; GathersLeft *int64}`.<br>• `Observation.Blocks ObservedBlocks{Origin Vec3; BlockMeters float64; Cell BlockPos; Placeable []Slug; Nearby []ObservedBlock; Nearest []NearestMaterial}`, `Observation.Scenery []ObservedScenery{ID; Kind Slug; Position Vec3; Clearable, Gatherable bool}`, `ObservedBlock{B; Material}` and `NearestMaterial{Material; B}`.<br>• `DraftAction.sceneryId`. |
| 2 | **World:** `ActionSystem{}` (name `"actions"`, replacing `MovementSystem`). `activeAction{CreatureID; CommandID; Kind ActionKind; AcceptedAt, DoneAt Tick; Move *activeMove}` in `State.actions` (replacing `moves`). `actionHandler{admit func(s *State, actor *Entity, cmd ActionCommand) (millis int64, reason ActionReasonCode); complete func(s *State, actor *Entity, cmd ActionCommand, out *StepOutput) ActionReasonCode; target func(s *State, cmd ActionCommand) *Vec3}`. `handlerFor(kind ActionKind) (actionHandler, bool)`, for every implemented kind; `move_to`'s `admit` wraps today's route planning, and `stepMove` finishes it. `(*State).actionDefinition(kind) (ActionDefinition, bool)`. `checkpointVersion = 6`.<br>**Runtime:** `(*Runtime).Outcome(id CommandID) (ActionOutcome, bool)`; `(*Runtime).AfterTick(fn func(context.Context) error)`; `NewCommandScript(cmds []ActionCommand) *CommandScript` with `Pump(ctx, r *Runtime) error`, `Done() bool` and `Stopped() []ActionOutcome`. |
| 3 | `normalizeInventory(items []ItemStack, maxStack int64) []ItemStack`; `itemCount(inv *Inventory, item Slug) int64`; `(*State).transferItems(e *Entity, take, add []ItemStack) ([]InventoryChangedEvent, bool)`; `(*State).emitInventory(out *StepOutput, cmd ActionCommand, changes []InventoryChangedEvent)`. The test helper is `workWorld(t) *State`. |
| 4 | `sceneryState{ID SceneryID; Cleared bool; GathersLeft *int64}` in `State.scenery`, sorted by ID. `State.static []*cellBits` is copy-on-write. `(*Bundle).propIndex(id) (int, bool)`, `(*Bundle).sceneryKind(prop int) *SceneryKind`, `(*State).sceneryOf(prop) sceneryState`, `(*State).setScenery(prop int, st sceneryState)`, `(*State).refreshIndexBox(box blockBox)` and `(*State).props() []StaticProp`. `boxInReach(from Vec3, spec BlockVolumeSpec, box blockBox, r float64) bool`. `(*Bundle).buildPage(v *blocks.Volume, static []*cellBits, i int) *standPage`. |
| 5 | `blockInReach(from Vec3, spec BlockVolumeSpec, p BlockPos, r float64) bool`; `materialForItem(rules BlockRules, item Slug) (uint16, bool)`; `(*State).holdsBackWater(p BlockPos) bool`; `(*State).wouldUnsupport(p BlockPos) bool`; `(*State).placementBlocked(p BlockPos) bool`; `(*State).blocksChanged(cause BlockChangeCause, cells []BlockCellChange, scenery []SceneryChange) BlocksChangedEvent`, which builds `chunks[]` ascending from post-change fingerprints and leaves `water` empty. |
| 6 | `(*State).StampBlocks(seq EventSeq, e *BlocksChangedEvent) error` (exported). World test helper: `testSeq.commit(t, s, out StepOutput)`. Runtime test helper: `stagedIsland(t) WorldData` and the pinned `stagedFeet`, `stagedDig`, `stagedBuild BlockPos`. |
| 7 | `world.Observe(s *State, creature EntityID, env Environment) (Observation, error)`; `observe(…) (Observation, observeCost, error)` with `observeCost{CellReads, Pages, Props int}`; `(*Runtime).Observe(creature EntityID) (Observation, error)`. |
| 8 | Mind: `cellCentre(blocks: ObservedBlocks, b: BlockPos): Vec3` and `sameCell(a: BlockPos, b: BlockPos): boolean` in `apps/mind/src/blocks.ts`. |
| 9 | Viewer:<br>• `blocksChangedOf(rules: BlockRules): (event: WorldEvent) => BlockChange \| undefined` in `scene/blocks/events.ts`;<br>• `SceneryWrite{id: string; cleared: boolean}`, `BlockChange.scenery`, `AppliedChange.changedScenery: readonly string[]` and `BlockStore.isCleared(id: string): boolean`;<br>• `BlockPublication.changedScenery: readonly string[]`;<br>• `Authority.event(seq: number, edit: Edit): WorldEvent`;<br>• `PublicationGate{admit(pub): boolean; accepted(pub): void; rejected(): void}` in `scene/render/publication-gate.ts`. |
| 10 | Viewer:<br>• `PropField.hide(ids: readonly string[]): void`, and `stats()` gains `hidden`;<br>• `GroundContacts.update(ground: Ground, props: readonly StaticProp[], changedChunks: readonly number[]): void`;<br>• `Fireflies.reground(ground: Ground, changedChunks: readonly number[]): void`;<br>• `new RecordedBlocks(world, epochs, firstEditSeq: number \| undefined)` and `RecordedBlocks.firstEditOf(messages): number \| undefined`;<br>• `editStreams(world: BlockWorld, rules: BlockRules, base: readonly string[]): Record<"dig-a-hole" \| "build-a-wall", string[]>` in `scene/tools/edit-streams.ts`. |

Fixture writers rewrite their files only when `SYMBIOS_WRITE_FIXTURES=1` is set. Otherwise they decode the committed file and compare it to the produced value semantically. They write pretty JSON with omissions, never `null`, so Go's round-trip check passes.

## Execution and acceptance

Work in the `wave-0b-renderer` worktree on `block-world/base`, as plans 1–3 did.
- Before Task 1, run `mise install`, `pnpm install --frozen-lockfile` and `make ci`, and record the results.
- Run each task's focused tests red, then green, then `make test` before its commit and review.
- Plan 4 ends with `make ci` green and the Task 11 proofs recorded.
- Another session may still be committing viewer fixes under `scene/stream/**`, `blocks/sync.ts` and `render/readiness.ts`. Rebase on the tip first, and locate code by symbol, not by line number.

### Task 1 · Contracts 2.1.0, world data and scenery IDs

**Files.**
- Schemas: modify `contracts/v1/{common,action-definition,action-command,action-outcome,world-event,block-world,world-manifest,observation,decision-draft,entity,creature-body}.schema.json`, `contracts/v1/VERSION`, `contracts/v1/openapi/{observer,mind}.openapi.json`.
- Version literals: every protocol-version literal listed in the Go survey §7, including the stream `.jsonl` files and `internal/api/stream_test.go`, which now uses `contracts.CurrentProtocolVersion`. Leave the asset-catalog `"2.0.0"` alone.
- Existing fixtures: the `Observation`, `DecisionRequest` and `DecisionDraft` fixtures gain the new required fields. `WorldManifest/island.json` becomes a copy of the manifest.
- New valid fixtures: `ActionCommand/{dig,build-block,clear,gather-scenery}.json` and `WorldEvent/blocks-changed-dig.json`.
- New invalid fixtures: `ActionCommand/{dig-missing-cell,gather-two-targets}.json`, `WorldEvent/blocks-changed-bad-cause.json`, `WorldManifest/scenery-null-species.json` and `Observation/too-many-nearby.json`.
- Data and export: `worlds/island/{manifest,entities}.json`; `tests/contracts/testdata/make-block-vectors.mjs` (the prop at `:591` gets `id: "scn_000001"`) and its outputs; `apps/web/src/scene/pipeline/island-blocks.ts` and its test; `assets/runtime/world/island.blocks.json.gz`.
- Code forced by the enums: `internal/world/copies.go`, `apps/mind/src/openai/draft.ts`, `apps/web/src/scene/render/creature.ts`, and any test that builds a `StaticProp`.
- Tests: `tests/contracts/invariants_test.go`; create `internal/world/copies_test.go` and `apps/web/src/scene/render/creature.test.ts`.
- Docs: `contracts/README.md`, ADR 0012 (Open: the `blocks_changed` format is decided), and a spec amendment note. The amendment says trees are clearable scenery with persistent IDs, not entities, which amends the Non-goals line about choppable trees.
- Generated output from `make gen`.

**Interfaces.** Produces the Task 1 row of [Shared interfaces](#shared-interfaces).

- [ ] **Failing tests.**
  - `TestIslandPlan4Data` (`tests/contracts`): the manifest's `inventory` is `{16, 32}`, its `scenery` equals [World data](#world-data) row for row, its recipes include the D6 six, and its actions match the action table. The seed creature has `capacity == carryCapacity == 16`.
  - `TestIslandManifestFixtureIsInstalledManifest`: the fixture's bytes equal `worlds/island/manifest.json`.
  - `TestCopyCommandOwnsEveryParamsVariant`: for every `ActionKindValues` kind, mutating the copy's pointers (`Cell`, `SceneryID`, `TargetEntityID`) leaves the original unchanged.
  - `island-blocks.test.ts` "gives every prop a scenery id in export order": 1,446 props, `scn_000001` … `scn_001446`, strictly ascending.
  - `openai-provider.test.ts` "maps dig, build_block, clear and scenery gather drafts": the drafts map to `{kind:"dig",cell}`, `{kind:"build_block",itemType:"block.stone",cell}`, `{kind:"clear",sceneryId:"scn_000042"}` and `{kind:"gather",sceneryId:"scn_000042"}`. A gather draft with both IDs is invalid output.
  - `creature.test.ts` "dig, build_block and clear play the work clip".
  - Run `go test ./tests/contracts/ ./internal/world/ -run 'Plan4|InstalledManifest|CopyCommand'`, `pnpm --filter @symbios/mind test` and `pnpm --filter @symbios/web exec vitest run src/scene/pipeline src/scene/render/creature.test.ts`. **Expected:** FAIL on the missing fields.
- [ ] **Edit the schemas** to the Task 1 interfaces.
  - Append `dig`, `build_block` and `clear` to `ActionKind` and to `DraftActionKind`.
  - Append `scenery` to `ActionTargetKind`, and the ten codes to `ActionReasonCode`.
  - Add `SceneryId` to `common.schema.json`.
  - Give `GatherParams` its exactly-one `oneOf`.
  - Set the bounds: `changes` ≤ 4096, `chunks` ≤ 512, `scenery` ≤ 64, `water.bodies` ≤ 256, `water.removed` ≤ 256, `nearby` ≤ 64, `nearest` ≤ 32, `placeable` ≤ 16, `Observation.scenery` ≤ 16, `SceneryKind.assetIds` 1–32, yields 1–8, `uses` 1–1000, `WorldManifest.scenery` ≤ 64, `slots` 1–64, `maxStack` 1–10000.
  - Make `blocks` and `scenery` required in `Observation`. Existing `Observation` and `DecisionRequest` fixtures get `blocks {origin, blockMeters: 0.5, cell, placeable: [], nearby: [], nearest: []}` and `scenery: []`, so the budgeted request stays near today's size.
  - Update the descriptions: `Inventory.capacity` is the slot count and `carryCapacity` equals it (I1). `BlockSummary.revision` and `BlockChunk.revision` are the seq of the last `blocks_changed`.
- [ ] **Set `contracts/v1/VERSION` to `2.1.0`** and update every literal, then run `make gen`. Add the switch cases forced by the enums:
  - `copyCommand` deep-copies the new params;
  - `toAction` maps `dig` (needs `cell`), `build_block` (`itemType`, `cell`), `clear` (`sceneryId`) and `gather` (exactly one of `targetEntityId` or `sceneryId`);
  - `clipForActivity` maps `dig`, `build_block` and `clear` to `"work"`.
- [ ] **Write the data** from [World data](#world-data): manifest `inventory`, `scenery`, recipes and actions; seed creature `capacity` and `carryCapacity` set to 16. Give export props `id` in output order (I11). The pipeline imports `@symbios/contracts`, so run it only after the previous step's `make gen`: `pnpm --filter @symbios/web assets -- --only world`, then `node tests/contracts/testdata/make-block-vectors.mjs`, then `make gen` again for the fixtures. The world fingerprint stays `3e5df26d335c01ad`, because props are outside it. The bundle ID changes (E5).
- [ ] **Update the docs.**
  - README: 2.1.0, the `scn_` ID prefix, and `blocks_changed` in the conventions.
  - ADR 0012: replace the Open format item with the E1 shape and I3.
  - Spec: the amendment note.
- [ ] **Run** `make test` and `pnpm --filter @symbios/web run assets:check`. **Expected:** PASS. Commit `contracts: 2.1.0 surface for digging, building and scenery`.

### Task 2 · One action machine; `move_to` ported; command files in order

**Files.**
- World: create `internal/world/actions.go` and `actions_test.go`. Modify `movement.go`, `lifecycle.go` (`pendingMove` → `pending`), `state.go` (`hashDoc.Actions`), `step.go` (checkpoint v6, field `actions`), `copies.go` (`Clone`) and `movement_test.go`.
- Runtime: create `internal/runtime/script.go` and `script_test.go`. Modify `internal/runtime/runtime.go` (`withActions`, `Outcome`, `AfterTick`), `cmd/runtime/main.go` and `cmd/runtime/commands.go` (doc comment).
- Docs: `contracts/README.md` (checkpoint format 6).

**Interfaces.** Consumes Task 1. Produces the Task 2 row.

- [ ] **Pin today's behaviour first**, on the unmodified code. Write `TestOakWalkEventsArePinned` (`internal/world/actions_test.go`):
  - Take `islandState`, submit `scripts/examples/walk-to-oak.json[0]` and step until it is terminal, at most 6,000 ticks.
  - Hash with SHA-256 the encoded drafts, in order, plus the final creature transform.
  - Pin the digest of the first run as `oakWalkDigest`.
  - Run it. **Expected:** PASS on the old code. This is the oracle; only the system's name may change in it later.
- [ ] **Failing tests.**
  - `TestRestoreRejectsVersion5Checkpoint`: a checkpoint whose version is patched to 5 fails with an error that names the version.
  - `TestRestoreRequiresOneCursorPerPendingCommand`: a mid-walk checkpoint with its cursor removed fails, and so does one with a cursor added for a terminal command.
  - `TestUnimplementedKindsAreNotPermitted`: `eat`, `wait` and `place` are rejected with `not_permitted`.
  - `TestCommandScriptRunsSequentiallyPerCreature`: two `move_to` commands for `ent_000001` both reach `completed`. The second is submitted only after the first is terminal, and nothing is ever `busy`.
  - `TestCommandScriptStopsAfterAFailure`: the first command fails with `path_not_found`, so the second is never submitted, and `Stopped()` holds the failed outcome.
  - `TestCommandScriptRestampsWindows`: a command with `observedTick` 0 and `expiresAtTick` 0, submitted at tick 37, carries 37 and 37 and is accepted (I15).
  - Run `go test ./internal/world/ ./internal/runtime/ -run 'Version5|OneCursor|Unimplemented|CommandScript'`. **Expected:** FAIL.
- [ ] **Implement the action table.**
  - `ActionSystem.Step` walks `s.actions` in ascending creature ID. A `Move` cursor goes to `stepMove`, unchanged; other kinds go to `stepTimed` (Task 3).
  - Admission order: `world_paused`; the actor; the definition and handler (`not_permitted`); `busy` or supersede, using the active kind's definition for `Interruptible`; then the kind's own admission.
  - `restoreActions` replaces `restoreMoves`. `Clone`, the hash and the checkpoint carry the table.
  - Rename `MovementSystem` to `ActionSystem` everywhere.
  - `statuses()` in `movement_test.go` skips drafts that are not status payloads; today it panics on them.
- [ ] **Implement `CommandScript`, `Outcome` and `AfterTick`.**
  - `Run` calls the hook after each committed tick, outside `mu`.
  - `main.go` builds the script and pumps it once after `Start`, then registers `script.Pump`.
  - A stopped queue logs at WARN with the command ID and reason, never at ERROR.
- [ ] **Run** `go test ./internal/world/ ./internal/runtime/ ./cmd/runtime/`. **Expected:** PASS, with `oakWalkDigest` unchanged and `TestIslandOakWalkOnBlocks` green. Then run `make test` and commit `world: one action machine for every kind; command files run in order`.

### Task 3 · Timed actions, inventory and craft

**Files.**
- Create `internal/world/{inventory,craft}.go` and their tests, plus `internal/world/work_test.go` with the `workWorld` helper.
- Modify `actions.go` (`stepTimed`), `state.go` (`NewState` checks inventories) and `bundle.go` (inventory rules; every recipe duration at most `craft.maxDurationMillis`).

**`workWorld`.**
- Volume: 32³ at origin (0, 0, 0), with `blockMeters` 0.5. Layers: y0 bedrock, y1 dirt, y2 stone; the rest is air.
- Placement: (1, 1, 1)–(30, 8, 30).
- Manifest: the island's `move_to` definition and the five definitions of the action table, `inventory {16, 32}`, `recipe.plank` and `recipe.cobble` (D6 values), and `recipe.station_test` with `stationAssetId: test.bench`.
- Creatures: `ent_000001` at feet cell (8, 3, 8) and `ent_000002` at (12, 3, 8), each with `capacity` and `carryCapacity` 16 and no items.

**Interfaces.** Consumes Task 2's `actionHandler`, `handlerFor` and `activeAction`. Produces the Task 3 row.

- [ ] **Failing tests.**
  - `TestInventoryIsCanonical`:
    - Adding +70 `block.plank` to an empty inventory gives `[plank 32, plank 32, plank 6]`.
    - Then +1 `block.log` gives `[log 1, plank 32, plank 32, plank 6]`.
    - Then −33 plank gives `[log 1, plank 32, plank 5]`.
    - Each change yields one `InventoryChangedEvent` per type, in ascending order, with the net `delta` and the type total as `quantityAfter`.
  - `TestTransferIsAllOrNothing`: with 15 distinct full stacks plus `block.log` 31, adding +2 log returns false and leaves the inventory unchanged; adding +1 gives `log 32`.
  - `TestNewStateRejectsInventoryOutsideRules`: each of these is an error:
    - `capacity` 12;
    - `carryCapacity` different from `capacity`;
    - a stack of 33;
    - 17 stacks;
    - unsorted types;
    - two partial stacks of one type.
  - `TestCraftTimedLifecycle`: `ent_000001` holds one `block.log` and crafts `recipe.plank` (2,000 ms at a 100 ms step), accepted at tick T.
    - At T+1 it is running, with `Activity{Kind: craft, Phase: perform, StartedTick: T+1}`.
    - At T+10, `Progress` is 0.5.
    - At T+20 it emits exactly three drafts: `inventory_changed block.log −1 → 0`, `inventory_changed block.plank +4 → 4`, and `action_status_changed completed`.
    - All three carry `CorrelationID` equal to the command ID and `ActorID` `ent_000001`, and all are wire-valid.
    - `Activity` is nil afterwards, and no cursor remains.
    - `Commands.Prune` drops the record once the retention window has passed.
  - `TestTimedCompletionTick`: a 50 ms recipe goes running and completed both in tick T+1.
  - `TestCraftRefusals`: the [Refusals](#refusals) craft rows. Each is rejected, leaves the inventory unchanged, and emits one rejected status draft only.
  - `TestTimedBusyAndSupersede`:
    - A second craft without `supersedesCommandId` is `busy`.
    - With it, the first craft is `cancelled` with `superseded` and no inventory change, and the second is accepted.
    - A craft that supersedes a `move_to` cancels the move.
    - Against a definition that is not interruptible, the result is `busy`.
    - A `supersedesCommandId` with nothing active is `precondition_failed`.
  - `TestTimedActionRevalidatesAtCompletion`: removing the log mid-craft ends it `failed` with `insufficient_resources` at T+20, with no inventory draft.
  - `TestCheckpointRestoresInFlightCraft`: checkpoint at T+7, restore, and compare. The hashes and drafts are equal every tick to T+30.
  - Run `go test ./internal/world/ -run 'Inventory|Transfer|NewStateRejects|Craft|Timed'`. **Expected:** FAIL.
- [ ] **Implement `stepTimed`.**
  - `DoneAt = AcceptedAt + max(1, ceil(millis / StepMillis))`.
  - The first step goes running, with phase `perform` and `Activity.TargetPosition` from `handler.target`.
  - `Progress = (Tick − AcceptedAt) / (DoneAt − AcceptedAt)`.
  - At `Tick ≥ DoneAt`, call `complete`. A failure ends it `failed` with no change. Success emits the effect drafts, then `completed`.
  - An actor that has gone fails with `unknown_creature`; an actor asleep fails with `precondition_failed`.
  - Clear `Activity` and the cursor on any terminal status.
- [ ] **Implement the rest.**
  - The inventory functions: sorted by `itemType` bytes, with `⌊q/32⌋` full stacks then the remainder, and slots counted as stacks.
  - The craft handler, keeping the refusal order.
  - The `NewState` and `NewBundle` checks.
  - Run the focused tests and `make test`. **Expected:** PASS. Commit `world: timed actions, slot inventory and crafting`.

### Task 4 · Scenery overlay, clear and gather

**Files.**
- Create `internal/world/scenery.go` and `scenery_test.go`.
- Modify `bundle.go`: scenery kinds per prop, `propsByChunk [][]int32` over every prop box (blocking or not), ID checks, and duration bounds.
- Modify `blocknav.go`: `buildPage` and `Navigation` read `s.static`, plus `refreshIndexBox`.
- Modify `state.go` (overlay, `static`, hash, `BlockWorld` serving `props()`), `step.go` (checkpoint `scenery`; restore rebuilds `static`, then the index), `copies.go` (`Clone` shares `static` and the overlay copy-on-write) and `work_test.go`.

**Additions to `workWorld`.**
- Assets: `test.tree` (2 × 2, blocking, 1 m tall), `test.bush` (2 × 2, open) and `test.rock` (2 × 2, blocking).
- Kinds, each with `blocksBuilding: true` and `support: ground`, and `blocksWalking` equal to the asset's:
  - `test.tree`: clear 1,000 ms → `block.log` ×2;
  - `test.bush`: clear 500 ms → `material.reed` ×1; gather 500 ms → `material.reed` ×1 × 2;
  - `test.rock`: neither.
- Props:
  - `scn_000001`, the tree, with box (5..6, 3..4, 8..9);
  - `scn_000002`, the bush, with box (10..11, 3, 8..9);
  - `scn_000003`, the rock, with box (24..25, 3..4, 24..25);
  - `scn_000004`, a second bush out of reach, with box (24..25, 3, 8..9).

**Interfaces.** Consumes Tasks 2–3. Produces the Task 4 row.

- [ ] **Failing tests.**
  - `TestBundleValidatesScenery` rejects each of these:
    - a prop asset no kind covers;
    - an asset in two kinds;
    - `blocksWalking` different from the catalog's `blocksNavigation`;
    - prop IDs that are missing, duplicated or not ascending;
    - a `clear` or `gather` duration above its action's `maxDurationMillis`.

    It accepts the island: 1,446 props and 13 kinds.
  - `TestClearMakesBlockingSceneryWalkable`: the tree's feet cells are not standable at first. Clearing `scn_000001` completes at T+10 with exactly three drafts, in order:
    1. `blocks_changed{cause: clear, changes: [], chunks: [], scenery: [{id: scn_000001, cleared: true, gathersLeft: 0}], water: {bodies: [], removed: []}}`;
    2. `inventory_changed block.log +2`;
    3. `completed`.

    Afterwards:
    - the box's feet cells are standable, and `Navigation().Route` crosses the box;
    - `indexUpdates` equals the pages of chunks overlapping the box extended 3 layers down;
    - the index equals a full rebuild with the overlay applied.
  - `TestGatherTakesOneUse`: gathering `scn_000002` twice yields +1 `material.reed` each time, and its scenery entries carry `gathersLeft` 1, then 0. A third gather is rejected with `depleted`.
  - `TestClearAndGatherRefusals`: the clear and gather rows of [Refusals](#refusals).
    - `clear_rock` targets `scn_000003`.
    - `clear_far` and `gather_far` target `scn_000004` from `ent_000001`.
    - `gather_entity` gives `targetEntityId: ent_000002`.
  - `TestYieldThatDoesNotFitChangesNothing` (review focus 2):
    - At admission: 15 full stacks plus `block.log` 31. Clearing the tree is rejected with `inventory_full`.
    - At completion: the clear is admitted with room, then the test fills slot 16. It ends `failed` with `inventory_full` at T+10.
    - In both cases the overlay, the navigation and the hash are unchanged, and no `blocks_changed` or `inventory_changed` is drafted.
  - `TestSceneryOverlayIsState`:
    - Clearing on a clone leaves the original's standability intact.
    - The hash differs from that of an uncleared state.
    - A checkpoint round trip keeps `cleared` and `gathersLeft`, with equal navigation.
    - `TestCloneIsIndependentAndCheap` stays below 256 KiB.
    - `BlockWorld(nil).Props` gives `cleared: true` for `scn_000001` and `gathersLeft: 1` after one gather, and is otherwise equal to the bundle props (I14).
  - `TestCheckpointRestoresInFlightClear`: checkpoint at T+4. Hashes are equal every tick to T+20.
  - Run `go test ./internal/world/ -run 'Scenery|Clear|Gather|Yield'`. **Expected:** FAIL.
- [ ] **Implement.**
  - `NewBundle` maps each prop to its kind and sorts out `propsByChunk`.
  - When a clear completes:
    - set `cleared`;
    - rebuild the `static` bits of each chunk the box touches, from the uncleared `blocksWalking` props in `propsByChunk`;
    - call `refreshIndexBox` once, with one copy of the page slice;
    - then draft `blocks_changed`, the inventory changes and `completed`.
  - A gather decrements `gathersLeft`; the overlay stores a value only once it differs from `uses`. Reach is measured with `boxInReach` to the nearest point of the prop's block box. `Activity.TargetPosition` is the prop's pivot.
- [ ] **Run** the focused tests and `make test`. **Expected:** PASS. Commit `world: scenery ids, clearing and gathering`.

### Task 5 · Dig and build every block, with every refusal

**Files.**
- Create `internal/world/edit.go`, `edit_test.go` and `reasons_test.go`.
- Modify `bundle.go`: every diggable `digMillis` is at most `dig.maxDurationMillis`, and every placeable one at most `build_block.maxDurationMillis`.
- Modify `work_test.go`:
  - a one-cell pool `wb_test` at (8, 2, 10), which replaces the stone, with `levelMm` 1500 and `volumeLiters` 125;
  - a wet dirt cell at (9, 2, 9);
  - the entity `ent_000030` (`test.crate`, 2 × 2, blocking) with box (6..7, 3, 5..6).

**Refusal cells**, as seen from `ent_000001`, whose position is (4.25, 1.5, 4.25):

| Kind | Subtest | Cell |
| - | - | - |
| `dig` | `outside` | (40, 2, 8) |
| `dig` | `out_of_reach` | (14, 2, 8) |
| `dig` | `air` | (9, 3, 7) |
| `dig` | `water` | (8, 2, 10) |
| `dig` | `bedrock` | (8, 0, 8) |
| `dig` | `beside_water` | (9, 2, 10) |
| `dig` | `under_creature` | (8, 2, 8) |
| `dig` | `under_entity` | (6, 2, 5) |
| `dig` | `under_scenery` | (10, 2, 8), under the bush |
| `dig` | `inventory_full` | (9, 2, 7), with 16 full stacks |
| `build_block` | `outside_bounds` | (0, 3, 8) |
| `build_block` | `above_cap` | (8, 9, 8) |
| `build_block` | `out_of_reach` | (14, 3, 8) |
| `build_block` | `stone` | (9, 2, 7) |
| `build_block` | `water` | (8, 2, 10) |
| `build_block` | `floating` | (9, 5, 7) |
| `build_block` | `own_body` | (8, 3, 8) |
| `build_block` | `other_creature` | (12, 3, 8) |
| `build_block` | `entity` | (7, 3, 6) |
| `build_block` | `scenery` | (5, 3, 8) |

**Interfaces.** Consumes Tasks 2–4. Produces the Task 5 row.

- [ ] **Failing tests.**
  - `TestDigCompletes`: `ent_000001` digs (9, 2, 7), which is stone. It takes 6,000 ms and completes at T+60.
    - The cell becomes air.
    - It emits exactly three drafts:
      1. `blocks_changed{cause: dig, changes: [{b: (9,2,7), from: "stone", to: "air", wet: false}], chunks: [{c: ChunkOf(9,2,7), fingerprint: <post-change>}], scenery: [], water: {[], []}}`;
      2. `inventory_changed block.stone +1`;
      3. `completed`.
    - `indexUpdates` is at most 2, and the index equals a full rebuild.
  - `TestDigClearsWetExplicitly`: digging the wet dirt cell (9, 2, 9) gives `{from: "dirt", to: "air", wet: false}`, and the chunk fingerprint equals the recomputed one, with the wet byte cleared.
  - `TestBuildBlockCompletes`: carrying one `block.stone`, `ent_000001` builds at (9, 3, 9). It takes 6,000 ms (the stone's `digMillis`, I7) and emits:
    1. `blocks_changed{cause: build, changes: [{b, from: "air", to: "stone", wet: false}], …}`;
    2. `inventory_changed block.stone −1 → 0`;
    3. `completed`.

    A walk of `ent_000002` planned through (9, 3, 9) replans around it.
  - `TestDigRefusals` and `TestBuildRefusals`: every row of [Refusals](#refusals) for `dig` and `build_block`, as named subtests. Each one is rejected with its code, emits only the rejected status draft, and leaves `Hash()` unchanged (review focus 3).
  - `TestEditFailsWhenTargetChangedBeforeCompletion`: both creatures dig (10, 2, 7) from tick T. The first completes at T+60. The second ends `failed` with `not_diggable` in the same tick, in ascending creature order, with no inventory change.
  - `TestEveryReasonCodeIsReachable`:
    - It iterates `ActionReasonCodeValues`. Every code maps to a named scenario in `reasonScenarios` that produces it; the scenarios reuse the refusal setups and today's move and lifecycle cases.
    - Only the three exempt codes may be missing, each with its reason as a comment.
    - A new enum value without a scenario fails the test.
  - `TestDeterminismWithEdits`: two runs with the same seed, two creatures and overlapping dig, build, clear, gather, craft and `move_to`. They produce an identical hash every tick and identical event JSON.
  - `TestCheckpointRestoreMidDigAndBuild`: checkpoint at T+30, then compare every tick to the end.
  - Run `go test ./internal/world/ -run 'Dig|Build|EditFails|EveryReason|WithEdits|MidDig'`. **Expected:** FAIL.
- [ ] **Implement the dig and build handlers** in the refusal order.
  - Completion writes with `setBlock`, which refreshes the index pages. Then `blocksChanged` reads the post-change fingerprints.
  - `wet` is read back from the volume after the write.
  - Body cells are the feet column from `Navigation.CellAt` plus three layers. Other entities use `entityBox`. Scenery uses `propsByChunk` of the cell's chunk; for support, of the chunk of the cell above.
- [ ] **Run** the focused tests and `make test`. **Expected:** PASS. Commit `world: dig and build blocks with every refusal`.

### Task 6 · Stamped revisions, `/blocks` scenery and stream order

**Files.**
- World: modify `internal/world/state.go` (`StampBlocks`); create `internal/world/stamp_test.go` (the `testSeq` helper).
- Runtime: modify `internal/runtime/runtime.go` (`commit`), `stream_test.go`, `blocks_checkpoint_test.go` and `internal/api/blocks` tests. Create `internal/runtime/staged_test.go` and `edits_test.go`.
- Fixtures: regenerate `contracts/v1/fixtures/valid/WorldEvent/blocks-changed-{dig,build}.json`.
- Docs: ADR 0012 (Revisions, Scenery, Fingerprint ruling) and `contracts/README.md`.

**Interfaces.** Consumes Tasks 4–5. Produces the Task 6 row.

- [ ] **Failing tests.**
  - `TestStampBlocks` (world):
    - After a dig draft, `StampBlocks(7, ev)` sets that chunk's revision to 7 and `BlocksRevision()` to 7.
    - A gather event with no chunks, `StampBlocks(9, ev)`, sets `BlocksRevision()` to 9 and leaves the chunk at 7. This pins review focus 4.
    - Calling `StampBlocks(9, …)` again is an error, because the seq is not above the current one. An out-of-range `c` is also an error.
    - `testSeq` assigns 1, 2, … to drafts in order and stamps every `blocks_changed`.
  - `TestStagedScenarioIsAdmissible`: with the staged island, both the dig at `stagedDig` and then the build of `block.stone` at `stagedBuild` are accepted. This is the guard for chain hop 1.
  - `TestCommittedEditsStampRevisions`:
    - The staged dig commits its `blocks_changed` at seq N. `BlockChunks([c])[0].Revision` is N, and `Snapshot().Blocks` is `{N, BlockWorld(nil).Fingerprint}`.
    - The build at seq M > N stamps the same way.
    - `ActionOutcome.EventSeqs` lists status events only (I13).
  - `TestEditTickPublishesEventsBeforeDelta` (`stream_test.go`): the dig's completing tick publishes, in order, `blocks_changed` (N), `inventory_changed` (N+1), `action_status_changed completed` (N+2), then one delta. Every frame validates, and the next heartbeat has `blocks.revision == N`.
  - `TestBlocksEndpointServesSceneryState` (`internal/api`): after a clear, `GET /v1/worlds/wld_island/blocks` validates as `BlockWorld`, and the cleared prop carries `cleared: true`.
  - `TestIslandEditsRestoreContinuity`: run the staged dig and then the build through `CommandScript`, once cold and once each from checkpoints taken mid-dig, between the two, mid-build and after. Every run has the same hash and stamped revisions every tick.
  - `TestStagedEditEventFixtures`: the staged run, with `Config.Now` returning Unix millis `1_796_637_600_000`, produces the two committed `WorldEvent` fixtures.
  - Run `go test ./internal/world/ ./internal/runtime/ ./internal/api/ -run 'Stamp|Staged|Committed|BeforeDelta|SceneryState|RestoreContinuity'`. **Expected:** FAIL.
- [ ] **Implement `StampBlocks`.** In `commit`, a status event goes to `RecordEvent`, and a `blocks_changed` goes to `s.StampBlocks(e.Seq, b)`. A stamping error fails the commit.
- [ ] **Pin the staged scenario.** A one-off search, not committed, applies this rule:
  - take the standable feet cell nearest the spawn cell (257, 18, 261), by distance and then volume index;
  - it must have, within 2.5 m, an exposed `stone` that dig admits;
  - and, within 2.5 m, an air cell other than the dug one and outside the body that `build_block` then admits;
  - and no gatherable scenery within 2.5 m, so the fallback's dig branch is the one taken.

  Write the results as literals: `stagedFeet`, `stagedDig` and `stagedBuild`. `stagedIsland` moves `ent_000001` to the centre of `stagedFeet` and keeps the seed inventory. Then run `SYMBIOS_WRITE_FIXTURES=1 go test ./internal/runtime/ -run TestStagedEditEventFixtures` and `make gen`.
- [ ] **Write the ADR 0012 ruling.**
  - Chunk and summary revisions are `blocks_changed` seqs, so `chunks[]` carries none.
  - Scenery state rides `blocks_changed` and `/blocks` props (I14).
  - The world fingerprint excludes scenery. **Cost:** a viewer that applied a scenery change wrongly, at the right revision, is not detected. Only missed events are caught, through `blocksRevision`. A reload restores the true state.
- [ ] **Run** `go test -race ./internal/world/ ./internal/runtime/ ./internal/api/` and `make test`. **Expected:** PASS. Commit `runtime: stamp block revisions with committed seqs; serve scenery state`.

### Task 7 · Observation projection and the observation fixture

**Files.** Create `internal/world/observe.go` and `observe_test.go`, and `internal/runtime/observe_test.go`. Modify `internal/runtime/runtime.go` (`Observe`). Create `contracts/v1/fixtures/valid/Observation/dig-and-build.json`, then run `make gen`.

**Interfaces.** Consumes Tasks 4–6. Produces the Task 7 row.

- [ ] **Failing tests.**
  - `TestObserveProjectsBlocksAndScenery` uses `workWorld`, with `ent_000001` carrying `block.stone` 2, `block.ore` 1 and `food.apple` 1.
    - `blocks` has `origin` (0, 0, 0), `blockMeters` 0.5, `cell` (8, 3, 8) and `placeable` `["block.stone"]`.
    - `nearby` holds every exposed solid whose centre is within 2.5 m, at most 64, sorted by distance and then volume index. The first entry is the support cell (8, 2, 8).
    - `nearest` holds one entry per diggable material within 18 m, sorted by slug.
    - `scenery` holds the uncleared props, nearest first, at most 16. `test.tree` is clearable and not gatherable; `test.bush` is both until it is depleted.
    - `self.inventory` equals the entity's.
    - `availableActions` is `[move_to, gather, craft, dig, build_block, clear]` in enum order. `move_to` targets the visible entity IDs; the others have `[]`.
    - `visibleEntities` excludes self. `recentEvents` and `knownPlaces` are `[]`.
    - `contracts.Encode` validates it.
  - `TestObserveCostIsBounded` (island, at the spawn, next to a quarry and on a cliff edge): `CellReads ≤ 1331` (the `nearby` scan's 11³ cube), `Pages ≤ 180` (6 × 6 × 5 chunk pages; the island is 32 × 5 × 32 chunks) and `Props ≤ len(props)`.
  - `TestObserveIsDeterministic`: equal states encode to identical bytes, including a state restored from a checkpoint.
  - `TestDigAndBuildObservationFixture` (runtime): for the staged island at tick 0, `r.Observe("ent_000001")` deep-equals the decoded committed fixture, `{b: stagedDig, material: "stone"}` is in `blocks.nearby`, and `blocks.nearest` has a `stone` entry. This is the guard for hop 2.
  - Run `go test ./internal/world/ ./internal/runtime/ -run 'Observe|ObservationFixture'`. **Expected:** FAIL.
- [ ] **Implement `observe`.**
  - `nearby` scans the 11³ cells around the feet cell.
  - `nearest` walks the standability pages of the chunks within ±36 blocks of x and z. It takes each feet cell's floor (y − 1) and keeps the nearest per diggable material within 18 m, ties broken by volume index.
  - `scenery` is a linear scan of the bundle props (at most 8,192), uncleared and with the pivot within 18 m, sorted by distance and then ID.
  - `visibleEntities`: within 18 m, at most `maxVisibleEntities`, ties broken by ID.
  - `label` is the entity's label, or else its `assetId`.
  - `(*Runtime).Observe` uses `r.env` with the current `TimeOfDay`, as `snapshot` does.
- [ ] **Write the fixture** with `SYMBIOS_WRITE_FIXTURES=1 go test ./internal/runtime/ -run TestDigAndBuildObservationFixture`, then run `make gen` so it lands in `ObservationFixtures["dig-and-build"]`. Run `make test`. **Expected:** PASS. Commit `world: project bounded observations with blocks and scenery`.

### Task 8 · Mind: prompts, fallback and the proposal fixture

**Files.**
- Modify `apps/mind/src/openai/prompt.ts` and `apps/mind/src/rule-based.ts`; create `apps/mind/src/blocks.ts`.
- Create `apps/mind/test/dig-build.test.ts`; modify `apps/mind/test/{rule-based,openai-provider}.test.ts` and `helpers.ts`.
- Create `contracts/v1/fixtures/valid/DecisionProposal/dig-and-build.json`, then run `make gen`.

**Interfaces.** Consumes Tasks 1 and 7. Produces the Task 8 row.

- [ ] **Failing tests.**
  - "INSTRUCTIONS name every draft kind": every `DraftActionKind` value occurs in `INSTRUCTIONS`.
  - "the budgeted fixture stays within its grant": `estimateInputTokens(INSTRUCTIONS, buildInput(budgeted()), strictDraftSchema()) <= 12_000`.
  - `dig-build.test.ts`, "a mocked model's dig-then-build draft becomes the committed proposal":
    - The request is `deliberation-with-budget` with `observation` set to `ObservationFixtures["dig-and-build"]` and `maxInputTokensPerAttempt: 24_000`. A comment states why: the `blocks` and `scenery` channels can push the island observation past the 12,000 default. The test asserts the estimate is at most 24,000.
    - `DIG` and `BUILD` are copied from `stagedDig` and `stagedBuild`. The test asserts that `DIG` is in `nearby` as `"stone"`; this is the guard for hop 3.
    - The `MockClient` returns `[dig DIG, build_block block.stone BUILD]`, with every other field null.
    - Assert:
      - one call, whose input contains `"nearby"`;
      - the result validates;
      - its actions equal `[{kind:"dig",cell:DIG},{kind:"build_block",itemType:"block.stone",cell:BUILD}]`;
      - it deep-equals `DecisionProposalFixtures["dig-and-build"]`.
  - `rule-based.test.ts`, each driving `RuleBasedMindProvider.decide`:
    1. "builds a carried placeable block beside itself": with needs satisfied and `placeable ["block.cobble"]`, the plan is `build_block` at the first of N, E, S, W at the feet layer that is not in `nearby` and whose cell below is in `nearby`.
    2. "gathers reachable gatherable scenery before digging": `gather` with the `sceneryId` of the nearest gatherable whose pivot is within 2.5 m.
    3. "digs the nearest reachable diggable block that is not its own support": the first `nearby` entry whose material appears in `nearest` and that is not (x, y−1, z) of `cell`.
    4. "clears reachable clearable scenery when nothing else is in reach".
    5. "moves toward the nearest material": `move_to {position: top-face centre of nearest[0].b, arriveWithinMeters: 2}`.
    6. "needs come first": a thirsty creature still takes the drink branch.
    7. "digs from the dig-and-build observation and builds once it carries stone": with needs satisfied, the plan digs a `nearby` cell that is not its own support. The same observation with `placeable ["block.stone"]` plans a `build_block`.
  - Run `pnpm --filter @symbios/mind test`. **Expected:** FAIL.
- [ ] **Prompt.** Replace the gather line and the `cell` line, and extend the first rule, with exactly this text:

  ```text
  - Use only action kinds listed in observation.availableActions, and only entity ids and scenery ids that appear in the observation.
    gather: sceneryId OR targetEntityId, optional maxQuantity. clear: sceneryId.
    dig: cell of a block from observation.blocks.nearby. build_block: itemType from observation.blocks.placeable, or a block an earlier action in this decision yields, and an empty cell beside a solid block, within reach.
    cell: absolute block indices {x, y, z}; a cell's centre in metres is blocks.origin + blocks.blockMeters × (cell + 0.5). blocks.cell is the cell you stand in.
  ```

- [ ] **Validation.** Neither `toAction` nor the result validation checks `itemType` against `blocks.placeable`; Go is the authority and refuses at admission. The fixture's build uses the stone that its own dig yields.
- [ ] **Fallback.** After the need branches, when needs are satisfied, try in order: build, gather, dig, clear, then move (I9). The idle `wait 5000` stays as the last resort.
- [ ] **Write the fixture** with `SYMBIOS_WRITE_FIXTURES=1 pnpm --filter @symbios/mind test`, then run `make gen`. Run `pnpm --filter @symbios/mind test`, `pnpm -r run typecheck` and `go test ./tests/contracts/`. **Expected:** PASS. Commit `mind: dig, build, clear and gather in prompts and the rule fallback`.

### Task 9 · Viewer: decode and apply `blocks_changed`

**Files.**
- Create `apps/web/src/scene/blocks/events.ts` and `events.test.ts`, and `scene/render/publication-gate.ts` and `publication-gate.test.ts`.
- Modify:
  - `scene/blocks/store.ts` and its test (delete `replaceChunks` and its tests);
  - `scene/blocks/ground.test.ts` (port its one `replaceChunks` use to `BlockStore.fromFull`);
  - `scene/blocks/sync.ts` and `sync.test.ts`;
  - `scene/blocks/test-authority.ts`;
  - `scene/stream/ws.ts`, `scene/fixtures/replay-session.ts` and their tests;
  - `scene/render/island-scene.ts`.

**Interfaces.** Consumes Tasks 1 and 6, including the `WorldEventFixtures` dig and build fixtures. Produces the Task 9 row.

- [ ] **Failing tests.**
  - `events.test.ts`:
    - "decodes blocks_changed into ordered writes": with the tiny rules, seq 12 and the change `{b, "stone"→"air", wet: false}`, chunk `{c: 3, fingerprint}` and scenery `{id, cleared: true}`, the result is a `BlockChange` with:
      - `cells [{pos: b, from: stoneIndex, to: 0}]`;
      - `wet [{pos: b, wet: false}]`;
      - `chunks [{i: 3, revision: 12, fingerprint}]`;
      - `bodies []` and `removedBodies []`;
      - `scenery [{id, cleared: true}]`.
    - "other payloads decode to undefined".
    - "an unknown material slug throws", which leads to a reload.
    - "applies the runtime's dig and build fixtures onto the island export" (review focus 3):
      - `BlockStore.fromFull(export)` takes the decoded dig and then the build, both verified by their chunk stamps.
      - `materialAt(dig.b) === 0`, and `materialAt(build.b)` is stone.
      - Replaying the dig throws `BlockMismatchError` and leaves the store unchanged.
  - `store.test.ts`:
    - "applyChange marks scenery cleared and reports changedScenery".
    - "a scenery write for an unknown id is a mismatch".
  - `sync.test.ts`:
    - The existing edit scenarios ride `Authority.event` through `changeOf: blocksChangedOf(rules)`, replacing the `simulation_state_changed` carrier.
    - "a missed clear is caught by the summary revision": a clear at seq 5 is dropped. The heartbeat (revision 5, same fingerprint) triggers a backfill, and the publication lists the ID in `changedScenery`.
    - "a reload restores cleared scenery from the download".
  - `publication-gate.test.ts` (B-M1):
    - "an edit chained on a rejected baseline is not admitted".
    - "the next baseline after a rejection is admitted".
    - "an edit whose previous is the accepted store is admitted and advances it".
  - `ws.test.ts` and `replay-session.test.ts`: "binds the blocks_changed decoder". A `blocks_changed` frame reaches the store as an `edit` publication.
  - Run `pnpm --filter @symbios/web exec vitest run src/scene/blocks src/scene/render/publication-gate.test.ts src/scene/stream src/scene/fixtures`. **Expected:** FAIL.
- [ ] **Implement.**
  - The decoder: slug to index by the rules' order; `c` to `i`; revision is `event.seq`; `wet` is explicit.
  - The store's scenery writes, updating props copy-on-write. `isCleared` reads them.
  - `changedScenery` on every publication. A baseline lists the cleared IDs; a reload lists the IDs whose `cleared` changed.
  - Bind `changeOf` in both `BlockSync` constructors.
  - `#apply` calls `gate.admit(pub)`. It ignores, and logs, an edit that is not admitted, then calls `accepted` or `rejected` according to the outcome.
  - Delete `replaceChunks` (A-M6).
- [ ] **Run** `pnpm --filter @symbios/web test` and `pnpm -r run typecheck`. **Expected:** PASS. Commit `web: apply blocks_changed edits and scenery clears to the verified store`.

### Task 10 · Viewer: draw edits per changed chunk; recorded edit streams

**Files.**
- Rendering: modify `scene/render/props.ts`, `props.test.ts`, `contact-shadows.ts` and its test, `fireflies.ts` and its test, and `island-scene.ts`.
- Recorded streams: modify `scene/fixtures/recorded-blocks.ts` and its test, `replay-session.ts` (`REPLAY_STREAMS`) and `contract-fixtures.test.ts` (`STREAMS`). Create `scene/tools/edit-streams.ts`, `scene/fixtures/edit-streams.test.ts`, and `contracts/v1/fixtures/streams/{dig-a-hole,build-a-wall}.jsonl` with their `expectations.json` entries.
- Capture: modify `scene/tools/capture.ts` (`--edit`) and `scene/README.md`.
- Generated output from `make gen`.

**Interfaces.** Consumes Task 9. Produces the Task 10 row.

- [ ] **Failing tests.**
  - `props.test.ts`:
    - "hide(ids) hides an instanced and a cloned prop by scenery id": two instanced props and one placeholder clone. Hiding one instanced prop and the clone gives `stats().hidden === 2`, and they are excluded from `visible` after `update`.
    - "props cleared in the download are built hidden".
  - `contact-shadows.test.ts`, "update re-lays only patches over changed chunks and drops a cleared prop's patches": the re-laid count equals the props in changed chunks, and every other patch is the same object.
  - `fireflies.test.ts`, "reground moves only fireflies over changed chunks".
  - `edit-streams.test.ts`, "the committed dig-a-hole and build-a-wall streams equal the generator's output", with both expectation entries present.
  - `contract-fixtures.test.ts`: for each new stream, the decoded `blocks_changed` events applied onto the export end at the final heartbeat's fingerprint. The revision equals the last `blocks_changed` seq.
  - `recorded-blocks.test.ts`, "serves the export at the cursor before the first recorded edit": a download requested after the edit's heartbeat has `eventCursor === firstEditSeq − 1`. A `BlockSync` on `build-a-wall` ends on the post-edit store with zero reloads.
  - Run `pnpm --filter @symbios/web exec vitest run src/scene/render src/scene/fixtures`. **Expected:** FAIL.
- [ ] **Implement.**
  - `PropField.hide` keeps a per-asset hidden mask for instances and sets `visible` on clones, through a scenery ID → (asset, local index | clone) map built in `buildProps`.
  - On an edit, `#apply` uses `contacts.update(ground, pub.store.props, pub.changedChunks)`, `fireflies.reground(ground, pub.changedChunks)` and `props.hide(<cleared ids in pub.changedScenery>)`. A baseline or reload keeps today's full `setGround` and `createFireflies`.
  - No clearable kind has a lit asset in plan 4, so the lamps stay as they are.
- [ ] **Generator.** Both streams reuse `island-walk` lines 1–2, the `hello` and the snapshot at `eventCursor` 41, so seqs start at 42. Each edit emits `blocks_changed` (actor `ent_000001`, `correlationId cmd_…`) and then `inventory_changed`. A final heartbeat carries the post-edit summary.
  - `dig-a-hole` digs four blocks: a 2 × 2 of exposed dry tops near the home bookmark, under no snapshot pose.
  - `build-a-wall` builds four cobble blocks, one in each chunk around the render-region corner nearest the home bookmark, on exposed dry tops.

  Run `node apps/web/src/scene/tools/edit-streams.ts --write`, then `make gen`.
- [ ] **Replay and capture.**
  - `RecordedBlocks` stamps its download with `min(newest summary cursor, firstEditSeq − 1)`, so the sync replays every recorded edit.
  - Add both streams to `REPLAY_STREAMS`.
  - `capture --edit` loads `?stream=build-a-wall&view=home`. It counts rAFs per `edit` publication until `terrain.pending === 0 && ground.store === pub.store`, and fails when any count exceeds `EDIT_FRAMES = 2`.
  - The stand-in sync and the direct `applyChange` are deleted (V3).
- [ ] **Run** `pnpm --filter @symbios/web test`, `pnpm --filter @symbios/web run fixtures:check` and `go test ./tests/contracts/` (`TestStreamFixtures`). **Expected:** PASS. Commit `web: draw edits per changed chunk; recorded dig and wall streams`.

### Task 11 · Gate: chain, conservation, smoke, live viewers, two frames

**Files.**
- Create `scripts/examples/dig-and-build.json`, `internal/world/conservation_test.go`, `internal/runtime/chain_test.go`, `cmd/runtime/script_island_test.go` and `assets/captures/block-world-4/README.md`.
- Modify `scripts/smoke.sh`, `apps/web/scripts/smoke-check.ts`, `apps/web/src/scene/tools/check-live-blocks.ts`, `AGENTS.md` (command table) and the roadmap.

**Interfaces.** Consumes every task.

- [ ] **Failing tests.**
  - `TestMaterialsAreConserved` (`workWorld`, two creatures). The script clears the tree, crafts `recipe.plank`, gathers the bush twice, digs stone three times, crafts `recipe.cobble` twice, builds cobble twice and plank three times. It also includes one refused build (missing item) and one contested dig that fails at completion. An accountant reading only the drafts asserts four things:
    1. For each item type, the sum of `delta` equals the end count minus the start count.
    2. Each `correlationId` balances:
       - a dig is m → air plus the yield of m;
       - a build is air → m plus −1 `block.m`;
       - a clear is the kind's `clear` yields;
       - a gather is the `gather` yields with `gathersLeft` −1;
       - a craft is outputs minus inputs.
    3. For each material, the change in cell count across the 32³ scan equals builds minus digs.
    4. Refused and failed commands drafted no effect.
  - `TestMockedMindDigsAndBuilds` (staged island):
    - Decode `DecisionProposal/dig-and-build.json`. Its actions are `[dig stagedDig, build_block block.stone stagedBuild]`; this is the guard for hop 4.
    - Wrap them as commands: issuer `mind`, `decisionRequestId = requestId`, IDs `cmd_00000000000000000000000101` and `…0102`. Feed them to a `CommandScript`, subscribe, and tick at most 300 times.
    - Assert:
      - both are `completed`;
      - `stagedDig` is air and `stagedBuild` is stone;
      - the inventory equals the start;
      - the world fingerprint differs from the start;
      - every event and frame validates;
      - per command, the seqs order `blocks_changed` < `inventory_changed` < `completed`;
      - each chunk revision equals its `blocks_changed` seq;
      - `Snapshot().Blocks` is `{build seq, BlockWorld(nil).Fingerprint}`.
  - `TestDigAndBuildScriptCompletes` (`cmd/runtime`): load the script through `loadCommands` and run it on the island data for at most 20,000 ticks. Every command is `completed`, and the `blocks_changed` count by cause is at least dig 1, gather 2, clear 1 and build 4.
  - Run `go test ./internal/world/ ./internal/runtime/ ./cmd/runtime/ -run 'Conserved|MockedMind|DigAndBuildScript'`. **Expected:** FAIL.
- [ ] **Write the script.** `scripts/examples/dig-and-build.json` has issuer `test_script` and starts with the `walk-to-oak` command, unchanged as `cmd_…01`. Then:
  1. `move_to` beside the `scenery.quarry` with the lower ID;
  2. `gather` it ×2;
  3. `dig` one exposed `stone` in reach;
  4. `craft recipe.cobble` ×3;
  5. `move_to` the nearest `scenery.tree_small`;
  6. `clear` it;
  7. `craft recipe.plank`;
  8. `build_block` a 2 × 2 wall: two cobble on the ground row, then two plank above them.

  Pin the coordinates by running `TestDigAndBuildScriptCompletes`.
- [ ] **Smoke.** `scripts/smoke.sh` uses `dig-and-build.json`. `smoke-check.ts` keeps the oak-walk check and adds:
  - every script command reaches `completed` within 120 s of wall time, at the existing `SYMBIOS_TIME_SCALE=10`;
  - the `blocks_changed` counts by cause, as above;
  - the cleared tree has `cleared: true` in `/blocks`;
  - `snapshot.blocks.revision` equals the last `blocks_changed` seq;
  - the `/blocks` fingerprint equals the snapshot's.
- [ ] **Live check.** `check-live-blocks.ts` launches its runtime with `SYMBIOS_COMMAND_FILE=scripts/examples/dig-and-build.json` and `SYMBIOS_TIME_SCALE=4`, and opens two contexts. It asserts:
  - each viewer's baseline `eventCursor` is below the first `blocks_changed` seq, or the check fails and says so;
  - after the script and one heartbeat, each viewer matches the snapshot on epoch, store fingerprint and block revision;
  - cleared IDs equal those in `/blocks`, and `PropField.stats().hidden` equals the cleared count;
  - zero reloads after the baseline;
  - the existing restart convergence still holds.
- [ ] **Run the proofs on this machine** (an Apple M1 Max; the M2 host is not reachable, so say "not established on the M2"). Run `pnpm --dir apps/web exec node src/scene/tools/check-live-blocks.ts` and `pnpm --dir apps/web run capture -- --edit`. Record in `assets/captures/block-world-4/README.md`:
  - the frames per edit, all at most 2;
  - the publish and mesh time per edit;
  - the live check's output and any console errors.
- [ ] **Docs.**
  - `AGENTS.md` gains a row: "Dig and build on the island", `SYMBIOS_COMMAND_FILE=scripts/examples/dig-and-build.json go run ./cmd/runtime`.
  - The roadmap gains carry-overs:
    - Plan 5: remove `holds_back_water` and allow building into water.
    - Plan 6: keep scenery IDs across the re-export, keyed by `(assetId, x, z)`, never reused (I11).
    - Wave 1D scheduler: fill `recentEvents` and `knownPlaces`, and show recipes to the mind.
    - Next major bump: delete `CreatureBody.carryCapacity` (I1).
- [ ] **Run** `make ci`, `pnpm --filter @symbios/web build`, `pnpm --filter @symbios/web run assets:check` and `pnpm --filter @symbios/web run fixtures:check`. **Expected:** PASS, with the Postgres tests reported as skipped. Commit `gate: plan 4 digs, builds and agrees end to end`.
