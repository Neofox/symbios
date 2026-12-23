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
)

// Idea is something it thought of doing, and why.
type Idea struct {
	Verb  Verb   `json:"verb"`
	Thing string `json:"thing,omitzero"` // the one thing it is about
	Kind  string `json:"kind,omitzero"`  // what kind of thing that is
	Why   string `json:"why"`            // for the record, in its own plain words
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
		out = append(out, thing{id: string(s.ID), kind: string(s.Kind), at: s.Position, cm: distance(from, s.Position), scenery: s})
	}
	for i := range o.Water {
		w := &o.Water[i]
		out = append(out, thing{id: string(w.BodyID), kind: "water." + string(w.Kind), at: corner(o, w.Nearest), cm: int(w.DistanceMeters * 100), water: w})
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
	add := func(score int, idea Idea, action contracts.ActionParams) {
		if score > 0 {
			options = append(options, option{idea, action, score + m.chance(120)})
		}
	}
	if night(o) {
		m.do(Idea{Verb: Sleep, Why: "It is dark."}, contracts.ActionParams{SleepParams: &contracts.SleepParams{MaxDurationMillis: new(int64(20 * 60_000))}}, o)
		return
	}
	seen := things(o)
	for _, t := range seen {
		if m.Known.Avoid[t.id] <= m.Tick {
			m.about(t, add)
		}
	}
	m.pack(o, add)
	m.elsewhere(o, seen, add)

	// It rests the more willingly the longer it has been up.
	c := m.Character
	up := int(int64(m.Tick-m.Known.Rested) * m.StepMS / 60_000)
	add(min(up*25, 700), Idea{Verb: Rest, Why: "It has been up for a while."},
		contracts.ActionParams{RestParams: &contracts.RestParams{DurationMillis: 20_000 + 60*int64(c.Patient)}})
	if len(options) == 0 {
		add(1, Idea{Verb: Rest, Why: "Nothing comes to mind."}, contracts.ActionParams{RestParams: &contracts.RestParams{DurationMillis: 5000 + 20*int64(c.Patient)}})
	}
	best := slices.MaxFunc(options, func(a, b option) int { return a.score - b.score })
	m.do(best.idea, best.action, o)
}

// night is when the sun is down, though dawn may be near.
func night(o contracts.Observation) bool {
	t := o.Environment.TimeOfDay
	return o.Environment.Daylight < 0.02 && (t > 0.5 || t < 0.22)
}

type adder func(score int, idea Idea, action contracts.ActionParams)

// about thinks of what to do with one thing in sight.
func (m *Mind) about(t thing, add adder) {
	c := m.Character
	kind := m.Known.Kinds[t.kind]
	if kind == nil {
		kind = &Kind{First: m.Tick}
	}
	untried := func(v Verb) bool { return kind.Tried[v] == "" }
	// How new this kind is to it: 1000 for one it never went near.
	fresh := 1000 / (1 + 2*kind.Met + len(kind.Tried))
	name := plain(t.kind)
	// The patient stay a while with what they came to see.
	if t.id == m.Known.Beside && int(int64(m.Tick-m.Known.Went[t.id])*m.StepMS) < 150*c.Patient {
		add(150+c.Patient/2, Idea{Verb: Stay, Thing: t.id, Kind: t.kind, Why: "It stays with the " + name + " for a while."},
			contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 8000}})
	}
	// A big thing is beside it though its middle is far.
	if t.cm > near && t.id != m.Known.Beside {
		// The careful watch a strange thing before they go near it.
		watched := int(int64(m.Tick-kind.First) * m.StepMS)
		if kind.Met == 0 && watched < 60*c.Careful {
			add(250+c.Careful/2-t.cm/20, Idea{Verb: Watch, Thing: t.id, Kind: t.kind, Why: "It does not know the " + name + " yet, and watches it from here."},
				contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 4000}})
			return
		}
		score := c.Curious*fresh/1000 - m.effort(t.cm)
		if last, went := m.Known.Went[t.id]; !went {
			score += c.Curious / 5
		} else if m.Tick-last < m.ticks(3_600_000) {
			score = 0 // it was just there
		}
		add(score, Idea{Verb: GoTo, Thing: t.id, Kind: t.kind, Why: "It wants to see the " + name + " up close."}, t.approach(1.2))
		if t.entity != nil && t.entity.Animal != nil && kind.Met > 0 {
			add(c.Playful*3/4/(1+kind.Times[Follow]/4)-m.effort(t.cm), Idea{Verb: Follow, Thing: t.id, Kind: t.kind, Why: "It follows the " + name + " for fun."}, t.approach(2))
		}
		return
	}
	if t.entity != nil && slices.Contains(t.entity.Affordances, contracts.ActionKindInspect) && untried(Inspect) {
		add(c.Curious+150, Idea{Verb: Inspect, Thing: t.id, Kind: t.kind, Why: "It takes a close look at the " + name + "."},
			contracts.ActionParams{InspectParams: &contracts.InspectParams{TargetEntityID: t.entity.EntityID}})
	}
	if t.water != nil {
		if untried(Drink) {
			add(c.Curious*3/4-c.Careful/5+100, Idea{Verb: Drink, Thing: t.id, Kind: t.kind, Why: "It wonders whether this water is good to drink."},
				contracts.ActionParams{DrinkParams: &contracts.DrinkParams{Source: &contracts.WaterSource{BodyID: t.water.BodyID, Cell: t.water.Nearest}}})
		}
		return
	}
	if untried(Eat) {
		p := &contracts.EatParams{}
		if t.entity != nil {
			p.TargetEntityID = &t.entity.EntityID
		} else {
			p.SceneryID = &t.scenery.ID
		}
		add(c.Curious/2-c.Careful/4+60, Idea{Verb: Eat, Thing: t.id, Kind: t.kind, Why: "It wonders whether the " + name + " is good to eat."}, contracts.ActionParams{EatParams: p})
	}
	if t.offersGather() && (untried(Gather) || kind.Tried[Gather] == Good) {
		p := &contracts.GatherParams{}
		if t.entity != nil {
			p.TargetEntityID = &t.entity.EntityID
		} else {
			p.SceneryID = &t.scenery.ID
		}
		if products := t.products(); len(products) > 0 {
			p.ItemType = &products[0].ItemType
		}
		add((c.Curious*3/5+100)/(1+kind.Times[Gather]), Idea{Verb: Gather, Thing: t.id, Kind: t.kind, Why: "It takes something from the " + name + " along."}, contracts.ActionParams{GatherParams: p})
	}
}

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
		if !tried(Eat) {
			add(c.Curious*3/5-c.Careful/6+80, Idea{Verb: Eat, Kind: string(slug), Why: "It has " + name + " and wonders whether it is good to eat."},
				contracts.ActionParams{EatParams: &contracts.EatParams{ItemType: &slug}})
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
	name = strings.ReplaceAll(name, "_", " ")
	if small, ok := strings.CutSuffix(name, " small"); ok {
		name = "small " + small
	}
	if group == "seed" {
		name += " seed"
	}
	return name
}
