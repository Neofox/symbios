package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// The command book owns the selection. Never infer a tool from inventory or
// use the creature's display attachment as authority for an action.
func selectedTool(p c.ActionParams) *c.Slug {
	switch {
	case p.DigParams != nil:
		return p.DigParams.ToolItemType
	case p.GatherParams != nil:
		return p.GatherParams.ToolItemType
	case p.ClearParams != nil:
		return p.ClearParams.ToolItemType
	case p.CraftParams != nil:
		return p.CraftParams.ToolItemType
	}
	return nil
}

// inHand is what the creature holds while it acts: its tool, instrument or rod.
func inHand(p c.ActionParams) *c.Slug {
	switch {
	case p.PlayParams != nil:
		return &p.PlayParams.ItemType
	case p.FishParams != nil:
		return &p.FishParams.ItemType
	case p.BreakIceParams != nil:
		return &p.BreakIceParams.ItemType
	case p.HandleAnimalParams != nil:
		return p.HandleAnimalParams.ItemType
	}
	return selectedTool(p)
}

// objectTarget is the placed object that an action names.
func objectTarget(p c.ActionParams) *c.EntityID {
	switch {
	case p.PutInParams != nil:
		return &p.PutInParams.TargetEntityID
	case p.TakeOutParams != nil:
		return &p.TakeOutParams.TargetEntityID
	case p.PickUpParams != nil:
		return &p.PickUpParams.TargetEntityID
	case p.InscribeParams != nil:
		return &p.InscribeParams.TargetEntityID
	case p.PostLetterParams != nil:
		return &p.PostLetterParams.TargetEntityID
	}
	return nil
}

func (s *State) toolDuration(actor *c.Entity, kind c.ActionKind, target c.Slug, tool *c.Slug, baseMS int64) (int64, c.ActionReasonCode) {
	ms := s.bundle.toolMillis(kind, target, tool, baseMS)
	if ms == 0 || tool != nil && itemCount(actor.Inventory, *tool) == 0 {
		return 0, c.ActionReasonCodePreconditionFailed
	}
	return ms, ""
}

// Zero means this selection cannot perform the work. Restore checks the same
// rule without depending on the actor still carrying the tool.
func (b *Bundle) toolMillis(kind c.ActionKind, target c.Slug, tool *c.Slug, baseMS int64) int64 {
	group := b.workshop.toolGroups[toolTarget{kind, target}]
	if baseMS <= 0 || tool == nil && group.required {
		return 0
	}
	if tool == nil {
		return baseMS
	}
	divisor := group.divisors[*tool]
	if divisor == 0 {
		return 0
	}
	return 1 + (baseMS-1)/divisor
}

// Harvest costs can outlive their owner. Target is the resolved product for
// gather, the species or static kind for clear. Species distinguishes a
// retired plant from another source offering the same product.
type harvestTiming struct {
	Target     c.Slug `json:"target"`
	BaseMillis int64  `json:"baseMillis"`
	Species    c.Slug `json:"species,omitzero"`
}

func needsHarvestTiming(p c.ActionParams) bool {
	return p.ClearParams != nil || p.GatherParams != nil && p.GatherParams.Source == nil
}

func (a activeAction) harvestDuration(s *State, actor *c.Entity, cmd c.ActionCommand, owner harvestOwner, target c.Slug, base int64) (int64, c.ActionReasonCode) {
	cost := harvestTiming{Target: target, BaseMillis: base}
	if owner.plant != nil {
		cost.Species = owner.plant.Species
	}
	if a.DoneAt == 0 {
		*a.Harvest = cost
	} else if *a.Harvest != cost {
		return 0, c.ActionReasonCodePreconditionFailed
	}
	return s.toolDuration(actor, a.Kind, target, selectedTool(cmd.Action), base)
}

// validateTiming reconstructs a legal price from immutable rules and the
// admission pins only. Stock, stage, sight and reach can all have changed
// before a checkpoint. The next action check deals with those changes.
func (s *State) validateTiming(a activeAction, cmd c.ActionCommand) error {
	p, b := cmd.Action, s.bundle
	marker := p.DrinkParams != nil && p.DrinkParams.TargetEntityID != nil
	if (a.Drink != nil) != marker || marker && !b.inVolume(a.Drink.Cell) {
		return fmt.Errorf("world: invalid drink source for %s", a.CommandID)
	}
	if marker {
		if e := s.Entity(*p.DrinkParams.TargetEntityID); e != nil && (e.Kind != c.EntityKindWater || !sameSelection(e.WaterBodyID, &a.Drink.BodyID)) {
			return fmt.Errorf("world: inconsistent water marker for %s", a.CommandID)
		}
	}
	harvest := needsHarvestTiming(p)
	if (a.Harvest != nil) != harvest || (a.DigMaterial != nil) != (p.DigParams != nil) || (a.Move != nil) != (p.MoveToParams != nil) {
		return fmt.Errorf("world: invalid action cursor for %s", a.CommandID)
	}
	var target c.Slug
	var base int64
	switch a.Kind {
	case c.ActionKindInspect, c.ActionKindEat, c.ActionKindDrink, c.ActionKindRest, c.ActionKindSleep, c.ActionKindWait:
		base = b.personalMillis(p)
	case c.ActionKindMoveTo:
		return nil // restoreMove verifies the timeout and route.
	case c.ActionKindDig:
		i := int(*a.DigMaterial)
		if mats := b.manifest.Blocks.Materials; i < len(mats) && mats[i].Diggable {
			target, base = c.Slug(mats[i].Slug), int64(*mats[i].DigMillis)
		}
	case c.ActionKindPlant, c.ActionKindWater:
		if b.gardenBinding(p) {
			base = gardenMillis
		}
	case c.ActionKindPlace:
		if _, _, why := b.placementShape(*p.PlaceParams); why == "" {
			base = placeMillis
		}
	case c.ActionKindBuildBlock:
		if i, ok := materialForItem(b.manifest.Blocks, p.BuildBlockParams.ItemType); ok {
			base = int64(*b.manifest.Blocks.Materials[i].DigMillis)
		}
	case c.ActionKindPickUp:
		base = pickUpMillis
	case c.ActionKindInscribe:
		base = workMillis(p.InscribeParams.Work)
	case c.ActionKindPlay:
		if b.instrument(p.PlayParams.ItemType) {
			base = tuneMillis(p.PlayParams.Tune)
		}
	case c.ActionKindFish:
		if b.rod(p.FishParams.ItemType) && b.inVolume(p.FishParams.Source.Cell) {
			base = b.manifest.Workshop.Fishing.CastMillis
		}
	case c.ActionKindPutIn, c.ActionKindTakeOut:
		base = storeMillis
	case c.ActionKindHandleAnimal:
		base = map[c.AnimalHandling]int64{c.AnimalHandlingCall: callMillis, c.AnimalHandlingFeed: feedMillis, c.AnimalHandlingStroke: strokeMillis, c.AnimalHandlingThrow: throwMillis, c.AnimalHandlingName: nameMillis}[p.HandleAnimalParams.How]
	case c.ActionKindBreakIce:
		if b.inVolume(p.BreakIceParams.Source.Cell) {
			base = b.iceMillis(p.BreakIceParams.ItemType)
		}
	case c.ActionKindPostLetter:
		base = letterPostMillis(p.PostLetterParams.Words)
	case c.ActionKindGather, c.ActionKindClear:
		if p.GatherParams != nil && b.drawParams(p.GatherParams) {
			base = drawMillis
		} else if harvest && s.validHarvestTiming(*a.Harvest, p) {
			target, base = a.Harvest.Target, a.Harvest.BaseMillis
		}
	case c.ActionKindCraft:
		params := p.CraftParams
		if r, ok := s.craftBinding(*params, a.AcceptedAt); ok {
			if params.CollectLoadID != nil {
				base = processingCollectMillis // independent of the original work and tool
			} else {
				target, base = r.RecipeID, int64(r.DurationMillis)
			}
		}
	}
	ms := b.toolMillis(a.Kind, target, selectedTool(p), base)
	if ms == 0 || a.DoneAt-a.AcceptedAt != s.ticksFor(ms) {
		return fmt.Errorf("world: invalid %s duration for %s", a.Kind, a.CommandID)
	}
	return nil
}

func (s *State) validHarvestTiming(cost harvestTiming, p c.ActionParams) bool {
	g, b := p.GatherParams, s.bundle
	var scenery c.SceneryID
	switch {
	case g == nil:
		scenery = p.ClearParams.SceneryID
	case g.ItemType != nil && *g.ItemType != cost.Target:
		return false
	case g.SceneryID != nil:
		scenery = *g.SceneryID
	case g.TargetEntityID != nil:
		id := *g.TargetEntityID
		e := s.Entity(id)
		founder := s.bundle.founders[c.PlantKey(id)]
		if founder == nil {
			return cost.Species == "" && s.bundle.supplies[cost.Target].DurationMillis == cost.BaseMillis &&
				(e == nil || holdsResource(e) && e.Resource.ResourceType == cost.Target)
		}
		if founder.Species != cost.Species || e != nil && e.Kind != c.EntityKindFlora {
			return false
		}
	default:
		return false
	}
	if scenery != "" {
		if i, exported := s.bundle.propIndex(scenery); exported {
			kind := s.bundle.sceneryKind(i)
			if kind.Species == nil {
				if cost.Species != "" {
					return false
				}
				if g != nil {
					return kind.Gather != nil && kind.Gather.Yields[0].ItemType == cost.Target && int64(kind.Gather.DurationMillis) == cost.BaseMillis
				}
				return kind.Clear != nil && kind.Kind == cost.Target && int64(kind.Clear.DurationMillis) == cost.BaseMillis
			}
			if *kind.Species != cost.Species {
				return false
			}
		} else if n := sceneryOrdinal(scenery); n < s.bundle.firstPlantOrdinal() || n >= s.plants.NextOrdinal {
			return false
		} else if plant, ok := s.plant(c.PlantKey(scenery)); ok && plant.Species != cost.Species {
			return false
		}
	}
	sp := s.bundle.species[cost.Species]
	if sp == nil {
		return false
	}
	if g == nil {
		// The longest component of the structural stock present at admission
		// sets the price. A change of stage can remove that component.
		return cost.Target == sp.Slug && slices.ContainsFunc(sp.Yields, func(y c.PlantYield) bool {
			n, ms := structuralStock(&y, y.Quantity)
			return n > 0 && ms == cost.BaseMillis
		})
	}
	// An omitted selection must have been unambiguous across all stages.
	// Only a product behind a required tool can have been left out of it.
	for _, y := range sp.Yields {
		if g.ItemType == nil && y.Mode == c.PlantYieldModeGather && y.ItemType != cost.Target &&
			!b.workshop.toolGroups[toolTarget{c.ActionKindGather, y.ItemType}].required {
			return false
		}
	}
	y := sp.yields[cost.Target]
	return y != nil && y.Mode == c.PlantYieldModeGather && y.DurationMs == cost.BaseMillis &&
		!slices.Equal(y.Stages, []c.GrowthStage{c.GrowthStageWithered})
}
