package main

import (
	"errors"
	"io/fs"
	"log/slog"
	"path/filepath"
	"testing"
)

func TestStartupRequiresConfiguredTerrain(t *testing.T) {
	assetDir := t.TempDir()
	t.Setenv("SYMBIOS_ASSET_DIR", assetDir)
	t.Setenv("SYMBIOS_COMMAND_FILE", "")
	t.Setenv("SYMBIOS_WORLD_DIR", "../../worlds/island")
	t.Setenv("SYMBIOS_ADDR", "127.0.0.1:0")
	t.Setenv("SYMBIOS_TIME_SCALE", "1")
	t.Setenv("SYMBIOS_ADMIN_TOKEN", "")
	// Stop before opening stores or listening even if terrain validation regresses.
	t.Setenv("SYMBIOS_PRICING_FILE", filepath.Join(t.TempDir(), "missing-pricing.json"))
	err := run(slog.Default())
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != filepath.Join(assetDir, "terrain", "island.json") || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("startup against an empty installation returned %v", err)
	}
}
