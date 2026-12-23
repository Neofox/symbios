package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// Structural stock shares one prepaid stack with the gatherable surplus.
func structuralStock(y *c.PlantYield, n int64) (quantity, duration int64) {
	if y.Mode == c.PlantYieldModeClear {
		return n, y.DurationMs
	}
	if r := y.ClearReserve; r != nil {
		return min(n, r.Quantity), r.DurationMs
	}
	return 0, 0
}

// Count choices across the entire profile, before considering stage or stock.
// Losing the last fruit must never turn an ambiguous request into a sap tap.
func (p *plantRecord) gatherOffer(sp *speciesProfile, item c.Slug, limit int64) (c.ItemStack, int64, c.ActionReasonCode) {
	var empty c.ItemStack
	if limit < 0 {
		return empty, 0, c.ActionReasonCodeInvalidParams
	}
	if limit == 0 {
		limit = 1
	}
	if item == "" {
		for _, y := range sp.Yields {
			if y.Mode != c.PlantYieldModeGather {
				continue
			}
			if item != "" {
				return empty, 0, c.ActionReasonCodeInvalidParams
			}
			item = y.ItemType
		}
	}
	y := sp.yields[item]
	if y == nil || y.Mode != c.PlantYieldModeGather {
		return empty, 0, c.ActionReasonCodeNotGatherable
	}
	available := p.quantity(item)
	reserved, _ := structuralStock(y, available)
	n := min(limit, available-reserved)
	if n == 0 || p.Stage == c.GrowthStageWithered || !slices.Contains(y.Stages, p.Stage) {
		return empty, 0, c.ActionReasonCodeDepleted
	}
	return c.ItemStack{ItemType: item, Quantity: n}, y.DurationMs, ""
}

// One clear takes the whole prepaid structural bundle in a single operation.
// Its longest component determines the duration.
func (p *plantRecord) clearOffer(sp *speciesProfile) ([]c.ItemStack, int64) {
	var bundle []c.ItemStack
	var duration int64
	for _, stock := range p.Products {
		y := sp.yields[stock.ItemType]
		if n, ms := structuralStock(y, stock.Quantity); n > 0 && slices.Contains(y.Stages, p.Stage) {
			stock.Quantity = n
			bundle = append(bundle, stock)
			duration = max(duration, ms)
		}
	}
	return bundle, duration
}

func (s *State) gatherPlant(id c.PlantKey, item c.Slug, limit int64) (c.ItemStack, error) {
	var empty c.ItemStack
	p, ok := s.plant(id)
	if !ok {
		return empty, fmt.Errorf("world: missing plant %s", id)
	}
	sp := s.bundle.species[p.Species]
	stock, _, reason := p.gatherOffer(sp, item, limit)
	if reason != "" {
		return empty, fmt.Errorf("world: %s", reason)
	}
	y := sp.yields[stock.ItemType]
	if err := s.transferPlant(cropPool, harvest, plantStock{y.MassCost * stock.Quantity, y.NutrientCost * stock.Quantity}); err != nil {
		return empty, err
	}
	s.plants.detach()
	p, _ = s.plant(id)
	for i := range p.Products {
		if p.Products[i].ItemType == stock.ItemType {
			p.Products[i].Quantity -= stock.Quantity
			if p.Products[i].Quantity == 0 {
				p.Products = slices.Delete(p.Products, i, i+1)
			}
			break
		}
	}
	if e := s.Entity(c.EntityID(id)); e != nil {
		p.projectEntity(e, sp)
	}
	s.invalidateProjection()
	return stock, nil
}

func (s *State) clearPlant(id c.SceneryID) error {
	p, ok := s.plant(c.PlantKey(id))
	if !ok || !sceneryIDPattern.MatchString(string(id)) {
		return fmt.Errorf("world: missing scenery plant")
	}
	sp := s.bundle.species[p.Species]
	bundle, _ := p.clearOffer(sp)
	if len(bundle) == 0 {
		return fmt.Errorf("world: no clear yield")
	}
	// Stage all three accounts together. Do not touch the live litter slice
	// until both export and the final stem deposit have succeeded.
	staged, next := *s, *s.plants
	staged.plants = &next
	next.Litter = slices.Clip(next.Litter)
	for _, stock := range p.Products {
		y := sp.yields[stock.ItemType]
		n, _ := structuralStock(y, stock.Quantity)
		if n > 0 {
			if err := staged.transferPlant(cropPool, harvest, plantStock{y.MassCost * n, y.NutrientCost * n}); err != nil {
				return err
			}
		}
		if left := stock.Quantity - n; left > 0 {
			if err := staged.spoil(p, y, left); err != nil {
				return err
			}
		}
	}
	if err := staged.depositLitter(stemPool, p.Support, p.Species, plantStock{p.Biomass, p.NutrientReserve}); err != nil {
		return err
	}
	*s.plants = next
	s.removePlant(p.ID)
	s.orderLitter()
	if prop, ok := s.bundle.propIndex(id); ok {
		s.setScenery(prop, sceneryState{Cleared: true})
	}
	return nil
}

// LabHarvestBalance rescans the live stores at trial boundaries.
func (s *State) LabHarvestBalance() (mass, nutrients, seeds int64, err error) {
	for _, lot := range s.plants.Lots {
		seeds += lot.Count
	}
	return s.plants.HarvestedMass, s.plants.HarvestedNutrients, seeds, s.checkPlantBalance()
}

// A named founder pins its species. A direct meal is unambiguous only if
// that whole profile has one edible gather product. A stage change or
// depleted stock cannot silently switch the creature to another crop.
func (b *Bundle) edibleProduct(id c.EntityID) c.Slug {
	founder := b.founders[c.PlantKey(id)]
	if founder == nil {
		return ""
	}
	return b.mealOf(b.species[founder.Species])
}

func (b *Bundle) mealOf(sp *speciesProfile) c.Slug {
	var item c.Slug
	for _, y := range sp.Yields {
		if y.Mode == c.PlantYieldModeGather && b.serving(c.ActionKindEat, y.ItemType) {
			if item != "" || b.toolMillis(c.ActionKindGather, y.ItemType, nil, y.DurationMs) == 0 {
				return ""
			}
			item = y.ItemType
		}
	}
	return item
}

// Gathering and eating pay the same live plant. The exact named entity
// changes even within one public band, when no block edit is necessary.
func (s *State) takeProduct(id c.PlantKey, stock c.ItemStack, cause c.BlockChangeCause, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	p, ok := s.plant(id)
	if !ok {
		return c.ActionReasonCodeUnknownTarget
	}
	before := s.projectPlant(p)
	if _, err := s.gatherPlant(id, stock.ItemType, stock.Quantity); err != nil {
		out.Err = err
		return c.ActionReasonCodeInternalError
	}
	p, _ = s.plant(id)
	if after := s.projectPlant(p); !samePublicPlant(before, after) {
		e := s.blocksChanged(cause, nil, nil)
		e.Plants = newPlantPart()
		e.Plants.Upserts = append(e.Plants.Upserts, after)
		emitBlocksChanged(out, cmd, e)
	}
	return ""
}
