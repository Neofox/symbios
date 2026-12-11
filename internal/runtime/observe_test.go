package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

const digAndBuildObservation = "../../contracts/v1/fixtures/valid/Observation/dig-and-build.json"

// TestDigAndBuildObservationFixture pins what ent_000001 observes on the
// staged island at tick 0: the first hop of the plan 4 fixture chain. The
// mind's dig-and-build proposal is drafted from this observation, so the
// staged dig must be one of its nearby blocks and stone one of its nearest
// materials.
func TestDigAndBuildObservationFixture(t *testing.T) {
	// This W0 fixture describes an installation without regional climate.
	worldDir, assetDir := installedIsland(t)
	path := filepath.Join(worldDir, "manifest.json")
	m, _, err := readContract[contracts.WorldManifest](path)
	if err != nil {
		t.Fatal(err)
	}
	m.Climate = nil
	raw, err := contracts.Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0644); err != nil {
		t.Fatal(err)
	}
	data, err := LoadWorld(worldDir, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := stagedRuntime(t, withCreatureAt(t, data, stagedFeet))
	obs, err := r.Observe("ent_000001")
	if err != nil {
		t.Fatal(err)
	}
	if obs.Tick != 0 || obs.Blocks.Cell != stagedFeet {
		t.Fatalf("observed at tick %d from %+v, want tick 0 from %+v", obs.Tick, obs.Blocks.Cell, stagedFeet)
	}
	if !slices.Contains(obs.Blocks.Nearby, contracts.ObservedBlock{B: stagedDig, Material: "stone"}) {
		t.Fatalf("the staged dig %+v is not in blocks.nearby %v", stagedDig, obs.Blocks.Nearby)
	}
	if !slices.ContainsFunc(obs.Blocks.Nearest, func(n contracts.NearestMaterial) bool { return n.Material == "stone" }) {
		t.Fatalf("blocks.nearest %v has no stone", obs.Blocks.Nearest)
	}
	if want := r.state.TimeOfDay(); obs.Environment.TimeOfDay != contracts.UnitInterval(want) {
		t.Fatalf("time of day %v, want the state's %v", obs.Environment.TimeOfDay, want)
	}
	matchFixture(t, digAndBuildObservation, obs)
}

func TestObserveUnknownCreature(t *testing.T) {
	r, _ := stagedRuntime(t, stagedIsland(t))
	if _, err := r.Observe("ent_000099"); err == nil {
		t.Fatal("observed an unknown creature")
	}
}
