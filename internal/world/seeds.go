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
		l.opening, _ = s.FieldAt(cellOf(l.Support))
	}
}

// Single stem headroom. Broader footprint reservations are settled with
// competitors, not by spending a second root grant.
func (s *State) canEstablish(sp *speciesProfile, pos c.BlockPos, st *c.StageProfile) bool {
	if !s.plantSoil(sp, pos) {
		return false
	}
	b := cellOf(pos)
	for y := b.Y + 1; y <= b.Y+int(st.Height); y++ {
		if !s.volume.Inside(b.X, y, b.Z) || s.solid(s.volume.At(b.X, y, b.Z)) {
			return false
		}
	}
	return true
}

// The paid release is bounded by the unharvested seed product. Until
// spatial dispersal, retain the entire lot at the parent support.
func (s *State) releaseSeeds(p *plantRecord, n int64) error {
	sp := s.bundle.species[p.Species]
	if n <= 0 || n > sp.SeedsPerRelease {
		return fmt.Errorf("world: invalid seed release for %s", p.ID)
	}
	stock := plantStock{n * sp.SeedMass, n * sp.SeedNutrients}
	if err := s.transferPlant(cropPool, seedPool, stock); err != nil {
		return err
	}
	if !s.cohortBed(p.Support, sp) {
		return s.transferPlant(seedPool, excavation, stock)
	}
	s.plants.Lots = append(s.plants.Lots, seedCohort{SeedLot: c.SeedLot{Support: p.Support, Species: p.Species, Count: n}, Released: s.Tick})
	return nil
}

func (s *State) germinate(opening int, dt int64) error {
	pop := s.plants
	if opening == 0 && len(pop.Lots) == 0 {
		return nil
	}
	occupied := make(map[c.BlockPos]bool, len(pop.Records))
	for _, p := range pop.Records {
		occupied[p.Support] = true
	}
	kept := pop.Lots[:0]
	for i, l := range pop.Lots {
		if i < opening {
			sp := s.bundle.species[l.Species]
			l.AgeMs += dt
			if l.AgeMs >= sp.ViabilityMs {
				if err := s.depositLitter(seedPool, l.Support, l.Species, plantStock{l.Count * sp.SeedMass, l.Count * sp.SeedNutrients}); err != nil {
					return err
				}
				continue
			}
			seed := sp.stages["seed"]
			if l.opening.ExposureDepthMM() < sp.FloodDepthMm && suitableBed(seed, l.opening, l.opening.LightPermille) {
				l.SuitableMS = min(seed.DurationMs, l.SuitableMS+dt)
				if l.SuitableMS == seed.DurationMs && !occupied[l.Support] && s.canEstablish(sp, l.Support, sp.stages["sprout"]) {
					if err := s.sprout(&l, sp); err != nil {
						return err
					}
					occupied[l.Support] = true
				}
			}
		}
		if l.Count > 0 {
			kept = append(kept, l)
		}
	}
	pop.Lots = kept
	slices.SortFunc(kept, func(a, b seedCohort) int {
		return s.compareCohorts(a.Support, b.Support, a.Species, b.Species, a.AgeMs, b.AgeMs)
	})
	return nil
}

func (s *State) sprout(l *seedCohort, sp *speciesProfile) error {
	if len(s.plants.Records) >= 32768 {
		return fmt.Errorf("world: plant population capacity")
	}
	id, err := s.nextPlantID()
	if err != nil {
		return err
	}
	stock := plantStock{sp.SeedMass, sp.SeedNutrients}
	if err := s.transferPlant(seedPool, stemPool, stock); err != nil {
		return err
	}
	l.FirstOrdinal++
	l.Count--
	p := plantRecord{ID: c.PlantKey(id), Support: l.Support, Species: l.Species, Stage: "sprout", AssetID: sp.stages["sprout"].Assets[0], Biomass: stock.mass, NutrientReserve: stock.nutrients}
	p.ConditionPermille, p.LimitingFactor = 1000, "none"
	s.plants.Records = append(s.plants.Records, p)
	s.plants.changes = append(s.plants.changes, plantChange{p.ID, p.Support, p.Species, "birth", stock})
	return nil
}
