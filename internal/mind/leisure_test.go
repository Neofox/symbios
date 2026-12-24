package mind_test

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// Quiet time (C20): it rests, naps and fishes, and no thought comes meanwhile.

// Wanted by a thought, it goes to the water by itself, casts again and again
// for as long as that was meant to last, and hears afterwards how it went.
func TestItGoesFishing(t *testing.T) {
	t.Parallel()
	var news string
	var from, to contracts.Tick
	s := script(t, []contracts.ItemStack{stack("tool.rod", 1)},
		steps(mind.Wish{Do: mind.DoFish, Count: 6}),
		func(q mind.Question) mind.Answer { news = strings.Join(q.Scene.News, " | "); return goOn(q) })
	think := s.l.Think
	s.l.Think = func(q mind.Question) (mind.Answer, contracts.Tick) {
		if s.l.mind.Panel().Quiet != nil {
			t.Errorf("at tick %d it is asked about %s, in the middle of its quiet time", s.l.mind.Tick, q.About)
		}
		return think(q)
	}
	s.l.over = func() bool { return news != "" }
	s.l.run(t, 12000)
	casts, bites := 0, 0
	for _, e := range s.l.events {
		if f := e.Payload.FishedEvent; f != nil {
			casts++
			if from == 0 {
				from = e.Tick
			}
			to = e.Tick
			if f.ItemType != nil {
				bites++
			}
		}
	}
	t.Logf("%d casts, %d bites: %s", casts, bites, news)
	if casts < 15 || casts > 20 || (to-from)/600 > 6 {
		t.Errorf("%d casts in %d ticks for six minutes of fishing", casts, to-from)
	}
	if !strings.Contains(news, "go fishing") {
		t.Errorf("its next thought hears %q", news)
	}
	if k := s.l.mind.Known; bites > 0 && (len(k.Caught) == 0 || !slices.ContainsFunc(k.Moments, func(m mind.Moment) bool { return m.Verb == mind.Fish && m.Weight >= 500 })) {
		t.Errorf("it does not remember its first catch: %v", k.Caught)
	}
}

// Without a rod it says what is missing.
func TestItCannotFishWithoutARod(t *testing.T) {
	t.Parallel()
	news := ""
	s := script(t, nil, steps(mind.Wish{Do: mind.DoFish}), func(q mind.Question) mind.Answer { news = strings.Join(q.Scene.News, " "); return goOn(q) })
	s.l.over = func() bool { return news != "" }
	s.l.run(t, 3000)
	if !strings.Contains(news, "nothing to fish with") {
		t.Errorf("it heard %q", news)
	}
}

// A letter ends its fishing, and not its nap. A late thought ends neither.
func TestWhatEndsItsRest(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		do   mind.Deed
		ends bool
	}{{mind.DoFish, true}, {mind.DoRest, true}, {mind.DoNap, false}} {
		t.Run(string(tc.do), func(t *testing.T) {
			t.Parallel()
			var over contracts.Tick
			s := script(t, []contracts.ItemStack{stack("tool.rod", 1)}, steps(mind.Wish{Do: tc.do, Count: 15}), func(q mind.Question) mind.Answer { over = s0(over, q); return goOn(q) })
			s.l.visits = map[contracts.Tick][]contracts.NewLetter{4000: letterFrom("Anna", "Hello!")}
			began := contracts.Tick(0)
			s.l.over = func() bool {
				if began == 0 && s.l.mind.Panel().Quiet != nil {
					began = s.l.mind.Tick
				}
				return over != 0
			}
			s.l.run(t, 14000)
			quiet := s.l.mind.Tick - began
			if tc.ends != (quiet < 8000) || !tc.ends && quiet < 8800 {
				t.Errorf("a letter came after some six minutes of %s, and it was over after %d ticks", tc.do, quiet)
			}
		})
	}
}

func s0(over contracts.Tick, q mind.Question) contracts.Tick {
	if q.About == mind.Musing {
		return 1
	}
	return over
}

// It lights a fire in the campfire that it carries, sits down by it, and is
// warm.
func TestItLightsAFire(t *testing.T) {
	t.Parallel()
	news, felt := "", ""
	s := script(t, []contracts.ItemStack{stack("block.log", 9), stack("station.campfire", 1)},
		steps(mind.Wish{Do: mind.DoFire}, mind.Wish{Do: mind.DoRest, Count: 3}),
		func(q mind.Question) mind.Answer {
			news = strings.Join(q.Scene.News, " | ") + " / " + q.Scene.Time
			return goOn(q)
		})
	s.l.over = func() bool {
		if f := s.l.mind.Panel().Feels; f != nil && strings.Contains(*f, "by the fire") {
			felt = *f
		}
		return news != ""
	}
	s.l.run(t, 9000)
	t.Logf("%s; %s", felt, news)
	if strings.Contains(felt, " ,") || felt == "" || !strings.Contains(news, "light a fire: the fire burns") || !strings.Contains(news, "You are by the fire") {
		t.Errorf("it felt %q and heard %q", felt, news)
	}
	news = ""
	s = script(t, []contracts.ItemStack{stack("block.log", 9)}, steps(mind.Wish{Do: mind.DoFire}), func(q mind.Question) mind.Answer { news = strings.Join(q.Scene.News, " "); return goOn(q) })
	s.l.over = func() bool { return news != "" }
	s.l.run(t, 3000)
	if !strings.Contains(news, "no place for a fire") {
		t.Errorf("without a campfire it heard %q", news)
	}
}

// Left to itself it takes a break now and then, in more than one way, and its
// thoughts are at rest for a good part of the day. The other steps go on after.
func TestItIsNotAlwaysBusy(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("lives five hours, three times")
	}
	var all sync.WaitGroup
	for _, seed := range []uint64{2, 3, 5} {
		all.Go(func() {
			w := &wise{}
			l := newLife(t, mind.Birth{Seed: seed}, false, w.think)
			l.carries = []contracts.ItemStack{stack("food.berry", 3), stack("tool.rod", 1)}
			asked, during := 0, 0
			w.hear = func(q mind.Question) {
				// One can come in the very moment in which it puts its thoughts aside.
				if asked++; l.mind.Panel().Quiet != nil && q.About != mind.DayOver && l.mind.Inner.Steps[0].Began != l.mind.Tick {
					during++
				}
			}
			ways, breaks, calm, awake := map[mind.Deed]bool{}, 0, 0, 0
			last := contracts.Tick(-1)
			l.over = func() bool {
				if now := l.mind.Tick / 600; now != last { // once a minute
					last = now
					awake++
					if l.mind.Panel().Quiet != nil {
						calm++
						if d := l.mind.Inner.Steps[0].Do; !ways[d] {
							ways[d] = true
						}
					}
				}
				return false
			}
			l.run(t, 5*36000)
			for i, v := range l.ideas {
				if (v.Verb == mind.Rest || v.Verb == mind.Fish || v.Verb == mind.Sleep) && (i == 0 || l.ideas[i-1].Verb != v.Verb) {
					breaks++
				}
			}
			share := calm * 100 / awake
			// It remembers of each water how often it cast there, and what bit.
			casts, bites := 0, 0
			for _, p := range l.mind.Known.Places {
				casts, bites = casts+p.Casts, bites+p.Bites
			}
			for _, e := range l.events {
				if f := e.Payload.FishedEvent; f != nil {
					if casts--; f.ItemType != nil {
						bites--
					}
				}
			}
			if casts != 0 || bites != 0 {
				t.Errorf("life %d: its memory of the waters is off by %d casts and %d bites", seed, casts, bites)
			}
			t.Logf("life %d: quiet for %d%% of five hours, in %d breaks and %d ways, caught %v, asked %d questions", seed, share, breaks, len(ways), l.mind.Known.Caught, asked)
			if share < 12 || share > 45 || len(ways) < 2 || during > 0 || asked < 60 {
				t.Errorf("life %d: quiet for %d%%, %d ways, %d of %d questions in its quiet time", seed, share, len(ways), during, asked)
			}
		})
	}
	all.Wait()
}

// What an independent reviewer found in its quiet time.

// Its memory knows ice, too. When the ponds are frozen it does not walk from
// one to the next.
func TestItDoesNotFishInIce(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("lives four hours, three times")
	}
	var all sync.WaitGroup
	for _, seed := range []uint64{2, 3, 5} {
		all.Go(func() {
			w := &wise{}
			l := newLife(t, mind.Birth{Seed: seed}, false, w.think)
			l.carries = []contracts.ItemStack{stack("food.berry", 3), stack("tool.rod", 1)}
			l.alters = func(o *contracts.Observation) {
				for i := range o.Water {
					if o.Water[i].Kind == contracts.WaterBodyKindPool {
						o.Water[i].Frozen, o.Water[i].Cast = new(true), nil
					}
				}
			}
			l.run(t, 4*36000)
			row, most := 0, 0
			for _, i := range l.ideas {
				if row++; i.Why != "It wants to fish there." {
					row = 0
				}
				most = max(most, row)
			}
			if most > 4 {
				t.Errorf("life %d: with ice on the ponds it walked %d times in a row to fish somewhere", seed, most)
			}
		})
	}
	all.Wait()
	news := ""
	s := script(t, []contracts.ItemStack{stack("tool.rod", 1)}, steps(mind.Wish{Do: mind.DoFish}), func(q mind.Question) mind.Answer {
		news = strings.Join(q.Scene.News, " | ")
		return goOn(q)
	})
	s.l.alters = func(o *contracts.Observation) {
		for i := range o.Water {
			o.Water[i].Frozen, o.Water[i].Cast = new(true), nil
		}
	}
	s.l.over = func() bool { return news != "" }
	s.l.run(t, 6000)
	if !strings.Contains(news, "no water near by to fish in") {
		t.Errorf("with ice on all water it heard %q", news)
	}
}

// A letter that no thought fetches does not cost it its rest for ever. And
// one that ends a rest does not bring the next one on at once.
func TestALetterAndItsBreaks(t *testing.T) {
	t.Parallel()
	begins := func(l *life) (at []contracts.Tick) {
		for i, d := range l.ideas {
			if d.Verb == mind.Rest && d.Layer == mind.BuiltIn && (i == 0 || l.ideas[i-1].Verb != mind.Rest) {
				at = append(at, l.since[i])
			}
		}
		return at
	}
	busy := steps(mind.Wish{Do: mind.DoExplore, Count: 5}, mind.Wish{Do: mind.DoExplore, Count: 5})
	s := script(t, nil, busy)
	s.l.visits = map[contracts.Tick][]contracts.NewLetter{600: letterFrom("Anna", "Hello!")}
	s.l.run(t, 3*36000)
	if n := len(begins(s.l)); n < 3 {
		t.Errorf("with an unread letter it took %d breaks in three hours", n)
	}

	s = script(t, nil, busy)
	var rang contracts.Tick
	s.l.over = func() bool {
		if rang == 0 && s.l.mind.Doing != nil && s.l.mind.Doing.Idea.Verb == mind.Rest && s.l.mind.Tick > 600 {
			rang = s.l.mind.Tick
			s.l.visits = map[contracts.Tick][]contracts.NewLetter{rang + 100: letterFrom("Anna", "Hello!")}
		}
		return rang > 0 && s.l.mind.Tick > rang+12000
	}
	s.l.run(t, 4*36000)
	for _, at := range begins(s.l) {
		if at > rang && at < rang+9000 {
			t.Errorf("a letter ended its rest at %d, and it sat down again at %d", rang, at)
		}
	}
	if rang == 0 {
		t.Error("it never rested")
	}
}

// A break that begins just before dusk ends when it goes home. In the evening
// it has thoughts again.
func TestDuskEndsItsRest(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("lives a day")
	}
	var dusk contracts.Tick
	evening := 0
	s := script(t, nil, steps(mind.Wish{Do: mind.DoRest, Count: 1}, mind.Wish{Do: mind.DoRest, Count: 1}))
	think := s.l.Think
	s.l.Think = func(q mind.Question) (mind.Answer, contracts.Tick) {
		if dusk > 0 {
			evening++
		}
		return think(q)
	}
	s.l.over = func() bool {
		m := s.l.mind
		if v := m.View; dusk == 0 && v != nil && v.Environment.TimeOfDay > 0.6 && v.Environment.Daylight < 0.16 {
			dusk = m.Tick
			m.Known.Places["ent_000036"] = &mind.Place{Kind: "furniture.bed", At: contracts.Vec3{X: -9, Y: 7, Z: 11.75}, Seen: dusk, Went: dusk, Bed: true} // it knows the way
			m.Inner.Steps = append([]mind.Step{{Do: mind.DoRest, Count: 15, By: mind.BuiltIn}}, m.Inner.Steps...)
		}
		return dusk > 0 && m.Tick > dusk+18000
	}
	s.l.run(t, 230_000)
	if dusk == 0 || evening < 4 {
		t.Errorf("dusk came at %d, and in the half hour after that it had %d thoughts", dusk, evening)
	}
}

// One thing that came up on its line once does not make it fish for more of them. And no
// answer orders more than one long rest.
func TestItIsNotSentToFishForTwigs(t *testing.T) {
	t.Parallel()
	// Of wool there is none to find here.
	s := script(t, []contracts.ItemStack{stack("material.wool", 1), stack("tool.rod", 1)}, steps(mind.Wish{Do: mind.DoGet, What: "material.wool", Count: 8}), goOn)
	s.l.over = func() bool {
		s.l.mind.Known.Caught = map[string]int{"material.fish": 5, "material.wool": 1}
		return false
	}
	s.l.run(t, 6000)
	for _, i := range s.l.ideas {
		if i.Verb == mind.Fish && i.Layer != mind.BuiltIn {
			t.Fatalf("it fishes for wool: %+v", i)
		}
	}

	all := make([]mind.Wish, 12)
	for i := range all {
		all[i] = mind.Wish{Do: []mind.Deed{mind.DoRest, mind.DoNap}[i%2], Count: 20}
	}
	next := contracts.Tick(0)
	s = script(t, nil, steps(all...), func(q mind.Question) mind.Answer { next = s.l.mind.Tick; return goOn(q) })
	s.l.over = func() bool { return next != 0 }
	s.l.run(t, 3*36000)
	if next == 0 || next > 25*600 {
		t.Errorf("after an answer of twelve rests its next thought came at tick %d", next)
	}
}

// In a stove it lights its fire as in a campfire, and prefers it to one outside.
func TestItLightsTheStove(t *testing.T) {
	t.Parallel()
	news, sees := "", ""
	s := script(t, []contracts.ItemStack{stack("station.stove", 1), stack("station.campfire", 1), stack("block.log", 6)},
		steps(mind.Wish{Do: mind.DoSetDown, What: "campfire"}, mind.Wish{Do: mind.DoSetDown, What: "stove"}, mind.Wish{Do: mind.DoFire}, mind.Wish{Do: mind.DoRest, What: "stove", Count: 2}),
		func(q mind.Question) mind.Answer {
			news, sees = strings.Join(q.Scene.News, "\n"), strings.Join(q.Scene.Sees, "\n")
			return goOn(q)
		})
	s.l.over = func() bool { return news != "" }
	s.l.run(t, 9000)
	if !strings.Contains(news, "the fire burns") || !strings.Contains(sees, "stove (thing)") || strings.Count(sees, "a fire burns in it") != 1 || !strings.Contains(news, "light a fire in the stove") {
		t.Errorf("it heard\n%s\nand saw\n%s\n%v", news, sees, s.l.came)
	}
}
