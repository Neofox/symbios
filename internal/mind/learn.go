package mind

import (
	"fmt"
	"maps"
	"slices"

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
	Each     int64          `json:"each,omitzero"`     // how many of each it has tried with
	Began    contracts.Tick `json:"began"`
	Tries    int            `json:"tries"` // steps that failed
	Steps    int            `json:"steps"`
}

// The limits of one attempt: it copes for a while, and then gives up.
const (
	planTries  = 6
	planSteps  = 60
	planMillis = 2 * 3_600_000
	// How many of each thing it brings together before it is sure that nothing
	// comes of them, and how many when it is only one.
	eachAtMost  = 4
	aloneAtMost = 6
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
	if out == "" {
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
		return m.together(o, seen, p)
	}
	giveUp := func(why Result) bool {
		m.Known.failed(p, why, m.Tick)
		m.Known.Plan = nil
		return false
	}
	s := m.Known.Skills[p.Skill]
	if s == nil || p.Tries > planTries || p.Steps > planSteps || m.Tick-p.Began > m.ticks(planMillis) {
		return giveUp("gave_up")
	}
	p.Steps++
	for _, need := range s.Needs {
		if held(o, need.Item) >= need.Count {
			continue
		}
		if m.fetch(o, seen, need.Item, plain(s.Makes), Experience) {
			return true
		}
		return giveUp("nowhere_to_find")
	}
	// It has all it needs. The world says whether it can be made here.
	for _, r := range o.Workshop.Recipes {
		if string(r.RecipeID) != s.Recipe {
			continue
		}
		craft := &contracts.CraftParams{RecipeID: r.RecipeID, ToolItemType: r.ToolItemType}
		if len(r.StationEntityIDs) > 0 {
			craft.StationEntityID = &r.StationEntityIDs[0]
		}
		m.do(Idea{Verb: Make, Kind: s.Makes, Recipe: s.Recipe, Layer: Experience, Why: "It has all it needs for " + plain(s.Makes) + "."}, contracts.ActionParams{CraftParams: craft}, o)
		return true
	}
	if s.Station != "" {
		if id, place := m.nearest(o, func(id string, p *Place) bool { return p.Kind == s.Station }); place != nil && id != m.Known.Beside {
			m.goBack(o, id, place, Experience, "It needs the "+plain(s.Station)+" for "+plain(s.Makes)+".")
			return true
		}
	}
	return giveUp("cannot_be_made_here")
}

// together takes the next step of trying a hunch: it gathers the things, and
// looks whether the world has something to make of them that it never made.
func (m *Mind) together(o contracts.Observation, seen []thing, p *Plan) bool {
	h := m.Known.Hunches[p.Together]
	stop := func() bool {
		m.Known.Plan = nil
		if h != nil {
			// It did not get enough of the things to know. What it has it keeps.
			// The third time it lets the idea go, neither right nor wrong.
			if h.Fails++; h.Fails >= 3 {
				delete(m.Known.Hunches, p.Together)
				m.Known.Bygone[p.Together] = true
			}
			m.Known.Avoid[p.Together] = m.Tick + m.ticks(4*3_600_000)
		}
		return false
	}
	if h == nil || p.Tries > planTries || p.Steps > planSteps || m.Tick-p.Began > m.ticks(planMillis) {
		return stop()
	}
	p.Steps++
	for _, item := range h.Guess.Items {
		if held(o, item) > p.Each {
			continue
		}
		if m.fetch(o, seen, item, "an idea", h.Layer) {
			return true
		}
		return stop()
	}
	knew := false // something comes of them, and it can make that already
	if o.Workshop != nil {
		for _, r := range o.Workshop.Recipes {
			if m.Known.Avoid[string(r.RecipeID)] > m.Tick ||
				slices.ContainsFunc(r.Inputs, func(in contracts.ItemStack) bool { return !slices.Contains(h.Guess.Items, string(in.ItemType)) }) {
				continue
			}
			if m.Known.Skills[string(r.RecipeID)] != nil {
				knew = knew || len(r.Inputs) == len(h.Guess.Items)
				continue
			}
			craft := &contracts.CraftParams{RecipeID: r.RecipeID, ToolItemType: r.ToolItemType}
			if len(r.StationEntityIDs) > 0 {
				craft.StationEntityID = &r.StationEntityIDs[0]
			}
			out := string(r.Outputs[0].ItemType)
			m.do(Idea{Verb: Make, Thing: string(r.RecipeID), Kind: out, Recipe: string(r.RecipeID), Layer: h.Layer, Why: "Something does come of them: " + plain(out) + "."}, contracts.ActionParams{CraftParams: craft}, o)
			return true
		}
	}
	most := int64(eachAtMost)
	if len(h.Guess.Items) == 1 {
		most = aloneAtMost
	}
	if p.Each++; p.Each < most {
		return m.together(o, seen, p) // perhaps it takes more of them
	}
	if knew {
		// Neither right nor wrong: it is nothing new.
		delete(m.Known.Hunches, p.Together)
		m.Known.Bygone[p.Together] = true
	} else {
		m.tried(p.Together, false)
	}
	m.Known.Plan = nil
	return false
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

// fetch goes for one item: from something in sight, or from a place where it
// expects to find it.
func (m *Mind) fetch(o contracts.Observation, seen []thing, item, what string, by Layer) bool {
	why := fmt.Sprintf("It wants %s for %s.", plain(item), what)
	// Even a guess is worth a walk, when it knows of nothing better.
	gives := func(kind string) bool {
		return m.Known.Rules[ruleName(kind, Gives, item)] != nil || m.Known.givesMaybe(kind, item) != nil
	}
	// In sight: what shows the item, or a kind that always gives it.
	var best *thing
	for i := range seen {
		t := &seen[i]
		if m.Known.Avoid[t.id] > m.Tick || !t.offersGather() || best != nil && t.cm >= best.cm {
			continue
		}
		shows := slices.ContainsFunc(t.products(), func(p contracts.PlantProduct) bool { return string(p.ItemType) == item })
		if shows || len(t.products()) == 0 && gives(t.kind) {
			best = t
		}
	}
	if best != nil {
		idea := Idea{Thing: best.id, Kind: best.kind, Layer: by, Why: why}
		if h := m.Known.givesMaybe(best.kind, item); h != nil {
			idea.Layer = h.Layer
		}
		if best.cm > near && best.id != m.Known.Beside {
			idea.Verb = GoTo
			m.do(idea, best.approach(1.2), o)
			return true
		}
		g := &contracts.GatherParams{ToolItemType: best.tool(o)}
		if best.entity != nil {
			g.TargetEntityID = &best.entity.EntityID
		} else {
			g.SceneryID = &best.scenery.ID
		}
		if len(best.products()) > 0 {
			slug := contracts.Slug(item)
			g.ItemType = &slug
		}
		idea.Verb = Gather
		m.do(idea, contracts.ActionParams{GatherParams: g}, o)
		return true
	}
	id, place := m.nearest(o, func(id string, p *Place) bool {
		if slices.ContainsFunc(seen, func(t thing) bool { return t.id == id }) {
			return false // in sight, and not there to take
		}
		return m.Known.ripe(p, item, m.Tick, m.StepMS) || !p.Shows && gives(p.Kind)
	})
	if place == nil {
		return false
	}
	m.goBack(o, id, place, by, why+" It remembers where there was some.")
	return true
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

// goBack walks to a remembered place, to where it stood when it was there.
func (m *Mind) goBack(o contracts.Observation, id string, p *Place, by Layer, why string) {
	at, within := p.At, 1.5
	if p.Stood != nil {
		at, within = *p.Stood, 0.3
	}
	m.do(Idea{Verb: Return, Thing: id, Kind: p.Kind, Layer: by, Why: why}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: &within}}, o)
}

// makings thinks of what it could make of what it carries, and of doing again
// what it knows how to.
func (m *Mind) makings(o contracts.Observation, add adder) {
	c := m.Character
	if o.Workshop == nil {
		return
	}
	for _, r := range o.Workshop.Recipes {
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
	// What can stand somewhere is set down, for the pleasure of it.
	for _, obj := range o.Workshop.Objects {
		if at := m.free(o); at != nil {
			add(c.Playful/4+20*len(o.Self.Inventory.Items)-40, Idea{Verb: SetDown, Kind: string(obj), Why: "It sets the " + plain(string(obj)) + " down here."},
				contracts.ActionParams{PlaceParams: &contracts.PlaceParams{ItemType: obj, Cell: *at}})
		}
	}
}

// free is a spot on the ground beside it, two blocks off, with room about it.
func (m *Mind) free(o contracts.Observation) *contracts.BlockPos {
	here := o.Blocks.Cell
	ground := map[[2]int64]bool{}
	blocked := map[[2]int64]bool{}
	for _, b := range o.Blocks.Nearby {
		if b.B.Y == here.Y-1 {
			ground[[2]int64{b.B.X, b.B.Z}] = true
		} else if b.B.Y >= here.Y {
			blocked[[2]int64{b.B.X, b.B.Z}] = true
		}
	}
	for _, d := range [][2]int64{{2, 0}, {-2, 0}, {0, 2}, {0, -2}} {
		ok := true
		for x := int64(-1); x <= 1; x++ {
			for z := int64(-1); z <= 1; z++ {
				at := [2]int64{here.X + d[0] + x, here.Z + d[1] + z}
				ok = ok && ground[at] && !blocked[at]
			}
		}
		at := contracts.BlockPos{X: here.X + d[0], Y: here.Y, Z: here.Z + d[1]}
		// Nor where something stands, as far as it can see.
		for _, t := range things(o) {
			ok = ok && distance(corner(o, contracts.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z}), t.at) > 150
		}
		if ok {
			return &at
		}
	}
	return nil
}
