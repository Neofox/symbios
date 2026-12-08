# Block world plan 1: foundation (rules, contracts, codec, island export)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix the block world's shared definitions once, so that every later plan reads them and none redefines them:
- the repo rules and the ADR;
- the world manifest's block rules;
- the `BlockWorld` download contract;
- a byte-exact codec and fingerprints in Go and TypeScript;
- the island's starting world, exported as blocks.

**Architecture:**
- Contracts change in place in `contracts/v1` (version 1.1.0) and are generated as always.
- A pure Go package, `internal/blocks`, and a TypeScript module, `packages/contracts/src/blocks.ts`, implement the same codec and fingerprints. Shared test vectors pin them to each other.
- The asset pipeline converts `island.terrain.ts` to blocks and writes a deterministic gzip export. Go then loads that export and must reproduce every fingerprint.

**Tech Stack:** Go 1.x stdlib (`crypto/sha256`, `encoding/base64`, `encoding/binary`, `compress/gzip`), the generated contract bindings, TypeScript (erasable), vitest, Ajv through `@symbios/contracts`, `node:zlib`.

**Spec:** `docs/superpowers/specs/2026-12-08-block-world-design.md`: the amendment, then §1, §3, §6 (bodies and the at-rest rule), §9 and §11, and "Island conversion" under §10. The roadmap is `docs/superpowers/plans/2026-12-08-block-world-roadmap.md`.

## Global Constraints

- **Read first:** `AGENTS.md`, `docs/architecture.md`, `docs/adr/`, `contracts/README.md` and this plan's spec. Task 1 updates the first four for this work.
- **Contracts.** Never hand-write a DTO: every cross-process shape is a schema in `contracts/v1` plus `make gen`.
  - Schemas follow the subset rules in `contracts/README.md`: closed objects, bounded numbers, strings and arrays, named `$defs`, no maps.
  - Generated output is committed with its schema change.
- **Volume.**
  - 0.5 m blocks; 512 × 80 × 512 from origin (−128, −8, −128) m; `by` 0 is bedrock; world y = −8 + 0.5·by.
  - Chunks are 16³, giving 32 × 5 × 32 = 5,120.
  - Cell index in a chunk = x + 16·(z + 16·y). Chunk index = cx + 32·(cz + 32·cy).
- **Water units.** Levels are integer millimetres and volumes integer litres; a block holds 125 L. The sea is an infinite body at 375 mm.
- **Purity.**
  - `internal/blocks` obeys the same import ban as `internal/world`: no net, database, os, time, math/rand, crypto/rand, syscall, unsafe, runtime, log or sync.
  - `internal/world` may import it.
- **Determinism.** The conversion and export are pure functions of their sources, and `assets:check` fails on drift.
- **Voxel study.** It is at `~/Documents/deepseek-harness/default-workspace/voxel-look-reference`; this plan only needs `analysis/geometry-water-light.md` §2 for the water body model. Nothing from its `source/`, `models/` or `reference/` folders enters the repository, and the reference game is never named in code, IDs, comments or commits.
- **Repo rules.**
  - Use pnpm, never npm, yarn or bun.
  - TypeScript must stay erasable: no enums, no parameter properties, and relative imports end in `.ts`.
  - No live OpenAI calls.
  - Never commit `apps/web/.captures/`.
  - Report the exact commands you ran and their real results. Postgres tests skip without `SYMBIOS_TEST_DATABASE_URL`; report them as skipped.

## Review Focus

1. **Byte agreement on edge values.** Material index 0 and the highest index. Runs of length 1 and 4096. A chunk whose last run ends exactly at cell 4095. Wet bits on cells 0, 7, 8 and 4095. A level of 0 mm and a negative level. Volume −1, meaning infinite. Go and TypeScript must produce identical bytes for all of these (Task 4 vectors).
2. **Non-canonical input is rejected, not normalised.** Adjacent runs with the same material, a zero-length run, a run sum other than 4096, a material index outside the table, base64 with bad padding, chunk entries out of order or duplicated. Each must be refused with an error naming the chunk (Task 4).
3. **The island's edges.** Columns at x/z 0 and 511, and cells whose ground is at −1 m (the deepest), convert without index overflow. Sea water fills them up to 375 mm (Task 5).
4. **Bodies at rest.** No water cell of any pool touches air at or below its level except at a declared waterfall lip. The export refuses to write otherwise (Task 5).
5. **Size and speed on the real island.**
   - gzip export ≤ 2 MB;
   - TypeScript full decode ≤ 150 ms;
   - Go strict decode and validation ≤ 150 ms;
   - Ajv validation ≤ 500 ms on the dev Mac.

   A miss stops the plan for a decision (Task 6).

---

### Task 1: Rules and records for the block world

**Files:**
- Modify: `AGENTS.md`. It is the target of the `CLAUDE.md` symlink; edit only `AGENTS.md`.
- Modify: `contracts/README.md` ("Compatibility policy", "Change process")
- Create: `docs/adr/0012-block-world.md`
- Modify: `docs/adr/README.md` (the index)
- Modify: `docs/architecture.md` §5

**Interfaces:**
- Produces: ADR 0012, the reference that later tasks and plans cite for every byte and rule below.

- [ ] **Step 1: Add a "Block world base (2026-12-08)" section to `AGENTS.md`**, right after "Ground rules". It says:
  - the block world roadmap's plans are built by one executor, so the ownership table does not apply to them;
  - their contract changes are made in place under ADR 0012;
  - every other rule still holds;
  - it links the spec and the roadmap.
- [ ] **Step 2: Update `contracts/README.md`.**
  - Pre-release changes, removals included, are made in place in `contracts/v1`. Each one bumps `VERSION` (minor when additive, major when it removes or tightens), with no `v2/` directory and no migration of stored data. This replaces the semver bullet for removals.
  - Remove the sentence "Parallel agents never edit `contracts/` directly…". Point to ADR 0012 instead.
- [ ] **Step 3: Write `docs/adr/0012-block-world.md`.** It is accepted on 2026-12-08 and supersedes ADR 0011's heightfield, walking, placement and terrain-format rules (not its "one island input" or bundle identity), plus ADR 0003's 1 m cell and terrain heightfield parts. It states these as rules:
  - **Volume and order.** The volume, the in-chunk order and the chunk order as in Global Constraints. A chunk may be omitted only when it is all air, dry and at revision 0; readers reconstruct it so.
  - **Material table.** `WorldManifest.blocks.materials`. A material's index is its position. Index 0 is `air`. The table is append-only: a slug is never moved, reused or removed.
  - **Run encoding.** Standard base64, with padding, of consecutive little-endian `uint16` pairs `(material, count)`.
    - count ≥ 1; the counts sum to 4096;
    - adjacent pairs never share a material (the canonical form);
    - the maximum is 21,848 characters.
  - **Wet encoding.** The same run encoding over the values 0 and 1. It is omitted when the chunk is dry.
  - **Chunk fingerprint.** SHA-256 over two parts, giving the first 8 bytes as 16 lowercase hex characters:
    - the 4,096 values as little-endian `uint16` (8,192 bytes);
    - 512 wet bytes, where cell i is bit `i & 7` (least significant first) of byte `i >> 3`. They are all zero when dry.
  - **World fingerprint.** SHA-256 over the following, as the first 8 bytes in hex:
    - for every chunk index of the volume, ascending (5,120 for the island), the 8 raw bytes of each chunk's fingerprint (an omitted chunk counts as the all-air, dry fingerprint);
    - then each water body in ascending `id` byte order: the UTF-8 `id`, `0x00`, a kind byte (sea 0, spring 1, pool 2), `levelMm` as int32 LE, `volumeLiters` as int64 LE (−1 when absent), `inflowLitersPerTick` as int32 LE (−1 when absent), the fall count as uint16 LE, then each fall as `at.x`, `at.y`, `at.z` (int16 LE each) followed by `to` in UTF-8 and `0x00`.
  - **Water units.** `levelMm` and `volumeLiters` are integers, so hashing and the simulation are exact. This is a stated exception to ADR 0003's metres.
  - **Grid.** The navigation and placement grid becomes the 0.5 m block grid in plan 2. Until then, ADR 0003's 1 m cells stay in force.
  - **Falls.** `falls` is a canonical list sorted by the volume cell index of `at` (`at.x + sizeX·(at.z + sizeZ·at.y)`, sizeX and sizeZ being the volume's block dimensions, 512 and 512 for the island) ascending, then `to` UTF-8 bytes. Writers sort, validators reject unsorted lists, and the fingerprint hashes falls in list order using `at.x, at.y, at.z` then `to`.
  - **Decoding.** A decoder accepts only canonical output and rejects the rest, naming the chunk index or body id: padding required, RFC 4648 §4 alphabet, no whitespace, zero trailing bits, decoded length a non-zero multiple of 4, counts ≥ 1 summing to 4096, adjacent materials differ, material < table length, wet values 0 or 1, `wet` absent when dry and never empty, chunk entries ascending and unique, body ids unique, fall targets exist, every fall `at` inside the volume.
  - **Supersession.** 0011's heightfield, walking, placement and terrain-format rules are superseded but govern existing code until plans 2–3; its "one island input" and bundle identity carry forward, with the starting world export added.
  - **Change policy.** As in step 2.
- [ ] **Step 4: Replace the voxel paragraph of `docs/architecture.md` §5** ("Voxel art does not require a fully destructible voxel engine…"). The new text summarises the block world in at most 8 lines and links the spec and ADR 0012. Add ADR 0012 to the index in `docs/adr/README.md`.
- [ ] **Step 5: Check and commit.**
  - Run `make test`. Expected: unchanged, all pass. Only docs changed.
  - Commit with `git add AGENTS.md contracts/README.md docs && git commit -m "docs: block world base rules and ADR 0012"`.

### Task 2: Block rules in the world manifest, version 1.1.0

**Files:**
- Modify: `contracts/v1/world-manifest.schema.json`
- Modify: `contracts/v1/VERSION` (1.1.0)
- Modify: `worlds/island/manifest.json`
- Modify: every JSON fixture and seed that carries `protocolVersion` "1.0.0". Find them with `grep -rln '"1\.0\.0"' contracts/v1/fixtures worlds assets/runtime packages`; keep `assetManifestVersion` values unchanged.
- Create: `contracts/v1/fixtures/invalid/WorldManifest/block-material-bad-slug.json`
- Create: `internal/blocks/rules.go`, `internal/blocks/rules_test.go`, `internal/blocks/deps_test.go`
- Modify: `internal/world/deps_test.go` (allow `symbios/internal/blocks`)
- Regenerate: `generated/**`, `packages/contracts/src/generated/**` (`make gen`)

**Interfaces:**
- Produces, as schema `$defs` and generated types:
  - **`BlockRules`** `{ volume: BlockVolumeSpec, materials: BlockMaterial[] }`, with `materials` holding 2–256 entries. It is required in `WorldManifest` as the `blocks` field.
  - **`BlockVolumeSpec`** `{ origin: Vec3, blockMeters: number, size: BlockExtent, chunkSize: integer }`:
    - `blockMeters` is between 0.0625 and 4;
    - `chunkSize` is between 4 and 64.
  - **`BlockExtent`** `{ x, y, z }`: integers from 1 to 4096.
  - **`BlockMaterial`** `{ slug, category: BlockCategory, diggable: boolean, digMillis?: DurationMillis, yields?: Slug, placeable: boolean, wettable: boolean }`. `slug` matches `^[a-z][a-z0-9_]{0,31}$`.
  - **`BlockCategory`**: the enum `air | ground | building | fluid | bedrock`.
- Produces in Go:
  - `package blocks`, with `func ValidateRules(r contracts.BlockRules) error`.
  - Index 0 is air, slugs are unique, there is exactly one bedrock, and a diggable material has `digMillis` and `yields`. Only `ground` and `building` materials may be diggable or placeable. `size` is divisible by `chunkSize`.
- Produces in TypeScript: `validateRules(r: BlockRules): void`, which throws on the same rules. It is exported from `@symbios/contracts` and added in Task 4's module.

- [ ] **Step 1: Write the failing Go tests.**
  - `internal/blocks/rules_test.go`:
    - `TestIslandRulesAreValid` decodes `worlds/island/manifest.json` and expects `ValidateRules` to return nil.
    - `TestRulesRejectEachBrokenInvariant` is a table of 7 mutations of the island rules: air not first, a duplicate slug, two bedrocks, diggable without `digMillis`, diggable without `yields`, a fluid that is placeable, and size not divisible. Each must error.
  - `internal/blocks/deps_test.go`: copy the import ban from `internal/world/deps_test.go`, with no module imports except `symbios/generated/go/contracts`.
- [ ] **Step 2: Run** `go test ./internal/blocks/`. Expected: FAIL (no package, no `contracts.BlockRules`).
- [ ] **Step 3: Implement.**
  - Add the schema `$defs` and the required `blocks` field.
  - Add `blocks` to `worlds/island/manifest.json`: volume origin {x: −128, y: −8, z: −128}, `blockMeters` 0.5, size {512, 80, 512}, `chunkSize` 16.
  - Add the 26 materials below, in this exact order (index = position):

    | # | slug | category | diggable / digMillis / yields | placeable | wettable |
    | - | - | - | - | - | - |
    | 0 | air | air | no | no | no |
    | 1 | bedrock | bedrock | no | no | no |
    | 2 | water | fluid | no | no | no |
    | 3–8 | grass, meadow_grass, forest_floor, autumn_floor, glade_moss, marsh | ground | yes, 2000, `block.dirt` | no | yes |
    | 9 | dirt | ground | yes, 2000, `block.dirt` | yes | yes |
    | 10–11 | sand, dune_sand | ground | yes, 1500, `block.sand` | sand yes, dune_sand no | yes |
    | 12 | clay | ground | yes, 3000, `block.clay` | yes | yes |
    | 13–14 | stone, rock | ground | yes, 6000, `block.stone` | stone yes, rock no | no |
    | 15 | ore | ground | yes, 8000, `block.ore` | no | no |
    | 16–18 | path, tilled_soil, pond_bed | ground | yes, 2000, `block.dirt` | no | yes |
    | 19 | plank | building | yes, 2000, `block.plank` | yes | no |
    | 20 | log | building | yes, 3000, `block.log` | yes | no |
    | 21 | cobble | building | yes, 4000, `block.cobble` | yes | no |
    | 22 | cut_stone | building | yes, 5000, `block.cut_stone` | yes | no |
    | 23 | brick | building | yes, 4000, `block.brick` | yes | no |
    | 24 | clay_tile | building | yes, 3000, `block.clay_tile` | yes | no |
    | 25 | thatch | building | yes, 1500, `block.thatch` | yes | no |

  - Bump `VERSION` to 1.1.0, run `make gen`, and update every `protocolVersion` "1.0.0".
  - Write `ValidateRules`. Extend the world allow-list.
- [ ] **Step 4: Run** `go test ./internal/blocks/ ./internal/world/ && make test`. Expected: all pass, including the contract fixtures test for the new invalid fixture, which must be rejected at `/blocks/materials/0/slug`.
- [ ] **Step 5: Commit** with `git commit -m "contracts: block rules in the world manifest (1.1.0)"`.

### Task 3: The `BlockWorld` download contract

**Files:**
- Create: `contracts/v1/block-world.schema.json`
- Modify: `contracts/v1/openapi/observer.openapi.json` (add the path)
- Create:
  - `contracts/v1/fixtures/valid/BlockWorld/tiny.json`;
  - `contracts/v1/fixtures/invalid/BlockWorld/`: `bad-fingerprint.json`, `unknown-field.json` and `chunk-index-out-of-range.json`.
- Regenerate with `make gen`.

**Interfaces:**
- Produces **`BlockWorld`** (root), with these fields:
  - `format`: const 1;
  - `worldId`: `WorldId`;
  - `epoch?`: `Epoch`, absent in the starting-world export;
  - `eventCursor`: `EventCursor`;
  - `volume`: `BlockVolumeSpec`, a `$ref` into `world-manifest.schema.json`;
  - `materials`: `Slug`-like strings, 2–256 items, same pattern as `BlockMaterial.slug`;
  - `chunks`: `BlockChunk[]`, at most 5,120;
  - `water`: `WaterBody[]`, at most 256;
  - `props`: `StaticProp[]`, at most 8,192;
  - `scatterSeed`: integer from 0 to 2^31−1;
  - `fingerprint`: `^[0-9a-f]{16}$`.
- Produces **`BlockChunk`** `{ i, revision, fingerprint, data, wet? }`:
  - `i` is an integer from 0 to 1,048,575 (range against the volume is checked in Task 4);
  - `revision` is an `EventCursor`;
  - `data` is a string of at most 21,848 characters;
  - `wet` is a string of at most 21,848 characters.
- Produces **`WaterBody`** `{ id, kind: WaterBodyKind, levelMm, volumeLiters?, inflowLitersPerTick?, falls: WaterFall[] }`:
  - `id` matches `^wb_[a-z0-9_]{1,40}$`;
  - `levelMm` is an integer from −8,000 to 32,000;
  - `volumeLiters` is an integer from 0 to 2^40;
  - `inflowLitersPerTick` is an integer from 0 to 100,000;
  - `falls` holds at most 256, in canonical order: sorted by the volume cell index of `at` ascending, then `to` UTF-8 bytes. Writers sort and validators reject unsorted lists (ADR 0012).
- Produces **`WaterBodyKind`**: the enum `sea | spring | pool`.
- Produces **`WaterFall`** `{ at: BlockPos, to: string }`. `to` uses the `wb_` pattern.
- Produces **`BlockPos`** `{ x, y, z }`: integers from 0 to 4095.
- Produces **`StaticProp`** `{ assetId: Slug, x: Meters, y: Meters, z: Meters, rotation: QuarterTurns }`.
- Produces the OpenAPI path `GET /v1/worlds/{worldId}/blocks`:
  - the optional query `chunks` matches `^[0-9]+(,[0-9]+){0,511}$`, a list of chunk indices;
  - `200` returns `BlockWorld` with `Content-Encoding: gzip` documented;
  - `404` and `409` return `ApiError`.

  The runtime implements it in plan 2.

- [ ] **Step 1: Write the fixtures first.**
  - `tiny.json`: a 32 × 16 × 32 volume with chunkSize 16, 3 materials (`air`, `bedrock`, `stone`), 4 chunks, 1 sea body and 1 pool with one fall, 1 prop. The fingerprints are real values from Task 4's vectors file; put placeholder values first and replace them in Task 4, step 5.
  - The invalid fixtures each give the `expectPath`.
- [ ] **Step 2: Run** `make check-gen && go test ./tests/contracts/`. Expected: FAIL (unknown type `BlockWorld`).
- [ ] **Step 3: Add the schema and the OpenAPI path,** then run `make gen`.
- [ ] **Step 4: Run** `make test`. Expected: all pass. The fixtures round-trip in Go, and the invalid fixtures fail at their paths.
- [ ] **Step 5: Commit** with `git commit -m "contracts: BlockWorld download and the /blocks path"`.

### Task 4: Codec and fingerprints in Go and TypeScript, pinned by shared vectors

**Files:**
- Create: `tests/contracts/testdata/block-vectors.json`
- Create: `tests/contracts/testdata/make-block-vectors.mjs`. It computes the expected values from the byte layout with `node:crypto` only, never through the codec under test.
- Create: `internal/blocks/codec.go`, `internal/blocks/codec_test.go`
- Create: `packages/contracts/src/blocks.ts`, `packages/contracts/src/blocks.test.ts`
- Create: `packages/contracts/src/sha256.ts`, a synchronous pure SHA-256
- Modify: `packages/contracts/src/index.ts` (exports)

**Interfaces:**
- Consumes: the generated `BlockWorld`, `BlockChunk`, `WaterBody` and `BlockRules` (Tasks 2–3).
- Produces in Go (`package blocks`):
  - `const ChunkSize = 16`, `const ChunkCells = 4096`, `const WetBytes = 512`;
  - `func CellIndex(x, y, z int) int`;
  - `func EncodeRuns(values []uint16) string`;
  - `func DecodeRuns(s string, materials int) ([]uint16, error)`;
  - `func EncodeWet(bits []byte) string`, which returns "" when all bits are zero;
  - `func DecodeWet(s string) ([]byte, error)`;
  - `func ChunkFingerprint(values []uint16, wet []byte) string`, where `wet` may be nil;
  - `func AirFingerprint() string`;
  - `func WorldFingerprint(chunks []string, bodies []contracts.WaterBody) string`. `chunks` has the length of the chunk count, with "" for an omitted chunk;
  - `func ValidateWorld(w contracts.BlockWorld, r contracts.BlockRules) error`. It checks that the volume equals the rules' volume and that the materials equal the rules' slugs, in order. Chunk indices must be ascending, unique and in range, and every chunk must decode. Fall targets must exist, every fall `at` must lie inside the volume, and the body ids must be unique.
  - `func VerifyFingerprints(w contracts.BlockWorld) error`, which recomputes every chunk and the world.
- The decoders follow ADR 0012 "Decoding" exactly. `WorldFingerprint` covers every chunk index of the volume.
- Produces in TypeScript: the same functions in camelCase (`cellIndex`, `encodeRuns`, `decodeRuns`, `encodeWet`, `decodeWet`, `chunkFingerprint`, `airFingerprint`, `worldFingerprint`, `validateWorld`, `verifyFingerprints`, `validateRules`). `values` is `Uint16Array` and `bits` is `Uint8Array`. `sha256(bytes: Uint8Array): Uint8Array` is synchronous.
- Every error message names the chunk index or the body id.

- [ ] **Step 1: Write the vectors and their generator.** The generator writes `block-vectors.json` with:
  - run cases: single material, 4,096 single-cell runs alternating 0/1, and the highest material index 255;
  - wet cases: bits 0, 7, 8 and 4095, and all dry;
  - fingerprint cases for each;
  - one world case of 4 chunks, one omitted, plus 2 bodies (one with `volumeLiters` absent, one with a fall and a negative level);
  - the rejected inputs from Review Focus 2, each with the substring its error must contain.

  Run `node tests/contracts/testdata/make-block-vectors.mjs` and commit the output.
- [ ] **Step 2: Write the failing tests.**
  - `internal/blocks/codec_test.go`: `TestVectors` round-trips every case and matches every fingerprint. `TestRejectsNonCanonical` covers every rejected input. `TestEmptyWetIsDry` checks that `EncodeWet` of zeros returns "" and that the fingerprint equals the one with nil.
  - `packages/contracts/src/blocks.test.ts` has the same three tests, plus `"sha256 matches node:crypto"` on 0, 55, 64 and 100,000 random bytes.
- [ ] **Step 3: Run** `go test ./internal/blocks/` and `pnpm --filter @symbios/contracts test`. Expected: FAIL.
- [ ] **Step 4: Implement both sides.** Decoders reject; they never repair.
- [ ] **Step 5: Run both again.** Expected: PASS.
  - Replace `tiny.json`'s placeholder fingerprints with real ones, computed through `make-block-vectors.mjs` with an added "tiny" case.
  - Add `"tiny fixture verifies"` to both test files.
  - Run `make test`. Expected: all pass.
- [ ] **Step 6: Commit** with `git commit -m "blocks: shared codec and fingerprints in Go and TypeScript, pinned by vectors"`.

### Task 5: Island conversion and export

**Files:**
- Create: `apps/web/src/scene/pipeline/island-blocks.ts`
- Create: `apps/web/src/scene/pipeline/island-blocks.test.ts`
- Modify: `apps/web/src/scene/pipeline/build-assets.ts`
  - write `assets/runtime/world/island.blocks.json.gz`;
  - `--only world` rebuilds just this file;
  - `--check` compares its bytes.
- Create: `assets/runtime/world/island.blocks.json.gz` (generated)

**Interfaces:**
- Consumes:
  - the `TerrainData` from `assets/source/terrain/island.terrain.ts` (an input only; plan 3 makes it internal);
  - `worlds/island/manifest.json`'s `blocks`;
  - the codec from `@symbios/contracts` (Task 4).
- Produces:
  - `SURFACE_MATERIAL: Record<Surface, string>`:
    - grass → grass, meadow → meadow_grass, forest → forest_floor, autumn → autumn_floor, glade → glade_moss, marsh → marsh;
    - dirt → dirt, path → path, tilled → tilled_soil, pond_bed → pond_bed;
    - sand → sand, dune → dune_sand, clay → clay, stone → stone, rock → rock.
  - `SEA_LEVEL_MM = 375`;
  - `convertIsland(t: TerrainData, rules: BlockRules): BlockWorld`, pure, with `eventCursor` 0, every revision 0, and `worldId` from the manifest.

**Conversion rules.**
- **Columns.** Each 1 m cell becomes its 2 × 2 columns. The ground H = origin.y + heights·0.5 m, and the top block is `2H + 15`.
- **Subsoil**, below the top block:
  - 3 `dirt` under grass-type, dirt, path, tilled, marsh and pond_bed tops;
  - 3 `sand` under sand and dune tops;
  - 3 `clay` under clay tops;
  - stone and rock columns use their own material all the way down.

  Then `stone` (or `rock` for rock columns) down to layer 1, and `bedrock` at 0.
- **Ramps.** A ramp cell keeps its own H, so its high neighbour is one block up.
- **Bridge.** Each deck cell (between the banks) gets `plank` at `2·deck_m + 16`. The props drop `prop.bridge_span`.
- **Water cells.** Water fills from the top block + 1 up to the block containing the level:
  - the pond level, in mm, for pond cells (`levelMeters·1000`, exact);
  - 375 for non-pond cells with H < 0.375.
- **Bodies.**
  - `wb_sea` is the sea, with no volume.
  - Each pond becomes `wb_<pondId>`. The highest river body is `spring` with `inflowLitersPerTick` 40. The others are `pool`s with `volumeLiters` = full water blocks·125 + the top block's share, rounded.
  - **Merging.** Bodies whose water columns are 4-adjacent at the same level are one body. The sea absorbs any body it touches at 375 mm; otherwise the smaller id survives. Merging happens before falls are computed. With the sea now at 375 mm, the 0.375 m pond can merge into the sea; that is correct, and its drink entity is unaffected.
  - **Falls.** For each pair of 4-adjacent water columns of different bodies where the first body's level is higher, the higher body gets a fall `{ at: the higher column's top water block, to: the lower body }`. A body with more than 256 falls fails the export.
- **Wet cells.** Every wettable solid block that is 6-adjacent to a water block is wet.
- **Props.** `t.props` without `prop.bridge_span`. A prop without `y` gets the ground height at its pivot.
- **`scatterSeed`.** `t.scatterSeed`.
- **At-rest check.** For every pool and spring water cell, each horizontal neighbour and the cell below is either solid or water. Water cells of two different bodies may touch only where their levels differ and the higher body lists a fall at its cell. Otherwise the conversion throws, naming the cell. Sea cells are exempt, because the sea is open at the volume's edge.

- [ ] **Step 1: Write the failing tests** in `island-blocks.test.ts`, against the real island:
  - `"validates as BlockWorld and against the manifest's rules"`, using `parse("BlockWorld", …)`, then `validateWorld` and `verifyFingerprints`;
  - `"puts every column's top at its cell's ground height"`, except the deck columns, which are at 6.5;
  - `"keeps the coastline"`. Deck columns are excluded. Water sits above the top if and only if the cell is a pond cell or H < 0.25.
  - `"turns ramps into one-block steps"`;
  - `"raises the bridge deck one block over the river"`: plank at 6.0–6.5 m, water directly below, the banks at 6.0, and no `prop.bridge_span`;
  - `"layers the subsoil"`: grass, then dirt ×3, then stone, then bedrock; sand ×4, then stone; rock to 1, then bedrock;
  - `"fills the deepest and edge columns without overflow"`, covering x/z 0 and 511 and the −1 m cells;
  - `"starts at rest, with falls where today's levels step down"`. No two bodies touch at the same level. Every pair of 4-adjacent bodies at different levels has at least one fall from the higher to the lower, and no other falls exist.
  - `"converts deterministically"`: two conversions are deep-equal.
- [ ] **Step 2: Run** `pnpm --dir apps/web exec vitest run src/scene/pipeline/island-blocks.test.ts`. Expected: FAIL.
- [ ] **Step 3: Implement `convertIsland`** over dense per-chunk `Uint16Array`s; uniform chunks are encoded the same way. Then add the export to `build-assets.ts`:
  - `JSON.stringify` without spaces;
  - `gzipSync` at level 9;
  - the gzip header mtime is 0, so the output is deterministic.
- [ ] **Step 4: Run the tests, then build and check.**
  ```
  pnpm --filter @symbios/web assets -- --only world && pnpm --filter @symbios/web assets:check
  ```
  Expected: the tests pass, and the check is clean on a second run.
- [ ] **Step 5: Commit** with `git commit -m "pipeline: export the island's starting world as blocks"`.

### Task 6: Go reproduces the export (the plan's gate)

**Files:**
- Create: `internal/blocks/island_test.go`
- Create: `packages/contracts/src/island-blocks.bench.test.ts`. It is a vitest test that reads the export through `node:zlib`.
- Modify: `apps/web/src/scene/README.md`, adding an "Island block export" paragraph with the measured numbers.

**Interfaces:**
- Consumes: Tasks 2–5.
- Produces: no new API. This task is the gate.

- [ ] **Step 1: Write the tests.**
  - `TestIslandExportAgrees` in `island_test.go`:
    - gunzip `assets/runtime/world/island.blocks.json.gz`;
    - run `contracts.Decode[contracts.BlockWorld]` (strict), then `ValidateWorld` against the island manifest's rules, then `VerifyFingerprints`;
    - log the gzip size and the decode plus validate time.
  - `"the island export decodes and verifies within budget"` in the TypeScript test:
    - Ajv-validate through `parse("BlockWorld", …)` and time it;
    - time the decode of every chunk;
    - time `verifyFingerprints`;
    - log all three, plus the gzip size.
- [ ] **Step 2: Run both.**
  ```
  go test -run TestIslandExportAgrees -v ./internal/blocks/
  pnpm --filter @symbios/contracts exec vitest run src/island-blocks.bench.test.ts
  ```
  Expected: PASS.
  - **Gate:** gzip ≤ 2 MB, TypeScript decode ≤ 150 ms, Go decode and validate ≤ 150 ms, Ajv ≤ 500 ms.
  - On a miss, stop and report the numbers. Changing the encoding needs a ruling.
- [ ] **Step 3: Write the numbers into the README** and run everything CI runs:
  ```
  make test && make smoke
  ```
  Expected: both pass. Report `internal/store` as skipped without `SYMBIOS_TEST_DATABASE_URL`.
- [ ] **Step 4: Commit** with `git commit -m "blocks: Go reproduces the island export's fingerprints"`.
