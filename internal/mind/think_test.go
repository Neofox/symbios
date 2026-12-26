package mind_test

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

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
	for _, n := range l.mind.Thinking.Notes {
		t.Logf("  thought: %s  said: %s", n.Thought, n.Said)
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
	did, byRule, tested := map[mind.Layer]int{}, 0, 0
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
			for name := range l.mind.Known.Hunches {
				if strings.Contains(name, "moon") {
					t.Errorf("start %d: it took over a thing that nobody ever saw: %s", seed, name)
				}
			}
			// The record, answers and all, lived again is the same life.
			again := mind.New()
			rules := l.mind.Known.Families()
			ruled := map[string]contracts.Tick{}
			for _, in := range l.inputs {
				before := again.Doing
				if _, err := again.Take(in); err != nil {
					t.Error(err)
					return
				}
				// Date each actual family rule at the taste that established
				// it. Different lives come by different kinds of things.
				if before != nil && before.Idea.Verb == mind.Eat && again.Doing != before {
					for family, says := range again.Known.Families() {
						if rules[family] == says && ruled[family] == 0 {
							ruled[family] = again.Tick
						}
					}
				}
			}
			for name, kind := range l.mind.Known.Kinds {
				if since := ruled[mind.FamilyOf(&l.mind.Known, name)]; since > 0 && kind.First > since && !kind.Asked {
					byRule++
				}
			}
			if checksNewKind(t, l, ruled) {
				tested++
			}
			if a, b := save(t, again), save(t, l.mind); a != b {
				t.Errorf("start %d: lived again, it was another life", seed)
			}
			t.Logf("start %d: asked %v, tried %v right and %v wrong, families %v", seed, l.mind.Thinking.Asked, l.mind.Thinking.Right, l.mind.Thinking.Wrong, l.mind.Known.Families())
		})
	}
	all.Wait()
	t.Logf("ideas it acted on, by layer: %v; asked about strange things %v; %d later kinds left to its rules; %d controlled encounters", did, asked, byRule, tested)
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
	if tested == 0 {
		t.Error("no rule learned on the island spared it a judgement on a fresh item")
	}
}

// checksNewKind compares two copies after the two days. Only the second
// forgets the tastes behind the rule. It must ask about the very same item,
// so missing the item, or being unable to ask at all, cannot pass the test.
func checksNewKind(t *testing.T, l *life, ruled map[string]contracts.Tick) bool {
	t.Helper()
	island, err := installed()
	if err != nil {
		t.Error(err)
		return false
	}
	held := map[contracts.Slug]bool{}
	for _, in := range l.inputs {
		if in.Reply != nil && in.Reply.MindSeen != nil {
			if pack := in.Reply.MindSeen.Observation.Self.Inventory; pack != nil {
				for _, item := range pack.Items {
					held[item.ItemType] = true
				}
			}
		}
	}
	for _, r := range island.Manifest.Recipes {
		if len(r.Outputs) != 1 {
			continue
		}
		item := r.Outputs[0].ItemType
		name := string(item)
		family := mind.FamilyOf(&l.mind.Known, name)
		if ruled[family] == 0 || held[item] || l.mind.Known.Kinds[name] != nil {
			continue
		}
		raw := []byte(save(t, l.mind))
		for _, forget := range []bool{false, true} {
			m, err := mind.Load(raw)
			if err != nil {
				t.Error(err)
				return false
			}
			if forget {
				for k, kind := range m.Known.Kinds {
					if mind.FamilyOf(&m.Known, k) == family {
						delete(kind.Tried, mind.Eat)
					}
				}
			}
			q := mind.QuestionAfterMaking(m, r)
			kind := m.Known.Kinds[name]
			asked := q != nil && q.Layer == mind.Judgement && q.About == mind.Strange && slices.Contains(q.Of, name)
			if kind == nil || kind.First <= l.mind.Tick || kind.Asked != forget || asked != forget {
				t.Errorf("start %d: fresh %s, forgot tastes %v, asked %v", l.mind.Birth.Seed, name, forget, asked)
				return false
			}
		}
		return true
	}
	return false
}

// With every layer above its own cut off, the creature lives as well as ever,
// and does not keep asking.
func TestItLivesOnWithoutModels(t *testing.T) {
	t.Parallel()
	for _, why := range []string{"off", "no_money", "error"} {
		t.Run(why, func(t *testing.T) {
			t.Parallel()
			itLivesOnWithoutModels(t, why)
		})
	}
}

func itLivesOnWithoutModels(t *testing.T, why string) {
	{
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
	lies, most, thoughts := 0, 0, 0
	k := &d.m.Known
	d.think = func(q mind.Question) mind.Answer {
		most = max(most, len(k.Hunches))
		a := mind.Answer{ID: q.ID}
		if q.Layer != mind.Judgement {
			a.Thought = "Everything here is food."
			if thoughts++; thoughts%6 == 0 {
				a.Inwards.Steps = tastes(q.Scene, 1)
			}
			return a
		}
		a.Judged = map[string]mind.Judged{"worth": {Permille: 100}}
		for _, kind := range q.Of {
			a.Judged["food "+kind] = mind.Judged{Permille: 990}
			lies++
		}
		return a
	}
	for h := 1; h <= 60; h++ {
		d.liveUntil(contracts.Tick(h * hour / 2))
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

// tastes are steps to eat what the creature supposes to be food.
func tastes(s *mind.Scene, most int) []mind.Wish {
	var out []mind.Wish
	for _, h := range s.Supposes {
		what, food := strings.CutSuffix(h, " is good to eat.")
		what = strings.ToLower(strings.TrimPrefix(what, "The "))
		if m := mark(s.Sees, " "+what+" ("); food && m != "" && len(out) < most {
			out = append(out, mind.Wish{Do: mind.DoEat, What: m})
		}
	}
	return append(out, mind.Wish{Do: mind.DoExplore, Count: 2})
}

// tries are steps to try together what the creature supposes to go together.
func tries(s *mind.Scene, most int) []mind.Wish {
	var out []mind.Wish
	for _, h := range s.Supposes {
		what, together := strings.CutPrefix(h, "Something comes of ")
		what, both := strings.CutSuffix(strings.TrimSuffix(what, "."), " together")
		what = strings.TrimPrefix(what, "a lot of ")
		if together && len(out) < most {
			if items := strings.Split(what, " and "); both || len(items) == 1 {
				out = append(out, mind.Wish{Do: mind.DoTry, Items: items})
			}
		}
	}
	return append(out, mind.Wish{Do: mind.DoExplore, Count: 2})
}

// An answer counts only while it waits for that one.
func TestALateAnswerIsNone(t *testing.T) {
	d := newDreamland(t, 5, mind.Character{Curious: 700, Careful: 300, Patient: 300, Playful: 300})
	var open *mind.Question
	d.hold = func(q mind.Question) bool {
		if open == nil && q.About == mind.Strange {
			open = &q
		}
		return open != nil
	}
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
		a := mind.Answer{ID: q.ID, Judged: map[string]mind.Judged{"worth": {Permille: 100}}}
		if q.Layer != mind.Judgement {
			a = mind.Answer{ID: q.ID, Thought: "Those two look as if they belonged together.", Guesses: []mind.Guess{{Says: mind.Together, Items: []string{"material.p6", "material.p3"}}}}
			a.Inwards.Steps = tries(q.Scene, 1)
		}
		return a
	}
	for h := 1; len(d.toys) == 0 && h < 24*12; h++ {
		d.liveUntil(contracts.Tick(h * hour))
	}
	if len(d.toys) == 0 || d.m.Thinking.Right[mind.SmallThought] != 1 {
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
	things := 0
	for seed := uint64(5); seed < 8; seed++ {
		d := newDreamland(t, seed, mind.Character{Curious: 700, Careful: 300, Patient: 300, Playful: 300})
		asked := map[string]int{}
		d.think = func(q mind.Question) mind.Answer { return mind.Answer{ID: q.ID, Thought: "Hm."} }
		d.hold = func(q mind.Question) bool {
			for _, of := range q.Of {
				asked[string(q.About)+" "+of]++
			}
			return q.Layer == mind.Judgement
		}
		d.liveUntil(5 * 12 * hour)
		for what, n := range asked {
			if n > 1 {
				t.Errorf("creature %d asked %d times about %s", seed, n, what)
			}
		}
		things += len(asked)
	}
	if things < 6 {
		t.Errorf("in five days three of them asked about %d things", things)
	}
	// Where no thought ever comes, it looks for one about twice an hour while it
	// is awake, and asks for nothing else.
	d := newDreamland(t, 5, mind.Character{Curious: 700, Careful: 300, Patient: 300, Playful: 300})
	mused, others := 0, 0
	d.hold = func(q mind.Question) bool {
		if q.Layer == mind.SmallThought {
			mused++
		} else {
			others++
		}
		return true
	}
	d.liveUntil(5 * 12 * hour)
	if mused < 5 || mused > 5*14 || others > 12 {
		t.Errorf("in five days without an answer it asked for %d thoughts and %d other things", mused, others)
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
		if q.Layer != mind.Judgement {
			d.strings = true
			a := mind.Answer{ID: q.ID, Thought: "Many of them might hold.", Guesses: []mind.Guess{{Says: mind.Together, Items: []string{"material.p9"}}, {Says: mind.Together, Items: []string{"material.p12"}}}}
			if a.Inwards.KeepOn = len(q.Scene.Next) > 0; !a.Inwards.KeepOn {
				a.Inwards.Steps = tries(q.Scene, 2)
			}
			return a
		}
		return mind.Answer{ID: q.ID, Judged: map[string]mind.Judged{"worth": {Permille: 100}}}
	}
	for h := 1; d.m.Known.Skills["recipe.string"] == nil && h < 20*12; h++ {
		d.liveUntil(contracts.Tick(h * hour))
	}
	d.liveUntil(d.tick + 5*12*hour)
	th := d.m.Thinking
	t.Logf("tried %v right and %v wrong", th.Right, th.Wrong)
	if d.m.Known.Skills["recipe.string"] == nil || th.Right[mind.SmallThought]+th.Right[mind.DeepThought] != 1 {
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
		if q.About != mind.Strange {
			return
		}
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

// Proof 15: its thoughts lead. By day most of what it does comes from them, and
// its rules only pass the time. When no thought comes for a while it lives on by
// its rules, and when they come again it takes up the project it had.
func TestItsThoughtsLead(t *testing.T) {
	t.Parallel()
	for _, seed := range []uint64{2, 4, 9} {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Parallel()
			itsThoughtsLead(t, seed)
		})
	}
}

func itsThoughtsLead(t *testing.T, seed uint64) {
	// Three times an hour and a half, all of it by day. In the second no model
	// answers.
	const part = 54000
	const thought, own, silent = 0, 1, 2
	w := &wise{off: map[mind.Layer]string{}, keeps: true}
	l := newLife(t, mind.Birth{Seed: seed}, false, w.think)
	title, asked, half := "", 0, 0
	calm := map[int]bool{} // what it did in its quiet time, when no thought is to lead it
	l.over = func() bool {
		if s := l.mind.Inner.Steps; len(s) > 0 && (s[0].Do == mind.DoRest && s[0].Count > 1 || s[0].Do == mind.DoNap || s[0].Do == mind.DoFish) {
			calm[len(l.ideas)-1] = true
		}
		switch now := l.mind.Tick; {
		case now >= part && half == 0:
			half = 1
			w.off[mind.Judgement], w.off[mind.SmallThought], w.off[mind.DeepThought] = "error", "error", "error"
			asked = len(w.asked)
			if l.mind.Inner.Project != nil {
				title = l.mind.Inner.Project.Title
			}
		case now >= 2*part && half == 1:
			half = 2
			clear(w.off)
			asked = len(w.asked) - asked
			if p := l.mind.Inner.Project; p == nil || p.Title != title {
				t.Errorf("without thoughts it lost its project %q", title)
			}
		}
		return false
	}
	l.run(t, 3*part)
	var spent [3]map[int]contracts.Tick
	for i := range spent {
		spent[i] = map[int]contracts.Tick{}
	}
	if os.Getenv("MIND_LOG") != "" {
		for i, idea := range l.ideas {
			if l.since[i] > 2*part {
				t.Logf("deed %6.1f min %-10s %-22s %-26s layer %d %s | %s", float64(l.since[i])/600, idea.Verb, idea.Kind, idea.Thing, idea.Layer, l.ended[l.commands[i].CommandID], idea.Why)
			}
		}
		t.Logf("inner %+v", l.mind.Inner)
	}
	deeds, alone, later := 0, map[mind.Verb]contracts.Tick{}, 0
	for i, idea := range l.ideas[:len(l.ideas)-1] {
		if calm[i] {
			continue
		}
		at, whose := l.since[i], own
		if idea.Verb == mind.Think || idea.Layer >= mind.Experience {
			whose = thought
		}
		n := int(at / part)
		spent[n][whose] += l.since[i+1] - at
		if n == 1 {
			deeds++
		} else if whose == own {
			alone[idea.Verb] += l.since[i+1] - at
		}
		if n == 2 && idea.Layer >= mind.Experience {
			later++
		}
	}
	share := func(n int) int64 { return int64(spent[n][thought] * 100 / (spent[n][thought] + spent[n][own])) }
	t.Logf("of its time %d%% went to what it had thought of, then %d%% while no thought came (it asked %d times and did %d things), then %d%%; project %q; by itself, when led: %v", share(0), share(1), asked, deeds, share(2), title, alone)
	if share(0) < 85 {
		t.Errorf("only %d%% of its time went to what it had thought of", share(0))
	}
	if deeds < 150 || asked > 25 {
		t.Errorf("without thoughts it did %d things and asked %d times", deeds, asked)
	}
	if title == "" || later < 50 {
		t.Errorf("project %q, and later it did %d things out of its thoughts", title, later)
	}
}

// What a thought says of its own character is not kept anywhere, and neither is
// a name that is none.
func TestAThoughtKeepsTheSecret(t *testing.T) {
	t.Parallel()
	d := newDreamland(t, 5, mind.Character{Curious: 940, Careful: 110, Patient: 120, Playful: 880})
	secret := []string{"curious", "careful", "patient", "playful", "nature"}
	told := 0
	d.think = func(q mind.Question) mind.Answer {
		a := mind.Answer{ID: q.ID, Judged: map[string]mind.Judged{"worth": {Permille: 100}}}
		if q.Layer != mind.Judgement {
			told += len(q.Scene.Nature)
			a.Thought = "The stone is warm. I am so curious about everything. What I don't know pulls at me, and I can hardly leave it alone. On I go!"
			a.Inwards = mind.Inwards{Said: "I'm a playful one, you know.", Mood: "I am not very patient", Remember: "It is my nature to be careful of nothing.", Name: "Patient Pip", Ponder: "Why am I so playful?",
				Project: &mind.Change{Do: "start", Title: "Curious paws", Why: "I jump in first and think afterwards.", Steps: []mind.Milestone{{Text: "I am too playful for steps"}}}}
		}
		return a
	}
	d.liveUntil(2 * hour)
	if told == 0 || len(d.m.Thinking.Notes) == 0 {
		t.Fatal("it thought nothing")
	}
	if got := d.m.Thinking.Notes[0].Thought; got != "The stone is warm. On I go!" {
		t.Errorf("kept %q", got)
	}
	if d.m.Inner.Name != "" {
		t.Errorf("it took the name %q", d.m.Inner.Name)
	}
	raw, err := contracts.Encode(d.m.Panel())
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range secret {
		if strings.Contains(strings.ToLower(string(raw)), word) {
			t.Errorf("the panel says %q: %s", word, raw)
		}
	}
}

// However a character is told to a model, it is never by its name.
func TestANatureHasNoName(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for n := 100; n <= 1000; n += 50 {
		var told []string
		d := newDreamland(t, 5, mind.Character{Curious: n, Careful: n, Patient: n, Playful: n})
		d.think = func(q mind.Question) mind.Answer {
			if q.Scene != nil {
				told = q.Scene.Nature
			}
			return mind.Answer{ID: q.ID, Failed: "error"}
		}
		d.liveUntil(1000)
		if len(told) != 4 {
			t.Fatalf("it told %v", told)
		}
		for _, line := range told {
			seen[line] = true
			for _, word := range []string{"curious", "careful", "patient", "playful", "character"} {
				if strings.Contains(strings.ToLower(line), word) {
					t.Errorf("%q names %q", line, word)
				}
			}
		}
	}
	if len(seen) != 16 {
		t.Errorf("four leanings of four kinds make 16 sentences, not %d", len(seen))
	}
}
