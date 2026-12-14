package world

import (
	"cmp"
	"container/heap"
	"maps"
	"slices"
	"testing"

	bt "symbios/internal/blocks/blockstest"
)

func TestRunoffWideFrontier(t *testing.T) {
	s := wideRunoff(t)
	if n := s.routeSurface(surfaceVisitLimit); n != surfaceVisitLimit {
		t.Fatal(n)
	}
	w := s.fields.Surface.Walk
	if w == nil || len(w.Beds) != surfaceVisitLimit || len(w.Frontier) == 0 {
		t.Fatal("expected a partly explored flat")
	}
	r := requireRestores(t, s, "wide flat")
	// A discarded branch must not mark columns on its parent.
	s.Clone().routeSurface(surfaceVisitLimit)
	for _, budget := range []int{1, 37, 5000, surfaceVisitLimit, surfaceVisitLimit} {
		n := s.routeSurface(budget)
		if n != r.routeSurface(budget) || mustHash(t, s) != mustHash(t, r) {
			t.Fatalf("diverged with budget %d", budget)
		}
	}
	if s.fields.Surface.Walk != nil || s.WaterBudget().ResidualML != 0 || s.filmML(Cell{64, 1, 48}) != 1000 {
		t.Fatal("flat did not settle in place")
	}
}

// Live ticks fork the world before writing. A balancing pass only reads
// the discovered beds. Its still-mutable heap and marks stay private.
func TestRunoffForkSharesBedPrefix(t *testing.T) {
	s := wideRunoff(t)
	s.routeSurface(surfaceVisitLimit)
	clone := s.Clone()
	clone.fields.detach()
	a, b := s.fields.Surface.Walk, clone.fields.Surface.Walk
	if &a.Beds[0] != &b.Beds[0] || cap(b.Beds) != len(b.Beds) {
		t.Fatal("expected an immutable shared prefix")
	}
	b.Beds = append(b.Beds, Cell{1, 2, 3})
	if &a.Beds[0] == &b.Beds[0] {
		t.Fatal("appending to the fork reused the parent buffer")
	}
	// Both branches keep exploring and balancing from the shared prefix.
	// Each must match an independent restore advanced by the same visits.
	s.routeSurface(surfaceVisitLimit)
	parent, fork := requireRestores(t, s, "parent"), s.Clone()
	forkRef := requireRestores(t, fork, "fork")
	for _, budget := range []int{1, 37, 5000, surfaceVisitLimit, surfaceVisitLimit, surfaceVisitLimit} {
		fork.routeSurface(budget)
		forkRef.routeSurface(budget)
		s.routeSurface(budget / 2)
		parent.routeSurface(budget / 2)
		if mustHash(t, s) != mustHash(t, parent) || mustHash(t, fork) != mustHash(t, forkRef) {
			t.Fatalf("branches crossed with budget %d", budget)
		}
	}
	for _, w := range []*State{s, fork} {
		for w.routeSurface(surfaceVisitLimit) > 0 {
		}
	}
	if mustHash(t, fork) != mustHash(t, s) {
		t.Fatal("branches settled differently from the same fork")
	}
}

// A closed 4 × 4 basin on stone at y1, walled at y2, holds a film of
// more than one 500 mm layer. Balancing lifts each finished bed into the
// next contour, whose heap and marks are never saved: restoring rebuilds
// them from Beds[:Donor].
func risingRunoff(t testing.TB) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Blocks.Volume.Size.X, m.Blocks.Volume.Size.Z = 16, 16
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		inside := x >= 6 && x <= 9 && z >= 6 && z <= 9
		ring := x >= 5 && x <= 10 && z >= 5 && z <= 10 && !inside
		if y == 1 || y == 2 && ring {
			return bt.Stone
		}
		return air
	}, nil)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	s.Tick = 3000
	bed := Cell{7, 1, 7}
	i, _ := s.fields.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
	p := s.fields.editPatch(i)
	ml := int64(16*surfaceLayerML + 40000)
	p.Beds = creditFilm(p.Beds, bedBalance{Bed: bed, FilmML: ml})
	s.fields.setActive(p.Key, true)
	s.fields.AdmittedRainML += ml
	requireSoilStep(t, s.exchangeSoil(300000))
	return s
}

func abovePending(s *State) bool {
	w := s.fields.Surface.Walk
	return w != nil && w.above != nil
}

func requireSameWalk(t *testing.T, got, want *surfaceWalk, at int) {
	t.Helper()
	for got != nil || want != nil {
		if (got == nil) != (want == nil) || got.Level != want.Level || !maps.Equal(got.seen, want.seen) ||
			!slices.Equal(got.Frontier, want.Frontier) || !slices.Equal(got.Beds, want.Beds) {
			t.Fatalf("at %d: walk marks or heap differ", at)
		}
		got, want = got.above, want.above
	}
}

// Restore at every visit while the next contour is pending. The rebuilt
// marks and heap match, and the continuation hashes match per call.
func TestRunoffRestoreWhileAbovePending(t *testing.T) {
	s := risingRunoff(t)
	pending := 0
	for visit := 0; s.routeSurface(1) == 1; visit++ {
		if !abovePending(s) {
			continue
		}
		pending++
		r := requireRestores(t, s, "above pending")
		requireSameWalk(t, r.fields.Surface.Walk, s.fields.Surface.Walk, visit)
		a := s.Clone()
		for n := 1; n > 0; {
			n = a.routeSurface(7)
			if r.routeSurface(7) != n || mustHash(t, a) != mustHash(t, r) {
				t.Fatalf("visit %d: continuation diverged", visit)
			}
		}
	}
	if pending < 8 || s.WaterBudget().ResidualML != 0 {
		t.Fatalf("expected a pending contour over many visits, got %d", pending)
	}
}

// A fork taken while the next contour is pending owns its own heap and
// marks. Advancing either branch leaves the other's walk untouched.
func TestRunoffForkWhileAbovePending(t *testing.T) {
	s := risingRunoff(t)
	for s.routeSurface(1) == 1 && !(abovePending(s) && s.fields.Surface.Walk.Donor >= 8) {
	}
	if !abovePending(s) {
		t.Fatal("never reached a pending contour")
	}
	parentRef, fork := requireRestores(t, s, "parent"), s.Clone()
	forkRef := requireRestores(t, fork, "fork")
	for _, budget := range []int{1, 3, 5, 40, surfaceVisitLimit} {
		fork.routeSurface(budget)
		forkRef.routeSurface(budget)
		requireSameWalk(t, s.fields.Surface.Walk, parentRef.fields.Surface.Walk, budget)
		requireSameWalk(t, fork.fields.Surface.Walk, forkRef.fields.Surface.Walk, budget)
		if mustHash(t, fork) != mustHash(t, forkRef) {
			t.Fatalf("fork diverged with budget %d", budget)
		}
	}
	for _, budget := range []int{2, 9, surfaceVisitLimit} {
		s.routeSurface(budget)
		parentRef.routeSurface(budget)
		requireSameWalk(t, s.fields.Surface.Walk, parentRef.fields.Surface.Walk, budget)
		if mustHash(t, s) != mustHash(t, parentRef) {
			t.Fatalf("parent diverged with budget %d", budget)
		}
	}
	for _, w := range []*State{s, fork} {
		for w.routeSurface(surfaceVisitLimit) > 0 {
		}
		if w.fields.Surface.Walk != nil || len(w.fields.Surface.Seeds) != 0 {
			t.Fatal("a branch did not settle")
		}
	}
	if mustHash(t, s) != mustHash(t, fork) {
		t.Fatal("branches settled differently from the same fork")
	}
}

func TestRunoffFrontierAllocations(t *testing.T) {
	s := wideRunoff(t)
	// Allow growth of the heap, visited set and bed list, but no boxed
	// cell allocation for every visit to a wide contour.
	n := testing.AllocsPerRun(3, func() {
		if visits := s.Clone().routeSurface(surfaceVisitLimit); visits != surfaceVisitLimit {
			t.Fatal(visits)
		}
	})
	if n >= surfaceVisitLimit {
		t.Fatalf("%.0f allocations for %d visits", n, surfaceVisitLimit)
	}
}

// Law 7 saves the array behind the priority queue. A different heap with
// the same pop order would still change hashes at intermediate ticks.
type referenceFrontier []Cell

func (h referenceFrontier) Len() int { return len(h) }
func (h referenceFrontier) Less(i, j int) bool {
	a, b := h[i], h[j]
	return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y)) < 0
}
func (h referenceFrontier) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *referenceFrontier) Push(x any)   { *h = append(*h, x.(Cell)) }
func (h *referenceFrontier) Pop() any {
	n := len(*h) - 1
	c := (*h)[n]
	*h = (*h)[:n]
	return c
}

func TestRunoffFrontierOrder(t *testing.T) {
	var got surfaceFrontier
	var want referenceFrontier
	pop := func() {
		t.Helper()
		if got.pop() != heap.Pop(&want).(Cell) || !slices.Equal(got, surfaceFrontier(want)) {
			t.Fatalf("after pop at size %d", len(got))
		}
	}
	for i := range 513 {
		c := Cell{X: i * 17 % 37, Y: i % 7, Z: i * 5 % 11}
		got.push(c)
		heap.Push(&want, c)
		if !slices.Equal(got, surfaceFrontier(want)) {
			t.Fatalf("after push %d", i)
		}
		if i%3 == 1 {
			pop()
		}
	}
	for len(got) > 0 {
		pop()
	}
}

func TestRunoffColumnMarks(t *testing.T) {
	w := surfaceWalk{seen: make(map[uint32]uint64)}
	for _, z := range []int{0, 1, 4095} {
		for _, x := range []int{0, 1, 30, 31, 32, 33, 63, 64, 4095} {
			c := Cell{x, 4, z}
			if w.contains(c) {
				t.Fatalf("column alias at %v", c)
			}
			w.mark(c, false)
			if !w.contains(c) || w.counted(c) {
				t.Fatalf("frontier %v already counted", c)
			}
			w.mark(c, true)
			if !w.counted(Cell{x, 0, z}) {
				t.Fatalf("missing count for %v", c)
			}
		}
	}
	for _, c := range []Cell{{-1, 0, 0}, {0, 0, -1}, {4096, 0, 0}, {0, 0, 4096}} {
		if w.contains(c) {
			t.Fatalf("edge wrapped at %v", c)
		}
	}
}
