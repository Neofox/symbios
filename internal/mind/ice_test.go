package mind_test

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/runtime"
)

// deepFrost is the island in a winter that never ends: all still water freezes
// in the first second.
var deepFrost = sync.OnceValues(func() (runtime.WorldData, error) {
	data, err := installed()
	if err != nil {
		return data, err
	}
	r, err := runtime.New(runtime.Config{Now: func() time.Time { return time.Unix(0, 0) }}, data, runtime.ProductionSystems(), runtime.NewMemoryEventLog())
	if err != nil {
		return data, err
	}
	start, err := r.BlockWorld(nil)
	if err != nil {
		return data, err
	}
	start.Epoch, start.EventCursor = nil, 0
	m := data.Manifest
	m.Climate.Temperature.Mean -= 300
	m.Climate.Winter.IceFreezeAfterMs = 1
	return runtime.NewLabWorld(m, data.Entities, start, "../../assets/runtime")
})

func verbs(l *life) string {
	var out []string
	for i, d := range l.ideas {
		if i == 0 || l.ideas[i-1].Verb != d.Verb {
			out = append(out, string(d.Verb))
		}
	}
	return strings.Join(out, " ")
}

// In deep winter it breaks a hole with what it carries, and drinks there.
func TestItBreaksTheIceToDrink(t *testing.T) {
	t.Parallel()
	for _, item := range []string{"block.stone", "tool.pick"} {
		t.Run(item, func(t *testing.T) {
			t.Parallel()
			s := script(t, []contracts.ItemStack{stack(item, 1)}, steps(mind.Wish{Do: mind.DoDrink, What: "pool"}), steps(mind.Wish{Do: mind.DoExplore, Count: 1}))
			s.l.where = deepFrost
			s.l.over = func() bool { return s.n >= 2 }
			s.l.run(t, 20_000)
			if s.l.came["break_ice completed"] != 1 || s.l.came["drink completed"] == 0 {
				t.Errorf("%s: %v", verbs(s.l), s.l.came)
			}
		})
	}
}

// Thirsty in winter its hands see to it by themselves, and fish through the ice
// when it wants to fish.
func TestItsHandsKnowTheIce(t *testing.T) {
	t.Parallel()
	s := script(t, []contracts.ItemStack{stack("block.stone", 1), stack("tool.rod", 1)},
		steps(mind.Wish{Do: mind.DoIce}), steps(mind.Wish{Do: mind.DoFish, Count: 4}), steps(mind.Wish{Do: mind.DoGet, What: "material.water", Count: 2}), steps(mind.Wish{Do: mind.DoExplore, Count: 1}))
	s.l.where = deepFrost
	s.l.over = func() bool { return s.n >= 4 }
	s.l.run(t, 40_000)
	if s.l.came["break_ice completed"] == 0 || s.l.came["fish completed"] == 0 || s.l.came["gather completed"] < 2 {
		t.Errorf("%s: %v", verbs(s.l), s.l.came)
	}
	if n := s.l.came["drink rejected frozen"] + s.l.came["gather rejected frozen"] + s.l.came["fish rejected frozen"]; n > 0 {
		t.Errorf("%d times it tried through closed ice", n)
	}
}

// With nothing hard in its pack it looks for a stone, and says so when there is none.
func TestItLooksForSomethingHard(t *testing.T) {
	t.Parallel()
	news := ""
	s := script(t, []contracts.ItemStack{stack("block.plank", 2)}, steps(mind.Wish{Do: mind.DoIce}), func(q mind.Question) mind.Answer {
		news = strings.Join(q.Scene.News, " ")
		return goOn(q)
	})
	s.l.where = deepFrost
	s.l.over = func() bool { return news != "" }
	s.l.run(t, 20_000)
	if s.l.came["break_ice completed"] == 0 && !strings.Contains(news, "nothing hard to break the ice with") {
		t.Errorf("it heard %q: %s", news, verbs(s.l))
	}
}

// It is told whether the rain falls on it.
func TestItFeelsTheRain(t *testing.T) {
	t.Parallel()
	yes, sides := true, int64(3)
	for want, w := range map[string]contracts.FeltWarmth{
		"The rain falls on you":              {FeltCelsius: 4, RainedOn: &yes},
		"No rain reaches you here":           {FeltCelsius: 9, Roofed: &yes, OpenSides: &sides},
		"under a roof, open on 3 of 8 sides": {FeltCelsius: 9, Roofed: &yes, OpenSides: &sides},
	} {
		now := ""
		s := script(t, nil, func(q mind.Question) mind.Answer { now = q.Scene.Time; return goOn(q) })
		s.l.alters = func(o *contracts.Observation) {
			o.Self.Warmth = &w
			o.Environment.Variables = slices.Clone(o.Environment.Variables)
			for i, v := range o.Environment.Variables {
				switch v.Variable {
				case contracts.EnvironmentVariablePrecipitationRate:
					o.Environment.Variables[i].Value = 5
				case contracts.EnvironmentVariableAirTemperature:
					o.Environment.Variables[i].Value = 8
				}
			}
		}
		s.l.over = func() bool { return now != "" }
		s.l.run(t, 2000)
		if !strings.Contains(now, want) {
			t.Errorf("%q, want %q in it", now, want)
		}
	}
}
