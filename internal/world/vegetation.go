package world

import (
	"cmp"
	"slices"

	c "symbios/generated/go/contracts"
)

type VegetationSystem struct{}

func (VegetationSystem) Name() string { return "vegetation" }
func (VegetationSystem) Spec() SystemSpec {
	return SystemSpec{Version: 4, After: []string{"soil", "liquids"},
		Reads:  []Facet{FacetBlocks, FacetLiquids, FacetFields, FacetEntities, FacetScenery, FacetVegetation, FacetWeather},
		Writes: []Facet{FacetFields, FacetEntities, FacetScenery, FacetVegetation, FacetBlocks},
		Emits:  []string{"blocks_changed"}}
}
func (VegetationSystem) Cadence(s *State) int { return (SoilSystem{}).Cadence(s) }
func (VegetationSystem) Dirty(s *State) []int {
	var chunks []int
	add := func(b Cell) { chunks = append(chunks, s.liquids.index.chunkOf(b)) }
	for _, p := range s.plants.Records {
		add(cellOf(p.Support))
	}
	for _, l := range s.plants.Lots {
		add(cellOf(l.Support))
	}
	for _, l := range s.plants.Litter {
		add(cellOf(l.Support))
	}
	slices.Sort(chunks)
	return slices.Compact(chunks)
}
func (VegetationSystem) Step(s *State, out *StepOutput) { out.Err = s.vegetationStep(out) }

// Sparse one-interval receipts. Births carry seed stock, losses the stock
// transferred out of the live owner. Never participate in a checkpoint.
type plantChange struct {
	owner          c.PlantKey
	support        c.BlockPos
	species, cause c.Slug
	stock          plantStock
}

func (s *State) vegetationStep(out *StepOutput) error {
	dt := int64((SoilSystem{}).Cadence(s)) * s.StepMillis
	pop := s.plants
	pop.changes = nil
	pop.transitions = nil
	if len(pop.Lots)+len(pop.Records)+len(pop.Litter) == 0 {
		return nil
	}
	if out.openingPlants == nil {
		out.openingPlants = s.publicPlants()
	}
	pop.detach()
	// Settle old litter after the soil sample but before adding fresh losses.
	if err := s.decayLitter(dt); err != nil {
		return err
	}

	// Freeze all occupied volumes before ageing or retirement. Crowns are
	// indexed at full leaf, and shade reads each crown's bare state live.
	s.plantSpace()
	var intents []growthIntent
	var retired []c.PlantKey
	sky := s.CelestialAt(s.Tick)
	for i := range pop.Records {
		pop.visits++
		p := &pop.Records[i]
		// A crown turning bare or leafing out needs no index refresh: shade
		// reads it live, the next soil pass sees it, and the projection is
		// invalidated below, so the plant edit goes out this step.
		sp := s.bundle.species[p.Species]
		s.stepDormancy(p, sp, sky, dt)
		if err := s.growPlant(p, dt); err != nil {
			return err
		}
		if p.Stage == "withered" && p.ProgressPermille == 1000 {
			retired = append(retired, p.ID)
			continue
		}
		var err error
		intents, err = s.planStage(i, intents)
		if err != nil {
			return err
		}
	}
	if err := s.settleGrowth(dt, intents); err != nil {
		return err
	}
	for i := range pop.Records {
		p := &pop.Records[i]
		if e := s.entities[c.EntityID(p.ID)]; e != nil {
			p.projectEntity(e, s.bundle.species[p.Species])
		}
	}
	for _, id := range retired {
		if s.Remove(c.EntityID(id)) {
			continue
		}
		if i, ok := s.bundle.propIndex(c.SceneryID(id)); ok {
			s.setScenery(i, sceneryState{Cleared: true})
		}
		s.removePlant(id)
	}
	s.orderLitter()
	s.invalidateProjection()
	return s.emitPlantChanges(out)
}

func (s *State) depositLitter(from plantAccount, support c.BlockPos, species c.Slug, amount plantStock) error {
	if amount == (plantStock{}) {
		return nil
	}
	if !s.cohortBed(support, s.bundle.species[species]) {
		return s.transferPlant(from, excavation, amount)
	}
	if err := s.transferPlant(from, litterPool, amount); err != nil {
		return err
	}
	s.plants.Litter = append(s.plants.Litter, plantLitter{Support: support, Species: species, Mass: amount.mass, Nutrients: amount.nutrients})
	return nil
}

func (s *State) compareCohorts(a, b c.BlockPos, sa, sb c.Slug, ageA, ageB int64) int {
	patch := func(pos c.BlockPos) patchKey { return s.bundle.fields.patchKey(int(pos.X), int(pos.Z)) }
	return cmp.Or(comparePatch(patch(a), patch(b)), compareBed(cellOf(a), cellOf(b)), cmp.Compare(sa, sb), cmp.Compare(ageB, ageA))
}

func (s *State) orderLitter() {
	litter := s.plants.Litter
	slices.SortFunc(litter, func(a, b plantLitter) int {
		return s.compareCohorts(a.Support, b.Support, a.Species, b.Species, a.AgeMS, b.AgeMS)
	})
	kept := litter[:0]
	for _, l := range litter {
		if l.AgeMS == 0 && len(kept) > 0 {
			prev := &kept[len(kept)-1]
			if prev.AgeMS == 0 && prev.Support == l.Support && prev.Species == l.Species {
				// Already bounded by the checked aggregate litter pool.
				prev.Mass += l.Mass
				prev.Nutrients += l.Nutrients
				continue
			}
		}
		kept = append(kept, l)
	}
	s.plants.Litter = kept
}
