// Package store is the PostgreSQL persistence layer. The Go runtime is the
// only writer; one runtime process per world holds the writer lock.
//
// Ownership: Wave 1B. Wave 0A provides migrations, the migration runner, the
// single-writer lock and the usage-ledger store (budget.Store).
package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// migrationLockKey serializes concurrent migrators (arbitrary constant).
const migrationLockKey = 0x53594d42494f53 // "SYMBIOS"

// Open connects a pool. Configure TLS and credentials in the URL; never log it.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("store: invalid database URL") // do not echo the URL
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("store: ping: %w", err)
	}
	return pool, nil
}

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, p := range entries {
		base := strings.TrimPrefix(p, "migrations/")
		num, _, ok := strings.Cut(base, "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil {
			return nil, fmt.Errorf("store: migration %s must be named NNNN_name.sql", base)
		}
		body, err := migrationFS.ReadFile(p)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: base, sql: string(body)})
	}
	slices.SortFunc(out, func(a, b migration) int { return a.version - b.version })
	for i := 1; i < len(out); i++ {
		if out[i].version == out[i-1].version {
			return nil, fmt.Errorf("store: duplicate migration version %d", out[i].version)
		}
	}
	return out, nil
}

// Migrate applies pending migrations in one transaction under an advisory
// lock. PostgreSQL DDL is transactional, so a failure applies nothing.
func Migrate(ctx context.Context, pool *pgxpool.Pool) (applied []string, err error) {
	ms, err := loadMigrations()
	if err != nil {
		return nil, err
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(migrationLockKey)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
			version integer PRIMARY KEY, name text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT version FROM schema_migrations`)
		if err != nil {
			return err
		}
		done, err := pgx.CollectRows(rows, pgx.RowTo[int32])
		if err != nil {
			return err
		}
		for _, m := range ms {
			if slices.Contains(done, int32(m.version)) {
				continue
			}
			if _, err := tx.Exec(ctx, m.sql); err != nil {
				return fmt.Errorf("store: migration %s: %w", m.name, err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version, name) VALUES ($1, $2)`, m.version, m.name); err != nil {
				return err
			}
			applied = append(applied, m.name)
		}
		return nil
	})
	return applied, err
}

// ErrWriterActive means another runtime already owns the world.
var ErrWriterActive = errors.New("store: another runtime holds the writer lock for this world")

// WriterLock is a session-level advisory lock held on a dedicated connection.
// PostgreSQL releases it automatically if the process dies.
type WriterLock struct {
	conn    *pgx.Conn
	pool    *pgxpool.Pool
	worldID string
}

// AcquireWriter takes the single-writer lock for a world or fails fast.
func AcquireWriter(ctx context.Context, pool *pgxpool.Pool, worldID string) (*WriterLock, error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	key := "symbios.writer." + worldID
	var ok bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1, 0))`, key).Scan(&ok); err != nil {
		// The server may have taken the lock before the reply failed.
		_ = conn.Hijack().Close(ctx)
		return nil, err
	}
	if !ok {
		conn.Release()
		return nil, ErrWriterActive
	}
	// Keep the session exclusively for writes. Reads can still borrow from
	// a one-connection pool, and this session can never return to it locked.
	return &WriterLock{conn: conn.Hijack(), pool: pool, worldID: worldID}, nil
}

// Release unlocks and closes the dedicated session after the last commit.
func (l *WriterLock) Release(ctx context.Context) error {
	defer l.conn.Close(ctx)
	_, err := l.conn.Exec(ctx, `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, "symbios.writer."+l.worldID)
	return err
}
