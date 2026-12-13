package world

import (
	"cmp"
	"container/heap"
	"slices"
	"testing"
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
