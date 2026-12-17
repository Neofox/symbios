package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

func samePublicPlant(a, b c.PublicPlant) bool {
	return a.OwnerID == b.OwnerID && a.Species == b.Species && a.Support == b.Support &&
		a.AssetID == b.AssetID && a.Stage == b.Stage && a.Condition == b.Condition &&
		a.Width == b.Width && a.Depth == b.Depth && a.Height == b.Height &&
		a.Rotation == b.Rotation && slices.Equal(a.Products, b.Products) &&
		(a.Bare != nil && *a.Bare) == (b.Bare != nil && *b.Bare)
}

func (s *State) projectPlant(p *plantRecord) c.PublicPlant {
	sp := s.bundle.species[p.Species]
	return p.public(sp.stages[p.Stage], sp.Yields)
}

func newPlantPart() *c.PlantEdits {
	return &c.PlantEdits{Parts: 1, Upserts: []c.PublicPlant{}, Removed: []c.PlantKey{}}
}

// Every occupied support can change during settlement. Merge the two owner
// orders once, packing only public differences and their matching overlays.
func (s *State) emitPlantChanges(out *StepOutput) error {
	before, after := out.openingPlants, s.plants.Records
	out.openingPlants = nil
	if len(before) > 32768 || len(after) > 32768 {
		return fmt.Errorf("world: plant population exceeds publication limit")
	}
	var parts []c.BlocksChangedEvent
	var part *c.BlocksChangedEvent
	for len(before)+len(after) > 0 {
		var upsert c.PublicPlant
		removed := len(after) == 0 || len(before) > 0 && blocks.ComparePlantKeys(before[0].OwnerID, after[0].ID) < 0
		if !removed {
			upsert = s.projectPlant(&after[0])
			after = after[1:]
			if len(before) > 0 && before[0].OwnerID == upsert.OwnerID {
				old := before[0]
				before = before[1:]
				if samePublicPlant(old, upsert) {
					continue
				}
			}
		}
		if part == nil || len(part.Plants.Upserts)+len(part.Plants.Removed) == 64 {
			parts = append(parts, s.blocksChanged(c.BlockChangeCauseVegetation, nil, nil))
			part = &parts[len(parts)-1]
			part.Plants = newPlantPart()
		}
		if !removed {
			part.Plants.Upserts = append(part.Plants.Upserts, upsert)
		} else {
			id := before[0].OwnerID
			before = before[1:]
			part.Plants.Removed = append(part.Plants.Removed, id)
			if i, ok := s.bundle.propIndex(c.SceneryID(id)); ok {
				part.Scenery = append(part.Scenery, s.sceneryChange(i))
			}
		}
	}
	for i := range parts {
		e := &parts[i]
		e.Plants.Part, e.Plants.Parts = int64(i), int64(len(parts))
		out.Emit(EventDraft{SubjectIDs: []c.EntityID{}, Payload: c.WorldEventPayload{BlocksChangedEvent: e}})
	}
	return nil
}

// Private to a staged tick. The runtime discards the entire clone on a
// missing tail, seq gap, or failed validation, before installing any edits.
type plantBatch struct {
	tick             c.Tick
	published        bool
	next             c.EventSeq
	part, parts      int64
	last             c.PlantKey
	upserts, removed int
}

// PlantBatchPending reports a stamped prefix that must never be committed.
func (s *State) PlantBatchPending() bool { return s.plantBatch.parts != 0 }

func (s *State) stampPlantPart(seq c.EventSeq, e *c.BlocksChangedEvent) error {
	p := e.Plants
	if p == nil || len(e.Changes)+len(e.Chunks)+len(e.Water.Bodies)+len(e.Water.Removed) > 0 {
		return fmt.Errorf("world: missing plant edits or mixed terrain changes")
	}
	if _, err := c.Encode(e); err != nil {
		return err
	}
	if err := blocks.ValidatePlantEdits(*p); err != nil {
		return err
	}
	switch e.Cause {
	case c.BlockChangeCauseVegetation:
	case c.BlockChangeCauseClear, c.BlockChangeCauseGather, c.BlockChangeCauseEat:
		if p.Parts != 1 || len(p.Removed)+len(p.Upserts) != 1 || (e.Cause == c.BlockChangeCauseClear) != (len(p.Removed) == 1) {
			return fmt.Errorf("world: invalid plant action")
		}
		if e.Cause == c.BlockChangeCauseEat {
			owner := p.Upserts[0].OwnerID
			if sceneryIDPattern.MatchString(string(owner)) || s.bundle.edibleProduct(c.EntityID(owner)) == "" {
				return fmt.Errorf("world: invalid meal owner %s", owner)
			}
		}
	default:
		return fmt.Errorf("world: unexpected plant edits for %s", e.Cause)
	}
	b := s.plantBatch
	if b.parts == 0 {
		if b.published && b.tick == s.Tick && e.Cause == c.BlockChangeCauseVegetation {
			return fmt.Errorf("world: second vegetation batch at tick %d", s.Tick)
		}
		b = plantBatch{tick: s.Tick, next: seq, parts: p.Parts}
	}
	if b.tick != s.Tick || seq != b.next || p.Part != b.part || p.Parts != b.parts {
		return fmt.Errorf("world: discontinuous plant batch")
	}
	b.upserts += len(p.Upserts)
	b.removed += len(p.Removed)
	if b.upserts > 32768 || b.removed > 32768 || len(s.plants.Records) > 32768 {
		return fmt.Errorf("world: oversized plant batch")
	}
	// Each list is independently sorted. Both must start after the previous part.
	last := b.last
	for _, v := range p.Upserts {
		if blocks.ComparePlantKeys(v.OwnerID, b.last) <= 0 {
			return fmt.Errorf("world: plant upserts cross part boundary")
		}
		last = v.OwnerID
	}
	overlay := e.Scenery
	for _, id := range p.Removed {
		if blocks.ComparePlantKeys(id, b.last) <= 0 {
			return fmt.Errorf("world: plant removals cross part boundary")
		}
		if blocks.ComparePlantKeys(id, last) > 0 {
			last = id
		}
		if i, ok := s.bundle.propIndex(c.SceneryID(id)); ok {
			if len(overlay) == 0 || !overlay[0].Cleared || overlay[0] != s.sceneryChange(i) {
				return fmt.Errorf("world: missing plant overlay for %s", id)
			}
			overlay = overlay[1:]
		}
	}
	if len(overlay) != 0 {
		return fmt.Errorf("world: unmatched plant overlay")
	}
	b.last = last
	b.next++
	b.part++
	if b.part == b.parts {
		b = plantBatch{tick: s.Tick, published: true}
	}
	s.plantBatch = b
	return nil
}
