package mind

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// The hands (C16): they carry out what the creature wants, one step after the
// other. A step says what, never how. The hands find the way, fetch what is
// missing, and say plainly when something cannot be done. They hold no wish of
// their own.

// Deed is one thing the hands can be asked to do.
type Deed string

const (
	DoGo      Deed = "go_to"
	DoExplore Deed = "explore"
	DoLook    Deed = "look_at"
	DoWatch   Deed = "watch"
	DoFollow  Deed = "follow"
	DoEat     Deed = "eat"
	DoDrink   Deed = "drink"
	DoGet     Deed = "get"
	DoDig     Deed = "dig"
	DoFell    Deed = "fell"
	DoBuild   Deed = "build"
	DoSetDown Deed = "set_down"
	DoPickUp  Deed = "pick_up"
	DoPlant   Deed = "plant"
	DoWater   Deed = "water"
	DoMake    Deed = "make"
	DoTry     Deed = "try_together"
	DoRest    Deed = "rest"
)

// Step is one thing it means to do, and how far it is with it.
type Step struct {
	Do    Deed     `json:"do"`
	Kind  string   `json:"kind,omitzero"`  // the kind of thing or the item
	Thing string   `json:"thing,omitzero"` // the one thing, where it named one
	Items []string `json:"items,omitzero"` // what it tries together
	Way   string   `json:"way,omitzero"`   // a direction
	Count int64    `json:"count"`
	By    Layer    `json:"by"`

	Began contracts.Tick `json:"began,omitzero"`
	Care  bool           `json:"care,omitzero"` // its hands see to its body in passing
	Had   int64          `json:"had,omitzero"`  // how many of the item it had at the start
	Got   int64          `json:"got,omitzero"`  // how often it did what the step is for
	Acts  int            `json:"acts,omitzero"`
	Tries int            `json:"tries,omitzero"` // actions that failed
	Walks int            `json:"walks,omitzero"` // places it went back to in vain
	Last  Verb           `json:"last,omitzero"`  // its last action, what came of it, and what it was about
	Came  Result         `json:"came,omitzero"`
	Spot  string         `json:"spot,omitzero"`
	Again int            `json:"again,omitzero"` // how often in a row it set out for the same place
	Since contracts.Tick `json:"since,omitzero"` // when it settled down, for a time of rest (leisure.go)

	// What it has to say with it.
	Work  *contracts.Work `json:"work,omitzero"`
	Tune  *contracts.Tune `json:"tune,omitzero"`
	Words string          `json:"words,omitzero"`
	// Sketch is what it wants to paint or carve, as long as it has not worked out
	// what that looks like, and Drawn when it asked for that.
	Sketch *Piece         `json:"sketch,omitzero"`
	Drawn  contracts.Tick `json:"drawn,omitzero"`
	Ready  bool           `json:"ready,omitzero"` // it stands before what it is going to paint or carve
	// Of the first of its items how many it has moved in or out of a chest, and
	// how many it is moving (keep.go).
	Moved int64 `json:"moved,omitzero"`
	Lot   int64 `json:"lot,omitzero"`
	// Aside is how many things it laid aside to make room in its pack.
	Aside int `json:"aside,omitzero"`
}

// outcome is how a step stands.
type outcome int

const (
	acting outcome = iota // the body is at it
	done
	stuck
)

// The limits of one step. The hands cope for a while and then say so.
const (
	stepActs   = 60
	stepTries  = 6
	stepMillis = 40 * 60_000
	// stepWalks is how many places in a row it goes back to for an item without
	// finding any.
	stepWalks = 6
	// roundMillis is how long it takes to go round something that hides a station.
	roundMillis = 60_000
)

const (
	water       = "material.water"
	groundGroup = "ground."
)

// natural are the grounds that nobody made. What people build with is not
// among them: it takes nothing apart that it did not build (D13).
var natural = map[string]bool{"grass": true, "meadow_grass": true, "forest_floor": true, "autumn_floor": true, "glade_moss": true, "marsh": true, "dirt": true, "sand": true,
	"dune_sand": true, "clay": true, "stone": true, "rock": true, "ore": true, "path": true, "tilled_soil": true, "pond_bed": true, "loam": true, "gravel": true, "peat": true,
	"grey_clay": true, "red_clay": true, "limestone": true, "granite": true, "sandstone": true, "salt": true, "sulfur": true, "coal": true, "iron_ore": true, "gemstone": true}

// hard grounds take a pick, and the others a spade.
var hard = map[string]bool{"stone": true, "rock": true, "ore": true, "limestone": true, "granite": true, "sandstone": true, "salt": true, "sulfur": true, "coal": true, "iron_ore": true, "gemstone": true}

// carry goes on with the first of its steps. It reports false when there is
// none left to do.
func (m *Mind) carry(o contracts.Observation, seen []thing) bool {
	in := &m.Inner
	for len(in.Steps) > 0 {
		s := &in.Steps[0]
		if s.Began == 0 && m.restless(o, *s) {
			m.heard("You meant to %s again, and you had hardly got up. Your legs want to do something first.", s.words())
			in.Steps, in.Free = in.Steps[1:], m.Tick
			continue
		}
		if s.Began == 0 {
			s.Began, s.Had = max(1, m.Tick), held(o, s.Kind)
		}
		how, why := stuck, Result("took_too_long")
		most := stepActs + 4*int(s.Count)
		if s.Do == DoBuild {
			most = 60 * stepActs
		} else if s.Do == DoRestore || s.Do == DoTrade {
			most = restoreActs
		}
		if s.Acts < most && s.Tries < stepTries && (s.Do == DoBuild || m.Tick-s.Began < m.ticks(stepMillis)) {
			how, why = m.perform(o, seen, s)
		} else if s.Tries >= stepTries {
			why = s.Came
		}
		if how == acting && s.Again >= 3 {
			// It gets there each time and is no further. It leaves that place alone.
			m.Known.Avoid[s.Spot] = m.Tick + m.ticks(20*60_000)
			m.Doing, how, why = nil, stuck, "getting_nowhere"
		}
		if how == acting {
			s.Acts++
			in.Acted, in.Vain = true, 0
			return true
		}
		if in.Project != nil {
			in.Project.Touched = m.Tick
		}
		if s.leisure() {
			m.rested(*s)
		}
		if how == done {
			came := "done"
			if why != "" {
				came = why.words()
			}
			m.heard("You did what you wanted: %s: %s.", s.words(), came)
			in.Steps, in.Free = in.Steps[1:], m.Tick
			continue
		}
		if s.Care {
			m.tendedInVain(s.Thing)
		}
		// It thinks again soon. Until then it goes on with what is left.
		m.heard("You wanted to %s, and it did not work: %s.", s.words(), why.words())
		in.Steps, in.Stuck, in.Free = in.Steps[1:], true, m.Tick
		if len(in.Steps) == 0 && !in.Acted {
			in.Vain++
		}
	}
	return false
}

// act sets the body to the next action of a step.
func (m *Mind) act(s *Step, idea Idea, action contracts.ActionParams, o contracts.Observation) outcome {
	if idea.Layer == BuiltIn {
		idea.Layer = s.By
	}
	if idea.Why == "" {
		idea.Why = "It wants to " + s.words() + "."
	}
	if (idea.Verb == GoTo || idea.Verb == Return) && idea.Thing == s.Spot && !strings.HasPrefix(idea.Thing, besideCell) {
		s.Again++
	} else {
		s.Again = 0
	}
	m.do(idea, action, o)
	m.Doing.Step = len(m.Inner.Steps) > 0 && s == &m.Inner.Steps[0]
	return acting
}

// words says a step as it would.
func (s Step) words() string {
	what := the(s.Kind)
	if s.Way != "" {
		what = s.Way
	}
	some := func() string {
		if s.Count > 1 {
			return fmt.Sprintf("%d %s", s.Count, plain(s.Kind))
		}
		return plain(s.Kind)
	}
	switch s.Do {
	case DoGo:
		return "go to " + what
	case DoExplore:
		if s.Way == "" {
			return "have a look round"
		}
		return "explore to the " + s.Way
	case DoLook:
		return "look at " + what
	case DoWatch:
		return "watch " + what
	case DoFollow:
		return "follow " + what
	case DoEat, DoDrink:
		if s.Thing == "" {
			return string(s.Do) + " " + plain(s.Kind)
		}
		return string(s.Do) + " from " + what
	case DoGet:
		if s.Thing != "" {
			return "take something from " + what
		}
		return "get " + some()
	case DoDig:
		return fmt.Sprintf("dig %d %s", s.Count, plain(s.Kind))
	case DoFell:
		return "take down " + what
	case DoBuild:
		return "build"
	case DoSetDown:
		return "set down " + the(s.Kind)
	case DoPickUp:
		return "pick up " + what
	case DoPlant:
		return "plant " + some()
	case DoWater:
		return "water " + what
	case DoMake:
		return "make " + some()
	case DoTry:
		return "try " + and(s.Items) + " together"
	case DoRest:
		return "rest"
	case DoNap:
		return "take a nap"
	case DoFish:
		return "go fishing"
	case DoIce:
		return "break the ice"
	case DoFire:
		if s.Kind == stove {
			return "light a fire in the stove"
		}
		return "light a fire"
	case DoDesk:
		return "use the machine"
	case DoCall:
		return "call " + what
	case DoFeed:
		if len(s.Items) == 0 {
			return "feed " + what
		}
		return "feed " + what + " with " + plain(s.Items[0])
	case DoStroke:
		return "stroke " + what
	case DoThrow:
		return "throw " + and(s.Items) + " for " + what
	case DoNameThing:
		return "call " + what + " " + s.Words + " from now on"
	case DoTrade:
		return "bring the boat what it wants"
	case DoRestore:
		if s.Kind == boat {
			return "bring the boat what it wants"
		}
		if s.Kind == "" {
			return "build up something old again"
		}
		return "build up " + the(s.Kind)
	case DoPutIn, DoTakeOut:
		n := ""
		if s.Count > 0 {
			n = fmt.Sprintf("%d ", s.Count)
		}
		things := and(s.Items)
		if things == "" {
			things = "it all" // each went off its list when it was done
		}
		if s.Do == DoPutIn {
			return "put " + n + things + " into " + what
		}
		return "take " + n + things + " out of " + what
	case DoWrite:
		if s.Work != nil && s.Work.Pages != nil {
			return "write a page" + s.subject() + " in a book"
		}
		return "write" + s.subject() + " on a sign"
	case DoPaint:
		return "paint" + s.subject()
	case DoCarve:
		return "carve" + s.subject()
	case DoPlay:
		return "play" + s.subject() + " on " + the(cmp.Or(s.Kind, flute))
	case DoSend:
		return "send a letter to the visitors"
	case DoRead:
		return "read the letters"
	}
	return string(s.Do)
}

// perform takes the next action of a step, or says that it is over.
func (m *Mind) perform(o contracts.Observation, seen []thing, s *Step) (outcome, Result) {
	last, came := s.Last, s.Came
	s.Last = ""
	if (last == Gather || last == Dig || last.clears() || last == Make) && came == Good {
		s.Walks = 0
	}
	did := func(v Verb) bool { return last == v && came == Good }
	if last != "" && came != Good {
		s.Tries++
	}
	if came == Result(contracts.ActionReasonCodeInventoryFull) {
		if m.makesRoom(o, s) {
			return acting, ""
		} else if last == Make {
			return stuck, came
		}
	}
	switch s.Do {
	case DoGo:
		if did(GoTo) || did(Return) || did(Wander) {
			return done, ""
		}
		if s.Thing == "" && s.Way != "" {
			return m.head(o, s)
		}
		if ground, ok := strings.CutPrefix(s.Kind, groundGroup); ok {
			if standsBy(o, ground) {
				return done, ""
			} else if !m.toGround(o, s, ground) {
				return stuck, "nowhere_to_find"
			}
			return acting, ""
		}
		if t, how, why := m.reach(o, seen, s, last, came); t == nil {
			return how, why
		}
		return done, ""
	case DoExplore:
		if did(Wander) {
			if s.Got++; s.Got >= s.Count {
				return done, ""
			}
		}
		return m.head(o, s)
	case DoLook, DoWatch:
		if s.Thing == "" && held(o, s.Kind) > 0 {
			if n := len(m.Known.Charts); s.Kind == chart && n > 0 {
				m.heard("You read the map again. On it stands: %q", m.Known.Charts[n-1])
				return done, ""
			}
			return done, "in_its_paws"
		}
		if s.Kind == sky {
			if s.Got++; s.Got > s.Count {
				return done, ""
			}
			return m.act(s, Idea{Verb: Gaze, Why: "It looks up at the sky."}, contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 8000}}, o), ""
		}
		if ground, ok := strings.CutPrefix(s.Kind, groundGroup); ok && s.Thing == "" {
			switch {
			case did(Stay):
				return done, ""
			case did(GoTo) || standsBy(o, ground):
				return m.act(s, Idea{Verb: Stay, Kind: s.Kind, Why: "It has a look at the " + plain(ground) + "."}, contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 4000}}, o), ""
			case last != "" || !m.toGround(o, s, ground):
				return stuck, "nowhere_to_find"
			}
			return acting, ""
		}
		if did(Inspect) || did(Stay) || did(Watch) {
			if s.Got++; s.Got >= s.Count {
				return done, ""
			}
		}
		// One looks at a shy animal from where one is. It would run from a closer look.
		t, how, why := find(seen, s), acting, Result("")
		if t == nil || t.trust() != contracts.AnimalTrustStrange {
			t, how, why = m.reach(o, seen, s, last, came)
		}
		if t == nil {
			return how, why
		}
		idea := Idea{Thing: t.id, Kind: t.kind}
		if s.Do == DoLook && t.trust() != contracts.AnimalTrustStrange && t.entity != nil && slices.Contains(t.entity.Affordances, contracts.ActionKindInspect) && last != Inspect {
			idea.Verb = Inspect
			return m.act(s, idea, contracts.ActionParams{InspectParams: &contracts.InspectParams{TargetEntityID: t.entity.EntityID}}, o), ""
		}
		idea.Verb = Stay
		return m.act(s, idea, contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 6000}}, o), ""
	case DoFollow:
		if last == Follow {
			if s.Got++; came != Good || s.Got >= s.Count {
				if came == Good {
					return done, ""
				}
				return done, came
			}
		}
		t := find(seen, s)
		if t == nil {
			return stuck, Gone
		}
		return m.act(s, Idea{Verb: Follow, Thing: t.id, Kind: t.kind}, t.approach(2), o), ""
	case DoEat, DoDrink:
		return m.taking(o, seen, s, last, came)
	case DoGet:
		if s.Thing == "" {
			return m.obtain(o, seen, s, s.Kind, s.Had+s.Count, 0)
		}
		return m.pick(o, seen, s, last, came)
	case DoDig:
		if did(Dig) {
			if s.Got++; s.Got >= s.Count {
				return done, ""
			}
		}
		if s.Tries > 0 && last == Dig && came == Result(contracts.ActionReasonCodeInventoryFull) {
			return stuck, came
		}
		return m.dig(o, s, s.Kind)
	case DoFell:
		if last.clears() && came == Good {
			if s.Got++; s.Got >= s.Count {
				return done, ""
			}
			s.Thing = "" // that one lies there, on to the next
		}
		return m.fell(o, seen, s, last, came)
	case DoBuild:
		return m.build(o, seen, s, last, came)
	case DoSetDown:
		if did(SetDown) {
			return done, ""
		}
		return m.setDown(o, seen, s, s.Kind)
	case DoPickUp:
		if did(PickUp) {
			return done, ""
		}
		t, how, why := m.reach(o, seen, s, last, came)
		if t == nil {
			return how, why
		}
		if t.entity == nil || came == Result(contracts.ActionReasonCodeNotPickable) {
			return stuck, Result(contracts.ActionReasonCodeNotPickable)
		}
		if idea, p, ok := m.opens(t); ok {
			return m.act(s, idea, p, o), ""
		}
		return m.act(s, Idea{Verb: PickUp, Thing: t.id, Kind: t.kind}, contracts.ActionParams{PickUpParams: &contracts.PickUpParams{TargetEntityID: t.entity.EntityID}}, o), ""
	case DoPlant:
		if did(Plant) {
			if s.Got++; s.Got >= s.Count {
				return done, ""
			}
		}
		return m.plant(o, seen, s)
	case DoWater:
		if did(Water) {
			return done, ""
		}
		return m.irrigate(o, seen, s, last, came)
	case DoMake:
		if held(o, s.Kind) >= s.Had+s.Count {
			return done, ""
		}
		return m.make(o, seen, s, s.Kind, s.Had+s.Count, 0)
	case DoTry:
		return m.tryOut(o, seen, s)
	case DoWrite, DoPaint, DoCarve:
		return m.express(o, seen, s, last, came)
	case DoPlay:
		return m.plays(o, seen, s, last, came)
	case DoSend, DoRead:
		return m.mail(o, seen, s, last, came)
	case DoRest:
		return m.rests(o, seen, s, last, came)
	case DoNap:
		return m.naps(o, seen, s, last, came)
	case DoFish:
		return m.fishes(o, seen, s, last, came)
	case DoIce:
		return m.breaks(o, seen, s, last, came)
	case DoFire:
		return m.lights(o, seen, s, last, came)
	case DoDesk:
		return m.sits(o, seen, s, last, came)
	case DoRestore, DoTrade:
		return m.restores(o, seen, s, last, came)
	case DoPutIn, DoTakeOut:
		return m.stows(o, seen, s, last, came)
	case DoCall, DoFeed, DoStroke, DoThrow, DoNameThing:
		return m.deals(o, seen, s, last, came)
	}
	return stuck, "cannot"
}

// find is the thing in sight that a step is about: the one it named, or the
// nearest of that kind.
func find(seen []thing, s *Step) *thing {
	var best *thing
	for i := range seen {
		t := &seen[i]
		if t.id == s.Thing && s.Thing != "" {
			return t
		}
		if s.Thing == "" && t.kind == s.Kind && (best == nil || t.cm < best.cm) {
			best = t
		}
	}
	return best
}

// reach goes to what a step is about. It returns the thing once it stands
// beside it, and otherwise how the step stands.
func (m *Mind) reach(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (*thing, outcome, Result) {
	walked := last == GoTo || last == Return
	t := find(seen, s)
	switch {
	case t != nil && !walked && came == Result(contracts.ActionReasonCodeTargetOutOfRange):
		// It stands beside it, and still a little too far off.
		return nil, m.act(s, Idea{Verb: GoTo, Thing: t.id, Kind: t.kind}, t.approach(0.8), o), ""
	case t != nil && !walked && (s.Do == DoEat || s.Do == DoDrink) && !t.canTaste(o) && !t.iced():
		return nil, m.act(s, Idea{Verb: GoTo, Thing: t.id, Kind: t.kind}, t.approach(1.2), o), ""
	case t != nil && t.water != nil && walked && came == Good && (t.cm > 2*near || s.Do == DoDrink && !t.canTaste(o) && !t.iced()) && s.Tries < 3:
		// Where it once stood there is no water now. It goes to what it sees.
		if p := m.Known.Places[t.id]; p != nil {
			p.Stood = nil
		}
		s.Tries++
		return nil, m.act(s, Idea{Verb: GoTo, Thing: t.id, Kind: t.kind}, t.approach(0.8), o), ""
	case t != nil && (m.atHand(*t) && (t.water == nil || t.cm <= 2*near) || walked && came == Good):
		s.Thing = t.id
		return t, done, ""
	case t != nil && walked && s.Tries >= 2:
		return nil, stuck, came
	case t != nil:
		// The second time from a little farther off: a big thing is in its own way.
		return nil, m.act(s, Idea{Verb: GoTo, Thing: t.id, Kind: t.kind}, t.approach(t.standOff()+0.8*float64(s.Tries)), o), ""
	case walked && came == Good:
		if p := m.Known.Places[s.Thing]; p != nil && p.Own {
			// What it made there itself is no thing in sight, but it is there.
			return &thing{id: s.Thing, kind: p.Kind, at: p.At}, done, ""
		} else if p != nil && s.Tries < stepTries/2 {
			// A ledge or a bush can hide it from where it stands. It goes closer once.
			s.Tries += stepTries / 2
			within := 0.6
			return nil, m.act(s, Idea{Verb: Return, Thing: s.Thing, Kind: p.Kind}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &p.At, ArriveWithinMeters: &within}}, o), ""
		}
		return nil, stuck, Gone
	case walked && s.Tries > stepTries/2:
		return nil, stuck, Gone
	case walked && s.Tries >= 2:
		return nil, stuck, came
	}
	id := s.Thing
	if m.Known.Places[id] == nil {
		id, _ = m.nearest(o, func(_ string, p *Place) bool { return p.Kind == s.Kind })
	}
	p := m.Known.Places[id]
	if p == nil {
		return nil, stuck, "nowhere_to_find"
	}
	s.Thing = id
	at, within := p.At, 1.5
	if p.Stood != nil && s.Tries == 0 {
		at, within = *p.Stood, 0.3
	}
	return nil, m.act(s, Idea{Verb: Return, Thing: id, Kind: p.Kind}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o), ""
}

// ways are the eight directions, and where they point. North is where z falls.
var ways = map[string][2]float64{"north": {0, -1}, "northeast": {0.7, -0.7}, "east": {1, 0}, "southeast": {0.7, 0.7}, "south": {0, 1}, "southwest": {-0.7, 0.7}, "west": {-1, 0}, "northwest": {-0.7, -0.7}}

// way names the direction from one place to another.
func way(from, to contracts.Vec3) string {
	names := [8]string{"east", "southeast", "south", "southwest", "west", "northwest", "north", "northeast"}
	i := int(math.Round(math.Atan2(to.Z-from.Z, to.X-from.X)/(math.Pi/4))+8) % 8
	return names[i]
}

// head walks on in a direction, or to where it has not been.
func (m *Mind) head(o contracts.Observation, s *Step) (outcome, Result) {
	from := o.Self.Transform.Position
	if to, ok := ways[s.Way]; ok {
		// Straight on first, and if there is no way, a little to either side.
		turn := [6]float64{0, 0.5, -0.5, 1, -1, 0}[s.Tries%6]
		far := max(8, 14-2*float64(s.Tries)) // always farther than how near will do
		sin, cos := math.Sincos(turn)
		at := contracts.Vec3{X: from.X + far*(to[0]*cos-to[1]*sin), Y: from.Y, Z: from.Z + far*(to[0]*sin+to[1]*cos)}
		within := 4.0
		return m.act(s, Idea{Verb: Wander, Thing: square(at)}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o), ""
	}
	best := option{score: math.MinInt}
	m.elsewhere(o, things(o), func(score int, idea Idea, action contracts.ActionParams) {
		if score > best.score {
			best = option{idea, action, score}
		}
	})
	if best.score == math.MinInt {
		return stuck, Result(contracts.ActionReasonCodePathNotFound)
	}
	best.idea.Why = ""
	return m.act(s, best.idea, best.action, o), ""
}

// taking eats or drinks, from its pack or from a thing.
func (m *Mind) taking(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	verb := map[Deed]Verb{DoEat: Eat, DoDrink: Drink}[s.Do]
	if last == verb && (came != Result(contracts.ActionReasonCodeTargetOutOfRange) || s.Tries >= 3) { // else it steps closer
		if s.Got++; came != Good {
			return stuck, came
		} else if s.Got >= s.Count && !(verb == Drink && s.Got < 4 && !enough(o, s.Do)) || s.Care && enough(o, s.Do) {
			// At the water it drinks its fill, however often it meant to.
			return done, "it_was_good"
		}
	}
	slug := contracts.Slug(s.Kind)
	if s.Thing == "" && held(o, s.Kind) > 0 {
		p := contracts.ActionParams{EatParams: &contracts.EatParams{ItemType: &slug}}
		if verb == Drink {
			p = contracts.ActionParams{DrinkParams: &contracts.DrinkParams{ItemType: &slug}}
		}
		return m.act(s, Idea{Verb: verb, Kind: s.Kind}, p, o), ""
	}
	t, how, why := m.reach(o, seen, s, last, came)
	if t == nil {
		return how, why
	}
	idea := Idea{Verb: verb, Thing: t.id, Kind: t.kind}
	if _, by := m.Known.supposes(t.kind); verb == Eat {
		idea.Layer = by // whoever had the idea that it may be food
	}
	switch {
	case t.iced() && verb == Drink:
		if last == BreakIce && came != Good && s.Tries > 4 {
			return stuck, came
		}
		return m.breaksOpen(o, seen, s, t)
	case t.water != nil && verb == Drink:
		return m.act(s, idea, contracts.ActionParams{DrinkParams: &contracts.DrinkParams{Source: &contracts.WaterSource{BodyID: t.water.BodyID, Cell: t.open()}}}, o), ""
	case t.entity != nil && verb == Drink:
		return m.act(s, idea, contracts.ActionParams{DrinkParams: &contracts.DrinkParams{TargetEntityID: &t.entity.EntityID}}, o), ""
	case t.alive() || t.water != nil || verb == Drink || t.entity == nil && t.scenery == nil:
		return stuck, "cannot" // the last is a bed it has sown, or a building
	}
	p := &contracts.EatParams{}
	if t.entity != nil {
		p.TargetEntityID = &t.entity.EntityID
	} else {
		p.SceneryID = &t.scenery.ID
	}
	return m.act(s, idea, contracts.ActionParams{EatParams: p}, o), ""
}

// pick takes from one thing until it has enough or nothing is left.
func (m *Mind) pick(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if last == Gather {
		if came == Good {
			s.Got++
		}
		if s.Got >= s.Count || came != Good && s.Got > 0 {
			return done, ""
		}
	}
	t, how, why := m.reach(o, seen, s, last, came)
	if t == nil {
		return how, why
	}
	if t.water != nil {
		return m.draw(o, seen, s)
	}
	p := t.harvest(o, s.Items)
	switch {
	case p != nil:
		return m.act(s, Idea{Verb: Gather, Thing: t.id, Kind: t.kind}, contracts.ActionParams{GatherParams: p}, o), ""
	case s.Got > 0:
		return done, ""
	case len(t.products()) > 0:
		if spare(o) > 0 || len(s.Items) > 0 && !slices.ContainsFunc(s.Items, t.shows) {
			return stuck, Bare
		}
		if m.makesRoom(o, s) {
			return acting, ""
		}
		return stuck, Result(contracts.ActionReasonCodeInventoryFull)
	case t.scenery != nil && t.scenery.Clearable:
		if t.scenery.Stage == nil {
			return stuck, "only_by_dismantling"
		}
		return stuck, "only_by_felling"
	}
	return stuck, Bare
}

// harvest chooses a product the world showed. It tries something absent
// from its pack first, unless it asked for a particular one.
func (t thing) harvest(o contracts.Observation, wanted []string) *contracts.GatherParams {
	if !t.offersGather() {
		return nil
	}
	g := &contracts.GatherParams{ToolItemType: t.tool(o)}
	if t.entity != nil {
		g.TargetEntityID = &t.entity.EntityID
	} else {
		g.SceneryID = &t.scenery.ID
	}
	for _, p := range t.products() {
		item := string(p.ItemType)
		if len(wanted) > 0 && !slices.Contains(wanted, item) {
			continue
		}
		if held(o, item) > 0 {
			g.ItemType = &p.ItemType
		} else if spare(o) > 0 {
			g.ItemType = &p.ItemType
			break
		}
	}
	if len(t.products()) > 0 && g.ItemType == nil {
		return nil
	}
	if g.ItemType != nil && *g.ItemType == "material.sap" && held(o, "tool.knife") > 0 {
		g.ToolItemType = new(contracts.Slug("tool.knife"))
	}
	return g
}

// obtain gets an item until it holds want of it: from something in sight, out
// of the ground, from a place it remembers, or by making it, which can mean to
// obtain other things first.
func (m *Mind) obtain(o contracts.Observation, seen []thing, s *Step, item string, want int64, depth int) (outcome, Result) {
	if held(o, item) >= want {
		return done, ""
	}
	if item == water {
		return m.draw(o, seen, s)
	}
	if m.collect(o, s, item) {
		return acting, ""
	}
	if m.fetch(o, seen, s, item, want, chestNear) || m.lift(o, seen, s, item) || m.pluck(o, seen, s, item) || m.quarry(o, seen, s, item) {
		return acting, ""
	}
	for _, r := range offers(o) {
		// It holds all that it takes, and sees what would come of it. What it found
		// and liked it does not break up for that. Boxes are there to be opened.
		if string(r.Outputs[0].ItemType) == item && !slices.ContainsFunc(r.Inputs, func(i contracts.ItemStack) bool {
			return strings.HasPrefix(string(i.ItemType), curio) && !slices.Contains(boxes, string(i.ItemType))
		}) {
			m.craft(o, s, r, m.wants(item, s))
			return acting, ""
		}
	}
	skill := m.Known.maker(item)
	if skill != nil && depth < 4 {
		if how, why := m.produce(o, seen, s, skill, depth); how == acting {
			return how, why
		}
	}
	if m.Known.mostly(item) && held(o, rod) > 0 {
		if how, why := m.cast(o, seen, s); how == acting {
			return how, why
		}
	}
	if s.Walks < stepWalks && m.revisit(o, seen, s, item) {
		s.Walks++
		return acting, ""
	}
	if m.fetch(o, seen, s, item, want, chestFar) {
		return acting, ""
	}
	return stuck, Result("lacks:" + item)
}

// maker is the skill that makes an item: the one that failed least of late.
func (k *Known) maker(item string) *Skill {
	var best *Skill
	for _, name := range slices.Sorted(maps.Keys(k.Skills)) {
		if s := k.Skills[name]; s.Makes == item && (best == nil || s.Row < best.Row || s.Row == best.Row && s.Worked > best.Worked) {
			best = s
		}
	}
	return best
}

// wants is what it says it wants an item for.
func (m *Mind) wants(item string, s *Step) string {
	if s.Do == DoGet && s.Kind == item {
		return "It wants " + plain(item) + "."
	}
	return "It wants " + plain(item) + ", to " + s.words() + "."
}

// pluck takes the item from something in sight that shows it, or that is of a
// kind that gives it.
func (m *Mind) pluck(o contracts.Observation, seen []thing, s *Step, item string) bool {
	best := m.offering(seen, item)
	if best == nil {
		return false
	}
	idea := Idea{Thing: best.id, Kind: best.kind, Layer: Experience, Why: m.wants(item, s)}
	if h := m.Known.givesMaybe(best.kind, item); h != nil {
		idea.Layer = h.Layer
	}
	if !m.atHand(*best) {
		idea.Verb = GoTo
		m.act(s, idea, best.approach(best.standOff()), o)
		return true
	}
	g := best.harvest(o, []string{item})
	if g == nil {
		return m.makesRoom(o, s)
	}
	idea.Verb = Gather
	m.act(s, idea, contracts.ActionParams{GatherParams: g}, o)
	return true
}

// offering is the nearest thing in sight that has the item to take. Even a
// guess is worth a walk, when it knows of nothing better.
func (m *Mind) offering(seen []thing, item string) *thing {
	var best *thing
	for i := range seen {
		t := &seen[i]
		if m.Known.Avoid[t.id] > m.Tick {
			continue
		}
		// First try what is in reach. From farther off, the absence of
		// products says nothing about whether there is any left.
		if !t.shows(item) {
			if len(t.products()) > 0 || !t.offersGather() && m.atHand(*t) || !m.expects(t.id, t.kind, item) {
				continue
			}
		}
		if best == nil || t.offersGather() && !best.offersGather() || t.offersGather() == best.offersGather() && t.cm < best.cm {
			best = t
		}
	}
	return best
}

func (t thing) shows(item string) bool {
	return slices.ContainsFunc(t.products(), func(p contracts.PlantProduct) bool { return string(p.ItemType) == item })
}

// Where it saw a crop it trusts the last sighting, even when other
// plants of the same kind usually have something to take.
func (m *Mind) expects(id, kind, item string) bool {
	if p := m.Known.Places[id]; p != nil && p.Shows {
		return m.Known.ripe(p, item, m.Tick, m.StepMS)
	}
	seen := m.Known.Kinds[kind]
	return seen != nil && slices.Contains(seen.Has, item) || m.Known.Rules[ruleName(kind, Gives, item)] != nil || m.Known.givesMaybe(kind, item) != nil
}

// revisit goes back to a place where it expects to find the item.
func (m *Mind) revisit(o contracts.Observation, seen []thing, s *Step, item string) bool {
	id, place := m.nearest(o, func(id string, p *Place) bool {
		if p.Own || slices.ContainsFunc(seen, func(t thing) bool { return t.id == id }) {
			return false // in sight, and not there to take
		}
		return m.expects(id, p.Kind, item) || m.Known.canQuarry(id, p.Kind, p.Is, item)
	})
	if place != nil {
		at, within := place.At, 1.5
		if place.Stood != nil {
			at, within = *place.Stood, 0.3
		}
		m.act(s, Idea{Verb: Return, Thing: id, Kind: place.Kind, Layer: Experience, Why: m.wants(item, s) + " It remembers where there was some."},
			contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o)
		return true
	}
	for _, ground := range slices.Sorted(maps.Keys(m.Known.Ground)) {
		if kind := groundGroup + ground; m.yields(ground, item) && m.Known.Avoid[kind] <= m.Tick && m.toGround(o, s, ground) {
			return true
		}
	}
	return false
}

// yields says whether digging a ground gives the item, by what it has dug or,
// before that, by its name.
func (m *Mind) yields(ground, item string) bool {
	return natural[ground] && (m.Known.Rules[ruleName(groundGroup+ground, Gives, item)] != nil || item == "block."+ground)
}

// A recipe calling for planks is no reason to dismantle a lamp or a
// wreck. Even after learning their yield, that takes a choice of its own.
func (k *Known) canQuarry(id, kind, what, item string) bool {
	if k.Rules[ruleName(kind, Fells, item)] == nil {
		return false
	}
	if what == "plant" {
		return !k.Places[id].preserve()
	}
	return kind == "scenery.boulder_small" || kind == "scenery.driftwood"
}

// quarry gets the item by digging or felling something in sight.
func (m *Mind) quarry(o contracts.Observation, seen []thing, s *Step, item string) bool {
	for i := range seen {
		t := &seen[i]
		if t.scenery == nil || m.Known.Avoid[t.id] > m.Tick || !m.Known.canQuarry(t.id, t.kind, t.is(), item) {
			continue
		}
		if m.atHand(*t) {
			if !t.scenery.Clearable || t.offersGather() || len(t.products()) > 0 {
				continue
			}
			m.act(s, Idea{Verb: t.clearing(), Thing: t.id, Kind: t.kind, Layer: Experience, Why: m.wants(item, s)}, t.felling(o), o)
			return true
		}
		m.act(s, Idea{Verb: GoTo, Thing: t.id, Kind: t.kind, Why: m.wants(item, s)}, t.approach(t.standOff()), o)
		return true
	}
	for _, near := range o.Blocks.Nearest {
		if ground := string(near.Material); m.yields(ground, item) && m.Known.Avoid[groundGroup+ground] <= m.Tick {
			if how, _ := m.dig(o, s, groundGroup+ground); how == acting {
				return true
			}
		}
	}
	return false
}

func (t thing) clearing() Verb {
	if t.scenery.Stage == nil {
		return Dismantle
	}
	return Fell
}

func (v Verb) clears() bool { return v == Fell || v == Dismantle }

func (t thing) felling(o contracts.Observation) contracts.ActionParams {
	p := &contracts.ClearParams{SceneryID: t.scenery.ID}
	_, tree, _ := strings.Cut(t.kind, ".")
	if t.scenery.Stage != nil && held(o, "tool.axe") > 0 && slices.Contains([]string{"oak", "pine", "birch", "round", "maple", "apple", "beehive_tree"}, strings.TrimSuffix(tree, "_small")) {
		axe := contracts.Slug("tool.axe")
		p.ToolItemType = &axe
	}
	return contracts.ActionParams{ClearParams: p}
}

func (m *Mind) fell(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if last.clears() && came != Good {
		return stuck, came
	}
	t, how, why := m.reach(o, seen, s, last, came)
	switch {
	case t == nil && s.Got > 0 && how == stuck:
		return done, ""
	case t == nil:
		return how, why
	case t.scenery == nil:
		return stuck, Result(contracts.ActionReasonCodeNotClearable)
	case !t.scenery.Clearable && (last == Build || last == SetDown):
		// It was told the yields would not fit. Keep setting things
		// aside until the offer appears, without another failed try.
		if came != Good && s.Aside > 0 {
			s.Aside--
		}
		if m.makesRoom(o, s) {
			return acting, ""
		}
		return stuck, Result(contracts.ActionReasonCodeInventoryFull)
	}
	// Even when the offer is missing, try a deliberate request. Only the
	// world can distinguish a full pack from a thing that must stay put.
	return m.act(s, Idea{Verb: t.clearing(), Thing: t.id, Kind: t.kind}, t.felling(o), o), ""
}

// digReach is how far a block's middle may be from its feet, in centimetres.
const digReach = 249

func middle(o contracts.Observation, b contracts.BlockPos) contracts.Vec3 {
	at, size := o.Blocks.Origin, o.Blocks.BlockMeters
	return contracts.Vec3{X: at.X + (float64(b.X)+0.5)*size, Y: at.Y + (float64(b.Y)+0.5)*size, Z: at.Z + (float64(b.Z)+0.5)*size}
}

func cellName(b contracts.BlockPos) string { return fmt.Sprintf("cell %d,%d,%d", b.X, b.Y, b.Z) }

// dig takes out one block of a ground, of those round it if it can. It leaves
// the block it stands on, digs no deep holes, and spares what it built.
func (m *Mind) dig(o contracts.Observation, s *Step, kind string) (outcome, Result) {
	ground := strings.TrimPrefix(kind, groundGroup)
	if o.Self.Inventory != nil && spare(o) <= 0 && held(o, "block."+ground) == 0 {
		if m.makesRoom(o, s) {
			return acting, ""
		}
		return stuck, Result(contracts.ActionReasonCodeInventoryFull)
	}
	from, here := o.Self.Transform.Position, o.Blocks.Cell
	var best *contracts.ObservedBlock
	// What something stands on it leaves alone.
	seen := things(o)
	under := func(at contracts.Vec3) bool {
		return slices.ContainsFunc(seen, func(t thing) bool {
			return t.water == nil && !t.alive() && t.at.Y >= at.Y && t.at.Y < at.Y+1 && math.Hypot(t.at.X-at.X, t.at.Z-at.Z) < 1
		})
	}
	rank := func(b *contracts.ObservedBlock) int { return distance(from, middle(o, b.B)) - 100*int(b.B.Y-here.Y) }
	for i := range o.Blocks.Nearby {
		b := &o.Blocks.Nearby[i]
		if string(b.Material) != ground || b.B.X == here.X && b.B.Z == here.Z || b.B.Y < here.Y-2 || distance(from, middle(o, b.B)) > digReach || m.Known.Avoid[cellName(b.B)] > m.Tick || under(middle(o, b.B)) {
			continue
		}
		// Its own walls are no quarry, even if they are of sand. What it built of
		// other things it may take down, and what others built it leaves alone.
		if own := m.Known.Built[cellName(b.B)]; natural[ground] == own || natural[ground] && m.Inner.Project.holds(b.B) {
			continue
		}
		if best == nil || rank(b) < rank(best) {
			best = b
		}
	}
	if best != nil {
		p := &contracts.DigParams{Cell: best.B}
		for _, tool := range []contracts.Slug{"tool.pick", "tool.spade"} {
			if held(o, string(tool)) > 0 && natural[ground] && hard[ground] == (tool == "tool.pick") {
				p.ToolItemType = &tool
			}
		}
		return m.act(s, Idea{Verb: Dig, Thing: cellName(best.B), Kind: groundGroup + ground, Why: "It digs for " + plain(ground) + "."}, contracts.ActionParams{DigParams: p}, o), ""
	}
	for _, b := range o.Blocks.Nearest {
		if string(b.Material) == ground && s.Spot == "at "+cellName(b.B) && s.Came == Good {
			// It stands right there, and cannot get at it. There may be more elsewhere.
			m.Known.Avoid[s.Spot] = m.Tick + m.ticks(10*60_000)
		}
	}
	if m.toGround(o, s, ground) {
		return acting, ""
	}
	if s.Got > 0 && s.Do == DoDig {
		return done, "there_was_no_more"
	}
	return stuck, "nowhere_to_find"
}

// standsBy says whether there is some of a ground right beside it.
func standsBy(o contracts.Observation, ground string) bool {
	return slices.ContainsFunc(o.Blocks.Nearby, func(b contracts.ObservedBlock) bool {
		return string(b.Material) == ground && distance(o.Self.Transform.Position, middle(o, b.B)) <= digReach
	})
}

// toGround walks to the nearest block of a ground that it sees or remembers.
func (m *Mind) toGround(o contracts.Observation, s *Step, ground string) bool {
	if !natural[ground] || m.Known.Avoid[groundGroup+ground] > m.Tick {
		return false
	}
	at, name := contracts.Vec3{}, ""
	for _, b := range o.Blocks.Nearest {
		if string(b.Material) == ground && m.Known.Avoid["at "+cellName(b.B)] <= m.Tick {
			at, name = corner(o, b.B), "at "+cellName(b.B)
		}
	}
	if name == "" {
		g, ok := m.Known.Ground[ground]
		if !ok {
			return false
		}
		if distance(o.Self.Transform.Position, g.At) < 400 {
			delete(m.Known.Ground, ground) // it was here, and there is none left
			return false
		}
		at, name = g.At, groundGroup+ground
	}
	within := 1.4
	m.act(s, Idea{Verb: GoTo, Thing: name, Kind: groundGroup + ground, Why: "It goes where there is " + plain(ground) + "."},
		contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o)
	return true
}

// draw takes a litre of water from what is in sight or remembered.
func (m *Mind) draw(o contracts.Observation, seen []thing, s *Step) (outcome, Result) {
	best := m.nearestDraw(seen)
	if best != nil && best.iced() && (best.cm <= near || s.Spot == best.id && s.Came == Good) {
		if how, _ := m.breaksOpen(o, seen, s, best); how == acting {
			return how, ""
		}
		m.Known.Avoid[best.id] = m.Tick + m.ticks(60*60_000)
		return m.draw(o, seen, s)
	}
	if best != nil && !best.iced() && best.water.Source == nil && (best.cm <= 300 || s.Spot == best.id && s.Came == Good) {
		// From this one nothing can be drawn, as from the sea.
		m.Known.Avoid[best.id] = m.Tick + m.ticks(dayMillis)
		return m.draw(o, seen, s)
	}
	if best != nil {
		idea := Idea{Verb: Gather, Thing: best.id, Kind: best.kind, Why: m.wants(water, s)}
		if best.water.Source != nil && distance(o.Self.Transform.Position, middle(o, best.water.Source.Cell)) <= digReach {
			return m.act(s, idea, contracts.ActionParams{GatherParams: &contracts.GatherParams{Source: best.water.Source}}, o), ""
		}
		idea.Verb = GoTo
		return m.act(s, idea, best.approach(1.5), o), ""
	}
	id, p := m.nearest(o, func(_ string, p *Place) bool { return strings.HasPrefix(p.Kind, "water.") })
	if p == nil {
		return stuck, "nowhere_to_find"
	}
	at, within := p.At, 2.0
	return m.act(s, Idea{Verb: Return, Thing: id, Kind: p.Kind, Why: m.wants(water, s)}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o), ""
}

// make makes an item until it holds want of it.
func (m *Mind) make(o contracts.Observation, seen []thing, s *Step, item string, want int64, depth int) (outcome, Result) {
	if m.collect(o, s, item) {
		return acting, ""
	}
	if r := m.recipeHere(o, item); r != nil {
		m.craft(o, s, *r, "")
		return acting, ""
	}
	if skill := m.Known.maker(item); skill != nil {
		return m.produce(o, seen, s, skill, depth)
	}
	return stuck, "does_not_know_how"
}

// recipeHere finds an offer it could take up now, leaving aside recent failures.
func (m *Mind) recipeHere(o contracts.Observation, item string) *contracts.RecipeOffer {
	all := offers(o)
	for i, r := range all {
		if string(r.Outputs[0].ItemType) == item && m.Known.Avoid[string(r.RecipeID)] <= m.Tick {
			return &all[i]
		}
	}
	return nil
}

// offers are what the world says can be made here and now.
func offers(o contracts.Observation) []contracts.RecipeOffer {
	if o.Workshop == nil {
		return nil
	}
	return o.Workshop.Recipes
}

// craft makes what the world offers.
func (m *Mind) craft(o contracts.Observation, s *Step, r contracts.RecipeOffer, why string) {
	p := &contracts.CraftParams{RecipeID: r.RecipeID, ToolItemType: r.ToolItemType}
	if len(r.StationEntityIDs) > 0 {
		p.StationEntityID = &r.StationEntityIDs[0]
	}
	out := string(r.Outputs[0].ItemType)
	idea := Idea{Verb: Make, Thing: string(r.RecipeID), Kind: out, Recipe: string(r.RecipeID), Why: why}
	if k := m.Known.Skills[idea.Recipe]; k != nil && k.Known() {
		idea.Layer = Experience
	}
	m.act(s, idea, contracts.ActionParams{CraftParams: p}, o)
}

// Job is a batch it put into a station, to be collected when it is ready.
type Job struct {
	Recipe string         `json:"recipe"`
	Out    string         `json:"out"`
	Needs  []Stack        `json:"needs"` // what went in, as changes of its pack
	Since  contracts.Tick `json:"since"`
}

// waitsMillis is how long it stands by a batch before it does something else.
const waitsMillis = 4 * 60_000

// collect takes an item out of a station, or goes there and waits for it.
func (m *Mind) collect(o contracts.Observation, s *Step, item string) bool {
	if o.Workshop != nil {
		for _, p := range o.Workshop.Pickups {
			if j := m.Known.Jobs[string(p.StationEntityID)]; j == nil || j.Out == item || item == "" {
				m.act(s, takeOut(p, j), contracts.ActionParams{CraftParams: &contracts.CraftParams{RecipeID: p.RecipeID, StationEntityID: &p.StationEntityID, CollectLoadID: &p.LoadCommandID}}, o)
				return true
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(m.Known.Jobs)) {
		j, place := m.Known.Jobs[id], m.Known.Places[id]
		if j.Out != item || place == nil || m.Known.Avoid[id] > m.Tick {
			continue
		}
		if near := at(things(o), place.Kind); near == nil || near.id != id {
			at, within := place.At, 1.5
			if place.Stood != nil {
				at, within = *place.Stood, 0.3
			}
			if s.Spot == id && s.Came == Good {
				at, within = place.At, 1.2 // from there it did not reach it
				m.Known.Avoid[id] = m.Tick + m.ticks(60_000)
			}
			m.act(s, Idea{Verb: Return, Thing: id, Kind: place.Kind, Why: "Its " + plain(item) + " is in the " + plain(place.Kind) + "."},
				contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o)
			return true
		}
		if m.Tick-j.Since > m.ticks(waitsMillis) {
			// This one takes long. It looks in again later.
			m.Known.Avoid[id] = m.Tick + m.ticks(20*60_000)
			continue
		}
		m.act(s, Idea{Verb: Stay, Thing: id, Kind: place.Kind, Why: "It waits for the " + plain(item) + "."}, contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 10_000}}, o)
		return true
	}
	return false
}

func takeOut(p contracts.ReadyPickup, j *Job) Idea {
	idea := Idea{Verb: Collect, Thing: string(p.StationEntityID), Recipe: string(p.RecipeID), Why: "It is ready."}
	if j != nil {
		idea.Kind = j.Out
	}
	return idea
}

// produce makes what a skill makes, once: it fetches what the skill needs and
// goes to the station.
func (m *Mind) produce(o contracts.Observation, seen []thing, s *Step, k *Skill, depth int) (outcome, Result) {
	if m.collect(o, s, k.Makes) {
		return acting, ""
	}
	if k.Tool != "" && held(o, k.Tool) == 0 {
		if how, why := m.obtain(o, seen, s, k.Tool, 1, depth+1); how != done {
			return how, why
		}
	}
	for _, need := range k.Needs {
		if how, why := m.obtain(o, seen, s, need.Item, need.Count, depth+1); how != done {
			return how, why
		}
	}
	// It has all it needs. The world says whether it can be made here.
	for _, r := range offers(o) {
		if string(r.RecipeID) == k.Recipe {
			m.craft(o, s, r, "It has all it needs for "+plain(k.Makes)+".")
			return acting, ""
		}
	}
	if k.Station == "" {
		return stuck, "cannot_be_made_here"
	}
	return m.toStation(o, seen, s, k.Station, depth)
}

// stationReach is how far the middle of a station may be, in centimetres, for
// its hands to reach it.
const stationReach = 190

// at says whether it stands at a station of a kind.
func at(seen []thing, kind string) *thing {
	for i := range seen {
		if t := &seen[i]; t.kind == kind && t.cm <= stationReach {
			return t
		}
	}
	return nil
}

// toStation goes to a station of a kind. If it knows of none and has one with
// it, it sets that down.
func (m *Mind) toStation(o contracts.Observation, seen []thing, s *Step, kind string, depth int) (outcome, Result) {
	need := "It needs the " + plain(kind) + "."
	if t := at(seen, kind); t != nil {
		if t.entity == nil || t.entity.StationState == nil || *t.entity.StationState != contracts.ObservedStationStateRunning {
			return stuck, "cannot_be_made_here"
		}
		if j := m.Known.Jobs[t.id]; j != nil && m.Tick-j.Since < m.ticks(waitsMillis) {
			return m.act(s, Idea{Verb: Stay, Thing: t.id, Kind: t.kind, Why: "The " + plain(kind) + " is still at work."}, contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 10_000}}, o), ""
		}
		return stuck, Result(contracts.ActionReasonCodeInUse)
	}
	for i := range seen {
		if t := &seen[i]; t.kind == kind && m.Known.Avoid[t.id] <= m.Tick+m.ticks(roundMillis) {
			if s.Spot == t.id && s.Came == Good && s.Last == GoTo {
				m.Known.Avoid[t.id] = m.Tick + m.ticks(5*60_000) // it cannot get close enough
				continue
			}
			return m.act(s, Idea{Verb: GoTo, Thing: t.id, Kind: t.kind, Layer: Experience, Why: need}, t.approach(0.9), o), ""
		}
	}
	id, place := m.nearest(o, func(id string, p *Place) bool {
		return p.Kind == kind && m.Known.Avoid[id] <= m.Tick && !slices.ContainsFunc(seen, func(t thing) bool { return t.id == id })
	})
	if here := o.Self.Transform.Position; place != nil {
		to, within := place.At, 1.8
		if distance(here, place.At) <= 180 {
			// It is there and does not see it: something stands before it now. It goes
			// round to the other side once.
			to, within = contracts.Vec3{X: 2*place.At.X - here.X, Y: place.At.Y, Z: 2*place.At.Z - here.Z}, 0.8
			m.Known.Avoid[id] = m.Tick + m.ticks(roundMillis) // unless it sees it from there
		} else if place.Stood != nil && s.Tries == 0 {
			to, within = *place.Stood, 0.3
		}
		return m.act(s, Idea{Verb: Return, Thing: id, Kind: place.Kind, Layer: Experience, Why: need}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &to, ArriveWithinMeters: &within}}, o), ""
	}
	for id, p := range m.Known.Places { // in any order: one is enough
		if p.Kind == kind && m.Known.Avoid[id] > m.Tick && !slices.ContainsFunc(seen, func(t thing) bool { return t.id == id }) {
			return stuck, "getting_nowhere" // it has one, and cannot get to it just now
		}
	}
	item := "station." + strings.TrimPrefix(kind, "station.")
	if held(o, item) == 0 && (m.Known.maker(item) == nil || depth >= 3) {
		return stuck, "no_station"
	}
	if how, why := m.obtain(o, seen, s, item, 1, depth+1); how != done {
		return how, why
	}
	return m.setDown(o, seen, s, item)
}

// sizes are how many blocks a thing covers, across and deep, and how many it is
// high. It feels that when it carries one. What is not here covers one.
var sizes = map[string][3]int64{"furniture.bed": {2, 3, 2}, "furniture.table": {3, 3, 2}, "furniture.door": {2, 1, 6}, "furniture.window": {2, 1, 3}, "furniture.print": {2, 1, 3}, "material.dyed_cloth": {2, 1, 3},
	"furniture.sign": {2, 1, 3}, "furniture.easel": {2, 1, 3}, "furniture.carving": {2, 2, 2}, "furniture.letter_box": {1, 1, 3}, "material.torch": {1, 1, 3},
	"station.workbench": {3, 2, 3}, "station.loom": {3, 1, 3}, "station.kiln": {2, 2, 3}, "station.mill": {2, 2, 3}, "station.still": {2, 2, 3}, campfire: {2, 2, 3}, stove: {2, 2, 4}, "furniture.terminal": {2, 1, 3},
	"furniture.chest": {2, 1, 2}, "furniture.chair": {1, 1, 3}, "furniture.shelf": {2, 1, 3}, "furniture.rug": {3, 2, 1}, "furniture.vase": {1, 1, 2}, "furniture.flower_pot": {1, 1, 3},
	"furniture.flag": {2, 1, 4}, "furniture.scarecrow": {2, 1, 4}, "furniture.birdhouse": {1, 1, 4}, "furniture.wind_chime": {2, 1, 4}, "furniture.sundial": {2, 2, 3}, "furniture.bell": {2, 1, 4},
	"furniture.fence": {2, 1, 2}, "furniture.telescope": {2, 2, 4}, "furniture.glass_lamp": {1, 1, 2}, "curio.feather": {1, 1, 2},
	"furniture.globe": {1, 1, 3}, "furniture.gramophone": {1, 1, 3}, "furniture.paper_lantern": {1, 1, 4},
	"furniture.kite": {1, 1, 6}, "furniture.parasol": {2, 2, 5}, "furniture.rocking_horse": {2, 1, 3}}

// setReach is how far off it can set something down, in centimetres.
const setReach = 199

// spots are the places on the ground round it where something of that size could
// stand, the ones with a gap to walk through first.
func (m *Mind) spots(o contracts.Observation, across, deep int64) []contracts.BlockPos {
	here := o.Blocks.Cell
	ground, blocked := map[[2]int64]bool{}, map[[2]int64]bool{}
	for _, b := range o.Blocks.Nearby {
		if at := [2]int64{b.B.X, b.B.Z}; b.B.Y == here.Y-1 {
			ground[at] = true
		} else if b.B.Y >= here.Y {
			blocked[at] = true
		}
	}
	for _, t := range things(o) {
		if t.water == nil && !t.alive() && t.cm < 500 {
			blocked[[2]int64{int64(math.Floor((t.at.X - o.Blocks.Origin.X) / o.Blocks.BlockMeters)), int64(math.Floor((t.at.Z - o.Blocks.Origin.Z) / o.Blocks.BlockMeters))}] = true
		}
	}
	var out []contracts.BlockPos
	for gap := int64(2); gap >= 1; gap-- {
		for _, at := range [][2]int64{{gap, -deep / 2}, {-gap - across + 1, -deep / 2}, {-across / 2, gap}, {-across / 2, -gap - deep + 1}, {gap, gap}, {-gap - across + 1, gap}, {gap, -gap - deep + 1}, {-gap - across + 1, -gap - deep + 1}} {
			ok := true
			for x := range across {
				for z := range deep {
					c := [2]int64{here.X + at[0] + x, here.Z + at[1] + z}
					ok = ok && ground[c] && !blocked[c] && !m.Inner.Project.covers(c) && distance(o.Self.Transform.Position, middle(o, contracts.BlockPos{X: c[0], Y: here.Y, Z: c[1]})) <= setReach
				}
			}
			if ok {
				out = append(out, contracts.BlockPos{X: here.X + at[0], Y: here.Y, Z: here.Z + at[1]})
			}
		}
	}
	return out
}

// For an unplanned placement it can wait for open ground. A stream
// can cover a whole patch of otherwise level ground and a tree, a pile
// or a bench can stretch either side of the single point it sees.
func (m *Mind) openSpots(o contracts.Observation, across, deep int64) []contracts.BlockPos {
	for _, w := range o.Water {
		if w.Nearest.Y >= o.Blocks.Cell.Y && w.DistanceMeters < 2 {
			return nil
		}
	}
	seen := things(o)
	return slices.DeleteFunc(m.spots(o, across, deep), func(at contracts.BlockPos) bool {
		if m.Known.Avoid[cellName(at)] > m.Tick {
			return true
		}
		lo := middle(o, at)
		hi := middle(o, contracts.BlockPos{X: at.X + across - 1, Y: at.Y, Z: at.Z + deep - 1})
		for _, t := range seen {
			// If it can touch something whose middle is beyond its reach,
			// it cannot tell where the edge is. Keep to the other side.
			if t.scenery != nil && t.inReach() && t.cm > setReach {
				nearest := contracts.Vec3{X: max(lo.X, min(t.at.X, hi.X)), Y: lo.Y, Z: max(lo.Z, min(t.at.Z, hi.Z))}
				if distance(t.at, nearest) < t.cm {
					return true
				}
			}
			if t.water == nil && math.Abs(t.at.Y-lo.Y) < 2 && t.at.X > lo.X-1 && t.at.X < hi.X+1 && t.at.Z > lo.Z-1 && t.at.Z < hi.Z+1 {
				return true
			}
		}
		return false
	})
}

// setDown sets a thing from its pack down beside it. Where there is no room it
// walks on a little.
func (m *Mind) setDown(o contracts.Observation, seen []thing, s *Step, item string) (outcome, Result) {
	if held(o, item) == 0 {
		if s.Do != DoSetDown {
			return stuck, "nowhere_to_find"
		}
		return m.obtain(o, seen, s, item, 1, 1)
	}
	if o.Workshop == nil || !slices.Contains(o.Workshop.Objects, contracts.Slug(item)) {
		return stuck, Result(contracts.ActionReasonCodeNotPlaceable)
	}
	size, ok := sizes[item]
	if !ok {
		size = [3]int64{1, 1, 2}
	}
	for _, at := range m.spots(o, size[0], size[1]) {
		if m.Known.Avoid[cellName(at)] > m.Tick {
			continue
		}
		return m.act(s, Idea{Verb: SetDown, Thing: cellName(at), Kind: item}, contracts.ActionParams{PlaceParams: &contracts.PlaceParams{ItemType: contracts.Slug(item), Cell: at}}, o), ""
	}
	return m.aside(o, s, 5)
}

// walledIn is how many walks in a row found no way before it breaks out.
const walledIn = 8

// wayOut breaks out of where there is no way from: it picks up what it has set
// down round itself, takes a piece out of the wall, or, in a pit, digs a stair.
func (m *Mind) wayOut(o contracts.Observation) bool {
	if m.Known.Walled < walledIn {
		return false
	}
	if t := m.inItsWay(o); t != nil {
		m.Known.Walled = 0
		m.do(Idea{Verb: PickUp, Thing: t.id, Kind: t.kind, Why: "There is no way out of here, and the " + plain(t.kind) + " is in its way."}, contracts.ActionParams{PickUpParams: &contracts.PickUpParams{TargetEntityID: t.entity.EntityID}}, o)
		return true
	}
	here := o.Blocks.Cell
	solid := map[contracts.BlockPos]string{}
	for _, b := range o.Blocks.Nearby {
		solid[b.B] = string(b.Material)
	}
	var best []contracts.BlockPos
	for _, d := range [][2]int64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		foot := contracts.BlockPos{X: here.X + d[0], Y: here.Y, Z: here.Z + d[1]}
		low := int64(0)
		if natural[solid[foot]] {
			low = 1 // it can step up on that one
		}
		var dig []contracts.BlockPos
		ok := true
		for y := low; y < low+4; y++ {
			at := contracts.BlockPos{X: foot.X, Y: foot.Y + y, Z: foot.Z}
			if g := solid[at]; g != "" {
				ok = ok && (natural[g] || m.Known.Built[cellName(at)]) && m.Known.Avoid[cellName(at)] <= m.Tick
				dig = append(dig, at)
			}
		}
		// Under a wall there is ground, though it cannot see it.
		floor := low == 1 || solid[foot] != "" || solid[contracts.BlockPos{X: foot.X, Y: foot.Y - 1, Z: foot.Z}] != "" || solid[contracts.BlockPos{X: foot.X, Y: foot.Y - 2, Z: foot.Z}] != ""
		if ok && floor && len(dig) > 0 && (best == nil || len(dig) < len(best)) {
			best = dig
		}
	}
	if best == nil {
		// Nothing to dig. If it is up on blocks of its own, it takes them away under
		// its feet, and else it lays itself a step.
		m.Known.Walled = 0
		if at := under(o); m.Known.Built[cellName(at)] && m.Known.Avoid[cellName(at)] <= m.Tick {
			m.Known.Avoid[cellName(at)] = m.Tick + m.ticks(60_000)
			m.Known.Walled = walledIn // there may be more of them below
			m.do(Idea{Verb: Sink, Thing: cellName(at), Kind: groundGroup + solid[at], Why: "It is too high up to climb down, so it takes away what it stands on."}, contracts.ActionParams{DigParams: &contracts.DigParams{Cell: at}}, o)
			return true
		}
		for _, d := range [][2]int64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			at := contracts.BlockPos{X: here.X + d[0], Y: here.Y - 2, Z: here.Z + d[1]}
			over := contracts.BlockPos{X: at.X, Y: here.Y - 1, Z: at.Z}
			if solid[at] != "" || solid[over] != "" || len(o.Blocks.Placeable) == 0 || m.Known.Avoid[cellName(at)] > m.Tick || distance(o.Self.Transform.Position, middle(o, at)) > digReach {
				continue
			}
			item := o.Blocks.Placeable[0]
			m.do(Idea{Verb: Build, Thing: cellName(at), Kind: string(item), Why: "It is too high up to climb down, so it lays itself a step."}, contracts.ActionParams{BuildBlockParams: &contracts.BuildBlockParams{ItemType: item, Cell: at}}, o)
			return true
		}
		return false
	}
	at := best[len(best)-1]
	m.do(Idea{Verb: Dig, Thing: cellName(at), Kind: groundGroup + solid[at], Why: "There is no way out of here, so it makes one."}, contracts.ActionParams{DigParams: &contracts.DigParams{Cell: at}}, o)
	if len(best) == 1 {
		m.Known.Walled = 0
	}
	return true
}

// inItsWay is the nearest thing right beside it that it can pick up.
func (m *Mind) inItsWay(o contracts.Observation) *thing {
	if spare(o) == 0 {
		return nil
	}
	var best *thing
	for _, a := range o.AvailableActions {
		if a.Kind != contracts.ActionKindPickUp {
			continue
		}
		for _, t := range things(o) {
			if t.entity != nil && t.cm <= 170 && !strings.HasPrefix(t.kind, curio) && slices.Contains(a.TargetEntityIDs, t.entity.EntityID) && m.Known.Avoid[t.id] <= m.Tick && (best == nil || t.cm < best.cm) {
				best = &t
			}
		}
	}
	return best
}

// aside walks a few metres on, to where there may be room.
func (m *Mind) aside(o contracts.Observation, s *Step, metres float64) (outcome, Result) {
	from := o.Self.Transform.Position
	for i := range 8 {
		sin, cos := math.Sincos(float64((s.Acts*3+i)%8) * math.Pi / 4)
		at, within := contracts.Vec3{X: from.X + metres*cos, Y: from.Y, Z: from.Z + metres*sin}, 1.0
		if name := "aside " + square(at); m.Known.Avoid[name] <= m.Tick {
			return m.act(s, Idea{Verb: Wander, Thing: name, Why: "It looks for a better spot, to " + s.words() + "."}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o), ""
		}
	}
	return stuck, Result(contracts.ActionReasonCodePlacementBlocked)
}

// plant puts a seed into the ground, on tilled soil if there is some in reach.
func (m *Mind) plant(o contracts.Observation, seen []thing, s *Step) (outcome, Result) {
	if !strings.HasPrefix(s.Kind, "seed.") {
		return stuck, "no_seed"
	}
	if held(o, s.Kind) == 0 {
		if s.Got > 0 {
			return done, "there_was_no_more"
		}
		return m.obtain(o, seen, s, s.Kind, 1, 1)
	}
	from, here := o.Self.Transform.Position, o.Blocks.Cell
	solid := map[contracts.BlockPos]bool{}
	for _, b := range o.Blocks.Nearby {
		solid[b.B] = true
	}
	var beds []contracts.ObservedBlock
	for _, b := range o.Blocks.Nearby {
		above := contracts.BlockPos{X: b.B.X, Y: b.B.Y + 1, Z: b.B.Z}
		ground := string(b.Material)
		if !natural[ground] || hard[ground] || ground == "sand" || ground == "dune_sand" || ground == "path" || solid[above] || b.B.X == here.X && b.B.Z == here.Z || b.B.Y > here.Y || distance(from, middle(o, above)) > 145 ||
			m.Known.Avoid[cellName(above)] > m.Tick || m.Inner.Project.covers([2]int64{b.B.X, b.B.Z}) || m.Known.sown(middle(o, b.B)) {
			continue
		}
		beds = append(beds, b)
	}
	slices.SortStableFunc(beds, func(a, b contracts.ObservedBlock) int {
		tilled := func(b contracts.ObservedBlock) int {
			if b.Material == "tilled_soil" {
				return 0
			}
			return 1
		}
		return cmp.Or(cmp.Compare(tilled(a), tilled(b)), cmp.Compare(distance(from, middle(o, a.B)), distance(from, middle(o, b.B))))
	})
	if len(beds) == 0 {
		return m.aside(o, s, 5)
	}
	at := contracts.BlockPos{X: beds[0].B.X, Y: beds[0].B.Y + 1, Z: beds[0].B.Z}
	m.act(s, Idea{Verb: Plant, Thing: cellName(at), Kind: s.Kind}, contracts.ActionParams{PlantParams: &contracts.PlantParams{ItemType: contracts.Slug(s.Kind), Cell: at}}, o)
	m.Doing.Spot = new(middle(o, beds[0].B))
	return acting, ""
}

// sown says whether it has planted something within half a metre.
func (k *Known) sown(at contracts.Vec3) bool {
	for _, p := range k.Places { // in any order: one is enough
		if p.Own && p.Is == "bed" && distance(p.At, at) < 60 {
			return true
		}
	}
	return false
}

// irrigate pours a litre on what grows, or where it has sown.
func (m *Mind) irrigate(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if held(o, water) == 0 {
		return m.draw(o, seen, s)
	}
	if last == Water && came != Good {
		if came == Result(contracts.ActionReasonCodePreconditionFailed) {
			return done, "it_was_wet_enough"
		}
		if t := find(seen, s); t != nil && came == Result(contracts.ActionReasonCodeTargetOutOfRange) && s.Tries < 3 {
			return m.act(s, Idea{Verb: GoTo, Thing: t.id, Kind: t.kind}, t.approach(0.4), o), ""
		}
		return stuck, came
	}
	if s.Thing == "" {
		// Of what it has planted, the nearest.
		s.Thing, _ = m.nearest(o, func(_ string, p *Place) bool { return p.Own && p.Is == "bed" && p.Kind == s.Kind })
	}
	idea := Idea{Verb: Water, Thing: s.Thing, Kind: s.Kind}
	at := contracts.Vec3{}
	if p := m.Known.Places[s.Thing]; p != nil && p.Own {
		if last != Return && distance(o.Self.Transform.Position, p.At) > 140 {
			to, within := p.At, 0.7
			return m.act(s, Idea{Verb: Return, Thing: s.Thing, Kind: p.Kind}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &to, ArriveWithinMeters: &within}}, o), ""
		}
		at = p.At
	} else {
		t, how, why := m.reach(o, seen, s, last, came)
		if t == nil {
			return how, why
		}
		idea.Thing, idea.Kind = t.id, t.kind
		if t.entity != nil {
			return m.act(s, idea, contracts.ActionParams{WaterParams: &contracts.WaterParams{TargetEntityID: &t.entity.EntityID}}, o), ""
		}
		at = t.at
		at.Y -= o.Blocks.BlockMeters / 2
	}
	cell := contracts.BlockPos{X: int64(math.Floor((at.X - o.Blocks.Origin.X) / o.Blocks.BlockMeters)), Y: int64(math.Floor((at.Y - o.Blocks.Origin.Y) / o.Blocks.BlockMeters)), Z: int64(math.Floor((at.Z - o.Blocks.Origin.Z) / o.Blocks.BlockMeters))}
	return m.act(s, idea, contracts.ActionParams{WaterParams: &contracts.WaterParams{Cell: &cell}}, o), ""
}

// madeOf is what it knows to make of just these things, by hand or at a station
// of that kind.
func (k *Known) madeOf(items []string, station string) *Skill {
	for _, id := range slices.Sorted(maps.Keys(k.Skills)) {
		s := k.Skills[id]
		if len(s.Needs) == len(items) && s.Station == station && !slices.ContainsFunc(s.Needs, func(n Need) bool { return !slices.Contains(items, n.Item) }) {
			return s
		}
	}
	return nil
}

// cameOf says whether it can make something of just these items. Then more may
// come of them: planks and twigs are a loom, a stool and a table.
func (k *Known) cameOf(items []string) bool {
	for _, s := range k.Skills { // in any order: one is enough
		if !slices.ContainsFunc(s.Needs, func(n Need) bool { return !slices.Contains(items, n.Item) }) {
			return true
		}
	}
	return false
}

// tryOut brings some things together, at a station if it named one, and looks
// whether something comes of them.
func (m *Mind) tryOut(o contracts.Observation, seen []thing, s *Step) (outcome, Result) {
	g := Guess{Says: Together, Kind: s.Kind, Items: s.Items}
	name := g.name()
	if s.Got == 0 {
		s.Got = 1
		if m.Known.Bygone[name] && !m.Known.cameOf(s.Items) {
			return done, "nothing_new"
		}
		if m.Known.Hunches[name] == nil {
			m.Known.Hunches[name] = &Hunch{Guess: g, Layer: s.By, Since: m.Tick}
		}
		m.Known.Plan = &Plan{Together: name, Began: m.Tick}
	}
	if p := m.Known.Plan; p != nil && p.Together == name {
		how, why := m.together(o, seen, p)
		if how == acting {
			return acting, ""
		} else if m.Known.Hunches[name] != nil {
			return stuck, why // it did not get so far as to know
		}
	}
	for _, id := range slices.Sorted(maps.Keys(m.Known.Jobs)) {
		j := m.Known.Jobs[id]
		if j.Since >= s.Began && !slices.ContainsFunc(j.Needs, func(n Stack) bool { return !slices.Contains(s.Items, n.Item) }) {
			return done, Result("at_work:" + j.Out)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(m.Known.Skills)) {
		k := m.Known.Skills[id]
		if k.Last >= s.Began && !slices.ContainsFunc(k.Needs, func(n Need) bool { return !slices.Contains(s.Items, n.Item) }) {
			return done, Result("came:" + k.Makes)
		}
	}
	if k := m.Known.madeOf(s.Items, s.Kind); k != nil && !slices.ContainsFunc(s.Items, func(i string) bool { return held(o, i) == 0 }) {
		// Nothing new comes of them, and so it does what it did before: it opens
		// another box, say.
		s.Do, s.Kind, s.Items, s.Count, s.Had, s.Got = DoMake, k.Makes, nil, 1, held(o, k.Makes), 0
		return m.perform(o, seen, s)
	}
	return done, "nothing"
}
