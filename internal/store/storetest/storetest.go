// Package storetest gives Postgres tests a fresh, migrated schema (pre-flight
// ruling I5). It is a non-test package so tests outside internal/store (the
// runtime's parity test, cmd/runtime's restart test) share one helper.
package storetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/internal/store"
)

// Pool returns a pool bound to a fresh schema, migrated, and dropped at
// cleanup. Tests skip (visibly) unless SYMBIOS_TEST_DATABASE_URL is set; run
// them with `make db-test`.
func Pool(t testing.TB) *pgxpool.Pool {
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
		admin.Close()
		t.Fatal(err)
	}
	// Cleanups run last-in first-out: the pool closes before the drop.
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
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
	t.Cleanup(pool.Close)
	if _, err := store.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}
