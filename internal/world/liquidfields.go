package world

import (
	"cmp"
	"slices"

	"symbios/generated/go/contracts"
)

// The writer resolves existing receivers against the live index before
// spill. A film that needs a new cell competes later in the dirty pass,
// after existing bodies have taken their new levels.
func (t *liquidTick) settleFields(spec liquidSpec, run *liquidRun) {
	t.pools = nil
	s := t.s
	f, x := s.fields, s.liquids.index
	if spec.Material != s.bundle.fields.water {
		return
	}
	if s.routeSurface(surfaceVisitLimit) > 0 {
		f.poolCapped = false
	}
	// A frozen pool's credits wait for its thaw (liquids law 9).
	recheck := len(f.Withdrawals) > 0 || s.deliverableRain()
	if recheck {
		t.settleBodies(run)
	}
	if len(f.Pools) == 0 || !recheck && f.poolCapped && len(x.byID) >= maxLiquidBodies {
		return
	}
	f.poolCapped = len(x.byID) >= maxLiquidBodies
	for _, o := range f.Pools {
		ml := s.readyPool(o)
		if ml == 0 {
			continue
		}
		c := Cell{o.Bed.X, o.Bed.Y + 1, o.Bed.Z}
		b := x.slotAt(c)
		if b == 0 {
			b = s.claimant(c, spec.Material)
		}
		switch {
		case b == 0:
			if len(x.byID) < maxLiquidBodies && ml/1000*1000 >= spec.MinDepthMm*columnMLPerMM {
				t.pools = append(t.pools, o)
			} else if len(x.byID) >= maxLiquidBodies && ml/1000*1000 >= spec.MinDepthMm*columnMLPerMM {
				s.tickFieldWork().BodyCapacityDenials++
			}
			continue
		case f.absorbFixedRunoff(x.kindOf(b), ml):
			// The boundary accepted all the offered mL.
		default:
			ml = 1000 * x.fieldCredit(b, t.liters[b-1], ml/1000)
			if ml == 0 {
				continue
			}
			t.liters[b-1] += ml / 1000
			run.ledger.FieldIn += ml / 1000
			if x.slotAt(c) == 0 {
				run.dirty = mergeSorted(run.dirty, []int32{x.index(c)})
			}
		}
		s.takeFilm(o.Bed, ml)
		recheck = true
	}
	// Recheck in one pass after debits. The slice was immutable
	// while selecting and applying credits.
	if recheck {
		f.detach()
		s.recheckPools()
	}
	slices.SortFunc(t.pools, func(a, b poolOffer) int {
		return cmp.Or(cmp.Compare(a.Since, b.Since), compareBed(a.Bed, b.Bed))
	})
}

// A liquid without a supporting bed receives the runoff at contact. Queue
// whole litres for the same writer that settles direct rain on a body and
// leave fractional change in this column. Fixed levels absorb exact mL.
func (s *State) receiveUnsupportedRunoff(contact Cell, ml int64) {
	x := s.liquids.index
	b := x.slotAt(contact)
	if s.fields.absorbFixedRunoff(x.kindOf(b), ml) {
		return
	}
	liters := ml / 1000
	if change := ml % 1000; change > 0 {
		liters += s.returnChange(contact, change)
	}
	if liters > 0 {
		s.fields.creditPool(x.idOf(b), liters*1000)
	}
}

func (f *fieldState) absorbFixedRunoff(kind contracts.WaterBodyKind, ml int64) bool {
	switch kind {
	case contracts.WaterBodyKindSea:
		f.SurfaceToSeaML += ml
	case contracts.WaterBodyKindSpring:
		f.SurfaceToSpringML += ml
	default:
		return false
	}
	return true
}

// Replaying the queue validates each source and reserves each zone's
// spare capacity once, before any credits. A column can request both
// infiltration and evaporation. The two share one body-wide stock. A zone
// that froze after its request takes in nothing: the water stays in the
// body. The replay itself keeps the request, so a checkpoint taken between
// the freeze and the settlement still restores exactly.
func (t *liquidTick) settleBodies(run *liquidRun) {
	s := t.s
	f, x := s.fields, s.liquids.index
	f.detach()
	pass := s.beginSoilPass()
	var source [maxLiquidBodies + 1]Cell
	for _, w := range f.Withdrawals {
		absorb := w.AbsorbML
		if absorb > 0 {
			bed := Cell{w.Source.X, w.Source.Y - 1, w.Source.Z}
			i, _ := f.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
			if s.zoneFrozen(f.Patches[i].zoneAt(bed)) {
				pass.held[x.slotAt(w.Source)] -= absorb
				absorb = 0
			} else {
				p := f.editPatch(i)
				p.zoneAt(bed).WaterML += absorb
				f.InfiltrationML += absorb
				f.setActive(p.Key, true)
			}
		}
		if absorb > 0 || w.EvaporateML > 0 {
			source[x.slotAt(w.Source)] = w.Source
		}
		f.OpenEvaporationML += w.EvaporateML
	}
	// Reuse the detached queue between intervals. Clones detach before
	// appending. Keep at most 2.5 MiB of these pointer-free rows on arm64.
	const maxRetainedWithdrawals = 1 << 16
	if cap(f.Withdrawals) <= maxRetainedWithdrawals {
		f.Withdrawals = f.Withdrawals[:0]
	} else {
		f.Withdrawals = nil
	}
	var rain fieldReservations
	var frozen []poolCredit
	for _, in := range f.PoolRain {
		// Rain and snow on the ice stay in transit until the thaw, and
		// arrive on the water step after it (stepIce).
		if s.bodyFrozen(in.Body) {
			frozen = append(frozen, in)
			continue
		}
		b, _ := x.slotOf(in.Body)
		rain[b] = in.ML
		if pass.held[b] == 0 {
			source[b] = x.anchorOf(b)
		}
	}
	f.PoolRain = frozen
	for _, e := range x.byID {
		b := e.slot
		withdraw, credit := pass.held[b], rain[b]
		if withdraw == 0 && credit == 0 {
			continue
		}
		// Round just once per body. Give the excess part of a litre
		// to the last requesting surface. On the next exchange spend
		// that local change before breaking another litre.
		in, out := credit/1000, (withdraw+999)/1000
		change := credit%1000 + out*1000 - withdraw
		if change > 0 {
			whole := s.returnChange(source[b], change)
			offset := min(out, whole)
			out -= offset
			in += whole - offset
		}
		if accepted := x.fieldCredit(b, t.liters[b-1]-out, in); accepted < in {
			f.creditPool(e.id, 1000*(in-accepted))
			in = accepted
		}
		t.liters[b-1] += in - out
		run.ledger.FieldIn += in
		run.ledger.FieldOut += out
	}
}

func (s *State) returnChange(source Cell, ml int64) int64 {
	f := s.fields
	bed, ok := s.surfaceAfterEdit(source)
	if !ok {
		// No solid below the run. The physical floor is closed and
		// owns change even after the last liquid cell disappears.
		f.labStocks.markSparse()
		base := surfaceColumn(source)
		i, found := slices.BinarySearchFunc(f.Floor, base, compareFloor)
		if !found {
			f.Floor = slices.Insert(f.Floor, i, floorFilm{Base: base})
		}
		ml += f.Floor[i].ML
		f.Floor[i].ML = ml % 1000
		if f.Floor[i].ML == 0 {
			f.Floor = slices.Delete(f.Floor, i, i+1)
		}
		return ml / 1000
	}
	i, _ := f.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
	p := f.editPatch(i)
	p.Beds = creditFilm(p.Beds, bedBalance{Bed: bed, FilmML: ml})
	f.setActive(p.Key, true)
	j, _ := slices.BinarySearchFunc(p.Beds, bed, compareBalance)
	site := p.Beds[j]
	// A queued bed under this same body has a known receiver, as in
	// readyPool. Return whole litres formed from change immediately,
	// even if routing ran out of visits. Never borrow from an active walk.
	if f.Surface.Walk != nil && f.Surface.Walk.contains(bed) {
		return 0
	}
	if site.Routing {
		x := s.liquids.index
		foot := Cell{bed.X, bed.Y + 1, bed.Z}
		if b := x.slotAt(source); b == 0 || b != x.slotAt(foot) {
			return 0
		}
	}
	// Only this exchange and prior fractional change can offset
	// the debit. Whole litres awaiting admission stay in their offer.
	liters := ((site.FilmML-ml)%1000 + ml) / 1000
	if liters > 0 {
		s.takeFilm(bed, liters*1000)
	}
	return liters
}

func (s *State) takeFilm(bed Cell, ml int64) {
	f := s.fields
	i, _ := f.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
	p := f.editPatch(i)
	j, ok := slices.BinarySearchFunc(p.Beds, bed, compareBalance)
	if !ok || ml <= 0 || p.Beds[j].FilmML < ml {
		panic("world: unfunded film transfer")
	}
	p.Beds[j].FilmML -= ml
	if p.Beds[j].FilmML == 0 && p.Beds[j].FilmRemainderUL == 0 {
		p.Beds = slices.Delete(p.Beds, j, j+1)
	}
}

// Admit at most one new basin this round. Open split searches have
// first claim on a free slot. Never consume a formation ID on refusal.
func (p *liquidPass) poolTurn() bool {
	t := p.t
	for len(t.pools) > 0 {
		x := t.s.liquids.index
		// A saved or authored seed set may still be waiting for its
		// first split pass. Reserve the last slot for that search.
		if len(x.byID) >= maxLiquidBodies || len(x.byID) == maxLiquidBodies-1 && slices.ContainsFunc(x.byID, func(e idSlot) bool { return len(x.pendingOf(e.slot)) > 0 }) {
			// Report the remaining candidates the slot decision defers.
			// A previous formation can already have reached another bed.
			for _, o := range t.pools {
				if _, liters := p.formationVolume(o.Bed); liters > 0 {
					t.s.tickFieldWork().BodyCapacityDenials++
				}
			}
			t.pools = nil
			break
		}
		if t.writes >= t.limits.Writes {
			break
		}
		o := t.pools[0]
		t.pools = t.pools[1:]
		if p.admitPool(o.Bed) {
			return true
		}
	}
	return false
}

func (p *liquidPass) formationVolume(bed Cell) (ml, liters int64) {
	s := p.t.s
	f, x := s.fields, s.liquids.index
	i, ok := slices.BinarySearchFunc(f.Pools, bed, compareOffer)
	if !ok {
		return 0, 0
	}
	ml = s.readyPool(f.Pools[i])
	c := Cell{bed.X, bed.Y + 1, bed.Z}
	bottom := x.bottom(c.Y)
	liters = min(ml/1000, (maxBodyLevelMM-bottom)*columnMLPerMM/1000)
	if bottom < -8000 || liters <= 0 || liters*1000 < p.spec.MinDepthMm*columnMLPerMM || s.at(c) != air || s.creatureCell(c) {
		return 0, 0
	}
	// A previous turn may have brought a body here. Its next
	// pre-spill settlement will resolve the offer at the new owner.
	for _, d := range faces {
		if b := x.slotAt(Cell{c.X + d.X, c.Y + d.Y, c.Z + d.Z}); b != 0 && x.liquidOf(b) == p.spec.Material {
			return 0, 0
		}
	}
	return ml, liters
}

func (p *liquidPass) admitPool(bed Cell) bool {
	s := p.t.s
	x := s.liquids.index
	ml, liters := p.formationVolume(bed)
	if liters == 0 {
		return false
	}
	c := Cell{bed.X, bed.Y + 1, bed.Z}
	if !p.admit(c) {
		p.poolRefused = true
		return false
	}
	s.takeFilm(bed, liters*1000)
	s.queuePool(bed, ml-liters*1000)
	p.run.ledger.FieldIn += liters
	id := s.liquids.newFormedID()
	b := x.addBody(id, contracts.WaterBodyKindPool, p.spec.Material, levelWith(x.baseMm, nil, c.Y, liters), liters, c)
	p.fill(c, b)
	return true
}

// When a spread reaches a film during the dirty pass, the receiving body
// exists now. Settle its funded stock before relevel and the next frontier
// decision. Otherwise a new water cell can have a second, deep pool of
// waiting water on its own bed until the next routing pass.
func (p *liquidPass) takeFloodedFilm(c Cell, b bodySlot) {
	s := p.t.s
	if p.spec.Material != s.bundle.fields.water || c.Y == 0 {
		return
	}
	bed := Cell{c.X, c.Y - 1, c.Z}
	ml := s.filmML(bed)
	if ml == 0 {
		return
	}
	x := s.liquids.index
	if !s.fields.absorbFixedRunoff(x.kindOf(b), ml) {
		liters := x.fieldCredit(b, x.litersOf(b), ml/1000)
		if liters == 0 {
			return
		}
		x.setBody(b, x.kindOf(b), x.levelOf(b), x.litersOf(b)+liters)
		p.run.ledger.FieldIn += liters
		ml = liters * 1000
	}
	s.takeFilm(bed, ml)
	s.queuePool(bed, s.filmML(bed))
}
