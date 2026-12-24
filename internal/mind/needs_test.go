package mind_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// Its body (C23): it feels hunger, thirst and tiredness, and sees to them.

// below is how many minutes a need was under a level.
func below(l *life, level float64, of func(contracts.Needs) contracts.UnitInterval) int {
	n := 0
	for _, x := range l.needs {
		if of(x) < level {
			n++
		}
	}
	return n
}

func satiety(n contracts.Needs) contracts.UnitInterval   { return n.Satiety }
func hydration(n contracts.Needs) contracts.UnitInterval { return n.Hydration }
func energy(n contracts.Needs) contracts.UnitInterval    { return n.Energy }

// A whole day of the island, by its own rules alone: it finds water and food,
// and hardly ever misses either once it knows them. It takes little of its day.
func TestItLooksAfterItself(t *testing.T) {
	t.Parallel()
	for _, seed := range []uint64{3, 5, 8, 13} {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			l := live(t, mind.Birth{Seed: seed}, 432_000, false)
			eats, drinks, care := 0, 0, 0
			for i, d := range l.ideas {
				if d.Verb == mind.Eat {
					eats++
				}
				if d.Verb == mind.Drink {
					drinks++
				}
				if i+1 < len(l.since) && (d.Verb == mind.Eat || d.Verb == mind.Drink) {
					care += int(l.since[i+1] - l.since[i])
				}
			}
			last := l.needs[len(l.needs)-1]
			t.Logf("%d bites, %d drinks, %d minutes with them; minutes under 30%%: food %d, water %d, energy %d; under 5%%: food %d, water %d; in the end %+v",
				eats, drinks, care/600, below(l, 0.3, satiety), below(l, 0.3, hydration), below(l, 0.3, energy), below(l, 0.05, satiety), below(l, 0.05, hydration), last)
			if n := below(l, 0.05, hydration); n > 90 {
				t.Errorf("it was parched for %d minutes", n)
			}
			if n := below(l, 0.05, satiety); n > 90 {
				t.Errorf("it starved for %d minutes", n)
			}
			if care > 20*600 {
				t.Errorf("eating and drinking took %d minutes of its day", care/600)
			}
		})
	}
}

// Its thoughts hear of it when it changes and then only now and then, and never
// a number. While they are elsewhere, its hands drink in passing.
func TestItSaysSoNowAndThen(t *testing.T) {
	t.Parallel()
	told, moments := []contracts.Tick{}, 0
	s := script(t, nil, steps(mind.Wish{Do: mind.DoExplore, Count: 5}))
	think := s.l.Think
	s.l.Think = func(q mind.Question) (mind.Answer, contracts.Tick) {
		if q.About == mind.Musing {
			moments++
			all := q.Scene.Body + " " + strings.Join(q.Scene.News, " ")
			if strings.Contains(all, "thirsty") || strings.Contains(all, "hungry") {
				told = append(told, s.l.mind.Tick)
			}
			if strings.ContainsAny(q.Scene.Body, "0123456789%") {
				t.Errorf("a number: %q", q.Scene.Body)
			}
		}
		return think(q)
	}
	// Nothing in this world is good to eat or drink for it: so it goes on missing it.
	s.l.alters = func(o *contracts.Observation) {
		o.Self.Body.Needs = contracts.Needs{Satiety: 0.2, Hydration: 0.05, Energy: 0.9}
	}
	s.l.run(t, 3*36_000)
	t.Logf("%d moments, told at %v", moments, told)
	if len(told) < 3 || len(told) > 8 || moments < 40 {
		t.Errorf("in three hours it was told %d times in %d moments", len(told), moments)
	}
}

// It eats what it carries and knows to be good, and stops when it has enough.
func TestItsHandsFeedIt(t *testing.T) {
	t.Parallel()
	hungry := false
	s := script(t, []contracts.ItemStack{stack("block.plank", 4), stack("food.apple", 12)},
		steps(mind.Wish{Do: mind.DoEat, What: "material.apple", Count: 1}, mind.Wish{Do: mind.DoExplore, Count: 1}),
		func(q mind.Question) mind.Answer {
			hungry = true
			return steps(mind.Wish{Do: mind.DoExplore, Count: 1})(q)
		})
	s.l.alters = func(o *contracts.Observation) {
		n := &o.Self.Body.Needs
		n.Hydration, n.Energy = 0.9, 0.9
		if !hungry {
			n.Satiety = 0.9
		} else {
			n.Satiety = 0.2 + 0.16*float64(12-held(o, "material.apple")-1)
		}
	}
	s.l.over = func() bool { return hungry && s.n > 6 }
	s.l.run(t, 20_000)
	bites := 0
	for _, d := range s.l.ideas {
		if d.Verb == mind.Eat && d.Kind == "material.apple" {
			bites++
		}
	}
	if bites < 5 || bites > 6 {
		t.Errorf("it took %d bites of its apples: %v", bites, s.l.came)
	}
	if !slices.ContainsFunc(s.l.ideas, func(i mind.Idea) bool { return i.Layer == mind.BuiltIn && i.Verb == mind.Eat }) {
		t.Error("its hands did not do it by themselves")
	}
}

func held(o *contracts.Observation, item string) int64 {
	n := int64(0)
	if o.Self.Inventory != nil {
		for _, i := range o.Self.Inventory.Items {
			if string(i.ItemType) == item {
				n += i.Quantity
			}
		}
	}
	return n
}
