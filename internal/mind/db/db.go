// Package db is the database of a creature's mind: the record of its life and
// the ledger of what its thoughts cost. The mind has it to itself, with a
// login that cannot read the world's (ADR 0028).
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/internal/pg"
)

//go:embed migrations/*.sql
var migrations embed.FS

var (
	// ErrLocked refuses a life that another program is living.
	ErrLocked = errors.New("db: another program lives this life")
	// ErrWorld refuses the world's own database.
	ErrWorld = errors.New("db: this is the world's database; a mind has one of its own")
)

// DB is the open database.
type DB struct{ pool *pgxpool.Pool }

// Open connects, and brings the tables up to date.
func Open(ctx context.Context, url string) (*DB, error) {
	pool, err := pg.Open(ctx, url)
	if err != nil {
		return nil, err
	}
	d := &DB{pool}
	if err := d.prepare(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return d, nil
}

func (d *DB) prepare(ctx context.Context) error {
	var world bool
	if err := d.pool.QueryRow(ctx, `SELECT to_regclass('world_events') IS NOT NULL`).Scan(&world); err != nil {
		return err
	}
	if world {
		return ErrWorld
	}
	_, err := pg.Migrate(ctx, d.pool, migrations)
	return err
}

// Close lets go of the database.
func (d *DB) Close() { d.pool.Close() }

// timeout bounds each write, so that a database that hangs stops the mind
// instead of letting it live on unrecorded.
const timeout = 10 * time.Second

// lock is a session that holds one life. Every write goes through it: when
// the session dies the writes fail, even before another program takes over.
func (d *DB) lock(ctx context.Context, life string) (*pgx.Conn, error) {
	conn, err := d.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	own := conn.Hijack()
	var ok bool
	if err := own.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1, 0))`, "symbios.life."+life).Scan(&ok); err != nil {
		return nil, errors.Join(err, own.Close(ctx))
	}
	if !ok {
		return nil, errors.Join(fmt.Errorf("%w: %s", ErrLocked, life), own.Close(ctx))
	}
	return own, nil
}
