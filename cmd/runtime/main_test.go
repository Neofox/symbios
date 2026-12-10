package main

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestStartupRequiresConfiguredBlockExport(t *testing.T) {
	assetDir := t.TempDir()
	catalog, err := os.ReadFile("../../assets/runtime/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(assetDir, "manifest.json"), catalog, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SYMBIOS_ASSET_DIR", assetDir)
	t.Setenv("SYMBIOS_COMMAND_FILE", "")
	t.Setenv("SYMBIOS_WORLD_DIR", "../../worlds/island")
	t.Setenv("SYMBIOS_ADDR", "127.0.0.1:0")
	t.Setenv("SYMBIOS_TIME_SCALE", "1")
	t.Setenv("SYMBIOS_ADMIN_TOKEN", "")
	// Stop before opening stores or listening even if block validation regresses.
	t.Setenv("SYMBIOS_PRICING_FILE", filepath.Join(t.TempDir(), "missing-pricing.json"))
	err = run(slog.Default())
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != filepath.Join(assetDir, "world", "island.blocks.json.gz") || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("startup against an missing block export returned %v", err)
	}
}

// TestProductionSystemsAreLiquids (plan 5, W9): production runs the liquids;
// runtime.New adds the action system after them.
func TestProductionSystemsAreLiquids(t *testing.T) {
	var names []string
	for _, s := range productionSystems() {
		names = append(names, s.Name())
	}
	if !slices.Equal(names, []string{"liquids"}) {
		t.Fatalf("production systems %v, want [liquids]", names)
	}
}
