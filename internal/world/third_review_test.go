package world

import (
	"testing"

	c "symbios/generated/go/contracts"
)

// The mind is away for some days. Nothing goes off, in its chest no more than in its pack.
func TestAChestKeepsWhileItDozes(t *testing.T) {
	s := islandState(t)
	who := s.entities[pickUpActor]
	box := s.entities[put(t, s, "furniture.chest")]
	box.Inventory.Items = []c.ItemStack{{ItemType: "food.apple", Quantity: 20}, {ItemType: "food.fish", Quantity: 12}}
	giveItem(t, s, pickUpActor, "food.fish", 12)
	who.Creature.DozingSince = new(c.Tick(0))
	day := s.ticksFor(s.Clock.DayLengthMillis)
	for d := c.Tick(1); d <= 10; d++ {
		s.Tick = d * day
		NeedsSystem{}.Step(s, &StepOutput{})
	}
	if n := itemCount(box.Inventory, "food.apple") + itemCount(box.Inventory, "food.fish"); n != 32 || itemCount(who.Inventory, "food.fish") != 12 {
		t.Errorf("ten days asleep: %d of 32 are left in the chest, and %d of 12 in the pack", n, itemCount(who.Inventory, "food.fish"))
	}
}

// Nothing can be put where the finished tower will be, or it would grow into it,
// and the world could not be restored.
func TestNothingStandsWhereTheTowerWillBe(t *testing.T) {
	s := islandState(t)
	light := s.entities[lighthouse]
	box, err := s.bundle.entityBox(*light)
	if err != nil {
		t.Fatal(err)
	}
	stump := s.bundle.assets[light.AssetID].top
	if high := float64(box.max.Y-box.min.Y+1) * s.volume.Spec().BlockMeters; high < 13 || stump > 4 {
		t.Fatalf("the stump is %.1f m high, and keeps %.1f m free", stump, high)
	}
	who := s.entities[pickUpActor]
	who.Inventory.Items = nil
	giveItem(t, s, pickUpActor, "block.cobble", 30)
	nav, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	tried := false
	for z := box.min.Z; z <= box.max.Z && !tried; z++ {
		at := Cell{box.min.X - 1, box.min.Y, z}
		if !nav.Standable(at) {
			continue
		}
		who.Transform.Position = nav.Centre(at)
		for n := 0; at.Y <= box.min.Y+6; n++ { // it piles up blocks under its feet
			if o, _ := act(t, s, "cmd_pile0000"+itoa(n+10), c.ActionParams{BuildBlockParams: &c.BuildBlockParams{ItemType: "block.cobble", Cell: posOf(at)}}); o.Status != c.ActionStatusCompleted {
				t.Fatalf("rising at %v: %+v", at, o)
			}
			at.Y++
		}
		over := Cell{box.min.X, box.min.Y + 6, z}
		if o, _ := act(t, s, "cmd_over000001", c.ActionParams{BuildBlockParams: &c.BuildBlockParams{ItemType: "block.cobble", Cell: posOf(over)}}); o.Status != c.ActionStatusRejected {
			t.Errorf("a block over the stump, at %v: %+v", over, o)
		}
		tried = true
	}
	if !tried {
		t.Fatal("no place beside the stump")
	}
	requireRestores(t, s, "a pile beside the stump")
}
