package world

import (
	"cmp"
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
)

// An inventory is canonical: its stacks are sorted by item type bytes, and
// each type holds ⌊q/maxStack⌋ full stacks followed by one partial stack for
// any remainder. A slot is a stack, so a creature's slot count is len(Items),
// which never exceeds Inventory.capacity, the manifest's inventory.slots.

// sumByType adds sign × each quantity into totals, which stays sorted by item
// type; a type whose total reaches zero keeps its entry.
func sumByType(totals []contracts.ItemStack, sign int64, items []contracts.ItemStack) []contracts.ItemStack {
	for _, it := range items {
		i, found := slices.BinarySearchFunc(totals, it.ItemType, func(a contracts.ItemStack, t contracts.Slug) int {
			return cmp.Compare(a.ItemType, t)
		})
		if found {
			totals[i].Quantity += sign * it.Quantity
		} else {
			totals = slices.Insert(totals, i, contracts.ItemStack{ItemType: it.ItemType, Quantity: sign * it.Quantity})
		}
	}
	return totals
}

// stacksOf lays sorted per-type totals out as canonical stacks, dropping any
// type whose total is not positive.
func stacksOf(totals []contracts.ItemStack, maxStack int64) []contracts.ItemStack {
	out := []contracts.ItemStack{}
	for _, t := range totals {
		for q := t.Quantity; q > 0; q -= maxStack {
			out = append(out, contracts.ItemStack{ItemType: t.ItemType, Quantity: min(q, maxStack)})
		}
	}
	return out
}

// normalizeInventory returns the canonical stacks holding the same items.
func normalizeInventory(items []contracts.ItemStack, maxStack int64) []contracts.ItemStack {
	return stacksOf(sumByType(nil, 1, items), maxStack)
}

// itemCount is the total quantity of item held; nil holds nothing.
func itemCount(inv *contracts.Inventory, item contracts.Slug) int64 {
	var n int64
	if inv != nil {
		for _, it := range inv.Items {
			if it.ItemType == item {
				n += it.Quantity
			}
		}
	}
	return n
}

// planTransfer works out an all-or-nothing transfer without applying it: the
// canonical items afterwards and one change per item type whose net delta is
// not zero, in ascending type order. It refuses insufficient_resources when
// the full amount taken of a type exceeds what is held, whatever the same
// transfer adds of it, and inventory_full when the result needs more slots
// than the inventory has. An entity without an inventory holds nothing and
// has no slots.
func (s *State) planTransfer(e *contracts.Entity, take, add []contracts.ItemStack) ([]contracts.ItemStack, []contracts.InventoryChangedEvent, contracts.ActionReasonCode) {
	for _, t := range sumByType(nil, 1, take) {
		if itemCount(e.Inventory, t.ItemType) < t.Quantity {
			return nil, nil, contracts.ActionReasonCodeInsufficientResources
		}
	}
	deltas := sumByType(sumByType(nil, -1, take), 1, add)
	var changes []contracts.InventoryChangedEvent
	for _, d := range deltas {
		if d.Quantity == 0 {
			continue
		}
		after := itemCount(e.Inventory, d.ItemType) + d.Quantity
		changes = append(changes, contracts.InventoryChangedEvent{EntityID: e.ID, ItemType: d.ItemType, Delta: d.Quantity, QuantityAfter: after})
	}
	if e.Inventory == nil {
		if len(changes) > 0 {
			return nil, nil, contracts.ActionReasonCodeInventoryFull
		}
		return nil, nil, ""
	}
	totals := sumByType(sumByType(nil, 1, e.Inventory.Items), 1, deltas)
	items := stacksOf(totals, s.bundle.manifest.Inventory.MaxStack)
	if int64(len(items)) > e.Inventory.Capacity {
		return nil, nil, contracts.ActionReasonCodeInventoryFull
	}
	return items, changes, ""
}

// transferItems takes and adds items as one change, or changes nothing and
// reports false. It returns one change per item type whose net delta is not
// zero, ascending by type, with the type's total afterwards.
func (s *State) transferItems(e *contracts.Entity, take, add []contracts.ItemStack) ([]contracts.InventoryChangedEvent, bool) {
	items, changes, reason := s.planTransfer(e, take, add)
	if reason != "" {
		return nil, false
	}
	if e.Inventory != nil {
		e.Inventory.Items = items
	}
	return changes, true
}

// emitInventory emits one inventory_changed draft per change, caused by cmd.
func (s *State) emitInventory(out *StepOutput, cmd contracts.ActionCommand, changes []contracts.InventoryChangedEvent) {
	for _, c := range changes {
		correlation := contracts.CorrelationID(cmd.CommandID)
		out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []contracts.EntityID{c.EntityID}, CorrelationID: &correlation,
			Payload: contracts.WorldEventPayload{InventoryChangedEvent: &c}})
	}
}

// checkInventory enforces the manifest's inventory rules on an entity being
// loaded or restored (I1): an inventory has exactly the manifest's slots, is
// canonical and fits them, and a creature's carryCapacity equals its
// inventory's capacity.
func (t *Bundle) checkInventory(e contracts.Entity) error {
	inv := e.Inventory
	if inv == nil {
		return nil
	}
	rules := t.manifest.Inventory
	if inv.Capacity != rules.Slots {
		return fmt.Errorf("inventory capacity %d is not the manifest's %d slots", inv.Capacity, rules.Slots)
	}
	if e.Creature != nil && e.Creature.CarryCapacity != inv.Capacity {
		return fmt.Errorf("carryCapacity %d differs from inventory capacity %d", e.Creature.CarryCapacity, inv.Capacity)
	}
	if !slices.Equal(inv.Items, normalizeInventory(inv.Items, rules.MaxStack)) {
		return fmt.Errorf("inventory items are not canonical stacks of at most %d, sorted by type", rules.MaxStack)
	}
	if int64(len(inv.Items)) > inv.Capacity {
		return fmt.Errorf("inventory holds %d stacks in %d slots", len(inv.Items), inv.Capacity)
	}
	return nil
}
