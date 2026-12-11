package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/internal/budget"
	"symbios/internal/budget/budgettest"
	"symbios/internal/store"
	"symbios/internal/store/storetest"
)

// testPool is storetest.Pool (pre-flight ruling I5).
func testPool(t *testing.T) *pgxpool.Pool { return storetest.Pool(t) }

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
