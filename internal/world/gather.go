package world

import (
	"slices"

	c "symbios/generated/go/contracts"
)

func supportsGatherTargets(kind c.ActionTargetKind) bool {
	return kind == c.ActionTargetKindEntityOrScenery || kind == c.ActionTargetKindEntitySceneryOrSource
}

func (s *State) gatherOwner(g *c.GatherParams) (harvestOwner, c.ActionReasonCode) {
	var o harvestOwner
	if (g.SceneryID == nil) == (g.TargetEntityID == nil) {
		return o, c.ActionReasonCodeInvalidParams
	}
	if g.SceneryID != nil {
		sc, why := s.sceneryOwner(*g.SceneryID)
		if why != "" {
			return sc, why
		}
		if sc.plant == nil && s.bundle.sceneryKind(sc.prop).Gather == nil {
			return sc, c.ActionReasonCodeNotGatherable
		}
		return sc, ""
	}
	e := s.Entity(*g.TargetEntityID)
	if e == nil {
		return o, c.ActionReasonCodeUnknownTarget
	}
	// Even an owner that is not gatherable keeps its pivot and box, so the
	// caller can check sight and reach before reporting its kind.
	o.prop, o.pivot = -1, e.Transform.Position
	at := cellFrom(s.volume.Spec(), o.pivot)
	o.box = blockBox{min: at, max: at}
	gatherable := slices.Contains(e.Affordances, c.ActionKindGather)
	switch e.Kind {
	case c.EntityKindFlora:
		p, ok := s.plant(c.PlantKey(e.ID))
		if !ok {
			return o, c.ActionReasonCodeUnknownTarget
		}
		o.plant = p
		o.box = s.plantBox(p, s.bundle.species[p.Species].stages[p.Stage])
	case c.EntityKindResourceNode, c.EntityKindAnimal:
		box, err := s.bundle.entityBox(*e)
		if err != nil {
			return o, c.ActionReasonCodeUnknownTarget
		}
		o.node, o.box = e, box
	default:
		if box, err := s.bundle.entityBox(*e); err == nil {
			o.box = box
		}
		gatherable = false
	}
	if !gatherable {
		o.node, o.plant = nil, nil
		return o, c.ActionReasonCodeNotGatherable
	}
	return o, ""
}

func gatherTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	if src := cmd.Action.GatherParams.Source; src != nil {
		pos := blockCentreOf(s.volume.Spec(), src.Cell)
		return &pos
	}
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

// gatherItem names the product a request selects. An omitted product is
// the owner's single product the actor could ever take with the tools it
// carries. Counting the whole species profile, never current stock or
// stage, keeps a lost fruit from turning the request into a sap tap.
// Products behind a missing tool never count, so a refusal cannot reveal
// them.
func (s *State) gatherItem(actor *c.Entity, o harvestOwner, g *c.GatherParams) (c.Slug, c.ActionReasonCode) {
	if g.ItemType != nil {
		return *g.ItemType, ""
	}
	switch {
	case o.node != nil:
		return o.node.Resource.ResourceType, ""
	case o.plant == nil:
		return s.bundle.sceneryKind(o.prop).Gather.Yields[0].ItemType, ""
	}
	var item c.Slug
	for _, y := range s.bundle.species[o.plant.Species].Yields {
		if y.Mode != c.PlantYieldModeGather || !s.hasHarvestTool(actor, c.ActionKindGather, y.ItemType) {
			continue
		}
		if item != "" {
			return "", c.ActionReasonCodeInvalidParams
		}
		item = y.ItemType
	}
	if item == "" {
		return "", c.ActionReasonCodeNotGatherable
	}
	return item, ""
}

// Only a fresh explicit selection must appear among the plant's capped
// offers. A product lost after admission can still report depletion.
// Products stay recognizable even when the pack has no room for them.
func (s *State) visibleGatherProduct(actor *c.Entity, owner harvestOwner, g *c.GatherParams, item c.Slug) bool {
	if !s.hasHarvestTool(actor, c.ActionKindGather, item) {
		return false
	}
	offers := func(products []c.PlantProduct) bool {
		return slices.ContainsFunc(products, func(p c.PlantProduct) bool { return p.ItemType == item })
	}
	if g.TargetEntityID != nil {
		return slices.ContainsFunc(s.visibleEntities(*actor), func(v c.ObservedEntity) bool {
			return v.EntityID == *g.TargetEntityID && (owner.node != nil || offers(v.Products))
		})
	}
	scenery, _ := s.observedScenery(actor)
	return slices.ContainsFunc(scenery, func(sc c.ObservedScenery) bool {
		return sc.ID == *g.SceneryID && (owner.plant == nil || offers(sc.Products))
	})
}

type gatherPlan struct {
	source   bodySlot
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
	if g.Source != nil {
		if !s.bundle.drawParams(g) {
			return plan, c.ActionReasonCodeInvalidParams
		}
		slot, why := s.checkDraw(actor, *g.Source, c.ActionKindGather)
		if why != "" {
			return plan, why
		}
		plan.source, plan.duration = slot, drawMillis
		plan.items, plan.changes, why = s.planWaterCredit(actor)
		return plan, why
	}
	if a.DoneAt == 0 && s.hiddenPlacement(actor, g.TargetEntityID) {
		return plan, c.ActionReasonCodeUnknownTarget
	}
	o, why := s.gatherOwner(g)
	// Sight and reach come before the kind, so a hidden owner that cannot
	// be gathered refuses like an unknown ID.
	var kind c.ActionReasonCode
	if why == c.ActionReasonCodeNotGatherable {
		kind, why = why, ""
	}
	if why != "" {
		return plan, s.sceneryRefusal(actor.Transform.Position, o, why)
	}
	if why = s.checkHarvestReach(actor.Transform.Position, c.ActionKindGather, o); why != "" {
		return plan, why
	}
	if kind != "" {
		return plan, kind
	}
	// Admission resolves an omitted product and checks the tool and sight
	// before any stock. Later steps keep the product pinned at admission.
	var item c.Slug
	switch {
	case a.DoneAt == 0:
		if item, why = s.gatherItem(actor, o, g); why != "" {
			return plan, why
		}
		if !s.visibleGatherProduct(actor, o, g, item) {
			return plan, c.ActionReasonCodeNotGatherable
		}
	case g.ItemType != nil:
		item = *g.ItemType
	default:
		item = a.Harvest.Target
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
	plan.items, plan.changes, why = s.planTransfer(actor, nil, []c.ItemStack{plan.stock})
	return plan, why
}

func (a activeAction) admitGather(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	plan, why := a.checkGather(s, actor, cmd)
	if why != "" {
		return 0, why
	}
	if plan.source != 0 {
		return plan.duration, ""
	}
	return a.harvestDuration(s, actor, cmd, plan.owner, plan.stock.ItemType, plan.duration)
}

func (a activeAction) completeGather(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	plan, why := a.checkGather(s, actor, cmd)
	if why != "" {
		return why
	}
	o, stock := plan.owner, plan.stock
	switch {
	case plan.source != 0:
		s.drawLitre(plan.source, cmd, out)
	case o.plant != nil:
		if why := s.takeProduct(o.plant.ID, stock, c.BlockChangeCauseGather, cmd, out); why != "" {
			return why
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
