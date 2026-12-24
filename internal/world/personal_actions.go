package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

func isPersonal(kind c.ActionKind) bool {
	switch kind {
	case c.ActionKindInspect, c.ActionKindEat, c.ActionKindDrink, c.ActionKindRest, c.ActionKindSleep, c.ActionKindWait:
		return true
	}
	return false
}

func personalTargetID(p c.ActionParams) *c.EntityID {
	switch {
	case p.InspectParams != nil:
		return &p.InspectParams.TargetEntityID
	case p.EatParams != nil:
		return p.EatParams.TargetEntityID
	case p.DrinkParams != nil:
		return p.DrinkParams.TargetEntityID
	case p.RestParams != nil:
		return p.RestParams.TargetEntityID
	case p.SleepParams != nil:
		return p.SleepParams.TargetEntityID
	}
	return nil
}

// The clock and immutable selections also price an action during restore.
// The bank, pack and visible set may have changed since admission.
func (b *Bundle) personalMillis(p c.ActionParams) int64 {
	switch {
	case p.InspectParams != nil:
		return 1000
	case p.EatParams != nil:
		// Any known item may be tried. The body answers when the try ends.
		e := p.EatParams
		chosen := 0
		for _, set := range []bool{e.ItemType != nil, e.TargetEntityID != nil, e.SceneryID != nil} {
			if set {
				chosen++
			}
		}
		if chosen != 1 || !b.personalAdmits(c.ActionKindEat, e.ItemType == nil) {
			return 0
		}
		if e.ItemType != nil && !b.knownItem(*e.ItemType) {
			return 0
		}
		return 2000
	case p.DrinkParams != nil:
		d := p.DrinkParams
		if !b.personalAdmits(c.ActionKindDrink, d.TargetEntityID != nil) {
			return 0
		}
		if d.TargetEntityID != nil {
			if d.ItemType != nil || d.Source != nil {
				return 0
			}
		} else {
			if (d.ItemType == nil) == (d.Source == nil) {
				return 0
			}
			if d.ItemType != nil && !b.knownItem(*d.ItemType) {
				return 0
			}
			if d.Source != nil && !b.inVolume(d.Source.Cell) {
				return 0
			}
		}
		return drawMillis
	case p.RestParams != nil:
		r := p.RestParams
		if r.DurationMillis >= 1000 && r.DurationMillis <= 3600000 && b.personalAdmits(c.ActionKindRest, r.TargetEntityID != nil) {
			return r.DurationMillis
		}
	case p.SleepParams != nil:
		if !b.personalAdmits(c.ActionKindSleep, p.SleepParams.TargetEntityID != nil) {
			return 0
		}
		ms := p.SleepParams.MaxDurationMillis
		if ms == nil {
			return 3600000
		}
		if *ms >= 60000 && *ms <= 43200000 {
			return *ms
		}
	case p.WaitParams != nil:
		ms := p.WaitParams.DurationMillis
		if ms >= 100 && ms <= 600000 {
			return ms
		}
	}
	return 0
}

// personalAdmits reports whether kind's definition admits a named entity,
// or else a carried item or a source.
func (b *Bundle) personalAdmits(kind c.ActionKind, entity bool) bool {
	def, _ := b.manifestDefinition(kind)
	switch kind {
	case c.ActionKindEat:
		return def.Target == c.ActionTargetKindEntityOrItem || entity && def.Target == c.ActionTargetKindEntity
	case c.ActionKindDrink:
		return def.Target == c.ActionTargetKindEntityItemOrSource || entity && def.Target == c.ActionTargetKindEntity
	case c.ActionKindRest, c.ActionKindSleep:
		switch def.Target {
		case c.ActionTargetKindOptionalEntity:
			return true
		case c.ActionTargetKindEntity:
			return entity
		case c.ActionTargetKindNone:
			return !entity
		}
		return false
	}
	return true
}

func (b *Bundle) inVolume(pos c.BlockPos) bool {
	at := cellOf(pos)
	return b.start.Inside(at.X, at.Y, at.Z)
}

func (b *Bundle) knownItem(item c.Slug) bool {
	_, ok := b.itemRule(item)
	return ok
}

func (b *Bundle) serving(kind c.ActionKind, item c.Slug) bool {
	rule, ok := b.itemRule(item)
	if !ok {
		return false
	}
	if kind == c.ActionKindEat {
		return rule.Edible
	}
	return kind == c.ActionKindDrink && (item == waterItem || rule.Drinkable != nil && *rule.Drinkable)
}

// The caller supplies a visible entity from the capped list. As for work
// at a station, measure reach to the nearest point of its rotated box.
func (s *State) personalEntity(actor *c.Entity, visible c.ObservedEntity, kind c.ActionKind) c.ActionReasonCode {
	if !slices.Contains(visible.Affordances, kind) {
		return c.ActionReasonCodeUnknownTarget
	}
	e := s.Entity(visible.EntityID)
	if kind == c.ActionKindRest || kind == c.ActionKindSleep {
		if (e.Kind != c.EntityKindFurniture && e.Kind != c.EntityKindStructure && e.Kind != c.EntityKindProp) ||
			e.Construction != nil && e.Construction.State != c.ConstructionStateComplete {
			return c.ActionReasonCodeUnknownTarget
		}
	}
	box, err := s.bundle.entityBox(*e)
	if p, ok := s.plant(c.PlantKey(e.ID)); ok {
		box, err = s.plantBox(p, s.bundle.species[p.Species].stages[p.Stage]), nil
	}
	if err != nil || !s.inHarvestReach(actor.Transform.Position, kind, box) {
		return c.ActionReasonCodeTargetOutOfRange
	}
	// The world's own list of meals. It is a hint for scripts: a mind's view
	// leaves it out, and admission takes any try (tryEntity).
	if kind == c.ActionKindEat {
		item := s.bundle.edibleProduct(e.ID)
		p, ok := s.plant(c.PlantKey(e.ID))
		if !ok || item == "" || e.Kind != c.EntityKindFlora {
			return c.ActionReasonCodeUnknownTarget
		}
		_, _, why := p.gatherOffer(s.bundle.species[p.Species], item, 1)
		return why
	}
	return ""
}

// tryEntity admits a bite of anything the creature sees and reaches.
func (s *State) tryEntity(actor *c.Entity, visible c.ObservedEntity) c.ActionReasonCode {
	e := s.Entity(visible.EntityID)
	box, err := s.bundle.entityBox(*e)
	if p, ok := s.plant(c.PlantKey(e.ID)); ok {
		box, err = s.plantBox(p, s.bundle.species[p.Species].stages[p.Stage]), nil
	}
	if err != nil || !s.inHarvestReach(actor.Transform.Position, c.ActionKindEat, box) {
		return c.ActionReasonCodeTargetOutOfRange
	}
	return ""
}

// tryScenery is tryEntity for wild scenery, by the rules of gathering it.
func (s *State) tryScenery(actor *c.Entity, id c.SceneryID) c.ActionReasonCode {
	from := actor.Transform.Position
	o, why := s.sceneryOwner(id)
	if why != "" {
		return s.sceneryRefusal(from, o, why)
	}
	return s.checkHarvestReach(from, c.ActionKindEat, o)
}

// bite eats one serving straight from a plant. Anything without a ripe
// serving, a stone as much as a bush without berries, is not food.
func (s *State) bite(actor *c.Entity, id c.PlantKey, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	p, ok := s.plant(id)
	if !ok {
		return c.ActionReasonCodeNotFood
	}
	sp := s.bundle.species[p.Species]
	item := s.bundle.mealOf(sp)
	if item == "" {
		return c.ActionReasonCodeNotFood
	}
	if _, _, why := p.gatherOffer(sp, item, 1); why != "" {
		return c.ActionReasonCodeNotFood
	}
	why := s.takeProduct(id, c.ItemStack{ItemType: item, Quantity: 1}, c.BlockChangeCauseEat, cmd, out)
	if why == "" {
		s.fed(actor.Creature, item, false)
	}
	return why
}

func (s *State) planServing(actor *c.Entity, kind c.ActionKind, item c.Slug) ([]c.ItemStack, []c.InventoryChangedEvent, c.ActionReasonCode) {
	if !s.bundle.serving(kind, item) || item == waterItem && !s.fields.fitsConsumption(1000) {
		return nil, nil, c.ActionReasonCodePreconditionFailed
	}
	return s.planDebitOne(actor, item)
}

func (a activeAction) admitPersonal(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	p := cmd.Action
	kind := c.ActionKind(p.Kind())
	// A guessed slug must not disclose an undiscovered food or drink.
	// Check possession before the catalog, leaving mixed targets to the
	// shape checks and immutable selections to personalMillis on restore.
	var carried *c.Slug
	if e := p.EatParams; e != nil && e.TargetEntityID == nil && e.SceneryID == nil {
		carried = e.ItemType
	} else if d := p.DrinkParams; d != nil && d.TargetEntityID == nil && d.Source == nil {
		carried = d.ItemType
	}
	if carried != nil && itemCount(actor.Inventory, *carried) == 0 {
		return 0, c.ActionReasonCodeInsufficientResources
	}
	ms := s.bundle.personalMillis(p)
	if ms == 0 {
		return 0, c.ActionReasonCodeInvalidParams
	}
	var why c.ActionReasonCode
	id := personalTargetID(p)
	switch {
	case id != nil:
		why = c.ActionReasonCodeUnknownTarget
		for _, v := range s.visibleEntities(*actor) {
			if v.EntityID != *id {
				continue
			}
			switch kind {
			case c.ActionKindDrink:
				why = a.checkMarker(s, actor, v)
			case c.ActionKindEat:
				why = s.tryEntity(actor, v)
			default:
				why = s.personalEntity(actor, v, kind)
			}
			break
		}
	case p.EatParams != nil && p.EatParams.SceneryID != nil:
		why = s.tryScenery(actor, *p.EatParams.SceneryID)
	case carried != nil:
		// A drop to drink must fit the ledger of water before it is tried.
		if s.bundle.serving(kind, *carried) {
			_, _, why = s.planServing(actor, kind, *carried)
		}
	case p.DrinkParams != nil:
		_, why = s.checkDraw(actor, *p.DrinkParams.Source, kind)
	}
	if why != "" {
		return 0, why
	}
	return ms, ""
}

func (s *State) markerBody(v c.ObservedEntity) *c.WaterBodyID {
	if v.Kind != c.EntityKindWater || !slices.Contains(v.Affordances, c.ActionKindDrink) {
		return nil
	}
	return s.Entity(v.EntityID).WaterBodyID
}

// Distance to the decorative pivot never grants a drink. Resolve a visible
// bank once. A later closer cell cannot replace the accepted surface.
func (a activeAction) checkMarker(s *State, actor *c.Entity, v c.ObservedEntity) c.ActionReasonCode {
	body := s.markerBody(v)
	if body == nil {
		return c.ActionReasonCodeUnknownTarget
	}
	if a.DoneAt != 0 {
		if a.Drink == nil || a.Drink.BodyID != *body {
			return c.ActionReasonCodeUnknownTarget
		}
		_, why := s.checkDraw(actor, *a.Drink, c.ActionKindDrink)
		return why
	}
	feet, ok := s.feetOf(actor)
	if !ok {
		return c.ActionReasonCodeUnknownTarget
	}
	water, _ := s.observedWater(actor.Transform.Position, feet)
	for _, w := range water {
		if w.BodyID == *body {
			src := c.WaterSource{BodyID: *body, Cell: w.Nearest}
			_, why := s.checkVisibleDraw(actor, src, c.ActionKindDrink)
			if why == "" && a.Drink != nil {
				*a.Drink = src
			}
			return why
		}
	}
	return c.ActionReasonCodeUnknownTarget
}

func (a activeAction) drinkSource(d *c.DrinkParams) *c.WaterSource {
	if a.Drink != nil {
		return a.Drink // pinned when the marker was accepted
	}
	if d != nil {
		return d.Source
	}
	return nil
}

func (a activeAction) personalTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	if src := a.drinkSource(cmd.Action.DrinkParams); src != nil {
		return new(blockCentreOf(s.volume.Spec(), src.Cell))
	}
	return nil
}

// stepTimed has just revalidated visibility, reach and the entire debit
// against this tick's state, including earlier actors on this same step.
func (a activeAction) completePersonal(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	p := cmd.Action
	var item c.Slug
	switch {
	case p.InspectParams != nil:
		for _, v := range s.visibleEntities(*actor) {
			if v.EntityID == p.InspectParams.TargetEntityID {
				var letters []c.Letter
				if s.letterBox(s.Entity(v.EntityID)) {
					letters = s.readLetters(actor, cmd, out)
				}
				out.Emit(EventDraft{
					ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{v.EntityID},
					CorrelationID: new(c.CorrelationID(cmd.CommandID)),
					Payload:       c.WorldEventPayload{InspectedEvent: &c.InspectedEvent{Entity: v, Work: copyWork(s.Entity(v.EntityID).Work), Letters: letters}},
				})
				return ""
			}
		}
		return c.ActionReasonCodeUnknownTarget
	case p.EatParams != nil:
		if id := p.EatParams.TargetEntityID; id != nil {
			return s.bite(actor, c.PlantKey(*id), cmd, out)
		}
		if id := p.EatParams.SceneryID; id != nil {
			return s.bite(actor, c.PlantKey(*id), cmd, out)
		}
		item = *p.EatParams.ItemType
	case p.DrinkParams != nil:
		d := p.DrinkParams
		if d.ItemType == nil {
			src := a.drinkSource(d)
			slot, why := s.checkDraw(actor, *src, c.ActionKindDrink)
			if why != "" {
				return why
			}
			s.drawLitre(slot, cmd, out)
			fill(&actor.Creature.Needs.Hydration, litreQuenches)
			return ""
		}
		item = *d.ItemType
	default:
		return ""
	}
	if !s.bundle.serving(a.Kind, item) {
		if a.Kind == c.ActionKindDrink {
			return c.ActionReasonCodeNotDrink
		}
		return c.ActionReasonCodeNotFood
	}
	items, changes, why := s.planServing(actor, a.Kind, item)
	if why != "" {
		return why
	}
	if item == waterItem {
		s.fields.ConsumedML += 1000
	}
	s.commitInventory(actor, items)
	s.emitInventory(out, cmd, changes)
	s.fed(actor.Creature, item, a.Kind == c.ActionKindDrink)
	return ""
}

func (s *State) checkSleepCursor(a activeAction) error {
	actor := s.Entity(a.CreatureID)
	asleep := a.Kind == c.ActionKindSleep && s.Commands.record(a.CommandID).Outcome.Status == c.ActionStatusRunning
	if actor != nil && actor.Creature != nil && actor.Creature.Asleep != asleep {
		return fmt.Errorf("world: inconsistent sleep for %s", a.CommandID)
	}
	return nil
}

// Use the same capped visible set, unrounded geometry and actual transfer
// feasibility at observation and admission. Waiting, sleep and rest also
// work in place.
func (s *State) personalTargets(actor *c.Entity, kind c.ActionKind, visible []c.ObservedEntity, banks []c.WaterBodyID) ([]c.EntityID, bool) {
	targets := []c.EntityID{}
	if kind == c.ActionKindWait {
		return targets, true
	}
	for _, v := range visible {
		if !s.bundle.personalAdmits(kind, true) {
			break
		}
		if kind == c.ActionKindDrink {
			body := s.markerBody(v)
			if body == nil || !slices.Contains(banks, *body) {
				continue
			}
		} else if s.personalEntity(actor, v, kind) != "" {
			continue
		}
		targets = append(targets, v.EntityID)
		if len(targets) == maxActionTargets {
			break
		}
	}
	if len(targets) != 0 || kind == c.ActionKindSleep || kind == c.ActionKindRest {
		return targets, true
	}
	if kind == c.ActionKindInspect {
		return targets, false
	}
	if !s.bundle.personalAdmits(kind, false) {
		return targets, false
	}
	if kind == c.ActionKindDrink && len(banks) > 0 {
		return targets, true
	}
	if actor.Inventory != nil {
		for _, it := range actor.Inventory.Items {
			if _, _, why := s.planServing(actor, kind, it.ItemType); why == "" {
				return targets, true
			}
		}
	}
	return targets, false
}
