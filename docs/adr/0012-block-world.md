# ADR 0012: Block world

**Accepted 2026-12-08.** Jérôme decided to rebuild the world as 0.5 m blocks, the whole design at once, built by one executor. This ADR supersedes the heightfield, walking, placement and terrain-format rules of [ADR 0011](0011-shared-island-terrain.md), and the 1 m cell and terrain heightfield parts of [ADR 0003](0003-coordinates-units-time-ids.md). Those superseded rules keep governing the existing code until roadmap plans 2 and 3 delete it. ADR 0011's "one island input" principle and its bundle identity carry forward (see below). The design is in the [block world spec](../superpowers/specs/2026-12-08-block-world-design.md); the build order is in the [roadmap](../superpowers/plans/2026-12-08-block-world-roadmap.md).

## Context

The island was a heightfield with prefab objects on a 1 m grid. Creatures must be able to dig and build anywhere, so the ground becomes blocks. Go owns the volume. Viewers download it and apply numbered changes. The encodings below must produce the same bytes in Go and TypeScript, so they are fixed here and covered by shared test vectors.

## Decision

### Volume and order

- Blocks are 0.5 m cubes. The volume is 512 × 80 × 512 blocks from origin (−128, −8, −128) m. `by` 0 is bedrock. World y = −8 + 0.5·by.
- Chunks are 16³ blocks, giving 32 × 5 × 32 = 5,120 chunks. The chunk edge is fixed at 16: the schema's `chunkSize` allows only 16, and `ValidateRules` requires it.
- The cell index in a chunk is `x + 16·(z + 16·y)`. The chunk index is `cx + 32·(cz + 32·cy)`. Both put x fastest, then z, then y.
- A full download may omit a chunk only when it is all air, dry and at revision 0. A chunk's `revision` is the event cursor of the last event that changed the chunk, and 0 in a starting world. A reader reconstructs an omitted chunk as all air, dry, revision 0, with the all-air dry fingerprint.

**Partial download.** A `?chunks=` response lists exactly the requested chunks, ascending, each one present even if it is all air. `volume`, `materials`, `water`, `props`, `scatterSeed` and `fingerprint` are always the whole world's, so a client merges the chunks into its store and then verifies.

### Material table

- `WorldManifest.blocks.materials` lists the materials. A material's index is its position in the list. Index 0 is `air`.
- The table is append-only. A slug is never moved, reused or removed.
- Only ground and building materials may be diggable, placeable or wettable. `ValidateRules` enforces it.
- **Liquids (plan 5, L1).** At least one material is `fluid`, and a material carries `liquid` (`minDepthMm`, `spillHeadMm`, `lipLitersPerTick`, `stepTicks`, `wets`) exactly when its category is `fluid`. `spillHeadMm` lies between `minDepthMm` and 500, the block edge in millimetres, so a pool at its spill level never sits below its own minimum depth (I27). A volume with a fluid has `blockMeters` 0.5: the 500 mm layer and the 125 L block belong to the 0.5 m block, not to a liquid, so the integer litre arithmetic below never meets another edge (I28). `ValidateRules` and `ValidateWorld` refuse each breach, naming the material.
- Two ground materials are added to today's palette, `autumn_floor` and `pond_bed`, so the converted island keeps its autumn wood and pond beds.

### Run encoding

A chunk's 4,096 material indices travel as standard base64, with padding, of consecutive little-endian `uint16` pairs `(material, count)`. The runs follow ascending cell index, the in-chunk order above.

- Count is at least 1. The counts sum to 4,096.
- Adjacent pairs never share a material. This is the canonical form. Non-canonical input is rejected, not normalised.
- The longest possible string is 21,848 characters (4,096 pairs, 16,384 bytes).
- Decoding follows the rules in "Decoding" below.

### Wet encoding

Wet cells use the same run encoding over the values 0 and 1. It is omitted when the chunk is dry.

### Chunk fingerprint

SHA-256 over two parts in order. The fingerprint is the first 8 bytes as 16 lowercase hex characters.

1. The 4,096 material indices in ascending cell index, as little-endian `uint16` (8,192 bytes).
2. 512 wet bytes. Cell i is bit `i & 7` (least significant first) of byte `i >> 3`. All 512 bytes are zero when the chunk is dry.

### World fingerprint

SHA-256 over the following, in order. The fingerprint is the first 8 bytes as 16 lowercase hex characters.

1. For every chunk index of the volume, ascending (5,120 for the island), the 8 raw bytes of each chunk's fingerprint. An omitted chunk counts as the all-air, dry fingerprint.
2. Then each water body in ascending `id` byte order:
   - the UTF-8 `id`, then `0x00`;
   - a kind byte: sea 0, spring 1, pool 2;
   - `anchor.x`, `anchor.y`, `anchor.z` (block coordinates, int16 little-endian each);
   - `levelMm` as int32 little-endian;
   - `volumeLiters` as int64 little-endian, −1 when absent;
   - `inflowLitersPerTick` as int32 little-endian, −1 when absent;
   - the fall count as uint16 little-endian;
   - then each fall in list order: `at.x`, `at.y`, `at.z` (block coordinates, int16 little-endian each), followed by `to` in UTF-8 and `0x00`;
   - the pending seed count as uint16 little-endian, 0 when `pending` is absent;
   - then each pending seed in list order: `x`, `y`, `z` (block coordinates, int16 little-endian each).

Plan 5 added the pending count and seeds (I17), so every world fingerprint changed once, the island export's included: its cells, wet bits and bodies did not.

"Absent" means the optional field is missing from the body: an infinite volume for the sea and springs, and no inflow for bodies that are not springs.

`falls` is a canonical list. It is sorted by the volume cell index of `at`, `at.x + sizeX·(at.z + sizeZ·at.y)`, ascending, where sizeX and sizeZ are the volume's block dimensions (512 and 512 for the island), then by the UTF-8 bytes of `to`. The order is strictly ascending: no two falls share both `at` and `to`. Writers sort. Validators reject an unsorted list and a duplicate.

### Water bodies

The bodies are flat surfaces at a level, with falls between them, as in the voxel study.

1. **Water cell.** A cell is a water cell when its material's category is `fluid`. Plan 5 allows more than one fluid material, each a liquid (L1); "water cell" then means a cell of any liquid, and a body's liquid is its anchor's material.
2. **Anchor.** Every body has a required `anchor`, a cell of its region; validators require nothing more (plan 5, W7). A converted starting world still anchors each body at its cell with the smallest volume cell index `x + sizeX·(z + sizeZ·y)`: the lowest cell, then the one furthest north (−z), then the one furthest west (−x). Under W7, when the anchor cell leaves its body, the new anchor is its smallest-index face-neighbour in the same body; under B1, when the anchor's group of a split search exhausts while another is open, the anchor moves to the smallest-index seed still open. The world applies both as plan 5's edits and flow land.
3. **Region.** A body's region is the 6-connected component of cells of its liquid flooded from its anchor and its `pending` seeds together. The flood fill crosses chunk boundaries, and an omitted chunk is air. It never crosses onto another liquid: two liquids that touch are two regions (L2).
   - The anchor is a cell of the body's liquid. Each pending seed is a cell of the same liquid, and the list is ascending by volume cell index and unique.
   - Regions of different bodies are different components. Cells of one liquid in different bodies are therefore never 6-adjacent: bodies that touch are one body (spec §6). A region holds no other body's anchor or pending seed.
   - Every water cell of the world, of any liquid, lies in exactly one body's region. There is no orphan water.
4. **Kind fields.** A sea has neither `volumeLiters` nor `inflowLitersPerTick`. A spring has `inflowLitersPerTick` and no `volumeLiters`. A pool has `volumeLiters` and no `inflowLitersPerTick`. At most one body is a sea.
5. **Falls.** A fall's `to` is not its own body's id, and it names an existing body of the same liquid (I29) whose `levelMm` is lower than this body's. Its `at` is a cell of this body's region.
6. **Wet (contact wetness, plan 5, W8).** A cell is wet exactly when its material is `wettable` and one of its six face-neighbours holds a liquid whose `wets` is true. Only ground and building materials may be wettable, so air, liquids and bedrock never are. Both validators check it (plan 5 Task 2). Under W8, every cell write, by edit or flow, recomputes the wet bit of the written cell and its six neighbours; the world does so from plan 5 Task 4, and until then an edit does not update its neighbours' wet bits. Plan 4 only required wet bits to sit on wettable materials; that let dry dirt be built on a pool.

### Water units

`levelMm` is world y in millimetres (the sea is at 375). `levelMm` and `volumeLiters` are integers, so hashing and the simulation are exact. One block holds 125 L (`BlockLiters`), one layer is 500 mm (`LayerMm`), and 1 mm over a 0.25 m² cell is 0.25 L. The sea is an infinite body at 375 mm. This is a stated exception to ADR 0003's metres.

**A pool's volume is authoritative and its level derives from it (plan 5, W1).** With `base = round(1000 · origin.y)` (half up, as `Math.round`), layer y's bottom is `base + 500·y`. Let `n(y)` be the body's region cells in layer y. The lower layers fill first: walking the layers that hold cells upward, with `below` the litres of the full layers passed, the level lies in the first layer t where `V ≤ below + 125·n(t)`, or in the highest layer with cells, so a level may rise above the region's top:

    levelMm = bottom(t) + floor((8·(V − below) + n(t)) / (2·n(t)))

that is, `4·(V − below) / n(t)` millimetres above the layer's bottom, rounded half up. `ValidateWorld` refuses a pool whose `levelMm` is not this value. Springs and the sea keep their stated levels. The inverse, the litres a region holds at a level, sums each layer's depth `clamp(levelMm − bottom(y), 0, 500)` times `n(y)` (the highest layer is not capped at 500), and divides by 4 once per body, half up: `floor((Σ + 2) / 4)`. A starting world's pool volume is this inverse at its authored level, and a converter refuses an authored level that the forward formula does not give back. `blocks.LevelOf`, `blocks.LitersAt` and `blocks.BaseMm` in Go, `levelOf`, `litersAt` and `baseMm` in TypeScript, implement both; `block-vectors.json` pins them. This closes the item plan 4 left open ("Open" below).

### Decoding

A decoder accepts exactly what the canonical encoder produces and rejects anything else. The error names the chunk index or the body id. Go and TypeScript make the same checks in the same order, with the same messages. Go adds a `blocks: ` prefix to every message except those of the run and wet decoders.

The wire is canonical JSON as Go emits it: integers written without a fraction or exponent, and no duplicate object members. A reader may reject any other spelling, so Go and TypeScript can disagree only on input that no canonical encoder writes (plan 2 follow-ups, findings 3–5).

Messages print strings between double quotes without escaping, integers in decimal, and every other number as JavaScript's `String(n)` prints it. `block-vectors.json` pins every decoding, validation and fingerprint message in full; the rules tests of both languages pin the `ValidateRules` messages.

Run encoding, for chunk data and wet strings:

- Base64 padding is required. The alphabet is RFC 4648 §4. No whitespace or line breaks. Trailing bits are zero.
- The decoded length is a non-zero multiple of 4.
- Counts are at least 1 and sum to 4,096.
- Adjacent pairs differ in material.
- Every material index is below the material table length.
- Wet values are only 0 or 1. `wet` is absent when the chunk is dry, and is never an empty string.

`VerifyFingerprints` first checks the volume, before it sizes anything from it: `chunkSize` is 16, and every axis of `size` is a positive multiple of 16. It then decodes the chunks as below and compares the fingerprints.

`ValidateWorld` checks a full download against the rules, in this order:

1. The volume equals the rules', compared field by field in schema order: `origin`, `blockMeters`, `size`, `chunkSize`. The error names the first field that differs. The material table equals the rules', and every material's liquid rules hold (L1, I27, I28).
2. The volume is cut into whole 16-block chunks, as above. Chunk entries are ascending by index, unique and inside the chunk range, and each one decodes. Wet bits are set only on wettable materials. The chunks are checked one by one, in order.
3. There are at most 256 bodies, the schema's bound. Then, per body in order: its id is unique and ascending by bytes after the previous body's, and it is not a second sea.
4. Each body has the fields its kind requires, and none that it forbids.
5. Every anchor lies inside the volume and is a water cell. Its material is the body's liquid.
6. Each body's pending seeds, in order: a seed lies inside the volume, is a water cell, and is the body's liquid; the list is ascending by volume cell index, with no duplicate.
7. For each body in order, its region, flooded from its anchor and its seeds, holds no other body's anchor or pending seed.
8. Every water cell, of any liquid, lies in a body's region. An orphan is reported in its chunk.
9. Each pool's `levelMm` is the level its `volumeLiters` gives over its region (W1, "Water units").
10. For each body's falls, in order: `to` is another body; that body exists; it is a body of the same liquid; its level is lower; `at` lies inside the volume; `at` is a cell of this body's region. The list is in canonical order, strictly ascending, with no duplicates.
11. Contact wetness (W8): a wet cell has a face-neighbour holding a liquid that wets, and a wettable cell with one is wet. The first offending chunk, then cell, in ascending order, is reported. Validators mark the face-neighbours of every cell of a wetting liquid, then compare marks and wet bits in the chunks that hold either: never a scan of every neighbour of every cell.

### One island input

ADR 0011's principle carries forward. The 3D pipeline authors the export, Go loads that exact file, and nobody regenerates it. ADR 0011's bundle identity and digest also carry forward, and the starting world export joins the bundle. The bundle identity is SHA-256 over the navigation rules version, exact manifest bytes, uncompressed starting-world JSON, and exact catalog bytes in that order. Each input has an unsigned 64-bit big-endian byte-length prefix. The gzip bytes are not hashed or compared, because they depend on the deflate implementation.

### Grid

A feet cell needs solid support, air or shallow water at its feet, and three air cells above. All four body cells must clear blocking occupants.
Cardinal moves cross at most one layer. The swept head cell on the lower side must clear the step in both directions.
Uniform-cost search tries north, east, south and west, with level cost 2 and step cost 3. Equal costs retain their first parent.
Contact height changes at the column boundary. Entity arrival uses distance to the snapped footprint rectangle, with 1 m of vertical tolerance.
The block edge is 0.5 m and contains eight 0.0625 m art voxels. Anchors and action cells are integer `BlockPos {x,y,z}` relative to the volume origin. The anchor is the minimum occupied X/Z block after rotation; its Y is the base layer and must match the transform. Footprint width and depth count blocks before rotation. For an unanchored pivot, snap each horizontal minimum to `floor((position - origin) / blockMeters - rotatedExtent / 2 + 0.5)`. The inclusive island placement box runs from (16, 1, 16) through (495, 63, 495).

### Edits

Decided by plan 4 (2026-12-09). Every committed dig, build, clear or gather, and later every coalesced flow update, is one durable `blocks_changed` event: `{type, cause, changes[{b, from, to, wet}], chunks[{c, fingerprint}], scenery[{id, cleared, gathersLeft}], water{bodies, removed}}`. There is no separate `water_changed`, so one seq covers a breach.

- `cause` is `dig`, `build`, `clear`, `gather`, `flow` or `admin`.
- `changes` is a cell list. `b` is a `BlockPos`, `from` and `to` are material slugs, and `wet` is the cell's wet bit after the edit, always explicit. The contract lint forbids tuples, so `b` is never `[x, y, z]`.
- `chunks` lists every chunk with a changed cell, ascending by its flat index `c` (as `BlockChunk.i`), with its fingerprint after the edit. It carries no revision: the event's seq becomes the revision of each listed chunk and of the block summary.
- `scenery` gives the state after the edit of each prop the edit touched, by its persistent `scn_NNNNNN` id. A gather changes no chunk, so only the summary revision moves.
- `water.bodies` replace the bodies with those ids or add new ones, with their fall lists; `water.removed` ids are dropped after. Both stay empty until water flows (plan 5).

Static props carry persistent scenery ids, numbered in export order and never reused.

**Ruling: revisions, scenery and the fingerprint** (plan 4, E2, E4, I14).

- **Revisions.** A chunk's revision and the summary revision are seqs of committed `blocks_changed` events, so `chunks[]` carries no revision. Once the event log assigns the seq, the runtime stamps it onto the state it installs. A chunk keeps the seq of the last event that changed one of its cells. The summary takes the seq of every `blocks_changed`, including a clear or gather that changes no chunk. A seq that does not move the summary forward fails the commit. *(Extended 2026-12-17: the seq of every `snow_cover_changed` moves the summary revision too, since the world fingerprint hashes the snow cover. See [ADR 0022](0022-four-seasons.md#snow-cover-in-the-block-world).)*
- **Scenery.** Scenery state rides `blocks_changed` and the `/blocks` props.
  - Each event carries the touched props' `cleared` and `gathersLeft`, always both.
  - `/blocks` gives a prop `cleared` only when it is true, and `gathersLeft` only after the prop's first gather. A fresh download therefore lists the same props as the export.
- **Fingerprint.** The world fingerprint excludes scenery: it still covers only chunks and water.
  - **Cost:** a viewer that applied a scenery change wrongly, at the right revision, is not detected. Only a missed event is caught, because the summary revision moves past the viewer's.
  - A reload restores the true state.

### Liquid simulation (plan 5)

Decided by plan 5 (2026-12-10). The plan's Decisions table (`docs/superpowers/plans/2026-12-10-block-world-5-water.md`) holds the full rulings; this section records what the world does. The codec rules above already carry W1, W6, W7, W8, L1 and L2.

- **Liquids are data (L1, L3).** A `fluid` material carries `liquid {minDepthMm, spillHeadMm, lipLitersPerTick, stepTicks, wets}`; water's is `{125, 375, 125, 5, true}`. The Go core (`internal/world/liquid*.go`: the index, the classifier, the spill law, spread, drain, lips and pours, merge and split, the ledger and the cadence) reads a `liquidSpec` built from that entry and holds no water value. Water-only code stays in `water*.go`: the sea and spring kinds, the `Observation` water list and the island's gate tests.
- **Minimum depth (W2).** Water spreads into a cell only if that cell's layer still holds at least `minDepthMm` afterwards. A layer empties, and its cells become air, only when the level is at or below the layer's bottom, so draining never leaves a film. Volume is conserved throughout.
- **The step (W3, W9).** `LiquidSystem` steps each liquid on the ticks where `tick % stepTicks == 0` (every 5 ticks, 2 Hz, for water), in ascending material ID, and moves `stepTicks` ticks' worth of litres. Each step runs, in order: inputs, spill, level, dirty cells, split, emit. The runtime orders the systems `[liquids, actions]`, so a dig is answered at the next water step.
- **Spill order and law (W3).** The spill pass covers every body with counted lips, plus the spring, on every step, upstream first: descending start-of-step level, then ascending ID. A body spills only the volume above its **spill level**, the bottom of its lowest counted lip's layer plus `spillHeadMm`, and at most `min(V − LitersAt(spill), lipLitersPerTick · stepTicks · lipCells)` per step. The volume is shared across its falls by lips, in ascending `at` order, with the integer remainder to the first fall. A counted lip with no fall adds its portion to the first fall; a body lists at most 256 falls (the schema's `falls.maxItems`), the first in canonical order, and a lip beside none of them counts the same way. When the body has no fall, each lip's portion pours onto its landing cell as a new body (I8). *(Amended 2026-12-14: falls and dry-ground pours share this one allowance per step, and a body with falls can still pour at a dry lip. See [liquid law 7](#amended-2026-12-14-liquid-laws-5-6-and-7).)* At rest each pool of the island's chain receives the spring's 200 L per step and passes on exactly 200 L, so the export is a steady state that emits nothing. A breach lowers a pool only when the new lip's layer is below its lowest lip layer.
- **The sea and the spring (W4).** The sea is infinite at a fixed 375 mm: it absorbs every transfer into it and spreads for free. The spring keeps its level and emits up to `stepTicks · inflow` per step through its falls, capped by their lip capacity; inflow that cannot leave is never created. *(Amended 2026-12-14: the spring also pours at dry lips, within the same allowance. See [liquid law 7](#amended-2026-12-14-liquid-laws-5-6-and-7).)* Each liquid keeps a cumulative ledger `{springOut, seaIn, seaOut, inputIn}` in `State`, the hash and the checkpoint, and `Σ finite(t) = Σ finite(0) + springOut − seaIn + seaOut + inputIn` holds on every step.
- **The volume edge (I13).** The edge of the volume is a wall for every liquid. A finite body joins the sea only by face contact with sea cells, an ordinary merge. This supersedes "on the volume edge a finite body merges into the sea" and the spec's "everything outside the volume counts as sea". On the island every edge column is sea, so nothing there differs.
- **Merge and closing falls (W5).** Bodies merge when their cells become face-adjacent, or when a fall's target reaches its source's level. The survivor is the sea, then the spring, then an ID without the `wb_f` prefix (`wb_f` followed by digits only), then the larger start-of-step volume, then the smaller ID, so a body the step formed never absorbs a named one, whatever their volumes (the final review). *(Amended 2026-12-14: the survivor also inherits the spill allowance the absorbed body used in the step. See [liquid law 7](#amended-2026-12-14-liquid-laws-5-6-and-7). Liquid law 8 leaves out what either body sent the other; see [ADR 0016](0016-w4-review-corrections.md).)* A fall that closes because its target is no longer lower re-dirties the source's lips beside its `at`: at the end of the level phase (`closeFalls`, plan 5, Task 8), so the same step's dirty pass makes the connecting write and equal-level bodies merge; and, for a fall the step's dirty pass closes and the commit drops, or one an edit drops, when it is dropped (`redirtyClosed`, the final review), so the next pass merges the pair. The commit reads each fall listed as the step began at its target's survivor through the step's merges, so a fall whose target the same step absorbed closes too, against the body that took it (the final residuals).
- **Split (W6).** A cell that leaves a body runs a local test in its 3 × 3 × 3 box. A cut that may disconnect the body lists one representative per neighbour group in `pending` (at most 64). One multi-source search from the seeds, round-robin, at most 8,192 visits per tick over all bodies in ascending ID, resolves it. A group that exhausts while another is open becomes a new body `wb_fNNNNNN`, numbered from a counter in `State`; the rest keeps the ID, which therefore follows the part still searching, not the anchor. When the anchor's group is the one that exhausts, the anchor moves to the smallest-index seed still open (B1). The new part gets its geometric volume at the common level, each layer capped at a full layer; the keeper gets the remainder. A sea split counts the cut part in `seaOut`. At 256 bodies no new body forms.
- **Building into water (W7b, W12).** A build into a water cell does all of this in its own `blocks_changed`: it removes the cell from the body, keeps the volume and recomputes the rising level, moves the anchor if needed (W7), drops any fall whose `at` was the cell, runs the local split test, updates wet bits and dirties the cell and its neighbours. A build over a lip drops the lip, and each body that held it keeps only the falls its other lips still give. A dig changes no body; it dirties the dug cell and its six neighbours. `holds_back_water` is gone; `cell_not_empty` refuses a build that would remove a body's last cell, or one into a body with 64 pending seeds. Every commit and every save between water steps validates.
- **Budgets and events (W9, W11).** Per tick, shared by the liquids that step on it in ascending material ID: at most 256 cell writes (wet-only flips excluded), 192 touched chunks and 8,192 split visits. Work left over stays in the dirty set for the next step. A tick emits at most one `blocks_changed` with cause `flow`, no actor and no subjects: the cell changes in write order, then the wet-only changes, every touched chunk, and the full replacement of each body whose fingerprinted fields changed. A steady state emits nothing. The runtime stamps a flow event like an edit.
- **Checkpoint v7 (W15).** A checkpoint saves and hashes, per liquid in ascending material ID, the dirty cells, the waiting cells with their reasons, the scheduled layer scans, the open split searches (each group's queue and visited ranges, groups saved rotated, next-to-visit first), each body's lip set and the ledger; beside them the liquid inputs and the next `wb_f` number. The cadence phase is `tick % stepTicks`, not stored. v6 checkpoints are refused; there is no migration.
- **Inputs (R1).** `State` holds saved, hashed `inputs`, each `{ID, Material, Area {X0, Z0, X1, Z1}, MmPerStep}`, set through `(*State).SetLiquidInputs`. On each step of that liquid, before the spill pass, every finite body of the input's material gets `round_half_up(MmPerStep · columns / 4)` litres, where `columns` counts its surface columns inside the area; the sea and the spring are skipped. `inputIn` counts them. Plan 5 only exposes and tests inputs; a later weather system or the environment mapping drives them.

### Amended 2026-12-11 (W3, contact and soil)

A wettable block is wet exactly while at least one face neighbour contains a wetting liquid. Recompute contact on each edit or flow. Root-zone moisture persists separately and changes only through accounted transfers. Roots and lingering ground colour use that field. The contact bit has no timer.

The last contact clears immediately. A wettable material can have zero soil capacity. Go and TypeScript keep the W8 six-face validation, wet-only flips, run encoding and chunk and world fingerprints above. Field changes alone emit no block event and advance no block revision. *(Extended 2026-12-17: snow cover, a field change the world fingerprint hashes, is the exception. Its `snow_cover_changed` seq becomes the summary revision, and no chunk revision moves. See [ADR 0022](0022-four-seasons.md#snow-cover-in-the-block-world).)*

The spread threshold governs adding cells. A draining pool retains its final cell until it has zero whole litres left. At removal, credit any sub-litre remainder once to the local surface balance in millilitres. This water can evaporate or transfer and has no contact bit. One millimetre over a 0.25 m² column contributes 250 mL. Exchange with the whole-litre ledger adds `fieldIn` and subtracts `fieldOut` from the finite total. The [W3 design](../superpowers/specs/2026-12-11-world-3-hydrology-design.md) defines the combined balance.

### Amended 2026-12-14 (liquid laws 5, 6 and 7)

The liquid system's law version went from 4 to 7 on 2026-12-13. Each step changes replay, so each needs a fresh store; an older save reopens only with its original runtime and bundle ([contracts README](../../contracts/README.md)). Checkpoint format 12, protocol 6.0.0, block format 2, the five-tick cadence and the material parameters are unchanged.

**Law 5** (`9eb1883`, then `53fbf9c`, `11ba28a` and `14d45db`). A volume gain can fund another cell before the surface rises a whole rounded millimetre, so a gain or a redistribution rechecks the body's shallow edges. A merge can fund an edge even while the merged level falls. A receding pool can yield a shared edge to another claimant. The opening frontier records shallow and creature-occupied cells, so a later gain or a creature's move releases them. Cells already affordable at startup enter the first ordinary budgeted pass. [Transport review](../reviews/2026-12-13-transport.md)

**Law 6** (`f5f11e7`). Runoff still takes an adjacent downhill receiver at once when that receiver's surface lies below the top of the starting bed. Otherwise it searches the connected flat and ranks every outlet it finds by the height of the receiving surface in world millimetres (`outletLevel` in `internal/world/runoff.go`). A liquid cell, or liquid just above a bed, counts at its body's level. A dry bed counts at its top plus its film depth in whole millimetres. Equal heights keep the bed order z, x, y. A full pool at or above the contour therefore competes with the other outlets instead of taking the runoff. The search keeps its limit of 8,192 visits per liquid step. The routing speed-up `dde90ef` changes no result. [Outlet review](../reviews/2026-12-13-water.md)

**Law 7** (`bfcd6b7`). Falls and pours onto dry ground draw on one allowance per body per step: `min(V − LitersAt(spill), lipLitersPerTick · stepTicks · lipCells)` for a finite body, and for a fixed-level body what it can emit: `min(stepTicks · inflow, lipLitersPerTick · stepTicks · lipCells)` for the spring, the full `lipLitersPerTick · stepTicks · lipCells` for the sea. The step records, by body ID, the litres each body has released (`spillUse.total`) and, separately, the litres it released itself (`spillUse.own`, in `liquidspill.go`). The records last one step. [Shallow pool review](../reviews/2026-12-13-shallow.md)

- The spill phase sends a body's volume through its falls as above and records it. A dry lip's portion still goes to the first fall there.
- In the dirty pass, a dry lip pours its integer share (`pourShare` in `liquidpass.go`). `lipCells` counts the body's lips at its start-of-step level and `capacity = lipLitersPerTick · stepTicks · lipCells`. For a finite body, `excess` is the volume still above the spill level after earlier debits, and the share is `min(excess + total, capacity) / lipCells`, then at most `excess` and `capacity − total`. Adding back what the body already released keeps successive dry lips' shares equal. For a fixed-level body, the spring or the sea, the share is `min(supply / lipCells, supply − own, capacity − total)`, where `supply` is its emitted allowance.
- A body with falls can still pour at a dry lip while excess and allowance remain, for example after a merge brings it volume or lips. A fixed-level body pours at dry lips the same way. None spends the allowance twice.
- A lip found later in the step can change `lipCells` and so the share, but does not renew the allowance. Earlier transfers stand.
- When bodies merge (`mergeBodies` in `liquidmerge.go`), the survivor adds the absorbed body's `total` to its own. *(Liquid law 8, [ADR 0016](0016-w4-review-corrections.md): less the litres either body sent the other in the step, which are still inside the survivor.)* It does not inherit `own`, so water another body released never uses up the spring's inflow.

The plan 5 text above was already incomplete before law 7. The dirty pass already let a body with falls pour at a dry lip, and the spring already poured at dry lips as well as through its falls (`pourShare` at `5971d57`). Law 7 bounds both by the shared allowance.

### Change policy

Contracts are changed in place in `contracts/v1`, removals included, while the project is pre-release. Each change bumps `contracts/v1/VERSION`. Pre-release peers require an exact version match, so the bump is a label: minor when a change only adds surface (a new required field for a new feature counts), major when it removes or changes existing surface. There is no `v2/` directory and no migration of stored data. `contracts/README.md` carries the rule.

## Consequences

- The roadmap's 8 plans are built by one executor. The ownership table in `AGENTS.md` and its ground rule 1 do not apply to them.
- The heightfield, `TerrainData`, terrain v3 contract, Go terrain navigation, heightfield mesher and 1 m grid are deleted by the plan the roadmap names, not kept behind a flag. One exception, ruled 2026-12-09: the island's offline authoring script may keep a heightfield as its private input to the block converter. Nothing in the runtime, the viewer or the contracts reads it.
- Go and TypeScript implement the encodings from this text and pass the same vectors.
- A dense `Uint16Array` volume is 42 MB. Stores keep a uniform chunk as one value.
- Old stored events and checkpoints are not readable after a contract bump.

## Alternatives

- Keep the heightfield and add placed blocks. Rejected: no caves, overhangs or tunnels.
- Float water levels in metres. Rejected: hashes and the simulation would depend on rounding.
- A `v2/` contract directory with migration. Rejected: the project is early and has no data worth keeping.

## Open

- ~~Whether pool volume becomes authoritative and checked by validators (plan 5).~~ Closed by plan 5 (W1): the volume is authoritative and both validators check the level it gives ("Water units").
