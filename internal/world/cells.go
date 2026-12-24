package world

import (
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Cell writes (plan 5, W8, W10). applyCells is the single path for every cell
// write of the world: dig and build, and the liquid system's flow. One batch
// keeps the volume, the liquid index, the navigation index, contact wetness
// and every liquid's dirty set exact. The body list's levels and volumes are
// the liquid step's, written through setWater.

// cellWrite is one write of a batch: cell C becomes material M. Body names the
// body of a liquid write, which must name one (I19).
type cellWrite struct {
	C    Cell
	M    uint16
	Body bodySlot
}

// applyCells applies writes in order, then returns their changes in write
// order followed by the wet-only changes, ascending by volume index. A write
// outside the volume, or of the material its cell already holds, changes
// nothing and has no change. Per batch it:
//   - writes each cell with Volume.Set;
//   - moves each written cell into or out of its body in the liquid index
//     (slots, layer, chunk and top-column counts; never the lips, which the
//     dirty pass keeps, I15);
//   - rebuilds each navigation page a write can change once, from one copy
//     of the page slice, with those whose ice the batch changed: the ice is
//     rederived whenever any is or was frozen (liquids law 9, ice.go);
//   - recomputes the wet bit of each written cell and its 6 neighbours:
//     wettable and touching a liquid that wets. A neighbour whose bit flips
//     is a wet-only change (from == to), so blocksChanged stamps its chunk;
//   - adds each written cell and its in-volume face-neighbours to every
//     liquid's dirty set, for edits and flow alike (the dirty-cell rule).
//
// A liquid write that names no body, or a body of another liquid, panics:
// it would leave a cell in no region, or in the wrong one. So does a liquid
// write over a cell of the same liquid that names another body: Set would
// change nothing and leave the cell in its old body, so a relabel goes
// through the liquid index instead (Task 4 review, Minor 3).
//
// Each touched chunk's fingerprint is recomputed once, lazily, when
// blocksChanged stamps it.
//
// A written cell's change carries its material and wet bit after the batch,
// and Body exactly when the write makes it a body's liquid (I19): the body it
// named when written.
func (s *State) applyCells(writes []cellWrite) []contracts.BlockCellChange {
	b := s.newCellBatch()
	for _, w := range writes {
		b.write(w)
	}
	return b.finish()
}

// cellBatch is applyCells in two halves, for the liquid step, whose every
// decision reads the cells written before it: write sets the volume, the
// liquid index and the dirty sets at once; finish refreshes the pages and
// the wet bits once for the batch and lists its changes.
type cellBatch struct {
	s           *State
	rainColumns map[Cell]bool // first write in each column, only with fields
	done        []appliedWrite
	pages       []int
	refreshed   []int   // the pages finish rebuilt, sorted and distinct
	dirty       []int32 // cells to mark dirty at finish, when no dirty pass is running
}

type appliedWrite struct {
	c        Cell
	from, to uint16
	body     contracts.WaterBodyID // the body named, for a liquid write
}

func (s *State) newCellBatch() *cellBatch { return &cellBatch{s: s} }

// A revision-zero chunk can become all air between two writes in the
// same tick. Its first change already commits it to the export, even
// when the next batch runs before StampBlocks assigns that revision.
func (s *State) needsExport(i int) bool {
	v := s.volume
	return v.ChunkRevision(i) == 0 &&
		!s.liquids.unstampedExports[i] && v.ChunkFingerprint(i) == blocks.AirFingerprint()
}

func (s *State) trackExport(i int) {
	l := s.liquids
	if s.volume.ChunkRevision(i) != 0 || l.unstampedExports[i] {
		return
	}
	if s.needsExport(i) {
		l.exportedChunks++
	}
	if l.unstampedExports == nil {
		l.unstampedExports = make(map[int]bool)
	}
	l.unstampedExports[i] = true
}

// write applies one write to the volume and the liquid index and dirties its
// cell and neighbours. It reports whether the cell changed.
func (b *cellBatch) write(w cellWrite) bool {
	s := b.s
	v, x := s.volume, s.liquids.index
	c := w.C
	if !v.Inside(c.X, c.Y, c.Z) || int(w.M) >= len(s.bundle.manifest.Blocks.Materials) {
		return false
	}
	from := v.At(c.X, c.Y, c.Z)
	body := bodySlot(0)
	if _, liquid := s.bundle.specOf(w.M); liquid {
		if w.Body == 0 {
			panic(fmt.Sprintf("world: a write of liquid %d at %v names no body", w.M, c))
		}
		if x.liquidOf(w.Body) != w.M {
			panic(fmt.Sprintf("world: a write of material %d at %v names body %s of material %d", w.M, c, x.idOf(w.Body), x.liquidOf(w.Body)))
		}
		if from == w.M && x.slotAt(c) != w.Body {
			panic(fmt.Sprintf("world: a write of liquid %d at %v names body %s, but the cell is %s's", w.M, c, x.idOf(w.Body), x.idOf(x.slotAt(c))))
		}
		body = w.Body
	}
	if from != w.M {
		column := Cell{X: c.X, Z: c.Z}
		if !b.rainColumns[column] {
			if b.rainColumns == nil {
				b.rainColumns = make(map[Cell]bool)
			}
			b.rainColumns[column] = true
			if i, ok := s.fields.patchIndex(s.bundle.fields.patchKey(c.X, c.Z)); ok {
				s.flushPatchRain(i)
			}
			s.countRainColumn(c.X, c.Z, -1)
		}
	}
	if from != w.M {
		s.trackExport(v.ChunkOf(c.X, c.Y, c.Z))
	}
	if !v.Set(c.X, c.Y, c.Z, w.M) {
		return false
	}
	x.spillRevision++ // a solid edit can redirect a falling lip
	old := x.slotAt(c)
	x.setSlot(c, body)
	// Removing a vertex can invalidate a whole visited region. Adding one
	// can only extend a reached region or connect two of them.
	s.restartSplit(old)
	s.extendSplit(body, c)
	a := appliedWrite{c: c, from: from, to: w.M}
	if body != 0 {
		a.body = x.idOf(body)
	}
	b.done = append(b.done, a)
	// A feet cell needs its floor below and clearance at its own layer and
	// the three above: the column from three layers down to one up.
	_, h, _ := v.Size()
	for cy := max(c.Y-3, 1) >> 4; cy <= min(c.Y+1, h-1)>>4; cy++ {
		b.pages = append(b.pages, v.ChunkOf(c.X, cy*16, c.Z))
	}
	cells := make([]int32, 0, 7)
	cells = append(cells, x.index(c))
	for _, f := range faces {
		if n := (Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}); v.Inside(n.X, n.Y, n.Z) {
			cells = append(cells, x.index(n))
		}
	}
	if !s.liquids.dirtied(cells) {
		b.dirty = append(b.dirty, cells...)
	}
	return true
}

// finish refreshes the batch's pages and wet bits and returns its changes.
func (b *cellBatch) finish() []contracts.BlockCellChange {
	s := b.s
	v, x := s.volume, s.liquids.index
	rules := s.bundle.manifest.Blocks.Materials
	if len(b.done) == 0 {
		return []contracts.BlockCellChange{}
	}
	b.refreshed = s.refreshPages(append(b.pages, s.refreshIce()...))
	s.liquids.markDirty(b.dirty)
	var solids []Cell
	for _, a := range b.done {
		if s.solid(a.from) || s.solid(a.to) {
			s.refreshExposure(a.c)
			solids = append(solids, a.c)
		}
		// For air ↔ liquid, slotAt and top already reflect the
		// batch. These writes never alter solid geometry or soil.
		s.wakeFieldNeighbours(a.c)
	}
	if len(solids) > 0 {
		s.rebuildBeds(solids)
	}
	var changed []Cell
	for _, a := range b.done {
		c := Cell{X: a.c.X, Z: a.c.Z}
		if b.rainColumns[c] {
			changed = append(changed, c)
			s.countRainColumn(c.X, c.Z, 1)
			s.indexWaterColumn(c.X, c.Z)
			delete(b.rainColumns, c)
		}
	}
	slices.SortFunc(changed, compareBed)
	for _, col := range changed {
		s.refreshSurface(col)
	}

	// Contact wetness reads the batch's final cells, so each cell's bit is
	// the same whatever the order it is recomputed in, and a cell seen twice
	// flips once. Only the flips are sorted.
	var flipped []int32
	rewet := func(c Cell) {
		wet := rules[v.At(c.X, c.Y, c.Z)].Wettable && s.contactWet(c)
		if v.SetWet(c.X, c.Y, c.Z, wet) { // false when the bit already holds wet
			flipped = append(flipped, x.index(c))
		}
	}
	for _, a := range b.done {
		rewet(a.c)
		for _, f := range faces {
			if n := (Cell{a.c.X + f.X, a.c.Y + f.Y, a.c.Z + f.Z}); v.Inside(n.X, n.Y, n.Z) {
				rewet(n)
			}
		}
	}
	var flips []contracts.BlockCellChange
	if len(flipped) > 0 {
		written := make([]int32, len(b.done))
		for i, a := range b.done {
			written[i] = x.index(a.c)
		}
		slices.Sort(written)
		slices.Sort(flipped)
		for _, i := range flipped {
			if _, ok := slices.BinarySearch(written, i); ok {
				continue // its own change carries its bit
			}
			c := x.cellAt(i)
			slug := rules[v.At(c.X, c.Y, c.Z)].Slug
			flips = append(flips, contracts.BlockCellChange{B: posOf(c), From: slug, To: slug, Wet: v.Wet(c.X, c.Y, c.Z)})
		}
	}

	changes := make([]contracts.BlockCellChange, 0, len(b.done)+len(flips))
	for _, a := range b.done {
		c := a.c
		ch := contracts.BlockCellChange{B: posOf(c), From: rules[a.from].Slug, To: rules[a.to].Slug}
		// A cell written twice in one batch reports its bit only on its last
		// material.
		ch.Wet = v.At(c.X, c.Y, c.Z) == a.to && v.Wet(c.X, c.Y, c.Z)
		// Set changed the material, so a write naming a body makes the cell
		// that body's liquid.
		if a.body != "" {
			id := a.body
			ch.Body = &id
		}
		changes = append(changes, ch)
	}
	return append(changes, flips...)
}

// contactWet reports whether a face-neighbour of c inside the volume holds a
// liquid whose wets is true (W8, L1). The caller checks c is wettable.
func (s *State) contactWet(c Cell) bool {
	v := s.volume
	for _, f := range faces {
		n := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
		if !v.Inside(n.X, n.Y, n.Z) {
			continue
		}
		if spec, ok := s.bundle.specOf(v.At(n.X, n.Y, n.Z)); ok && spec.Wets {
			return true
		}
	}
	return false
}

// setWater replaces the volume's body list and keeps the liquid index's
// copies of each body's kind, anchor, level, litres and pending seeds exact (Task 3 review,
// Minor 4). Each body's frozen member follows its ice state, whatever the
// list says (liquids law 9). It is the only writer of the body list in this package. The list
// must name exactly the index's bodies: adding or removing a body goes
// through the index's addBody or removeBody first, and be ascending by ID, as
// the body list always is, so no body is listed twice and none is missed.
func (s *State) setWater(bodies []contracts.WaterBody) {
	x := s.liquids.index
	if len(bodies) != len(x.byID) {
		panic(fmt.Sprintf("world: setWater lists %d bodies, the liquid index %d", len(bodies), len(x.byID)))
	}
	for i, w := range bodies {
		if i > 0 && bodies[i-1].ID >= w.ID {
			panic(fmt.Sprintf("world: setWater lists %s after %s: not ascending by ID", w.ID, bodies[i-1].ID))
		}
	}
	for i := range bodies {
		bodies[i].Frozen, bodies[i].Holes = s.frozenFlag(bodies[i].ID), s.holesOf(bodies[i].ID)
	}
	for _, w := range bodies {
		b, ok := x.slotOf(w.ID)
		if !ok {
			panic(fmt.Sprintf("world: setWater names %s, which the liquid index does not hold", w.ID))
		}
		var liters int64
		if w.VolumeLiters != nil {
			liters = *w.VolumeLiters
		}
		x.setBody(b, w.Kind, w.LevelMm, liters)
		x.setAnchor(b, cellOf(w.Anchor))
		var seeds []int32
		for _, p := range w.Pending {
			seeds = append(seeds, x.index(cellOf(p)))
		}
		x.setPending(b, seeds)
	}
	s.reconcileFieldReceivers()
	s.volume.SetWater(bodies)
	s.liquids.opening = nil
	s.waterWrites++
}
