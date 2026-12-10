package world

import (
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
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
//     of the page slice;
//   - recomputes the wet bit of each written cell and its 6 neighbours:
//     wettable and touching a liquid that wets. A neighbour whose bit flips
//     is a wet-only change (from == to), so blocksChanged stamps its chunk;
//   - adds each written cell and its in-volume face-neighbours to every
//     liquid's dirty set, for edits and flow alike (the dirty-cell rule).
//
// A liquid write that names no body, or a body of another liquid, panics:
// it would leave a cell in no region, or in the wrong one.
//
// Each touched chunk's fingerprint is recomputed once, lazily, when
// blocksChanged stamps it.
//
// A written cell's change carries its material and wet bit after the batch,
// and Body exactly when the write makes it a body's liquid (I19).
func (s *State) applyCells(writes []cellWrite) []contracts.BlockCellChange {
	v, x := s.volume, s.liquids.index
	rules := s.bundle.manifest.Blocks.Materials
	_, h, _ := v.Size()
	type applied struct {
		c        Cell
		from, to uint16
		body     bodySlot
	}
	done := make([]applied, 0, len(writes))
	pages := make([]int, 0, 2*len(writes))
	for _, w := range writes {
		c := w.C
		if !v.Inside(c.X, c.Y, c.Z) {
			continue
		}
		body := bodySlot(0)
		if _, liquid := s.bundle.specOf(w.M); liquid {
			if w.Body == 0 {
				panic(fmt.Sprintf("world: a write of liquid %d at %v names no body", w.M, c))
			}
			if x.liquidOf(w.Body) != w.M {
				panic(fmt.Sprintf("world: a write of material %d at %v names body %s of material %d", w.M, c, x.idOf(w.Body), x.liquidOf(w.Body)))
			}
			body = w.Body
		}
		from := v.At(c.X, c.Y, c.Z)
		if !v.Set(c.X, c.Y, c.Z, w.M) {
			continue
		}
		x.setSlot(c, body)
		done = append(done, applied{c, from, w.M, body})
		// A feet cell needs its floor below and clearance at its own layer
		// and the three above: the column from three layers down to one up.
		for cy := max(c.Y-3, 1) >> 4; cy <= min(c.Y+1, h-1)>>4; cy++ {
			pages = append(pages, v.ChunkOf(c.X, cy*16, c.Z))
		}
	}
	if len(done) == 0 {
		return []contracts.BlockCellChange{}
	}
	s.refreshPages(pages)
	dirty := make([]int32, 0, 7*len(done))
	for _, a := range done {
		dirty = append(dirty, x.index(a.c))
		for _, f := range faces {
			if n := (Cell{a.c.X + f.X, a.c.Y + f.Y, a.c.Z + f.Z}); v.Inside(n.X, n.Y, n.Z) {
				dirty = append(dirty, x.index(n))
			}
		}
	}
	s.liquids.markDirty(dirty)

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
	for _, a := range done {
		rewet(a.c)
		for _, f := range faces {
			if n := (Cell{a.c.X + f.X, a.c.Y + f.Y, a.c.Z + f.Z}); v.Inside(n.X, n.Y, n.Z) {
				rewet(n)
			}
		}
	}
	var flips []contracts.BlockCellChange
	if len(flipped) > 0 {
		written := make([]int32, len(done))
		for i, a := range done {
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

	changes := make([]contracts.BlockCellChange, 0, len(done)+len(flips))
	for _, a := range done {
		c := a.c
		ch := contracts.BlockCellChange{B: posOf(c), From: rules[a.from].Slug, To: rules[a.to].Slug}
		// A cell written twice in one batch reports its bit only on its last
		// material.
		ch.Wet = v.At(c.X, c.Y, c.Z) == a.to && v.Wet(c.X, c.Y, c.Z)
		// Set changed the material, so a write naming a body makes the cell
		// that body's liquid.
		if a.body != 0 {
			id := x.idOf(a.body)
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
// copies of each body's kind, level and litres exact (Task 3 review, Minor 4).
// It is the only writer of the body list in this package. The list must name
// exactly the index's bodies: adding or removing a body goes through the
// index's addBody or removeBody first.
func (s *State) setWater(bodies []contracts.WaterBody) {
	x := s.liquids.index
	if len(bodies) != len(x.byID) {
		panic(fmt.Sprintf("world: setWater lists %d bodies, the liquid index %d", len(bodies), len(x.byID)))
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
	}
	s.volume.SetWater(bodies)
	s.waterWrites++
}
