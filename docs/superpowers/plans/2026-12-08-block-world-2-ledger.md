# SDD ledger — plan: docs/superpowers/plans/2026-12-08-block-world-2-go-world.md

Ruling: 3D anchors and cells. - Construction anchors and the `cell` of `plant` and `place` become `BlockPos` (x, y, z), and placement bounds become an inclusive `BlockPos` box. - Why: caves and floors give a column several levels, so a 2D anchor is ambiguous. - Cost if wrong: one more field per shape.

Ruling: `spatial` is removed and `blocks` becomes required. - The fine-voxel edge moves to `BlockRules.voxelMeters`. It does not go on `BlockVolumeSpec`, which `BlockWorld.volume` refs, so a field there would change the export bytes and the bundle identity.

Ruling: `/blocks` has no 409. - The item carried from plan 1 kept 409 for "the world has no block volume". Once `blocks` is required, that cannot happen. - A malformed, duplicated or out-of-volume `chunks` list is a 400.

Ruling: Arrival is edge-measured for entity targets for the default and an explicit radius alike, with a 1.0 m vertical tolerance. The smoke check measures the same way.

Ruling: Free-standing footprints snap to the nearest block rectangle (see Global Constraints).

Ruling: One checkpoint format. - Checkpoint versions 1–4 and "book-only" move IDs are deleted, not ported. - The only accepted format is version 5, which carries chunk diffs. - Every nonterminal `move_to` command has exactly one movement cursor.

Ruling: Revision stamping is plan 4's. - Stamping chunk revisions and the summary revision from committed event seqs belongs to plan 4, because no block or water event exists in plan 2. - Plan 2 stores, hashes, checkpoints and serves revisions. Package-internal setters exist for tests and for plan 4.

Ruling: The Go-generated terrain v3 types stay generated until plan 3 deletes `contracts/terrain/v3`. No Go code uses them after Task 4.

Ruling: Footprints double (cells to blocks). Footprints derived from voxel bounds are plan 6's.

Baseline: `pnpm install --frozen-lockfile` and `make test` passed with the pinned tools. Postgres tests skipped (SYMBIOS_TEST_DATABASE_URL unset).

Pre-flight: Task 1 volume → 2 bundle and checkpoint → 3 navigation → 4 movement. Tasks 5–6 evolve the exact-version contracts before Task 7 serves the assembled snapshot. The handoff explicitly adds smoke at Task 6 and stops before a push.

Task 1: Ruling: Use dirt to test wetting and reject wet stone — island material 13 is explicitly non-wettable — changing that flag would alter the installed rules. A pristine air neighbour stays omitted unless revised, per ADR 0012.

Task 1 review closed. Restore now validates incoming chunk and body contracts, the duplicate fingerprint pass was removed, and a dirty-parent clone regression checks cells, wetness and revisions. `go test ./internal/blocks/ -run XXX -bench BenchmarkIslandNewVolume -benchmem` measured 69.12 ms/op, 84,343,358 B/op and 38,394 allocs/op (Apple M2 Pro).

Task 1: complete (commits e9e3e26..4b57a04, tests: go test ./internal/blocks/... && go vet ./internal/blocks/...; make test; pnpm --filter @symbios/web run assets:check → passed, 59 runtime files match)

Task 2 review closed. The 32 MiB rejection test pads a valid export. Restore rejects requested moves without cursors and checks the restored summary revision. Runtime construction rejects a manifest from a different bundle. `go test ./internal/world/ ./internal/runtime/` passed.

Task 2: complete (commits ad06217..82f7f7c, tests: make test; make smoke; pnpm --filter @symbios/web run assets:check → passed; 59 runtime files match)

Task 3 review corrected CellAt rounding points below the volume into layer zero. The island component has 120,339 reachable feet cells. `go test ./internal/world/ -bench 'Island|Route|Navigation' -run XXX -benchmem` on Apple M2 Pro measured index build 37.398 ms/op, spawn to oak 0.101 ms/op, exhaustive search 6.023 ms/op, and navigation snapshot 0.026 ms/op at 89,152 B/op. All bounds passed.

Task 3: complete (commits 50f34d9..4770253, tests: go test ./internal/world/ -run 'Standable|Step|Route|Occupancy|Snaps|Index|Island'; make test; pnpm --filter @symbios/web run assets:check → passed)

Task 3 follow-up b56f2bf checks both affected index pages and compares the actual routing neighbours to legal reversible steps. Task 4 review closed. Constructed targets resolve through their anchor even when the rendered pivot is stale. Tests traverse the installed bank and plank deck (6.5 m contact) and walk to the last representable point at a negative-origin grid boundary. `grep -rnE 'TerrainData|terrain/island.json|GroundHeight|WalkHeight' internal cmd tools` returned no matches. Smoke measured the oak rectangle distance at 1.500 m.

Task 4: complete (commits b56f2bf..3daa5f9, tests: go test ./internal/world/ ./internal/runtime/; make test; make smoke; pnpm --filter @symbios/web run assets:check → passed)

Task 5: Ruling: Remove the hard-coded major 1 restriction from the generator and ProtocolVersion syntax — ADR 0012 keeps every major under contracts/v1, and peers already enforce exact version equality — callers using the syntax validator alone can now parse other major versions.

Task 5 review found two missing typed summaries, in the seek snapshot and synthetic heartbeat. Fixed both. Independent review then passed recursive typecheck, 269 contracts tests and seven day-stream tests. `make test` and `pnpm --filter @symbios/web run assets:check` passed.

Task 5: complete (commits a5a7620..1ec44a8, tests: make test, assets:check passed)

Task 6: Ruling: The checkout contains 56 .asset.ts footprint declarations, all doubled, versus 58 listed in the plan. The 1 m terrain authoring source derived its former grid from the deleted spatial field; derive its exact extent from the block volume and retain the authored sea-level datum. The exported terrain and installed block fingerprint must remain identical.

Task 6: Ruling: The old place-rotated contract fixture used a negative Z outside the new BlockPos domain. Use the known island cabin base cell (232,18,272) as a schema example; the fixture tests serialization, not placement availability.

Task 6 RED: `make gen && go test ./... && pnpm -r run test` stopped at Go compile errors for the absent VoxelMeters and placement Y. The initial full checks also exposed the old negative catalog-version test literal and the terrain author's reference to the removed spatial field; both were updated.

Task 6 review identified wrong scale metadata for custom voxel edges, old terrain-cell scatter masking, and two stale grid descriptions. Regression tests failed on a doubled voxel size (0.9375 versus 1.875 m) and an odd block anchor. Passed the manifest voxel size through asset compilation, including animation translations; refuse partial catalog builds with mixed voxel sizes. Mark each scatter point by its actual block column, and update the architecture and asset docs.

Task 6 verification: `make test` passed, including 269 contract, 23 mind and 152 web tests. `make smoke` passed (oak distance 1.500 m). `pnpm --filter @symbios/web run assets:check` matched all 59 runtime files. The catalog was regenerated with `pnpm --filter @symbios/web run assets -- --only <all 56 source asset IDs>`; `git diff --stat assets/runtime` lists only manifest.json. The Task 6 stale-grid grep returned zero lines (exit 1).

Task 6: complete (commits dbc0669..edc99ef, tests: make test, make smoke, assets:check passed; stale-grid grep empty)

Task 6 independent re-review closed both findings, verified all 11 creature translation channels and passed 10 focused viewer tests.

Task 7 RED: `go test ./internal/api/` returned 404 on both full and partial requests and on all expected 400 cases. Added live projection under the runtime mutex, validated gzip downloads, strict chunk-list handling and the roadmap handoff.

Task 7 review found the original concurrent test left the event cursor at its startup value. The test now commits pause and resume events while the runtime ticks, bounds each download cursor by its surrounding snapshots and requires an observed increase. `go test ./internal/api/ -run XXX -bench BenchmarkBlocksFullDownload -benchmem` measured 24.226 ms/op, 122,258 gzip B/op, 23,134,170 B/op and 310,799 allocs/op on Apple M2 Pro. The 250 ms caching threshold was not reached.

`go test -race ./internal/api/` passed in 45.102 s with the advancing-cursor regression. `make test`, `make smoke`, and `pnpm --filter @symbios/web run assets:check` passed. Live smoke reported `/blocks matches the snapshot fingerprint (3e5df26d335c01ad)` and `/blocks?chunks=0,1 returns exactly chunks 0 and 1`. `go test -v -count=1 ./internal/store/` reported nine skips because the database URL was unset.

Task 7: complete (commits 126cc99..81b8804, tests: go test -race ./internal/api/, make test, make smoke, assets:check passed)

Whole-branch integration check found the old horizontal bounds check for a free-standing pivot was lost for nonblocking assets. `go test ./internal/world -run TestFreeStandingPivotsMustBeInsideTheWorld` failed for outside entity and static-prop pivots, then passed after the common box builder checked free-standing pivots. Construction anchors remain authoritative.

Whole-branch reviewer found format 5 accepted missing, null or stale block summary revisions. `go test ./internal/world/ -run TestRestoreRequiresConsistentBlockRevision` reproduced all three errors. Restore now checks presence and the maximum edited chunk revision, preserving zero as a valid explicit value. The new regression and mid-walk checkpoint continuity tests passed.

The reviewer also identified missing required fields within individual diff records. A dry-world regression demonstrated that dropping `i` from chunk 1 silently restored it into chunk 0, and dropping `revision` reset its sequence. Checkpoint decoding now validates the original JSON for each chunk and water body against its generated contract. `go test ./internal/world/ -run 'RestoreValidatesWireShapeOfChangedChunks|RestoreRequiresConsistentBlockRevision|CheckpointCarriesBlockChangesMidWalk'` passed after the fix.

## Final verification

The independent whole-branch review closed at `bab55fa`. Free-standing pivot validation was restored in `432a159`. Checkpoint summary revision checks landed in `699cfed`, and original chunk and water record validation in `bab55fa`. The reviewer reran `go test -count=1 ./internal/world/ -run 'Restore|Checkpoint'` (passed in 0.952 s) and `git diff --check e9e3e26..bab55fa` (clean). No findings remain open or deferred.

- `make ci` passed, including `make test` and `make smoke`. The TypeScript suites passed 269 contract, 23 mind and 152 web tests. Live smoke verified full and partial downloads and completed the oak walk at 1.500 m from the footprint edge.
- `go test -race ./internal/api/` passed in 45.554 s on the final implementation.
- `pnpm --filter @symbios/web run assets:check` matched all 59 runtime files. `git diff e9e3e26..bab55fa --name-only -- assets/runtime` listed only `assets/runtime/manifest.json`.
- `go test -v -count=1 ./internal/store/` reported nine skipped Postgres cases. The exact diagnostic was:

  ~~~text
  SYMBIOS_TEST_DATABASE_URL not set; Postgres tests skipped (run `make db-test`)
  ~~~

The dedicated worktree and commits remain on the local `block-world/base` branch at the handoff's stop point.
