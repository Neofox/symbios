package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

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
	n := min(limit, p.quantity(item))
	if n == 0 || !slices.Contains(y.Stages, p.Stage) {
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
		if y.Mode == c.PlantYieldModeClear && slices.Contains(y.Stages, p.Stage) {
			bundle = append(bundle, stock)
			duration = max(duration, y.DurationMs)
		}
	}
	return bundle, duration
}

func (s *State) gatherPlant(id c.SceneryID, item c.Slug, limit int64) (c.ItemStack, error) {
	var empty c.ItemStack
	p, ok := s.plant(c.PlantKey(id))
	if !ok || !sceneryIDPattern.MatchString(string(id)) {
		return empty, fmt.Errorf("world: missing scenery plant")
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
	p, _ = s.plant(c.PlantKey(id))
	for i := range p.Products {
		if p.Products[i].ItemType == stock.ItemType {
			p.Products[i].Quantity -= stock.Quantity
			if p.Products[i].Quantity == 0 {
				p.Products = slices.Delete(p.Products, i, i+1)
			}
			break
		}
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
		if y.Mode == c.PlantYieldModeClear {
			if err := staged.transferPlant(cropPool, harvest, plantStock{y.MassCost * stock.Quantity, y.NutrientCost * stock.Quantity}); err != nil {
				return err
			}
		} else if err := staged.spoil(p, y, stock.Quantity); err != nil {
			return err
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
