package mind

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// Layers 2 to 4 (C12): asking a language model. The mind asks and lives on; an
// answer is one more thing that reaches it, minutes later or never. When it
// asks, and which layer, is decided by the plain rules here, which no model
// and nothing it learns can change. What a model says is a hunch, kept apart
// from all it has lived, until it has tried it.

// Layer is one of the five places a choice can come from.
type Layer int

const (
	BuiltIn      Layer = iota // its own rules
	Experience                // what it worked out itself (learn.go)
	Judgement                 // yes or no, or one of these
	SmallThought              // what is this, what could I try
	DeepThought               // why does it fail, what could be made
)

// Occasion is why it asks.
type Occasion string

const (
	Strange Occasion = "strange" // it has come by kinds of things it knows nothing of
	Failing Occasion = "failing" // something it could do keeps failing
	Idle    Occasion = "idle"    // a quiet moment, and things it never put together
	DayOver Occasion = "day"     // it goes to sleep on a day with something in it
)

// Question is what it asks, with all that it knows and that bears on it.
type Question struct {
	ID    string   `json:"id"` // also the name under which the request is paid for
	Layer Layer    `json:"layer"`
	About Occasion `json:"about"`
	Of    []string `json:"of,omitzero"` // the kinds, or the recipes that fail
	Facts Facts    `json:"facts"`
	Judge []Judge  `json:"judge,omitzero"` // for a judgement
}

// Judge is one thing to be judged: how likely it is, or which of the options.
type Judge struct {
	Name    string   `json:"name"`
	Ask     string   `json:"ask"`
	Options []string `json:"options,omitzero"`
}

// Answer is what came of a question.
type Answer struct {
	ID string `json:"id"`
	// Failed says why there is none, in a word: off, no_money, busy, late,
	// refused, unusable or error.
	Failed  string            `json:"failed,omitzero"`
	Judged  map[string]Judged `json:"judged,omitzero"`
	Thought string            `json:"thought,omitzero"`
	Guesses []Guess           `json:"guesses,omitzero"`
	// Micros is what it cost, in millionths of a dollar.
	Micros int64 `json:"micros,omitzero"`
}

// Judged is the answer to one Judge.
type Judged struct {
	Permille int    `json:"permille"`
	Option   string `json:"option,omitzero"`
}

// Guess is one idea of a model, in one of the few forms it can take.
type Guess struct {
	Says  Saying   `json:"says"`
	Kind  string   `json:"kind,omitzero"` // or a whole family, as block.*
	Items []string `json:"items,omitzero"`
}

// More things a rule or a hunch can say.
const (
	// Food and NotFood are about a kind, or about a family of kinds.
	Food    Saying = "food"
	NotFood Saying = "not_food"
	// Together: something may come of having these items at once, or several of
	// the one.
	Together Saying = "together"
)

// Hunch is a guess it has not tried yet. Nothing it knows rests on one.
type Hunch struct {
	Guess Guess          `json:"guess"`
	Layer Layer          `json:"layer"` // who had the idea
	Since contracts.Tick `json:"since"`
	Fails int            `json:"fails,omitzero"` // attempts to try it that did not get that far
}

func (g Guess) name() string {
	return strings.TrimSpace(string(g.Says)+" "+g.Kind) + " " + strings.Join(g.Items, "+")
}

// Thinking is its dealings with the models.
type Thinking struct {
	Count  int64    `json:"count"` // questions so far, for their names
	Asking *Asking  `json:"asking,omitzero"`
	Next   *pending `json:"next,omitzero"` // what a judgement found worth a thought
	Day    int64    `json:"day"`
	Today  [5]int   `json:"today"` // questions of this island day, by layer
	Asked  [5]int   `json:"asked"` // of its life
	Fails  [5]int   `json:"fails"` // in a row
	// After is when it may ask a layer again that gave no answer.
	After [5]contracts.Tick `json:"after"`
	// Right and Wrong count the hunches that were tried, by layer.
	Right  [5]int   `json:"right"`
	Wrong  [5]int   `json:"wrong"`
	Micros [5]int64 `json:"micros"` // what the answers cost
	Notes  []Note   `json:"notes"`  // its last thoughts
	// Unsure are kinds that a judgement could not settle. They wait until there
	// are enough of them for one small thought.
	Unsure []string `json:"unsure"`
	// When it last asked about each occasion, and over how many items when idle.
	StrangeAt contracts.Tick `json:"strangeAt"`
	UnsureAt  contracts.Tick `json:"unsureAt"`
	FailingAt contracts.Tick `json:"failingAt"`
	IdleAt    contracts.Tick `json:"idleAt"`
	IdleItems int            `json:"idleItems"`
	DayAt     contracts.Tick `json:"dayAt"`
}

// Asking is the question under way.
type Asking struct {
	ID    string         `json:"id"`
	Layer Layer          `json:"layer"`
	About Occasion       `json:"about"`
	Of    []string       `json:"of,omitzero"`
	At    contracts.Tick `json:"at"`
	Names []string       `json:"names"` // the names the question used: an answer can use no others
}

type pending struct {
	Layer Layer    `json:"layer"`
	About Occasion `json:"about"`
	Of    []string `json:"of,omitzero"`
}

// Note is a thought in its own words.
type Note struct {
	Tick    contracts.Tick `json:"tick"`
	Layer   Layer          `json:"layer"`
	About   Occasion       `json:"about"`
	Thought string         `json:"thought"`
}

// The limits on asking. A usual day has about ten questions, so these only
// guard against a fault that would ask without end.
const (
	perDayJudgement = 400
	perDaySmall     = 90
	perDayDeep      = 5
	answerMillis    = 10 * 60_000 // then it no longer waits for one
	roomHunches     = 100
	roomNotes       = 20
	yesPermille     = 800 // from here on a likelihood is a yes
	noPermille      = 200 // and up to here a no
	dayMillis       = 43_200_000
)

// closeBy is how near it must be to a thing to see what it is, in centimetres.
const closeBy = 500

// ponders says that it has just asked whether a kind is good to eat. It holds
// off its bite for a moment: an answer takes no longer than that.
func (m *Mind) ponders(kind string) bool {
	a := m.Thinking.Asking
	return a != nil && a.Layer == Judgement && a.About == Strange && slices.Contains(a.Of, kind) && m.Tick-a.At < m.ticks(5000)
}

// may says whether it can ask this layer now.
func (m *Mind) may(l Layer) bool {
	t := &m.Thinking
	return t.Today[l] < [5]int{0, 0, perDayJudgement, perDaySmall, perDayDeep}[l] && m.Tick >= t.After[l]
}

// wonder looks for something worth a question, and asks it. The lowest layer
// that can handle it is asked first.
func (m *Mind) wonder(o contracts.Observation) {
	t := &m.Thinking
	if day := int64(m.Tick) * m.StepMS / dayMillis; day != t.Day {
		t.Day, t.Today = day, [5]int{}
	}
	if t.Asking != nil {
		if m.Tick-t.Asking.At <= m.ticks(answerMillis) {
			return
		}
		m.unanswered(*t.Asking, true)
	}
	p := t.Next
	t.Next = nil
	if p == nil {
		p = m.occasion(o)
	}
	if p == nil || !m.may(p.Layer) {
		return
	}
	t.Count++
	t.Today[p.Layer]++
	t.Asked[p.Layer]++
	q := &Question{ID: fmt.Sprintf("req_%016x%06x", m.Birth.Seed, t.Count), Layer: p.Layer, About: p.About, Of: p.Of, Facts: m.facts(o, p)}
	if p.Layer == Judgement {
		q.Judge = m.judges(p)
	}
	t.Asking = &Asking{ID: q.ID, Layer: q.Layer, About: q.About, Of: q.Of, At: m.Tick, Names: q.Facts.names()}
	switch p.About {
	case Strange:
		if p.Layer == SmallThought {
			t.UnsureAt = m.Tick
			t.Unsure = slices.DeleteFunc(t.Unsure, func(k string) bool { return slices.Contains(p.Of, k) })
			break
		}
		t.StrangeAt = m.Tick
		for _, k := range p.Of {
			m.Known.kind(k, m.Tick).Asked = true
		}
	case Failing:
		t.FailingAt = m.Tick
		for _, name := range p.Of {
			if s := m.Known.Skills[name]; s != nil {
				s.Thought = m.Tick
			}
		}
	case Idle:
		t.IdleAt, t.IdleItems = m.Tick, len(m.items())
	case DayOver:
		t.DayAt = m.Tick
	}
	m.question = q
}

// occasion finds what would be worth asking about, if anything. When nothing
// meaningful changed there is nothing, so nothing is paid for.
func (m *Mind) occasion(o contracts.Observation) *pending {
	k, t := &m.Known, &m.Thinking
	if night(o) {
		firsts := 0
		for _, e := range k.Moments {
			if e.Tick > t.DayAt && e.Weight >= 300 {
				firsts++
			}
		}
		// Only a small thought can put what a day taught into words.
		if firsts >= 3 && (t.DayAt == 0 || m.Tick-t.DayAt > m.ticks(dayMillis*3/4)) {
			return &pending{Layer: SmallThought, About: DayOver}
		}
		return nil
	}
	// Things in its hands or in sight that it never tried, and about which
	// neither a rule nor a hunch of its own says anything.
	var strange []string
	consider := func(kind string) {
		have := k.Kinds[kind]
		if have == nil || have.Asked || have.Tried[Eat] != "" || strings.HasPrefix(kind, "water.") || len(strange) == 12 || slices.Contains(strange, kind) {
			return
		}
		if says, _ := k.supposes(kind); says == "" {
			strange = append(strange, kind)
		}
	}
	if o.Self.Inventory != nil {
		for _, s := range o.Self.Inventory.Items {
			consider(string(s.ItemType))
		}
	}
	// Of what stands about, only what it has come near: from afar it cannot tell
	// what grows on it.
	for _, s := range things(o) {
		if !s.alive() && s.cm < closeBy {
			consider(s.kind)
		}
	}
	// A judgement costs next to nothing and takes no time, so it asks at once.
	if len(strange) > 0 && (t.StrangeAt == 0 || m.Tick-t.StrangeAt > m.ticks(20_000)) {
		return &pending{Layer: Judgement, About: Strange, Of: strange}
	}
	t.Unsure = slices.DeleteFunc(t.Unsure, func(kind string) bool {
		says, _ := k.supposes(kind)
		return says != "" || k.Kinds[kind] == nil || k.Kinds[kind].Tried[Eat] != ""
	})
	if len(t.Unsure) >= 5 && (t.UnsureAt == 0 || m.Tick-t.UnsureAt > m.ticks(2*3_600_000)) {
		return &pending{Layer: SmallThought, About: Strange, Of: slices.Clone(t.Unsure[:min(len(t.Unsure), 12)])}
	}
	// What fails often fails for one reason, so it asks about all of it at
	// once, and not more than once a day.
	var failing []string
	for _, name := range slices.Sorted(maps.Keys(k.Skills)) {
		if s := k.Skills[name]; s.Row >= 3 && (s.Thought == 0 || m.Tick-s.Thought > m.ticks(3*dayMillis)) {
			failing = append(failing, name)
		}
	}
	if len(failing) > 0 && (t.FailingAt == 0 || m.Tick-t.FailingAt > m.ticks(dayMillis)) {
		return &pending{Layer: Judgement, About: Failing, Of: failing}
	}
	// Once a day, in the middle of it or when nothing is new, if it came by
	// things since the last time.
	quiet := hour(o) == "midday" || m.Tick-k.News > m.ticks(2*3_600_000)
	if items := len(m.items()); quiet && items >= 4 && items != t.IdleItems && (t.IdleAt == 0 || m.Tick-t.IdleAt > m.ticks(dayMillis*3/4)) {
		return &pending{Layer: Judgement, About: Idle}
	}
	return nil
}

// judges are the questions of one judgement. They go together in one request.
func (m *Mind) judges(p *pending) []Judge {
	if p.About == Strange {
		out := make([]Judge, 0, len(p.Of)+1)
		for _, kind := range p.Of {
			ask := fmt.Sprintf("Is %q good to eat, just as it is, for a small creature that eats fruit?", kind)
			if have := m.Known.Kinds[kind]; have != nil && len(have.Has) > 0 {
				ask = fmt.Sprintf("Does something good to eat grow on %q, for a small creature that eats fruit? It has seen %s on it.", kind, strings.Join(have.Has, ", "))
			}
			out = append(out, Judge{Name: "food " + kind, Ask: ask})
		}
		return append(out, Judge{Name: "worth", Ask: "For those that are hard to say: is it worth thinking about them longer, or is it enough to try them some time?", Options: []string{"nothing", "small"}})
	}
	ask := "What asksAboutThis marks is something this creature could do and that keeps failing. How much thought is it worth to find out why and what else to try?"
	if p.About == Idle {
		ask = "It is a quiet moment. How much thought is it worth to find out what this creature could make of the things it knows?"
	}
	return []Judge{{Name: "worth", Ask: ask, Options: []string{"nothing", "small", "deep"}}}
}

// answered takes in what came of its question.
func (m *Mind) answered(a Answer) {
	t := &m.Thinking
	q := t.Asking
	if q == nil || q.ID != a.ID {
		return // it had given up on that one
	}
	t.Micros[q.Layer] += a.Micros
	if a.Failed != "" {
		m.unanswered(*q, a.Micros > 0 || a.Failed == "late")
		return
	}
	t.Asking, t.Fails[q.Layer] = nil, 0
	if q.Layer == Judgement {
		m.judged(*q, a)
		return
	}
	if a.Thought != "" {
		t.Notes = append(t.Notes, Note{Tick: m.Tick, Layer: q.Layer, About: q.About, Thought: a.Thought})
		t.Notes = t.Notes[max(0, len(t.Notes)-roomNotes):]
	}
	kept := 0
	for _, g := range a.Guesses {
		if m.Known.suppose(g, q.Layer, q.Names, m.Tick) {
			kept++
		}
	}
	// A small thought that led nowhere on something that fails: once more, and
	// deeper.
	if kept == 0 && q.Layer == SmallThought && (q.About == Failing || q.About == Idle) {
		t.Next = &pending{Layer: DeepThought, About: q.About, Of: q.Of}
	}
}

func (m *Mind) judged(q Asking, a Answer) {
	var unsure []string
	for _, kind := range q.Of {
		j, ok := a.Judged["food "+kind]
		switch {
		case q.About != Strange || !ok:
		case j.Permille >= yesPermille:
			m.Known.suppose(Guess{Says: Food, Kind: kind}, Judgement, q.Names, m.Tick)
		case j.Permille <= noPermille:
			m.Known.suppose(Guess{Says: NotFood, Kind: kind}, Judgement, q.Names, m.Tick)
		default:
			unsure = append(unsure, kind)
		}
	}
	t := &m.Thinking
	switch worth := a.Judged["worth"].Option; {
	case q.About == Strange:
		if worth != "nothing" {
			t.Unsure = append(t.Unsure, unsure...)
			t.Unsure = t.Unsure[max(0, len(t.Unsure)-24):]
		}
	case worth == "small":
		t.Next = &pending{Layer: SmallThought, About: q.About, Of: q.Of}
	case worth == "deep":
		t.Next = &pending{Layer: DeepThought, About: q.About, Of: q.Of}
	}
}

// unanswered lets go of a question. A layer that gives no answers is left
// alone, longer each time, and the mind lives on by the ones below. If it may
// have been paid for, what it was about counts as asked: the same question does
// not come again under another name.
func (m *Mind) unanswered(q Asking, paid bool) {
	t := &m.Thinking
	t.Asking = nil
	wait := int64(5*60_000) << min(t.Fails[q.Layer], 7) // from five minutes to most of a day
	t.Fails[q.Layer]++
	t.After[q.Layer] = m.Tick + m.ticks(wait)
	if paid {
		return
	}
	// What it wondered about is as strange as before.
	switch q.About {
	case Strange:
		if q.Layer == SmallThought {
			t.Unsure = append(slices.Clone(q.Of), t.Unsure...)
			break
		}
		for _, k := range q.Of {
			if kind := m.Known.Kinds[k]; kind != nil {
				kind.Asked = false
			}
		}
	case Failing:
		t.FailingAt = 0
		for _, name := range q.Of {
			if s := m.Known.Skills[name]; s != nil {
				s.Thought = 0
			}
		}
	case Idle:
		t.IdleAt, t.IdleItems = 0, 0
	}
}

// family is all kinds of the same sort, as block.* for block.cobble.
func family(kind string) string {
	group, _, ok := strings.Cut(kind, ".")
	if !ok {
		return ""
	}
	return group + ".*"
}

// bearing marks the part of a family that something grows on.
const bearing = " with something growing on it"

// sort is the family that its own rules are about. What bears something is a
// matter of its own: that rocks and stumps are no food says nothing about a tree
// full of plums.
func (k *Known) sort(kind string) string {
	of := family(kind)
	if have := k.Kinds[kind]; of != "" && have != nil && len(have.Has) > 0 {
		return of + bearing
	}
	return of
}

// Families are its rules of thumb about whole families: when it has tried
// three kinds of one, and all were food or none was, it expects the same of the
// next. They are read off what it tried each time, so one exception ends one.
func (k *Known) Families() map[string]Saying {
	good, bad := map[string]int{}, map[string]int{}
	for name, kind := range k.Kinds {
		switch of := k.sort(name); {
		case of == "":
		case kind.Tried[Eat] == Good:
			good[of]++
		case kind.Tried[Eat] == Result(contracts.ActionReasonCodeNotFood):
			bad[of]++
		}
	}
	out := map[string]Saying{}
	for of, n := range good {
		if n >= 3 && bad[of] == 0 {
			out[of] = Food
		}
	}
	for of, n := range bad {
		if n >= 3 && good[of] == 0 {
			out[of] = NotFood
		}
	}
	return out
}

// supposes says what it thinks of eating a kind it never tried, and which
// layer says so. What it learned itself goes before any hunch.
func (k *Known) supposes(kind string) (Saying, Layer) {
	if says := k.Families()[k.sort(kind)]; says != "" {
		return says, Experience
	}
	for _, of := range []string{kind, family(kind)} {
		for _, says := range []Saying{Food, NotFood} {
			if h := k.Hunches[Guess{Says: says, Kind: of}.name()]; h != nil {
				return says, h.Layer
			}
		}
	}
	return "", BuiltIn
}

// suppose keeps a guess, if it is about things the question named, and if the
// creature has not lived the answer already.
func (k *Known) suppose(g Guess, by Layer, names []string, now contracts.Tick) bool {
	known := func(name string) bool { return slices.Contains(names, name) }
	switch g.Says {
	case Food, NotFood:
		g.Items = nil
		if whole := strings.HasSuffix(g.Kind, ".*"); !whole && (!known(g.Kind) || k.Kinds[g.Kind] != nil && k.Kinds[g.Kind].Tried[Eat] != "") ||
			whole && !slices.ContainsFunc(names, func(n string) bool { return family(n) == g.Kind }) {
			return false
		}
		if says, by := k.supposes(g.Kind); by == Experience || says == g.Says {
			return false
		}
		delete(k.Hunches, Guess{Says: Food, Kind: g.Kind}.name())
		delete(k.Hunches, Guess{Says: NotFood, Kind: g.Kind}.name())
	case Gives:
		if len(g.Items) != 1 || !known(g.Kind) || !known(g.Items[0]) || k.Rules[ruleName(g.Kind, Gives, g.Items[0])] != nil {
			return false
		}
	case Together:
		g.Kind = ""
		slices.Sort(g.Items)
		g.Items = slices.Compact(g.Items)
		if len(g.Items) < 1 || len(g.Items) > 4 || slices.ContainsFunc(g.Items, func(i string) bool { return !known(i) }) || k.Bygone[g.name()] {
			return false
		}
		// What it can make already is no idea. Of one thing alone several more may
		// come: reeds are thatch, and with more of them rope.
		for _, s := range k.Skills {
			if len(g.Items) == 1 {
				break
			}
			needs := make([]string, 0, len(s.Needs))
			for _, n := range s.Needs {
				needs = append(needs, n.Item)
			}
			slices.Sort(needs)
			if slices.Equal(needs, g.Items) {
				return false
			}
		}
	default:
		return false
	}
	if k.Hunches[g.name()] != nil {
		return false
	}
	k.Hunches[g.name()] = &Hunch{Guess: g, Layer: by, Since: now}
	return true
}

// tried ends a hunch: the creature has lived the answer.
func (m *Mind) tried(name string, right bool) {
	h := m.Known.Hunches[name]
	if h == nil {
		return
	}
	if right {
		m.Thinking.Right[h.Layer]++
	} else {
		m.Thinking.Wrong[h.Layer]++
	}
	delete(m.Known.Hunches, name)
	if h.Guess.Says == Together {
		m.Known.Bygone[name] = true // nothing came of it, or it is a skill now
	}
}

// tasted settles what it supposed about eating a kind, now that it has. About
// its family that is settled by the first exception, or once it knows itself.
func (m *Mind) tasted(kind string, good bool) {
	of, sort := family(kind), m.Known.sort(kind)
	if sort != "" {
		m.Known.Tested[sort] = m.Tick
	}
	own := m.Known.Families()[sort]
	for _, says := range []Saying{Food, NotFood} {
		right := (says == Food) == good
		m.tried(Guess{Says: says, Kind: kind}.name(), right)
		if !right || own == says {
			m.tried(Guess{Says: says, Kind: of}.name(), right)
		}
	}
}

// gathered settles what it supposed there was to take from a kind.
func (m *Mind) gathered(kind string, got []Stack) {
	for _, name := range slices.Sorted(maps.Keys(m.Known.Hunches)) {
		if g := m.Known.Hunches[name].Guess; g.Says == Gives && g.Kind == kind {
			m.tried(name, slices.ContainsFunc(got, func(s Stack) bool { return s.Item == g.Items[0] && s.Count > 0 }))
		}
	}
}

// combined settles what it supposed would come of some things, now that it has
// made something of them, on purpose or not.
func (m *Mind) combined(got []Stack) {
	var used []string
	for _, s := range got {
		if s.Count < 0 {
			used = append(used, s.Item)
		}
	}
	slices.Sort(used)
	for _, name := range slices.Sorted(maps.Keys(m.Known.Hunches)) {
		g := m.Known.Hunches[name].Guess
		if g.Says == Together && len(used) > 0 && !slices.ContainsFunc(used, func(u string) bool { return !slices.Contains(g.Items, u) }) && (len(used) > 1 || len(g.Items) == 1) {
			m.tried(name, true)
		}
	}
}

// givesMaybe says whether a hunch has it that a kind gives an item.
func (k *Known) givesMaybe(kind, item string) *Hunch {
	return k.Hunches[Guess{Says: Gives, Kind: kind, Items: []string{item}}.name()]
}

// mayGive is a hunch of what one could take from a kind, if there is one.
func (k *Known) mayGive(kind string) *Hunch {
	for _, name := range slices.Sorted(maps.Keys(k.Hunches)) {
		if h := k.Hunches[name]; h.Guess.Says == Gives && h.Guess.Kind == kind {
			return h
		}
	}
	return nil
}

// items are all the things it has ever held or seen to be taken, by name.
func (m *Mind) items() []string {
	set := map[string]bool{}
	for _, r := range m.Known.Rules {
		if r.Says == Gives {
			set[r.Item] = true
		}
	}
	for _, s := range m.Known.Skills {
		set[s.Makes] = true
	}
	for _, i := range m.Known.Trail {
		set[i] = true
	}
	return slices.Sorted(maps.Keys(set))
}

// Facts is all of its knowledge that goes into a question. It never holds its
// character: that is nobody's business, and a model could give it away.
type Facts struct {
	Hour    string   `json:"hour"`
	Holds   []Stack  `json:"holds"`
	Sees    []Look   `json:"sees"`
	Asks    []Look   `json:"asksAbout,omitzero"`
	Eaten   []string `json:"goodToEat"`
	NotFood []string `json:"notFood"`
	Rules   []string `json:"ownRules,omitzero"`
	Items   []string `json:"itemsItKnows"`
	Gives   []Gift   `json:"whereItemsComeFrom"`
	Makes   []Making `json:"canMake"`
	Bygone  []string `json:"triedTogetherForNothing,omitzero"`
	Today   []string `json:"today,omitzero"`
}

// Look is a kind of thing as it looks: what sort it is, and what it has seen on
// one of them.
type Look struct {
	Kind string   `json:"kind"`
	Is   string   `json:"is,omitzero"`
	Has  []string `json:"has,omitzero"`
}

func (k *Known) look(name string) Look {
	l := Look{Kind: name, Is: "something to carry"} // it never stood there by itself
	if kind := k.Kinds[name]; kind != nil && kind.Is != "" {
		l.Is, l.Has = kind.Is, kind.Has
	}
	return l
}

// Gift is what a kind of thing gives, by its own experience.
type Gift struct {
	Kind string `json:"kind"`
	Item string `json:"item"`
}

// Making is something it made.
type Making struct {
	Makes  string `json:"makes"`
	Needs  []Need `json:"needs"`
	Worked int    `json:"worked"`
	Failed int    `json:"failed"`
	Row    int    `json:"failedInARow"`
	Asked  bool   `json:"asksAboutThis,omitzero"`
}

// room is how long each list of facts may be. The newest stay.
const room = 60

func (m *Mind) facts(o contracts.Observation, p *pending) Facts {
	k := &m.Known
	f := Facts{Hour: hour(o), Holds: []Stack{}, Sees: []Look{}, Eaten: []string{}, NotFood: []string{}, Items: m.items(), Gives: []Gift{}, Makes: []Making{}}
	if o.Self.Inventory != nil {
		for _, s := range o.Self.Inventory.Items {
			f.Holds = append(f.Holds, Stack{string(s.ItemType), s.Quantity})
		}
	}
	for _, t := range things(o) {
		if len(f.Sees) < room && !slices.ContainsFunc(f.Sees, func(l Look) bool { return l.Kind == t.kind }) {
			f.Sees = append(f.Sees, k.look(t.kind))
		}
	}
	names := slices.Sorted(maps.Keys(k.Kinds))
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(k.Kinds[b].Last, k.Kinds[a].Last) })
	for _, name := range names {
		switch k.Kinds[name].Tried[Eat] {
		case Good:
			if len(f.Eaten) < room {
				f.Eaten = append(f.Eaten, name)
			}
		case Result(contracts.ActionReasonCodeNotFood):
			if len(f.NotFood) < room {
				f.NotFood = append(f.NotFood, name)
			}
		}
	}
	families := k.Families()
	for _, of := range slices.Sorted(maps.Keys(families)) {
		f.Rules = append(f.Rules, of+" "+string(families[of]))
	}
	for _, name := range slices.Sorted(maps.Keys(k.Rules)) {
		if r := k.Rules[name]; r.Says == Gives && len(f.Gives) < room {
			f.Gives = append(f.Gives, Gift{r.Kind, r.Item})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(k.Skills)) {
		if s := k.Skills[name]; len(f.Makes) < room {
			f.Makes = append(f.Makes, Making{Makes: s.Makes, Needs: s.Needs, Worked: s.Worked, Failed: s.Failed, Row: s.Row, Asked: p.About == Failing && slices.Contains(p.Of, name)})
		}
	}
	f.Items = f.Items[:min(len(f.Items), 2*room)]
	if p.About == Strange {
		for _, kind := range p.Of {
			f.Asks = append(f.Asks, k.look(kind))
		}
	}
	if p.About == Failing || p.About == Idle {
		for _, name := range slices.Sorted(maps.Keys(k.Bygone)) {
			if len(f.Bygone) < room {
				f.Bygone = append(f.Bygone, strings.TrimPrefix(name, string(Together)+" "))
			}
		}
	}
	if p.About == DayOver {
		for _, e := range k.Moments {
			if e.Tick > m.Thinking.DayAt && e.Weight >= 300 {
				f.Today = append(f.Today, strings.TrimSpace(fmt.Sprintf("%s %s: %s", e.Verb, e.Kind, e.Came)))
			}
		}
		f.Today = f.Today[max(0, len(f.Today)-room):]
	}
	return f
}

// names are all the kinds and items the facts speak of.
func (f Facts) names() []string {
	out := slices.Concat(f.Eaten, f.NotFood, f.Items)
	for _, l := range slices.Concat(f.Sees, f.Asks) {
		out = append(append(out, l.Kind), l.Has...)
	}
	for _, s := range f.Holds {
		out = append(out, s.Item)
	}
	for _, g := range f.Gives {
		out = append(out, g.Kind, g.Item)
	}
	for _, s := range f.Makes {
		out = append(out, s.Makes)
		for _, n := range s.Needs {
			out = append(out, n.Item)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func hour(o contracts.Observation) string {
	switch t := o.Environment.TimeOfDay; {
	case night(o):
		return "night"
	case t < 0.4:
		return "morning"
	case t < 0.6:
		return "midday"
	default:
		return "evening"
	}
}
