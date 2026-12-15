package world

import (
	"cmp"
	"slices"

	c "symbios/generated/go/contracts"
)

// visible already ranks pivots by squared distance and ID. Keep that
// order throughout, including when two distances display identically.
func (s *State) workshopView(actor *c.Entity, visible []c.ObservedEntity) c.WorkshopView {
	view := c.WorkshopView{
		LightPermille: s.workLight(actor),
		Recipes:       []c.RecipeOffer{}, Pickups: []c.ReadyPickup{},
		Tools: []c.Slug{}, Objects: []c.Slug{},
	}
	rules := s.bundle.manifest.Workshop
	// Publish only carried types, never the tool's catalog of possible
	// uses. One item can occupy several stacks.
	for _, tool := range rules.Tools {
		if itemCount(actor.Inventory, tool.ItemType) > 0 {
			view.Tools = append(view.Tools, tool.ItemType)
		}
	}
	slices.Sort(view.Tools)
	if _, ok := s.actionDefinition(c.ActionKindPlace); ok {
		for _, obj := range rules.Objects {
			if itemCount(actor.Inventory, obj.ItemType) == 0 {
				continue
			}
			// Placing the last capacity-granting object may overfill the pack.
			if _, _, why := s.planPlacementDebit(actor, obj.ItemType); why == "" {
				view.Objects = append(view.Objects, obj.ItemType)
			}
		}
		slices.Sort(view.Objects)
	}
	if _, ok := s.actionDefinition(c.ActionKindCraft); !ok {
		return view
	}

	// Admission uses the same reach, identity and reservation checks.
	stations := s.craftStations(actor, visible, "")
	idle := make(map[c.Slug][]c.EntityID)
	for _, v := range visible {
		e := stations[v.EntityID]
		if e == nil {
			continue
		}
		switch {
		case e.Job == nil:
			if len(idle[e.AssetID]) < maxActionTargets {
				idle[e.AssetID] = append(idle[e.AssetID], e.ID)
			}
		case e.Job.State == c.StationJobStateReady:
			if len(view.Pickups) == maxActionTargets {
				continue
			}
			p := c.CraftParams{RecipeID: e.Job.RecipeID, StationEntityID: &e.ID, CollectLoadID: &e.Job.LoadCommandID}
			// A full pack can prevent collection, but the paid pickup
			// remains recognizable at this station.
			if _, why := s.craftOfferAtLight(actor, p, stations, &view.LightPermille); why == "" || why == c.ActionReasonCodeInventoryFull {
				view.Pickups = append(view.Pickups, c.ReadyPickup{StationEntityID: e.ID, RecipeID: p.RecipeID, LoadCommandID: *p.CollectLoadID})
			}
		}
	}

	// The bundle limits the catalog to 128 distinct recipe IDs. A hand
	// recipe has an explicitly empty station list.
	for _, r := range s.bundle.manifest.Recipes {
		p := c.CraftParams{RecipeID: r.RecipeID, ToolItemType: r.ToolItemType}
		ids := []c.EntityID{}
		if r.StationAssetID != nil {
			ids = idle[*r.StationAssetID]
			if len(ids) == 0 {
				continue
			}
			// Each idle station in the group has the same capability.
			// Check tool, light and transfer once for this recipe.
			p.StationEntityID = &ids[0]
		}
		if _, why := s.craftOfferAtLight(actor, p, stations, &view.LightPermille); why != "" {
			continue
		}
		view.Recipes = append(view.Recipes, c.RecipeOffer{
			RecipeID: r.RecipeID, Inputs: slices.Clone(r.Inputs), Outputs: slices.Clone(r.Outputs),
			ToolItemType: copyPtr(r.ToolItemType), StationEntityIDs: slices.Clone(ids),
		})
	}
	slices.SortFunc(view.Recipes, func(a, b c.RecipeOffer) int { return cmp.Compare(a.RecipeID, b.RecipeID) })
	return view
}

// A target is a station for at least one visible offer or pickup.
// Several recipes may share a station. Preserve the observation order.
func (s *State) craftTargets(actor *c.Entity, view *c.WorkshopView, visible []c.ObservedEntity) []c.EntityID {
	ids := make(map[c.EntityID]bool)
	for _, offer := range view.Recipes {
		for _, id := range offer.StationEntityIDs {
			ids[id] = true
		}
	}
	for _, pickup := range view.Pickups {
		// Only capacity can still block an observed pickup. Recheck
		// the whole credit without requiring the original inputs.
		recipe, _ := s.recipe(pickup.RecipeID)
		if _, _, why := s.planTransfer(actor, nil, recipe.Outputs); why == "" {
			ids[pickup.StationEntityID] = true
		}
	}
	out := []c.EntityID{}
	for _, v := range visible {
		if ids[v.EntityID] {
			out = append(out, v.EntityID)
			if len(out) == maxActionTargets {
				break
			}
		}
	}
	return out
}

// Bare hands suffice unless the compiled group requires a retained tool.
// A group can allow more than one explicit selection.
func (s *State) hasHarvestTool(actor *c.Entity, kind c.ActionKind, target c.Slug) bool {
	group := s.bundle.workshop.toolGroups[toolTarget{kind, target}]
	return !group.required || actor.Inventory != nil && slices.ContainsFunc(actor.Inventory.Items, func(it c.ItemStack) bool {
		return it.Quantity > 0 && group.divisors[it.ItemType] > 0
	})
}
