// Package store is the PostgreSQL persistence layer. The Go runtime is the
// only writer; one runtime process per world holds the writer lock.
//
// The creature's mind has a database of its own (internal/mind/db).
package store

import (
	"context"
	"embed"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/internal/pg"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Open connects a pool to the world's database.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) { return pg.Open(ctx, url) }

// Migrate brings the world's tables up to date.
func Migrate(ctx context.Context, pool *pgxpool.Pool) (applied []string, err error) {
	return pg.Migrate(ctx, pool, migrationFS)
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
