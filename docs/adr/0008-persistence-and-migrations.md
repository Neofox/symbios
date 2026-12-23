# ADR 0008: Persistence, migrations and the single writer

**Status:** Accepted (Wave 0A); amended 2026-12-11 by W1 (the durable world log, [below](#amended-2026-12-11-w1-the-durable-world-log)), which also closes the SQL tooling question. **Source:** docs/architecture.md §3 (Persistence). **Code:** `internal/store`.

## Decision

- **PostgreSQL** through `github.com/jackc/pgx/v5` (`pgxpool`). There is no ORM.
- **Migrations:** plain SQL files embedded with `embed` (`internal/store/migrations/NNNN_name.sql`).
  - `store.Migrate` applies every pending file, in order, in **one** transaction, and records each in `schema_migrations`. PostgreSQL DDL is transactional, so a failure applies nothing.
  - It runs under `pg_advisory_xact_lock`, so concurrent starters serialize.
  - It is idempotent; a test checks this.
- **Single writer per world:**
  - `store.AcquireWriter` takes the session-level `pg_try_advisory_lock(hashtextextended('symbios.writer.' || world_id, 0))` on a dedicated connection and holds it for the process lifetime.
  - A second runtime for the same world fails fast with `ErrWriterActive`; a test checks this.
  - Postgres releases the lock if the process dies.
- **0001 schema:**
  - `world_events`, primary key (`world_id`, `seq`): seqs are gapless and assigned in the commit transaction;
  - `commands`, primary key `command_id`: durable dedupe;
  - `checkpoints`, primary key (`world_id`, `tick`);
  - `usage_periods` and `usage_reservations`, until migration 0003: the ledger moved to the mind's own database ([ADR 0007](0007-credit-aware-usage-ledger.md)). The migration drops them only while they are empty.
  They are reserved for 1B, which owns their access code and may amend them with a new migration.
- **Transaction rule for 1B:** one transaction holds the checkpoint, the accepted or completed command rows and the events that a tick produced. Broadcast happens after commit (ADR 0005). Checkpoints are written about once per second; benchmark and tune.
- **Tests:**
  - Store tests run against a real Postgres when `SYMBIOS_TEST_DATABASE_URL` is set. Each test creates and drops its own schema through `search_path`.
  - Without the variable they skip.
  - `make db-test` refuses to run without the URL; CI provides a Postgres service.

## Consequences

- No migration tool binary to install or pin. Rollbacks are forward-only, by writing a new migration.
- Hand-written SQL for now. The query surface in 0A is about 10 statements.

## Alternatives

- goose or golang-migrate: either would work. A tool is not worth adding for one migration.
- sqlc: a good fit once 1B adds dozens of queries. Deferred to 1B (open decision below).

## Open

- ~~Should 1B adopt sqlc (generated, type-checked queries) or stay with hand-written pgx?~~ Decided by W1 (D9, below): hand-written pgx.
- Retention for telemetry, and sizing for seven days and beyond. W1 settled the world log's retention (below): events are never pruned and each world keeps its newest 3 checkpoints.

## Amended 2026-12-11 (W1: the durable world log)

W1 ([plan](../superpowers/plans/2026-12-11-world-1-durable-kernel.md), decisions D1–D9) implements the 1B transaction rule above. The runtime writes through one `runtime.EventLog` with three stores that pass one conformance suite (`internal/runtime/logtest`): the Postgres `store.WorldLog`, the file store `internal/store/filelog` (development, World Lab and the smoke test) and the in-memory log (tests). `cmd/runtime` picks it with `SYMBIOS_STORE`: `postgres` by default whenever `SYMBIOS_DATABASE_URL` is set, otherwise `memory`, which says so at startup.

- **D1, restart replays the tail.** Restart restores the latest checkpoint and re-steps the world through the log's tail, re-submitting each journaled admission at its place in the seq order. It compares every regenerated event with the logged one (seq, tick, sim time, actor, subjects, correlation, payload; never wall time) and refuses a difference with `ErrReplayDiverged`, naming the seq. The world resumes at the log's last durable tick in a new epoch, and `Start` commits `world_started {mode: restored, restoredFromTick}`.
- **D2, seqs before writes.** The runtime assigns seqs from the log's cursor + 1 and stamps blocks and commands on the staged state before anything is written, then hands the log one `Commit` per tick: its events, its command rows and, when due, its checkpoint. A stamp failure writes nothing. A log refuses a commit whose first seq is not its cursor + 1 (`ErrNotNextSeq`).
- **D3, a failed commit stops the runtime.** The staged state is dropped and every later call returns `ErrRuntimeFailed`. The commit may have landed with its acknowledgement lost, so it is never retried under the same seqs: the process exits and the restart replays it. A commit runs under `context.WithoutCancel`, bounded by `runtime.Config.CommitTimeout` (default 5 s): a stalled store fails the commit like any other, so the process exits rather than freezing. The file store's fsync ignores the deadline.
- **D4, when checkpoints are written.** Inside the step commit of every tick with `tick % SYMBIOS_CHECKPOINT_EVERY_TICKS == 0` (default 10, about once a second), and in the cold start's `world_started` commit (tick 0), so every log names its bundle, schedule and protocol from seq 1. Admissions, pauses and a restored start never carry one. A clean stop writes nothing extra: shutdown and a crash take the same path.
- **D9, SQL stays hand-written pgx.** W1 adds about 8 statements, below the threshold of about 20 for sqlc.
- **Migration `0002_world_log`** adds `commands.first_seq`, the seq of the first event a command's admission produced (NULL on a row first stored by an update), and the index `commands_admissions (world_id, first_seq)`. Restart replays the admissions after a checkpoint's cursor in `first_seq` order. Checkpoint rows store `format_version` 8 (`world.CheckpointVersion`) and the checkpoint's `event_cursor`.
- **Retention.** Events are never pruned. Each world keeps its newest 3 checkpoints (all three stores). A duplicate command whose record the in-memory book pruned (after 864,000 ticks) is answered from its durable row (ADR 0004).
- **Refuse, never repair (D8).** Replay divergence, another bundle, another schedule, another protocol and a v7 checkpoint each refuse to start and leave the log untouched. To start over, the operator gives a fresh store: a new `SYMBIOS_STORE_DIR`, or the `DELETE` in `AGENTS.md`.
- **The writer lock** is unchanged: `AcquireWriter` for Postgres (database-wide per world ID, so two schemas on one database share it), and a lock file for the file store (`filelog.ErrLocked`).
- **Durability on macOS:** Postgres needs `wal_sync_method = fsync_writethrough` for a commit to survive power loss; the Wave 2 host setup sets it on the M2. The file store fsyncs its journal, checkpoint files and directory.
- **Measured** on the M1 Max and not established on the M2: see the plan's Ledger (commit p50 and p99 per store, checkpoint size and marshal time, `Restore` time).
