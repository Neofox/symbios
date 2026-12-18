package world

import (
	"cmp"
	"math/bits"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Phase 3 of the liquid step: the dirty-cell rule (plan 5, W2, W3, W5, W6,
// W13, I7–I11, I15, I16). The pass pops the liquid's dirty cells in
// ascending volume index per body and applies the rule to each:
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
// (W9, I31) first. A refused write carries its body's remaining queue.
// Merges and cuts (liquidmerge.go) keep the index's bodies and anchors as
// cells move, so the commit reads every body from the index.

// maxLiquidBodies is the schema's bound on water bodies (blocks' maxBodies):
// a pour that would make one more waits with reason cap (I11).
const maxLiquidBodies = 256

// liquidPass is one liquid's dirty-cell pass within a tick.
type liquidPass struct {
	t           *liquidTick
	spec        liquidSpec
	run         *liquidRun
	queues      map[contracts.WaterBodyID]*cellQueue
	ids         []contracts.WaterBodyID // bounded set of queues, sorted by body ID
	queued      sparseCells
	settled     sparseCells // cells popped this step and not written since (I10)
	carry       sparseCells
	poolRefused bool // a funded offer was blocked by the shared write or chunk budget
}

type passOutcome uint8

const (
	settledCell passOutcome = iota // the rule is applied; the cell is settled
	staysDirty                     // the cell waits in the dirty set for the next step
	budgetSpent                    // a budget refused the cell's write: this body stops
)

// dirtyPass is phase 3 for liquid spec: it expands the run's scans, sends its
// creature and cap waiters back, and pops the dirty set until it is empty or
// a budget is spent.
func (t *liquidTick) dirtyPass(spec liquidSpec, run *liquidRun) {
	s, x := t.s, t.s.liquids.index
	if len(t.pools) == 0 && len(run.dirty) == 0 && len(run.scans) == 0 && len(run.waiting) == 0 {
		return
	}
	p := &liquidPass{t: t, spec: spec, run: run, queues: map[contracts.WaterBodyID]*cellQueue{}}
	s.liquids.pass, s.liquids.reads = p, t.reads
	defer func() { s.liquids.pass, s.liquids.reads = nil, nil }()

	for _, i := range run.dirty {
		p.push(i)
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
		p.push(int32(w.Cell))
		return true
	})

	p.dispatch()
	run.dirty = mergeSorted(run.dirty, mergeSorted(p.queued.cells(), p.carry.cells()))
}

func (p *liquidPass) owner(i int32) contracts.WaterBodyID {
	s, x := p.t.s, p.t.s.liquids.index
	c := x.cellAt(i)
	b := x.slotAt(c)
	if b == 0 && s.at(c) == air {
		b = s.claimant(c, p.spec.Material)
	}
	if b != 0 && x.liquidOf(b) == p.spec.Material {
		return x.idOf(b)
	}
	return ""
}

func (p *liquidPass) push(i int32) {
	if !p.queued.add(i) {
		return
	}
	p.enqueue(i, p.owner(i))
}

func (p *liquidPass) enqueue(i int32, id contracts.WaterBodyID) {
	q := p.queues[id]
	if q == nil {
		q = &cellQueue{}
		p.queues[id] = q
		if id != "" {
			at, _ := slices.BinarySearch(p.ids, id)
			p.ids = slices.Insert(p.ids, at, id)
		}
	}
	q.push(i)
}

// Law 2 gives each dirty body one write per round, in ascending ID after
// previously denied bodies (FIFO). An empty turn costs no write. A write
// costs up to four chunks; if the cap stops it, other queues may still use
// touched chunks. With N contending bodies, a continuously queued claimant
// is served within N eligible steps (at most 256). An eligible step has a
// write and enough chunk room for that claimant at the start of this
// liquid's dirty phase. Each older debtor either yields or spends a write
// and leaves the debt queue. Earlier liquids retain their material priority.
// Body IDs survive restore and slot renumbering.
func (p *liquidPass) dispatch() {
	denied := p.run.denied
	p.run.denied = nil
	blocked := map[contracts.WaterBodyID]bool{}
	served := map[contracts.WaterBodyID]bool{}
	var order []contracts.WaterBodyID
	known := -1
	// All new basins share one turn per round. A missed turn goes
	// first next time, but never twice in a row ahead of a debtor.
	poolServed := false
	if p.run.poolDenied {
		poolServed = p.poolTurn()
	}
	p.run.poolDenied = false
	for p.queued.count > 0 || len(p.t.pools) > 0 {
		if known != len(p.ids) {
			known = len(p.ids)
			order = append(order[:0], denied...)
			for _, id := range p.ids {
				if !slices.Contains(denied, id) {
					order = append(order, id)
				}
			}
		}
		attempted := false
		for _, id := range order {
			q := p.queues[id]
			if q == nil || q.empty() || blocked[id] {
				continue
			}
			attempted = true
			writes := p.t.writes
			if p.turn(id, q) == budgetSpent {
				blocked[id] = true
				if !served[id] {
					p.run.denied = append(p.run.denied, id)
				}
			}
			if p.t.writes > writes {
				served[id] = true
			}
		}
		if len(p.t.pools) > 0 {
			if p.poolTurn() {
				poolServed = true
				continue
			}
			if len(p.t.pools) > 0 {
				p.poolRefused = true
				p.t.pools = nil
			}
		}
		if !attempted {
			// With no named work left, finish the unclaimed cells. During
			// named turns they interleave in index order. A blocked turn
			// carries the remainder exactly as a single-body pass did.
			if q := p.queues[""]; len(blocked) == 0 && q != nil && !q.empty() {
				p.turn("", q)
				continue
			}
			break
		}
	}
	p.run.poolDenied = p.poolRefused && !poolServed
	// A later body's merge can remove a debtor in this same pass.
	p.run.denied = slices.DeleteFunc(p.run.denied, func(id contracts.WaterBodyID) bool { _, ok := p.t.s.liquids.index.slotOf(id); return !ok })
}

func (p *liquidPass) turn(id contracts.WaterBodyID, q *cellQueue) passOutcome {
	neutral := p.queues[""]
	writes := p.t.writes
	for !q.empty() && p.t.writes == writes {
		next := q
		if neutral != nil && !neutral.empty() && neutral.heap[0] < q.heap[0] {
			next = neutral
		}
		i := next.pop()
		// Neighbours or levels may have moved since enqueueing, including
		// via a merge. Charge the body that would actually write this cell.
		if owner := p.owner(i); owner != "" && owner != id {
			p.enqueue(i, owner)
			continue
		}
		p.queued.remove(i)
		p.settled.add(i)
		switch result := p.apply(i); result {
		case staysDirty:
			p.carry.add(i)
		case budgetSpent:
			p.carry.add(i)
			return result
		}
	}
	return settledCell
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
	p.t.recordSpill(x.idOf(b), share)
	if fixedLevel(x.kindOf(b)) {
		p.run.ledger.out(x.kindOf(b), share)
	} else {
		x.setBody(b, x.kindOf(b), x.levelOf(b), x.litersOf(b)-share)
		s.relevel(b, false)
	}
	id := s.liquids.newFormedID()
	p.t.transfers = append(p.t.transfers, spillTransfer{x.idOf(b), id, share})
	level := levelWith(x.baseMm, nil, f.Landing.Y, share)
	formed := x.addBody(id, contracts.WaterBodyKindPool, p.spec.Material, level, share, f.Landing)
	p.fill(f.Landing, formed)
	return settledCell
}

// Each dry lip gets its integer share of the whole step's supply
// (I8, I15). Falls and earlier pours have already spent part of it.
// Newly discovered lips may change the share, but cannot renew the cap.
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
	id := x.idOf(b)
	used := p.t.released[id]
	capacity := p.spec.Cap * lipCells
	left := capacity - used.total
	if left <= 0 {
		return 0, true
	}
	if fixedLevel(x.kindOf(b)) {
		supply := emitted(p.t.mustPrior(id), p.spec, lipCells)
		return max(0, min(supply/lipCells, supply-used.own, left)), true
	}
	spill := x.bottom(lowest) + p.t.s.spillHead(b, p.spec.SpillHeadMm)
	excess := x.litersOf(b) - blocks.LitersAt(x.baseMm, x.layers(b), spill)
	if excess <= 0 {
		return 0, true
	}
	// The source has already been debited. Add those litres back
	// only for the division so successive lips get equal shares.
	portion := min(excess+used.total, capacity) / lipCells
	return min(portion, excess, left), true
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
	before := x.litersOf(b)
	p.takeFloodedFilm(c, b)
	s.relevel(b, x.litersOf(b) > before)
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
	// Wet-only neighbours are already exported because they contain
	// a solid. Only the written cell can need another chunk.
	if t.writes >= t.limits.Writes || s.liquids.exportedChunks >= maxExportedChunks && s.needsExport(x.chunkOf(c)) {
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
	if p.settled.has(i) {
		p.carry.add(i)
		return
	}
	p.push(i)
}

// requeue queues cell i again: a write to it or beside it, a scan, a merge or
// a rise unsettles it.
func (p *liquidPass) requeue(i int32) {
	p.settled.remove(i)
	p.push(i)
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
			p.settled.remove(i)
			if p.queued.add(i) {
				p.enqueue(i, x.idOf(b))
			}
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
	heap []int32
}

func (q *cellQueue) empty() bool { return len(q.heap) == 0 }

func (q *cellQueue) push(i int32) {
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
	return i
}

// sparseCells emits a backlog in checkpoint order without sorting every
// outstanding cell. Only previously touched 4096-cell pages are visited.
type sparseCells struct {
	count int
	pages map[int32]*cellBits
	keys  []int32
}

func (d *sparseCells) add(i int32) bool {
	if d.pages == nil {
		d.pages = map[int32]*cellBits{}
	}
	key := i >> 12
	page := d.pages[key]
	if page == nil {
		page = &cellBits{}
		d.pages[key] = page
		d.keys = append(d.keys, key)
	}
	local := int(i & 4095)
	if page.has(local) {
		return false
	}
	page.mark(local)
	d.count++
	return true
}

func (d *sparseCells) has(i int32) bool {
	return d.pages[i>>12].has(int(i & 4095))
}

func (d *sparseCells) remove(i int32) {
	if page := d.pages[i>>12]; page != nil {
		word, mask := &page[(i>>6)&63], uint64(1)<<(i&63)
		if *word&mask != 0 {
			*word &^= mask
			d.count--
		}
	}
}

func (d *sparseCells) cells() []int32 {
	if d.count == 0 {
		return nil
	}
	slices.Sort(d.keys)
	out := make([]int32, 0, d.count)
	for _, key := range d.keys {
		for word, mask := range d.pages[key] {
			for mask != 0 {
				out = append(out, key<<12+int32(word*64+bits.TrailingZeros64(mask)))
				mask &= mask - 1
			}
		}
	}
	return out
}
