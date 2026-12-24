package world

import (
	"math"
	"testing"

	c "symbios/generated/go/contracts"
)

func needsOf(s *State) c.Needs { return s.Entity(pickUpActor).Creature.Needs }

func near(a, b float64) bool { return math.Abs(a-b) < 0.002 }

// An hour awake, an hour of rest, an hour asleep and an hour without a mind.
func TestNeedsFallSlowly(t *testing.T) {
	for name, tc := range map[string]struct {
		body func(*c.Entity)
		want c.Needs
	}{
		"awake":  {func(*c.Entity) {}, c.Needs{Satiety: 0.4, Hydration: 0.36, Energy: 0.34}},
		"rests":  {func(e *c.Entity) { e.Activity = &c.Activity{Kind: c.ActionKindRest} }, c.Needs{Satiety: 0.4, Hydration: 0.36, Energy: 0.53}},
		"asleep": {func(e *c.Entity) { e.Creature.Asleep = true }, c.Needs{Satiety: 0.46, Hydration: 0.45, Energy: 0.7}},
		"dozes":  {func(e *c.Entity) { e.Creature.DozingSince = new(c.Tick(0)) }, c.Needs{Satiety: 0.5, Hydration: 0.5, Energy: 0.5}},
	} {
		s := islandState(t)
		e := s.Entity(pickUpActor)
		e.Creature.Needs = c.Needs{Satiety: 0.5, Hydration: 0.5, Energy: 0.5}
		tc.body(e)
		step := func(until c.Tick) {
			for ; s.Tick < until; s.Tick++ {
				NeedsSystem{}.Step(s, &StepOutput{})
			}
		}
		s.Tick = 1
		step(36_001)
		if n := needsOf(s); !near(n.Satiety, tc.want.Satiety) || !near(n.Hydration, tc.want.Hydration) || !near(n.Energy, tc.want.Energy) {
			t.Errorf("%s: after an hour %+v, want %+v", name, n, tc.want)
		}
		// However long it lasts, they stay between empty and full, and nothing
		// else about the body changes.
		speed, capacity := e.Creature.MaxSpeedMetersPerSecond, e.Creature.CarryCapacity
		step(1_000_000)
		for _, v := range []float64{needsOf(s).Satiety, needsOf(s).Hydration, needsOf(s).Energy} {
			if v < 0 || v > 1 {
				t.Errorf("%s: a day later %+v", name, needsOf(s))
			}
		}
		if e := s.Entity(pickUpActor); e.Creature.MaxSpeedMetersPerSecond != speed || e.Creature.CarryCapacity != capacity {
			t.Errorf("%s: an empty need did something to the body", name)
		}
		if _, err := c.Marshal(*s.Entity(pickUpActor).Creature); err != nil {
			t.Error(err)
		}
	}
}
