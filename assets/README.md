# Assets: voxel grid, palette and pipeline

Every Symbios asset is original. Assets are authored as small TypeScript programs (`assets/source/**/*.asset.ts`) and compiled deterministically to quantized GLBs (`assets/runtime/**`) plus one validated `AssetManifest`. No asset copies or traces another game's models, textures or UI. Stonehearth is a reference for mood only.

```sh
pnpm --filter @symbios/web assets          # build (prints voxels, triangles and bytes per asset)
pnpm --filter @symbios/web assets:check    # fail if assets/runtime differs from what the sources produce
```

## Grid and conventions (settles ADR 0003's open items; see proposals/)

| Item | Value |
| - | - |
| World cell | 1 m. Grid 64 × 64, origin (−32, 0, −32) (`worlds/island/manifest.json`) |
| Voxel | **1/16 m** (0.0625 m). 16 voxels per cell, 8 per height step |
| Height step | **0.5 m**. Terrain heights are integers in steps; a cell's height is uniform |
| Axes | +Y up, +X east, −Z north. The default camera sits on the +Z side |
| Forward | Assets face **+Z** at yaw 0. Yaw +π/2 faces +X |
| Pivot | **Bottom centre of the footprint**, at the cell height. Structures put their floor top half a voxel above it, so boards never z-fight the ground |
| Footprint rotation | Quarter turns counter-clockwise seen from +Y. A footprint `width × depth` becomes `depth × width` on odd turns. `construction.anchor` is the min-x/min-z cell after rotation and is authoritative for placement |
| Terrain tiles | ¼ m tiles (4 voxels) for colour and scatter. Stairs are 4 treads of ⅛ m inside the low cell |

## Palette

`source/palette.json` (`palette.island_warm`) holds about 100 named sRGB colours in groups (grass, dirt, stone, sand, oak, pine, roof, plank, fur, mantle…). Each entry may carry:

- `sway` (0–1): wind weight, multiplied by the part's height ramp. Foliage, flowers and reeds sway; bark and stone don't.
- `emissive` (0 or 1): self-lit at night (windows, lanterns, embers). By day these read as a dim warm interior.

Sources refer to colours by name only (`ctx.c("roof.mid")`), so a palette edit recolours every asset on the next build.

## Source format

A source's default export `satisfies AssetSource` (`apps/web/src/scene/voxel/asset.ts`) and imports only types from the app, plus the shared kit in `source/lib/`:

- `kit.ts`: `Vol`, a voxel volume addressed in joint-relative cells (`box`, `ell`, `cyl`, `line`, `each`). `pick` gives clustered weighted colour choice. `foliage` builds chunky canopies from 3-voxel macro cells, shaded by exposure.
- `trees.ts`, `deco.ts`: builders for the forest and scatter assets.

`build(ctx)` returns **parts**: rigid segments, each with its own grid and a joint (`origin`, `at`). Parts may also carry:

| Field | Meaning |
| - | - |
| `sway` | `{fromY, ramp}`: wind weight ramp in grid voxels |
| `hints.cutaway` | `"roof"` or `"upper"`: hidden when the observer looks inside |
| `hints.variant` | `{growthStage}` (the highest authored stage not beyond the current one is shown) or `{fill: "full" \| "partial" \| "empty"}` (from the entity's resource) |
| `hints.light` | `{color, intensity, distance}`: point light at the joint, scaled by night |

A source may also return **clips** (keyframed Euler degrees or voxel offsets per part, normalised time) and **attachments** (named points in voxels, e.g. `hand_r`, `door`, `bed`).

Determinism: colour variation comes from hashed coordinates (`ctx.hash3`, `ctx.noise2`, `ctx.rng(seed)`), never `Math.random`.

## Runtime format (GLB)

`pipeline/compile.ts` → `voxel/mesher.ts` → `voxel/glb.ts`:

- Greedy meshing per part, merging only faces with equal colour and equal baked AO (three-neighbour rule, curve 0.52 / 0.70 / 0.86 / 1). Never one mesh or quad per voxel.
- `KHR_mesh_quantization`: positions are int16 in half-voxels under a `__geo` child scaled by voxel/2. `COLOR_0` is uint16 normalised linear (AO baked). `_FX` is uint8 (sway, emissive). There is no `NORMAL`: the material uses flat shading.
- One material, `voxel_matte`. The client swaps in the shared voxel material.
- Clips become LINEAR TRS animations. Node extras carry `symbios` hints. Scene extras carry `{assetId, version, paletteId, voxelSizeMeters}`.
- The writer is dependency-free and byte-stable: the same source always gives the same file.

## Asset list (0B slice)

| Asset | Notes |
| - | - |
| `creature.prototype` | Moss-mantled sprout critter. Rigid rig: body, head, eye_l/eye_r (blink), sprout (droop), arm_l/arm_r, leg_l/leg_r, tail. Clips: idle, walk, run, gather, eat, drink, rest, sleep, work, inspect. Attachments: `hand_r`, `head` |
| `structure.cabin.small` | 4 × 5 timber-frame cottage. Cutaway groups `walls_upper` and `roof`. Hearth and porch light hints. Bed, table, shelf, crate, barrel inside. Attachments: `door`, `bed`, `hearth` |
| `flora.oak_tree.large` | Old oak. Twig piles as `fill` variants (material.twig) |
| `flora.berry_bush` | Berry clusters as `fill` variants (food.berry) |
| `flora.carrot` | Growth variants: seed, sprout, young, mature (also fruiting), withered |
| `water.pond.small` | Bank dressing (reeds, lily pads, stones). The water body itself is terrain |
| `prop.*` | Garden fence, woodpile, lantern post (light), stump seat, signpost, crate stack, boulders |
| `flora.pine.*`, `flora.tree.round*`, `flora.shrub` | Cosmetic forest dressing (terrain props, instanced) |
| `deco.*` | Scatter: grass tufts, four flowers, pebbles, shells, mushrooms |
| `item.*` | Held items: `item.food.berry`, `item.material.twig` (shown in `hand_r` from `creature.heldItem`) |

Totals: 30 assets, about 90k triangles and 4.3 MB of GLB at rest (largest: the oak at 21.6k triangles).

## Terrain

`source/terrain/island.terrain.ts` builds `TerrainData`: heights, surfaces, the pond (cells and level), stair ramps, authored props and the forests. It is written to `runtime/terrain/island.json`, and the client meshes it at startup. The fixture core is pinned by tests in `apps/web/src/scene/terrain/terrain.test.ts`: entity heights, the cabin plot, the day-walk poses on the terrain, and the stair routes. The highlands (up to the manifest's 6 m), forests and coasts grow around it.

## Captures

`captures/0b-review/` holds the visual-review screenshots and `report.json` (frame metrics and in-browser stream checks), produced by `pnpm --filter @symbios/web capture`.
