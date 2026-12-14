# W3.1 World foundation implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal** — Retire obsolete development interfaces before W4. Every loadable world has regional weather, ground fields and one way to advance the simulation.

**Architecture** — Require climate and soil configuration for every world, including generated fixtures. Route all precipitation through field accounting. Use the existing scheduled Go kernel for runtime, replay and experiments, and the private field stream for the 3D lab.

**Tech stack** — Go 1.27.4, JSON Schema and generated Go/TypeScript, pnpm 12.27.0, Vitest, Three.js, PostgreSQL.

**Spec** — Jérôme’s December 12 decision to drop pre-release compatibility supersedes the preservation clauses of [W3](2026-12-11-world-3-soil-and-hydrology.md) tasks 1, 5, 12 and 15. Keep the [W3 design](../specs/2026-12-11-world-3-hydrology-design.md) water and nutrient identities, [world-first roadmap](2026-12-10-world-first.md) gates and [ADR 0012](../../adr/0012-block-world.md) version policy.

## Global constraints

- Start at local main `bba6ffd`, dedicated worktree `codex/w31-foundation`. Use ordered owner handoffs and fresh implementers per roadmap, independent review for the engine and the complete branch. No concurrent changes to shared paths. Record evidence here. Keep W4 outside this change.
- Foundation authorizes the wire change under the in-place policy. Bump 4.2.0 to 5.0.0 once, regenerate all readers, require exact version and matching bundle/schedule for recovery. Start with empty storage. Never migrate, delete or overwrite saves. Reject unsupported checkpoints before writing.
- Both shipped worlds retain their clock, seed, origin, materials, geography and regional forcing. No simulation branches based on a map name, coordinate or body ID. Keep valid dry rock, open sky, unknown ground, empty worlds, zero groundwater capacity, ordinary external liquid sources and non-water fluids.
- Keep historical decisions and measured evidence. Git holds retired implementations. Keep weather diagnostics on the current engine. No operator data, actual AI calls, public lab streams, new dependencies or general W7 tooling.

## Review focus

1. Missing climate or soil must fail Go and TypeScript decoding, including nested lab starts. A solid with no root zone must still work.
2. Paused probes, playback, reconnect and alternate origins must work without the old socket or any fallback island load.
3. Coincident rain and weather ticks must credit once. Explicit liquid sources must remain independent, bounded and deterministic.
4. A restart mid-storm or mid-drain must reproduce events and balances. Missing state and an old protocol must fail before durable writes.
5. Deleting a fixture must never silently eliminate a regression check. Retain daily weather vectors, navigation, clone isolation, rollback and replay coverage.

### Task 1 · Retire the old lab transport

**Owner and files** — Lab, `cmd/worldlab/view{,_test}.go`. Integration, `scripts/verify-weather.py` (historical: deleted in `826640c`; check out `ac8a7dd` to run it). Foundation, `contracts/README.md`.

- [x] Exercise the removed URL, four isolated field runs, excess connections and initial identity. Run `go test ./cmd/worldlab -run 'TestLabViewer|TestW3FieldSocket'` and verify the old endpoint still responds before removal.
- [x] Migrate useful stream checks to the field protocol. Delete the scalar weather WebSocket, its separate island loader, parsing and loop. Remove the W2-only verifier and active instructions for it. Retain the headless weather diagnostics.
- [x] Repeat the focused suite, including natural-weather parity, and commit the removal.

### Task 2 · Require complete worlds and migrate the fixtures ★

**Owners and files** — Foundation owns `contracts/v1`, `generated/go/contracts`, `packages/contracts`, `tests/contracts` and a new ADR. World owns `worlds/*/manifest.json`, `internal/blocks/blockstest`, `internal/world`. Runtime owns `internal/runtime`, `cmd/runtime` and Lab owns `cmd/worldlab`. Web owns `apps/web/src/scene/dev/main.ts`. Coordinate the generated value-type change as one cutover.

- [x] Turn omission into a negative case for each field independently. Exercise direct Go construction and private lab starts. Verify failure against the optional schema with `go test ./tests/contracts`. Preserve the cause of existing invalid fixtures.
- [x] Require `WorldManifest.climate` and `WorldManifest.soil` at 5.0.0. Run `make gen`. Update installed, synthetic and replay inputs. Use actual profiles or small explicit test worlds. A probe's local soil reading stays optional.
- [x] Remove the constant-daylight environment and fallback observation argument. All observations sample the creature's actual region. Eliminate disabled-world branches, test helpers that strip required fields, and obsolete lab summary flags. Preserve rejection of corrupt or missing checkpoint records.
- [x] Migrate the checkpoint, storm, breach and perception cases. Test small deterministic worlds for frequent checkpoints and installed worlds for real recovery. Compare uninterrupted and recovered state, event sequence and ledgers. Run `make check-gen`, `go test ./internal/world ./internal/runtime ./cmd/runtime ./cmd/worldlab ./tests/contracts`, `pnpm -r run typecheck` and `pnpm -r run test`. Commit by owner.

### Task 3 · Remove the second rain and tick paths ★

**Owners and files** — World, `internal/world/{rain,liquidinput,liquidstate,step,kernel}.go` and tests. Runtime, `internal/runtime/blocks_checkpoint_test.go`. Lab, `cmd/worldlab/main{,_test}.go`.

- [x] Test 64 external inputs and a rejected 65th, caller slice isolation, a coincident weather boundary, mixed liquids and continuation across a rain credit. Run `go test ./internal/world -run 'Rain|Input|Kernel'` and verify the obsolete reservation or routing fails the new expectations.
- [x] Eliminate weather-owned liquid inputs and their saved special cases. Keep only field admission for rain and explicit caller inputs for other sources. Review the rain law version and declared facets. Remove the production unscheduled State.Step API, retaining an independent reference in tests only where it verifies kernel parity. Remove unused callers and stale comments.
- [x] Repeat focused tests plus runtime and lab parity, inspect callers for alternate paths, then commit. Review the W3.1 engine and fixtures independently. Track remaining fixes in the release gate.

### Task 4 · Release verification

**Owners and files** — Integration and Foundation, `README.md`, `contracts/README.md`, `docs/adr/README.md`, the roadmap and this ledger. Use fresh local output directories.

- [x] Inspect the complete diff, trace old paths, update current instructions and record the breaking version. Keep archived measurements distinguishable from new runs.
- [x] Run `make ci`, disposable PostgreSQL `make db-test`, `pnpm --filter @symbios/web build` and real private browser checks. Verify both installed and alternate worlds.
- [x] Run the ten controlled hydrology cases and the two-year basins case. Independently compare numeric CSVs, water and nutrient balances, events, and an installed-island sample against W3. Compare hashes only within the same protocol and bundle. Resolve unexpected differences.
- [x] Complete independent whole-branch review, resolve its findings and repeat affected gates.
- [x] Record actual commands, skipped checks, results and commits. Verify clean status and `git diff --check`. Keep integration separate from publication.

## Ledger

- Baseline on `bba6ffd` passed `rtk proxy mise exec -- pnpm install --frozen-lockfile`, `rtk proxy mise exec -- go mod download` and `rtk proxy mise exec -- env -u SYMBIOS_DATABASE_URL -u OPENAI_API_KEY -u SYMBIOS_TEST_DATABASE_URL make test`. Go, code generation, format, vet, types and 467 contract, 46 mind and 493 web tests passed. PostgreSQL tests skipped in this command.

### Task 1 · Lab transport

`826640c` removed the scalar socket, fallback island loader and W2 verifier. `go test ./cmd/worldlab -run 'TestLabViewer|TestW3FieldSocket' -count=1 -v` first exposed HTTP 101 on the retired route, then verified 404. Four independent field runs succeeded and a fifth received 503. Natural weather, ordered flow events and snapshot state matched direct execution through tick 45,115. `make test` and independent review passed. PostgreSQL tests skipped in this run.

### Task 2 · Complete worlds

- Foundation `380c733`, `2d68d91`, `152f5ac`, `fe5bc2e` required both manifest fields under [ADR 0014](../../adr/0014-complete-worlds.md), regenerated bindings and shared the recorded observation. Go and TypeScript tests first showed omissions passing against the old schema. Both now reject each omission independently, including nested lab starts.
- World `e560726`, `f7ff736`, Runtime `adad3f6`, `d636b70`, `7026c80`, Lab `ceaa199`, Web `637d1a8` and Mind tests `8a24027` moved fixtures and readers to the same laws. Both shipped manifests changed only their protocol. A mid-drain restore caught an empty dry-path slice that needed allocation on first runoff. The staged observation pins northeast weather and a visible meadow at (271, 16, 268).
- `make gen`, `make check-gen`, `go test ./internal/world ./internal/runtime ./cmd/runtime ./cmd/worldlab ./tests/contracts`, `pnpm -r run typecheck`, `pnpm -r run test` and `make test` passed after migration. PostgreSQL tests skipped until Task 4. Review found that an omitted or null phase could decode as zero. `44e5827` fixed both cases. `go test -count=1 -v ./cmd/runtime ./internal/world` and independent re-review passed.

### Task 3 · Rain and ticks

World `9ead7ca`, Runtime `1e29213` and Lab `acb2f73` removed the weather reservation and unscheduled tick API. `go test ./internal/world -run 'Rain|Input|Kernel'` exposed the old reservation, then passed. All 64 external slots work during rain. Both setter and restore reject a 65th. At the coincident weather boundary 239 receivers admitted 59,750 mL once, with two external litres each for water and slurry. Replay from 2,999 matched through 3,005. Law 2 kept its cadence and physical outputs.

`go test ./internal/world ./internal/runtime ./cmd/worldlab`, `go test ./cmd/runtime -run 'Breach|Restart|Storm' -v` and `go vet ./internal/world ./internal/runtime ./cmd/worldlab` passed. PostgreSQL skipped here. Engine review found an extreme external input could overflow the litre calculation. See the whole-branch fixes below.

### Task 4 · Release evidence

Tests below used `acb2f73` on 12 December 2026. Foundation `6aa0bb8` documented protocol and restore requirements. Integration `0d74227` updated setup and both roadmaps. The 137-file diff and caller searches showed only scheduled simulation ticks in production. The old lab URL survives as a rejection test. The wiki generator reproduced the Go observation and reported 5.0.0.

- CI passed generation for 270 contracts, block vectors, formatting, vet, Go, typechecks, 469 contract, 46 mind and 493 web tests, plus scripted smoke and file restart. CI skipped PostgreSQL. The separate disposable PostgreSQL 18.7 run passed with no skips. The world suite retains three reason-code exemptions (`interrupted`, `cancelled_by_issuer`, `internal_error`).
- File and PostgreSQL recovered nine storm events from tick 45,000 to 45,115 with parity through 48,000. Both replayed 19 breach events from 1,362 to 1,455. The W3 and W3.1 breach traces each reached rest at 10,215 with 1,686 flows and a 6,658 L pond at 365 mm. A disposable 4.2.0 file save and its manifest were refused separately. Five files retained their bytes and timestamps. A new 5.0.0 store restarted successfully.
- The web build and private Chrome runs passed. Island sampled southeast grass at tick 3,000. At 33,001 the pulse probe showed dry stone with no root zone and 32,578 mL pending. At 18,000 the cover probe switched from a dry deck to 143 mm below without changing tick or cursor. Irrigation showed 68.7% carrot condition at 72,000. Step, play, pause, replay at 72,061 in a new epoch and replacement with pulse at tick zero passed. The controller’s field socket race checks also passed.
- All ten controlled cases and the 51,840,000-tick basins run passed. Compared with archived W3 outputs, 96 CSVs matched byte for byte, all 24 reports matched on inputs, schedules, event digests, cursors, measurements and balances, and seven paired comparisons passed. Independent sums over 28,517 budget rows closed to zero mL, µL and nutrient units with no capacity flags. Basins finished with 280,812 L of finite water.
- The installed island sample covered 60,000 ticks. The regional weather CSV, 200-event count, 175,451,000 mL admitted rain and final 815,010 L matched W3. A temporary Go test sampled ten island sites every 3,000 ticks and matched the W3 regions, sites, bodies and budget CSV prefixes. The two-year island run remains archived W3 evidence. W3.1 did not repeat that full island run or compare state or checkpoint hashes across protocols.
- `git diff --check bba6ffd..HEAD` passed and `git status -sb` was clean after both documentation commits. Whole-branch review followed this run. No operator data, live inference, merge or publication.

**Local-only evidence for `acb2f73`** — The archived Task 4 report at `.data/w31/reviews/task-4-report.md` records the exact private Chrome, disposable storage and independent comparison commands. The original logs, exit codes and budget row checks are under `.data/w31/task4.myPcnoId/`. The browser captures are under `.data/w31/view/` and simulation outputs under `.data/w31/release.OR0siRgg/`. Git ignores these files. This run used liquid law 3.

**Whole-branch fixes** — World `d830a46` bounds external offers and admits only litres that fit the body and cumulative material ledger before spill. This changes delivery at capacity, so liquid law 4 replaces law 3. Rain stays at law 2. Recovery requires a complete input list, including explicit zeros. Runtime `309f0d6` tests refusal of the prior schedule, incomplete records and unsafe rates before writing. Foundation `c093a66` aligns the `LabReport` fixtures and recovery guide with law 4.

`go test -count=1 ./internal/world -run 'Rain|Input|Kernel|LiquidState|LiquidCore|Checkpoint'` and `go test -count=1 -v ./internal/runtime ./cmd/runtime -run '^Test(W3Production|StartupRefusesIncompatibleSavesBeforeWriting)$'` passed. The 20 startup refusal cases preserved the checkpoint and cursor. `make gen`, `make check-gen`, `go test -count=1 ./tests/contracts`, `pnpm --filter @symbios/contracts typecheck` and `pnpm --filter @symbios/contracts test` passed with 469 TypeScript tests. These focused checks skipped PostgreSQL.

### Final review and verification

**Complete on 12 December 2026 on `codex/w31-foundation`.** The whole-branch review covered `bba6ffd..834ded9`. Independent review of `834ded9..56ff271` confirmed all three findings resolved, including the local evidence references added in `56ff271`. W4 remains separate.

- On the final engine at `309f0d6`, `rtk proxy bash .data/w31/verify-final.sh` passed CI, disposable PostgreSQL, the production web build, private Chrome checks, file recovery and the original overflow reproduction. The former −1 L credit was refused before mutation. The PostgreSQL suite had no skips. A separate `rtk proxy mise exec -- env -u SYMBIOS_DATABASE_URL -u OPENAI_API_KEY -u SYMBIOS_TEST_DATABASE_URL SMOKE_RUNTIME_PORT=18180 SMOKE_MIND_PORT=18190 SMOKE_BREACH_PORT=18181 make ci` passed at `56ff271` after regeneration of the lab fixtures.
- The repeat comparison checked liquid law 3 on W3 and law 4 on W3.1, with all other schedule entries unchanged. All 96 CSVs and 24 event digests matched again. All seven paired comparisons passed. Independently reconstructed water and nutrient budgets balanced across all 28,517 rows. The repeat included two years on basins and 60,000 ticks on the installed island.
- Local-only evidence lives in `.data/w31/final.awDWNZH7/`, `.data/w31/release.SHGfHMs4/`, `.data/w31/ci-56ff271.log` and `.data/w31/reviews/final-fix-report.md`. These scripts and logs are ignored. The commands below reproduce the simulation outputs from a fresh checkout.

### Smoke test after integration

[GitHub Actions on `ea71fba`](https://github.com/Neofox/symbios/actions/runs/48923815185) passed the test and database suites. The restart smoke failed when two observers read the same block revision later than on the development machine. Both read 365 mm at revision 1,704. The test still expected 370 mm throughout the drain.

A delayed local read reproduced the same revision and fingerprint (`b663046b52ad3117`). The pond reaches 370 mm at tick 130. Field exchanges at ticks 3,000, 6,000 and 9,000 lower it to 368, 366 and 365 mm. The updated smoke checks the initial spill on `/blocks` during the walk, verifies the same level in the durable history at the lake breach, then checks both restored observers against the last pond update through their shared block revision. The 120-second deadline and the simulation laws remain unchanged.

### Release commands

From the worktree root with the pinned toolchain, use an empty local PostgreSQL cluster on a private socket. The release run used a temporary cluster and removed it after the tests. Set `pgdir` to the disposable cluster’s socket directory before running these commands.

```sh
unset SYMBIOS_DATABASE_URL SYMBIOS_TEST_DATABASE_URL OPENAI_API_KEY SYMBIOS_STORE_DIR
make ci
GOFLAGS=-v SYMBIOS_TEST_DATABASE_URL="postgres:///postgres?host=${pgdir:?set the disposable socket directory}&sslmode=disable" make db-test
pnpm --filter @symbios/web build
go test -race -count=1 -v ./cmd/worldlab -run '^TestW3FieldSocket(FourIsolatedRuns|Rejections|Replay|TranslatedProbe)$'
go run ./docs/wiki/observe

mkdir -p .data
out="$(mktemp -d .data/w31-release.XXXXXXXX)"
go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" weather -ticks 60000 -sample-every 3000 -csv "$out/weather.csv" -summary "$out/weather.json"
for trial in pulse flood wetland heat materials cover irrigation sites building seams basins
do
  "$out/worldlab" hydrology -case "$trial" -out "$out/$trial"
done
```

For the [private viewer](../../../README.md#private-world-lab), run `worldlab view -case island`, `-case pulse`, `-case cover -arm treatment` and `-case irrigation -arm treatment` in turn. Each connection uses its own experiment. The release comparisons excluded protocol and bundle identities, checkpoint and final state hashes, timing, heap usage and the retired `soilEnabled` flag. Archived W3 measurements are in the [calibration record](2026-12-11-world-3-calibration.md#post-review-release-measurements).
