package world

import (
	"fmt"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

// The cottage's opening objects (plan 6), in the fixed order the island sync
// numbers them: the door, the windows by x then z, the bed, the table and the
// lantern, from ent_000032 up.
var openingObjects = []struct {
	id   c.EntityID
	item c.Slug
}{
	{"ent_000032", "furniture.door"},
	{"ent_000033", "furniture.window"},
	{"ent_000034", "furniture.window"},
	{"ent_000035", "furniture.window"},
	{"ent_000036", "furniture.bed"},
	{"ent_000037", "furniture.table"},
	{"ent_000038", "furniture.lantern"},
	{"ent_letterbox", "furniture.letter_box"}, // no number, so it takes none from what is placed later
	{"ent_terminal", "furniture.terminal"},    // nor has this one
}

const (
	cottageDoor c.EntityID = "ent_000032"
	cottageBed  c.EntityID = "ent_000036"
)

// The cottage stands on the cabin's old footprint, anchored at (232, 29, 272):
// its plank floor is layer 29, so feet inside stand on layer 30, in columns
// x 233–238, z 273–280.
func insideCottage(p Cell) bool {
	return p.Y == 30 && p.X >= 233 && p.X <= 238 && p.Z >= 273 && p.Z <= 280
}

func TestIslandOpeningObjects(t *testing.T) {
	// NewState checks every placed object as a placement: each opening object
	// stands on a legal site.
	s := islandState(t)

	t.Run("objects", func(t *testing.T) {
		var windows []c.BlockPos
		for _, o := range openingObjects {
			e := s.Entity(o.id)
			if e == nil || e.PlacedItemType == nil || *e.PlacedItemType != o.item || e.Construction == nil {
				t.Fatalf("%s is %+v, want a placed %s", o.id, e, o.item)
			}
			if o.item == "furniture.window" {
				windows = append(windows, e.Construction.Anchor)
			}
		}
		if !slices.IsSortedFunc(windows, func(a, b c.BlockPos) int {
			if a.X != b.X {
				return int(a.X - b.X)
			}
			return int(a.Z - b.Z)
		}) {
			t.Fatalf("windows %v are not numbered by x, then z", windows)
		}
		placed := 0
		for _, id := range s.order {
			if s.entities[id].PlacedItemType != nil {
				placed++
			}
		}
		if placed != len(openingObjects) || s.Entity("ent_000020") != nil || s.Entity("ent_000039") != nil {
			t.Fatalf("%d placed objects, cabin %v, ent_000039 %v", placed, s.Entity("ent_000020"), s.Entity("ent_000039"))
		}
		bed := s.Entity(cottageBed)
		if !slices.Contains(bed.Affordances, c.ActionKindSleep) || !slices.Contains(bed.Affordances, c.ActionKindRest) {
			t.Fatalf("the bed affords %v", bed.Affordances)
		}
		door, err := s.bundle.entityBox(*s.Entity(cottageDoor))
		if err != nil || door.blocking || s.bundle.assets["furniture.door"].blocks {
			t.Fatalf("the door blocks walking: %+v %v", door, err)
		}
		if e := placeNearSpawn(t, s.Clone(), "cmd_place0001", "furniture.stool"); e.ID != "ent_000002" {
			t.Fatalf("the first placement is %s, want ent_000002", e.ID)
		}
	})

	t.Run("sleep_in_the_bed", func(t *testing.T) {
		s := islandState(t)
		if s.Entity(cottageDoor) == nil || s.Entity(cottageBed) == nil {
			t.Fatal("no door or bed")
		}
		door, err := s.bundle.entityBox(*s.Entity(cottageDoor))
		if err != nil {
			t.Fatal(err)
		}
		// The bed is out of sight from spawn, so the creature walks to the
		// floor beside it, then sleeps in it.
		bed := cottageBed
		beside := Cell{236, 30, 279}
		spec := s.volume.Spec()
		to := c.Vec3{X: spec.Origin.X + (float64(beside.X)+0.5)*spec.BlockMeters, Y: spec.Origin.Y + float64(beside.Y)*spec.BlockMeters,
			Z: spec.Origin.Z + (float64(beside.Z)+0.5)*spec.BlockMeters}
		walk := workCommand(s, "cmd_walkbed01", c.ActionParams{MoveToParams: &c.MoveToParams{Position: &to}})
		requireOutcome(t, s.SubmitAction(walk, &StepOutput{}), c.ActionStatusAccepted, "")
		through := false
		for range 3000 {
			stepActions(t, s)
			feet, _ := s.feetOf(s.Entity(pickUpActor))
			if feet.Y == door.min.Y && door.contains(feet) {
				through = true
			}
			if Terminal(outcomeOf(t, s, walk.CommandID).Status) {
				break
			}
		}
		requireOutcome(t, outcomeOf(t, s, walk.CommandID), c.ActionStatusCompleted, "")
		feet, _ := s.feetOf(s.Entity(pickUpActor))
		if !through || !insideCottage(feet) {
			t.Fatalf("walked to %v, through the doorway %t", feet, through)
		}
		sleep := workCommand(s, "cmd_sleepbed1", c.ActionParams{SleepParams: &c.SleepParams{TargetEntityID: &bed}})
		requireOutcome(t, s.SubmitAction(sleep, &StepOutput{}), c.ActionStatusAccepted, "")
		stepActions(t, s)
		requireOutcome(t, outcomeOf(t, s, sleep.CommandID), c.ActionStatusRunning, "")
		a := s.Entity(pickUpActor)
		if !a.Creature.Asleep || a.Activity == nil || a.Activity.TargetEntityID == nil || *a.Activity.TargetEntityID != bed {
			t.Fatalf("asleep %t, activity %+v", a.Creature.Asleep, a.Activity)
		}
		requireRestores(t, s, "asleep in the bed")
	})

	// Review Focus 4: the creature picks up the bed, an opening object
	// numbered above the counter, then places objects, before and after a
	// checkpoint. No entity ID is issued twice in that world: none is an ID
	// the opening held (the bed's included) or an earlier placement's.
	t.Run("ids_after_picking_up_the_bed", func(t *testing.T) {
		s := islandState(t)
		issued := map[c.EntityID]bool{}
		for _, id := range s.order {
			issued[id] = true
		}
		setItems(t, s, pickUpActor)
		placeCreature(t, s, pickUpActor, Cell{236, 30, 279})
		pickUpReady(t, s, s.Entity(cottageBed))
		o, _ := finishWork(t, s, workCommand(s, "cmd_pickup001", pickUpAction(cottageBed)))
		requireOutcome(t, o, c.ActionStatusCompleted, "")
		var got []c.EntityID
		place := func(i int, item c.Slug) {
			e := placeNearSpawn(t, s, fmt.Sprintf("cmd_place%04d", i), item)
			got = append(got, e.ID)
			if issued[e.ID] {
				t.Fatalf("placement %d issued %s again (placed so far %v)", i, e.ID, got)
			}
			issued[e.ID] = true
		}
		place(1, "furniture.stool")
		place(2, "furniture.window")
		place(3, "furniture.stool")
		s = requireRestores(t, s, "picked up the bed and placed three objects")
		place(4, "furniture.stool")
		place(5, "furniture.window")
		place(6, "furniture.stool")
		if !slices.Equal(got, []c.EntityID{"ent_000039", "ent_000040", "ent_000041", "ent_000042", "ent_000043", "ent_000044"}) {
			t.Fatalf("placed %v, want ent_000039 to ent_000044: the counter moves past the bed's ID and skips the live table and lantern", got)
		}
	})

	// Each kind of opening object can be picked up, which frees the floor cell
	// under it for digging. The creature stands inside, beside the object.
	for _, row := range []struct {
		item c.Slug
		id   c.EntityID
		feet Cell
	}{
		{"furniture.door", cottageDoor, Cell{235, 30, 273}},
		{"furniture.window", "ent_000033", Cell{234, 30, 278}},
		{"furniture.bed", cottageBed, Cell{236, 30, 279}},
		{"furniture.table", "ent_000037", Cell{236, 30, 276}},
		{"furniture.lantern", "ent_000038", Cell{234, 30, 279}},
	} {
		item := row.item
		t.Run(string(item), func(t *testing.T) {
			s := islandState(t)
			e := s.Entity(row.id)
			if e == nil || e.PlacedItemType == nil || *e.PlacedItemType != item {
				t.Fatalf("%s is %+v, want a placed %s", row.id, e, item)
			}
			setItems(t, s, pickUpActor)
			placeCreature(t, s, pickUpActor, row.feet)
			box, err := s.bundle.entityBox(*e)
			if err != nil {
				t.Fatal(err)
			}
			floor := posOf(Cell{box.min.X, box.min.Y - 1, box.min.Z})
			dig := digAction(floor.X, floor.Y, floor.Z)
			requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_dignow01", dig), &StepOutput{}), c.ActionStatusRejected, c.ActionReasonCodeWouldUnsupport)
			pickUpReady(t, s, e)
			o, _ := finishWork(t, s, workCommand(s, "cmd_pickup001", pickUpAction(row.id)))
			requireOutcome(t, o, c.ActionStatusCompleted, "")
			if s.Entity(row.id) != nil || !slices.Equal(items(s, pickUpActor), []c.ItemStack{stack(item, 1)}) {
				t.Fatalf("after pick-up: entity %v, pack %v", s.Entity(row.id), items(s, pickUpActor))
			}
			o, _ = finishWork(t, s, workCommand(s, "cmd_digafter1", dig))
			requireOutcome(t, o, c.ActionStatusCompleted, "")
			requireRestores(t, s, "picked up "+string(row.id)+" and dug under it")
		})
	}
}
