package world

import (
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func breakIce(item c.Slug, body c.WaterBodyID, at c.BlockPos) c.ActionParams {
	return c.ActionParams{BreakIceParams: &c.BreakIceParams{ItemType: item, Source: c.WaterSource{BodyID: body, Cell: at}}}
}

func drinkFrom(body c.WaterBodyID, at c.BlockPos) c.ActionParams {
	return c.ActionParams{DrinkParams: &c.DrinkParams{Source: &c.WaterSource{BodyID: body, Cell: at}}}
}

// act runs one action to its end and returns how it ended and all that it drafted.
func act(t *testing.T, s *State, id string, p c.ActionParams) (c.ActionOutcome, []EventDraft) {
	t.Helper()
	cmd, out := workCommand(s, id, p), &StepOutput{}
	s.SubmitAction(cmd, out)
	all := out.Events
	o, _ := s.Commands.Outcome(cmd.CommandID)
	for !Terminal(o.Status) {
		all = append(all, stepActions(t, s).Events...)
		o, _ = s.Commands.Outcome(cmd.CommandID)
	}
	return o, all
}

// frozenPond is the island in a hard frost with the creature at the pond, and
// the nearest cell of its ice.
func frozenPond(t *testing.T) (*State, c.BlockPos) {
	t.Helper()
	s := islandState(t)
	bankOf(t, s, "wb_pond")
	holdAir(s, -100)
	w := s.bundle.manifest.Climate.Winter
	for ms := int64(0); ms < 2*w.IceFreezeAfterMs && !s.bodyFrozen("wb_pond"); ms += w.IceFreezeAfterMs / 4 {
		s.stepIce(w.IceFreezeAfterMs/4, nil)
	}
	if !s.bodyFrozen("wb_pond") {
		t.Fatal("the pond did not freeze")
	}
	return s, nearestIce(t, s)
}

func seenPond(t *testing.T, s *State) c.ObservedWater {
	t.Helper()
	o := mustObserve(t, s, pickUpActor)
	i := slices.IndexFunc(o.Water, func(w c.ObservedWater) bool { return w.BodyID == "wb_pond" })
	if i < 0 {
		t.Fatal("it does not see the pond")
	}
	return o.Water[i]
}

func nearestIce(t *testing.T, s *State) c.BlockPos {
	t.Helper()
	return seenPond(t, s).Nearest
}

func canBreak(t *testing.T, s *State) bool {
	t.Helper()
	return slices.ContainsFunc(mustObserve(t, s, pickUpActor).AvailableActions, func(a c.AvailableAction) bool { return a.Kind == c.ActionKindBreakIce })
}

// Closed ice keeps it from the water. A hole gives it a drink, a litre to carry
// and a place to fish, until the cold closes it again.
func TestAHoleInTheIce(t *testing.T) {
	s, at := frozenPond(t)
	if w := seenPond(t, s); w.Source != nil || w.Hole != nil || w.Frozen == nil {
		t.Fatalf("closed ice offers water: %+v", w)
	}
	refused(t, s, "cmd_onice0001", drinkFrom("wb_pond", at), c.ActionReasonCodeFrozen)
	refused(t, s, "cmd_onice0002", c.ActionParams{GatherParams: &c.GatherParams{Source: &c.WaterSource{BodyID: "wb_pond", Cell: at}}}, c.ActionReasonCodeFrozen)
	refused(t, s, "cmd_nothing01", breakIce("block.stone", "wb_pond", at), c.ActionReasonCodeInsufficientResources)
	giveItem(t, s, pickUpActor, "block.plank", 1)
	if canBreak(t, s) {
		t.Error("it is told to break ice with a plank")
	}
	refused(t, s, "cmd_plank0001", breakIce("block.plank", "wb_pond", at), c.ActionReasonCodeTooSoft)
	giveItem(t, s, pickUpActor, "block.stone", 1)
	if !canBreak(t, s) {
		t.Error("with a stone in its pack it is not told that it can break the ice")
	}
	refused(t, s, "cmd_thelake01", breakIce("block.stone", "wb_lake", at), c.ActionReasonCodeUnknownTarget)

	before, err := s.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	from := s.Tick
	o, events := act(t, s, "cmd_break0001", breakIce("block.stone", "wb_pond", at))
	if o.Status != c.ActionStatusCompleted {
		t.Fatalf("breaking the ice: %+v", o)
	}
	if took := s.Tick - from; took < s.ticksFor(8000) || took > s.ticksFor(8000)+2 {
		t.Errorf("a stone took %d ticks", took)
	}
	var ice *c.BlocksChangedEvent
	for _, d := range events {
		if e := d.Payload.BlocksChangedEvent; e != nil {
			if ice = e; d.ActorID == nil || *d.ActorID != pickUpActor || e.Cause != c.BlockChangeCauseIce || len(e.Water.Bodies) != 1 || !slices.Equal(e.Water.Bodies[0].Holes, []c.BlockPos{at}) {
				t.Errorf("the event of the hole: %+v", d)
			}
		}
	}
	if ice == nil {
		t.Fatal("a hole without an event")
	}
	requireStreamRebuilds(t, before, ice, s)
	hole := cellOf(at)
	if s.iceCell(hole) || standable(t, s, Cell{hole.X, hole.Y + 1, hole.Z}) {
		t.Error("one can stand on the hole")
	}
	requireRestores(t, s, "a hole in the ice")
	refused(t, s, "cmd_again0001", breakIce("block.stone", "wb_pond", at), c.ActionReasonCodePreconditionFailed)

	if w := seenPond(t, s); w.Hole == nil || *w.Hole != at || w.Source == nil || w.Source.Cell != at {
		t.Errorf("with a hole it sees %+v", w)
	}
	s.Entity(pickUpActor).Creature.Needs.Hydration = 0.2
	if o, _ := act(t, s, "cmd_drink0001", drinkFrom("wb_pond", at)); o.Status != c.ActionStatusCompleted {
		t.Errorf("drinking at the hole: %+v", o)
	}
	if n := s.Entity(pickUpActor).Creature.Needs.Hydration; n < 0.44 {
		t.Errorf("the drink left it at %v", n)
	}
	giveItem(t, s, pickUpActor, "tool.rod", 1)
	if got := s.castCell(s.Entity(pickUpActor), "wb_pond"); got == nil || *got != at {
		t.Errorf("it is told to cast at %v, not into the hole", got)
	}
	if o, _ := act(t, s, "cmd_icefish01", cast("tool.rod", "wb_pond", at)); o.Status != c.ActionStatusCompleted {
		t.Errorf("fishing in the hole: %+v", o)
	}

	// Three hours later it has frozen over.
	s.Tick += s.ticksFor(iceHoleMillis)
	if changed := s.stepIce(waterStepMS, nil); !slices.Equal(changed, []c.WaterBodyID{"wb_pond"}) || len(s.liquids.Holes) != 0 || !s.iceCell(hole) {
		t.Errorf("after three hours of frost: changed %v, holes %v", changed, s.liquids.Holes)
	}
	refused(t, s, "cmd_closed001", drinkFrom("wb_pond", at), c.ActionReasonCodeFrozen)
}

// Above the frost a hole stays open, and the thaw takes it with the ice.
func TestAHoleGoesWithTheThaw(t *testing.T) {
	s, at := frozenPond(t)
	giveItem(t, s, pickUpActor, "tool.pick", 1)
	if o, _ := act(t, s, "cmd_break0001", breakIce("tool.pick", "wb_pond", at)); o.Status != c.ActionStatusCompleted {
		t.Fatalf("breaking the ice: %+v", o)
	}
	holdAir(s, 0)
	s.Tick += 2 * s.ticksFor(iceHoleMillis)
	if s.stepIce(waterStepMS, nil); len(s.liquids.Holes) != 1 {
		t.Errorf("at zero degrees it closed: %v", s.liquids.Holes)
	}
	holdAir(s, 100)
	for range 8 {
		s.stepIce(s.bundle.manifest.Climate.Winter.IceThawAfterMs/4, nil)
	}
	if s.bodyFrozen("wb_pond") || len(s.liquids.Holes) != 0 || len(s.holesOf("wb_pond")) != 0 {
		t.Errorf("after the thaw: frozen %t, holes %v", s.bodyFrozen("wb_pond"), s.liquids.Holes)
	}
	requireRestores(t, s, "the thaw")
}

// Nobody breaks the ice that somebody stands on.
func TestNobodyBreaksTheIceUnderFeet(t *testing.T) {
	s, at := frozenPond(t)
	giveItem(t, s, pickUpActor, "tool.pick", 1)
	placeCreature(t, s, pickUpActor, Cell{int(at.X), int(at.Y) + 1, int(at.Z)})
	refused(t, s, "cmd_under0001", breakIce("tool.pick", "wb_pond", at), c.ActionReasonCodeInUse)
}
