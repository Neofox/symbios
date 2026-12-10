package world

import (
	"cmp"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Phase 3 of the liquid step: the dirty-cell rule (plan 5, W2, W3, W5, W6,
// W13, I7–I11, I15, I16). The pass pops the liquid's dirty cells in
// ascending volume index (I10) and applies the rule to each:
//
//   - a cell of a body B at or above B's level drains (cutLiquid), unless
//     the cut would give B more than 64 seeds: it then waits with reason cap;
//   - a cell of B below its level queues its air face-neighbours below it;
//   - an air cell is classified (classify): it spreads, waits, or is a lip
//     that keeps or opens falls, merges with a body that is not lower, or
//     pours into its landing (I8);
//   - anything else leaves every lip set and changes nothing.
//
// Every write goes through the tick's cell batch, which sets the volume and
// the liquid index at once and feeds the written cell and its neighbours back
// into the queue, and is admitted by the tick's write and chunk budgets
// (W9, I31) first. A write the budget refuses ends the pass: its cell and the
// rest of the queue stay dirty for the next step. Merges (mergeBodies) and
// cuts (cutLiquid, both in liquidmerge.go) keep the index's bodies and
// anchors as the cells move, so the commit reads every body from the index.

// maxLiquidBodies is the schema's bound on water bodies (blocks' maxBodies):
// a pour that would make one more waits with reason cap (I11).
const maxLiquidBodies = 256

// liquidPass is one liquid's dirty-cell pass within a tick.
type liquidPass struct {
	t       *liquidTick
	spec    liquidSpec
	run     *liquidRun
	queue   cellQueue
	settled map[int32]struct{} // cells popped this step and not written since (I10)
	carry   []int32            // cells that stay dirty for the next step
}

type passOutcome uint8

const (
	settledCell passOutcome = iota // the rule is applied; the cell is settled
	staysDirty                     // the cell waits in the dirty set for the next step
	budgetSpent                    // a budget refused the cell's write: the pass ends
)

// dirtyPass is phase 3 for liquid spec: it expands the run's scans, sends its
// creature and cap waiters back, and pops the dirty set until it is empty or
// a budget is spent.
func (t *liquidTick) dirtyPass(spec liquidSpec, run *liquidRun) {
	s, x := t.s, t.s.liquids.index
	p := &liquidPass{t: t, spec: spec, run: run, settled: map[int32]struct{}{}}
	s.liquids.pass, s.liquids.reads = p, t.reads
	defer func() { s.liquids.pass, s.liquids.reads = nil, nil }()

	for _, i := range run.dirty {
		p.queue.push(i)
	}
	run.dirty = nil
	scans := run.scans
	run.scans = nil
	for _, sc := range scans {
		if b, ok := x.slotOf(sc.Body); ok {
			p.scanLayers(b, int(sc.Layer), int(sc.Layer))
		}
	}
	run.waiting = slices.DeleteFunc(run.waiting, func(w liquidWait) bool {
		if w.Reason == reasonDepth {
			return false
		}
		p.queue.push(int32(w.Cell))
		return true
	})

	for !p.queue.empty() {
		i := p.queue.pop()
		p.settled[i] = struct{}{}
		switch p.apply(i) {
		case staysDirty:
			p.carry = append(p.carry, i)
		case budgetSpent:
			p.carry = append(p.carry, i)
			p.carry = append(p.carry, p.queue.heap...)
			p.queue = cellQueue{}
		}
	}
	slices.Sort(p.carry)
	run.dirty = mergeSorted(run.dirty, slices.Compact(p.carry))
}

// apply is the dirty-cell rule for cell i.
func (p *liquidPass) apply(i int32) passOutcome {
	s, x, spec := p.t.s, p.t.s.liquids.index, p.spec
	c := x.cellAt(i)
	p.run.unwait(i)
	switch m := s.at(c); {
	case m == spec.Material:
		x.dropLip(i, 0)
		b := x.slotAt(c)
		level := x.levelOf(b)
		if x.bottom(c.Y) >= level {
			// Drain (W2): the level lies at or below the cell's bottom.
			if !s.cutFits(c, b) {
				p.run.wait(i, reasonCap)
				return settledCell
			}
			if !p.admit(c) {
				return budgetSpent
			}
			p.t.batch.write(cellWrite{C: c, M: air})
			s.cutLiquid(c, b)
			return settledCell
		}
		for _, f := range faces {
			n := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
			if x.inside(n) && x.bottom(n.Y) < level && s.at(n) == air {
				p.queueRule(x.index(n))
			}
		}
		return settledCell
	case m != air:
		// Solid, or another liquid (L2): a lip filled by a build leaves the
		// lip sets here (I15).
		x.dropLip(i, 0)
		return settledCell
	}
	f := s.classify(c, spec)
	switch f.Kind {
	case notFrontier:
		x.dropLip(i, 0)
	case waitCreature:
		x.dropLip(i, 0)
		p.run.wait(i, reasonCreature)
	case waitDepth:
		x.dropLip(i, 0)
		p.run.wait(i, reasonDepth)
	case spreads:
		x.dropLip(i, 0)
		if !s.mergeFits(c, f.Body, spec.Material) {
			p.run.wait(i, reasonCap)
			return settledCell
		}
		if !p.admit(c) {
			return budgetSpent
		}
		p.fill(c, f.Body)
	case lip:
		x.dropLip(i, f.Body)
		x.addLip(f.Body, i)
		return p.lip(c, f)
	}
	return settledCell
}

// lip is the lip row of the rule for lip cell c of claimant f.Body.
func (p *liquidPass) lip(c Cell, f frontier) passOutcome {
	s, x := p.t.s, p.t.s.liquids.index
	b, d := f.Body, f.Target
	switch {
	case d == b:
		// The trace returns to the claimant: no fall, nothing to pour. The
		// lip still counts in the spill until the air under it fills
		// (planSpill).
		return settledCell
	case d != 0 && x.levelOf(d) < x.levelOf(b):
		// D is lower: the commit lists the falls (I6).
		return settledCell
	case d != 0:
		// D is not lower (I7): one connecting write merges the two when the
		// cell under the lip holds D's liquid; otherwise the lip waits.
		if x.slotAt(Cell{c.X, c.Y - 1, c.Z}) != d {
			return staysDirty
		}
		if !s.mergeFits(c, b, p.spec.Material) {
			p.run.wait(x.index(c), reasonCap)
			return settledCell
		}
		if !p.admit(c) {
			return budgetSpent
		}
		p.fill(c, b)
		return settledCell
	}
	// The trace reached solid, another liquid or the floor: pour (I8).
	if s.creatureCell(f.Landing) {
		p.run.wait(x.index(c), reasonCreature)
		return settledCell
	}
	share, counted := p.pourShare(b, c)
	if !counted {
		// The lip lies above the claimant's level as the step began (I15):
		// it counts, and pours, from the next step.
		return staysDirty
	}
	if share <= 0 {
		return settledCell
	}
	if len(x.byID) >= maxLiquidBodies || !s.mergeFits(f.Landing, 0, p.spec.Material) {
		p.run.wait(x.index(c), reasonCap)
		return settledCell
	}
	if !p.admit(f.Landing) {
		return budgetSpent
	}
	if fixedLevel(x.kindOf(b)) {
		p.run.ledger.out(x.kindOf(b), share)
	} else {
		x.setBody(b, x.kindOf(b), x.levelOf(b), x.litersOf(b)-share)
		s.relevel(b)
	}
	id := s.liquids.newFormedID()
	level := levelWith(x.baseMm, nil, f.Landing.Y, share)
	formed := x.addBody(id, contracts.WaterBodyKindPool, p.spec.Material, level, share, f.Landing)
	p.fill(f.Landing, formed)
	return settledCell
}

// pourShare is lip c's own share of claimant b's spill (I8): the spill law
// over b's lips counted at its start-of-step level (I15), this lip included,
// with the spill level they give, divided evenly over the counted lips. A
// fixed-level body pours what it can emit less what phase 1 already sent
// through its falls this step. A lip's portion with no fall pours at its
// landing; the remainder of the division stays in the body. counted is false
// when c itself does not count.
func (p *liquidPass) pourShare(b bodySlot, c Cell) (share int64, counted bool) {
	x := p.t.s.liquids.index
	start := p.t.startLevel(b)
	if !x.countsAt(c, start) {
		return 0, false
	}
	var lipCells int64
	lowest := c.Y
	for _, i := range x.lips(b) {
		if l := x.cellAt(i); x.countsAt(l, start) {
			lipCells++
			lowest = min(lowest, l.Y)
		}
	}
	var m int64
	if fixedLevel(x.kindOf(b)) {
		m = emitted(p.t.mustPrior(x.idOf(b)), p.spec, lipCells) - p.t.released[x.idOf(b)]
	} else {
		spill := x.bottom(lowest) + p.spec.SpillHeadMm
		m = min(x.litersOf(b)-blocks.LitersAt(x.baseMm, x.layers(b), spill), p.spec.Cap*lipCells)
	}
	if m <= 0 {
		return 0, true
	}
	return m / lipCells, true
}

// fill writes cell c as body b's liquid: a spread, a connecting write (I7)
// or a pour's landing (I8). A finite body keeps its litres, so its level
// follows LevelOf over its cells. The new cell then merges b with every other
// body of its liquid beside it (W5). The volume's edge is a wall for every
// liquid: a finite body joins the sea only by face contact (the Task 7
// ruling on I13).
func (p *liquidPass) fill(c Cell, b bodySlot) {
	s, x := p.t.s, p.t.s.liquids.index
	p.t.batch.write(cellWrite{C: c, M: p.spec.Material, Body: b})
	s.relevel(b)
	for _, f := range faces {
		n := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
		if d := x.slotAt(n); d != 0 && d != b && x.liquidOf(d) == p.spec.Material {
			b = s.mergeBodies(b, d)
		}
	}
}

// admit spends one write of the tick's budget on cell c, and the chunks the
// write can touch: c's and those of its face-neighbours whose wet bit can
// flip (W9, I31). It refuses, and nothing is written, when either budget
// would be exceeded.
func (p *liquidPass) admit(c Cell) bool {
	t := p.t
	s, x := t.s, t.s.liquids.index
	if t.writes >= t.limits.Writes {
		return false
	}
	rules := s.bundle.manifest.Blocks.Materials
	need := make([]int, 0, 7)
	need = append(need, x.chunkOf(c))
	for _, f := range faces {
		if n := (Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}); x.inside(n) && rules[s.volume.At(n.X, n.Y, n.Z)].Wettable {
			need = append(need, x.chunkOf(n))
		}
	}
	slices.Sort(need)
	need = slices.Compact(need)
	fresh := 0
	for _, ch := range need {
		if _, found := slices.BinarySearch(t.touched, ch); !found {
			fresh++
		}
	}
	if len(t.touched)+fresh > t.limits.Chunks {
		return false
	}
	for _, ch := range need {
		if j, found := slices.BinarySearch(t.touched, ch); !found {
			t.touched = slices.Insert(t.touched, j, ch)
		}
	}
	t.writes++
	return true
}

// queueRule queues cell i by the liquid-cell row. A cell already settled
// this step is not popped again (I10), but it stays dirty for the next step:
// it was settled against levels that have moved since, and no later write
// may come beside it to unsettle it (G1; the Task 6 review's Important 1).
func (p *liquidPass) queueRule(i int32) {
	if _, done := p.settled[i]; done {
		p.carry = append(p.carry, i)
		return
	}
	p.queue.push(i)
}

// requeue queues cell i again: a write to it or beside it, a scan, a merge or
// a rise unsettles it.
func (p *liquidPass) requeue(i int32) {
	delete(p.settled, i)
	p.queue.push(i)
}

// scanLayers queues body b's cells in layers lo to hi (I16).
func (p *liquidPass) scanLayers(b bodySlot, lo, hi int) {
	x := p.t.s.liquids.index
	var cells []int32
	for y := lo; y <= hi; y++ {
		var n int
		cells, n = x.cellsIn(b, y, cells[:0])
		p.t.slotReads += n
		for _, i := range cells {
			p.requeue(i)
		}
	}
}

// dirtied takes the cells a write dirties: the running pass queues them for
// its own liquid, and every other liquid's dirty set gains them. It reports
// false when no pass runs, and the batch marks them at its finish.
func (l *liquidState) dirtied(cells []int32) bool {
	p := l.pass
	if p == nil {
		return false
	}
	for _, i := range cells {
		p.requeue(i)
	}
	sorted := slices.Clone(cells)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	for k := range l.runs {
		if &l.runs[k] != p.run {
			l.runs[k].dirty = mergeSorted(l.runs[k].dirty, sorted)
		}
	}
	return true
}

// wait records cell i as waiting for reason, replacing any earlier reason.
func (r *liquidRun) wait(i int32, reason waitReason) {
	w := liquidWait{Cell: int64(i), Reason: reason}
	j, found := slices.BinarySearchFunc(r.waiting, w.Cell, func(e liquidWait, c int64) int { return cmp.Compare(e.Cell, c) })
	if found {
		r.waiting[j] = w
		return
	}
	r.waiting = slices.Insert(r.waiting, j, w)
}

// unwait drops cell i from the waiting list.
func (r *liquidRun) unwait(i int32) {
	if j, found := slices.BinarySearchFunc(r.waiting, int64(i), func(e liquidWait, c int64) int { return cmp.Compare(e.Cell, c) }); found {
		r.waiting = slices.Delete(r.waiting, j, j+1)
	}
}

// cellQueue is the pass's dirty set: a min-heap of volume indices holding
// each at most once.
type cellQueue struct {
	heap   []int32
	queued map[int32]struct{}
}

func (q *cellQueue) empty() bool { return len(q.heap) == 0 }

func (q *cellQueue) push(i int32) {
	if q.queued == nil {
		q.queued = map[int32]struct{}{}
	}
	if _, in := q.queued[i]; in {
		return
	}
	q.queued[i] = struct{}{}
	q.heap = append(q.heap, i)
	for k := len(q.heap) - 1; k > 0; {
		up := (k - 1) / 2
		if q.heap[up] <= q.heap[k] {
			break
		}
		q.heap[up], q.heap[k] = q.heap[k], q.heap[up]
		k = up
	}
}

func (q *cellQueue) pop() int32 {
	h := q.heap
	i := h[0]
	last := len(h) - 1
	h[0] = h[last]
	h = h[:last]
	for k := 0; ; {
		l, r, m := 2*k+1, 2*k+2, k
		if l < len(h) && h[l] < h[m] {
			m = l
		}
		if r < len(h) && h[r] < h[m] {
			m = r
		}
		if m == k {
			break
		}
		h[k], h[m] = h[m], h[k]
		k = m
	}
	q.heap = h
	delete(q.queued, i)
	return i
}
