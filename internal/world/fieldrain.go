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
		if ml := s.patchSnow(p, false); ml > 0 {
			s.fields.unflushedSnowML += ml
			for r, applied := range p.AppliedSnowMM {
				if applied != s.fields.SnowMM[r] {
					s.fields.pendingSnowRegions |= 1 << r
				}
			}
		}
	}
	s.fields.work = FieldWork{} // startup and restore rebuilds are outside the tick budget
}

func (s *State) admitRain(region contracts.WeatherRegion, mm int64) {
	f := s.fields
	s.admitPrecipitation(region, mm, &f.RainMM, &f.AdmittedRainML, &f.ExcludedRainML, &f.unflushedML, &f.pendingRegions)
}

// admitPrecipitation adds mm to a region's cumulative depth and admits it
// once: a transit credit on each finite pool, an exclusion on each fixed
// boundary and a lazy catch on land. Rain and snow keep separate totals.
func (s *State) admitPrecipitation(region contracts.WeatherRegion, mm int64, depth *[4]int64, admitted, excluded, unflushed *int64, pending *uint8) {
	i := slices.Index(weatherRegions[:], region)
	f := s.fields
	if i < 0 || mm <= 0 {
		return
	}
	// The regional depth includes dry air columns with no receiver.
	// They contribute neither admitted water nor boundary rain.
	if mm > fieldLimit/columnMLPerMM-depth[i] {
		panic("world: regional precipitation depth overflow")
	}
	depth[i] += mm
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
			addRain(excluded, columns, perColumn)
			continue
		}
		ml := addRain(admitted, columns, perColumn)
		if !cloned {
			f.PoolRain = slices.Clone(f.PoolRain)
			cloned = true
		}
		f.creditPool(e.id, ml)
	}
	if *unflushed == 0 {
		*pending = 0
	}
	if f.landColumns[i] > 0 {
		*pending |= 1 << i
		*unflushed += addRain(admitted, f.landColumns[i], perColumn)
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

// deliverableRain reports whether a pool credit can be delivered now: a
// frozen pool holds its own until it thaws (liquids law 9).
func (s *State) deliverableRain() bool {
	return slices.ContainsFunc(s.fields.PoolRain, func(c poolCredit) bool { return !s.bodyFrozen(c.Body) })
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
			if w := f.Surface.Walk; w != nil && c.Y <= w.Level && w.counted(c) {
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

// flushPatchRain applies a patch's rain and snow before an edit changes
// any of its columns.
func (s *State) flushPatchRain(i int) {
	f := s.fields
	if p := f.Patches[i]; p.AppliedMM == f.RainMM && p.AppliedSnowMM == f.SnowMM {
		return
	}
	p := f.editPatch(i)
	s.tickFieldWork().ColumnInspections += len(p.terrain)
	rain, snow := s.patchRain(p, true), s.patchSnow(p, true)
	f.unflushedML -= rain
	f.unflushedSnowML -= snow
	if rain > 0 || snow > 0 {
		f.setActive(p.Key, true)
	}
}

// Soil calls this once before selecting active patches. Skip quiet
// intervals and wake sleeping owners only if their exposure caught rain
// or snow.
func (s *State) flushRain() {
	f := s.fields
	if f.unflushedML == 0 && f.unflushedSnowML == 0 {
		return
	}
	// Merge once in patch order. A broad storm can otherwise insert
	// thousands of keys into the middle of the active slice.
	var woke []patchKey
	pending := f.pendingRegions | f.pendingSnowRegions
	for regions, keys := range f.catchments {
		if uint8(regions)&pending == 0 {
			continue
		}
		for _, key := range keys {
			i, _ := f.patchIndex(key)
			p := f.Patches[i]
			if p.AppliedMM == f.RainMM && p.AppliedSnowMM == f.SnowMM {
				continue
			}
			s.tickFieldWork().ColumnInspections += len(p.terrain)
			if s.patchRain(p, false) > 0 || s.patchSnow(p, false) > 0 {
				s.tickFieldWork().ColumnInspections += len(p.terrain)
				p = f.editPatch(i)
				f.unflushedML -= s.patchRain(p, true)
				f.unflushedSnowML -= s.patchSnow(p, true)
				woke = append(woke, p.Key)
			}
		}
	}
	f.pendingRegions, f.pendingSnowRegions = 0, 0
	slices.SortFunc(woke, comparePatch)
	f.Active = mergePatchKeys(f.Active, woke)
}
