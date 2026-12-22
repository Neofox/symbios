package world

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	c "symbios/generated/go/contracts"
)

func (b *Bundle) compileSupplies() error {
	rules := b.manifest.ResourceSupplies
	if len(rules) == 0 {
		return nil
	}
	gather, ok := b.manifestDefinition(c.ActionKindGather)
	if !ok || !supportsGatherTargets(gather.Target) || len(rules) > 64 {
		return fmt.Errorf("world: expected entity gather and at most 64 resource supplies")
	}
	b.supplies = make(map[c.Slug]c.ResourceSupply, len(rules))
	for _, rule := range rules {
		if _, err := c.Encode(rule); err != nil {
			return fmt.Errorf("world: resource supply: %w", err)
		}
		if _, dup := b.supplies[rule.ItemType]; dup || rule.DurationMillis > int64(gather.MaxDurationMillis) {
			return fmt.Errorf("world: duplicate resource supply or excessive gather duration for %s", rule.ItemType)
		}
		if rule.Renewable && finiteItem(b.manifest, rule.ItemType) {
			return fmt.Errorf("world: ground yield %s cannot renew", rule.ItemType)
		}
		b.supplies[rule.ItemType] = rule
	}
	return nil
}

// Any possible ground dig yield is finite, even without generated geology.
// Supplies compile before material and soil validation.
func finiteItem(m c.WorldManifest, item c.Slug) bool {
	for _, mat := range m.Blocks.Materials {
		if mat.Category != c.BlockCategoryGround || !mat.Diggable || mat.Yields == nil {
			continue
		}
		if *mat.Yields == item {
			return true
		}
		for _, profile := range m.Soil.Profiles {
			if wet, ok := saturatedDigYield(profile); ok && wet == item && profile.Material == mat.Slug {
				return true
			}
		}
	}
	return false
}

// One ordered entry per positive-rate node, including full ones. The
// entity owns the stock and rate. Only its fractional credit is private.
type resourceCarry struct {
	ID        c.EntityID `json:"id"`
	Carry     int64      `json:"carry"`
	rateMilli int64
}

func (r *resourceCarry) UnmarshalJSON(data []byte) error {
	type wire resourceCarry
	return decodeCompleteRecord(data, (*wire)(r), "resource carry")
}

func (b *Bundle) resourceRate(e *c.Entity) (int64, error) {
	r := e.Resource
	gather := slices.Contains(e.Affordances, c.ActionKindGather)
	switch e.Kind {
	case c.EntityKindFlora:
		// Named plants check their primary stock against the plant owner.
		if r != nil && r.RegenPerHour != 0 {
			return 0, fmt.Errorf("world: plant %s cannot renew externally", e.ID)
		}
		return 0, nil
	case c.EntityKindResourceNode, c.EntityKindAnimal:
		if e.Kind == c.EntityKindAnimal && r == nil && !gather {
			return 0, nil // nothing to take from it
		}
		if !gather || r == nil || e.Growth != nil || b.founders[c.PlantKey(e.ID)] != nil {
			return 0, fmt.Errorf("world: invalid resource owner or gather affordance for %s", e.ID)
		}
	default:
		if r != nil || gather {
			return 0, fmt.Errorf("world: unexpected resource or gather affordance on %s", e.ID)
		}
		return 0, nil
	}
	rule, ok := b.supplies[r.ResourceType]
	if !ok || r.MaxQuantity < 1 || r.MaxQuantity > 10000 || r.Quantity < 0 || r.Quantity > r.MaxQuantity {
		return 0, fmt.Errorf("world: invalid resource supply or quantity for %s", e.ID)
	}
	if r.RegenPerHour < 0 || r.RegenPerHour > 1000 || math.IsNaN(r.RegenPerHour) || r.RegenPerHour > 0 && !rule.Renewable {
		return 0, fmt.Errorf("world: invalid renewal rate for %s", e.ID)
	}
	// Round only to find the candidate. A valid decimal thousandth can
	// multiply to just below an integer, but must round-trip exactly.
	rate := int64(math.Round(r.RegenPerHour * 1000))
	if float64(rate)/1000 != r.RegenPerHour {
		return 0, fmt.Errorf("world: renewal rate for %s must use whole thousandths", e.ID)
	}
	return rate, nil
}

func (s *State) initResources() error {
	for _, id := range s.order {
		rate, err := s.bundle.resourceRate(s.entities[id])
		if err != nil {
			return err
		}
		if rate > 0 {
			s.resources = append(s.resources, resourceCarry{ID: id, rateMilli: rate})
		}
	}
	return nil
}

func (s *State) resourceIndex(id c.EntityID) (int, bool) {
	return slices.BinarySearchFunc(s.resources, id, func(r resourceCarry, id c.EntityID) int {
		return cmp.Compare(r.ID, id)
	})
}

const resourceUnit = 1000 * millisPerHour

func (s *State) restoreResources(saved []resourceCarry) error {
	if err := s.initResources(); err != nil {
		return err
	}
	if saved == nil || len(saved) != len(s.resources) {
		return fmt.Errorf("world: checkpoint requires one resource carry per renewable node")
	}
	for i, r := range saved {
		expected := &s.resources[i]
		node := s.entities[expected.ID].Resource
		if r.ID != expected.ID || r.Carry < 0 || r.Carry >= resourceUnit || node.Quantity == node.MaxQuantity && r.Carry != 0 {
			return fmt.Errorf("world: invalid resource carry for %s", expected.ID)
		}
		expected.Carry = r.Carry
	}
	return nil
}

// ResourceSystem applies only explicitly external supplies, before actions.
type ResourceSystem struct{}

func (ResourceSystem) Name() string       { return "resources" }
func (ResourceSystem) Cadence(*State) int { return 1 }
func (ResourceSystem) Dirty(*State) []int { return nil }
func (ResourceSystem) Spec() SystemSpec {
	return SystemSpec{Version: 1, After: []string{"vegetation"},
		Reads: []Facet{FacetEntities}, Writes: []Facet{FacetEntities}, Emits: []string{"resource_changed"}}
}

func (ResourceSystem) Step(s *State, out *StepOutput) {
	for i := range s.resources {
		r := &s.resources[i]
		node := s.entities[r.ID].Resource
		if node.Quantity == node.MaxQuantity {
			continue
		}
		if s.StepMillis <= 0 || s.StepMillis > (math.MaxInt64-r.Carry)/r.rateMilli {
			out.Err = fmt.Errorf("world: invalid resource interval for %s", r.ID)
			return
		}
		r.Carry += r.rateMilli * s.StepMillis
		delta := min(r.Carry/resourceUnit, node.MaxQuantity-node.Quantity)
		if delta == 0 {
			continue
		}
		node.Quantity += delta
		r.Carry %= resourceUnit
		if node.Quantity == node.MaxQuantity {
			r.Carry = 0
		}
		out.Emit(EventDraft{SubjectIDs: []c.EntityID{r.ID},
			Payload: c.WorldEventPayload{ResourceChangedEvent: &c.ResourceChangedEvent{
				EntityID: r.ID, ResourceType: node.ResourceType, Delta: delta, QuantityAfter: node.Quantity,
			}}})
	}
}

// holdsResource reports whether e is a node or an animal with something of
// its own to take. A plant's products belong to the plant owner.
func holdsResource(e *c.Entity) bool {
	return (e.Kind == c.EntityKindResourceNode || e.Kind == c.EntityKindAnimal) && e.Resource != nil
}

// resourceOffer quotes one operation without reserving or consuming its stock.
func (s *State) resourceOffer(id c.EntityID, item c.Slug, limit int64) (c.ItemStack, int64, c.ActionReasonCode) {
	var empty c.ItemStack
	e := s.Entity(id)
	if e == nil {
		return empty, 0, c.ActionReasonCodeUnknownTarget
	}
	if limit < 0 {
		return empty, 0, c.ActionReasonCodeInvalidParams
	}
	r := e.Resource
	if !holdsResource(e) || !slices.Contains(e.Affordances, c.ActionKindGather) || item != "" && item != r.ResourceType {
		return empty, 0, c.ActionReasonCodeNotGatherable
	}
	if r.Quantity == 0 {
		return empty, 0, c.ActionReasonCodeDepleted
	}
	return c.ItemStack{ItemType: r.ResourceType, Quantity: min(max(1, limit), r.Quantity)}, s.bundle.supplies[r.ResourceType].DurationMillis, ""
}
