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

// A thought that comes while its hands go for a drink does not call them back:
// it drinks, and does then what it thought of.
func TestAThoughtDoesNotStopItsDrink(t *testing.T) {
	t.Parallel()
	thirsty, drank, kept, comes := false, 0, 0, contracts.Tick(0)
	s := script(t, nil, steps(mind.Wish{Do: mind.DoDrink, What: "water", Count: 1}))
	think := s.l.Think
	s.l.Think = func(q mind.Question) (mind.Answer, contracts.Tick) {
		if drank == 0 || q.About != mind.Musing {
			return think(q)
		}
		// It takes so long to think that its hands begin meanwhile.
		thirsty, comes = true, s.l.mind.Tick+120
		return steps(mind.Wish{Do: mind.DoExplore, What: "north", Count: 2})(q), 120
	}
	s.l.alters = func(o *contracts.Observation) {
		n := &o.Self.Body.Needs
		n.Satiety, n.Energy, n.Hydration = 0.9, 0.9, 0.9
		drank = 0
		for _, d := range s.l.ideas {
			if d.Verb == mind.Drink {
				drank++
			}
		}
		if thirsty {
			n.Hydration = min(1, 0.2+0.25*contracts.UnitInterval(drank-1))
		}
		if at := s.l.mind.Inner.Steps; len(at) > 0 && at[0].Care && at[0].Began > 0 && at[0].Began < comes && s.l.mind.Tick > comes {
			kept++
		}
	}
	s.l.over = func() bool { return drank >= 4 }
	s.l.run(t, 60_000)
	t.Logf("%d drinks, still at it %d looks after a thought came", drank, kept)
	if drank < 4 {
		t.Errorf("it drank %d times: %v", drank, s.l.came)
	}
	if kept == 0 {
		t.Error("a thought called its hands back, or none came")
	}
}

// However much it has planted and built around its house, a question names the
// nearest water that it can drink, and its hands know what it means by it.
func TestItKnowsWhereTheWaterIs(t *testing.T) {
	t.Parallel()
	var places []string
	s := script(t, nil, steps(mind.Wish{Do: mind.DoDrink, What: "water", Count: 1}))
	think := s.l.Think
	s.l.Think = func(q mind.Question) (mind.Answer, contracts.Tick) {
		if q.Scene != nil {
			places = q.Scene.Remembers
		}
		return think(q)
	}
	s.l.run(t, 20_000)
	k := &s.l.mind.Known
	if k.Kinds["water.pool"] == nil || k.Kinds["water.pool"].Tried[mind.Drink] != mind.Good {
		t.Fatalf("it never drank: %v", s.l.came)
	}
	at := s.l.mind.Known.Places
	for i := range 20 {
		here := contracts.Vec3{X: float64(i), Y: 7, Z: 9}
		at[fmt.Sprintf("bed_%d", i)] = &mind.Place{Kind: "seed.apple", Own: true, Is: "bed", At: here, Seen: s.l.mind.Tick}
		at[fmt.Sprintf("own_%d", i)] = &mind.Place{Kind: fmt.Sprintf("Wall %d", i), Own: true, At: here, Seen: s.l.mind.Tick}
	}
	s.l.over = func() bool { return len(places) >= 14 }
	s.l.run(t, 20_000)
	all := strings.Join(places, "\n")
	if !strings.Contains(all, "pool") || strings.Count(all, "you planted") > 2 {
		t.Errorf("it is told:\n%s", all)
	}
	for word, kind := range map[string]string{"water": "water.pool", "the pool": "water.pool", "brook": "water.pool", "ocean": ""} {
		if got := mind.WatersOf(k, word); got != kind && !(word == "ocean" && got == "water.sea") {
			t.Errorf("%q is %q to it, not %q", word, got, kind)
		}
	}
}

// From a long rest it gets up when it is thirsty, and rests on after its drink.
func TestItGetsUpForADrink(t *testing.T) {
	t.Parallel()
	drinks, resumed := 0, false
	s := script(t, nil, steps(mind.Wish{Do: mind.DoDrink, What: "water", Count: 1}),
		steps(mind.Wish{Do: mind.DoRest, Count: 20}, mind.Wish{Do: mind.DoExplore, Count: 1}))
	s.l.alters = func(o *contracts.Observation) {
		n := &o.Self.Body.Needs
		n.Satiety, n.Energy, n.Hydration = 0.9, 0.9, 0.9
		drinks = 0
		for _, d := range s.l.ideas {
			if d.Verb == mind.Drink {
				drinks++
			}
		}
		if s.n >= 2 { // it has thought of the rest
			n.Hydration = min(1, 0.2+0.25*contracts.UnitInterval(drinks-1))
		}
		if at := s.l.mind.Inner.Steps; drinks >= 4 && len(at) > 0 && at[0].Do == mind.DoRest {
			resumed = true
		}
	}
	s.l.over = func() bool { return resumed }
	s.l.run(t, 30_000)
	if drinks < 4 || !resumed {
		t.Errorf("%d drinks, went on resting: %v; %v", drinks, resumed, s.l.came)
	}
}

// drinker is a life that has drunk from a pool once and then rests a lot. From
// then on, meddle changes its memory of that pool once, and it is thirsty until
// it has had three more drinks.
func drinker(t *testing.T, meddle func(p *mind.Place), sees func(p *mind.Place, o *contracts.Observation)) (l *life, id string, drinks *int) {
	t.Helper()
	drinks = new(int)
	s := script(t, nil, steps(mind.Wish{Do: mind.DoDrink, What: "water", Count: 1}),
		steps(mind.Wish{Do: mind.DoExplore, What: "west", Count: 2}, mind.Wish{Do: mind.DoRest, Count: 20}))
	l = s.l
	l.alters = func(o *contracts.Observation) {
		*drinks = 0
		for _, d := range l.ideas {
			if d.Verb == mind.Drink {
				*drinks++
			}
		}
		n := &o.Self.Body.Needs
		n.Satiety, n.Energy, n.Hydration = 0.9, 0.9, 0.9
		if s.n < 2 || len(l.mind.Inner.Steps) == 0 || id == "" && l.mind.Inner.Steps[0].Do != mind.DoRest {
			return
		}
		if id == "" { // it has gone off and rests
			for at, p := range l.mind.Known.Places {
				if p.Kind == "water.pool" && p.Good > 0 {
					id = at
				}
			}
			if id == "" {
				t.Fatalf("it never drank: %v", l.came)
			}
			meddle(l.mind.Known.Places[id])
		}
		n.Hydration = min(1, 0.2+0.25*contracts.UnitInterval(*drinks-1))
		sees(l.mind.Known.Places[id], o)
	}
	l.over = func() bool { return *drinks >= 4 }
	l.run(t, 40_000)
	return l, id, drinks
}

// Water does not walk off. When it stands at the bank and does not see it, a
// ledge may hide it: it keeps what it knows of it, and looks again another time.
func TestAHiddenPoolIsNotGone(t *testing.T) {
	t.Parallel()
	hidden, missed := 0, false
	l, id, drinks := drinker(t, func(p *mind.Place) { p.Casts, p.Bites = 7, 3 }, func(p *mind.Place, o *contracts.Observation) {
		if missed = missed || p == nil || p.Hidden; !missed {
			hidden += len(o.Water)
			o.Water = nil
		}
	})
	if p := l.mind.Known.Places[id]; hidden == 0 || !missed || p == nil || p.Casts != 7 || p.Bites != 3 || *drinks < 4 {
		t.Errorf("hidden %d times, missed %v, %d drinks, and it remembers %+v", hidden, missed, *drinks, p)
	}
}

// It remembers a bank from which the water has since gone. It finds that out
// when it stands there, and goes on to the water that it sees.
func TestItFindsTheWaterThatMoved(t *testing.T) {
	t.Parallel()
	// From here it sees the pond, three and a half metres off, and more water far away.
	wrong := contracts.Vec3{X: 11.35, Y: 3.5, Z: 6.97}
	l, id, drinks := drinker(t, func(p *mind.Place) { p.Stood = &wrong }, func(*mind.Place, *contracts.Observation) {})
	if at := l.mind.Known.Places[id].Stood; *drinks < 4 || at != nil && *at == wrong {
		t.Errorf("%d drinks, and it still goes to %v: %v", *drinks, at, l.came)
	}
	if n := l.came["drink rejected target_out_of_range"]; n > 0 {
		t.Errorf("%d times it reached for water that was too far off", n)
	}
}

// At the water it drinks its fill, though its thought spoke of one drink.
func TestItDrinksItsFill(t *testing.T) {
	t.Parallel()
	drinks := 0
	s := script(t, nil, steps(mind.Wish{Do: mind.DoDrink, What: "water", Count: 1}), steps(mind.Wish{Do: mind.DoExplore, Count: 1}))
	s.l.alters = func(o *contracts.Observation) {
		drinks = 0
		for _, d := range s.l.ideas {
			if d.Verb == mind.Drink {
				drinks++
			}
		}
		o.Self.Body.Needs = contracts.Needs{Satiety: 0.9, Hydration: min(1, 0.2+0.25*contracts.UnitInterval(drinks)), Energy: 0.9}
	}
	s.l.over = func() bool { return s.n >= 2 }
	s.l.run(t, 20_000)
	if drinks != 3 {
		t.Errorf("%d drinks, want three to have enough: %v", drinks, s.l.came)
	}
}
