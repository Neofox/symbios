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
		if got := normalizeInventory(reversed, 32); !slices.Equal(got, step.want) {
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
	seventeen := make([]contracts.ItemStack, 17)
	for i := range seventeen {
		seventeen[i] = stack(contracts.Slug(fmt.Sprintf("test.item_%02d", i+1)), 1)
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
		{"a type total past 10000", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Inventory.MaxStack = 626 }, "inventory rules"},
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
		m.Inventory.MaxStack = 625 // 16 × 625 = 10000
		m.Recipes[0].DurationMillis = 120000
	}); err != nil {
		t.Fatalf("limits refused: %v", err)
	}
}
