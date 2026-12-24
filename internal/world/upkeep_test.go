package world

import (
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

// A knife cuts thirty times. It tells how worn it is, survives a save, and is
// gone after the last cut. The next one is as good as new.
func TestAToolWearsOut(t *testing.T) {
	s := islandState(t)
	who := s.entities[pickUpActor]
	giveItem(t, s, pickUpActor, "tool.spade", 2)
	cmd := workCommand(s, "cmd_wear00001", c.ActionParams{DigParams: &c.DigParams{ToolItemType: new(c.Slug("tool.spade"))}})
	lasts := int64(80)
	for i := int64(1); i < lasts; i++ {
		s.wears(who, cmd, &StepOutput{})
	}
	if w := who.Creature.Wear; len(w) != 1 || w[0] != (c.ToolWear{ItemType: "tool.spade", Used: 79, Lasts: 80}) || itemCount(who.Inventory, "tool.spade") != 2 {
		t.Fatalf("before the last time: %+v", w)
	}
	requireRestores(t, s, "a worn spade")
	other := s.Clone()
	out := &StepOutput{}
	s.wears(who, cmd, out)
	if who.Creature.Wear != nil || itemCount(who.Inventory, "tool.spade") != 1 || len(out.Events) != 2 || out.Events[1].Payload.ToolWornOutEvent == nil {
		t.Fatalf("after it: %+v, and %+v", who.Creature.Wear, out.Events)
	}
	if itemCount(other.entities[pickUpActor].Inventory, "tool.spade") != 2 || other.entities[pickUpActor].Creature.Wear[0].Used != 79 {
		t.Error("a clone shares the wear")
	}
	s.wears(who, cmd, out)
	if who.Creature.Wear[0].Used != 1 {
		t.Errorf("the next one: %+v", who.Creature.Wear)
	}
	// What is not named does not wear, nor what lasts for ever.
	s.wears(who, workCommand(s, "cmd_wear00002", c.ActionParams{DigParams: &c.DigParams{}}), out)
	giveItem(t, s, pickUpActor, "tool.flute", 1)
	s.wears(who, workCommand(s, "cmd_wear00003", c.ActionParams{PlayParams: &c.PlayParams{ItemType: "tool.flute"}}), out)
	if len(who.Creature.Wear) != 1 || who.Creature.Wear[0].Used != 1 {
		t.Errorf("now %+v", who.Creature.Wear)
	}
}

// Digging with a spade wears it through the kernel, once a block.
func TestDiggingWearsTheSpade(t *testing.T) {
	s := islandState(t)
	giveItem(t, s, pickUpActor, "tool.spade", 1)
	who := s.entities[pickUpActor]
	at, _ := cellAt(s.volume, who.Transform.Position)
	o, _ := act(t, s, "cmd_dig0000001", c.ActionParams{DigParams: &c.DigParams{Cell: posOf(Cell{at.X + 2, at.Y - 1, at.Z}), ToolItemType: new(c.Slug("tool.spade"))}})
	if o.Status != c.ActionStatusCompleted || len(who.Creature.Wear) != 1 || who.Creature.Wear[0].Used != 1 {
		t.Fatalf("%+v: %+v", o, who.Creature.Wear)
	}
}

// Every morning fresh food goes off, by its kind, half as fast in a chest, and
// becomes scraps. What keeps, keeps. The same morning gives the same loss.
func TestFoodGoesOff(t *testing.T) {
	s := islandState(t)
	who := s.entities[pickUpActor]
	giveItem(t, s, pickUpActor, "food.fish", 10)
	giveItem(t, s, pickUpActor, "food.apple", 10)
	giveItem(t, s, pickUpActor, "food.jam", 10)
	id := put(t, s, "furniture.chest")
	box := s.entities[id]
	box.Inventory.Items = []c.ItemStack{{ItemType: "food.fish", Quantity: 12}, {ItemType: "food.nut", Quantity: 4}}
	berries := itemCount(who.Inventory, "food.berry")
	day := s.ticksFor(s.Clock.DayLengthMillis)
	morning := func(s *State, days c.Tick) []EventDraft {
		out := &StepOutput{}
		s.Tick = days * day
		NeedsSystem{}.Step(s, out)
		if out.Err != nil {
			t.Fatal(out.Err)
		}
		return out.Events
	}
	s.Tick = day/2 - day/2%600
	NeedsSystem{}.Step(s, &StepOutput{})
	twin := s.Clone()
	if itemCount(who.Inventory, "food.fish") != 10 {
		t.Error("fish went off at another hour")
	}
	events := morning(s, 1)
	morning(twin, 1)
	if n := itemCount(who.Inventory, "food.fish"); n != 5 {
		t.Errorf("of ten fish %d are left", n)
	}
	if n := itemCount(who.Inventory, "food.apple"); n != 9 {
		t.Errorf("of ten apples %d are left", n)
	}
	if itemCount(who.Inventory, "food.jam") != 10 || itemCount(box.Inventory, "food.nut") != 4 {
		t.Error("jam or nuts went off")
	}
	if n := itemCount(box.Inventory, "food.fish"); n != 9 || itemCount(box.Inventory, "material.scraps") != 3 {
		t.Errorf("of twelve fish in the chest %d are left: %+v", n, box.Inventory.Items)
	}
	if want := 5 + 1 + berries - itemCount(who.Inventory, "food.berry"); itemCount(who.Inventory, "material.scraps") != want {
		t.Errorf("%d scraps, want %d", itemCount(who.Inventory, "material.scraps"), want)
	}
	told := 0
	for _, e := range events {
		if e.Payload.FoodSpoiledEvent != nil {
			told++
		}
	}
	if told != 2 {
		t.Errorf("it was told of %d times", told)
	}
	if mustHash(t, s) != mustHash(t, twin) {
		t.Error("the same morning took something else")
	}
	requireRestores(t, s, "after a morning")
	for d := c.Tick(2); d < 40; d++ {
		morning(s, d)
	}
	if itemCount(who.Inventory, "food.fish") != 0 || itemCount(who.Inventory, "food.apple") != 0 || itemCount(who.Inventory, "food.jam") != 10 {
		t.Errorf("after forty days: %+v", who.Inventory.Items)
	}
}

// Without its mind a body dozes, and what it carries keeps.
func TestNothingGoesOffWhileItDozes(t *testing.T) {
	s := islandState(t)
	who := s.entities[pickUpActor]
	giveItem(t, s, pickUpActor, "food.fish", 10)
	who.Creature.DozingSince = new(c.Tick(0))
	s.Tick = s.ticksFor(s.Clock.DayLengthMillis)
	s.goesOff(who, &StepOutput{})
	if itemCount(who.Inventory, "food.fish") != 10 {
		t.Error("fish went off")
	}
}

// Four hens lay some eggs in a day, never more than four lying about, and each
// can be picked up. Nothing else on the island changes for them.
func TestHensLayEggs(t *testing.T) {
	s := islandState(t)
	k, err := NewKernel(s, []System{AnimalSystem{}, ActionSystem{}})
	if err != nil {
		t.Fatal(err)
	}
	laid := []c.EntityID{}
	for range 300_000 {
		out, err := k.Step(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range out.Events {
			if p := e.Payload.EntityCreatedEvent; p != nil {
				laid = append(laid, p.EntityID)
			}
		}
	}
	if len(laid) == 0 || len(laid) > 4 {
		t.Fatalf("they laid %v", laid)
	}
	requireRestores(t, s, "with eggs")
	egg := s.entities[laid[0]]
	placeBeside(t, s, egg, 1)
	o, _ := act(t, s, "cmd_egg0000001", c.ActionParams{PickUpParams: &c.PickUpParams{TargetEntityID: egg.ID}})
	if o.Status != c.ActionStatusCompleted || itemCount(s.entities[pickUpActor].Inventory, "food.egg") != 1 {
		t.Errorf("%s: %+v", egg.ID, o)
	}
	if slices.Contains(s.order, egg.ID) {
		t.Error("the egg still lies there")
	}
}
