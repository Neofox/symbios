package world

import "symbios/generated/go/contracts"

// craft turns a recipe's carried inputs into its outputs when the action
// completes. Plan 4 crafts without a station (I12), so craft has no target.

func (s *State) recipe(id contracts.Slug) (contracts.Recipe, bool) {
	return s.bundle.recipeByID(id)
}

// checkCraft runs craft's checks in their refusal order, at admission and
// again at completion.
func (s *State) checkCraft(actor *contracts.Entity, cmd contracts.ActionCommand) (contracts.Recipe, contracts.ActionReasonCode) {
	p := cmd.Action.CraftParams
	r, ok := s.recipe(p.RecipeID)
	if !ok || p.CollectLoadID != nil {
		return r, contracts.ActionReasonCodeUnknownTarget
	}
	if p.StationEntityID != nil || r.StationAssetID != nil {
		return r, contracts.ActionReasonCodeNotPermitted
	}
	// Missing inputs are named before a full inventory, whatever the outputs.
	for _, in := range sumByType(nil, 1, r.Inputs) {
		if itemCount(actor.Inventory, in.ItemType) < in.Quantity {
			return r, contracts.ActionReasonCodeInsufficientResources
		}
	}
	_, _, reason := s.planTransfer(actor, r.Inputs, r.Outputs)
	return r, reason
}

func admitCraft(s *State, actor *contracts.Entity, cmd contracts.ActionCommand) (int64, contracts.ActionReasonCode) {
	r, reason := s.checkCraft(actor, cmd)
	if reason != "" {
		return 0, reason
	}
	ms, reason := s.toolDuration(actor, contracts.ActionKindCraft, r.RecipeID, cmd.Action.CraftParams.ToolItemType, int64(r.DurationMillis))
	if reason != "" {
		return 0, contracts.ActionReasonCodeUnknownTarget
	}
	return ms, ""
}

func completeCraft(s *State, actor *contracts.Entity, cmd contracts.ActionCommand, out *StepOutput) contracts.ActionReasonCode {
	r, reason := s.checkCraft(actor, cmd)
	if reason != "" {
		return reason
	}
	changes, ok := s.transferItems(actor, r.Inputs, r.Outputs)
	if !ok {
		return contracts.ActionReasonCodeInventoryFull // unreachable: checkCraft planned this transfer
	}
	s.emitInventory(out, cmd, changes)
	return ""
}
