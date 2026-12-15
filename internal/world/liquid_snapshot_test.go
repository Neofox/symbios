package world

import (
	"reflect"
	"testing"

	bt "symbios/internal/blocks/blockstest"
)

// Start with a settled fall. A fork and a restore must see a change of
// receiver level without altering the parent's unchanged opening list.
func TestLiquidOpeningAcrossFork(t *testing.T) {
	s := pairWorld(t, 2250)
	stepToWater(t, s)
	stepToWater(t, s)
	opening := s.newLiquidTick(liquidLimits{}).before
	if len(opening[0].Falls) == 0 {
		t.Fatal("fixture lost its fall")
	}
	fork, restored := s.Clone(), requireRestores(t, s, "steady fall")
	for _, branch := range []*State{fork, restored} {
		branch.editCell(Cell{14, 2, 10}, bt.Stone)
		if got := branch.newLiquidTick(liquidLimits{}).before; len(got[0].Falls) != 0 || !reflect.DeepEqual(got, branch.volume.Water()) {
			t.Fatal("stale body list after edit")
		}
		stepToWater(t, branch)
		if got := branch.newLiquidTick(liquidLimits{}).before; !reflect.DeepEqual(got, branch.volume.Water()) {
			t.Fatal("stale body list after merge")
		}
	}
	if mustHash(t, fork) != mustHash(t, restored) {
		t.Fatal("fork and restore diverged")
	}
	if !reflect.DeepEqual(opening, s.volume.Water()) || !reflect.DeepEqual(opening, s.newLiquidTick(liquidLimits{}).before) {
		t.Fatal("a fork changed the parent")
	}
}

func BenchmarkSteadyFalls(b *testing.B) {
	s := combWorld(b)
	stepToWater(b, s)
	stepToWater(b, s)
	if len(bodyOf(b, s, "wb_up").Falls) != maxFalls {
		b.Fatal("expected a full list of falls")
	}
	var out StepOutput
	b.ReportAllocs()
	for b.Loop() {
		LiquidSystem{}.Step(s, &out)
	}
	if len(out.Events) != 0 {
		b.Fatal("unsettled fixture")
	}
}
