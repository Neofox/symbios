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
	if felt == "" || !strings.Contains(news, "light a fire: the fire burns") || !strings.Contains(news, "You are by the fire") {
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
			for id, p := range l.mind.Known.Places {
				if p.Casts > 0 {
					t.Logf("life %d: %d casts into %s, %d blocks wide, %d bites", seed, p.Casts, id, p.Wide, p.Bites)
				}
			}
			t.Logf("life %d: quiet for %d%% of five hours, in %d breaks and %d ways, caught %v, asked %d questions", seed, share, breaks, len(ways), l.mind.Known.Caught, asked)
			if share < 12 || share > 45 || len(ways) < 2 || during > 0 || asked < 60 {
				t.Errorf("life %d: quiet for %d%%, %d ways, %d of %d questions in its quiet time", seed, share, len(ways), during, asked)
			}
		})
	}
	all.Wait()
}
