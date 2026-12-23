# Block world roadmap

> **Progress · 23 December 2026.** Plans 1–5 are complete; plan 5 ran as W0. The [world-first plan](2026-12-10-world-first.md) (W0–W7) then completed on 21 December. [Plan 6](2026-12-21-block-world-6-buildings.md) is merged ([review record](../../reviews/2026-12-21-buildings.md)). [Plan 8](2026-12-23-block-world-8-acceptance.md) is merged. [Plan 7](2026-12-23-block-world-7-light-and-sky.md) is merged, and he approved the look on 23 December.

**Spec:** `docs/superpowers/specs/2026-12-08-block-world-design.md`, including its 2026-12-08 amendment.

**How it runs.**
- There are eight plans, run in order. Each one is written when the previous one has merged, so it builds on the real interfaces rather than guessed ones.
- Each plan runs with superpowers:subagent-driven-development: a fresh implementer and a fresh reviewer per task, then a whole-branch review.
- Agents never run on Fable.
- Every plan ends with `make test` and `make smoke` green. Plans that touch the store also run `make db-test` against a local Postgres.

## The plans

| # | Plan | Builds | Contract slice | Deletes | Gate |
| - | - | - | - | - | - |
| 1 | **Foundation** | Repo rules, ADR 0012, architecture §5. Block rules in the world manifest. The `BlockWorld` download schema. A shared codec and fingerprints in Go (`internal/blocks`) and TypeScript (`@symbios/contracts`), with test vectors. The island conversion and its export, `assets/runtime/world/island.blocks.json.gz`. | `WorldManifest.blocks`, `BlockWorld`, the `/blocks` path in the OpenAPI spec; 1.1.0 | — | Go loads the TypeScript export, validates it, and recomputes every chunk fingerprint and the world fingerprint to the same values. |
| 2 | **Go world on blocks** | Chunks in `State` (copy-on-write, fingerprints, revisions), loaded from the export at tick 0. Block navigation (standable cells, one-block steps, 4 blocks of headroom, wading at most one block deep). The 0.5 m placement grid, with footprints and anchors in blocks. A state hash over chunk fingerprints. Chunk-diff checkpoints with water and wetness. `GET /blocks` (with `?chunks=`), plus the `blocks` summary in snapshots and heartbeats. Fixtures and the seed world regenerated. | `blocks` summary required in snapshots and heartbeats; spatial rules in blocks; 2.0.0 | Go terrain, navigation and loader; the 1 m grid | Determinism and checkpoint continuity tests. The smoke walk on blocks. `/blocks` agrees with the export. |
| 3 | **Viewer on blocks** | Download into a chunk-sparse store. Event application, fingerprint checks and drift re-download. The greedy chunk mesher (AO, grass lip, two levels) in 32 m render regions. Ground looks from the study. One `Ground` for every consumer. Static water surfaces from the bodies. | (only consumes) | The heightfield mesher, `TerrainData` in the viewer, `contracts/terrain/v3`, `terrain/island.json`, and the day-stream's height sampling. The island's offline authoring keeps its heightfield as a private converter input. | Captures at island, home, cabin and creature; whole-island GPU time and cold load no worse than before. **Jérôme approves the look.** |
| 4 | **Digging and building** | `dig` and `build_block` (validation, every refusal reason, inventory, recipes for building materials). `blocks_changed` emitted under ADR 0005's ordering rule. Nearby materials in `Observation`. The mind's prompts and rule-based fallback, with mocked tests. The viewer shows an edit within two frames. | action kinds, reason codes, `blocks_changed`, `Observation` additions; 2.1.0 | — | The mocked mind digs and then builds, and the viewer matches the backend. Materials are conserved. |
| 5 | **Water** | The hydrology simulation: flow at bounded rates, volume conservation, waterfall channels, merging, splitting, and contact wetness. Water body updates ride in `blocks_changed`. Waterfall particles and darker wet ground in the viewer. | water bodies in `blocks_changed`, liquid rules, pending seeds, the `Observation` water list; 3.0.0 (it deletes `holds_back_water`, so the bump is major: plan 5, I22) | today's waterfall sheets, `holds_back_water` | Breaching the pond lowers its level (to 370 mm). Breaching the lake opens a waterfall and lowers the lake; on the island the lowering is transient (plan 5, G). Volume is conserved on every step. The water step costs at most 2 ms during the lake breach. |
| 6 | **[Buildings and nature](2026-12-21-block-world-6-buildings.md)** · merged | Tiled building brushes and nine-grid edges. Roofs are authored as stepped block rows in each template. The cottage, the ruins and the large rocks are block templates stamped into the export. The door (walk-through), windows, bed, table and lantern are placed objects. Ladders the creature can craft, place, stand on and climb. A `pick_up` action. New creature animations. Flora density stays as ADR 0015 set it. [ADR 0025](../../adr/0025-buildings-ladders-pick-up.md) | `pick_up` with its reason codes, climbable objects, seed world; 9.4.0, actions law 9 (planned as 3.1.0) | the cabin entity `ent_000020`, its model, and the six ruin and rock models | Eight gates, in the [gate record](../evidence/2026-12-21-plan6/gate.md). Jérôme approved the look on 22 December and the merge on 23 December. |
| 7 | **[Light, sky and camera](2026-12-23-block-world-7-light-and-sky.md)** · complete, look approved | The fitted sun shadow map on block ground first; three cascades plus a far fallback (2,048 each, soft PCF) only if the captures fail. Point lamps with a budget on shadowed ones. Cloud shadows. The study's sky gradient, and quadratic fog sampled from the sky. (No cutaway: Jérôme dropped it in plan 6.) | — | the fitted single shadow box (`sun-shadow.ts`) | Day, dusk and night captures. **Jérôme approves the look.** |
| 8 | **[Integration and acceptance](2026-12-23-block-world-8-acceptance.md)** · merged, two measurements open | An end-to-end test of agreement after scripted and mocked-mind edits. The drift fixture, two viewers at once, and restart into a new epoch. The smoke extension: walk to the quarry, dig, craft, build a wall, breach the pond. Performance on the M2 host. | — | anything left | Every item in the spec's Acceptance section. |

There are about 60 tasks in total. Plans 1–3 are the base everything else builds on.

## Carried from plan 1

Items the plan 1 reviews found and left to the plan that owns the code. Each plan's author copies its list into the plan.

**Plan 2**
- Remove `x-symbios-planned` from `GET /v1/worlds/{worldId}/blocks` when the runtime serves it.
- Return 400 for a malformed or out-of-volume `chunks` query. Keep 409 only for "the world has no block volume".
- Call `ValidateRules` in the world loader.
- Add `BlockWorld` to `requiredContracts` in `tests/contracts`.

**Plan 3**
- TypeScript `worldFingerprint` parses 5,120 hex strings per call (about 4.8 ms). If it is recomputed per event, hash raw bytes instead.
- Measure the cold load (Ajv compile, JIT) in the viewer, not only the warm gate numbers.
- Pass `worldId` explicitly once `TerrainData` goes away.
- TypeScript `validateWorld` costs about 42 ms on the island and has no gate. Decide whether the viewer runs it.

**Plan 6**
- ~~Add tests for the converter's merge branches the island never hits: the sea absorbing a body, a later smaller id surviving a merge, a merged spring.~~ Done in plan 6 (Task 4).
- ~~Split `convertIsland` into merge, falls, at-rest, wet and encode phases.~~ Done in plan 6 (Task 4).

## Carried from plan 2

- **Plan 3.** Download `/blocks` in the viewer and check the snapshot summary. Remove the remaining viewer `TerrainData` code, the terrain v3 schema and its generated Go types together.
- **Plan 4.** Stamp chunk revisions and `blocksRevision` with committed event sequence numbers, following `CommandBook.RecordEvent`. Supply block coordinates or the volume origin in `Observation` and teach the mind to convert positions for placement and dig targets. Dig and build use `State.setBlock` and refresh the affected index pages.
- ~~**Plan 5.** Route water writes through `Volume` and add a water-body setter.~~ Done in plan 5 (Task 4: `Volume.SetWater`, batched `applyCells`).
- ~~**Plan 6.** Derive footprints from voxel bounds, add ladder up/down moves after west, and remove the cabin entity.~~ Done in plan 6. Only the new objects take their footprints from voxel bounds; every older asset keeps its own.
- **Download performance.** Cache the full response if `BenchmarkBlocksFullDownload` exceeds 250 ms.

## Decided 2026-12-09

Jérôme ruled on plan 3's open decisions and on the [architecture second opinion](2026-12-08-architecture-second-opinion.md). The spec and ADR 0012 carry short amendment notes. Each plan's author copies its list into the plan.

**Plan 3**
- One recovery path. Any fingerprint mismatch triggers one full `/blocks` download, which the store diffs by chunk fingerprint so only changed chunks are rebuilt. The viewer does not use `?chunks=`.
- Wire version stays 2.0.0: retiring terrain v3 changes no message.
- Codec follow-ups: TypeScript `worldFingerprint` handles unassigned slots (finding 2); the island sea at 375 mm is asserted for the island only, in the export test and the Go world loader (finding 1); findings 3–5 are covered by ADR 0012's canonical JSON rule.
- Derive volume size, chunk counts and origin from `BlockVolumeSpec`; the viewer hard-codes none of them (the universe may grow later).

**Plan 4**
- One durable `blocks_changed` per committed edit, with water body replacements and removed IDs in the same record. Plan 5 adds no `water_changed`.
- Decide clearing of blocking scenery (1,104 static props sit in the immutable bundle). Prefer a mechanism that generalizes: trees are expected to become living vegetation in a later ecology initiative, so do not bake them deeper into the bundle.
- Inventory and recipes are keyed by material slug, never by palette index. New materials are appended to the palette, never inserted.
- `build_block` stays one validated block per action. A decision already carries up to 8 actions, so a short wall costs one inference. Blueprints and skills come later from cognition and are never a privileged bulk write.

**Plan 5**
- ~~Contact wetness: a wettable block is wet while a face neighbour holds water. No drying timers.~~ Done in plan 5 (W8).
- ~~Specify pool splitting: which part keeps the ID, how litres and the remainder divide, and a fixed cell-visit budget per tick so machine speed cannot change which tick publishes the split. Test a dam across a chunk boundary with a save in the middle.~~ Done in plan 5 (W6, Task 7).
- ~~Account every water transfer. The sea is an explicit external boundary. Declare the water system's cadence and dirty regions so a later simulation kernel can schedule it.~~ Done in plan 5 (W4, W9: the ledger and `Scheduled`).

**Plan 6**
- Roofs are authored rows of blocks, not a parameterized brush.
- Changing the starting export orphans saves made against the old bundle. Say so in the plan; the restore drill belongs to Wave 2.

**Plan 7**
- Try the fitted single shadow map first; cascades only if the look gate fails.
- The sun follows authoritative time. Cloud shadows are a deterministic function of simulated time, never random flicker, so a later weather state can drive them.

## Carried from plan 4

Items plan 4 left for the plan or wave that owns the code. Each plan's author copies its list into the plan.

- **Plan 5.**
  - ~~Remove `holds_back_water` and allow building into water, once water flows.~~ Done in plan 5 (W12, Tasks 1 and 7).
  - ~~Add the nearby water bodies to the `Observation`, as spec §8 asks: each with its level and whether it is flowing, and a count of those in range. This is also how the mind can see why a dig was refused `holds_back_water`.~~ Done in plan 5 (O1, Task 9).
- ~~**Plan 6.** Keep scenery IDs across the re-export, keyed by `(assetId, x, z)`, and never reuse one; new props get IDs above the maximum (plan 4, I11).~~ Done in plan 6 (Task 5).
- **Wave 1A (world engine).**
  - Bound a restored timed cursor's `DoneAt` by the recipe's, scenery kind's or material's duration as well as the definition maximum (`internal/world/actions.go`, restore).
  - Add the `wait`, `eat`, `drink` and `sleep` handlers ("all 12 actions covered"). Until then Go observations do not offer these kinds, so the rule fallback never serves a need.
  - Add gather from resource entities, then hand it to Wave 1C. Until it lands, `worlds/island/entities.json` advertises a `gather` affordance on `ent_000010` and `ent_000011` that Go refuses.
- **Wave 1C (cognition).** When resource-entity gather lands, restore the prompt's `targetEntityId` gather line (`apps/mind/src/openai/prompt.ts`).
- **Wave 1D (scheduler).**
  - Fill the `Observation`'s `recentEvents` and `knownPlaces`, and show the recipes to the mind.
  - `recentEvents` should carry refusals, so a fallback does not repeat a refused plan. Gaps in the observation make some refusals invisible to the mind: `holds_back_water` beside fluid, `cell_not_empty` with fluid, `inventory_full` without the slot rules, `out_of_bounds` near the volume's edge, and the extents of prop footprints.
  - Accept a proposal with no actions: the schema allows it ("Empty keeps the current activity"), and an idle creature's fallback returns one. `tools/smokecheck/main.go:44` and `apps/web/scripts/smoke-check.ts:108` reject `[]` today. They pass only because the `rule-based-no-budget` fixture offers `wait`.
  - An admin pause that lands between a tick and the command script's `Pump` stops a `test_script` queue for good: the next command is refused `world_paused`, and resuming does not restart it (`internal/runtime/script.go:64`). Wave 1D or the scheduler fixes this.
- **Wave 1B (persistence).**
  - ~~Stamp block revisions inside the tick transaction. Today a stamp failure after `Append` leaves the tick's events in the log for a world that was never installed.~~ Done in W1 (D2, Task 4): the runtime stamps blocks and commands on the staged state before its one `Commit`, so a stamp failure writes nothing.
- **Next major wire bump.** Delete `CreatureBody.carryCapacity`; the manifest's inventory slots are authoritative (plan 4, I1).

## Carried from plan 5

Items plan 5 left for the plan or wave that owns the code. Each plan's author copies its list into the plan.

- ~~**Plan 6.** The pond entity's lily pads do not follow the pond's level: a breached pond (370 mm) leaves them 5 mm above its surface (V2).~~ Done in plan 6 (Task 11).
- **Plan 8.**
  - The drift stream: a recorded stream with a wrong fingerprint.
  - Measure G6 (the water step during the lake breach, 1.8 ms on the M1 Max) and G7 (two live viewers, flow events drawn within 2 frames) on the M2 host. Neither is established there.
  - Re-measure `BenchmarkApplyCells1024` on the M2 (0.85 ms on the M1 Max under load, against the expected 0.3 ms; no gate).
  - The live check's surface oracle (`check-live-blocks.ts`, `impliedSurfaces` and the drawn map) keys one top per body per column, so a column with two exposed tops of one body (an overhang) is checked on only one of them. The island has none.
- **W1 (durable world, [world-first plan](2026-12-10-world-first.md)).**
  - ~~Refuse at load an authored world file whose body already holds 64 pending seeds, none in its anchor's part: the anchor cannot be added as a 65th seed, so that part is orphaned after one step and the file fails to restore. The engine never produces such a file, and the island has no pending seeds.~~ Done in W1 (Task 3): `floodLiquids` refuses it, naming the body.
  - ~~Consider a per-body share of the 256-write budget.~~ Moved to W2 (below): it changes the breach drain profile and `breachEndBodies`, and W1 is behaviour-preserving.
  - ~~`Scheduled.Cadence` and `Dirty` (`internal/world/step.go`) have no production consumer yet: the runtime never consults them. Only tests pin them. Wire `Dirty`, or keep documenting them as not yet consulted.~~ Done in W1 (Task 1, D6): the kernel consumes `Cadence`; `Dirty` stays documented as not consulted, with W3's active-region fields as its first possible consumer.
- **W2 (celestial clock, climate, weather; [world-first plan](2026-12-10-world-first.md)).** Consider a per-body share of the 256-write budget (from W1, deferred). The pass pops in ascending volume index, so a long low drain takes the whole budget and higher work waits (`wb_river_13`'s rise to 6464 mm during the G2 drain). W2's rain is the first load where bodies compete every step. It changes liquid outputs, so it re-records `breachEndBodies` (`cmd/runtime/breach_test.go`).
- **Wave 1A (world engine).** Drinking from a water body: the `drink` handler, using the `Observation` water list. With it, fix `shoreContact` (`apps/web/src/scene/render/action-contact.ts`): it reads only cells in the level's layer at `levelMm`, so it never finds a capped column, which `water.ts` draws at its cell's top (a brimming pool, the lake while it refills). Route it through the same per-column rule (each column's top cell at `min(level, its top)`) with a helper shared with `water.ts`.
- ~~**The look gate (Jérôme).** The falls defaults against the opt-in dense preset, and `WET_SHADE`.~~ Decided 2026-12-11: Jérôme chose the dense falls, now the shipped look; `WET_SHADE` stays 0.75 (it does not show in the plan 5 captures; revisit at a later look pass if it reads wrong).
- **The plan that ships a second liquid.** Rename `water`, `WaterBody` and `WaterBodyId` to liquid-neutral names (plan 5, L2).
- **A weather plan (new to this roadmap).** Rain on dry ground (puddles, runoff routing dry columns to a nearby body, soil moisture), evaporation, and liquid reactions such as lava and water. Plan 5's liquid inputs (R1) are its entry point (R2).

## Voxel study → plan → proof

The study lives outside the repository at `~/Documents/deepseek-harness/default-workspace/voxel-look-reference`. Each plan copies the numbers it needs into its own text. Each line below must be proven by its test or capture before that plan's gate.

| Study rule (file) | Plan | Proof |
| - | - | - |
| Everything solid is an axis-aligned cuboid. Roofs are stepped. Ladders are separate props (`analysis/geometry-water-light.md` §1). | 3, 6 | A mesher test: every normal is axis-aligned. A roof brush test: slopes are stepped blocks. |
| Two densities: terrain at block resolution, props and characters fine (`analysis/style-guide.md` §1 rule 2). | 3, 6 | Terrain is meshed only from blocks. The flora density is decided at plan 6's look gate. |
| Whole-block steps, one flat colour per block top, a grass lip, stone bands every 3, no per-voxel noise (`BRIEF.md` "Trees and terrain"). | 3 | Look tests: at most 2 tones per material, strata every 3 layers, the lip on grass-type tops. |
| Sage grass, tan dirt, cool grey stone, olive timber, muted terracotta. Ramps shift hue, not only value (`analysis/style-guide.md` §3, `analysis/palette.json`). | 3, 6 | A palette test: every building ramp's light and dark ends differ in hue. Captures. |
| Building brushes are 2–3 colour flat tiles repeating every 3–8 blocks. Walls are 8 × 7. Roof brushes are 6 × 3 (`source/INDEX.csv`, build brushes). | 6 | A brush test: each pattern has 2–4 colours and repeats every 3–8 blocks, anchored to world coordinates. |
| Buildings have tiling wall panels, a one-block roof overhang, corner posts and a top plate. Door, window and lantern are separate fixtures with contrasting frames. Ridge and eave lines read (`BRIEF.md` "Props and architecture"). | 6 | Template tests on the cottage. |
| Door 4.5 blocks to the villager's 3.3 (`analysis/proportions.csv`). | 6 | Door fixture height ÷ sprout height is between 1.2 and 1.4. |
| Water is a flat translucent surface, `rgba(28,191,255,192)`, with no waves, reflection or refraction and no shadows. Its light is `length(ambient.rg) · (N·L · 0.5 + 0.5)`. Waterfalls are cube particle emitters (`analysis/geometry-water-light.md` §2). | 3, 5 | A water material test: no time uniform; `castShadow` and `receiveShadow` false; colour and opacity. A falls emitter test. |
| No light propagation. A directional key with 3 cascades plus a fallback at 2,048 and PCF. Point lamps with radii of about 5–21 blocks, only some casting shadows. `albedo · (shadow · key + ambient)` (`analysis/geometry-water-light.md` §3, `analysis/lighting.json` renderer). | 7 | Cascade count and size tests, a lamp budget test, captures. |
| A two-stop sky with `colorT = 12·uv.y − 2.75`. Fog is quadratic and sampled from the sky. The sun path tilts 35° toward the camera. Sun, moon, ambient and sky curves come from `analysis/lighting.json` (`analysis/style-guide.md` §4). | 7 | Daylight tests against the study's key values at midday, sunset peak and midnight. |
| Baked AO only, with SSAO off. No outlines. No heavy tone mapping. Bloom only on emissive particles (`BRIEF.md` "Light and camera"). | 3, 7 | A renderer config test. |
| Notice: nothing from `source/`, `models/` or `reference/`; no franchise name anywhere (`NOTICE.md`). | all | Every brief and every review checks it. |
