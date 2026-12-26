package mind

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// Layer 0 (C12): its built-in rules. Nothing here is learned, and nothing it
// learns can change it. Each look gives a handful of ideas. Each idea gets a
// score from what the mind knows, tipped by its leanings and a little whim,
// and the best one is done.

// The things it can think of doing.
const (
	GoTo    Verb = "go_to"
	Inspect Verb = "inspect"
	Eat     Verb = "eat"
	Drink   Verb = "drink"
	Gather  Verb = "gather"
	Watch   Verb = "watch"
	Stay    Verb = "stay"
	Follow  Verb = "follow"
	Wander  Verb = "wander"
	Rest    Verb = "rest"
	Sleep   Verb = "sleep"
	Return  Verb = "return"
	Home    Verb = "home"
	Make    Verb = "make"
	SetDown Verb = "set_down"
	// Practise is a whole skill. Its steps are ideas of their own.
	Practise Verb = "practise"
	// Combine is to try what comes of some things together.
	Combine Verb = "combine"
	// What only its thoughts ask for (hands.go).
	Dig       Verb = "dig"
	Fell      Verb = "fell"
	Dismantle Verb = "dismantle"
	Build     Verb = "build"
	Rise      Verb = "rise" // onto a block that it puts under its feet
	Sink      Verb = "sink" // with the block that it takes from under them
	Plant     Verb = "plant"
	Water     Verb = "water"
	PickUp    Verb = "pick_up"
	Collect   Verb = "collect"
	// Think is to stand and wait for a thought.
	Think Verb = "think"
)

// Idea is something it thought of doing, and why.
type Idea struct {
	Verb  Verb   `json:"verb"`
	Thing string `json:"thing,omitzero"` // the one thing it is about
	Kind  string `json:"kind,omitzero"`  // what kind of thing that is
	// Recipe is what it makes, by the world's name for it.
	Recipe string `json:"recipe,omitzero"`
	// Layer is where the idea came from.
	Layer Layer  `json:"layer,omitzero"`
	Why   string `json:"why"` // for the record, in its own plain words
}

// about names what an idea is about, for leaving it alone: a thing, or else
// doing this with such a kind.
func (i Idea) about() string {
	if i.Thing != "" {
		return i.Thing
	}
	return string(i.Verb) + " " + i.Kind
}

type option struct {
	idea   Idea
	action contracts.ActionParams
	score  int
}

// thing is anything it can see, as one kind of value.
type thing struct {
	id, kind string
	at       contracts.Vec3
	cm       int // from its own feet
	entity   *contracts.ObservedEntity
	scenery  *contracts.ObservedScenery
	water    *contracts.ObservedWater
}

// near is close enough to touch, in centimetres.
const near = 160

func things(o contracts.Observation) []thing {
	var out []thing
	from := o.Self.Transform.Position
	for i := range o.VisibleEntities {
		e := &o.VisibleEntities[i]
		out = append(out, thing{id: string(e.EntityID), kind: e.Label, at: e.Position, cm: int(e.DistanceMeters * 100), entity: e})
	}
	for i := range o.Scenery {
		s := &o.Scenery[i]
		kind := string(s.Kind)
		if s.Looks != nil {
			// A shipwreck and a signpost are both landmarks to the world. To the
			// creature they are a shipwreck and a signpost.
			_, name, _ := strings.Cut(string(*s.Looks), ".")
			kind = "scenery." + name
		}
		out = append(out, thing{id: string(s.ID), kind: kind, at: s.Position, cm: distance(from, s.Position), scenery: s})
	}
	for i := range o.Water {
		w := &o.Water[i]
		t := thing{id: string(w.BodyID), kind: "water." + string(w.Kind), at: corner(o, w.Nearest), cm: int(w.DistanceMeters * 100), water: w}
		if w.Hole != nil {
			t.at = corner(o, *w.Hole)
			t.cm = distance(from, t.at)
		}
		out = append(out, t)
	}
	return out
}

func distance(a, b contracts.Vec3) int {
	dx, dy, dz := b.X-a.X, b.Y-a.Y, b.Z-a.Z
	return int(100 * math.Sqrt(float64(dx*dx)+float64(dy*dy)+float64(dz*dz)))
}

// corner is the middle of a block's top.
func corner(o contracts.Observation, b contracts.BlockPos) contracts.Vec3 {
	at, size := o.Blocks.Origin, o.Blocks.BlockMeters
	return contracts.Vec3{X: at.X + (float64(b.X)+0.5)*size, Y: at.Y + float64(b.Y+1)*size, Z: at.Z + (float64(b.Z)+0.5)*size}
}

func squareName(x, z int) string { return fmt.Sprintf("%d,%d", x, z) }

func (m *Mind) decide(o contracts.Observation) {
	var options []option
	var walks []option // the ways it could go if nothing else came to mind
	led := m.led()
	add := func(score int, idea Idea, action contracts.ActionParams) {
		switch {
		case led && !idea.Verb.idles():
		case m.Known.Avoid[idea.about()] > m.Tick:
		case score > 0:
			options = append(options, option{idea, action, score + m.chance(120)})
		case idea.Verb == Wander:
			walks = append(walks, option{idea, action, score})
		}
	}
	seen := things(o)
	if at := o.Self.Transform.Position; m.Known.Walled == 0 || distance(at, m.Known.WalledAt) > 300 {
		m.Known.Walled, m.Known.WalledAt = 0, at
	}
	if m.comesDown(o) {
		return
	}
	if night(o) {
		if m.gazes(o) {
			return
		}
		m.Inner.Slept = true
		p := &contracts.SleepParams{MaxDurationMillis: new(int64(20 * 60_000))}
		why := "It is dark."
		for _, t := range seen {
			if t.id == m.Known.Beside && t.entity != nil && slices.Contains(t.entity.Affordances, contracts.ActionKindSleep) && m.Known.Avoid[t.id] <= m.Tick {
				p.TargetEntityID, why = &t.entity.EntityID, "It is dark, and the "+plain(t.kind)+" is right here."
			}
		}
		idea := Idea{Verb: Sleep, Why: why}
		if p.TargetEntityID != nil {
			idea.Thing = string(*p.TargetEntityID)
		}
		if m.Known.Avoid[idea.about()] > m.Tick {
			m.Still = m.Tick + m.ticks(5000) // it lies awake
			return
		}
		m.do(idea, contracts.ActionParams{SleepParams: p}, o)
		return
	}
	if (evening(o) || m.tired() && dusky(o)) && !m.atDesk() && m.goHome(o) {
		m.homeward()
		return
	}
	if m.Inner.Slept {
		m.Inner.Slept, m.Inner.Break, m.Inner.Woke = false, 0, m.Tick
		if m.quiet() {
			m.Inner.Steps = m.Inner.Steps[1:] // it has rested all night
		}
		if len(m.Inner.Steps) > 0 && m.Inner.Steps[0].Began > 0 {
			m.Inner.Steps[0].Began = m.Tick // the night does not count
		}
		m.heard("You slept, and it is light again.")
	}
	// What its thoughts want goes first. The rules below are for when it wants
	// nothing, or when no thought comes.
	m.answersBell(o)
	m.takesABreak(o, seen)
	m.tends(o, seen)
	if m.wayOut(o) || m.carry(o, seen) {
		return
	}
	if m.thinks() {
		m.do(Idea{Verb: Think, Why: "It stops and thinks."}, contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 8000}}, o) // an answer breaks it off
		return
	}
	if m.pursue(o, seen) {
		return
	}
	for _, t := range seen {
		if m.Known.Avoid[t.id] <= m.Tick {
			m.about(o, t, add)
		}
	}
	m.pack(o, add)
	m.elsewhere(o, seen, add)
	m.recall(o, seen, add)
	m.makings(o, add)

	// It rests the more willingly the longer it has been up.
	c := m.Character
	up := int(int64(m.Tick-m.Known.Rested) * m.StepMS / 60_000)
	add(min((up-8)*25, 700), Idea{Verb: Rest, Why: "It has been up for a while."},
		contracts.ActionParams{RestParams: &contracts.RestParams{DurationMillis: 20_000 + 60*int64(c.Patient)}})
	if len(options) == 0 && len(walks) > 0 {
		// No walk seems worth the way, but sitting about is worth less.
		walk := slices.MaxFunc(walks, func(a, b option) int { return a.score - b.score })
		walk.idea.Why = "Nothing here holds it, so it takes a walk."
		options = append(options, walk)
	}
	if len(options) == 0 {
		// It may be that even resting came to nothing just now.
		m.Still = m.Tick + m.ticks(5000)
		add(1, Idea{Verb: Rest, Why: "Nothing comes to mind."}, contracts.ActionParams{RestParams: &contracts.RestParams{DurationMillis: 5000 + 20*int64(c.Patient)}})
	}
	if len(options) == 0 {
		return
	}
	m.Still = 0
	best := slices.MaxFunc(options, func(a, b option) int { return a.score - b.score })
	if best.idea.Verb == Practise || best.idea.Verb == Combine {
		m.Known.Plan = &Plan{Skill: best.idea.Recipe, Began: m.Tick}
		if best.idea.Verb == Combine {
			m.Known.Plan.Together = best.idea.Thing
		}
		if !m.pursue(o, seen) {
			m.decide(o) // it cannot even begin, knows that now, and thinks again
		}
		return
	}
	m.do(best.idea, best.action, o)
}

// night is when the sun is down, though dawn may be near.
func night(o contracts.Observation) bool {
	t := o.Environment.TimeOfDay
	return o.Environment.Daylight < 0.02 && (t > 0.5 || t < 0.22)
}

// evening is when the light goes.
func evening(o contracts.Observation) bool {
	return o.Environment.TimeOfDay > 0.6 && o.Environment.Daylight < 0.12
}

// atHome is how near its bed is when it is there, in centimetres.
const atHome = 220

// bed is the nearest bed that it can go home to, and how far that is.
func (m *Mind) bed(o contracts.Observation) (string, int) {
	from := o.Self.Transform.Position
	best, far := "", 25_000             // a quarter of a kilometre
	for id, p := range m.Known.Places { // in any order: the nearest is the nearest
		// Only a bed it has been to: of another it does not know the way.
		if cm := distance(from, p.At); p.Bed && p.Went > 0 && (cm < far || cm == far && id < best) && m.Known.Avoid[id] <= m.Tick {
			best, far = id, cm
		}
	}
	return best, far
}

// goHome sets out for a bed it remembers, while there is light to see by.
func (m *Mind) goHome(o contracts.Observation) bool {
	best, far := m.bed(o)
	if best == "" {
		return false
	}
	p := m.Known.Places[best]
	if far <= atHome {
		m.do(Idea{Verb: Rest, Why: "It is home, and waits for the night."}, contracts.ActionParams{RestParams: &contracts.RestParams{DurationMillis: 60_000}}, o)
		return true
	}
	to, id := &contracts.MoveToParams{ArriveWithinMeters: new(1.0)}, contracts.EntityID(best)
	if to.TargetEntityID = &id; !slices.ContainsFunc(o.VisibleEntities, func(e contracts.ObservedEntity) bool { return e.EntityID == id }) {
		at := p.At
		to.TargetEntityID, to.Position, to.ArriveWithinMeters = nil, &at, new(1.2)
		if p.Stood != nil {
			to.Position, to.ArriveWithinMeters = p.Stood, new(0.3)
		}
	}
	m.do(Idea{Verb: Home, Thing: best, Kind: p.Kind, Why: "The light goes, and it remembers a " + plain(p.Kind) + "."}, contracts.ActionParams{MoveToParams: to}, o)
	return true
}

// compare holds what it sees against what it remembered of the thing it just
// went to.
func (m *Mind) compare(o contracts.Observation) {
	id := m.Known.Beside
	p := m.Known.Places[id]
	if id == "" || p == nil || p.Went == 0 || p.Moves || p.Own {
		return
	}
	hoped := m.Known.Hoped
	m.Known.Hoped = false
	for _, t := range things(o) {
		if t.id == id {
			if hoped && len(t.products()) == 0 {
				m.Known.missed(id, Bare, m.Tick)
			}
			return
		}
	}
	m.Known.Beside = ""
	near := 100
	if p.Before {
		near = 200 // of what it knows from another island it is less sure
	}
	if at := o.Self.Transform.Position; distance(at, p.At) > near && (p.Stood == nil || distance(at, *p.Stood) > 60) {
		// From where it stands now a ledge or a bush may hide it. That it is gone
		// it knows only right there, or where it once stood and saw it.
		return
	}
	if p.Bed && !p.Before {
		// Beds do not walk off. There is a wall between, and it tries again.
		m.Known.Avoid[id] = m.Tick + m.ticks(5*60_000)
		return
	}
	if strings.HasPrefix(p.Kind, "water.") && !p.Hidden {
		// Nor does water, but it can run dry. A bank may hide it from here, so it
		// is gone only when it is not there the next time either.
		p.Hidden = true
		m.Known.Avoid[id] = m.Tick + m.ticks(20*60_000)
		return
	}
	m.Known.missed(id, Gone, m.Tick)
}

// recall thinks of going back to something it remembers and does not see.
func (m *Mind) recall(o contracts.Observation, seen []thing, add adder) {
	from := o.Self.Transform.Position
	var best *Place
	name, most := "", 0
	for id, p := range m.Known.Places { // in any order: the best is the best
		if p.Good == 0 || p.Moves || p.Own || m.Known.Avoid[id] > m.Tick || m.Tick-p.Went < m.ticks(2*3_600_000) ||
			slices.ContainsFunc(seen, func(t thing) bool { return t.id == id }) {
			continue
		}
		sure := m.Known.sure(p, m.Tick, m.StepMS)
		if score := 200 + min(300, 60*p.Good)*sure/1000 - m.effort(distance(from, p.At))/4; score > most || score == most && score > 0 && id < name {
			best, name, most = p, id, score
		}
	}
	if best == nil {
		return
	}
	at, within := best.At, 1.5
	if best.Stood != nil {
		at, within = *best.Stood, 0.3
	}
	add(most, Idea{Verb: Return, Thing: name, Kind: best.Kind, Why: "It remembers that something good came of the " + plain(best.Kind) + " there."},
		contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}})
}

type adder func(score int, idea Idea, action contracts.ActionParams)

// about thinks of what to do with one thing in sight.
func (m *Mind) about(o contracts.Observation, t thing, add adder) {
	c := m.Character
	kind := m.Known.Kinds[t.kind]
	if kind == nil {
		kind = &Kind{First: m.Tick}
	}
	untried := func(v Verb) bool { return kind.Tried[v] == "" }
	// How new this kind is to it: 1000 for one it never went near.
	fresh := 1000 / (1 + 2*kind.Met + len(kind.Tried))
	name := plain(t.kind)
	// The patient stay a while with what they came to see for the first time.
	// For a still sight, time spent watching it from afar counts too.
	const firstLook, stay = 4000, 8000
	looked := kind.Stays * stay
	if !t.alive() {
		looked += kind.Times[Watch] * firstLook
	}
	if t.id == m.Known.Beside && m.Known.Places[t.id] != nil && looked < 28*c.Patient {
		add(150+c.Patient/2, Idea{Verb: Stay, Thing: t.id, Kind: t.kind, Why: "It stays with the " + name + " for a while."},
			contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: stay}})
	}
	if t.trust() != "" {
		m.company(t, add)
		return
	}
	// A big thing is beside it though its middle is far.
	if !m.atHand(t) {
		// The careful watch a strange thing before they go near it.
		watched := int(int64(m.Tick-kind.First) * m.StepMS)
		if t.alive() && kind.runs() {
			// It cannot catch these. The playful make a dash for one all the same,
			// until it is plain who is faster, and now and then again.
			add(c.Playful*3/4/(1+kind.Times[Follow]/4)-150-m.effort(t.cm), Idea{Verb: Follow, Thing: t.id, Kind: t.kind, Why: "It makes a dash for the " + name + ", for fun."}, t.approach(2))
			// Otherwise it looks at them from where it is.
			if m.Known.Avoid[watching(t.id)] <= m.Tick && t.cm < 1500 {
				add(200+c.Curious/4+c.Playful/8-t.cm/10, Idea{Verb: Watch, Thing: t.id, Kind: t.kind, Why: "The " + name + " is faster, so it watches it from here."},
					contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 8000}})
			}
			return
		}
		if kind.Met == 0 && watched < 40*c.Careful {
			add(250+c.Careful/2-t.cm/20, Idea{Verb: Watch, Thing: t.id, Kind: t.kind, Why: "It does not know the " + name + " yet, and watches it from here."},
				contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: firstLook}})
			return
		}
		score := c.Curious*fresh/1000 - m.effort(t.cm)
		if p := m.Known.Places[t.id]; p == nil || p.Went == 0 {
			score += c.Curious / 5
		} else if m.Tick-p.Went < m.ticks(3_600_000) {
			score = 0 // it was just there
		}
		// What moves by itself draws the playful, before they know it.
		if t.alive() && kind.Met == 0 {
			score += c.Playful / 2
		}
		add(score, Idea{Verb: GoTo, Thing: t.id, Kind: t.kind, Why: "It wants to see the " + name + " up close."}, t.approach(t.standOff()))
		if t.alive() && kind.Met > 0 {
			add(c.Playful*3/4/(1+kind.Times[Follow]/4)-m.effort(t.cm), Idea{Verb: Follow, Thing: t.id, Kind: t.kind, Why: "It follows the " + name + " for fun."}, t.approach(2))
		}
		return
	}
	if t.kind == egg && kind.Times[SetDown] == 0 && m.View != nil && (spare(*m.View) > 0 || held(*m.View, egg) > 0) {
		add(460, Idea{Verb: PickUp, Thing: t.id, Kind: t.kind, Why: "An egg lies there, and it takes it along."},
			contracts.ActionParams{PickUpParams: &contracts.PickUpParams{TargetEntityID: t.entity.EntityID}})
	}
	if strings.HasPrefix(t.kind, curio) {
		if idea, p, ok := m.opens(&t); ok {
			add(900, idea, p)
		} else if kind.Times[SetDown] == 0 && m.View != nil && spare(*m.View) > 0 {
			// Until it has set one of them down somewhere: then that is where they are.
			add(420+c.Playful/8, Idea{Verb: PickUp, Thing: t.id, Kind: t.kind, Why: "It likes the " + name + ", and takes it along."},
				contracts.ActionParams{PickUpParams: &contracts.PickUpParams{TargetEntityID: t.entity.EntityID}})
		}
	}
	if t.entity != nil && slices.Contains(t.entity.Affordances, contracts.ActionKindInspect) && untried(Inspect) {
		add(c.Curious+150, Idea{Verb: Inspect, Thing: t.id, Kind: t.kind, Why: "It takes a close look at the " + name + "."},
			contracts.ActionParams{InspectParams: &contracts.InspectParams{TargetEntityID: t.entity.EntityID}})
	}
	if t.water != nil {
		if untried(Drink) && t.canTaste(o) {
			add(c.Curious*3/4-c.Careful/5+100, Idea{Verb: Drink, Thing: t.id, Kind: t.kind, Why: "It wonders whether this water is good to drink."},
				contracts.ActionParams{DrinkParams: &contracts.DrinkParams{Source: &contracts.WaterSource{BodyID: t.water.BodyID, Cell: t.water.Nearest}}})
		}
		if p := m.Known.Places[t.id]; t.water.Cast != nil && (p == nil || p.Casts < barrenAfter || p.Bites > 0) {
			// The patient sit longer with a line in the water.
			score, why := 150+c.Patient/3-10*kind.Times[Fish]%200, "It fishes for a while."
			if untried(Fish) {
				score, why = c.Curious+200, "It wonders what comes of throwing the line into the water."
			}
			add(score, Idea{Verb: Fish, Thing: t.id, Kind: t.kind, Why: why}, contracts.ActionParams{FishParams: &contracts.FishParams{ItemType: rod, Source: contracts.WaterSource{BodyID: t.water.BodyID, Cell: *t.water.Cast}}})
		}
		return
	}
	// It tastes all kinds of things, but it does not bite what lives.
	if untried(Eat) && !t.alive() && t.canTaste(o) {
		p := &contracts.EatParams{}
		if t.entity != nil {
			p.TargetEntityID = &t.entity.EntityID
		} else {
			p.SceneryID = &t.scenery.ID
		}
		score, by, why := m.taste(t.kind, c.Curious/2-c.Careful/4+60, "It wonders whether the "+name+" is good to eat.")
		add(score, Idea{Verb: Eat, Thing: t.id, Kind: t.kind, Layer: by, Why: why}, contracts.ActionParams{EatParams: p})
	}
	if kind.Tried[Eat] == Good && m.peckish() && t.canTaste(o) && (len(t.products()) > 0 || t.scenery == nil) {
		p := &contracts.EatParams{}
		if t.entity != nil {
			p.TargetEntityID = &t.entity.EntityID
		} else {
			p.SceneryID = &t.scenery.ID
		}
		add(420, Idea{Verb: Eat, Thing: t.id, Kind: t.kind, Why: "It likes " + name + "."}, contracts.ActionParams{EatParams: p})
	}
	if t.offersGather() && (untried(Gather) || kind.Tried[Gather] == Good) {
		p := t.harvest(o, nil)
		if p == nil {
			return
		}
		score, idea := (c.Curious*3/5+100)/(1+kind.Times[Gather]), Idea{Verb: Gather, Thing: t.id, Kind: t.kind, Why: "It takes something from the " + name + " along."}
		if h := m.Known.mayGive(t.kind); h != nil && untried(Gather) {
			score, idea.Layer, idea.Why = score+200, h.Layer, "It supposes that one gets "+plain(h.Guess.Items[0])+" from the "+name+"."
		}
		add(score, idea, contracts.ActionParams{GatherParams: p})
	}
}

// taste tips the wish to taste a kind it never tried by what it supposes of
// it. A no makes it less likely and not impossible: a rule can be wrong, and
// only a try can tell.
func (m *Mind) taste(kind string, score int, why string) (int, Layer, string) {
	if m.ponders(kind) {
		return 0, BuiltIn, why
	}
	switch says, by := m.Known.supposes(kind); says {
	case Food:
		return score + 250, by, "It supposes that " + plain(kind) + " is good to eat."
	case NotFood:
		// Its own rule it puts to the test now and then. A few bad tastes say
		// little about a family with many kinds in it.
		if by == Experience && m.Tick-m.Known.Tested[m.Known.sort(kind)] > m.ticks(6*3_600_000) {
			return score, by, "Such things are not good to eat, as far as it knows. It makes sure with " + plain(kind) + "."
		}
		return score - 300, BuiltIn, why
	}
	return score, BuiltIn, why
}

// peckish is some while after its last meal. Its body does not hunger yet, so
// it eats for the taste of it.
func (m *Mind) peckish() bool { return m.Tick-m.Known.Fed > m.ticks(90*60_000) }

// effort is what a walk costs. The careful like far places less.
func (m *Mind) effort(cm int) int { return cm * (200 + m.Character.Careful) / 2500 }

func (t thing) approach(within float64) contracts.ActionParams {
	p := &contracts.MoveToParams{ArriveWithinMeters: &within}
	if t.entity != nil {
		p.TargetEntityID = &t.entity.EntityID
	} else {
		at := t.at
		p.Position = &at
	}
	return contracts.ActionParams{MoveToParams: p}
}

// is says in a word what sort of thing it looks like.
func (t thing) is() string {
	switch {
	case t.water != nil:
		return "water"
	case t.alive():
		return "animal"
	case t.entity != nil && (t.entity.Growth != nil || t.entity.PlantCondition != nil), t.scenery != nil && t.scenery.Stage != nil:
		return "plant"
	case t.entity != nil:
		return "thing"
	}
	return "part of the landscape"
}

// A wide object can be in reach while its middle is still metres away.
// Its edges are invisible to the mind, but what it can take is not.
func (m *Mind) atHand(t thing) bool {
	return t.cm <= near || t.id == m.Known.Beside || t.inReach()
}

func (t thing) inReach() bool {
	return t.scenery != nil && t.scenery.Clearable || t.offersGather() || len(t.products()) > 0
}

// It can reach farther with its hands than with its mouth. At the bank,
// count to the water itself, not the top of the block it fills.
func (t thing) canTaste(o contracts.Observation) bool {
	if t.water != nil {
		return distance(o.Self.Transform.Position, middle(o, t.open())) < 150
	}
	return t.cm < 150
}

// Leave room for the bulk of a wreck or a pile. Walking to its middle
// would put the creature inside it.
func (t thing) standOff() float64 {
	if t.scenery != nil && t.scenery.Stage == nil {
		return 2.4
	}
	return 1.2
}

// tool is what it takes in hand to take something from an animal: what it has
// made for cutting. An animal lets it have nothing otherwise.
func (t thing) tool(o contracts.Observation) *contracts.Slug {
	if !t.alive() || o.Self.Inventory == nil {
		return nil
	}
	var best *contracts.Slug
	for _, s := range o.Self.Inventory.Items {
		if name := string(s.ItemType); strings.HasPrefix(name, "tool.") && name != flute && name != drum && name != rod && (best == nil || name == "tool.knife") {
			best = &s.ItemType
		}
	}
	return best
}

func (t thing) alive() bool { return t.entity != nil && t.entity.Animal != nil }

func (t thing) offersGather() bool {
	if t.entity != nil {
		return t.entity.Gatherable != nil && *t.entity.Gatherable
	}
	return t.scenery != nil && t.scenery.Gatherable
}

func (t thing) products() []contracts.PlantProduct {
	if t.entity != nil {
		return t.entity.Products
	}
	if t.scenery == nil {
		return nil
	}
	return t.scenery.Products
}

// pack thinks of what to do with the things it carries.
func (m *Mind) pack(o contracts.Observation, add adder) {
	if o.Self.Inventory == nil {
		return
	}
	c := m.Character
	for _, item := range o.Self.Inventory.Items {
		kind := m.Known.Kinds[string(item.ItemType)]
		name := plain(string(item.ItemType))
		slug := item.ItemType
		tried := func(v Verb) bool { return kind != nil && kind.Tried[v] != "" }
		if tried(Eat) && kind.Tried[Eat] == Good && m.peckish() {
			add(400, Idea{Verb: Eat, Kind: string(slug), Why: "It likes " + name + ", and has some."}, contracts.ActionParams{EatParams: &contracts.EatParams{ItemType: &slug}})
		} else if !tried(Eat) {
			score, by, why := m.taste(string(slug), c.Curious*3/5-c.Careful/6+80, "It has "+name+" and wonders whether it is good to eat.")
			add(score, Idea{Verb: Eat, Kind: string(slug), Layer: by, Why: why}, contracts.ActionParams{EatParams: &contracts.EatParams{ItemType: &slug}})
		} else if !tried(Drink) && kind.Tried[Eat] != Good {
			add(c.Curious/4, Idea{Verb: Drink, Kind: string(slug), Why: "It has " + name + " and wonders whether it is good to drink."},
				contracts.ActionParams{DrinkParams: &contracts.DrinkParams{ItemType: &slug}})
		}
	}
}

// elsewhere thinks of going to a part of the island it has not seen lately.
func (m *Mind) elsewhere(o contracts.Observation, seen []thing, add adder) {
	c := m.Character
	from := o.Self.Transform.Position
	here := square(from)
	// The longer nothing was new, the farther it will go for it.
	bored := min(c.Curious/2, int(int64(m.Tick-m.Known.News)*m.StepMS/60_000)*c.Curious/40)
	fresh := false // there is somewhere in sight it has not been lately
	var asked []string
	toward := func(at contracts.Vec3, within float64) {
		name := square(at)
		cm := distance(from, at)
		if name == here || cm < 200 || slices.Contains(asked, name) || m.Known.Avoid[name] > m.Tick {
			return
		}
		asked = append(asked, name)
		news, why := 1000, "It has never been over there."
		if last, been := m.Known.Been[name]; been {
			hours := int(int64(m.Tick-last) * m.StepMS / 3_600_000)
			if hours == 0 {
				return
			}
			news, why = min(700, hours*60), "It has not been over there for a while."
		}
		fresh = true
		add(c.Curious*news/2000+c.Playful/10+bored-m.effort(cm), Idea{Verb: Wander, Thing: name, Why: why},
			contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}})
	}
	for _, t := range seen {
		toward(t.at, 1.5)
	}
	// Or simply that way, as far as it can see and a little farther. It does
	// not know what is there, so it is content to come near.
	for i := range 12 {
		toward(ahead(from, i), 4)
	}
	for _, b := range o.Blocks.Nearest {
		toward(corner(o, b.B), 1.5)
	}
	// The ground at its feet, for when nothing else can be reached.
	for _, b := range o.Blocks.Nearby {
		if b.B.Y == o.Blocks.Cell.Y-1 {
			toward(corner(o, b.B), 0.3)
		}
	}
	if fresh {
		return
	}
	// All of it is familiar. It keeps one way through known land until there
	// is something new, and turns only where it cannot go on.
	for range 12 {
		at, within := ahead(from, m.Known.Heading), 4.0
		if name := square(at); m.Known.Avoid[name] <= m.Tick {
			add(60+bored, Idea{Verb: Wander, Thing: name, Why: "It knows this place by now, and goes on."},
				contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}})
			return
		}
		m.Known.Heading = m.chance(12)
	}
}

// ahead is a place 12 m away in one of 12 directions.
func ahead(from contracts.Vec3, heading int) contracts.Vec3 {
	sin, cos := math.Sincos(float64(heading) * math.Pi / 6)
	return contracts.Vec3{X: from.X + 12*cos, Y: from.Y, Z: from.Z + 12*sin}
}

// plain is a kind's name as it would say it.
func plain(kind string) string {
	group, name, ok := strings.Cut(kind, ".")
	if !ok {
		return kind
	}
	name = strings.NewReplacer("_", " ", ".", " ").Replace(name)
	small := strings.HasSuffix(name, " small")
	name = strings.TrimSuffix(name, " small")
	// The world names a tree after its fruit. To the creature those are two things.
	if (group == "scenery" || group == "flora") && (name == "round" || name == "apple" || name == "plum") {
		name += " tree"
	}
	if small {
		name = "small " + name
	}
	if group == "seed" {
		name += " seed"
	}
	return name
}
