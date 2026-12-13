# Symbios after the W4 merge · 13 December 2026

**Implementation merged. Ecological acceptance remains open.** The island passed its three Freeze 2 runs. The basin failed all three. The most useful next experiment is to separate seed arrival, successful establishment and later replacement using existing records. Requiring a particular species to win, changing the pass thresholds or continuing to tune on a held climate would undermine what this experiment measures.

The review compared the W4 baseline on local `main` at `2fb013c` with the reviewed code at `81326d2`. Use `git diff 2fb013c..81326d2` to inspect the implementation and tests independently of subsequent documentation updates. The old W3.1 comparison and the Freeze 1 verdict are historical. This report supersedes the review of the unfinished W4 branch.

- The W4 baseline had 1,032 tracked paths, 132 Go test files and 59 TypeScript test files. The review covers the handwritten subsystems, data and control flow between them, generated-code inputs, asset and experiment pipelines, fixtures, CI and operational gaps. Generated outputs and assets are checked against their sources. Package coverage below measures exercised code, not correctness of every generated record or visual result.
- I compared all 17 commits since the previous review base `c53fb2d` with the earlier fixes. I carried forward 27 independent commits, reapplied the Mind changes against the merged product selection and retained W4's own owner nutrient, landing, opening and restore checks. The earlier review branch is separate. Do not apply both sets of commits.
- Preserve the [architecture](../architecture.md), [world-first order](../superpowers/plans/2026-12-10-world-first.md) and [ADR 0015](../adr/0015-vegetation.md). Go steps the world. The observer renders it. The mind may propose actions. A voxel's physical role, available materials, shelter, light and competition should determine what agents can do. No new ecology constants, directed behavior, wire format, dependency, irreversible save migration or global background service was introduced. W4 still pairs protocol 6.0.0, checkpoint 11 and block format 2. Keep older worlds with the matching binary and bundle.

## Prioritized plan

| Priority and owner | Decision | Evidence to close |
| --- | --- | --- |
| P0 · persistence and runtime | Integrate the writer fencing, journal, cancellation, checkpoint and shared restore fixes together. Treat a damaged history or an uncertain commit as a stop condition. | Lost writer cannot commit after another takes over. Damaged journals preserve backups. Run the shared store suite, concurrent restores and a mid-drain restart. These checks are covered here. A host power-loss drill is separate. |
| P0 · W4 science | Retain the open gate and both failures. Keep the remaining unused climates untouched. A third freeze would require its own agreed design and independent review. | Both landscapes, their repeats and held runs must satisfy the same preregistered criteria. Trace any proposed change from a measurable mechanism through survival and competition. Avoid a second implementation of vegetation for the Lab. |
| P1 · foundation and Mind | Resolve the two contract inconsistencies below before long-lived model selection or configurable high-range perception. Preserve synthetic pricing and mock inference. | Version producer and consumers together. Exercise 6, 7 and 15 digit IDs, canonical zeros, high-range water counts, strict draft generation and real Go observation validation. Capture the exact reservation price basis before paid scheduling. |
| P1 · runtime and store | Keep the current checkpoint policy while measuring sustained storage cost. | Extend the matched cadence comparison below to multi-day runs on the intended host. Record actual filesystem and PostgreSQL writes, p99 tick time, replay time, retained log growth and time to the last durable event after a crash. |
| P1 · observer | Exercise end-to-end convergence across both HTTP and stream recovery. | Combine an outdated entity snapshot with a valid block export, overflow during a multipart edit and a changed epoch. Require a matching view or a visible recoverable failure. Measure concurrent Lab seeks, browser memory and GPU resource disposal. |
| P2 · world and rendering | Target remaining measured hot paths before introducing caches or new workers. | Profile larger recruitment and retirement bursts, join fan-out, route exhaustion, projection and mesh churn. Any batch change must preserve numeric ordering, grants, events, state hashes and block fingerprints. |
| P2 · platform | Close coverage gaps as the corresponding surfaces become active. | Prioritize generator goldens, real backup restore drills and targeted race CI. Schedule cognition, long-term memory and device inputs by the roadmap. Never fabricate synthetic success for missing adapters. |

## What the merged evidence actually establishes

The [release decision](../superpowers/plans/2026-12-12-world-4-vegetation.md#release-decision), [Freeze 2 calibration](../superpowers/plans/2026-12-12-world-4-calibration.md#freeze-2-basins) and [diagnostic index](../superpowers/evidence/2026-12-13-w4-basins.csv) distinguish completion from ecological success. `LabReport.passed` and a balanced simulation alone cannot establish succession. The independent comparisons in `cmd/worldlab/vegetation_verify_gates.go` consume histories, checkpoints and receipts.

Freeze 2 uses 132 openings for 20261208 and two for 20261220. Repeating the first run on each landscape gives 136 arms. The 130 control arms and all three island runs satisfy the comparison checks, giving **133/136**. A repeat tests reproducibility. It does not add an independent climate. File contents matched in both first/repeat pairs after excluding only throughput in the reports. Both input manifests reproduced byte for byte after the changes. All 11 independently recomputed daily tables matched the originals byte for byte, covering 90,177 data rows.

| Landscape and weather | Five pioneer majority days end | Ten days of tree cover end | Five later tree majority days end | Species established across both years | Species sustaining biomass share | Peak gap faces under new trees |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Island 20261208, first and repeat | 11 | 74 | 85 | 7 | 4 | 59 |
| Island 20261220 | 11 | 43 | 46 | 7 | 5 | 60 |
| Basins 20261208, first and repeat | 13 | absent | absent | 1 | 3 | 0 |
| Basins 20261220 | 14 | 68 | 80 | 1 | 2 | 26 |

The local test is a 64-face gap. Recruitment deadlines are 30 days for a pioneer and 90 for a tree. Cover requires at least 16 faces and a contribution from a new tree for ten days by day 150. A majority is strictly above half of the gap's plant mass. The whole landscape separately needs two species with generation overlap and at least three established offspring at both day 120 and day 180. Two species must each hold at least 5% of biomass for at least 30 days of year three.

- **Repeated basin.** Matching release destinations in `causes.csv` to the exact XYZ gap supports in `inputs.json` gives 91 shrub seeds and a single birch seed. The birch arrived on day 75.16 at (8, 7, 2). No tree germinated there or elsewhere in the gap. Sixteen shrubs germinated. Only shrub passed the whole-landscape establishment condition, with 13 and 21 established offspring at the two year ends.
- **Held basin.** The gap received 71 shrub, three birch and one pine seed. Two birches germinated, around days 29 and 143. The death record for the first cites nutrients around day 91. The gap satisfied succession. Only shrub sustained establishment across the landscape, with 17 and 18 offspring. Counting mature survivors or a temporary biomass share as successful replacement would miss this failure.
- **Interpretation.** The first climate shows very low tree seed delivery at this opening. The second shows that a local transition is compatible with poor global replacement. Neither observation by itself identifies a faulty biological rule. Compare release opportunities, viable destinations, germination, time to establishment and cause-specific mortality by species and climate before changing parameters. Preserve independent evidence and deterministic laws.

### Overlapping failures in the 25 diagnostic runs

The five stand designs reuse five known climates. They are diagnostics, with no claim of generalization. Every run reached 77,760,000 ticks. Eight passed. Fifteen first reported succession failure and two first reported establishment failure. Looking beyond the first failure reveals **nine** establishment misses, seven masked by succession. Every diagnostic met the biomass-share count.

| Opening | Passes / 5 | Missing pioneer majority | Missing later tree majority | Missing or late cover | Insufficient establishment |
| --- | ---: | ---: | ---: | ---: | ---: |
| Valley 950 | 1 | 1 | 3 | 0 | 3 |
| Valley 825 | 1 | 1 | 4 | 0 | 4 |
| Upland strips | 0 | 1 | 5 | 5 | 1 |
| Forest edge | 3 | 1 | 1 | 0 | 1 |
| Opening light | 3 | 1 | 2 | 1 | 0 |

Counts overlap. To reproduce, join each index row to the daily file by `dailyCSV_SHA256`. Select `global` for days 0–180. Find the first days with `pioneerDays >= 5`, `canopyDays >= 10` and `treeDays >= 5`. For each species require `overlapGlobal` at day 180 and the minimum of `establishedGlobal` at days 120 and 180 to be at least three. Separately count `globalShareDays >= 30` at day 180. Count missing windows and late canopy independently. The verifier now returns both gap and landscape failures in one invocation.

I verified the diagnostic ZIP's 189 entries and both index files against the local archives, including all 3,948 basin and 987 admission hashes. The committed CSV and zipped CSV matched. All 25 rows matched the setup, inputs, seed, run digest, duration, final state and event hashes, daily table digest, final population, richness and fresh gap coverage. The ZIP SHA-256 was `e4df906049f44c1baac3abe6b17b1b1de0ab772716e4bc81db95042cc419662f`. Verifying saved trials does not rerun the random experiments. No new weather seed was sampled.

## Implemented protections

| Boundary | Failure and correction | Regression evidence |
| --- | --- | --- |
| PostgreSQL `WriterLock.OpenWorldLog` | A session could die and a replacement take the lock while the old runtime continued writing through a pooled connection. Transactions now use the dedicated locking session. A lost acknowledgement still forces restart. Pool reads remain available, even on a pool of size one. Budget for one dedicated writer connection in addition to the pool. | `TestLostWriterSessionCannotCommit` failed before the fix. The lost-writer test also passed 80 consecutive repetitions here. |
| Journal and log protocol | A valid JSON line missing required commit fields could trigger deletion of a valid checkpoint during cleanup. Startup could recreate a missing journal and sweep retained checkpoints. Validate required fields and commit positions before cleanup. Refuse missing journals with retained files and empty or torn journals with multiple unreferenced checkpoints. A sole orphan beside an empty journal remains ambiguous and follows the first-commit crash rule. Continue to support torn final writes and real checkpoint-only ticks. | `TestMissingJournalPreservesCheckpoints`, `TestCorruptJournalRefusesToOpen` and common `CommitPosition` cases. All stores reject mismatched event ticks, world IDs, sequence gaps, empty writes and wrong checkpoint ticks/cursors. Memory also rejects cross-world command overwrites. |
| Restore and simulation | Two restores could race on the first lazy volume fingerprint. Compute it before publishing the bundle. Require saved clock, identity, entity and command metadata, cursor and liquid working lists. Reject nonrepresentable simulation times, nonfinite scale and forbidden imports including raw-string spellings. | The initial shared restore race was reproduced in the earlier audit and is covered by a focused race test here. Missing/null field mutations and deterministic restore tests preserve existing valid checkpoint bytes. The import tests constrain direct RNG use to the checkpointed wrapper. |
| Tick progress | A cold dedupe read could hold the world mutex indefinitely with a background context. Bound the lookup by the configured commit timeout while retaining caller cancellation. Check cancellation between replay events and steps. | `TestStalledLookupLeavesRuntimeRunning` and replay cancellation. A failed lookup admits nothing. A direct caller can still tick. A script hook can return the read error and stop its run. Failed durable commits remain fatal. File system sync calls cannot be cancelled by Go contexts. |
| Observer | HTTP stalls after headers, a socket that never opened or never supplied a baseline, foreign worlds, discontinuous backfill and stale same-epoch revisions could stall or rewind the view. Bound reads and recovery, verify identity and positions and preserve epoch resets. Allow exactly one hello before data. Allow one overdue pump for a hidden tab to drain a queued snapshot. | Five new handshake and stale snapshot failures went green. All 41 socket tests passed alongside real Chrome checks. The API ordering test now verifies interleaved heartbeats against the last written snapshot or delta without treating a pending event as published state. |
| Lab | Bound each viewer's rolling lineage to the latest 256 rows, including resume batches. Retain the complete trace on the server. Bound initial downloads and individual chart pages. Require a shaded observation in the shade comparison. | `TestLineageWindowKeepsOnlyTheDisplayedTail`, stalled-body tests, live playback and recorded evidence checks. |
| W4 proof | Integrated with main's per-owner nutrient and flight checks. Compare actor, simulation clock, checkpoint sequence window, issuer and inventory totals with the pinned commands and initial roster. Screen sky access for the crown source and receiver. Report independent forest failures and continue all comparison groups after passing the freeze and repeat checks. | A rehashed receipt for another actor, time zero, below or above its cursor window passed before the guard. All four are now rejected. The roofed-source test also failed before the fix. `--csv-dir` produces independent daily tables in a new directory without rewriting originals. |
| W4 world and Lab | Check full rotated stem overlap on insertion as at opening and restore. Enumerate the bounded legal release disk in the site selector. A longer clipped trajectory can reach a face even when the direct diagonal hits a corner. | Previously an accepted insertion could make the next checkpoint unloadable. The new flight fixture separates radius 2 and 3 without advancing randomness. The change is limited to site eligibility. |
| Scenery and navigation | Use the same static blocker predicate for construction, removal and restore. A species-bound prop uses the dynamic stem mask. Retiring it needlessly copied and refreshed the static navigation index. | Tests cover an adopted tree, clone and restore isolation, overlapping nonplant blockers and straddling chunks. Performance and parity are below. |
| Mind and usage | Preserve W4 product choice. Reject absent, depleted or entity-only gather targets and compare canonical numeric scenery IDs. Preserve Unicode, handle incomplete counts as unreported, suppress provider exception details and reject oversized responses. Check JSON type, UTF-8 and response headers. | Mock provider, malformed media, Unicode, inventory, deterministic tie and Go harvesting tests. Verified prices still require an operator. Unknown capability effects and approval policies fail closed. |
| Ledger | Bound grant rates and token subsets including expensive cached input. Preserve conservative timeout charges and separate daily settlement from holds. A late zero-attempt report now releases an expired hold under ADR 0007. | Both stores initially retained 2,400 µ$ on the synthetic late fallback. The shared test now verifies zero after two reports and ensures an already settled call is unaffected. The ADR ceiling formula now includes cached reads. |
| Budget calendar | A skipped local midnight in Santiago made pacing repeat the same date forever. Advance by civil dates independent of UTC offset and use the start of the local day. | The earlier audit timed out on the September 2026 case. Both sides of the transition now pass. Default UTC policy is unchanged. |
| Build | Vite copies the whole public asset tree. A deleted source could leave a served GLB or world export undetected. Full checks now reject these leftovers, leaving partial asset builds alone. CI also checks fixtures and bundles the viewer. | The earlier audit exercised two orphan files. All 62 files matched in the fresh integrated check. |
| Contract generator | An object union variant without properties could panic during lint. Go types also lost nullability on nested elements and nullable slices. Return a diagnostic for bad branches and preserve the distinction between an empty array and null in strict types. | The earlier audit reproduced the panic. Type-mapping tests compare Go with TypeScript. All 76 generated files remain unchanged. |

## Subsystems, architectural boundaries and gaps

The percentages are Go statement coverage with the isolated PostgreSQL cluster. The timed island export gate ran separately. The profile is 77.7% overall including generated and helper code. A package-local zero may mask exercise by another package. For example, the Lab drives world measurement functions. TypeScript figures count passing tests. For code carried from the previous review, historical reproductions are identified separately from the integrated checks. Current dependencies are pinned in `go.mod`, `mise.toml` and the pnpm workspace. TS 7.0.2, Vitest 5.1.2 and Playwright Core 1.65.2 support the shared test pipeline.

| Subsystem | Dependency and design assessment | Remaining risk and useful test |
| --- | --- | --- |
| `contracts/v1`, `generated/go`, `packages/contracts`, `tests/contracts` | JSON Schema is the cross-process authority. Go uses jsonschema/v6 6.0.3 and json/v2, TS uses Ajv 8.20.0. Shared vectors, OpenAPI checks and typed fixtures catch drift. 35 schema files, 304 generated contracts, 491 TS tests. | `decision-draft.schema.json` admits only six-digit scenery IDs. `common.schema.json` permits 7–15 significant digits after 999999. `scn_1000000` and `scn_999999999999999` can reach the world but cannot be returned by strict model selection. Test the rollover, leading zeros and upper bound across all consumers. Avoid a handwritten exception. |
| `tools/contractgen` · 34.9% | The restricted schema dialect and deterministic emission are useful. Lint tests cover more than the emitters. Generation and actual generated fixtures also run outside the package tests. | Add paired small Go/TS emission goldens for optional/empty/nullable values, unions, field tags and names. Test malformed references without introducing a second schema registry. |
| `internal/blocks` · 96.4%, TS block codec | Sparse serialized chunks, explicit materials, wet masks, volume indexes and fingerprints give a shared terrain authority. Go and TS duplicate codec logic by necessity. | Guard against volume-sized temporary buffers and synchronous flood work in `packages/contracts/src/blocks.ts`. New Go tests cover `ValidatePlantEdits` at parts 0, 1023 and 1024, size 64/65, unsorted, duplicate and overlapping edits. Keep adversarial vector parity in both languages. |
| `internal/world` · 90.9%, `worlds/island` and `worlds/fieldlab` | Fixed-step ordered kernel, versioned schedules, explicit inputs, checkpointed PCG, copy-on-write state, canonical IDs and generated contracts. Block data is the only terrain. Restore verifies identity and schedule. Same binary and architecture are the documented replay boundary. | The kernel, action lifecycle, water indexes and plant internals share a large mutable `State`. Keep these together while invariants cross them. When changing state, test clone isolation, hash, restore, version refusal and event order together. Do a separate arm64/amd64 differential run before promising portable replay. |
| Navigation, actions, inventory, growth, perception | `blocknav.go`, `walk_path.go`, movement and edits use the same collision model. The command book owns lifecycle and replay. Harvest and craft use canonical stack totals. | `world-manifest.schema.json` permits 200 m vision. An earlier probe of this unchanged island at 200 m produced **97,136** top cells for the sea in `water_observe.go`. `observation.schema.json` caps `cellsInRange` at **5,329**. The shipped 18 m fits a 73 × 73 window. Align the manifest and generated projection contract before enabling larger worlds. Never silently clip a true count. Add high-range and multi-level vision fixtures. |
| Weather, light, soil, rain, springs, runoff and liquid flow | `celestial.go`, `weather.go`, `field*`, `soil*`, `groundwater.go`, `runoff.go` and `liquid*` form a multi-rate budgeted system. Spatial pages and dirty queues localize normal edits. Connectivity changes, merges, splits and spills have much worse tails. | The local world tests never enter `reassignPoolRain`. Exercise a capped pool with excess rain, merge or remove its receiver and restore before the next writer pass. Include carry, fractional water, nutrients and surface/ground totals in comparisons. Keep long-run conservation and local-edit work counters alongside throughput. |
| W4 succession, roots, canopy, dispersal, adopted props and public batches | A plant owns a supporting face. Keep private cohort, crop and nutrient state out of public deltas. `vegetation.go`, `plants.go` and `scenery.go` still copy overlays and shift slices during many retirements. Static navigation rebuilds are now avoided for adopted plants. `observe.go` scans candidate recruits and sorts per observer. | Extend the synchronized retirement results to large recruitment bursts before batching updates. If warranted, compact in stable numeric order once and invalidate affected navigation once. Test high-water IDs, an adopted prop and recruit sharing a column at different heights, abandoned partial batches and simultaneous removals and additions. Named entity harvest is scheduled later. |
| `internal/runtime` · 86.7%, `cmd/runtime` · 54.5% | One tick mutex protects staging, log positions and publication. Persistence precedes visible state. A new epoch follows restore. `worlddata.go` and `bundle.go` repeat some decoding and validation on boot. The script driver is explicit input. | Synchronous checkpoint creation and I/O hold the tick lock. The timeout bounds the store call, excluding marshalling and file sync. Test shutdown during a slow lookup, failed replay and an already queued observer join. Keep durable-before-visible ordering. Avoid background checkpoint writers until measured latency justifies a new recovery protocol. |
| `internal/store` · 80.7%, `internal/store/filelog` · 85.5%, memory | pgx/v5 5.13.0, transaction per commit, advisory writer ownership, ordered tail reads and separate migrations. File mode is useful for disposable runs. Memory is volatile. | File open and RAM scale with all journal history, even though only three checkpoints are retained. Plan rollover only if long-lived file deployments are required. Keep one log per dedicated writer session. The unguarded PostgreSQL constructor for isolated tests should move behind a test helper if more callers appear. Test multi-day restart and interrupted backup/restore. |
| `internal/api` · 85.2%, `internal/runtime/stream.go` | coder/websocket 1.8.16, HTTP event paging, bounded queues, origin checks and aligned heartbeats. Stream serialization is shared across subscribers. Projection comparison includes deep per-entity work. | The server queue of 1,280 frames fits a maximum 1,024-part edit. A browser queue of 600 can require full recovery under burst load. Forced overflow recovery is tested. Exercise a slow actual browser under a maximum batch and measure join latency and memory before changing either limit. |
| `apps/web/src/observer.ts`, `scene/stream` and `scene/blocks` | Epoch, revision, event cursor and block fingerprint serve different purposes. Preserve the separate trackers. Reconnect must combine an exact export and replay, with no mixing across epochs. | `blocks/sync.ts` may keep reloading blocks if named plant entities themselves are stale. Add a combined stale-snapshot and valid-export case. Exercise partial transfers, reconnect while a mesh job runs and a latest snapshot older than the current revision. |
| `apps/web/src/scene/render`, `voxel`, `pipeline`, `dev`, `assets` | Direct Three.js 0.187.0 and Vite 8.4.1, without a second scene framework. The heightfield is an authoring input. Atlas, GLB, terrain, crown and water rendering all derive from baked assets or validated observations. 561 web tests overall. | `mesher.ts` re-sorts dirty chunks. `terrain-lod.ts` allocates vectors. `vegetation.ts` rebuilds appearance batches. Check allocation and retained GPU timer queries across repeated resets. Live picking prefers entities before vegetation, which can select an occluded target. Compare hit distances with Lab. Verify keyboard focus through the HUD, where Tab also controls the scene. No visual redesign or key remapping here. |
| `cmd/worldlab` · 80.8%, runtime Lab, charts, proof scripts | Reuses the Go kernel and checkpoint validator. Pinned arms, opening digests, cause tables, comparison checkpoints and separate loopback transport are the right boundary. The verifier partly reconstructs world accounting for independent comparison. | Keep the proof logic independent but add tamper tests for each new derived column. Verified digests cannot substitute for conservation and order checks. Browser slot tests cover admission of four and refusal of a fifth. They do not prove four simultaneous full checkpoint loads. Exercise concurrent restores with four requests, cancelled seeks and capped memory. |
| `apps/mind` · 63 tests | Only `openai/client.ts` reaches the SDK (7.71.0). Mocked Responses client, strict draft conversion and deterministic rule fallback operate outside the tick. Go validates and decides. | The fallback's distance to a pivot can disagree with Go reach to a bounding box. Test a large rotated prop near its edge. Keep the mind advisory. Scheduling, private memory, journals and long-term goals are future stages, as are several observer/admin panels in the Genesis document. |
| `internal/budget` · 92.2% | Integer microdollars, pricing verification, period/day policy and the two ledger adapters have shared tests. Unreported usage stays conservatively charged. | Equal reservation ceilings do not prove equal rates when a price table changes on restart. Persist or identify the exact rate snapshot before paid scheduling. Exercise exchange of equal-ceiling rates, unusual reset hours and settlement racing expiry. |
| `internal/capabilities` · 100.0%, `internal/telemetry` | Policy checks exist. A registry and executable adapters are separate future work. Telemetry defines interfaces only, with synthetic status. | MQTT, firmware, device ingest, mapping, freshness, quotas, approval execution and physical interaction remain outside this milestone. Add deterministic stale-reading decay and replay tests before any real inputs. Full policy function coverage says nothing about unimplemented adapters. |
| `infra`, `.github`, Makefile, `scripts`, `tools/smokecheck`, wiki | Pinned Go, Node and pnpm, local PostgreSQL fixture, lockfile installation, schema and asset drift, tests and a disposable multi-process smoke. Wiki builds with VitePress 1.6.4 via pnpm dlx. | No continuous host soak, restore drill or hardware performance gate in CI. Keep GPU and long ecology experiments independent from routine PR jobs. Add a targeted race job if its wall time fits the runner. An operator deployment, a seven-day unattended world and physical power-loss survival are unverified. |

## Performance and decisions

The [97 benchmark samples](2026-12-13-benchmarks.csv) include all 37 existing cases on merged main, 42 on the candidate `81326d2`, six 1,199-tick cadence runs and 12 paired checks. This is an Apple M2 Pro with ten logical CPUs. Local file and PostgreSQL writes used the disposable test stores. Background load varied during the sweeps, including archive verification. The short samples locate costs. Use repeated measurements to make decisions.

| Operation | Merged main | Reviewed W4 | Interpretation |
| --- | ---: | ---: | --- |
| Full block download, 20 iterations × 3, median | 43.57 ms | 43.85 ms | About 44.6 MB allocated per join and 140 kB compressed on the candidate. Measure parallel joins and heap peaks before caching by revision. |
| PostgreSQL read of 1,000 events, same paired method | 18.77 ms | 18.36 ms | About 18.4 MB and 364k allocations per page. The benchmark named `WorldLogCommit/after1000` times reads. |
| Spawn observation, 500 ms sweep | 279 µs | 297 µs | Test a range of populations and observer counts. |
| Route to the oak | 146 µs | 159 µs | 263 kB per operation. |
| Exhaust the connected spawn region | 8.82 ms | 9.12 ms | 4.36 MB per operation. Exercise several simultaneous impossible destinations. |
| Idle tick, no retained commands, no checkpoint | 6.12 µs | 6.80 µs | Staging still allocates 49,489 bytes per tick. |
| Idle tick including one checkpoint in ten, same command book | 2.22 ms | 2.29 ms | Mean across ticks in the idle benchmark. The file-backed tail is measured below. |

The short sweep initially suggested a slowdown on 1,000-event reads (15.29 to 19.47 ms). The interleaved 20-iteration checks did not confirm it. The two join medians also differ by less than 1%. There is no basis here for a broad speedup claim. The most useful demonstrated allocation reduction concerns adopted plants.

### Synchronized plant retirement

For each row, clone the installed island with 1,236 plants and run one vegetation pass after forcing the given number of adopted plants to finish withering. Setup and unrelated systems are excluded. Compare the same harness before and after the shared static blocker predicate, alternating three 20-iteration samples per version. Byte totals are medians in decimal MB. Timings were taken under concurrent load and are directional.

| Retired together | MB before | MB after | ms before | ms after |
| ---: | ---: | ---: | ---: | ---: |
| 0 | 2.52 | 2.52 | 3.65 | 2.55 |
| 64 | 5.67 | 2.60 | 7.19 | 3.49 |
| 256 | 20.07 | 3.34 | 15.86 | 5.32 |
| 1,024 | 89.54 | 20.04 | 47.79 | 17.43 |

At 1,024 retirements the change saved **77.6% of allocated bytes**, with 10,791 allocations falling to 6,479. A separate temporary parity probe matched state hashes, block fingerprints, checkpoint SHA-256 and ordered event SHA-256 across all four populations. The original and optimized passes both met plant accounting and full navigation rebuild checks. This synthetic case says little about the frequency of synchronized losses. The remaining repeated scenery overlay copies warrant profiling before introducing a batch API.

### File checkpoint work and restore

The former 600-tick benchmark removed the creature. The added comparison keeps it and uses exactly the default benchmark's world and production schedule. Each of three runs took 1,199 ticks to leave a 9 or 599 tick tail. A pause event at the end, outside the timed loop, gives both runs a durable final tick. Reopening the store and replaying must reproduce the uninterrupted state hash. Medians are shown below.

| Metric | Every 10 ticks | Every 600 ticks |
| --- | ---: | ---: |
| Periodic checkpoints, excluding cold start | 119 | 1 |
| Periodic state payload | 1,041,869,830 B | 8,755,209 B |
| Mean checkpoint tick | 34.61 ms | 30.89 ms |
| p99 tick | 37.31 ms | 0.019 ms |
| Maximum tick, median over runs | 42.87 ms | 30.89 ms |
| File open plus restore, bundle already loaded | 380.08 ms | 378.03 ms |
| Peak backlog at a 100 ms step | 0 ms | 0 ms |

The longer interval's p99 excludes its one checkpoint. Payload measures serialization, excluding the initial save, filesystem overhead, journal, WAL and device amplification. The test stops just before another write. At a constant 8.76 MB and 10 Hz over a full day, the two cadences imply approximately 756 GB and 12.6 GB of serialized payload. Keeping three checkpoints bounds retained snapshots, without bounding writes or the journal. At the longer interval, a crash can roll back up to 599 quiet ticks since the last durable record. A real edit-heavy run also has a more expensive replay. Keep the default while measuring actual I/O and recovery on the intended host.

### Viewer measurements

- The production Vite build emitted 632.78 kB for Three and 634.94 kB for the application, compressed to 158.37 and 169.07 kB. In fresh Chrome contexts the three live readiness times were 1,151, 1,105 and 1,124 ms. The recorded day took 1,018, 958 and 1,013 ms. Median longest tasks were 62 and 60 ms. Peak JS heap was about 125 and 122 MiB. Profile the initial synchronous parse, validation and scene setup before splitting the renderer further.
- At 1,600 × 900 CSS pixels and DPR 2, the island view drew 1.98 million triangles in 210 calls. The close-up drew 157,056 in 110. Both measured an 8.3 ms median and 9.3 ms p95 frame interval. The p99 was 16.9 and 17.5 ms. The measured GPU p95 was 5.57 and 4.70 ms. These are two local views on Apple Metal, with other work in progress. They do not measure low-end devices or sustained thermal load.
- The production harness exercised revision gaps, epoch changes, walking, dropped connections, edits, live joins and a forced stall. It observed 532 requests, zero route violations and zero page errors. The deliberate 0.5 m offset was detected. The live stale banner appeared after 5,084 ms and recovery succeeded.
- Chrome against the recorded seeded lineage verified eight visits, including fruit at tick 5,640,000, offspring at 6,954,000 and an empty original bed at 7,800,000. Four visits on the shade arm included real attenuation from 48.7% to 22.4%. Both runs also exercised stepping, reconnect, mobile inspection, chart scrolling and private-data separation on a separate live runtime. On the 390 px viewport the Before/After light value wraps tightly. Check larger text and translations before adding metrics to this panel.

## Verification record

- The full local CI sequence passed twice, most recently on `81326d2`, including format, vet, generation drift, block vectors, the separate 150 ms export gate, Go tests with PostgreSQL, three type checks, **1,115** TypeScript tests (491 contracts, 63 Mind, 561 web) and the mock and rule-based smoke. The export measured 78.11 ms and 74.02 ms best of three. All 76 generated files matched 304 contracts. `go mod verify` passed. The smoke kills and restarts only its disposable breach process, exercises durable block edits and vegetation replay, late join and public/private separation.
- `make db-test` passed **126 top-level tests** across the requested packages, zero skips. This count includes ordinary tests in those packages. Both mid-drain restarts resumed tick 1,455 from 1,362 with a 19-event tail. File restore measured 1.17 s and PostgreSQL 1.34 s under load. Physical power-loss survival remains untested.
- The independent uncached coverage run passed. The separate island timing gate was intentionally omitted only from coverage and race instrumentation. Targeted race runs covered W4, shared bundle restore, replay, WebSockets, deadline and duplicate handling, blocks, contracts, stores, budget, capabilities and the generator. The combined instrumented run hit the two-minute client deadline in `TestW3FieldSocketInstalledNatural` while other jobs ran. The same test alone passed in 78.954 s with no timeout changes. No data race was reported. The filtered verifier race command selected no cases in `tests/contracts`, so the subsequent unfiltered package race run covered it.
- 62 runtime assets matched, 2,393 fixture messages validated, 301 block summaries matched the export and 1,617 positions matched their supports. The production viewer and wiki built. VitePress warned of large chunks and pnpm listed an unapproved esbuild build script. No extra approval or dependency changes were made.
- I did not run live inference, an unattended host soak, destructive hardware tests, cross-platform replay, or new multiyear ecological trials. No replacement freeze or third validation set was authorized by the project decision. The work preserves the old histories, unused weather seeds and price configuration.

### Reproduction

Run from a dedicated checkout at `81326d2` for the integrated code. The tools here were Go 1.27.4, Node 26.14.0, pnpm 12.27.0 and PostgreSQL 18.7 on darwin/arm64. `T` is a fresh temporary directory, and `E` refers to the existing W4 evidence root in the W4 worktree. Keep that archive read-only. The published CSV is in Git, the large histories are local. Set the database URL only for the coverage, Go, CI and database commands that need it. The private instance listened only on a Unix socket.

```sh
mise trust && mise install && mise exec -- pnpm install --frozen-lockfile
eval "$(mise env -s bash)"
unset OPENAI_API_KEY SYMBIOS_DATABASE_URL SYMBIOS_TEST_DATABASE_URL
export PATH=/opt/homebrew/opt/postgresql@18/bin:$PATH
initdb --no-locale -E UTF8 -D "$T/pg" -A trust
pg_ctl -D "$T/pg" -l "$T/pg.log" -o "-k $T -p 55673 -c listen_addresses='' -c wal_sync_method=fsync_writethrough" start
createdb -h "$T" -p 55673 secondary
createdb -h "$T" -p 55673 coverage
export SYMBIOS_TEST_DATABASE_URL="postgres://localhost:55673/postgres?host=$T&sslmode=disable"
go mod verify
VITEST_MAX_WORKERS=2 SMOKE_RUNTIME_PORT=29480 SMOKE_BREACH_PORT=29481 SMOKE_MIND_PORT=29490 SMOKE_VEGETATION_PORT=29482 make ci
GOFLAGS=-v make db-test
SYMBIOS_TEST_DATABASE_URL="postgres://localhost:55673/coverage?host=$T&sslmode=disable" go test -p 2 -count=1 -coverprofile="$T/head.cover" -timeout=20m -skip '^TestIslandExportAgrees$' ./...
go tool cover -func="$T/head.cover"
pnpm --filter @symbios/web assets:check
pnpm --filter @symbios/web fixtures:check
pnpm --filter @symbios/web build
sh docs/wiki/run.sh build
```

Focused reruns and measurements, including the timeout and its isolated rerun. The two full benchmark sweeps used the same 500 ms command in the same checkout, once before applying changes and once at the integrated code revision. The 1,199-tick benchmark leaves the longest possible replay tail for each cadence.

```sh
go test -count=1 ./cmd/worldlab -run '^TestW4VerificationActionTransitions$'
go test -count=1 ./cmd/worldlab -run '^TestW4Verification(RoofedCrown|CoveredFaces|ActionTransitions)$'
go test -count=1 ./cmd/worldlab -run '^TestW4Verification(IndependentForestFailures|Sustained)$'
go test -count=1 ./internal/world -run '^TestW4LabSeedReachClippedFlight$'
go test -count=1 -run 'StoreConformance' ./internal/budget ./internal/store
go test -count=80 ./internal/store -run '^TestLostWriterSessionCannotCommit$'
go test -race -count=1 ./internal/budget/... ./internal/store/... ./internal/capabilities ./tools/contractgen
go test -race -count=1 ./internal/blocks -run W4
go test -race -count=1 -timeout=20m -skip '^TestIslandExportAgrees$' ./internal/blocks ./tests/contracts ./cmd/worldlab -run 'TestW4Verification|TestBlock|TestContract|TestW4PlantEdit'
go test -race -count=1 -timeout=20m -skip '^TestIslandExportAgrees$' ./internal/blocks ./tests/contracts
SYMBIOS_TEST_DATABASE_URL="postgres://localhost:55673/secondary?host=$T&sslmode=disable" go test -race -count=1 -timeout=30m ./internal/api ./internal/runtime ./cmd/runtime ./cmd/worldlab -run 'W4|W3FieldSocket|CheckpointRestoreShares|StalledLookup|LineageWindow|Stream|Replay|Socket|Dedupe'
go test -race -count=1 ./cmd/worldlab -run '^TestW3FieldSocketInstalledNatural$'
go test -race -count=1 -timeout=30m ./internal/world ./internal/store/filelog -run 'W4|CheckpointRestoreShares|Insert|ClearOverlapping|ClearRebuilds|EmptyOrTornJournal|FirstCommitOrphan'
go test -run '^$' -bench 'BenchmarkW[34]CatchmentStaged' -benchtime=12x ./internal/runtime
go test -run '^$' -bench . -benchmem -benchtime=500ms -p 1 ./...
go test -count=3 -run '^$' -bench '^(BenchmarkW3CatchmentStagedDefault|BenchmarkW4CatchmentStaged600)$' -benchmem -benchtime=1199x ./internal/runtime
```

For the paired check I built test binaries from a detached `2fb013c` and the candidate. I ran the following for `kind=main` and `kind=head` from the corresponding checkout, ordering the timed pairs main, head, head, main, main, head.

```sh
go test -c -o "$T/api-$kind" ./internal/api
go test -c -o "$T/store-$kind" ./internal/store
(cd internal/api && "$T/api-$kind" -test.run '^$' -test.bench '^BenchmarkBlocksFullDownload$' -test.benchtime=20x -test.benchmem)
(cd internal/store && "$T/store-$kind" -test.run '^$' -test.bench '^BenchmarkWorldLogCommit$/^after1000$' -test.benchtime=20x -test.benchmem)
pg_ctl -D "$T/pg" -m fast stop
```

The retirement comparison is separate from the CSV. Use `go test ./internal/world -run '^$' -bench '^BenchmarkW4AdoptedRetirement$' -benchmem -benchtime=5x -count=3` for the quick check. For the medians, the world review used binaries from `go test -c` with the same benchmark harness and a Go overlay for the earlier `scenery.go`, alternating three runs per binary with `-test.run '^$' -test.bench '^BenchmarkW4AdoptedRetirement$' -test.benchmem -test.benchtime=20x -test.count=1`. The only implementation difference for this comparison is the static blocker predicate in `1db9067`.

### Archive and browser checks

```sh
shasum -a 256 "$E/w4/W4-basin-results.zip" docs/superpowers/evidence/2026-12-13-w4-basins.csv
mkdir "$T/freeze"
bash scripts/verify-vegetation.sh --freeze "$T/freeze"
cmp "$T/freeze/20261208.sha256" "$E/w4.qoaHfaou/20261208.sha256"
cmp "$T/freeze/20261220.sha256" "$E/w4.qoaHfaou/20261220.sha256"
mkdir "$T/freeze-check"
bash scripts/verify-vegetation.sh --freeze "$T/freeze-check"
diff -r "$T/freeze" "$T/freeze-check"
bash -n scripts/verify-vegetation.sh
bash scripts/verify-vegetation.sh --csv-dir "$T/daily" "$E/w4.qoaHfaou"
```

That last command **must exit 1 on this archive**. It still refuses malformed opening or repeat evidence up front. The original `bash scripts/verify-vegetation.sh "$E/w4.qoaHfaou"` at merged main stopped at the first failing basin. The expanded wrapper ran after the action and crown guards. I also built `go build -o "$T/worldlab-final" ./cmd/worldlab` at the final gate implementation and ran `"$T/worldlab-final" verify-vegetation -out "$folder" -csv "$T/final/$name.csv"` per group, two at a time, checking exit codes, error classes and byte equality with each original table. This separate run includes clipped site selection, static occupancy and combined failure reporting. Neither verifier executes an archived binary. Negative checks refused a modified commitment before creating its output directory and refused to overwrite an existing freeze.

The Chrome checks used the installed browser and the repository's Playwright scripts. Local process commands are grouped by server. Each Lab check used its own runtime and server, shut down afterward. For `case=lineage arm=seeded` and `case=competition arm=shade`, `dest` was a separate temporary directory.

```sh
results="$E/w4.qoaHfaou/check-$case/$arm"
go build -o "$dest/runtime" ./cmd/runtime
go build -o "$dest/worldlab" ./cmd/worldlab
SYMBIOS_STORE=memory SYMBIOS_ADDR=127.0.0.1:29580 "$dest/runtime"
"$dest/worldlab" view -case "$case" -arm "$arm" -seed 20261208 -results "$results" -port 29591
(cd apps/web && SYMBIOS_RUNTIME_URL=http://127.0.0.1:29580 SYMBIOS_LAB_URL=http://127.0.0.1:29591 node node_modules/vite/bin/vite.js --config src/scene/dev/lab.vite.ts --port 29574 --strictPort)
node apps/web/src/scene/tools/check-vegetation.ts --url 'http://127.0.0.1:29574/?stream=lab&quality=balanced' --results "$results" --out "$dest/proof" --runtime http://127.0.0.1:29580
```

For the production preview I ran the following commands. The runtime and preview were local temporary processes.

```sh
go build -o "$T/runtime" ./cmd/runtime
SYMBIOS_STORE=memory SYMBIOS_ADDR=127.0.0.1:29580 "$T/runtime"
(cd apps/web && SYMBIOS_RUNTIME_URL=http://127.0.0.1:29580 node node_modules/vite/bin/vite.js preview --port 29573)
pnpm --filter @symbios/web run cold-load --base http://127.0.0.1:29573 --pages live,day --runs 3 --no-warm --out "$T/cold"
pnpm --filter @symbios/web run capture --base http://127.0.0.1:29573 --shots day-island,day-creature-closeup --live --out "$T/screens"
```
