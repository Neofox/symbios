package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

func (s *State) sampleSeedBeds() {
	if len(s.plants.Lots) == 0 {
		return
	}
	s.plants.detach()
	for i := range s.plants.Lots {
		l := &s.plants.Lots[i]
		if i > 0 && l.Support == s.plants.Lots[i-1].Support {
			// The opening sample depends only on this bed, even across species.
			l.opening = s.plants.Lots[i-1].opening
			continue
		}
		bed := cellOf(l.Support)
		l.opening, _ = s.FieldAt(bed)
		l.opening.LightPermille = s.shadedLight(bed, 0, "", l.opening.LightPermille)
	}
}

func (l seedCohort) selection() c.LabTraceSelection {
	return c.LabTraceSelection{Support: l.Support, Species: l.Species, CohortTick: l.Released, Ordinal: l.FirstOrdinal}
}

type seedOffset struct{ x, z int }

func (o seedOffset) squared() int { return o.x*o.x + o.z*o.z }

// The contract bounds radius to sixteen. Sample the integer disk directly
// so neither zero offsets nor repeated rejections can cost extra draws.
var seedDisks = func() [17][]seedOffset {
	var disks [17][]seedOffset
	for r := 1; r < len(disks); r++ {
		for z := -r; z <= r; z++ {
			for x := -r; x <= r; x++ {
				o := seedOffset{x, z}
				if d := o.squared(); d > 0 && d <= r*r {
					disks[r] = append(disks[r], o)
				}
			}
		}
	}
	return disks
}()

func seedFlight(rng *Rand, radius, bias int) seedOffset {
	disk := seedDisks[radius]
	if len(disk) == 0 {
		return seedOffset{}
	}
	// With probability bias/1000 choose the farther of two symmetric draws.
	draw := func() seedOffset { return disk[rng.Uint64()%uint64(len(disk))] }
	a := draw()
	if bias > 0 && int(rng.Uint64()%1000) < bias {
		if b := draw(); b.squared() > a.squared() {
			return b
		}
	}
	return a
}

// Fly horizontally from the fruit, then drop to the first solid face.
// Compare crossing times as fractions of a cell. At a corner both incident
// faces must be clear. A wall clips the flight on its incoming side.
func (s *State) seedLanding(start Cell, dx, dz int) (c.BlockPos, bool) {
	x, y, z := start.X, start.Y, start.Z
	solid := func(x, z int) bool { return s.volume.Inside(x, y, z) && s.solid(s.volume.At(x, y, z)) }
	sx, sz := 1, 1
	if dx < 0 {
		sx = -1
	}
	if dz < 0 {
		sz = -1
	}
	nx, nz := abs(dx), abs(dz)
	for i, j := 0, 0; i < nx || j < nz; {
		tx, tz := (2*i+1)*nz, (2*j+1)*nx
		if tx <= tz && solid(x+sx, z) || tz <= tx && solid(x, z+sz) {
			break
		}
		if tx == tz && solid(x+sx, z+sz) {
			break
		}
		if tx <= tz {
			x += sx
			i++
		}
		if tz <= tx {
			z += sz
			j++
		}
		if !s.volume.Inside(x, y, z) {
			return c.BlockPos{}, true
		}
	}
	for y >= 0 && !solid(x, z) {
		y--
	}
	return c.BlockPos{X: int64(x), Y: int64(y), Z: int64(z)}, false
}

// Reserve one bounded batch against this individual's unharvested stock.
// Arrivals are settled after opening competitors have aged and vacated slots.
func (s *State) disperse(p *plantRecord, n int) error {
	sp := s.bundle.species[p.Species]
	i := slices.IndexFunc(p.Products, func(v c.ItemStack) bool { return sp.yields[v.ItemType].Seed })
	if p.Stage != "fruiting" || n < 1 || int64(n) > sp.SeedsPerRelease || i < 0 || int64(n) > p.Products[i].Quantity {
		return fmt.Errorf("world: invalid seed release for %s", p.ID)
	}
	if err := s.transferPlant(cropPool, seedPool, plantStock{int64(n) * sp.SeedMass, int64(n) * sp.SeedNutrients}); err != nil {
		return err
	}
	p.Products[i].Quantity -= int64(n)
	if p.Products[i].Quantity == 0 {
		p.Products = slices.Delete(p.Products, i, i+1)
	}
	start := cellOf(p.Support)
	region := slices.Index(weatherRegions[:], s.weatherRegionAt(start.X, start.Z))
	bias := int(sp.WindBiasPermille) * s.weather.Regions[region].WindDeciMPS / 250
	// Never launch through a ceiling above the stem.
	for h := int64(0); h < sp.stages[p.Stage].Height; h++ {
		if !s.volume.Inside(start.X, start.Y+1, start.Z) || s.solid(s.volume.At(start.X, start.Y+1, start.Z)) {
			break
		}
		start.Y++
	}
	var first int64
	if m := len(s.plants.arrivals); m > 0 && s.plants.arrivals[m-1].parent == p.ID {
		first = s.plants.arrivals[m-1].source.Ordinal + 1
	}
	for j := range n {
		tr := seedTransition{source: c.LabTraceSelection{Support: p.Support, Species: p.Species, CohortTick: s.Tick, Ordinal: first + int64(j)}, parent: p.ID, count: 1}
		o := seedFlight(s.plants.RNG, int(sp.DispersalRadius), bias)
		pos, off := s.seedLanding(start, o.x, o.z)
		switch {
		case start.Y == int(p.Support.Y) || o.squared() == 0:
			tr.cause = "placement"
		case off:
			tr.cause = "off_map"
		case !s.plantSoil(sp, pos):
			tr.cause = "placement"
		default:
			tr.target = c.LabTraceSelection{Support: pos, Species: p.Species, CohortTick: s.Tick}
		}
		s.plants.arrivals = append(s.plants.arrivals, tr)
	}
	return nil
}

func (s *State) compareSeeds(a, b seedCohort) int {
	return s.compareCohorts(a.Support, b.Support, a.Species, b.Species, a.AgeMs, b.AgeMs)
}

func (s *State) bankArrivals() error {
	pop := s.plants
	if len(pop.arrivals) == 0 {
		return nil
	}
	first := len(pop.Lots)
	type occupancy struct{ seeds, cohorts int64 }
	faces := make(map[c.BlockPos]occupancy)
	patches := make(map[patchKey]int64)
	merged := make(map[c.LabTraceSelection]int)
	patch := func(pos c.BlockPos) patchKey { return s.bundle.fields.patchKey(int(pos.X), int(pos.Z)) }
	for _, l := range pop.Lots {
		f := faces[l.Support]
		f.seeds += l.Count
		f.cohorts++
		faces[l.Support] = f
		patches[patch(l.Support)] += l.Count
	}
	for j, tr := range pop.arrivals {
		sp := s.bundle.species[tr.source.Species]
		stock := plantStock{sp.SeedMass, sp.SeedNutrients}
		pos := tr.target.Support
		switch tr.cause {
		case "off_map":
			if err := s.transferPlant(seedPool, offMapSeed, stock); err != nil {
				return err
			}
		case "placement":
			// No usable receiving surface. Failed placement leaves the cost at source.
			if err := s.depositLitter(seedPool, tr.source.Support, tr.source.Species, stock); err != nil {
				return err
			}
		default:
			f, k := faces[pos], patch(pos)
			i, ok := merged[tr.target]
			if f.seeds >= 64 || patches[k] >= 1024 || !ok && f.cohorts >= 16 {
				tr.cause = "capacity"
				if err := s.depositLitter(seedPool, pos, tr.source.Species, stock); err != nil {
					return err
				}
			} else {
				if !ok {
					i = len(pop.Lots)
					merged[tr.target] = i
					pop.Lots = append(pop.Lots, seedCohort{SeedLot: c.SeedLot{Support: pos, Species: tr.target.Species}, Released: s.Tick})
					f.cohorts++
				}
				tr.cause = "release"
				tr.target.Ordinal = pop.Lots[i].Count
				pop.Lots[i].Count++
				f.seeds++
				faces[pos] = f
				patches[k]++
			}
		}
		pop.arrivals[j] = tr
	}
	pop.recordArrivals()
	pop.arrivals = nil
	s.orderArrivals(pop.Lots, first)
	return nil
}

// Settlement ages every survivor equally and removes expired lots in
// order. Only the newly banked, age-zero cohorts need sorting. Copy that
// suffix and merge backwards to leave unread survivors in place.
func (s *State) orderArrivals(lots []seedCohort, first int) {
	if first == len(lots) {
		return
	}
	slices.SortFunc(lots[first:], s.compareSeeds)
	if first == 0 || s.compareSeeds(lots[first-1], lots[first]) <= 0 {
		return
	}
	added := slices.Clone(lots[first:])
	for i, j := first, len(added); j > 0; {
		if i > 0 && s.compareSeeds(lots[i-1], added[j-1]) > 0 {
			i--
			lots[i+j] = lots[i]
		} else {
			j--
			lots[i+j] = added[j]
		}
	}
}

// Adjacent siblings with the same fate form a single contiguous range.
// Within one parent and destination, successful ordinals advance together.
func (pop *plantState) recordArrivals() {
	for rest := pop.arrivals; len(rest) > 0; {
		tr := rest[0]
		rest = rest[1:]
		for len(rest) > 0 && rest[0].parent == tr.parent && rest[0].cause == tr.cause && rest[0].target.Support == tr.target.Support {
			tr.count++
			rest = rest[1:]
		}
		pop.transitions = append(pop.transitions, tr)
		if tr.cause != "release" {
			continue
		}
		// The first ordinal created this lot. All subsequent ones merged.
		if tr.target.Ordinal == 0 {
			tr.count--
			tr.source.Ordinal++
			tr.target.Ordinal++
		}
		if tr.count > 0 {
			tr.cause = "merge"
			pop.transitions = append(pop.transitions, tr)
		}
	}
}

// Only opening lots enter the draw. Candidate indices are in canonical
// cohort order, then sorted by support independently of the patch layout.
func (s *State) settleGrowth(dtMS int64, intents []growthIntent) error {
	pop := s.plants
	slices.SortFunc(pop.Lots, s.compareSeeds)
	occupied := make(map[c.BlockPos]bool)
	if len(pop.Lots) > 0 {
		for i := range pop.Records {
			occupied[pop.Records[i].Support] = true
		}
	}
	for i := range pop.Lots {
		pop.visits++
		l := &pop.Lots[i]
		sp := s.bundle.species[l.Species]
		st := sp.stages["seed"]
		// A natural lot is banked after this loop, so it has always waited
		// a whole interval. A sown seed is credited only from its release.
		elapsed := min(dtMS, int64(s.Tick-l.Released)*s.StepMillis)
		remaining := sp.ViabilityMs - l.AgeMs
		l.AgeMs += elapsed
		// Vegetation law 4: a lot on frozen ground (winter enabled, zone at
		// or below 0 °C) banks no suitable time and cannot germinate, whatever
		// its seed stage's temperature band. Inert with winter disabled.
		if l.opening.Frozen || l.opening.ExposureDepthMM() >= sp.FloodDepthMm || !suitableBed(st, l.opening, l.opening.LightPermille, sp.LightIndependent) {
			continue
		}
		l.SuitableMS = min(st.DurationMs, l.SuitableMS+min(elapsed, remaining))
		if l.SuitableMS == st.DurationMs && !occupied[l.Support] && s.plantSoil(sp, l.Support) {
			stage := sp.stages["sprout"]
			p := plantRecord{Support: l.Support, AssetID: stage.Assets[0]}
			intents = append(intents, growthIntent{bed: cellOf(l.Support), index: i, stage: stage, box: s.plantBox(&p, stage)})
		}
	}
	for _, d := range s.reserveGrowth(intents) {
		if d.owner != "" {
			if !d.allowed {
				pop.Records[d.index].LimitingFactor = "blocked"
			} else if err := s.reserveStage(d.growthIntent); err != nil {
				return err
			}
			continue
		}
		l := &pop.Lots[d.index]
		if d.stalled {
			pop.transitions = append(pop.transitions, seedTransition{source: l.selection(), cause: "population_capacity", count: l.Count})
		} else if err := s.sprout(l, d.ordinal); err != nil {
			return err
		}
	}
	kept := pop.Lots[:0]
	for _, l := range pop.Lots {
		if l.Count == 0 {
			continue
		}
		sp := s.bundle.species[l.Species]
		if l.AgeMs < sp.ViabilityMs {
			kept = append(kept, l)
			continue
		}
		if err := s.depositLitter(seedPool, l.Support, l.Species, plantStock{l.Count * sp.SeedMass, l.Count * sp.SeedNutrients}); err != nil {
			return err
		}
		pop.transitions = append(pop.transitions, seedTransition{source: l.selection(), count: l.Count, cause: "expiry"})
	}
	pop.Lots = kept
	return s.bankArrivals()
}

func (s *State) sprout(l *seedCohort, offset int64) error {
	sp := s.bundle.species[l.Species]
	id, err := s.nextPlantID()
	if err != nil {
		return err
	}
	stock := plantStock{sp.SeedMass, sp.SeedNutrients}
	if err := s.transferPlant(seedPool, stemPool, stock); err != nil {
		return err
	}
	p := plantRecord{ID: c.PlantKey(id), Support: l.Support, Species: l.Species, Stage: "sprout", AssetID: sp.stages["sprout"].Assets[0], Biomass: stock.mass, NutrientReserve: stock.nutrients}
	p.ConditionPermille, p.LimitingFactor = 1000, "none"
	pop := s.plants
	pop.Records = append(pop.Records, p)
	pop.changes = append(pop.changes, plantChange{p.ID, p.Support, p.Species, "birth", stock})
	source := l.selection()
	source.Ordinal += offset
	pop.transitions = append(pop.transitions, seedTransition{source: source, cause: "germination", owner: p.ID, count: 1})
	// Move the preceding range one position right. Later ordinals stay
	// fixed, preserving survivor order without a persistent list of holes.
	first := l.selection()
	l.FirstOrdinal++
	l.Count--
	if offset > 0 {
		pop.transitions = append(pop.transitions, seedTransition{source: first, target: l.selection(), cause: "remap", count: offset})
	}
	return nil
}

// Search only this patch, including its other elevations. A natural lot
// released before actions, even on an earlier tick of this soil interval,
// still has age zero. Do not merge a bought seed into its ordinal range.
func (s *State) fitsSowing(lot *seedCohort) bool {
	patch := func(pos c.BlockPos) patchKey { return s.bundle.fields.patchKey(int(pos.X), int(pos.Z)) }
	key := patch(lot.Support)
	lots := s.plants.Lots
	i, _ := slices.BinarySearchFunc(lots, key, func(l seedCohort, k patchKey) int { return comparePatch(patch(l.Support), k) })
	var face, cohorts, total int64
	for _, l := range lots[i:] {
		if patch(l.Support) != key {
			break
		}
		total += l.Count
		if l.Support != lot.Support {
			continue
		}
		if l.Species == lot.Species {
			if l.AgeMs == 0 || l.Released >= lot.Released && lot.Released != 0 {
				return false
			}
			if lot.Released == 0 {
				lot.FirstOrdinal = l.FirstOrdinal + l.Count
			}
		}
		face += l.Count
		cohorts++
	}
	return face < 64 && cohorts < 16 && total < 1024
}
