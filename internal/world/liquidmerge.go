package world

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// The bodies of phase 3 (plan 5, W1, W5, W7, I9, I12, I16): what a write
// does to the body it joins or leaves. relevel keeps a finite body's level on
// its litres; mergeBodies joins two bodies whose cells touch; cutLiquid takes
// a drained cell out of its body. They work inside the running dirty pass of
// the body's liquid (liquidpass.go), which gets the cells they unsettle, and
// record their work in the liquid's saved state otherwise.

// relevel sets finite body b's level from its litres over its cells (W1).
// A move to another layer scans every layer between (I16) and a rise sends
// its depth waiters back (I11): into the running pass for its liquid, or into
// its run's saved work.
func (s *State) relevel(b bodySlot, mayFund bool) {
	x := s.liquids.index
	if fixedLevel(x.kindOf(b)) {
		return
	}
	old, level := x.levelOf(b), blocks.LevelOf(x.baseMm, x.layers(b), x.litersOf(b))
	x.setBody(b, x.kindOf(b), level, x.litersOf(b))
	p := s.liquids.pass
	if p != nil && p.spec.Material != x.liquidOf(b) {
		p = nil
	}
	run := s.runOf(x.liquidOf(b))
	if lo, hi := x.layerOf(old), x.layerOf(level); lo != hi {
		if p != nil {
			p.scanLayers(b, min(lo, hi), max(lo, hi))
		} else {
			run.scan(x.idOf(b), min(lo, hi), max(lo, hi))
		}
	}
	// At the floor layer, and in broad pools with a rounded
	// submillimetre level, the last litre can leave without a
	// layer transition. Still examine the cells for drainage.
	if p == nil && x.litersOf(b) == 0 && x.layerOf(old) == x.layerOf(level) {
		for y, n := range x.layers(b) {
			if n > 0 {
				run.scan(x.idOf(b), y, y)
			}
		}
	}
	// Admission uses the depth *after* adding a cell. In broad pools
	// that can cross the minimum while the current level still rounds
	// to the same millimetre. A merger may even lower the level while
	// funding a new cell. After a pure loss or spread, only a different
	// claimant can acquire a previously shallow edge.
	recheck := mayFund || level > old
	if recheck || level < old && len(x.byID) > 1 {
		back := run.takeDepth(s, b, !recheck)
		if p != nil {
			for _, i := range back {
				p.requeue(i)
			}
		} else {
			run.dirty = mergeSorted(run.dirty, back)
		}
	}
}

// mergeBodies merges bodies a and b of one liquid, whose cells touch, and
// returns the survivor (W5): the sea, else the spring, else an ID without
// the wb_f prefix (formedID), then the larger start-of-step volume, then the
// smaller ID: a body the step formed never absorbs a named one, whatever
// their volumes. The other body's cells move to the survivor through its own
// chunk list, so the sea, which always survives, is never relabelled. Volumes
// add; a finite body merged into the sea counts in seaIn, into the spring
// against springOut (I12). The survivor's level follows LevelOf over the union; the
// absorbed cells and lips go back to the dirty set, so cells above the new
// level drain and the new lowest lip sets the spill level. keep takes both
// bodies' pending seeds, and gone's anchor when gone has seeds (W6).
func (s *State) mergeBodies(a, b bodySlot) bodySlot {
	x := s.liquids.index
	if x.liquidOf(a) != x.liquidOf(b) || a == b {
		panic(fmt.Sprintf("world: cannot merge %s into %s", x.idOf(b), x.idOf(a)))
	}
	keep, gone := a, b
	if s.outlives(b, a) {
		keep, gone = b, a
	}
	run := s.runOf(x.liquidOf(keep))
	seeds := mergeSeeds(x, keep, gone)
	cells, reads := x.cellsOf(gone)
	for _, i := range cells {
		x.setSlot(x.cellAt(i), keep)
	}
	if fixedLevel(x.kindOf(keep)) {
		run.ledger.absorb(x.kindOf(keep), x.litersOf(gone))
	} else {
		x.setBody(keep, x.kindOf(keep), x.levelOf(keep), x.litersOf(keep)+x.litersOf(gone))
	}
	x.setStart(keep, x.startOf(keep)+x.startOf(gone))
	lips := slices.Clone(x.lips(gone))
	for _, i := range lips {
		x.addLip(keep, i)
	}
	x.setLips(gone, nil)
	keepID, goneID := x.idOf(keep), x.idOf(gone)
	x.setPending(gone, nil)
	x.removeBody(gone)
	s.liquids.forget(goneID)
	// keep's cells changed: its search, if any, restarts from the seeds of
	// both (M15).
	s.setSeeds(keep, settled(seeds))
	if p := s.liquids.pass; p != nil && p.spec.Material == x.liquidOf(keep) {
		p.t.slotReads += reads
		p.t.merged[goneID] = keepID
		if inherited := p.t.released[goneID].total; inherited > 0 {
			used := p.t.released[keepID]
			used.total += inherited
			p.t.released[keepID] = used
		}
		for _, i := range cells {
			p.requeue(i)
		}
		for _, i := range lips {
			p.requeue(i)
		}
	} else {
		s.liquids.markDirty(append(cells, lips...))
	}
	s.relevel(keep, true)
	return keep
}

// outlives reports whether body b survives a merge with body a (W5).
func (s *State) outlives(b, a bodySlot) bool {
	x := s.liquids.index
	if rb, ra := survivorRank(x.kindOf(b)), survivorRank(x.kindOf(a)); rb != ra {
		return rb > ra
	}
	if fb, fa := formedID(x.idOf(b)), formedID(x.idOf(a)); fb != fa {
		return !fb
	}
	if sb, sa := x.startOf(b), x.startOf(a); sb != sa {
		return sb > sa
	}
	return x.idOf(b) < x.idOf(a)
}

// formedID reports whether id names a body the liquid step formed (I8):
// wb_f followed by digits only, as newLiquidState reads it.
func formedID(id contracts.WaterBodyID) bool {
	_, ok := formedNumber(id)
	return ok
}

// newFormedID is the ID of the next body the liquid step forms, a pour's
// (I8) or a split part's (W6): wb_f and the next body number, at least six
// digits. It counts the number.
func (l *liquidState) newFormedID() contracts.WaterBodyID {
	id := contracts.WaterBodyID(fmt.Sprintf("wb_f%06d", l.nextBody))
	l.nextBody++
	return id
}

// formedNumber is the number of a body the liquid step formed, wb_f
// followed by digits only; ok is false for any other ID.
func formedNumber(id contracts.WaterBodyID) (uint64, bool) {
	digits, ok := strings.CutPrefix(string(id), "wb_f")
	if !ok || digits == "" || strings.TrimLeft(digits, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseUint(digits, 10, 64)
	return n, err == nil
}

// cutLiquid takes cell c, just written to air or built over, out of body b
// (W6, W7, I9): a body whose last cell left is removed. Otherwise the local
// test gives b its seeds (cutSeeds) and restarts its search; its anchor moves
// off c to the smallest-index face-neighbour of c in b or, when c had none,
// to its smallest seed, even a lone one: every other part of a body holds a
// seed. A finite
// body's level follows its cells. The caller checks cutFits first.
func (s *State) cutLiquid(c Cell, b bodySlot) {
	x := s.liquids.index
	if x.empty(b) {
		if !fixedLevel(x.kindOf(b)) && x.litersOf(b) != 0 {
			panic(fmt.Sprintf("world: body %s drained its last cell holding %d L", x.idOf(b), x.litersOf(b)))
		}
		id := x.idOf(b)
		x.setLips(b, nil)
		x.setPending(b, nil)
		x.removeBody(b)
		s.liquids.forget(id)
		return
	}
	seeds := cutSeeds(s, c, b)
	if x.anchorOf(b) == c {
		n, ok := x.smallestNeighbour(c, b)
		if !ok {
			if len(seeds) == 0 {
				panic(fmt.Sprintf("world: body %s lost its anchor's part and holds no seed", x.idOf(b)))
			}
			n = x.cellAt(seeds[0])
		}
		x.setAnchor(b, n)
	}
	s.setSeeds(b, settled(seeds))
	s.relevel(b, true)
}

// runOf is the saved work of the liquid whose material is m.
func (s *State) runOf(m uint16) *liquidRun {
	for k, spec := range s.bundle.liquidSpecs {
		if spec.Material == m {
			return &s.liquids.runs[k]
		}
	}
	panic(fmt.Sprintf("world: no liquid of material %d", m))
}

// forget drops every scan and the search naming body id, which is gone.
func (l *liquidState) forget(id contracts.WaterBodyID) {
	for k := range l.runs {
		l.runs[k].scans = slices.DeleteFunc(l.runs[k].scans, func(sc liquidScan) bool { return sc.Body == id })
		l.runs[k].dropSplit(id)
	}
}
