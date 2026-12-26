package mind

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"symbios/generated/go/contracts"
)

// Keeping and finding (C22): a chest for what does not fit into its pack, and
// the small things that lie about in the morning.

const (
	DoPutIn   Deed = "put_in"
	DoTakeOut Deed = "take_out"

	PutIn   Verb = "put_in"
	TakeOut Verb = "take_out"

	chest  = "furniture.chest"
	bottle = "curio.bottle"
	curio  = "curio."

	mostAtOnce = 64    // that one can move with one action
	chestNear  = 3000  // centimetres: so far it goes to a chest rather than look for something new
	chestFar   = 25000 // and so far when it knows of nothing else
	packFull   = 2     // so many free places, and its pack is as good as full
)

// box says whether one can put things into it.
func (t thing) box() bool {
	return t.entity != nil && t.entity.Restoration == nil && t.entity.Trade == nil && slices.Contains(t.entity.Affordances, contracts.ActionKindPutIn)
}

// inside is how many of an item it saw in a box.
func (p *Place) inside(item string) int64 {
	n := int64(0)
	if p != nil {
		for _, s := range p.Store {
			if s.Item == item {
				n += s.Count
			}
		}
	}
	return n
}

// boxes is what a wish about a chest means: which one, and what goes in or out.
func (m *Mind) boxes(s Step, w Wish, q Asking) (Step, string) {
	if p := m.Known.Places[s.Thing]; p != nil && p.Stages > 0 && s.Do == DoPutIn {
		s.Do, s.Count = DoRestore, 1 // what it takes its hands know
		return s, ""
	}
	var unknown []string
	for _, item := range first(w.Items, 8) {
		name := q.named(item, DoGet)
		if name == "" {
			unknown = append(unknown, short(item, 40))
			continue
		}
		if !slices.Contains(s.Items, name) {
			s.Items = append(s.Items, name)
		}
	}
	if p := m.Known.Places[s.Thing]; (p == nil || !p.Box) && s.Kind != chest {
		// It named what it wants to put in, and not where.
		if s.Kind != "" && len(s.Items) == 0 {
			s.Items = []string{s.Kind}
		}
		s.Thing = ""
	}
	if s.Way = ""; s.Thing == "" {
		s.Kind = chest
	}
	s.Count = max(0, min(w.Count, 999)) // zero is all of it
	if len(s.Items) == 0 && len(unknown) > 0 {
		return s, "you do not know what " + strings.Join(unknown, " or ") + " is"
	} else if len(s.Items) == 0 {
		return s, "you did not say what"
	}
	return s, ""
}

// stows puts things from its pack into a chest, or takes some out of one. Where
// there is none it sets down the one that it carries, or makes one.
func (m *Mind) stows(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	verb := map[Deed]Verb{DoPutIn: PutIn, DoTakeOut: TakeOut}[s.Do]
	if last == verb {
		switch {
		case came == Good:
			s.Got, s.Moved = s.Got+1, s.Moved+s.Lot
		case came == Result(contracts.ActionReasonCodeInventoryFull) && s.Do == DoPutIn:
			return stuck, "chest_full"
		case came != Result(contracts.ActionReasonCodeTargetOutOfRange):
			return stuck, came
		}
	}
	if s.Thing == "" && !m.Known.knowsBox() && !slices.ContainsFunc(seen, thing.box) {
		if s.Do == DoTakeOut {
			return stuck, "no_chest"
		}
		if held(o, chest) > 0 {
			return m.setDown(o, seen, s, chest)
		}
		if how, _ := m.obtain(o, seen, s, chest, 1, 1); how == acting {
			return how, ""
		}
		return stuck, Result("needs:" + chest)
	}
	if s.Thing == "" {
		id, kind := m.nearestBox(o, seen, s)
		if id == "" && s.Do == DoTakeOut {
			return stuck, "nothing_in_it"
		} else if id == "" && held(o, chest) > 0 {
			return m.setDown(o, seen, s, chest) // all that it knows are full
		} else if id == "" {
			return stuck, "chest_full"
		}
		s.Thing, s.Kind = id, kind
	}
	t, how, why := m.reach(o, seen, s, last, came)
	if t == nil {
		return how, why
	}
	if !t.box() {
		return stuck, Gone
	}
	for len(s.Items) > 0 {
		item := s.Items[0]
		n := held(o, item)
		if s.Do == DoTakeOut {
			n = 0
			for _, i := range t.entity.Holds {
				if string(i.ItemType) == item {
					n += i.Quantity
				}
			}
		}
		if s.Count > 0 {
			n = min(n, s.Count-s.Moved)
		}
		if n <= 0 {
			s.Items, s.Moved = s.Items[1:], 0
			continue
		}
		s.Lot = min(n, mostAtOnce)
		id, slug := t.entity.EntityID, contracts.Slug(item)
		if s.Do == DoPutIn {
			return m.act(s, Idea{Verb: PutIn, Thing: t.id, Kind: t.kind}, contracts.ActionParams{PutInParams: &contracts.PutInParams{TargetEntityID: id, ItemType: slug, Quantity: s.Lot}}, o), ""
		}
		return m.act(s, Idea{Verb: TakeOut, Thing: t.id, Kind: t.kind}, contracts.ActionParams{TakeOutParams: &contracts.TakeOutParams{TargetEntityID: id, ItemType: slug, Quantity: s.Lot}}, o), ""
	}
	if s.Got == 0 {
		return stuck, map[Deed]Result{DoPutIn: "none_of_it", DoTakeOut: "nothing_in_it"}[s.Do]
	}
	return done, ""
}

func (k *Known) knowsBox() bool {
	for _, p := range k.Places { // in any order: one is enough
		if p.Box {
			return true
		}
	}
	return false
}

// nearestBox is the box for a step: to put something in the nearest that is not
// full, and to take something out the nearest in which it saw it.
func (m *Mind) nearestBox(o contracts.Observation, seen []thing, s *Step) (string, string) {
	will := func(p *Place) bool {
		if s.Do == DoPutIn {
			return !p.Inside || p.Room > 0 || slices.ContainsFunc(s.Items, func(i string) bool { return p.inside(i) > 0 })
		}
		return !p.Inside || slices.ContainsFunc(s.Items, func(i string) bool { return p.inside(i) > 0 })
	}
	if id, p := m.nearest(o, func(_ string, p *Place) bool { return p.Box && will(p) }); p != nil {
		return id, p.Kind
	}
	for _, t := range seen { // it sees it for the first time, and has not kept it yet
		if t.box() && m.Known.Places[t.id] == nil {
			return t.id, t.kind
		}
	}
	return "", ""
}

// fetch gets an item out of a chest in which it saw some, if one is near enough.
func (m *Mind) fetch(o contracts.Observation, seen []thing, s *Step, item string, want int64, far int) bool {
	if s.Do == DoPutIn || s.Do == DoTakeOut {
		return false
	}
	id, p := m.nearest(o, func(_ string, p *Place) bool { return p.Box && p.inside(item) > 0 })
	if p == nil || distance(o.Self.Transform.Position, p.At) > far {
		return false
	}
	for _, t := range seen {
		if t.id != id || !t.box() || t.cm > near && t.id != m.Known.Beside {
			continue
		}
		n := min(want-held(o, item), p.inside(item), mostAtOnce)
		m.act(s, Idea{Verb: TakeOut, Thing: id, Kind: t.kind, Layer: Experience, Why: m.wants(item, s)},
			contracts.ActionParams{TakeOutParams: &contracts.TakeOutParams{TargetEntityID: t.entity.EntityID, ItemType: contracts.Slug(item), Quantity: n}}, o)
		return true
	}
	at, within := p.At, 1.5
	if p.Stood != nil {
		at, within = *p.Stood, 0.3
	}
	m.act(s, Idea{Verb: Return, Thing: id, Kind: p.Kind, Layer: Experience, Why: m.wants(item, s) + " There is some in the " + plain(p.Kind) + "."},
		contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o)
	return true
}

// lift picks up something small that lies about, when that is what it wants. A
// bottle it opens first.
func (m *Mind) lift(o contracts.Observation, seen []thing, s *Step, item string) bool {
	if !strings.HasPrefix(item, curio) && item != egg {
		return false
	}
	var best *thing
	for i := range seen {
		if t := &seen[i]; t.kind == item && t.entity != nil && m.Known.Avoid[t.id] <= m.Tick && (best == nil || t.cm < best.cm) {
			best = t
		}
	}
	why := m.wants(item, s)
	if best == nil {
		id, p := m.nearest(o, func(id string, p *Place) bool {
			return p.Kind == item && !slices.ContainsFunc(seen, func(t thing) bool { return t.id == id })
		})
		if p == nil || s.Walks >= stepWalks {
			return false
		}
		s.Walks++
		at, within := p.At, 1.2
		m.act(s, Idea{Verb: Return, Thing: id, Kind: item, Layer: Experience, Why: why + " It saw one there."}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o)
		return true
	}
	if best.cm > near && best.id != m.Known.Beside {
		m.act(s, Idea{Verb: GoTo, Thing: best.id, Kind: best.kind, Why: why}, best.approach(1.2), o)
		return true
	}
	if idea, p, ok := m.opens(best); ok {
		m.act(s, idea, p, o)
		return true
	}
	m.act(s, Idea{Verb: PickUp, Thing: best.id, Kind: best.kind, Why: why}, contracts.ActionParams{PickUpParams: &contracts.PickUpParams{TargetEntityID: best.entity.EntityID}}, o)
	return true
}

// opens is to read what is in a bottle, as long as it has not. What is in it is
// gone once it takes the bottle along.
func (m *Mind) opens(t *thing) (Idea, contracts.ActionParams, bool) {
	if t.kind != bottle && t.kind != chart || t.entity == nil || t.entity.WorkTitle == nil {
		return Idea{}, contracts.ActionParams{}, false
	}
	if p := m.Known.Places[t.id]; p != nil && p.Read || m.Known.Avoid["read "+t.id] > m.Tick {
		return Idea{}, contracts.ActionParams{}, false
	}
	return Idea{Verb: Inspect, Thing: t.id, Kind: t.kind, Why: "There is something written there."}, contracts.ActionParams{InspectParams: &contracts.InspectParams{TargetEntityID: t.entity.EntityID}}, true
}

// reads takes in what stands on a thing that it looked at. Like a letter it is
// what somebody says, and never an order. What it wrote itself is no news.
func (m *Mind) reads(e contracts.InspectedEvent) {
	id, w := string(e.Entity.EntityID), e.Work
	if p := m.Known.Places[id]; p != nil {
		p.Read = true
	}
	if w == nil {
		return
	}
	what := the(e.Entity.Label)
	line := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	mine := func(s string) bool {
		return slices.ContainsFunc(m.Inner.Works, func(o Opus) bool { return strings.Contains(o.Text, strconv.Quote(s)) })
	}
	switch {
	case e.Entity.Label == bottle && w.Words != nil:
		m.heard("There was a letter in the bottle, from nobody you know: %q", line(*w.Words))
		m.Known.remember(Moment{Tick: m.Tick, Verb: "bottle", Kind: short(line(*w.Words), 120), Came: Good, Weight: 850})
		m.Inner.Urged = true
	case e.Entity.Label == chart && w.Words != nil:
		m.heard("It is a map, drawn by nobody you know, and on it stands: %q", line(*w.Words))
		m.Known.remember(Moment{Tick: m.Tick, Verb: "map", Kind: short(line(*w.Words), 160), Came: Good, Weight: 950})
		m.Known.Charts = append(m.Known.Charts, short(line(*w.Words), 200))
		if note := m.unsaid("I found a map. On it stands: " + short(line(*w.Words), 180)); note != "" {
			m.Inner.Memos = append(m.Inner.Memos, Memo{m.Tick, note})
			m.Inner.Memos = m.Inner.Memos[max(0, len(m.Inner.Memos)-roomMemos):]
		}
		m.Inner.Urged = true
	case w.Words != nil && !mine(*w.Words):
		m.heard("On %s stands: %q", what, line(*w.Words))
	case len(w.Pages) > 0:
		// How the story went on last is what it needs to go on with it.
		from := max(0, len(w.Pages)-3)
		for i, page := range w.Pages[from:] {
			m.heard("Page %d of %d in %s: %q", from+i+1, len(w.Pages), what, line(page))
		}
	}
}

// stored tells what is in a box, for a thought.
func stored(all []Stack, free int) string {
	if len(all) == 0 {
		return "empty"
	}
	var out []string
	for _, s := range all {
		out = append(out, fmt.Sprintf("%d %s", s.Count, s.Item))
	}
	return "in it: " + strings.Join(out, ", ") + fmt.Sprintf(" (%d places free)", free)
}

// spare is how many places are left in its pack.
func spare(o contracts.Observation) int {
	if o.Self.Inventory == nil {
		return 0
	}
	return int(o.Self.Inventory.Capacity) - len(o.Self.Inventory.Items)
}

// asideAtMost is how many things it lays aside in one step to make room: a
// place in its pack is free only once the last of a kind is out of it.
const asideAtMost = 4

// rare says that a block is worth keeping: a ground that is not found just
// anywhere. What it lays down of a ground it never digs up again.
func rare(item string) bool {
	ground, ok := strings.CutPrefix(item, "block.")
	return ok && natural[ground] && !slices.Contains([]string{"grass", "meadow_grass", "forest_floor", "autumn_floor", "glade_moss", "marsh", "dirt", "sand", "dune_sand", "stone", "rock", "path",
		"tilled_soil", "pond_bed", "loam", "gravel", "peat", "clay", "grey_clay", "red_clay"}, ground)
}

// makesRoom frees a place in a full pack, so that what it wants to do does not
// fail for that. A chest that it carries it sets down first: there is room in
// it for the rest. Then goes what it has only a few of and does not need now.
func (m *Mind) makesRoom(o contracts.Observation, s *Step) bool {
	// Several stacks can come of one deliberate clearing. Make room a
	// place at a time, only on the world's word that they did not fit.
	more := s.Do == DoFell
	if s.Do == DoBuild || s.Do == DoPutIn || s.Do == DoTakeOut || s.Do == DoSetDown || spare(o) > 0 && !more || s.Aside >= asideAtMost {
		return false
	}
	needs := map[string]bool{s.Kind: true}
	for _, item := range s.Items {
		needs[item] = true
	}
	if p := m.Known.Plan; p != nil && m.Known.Hunches[p.Together] != nil {
		for _, item := range m.Known.Hunches[p.Together].Guess.Items {
			needs[item] = true
		}
	}
	if on := surfaces[s.Do].item; on != "" {
		needs[on] = true
		m.Known.wants(on, needs, 0)
	}
	if p := m.Known.Places[s.Thing]; p != nil && (s.Do == DoRestore || s.Do == DoTrade) {
		for _, w := range p.Wants { // it has fetched that for it, and what makes it
			needs[w.Item] = true
			m.Known.wants(w.Item, needs, 0)
		}
	}
	if s.Do == DoFire {
		for _, f := range fuels {
			needs[f.Item] = true
		}
	}
	m.Known.wants(s.Kind, needs, 0)
	if p := m.Inner.Project; p != nil && p.Building != nil {
		for _, b := range p.Building.drawn() {
			needs[b.item] = true
		}
	}
	needs["furniture.ladder"] = true // that stands only against a wall
	s.Aside++
	if o.Workshop != nil && held(o, chest) > 0 && slices.Contains(o.Workshop.Objects, chest) {
		if m.unload(o, s, func(item string) bool { return item != chest }) {
			return true
		}
	}
	for few := 1; few <= asideAtMost-s.Aside+1; few++ {
		if m.unload(o, s, func(item string) bool {
			return needs[item] || rare(item) || more && strings.HasPrefix(item, curio) || held(o, item) != int64(few)
		}) {
			return true
		}
	}
	s.Aside--
	return false
}

// wants adds all that it takes to make an item, as far as it knows.
func (k *Known) wants(item string, all map[string]bool, depth int) {
	maker := k.maker(item)
	if maker == nil || depth > 4 {
		return
	}
	if maker.Tool != "" {
		all[maker.Tool] = true
	}
	for _, n := range maker.Needs {
		if !all[n.Item] {
			all[n.Item] = true
			k.wants(n.Item, all, depth+1)
		}
	}
}

// packed is what a full pack makes it wish for.
func (m *Mind) packed(o contracts.Observation) string {
	if o.Self.Inventory == nil || spare(o) > packFull {
		return ""
	}
	full := fmt.Sprintf("your pack is almost full, with %d of %d places taken", len(o.Self.Inventory.Items), o.Self.Inventory.Capacity)
	switch _, p := m.nearest(o, func(_ string, p *Place) bool { return p.Box && (!p.Inside || p.Room > 0) }); {
	case p != nil:
		return full + ", and there is room in the " + plain(p.Kind)
	case held(o, chest) > 0:
		return full + ", and you carry a chest that stands nowhere yet"
	}
	return full + ", and you have nothing to keep things in"
}
