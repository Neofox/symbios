package runtime

import (
	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// One value-only cursor per trial. No ancestry list and no aliases into
// the checkpoint, published rows or caller's original selection.
type lineage struct {
	Source        c.LabTraceSelection
	Parent, Owner c.PlantKey
	Stage         c.GrowthStage
	Generation    int
	Done          bool
}

func (l lineage) entry(tick c.Tick, transition c.Slug) c.LabLineageEntry {
	e := c.LabLineageEntry{Tick: tick, Source: l.Source, Transition: transition, Support: new(l.Source.Support)}
	if l.Parent != "" {
		e.ParentID = new(l.Parent)
	}
	if l.Owner != "" {
		e.OwnerID = new(l.Owner)
	}
	return e
}

func (l *lineage) advance(s *world.State) []c.LabLineageEntry {
	if l.Done {
		return nil
	}
	if s.Tick == 0 {
		return []c.LabLineageEntry{l.entry(0, "seed")}
	}
	var rows []c.LabLineageEntry
	// An annual can die and release in the same step. Record the parent's
	// fate first, then allow a successful release to continue the chain.
	death := false
	observe := func() {
		stage, cause := s.LineageStage(l.Owner)
		if stage != "" && stage != l.Stage {
			l.Stage = stage
			rows = append(rows, l.entry(s.Tick, c.Slug(stage)))
		}
		if cause != "" {
			rows = append(rows, l.entry(s.Tick, cause))
			death = true
		}
	}
	if l.Owner != "" {
		observe()
	}
	s.VisitSeedTransfers(func(t world.SeedTransfer) {
		if l.Done {
			return
		}
		if l.Owner != "" {
			if t.Parent != l.Owner {
				return
			}
			switch t.Cause {
			case "release":
				if l.Generation >= 32 {
					rows = append(rows, l.entry(s.Tick, "generation_limit"))
					l.Done = true
					return
				}
				e := l.entry(s.Tick, "release")
				e.Offspring = new(t.Target)
				rows = append(rows, e)
				*l = lineage{Source: t.Target, Parent: t.Parent, Generation: l.Generation + 1}
				death = false
			case "placement", "off_map", "capacity":
				rows = append(rows, l.entry(s.Tick, t.Cause))
			}
			return
		}
		if t.Parent != "" {
			if t.Cause == "merge" && t.Parent == l.Parent && t.Contains(l.Source) {
				rows = append(rows, l.entry(s.Tick, "merge"))
			}
			return
		}
		if !t.Contains(l.Source) {
			return
		}
		switch t.Cause {
		case "germination":
			l.Owner = t.Owner
			e := l.entry(s.Tick, t.Cause)
			if l.Parent != "" {
				e.OffspringID = new(t.Owner)
			}
			rows = append(rows, e)
			observe()
		case "remap":
			e := l.entry(s.Tick, t.Cause)
			next := t.Target
			next.Ordinal += l.Source.Ordinal - t.Source.Ordinal
			e.Offspring = new(next)
			rows = append(rows, e)
			l.Source = next
		case "population_capacity":
			rows = append(rows, l.entry(s.Tick, t.Cause))
		case "expiry", "excavation":
			rows = append(rows, l.entry(s.Tick, t.Cause))
			l.Done = true
		}
	})
	if death {
		l.Done = true
	}
	return rows
}
