package mind

import (
	"maps"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// Layer 1 (C13): what it learns by itself. A newborn has none of it. All of
// it is data in two fixed forms, never program code, and all of it is only
// ever a suggestion to the built-in rules, which nothing here can change.

// Rule is a rule of thumb about a kind of thing. It starts as a guess, is
// trusted once it has held up, and is dropped when it stops being right.
type Rule struct {
	Kind string `json:"kind"`
	Says Saying `json:"says"`
	Item string `json:"item"`
	// For Returns: the shortest time after which a picked one had the item
	// again, and the longest for which one was still bare before it did.
	Back contracts.Tick `json:"back,omitzero"`
	Bare contracts.Tick `json:"bare,omitzero"`
	// How it fared lately. Each time it was right takes back one mistake, and
	// each mistake takes back two of the times it was right. So what held for
	// years can still be unlearned in days.
	Right int `json:"right"`
	Wrong int `json:"wrong"`
	// Last is when it was last right.
	Last contracts.Tick `json:"last"`
}

// After is how long it waits for a crop, by all it has seen.
func (r *Rule) After() contracts.Tick { return max(r.Back, r.Bare) }

// Saying is one of the few things a rule can say.
type Saying string

const (
	// Gives: one can take the item from it.
	Gives Saying = "gives"
	// Returns: a picked one has the item again, after a while.
	Returns Saying = "returns"
	// Fells: felling one gives the item.
	Fells Saying = "fells"
)

// Trusted says whether it acts on the rule.
func (r *Rule) Trusted() bool { return r.Right >= 3 && r.Wrong*3 <= r.Right }

func (r *Rule) wrong() bool { return r.Wrong >= 3 && r.Wrong > r.Right }

func ruleName(kind string, says Saying, item string) string {
	return kind + " " + string(says) + " " + item
}

// saw counts one more time that a rule was right, or was not. A rule that is
// not there yet begins as a guess.
func (k *Known) saw(kind string, says Saying, item string, right bool, now contracts.Tick) *Rule {
	name := ruleName(kind, says, item)
	r := k.Rules[name]
	if r == nil {
		if !right {
			return nil
		}
		r = &Rule{Kind: kind, Says: says, Item: item}
		k.Rules[name] = r
	}
	if right {
		if r.Right++; r.Right == 3 && r.Wrong == 0 {
			k.News = now
		}
		r.Right, r.Wrong, r.Last = min(r.Right, 10), max(0, r.Wrong-1), now
	} else {
		r.Right, r.Wrong = max(0, r.Right-2), r.Wrong+1
		if r.wrong() {
			delete(k.Rules, name)
		}
	}
	return r
}

// watchReturn learns from a picked plant in sight whether it has its crop
// again.
func (k *Known) watchReturn(p *Place, now contracts.Tick) {
	if p.Picked == 0 || p.PickedItem == "" || !p.Shows {
		return
	}
	since := now - p.Picked
	if since <= 0 {
		return // a look from before
	}
	r := k.Rules[ruleName(p.Kind, Returns, p.PickedItem)]
	if slices.Contains(p.Had, p.PickedItem) {
		if !p.Bared {
			return // it was not picked clean
		}
		r = k.saw(p.Kind, Returns, p.PickedItem, true, now)
		if r.Back == 0 || since < r.Back {
			r.Back = since
		}
		r.Bare = max(r.Bare, p.BareFor)
		p.Picked, p.PickedItem, p.Bared, p.BareFor = 0, "", false, 0
		return
	}
	p.Bared, p.BareFor = true, since
	// Still bare, long after the rule said. It counts once per picking.
	if r != nil && !p.Failed && since > 2*r.After() {
		p.Failed = true
		k.saw(p.Kind, Returns, p.PickedItem, false, now)
	}
}

// ripe says whether it expects to find item at the place: it saw it there and
// is still sure, or it picked it and the rule says that it is back.
func (k *Known) ripe(p *Place, item string, now contracts.Tick, stepMS int64) bool {
	if p.Picked > 0 && p.PickedItem == item && p.Bared {
		r := k.Rules[ruleName(p.Kind, Returns, item)]
		return r != nil && r.Trusted() && now-p.Picked >= r.After()
	}
	return slices.Contains(p.Had, item) && k.sure(p, now, stepMS) > 300
}

// Skill is a series of steps that makes something. Which place it goes to for
// each thing it needs is left open: it finds that anew each time.
type Skill struct {
	Makes string `json:"makes"` // what it is for
	Needs []Need `json:"needs"` // what to have before the last step, in the order it once got them
	// The last step: the recipe, by the name the world gave it, and the kind
	// of station it was done at, empty for by hand.
	Recipe  string `json:"recipe"`
	Station string `json:"station,omitzero"`
	Tool    string `json:"tool,omitzero"`

	// Its record. A series that worked once is only an idea. It is a skill
	// once it worked again, and an idea again when it keeps failing.
	Worked int            `json:"worked"`
	Failed int            `json:"failed"`
	Row    int            `json:"row"`   // failures since it last worked
	Where  []string       `json:"where"` // the squares where it worked last
	Last   contracts.Tick `json:"last"`
	// Thought is when it last thought about why this fails.
	Thought contracts.Tick `json:"thought,omitzero"`
}

// Need is one thing a skill fetches.
type Need struct {
	Item  string `json:"item"`
	Count int64  `json:"count"`
}

// Known skills are those that worked twice and have not failed three times in
// a row since.
func (s *Skill) Known() bool { return s.Worked >= 2 && s.Row < 3 }

// Plan is a skill under way, or a hunch that something comes of some things
// together.
type Plan struct {
	Skill    string         `json:"skill,omitzero"`
	Together string         `json:"together,omitzero"` // the hunch
	Each     int            `json:"each,omitzero"`     // of how many of the things it has brought many
	Began    contracts.Tick `json:"began"`
	Tries    int            `json:"tries"` // steps that failed
	Steps    int            `json:"steps"`
	Full     bool           `json:"full,omitzero"`  // its pack had no room for what it wanted to make or take
	Aside    int            `json:"aside,omitzero"` // how many things it laid aside for that
}

// The limits of one attempt: it copes for a while, and then gives up.
const (
	planTries  = 6
	planSteps  = 60
	planMillis = 2 * 3_600_000
	// How many of each thing it brings together before it is sure that nothing
	// comes of them.
	eachAtMost = 6
)

// made learns from something it made: what went in, and what came out.
func (k *Known) made(recipe, station, tool string, got []Stack, at string, now contracts.Tick) {
	var out string
	var needs []Need
	for _, g := range got {
		switch {
		case g.Count > 0:
			out = g.Item
		case g.Count < 0:
			needs = append(needs, Need{g.Item, -g.Count})
		}
	}
	if out == "" || len(needs) == 0 {
		return
	}
	s := k.Skills[recipe]
	if s == nil {
		// It remembers the order in which it came by them.
		when := func(n Need) int { return slices.Index(k.Trail, n.Item) }
		slices.SortStableFunc(needs, func(a, b Need) int { return when(a) - when(b) })
		s = &Skill{Makes: out, Needs: needs, Recipe: recipe, Station: station, Tool: tool}
		k.Skills[recipe] = s
	}
	s.Worked, s.Row, s.Last = s.Worked+1, 0, now
	s.Where = append(s.Where, at)
	s.Where = s.Where[max(0, len(s.Where)-5):]
	if s.Worked == 2 {
		k.News = now
		k.remember(Moment{Tick: now, Verb: Make, Kind: out, Came: Learned, Weight: 950})
	}
}

// failed notes that an attempt came to nothing.
func (k *Known) failed(p *Plan, why Result, now contracts.Tick) {
	s := k.Skills[p.Skill]
	if s == nil {
		return
	}
	s.Failed, s.Row, s.Last = s.Failed+1, s.Row+1, now
	k.remember(Moment{Tick: now, Verb: Practise, Kind: s.Makes, Came: why, Weight: 350})
}

// Stack is a change of its pack.
type Stack struct {
	Item  string `json:"item"`
	Count int64  `json:"count"`
}

// held counts an item in its pack.
func held(o contracts.Observation, item string) int64 {
	n := int64(0)
	if o.Self.Inventory != nil {
		for _, s := range o.Self.Inventory.Items {
			if string(s.ItemType) == item {
				n += s.Quantity
			}
		}
	}
	return n
}

// pursue takes the next step of the skill under way. It reports false when
// there is none, or when it gives up.
func (m *Mind) pursue(o contracts.Observation, seen []thing) bool {
	p := m.Known.Plan
	if p == nil {
		return false
	}
	if p.Together != "" {
		how, _ := m.together(o, seen, p)
		return how == acting
	}
	giveUp := func(why Result) bool {
		if why == Result(contracts.ActionReasonCodeInventoryFull) {
			// That is no fault of its skill. It practises something else for a while.
			if s := m.Known.Skills[p.Skill]; s != nil {
				m.Known.Avoid[Idea{Verb: Practise, Kind: s.Makes}.about()] = m.Tick + m.ticks(10*60_000)
			}
		} else {
			m.Known.failed(p, why, m.Tick)
		}
		m.Known.Plan = nil
		return false
	}
	s := m.Known.Skills[p.Skill]
	if s == nil || p.Tries > planTries || p.Steps > planSteps || m.Tick-p.Began > m.ticks(planMillis) {
		return giveUp("gave_up")
	}
	p.Steps++
	as := &Step{Do: DoMake, Kind: s.Makes, Count: 1, By: Experience, Aside: p.Aside}
	if p.Full {
		return m.clears(o, as, p) || giveUp(Result(contracts.ActionReasonCodeInventoryFull))
	}
	how, why := m.produce(o, seen, as, s, 0)
	return how == acting || giveUp(why)
}

// clears makes room when the last action of a plan failed for want of it.
func (m *Mind) clears(o contracts.Observation, s *Step, p *Plan) bool {
	p.Full = false
	made := m.makesRoom(o, s)
	p.Aside = s.Aside
	return made
}

// together takes the next step of trying a hunch: it gathers the things, and
// looks whether the world has something to make of them that it never made.
func (m *Mind) together(o contracts.Observation, seen []thing, p *Plan) (outcome, Result) {
	h := m.Known.Hunches[p.Together]
	stop := func(why Result) (outcome, Result) {
		m.Known.Plan = nil
		if h != nil {
			// It did not get enough of the things to know. What it has it keeps.
			// The third time it lets the idea go, neither right nor wrong.
			// Several attempts within a few hours are one.
			if m.Known.Avoid[p.Together] <= m.Tick {
				h.Fails++
			}
			if h.Fails >= 3 {
				delete(m.Known.Hunches, p.Together)
				m.Known.Bygone[p.Together] = true
			}
			m.Known.Avoid[p.Together] = m.Tick + m.ticks(4*3_600_000)
		}
		return stuck, why
	}
	if h == nil || p.Tries > planTries || p.Steps > planSteps || m.Tick-p.Began > m.ticks(planMillis) {
		if spare(o) == 0 {
			return stop(Result(contracts.ActionReasonCodeInventoryFull))
		}
		return stop("gave_up")
	}
	p.Steps++
	as := &Step{Do: DoTry, Items: h.Guess.Items, Count: 1, By: h.Layer, Aside: p.Aside}
	if p.Full {
		if m.clears(o, as, p) {
			return acting, ""
		}
		return stop(Result(contracts.ActionReasonCodeInventoryFull))
	}
	// It looks after each thing that it gets, and does not gather more than it
	// takes.
	knew := false  // something comes of them, and it can make that already
	later := false // something would, and lately that did not work
	if o.Workshop != nil {
		for _, r := range o.Workshop.Recipes {
			// Together means together: it does not use up the one thing by itself.
			if len(r.Inputs) < min(2, len(h.Guess.Items)) ||
				slices.ContainsFunc(r.Inputs, func(in contracts.ItemStack) bool { return !slices.Contains(h.Guess.Items, string(in.ItemType)) }) {
				continue
			}
			if m.Known.Avoid[string(r.RecipeID)] > m.Tick {
				later = true
				continue
			}
			if m.Known.Skills[string(r.RecipeID)] != nil {
				knew = knew || len(r.Inputs) == len(h.Guess.Items)
				continue
			}
			m.craft(o, as, r, "Something does come of them: "+plain(string(r.Outputs[0].ItemType))+".")
			return acting, ""
		}
	}
	// First one of each, then many of the first, and then many of the next. Most
	// things are made of a lot of one and a little of another.
	if p.Each > len(h.Guess.Items) {
		p.Each = 0
	}
	short := Result("") // of something it could not get as many as it takes to be sure
	for ; p.Each <= len(h.Guess.Items); p.Each++ {
		short = ""
		for i, item := range h.Guess.Items {
			want := int64(1)
			if i < p.Each {
				want = eachAtMost
			}
			switch how, why := m.obtain(o, seen, as, item, want, 1); {
			case how == acting:
				return acting, ""
			case how == stuck && held(o, item) == 0:
				return stop(why)
			case how == stuck:
				short = why
			}
		}
		where := h.Guess.Kind
		if where == "" {
			continue
		}
		// A station at work on something else shows nothing of what could come of
		// these. It is emptied first, or waited for.
		if t := at(seen, where); t == nil || t.entity != nil && t.entity.StationState != nil && *t.entity.StationState != contracts.ObservedStationStateIdle {
			if t != nil && m.collect(o, as, "") {
				return acting, ""
			}
			how, why := m.toStation(o, seen, as, where, 1)
			if how == acting {
				return acting, ""
			}
			return stop(why)
		}
	}
	if later {
		return stop("gave_up")
	}
	if short != "" && !knew {
		if item, ok := strings.CutPrefix(string(short), "lacks:"); ok {
			short = Result("scarce:" + item) // it may take more of them
		}
		return stop(short)
	}
	if knew {
		// Neither right nor wrong: it is nothing new.
		delete(m.Known.Hunches, p.Together)
		m.Known.Bygone[p.Together] = true
	} else {
		m.tried(p.Together, false)
	}
	m.Known.Plan = nil
	return done, ""
}

func several(items []string) string {
	if len(items) == 1 {
		return "a lot of " + plain(items[0])
	}
	return and(items) + " together"
}

// and lists some items as one would say them.
func and(items []string) string {
	out := ""
	for i, item := range items {
		switch {
		case i == 0:
		case i == len(items)-1:
			out += " and "
		default:
			out += ", "
		}
		out += plain(item)
	}
	return out
}

// nearest finds the closest remembered place that will do and that it does
// not avoid.
func (m *Mind) nearest(o contracts.Observation, will func(string, *Place) bool) (string, *Place) {
	from := o.Self.Transform.Position
	best, far := "", 0
	for id, p := range m.Known.Places { // in any order: the nearest is the nearest
		if m.Known.Avoid[id] > m.Tick || !will(id, p) {
			continue
		}
		if cm := distance(from, p.At); best == "" || cm < far || cm == far && id < best {
			best, far = id, cm
		}
	}
	return best, m.Known.Places[best]
}

// makings thinks of what it could make of what it carries, and of doing again
// what it knows how to.
func (m *Mind) makings(o contracts.Observation, add adder) {
	c := m.Character
	if o.Workshop == nil {
		return
	}
	for _, r := range o.Workshop.Recipes {
		// Opening a crate can leave several new kinds of things in the pack.
		// Count the places it frees as well as all the ones it takes.
		free := spare(o)
		for _, in := range r.Inputs {
			if held(o, string(in.ItemType)) == in.Quantity {
				free++
			}
		}
		for _, out := range r.Outputs {
			if held(o, string(out.ItemType)) == 0 {
				free--
			}
		}
		if free < 0 {
			continue
		}
		s := m.Known.Skills[string(r.RecipeID)]
		out := string(r.Outputs[0].ItemType)
		if m.Known.Avoid[string(r.RecipeID)] > m.Tick {
			continue
		}
		score, why := c.Curious*2/3+150, "It sees that this could become "+plain(out)+"."
		if s != nil {
			score, why = (c.Curious/3+c.Playful/6+60)/s.Worked, "It wants to see whether "+plain(out)+" comes out right again."
		}
		craft := &contracts.CraftParams{RecipeID: r.RecipeID, ToolItemType: r.ToolItemType}
		if len(r.StationEntityIDs) > 0 {
			craft.StationEntityID = &r.StationEntityIDs[0]
		}
		add(score, Idea{Verb: Make, Thing: string(r.RecipeID), Kind: out, Recipe: string(r.RecipeID), Why: why}, contracts.ActionParams{CraftParams: craft})
	}
	// Of the things it has managed, the one it did longest ago.
	var again *Skill
	for _, name := range slices.Sorted(maps.Keys(m.Known.Skills)) {
		s := m.Known.Skills[name]
		// What failed three times in a row it leaves for a day.
		wait := int64(3_600_000)
		if s.Row >= 3 {
			wait = 43_200_000
		}
		if m.Tick-s.Last > m.ticks(wait) && (again == nil || s.Last < again.Last) {
			again = s
		}
	}
	if again != nil {
		why := "It wants to make " + plain(again.Makes) + " again."
		add(180+c.Playful/8+c.Curious/8-10*min(again.Worked, 12), Idea{Verb: Practise, Kind: again.Makes, Recipe: again.Recipe, Layer: Experience, Why: why}, contracts.ActionParams{})
	}
	// Of what may come of things together, the oldest idea.
	var maybe *Hunch
	for _, name := range slices.Sorted(maps.Keys(m.Known.Hunches)) {
		h := m.Known.Hunches[name]
		if h.Guess.Says == Together && m.Known.Avoid[name] <= m.Tick && (maybe == nil || h.Since < maybe.Since) {
			maybe = h
		}
	}
	if maybe != nil {
		add(260+c.Curious/4, Idea{Verb: Combine, Thing: maybe.Guess.name(), Layer: maybe.Layer, Why: "It wonders what comes of " + several(maybe.Guess.Items) + "."}, contracts.ActionParams{})
	}
	// What is ready it takes out.
	for _, p := range o.Workshop.Pickups {
		add(500, takeOut(p, m.Known.Jobs[string(p.StationEntityID)]), contracts.ActionParams{CraftParams: &contracts.CraftParams{RecipeID: p.RecipeID, StationEntityID: &p.StationEntityID, CollectLoadID: &p.LoadCommandID}})
	}
	// What can stand somewhere is set down, for the pleasure of it.
	for _, obj := range o.Workshop.Objects {
		if obj == "furniture.ladder" {
			continue // it needs a wall, not a patch of ground
		}
		size, ok := sizes[string(obj)]
		if !ok {
			size = [3]int64{1, 1, 2}
		}
		for _, at := range first(m.openSpots(o, size[0], size[1]), 1) {
			add(c.Playful/4+20*len(o.Self.Inventory.Items)-40, Idea{Verb: SetDown, Kind: string(obj), Why: "It sets the " + plain(string(obj)) + " down here."},
				contracts.ActionParams{PlaceParams: &contracts.PlaceParams{ItemType: obj, Cell: at}})
		}
	}
}
