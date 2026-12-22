# Block world: an island creatures can dig, build and reshape

**Status:** design, 2026-12-08. Decided with Jérôme in conversation. Written by the 3D lead for every owner it touches (foundation, 1A, 1B, 1C, 1D, 3D). Nothing here is implemented yet.

## Amendment, 2026-12-08 (Jérôme)

These decisions override the rest of this document where they conflict.

- **The whole design is built now, as the project's base.** One executor builds every owner's part: fresh agents per task, reviewed per task. The per-owner phases of §12 are replaced by [the roadmap](../plans/2026-12-08-block-world-roadmap.md). The ownership table in `AGENTS.md` is suspended for this work.
- **No legacy.** The heightfield is deleted as soon as its last consumer has moved, not kept behind a flag. That covers `TerrainData`, the terrain v3 contract, the Go terrain navigation, the heightfield mesher and the 1 m grid. The roadmap names the plan that deletes each piece.
- **Contracts change in place in `contracts/v1`, removals included.** Each plan bumps the version. There is no `v2/` directory and no migration of stored data. ADR 0012 records the policy.
- **The voxel study is applied, and checked.** The roadmap maps each study rule to the plan that applies it and the test or capture that proves it. Every agent brief carries the study's notice rules: nothing from its `source/`, `models/` or `reference/` folders enters the repository, and the reference game is never named.
- **Settled by the foundation calls in ADR 0012 (plan 1).** They replace the matching open points above.
  - A dense `Uint16Array` volume is 42 MB, not 21 MB (§10). Stores keep a uniform chunk as one value.
  - Chunks within the volume use the same order as cells within a chunk: x fastest, then z, then y.
  - A chunk's blocks travel as base64 of little-endian `uint16` pairs `(material, run length)`. Wet cells use the same encoding.
  - Water levels are integer millimetres and volumes integer litres (one block holds 125 L). Hashes and the simulation stay exact.
  - The fingerprint bytes are fixed in ADR 0012 and covered by test vectors that Go and TypeScript share.
  - Material indices are positions in the world manifest's material table. The table is append-only.
  - Two ground materials are added, `autumn_floor` and `pond_bed`, so the converted island keeps its autumn wood and pond beds.

**Art and technical reference:** the voxel-look study at `~/Documents/deepseek-harness/default-workspace/voxel-look-reference`. It covers `BRIEF.md`, `analysis/style-guide.md`, `analysis/lighting.json`, the brush and prototype entries in `source/INDEX.csv`, and Jérôme's notes on the reference game's geometry, water and lighting. Jérôme asked that the study inspire this design "A LOT". Its rules apply wherever this document is silent. The study is visual and technical reference only: its models, textures and names are never shipped (`NOTICE.md`).

## Amendment, 2026-12-09 (plan 4)

Plan 4's decisions D1–D3 amend the Non-goals line about choppable trees. The forest's trees, and every other static prop of the export, are **clearable scenery with persistent IDs, not entities**. Each prop has a `scn_NNNNNN` ID, numbered in export order and never changed or reused. A manifest table of scenery kinds says which props can be cleared (destructive, for logs, stone or reeds) or gathered (non-destructive, for apples, reeds, stone, clay or ore). Trees stay non-block objects with identity; later species may adopt them by ID. The resource oak stays an entity, and resource-entity `gather` stays out of plan 4.

## Amendment, 2026-12-10 (plan 5)

Plan 5's [Decisions](../plans/2026-12-10-block-world-5-water.md#decisions-ruled-2026-12-10), with their interpretations and the controller's rulings, amend this design. ADR 0012's "Liquid simulation (plan 5)" section records the result.

- **§6 Water.**
  - **Spill law** (W3). A body with lips spills only the volume above its spill level, the bottom of its lowest lip's layer plus 375 mm, at most 625 L per lip cell per step. This replaces "at a bounded rate". At rest every pool passes on exactly what it receives, so the export emits nothing.
  - **Upstream order** (W3). The spill pass runs in descending start-of-step level, then ascending ID, so the spring's water reaches the sea within one step. This replaces "bodies are processed in ascending ID" for that pass; the other passes keep ascending ID and volume-index order.
  - **Cadence** (W9). Water steps every 5 ticks (2 Hz) and moves 5 ticks' worth of litres, not "on each tick".
  - **Liquids as data** (L1–L3). A fluid material's `liquid` entry gives its minimum depth, spill head, lip rate, step and whether it wets. Water is one such liquid, and the simulation core holds no water constant.
  - **Inputs** (R1). The world exposes explicit liquid inputs (litres per step over an area) for a later weather system; plan 5 only exposes and tests them.
  - **The volume edge** (I13, as amended by Task 6's ruling). The edge is a wall for every liquid: a finite body joins the sea only by face contact with sea cells. This replaces "everything outside the volume counts as sea".
- **§8 Perception.** The `Observation` lists the water bodies within vision (18 m), at most 8, nearest first, then by ID. Each entry gives `bodyId`, `kind`, `levelMm`, `flowing` (a spring, or a body with at least one fall), `nearest` (its nearest surface cell), `distanceMeters` and `cellsInRange` (O1). The prompt's water line (O2) was dropped by Jérôme on 2026-12-10, because the mind waits until the world is finished.
- **§10 Renderer and assets.** The recorded stream is `breach-the-lake`, not `breach-the-pond` (I20). The pond sits at the sea's 375 mm with no lower ground within 30 m, so its breach lowers it (to 370 mm, G3) but can never open a waterfall. The lake's breach opens one (G2). The stream records the dig, the new fall and two level drops; the run to rest is covered by the live two-viewer check and `TestBreachScriptCompletes` (I25). Waterfalls are cube particle emitters, and wet ground is drawn at 0.75 of its colour (V3, V4); both are defaults for Jérôme's look gate.
- **The gate** (G). Breaching the pond lowers it; breaching the lake opens a waterfall and lowers the lake, as plan 5 records. On the island that lowering is transient: the lake drained its y27 layer to a lowest 5486 mm (releasing 321,597 L), then the spring refilled it to 5875 mm, with the dug cell left as its own small body `wb_f000002` and the lake holding 750,188 L with 9 falls. Jérôme ruled to keep the island as it is (G2 option A).

## Why

Creatures will evolve on the island, discover things, and build and destroy. They need to reshape the world itself, not only place prefab objects on a fixed landscape. Jérôme's words: the creature "should be able to fully update the world (build stuff destroy stuff etc)", and houses "should be based on the voxel stuff (building blocks)".

This reverses one line of `docs/architecture.md` §5 ("Voxel art does not require a fully destructible voxel engine… data-driven grid-aligned construction"). Jérôme is making that change as the owner.

The viewer exists so Jérôme can watch what is going on. **The backend is the only source of truth.**

## Decisions already made (by Jérôme)

| Topic | Decision |
| - | - |
| Scope of editing | **Everything is blocks, ground included.** Dig, mine, tunnel, build and demolish anywhere. Caves and overhangs are possible. |
| Block size | **0.5 m cubes.** The sprout (1.875 m) is 3.75 blocks tall and the cottage doorway (2.19 m) is 4.4 blocks, close to the study's 3.3 and 4.5. Today's 0.5 m height step carries over. |
| Source of truth | **Backend only.** Viewers download the world from the backend and apply its numbered changes. They never generate, predict or edit world state. Any number of viewers can watch; nothing travels from a viewer back into the world. |
| Who edits | **Creatures, through the world.** The creature's mind chooses to dig and build in this project, not only scripted commands. |
| Contracts | **Updated in place.** We are early in development: change `contracts/v1` without a `v2` directory or a migration of stored data. Foundation bumps the version number. |
| Look | Two densities, as in the study: chunky blocks, with fine-voxel creatures, furniture, plants and fixtures. **Less noise, more contrast** than today's island. |
| Geometry, water, light | **Follow the study** (below): axis-aligned cubes only, coarse simulated water with a flat surface, and lighting with no light propagation. |
| Gap-filling proposals | Approved as a set ("lgtm"): conserved materials, trees and plants stay living entities, ruins and the cottage become blocks, one-block climbing with 4 blocks of headroom, the world size below, automatic conversion of today's island. |

## Goals

1. **One authoritative block volume** in the Go world. Creatures change it only through validated actions on simulation ticks.
2. **The mind can choose to dig and build.** It sees enough of the blocks around it to decide.
3. **Materials are conserved.** Digging puts the block into the digger's inventory as an item, and building uses one up. Crafting turns raw materials into building materials.
4. **Water behaves like the study's:**
   - bodies have a level and a finite volume;
   - opening a bank lets water flow and the level drop;
   - overflowing a lip makes a waterfall;
   - bodies that meet merge;
   - wet ground is tracked.
5. **Every viewer shows exactly the backend's blocks and water.** A viewer that falls behind catches up, and a viewer that disagrees finds out and re-downloads. It is never silently wrong.
6. **Today's island converts automatically**, with no landscape work lost.
7. **The island reads like the study:**
   - flat colour per block face, patterned building materials, stepped roofs;
   - calm ground, strong warm/cool light;
   - buildings made of visible parts.

## Non-goals

- Viewer-side editing, prediction or local simulation of any kind.
- **Sloped or non-cubic geometry, ever.** This is a permanent rule from the study, not a v1 limit (see Geometry).
- **Light propagation.** No flood-fill lighting, lightmaps, GI or bounce, as in the study.
- Structural physics. A block left hanging stays where it is, as in the study.
- Particle or wave fluid simulation. Water is coarse regions and levels.
- **Building blueprints in this project.** In the study, a builder plans a whole building with a roof brush (slope, gradient, maximum height) and workers fill it in. Here, creatures place one block per action. Blueprints are a follow-up for 1A and 1C.
- Turning the forest's 1,000+ decorative trees into choppable entities. Wood comes from the existing resource oak for now. *Amended 2026-12-09 (plan 4):* trees are clearable scenery with persistent IDs, not entities; clearing them yields logs (see the amendment above).
- Procedural worlds beyond the island.

## Anti-goals (fail even if it works)

- The viewer showing a block or water level the backend does not have, or silently missing one.
- Any part of the world generated or derived twice (in Go and in TypeScript) where the two could disagree.
- One mesh or draw call per block.
- Per-block colour noise. The lesson from today's island is that calm reads better.
- Copying the study's models, textures, brush files or names. Its grammar, proportions, palette logic and light numbers are what we use.

## Constraints

- **Ownership (`AGENTS.md`).** Each owner implements their part:
  - contracts, ADR and architecture text: foundation;
  - world engine, navigation and water: 1A;
  - saving: 1B;
  - the mind: 1C;
  - endpoints and stream: 1D;
  - renderer, block looks, island export: 3D.
- **Determinism (`internal/world`).** Fixed step, `world.Rand` only, ascending iteration. Edits and water flow happen only on ticks, with bounded work per tick.
- **The state hash must not hash 21 MB per tick.** Use per-chunk fingerprints maintained on edit.
- **ADR 0005 cursors stay** (epoch, revision, seq). Block and water changes are durable events.
- **ADR 0011's "one island input" principle stays.** The art pipeline authors the starting world, and the backend loads it. The viewer no longer reads that file; it gets the world from the backend.
- **No live OpenAI calls** in tests, CI or smoke. The mind's dig and build decisions are tested through the mocked `ResponsesClient`.

## Approaches considered

| | How the world reaches the viewer | Trade-off |
| - | - | - |
| 1 | Both sides build the starting world from the shared island file; edits flow as events | Small messages, but the starting world is derived twice. **Rejected:** Jérôme wants the backend as the only source of truth. |
| 2 | Viewer downloads chunks by revision on every change | Simple, needs no history. But a single dig re-downloads a whole chunk, and change notices duplicate what the event log already does. |
| 3 | Viewer first from recorded fixtures, simulation later | Fastest to see. But the data shape gets designed blind, and nothing live can dig until phase 2. |
| **Chosen** | **Download on connect + numbered change events + chunk fingerprints** | The backend sends the whole world once (about 1–2 MB compressed), then each change as a durable event on the existing stream. Fingerprints make drift detectable. This reuses ADR 0005's snapshot, events and backfill machinery. The viewer is development-only, built against recorded fixtures while Go implements (the speed of 3 without designing blind). |

## The design

### 1. World volume and coordinates

- **Block** = 0.5 m cube. Block coordinate `(bx, by, bz)` is an integer. World position of its minimum corner is `origin + 0.5 · (bx, by, bz)`.
- **Extent:**
  - 512 × 512 columns covering today's 256 m island, with the origin at (−128, −8, −128) m;
  - 80 layers, from 8 m below sea level to 32 m above (`by` 0–79, world y = −8 m + 0.5 · by);
  - about 21 million cells.
  - The bottom layer is unbreakable bedrock.
  - Today's terrain spans −1 m to 23 m, and the build cap stays at 24 m (absolute).
- **Chunks:** 16 × 16 × 16 blocks (8 m cubes), giving 32 × 32 × 5 = 5,120 chunks. A chunk is the unit of storage, download, fingerprinting and meshing.
- **The navigation and placement grid becomes the block grid** (0.5 m cells, 512 × 512). Entity footprints and construction anchors are expressed in blocks: a 1 m × 1 m furniture footprint becomes 2 × 2. This supersedes ADR 0003's 1 m cell and ADR 0011's static heightfield (foundation writes the superseding ADR).

### 2. Geometry (from the study)

- **Everything solid is an axis-aligned cube.** World blocks are 0.5 m cubes. Fine detail is made of 1/16 m voxel cuboids. There are no sloped faces, no diagonal planes and no arbitrary meshes anywhere.
- **Stairs** are stepped blocks. A creature climbs one block at a time (section 7). There is no stair asset.
- **Floors and slabs** are ordinary blocks of a floor material. There is no thin primitive.
- **Roofs** are stepped blocks. A roof's diagonal silhouette is a staircase of blocks, and its look comes from a roof material's nine-grid tiles (section 10).
- **Ladders** are a separate fine-voxel fixture entity. A ladder lets creatures climb straight up the blocks it is placed against (section 7). The study's ladder is its own lattice model with ladder logic; ours is original.
- **Beams, rails, rope, trim, doors, windows, lanterns and furniture** are fine-voxel props and entities placed against blocks. That is where the study's sub-block detail lives.

### 3. Materials

A versioned **block material table** lives in the world rules (world manifest, foundation schema; 1A owns values). Each material has:
- a stable slug and a small integer index (the stored value);
- a category: `air`, `ground`, `building`, `fluid` or `bedrock`;
- whether it can be dug, and the dig duration;
- the item it yields when dug (`ItemStack.itemType`, e.g. `block.stone`);
- whether it can be placed;
- whether it gets wet.

Air is index 0.

Starting set (1A may extend):

| Category | Materials |
| - | - |
| ground | grass, meadow grass, forest floor, glade moss, dirt, sand, dune sand, clay, stone, rock, ore, marsh, path (packed dirt), tilled soil |
| building | plank, log, cobble, cut stone, brick, clay tile, thatch |
| fluid | water (moved only by the water simulation; never dug or placed directly in this project) |
| bedrock | bedrock |

- Grass-type materials yield `block.dirt` when dug. Path and tilled soil yield dirt.
- Building materials come from crafting recipes, using the existing `recipes` mechanism: log → plank, stone → cobble or cut stone, clay → brick or clay tile, reeds → thatch.

What a material **looks like** (colours, patterns, nine-grid tiles) is not in the contract. It lives in the 3D side's block look file (`assets/source/blocks/`), keyed by slug.

### 4. Actions (contract: foundation; behaviour: 1A; decisions: 1C)

- **`dig`**: target one block within reach (proposed 2.5 m from the creature's position to the block centre).
  - Duration comes from the material.
  - On completion: the block becomes air, and the yielded item goes into the digger's inventory.
  - If the block held back water, the water simulation takes over from the next tick (section 6).
  - Refused when:
    - the block is not diggable;
    - the inventory is full;
    - the block is beyond reach;
    - removing the block would leave an entity or a static prop unsupported. For example, the block under a bed or a growing plant must be cleared first.
- **`build_block`**: place one block of a material the creature carries, at a cell within reach.
  - Placing into water is allowed: the block displaces the water, and the water simulation rebalances.
  - Refused when:
    - the cell is not air or water, or the material is not placeable;
    - none of the cell's six neighbours is solid;
    - the cell intersects an entity, a static prop or a creature's body cells;
    - the cell is above the height cap or outside placement bounds.
- **Existing actions keep their meaning.** `place` still places furniture and fixture entities, which now includes ladders. `craft` uses recipes, which now include block materials.
- **The mind:**
  - `dig` and `build_block` join the decision schema's actions;
  - 1C covers them in prompts, in the rule-based fallback and in mocked tests.

### 5. Durable events and the change format

- New `WorldEvent` payload **`blocks_changed`**:

  ```jsonc
  {
    "type": "blocks_changed",
    "cause": "dig",                                    // dig | build | flow | admin
    "changes": [{ "b": [301, 37, 255], "from": "stone", "to": "air" }],
    "chunks": [{ "c": [18, 2, 15], "revision": 12, "fingerprint": "9f2c…" }]
  }
  ```

  - `changes` is ordered and applied in order. `from` lets the viewer check its own state before applying.
  - `chunks` lists every chunk touched, with its revision and fingerprint **after** the change. The usual `actorId`, `subjectIds` and `correlationId` (the command) identify who did it.
  - Water spreading into or leaving cells is a `blocks_changed` with cause `flow`.
- New payload **`water_changed`**: carries the bodies whose level, volume or waterfall channels changed in that tick (section 6), with their new values.
- One `blocks_changed` per completed action. Flow changes for a tick are coalesced into at most one `blocks_changed` and one `water_changed`.
- *Amended 2026-12-09 (plan 4 settles the format):* there is no separate `water_changed`. A `blocks_changed` also carries the replaced water bodies and the IDs of removed ones, so one seq covers a breach that changes both cells and bodies.
- Per ADR 0005 rule 4, events commit before the creature's pose and activity deltas that refer to the result.

### 6. Water (1A, from the study)

The study uses a coarse hydrology simulation with a flat surface, not a particle fluid. We do the same:

- **Bodies.** A water body is a connected region of water cells with:
  - a **level** in metres, which may sit inside its top block;
  - a **finite volume**;
  - a list of **waterfall channels**.
- **Sources and sinks.**
  - The **sea** is an infinite body at a fixed level of **0.375 m**. Today's 0.25 m does not sit inside a block's top; 0.375 m gives the identical coastline (ground at 0 m is under water, ground at 0.5 m dry), and only the drawn surface rises 1/8 m.
  - The **spring** that feeds the river is an infinite source with a fixed inflow.
  - Everything outside the volume counts as sea.
    *Amended 2026-12-10 (plan 5, I13):* no; the volume edge is a wall for every liquid, and a finite body joins the sea only by face contact.
- **Flow, on each tick, with bounded work:**
  - If a body's region touches air at or below its level, water moves into those cells at a bounded rate. These are the study's pressure channels.
  - Volume is conserved, so the body's level drops.
  - Water that reaches a lip with lower ground beyond it forms a **waterfall channel**. The channel carries volume to the body below at a bounded rate.
  - Two bodies whose regions touch **merge**.
  - A body that drains to nothing is removed.
- **Contact wetness and soil moisture.** *Amended 2026-12-11 ([W3](2026-12-11-world-3-hydrology-design.md), retaining plan 5 contact).* A wettable block is wet exactly while at least one face neighbour contains a wetting liquid. Recompute contact on each edit or flow. Root-zone moisture persists separately and changes only through accounted transfers. Roots and lingering ground colour use that field. The contact bit has no timer.
  The last contact clears immediately, even on saturated soil. Both codecs still check all six faces. Wet-only changes, the run encoding and block fingerprints stay as specified in [ADR 0012](../../adr/0012-block-world.md). A pool keeps its last cell until zero whole litres remain. Any sub-litre remainder stays at that surface, available for evaporation or transfer without setting a contact bit.
- **Today's island** converts to:
  - the sea;
  - the spring-fed river, as bodies at today's levels (.375 and .875 m) joined by waterfall channels where today's falls are;
  - the lake and pond as finite bodies.

  It must start at rest: no flow on tick 1. The export checks this.
- **Determinism:** bodies are processed in ascending ID, and cells in a fixed order. The same edits give the same water.

### 7. Navigation (1A)

- **Standable cell:**
  - an air block with a solid block below and 4 air blocks of headroom (2 m, for the 1.875 m sprout);
  - not water deeper than one block (creatures wade in shallow water and do not swim in this project);
  - not inside an entity's or static prop's blocking footprint.
- **Moves:**
  - cardinal steps to a neighbour at the same level, or one block up or down;
  - up and down cost more;
  - a **ladder** fixture makes the column in front of it climbable, up to the ladder's height;
  - no diagonal moves.
- **Tie-break order:** N, E, S, W, then up, then down. This stays deterministic.
- **Caves and tunnels** are just standable cells under solid blocks. Bridges are building blocks with air or water beneath.
- **Index maintenance:** the index updates per changed chunk after each edit or flow, never as a full rebuild per tick. Routing stays a query on a snapshot, as today's `State.Navigation()` is.
- Movement and the `move_to` lifecycle from the current Go slice carry over. Contact height becomes the top of the standing block.
- The review's large-target finding applies: the default `move_to` arrival must be measured from the target's footprint edge, not its centre.

### 8. Perception (1A/1C)

The mind cannot see 21 million blocks. The `Observation` gains a bounded list of **nearby exposed materials**:
- the nearest exposed block of each material within vision range, with position and count in range;
- capped at about 16 entries;
- plus nearby water bodies, with their level and whether they are flowing.

Blocks are never entities and never get entity IDs. 1A and 1C settle the exact shape.

### 9. Download and drift detection (1D, foundation schema)

- **`GET /v1/worlds/{id}/blocks`** returns the whole world at a known point in history:

  ```jsonc
  {
    "format": 1,
    "eventCursor": 1234,
    "volume": { "origin": [-128, -8, -128], "blockMeters": 0.5, "size": [512, 80, 512], "chunk": 16 },
    "materials": ["air", "grass", "dirt", "stone"],    // slug list; index = stored value
    "chunks": [{ "c": [0, 0, 0], "revision": 0, "fingerprint": "…", "runs": [3, 0, 4093, 18] }],
    "water": [{ "id": "wb_lake", "level": 5.875, "volume": 1234.5, "falls": [] }],
    "wet": { "chunks": [] },                            // wet cells per chunk, same run encoding
    "props": [{ "assetId": "flora.oak_tree.large", "x": 12.5, "y": 6.0, "z": -40.25, "rotation": 1 }],
    "scatterSeed": 1234
  }
  ```

  - `runs` are pairs of `(material index, run length)` in a fixed in-chunk order (x fastest, then z, then y). The order is specified once and used everywhere.
  - Chunks that are entirely air may be omitted.
  - Served gzip-compressed. JSON keeps the generated-validator pipeline. If measured too large, a binary encoding can come later.
- **`GET /v1/worlds/{id}/blocks?chunks=x,y,z;…`** returns only the listed chunks, in the same shape and with the same `eventCursor` semantics.
- **Snapshots and heartbeats** gain `blocks: { revision, fingerprint }`:
  - `revision` is the seq of the last `blocks_changed` event (no `water_changed` exists, amended 2026-12-09);
  - `fingerprint` is the world fingerprint, defined as SHA-256 over the 5,120 chunk fingerprints in chunk order, then the water bodies in ID order.
- **Chunk fingerprint:** SHA-256 over the chunk's 4,096 stored values (little-endian uint16), then its wet bits, truncated to 16 hex characters. Go maintains it on every change. Both sides compute it the same way, and the definition lives in the contract README with test vectors.

**Viewer rules:**
1. On connect or epoch change, download `/blocks`. Hold incoming block and water events whose seq is greater than the download's `eventCursor`, and apply them in seq order. Events at or below it are already in the download.
2. Gaps use the existing event backfill. If backfill fails, re-download.
3. After each event, recompute the touched chunks' fingerprints. On mismatch, re-download everything.
4. When a snapshot or heartbeat shows `blocks.revision` equal to the last applied event, compare world fingerprints. On mismatch, re-download everything.

   Amended 2026-12-09: a viewer recovers from any mismatch with one full download (about 122 KB and 24 ms on the starting island). It diffs the new download against its store by chunk fingerprint, so only changed chunks are rebuilt. `?chunks=` stays on the server and is not used by the viewer.
5. Never alter a block, a water level or a prop on its own.

### 10. Renderer and assets (3D, from the study)

**Block store and meshing**
- **Block store:** a typed array mirroring the backend volume (21 MB `Uint16Array`), filled from the download and changed only by events.
- **Chunk mesher:**
  - greedy faces per chunk; one flat colour per block face; baked corner AO as today; two distance levels as today;
  - edits mark chunks dirty, and a per-frame budget re-meshes them (target: one chunk in under 4 ms on the M2, moved to a worker if needed);
  - only exposed faces become triangles.

**Material looks** (`assets/source/blocks/`)
- **Ground:**
  - one colour per block top, with relief from height;
  - grass blocks show a green lip on their sides above dirt;
  - cliffs show stone strata in bands about 3 blocks tall;
  - no per-block random tones.
- **Building materials are tiled brushes, as in the study:**
  - each material has a small repeating pattern of 2–4 colours, repeating every 3–8 blocks (brick, cobble, planks, clay tile, thatch);
  - patterns are anchored to world coordinates so walls tile seamlessly;
  - each block face is one colour from the pattern.
- **Nine-grid context:** roof and wall materials pick edge, corner and centre tiles from their neighbours. Examples: the eave row of a roof, the ridge, gable edges, corner posts. The viewer derives this from block data. It is a drawing rule, not world state, and every viewer derives the same result.
- **Restraint, as in `analysis/style-guide.md`:**
  - sage grass, tan dirt, cool grey stone, olive timber, muted terracotta;
  - ramps shift hue, not only value;
  - small accents stay saturated.

**Water** (from the study)
- A flat, translucent surface at each body's level, in one colour: a clear saturated cyan at roughly 75% opacity, from our palette.
- No waves, reflection, refraction or caustics. It casts no shadows and receives none. It uses the same ambient and directional light as everything else.
- Waterfalls are particle cube emitters along the backend's waterfall channels.
- Wet ground draws darker.

**Light** (from the study, `analysis/lighting.json`)
- One warm sun or cool moon as a directional light, with **cascaded shadows**: three cascades plus a far fallback, 2,048 each, soft PCF.
  *Amended 2026-12-09 (plan 7):* first try the existing fitted single shadow map on block ground. Cascades are added only if the day, dusk and night captures fail Jérôme's look gate.
- Ambient from the time-of-day sky curves.
- **Point lights** for lamps and fires, with radius and intensity curves:
  - interior lamps cast shadows so they don't leak through walls;
  - small outdoor lamps don't;
  - there is a budget on shadowed point lights.
- No light propagation. Interiors are lit by their lamps plus ambient.
- Baked AO only (the study's SSAO is off by default). Quadratic fog coloured from the sky. Bloom only on emissive particles (fire, glowcaps).
- Soft cloud shadows drifting over the island (a multiplied cloud map, as in the study).

**Cutaways**
- A see-through bubble: a round, soft-edged hole about the creature in whatever stands between it and the camera (22 December 2026; it replaced the level slice first built in plan 6). This replaces per-asset roof cutaways.

**Structures**
- The cottage and the ruins (stone circle, watchtower, walls, arch, quarry blocks) are authored as block templates in `assets/source/structures/`, using a roof brush helper (slope, gradient, maximum height, nine-grid) in the asset pipeline. The island build stamps them into the starting world.
  *Amended 2026-12-09 (plan 6):* no parameterized roof brush. Roofs are authored as stepped rows of blocks in each structure template.
- Fixtures (door, windows, lantern, ladder, beams, trim) and furniture (bed, table) stay fine-voxel models.

**What stays as props or entities**
- Trees, bushes, flowers and scatter. Large natural rocks become stone blocks.

**Island conversion**
- each 1 m cell becomes 2 × 2 columns;
- heights in 0.5 m steps map 1:1 to layers;
- each surface maps to a top material plus subsoil rules: grass over 3 dirt over stone; sand over sand over stone; rock all stone;
- water bodies as in section 6;
- ramps become one-block steps;
- **the bridge deck rises one block**, from a top at 6.0 m to 6.5 m. Plank blocks sit over the river's water, with a one-block step at each bank. The deck cannot share the 5.5–6.0 m cells with the 5.875 m river.

**The cottage**
- seed entity `ent_000020` (`structure.cabin.small`) is removed, and its walls, floor and roof are blocks;
- the bed (the sleep target), the table and the lantern become furniture entities with footprints;
- the door becomes a fixture entity that creatures walk through: it does not block the doorway;
- windows are static props set into the block walls by the template;
- the pond entity `ent_000014` stays as the drink target alongside its water blocks.

**Static props travel with the world**
- Trees, signposts, the shipwreck and the other decorative placements now in `island.json`'s `props` are in the export and download, as placements and not as entities.
- Go keeps blocking navigation on them. Edits under or into them are refused.

**Scatter is not world state**
- Grass tufts and flowers are cosmetic. The viewer draws them on exposed grass tops from `scatterSeed`, and redraws a chunk's scatter when its blocks change.

**Fixtures without a backend**
- Recorded block downloads and streams drive the viewer: `dig-a-hole`, `build-a-wall`, `breach-the-pond` (flow, a new waterfall, a level drop), plus a drift case with a wrong fingerprint.
  *Amended 2026-12-10 (plan 5, I20):* the flow stream is `breach-the-lake`; the pond's breach cannot open a waterfall.
- The heightfield mesher and the viewer's `terrain/island.json` fetch are removed once the block path is live.

### 11. Starting world and saving

- **One input.** The 3D pipeline exports the island's starting world (`assets/runtime/world/island.blocks.json`) in exactly the download format:
  - `eventCursor` 0, every revision 0, fingerprints filled in;
  - water bodies at rest;
  - props and the scatter seed included.

  Go loads it as the tick-0 world and does not convert heights or surfaces itself. The export's content hash joins ADR 0011's bundle identity (manifest, catalog, starting world).
- **Checkpoints (1B)** store chunks that differ from the starting world, with their revisions, plus water bodies and wetness. Blocks and water restore exactly like the rest of the state, by the rule 1B settles under ADR 0008. There is no block-specific replay, so inventories and the volume always restore together.
- **State hash (1A)** includes the ordered chunk fingerprints and revisions and the water bodies, not the raw volume.
- **No per-tick full-state copies.** Chunks are copy-on-write. The review found `runtime.change()` copying the whole state for any non-memory log, and that must not extend to 21 MB of blocks.

### 12. Phases

0. **Look pass (3D, separate change, needs its own OK):** calm ground, real contrast. Its colour rules carry over into the block looks.
1. **Contracts (foundation), in place in v1:**
   - the material table, `dig` and `build_block` (action definitions and the decision schema), and `blocks_changed`, which also carries the water bodies (there is no separate `water_changed`, amended 2026-12-09);
   - the download schema;
   - the snapshot and heartbeat `blocks` summary;
   - the `Observation` additions;
   - the fingerprint definition with test vectors;
   - a superseding ADR (block world; amends 0003 and 0011);
   - an `architecture.md` §5 update.
2. **In parallel, once phase 1 is merged:**
   - **3D:** island block export, block looks and brushes, structure templates, block renderer, water surface and falls, cascaded shadows and lamps, fixtures.
   - **1A:** volume in `State`, materials, `dig` and `build_block`, water simulation, navigation with ladders, perception summary.
   - **1B:** chunk-diff checkpoints with water.
   - **1C:** dig and build in prompts, the rule-based fallback and mocked tests.
   - **1D:** the `/blocks` endpoint and the stream summary.
3. **Integration:** an end-to-end test and a smoke extension. The smoke run walks to the quarry, digs, crafts and builds a short wall, then breaches the pond and the level drops.

**This project does not wait for the WebSocket stream (1D) or durable storage (1B).**
- Today's viewer already works over HTTP snapshots and event pages, so blocks ride on that until the stream lands.
- Acceptance is staged:
  - with the in-memory log: agreement after scripted and mocked-mind edits, the drift fixture, two viewers polling at once, and a restart. A restart starts a new world at tick 0, so viewers must notice the new epoch and re-download rather than keep stale blocks.
  - when 1D's stream and 1B's durable log land: the mid-session disconnect and durable-resume cases.
- 1A replaces the heightfield navigation that just landed with block navigation in phase 2.

## Acceptance

- **Agreement:** after a session of digs, builds and water flow, every viewer chunk fingerprint and water body equals the backend's. This holds through the staged cases above and is checked in CI against the real runtime (no OpenAI).
- **Drift is caught:** a fixture with a corrupted chunk makes the viewer re-download the world and rebuild only the chunks that differ.
- **The mind digs and builds:** with the mocked `ResponsesClient`, a decision to dig and then build is validated, executed and visible in the viewer. The rule-based fallback can do both.
- **Determinism:** the same seed and commands give the same state hash, including blocks and water, and checkpoint then restore continues identically. Every refusal reason for `dig` and `build_block` is reachable in tests.
- **Conservation:**
  - items plus placed building blocks stay consistent across digs, crafts and builds;
  - water volume is conserved across flow and merges, except for sources and the sea;
  - the converted island is at rest on tick 1.
- **Look:** Jérôme approves captures at the island, home and cottage bookmarks, day, dusk and night, including a block-built cottage and a waterfall.
- **Performance, measured on the M2 host:**
  - whole-island GPU time is no worse than today (about 10 ms p50 at DPR 2);
  - a single edit is visible within two frames;
  - water simulation for the island stays under 2 ms per tick.

## Calls made by the 3D lead after review (Jérôme to check)

These settle questions a design review raised. They do not change what Jérôme decided.

1. **Static props** travel in the world export and download. Edits under or into them are refused.
2. **Scatter** is cosmetic and drawn by the viewer from a seed.
3. **The cottage:**
   - its entity is removed;
   - the bed, table and lantern become furniture entities;
   - the door is a walk-through fixture entity;
   - windows are props;
   - the pond entity stays.
4. **Blocks and water restore like all other state** under ADR 0008. No block-specific event replay.
5. **The sea** is an infinite body at 0.375 m. This gives the same coastline as today.
6. **The bridge deck** rises one block over the river.
7. **No waiting for the stream or durable storage.** Acceptance is staged.
8. **Creatures wade but do not swim.** Water deeper than one block is not standable.
9. **Nine-grid roof and wall tiles are a drawing rule** derived by the viewer from blocks, not world state.

## Left to the builders

- Exact JSON field names, and whether the download uses `runs` or a binary encoding (foundation, within the shape above).
- Material dig durations, reach, recipe quantities, inventory sizes, water flow rates (1A). Wetness is contact wetness, wet exactly while a wetting liquid touches the cell, with no decay (ADR 0012).
- Storage layout for chunk diffs (1B). Endpoint caching and compression settings (1D).
- Prompt wording and fallback rules for digging and building (1C).
- Mesher internals, worker use, LOD thresholds, block look and brush details, particle look (3D).
- Updating recorded fixtures and the seed world to the new contracts (foundation with 1A).
