package runtime

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

const digAndBuildObservation = "../../contracts/v1/fixtures/valid/Observation/dig-and-build.json"

// TestDigAndBuildObservationFixture pins the island observation that other tests start from.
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
		{Material: "gravel", B: contracts.BlockPos{X: 288, Y: 26, Z: 225}},
		{Material: "loam", B: contracts.BlockPos{X: 290, Y: 22, Z: 245}},
		{Material: "meadow_grass", B: contracts.BlockPos{X: 287, Y: 21, Z: 252}},
		{Material: "path", B: contracts.BlockPos{X: 287, Y: 22, Z: 246}},
		{Material: "pond_bed", B: contracts.BlockPos{X: 288, Y: 21, Z: 245}},
		{Material: "sand", B: contracts.BlockPos{X: 287, Y: 21, Z: 260}},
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
	// Every prop within vision of the staged spot is in sight on the W2.2
	// island, so this observation has no hidden prop to leave out.
	if region := obs.Environment.Region; region == nil || *region != contracts.WeatherRegionNortheast {
		t.Fatalf("expected northeast weather, got %+v", obs.Environment)
	}
	// The named pond is a destination. Its visible marker cannot
	// grant a free drink at this dry spot.
	var pond bool
	for _, action := range obs.AvailableActions {
		switch action.Kind {
		case contracts.ActionKindDrink:
			t.Fatal("drink available at dry quarry")
		case contracts.ActionKindMoveTo:
			pond = slices.Contains(action.TargetEntityIDs, "ent_000014")
		}
	}
	if !pond {
		t.Fatal("missing pond destination")
	}
	matchFixture(t, digAndBuildObservation, obs)

	// The second fixture is the same creature just after the actual dig.
	// Keep the shared provider input at tick zero, before acquiring stone.
	script := NewCommandScript(stagedCommands()[:1])
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	pumpTicks(t, r, script, 100)
	after, err := r.Observe(obs.CreatureID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Workshop == nil || !slices.ContainsFunc(after.Workshop.Recipes, func(o contracts.RecipeOffer) bool {
		return o.RecipeID == "recipe.cobble" && len(o.StationEntityIDs) == 0 && slices.Equal(o.Inputs, []contracts.ItemStack{{ItemType: "block.stone", Quantity: 1}})
	}) {
		t.Fatal("missing hand recipe after digging", after.Workshop)
	}
	matchFixture(t, "../../contracts/v1/fixtures/valid/Observation/workshop.json", after)
}

func TestObserveUnknownCreature(t *testing.T) {
	r, _ := stagedRuntime(t, stagedIsland(t))
	if _, err := r.Observe("ent_000099"); err == nil {
		t.Fatal("observed an unknown creature")
	}
}
