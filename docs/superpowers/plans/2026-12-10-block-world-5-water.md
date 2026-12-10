# Plan 5 · Water implementation plan

**Status** — Draft for Jérôme's review, 2026-12-10. Written against `block-world/base` at `755a836`. It implements the controller's binding decisions of 2026-12-10 (W1–W15, O1–O2, V1–V5, G1–G7, C, Process), which rest on the Go and viewer surveys of the same day. Six decisions amend the spec, ADR 0012 or the roadmap; each carries an **(amends …)** marker below. The [interpretations](#interpretations-made-in-this-draft-jérôme-to-check) are this draft's own and need his check too.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. **Execution: subagent-driven.** Use a fresh implementer and a fresh reviewer per task, in task order, then a whole-branch review. No Fable agents; reviews run on Opus.

**Goal** — Water flows. A deterministic hydrology step moves litres between bodies at bounded cost, spreads, drains, falls, merges and splits. Every change is one durable `blocks_changed` with cause `flow`, and every save validates. The mind sees nearby water. The viewer draws falls as cube particles and wet ground darker, and agrees with the backend live.

**Architecture** — `internal/blocks` gains the level ⇄ volume functions and the stricter validators (pending seeds, contact wetness, level from volume); `@symbios/contracts` mirrors them byte for byte. `internal/world` gains:
- a derived water index (cell → body, per-body layer counts, chunks and lips);
- one batched cell writer that keeps navigation pages, wet bits and the index in step;
- the `WaterSystem` (spill, level, dirty-cell, split and emit phases), whose state is saved in checkpoint v7 and hashed;
- a bounded water list in `Observe`.

The runtime runs `[Water, Actions]` and stamps flow events like edits. The viewer labels water incrementally from `changes[].body`, moves surfaces in place, and replaces the static fall sheets with cube emitters.

**Tech stack** — Go runtime and `tools/contractgen`, generated `contracts` (Go) and `@symbios/contracts` (TS), erasable TypeScript, Vitest, Three.js and the Playwright capture harness. Use the mise pins and pnpm.

**Spec** — [Block world design](../specs/2026-12-08-block-world-design.md) §§4–6, 8, 9, 10 (water, falls, fixtures) and Acceptance. Read it with [ADR 0012](../../adr/0012-block-world.md), `contracts/README.md`, `AGENTS.md`, the [roadmap](2026-12-08-block-world-roadmap.md) rows for plan 5, and [plan 4](2026-12-08-block-world-4-digging-building.md) for the edit, stamp and viewer seams.

## Decisions (ruled 2026-12-10)

| ID | Ruling |
| - | - |
| W1 | Volume is authoritative, in integer litres: one block holds 125 L, 1 mm over a 0.25 m² cell 0.25 L. `levelMm` is derived from the volume and the region: lower layers full, the top layer t holds the rest, `level = bottom_t + round_half_up(4·(V − 125·cellsBelow_t) / cells_t)` (pinned in [Units and formulas](#units-and-formulas)). Every export pool satisfies `level(volume) == levelMm`, as a test. The sea and the spring are excluded: their levels are fixed. **(amends ADR 0012 "Open": volume vs geometry)** |
| W2 | Minimum depth is 125 mm, a quarter block (the study's wetting-volume threshold). Water spreads into a cell only if, afterwards, that cell's layer still holds ≥ 125 mm. Draining never leaves a film: a layer empties, and its cells become air, only when the level is at or below the layer's bottom. A level may sit above the region's highest layer only while that water waits to spread upward. Volume is conserved throughout. |
| W3 | Each water step runs five phases: spill, level, dirty cells, split, emit ([The water step](#the-water-step)). The spill pass covers every body with falls plus the spring, on every step, upstream first: descending start-of-step level, ties by ID ascending, so the spring's water reaches the sea within one step **(amends spec §6 "bodies in ascending ID" for this pass)**. Frontier, spread, lip, drain and volume-edge rules: [The dirty-cell rule](#the-dirty-cell-rule). **Spill law:** a body with falls spills only the volume above its spill level (bottom of the lowest lip's layer + 375 mm), at most `min(V − V(spill), 125 L × lipCells × 5)` per step; lips are shared across falls in ascending `at` index, the integer remainder to the first fall. At rest each pool of the chain receives the spring's 200 L per step and passes on exactly 200 L, so the export is a steady state with no event. A breach lowers a pool only when the new lip's layer is below its current lowest lip layer **(amends spec §6: replaces "bounded rate")**. |
| W4 | The sea is infinite at a fixed 375 mm; it absorbs every transfer into it and spreads for free. The spring `wb_river_16` keeps its level and emits up to 5 × `inflow` per step (200 L) through its falls, capped by their lip capacity; inflow that cannot leave is never created. Cumulative ledger `springOut`, `seaIn`, `seaOut` lives in `State`, the hash and the checkpoint. `seaOut` counts sea water released: a sea lip pouring into a pit, or a dam cutting off part of the sea. Conservation on every step: `Σ finite(t) = Σ finite(0) + springOut − seaIn + seaOut`, as a test. (Roadmap: account every transfer; the sea is an explicit external boundary.) |
| W5 | Bodies merge when their water cells become face-adjacent, or when a fall's target reaches the source's level. Survivor: the sea, else the spring, else the larger start-of-step volume, then the smaller ID, so a new `wb_f…` body never renames a named pool. A frontier cell beside two bodies is claimed by the higher level, then the smaller ID, then merges with the other. The merged level is volume-derived over the union: cells above it drain, and the new lowest lip sets the spill level. Volumes add; volume merged into the sea counts in `seaIn`, into the spring against `springOut`. The survivor's falls are recomputed in the same commit. An enclosed fall needs no rule: a 2-dig pit under `wb_river_13` takes it from 6375 to 6366 mm in the same step, and it keeps its ID (a test). Only flow makes bodies touch. |
| W6 | **Split.** A cell leaving a body (drained or built over) runs a local test: do its same-body face-neighbours stay face-connected inside the 3×3×3 box minus the cell? If not, each neighbour group's representative becomes a pending seed. `WaterBody.pending: BlockPos[]` is new in 3.0.0, optional, ≤ 64. Both validators flood the anchor and every pending seed as one body; the world fingerprint gains the pending list per body; export fingerprints and shared vectors are regenerated **(amends ADR 0012 fingerprint bytes)**. Resolution: one multi-source search from the anchor's group and each seed, round-robin, one visit at a time, ≤ 8,192 visits per step over all bodies in ascending ID. Searches that meet join. A group that exhausts while another is open becomes a new body and the rest keeps the ID; if the anchor's group exhausted, the anchor moves to the smallest-index seed still open. One group left clears the seeds. The search state (per group: queue, visited as sorted index ranges) is saved in v7 and hashed. Litres: the new body gets its geometric volume at the common level, the ID keeper the remainder; a sea split counts the cut part in `seaOut`. New IDs `wb_f000001`… come from a counter in `State`. Caps: at 256 bodies no new body forms (a fall stays closed, a component stays pending); a body with 64 seeds refuses further cuts (a build is refused `cell_not_empty`, a drain write waits). Test: a dam across a chunk boundary with a save while the split is pending; the restored run equals the straight run step for step. |
| W7 | `ValidateWorld` relaxes "the anchor is the region's smallest index" to "the anchor is a water cell of the region"; the export keeps the smallest index. When the anchor cell leaves, the new anchor is the smallest-index same-body face-neighbour. If none exists the body's last cell is gone: impossible for a build (W12); for a drain the body is removed when its volume reaches 0 **(amends ADR 0012 anchor rule)**. |
| W7b | A build into water does all of this in its own `blocks_changed`: removes the cell from the body; keeps the volume and recomputes the (rising) level; moves the anchor if needed; drops any fall whose `at` was the cell; runs the local split test; updates wet bits; dirties the cell and its neighbours. The event carries the body replacement. A dig changes no body but dirties the dug cell and its 6 neighbours. Every commit and every save between water steps passes `ValidateWorld` (a test: checkpoint after every tick of the dam script). |
| W8 | Every cell write, by edit or flow, recomputes the wet bit of the written cell and its 6 neighbours. A neighbour whose bit flips is a wet-only change (`from == to`) and its chunk is stamped. Both validators check contact wetness: wet ⇔ wettable ∧ a water face-neighbour (this fixes plan 4's dry dirt built on a pool). The `workWorld` fixture is fixed: its wet cell (9,2,9) does not touch its pool, and the pool's 1,500 mm sits on a block boundary. |
| W9 | The water system steps every **5 ticks** (2 Hz) and moves 5 ticks' worth of litres. It declares its cadence and dirty regions through an optional `System` extension (Roadmap). Per step: ≤ **256 cell writes** (adds plus removes; wet-only flips excluded), ≤ **192 touched chunks** (counting the chunks of neighbour wet flips; the schema caps 512), ≤ **8,192 split visits**. Undone work carries over in the dirty set. Order `[Water, Actions]`: a dig is answered at the next water step (spec §4). Production `main.go` passes the water system. |
| W10 | `State.applyCells` takes a batch: one `Volume.Set` per cell, one navigation-index clone, one rebuild per distinct page, one fingerprint refresh per touched chunk (estimated 0.3 ms for 1,024 cells over 16 pages, against `setBlock`'s 11–23 µs per cell). Flow uses it; edits may keep the single-cell path. |
| W11 | A water step emits at most one `blocks_changed`: cause `flow`, no actor, `subjectIds: []` (a new emitter); the cell changes in write order, then the wet-only changes; every touched chunk; `water.bodies` = the full replacement of each body whose fingerprinted fields changed, pending included; `water.removed`. A steady state emits nothing. The runtime stamps it like an edit. The fingerprint still covers volume, so transient states publish body updates at 2 Hz. |
| W12 | Delete `holds_back_water` from the code, the reason enum, the Refusals table and the reachability test (roadmap carry). A water cell stays `not_diggable`. Building into water is allowed: the displaced water stays in its body, the level rises (W7b), and it may then spread upward. `cell_not_empty` refuses a build that would remove a body's last cell, and a build into a body with 64 pending seeds. |
| W13 | Flow writes refresh pages through the batch. Water never spreads into creature cells, so creatures never end in deep water. A wading creature's feet cell may become water (today's wading rule); water cannot reach its y+1 while it stands there. |
| W14 | Runtime water index, derived and never saved. Per chunk: a copy-on-write cell → body-slot array, 0 for none, for chunks holding water. Per body: layer counts `[80]int32`, its chunks, its lips. The dirty unit is the cell, a sorted set of volume indices: a dig by the sea dirties 7 cells, not 271,220. Bodies are never rescanned whole, except a finite body's layer scan (lake: 26 chunks × 256 reads). Rebuilt on load and restore by flooding from anchors and pending seeds (~25 ms, against `RestoreVolume`'s 43 ms). `State.Clone` shares chunks copy-on-write and costs O(bodies). |
| W15 | Checkpoint v7 adds a saved, hashed `water`: `dirty` (sorted indices), `waiting` (sorted, each with its reason), `scans` (body, layer) sorted, `splits` (per body, its groups with queue and visited ranges), `ledger {springOut, seaIn, seaOut}`, `nextBody`. The cadence phase is `tick % 5`, not stored. v6 checkpoints are refused; no migration. |
| O1 | `Observation` gains a water list: bodies within vision (18 m), ≤ 8, nearest first, then by ID. Each: `bodyId`, `kind`, `levelMm`, `flowing` (a spring, or ≥ 1 fall), `nearest` (the `BlockPos` of the nearest surface water cell), `distanceMeters`, `cellsInRange`. Bounded cost through a per-chunk surface index or similar, with an `observeCost`-style test. Contract 3.0.0. |
| O2 | The prompt gains one short water line: levels, flowing, a dig beside or under water lets it flow, and creatures wade but cannot enter water deeper than one block. The fallback is unchanged (no drink handler yet). Observation and proposal fixtures are regenerated. |
| V1 | The viewer's `validateWorld` and its labelling flood from the anchor plus `pending`. `changes[].body`, a new optional `WaterBodyId` on a cell that becomes water, lets the viewer label cells incrementally, with no full relabel of the sea per event (40 ms today). A merge relabels only the absorbed component; a split fills only from the new body's anchor. Contract 3.0.0. |
| V2 | A level-only change moves the body's surface in place. Cell changes rebuild only the regions they touch. `sameBody` stops comparing volume for surface purposes. Fireflies over a body follow its level. The pond entity's lily pads stay where they are (noted). |
| V3 | Delete `fallSheets` and its `day-falls` dependants (roadmap row). Each fall lip gets a cube particle emitter: instanced cubes, no shadows, no bloom (not emissive). Defaults for Jérôme's next look gate: cube 1/8 block; the water tint, lightened; rate and speed scale with the source body's head above the lip, derived from the level and the lip layer, so the contract does not change; a deterministic seed per lip. |
| V4 | Wet ground is darker: the face key's free bit 28 becomes a wet flag, applied as a shade multiplier of 0.75 (default for the look gate). The two-tone looks and their tests stay intact. The mesher reads `ChunkView.wet`. |
| V5 | A flow event is drawn within 2 frames, like an edit. Plan 4's per-edit path covers ground, terrain and water; contacts and fireflies redraw only for the changed chunks and bodies. |
| G | The pond sits at the sea's 375 mm, one layer deep, with no lower ground within 30 m: a breach lowers it but can never open a waterfall. The gate is split **(amends the roadmap gate "Breaching the pond lowers its level and opens a waterfall")**. |
| G1 | **At rest.** The classifier on the export yields 0 spread cells, 49 lip cells and exactly the 47 exported falls. Every pool's derived level and spill level equal its `levelMm`. 600 ticks run with no `flow` event. The ledger shows the spring sending 200 L per step and the sea receiving 200 L per step. |
| G2 | **A waterfall opens and the lake drops** (probe-backed: survey §11.3, §11.5–11.7). A creature at (419,27,201), wading in the lake, digs pond_bed (419,26,202). Water spreads into the dug cell; (420,26,202) becomes a lip at y26 falling 7 layers into `wb_river_03`, a new lake fall, and the spill level becomes 5375. The level falls, and once it reaches 5500 layer y27 (3,332 cells) drains and the 8 old falls close. The breach sits in the lake's outflow arm, 308 cells at y27 with no y26 water under them, and no site within 4 digs reaches the y25 ∪ y26 main body (§11.6). Draining y27 therefore cuts the lake exactly once, at removal 2,828 in ascending order, and strands the arm with the dug cell. The main body keeps `wb_lake` near 5500, having released about 312,375 L, not 393,781 L. Once the lake's y27 is gone, `wb_river_13`'s five falls land on a dry y26 shelf (§11.7), so I8 pours form `wb_f` bodies there. What follows the cut has not been simulated. The prediction, from §11.7.3, is that the spring refills the lake, the y27 lip over the dug cell sets the spill level back to 5875, and the lake returns to its old level with one more fall. Task 8 records the end state; it does not match a prediction. The lowering is therefore **transient on this island**. `TestPitBesideThePoolOpensAFall` proves permanent lowering where the geometry allows it **(open question 1: Jérôme chooses this or an authored breach site)**. |
| G3 | **Pond breach (smoke).** Dig bank (277,16,265) from (277,16,266): the pond goes to 73 cells at **370 mm** (6,750 L). The world test also pins the bed dig (274,15,266) from (275,16,266): **368 mm**. |
| G4 | **Conservation.** The ledger identity holds on every step, through merges and splits, and through the dam: built across a chunk boundary, saved while the split is pending, restored, continued identically. |
| G5 | **Determinism.** Same seed, same history. A v7 checkpoint taken mid-breach, while the drain is in progress, continues identically. |
| G6 | **Performance.** The water step costs ≤ 2 ms during G2's breach (the drain steps: 256 writes plus the 6,250 L spill pass), measured as a benchmark on this M1 Max and reported "not established on the M2". |
| G7 | **Viewer.** Two live viewers agree after the breach, fingerprints (so bodies) included, with 0 reloads. Each flow event is drawn within 2 frames. The new fall has particles and the closed falls lose theirs. Wet ground is darker. A capture of the breach goes in `assets/captures/block-world-5/README.md` for Jérôme's later look gate; it does not stop the run. |
| C | **3.0.0** deletes `holds_back_water`; adds the optional `BlockCellChange.body`, the optional `WaterBody.pending` (≤ 64) and the Observation water list; relaxes the anchor rule in `WaterBody`'s description; makes contact wetness a validator rule. The world fingerprint gains the pending lists; the export, its fingerprints and the shared vectors are regenerated (Go and TS agree byte for byte). Checkpoint v7 is internal. ADR 0012 is amended for W1, W2, W3, W4, W6, W7, W7b, W8, W9 and W15. The spec gets an "Amendment 2026-12-10 (plan 5)" note. The roadmap rewords the plan 5 gate (G), marks the carries plan 5 closes, and adds carries for anything deferred. |
| Process | Subagent-driven as plans 1–4. No Fable agents; reviews on Opus. Every brief carries the study notice. All measurements on this M1 Max, "not established on the M2". Postgres store tests are reported as skipped. pnpm only. Never commit `apps/web/.captures/`. |

### Interpretations made in this draft (Jérôme to check)

Each one closes a gap the decisions leave, with the smallest rule that keeps every commit valid even if the write budget stops after any single write.

- **I1 (task split)** — The suggested first task is split in two: Task 1 is the schema surface, Task 2 the codec (validators, fingerprint, vectors, export). The codec is parity-critical between Go and TS, and a reviewer can reject it while approving the schema. Building into water joins splits in Task 7, because the dam is a build into water. The lake breach (G2) follows in Task 8, because its drain may need splits.
- **I2 (W12)** — `holds_back_water`'s code, subtest and reachability row go in Task 1 with the enum value, because the generated enum no longer compiles without them. Task 8 adds building into water.
- **I3 (W1)** — `LevelOf` and `LitersAt` live in `internal/blocks` and `@symbios/contracts`, because both validators need them (Task 2); the world consumes them. Their exact integer forms are in [Units and formulas](#units-and-formulas), with shared vectors.
- **I4 (W6 litres)** — "4·(level − bottom) per cell" is read as `(level − bottom) / 4` litres per cell, rounded half up once per body: the stated form is inverted against W1 and survey §11.4 (`2608 × 93.75`).
- **I5 (W14)** — Body slots are `uint16`, not `uint8`: 256 bodies plus "none" do not fit a byte. Slot numbers are never observable: no order, hash or event depends on them.
- **I6 (W3 fall `at`)** — A body's falls are the distinct `(at, to)` pairs over every contact between a lip and a face-adjacent water cell of the body. "The column's top water cell" would make G2's new fall duplicate the exported (419,27,202); survey §11.3 uses (419,26,202). On the export this maps 49 lips to exactly 47 falls (the lake: 10 contacts, 9 lips, 8 `at` cells). For sharing, each lip counts once, toward the first fall (ascending `at` index, then `to`) whose `at` touches it.
- **I7 (W5 fall merge)** — `falls` lists only targets strictly lower than the source at commit. When a lip's trace lands on a body that is not lower, the merge runs with one connecting write: the lip cell becomes the survivor's water, which joins the two regions (exempt from W2's minimum depth). If no write is left in the budget, the merge waits: no fall is listed and the lip stays dirty. A merge therefore never leaves a disconnected region, so it never needs pending seeds and the split search cannot undo it.
- **I8 (W3 pour)** — A lip whose trace lands on solid pours in the dirty-cell pass, at once: the lip's own spill-law share, with the spill level that includes this lip. The new body lives at the landing cell. No fall to it is listed while its level is not below the source's (I7). This is what lets W5's enclosed pit merge back in the same step: the new body outranks the pool and claims the lip cell.
- **I9 (W7 removal)** — A body at 0 L keeps its ID until its last cell has drained (its level is then the bottom of its lowest layer, so every cell waits to drain); it is removed in the commit that drains the last cell. This avoids orphan water when cells outlive the volume under the write budget.
- **I10 (W3 walk)** — The dirty set is a sorted set; the pass pops its smallest index. A popped cell is settled for the step and is re-queued only by a write to it or to a face-neighbour, so a step does a bounded amount of work.
- **I11 (W3 waiting)** — Three waiting reasons: `creature` (frontier or landing cell in a creature's body cells; rechecked every step), `depth` (W2; rechecked when the body's level rises) and `cap` (256 bodies or 64 seeds; rechecked every step).
- **I12 (W4 spring)** — A fall into the spring, and a split of the spring, count against and in `springOut`, mirroring the sea's `seaIn` and `seaOut`.
- **I13 (W3 edge)** — In a world with no sea body, the volume edge is a wall. Test worlds have no sea unless they say so.
- **I14 (W9)** — `WaterSystem` carries unexported limits; its zero value uses W9's numbers. Tests lower them to exercise carry-over without giant worlds. Production never sets them.
- **I15 (W3 lips)** — `lipCells` and the spill level count only lips whose bottom is below the body's start-of-step level; falls at commit derive from those lips. Stale lips leave the index when the dirty pass next reaches them.
- **I16 (W3 scans)** — When a body's level moves from one layer to another, every layer from the old to the new is scanned: each of the body's cells in that layer is added to the dirty set. Scans scheduled by an edit between water steps are what `scans` saves.
- **I17 (W6 contract)** — `pending` has `minItems 1` and is absent when empty. Its entries are ascending by volume index and unique; validators reject otherwise. In the fingerprint the list follows the body's falls: a `uint16` LE count, then `x`, `y`, `z` as `int16` LE each.
- **I18 (O1)** — `Observation.water` is a required top-level list, like `scenery`. "Surface water cell" means the highest water cell of its (x, z) column. A per-chunk-column top-water index, derived like W14, bounds the read to 73 × 73 columns.
- **I19 (V1)** — `body` is present exactly when a change makes a cell water (`to` is the fluid material and `from` is not). A Go test pins it; the viewer treats a new water cell without `body` as a mismatch.
- **I20 (G7, spec §10)** — The recorded stream is `breach-the-lake` (G2), not `breach-the-pond`: spec §10 asks that fixture to show "a new waterfall", which G rules out at the pond. This amends spec §10's fixture name and is drafted here, not decided.
- **I21 (V3)** — The `day-falls` capture shot stays and frames the particles now. Only the sheet code, its tests and its README line go.
- **I22 (C, version)** — The controller ruled this on 2026-12-10, overriding C's and the roadmap's "2.2.0". The version is **3.0.0**, because ADR 0012's change policy calls a removal major ("major when it removes or changes existing surface"), and 3.0.0 deletes `holds_back_water`. Task 12 relabels the roadmap: plan 5 becomes 3.0.0 and plan 6 becomes 3.1.0.
- **I23 (W8 `workWorld`)** — The dirt at (9,2,9) stays and becomes dry. The dirt under the pool, (8,1,10), becomes wet. The pool holds 100 L at 1,400 mm (a one-cell pool's level is bottom + 4·V, so the volume is chosen first).
- **I24 (G2 timing)** — Hand-simulated: the first water step after the dig spreads into (419,26,202) and opens the new fall, but its spill pass still uses the old lips, so the lake stays at 5875 mm. The level first drops on the second step. Step-indexed assertions use this; all others are G2's list.
- **I26 (G2 after the cut)** — River_13's pours on the shelf may form a `wb_f` body that merges back into lake y27 cells that have not drained yet, then drains again. That can churn IDs for a few steps. G2's asserts therefore pin no `wb_f` number or `nextBody`, and no river level after the cut except the spring's (7875).
- **I25 (G7 stream)** — `breach-the-lake` records the dig, the new fall and two level drops, not the run to rest: the generated `fixtures.ts` embeds every stream, and hundreds of flow events of up to 256 writes each would add megabytes. The live check and `TestBreachScriptCompletes` cover the run to rest.

### Open questions

1. **The G2 gate site (Jérôme).** The roadmap gate wants a breach that lowers a body and opens a waterfall. On this island, a small dig can do that only in the lake's outflow arm. There the lowering is transient: the arm strands once y27 drains, and the spring is predicted to refill the lake. No rule change fixes this, because the cause is geometry (§11.6: no main-body site within 4 digs, and none on the rivers apart from pits). The choices are:
   - **(A) keep the island (this plan's default):** the gate is "a fall opens, the level drops 375 mm and y27 drains", and the end state is recorded;
   - **(B) author a breachable rim** on the lake's main body (a terrain change in `island-authoring.ts`, which needs his sign-off): the gate is the permanent lowering to 5375 that this plan first drafted.
2. **Fall merge (I7).** A lip landing on a body that is not lower merges the two with one connecting write. This keeps every commit valid, but it is this draft's own rule.

## Carried in

- **Roadmap, plan 2:** route water writes through `Volume` and add a water-body setter (Task 4: `Volume.SetWater`).
- **Roadmap, decided 2026-12-09 → plan 5:**
  - contact wetness, with no drying timers (Tasks 2, 4);
  - pool splitting: which part keeps the ID, how litres divide, and a fixed cell-visit budget per tick, tested with a dam across a chunk boundary and a save in the middle (Task 7);
  - every transfer accounted, the sea an explicit boundary, cadence and dirty regions declared (Tasks 5, 6).
- **Roadmap, carried from plan 4 → plan 5:**
  - remove `holds_back_water` and allow building into water (Tasks 1, 8);
  - nearby water bodies in the `Observation`, with level, flowing and a count in range (Task 9).
- **Spec §6:** the converted island starts at rest, with no flow on tick 1 (Tasks 3, 5).
- **Roadmap, voxel study row:** "Waterfalls are cube particle emitters … a falls emitter test" (Task 11).

## Global constraints

- `internal/world` stays pure: no network, database, AI, wall clock, OS or map-order dependence. `internal/world/deps_test.go` and `internal/blocks/deps_test.go` enforce it.
- Determinism: a fixed step, `world.Rand` only, ascending entity, body and volume-index order, explicit inputs. Every new system gets a determinism test.
- No live OpenAI calls. Tests mock `ResponsesClient`.
- Never hand-write a DTO. After any edit to `contracts/v1`, run `make gen` and commit the output in the same change.
- Contracts change in place in `contracts/v1` under ADR 0012, as the `AGENTS.md` block world section says. The wire protocol is **3.0.0** and peers require an exact match.
- JS tooling is pnpm only: never aube, npx or npm. TypeScript stays erasable (no enums, no parameter properties) and uses `.ts` relative imports.
- The backend is the only source of truth. The viewer never predicts or derives a block, a water level, a body or a fall.
- Never commit `.env`, keys, real tokens or `apps/web/.captures/`.
- Report honestly. `go test ./...` skips the Postgres tests without `SYMBIOS_TEST_DATABASE_URL`; report them as skipped.
- Every timing is measured on this Apple M1 Max and marked "not established on the M2".
- The voxel study notice goes into every brief: read only `BRIEF.md`, `NOTICE.md` and `analysis/**` of `~/Documents/deepseek-harness/default-workspace/voxel-look-reference`; take nothing from its `source/`, `models/` or `reference/`; never name the reference game.
- The water look is the study's: a flat translucent `rgba(28,191,255,192)` surface, no waves, falls as cube particle emitters. The falls numbers are defaults for Jérôme's later look gate.
- Changing the export orphans checkpoints written against the old bundle, and v6 is refused anyway. They fail loudly; they are never migrated.

## Review focus

1. **A save between an edit and the next water step.** A dig or a build into water at tick T leaves dirty cells, scans and pending seeds for the step at T+k. A checkpoint at any tick in between must validate, restore, and publish the same flow event on the same tick. Tests: Task 5 `TestEditsDirtyTheirCells`; Task 7 `TestDamScriptCheckpointsEveryTick` and `TestBuildIntoWaterSavesBeforeTheNextStep`.
2. **The drain budget leaves cells above the level during a save.** Mid-drain, layer y27 still holds water cells above the lake's level. The level formula excludes them, the validators accept them, and the restored run drains them on the same steps. Tests: Task 8 `TestBreachCheckpointMidDrain`; Task 6 `TestEveryCommitValidates` (write limit 1).
3. **Wet flips in a neighbour chunk reload the viewer.** A write on a chunk edge flips a wet bit across the boundary. The event must stamp that chunk too, or the viewer's chunk check fails and it reloads. Tests: Task 4 `TestWetFlipAcrossAChunkEdgeIsStamped`; Task 10 "a wet-only change in a stamped neighbour chunk applies with no mismatch"; Task 12 `breach-the-lake` replayed onto the export, and the live check (0 reloads).
4. **A per-event path touches the sea's 271,220 cells.** A dig by the coast must cost a handful of cell reads in Go and relabel no sea cell in the viewer. Tests: Task 6 `TestDigBesideTheSeaReadsFewCells`; Task 10 "a flow event beside the sea relabels only its own cells".
5. **A merge renames a named pool.** A transient `wb_f…` body or an equal-volume tie must never take a named pool's ID. Tests: Task 6 `TestEnclosedPitKeepsTheNamedPool` and `TestMergeSurvivor`.

## Water rules

The tasks share these rules. Task numbers in brackets say who implements each part.

### Units and formulas

`bottom(y) = baseMm + 500·y`, with `baseMm = round(1000 · volume.origin.y)` (−8000 on the island). Only layers with cells count. `[2]`

```text
LevelOf(baseMm, counts, V):            // W1; counts[y] = cells of the region in layer y
  below = 0
  for each layer y with counts[y] > 0, ascending:
    n = counts[y]
    if V <= below + 125·n or y is the highest such layer:
      return bottom(y) + floor((8·(V − below) + n) / (2·n))      // round half up of 4·r/n
    below += 125·n
LitersAt(baseMm, counts, L):           // I4; inverse used for V(spill) and split litres
  X = Σ counts[y] · d(y), d(y) = clamp(L − bottom(y), 0, 500), except the highest layer: max(L − bottom(y), 0)
  return floor((X + 2) / 4)                                      // round half up, once per body
```

| Quantity | Rule |
| - | - |
| Spill level | bottom of the lowest counted lip's layer + 375 mm (I15) |
| Pool spill per step | `min(V − LitersAt(spill), 625 · lipCells)` when positive |
| Spring emission per step | `min(5 · inflow, 625 · lipCells)`, added to `springOut` |
| Sea lip per step | `625 · lipCells`, added to `seaOut` |
| Share of fall f | `⌊M · lips_f / lipCells⌋`; the remainder to the first fall (I6) |
| Into the sea / the spring | `seaIn += share` / `springOut −= share` (I12) |

**Pinned values** (shared vectors and tests):

| Case | Counts by layer | Litres | Level mm |
| - | - | - | - |
| Lake at rest | 25:896, 26:2608, 27:3332 | 750,375 | 5875 |
| Lake at 5375 | same | `LitersAt` = 356,500 | 5375 |
| Lake after G2's dig | 25:896, 26:2609, 27:3332 | 750,375 | 5875; `LitersAt(5375)` = 356,594 |
| Pond, bank dug (G3) | 16:73 | 6,750 | 370 |
| Pond, bed dug (G3) | 15:1, 16:72 | 6,750 | 368 |
| `wb_river_13` with a pit (W5) | 26:1, 27:1, 28:108 | 10,125 | 6366 |
| `workWorld` pool (I23) | 2:1 / 2:2 / 2:3 / 2:4 | 100 | 1400 / 1200 / 1133 / 1100 |

### The water step

`WaterSystem.Step` returns at once unless `tick % 5 == 0`. Otherwise:

| Phase | Work | Order |
| - | - | - |
| 1 Spill `[5]` | every body with counted lips plus the spring: move litres by the spill law | descending start-of-step level, then ID |
| 2 Level `[5]` | recompute the level of each body whose volume changed; a layer change schedules scans (I16); a rise re-queues the body's `depth` waiters | ascending ID |
| 3 Dirty cells `[6]` | expand scans; requeue `creature` and `cap` waiters; pop and apply [the dirty-cell rule](#the-dirty-cell-rule) until the set is empty or a budget is spent | ascending volume index |
| 4 Split `[7]` | advance the split searches within the visit budget | bodies ascending ID, groups round-robin |
| 5 Emit `[5]` | one `blocks_changed` if any cell or body changed since the step began | — |

### The dirty-cell rule

`[6]`, except where marked. "Level" is the body's current level. Every write goes through `applyCells` and dirties the written cell and its 6 neighbours.

| Popped cell | Rule |
| - | - |
| Water of B, bottom ≥ level(B) | **Drain:** write air. Cut it from B: move the anchor (W7), drop falls at it, run the local split test `[7]`. A body at 0 L whose last cell drains is removed (I9). |
| Water of B, bottom < level(B) | Queue each air face-neighbour whose bottom is below level(B). |
| Air, no face-neighbour of a body B with bottom < level(B) | Not frontier: drop it from any body's lips and from `waiting`. |
| Air, frontier of one or more bodies | Claim: higher level, then smaller ID. A creature body cell → `waiting(creature)`. Otherwise look at the cell below: |
| … below is solid or the claimant's water | **Spread:** if `LevelOf` with the cell added leaves ≥ 125 mm in its layer, write water of the claimant (a finite body keeps its litres; the sea and spring spread free); else `waiting(depth)`. A new water cell face-adjacent to another body's water merges them (W5). On the volume edge a finite body merges into the sea (I13). |
| … below is air or another body's water | **Lip:** add it to the claimant's lips. Trace down through air (creature cells count as air) to the first cell that is not air. Water of D lower than the claimant: keep or open the falls (I6). Water of D not lower: merge with one connecting write (I7). Solid: pour into the landing cell above it (I8), unless the landing cell is a creature cell (`waiting(creature)`) or 256 bodies exist (`waiting(cap)`). |
| Solid | Nothing. |

### Waiting, budgets and saved state

| Waiting reason | Entered when | Rechecked |
| - | - | - |
| `creature` | the frontier or landing cell is a creature's feet cell or one of the 3 above | every step |
| `depth` | spreading would leave < 125 mm in the cell's layer | when the body's level rises |
| `cap` | a pour or split component at 256 bodies; a cut on a body with 64 seeds | every step |

| Budget, per step | Counts | On exhaustion |
| - | - | - |
| 256 writes | every `applyCells` entry, flow or connecting write; not wet-only flips | the popped cell stays dirty |
| 192 chunks | distinct chunks of written cells and of their wet-only flips | the write that would exceed it is not made; its cell stays dirty |
| 8,192 visits | split-search cell visits over all bodies | the searches resume next step |

`water` in checkpoint v7 and in `hashDoc`, all lists ascending `[5]`:

| Field | Type |
| - | - |
| `dirty` | `[]int64` volume indices |
| `waiting` | `[]{cell int64, reason "creature" \| "depth" \| "cap"}` |
| `scans` | `[]{body WaterBodyID, layer int64}` |
| `splits` | `[]{body WaterBodyID, groups []{queue []int64, visited [][2]int64}}`; groups in creation order, visited as half-open ranges `[7]` |
| `ledger` | `{springOut, seaIn, seaOut int64}` |
| `nextBody` | `uint64`, the next `wb_f` number |

### Validation and fingerprint

Both validators check a full world in this order `[2]`; the messages are pinned in `block-vectors.json`:

1. volume and materials (unchanged);
2. chunks and wet-on-wettable (unchanged);
3. the body list (unchanged);
4. kind fields (unchanged);
5. anchors inside and on water (unchanged);
6. **pending:** each inside the volume, a water cell, ascending and unique;
7. **regions:** flood anchor and pending as one body; it holds no other body's anchor or pending cell (the smallest-cell rule is gone);
8. orphans (unchanged);
9. **level:** each pool's `levelMm == LevelOf(baseMm, its layer counts, volumeLiters)`;
10. falls (unchanged);
11. **contact wetness:** a wet cell has a water face-neighbour, and a wettable cell with one is wet; reported for the first offending chunk, then cell, ascending.

The world fingerprint appends, after each body's falls, the pending count (`uint16` LE) and each pending cell's `x`, `y`, `z` (`int16` LE).

## Shared interfaces

Generated names follow the existing convention (`WaterBodyId` → `WaterBodyID`).

| Task | Produces |
| - | - |
| 1 | `BlockCellChange.Body *WaterBodyID`; `WaterBody.Pending []BlockPos` (`omitzero`); `ObservedWater{BodyID WaterBodyID; Kind WaterBodyKind; LevelMm int64; Flowing bool; Nearest BlockPos; DistanceMeters float64; CellsInRange int64}`; `Observation.Water []ObservedWater`. `ActionReasonCodeHoldsBackWater` is gone. |
| 2 | Go `blocks.BaseMm(v BlockVolumeSpec) int64`, `blocks.LevelOf(baseMm int64, counts []int32, liters int64) int64`, `blocks.LitersAt(baseMm int64, counts []int32, levelMm int64) int64`, `blockstest.ContactWet(r BlockRules, fill func(x, y, z int) uint16) func(x, y, z int) bool`. TS `baseMm(v: BlockVolumeSpec): number`, `levelOf(baseMm: number, counts: readonly number[], liters: number): number`, `litersAt(baseMm: number, counts: readonly number[], levelMm: number): number` in `packages/contracts/src/blocks.ts`. |
| 3 | `type bodySlot uint16`; `waterIndex` with `buildWaterIndex(v *blocks.Volume) (*waterIndex, error)`, `(*waterIndex).clone() *waterIndex`, `(*waterIndex).slotAt(c Cell) bodySlot`, `(*waterIndex).slotOf(id WaterBodyID) (bodySlot, bool)`, `(*waterIndex).layers(b bodySlot) []int32`, `(*waterIndex).lips(b bodySlot) []int32`. `State.water *waterState` (index plus the saved fields). `(*State).classify(c Cell) frontier` with `frontier{Kind frontierKind; Body bodySlot; Landing Cell; Target bodySlot}` and kinds `notFrontier, spreads, lip, waitCreature, waitDepth`; `(*State).fallsOf(b bodySlot) []WaterFall`; `(*State).spillLevel(b bodySlot) (int64, bool)`. |
| 4 | `cellWrite{C Cell; M uint16; Body bodySlot}`; `(*State).applyCells(writes []cellWrite) []BlockCellChange` (writes in order, then wet-only flips ascending; keeps pages, wet bits and the index in step); `(*State).contactWet(c Cell) bool`; `(*blocks.Volume).SetWater(bodies []WaterBody)`. `setBlock` is deleted. |
| 5 | `WaterSystem{limits waterLimits}` with `Name() "water"`, `Cadence() int` (5), `Dirty(s *State) []int`, `Step(s *State, out *StepOutput)`; `Scheduled interface{ System; Cadence() int; Dirty(s *State) []int }` in `step.go`; `waterLimits{Writes, Chunks, Visits int}`; `waterLedger{SpringOut, SeaIn, SeaOut int64}`; `(*State).WaterLedger() waterLedger`; `emitFlow(out *StepOutput, e BlocksChangedEvent)`; `(*State).waterChange(before []WaterBody) WaterChange`; `checkpointVersion = 7`. |
| 6 | `(*State).cutWater(c Cell, b bodySlot)` (anchor move, falls, removal); `(*State).mergeBodies(a, b bodySlot) bodySlot`; `waterCost{CellReads, Writes, Chunks int}` returned by `(WaterSystem).step(s *State, out *StepOutput) waterCost`, which `Step` wraps. World test helpers `stepWater(s *State) StepOutput` (one tick of `[WaterSystem{}, ActionSystem{}]`) and `placeCreature(t, s *State, id string, feet Cell)`. |
| 7 | `checkBuild` accepts water (W7b, W12); `localCut(s *State, c Cell, b bodySlot) []Cell` (representatives, ascending); `splitState{Body WaterBodyID; Groups []splitGroup}`, `splitGroup{Queue []int64; Visited [][2]int64}`; world test helper `damWorld(t, kind WaterBodyKind) *State`. |
| 8 | `cmd/runtime`: `productionSystems() []world.System`. Runtime test helper `waterIsland(t testing.TB, feet contracts.BlockPos) WorldData`. |
| 9 | `(*State).observedWater(from Vec3) ([]ObservedWater, int)`; `observeCost.WaterColumns`. Mind: the pinned `INSTRUCTIONS` water line. |
| 10 | Viewer: `CellWrite.body?: WaterBodyId`; `CellBody{pos: BlockPos; body: WaterBodyId}`; `AppliedChange.cellBodies` and `BlockPublication.cellBodies: readonly CellBody[] \| undefined`; `GroundStats.relabelledCells: number`; `Ground.bodyChunks(id: string): readonly number[]`; `sameSurface(a: WaterBody, b: WaterBody): boolean` in `blocks/store.ts`; `Fireflies.reground(ground, changedChunks, changedBodies)`. |
| 11 | `createFalls(): FallsRig` in `scene/render/falls.ts`, with `FallsRig{group; apply(ground: Ground, pub: BlockPublication \| undefined): void; update(nowMs: number, light: LightingState): void; stats(): {emitters: number; cubes: number}; dispose(): void}`; `FALL_DEFAULTS`; `WET_SHADE = 0.75` in `blocks/mesher.ts`. |

Fixture writers rewrite files only under `SYMBIOS_WRITE_FIXTURES=1`; otherwise they compare semantically. They write pretty JSON with omissions, never `null`.

## Execution and acceptance

Work in the `wave-0b-renderer` worktree on `block-world/base`.
- Before Task 1, run `mise install`, `pnpm install --frozen-lockfile` and `make ci`, and record the results.
- Each task runs its focused tests red, then green, then `make test` before its commit and review. `make test` stays green at every commit.
- Plan 5 ends with `make ci` green and the Task 12 proofs recorded.
- Locate code by symbol, not by line number; other sessions may have moved lines.

### Task 1 · Contracts 3.0.0

**Files.**
- Schemas: `contracts/v1/{block-world,world-event,observation,action-outcome}.schema.json`, `contracts/v1/VERSION`, `contracts/v1/openapi/{observer,mind}.openapi.json`.
- Version literals: every `2.1.0` protocol literal outside `docs/`, `assets/` and binaries (`git grep -l '2\.1\.0'`), including the stream `.jsonl` files and `worlds/island/manifest.json`.
- Forced code: `internal/world/edit.go` (`holdsBackWater` and its `checkDig` case), `edit_test.go` (`beside_water`), `reasons_test.go` (its row), `observe.go` (`Water: []`), `copies.go` if it copies observations.
- Fixtures: every `Observation` and `DecisionRequest` fixture gains `water: []`; new valid `WorldEvent/blocks-changed-flow.json` (a hand-written flow event with `body` and a body with `pending`); new invalid `WorldEvent/blocks-changed-bad-body.json` (a malformed `body` id), `BlockWorld/pending-empty.json` (`pending: []`) and `Observation/too-many-water.json` (9 entries).
- Docs: `contracts/README.md` (3.0.0, the `wb_f` prefix, `body` and `pending` conventions).
- Generated output from `make gen`.

**Interfaces.** Produces the Task 1 row.

- [ ] **Failing tests.**
  - `TestPlan5Surface` (`tests/contracts`): `ActionReasonCodeValues` has no `holds_back_water`; `contracts.Decode[BlocksChangedEvent]` accepts the flow fixture and keeps `body`; `WaterBody` with 65 pending is rejected; `Observation` without `water` is rejected.
  - `openai-provider.test.ts` "the budgeted fixture stays within its grant" still passes with `water: []` (`<= 12_000`).
  - Run `go test ./tests/contracts/` and `pnpm --filter @symbios/mind test`. **Expected:** FAIL on the missing schema surface.
- [ ] **Edit the schemas.**
  - `action-outcome`: remove `holds_back_water` from `ActionReasonCode`.
  - `world-event` `BlockCellChange`: optional `body` (`WaterBodyId`), described as "The body whose water the cell holds after the change. Present exactly when the change makes the cell water."
  - `block-world` `WaterBody`: optional `pending` (`BlockPos`, `minItems 1`, `maxItems 64`), described as in I17. The `anchor` description becomes "A water cell of the body's region. Writers place it at the region's smallest cell when the body forms; it moves only when that cell leaves the body (ADR 0012)." The `volumeLiters` description says it is authoritative and `levelMm` derives from it (W1).
  - `observation`: `ObservedWater` (all fields required; `distanceMeters ≥ 0`; `cellsInRange` 1–5329; `levelMm` −8000–32000) and a required `water` array, `maxItems 8`.
- [ ] **Set `VERSION` to `3.0.0`**, update every literal, run `make gen`, and make the forced code edits. Delete `holdsBackWater`, its `checkDig` case, the `beside_water` subtest and the reachability row. `observe` sets `Water: []contracts.ObservedWater{}`.
- [ ] **Run** `make test`. **Expected:** PASS. Commit `contracts: 3.0.0 surface for flowing water`.

### Task 2 · Codec: pending seeds, level from volume, contact wetness

**Files.**
- Go: create `internal/blocks/water.go` and `water_test.go`; modify `internal/blocks/codec.go` (`ValidateWorld`, `WorldFingerprint`), `codec_test.go`, `volume_test.go`, `blockstest/blockstest.go` (`ContactWet`).
- TS: modify `packages/contracts/src/blocks.ts` (`validating`, `worldFingerprint`, new functions) and `packages/contracts/test/{blocks,verify-world}.test.ts`.
- Vectors: `tests/contracts/testdata/make-block-vectors.mjs` and its outputs (`block-vectors.json`, `BlockWorld/tiny.json`, the invalid `BlockWorld` fixtures).
- Test worlds that must satisfy the new rules: `internal/world/work_test.go` (I23) and `edit_test.go` (`TestDigClearsWetExplicitly` digs the wet dirt (8,1,10) under the pool, 1.25 m from `ent_000001`; `checkDig` has no exposure rule), every Go test with a `WaterBody{` literal (today `volume_test.go`, `edit_test.go`, `scenery_test.go`), `apps/web/src/scene/blocks/{test-fixture,test-authority}.ts`.
- Export: `apps/web/src/scene/pipeline/island-blocks.test.ts`, `assets/runtime/world/island.blocks.json.gz`.
- Fingerprint literal `3e5df26d335c01ad` → the new value in every non-doc file `git grep` lists: `contracts/v1/fixtures/streams/{island-walk,revision-gap,epoch-change,dig-a-hole,build-a-wall}.jsonl`, `fixtures/valid/StreamMessage/heartbeat.json`, `fixtures/valid/WorldSnapshot/island-midmorning.json`, `fixtures/invalid/WorldSnapshot/{missing-epoch,negative-revision}.json`, `internal/blocks/volume_test.go`, `internal/runtime/runtime_test.go`, `apps/web/src/scene/blocks/store.test.ts`, `apps/web/src/scene/fixtures/contract-fixtures.test.ts`, `apps/web/src/scene/README.md`. Leave `docs/` and `assets/captures/` as history.
- Docs: ADR 0012 Water bodies rule 2, Water units (W1, the Open item closed), World fingerprint (I17), the ValidateWorld order (W8, pending); `contracts/README.md`.

**Interfaces.** Consumes Task 1. Produces the Task 2 row.

- [ ] **Failing tests.**
  - `TestLevelOfPinnedValues` and `TestLitersAtPinnedValues` (`internal/blocks/water_test.go`): every row of [Pinned values](#units-and-formulas); `LevelOf(…, 0)` is the lowest layer's bottom; a full layer gives its top, not the next layer's bottom; `LevelOf` above the highest layer's top when `V` overfills it.
  - `TestVectors` (Go) and `blocks.test.ts` "vectors" (TS) read the new `levelCases` (`{name, baseMm, counts, liters, levelMm, litersAtLevel}`) and agree.
  - Vectors, both languages, from `make-block-vectors.mjs`:
    - every world case satisfies the two new rules;
    - the two "anchor not the smallest cell" rejections become accepted world cases;
    - a new accepted case has two components joined by `pending`, with its fingerprint;
    - new rejections with full messages: pending not a water cell (`water body "wb_pool": pending (x,y,z) is not a water cell`); pending not ascending (`water body "wb_pool": pending 1 is not ascending by cell index`); a duplicate pending; a pending cell in another body's region; a pool whose level does not match its volume (`water body "wb_pool": levelMm 1400 does not match volumeLiters 90 over its region, which give 1360`); a wet cell with no water neighbour (`chunk 0: wet cell (x,y,z) has no water face-neighbour`); a dry wettable cell beside water (`chunk 0: wettable cell (x,y,z) touches water and is not wet`).
  - `TestWorldFingerprintCoversPending`: the same body with and without one pending cell fingerprints differently, and a fingerprint with an empty list differs from plan 4's (the count is hashed).
  - `island-blocks.test.ts` "every pool's level is its volume's level": `levelOf` reproduces `levelMm` for the 5 pools.
  - Run `go test ./internal/blocks/ ./tests/contracts/` and `pnpm --filter @symbios/contracts test`. **Expected:** FAIL.
- [ ] **Implement** `LevelOf`, `LitersAt` and `BaseMm` in both languages from the formula block, then the validator steps 6, 7, 9 and 11 and the fingerprint bytes. Contact wetness is checked by marking the face-neighbours of every water cell, then comparing marks and wet bits per chunk in ascending order: never a full neighbour scan of the volume. `TestIslandExportAgrees` keeps its ≤ 150 ms gate.
- [ ] **Fix the test worlds.** Use `blockstest.ContactWet` as the wet function and `blocks.LitersAt` for `volumeLiters`. `test-fixture.ts`'s `body()` derives `volumeLiters` with `litersAt` over the cells it labels, and `fixture()` sets contact wetness. `workWorld` follows I23.
- [ ] **Regenerate.** Run `pnpm --filter @symbios/web assets -- --only world`, `node tests/contracts/testdata/make-block-vectors.mjs` and `make gen`. Replace the fingerprint literal, then rerun `node apps/web/src/scene/tools/edit-streams.ts --write` and `make gen`. The export's cells, wet bits and bodies are byte-identical; only its fingerprint and the bundle ID change. If the W1 test ever fails on a re-export, `convertIsland` throws naming the body, and the authored level in `island-authoring.ts` moves to the nearest level `levelOf` reproduces. Nothing is fixed silently.
- [ ] **Run** `make test`, `pnpm --filter @symbios/web run assets:check` and `pnpm --filter @symbios/web run fixtures:check`. **Expected:** PASS. Commit `blocks: pending seeds, level from volume and contact wetness in both codecs`.

### Task 3 · Water index and the at-rest classifier

**Files.** Create `internal/world/waterindex.go`, `waterflow.go`, `waterindex_test.go` and `water_rest_test.go`. Modify `state.go` (`State.water`, built in `NewState` from a bundle-level index shared copy-on-write), `step.go` (rebuild on restore), `copies.go` (`Clone`) and `bundle.go` (the bundle builds the start index once).

**Interfaces.** Consumes Task 2's `LevelOf` and `LitersAt`. Produces the Task 3 row.

- [ ] **Failing tests.**
  - `TestWaterIndexMatchesRegions` (island): every water cell's slot names the body whose region `ValidateWorld` assigns it; `layers` of the lake are 25:896, 26:2608, 27:3332; each body's chunk list equals the survey's (the lake's 26 chunks, `wb_pond` [1552 1553 1585], the sea's 878).
  - `TestWaterIndexFloodsPending` (`workWorld` variant with two components joined by `pending`): both components carry the body's slot.
  - `TestIslandExportIsAtRest` (G1, static): over every water cell's air neighbours, `classify` yields 0 `spreads`, 49 `lip` cells, and `fallsOf` equals each body's exported `falls` exactly (47 in total). For every pool, `LevelOf` gives its `levelMm`; for every body with falls, the spring included, `spillLevel` equals its `levelMm`. The pond and the sea have no lips.
  - `TestWaterIndexCloneIsCheap`: `State.Clone` allocates O(bodies) for the index (under 64 KiB on the island); writing a slot in the clone leaves the original's slot and chunk array unchanged. `TestCloneIsIndependentAndCheap` stays below 256 KiB.
  - `BenchmarkIslandWaterIndex`: `buildWaterIndex` on the island; record the number (about 25 ms expected).
  - Run `go test ./internal/world/ -run 'WaterIndex|AtRest|CloneIs'`. **Expected:** FAIL.
- [ ] **Implement the index.** Per chunk, a `*[4096]bodySlot` array owned by a generation (the `Volume` pattern), nil when the chunk holds no water. Per body: `layers []int32` sized by the volume's y, `chunks` as ascending `{chunk, cells}` pairs, `lips []int32` ascending. Slots are assigned in body ID order on a build; a new body takes the lowest free slot.
- [ ] **Implement `classify`, `fallsOf` and `spillLevel`** as read-only functions of the [dirty-cell rule](#the-dirty-cell-rule) and I6, I15. `classify` reads only the cell, its 6 neighbours and the trace column.
- [ ] **Run** the focused tests and `make test`. **Expected:** PASS. Commit `world: derived water index and the at-rest classifier`.

### Task 4 · Batched cell writes and contact wetness on every write

**Files.** Create `internal/world/cells.go` and `cells_test.go`. Modify `internal/blocks/volume.go` (`SetWater`) and `volume_test.go`, `internal/world/state.go` (delete `setBlock`), `blocknav.go` (`refreshPages`), `edit.go` (dig and build call `applyCells`) and `scenery.go`.

**Interfaces.** Consumes Task 3's index. Produces the Task 4 row.

- [ ] **Failing tests.**
  - `TestApplyCellsMatchesOneByOne`: 64 scattered writes on the island in one batch leave the same volume, index pages and chunk fingerprints as the same writes one at a time; `indexUpdates` equals the number of distinct pages; the navigation index equals a full rebuild.
  - `TestApplyCellsKeepsContactWetness`: on `workWorld`, writing `wb_test` water at (9,2,10) (after making it air) returns the write, then the wet-only flips of the dirt (9,1,10) and (9,2,9), in that order (ascending volume index), each `from == to`; the stone (10,2,10) stays dry (not wettable).
  - `TestBuildDirtOnThePoolIsWet` (fixes plan 4's bug): after stone at (9,3,10), building `block.dirt` at (8,3,10) on the pool completes with `{from: air, to: dirt, wet: true}`, and the checkpoint restores.
  - `TestWetFlipAcrossAChunkEdgeIsStamped` (review focus 3): a water write at x = 15 whose wettable neighbour sits at x = 16 lists both chunks in `blocksChanged(...).Chunks`, each with its post-change fingerprint.
  - `TestApplyCellsKeepsTheIndex`: after 32 water and air writes, the index equals `buildWaterIndex` of the volume.
  - `TestSetWaterReplacesTheSlice`: after `SetWater` on a clone, the original's `Water()` is unchanged and its `Fingerprint()` is unchanged; the clone's fingerprint is recomputed.
  - `BenchmarkApplyCells1024`: 1,024 cells over 16 chunks; record the number (about 0.3 ms expected).
  - Run `go test ./internal/blocks/ ./internal/world/ -run 'ApplyCells|BuildDirtOnThePool|WetFlip|SetWater'`. **Expected:** FAIL.
- [ ] **Implement `applyCells`.** In order: `Volume.Set` per write; update slots and layer and chunk counts for writes into or out of water (`Body` names the body of a water write); collect the distinct pages of every write (the `refreshIndex` layer rule), clone the index once and rebuild each page once; recompute `contactWet` for each written cell and its 6 neighbours, flipping bits with `Volume.SetWet`; return the changes. `blocksChanged` already derives `chunks` from the changes, so wet-only chunks are stamped.
- [ ] **Implement `Volume.SetWater`**, which validates nothing, replaces the slice, and clears the cached world fingerprint.
- [ ] **Route dig and build through `applyCells`** (one write each); their events now carry wet-only flips. Plan 4's edit tests keep passing.
- [ ] **Run** the focused tests and `make test`. **Expected:** PASS. Commit `world: batched cell writes with contact wetness`.

### Task 5 · Water system I: cadence, spill, ledger, emitter, checkpoint v7

**Files.** Create `internal/world/water.go` and `water_test.go`. Modify `step.go` (`Scheduled`, checkpoint v7 with `water`, `RestoreCheckpoint` refuses v6), `state.go` (`hashDoc.Water`), `copies.go`, `movement_test.go` (version check) and `contracts/README.md` (format 7).

**Interfaces.** Consumes Tasks 3–4. Produces the Task 5 row.

- [ ] **Failing tests.**
  - `TestWaterDeclaresCadenceAndDirtyChunks`: `Cadence()` is 5; `WaterSystem{}` satisfies `Scheduled`; `Dirty` is empty on the island at rest and, after a dig, equals the ascending chunks of the dug cell and its 6 neighbours.
  - `TestIslandIsAtRestFor600Ticks` (G1): `[WaterSystem{}, ActionSystem{}]` on the island for 600 ticks drafts no `blocks_changed`. Bodies, the world fingerprint and `Dirty` are unchanged. `WaterLedger()` is `{SpringOut: 24000, SeaIn: 24000, SeaOut: 0}` (120 steps × 200 L). The water step runs only on ticks divisible by 5.
  - `TestSpillReturnsAPoolToItsSpillLevel`: on the island, a test helper adds 1,000 L to the lake (level from `LevelOf`). The next step moves 1,200 L (the inflow included) to `wb_river_03`, and each river passes it on within the step: the lake is back at 750,375 L and 5875 mm, every river level is unchanged on every step, and `SeaIn` grows by 1,200. With +10,000 L instead, the first step moves exactly `625 × 9 = 5,625 L` out of the lake (the lip cap), the lake is back at 750,375 L within two steps, and the island is at rest again within 10 steps.
  - `TestSpillOrderIsUpstreamFirst`: after the first step, `SeaIn` is 200: the spring's water crossed the whole chain within the step.
  - `TestFlowEventShape`: the step after the +1,000 L above emits one draft, cause `flow`, nil `ActorID` and `CorrelationID`, `SubjectIDs` `[]`, `water.bodies` holding the full lake body only, `removed` `[]`, and it validates through `wireDraft`.
  - `TestWaterConservationLedger`: the W4 identity holds after every step of the two tests above.
  - `TestEditsDirtyTheirCells`: on `workWorld`, digging (9,2,10) leaves `dirty` holding (9,2,10) and its 6 face-neighbours, ascending; a checkpoint taken in that tick restores them.
  - `TestRestoreRejectsVersion6Checkpoint`: a checkpoint patched to version 6 fails with an error naming the version.
  - `TestWaterStateRoundTripsAndIsHashed`: a state with non-empty `dirty`, `waiting`, `scans`, `ledger` and `nextBody` round-trips through a checkpoint with an equal hash; changing any one field changes the hash.
  - Run `go test ./internal/world/ -run 'Cadence|AtRestFor600|Spill|FlowEventShape|ConservationLedger|EditsDirty|Version6|WaterState'`. **Expected:** FAIL.
- [ ] **Implement phases 1, 2 and 5** per [The water step](#the-water-step) and [Units and formulas](#units-and-formulas). `applyCells` adds every written cell and its in-volume face-neighbours to `dirty`, for edits and flow alike. Phase 3 expands nothing yet; dirty cells and scans are only recorded. Volumes and levels go through `Volume.SetWater`, and only when a body differs from the start of the step, so a steady state never invalidates the fingerprint. `waterChange(before)` lists the bodies whose fingerprinted fields differ, ascending, plus removed IDs.
- [ ] **Implement checkpoint v7** with the [saved fields](#waiting-budgets-and-saved-state), and hash the same structure. A restore rebuilds the index from the restored volume.
- [ ] **Run** the focused tests and `make test`. **Expected:** PASS. Commit `world: water system cadence, spill law, ledger and checkpoint v7`.

### Task 6 · Water system II: spread, drain, lips, pours, merges

**Files.** Create `internal/world/waterpass.go`, `water_flow_test.go` (on `workWorld`) and `water_island_test.go`. Modify `water.go` (phase 3), `waterindex.go`, `work_test.go` (`stepWater`, `placeCreature`), `stamp_test.go` (`blocksChangedIn` selects by cause, since a dig and a flow event can now share a tick) and `scenery_test.go` (`requireEffects` skips flow drafts).

**Interfaces.** Consumes Task 5. Produces the Task 6 row.

- [ ] **Failing tests** (`workWorld`, stepped with `stepWater`).
  - `TestDigBesideThePoolSpreads`: dig (9,2,10). The first water step after it emits one flow event: `changes` starts with `{b: (9,2,10), from: air, to: water, wet: false, body: wb_test}`, then the wet-only flips; `wb_test` is 2 cells at 1200 mm, 100 L.
  - `TestMinimumDepthStopsAFilm`: dig (9,2,10) and (10,2,10): the pool reaches 3 cells at 1133 mm. Then dig (11,2,10): it stays air, in `waiting` with reason `depth` (4 cells would be 1100 mm).
  - `TestPitBesideThePoolOpensAFall`: dig (9,1,10), then (9,2,10). At the next step `wb_f000001` forms at (9,1,10) with 6 L and 524 mm. `wb_test` keeps 94 L at 1376 mm with the fall `{at: (8,2,10), to: wb_f000001}`. Wet-only flips are (9,1,9), (10,1,10) and (9,1,11), in that order. Every later step emits nothing.
  - `TestDrainEmptiesCellsAboveTheLevel`: a test helper adds the water cell (8,3,10) to `wb_test` (volume unchanged, so the cell sits above the 1400 mm level) and marks it dirty. The next step writes it to air, with no `water.bodies` entry (the level and every fingerprinted field are unchanged).
  - `TestCreatureBlocksTheFrontier`: `ent_000002` stands with its feet in the dug (9,2,10). The cell is in `waiting` with reason `creature` and no water enters it. Once the creature stands elsewhere, the next step spreads.
  - `TestMergeSurvivor`: two pools at the same level, joined by one dug cell, merge into the larger start-of-step volume; with equal volumes, the smaller ID survives; a `wb_f` body formed in the same step never survives a named pool; the survivor's level is `LevelOf` over the union and its volume the sum.
  - `TestEveryCommitValidates` (review focus 2; `limits{Writes: 1}`): the pit and drain scenarios above and the island pit below. After every water step, `MarshalCheckpoint` then `RestoreCheckpoint` succeeds and the hashes match.
  - `TestWaterDeterminism` (G5): two runs of the pit scenario with the same seed match hash and events every tick; a different seed changes only RNG-driven fields.
- [ ] **Failing tests** (island, `water_island_test.go`; `placeCreature` puts the digger at the given feet cell).
  - `TestEnclosedPitKeepsTheNamedPool` (W5, review focus 5): a creature at (269,28,114) digs (268,26,114), then (268,27,114). At the next water step `wb_river_13` holds 10,125 L at 6366 mm with its anchor unchanged. No `wb_f` body appears in the event's `water.bodies` or `removed`, and `nextBody` is 2. Two steps later `wb_river_13` is back at 6375 mm.
  - `TestPondBreach` (G3): a creature at (277,16,266) digs (277,16,265): the pond reaches 73 cells at 370 mm, 6,750 L. From a fresh island, a creature at (275,16,266) digs (274,15,266): 368 mm.
  - `TestWaterIsConserved` (G4): the ledger identity holds after every step of the pond and pit runs.
  - `TestDigBesideTheSeaReadsFewCells` (review focus 4): a test helper turns a coastal sand cell at y16 face-adjacent to sea water into air. The pinned `coastCell` is the first such cell scanning x ascending at z = 256, found once and written as a literal. The next step reads ≤ 64 cells (`waterCost.CellReads`). Its event holds the cell with `body: wb_sea` and no entry in `water.bodies`, and the ledger moves only by the spring's 200 L.
  - Run `go test ./internal/world/ -run 'Spreads|Film|Pit|Drain|CreatureBlocks|MergeSurvivor|EveryCommit|WaterDeterminism|PondBreach|Conserved|BesideTheSea'`. **Expected:** FAIL.
- [ ] **Implement phase 3** from [The dirty-cell rule](#the-dirty-cell-rule), with I7–I11, I13, I15 and I16, under the write and chunk budgets. A merge relabels the absorbed body's cells through its chunk list, so the sea is never relabelled: it always survives. `cutWater` moves the anchor and drops falls; Task 7 adds the local split test to it. No scenario of this task cuts a body in two.
- [ ] **Run** the focused tests and `make test`. **Expected:** PASS. Commit `world: water spreads, drains, falls and merges`.

### Task 7 · Build into water, and splits with pending seeds

Build into water and splits share a task because the dam, the split's acceptance test, is a build into water.

**Files.** Create `internal/world/watersplit.go`, `watersplit_test.go` and `dam_test.go`. Modify `water.go` (phase 4), `waterpass.go` (`cutWater` runs `localCut`), `step.go` (`splits` in v7), `edit.go` (`checkBuild` and `completeBuild`, W7b and W12), `edit_test.go` (`TestBuildRefusals/water` becomes `last_cell`; `TestEditsNearWaterLeaveARestorableCheckpoint` keeps its edits, and its comment no longer says plan 4 refuses building into water) and `conservation_test.go` (a build into water replaces its body with the same volume).

**`damWorld(t, kind)`.** A 64 × 16 × 64 volume at origin (0, 0, 0), `blockMeters` 0.5: y0 bedrock, y1–y4 stone, air above. Basin W is x 1–29 and basin E is x 34–62, both z 1–62 and y 2–4, joined by a channel at y4, z 32, x 30–33. The channel crosses the chunk edge between x 31 and x 32. One body at 2375 mm, anchored at (1,2,1): `wb_pool` with its volume from `LitersAt`, or `wb_sea` when `kind` is `sea`. Wet bits come from `ContactWet`. Placement covers the volume less a 1-block rim. `ent_000001` stands at feet (32,5,31) carrying `block.stone` 2.

**Interfaces.** Consumes Task 6. Produces the Task 7 row.

- [ ] **Failing tests.**
  - `TestBuildIntoWater` (`workWorld`): from `TestMinimumDepthStopsAFilm`'s end state, build stone at (8,2,10). One `blocks_changed` (cause `build`): `{water → stone, wet: false}`, then the dry flip of (8,1,10); `water.bodies` has `wb_test` at 2 cells, 100 L, 1200 mm, anchored at (9,2,10). The next water step spreads into the depth waiter (11,2,10): `wb_test` is 3 cells at 1133 mm. `TestBuildRefusals/last_cell`: building into (8,2,10) of the one-cell pool is refused `cell_not_empty`.
  - `TestBuildIntoWaterSavesBeforeTheNextStep` (review focus 1): a checkpoint taken in the tick of that build, before the water step, holds the waiter and the dirty cells and restores. The restored run publishes the same flow event on the same tick.
  - `TestLocalCut`: cutting the middle of a straight 1-wide channel gives two representatives, ascending; cutting a cell whose neighbours join around it inside the 3×3×3 box gives none; cutting the anchor moves it to its smallest-index same-body face-neighbour.
  - `TestDamSplitsThePoolAcrossAChunkBoundary`: `build_block block.stone` at (32,4,32). Its `blocks_changed` (cause `build`) carries `wb_pool` with `pending [(31,4,32), (33,4,32)]`, the same volume and a level from `LevelOf`. The first water step publishes nothing: the search spends its 8,192 visits. The second publishes one flow event with `wb_f000001` (basin E side, `LitersAt` at the common level) and `wb_pool` (the remainder, no `pending`), with no cell changes. The ledger identity holds.
  - `TestDamScriptCheckpointsEveryTick` (W7b, G4, review focus 1): run the dam from the build's admission to two steps after the split, saving after every tick. Every checkpoint validates on restore. Each restored run, stepped in lockstep with the straight run, matches hash and events every tick. Repeat with `limits{Visits: 64}`: the split publishes later, and every save in between restores.
  - `TestSeaSplitCountsSeaOut`: on `damWorld(t, sea)` the dam cuts basin E off; it becomes `wb_f000001` with `LitersAt` at 2375 mm, and `SeaOut` grows by exactly that.
  - `TestPendingCapRefusesCuts`: with 64 seeds on `wb_pool` (built by a test helper), a build into it is refused `cell_not_empty` and changes nothing; a drain that would cut waits as `cap`.
  - `TestBodyCapKeepsComponentsPending`: at 256 bodies a resolved component stays pending, and a pour onto solid waits as `cap`.
  - `TestMaterialsAreConserved` passes with builds into water.
  - Run `go test ./internal/world/ -run 'BuildIntoWater|BuildRefusals|LocalCut|Dam|SeaSplit|PendingCap|BodyCap|MaterialsAreConserved'`. **Expected:** FAIL.
- [ ] **Implement W7b and W12 in `checkBuild` and `completeBuild`.** A water cell is buildable unless it is its body's last cell or the body has 64 seeds. Completion writes through `applyCells`, then `cutWater` with the local test, recomputes the level (re-queuing `depth` waiters on a rise), schedules scans, and puts the body replacement in the event.
- [ ] **Implement** `localCut` (a flood inside the 26 neighbours), pending seeds, the multi-source search per W6 with the `splits` state and its visited ranges, ID allocation from `nextBody`, litres per I4, and the caps.
- [ ] **Run** the focused tests and `make test`. **Expected:** PASS. Commit `world: build into water; bodies split through pending seeds`.

### Task 8 · The lake breach and production wiring

The lake breach waits for splits: draining y27 cuts the outflow arm off the lake (G2).

**Files.**
- World: `water_island_test.go` (the breach), `actions_test.go`, `water_bench_test.go`.
- Runtime: `cmd/runtime/main.go` (`productionSystems`), `cmd/runtime/main_test.go`, `internal/runtime/water_test.go`, `internal/runtime/staged_test.go` (`waterIsland`).

**Interfaces.** Consumes Tasks 4–7. Produces the Task 8 row.

- [ ] **Failing tests.**
  - `TestBreachOpensAWaterfall` (G2): a creature at (419,27,201) digs (419,26,202).
    - Step-indexed (I24): the first flow event adds `{at: (419,26,202), to: wb_river_03}` to the lake's falls, with the level still 5875. The second step lowers it.
    - Until the cut, the level never rises.
    - It reaches 5500 or less, and all 8 old falls close.
    - The drain splits `wb_lake` exactly once. The stranded part holds the 308 arm cells at y27 plus (419,26,202) and gets a `wb_f` ID. `wb_lake` keeps its ID and its anchor (348,25,154).
    - Until the cut, `wb_river_02`, `wb_river_03` and `wb_river_13` stay at 875, 1375 and 6375 mm. `wb_river_16` stays at 7875 mm on every step.
    - Every flow event has at most 256 written cells and 192 chunks, and validates.
    - The run comes to rest (no flow event for 120 steps) within 4,000 water steps of the dig.
    - Write the end state to `t.Log` and the task report: the bodies with their levels, volumes and falls; `nextBody`; and the step at rest. Compare it with G2's prediction, and report any difference; do not tune a rule to match.
  - `TestBreachCheckpointMidDrain` (G5, review focus 2): checkpoint at the first step where the lake's y27 count is strictly between 0 and 3,332, and again at the step of the cut, while the split is pending. Each restore validates, and the restored and straight runs then match hash and events on every step until rest.
  - `TestWaterIsConserved` also covers every step of the breach (G4).
  - `TestOakWalkEventsArePinned` also runs with `[WaterSystem{}, ActionSystem{}]` and gets the unchanged `oakWalkDigest`.
  - `TestProductionRunsWaterBeforeActions` (`cmd/runtime`): `withActions(productionSystems())` names `["water", "actions"]`.
  - `TestFlowEventsAreStamped` (runtime, `waterIsland(t, (277,16,266))`): the G3 pond dig through `CommandScript`. The flow event commits after the dig's events and is stamped: each listed chunk's revision and `Snapshot().Blocks.Revision` equal its seq, and `Snapshot().Blocks.Fingerprint` equals `BlockWorld(nil).Fingerprint`. Every event and frame validates.
  - `BenchmarkIslandBreachWaterStep` (G6): one water step from the state at the first drain step of G2 (cloned per iteration). Record ns/op for Task 12.
  - Run `go test ./internal/world/ ./internal/runtime/ ./cmd/runtime/ -run 'Breach|Conserved|OakWalk|WaterBeforeActions|FlowEventsAreStamped'`. **Expected:** FAIL.
- [ ] **Wire production.** `main.go` passes `productionSystems()`, which returns `[]world.System{world.WaterSystem{}}`, to `runtime.New`. `waterIsland(t, feet)` is `stagedIsland`'s pattern: the installed island with `ent_000001` moved to the centre of `feet`.
- [ ] **Run** the focused tests, `go test -race ./internal/world/ ./internal/runtime/` and `make test`. Then run `go test -bench BenchmarkIslandBreachWaterStep -run '^$' ./internal/world/` and record the number. **Expected:** PASS. Commit `world: the lake breach; runtime runs water before actions`.

### Task 9 · Observation water and the mind

**Files.**
- World: `observe.go` (`observedWater`, `observeCost.WaterColumns`), `waterindex.go` (per-column top water, I18), `observe_test.go`.
- Runtime: `observe_test.go`; regenerate `contracts/v1/fixtures/valid/Observation/dig-and-build.json`; hand-update `Observation/near-pond.json` to the projection's output.
- Mind: `apps/mind/src/openai/prompt.ts`, `apps/mind/test/{openai-provider,dig-build}.test.ts`; regenerate `DecisionRequest` and `DecisionProposal` fixtures where they embed an observation.

**Interfaces.** Consumes Tasks 1, 6. Produces the Task 9 row.

- [ ] **Failing tests.**
  - `TestObserveListsNearbyWater` (`workWorld`): `water` is `[{bodyId: wb_test, kind: pool, levelMm: 1400, flowing: false, nearest: (8,2,10), distanceMeters: <centre distance>, cellsInRange: 1}]`.
  - `TestObserveWaterOnTheIsland`:
    - at the pond, `wb_pond` comes first, flowing false, and `cellsInRange` counts its top cells within 18 m;
    - at (419,27,201) after G2's dig, `wb_lake` is flowing;
    - at most 8 entries, sorted by distance, then by ID.
  - `TestObserveCostIsBounded` gains `WaterColumns ≤ 5329` (73 × 73) at its three spots.
  - `TestObserveIsDeterministic` still holds.
  - `TestDigAndBuildObservationFixture` deep-equals the regenerated fixture.
  - Mind, "INSTRUCTIONS describe water": `INSTRUCTIONS` contains the line below; "the budgeted fixture stays within its grant" (`<= 12_000`) and the dig-build estimate (`<= 24_000`) still pass.
  - Run `go test ./internal/world/ ./internal/runtime/ -run 'Observe|ObservationFixture'` and `pnpm --filter @symbios/mind test`. **Expected:** FAIL.
- [ ] **Implement** `observedWater`: read the top-water columns within ±36 blocks of the feet cell, keep cells whose centre lies within 18 m, group by body, take each body's nearest cell (ties by volume index) and its count. `flowing` is `kind == spring || len(falls) > 0`.
- [ ] **Prompt.** Add exactly this line after the `cell:` line:

  ```text
  water: observation.water lists nearby bodies with levelMm and flowing (a spring, or a body with a waterfall). Digging beside or under water lets it flow. You wade in water one block deep; deeper water is not walkable.
  ```

- [ ] **Write the fixtures** with `SYMBIOS_WRITE_FIXTURES=1 go test ./internal/runtime/ -run TestDigAndBuildObservationFixture` and `SYMBIOS_WRITE_FIXTURES=1 pnpm --filter @symbios/mind test`, then run `make gen`. Run `make test`. **Expected:** PASS. Commit `world: observe nearby water; mind: a water line`.

### Task 10 · Viewer: decode `body`, incremental labels, surfaces in place

**Files.** Modify in `apps/web/src/scene/`: `blocks/{events,store,sync,ground}.ts` and their tests, `render/water.ts` and `water.test.ts`, `render/fireflies.ts` and its test, `render/island-scene.ts`, `blocks/test-authority.ts`.

**Interfaces.** Consumes Tasks 1–2. Produces the Task 10 row.

- [ ] **Failing tests.**
  - `events.test.ts` "decodes body on a cell that becomes water": the `CellWrite` carries `body`; a new water cell without `body` throws, which leads to a reload.
  - `ground.test.ts`:
    - "a flow event beside the sea relabels only its own cells" (review focus 4): `GroundStats.relabelledCells` equals the event's water writes; `bodiesLabelled` is 0.
    - "a merge relabels only the absorbed body": the count equals the absorbed body's cells.
    - "a split floods only the new body from its anchor".
    - "pending seeds label both components" (from `verifyWorld`).
  - `water.test.ts`:
    - "a level-only change moves the surface in place": `regionsBuilt` is 0, and the body's meshes move by Δlevel / 1000 m.
    - "a cell change rebuilds only the regions it touches".
    - "a volume-only change rebuilds nothing" (`sameSurface`).
  - `fireflies.test.ts` "fireflies over a body follow its level" (`changedBodies`).
  - `store.test.ts` "a wet-only change in a stamped neighbour chunk applies with no mismatch" (review focus 3): a `test-authority.ts` flow event whose water write sits at x = 15 and whose wet-only flip sits at x = 16 applies, and both chunks' fingerprints match their stamps.
  - Run `pnpm --filter @symbios/web exec vitest run src/scene/blocks src/scene/render/water.test.ts src/scene/render/fireflies.test.ts src/scene/fixtures`. **Expected:** FAIL.
- [ ] **Implement.**
  - The decoder copies `body` into `CellWrite`. `applyChange` collects the `CellBody` list, and the publication passes it on, undefined for a baseline or reload.
  - `Ground.update` labels written cells from `cellBodies` and clears air writes. It renames an absorbed body's ordinal within its own chunks, and floods only a new body from its anchor and pending cells over cells of its old ordinal. A baseline or reload relabels fully, as today.
  - The water rig keeps one mesh per (region, body). A change of level within the same level layer moves that body's meshes; a change of layer, or of cells, rebuilds the touched regions; the horizon is rebuilt only when the sea changes.
  - `island-scene.ts`: a flow publication with no solid or wet change skips the terrain remesh, `blockShadowGround` and the shadow invalidation.
- [ ] **Run** `pnpm --filter @symbios/web test` and `pnpm -r run typecheck`. **Expected:** PASS. Commit `web: label water per cell and move surfaces in place`.

### Task 11 · Viewer: fall particles and wet ground

**Files.** Create `apps/web/src/scene/render/falls.ts` and `falls.test.ts`. Modify `render/water.ts` (delete `fallSheets`, `DIRECTIONS` and the `falls` describe in `water.test.ts`), `render/island-scene.ts`, `blocks/mesher.ts` and `mesher.test.ts`, `scene/README.md`.

**`FALL_DEFAULTS`** (V3, for the look gate):

| Field | Value |
| - | - |
| `cube` | 0.0625 m (1/8 block) |
| `color` | `WATER_COLOR` mixed 40 % toward white |
| `head` | `levelMm(source) − bottom(at.y)` in mm, clamped to [125, 2000] |
| `perLip` | `round(16 · head / 375)`, clamped to [4, 32] cubes |
| `speed` | `0.5 · head / 375` m/s outward from the lip face, clamped to [0.2, 1.0]; gravity 9.8 m/s² |
| `life` | the fall time from the lip to the target's level |
| `seed` | FNV-1a of `"x,y,z,to"` of the fall |

**Interfaces.** Consumes Task 10. Produces the Task 11 row.

- [ ] **Failing tests.**
  - `falls.test.ts`:
    - "one emitter per fall lip": the island export gives 47 emitters, each at its lip face. The face is the first of ±x, ±z whose neighbour column holds the target body at or below the lip, as `fallSheets` chose.
    - "particles are deterministic": two rigs at the same `nowMs` give identical instance matrices.
    - "rate scales with the head": a source raised by 375 mm emits more cubes.
    - "a closed fall loses its emitter and a new one gains one": apply a publication whose lake body lost 8 falls and gained one.
    - "cubes cast no shadow and are not emissive": `castShadow` false and an unlit or Lambert material with zero emissive, off the bloom layer.
  - `mesher.test.ts`:
    - "a wet top is 0.75× the dry colour": a wet and a dry dirt top differ only by `WET_SHADE` in vertex colour.
    - "wet and dry tops do not merge".
    - The existing "at most two top tones and two side tones per material" still passes.
  - `water.test.ts` no longer mentions sheets; "rejects a fall whose target is not a body" moves to `store.test.ts`.
  - Run `pnpm --filter @symbios/web exec vitest run src/scene/render src/scene/blocks/mesher.test.ts`. **Expected:** FAIL.
- [ ] **Implement** `createFalls` with one `InstancedMesh` of unit cubes. Positions are a pure function of `(seed, i, nowMs)`, with no per-frame allocation. `apply` diffs emitters by `(at, to)`. Wire it into `IslandScene` beside the water rig. In the mesher, bit 28 of the face key is the face cell's wet bit, and `emitFace` multiplies its colour by `WET_SHADE`.
- [ ] **Run** `pnpm --filter @symbios/web test` and `pnpm -r run typecheck`. **Expected:** PASS. Commit `web: cube particle falls and darker wet ground`.

### Task 12 · Gate: breach stream, capture, live viewers, smoke, docs

**Files.**
- Create `scripts/examples/breach.json`, `cmd/runtime/breach_test.go`, `internal/runtime/breach_stream_test.go`, `contracts/v1/fixtures/streams/breach-the-lake.jsonl` (with its `expectations.json` entry) and `assets/captures/block-world-5/README.md`.
- Modify `apps/web/src/scene/fixtures/{replay-session.ts,contract-fixtures.test.ts}` (`REPLAY_STREAMS`, `STREAMS`), `tools/capture.ts` (`--breach`), `render/camera.ts` (a `breach` bookmark at (81.5, 5, −27) m, the dug cell), `tools/check-live-blocks.ts` (`--script`, `--until-rest`), `scripts/smoke.sh`, `apps/web/scripts/smoke-check.ts` (`--breach`).
- Docs: `AGENTS.md` (command row), ADR 0012, the spec, the roadmap.

**Interfaces.** Consumes every task.

- [ ] **Failing tests.**
  - `TestBreachScriptCompletes` (`cmd/runtime`): load `breach.json` through `loadCommands` and run it on the island with `productionSystems()` for at most 30,000 ticks. Every command is `completed`; the pond ends at 370 mm and 73 cells; the lake reaches 5500 mm or less, with the fall `{at: (419,26,202), to: wb_river_03}` seen in a flow event; the run is at rest by the end, and its bodies equal the end state that Task 8 recorded, which is pinned here as a literal; at least one `flow` event; the final snapshot fingerprint equals `BlockWorld(nil).Fingerprint`.
  - `TestBreachTheLakeStream` (`internal/runtime`): the staged G2 run with `waterIsland`, `Config.Now` fixed at `1_796_637_600_000`, the digger placed at (419,27,201) (the stream says so in its note, as `build-a-wall` says its builder carries cobble). Record from the dig's admission through the third flow event: the new fall, then two level drops. A run to rest would add megabytes to the generated `fixtures.ts`, which embeds every stream; the live check covers the full drain. Write island-walk's hello and snapshot (lines 1–2), then the run's committed events, renumbered from 42, re-stamped so that each chunk stamp's revision is the event's new seq (as `State.StampBlocks` stamps), and retimed after the snapshot tick with their spacing kept. Add a heartbeat every 20 ticks and one after the last event, with `blocks {revision, fingerprint}` from the runtime's state. The output must equal the committed `.jsonl`.
  - `contract-fixtures.test.ts`: `breach-the-lake` is in `STREAMS`; its decoded events applied onto the export end at the final heartbeat's fingerprint, and the revision equals the last `blocks_changed` seq.
  - `TestStreamFixtures` passes with the new expectation: `{result: "ok", finalRevision: <snapshot revision>, finalEventCursor: <last seq>, note: "island-walk's opening, then the lake breach of plan 5 G2 recorded from Go: the dig, the new fall and two level drops; the digger is taken to stand at (419,27,201)"}`.
  - Run `go test ./cmd/runtime/ ./internal/runtime/ ./tests/contracts/ -run 'BreachScript|BreachTheLake|StreamFixtures'` and `pnpm --filter @symbios/web exec vitest run src/scene/fixtures`. **Expected:** FAIL.
- [ ] **Write `breach.json`** (issuer `test_script`). First the pond (G3): `move_to` the feet cell (277,16,266), then `dig` (277,16,265). Then the lake (G2): `move_to` the feet cell (419,27,201), then `dig` (419,26,202). Pin each `move_to` by running `TestBreachScriptCompletes`.
- [ ] **Record** with `SYMBIOS_WRITE_FIXTURES=1 go test ./internal/runtime/ -run TestBreachTheLakeStream`, then run `make gen`. Add `breach-the-lake` to `REPLAY_STREAMS`.
- [ ] **Capture.** `capture --breach` loads `?stream=breach-the-lake&view=breach` at the replay's time scale 10. Per flow publication, it counts rAFs until `terrain.pending === 0 && ground.store === pub.store`, and fails above `EDIT_FRAMES = 2`. It also counts water and falls mesh swaps (`scene.water.group`, the falls rig's `stats()`). It records the lake's level and falls before and after from `scene.ground.store.waterBody("wb_lake")`, and takes `breach-before.png` and `breach-after.png` (the new fall's particles) in `apps/web/.captures/` (not committed).
- [ ] **Live check.** `check-live-blocks.ts --script scripts/examples/breach.json --until-rest` runs at `SYMBIOS_TIME_SCALE=4`. It waits, for at most 600 s, until no flow event has arrived for 5 s. It then asserts, for each of the two viewers:
  - it matches the snapshot's epoch, store fingerprint (so every body) and block revision;
  - its falls rig has an emitter for every fall in `/blocks` and none other;
  - zero reloads after its baseline.

  It also saves `breach-drained.png` (taken when the lake first reads 5500 mm or less: the old falls without particles, the drained y27 bank, darker where wet) and `breach-rest.png` at rest, both from the first viewer at the `breach` bookmark, in `apps/web/.captures/`.
- [ ] **Smoke.** `scripts/smoke.sh` runs a second runtime with `SYMBIOS_COMMAND_FILE=scripts/examples/breach.json`. `smoke-check.ts --breach` asserts, within 120 s of wall time at `SYMBIOS_TIME_SCALE=10`:
  - every command is `completed`;
  - `/blocks` shows the pond at 370 mm;
  - a flow event shows the lake at 5500 mm or less, with the new fall;
  - at least one `flow` event appeared;
  - the snapshot and `/blocks` fingerprints agree.
- [ ] **Run the proofs on this machine** (Apple M1 Max; say "not established on the M2"). Run `pnpm --dir apps/web exec node src/scene/tools/check-live-blocks.ts --script scripts/examples/breach.json --until-rest`, `pnpm --dir apps/web run capture -- --breach` and `make smoke`. Record in `assets/captures/block-world-5/README.md`:
  - frames per flow event (all ≤ 2) and publish time per event;
  - the G6 benchmark (ns per water step) and `BenchmarkApplyCells1024`;
  - emitter counts before the dig, after y27 drains (47 − 8 + 1 = 40 predicted) and at rest, each as measured;
  - the live check's output and any console errors;
  - the two captures, described for Jérôme's look gate: particles, darker wet banks, and the falls defaults (V3, V4).
- [ ] **Docs.**
  - ADR 0012 gains a "Water simulation (plan 5)" section covering W1–W4, W6, W7b, W9 and W15, with the spill law and its order. Task 2 already amended the codec rules (W1, W6, W7, W8).
  - The spec gets "Amendment, 2026-12-10 (plan 5)". It points to this plan's Decisions, and lists §6 (spill law, upstream order), §8 (the water list) and §10 (`breach-the-lake`, I20).
  - The roadmap relabels the contract versions (plan 5 is 3.0.0, plan 6 is 3.1.0; I22) and rewords the plan 5 gate per G. It marks done the plan 2 water-setter carry, the three "Decided → plan 5" items and the two plan 4 → plan 5 carries. It adds new carries:
    - plan 6: the pond entity's lily pads do not follow the pond's level;
    - plan 8: the drift stream; the M2 measurements of G6 and G7;
    - Wave 1A: drinking from a water body;
    - the look gate: the falls defaults and `WET_SHADE`.
  - `AGENTS.md` gains a row: "Breach the pond and the lake", `SYMBIOS_COMMAND_FILE=scripts/examples/breach.json go run ./cmd/runtime`, which says to watch `wb_lake` in `/v1/worlds/wld_island/blocks` and the `flow` events in `/v1/worlds/wld_island/events?after=0`.
- [ ] **Run** `make ci`, `pnpm --filter @symbios/web build`, `pnpm --filter @symbios/web run assets:check` and `pnpm --filter @symbios/web run fixtures:check`. **Expected:** PASS, with the Postgres tests reported as skipped. Commit `gate: plan 5 water flows, falls and agrees end to end`.
