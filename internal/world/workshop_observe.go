package world

import (
	"cmp"
	"slices"

	c "symbios/generated/go/contracts"
)

// visible already ranks pivots by squared distance and ID. Keep that
// order throughout, including when two distances display identically.
// The bool reports a hand recipe the actor can start now.
func (s *State) workshopView(actor *c.Entity, visible []c.ObservedEntity) (c.WorkshopView, []c.EntityID, bool) {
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
		count := s.stationCount()
		for _, obj := range rules.Objects {
			if itemCount(actor.Inventory, obj.ItemType) == 0 || !s.roomForObject(obj.ItemType, count) {
				continue
			}
			// Placing the last capacity-granting object may overfill the pack.
			if _, _, why := s.planDebitOne(actor, obj.ItemType); why == "" {
				view.Objects = append(view.Objects, obj.ItemType)
			}
		}
		slices.Sort(view.Objects)
	}
	if _, ok := s.actionDefinition(c.ActionKindCraft); !ok {
		return view, nil, false
	}

	// Admission uses the same reach, identity and reservation checks.
	stations := s.craftStations(actor, visible, "")
	usable := make(map[c.EntityID]bool)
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
			if _, why := s.craftOffer(actor, p, stations, &view.LightPermille); why == "" || why == c.ActionReasonCodeInventoryFull {
				usable[e.ID] = why == ""
				view.Pickups = append(view.Pickups, c.ReadyPickup{StationEntityID: e.ID, RecipeID: p.RecipeID, LoadCommandID: *p.CollectLoadID})
			}
		}
	}

	// The bundle limits the catalog to maxRecipes distinct recipe IDs. A hand
	// recipe has an explicitly empty station list.
	hand := false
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
		// A full pack blocks the transfer without hiding the recipe, as
		// for a paid pickup. Its stations are not usable targets.
		_, why := s.craftOffer(actor, p, stations, &view.LightPermille)
		if why != "" && why != c.ActionReasonCodeInventoryFull {
			continue
		}
		if why == "" {
			for _, id := range ids {
				usable[id] = true
			}
			hand = hand || r.StationAssetID == nil
		}
		view.Recipes = append(view.Recipes, c.RecipeOffer{
			RecipeID: r.RecipeID, Inputs: slices.Clone(r.Inputs), Outputs: slices.Clone(r.Outputs),
			ToolItemType: copyPtr(r.ToolItemType), StationEntityIDs: slices.Clone(ids),
		})
	}
	slices.SortFunc(view.Recipes, func(a, b c.RecipeOffer) int { return cmp.Compare(a.RecipeID, b.RecipeID) })

	// Several recipes may share a station. Publish each usable target
	// once in the original distance order, excluding blocked pickups.
	out := []c.EntityID{}
	for _, v := range visible {
		if usable[v.EntityID] {
			out = append(out, v.EntityID)
			if len(out) == maxActionTargets {
				break
			}
		}
	}
	return view, out, hand
}

// Bare hands suffice unless the compiled group requires a retained tool.
// A group can allow more than one explicit selection.
func (s *State) hasHarvestTool(actor *c.Entity, kind c.ActionKind, target c.Slug) bool {
	group := s.bundle.workshop.toolGroups[toolTarget{kind, target}]
	return !group.required || actor.Inventory != nil && slices.ContainsFunc(actor.Inventory.Items, func(it c.ItemStack) bool {
		return it.Quantity > 0 && group.divisors[it.ItemType] > 0
	})
}
