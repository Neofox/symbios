package store_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/internal/budget"
	"symbios/internal/budget/budgettest"
	"symbios/internal/store"
)

// testPool returns a pool bound to a fresh schema, migrated, and dropped at
// cleanup. Tests skip (visibly) unless SYMBIOS_TEST_DATABASE_URL is set; run
// them with `make db-test`.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("SYMBIOS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SYMBIOS_TEST_DATABASE_URL not set; Postgres tests skipped (run `make db-test`)")
	}
	ctx := context.Background()
	var b [6]byte
	_, _ = rand.Read(b[:])
	schema := "t_" + hex.EncodeToString(b[:])
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.MaxConns = 16
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	if _, err := store.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestMigrateIsIdempotent(t *testing.T) {
	pool := testPool(t)
	applied, err := store.Migrate(context.Background(), pool)
	if err != nil || len(applied) != 0 {
		t.Fatalf("second migrate applied %v: %v", applied, err)
	}
}

func TestSingleWriterLock(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	a, err := store.AcquireWriter(ctx, pool, "wld_island")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AcquireWriter(ctx, pool, "wld_island"); !errors.Is(err, store.ErrWriterActive) {
		t.Fatalf("second writer must be refused, got %v", err)
	}
	other, err := store.AcquireWriter(ctx, pool, "wld_other")
	if err != nil {
		t.Fatalf("a different world must be lockable: %v", err)
	}
	_ = other.Release(ctx)
	if err := a.Release(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := store.AcquireWriter(ctx, pool, "wld_island")
	if err != nil {
		t.Fatalf("lock must be reacquirable after release: %v", err)
	}
	_ = b.Release(ctx)
}

func TestBudgetStoreConformance(t *testing.T) {
	budgettest.Run(t, func(t *testing.T) budget.Store { return store.NewBudgetStore(testPool(t)) })
}
