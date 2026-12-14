package runtime

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

const digAndBuildObservation = "../../contracts/v1/fixtures/valid/Observation/dig-and-build-w5.json"

// TestDigAndBuildObservationFixture pins the live W5 island observation.
// The historical dig-and-build.json remains a valid, narrower input for
// the mocked mind's proposal tests.
func TestDigAndBuildObservationFixture(t *testing.T) {
	r, _ := stagedRuntime(t, stagedIsland(t))
	obs, err := r.Observe("ent_000001")
	if err != nil {
		t.Fatal(err)
	}
	if obs.Tick != 0 || obs.Blocks.Cell != stagedFeet {
		t.Fatalf("observed at tick %d from %+v, want tick 0 from %+v", obs.Tick, obs.Blocks.Cell, stagedFeet)
	}
	dig := contracts.ObservedBlock{B: stagedDig, Material: "stone"}
	if !slices.Contains(obs.Blocks.Nearby, dig) {
		t.Fatalf("missing staged dig %+v", stagedDig)
	}
	for _, want := range []contracts.NearestMaterial{
		{Material: "gravel", B: contracts.BlockPos{X: 296, Y: 20, Z: 233}},
		{Material: "grey_clay", B: contracts.BlockPos{X: 273, Y: 18, Z: 221}},
		{Material: "limestone", B: contracts.BlockPos{X: 267, Y: 21, Z: 211}},
		{Material: "loam", B: contracts.BlockPos{X: 296, Y: 21, Z: 233}},
		{Material: "meadow_grass", B: contracts.BlockPos{X: 271, Y: 16, Z: 268}},
		{Material: "peat", B: contracts.BlockPos{X: 273, Y: 19, Z: 221}},
	} {
		if !slices.Contains(obs.Blocks.Nearest, want) {
			t.Fatalf("missing nearest visible %+v, got %v", want, obs.Blocks.Nearest)
		}
	}
	if !slices.ContainsFunc(obs.Blocks.Nearest, func(n contracts.NearestMaterial) bool { return n.Material == "stone" }) {
		t.Fatalf("blocks.nearest %v has no stone", obs.Blocks.Nearest)
	}
	if want := r.state.TimeOfDay(); obs.Environment.TimeOfDay != contracts.UnitInterval(want) {
		t.Fatalf("time of day %v, want the state's %v", obs.Environment.TimeOfDay, want)
	}
	if slices.ContainsFunc(obs.Scenery, func(s contracts.ObservedScenery) bool { return s.ID == "scn_000680" }) {
		t.Fatal("observed scenery behind an opaque block")
	}
	if region := obs.Environment.Region; region == nil || *region != contracts.WeatherRegionNortheast {
		t.Fatalf("expected northeast weather, got %+v", obs.Environment)
	}
	matchFixture(t, digAndBuildObservation, obs)
}

func TestObserveUnknownCreature(t *testing.T) {
	r, _ := stagedRuntime(t, stagedIsland(t))
	if _, err := r.Observe("ent_000099"); err == nil {
		t.Fatal("observed an unknown creature")
	}
}
