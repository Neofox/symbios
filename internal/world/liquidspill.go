package world

import (
	"cmp"
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// A merge inherits the absorbed body's used lip capacity. Only water
// released by the spring itself counts against its own inflow.
type spillUse struct{ total, own int64 }

// spillTransfer is one fall share or dry pour of the step, by body ID.
type spillTransfer struct {
	from, to contracts.WaterBodyID
	litres   int64
}

func (t *liquidTick) recordSpill(id contracts.WaterBodyID, litres int64) {
	used := t.released[id]
	used.own += litres
	used.total += litres
	t.released[id] = used
}

// mergeSpill records body gone's merge into keep. The survivor inherits
// the lip capacity both used this step, less the litres either sent the
// other: those stayed in the union, were never debited from it and must
// not be added back to its supply. A spring's own release still counts
// against its inflow.
func (t *liquidTick) mergeSpill(keep, gone contracts.WaterBodyID) {
	var internal int64
	for _, tr := range t.transfers {
		from, to := t.survivor(tr.from), t.survivor(tr.to)
		if from == keep && to == gone || from == gone && to == keep {
			internal += tr.litres
		}
	}
	t.merged[gone] = keep
	used := t.released[keep]
	used.total += t.released[gone].total - internal
	if used.total < 0 {
		panic(fmt.Sprintf("world: merging %s into %s releases %d L", gone, keep, used.total))
	}
	t.released[keep] = used
}

// spillPlan is a body's counted lips shared across its falls (W3, I6, I15).
type spillPlan struct {
	falls    []contracts.WaterFall // fallsOf, in canonical order
	lips     []int64               // per fall: the counted lips that count toward it
	lipCells int64                 // the counted lips
	spill    int64                 // the spill level, when lipCells > 0
}

// A plan depends on the source lips, geometry and relative body levels.
// Volumes at unchanged levels only change the amount poured. Every stored
// slice is immutable and the owning body row detaches before replacement.
type cachedSpill struct {
	revision uint64
	level    int64
	plan     spillPlan
}

func (s *State) cachedPlan(b bodySlot, level int64) *spillPlan {
	x := s.liquids.index
	c := x.bodies[b-1].spill
	if c != nil && c.revision == x.spillRevision && c.level == level && s.liquids.reads == nil {
		return &c.plan
	}
	return nil
}

// planSpill shares body b's counted lips across its falls: each lip counts
// once, toward the first fall whose at is one of its face-neighbours (I6);
// a lip beside no fall's at counts toward the first fall. A self-lip, whose
// trace returns to b, counts too: it is transient, since the air under it is
// b's own frontier and fills in the same pass, and a creature there makes
// the lip a creature cell that waits instead (the Task 6 review's Minor 4).
func (s *State) planSpill(b bodySlot) spillPlan {
	x := s.liquids.index
	if plan := s.cachedPlan(b, x.levelOf(b)); plan != nil {
		return *plan
	}
	p := spillPlan{falls: s.fallsOf(b)}
	p.lips = make([]int64, len(p.falls))
	for _, i := range x.lips(b) {
		c := x.cellAt(i)
		if !x.counted(b, c) {
			continue
		}
		p.lipCells++
		if len(p.falls) > 0 {
			j := slices.IndexFunc(p.falls, func(f contracts.WaterFall) bool { return touches(cellOf(f.At), c) })
			p.lips[max(j, 0)]++
		}
	}
	p.spill, _ = s.spillLevel(b)
	if s.liquids.reads == nil {
		x.ownedBody(b).spill = &cachedSpill{x.spillRevision, x.levelOf(b), p}
	}
	return p
}

// shares splits m litres across the plan's falls: ⌊m · lips / lipCells⌋ to
// each fall after the first, and the rest to the first.
func (p spillPlan) shares(m int64) []int64 {
	out := make([]int64, len(p.falls))
	if len(out) == 0 || p.lipCells == 0 {
		return out
	}
	out[0] = m
	for j := 1; j < len(out); j++ {
		out[j] = m * p.lips[j] / p.lipCells
		out[0] -= out[j]
	}
	return out
}

func touches(a, b Cell) bool {
	d := abs(a.X-b.X) + abs(a.Y-b.Y) + abs(a.Z-b.Z)
	return d == 1
}

func abs(n int) int { return max(n, -n) }

// spill is phase 1: every body of the liquid with counted lips, and every
// spring, in descending start-of-step level, then ascending ID, so the
// spring's water crosses the whole chain in one step. A finite body pours
// what lies above its spill level, at most cap per counted lip; a
// fixed-level body releases what waterbounds gives. Each fall takes its share
// (I6). A body with counted lips and no fall pours at its landing in the
// dirty-cell pass (I8, Task 6), not here.
func (t *liquidTick) spill(spec liquidSpec, run *liquidRun) {
	s, x := t.s, t.s.liquids.index
	var order []bodySlot
	for _, e := range x.byID {
		if b := e.slot; x.liquidOf(b) == spec.Material && len(x.lips(b)) > 0 {
			order = append(order, b)
		}
	}
	// byID is ascending, so the stable sort keeps equal levels by ID.
	slices.SortStableFunc(order, func(a, b bodySlot) int { return cmp.Compare(x.levelOf(b), x.levelOf(a)) })
	for _, b := range order {
		p := s.planSpill(b)
		if p.lipCells == 0 {
			continue
		}
		if len(p.falls) == 0 {
			// No fall takes the water: nothing moves here (the guard keeps a
			// finite body's litres), and each counted lip pours at its
			// landing in the dirty pass (I8). An overflowing body sends its
			// counted lips back there, so a pour the pass once found empty,
			// or that waited, is tried again.
			if fixedLevel(x.kindOf(b)) || t.liters[b-1] > blocks.LitersAt(x.baseMm, x.layers(b), p.spill) {
				var lips []int32
				for _, i := range x.lips(b) {
					if x.counted(b, x.cellAt(i)) {
						lips = append(lips, i)
					}
				}
				run.dirty = mergeSorted(run.dirty, lips)
			}
			continue
		}
		var m int64
		if fixedLevel(x.kindOf(b)) {
			m = run.ledger.release(t.mustPrior(x.idOf(b)), spec, p.lipCells)
		} else {
			m = min(t.liters[b-1]-blocks.LitersAt(x.baseMm, x.layers(b), p.spill), spec.Cap*p.lipCells)
			if m <= 0 {
				continue
			}
			t.liters[b-1] -= m
		}
		t.recordSpill(x.idOf(b), m)
		for j, share := range p.shares(m) {
			if share == 0 {
				continue
			}
			t.transfers = append(t.transfers, spillTransfer{x.idOf(b), p.falls[j].To, share})
			d, ok := x.slotOf(p.falls[j].To)
			if !ok {
				panic(fmt.Sprintf("world: %s falls into %s, which the liquid index does not hold", x.idOf(b), p.falls[j].To))
			}
			if fixedLevel(x.kindOf(d)) {
				run.ledger.absorb(x.kindOf(d), share)
			} else {
				t.liters[d-1] += share
			}
		}
	}
}

// relevel is phase 2: each finite body of the liquid whose volume changed in
// the step takes its litres and the level LevelOf gives over its layers, in
// the liquid index at once, so the dirty pass classifies against it
// (State.relevel). No pass runs yet, so a move to another layer schedules a
// scan of every layer from the old to the new in the run (I16), and a rise
// sends the body's depth waiters back to its dirty set (I11).
func (t *liquidTick) relevel(spec liquidSpec, run *liquidRun) {
	s, x := t.s, t.s.liquids.index
	for _, e := range x.byID {
		b := e.slot
		if x.liquidOf(b) != spec.Material || fixedLevel(x.kindOf(b)) || t.liters[b-1] == x.litersOf(b) {
			continue
		}
		gained := t.liters[b-1] > x.litersOf(b)
		x.setBody(b, x.kindOf(b), x.levelOf(b), t.liters[b-1])
		s.relevel(b, gained)
	}
}

// closeFalls ends phase 2: each fall a body of the liquid listed as the
// step began, whose target is no longer lower than the body now, closes,
// and the body's lips beside the fall's at go back to the dirty set. The
// step's pass then runs the lip rule on them at the levels phases 1 and 2
// left: a target that is not lower takes the connecting write that merges
// the two (W5, I7). Without it, a source that its spill brings down to its
// target's level keeps its lips settled, and an inflow that lifts it again
// next step reopens the fall: the pair swings forever and never merges.
func (t *liquidTick) closeFalls(spec liquidSpec, run *liquidRun) {
	x := t.s.liquids.index
	var lips []int32
	for _, w := range t.before {
		b, ok := x.slotOf(w.ID)
		if !ok || x.liquidOf(b) != spec.Material {
			continue
		}
		for _, f := range w.Falls {
			if d, ok := x.slotOf(f.To); !ok || x.levelOf(d) < x.levelOf(b) {
				continue
			}
			for _, i := range x.lips(b) {
				if touches(x.cellAt(i), cellOf(f.At)) {
					lips = append(lips, i)
				}
			}
		}
	}
	slices.Sort(lips)
	run.dirty = mergeSorted(run.dirty, slices.Compact(lips))
}
