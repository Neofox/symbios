# Block-world plan 6 · Buildings and nature

**Date:** 21 December 2026 · **Status:** approved by Jérôme on 21 December 2026; amended the same day by planning (see Found while planning), and the amendments confirmed by him · **Base:** `main` at `49da723`
**Roadmap:** [block-world plan 6](../plans/2026-12-08-block-world-roadmap.md) · **Style source:** the voxel-look study at `~/Documents/deepseek-harness/default-workspace/voxel-look-reference`

## Why

The world phases are closed. Before the creature phase starts, the creature needs a home it can live in and change, and the island needs the building grammar from the voxel-look study. Today the home is one authored mesh, the cabin entity `ent_000020`. It has no inside the creature can use, and it does not take part in the block world. Plans 7 (light, sky and camera) and 8 (integration) follow as separate designs.

## What Jérôme decided

1. **A pre-built home stays,** so the creature is not homeless. The cabin becomes a cottage built of blocks.
2. **The home is ordinary blocks.** The creature can repair, extend or take it apart, like anything it builds. No protected blocks.
3. **Ladders are a general tool.** The creature can craft, place and climb them.
4. **The ruins and large rocks become ordinary blocks.** The ruins are salvageable cut stone, and the boulders and sea stacks become stone.
5. **Every element's style comes from the voxel-look study.** That covers walls, roofs, brushes, fixtures, furniture, the ladder and rocks. Nothing is restyled by eye.
6. **Templates live in the island's source and are stamped at export** (approach A below).
7. Performance is measured on this machine and labelled so. The M2 host checks it later, at low priority.
8. **A ladder is a place to stand.** The creature can stop at any height on a ladder and act from there: place the next ladder above itself, dig, build or repair a roof.
9. **Placed objects can be picked up.** A new `pick_up` action returns a placed object to the creature's inventory: bed, table, lantern, stool, window, door, station or ladder. That frees the cells under it for digging, so no part of the home is protected in practice.
10. **No legacy assets (21 December, while planning).** The cabin model and the six converted prop models (ruin wall, watchtower ruin, ruined arch, stone altar, boulder, sea stack) are deleted, not kept. Nothing needs them; they were decoration.

## Goals

- **The cottage.** A block-built cottage stands where the cabin was. The cabin entity is deleted.
  - Walls of tiling panels, corner posts and a top plate.
  - A stepped roof with a one-block overhang, and ridge and eave lines that read.
  - The door, the windows and the lantern are separate fixtures with contrasting frames.
- **Furniture inside.** A bed, a table and a lantern are furniture entities, placed the way W6 places the stool. The bed takes over `sleep` and `rest` from the cabin. The lantern gives light the way a placed torch does.
- **The door.** A walk-through fixture standing in a gap in the wall. Walking goes through the gap; the door does not block it.
- **Windows.** The existing placeable `furniture.window`, set into wall gaps.
- **Ladders.**
  - A new craftable item, `furniture.ladder`, placed against a solid face. One ladder covers one block of height, and ladders stack.
  - Every ladder cell is a standing position. Walking steps up and down a run of ladders one block at a time, and steps off at the top, the bottom or any side cell it can reach.
  - Reach, sight, observation, actions and checkpoints all treat a creature on a ladder like one standing anywhere else. An interrupted climb leaves it on the ladder, and the next move starts from there.
  - A climb costs time like any other step: walking's route length counts the vertical distance on ladders.
  - It works anywhere: the cottage, the watchtower ruin, a cliff, the creature's own walls. A creature on a ladder can place the next ladder above itself.
- **Picking up.**
  - A `pick_up` action returns a placed object to the inventory.
  - It refuses when the object is out of reach, when the inventory is full, when a creature is using the object (resting, sleeping or standing on a ladder above it), or when a station has a job running.
  - Every refusal reason is reachable in tests.
  - The rule that refuses digging under an object stays as it is.
  - A picked-up object can be placed again like any placeable item. The door therefore becomes a placeable object, but it has no recipe in this plan.
- **Ruins and rocks.** Each becomes a block template stamped into the terrain at its current place: the ruin walls, the watchtower ruin, the ruined arch, the stone altar, the 28 large boulders and the 3 sea stacks. Their props are removed. The ruins use the cut-stone family; the rocks use the stone family.
- **Brushes and nine-grid edges, drawn by the viewer.**
  - Building materials draw with tiled side patterns anchored to world coordinates. Each pattern has 2–4 colours and repeats every 3–8 blocks.
  - Roof and wall edges (corners, eaves, ridge) follow a nine-grid rule derived from neighbouring blocks.
  - None of this is world state (block-world spec, 3D lead call 9).
- **Carried fixes from earlier plans:**
  - the pond's lily pads follow the pond's level;
  - tests for the converter's untested merge branches;
  - `convertIsland` split into merge, falls, at-rest, wet and encode phases;
  - entity footprints derived from voxel bounds. This covers only the new objects (door, windows set by templates, bed, table, lantern, ladder); see My calls below.
  - scenery IDs that stay stable across the re-export and are never reused.
- **Flora density** stays as ADR 0015 set it: individual fine plants on the 0.5 m grid. It is confirmed at the look gate, not reopened.

## Non-goals

- Day, dusk and night lighting, cloud shadows, the sky formula and shadow cascades. These belong to plan 7. (The cutaway moves into this plan; see My calls.)
- The integration pass and performance on the M2 host (plan 8).
- Crafting doors, blueprints the creature can read, multiple creatures, and any change to the mind.
- New block materials, unless a template cannot be drawn from the existing families. If one is needed, the builder adds it and flags it.

## Anti-goals

These fail the plan even if it works:

- Shipping, tracing or reskinning anything from the study's `models/` or `source/qb/`. The study GLBs are reference only. Every asset is original, built in the project's own pipeline, with no franchise names anywhere.
- Special-case blocks or hidden rules that make the home behave differently from other blocks.
- Styling by eye. Colours come from `analysis/palette.json` ramps, and proportions from `analysis/proportions.csv` and `BRIEF.md`.
- A starting world that cannot be rebuilt from source.
- Any loss of determinism, or a change to existing law outcomes beyond what the new island causes.

## Approaches

- **A · Templates in the island source, stamped at export (chosen).** Each structure is a small module beside `assets/source/terrain/island.terrain.ts` that emits its block cells and its fixture and furniture entities. The island converter stamps them into the chunks and removes the old props and entity. The island stays one generated export, rebuilt from source, and the Go loader keeps reproducing its fingerprints. Template tests are plain unit tests.
- **B · Blueprints as world data, stamped by the Go kernel at load.** A future creature could read the same format. Not chosen: the starting world would be defined in two places, and Go would stop reproducing the export's fingerprints.
- **Dropped:**
  - Building the house through the creature's own actions at tick 0. It needs stock and recipes, and makes the opening state depend on a script.
  - Hand-editing the exported file. It cannot be rebuilt from source.

## Constraints

- **Grid and walking.**
  - The 0.5 m block grid. A creature stands with four blocks of headroom and steps at most one block up or down (`internal/world/blocknav.go`).
  - The doorway must be at least four blocks high and one block wide.
  - The study's door is 4.5 blocks. Door height divided by creature height must be 1.2–1.4 (study rule).
- **The two densities.** Terrain and buildings are blocks. Fixtures, furniture and ladders are fine voxels (1/16 m in this project's pipeline).
- **The study's grammar.**
  - Wall brushes 8 × 7; roof brushes 6 × 3; stepped slopes.
  - Ramps shift hue, not only value; restrained palettes with saturated accents.
- **Contracts.** They change in place (ADR 0012): the ladder object and its recipe, the bed, table and lantern objects, the `pick_up` action with its reason codes, and anything the observation must report about ladders. The mind itself does not change. The protocol version bumps, and the three world manifests pin it.
- **The island bundle changes,** so a fresh store is needed. Saves made on the old island are refused, with no migration.
- **Current-only support.** The cabin entity and the converted props are deleted, not kept beside the new blocks.

## Gates

1. **Template tests:**
   - every roof slope is stepped and overhangs by one block;
   - corner posts and a top plate are present;
   - every normal is axis-aligned;
   - the doorway is clear;
   - the door-to-creature ratio is 1.2–1.4.
2. **Brush and palette tests:**
   - each building pattern has 2–4 colours and repeats every 3–8 blocks, anchored to world coordinates;
   - every building ramp's light and dark ends differ in hue.
3. **Walking and action tests:**
   - through the door;
   - up and down a stacked ladder, stopping mid-ladder, placing the next ladder from it, and stepping off at each end and to the side;
   - digging and building from a ladder, and an interrupted climb that resumes;
   - picking up each kind of placed object, then digging the cell it stood on;
   - refusal of a ladder placed in open air or on a broken run;
   - determinism and checkpoint restore with ladders placed;
   - every new refusal reason reachable.
4. **A scripted trip on the new island.** It runs from spawn:
   - sleep in the bed;
   - salvage cut stone from a ruin wall;
   - craft and place ladders against the watchtower ruin and climb it;
   - dig one wall block of the cottage and rebuild it;
   - pick up the table, dig the floor block under it, then put both back;
   - climb a ladder against the cottage and replace one roof block from it.
   - It is replayed exactly from seed plus command log in World Lab.
5. **Re-run on the new island,** because the island changed:
   - `verify-island` on the five gate climates and the repeat;
   - the workshop trip, re-scouted if its route crosses a changed cell, then `verify-workshop`;
   - the W5 scarcity trip, since there is more stone to salvage;
   - finally the full W7 suite (177 runs, with the home trip).
   - Only zero exits count. A failed criterion is reported, not loosened.
6. **`make test`, `make smoke`, `make race`,** and `make db-test` against local Postgres.
7. **Look gate:** Jérôme approves captures and a viewer session of the island, home and cottage bookmarks by day, including the inside of the cottage and the watchtower ruin.
8. **Performance on this machine, labelled so.** Measured and reported, not blocking; a regression worse than 20% is flagged.
   - cold load;
   - whole-island GPU time against today's build;
   - island headless ticks per second against `main`.

## What is left to the builder

These are the builder's calls, to be flagged in the plan:

- the cottage's exact layout within the grammar and the old footprint's surroundings;
- which material family each part uses;
- whether boulders use `stone`, `rock` or `granite`;
- the template module format;
- how the converter's split falls;
- the ladder recipe, which I propose as planks and rope at the workbench;
- the bed, table and lantern recipes, if any. They are pre-placed; making more is optional.

## My calls (Jérôme to check)

- **Footprints from voxel bounds, narrowly.** This applies only to the new objects. Every existing asset keeps its hand-set footprint, because 47 of 83 differ from their voxel bounds (every tree trunk against its canopy). Changing them would move vegetation and walking results, which the anti-goals forbid.
- **The cutaway moves from plan 7 into this plan.** Deleting the cabin removes today's per-asset roof cutaway, and nothing marks roof cells in chunk meshes. The rule is generic and works for any building, including the creature's own:
  - while the creature is under solid blocks and the camera is near, the viewer opens a see-through bubble about it, followed or not: a round hole in the roof and walls between it and the camera, with furniture kept whole (Jérôme, 22 December 2026, instead of the level slice first built here);
  - it cuts automatically when the creature is inside, as today.
- **Door height.** The creature is 33 voxels (2.06 m, 4.1 blocks). The study's ratio of 1.2–1.4 therefore needs a door of 5–5.75 blocks: a doorway gap 6 blocks high, walls at least 7 blocks and a top plate. The ratio wins over the literal "4.5 blocks".
- **The bed, table and lantern** are workshop objects with placed item types, so the work-light rule and the placement checks apply to them unchanged.
- **Gate 8 measures and reports; it does not block.** Performance is low priority for now (Jérôme), so the results are reported with the machine named. A regression worse than 20% is flagged for a decision, not silently accepted.

## Found while planning (21 December 2026)

The code contradicts five lines above. These are my calls unless Jérôme overrides them, and the [execution plan](../plans/2026-12-21-block-world-6-buildings.md) follows them.

- **"The mind does not change."** Adding `pick_up` to the action kinds forces three mechanical edits, with no new logic:
  - a case in the mind's exhaustive `toAction` switch (`apps/mind/src/openai/draft.ts`);
  - the word `pick_up` in its action list (`apps/mind/src/openai/prompt.ts`, which a test requires to name every kind);
  - a clip case in the viewer's `clipForActivity`.
- **Walk-through objects.** `TestW6IslandPlacements` and the asset authoring check require every workshop object to block walking and to stand on solid ground. They now apply to blocking objects only. The door is walk-through. Ladders keep their own support rule:
  - a solid block behind each ladder cell;
  - a solid block or another ladder below it.

  A non-blocking object may overlap a creature's body; every other obstacle check is unchanged. Digging a ladder's mount block is refused (`would_unsupport`), so a checkpoint can never hold an unsupported ladder.
- **Objects without recipes.** The W6 catalog audit calls the door, bed, table and lantern dead ends. It now counts an opening placed object as a source through `pick_up`, and the door keeps no recipe.
- **Scarcity.** W5's scarcity trip runs on a synthetic plot, so it cannot measure the ruins' extra stone. It is still re-run, because the bundle changed. Separately, an island stone census reports the stone the creature can obtain before and after, by distance from home. That is a report, not a criterion.
- **Suite size.** The home trip joins the full W7 suite as one row, so the suite has 177 runs. The `_close-w4` evidence overlay becomes historical: it compares the W7 report with a suite of 176 runs, and the home trip is the 177th. It runs from checkout `49da723`. *(Corrected 22 December: this line first blamed a moved end tick, but the workshop trip was not re-scouted and its end tick did not move.)*
- **Further calls:**
  - **Entity IDs:**
    - The opening objects take `ent_000032` upward, in a fixed order, so the first placement is still `ent_000002`.
    - `pick_up` of an entity whose ID is above the allocation counter moves the counter past that ID, so no ID is issued twice in a world.
  - **Deleted with their uses (Jérôme's decision 10):**
    - the cabin asset and the six converted prop assets;
    - their manifest scenery entries: the `scenery.boulder` kind goes, and the others leave the landmark and decor lists;
    - the viewer's per-asset roof cutaway, which only the cabin used;
    - the cabin that stood as the shelter entity in the World Lab hydrology `cover` case. *(Corrected 22 December: this line called the entity decorative. It is the subject of the `entity_cover` criterion, which asks whether an entity alone keeps rain off its ground. The entity is back, with the asset `furniture.table`.)*

    The `structure` entity kind stays as a contract category.
  - **Placement and geology without the old props:**
    - The terrain source keeps computing the old positions and footprints, with each footprint held in its template module, and emits stamps instead of props. The forest, founders and plants therefore do not move.
    - `tools/island-sync.ts` writes one `geology.protected` box per converted-prop stamp (ruins, boulders and sea stacks), from bedrock to the stamp's top. Geology leaves those columns as it does under today's props. *(Amended 21 December while building: the ruins need the box too, and a stamp leaves out any cell that would cover the open face of ground outside its box, so ore veins elsewhere stay where they were.)*
    - The ruins and the cottage have building-material tops, which geology already skips.
  - **Ladder recipe:** a hand recipe, 2 planks and 1 rope for 4 ladders. A creature needs ladders before it has a workbench.
  - **Lily pads:** the pond asset's change lands with the other asset changes, before the island bundle is frozen.
  - **Doorway width:** 2 blocks, the creature's footprint, so the creature does not clip the frame. The spec's minimum was 1 block.
  - **A look check comes before the long gates.** Jérôme sees the cottage, ruins, rocks and brushes after the island is stamped and before the workshop re-scout and the hour-long gates. His approval freezes the island bundle.
  - **The see-through bubble** applies only when the creature is enclosed or in the doorway of the house that hides it, so the roof stays drawn under an eave or on a ladder during a roof repair.

## Risks

- **The workshop trip's route.** It runs past the yard and may need re-scouting, as in W2.2.
- **More salvageable stone weakens W5's scarcity.** The scarcity trip measures it, and the result is reported as found.
- **Ladders touch walking, the hottest code in the kernel.** Ladder cells become standing positions, so the standing index must take them from placed entities as well as from blocks and static props. The headless throughput comparison measures the cost.
- **`pick_up` is a new action in the creature's world.** Its admission must agree with every rule that reads placed objects: work light, station jobs, rest and sleep, and ladder support.
