package world

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

const (
	pickUpActor  c.EntityID = "ent_000001"
	pickUpSecond c.EntityID = "ent_second"
)

func pickUpAction(id c.EntityID) c.ActionParams {
	return c.ActionParams{PickUpParams: &c.PickUpParams{TargetEntityID: id}}
}

// giveItem adds n of item to id's pack as one canonical transfer.
func giveItem(t testing.TB, s *State, id c.EntityID, item c.Slug, n int64) {
	t.Helper()
	if _, ok := s.transferItems(s.Entity(id), nil, []c.ItemStack{stack(item, n)}); !ok {
		t.Fatalf("no room for %d %s on %s", n, item, id)
	}
}

// submitPlace places a carried item through the place action and returns the
// entity it created.
func submitPlace(t *testing.T, s *State, cmdID string, p c.PlaceParams) *c.Entity {
	t.Helper()
	o, out := finishWork(t, s, workCommand(s, cmdID, c.ActionParams{PlaceParams: &p}))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	for _, d := range out.Events {
		if e := d.Payload.EntityCreatedEvent; e != nil {
			return s.Entity(e.EntityID)
		}
	}
	t.Fatalf("%s created no entity", cmdID)
	return nil
}

// placeAt has the spawn creature carry item and place it at cell.
func placeAt(t *testing.T, s *State, cmdID string, item c.Slug, at Cell, turn c.QuarterTurns) *c.Entity {
	t.Helper()
	giveItem(t, s, pickUpActor, item, 1)
	return submitPlace(t, s, cmdID, c.PlaceParams{ItemType: item, Cell: posOf(at), Rotation: turn})
}

// findPlacement returns the first legal placement of a carried item, other
// than skip, in a fixed search around the actor, as TestW6IslandPlacements
// finds one.
func findPlacement(t *testing.T, s *State, item c.Slug, skip *c.BlockPos) c.PlaceParams {
	t.Helper()
	actor := s.Entity(pickUpActor)
	feet, _ := s.feetOf(actor)
	for turn := range c.QuarterTurns(4) {
		for z := feet.Z - 3; z <= feet.Z+3; z++ {
			for x := feet.X - 3; x <= feet.X+3; x++ {
				p := c.PlaceParams{ItemType: item, Cell: posOf(Cell{x, feet.Y, z}), Rotation: turn}
				if skip != nil && p.Cell == *skip {
					continue
				}
				if _, why := s.planPlacement(actor, p); why == "" {
					return p
				}
			}
		}
	}
	t.Fatalf("no legal placement of %s near %v", item, feet)
	return c.PlaceParams{}
}

// placeNearSpawn has the spawn creature carry item and place it at the first
// legal cell of the search.
func placeNearSpawn(t *testing.T, s *State, cmdID string, item c.Slug) *c.Entity {
	t.Helper()
	giveItem(t, s, pickUpActor, item, 1)
	return submitPlace(t, s, cmdID, findPlacement(t, s, item, nil))
}

// addCreature inserts a second creature, a copy of the spawn creature
// standing at feet, as workshop_observe_test.go inserts extra entities.
func addCreature(t *testing.T, s *State, id c.EntityID, feet Cell) {
	t.Helper()
	e := copyEntity(*s.Entity(pickUpActor))
	e.ID = id
	if err := s.Insert(e); err != nil {
		t.Fatal(err)
	}
	placeCreature(t, s, id, feet)
}

func commandFor(s *State, id string, creature c.EntityID, action c.ActionParams) c.ActionCommand {
	cmd := workCommand(s, id, action)
	cmd.CreatureID = creature
	return cmd
}

// pickUpReady checks that the actor sees target, reaches it and has room
// for it, so a refusal of a later code cannot come from an earlier rule.
func pickUpReady(t *testing.T, s *State, target *c.Entity) {
	t.Helper()
	actor := s.Entity(pickUpActor)
	if !slices.ContainsFunc(mustObserve(t, s, pickUpActor).VisibleEntities, func(v c.ObservedEntity) bool { return v.EntityID == target.ID }) {
		t.Fatalf("%s is hidden", target.ID)
	}
	box, err := s.bundle.entityBox(*target)
	if err != nil || !s.inHarvestReach(actor.Transform.Position, c.ActionKindPickUp, box) {
		t.Fatalf("%s is out of reach: %v", target.ID, err)
	}
	if _, _, why := s.planTransfer(actor, nil, []c.ItemStack{stack(*target.PlacedItemType, 1)}); why != "" {
		t.Fatalf("no room for %s: %s", target.ID, why)
	}
}

func TestPickUpReturnsEachObject(t *testing.T) {
	for _, item := range []c.Slug{"furniture.stool", "furniture.window", "material.torch", "material.candle", "station.workbench"} {
		t.Run(string(item), func(t *testing.T) {
			s := islandState(t)
			setItems(t, s, pickUpActor)
			e := placeNearSpawn(t, s, "cmd_place0001", item)
			id := e.ID
			box, err := s.bundle.entityBox(*e)
			if err != nil {
				t.Fatal(err)
			}
			support := posOf(Cell{box.min.X, box.min.Y - 1, box.min.Z})
			dig := digAction(support.X, support.Y, support.Z)
			// While the object stands, its floor cell carries it.
			requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_dignow01", dig), &StepOutput{}), c.ActionStatusRejected, c.ActionReasonCodeWouldUnsupport)
			if targets, ok := actionTargets(mustObserve(t, s, pickUpActor), c.ActionKindPickUp); !ok || !slices.Equal(targets, []c.EntityID{id}) {
				t.Fatalf("pick_up offers %v, want %s", targets, id)
			}

			cmd := workCommand(s, "cmd_pickup001", pickUpAction(id))
			o, out := finishWork(t, s, cmd)
			requireOutcome(t, o, c.ActionStatusCompleted, "")
			if *o.EndedTick-*o.StartedTick+1 != s.ticksFor(pickUpMillis) {
				t.Fatalf("picked up in %d ticks", *o.EndedTick-*o.StartedTick+1)
			}
			// One entity_removed, then the item's inventory_changed, then completed.
			if len(out.Events) != 3 {
				t.Fatalf("%d drafts on the completing tick: %+v", len(out.Events), out.Events)
			}
			for _, d := range out.Events {
				wireDraft(t, s, d)
				if d.ActorID == nil || *d.ActorID != pickUpActor || d.CorrelationID == nil || *d.CorrelationID != c.CorrelationID(cmd.CommandID) {
					t.Fatalf("draft not caused by %s: %+v", cmd.CommandID, d)
				}
			}
			removed := out.Events[0]
			if r := removed.Payload.EntityRemovedEvent; r == nil || r.EntityID != id || r.Reason != c.EntityRemovalReasonPickedUp ||
				!slices.Equal(removed.SubjectIDs, []c.EntityID{pickUpActor, id}) {
				t.Fatalf("first draft %+v, want %s removed for picked_up", removed, id)
			}
			if got := out.Events[1].Payload.InventoryChangedEvent; got == nil || *got != (c.InventoryChangedEvent{EntityID: pickUpActor, ItemType: item, Delta: 1, QuantityAfter: 1}) {
				t.Fatalf("second draft %+v, want +1 %s", out.Events[1].Payload, item)
			}
			if a := out.Events[2].Payload.ActionStatusChangedEvent; a == nil || a.Status != c.ActionStatusCompleted {
				t.Fatalf("third draft %+v", out.Events[2].Payload)
			}
			if s.Entity(id) != nil || !slices.Equal(items(s, pickUpActor), []c.ItemStack{stack(item, 1)}) {
				t.Fatalf("after pick-up: entity %v, pack %v", s.Entity(id), items(s, pickUpActor))
			}
			obs := mustObserve(t, s, pickUpActor)
			if slices.ContainsFunc(obs.VisibleEntities, func(v c.ObservedEntity) bool { return v.EntityID == id }) {
				t.Fatal("the picked-up object is still observed")
			}
			if _, ok := actionTargets(obs, c.ActionKindPickUp); ok {
				t.Fatal("pick_up offered with nothing to pick up")
			}
			o, _ = finishWork(t, s, workCommand(s, "cmd_digafter1", dig))
			requireOutcome(t, o, c.ActionStatusCompleted, "")
			requireRestores(t, s, "picked up and dug")
		})
	}
}

// pickUpRefusalRow sets up one refusal on the island and returns the target.
// removeRefuses marks a case State.Remove itself refuses, which admission
// must catch before completion could call it.
type pickUpRefusalRow struct {
	name          string
	want          c.ActionReasonCode
	removeRefuses bool
	setup         func(t *testing.T, s *State) c.EntityID
}

// The island spawn's feet are at {257, 29, 261} on a flat plateau: every
// column of x 252–265 and z 256–263 has its floor at y 28. The stool stands
// two cells east of the spawn, 0.75 m from the creature.
var pickUpStool = Cell{259, 29, 261}

var pickUpRefusals = []pickUpRefusalRow{
	{"behind_wall", c.ActionReasonCodeUnknownTarget, false, func(t *testing.T, s *State) c.EntityID {
		e := placeAt(t, s, "cmd_place0001", "furniture.stool", pickUpStool, 0)
		for y := 29; y <= 34; y++ {
			for z := 258; z <= 264; z++ {
				writeCell(s, Cell{258, y, z}, bt.Stone)
			}
		}
		actor := s.Entity(pickUpActor)
		box, _ := s.bundle.entityBox(*e)
		if slices.ContainsFunc(s.visibleEntities(*actor), func(v c.ObservedEntity) bool { return v.EntityID == e.ID }) ||
			!s.inHarvestReach(actor.Transform.Position, c.ActionKindPickUp, box) {
			t.Fatal("the wall does not hide a stool within reach")
		}
		return e.ID
	}},
	{"oak", c.ActionReasonCodeNotPickable, false, func(t *testing.T, s *State) c.EntityID { return "ent_000011" }},
	{"pond", c.ActionReasonCodeNotPickable, false, func(t *testing.T, s *State) c.EntityID {
		placeCreature(t, s, pickUpActor, Cell{294, 21, 270})
		return "ent_000014"
	}},
	{"creature", c.ActionReasonCodeNotPickable, false, func(t *testing.T, s *State) c.EntityID {
		addCreature(t, s, pickUpSecond, Cell{259, 29, 261})
		return pickUpSecond
	}},
	{"itself", c.ActionReasonCodeNotPickable, false, func(t *testing.T, s *State) c.EntityID { return pickUpActor }},
	{"three_metres", c.ActionReasonCodeTargetOutOfRange, false, func(t *testing.T, s *State) c.EntityID {
		e := placeAt(t, s, "cmd_place0001", "furniture.stool", pickUpStool, 0)
		placeCreature(t, s, pickUpActor, Cell{265, 29, 261})
		if !slices.ContainsFunc(mustObserve(t, s, pickUpActor).VisibleEntities, func(v c.ObservedEntity) bool { return v.EntityID == e.ID }) {
			t.Fatal("the distant stool is hidden")
		}
		return e.ID
	}},
	{"full_pack", c.ActionReasonCodeInventoryFull, false, func(t *testing.T, s *State) c.EntityID {
		e := placeAt(t, s, "cmd_place0001", "furniture.stool", pickUpStool, 0)
		full := make([]c.ItemStack, 16)
		for i := range full {
			full[i] = stack("block.stone", s.bundle.manifest.Inventory.MaxStack)
		}
		setItems(t, s, pickUpActor, full...)
		if err := s.bundle.checkInventory(*s.Entity(pickUpActor)); err != nil {
			t.Fatal(err)
		}
		return e.ID
	}},
	{"running_kiln", c.ActionReasonCodeJobPending, true, func(t *testing.T, s *State) c.EntityID {
		return pendingKiln(t, s, c.StationJobStateRunning)
	}},
	{"ready_kiln", c.ActionReasonCodeJobPending, true, func(t *testing.T, s *State) c.EntityID {
		return pendingKiln(t, s, c.StationJobStateReady)
	}},
	// The table is ordered: a kiln with a batch that is also out of reach, or
	// that would not fit the pack, gets the earlier code.
	{"running_kiln_out_of_reach", c.ActionReasonCodeTargetOutOfRange, true, func(t *testing.T, s *State) c.EntityID {
		id := pendingKiln(t, s, c.StationJobStateRunning)
		placeCreature(t, s, pickUpActor, Cell{265, 29, 261})
		actor, kiln := s.Entity(pickUpActor), s.Entity(id)
		box, _ := s.bundle.entityBox(*kiln)
		if !slices.ContainsFunc(mustObserve(t, s, pickUpActor).VisibleEntities, func(v c.ObservedEntity) bool { return v.EntityID == id }) ||
			s.inHarvestReach(actor.Transform.Position, c.ActionKindPickUp, box) {
			t.Fatal("the kiln is hidden or within reach")
		}
		return id
	}},
	{"running_kiln_full_pack", c.ActionReasonCodeInventoryFull, true, func(t *testing.T, s *State) c.EntityID {
		id := pendingKiln(t, s, c.StationJobStateRunning)
		full := make([]c.ItemStack, 16)
		for i := range full {
			full[i] = stack("block.stone", s.bundle.manifest.Inventory.MaxStack)
		}
		setItems(t, s, pickUpActor, full...)
		return id
	}},
	{"resting_creature", c.ActionReasonCodeInUse, false, func(t *testing.T, s *State) c.EntityID {
		e := placeAt(t, s, "cmd_place0001", "furniture.stool", pickUpStool, 0)
		addCreature(t, s, pickUpSecond, Cell{261, 29, 261})
		rest := commandFor(s, "cmd_rest0001", pickUpSecond, c.ActionParams{RestParams: &c.RestParams{DurationMillis: 60000, TargetEntityID: &e.ID}})
		requireOutcome(t, s.SubmitAction(rest, &StepOutput{}), c.ActionStatusAccepted, "")
		stepActions(t, s)
		requireOutcome(t, outcomeOf(t, s, rest.CommandID), c.ActionStatusRunning, "")
		pickUpReady(t, s, e)
		return e.ID
	}},
	// The cottage's bed, with a second creature asleep in it.
	{"sleeping_creature", c.ActionReasonCodeInUse, false, func(t *testing.T, s *State) c.EntityID {
		bed := cottageBed
		placeCreature(t, s, pickUpActor, Cell{236, 30, 276})
		addCreature(t, s, pickUpSecond, Cell{236, 30, 279})
		sleep := commandFor(s, "cmd_sleep0001", pickUpSecond, c.ActionParams{SleepParams: &c.SleepParams{TargetEntityID: &bed}})
		requireOutcome(t, s.SubmitAction(sleep, &StepOutput{}), c.ActionStatusAccepted, "")
		stepActions(t, s)
		requireOutcome(t, outcomeOf(t, s, sleep.CommandID), c.ActionStatusRunning, "")
		if !s.Entity(pickUpSecond).Creature.Asleep {
			t.Fatal("the second creature is awake")
		}
		pickUpReady(t, s, s.Entity(bed))
		return bed
	}},
	{"reserved_workbench", c.ActionReasonCodeInUse, true, func(t *testing.T, s *State) c.EntityID {
		e := placeAt(t, s, "cmd_place0001", "station.workbench", Cell{258, 29, 260}, 1)
		addCreature(t, s, pickUpSecond, Cell{260, 29, 261})
		setItems(t, s, pickUpSecond, stack("block.plank", 4), stack("material.twig", 2))
		craft := commandFor(s, "cmd_craft001", pickUpSecond, c.ActionParams{CraftParams: &c.CraftParams{RecipeID: "recipe.stool", StationEntityID: &e.ID}})
		requireOutcome(t, s.SubmitAction(craft, &StepOutput{}), c.ActionStatusAccepted, "")
		pickUpReady(t, s, e)
		return e.ID
	}},
}

// pendingKiln places a kiln and gives it a paid batch in state.
func pendingKiln(t *testing.T, s *State, state c.StationJobState) c.EntityID {
	t.Helper()
	e := placeNearSpawn(t, s, "cmd_place0001", "station.kiln")
	e.Job = &c.StationJob{RecipeID: "recipe.fire_brick", LoadCommandID: "cmd_load0001", LoadedTick: s.Tick, DueTick: s.Tick + 600, State: state}
	pickUpReady(t, s, e)
	return e.ID
}

// refusePickUp runs one row: admission refuses with the row's code and
// changes neither the target nor the pack.
func refusePickUp(t *testing.T, row pickUpRefusalRow) c.ActionOutcome {
	t.Helper()
	s := islandState(t)
	target := row.setup(t, s)
	before := s.Clone()
	if row.removeRefuses && before.Clone().Remove(target) {
		t.Fatalf("State.Remove accepts %s", target)
	}
	if targets, _ := actionTargets(mustObserve(t, s, pickUpActor), c.ActionKindPickUp); slices.Contains(targets, target) {
		t.Fatalf("observation offers %s to pick up", target)
	}
	var out StepOutput
	o := s.SubmitAction(workCommand(s, "cmd_pickup001", pickUpAction(target)), &out)
	requireOutcome(t, o, c.ActionStatusRejected, row.want)
	if !reflect.DeepEqual(s.Entity(target), before.Entity(target)) || !reflect.DeepEqual(items(s, pickUpActor), items(before, pickUpActor)) ||
		s.nextEntity != before.nextEntity || !slices.Equal(s.order, before.order) {
		t.Fatal("a refused pick-up changed the world")
	}
	for _, d := range out.Events {
		if d.Payload.EntityRemovedEvent != nil || d.Payload.InventoryChangedEvent != nil {
			t.Fatalf("a refused pick-up drafted %+v", d.Payload)
		}
	}
	return o
}

func TestPickUpRefusals(t *testing.T) {
	codes := map[c.ActionReasonCode]bool{}
	for _, row := range pickUpRefusals {
		codes[row.want] = true
		t.Run(string(row.want)+"/"+row.name, func(t *testing.T) { refusePickUp(t, row) })
	}
	if len(codes) != 6 {
		t.Fatalf("%d refusal codes covered, want 6", len(codes))
	}
	// Completion re-runs admission: a creature that sits down on the stool
	// while it is being picked up keeps it, and Remove is never reached.
	t.Run("in_use/at_completion", func(t *testing.T) {
		s := islandState(t)
		e := placeAt(t, s, "cmd_place0001", "furniture.stool", pickUpStool, 0)
		addCreature(t, s, pickUpSecond, Cell{261, 29, 261})
		cmd := workCommand(s, "cmd_pickup001", pickUpAction(e.ID))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), c.ActionStatusAccepted, "")
		stepActions(t, s)
		rest := commandFor(s, "cmd_rest0001", pickUpSecond, c.ActionParams{RestParams: &c.RestParams{DurationMillis: 60000, TargetEntityID: &e.ID}})
		requireOutcome(t, s.SubmitAction(rest, &StepOutput{}), c.ActionStatusAccepted, "")
		for range 40 {
			stepActions(t, s)
		}
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), c.ActionStatusFailed, c.ActionReasonCodeInUse)
		if s.Entity(e.ID) == nil || len(items(s, pickUpActor)) != 2 {
			t.Fatal("a failed pick-up took the stool")
		}
	})
	// The actor's own cursor does not hold the object against it: a pick-up
	// that supersedes its own rest on the stool, or its own craft at the
	// workbench, is admitted. Acceptance replaces that cursor, so State.Remove
	// finds no reservation at completion and the object comes back.
	ownCursor := func(t *testing.T, item c.Slug, at Cell, turn c.QuarterTurns, prior func(s *State, id c.EntityID) c.ActionCommand) {
		s := islandState(t)
		setItems(t, s, pickUpActor)
		e := placeAt(t, s, "cmd_place0001", item, at, turn)
		first := prior(s, e.ID)
		requireOutcome(t, s.SubmitAction(first, &StepOutput{}), c.ActionStatusAccepted, "")
		stepActions(t, s)
		requireOutcome(t, outcomeOf(t, s, first.CommandID), c.ActionStatusRunning, "")
		pick := workCommand(s, "cmd_pickup001", pickUpAction(e.ID))
		pick.SupersedesCommandID = &first.CommandID
		o, _ := finishWork(t, s, pick)
		requireOutcome(t, outcomeOf(t, s, first.CommandID), c.ActionStatusCancelled, c.ActionReasonCodeSuperseded)
		requireOutcome(t, o, c.ActionStatusCompleted, "")
		if s.Entity(e.ID) != nil || itemCount(s.Entity(pickUpActor).Inventory, item) != 1 {
			t.Fatalf("after pick-up: entity %v, pack %v", s.Entity(e.ID), items(s, pickUpActor))
		}
		requireRestores(t, s, "picked up after "+string(first.CommandID))
	}
	t.Run("own_rest", func(t *testing.T) {
		ownCursor(t, "furniture.stool", pickUpStool, 0, func(s *State, id c.EntityID) c.ActionCommand {
			return workCommand(s, "cmd_rest0001", c.ActionParams{RestParams: &c.RestParams{DurationMillis: 60000, TargetEntityID: &id}})
		})
	})
	t.Run("own_craft", func(t *testing.T) {
		ownCursor(t, "station.workbench", Cell{258, 29, 260}, 1, func(s *State, id c.EntityID) c.ActionCommand {
			setItems(t, s, pickUpActor, stack("block.plank", 4), stack("material.twig", 2))
			if s.Entity(id).Job != nil {
				t.Fatal("the workbench holds a job")
			}
			return workCommand(s, "cmd_craft001", c.ActionParams{CraftParams: &c.CraftParams{RecipeID: "recipe.stool", StationEntityID: &id}})
		})
	})
}

// pickUpScenario reuses a row of the pick-up refusal table.
func pickUpScenario(name string) reasonScenario {
	return reasonScenario{"pick_up/" + name, func(t *testing.T) c.ActionOutcome {
		for _, row := range pickUpRefusals {
			if row.name == name {
				return refusePickUp(t, row)
			}
		}
		t.Fatalf("no pick-up refusal named %s", name)
		return c.ActionOutcome{}
	}}
}

// Picking up an opening object numbered above the counter must not let
// the counter issue its ID again.
func TestPickUpNeverReissuesIDs(t *testing.T) {
	s := islandState(t)
	setItems(t, s, pickUpActor, stack("furniture.stool", 1))
	putWorkshopObject(t, s, "ent_000040", "furniture.stool", pickUpStool, 0)
	o, _ := finishWork(t, s, workCommand(s, "cmd_pickup001", pickUpAction("ent_000040")))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	if s.Entity("ent_000040") != nil || s.nextEntity != 40 {
		t.Fatalf("counter %d after picking up ent_000040", s.nextEntity)
	}
	// The checkpoint carries the moved counter.
	s = requireRestores(t, s, "picked up ent_000040")
	first := submitPlace(t, s, "cmd_place0001", c.PlaceParams{ItemType: "furniture.stool", Cell: posOf(pickUpStool)})
	second := submitPlace(t, s, "cmd_place0002", c.PlaceParams{ItemType: "furniture.stool", Cell: posOf(Cell{259, 29, 259})})
	if first.ID != "ent_000041" || second.ID != "ent_000042" {
		t.Fatalf("placed %s and %s, want ent_000041 and ent_000042", first.ID, second.ID)
	}
	// A removal below the counter leaves it alone.
	o, _ = finishWork(t, s, workCommand(s, "cmd_pickup002", pickUpAction(first.ID)))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	if s.nextEntity != 42 {
		t.Fatalf("counter %d after picking up %s", s.nextEntity, first.ID)
	}
	requireRestores(t, s, "picked up below the counter")
}

func TestPickUpReplaceElsewhere(t *testing.T) {
	s := islandState(t)
	setItems(t, s, pickUpActor)
	window := placeNearSpawn(t, s, "cmd_place0001", "furniture.window")
	old := *window
	o, _ := finishWork(t, s, workCommand(s, "cmd_pickup001", pickUpAction(old.ID)))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	again := submitPlace(t, s, "cmd_place0002", findPlacement(t, s, "furniture.window", &old.Construction.Anchor))
	if again.ID == old.ID || again.Construction.Anchor == old.Construction.Anchor || *again.PlacedItemType != "furniture.window" || len(items(s, pickUpActor)) != 0 {
		t.Fatalf("placed %s at %v after picking up %s at %v", again.ID, again.Construction.Anchor, old.ID, old.Construction.Anchor)
	}
}

// pickUpRun places a stool, picks it up and steps on, hashing every tick.
// A checkpoint taken mid-action, when mid is set, restores and continues
// in place of the original.
func pickUpRun(t *testing.T, mid bool) []string {
	s := islandState(t)
	stool := placeAt(t, s, "cmd_place0001", "furniture.stool", pickUpStool, 0)
	cmd := workCommand(s, "cmd_pickup001", pickUpAction(stool.ID))
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), c.ActionStatusAccepted, "")
	var hashes []string
	for i := range 40 {
		if mid && i == 12 {
			requireOutcome(t, outcomeOf(t, s, cmd.CommandID), c.ActionStatusRunning, "")
			if a := s.Entity(pickUpActor).Activity; a == nil || a.Kind != c.ActionKindPickUp || a.TargetEntityID == nil || *a.TargetEntityID != stool.ID {
				t.Fatalf("activity %+v mid pick-up", a)
			}
			s = requireRestores(t, s, "mid pick-up")
		}
		stepActions(t, s)
		hashes = append(hashes, hash(t, s))
	}
	requireOutcome(t, outcomeOf(t, s, cmd.CommandID), c.ActionStatusCompleted, "")
	if s.Entity(stool.ID) != nil || itemCount(s.Entity(pickUpActor).Inventory, "furniture.stool") != 1 {
		t.Fatal("the stool was not picked up")
	}
	return hashes
}

func TestPickUpDeterministic(t *testing.T) {
	a, b, restored := pickUpRun(t, false), pickUpRun(t, false), pickUpRun(t, true)
	for i := range a {
		if a[i] != b[i] || a[i] != restored[i] {
			t.Fatalf("hashes differ at step %d", i+1)
		}
	}
}

func TestPickUpBundleDuration(t *testing.T) {
	m, w := bt.Island(t)
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	i := slices.IndexFunc(m.Actions, func(a c.ActionDefinition) bool { return a.Kind == c.ActionKindPickUp })
	if i < 0 {
		t.Fatal("the island defines no pick_up")
	}
	m.Actions[i].MaxDurationMillis = pickUpMillis - 1
	if _, err := NewBundle(m, cat, w, testBundleID); err == nil {
		t.Fatalf("a %d ms pick_up definition was accepted", pickUpMillis-1)
	}
}

func TestPickUpBundleTarget(t *testing.T) {
	m, w := bt.Island(t)
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	i := slices.IndexFunc(m.Actions, func(a c.ActionDefinition) bool { return a.Kind == c.ActionKindPickUp })
	if i < 0 || m.Actions[i].MaxDurationMillis < pickUpMillis {
		t.Fatal("the island's pick_up definition")
	}
	m.Actions[i].Target = c.ActionTargetKindCell
	// compileWorkshop's own refusal, not an earlier one.
	if _, err := NewBundle(m, cat, w, testBundleID); err == nil || !strings.Contains(err.Error(), "invalid pick_up target or duration") {
		t.Fatalf("a pick_up definition targeting a cell: %v", err)
	}
}

// Two creatures pick up the same stool. The first takes it; the second,
// admitted while it stood, fails at completion because the stool is gone,
// across a checkpoint taken in between.
func TestPickUpSameStoolTwice(t *testing.T) {
	s := islandState(t)
	stool := placeAt(t, s, "cmd_place0001", "furniture.stool", pickUpStool, 0)
	addCreature(t, s, pickUpSecond, Cell{261, 29, 261})
	setItems(t, s, pickUpSecond)
	first := workCommand(s, "cmd_pickup001", pickUpAction(stool.ID))
	requireOutcome(t, s.SubmitAction(first, &StepOutput{}), c.ActionStatusAccepted, "")
	for range 5 {
		stepActions(t, s)
	}
	second := commandFor(s, "cmd_pickup002", pickUpSecond, pickUpAction(stool.ID))
	requireOutcome(t, s.SubmitAction(second, &StepOutput{}), c.ActionStatusAccepted, "")
	for !Terminal(outcomeOf(t, s, first.CommandID).Status) {
		stepActions(t, s)
	}
	requireOutcome(t, outcomeOf(t, s, first.CommandID), c.ActionStatusCompleted, "")
	requireOutcome(t, outcomeOf(t, s, second.CommandID), c.ActionStatusRunning, "")
	if s.Entity(stool.ID) != nil || itemCount(s.Entity(pickUpActor).Inventory, "furniture.stool") != 1 {
		t.Fatal("the first pick-up did not take the stool")
	}
	s = requireRestores(t, s, "between the two pick-ups")
	for range 40 {
		stepActions(t, s)
	}
	requireOutcome(t, outcomeOf(t, s, second.CommandID), c.ActionStatusFailed, c.ActionReasonCodeUnknownTarget)
	if len(items(s, pickUpSecond)) != 0 {
		t.Fatal("the second creature took a stool")
	}
}
