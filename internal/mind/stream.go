package mind

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"symbios/generated/go/contracts"
)

// The train of thought (C16). About once a minute a language model says what
// goes through the creature's head, and what it wants next. This file decides
// when, tells the model of the moment, and takes over what it says. The rest of
// the mind lives on while it waits.

// Inner is what goes on in its head.
type Inner struct {
	Name string `json:"name,omitzero"` // the one it gave itself
	Mood string `json:"mood,omitzero"`
	// Steps are what it means to do next, in order.
	Steps   []Step   `json:"steps"`
	Project *Project `json:"project,omitzero"`
	Past    []Past   `json:"past"`
	// Memos are what it wants to keep in mind, in its own words.
	Memos []Memo `json:"memos"`
	// News is what happened since its last thought, for the next one.
	News []string `json:"news"`
	// Stuck and Urged ask for a thought soon: something failed, or something it
	// noticed is worth one.
	Stuck bool `json:"stuck,omitzero"`
	Urged bool `json:"urged,omitzero"`
	// Empty says that its last thought wanted nothing. Then it takes its time.
	Empty bool `json:"empty,omitzero"`
	Slept bool `json:"slept,omitzero"` // since it was last light
	// Vain counts the wishes in a row of which not even the first move was
	// possible. After two it turns to something else for a while, or it would stand
	// there thinking the same for ever.
	Vain  int            `json:"vain,omitzero"`
	Acted bool           `json:"acted,omitzero"` // something was done since its last thought
	At    contracts.Tick `json:"at"`             // when it last had a thought
	Free  contracts.Tick `json:"free"`           // since when it has nothing to do
	// Ponder is what a small thought found worth a long one.
	Ponder string `json:"ponder,omitzero"`
	// Songs keeps the scores it can play from memory. Works is its account
	// of all kinds of work, Mail the letters, and Bell says one is waiting.
	Songs []Song `json:"songs,omitzero"`
	Works []Opus `json:"works,omitzero"`
	Mail  []Mail `json:"mail,omitzero"`
	Bell  bool   `json:"bell,omitzero"`
	// Break is when it puts everything down for a while, and Idled how it spent
	// the last such time (leisure.go).
	Break   contracts.Tick `json:"break,omitzero"`
	Idled   Deed           `json:"idled,omitzero"`
	IdledAt contracts.Tick `json:"idledAt,omitzero"`
	Feels   string         `json:"feels,omitzero"` // the warmth, at its last look
	// Dreamt is when it last thought up a project with all its might, and Woke
	// when it last got up in the morning.
	Dreamt contracts.Tick `json:"dreamt,omitzero"`
	Woke   contracts.Tick `json:"woke,omitzero"`
	Wants  Wants          `json:"wants,omitzero"` // what its body misses (needs.go)
	// Sky is when it last saw each thing that is worth looking up at, and Gazed
	// since when it has stood out in the night for one (sky.go).
	Sky   map[contracts.Phenomenon]contracts.Tick `json:"sky,omitzero"`
	Gazed contracts.Tick                          `json:"gazed,omitzero"`
}

// Memo is a note to itself.
type Memo struct {
	Tick contracts.Tick `json:"tick"`
	Text string         `json:"text"`
}

// The room in its head, and the rhythm of its thoughts.
const (
	roomMemos = 16
	roomPast  = 12
	roomNews  = 14
	roomSteps = 12

	soonMillis  = 20_000  // after its steps are done
	stuckMillis = 60_000  // when one of them failed and there are others left
	aheadMillis = 45_000  // while it is at the last of them
	quietMillis = 100_000 // in the middle of a long one
	emptyMillis = 90_000  // when it wanted nothing the last time
	thinkMillis = 25_000  // how long it stands and thinks at most

	// Over some time it has a thought every breathMillis at most, and breaths of
	// them close together when much is going on. That sets what a day costs: an
	// island day has some six hours of light, so about 500 small thoughts.
	breathMillis = 45_000
	breaths      = 5
)

// heard notes what happened, for its next thought.
func (m *Mind) heard(form string, args ...any) {
	in := &m.Inner
	line := fmt.Sprintf(form, args...)
	if n := len(in.News); n > 0 && in.News[n-1] == line {
		return
	}
	in.News = append(in.News, line)
	if len(in.News) > roomNews {
		// Where it went is the first thing it forgets, and what failed the last.
		i := max(0, slices.IndexFunc(in.News, func(n string) bool {
			return strings.HasPrefix(n, "You went ") || strings.HasPrefix(n, "You took a close look ")
		}))
		in.News = slices.Delete(slices.Clone(in.News), i, i+1)
	}
}

// muses says whether it is time for a thought.
func (m *Mind) muses() bool {
	in := &m.Inner
	since := func(millis int64) bool { return in.At == 0 || m.Tick-in.At >= m.ticks(millis) }
	switch {
	case m.quiet(), m.Thinking.Breath > m.Tick+m.ticks((breaths-1)*breathMillis):
		return false
	case in.Empty && !in.Stuck && !in.Urged || in.Vain >= 2:
		return since(emptyMillis)
	case len(in.Steps) == 0:
		return since(soonMillis)
	case in.Stuck || in.Urged:
		return since(stuckMillis)
	case len(in.Steps) == 1:
		return since(aheadMillis) && in.Steps[0].Began > 0
	}
	return since(quietMillis)
}

// thinks says that it stands and thinks: it has nothing to do, and a thought is
// on its way or soon will be.
func (m *Mind) thinks() bool {
	if in := &m.Inner; len(in.Steps) > 0 || m.Known.Plan != nil {
		return false
	} else if a := m.Thinking.Asking; a != nil && a.About == Musing && m.Tick-a.At < m.ticks(thinkMillis) {
		return true
	} else {
		// After a time of rest its last thought is long ago, and the next one is near.
		calm := in.At > 0 && m.Thinking.Fails[SmallThought] == 0 && in.IdledAt == m.Tick
		return (m.led() || calm) && !in.Empty && in.Vain < 2 && m.Tick-max(in.At, in.Free) < m.ticks(thinkMillis)
	}
}

// led says that its thoughts lead it: one came a short while ago. Then the
// rules only pass the time, and do nothing with its things.
func (m *Mind) led() bool {
	return m.Inner.At > 0 && m.Thinking.Fails[SmallThought] == 0 && m.Tick-m.Inner.At < m.ticks(2*quietMillis)
}

// idles says whether something is only a way to pass the time.
func (v Verb) idles() bool {
	switch v {
	case GoTo, Inspect, Watch, Stay, Follow, Wander, Rest, Return, Collect, Gaze:
		return true
	}
	return false
}

// Scene is the moment as it is told to a model. What seldom changes comes
// first, so that a provider can keep it. It is data, in plain words.
type Scene struct {
	Nature    []string `json:"yourNature"`
	Name      string   `json:"yourName,omitzero"`
	Memos     []string `json:"youKeepInMind"`
	Makes     []string `json:"youCanMake"`
	From      []string `json:"whereThingsComeFrom"`
	Eaten     []string `json:"goodToEat"`
	NotFood   []string `json:"notFood"`
	Supposes  []string `json:"youSuppose,omitzero"`
	Nothing   []string `json:"triedTogetherForNothing,omitzero"`
	Past      []string `json:"yourPastProjects,omitzero"`
	Songs     []string `json:"yourSongbook,omitzero"`
	Works     []string `json:"yourWorks,omitzero"`
	Letters   []string `json:"letters,omitzero"`
	Machine   string   `json:"yourMachine,omitzero"`
	Project   *Plans   `json:"yourProject"`
	Thoughts  []string `json:"yourLastThoughts"`
	Silent    int      `json:"thoughtsSinceYouSpoke"`
	Time      string   `json:"now"`
	Body      string   `json:"yourBodySays,omitzero"`
	Holds     []string `json:"inYourPack"`
	Offers    []string `json:"couldBeMadeRightHere"`
	Making    []string `json:"atWorkInYourStations,omitzero"`
	Sees      []string `json:"youSee"`
	Ground    []string `json:"groundYouCouldDig"`
	Remembers []string `json:"placesYouRemember"`
	Doing     string   `json:"youAreDoing"`
	Next      []string `json:"youMeantToDoNext"`
	Itches    []string `json:"yourFingersItch,omitzero"`
	News      []string `json:"happenedSinceYourLastThought"`
	Day       []string `json:"yourDay,omitzero"`
	Ask       string   `json:"thinkAbout,omitzero"`
}

// Plans is a project as it is told.
type Plans struct {
	Title    string      `json:"title"`
	Why      string      `json:"why"`
	Since    string      `json:"since"`
	Steps    []Milestone `json:"steps"`
	Building string      `json:"building,omitzero"`
	Drawing  [][]string  `json:"drawing,omitzero"`
}

// Shorten drops the oldest line of its longest list, for a model that takes no
// more. It says whether there was one.
func (s *Scene) Shorten() bool {
	var longest *[]string
	most := 0
	for _, l := range []*[]string{&s.Thoughts, &s.Works, &s.Songs, &s.Letters, &s.Memos, &s.Past, &s.Day, &s.News, &s.NotFood, &s.Eaten, &s.From, &s.Makes, &s.Remembers, &s.Ground, &s.Supposes, &s.Nothing, &s.Sees} {
		n := 0
		for _, line := range *l {
			n += len(line)
		}
		if n > most {
			longest, most = l, n
		}
	}
	if longest == nil {
		return false
	}
	*longest = (*longest)[1:]
	return true
}

// words tell a character as it would feel to have it. Only the question to a
// model holds them, and the model is told never to repeat them (D11).
func (c Character) words() []string {
	level := func(n int, all [4]string) string {
		switch {
		case n >= 750:
			return all[0]
		case n >= 550:
			return all[1]
		case n >= 350:
			return all[2]
		}
		return all[3]
	}
	return []string{
		level(c.Curious, [4]string{"What you do not know pulls at you. You can hardly leave it alone.", "You like to find out how things are.", "You look at new things when they come your way.", "You like what you know better than what is new."}),
		level(c.Careful, [4]string{"You look twice before you go near a thing, and you like to know the way back.", "You think for a moment before you risk something.", "You do not worry much.", "You jump in first and think afterwards."}),
		level(c.Patient, [4]string{"You stay with a thing until it is done, however long it takes.", "You can wait when it is worth it.", "Waiting bores you a little.", "You want to see something happen now, and you drop what drags on."}),
		level(c.Playful, [4]string{"You play with everything, tease the animals, and love to do things that are of no use at all.", "You like a bit of fun.", "You have fun when the work is done.", "You are earnest, and what you do has a purpose."}),
	}
}

// moment is a time as it would say it.
func (m *Mind) moment(at contracts.Tick) string {
	// The world begins at six in the morning.
	minutes := int64(at)*m.StepMS*1440/dayMillis + 6*60
	return fmt.Sprintf("day %d, %02d:%02d", minutes/1440+1, minutes/60%24, minutes%60)
}

// weather is what it feels of the air and the light.
func weather(o contracts.Observation) string {
	v := map[contracts.EnvironmentVariable]float64{}
	for _, e := range o.Environment.Variables {
		v[e.Variable] = e.Value
	}
	air := []string{hour(o)}
	switch light := o.Environment.Daylight; {
	case light < 0.02:
		air = append(air, "dark")
	case light < 0.15:
		air = append(air, "half dark")
	}
	if len(o.Environment.Variables) > 0 {
		air = append(air, heat(v[contracts.EnvironmentVariableAirTemperature]))
	}
	rain := v[contracts.EnvironmentVariablePrecipitationRate]
	switch {
	case rain > 0 && v[contracts.EnvironmentVariableAirTemperature] < 0:
		air = append(air, "it snows")
	case rain > 3:
		air = append(air, "it pours")
	case rain > 0:
		air = append(air, "it rains")
	case v[contracts.EnvironmentVariableCloudCover] > 0.7:
		air = append(air, "grey sky")
	case v[contracts.EnvironmentVariableCloudCover] < 0.25 && len(o.Environment.Variables) > 0:
		air = append(air, "clear sky")
	}
	if v[contracts.EnvironmentVariableWindSpeed] > 7 {
		air = append(air, "windy")
	}
	for _, p := range aloft(o) {
		air = append(air, skies[p][0])
	}
	if rain <= 0 && len(o.Environment.Variables) > 0 {
		air = append(air, "no rain")
	}
	line := strings.Join(air, ", ")
	if w := o.Self.Warmth; w != nil {
		if in := shelter(*w); in != "" {
			line += ". You are " + in + ", and here it feels " + heat(w.FeltCelsius)
		} else if felt := heat(w.FeltCelsius); felt != heat(v[contracts.EnvironmentVariableAirTemperature]) {
			line += ". To you it feels " + felt
		}
		falls := ""
		if rain > 0 && v[contracts.EnvironmentVariableAirTemperature] <= 0 {
			falls = "snow"
		} else if rain > 0 {
			falls = "rain"
		}
		if on := onIt(*w, falls); on != "" {
			line += ". " + on
		}
	}
	return line
}

// Ref is what a mark in a scene stands for.
type Ref struct {
	Thing string `json:"thing"`
	Kind  string `json:"kind"`
}

// scene tells the moment. It returns the marks it used, and every name an
// answer may use.
func (m *Mind) scene(o contracts.Observation, p *pending) (Scene, map[string]Ref, []string) {
	k, in := &m.Known, &m.Inner
	refs, names := map[string]Ref{}, map[string]bool{}
	name := func(all ...string) {
		for _, n := range all {
			names[n] = true
		}
	}
	name(water)
	from := o.Self.Transform.Position
	where := func(at contracts.Vec3) string {
		if cm := distance(from, at); cm > 150 {
			return fmt.Sprintf("%d m %s", cm/100, way(from, at))
		}
		return "right here"
	}
	s := Scene{Nature: m.Character.words(), Name: in.Name, Memos: []string{}, Makes: []string{}, From: []string{}, Eaten: []string{}, NotFood: []string{}, Thoughts: []string{},
		Holds: []string{}, Offers: []string{}, Sees: []string{}, Ground: []string{}, Remembers: []string{}, Next: []string{}, News: in.News, Ask: p.Ask}
	if s.News == nil {
		s.News = []string{}
	}
	for _, n := range in.Memos {
		s.Memos = append(s.Memos, n.Text)
	}
	for _, id := range slices.Sorted(maps.Keys(k.Skills)) {
		c := k.Skills[id]
		line := c.Makes + ": " + stacks(c.Needs)
		if c.Tool != "" {
			line += ", with " + c.Tool
		}
		if c.Station != "" {
			line += ", at the " + c.Station
		}
		if c.Row >= 3 {
			line += " (failed the last times)"
		}
		name(c.Makes)
		for _, n := range c.Needs {
			name(n.Item)
		}
		if len(s.Makes) < room {
			s.Makes = append(s.Makes, line)
		}
	}
	gives := map[string][]string{}
	for _, id := range slices.Sorted(maps.Keys(k.Rules)) {
		if r := k.Rules[id]; r.Says == Gives || r.Says == Fells {
			how := plain(r.Kind)
			if r.Says == Fells {
				if known := k.Kinds[r.Kind]; known != nil && known.Is == "part of the landscape" {
					how += " (dismantled)"
				} else {
					how += " (felled)"
				}
			} else if strings.HasPrefix(r.Kind, groundGroup) {
				how += " (dug)"
			}
			gives[r.Item] = append(gives[r.Item], how)
			name(r.Item)
		}
	}
	for _, item := range slices.Sorted(maps.Keys(gives)) {
		if len(s.From) < room {
			s.From = append(s.From, item+": "+strings.Join(first(gives[item], 5), ", "))
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(k.Kinds)) {
		switch k.Kinds[kind].Tried[Eat] {
		case Good:
			s.Eaten = append(s.Eaten, plain(kind))
		case Result(contracts.ActionReasonCodeNotFood):
			s.NotFood = append(s.NotFood, plain(kind))
		}
	}
	s.Eaten, s.NotFood = first(slices.Compact(s.Eaten), room), first(slices.Compact(s.NotFood), 16)
	for _, id := range slices.Sorted(maps.Keys(k.Hunches)) {
		if g := k.Hunches[id].Guess; g.Says != NotFood && len(s.Supposes) < 16 {
			s.Supposes = append(s.Supposes, k.Hunches[id].Guess.words())
		}
	}
	for _, id := range slices.Sorted(maps.Keys(k.Bygone)) {
		// The first word of a hunch can be the station it was tried at.
		words := strings.Fields(strings.TrimPrefix(id, string(Together)))
		if len(words) == 0 || k.cameOf(strings.Split(words[len(words)-1], "+")) {
			continue
		}
		if len(s.Nothing) < 30 {
			s.Nothing = append(s.Nothing, strings.TrimSpace(strings.TrimPrefix(id, string(Together))))
		}
	}
	for _, d := range slices.Backward(in.Past) {
		how := "finished"
		if !d.Finished {
			how = "let go"
		}
		s.Past = append(s.Past, d.Title+" ("+how+", "+m.moment(d.Tick)+")")
	}
	if j := in.Project; j != nil {
		s.Project = &Plans{Title: j.Title, Why: j.Why, Since: m.moment(j.Since), Steps: j.Steps}
		if b := j.Building; b != nil {
			laid, all := b.Done()
			s.Project.Drawing = b.Layers
			need := map[string]int64{}
			for i, d := range b.drawn() {
				if i >= len(b.Laid) || b.Laid[i] == '.' {
					need[d.item]++
				}
			}
			s.Project.Building = fmt.Sprintf("%d of %d blocks laid", laid, all)
			for _, item := range slices.Sorted(maps.Keys(need)) {
				s.Project.Building += fmt.Sprintf("; still needs %d %s", need[item], item)
				name(item)
			}
		}
	}
	for i := len(m.Thinking.Notes) - 1; i >= 0 && m.Thinking.Notes[i].Said == ""; i-- {
		if m.Thinking.Notes[i].About == Musing {
			s.Silent++
		}
	}
	for _, n := range m.Thinking.Notes[max(0, len(m.Thinking.Notes)-5):] {
		line := m.moment(n.Tick) + " " + n.Thought
		if n.Said != "" {
			line += " [you said: " + n.Said + "]"
		}
		s.Thoughts = append(s.Thoughts, line)
	}
	for _, w := range in.Works[max(0, len(in.Works)-6):] {
		s.Works = append(s.Works, m.moment(w.Tick)+" you "+w.Text)
	}
	s.Songs = m.repertoire()
	for _, song := range in.Songs {
		name(song.mark())
	}
	s.Letters = m.letters()
	if d := m.Desk; d != nil && d.Strokes > 0 {
		s.Machine = fmt.Sprintf("you have %d files on it", len(d.Files))
		if d.Making != "" {
			s.Machine += ", and you are making: " + d.Making
		}
	}
	s.Time = m.moment(m.Tick) + ", " + weather(o)
	s.Body = m.bodySays()
	if o.Self.Inventory != nil {
		for _, i := range o.Self.Inventory.Items {
			s.Holds = append(s.Holds, fmt.Sprintf("%d %s", i.Quantity, i.ItemType))
			name(string(i.ItemType))
		}
	}
	for _, r := range offers(o) {
		line := string(r.Outputs[0].ItemType) + " of "
		var parts []string
		for _, i := range r.Inputs {
			parts = append(parts, fmt.Sprintf("%d %s", i.Quantity, i.ItemType))
		}
		line += strings.Join(parts, " + ")
		if k.Skills[string(r.RecipeID)] == nil {
			line += " (you have never made that)"
		}
		name(string(r.Outputs[0].ItemType))
		if len(s.Offers) < 24 {
			s.Offers = append(s.Offers, line)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(k.Jobs)) {
		j, line := k.Jobs[id], ""
		if p := k.Places[id]; p != nil {
			line = " in the " + plain(p.Kind) + ", " + where(p.At)
		}
		if o.Workshop != nil && slices.ContainsFunc(o.Workshop.Pickups, func(r contracts.ReadyPickup) bool { return string(r.StationEntityID) == id }) {
			line += ", ready to get"
		}
		s.Making = append(s.Making, fmt.Sprintf("%s%s, for %d minutes now", j.Out, line, int64(m.Tick-j.Since)*m.StepMS/60_000))
		name(j.Out)
	}
	// Of each kind the nearest three. A mark stands for each thing.
	count := map[string]int{}
	near := things(o)
	slices.SortStableFunc(near, func(a, b thing) int { return cmp.Compare(a.cm, b.cm) })
	inSight := map[string]bool{}
	for _, t := range near {
		inSight[t.id] = true
		if count[t.kind]++; count[t.kind] > 3 || len(s.Sees) >= 24 {
			continue
		}
		mark := fmt.Sprintf("t%d", len(s.Sees)+1)
		refs[mark] = Ref{t.id, t.kind}
		name(t.kind)
		s.Sees = append(s.Sees, mark+" "+t.called()+" ("+t.is()+"), "+where(t.at)+t.demeanour()+m.hints(t))
		for _, i := range t.products() {
			name(string(i.ItemType))
		}
		if t.entity != nil && t.entity.Trade != nil {
			for _, side := range [][]contracts.ItemStack{t.entity.Trade.Wants, t.entity.Trade.Gives} {
				for _, i := range side {
					name(string(i.ItemType))
				}
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(k.Places)) {
		p := k.Places[id]
		for _, stacks := range [][]Stack{p.Store, p.Wants, p.Gives} {
			for _, i := range stacks {
				name(i.Item)
			}
		}
	}
	for _, b := range o.Blocks.Nearest {
		if g := string(b.Material); natural[g] {
			s.Ground = append(s.Ground, g+", "+where(corner(o, b.B)))
			name(groundGroup + g)
			inSight[groundGroup+g] = true
		}
	}
	for _, g := range slices.Sorted(maps.Keys(k.Ground)) {
		if !inSight[groundGroup+g] && distance(from, k.Ground[g].At) >= 400 {
			if distance(from, k.Ground[g].At) < 15000 {
				s.Ground = append(s.Ground, g+", remembered, "+where(k.Ground[g].At))
			}
			name(groundGroup + g)
		}
	}
	for _, id := range m.worthKnowing(from, inSight) {
		place := k.Places[id]
		mark := fmt.Sprintf("p%d", len(s.Remembers)+1)
		refs[mark] = Ref{id, place.Kind}
		what := plain(place.Kind)
		if place.Moves {
			what = place.Named + ", the " + what + ", when you last saw it"
		}
		switch {
		case place.Own && place.Is == "bed":
			what = "where you planted " + what
			if n := k.planted(place.Kind); n > mostAlike {
				what += fmt.Sprintf(" (%d such places)", n)
			}
		case place.Own:
			what = "your building: " + what
		case place.Bed:
			what += " (to sleep in)"
		case place.Box && place.Inside:
			what += ", " + stored(place.Store, place.Room)
		case len(place.Had) > 0:
			what += " with " + strings.Join(place.Had, ", ")
			name(place.Had...)
		}
		if place.Before {
			what += " (as you know it from the other island)"
		}
		s.Remembers = append(s.Remembers, mark+" "+what+", "+where(place.At))
	}
	if p.About != DayOver {
		s.Itches = m.itches(o, near)
		if song := m.toKeep(); song != "" {
			s.Itches = append(s.Itches, "you could keep "+song+" on your machine, or play it again")
		}
	}
	s.Doing = "nothing"
	if d := m.Doing; d != nil && d.Idea.Verb != Think {
		s.Doing = d.Idea.now()
	}
	for _, n := range in.Steps {
		s.Next = append(s.Next, n.words())
	}
	if p.About == DayOver {
		for _, e := range k.Moments {
			if e.Tick > m.Thinking.DayAt && e.Weight >= 300 {
				s.Day = append(s.Day, m.moment(e.Tick)+" "+e.words())
			}
		}
		s.Day = s.Day[max(0, len(s.Day)-40):]
	}
	return s, refs, slices.Sorted(maps.Keys(names))
}

func stacks(all []Need) string {
	var out []string
	for _, n := range all {
		out = append(out, fmt.Sprintf("%d %s", n.Count, n.Item))
	}
	return strings.Join(out, " + ")
}

// hints say what it sees that it could do with a thing.
func (m *Mind) hints(t thing) string {
	out := ""
	var has []string
	for _, p := range t.products() {
		has = append(has, string(p.ItemType))
	}
	switch {
	case len(has) > 0:
		out += ", has " + strings.Join(has, " and ") + " to take"
		if !t.offersGather() {
			out += " once there is room in your pack"
		}
	case t.offersGather():
		out += ", something to take"
	}
	if t.scenery != nil && t.scenery.Clearable {
		if t.clearing() == Dismantle {
			out += ", can be dismantled for materials with fell"
		} else {
			out += ", can be felled"
		}
	}
	if t.scenery != nil && t.scenery.Stage != nil {
		out += ", " + string(*t.scenery.Stage)
	}
	if t.entity != nil {
		if state := t.entity.StationState; state != nil && isHearth(t.kind) {
			out += map[contracts.ObservedStationState]string{contracts.ObservedStationStateRunning: ", a fire burns in it", contracts.ObservedStationStateReady: ", burnt down, something is left in the ashes", contracts.ObservedStationStateIdle: ", no fire in it"}[*state]
		} else if state != nil {
			out += ", " + string(*state)
		}
		if slices.Contains(t.entity.Affordances, contracts.ActionKindSleep) {
			out += ", one can sleep in it"
		}
		if strings.HasPrefix(t.kind, curio) || t.kind == egg {
			out += ", small enough to take along"
		}
		if t.entity.Trade != nil {
			out += board(*t.entity.Trade)
		}
		if t.entity.Restoration != nil {
			out += ruin(*t.entity.Restoration)
			if t.entity.Hint != nil {
				out += ". What one can still see there: " + *t.entity.Hint
			} else if p := m.Known.Places[t.id]; p != nil && p.Hint != "" {
				out += ". What you saw there from close by: " + p.Hint
			}
		}
		if p := m.Known.Places[t.id]; t.box() && t.entity.FreeSlots == nil && p != nil && p.Inside {
			out += ", " + stored(p.Store, p.Room) + " when you last looked"
		} else if t.box() && t.entity.FreeSlots != nil {
			var all []Stack
			for _, i := range t.entity.Holds {
				all = append(all, Stack{string(i.ItemType), i.Quantity})
			}
			out += ", " + stored(all, int(*t.entity.FreeSlots))
		} else if t.box() {
			out += ", one can keep things in it"
		}
		switch e := t.entity; {
		case e.UnreadLetters != nil && *e.UnreadLetters > 0:
			out += fmt.Sprintf(", %d letters for you in it", *e.UnreadLetters)
		case e.UnreadLetters != nil:
			out += ", empty"
		case e.WorkTitle != nil && t.kind == chart:
			if p := m.Known.Places[t.id]; p == nil || !p.Read {
				out += ", and you have not read it"
			}
		case e.WorkTitle != nil && t.kind == bottle:
			if p := m.Known.Places[t.id]; p != nil && p.Read {
				out += ", with the letter that you have read"
			} else {
				out += ", with a letter in it"
			}
		case e.WorkTitle != nil:
			out += ", on it: " + strconv.Quote(string(*e.WorkTitle))
		case len(e.Bears) > 0:
			out += ", still empty"
		}
	}
	if t.water != nil {
		if t.water.Hole != nil {
			out += ", frozen, with a hole in the ice"
		} else if t.water.Frozen != nil {
			out += ", frozen"
		}
		if p := m.Known.Places[t.id]; p != nil && p.Bites > 0 {
			out += fmt.Sprintf(", %d times something bit here", p.Bites)
		} else if p != nil && p.Casts >= barrenAfter {
			out += ", nothing ever bites here"
		}
	}
	if kind := m.Known.Kinds[t.kind]; kind == nil || kind.Met == 0 && len(kind.Tried) == 0 {
		out += ", new to you"
	}
	return out
}

// mostAlike is how many places of one kind a question names, but for what it built.
const mostAlike = 2

// planted is how many places it knows in which it planted one kind.
func (k *Known) planted(kind string) int {
	n := 0
	for _, p := range k.Places {
		if p.Own && p.Is == "bed" && p.Kind == kind {
			n++
		}
	}
	return n
}

// worthKnowing are the places out of sight that a plan may need: the nearest
// water that is good to drink, beds and stations, what is its own, and where
// there was something to take.
func (m *Mind) worthKnowing(from contracts.Vec3, inSight map[string]bool) []string {
	k := &m.Known
	worth := map[string]int{}
	drink, near := "", 0
	for id, p := range k.Places { // in any order: the nearest is the nearest
		if cm := distance(from, p.At); strings.HasPrefix(p.Kind, "water.") && k.good(p.Kind, Drink) && (drink == "" || cm < near || cm == near && id < drink) {
			drink, near = id, cm
		}
	}
	for id, p := range k.Places {
		if inSight[id] || p.Moves && p.Named == "" {
			continue
		}
		w := 0
		switch {
		case id == drink:
			w = 2000
		case p.Own:
			w = 900
		case p.Moves:
			w = 700
		case p.Bed:
			w = 800
		case isStation(p.Kind), p.Box, p.Stages > 0:
			w = 850
		case strings.HasPrefix(p.Kind, curio):
			w = 420 * k.sure(p, m.Tick, m.StepMS) / 1000
		case strings.HasPrefix(p.Kind, "water."):
			w = 500
		case len(p.Had) > 0:
			w = 400 * k.sure(p, m.Tick, m.StepMS) / 1000
		case p.Is == "thing" && strings.HasPrefix(p.Kind, "furniture."):
			w = 350
			if p.Went > 0 && m.Tick-p.Went < m.ticks(30*60_000) {
				// The stool it just sat on still matters, even when
				// every tree and pile nearby has something to take.
				w = 800
			}
		case p.Good > 0:
			w = 300 * k.sure(p, m.Tick, m.StepMS) / 1000
		}
		if w > 0 {
			worth[id] = w*100 - distance(from, p.At)/2
		}
	}
	order := slices.Sorted(maps.Keys(worth))
	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(worth[b], worth[a]) })
	kinds := map[string]int{}
	order = slices.DeleteFunc(order, func(id string) bool {
		p := k.Places[id]
		what := p.Kind + strings.Join(p.Had, "+")
		kinds[what]++
		return kinds[what] > mostAlike && (!p.Own || p.Is == "bed")
	})
	return first(order, 14)
}

// Wish is one step as a model asked for it.
type Wish struct {
	Do    Deed     `json:"do"`
	What  string   `json:"what,omitzero"`
	Items []string `json:"items,omitzero"`
	Count int64    `json:"count,omitzero"`
}

// Change is what a thought does to its project.
type Change struct {
	Do      string            `json:"do"` // start, update, finish or drop
	Title   string            `json:"title,omitzero"`
	Why     string            `json:"why,omitzero"`
	Steps   []Milestone       `json:"steps,omitzero"`
	Blocks  map[string]string `json:"blocks,omitzero"` // a drawing: its marks and its layers
	Drawing [][]string        `json:"drawing,omitzero"`
}

// Inwards is what a thought says besides its words.
type Inwards struct {
	Said     string   `json:"said,omitzero"`
	Mood     string   `json:"mood,omitzero"`
	Name     string   `json:"name,omitzero"`
	KeepOn   bool     `json:"keepOn,omitzero"` // the steps it had stay as they are
	Steps    []Wish   `json:"steps,omitzero"`
	Project  *Change  `json:"project,omitzero"`
	Remember string   `json:"remember,omitzero"`
	Memos    []string `json:"memos,omitzero"` // at the end of a day: all it keeps in mind
	Ponder   string   `json:"ponder,omitzero"`
	// What it has to say with its steps to write, paint, carve, play or send.
	Work   *Piece  `json:"work,omitzero"`
	Tune   *Melody `json:"tune,omitzero"`
	Letter string  `json:"letter,omitzero"`
}

// Piece is a work as a thought sees it.
type Piece struct {
	Title   string     `json:"title,omitzero"`
	Words   string     `json:"words,omitzero"`
	Picture []string   `json:"picture,omitzero"`
	Shape   [][]string `json:"shape,omitzero"`
}

// thought takes over what came to its mind.
func (m *Mind) thought(q Asking, a Answer) {
	in := &m.Inner
	w := a.Inwards
	in.At, in.Stuck, in.Urged, in.Acted = m.Tick, false, false, false
	n := Note{Tick: m.Tick, Layer: q.Layer, About: q.About, Thought: m.unsaid(a.Thought), Said: m.unsaid(w.Said)}
	if n.Thought != "" || n.Said != "" {
		m.Thinking.Notes = append(m.Thinking.Notes, n)
		m.Thinking.Notes = m.Thinking.Notes[max(0, len(m.Thinking.Notes)-roomNotes):]
	}
	if mood := m.unsaid(w.Mood); mood != "" {
		in.Mood = short(mood, 60)
	}
	if in.Name == "" && !names(w.Name) {
		in.Name = named(w.Name)
	}
	if note := m.unsaid(w.Remember); note != "" && !slices.ContainsFunc(in.Memos, func(o Memo) bool { return o.Text == note }) {
		in.Memos = append(in.Memos, Memo{m.Tick, note})
		in.Memos = in.Memos[max(0, len(in.Memos)-roomMemos):]
	}
	if q.About == DayOver && len(w.Memos) > 0 {
		m.rethink(w.Memos)
	}
	if w.Project != nil {
		m.change(*w.Project, q)
	}
	in.Ponder = short(m.unsaid(w.Ponder), 300)
	if q.About == DayOver || q.About == Gazing {
		return // it sleeps, and tomorrow is another day
	}
	if w.KeepOn && len(w.Steps) == 0 {
		in.Empty = len(in.Steps) == 0
		return
	}
	// What its body needs its hands see to first, whatever comes to its mind.
	var care []Step
	for len(in.Steps) > 0 && in.Steps[0].Care {
		care, in.Steps = append(care, in.Steps[0]), in.Steps[1:]
	}
	defer func() { in.Steps = append(care, in.Steps...) }()
	steps, calm := []Step{}, int64(0)
	if w.KeepOn {
		for _, s := range in.Steps {
			if s.leisure() {
				calm += s.Count
			}
		}
	}
	for _, wish := range first(w.Steps, roomSteps) {
		s, why := m.means(wish, q)
		if why == "" && s.Tune == nil {
			why = m.bring(&s, w, q.Layer)
		}
		if why != "" {
			m.heard("You wanted to %s %s, but %s.", strings.ReplaceAll(string(wish.Do), "_", " "), wish.What, why)
			continue
		}
		if s.leisure() {
			if calm += s.Count; calm > mostLeisure {
				continue // that much rest is enough before the next thought
			}
		}
		s.By = q.Layer
		steps = append(steps, s)
	}
	in.Empty = len(steps) == 0
	if w.KeepOn {
		steps = first(append(slices.Clone(in.Steps), steps...), 2*roomSteps)
	} else if m.quiet() {
		// A thought that comes late does not end its rest. What it wants comes after.
		in.Steps = append(slices.Clone(in.Steps[:1]), steps...)
		return
	}
	// What it was at and wants still, it simply goes on with.
	same := len(in.Steps) > 0 && len(steps) > 0 && in.Steps[0].same(steps[0])
	if same {
		steps[0] = in.Steps[0]
	}
	in.Steps = steps
	if len(steps) > 0 && !w.KeepOn && !same && len(care) == 0 {
		m.breakOff()
	}
}

// same says whether two steps want the same thing.
func (s Step) same(t Step) bool {
	return s.Do == t.Do && s.Kind == t.Kind && s.Thing == t.Thing && s.Way == t.Way && slices.Equal(s.Items, t.Items) && s.says(t)
}

// breakOff leaves off what its body is at, to follow a new wish at once.
func (m *Mind) breakOff() {
	m.Known.Plan = nil
	if m.Doing == nil {
		m.Still = 0
		return
	}
	asked, left := m.Doing.Asked, m.Doing.Command.CommandID
	m.Doing.Step = false
	m.finish(contracts.ActionStatusCancelled, new(contracts.ActionReasonCodeSuperseded))
	if asked {
		m.Leaves = &left
	}
	m.Still = 0
}

// rethink replaces its notes. What it kept word for word keeps its age.
func (m *Mind) rethink(texts []string) {
	var out []Memo
	for _, t := range texts {
		if t = m.unsaid(t); t == "" || len(out) == roomMemos || slices.ContainsFunc(out, func(o Memo) bool { return o.Text == t }) {
			continue
		}
		at := m.Tick
		for _, was := range m.Inner.Memos {
			if was.Text == t {
				at = was.Tick
			}
		}
		out = append(out, Memo{at, t})
	}
	if len(out) > 0 {
		m.Inner.Memos = out
	}
}

// change starts, changes or ends its project.
func (m *Mind) change(c Change, q Asking) {
	in := &m.Inner
	end := func(finished bool) {
		if in.Project == nil {
			return
		}
		in.Past = append(in.Past, Past{in.Project.Title, m.Tick, finished})
		in.Past = in.Past[max(0, len(in.Past)-roomPast):]
		weight := 500
		if finished {
			weight = 900
		}
		m.Known.remember(Moment{Tick: m.Tick, Verb: "project", Kind: in.Project.Title, Came: map[bool]Result{true: Good, false: "let_go"}[finished], Weight: weight})
		if b := in.Project.Building; b != nil && b.Site != nil {
			if laid, _ := b.Done(); laid > 0 && m.Known.Places[cellName(*b.Site)] == nil && m.View != nil {
				m.built(*m.View)
			}
		}
		in.Project = nil
	}
	title := short(m.unsaid(c.Title), 80)
	if title == "" && c.Title != "" {
		title = "An idea of its own"
	}
	switch c.Do {
	case "finish":
		end(true)
	case "drop":
		end(false)
	case "start":
		if title == "" {
			return
		}
		end(false)
		in.Project = &Project{Title: title, Since: m.Tick, Touched: m.Tick, Steps: []Milestone{}}
		m.Known.News = m.Tick
		fallthrough
	case "update":
		if in.Project == nil {
			return
		}
		if title != "" {
			in.Project.Title = title
		}
		if why := m.unsaid(c.Why); why != "" {
			in.Project.Why = short(why, 200)
		}
		if len(c.Steps) > 0 {
			in.Project.Steps = []Milestone{}
			for _, s := range first(c.Steps, 12) {
				if t := m.unsaid(s.Text); t != "" {
					in.Project.Steps = append(in.Project.Steps, Milestone{short(t, 120), s.Done})
				}
			}
		}
		if len(c.Drawing) > 0 {
			b, why := m.draws(c, q)
			switch was := in.Project.Building; {
			case why != "":
				m.heard("You drew a building, but %s.", why)
			case was != nil && was.Site != nil:
				// The same spot: what stands there already is found again.
				b.Site, b.Laid = was.Site, slices.Repeat([]byte{'.'}, len(b.drawn()))
				in.Project.Building = b
			default:
				in.Project.Building = b
			}
		}
	}
}

// draws checks a drawing.
func (m *Mind) draws(c Change, q Asking) (*Building, string) {
	b := &Building{Blocks: map[string]string{}, Layers: c.Drawing}
	for _, mark := range slices.Sorted(maps.Keys(c.Blocks)) {
		item := c.Blocks[mark]
		if r := []rune(mark); len(r) != 1 || mark == empty || mark == " " {
			return nil, fmt.Sprintf("the mark %q is not one letter", short(mark, 10))
		}
		if group, _, _ := strings.Cut(item, "."); !q.knows(item) || group != "block" && group != "furniture" && group != "station" && item != "material.torch" && item != "material.candle" {
			return nil, fmt.Sprintf("%s is no block or furniture you know", short(item, 40))
		}
		b.Blocks[mark] = item
	}
	if len(c.Drawing) > mostLayers {
		return nil, fmt.Sprintf("it is %d layers high, and you reach only %d", len(c.Drawing), mostLayers)
	}
	for _, layer := range c.Drawing {
		if len(layer) > mostAcross {
			return nil, fmt.Sprintf("it is wider than %d blocks", mostAcross)
		}
		for _, row := range layer {
			if len([]rune(row)) > mostAcross || len(row) != len([]rune(row)) {
				return nil, fmt.Sprintf("it is wider than %d blocks", mostAcross)
			}
			for _, r := range row {
				if mark := string(r); mark != empty && mark != " " && b.Blocks[mark] == "" {
					return nil, fmt.Sprintf("the mark %q stands for nothing", mark)
				}
			}
		}
	}
	if len(b.drawn()) == 0 {
		return nil, "there is no block in it"
	}
	if why := b.misdrawn(); why != "" {
		return nil, why
	}
	return b, ""
}

// knows says whether a question named a thing.
func (q Asking) knows(name string) bool { return slices.Contains(q.Names, name) }

// means works out what a wish is about, or says why it cannot.
func (m *Mind) means(w Wish, q Asking) (Step, string) {
	s := Step{Do: w.Do, Count: min(max(1, w.Count), 64)}
	what := strings.TrimSpace(w.What)
	if (w.Do == DoPlay || w.Do == DoSend) && strings.HasPrefix(what, "song") {
		song := m.song(what)
		if !q.knows(what) || song == nil {
			return s, "you no longer remember that piece"
		}
		if w.Do == DoSend {
			if !song.OnIsland {
				return s, "you have not played that piece on this island"
			}
			s.Words, s.Count = "\n\n?song="+string(song.Command.CommandID), 1
			return s, ""
		}
		p := song.Command.Action.PlayParams
		s.Kind, s.Tune, s.Count = string(p.ItemType), &p.Tune, 1
		return s, ""
	}
	if r, ok := q.Refs[what]; ok {
		s.Thing, s.Kind = r.Thing, r.Kind
	} else if _, ok := ways[what]; ok {
		s.Way = what
	} else if what != "" {
		if s.Kind = q.named(what, w.Do); s.Kind == "" || s.Kind == "material.water" {
			s.Kind = cmp.Or(m.Known.waters(what, w.Do), s.Kind)
		}
		if s.Kind == "" {
			s.Kind = m.Known.recalls(what)
		}
	}
	const unknown = "you do not know what that is"
	switch w.Do {
	case DoExplore:
		if s.Way == "" {
			s.Kind, s.Thing = "", ""
		}
		s.Count = min(s.Count, 5)
	case DoRest, DoNap, DoFish:
		if w.Count == 0 {
			s.Count = 8
		}
		s.Count = min(s.Count, mostLeisure)
		if s.Do == DoFish && !strings.HasPrefix(s.Kind, "water.") || s.Way != "" {
			s.Thing, s.Kind, s.Way = "", "", "" // then its hands find a place
		}
	case DoFire:
		if s.Count = 1; !isHearth(s.Kind) {
			s.Thing, s.Kind, s.Way = "", "", "" // then its hands find one
		}
	case DoIce:
		if s.Count = 1; !strings.HasPrefix(s.Kind, "water.") {
			s.Thing, s.Kind, s.Way = "", "", "" // then its hands find some
		}
	case DoDesk:
		if s.Kind != machine {
			s.Thing, s.Kind, s.Way = "", machine, ""
		}
		if !q.knows(machine) && !m.Known.knowsA(machine) {
			return s, unknown
		}
		if d := m.Desk; d != nil && d.Later > m.Tick {
			return s, "its screen was dark a while ago"
		}
		if w.Count == 0 {
			s.Count = 12
		}
		s.Count = min(max(3, s.Count), mostDesk)
	case DoBuild:
		if m.Inner.Project == nil {
			return s, "you have no project to build something for"
		}
		if w.Count == 0 {
			s.Count = 1 // until it stands
		}
	case DoTry:
		for _, item := range first(w.Items, 4) {
			if item = q.named(item, DoGet); item == "" {
				return s, unknown
			} else if !slices.Contains(s.Items, item) {
				s.Items = append(s.Items, item)
			}
		}
		if slices.Sort(s.Items); len(s.Items) == 0 {
			return s, unknown
		}
		if s.Kind != "" && !isStation(s.Kind) {
			s.Kind = ""
		}
		s.Thing = ""
	case DoDig:
		if s.Kind = strings.TrimPrefix(s.Kind, groundGroup); s.Kind == "" {
			return s, unknown
		}
		// By the block's name it means the ground that gives it.
		if g, ok := strings.CutPrefix(s.Kind, "block."); ok {
			s.Kind = g
			for ground := range natural { // in any order: only what it has dug counts
				if r := m.Known.Rules[ruleName(groundGroup+ground, Gives, "block."+g)]; r != nil && !natural[g] {
					s.Kind = min(ground, s.Kind)
				}
			}
		}
		s.Thing = ""
	case DoGo:
		if s.Kind == "" && s.Way == "" {
			return s, unknown
		}
	case DoGet:
		if s.Kind == "" {
			return s, unknown
		}
		if s.Thing != "" {
			s.Items = w.Items
		}
	case DoRestore, DoTrade:
		s.Count, s.Way, s.Items = 1, "", nil
		if p := m.Known.Places[s.Thing]; p == nil || p.Stages == 0 || p.Gives == nil && s.Do == DoTrade {
			s.Thing, s.Kind = "", "" // then its hands know which
		}
		return s, ""
	case DoPutIn, DoTakeOut:
		return m.boxes(s, w, q)
	case DoCall, DoFeed, DoStroke, DoThrow, DoNameThing:
		return m.animals(s, w, q)
	case DoWrite, DoPaint, DoCarve, DoPlay, DoSend, DoRead:
		s.Count = 1
	case DoLook, DoWatch, DoFollow, DoEat, DoDrink, DoFell, DoSetDown, DoPickUp, DoPlant, DoWater, DoMake:
		if looks := s.Do == DoLook || s.Do == DoWatch; looks && overhead(what) {
			s.Thing, s.Kind, s.Way = "", sky, ""
		} else if looks && s.Kind == "" && s.Way != "" {
			s.Do = DoExplore // it wants to see what is there
		}
		if s.Kind == "" && s.Do != DoExplore {
			return s, unknown
		}
		s.Count = min(s.Count, 32)
	default:
		return s, "you cannot do that"
	}
	return s, ""
}

// waters is the kind of water that a word means, for one who wants to go there
// or drink from it. Of the water in its pack it says nothing.
func (k *Known) waters(what string, do Deed) string {
	switch do {
	case DoGo, DoLook, DoWatch, DoDrink, DoFish, DoIce:
	default:
		return ""
	}
	word := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(what, "the "), "material."))
	kinds := []string{"water.pool"}
	switch word {
	case "water", "drink", "a drink":
		kinds = nil
		for _, kind := range slices.Sorted(maps.Keys(k.Kinds)) {
			if strings.HasPrefix(kind, "water.") && k.good(kind, Drink) {
				kinds = append(kinds, kind)
			}
		}
		kinds = append(kinds, "water.pool", "water.spring", "water.sea")
	case "pool", "pond", "brook", "creek", "stream", "river", "lake":
	case "spring":
		kinds = []string{"water.spring"}
	case "sea", "ocean":
		kinds = []string{"water.sea"}
	default:
		return ""
	}
	for _, kind := range kinds {
		if k.knowsA(kind) {
			return kind
		}
	}
	return ""
}

func isStation(kind string) bool {
	switch strings.TrimPrefix(kind, "station.") {
	case "workbench", "kiln", "loom", "mill", "still", "campfire", "stove":
		return true
	}
	return false
}

// recalls is the kind of thing that a word means, among all that it has ever
// seen. A thought speaks of the flax also when none is in sight.
func (k *Known) recalls(what string) string {
	word := strings.ToLower(strings.TrimPrefix(what, "the "))
	best := ""
	for _, kind := range slices.Sorted(maps.Keys(k.Kinds)) {
		if name := strings.ToLower(plain(kind)); kind != what && name != word && name+"s" != word {
			continue
		}
		// Rather one of which it knows where it stands.
		if best == "" || k.knowsA(kind) && !k.knowsA(best) {
			best = kind
		}
	}
	return best
}

// named finds the thing a model means by a word: its exact name, or the name
// as one would say it.
func (q Asking) named(what string, do Deed) string {
	if q.knows(what) {
		return what
	}
	word := strings.ToLower(strings.TrimPrefix(what, "the "))
	best := ""
	for _, n := range q.Names { // they are in order
		if name := strings.ToLower(plain(n)); name != word && name+"s" != word && n != groundGroup+word {
			continue
		}
		item := strings.HasPrefix(n, "block.") || strings.HasPrefix(n, "material.") || strings.HasPrefix(n, "food.") || strings.HasPrefix(n, "seed.") || strings.HasPrefix(n, curio)
		if best == "" || (do == DoGet || do == DoMake || do == DoPlant || do == DoTry) && item || do == DoDig && strings.HasPrefix(n, groundGroup) {
			best = n
		}
	}
	if best == "" && natural[word] && do == DoDig {
		return groundGroup + word
	}
	return best
}

// unsaid takes the sentences out of a text in which a model puts its character
// into words, by the name of a leaning or as it was told it. That is sealed
// (C10), whoever says it.
func (m *Mind) unsaid(text string) string {
	var keep []string
	for _, s := range sentences(text) {
		if !names(s) && !m.repeats(s) {
			keep = append(keep, s)
		}
	}
	return strings.Join(keep, " ")
}

// names says whether a text calls a leaning by its name.
func names(text string) bool {
	text = strings.ToLower(text)
	return slices.ContainsFunc(leanings, func(t string) bool { return strings.Contains(text, t) })
}

// leanings are the words for its four leanings, in the languages that a visitor
// may write to it in. The model is told not to use them. This only catches a slip:
// in other words, a creature can always give itself away, as anybody can.
var leanings = []string{
	"curious", "curiosity", "careful", "cautious", "patien", "playful", "my nature", "my character", "my personality",
	"curieu", "curiosité", "prudent", "prudence", "joueur", "joueuse", "espiègle", "de nature", "mon caractère", "ma nature",
	"neugier", "vorsicht", "geduld", "verspielt", "mein wesen", "mein charakter",
	"curios", "cuidados", "cautelos", "pacien", "juguet", "brincalh", "mi carácter", "pazien", "prudente", "giocos", "nieuwsgierig", "voorzichtig", "speels",
	"호기심", "조심스", "신중", "참을성", "인내심", "장난기", "好奇", "慎重", "用心深", "忍耐", "我慢強", "遊び好き", "谨慎", "耐心", "爱玩",
}

// repeats says whether a text has five words in a row of what the model was
// told about its character. You and I are the same to it.
func (m *Mind) repeats(text string) bool {
	said := " " + strings.Join(bare(text), " ") + " "
	for _, line := range m.Character.words() {
		words := bare(line)
		for i := 0; i+5 <= len(words); i++ {
			if strings.Contains(said, " "+strings.Join(words[i:i+5], " ")+" ") {
				return true
			}
		}
	}
	return false
}

// bare are the words of a text in small letters, with nobody in them.
func bare(text string) []string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
	for i, w := range words {
		switch w {
		case "i", "me", "you", "it", "myself", "yourself", "itself":
			words[i] = "one"
		case "my", "your", "its":
			words[i] = "ones"
		}
	}
	return words
}

func sentences(text string) []string {
	var out []string
	from := 0
	runes := []rune(text)
	for i, r := range runes {
		if (r == '.' || r == '!' || r == '?') && (i+1 == len(runes) || unicode.IsSpace(runes[i+1])) {
			out = append(out, strings.TrimSpace(string(runes[from:i+1])))
			from = i + 1
		}
	}
	if rest := strings.TrimSpace(string(runes[from:])); rest != "" {
		out = append(out, rest)
	}
	return out
}

func short(s string, n int) string {
	all := []rune(strings.TrimSpace(s))
	return string(all[:min(len(all), n)])
}

// named takes a name it gave itself: one word or two, of letters.
func named(s string) string {
	s = strings.TrimSpace(s)
	if n := len([]rune(s)); n < 2 || n > 24 {
		return ""
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && r != ' ' && r != '-' && r != '\'' {
			return ""
		}
	}
	return s
}
