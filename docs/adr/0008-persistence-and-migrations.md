# ADR 0008: Persistence, migrations and the single writer

**Status:** Accepted (Wave 0A); SQL tooling is open. **Source:** docs/architecture.md §3 (Persistence). **Code:** `internal/store`.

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
  - `usage_periods`;
  - `usage_reservations`.
  Only the usage tables are used in Wave 0A. The others are reserved for 1B, which owns their access code and may amend them with a new migration.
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

- Should 1B adopt sqlc (generated, type-checked queries) or stay with hand-written pgx? Recommendation: sqlc, if 1B's query count passes about 20.
- Retention for events, checkpoints and telemetry. Sizing for seven days and beyond.
