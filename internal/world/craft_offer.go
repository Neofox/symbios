package world

import c "symbios/generated/go/contracts"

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
	if !s.isCraftStation(station) || station.AssetID != *r.StationAssetID {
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

// A decorative item can share the same model. Only the declared
// station item and a complete construction grant its capability.
func (s *State) isCraftStation(e *c.Entity) bool {
	return e != nil && e.Construction != nil && e.Construction.State == c.ConstructionStateComplete &&
		e.PlacedItemType != nil && s.bundle.workshop.stationByAsset[e.AssetID].ItemType == *e.PlacedItemType
}

// Both accepted and running craft actions reserve their named station.
func (s *State) reservedStation(a activeAction) *c.EntityID {
	if a.Kind != c.ActionKindCraft {
		return nil
	}
	return s.Commands.record(a.CommandID).Command.Action.CraftParams.StationEntityID
}

// Filter the ranked observation once. Visit active cursors at most once,
// regardless of the number of recipes that use a given station. A command
// rechecking its own reservation retains the station.
func (s *State) craftStations(actor *c.Entity, visible []c.ObservedEntity, own c.CommandID) map[c.EntityID]*c.Entity {
	stations := make(map[c.EntityID]*c.Entity)
	def, _ := s.actionDefinition(c.ActionKindCraft)
	for _, v := range visible {
		e := s.Entity(v.EntityID)
		if !s.isCraftStation(e) {
			continue
		}
		box, err := s.bundle.entityBox(*e)
		if err == nil && boxInReach(actor.Transform.Position, s.volume.Spec(), box, def.RangeMeters) {
			stations[e.ID] = e
		}
	}
	if len(stations) == 0 {
		return stations
	}
	for _, a := range s.actions {
		if id := s.reservedStation(a); id != nil && a.CommandID != own {
			delete(stations, *id)
		}
	}
	return stations
}

// craftOffer is shared by observation and action checks. The visible list
// has already been ranked and capped. Only a known, otherwise possible
// transfer can reveal that the pack is full.
// Observation samples light once for the entire catalog. Admission and
// timed rechecks sample it on demand for the selected recipe.
func (s *State) craftOffer(actor *c.Entity, p c.CraftParams, stations map[c.EntityID]*c.Entity, light *int64) (int64, c.ActionReasonCode) {
	if id := p.StationEntityID; id != nil && stations[*id] == nil {
		return 0, c.ActionReasonCodeUnknownTarget
	}
	r, ok := s.craftBinding(p, s.Tick)
	if !ok {
		return 0, c.ActionReasonCodeUnknownTarget
	}
	ms := int64(processingCollectMillis)
	if p.CollectLoadID == nil {
		var why c.ActionReasonCode
		ms, why = s.toolDuration(actor, c.ActionKindCraft, r.RecipeID, p.ToolItemType, int64(r.DurationMillis))
		if why != "" {
			return 0, c.ActionReasonCodeUnknownTarget
		}
		if r.MinLightPermille != nil && light == nil {
			light = new(s.workLight(actor))
		}
		if r.MinLightPermille != nil && *light < *r.MinLightPermille {
			return 0, c.ActionReasonCodeUnknownTarget
		}
	}
	take, add := craftStacks(r, p)
	if !s.fields.fitsConsumption(waterAmountML(take)) {
		return 0, c.ActionReasonCodeUnknownTarget
	}
	_, _, why := s.planTransfer(actor, take, add)
	if why == c.ActionReasonCodeInsufficientResources {
		return 0, c.ActionReasonCodeUnknownTarget
	}
	if why != "" {
		return 0, why
	}
	return ms, ""
}
