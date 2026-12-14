// Package storetest gives Postgres tests a fresh, migrated schema (pre-flight
// ruling I5). It is a non-test package so tests outside internal/store (the
// runtime's parity test, cmd/runtime's restart test) share one helper.
package storetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/internal/store"
)

// Pool returns a pool bound to a fresh schema, migrated, and dropped at
// cleanup. Tests skip (visibly) unless SYMBIOS_TEST_DATABASE_URL is set, and
// fail instead when SYMBIOS_TEST_DATABASE_REQUIRED is set; run them with
// `make db-test`.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url, schema := freshSchema(t)
	ctx := context.Background()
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

// URL returns a connection string for a fresh, empty schema (no migrations),
// dropped at cleanup, for code that opens its own pool from a URL. It skips
// like Pool.
func URL(t testing.TB) string {
	t.Helper()
	base, schema := freshSchema(t)
	if strings.HasPrefix(base, "postgres://") || strings.HasPrefix(base, "postgresql://") {
		u, err := url.Parse(base)
		if err != nil {
			t.Fatal("SYMBIOS_TEST_DATABASE_URL does not parse") // do not echo the URL
		}
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		return u.String()
	}
	return base + " search_path=" + schema // a key=value connection string
}

// freshSchema creates a schema with a random name, dropped at cleanup, and
// returns SYMBIOS_TEST_DATABASE_URL with it, or skips.
func freshSchema(t testing.TB) (string, string) {
	t.Helper()
	url := os.Getenv("SYMBIOS_TEST_DATABASE_URL")
	if url == "" {
		// CI and `make db-test` set SYMBIOS_TEST_DATABASE_REQUIRED so a lost
		// URL fails instead of skipping every Postgres test.
		if os.Getenv("SYMBIOS_TEST_DATABASE_REQUIRED") != "" {
			t.Fatal("SYMBIOS_TEST_DATABASE_REQUIRED is set but SYMBIOS_TEST_DATABASE_URL is not")
		}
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
	// Cleanups run last-in first-out: the pools close before the drop.
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	return url, schema
}
