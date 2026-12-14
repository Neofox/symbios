package world

import (
	"reflect"
	"testing"

	c "symbios/generated/go/contracts"
)

// AGENTS.md rule 4: two runs from the same seed and inputs give the same
// output at every tick and the same hash after every soil interval, when
// these systems change state. runTwice builds each world afresh.
func runTwice(t *testing.T, build func() *State, systems []System, intervals int) *State {
	t.Helper()
	a, b := build(), build()
	ka, kb := bindTestKernel(t, a, systems...), bindTestKernel(t, b, systems...)
	cadence := (SoilSystem{}).Cadence(a)
	for i := range intervals * cadence {
		oa, err := ka.Step(a)
		if err != nil {
			t.Fatal(err)
		}
		ob, err := kb.Step(b)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(oa, ob) || (i+1)%cadence == 0 && mustHash(t, a) != mustHash(t, b) {
			t.Fatalf("tick %d: two runs from one seed diverged", a.Tick)
		}
	}
	return a
}

func TestSoilDeterminism(t *testing.T) {
	build := func() *State {
		s := rootWorld(t, 500, 50, rootID)
		s.admitRain(c.WeatherRegionNorthwest, 25)
		return s
	}
	a := runTwice(t, build, []System{SoilSystem{}}, 12)
	if b := a.WaterBudget(); b.UptakeML == 0 || b.UptakeNutrients == 0 || b.ResidualML != 0 || b.NutrientResidual != 0 {
		t.Fatalf("soil did no balanced work: %+v", b)
	}
}

func TestVegetationDeterminism(t *testing.T) {
	t.Run("shared zone", func(t *testing.T) {
		// Two owners share one zone, so grants exercise ID order and the
		// rotation of fractional ties.
		build := func() *State { return rootWorld(t, 500, 50, "ent_aaa", "ent_bbb") }
		a := runTwice(t, build, []System{SoilSystem{}, VegetationSystem{}}, 24)
		if len(a.plants.Records) != 2 || a.plants.ProducedMass == 0 {
			t.Fatal("the founders never grew")
		}
		if err := a.checkPlantBalance(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("release", func(t *testing.T) {
		// A ripe parent releases its seeds through the vegetation stream.
		bed := blockPos(8, 1, 8)
		build := func() *State {
			s := seedWorld(t, c.SeedLot{Support: bed, Count: 4})
			seedParent(t, s, bed)
			return s
		}
		opening := build().plants.RNG.Uint64()
		a := runTwice(t, build, []System{SoilSystem{}, VegetationSystem{}}, 4)
		if a.plants.RNG.Uint64() == opening || len(a.plants.Lots) == 0 {
			t.Fatal("no seed left the parent through the random stream")
		}
		if err := a.checkPlantBalance(); err != nil {
			t.Fatal(err)
		}
	})
}
