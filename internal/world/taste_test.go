package world

import (
	"fmt"
	"testing"

	c "symbios/generated/go/contracts"
)

func eatItem(item c.Slug) c.ActionParams {
	return c.ActionParams{EatParams: &c.EatParams{ItemType: &item}}
}

// Actions law 11. Everything held may be tried, and what is not food stays in
// the pack. The try looks the same from outside until it ends.
func TestAnythingHeldMayBeTried(t *testing.T) {
	const id = "ent_000001"
	for _, tc := range []struct {
		item   c.Slug
		drink  bool
		answer c.ActionReasonCode
	}{
		{"food.apple", false, ""}, {"block.log", false, c.ActionReasonCodeNotFood}, {"food.juice", false, c.ActionReasonCodeNotFood},
		{"food.juice", true, ""}, {"block.log", true, c.ActionReasonCodeNotDrink}, {"food.apple", true, c.ActionReasonCodeNotDrink},
	} {
		t.Run(fmt.Sprintf("%s drink %v", tc.item, tc.drink), func(t *testing.T) {
			s := personalWorld(t)
			setItems(t, s, id, stack(tc.item, 2))
			p := eatItem(tc.item)
			if tc.drink {
				p = c.ActionParams{DrinkParams: &c.DrinkParams{ItemType: &tc.item}}
			}
			cmd := workCommand(s, "cmd_tryheld01", p)
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
			step := scheduledSteps(t, s, productionTestSystems()...)
			for range 5 {
				step()
			}
			requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "running", "")
			requireRestores(t, s, "mid-try") // a restart in the middle keeps the try
			for range 15 {
				step()
			}
			left := int64(2)
			if tc.answer == "" {
				left = 1
				requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "completed", "")
			} else {
				requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", tc.answer)
			}
			if got := itemCount(s.Entity(id).Inventory, tc.item); got != left {
				t.Fatalf("%d left of 2", got)
			}
		})
	}
}

func plantStocks(p *plantRecord) string { return fmt.Sprint(p.Products, p.Biomass, p.NutrientReserve) }

// wildPlant finds a live scenery plant with or without a ripe meal, and
// stands the creature beside it.
func wildPlant(t *testing.T, s *State, meal bool) c.SceneryID {
	t.Helper()
	h := herd{s: s}
	for i := range s.plants.Records {
		p := s.plants.Records[i]
		if !sceneryIDPattern.MatchString(string(p.ID)) {
			continue
		}
		sp := s.bundle.species[p.Species]
		item := s.bundle.mealOf(sp)
		if ripe := item != ""; ripe {
			_, _, why := p.gatherOffer(sp, item, 1)
			if meal != (why == "") {
				continue
			}
		} else if meal {
			continue
		}
		id := c.SceneryID(p.ID)
		pivot := cellFrom(s.volume.Spec(), s.plantPivot(p.ID, p.Support))
		for _, d := range [][2]int{{2, 0}, {-2, 0}, {0, 2}, {0, -2}, {3, 0}, {0, 3}} {
			at := Cell{pivot.X + d[0], pivot.Y, pivot.Z + d[1]}
			if !h.nav().Standable(at) {
				continue
			}
			placeCreature(t, s, "ent_000001", at)
			if s.tryScenery(s.Entity("ent_000001"), id) == "" {
				return id
			}
		}
	}
	t.Fatalf("the island has no wild plant in reach of open ground with a ripe meal: %v", meal)
	return ""
}

func TestWildPlantsMayBeTried(t *testing.T) {
	const id = "ent_000001"
	s := islandState(t)
	ripe := wildPlant(t, s, true)
	before, _ := s.plant(c.PlantKey(ripe))
	stock := plantStocks(before)
	cmd := workCommand(s, "cmd_trywild01", c.ActionParams{EatParams: &c.EatParams{SceneryID: &ripe}})
	out := personalRun(t, s, cmd, 20)
	requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "completed", "")
	after, _ := s.plant(c.PlantKey(ripe))
	if plantStocks(after) == stock {
		t.Fatal("a meal that cost the plant nothing")
	}
	var q testSeq
	q.commit(t, s, out)
	if err := s.checkPlantBalance(); err != nil {
		t.Fatal(err)
	}

	s = islandState(t)
	bare := wildPlant(t, s, false)
	was, _ := s.plant(c.PlantKey(bare))
	stock = plantStocks(was)
	cmd = workCommand(s, "cmd_trybare01", c.ActionParams{EatParams: &c.EatParams{SceneryID: &bare}})
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	step := jobClockStep(t, s)
	for range 20 {
		step()
	}
	requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", c.ActionReasonCodeNotFood)
	if now, _ := s.plant(c.PlantKey(bare)); plantStocks(now) != stock {
		t.Fatal("a try that hurt the plant")
	}
	// From afar, or out of sight, there is nothing to bite.
	placeCreature(t, s, id, Cell{419, 27, 201})
	for i, p := range []c.EatParams{{SceneryID: &bare}, {SceneryID: new(c.SceneryID("scn_999999"))}} {
		o := s.SubmitAction(workCommand(s, fmt.Sprintf("cmd_tryfar%03d", i), c.ActionParams{EatParams: &p}), &StepOutput{})
		requireOutcome(t, o, "rejected", c.ActionReasonCodeUnknownTarget)
	}
}

// A stone, a bench or a bush without berries: the body says the same.
func TestThingsInReachMayBeTried(t *testing.T) {
	s := personalWorld(t)
	target := c.EntityID("ent_000030")
	cmd := workCommand(s, "cmd_tryseat01", c.ActionParams{EatParams: &c.EatParams{TargetEntityID: &target}})
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	step := scheduledSteps(t, s, productionTestSystems()...)
	for range 20 {
		step()
	}
	requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", c.ActionReasonCodeNotFood)
}
