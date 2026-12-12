package runtime

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

const (
	digAndBuildObservation        = "../../contracts/v1/fixtures/valid/Observation/dig-and-build.json"
	visibleDigAndBuildObservation = "../../contracts/v1/fixtures/valid/Observation/dig-and-build-visible.json"
)

// TestDigAndBuildObservationFixture pins what ent_000001 observes on the
// staged island at tick 0. The mocked mind uses the historical plan 4
// observation. The W3 view keeps the same dig within reach while hiding
// scenery and material locations behind opaque blocks.
func TestDigAndBuildObservationFixture(t *testing.T) {
	r, _ := stagedRuntime(t, stagedIsland(t))
	obs, err := r.Observe("ent_000001")
	if err != nil {
		t.Fatal(err)
	}
	if obs.Tick != 0 || obs.Blocks.Cell != stagedFeet {
		t.Fatalf("observed at tick %d from %+v, want tick 0 from %+v", obs.Tick, obs.Blocks.Cell, stagedFeet)
	}
	historical, _, err := readContract[contracts.Observation](digAndBuildObservation)
	if err != nil {
		t.Fatal(err)
	}
	dig := contracts.ObservedBlock{B: stagedDig, Material: "stone"}
	if !slices.Contains(historical.Blocks.Nearby, dig) || !slices.Contains(obs.Blocks.Nearby, dig) {
		t.Fatalf("both views must include the staged dig %+v", stagedDig)
	}
	if !slices.Contains(obs.Blocks.Nearest, contracts.NearestMaterial{Material: "meadow_grass", B: contracts.BlockPos{X: 271, Y: 16, Z: 268}}) {
		t.Fatalf("missing nearest visible meadow grass, got %v", obs.Blocks.Nearest)
	}
	if !slices.ContainsFunc(obs.Blocks.Nearest, func(n contracts.NearestMaterial) bool { return n.Material == "stone" }) {
		t.Fatalf("blocks.nearest %v has no stone", obs.Blocks.Nearest)
	}
	if want := r.state.TimeOfDay(); obs.Environment.TimeOfDay != contracts.UnitInterval(want) {
		t.Fatalf("time of day %v, want the state's %v", obs.Environment.TimeOfDay, want)
	}
	matchFixture(t, visibleDigAndBuildObservation, obs)
}

func TestObserveUnknownCreature(t *testing.T) {
	r, _ := stagedRuntime(t, stagedIsland(t))
	if _, err := r.Observe("ent_000099"); err == nil {
		t.Fatal("observed an unknown creature")
	}
}
