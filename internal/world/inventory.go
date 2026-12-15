package world

import (
	"cmp"
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
)

const (
	maxInventorySlots = 64
	maxInventoryUnits = 10_000
)

// Each carried type contributes its bonus once, even across several stacks.
// Callers supply canonical stacks in ascending type order.
func (b *Bundle) capacityFor(items []contracts.ItemStack) int64 {
	slots := b.manifest.Inventory.Slots
	for i, item := range items {
		if i > 0 && item.ItemType == items[i-1].ItemType {
			continue
		}
		if rule, ok := b.itemRule(item.ItemType); ok && rule.SlotBonus != nil {
			slots = min(maxInventorySlots, slots+*rule.SlotBonus)
		}
	}
	return slots
}

// Bound raw quantities before adding them, including for Go-built worlds.
func withinUnitLimit(items []contracts.ItemStack) bool {
	left := int64(maxInventoryUnits)
	for _, item := range items {
		if item.Quantity < 1 || item.Quantity > left {
			return false
		}
		left -= item.Quantity
	}
	return true
}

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

// pack lays sorted totals out as full stacks with at most one remainder
// per type. Check space against the final contents so that a new bag can
// make room for itself and removing the last one can fail.
func (b *Bundle) pack(totals []contracts.ItemStack) ([]contracts.ItemStack, bool) {
	items := []contracts.ItemStack{}
	left := int64(maxInventoryUnits)
	for _, t := range totals {
		if t.Quantity == 0 {
			continue
		}
		rule, ok := b.itemRule(t.ItemType)
		if !ok || t.Quantity < 0 || t.Quantity > left {
			return nil, false
		}
		left -= t.Quantity
		limit := b.manifest.Inventory.MaxStack
		if rule.StackLimit != nil {
			limit = min(limit, *rule.StackLimit)
		}
		for q := t.Quantity; q > 0; q -= limit {
			if len(items) == maxInventorySlots {
				return nil, false
			}
			items = append(items, contracts.ItemStack{ItemType: t.ItemType, Quantity: min(q, limit)})
		}
	}
	return items, int64(len(items)) <= b.capacityFor(items)
}

// A processing station cannot discard a paid batch. Check the best
// possible pickup at bundle load with the same packing rules as play.
func (b *Bundle) canCollectBatch(outputs []contracts.ItemStack) bool {
	totals := sumByType(nil, 1, outputs)
	if _, ok := b.pack(totals); ok {
		return true
	}

	// Each extra bonus costs one slot and one unit. For any number of
	// extras, the largest distinct bonuses give the most room. A bonus on
	// an output already applies, even if it fills several stacks.
	var extras []contracts.ItemRule
	for _, rule := range b.manifest.Workshop.Items {
		if rule.SlotBonus != nil && *rule.SlotBonus > 1 && !slices.ContainsFunc(outputs, func(st contracts.ItemStack) bool { return st.ItemType == rule.ItemType }) {
			extras = append(extras, rule)
		}
	}
	slices.SortFunc(extras, func(a, b contracts.ItemRule) int { return cmp.Compare(*b.SlotBonus, *a.SlotBonus) })
	for _, rule := range extras {
		if len(totals) == maxInventorySlots {
			break
		}
		totals = sumByType(totals, 1, []contracts.ItemStack{{ItemType: rule.ItemType, Quantity: 1}})
		if _, ok := b.pack(totals); ok {
			return true
		}
	}
	return false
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
// transfer adds of it, and inventory_full when the result exceeds the slot
// or unit limit. An entity without an inventory holds nothing and has no slots.
func (s *State) planTransfer(e *contracts.Entity, take, add []contracts.ItemStack) ([]contracts.ItemStack, []contracts.InventoryChangedEvent, contracts.ActionReasonCode) {
	if !withinUnitLimit(take) {
		return nil, nil, contracts.ActionReasonCodeInsufficientResources
	}
	for _, t := range sumByType(nil, 1, take) {
		if itemCount(e.Inventory, t.ItemType) < t.Quantity {
			return nil, nil, contracts.ActionReasonCodeInsufficientResources
		}
	}
	if !withinUnitLimit(add) {
		return nil, nil, contracts.ActionReasonCodeInventoryFull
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
	items, ok := s.bundle.pack(totals)
	if !ok {
		return nil, nil, contracts.ActionReasonCodeInventoryFull
	}
	return items, changes, ""
}

// Losing the last item of a type can take away its slot bonus. Check
// the resulting pack even for an action that only spends one unit.
func (s *State) planDebitOne(actor *contracts.Entity, item contracts.Slug) ([]contracts.ItemStack, []contracts.InventoryChangedEvent, contracts.ActionReasonCode) {
	return s.planTransfer(actor, []contracts.ItemStack{{ItemType: item, Quantity: 1}}, nil)
}

// transferItems takes and adds items as one change, or changes nothing and
// reports false. It returns one change per item type whose net delta is not
// zero, ascending by type, with the type's total afterwards.
func (s *State) transferItems(e *contracts.Entity, take, add []contracts.ItemStack) ([]contracts.InventoryChangedEvent, bool) {
	// Raw litres must cross a metered boundary. An ordinary transfer has
	// neither a finite source nor a paid water sink.
	rawWater := func(st contracts.ItemStack) bool { return st.ItemType == waterItem }
	if slices.ContainsFunc(take, rawWater) || slices.ContainsFunc(add, rawWater) {
		return nil, false
	}
	items, changes, reason := s.planTransfer(e, take, add)
	if reason != "" {
		return nil, false
	}
	s.commitInventory(e, items)
	return changes, true
}

// commitInventory installs a successful plan, including both slot counts.
func (s *State) commitInventory(e *contracts.Entity, items []contracts.ItemStack) {
	if e.Inventory == nil {
		return
	}
	e.Inventory.Items = items
	e.Inventory.Capacity = s.bundle.capacityFor(items)
	if e.Creature != nil {
		e.Creature.CarryCapacity = e.Inventory.Capacity
	}
}

// emitInventory emits one inventory_changed draft per change, caused by cmd.
func (s *State) emitInventory(out *StepOutput, cmd contracts.ActionCommand, changes []contracts.InventoryChangedEvent) {
	for _, c := range changes {
		correlation := contracts.CorrelationID(cmd.CommandID)
		out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []contracts.EntityID{c.EntityID}, CorrelationID: &correlation,
			Payload: contracts.WorldEventPayload{InventoryChangedEvent: &c}})
	}
}

// Opening and restore must agree with the exact output of a transfer.
// Never silently repair a noncanonical pack or a stale saved capacity.
func (b *Bundle) checkInventory(e contracts.Entity) error {
	inv := e.Inventory
	if inv == nil {
		if e.Creature != nil && e.Creature.CarryCapacity != 0 {
			return fmt.Errorf("carryCapacity %d without an inventory", e.Creature.CarryCapacity)
		}
		return nil
	}
	if len(inv.Items) > maxInventorySlots || !withinUnitLimit(inv.Items) {
		return fmt.Errorf("inventory outside slot or quantity limits")
	}
	items, ok := b.pack(sumByType(nil, 1, inv.Items))
	if !ok || !slices.Equal(items, inv.Items) {
		return fmt.Errorf("inventory requires known, canonical stacks within capacity")
	}
	if want := b.capacityFor(items); inv.Capacity != want {
		return fmt.Errorf("inventory capacity %d, want %d for its contents", inv.Capacity, want)
	}
	if e.Creature != nil && e.Creature.CarryCapacity != inv.Capacity {
		return fmt.Errorf("carryCapacity %d differs from inventory capacity %d", e.Creature.CarryCapacity, inv.Capacity)
	}
	return nil
}
