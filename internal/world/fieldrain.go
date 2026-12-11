package world

import (
	"cmp"
	"slices"

	"symbios/generated/go/contracts"
)

// The atmosphere has already delivered this water. Only the liquid writer
// may move it from transit into a finite body's whole litres.
type poolCredit struct {
	Body contracts.WaterBodyID `json:"body"`
	ML   int64                 `json:"ml"`
}

// Count land once. The liquid index already counts top columns by body
// and chunk, including unsupported water. Keep just the exceptions to
// those counts (water under cover). Resolve their current slots at pulse
// time so a merge or split needs no new field scan.
func (s *State) countRainColumn(x, z int, delta int64) {
	c, ok := s.rainSurface(x, z)
	if !ok || !s.solid(s.volume.At(c.X, c.Y, c.Z)) {
		return
	}
	f := s.fields
	f.landColumns[slices.Index(weatherRegions[:], s.weatherRegionAt(x, z))] += delta
	if y, _ := s.liquids.index.top(x, z); y >= 0 {
		f.detach()
		top := Cell{x, y, z}
		i, _ := slices.BinarySearchFunc(f.covered, top, compareBed)
		if delta > 0 {
			f.covered = slices.Insert(f.covered, i, top)
		} else {
			f.covered = slices.Delete(f.covered, i, i+1)
		}
	}
}

// Rebuild thermal membership and exposed rain receivers together.
func (s *State) indexFields() {
	s.fields.indexPatchDirectory()
	s.indexWaterSurfaces()
	for _, p := range s.fields.Patches {
		if len(p.Zones) > 0 {
			s.fields.thermal = append(s.fields.thermal, p.Key)
		}
		for i, a := range p.terrain {
			c := a.bed
			if i == 0 || p.terrain[i-1].bed.X != c.X || p.terrain[i-1].bed.Z != c.Z {
				s.countRainColumn(c.X, c.Z, 1)
			}
		}
		if ml := s.patchRain(p, false); ml > 0 {
			s.fields.unflushedML += ml
			for r, applied := range p.AppliedMM {
				if applied != s.fields.RainMM[r] {
					s.fields.pendingRegions |= 1 << r
				}
			}
		}
	}
	s.fields.work = FieldWork{} // startup and restore rebuilds are outside the tick budget
}

func (s *State) admitRain(region contracts.WeatherRegion, mm int64) {
	i := slices.Index(weatherRegions[:], region)
	f := s.fields
	if f == nil || i < 0 || mm <= 0 {
		return
	}
	// The regional depth includes dry air columns with no receiver.
	// They contribute neither admitted water nor boundary rain.
	if mm > fieldLimit/columnMLPerMM-f.RainMM[i] {
		panic("world: regional rain depth overflow")
	}
	f.RainMM[i] += mm
	perColumn := mm * columnMLPerMM
	x := s.liquids.index
	var sheltered [maxLiquidBodies + 1]int64
	for _, c := range f.covered {
		if s.weatherRegionAt(c.X, c.Z) == region {
			sheltered[x.slotAt(c)]++
		}
	}
	area := s.weatherArea(i)
	// No patch or film copies on admission. Only this short, sorted
	// list of body credits is replaced on writes, independently of f.detach.
	cloned := f.owner != nil
	for _, e := range x.byID {
		if x.liquidOf(e.slot) != s.bundle.fields.water {
			continue
		}
		columns := x.topColumns(e.slot, area) - sheltered[e.slot]
		if columns == 0 {
			continue
		}
		if fixedLevel(x.kindOf(e.slot)) {
			addRain(&f.ExcludedRainML, columns, perColumn)
			continue
		}
		ml := addRain(&f.AdmittedRainML, columns, perColumn)
		if !cloned {
			f.PoolRain = slices.Clone(f.PoolRain)
			cloned = true
		}
		f.creditPool(e.id, ml)
	}
	if f.unflushedML == 0 {
		f.pendingRegions = 0
	}
	if f.landColumns[i] > 0 {
		f.pendingRegions |= 1 << i
		f.unflushedML += addRain(&f.AdmittedRainML, f.landColumns[i], perColumn)
	}
}

func addRain(total *int64, columns, perColumn int64) int64 {
	if columns < 0 || columns > (fieldLimit-*total)/perColumn {
		panic("world: rain volume overflow")
	}
	ml := columns * perColumn
	*total += ml
	return ml
}

func (f *fieldState) creditPool(id contracts.WaterBodyID, ml int64) {
	i, ok := slices.BinarySearchFunc(f.PoolRain, id, func(c poolCredit, id contracts.WaterBodyID) int { return cmp.Compare(c.Body, id) })
	if ok {
		f.PoolRain[i].ML += ml
	} else {
		f.PoolRain = slices.Insert(f.PoolRain, i, poolCredit{id, ml})
	}
}

// The former anchor identifies the survivor when a pool is absorbed.
// If there is no finite receiver, keep the water at the old site until
// a local surface can take it. A fixed boundary cannot mint a new pool.
func (s *State) reassignPoolRain() {
	f, x := s.fields, s.liquids.index
	if !slices.ContainsFunc(f.PoolRain, func(c poolCredit) bool { _, ok := x.slotOf(c.Body); return !ok }) {
		return
	}
	old := f.PoolRain
	f.PoolRain = nil
	before := s.volume.Water()
	for _, c := range old {
		if _, ok := x.slotOf(c.Body); ok {
			f.creditPool(c.Body, c.ML)
			continue
		}
		i, found := slices.BinarySearchFunc(before, c.Body, func(w contracts.WaterBody, id contracts.WaterBodyID) int { return cmp.Compare(w.ID, id) })
		if !found {
			panic("world: pool rain lost its owner")
		}
		a := cellOf(before[i].Anchor)
		if b := x.slotAt(a); b != 0 && x.liquidOf(b) == s.bundle.fields.water && !fixedLevel(x.kindOf(b)) {
			f.creditPool(x.idOf(b), c.ML)
			continue
		}
		f.detach()
		if bed, ok := s.surfaceAfterEdit(a); ok {
			j, _ := f.patchIndex(s.bundle.fields.patchKey(a.X, a.Z))
			p := f.editPatch(j)
			p.Beds = creditFilm(p.Beds, bedBalance{Bed: bed, FilmML: c.ML})
			f.setActive(p.Key, true)
		} else {
			f.labStocks.markSparse()
			f.Pending = creditFilm(f.Pending, bedBalance{Bed: a, FilmML: c.ML})
		}
	}
}

func (f *fieldState) rainML(p *fieldPatch, region int) int64 {
	return (f.RainMM[region] - p.AppliedMM[region]) * columnMLPerMM
}

// patchRain reads the catch awaiting its owner. When applying a catch,
// p must be detached. Inspect the highest support only, skipping flooded
// columns. A second read before another pulse sees no unapplied water.
func (s *State) patchRain(p *fieldPatch, apply bool) int64 {
	f := s.fields
	if p.AppliedMM == f.RainMM {
		return 0
	}
	var total int64
	for i, surface := range p.terrain {
		c := surface.bed
		if i+1 < len(p.terrain) && p.terrain[i+1].bed.X == c.X && p.terrain[i+1].bed.Z == c.Z {
			continue
		}
		ml := f.rainML(p, surface.region)
		if ml == 0 {
			continue
		}
		if y, _ := s.liquids.index.top(c.X, c.Z); y >= c.Y {
			continue
		}
		total += ml
		if apply {
			p.Beds = creditFilm(p.Beds, bedBalance{Bed: c, FilmML: ml})
			// An edit flushes its whole patch. A deferred walk may
			// already have counted the same bed in a different column.
			if w := f.Surface.Walk; w != nil && c.Y <= w.Level && w.seen[surfaceColumn(c)] {
				w.ML += ml
				w.Donor, w.Receiver, w.above = 0, 0, nil
			}
		}
	}
	if apply {
		p.AppliedMM = f.RainMM
	}
	return total
}

func (s *State) flushPatchRain(i int) {
	f := s.fields
	if f.Patches[i].AppliedMM == f.RainMM {
		return
	}
	p := f.editPatch(i)
	s.tickFieldWork().ColumnInspections += len(p.terrain)
	if ml := s.patchRain(p, true); ml > 0 {
		f.unflushedML -= ml
		f.setActive(p.Key, true)
	}
}

// Soil calls this once before selecting active patches. Skip quiet
// intervals and wake sleeping owners only if their exposure caught rain.
func (s *State) flushRain() {
	f := s.fields
	if f == nil || f.unflushedML == 0 {
		return
	}
	// Merge once in patch order. A broad storm can otherwise insert
	// thousands of keys into the middle of the active slice.
	var woke []patchKey
	for regions, keys := range f.catchments {
		if uint8(regions)&f.pendingRegions == 0 {
			continue
		}
		for _, key := range keys {
			i, _ := f.patchIndex(key)
			p := f.Patches[i]
			if p.AppliedMM == f.RainMM {
				continue
			}
			s.tickFieldWork().ColumnInspections += len(p.terrain)
			if s.patchRain(p, false) > 0 {
				s.tickFieldWork().ColumnInspections += len(p.terrain)
				f.unflushedML -= s.patchRain(f.editPatch(i), true)
				woke = append(woke, p.Key)
			}
		}
	}
	f.pendingRegions = 0
	slices.SortFunc(woke, comparePatch)
	f.Active = mergePatchKeys(f.Active, woke)
}
