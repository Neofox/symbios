package mind

import (
	"maps"
	"math"
	"slices"

	"symbios/generated/go/contracts"
)

// Known is what the mind has lived: the kinds of things it has met and what
// came of trying them, and where it has been. Step 5 makes a memory of it.
type Known struct {
	Kinds  map[string]*Kind          `json:"kinds"`
	Been   map[string]contracts.Tick `json:"been"`   // squares of ground, by when it was last there
	Went   map[string]contracts.Tick `json:"went"`   // the things it went to, by when
	Beside string                    `json:"beside"` // the thing it went to last, while it stays there
	Avoid  map[string]contracts.Tick `json:"avoid"`  // things that did not work, until when it leaves them
	Rested contracts.Tick            `json:"rested"` // when it last rested or slept
	Dozed  contracts.Tick            `json:"dozed"`  // how long its body has waited for it
	News   contracts.Tick            `json:"news"`   // when it last came upon something new
	// Heading is the way it goes, of 12 round the compass, when all in sight
	// is familiar.
	Heading int `json:"heading"`
	// Unsaved is what it saw at ticks the world has not saved yet.
	Unsaved []glimpse `json:"unsaved"`
	// Doubted is what it saw last before the world stopped. The world went on
	// from an earlier tick, and what lies after that one never was.
	Doubted []glimpse `json:"doubted"`
}

// Kind is what it knows of one kind of thing.
type Kind struct {
	First contracts.Tick  `json:"first"` // when it first saw one
	Last  contracts.Tick  `json:"last"`
	Met   int             `json:"met"`   // how often it went to one
	Tried map[Verb]Result `json:"tried"` // the last result of each thing it did with one
	Times map[Verb]int    `json:"times"`
}

// glimpse is what one look leaves behind.
type glimpse struct {
	Tick   contracts.Tick `json:"tick"`
	Kinds  []string       `json:"kinds"`
	Square string         `json:"square"`
}

// Verb is something it can do with a thing.
type Verb string

// Result is what came of it: Good, or the world's reason.
type Result string

// Good means that it worked.
const Good Result = "good"

func newKnown() Known {
	return Known{Kinds: map[string]*Kind{}, Been: map[string]contracts.Tick{}, Went: map[string]contracts.Tick{}, Avoid: map[string]contracts.Tick{}, Unsaved: []glimpse{}, Doubted: []glimpse{}}
}

// glimpse notes what a look showed. It counts once the world has saved it.
func (k *Known) glimpse(o contracts.Observation, saved contracts.Tick) {
	g := glimpse{Tick: o.Tick, Square: square(o.Self.Transform.Position)}
	for _, t := range things(o) {
		if !slices.Contains(g.Kinds, t.kind) {
			g.Kinds = append(g.Kinds, t.kind)
		}
	}
	k.Unsaved = append(k.Unsaved, g)
	k.keepSaved(saved)
}

func (k *Known) keepSaved(saved contracts.Tick) {
	k.Unsaved = k.keep(k.Unsaved, saved)
}

// keep makes knowledge of what it saw up to tick saved, and returns the rest.
func (k *Known) keep(seen []glimpse, saved contracts.Tick) []glimpse {
	n := 0
	for ; n < len(seen) && seen[n].Tick <= saved; n++ {
		g := seen[n]
		if _, been := k.Been[g.Square]; !been {
			k.News = g.Tick
		}
		k.Been[g.Square] = g.Tick
		for _, name := range g.Kinds {
			kind := k.kind(name, g.Tick)
			kind.Last = max(kind.Last, g.Tick)
		}
	}
	return append([]glimpse{}, seen[n:]...)
}

// doubt sets aside what the world had not saved when it stopped. If it is in
// doubt already, the older doubts are settled first, by the same news.
func (k *Known) doubt() {
	k.Doubted, k.Unsaved = append(k.Doubted, k.Unsaved...), []glimpse{}
}

// settle ends the doubt: the world went on from tick from.
func (k *Known) settle(from contracts.Tick) {
	k.keep(k.Doubted, from)
	k.Doubted = []glimpse{}
}

func (k *Known) kind(name string, now contracts.Tick) *Kind {
	kind := k.Kinds[name]
	if kind == nil {
		k.News = now
		kind = &Kind{First: now, Last: now, Tried: map[Verb]Result{}, Times: map[Verb]int{}}
		k.Kinds[name] = kind
	}
	return kind
}

// learn keeps what came of an idea.
func (k *Known) learn(i Idea, came Result, now, wait contracts.Tick) {
	if i.Verb == Rest || i.Verb == Sleep {
		k.Rested = now
	}
	if came != Good && i.Thing != "" && came != Result(contracts.ActionReasonCodeNotFood) && came != Result(contracts.ActionReasonCodeNotDrink) {
		k.Avoid[i.Thing] = now + wait
	}
	switch i.Verb {
	case GoTo, Follow, Wander:
		k.Beside = ""
		if i.Verb == GoTo && came == Good {
			k.Beside, k.Went[i.Thing] = i.Thing, now
		}
	}
	if i.Verb == Wander && came == Good {
		k.Been[i.Thing] = now // it came as near as it could
	}
	maps.DeleteFunc(k.Avoid, func(_ string, until contracts.Tick) bool { return until <= now })
	if i.Kind == "" || i.Verb == Watch || i.Verb == Stay {
		return
	}
	kind := k.kind(i.Kind, now)
	if kind.Tried[i.Verb] == "" {
		k.News = now
	}
	kind.Tried[i.Verb], kind.Times[i.Verb] = came, kind.Times[i.Verb]+1
	if i.Verb == GoTo && came == Good {
		kind.Met++
	}
}

// squareMeters is how finely it knows where it has been.
const squareMeters = 4

func square(p contracts.Vec3) string {
	return squareName(int(math.Floor(p.X/squareMeters)), int(math.Floor(p.Z/squareMeters)))
}
