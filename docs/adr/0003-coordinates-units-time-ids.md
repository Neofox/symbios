# ADR 0003: Coordinates, units, time, IDs and the voxel grid (draft)

**Status:** Accepted for units, time and IDs. Spatial grid values are **DRAFT pending Wave 0 cross-review with the 3D lead**. No 3D lead was reachable during Wave 0A, so every value below marked *draft* is a proposal for that review.

## Decision

### Space

- **Units:** meters. The coordinate system is right-handed with **+Y up**, **+X east** and **−Z north**, so +Z points south toward the default camera. This matches glTF and Three.js, so assets need no axis conversion.
- **Yaw:** radians about +Y, normalized to [−π, π]. Yaw 0 faces +Z; +π/2 faces +X. glTF assets face +Z, so their yaw 0 is their authored forward. `Transform` is `{ position: Vec3, yaw }`. Creatures do not pitch or roll in Genesis.
- **Grid-placed objects** use `QuarterTurns` (0–3, counter-clockwise seen from +Y), not free yaw. The world yaw is `quarterTurns·π/2`.
- **Asset pivot:** the bottom-center of the footprint, at ground level.
- **Bounds:** an asset's `boundsMeters` is an `Aabb { min, max }` in pivot space at QuarterTurns 0. `dimensionsVoxels` (`VoxelExtent`) gives its integer voxel size.
- **Cells:** `GridCoord { x, z }` are integer cell indices. Cell (0,0) has its minimum corner at `spatial.origin`. Cell centers are `origin + (x+0.5, 0, z+0.5)·cellSize`.
- **Footprints:** `GridFootprint { width, depth }` in cells, measured before rotation. For a rotation of 1 or 3, width and depth swap. A placed object's `anchor` is its minimum-x, minimum-z occupied cell after rotation.

### Island grid values (`worlds/island/manifest.json`, *draft*)

| Value | Draft | Notes |
| - | - | - |
| `cellSizeMeters` | 1.0 | Navigation and construction cell. |
| `voxelSizeMeters` | 0.0625 | 16 voxels per meter, so a 1 m cell holds 16 voxels per side. The test `invariants_test.go` requires `cellSize / voxelSize` to be an integer. |
| `heightStepMeters` | 0.5 | Stepped terrain; 8 voxels per step. |
| grid | 64 × 64 | Origin (−32, 0, −32): the island is centered on the world origin. |
| placement bounds | cells (8,8)–(55,55), max height 6 m | Keeps construction off the shoreline. |

The `AssetManifest` contract (`asset-manifest.schema.json`, fixture `draft-island.json`) is also *draft*. The manifest carries `manifestVersion`, `voxelSizeMeters`, `paletteId` and a list of assets. Each asset carries:

- a version and category;
- the source format and runtime `.glb` path;
- `dimensionsVoxels`, `boundsMeters` (in pivot space) and `footprint`;
- animation clips (`name`, `loop`, `durationMillis`; mapping clips to activities is a renderer concern);
- attachment points;
- license and provenance.

The 3D lead owns its final shape in Wave 0B.

### Time

- Every timestamp is an integer number of milliseconds:
  - `UnixMillis` is wall time, UTC;
  - `SimMillis` is simulated time since world start;
  - `DurationMillis` is a span.
- `tick` is the 10 Hz simulation step (`stepMillis` 100). `bioStepMillis` 1000 runs biology and ecology on every tenth tick.
- `timeOfDay` is in [0, 1): 0 is midnight and 0.25 is 06:00. One simulated day lasts `dayLengthMillis`.
- No float seconds appear anywhere on the wire.

### Money

Money is integer **microdollars** (1 USD = 1,000,000). Prices are microdollars per one million tokens.

### IDs

IDs are lowercase, prefixed and opaque (`common.schema.json` holds the exact patterns):

- `wld_ ent_ gol_ mem_ jrn_ dev_` take 3–40 characters of `[0-9a-z]`; `cap_` also allows `_`;
- `cmd_ req_ rsv_ ep_` take 8–40 characters. These are minted by issuers or from `crypto/rand`, so they get a minimum length that makes collisions unlikely;
- sensor IDs are unprefixed keys, unique within one device;
- model IDs are operator-configured strings (`^[a-z0-9][a-z0-9._:-]{0,79}$`).

- **Who mints them:**
  - entity IDs are minted by Go (`ent_%06d`, deterministic);
  - command and request IDs by their issuer;
  - reservation and epoch IDs by Go from `crypto/rand`.
- **Slugs** (`food.berry`, `recipe.twig_stool`, `creature.prototype`) name item, recipe, asset and species types.

## Consequences

- Art and simulation share one table of grid numbers (`SpatialRules`). Changing one value is a contract change that both leads review.
- Nothing depends on float equality of positions. Grid placement is checked on integer cells.

## Open (Wave 0 review with the 3D lead)

- Confirm the voxel size (1/16 m), the height step and the 1 m cell against the art slice.
- Confirm the asset pivot and forward axis conventions in the GLB export pipeline.
- Settle construction bounds and whether multi-cell assets rotate around their anchor or their center. Anchor is proposed above.
- Settle whether creatures need pitch, for example on stairs. It is cosmetic, so the proposal is renderer-only.
