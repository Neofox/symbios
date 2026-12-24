package world

import (
	"cmp"
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
)

// Ice on still pools (liquids law 9, W2.1). A finite pool of field water
// freezes whole after a cold spell over its anchor's region and thaws after a
// warm one, once per water step, after the pass:
//   - unfrozen, ColdMS counts the step's elapsed time while the air is at or
//     below iceFreezeAtOrBelowDeciC and restarts otherwise; the pool freezes
//     when it reaches iceFreezeAfterMs;
//   - frozen, WarmMS counts while the air is above iceThawAboveDeciC and
//     restarts otherwise; the thaw is due when it reaches iceThawAfterMs.
//
// A due thaw waits while a creature's feet stand on the pool's ice, counting
// DeferredMS. After a whole day of waiting the creatures on it move to the
// nearest standable cell off any ice, and the pool thaws. A frozen pool
// loses nothing to evaporation and holds the rain and snow that fall on it
// in transit until its thaw, while its water keeps flowing beneath: its
// spill, falls, spreads, merges and splits go on. The ice is the highest
// liquid cell of each column whose top is a frozen body's: the cells carry
// ice bits, derived, never saved, over which a creature can stand.

// bodyIce is one pool's ice state, in the water liquid's checkpoint entry.
// An unfrozen pool with no count has none.
type bodyIce struct {
	Body       contracts.WaterBodyID `json:"body"`
	ColdMS     int64                 `json:"coldMs"`
	WarmMS     int64                 `json:"warmMs"`
	DeferredMS int64                 `json:"deferredMs"`
	Frozen     bool                  `json:"frozen"`
}

func (e *bodyIce) UnmarshalJSON(data []byte) error {
	type wire bodyIce
	return decodeCompleteRecord(data, (*wire)(e), "ice")
}

func compareIce(e bodyIce, id contracts.WaterBodyID) int { return cmp.Compare(e.Body, id) }

// iceOf is body id's ice state, or none.
func (l *liquidState) iceOf(id contracts.WaterBodyID) (bodyIce, bool) {
	i, ok := slices.BinarySearchFunc(l.Ice, id, compareIce)
	if !ok {
		return bodyIce{}, false
	}
	return l.Ice[i], true
}

// bodyFrozen reports whether body id is frozen.
func (s *State) bodyFrozen(id contracts.WaterBodyID) bool {
	e, ok := s.liquids.iceOf(id)
	return ok && e.Frozen
}

// frozenFlag is the published frozen member of body id: true or absent.
func (s *State) frozenFlag(id contracts.WaterBodyID) *bool {
	if !s.bodyFrozen(id) {
		return nil
	}
	frozen := true
	return &frozen
}

// anyFrozen reports whether a body is frozen.
func (l *liquidState) anyFrozen() bool {
	return slices.ContainsFunc(l.Ice, func(e bodyIce) bool { return e.Frozen })
}

// iceable reports whether body b can freeze: a finite pool of field water.
func (s *State) iceable(b bodySlot) bool {
	x := s.liquids.index
	return x.liquidOf(b) == s.bundle.fields.water && !fixedLevel(x.kindOf(b))
}

// inheritIce gives a split part the ice state of the body it left.
func (l *liquidState) inheritIce(from, part contracts.WaterBodyID) {
	e, ok := l.iceOf(from)
	if !ok {
		return
	}
	e.Body = part
	i, _ := slices.BinarySearchFunc(l.Ice, part, compareIce)
	l.Ice = slices.Insert(slices.Clone(l.Ice), i, e)
}

// forgetIce drops the ice state of body id, which is gone.
func (l *liquidState) forgetIce(id contracts.WaterBodyID) {
	if i, ok := slices.BinarySearchFunc(l.Ice, id, compareIce); ok {
		l.Ice = slices.Delete(slices.Clone(l.Ice), i, i+1)
	}
}

// regionAir is the air temperature of the region holding column (x, z).
func (s *State) regionAir(c Cell) int64 {
	i := slices.Index(weatherRegions[:], s.weatherRegionAt(c.X, c.Z))
	return int64(s.weather.Regions[i].TemperatureDeciC)
}

// stepIce advances every pool's ice by dtMS, the water step's elapsed time,
// in ascending body ID, and returns the bodies that froze or thawed. It
// writes their frozen member through setWater and refreshes the ice bits
// and stand pages, counting them with done, the pages the step's cell batch
// rebuilt.
//
// It runs after the step's pass and flow event, so the credits a frozen pool
// held arrive on the water step after its thaw, not in it: delivering them
// in the thaw step would take a second pass and a second flow event.
func (s *State) stepIce(dtMS int64, done []int) []contracts.WaterBodyID {
	w := s.bundle.manifest.Climate.Winter
	if !w.Enabled {
		return nil
	}
	x := s.liquids.index
	day := s.Clock.DayLengthMillis
	next := make([]bodyIce, 0, len(s.liquids.Ice))
	var changed []contracts.WaterBodyID
	var nav *Navigation
	for _, e := range x.byID {
		b := e.slot
		if !s.iceable(b) {
			continue
		}
		cur, _ := s.liquids.iceOf(e.id)
		cur.Body = e.id
		air := s.regionAir(x.anchorOf(b))
		switch {
		case !cur.Frozen:
			if air <= w.IceFreezeAtOrBelowDeciC {
				cur.ColdMS = min(cur.ColdMS+dtMS, w.IceFreezeAfterMs)
			} else {
				cur.ColdMS = 0
			}
			if cur.ColdMS >= w.IceFreezeAfterMs {
				cur = bodyIce{Body: e.id, Frozen: true}
				changed = append(changed, e.id)
			}
		case air <= w.IceThawAboveDeciC:
			cur.WarmMS, cur.DeferredMS = 0, 0
		default:
			cur.WarmMS = min(cur.WarmMS+dtMS, w.IceThawAfterMs)
			if cur.WarmMS < w.IceThawAfterMs {
				break
			}
			on := s.creaturesOnIce(b)
			if len(on) > 0 {
				cur.DeferredMS = min(cur.DeferredMS+dtMS, day)
				if cur.DeferredMS < day {
					break
				}
				if nav == nil {
					var err error
					if nav, err = s.Navigation(); err != nil {
						cur.DeferredMS = 0
						break
					}
				}
				if !s.relocateAll(nav, on) {
					// No cell off the ice: the pool stays frozen under the
					// creatures, and the search waits another whole day.
					cur.DeferredMS = 0
					break
				}
			}
			cur = bodyIce{Body: e.id}
			changed = append(changed, e.id)
		}
		if cur != (bodyIce{Body: e.id}) {
			next = append(next, cur)
		}
	}
	if len(next) == 0 {
		next = nil
	}
	s.liquids.Ice = next
	changed = append(changed, s.stepHoles()...)
	slices.Sort(changed)
	if changed = slices.Compact(changed); len(changed) > 0 {
		s.setWater(s.volume.Water())
		s.refreshMorePages(done, s.refreshIce())
	}
	return changed
}

// creaturesOnIce lists, ascending, the creatures whose feet stand on body
// b's ice.
func (s *State) creaturesOnIce(b bodySlot) []contracts.EntityID {
	x := s.liquids.index
	var on []contracts.EntityID
	for _, id := range s.order {
		if f, ok := s.feetOf(s.entities[id]); ok && s.onIce(f) && x.slotAt(Cell{f.X, f.Y - 1, f.Z}) == b {
			on = append(on, id)
		}
	}
	return on
}

// onIce reports whether feet cell f stands on an ice cell.
func (s *State) onIce(f Cell) bool {
	return f.Y > 0 && s.iceCell(Cell{f.X, f.Y - 1, f.Z})
}

// iceCell reports whether c is an ice cell.
func (s *State) iceCell(c Cell) bool {
	return s.ice != nil && s.volume.Inside(c.X, c.Y, c.Z) && iceAt(s.ice, s.volume, c)
}

// relocateAll moves each creature on thawing ice to the nearest standable
// cell off the ice (firmCell) and reports whether every one found a cell. A
// creature that found none stays where it is, on the ice.
func (s *State) relocateAll(n *Navigation, ids []contracts.EntityID) bool {
	all := true
	for _, id := range ids {
		e := s.entities[id]
		f, ok := s.feetOf(e)
		if !ok {
			continue
		}
		p, ok := s.firmCell(n, f, f.Y-1, false)
		if !ok {
			all = false
			continue
		}
		e.Transform.Position = n.Centre(p)
	}
	return all
}

// firmCell is the nearest standable cell to p whose floor is not ice, by
// Manhattan distance, then y, z and x, all ascending, preferring a cell at or
// above layer surface, the ice the creature stood on. With iceLast, the
// nearest standable cell on ice, the lowered ice a dropped creature can still
// stand on, comes next, for a creature that must stand somewhere; otherwise a
// cell on ice is never taken. Every cell below that layer, the pond's own
// footprint under the ice and any cave under it included, is the last resort,
// so a cave under a pond never wins over its shore or its lowered ice.
func (s *State) firmCell(n *Navigation, p Cell, surface int, iceLast bool) (Cell, bool) {
	sx, sy, sz := s.volume.Size()
	var below, onIce Cell
	var haveBelow, haveOnIce bool
	for d := 0; d <= sx+sy+sz; d++ {
		for y := max(0, p.Y-d); y <= min(sy-1, p.Y+d); y++ {
			ry := d - absInt(y-p.Y)
			for z := max(0, p.Z-ry); z <= min(sz-1, p.Z+ry); z++ {
				rx := ry - absInt(z-p.Z)
				for _, x := range [2]int{p.X - rx, p.X + rx} {
					c := Cell{x, y, z}
					switch {
					case !n.Standable(c):
					case s.onIce(c):
						if iceLast && !haveOnIce {
							onIce, haveOnIce = c, true
						}
					case y >= surface:
						return c, true
					case !haveBelow:
						below, haveBelow = c, true
					}
					if rx == 0 {
						break
					}
				}
			}
		}
	}
	switch {
	case haveOnIce:
		return onIce, true
	case haveBelow:
		return below, true
	}
	return Cell{}, false
}

// relocateDropped moves at once each creature that stood on ice before the
// step (old) and stands on nothing now to the nearest standable cell off the
// ice: the ice under it went with the water. With no such cell it stands on
// the nearest ice instead, so it is never left unsupported while a standable
// cell exists.
func (s *State) relocateDropped(old []*cellBits) {
	if old == nil {
		return
	}
	var nav *Navigation
	for _, id := range s.order {
		e := s.entities[id]
		f, ok := s.feetOf(e)
		if !ok || f.Y < 1 {
			continue
		}
		floor := Cell{f.X, f.Y - 1, f.Z}
		if !old[s.volume.ChunkOf(floor.X, floor.Y, floor.Z)].has(localCell(floor)) {
			continue
		}
		if nav == nil {
			var err error
			if nav, err = s.Navigation(); err != nil {
				return
			}
		}
		if nav.Standable(f) {
			continue
		}
		if p, ok := s.firmCell(nav, f, floor.Y, true); ok {
			e.Transform.Position = nav.Centre(p)
		}
	}
}

// liftEmbedded moves each creature whose feet are inside ice, as a wading
// creature's are once its pool freezes, onto the ice: to the cell above, or,
// if it cannot stand there, as relocateDropped moves a creature. Creatures go
// in ascending ID. Feet never stand inside ice (buildPage).
func (s *State) liftEmbedded() {
	if s.ice == nil {
		return
	}
	var nav *Navigation
	for _, id := range s.order {
		e := s.entities[id]
		f, ok := s.feetOf(e)
		if !ok || !s.iceCell(f) {
			continue
		}
		if nav == nil {
			var err error
			if nav, err = s.Navigation(); err != nil {
				return
			}
		}
		up := Cell{f.X, f.Y + 1, f.Z}
		if nav.Standable(up) {
			e.Transform.Position = nav.Centre(up)
		} else if p, ok := s.firmCell(nav, up, f.Y, true); ok {
			e.Transform.Position = nav.Centre(p)
		}
	}
}

// deriveIce is the ice bits per volume chunk: the highest liquid cell of each
// column whose top belongs to a frozen body, but for its holes. It is nil
// without ice.
func (s *State) deriveIce() []*cellBits {
	if !s.liquids.anyFrozen() {
		return nil
	}
	x := s.liquids.index
	var frozen [maxLiquidBodies + 1]bool
	for _, e := range s.liquids.Ice {
		if b, ok := x.slotOf(e.Body); ok && e.Frozen {
			frozen[b] = true
		}
	}
	var out []*cellBits
	for col, cols := range x.columns {
		if cols == nil || !slices.ContainsFunc(cols.counts, func(c columnCount) bool { return frozen[c.Body] }) {
			continue
		}
		x0, z0 := col%x.nx*16, col/x.nx*16
		for j, y := range cols.top {
			if y < 0 {
				continue
			}
			c := Cell{x0 + j%16, int(y), z0 + j/16}
			if !frozen[x.slotAt(c)] || len(s.liquids.Holes) > 0 && s.holeAt(c) {
				continue
			}
			if out == nil {
				out = make([]*cellBits, s.volume.ChunkCount())
			}
			k := s.volume.ChunkOf(c.X, c.Y, c.Z)
			if out[k] == nil {
				out[k] = new(cellBits)
			}
			out[k].mark(localCell(c))
		}
	}
	return out
}

// refreshIce rederives the ice bits and returns the stand pages they change:
// each chunk whose bits differ, and the chunk above it, which holds the feet
// over a chunk's top layer.
func (s *State) refreshIce() []int {
	old := s.ice
	if old == nil && !s.liquids.anyFrozen() {
		return nil
	}
	next := s.deriveIce()
	x := s.liquids.index
	n := s.volume.ChunkCount()
	var pages []int
	for k := range n {
		var a, b *cellBits
		if old != nil {
			a = old[k]
		}
		if next != nil {
			b = next[k]
		}
		if (a == nil) == (b == nil) && (a == nil || *a == *b) {
			if a != nil {
				next[k] = a
			}
			continue
		}
		pages = append(pages, k)
		if above := k + x.nx*x.nz; above < n {
			pages = append(pages, above)
		}
	}
	s.ice = next
	return pages
}

// initIce adopts the start world's frozen pools, frozen with no count.
func (s *State) initIce() error {
	x := s.liquids.index
	for _, w := range s.volume.Water() {
		if len(w.Holes) > 0 {
			return fmt.Errorf("world: start body %s has holes in its ice", w.ID)
		}
		if w.Frozen == nil || !*w.Frozen {
			continue
		}
		b, _ := x.slotOf(w.ID)
		if !s.bundle.manifest.Climate.Winter.Enabled || !s.iceable(b) {
			return fmt.Errorf("world: start body %s is frozen, but it cannot freeze", w.ID)
		}
		s.liquids.Ice = append(s.liquids.Ice, bodyIce{Body: w.ID, Frozen: true})
	}
	if s.liquids.Ice != nil {
		s.ice = s.deriveIce()
		s.index = s.bundle.buildIndex(s.volume, s.static, s.ice)
	}
	return nil
}

// checkIce refuses ice a checkpoint could not have saved: entries must be
// ascending and unique, name pools of field water, and hold the counts the
// law leaves (an unfrozen pool counting cold, a frozen one counting warm,
// deferring only a due thaw for at most a day, a deferral restarted at zero
// when no creature found a cell off the ice), and agree with the body list's
// frozen members. Without winter there is none.
func (s *State) checkIce(ice []bodyIce) error {
	w := s.bundle.manifest.Climate.Winter
	x := s.liquids.index
	if len(ice) > 0 && !w.Enabled {
		return fmt.Errorf("world: checkpoint ice without winter")
	}
	if len(ice) > maxLiquidBodies {
		return fmt.Errorf("world: checkpoint has too much ice")
	}
	day := s.Clock.DayLengthMillis
	for i, e := range ice {
		b, ok := x.slotOf(e.Body)
		if !ok || !s.iceable(b) || (i > 0 && ice[i-1].Body >= e.Body) {
			return fmt.Errorf("world: checkpoint ice of %s is out of order or names no pool of field water", e.Body)
		}
		valid := e.Frozen && e.ColdMS == 0 && e.WarmMS >= 0 && e.WarmMS <= w.IceThawAfterMs &&
			e.DeferredMS >= 0 && e.DeferredMS <= day && (e.DeferredMS == 0 || e.WarmMS == w.IceThawAfterMs)
		if !e.Frozen {
			valid = e.ColdMS > 0 && e.ColdMS < w.IceFreezeAfterMs && e.WarmMS == 0 && e.DeferredMS == 0
		}
		if !valid {
			return fmt.Errorf("world: checkpoint ice of %s holds impossible counts %+v", e.Body, e)
		}
	}
	for _, body := range s.volume.Water() {
		i, found := slices.BinarySearchFunc(ice, body.ID, compareIce)
		if frozen := body.Frozen != nil && *body.Frozen; frozen != (found && ice[i].Frozen) {
			return fmt.Errorf("world: checkpoint ice of %s disagrees with its frozen member", body.ID)
		}
	}
	return nil
}
