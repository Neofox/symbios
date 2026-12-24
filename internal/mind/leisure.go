package mind

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"symbios/generated/go/contracts"
)

// Leisure (C20). It does not think all the time. When it has been busy for a
// while it puts everything down: it sits somewhere pleasant, takes a nap or goes
// fishing. No thought comes until that is over. A thought can want the same.

const (
	DoNap  Deed = "nap"
	DoFish Deed = "fish"
	DoFire Deed = "light_fire"

	Fish Verb = "fish"

	rod      = "tool.rod"
	campfire = "station.campfire"
	stove    = "station.stove"

	mostLeisure = 20           // minutes that a thought can ask for
	upMillis    = 20 * 60_000  // so long it is up and about before it sits down again
	busyMillis  = 18 * 60_000  // after so long, and up to eight minutes more, it takes a break
	restPiece   = 120_000      // it sits for so long at a time, and hears the bell in between
	sleepAgain  = 3 * 3600_000 // between two naps of its own accord
	barrenAfter = 12           // casts without a bite, and it leaves that water alone
	iceLasts    = 6 * 3600_000 // so long it does not look again whether the ice has gone
	mostShores  = 4            // walks in a row to some water without a cast
)

// leisure says whether a step is a time of rest. A minute on a stool is none.
func (s Step) leisure() bool {
	return s.Do == DoRest && s.Count != 1 || s.Do == DoNap || s.Do == DoFish
}

// quiet says that it has put its thoughts aside.
func (m *Mind) quiet() bool {
	in := &m.Inner
	return len(in.Steps) > 0 && in.Steps[0].leisure()
}

// left is how much of a time of rest remains, in milliseconds. It counts from
// where it settles down, and not from when it sets out.
func (m *Mind) left(s *Step) int64 {
	if s.Since == 0 {
		s.Since = max(1, m.Tick)
	}
	return s.Count*60_000 - int64(m.Tick-s.Since)*m.StepMS
}

// calls ends a time of rest early, though not a nap: somebody has written.
func (m *Mind) calls() {
	if m.quiet() && m.Inner.Steps[0].Do != DoNap {
		m.Inner.Steps[0].Count = 0
	}
}

// takesABreak puts a time of rest before its next step, when it has been at it
// for long enough. Its thoughts have no say in that.
func (m *Mind) takesABreak(o contracts.Observation, seen []thing) {
	in := &m.Inner
	if in.Break == 0 {
		busy := busyMillis + 60_000*int64(m.chance(9))
		if m.tired() {
			busy /= 2
		}
		in.Break = m.Tick + m.ticks(busy)
	}
	between := len(in.Steps) == 0 || in.Steps[0].Began == 0 || in.Steps[0].Do == DoBuild && len(m.Known.Scaffold) == 0
	if m.Tick < in.Break || !between || !m.led() || in.Urged || evening(o) || slices.ContainsFunc(in.Steps, Step.leisure) {
		return
	}
	type choice struct {
		step   Step
		weight int
	}
	all := []choice{{Step{Do: DoRest}, 3}}
	if at, _ := m.fishingPlace(o, seen, &Step{}); at != "" && held(o, rod) > 0 {
		all = append(all, choice{Step{Do: DoFish}, 6})
	}
	cold := chilly(o)
	if t := o.Environment.TimeOfDay; (t > 0.46 || m.tired()) && t < 0.68 && m.Tick-m.Known.Rested > m.ticks(sleepAgain) && !cold {
		all = append(all, choice{Step{Do: DoNap}, 3 + 6*m.Inner.Wants.Energy})
	}
	sum := 0
	for i := range all {
		if all[i].step.Do == in.Idled {
			all[i].weight = 1 // not the same twice in a row, if it can help it
		}
		sum += all[i].weight
	}
	pick := m.chance(sum)
	step := all[0].step
	for _, c := range all {
		if pick -= c.weight; pick < 0 {
			step = c.step
			break
		}
	}
	step.Count, step.By = int64(5+m.Character.Patient/200+m.chance(5)), BuiltIn
	pause := []Step{step}
	if cold && step.Do == DoRest && m.canLight(o, seen) {
		pause = []Step{{Do: DoFire, Count: 1, By: BuiltIn}, step}
	}
	in.Steps = append(pause, in.Steps...)
	m.heard("You had been busy for a while, and put everything down.")
}

// homeward ends a time of rest because it goes home for the night.
func (m *Mind) homeward() {
	if in := &m.Inner; m.quiet() {
		m.rested(in.Steps[0])
		in.Steps, in.Free = in.Steps[1:], m.Tick
	}
}

// mostly says whether an item is what usually hangs on its line. For a twig that
// came up once it does not go fishing.
func (k *Known) mostly(item string) bool {
	all := 0
	for _, n := range k.Caught { // in any order: a sum
		all += n
	}
	return 2*k.Caught[item] > all
}

// rested ends a time of rest.
func (m *Mind) rested(s Step) {
	m.Inner.Break, m.Inner.Idled, m.Inner.IdledAt = 0, s.Do, m.Tick
}

// restless says that it has only just got up from a rest, so that it does not sit
// down again whatever its thoughts say. When it is tired or the evening comes it may.
func (m *Mind) restless(o contracts.Observation, s Step) bool {
	return s.By > BuiltIn && (s.Do == DoRest && s.Count != 1 || s.Do == DoNap) && m.Inner.IdledAt > 0 && m.Tick-m.Inner.IdledAt < m.ticks(upMillis) &&
		!m.tired() && !dusky(o)
}

// idleSince is when it was last at rest.
func (m *Mind) idleSince() contracts.Tick { return max(m.Inner.IdledAt, m.Known.Rested) }

// chilly says whether its body feels cold.
func chilly(o contracts.Observation) bool {
	w := o.Self.Warmth
	return w != nil && w.FeltCelsius < 5
}

// heat names how warm it feels.
func heat(celsius float64) string {
	switch {
	case celsius < 0:
		return "freezing"
	case celsius < 5: // it has a fur
		return "cold"
	case celsius < 16:
		return "fresh"
	case celsius < 25:
		return "warm"
	}
	return "hot"
}

// shelter says what keeps it warm, or that nothing does.
func shelter(w contracts.FeltWarmth) string {
	yes := func(b *bool) bool { return b != nil && *b }
	switch {
	case yes(w.ByFire) && yes(w.Indoors):
		return "indoors by the fire"
	case yes(w.ByFire):
		return "by the fire"
	case yes(w.InBed):
		return "in bed"
	case yes(w.Indoors):
		return "indoors"
	case yes(w.Roofed) && w.OpenSides != nil:
		return fmt.Sprintf("under a roof, open on %d of 8 sides", *w.OpenSides)
	}
	return ""
}

// feels is what its body says of the warmth, for the panel.
func feels(o contracts.Observation) string {
	w := o.Self.Warmth
	if w == nil {
		return ""
	}
	return strings.TrimSpace(heat(w.FeltCelsius)+" "+shelter(*w)) + fmt.Sprintf(", %.0f °C", w.FeltCelsius)
}

// burning is the nearest fire in sight.
func burning(seen []thing) *thing {
	var best *thing
	for i := range seen {
		t := &seen[i]
		if isHearth(t.kind) && t.entity != nil && t.entity.StationState != nil && *t.entity.StationState == contracts.ObservedStationStateRunning && (best == nil || t.cm < best.cm) {
			best = t
		}
	}
	return best
}

// rests sits down for a while: where a thought wanted it, or where it is
// pleasant.
func (m *Mind) rests(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if last == Rest && s.Count <= 1 {
		return done, ""
	}
	if s.Since == 0 {
		if s.Thing == "" && s.Kind == "" && s.Got == 0 {
			s.Got = 1
			m.pleasant(o, seen, s)
		}
		if s.Thing != "" || s.Kind != "" {
			t, how, why := m.reach(o, seen, s, last, came)
			switch {
			case t == nil && how == acting:
				return how, why
			case t == nil:
				s.Thing, s.Kind = "", "" // then right here
			}
		}
	}
	if last == Rest && came != Good {
		if s.Thing == "" {
			return stuck, came
		}
		s.Thing, s.Kind = "", "" // not there, then
	}
	left := m.left(s)
	if left <= 0 {
		return done, ""
	}
	p, why := &contracts.RestParams{DurationMillis: min(left, restPiece)}, "It sits down for a while and thinks of nothing much."
	if p.DurationMillis < 1000 {
		return done, ""
	}
	if t := find(seen, &Step{Thing: s.Thing, Kind: "-"}); t != nil && t.entity != nil {
		if slices.Contains(t.entity.Affordances, contracts.ActionKindRest) && (t.cm <= near || t.id == m.Known.Beside) {
			p.TargetEntityID = &t.entity.EntityID
		}
		if b := burning(seen); b != nil && b.id == t.id {
			why = "It sits by the fire and thinks of nothing much."
		}
	}
	return m.act(s, Idea{Verb: Rest, Thing: s.Thing, Kind: s.Kind, Why: why}, contracts.ActionParams{RestParams: p}, o), ""
}

// pleasant finds where to sit: by a fire, in the warm when it is cold, on
// something made for it, or simply here.
func (m *Mind) pleasant(o contracts.Observation, seen []thing, s *Step) {
	if b := burning(seen); b != nil && m.Known.Avoid[b.id] <= m.Tick {
		s.Thing, s.Kind = b.id, b.kind
		return
	}
	indoors := o.Self.Warmth != nil && o.Self.Warmth.Indoors != nil
	if chilly(o) && !indoors {
		if id, p := m.nearest(o, func(_ string, p *Place) bool { return p.Bed && p.Went > 0 }); p != nil && distance(o.Self.Transform.Position, p.At) < 12_000 {
			s.Thing, s.Kind = id, p.Kind
			return
		}
	}
	for _, t := range seen {
		if t.entity != nil && t.kind != machine && t.cm < 1500 && slices.Contains(t.entity.Affordances, contracts.ActionKindRest) && m.Known.Avoid[t.id] <= m.Tick {
			s.Thing, s.Kind = t.id, t.kind
			return
		}
	}
}

// naps sleeps for a while by day, in a bed if one is near.
func (m *Mind) naps(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if last == Sleep {
		if came != Good {
			return stuck, came
		}
		return done, "slept_a_little"
	}
	if s.Got == 0 {
		s.Got = 1
		if s.Thing == "" {
			s.Kind = ""
			if id, p := m.nearest(o, func(_ string, p *Place) bool { return p.Bed && p.Went > 0 }); p != nil && distance(o.Self.Transform.Position, p.At) < 6000 {
				s.Thing, s.Kind = id, p.Kind
			}
		}
	}
	p := &contracts.SleepParams{MaxDurationMillis: new(max(1, s.Count) * 60_000)}
	if s.Thing != "" {
		t, how, why := m.reach(o, seen, s, last, came)
		switch {
		case t == nil && how == acting:
			return how, why
		case t == nil:
			s.Thing, s.Kind = "", ""
		case t.entity != nil && slices.Contains(t.entity.Affordances, contracts.ActionKindSleep):
			p.TargetEntityID = &t.entity.EntityID
		}
	}
	m.left(s)
	return m.act(s, Idea{Verb: Sleep, Thing: s.Thing, Kind: s.Kind, Why: "It takes a nap."}, contracts.ActionParams{SleepParams: p}, o), ""
}

// fishes casts its line again and again, until the time is over.
func (m *Mind) fishes(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if s.Since != 0 && m.left(s) <= 0 {
		return done, Result("caught:" + strconv.FormatInt(s.Got, 10))
	}
	if last == Fish && came == Result(contracts.ActionReasonCodeInventoryFull) {
		return done, came
	}
	if held(o, rod) == 0 {
		if how, _ := m.obtain(o, seen, s, rod, 1, 0); how == acting {
			return how, ""
		}
		return stuck, "no_rod"
	}
	return m.cast(o, seen, s)
}

// cast throws its line into the water that it thinks best, or goes there.
func (m *Mind) cast(o contracts.Observation, seen []thing, s *Step) (outcome, Result) {
	id, t := m.fishingPlace(o, seen, s)
	switch {
	case id == "" || s.Walks >= mostShores && (t == nil || t.water.Cast == nil):
		return stuck, "no_water_to_fish"
	case t != nil && t.water.Cast != nil:
		if s.Walks = 0; s.Do == DoFish {
			m.left(s)
		}
		slug := contracts.Slug(rod)
		return m.act(s, Idea{Verb: Fish, Thing: t.id, Kind: t.kind, Why: "It watches the float and thinks of nothing much."},
			contracts.ActionParams{FishParams: &contracts.FishParams{ItemType: slug, Source: contracts.WaterSource{BodyID: t.water.BodyID, Cell: *t.water.Cast}}}, o), ""
	case t != nil && t.iced() && (t.cm <= near || s.Spot == id && s.Came == Good) && s.Tries < 5:
		if how, _ := m.breaksOpen(o, seen, s, t); how == acting {
			return how, ""
		}
		m.Known.Avoid[id] = m.Tick + m.ticks(60*60_000)
		return m.cast(o, seen, s)
	case t != nil:
		if s.Spot == id && s.Came == Good {
			m.Known.Avoid[id] = m.Tick + m.ticks(20*60_000) // from there its line does not reach the water
			return m.cast(o, seen, s)
		}
		s.Walks++
		return m.act(s, Idea{Verb: GoTo, Thing: id, Kind: t.kind, Why: "It wants to fish there."}, t.approach(2), o), ""
	}
	p := m.Known.Places[id]
	at, within := p.At, 2.5
	if s.Spot == id && s.Came == Good {
		m.Known.Avoid[id] = m.Tick + m.ticks(20*60_000)
		return m.cast(o, seen, s)
	}
	s.Walks++
	return m.act(s, Idea{Verb: Return, Thing: id, Kind: p.Kind, Why: "It wants to fish there."}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o), ""
}

// fishingPlace is the water to fish in: the one that a step names, else the
// nearest. For wide water, and for one where something bit, it goes farther.
func (m *Mind) fishingPlace(o contracts.Observation, seen []thing, s *Step) (string, *thing) {
	k, from := &m.Known, o.Self.Transform.Position
	best, most := "", -1<<30
	var there *thing
	weigh := func(id string, cm int, t *thing) {
		p := k.Places[id]
		w := -cm
		if p != nil {
			if p.Casts >= barrenAfter && p.Bites == 0 && !p.Before {
				return
			}
			w += min(p.Bites, 5)*1000 + min(p.Wide, 150)*40
		}
		if id == s.Thing {
			w += 1 << 20
		}
		if k.Avoid[id] <= m.Tick && (w > most || w == most && id < best) {
			best, most, there = id, w, t
		}
	}
	sight := map[string]bool{}
	for i := range seen {
		if t := &seen[i]; t.water != nil {
			sight[t.id] = true
			if !t.iced() {
				weigh(t.id, t.cm, t)
			} else if breaker(o) != "" {
				weigh(t.id, t.cm+2*icedFar, t)
			}
		}
	}
	for id, p := range k.Places { // in any order: the best is the best
		if cm := distance(from, p.At); strings.HasPrefix(p.Kind, "water.") && !sight[id] && (cm < 15_000 || id == s.Thing) {
			if !m.icedOver(p) {
				weigh(id, cm, nil)
			} else if breaker(o) != "" {
				weigh(id, cm+2*icedFar, nil)
			}
		}
	}
	return best, there
}

// fished takes in how a cast went.
func (m *Mind) fished(p contracts.FishedEvent) {
	k, id := &m.Known, string(p.BodyID)
	place := k.Places[id]
	if place != nil {
		place.Casts++
	}
	if p.ItemType == nil {
		return
	}
	item := string(*p.ItemType)
	if place != nil {
		place.Bites++
		place.Good++
	}
	if k.Caught == nil {
		k.Caught = map[string]int{}
	}
	k.Caught[item]++
	weight := 150
	if k.Caught[item] == 1 {
		weight, k.News = 800, m.Tick
	}
	k.remember(Moment{Tick: m.Tick, Verb: Fish, Kind: item, Thing: id, Came: Good, Weight: weight})
	if in := &m.Inner; len(in.Steps) > 0 && in.Steps[0].Do == DoFish {
		in.Steps[0].Got++
	}
}

// fuels are what a fire burns, the longest first, and how many of them it takes.
var fuels = []Need{{"block.log", 3}, {"block.plank", 6}, {"material.twig", 8}}

func fuel(o contracts.Observation) bool {
	return slices.ContainsFunc(fuels, func(n Need) bool { return held(o, n.Item) >= n.Count })
}

// canLight says whether it could light a fire without going far for anything.
func (m *Mind) canLight(o contracts.Observation, seen []thing) bool {
	return burning(seen) == nil && fuel(o) && (held(o, campfire) > 0 || slices.ContainsFunc(seen, func(t thing) bool {
		return isHearth(t.kind) && t.entity != nil && m.Known.Avoid[t.id] <= m.Tick
	}))
}

// isHearth is what one can light a fire in to be warm: a ring of stones outside,
// and a stove, in which it burns far longer.
func isHearth(kind string) bool { return kind == campfire || kind == stove }

// hearth is where it lights its fire: where its thought wanted it, in what
// stands here, a stove first, in what it carries, or in the nearest that it knows.
func (m *Mind) hearth(o contracts.Observation, seen []thing, s *Step) string {
	if isHearth(s.Kind) {
		return s.Kind
	}
	for _, kind := range []string{stove, campfire} {
		if t := at(seen, kind); t != nil && m.Known.Avoid[t.id] <= m.Tick && t.cm < 1200 {
			return kind
		}
	}
	for _, kind := range []string{campfire, stove} {
		if held(o, kind) > 0 {
			return kind
		}
	}
	if _, p := m.nearest(o, func(_ string, p *Place) bool { return isHearth(p.Kind) }); p != nil {
		return p.Kind
	}
	return campfire
}

// lights makes a fire: in a campfire or a stove that it knows of, or in one that
// it sets down. First it takes out what the last fire left.
func (m *Mind) lights(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if last == Make && came == Good && s.Got == 1 {
		return done, "it_burns"
	}
	s.Got = 0
	s.Kind = m.hearth(o, seen, s)
	t := at(seen, s.Kind)
	if t == nil {
		if !fuel(o) {
			if how, _ := m.obtain(o, seen, s, "material.twig", 8, 0); how == acting {
				return how, ""
			}
			return stuck, "no_firewood"
		}
		how, why := m.toStation(o, seen, s, s.Kind, 0)
		if how == stuck {
			why = "no_campfire"
		}
		return how, why
	}
	if t.entity != nil && t.entity.StationState != nil {
		switch *t.entity.StationState {
		case contracts.ObservedStationStateRunning:
			return done, "it_burns"
		case contracts.ObservedStationStateReady:
			if o.Workshop != nil {
				for _, p := range o.Workshop.Pickups {
					if string(p.StationEntityID) == t.id {
						return m.act(s, takeOut(p, m.Known.Jobs[t.id]), contracts.ActionParams{CraftParams: &contracts.CraftParams{RecipeID: p.RecipeID, StationEntityID: &p.StationEntityID, CollectLoadID: &p.LoadCommandID}}, o), ""
					}
				}
			}
		}
	}
	for _, f := range fuels {
		for _, r := range offers(o) {
			if len(r.Inputs) == 1 && string(r.Inputs[0].ItemType) == f.Item && slices.Contains(r.StationEntityIDs, contracts.EntityID(t.id)) {
				s.Got = 1
				m.craft(o, s, r, "It lights a fire.")
				return acting, ""
			}
		}
	}
	if how, _ := m.obtain(o, seen, s, "material.twig", 8, 0); how == acting {
		return how, ""
	}
	return stuck, "no_firewood"
}
