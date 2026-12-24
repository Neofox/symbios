package world

import (
	"math"

	c "symbios/generated/go/contracts"
)

// What a body needs (ADR 0032): food, water and energy. They fall slowly, and
// eating, drinking and sleep fill them. An empty one does nothing to the body:
// what comes of it is the mind's affair. While a body dozes without its mind
// they stand still.
//
// All of it is counted in millionths of a full need, once in a simulated minute.
const (
	needFull   = 1_000_000
	needMillis = 60_000

	litreQuenches = 250_000
	pointFeeds    = 1000 // for each point of nutrition: 1000 points are a full stomach
)

// drift is how the three change in a minute.
type drift struct{ satiety, hydration, energy int64 }

var (
	awakeDrift  = drift{-1667, -2333, -2000} // some 10, 14 and 12 percent an hour
	restDrift   = drift{-1667, -2333, 500}
	asleepDrift = drift{-667, -833, 3333}
)

func fill(need *float64, by int64) {
	*need = float64(min(needFull, max(0, int64(math.Round(*need*needFull))+by))) / needFull
}

// fed is a body that has eaten or drunk an item of food.
func (s *State) fed(body *c.CreatureBody, item c.Slug, drinks bool) {
	if i, ok := s.bundle.itemRule(item); ok {
		fill(&body.Needs.Satiety, i.Nutrition*pointFeeds)
	}
	if drinks {
		fill(&body.Needs.Hydration, litreQuenches)
	}
}

// NeedsSystem lets the needs of every creature change with time. Law 2: in the
// morning some of the fresh food has gone off (upkeep.go).
type NeedsSystem struct{}

func (NeedsSystem) Name() string { return "needs" }

func (NeedsSystem) Cadence(s *State) int { return int(s.ticksFor(needMillis)) }

func (NeedsSystem) Dirty(*State) []int { return nil }

func (NeedsSystem) Spec() SystemSpec {
	return SystemSpec{Version: 2, After: []string{"minds"}, Reads: []Facet{FacetEntities, FacetActions}, Writes: []Facet{FacetEntities}, Emits: []string{"food_spoiled", "inventory_changed"}}
}

func (n NeedsSystem) Step(s *State, out *StepOutput) {
	if int64(s.Tick)%int64(n.Cadence(s)) != 0 {
		return
	}
	morning := s.morning() && s.anybodyAwake()
	for _, id := range s.order {
		e := s.entities[id]
		if morning {
			s.goesOff(e, out)
		}
		body := e.Creature
		if body == nil || body.DozingSince != nil {
			continue
		}
		d := awakeDrift
		switch {
		case body.Asleep:
			d = asleepDrift
		case e.Activity != nil && e.Activity.Kind == c.ActionKindRest:
			d = restDrift
		}
		fill(&body.Needs.Satiety, d.satiety)
		fill(&body.Needs.Hydration, d.hydration)
		fill(&body.Needs.Energy, d.energy)
	}
}
