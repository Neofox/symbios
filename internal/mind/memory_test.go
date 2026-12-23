package mind_test

import (
	"fmt"
	"math"
	"sync/atomic"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/mind/lab"
)

// dreamland is a made-up island of 60 kinds and 26 squares either way, just
// real enough for a mind to live in for a very long time. Nothing in it changes
// but what the test changes.
type dreamland struct {
	t      *testing.T
	m      *mind.Mind
	tick   contracts.Tick
	at     contracts.Vec3
	seq    contracts.EventSeq
	did    map[string]int // kind and verb: how often it was done
	well   map[string]int
	soured contracts.Tick // from when on the first food is no food any more
	gone   map[string]bool
	food   string // the first thing it found good to eat
	// What it carries, and when each picked thing has its crop again. The one
	// recipe of this world makes a toy of two p3 and one p6.
	pack   map[contracts.Slug]int64
	bare   map[string]contracts.Tick
	barren contracts.Slug // nothing gives this any more
	taken  map[string]int // how often it took from each thing
	toys   []contracts.Tick
	craft  bool // the world has its recipe
	// hidden shows the recipe only to who has had the idea.
	hidden bool
	// strings adds a recipe that takes many of one thing.
	strings bool
	// scarce makes food of one bearing kind in five, and not of every other.
	scarce bool
	// refuse is a reason for which every action comes to nothing.
	refuse contracts.ActionReasonCode

	lab lab.Life
	// What answers its questions, at once. Without either nothing does.
	think func(mind.Question) mind.Answer
	hold  func(mind.Question) bool // hears a question, and says whether to let it wait
}

// answer is what the made-up models of this world say.
func (d *dreamland) answer(q mind.Question) (mind.Answer, contracts.Tick) {
	switch {
	case d.hold != nil && d.hold(q):
		return mind.Answer{}, 1 << 50
	case d.think != nil:
		return d.think(q), 0
	}
	return mind.Answer{Failed: "off"}, 0
}

// edible says what is food here, and always was.
func (d *dreamland) edible(kind string) bool {
	var n int
	_, err := fmt.Sscanf(kind, "scenery.k%d", &n)
	return err == nil && (!d.scarce && n%6 == 0 || n%18 == 0)
}

const crop = 18 * hour // until a picked thing has its crop again

func newDreamland(t *testing.T, seed uint64, c mind.Character) *dreamland {
	t.Helper()
	d := &dreamland{t: t, m: mind.New(), did: map[string]int{}, well: map[string]int{}, gone: map[string]bool{},
		pack: map[contracts.Slug]int64{}, bare: map[string]contracts.Tick{}, taken: map[string]int{}, craft: true}
	d.lab = lab.Life{Mind: d.m, Think: d.answer}
	if _, err := d.m.Take(mind.Input{Birth: &mind.Birth{WorldID: "wld_dream", CreatureID: "ent_000001", Seed: seed, Character: &c}}); err != nil {
		t.Fatal(err)
	}
	d.take(contracts.MindReply{MindWelcome: &contracts.MindWelcome{Beginning: "ep_00000000000000000001", Epoch: "ep_00000000000000000001", StepMillis: 100}})
	return d
}

func (d *dreamland) inventory() *contracts.Inventory {
	inv := &contracts.Inventory{Capacity: 64, Items: []contracts.ItemStack{}}
	for i := range 60 {
		if slug := contracts.Slug(fmt.Sprintf("material.p%d", i)); d.pack[slug] > 0 {
			inv.Items = append(inv.Items, contracts.ItemStack{ItemType: slug, Quantity: d.pack[slug]})
		}
	}
	if d.pack["item.toy"] > 0 {
		inv.Items = append(inv.Items, contracts.ItemStack{ItemType: "item.toy", Quantity: d.pack["item.toy"]})
	}
	return inv
}

func (d *dreamland) workshop() *contracts.WorkshopView {
	w := &contracts.WorkshopView{Recipes: []contracts.RecipeOffer{}}
	if d.hidden && d.m.Known.Hunches["together material.p3+material.p6"] == nil {
		return w
	}
	// Five of one thing make a string. It seldom has that many by chance.
	if d.strings && d.pack["material.p9"] >= 5 {
		w.Recipes = append(w.Recipes, contracts.RecipeOffer{RecipeID: "recipe.string", Inputs: []contracts.ItemStack{{ItemType: "material.p9", Quantity: 5}}, Outputs: []contracts.ItemStack{{ItemType: "item.string", Quantity: 1}}})
	}
	if d.craft && d.pack["material.p3"] >= 2 && d.pack["material.p6"] >= 1 {
		w.Recipes = append(w.Recipes, contracts.RecipeOffer{RecipeID: "recipe.toy", Inputs: []contracts.ItemStack{{ItemType: "material.p3", Quantity: 2}, {ItemType: "material.p6", Quantity: 1}}, Outputs: []contracts.ItemStack{{ItemType: "item.toy", Quantity: 1}}})
	}
	return w
}

const (
	hour  = 36000
	shore = 26
)

// thingsNear are the things of the squares round a point. Each square has one,
// always the same.
func (d *dreamland) thingsNear() []contracts.ObservedScenery {
	var out []contracts.ObservedScenery
	cx, cz := int(math.Floor(d.at.X/8)), int(math.Floor(d.at.Z/8))
	for x := cx - 1; x <= cx+1; x++ {
		for z := cz - 1; z <= cz+1; z++ {
			n := uint32(x*73856093) ^ uint32(z*19349663)
			id := fmt.Sprintf("scn_%d_%d", x, z)
			if d.gone[id] || max(x, -x, z, -z) > shore {
				continue
			}
			s := contracts.ObservedScenery{ID: contracts.SceneryID(id), Kind: contracts.Slug(fmt.Sprintf("scenery.k%d", n%60)),
				Position: contracts.Vec3{X: float64(x)*8 + 4, Z: float64(z)*8 + 4}}
			if item := contracts.Slug(fmt.Sprintf("material.p%d", n%60)); n%3 == 0 && d.tick >= d.bare[id] && item != d.barren {
				s.Gatherable = true
				s.Products = []contracts.PlantProduct{{ItemType: item}}
			}
			out = append(out, s)
		}
	}
	return out
}

func (d *dreamland) observe() contracts.Observation {
	const day = 432000
	tod := math.Mod(0.25+float64(d.tick)/day, 1)
	light := max(0, math.Sin((tod-0.25)*2*math.Pi))
	return contracts.Observation{WorldID: "wld_dream", CreatureID: "ent_000001", Tick: d.tick, SimMillis: contracts.SimMillis(d.tick * 100),
		Self: contracts.SelfState{Transform: contracts.Transform{Position: d.at}, Inventory: d.inventory()}, Workshop: d.workshop(),
		Blocks:  contracts.ObservedBlocks{BlockMeters: 0.5},
		Scenery: d.thingsNear(), Environment: contracts.Environment{TimeOfDay: tod, Daylight: light}}
}

// change is a change of its pack, and the mind hears of it.
func (d *dreamland) change(id contracts.CommandID, item contracts.Slug, n int64) {
	d.t.Helper()
	d.pack[item] += n
	d.seq++
	d.take(contracts.MindReply{MindHeard: &contracts.MindHeard{Cursor: contracts.EventCursor(d.seq), Tick: d.tick, SavedTick: d.tick,
		Events: []contracts.WorldEvent{{Seq: d.seq, Tick: d.tick, CorrelationID: new(contracts.CorrelationID(id)),
			Payload: contracts.WorldEventPayload{InventoryChangedEvent: &contracts.InventoryChangedEvent{EntityID: "ent_000001", ItemType: item, Delta: n, QuantityAfter: d.pack[item]}}}}}})
}

func (d *dreamland) take(r contracts.MindReply) mind.Want {
	d.t.Helper()
	w, err := d.lab.Take(r)
	if err != nil {
		d.t.Fatal(err)
	}
	return w
}

// liveUntil lets it live, one action after the other.
func (d *dreamland) liveUntil(end contracts.Tick) {
	d.t.Helper()
	w := d.take(contracts.MindReply{MindHeard: &contracts.MindHeard{Tick: d.tick, SavedTick: d.tick}})
	for d.tick < end {
		if w.Act == nil && !w.Look && !d.m.Looking {
			d.tick += 10 // it waits, and hears the time
			w = d.take(contracts.MindReply{MindHeard: &contracts.MindHeard{Events: []contracts.WorldEvent{}, Cursor: contracts.EventCursor(d.seq), Tick: d.tick, SavedTick: d.tick}})
			continue
		}
		if w.Act == nil {
			w = d.take(contracts.MindReply{MindSeen: &contracts.MindSeen{ID: 1, SavedTick: d.tick, Observation: d.observe()}})
			continue
		}
		idea, a := d.m.Doing.Idea, w.Act.Action
		status, reason := contracts.ActionStatusCompleted, contracts.ActionReasonCode("")
		took := contracts.Tick(20)
		switch {
		case d.refuse != "":
			status, reason, took = contracts.ActionStatusRejected, d.refuse, 1
		case a.MoveToParams != nil:
			to := *a.MoveToParams.Position
			if max(math.Abs(to.X), math.Abs(to.Z)) > 8*(shore+1) {
				status, reason = contracts.ActionStatusRejected, contracts.ActionReasonCodePathNotFound
				break
			}
			took = contracts.Tick(10 + 7*math.Hypot(to.X-d.at.X, to.Z-d.at.Z))
			d.at = contracts.Vec3{X: to.X - 0.5, Z: to.Z}
		case a.GatherParams != nil:
			got := *a.GatherParams.ItemType
			d.change(w.Act.CommandID, got, 2)
			d.bare[idea.Thing] = d.tick + crop
			d.taken[idea.Thing]++
		case a.CraftParams != nil && a.CraftParams.RecipeID == "recipe.string":
			d.change(w.Act.CommandID, "material.p9", -5)
			d.change(w.Act.CommandID, "item.string", 1)
		case a.CraftParams != nil:
			if len(d.workshop().Recipes) == 0 {
				status, reason = contracts.ActionStatusRejected, contracts.ActionReasonCodeInsufficientResources
				break
			}
			d.change(w.Act.CommandID, "material.p3", -2)
			d.change(w.Act.CommandID, "material.p6", -1)
			d.change(w.Act.CommandID, "item.toy", 1)
			d.toys = append(d.toys, d.tick)
		case a.DrinkParams != nil:
			status, reason = contracts.ActionStatusFailed, contracts.ActionReasonCodeNotDrink
		case a.EatParams != nil && a.EatParams.ItemType != nil:
			status, reason = contracts.ActionStatusFailed, contracts.ActionReasonCodeNotFood
		case a.EatParams != nil:
			if !d.edible(idea.Kind) || idea.Kind == d.food && d.soured > 0 && d.tick > d.soured {
				status, reason = contracts.ActionStatusFailed, contracts.ActionReasonCodeNotFood
			} else if d.food == "" {
				d.food = idea.Kind
			}
		case a.RestParams != nil:
			took = contracts.Tick(a.RestParams.DurationMillis / 100)
		case a.SleepParams != nil:
			took = contracts.Tick(*a.SleepParams.MaxDurationMillis / 100)
		case a.WaitParams != nil:
			took = contracts.Tick(a.WaitParams.DurationMillis / 100)
		}
		d.tick += took
		d.seq++
		name := idea.Kind + " " + string(idea.Verb)
		d.did[name]++
		change := &contracts.ActionStatusChangedEvent{CommandID: w.Act.CommandID, Kind: contracts.ActionKind(a.Kind()), Status: status}
		if reason != "" {
			change.ReasonCode = &reason
		} else {
			d.well[name]++
		}
		w = d.take(contracts.MindReply{MindHeard: &contracts.MindHeard{Cursor: contracts.EventCursor(d.seq), Tick: d.tick, SavedTick: d.tick,
			Events: []contracts.WorldEvent{{Seq: d.seq, Tick: d.tick, Payload: contracts.WorldEventPayload{ActionStatusChangedEvent: change}}}}})
	}
}

// Proof 7: it forgets in bounds. Its memory stops growing, the moments chosen
// beforehand as mattering most are still there at the end, and what faded left
// what it taught.
func TestItForgetsInBounds(t *testing.T) {
	t.Parallel()
	d := newDreamland(t, 6, mind.Character{Curious: 900, Careful: 100, Patient: 100, Playful: 500})
	const day = 12 * hour
	var sizes []int
	lived, faded := 0, 0
	for n := range 40 {
		if d.soured == 0 && n >= 3 && d.well[d.food+" eat"] >= 3 {
			d.soured = d.tick // what was food for days is food no more
		}
		before := d.seq
		d.liveUntil(contracts.Tick(n+1) * day)
		lived += int(d.seq - before)
		k := d.m.Known
		if len(k.Moments) > 400 || len(k.Places) > 700 || len(k.Kinds) > 460 {
			t.Fatalf("day %d: %d moments, %d places, %d kinds", n+1, len(k.Moments), len(k.Places), len(k.Kinds))
		}
		sizes = append(sizes, len(save(t, d.m)))
	}
	faded = lived - len(d.m.Known.Moments)
	t.Logf("%d actions, %d moments left; saves of %d B after 5 days, %d after 20, %d after 40", lived, len(d.m.Known.Moments), sizes[4], sizes[19], sizes[39])
	// A day more or less full moves it by some percent, so ten days are held
	// against ten.
	mean := func(days []int) (sum int) {
		for _, n := range days {
			sum += n
		}
		return sum / len(days)
	}
	if early, late := mean(sizes[10:20]), mean(sizes[30:40]); late > early*11/10 {
		t.Errorf("it still grows, from %d B to %d: %v", early, late, sizes)
	}
	if faded < lived*9/10 {
		t.Errorf("of %d moments only %d faded", lived, faded)
	}

	// Chosen beforehand: its first meal, and the day that food turned.
	first, turned := false, false
	for _, m := range d.m.Known.Moments {
		if m.Verb == mind.Eat && m.Kind == d.food {
			first = first || m.Came == mind.Good && m.Weight == 900
			turned = turned || m.Came != mind.Good && m.Weight == 700
		}
	}
	if !first {
		t.Errorf("after 40 days it no longer knows its first meal, a %s", d.food)
	}
	if d.did[d.food+" eat"] < 3 || !turned {
		t.Errorf("it ate %s %d times, %d well, and knows the day that it turned: %v", d.food, d.did[d.food+" eat"], d.well[d.food+" eat"], turned)
	}
	// What faded left what it taught: how often, and how often well.
	for name, kind := range d.m.Known.Kinds {
		for verb, times := range kind.Times {
			if key := name + " " + string(verb); times != d.did[key] || kind.Well[verb] != d.well[key] {
				t.Errorf("%s: it did it %d times, %d well, and thinks %d and %d", key, d.did[key], d.well[key], times, kind.Well[verb])
			}
		}
	}
}

// What it does not see grows uncertain, each thing at its own pace, and is let
// go in its sleep. What it comes back for and does not find, it notes.
func TestItGrowsUncertainAndIsPutRight(t *testing.T) {
	t.Parallel()
	d := newDreamland(t, 2, mind.Character{Curious: 700, Careful: 200, Patient: 200, Playful: 500})
	d.liveUntil(8 * hour)
	// Overnight, everything it counts on disappears.
	liked := 0
	for id, p := range d.m.Known.Places {
		if p.Good > 0 {
			d.gone[id] = true
			liked++
		}
	}
	if liked < 5 {
		t.Fatalf("it came to like only %d places", liked)
	}
	d.liveUntil(3 * 12 * hour)
	missed := 0
	for _, m := range d.m.Known.Moments {
		if m.Verb == mind.Return && m.Came == mind.Gone && d.gone[m.Thing] {
			missed++
			if d.m.Known.Places[m.Thing] != nil {
				t.Errorf("it found %s gone and still remembers it there", m.Thing)
			}
		}
	}
	if missed == 0 {
		t.Errorf("it never came back for any of the %d things it liked", liked)
	}
}

// Proof 12: a skill is really learned. It finds out how to make a toy, does it
// again from another place and with other pieces, copes or gives up when what
// it needs is gone, and takes it up again when it is back.
func TestASkillIsReallyLearned(t *testing.T) {
	t.Parallel()
	const day = 12 * hour
	d := newDreamland(t, 3, mind.Character{Curious: 800, Careful: 200, Patient: 300, Playful: 700})
	if k := d.m.Known; len(k.Skills) != 0 || len(k.Rules) != 0 {
		t.Fatal("a newborn knows how to do something")
	}
	toy := func() *mind.Skill { return d.m.Known.Skills["recipe.toy"] }
	for toy() == nil || !toy().Known() {
		if d.tick > 10*day {
			t.Fatalf("in ten days it did not learn to make a toy: %+v", toy())
		}
		if s := toy(); s != nil && s.Worked == 1 && s.Known() {
			t.Fatal("what worked once is an idea, no skill")
		}
		d.liveUntil(d.tick + hour)
	}
	learned := d.tick
	if n := toy().Needs; len(n) != 2 || n[0].Item == n[1].Item || n[0].Count+n[1].Count != 3 {
		t.Fatalf("it thinks a toy needs %+v", n)
	}

	// Another place, an empty pack, and none of the things it has ever used.
	for id := range d.taken {
		d.gone[id] = true
	}
	used := len(d.taken)
	d.at, d.pack = contracts.Vec3{X: -150, Z: -150}, map[contracts.Slug]int64{}
	before, where := len(d.toys), len(toy().Where)
	d.liveUntil(d.tick + 5*day)
	if len(d.toys) < before+3 {
		t.Fatalf("elsewhere it made %d toys in five days: %+v, %+v", len(d.toys)-before, toy(), d.did[" practise"])
	}
	if len(d.taken) <= used || where == 0 {
		t.Fatal("it used the same pieces")
	}

	// Nothing gives p6 any more. It tries, and does not try for ever.
	d.barren = "material.p6"
	d.pack = map[contracts.Slug]int64{}
	d.liveUntil(d.tick + day) // what it set out for before may still end
	failed, made := toy().Failed, len(d.toys)
	d.liveUntil(d.tick + 6*day)
	if len(d.toys) > made || toy().Known() {
		t.Fatalf("it still thinks that it can: %+v", toy())
	}
	if tries := toy().Failed - failed; tries < 1 || tries > 8 {
		t.Fatalf("in six days without p6 it tried %d times", tries)
	}

	// It is back, and one success is enough to know that it still can.
	d.barren = ""
	d.liveUntil(d.tick + 6*day)
	if !toy().Known() || len(d.toys) == made {
		t.Fatalf("p6 is back and it does not take it up again: %+v", toy())
	}
	t.Logf("learned after %.1f days, %d toys in all, %d failures", float64(learned)/day, len(d.toys), toy().Failed)

	never := newDreamland(t, 3, mind.Character{Curious: 800, Careful: 200, Patient: 300, Playful: 700})
	never.craft = false
	never.liveUntil(5 * day)
	if len(never.m.Known.Skills) != 0 {
		t.Fatal("it never made anything and thinks that it can")
	}
}

// A rule of thumb starts as a guess, is trusted once it held up, holds for
// others of its kind, and goes when it stops being right.
func TestARuleOfThumb(t *testing.T) {
	t.Parallel()
	var trusted, doubted atomic.Int32
	t.Run("each", func(t *testing.T) {
		for _, seed := range []uint64{9, 10, 11} {
			t.Run(fmt.Sprint(seed), func(t *testing.T) {
				t.Parallel()
				held, dropped := rulesOfThumb(t, seed)
				trusted.Add(int32(held))
				doubted.Add(int32(dropped))
			})
		}
	})
	// Creatures differ: of sixteen, the one that learned least trusted two of
	// these rules after twelve days, and the one that learned most eleven.
	if held, dropped := trusted.Load(), doubted.Load(); held < 3*5 || dropped < 3 {
		t.Errorf("three creatures trusted %d rules, and %d were put to the test", held, dropped)
	}
}

// rulesOfThumb checks one creature, and returns how many rules about crops it
// came to trust, and how many of them had to go.
func rulesOfThumb(t *testing.T, seed uint64) (trusted, doubted int) {
	const day = 12 * hour
	d := newDreamland(t, seed, mind.Character{Curious: 800, Careful: 100, Patient: 200, Playful: 400})
	d.liveUntil(12 * day)
	near := 0
	for name, r := range d.m.Known.Rules {
		var kind, item int
		fmt.Sscanf(r.Kind, "scenery.k%d", &kind)
		fmt.Sscanf(r.Item, "material.p%d", &item)
		if kind != item {
			t.Errorf("it believes that %s", name)
		}
		if r.Says != mind.Returns || !r.Trusted() {
			continue
		}
		trusted++
		// It can only tell by coming by, so it may think that it takes longer.
		if r.After() >= crop*9/10 && r.After() < 3*crop {
			near++
		} else {
			t.Logf("%s after %.0f h, and it is %d", name, float64(r.After())/hour, crop/hour)
		}
	}
	if near < trusted*8/10 {
		t.Errorf("of %d rules about crops it trusts, %d are about right", trusted, near)
	}
	// The crops stop coming back. Where it waits for four or more of a kind, it
	// has reason to doubt its rule, and must let it go. Of the others it cannot
	// know.
	waits := map[string]int{}
	for _, p := range d.m.Known.Places {
		if p.Picked > 0 {
			waits[p.Kind]++
		}
	}
	for x := -shore; x <= shore; x++ {
		for z := -shore; z <= shore; z++ {
			d.bare[fmt.Sprintf("scn_%d_%d", x, z)] = 1 << 40
		}
	}
	d.liveUntil(d.tick + 40*day)
	for kind, n := range waits {
		if n < 4 {
			continue
		}
		doubted++
		for name, r := range d.m.Known.Rules {
			if r.Kind == kind && r.Says == mind.Returns && r.Trusted() {
				t.Errorf("%d of them stayed bare for 40 days, and it still trusts that %s", n, name)
			}
		}
	}
	t.Logf("%d rules trusted, %d about right, %d put to the test and dropped", trusted, near, doubted)
	return trusted, doubted
}
