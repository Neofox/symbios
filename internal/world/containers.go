package world

import (
	"slices"

	c "symbios/generated/go/contracts"
)

// Containers (ADR 0034): an object that holds things, such as a chest. Its
// stacks are laid out as in a pack, but it has the slots of its rule and no
// bonus for what is in it. Raw water stays in the pack: only a metered sink
// takes it.

const (
	storeMillis     = 1500
	looksIntoWithin = 3.0 // metres; from here on one sees what is in it
)

// slotsOf is how many stacks a placed object holds, or zero.
func (b *Bundle) slotsOf(e *c.Entity) int64 {
	if e == nil || e.PlacedItemType == nil {
		return 0
	}
	if n := b.workshop.objects[*e.PlacedItemType].Slots; n != nil {
		return *n
	}
	return 0
}

// packInto lays totals out in a container.
func (b *Bundle) packInto(totals []c.ItemStack, slots int64) ([]c.ItemStack, bool) {
	items, _ := b.pack(totals)
	return items, items != nil && int64(len(items)) <= slots
}

// checkContainer refuses contents that a container could not have come by.
func (b *Bundle) checkContainer(e *c.Entity) bool {
	slots := b.slotsOf(e)
	if slots == 0 {
		return e.Inventory == nil
	}
	if e.Inventory == nil || e.Inventory.Capacity != slots || !withinUnitLimit(e.Inventory.Items) || itemCount(e.Inventory, waterItem) != 0 {
		return false
	}
	items, ok := b.packInto(sumByType(nil, 1, e.Inventory.Items), slots)
	return ok && slices.Equal(items, e.Inventory.Items)
}

// store is a planned move of items between a pack and a container.
type store struct {
	box         *c.Entity
	pack, holds []c.ItemStack
	changes     []c.InventoryChangedEvent
}

func (s *State) planStore(actor *c.Entity, id c.EntityID, item c.Slug, quantity int64, kind c.ActionKind) (store, c.ActionReasonCode) {
	e, why := s.objectInReach(actor, id, kind)
	if why != "" {
		return store{}, why
	}
	slots := s.bundle.slotsOf(e)
	if slots == 0 {
		return store{}, c.ActionReasonCodeNotAContainer
	}
	moved, sign, from := []c.ItemStack{{ItemType: item, Quantity: quantity}}, int64(1), actor.Inventory
	if kind == c.ActionKindTakeOut {
		sign, from = -1, e.Inventory
	}
	if itemCount(from, item) < quantity {
		return store{}, c.ActionReasonCodeInsufficientResources
	}
	if item == waterItem {
		return store{}, c.ActionReasonCodePreconditionFailed
	}
	out := store{box: e}
	var changed []c.InventoryChangedEvent
	if sign > 0 {
		out.pack, changed, why = s.planTransfer(actor, moved, nil)
	} else {
		out.pack, changed, why = s.planTransfer(actor, nil, moved)
	}
	if why != "" {
		return store{}, why
	}
	var ok bool
	if out.holds, ok = s.bundle.packInto(sumByType(sumByType(nil, 1, e.Inventory.Items), sign, moved), slots); !ok {
		return store{}, c.ActionReasonCodeInventoryFull
	}
	out.changes = append(changed, c.InventoryChangedEvent{EntityID: e.ID, ItemType: item, Delta: sign * quantity, QuantityAfter: itemCount(e.Inventory, item) + sign*quantity})
	return out, ""
}

func storeOf(p c.ActionParams) (id c.EntityID, item c.Slug, quantity int64, kind c.ActionKind) {
	if q := p.PutInParams; q != nil {
		return q.TargetEntityID, q.ItemType, q.Quantity, c.ActionKindPutIn
	}
	q := p.TakeOutParams
	return q.TargetEntityID, q.ItemType, q.Quantity, c.ActionKindTakeOut
}

func admitStore(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	id, item, n, kind := storeOf(cmd.Action)
	if e := s.Entity(id); e != nil && e.Restoration != nil && kind == c.ActionKindPutIn {
		_, why := s.objectInReach(actor, id, kind)
		if why == "" {
			_, _, _, why = s.planRestore(actor, e, item, n)
		}
		if why != "" {
			return 0, why
		}
		return storeMillis, ""
	}
	if e := s.Entity(id); e != nil && e.Trade != nil && kind == c.ActionKindPutIn {
		_, why := s.objectInReach(actor, id, kind)
		if why == "" {
			_, _, _, why = s.planTrade(actor, e, item, n)
		}
		if why != "" {
			return 0, why
		}
		return storeMillis, ""
	}
	if _, why := s.planStore(actor, id, item, n, kind); why != "" {
		return 0, why
	}
	return storeMillis, ""
}

func storeTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	id, _, _, _ := storeOf(cmd.Action)
	return s.entityPivot(id)
}

func completeStore(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	id, item, n, kind := storeOf(cmd.Action)
	if e := s.entities[id]; e != nil && e.Restoration != nil && kind == c.ActionKindPutIn {
		return s.completeRestore(actor, e, cmd, item, n, out)
	}
	if e := s.entities[id]; e != nil && e.Trade != nil && kind == c.ActionKindPutIn {
		return s.completeTrade(actor, e, cmd, item, n, out)
	}
	plan, why := s.planStore(actor, id, item, n, kind)
	if why != "" {
		return why
	}
	s.commitInventory(actor, plan.pack)
	plan.box.Inventory.Items = plan.holds
	s.emitInventory(out, cmd, plan.changes)
	return ""
}

// looksInto tells what is in a container, to one who stands close by.
func (s *State) looksInto(actor *c.Entity, e *c.Entity) (holds []c.ItemStack, free *int64) {
	slots := s.bundle.slotsOf(e)
	if slots == 0 || dist2(actor.Transform.Position, e.Transform.Position) > looksIntoWithin*looksIntoWithin {
		return nil, nil
	}
	return append([]c.ItemStack{}, e.Inventory.Items...), new(slots - int64(len(e.Inventory.Items)))
}
