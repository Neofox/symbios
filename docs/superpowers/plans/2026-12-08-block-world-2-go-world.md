# Block world plan 2: the Go world on blocks (2.0.0)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The Go world runs on the block volume. It:
- loads the island export as its tick-0 world;
- walks creatures on blocks;
- measures footprints on the 0.5 m grid;
- hashes and checkpoints blocks without copying the volume;
- serves `GET /blocks`.

The contracts move to the block grid at 2.0.0, and the heightfield navigation and the 1 m grid are deleted from Go.

**Architecture:**
- **Volume.** `internal/blocks.Volume` is a copy-on-write chunk store.
  - Chunks belong to a generation, and a clone starts new generations, so writes copy a chunk once and then write in place.
  - Fingerprints and run encodings are cached per chunk.
  - A volume diffs against the starting volume and restores from that diff.
- **Bundle.** `internal/world.Bundle` replaces `Terrain`. It holds the manifest, catalog footprints, the starting `BlockWorld` and its volume, static prop occupancy and the standability index. Its identity hashes the rules, the manifest, the export JSON and the catalog.
- **State.** `State` holds a `*blocks.Volume` and a per-chunk standability index, both shared copy-on-write by `State.Clone`.
  - `Navigation` is a per-call snapshot that adds entity occupancy.
  - Routing is a uniform-cost search with a bucket queue.
- **Runtime.** `State.Clone` replaces the marshal and restore staging in `runtime.change()`. `Snapshot()` carries the block summary, and `/blocks` serves the live volume under the runtime lock.
- **Contracts.**
  - One bump to 2.0.0 (Task 5); the grid switch lands under it (Task 6).
  - Until Task 6, Go reads the 1 m catalog footprints and construction anchors through two small conversions that Task 6 deletes.

**Tech Stack:**
- Go stdlib (`compress/gzip`, `crypto/sha256`, `encoding/json/v2`) and the generated bindings.
- TypeScript (erasable) with vitest, and Ajv through `@symbios/contracts`.

**Spec:** `docs/superpowers/specs/2026-12-08-block-world-design.md`: the amendment, then §1, §7, §9 and §11. ADR 0012 is normative for the codec, fingerprints and download. The roadmap is `docs/superpowers/plans/2026-12-08-block-world-roadmap.md` ("Carried from plan 1", plan 2).

## Global Constraints

- **Read first:** `AGENTS.md`, `docs/architecture.md`, `docs/adr/0012-block-world.md`, `contracts/README.md`, and this plan's spec sections.
  - The block-world base section of `AGENTS.md` suspends the ownership table for this work.
  - Every other rule there holds.
- **Volume.**
  - 0.5 m blocks; 512 × 80 × 512 from origin (−128, −8, −128) m; `by` 0 is bedrock; world y = −8 + 0.5·by.
  - Chunks are 16³, giving 32 × 5 × 32 = 5,120.
  - Cell in a chunk = x + 16·(z + 16·y). Chunk index = cx + 32·(cz + 32·cy).
- **The starting world never changes in this plan.** `assets/runtime/world/island.blocks.json.gz` keeps world fingerprint `3e5df26d335c01ad`, and `pnpm --filter @symbios/web run assets:check` stays green after every task. Task 6 changes the catalog `assets/runtime/manifest.json` only.
- **Material categories:**
  - *solid*: ground, building or bedrock;
  - *fluid*: water (exactly one fluid);
  - *air*: index 0.
- **Standable cell.** Cell (x, y, z) is the feet cell. It is standable when all of these hold:
  - it is inside the volume and y ≥ 1;
  - cell y is air or fluid;
  - cells y+1, y+2 and y+3 are air (above the volume top counts as air);
  - cell y−1 is solid;
  - none of the four body cells y…y+3 is inside a blocking occupant's box.

  A feet cell of water under air is wading; two water cells deep is not standable. Columns outside the volume are never standable.
- **Moves.**
  - Each move is one cardinal step to the neighbour column at the same layer, or one layer up or down. At most one of those three is standable.
  - A step up from feet y also needs cell y+4 of the start column to be air. A step down to y−1 also needs cell y+3 of the target column to be air. Every move is therefore reversible.
  - Cost is 2 for a level step and 3 for a step up or down.
  - Neighbour order is N (−z), E (+x), S (+z), W (−x). Ladder up and down moves come after W in plan 6.
- **Routing.**
  - Uniform-cost search with a bucket queue, popping in ascending cost and first in, first out within a cost.
  - A node is relaxed only on a strictly lower cost, so an equal cost keeps the earlier parent.
  - The goal test happens at pop; the first goal popped wins.
  - No route and no `Navigation()` call allocates in proportion to the 21-million-cell volume.
- **Footprints and occupancy.**
  - **Footprint size.** A footprint is W × D blocks (odd quarter turns swap them). Until Task 6 it is the catalog's cell footprint × 2.
  - **Construction anchor.** It is authoritative: the minimum-x, minimum-z block at the entity's base layer.
  - **Free-standing assets** (entities without construction, and static props) snap to the nearest block rectangle: anchor = floor((p − origin)/0.5 − W/2 + 0.5) on each of x and z. 1,006 of the island's 1,104 blocking props sit off the doubled grid, so snapping is required.
  - **Base layer.** It is (y − origin.y)/0.5, which must be an integer for blocking assets. The occupant's box covers layers base … base + max(1, ceil(boundsMeters.max.y / 0.5)) − 1.
  - **Blocking.** Assets with `blocksNavigation` block walking. Every entity box also prevents placement (plans 4 and 6).
- **Arrival.**
  - **Target rectangle.**
    - A target entity's rectangle is its footprint, in metres, horizontally.
    - A target position is a zero-size rectangle at its x and z.
    - The target height is the entity's base y or the position's y.
  - **Distance.** The horizontal distance from the creature's x and z to that rectangle, for the default radius and an explicit `arriveWithinMeters` alike. The default radius is 1 m for an entity and 0 for a position.
  - **Goal cells.** Standable cells whose square lies within the radius of the rectangle, and whose contact height is within 1.0 m of the target height.
- **Contact height** of a cell is origin.y + 0.5·y, the top of its supporting block. While a segment crosses from cell a to its neighbour b, y is a's contact height until x/z leaves a's column, then b's (a whole-block step).
- **Purity and determinism.**
  - `internal/world` and `internal/blocks` keep their import bans (`deps_test.go`).
  - Use `world.Rand` only and ascending entity-ID iteration.
  - Add a determinism test for every new system.
- **Contracts.**
  - Never hand-write a DTO. Edit the schemas in `contracts/v1`, run `make gen`, and commit the generated output with the schema change.
  - Follow the subset rules in `contracts/README.md`.
  - `contracts/v1/VERSION` becomes 2.0.0 in Task 5, and Task 6 stays under it.
- **Voxel study.**
  - It is at `~/Documents/deepseek-harness/default-workspace/voxel-look-reference`. This plan uses its rules only through the spec: one-block steps, and 4 blocks of headroom for a 3.3-block villager.
  - Nothing from its `source/`, `models/` or `reference/` folders enters the repository.
  - The reference game is never named in code, IDs, comments or commits.
- **Repo rules.**
  - Use pnpm (never npm, npx, yarn, bun or aube).
  - TypeScript stays erasable, and relative imports end in `.ts`.
  - No live OpenAI calls.
  - Never commit `apps/web/.captures/`.
  - Never use a bare `git stash`.
  - Each task ends with `make test` green. Tasks 2, 4 and 7 also run `make smoke`.
  - Report exact commands and real results. Postgres tests skip without `SYMBIOS_TEST_DATABASE_URL`; report them as skipped. This plan does not touch `internal/store`.

## Decisions this plan makes

The executor copies each into the ledger as a `Ruling:` line.

1. **3D anchors and cells.**
   - Construction anchors and the `cell` of `plant` and `place` become `BlockPos` (x, y, z), and placement bounds become an inclusive `BlockPos` box.
   - Why: caves and floors give a column several levels, so a 2D anchor is ambiguous.
   - Cost if wrong: one more field per shape.
2. **`spatial` is removed and `blocks` becomes required.**
   - The fine-voxel edge moves to `BlockRules.voxelMeters`. It does not go on `BlockVolumeSpec`, which `BlockWorld.volume` refs, so a field there would change the export bytes and the bundle identity.
3. **`/blocks` has no 409.**
   - The item carried from plan 1 kept 409 for "the world has no block volume". Once `blocks` is required, that cannot happen.
   - A malformed, duplicated or out-of-volume `chunks` list is a 400.
4. **Arrival is edge-measured for entity targets** for the default and an explicit radius alike, with a 1.0 m vertical tolerance. The smoke check measures the same way.
5. **Free-standing footprints snap** to the nearest block rectangle (see Global Constraints).
6. **One checkpoint format.**
   - Checkpoint versions 1–4 and "book-only" move IDs are deleted, not ported.
   - The only accepted format is version 5, which carries chunk diffs.
   - Every nonterminal `move_to` command has exactly one movement cursor.
7. **Revision stamping is plan 4's.**
   - Stamping chunk revisions and the summary revision from committed event seqs belongs to plan 4, because no block or water event exists in plan 2.
   - Plan 2 stores, hashes, checkpoints and serves revisions. Package-internal setters exist for tests and for plan 4.
8. **The Go-generated terrain v3 types stay generated** until plan 3 deletes `contracts/terrain/v3`. No Go code uses them after Task 4.
9. **Footprints double** (cells to blocks). Footprints derived from voxel bounds are plan 6's.

## Review Focus

1. **A position on a column boundary, or mid-step between levels.** Checkpoint and restore, replanning or supersession can happen at that moment. The cell resolves from x, z and y together and never jumps a level (Task 4: `TestCheckpointMidStepAcrossLevel`, `TestReplanOnColumnBoundary`).
2. **Targets the creature cannot stand beside on its own level:** a cliff top, a cave below, or a footprint ringed by unstandable cells. The result is `path_not_found`, never an arrival across levels (Task 4: `TestArrivalIgnoresOtherLevels`).
3. **Hostile `?chunks=` input** gets a 400 and never a 500 or a panic (Task 7: `TestBlocksRejectsBadChunkLists`).
4. **A chunk edited and set back to its starting content.**
   - It is in the diff only if its revision differs.
   - Restore is exact in content, wetness and revision (Task 1: `TestDiffAndRestore`; Task 2: `TestCheckpointCarriesBlockChangesMidWalk`).
5. **`/blocks` served while the world ticks.**
   - The cursor and the chunks come from one instant.
   - Lazily cached encodings never race: they are read and written under the runtime lock (Task 7: `TestBlocksIsConsistentWhileTicking` under `go test -race`).

---

### Task 1: Copy-on-write block volume

**Files:**
- Create: `internal/blocks/volume.go`, `internal/blocks/volume_test.go`
- Create: `internal/blocks/blockstest/blockstest.go`. It is a test-helper package that production code never imports.

**Interfaces:**
- Consumes: `ValidateRules`, `ValidateWorld`, `VerifyFingerprints`, `EncodeRuns`, `DecodeRuns`, `EncodeWet`, `DecodeWet`, `ChunkFingerprint`, `AirFingerprint` and `WorldFingerprint` (plan 1).
- Produces in `package blocks`:
  - `type Volume struct` (unexported fields);
  - `func NewVolume(w contracts.BlockWorld, r contracts.BlockRules) (*Volume, error)`, which runs `ValidateRules`, `ValidateWorld` and `VerifyFingerprints`, then decodes;
  - `Size() (x, y, z int)`, `ChunkCount() int`, `Inside(x, y, z int) bool`, `ChunkOf(x, y, z int) int`;
  - `At(x, y, z int) uint16`, which requires `Inside`;
  - `Category(m uint16) contracts.BlockCategory`, `Wet(x, y, z int) bool`;
  - `Set(x, y, z int, m uint16) bool`, which reports whether anything changed. It clears the wet bit when the new material is not wettable.
  - `SetWet(x, y, z int, wet bool) bool`, which returns false and changes nothing on a cell that is not wettable;
  - `ChunkRevision(i int) contracts.EventCursor`, `SetChunkRevision(i int, rev contracts.EventCursor)`, `ChunkFingerprint(i int) string`;
  - `Fingerprint() string`, the world fingerprint, cached until a write;
  - `Water() []contracts.WaterBody`, a deep copy;
  - `Spec() contracts.BlockVolumeSpec`, `Materials() []contracts.BlockMaterialSlug`;
  - `Clone() *Volume`;
  - `Chunks(indices []int) ([]contracts.BlockChunk, error)`. `nil` applies the full-download rule (omit only all-air, dry, revision-0 chunks). Otherwise it returns exactly the listed chunks, which must be strictly ascending and in range.
  - `Diff(start *Volume) []contracts.BlockChunk`, which lists the chunks whose fingerprint or revision differs from `start`, ascending;
  - `func RestoreVolume(start *Volume, chunks []contracts.BlockChunk, water []contracts.WaterBody) (*Volume, error)`.
- Produces in `package blockstest`:
  - `const Air, Bedrock, Water, Grass, Dirt, Stone, Plank uint16`: island table indices 0, 1, 2, 3, 9, 13 and 19;
  - `func Rules(x, y, z int) contracts.BlockRules`: the island material table, origin (0, 0, 0), `blockMeters` 0.5, `chunkSize` 16;
  - `func World(r contracts.BlockRules, fill func(x, y, z int) uint16, wet func(x, y, z int) bool, water []contracts.WaterBody) contracts.BlockWorld`: runs, wet, fingerprints and the world fingerprint, omitting pristine air chunks. `wet` may be nil.
  - `func Island(t testing.TB) (contracts.WorldManifest, contracts.BlockWorld)`: reads `worlds/island/manifest.json` and the gunzipped export from the repository root (found by walking up to `go.mod`).

- [ ] **Step 1: Write the failing tests** in `internal/blocks/volume_test.go`:
  - `TestIslandVolumeRoundTrip`:
    - `NewVolume` of the island export gives `Fingerprint() == "3e5df26d335c01ad"`;
    - `Chunks(nil)` deep-equals the export's `chunks`;
    - `Water()` deep-equals its `water`.
  - `TestSetIsCopyOnWrite`:
    - On `c := v.Clone()`, set one cell in a mixed chunk and one in an all-air chunk.
    - `v.At`, `v.ChunkFingerprint` and `v.Fingerprint()` are unchanged, and `c`'s two chunk fingerprints differ.
    - Setting both cells back makes `c`'s fingerprints equal `v`'s again.
  - `TestOwnedChunkWritesInPlace`: after the first `Set` in a generation, `testing.AllocsPerRun(100, …)` toggling one cell of that chunk is 0.
  - `TestCloneSharesChunks`: `testing.Benchmark` of `v.Clone()` on the island reports `AllocedBytesPerOp() <= 64<<10`.
  - `TestPartialChunks`:
    - `Chunks([]int{0, 17, 5119})` returns three chunks, ascending; an all-air one is present with `AirFingerprint()`.
    - `[]int{5, 5}`, `[]int{5, 4}` and `[]int{5120}` each return an error naming the index.
  - `TestFullDownloadOmitsOnlyPristineAir`: an all-air chunk that has a revision, and an all-air chunk next to a wet cell's chunk, both appear in `Chunks(nil)`.
  - `TestWetRules`:
    - `SetWet` on stone returns true and changes the chunk fingerprint.
    - `SetWet` on air returns false.
    - `Set` of a wet stone cell to air clears the bit.
  - `TestDiffAndRestore`:
    - On a clone, edit chunk A's material, set a wet bit in chunk B, give chunk C revision 7 with no content change, and change chunk D then set it back with revision 0.
    - `Diff(start)` is exactly A, B and C, ascending.
    - `RestoreVolume(start, diff, water)` has an equal `Fingerprint()`, equal revisions, and equal `At` and `Wet` on the edited cells.
  - `TestRestoreRejects`:
    - Errors name the chunk for: a wrong fingerprint, an index out of range, a duplicate index, a descending order, and bad runs.
    - An error names the body for a water body that breaks the region rules.
  - `BenchmarkIslandNewVolume`: report only.
- [ ] **Step 2: Run** `go test ./internal/blocks/`. Expected: FAIL (undefined `NewVolume`).
- [ ] **Step 3: Implement `Volume` and `blockstest`.**
  - A chunk keeps its loaded `data`/`wet` strings until written, and re-encodes lazily after a write.
  - A uniform chunk is stored as one value until its first write.
  - `Clone` copies only the chunk pointer slice and gives both volumes fresh generations.
  - `RestoreVolume` validates through `ValidateWorld` and `VerifyFingerprints` on the reassembled world.
- [ ] **Step 4: Run** `go test ./internal/blocks/... && go vet ./internal/blocks/...`. Expected: PASS. Record the `BenchmarkIslandNewVolume` time in the report.
- [ ] **Step 5: Commit:** `git commit -m "blocks: copy-on-write volume with cached fingerprints, diffs and restore"`.

### Task 2: Bundle and State carry the block volume

**Files:**
- Create: `internal/world/bundle.go`. `Bundle` replaces `Terrain`. The heightfield methods stay in `terrain.go` as `Bundle` methods until Task 4 deletes them.
- Modify:
  - `internal/world/state.go`: a single constructor, the volume and the hash;
  - `internal/world/step.go`: checkpoint version 5;
  - `internal/world/copies.go`: `Clone`;
  - `internal/world/lifecycle.go` and `internal/world/movement.go`: delete the book-only move IDs;
  - `internal/runtime/worlddata.go`, `internal/runtime/runtime.go`;
  - the tests in both packages that call the removed constructors.

**Interfaces:**
- Consumes: Task 1's `Volume`, `RestoreVolume` and `blockstest`.
- Produces:
  - `func NewBundle(m contracts.WorldManifest, terrain contracts.TerrainData, catalog contracts.AssetManifest, start contracts.BlockWorld, id string) (*Bundle, error)`; Task 4 drops `terrain`.
  - `(*Bundle).ID() string`.
  - `func NewState(b *Bundle, initial []contracts.Entity) (*State, error)` is the only constructor. `NewStateWithTerrain`, the terrain-free `NewState` and `RestoreCheckpointWithTerrain` are deleted.
  - `(*State).Clone() *State`, `BlocksRevision() contracts.EventCursor`, `BlocksFingerprint() string`, and `BlockChunks(indices []int) ([]contracts.BlockChunk, error)`.
  - The package-internal `(*State).setBlock(x, y, z int, m uint16) bool`, `setWet(x, y, z int, wet bool) bool`, `setChunkRevision(i int, rev contracts.EventCursor)` and `setBlocksRevision(rev contracts.EventCursor)`.
  - `func RestoreCheckpoint(b []byte, bundle *Bundle) (*State, error)`.
  - `runtime.WorldData{Manifest, Entities, Bundle}`.
  - `bundleID(rules string, manifest, terrain, startWorld, catalog []byte) string`, with the same 8-byte big-endian length framing.
- **The starting world** is read from `<assetDir>/world/<name>.blocks.json.gz`, where `<name>` is the world ID without `wld_`. It is gunzipped, with the uncompressed size capped at 32 MB. Identity hashes the uncompressed bytes.
  - `NewBundle` refuses a start world unless:
    - its `worldId` equals the manifest's;
    - `eventCursor` is 0, `epoch` is absent and every chunk revision is 0;
    - it passes `NewVolume` against `manifest.blocks`.
- **Hash.** It replaces `terrainBundle` with `bundle`, and adds `blocks: { fingerprint, revision, revisions }`. `revisions` lists the `[chunk index, revision]` pairs with a nonzero revision, ascending.
- **Checkpoint version 5:**
  - version, bundle, world ID, seed, tick, clock, RNG, next entity, entities, commands and moves;
  - `blocks: { revision, chunks: Diff(start), water }`.

  Restore requires version 5, the same bundle ID, and the bundle manifest's world, clock and seed. It rebuilds with `RestoreVolume`.

- [ ] **Step 1: Write the failing tests.**
  - `internal/world`:
    - `TestCheckpointCarriesBlockChangesMidWalk`:
      - Set up the island bundle (built once per test binary) and the seed creature walking to the oak, at tick 10.
      - Change a cell in a chunk far from the walk, set a wet bit on a wettable cell, set `setChunkRevision(i, 3)` and `setBlocksRevision(3)`.
      - Checkpoint, restore, and step both states 50 ticks: `Hash()` is equal after every tick.
      - The restored `BlocksFingerprint()` is equal, and the checkpoint is under 128 KB.
    - `TestHashCoversBlocks`:
      - `setBlock` changes `Hash()`.
      - Setting the cell back while a revision differs still differs.
      - `setWet` changes `Hash()`.
    - `TestCloneIsIndependentAndCheap`:
      - Stepping the clone and setting a block on it leaves the original's `Hash()` unchanged.
      - `testing.Benchmark` of `Clone()` on the island state reports `AllocedBytesPerOp() < 256<<10`.
    - `TestRestoreRejects`: a different bundle, version 4, a running `move_to` without its cursor, and a diff chunk with a wrong fingerprint.
    - The existing determinism and lifecycle tests switch to the island bundle.
    - Delete `TestHistoricalCheckpointsAllowCommandsWithoutMovementCursors`, `TestLegacyBookMovesSurviveNewMovementEpisodes` and `TestMixedMovementCheckpointRejectsInvalidBookOnlyIDs`.
  - `internal/runtime`:
    - `installedIsland` also copies the export.
    - `TestInstalledBundleIDUsesExactFileBytes`:
      - Changing one byte of the uncompressed JSON changes the ID.
      - Recompressing the same JSON at another gzip level does not.
    - `TestInstalledWorldRejectsInvalidInputs` adds:
      - a missing export;
      - a nonzero `eventCursor`;
      - an `epoch`;
      - a chunk revision of 1;
      - another `worldId`;
      - a corrupted chunk fingerprint;
      - an uncompressed size over 32 MB.
- [ ] **Step 2: Run** `go test ./internal/world/ ./internal/runtime/`. Expected: FAIL (undefined `NewBundle`, `Clone`).
- [ ] **Step 3: Implement** the bundle, state, hash, checkpoint, `Clone` and loader.
  - `runtime.change()` keeps the in-place path for `*MemoryEventLog` and stages on `r.state.Clone()` for any other log. `TestActionAndTickRetryAfterAppendFailure` covers the fallible path.
- [ ] **Step 4: Run** `make test` and `make smoke`. Expected: PASS. The old 1 m walk still runs.
- [ ] **Step 5: Commit:** `git commit -m "world: the bundle carries the starting block world; state hashes, clones and checkpoints blocks by chunk diff"`.

### Task 3: Block navigation index and routing

**Files:**
- Create: `internal/world/blocknav.go`, `internal/world/blocknav_test.go`
- Modify:
  - `internal/world/bundle.go`: static prop occupancy, asset footprints in blocks, and the start index;
  - `internal/world/state.go`: the index travels with the state, and `setBlock` refreshes it per chunk;
  - `Insert` also validates the block footprint.

**Interfaces:**
- Consumes: Task 2's `Bundle`, `State.setBlock` and `blockstest`.
- Produces (renamed in Task 4):
  - `type Cell struct{ X, Y, Z int }`, where Y is the feet layer;
  - `type BlockNavigation struct` and `func (s *State) BlockNavigation() (*BlockNavigation, error)`;
  - `Standable(c Cell) bool`, `Step(a, b Cell) bool`;
  - `CellAt(p contracts.Vec3) (Cell, bool)`: the column of p.x and p.z, with layer `round((p.Y − origin.y)/0.5)`; false outside the volume;
  - `ContactHeight(c Cell) float64`, `Centre(c Cell) contracts.Vec3`;
  - `Route(from, to Cell) []Cell` and the package-internal `routeToAny(from Cell, goal func(Cell) bool) []Cell`.
- **Index.**
  - Per chunk, it is a 4,096-bit standability set that includes static prop occupancy but not entities.
  - `NewBundle` builds it for the start volume, and `State` shares it copy-on-write.
  - `setBlock` recomputes only the chunks that hold layers y−3 … y+1 of the changed column (at most two).
- **Entity occupancy** is computed per `BlockNavigation()` call from entity boxes, in ascending ID order.
- **Temporary conversions** (deleted in Task 6), each in one function:
  - `footprintBlocks(def contracts.AssetDefinition) contracts.GridFootprint` is ×2;
  - `anchorBlocks(c *contracts.Construction, baseLayer int) (x, z int)` is 2·anchor.

- [ ] **Step 1: Write the failing tests** in `internal/world/blocknav_test.go`. All but the island tests use 16- or 32-block `blockstest` worlds.
  - `TestStandableRules`, with feet at layer 3 over a stone floor at 2:
    - standable over open sky;
    - not standable with stone at layer 6;
    - standable with stone at layer 7;
    - standable with water at 3 and air at 4;
    - not standable with water at 3 and 4;
    - not standable with air or water at 2;
    - standable over bedrock at layer 0 with feet at 1;
    - not standable at the volume's edge column plus one.
  - `TestStepRules`:
    - an up-step with stone at the start column's layer 7 is refused;
    - a down-step with stone at the target column's layer 6 is refused;
    - a two-layer rise is never a step.
  - `TestRouteTieBreak`: on an open floor, `Route((1,3,1) → (3,3,3))` is exactly (1,1) → (2,1) → (3,1) → (3,2) → (3,3), in x and z, all at layer 3.
  - `TestRouteAvoidsLevelChangesOnEqualLength`: with a one-block bump at (2,1), the route from (1,1) to (2,2) goes through (1,2) at a cost of 4, not over the bump at a cost of 6.
  - `TestOccupancyBlocksTheBody`:
    - A blocking box at layers 5–6 over feet 3 blocks the cell; one at layer 7 does not.
    - A non-blocking entity never blocks.
    - Moving or removing the entity changes the next `BlockNavigation()`.
  - `TestFreeStandingFootprintSnaps`: a 1×1-cell blocking prop at pivot x = 4.3125 (origin 0) occupies blocks x 8–9.
  - `TestIndexUpdatesPerChunk`:
    - After `setBlock` at a chunk's bottom layer, the index equals a full rebuild.
    - A package-internal counter shows at most two chunks recomputed.
  - `TestIslandSpawnReachesOakAndPorch`:
    - The seed creature's cell (257, 18, 261) is standable.
    - A route exists to a standable cell in columns x 236–237, z 270–271.
    - `routeToAny` reaches a cell within 1 m of the oak footprint's edge.
    - Spawn's component holds at least 120,000 cells.
    - Every edge on the island is symmetric.
  - Benchmarks, recorded in the report:
    - `BenchmarkIslandIndexBuild` ≤ 1 s;
    - `BenchmarkRouteSpawnToOak` ≤ 5 ms/op;
    - `BenchmarkRouteExhaustsSpawnComponent` (an unreachable goal) ≤ 60 ms/op;
    - `BenchmarkNavigationSnapshot` ≤ 1 ms/op and ≤ 256 KB/op.
- [ ] **Step 2: Run** `go test ./internal/world/ -run 'Standable|Step|Route|Occupancy|Snaps|Index|Island'`. Expected: FAIL.
- [ ] **Step 3: Implement** the index, occupancy and routing per Global Constraints. Choose the node and parent storage, sized by standable cells and not by the volume.
- [ ] **Step 4: Run** `go test ./internal/world/ -bench 'Island|Route|Navigation' -run XXX -benchmem`, then `make test`. Expected: the benchmarks meet their bounds and PASS. A miss is a stop for a ruling in the ledger.
- [ ] **Step 5: Commit:** `git commit -m "world: block standability index, occupancy boxes and deterministic uniform-cost routing"`.

### Task 4: Movement on blocks; the heightfield navigation goes

**Files:**
- Modify:
  - `internal/world/movement.go` and `internal/world/walk_path.go`: positions resolve to cells, and arrival uses rectangles;
  - rename `BlockNavigation` to `Navigation` and `State.BlockNavigation` to `State.Navigation`;
  - `internal/world/bundle.go`, which drops `terrain`.
- Delete:
  - `internal/world/terrain.go`, `internal/world/navigation.go` (heightfield) and `internal/world/terrain_test.go`;
  - the heightfield cases in `internal/world/navigation_test.go`. Keep `TestDynamicFootprintsFollowEntityChanges`, ported.
- Rewrite:
  - `internal/world/movement_test.go` and `internal/world/walk_path_test.go` on `blockstest` worlds, keeping each existing test's name and intent;
  - `internal/runtime/terrain_checkpoint_test.go`, renamed to `blocks_checkpoint_test.go`;
  - `internal/runtime/worlddata_test.go`.
- Modify:
  - `internal/runtime/worlddata.go`: no `terrain/island.json`; `bundleID(rules, manifest, startWorld, catalog)`; `NavigationRulesVersion = "symbios-navigation-v2"`;
  - `apps/web/scripts/smoke-check.ts`.
- Docs: in `docs/adr/0012-block-world.md`:
  - "Grid" states the navigation rules of this plan's Global Constraints in five lines;
  - "One island input" states the identity order: rules, manifest, start world JSON, catalog.

**Interfaces:**
- Consumes: Task 3's navigation, renamed.
- **Movement:**
  - The creature's cell is `CellAt(position)` and must be standable.
  - Waypoints are the route's cell centres at contact height, plus the arrival endpoint.
  - The endpoint is the point of the goal cell's square nearest the target rectangle, keeping today's half-open boundary rule.
  - Arrival is a rectangle distance ≤ the radius, at a goal cell.
  - A target column outside the volume is `out_of_bounds`.
  - Replanning, supersession, timeouts and every lifecycle transition keep their current behaviour.

- [ ] **Step 1: Write the failing tests:**
  - every ported `movement_test.go` and `walk_path_test.go` test, under its existing name;
  - `TestStepUpChangesContactHeightAtTheColumnEdge`: y changes by exactly 0.5, and only when x/z crosses into the higher column;
  - `TestArrivalMeasuredFromFootprintEdge`: an entity with a 4 × 4-block footprint. The default radius stops the walker at a rectangle distance ≤ 1 with a centre distance > 1. An explicit radius of 0.25 stops it at ≤ 0.25.
  - `TestPositionTargetPicksLevel`: a column with a cave floor at layer 3 (contact 1.5 m, origin 0) and a top at layer 9 (contact 4.5 m). Position y 4.5 resolves to layer 9 and y 1.5 to layer 3. y 3.0 is more than 1.0 m from both, so it gives `path_not_found`.
  - `TestArrivalIgnoresOtherLevels`: a target on a cliff top three layers above, whose only nearby cells are at the bottom, gives `path_not_found`.
  - `TestReplanOnColumnBoundary`, and `TestCheckpointMidStepAcrossLevel`: a checkpoint while x sits exactly on the boundary between layers 3 and 4 restores and continues with equal hashes.
  - `internal/runtime/blocks_checkpoint_test.go`, `TestIslandOakWalkOnBlocks`:
    - load the installed island and submit `scripts/examples/walk-to-oak.json`;
    - tick until completed, within 600 ticks;
    - the rectangle distance to the oak is ≤ 1.5;
    - two runs give equal hashes every tick;
    - a checkpoint at tick 20 continues identically.
- [ ] **Step 2: Run** `go test ./internal/world/ ./internal/runtime/`. Expected: FAIL.
- [ ] **Step 3: Implement**, then delete the heightfield code and tests.
  - `smoke-check.ts` checks the walker's distance to the oak's snapped footprint rectangle (catalog footprint × 2 blocks, per Global Constraints) ≤ 1.5.
- [ ] **Step 4: Run** `grep -rnE 'TerrainData|terrain/island.json|GroundHeight|WalkHeight' internal cmd tools`. Expected: no output. Then run `make test` and `make smoke`. Expected: PASS, with the smoke line "walker reaches the oak".
- [ ] **Step 5: Commit:** `git commit -m "world: creatures walk on blocks; the heightfield navigation and its loader are deleted"`.

### Task 5: Block summary in snapshots and heartbeats (2.0.0)

**Files:**
- Modify:
  - `contracts/v1/block-world.schema.json`: add `$defs/BlockSummary`;
  - `contracts/v1/world-snapshot.schema.json` and `contracts/v1/stream-message.schema.json`: add a required `blocks`;
  - `contracts/v1/VERSION` to `2.0.0`;
  - the generated output (`make gen`).
- Modify fixtures:
  - every `protocolVersion` to `2.0.0`;
  - `blocks` in `WorldSnapshot/*` and in the stream fixtures' snapshot and heartbeat lines;
  - create `invalid/WorldSnapshot/missing-blocks.json` and `invalid/StreamMessage/heartbeat-missing-blocks.json`.
- Modify:
  - `tests/contracts/fixtures_test.go`: add `"BlockWorld"` to `requiredContracts`;
  - `internal/runtime/runtime.go`: `Snapshot()`;
  - `apps/web/src/scene/fixtures/day-stream.ts` and every viewer test that builds a snapshot or heartbeat by hand;
  - `contracts/README.md`: the version line.

**Interfaces:**
- Produces `BlockSummary { revision: EventCursor, fingerprint: string ^[0-9a-f]{16}$ }`, both required.
  - `revision` is the seq of the last `blocks_changed` or `water_changed` event, and 0 before any.
  - `fingerprint` is the world fingerprint (ADR 0012).
  - The island at rest is `{ "revision": 0, "fingerprint": "3e5df26d335c01ad" }`.
- Produces `(*State).BlockSummary() contracts.BlockSummary`.

- [ ] **Step 1: Write the failing tests:**
  - Go `TestSnapshotCarriesBlockSummary`: the installed island's `Snapshot().Blocks` equals `{0, "3e5df26d335c01ad"}` at tick 0 and after 5 ticks.
  - The new invalid fixtures are rejected by Go and TypeScript, through the existing fixture tests.
- [ ] **Step 2: Run** `make gen && go test ./tests/contracts/ ./internal/runtime/`. Expected: FAIL.
- [ ] **Step 3: Implement** the schemas, fixtures, Go snapshot and TypeScript builders. The viewer only carries the field; plan 3 uses it.
- [ ] **Step 4: Run** `make test`. Expected: PASS. The stream fixtures still reproduce `expectations.json`.
- [ ] **Step 5: Commit:** `git commit -m "contracts: block summary in snapshots and heartbeats; 2.0.0"`.

### Task 6: The block grid in the contracts

**Files:**
- Contracts:
  - `common.schema.json`:
    - move `BlockPos` here from `block-world.schema.json`, which refs it;
    - delete `GridCoord`;
    - `GridFootprint` counts blocks.
  - `world-manifest.schema.json`:
    - delete `SpatialRules` and `spatial`;
    - `blocks` becomes required;
    - add `BlockRules.voxelMeters`, a required number from 0.01 to 1, described as "Edge of one fine voxel of props, creatures and fixtures; `blockMeters` is an integer multiple";
    - `PlacementBounds` becomes `{ min: BlockPos, max: BlockPos }`, inclusive, with no `maxHeightMeters`.
  - `action-command.schema.json`: `PlantParams.cell` and `PlaceParams.cell` become `BlockPos`, "the block cell at the item's base layer".
  - `entity.schema.json`: `Construction.anchor` becomes a `BlockPos`, the minimum x/z footprint block at the base layer after rotation.
  - `decision-draft.schema.json`: `DraftCell` gains a required integer `y`.
  - `asset-manifest.schema.json`: footprints count blocks, and `voxelSizeMeters` must equal `WorldManifest.blocks.voxelMeters`.
  - `action-definition.schema.json`: the `cell` target text.
  - Run `make gen`.
- Data:
  - `worlds/island/manifest.json`:
    - `voxelMeters` 0.0625;
    - `placement` from `{16,1,16}` to `{495,63,495}`;
    - `assetManifestVersion` "2.0.0".
  - `worlds/island/entities.json`: the cabin's anchor is `{232,18,272}` and its footprint `{8,10}`, rotation 2.
  - Every `footprint` under `assets/source/**` doubles (58 files).
  - `apps/web/src/scene/pipeline/build-assets.ts`: `manifestVersion` becomes "2.0.0", and the voxel size is read from `blocks.voxelMeters`.
  - Regenerate `assets/runtime/manifest.json`.
  - Fixtures carrying these shapes:
    - `WorldManifest/island`, `Entity/cabin-rotated`, `ActionCommand/place-rotated`, `DecisionDraft/*`, `AssetManifest/*`, `WorldSnapshot/*`, the stream fixtures;
    - any invalid fixture that names `spatial`.
- Go:
  - delete Task 3's `footprintBlocks` and `anchorBlocks`;
  - `NewBundle` refuses a placement box outside the volume or with min > max on any axis;
  - `ValidateRules` refuses a `blockMeters / voxelMeters` that is not an integer ≥ 1;
  - an entity's construction layer must equal its transform's base layer;
  - `tests/contracts/invariants_test.go` gets the voxel ratio and placement checks.
- TypeScript:
  - `packages/contracts/test/island-grid.test.ts` is rewritten for blocks;
  - in the viewer:
    - `apps/web/src/scene/render/entities.ts` places constructions from block anchors × 0.5;
    - `apps/web/src/scene/render/island-scene.ts` hides scatter on block footprints;
    - `apps/web/src/scene/terrain/terrain-data.ts` deletes its checks against the removed manifest fields and its prop footprint check, which Go owns now;
    - `terrain.test.ts` and `day-stream.test.ts` follow.
  - `apps/mind/src/openai/draft.ts` maps `{x, y, z}`. `prompt.ts` says "cell: a block position {x, y, z} in 0.5 m blocks; y is the layer the item stands in."
  - `smoke-check.ts` computes rectangles from block footprints × 0.5.
- Docs:
  - ADR 0012 "Grid": the final rule (block grid, `BlockPos` anchors and cells, the placement box, footprints in blocks, the snap rule);
  - ADR 0003's pointer;
  - `contracts/README.md`.

**Interfaces:**
- Consumes: Tasks 2–5.
- Produces: the 2.0.0 shapes above. The generated Go types `contracts.BlockPos` and `contracts.PlacementBounds{Min, Max BlockPos}` replace their old forms.

- [ ] **Step 1: Write the failing tests:**
  - Go `TestPlacementBoxMustFitVolume`: max x 512, and min > max;
  - Go `TestConstructionLayerMatchesTransform`: cabin y 1.5 is refused;
  - Go `TestVoxelRatio`: `voxelMeters` 0.3 is refused;
  - TypeScript `island-grid.test.ts`: the cabin's transform centre equals the anchor plus half the rotated footprint, in blocks: x −10, z 10.5, layer 18 = y 1.0. Every placement corner lies inside the volume.
  - A mind draft test: `cell {x,y,z}` maps to `PlaceParams.cell`.
- [ ] **Step 2: Run** `make gen && go test ./... && pnpm -r run test`. Expected: FAIL.
- [ ] **Step 3: Implement** everything listed under Files.
- [ ] **Step 4: Run:**
  - `pnpm --filter @symbios/web run assets:check`. Expected: PASS, and `git diff --stat assets/runtime` shows only `manifest.json` (no GLB changes).
  - `grep -rnE 'GridCoord|SpatialRules|cellSizeMeters|heightStepMeters' contracts/v1 internal cmd tools apps/mind/src packages/contracts/src packages/contracts/test --include='*.json' --include='*.go' --include='*.ts' | grep -v generated`. Expected: no output. The viewer's `TerrainData` code is plan 3's.
  - `make test` and `make smoke`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "contracts: the block grid (BlockPos anchors and cells, placement box, footprints in blocks); spatial rules removed"`.

### Task 7: `GET /v1/worlds/{worldId}/blocks`

**Files:**
- Modify:
  - `internal/runtime/runtime.go`: `BlockWorld`;
  - `internal/api/api.go` and `internal/api/api_test.go`;
  - `contracts/v1/openapi/observer.openapi.json`:
    - remove `x-symbios-planned`;
    - replace 409 with 400, "Malformed or duplicated chunk list, or an index outside the volume";
  - `apps/web/scripts/smoke-check.ts`;
  - `docs/architecture.md`: the API list;
  - `AGENTS.md`: a commands-table row, "Download the block world | `curl --compressed http://127.0.0.1:8080/v1/worlds/wld_island/blocks`";
  - `docs/superpowers/plans/2026-12-08-block-world-roadmap.md`: a "Carried from plan 2" section.

**Interfaces:**
- Consumes: `State.BlockChunks`, `State.BlockSummary`, the Bundle's props and scatter seed, and `EventLog.Cursor`.
- Produces `func (r *Runtime) BlockWorld(chunks []int) (contracts.BlockWorld, error)`.
  - It is built under `r.mu`: format 1, world ID, epoch, the event cursor, volume, materials, chunks, water, props, scatter seed and fingerprint.
  - `nil` means a full download.
- **The handler.**
  - **Validation.** `chunks`, when present (even empty), must match `^[0-9]+(,[0-9]+){0,511}$`. Each value must parse to at most 5119 and be unique.
  - **Order.** The response lists the chunks ascending, whatever the request order.
  - **Errors.** Anything else gets a 400 with code `bad_request` and a message starting `chunks: `.
  - **Encoding.** The body is `contracts.Encode`, then gzip, with `Content-Type: application/json` and `Content-Encoding: gzip`. Errors use `s.fail` and are not compressed.

- [ ] **Step 1: Write the failing tests** in `internal/api/api_test.go`:
  - `TestBlocksAtStartEqualsExport`: gunzip and decode the body. `chunks`, `water`, `props`, `scatterSeed`, `fingerprint`, `volume` and `materials` equal the export's. `epoch` equals the runtime's, and `eventCursor` equals the snapshot's.
  - `TestBlocksPartialListsExactlyRequested`: `?chunks=5119,0,17` returns chunks 0, 17 and 5119 ascending, with the whole world's fingerprint.
  - `TestBlocksRejectsBadChunkLists`: each case is a 400 `bad_request`, never a 500 or a panic:
    - `?chunks=`, `a`, `1,,2`, `-1`, `+1`, `1 ,2`, `5120`, `1,1`;
    - 513 entries;
    - `99999999999999999999`.
  - `TestBlocksUnknownWorld`: 404.
  - `TestBlocksIsConsistentWhileTicking`:
    - The runtime ticks in a goroutine while 20 requests run.
    - Every body decodes and passes `blocks.VerifyFingerprints`.
    - Every `eventCursor` is ≤ the next snapshot's.
    - Run it under `go test -race ./internal/api/`.
  - The existing `TestOpenAPIRoutesAreServed` covers `/blocks` once the marker is gone.
  - `BenchmarkBlocksFullDownload`: report the time and the gzip size.
- [ ] **Step 2: Run** `go test ./internal/api/`. Expected: FAIL.
- [ ] **Step 3: Implement.** `smoke-check.ts`:
  - fetches `/blocks` and `parse("BlockWorld", …)`;
  - runs `verifyFingerprints`;
  - checks that `fingerprint` equals the snapshot's `blocks.fingerprint`;
  - checks that `?chunks=0,1` returns exactly two chunks.
- [ ] **Step 4: Run** `go test -race ./internal/api/`, `make test` and `make smoke`. Expected: PASS, with the smoke lines for `/blocks`.
- [ ] **Step 5: Write "Carried from plan 2" in the roadmap.**
  - Plan 3:
    - the viewer downloads `/blocks` and checks the summary;
    - delete the Go-generated terrain v3 types with `contracts/terrain/v3`;
    - the remaining `TerrainData` viewer code goes.
  - Plan 4:
    - stamp chunk revisions and `blocksRevision` from committed event seqs, following `CommandBook.RecordEvent`;
    - `Observation` must give the mind block coordinates (or the volume origin) so it can address `cell`s and dig targets, and the prompt must teach the conversion;
    - dig and build use `State.setBlock` and the per-chunk index refresh.
  - Plan 5: water writes go through `Volume`, which gains a water-body setter.
  - Plan 6:
    - footprints from voxel bounds;
    - ladder up/down after W;
    - the cabin entity's removal.
  - Any: cache the `/blocks` body if `BenchmarkBlocksFullDownload` is over 250 ms.
- [ ] **Step 6: Commit:** `git commit -m "api: GET /blocks serves the live block world (full or by chunk), gzip; smoke checks it"`.
