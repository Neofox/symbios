package runtime

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world"
)

func installedIsland(t *testing.T) (worldDir, assetDir string) {
	t.Helper()
	worldDir, assetDir = t.TempDir(), t.TempDir()
	for _, f := range []struct{ from, to, name string }{
		{"../../worlds/island", worldDir, "manifest.json"},
		{"../../worlds/island", worldDir, "entities.json"},
		{"../../assets/runtime", assetDir, "manifest.json"},

		{"../../assets/runtime", assetDir, "world/island.blocks.json.gz"},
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

func (checkSystem) Cadence(*world.State) int { return 1 }
func (checkSystem) Dirty(*world.State) []int { return nil }

// Spec declares what Navigation reads (the blocks, the entities' boxes and
// the walking-blocking scenery) and no writes: it runs before actions.
func (checkSystem) Spec() world.SystemSpec {
	return world.SystemSpec{Version: 1, Reads: []world.Facet{world.FacetBlocks, world.FacetEntities, world.FacetScenery}}
}

func TestInstalledBlocksReachRuntimeSystems(t *testing.T) {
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
		start := world.Cell{X: 257, Y: 29, Z: 261}
		porch := world.Cell{X: 236, Y: 29, Z: 270}
		if len(nav.Route(start, porch)) == 0 {
			t.Fatal("missing route to the cottage's front step")
		}
		if nav.Standable(world.Cell{X: 232, Y: 29, Z: 272}) {
			t.Fatal("the cottage's corner did not block")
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
		{"missing catalog", "catalog", "", ""},
		{"mismatched catalog version", "catalog", `"2.0.0"`, `"9.9.9"`},
		{"incompatible protocol", "manifest", `"protocolVersion": "` + string(contracts.CurrentProtocolVersion) + `"`, `"protocolVersion": "9.9.9"`},
		{"missing seed", "seed", "", ""},
		{"unregistered seed asset", "seed", `"furniture.bed"`, `"furniture.missing"`},
		{"invalid seed envelope", "seed", `"entities"`, `"entites"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			worldDir, assetDir := installedIsland(t)
			path := map[string]string{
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
			if tc.input == "manifest" {
				if _, _, err := LoadLabSeed(worldDir); err == nil {
					t.Fatal("accepted an incompatible lab seed manifest")
				}
			}
		})
	}
}

func rewriteExport(t *testing.T, path string, raw []byte, level int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gzip.NewWriterLevel(f, level)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err = g.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}
func exportBytes(t *testing.T, path string) []byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	raw, err := io.ReadAll(g)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func TestInstalledWorldRejectsInvalidExport(t *testing.T) {
	for _, name := range []string{"missing", "cursor", "epoch", "revision", "world", "fingerprint", "size", "plants"} {
		t.Run(name, func(t *testing.T) {
			wd, ad := installedIsland(t)
			p := filepath.Join(ad, "world/island.blocks.json.gz")
			raw := exportBytes(t, p)
			var w contracts.BlockWorld
			if err := json.Unmarshal(raw, &w); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "missing":
				if err := os.Remove(p); err != nil {
					t.Fatal(err)
				}
			case "size":
				rewriteExport(t, p, append(raw, bytes.Repeat([]byte(" "), (32<<20)+1-len(raw))...), 1)
			default:
				switch name {
				case "cursor":
					w.EventCursor = 1
				case "epoch":
					e := contracts.Epoch("ep_00000000000000000000000001")
					w.Epoch = &e
				case "revision":
					w.Chunks[0].Revision = 1
				case "world":
					w.WorldID = "wld_else"
				case "plants":
					// A self-consistent digest does not prove the download matches
					// the declared founders.
					w.Plants[0].Condition = "wilted"
					bt.Reseal(&w)
					if err := blocks.VerifyFingerprints(w); err != nil {
						t.Fatal(err)
					}
				case "fingerprint":
					w.Chunks[0].Fingerprint = "0000000000000000"
				}
				raw, err := json.Marshal(w)
				if err != nil {
					t.Fatal(err)
				}
				rewriteExport(t, p, raw, 1)
			}
			if _, err := LoadWorld(wd, ad); err == nil {
				t.Fatal("invalid export accepted")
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
		filepath.Join(assetDir, "world/island.blocks.json.gz"),
		filepath.Join(assetDir, "manifest.json"),
	}
	var parts [][]byte
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Ext(path) == ".gz" {
			b = exportBytes(t, path)
			rewriteExport(t, path, b, gzip.BestSpeed)
			again, err := LoadWorld(worldDir, assetDir)
			if err != nil || again.Bundle.ID() != data.Bundle.ID() {
				t.Fatal("recompression changed identity", err)
			}
		}
		parts = append(parts, b)
	}
	if got, want := data.Bundle.ID(), bundleID(world.NavigationRulesVersion, parts[0], parts[1], parts[2]); got != want {
		t.Fatalf("installed bundle %s, want %s", got, want)
	}

	// Each whitespace edit leaves the decoded values identical.
	previous := data.Bundle.ID()
	for i, path := range files {
		if filepath.Ext(path) == ".gz" {
			rewriteExport(t, path, append(parts[i], 10), gzip.BestCompression)
		} else if err := os.WriteFile(path, append(parts[i], '\n'), 0644); err != nil {
			t.Fatal(err)
		}
		updated, err := LoadWorld(worldDir, assetDir)
		if err != nil {
			t.Fatal(err)
		}
		if updated.Bundle.ID() == previous {
			t.Fatalf("editing %s did not change the bundle ID", path)
		}
		previous = updated.Bundle.ID()
	}
}

// The navigation rules version enters every bundle ID. Plan 6's ladders
// (climbable objects as standing positions, vertical edges between them)
// moved it to v3, so a durable world from v2 needs a fresh store.
func TestNavigationRulesVersionPinned(t *testing.T) {
	if world.NavigationRulesVersion != "symbios-navigation-v3" {
		t.Fatalf("navigation rules %s, pinned symbios-navigation-v3", world.NavigationRulesVersion)
	}
}

func TestBundleIDFraming(t *testing.T) {
	id := bundleID("symbios-navigation-v2", []byte("ab"), []byte("c"), []byte("d"))
	if id != "e2717f99b1276213a1a12a4554d6156dabe24418f82680512c6a1926d6bb0817" {
		t.Fatalf("wrong SHA-256 digest for length-prefixed bundle: %s", id)
	}
	if id == bundleID("symbios-navigation-v2", []byte("a"), []byte("bc"), []byte("d")) {
		t.Fatal("ambiguous file boundaries")
	}
	if id == bundleID("symbios-navigation-v3", []byte("ab"), []byte("c"), []byte("d")) {
		t.Fatal("navigation rules version missing from digest")
	}
}

func TestRuntimeRejectsMismatchedBundleManifest(t *testing.T) {
	data, err := LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	data.Manifest.WorldID = "wld_other"
	if _, err = New(Config{}, data, nil, NewMemoryEventLog()); err == nil {
		t.Fatal("mismatched bundle accepted")
	}
}

// The island sea sits at 375 mm. The generic validators accept any level, so
// the loader pins it for the island only: a self-consistent export (valid
// fingerprints) with another sea level must still be refused.
func TestInstalledWorldRejectsWrongSeaLevel(t *testing.T) {
	wd, ad := installedIsland(t)
	p := filepath.Join(ad, "world/island.blocks.json.gz")
	var w contracts.BlockWorld
	if err := json.Unmarshal(exportBytes(t, p), &w); err != nil {
		t.Fatal(err)
	}
	sea := -1
	for i := range w.Water {
		if w.Water[i].ID == "wb_sea" {
			sea = i
		}
	}
	if sea < 0 || w.Water[sea].LevelMm != 375 {
		t.Fatalf("committed island sea = %d, want wb_sea at 375 mm", sea)
	}
	w.Water[sea].LevelMm = 376
	count := (w.Volume.Size.X / w.Volume.ChunkSize) * (w.Volume.Size.Y / w.Volume.ChunkSize) * (w.Volume.Size.Z / w.Volume.ChunkSize)
	fps := make([]string, count)
	for _, c := range w.Chunks {
		fps[c.I] = c.Fingerprint
	}
	w.Fingerprint = blocks.WorldFingerprint(fps, w.Water, w.Props, w.Plants, nil)
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	rewriteExport(t, p, raw, 1)
	_, err = LoadWorld(wd, ad)
	if err == nil || !strings.Contains(err.Error(), "375") {
		t.Fatalf("LoadWorld err = %v, want a refusal naming the 375 mm island sea", err)
	}
}
