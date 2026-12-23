package mind

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// Did is something it did, for the panel.
type Did struct {
	Tick contracts.Tick `json:"tick"` // when it set out
	Idea Idea           `json:"idea"`
	Came Result         `json:"came"`
}

// roomLately is how much of what it did last it can tell.
const roomLately = 12

// Panel is what the mind shows of itself (C10). It is made of what is saved and
// of nothing else, and it does not look at the character: that is sealed, and
// the panel says so. What it costs and whether there are models at all the
// program adds, since the mind does not know.
func (m *Mind) Panel() contracts.MindPanel {
	k := &m.Known
	p := contracts.MindPanel{Tick: m.Tick, Character: contracts.PanelCharacterSealed, Lately: []contracts.PanelDeed{}, Next: []contracts.PanelText{}, PastProjects: []contracts.PanelPastProject{}, Notes: []contracts.PanelMemory{}, Thoughts: []contracts.PanelThought{},
		Supposes: []contracts.PanelGuess{}, Foods: []contracts.PanelText{}, Rules: []contracts.PanelRule{}, Makes: []contracts.PanelSkill{}, Remembers: []contracts.PanelMemory{},
		Counts: contracts.PanelCounts{Kinds: int64(len(k.Kinds)), Places: int64(len(k.Places)), Moments: int64(len(k.Moments)), Deeds: m.Commands}}
	if d := m.Doing; d != nil {
		p.Doing = &contracts.PanelDeed{Tick: d.Command.ObservedTick, What: text(d.Idea.now()), Why: text(d.Idea.Why), Layer: d.Idea.Layer.word()}
		p.Asleep = d.Idea.Verb == Sleep
	}
	for _, d := range slices.Backward(m.Lately) {
		p.Lately = append(p.Lately, contracts.PanelDeed{Tick: d.Tick, What: text(d.Idea.now()), Why: text(d.Idea.Why), Layer: d.Idea.Layer.word(), Came: new(text(d.Came.words()))})
	}
	if a := m.Thinking.Asking; a != nil {
		p.Asking = &contracts.PanelQuestion{Tick: a.At, Layer: a.Layer.word(), About: text(m.puts(a.About, a.Layer, a.Of))}
	}
	for _, n := range slices.Backward(m.Thinking.Notes) {
		p.Thoughts = append(p.Thoughts, contracts.PanelThought{Tick: n.Tick, Layer: n.Layer.word(), About: text(n.About.words()), Text: text(n.Thought)})
	}

	// What it only supposes: a model's ideas, the newest first, and then what it
	// has seen itself and not often enough.
	hunches := slices.SortedFunc(maps.Keys(k.Hunches), func(a, b string) int {
		return cmp.Or(cmp.Compare(k.Hunches[b].Since, k.Hunches[a].Since), cmp.Compare(a, b))
	})
	for _, name := range hunches {
		h := k.Hunches[name]
		p.Supposes = append(p.Supposes, contracts.PanelGuess{Text: text(h.Guess.words()), Layer: h.Layer.word()})
	}
	families := k.Families()
	for _, of := range slices.Sorted(maps.Keys(families)) {
		p.Rules = append(p.Rules, contracts.PanelRule{Text: text(Guess{Says: families[of], Kind: of}.words())})
	}
	for _, name := range slices.Sorted(maps.Keys(k.Rules)) {
		r := k.Rules[name]
		says := Guess{Says: r.Says, Kind: r.Kind, Items: []string{r.Item}}.words()
		if r.Says == Returns {
			says = fmt.Sprintf("A picked %s plant has %s again after about %d hours.", plain(r.Kind), plain(r.Item), max(1, int64(r.After())*m.StepMS/3_600_000))
		}
		if r.Trusted() {
			p.Rules = append(p.Rules, contracts.PanelRule{Text: text(says), Right: new(int64(r.Right)), Wrong: new(int64(r.Wrong))})
		} else {
			p.Supposes = append(p.Supposes, contracts.PanelGuess{Text: text(says), Layer: Experience.word()})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(k.Kinds)) {
		if k.Kinds[name].Tried[Eat] == Good && !slices.Contains(p.Foods, text(plain(name))) {
			p.Foods = append(p.Foods, text(plain(name)))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(k.Skills)) {
		s := k.Skills[name]
		var needs []string
		for _, n := range s.Needs {
			needs = append(needs, fmt.Sprintf("%d %s", n.Count, plain(n.Item)))
		}
		if s.Tool != "" {
			needs = append(needs, "with the "+plain(s.Tool))
		}
		if s.Station != "" {
			needs = append(needs, "at the "+plain(s.Station))
		}
		p.Makes = append(p.Makes, contracts.PanelSkill{Makes: text(plain(s.Makes)), Needs: text(strings.Join(needs, ", ")), Worked: int64(s.Worked), Failed: int64(s.Failed), CanDo: s.Known()})
	}
	for _, e := range slices.Backward(k.Moments) {
		if e.Weight >= mattered {
			p.Remembers = append(p.Remembers, contracts.PanelMemory{Tick: e.Tick, Text: text(e.words())})
		}
	}
	p.Thoughts, p.Supposes, p.Foods = first(p.Thoughts, 20), first(p.Supposes, 60), first(p.Foods, 60)
	p.Rules, p.Makes, p.Remembers = first(p.Rules, 60), first(p.Makes, 60), first(p.Remembers, 20)
	return p
}

func first[T any](all []T, n int) []T { return all[:min(len(all), n)] }

// text keeps a sentence within the panel's bounds.
func text(s string) contracts.PanelText {
	if s == "" {
		s = "…"
	}
	all := []rune(s)
	return contracts.PanelText(all[:min(len(all), 500)])
}

func (l Layer) word() contracts.MindLayer {
	switch l {
	case Experience:
		return contracts.MindLayerExperience
	case Judgement:
		return contracts.MindLayerJudgement
	case SmallThought:
		return contracts.MindLayerSmallThought
	case DeepThought:
		return contracts.MindLayerDeepThought
	}
	return contracts.MindLayerRules
}

// the names a thing with its article where one belongs: things stand about, and
// materials are simply there.
func the(kind string) string {
	group, _, ok := strings.Cut(kind, ".")
	switch group {
	case "material", "block", "seed", "item":
		if ok {
			return plain(kind)
		}
	}
	return "the " + plain(kind)
}

// now says what an idea is while it does it.
func (i Idea) now() string {
	what := the(i.Kind)
	switch i.Verb {
	case GoTo:
		return "goes to " + what
	case Inspect:
		return "takes a close look at " + what
	case Eat:
		return "tastes " + what
	case Drink:
		return "tries to drink " + what
	case Gather:
		return "takes something from " + what
	case Watch:
		return "watches " + what
	case Stay:
		return "stays with " + what
	case Follow:
		return "runs after " + what
	case Wander:
		return "walks about"
	case Rest:
		return "rests"
	case Sleep:
		return "sleeps"
	case Return:
		return "goes back to " + what
	case Home:
		return "goes home to " + what
	case Make:
		return "makes " + plain(i.Kind)
	case SetDown:
		return "sets down " + what
	}
	return strings.ReplaceAll(string(i.Verb), "_", " ")
}

// words tells a moment afterwards.
func (e Moment) words() string {
	what, did := the(e.Kind), ""
	switch e.Verb {
	case GoTo:
		did = "It went to " + what
	case Inspect:
		did = "It took a close look at " + what
	case Eat:
		did = "It tasted " + what
	case Drink:
		did = "It tried to drink " + what
	case Gather:
		did = "It took something from " + what
	case Follow:
		did = "It ran after " + what
	case Return:
		did = "It went back to " + what
	case Make:
		if e.Came == Learned {
			return "It learned how to make " + plain(e.Kind) + "."
		}
		did = "It made " + plain(e.Kind)
	case SetDown:
		did = "It set down " + what
	case Practise:
		did = "It wanted to make " + plain(e.Kind) + " again"
	default:
		did = "It wanted to " + strings.ReplaceAll(string(e.Verb), "_", " ") + " " + what
	}
	if e.Came == Good && e.Verb == Drink {
		return "It drank from " + what + ", and it was good."
	}
	if e.Came == Good && e.Verb == Eat {
		return did + ", and it was good."
	}
	if e.Came == Good {
		return did + "."
	}
	return did + ": " + e.Came.words() + "."
}

func (r Result) words() string {
	switch r {
	case Good:
		return "went well"
	case Gone:
		return "it was not there any more"
	case Bare:
		return "there was nothing left to take"
	case GotAway:
		return "it got away"
	case Learned:
		return "it can do that now"
	case "refused", "expired", "cancelled_by_issuer", "superseded", "interrupted":
		return "it came to nothing"
	case "gave_up":
		return "it gave up"
	case "nowhere_to_find":
		return "it knew nowhere to find what it needs"
	case "cannot_be_made_here":
		return "that cannot be done here"
	case Result(contracts.ActionReasonCodeNotFood):
		return "it is not food"
	case Result(contracts.ActionReasonCodeNotDrink), Result(contracts.ActionReasonCodeUnknownTarget):
		return "it is not to drink"
	case Result(contracts.ActionReasonCodePathNotFound), Result(contracts.ActionReasonCodeOutOfBounds):
		return "there is no way"
	case Result(contracts.ActionReasonCodeTargetOutOfRange):
		return "it could not reach it"
	case Result(contracts.ActionReasonCodeTimeout):
		return "it took too long"
	case Result(contracts.ActionReasonCodeDepleted):
		return "there was nothing left"
	case Result(contracts.ActionReasonCodeInventoryFull):
		return "its pack is full"
	}
	return strings.ReplaceAll(string(r), "_", " ")
}

// words says a guess or a rule as a sentence.
func (g Guess) words() string {
	whole, bears := strings.CutSuffix(g.Kind, bearing)
	group, family := strings.CutSuffix(whole, ".*")
	what := map[string]string{"scenery": "things that stand about", "block": "blocks", "material": "materials", "furniture": "pieces of furniture", "tool": "tools", "seed": "seeds", "station": "work benches"}[group]
	if what == "" {
		what = group + " things"
	}
	if bears {
		what += " with something growing on them"
	}
	switch {
	case g.Says == Food && family:
		return "All " + what + " are good to eat."
	case g.Says == NotFood && family:
		return "No " + what + " are good to eat."
	case g.Says == Food:
		return upper(the(g.Kind)) + " is good to eat."
	case g.Says == NotFood:
		return upper(the(g.Kind)) + " is not good to eat."
	case g.Says == Gives && len(g.Items) > 0:
		from := plain(g.Kind)
		if from == plain(g.Items[0]) {
			from += " plant" // apples come from what the world calls an apple, too
		}
		return "One gets " + plain(g.Items[0]) + " from the " + from + "."
	case g.Says == Together:
		return "Something comes of " + several(g.Items) + "."
	}
	return g.name()
}

func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (o Occasion) words() string {
	switch o {
	case Strange:
		return "things it does not know"
	case Failing:
		return "what keeps failing"
	case Idle:
		return "what it could make"
	case DayOver:
		return "the day"
	}
	return string(o)
}

// puts says what it is asking, as a question.
func (m *Mind) puts(about Occasion, by Layer, of []string) string {
	var names []string
	for _, kind := range of {
		if s := m.Known.Skills[kind]; about == Failing && s != nil {
			kind = s.Makes
		}
		names = append(names, kind)
	}
	switch about {
	case Strange:
		if by == Judgement {
			return "Is this good to eat: " + and(names) + "?"
		}
		return "What is this, and what could it try: " + and(names) + "?"
	case Failing:
		return "Why can it no longer make " + and(names) + "?"
	case Idle:
		return "What could it make of the things it knows?"
	case DayOver:
		return "What did the day teach?"
	}
	return string(about)
}
