package world

import c "symbios/generated/go/contracts"

func (s *State) recipe(id c.Slug) (c.Recipe, bool) {
	return s.bundle.recipeByID(id)
}

// Fuel is an ordinary input stack. The batch keeps the right to the
// whole output until a separate pickup succeeds.
func craftStacks(r c.Recipe, p c.CraftParams) (take, add []c.ItemStack) {
	switch {
	case p.CollectLoadID != nil:
		return nil, r.Outputs
	case r.ProcessMillis != nil:
		return r.Inputs, nil
	default:
		return r.Inputs, r.Outputs
	}
}

func admitCraft(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	p := *cmd.Action.CraftParams
	var visible []c.ObservedEntity
	if p.StationEntityID != nil {
		visible = s.visibleEntities(*actor)
	}
	r, why := s.craftOffer(actor, p, visible, cmd.CommandID)
	if why != "" {
		return 0, why
	}
	if p.CollectLoadID != nil {
		return processingCollectMillis, ""
	}
	return s.bundle.toolMillis(c.ActionKindCraft, r.RecipeID, p.ToolItemType, int64(r.DurationMillis)), ""
}

func completeCraft(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	// stepTimed just rechecked the complete offer, including the exact
	// batch, before any mutation in this action.
	p := *cmd.Action.CraftParams
	r, _ := s.recipe(p.RecipeID)
	take, add := craftStacks(r, p)
	items, changes, why := s.planTransfer(actor, take, add)
	if why != "" {
		return why
	}
	// Only the successful hand swap or batch load takes water. Ready
	// batches hold no recoverable water and collection takes nothing.
	s.fields.ConsumedML += waterAmountML(take)
	s.commitInventory(actor, items)
	s.emitInventory(out, cmd, changes)
	if r.ProcessMillis != nil {
		station := s.Entity(*p.StationEntityID)
		if p.CollectLoadID == nil {
			s.startJob(station, r, cmd, out)
		} else {
			emitStationJob(out, station, c.StationJobTransitionCollected, &cmd)
			station.Job = nil
		}
	}
	return ""
}
