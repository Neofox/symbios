# Wave 0 review of the island and asset contracts

Foundation and the 3D lead reviewed the Wave 0B proposals on 2026-12-07. The table records the decisions for 1.0.0. Sections B and C preserve the proposals and fixture observations that prompted the review.

| Item | Review decision |
| - | - |
| P1 · Shared terrain | Wave 1A and the 3D lead must agree on one validated terrain input before implementing navigation. The existing deterministic island export supplies the heightfield, water, ramps and bridges. File ownership and the representation Go will consume are still open. |
| P2 · Terrain props | Resolve collision footprints and which props belong in perception with 1A alongside P1. The renderer still owns cosmetic placements. |
| P3 · Cabin navigation | Defer the mask until 1A designs indoor navigation. The unrotated 4 × 5 cabin has a +Z doorway at (0, 0, 2.5) m and a bed at (0.90625, 0.1875, −1.375) m in pivot space. The day replay walks scripted waypoints. Before changing the contract, test entry and exit edges, interior movement, and all four rotations against those sockets. In 1.0.0, `blocksNavigation` applies to the entire footprint. |
| P4 · Renderer hints | Keep variants, cutaway and lighting in GLB `extras.symbios`. The renderer reads the hints from the compiled nodes. Revisit a manifest representation if another consumer needs these data. |
| P5 · Catalog version | Release catalog 1.0.0. Full builds and `assets:check` compare the source catalog version with the island's declared `assetManifestVersion` before compiling. Partial asset builds also check the catalog they merge into. |
| P6 · History conflict | Accept `history_conflict` for a backfill rejected with HTTP 409. Other backfill failures retain the existing resync reason. |
| P7 · Island grid | Adopt the shipped 256 × 256 grid and placement bounds recorded in ADR 0003. |

## A. Spatial conventions approved for 1.0.0

> **Settled in Wave 0B** (art slice in `assets/source/**`, renderer in `apps/web/src/scene/**`):
>
> - **Voxel 1/16 m, cell 1 m, height step 0.5 m** are confirmed. The sprout measures 26 voxels to the top of its head and 30 (1.875 m) to the tip of its seedling, a 4 × 5 cabin reads at the right scale against them, and 8 voxels per step gives terrain tiers and stairs (4 treads of ⅛ m) that read clearly from the default camera.
> - **Pivot and forward:** bottom centre of the footprint at the cell's ground height; assets face +Z at yaw 0. The GLB writer emits this directly (no axis conversion; quantized positions in half-voxels, so footprints with odd voxel widths still centre exactly).
> - **Floor offset:** structures put their floor top half a voxel (1/32 m) above the pivot so floors never z-fight the terrain. This is internal to the asset; the pivot stays at ground height.
> - **Rotation:** multi-cell assets rotate about their **anchor-derived footprint centre**: the renderer computes the centre from `anchor`, the rotated `footprint` and the cell size, then applies `rotation·π/2`. `construction.anchor` is authoritative; `transform.position` must equal that centre (see C1).
> - **Creature pitch:** none on the wire. Renderer-only: the visual follows terrain height; stairs are short enough that no pitch is needed.
>
> **Construction bounds** (with P7's 256 × 256 grid): cells (8, 8)–(247, 247) and a 24 m height cap (the Spine's highest summit is 23 m). The square is not land-only (sea, beaches, the lake and the river cross it), so placement must also check the footprint against the terrain: every cell dry, at one height, not a stair and not a path (P1). The 0B landmark placer (`landmarks()` in `assets/source/terrain/island.terrain.ts`) applies exactly that rule and fails the build otherwise.

## B. Wave 0B proposals

### P1. Shared terrain heightfield (needed by 1A before navigation work)

**Problem.** Terrain heights, surfaces, the pond outline and stair ramps exist only in renderer data (`assets/runtime/terrain/island.json`, built from `assets/source/terrain/island.terrain.ts`). 1A's "navigation grid with height sampling" needs exactly these values, and the fixtures' entity `y` values must agree with them (the 0B tests pin that they do today).

**Proposal.** One contract, `TerrainGrid` (`contracts/v1/terrain-grid.schema.json`), with the fields the renderer already uses (`apps/web/src/scene/terrain/terrain-data.ts`, values from today's island):

```jsonc
{
  "terrainId": "terrain.island", "version": 3,
  "origin": {"x": -128, "y": 0, "z": -128}, "cellSizeMeters": 1, "heightStepMeters": 0.5,
  "gridWidth": 256, "gridDepth": 256, "seaLevelMeters": 0.25,
  "heights": [/* gridWidth·gridDepth integers in height steps (−8..96), index = z·gridWidth + x */],
  "surface": [/* same size, indices into SURFACES: grass, meadow, sand, dirt, path, stone, tilled, pond_bed, forest, autumn, clay, marsh, rock, dune, glade (append-only) */],
  "ponds": [{"id": "lake", "levelMeters": 5.875, "cells": [/* cell indices */]}],   // the home pond, the lake and five river pools
  "ramps": [{"x": 132, "z": 131, "dir": "w"}],          // stairs in the low cell, rising one step toward the neighbour in dir (n/e/s/w)
  "bridges": [{"x": 196, "z": 92, "dir": "s", "length": 5, "deck": 12}],
  "sites": [{"id": "quarry", "x": 54, "z": -81, "r": 11}]   // named places, see below
}
```

Semantics the 0B data already obeys (validated in `validateTerrain` and `terrain.test.ts`), proposed for the schema and for 1A's navigation:

- **Water is held or falls.** A pond's bed is below its level, and every neighbour of a pond cell is other water, ground at least as high as the level, or the sea below it. Neighbouring pools at different levels are waterfalls; the renderer draws them, the simulation only needs the cells and levels.
- **Walking** (sketched as a flood fill in `terrain.test.ts`, "reachability"): a creature moves to a 4-neighbour of equal height, or across one step where a ramp joins the two cells, never into a pond cell or below sea level. Every named site except the lake islet is reachable from home (the islet is left for creatures to bridge).
- **Bridges:** `length` cells from (x, z) toward `dir` are walkable at `deck` height steps, along the bridge's axis only; the cells just before and after the span are banks at deck height. The art is `prop.bridge_span` pieces with an explicit pivot height (`PropPlacement.y`).
- **Sites:** `{id, x, z, r}` in world metres for each point of interest (spring, watchtower, cave, quarry, lake_islet, stone_circle, orchard, beehive_meadow, arch, shipwreck, clay_pit, marsh, mushroom_glade, fields). Perception and goals could name places ("the quarry") instead of coordinates. Today they live in the terrain source (`SITES`).

`worlds/island/terrain.json` would be the authored artifact the world loads. Who generates it is the open question: the 0B terrain generator can emit it (deterministic, `assets:check` already fails on drift), or 1A can own it and the renderer reads it. Either way, one file and both sides validate it.

### P2. Terrain props become world entities (or a nav mask)

**Problem.** The island's props (1,446 placements in `terrain.props`: forests, shrubs, boulders, five bridge spans and 48 landmarks such as the stone circle, the watchtower, ore veins, the cave mouth and the wreck) are cosmetic today. A creature can walk through a pine or an ore vein, and the simulation cannot see the forest or the quarry it would perceive. The 0B generator keeps every prop off the fixture's routes, and every landmark on flat, dry, path-free ground, so turning them into entities later needs no terrain change.

**Proposal**, in order of preference:

1. Static props are entities (`kind: "prop"` or `"flora"`, `blocksNavigation` from the manifest) created at world start from `worlds/island`. Perception can then name "the pine grove" and "the boulder by the shore".
2. Minimum version: `TerrainGrid` gets a `blocked: GridCoord[]` list generated from the same placements, so navigation is right even if perception ignores props.

### P3. Per-asset navigation mask

**Problem.** `AssetDefinition` has one `blocksNavigation` boolean for the whole footprint. The cabin is 4 × 5 cells with an interior the creature sleeps in and a door on the front wall. As one blocking box, the creature cannot reach the bed; as non-blocking, it walks through walls.

**Proposal.** Optional `navMask` on `AssetDefinition`: one row per depth cell at rotation 0, one character per width cell (`#` blocked, `.` walkable, `D` door: walkable, entered only from its outward neighbour). Without `navMask`, `blocksNavigation` applies to every cell as today.

```jsonc
// Illustrative, rows from min z to max z. The cabin door straddles the two middle cells of the +Z wall.
"navMask": ["####", "#..#", "#..#", "#..#", "#DD#"]
```

### P4. Renderer hints in `AssetDefinition`

**Problem.** Variants, cutaway groups and lights live only in GLB node extras (`extras.symbios`). That works for the renderer, but nothing checks that simulation states and authored variants agree. A berry bush whose `fill` variant is called `ripe` instead of `full` would silently never show berries.

**Proposal.** Optional, renderer-facing fields that the asset pipeline fills from the source and the contract test checks against the enums:

```jsonc
"variants": [
  {"part": "stage_sprout", "growthStage": "sprout"},        // GrowthStage enum
  {"part": "berries_full", "fill": "full"}                  // "partial" | "full", from ResourceNode quantity/maxQuantity
],
"cutaway": [{"part": "roof", "group": "roof"}, {"part": "walls_upper", "group": "upper"}],
"lights": [{"part": "hearth_light", "color": "#ffae5a", "intensity": 2.4, "distanceMeters": 7, "when": "night"}]
```

The original proposal included the following display rules. They describe its intent. The shipped behavior follows the list.

- **growthStage:** show the part with the highest authored stage not beyond the entity's stage, in `GrowthStage` order. `fruiting` falls back to `mature` when not authored.
- **fill:** `partial` shows when `0 < quantity < maxQuantity` and also when full; `full` only when `quantity == maxQuantity`; nothing when empty.
- **cutaway:** the observer decides when to cut away.

**Review of the shipped renderer.** A positive quantity above 60% draws both the partial and full parts. Smaller positive quantities draw the partial part, and zero selects the empty variant. With no resource component the renderer selects the full part. Lamp intensity fades continuously with sun elevation through twilight. The source lights carry `color`, `intensity` and `distance`. These are local display choices.

### P5. Manifest versioning

- `asset-manifest` instance: the pipeline writes `manifestVersion: "0.2.0-draft"`, while `worlds/island/manifest.json` says `assetManifestVersion: "0.1.0-draft"`. Proposal: bump the world manifest to the shipped value at the Wave 0 review, and from then on the pipeline refuses to build when they differ.
- At the freeze: `1.0.0` for both, remove the DRAFT note in the schema description, and add the P3/P4 optional fields before freezing (adding optional fields after 1.0.0 is fine, but cheaper now).
- `SourceFormat` needs no change: `procedural` covers the TypeScript sources.

### P6. `ResyncReason`: `history_conflict`

When a backfill request fails (for example a 409 because the cursor belongs to another log), `StreamDriver` voids its history and asks for a resync (`apps/web/src/scene/stream/driver.ts`, "backfill failed"). `ResyncReason` has no value for that, so it sends `manual`, which hides the cause in server logs. Proposal: add `history_conflict`. Low priority.

### P7. Grid size: 256 × 256 (decided by Jérôme)

**Decision at the 0B checkpoint:** 256 × 256. Jérôme's feedback: "the island is too small and too "basic" the creature (future creatures) will evolve here, discover new stuff, make and build building and stuff so they should have the space for it. also there isnt much POI."

**Done in 0B (renderer and art):** the terrain is 256 × 256 cells at origin (−128, 0, −128): 40,226 m² of land, 14 × the 64 × 64 island's 2,881 m². 31,692 m² of it lies in flat, dry, path-free spots where a 4 × 5 cabin fits (2,119 m² before). The old island is the core, pinned cell for cell, so the fixtures still play on it unchanged. The renderer reads every size from `TerrainData`.

**Adopted in the world manifest and contract fixtures.** The renderer, world seed and recordings use the same 256 × 256 grid at (−128, 0, −128). Adding 96 to each former anchor coordinate preserves its position in metres. The placement rectangle spans cells (8, 8) through (247, 247), with a 24 m height cap. Wave 1A will apply the terrain checks in section A when implementing placement.

## C. Wave 0B fixture observations

These notes accompanied the original renderer review using `@symbios/contracts/fixtures`.

1. **Cabin transform and anchor agree.** At anchor (116, 136) the 4 × 5 cabin's centre is (−10, 1, 10.5) metres in the world seed and recordings.
2. **Cabin door faces away from the default camera:** rotation 2 points the door to −Z (north), while the default camera looks from +Z. Not a bug. Proposal: rotation 0 in the fixture, so the home's front faces the observer. Needs the anchor to stay (116, 136) (a 4 × 5 footprint does not change at rotation 0 vs 2).
3. **Island-walk gaps exceed the heartbeat contract:** `hello` announces a 2 s heartbeat interval, but the stream goes 5.8–6 s of sim time between messages three times (delta tick 36002 → 36060, 36060 → 36120, 36120 → 36180) and sends only two heartbeats, both at the end. The observer goes stale after 2.5 intervals without a message (5 s), so a faithful replay flips to stale in each gap (the capture shows live → stale → live → stale → live). Proposal: add heartbeats every 2 s of sim time in those gaps, as the live stream will send them.
4. **Pose yaw vs direction of travel:** in `island-walk`, the creature moves by (dx, dz) = (0.12, 0.16) per tick but carries yaw 0.9273 (atan2(4, 3)), while the ADR 0003 convention (yaw 0 faces +Z, +π/2 faces +X) gives atan2(dx, dz) = atan2(3, 4) = 0.6435. The x and z arguments look swapped in the fixture generator. The renderer uses the wire yaw as is.
5. **Pond pivot vs drinking position:** `water.pond.small` sits at (8, 0.5, 6) with a 5 × 4 footprint; the creature drinks at (7.6, 0.5, 5.4), 0.72 m from the pivot and inside that footprint. 0B carved the water as 18 cells east and south of the drinking spot so the creature stands on the bank. Proposal: P1's pond cells plus a `bank` attachment point on the pond asset, so the drinking position is derived, not hand-placed.
