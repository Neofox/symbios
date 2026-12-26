package mind_test

import (
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/runtime"
)

// placed is the installed island with the creature standing somewhere else, and
// with what a test puts there.
func placed(from func() (runtime.WorldData, error), at *contracts.Vec3, change func(*runtime.WorldData, *contracts.Entity)) func() (runtime.WorldData, error) {
	return func() (runtime.WorldData, error) {
		data, err := from()
		if err != nil {
			return data, err
		}
		data.Entities = slices.Clone(data.Entities)
		for i, e := range data.Entities {
			if e.ID == "ent_000001" {
				if at != nil {
					e.Transform.Position = *at
				}
				body := *e.Creature
				e.Creature = &body
				if change != nil {
					change(&data, &e)
				}
				i = slices.IndexFunc(data.Entities, func(o contracts.Entity) bool { return o.ID == "ent_000001" })
				data.Entities[i] = e
				break
			}
		}
		return data, nil
	}
}

// inTheCottage is a place to stand from which one sees the machine.
var inTheCottage = &contracts.Vec3{X: -10.25, Y: 7, Z: 9.25}

// byTheLighthouse is a place to stand, right before its door.
var byTheLighthouse = &contracts.Vec3{X: 89.75, Y: 5, Z: 62.25}

// It sees the ruin and what the next part takes, brings what it has and can
// make, says what is missing, and is told when a part stands.
func TestItBuildsUpTheLighthouse(t *testing.T) {
	t.Parallel()
	var sees, news, itches []string
	hear := func(q mind.Question) {
		sees, news, itches = append(sees, q.Scene.Sees...), append(news, q.Scene.News...), append(itches, q.Scene.Itches...)
	}
	// One stone lets it discover cobble, but not how to cut stone for
	// the second stage before the first thought comes.
	s := script(t, []contracts.ItemStack{stack("block.stone", 1), stack("block.cobble", 18), stack("material.mortar", 9), stack("tool.pick", 1)},
		func(q mind.Question) mind.Answer {
			hear(q)
			return steps(mind.Wish{Do: mind.DoTry, Items: []string{"block.stone"}}, mind.Wish{Do: mind.DoExplore, What: "west", Count: 1})(q)
		},
		func(q mind.Question) mind.Answer { hear(q); return steps(mind.Wish{Do: mind.DoRestore})(q) },
		func(q mind.Question) mind.Answer { hear(q); return steps(mind.Wish{Do: mind.DoRestore})(q) },
		func(q mind.Question) mind.Answer { hear(q); return goOn(q) })
	s.l.where = placed(installed, byTheLighthouse, nil)
	s.l.over = func() bool { return s.n >= 4 }
	s.l.run(t, 60_000)
	told := strings.Join(news, "\n")
	if !strings.Contains(strings.Join(sees, "\n"), "a ruin that somebody could build up again; for the next part it takes 24 block.cobble and 3 material.mortar") {
		t.Errorf("it does not see what the lighthouse takes:\n%s", strings.Join(sees, "\n"))
	}
	if !strings.Contains(strings.Join(sees, "\n"), "sand and clay, that somebody once stirred together with water") || !strings.Contains(told, "The upper stones were cut square") {
		t.Errorf("the old stones tell it nothing:\n%s\n%s", strings.Join(sees, "\n"), told)
	}
	if !strings.Contains(strings.Join(itches, "\n"), "old lighthouse still waits for") {
		t.Errorf("its fingers do not itch for it:\n%s", strings.Join(itches, "\n"))
	}
	if !strings.Contains(told, "Part 1 of 4 of the old lighthouse stands again") || !strings.Contains(told, "cut_stone") {
		t.Errorf("it is not told that a part stands:\n%s\n%v", told, s.l.came)
	}
	stage := int64(-1)
	for _, p := range s.l.mind.Known.Places {
		if p.Stages > 0 {
			stage = p.Stage
		}
	}
	if stage != 1 || !slices.ContainsFunc(s.l.mind.Known.Moments, func(m mind.Moment) bool { return m.Verb == "restored" }) {
		t.Errorf("it remembers stage %d: %v", stage, s.l.mind.Known.Moments)
	}
	if n := did(s.l, mind.Make, "block.cobble"); n < 6 {
		t.Errorf("made %d of the six missing cobble", n)
	}
	// The second time it has nothing for it, and says what is missing.
	if !strings.Contains(told, "not enough cut stone") {
		t.Errorf("it does not say what is missing:\n%s", told)
	}
}

// Before a tool breaks it notices, and when it does it hears of it.
func TestItHearsThatAToolIsWornOut(t *testing.T) {
	t.Parallel()
	var news, itches []string
	hear := func(next func(mind.Question) mind.Answer) func(mind.Question) mind.Answer {
		return func(q mind.Question) mind.Answer {
			news, itches = append(news, q.Scene.News...), append(itches, q.Scene.Itches...)
			return next(q)
		}
	}
	dig := steps(mind.Wish{Do: mind.DoDig, What: "grass", Count: 4})
	s := script(t, []contracts.ItemStack{stack("tool.spade", 1)}, hear(dig), hear(dig), hear(goOn))
	s.l.where = placed(installed, nil, func(_ *runtime.WorldData, e *contracts.Entity) {
		e.Creature.Wear = []contracts.ToolWear{{ItemType: "tool.spade", Used: 76, Lasts: 80}}
	})
	s.l.over = func() bool { return s.n >= 3 }
	s.l.run(t, 20_000)
	if !strings.Contains(strings.Join(itches, "\n"), "your spade is nearly worn out") {
		t.Errorf("it does not notice:\n%s", strings.Join(itches, "\n"))
	}
	if told := strings.Join(news, "\n"); !strings.Contains(told, "Your spade is worn out") || has(s.l, "tool.spade") != 0 {
		t.Errorf("%d spades, and it heard:\n%s\n%v", has(s.l, "tool.spade"), told, s.l.came)
	}
}

// In the morning it finds what has gone off, and remembers which things do.
func TestItLearnsThatFoodGoesOff(t *testing.T) {
	t.Parallel()
	var news, itches []string
	s := script(t, []contracts.ItemStack{stack("food.fish", 30)}, func(q mind.Question) mind.Answer {
		news, itches = append(news, q.Scene.News...), append(itches, q.Scene.Itches...)
		return steps(mind.Wish{Do: mind.DoLook, What: "p1"})(q)
	})
	s.turns = append(s.turns, s.turns[0], s.turns[0])
	s.l.where = func() (runtime.WorldData, error) { // each morning comes after half an hour
		return relaid(func(m *contracts.WorldManifest) { m.Clock.DayLengthMillis = 1_800_000 })
	}
	s.l.over = func() bool { return strings.Contains(strings.Join(itches, "\n"), "will go off") }
	s.l.run(t, 40_000)
	if told := strings.Join(news, "\n"); !strings.Contains(told, "has gone off") || has(s.l, "material.scraps") == 0 {
		t.Errorf("%d scraps, and it heard:\n%s", has(s.l, "material.scraps"), told)
	}
	if !strings.Contains(strings.Join(itches, "\n"), "will go off") {
		t.Errorf("it does not think of it:\n%s", strings.Join(itches, "\n"))
	}
}

// A map it reads before it takes it along, and it does not forget what stands
// on it.
func TestItReadsAMap(t *testing.T) {
	t.Parallel()
	var news []string
	look := func(q mind.Question) mind.Answer {
		news = append(news, q.Scene.News...)
		if m := mark(q.Scene.Sees, "map"); m != "" {
			return steps(mind.Wish{Do: mind.DoPickUp, What: m})(q)
		}
		return steps(mind.Wish{Do: mind.DoExplore, Count: 1})(q)
	}
	s := script(t, nil, look)
	s.turns = slices.Repeat(s.turns, 40)
	s.l.where = func() (runtime.WorldData, error) {
		return relaid(func(m *contracts.WorldManifest) {
			f := *m.Finds
			f.EveryMillis, f.Most = 60_000, 64
			f.Kinds = slices.DeleteFunc(slices.Clone(f.Kinds), func(k contracts.FindKind) bool { return k.ItemType != "curio.map" })
			for i := range f.Kinds {
				f.Kinds[i].ByTheSea, f.Kinds[i].Where = nil, []contracts.BlockMaterialSlug{"grass", "meadow_grass", "forest_floor", "path"}
			}
			m.Finds = &f
		})
	}
	s.l.over = func() bool { return has(s.l, "curio.map") > 0 && strings.Contains(strings.Join(news, "\n"), "You got") }
	s.l.run(t, 60_000)
	if told := strings.Join(news, "\n"); !strings.Contains(told, "It is a map, drawn by nobody you know") || has(s.l, "curio.map") == 0 {
		t.Errorf("%d maps, and it heard:\n%s\n%v", has(s.l, "curio.map"), told, s.l.came)
	}
	if !slices.ContainsFunc(s.l.mind.Inner.Memos, func(m mind.Memo) bool { return strings.Contains(m.Text, "I found a map. On it stands: ") }) {
		t.Errorf("it does not keep in mind what stands on the map: %v", s.l.mind.Inner.Memos)
	}
}

// Where the hens live it finds an egg, and picks it up like anything small that
// lies about.
func TestItTakesAnEgg(t *testing.T) {
	t.Parallel()
	var news []string
	s := script(t, nil, steps(mind.Wish{Do: mind.DoRest, Count: 5}), func(q mind.Question) mind.Answer {
		return steps(mind.Wish{Do: mind.DoPickUp, What: mark(q.Scene.Sees, "egg")}, mind.Wish{Do: mind.DoGet, What: "egg", Count: 2})(q)
	}, func(q mind.Question) mind.Answer {
		news = append(q.Scene.News, q.Scene.Sees...)
		return goOn(q)
	})
	s.l.where = placed(func() (runtime.WorldData, error) {
		return relaid(func(m *contracts.WorldManifest) {
			m.Animals = slices.Clone(m.Animals)
			for i, a := range m.Animals {
				if a.Lays != nil {
					often := *a.Lays
					often.EveryMillis = 60_000
					m.Animals[i].Lays = &often
				}
			}
		})
	}, &contracts.Vec3{X: -14.75, Y: 6.5, Z: 11.25}, nil)
	s.l.over = func() bool { return s.n >= 3 }
	s.l.run(t, 12_000)
	if has(s.l, "material.egg") != 3 {
		t.Errorf("%d eggs of %d: %v\n%s", has(s.l, "material.egg"), len(s.l.created), s.l.came, strings.Join(news, "\n"))
	}
}
