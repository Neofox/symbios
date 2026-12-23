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
	if inside.Indoors == nil || inside.FeltCelsius < outside.FeltCelsius+8 || inside.FeltCelsius > 12 {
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
	feet, _ := s.feetOf(s.Entity(pickUpActor))
	last := s.fireWarmth(s.Entity(pickUpActor))
	for _, away := range []int{4, 7, 12} {
		q := s.Clone()
		placeCreature(t, q, pickUpActor, Cell{feet.X, feet.Y + 2, feet.Z - away})
		w := q.fireWarmth(q.Entity(pickUpActor))
		if w >= last || away == 12 && w != 0 {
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
