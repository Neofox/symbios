package world

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

// bankOf stands the creature at the edge of a water body, on ground from which
// its line reaches the water, and returns where the line lands.
func bankOf(t *testing.T, s *State, body c.WaterBodyID) c.BlockPos {
	t.Helper()
	x := s.liquids.index
	for cz := 1; cz < x.sz-1; cz++ {
		for cx := 1; cx < x.sx-1; cx++ {
			y, b := x.top(cx, cz)
			if b == 0 || x.idOf(b) != body {
				continue
			}
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				for up := range 3 {
					feet := Cell{cx + d[0], y + up, cz + d[1]}
					if free := func(dy int) bool { return s.at(Cell{feet.X, feet.Y + dy, feet.Z}) == air }; !free(0) || !free(1) || !free(2) || !free(3) || !s.solid(s.volume.At(feet.X, feet.Y-1, feet.Z)) {
						continue
					}
					placeCreature(t, s, pickUpActor, feet)
					if cast := s.castCell(s.Entity(pickUpActor), body); cast != nil {
						return *cast
					}
				}
			}
		}
	}
	t.Fatalf("no bank of %s", body)
	return c.BlockPos{}
}

func cast(rod c.Slug, body c.WaterBodyID, cell c.BlockPos) c.ActionParams {
	return c.ActionParams{FishParams: &c.FishParams{ItemType: rod, Source: c.WaterSource{BodyID: body, Cell: cell}}}
}

func TestFishing(t *testing.T) {
	s := islandState(t)
	at := bankOf(t, s, "wb_pond")
	water := func() *c.ObservedWater {
		o := mustObserve(t, s, pickUpActor)
		if can := slices.ContainsFunc(o.AvailableActions, func(a c.AvailableAction) bool { return a.Kind == c.ActionKindFish }); can != slices.ContainsFunc(o.Water, func(w c.ObservedWater) bool { return w.Cast != nil }) {
			t.Fatalf("fishing on offer: %t, with the water %+v", can, o.Water)
		}
		i := slices.IndexFunc(o.Water, func(w c.ObservedWater) bool { return w.BodyID == "wb_pond" })
		if i < 0 {
			t.Fatal("it does not see the pond")
		}
		return &o.Water[i]
	}
	if w := water(); w.Cast != nil {
		t.Errorf("without a rod it is told where to cast: %+v", w)
	}
	refused(t, s, "cmd_norod0001", cast("tool.rod", "wb_pond", at), c.ActionReasonCodeInsufficientResources)
	giveItem(t, s, pickUpActor, "tool.rod", 1)
	giveItem(t, s, pickUpActor, "furniture.stool", 1)
	if w := water(); w.Cast == nil || *w.Cast != at {
		t.Errorf("with a rod it is told to cast at %v, want %v", w.Cast, at)
	}
	refused(t, s, "cmd_astool001", cast("furniture.stool", "wb_pond", at), c.ActionReasonCodeNotARod)
	refused(t, s, "cmd_thelake01", cast("tool.rod", "wb_lake", at), c.ActionReasonCodeUnknownTarget)
	refused(t, s, "cmd_under0001", cast("tool.rod", "wb_pond", c.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z}), c.ActionReasonCodeUnknownTarget)
	refused(t, s, "cmd_outside01", cast("tool.rod", "wb_pond", c.BlockPos{X: 4000, Y: at.Y, Z: at.Z}), c.ActionReasonCodeUnknownTarget)

	// While it fishes, everybody can see its rod and where the float is.
	cmd := workCommand(s, "cmd_fishing01", cast("tool.rod", "wb_pond", at))
	if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != c.ActionStatusAccepted {
		t.Fatalf("%+v", o)
	}
	began := s.Tick
	for range 50 {
		stepActions(t, s)
	}
	s = again(t, s)
	body := s.Entity(pickUpActor)
	if a := body.Activity; a == nil || a.TargetPosition == nil || *a.TargetPosition != blockCentreOf(s.volume.Spec(), at) || body.Creature.HeldItem == nil || *body.Creature.HeldItem != "tool.rod" {
		t.Fatalf("while it fishes: %+v, holding %v", body.Activity, body.Creature.HeldItem)
	}
	for range 200 {
		out := stepActions(t, s)
		if o, _ := s.Commands.Outcome(cmd.CommandID); Terminal(o.Status) {
			requireOutcome(t, o, c.ActionStatusCompleted, "")
			if got := *o.EndedTick - began; got != s.ticksFor(20_000) {
				t.Errorf("a cast took %d ticks", got)
			}
			if !slices.ContainsFunc(out.Events, func(e EventDraft) bool { return e.Payload.FishedEvent != nil }) {
				t.Errorf("nobody heard how it went: %+v", out.Events)
			}
			return
		}
	}
	t.Fatal("the cast never ended")
}

// fishFor casts many times from where the creature stands, and returns what
// it caught, with what its chances added up to.
func fishFor(t *testing.T, s *State, id string, body c.WaterBodyID, at c.BlockPos, casts int) (caught map[c.Slug]int, chance, spread float64) {
	t.Helper()
	caught = map[c.Slug]int{}
	for i := range casts {
		s.entities[pickUpActor].Creature.Wear = nil // a new rod for each cast
		cmd := workCommand(s, fmt.Sprintf("cmd_%s%05d", id, i), cast("tool.rod", body, at))
		if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != c.ActionStatusAccepted {
			t.Fatalf("cast %d: %+v", i, o)
		}
		for done := false; !done; {
			p := float64(s.bitePermille(s.surfaceOf(cellOf(at)), cellOf(at))) / 1000
			out := stepActions(t, s)
			for _, e := range out.Events {
				if f := e.Payload.FishedEvent; f != nil {
					wireDraft(t, s, e)
					done, chance, spread = true, chance+p, spread+p*(1-p)
					if f.ItemType != nil {
						caught[*f.ItemType]++
						setItems(t, s, pickUpActor, stack("tool.rod", 1))
					}
				}
			}
		}
	}
	return caught, chance, math.Sqrt(spread)
}

func TestWhatALineBringsUp(t *testing.T) {
	live := func(casts int) (*State, map[c.Slug]int, float64, float64) {
		s := islandState(t)
		at := bankOf(t, s, "wb_pond")
		setItems(t, s, pickUpActor, stack("tool.rod", 1))
		caught, chance, spread := fishFor(t, s, "pond", "wb_pond", at, casts)
		return s, caught, chance, spread
	}
	s, caught, chance, spread := live(600)
	all := 0
	for _, n := range caught {
		all += n
	}
	t.Logf("600 casts brought up %v, %.0f were to be expected", caught, chance)
	if d := math.Abs(float64(all) - chance); d > 4*spread || caught["food.fish"] < all*7/10 || len(caught) != 3 {
		t.Errorf("%d catches, expected %.0f ± %.0f: %v", all, chance, spread, caught)
	}
	if other, _, _, _ := live(600); hashOf(t, other) != hashOf(t, s) {
		t.Error("the same casts in the same world went another way")
	}
}

func TestWhereFishLive(t *testing.T) {
	s := islandState(t)
	setItems(t, s, pickUpActor, stack("tool.rod", 1))
	x := s.liquids.index
	small, seas := c.WaterBodyID(""), 0
	for _, w := range s.volume.Water() {
		bite := s.bitePermille(mustSlot(t, s, w.ID), cellOf(w.Anchor))
		big := w.Kind == c.WaterBodyKindSea || w.VolumeLiters != nil && *w.VolumeLiters >= 5000
		if (bite > 0) != big {
			t.Errorf("%s of %v litres has a bite of %d", w.ID, w.VolumeLiters, bite)
		}
		if w.Kind == c.WaterBodyKindSea {
			seas++
			at := bankOf(t, s, w.ID)
			if o := s.SubmitAction(workCommand(s, "cmd_thesea001", cast("tool.rod", w.ID, at)), &StepOutput{}); o.Status != c.ActionStatusAccepted {
				t.Errorf("at the sea: %+v", o)
			}
			s.finishAction("cmd_thesea001", c.ActionStatusCancelled, c.ActionReasonCodeCancelledByIssuer, &StepOutput{})
			s.actions = nil
		}
		if small == "" && !big && x.levelOf(mustSlot(t, s, w.ID)) > 0 && w.Kind == c.WaterBodyKindPool {
			small = w.ID
		}
	}
	if seas != 1 || small == "" {
		t.Fatalf("%d seas, and %q for a small pool", seas, small)
	}
	// Nothing bites in a small pool, however long it waits.
	at := bankOf(t, s, small)
	before, _ := s.Rand.MarshalBinary()
	if caught, _, _ := fishFor(t, s, "pool", small, at, 40); len(caught) != 0 {
		t.Errorf("%s holds %v", small, caught)
	}
	if after, _ := s.Rand.MarshalBinary(); !slices.Equal(before, after) {
		t.Error("water without fish asked chance")
	}
}

func TestWhenFishBite(t *testing.T) {
	s := islandState(t)
	pond := mustSlot(t, s, "wb_pond")
	at := cellOf(bankOf(t, s, "wb_pond"))
	seen := map[int]bool{}
	for range 24 {
		sun := s.CelestialAt(s.Tick).SunElevationMilliDegrees
		for _, wet := range []int{0, 1000} {
			for i := range s.weather.Regions {
				s.weather.Regions[i].CloudPermille, s.weather.Regions[i].HumidityPermille = wet, wet
			}
			if s.rainsAt(at) != (wet > 0) {
				t.Fatalf("rain at %d permille: %t", wet, s.rainsAt(at))
			}
			want := 200
			if sun >= -9000 && sun <= 14000 {
				want *= 2
			}
			if wet > 0 {
				want += want / 2
			}
			if got := s.bitePermille(pond, at); got != want {
				t.Errorf("with the sun at %d and rain %t: %d, want %d", sun, wet > 0, got, want)
			}
			seen[want] = true
		}
		s.Tick += 18_000
	}
	if len(seen) != 4 {
		t.Errorf("hour and rain make no difference: %v", seen)
	}
}

func TestNoFishingThroughIceOrIntoAFullPack(t *testing.T) {
	s := islandState(t)
	at := bankOf(t, s, "wb_pond")
	giveItem(t, s, pickUpActor, "tool.rod", 1)
	for _, r := range s.bundle.manifest.Workshop.Items {
		if r.SlotBonus == nil && !slices.ContainsFunc(s.bundle.manifest.Workshop.Fishing.Catches, func(f c.FishingCatch) bool { return f.ItemType == r.ItemType }) {
			if _, _, why := s.planTransfer(s.Entity(pickUpActor), nil, []c.ItemStack{stack(r.ItemType, 1)}); why == "" {
				giveItem(t, s, pickUpActor, r.ItemType, 1)
			}
		}
	}
	held, full := slices.Clone(items(s, pickUpActor)), false
	for i := 0; i < 60 && !full; i++ {
		cmd := workCommand(s, fmt.Sprintf("cmd_full%05d", i), cast("tool.rod", "wb_pond", at))
		s.SubmitAction(cmd, &StepOutput{})
		for o, _ := s.Commands.Outcome(cmd.CommandID); !Terminal(o.Status); o, _ = s.Commands.Outcome(cmd.CommandID) {
			stepActions(t, s)
		}
		o, _ := s.Commands.Outcome(cmd.CommandID)
		full = o.ReasonCode != nil && *o.ReasonCode == c.ActionReasonCodeInventoryFull
	}
	if !full || !slices.Equal(items(s, pickUpActor), held) {
		t.Errorf("a full pack: %t, now holding %v", full, items(s, pickUpActor))
	}
	s.liquids.Ice = slices.DeleteFunc(s.liquids.Ice, func(e bodyIce) bool { return e.Body == "wb_pond" })
	i, _ := slices.BinarySearchFunc(s.liquids.Ice, "wb_pond", func(e bodyIce, id c.WaterBodyID) int { return strings.Compare(string(e.Body), string(id)) })
	s.liquids.Ice = slices.Insert(s.liquids.Ice, i, bodyIce{Body: "wb_pond", Frozen: true})
	if !s.bodyFrozen("wb_pond") {
		t.Fatal("the pond did not freeze")
	}
	if got := s.castCell(s.Entity(pickUpActor), "wb_pond"); got != nil {
		t.Errorf("it is told to cast at the ice: %v", got)
	}
	refused(t, s, "cmd_onice0001", cast("tool.rod", "wb_pond", at), c.ActionReasonCodeFrozen)
}
