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

// Known is the mind's memory (C8). It has three parts that forget each in its
// own way:
//
//   - Kinds is what it has learned of each kind of thing. It lasts.
//   - Places are the single things it remembers, and where. What it has not
//     seen for a while grows uncertain, and is let go in the end.
//   - Moments are what happened to it. Those that mattered stay. The ordinary
//     ones fade while it sleeps, and leave behind what they taught, in Kinds.
//
// Each part has room for much, but not for everything.
type Known struct {
	Kinds   map[string]*Kind          `json:"kinds"`
	Places  map[string]*Place         `json:"places"`
	Moments []Moment                  `json:"moments"` // in order
	Rules   map[string]*Rule          `json:"rules"`   // rules of thumb (learn.go)
	Skills  map[string]*Skill         `json:"skills"`  // by the recipe of their last step
	Plan    *Plan                     `json:"plan,omitzero"`
	Hunches map[string]*Hunch         `json:"hunches"`         // what it only supposes (think.go)
	Tested  map[string]contracts.Tick `json:"tested"`          // families, by when it last tasted a new kind of one
	Bygone  map[string]bool           `json:"bygone"`          // things it put together already
	Trail   []string                  `json:"trail"`           // the items it came by last, in order
	Jobs    map[string]*Job           `json:"jobs"`            // what it left in a station, by the station
	Ground  map[string]Ground         `json:"ground"`          // where it last saw each kind of ground
	Built   map[string]bool           `json:"built,omitzero"`  // the cells of the blocks it laid itself
	Caught  map[string]int            `json:"caught,omitzero"` // what hung on its line, and how often
	Charts  []string                  `json:"charts,omitzero"` // what stands on the maps that it has not followed
	// Scaffold is the pile of blocks that it put under its feet, from the ground up.
	Scaffold []contracts.BlockPos      `json:"scaffold,omitzero"`
	Stranded int                       `json:"stranded,omitzero"` // how often in a row it could not come down from it
	Been     map[string]contracts.Tick `json:"been"`              // squares of ground, by when it was last there
	Avoid    map[string]contracts.Tick `json:"avoid"`             // things that did not work, until when it leaves them

	Beside string         `json:"beside"` // the thing it went to last, while it stays there
	Hoped  bool           `json:"hoped"`  // it came back there for what it remembered of it
	Rested contracts.Tick `json:"rested"` // when it last rested or slept
	Dozed  contracts.Tick `json:"dozed"`  // how long its body has waited for it
	Fed    contracts.Tick `json:"fed"`    // when it last ate something good
	News   contracts.Tick `json:"news"`   // when it last came upon something new
	Dreamt contracts.Tick `json:"dreamt"` // when it last slept over its memories
	// Walled counts the walks in a row that found no way.
	// It stood at WalledAt when that began, and counts until it has got away.
	Walled   int            `json:"walled,omitzero"`
	WalledAt contracts.Vec3 `json:"walledAt,omitzero"`
	// Heading is the way it goes, of 12 round the compass, when all in sight
	// is familiar.
	Heading int `json:"heading"`

	// Unsaved is what it saw at ticks the world has not saved yet.
	Unsaved []glimpse `json:"unsaved"`
	// Doubted is what it saw last before the world stopped. The world went on
	// from an earlier tick, and what lies after that one never was.
	Doubted []glimpse `json:"doubted"`
}

// The room in its memory.
const (
	roomKinds   = 400
	roomPlaces  = 300
	roomMoments = 200
	roomBeen    = 1500
	roomRules   = 300
	roomBuilt   = 5000
)

// Kind is what it knows of one kind of thing.
type Kind struct {
	First   contracts.Tick  `json:"first"` // when it first saw one
	Last    contracts.Tick  `json:"last"`
	Met     int             `json:"met"`              // how often it went to one
	Tried   map[Verb]Result `json:"tried"`            // the last result of each thing it did with one
	Times   map[Verb]int    `json:"times"`            // how often it did it
	Well    map[Verb]int    `json:"well"`             // how often that went well
	Asked   bool            `json:"asked,omitzero"`   // it has asked whether this kind is food
	Noticed bool            `json:"noticed,omitzero"` // and whether to break off for it
	Stays   int             `json:"stays,omitzero"`   // how often it stayed a moment with one, to get to know it
	// What sort of thing it is by its looks, and what it has seen on one.
	Is  string   `json:"is,omitzero"`
	Has []string `json:"has,omitzero"`
	// Fades says that it has seen one go off in its pack.
	Fades bool `json:"fades,omitzero"`
}

// Place is one thing, where it is, and how it was when last seen.
type Place struct {
	Kind string         `json:"kind"`
	At   contracts.Vec3 `json:"at"`
	Seen contracts.Tick `json:"seen"`
	Went contracts.Tick `json:"went,omitzero"` // when it last went there
	// Stood is where it stood when it was beside it. That is how it finds back:
	// near it in a straight line may be the wrong side of a wall.
	Stood *contracts.Vec3 `json:"stood,omitzero"`
	Good  int             `json:"good"`         // how often something good came of it
	Had   []string        `json:"had,omitzero"` // what there was to take from it
	Is    string          `json:"is,omitzero"`
	Moves bool            `json:"moves,omitzero"`
	Bed   bool            `json:"bed,omitzero"` // one can sleep in it
	// Own is what it made there itself: a bed it has sown, or a building. It
	// does not look for these among the things it sees.
	Own bool `json:"own,omitzero"`
	// Before says that it knows this from another island and has not seen it here.
	Before bool `json:"before,omitzero"`
	// Shows is that one can see what there is to take, as with a bush and not
	// with a quarry.
	Shows bool `json:"shows,omitzero"`
	// When it took PickedItem there, whether it has seen it bare since, and
	// whether it was found bare long after it should have been back.
	Picked     contracts.Tick `json:"picked,omitzero"`
	PickedItem string         `json:"pickedItem,omitzero"`
	Bared      bool           `json:"bared,omitzero"`
	BareFor    contracts.Tick `json:"bareFor,omitzero"` // how long after, when last seen bare
	Failed     bool           `json:"failed,omitzero"`
	// Hidden is that it stood at this water and did not see it, the last time.
	Hidden bool `json:"hidden,omitzero"`
	// Casts is how often it threw its line into this water, and Bites how often
	// something hung on it.
	Casts int `json:"casts,omitzero"`
	Bites int `json:"bites,omitzero"`
	// Wide is the most blocks of its surface that it has seen at once, and Ice
	// when it saw it frozen, if it was at its last look.
	Wide int            `json:"wide,omitzero"`
	Ice  contracts.Tick `json:"ice,omitzero"`
	// Box is that one can put things in it. Inside says that it has looked, and
	// Store and Room are what it saw: what was in it, and how many places were free.
	Box    bool    `json:"box,omitzero"`
	Inside bool    `json:"inside,omitzero"`
	Store  []Stack `json:"store,omitzero"`
	Room   int     `json:"room,omitzero"`
	Read   bool    `json:"read,omitzero"` // it has read what stands on it
	// Named is what an animal is called, and Trust how it is towards it.
	Named string                `json:"named,omitzero"`
	Trust contracts.AnimalTrust `json:"trust,omitzero"`
	// Of something old: how many of its parts are built up again, of how many,
	// and what the next one takes.
	Stage  int64   `json:"stage,omitzero"`
	Stages int64   `json:"stages,omitzero"`
	Wants  []Stack `json:"wants,omitzero"`
	Hint   string  `json:"hint,omitzero"` // what it saw there of how the next part was once made
	// Of a boat that trades: what it gives for all that it wants. It counts as
	// something with one part.
	Gives []Stack `json:"gives,omitzero"`
}

// Ground is a spot of some kind of ground.
type Ground struct {
	At   contracts.Vec3 `json:"at"`
	Seen contracts.Tick `json:"seen"`
}

// Moment is something that happened to it.
type Moment struct {
	Tick   contracts.Tick `json:"tick"`
	Verb   Verb           `json:"verb"`
	Kind   string         `json:"kind,omitzero"`
	Thing  string         `json:"thing,omitzero"`
	Came   Result         `json:"came"`
	Weight int            `json:"weight"` // how much it mattered, from 0 to 1000
}

// Results that only the mind itself can come to.
const (
	// Good means that it worked.
	Good Result = "good"
	// Gone means that a remembered thing was not there.
	Gone Result = "gone"
	// Bare means that it was there, with nothing left to take.
	Bare Result = "bare"
	// GotAway means that it was faster.
	GotAway Result = "got_away"
	// Learned means that it can do this from now on.
	Learned Result = "learned"
)

// mattered is the weight from which a moment does not fade with time.
const mattered = 500

// glimpse is what one look leaves behind.
type glimpse struct {
	Tick   contracts.Tick    `json:"tick"`
	Square string            `json:"square"`
	At     contracts.Vec3    `json:"at"`
	Beside string            `json:"beside,omitzero"` // what it had gone to
	Saw    map[string]Place  `json:"saw"`
	Ground map[string]Ground `json:"ground,omitzero"`
}

// own remembers a block that it laid. These it does not forget, as one knows
// one's own house, but there is an end to how many.
func (k *Known) own(cell string) {
	if k.Built == nil {
		k.Built = map[string]bool{}
	}
	if len(k.Built) < roomBuilt {
		k.Built[cell] = true
	}
}

// piled notes that it rose onto one more block, or came down by one. When it
// cannot come down that way it gives the pile up and climbs down as best it can.
func (k *Known) piled(idea Idea, came Result) {
	n := len(k.Scaffold)
	switch {
	case idea.Verb == Rise && came == Good:
		var at contracts.BlockPos
		if _, err := fmt.Sscanf(idea.Thing, "cell %d,%d,%d", &at.X, &at.Y, &at.Z); err == nil {
			k.Scaffold = append(k.Scaffold, at)
		}
	case idea.Verb == Sink && came == Good && n > 0:
		k.Scaffold, k.Stranded = k.Scaffold[:n-1], 0
	case idea.Verb == Sink && lived(Sink, came):
		// That it broke off by itself says nothing: it still stands up there.
		if k.Stranded++; k.Stranded < 3 {
			return
		}
		k.Stranded = 0
		for _, at := range k.Scaffold {
			k.own(cellName(at))
		}
		k.Scaffold = nil
	}
}

// Verb is something it can do with a thing.
type Verb string

// Result is what came of it: Good, or the world's reason.
type Result string

func newKnown() Known {
	return Known{Kinds: map[string]*Kind{}, Places: map[string]*Place{}, Moments: []Moment{}, Rules: map[string]*Rule{}, Skills: map[string]*Skill{}, Hunches: map[string]*Hunch{}, Tested: map[string]contracts.Tick{}, Bygone: map[string]bool{}, Trail: []string{}, Jobs: map[string]*Job{}, Ground: map[string]Ground{}, Been: map[string]contracts.Tick{},
		Avoid: map[string]contracts.Tick{}, Unsaved: []glimpse{}, Doubted: []glimpse{}}
}

// glimpse notes what a look showed. It counts once the world has saved it.
func (k *Known) glimpse(o contracts.Observation, saved contracts.Tick) {
	g := glimpse{Tick: o.Tick, At: o.Self.Transform.Position, Square: square(o.Self.Transform.Position), Beside: k.Beside, Saw: map[string]Place{}}
	// Beside changes when a walk ends. On the way, the place left behind
	// may still be in sight long after it has gone out of reach.
	if a := o.Self.Activity; a != nil && a.Kind == contracts.ActionKindMoveTo {
		g.Beside = ""
	}
	for _, t := range things(o) {
		p := Place{Kind: t.kind, At: t.at, Seen: o.Tick, Is: t.is()}
		if t.water == nil {
			for _, had := range t.products() {
				p.Had = append(p.Had, string(had.ItemType))
			}
		}
		if t.water != nil {
			p.Wide = int(t.water.CellsInRange)
			if t.water.Frozen != nil {
				p.Ice = max(1, o.Tick)
			}
		}
		if t.entity != nil {
			if p.Moves, p.Trust = t.entity.Animal != nil, t.trust(); p.Moves && t.entity.Animal.Name != nil {
				p.Named = *t.entity.Animal.Name
			}
			p.Bed = slices.Contains(t.entity.Affordances, contracts.ActionKindSleep)
			if r := t.entity.Restoration; r != nil {
				p.Stage, p.Stages, p.Wants = r.Stage, r.Stages, stacksOf(r.Wants)
				if t.entity.Hint != nil {
					p.Hint = *t.entity.Hint
				}
			}
			if b := t.entity.Trade; b != nil {
				p.Stages, p.Wants, p.Gives = 1, stacksOf(b.Wants), stacksOf(b.Gives)
				if len(b.Wants) == 0 {
					p.Stage = 1
				}
			}
			if p.Box = t.box(); t.entity.FreeSlots != nil {
				p.Inside, p.Room = true, int(*t.entity.FreeSlots)
				for _, i := range t.entity.Holds {
					p.Store = append(p.Store, Stack{string(i.ItemType), i.Quantity})
				}
			}
		}
		g.Saw[t.id] = p
	}
	for _, b := range o.Blocks.Nearest {
		if ground := string(b.Material); natural[ground] {
			if g.Ground == nil {
				g.Ground = map[string]Ground{}
			}
			g.Ground[ground] = Ground{corner(o, b.B), o.Tick}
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
		// Only one boat visits. Seeing it elsewhere also settles whether
		// it is still at the beach remembered from a previous visit.
		sawBoat := false
		for _, p := range g.Saw {
			if p.Gives != nil {
				sawBoat = true
				break
			}
		}
		maps.DeleteFunc(k.Places, func(id string, p *Place) bool {
			_, there := g.Saw[id]
			return p.Gives != nil && !there && (sawBoat || distance(g.At, p.At) <= sailedFrom)
		})
		maps.Copy(k.Ground, g.Ground)
		for _, id := range slices.Sorted(maps.Keys(g.Saw)) {
			now := g.Saw[id]
			products := len(now.Had) > 0
			kind := k.kind(now.Kind, g.Tick)
			kind.Last, kind.Is = max(kind.Last, g.Tick), now.Is
			for _, item := range now.Had {
				if !slices.Contains(kind.Has, item) && len(kind.Has) < 8 {
					kind.Has = append(kind.Has, item)
				}
			}
			if was := k.Places[id]; was != nil {
				now.Went, now.Good, now.Stood = was.Went, was.Good, was.Stood
				now.Casts, now.Bites, now.Wide = was.Casts, was.Bites, max(now.Wide, was.Wide)
				now.Shows, now.Read = was.Shows || products, was.Read
				if now.Hint == "" && now.Stage == was.Stage {
					now.Hint = was.Hint
				}
				if !now.Inside { // from afar it sees a chest and not what is in it
					now.Inside, now.Store, now.Room = was.Inside, was.Store, was.Room
				}
				now.Picked, now.PickedItem, now.Bared, now.BareFor, now.Failed = was.Picked, was.PickedItem, was.Bared, was.BareFor, was.Failed
				// Out of reach a laden tree looks just like a bare one.
				if products || id == g.Beside || distance(g.At, now.At) <= near || was.Stood != nil && distance(g.At, *was.Stood) <= 30 {
					k.watchReturn(&now, g.Tick)
				} else {
					now.Had = was.Had
				}
			} else {
				now.Shows = products
			}
			if (id == g.Beside || products) && !now.Moves && (!strings.HasPrefix(now.Kind, "water.") || distance(g.At, now.At) <= 2*near) {
				now.Stood = &g.At
			}
			k.Places[id] = &now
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
		kind = &Kind{First: now, Last: now, Tried: map[Verb]Result{}, Times: map[Verb]int{}, Well: map[Verb]int{}}
		k.Kinds[name] = kind
	}
	return kind
}

// learn keeps what came of an idea, and got is how its pack changed.
func (k *Known) learn(i Idea, came Result, got []Stack, now, wait contracts.Tick) {
	for _, g := range got {
		if g.Count > 0 {
			k.Trail = append(k.Trail, g.Item)
			k.Trail = k.Trail[max(0, len(k.Trail)-60):]
		}
	}
	if k.Plan != nil && came != Good && (i.Verb == GoTo || i.Verb == Return || i.Verb == Gather || i.Verb == Make || i.Verb == Dig || i.Verb.clears() || i.Verb == Collect) {
		k.Plan.Tries++
		k.Plan.Full = came == Result(contracts.ActionReasonCodeInventoryFull)
	}
	if i.Verb == Rest || i.Verb == Sleep {
		k.Rested = now
	}
	answered := came == Good || came == Result(contracts.ActionReasonCodeNotFood) || came == Result(contracts.ActionReasonCodeNotDrink)
	// Whatever did not work it leaves alone for a while, or it would try the
	// same for ever.
	if !answered {
		// Under a plan it makes room and tries again at once.
		if i.Verb != Make || came != Result(contracts.ActionReasonCodeInventoryFull) || k.Plan == nil {
			k.Avoid[i.about()] = now + wait
		}
		if i.Verb == Dig && came == Result(contracts.ActionReasonCodeInventoryFull) {
			k.Avoid[i.Kind] = now + wait // no other block of it fits into its pack either
		}
	}
	switch i.Verb {
	case GoTo, Follow, Wander, Return, Home:
		// Where it builds, a place on the other side of a wall is often no place at
		// all. That says nothing about being shut in.
		if came == Result(contracts.ActionReasonCodePathNotFound) && !strings.HasPrefix(i.Thing, besideCell) {
			k.Walled++
		}
	}
	place := k.Places[i.Thing]
	switch i.Verb {
	case GoTo, Follow, Wander, Return, Home:
		k.Beside = ""
		k.Hoped = came == Good && i.Verb == Return && place != nil && len(place.Had) > 0
		if came == Good && i.Kind != "" {
			k.Beside = i.Thing
		}
		if came == Good && place != nil {
			place.Went = now
		}
		if came == Good && i.Verb == Wander {
			k.Been[i.Thing] = now // it came as near as it could
		}
	case Rest:
		// A visit counts even when the seat was already within reach.
		if came == Good && place != nil {
			k.Beside, place.Went = i.Thing, now
		}
	case Eat, Drink, Gather:
		if came == Good && place != nil {
			place.Good++
		}
		if came == Good && i.Verb == Eat {
			k.Fed = now
		}
		if i.Verb == Gather && came == Good {
			for _, g := range got {
				if g.Count <= 0 {
					continue
				}
				k.saw(i.Kind, Gives, g.Item, true, now)
				if place != nil {
					place.Picked, place.PickedItem, place.Bared, place.BareFor, place.Failed = now, g.Item, false, 0, false
				}
			}
		}
	}
	if came == Good && (i.Verb == Dig || i.Verb.clears()) {
		says := Gives
		if i.Verb.clears() {
			says = Fells
			delete(k.Places, i.Thing)
		}
		for _, g := range got {
			if g.Count > 0 {
				k.saw(i.Kind, says, g.Item, true, now)
			}
		}
	}
	if came == Good && i.Verb == PickUp {
		delete(k.Places, i.Thing)
	}
	maps.DeleteFunc(k.Avoid, func(_ string, until contracts.Tick) bool { return until <= now })
	if !lived(i.Verb, came) {
		return
	}
	if i.Verb == Watch && place != nil {
		kind := k.kind(i.Kind, now)
		if place.Moves {
			// It has seen enough of it for now, and for the longer the better it knows
			// what that looks like.
			k.Avoid[watching(i.Thing)] = now + wait/2*contracts.Tick(min(6, 1+kind.Times[Watch]/5))
		}
		kind.Times[Watch]++
	}
	if i.Verb == Stay && i.Kind != "" {
		k.kind(i.Kind, now).Stays++
	}
	if i.Verb == Caress || i.Verb == Call {
		k.Avoid["stroke "+i.Thing] = now + 4*wait
	}
	if i.Kind == "" || i.Verb == Watch || i.Verb == Stay || i.Verb == Think {
		return
	}
	kind := k.kind(i.Kind, now)
	weight := k.weigh(kind, i.Verb, came)
	if kind.Tried[i.Verb] == "" {
		k.News = now
	}
	kind.Tried[i.Verb], kind.Times[i.Verb] = came, kind.Times[i.Verb]+1
	if came == Good {
		kind.Well[i.Verb]++
	}
	if i.Verb == GoTo && came == Good {
		kind.Met++
	}
	if i.Verb == Fish {
		return // a cast is only worth remembering for what hung on it
	}
	k.remember(Moment{Tick: now, Verb: i.Verb, Kind: i.Kind, Thing: i.Thing, Came: came, Weight: weight})
}

// watching is the name under which it leaves off watching a thing for a while.
func watching(id string) string { return "watch " + id }

// runs says that a kind has run away from it twice, and that it never got near one.
func (kind *Kind) runs() bool {
	return kind.Tried[GoTo] == GotAway && kind.Times[GoTo] >= 2 && kind.Well[GoTo] == 0 || kind.Tried[Follow] == GotAway && kind.Times[Follow]-kind.Well[Follow] >= 2
}

// lived says whether the creature did the thing at all, so that what came of it
// says something about the thing. A request that was too late, was withdrawn or
// never arrived says nothing. And of eating and drinking only the taste counts.
func lived(v Verb, came Result) bool {
	if came == Good {
		return true
	}
	switch v {
	case Eat:
		return came == Result(contracts.ActionReasonCodeNotFood)
	case Drink:
		// The world does not know the sea as a thing to drink from at all.
		return came == Result(contracts.ActionReasonCodeNotDrink) || came == Result(contracts.ActionReasonCodeUnknownTarget)
	}
	switch contracts.ActionReasonCode(came) {
	case "refused", contracts.ActionReasonCodeExpired, contracts.ActionReasonCodeStaleObservation, contracts.ActionReasonCodeBusy, contracts.ActionReasonCodeInterrupted,
		contracts.ActionReasonCodeSuperseded, contracts.ActionReasonCodeCancelledByIssuer, contracts.ActionReasonCodeWorldPaused, contracts.ActionReasonCodeInternalError:
		return false
	}
	return true
}

// weigh says how much a moment matters. What is new matters, more so if it is
// good, and what goes against all it knew of a kind matters most. What it has
// done many times matters little.
func (k *Known) weigh(kind *Kind, v Verb, came Result) int {
	times, well := kind.Times[v], kind.Well[v]
	switch {
	case times == 0 && came == Good && (v == Eat || v == Drink):
		return 900
	case came == Good && (v == Inscribe || v == Play || v == Post):
		return max(400, 700-50*times) // what it made of its own mind
	case times >= 2 && (came == Good && well == 0 || came != Good && well == times):
		return 700 // it had always gone the other way
	case times == 0 && came == Good && v == Make:
		return 800
	case times == 0 && came == Good && v == GoTo:
		return 450 // it will know the kind, not the day
	case times == 0 && came == Good:
		return 600
	case times == 0:
		return 300
	case came != Good:
		return 150
	}
	return max(20, 120-10*times)
}

func (k *Known) remember(m Moment) {
	k.Moments = append(k.Moments, m)
	if len(k.Moments) > 2*roomMoments {
		k.fade(m.Tick, 0) // a very full day: it cannot wait for the night
	}
}

// missed notes that a remembered thing is not where it was, or has nothing
// left. It remembers better next time.
func (k *Known) missed(id string, came Result, now contracts.Tick) {
	p := k.Places[id]
	if p == nil {
		return
	}
	weight := 250
	if p.Good > 0 {
		weight = 650 // it counted on this one
	}
	k.remember(Moment{Tick: now, Verb: Return, Kind: p.Kind, Thing: id, Came: came, Weight: weight})
	if came == Gone {
		delete(k.Places, id)
	} else {
		p.Had = nil
	}
}

// How long it takes until it is no longer sure of a thing it does not see.
const (
	sureOfAnimal = 3_600_000       // an hour
	sureOfCrop   = 3 * 43_200_000  // three island days
	sureOfThing  = 60 * 43_200_000 // sixty
	forgetsBeen  = 20 * 43_200_000 // the way it went
	fadesAfter   = 43_200_000      // one night's distance
	unconfirmed  = 15 * 43_200_000 // fifteen days without a rule being borne out
)

// sure is how certain it is that the place still is as it remembers it: 1000
// right after a look, 0 when it no longer knows.
func (k *Known) sure(p *Place, now contracts.Tick, stepMS int64) int {
	life := int64(sureOfThing)
	switch {
	case p.Moves:
		life = sureOfAnimal
	case len(p.Had) > 0:
		life = sureOfCrop
	}
	return int(max(0, 1000-int64(now-p.Seen)*stepMS*1000/life))
}

// dream is what sleep does to its memory: the ordinary fades, the uncertain is
// let go, and each part comes back within its room.
func (k *Known) dream(now contracts.Tick, stepMS int64) {
	k.Dreamt = now
	k.fade(now, contracts.Tick(fadesAfter/stepMS))

	// Of what is left of the crops it saw long ago, it still knows the plant.
	for _, p := range k.Places {
		if len(p.Had) > 0 && k.sure(p, now, stepMS) == 0 {
			p.Had = nil
		}
	}
	maps.DeleteFunc(k.Places, func(_ string, p *Place) bool {
		return !p.Own && !p.Box && p.Stages == 0 && p.Named == "" && k.sure(p, now, stepMS) == 0
	})
	maps.DeleteFunc(k.Ground, func(_ string, g Ground) bool { return int64(now-g.Seen)*stepMS > sureOfThing })
	shrink(k.Places, roomPlaces, func(p *Place) int64 {
		worth := int64(k.sure(p, now, stepMS)) + 400*int64(min(p.Good, 5))
		if p.Bed || p.Own || p.Box || p.Stages > 0 || p.Named != "" {
			worth += 5000
		}
		if p.Went > 0 {
			worth += 300
		}
		return worth
	})
	maps.DeleteFunc(k.Been, func(_ string, at contracts.Tick) bool { return int64(now-at)*stepMS > forgetsBeen })
	// A rule about crops that nothing has borne out for a long time fades too,
	// a little each night: it may have forgotten the plants that taught it.
	for _, r := range k.Rules {
		if r.Says == Returns && r.Right > 0 && int64(now-r.Last)*stepMS > unconfirmed {
			r.Right--
		}
	}
	// An idea it never got round to trying was not worth much.
	maps.DeleteFunc(k.Hunches, func(_ string, h *Hunch) bool { return int64(now-h.Since)*stepMS > 10*dayMillis })
	shrink(k.Hunches, roomHunches, func(h *Hunch) int64 { return int64(h.Since) })
	shrink(k.Bygone, roomRules, func(bool) int64 { return 0 })
	shrink(k.Rules, roomRules, func(r *Rule) int64 { return int64(r.Right) })
	shrink(k.Been, roomBeen, func(at contracts.Tick) int64 { return int64(at) })
	shrink(k.Kinds, roomKinds, func(kind *Kind) int64 { return int64(kind.Last) + int64(len(kind.Tried))<<40 })
}

// fade lets go of the ordinary moments that are older than after, and then of
// the lightest, until they fit. What each of them taught is in Kinds already:
// how often it was done, and how often it went well.
func (k *Known) fade(now, after contracts.Tick) {
	k.Moments = slices.DeleteFunc(k.Moments, func(m Moment) bool { return m.Weight < mattered && now-m.Tick > after })
	over := len(k.Moments) - roomMoments
	if over <= 0 {
		return
	}
	order := make([]int, len(k.Moments))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(k.Moments[a].Weight, k.Moments[b].Weight) })
	drop := map[int]bool{}
	for _, i := range order[:over] {
		drop[i] = true
	}
	kept := k.Moments[:0]
	for i, m := range k.Moments {
		if !drop[i] {
			kept = append(kept, m)
		}
	}
	k.Moments = kept
}

// shrink drops the entries of least worth until room is enough. Equal ones go
// in the order of their names.
func shrink[V any](m map[string]V, room int, worth func(V) int64) {
	if len(m) <= room {
		return
	}
	names := slices.Sorted(maps.Keys(m))
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(worth(m[a]), worth(m[b])) })
	for _, name := range names[:len(m)-room] {
		delete(m, name)
	}
}

// squareMeters is how finely it knows where it has been.
const squareMeters = 4

func square(p contracts.Vec3) string {
	return squareName(int(math.Floor(p.X/squareMeters)), int(math.Floor(p.Z/squareMeters)))
}
