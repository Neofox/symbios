package world

import (
	"slices"

	c "symbios/generated/go/contracts"
)

// craftBinding checks what cannot change while the station is reserved.
// A pickup identifies the paid batch, even after its command was pruned.
// It must already have been ready when the reservation was made.
func (s *State) craftBinding(p c.CraftParams, at c.Tick) (c.Recipe, bool) {
	r, ok := s.recipe(p.RecipeID)
	if !ok || (r.StationAssetID == nil) != (p.StationEntityID == nil) {
		return c.Recipe{}, false
	}
	if p.StationEntityID == nil {
		return r, p.CollectLoadID == nil
	}
	station := s.Entity(*p.StationEntityID)
	if station == nil || station.Construction == nil || station.Construction.State != c.ConstructionStateComplete ||
		station.PlacedItemType == nil || station.AssetID != *r.StationAssetID {
		return c.Recipe{}, false
	}
	// A decorative item may use this very model. Only one item is the
	// station declared for the recipe's asset in the compiled catalog.
	rule := s.bundle.workshop.stationByAsset[station.AssetID]
	if rule.ItemType != *station.PlacedItemType {
		return c.Recipe{}, false
	}
	job := station.Job
	if p.CollectLoadID == nil {
		return r, job == nil
	}
	return r, r.ProcessMillis != nil && p.ToolItemType == nil && job != nil &&
		job.State == c.StationJobStateReady && job.DueTick <= at &&
		job.RecipeID == r.RecipeID && job.LoadCommandID == *p.CollectLoadID
}

func (s *State) stationReserved(id c.EntityID, own c.CommandID) bool {
	for _, a := range s.actions {
		if a.Kind == c.ActionKindCraft && a.CommandID != own {
			p := s.Commands.record(a.CommandID).Command.Action.CraftParams
			if p.StationEntityID != nil && *p.StationEntityID == id {
				return true
			}
		}
	}
	return false
}

// craftOffer is shared by observation and action checks. The visible list
// has already been ranked and capped. Only a known, otherwise possible
// transfer can reveal that the pack is full.
func (s *State) craftOffer(actor *c.Entity, p c.CraftParams, visible []c.ObservedEntity, own c.CommandID) (c.Recipe, c.ActionReasonCode) {
	return s.craftOfferAtLight(actor, p, visible, own, nil)
}

// Observation samples light once for the entire catalog. Admission and
// timed rechecks sample it on demand for the selected recipe.
func (s *State) craftOfferAtLight(actor *c.Entity, p c.CraftParams, visible []c.ObservedEntity, own c.CommandID, light *int64) (c.Recipe, c.ActionReasonCode) {
	if id := p.StationEntityID; id != nil && !slices.ContainsFunc(visible, func(e c.ObservedEntity) bool { return e.EntityID == *id }) {
		return c.Recipe{}, c.ActionReasonCodeUnknownTarget
	}
	r, ok := s.craftBinding(p, s.Tick)
	if !ok {
		return c.Recipe{}, c.ActionReasonCodeUnknownTarget
	}
	if id := p.StationEntityID; id != nil {
		def, _ := s.actionDefinition(c.ActionKindCraft)
		box, err := s.bundle.entityBox(*s.Entity(*id))
		if err != nil || !boxInReach(actor.Transform.Position, s.volume.Spec(), box, def.RangeMeters) || s.stationReserved(*id, own) {
			return c.Recipe{}, c.ActionReasonCodeUnknownTarget
		}
	}
	if p.CollectLoadID == nil {
		if _, why := s.toolDuration(actor, c.ActionKindCraft, r.RecipeID, p.ToolItemType, int64(r.DurationMillis)); why != "" {
			return c.Recipe{}, c.ActionReasonCodeUnknownTarget
		}
		if r.MinLightPermille != nil && light == nil {
			light = new(s.workLight(actor))
		}
		if r.MinLightPermille != nil && *light < *r.MinLightPermille {
			return c.Recipe{}, c.ActionReasonCodeUnknownTarget
		}
	}
	take, add := craftStacks(r, p)
	if !s.fields.fitsConsumption(waterAmountML(take)) {
		return c.Recipe{}, c.ActionReasonCodeUnknownTarget
	}
	_, _, why := s.planTransfer(actor, take, add)
	if why == c.ActionReasonCodeInsufficientResources {
		return c.Recipe{}, c.ActionReasonCodeUnknownTarget
	}
	return r, why
}
