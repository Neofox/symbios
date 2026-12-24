# Assets: voxel grid, palette and pipeline

Every Symbios asset is original. Assets are authored as small TypeScript programs (`assets/source/**/*.asset.ts`) and compiled deterministically to quantized GLBs (`assets/runtime/**`) plus one validated `AssetManifest`. No asset copies or traces another game's models, textures or UI. The companion `voxel-study` art brief guides the proportions, material colours and contrast between blocky landscapes and finely modelled props.

```sh
pnpm --filter @symbios/web assets          # build (prints voxels, triangles and bytes per asset)
pnpm --filter @symbios/web assets:check    # fail if assets/runtime differs from what the sources produce
pnpm --dir apps/web run assets -- --only world              # rebuild only the island block world
pnpm --dir apps/web run assets -- --only flora.carrot,flora.growth  # merge two rebuilt entries into the manifest
pnpm --dir apps/web run preview-asset flora.carrot --lod all --time 0.95  # with the web dev server running
```

`preview-asset` compiles the sources in a headless page (`apps/web/src/scene/dev/preview.html`), next to the creature for scale, with the footprint outlined, from the front and the back, and writes PNGs and stats to `apps/web/.captures/preview/` (not committed). It is the loop for authoring an asset; the build is for shipping it.

The [generated manifest](runtime/manifest.json) records the current catalog version. Builds and drift checks verify the island's catalog version, voxel size and asset references, including every growth stage. A catalog version change requires a full build before partial asset updates can resume. A partial model build leaves the opening block export untouched.

The full `assets:check` compares the manifest, GLBs and decompressed block JSON byte for byte. It also reports orphaned `.glb` and `.blocks.json.gz` files under `assets/runtime`. Review those paths when moving or retiring a source. A rebuild leaves old files on disk and Vite copies the whole directory.

## Grid and conventions ([ADR 0012](../docs/adr/0012-block-world.md#grid))

| Item | Value |
| - | - |
| World cell | 0.5 m. The 512 × 80 × 512 block volume starts at (−128, −8, −128) in `worlds/island/manifest.json`. |
| Voxel | **1/16 m** (0.0625 m). 8 fine voxels per block edge |
| Height step | **0.5 m**. The terrain authoring source samples heights at 1 m intervals horizontally |
| Axes | +Y up, +X east, −Z north. The default camera sits on the +Z side |
| Forward | Assets face **+Z** at yaw 0. Yaw +π/2 faces +X |
| Pivot | **Bottom centre of the footprint**, at the cell height. Structures put their floor top half a voxel above it, so boards never z-fight the ground |
| Footprint rotation | Quarter turns counter-clockwise seen from +Y. A footprint `width × depth` becomes `depth × width` on odd turns. `construction.anchor` is the min-x/min-z block at its base layer after rotation and is authoritative for placement |
| Terrain tiles | ½ m turf and path colour blocks, 1 m blocks on other natural surfaces, and ¼ m tiles (4 voxels) for tilled furrows and scatter. Stairs are 4 treads of ⅛ m inside the low cell |

## Palette

`source/palette.json` (`palette.island_warm`) holds named sRGB colours in groups (grass, dirt, stone, sand, oak, pine, roof, plank, fur, mantle…). Each entry may carry:

- `sway` (0–1): wind weight, multiplied by the part's height ramp. Foliage, flowers and reeds sway; bark and stone don't.
- `emissive` (0 or 1): self-lit at night (windows, lanterns, embers). By day these read as a dim warm interior.

Sources refer to colours by name only (`ctx.c("roof.mid")`), so a palette edit recolours every asset on the next build.

## Source format

A source's default export `satisfies AssetSource` (`apps/web/src/scene/voxel/asset.ts`) and imports only types from the app, plus the shared kit in `source/lib/`:

- `kit.ts`: `Vol`, a voxel volume addressed in joint-relative cells (`box`, `ell`, `cyl`, `line`, `each`). `pick` gives clustered weighted colour choice. `foliage` builds chunky canopies from 3-voxel macro cells, shaded by exposure.
- `trees.ts`, `deco.ts`: builders for the forest and scatter assets.
- `ruins.ts` (standing stones and the spiral glyph, coursed masonry), `biomes.ts` (birch, maple, apple, giant mushroom, beehive tree; `clumps()` canopies), `resources.ts` (rock shading, ore seams, crystal prisms): builders for the points of interest.

`build(ctx)` returns **parts**: rigid segments, each with its own grid and a joint (`origin`, `at`). Parts may also carry:

| Field | Meaning |
| - | - |
| `sway` | `{fromY, ramp}`: wind weight ramp in grid voxels |
| `hints.variant` | `{growthStage}` (the highest authored stage not beyond the current one is shown) or `{fill: "full" \| "partial" \| "empty"}` (from the entity's resource) |
| `hints.light` | `{color, intensity, distance}`: point light at the joint, scaled through twilight |
| `hints.float` | `true`: the part's lowest point rides on its entity's water body surface (`levelMm / 1000`), as the pond's lily pads do |

A source may also return **clips** (keyframed Euler degrees or voxel offsets per part, normalised time) and **attachments** (named points in voxels, e.g. `hand_r`, `door`, `bed`).

Determinism: colour variation comes from hashed coordinates (`ctx.hash3`, `ctx.noise2`, `ctx.rng(seed)`), never `Math.random`.

## Runtime format (GLB)

`pipeline/compile.ts` → `voxel/mesher.ts` → `voxel/glb.ts`:

- Greedy meshing per part, merging only faces with equal colour and equal baked AO (three-neighbour rule, curve 0.52 / 0.70 / 0.86 / 1). Never one mesh or quad per voxel.
- `KHR_mesh_quantization`: positions are int16 in half-voxels under a `__geo` child scaled by voxel/2. `COLOR_0` is uint16 normalised linear (AO baked). `_FX` is uint8 (sway, emissive). There is no `NORMAL`: the material uses flat shading.
- One material, `voxel_matte`. The client swaps in the shared voxel material.
- Clips become LINEAR TRS animations. Node extras carry `symbios` hints. Scene extras carry `{assetId, version, paletteId, voxelSizeMeters}`.
- The writer is dependency-free and byte-stable: the same source always gives the same file.

## Asset catalog

Version 2.0.0 contains 119 assets, 196,690 full-detail triangles across all authored parts and 14,382,508 bytes of GLB including LODs. The shipwreck has the most triangles (19,244). These are catalog totals. The viewer selects the parts and detail level for each instance.

| Asset | Notes |
| - | - |
| `creature.prototype` | Moss-hooded sprout with mitten paws and a rust neckerchief. The 33-row figure has a 14-row head, a folded leaf hood, a linen coat and field boots. Rigid rig: body, head, eye_l/eye_r (blink), sprout (droop), arm_l/arm_r, leg_l/leg_r, tail. Clips: idle, walk, run, gather, eat, drink, rest, sleep, plant, water, craft, work, inspect, climb, cling, ladder_work, dig, dig_ahead, build, build_ahead, pick_up, sit, wake, tired. `sleep` lies on its back on the pivot's plane with the crown toward −Z; `sit` puts the hips on the pivot, the top of a seat; one loop of `climb` is one block of rungs. Animated muzzle and sole markers locate the water and ground contacts. Attachments: `hand_r`, `head` |
| `animal.sheep` | Dark-faced sheep, one metre long, on four legs. Its fleece has three looks by the wool left on it: grown, thin or none. Clips: `idle`, `graze`, `walk`, `rest`, `sleep`. |
| `animal.rabbit` | Brown rabbit with long ears and a white tail. It hops. Clips: `idle`, `graze`, `walk`, `run`, `rest`, `sleep`. |
| `furniture.door`, `furniture.bed`, `furniture.table`, `furniture.lantern`, `furniture.ladder` | Placed objects (plan 6). The cottage's door (walk-through, 2 × 1 blocks, 6 high), bed (`sleep`, `rest`), table and lantern (light 300 ‰ over 3 m) are opening entities the creature can pick up. The ladder is climbable and walk-through, and the only one with a recipe. The cottage itself is blocks: the template in `source/terrain/templates/cottage.ts`, stamped where the deleted cabin stood |
| `furniture.chest`, `.chair`, `.shelf`, `.rug`, `.vase`, `.flower_pot`, `.flag`, `.scarecrow`, `.birdhouse`, `.wind_chime`, `.sundial`, `.bell`, `.book`, `.telescope`, `.glass_lamp` | Things to live with ([ADR 0034](../docs/adr/0034-chests-finds-books-and-the-sky.md)). None is higher than four blocks: a creature on the ground reaches no farther when it sets one down. All block a path but the rug and the book. The viewer moves the parts `lid` (chest), `cloth` (flag) and `swing_1` to `swing_4` (wind chime), shows `contents` in a chest that holds something, and `shut` or `open` of a book. `seat` on the chair is where one sits |
| `station.stove` | A stove of stones set in clay, two by two blocks and four high with its pipe ([ADR 0035](../docs/adr/0035-a-dog-and-a-stove.md)). States `idle`, `working` and `ready` like the campfire. `pipe` is where its wisp of smoke leaves, and its light falls out of the door (`before` in the light hint) |
| `curio.*` | Nine finds: shell, sea glass, driftwood, starfish, old coin, bottle, feather, pine cone and pebble. Each lies on one block, blocks nothing, and is larger than life so that one spots it. In a paw it is the same model, smaller |
| `flora.oak_tree.large` | Old oak. Twig piles as `fill` variants (material.twig) |
| `flora.berry_bush` | Berry clusters as `fill` variants (food.berry) |
| `flora.carrot` | Seed, sprout, young, mature, fruiting and withered variants. The fruiting plant has seed heads until harvest |
| `flora.growth` | Shared growth parts for plants whose main model shows their mature shape. The viewer selects parts by plant family and stage |
| `flora.flax`, `flora.wheat`, `flora.plum` | Crops and orchard tree used in the [World Lab profiles](../worlds/fieldlab/manifest.json) |
| `water.pond.small` | Version 3. Bank dressing (reeds, lily pads, stones). The water body itself is terrain |
| `prop.*` | Garden fence, split timbers, potting bench, stepped flower bank, lantern post (light), stump seat, signpost, crate stack, small boulders |
| `flora.pine.*`, `flora.tree.round*`, `flora.shrub` | Instanced woodland plants. The species profile determines which model represents each life stage |
| `deco.*` | Scatter: grass tufts, four flowers, pebbles, shells, mushrooms, ferns, glowcaps, reeds |
| `prop.standing_stone`, `.fallen` | The stone circle: monoliths with the spiral glyph (glows at night), two toppled. The altar at its centre is blocks (below) |
| `prop.shipwreck` | The wreck on the cove beach. Since plan 6 the other ruins (the mountain tower, the wall stretches, the headland arch and the altar) are block templates in `source/terrain/templates/ruins.ts`, stamped where their props stood, and the creature can salvage them |
| `prop.ore_vein`, `prop.quarry_blocks`, `prop.crystal_cluster`, `prop.cave_mouth`, `prop.clay_mound` | Building resources: copper and iron seams, cut blocks with tools, glowing crystals, the cave facade, a clay heap with drying bricks |
| `prop.driftwood`, `prop.bridge_span` | Beach logs and authored bridge spans. The exporter converts spans to plank blocks. The sea stacks and big boulders are block templates (`source/terrain/templates/rocks.ts`) since plan 6 |
| `flora.birch`, `.birch.small`, `flora.maple`, `flora.apple_tree`, `flora.giant_mushroom`, `prop.beehive_tree` | Biomes: the autumn birch wood, the orchard, the mushroom glade, the wildflower meadow's hive tree |
| `item.*` | Held items: tools, two instruments, and food and twigs (shown in `hand_r` from `creature.heldItem`). A flute goes to the mouth and `item.tool.drum` before the belly while they are played |

### Living plants and scenery

The [island manifest](../worlds/island/manifest.json) maps scenery kinds to species. In the format 2 opening export, 1,233 pines, round trees, shrubs, birches, maples and apple trees keep the ID and pivot of an authored prop. The [named berry bush, oak and carrot](../worlds/island/entities.json) bring the total to 1,236 public plants. The six giant mushrooms remain landmarks.

The [opening projection](../apps/web/src/scene/pipeline/plant-founders.ts) binds each plant to a supporting block face. Keep scenery IDs stable when editing placement. Rebuild the block world after changing founders, species profiles, entity placement or terrain. The world fingerprint covers public plants and props alongside chunks and water.

At runtime Go determines growth, retirement and recruitment. A new plant gets a new owner ID and stands at the centre of its support face. The [vegetation layer](../apps/web/src/scene/render/vegetation.ts) draws each owner once using its stage, condition and product fill. The renderer suppresses the original prop or entity model at that pivot. Grass tufts and other decorative scatter remain cosmetic.

## Terrain

`source/terrain/island.terrain.ts` builds `TerrainData` for a 256 × 256 m island: heights in 0.5 m steps, surfaces, ponds (the home pond, the upland lake and five river pools, each with its level), stair ramps, footbridges, authored props, landmarks and the forests. It is an offline, pipeline-private heightfield input: `apps/web/src/scene/pipeline/island-blocks.ts` converts it to `runtime/world/island.blocks.json.gz`, and nothing else reads it (the terrain v3 contract and `runtime/terrain/island.json` are retired). The exporter validates it against the world grid and the asset catalog. The old 64 × 64 fixture island is the pinned core: `apps/web/src/scene/pipeline/island-blocks.test.ts` checks entity heights, the cottage plot, the day-walk poses and the stair routes cell for cell.

Around it: the Spine (a terraced range across the north, summits to 23 m), the lake shelf with its islet, a river from the spring through the lake and over a waterfall to an estuary, pine highlands with the mushroom glade, the autumn birch wood, open fields, the orchard and the wildflower meadow, the stone-circle hill, the south-east headland with sea cliffs, dunes, a marsh and a lagoon. The authoring data gives each named site a centre and radius in metres. The forests, landmarks and navigation conformance tests use these same discs. [Island site coordinates](source/terrain/island-sites.json)

Rules the build enforces (it throws, so a bad edit cannot ship):

- **Water is held or falls** (`validateTerrain`): a pond's bed is under its level; every neighbour is water, a bank at least as high, or the sea below it. Pools at different levels meet at waterfalls, which the renderer derives.
- **Landmarks stand on level ground:** every cell of a multi-cell footprint is dry, at one height, not a stair and not a path. Pads (`PADS`) level the ground first where a landmark needs it (the watchtower, the cave mouth); the quarry is a terraced cut.
- **Plant supports are unique.** The exporter rejects duplicate stems on the same face, missing founder bindings and ambiguous opening stages.

The earlier heightfield flood-fill test reached every named site from home except the deliberately isolated lake islet. That check retired with the heightfield mesher. The block export tests still check the stair route to the pond.

## Captures

The [gallery comparison](captures/model-gallery/comparison.jpg) shows eight earlier and revised models in matched lighting.

The [voxel-study audit](voxel-study-audit.md) tracks the art brief against the island.

`captures/voxel-study/` shows the revised island in daylight and at dusk, plus the homestead, cabin and creature close up.

`captures/0b-review/` holds the earlier visual-review screenshots and `report.json` (frame metrics and in-browser stream checks), produced by `pnpm --filter @symbios/web capture`.
