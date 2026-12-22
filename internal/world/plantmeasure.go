package world

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// LabPlantEvidence returns the canonical private population and RNG JSON
// used for independent experiment digests, regardless of storage format.
// A dormant plant's record adds dormant, its warm run and, in a deciduous
// species, bare. An awake plant's record omits all three.
func (s *State) LabPlantEvidence() (population, rng []byte, err error) {
	population, err = json.Marshal(s.plants, json.Deterministic(true))
	if err != nil {
		return nil, nil, err
	}
	rng, err = json.Marshal(s.plants.RNG)
	return population, rng, err
}

// LabPlants visits detached private readings in owner order. Live mass
// includes the prepaid crop, even when none of it can be harvested.
func (s *State) LabPlants(visit func(c.LabPlant, int64)) {
	for _, p := range s.plants.Records {
		var total plantStock
		if err := total.addRecord(s.bundle.species[p.Species], p); err != nil {
			panic(err)
		}
		light, effective := p.LightPermille, p.EffectiveLightPermille
		if s.Tick < c.Tick((SoilSystem{}).Cadence(s)) {
			bed := cellOf(p.Support)
			light = s.LabGroundAt(bed).LightPermille
			effective = s.shadedLight(bed, int(s.bundle.species[p.Species].stages[p.Stage].Height), p.ID, light)
		}
		visit(c.LabPlant{OwnerID: p.ID, Species: p.Species, Support: p.Support, AgeMs: p.AgeMS, Stage: p.Stage,
			ConditionPermille: p.ConditionPermille, LightPermille: light, EffectiveLightPermille: effective,
			WaterRequestedMl: p.WaterRequestedML, WaterUptakeMl: p.WaterUptakeML, CompetingWaterMl: p.CompetingWaterML,
			NutrientsRequested: p.NutrientsRequested, NutrientsTaken: p.NutrientsTaken, CompetingNutrients: p.CompetingNutrients,
			LimitingFactor: p.LimitingFactor, SubmergedTicks: c.Tick(p.SubmergedMS / s.StepMillis), Biomass: total.mass}, total.nutrients)
	}
}

func (s *State) LabVegetationAt(pos c.BlockPos) c.LabVegetationProbe {
	out := c.LabVegetationProbe{Support: pos, Cohorts: []c.LabSeedCohort{}}
	for _, r := range s.plants.Records {
		if r.Support == pos {
			out.OwnerID = new(r.ID)
			break
		}
	}
	for _, lot := range s.plants.Lots {
		if lot.Support == pos {
			out.Cohorts = append(out.Cohorts, c.LabSeedCohort{Species: lot.Species, CohortTick: lot.Released, AgeMs: lot.AgeMs, Count: lot.Count})
		}
	}
	for _, l := range s.plants.Litter {
		if l.Support == pos {
			out.LitterMass += l.Mass
			out.LitterNutrients += l.Nutrients
		}
	}
	return out
}

// LabHabitat applies the real soil, headroom, obstacle and existing stem
// tests before a trial chooses a site. Climate is measured separately.
func (s *State) LabHabitat(x, z int, species c.Slug) (c.BlockPos, bool) {
	bed, ok := s.rainSurface(x, z)
	sp := s.bundle.species[species]
	if !ok || sp == nil {
		return c.BlockPos{}, false
	}
	pos := c.BlockPos{X: int64(x), Y: int64(bed.Y), Z: int64(z)}
	if !s.plantSoil(sp, pos) {
		return pos, false
	}
	st := sp.stages["sprout"]
	box := s.plantBox(&plantRecord{Support: pos, AssetID: st.Assets[0]}, st)
	for _, id := range s.order {
		e := s.entities[id]
		if e.Kind == c.EntityKindFlora || e.Kind == c.EntityKindAnimal {
			continue
		}
		if other, err := s.bundle.entityBox(*e); err == nil && box.intersects(other) {
			return pos, false
		}
	}
	return pos, s.growthClear(growthIntent{bed: bed, box: box}, nil)
}

// LabPlantLosses reports natural deaths once. Germinations are linked to
// their exact source in VisitSeedTransfers. Action losses are in the log.
func (s *State) LabPlantLosses(visit func(c.LabVegetationTransfer)) {
	if s.Tick == 0 || s.Tick%c.Tick((SoilSystem{}).Cadence(s)) != 0 {
		return
	}
	for _, v := range s.plants.changes {
		if v.cause == "birth" {
			continue
		}
		visit(c.LabVegetationTransfer{Tick: s.Tick, Support: new(v.support), OwnerID: new(v.owner), Species: new(v.species), Source: "live", Destination: "litter", Cause: v.cause, Count: 1, Mass: v.stock.mass, Nutrients: v.stock.nutrients})
	}
}

// LabBlockedExpansions visits only the owners denied room to grow, in
// owner order. Intermediate forest samples need these receipts even when
// they do not write the full daily owner and occupancy tables.
func (s *State) LabBlockedExpansions(visit func(c.LabVegetationTransfer) error) error {
	if s.Tick == 0 || s.Tick%c.Tick((SoilSystem{}).Cadence(s)) != 0 {
		return nil
	}
	for i := range s.plants.Records {
		p := &s.plants.Records[i]
		if p.LimitingFactor != "blocked" {
			continue
		}
		if err := visit(c.LabVegetationTransfer{
			Tick: s.Tick, Source: "stem", Destination: "stem", Cause: "blocked", Count: 1,
			OwnerID: new(p.ID), Support: new(p.Support), Species: new(p.Species),
		}); err != nil {
			return err
		}
	}
	return nil
}

// LabCrowns is a scratch index for one run. Only planting, clearing,
// stage and terrain changes invalidate this geometric union. Rain and
// fluctuating light cannot change the area of a crown.
type LabCrowns struct {
	eligible, covered int64
	width, depth      int
	pages             []*labCrownPage
	sets              [][]c.Slug
	counts            map[c.Slug]int64
}

// Only the highest support in a column can receive shade. Keep the height
// as well as the column so a probe under a roof never sees its crown.
type labCrownColumn struct {
	top int16  // Y+1 for exposed soil, -1 for no soil, 0 until first lookup
	set uint32 // ordered species list, zero for no shade
}
type labCrownPage [blocks.ChunkSize * blocks.ChunkSize]labCrownColumn

func (x *LabCrowns) indices(cx, cz int) (int, int) {
	const n = blocks.ChunkSize
	return cx/n + cz/n*(x.width/n), cx%n + cz%n*n
}

func (x *LabCrowns) speciesAt(pos c.BlockPos) []c.Slug {
	if pos.X < 0 || pos.X >= int64(x.width) || pos.Z < 0 || pos.Z >= int64(x.depth) {
		return nil
	}
	i, j := x.indices(int(pos.X), int(pos.Z))
	if page := x.pages[i]; page != nil && page[j].set != 0 && int64(page[j].top)-1 == pos.Y {
		return x.sets[page[j].set]
	}
	return nil
}

func (x *LabCrowns) At(pos c.BlockPos) []c.Slug { return slices.Clone(x.speciesAt(pos)) }

func (x *LabCrowns) column(s *State, cx, cz int) *labCrownColumn {
	i, j := x.indices(cx, cz)
	if x.pages[i] == nil {
		x.pages[i] = new(labCrownPage)
	}
	face := &x.pages[i][j]
	if face.top == 0 {
		_, col := s.fieldColumn(cx, cz)
		face.top = -1
		if len(col) > 0 && col[len(col)-1].zone > 0 {
			face.top = int16(col[len(col)-1].bed.Y + 1)
		}
	}
	return face
}

func (s *State) LabCrowns() *LabCrowns {
	w, _, d := s.volume.Size()
	out := &LabCrowns{
		width: w, depth: d, pages: make([]*labCrownPage, w*d/len(labCrownPage{})),
		sets: [][]c.Slug{nil}, counts: map[c.Slug]int64{},
	}
	for _, p := range s.fields.Patches {
		for _, z := range p.Zones {
			out.eligible += int64(len(z.beds))
		}
	}
	// Adjacent columns often have identical coverage. For each species
	// memoize old list ID -> new list ID, retaining first-owner order.
	// ID zero is empty, so every computed result is nonzero.
	extended := make(map[c.Slug]map[uint32]uint32)
	for i := range s.plants.Records {
		p := &s.plants.Records[i]
		st := s.bundle.species[p.Species].stages[p.Stage]
		if p.Stage == "withered" || st.ShadePermille == 0 {
			continue
		}
		b := cellOf(p.Support)
		_, col := s.fieldColumn(b.X, b.Z)
		if len(col) == 0 || col[len(col)-1].bed != b {
			continue
		}
		extend := extended[p.Species]
		if extend == nil {
			extend = make(map[uint32]uint32)
			extended[p.Species] = extend
		}
		var added int64
		r := int(st.CanopyRadius)
		for z := max(0, b.Z-r); z <= min(d-1, b.Z+r); z++ {
			for x := max(0, b.X-r); x <= min(w-1, b.X+r); x++ {
				dx, dz := x-b.X, z-b.Z
				if dx*dx+dz*dz > r*r {
					continue
				}
				face := out.column(s, x, z)
				if face.top < 0 || int(face.top) > b.Y+int(st.Height) {
					continue
				}
				next := extend[face.set]
				if next == 0 {
					prev := out.sets[face.set]
					next = face.set
					if !slices.Contains(prev, p.Species) {
						next = uint32(len(out.sets))
						out.sets = append(out.sets, append(slices.Clip(prev), p.Species))
					}
					extend[face.set] = next
				}
				if face.set != next {
					if face.set == 0 {
						out.covered++
					}
					face.set = next
					added++
				}
			}
		}
		if added > 0 {
			out.counts[p.Species] += added
		}
	}
	return out
}

// VegetationSample returns global stock and the current tick's ecological
// receipts. The recorder additionally folds in stamped action outcomes and
// accumulates transfers between samples without changing state.
func (s *State) VegetationSample() c.LabVegetationSample {
	out := s.LabPopulation(s.WaterBudget(), s.LabCrowns(), nil)
	record := func(r c.LabVegetationTransfer) {
		for i := range out.Regions[0].Species {
			sp := &out.Regions[0].Species[i]
			if sp.Species == *r.Species {
				CountLabReceipt(sp, r)
				break
			}
		}
	}
	s.LabPlantLosses(record)
	if err := s.LabSeedReceipts(&out.Budget, func(r c.LabVegetationTransfer, _ *c.LabTraceSelection) error { record(r); return nil }); err != nil {
		panic(err)
	}
	if s.Tick > 0 && s.Tick%c.Tick((SoilSystem{}).Cadence(s)) == 0 {
		for _, r := range s.plants.Records {
			if r.LimitingFactor == "blocked" {
				out.Budget.DeniedExpansions++
			}
		}
	}
	return out
}

// LabPopulation counts all stocks from records, independently of the
// cumulative ledger. The caller aggregates transient receipts between
// observations and can reuse the same coverage index for many samples.
func (s *State) LabPopulation(w WaterBudget, crowns *LabCrowns, regions []c.LabComparisonRegion) c.LabVegetationSample {
	p := s.plants
	b := c.LabVegetationBudget{AddedMass: p.AddedMass, AddedNutrients: p.AddedNutrients, OpeningMass: p.OpeningMass, OpeningLiveNutrients: p.OpeningNutrients, ReturnedNutrients: w.ReturnedNutrients,
		HarvestedNutrients: p.HarvestedNutrients, ExcavatedNutrients: p.ExcavatedNutrients, ExportedSeedNutrients: p.ExportedSeedNutrients,
		ProducedMass: p.ProducedMass, RespiredMass: p.RespiredMass, HarvestedMass: p.HarvestedMass, DecomposedMass: p.DecomposedMass,
		ExcavatedMass: p.ExcavatedMass, ExportedSeedMass: p.ExportedSeedMass, WaterResidualMl: w.ResidualML, WaterResidualUl: w.ResidualUL}
	for _, l := range s.bundle.manifest.Vegetation.SeedLots {
		b.OpeningSeedNutrients += s.bundle.species[l.Species].SeedNutrients * l.Count
	}
	b.OpeningLiveNutrients -= b.OpeningSeedNutrients
	n := c.LabNutrientBudget{Opening: w.OpeningNutrients, Available: w.AvailableNutrients, Compost: w.CompostNutrients, Uptake: w.UptakeNutrients, Returned: w.ReturnedNutrients, ExcavationLoss: w.ExcavatedNutrients, Residual: w.NutrientResidual}
	out := c.LabVegetationSample{Tick: s.Tick, Nutrients: n, Regions: make([]c.LabRegionPopulation, len(regions)+1)}
	index := make(map[c.Slug]int)
	members := make(map[c.BlockPos][]int)
	for i := range out.Regions {
		region := &out.Regions[i]
		region.Region = "global"
		region.EligibleFaces = crowns.eligible
		region.CanopyFaces = crowns.covered
		region.Species = []c.LabSpeciesPopulation{}
		for _, sp := range s.bundle.manifest.Vegetation.Species {
			a := c.LabSpeciesPopulation{Species: sp.Slug, Losses: []c.LabPlantLoss{}, Harvest: []c.LabHarvest{}}
			if i == 0 {
				a.CanopyFaces = crowns.counts[sp.Slug]
			}
			for _, st := range c.GrowthStageValues {
				a.Stages = append(a.Stages, c.LabStagePopulation{Stage: st})
			}
			region.Species = append(region.Species, a)
		}
		slices.SortFunc(region.Species, func(a, b c.LabSpeciesPopulation) int { return cmp.Compare(a.Species, b.Species) })
		if i == 0 {
			for j, sp := range region.Species {
				index[sp.Species] = j
			}
			continue
		}
		r := regions[i-1]
		region.Region = r.Region
		region.EligibleFaces = int64(len(r.Supports))
		region.CanopyFaces = 0
		for _, pos := range r.Supports {
			members[pos] = append(members[pos], i)
			species := crowns.speciesAt(pos)
			if len(species) > 0 {
				region.CanopyFaces++
			}
			for _, sp := range species {
				region.Species[index[sp]].CanopyFaces++
			}
		}
	}
	add := func(pos c.BlockPos, slug c.Slug, stage c.GrowthStage, count, mass int64) {
		j, k := index[slug], slices.Index(c.GrowthStageValues, stage)
		credit := func(i int) {
			sp := &out.Regions[i].Species[j]
			sp.Stages[k].Count += count
			sp.Stages[k].Biomass += mass
			if stage == "seed" {
				sp.Seeds += count
			}
		}
		credit(0)
		for _, i := range members[pos] {
			credit(i)
		}
	}
	s.LabPlants(func(r c.LabPlant, n int64) {
		b.LiveMass += r.Biomass
		b.LiveNutrients += n
		add(r.Support, r.Species, r.Stage, 1, r.Biomass)
	})
	for _, l := range p.Lots {
		sp := s.bundle.species[l.Species]
		b.SeedMass += sp.SeedMass * l.Count
		b.SeedNutrients += sp.SeedNutrients * l.Count
		add(l.Support, l.Species, "seed", l.Count, sp.SeedMass*l.Count)
	}
	for _, l := range p.Litter {
		b.LitterMass += l.Mass
		b.LitterNutrients += l.Nutrients
	}
	b.NutrientResidual = n.Available + b.LiveNutrients + b.SeedNutrients + b.LitterNutrients + n.ExcavationLoss + p.ExportedNutrients - n.Opening - n.Compost - p.OpeningNutrients - p.AddedNutrients
	b.MassResidual = b.LiveMass + b.SeedMass + b.LitterMass + p.ExportedMass + p.RespiredMass + p.DecomposedMass - b.OpeningMass - p.AddedMass - b.ProducedMass
	out.Budget = b
	return out
}

type labPlantDebit struct {
	from, to plantAccount
	amount   plantStock
}

// EnableLabTransfers opts into an ephemeral journal. Staged edits append
// to their own slice header. Only committed records reach a lab reader.
func (s *State) EnableLabTransfers() { s.plants.receipts = []labPlantDebit{} }

// LabDebits aggregates the gross transfers by account pair in first
// occurrence order. The detailed, independently linked seed and mortality
// receipts describe subsets of these totals, never additional debits.
func (s *State) LabDebits() []c.LabVegetationTransfer {
	names := [...]c.Slug{"stem", "crop", "seed", "litter", "production", "respiration", "harvest", "excavation", "off_map", "inventory"}
	var index [inventorySeed + 1][offMapSeed + 1]int
	var rows []c.LabVegetationTransfer
	for _, r := range s.plants.receipts {
		k := &index[r.from][r.to]
		if *k == 0 {
			rows = append(rows, c.LabVegetationTransfer{Tick: s.Tick, Source: names[r.from], Destination: names[r.to], Cause: "transfer"})
			*k = len(rows)
		}
		v := &rows[*k-1]
		v.Count++
		v.Mass += r.amount.mass
		v.Nutrients += r.amount.nutrients
	}
	return rows
}

// LabSeedReach checks potential fruiting-stage release and establishment
// using the same geometry as dispersal, without consuming a random draw.
func (s *State) LabSeedReach(owner c.PlantKey, faces []c.BlockPos) bool {
	p, ok := s.plant(owner)
	if !ok {
		return false
	}
	sp := s.bundle.species[p.Species]
	if sp.SeedsPerRelease == 0 {
		return false
	}
	start := cellOf(p.Support)
	for h := int64(0); h < sp.stages["fruiting"].Height; h++ {
		if !s.volume.Inside(start.X, start.Y+1, start.Z) || s.solid(s.volume.At(start.X, start.Y+1, start.Z)) {
			break
		}
		start.Y++
	}
	if start.Y == int(p.Support.Y) {
		return false
	}
	// A longer draw may clip onto a face even when the direct
	// diagonal hits a corner. Enumerate the same bounded disk as
	// seedFlight, without advancing the population RNG.
	for _, offset := range seedDisks[sp.DispersalRadius] {
		landing, off := s.seedLanding(start, offset.x, offset.z)
		if off || !slices.Contains(faces, landing) {
			continue
		}
		if pos, ok := s.LabHabitat(int(landing.X), int(landing.Z), p.Species); ok && pos == landing {
			return true
		}
	}
	return false
}

// CountLabReceipt updates either a single-tick reading or an experiment's
// cumulative counters, in receipt order. Each caller selects its region.
func CountLabReceipt(p *c.LabSpeciesPopulation, r c.LabVegetationTransfer) {
	switch {
	case r.Cause == "germination":
		p.Births += r.Count
	case r.Cause == "harvest":
		k := slices.IndexFunc(p.Harvest, func(v c.LabHarvest) bool { return v.ItemType == *r.ItemType })
		if k < 0 {
			k = len(p.Harvest)
			p.Harvest = append(p.Harvest, c.LabHarvest{ItemType: *r.ItemType})
		}
		p.Harvest[k].Quantity += r.Count
	case r.Source == "live" || r.Destination == "off_map" || r.Destination == "litter" || r.Destination == "excavation":
		k := slices.IndexFunc(p.Losses, func(v c.LabPlantLoss) bool { return v.Cause == r.Cause })
		if k < 0 {
			k = len(p.Losses)
			p.Losses = append(p.Losses, c.LabPlantLoss{Cause: r.Cause})
		}
		loss := &p.Losses[k]
		loss.Count += r.Count
		loss.Biomass += r.Mass
		loss.Nutrients += r.Nutrients
	}
}

// LabSeedReceipts emits a source ordinal and, when present, a separate
// destination ordinal. Merge and remap describe identity only.
func (s *State) LabSeedReceipts(budget *c.LabVegetationBudget, visit func(c.LabVegetationTransfer, *c.LabTraceSelection) error) error {
	var err error
	s.VisitSeedTransfers(func(x SeedTransfer) {
		if err != nil {
			return
		}
		sp := s.bundle.species[x.Source.Species]
		r := c.LabVegetationTransfer{Tick: s.Tick, Source: "seed", Destination: "seed", Species: &x.Source.Species, Support: &x.Source.Support, Cause: x.Cause, Count: x.Count, Lot: &x.Source, Mass: sp.SeedMass * x.Count, Nutrients: sp.SeedNutrients * x.Count}
		if x.Parent != "" {
			r.OwnerID = &x.Parent
			r.Source = "crop"
		}
		switch x.Cause {
		case "germination":
			r.OwnerID = &x.Owner
			r.Destination = "stem"
		case "sow":
			r.Source = "inventory"
		case "release":
		case "capacity", "population_capacity":
			budget.CapacityDenials += x.Count

			if x.Cause == "capacity" {
				r.Destination = "litter"
				budget.SurplusSeeds += x.Count
			}
		case "placement":
			r.Destination = "litter"
			budget.SurplusSeeds += x.Count
		case "off_map":
			r.Destination = "off_map"
			budget.OffMapSeeds += x.Count
		case "expiry":
			r.Destination = "litter"
			budget.LostViability += x.Count
		case "excavation":
			r.Destination = "excavation"
		case "merge", "remap":
		default:
			err = fmt.Errorf("unhandled seed cause %s", x.Cause)
			return
		}

		var target *c.LabTraceSelection
		if x.Target.Species != "" {
			target = &x.Target
		}
		err = visit(r, target)
	})
	return err
}
