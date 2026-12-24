package mind_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/mind/lab"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// The tests of a mind let it live on the real island, in the lab. Only they
// may know both sides of the door.

var installed = sync.OnceValues(func() (runtime.WorldData, error) {
	return runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
})

// life is a mind in the lab, with all it took and did.
type life struct {
	lab.Life
	mind   *mind.Mind
	inputs []mind.Input
	keep   bool // keep the inputs
	ideas  []mind.Idea
	since  []contracts.Tick // when it had each
	came   map[string]int   // how its actions ended
	// commands are all it asked of the world, and ended how each of them did.
	commands []contracts.ActionCommand
	ended    map[contracts.CommandID]string
	digest   string // of every event of its world
	path     float64
	been     map[[2]int]bool
	over     func() bool // ends the life early
	// alters changes what it sees, before it sees it.
	alters func(*contracts.Observation)
	// carries is what it wakes with, instead of three berries and two seeds.
	carries []contracts.ItemStack
	// where is another world than the installed one.
	where func() (runtime.WorldData, error)
	// blocks are the cells that were built or dug, as the world has them now.
	blocks map[contracts.BlockPos]string
	// created are the things that came to stand in the world, and events what
	// else happened that a test asks for.
	created []contracts.EntityCreatedEvent
	events  []contracts.WorldEvent
	// visits are the letters that a visitor writes, by when they arrive.
	visits map[contracts.Tick][]contracts.NewLetter
	// needs are what its body missed, once a minute.
	needs []contracts.Needs
}

var errOver = errors.New("over")

func (l *life) Take(r contracts.MindReply) (runtime.LabWant, error) {
	if r.MindSeen != nil && l.alters != nil {
		l.alters(&r.MindSeen.Observation)
	}
	want, err := l.Life.Take(r)
	if want.Act != nil {
		l.ideas, l.since = append(l.ideas, l.mind.Doing.Idea), append(l.since, l.mind.Tick)
		l.commands = append(l.commands, *want.Act)
	}
	return runtime.LabWant{Look: want.Look, Act: want.Act}, err
}

func live(t testing.TB, birth mind.Birth, ticks contracts.Tick, keep bool) *life {
	t.Helper()
	return liveWith(t, birth, ticks, keep, nil)
}

// liveWith lives with made-up models.
func liveWith(t testing.TB, birth mind.Birth, ticks contracts.Tick, keep bool, think func(mind.Question) (mind.Answer, contracts.Tick)) *life {
	t.Helper()
	l := newLife(t, birth, keep, think)
	l.run(t, ticks)
	return l
}

func newLife(t testing.TB, birth mind.Birth, keep bool, think func(mind.Question) (mind.Answer, contracts.Tick)) *life {
	t.Helper()
	birth.WorldID, birth.CreatureID = "wld_island", "ent_000001"
	l := &life{mind: mind.New(), keep: keep, came: map[string]int{}, ended: map[contracts.CommandID]string{}, blocks: map[contracts.BlockPos]string{}, been: map[[2]int]bool{}}
	l.Mind, l.Think = l.mind, think
	l.Write = func(in mind.Input) error {
		if l.keep || in.Birth != nil {
			l.inputs = append(l.inputs, in)
		}
		return nil
	}
	if _, err := l.Input(mind.Input{Birth: &birth}); err != nil {
		t.Fatal(err)
	}
	return l
}

func (l *life) run(t testing.TB, ticks contracts.Tick) {
	t.Helper()
	from := installed
	if l.where != nil {
		from = l.where
	}
	data, err := from()
	if err != nil {
		t.Fatal(err)
	}
	if l.carries != nil {
		data.Entities = slices.Clone(data.Entities)
		for i, e := range data.Entities {
			if e.ID == "ent_000001" {
				e.Inventory = &contracts.Inventory{Capacity: e.Inventory.Capacity, Items: l.carries}
				data.Entities[i] = e
			}
		}
	}
	sum := sha256.New()
	var last contracts.Vec3
	err = runtime.RunLabLife(data, ticks, func() time.Time { return time.Unix(0, 0) }, "ent_000001", l, func(s *world.State, events []contracts.WorldEvent) error {
		for _, e := range events {
			raw, err := contracts.Marshal(e)
			if err != nil {
				return err
			}
			sum.Write(raw)
			if c := e.Payload.EntityCreatedEvent; c != nil {
				l.created = append(l.created, *c)
			}
			if p := e.Payload; p.WorkChangedEvent != nil || p.LetterPostedEvent != nil || p.LettersReadEvent != nil || p.FishedEvent != nil || p.StationJobChangedEvent != nil {
				l.events = append(l.events, e)
			}
			if b := e.Payload.BlocksChangedEvent; b != nil {
				for _, c := range b.Changes {
					l.blocks[c.B] = "block." + string(c.To)
				}
			}
			if a := e.Payload.ActionStatusChangedEvent; a != nil {
				switch a.Status {
				case "completed", "failed", "cancelled", "rejected":
					name := string(a.Kind) + " " + string(a.Status)
					if a.ReasonCode != nil {
						name += " " + string(*a.ReasonCode)
					}
					l.came[name]++
					l.ended[a.CommandID] = name
				}
			}
		}
		if s.Tick%600 == 0 {
			l.needs = append(l.needs, s.Entity("ent_000001").Creature.Needs)
		}
		at := s.Entity("ent_000001").Transform.Position
		if s.Tick > 0 {
			l.path += abs(at.X-last.X) + abs(at.Z-last.Z)
		}
		last = at
		l.been[[2]int{int(at.X+500) / 4, int(at.Z+500) / 4}] = true
		if l.over != nil && l.over() {
			return errOver
		}
		return nil
	})
	if err != nil && !errors.Is(err, errOver) {
		t.Fatal(err)
	}
	l.digest = hex.EncodeToString(sum.Sum(nil))
}

func abs(x float64) float64 { return max(x, -x) }

// TestWatchALife prints one, for a person to read: MIND_HOURS=1 go test -run WatchALife -v.
func TestWatchALife(t *testing.T) {
	hours, _ := strconv.ParseFloat(os.Getenv("MIND_HOURS"), 64)
	if hours == 0 {
		t.Skip("set MIND_HOURS")
	}
	seed, _ := strconv.ParseUint(os.Getenv("MIND_SEED"), 10, 64)
	began := time.Now()
	l := live(t, mind.Birth{Seed: seed}, contracts.Tick(hours*36000), false)
	t.Logf("%+v in %v: %.0f m, %d squares, %d kinds, %d inputs", l.mind.Character, time.Since(began).Round(time.Millisecond), l.path, len(l.been), len(l.mind.Known.Kinds), l.mind.Inputs)
	verbs := map[mind.Verb]int{}
	for i, idea := range l.ideas {
		verbs[idea.Verb]++
		if from := len(l.ideas) - 40; i < 60 || i >= from {
			t.Logf("%3d %-8s %-22s %s", i, idea.Verb, idea.Kind+" "+idea.Thing, idea.Why)
		}
	}
	t.Log(verbs)
	for _, s := range l.mind.Known.Skills {
		t.Logf("  can make %-24s needs %v station %q worked %d failed %d known %v", s.Makes, s.Needs, s.Station, s.Worked, s.Failed, s.Known())
	}
	for _, r := range l.mind.Known.Rules {
		if r.Trusted() {
			t.Logf("  thinks %s %s %s after %.2f h (%d right, %d wrong)", r.Kind, r.Says, r.Item, float64(r.After())/36000, r.Right, r.Wrong)
		}
	}
	k := l.mind.Known
	t.Logf("remembers %d places, %d moments, %d squares", len(k.Places), len(k.Moments), len(k.Been))
	for _, m := range k.Moments {
		if m.Weight >= 500 || m.Verb == mind.Practise {
			t.Logf("  %6.1f h %-7s %-24s %-10s %d", float64(m.Tick)/36000, m.Verb, m.Kind+" "+m.Thing, m.Came, m.Weight)
		}
	}
	var ends []string
	for k, n := range l.came {
		ends = append(ends, fmt.Sprintf("%s ×%d", k, n))
	}
	sort.Strings(ends)
	t.Log(strings.Join(ends, "\n"))
}

func save(t testing.TB, m *mind.Mind) string {
	t.Helper()
	raw, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Proof 5, the lab's half: the same start gives the same life, and another
// seed another one.
func TestTheSameStartGivesTheSameLife(t *testing.T) {
	t.Parallel()
	const hour = 36000
	var lives [3]*life
	var all sync.WaitGroup
	for i, seed := range []uint64{7, 7, 8} {
		all.Go(func() { lives[i] = live(t, mind.Birth{Seed: seed}, hour, false) })
	}
	all.Wait()
	a, b, other := lives[0], lives[1], lives[2]
	if a.digest != b.digest || save(t, a.mind) != save(t, b.mind) {
		t.Fatal("the same start gave two lives")
	}
	if a.digest == other.digest || a.mind.Character == other.mind.Character {
		t.Fatal("another seed gave the same life")
	}
}

// A mind saved and loaded at any moment goes on as if nothing happened.
func TestASavedMindGoesOn(t *testing.T) {
	t.Parallel()
	l := live(t, mind.Birth{Seed: 11}, 6000, true)
	want := save(t, l.mind)
	for cut := 1; cut < len(l.inputs); cut += 37 {
		m := mind.New()
		for i, in := range l.inputs {
			if i == cut {
				again, err := mind.Load([]byte(save(t, m)))
				if err != nil {
					t.Fatal(err)
				}
				m = again
			}
			if _, err := m.Take(in); err != nil {
				t.Fatal(err)
			}
		}
		if save(t, m) != want {
			t.Fatalf("saved after %d inputs, it lived another life", cut)
		}
	}
}

// Its commands are within the door's rules, whatever it thinks of: none is
// ever malformed, and the world refuses few.
func TestItAsksForWhatCanBe(t *testing.T) {
	t.Parallel()
	l := live(t, mind.Birth{Seed: 5}, 72000, false)
	asked, refused := 0, 0
	for how, n := range l.came {
		asked += n
		if strings.Contains(how, "rejected") {
			refused += n
			if strings.Contains(how, "would_unsupport") && n <= 2 {
				continue // it cannot see how far a rock reaches over the ground
			}
			if !strings.Contains(how, "path_not_found") && !strings.Contains(how, "unknown_target") && !strings.Contains(how, "out_of_bounds") {
				t.Errorf("%s ×%d", how, n)
			}
		}
	}
	if asked < 200 || refused*4 > asked {
		t.Errorf("%d of %d refused: %v", refused, asked, l.came)
	}
	if len(l.mind.Known.Kinds) < 25 {
		t.Errorf("in two hours it met only %d kinds", len(l.mind.Known.Kinds))
	}
}

// Proof 6, the mind's half so far: it holds no opinion on a thing it never
// tried, and what it holds is what the world answered.
func TestItKnowsOnlyWhatItTried(t *testing.T) {
	t.Parallel()
	l := live(t, mind.Birth{Seed: 9}, 36000, false)
	tried := map[string]bool{}
	for _, i := range l.ideas {
		tried[i.Kind+" "+string(i.Verb)] = true
	}
	eaten := 0
	for name, kind := range l.mind.Known.Kinds {
		for verb, came := range kind.Tried {
			if !tried[name+" "+string(verb)] {
				t.Errorf("it thinks it knows about %s %s", verb, name)
			}
			if verb == mind.Eat && came == mind.Good {
				eaten++
				if strings.HasPrefix(name, "seed.") || strings.HasPrefix(name, "scenery.boulder") {
					t.Errorf("it thinks %s is food", name)
				}
			}
		}
	}
	if eaten == 0 {
		t.Error("it found nothing to eat")
	}
}

// Proof 8: with the same start and the same luck, changing one leaning alone
// changes what it does, in the direction the leaning says.
func TestCharacterShows(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("lives 48 hours")
	}
	count := func(verbs ...mind.Verb) func(*life) float64 {
		return func(l *life) (n float64) {
			for _, i := range l.ideas {
				for _, v := range verbs {
					if i.Verb == v {
						n++
					}
				}
			}
			return n
		}
	}
	middle := mind.Character{Curious: 675, Careful: 500, Patient: 500, Playful: 500}
	with := func(edit func(*mind.Character)) *mind.Character {
		c := middle
		edit(&c)
		return &c
	}
	const starts = 6
	for _, tc := range []struct {
		name      string
		low, high *mind.Character
		measure   func(*life) float64
		what      string
	}{
		{"curious", with(func(c *mind.Character) { c.Curious = 400 }), with(func(c *mind.Character) { c.Curious = 950 }), func(l *life) float64 { return float64(len(l.been)) }, "ground seen"},
		{"careful", with(func(c *mind.Character) { c.Careful = 100 }), with(func(c *mind.Character) { c.Careful = 900 }), count(mind.Watch), "times it watched first"},
		{"patient", with(func(c *mind.Character) { c.Patient = 100 }), with(func(c *mind.Character) { c.Patient = 900 }), count(mind.Stay), "moments it stayed"},
		{"playful", with(func(c *mind.Character) { c.Playful = 100 }), with(func(c *mind.Character) { c.Playful = 900 }), count(mind.Follow), "animals followed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			right, lives, low, high := 0, 0, 0.0, 0.0
			for seed := uint64(0); lives < starts && seed < 2*starts; seed++ {
				a := tc.measure(live(t, mind.Birth{Seed: 100 + seed, Character: tc.low}, 36000, false))
				b := tc.measure(live(t, mind.Birth{Seed: 100 + seed, Character: tc.high}, 36000, false))
				t.Logf("start %d: %s %.0f, then %.0f", seed, tc.what, a, b)
				if a == 0 && b == 0 {
					continue // it never had occasion to show it, as where it met no animal
				}
				lives, low, high = lives+1, low+a, high+b
				if b > a {
					right++
				}
			}
			if right < starts-1 {
				t.Errorf("%s showed in %d of %d starts (%s %.0f against %.0f)", tc.name, right, starts, tc.what, low, high)
			}
		})
	}
}

// What it saw in the last moments before the world stopped never was, once the
// world goes on from an earlier tick. The mind comes back when the new run has
// long passed those ticks, so only the world's own word can tell it.
func TestItForgetsWhatNeverWas(t *testing.T) {
	data, err := installed()
	if err != nil {
		t.Fatal(err)
	}
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	o, err := world.Observe(s, "ent_000001")
	if err != nil {
		t.Fatal(err)
	}
	m := mind.New()
	take := func(in mind.Input) {
		t.Helper()
		if _, err := m.Take(in); err != nil {
			t.Fatal(err)
		}
	}
	reply := func(r contracts.MindReply) { t.Helper(); take(mind.Input{Reply: &r}) }
	welcome := func(epoch contracts.Epoch, tick, saved contracts.Tick) {
		t.Helper()
		reply(contracts.MindReply{MindWelcome: &contracts.MindWelcome{Beginning: "ep_00000000000000000001", Epoch: epoch, StepMillis: 100, Tick: tick, SavedTick: saved}})
	}
	look := func(tick, saved contracts.Tick, x float64) {
		t.Helper()
		seen := o
		seen.Tick = tick
		seen.Self.Transform.Position.X = x
		reply(contracts.MindReply{MindSeen: &contracts.MindSeen{ID: 1, SavedTick: saved, Observation: seen}})
	}
	been := func(x float64) bool { _, ok := m.Known.Been[fmt.Sprintf("%d,0", int(x)/4)]; return ok }

	take(mind.Input{Birth: &mind.Birth{WorldID: "wld_island", CreatureID: "ent_000001", Seed: 1}})
	welcome("ep_00000000000000000001", 0, 0)
	look(8, 0, 10)
	look(12, 10, 20) // saved to 10: the look at 8 is for good, this one is not yet
	look(18, 10, 30)
	if !been(10) || been(20) || been(30) {
		t.Fatal("it must keep what is saved, and only that")
	}
	take(mind.Input{Lost: true})
	// The world went on from tick 14, stopped again and went on from 15, and
	// is far beyond by the time the mind is back.
	welcome("ep_00000000000000000003", 900, 900)
	look(905, 900, 40)
	if been(20) || been(30) {
		t.Fatal("it took the new run's saved mark for the old one's")
	}
	for i, from := range []contracts.Tick{14, 15} {
		reply(contracts.MindReply{MindHeard: &contracts.MindHeard{Cursor: contracts.EventCursor(5 + i), Tick: 910, SavedTick: 910, Events: []contracts.WorldEvent{
			{Seq: contracts.EventSeq(5 + i), WorldID: "wld_island", Tick: from, Payload: contracts.WorldEventPayload{WorldStartedEvent: &contracts.WorldStartedEvent{
				Mode: contracts.WorldStartModeRestored, Epoch: "ep_00000000000000000002", RestoredFromTick: &from}}}}}})
	}
	if !been(20) || been(30) || !been(40) {
		t.Fatalf("it should know the look at 12, not the one at 18, and the new one: %v", m.Known.Been)
	}
}

// Whoever came to know a bed during the day goes back to it by evening, and
// sleeps in it. Who never went into the cottage sleeps where it is.
func TestItFindsItsWayHome(t *testing.T) {
	t.Parallel()
	knew := 0
	var each sync.Mutex
	var all sync.WaitGroup
	for _, seed := range []uint64{1, 3, 4, 6} {
		all.Go(func() {
			l := live(t, mind.Birth{Seed: seed}, 8*36000, false) // into the first night
			bed, ground := 0, 0
			for _, i := range l.ideas {
				if i.Verb == mind.Sleep && i.Thing != "" {
					bed++
				} else if i.Verb == mind.Sleep {
					ground++
				}
			}
			been := false
			for _, p := range l.mind.Known.Places {
				been = been || p.Bed && p.Went > 0
			}
			each.Lock()
			defer each.Unlock()
			if been {
				knew++
			}
			if been && ground > 0 || !been && bed > 0 || bed+ground == 0 {
				t.Errorf("start %d: it had been to a bed: %v, and slept %d times in one and %d on the ground", seed, been, bed, ground)
			}
		})
	}
	all.Wait()
	if knew < 2 {
		t.Errorf("only %d of 4 had been to a bed", knew)
	}
}

// A life should be worth watching. Whatever its character, a creature does not
// run after something for minutes that runs faster, does not sit about because
// no walk seems worth it, and does not stand by one thing for ever.
func TestItsDayIsWorthWatching(t *testing.T) {
	t.Parallel()
	const hours = 3
	births := []mind.Birth{{Seed: 1}, {Seed: 2}, {Seed: 3}, {Seed: 4}, {Seed: 5}, {Seed: 6},
		{Seed: 7, Character: &mind.Character{Curious: 400, Careful: 900, Patient: 900, Playful: 900}},
		{Seed: 8, Character: &mind.Character{Curious: 400, Careful: 900, Patient: 900, Playful: 100}},
		{Seed: 9, Character: &mind.Character{Curious: 950, Careful: 100, Patient: 100, Playful: 900}}}
	var all sync.WaitGroup
	for n, b := range births {
		all.Go(func() {
			l := live(t, b, hours*36000, false)
			spent, longest := map[string]contracts.Tick{}, map[string]contracts.Tick{}
			idle, most, stood, mostStood := 0, 0, contracts.Tick(0), contracts.Tick(0)
			for i, idea := range l.ideas {
				end := contracts.Tick(hours * 36000)
				if i+1 < len(l.since) {
					end = l.since[i+1]
				}
				took := end - l.since[i]
				what := string(idea.Verb)
				if (idea.Verb == mind.GoTo || idea.Verb == mind.Follow) && (idea.Kind == "rabbit" || idea.Kind == "sheep") {
					what = "chase"
				}
				if idea.Verb == mind.Rest && idea.Why == "Nothing comes to mind." {
					what = "idle"
				}
				spent[what] += took
				longest[what] = max(longest[what], took)
				if idle++; what != "idle" {
					idle = 0
				}
				most = max(most, idle)
				if stood += took; idea.Verb != mind.Stay && idea.Verb != mind.Watch {
					stood = 0
				}
				mostStood = max(mostStood, stood)
			}
			share := func(what string) int { return int(spent[what] * 100 / (hours * 36000)) }
			t.Logf("creature %d: %.0f m; chasing %d%%, at most %d s at a time; sitting idle %d%%, at most %d times in a row; standing by things %d%%, at most %d s", n, l.path,
				share("chase"), longest["chase"]/10, share("idle"), most, share("stay")+share("watch"), mostStood/10)
			var day []string
			for what, ticks := range spent {
				if n := int(ticks * 100 / (hours * 36000)); n > 0 {
					day = append(day, fmt.Sprintf("%2d%% %s", n, what))
				}
			}
			sort.Sort(sort.Reverse(sort.StringSlice(day)))
			t.Logf("creature %d, its day: %s; made %d things, met %d kinds, shorn %v", n, strings.Join(day, ", "), len(l.mind.Known.Skills), len(l.mind.Known.Kinds), l.mind.Known.Rules["sheep gives material.wool"] != nil)
			if longest["chase"] > 60*10 || share("chase") > 10 {
				t.Errorf("creature %d: it ran after an animal for %d s, and %d%% of its time", n, longest["chase"]/10, share("chase"))
			}
			if most > 2 || share("idle") > 3 {
				t.Errorf("creature %d: it sat about %d times in a row, and %d%% of its time", n, most, share("idle"))
			}
			if share("rest") > 30 {
				t.Errorf("creature %d: it rested %d%% of a morning", n, share("rest"))
			}
			if mostStood > 90*10 || share("stay")+share("watch") > 25 {
				t.Errorf("creature %d: it stood by things for %d s, and %d%% of its time", n, mostStood/10, share("stay")+share("watch"))
			}
		})
	}
	all.Wait()
}
