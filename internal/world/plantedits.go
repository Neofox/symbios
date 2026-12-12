package world

import (
	"slices"

	c "symbios/generated/go/contracts"
)

// The bank and litter are ordered by patch and then by exact support.
// Unlike surface water, neither follows a changing column top. Cover and
// uncover need only the field geometry refresh in applyCells: seed sampling
// and mineral returns both look up the original face on their next pass.
func (s *State) editPlantBed(bed Cell, excavated bool) error {
	if !excavated {
		return nil
	}
	p := s.plants
	pos := c.BlockPos{X: int64(bed.X), Y: int64(bed.Y), Z: int64(bed.Z)}
	seeds, hasSeeds := slices.BinarySearchFunc(p.Lots, pos, func(l seedCohort, b c.BlockPos) int {
		return s.compareCohorts(l.Support, b, "", "", 0, 0)
	})
	litter, hasLitter := slices.BinarySearchFunc(p.Litter, pos, func(l plantLitter, b c.BlockPos) int {
		return s.compareCohorts(l.Support, b, "", "", 0, 0)
	})
	if !hasSeeds && !hasLitter {
		return nil
	}

	// Stage the journal by value. A late overflow must leave the first pool,
	// the ordinal receipts and the actor's inventory untouched too.
	staged, next := *s, *p
	staged.plants = &next
	endSeeds, endLitter := seeds, litter
	for endSeeds < len(p.Lots) && p.Lots[endSeeds].Support == pos {
		l := p.Lots[endSeeds]
		sp := s.bundle.species[l.Species]
		var amount plantStock
		if err := amount.add(sp.SeedMass, sp.SeedNutrients, l.Count); err != nil {
			return err
		}
		if err := staged.transferPlant(seedPool, excavation, amount); err != nil {
			return err
		}
		endSeeds++
	}
	for endLitter < len(p.Litter) && p.Litter[endLitter].Support == pos {
		l := p.Litter[endLitter]
		// Nutrients includes the held, already mineralized portion.
		if err := staged.transferPlant(litterPool, excavation, plantStock{l.Mass, l.Nutrients}); err != nil {
			return err
		}
		endLitter++
	}

	next.detach()
	for _, l := range next.Lots[seeds:endSeeds] {
		next.transitions = append(next.transitions, seedTransition{source: l.selection(), cause: "excavation", count: l.Count})
	}
	next.Lots = slices.Delete(next.Lots, seeds, endSeeds)
	next.Litter = slices.Delete(next.Litter, litter, endLitter)
	*p = next
	return nil
}
