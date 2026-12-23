package mind_test

import (
	"fmt"
	"math"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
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
				Position: contracts.Vec3{X: float64(x)*8 + 4, Z: float64(z)*8 + 4}, Gatherable: n%3 == 0}
			if s.Gatherable {
				s.Products = []contracts.PlantProduct{{ItemType: contracts.Slug(fmt.Sprintf("material.p%d", n%60))}}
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
		Self:    contracts.SelfState{Transform: contracts.Transform{Position: d.at}},
		Blocks:  contracts.ObservedBlocks{BlockMeters: 0.5},
		Scenery: d.thingsNear(), Environment: contracts.Environment{TimeOfDay: tod, Daylight: light}}
}

func (d *dreamland) take(r contracts.MindReply) mind.Want {
	d.t.Helper()
	w, err := d.m.Take(mind.Input{Reply: &r})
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
		if w.Act == nil {
			w = d.take(contracts.MindReply{MindSeen: &contracts.MindSeen{ID: 1, SavedTick: d.tick, Observation: d.observe()}})
			continue
		}
		idea, a := d.m.Doing.Idea, w.Act.Action
		status, reason := contracts.ActionStatusCompleted, contracts.ActionReasonCode("")
		took := contracts.Tick(20)
		switch {
		case a.MoveToParams != nil:
			to := *a.MoveToParams.Position
			if max(math.Abs(to.X), math.Abs(to.Z)) > 8*(shore+1) {
				status, reason = contracts.ActionStatusRejected, contracts.ActionReasonCodePathNotFound
				break
			}
			took = contracts.Tick(10 + 7*math.Hypot(to.X-d.at.X, to.Z-d.at.Z))
			d.at = contracts.Vec3{X: to.X - 0.5, Z: to.Z}
		case a.EatParams != nil:
			var kind int
			fmt.Sscanf(idea.Kind, "scenery.k%d", &kind)
			if kind%6 != 0 || idea.Kind == d.food && d.soured > 0 && d.tick > d.soured {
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
	d := &dreamland{t: t, m: mind.New(), did: map[string]int{}, well: map[string]int{}, gone: map[string]bool{}}
	birth := mind.Birth{WorldID: "wld_dream", CreatureID: "ent_000001", Seed: 6, Character: &mind.Character{Curious: 900, Careful: 100, Patient: 100, Playful: 500}}
	if _, err := d.m.Take(mind.Input{Birth: &birth}); err != nil {
		t.Fatal(err)
	}
	d.take(contracts.MindReply{MindWelcome: &contracts.MindWelcome{Beginning: "ep_00000000000000000001", Epoch: "ep_00000000000000000001", StepMillis: 100}})
	const day = 12 * hour
	var sizes []int
	lived, faded := 0, 0
	for n := range 40 {
		if n == 3 {
			d.soured = d.tick // what was food for three days is food no more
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
	d := &dreamland{t: t, m: mind.New(), did: map[string]int{}, well: map[string]int{}, gone: map[string]bool{}}
	birth := mind.Birth{WorldID: "wld_dream", CreatureID: "ent_000001", Seed: 2, Character: &mind.Character{Curious: 700, Careful: 200, Patient: 200, Playful: 500}}
	if _, err := d.m.Take(mind.Input{Birth: &birth}); err != nil {
		t.Fatal(err)
	}
	d.take(contracts.MindReply{MindWelcome: &contracts.MindWelcome{Beginning: "ep_00000000000000000001", Epoch: "ep_00000000000000000001", StepMillis: 100}})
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
