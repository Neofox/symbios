package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/generated/go/contracts"
	"symbios/internal/store"
	"symbios/internal/store/storetest"
)

// TestOpenLogPostgres runs the production Postgres path of openLog (final
// review Minor 2): its own pool on a fresh, empty schema, Migrate, the
// world's writer lock, OpenWorldLog, and a release that unlocks before it
// closes the pool. The advisory lock is database-wide, so the test uses a
// world of its own and never collides with internal/store's tests on
// wld_island.
func TestOpenLogPostgres(t *testing.T) {
	const world contracts.WorldID = "wld_openlog_test"
	url := storetest.URL(t)
	cfg := config{store: storePostgres, databaseURL: url}
	ctx := t.Context()

	events, release, err := openLog(ctx, cfg, world)
	if err != nil {
		t.Fatal(err)
	}
	released := false
	t.Cleanup(func() {
		if !released {
			release()
		}
	})
	if _, ok := events.(*store.WorldLog); !ok {
		t.Fatalf("openLog returned %T, want *store.WorldLog", events)
	}
	if c := events.Cursor(world); c != 0 {
		t.Fatalf("a fresh world's cursor is %d", c)
	}

	// An observer on the same schema: openLog migrated it, and holds the lock.
	observer, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(observer.Close)
	var tables int
	if err := observer.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_name IN ('world_events', 'commands', 'checkpoints')`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 3 {
		t.Fatalf("openLog's Migrate left %d of the 3 world log tables", tables)
	}
	if applied, err := store.Migrate(ctx, observer); err != nil || len(applied) != 0 {
		t.Fatalf("a migrate after openLog applied %v: %v", applied, err)
	}
	if _, err := store.AcquireWriter(ctx, observer, string(world)); !errors.Is(err, store.ErrWriterActive) {
		t.Fatalf("another writer while openLog holds the world: %v, want ErrWriterActive", err)
	}
	if _, _, err := openLog(ctx, cfg, world); !errors.Is(err, store.ErrWriterActive) {
		t.Fatalf("a second openLog: %v, want ErrWriterActive", err)
	}

	// The release unlocks, then closes the pool. Closed the other way round,
	// pool.Close waits forever for the lock's connection.
	done := make(chan struct{})
	go func() {
		release()
		close(done)
	}()
	select {
	case <-done:
		released = true
	case <-time.After(10 * time.Second):
		released = true // do not wait on it again at cleanup
		t.Fatal("openLog's release did not return: it closes the pool before it unlocks")
	}
	lock, err := store.AcquireWriter(ctx, observer, string(world))
	if err != nil {
		t.Fatalf("the world is still locked after openLog's release: %v", err)
	}
	if err := lock.Release(context.Background()); err != nil {
		t.Fatal(err)
	}

	// The world reopens on the same schema.
	_, release, err = openLog(ctx, cfg, world)
	if err != nil {
		t.Fatalf("reopen after release: %v", err)
	}
	release()
}
