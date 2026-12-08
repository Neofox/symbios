# ADR 0011: Shared island terrain and obstacle rules

**Accepted 2026-12-07.** Partly superseded by [ADR 0012](0012-block-world.md) (heightfield, walking, placement and terrain format). Foundation, the 3D lead and Wave 1A agreed on the input and rules below. Waves 1B and 1D reviewed the startup and restore boundary. This is the specification for the first Go navigation slice. The current viewer plays recorded or scripted movement.

## One island input

The 3D pipeline generates [the island terrain](../../assets/runtime/terrain/island.json) from [its source](../../assets/source/terrain/island.terrain.ts). Both consumers use that exact export, the [asset catalog](../../assets/runtime/manifest.json) and the world's [spatial rules](../../worlds/island/manifest.json). The renderer already serves these terrain bytes at `terrain/island.json`. The runtime will load the same files from the installed asset directory. No second heightfield is authored in Go or under `worlds/`.

Before adding the Go reader, foundation will describe the existing version-3 terrain file in a separately versioned on-disk schema and generate both language bindings. Keep protocol 1.0.0 unchanged. At load, check format, array sizes and indices, unique and in-bounds water/ramp/deck cells within each layer, ramp direction and rise, bridge banks, world origin and units, and referenced catalog entries. A deck can cover water. Reject invalid inputs before starting the world.

## Walking and placement

- A cell is a half-open square. Compute its indices by flooring the position relative to the grid origin, divided by the cell size. The index is `z * gridWidth + x`. Cells outside the grid are impassable. Shipped land uses 1 m cells, 0.5 m height steps and a sea level of 0.25 m.
- Walk between cardinal neighbours on equal ground. Dry ground is outside all pond cells and its top is at or above sea level. To cross a one-step rise or descent, the low cell must have a ramp pointing at the high cell. Each ramp has four treads. Divide the increasing world axis into four half-open intervals, then reverse their **indices** on north/west ramps. This gives the same contact height as the mesh at an exact tread edge.
- The bridge overrides water and ground height on its five deck cells. Enter, traverse and exit along its axis at deck height. At cell (196,92) the deck is 6 m above world zero and the riverbed is 5.5 m. Walking and ground sampling need separate answers there.
- A static prop blocks its rotated catalog footprint when `blocksNavigation` is true. A 1 × 1 prop blocks the cell containing its pivot, including off-centre trees. For larger blockers, swap width and depth on odd quarter turns and require the resulting footprint boundaries to lie on grid lines. Unknown assets or misaligned multi-cell blockers are authoring errors. Mesh bounds, canopies, scatter and the visual bridge pieces do not add obstacles.
- Overlay authoritative entities on the same grid. A constructed object's integer anchor takes precedence over its transform. The seed bush, oak and cabin block 1, 4 and 20 cells respectively. The pond's water mask determines where a creature can drink from shore. Use reachable sub-cell endpoints for action ranges. The oak's recorded approach (−5.6, −6.6) is 1.456 m from its pivot, inside gather range even though the nearest free cell centre is outside it.
- Check the **entire** rotated construction footprint against the inclusive placement bounds. Require level, dry, path-free, ramp-free ground, clear of decks, blocking props and occupied construction. The finished top, ground height plus catalog `boundsMeters.max.y`, must fit below or at the 24 m world-height limit. At (150,185) the 4 × 5 cabin fits. At (64,41) the ground is 23 m and its roof would exceed the cap.

## Cabin and perception

The v1 cabin occupies its whole 4 × 5 footprint. In the shipped rotation, cell (118,135) reaches the north porch. The next cell, (118,136), is inside the solid footprint. Indoor sleep requires a reviewed asset revision with explicit traversable cells and doorway edges. Test both directions across the threshold, lateral wall collisions and a route to the bed for all four rotations before enabling it.

Only authoritative entities with real IDs enter `Observation.visibleEntities` or become action targets. Static props can block a route without becoming visible entities. The 14 named site areas currently live in the authoring source. If 1A adds place discovery, export those areas once through the shared input and project discovered places through the existing `KnownPlace` contract.

## Runtime, persistence and acceptance

1D reads the files at startup and supplies the validated data to 1A. The world builds immutable height, edge and occupancy indices in memory. Cold start and restore use the same definition. Entity changes update a separate occupancy layer. The existing `System.Step` and event log interfaces suffice.

When navigation ships, bind its static inputs to the state hash and the next private checkpoint format. Hash a versioned rule identifier followed by the exact world manifest, terrain and catalog bytes, in that order, with length prefixes and SHA-256. A catalog metadata edit also identifies a new bundle. Retain the corresponding bundle with backups and verify it before replay. Existing format-1 checkpoints have no terrain identity and need explicit provenance for migration. The current runtime keeps world history in memory.

The Go slice must reproduce the [terrain reference cases](../../apps/web/src/scene/terrain/terrain.test.ts) and give the same route and state after checkpoint/restore. From spawn (128,130), verify the drinking bank, oak approach and porch, the reachable areas of all 13 mainland sites, and the isolated lake islet. Exercise a submerged non-pond cell, a ramp edge, side entry to a bridge, a rotated blocker and an occupied placement. Changes to decorative art should not require updating hard-coded island-wide cell counts.

## First Go navigation slice

At startup `cmd/runtime` loads the seed from `SYMBIOS_WORLD_DIR` (default `worlds/island`) and the compiled catalog and `terrain/island.json` from `SYMBIOS_ASSET_DIR` (default `assets/runtime`). The [disk schema](../../contracts/terrain/v3/terrain-data.schema.json) generates both readers. The startup log identifies the bundle. Keep its three input files when retaining a terrain-backed checkpoint.

Systems query `State.Navigation()` for the current occupancy and deterministic shortest cardinal routes. Equal-length routes use north, east, south, west order. Point routes preserve the sub-cell endpoint and sample contact height. The private version-2 checkpoint and the state hash include the bundle digest. The digest covers the UTF-8 rule identifier, manifest, terrain, then catalog, each prefixed by its unsigned 64-bit big-endian byte length. The next movement slice will use these queries to advance `move_to` actions on simulation ticks.
