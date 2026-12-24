package mind

import (
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// Animals (C23): what it can do with one, and what it makes of one that can be
// won over. That such an animal is shy, and what helps, it finds out by itself.

const (
	DoCall      Deed = "call"
	DoFeed      Deed = "feed"
	DoStroke    Deed = "stroke"
	DoThrow     Deed = "throw"
	DoNameThing Deed = "name_animal"

	Call   Verb = "call"
	Feed   Verb = "feed"
	Caress Verb = "stroke"
	Throw  Verb = "throw"
	Name   Verb = "name_animal"

	twig       = "material.twig"
	throwsFrom = 900 // centimetres: from so near it throws food or a stick
	callsFor   = 3900
)

// trust is how an animal that can be won over takes it, or nothing.
func (t thing) trust() contracts.AnimalTrust {
	if !t.alive() || t.entity.Animal.Trust == nil {
		return ""
	}
	return *t.entity.Animal.Trust
}

// called is what it calls a thing: an animal by its name, if it gave it one.
func (t thing) called() string {
	if t.alive() && t.entity.Animal.Name != nil {
		return *t.entity.Animal.Name + ", the " + plain(t.kind)
	}
	return plain(t.kind)
}

// demeanour says how an animal is towards it, by what one can see.
func (t thing) demeanour() string {
	out := ""
	switch t.trust() {
	case contracts.AnimalTrustStrange:
		out = ", keeps its distance and watches you"
	case contracts.AnimalTrustUsedToIt:
		out = ", is used to you by now"
	case contracts.AnimalTrustFriend:
		out = ", your friend"
	}
	if t.alive() && t.entity.Animal.Carries != nil {
		out += ", with " + plain(string(*t.entity.Animal.Carries)) + " in its mouth"
	}
	return out
}

// animals works out a wish about an animal: which one, and with what.
func (m *Mind) animals(s Step, w Wish, q Asking) (Step, string) {
	if p := m.Known.Places[s.Thing]; p == nil || !p.Moves {
		// By its name, by what it is, or whichever there is.
		word := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(w.What), "the "))
		best := ""
		for id, p := range m.Known.Places { // in any order: the last one seen, then by ID
			if !p.Moves || p.Named != "" && strings.ToLower(p.Named) != word && p.Kind != word || p.Named == "" && p.Kind != word {
				continue
			}
			if b := m.Known.Places[best]; best == "" || p.Seen > b.Seen || p.Seen == b.Seen && id < best {
				best = id
			}
		}
		if best == "" {
			return s, "you know no such animal"
		}
		s.Thing, s.Kind = best, m.Known.Places[best].Kind
	}
	s.Count, s.Way, s.Items = 1, "", nil
	switch s.Do {
	case DoFeed, DoThrow:
		if len(w.Items) > 0 {
			name := q.named(w.Items[0], DoGet)
			if name == "" {
				return s, "you do not know what " + short(w.Items[0], 40) + " is"
			}
			s.Items = []string{name}
		} else if s.Do == DoThrow {
			s.Items = []string{twig}
		}
	case DoNameThing:
		if len(w.Items) == 0 || named(w.Items[0]) == "" || names(w.Items[0]) {
			return s, "you did not say what it is to be called"
		}
		s.Words = named(w.Items[0])
	}
	return s, ""
}

// deals goes on with a step about an animal.
func (m *Mind) deals(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if s.Do == DoThrow && len(s.Items) > 0 && m.Known.good(s.Items[0], Eat) {
		s.Do = DoFeed // whoever throws it something good to eat means to feed it
	}
	how, verb := map[Deed]contracts.AnimalHandling{DoCall: contracts.AnimalHandlingCall, DoFeed: contracts.AnimalHandlingFeed, DoStroke: contracts.AnimalHandlingStroke, DoThrow: contracts.AnimalHandlingThrow, DoNameThing: contracts.AnimalHandlingName}[s.Do], Verb(s.Do)
	if last == verb {
		switch {
		case came == Good:
			return done, ""
		case came == Result(contracts.ActionReasonCodeTargetOutOfRange) && s.Tries < 4 && s.Do != DoCall:
		default:
			return stuck, came
		}
	}
	p := &contracts.HandleAnimalParams{TargetEntityID: contracts.EntityID(s.Thing), How: how}
	t := find(seen, s)
	if t == nil && s.Do != DoCall {
		// It is behind something. It goes and looks where it saw it last.
		at := m.Known.Places[s.Thing]
		if s.Walks++; at == nil || s.Walks > 3 {
			return stuck, "out_of_sight"
		}
		return m.act(s, Idea{Verb: GoTo, Thing: s.Thing, Kind: s.Kind}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at.At, ArriveWithinMeters: new(6.0 - 1.5*float64(s.Walks))}}, o), ""
	}
	if s.Do == DoFeed && len(s.Items) == 0 {
		if item := m.meal(o); item != "" {
			s.Items = []string{item}
		} else {
			return stuck, "nothing_to_feed"
		}
	}
	if len(s.Items) > 0 {
		if held(o, s.Items[0]) == 0 {
			if how, why := m.obtain(o, seen, s, s.Items[0], 1, 1); how != done {
				return how, why
			}
		}
		p.ItemType = new(contracts.Slug(s.Items[0]))
	}
	if s.Do == DoNameThing {
		p.Name = &s.Words
	}
	within := map[Deed]int{DoFeed: throwsFrom, DoThrow: throwsFrom, DoNameThing: throwsFrom, DoStroke: near, DoCall: callsFor}[s.Do]
	if t != nil && t.cm > within {
		if s.Walks++; s.Walks > 5 {
			return stuck, GotAway
		}
		if s.Do == DoCall {
			return stuck, "out_of_earshot"
		}
		to := float64(within)/100 - 1.5
		if s.Do == DoStroke {
			to = 1.1
		}
		return m.act(s, Idea{Verb: GoTo, Thing: t.id, Kind: t.kind}, t.approach(to), o), ""
	}
	return m.act(s, Idea{Verb: verb, Thing: s.Thing, Kind: s.Kind}, contracts.ActionParams{HandleAnimalParams: p}, o), ""
}

// sensed takes in what an animal did.
func (m *Mind) sensed(d contracts.AnimalDeedEvent) {
	p := m.Known.Places[string(d.AnimalID)]
	who, kind := "An animal", "animal"
	if p != nil {
		who, kind = "The "+plain(p.Kind), p.Kind
		if p.Named != "" {
			who = p.Named
		}
	}
	item := "something"
	if d.ItemType != nil {
		item = plain(string(*d.ItemType))
	}
	moment := func(verb Verb, weight int) {
		m.Known.remember(Moment{Tick: m.Tick, Verb: verb, Kind: kind, Thing: string(d.AnimalID), Came: Good, Weight: weight})
	}
	switch d.Deed {
	case contracts.AnimalDeedBarked:
		if p == nil {
			m.heard("Somewhere on the island something barks.")
			m.Inner.Urged = true
		} else if m.Tick-p.Seen > m.ticks(60_000) {
			if p.Named == "" {
				who = "the " + plain(p.Kind)
			}
			m.heard("Somewhere %s barks.", who)
		}
	case contracts.AnimalDeedCame:
		m.heard("%s came when you called.", who)
	case contracts.AnimalDeedAte:
		m.heard("%s ate the %s that you threw to it.", who, item)
		moment("ate_from_it", 400)
	case contracts.AnimalDeedEnjoyed:
		m.heard("%s liked that you stroked it.", who)
	case contracts.AnimalDeedFetched:
		m.heard("%s ran after the %s and brought it back to you.", who, item)
	case contracts.AnimalDeedBrought:
		m.heard("%s came with a %s in its mouth and laid it at your feet. Nobody had asked for that.", who, item)
		moment("gift", 700)
	case contracts.AnimalDeedNamed:
		if d.Name != nil {
			m.heard("From now on it is called %s.", *d.Name)
			if p != nil {
				p.Named = *d.Name
			}
			moment("named", 800)
		}
	case contracts.AnimalDeedGrewCloser:
		if d.Trust != nil && *d.Trust == contracts.AnimalTrustFriend {
			m.heard("%s is your friend now, and goes where you go.", who)
			moment("friend", 1000)
		} else {
			m.heard("%s does not run from you any more.", who)
			moment("closer", 800)
		}
		m.Inner.Urged = true
	}
}

// company thinks of what to do with an animal that can be won over, when no
// thought says anything. It never runs after one that is shy.
func (m *Mind) company(t thing, add adder) {
	c := m.Character
	name := t.called()
	id := t.entity.EntityID
	if t.trust() == contracts.AnimalTrustStrange {
		if m.Known.Avoid[watching(t.id)] <= m.Tick {
			add(420+c.Curious/4, Idea{Verb: Watch, Thing: t.id, Kind: t.kind, Why: "It keeps still and watches the " + name + "."},
				contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 15_000}})
		}
		return
	}
	stroked := m.Known.Avoid["stroke "+t.id]
	if stroked > m.Tick {
		return
	}
	if t.cm <= near {
		add(400+c.Playful/4, Idea{Verb: Caress, Thing: t.id, Kind: t.kind, Why: "The " + name + " is right beside it."},
			contracts.ActionParams{HandleAnimalParams: &contracts.HandleAnimalParams{TargetEntityID: id, How: contracts.AnimalHandlingStroke}})
	} else if t.cm < 1500 {
		add(200+c.Playful/4-t.cm/10, Idea{Verb: Call, Thing: t.id, Kind: t.kind, Why: "It would like to have the " + name + " with it."},
			contracts.ActionParams{HandleAnimalParams: &contracts.HandleAnimalParams{TargetEntityID: id, How: contracts.AnimalHandlingCall}})
	}
}

// aboutAnimals says whether a deed is one with an animal.
func aboutAnimals(d Deed) bool {
	return slices.Contains([]Deed{DoCall, DoFeed, DoStroke, DoThrow, DoNameThing}, d)
}
