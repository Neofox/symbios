package world

import (
	"slices"

	c "symbios/generated/go/contracts"
)

// The parent and source ordinal name a paid release. Successful arrivals
// carry their final bank ordinal, including any merge with earlier siblings.
// Germination, remapping and expiry consume ranges in that same namespace.
type seedTransition struct {
	source, target c.LabTraceSelection
	parent, owner  c.PlantKey
	cause          c.Slug
	count          int64
}

func (s *State) seedTransitions() []seedTransition { return slices.Clone(s.plants.transitions) }

// SeedTransfer is a detached receipt for Count consecutive ordinals. A
// release maps a parent's paid ordinals to the final bank positions. A
// merge describes the overlapping subset, not another transfer.
type SeedTransfer struct {
	Source, Target c.LabTraceSelection
	Parent, Owner  c.PlantKey
	Cause          c.Slug
	Count          int64
}

// Contains reports membership in the source range. A merge describes
// seeds already in the destination bank, so match its target range.
func (t SeedTransfer) Contains(seed c.LabTraceSelection) bool {
	first := t.Source
	if t.Cause == "merge" {
		first = t.Target
	}
	return inSeedRange(seed, first, t.Count)
}

func inSeedRange(seed, first c.LabTraceSelection, count int64) bool {
	ordinal := seed.Ordinal
	seed.Ordinal = first.Ordinal
	return seed == first && ordinal >= first.Ordinal && ordinal-first.Ordinal < count
}

// VisitSeedTransfers visits only this tick, including post-vegetation digs.
// With EnableLabTransfers, a successful sowing has cause "sow", no parent
// and the same new bank selection in Source and Target.
func (s *State) VisitSeedTransfers(visit func(SeedTransfer)) {
	for _, t := range s.plants.transitions {
		visit(SeedTransfer{Source: t.source, Target: t.target, Parent: t.parent, Owner: t.owner, Cause: t.cause, Count: t.count})
	}
}

// HasSeed checks an exact bank position, including disjoint ordinal ranges
// for opening lots of different ages on one support.
func (s *State) HasSeed(seed c.LabTraceSelection) bool {
	for _, l := range s.plants.Lots {
		if inSeedRange(seed, l.selection(), l.Count) {
			return true
		}
	}
	return false
}

// LineageStage looks up one tracked owner. Only a newly withered stem
// needs its death receipt, retained until the next vegetation interval.
func (s *State) LineageStage(owner c.PlantKey) (c.GrowthStage, c.Slug) {
	p, ok := s.plant(owner)
	if !ok {
		return "", "cleared"
	}
	if p.Stage == "withered" {
		for _, change := range s.plants.changes {
			if change.owner == owner {
				return p.Stage, change.cause
			}
		}
	}
	return p.Stage, ""
}
