# W1 · Durable world and multi-rate kernel implementation plan

**Status** — Approved by Jérôme on 2026-12-11 with every default: J1 Postgres whenever `SYMBIOS_DATABASE_URL` is set, the file store for development, World Lab and the smoke test; J2 the hash at the resume point, then the same history shifted by one seq; J3 a draft PR to `main` at the end of Task 9 (go-ahead given); J4 one executor. Drafted 2026-12-10 against `ee446cd`; it runs on branch `world/w1-durable-kernel`, cut from `main` after plan 5 merged there on 2026-12-11. It turns phase W1 of the [world-first plan](2026-12-10-world-first.md) into an execution plan.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. **Execution: subagent-driven.** A fresh implementer per task, in task order. A task reviewer goes only to the tasks marked **Review: yes** (Tasks 1, 4, 5, 6), where a bug would stay silent. A whole-branch review closes the plan. No Fable agents; reviews run on Opus.

**Goal** — A long run survives restart: every tick's events, command rows and periodic checkpoints commit atomically to a durable log (Postgres or a file store, with the same behaviour). A restart restores the last checkpoint, replays the log's tail to the same hash, and starts a new epoch that viewers converge on. Systems run through a declared multi-rate kernel instead of an undeclared list.

**Architecture**
- `internal/world` gains a `Kernel` built on the existing `Scheduled` interface. Each system declares:
  - its cadence and phase;
  - its law version;
  - what must run before it;
  - the state facets it reads and writes;
  - the event types it emits.

  `NewKernel` validates the order and the conflicts, and `Kernel.Step` runs only the due systems. Checkpoint v8 pins the schedule, the protocol and the durable cursor.
- `internal/runtime` assigns seqs itself and stamps blocks before anything is written. It hands one `Commit` per tick (events, command rows, a checkpoint every 10 ticks) to the `EventLog`. On restart it restores and replays the tail, verifying each event against the log.
- `internal/store` gains the Postgres `WorldLog`, and `internal/store/filelog` a journal-file log. Both pass one conformance suite.
- `cmd/runtime` picks the store from the environment.

**Tech stack** — Go 1.27 (`encoding/json/v2`), pgx v5, generated `contracts`, Node 26 TypeScript for the smoke and live checks, Playwright for the headed viewer check. Use the mise pins and pnpm.

**Spec** — [World-first plan](2026-12-10-world-first.md) W1 (the scope authority), §1.1, §5 and §6, and W2's opening for the hooks. Read it with:
- `docs/architecture.md` §2 (clock), §3 ("Persistence and restart semantics") and the line on the multi-rate kernel (line 12);
- [ADR 0004](../../adr/0004-action-lifecycle-and-determinism.md), [ADR 0005](../../adr/0005-durable-events-vs-transient-deltas.md), [ADR 0008](../../adr/0008-persistence-and-migrations.md) and [ADR 0012](../../adr/0012-block-world.md), "Liquid simulation (plan 5)";
- Universe Engine §4 (the kernel);
- the [roadmap](2026-12-08-block-world-roadmap.md) carries listed under [Carried in](#carried-in).

## Decisions for Jérôme

Each has a recommended default, and the plan assumes it, so the plan stays executable as written.

| # | Question | Recommended default (assumed) | Alternative and its cost |
| - | - | - | - |
| J1 | Which durable store does the M2 run by default? | **Postgres** whenever `SYMBIOS_DATABASE_URL` is set. The ledger already lives there. ADR 0008 and architecture §3 name it, and Wave 2 plans native Postgres with `pg_dump`. The file store serves World Lab, development and the smoke test. With no URL and no `SYMBIOS_STORE`, the runtime stays in memory and says so, as today. | **File by default.** It needs no database, but backups become a directory copy taken while the writer runs, and the file store keeps the whole event history in memory. |
| J2 | Must a restart reproduce the viewer stream exactly, or only the hash? | **The hash at the resume point, then the same history shifted by one seq.** The restored run's `State.Hash()` after replay equals the uninterrupted run's at that tick. After it, the durable log is the uninterrupted log with exactly one `world_started {mode: restored}` inserted and every later event equal except `seq + 1`. Bodies, the world fingerprint and entities stay equal tick for tick. The hash itself differs after the resume point, because it covers seq-stamped block revisions and command `eventSeqs` (`state.go:166-178`). | **Identical seqs.** The restored `world_started` would have to leave the durable log (hello only). That changes ADR 0005's durable history of process starts for no observer gain. |
| J3 | How is "`make db-test` in CI" evidenced? | **A draft PR from `block-world/base` to `main` at the end of Task 9**, so `.github/workflows/ci.yml` runs. Pushing and opening it needs your go-ahead. | Run the job yourself, or accept the local `make db-test` record. In both cases the ledger marks the CI run "not established". |
| J4 | Who builds W1? `AGENTS.md` exempts only the block-world roadmap's plans from the ownership table, and W1 is not one of them. | **One executor, as for plans 1–5.** W1 touches paths owned by 1B, 1D, the foundation (`Makefile`, `.env.example`, `AGENTS.md`, ADRs) and Wave 2 (`scripts/smoke.sh`), and changes no contract. | Per-owner tasks with requests to each owner; slower, and the owners are all the same executor today. |

## Where W1 starts

What already exists, from the code at `ee446cd`. W1 adds only what this list lacks.

| Need | State today |
| - | - |
| `System`, `Scheduled{Cadence, Dirty}` | `internal/world/step.go:31-48`. Nothing consults `Cadence` or `Dirty`: `State.Step` (`step.go:57-65`) calls every system every tick, and `LiquidSystem.step` gates itself on `tick % stepTicks` (`liquid.go:135-147`). |
| Checkpoint v7 and restore | `step.go:68-210`: tick, clock rules, RNG, entities, commands, action cursors, scenery, block diff and revision, liquids, inputs, `nextBody`, bundle ID. `State.Hash` is at `state.go:166`. |
| In-process continuity | Restoring and continuing to the same hash, in process, is already proven by `TestCheckpointRestoreContinuesIdentically` (`world_test.go:151`), `TestBreachCheckpointMidDrain` (`water_island_test.go:426`), `TestDamScriptCheckpointsEveryTick` (`dam_test.go:387`) and `TestIslandEditsRestoreContinuity` (`internal/runtime/blocks_checkpoint_test.go:129`). That last test also shows that a fresh `CommandScript` resumes through command dedupe. W1 plans only the cross-process and durable parts. |
| Event log | `internal/runtime/events.go:16-20` defines the `EventLog` (`Append`, `After`, `Cursor`) and `MemoryEventLog`. **There is no Postgres event log**: `internal/store/store.go` has only `Migrate`, `AcquireWriter` (`:130`) and the budget store. `0001_foundation.sql` only reserves `world_events`, `commands` (no order against `seq`) and `checkpoints`. |
| Tick commit | `runtime.go:147-166` `commit` calls `Append`, then stamps. A stamp failure leaves the events logged (the plan 4 carry). `change` (`:172-186`) clones state only for a log that is not `*MemoryEventLog`. |
| Production wiring | `cmd/runtime/main.go:81-83` `productionSystems() = [LiquidSystem]` (the runtime puts actions last). `:102` uses `NewMemoryEventLog()`, and `:140` warns that events do not survive a restart. |
| Restored start | `contracts/v1/world-event.schema.json:43-58` already has `WorldStartMode` `restored` and `restoredFromTick`. **W1 changes no contract**, and the protocol stays 3.0.0. |
| `make db-test` in CI | `ci.yml:13-32` already starts `postgres:18.7` and runs `make db-test` on pull requests and on pushes to `main`. The target (`Makefile:41-43`) tests only `./internal/store/`. No CI run of this branch could be observed from the agent's credentials (`gh` cannot resolve the repo), so a CI run counts as not established (J3). |
| Viewers across restart | `apps/web/src/scene/tools/check-live-blocks.ts:776-800` restarts the runtime and checks that two headed viewers converge. Today the restart is a cold start. |

## Decisions (ruled by this plan)

| ID | Ruling |
| - | - |
| D1 | **Restart restores the latest checkpoint and replays the log's tail.**<br>Why: ADR 0005 publishes events after each tick's commit, and ADR 0008 checkpoints about once a second, so viewers have seen durable events newer than any checkpoint. Holding events until the next checkpoint would delay an edit by up to 1 s, and plan 4's gate draws edits within 2 frames. A checkpoint on every event tick would write a full state blob per water step.<br>So the log is the write-ahead record. Restore loads the newest checkpoint, then re-steps the world, re-submitting each journaled command at its place in the seq order. It verifies every regenerated event against the logged one (seq, tick, sim time, actor, subjects, correlation, payload; never wall time). The result is the state at the log's last durable tick.<br>Inputs become durable through migration `0002`, which adds `commands.first_seq`, the seq of the first event an admission produced. Every admission that is not a duplicate emits at least one event (`actions.go:89-99`, `lifecycle.go:68-101`). Duplicates change nothing and are not journaled. |
| D2 | **Seqs are assigned by the runtime, from the log's cursor + 1, before anything is written.** The runtime stamps blocks and commands on the staged state, then writes one `Commit`. A stamp failure therefore writes nothing (roadmap, plan 4 → Wave 1B). The log refuses a commit whose first seq is not its cursor + 1. |
| D3 | **A failed durable commit stops the runtime.** The staged state is dropped. `Run` returns the error, and later `Tick`, `SubmitAction` and `SetPaused` calls return `ErrRuntimeFailed`. `cmd/runtime` exits non-zero and the restart recovers the state. A caller's cancelled context returns its error only before staging; once a commit starts it runs under `context.WithoutCancel`, so a client that disconnects cannot stop the world. This covers the ambiguous case, a commit that landed but whose acknowledgement was lost.<br>`TestActionAndTickRetryAfterAppendFailure` (`internal/runtime/actions_test.go:157`) asserts the retry this replaces, so it becomes `TestDurableCommitFailureStopsTheRuntime`. |
| D4 | **When checkpoints are written.** A checkpoint is written inside the commit of every tick with `tick % CheckpointEveryTicks == 0`. The default is 10 ticks, about once a second (ADR 0008), set by `SYMBIOS_CHECKPOINT_EVERY_TICKS`. That tick commits even when it has no events. The cold start's `world_started` commit also carries a tick-0 checkpoint, so every durable log names its bundle, schedule and protocol from seq 1, and a log with events but no checkpoint is refused as damaged.<br>A checkpoint is taken only at a tick boundary, after every system and the stamps, never mid-system. Each log keeps the newest 3 checkpoints and never prunes events.<br>A clean stop writes no extra checkpoint: shutdown and a crash take the same path, so every restart exercises recovery. Event-free ticks after the last commit are not durable. The restored world resumes at the last durable tick and simulates them again; offline time is never simulated (ADR 0004). |
| D5 | **Checkpoint v8.** See the [table below](#checkpoint-v8). v8 adds `schedule`, `eventCursor` and `protocol` and refuses v7 with no migration. No durable v7 save exists, because production events and checkpoints were held in memory until W1. |
| D6 | **The kernel builds on `Scheduled`.** No separate registry is added. `Scheduled` gains `Spec() SystemSpec`, and `NewKernel` refuses a plain `System`.<br>The order is the list's order. A system's `After` must name systems earlier in the list; a name absent from the list is ignored, so `withActions(nil)` gives a valid `[actions]`. A system that reads or writes a facet an earlier system writes must reach that system through `After`, directly or transitively. An earlier reader before a later writer needs nothing: the fixed order already decides it.<br>`Cadence` is consumed: a system steps on ticks where `(tick − Phase) % Cadence == 0`.<br>`Dirty` stays declared but **is not consulted**. An empty `Dirty` cannot skip a liquid step, because the step moves the ledger at rest (`TestIslandIsAtRestFor600Ticks`, `water_test.go:134`: `SpringOut` 24,000 over 600 ticks). The carry's "keep documenting" branch applies.<br>A drafted event whose type the system's `Emits` does not declare fails the tick (D3). `State.Step` stays for tests, unchanged. |
| D7 | **What survives a restart besides the world.** A paused world restarts paused. The `CommandScript` resumes through dedupe, as `TestIslandEditsRestoreContinuity` already relies on.<br>A command missing from the in-memory book, pruned after 864,000 ticks, is looked up in the log's command rows. If it is found, its stored outcome is returned as `replayed`, with no event and no state change (ADR 0004, durable dedupe). |
| D8 | **Refuse, never repair.** Each of these refuses to start with a named error and leaves the log untouched: replay divergence (`ErrReplayDiverged`, naming the seq), another bundle, another schedule (a system's name, version, cadence or phase), another protocol, and checkpoint v7.<br>To start over, the operator gives a fresh store: a new directory, or `DELETE … WHERE world_id = …` (documented in `AGENTS.md`). |
| D9 | **SQL stays hand-written pgx.** W1 adds about 8 statements, below ADR 0008's threshold of about 20 for sqlc. |

### Checkpoint v8

| Capture the world-first plan requires | In v7 | v8 |
| - | - | - |
| Clock | Present: `tick` and `clock` rules, both checked against the bundle | Unchanged |
| RNG state | Present: `rng` | Unchanged |
| System phases and next-due ticks | Derived: a phase is declared, and the next due tick follows from `tick`, cadence and phase. Not pinned: another binary could re-phase silently. | Adds `schedule: [{name, version, cadence, phase}]`, in kernel order, compared by `NewKernel`. A future system whose next due tick is dynamic saves it in its own state member. |
| Universe and law versions | Bundle ID present: manifest, start world, catalog and navigation rules (`worlddata.go:126`). No per-system law version and no protocol. | `schedule[].version` and `protocol` (exact match). |
| Pending actions | Present: `actions`, `commands`, and the liquids' dirty cells, waiting cells, scans, splits and pending seeds, `inputs` | Unchanged |
| Active fields | Not applicable: no field state exists until W3 | None. W3 adds its member and bumps the format. |
| Durable cursor | Absent: `blocks.revision` is only the last `blocks_changed` seq | Adds `eventCursor`, the last seq whose effects the checkpoint includes. It is not hashed and must equal the row's `event_cursor`. |

## Carried in

- **Roadmap, plan 5 → W1:**
  - Refuse at load a body that holds 64 pending seeds, none of them in its anchor's part (Task 3).
  - `Scheduled.Cadence`: wired (Task 1). `Dirty`: kept documented as not consulted (D6).
  - A per-body share of the 256-write budget: **deferred to W2** (see [Deferred](#deferred)).
- **Roadmap, plan 4 → Wave 1B:** stamp block revisions inside the tick transaction (D2, Task 4).
- **Roadmap, plan 8:** restart into a new epoch, and two viewers agreeing after it (Tasks 5 and 9).
- **AGENTS.md Wave 1B gate:**
  - crash-around-commit tests (Tasks 4, 6, 7);
  - restart mid-action with no duplicate consumption (Tasks 5, 9);
  - the writer lock (Tasks 6, 8);
  - migration idempotency (`TestMigrateIsIdempotent`, which must pass with `0002`).
- **ADR 0004:** durable dedupe beyond the retention window (D7, Task 5).

### Deferred

- **Per-body write-budget share (plan 5 carry), deferred to W2.** It changes liquid outputs, including the breach drain profile and `breachEndBodies` (`cmd/runtime/breach_test.go:24`). W1 is behaviour-preserving by its own compatibility tests. W2's rain is the first load where bodies compete every step.
- **`Dirty` as a scheduling input, deferred to W3.** The first possible consumer is W3's active-region field updates (D6).
- **`Observation.recentEvents` and `knownPlaces`, deferred to the creature phase.** World-first §5.2 names them for W1, but its W1 section (the scope authority) does not. The roadmap gives them to the 1D scheduler, and `knownPlaces` needs the creature's own spatial map. The mind waits (§5.1), so neither has a consumer yet.

## Hooks left for W2 and later (no code beyond Task 1)

- **A new system** (celestial, weather, soil, vegetation):
  - implements `Scheduled` with a `Spec`;
  - takes its place in `productionSystems()`, with `After` naming what it reads;
  - steps at a cadence in ticks; the bio rate is `BioStepMillis / StepMillis` = 10.
  - **Phase.** Choose it to spread slow systems across ticks.
  - **State.** It keeps its state in `State`, hashed, in its own checkpoint member, and bumps the checkpoint format.
  - **Randomness.** It draws from its own seeded stream saved with that state, never from `State.Rand`, so adding it does not perturb the draws of existing systems.
  - **Law changes.** A change to its law bumps `Spec.Version`, and the schedule check then refuses old saves by name.
- **Other inputs.** W1 journals only commands. Any later input that reaches `State` from outside a system (a sensor mapping, a `SetLiquidInputs` call from weather config or an operator) needs its own journal row and its own replay branch, or replay diverges.
- **Acceleration.** The W2 lab clock already gets the same rules from the kernel: cadences are counted in ticks, and `TimeScale` changes only wall pacing.

## Global constraints

- `internal/world` stays pure: no network, database, AI, wall clock, OS or map-order dependence. `internal/world/deps_test.go` enforces it. Timing and logging belong in `internal/runtime`.
- Determinism: a fixed step, `world.Rand` only, ascending ID and volume-index order, explicit inputs. Every new world behaviour gets a determinism or continuity test.
- No live OpenAI calls. Tests mock `ResponsesClient`. **No `apps/mind` changes** (world-first §5.1).
- Never hand-write a DTO. W1 changes nothing in `contracts/v1`; the protocol stays **3.0.0**. Events and command rows are stored as the generated contract JSON. Wall time is the only field replay does not compare.
- JS tooling is pnpm only: never aube, npx or npm. TypeScript stays erasable and uses `.ts` relative imports.
- Keep the signatures of `State.Step(systems)`, `MarshalCheckpoint()` and `RestoreCheckpoint(b, bundle)`. They have 18 and 71 call sites.
- Migrations: add `internal/store/migrations/0002_world_log.sql`. Never edit `0001`.
- Secrets come from the environment only. Never log the database URL.
- Report honestly. `go test ./...` skips the Postgres tests without `SYMBIOS_TEST_DATABASE_URL`; report them as skipped. The headed viewer check is manual, not CI.
- Every timing is measured on this Apple M1 Max and marked "not established on the M2".
- Smoke and test runs always use fresh stores (temp directories, or per-test schemas). They never write into an operator's store.
- W1 is built by one executor, as plans 1–5 were (J4, assumed). No Fable agents.
- "Abandon a runtime" in a test means: stop calling it, then `Close()` the log and release its writer lock, writing nothing else. A real crash is covered by the smoke test's `kill -9`.

## Review focus

1. **A commit that landed but reported failure.** If the file store's fsync returns or Postgres's `COMMIT` acknowledgement is lost, the runtime must stop rather than retry under the same seqs, and the restart must replay that commit. Tests: Task 4 `TestDurableCommitFailureStopsTheRuntime`; Task 6 `TestAckLostAfterJournalWriteIsRecovered`.
2. **SIGKILL in the middle of a write.** A torn last journal line or a checkpoint file with no journal line must be truncated or ignored at open, and never half-applied. Tests: Task 6 `TestTornJournalTailIsTruncated` and `TestOrphanCheckpointIsIgnored`; Task 8, the smoke test's `kill -9` mid-drain.
3. **A deploy that changes behaviour without a version bump.** Replay must refuse by seq rather than continue a diverged world or truncate history. Test: Task 5 `TestReplayDivergenceRefusesToStart`.
4. **A command file rerun after the retention window.** Restarting after more than a simulated day re-pumps commands the book has pruned. They must not dig again. Test: Task 5 `TestPrunedCommandIsDedupedDurably`.
5. **A paused world, or a clock that moved, at restart.** The world stays paused, and replay ignores wall time. Tests: Task 5 `TestPausedWorldRestartsPaused` and `TestReplayIgnoresWallTime`.

## Shared interfaces

| Task | Produces |
| - | - |
| 1 | In `step.go`:<br>• `type Facet string`, with `FacetEntities "entities"`, `FacetActions "actions"`, `FacetCommands "commands"`, `FacetBlocks "blocks"`, `FacetLiquids "liquids"`, `FacetLiquidInputs "liquid_inputs"`, `FacetScenery "scenery"` and `FacetRand "rand"`;<br>• `SystemSpec{Version uint32; Phase int; After []string; Reads, Writes []Facet; Emits []string}` (`Emits` uses the `WorldEvent` payload `type` constants);<br>• `Scheduled` gains `Spec() SystemSpec`.<br>In `kernel.go`:<br>• `ScheduleEntry{Name string; Version uint32; Cadence, Phase int}`;<br>• `NewKernel(s *State, systems []System) (*Kernel, error)`, `(*Kernel).Step(s *State) (StepOutput, error)` and `(*Kernel).Schedule() []ScheduleEntry`.<br>`ActionSystem` implements `Scheduled` (cadence 1, `Dirty` nil). |
| 2 | `(*State).SetDurableCursor(c contracts.EventCursor)` and `(*State).DurableCursor() contracts.EventCursor` (saved, not hashed); `const CheckpointVersion = 8` (exported for the stores' `format_version`); `ErrScheduleChanged`. `NewKernel` returns it, wrapped with the first differing entry, when it binds to a restored state saved under another schedule. |
| 3 | `floodLiquids` refuses an orphaned 64-seed body with an error naming the body. |
| 4 | In `internal/runtime/events.go`:<br>• `Commit{WorldID contracts.WorldID; Tick contracts.Tick; Events []contracts.WorldEvent; Commands []CommandRow; Checkpoint *Checkpoint}`;<br>• `CommandRow{Command contracts.ActionCommand; Outcome contracts.ActionOutcome; FirstSeq contracts.EventSeq}`;<br>• `Checkpoint{Tick contracts.Tick; EventCursor contracts.EventCursor; Format int; State []byte}`;<br>• `EventLog`:<br>&nbsp;&nbsp;– `Commit(ctx, Commit) error`<br>&nbsp;&nbsp;– `After(ctx, worldID, after, limit) ([]contracts.WorldEvent, bool, error)`<br>&nbsp;&nbsp;– `Cursor(worldID) contracts.EventCursor`<br>&nbsp;&nbsp;– `LatestCheckpoint(ctx, worldID) (Checkpoint, bool, error)`<br>&nbsp;&nbsp;– `Admissions(ctx, worldID, after contracts.EventCursor) ([]CommandRow, error)`, ascending `FirstSeq`<br>&nbsp;&nbsp;– `Command(ctx, id contracts.CommandID) (CommandRow, bool, error)`<br>• `ErrNotNextSeq`.<br>`Append` is gone. `Config.CheckpointEveryTicks int` (0 means 10); `ErrRuntimeFailed`. Package `internal/runtime/logtest` provides `Run(t *testing.T, open func(t *testing.T) (reopen func() runtime.EventLog))`. |
| 5 | `Restore(ctx context.Context, cfg Config, data WorldData, systems []world.System, log EventLog) (*Runtime, error)`; `ErrReplayDiverged`. `Start` commits `world_started{mode: restored, restoredFromTick}` for a restored runtime and `cold_start` otherwise. |
| 6 | Package `internal/store/filelog`:<br>• `Open(dir string, worldID contracts.WorldID, opts Options) (*Log, error)`, with `Options{CheckpointsKept int; AfterCheckpointFile, AfterJournalWrite func() error}` (the hooks are test-only fault injection);<br>• `(*Log).Close() error`;<br>• `ErrLocked`. |
| 7 | `store.OpenWorldLog(ctx context.Context, pool *pgxpool.Pool, worldID contracts.WorldID) (*WorldLog, error)`; the caller holds the writer lock. |
| 8 | `cmd/runtime` env:<br>• `SYMBIOS_STORE` = `postgres` \| `file` \| `memory`;<br>• `SYMBIOS_STORE_DIR`;<br>• `SYMBIOS_CHECKPOINT_EVERY_TICKS`, in [1, 600].<br>`openLog(ctx context.Context, cfg config, worldID contracts.WorldID) (runtime.EventLog, func(), error)` in `main.go` (the `func()` releases the lock or pool). `smoke-check.ts` flags `--breach-until-drain` and `--restarted`. |

## Execution and acceptance

- Work in the `wave-0b-renderer` worktree on `block-world/base`.
- Before Task 1, run `mise install`, `pnpm install --frozen-lockfile` and `make ci`, and record the results.
- Each task:
  1. runs its focused tests red, then green;
  2. runs `make test` before its commit;
  3. runs `make db-test` against a local Postgres when it touches the store (Tasks 4, 7, 9). Without one, record "skipped".
- Locate code by symbol, not by line number; other sessions may move lines.
- W1 ends with `make ci` and `make db-test` green and the Task 9 gate recorded in the [Ledger](#ledger).

### Task 1 · Kernel: declared systems, fixed order, cadence and phase — Review: yes

**Files.**
- Create `internal/world/kernel.go` and `kernel_test.go`.
- Modify:
  - `step.go` (`Facet`, `SystemSpec`, `Scheduled.Spec`, the doc comment: Cadence is consulted, Dirty is not, D6);
  - `liquid.go` (`LiquidSystem.Spec`);
  - `actions.go` (`ActionSystem` `Cadence`, `Dirty`, `Spec`);
  - `internal/runtime/runtime.go` (`New` builds the kernel; `tick` steps it);
  - the runtime test probes `positionProbe` (`systems_test.go`) and `checkSystem` (`worlddata_test.go`), which gain a `Spec` declaring their true reads and no writes, so they may run before `actions`.

**Interfaces.** Produces the Task 1 row.

The declared specs:

| System | Version | Phase | After | Reads | Writes | Emits |
| - | - | - | - | - | - | - |
| `liquids` | 1 | 0 | — | blocks, liquids, liquid_inputs, entities | blocks, liquids | `blocks_changed` |
| `actions` | 1 | 0 | `liquids` | entities, actions, commands, blocks, liquids, scenery | entities, actions, commands, blocks, liquids, scenery | every type it drafts today: `action_status_changed`, `blocks_changed`, `entity_created`, `inventory_changed`, plus any other the implementer finds by grep |

- [ ] **Failing tests** (`internal/world/kernel_test.go`):
  - `TestKernelMatchesStateStep`. Island state: `breach(t, s, LiquidSystem{})` at `water_island_test.go:210`, then `b := s.Clone()`. Step `s` with `s.Step([]System{LiquidSystem{}, ActionSystem{}})` and `b` with `NewKernel(b, …)`'s `Step` for 1,500 ticks. On every tick, `Hash()` is equal and the drafts are `reflect.DeepEqual`.
  - `TestKernelStepsOnlyDueSystems`. With a probe of cadence 3 and phase 1, `Step` runs from tick 1 to tick 10. The probe steps on ticks 1, 4, 7 and 10 only, and `liquids` on ticks 5 and 10.
  - `TestKernelSchedule`. On the island, `Schedule()` is `[{liquids 1 5 0} {actions 1 1 0}]`.
  - `TestNewKernelRefuses`. Each case is refused with an error naming the systems or facet involved:
    - a plain `System`;
    - a duplicate name;
    - `After` naming a system listed later;
    - `[actions, liquids]`;
    - two probes that both write `FacetBlocks` with no `After`;
    - `Phase` outside `[0, Cadence)`.

    Accepted: a probe pair ordered by `After`; a read-only probe before `actions`; `[actions]` alone, whose `After: liquids` names an absent system.
  - `TestUndeclaredEmitFailsTheTick`. A probe declaring `Emits: []` that drafts `blocks_changed` makes `Step` return an error naming the probe and the type.
  - Run `go test ./internal/world/ -run Kernel\|UndeclaredEmit`. **Expected:** FAIL.
- [ ] **Implement** per D6:
  - `NewKernel` computes each `Cadence(s)` once; a cadence of 0 means the system never steps.
  - It validates the rules above and stores the schedule.
  - `Step` increments `Tick`, steps the due systems in order, checks each system's new drafts against its `Emits`, then calls `Commands.Prune`, as `State.Step` does.
  - The runtime keeps `withActions` and builds the kernel from its result. A kernel error fails `New`. A step error fails the tick (D3 applies once Task 4 lands; until then it is returned).
- [ ] **Run** the focused tests, `go test ./internal/runtime/ ./cmd/runtime/` (unchanged behaviour: `TestBreachScriptCompletes`, `TestIslandEditsRestoreContinuity`) and `make test`. **Expected:** PASS. Commit `world: multi-rate kernel over Scheduled (cadence, phase, order, facets, emits)`.

### Task 2 · Checkpoint v8: schedule, protocol, durable cursor — Review: no

**Files.**
- Modify:
  - `internal/world/step.go` (format 8, refuse 7);
  - `state.go` (the `schedule` and `durableCursor` fields, not hashed);
  - `copies.go` (`Clone` copies both);
  - `kernel.go` (`NewKernel` sets `s.schedule`, and compares it against a restored non-empty saved schedule);
  - every test that pins the version number;
  - `contracts/README.md:64` (the format 8 paragraph; drop "World events currently live in memory").
- Test: `internal/world/checkpoint_v8_test.go`.

**Interfaces.** Consumes Task 1. Produces the Task 2 row.

- [ ] **Failing tests:**
  - `TestCheckpointV8CarriesScheduleProtocolAndCursor`:
    - a kernel-bound island state with `SetDurableCursor(42)` round-trips `schedule`, `protocol: "3.0.0"` and `DurableCursor() == 42`;
    - `Hash()` is unchanged by `SetDurableCursor`.
  - `TestRestoreRejectsVersion7Checkpoint`: a checkpoint patched to version 7 fails, naming 7 and 8.
  - `TestRestoreRejectsOtherProtocol`: `protocol` patched to `"2.9.0"` fails, naming both versions.
  - `TestKernelRefusesAChangedSchedule`:
    - restoring a checkpoint saved under the Task 1 schedule, then calling `NewKernel` with a liquids double whose `Spec().Version` is 2, returns `ErrScheduleChanged` naming `liquids`;
    - the same with a phase change;
    - a checkpoint saved with no kernel (empty `schedule`) binds to any kernel.
  - Run `go test ./internal/world/ -run 'V8|Version7|OtherProtocol|ChangedSchedule'`. **Expected:** FAIL.
- [ ] **Implement** the [v8 table](#checkpoint-v8).
- [ ] **Run** the focused tests and `make test`. **Expected:** PASS. Commit `world: checkpoint v8 pins the schedule, protocol and durable cursor`.

### Task 3 · Refuse an orphaned 64-seed body at load — Review: no

**Files.** Modify `internal/world/liquidindex.go` (`floodLiquids`). Test `internal/world/liquidindex_test.go`.

**Interfaces.** Produces the Task 3 row.

- [ ] **Failing test.** `TestFloodRefusesSeedsOutsideTheAnchorPart`. Build a small world whose one pool has two face-disconnected parts: A holds the anchor, B has at least 64 cells.
  - With 64 pending seeds all in B, both `NewBundle` and `RestoreCheckpoint` of a state carrying that body fail, naming the body and "anchor".
  - With 63 seeds in B and 1 in A, both succeed.
  - With 63 seeds all in B, both succeed: the anchor's part still fits as the 64th seed.

  Run it. **Expected:** FAIL.
- [ ] **Implement.** Only for a body whose `pending` holds exactly `maxPendingSeeds` (`liquidsplit.go:36`), flood from the anchor alone inside the body's material. Refuse if no pending seed is reached. Other bodies pay nothing.
- [ ] **Run** it and `make test`. **Expected:** PASS. Commit `world: refuse a 64-seed body with none in its anchor's part (plan 5 carry)`.

### Task 4 · One durable commit per tick — Review: yes

**Files.**
- Modify:
  - `internal/runtime/events.go` (the Task 4 types; `MemoryEventLog` implements the whole `EventLog` in memory, checkpoints and command rows included);
  - `runtime.go` (`commit` assigns seqs from `Cursor + 1`, stamps, builds command rows, adds the checkpoint when due, then calls one `Commit`; fail-stop per D3);
  - `actions_test.go` (`failingLog` wraps `Commit`; the retry test becomes the fail-stop test);
  - `internal/api` (only if it named `Append`).
- Create `internal/runtime/logtest/logtest.go` and `internal/runtime/events_test.go`.

**Interfaces.** Consumes Tasks 1–2. Produces the Task 4 row.

The command rows of a commit:
- an admission (accepted or rejected, not a duplicate) gives a row with the submitted command, its outcome after `RecordEvent`, and `FirstSeq` = the seq of the first event the admission produced;
- every later status event gives an update row for that command, with its latest outcome, and the log keeps the existing `FirstSeq`.

The state passes the durable cursor to `SetDurableCursor` before `MarshalCheckpoint`.

- [ ] **Failing tests:**
  - `logtest.Run` subtests, each a separate `t.Run`:
    - `GaplessCommit`: a commit whose first seq is not `Cursor()+1` returns `ErrNotNextSeq` and stores nothing.
    - `AtomicCommit`: a refused commit leaves no events, rows or checkpoint.
    - `AfterPages`: `After(0, 2)` and `After(2, 2)` page in seq order, with `hasMore` correct.
    - `CheckpointRetention`: after 5 checkpoint commits, `LatestCheckpoint` is the fifth, and only the newest 3 are stored.
    - `CheckpointOnlyCommit`: a commit with no events and a checkpoint is accepted and leaves the cursor unchanged.
    - `AdmissionsOrdered`: rows come back by `FirstSeq`, after the cursor given, and an update keeps `FirstSeq`.
    - `CommandLookup`: the latest outcome is returned, and `false` for an unknown ID.
    - `Reopen`: a reopened log has the same cursor, events, rows and latest checkpoint.
  - `TestMemoryEventLogConforms` runs `logtest.Run`.
  - `TestTickCommitsACheckpointEveryTenTicks`. Idle staged island, `CheckpointEveryTicks` 10, 25 ticks.
    - Checkpoints exist at ticks 0 (with the cold start's `world_started`), 10 and 20, each with `EventCursor` equal to the log cursor at that commit.
    - Restoring the tick-20 blob hashes equal to the live state at tick 20, and its `DurableCursor()` equals the row's cursor.
  - `TestStampFailureWritesNothing` (plan 4 carry). Take the stale-cursor setup at the end of `TestIslandEditsRestoreContinuity`. The failing tick returns "not above the block revision", and the log's cursor and events are unchanged.
  - `TestCommitCarriesCommandRows`. A staged dig commits:
    - an admission row with `FirstSeq` = its accepted event;
    - an update row for `running`;
    - an update row for `completed`.

    `Command(id)` returns the completed outcome with `EventSeqs` equal to those three seqs.
  - `TestCallerCancelDoesNotStopTheRuntime`. A `SubmitAction` whose context is cancelled before the call returns `context.Canceled`, commits nothing, and the next `Tick` succeeds. A context cancelled by the log's `Commit` hook mid-commit does not fail the commit.
  - `TestDurableCommitFailureStopsTheRuntime`, replacing the retry test.
    - With the failing log on, `SubmitAction` returns an error.
    - Then `Tick`, `SubmitAction` and `SetPaused` all return `errors.Is(err, ErrRuntimeFailed)`, even after the log recovers.
    - The snapshot keeps its pre-failure revision and cursor.
  - Run `go test ./internal/runtime/... -run 'Conforms|EveryTenTicks|StampFailure|CommandRows|CallerCancel|StopsTheRuntime'`. **Expected:** FAIL.
- [ ] **Implement** D2–D4. `change` keeps staging on a clone for every log except `*MemoryEventLog`.
- [ ] **Run** the focused tests, `go test ./internal/runtime/ ./internal/api/ ./cmd/runtime/` and `make test`. **Expected:** PASS. Commit `runtime: one durable commit per tick with seqs, stamps, command rows and checkpoints`.

### Task 5 · Restart: restore, replay, restored start, durable dedupe — Review: yes

**Files.** Create `internal/runtime/restore.go` and `restore_test.go`. Modify `runtime.go` (the `restoredFrom` field; `Start`'s mode; `SubmitAction` consults `log.Command` for an ID the book lacks).

**Interfaces.** Consumes Task 4. Produces the Task 5 row.

The `Restore` algorithm:
1. Take `LatestCheckpoint`; a log with events and none is refused (D4). Call `RestoreCheckpoint` (bundle, protocol), then `NewKernel` (schedule). The checkpoint's `DurableCursor()` must equal its row's.
2. Load `Admissions(after: cursor)`.
3. Walk the logged events after the cursor, in seq order, through a verifying sink that compares instead of writing (D1):
   - `world_started`: skip;
   - `simulation_state_changed`: set `paused`;
   - an event whose seq is the next admission's `FirstSeq`: step until `Tick == e.Tick`, each step drafting nothing, then submit the command (the paused path when paused);
   - otherwise: step until `Tick == e.Tick`.

   Every drafted event must equal the next logged ones, or the restart fails with `ErrReplayDiverged` naming the seq.
   Replay admits through the world path (`State.SubmitAction` or `SubmitActionWhilePaused`) and never consults `log.Command`, whose row already exists for every tail admission.
4. The runtime gets a new epoch, the replayed cursor and the paused flag. Nothing is published until `Start`.

- [ ] **Failing tests** (memory log, reopened as the same instance):
  - `TestRestartMidDigResumesTheSameHash`. Run the staged dig and build (`stagedCommands`) uninterrupted, with per-tick hashes.
    - A second run stops (the runtime is abandoned) at `digDone/2`, which is not a checkpoint tick. It is then restored with `Restore`, followed by `Start` and a fresh `CommandScript`.
    - The restored hash equals the uninterrupted hash at the resume tick: the later of the last logged event's tick and the checkpoint's.
    - The restored log equals the uninterrupted log with one `world_started{restored, restoredFromTick: resume}` after the resume point. Every later event is equal except `seq + 1` (J2).
    - The creature's inventory and the block world fingerprint at the end are equal: nothing was consumed twice.
  - `TestRestartReplaysTheTailSinceTheCheckpoint`. With `CheckpointEveryTicks` 10, stop at an event tick T with 10 < T < 20. `Restore` starts from the tick-10 checkpoint and resumes at T.
  - `TestSecondRestartInsideOneInterval`. Restart once, then pause, resume, run 3 ticks and restart again before the next checkpoint. The second `Restore` consumes the tail's `world_started{restored}` and both `simulation_state_changed` without stepping, and resumes with the uninterrupted hash at its resume tick.
  - `TestReplayDivergenceRefusesToStart`. Tamper with one logged event's payload after the checkpoint. `Restore` returns `errors.Is(err, ErrReplayDiverged)` with that seq in the message, and the log is unchanged.
  - `TestReplayIgnoresWallTime`. Restoring under a `cfg.Now` one hour later succeeds with the same hash.
  - `TestPausedWorldRestartsPaused`. Pause, then stop. The restored snapshot is `paused`, and `world_started{restored}` is committed while paused.
  - `TestPrunedCommandIsDedupedDurably`. Set `r.state.Commands = world.NewCommandBook(20)` before the staged dig. Run it to completion plus 30 ticks. Resubmitting the dig returns `Replayed: true` with the stored completed outcome, commits no event, and leaves the inventory unchanged.
  - `TestRestoreRefusesAnotherBundle`. A log written on the island, restored with a different bundle (built as `TestCheckpointRequiresOriginalBundle`, `blocks_checkpoint_test.go:228`, does), fails at the tick-0 checkpoint naming the bundle, and the log is unchanged.
  - Run `go test ./internal/runtime/ -run 'Restart|Replay|Paused|Pruned|AnotherBundle'`. **Expected:** FAIL.
- [ ] **Implement** `Restore` per the algorithm above, and the durable dedupe of D7.
- [ ] **Run** the focused tests and `make test`. **Expected:** PASS. Commit `runtime: restart restores the checkpoint and replays the log tail into a new epoch`.

### Task 6 · File store — Review: yes

**Files.** Create `internal/store/filelog/filelog.go` and `filelog_test.go`.

**Interfaces.** Consumes Task 4. Produces the Task 6 row.

Layout of `<dir>/<worldId>/`:
- `lock`, held with `syscall.Flock` `LOCK_EX|LOCK_NB` for the `Log`'s life;
- `checkpoints/<tick>.json`, written to a temp file, fsynced, renamed, then the directory is fsynced;
- `journal.jsonl`, one line per `Commit`: events, rows and the checkpoint's `{tick, eventCursor, format, file}`. Each line is appended and fsynced before `Commit` returns.

`Open` replays the journal into memory: events, rows by ID, admissions by `FirstSeq`, checkpoints. It truncates a final line that is incomplete or does not parse, and deletes checkpoint files no line names. After a checkpoint line is durable, files beyond `CheckpointsKept` (default 3) are deleted.

- [ ] **Failing tests:**
  - `TestFileLogConforms`: `logtest.Run` over `t.TempDir()`. Reopen closes the previous `Log` and opens again.
  - `TestTornJournalTailIsTruncated`: append half a line by hand; `Open` keeps every earlier commit, and the next `Commit` succeeds at the old cursor + 1.
  - `TestOrphanCheckpointIsIgnored`: an `AfterCheckpointFile` hook returns an error. The commit fails, `Open` neither lists nor keeps that file, and `LatestCheckpoint` is the previous one.
  - `TestAckLostAfterJournalWriteIsRecovered`: an `AfterJournalWrite` hook returns an error. `Commit` fails, but a reopened log holds the commit (the D3 case).
  - `TestSecondOpenIsRefused`: a second `Open` of the same world returns `ErrLocked`, and another world opens.
  - Run `go test ./internal/store/filelog/`. **Expected:** FAIL.
- [ ] **Implement** per the layout above.
- [ ] **Run** it and `make test`. **Expected:** PASS. Commit `store: file event log with journal, checkpoints and lock`.

### Task 7 · Postgres store and `db-test` coverage — Review: no

**Files.**
- Create `internal/store/migrations/0002_world_log.sql`: `ALTER TABLE commands ADD COLUMN first_seq bigint`, plus the index `commands_admissions` on `(world_id, first_seq)`.
- Create `internal/store/worldlog.go`.
- Modify `internal/store/store_test.go` and `Makefile` (`db-test`: `go test -count=1 ./internal/store/... ./cmd/runtime/`).

**Interfaces.** Consumes Tasks 4 and 6. Produces the Task 7 row.

What one `Commit` transaction does:
1. Check the cursor against `max(seq)`.
2. Insert the events, with `event_type` and `correlation_id` filled.
3. Upsert the rows: insert on admission, and update `status`, `updated_tick` and `outcome` on later rows.
4. Insert the checkpoint with `format_version` = `world.CheckpointVersion`.
5. Delete the checkpoints older than the newest 3.

`OpenWorldLog` reads the cursor once.

- [ ] **Failing tests** (skipped without `SYMBIOS_TEST_DATABASE_URL`):
  - `TestWorldLogConforms`: `logtest.Run` on `testPool`. Reopen opens a new `WorldLog` on the same schema.
  - `TestWorldLogParityWithFile`:
    - the staged dig and build run on the island, once on a `WorldLog` and once on a `filelog` (`CheckpointEveryTicks` 10, injected `Now`);
    - the two logs give equal `After(0, ∞)`, equal `Admissions(0)` and byte-equal `LatestCheckpoint().State`.
  - `TestMigrateIsIdempotent` passes with `0002`.
  - Run `SYMBIOS_TEST_DATABASE_URL=… go test -count=1 ./internal/store/ -run 'WorldLog|Migrate'`. **Expected:** FAIL.
- [ ] **Implement** per the transaction above.
- [ ] **Run** `make db-test` and `make test`. **Expected:** PASS; record the Postgres test count and that none skipped. Commit `store: Postgres world log (events, command rows, checkpoints) and migration 0002`.

### Task 8 · `cmd/runtime` wiring and the smoke restart — Review: no

**Files.** Modify:
- `cmd/runtime/main.go`, `main_test.go`;
- `.env.example`;
- `scripts/smoke.sh`;
- `apps/web/scripts/smoke-check.ts`.

**Interfaces.** Consumes Tasks 5–7. Produces the Task 8 row.

How `main` picks the store (J1):

| `SYMBIOS_STORE` | Result |
| - | - |
| `postgres` | Needs `SYMBIOS_DATABASE_URL`. Uses the writer lock (as today), then `OpenWorldLog`. |
| `file` | Needs `SYMBIOS_STORE_DIR`. Opens `filelog`, whose lock refuses a second writer. |
| `memory` | `NewMemoryEventLog`, with the existing warning reworded. |
| empty | `postgres` if the URL is set, else `memory`. |

Then `main` calls `Restore` when `Cursor > 0`, else `New`, then `Start`, then the script, unchanged. It drops the Wave 0A warning at `main.go:140` for the durable stores.

- [ ] **Failing tests:**
  - `TestLoadConfigStore` (`main_test.go`):
    - the defaults above;
    - `file` without a directory is refused;
    - `postgres` without a URL is refused;
    - `SYMBIOS_CHECKPOINT_EVERY_TICKS` values `0`, `601` and `x` are refused, and `10` is accepted.
  - `TestRuntimeRestartsFromAFileStore` (`cmd/runtime`, through `openLog`):
    - start on a temp dir, run 30 ticks of `dig-and-build.json`, abandon, reopen;
    - the second runtime's snapshot `tick` ≥ the last durable tick, its epoch differs, and `/events` shows `cold_start` at seq 1 and `restored` later.
  - Run `go test ./cmd/runtime/ -run 'LoadConfigStore|RestartsFromAFileStore'`. **Expected:** FAIL.
- [ ] **Implement** the selection above and `.env.example` lines for the three variables.
- [ ] **Smoke.**
  - Every runtime `smoke.sh` starts gets `SYMBIOS_STORE=file SYMBIOS_STORE_DIR="$WORK/<name>-store"`, so smoke never touches an operator store.
  - The breach runtime is then:
    1. run until `smoke-check.ts --breach-until-drain` sees a flow event with `wb_lake` at ≤ 5500 mm;
    2. killed with `kill -9`;
    3. restarted on the same store and port;
    4. checked with `smoke-check.ts --breach --restarted`.
  - `--restarted` keeps `breachCheck`'s command, G2, G3 and fingerprint checks, read from cursor 0 across the restart. It reads the pond from `/blocks`, since the quiet walk between the digs has passed. It adds:
    - exactly one `cold_start` (seq 1) and one `restored` `world_started`, with different epochs;
    - `restoredFromTick` ≥ the tick of the event before it;
    - seqs gapless;
    - two independent `ObserverClient`s each making a consistent read (snapshot, `/blocks`, snapshot) with equal epoch and fingerprints.
- [ ] **Run** the focused tests, `make test` and `make smoke`. **Expected:** PASS, with the restart time printed. Commit `runtime: durable store selection; smoke kills and restarts the breach mid-drain`.

### Task 9 · Gate: durable breach restart, live viewers, measurements, docs — Review: no

**Files.**
- Create `cmd/runtime/restart_test.go`.
- Modify:
  - `apps/web/src/scene/tools/check-live-blocks.ts` (`--store-dir`, and `--restart-mid-drain` with `--until-rest`);
  - `docs/adr/0008-persistence-and-migrations.md` (an amendment: D1–D4, D9, `0002`, retention);
  - `docs/adr/0004-action-lifecycle-and-determinism.md` (the kernel and v8, under "Determinism");
  - `docs/architecture.md` Appendix A.4 and A.6 (1B done, sqlc closed);
  - `AGENTS.md` (the Commands rows for `SYMBIOS_STORE` and the reset);
  - the roadmap (the W1 carries and the plan 4 → 1B item ticked, the per-body budget moved to W2);
  - the world-first plan (W1 boxes and ledger);
  - this plan's [Ledger](#ledger).

**Interfaces.** Consumes Tasks 1–8.

The gate splits in two:
- **CI part:**
  - `TestBreachRestartMidDrain` runs in `make test` on the file store, and on Postgres under `make db-test`;
  - the smoke restart (Task 8).
- **Manual part:** the headed two-viewer check.

All evidence goes into the Ledger.

- [ ] **Failing test.** `TestBreachRestartMidDrain`, with subtests `file` and `postgres` (the latter skipped without the URL):
  - Run `breach.json` uninterrupted on a memory log to rest (`restTicks`), recording `Hash()`, entities and `/blocks` fingerprint and bodies per tick.
  - The durable run stops at the first flow event showing `wb_lake` at ≤ 5500 mm and is abandoned. `Restore` gives a new epoch.
  - The resume hash equals the uninterrupted run's at the resume tick.
  - Continued to rest, the run gives:
    - bodies equal to `breachEndBodies`;
    - fingerprint and entities equal on every tick;
    - the log equal to the uninterrupted one with one `restored` inserted and later seqs + 1 (J2).
  - Run it. **Expected:** FAIL until the harness exists, then PASS.
- [ ] **Live viewers (manual, headed).** Run `pnpm --dir apps/web exec node src/scene/tools/check-live-blocks.ts --store-dir <tmp>`. Its restart now restores the store, so both viewers must also match the pre-stop block fingerprint.
  Then run it again with `--script scripts/examples/breach.json --until-rest --restart-mid-drain`. That restarts at the existing `wb_lake ≤ 5500 mm` moment. Both viewers must converge on the new epoch, match the snapshot at rest, and publish no reload after their new baseline. Record both `report.json` summaries in the Ledger.
- [ ] **Measure** on the M1 Max ("not established on the M2"):
  - commit p50 and p99 per store (memory, file, local Postgres) over the breach run;
  - checkpoint bytes and marshal time at the island start and mid-drain;
  - `Restore` time with a full 9-tick tail.

  Flag, without gating on it, a checkpoint tick above 25 ms p99 or an event tick above 5 ms p99, and tune `SYMBIOS_CHECKPOINT_EVERY_TICKS` in the Ledger if needed.
- [ ] **Docs** as listed in the Files above.
- [ ] **Run** `make ci` and `make db-test` (Postgres ≥ 16 local). **Expected:** PASS; record the commands and the real results. Per J3 (go-ahead given 2026-12-11), open the draft PR to `main` and record the CI run, or mark it not established. Commit `w1: gate — durable breach restart, live viewers, measurements, docs`.

## Ledger

- [x] 2026-12-10: drafted against `ee446cd` for Jérôme's review (J1–J3 open with assumed defaults).
- [x] 2026-12-11: approved by Jérôme with every default (J1–J4); the J3 draft PR has his go-ahead.
- [x] 2026-12-11: Tasks 1–9 on `world/w1-durable-kernel`: Task 1 `4adce54`, `ff359f2`; Task 2 `6393182`; Task 3 `62e7263`; Task 4 `284c3a6`, `b87d0be`; Task 5 `e63fc00`, `95eee92`, `b8d803c`; Task 6 `a1f109e`, `994b5b8`, `0b57483` (merged `dd28bd3`); Task 7 `f800248`; Task 8 `451d151`; Task 9, the commit that adds this line. Pre-flight rulings and review rulings are in the controller's `progress.md`.
- [x] 2026-12-11: gate, CI part. `TestBreachRestartMidDrain` (`cmd/runtime/restart_test.go`): the uninterrupted breach drains (`wb_lake` ≤ 5500 mm) at tick 1455 and rests at tick 10095 with 1679 events. The durable run is abandoned at tick 1455, cursor 71, one event past the tick-1450 checkpoint. `Restore` replays it and resumes at tick 1455 in a new epoch with the uninterrupted hash; continued to rest, fingerprint and entities are equal on every tick, the bodies equal `breachEndBodies`, and the log is the uninterrupted one with `world_started{restored}` at seq 72 and every later seq + 1. `file` passes under `make test` (~29 s); `postgres` passes under `make db-test` (~5 s) and is skipped without the URL. Carried Task 5 gaps, in `internal/runtime/restore_test.go`: `TestDoubleRestartReplaysTheFirstRunsEvents`, `TestAdmissionOnADefaultPeriodCheckpointTickRestores`, `TestRestoreRefusesAnotherProtocol`. `(*Runtime).StateHash()` added (pre-flight I6). The smoke's `kill -9` mid-drain restart passed in `make ci` (restarted in 505 ms; `replayedEvents` 52 from the tick-1200 checkpoint).
- [x] 2026-12-11: gate, manual part (headed Chrome, M1 Max). `check-live-blocks.ts --store-dir <tmp>` (`SYMBIOS_STORE=file`): 15 of 15 commands, 8 `blocks_changed` applied live by both viewers, 0 reloads; SIGTERM and restart in 413 ms, `runtime: restored` (70 events, tick 1760, the tick-1760 checkpoint, 0 replayed); both viewers converged on the new epoch in 774 ms and match the pre-stop fingerprint `ed0d3f6754a40428` at revision 68 (2 downloads each); 0 console errors, 0 failures. `--script scripts/examples/breach.json --until-rest --restart-mid-drain --store-dir <tmp>`: restarted after the drained moment (event 71, `wb_lake` 5496 mm) in 419 ms, `runtime: restored` (75 events, tick 1475, the tick-1470 checkpoint, 1 replayed); 4 of 4 commands, 1664 `blocks_changed` (1662 flow), lake lowest 5486 mm, at rest after 240 s at revision 1680, fingerprint `afa28ea61d91b38c`, 49 falls; each viewer matches the snapshot in the new epoch, holds 2 baselines (the last at event 79), applied 1601 edits live after it, 0 reloads, 2 downloads, falls 49 emitters as `/blocks`, drawn surface equal to `/blocks` for 8 of 8 bodies; 0 console errors, 0 failures.
- [x] 2026-12-11: measurements over the breach run to rest (10095 ticks; 1010 checkpoint commits, 843 event commits), M1 Max, **not established on the M2**. Local Postgres 18.7 with the macOS default `wal_sync_method = open_datasync`, which skips `F_FULLFSYNC`, so its numbers understate a power-safe commit.

  | Store | Commit, checkpoint p50 / p99 | Commit, events p50 / p99 | Tick, checkpoint p50 / p99 | Tick, events p50 / p99 |
  | - | - | - | - | - |
  | memory | 2 µs / 10 µs | 0 / 2 µs | 0.11 / 1.33 ms | 0.03 / 1.09 ms |
  | file | 20.1 / 28.6 ms | 4.6 / 9.1 ms | 20.7 / **29.5 ms** | 4.9 / **11.4 ms** |
  | postgres | 1.04 / 1.60 ms | 0.36 / 0.74 ms | 1.17 / 2.94 ms | 0.42 / 1.76 ms |

  Checkpoint state: 6,083 bytes at the island start (tick 0), marshal p50 28 µs; 12,376 bytes mid-drain (tick 1450), marshal p50 38 µs. `Restore` stopped at tick 1459, 9 ticks after the tick-1450 checkpoint (flows come every 5 ticks, so the durable tail ends at tick 1455: 1 event, 5 ticks replayed): p50 108 ms (memory), 107 ms (file, plus 1.8 ms to open), 114 ms (postgres). With a 600-tick period (tick-1200 checkpoint, 51 events, 255 ticks replayed): 111, 110 and 118 ms, so replay costs little and the fixed cost is the restore of the checkpoint itself.
  **Flags (not gating):** the file store's checkpoint tick is above 25 ms p99 (29.5 ms) and its event tick above 5 ms p99 (11.4 ms): fsync bound, since the marshal is under 0.1 ms. Memory and Postgres are within both. `SYMBIOS_CHECKPOINT_EVERY_TICKS` stays 10: a longer period makes the file store's slow ticks rarer but not shorter, the file store serves development (J1), and at real time a 100 ms tick holds either. Measured with an uncommitted harness (`go test -overlay`), recorded in the Task 9 report.
- [x] 2026-12-11: `make ci` passed (`make test` and `make smoke`) and `make db-test` passed on a throwaway local Postgres 18.7 (removed afterwards).
- [ ] Whole-branch review.
- [x] J3: the draft PR to `main` and its CI run (`make db-test` in CI): draft PR #3. Its CI is green: job "test" passed in 5m44s (Actions run 48707341985), and GitGuardian passed.
