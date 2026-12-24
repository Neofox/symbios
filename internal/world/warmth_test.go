package world

import (
	"testing"

	c "symbios/generated/go/contracts"
)

// coldNight is the island on a frosty and windy night with a clear sky.
func coldNight(t *testing.T) *State {
	s := islandState(t)
	s.Tick = 219_000 // two at night, twelve hours of a day being 432,000 ticks
	if sun := s.CelestialAt(s.Tick).SunElevationMilliDegrees; sun > 0 {
		t.Fatalf("the sun is up at %d", sun)
	}
	w := *s.weather
	w.UpdatedTick = s.Tick
	for i := range w.Regions {
		w.Regions[i].TemperatureDeciC, w.Regions[i].WindDeciMPS, w.Regions[i].CloudPermille, w.Regions[i].HumidityPermille = -50, 60, 0, 0
	}
	s.weather = &w
	return s
}

func warmth(t *testing.T, s *State) c.FeltWarmth {
	t.Helper()
	w := mustObserve(t, s, pickUpActor).Self.Warmth
	if w == nil {
		t.Fatal("it feels nothing")
	}
	return *w
}

func TestAHouseKeepsTheColdOut(t *testing.T) {
	s := coldNight(t)
	outside := warmth(t, s)
	if outside.FeltCelsius >= -5 || outside.Indoors != nil || outside.ByFire != nil || outside.InBed != nil {
		t.Errorf("in the wind at -5 °C it feels %+v", outside)
	}
	placeCreature(t, s, pickUpActor, Cell{236, 30, 279}) // beside the cottage bed
	inside := warmth(t, s)
	if inside.Indoors == nil || inside.FeltCelsius < 14 || inside.FeltCelsius > 20 {
		t.Errorf("in the cottage it feels %+v, outside %+v", inside, outside)
	}
	bed := cottageBed
	cmd := workCommand(s, "cmd_tobed0001", c.ActionParams{SleepParams: &c.SleepParams{TargetEntityID: &bed}})
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), c.ActionStatusAccepted, "")
	stepActions(t, s)
	stepActions(t, s)
	if in := warmth(t, s); in.InBed == nil || in.FeltCelsius < inside.FeltCelsius+5 {
		t.Errorf("in bed it feels %+v, beside it %+v", in, inside)
	}
	t.Logf("at -5 °C and 6 m/s: %.1f outside, %.1f in the cottage, %.1f in bed", outside.FeltCelsius, inside.FeltCelsius, warmth(t, s).FeltCelsius)

	// In the heat the same walls keep a room cool.
	placeCreature(t, s, pickUpActor, Cell{236, 30, 279})
	s.Entity(pickUpActor).Activity = nil
	holdAir(s, 320)
	if in := warmth(t, s); in.FeltCelsius > 27 {
		t.Errorf("on a day of 32 °C the cottage feels %+v", in)
	}
}

func TestACampfire(t *testing.T) {
	s := coldNight(t)
	fire := placeNearSpawn(t, s, "cmd_campfire1", "station.campfire")
	cold, dark := warmth(t, s), s.workLight(s.Entity(pickUpActor))
	if cold.ByFire != nil || dark != 0 {
		t.Fatalf("a fire that does not burn gives %+v and light %d", cold, dark)
	}
	step := scheduledSteps(t, s, productionTestSystems()...)
	load := func(id string, p c.CraftParams, want c.StationJobState) {
		t.Helper()
		p.StationEntityID = &fire.ID
		cmd := workCommand(s, id, c.ActionParams{CraftParams: &p})
		if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != c.ActionStatusAccepted {
			t.Fatalf("%s: %+v", id, o)
		}
		for range 60 {
			step()
		}
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), c.ActionStatusCompleted, "")
		if job := s.Entity(fire.ID).Job; want == "" && job != nil || want != "" && (job == nil || job.State != want) {
			t.Fatalf("%s: job %+v, want %s", id, job, want)
		}
	}
	setItems(t, s, pickUpActor, stack("block.log", 3), stack("food.fish", 1), stack("material.twig", 2))
	load("cmd_firewood1", c.CraftParams{RecipeID: "recipe.fire_log"}, c.StationJobStateRunning)
	warm := warmth(t, s)
	if warm.ByFire == nil || warm.FeltCelsius < cold.FeltCelsius+10 || s.workLight(s.Entity(pickUpActor)) != 300 {
		t.Errorf("by the fire it feels %+v with light %d, before %+v", warm, s.workLight(s.Entity(pickUpActor)), cold)
	}
	t.Logf("%.1f beside the cold ashes, %.1f by the fire", cold.FeltCelsius, warm.FeltCelsius)

	// The farther, the less, and nothing from five metres on.
	at := cellOf(fire.Construction.Anchor)
	last := int64(fireWarms + 1)
	for _, away := range []int{2, 5, 8, 11} {
		q := s.Clone()
		placeCreature(t, q, pickUpActor, Cell{at.X + 1, at.Y + 2, at.Z - away})
		w := q.fireWarmth(q.Entity(pickUpActor), q.shut())
		if w >= last || away == 11 && w != 0 {
			t.Errorf("%d blocks away it gives %d, nearer %d", away, w, last)
		}
		last = w
	}

	// The wood lasts twelve minutes. Then it is cold again, and leaves charcoal.
	s = again(t, s)
	step = scheduledSteps(t, s, productionTestSystems()...)
	for range 7200 {
		step()
	}
	if w := warmth(t, s); w.ByFire != nil || s.burns(s.Entity(fire.ID)) {
		t.Errorf("after twelve minutes it still burns: %+v", w)
	}
	id := s.Entity(fire.ID).Job.LoadCommandID
	load("cmd_charcoal1", c.CraftParams{RecipeID: "recipe.fire_log", CollectLoadID: &id}, "")
	// And it grills a fish.
	load("cmd_grilling1", c.CraftParams{RecipeID: "recipe.grilled_fish_twig"}, c.StationJobStateRunning)
	for range 600 {
		step()
	}
	id = s.Entity(fire.ID).Job.LoadCommandID
	load("cmd_thefish01", c.CraftParams{RecipeID: "recipe.grilled_fish_twig", CollectLoadID: &id}, "")
	if got := itemCount(s.Entity(pickUpActor).Inventory, "food.grilled_fish"); got != 1 {
		t.Errorf("%d grilled fish in %v", got, items(s, pickUpActor))
	}
}

// A fire before the cottage warms the room only while somebody holds the door
// open, or when there is no door.
func TestAShutDoorKeepsAFireOut(t *testing.T) {
	s := coldNight(t)
	fire := placeNearSpawn(t, s, "cmd_campfire1", "station.campfire")
	door, err := s.bundle.entityBox(*s.Entity(cottageDoor))
	if err != nil {
		t.Fatal(err)
	}
	// It burns two metres before the door, and the creature sits behind it.
	out := Cell{door.min.X, door.min.Y, door.min.Z - 4}
	e := s.Entity(fire.ID)
	e.Job = &c.StationJob{RecipeID: "recipe.fire_log", State: c.StationJobStateRunning}
	e.Transform.Position = cellCentre(s, out)
	e.Construction = nil
	if !s.burns(e) || s.solid(s.volume.At(out.X, out.Y, out.Z)) {
		t.Fatal("there is no fire before the door")
	}
	in := Cell{door.min.X, door.min.Y, door.max.Z + 2}
	placeCreature(t, s, pickUpActor, in)
	feels := func(s *State) int64 { return s.fireWarmth(s.Entity(pickUpActor), s.shut()) }
	if got := feels(s); got != 0 {
		t.Errorf("behind the shut door the fire gives %d", got)
	}
	walls := s.walls(in, s.shut())

	open := s.Clone()
	open.Entity(cottageDoor).PlacedItemType = nil
	if got := feels(open); got <= 0 {
		t.Errorf("without a door the fire gives %d", got)
	}
	if n := open.walls(in, open.shut()); n >= walls {
		t.Errorf("a shut door keeps no wind off: %d walls with it, %d without", walls, n)
	}
	placeCreature(t, s, pickUpActor, Cell{door.min.X, door.min.Y, door.min.Z})
	if got := feels(s); got <= 0 {
		t.Errorf("in the open door the fire gives %d", got)
	}
}

// Wherever one can stand in the cottage it is as good as warm, in frost too.
func TestTheWholeCottageIsWarm(t *testing.T) {
	s := coldNight(t)
	door, err := s.bundle.entityBox(*s.Entity(cottageDoor))
	if err != nil {
		t.Fatal(err)
	}
	from := Cell{236, 30, 279}
	seen, next, least := map[Cell]bool{from: true}, []Cell{from}, 100.0
	for len(next) > 0 {
		at := next[0]
		next = next[1:]
		placeCreature(t, s, pickUpActor, at)
		if w := warmth(t, s); w.Indoors == nil || w.FeltCelsius < 12 {
			t.Errorf("at %v it feels %+v", at, w)
		} else {
			least = min(least, w.FeltCelsius)
		}
		for _, d := range []Cell{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
			to := Cell{at.X + d.X, at.Y, at.Z + d.Z}
			body := blockBox{min: to, max: Cell{to.X, to.Y + 3, to.Z}}
			if !seen[to] && !body.intersects(door) && body.every(func(p Cell) bool { return !s.solid(s.volume.At(p.X, p.Y, p.Z)) }) {
				seen[to] = true
				next = append(next, to)
			}
		}
	}
	if len(seen) < 40 || len(seen) > 400 {
		t.Fatalf("the room has %d places to stand", len(seen))
	}
	t.Logf("%d places to stand, the coldest feels %.1f °C", len(seen), least)
}

// A stove in the cottage keeps its room warm for as long as a load of logs burns,
// 96 minutes, and a campfire does so for twelve minutes.
func TestAStoveKeepsARoomWarm(t *testing.T) {
	for _, tc := range []struct {
		station c.Slug
		recipe  c.Slug
		minutes float64
	}{{"station.stove", "recipe.stove_log", 96}, {"station.campfire", "recipe.fire_log", 12}} {
		s := islandState(t)
		id := put(t, s, tc.station)
		giveItem(t, s, pickUpActor, "block.log", 3)
		k, err := NewKernel(s, []System{WorkshopSystem{}, ActionSystem{}})
		if err != nil {
			t.Fatal(err)
		}
		placeBeside(t, s, s.entities[id], 1.4)
		cmd := workCommand(s, "cmd_lightit01", c.ActionParams{CraftParams: &c.CraftParams{RecipeID: tc.recipe, StationEntityID: &id}})
		if o := s.SubmitAction(cmd, &StepOutput{}); o.Status == c.ActionStatusRejected {
			t.Fatalf("%s: %+v, %s", tc.station, o, *o.ReasonCode)
		}
		before, burnt, warmest := s.feltWarmth(s.Entity(pickUpActor)).FeltCelsius, 0, -100.0
		for range 60_000 {
			if _, err := k.Step(s); err != nil {
				t.Fatal(err)
			}
			if w := s.feltWarmth(s.Entity(pickUpActor)); w.ByFire != nil && *w.ByFire {
				burnt++
				warmest = max(warmest, w.FeltCelsius)
			}
		}
		t.Logf("%s: %.0f °C before, up to %.0f °C for %.1f minutes", tc.station, before, warmest, float64(burnt)/600)
		if got := float64(burnt) / 600; got < tc.minutes*0.98 || got > tc.minutes*1.02 || warmest < before+8 {
			t.Errorf("%s warmed for %.1f minutes, want %.0f, from %.0f to %.0f °C", tc.station, got, tc.minutes, before, warmest)
		}
	}
}
