package mind_test

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// wise is a made-up model. At a glance it knows some fruit, and is not sure of
// most things. When it thinks a little it knows the rest of the fruit, but is
// wrong about mushrooms. And it has a few ideas of what goes together. Its
// answers take as long as real ones may.
type wise struct {
	asked []mind.Question
	hear  func(mind.Question)
	idled bool
	// off is a layer that never answers.
	off map[mind.Layer]string
}

func (w *wise) think(q mind.Question) (mind.Answer, contracts.Tick) {
	w.asked = append(w.asked, q)
	if w.hear != nil {
		w.hear(q)
	}
	if why := w.off[q.Layer]; why != "" {
		return mind.Answer{Failed: why, Micros: 0}, 20
	}
	fruit := func(kind string) bool {
		_, name, _ := strings.Cut(kind, ".")
		return name == "plum" || name == "apple" || name == "berry" || name == "nut"
	}
	a := mind.Answer{Micros: 100}
	switch q.Layer {
	case mind.Judgement:
		a.Judged = map[string]mind.Judged{}
		for _, j := range q.Judge {
			kind, food := strings.CutPrefix(j.Name, "food ")
			switch {
			case !food && q.About == mind.Strange:
				a.Judged[j.Name] = mind.Judged{Permille: 700, Option: "small"}
			case !food:
				// What could be made of its things is worth a little at first.
				a.Judged[j.Name] = mind.Judged{Permille: 700, Option: "deep"}
				if q.About == mind.Idle && !w.idled {
					w.idled, a.Judged[j.Name] = true, mind.Judged{Permille: 700, Option: "small"}
				}
			case strings.HasSuffix(kind, ".plum") || strings.HasSuffix(kind, ".apple"):
				a.Judged[j.Name] = mind.Judged{Permille: 960}
			case strings.HasPrefix(kind, "furniture.") || strings.HasPrefix(kind, "tool."):
				a.Judged[j.Name] = mind.Judged{Permille: 20}
			default:
				a.Judged[j.Name] = mind.Judged{Permille: 500}
			}
		}
		return a, 10
	case mind.SmallThought:
		a.Thought, a.Micros = "What is this?", 9000
		for _, kind := range q.Of {
			says := mind.NotFood
			if fruit(kind) || strings.HasSuffix(kind, "mushroom") {
				says = mind.Food
			}
			a.Guesses = append(a.Guesses, mind.Guess{Says: says, Kind: kind})
		}
		if q.About == mind.Idle {
			a.Thought, a.Guesses = "Resin is sticky.", []mind.Guess{{Says: mind.Together, Items: []string{"material.resin", "material.twig"}}, {Says: mind.Together, Items: []string{"block.stone", "material.resin"}}}
		}
		if q.About == mind.DayOver {
			a.Thought, a.Guesses = "Hard things are not to be eaten.", []mind.Guess{{Says: mind.NotFood, Kind: "block.*"}}
		}
		return a, 60
	}
	a.Thought, a.Micros = "Some things might go together.", 90_000
	for _, pair := range [][]string{{"block.stone", "material.twig"}, {"material.reed", "material.twig"}, {"material.resin", "material.twig"}, {"material.rope", "block.thatch"}, {"block.moon", "material.twig"}} {
		a.Guesses = append(a.Guesses, mind.Guess{Says: mind.Together, Items: pair})
	}
	return a, 1800
}

// TestWatchItThink prints what a life asks: MIND_HOURS=12 go test -run WatchItThink -v.
func TestWatchItThink(t *testing.T) {
	hours, _ := strconv.ParseFloat(os.Getenv("MIND_HOURS"), 64)
	if hours == 0 {
		t.Skip("set MIND_HOURS")
	}
	seed, _ := strconv.ParseUint(os.Getenv("MIND_SEED"), 10, 64)
	w := &wise{}
	l := liveWith(t, mind.Birth{Seed: seed}, contracts.Tick(hours*36000), false, w.think)
	for i, q := range w.asked {
		if i < 40 || i > len(w.asked)-10 {
			t.Logf("%3d layer %d %-8s %v", i, q.Layer, q.About, q.Of)
		}
	}
	th := l.mind.Thinking
	t.Logf("asked %v, right %v, wrong %v, spent %v", th.Asked, th.Right, th.Wrong, th.Micros)
	layers := map[mind.Layer]map[mind.Verb]int{}
	for _, i := range l.ideas {
		if layers[i.Layer] == nil {
			layers[i.Layer] = map[mind.Verb]int{}
		}
		layers[i.Layer][i.Verb]++
	}
	for layer := range mind.Layer(5) {
		t.Logf("layer %d did %v", layer, layers[layer])
	}
	for name, h := range l.mind.Known.Hunches {
		t.Logf("  still supposes %s (layer %d, %d attempts)", name, h.Layer, h.Fails)
	}
	t.Logf("families %v", l.mind.Known.Families())
	for _, s := range l.mind.Known.Skills {
		t.Logf("  can make %-24s worked %d failed %d known %v", s.Makes, s.Worked, s.Failed, s.Known())
	}
	raw, _ := l.mind.Save()
	t.Logf("save %d bytes", len(raw))
}

// Proof 11: every layer does its share. The five of them all had ideas that
// it acted on. With no answers from layers 2 to 4 it lives on. And what took a
// model at first is later handled by a rule of its own, on kinds it never met
// when it made the rule.
func TestEveryLayerDoesItsShare(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("lives six days")
	}
	const day = 12 * 36000
	var mu sync.Mutex
	did, byRule := map[mind.Layer]int{}, 0
	asked := [2]int{} // strange things asked about on the first and the second day
	var all sync.WaitGroup
	for _, seed := range []uint64{1, 3, 6} {
		all.Go(func() {
			var l *life
			w := &wise{}
			w.hear = func(q mind.Question) {
				if q.About != mind.Strange {
					return
				}
				mu.Lock()
				defer mu.Unlock()
				if q.Layer == mind.Judgement {
					asked[min(1, int(l.mind.Tick/day))]++
				}
				for _, kind := range q.Of {
					group, _, _ := strings.Cut(kind, ".")
					sort := group + ".*"
					if have := l.mind.Known.Kinds[kind]; have != nil && len(have.Has) > 0 {
						sort += " with something growing on it"
					}
					if says := l.mind.Known.Families()[sort]; says != "" {
						t.Errorf("start %d: it asked about %s although it holds that %s is %s", seed, kind, sort, says)
					}
				}
			}
			l = newLife(t, mind.Birth{Seed: seed}, true, w.think)
			l.run(t, 2*day)
			mu.Lock()
			defer mu.Unlock()
			for _, i := range l.ideas {
				did[i.Layer]++
			}
			// Its rule about blocks came with the third kind that it tasted. How
			// many kinds did it first come by after that, and never asked about?
			tasted, ruled := map[string]bool{}, contracts.Tick(0)
			for n, i := range l.ideas {
				if i.Verb == mind.Eat && strings.HasPrefix(i.Kind, "block.") && !tasted[i.Kind] {
					if tasted[i.Kind] = true; len(tasted) == 3 {
						ruled = l.since[n]
					}
				}
			}
			for name, kind := range l.mind.Known.Kinds {
				if strings.HasPrefix(name, "block.") && ruled > 0 && kind.First > ruled && !kind.Asked {
					byRule++
				}
			}
			for name := range l.mind.Known.Hunches {
				if strings.Contains(name, "moon") {
					t.Errorf("start %d: it took over a thing that nobody ever saw: %s", seed, name)
				}
			}
			// The record, answers and all, lived again is the same life.
			again := mind.New()
			for _, in := range l.inputs {
				if _, err := again.Take(in); err != nil {
					t.Error(err)
					return
				}
			}
			if a, b := save(t, again), save(t, l.mind); a != b {
				t.Errorf("start %d: lived again, it was another life", seed)
			}
			t.Logf("start %d: asked %v, tried %v right and %v wrong, families %v", seed, l.mind.Thinking.Asked, l.mind.Thinking.Right, l.mind.Thinking.Wrong, l.mind.Known.Families())
		})
	}
	all.Wait()
	t.Logf("ideas it acted on, by layer: %v; asked about strange things %v; %d kinds of block left to its own rule", did, asked, byRule)
	for layer := range mind.Layer(5) {
		if did[layer] == 0 {
			t.Errorf("nothing it did came from layer %d", layer)
		}
	}
	if asked[1] >= asked[0] {
		t.Errorf("it asked %d times about strange things on the first day and %d on the second", asked[0], asked[1])
	}
	if byRule == 0 {
		t.Error("no new kind was left to a rule of its own")
	}
}

// With every layer above its own cut off, the creature lives as well as ever,
// and does not keep asking.
func TestItLivesOnWithoutModels(t *testing.T) {
	t.Parallel()
	for _, why := range []string{"off", "no_money", "error"} {
		w := &wise{off: map[mind.Layer]string{mind.Judgement: why, mind.SmallThought: why, mind.DeepThought: why}}
		l := liveWith(t, mind.Birth{Seed: 3}, 6*36000, false, w.think)
		for _, i := range l.ideas {
			if i.Layer > mind.Experience {
				t.Errorf("%s: an idea from layer %d", why, i.Layer)
			}
		}
		if len(w.asked) == 0 || len(w.asked) > 20 || len(l.mind.Known.Hunches) > 0 || len(l.ideas) < 200 || len(l.mind.Known.Kinds) < 30 {
			t.Errorf("%s: it asked %d times in six hours, did %d things and met %d kinds", why, len(w.asked), len(l.ideas), len(l.mind.Known.Kinds))
		}
	}
}

// Proof 6, a model's half: its idea is a guess, kept apart from what the
// creature knows, until the creature has tried it. Then only what the world
// answered counts.
func TestAnIdeaIsNoKnowledge(t *testing.T) {
	t.Parallel()
	d := newDreamland(t, 5, mind.Character{Curious: 700, Careful: 300, Patient: 300, Playful: 300})
	lies := 0
	d.think = func(q mind.Question) mind.Answer {
		a := mind.Answer{ID: q.ID}
		if q.Layer != mind.Judgement {
			a.Thought = "Everything here is food."
			for _, kind := range q.Of {
				a.Guesses = append(a.Guesses, mind.Guess{Says: mind.Food, Kind: kind})
			}
			return a
		}
		a.Judged = map[string]mind.Judged{"worth": {Permille: 900, Option: "small"}}
		for _, kind := range q.Of {
			a.Judged["food "+kind] = mind.Judged{Permille: 990}
			lies++
		}
		return a
	}
	k := &d.m.Known
	most := 0
	for h := 1; h <= 60; h++ {
		d.liveUntil(contracts.Tick(h * hour / 2))
		most = max(most, len(k.Hunches))
		for _, hunch := range k.Hunches {
			kind := k.Kinds[hunch.Guess.Kind]
			if hunch.Guess.Says != mind.Food || hunch.Layer < mind.Judgement {
				t.Fatalf("a hunch %+v", hunch)
			}
			if kind != nil && (kind.Tried[mind.Eat] == mind.Good || kind.Tried[mind.Eat] == "not_food") {
				t.Fatalf("it still supposes %s though it has tried", hunch.Guess.Kind)
			}
		}
	}
	th := d.m.Thinking
	right, wrong := th.Right[2]+th.Right[3], th.Wrong[2]+th.Wrong[3]
	t.Logf("%d things called food, %d open at most; tried %d right and %d wrong", lies, most, right, wrong)
	if lies < 10 || most < 3 || right < 1 || wrong < 5 {
		t.Error("the ideas were not put to the test")
	}
	// All it holds to be good to eat it has eaten, whatever it was told.
	for name, kind := range k.Kinds {
		if kind.Tried[mind.Eat] == mind.Good && !d.edible(name) {
			t.Errorf("it holds %s to be food", name)
		}
	}
}

// An answer counts only while it waits for that one.
func TestALateAnswerIsNone(t *testing.T) {
	d := newDreamland(t, 5, mind.Character{Curious: 700, Careful: 300, Patient: 300, Playful: 300})
	var open *mind.Question
	d.hold = func(q mind.Question) { open = &q }
	for h := 1; open == nil && h < 100; h++ {
		d.liveUntil(contracts.Tick(h * hour / 10))
	}
	if open == nil || d.m.Thinking.Asking == nil {
		t.Fatal("it asked nothing")
	}
	yes := func(id string) mind.Input {
		a := mind.Answer{ID: id, Judged: map[string]mind.Judged{}}
		for _, kind := range open.Of {
			a.Judged["food "+kind] = mind.Judged{Permille: 999}
		}
		return mind.Input{Answer: &a}
	}
	take := func(in mind.Input) {
		t.Helper()
		if _, err := d.m.Take(in); err != nil {
			t.Fatal(err)
		}
	}
	take(yes("req_ofsomebody"))
	if len(d.m.Known.Hunches) != 0 || d.m.Thinking.Asking == nil {
		t.Fatal("it took the answer to another question")
	}
	first := *open
	d.liveUntil(d.tick + hour/3) // twenty minutes: it no longer waits
	if a := d.m.Thinking.Asking; a != nil && a.ID == first.ID {
		t.Fatal("it waits for ever")
	}
	take(yes(first.ID))
	if len(d.m.Known.Hunches) != 0 {
		t.Fatal("it took an answer it had given up on")
	}
}

// A creature with an idea of a model makes the thing, and from then on makes
// it by itself: elsewhere, with other pieces and unpaid.
func TestWithHelpAndThenWithout(t *testing.T) {
	t.Parallel()
	d := newDreamland(t, 11, mind.Character{Curious: 650, Careful: 300, Patient: 300, Playful: 500})
	d.hidden = true // it does not see by itself what its things could become
	paid := 0
	d.think = func(q mind.Question) mind.Answer {
		paid++
		a := mind.Answer{ID: q.ID, Judged: map[string]mind.Judged{"worth": {Permille: 800, Option: "deep"}}}
		if q.Layer == mind.DeepThought {
			a = mind.Answer{ID: q.ID, Thought: "Those two look as if they belonged together.", Guesses: []mind.Guess{{Says: mind.Together, Items: []string{"material.p6", "material.p3"}}}}
		}
		return a
	}
	for h := 1; len(d.toys) == 0 && h < 24*12; h++ {
		d.liveUntil(contracts.Tick(h * hour))
	}
	if len(d.toys) == 0 || d.m.Thinking.Right[mind.DeepThought] != 1 {
		t.Fatalf("no toy after twelve days; tried %v right, %v wrong", d.m.Thinking.Right, d.m.Thinking.Wrong)
	}
	first := d.tick
	d.hidden, d.think = false, nil // no model answers any more
	before := len(d.toys)
	d.liveUntil(first + 6*12*hour)
	s := d.m.Known.Skills["recipe.toy"]
	t.Logf("the first toy after %.1f days and %d questions, %d more in six days without any", float64(first)/(12*hour), paid, len(d.toys)-before)
	if len(d.toys)-before < 3 || s == nil || !s.Known() {
		t.Fatalf("it did not go on by itself: %d more, %+v", len(d.toys)-before, s)
	}
}

// For two days nothing it wants comes to anything, resting and sleeping
// included. It gets over that, does not ask without pause, and has learned
// nothing from it: a bite that never happened says nothing about the food.
func TestWhenNothingWorks(t *testing.T) {
	t.Parallel()
	for _, reason := range []contracts.ActionReasonCode{contracts.ActionReasonCodeExpired, contracts.ActionReasonCodeCancelledByIssuer, contracts.ActionReasonCodeWorldPaused} {
		d := newDreamland(t, 8, mind.Character{Curious: 700, Careful: 300, Patient: 300, Playful: 300})
		d.refuse = reason
		d.liveUntil(24 * hour)
		if n := d.m.Commands; n < 100 || n > 24*hour/20 {
			t.Errorf("%s: it wanted %d things in two days", reason, n)
		}
		for name, kind := range d.m.Known.Kinds {
			if len(kind.Tried) > 0 || len(kind.Times) > 0 {
				t.Errorf("%s: it thinks it tried %s: %v", reason, name, kind.Tried)
			}
		}
		if raw := save(t, d.m); len(raw) == 0 {
			t.Error("no save")
		}
		d.refuse = ""
		d.liveUntil(48 * hour)
		tasted := 0
		for _, kind := range d.m.Known.Kinds {
			if kind.Tried[mind.Eat] != "" {
				tasted++
			}
		}
		if tasted < 5 || len(d.toys) == 0 {
			t.Errorf("%s: afterwards it tasted %d things and made %d toys", reason, tasted, len(d.toys))
		}
	}
}

// A question that got no answer may have been paid for all the same. It does
// not come again under another name.
func TestALostQuestionIsNotAskedAgain(t *testing.T) {
	t.Parallel()
	d := newDreamland(t, 5, mind.Character{Curious: 700, Careful: 300, Patient: 300, Playful: 300})
	asked, idle := map[string]int{}, 0
	d.hold = func(q mind.Question) {
		for _, of := range q.Of {
			asked[string(q.About)+" "+of]++
		}
		if q.About == mind.Idle {
			idle++
		}
	}
	d.liveUntil(5 * 12 * hour)
	for what, n := range asked {
		if n > 1 && what[:6] != string(mind.Failing)[:6] {
			t.Errorf("it asked %d times about %s", n, what)
		}
	}
	if len(asked) < 3 || idle > 6 {
		t.Errorf("in five days it asked about %d things, and %d times what to make", len(asked), idle)
	}
}

// A rule about a whole family can be wrong: here one in five
// kinds that bear something is food, and three bad ones make it think that none is. It puts the rule to the test now
// and then, and one exception ends it.
func TestARuleOfAFamilyIsPutToTheTest(t *testing.T) {
	t.Parallel()
	held, ended := 0, 0
	const creatures = 12
	for seed := range uint64(creatures) {
		d := newDreamland(t, 40+seed, mind.Character{Curious: 700, Careful: 300, Patient: 300, Playful: 300})
		d.scarce = true
		was := false
		for h := 1; h <= 10*12; h++ {
			d.liveUntil(contracts.Tick(h * hour))
			now := false // of either sort: with something on it, or bare
			for of, says := range d.m.Known.Families() {
				now = now || says == mind.NotFood && strings.HasPrefix(of, "scenery.* with")
			}
			if now && !was {
				held++
			}
			if was && !now {
				ended++
			}
			was = now
		}
	}
	t.Logf("of %d creatures %d came to think that nothing that grows is food, and %d of them found out better in ten days", creatures, held, ended)
	if held < 4 || ended*3 < held*2 {
		t.Errorf("%d held it and %d found out", held, ended)
	}
}

// Something can come of many of one thing. The creature gathers more of it, one
// after the other, until the world has something to make of them.
func TestManyOfOneThing(t *testing.T) {
	t.Parallel()
	d := newDreamland(t, 11, mind.Character{Curious: 650, Careful: 300, Patient: 300, Playful: 500})
	d.think = func(q mind.Question) mind.Answer {
		if q.Layer == mind.DeepThought {
			d.strings = true
			return mind.Answer{ID: q.ID, Thought: "Many of them might hold.", Guesses: []mind.Guess{{Says: mind.Together, Items: []string{"material.p9"}}, {Says: mind.Together, Items: []string{"material.p12"}}}}
		}
		return mind.Answer{ID: q.ID, Judged: map[string]mind.Judged{"worth": {Permille: 800, Option: "deep"}}}
	}
	for h := 1; d.m.Known.Skills["recipe.string"] == nil && h < 20*12; h++ {
		d.liveUntil(contracts.Tick(h * hour))
	}
	d.liveUntil(d.tick + 5*12*hour)
	th := d.m.Thinking
	t.Logf("tried %v right and %v wrong", th.Right, th.Wrong)
	if d.m.Known.Skills["recipe.string"] == nil || th.Right[mind.DeepThought] != 1 {
		t.Errorf("it made no string: %v", d.m.Known.Skills)
	}
	// Nothing comes of the other, and it does not go on for ever.
	if d.m.Known.Hunches["together material.p12"] != nil || !d.m.Known.Bygone["together material.p12"] {
		t.Errorf("it still wonders: %v", d.m.Known.Hunches)
	}
}

// A question says what a thing looks like and what grows on it, as far as the
// creature has seen it.
func TestAQuestionDescribesWhatItIsAbout(t *testing.T) {
	t.Parallel()
	with, plants := 0, 0
	w := &wise{hear: nil}
	w.hear = func(q mind.Question) {
		for _, l := range q.Facts.Asks {
			if l.Is == "" {
				t.Errorf("it asks about %s and does not say what sort of thing it is", l.Kind)
			}
			if l.Is == "plant" {
				plants++
			}
			for _, j := range q.Judge {
				if len(l.Has) > 0 && j.Name == "food "+l.Kind {
					with++
					if !strings.Contains(j.Ask, l.Has[0]) {
						t.Errorf("it saw %v on %s and does not say so: %s", l.Has, l.Kind, j.Ask)
					}
				}
			}
		}
	}
	for _, seed := range []uint64{1, 3, 6} {
		liveWith(t, mind.Birth{Seed: seed}, 2*36000, false, w.think)
	}
	if with < 2 || plants < 3 {
		t.Errorf("%d questions about something with fruit on it, and %d about plants", with, plants)
	}
}
