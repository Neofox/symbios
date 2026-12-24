package world

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"slices"

	c "symbios/generated/go/contracts"
)

// Upkeep (ADR 0036): tools wear out, and fresh food goes off. Neither harms a
// body. They are what makes one get up and do something.

// wears counts one use of the tool that an action was done with. When it has
// been used as often as it lasts it is gone.
func (s *State) wears(actor *c.Entity, cmd c.ActionCommand, out *StepOutput) {
	tool := inHand(cmd.Action)
	if tool == nil || itemCount(actor.Inventory, *tool) == 0 {
		return
	}
	rule, ok := s.bundle.itemRule(*tool)
	if !ok || rule.Lasts == nil {
		return
	}
	body := actor.Creature
	i, worn := slices.BinarySearchFunc(body.Wear, *tool, func(w c.ToolWear, t c.Slug) int { return cmp.Compare(w.ItemType, t) })
	wear := slices.Clone(body.Wear)
	if !worn {
		wear = slices.Insert(wear, i, c.ToolWear{ItemType: *tool, Used: 0, Lasts: *rule.Lasts})
	}
	if wear[i].Used++; wear[i].Used < *rule.Lasts {
		body.Wear = wear
		return
	}
	pack, changes, why := s.planTransfer(actor, []c.ItemStack{{ItemType: *tool, Quantity: 1}}, nil)
	if why != "" {
		return // it cannot do without it, and it holds once more
	}
	if body.Wear = slices.Delete(wear, i, i+1); len(body.Wear) == 0 {
		body.Wear = nil
	}
	s.commitInventory(actor, pack)
	s.emitInventory(out, cmd, changes)
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{actor.ID}, CorrelationID: new(c.CorrelationID(cmd.CommandID)),
		Payload: c.WorldEventPayload{ToolWornOutEvent: &c.ToolWornOutEvent{CreatureID: actor.ID, ItemType: *tool}}})
}

// checkWear refuses wear that a body could not have come by.
func (b *Bundle) checkWear(body *c.CreatureBody) error {
	if body == nil {
		return nil
	}
	if body.Wear != nil && len(body.Wear) == 0 {
		return fmt.Errorf("world: empty wear")
	}
	for i, w := range body.Wear {
		rule, ok := b.itemRule(w.ItemType)
		if !ok || rule.Lasts == nil || w.Lasts != *rule.Lasts || w.Used < 1 || w.Used >= w.Lasts || i > 0 && body.Wear[i-1].ItemType >= w.ItemType {
			return fmt.Errorf("world: invalid wear of %s", w.ItemType)
		}
	}
	return nil
}

// checkUpkeep looks up what food becomes, once the items are known.
func (b *Bundle) checkUpkeep() error {
	spoils := false
	for _, i := range b.manifest.Workshop.Items {
		if i.KeepsDays != nil && !i.Edible && (i.Drinkable == nil || !*i.Drinkable) {
			return fmt.Errorf("world: %s goes off, and is no food", i.ItemType)
		}
		spoils = spoils || i.KeepsDays != nil
	}
	to := b.manifest.Workshop.Spoiled
	if !spoils && to == nil {
		return nil
	}
	if to == nil {
		return fmt.Errorf("world: food goes off, and nothing says what it becomes")
	}
	if rule, ok := b.itemRule(*to); !ok || rule.KeepsDays != nil || *to == waterItem {
		return fmt.Errorf("world: food cannot become %s", *to)
	}
	return nil
}

// morning reports whether a day of the world begins with this tick.
func (s *State) morning() bool {
	day := int64(s.ticksFor(s.Clock.DayLengthMillis))
	return s.Tick > 0 && int64(s.Tick)%day == 0
}

// anybodyAwake reports whether any creature has its mind. While none has,
// nothing goes off, in no pack and in no chest.
func (s *State) anybodyAwake() bool {
	return slices.ContainsFunc(s.order, func(id c.EntityID) bool {
		b := s.entities[id].Creature
		return b != nil && b.DozingSince == nil
	})
}

// goesOff lets one part in keepsDays of all fresh food go off, in every pack
// and in everything that holds things, where it keeps twice as long. What
// does not come out even is drawn from the day, the holder and the item.
func (s *State) goesOff(e *c.Entity, out *StepOutput) {
	if e.Inventory == nil || e.Creature != nil && e.Creature.DozingSince != nil {
		return
	}
	var lost []c.ItemStack
	total := int64(0)
	for _, stack := range sumByType(nil, 1, e.Inventory.Items) {
		rule, ok := s.bundle.itemRule(stack.ItemType)
		if !ok || rule.KeepsDays == nil {
			continue
		}
		keeps := *rule.KeepsDays
		if e.Creature == nil {
			keeps *= 2
		}
		h := fnv.New64a()
		fmt.Fprintf(h, "upkeep.v1/%s/%s/%d", e.ID, stack.ItemType, s.Tick)
		n := stack.Quantity / keeps
		if int64(NewRand(s.Seed^h.Sum64()).IntN(int(keeps))) < stack.Quantity%keeps {
			n++
		}
		if n > 0 {
			lost, total = append(lost, c.ItemStack{ItemType: stack.ItemType, Quantity: n}), total+n
		}
	}
	if total == 0 {
		return
	}
	scraps := []c.ItemStack{{ItemType: *s.bundle.manifest.Workshop.Spoiled, Quantity: total}}
	var changes []c.InventoryChangedEvent
	if e.Creature != nil {
		pack, made, why := s.planTransfer(e, lost, scraps)
		if why != "" {
			pack, made, why = s.planTransfer(e, lost, nil) // no room for the scraps
		}
		if why != "" {
			return
		}
		changes = made
		s.commitInventory(e, pack)
	} else {
		left := sumByType(sumByType(nil, 1, e.Inventory.Items), -1, lost)
		holds, ok := s.bundle.packInto(sumByType(slices.Clone(left), 1, scraps), e.Inventory.Capacity)
		if !ok {
			scraps = nil
			if holds, ok = s.bundle.packInto(left, e.Inventory.Capacity); !ok {
				return
			}
		}
		for _, d := range sumByType(sumByType(nil, -1, lost), 1, scraps) {
			changes = append(changes, c.InventoryChangedEvent{EntityID: e.ID, ItemType: d.ItemType, Delta: d.Quantity, QuantityAfter: itemCount(e.Inventory, d.ItemType) + d.Quantity})
		}
		e.Inventory.Items = holds
	}
	for _, ch := range changes {
		out.Emit(EventDraft{SubjectIDs: []c.EntityID{e.ID}, Payload: c.WorldEventPayload{InventoryChangedEvent: &ch}})
	}
	out.Emit(EventDraft{SubjectIDs: []c.EntityID{e.ID}, Payload: c.WorldEventPayload{FoodSpoiledEvent: &c.FoodSpoiledEvent{HolderID: e.ID, Spoiled: lost}}})
}
