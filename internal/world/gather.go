package world

import (
	"slices"

	c "symbios/generated/go/contracts"
)

func (s *State) gatherOwner(g *c.GatherParams) (harvestOwner, c.ActionReasonCode) {
	var o harvestOwner
	if (g.SceneryID == nil) == (g.TargetEntityID == nil) {
		return o, c.ActionReasonCodeInvalidParams
	}
	if g.SceneryID != nil {
		sc, why := s.sceneryOwner(*g.SceneryID)
		if why != "" {
			return o, why
		}
		if sc.plant == nil && s.bundle.sceneryKind(sc.prop).Gather == nil {
			return o, c.ActionReasonCodeNotGatherable
		}
		return sc, ""
	}
	e := s.Entity(*g.TargetEntityID)
	if e == nil {
		return o, c.ActionReasonCodeUnknownTarget
	}
	if !slices.Contains(e.Affordances, c.ActionKindGather) {
		return o, c.ActionReasonCodeNotGatherable
	}
	o.prop, o.pivot = -1, e.Transform.Position
	switch e.Kind {
	case c.EntityKindFlora:
		p, ok := s.plant(c.PlantKey(e.ID))
		if !ok {
			return o, c.ActionReasonCodeUnknownTarget
		}
		o.plant = p
		o.box = s.plantBox(p, s.bundle.species[p.Species].stages[p.Stage])
	case c.EntityKindResourceNode:
		box, err := s.bundle.entityBox(*e)
		if err != nil {
			return o, c.ActionReasonCodeUnknownTarget
		}
		o.node, o.box = e, box
	default:
		return o, c.ActionReasonCodeNotGatherable
	}
	return o, ""
}

// gatherDurations checks what could have been admitted, independent of
// current stock, growth stage and reach. Only a vanished owner leaves the
// cursor unverifiable. A known owner with no matching offer has no valid cost.
func (s *State) gatherDurations(p c.GatherParams) ([]c.Tick, bool) {
	o, why := s.gatherOwner(&p)
	if why == c.ActionReasonCodeUnknownTarget || why == c.ActionReasonCodeAlreadyCleared {
		return nil, false
	}
	if why != "" {
		return nil, true
	}
	matches := func(item c.Slug) bool { return p.ItemType == nil || *p.ItemType == item }
	var millis int64
	switch {
	case o.plant != nil:
		// Like gatherOffer, require a unique selection across the whole
		// species. Withered stems can never be gathered, even if stocked.
		for _, y := range s.bundle.species[o.plant.Species].Yields {
			if y.Mode != c.PlantYieldModeGather || !matches(y.ItemType) {
				continue
			}
			if millis != 0 || slices.Equal(y.Stages, []c.GrowthStage{c.GrowthStageWithered}) {
				return nil, true
			}
			millis = y.DurationMs
		}
	case o.node != nil:
		item := o.node.Resource.ResourceType
		if matches(item) {
			millis = s.bundle.supplies[item].DurationMillis
		}
	default:
		g := s.bundle.sceneryKind(o.prop).Gather
		if matches(g.Yields[0].ItemType) {
			millis = int64(g.DurationMillis)
		}
	}
	if millis == 0 {
		return nil, true
	}
	return []c.Tick{s.ticksFor(millis)}, true
}

func gatherTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	o, why := s.gatherOwner(cmd.Action.GatherParams)
	if why != "" {
		return nil
	}
	return &o.pivot
}

func (o harvestOwner) gatherOffer(s *State, item c.Slug, limit int64) (c.ItemStack, int64, c.ActionReasonCode) {
	if p := o.plant; p != nil {
		return p.gatherOffer(s.bundle.species[p.Species], item, limit)
	}
	if o.node != nil {
		return s.resourceOffer(o.node.ID, item, limit)
	}
	g := s.bundle.sceneryKind(o.prop).Gather
	if item != "" && item != g.Yields[0].ItemType {
		return c.ItemStack{}, 0, c.ActionReasonCodeNotGatherable
	}
	if s.gathersLeft(o.prop) == 0 {
		return c.ItemStack{}, 0, c.ActionReasonCodeDepleted
	}
	return g.Yields[0], int64(g.DurationMillis), ""
}

type gatherPlan struct {
	owner    harvestOwner
	stock    c.ItemStack
	duration int64
	items    []c.ItemStack
	changes  []c.InventoryChangedEvent
}

// Requote at admission, start and commit. A refill or a competitor can
// change the offered quantity, never the duration paid for the operation.
func (a activeAction) checkGather(s *State, actor *c.Entity, cmd c.ActionCommand) (gatherPlan, c.ActionReasonCode) {
	var plan gatherPlan
	g := cmd.Action.GatherParams
	o, why := s.gatherOwner(g)
	if why != "" {
		return plan, why
	}
	if why = s.checkHarvestReach(actor.Transform.Position, c.ActionKindGather, o); why != "" {
		return plan, why
	}
	var item c.Slug
	if g.ItemType != nil {
		item = *g.ItemType
	}
	var limit int64
	if g.MaxQuantity != nil {
		limit = *g.MaxQuantity
		if limit < 1 || limit > 100 {
			return plan, c.ActionReasonCodeInvalidParams
		}
	}
	plan.owner = o
	plan.stock, plan.duration, why = o.gatherOffer(s, item, limit)
	if why != "" {
		return plan, why
	}
	if a.DoneAt != 0 && a.DoneAt-a.AcceptedAt != s.ticksFor(plan.duration) {
		return plan, c.ActionReasonCodePreconditionFailed
	}
	plan.items, plan.changes, why = s.planTransfer(actor, nil, []c.ItemStack{plan.stock})
	return plan, why
}

func (a activeAction) admitGather(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	plan, why := a.checkGather(s, actor, cmd)
	return plan.duration, why
}

func (a activeAction) completeGather(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	plan, why := a.checkGather(s, actor, cmd)
	if why != "" {
		return why
	}
	o, stock := plan.owner, plan.stock
	switch {
	case o.plant != nil:
		before := s.projectPlant(o.plant)
		if _, err := s.gatherPlant(before.OwnerID, stock.ItemType, stock.Quantity); err != nil {
			out.Err = err
			return c.ActionReasonCodeInternalError
		}
		p, _ := s.plant(before.OwnerID)
		if after := s.projectPlant(p); !samePublicPlant(before, after) {
			e := s.blocksChanged(c.BlockChangeCauseGather, nil, nil)
			e.Plants = newPlantPart()
			e.Plants.Upserts = append(e.Plants.Upserts, after)
			emitBlocksChanged(out, cmd, e)
		}
	case o.node != nil:
		node := o.node
		node.Resource.Quantity -= stock.Quantity
		out.Emit(EventDraft{
			ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{node.ID}, CorrelationID: new(c.CorrelationID(cmd.CommandID)),
			Payload: c.WorldEventPayload{ResourceChangedEvent: &c.ResourceChangedEvent{
				EntityID: node.ID, ResourceType: stock.ItemType, Delta: -stock.Quantity, QuantityAfter: node.Resource.Quantity,
			}},
		})
	default:
		st := s.sceneryOf(o.prop)
		st.GathersLeft = new(s.gathersLeft(o.prop) - 1)
		s.setScenery(o.prop, st)
		emitBlocksChanged(out, cmd, s.blocksChanged(c.BlockChangeCauseGather, nil, []c.SceneryChange{s.sceneryChange(o.prop)}))
	}
	s.commitInventory(actor, plan.items)
	s.emitInventory(out, cmd, plan.changes)
	return ""
}
