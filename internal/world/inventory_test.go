package world

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

func stack(item contracts.Slug, quantity int64) contracts.ItemStack {
	return contracts.ItemStack{ItemType: item, Quantity: quantity}
}

func change(item contracts.Slug, delta, after int64) contracts.InventoryChangedEvent {
	return contracts.InventoryChangedEvent{EntityID: "ent_000001", ItemType: item, Delta: delta, QuantityAfter: after}
}

// fullStacks returns n distinct full stacks whose types sort after block.*.
func fullStacks(n int) []contracts.ItemStack {
	var out []contracts.ItemStack
	for i := range n {
		out = append(out, stack(contracts.Slug(fmt.Sprintf("test.item_%02d", i+1)), 32))
	}
	return out
}

func TestInventoryIsCanonical(t *testing.T) {
	s := workWorld(t)
	e := s.Entity("ent_000001")
	for _, step := range []struct {
		name       string
		take, add  []contracts.ItemStack
		want       []contracts.ItemStack
		wantEvents []contracts.InventoryChangedEvent
	}{
		{"add 70 planks", nil, []contracts.ItemStack{stack("block.plank", 70)},
			[]contracts.ItemStack{stack("block.plank", 32), stack("block.plank", 32), stack("block.plank", 6)},
			[]contracts.InventoryChangedEvent{change("block.plank", 70, 70)}},
		{"add a log", nil, []contracts.ItemStack{stack("block.log", 1)},
			[]contracts.ItemStack{stack("block.log", 1), stack("block.plank", 32), stack("block.plank", 32), stack("block.plank", 6)},
			[]contracts.InventoryChangedEvent{change("block.log", 1, 1)}},
		{"take 33 planks", []contracts.ItemStack{stack("block.plank", 33)}, nil,
			[]contracts.ItemStack{stack("block.log", 1), stack("block.plank", 32), stack("block.plank", 5)},
			[]contracts.InventoryChangedEvent{change("block.plank", -33, 37)}},
		// One event per type, ascending, with the net delta; a type whose
		// net change is zero has none.
		{"net per type",
			[]contracts.ItemStack{stack("block.plank", 3), stack("block.log", 1)},
			[]contracts.ItemStack{stack("block.log", 1), stack("block.plank", 1), stack("block.cobble", 2)},
			[]contracts.ItemStack{stack("block.cobble", 2), stack("block.log", 1), stack("block.plank", 32), stack("block.plank", 3)},
			[]contracts.InventoryChangedEvent{change("block.cobble", 2, 2), change("block.plank", -2, 35)}},
	} {
		events, ok := s.transferItems(e, step.take, step.add)
		if !ok {
			t.Fatalf("%s: refused", step.name)
		}
		if !slices.Equal(e.Inventory.Items, step.want) {
			t.Fatalf("%s: items %v, want %v", step.name, e.Inventory.Items, step.want)
		}
		if !slices.Equal(events, step.wantEvents) {
			t.Fatalf("%s: events %v, want %v", step.name, events, step.wantEvents)
		}
		reversed := slices.Clone(e.Inventory.Items)
		slices.Reverse(reversed)
		if got, ok := s.bundle.pack(sumByType(nil, 1, reversed)); !ok || !slices.Equal(got, step.want) {
			t.Fatalf("%s: normalizing a reversed copy gives %v", step.name, got)
		}
	}
	if n := itemCount(e.Inventory, "block.plank"); n != 35 {
		t.Fatalf("itemCount(block.plank) = %d, want 35", n)
	}
	if n := itemCount(nil, "block.plank"); n != 0 {
		t.Fatalf("itemCount on no inventory = %d", n)
	}
}

func TestTransferIsAllOrNothing(t *testing.T) {
	s := workWorld(t)
	e := s.Entity("ent_000001")
	setItems(t, s, e.ID, append([]contracts.ItemStack{stack("block.log", 31)}, fullStacks(15)...)...)
	before := slices.Clone(e.Inventory.Items)
	for _, tc := range []struct {
		name      string
		take, add []contracts.ItemStack
	}{
		{"a 17th slot", nil, []contracts.ItemStack{stack("block.log", 2)}},
		{"more than held", []contracts.ItemStack{stack("block.log", 32)}, nil},
		{"a missing type", []contracts.ItemStack{stack("block.stone", 1)}, []contracts.ItemStack{stack("block.log", 1)}},
	} {
		if events, ok := s.transferItems(e, tc.take, tc.add); ok || events != nil {
			t.Fatalf("%s: accepted with %v", tc.name, events)
		}
		if !slices.Equal(e.Inventory.Items, before) {
			t.Fatalf("%s: refused transfer changed the inventory to %v", tc.name, e.Inventory.Items)
		}
	}
	events, ok := s.transferItems(e, nil, []contracts.ItemStack{stack("block.log", 1)})
	if !ok || !slices.Equal(events, []contracts.InventoryChangedEvent{change("block.log", 1, 32)}) {
		t.Fatalf("one more log: %v %v", ok, events)
	}
	if want := append([]contracts.ItemStack{stack("block.log", 32)}, fullStacks(15)...); !slices.Equal(e.Inventory.Items, want) {
		t.Fatalf("items %v, want %v", e.Inventory.Items, want)
	}
}

// Carried from the Task 3 review: a take is checked in full against what is
// held, not netted against what the same transfer adds.
func TestTransferChecksTheFullAmountTaken(t *testing.T) {
	s := workWorld(t)
	e := s.Entity("ent_000001")
	setItems(t, s, e.ID, stack("block.log", 1))
	take, add := []contracts.ItemStack{stack("block.log", 2)}, []contracts.ItemStack{stack("block.log", 1)}
	if _, _, reason := s.planTransfer(e, take, add); reason != contracts.ActionReasonCodeInsufficientResources {
		t.Fatalf("planTransfer taking 2 of 1 held (adding 1 back): %q, want insufficient_resources", reason)
	}
	if events, ok := s.transferItems(e, take, add); ok || events != nil {
		t.Fatalf("transferItems took 2 of 1 held: %v", events)
	}
	if !slices.Equal(items(s, e.ID), []contracts.ItemStack{stack("block.log", 1)}) {
		t.Fatalf("refused transfer changed the inventory to %v", items(s, e.ID))
	}
	// Taking exactly what is held and adding it back is still a net zero.
	if events, ok := s.transferItems(e, []contracts.ItemStack{stack("block.log", 1)}, add); !ok || len(events) != 0 {
		t.Fatalf("take 1 of 1, add 1: %v %v", ok, events)
	}
}

func TestNewStateRejectsInventoryOutsideRules(t *testing.T) {
	b := workWorld(t).bundle
	seventeen := fullStacks(17)
	for i := range seventeen {
		seventeen[i].Quantity = 1
	}
	for _, tc := range []struct {
		name string
		edit func(*contracts.Entity)
	}{
		{"capacity 12", func(e *contracts.Entity) { e.Inventory.Capacity, e.Creature.CarryCapacity = 12, 12 }},
		{"carryCapacity differs", func(e *contracts.Entity) { e.Creature.CarryCapacity = 12 }},
		{"stack of 33", func(e *contracts.Entity) { e.Inventory.Items = []contracts.ItemStack{stack("block.plank", 33)} }},
		{"17 stacks", func(e *contracts.Entity) { e.Inventory.Items = seventeen }},
		{"unsorted types", func(e *contracts.Entity) {
			e.Inventory.Items = []contracts.ItemStack{stack("block.plank", 1), stack("block.log", 1)}
		}},
		{"two partial stacks", func(e *contracts.Entity) {
			e.Inventory.Items = []contracts.ItemStack{stack("block.plank", 5), stack("block.plank", 6)}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := workCreature("ent_000001", 8, 8)
			tc.edit(&e)
			if _, err := NewState(b, []contracts.Entity{e}); err == nil || !strings.Contains(err.Error(), "inventory") {
				t.Fatalf("NewState accepted it: %v", err)
			}
		})
	}
	e := workCreature("ent_000001", 8, 8)
	e.Inventory.Items = []contracts.ItemStack{stack("block.log", 1), stack("block.plank", 32), stack("block.plank", 5)}
	if _, err := NewState(b, []contracts.Entity{e}); err != nil {
		t.Fatalf("canonical inventory refused: %v", err)
	}

	// Restore inserts entities through the same check.
	s := workWorld(t)
	setItems(t, s, "ent_000001", stack("block.plank", 33))
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCheckpoint(raw, s.bundle); err == nil || !strings.Contains(err.Error(), "inventory") {
		t.Fatalf("restore accepted a stack of 33: %v", err)
	}
}

func TestBundleChecksInventoryRulesAndRecipeDurations(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*contracts.WorldManifest, *contracts.AssetManifest)
		want string
	}{
		{"no slots", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Inventory.Slots = 0 }, "inventory rules"},
		{"65 slots", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Inventory.Slots = 65 }, "inventory rules"},
		{"no stack", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Inventory.MaxStack = 0 }, "inventory rules"},
		{"stack limit past 10000", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Inventory.MaxStack = 10001 }, "inventory rules"},
		{"recipe longer than craft", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			m.Recipes[0].DurationMillis = 120001
		}, "recipe.plank"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("panicked: %v", r)
				}
			}()
			err := bundleError(t, tc.edit)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("NewBundle: %v, want an error naming %q", err, tc.want)
			}
		})
	}
	if err := bundleError(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
		m.Inventory.MaxStack = 10000
		m.Recipes[0].DurationMillis = 120000
	}); err != nil {
		t.Fatalf("limits refused: %v", err)
	}
}

func TestW6Packing(t *testing.T) {
	const id = "ent_000001"
	bag := []contracts.ItemStack{stack("item.bag", 1)}
	catalog := func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
		m.Workshop.Items = append(m.Workshop.Items,
			contracts.ItemRule{ItemType: "item.bag", SlotBonus: new(int64(8)), StackLimit: new(int64(1))},
			contracts.ItemRule{ItemType: "food.juice", StackLimit: new(int64(4))},
			contracts.ItemRule{ItemType: "food.fermented_drink", StackLimit: new(int64(32))},
			contracts.ItemRule{ItemType: "test.bulk", StackLimit: new(int64(100))})
	}
	t.Run("first bag and last bag", func(t *testing.T) {
		s := workWorldWith(t, catalog)
		actor := s.Entity(id)
		inv := actor.Inventory
		setItems(t, s, id, fullStacks(16)...)
		if _, ok := s.transferItems(actor, nil, bag); !ok {
			t.Fatal("refused a bag as the seventeenth stack")
		}
		if len(inv.Items) != 17 || inv.Capacity != 24 || actor.Creature.CarryCapacity != 24 {
			t.Fatal(inv)
		}
		if _, ok := s.transferItems(actor, nil, bag); !ok || len(inv.Items) != 18 || inv.Capacity != 24 || actor.Creature.CarryCapacity != 24 {
			t.Fatalf("two separate bag stacks: %+v", inv)
		}
		extra := []contracts.ItemStack{stack("block.log", 1)}
		changes, ok := s.transferItems(actor, bag, extra)
		if !ok || inv.Capacity != 24 || !slices.Equal(changes, []contracts.InventoryChangedEvent{change("block.log", 1, 1), change("item.bag", -1, 1)}) {
			t.Fatalf("swap one bag for a log: %+v, %v", inv, changes)
		}
		if _, err := NewState(s.bundle, s.Entities()); err != nil {
			t.Fatalf("opening with a bag: %v", err)
		}
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		restored, err := RestoreCheckpoint(raw, s.bundle)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range []*State{s.Clone(), restored} {
			e := w.Entity(id)
			if _, ok := w.transferItems(e, bag, nil); ok || !slices.Equal(e.Inventory.Items, inv.Items) || e.Inventory.Capacity != 24 || e.Creature.CarryCapacity != 24 {
				t.Fatalf("dropping the last bag with 17 other stacks: %+v", e.Inventory)
			}
			if _, ok := w.transferItems(e, append(extra, bag...), nil); !ok || !slices.Equal(e.Inventory.Items, fullStacks(16)) ||
				e.Inventory.Capacity != 16 || e.Creature.CarryCapacity != 16 {
				t.Fatalf("removing bag and log together: %+v", e.Inventory)
			}
		}
		missing := s.Entities()
		missing[0].Inventory = nil
		if _, err := RestoreCheckpoint(patchCheckpoint(t, raw, "entities", missing), s.bundle); err == nil {
			t.Error("restored 24 slots without any inventory")
		}
		for _, capacity := range []int64{16, 32} {
			entities := s.Entities()
			entities[0].Inventory.Capacity, entities[0].Creature.CarryCapacity = capacity, capacity
			if _, err := NewState(s.bundle, entities); err == nil {
				t.Errorf("accepted opening capacity %d", capacity)
			}
			if _, err := RestoreCheckpoint(patchCheckpoint(t, raw, "entities", entities), s.bundle); err == nil || !strings.Contains(err.Error(), "inventory") {
				t.Errorf("saved capacity %d: %v", capacity, err)
			}
		}
	})
	t.Run("per-item limits and merges", func(t *testing.T) {
		s := workWorldWith(t, catalog)
		actor := s.Entity(id)
		for _, tc := range []struct {
			add, want []contracts.ItemStack
		}{
			{[]contracts.ItemStack{stack("food.juice", 5)}, []contracts.ItemStack{stack("food.juice", 4), stack("food.juice", 1)}},
			{[]contracts.ItemStack{stack("food.fermented_drink", 5)}, []contracts.ItemStack{stack("food.fermented_drink", 5)}},
			{[]contracts.ItemStack{stack("test.bulk", 33)}, []contracts.ItemStack{stack("test.bulk", 32), stack("test.bulk", 1)}},
		} {
			setItems(t, s, id)
			if _, ok := s.transferItems(actor, nil, tc.add); !ok || !slices.Equal(actor.Inventory.Items, tc.want) {
				t.Errorf("packing %v: got %v, want %v", tc.add, actor.Inventory.Items, tc.want)
			}
		}
		setItems(t, s, id, append([]contracts.ItemStack{stack("food.juice", 3)}, fullStacks(15)...)...)
		one := []contracts.ItemStack{stack("food.juice", 1)}
		if _, ok := s.transferItems(actor, nil, one); !ok || actor.Inventory.Items[0].Quantity != 4 {
			t.Fatal("could not fill the last partial stack")
		}
		if _, ok := s.transferItems(actor, nil, one); ok || actor.Inventory.Items[0].Quantity != 4 {
			t.Fatal("overfilled a full juice stack")
		}
		for _, item := range []contracts.ItemStack{stack("food.juice", 5), stack("test.missing", 1)} {
			setItems(t, s, id, item)
			if _, err := NewState(s.bundle, s.Entities()); err == nil {
				t.Errorf("opened with %v", item)
			}
			raw, err := s.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpoint(raw, s.bundle); err == nil {
				t.Errorf("restored %v", item)
			}
		}
	})
	t.Run("absolute limits", func(t *testing.T) {
		s := workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			m.Inventory.MaxStack = 10000
			m.Workshop.Items = append(m.Workshop.Items, contracts.ItemRule{ItemType: "test.pack", SlotBonus: new(int64(63))})
		})
		e := s.Entity(id)
		if _, ok := s.transferItems(e, nil, []contracts.ItemStack{stack("block.log", 9999), stack("test.pack", 1)}); !ok || e.Inventory.Capacity != 64 || e.Creature.CarryCapacity != 64 {
			t.Fatalf("10,000 units: %+v", e.Inventory)
		}
		if _, ok := s.transferItems(e, nil, []contracts.ItemStack{stack("block.log", 1)}); ok || itemCount(e.Inventory, "block.log") != 9999 {
			t.Fatal("accepted 10,001 units")
		}
		e.Inventory.Items[0].Quantity++
		if _, err := NewState(s.bundle, s.Entities()); err == nil {
			t.Fatal("opened with 10,001 units")
		}
		e.Inventory.Items[0].Quantity--
		if _, ok := s.transferItems(e, []contracts.ItemStack{stack("block.log", 9999)}, fullStacks(63)); !ok || len(e.Inventory.Items) != 64 {
			t.Fatal("could not fill all 64 slots")
		}
		if _, ok := s.transferItems(e, nil, fullStacks(64)[63:]); ok {
			t.Fatal("accepted a 65th slot")
		}
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(raw, s.bundle); err != nil {
			t.Fatalf("restoring a full 64-slot pack: %v", err)
		}
	})
	for _, action := range []contracts.ActionParams{clearAction("scn_000002"), gatherAction("scn_000002")} {
		t.Run(action.Kind(), func(t *testing.T) {
			s := workWorldWith(t, func(m *contracts.WorldManifest, a *contracts.AssetManifest) {
				catalog(m, a)
				m.Scenery[1].Gather.Yields, m.Scenery[1].Clear.Yields = bag, bag
			})
			setItems(t, s, id, fullStacks(16)...)
			cmd := workCommand(s, "cmd_packtest", action)
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), contracts.ActionStatusAccepted, "")
			for range 5 {
				stepActions(t, s)
			}
			requireOutcome(t, outcomeOf(t, s, cmd.CommandID), contracts.ActionStatusCompleted, "")
			e := s.Entity(id)
			if len(e.Inventory.Items) != 17 || e.Inventory.Capacity != 24 || e.Creature.CarryCapacity != 24 {
				t.Fatal(e.Inventory)
			}
		})
	}
}
