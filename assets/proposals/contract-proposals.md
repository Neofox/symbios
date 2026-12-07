# Wave 0B → foundation: contract proposals and ADR 0003 settlement

From the 3D lead (Wave 0B), for the Wave 0 review. Nothing here edits `contracts/**`, `docs/adr/**` or `worlds/**`. Each item is a request for the foundation owner (and for 1A where it touches the world engine). The renderer runs today without any of these changes; the proposals remove workarounds and keep simulation and art agreeing.

## A. ADR 0003 settlement (proposed text for the "Open" section)

The art slice confirms every draft spatial value. Proposed replacement for ADR 0003's "Open" list:

> **Settled in Wave 0B** (art slice in `assets/source/**`, renderer in `apps/web/src/scene/**`):
>
> - **Voxel 1/16 m, cell 1 m, height step 0.5 m** are confirmed. Creatures are 22 voxels tall (1.375 m), a 4 × 5 cabin reads at the right scale against them, and 8 voxels per step gives terrain tiers and stairs (4 treads of ⅛ m) that read clearly from the default camera.
> - **Pivot and forward:** bottom centre of the footprint at the cell's ground height; assets face +Z at yaw 0. The GLB writer emits this directly (no axis conversion; quantized positions in half-voxels, so footprints with odd voxel widths still centre exactly).
> - **Floor offset:** structures put their floor top half a voxel (1/32 m) above the pivot so floors never z-fight the terrain. This is internal to the asset; the pivot stays at ground height.
> - **Rotation:** multi-cell assets rotate about their **anchor-derived footprint centre**: the renderer computes the centre from `anchor`, the rotated `footprint` and the cell size, then applies `rotation·π/2`. `construction.anchor` is authoritative; `transform.position` must equal that centre (see C1).
> - **Creature pitch:** none on the wire. Renderer-only: the visual follows terrain height; stairs are short enough that no pitch is needed.
>
> **Still open:** construction bounds. Cells (8,8)–(55,55) and the 6 m height cap fit the 64 × 64 island's height (the 0B highlands top out at exactly 6 m). The square is not land-only: its corners reach the sea (36 sea cells) and the beach (74 sand cells), so placement must also check height and surface against the terrain (P1). The bounds move with any grid change (P7).

## B. Contract change requests

### P1. Shared terrain heightfield (needed by 1A before navigation work)

**Problem.** Terrain heights, surfaces, the pond outline and stair ramps exist only in renderer data (`assets/runtime/terrain/island.json`, built from `assets/source/terrain/island.terrain.ts`). 1A's "navigation grid with height sampling" needs exactly these values, and the fixtures' entity `y` values must agree with them (the 0B tests pin that they do today).

**Proposal.** One contract, `TerrainGrid` (`contracts/v1/terrain-grid.schema.json`), with the fields the renderer already uses:

```jsonc
{
  "terrainId": "terrain.island", "version": 1,
  "origin": {"x": -32, "y": 0, "z": -32}, "cellSizeMeters": 1, "heightStepMeters": 0.5,
  "gridWidth": 64, "gridDepth": 64, "seaLevelMeters": 0.25,
  "heights": [/* gridWidth·gridDepth integers in height steps, index = z·gridWidth + x */],
  "surface": [/* same size, indices into SURFACES (grass, meadow, sand, dirt, path, stone, tilled, pond_bed) */],
  "ponds": [{"id": "pond", "levelMeters": 0.375, "cells": [/* cell indices */]}],
  "ramps": [{"x": 36, "z": 35, "dir": "w"}]   // stairs in the low cell, rising one step toward the neighbour in dir (n/e/s/w)
}
```

`worlds/island/terrain.json` would be the authored artifact the world loads. Who generates it is the open question: the 0B terrain generator can emit it (deterministic, `assets:check` already fails on drift), or 1A can own it and the renderer reads it. Either way, one file and both sides validate it.

### P2. Terrain props become world entities (or a nav mask)

**Problem.** The island's forests, boulders, shrubs, fence, woodpile, signpost and lantern (127 placements in `terrain.props`) are cosmetic today. The creature can walk through a pine, and the simulation cannot see the forest it would perceive. The 0B terrain generator keeps every prop off the fixture's routes so nothing looks wrong yet.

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

Semantics the renderer already implements (proposed for the schema descriptions):

- **growthStage:** show the part with the highest authored stage not beyond the entity's stage, in `GrowthStage` order. `fruiting` falls back to `mature` when not authored.
- **fill:** `partial` shows when `0 < quantity < maxQuantity` and also when full; `full` only when `quantity == maxQuantity`; nothing when empty.
- **cutaway:** a hint only; the observer decides when to cut away.

### P5. Manifest versioning

- `asset-manifest` instance: the pipeline writes `manifestVersion: "0.2.0-draft"`, while `worlds/island/manifest.json` says `assetManifestVersion: "0.1.0-draft"`. Proposal: bump the world manifest to the shipped value at the Wave 0 review, and from then on the pipeline refuses to build when they differ.
- At the freeze: `1.0.0` for both, remove the DRAFT note in the schema description, and add the P3/P4 optional fields before freezing (adding optional fields after 1.0.0 is fine, but cheaper now).
- `SourceFormat` needs no change: `procedural` covers the TypeScript sources.

### P6. `ResyncReason`: `history_conflict`

When a backfill request fails (for example a 409 because the cursor belongs to another log), `StreamDriver` voids its history and asks for a resync (`apps/web/src/scene/stream/driver.ts`, "backfill failed"). `ResyncReason` has no value for that, so it sends `manual`, which hides the cause in server logs. Proposal: add `history_conflict`. Low priority.

### P7. Grid size: 64 × 64 is small for the island Jérôme wants

**Feedback at the 0B checkpoint:** "the island is pretty small".

With a 1 m cell and a 64 × 64 grid, the coast sits about 28 m from the centre and the placement bounds (8..55) leave a 48 m square. 0B already uses the full manifest height (6 m: highlands and a ridge) and a perspective camera with haze to make it feel larger, but the footprint is fixed by `gridWidth`/`gridDepth`.

**Options** (for foundation and 1A):

| Option | Cost | Effect |
| - | - | - |
| Keep 64 × 64 | None | The island stays a diorama; 0B work is final |
| 96 × 96 (origin −48) | `worlds/island/manifest.json` (grid, origin, placement bounds); cell indices in fixtures (`anchor`, terrain) shift by +16, world positions stay valid | 2.25× area. Renderer cost is small: terrain is greedy-meshed and forests are instanced |
| 128 × 128 (origin −64) | As above, plus nav grid size and perception ranges to review | 4× area. Renderer needs frustum-aware scatter (planned) |

**0B recommendation:** 96 × 96 with the origin moved to (−48, 0, −48) so existing fixture world positions stay valid (only cell indices change; `anchor` values in fixtures shift by +16). The renderer reads every size from `TerrainData`. The terrain generator keeps the grid in three constants (`assets/source/terrain/island.terrain.ts`, `W`, `D`, `ORIGIN`) with the shapes in metres, so growing it means re-authoring the coast and highlands, not code changes. Waiting on Jérôme's call before any world expansion, as the brief asks.

## C. Fixture observations (for the foundation owner)

Found while driving the renderer from `@symbios/contracts/fixtures`. None blocks 0B; the renderer works around each.

1. **Cabin transform vs anchor** (`WorldSnapshot/island-midmorning.json`, `ent_000020`): anchor (20, 40), footprint 4 × 5, rotation 2 → footprint centre (−10, 10.5); `transform.position.z` is 10.0. The renderer places by anchor and warns once. Proposal: fix the fixture and add a contract test that `transform.position` equals the anchor-derived centre for grid-placed entities.
2. **Cabin door faces away from the default camera:** rotation 2 points the door to −Z (north), while the default camera looks from +Z. Not a bug. Proposal: rotation 0 in the fixture, so the home's front faces the observer. Needs the anchor to stay (20, 40) (a 4 × 5 footprint does not change at rotation 0 vs 2).
3. **Island-walk gaps exceed the heartbeat contract:** `hello` announces a 2 s heartbeat interval, but the stream goes 5.8–6 s of sim time between messages three times (delta tick 36002 → 36060, 36060 → 36120, 36120 → 36180) and sends only two heartbeats, both at the end. The observer goes stale after 2.5 intervals without a message (5 s), so a faithful replay flips to stale in each gap (the capture shows live → stale → live → stale → live). Proposal: add heartbeats every 2 s of sim time in those gaps, as the live stream will send them.
4. **Pose yaw vs direction of travel:** in `island-walk`, the creature moves by (dx, dz) = (0.12, 0.16) per tick but carries yaw 0.9273 (atan2(4, 3)), while the ADR 0003 convention (yaw 0 faces +Z, +π/2 faces +X) gives atan2(dx, dz) = atan2(3, 4) = 0.6435. The x and z arguments look swapped in the fixture generator. The renderer uses the wire yaw as is.
5. **Pond pivot vs drinking position:** `water.pond.small` sits at (8, 0.5, 6) with a 5 × 4 footprint; the creature drinks at (7.6, 0.5, 5.4), 0.72 m from the pivot and inside that footprint. 0B carved the water as 18 cells east and south of the drinking spot so the creature stands on the bank. Proposal: P1's pond cells plus a `bank` attachment point on the pond asset, so the drinking position is derived, not hand-placed.
