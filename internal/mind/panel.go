package mind

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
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
	p := contracts.MindPanel{Tick: m.yonder(m.Tick), Character: contracts.PanelCharacterSealed, Lately: []contracts.PanelDeed{}, Next: []contracts.PanelText{}, PastProjects: []contracts.PanelPastProject{}, Notes: []contracts.PanelMemory{}, Thoughts: []contracts.PanelThought{},
		Supposes: []contracts.PanelGuess{}, Foods: []contracts.PanelText{}, Rules: []contracts.PanelRule{}, Makes: []contracts.PanelSkill{}, Remembers: []contracts.PanelMemory{},
		Counts: contracts.PanelCounts{Kinds: int64(len(k.Kinds)), Places: int64(len(k.Places)), Moments: int64(len(k.Moments)), Deeds: m.Commands}}
	if d := m.Doing; d != nil {
		p.Doing = &contracts.PanelDeed{Tick: d.Command.ObservedTick, What: text(d.Idea.now()), Why: text(d.Idea.Why), Layer: d.Idea.Layer.word()}
		p.Asleep = d.Idea.Verb == Sleep
	}
	if m.quiet() {
		p.Quiet = new(true)
	}
	if f := m.Inner.Feels; f != "" {
		p.Feels = &f
	}
	for _, d := range slices.Backward(m.Lately) {
		p.Lately = append(p.Lately, contracts.PanelDeed{Tick: m.yonder(d.Tick), What: text(d.Idea.now()), Why: text(d.Idea.Why), Layer: d.Idea.Layer.word(), Came: new(text(d.Came.words()))})
	}
	if a := m.Thinking.Asking; a != nil {
		p.Asking = &contracts.PanelQuestion{Tick: m.yonder(a.At), Layer: a.Layer.word(), About: text(puts(a.About, a.Of))}
	}
	for _, n := range slices.Backward(m.Thinking.Notes) {
		t := contracts.PanelThought{Tick: m.yonder(n.Tick), Layer: n.Layer.word(), About: text(n.About.words()), Text: text(n.Thought)}
		if n.Said != "" {
			t.Said = new(text(n.Said))
		}
		p.Thoughts = append(p.Thoughts, t)
	}
	m.inside(&p)
	p.Desk = m.desk()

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
			p.Remembers = append(p.Remembers, contracts.PanelMemory{Tick: m.yonder(e.Tick), Text: text(e.words())})
		}
	}
	p.Thoughts, p.Supposes, p.Foods = first(p.Thoughts, 20), first(p.Supposes, 60), first(p.Foods, 60)
	p.Rules, p.Makes, p.Remembers = first(p.Rules, 60), first(p.Makes, 60), first(p.Remembers, 20)
	return p
}

// inside adds what its thoughts made of it: who it is by now, and what it is
// up to.
func (m *Mind) inside(p *contracts.MindPanel) {
	in := &m.Inner
	if in.Name != "" {
		p.Name = new(text(in.Name))
	}
	if in.Mood != "" {
		p.Mood = new(text(in.Mood))
	}
	for i, s := range in.Steps {
		if i == 0 && m.Doing != nil && m.Doing.Step {
			continue // it is at that one
		}
		p.Next = append(p.Next, text(s.words()))
	}
	p.Next = first(p.Next, 12)
	if j := in.Project; j != nil {
		p.Project = &contracts.PanelProject{Title: text(j.Title), Why: text(j.Why), Since: m.yonder(j.Since), Steps: []contracts.PanelStep{}}
		for _, s := range j.Steps {
			p.Project.Steps = append(p.Project.Steps, contracts.PanelStep{Text: text(s.Text), Done: s.Done})
		}
		if j.Building != nil {
			laid, all := j.Building.Done()
			p.Project.Blocks = &contracts.PanelBlocks{Placed: int64(laid), All: int64(all)}
		}
	}
	for _, d := range slices.Backward(in.Past) {
		p.PastProjects = append(p.PastProjects, contracts.PanelPastProject{Title: text(d.Title), Tick: m.yonder(d.Tick), Finished: d.Finished})
	}
	for _, n := range slices.Backward(in.Memos) {
		p.Notes = append(p.Notes, contracts.PanelMemory{Tick: m.yonder(n.Tick), Text: text(n.Text)})
	}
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
	case "ground":
		return "the " + plain(kind)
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
	case Dig:
		return "digs up " + what
	case Fell:
		return "fells " + what
	case Dismantle:
		return "dismantles " + what
	case Build:
		return "lays " + plain(i.Kind)
	case Rise:
		return "piles up blocks under its feet"
	case Inscribe:
		switch i.Kind {
		case "furniture.easel":
			return "paints a picture"
		case "furniture.carving":
			return "carves a stone"
		case book:
			return "writes in " + what
		}
		return "writes on " + what
	case Play:
		return "plays " + the(cmp.Or(i.Kind, flute))
	case Call:
		return "calls " + what
	case Feed:
		return "throws " + what + " something to eat"
	case Caress:
		return "strokes " + what
	case Throw:
		return "plays with " + what
	case Name:
		return "gives " + what + " a name"
	case PutIn:
		if i.Kind == boat {
			return "brings the little boat what it wants"
		}
		if i.Kind == lighthouse {
			return "builds up " + what + " again"
		}
		return "puts something into " + what
	case TakeOut:
		return "takes something out of " + what
	case Gaze:
		return "looks up at the night sky"
	case Fish:
		return "fishes in " + what
	case BreakIce:
		return "breaks the ice of " + what
	case Type:
		return "sits at its machine"
	case Post:
		return "puts a letter into " + what
	case Sink:
		return "comes down from its pile"
	case Plant:
		return "plants " + what
	case Water:
		return "waters " + what
	case PickUp:
		return "picks up " + what
	case Collect:
		return "takes out " + what
	case Think:
		return "stands and thinks"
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
	case Dig:
		did = "It dug up " + what
	case Fell:
		did = "It felled " + what
	case Dismantle:
		did = "It dismantled " + what
	case Build:
		did = "It laid " + plain(e.Kind)
	case Rise, Sink:
		did = "It climbed on a pile of blocks"
	case Inscribe:
		did = "It wrote on " + what
		switch e.Kind {
		case "furniture.easel":
			did = "It painted a picture"
		case "furniture.carving":
			did = "It carved a stone"
		case book:
			did = "It wrote in " + what
		}
	case Play:
		did = "It played " + the(cmp.Or(e.Kind, flute))
	case Call:
		did = "It called " + what
	case Feed:
		did = "It threw " + what + " something to eat"
	case Caress:
		did = "It stroked " + what
	case Throw:
		did = "It threw something for " + what
	case Name:
		did = "It gave " + what + " a name"
	case "ate_from_it":
		return upper(what) + " ate what it had thrown."
	case "gift":
		return upper(what) + " brought it something."
	case "named":
		return upper(what) + " has a name now."
	case "closer":
		return upper(what) + " does not run from it any more."
	case "friend":
		return upper(what) + " became its friend."
	case "restored":
		return "It built up a part of " + what + " again."
	case "traded":
		return "The boat gave it what it had promised: " + plain(e.Kind) + "."
	case "worn_out":
		return "Its " + plain(e.Kind) + " wore out."
	case "map":
		return "It found a map: " + strconv.Quote(e.Kind)
	case PutIn:
		did = "It put something into " + what
		if e.Kind == boat {
			did = "It brought something to the little boat"
		}
		if e.Kind == lighthouse {
			did = "It brought something to build up " + what
		}
	case TakeOut:
		did = "It took something out of " + what
	case "sky":
		if s, ok := skies[contracts.Phenomenon(e.Kind)]; ok {
			return s[1]
		}
		return "Something was going on in the sky."
	case "bottle":
		return "It found a letter in a bottle: " + strconv.Quote(e.Kind)
	case Type:
		return "It sat down at the machine with the screen for the first time, and typed something."
	case Fish:
		did = "It caught " + plain(e.Kind) + " on its line"
	case BreakIce:
		did = "It broke a hole into the ice of " + the(e.Kind)
	case Post:
		did = "It sent a letter to the visitors"
	case "letter":
		return "It read a letter from " + e.Kind + "."
	case "moved":
		return "It woke up on another island, and began again."
	case Plant:
		did = "It planted " + what
	case Water:
		did = "It watered " + what
	case PickUp:
		did = "It picked up " + what
	case Collect:
		did = "It took " + plain(e.Kind) + " out"
	case "project":
		if e.Came == Good {
			return "It finished its project: " + e.Kind + "."
		}
		return "It let go of its project: " + e.Kind + "."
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

// told is what it did as its next thought hears it, after a "You".
func (i Idea) told(came Result) string {
	return strings.TrimPrefix(Moment{Verb: i.Verb, Kind: i.Kind, Came: came}.words(), "It ")
}

func (r Result) words() string {
	if item, ok := strings.CutPrefix(string(r), "came:"); ok {
		return "it became " + plain(item) + ", and many more of them might become something else"
	}
	if item, ok := strings.CutPrefix(string(r), "at_work:"); ok {
		return "it will become " + plain(item) + ", and that takes a while"
	}
	if n, ok := strings.CutPrefix(string(r), "missing:"); ok {
		return "it stands, but " + n + " of its blocks could not be laid where they were drawn"
	}
	if item, ok := strings.CutPrefix(string(r), "lacks:"); ok {
		return "there was not enough " + plain(item) + ", and it knows nowhere to get more"
	}
	if item, ok := strings.CutPrefix(string(r), "scarce:"); ok {
		return "nothing came of the few it has, and it knows nowhere to get more " + plain(item) + " to try with many"
	}
	if item, ok := strings.CutPrefix(string(r), "needs:"); ok {
		return "it has no " + plain(item) + ", and does not know yet how to make one"
	}
	if n, ok := strings.CutPrefix(string(r), "part:"); ok {
		return "another part of it stands, " + strings.Replace(n, "/", " of ", 1)
	}
	if n, ok := strings.CutPrefix(string(r), "caught:"); ok {
		switch n {
		case "0":
			return "nothing bit"
		case "1":
			return "one thing hung on its line"
		}
		return n + " things hung on its line"
	}
	switch r {
	case Good:
		return "went well"
	case "slept_a_little":
		return "it slept a little, and feels rested"
	case "it_burns":
		return "the fire burns"
	case "it_stayed_dark":
		return "the screen stayed dark"
	case "sat_at_it":
		return "it typed at it for a while"
	case "no_firewood":
		return "it has nothing to burn, and it takes three logs, six planks or eight twigs"
	case "no_campfire":
		return "it has no place for a fire, and does not know yet how to make one"
	case "no_rod":
		return "it has nothing to fish with, and does not know yet how to make it"
	case Result(contracts.ActionReasonCodeFrozen):
		return "there is ice on it"
	case Result(contracts.ActionReasonCodeTooSoft):
		return "that is too soft for it"
	case "chest_full":
		return "nothing more fits into it"
	case "no_chest":
		return "it has no chest"
	case "none_of_it":
		return "it had none of that in its pack"
	case "nothing_in_it":
		return "there was none of that in it"
	case "book_full":
		return "all pages of the book are full"
	case Result(contracts.ActionReasonCodeNotEmpty):
		return "there is still something in it"
	case "it_has_all":
		return "the boat has got all it wanted"
	case "no_boat":
		return "it knows of no boat on the beach"
	case "nothing_to_restore":
		return "it knows of nothing old that waits to be built up"
	case Result(contracts.ActionReasonCodeNotWanted):
		return "that is not what it takes next"
	case Result(contracts.ActionReasonCodeNotAContainer):
		return "one cannot put anything into that"
	case Result(contracts.ActionReasonCodeShy):
		return "it is too shy for that"
	case Result(contracts.ActionReasonCodeNotTame):
		return "it does not care"
	case "nothing_to_feed":
		return "it has nothing good to eat with it"
	case "out_of_sight":
		return "it was nowhere to be seen"
	case "out_of_earshot":
		return "it is too far away to hear that"
	case "nothing_hard":
		return "it has nothing hard to break the ice with"
	case "there_is_a_hole":
		return "there is a hole in the ice now"
	case "no_ice":
		return "there is no ice"
	case "no_water_to_fish":
		return "it knows no water near by to fish in"
	case Result(contracts.ActionReasonCodeNotARod):
		return "one cannot fish with that"
	case "drawn_out":
		return "it has drawn and carved so much today that nothing comes to its mind any more, and tomorrow is another day"
	case "no_picture":
		return "it could not think of what it should look like"
	case "no_letters":
		return "there was no letter in it"
	case "no_letter_box":
		return "it knows of no letter box"
	case "no_answer_yet":
		return "the last letters have no answer yet"
	case Result(contracts.ActionReasonCodeNotASurface):
		return "that does not fit on it"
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
	case "no_station":
		return "there is no such station that it knows of"
	case "does_not_know_how":
		return "it does not know how to make that, and would have to find out what it is made of"
	case "only_by_dismantling":
		return "there is nothing left to take without dismantling it"
	case "only_by_felling":
		return "there is nothing to pick, one would have to fell it"
	case "nothing_drawn":
		return "it has drawn nothing"
	case "nothing":
		return "nothing came of it"
	case "nothing_new":
		return "it had tried that before, and nothing came of it"
	case "getting_nowhere":
		return "it went there again and again and got no further"
	case "no_level_ground":
		return "the ground round here is nowhere level enough for it"
	case "no_seed":
		return "it is no seed, and only seeds grow"
	case Result(contracts.ActionReasonCodeInUse):
		return "it is still at work on something else"
	case "in_its_paws":
		return "it is in its pack, and looks as it always did"
	case "it_was_good":
		return "it was good"
	case "it_was_wet_enough":
		return "it was wet enough"
	case "there_was_no_more":
		return "there was no more of it"
	case "it_stands":
		return "it stands as it was drawn"
	case "took_too_long":
		return "it took too long"
	case "cannot":
		return "that cannot be done with it"
	case Result(contracts.ActionReasonCodeNoSupport):
		return "there was nothing to hold it"
	case Result(contracts.ActionReasonCodePlacementBlocked):
		return "something was in the way"
	case Result(contracts.ActionReasonCodePreconditionFailed):
		return "it would not take there"
	case Result(contracts.ActionReasonCodeUnknownTarget):
		return "it could not see it any more"
	case "cannot_be_made_here":
		return "that cannot be done here"
	case Result(contracts.ActionReasonCodeNotFood):
		return "it is not food"
	case Result(contracts.ActionReasonCodeNotDrink):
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
	what := map[string]string{"scenery": "things that stand about", "block": "blocks", "material": "materials", "furniture": "pieces of furniture", "tool": "tools", "seed": "seeds", "station": "work benches", "curio": "small things that lie about"}[group]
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
	case g.Says == Fells && len(g.Items) > 0:
		return "One gets " + plain(g.Items[0]) + " by felling " + the(g.Kind) + "."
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
	case Musing:
		return "the moment"
	case Pondering:
		return "something it wanted to think over"
	case DayOver:
		return "the day"
	case Gazing:
		return "the night sky"
	case Dreaming:
		return "a project of its own"
	case Strange:
		return "things it does not know"
	case Noticed:
		return "something new"
	case Drawing:
		return "what it is about to make"
	case Typing:
		return "what it does at its machine"
	}
	return string(o)
}

// puts says what it is asking, as a question.
func puts(about Occasion, of []string) string {
	switch about {
	case Strange:
		return "Is this good to eat: " + and(of) + "?"
	case Noticed:
		return "Is this worth a stop: " + and(of) + "?"
	case Pondering:
		return "It thinks something over."
	case Dreaming:
		return "What would it love to make?"
	case DayOver:
		return "What was the day like?"
	case Drawing:
		return "What should it look like?"
	case Typing:
		return "What does it type next?"
	}
	return "What now?"
}
