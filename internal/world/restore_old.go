package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// hintMeters is from how close by one sees how an old thing was once made.
const hintMeters = 4

// Restorations (ADR 0036): something old that can be built up again, one stage
// after the other. Whoever puts in what it wants brings it on. When it is done
// it can be a light that burns every night.

// restorationStage says which rule and which stage an asset belongs to.
type restorationStage struct{ rule, stage int }

func (b *Bundle) compileRestorations() error {
	b.restorations = map[c.Slug]restorationStage{}
	for i, r := range b.manifest.Restorations {
		first, last := b.assets[r.Stages[0].AssetID], b.assets[r.Stages[len(r.Stages)-1].AssetID]
		for n, st := range r.Stages {
			a, ok := b.assets[st.AssetID]
			if _, dup := b.restorations[st.AssetID]; dup || !ok || a.size != first.size || a.blocks != first.blocks || a.top > last.top {
				return fmt.Errorf("world: stage %s of the %s needs a model of its own that covers the same ground and is no higher than the last", st.AssetID, r.Label)
			}
			if (n == len(r.Stages)-1) != (len(st.Wants) == 0) || !withinUnitLimit(st.Wants) {
				return fmt.Errorf("world: every stage of the %s but the last wants something", r.Label)
			}
			for k, w := range st.Wants {
				if _, ok := b.itemRule(w.ItemType); !ok || w.ItemType == waterItem || w.Quantity < 1 || k > 0 && st.Wants[k-1].ItemType >= w.ItemType {
					return fmt.Errorf("world: the %s wants %s, which is unknown or out of order", r.Label, w.ItemType)
				}
			}
			b.restorations[st.AssetID] = restorationStage{i, n}
		}
	}
	return nil
}

// checkRestoration refuses a state that an entity could not have come to.
func (b *Bundle) checkRestoration(e *c.Entity) error {
	at, ok := b.restorations[e.AssetID]
	if r := e.Restoration; ok != (r != nil) {
		return fmt.Errorf("world: %s disagrees with the rules on whether it can be restored", e.ID)
	} else if r == nil {
		return nil
	}
	stages := b.manifest.Restorations[at.rule].Stages
	r := e.Restoration
	if r.Stage != int64(at.stage) || r.Stages != int64(len(stages)-1) || (len(r.Wants) == 0) != (at.stage == len(stages)-1) || e.PlacedItemType != nil || e.Inventory != nil {
		return fmt.Errorf("world: %s is at an impossible stage", e.ID)
	}
	for k, w := range r.Wants {
		if w.Quantity < 1 || itemsOf(stages[at.stage].Wants, w.ItemType) < w.Quantity || k > 0 && r.Wants[k-1].ItemType >= w.ItemType {
			return fmt.Errorf("world: %s wants what it does not need", e.ID)
		}
	}
	return nil
}

func itemsOf(stacks []c.ItemStack, item c.Slug) int64 {
	n := int64(0)
	for _, s := range stacks {
		if s.ItemType == item {
			n += s.Quantity
		}
	}
	return n
}

// lit reports whether a restored light burns on the island at night.
func (s *State) lit() bool {
	return slices.ContainsFunc(s.order, func(id c.EntityID) bool {
		e := s.entities[id]
		if e.Restoration == nil || e.Restoration.Stage < e.Restoration.Stages {
			return false
		}
		r := s.bundle.manifest.Restorations[s.bundle.restorations[e.AssetID].rule]
		return r.Light != nil && *r.Light
	})
}

// planRestore works out what comes of bringing something. It takes no more
// than it wants, and the rest stays in the pack.
func (s *State) planRestore(actor, e *c.Entity, item c.Slug, quantity int64) (n int64, pack []c.ItemStack, changes []c.InventoryChangedEvent, why c.ActionReasonCode) {
	if n = min(quantity, itemsOf(e.Restoration.Wants, item)); n == 0 {
		return 0, nil, nil, c.ActionReasonCodeNotWanted
	}
	pack, changes, why = s.planTransfer(actor, []c.ItemStack{{ItemType: item, Quantity: n}}, nil)
	return n, pack, changes, why
}

func (s *State) completeRestore(actor, e *c.Entity, cmd c.ActionCommand, item c.Slug, quantity int64, out *StepOutput) c.ActionReasonCode {
	n, pack, changes, why := s.planRestore(actor, e, item, quantity)
	if why != "" {
		return why
	}
	s.commitInventory(actor, pack)
	r := *e.Restoration
	r.Wants = slices.DeleteFunc(sumByType(slices.Clone(r.Wants), -1, []c.ItemStack{{ItemType: item, Quantity: n}}), func(w c.ItemStack) bool { return w.Quantity == 0 })
	done := len(r.Wants) == 0
	if done {
		at := s.bundle.restorations[e.AssetID]
		next := s.bundle.manifest.Restorations[at.rule].Stages[at.stage+1]
		r.Stage++
		r.Wants, e.AssetID = append([]c.ItemStack{}, next.Wants...), next.AssetID
	}
	e.Restoration = &r
	s.emitInventory(out, cmd, changes)
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{e.ID}, CorrelationID: new(c.CorrelationID(cmd.CommandID)),
		Payload: c.WorldEventPayload{RestorationEvent: &c.RestorationEvent{EntityID: e.ID, Restoration: copyRestoration(r), AssetID: e.AssetID, Done: done}}})
	return ""
}

func copyRestoration(r c.Restoration) c.Restoration {
	r.Wants = append([]c.ItemStack{}, r.Wants...)
	return r
}
