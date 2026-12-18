package world

import (
	"fmt"
	"maps"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

const (
	surfaceVisitLimit = 8192
	surfaceLayerML    = blocks.LayerMm * columnMLPerMM
)

// A dry member of a closed, water-bearing contour can become a spill
// path between storms. An edit wakes a search from the affected face,
// without pinning a donor that may itself have dried out or moved.
type dryFlat uint8

const (
	flatNone dryFlat = iota
	flatRetained
	flatQueued
)

// An offer references the film on its bed. No water goes into transit
// and no liquid slot or body identity survives a topology change.
type poolOffer struct {
	Bed   Cell           `json:"bed"`
	ML    int64          `json:"ml"`
	Since contracts.Tick `json:"since"`
}

func compareOffer(a poolOffer, b Cell) int { return compareBed(a.Bed, b) }

func (s *State) filmML(bed Cell) int64 {
	if p := s.fieldPatchAt(bed.X, bed.Z); p != nil {
		if i, ok := slices.BinarySearchFunc(p.Beds, bed, compareBalance); ok {
			return p.Beds[i].FilmML
		}
	}
	return 0
}

func (s *State) poolAmount(bed Cell, ml int64) int64 {
	if ml <= 0 || !s.fieldSupport(bed) {
		return 0
	}
	water := s.bundle.fields.water
	c := Cell{bed.X, bed.Y + 1, bed.Z}
	if !s.liquids.index.inside(c) {
		return 0
	}
	// A fixed boundary can absorb an exact mL transfer. A local
	// fraction at a finite body is film, not a blocked admission.
	if ml < 1000 {
		x := s.liquids.index
		if b := x.slotAt(c); b == 0 || x.liquidOf(b) != water || !fixedLevel(x.kindOf(b)) {
			return 0
		}
	}
	switch s.at(c) {
	case water:
		return ml
	case air:
		spec, _ := s.bundle.specOf(water)
		// The writer uses whole litres. A 125 mm minimum over one
		// cell needs 32 L. A compatible neighbour can take less.
		if ml/1000*1000 >= spec.MinDepthMm*columnMLPerMM {
			return ml
		}
		for _, d := range faces {
			n := Cell{c.X + d.X, c.Y + d.Y, c.Z + d.Z}
			if s.liquids.index.inside(n) && s.at(n) == water {
				return ml
			}
		}
	}
	return 0
}

// Replace, never add to, an offer. During a capacity delay the film
// can still infiltrate, evaporate or escape over a saddle.
func (s *State) queuePool(bed Cell, ml int64) {
	f := s.fields
	f.poolCapped = false
	if ml != 0 {
		ml = s.poolAmount(bed, min(ml, s.filmML(bed)))
	}
	i, ok := slices.BinarySearchFunc(f.Pools, bed, compareOffer)
	if ok {
		f.detach()
		if ml == 0 {
			f.Pools = slices.Delete(f.Pools, i, i+1)
		} else {
			f.Pools[i].ML = ml
		}
	} else if ml > 0 {
		f.detach()
		f.Pools = slices.Insert(f.Pools, i, poolOffer{bed, ml, s.Tick})
	}
}

// The liquid writer calls this immediately before acceptance. Until a
// walk has resolved, the same water could still have a lower outlet.
func (s *State) readyPool(o poolOffer) int64 {
	f := s.fields
	i, ok := slices.BinarySearchFunc(f.Pools, o.Bed, compareOffer)
	if !ok || f.Pools[i] != o {
		return 0
	}
	// A walk never borrows film from its outlet. When that outlet is
	// already liquid the funded offer has a real receiver, independent of
	// the remaining upstream traversal.
	direct := s.at(Cell{o.Bed.X, o.Bed.Y + 1, o.Bed.Z}) == s.bundle.fields.water
	if w := f.Surface.Walk; w != nil && (w.contains(o.Bed) || !direct && w.Outlet != nil && *w.Outlet == o.Bed) {
		return 0
	}
	p := s.fieldPatchAt(o.Bed.X, o.Bed.Z)
	if p == nil {
		return 0
	}
	j, ok := slices.BinarySearchFunc(p.Beds, o.Bed, compareBalance)
	if !ok || !direct && p.Beds[j].Routing {
		return 0
	}
	return s.poolAmount(o.Bed, min(o.ML, p.Beds[j].FilmML))
}

type surfaceQueue struct {
	Seeds  []Cell       `json:"seeds"`
	Cursor int          `json:"cursor"`
	Walk   *surfaceWalk `json:"walk"`
}

// Rotate a disrupted walk behind the other seeds. A busy construction
// site must not repeatedly consume an independent catchment's next turn.
func (q *surfaceQueue) retry() {
	q.Seeds = append(q.Seeds, q.Seeds[q.Cursor])
	q.Cursor++
	q.Walk = nil
}

// A walk opens one 500 mm contour at a time. On that contour its heap
// orders positions by (z,x,y). Only when all lower storage is full can
// any work at the next elevation begin. Cells below a bridge are separate
// from the deck. Keep the actual support at every height.
type surfaceWalk struct {
	Level    int             `json:"level"`
	Frontier surfaceFrontier `json:"frontier"`
	Beds     []Cell          `json:"beds"`
	Outlet   *Cell           `json:"outlet,omitzero"`
	Open     *Cell           `json:"open,omitzero"`
	ML       int64           `json:"ml"`
	Donor    int             `json:"donor"`
	Receiver int             `json:"receiver"`

	// Derived from Beds and Frontier, never saved.
	seen map[uint32]uint64
	// Built one donor visit at a time, only on overflow. Restoring
	// replays the prefix Beds[:Donor] to reconstruct this heap.
	above *surfaceWalk
}

type surfaceFrontier []Cell

// The heap array itself is checkpointed. Keep container/heap's ordering
// (including left child on ties) without boxing each Cell on push and pop.
func (q *surfaceFrontier) push(c Cell) {
	h := append(*q, c)
	i := len(h) - 1
	for i > 0 {
		parent := (i - 1) / 2
		if !bedLess(c, h[parent]) {
			break
		}
		h[i] = h[parent]
		i = parent
	}
	h[i] = c
	*q = h
}

func (q *surfaceFrontier) pop() Cell {
	h := *q
	first, last := h[0], h[len(h)-1]
	h = h[:len(h)-1]
	if len(h) > 0 {
		i := 0
		for i < len(h)/2 {
			child := 2*i + 1
			if right := child + 1; right < len(h) && bedLess(h[right], h[child]) {
				child = right
			}
			if !bedLess(h[child], last) {
				break
			}
			h[i] = h[child]
			i = child
		}
		h[i] = last
	}
	*q = h
	return first
}

func (q *surfaceQueue) detach() {
	// The prefix is immutable. Sorting and appending new seeds always
	// starts at its end, so a capacity fence preserves both branches.
	q.Seeds = slices.Clip(q.Seeds)
	if q.Walk != nil {
		w := *q.Walk
		w.Frontier = slices.Clone(w.Frontier)
		// Explored beds are append-only. A capacity fence lets balancing
		// read the prefix without copying it on every staged tick.
		w.Beds = slices.Clip(w.Beds)
		w.seen = maps.Clone(w.seen)
		if w.above != nil {
			up := *w.above
			up.Frontier = slices.Clone(up.Frontier)
			up.seen = maps.Clone(up.seen)
			w.above = &up
		}
		q.Walk = &w
	}
}

func surfaceColumn(b Cell) Cell { return Cell{X: b.X, Z: b.Z} }

// Store 32 adjacent columns per word. The low half records discovery
// (including the frontier), the high half records whose film was counted.
// Only visited rows occupy space. Local axes are limited to 4096 cells,
// leaving the one-cell fringe distinct even at -1.
func surfaceBit(c Cell) (uint32, uint64) {
	key := uint32(uint16(c.Z))<<16 | uint32(uint16(c.X))>>5
	return key, uint64(1) << (c.X & 31)
}

func (w *surfaceWalk) contains(c Cell) bool {
	key, bit := surfaceBit(c)
	return w.seen[key]&bit != 0
}

func (w *surfaceWalk) counted(c Cell) bool {
	key, bit := surfaceBit(c)
	return w.seen[key]&(bit<<32) != 0
}

func (w *surfaceWalk) mark(c Cell, counted bool) {
	key, bit := surfaceBit(c)
	if counted {
		bit |= bit << 32
	}
	w.seen[key] |= bit
}

// The caller has already checked that the column is new.
func (w *surfaceWalk) enqueue(bed Cell) {
	w.mark(bed, false)
	w.Frontier.push(bed)
}

// Seed the residual films once, after absorption, evaporation and
// groundwater release. Old work has precedence over the new storm.
func (s *State) seedSurface() {
	f := s.fields
	q := &f.Surface
	s.reconcileSurface()
	q.Seeds = q.Seeds[q.Cursor:]
	q.Cursor = 0
	start := len(q.Seeds)
	for _, k := range f.Active {
		i, _ := f.patchIndex(k)
		p := f.Patches[i]
		if len(p.Beds) == 0 {
			continue
		}
		for j := range f.editPatch(i).Beds {
			b := &f.Patches[i].Beds[j]
			if b.FilmML > 0 && !b.Routing {
				b.Routing = true
				q.Seeds = append(q.Seeds, b.Bed)
			}
		}
	}
	// High sources precede their landings, independent of patch and
	// chunk order. A flat is serviced once for all its wet seeds.
	slices.SortFunc(q.Seeds[start:], func(a, b Cell) int {
		if a.Y != b.Y {
			return b.Y - a.Y
		}
		return compareBed(a, b)
	})
	s.recheckPools()
}

func (s *State) recheckPools() {
	f := s.fields
	kept := f.Pools[:0]
	for _, o := range f.Pools {
		if o.ML = s.poolAmount(o.Bed, min(o.ML, s.filmML(o.Bed))); o.ML > 0 {
			kept = append(kept, o)
		}
	}
	f.Pools = kept
}

// Soil can consume water before a walk finishes. Keep the spatial
// search if its support still holds, even across many soil steps. If a
// lower layer has fallen below the current contour it is a drain again.
func (s *State) reconcileSurface() {
	q := &s.fields.Surface
	w := q.Walk
	if w == nil {
		return
	}
	var ml int64
	for _, bed := range w.Frontier {
		if s.surfaceSink(w, bed) {
			q.retry()
			return
		}
	}
	for i, bed := range w.Beds {
		amount := s.filmML(bed)
		if amount < w.base(bed) {
			q.retry()
			return
		}
		ml += amount - w.base(bed)
		if !s.localFilm(w) && (i < w.Donor && amount > w.target(i) || i < w.Receiver && amount < w.target(i)) {
			w.Donor, w.Receiver, w.above = 0, 0, nil
		}
	}
	if ml != w.ML {
		w.ML, w.Donor, w.Receiver, w.above = ml, 0, 0, nil
	}
}

// Only move whole mL. Leave any credited µL on the original support.
// The source and the receiver are updated in the same visit.
func (s *State) moveFilm(from, to Cell, ml int64, onward bool) {
	f := s.fields
	i, _ := f.patchIndex(s.bundle.fields.patchKey(from.X, from.Z))
	p := f.editPatch(i)
	j, ok := slices.BinarySearchFunc(p.Beds, from, compareBalance)
	if !ok || ml <= 0 || p.Beds[j].FilmML < ml || f.RunoffML > fieldLimit-ml {
		panic("world: invalid runoff transfer")
	}
	p.Beds[j].FilmML -= ml
	if i, ok := slices.BinarySearchFunc(f.Pools, from, compareOffer); ok {
		s.queuePool(from, min(f.Pools[i].ML, p.Beds[j].FilmML))
	}
	if p.Beds[j].FilmML == 0 && p.Beds[j].FilmRemainderUL == 0 {
		p.Beds = slices.Delete(p.Beds, j, j+1)
	}
	f.RunoffML += ml
	if s.at(to) == s.bundle.fields.water {
		s.receiveUnsupportedRunoff(to, ml)
		return
	}
	i, _ = f.patchIndex(s.bundle.fields.patchKey(to.X, to.Z))
	p = f.editPatch(i)
	p.Beds = creditFilm(p.Beds, bedBalance{Bed: to, FilmML: ml})
	f.setActive(p.Key, true)
	if onward {
		if s.at(Cell{to.X, to.Y + 1, to.Z}) == s.bundle.fields.water {
			s.queuePool(to, s.filmML(to))
			return
		}
		j, _ = slices.BinarySearchFunc(p.Beds, to, compareBalance)
		if !p.Beds[j].Routing {
			p.Beds[j].Routing = true
			f.Surface.Seeds = append(f.Surface.Seeds, to)
		}
	}
}

func (s *State) finishFilm(bed Cell, w *surfaceWalk) {
	f := s.fields
	i, _ := f.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
	var ml int64
	if j, ok := slices.BinarySearchFunc(f.Patches[i].Beds, bed, compareBalance); ok {
		b := &f.editPatch(i).Beds[j]
		b.Routing = false
		ml = b.FilmML
	}
	retained := ml == 0 && w != nil && w.Outlet == nil && w.ML > 0
	if len(f.Patches[i].DryFlats) > 0 || retained {
		p := f.editPatch(i)
		j, _ := slices.BinarySearchFunc(p.terrain, bed, compareSurface)
		if len(p.DryFlats) == 0 {
			p.DryFlats = make([]dryFlat, len(p.terrain))
		}
		p.DryFlats[j] = flatNone
		if retained {
			p.DryFlats[j] = flatRetained
		}
	}
	if ml > 0 && w != nil && w.rises() && s.openAbove(w, bed) {
		// An existing hold stays funded while rising to the next
		// contour. readyPool delays it without resetting its age.
		return
	}
	if ml > 0 && w != nil && w.Outlet != nil && bed.Y < w.Level {
		// A lower column that was full when this walk took it in, such
		// as the foot of a riser, keeps its layer as film, not a pool.
		// Its own walk decides from its own contour: it drains to its
		// own outlet, or offers the pool if it is a real hollow. An
		// offer it already holds keeps its amount and age.
		j, _ := slices.BinarySearchFunc(f.Patches[i].Beds, bed, compareBalance)
		f.editPatch(i).Beds[j].Routing = true
		f.Surface.Seeds = append(f.Surface.Seeds, bed)
		return
	}
	if ml > 0 || len(f.Pools) > 0 {
		s.queuePool(bed, ml)
	}
}

// Water at the current spill height crosses an open horizontal face,
// then falls to the first support. In particular it cannot climb onto
// a roof, cross a different liquid or drain through the volume edge.
func (s *State) surfaceLanding(x, level, z int) (Cell, bool) {
	s.tickFieldWork().ColumnInspections++
	if !s.volume.Inside(x, level+1, z) {
		return Cell{}, false
	}
	for y := level + 1; y >= 0; y-- {
		m := s.volume.At(x, y, z)
		if m == air {
			continue
		}
		if m == s.bundle.fields.water {
			// The receiving body can reach the floor or hang above another
			// surface. Only use a bed directly supporting this same run.
			contact := Cell{x, y, z}
			owner := s.liquids.index.slotAt(contact)
			for y > 0 {
				below := Cell{x, y - 1, z}
				if s.solid(s.at(below)) {
					return below, true
				}
				if s.liquids.index.slotAt(below) != owner {
					break
				}
				y--
			}
			return contact, true
		}
		return Cell{x, y, z}, y <= level && s.solid(m)
	}
	return Cell{}, false
}

func (w *surfaceWalk) base(b Cell) int64 { return int64(w.Level-b.Y) * surfaceLayerML }

func (s *State) surfaceSink(w *surfaceWalk, b Cell) bool {
	return s.at(b) == s.bundle.fields.water || s.at(Cell{b.X, b.Y + 1, b.Z}) == s.bundle.fields.water || b.Y < w.Level && s.filmML(b) < w.base(b)
}

// surfaceLanding returns the bed beneath supported water, or the water
// cell itself for an unsupported run. Compare the receiving surfaces in
// world millimetres so a deep pool cannot hide a lower escape route.
func (s *State) outletLevel(b Cell) int64 {
	x := s.liquids.index
	if slot := x.slotAt(b); slot != 0 {
		return x.levelOf(slot)
	}
	if slot := x.slotAt(Cell{b.X, b.Y + 1, b.Z}); slot != 0 {
		return x.levelOf(slot)
	}
	return x.bottom(b.Y+1) + s.filmML(b)/columnMLPerMM
}

func (s *State) considerOutlet(w *surfaceWalk, b Cell) {
	if w.Outlet != nil {
		candidate, current := s.outletLevel(b), s.outletLevel(*w.Outlet)
		if candidate > current || candidate == current && compareBed(b, *w.Outlet) >= 0 {
			return
		}
	}
	w.Outlet = new(b)
}

func (s *State) exploreSurface(w *surfaceWalk) {
	bed := w.Frontier.pop()
	w.Beds = append(w.Beds, bed)
	w.mark(bed, true)
	w.ML += s.filmML(bed) - w.base(bed)
	if w.Open == nil && s.openAbove(w, bed) {
		w.Open = new(bed)
	}
	for _, d := range cardinal {
		x, z := bed.X+d.X, bed.Z+d.Z
		if w.contains(Cell{X: x, Z: z}) {
			continue
		}
		n, ok := s.surfaceLanding(x, w.Level, z)
		if !ok {
			continue
		}
		if s.surfaceSink(w, n) {
			s.considerOutlet(w, n)
		} else {
			w.enqueue(n)
		}
	}
}

func (w *surfaceWalk) rises() bool {
	return w.Outlet == nil && w.Open != nil && w.ML > int64(len(w.Beds))*surfaceLayerML
}

func (s *State) openAbove(w *surfaceWalk, bed Cell) bool {
	return s.volume.Inside(bed.X, w.Level+2, bed.Z) && s.volume.At(bed.X, w.Level+2, bed.Z) == air
}

func (s *State) liftSurface(w *surfaceWalk, bed Cell) {
	if !w.rises() || !s.openAbove(w, bed) {
		return
	}
	if w.above == nil {
		w.above = &surfaceWalk{Level: w.Level + 1, seen: make(map[uint32]uint64)}
	}
	if !w.above.contains(bed) {
		w.above.enqueue(bed)
	}
}

func (w *surfaceWalk) target(i int) int64 {
	bed := w.Beds[i]
	base := w.base(bed)
	if w.Outlet != nil {
		return base
	}
	if w.rises() {
		// Hold the surplus once for the next contour. None of it can
		// be offered to the writer while this basin is overtopping.
		if bed == *w.Open {
			base += w.ML - int64(len(w.Beds))*surfaceLayerML
		}
		return base + surfaceLayerML
	}
	return base + bedShare(w.ML, i, len(w.Beds))
}

func (s *State) localFilm(w *surfaceWalk) bool {
	spec, _ := s.bundle.specOf(s.bundle.fields.water)
	return w.Outlet == nil && w.ML/1000*1000 < spec.MinDepthMm*columnMLPerMM
}

// Each visit either finalizes one bed or pairs one donor with one
// receiver. There is no unbudgeted second pass over a wide flood.
func (s *State) balanceSurface(w *surfaceWalk) bool {
	n := len(w.Beds)
	if w.Donor == n && w.Receiver == n {
		return true
	}
	if w.Donor < n {
		c := w.Beds[w.Donor]
		// Without a drop or enough water for one new cell, there
		// is no reason to spread a thin film onto adjacent dry land.
		if s.localFilm(w) {
			s.finishFilm(c, w)
			w.Donor++
			w.Receiver++
			return false
		}
		delta := s.filmML(c) - w.target(w.Donor)
		if delta <= 0 || w.Outlet != nil {
			if delta > 0 {
				s.moveFilm(c, *w.Outlet, delta, true)
				w.ML -= delta
			}
			s.liftSurface(w, c)
			if delta >= 0 {
				s.finishFilm(c, w)
			}
			w.Donor++
			if w.Outlet != nil {
				w.Receiver++
			}
			return false
		}
	}
	if w.Receiver < n {
		c := w.Beds[w.Receiver]
		need := w.target(w.Receiver) - s.filmML(c)
		if need > 0 {
			from := w.Beds[w.Donor]
			s.moveFilm(from, c, min(need, s.filmML(from)-w.target(w.Donor)), false)
			if s.filmML(c) == w.target(w.Receiver) {
				s.finishFilm(c, w)
				w.Receiver++
			}
		} else {
			w.Receiver++
		}
	}
	return false
}

func (s *State) startSurface(bed Cell) *surfaceWalk {
	p := s.fieldPatchAt(bed.X, bed.Z)
	if p == nil {
		return nil
	}
	i, ok := slices.BinarySearchFunc(p.Beds, bed, compareBalance)
	probe := false
	if len(p.DryFlats) > 0 {
		j, found := slices.BinarySearchFunc(p.terrain, bed, compareSurface)
		probe = found && p.DryFlats[j] == flatQueued
	}
	if !probe && (!ok || !p.Beds[i].Routing) {
		return nil
	}
	if (!probe && p.Beds[i].FilmML == 0) || !s.volume.Inside(bed.X, bed.Y+1, bed.Z) || s.volume.At(bed.X, bed.Y+1, bed.Z) != air {
		s.finishFilm(bed, nil)
		return nil
	}
	// A real drop beside the seed can be used immediately. An
	// already-filled lower column instead participates in the flat.
	// A dry probe must first find the other beds holding the water.
	w := &surfaceWalk{Level: bed.Y}
	for _, n := range s.downhill(bed) {
		if c, ok := s.surfaceLanding(n.X, bed.Y, n.Z); ok && s.surfaceSink(w, c) {
			s.considerOutlet(w, c)
		}
	}
	// A submerged drop may already be full. Search the rest of the
	// contour before committing runoff to a receiver at or above it.
	if w.Outlet != nil && !probe && s.outletLevel(*w.Outlet) < s.liquids.index.bottom(bed.Y+1) {
		s.moveFilm(bed, *w.Outlet, p.Beds[i].FilmML, true)
		s.finishFilm(bed, nil)
		return nil
	}
	w.seen = make(map[uint32]uint64)
	w.enqueue(bed)
	s.exploreSurface(w)
	return w
}

func (s *State) routeSurface(limit int) int {
	f := s.fields
	if limit <= 0 || f.Surface.Cursor == len(f.Surface.Seeds) {
		return 0
	}
	f.detach()
	q := &f.Surface
	visits := 0
	for visits < min(limit, surfaceVisitLimit) && q.Cursor < len(q.Seeds) {
		visits++
		w := q.Walk
		switch {
		case w == nil:
			q.Walk = s.startSurface(q.Seeds[q.Cursor])
			if q.Walk == nil {
				q.Cursor++
			}
		case len(w.Frontier) > 0:
			s.exploreSurface(w)
		case s.balanceSurface(w):
			if w.above != nil {
				q.Walk = w.above
			} else {
				q.Walk = nil
				q.Cursor++
			}
		}
	}
	if q.Cursor == len(q.Seeds) {
		f.Surface = surfaceQueue{}
	}
	s.tickFieldWork().RouteVisits += visits
	return visits
}

// Carried water already belongs to the combined stock. Admit whole
// millilitres to soil first. Any surplus lands on this exact bed and
// wakes routing, including a search already crossing its column. Frozen
// ground takes in none of it.
func (s *State) irrigate(bed Cell, ml int64) error {
	i, room := s.irrigationRoom(bed)
	if ml != 1000 || room <= 0 {
		return fmt.Errorf("world: irrigation unavailable")
	}
	f := s.fields
	p := f.editPatch(i.patch)
	absorbed := min(ml, room)
	if s.zoneFrozen(&p.Zones[i.zone]) {
		absorbed = 0
	}
	runoff := ml - absorbed
	p.Zones[i.zone].WaterML += absorbed
	f.IrrigatedML += ml
	s.wakeFieldNeighbours(bed)
	if runoff > 0 {
		p.Beds = creditFilm(p.Beds, bedBalance{Bed: bed, FilmML: runoff})
		s.refreshSurface(surfaceColumn(bed))
	}
	return nil
}
