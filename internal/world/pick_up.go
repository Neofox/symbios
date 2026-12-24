package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// pickUpMillis is the time to lift a placed object back into the pack.
const pickUpMillis = 3000

// pickUpRefusal is the shared check on a placed object, after sight, reach
// and room, in table order:
//   - job_pending: a station holds a running or ready batch;
//   - not_empty: a container holds something;
//   - in_use: another creature's cursor holds the object, accepted or
//     running: a rest or sleep on it, or a craft that reserves it;
//   - for a ladder, in_use when any creature stands on it or on a ladder
//     above it in its run, then would_unsupport when a ladder rests on it.
//
// The actor's own cursors do not hold it. Only a pick-up that supersedes
// them can meet them, and its acceptance cancels them. The actor's own feet
// do hold a ladder.
//
// A completing pick-up never reaches a refused State.Remove: job_pending
// and the cursor rows cover its paid-batch and reservation refusals, and its
// carried-water refusal cannot apply because a container never holds raw water
// (checkContainer).
func (s *State) pickUpRefusal(actor c.EntityID, e *c.Entity) c.ActionReasonCode {
	if e.Job != nil {
		return c.ActionReasonCodeJobPending
	}
	if e.Inventory != nil && len(e.Inventory.Items) > 0 {
		return c.ActionReasonCodeNotEmpty
	}
	for _, a := range s.actions {
		if a.CreatureID != actor && s.cursorHolds(a, e.ID) {
			return c.ActionReasonCodeInUse
		}
	}
	if cell, _, ok := s.bundle.ladderOf(e); ok {
		return s.ladderRefusal(cell)
	}
	return ""
}

// cursorHolds reports whether cursor a rests or sleeps on id or reserves it
// as a station.
func (s *State) cursorHolds(a activeAction, id c.EntityID) bool {
	if station := s.reservedStation(a); station != nil {
		return *station == id
	}
	if a.Kind != c.ActionKindRest && a.Kind != c.ActionKindSleep {
		return false
	}
	target := personalTargetID(s.Commands.record(a.CommandID).Command.Action)
	return target != nil && *target == id
}

// pickUpOffer checks a visible entity in the fixed order: a placed object,
// within reach of the nearest point of its box (as rest measures it), whose
// item fits the pack, then the shared refusal. It returns the planned pack
// and its changes.
func (s *State) pickUpOffer(actor, e *c.Entity) ([]c.ItemStack, []c.InventoryChangedEvent, c.ActionReasonCode) {
	if e.PlacedItemType == nil || s.lastLetterBox(e) {
		return nil, nil, c.ActionReasonCodeNotPickable
	}
	box, err := s.bundle.entityBox(*e)
	if err != nil || !s.inHarvestReach(actor.Transform.Position, c.ActionKindPickUp, box) {
		return nil, nil, c.ActionReasonCodeTargetOutOfRange
	}
	items, changes, why := s.planTransfer(actor, nil, []c.ItemStack{{ItemType: *e.PlacedItemType, Quantity: 1}})
	if why != "" {
		return nil, nil, why
	}
	if why = s.pickUpRefusal(actor.ID, e); why != "" {
		return nil, nil, why
	}
	return items, changes, ""
}

// planPickUp resolves the command's target among the actor's capped visible
// entities, as for every entity target, then runs the offer. A creature
// always knows itself, so naming itself is not_pickable rather than unseen.
func (s *State) planPickUp(actor *c.Entity, id c.EntityID) (*c.Entity, []c.ItemStack, []c.InventoryChangedEvent, c.ActionReasonCode) {
	if id == actor.ID {
		return nil, nil, nil, c.ActionReasonCodeNotPickable
	}
	if !slices.ContainsFunc(s.visibleEntities(*actor), func(v c.ObservedEntity) bool { return v.EntityID == id }) {
		return nil, nil, nil, c.ActionReasonCodeUnknownTarget
	}
	e := s.Entity(id)
	items, changes, why := s.pickUpOffer(actor, e)
	return e, items, changes, why
}

// pickUpTargets lists the visible objects the actor could pick up now, in
// observation order, by the admission rules.
func (s *State) pickUpTargets(actor *c.Entity, visible []c.ObservedEntity) []c.EntityID {
	targets := []c.EntityID{}
	for _, v := range visible {
		if _, _, why := s.pickUpOffer(actor, s.Entity(v.EntityID)); why != "" {
			continue
		}
		targets = append(targets, v.EntityID)
		if len(targets) == maxActionTargets {
			break
		}
	}
	return targets
}

func admitPickUp(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	if _, _, _, why := s.planPickUp(actor, cmd.Action.PickUpParams.TargetEntityID); why != "" {
		return 0, why
	}
	return pickUpMillis, ""
}

// pickUpTarget is the object's pivot while it stands. Another creature can
// take it first, so the target may vanish between checks.
func pickUpTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	if e := s.Entity(cmd.Action.PickUpParams.TargetEntityID); e != nil {
		return new(e.Transform.Position)
	}
	return nil
}

// completePickUp credits one of the object's item, removes the object and
// retires its ID, then reports entity_removed and inventory_changed.
// stepTimed has just re-run admission against this tick's state.
func completePickUp(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	e, items, changes, why := s.planPickUp(actor, cmd.Action.PickUpParams.TargetEntityID)
	if why != "" {
		return why
	}
	id := e.ID
	if !s.Remove(id) {
		// pickUpRefusal covers every refusal of Remove: this is a fault.
		out.Err = fmt.Errorf("world: pick-up %s could not remove %s", cmd.CommandID, id)
		return c.ActionReasonCodeInternalError
	}
	s.commitInventory(actor, items)
	s.retireEntityID(id)
	correlation := c.CorrelationID(cmd.CommandID)
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{actor.ID, id}, CorrelationID: &correlation,
		Payload: c.WorldEventPayload{EntityRemovedEvent: &c.EntityRemovedEvent{EntityID: id, Reason: c.EntityRemovalReasonPickedUp}}})
	s.emitInventory(out, cmd, changes)
	return ""
}
