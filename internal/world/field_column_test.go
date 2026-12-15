package world

import (
	"slices"
	"testing"

	bt "symbios/internal/blocks/blockstest"
)

// Compare the lookup with an exhaustive scan, including a partial patch
// at a negative origin, stacked supports, and a change to a full patch.
func TestFieldColumnsAfterDeckEdit(t *testing.T) {
	m, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, fieldTestFill, nil)
	check := func(s *State) {
		t.Helper()
		for _, p := range s.fields.Patches {
			for _, surface := range p.terrain {
				b := surface.bed
				got, col := s.fieldColumn(b.X, b.Z)
				var want []fieldSurface
				for _, a := range p.terrain {
					if a.bed.X == b.X && a.bed.Z == b.Z {
						want = append(want, a)
					}
				}
				if got != p || !slices.Equal(col, want) {
					t.Fatalf("column %v: got %v, want %v", b, col, want)
				}
				sample, ok := s.FieldAt(b)
				if !ok || sample.HasSoil != (surface.zone != 0) {
					t.Fatalf("wrong soil zone for %v", b)
				}
			}
		}
	}
	check(s)
	fork := s.Clone()
	deck := Cell{6, 4, 6}
	stampTerrain(t, fork, cellWrite{C: deck, M: bt.Plank})
	check(fork)
	check(requireRestores(t, fork, "added deck"))
	check(s)
	stampTerrain(t, fork, cellWrite{C: deck, M: air})
	check(fork)
}

func BenchmarkIslandFieldSamples(b *testing.B) {
	s := islandState(b)
	var beds []Cell
	for _, p := range s.plants.Records {
		beds = append(beds, cellOf(p.Support))
	}
	for b.Loop() {
		for _, bed := range beds {
			if _, ok := s.FieldAt(bed); !ok {
				b.Fatal(bed)
			}
		}
	}
	b.ReportMetric(float64(len(beds)), "samples/op")
}
