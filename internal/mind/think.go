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
// answer is one more thing that reaches it, seconds later or never. When it
// asks, and which layer, is decided by the plain rules here, which no model
// and nothing it learns can change. What a model wants, the creature does
// (stream.go). What it says of the world is a hunch, kept apart from all it has
// lived, until it has tried it.

// Layer is one of the five places a choice can come from.
type Layer int

const (
	BuiltIn      Layer = iota // its own rules
	Experience                // what it worked out itself (learn.go)
	Judgement                 // yes or no
	SmallThought              // what goes through its head, and what it wants next
	DeepThought               // what takes longer: a drawing, a riddle, the day
)

// Occasion is why it asks.
type Occasion string

const (
	Strange   Occasion = "strange"   // it has come by kinds of things it knows nothing of
	Noticed   Occasion = "noticed"   // something new came in sight while it was busy
	Musing    Occasion = "musing"    // its train of thought
	Pondering Occasion = "pondering" // a thought found something worth a longer one
	Drawing   Occasion = "drawing"   // it begins to paint, carve or build, and works out what that looks like
	DayOver   Occasion = "day"       // it goes to sleep on a day with something in it
	Gazing    Occasion = "gazing"    // it stands in the night and looks up at the sky
	Dreaming  Occasion = "dreaming"  // it has had nothing of its own to do for a while, and thinks up something
)

// Question is what it asks, with all that it knows and that bears on it: Facts
// for a judgement, and a Scene for a thought.
type Question struct {
	ID    string   `json:"id"` // also the name under which the request is paid for
	Layer Layer    `json:"layer"`
	About Occasion `json:"about"`
	Of    []string `json:"of,omitzero"` // the kinds a judgement is about
	Facts *Facts   `json:"facts,omitzero"`
	Judge []Judge  `json:"judge,omitzero"`
	Scene *Scene   `json:"scene,omitzero"`
	// Screen takes the place of the scene while it sits at its machine.
	Screen *Screen `json:"screen,omitzero"`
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
	Inwards Inwards           `json:"inwards,omitzero"`
	Stroke  *Stroke           `json:"stroke,omitzero"` // at its machine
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
	// the one, by hand or at the station that Kind names.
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
	Count    int64   `json:"count"` // questions so far, for their names
	Asking   *Asking `json:"asking,omitzero"`
	Day      int64   `json:"day"`
	Today    [5]int  `json:"today"`             // questions of this island day, by layer
	Sketched int     `json:"sketched,omitzero"` // drawings among them
	Asked    [5]int  `json:"asked"`             // of its life
	Fails    [5]int  `json:"fails"`             // in a row
	// After is when it may ask a layer again that gave no answer.
	After [5]contracts.Tick `json:"after"`
	// Right and Wrong count the hunches that were tried, by layer.
	Right  [5]int   `json:"right"`
	Wrong  [5]int   `json:"wrong"`
	Micros [5]int64 `json:"micros"` // what the answers cost
	Notes  []Note   `json:"notes"`  // its last thoughts
	// When it last asked about strange things, about what it noticed, and at the
	// end of a day.
	StrangeAt contracts.Tick `json:"strangeAt"`
	NoticedAt contracts.Tick `json:"noticedAt"`
	// Breath is until when the thoughts it has had would last at an even pace.
	Breath contracts.Tick `json:"breath,omitzero"`
	DayAt  contracts.Tick `json:"dayAt"`
}

// Asking is the question under way.
type Asking struct {
	ID    string         `json:"id"`
	Layer Layer          `json:"layer"`
	About Occasion       `json:"about"`
	Of    []string       `json:"of,omitzero"`
	At    contracts.Tick `json:"at"`
	Names []string       `json:"names"` // the names the question used: an answer can use no others
	Refs  map[string]Ref `json:"refs,omitzero"`
	News  []string       `json:"news,omitzero"` // what it was told of, in case no answer comes
}

type pending struct {
	Layer Layer
	About Occasion
	Of    []string
	Ask   string // what to think about, for a long thought
}

// Note is a thought in its own words.
type Note struct {
	Tick    contracts.Tick `json:"tick"`
	Layer   Layer          `json:"layer"`
	About   Occasion       `json:"about"`
	Thought string         `json:"thought"`
	Said    string         `json:"said,omitzero"` // aloud
}

// The limits on asking in one island day of twelve hours. The rhythm of its
// thoughts keeps it far below, so these only guard against a fault that would
// ask without end.
const (
	perDayJudgement = 600
	perDaySmall     = 700
	perDayDeep      = 8          // long thoughts and the thought at the end of a day
	perDayDrawings  = 16         // these cost a tenth of one
	answerMillis    = 5 * 60_000 // then it no longer waits for one
	roomHunches     = 100
	roomNotes       = 20
	worthPermille   = 600 // from here on it breaks off for something new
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

// may says whether it can ask this layer now. Once its thoughts have failed it
// a few times it asks for nothing but a thought: they all come from one place.
func (m *Mind) may(l Layer) bool {
	t := &m.Thinking
	if l != SmallThought && t.Fails[SmallThought] >= 3 {
		return false
	}
	return t.Today[l] < [5]int{0, 0, perDayJudgement, perDaySmall, perDayDeep + t.Sketched}[l] && m.Tick >= t.After[l]
}

// maySketch is may for a drawing: it has a number of its own.
func (m *Mind) maySketch() bool {
	t := &m.Thinking
	return t.Sketched < perDayDrawings && t.Fails[SmallThought] < 3 && m.Tick >= t.After[DeepThought]
}

// wonder looks for something worth a question, and asks it.
func (m *Mind) wonder(o contracts.Observation) {
	t := &m.Thinking
	if day := int64(m.Tick) * m.StepMS / dayMillis; day != t.Day {
		t.Day, t.Today, t.Sketched = day, [5]int{}, 0
	}
	if t.Asking != nil {
		if m.Tick-t.Asking.At <= m.ticks(answerMillis) {
			return
		}
		m.unanswered(*t.Asking, "late", true)
	}
	p := m.occasion(o)
	if p == nil {
		return
	}
	t.Count++
	t.Today[p.Layer]++
	t.Asked[p.Layer]++
	q := &Question{ID: fmt.Sprintf("req_%s%06x", m.mark(), t.Count), Layer: p.Layer, About: p.About, Of: p.Of}
	t.Asking = &Asking{ID: q.ID, Layer: q.Layer, About: q.About, Of: q.Of, At: m.Tick}
	if p.Layer == Judgement {
		f := m.facts(o, p)
		q.Facts, q.Judge, t.Asking.Names = &f, m.judges(p), f.names()
	} else if p.About == Typing {
		s := m.screen()
		q.Screen, t.Asking.Names, m.Desk.At = &s, []string{}, m.Tick
	} else {
		s, refs, names := m.scene(o, p)
		if p.About == Drawing && m.Inner.Steps[0].Do != DoBuild {
			s = s.forArt()
		}
		q.Scene, t.Asking.Refs, t.Asking.Names, t.Asking.News = &s, refs, names, m.Inner.News
		if p.About == Drawing {
			t.Asking.News = nil // it is for its next thought
		} else {
			m.Inner.News = []string{}
		}
	}
	switch p.About {
	case Strange:
		t.StrangeAt = m.Tick
		for _, k := range p.Of {
			m.Known.kind(k, m.Tick).Asked = true
		}
	case Noticed:
		t.NoticedAt = m.Tick
		for _, k := range p.Of {
			m.Known.kind(k, m.Tick).Noticed = true
		}
	case Musing:
		t.Breath = max(t.Breath, m.Tick) + m.ticks(breathMillis)
		if q.Scene.Body != "" {
			m.Inner.Wants.Told = m.Tick
		}
	case Pondering:
		m.Inner.Ponder = ""
	case Dreaming:
		m.Inner.Dreamt = m.Tick
	case Drawing:
		m.Inner.Steps[0].Drawn = m.Tick
		t.Sketched++
	case DayOver:
		t.DayAt = m.Tick
	}
	m.question = q
}

// occasion finds what would be worth asking about, if anything.
func (m *Mind) occasion(o contracts.Observation) *pending {
	k, t := &m.Known, &m.Thinking
	if night(o) {
		if m.Inner.Urged && m.Doing == nil && m.Inner.Gazed != 0 && m.Tick-m.Inner.Gazed < m.ticks(gazeMillis) && m.may(SmallThought) {
			return &pending{Layer: SmallThought, About: Gazing, Ask: "It is night. You got up for what is going on in the sky, and you stand there and look. What goes through your head? Give no steps."}
		}
		firsts := 0
		for _, e := range k.Moments {
			if e.Tick > t.DayAt && e.Weight >= 300 {
				firsts++
			}
		}
		// Before it sleeps it thinks back, once a night.
		if m.may(DeepThought) && firsts >= 3 && (t.DayAt == 0 || m.Tick-t.DayAt > m.ticks(dayMillis*3/4)) {
			return &pending{Layer: DeepThought, About: DayOver, Ask: "The day is over and you are falling asleep. What was it like, what did it teach you, and what do you want to keep in mind?"}
		}
		return nil
	}
	if m.quiet() {
		return nil // nor does it wonder about anything
	}
	if m.atDesk() {
		if m.types() && m.may(SmallThought) {
			return &pending{Layer: SmallThought, About: Typing}
		}
		return nil // it has eyes for the screen alone
	}
	if m.may(Judgement) {
		if p := m.strange(o); p != nil {
			return p
		}
	}
	if ask := m.sketches(); ask != "" && m.maySketch() {
		return &pending{Layer: DeepThought, About: Drawing, Ask: ask}
	}
	if m.dreams() {
		return &pending{Layer: DeepThought, About: Dreaming, Ask: "You have had no project for a while, and the days are all alike. Think up one that is yours: not a chore and nothing you have done before, but something you would love to see on this island and that nobody but you would think of. Look at what you have, what you can make, what you remember and what you like, and let it surprise you. It may take days. Start it as your project, with a title, why you want it, and its first steps, and begin with it at once."}
	}
	if m.Inner.Ponder != "" && m.may(DeepThought) {
		return &pending{Layer: DeepThought, About: Pondering, Ask: m.Inner.Ponder}
	}
	if m.may(SmallThought) && m.muses() {
		return &pending{Layer: SmallThought, About: Musing}
	}
	if m.may(Judgement) && len(m.Inner.Steps) > 0 && !m.Inner.Urged && (t.NoticedAt == 0 || m.Tick-t.NoticedAt > m.ticks(60_000)) {
		var fresh []string
		for _, s := range things(o) {
			if have := k.Kinds[s.kind]; s.cm < 1200 && have != nil && !have.Noticed && have.Met == 0 && len(have.Tried) == 0 && len(fresh) < 6 && !slices.Contains(fresh, s.kind) {
				fresh = append(fresh, s.kind)
			}
		}
		if len(fresh) > 0 {
			return &pending{Layer: Judgement, About: Noticed, Of: fresh}
		}
	}
	return nil
}

// How long it goes without a project before it thinks up one with all its might,
// and how long before it does so again.
const (
	idleMillis  = 25 * 60_000
	dreamMillis = 3 * 3_600_000
)

// dreams says whether it is time to think up a project of its own.
func (m *Mind) dreams() bool {
	in := &m.Inner
	if in.Project != nil || in.At == 0 || !m.may(DeepThought) || in.Dreamt > 0 && m.Tick-in.Dreamt < m.ticks(dreamMillis) {
		return false
	}
	since := in.Woke
	if n := len(in.Past); n > 0 {
		since = max(since, in.Past[n-1].Tick)
	}
	return m.Tick-since > m.ticks(idleMillis)
}

// strange are things in its hands or close by that it never tried, and about
// which neither a rule nor a hunch of its own says anything.
func (m *Mind) strange(o contracts.Observation) *pending {
	k, t := &m.Known, &m.Thinking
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
	return nil
}

// judges are the questions of one judgement. They go together in one request.
func (m *Mind) judges(p *pending) []Judge {
	if p.About == Noticed {
		busy := "nothing much"
		if len(m.Inner.Steps) > 0 {
			busy = m.Inner.Steps[0].words()
		}
		var names []string
		for _, kind := range p.Of {
			names = append(names, plain(kind))
		}
		return []Judge{{Name: "worth", Ask: fmt.Sprintf("This creature is busy: it wants to %s. Now it sees for the first time: %s. Would it want to stop and think about that at once, instead of finishing first?", busy, strings.Join(names, ", "))}}
	}
	out := make([]Judge, 0, len(p.Of))
	for _, kind := range p.Of {
		ask := fmt.Sprintf("Is %q good to eat, just as it is, for a small creature that eats fruit?", kind)
		if have := m.Known.Kinds[kind]; have != nil && len(have.Has) > 0 {
			ask = fmt.Sprintf("Does something good to eat grow on %q, for a small creature that eats fruit? It has seen %s on it.", kind, strings.Join(have.Has, ", "))
		}
		out = append(out, Judge{Name: "food " + kind, Ask: ask})
	}
	return out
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
		m.unanswered(*q, a.Failed, a.Micros > 0 || a.Failed == "late")
		return
	}
	t.Asking, t.Fails[q.Layer] = nil, 0
	if q.Layer == Judgement {
		m.judged(*q, a)
		return
	}
	if q.About == Drawing {
		m.drew(*q, a)
		return
	}
	if q.About == Typing {
		m.typed(a)
		return
	}
	for _, g := range a.Guesses {
		m.Known.suppose(g, q.Layer, q.Names, m.Tick)
	}
	m.thought(*q, a)
}

func (m *Mind) judged(q Asking, a Answer) {
	if q.About == Noticed {
		if a.Judged["worth"].Permille >= worthPermille {
			m.Inner.Urged = true
			var names []string
			for _, kind := range q.Of {
				names = append(names, plain(kind))
			}
			m.heard("Something new caught your eye: %s.", strings.Join(names, ", "))
		}
		return
	}
	for _, kind := range q.Of {
		switch j, ok := a.Judged["food "+kind]; {
		case !ok:
		case j.Permille >= yesPermille:
			m.Known.suppose(Guess{Says: Food, Kind: kind}, Judgement, q.Names, m.Tick)
		case j.Permille <= noPermille:
			m.Known.suppose(Guess{Says: NotFood, Kind: kind}, Judgement, q.Names, m.Tick)
		}
	}
}

// unanswered lets go of a question. A layer that gives no answers is left
// alone, longer each time, and the mind lives on by the ones below. If it may
// have been paid for, what it was about counts as asked: the same question does
// not come again under another name.
func (m *Mind) unanswered(q Asking, why string, paid bool) {
	t := &m.Thinking
	t.Asking = nil
	// A slip is soon forgotten. Where there is no model at all it asks seldom,
	// and still often enough to notice when one is back.
	wait := int64(45_000)
	if why == "off" || why == "no_money" {
		wait = 5 * 60_000
	}
	wait = min(wait<<min(t.Fails[q.Layer], 10), 30*60_000)
	t.Fails[q.Layer]++
	m.Inner.News = append(slices.Clone(q.News), m.Inner.News...)
	m.Inner.News = m.Inner.News[max(0, len(m.Inner.News)-roomNews):]
	t.After[q.Layer] = m.Tick + m.ticks(wait)
	if q.About == Strange && !paid {
		for _, k := range q.Of { // it is as strange as before
			if kind := m.Known.Kinds[k]; kind != nil {
				kind.Asked = false
			}
		}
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
		if !isStation(g.Kind) || !known(g.Kind) {
			g.Kind = ""
		}
		g.Items = slices.Clone(g.Items)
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
		if r.Says == Gives || r.Says == Fells {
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

// Facts is what a judgement rests on. It never holds its character.
type Facts struct {
	Hour    string   `json:"hour"`
	Holds   []Stack  `json:"holds"`
	Sees    []Look   `json:"sees"`
	Asks    []Look   `json:"asksAbout"`
	Eaten   []string `json:"goodToEat"`
	NotFood []string `json:"notFood"`
	Rules   []string `json:"ownRules,omitzero"`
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

// room is how long each list of facts may be. The newest stay.
const room = 60

func (m *Mind) facts(o contracts.Observation, p *pending) Facts {
	k := &m.Known
	f := Facts{Hour: hour(o), Holds: []Stack{}, Sees: []Look{}, Asks: []Look{}, Eaten: []string{}, NotFood: []string{}}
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
	for _, kind := range p.Of {
		f.Asks = append(f.Asks, k.look(kind))
	}
	return f
}

// names are all the kinds and items the facts speak of.
func (f Facts) names() []string {
	out := slices.Concat(f.Eaten, f.NotFood)
	for _, l := range slices.Concat(f.Sees, f.Asks) {
		out = append(append(out, l.Kind), l.Has...)
	}
	for _, s := range f.Holds {
		out = append(out, s.Item)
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
