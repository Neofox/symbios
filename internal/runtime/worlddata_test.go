package runtime

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

func installedIsland(t *testing.T) (worldDir, assetDir string) {
	t.Helper()
	worldDir, assetDir = t.TempDir(), t.TempDir()
	for _, f := range []struct{ from, to, name string }{
		{"../../worlds/island", worldDir, "manifest.json"},
		{"../../worlds/island", worldDir, "entities.json"},
		{"../../assets/runtime", assetDir, "manifest.json"},
		{"../../assets/runtime", assetDir, "terrain/island.json"},
	} {
		b, err := os.ReadFile(filepath.Join(f.from, f.name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(f.to, f.name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return worldDir, assetDir
}

type checkSystem func(*world.State)

func (checkSystem) Name() string { return "check navigation" }

func (f checkSystem) Step(s *world.State, _ *world.StepOutput) { f(s) }

func TestInstalledTerrainReachesRuntimeSystems(t *testing.T) {
	worldDir, assetDir := installedIsland(t)
	t.Chdir(t.TempDir())
	data, err := LoadWorld(worldDir, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	checked := false
	check := checkSystem(func(s *world.State) {
		nav, err := s.Navigation()
		if err != nil {
			t.Fatal(err)
		}
		spawn := contracts.GridCoord{X: 128, Z: 130}
		porch := contracts.GridCoord{X: 118, Z: 135}
		if route := nav.Route(spawn, porch); len(route) == 0 || route[0] != spawn || route[len(route)-1] != porch {
			t.Fatalf("missing route from spawn to porch: %v", route)
		}
		if nav.Passable(contracts.GridCoord{X: 118, Z: 136}) {
			t.Fatal("runtime navigation did not load the cabin from the seed")
		}
		checked = true
	})
	rt, err := New(Config{}, data, []world.System{check}, NewMemoryEventLog())
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Tick(context.Background()); err != nil || !checked {
		t.Fatalf("terrain check during tick: ran %v, err %v", checked, err)
	}
}

func TestInstalledWorldRejectsInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		name, input, from, to string
	}{
		{"missing terrain", "terrain", "", ""},
		{"unsupported terrain version", "terrain", `"version":3`, `"version":2`},
		{"unknown terrain field", "terrain", `"terrainId":`, `"typo":0,"terrainId":`},
		{"missing catalog", "catalog", "", ""},
		{"mismatched catalog version", "catalog", `"1.0.0"`, `"9.9.9"`},
		{"incompatible protocol", "manifest", `"protocolVersion": "` + string(contracts.CurrentProtocolVersion) + `"`, `"protocolVersion": "9.9.9"`},
		{"missing seed", "seed", "", ""},
		{"unregistered seed asset", "seed", `"structure.cabin.small"`, `"structure.cabin.missing"`},
		{"invalid seed envelope", "seed", `"entities"`, `"entites"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			worldDir, assetDir := installedIsland(t)
			path := map[string]string{
				"terrain":  filepath.Join(assetDir, "terrain/island.json"),
				"catalog":  filepath.Join(assetDir, "manifest.json"),
				"manifest": filepath.Join(worldDir, "manifest.json"),
				"seed":     filepath.Join(worldDir, "entities.json"),
			}[tc.input]
			if tc.from == "" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			} else {
				original, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				changed := bytes.Replace(original, []byte(tc.from), []byte(tc.to), 1)
				if bytes.Equal(original, changed) {
					t.Fatalf("fixture does not contain %s", tc.from)
				}
				if err := os.WriteFile(path, changed, 0644); err != nil {
					t.Fatal(err)
				}
			}
			data, err := LoadWorld(worldDir, assetDir)
			if err == nil {
				_, err = New(Config{}, data, nil, NewMemoryEventLog())
			}
			if err == nil {
				t.Fatal("invalid installation accepted")
			}
		})
	}
}

func TestInstalledBundleIDUsesExactFileBytes(t *testing.T) {
	worldDir, assetDir := installedIsland(t)
	data, err := LoadWorld(worldDir, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	files := []string{
		filepath.Join(worldDir, "manifest.json"),
		filepath.Join(assetDir, "terrain/island.json"),
		filepath.Join(assetDir, "manifest.json"),
	}
	var parts [][]byte
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, b)
	}
	if got, want := data.Terrain.BundleID(), bundleID(world.NavigationRulesVersion, parts[0], parts[1], parts[2]); got != want {
		t.Fatalf("installed bundle %s, want %s", got, want)
	}

	// Each whitespace edit leaves the decoded values identical.
	previous := data.Terrain.BundleID()
	for i, path := range files {
		if err := os.WriteFile(path, append(parts[i], '\n'), 0644); err != nil {
			t.Fatal(err)
		}
		updated, err := LoadWorld(worldDir, assetDir)
		if err != nil {
			t.Fatal(err)
		}
		if updated.Terrain.BundleID() == previous {
			t.Fatalf("editing %s did not change the bundle ID", path)
		}
		previous = updated.Terrain.BundleID()
	}
}

func TestBundleIDFraming(t *testing.T) {
	id := bundleID("symbios-navigation-v1", []byte("ab"), []byte("c"), []byte("d"))
	if id != "dd3161ae369e8ac392781b35141518262f96eed761d6456266a1f02e1429627b" {
		t.Fatalf("wrong SHA-256 digest for length-prefixed bundle: %s", id)
	}
	if id == bundleID("symbios-navigation-v1", []byte("a"), []byte("bc"), []byte("d")) {
		t.Fatal("ambiguous file boundaries")
	}
	if id == bundleID("symbios-navigation-v2", []byte("ab"), []byte("c"), []byte("d")) {
		t.Fatal("navigation rules version missing from digest")
	}
}
