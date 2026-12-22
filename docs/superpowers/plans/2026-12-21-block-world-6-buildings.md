# Block-world plan 6 · Buildings and nature · Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the cabin entity with a block-built cottage the creature lives in and can change, turn the ruins and large rocks into ordinary blocks, and add craftable, climbable ladders and a `pick_up` action, all styled from the voxel-look study.

**Architecture:** Templates are TypeScript modules beside the island terrain source. The export stamps them into the chunks and drops the converted props and the cabin. The Go kernel gains one action (`pick_up`), one object property (`climbable`) and ladder standing in its per-call navigation overlay. The viewer draws world-anchored brushes, nine-grid edges and a level-slice cutaway, none of which is world state.

**Tech Stack:** Go 1.x kernel (`internal/world`), JSON Schema contracts (`contracts/v1`, `make gen`), TypeScript (Node, vitest, three.js) for the asset pipeline and viewer, World Lab (`cmd/worldlab`).

**Spec:** [`docs/superpowers/specs/2026-12-21-block-world-6-buildings-design.md`](../specs/2026-12-21-block-world-6-buildings-design.md). Read its section "Found while planning", which this plan follows.

**Where:** a dedicated worktree `.claude/worktrees/block-world-6` on branch `block-world-6` from `main`. Copy `.env*` per the global CLAUDE.md. Commit per step, push the branch after every commit, no PR. Merge to `main` only with Jérôme's approval.

## Global Constraints

- Block = 0.5 m. A creature stands with four blocks of headroom and steps at most one block up or down (`internal/world/blocknav.go`).
- Doorway at least 4 blocks high and 1 block wide. Door height ÷ creature height in **1.2–1.4**, which gives a door of 5–5.75 blocks, a doorway gap of 6 blocks, and walls of at least 7 blocks plus a top plate.
- Fixtures, furniture and ladders are fine voxels at 1/16 m. Terrain and buildings are blocks.
- Wall brushes 8 × 7, roof brushes 6 × 3, stepped slopes. A building pattern has **2–4 colours**, repeats every **3–8 blocks**, and is anchored to world coordinates. The light and dark ends of every building ramp differ in hue.
- Colours come from the study's `analysis/palette.json` ramps; proportions from `analysis/proportions.csv` and `BRIEF.md`. Nothing from the study's `models/` or `source/qb/` is shipped, traced or reskinned. All assets are original, with no franchise names.
- Contracts change in place (ADR 0012). Protocol **9.3.0 → 9.4.0**, pinned by `worlds/{island,fieldlab,seasonlab}/manifest.json`. Actions law **8 → 9**, navigation rules `symbios-navigation-v2` → **`-v3`**. Checkpoint stays **19** unless a task proves it must move.
- A fresh store is needed. No migration and no fallback readers. The cabin entity and the converted props are deleted.
- Determinism: fixed step, `world.Rand` only, ascending entity-ID iteration, explicit inputs. Every new system gets a determinism test. Existing law outcomes change only where the new island causes it.
- Flora density stays as ADR 0015 set it.
- No live OpenAI calls. Use pnpm, not aube. Without `SYMBIOS_TEST_DATABASE_URL`, Postgres tests are reported as **skipped**. Only a zero exit counts, and a failed criterion is reported, not loosened.
- Performance (gate 8) is measured on this machine, labelled so, and is not blocking. A regression worse than 20% is flagged to Jérôme.

## Review Focus

1. **Ladder runs across a chunk boundary.** A ladder run that crosses a 16-block chunk boundary vertically, or stands in a chunk whose standing page is nil, stands and climbs exactly like any other run (Task 3).
2. **A ladder cell under a ceiling.** A ladder cell without four blocks of headroom, for example under an eave, is not a standing position. Routes never end a climb inside a ceiling (Task 3).
3. **Unsupported or occupied ladder cells.** The following are all refused, so no checkpoint can hold an unsupported ladder:
   - digging the block a ladder is mounted on (`would_unsupport`);
   - picking up a ladder with another ladder or a creature above it (`would_unsupport`, `in_use`);
   - building into a ladder cell or into a climbing creature's cells (`placement_blocked`). (Task 3)
4. **Entity IDs after picking up an opening object.** If the creature picks up an opening object (bed, table) and then places several objects, no entity ID is ever issued twice in that world (Task 2).
5. **Scenery IDs across a re-export.** Re-exporting after a source edit that moves or removes one prop leaves every other scenery ID unchanged, and the removed ID is never issued again (Task 5).

## Fixed decisions (the implementer cannot make these alone)

- **`pick_up`:**
  - Kind `pick_up`, target `entity`, params `PickUpParams{kind: "pick_up", targetEntityId}`. Duration `pickUpMillis = 3000`.
  - Manifest definition: `maxDurationMillis` 30000, interruptible, exclusive, `rangeMeters` 2. Reach is measured to the nearest point of the object's box, as `rest` measures it.
  - Refusals:

    | Code | When |
    | - | - |
    | `unknown_target` | the target is not visible |
    | `not_pickable` (new) | the target is not a placed object |
    | `target_out_of_range` | the object is out of reach |
    | `inventory_full` | there is no room for the item |
    | `job_pending` (new) | a station holds a running or ready job |
    | `in_use` (new) | a creature rests or sleeps on the object, a craft cursor reserves it, or a creature stands on the ladder or on any ladder above it in the run |
    | `would_unsupport` | another ladder rests on the ladder |

  - Completion credits one `placedItemType` and calls `State.Remove`. It emits `entity_removed{entityId, reason: "picked_up"}` (new `EntityRemovalReason`), then `inventory_changed`.
  - If the removed ordinal is above `nextEntity`, `nextEntity` becomes that ordinal.
- **Ladders:**
  - `ObjectRule.climbable` (optional boolean). A climbable object must have a non-blocking asset whose box is exactly 1 × 1 × 1 block, or the bundle is refused.
  - Mount cell: the neighbour behind the ladder. At rotation 0 it is `(x, y, z−1)`; other rotations follow `constructionTransform`'s quarter-turn convention.
  - Support: the mount cell is solid, and the cell below is solid or holds a climbable placed object. Otherwise the placement is refused with `no_support`.
  - Every ladder cell with four clear body cells is a standing position.
  - A goal on a ladder column is an exact cell: a `move_to` whose goal cell is a ladder cell is reached only at that cell, not within the usual ±1 m.
  - Placement sight for a climbable object: the ladder cell and the mount block's face toward it must be visible, and the support-face check below the base is skipped. The ladder cell may lie inside the placing creature's body.
  - Vertical edges join stacked ladder cells at cost 2. On a pure vertical segment the walker moves along Y at walking speed with Y interpolated, and route length adds that vertical distance. Y snaps only when the destination is not a ladder cell. Every non-ladder walk is unchanged, and `oakWalkDigest` is the guard.
- **Ladder recipe:** `recipe.ladder`, a hand recipe: 2 `block.plank` + 1 `material.rope` → 4 `furniture.ladder`, `durationMillis` 4000.
- **New objects:**

  | Object | Kind | Affordances | Blocking | Notes |
  | - | - | - | - | - |
  | `furniture.ladder` | furniture | `inspect` | no | climbable |
  | `furniture.door` | furniture | `inspect` | no | no recipe; its doorway is 2 blocks wide (the creature's footprint) and 6 high |
  | `furniture.bed` | furniture | `inspect`, `sleep`, `rest` | yes | |
  | `furniture.table` | furniture | `inspect` | yes | |
  | `furniture.lantern` | prop | `inspect` | yes | `lightPermille` 300, `lightRadiusMm` 3000, like the torch |

  - Footprints equal `ceil(voxel bounds / 0.5 m)` per axis.
  - Only the ladder has a recipe.
- **Opening objects** are numbered from `ent_000032` upward in this fixed order:
  1. the door;
  2. the windows, sorted by x, then z;
  3. the bed;
  4. the table;
  5. the lantern.

  A Go helper builds them with the kernel's own placement shape.
- **Build pipeline:**
  1. `island.terrain.ts` keeps every clearance and `taken` registration of the old ruins, boulders and sea stacks, and emits a `Stamp` for each in place of the prop. Each template module holds its old asset's footprint.
  2. `convertIsland(terrain, manifest, seed, stamps)` stamps template cells after the columns phase and before the water phases.
  3. `tools/island-sync.ts` writes one `manifest.geology.protected` box per converted-prop stamp (ruins, boulders and sea stacks), spanning bedrock to the stamp's top. `applyGeology` then leaves those columns alone, as the old props did. *(Amended 21 December during Task 8: the old ruin props protected their whole footprints too, and 112 ruin footprint columns hold no template cell. The stamper also leaves out any template cell that would cover the open face of ground outside its box, so vein exposure outside the boxes is unchanged.)*
- **Deleted (Jérôme, 21 December):**
  - `structure.cabin.small` and `prop.{ruin_wall,watchtower_ruin,ruined_arch,stone_altar,boulder,sea_stack}`: sources, GLBs and catalog entries;
  - their manifest scenery entries (the `scenery.boulder` kind goes);
  - the viewer's per-asset cutaway (`hints.cutaway`, `setCutaway`, `blocksCottage`, `interior`);
  - the `cover` case's shelter entity. *(Corrected 22 December: only its cabin asset goes. The entity is what the case's `entity_cover` criterion tests, so it stays, with the asset `furniture.table`.)*

  The `structure` entity kind stays.
- **Order around the look:** Jérôme sees the cottage (Task 13) before the workshop re-scout and the long gates. His approval freezes the bundle.
- **Templates:**
  - The ruins use `cut_stone`, `stone_wall` and `cobble`. The rocks use `stone`.
  - The cottage's materials are the builder's call among the existing building materials. A new material only if a part cannot be drawn otherwise, and it is flagged.
- **Home trip:**
  - World Lab family `workshop` (no new `LabFamily`), case `home`, arm `single`, seed 20261207. Its scouted commands are frozen in `docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl`.
  - It is one row of the full suite, which makes the suite 177 runs.

---

## Phase A · Baseline and assets

### Task 0: Gate 8 baselines from `main`

**Files:**
- Modify: `apps/web/src/scene/tools/soak.ts`. Add `--minutes N` (default 30) and a first record with `coldLoadMs`, the time from `page.goto` to the creature's first frame.
- Create: `docs/superpowers/evidence/2026-12-21-plan6/perf-main.md`

- [ ] **Step 1:** Record the Go baselines on the branch tip, which equals `main` `4d231fe` plus this tool edit:
  ```sh
  go test -run '^$' -bench 'IdleTick|Admission' -count 6 ./internal/runtime > docs/superpowers/evidence/2026-12-21-plan6/perf-main-runtime.txt
  go test -run '^$' -bench 'IslandIndexBuild|RouteSpawnToOak|NavigationSnapshot|ObserveSight|IslandLiquidStep' -count 6 ./internal/world > docs/superpowers/evidence/2026-12-21-plan6/perf-main-world.txt
  ```
- [ ] **Step 2:** Measure headless ticks per second: `time go run ./cmd/worldlab vegetation -case island -seed 20261207 -ticks 864000 -out <new dir>`. Report ticks divided by wall time.
- [ ] **Step 3:** Run the dev server (`pnpm --filter @symbios/web dev`), then `node apps/web/src/scene/tools/soak.ts http://127.0.0.1:5173/ --minutes 5`. Keep `coldLoadMs` and the per-minute frame and GPU fields that `scene.metrics.snapshot` exposes.
- [ ] **Step 4:** Write `perf-main.md`: machine (`sysctl -n machdep.cpu.brand_string hw.memsize`), commit, every command and the raw results. Commit and push.

### Task 1: Study ramps and the new voxel assets

**Files:**
- Create:
  - `assets/source/blocks/study-ramps.json`: the building (wood, clay, stone) and rock ramps copied verbatim from the study's `analysis/palette.json`, with `source` (the study path), `copied` (the date) and `sha256` of the study file.
  - `assets/source/props/furniture.{ladder,door,bed,table,lantern}.asset.ts`.
- Modify:
  - `assets/source/palette.json`: append the study colours as `study_<ramp>_<n>` and bump `version` to 5. Existing indices must not move.
  - `assets/source/water/water.pond.small.asset.ts`: give the `lily_pads` part `hints: { float: true }`.
  - `apps/web/src/scene/voxel/asset.ts`: add `float?: true` to `PartDef.hints`.
  - `apps/web/src/scene/pipeline/island-authoring.ts:170-178`: stations must block navigation; other workshop objects follow their asset.
  - Regenerate `assets/runtime/manifest.json` and the GLBs.
- Test: `apps/web/src/scene/pipeline/furniture-assets.test.ts`

**Interfaces:**
- Produces: asset IDs `furniture.ladder`, `furniture.door`, `furniture.bed`, `furniture.table`, `furniture.lantern` in the catalog, and palette names `study_*`. Ladder voxels lie inside one 0.5 m cube with the rails against its back (−Z) face. The door is walk-through (`blocksNavigation: false`), and so is the ladder.

- [ ] **Step 1: Write the failing test**
  ```ts
  const NEW = ["furniture.ladder", "furniture.door", "furniture.bed", "furniture.table", "furniture.lantern", "furniture.window"];
  it("derives each new object's footprint from its voxel bounds", () => {
    for (const id of NEW) { const a = asset(id); expect(a.footprint).toEqual({ width: Math.ceil(extentX(a) / 0.5), depth: Math.ceil(extentZ(a) / 0.5) }); }
  });
  it("keeps the door between 1.2 and 1.4 creature heights", () => {
    const r = height(asset("furniture.door")) / height(asset("creature.prototype"));
    expect(r).toBeGreaterThanOrEqual(1.2); expect(r).toBeLessThanOrEqual(1.4);
  });
  it("fits a ladder in one block, walk-through", () => {
    const a = asset("furniture.ladder"); expect([extentX(a), height(a), extentZ(a)].every(v => v <= 0.5)).toBe(true); expect(a.blocksNavigation).toBe(false);
  });
  it("colours new objects only from study ramps", () => { for (const id of NEW.slice(0, 5)) expect(colourNames(id).every(n => n.startsWith("study_") || FLAME.has(n))).toBe(true); });
  it("copies the study ramps verbatim", () => { /* every study_* palette hex equals study-ramps.json */ });
  ```
  `FLAME` lists the lantern's emissive flame colours by name; keep it to those.
- [ ] **Step 2:** Run `pnpm --filter @symbios/web exec vitest run src/scene/pipeline/furniture-assets.test.ts`. Expected: FAIL (assets missing).
- [ ] **Step 3:** Build the five assets in the project's voxel kit (`assets/source/lib/kit.ts`) from the study's proportions. The door is 5–5.75 blocks tall; the bed, table and lantern are sized against the creature. Set footprints from the bounds. Edit the palette, the pond and the authoring rule.
- [ ] **Step 4:** Run `pnpm --filter @symbios/web run assets` then `assets:check`, the new test, `pnpm --filter @symbios/web test` and `go test ./internal/blocks ./tests/contracts`. Expected: PASS. If a catalog-hash pin moves, re-pin it and list it in the commit message.
- [ ] **Step 5:** Commit "Plan 6: study ramps, ladder, door, bed, table and lantern assets" and push.

## Phase B · Kernel

### Task 2: The `pick_up` action and protocol 9.4.0

**Files:**
- Contracts:
  - `contracts/v1/action-definition.schema.json` (`ActionKind`), `decision-draft.schema.json` (`DraftActionKind`);
  - `action-command.schema.json` (`PickUpParams`, `ActionParams` oneOf);
  - `action-outcome.schema.json` (`not_pickable`, `in_use`, `job_pending`);
  - `world-event.schema.json` (`EntityRemovalReason` `picked_up`);
  - `contracts/v1/VERSION` → 9.4.0, and `openapi/{mind,observer}.openapi.json` `info.version`.
- Fixtures: `valid/ActionCommand/pick-up.json`, `invalid/ActionCommand/pick-up-without-target.json`, `valid/WorldEvent/entity-removed-picked-up.json`, and the roughly 27 fixtures that carry `protocolVersion`.
- World data: `worlds/{island,fieldlab,seasonlab}/manifest.json` (`protocolVersion`) and the island `pick_up` definition. Copy it byte for byte to `contracts/v1/fixtures/valid/WorldManifest/island.json`.
- Kernel:
  - Create `internal/world/pick_up.go` and `internal/world/pick_up_test.go`.
  - Modify `actions.go` (`handler()`, `stepTimed` target chain, `validateActionStatus`, Spec `Version` 9, `Emits` adds `entity_removed`), `tools.go` (`validateTiming`), `copies.go`, `observe.go` (`availableActions`), `state.go` (counter rule), `reasons_test.go`.
- Pins: `kernel_test.go`, `internal/runtime/systems_test.go`, `internal/runtime/vegetation_restart_test.go`, `checkpoint_test.go`, the protocol pins in `tests/contracts/*_test.go` and `packages/contracts/test/*.test.ts`.
- Mind and viewer (mechanical only): `apps/mind/src/openai/draft.ts` (`toAction` case), `apps/mind/src/openai/prompt.ts` (the word `pick_up`), `apps/web/src/scene/render/creature.ts` (`clipForActivity` reuses the `place` clip).
- Docs: `docs/wiki/actions.md`, `contracts/README.md`, `AGENTS.md` (versions line), `docs/running.md`, `docs/architecture.md`, `docs/wiki/architecture.md`.

**Interfaces:**
- Produces:
  - `func (s *State) pickUpRefusal(actor c.EntityID, e *c.Entity) c.ActionReasonCode`: the shared check. Task 3 extends it for ladders.
  - `pickUpMillis = 3000`.
  - Generated `c.PickUpParams`, `c.ActionKindPickUp`, `c.ActionReasonCodeNotPickable` / `InUse` / `JobPending`, `c.EntityRemovalReasonPickedUp`.

- [ ] **Step 1: Write the failing tests** in `pick_up_test.go`, on the island bundle with objects placed through `place`:
  - `TestPickUpReturnsEachObject`: stool, window, torch, candle and workbench (no job) are each picked up, and then the floor cell under each is dug.
    - Asserts one `entity_removed` with reason `picked_up`, then `inventory_changed` +1 of the `placedItemType`.
    - The entity is gone from observation, and `dig` of the base's support cell completes.
  - `TestPickUpRefusals`, table-driven, one row per code:

    | Code | Setup |
    | - | - |
    | `unknown_target` | an object behind a wall |
    | `not_pickable` | the oak, the pond, the creature |
    | `target_out_of_range` | an object 3 m away |
    | `inventory_full` | 16 filled slots |
    | `job_pending` | a running kiln, and a ready kiln |
    | `in_use` | a second creature (added as `workshop_observe_test.go` adds one) resting on the stool, and a workbench reserved by that creature's accepted craft |

    Each row asserts admission refuses with that code and `State.Remove` is never called.
  - `TestPickUpNeverReissuesIDs`: insert an opening-style stool at `ent_000040`, pick it up, then place two stools. Their IDs are `ent_000041` and `ent_000042`.
  - `TestPickUpReplaceElsewhere`: a picked-up window is placed again and gets a new ID.
  - `TestPickUpDeterministic`: two runs give equal state hashes. A checkpoint taken mid-action restores, and the hash at the end matches.
- [ ] **Step 2:** Run `go test -count=1 -run 'TestPickUp' ./internal/world`. Expected: FAIL (kind unknown).
- [ ] **Step 3:** Edit the schemas, then run `make gen`.
- [ ] **Step 4:** Implement `pick_up.go` (`admitPickUp`, `completePickUp`, `pickUpTarget`, `pickUpRefusal`) on the `place` handler pattern.
  - `pickUpRefusal` refuses everything `State.Remove` refuses for a placed object, before `Remove` is called.
  - Completion re-runs admission, credits the item, removes the entity, applies the counter rule and emits the events.
  - Add `reasonScenarios` rows for the three new codes.
- [ ] **Step 5:** Add the manifest definition and the version bumps. Make the mind and viewer mechanical edits.
- [ ] **Step 6:** Run `make check-gen && go test ./... && pnpm -r run typecheck && pnpm -r run test`. Expected: PASS, with Postgres skipped. Re-pin the version, `Emits` and schedule pins, and list each.
- [ ] **Step 7:** Commit "Plan 6: pick_up action, protocol 9.4.0" and push.

### Task 3: Ladders

**Files:**
- Contracts: `contracts/v1/workshop.schema.json` (`ObjectRule.climbable`), then `make gen`.
- World data: island manifest item `furniture.ladder` (an `ItemRule` copied from `furniture.stool`), its object row with `climbable: true`, and `recipe.ladder`. Copy the manifest to the fixture.
- Kernel:
  - Create `internal/world/ladder.go` and `internal/world/ladder_test.go`.
  - `workshop_rules.go` (`compileObjects` validates climbable);
  - `place.go`:
    - `placementSpace` takes the ladder support rule for climbable objects;
    - `checkObstacles` lets non-blocking objects overlap creature bodies;
    - export `func (b *Bundle) PlacedObject(id c.EntityID, p c.PlaceParams) (c.Entity, error)`;
  - `blocknav.go` (ladder overlay in `Navigation()`, `Ladder`, vertical edges in `neighbour` / `routeToAny`, `ContactHeight`/`Centre` on ladder cells);
  - `walk_path.go` (`advanceWalk`, `planWalk`), `movement.go` (`plan` length, `stepMove` finish), `edit.go` (`wouldUnsupport` covers mount blocks), `pick_up.go` (ladder refusals), `bundle.go` (`NavigationRulesVersion` v3).
- Tests:
  - `internal/world/workshop_island_test.go`:
    - `TestW6IslandPlacements` covers blocking objects only;
    - add the ladder price to `islandPrices()`;
    - `auditIslandUses` stays unchanged here.
  - `internal/runtime/worlddata_test.go` (navigation version pin).

**Interfaces:**
- Consumes: `pickUpRefusal` (Task 2).
- Produces:
  - `func (n *Navigation) Ladder(p Cell) bool`;
  - `func ladderMount(cell Cell, r c.QuarterTurn) Cell`;
  - `func (b *Bundle) PlacedObject(id c.EntityID, p c.PlaceParams) (c.Entity, error)` (used by Task 8's helper);
  - item `furniture.ladder` and recipe `recipe.ladder`.

- [ ] **Step 1: Write the failing tests** in `ladder_test.go`. Each scenario ends by round-tripping a checkpoint and comparing hashes.
  - `TestLadderPlacementSupport`: against a 12-block stone wall,
    - a ladder on the ground beside the wall is admitted;
    - one with no wall behind (open air) gets `no_support`;
    - one with an empty cell below (broken run) gets `no_support`;
    - a stack of 6 is admitted.
  - `TestLadderClimbAndStop`: `move_to` the 4th ladder cell completes there.
    - Position Y equals that cell's base.
    - Elapsed ticks equal (horizontal + 1.5 m vertical) ÷ 1.2 m/s, rounded up to whole ticks.
  - `TestLadderPlaceAboveItself`: from the top ladder cell, `place` `furniture.ladder` at the cell above is admitted (it overlaps the creature's body), then climbs on.
  - `TestLadderStepOff`: from the top cell onto the wall top, at the bottom onto the ground, and from a middle cell sideways onto a ledge one block up.
  - `TestLadderDigAndBuildFrom`: from a middle cell, `dig` and `build_block` of a wall block within 2.5 m complete.
    - Digging the ladder's own mount block gets `would_unsupport`.
    - Building into the ladder cell above, or into the creature's head cell, gets `placement_blocked`.
  - `TestLadderInterruptedClimb`: cancel `move_to` mid-climb. The creature stays on the run; a checkpoint restores; the next `move_to` starts from there and completes.
  - `TestLadderAcrossChunkBoundary`: a run from y 30 to y 35 crosses the 32 boundary, including a chunk with a nil page. The climb completes.
  - `TestLadderCeiling`: a run under an overhang. The cell without four clear body cells is not standable, and the route stops below it.
  - `TestLadderPickUp`: with a ladder above, `would_unsupport`; the creature on it or above it, `in_use`; the top ladder with nobody on the run is picked up.
  - `TestLadderDeterministic`: a two-run hash match.
  - `TestWalkingWithoutLaddersUnchanged`: `oakWalkDigest` and `BenchmarkRouteSpawnToOak`'s route are unchanged.
- [ ] **Step 2:** Run `go test -count=1 -run 'TestLadder|TestWalkingWithoutLadders' ./internal/world`. Expected: FAIL.
- [ ] **Step 3:** Implement the schema field and `compileObjects`, the support rule, the scoped obstacle exemption and the mount-block dig refusal.
- [ ] **Step 4:** Implement the navigation overlay.
  - `Navigation()` marks every ladder cell that has four clear body cells as standable.
  - Recompute `prefix`/`count` for the pages it touches, and allocate a page when the chunk's page is nil.
  - Add vertical edges (cost 2) between stacked ladder cells.
- [ ] **Step 5:** Implement vertical walking per the Fixed decisions. Then add the ladder refusals to `pickUpRefusal`.
- [ ] **Step 6:** Add the manifest rows, the recipe and the price pin. Then run `make check-gen && go test ./... && pnpm -r run test`. Expected: PASS.
- [ ] **Step 7:** Run `go test -run '^$' -bench 'NavigationSnapshot|RouteSpawnToOak' -count 6 ./internal/world` and note the result against Task 0. Commit "Plan 6: climbable ladders" and push.

## Phase C · Templates and the island export

### Task 4: Split `convertIsland` and test its merge branches

**Files:**
- Modify: `apps/web/src/scene/pipeline/island-blocks.ts`. `convertIsland` keeps its signature and calls exported phases, in order: `buildColumns`, `mergeBodies`, `fallsAndVolumes`, `settleAtRest`, `floodRegions`, `markWet`, `encodeChunks`, `emitProps`.
- Test: `apps/web/src/scene/pipeline/island-blocks.test.ts`, on synthetic `TerrainData` in the style of its "two bodies touching" case.

- [ ] **Step 1: Write the failing tests:**
  - `"the sea absorbs a body at sea level"`: the merged group takes the sea's id and kind (the `g.id = b.id` arm).
  - `"a later, smaller id survives a same-level merge"`: the `names()` same-kind arm.
  - `"a merged spring promotes the group's kind"`: the kind promotion arm.
- [ ] **Step 2:** Run `pnpm --filter @symbios/web exec vitest run src/scene/pipeline/island-blocks.test.ts`. Expected: FAIL (phases not exported).
- [ ] **Step 3:** Split along the existing commented phases, with no behaviour change.
- [ ] **Step 4:** Run the tests, then `pnpm --filter @symbios/web run assets:check`. Expected: PASS, and the export is byte-identical.
- [ ] **Step 5:** Commit "Plan 6: split convertIsland, test its merge branches" and push.

### Task 5: Stable scenery IDs

**Files:**
- Create:
  - `apps/web/src/scene/pipeline/scenery-ids.ts`;
  - `assets/source/terrain/scenery-ids.json`, the ledger: `{ "next": 1364, "ids": { "<assetId>@<x>,<z>": 1, … } }`, bootstrapped from the committed export. x and z are the exported 1/16 m positions.
- Modify:
  - `island-blocks.ts` (`emitProps` takes IDs from the ledger and sorts props by ID);
  - `build-assets.ts`: write the ledger in write mode, and fail under `--check` if it would change.
- Test: `apps/web/src/scene/pipeline/scenery-ids.test.ts`

**Interfaces:**
- Produces: `assignSceneryIds(props: readonly PropKey[], ledger: SceneryLedger): { ids: string[]; ledger: SceneryLedger }`, where `PropKey = { assetId: string; x: number; z: number }`.
  - A known key keeps its number.
  - A new key takes `next`, and `next` increments.
  - A key that is no longer present stays in the ledger, retired.
  - Duplicate keys throw.

- [ ] **Step 1: Write the failing tests:**
  - `"keeps every other id when one prop moves or is removed"`;
  - `"numbers a new prop above every id ever issued"`;
  - `"never reissues a retired id"`;
  - `"rejects two props with one key"`.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement the module, bootstrap the ledger and wire it in.
- [ ] **Step 4:** Run `assets:check` (export byte-identical) and the web tests. Expected: PASS.
- [ ] **Step 5:** Commit "Plan 6: stable scenery ids" and push.

### Task 6: Template format, ruins and rocks

**Files:**
- Create: `assets/source/terrain/templates/template.ts`, `ruins.ts`, `rocks.ts`.
- Test: `apps/web/src/scene/pipeline/templates.test.ts`, which imports the templates as the pipeline tests import the terrain source.

**Interfaces:**
- Produces:
  ```ts
  export type Rotation = 0 | 1 | 2 | 3;
  export interface TemplateCell { x: number; y: number; z: number; material: string } // local block cells, y 0 = first cell above ground
  export interface TemplateObject { itemType: string; x: number; y: number; z: number; rotation: Rotation }
  export interface BlockTemplate { id: string; size: { w: number; h: number; d: number }; cells: TemplateCell[]; objects: TemplateObject[] }
  export interface Stamp { template: BlockTemplate; anchor: { x: number; y: number; z: number }; rotation: Rotation; foundation?: string }
  export function stampCells(s: Stamp): TemplateCell[];      // world cells, rotated about the footprint like the Go assetBox
  export function stampObjects(s: Stamp): TemplateObject[];  // world cells and rotations
  export function ruinWall(seed: number): BlockTemplate;  export function watchtower(seed: number): BlockTemplate;
  export function ruinedArch(seed: number): BlockTemplate; export function stoneAltar(seed: number): BlockTemplate;
  export function boulder(seed: number): BlockTemplate;    export function seaStack(seed: number): BlockTemplate;
  ```
  - Each template module holds its old asset's footprint and height as constants, copied from today's catalog, because Task 8 deletes those assets. The footprint equals the catalog footprint; the height is `ceil(bounds max Y / 0.5)`, with the sea stack's measured from the seabed.
  - `foundation` fills each stamped column down to the terrain surface, so nothing floats.

- [ ] **Step 1: Write the failing tests** (gate 1, for ruins and rocks):
  - every cell is an integer cell inside `size`;
  - families: ruins use only `cut_stone`/`stone_wall`/`cobble`, rocks only `stone`;
  - each builder is deterministic per seed;
  - the watchtower has a ground-level opening, so its interior drains;
  - the arch leaves at least 4 clear blocks under its span;
  - boulders are at least 2 blocks tall;
  - broken ruin tops step by at most one block between neighbours;
  - **trip feasibility:** the watchtower has an outer face with a ladder line from the ground to its top, every line cell with four clear body cells, and a standable top.
- [ ] **Step 2:** Run `pnpm --filter @symbios/web exec vitest run src/scene/pipeline/templates.test.ts`. Expected: FAIL.
- [ ] **Step 3:** Implement the builders in the study's stone grammar.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit "Plan 6: block templates for ruins and rocks" and push.

### Task 7: The cottage template

**Files:**
- Create: `assets/source/terrain/templates/cottage.ts`.
- Test: `apps/web/src/scene/pipeline/cottage.test.ts`.

**Interfaces:**
- Consumes: `BlockTemplate` (Task 6) and the catalog bounds of `furniture.door`/`window`/`bed`/`table`/`lantern` and `creature.prototype` (Task 1).
- Produces: `export function cottage(): BlockTemplate`, with objects in the Fixed decisions' order. Local origin is the cabin footprint's min corner. The footprint is 8 × 10 blocks plus a one-block roof overhang ring. The door is on the −Z wall facing spawn.

- [ ] **Step 1: Write the failing tests** (gate 1):
  - every cell is an integer cell, so every block normal is axis-aligned;
  - roof rows are stepped (each row one block in and up) and overhang the walls by exactly one block on all four sides;
  - corner posts run the full wall height at all four corners;
  - a top plate runs the whole perimeter at wall top;
  - walls are at least 7 blocks;
  - the doorway gap is 2 wide (the creature's footprint width), 6 high, and clear (air) from floor to lintel;
  - the door's height ÷ the creature's height is in [1.2, 1.4];
  - wall panels between posts are at most 8 wide; roof runs are in rows of 3;
  - window gaps match the window's box, with a solid sill;
  - every object's box is air with solid floor below, and the bed is reachable from the doorway by a grid walk with four clear body cells per step;
  - **trip feasibility:** an outer wall has a ladder line to the highest cell with four clear body cells under the overhang, from which an eave block lies within 2.5 m and in sight.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement the cottage. Record the material choice in the module header.
- [ ] **Step 4:** Run them. Expected: PASS.
- [ ] **Step 5:** Commit "Plan 6: cottage template" and push.

### Task 8: Stamp the island

**Files:**
- Create:
  - `apps/web/src/scene/pipeline/island-stamps.ts`: `islandStamps(terrain: TerrainData): Stamp[]` returns the cottage stamp at the cabin anchor and the ruin, boulder and sea stack stamps that the terrain source now emits.
  - `apps/web/src/scene/pipeline/stone-census.ts` (moved on 22 December beside its output, to `docs/superpowers/evidence/2026-12-21-plan6/_census/`): prints stone obtainable by material and distance band from the cottage door, before and after.
  - `cmd/islandobjects/main.go`: reads the manifest, the catalog and `[{entityId, itemType, cell, rotation}]` as JSON lines, and prints `Bundle.PlacedObject` entities.
  - `docs/superpowers/evidence/2026-12-21-plan6/_confine/confine_test.go`: an overlay test, like `_close-w4`.
- Delete:
  - `assets/source/structures/structure.cabin.small.asset.ts`, `assets/source/ruins/prop.{ruin_wall,watchtower_ruin,ruined_arch,stone_altar}.asset.ts`, `assets/source/props/prop.boulder.asset.ts`, `assets/source/coast/prop.sea_stack.asset.ts`, with their GLBs and catalog entries;
  - their manifest scenery entries;
  - the `ent_shelter` entity in `cmd/worldlab/experiments.go` (`cover` case). *(Corrected 22 December: it is back, with the asset `furniture.table`.)*

  Update `assets/README.md`, `assets/voxel-study-audit.md` and the invalid `WorldManifest` fixtures that copy the manifest.
- Modify:
  - `assets/source/terrain/island.terrain.ts`: `landmarks()` and `forest()` emit stamps for the six old kinds, keeping their clearance buckets and `taken` claims;
  - `island-blocks.ts` (`convertIsland(…, stamps)`), `build-assets.ts` (pipeline order per the Fixed decisions);
  - `tools/island-sync.ts`:
    - drop the cabin and its `"anchor"` regex;
    - write every converted-prop stamp's `geology.protected` box (amended in Task 8);
    - place the opening objects through `cmd/islandobjects`, in sorted ID order;
    - a second run must be a no-op;
  - `worlds/island/manifest.json`: objects and items for the door, bed, table and lantern, then copy to the fixture;
  - `worlds/island/entities.json`.
- Re-pin the tests the recon listed:
  - `internal/world/{navigation,walk_path,blocknav,scenery,checkpoint,actions,workshop_island,geology_island}_test.go`;
  - `internal/runtime/{worlddata,runtime}_test.go`;
  - `internal/blocks/volume_test.go`;
  - `tests/contracts/invariants_test.go`;
  - `cmd/worldlab/{layouts,view}_test.go`;
  - `apps/web/src/scene/pipeline/{island-blocks,plant-founders}.test.ts`;
  - `packages/contracts/test/island-grid.test.ts`;
  - `apps/web/src/scene/fixtures/day-stream.ts` (sleep target becomes the bed, with the path through the door);
  - `apps/web/src/scene/render/camera.ts` (bookmark `cabin` becomes `cottage`), `tools/capture.ts` and `tools/soak.ts` (cottage shots).
- `auditIslandUses`: an opening entity with a `placedItemType` is a raw source when the manifest defines `pick_up`.

**Interfaces:**
- Consumes: `cottage`, the ruin and rock builders, `stampCells`/`stampObjects` (Tasks 6 and 7), `assignSceneryIds` (Task 5) and `Bundle.PlacedObject` (Task 3).

- [ ] **Step 1: Write the failing checks:**
  - **Confinement overlay** against `git show 4d231fe:assets/runtime/world/island.blocks.json.gz`:
    - every surviving prop keeps its ID, asset, x and z;
    - the plants are identical;
    - every cell outside the union of stamped boxes is identical;
    - exactly the converted props and no others are gone.
  - **Web:** `"stamps every converted prop inside its old footprint"`; `"no opening plant or prop intersects a template cell or object box"`.
  - **Go:**
    - `TestIslandOpeningObjects`: `NewState` on the island succeeds, which proves every opening object is a legal placement;
    - the bed has `sleep` and `rest`; the door does not block; IDs run `ent_000032…` in order; the first `place` returns `ent_000002`;
    - the creature walks from spawn through the doorway to the bed and sleeps there;
    - it picks up each opening kind (door, window, bed, table, lantern) and then digs the floor cell under it.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement the pipeline. Then run, in order:
  1. `node tools/island-sync.ts`
  2. `pnpm --filter @symbios/web run assets -- --only world`
  3. `node tools/island-sync.ts`, which must be a no-op
  4. `assets:check`
- [ ] **Step 4:** Run the cheap screen:
  - `go run ./cmd/worldlab traps -world worlds/island` (exit 0);
  - `go test ./...` and `pnpm -r run test`;
  - the confinement overlay;
  - `node apps/web/src/scene/pipeline/stone-census.ts > docs/superpowers/evidence/2026-12-21-plan6/stone-census.json`.

  Expected: everything passes, except tests that read the contract fixtures and streams, which Task 9 regenerates. List those by name in the commit message.
- [ ] **Step 5:** Commit "Plan 6: stamp the cottage, ruins and rocks into the island" and push. Until Jérôme approves the look (Task 13), a template or asset change means re-running Task 8 Steps 3–4, Task 9 and the home survey (Task 12).

### Task 9: Re-pin fixtures and streams to the new island

This is the W2.2 recipe from `.superpowers/sdd/2026-12-17-island-redesign/task-3-report.md`, adapted.

- [ ] **Step 1:** Edit the hand-written fixtures in place: the streams `island-walk`/`epoch-change`/`revision-gap`, `heartbeat`, `island-midmorning`, the invalid snapshots, the breach note in `streams/expectations.json`, and every fixture that names `ent_000020`. Replace `Entity/cabin-rotated.json` with `Entity/bed.json`.
- [ ] **Step 2:** Run `node apps/web/src/scene/tools/edit-streams.ts --write`.
- [ ] **Step 3:** Run `SYMBIOS_WRITE_FIXTURES=1 go test -count=1 -run '^TestBreachTheLakeStream$' ./internal/runtime`, then `SYMBIOS_WRITE_FIXTURES=1 go test -count=1 -run 'TestStagedEditEventFixtures|TestDigAndBuildObservationFixture' ./internal/runtime/`.
- [ ] **Step 4:** Run `make gen`. Then `SYMBIOS_WRITE_FIXTURES=1 pnpm --filter @symbios/mind exec vitest run test/dig-build.test.ts`, then `make gen` again.
- [ ] **Step 5:** Run `pnpm --filter @symbios/web run fixtures:check`, `make check-gen` and `make test` without the write flags. Expected: PASS, except the workshop and crops trip tests if Task 14 must re-scout. Name them.
- [ ] **Step 6:** Commit "Plan 6: re-pin fixtures and streams" and push.

## Phase D · Viewer

### Task 10: Brushes and nine-grid edges

**Files:**
- Modify: `assets/source/blocks/looks.ts`, `apps/web/src/scene/blocks/mesher.ts`, `apps/web/src/scene/blocks/mesher.test.ts`.

**Interfaces:**
- Produces:
  - `BlockLookSource.brush?: { tones: string[]; rows: string[] }`: 2–4 study tones, rows of tone-index digits, a period of 3–8 on each axis.
  - `BlockLookSource.edges?: { corner?: string; top?: string; eave?: string; ridge?: string }`.
  - `sideTone(looks, m, bx, by, bz, axis): number`: tone = `rows[by mod h][u mod w]`, where u = bx on ±Z faces and bz on ±X faces.
  - `edgeRole(padMat, p, face): "corner" | "top" | "eave" | "ridge" | "field"`.

| Role | When | Applies to |
| - | - | - |
| corner | the block is at a wall end, its tangent neighbour on either side not a building block | walls |
| top | no building block above | walls |
| eave | air directly below | roof materials |
| ridge | no roof block at y+1 among its four neighbours | roof materials |

- [ ] **Step 1: Write the failing tests** (gate 2):
  - `"each building brush has 2–4 tones and a 3–8 period"`;
  - `"brush tones come from study-ramps.json"`;
  - `"a brush is anchored to world coordinates"`: the same wall meshed in two chunks at offsets differing by one period gives equal tones at equal world cells;
  - `"walls draw corner and top roles"`; `"roofs draw eave and ridge roles"`;
  - update the ≤2-tone tests 319/594/609 to allow 2–4 tones for brushed materials only;
  - keep 332 (hue shift ≥ 8°, lighter light end).
- [ ] **Step 2:** Run `pnpm --filter @symbios/web exec vitest run src/scene/blocks/mesher.test.ts`. Expected: FAIL.
- [ ] **Step 3:** Implement within the existing 32-bit face key: tones and roles only choose the tone index. Add brushes and edges for every building material used by the templates.
- [ ] **Step 4:** Run the web tests, including "island blocks" (fine triangles < 400,000). Expected: PASS.
- [ ] **Step 5:** Commit "Plan 6: building brushes and nine-grid edges" and push.

### Task 11: Level-slice cutaway and floating lily pads

*(22 December 2026: Jérôme dropped the cutaway after three versions. Everything about it below is deleted again; the lily pads stay. See [ADR 0025](../../adr/0025-buildings-ladders-pick-up.md).)*

**Files:**
- Create: `apps/web/src/scene/render/level-slice.ts`, `level-slice.test.ts`.
- Modify:
  - `apps/web/src/scene/blocks/terrain-lod.ts`: a terrain-only material clone with `setSlice`. Shadows keep the roof.
  - `render/island-scene.ts`, `render/entities.ts` (floating parts; delete the per-asset cutaway), `render/follow-occlusion.test.ts` (the cabin cases become cottage slice cases), `dev/main.ts` (the `c` toggle drives the slice).

**Interfaces:**
- Produces:
  - `levelSlice(ground: Ground, feet: Vector3): { y: number; x: number; z: number; radius: number } | undefined`: defined only when the target is enclosed, that is, when `ground.exterior` is above the head (feet + 4 blocks) in the target's column and in the four columns two blocks away along ±x and ±z. Then `y` = feet + 4 blocks and `radius` = 6 m. Under a one-block eave or on a ladder outside a wall the outward column is open, so the roof stays drawn during a roof repair.
  - `BlockTerrain.setSlice(s | undefined)`.
  - Floating parts sit on their entity's water body surface (`levelMm / 1000`).

- [ ] **Step 1: Write the failing tests:**
  - `"slices above the head inside the cottage"`; `"does not slice in open air or under a tree"`;
  - `"does not slice under the eave or on the cottage ladder"`;
  - `"the manual toggle forces and clears the slice"`;
  - `"lily pads follow the pond level"`: at levels 2625 and 2255 mm, the pads' base is within 1 mm of the surface.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `pnpm --filter @symbios/web test`. Expected: PASS.
- [ ] **Step 5:** Commit "Plan 6: level-slice cutaway, floating lily pads" and push.

## Phase E · Home trip, look, trips and gates

### Task 12: The home trip (gate 4)

**Files:**
- Create:
  - `cmd/worldlab/home_route.go`: `surveyHome(data runtime.WorldData, seed uint64, out io.Writer) error`, a scout on the `workshopScout.do` loop pattern.
  - `cmd/worldlab/home_audit.go`: `type homeAudit`, `visit(s *world.State, events []c.WorldEvent) error`, `finish() error`.
  - `cmd/worldlab/home.go`: `runHome(args []string, log io.Writer) error`, serving:
    - `worldlab home -survey -seed 20261207 -out NEW`;
    - `worldlab home -seed 20261207 -commands FILE -out NEW`;
    - `worldlab verify-home -out DIR`.
  - `cmd/worldlab/home_test.go`.
  - `docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl` and `home.md`.
- Modify:
  - `main.go` (usage); `run_plan.go` (`buildRun` accepts case `home` in family `workshop` and reads the committed commands, as it does for `workshop`);
  - `suite_catalog.go` (one row `{Family: "workshop", CaseID: "home", Arm: "single", Seed: 20261207}`, checks `{"verify-home","trip audit"}`, and its replay branch keyed on `CaseID`), `suite_catalog_test.go` (177 rows and the workshop family count);
  - `run_plan_test.go`.

**Interfaces:**
- Consumes: `pick_up`, ladders, the cottage objects and `recipe.ladder`.
- Milestones, in order, each a completed command: sleep in the bed, then salvage cut stone from a ruin wall, then gather reeds, make rope, cut a log and make planks, then craft ladders, then place and climb ladders on the watchtower to its top, then dig and rebuild a cottage wall block, then pick up the table, dig and rebuild its floor block and place the table, then climb a cottage ladder and replace an eave block.

- [ ] **Step 1: Write the failing tests:**
  - `TestHomeTrip`: verifies the committed log; every milestone holds in order; the end state equals the opening cottage blocks, plus the ladders left in place.
  - `TestHomeAuditRejects`, negative controls, each must fail the audit:
    - a log with the sleep removed;
    - one whose rebuilt wall block is a different material;
    - one with the table not put back;
    - one whose ladder climb stops below the tower top.
  - `TestHomeReplay`: cold run and resume from a mid checkpoint give equal cursor, event hash and state hash.
- [ ] **Step 2:** Run `go test -count=1 -run 'TestHome' ./cmd/worldlab`. Expected: FAIL.
- [ ] **Step 3:** Implement the scout, audit and CLI. Survey, freeze `home-commands.jsonl`, record, and `verify-home` (exit 0).
- [ ] **Step 4:** Run `go test -count=1 -run 'TestHome|TestW7' ./cmd/worldlab`, then `worldlab record`, `replay` and `view` on the home case. Expected: PASS, and the replay matches.
- [ ] **Step 5:** Commit "Plan 6: home trip" and push.

### Task 13: Look check with Jérôme (bundle freeze)

- [ ] **Step 1:** Run the dev server (`pnpm --filter @symbios/web dev`) and capture island, home, cottage by day, the cottage inside (with the slice) and the watchtower with `pnpm --filter @symbios/web run capture`, into `docs/superpowers/evidence/2026-12-21-plan6/captures/look-1/`.
- [ ] **Step 2:** Give Jérôme the captures and the viewer command. Ask him to approve the look of the cottage, ruins, rocks, furniture, brushes and slice, and to confirm the flora density (ADR 0015, not reopened). Record his answer in `docs/superpowers/evidence/2026-12-21-plan6/look.md`.
- [ ] **Step 3:** If he asks for changes, apply them to the templates, assets or looks. Then re-run Task 8 Steps 3–4, Task 9 and the home survey, and return to Step 1.
- [ ] **Step 4:** Once he approves, commit and push. From here on nothing changes the manifest, the export, the catalog or the navigation version.

### Task 14: Workshop trip and crops walk on the new island

- [ ] **Step 1:** Run `go test -count=1 -run 'TestW6Survey|TestWorkshopScript|TestCropIngredientWalk' ./cmd/worldlab ./cmd/runtime`. If they pass, skip Step 2 and record "no re-scout needed".
- [ ] **Step 2:** Re-scout per `docs/superpowers/evidence/2026-12-15-w6/trip.md` ("Reproduce and verify"), with `GOMAXPROCS=1`:
  1. survey;
  2. copy `commands.jsonl`;
  3. record and `verify-workshop` (exit 0);
  4. rebuild `chains.csv`.

  Then update:
  - `scripts/examples/workshop.json` and `tools/smokecheck`;
  - the end tick in `suite_catalog.go:62`, `run_plan_test.go`, the `TestW6*` pins, and the identity table in `trip.md`;
  - the crops walk (`docs/superpowers/evidence/2026-12-15-pre-w6/walk.jsonl`).
- [ ] **Step 3:** Mark `_close-w4` historical. Its header and the review's command say to run it from checkout `49da723`.
- [ ] **Step 4:** Whether or not it was re-scouted, record and verify the committed log with `GOMAXPROCS=1`: `worldlab workshop -seed 20261207 -commands docs/superpowers/evidence/2026-12-15-w6/commands.jsonl -out <new>`, then `worldlab verify-workshop -out <dir>`. Expected: exit 0 and "verified 14 chains". Then run `make test` and `make smoke`. Expected: exit 0.
- [ ] **Step 5:** Commit "Plan 6: workshop trip and crops walk on the new island" and push.

### Task 15: Gates, performance, look and records

- [ ] **Step 1 (cheap screen):**
  - `go run ./cmd/worldlab suite -profile full -max-ticks 4320000 -workers 3 -out <new>`, which must exit 0;
  - one 30-day island run, `worldlab vegetation -case island -seed 20261207 -ticks 25920000 -out <new>`.
- [ ] **Step 2 (gate 5):**
  - Six island recordings in parallel (seeds 20261207 ×2, 20261208, 20261211, 20261219, 20261220), each checked with `worldlab verify-island -out <dir>` (and `-repeat` for the two 20261207 runs). All must exit 0.
  - Scarcity twice: `go run ./cmd/worldlab geology -case scarcity -seed 20261207`, the two logs compared with `cmp`.
  - The full suite: `go run ./cmd/worldlab suite -profile full -workers 5 -out <new>`, 177 runs, exit 0.
  - The workshop verification from Task 14 Step 4 counts toward this gate.
  - Report failures as found.
- [ ] **Step 3 (gate 6):** `make test`, `make smoke`, `make race`, and `SYMBIOS_TEST_DATABASE_URL=… SYMBIOS_TEST_DATABASE_REQUIRED=1 make db-test` against local Postgres.
- [ ] **Step 4 (gate 8):** Repeat Task 0's commands on the branch and write `perf-branch.md` with the deltas. Flag any regression above 20%.
- [ ] **Step 5 (gate 7):** Re-capture the Task 13 shots on the final branch into `docs/superpowers/evidence/2026-12-21-plan6/captures/final/`, and check that they match the approved look. Open the viewer session for Jérôme's final look.
- [ ] **Step 6 (records):**
  - write `docs/adr/0025-buildings-ladders-pick-up.md`, the review record `docs/reviews/2026-12-21-buildings.md` (with viewer seek points), and `docs/superpowers/evidence/2026-12-21-plan6/gate.md`;
  - update the wiki (actions, roadmap, architecture, a home page), the block-world roadmap's plan 6 row, the `AGENTS.md` commands table (home trip and verify) and `docs/running.md`;
  - run `sh docs/wiki/run.sh build`.
- [ ] **Step 7:** Commit and push. Ask Jérôme to approve the look, the gates and the merge.
