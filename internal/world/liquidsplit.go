package world

import (
	"cmp"
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Splits (plan 5, W6, W7, B1, I4, I11, I12, M15). A cell that leaves a body,
// drained or built over, may cut the body in two. The local test reads the
// 3×3×3 box around the cell only: when the cell's same-body face-neighbours
// do not stay face-connected inside the box without it, each neighbour
// group's representative becomes a pending seed of the body, so every part of
// the body stays reachable from its anchor or a seed.
//
// Phase 4 of the liquid step then resolves the seeds with one multi-source
// search per body, from the seeds only (the anchor is not a source):
// round-robin, one visit at a time, at most the tick's visit budget over all
// bodies in ascending ID. Searches that meet join. A group whose queue is
// empty at its turn while another is open is a whole part: it becomes a new
// body, wb_f, holding LitersAt at the body's level (I4), and the rest keeps
// the ID, its anchor moving to the smallest open seed when the part held it.
// One group left means the body is connected: the seeds clear. Every part of
// a body with seeds holds a seed, so a body with one seed is connected too.
//
// The search is saved (checkpoint v7) and hashed: per group its queue and its
// visited cells as sorted half-open ranges of volume indices, in the
// round-robin order, the next group to visit first. Cuts restart the search.
// Growth extends the reached group's frontier; a bridge between reached
// groups invalidates the partition and restarts from the seeds.

// maxPendingSeeds is the schema's bound on a body's pending seeds: a cut that
// would need more is refused (a build) or waits with reason cap (a drain).
const maxPendingSeeds = 64

// splitState is one body's open search.
type splitState struct {
	Body   contracts.WaterBodyID `json:"body"`
	Groups []splitGroup          `json:"groups"`
}

// splitGroup is one search group: the cells it has still to visit, in order,
// and every cell it has reached, as ascending, disjoint, non-adjacent
// half-open ranges [from, to) of volume indices.
type splitGroup struct {
	Queue   []int64    `json:"queue"`
	Visited [][2]int64 `json:"visited"`
}

func (sp splitState) clone() splitState {
	out := splitState{Body: sp.Body, Groups: make([]splitGroup, len(sp.Groups))}
	for i, g := range sp.Groups {
		out.Groups[i] = splitGroup{Queue: slices.Clone(g.Queue), Visited: slices.Clone(g.Visited)}
	}
	return out
}

// freshSplit is a search of body id from each of its seeds, ascending.
func freshSplit(id contracts.WaterBodyID, seeds []int32) splitState {
	sp := splitState{Body: id, Groups: make([]splitGroup, len(seeds))}
	for i, c := range seeds {
		sp.Groups[i] = splitGroup{Queue: []int64{int64(c)}, Visited: [][2]int64{{int64(c), int64(c) + 1}}}
	}
	return sp
}

// splitAt is the index of body id's search in the run, and whether it has
// one.
func (r *liquidRun) splitAt(id contracts.WaterBodyID) (int, bool) {
	return slices.BinarySearchFunc(r.splits, id, func(sp splitState, id contracts.WaterBodyID) int { return cmp.Compare(sp.Body, id) })
}

// dropSplit ends body id's search, if it has one.
func (r *liquidRun) dropSplit(id contracts.WaterBodyID) {
	if j, found := r.splitAt(id); found {
		r.splits = slices.Delete(slices.Clone(r.splits), j, j+1)
	}
}

// localCut is the local split test for cell c leaving body b (W6): the
// representatives, ascending by volume index, of the groups of c's same-body
// face-neighbours that are face-connected inside the 3×3×3 box around c
// without c, or none when they are one group. A group's representative is its
// smallest-index face-neighbour of c. It reads the 26 cells of the box.
func localCut(s *State, c Cell, b bodySlot) []Cell {
	x := s.liquids.index
	at := func(dx, dy, dz int) int { return (dx + 1) + 3*((dy+1)+3*(dz+1)) }
	var in [27]bool
	for dz := -1; dz <= 1; dz++ {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dx != 0 || dy != 0 || dz != 0 {
					in[at(dx, dy, dz)] = x.slotAt(Cell{c.X + dx, c.Y + dy, c.Z + dz}) == b
				}
			}
		}
	}
	var group [27]int8
	var reps []Cell
	for _, f := range faces {
		k := at(f.X, f.Y, f.Z)
		if !in[k] || group[k] != 0 {
			continue
		}
		label := int8(len(reps) + 1)
		group[k] = label
		queue := []Cell{f}
		rep := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
		for len(queue) > 0 {
			d := queue[0]
			queue = queue[1:]
			if abs(d.X)+abs(d.Y)+abs(d.Z) == 1 {
				if n := (Cell{c.X + d.X, c.Y + d.Y, c.Z + d.Z}); x.index(n) < x.index(rep) {
					rep = n
				}
			}
			for _, g := range faces {
				e := Cell{d.X + g.X, d.Y + g.Y, d.Z + g.Z}
				if abs(e.X) > 1 || abs(e.Y) > 1 || abs(e.Z) > 1 {
					continue
				}
				if k := at(e.X, e.Y, e.Z); in[k] && group[k] == 0 {
					group[k] = label
					queue = append(queue, e)
				}
			}
		}
		reps = append(reps, rep)
	}
	if len(reps) < 2 {
		return nil
	}
	slices.SortFunc(reps, func(a, b Cell) int { return cmp.Compare(x.index(a), x.index(b)) })
	return reps
}

// cutSeeds is body b's seeds once cell c leaves it: its seeds less c, with
// the local test's representatives, and with c's smallest-index same-body
// face-neighbour when c was a seed whose neighbours stay one group. The
// caller keeps none of them when there is one (settled).
func cutSeeds(s *State, c Cell, b bodySlot) []int32 {
	x := s.liquids.index
	i := x.index(c)
	seeds := slices.Clone(x.pendingOf(b))
	j, was := slices.BinarySearch(seeds, i)
	if was {
		seeds = slices.Delete(seeds, j, j+1)
	}
	reps := localCut(s, c, b)
	if was && len(reps) == 0 {
		if n, ok := x.smallestNeighbour(c, b); ok {
			reps = []Cell{n}
		}
	}
	for _, r := range reps {
		seeds = append(seeds, x.index(r))
	}
	slices.Sort(seeds)
	return slices.Compact(seeds)
}

// settled is seeds as a body keeps them: none when there is one, since every
// part of a body with seeds holds one, so a single seed's part is the whole
// body.
func settled(seeds []int32) []int32 {
	if len(seeds) < 2 {
		return nil
	}
	return seeds
}

// cutFits reports whether cell c can leave body b within the seed bound
// (W6): the body holds fewer than 64 seeds and keeps at most 64 after the
// cut.
func (s *State) cutFits(c Cell, b bodySlot) bool {
	return len(s.liquids.index.pendingOf(b)) < maxPendingSeeds && len(cutSeeds(s, c, b)) <= maxPendingSeeds
}

// smallestNeighbour is c's smallest-index face-neighbour in body b.
func (x *liquidIndex) smallestNeighbour(c Cell, b bodySlot) (Cell, bool) {
	best := int32(-1)
	for _, f := range faces {
		if n := (Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}); x.slotAt(n) == b {
			if i := x.index(n); best < 0 || i < best {
				best = i
			}
		}
	}
	return x.cellAt(best), best >= 0
}

// pendingPos is body b's seeds as the body list holds them, nil for none.
func (x *liquidIndex) pendingPos(b bodySlot) []contracts.BlockPos {
	var out []contracts.BlockPos
	for _, i := range x.pendingOf(b) {
		out = append(out, posOf(x.cellAt(i)))
	}
	return out
}

// setSeeds gives body b its seeds and (re)starts its search from all of them,
// or ends it when it has none.
func (s *State) setSeeds(b bodySlot, seeds []int32) {
	x := s.liquids.index
	if len(seeds) > maxPendingSeeds {
		panic(fmt.Sprintf("world: body %s would hold %d pending seeds", x.idOf(b), len(seeds)))
	}
	x.setPending(b, seeds)
	run, id := s.runOf(x.liquidOf(b)), x.idOf(b)
	if len(seeds) == 0 {
		run.dropSplit(id)
		return
	}
	j, found := run.splitAt(id)
	run.splits = slices.Clone(run.splits)
	if found {
		run.splits[j] = freshSplit(id, seeds)
	} else {
		run.splits = slices.Insert(run.splits, j, freshSplit(id, seeds))
	}
}

// restartSplit restarts body b's search, if it has one, from all its seeds
// (M15). b may be 0.
func (s *State) restartSplit(b bodySlot) {
	if b == 0 {
		return
	}
	x := s.liquids.index
	run := s.runOf(x.liquidOf(b))
	if _, found := run.splitAt(x.idOf(b)); found {
		s.setSeeds(b, x.pendingOf(b))
	}
}

// extendSplit incorporates a newly occupied cell without losing progress on
// a disconnected basin. With no reached neighbour the ordinary frontier will
// discover it. With one reached group it belongs to that group, even if its
// queue had emptied at the body cap. Two reached groups now have a new path.
func (s *State) extendSplit(b bodySlot, c Cell) {
	if b == 0 {
		return
	}
	x := s.liquids.index
	run := s.runOf(x.liquidOf(b))
	j, ok := run.splitAt(x.idOf(b))
	if !ok {
		return
	}
	var reached *splitGroup
	for k := range run.splits[j].Groups {
		g := &run.splits[j].Groups[k]
		for _, f := range faces {
			n := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
			if x.slotAt(n) != b || !inRanges(g.Visited, int64(x.index(n))) {
				continue
			}
			if reached != nil {
				s.restartSplit(b)
				return
			}
			reached = g
			break
		}
	}
	if reached != nil {
		i := int64(x.index(c))
		reached.Queue = append(reached.Queue, i)
		// A single cell may extend either adjacent range, or join both.
		r := reached.Visited
		at, _ := slices.BinarySearchFunc(r, i, func(v [2]int64, i int64) int { return cmp.Compare(v[0], i) })
		left, right := at > 0 && r[at-1][1] == i, at < len(r) && r[at][0] == i+1
		switch {
		case left && right:
			r[at-1][1] = r[at][1]
			reached.Visited = slices.Delete(r, at, at+1)
		case left:
			r[at-1][1]++
		case right:
			r[at][0]--
		default:
			reached.Visited = slices.Insert(r, at, [2]int64{i, i + 1})
		}
	}
}

// mergeSeeds is the seeds of keep once gone merges into it: both bodies'
// seeds, and gone's anchor when gone has seeds, since the part that touches
// keep need not hold it.
func mergeSeeds(x *liquidIndex, keep, gone bodySlot) []int32 {
	seeds := slices.Concat(x.pendingOf(keep), x.pendingOf(gone))
	if len(x.pendingOf(gone)) > 0 {
		seeds = append(seeds, x.bodies[gone-1].anchor)
	}
	slices.Sort(seeds)
	return slices.Compact(seeds)
}

// mergeFits reports whether the merges a liquid write of material m at c into
// body b (0 for a body it forms) would leave the survivor within the seed
// bound. It follows fill's chain of merges in face order, as mergeBodies and
// mergeSeeds make them: each merge adds the absorbed body's seeds, and its
// anchor when it has seeds, whichever body survives. A body the write forms
// holds no seed, and the chain after it is counted as if each body it meets
// were absorbed, an upper bound.
func (s *State) mergeFits(c Cell, b bodySlot, m uint16) bool {
	x := s.liquids.index
	cur, n, seen := b, 0, []bodySlot{b}
	if b != 0 {
		n = len(x.pendingOf(b))
	}
	for _, f := range faces {
		d := x.slotAt(Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z})
		if d == 0 || slices.Contains(seen, d) || x.liquidOf(d) != m {
			continue
		}
		seen = append(seen, d)
		k := len(x.pendingOf(d))
		switch {
		case cur != 0 && s.outlives(d, cur):
			// cur is absorbed into d.
			if n > 0 {
				n++
			}
			n += k
			cur = d
		default:
			// d is absorbed into cur.
			n += k
			if k > 0 {
				n++
			}
		}
		if n < 2 {
			n = 0
		}
	}
	return n <= maxPendingSeeds
}

// splitPass is phase 4 for liquid spec: a body of the liquid with seeds and
// no search (a world file's) starts one, then each search runs in ascending
// body ID under the tick's visit budget.
func (t *liquidTick) splitPass(spec liquidSpec, run *liquidRun) {
	s, x := t.s, t.s.liquids.index
	for _, e := range x.byID {
		if x.liquidOf(e.slot) != spec.Material || len(x.pendingOf(e.slot)) == 0 {
			continue
		}
		if _, found := run.splitAt(e.id); !found {
			// A world file's seeds need not include the anchor's part: the
			// anchor joins them, as mergeSeeds adds an absorbed anchor, when
			// the bound leaves room (a file with 64 seeds keeps its own).
			seeds := slices.Clone(x.pendingOf(e.slot))
			if a := x.bodies[e.slot-1].anchor; !slices.Contains(seeds, a) && len(seeds) < maxPendingSeeds {
				seeds = append(seeds, a)
				slices.Sort(seeds)
			}
			s.setSeeds(e.slot, seeds)
		}
	}
	ids := make([]contracts.WaterBodyID, len(run.splits))
	for i, sp := range run.splits {
		ids[i] = sp.Body
	}
	for _, id := range ids {
		t.search(run, id)
	}
}

// searchGroup is a group of a running search. Its cells are its saved
// ranges and the cells it reached this step; a group joined into another
// names it.
type searchGroup struct {
	queue  []int32
	head   int
	ranges [][2]int64
	added  []int32
	into   *searchGroup
}

func (g *searchGroup) root() *searchGroup {
	for g.into != nil {
		g = g.into
	}
	return g
}

// search runs body id's search until it resolves, the budget is spent, or a
// part cannot form at the body bound (I11), and saves what is left.
func (t *liquidTick) search(run *liquidRun, id contracts.WaterBodyID) {
	s, x := t.s, t.s.liquids.index
	b, _ := x.slotOf(id)
	j, _ := run.splitAt(id)
	groups := make([]*searchGroup, len(run.splits[j].Groups))
	for k, g := range run.splits[j].Groups {
		q := make([]int32, len(g.Queue))
		for n, c := range g.Queue {
			q[n] = int32(c)
		}
		groups[k] = &searchGroup{queue: q, ranges: g.Visited}
	}
	fresh := map[int32]*searchGroup{} // a lookup only: never ranged over
	owner := func(i int32) *searchGroup {
		if g, ok := fresh[i]; ok {
			return g.root()
		}
		for _, g := range groups {
			if inRanges(g.ranges, int64(i)) {
				return g
			}
		}
		return nil
	}
	save := func() {
		sp := splitState{Body: id, Groups: make([]splitGroup, len(groups))}
		for k, g := range groups {
			q := make([]int64, len(g.queue)-g.head)
			for n, c := range g.queue[g.head:] {
				q[n] = int64(c)
			}
			sp.Groups[k] = splitGroup{Queue: q, Visited: unionRanges(g.ranges, rangesOf(g.added))}
		}
		j, _ := run.splitAt(id)
		run.splits = slices.Clone(run.splits)
		run.splits[j] = sp
	}
	for {
		if len(groups) < 2 {
			s.setSeeds(b, nil)
			return
		}
		g := groups[0]
		if g.head == len(g.queue) {
			if len(x.byID) >= maxLiquidBodies {
				save()
				return
			}
			groups = groups[1:]
			t.formPart(run, b, unionRanges(g.ranges, rangesOf(g.added)))
			continue
		}
		if t.visits >= t.limits.Visits {
			save()
			return
		}
		t.visits++
		c := x.cellAt(g.queue[g.head])
		g.head++
		for _, f := range faces {
			n := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
			if x.slotAt(n) != b {
				continue
			}
			i := x.index(n)
			switch o := owner(i); {
			case o == nil:
				fresh[i] = g
				g.added = append(g.added, i)
				g.queue = append(g.queue, i)
			case o != g:
				// The searches meet: o joins g, in g's place in the order.
				g.ranges = unionRanges(g.ranges, o.ranges)
				g.added = append(g.added, o.added...)
				g.queue = append(slices.Clone(g.queue[g.head:]), o.queue[o.head:]...)
				g.head = 0
				o.into = g
				groups = slices.DeleteFunc(groups, func(h *searchGroup) bool { return h == o })
			}
		}
		groups = append(groups[1:], g)
	}
}

// formPart makes visited, a whole part of body b, a new body (W6, I4, I12):
// wb_f numbered from nextBody, holding LitersAt at b's level over its cells,
// anchored at its smallest cell. A finite b keeps the remainder; a sea or a
// spring counts the part in seaOut or springOut. b drops the part's seeds,
// its anchor moves to its smallest open seed when the part held it, and each
// of its lips beside the part becomes the part's too and goes back to the
// dirty set.
func (t *liquidTick) formPart(run *liquidRun, b bodySlot, visited [][2]int64) {
	s, x := t.s, t.s.liquids.index
	level := x.levelOf(b)
	id := s.liquids.newFormedID()
	part := x.addBody(id, contracts.WaterBodyKindPool, x.liquidOf(b), level, 0, x.cellAt(int32(visited[0][0])))
	// A part of a pool keeps its ice and counts (liquids law 9).
	s.liquids.inheritIce(x.idOf(b), id)
	for _, r := range visited {
		for i := r[0]; i < r[1]; i++ {
			x.setSlot(x.cellAt(int32(i)), part)
		}
	}
	liters := geometricLiters(x, x.layers(part), level)
	if fixedLevel(x.kindOf(b)) {
		run.ledger.out(x.kindOf(b), liters)
	} else {
		// The part can hold no more than the body: rounding aside, its cells
		// hold at most what the body's hold at the level.
		liters = min(liters, x.litersOf(b))
		x.setBody(b, x.kindOf(b), level, x.litersOf(b)-liters)
	}
	x.setBody(part, contracts.WaterBodyKindPool, level, liters)
	seeds := slices.DeleteFunc(slices.Clone(x.pendingOf(b)), func(i int32) bool { return inRanges(visited, int64(i)) })
	x.setPending(b, seeds)
	if inRanges(visited, int64(x.bodies[b-1].anchor)) {
		x.setAnchor(b, x.cellAt(seeds[0]))
	}
	var moved []int32
	for _, i := range slices.Clone(x.lips(b)) {
		c := x.cellAt(i)
		if !x.beside(c, part) {
			continue
		}
		x.addLip(part, i)
		if !x.beside(c, b) {
			lips := x.lips(b)
			k, _ := slices.BinarySearch(lips, i)
			x.setLips(b, slices.Delete(slices.Clone(lips), k, k+1))
		}
		moved = append(moved, i)
	}
	run.dirty = mergeSorted(run.dirty, moved)
	s.relevel(part, true)
	s.relevel(b, true)
}

// geometricLiters is what cells, counted per layer, hold up to level (I4 as
// the Task 7 review amends it): LitersAt with every layer capped at a full
// layer, the top one included, so a part sealed below the level is full and
// no more.
func geometricLiters(x *liquidIndex, counts []int32, level int64) int64 {
	top := -1
	for y, n := range counts {
		if n > 0 {
			top = y
		}
	}
	if top < 0 {
		return 0
	}
	return blocks.LitersAt(x.baseMm, counts, min(level, x.bottom(top)+blocks.LayerMm))
}

// inRanges reports whether i lies in one of the ascending half-open ranges.
func inRanges(ranges [][2]int64, i int64) bool {
	j, _ := slices.BinarySearchFunc(ranges, i, func(r [2]int64, i int64) int {
		switch {
		case r[1] <= i:
			return -1
		case r[0] > i:
			return 1
		}
		return 0
	})
	return j < len(ranges) && ranges[j][0] <= i && i < ranges[j][1]
}

// rangesOf is cells, in any order and unique, as ascending half-open ranges.
func rangesOf(cells []int32) [][2]int64 {
	sorted := slices.Clone(cells)
	slices.Sort(sorted)
	var out [][2]int64
	for _, c := range sorted {
		if n := len(out); n > 0 && out[n-1][1] == int64(c) {
			out[n-1][1]++
			continue
		}
		out = append(out, [2]int64{int64(c), int64(c) + 1})
	}
	return out
}

// unionRanges is the union of two lists of disjoint ascending ranges, with
// touching ranges joined.
func unionRanges(a, b [][2]int64) [][2]int64 {
	all := slices.Concat(a, b)
	slices.SortFunc(all, func(p, q [2]int64) int { return cmp.Compare(p[0], q[0]) })
	var out [][2]int64
	for _, r := range all {
		if n := len(out); n > 0 && r[0] <= out[n-1][1] {
			out[n-1][1] = max(out[n-1][1], r[1])
			continue
		}
		out = append(out, r)
	}
	return out
}

// checkSplits refuses a liquid's saved searches that it could not have
// saved: each names a body of the liquid with seeds, ascending; has at least
// two groups; each group's ranges are ascending, disjoint, non-adjacent,
// non-empty cells of the body, no cell in two groups; its queue cells are
// its own; and every seed is a cell of a group.
func (s *State) checkSplits(spec liquidSpec, splits []splitState) error {
	x := s.liquids.index
	for k, sp := range splits {
		b, ok := x.slotOf(sp.Body)
		if !ok || x.liquidOf(b) != spec.Material || len(x.pendingOf(b)) == 0 || (k > 0 && splits[k-1].Body >= sp.Body) {
			return fmt.Errorf("world: checkpoint %s split of %s is out of order or names no body of the liquid with seeds", spec.Slug, sp.Body)
		}
		if len(sp.Groups) < 2 {
			return fmt.Errorf("world: checkpoint %s split of %s has %d groups", spec.Slug, sp.Body, len(sp.Groups))
		}
		var all [][2]int64
		for _, g := range sp.Groups {
			if len(g.Visited) == 0 {
				return fmt.Errorf("world: checkpoint %s split of %s has a group that reached no cell", spec.Slug, sp.Body)
			}
			for n, r := range g.Visited {
				if r[0] < 0 || r[1] <= r[0] || r[1] > int64(x.sx)*int64(x.sy)*int64(x.sz) || (n > 0 && r[0] <= g.Visited[n-1][1]) {
					return fmt.Errorf("world: checkpoint %s split of %s has ranges out of order", spec.Slug, sp.Body)
				}
				for i := r[0]; i < r[1]; i++ {
					if x.slotAt(x.cellAt(int32(i))) != b {
						return fmt.Errorf("world: checkpoint %s split of %s reached cell %d, not the body's", spec.Slug, sp.Body, i)
					}
				}
			}
			for _, i := range g.Queue {
				if !inRanges(g.Visited, i) {
					return fmt.Errorf("world: checkpoint %s split of %s queues cell %d its group did not reach", spec.Slug, sp.Body, i)
				}
			}
			all = append(all, g.Visited...)
		}
		slices.SortFunc(all, func(p, q [2]int64) int { return cmp.Compare(p[0], q[0]) })
		for n := 1; n < len(all); n++ {
			if all[n][0] < all[n-1][1] {
				return fmt.Errorf("world: checkpoint %s split of %s reaches a cell from two groups", spec.Slug, sp.Body)
			}
		}
		for _, i := range x.pendingOf(b) {
			if !inRanges(all, int64(i)) {
				return fmt.Errorf("world: checkpoint %s split of %s does not reach its seed %d", spec.Slug, sp.Body, i)
			}
		}
	}
	return nil
}
