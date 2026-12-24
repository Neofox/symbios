package world

import (
	"slices"

	"symbios/generated/go/contracts"
)

// Read the live index at the bed, never the highest liquid in the column.
// This also observes level-only commits, splits and merges without visiting
// every affected bed when the body list changes.
func (x *liquidIndex) bedDepthMM(bed Cell, material uint16) int64 {
	above := Cell{bed.X, bed.Y + 1, bed.Z}
	slot := x.slotAt(above)
	if slot == 0 || x.liquidOf(slot) != material {
		return 0
	}
	return max(0, x.levelOf(slot)-x.bottom(above.Y))
}

// An edit or flow can change a receiver without a local cell write.
// In particular a rising body becomes a claimant even with all slots
// occupied. Recheck the offers next step. Resolve surviving reservations
// now, while the previous anchor list can still identify a merge.
func (s *State) reconcileFieldReceivers() {
	f := s.fields
	f.poolCapped = false
	if len(f.PoolRain) > 0 {
		s.reassignPoolRain()
	}
	if len(f.Withdrawals) > 0 {
		s.beginSoilPass()
	}
}

// rename makes each change's body the cell's owner after the step's merges,
// following the tick's merges (the Task 10 ruling, as amended by the final
// review): a same-tick split relabels after the write, and the viewer floods
// each fresh body from its anchor.
func (t *liquidTick) rename() {
	for i := range t.changes {
		ch := &t.changes[i]
		if ch.Body == nil {
			continue
		}
		id := t.survivor(*ch.Body)
		ch.Body = &id
	}
}

// survivor is body id followed through the tick's merges to the body that
// holds its cells now (W5): id itself when no merge absorbed it.
func (t *liquidTick) survivor(id contracts.WaterBodyID) contracts.WaterBodyID {
	for {
		next, ok := t.merged[id]
		if !ok {
			return id
		}
		id = next
	}
}

// survivingFalls is falls, body b's as the tick began, with each target
// followed through the tick's merges (survivor), in a new slice so the
// tick's start list is never written. A fall whose target merged into b
// itself is left out: the merge closed it. redirtyClosed then reads a fall
// whose target the step absorbed at the body that took it (the final
// re-review's question 2).
func (t *liquidTick) survivingFalls(b contracts.WaterBodyID, falls []contracts.WaterFall) []contracts.WaterFall {
	if len(t.merged) == 0 {
		return falls
	}
	out := make([]contracts.WaterFall, 0, len(falls))
	for _, f := range falls {
		if f.To = t.survivor(f.To); f.To != b {
			out = append(out, f)
		}
	}
	return out
}

// redirtyClosed sends body b's lips beside the at of each fall in was that
// now lacks, and whose target still exists and is not lower than b, back to
// its liquid's dirty set. closeFalls covers a fall that phases 1 and 2
// close; this covers one the step's pass closes (a merge or a pour lifts the
// target, a spread lowers the source), dropped at commit, and one an edit
// closes (editCell). The next pass then runs the lip rule at the levels
// that closed it: a target that is not lower takes the connecting write
// that merges the two (W5, I7). Without it the source's lips stay settled
// and the pair rests apart for good.
func (s *State) redirtyClosed(b bodySlot, was, now []contracts.WaterFall) {
	if slices.Equal(was, now) {
		return
	}
	x := s.liquids.index
	var lips []int32
	for _, f := range was {
		if slices.Contains(now, f) {
			continue
		}
		if d, ok := x.slotOf(f.To); !ok || x.levelOf(d) < x.levelOf(b) {
			continue
		}
		for _, i := range x.lips(b) {
			if touches(x.cellAt(i), cellOf(f.At)) {
				lips = append(lips, i)
			}
		}
	}
	if len(lips) == 0 {
		return
	}
	slices.Sort(lips)
	run := s.runOf(x.liquidOf(b))
	run.dirty = mergeSorted(run.dirty, slices.Compact(lips))
}

// commit writes the body list once for the tick, and only when a body of a
// liquid that stepped differs from the tick's start, or the tick formed or
// removed one: each body as the liquid index holds it, its anchor, level and
// litres, and its falls from the lips counted at its level as the step began,
// as the spill counted them (I15), into bodies strictly lower than it now
// (I7). A body the tick formed counts its lips at its level now. Each body
// lists its pending seeds as the index holds them. It reports whether it
// wrote.
func (t *liquidTick) commit(due []int) bool {
	s, x := t.s, t.s.liquids.index
	stepped := func(m uint16) bool {
		return slices.ContainsFunc(due, func(k int) bool { return s.bundle.liquidSpecs[k].Material == m })
	}
	after := make([]contracts.WaterBody, 0, len(x.byID))
	changed := len(x.byID) != len(t.before)
	for _, e := range x.byID {
		b := e.slot
		prior, found := t.prior(e.id)
		w := prior
		if !found {
			w = contracts.WaterBody{ID: e.id, Kind: x.kindOf(b), Falls: []contracts.WaterFall{}}
			changed = true
		}
		if stepped(x.liquidOf(b)) {
			w = x.indexed(w, b)
			w.Falls = s.fallsAt(b, t.startLevel(b))
			s.redirtyClosed(b, t.survivingFalls(e.id, prior.Falls), w.Falls)
			changed = changed || !sameBody(w, prior)
		}
		after = append(after, w)
	}
	if changed {
		s.setWater(after)
	}
	return changed
}

// indexed is body list entry w of body b with the fields the liquid index
// keeps for it now: its anchor, a finite body's level and litres, and its
// pending seeds. Its ID, kind, inflow and falls stay w's: the commit lists
// the falls, and an edit filters them (editCell).
func (x *liquidIndex) indexed(w contracts.WaterBody, b bodySlot) contracts.WaterBody {
	w.Anchor = posOf(x.anchorOf(b))
	if !fixedLevel(w.Kind) {
		liters := x.litersOf(b)
		w.LevelMm, w.VolumeLiters = x.levelOf(b), &liters
	}
	w.Pending = x.pendingPos(b)
	return w
}

// sameBody reports whether a and b agree on every field the world
// fingerprint covers.
func sameBody(a, b contracts.WaterBody) bool {
	value := func(p *int64) int64 {
		if p == nil {
			return -1
		}
		return *p
	}
	frozen := func(p *bool) bool { return p != nil && *p }
	return a.ID == b.ID && a.Kind == b.Kind && a.Anchor == b.Anchor && a.LevelMm == b.LevelMm &&
		value(a.VolumeLiters) == value(b.VolumeLiters) && value(a.InflowLitersPerTick) == value(b.InflowLitersPerTick) &&
		slices.Equal(a.Falls, b.Falls) && slices.Equal(a.Pending, b.Pending) && frozen(a.Frozen) == frozen(b.Frozen) && slices.Equal(a.Holes, b.Holes)
}

// bodyChange is a flow event's water: the full body of each body whose
// fingerprinted fields differ from before, or which before lacks, ascending
// by ID, and the IDs before lists that are gone. Both lists are ascending by
// ID, as the body list always is.
func (s *State) bodyChange(before []contracts.WaterBody) contracts.WaterChange {
	ch := contracts.WaterChange{Bodies: []contracts.WaterBody{}, Removed: []contracts.WaterBodyID{}}
	i := 0
	for _, b := range s.volume.Water() {
		for i < len(before) && before[i].ID < b.ID {
			ch.Removed = append(ch.Removed, before[i].ID)
			i++
		}
		if i < len(before) && before[i].ID == b.ID {
			if !sameBody(before[i], b) {
				ch.Bodies = append(ch.Bodies, b)
			}
			i++
			continue
		}
		ch.Bodies = append(ch.Bodies, b)
	}
	for ; i < len(before); i++ {
		ch.Removed = append(ch.Removed, before[i].ID)
	}
	return ch
}

// emitFlow drafts a flow event (W11): no actor, no correlation, no subject.
// The runtime stamps it as it stamps an edit.
func emitFlow(out *StepOutput, e contracts.BlocksChangedEvent) {
	out.Emit(EventDraft{SubjectIDs: []contracts.EntityID{}, Payload: contracts.WorldEventPayload{BlocksChangedEvent: &e}})
}
