package mind_test

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// panels hears a life now and then.
func panels(t *testing.T, seed uint64, hours int, see func(l *life, p contracts.MindPanel, raw []byte)) *life {
	t.Helper()
	w := &wise{}
	var l *life
	l = newLife(t, mind.Birth{Seed: seed}, false, w.think)
	write := l.Write
	next := contracts.Tick(0)
	l.Write = func(in mind.Input) error {
		if l.mind.Version != 0 && l.mind.Tick >= next {
			next = l.mind.Tick + 600 // each minute
			p := l.mind.Panel()
			raw, err := contracts.Encode(p)
			if err != nil {
				return err
			}
			see(l, p, raw)
		}
		return write(in)
	}
	l.run(t, contracts.Tick(hours*36000))
	return l
}

// Proof 10, the secret: the panel does not depend on the character. With any
// other one and all else the same, it is the same to the letter, at every
// minute of a day, asleep and awake. And it says that it keeps something back.
func TestThePanelKeepsTheSecret(t *testing.T) {
	t.Parallel()
	seen, asleep, asking := 0, 0, 0
	panels(t, 3, 12, func(l *life, p contracts.MindPanel, raw []byte) {
		seen++
		if p.Asleep {
			asleep++
		}
		if p.Asking != nil {
			asking++
		}
		saved, err := l.mind.Save()
		if err != nil {
			t.Fatal(err)
		}
		for _, other := range []mind.Character{{}, {Curious: 950, Careful: 100, Patient: 900, Playful: 100}, {Curious: 400, Careful: 900, Patient: 100, Playful: 900}} {
			twin, err := mind.Load(saved)
			if err != nil {
				t.Fatal(err)
			}
			twin.Character = other
			twin.Birth.Character, twin.Birth.Seed = &other, 1
			if again, err := contracts.Encode(twin.Panel()); err != nil || string(again) != string(raw) {
				t.Fatalf("tick %d: with another character it shows something else (%v)", p.Tick, err)
			}
		}
		if p.Character != contracts.PanelCharacterSealed {
			t.Fatal("it does not say that its character is sealed")
		}
		// No name of a leaning, in any form.
		words := strings.ToLower(string(raw))
		for _, leaning := range []string{"curio", "careful", "cautio", "patien", "playful", "leaning", "seed\":"} {
			if strings.Contains(words, leaning) {
				t.Fatalf("tick %d: it says %q in %s", p.Tick, leaning, raw)
			}
		}
		if len(raw) > 48<<10 {
			t.Fatalf("a panel of %d bytes; the door takes 64 KiB", len(raw))
		}
	})
	if seen < 300 || asleep == 0 || asking == 0 {
		t.Errorf("%d panels, %d asleep, %d while it asked: not all was looked at", seen, asleep, asking)
	}
}

// Proof 10, the truth: what the panel shows is what the save holds, read here
// a second way, straight from the saved file. And each choice names its layer.
func TestThePanelTellsTheTruth(t *testing.T) {
	t.Parallel()
	layers := map[contracts.MindLayer]int{}
	hunches, skills, checked, spoke, projects := 0, 0, 0, 0, 0
	l := panels(t, 6, 24, func(l *life, p contracts.MindPanel, _ []byte) {
		raw, err := l.mind.Save()
		if err != nil {
			t.Fatal(err)
		}
		var s struct {
			Tick     int64
			Commands int64
			Doing    *struct {
				Idea struct {
					Why   string
					Layer int
				}
			}
			Known struct {
				Kinds   map[string]struct{ Tried map[string]string }
				Places  map[string]any
				Moments []struct {
					Tick   int64
					Weight int
				}
				Hunches map[string]struct {
					Guess struct{ Says string }
					Layer int
				}
				Skills map[string]struct {
					Makes               string
					Worked, Failed, Row int
				}
				Rules map[string]struct{ Right, Wrong int }
			}
			Thinking struct {
				Asking *struct{ Layer int }
				Notes  []struct{ Thought, Said string }
			}
			Inner struct {
				Name, Mood string
				Steps      []struct{ Do string }
				Memos      []struct{ Text string }
				Past       []struct{ Title string }
				Project    *struct {
					Title, Why string
					Steps      []struct {
						Text string
						Done bool
					}
				}
			}
		}
		if err := json.Unmarshal(raw, &s, json.MatchCaseInsensitiveNames(true)); err != nil {
			t.Fatal(err)
		}
		checked++
		wrong := func(what string, shown, saved any) {
			if fmt.Sprint(shown) != fmt.Sprint(saved) {
				t.Fatalf("tick %d: %s: it shows %v and has saved %v", p.Tick, what, shown, saved)
			}
		}
		word := []contracts.MindLayer{"rules", "experience", "judgement", "small_thought", "deep_thought"}
		wrong("tick", int64(p.Tick), s.Tick)
		wrong("counts", []int64{p.Counts.Kinds, p.Counts.Places, p.Counts.Moments, p.Counts.Deeds}, []int{len(s.Known.Kinds), len(s.Known.Places), len(s.Known.Moments), int(s.Commands)})
		wrong("whether it does something", p.Doing != nil, s.Doing != nil)
		if s.Doing != nil {
			layers[p.Doing.Layer]++
			wrong("why", p.Doing.Why, s.Doing.Idea.Why)
			wrong("its layer", p.Doing.Layer, word[s.Doing.Idea.Layer])
		}
		wrong("whether it asks", p.Asking != nil, s.Thinking.Asking != nil)
		if s.Thinking.Asking != nil {
			wrong("whom it asks", p.Asking.Layer, word[s.Thinking.Asking.Layer])
		}
		foods := map[string]bool{}
		for name, kind := range s.Known.Kinds {
			if kind.Tried["eat"] == "good" {
				_, plain, _ := strings.Cut(name, ".")
				foods[strings.ReplaceAll(plain, "_", " ")] = true
			}
		}
		for _, f := range p.Foods {
			// To it an apple and an apple tree are two things. The world calls both apple.
			if !foods[strings.TrimSuffix(string(f), " tree")] && !foods[""] {
				t.Fatalf("tick %d: it shows %s as food and never found it so: %v", p.Tick, f, foods)
			}
		}
		wrong("thoughts", len(p.Thoughts), len(s.Thinking.Notes))
		if n := len(s.Thinking.Notes); n > 0 {
			wrong("its last thought", p.Thoughts[0].Text, s.Thinking.Notes[n-1].Thought)
			said := ""
			if p.Thoughts[0].Said != nil {
				said = string(*p.Thoughts[0].Said)
				spoke++
			}
			wrong("what it said", said, s.Thinking.Notes[n-1].Said)
		}
		show := func(t *contracts.PanelText) string {
			if t == nil {
				return ""
			}
			return string(*t)
		}
		wrong("its name", show(p.Name), s.Inner.Name)
		wrong("its mood", show(p.Mood), s.Inner.Mood)
		wrong("its notes", len(p.Notes), len(s.Inner.Memos))
		wrong("its past projects", len(p.PastProjects), len(s.Inner.Past))
		if n := len(s.Inner.Steps); len(p.Next) != n && len(p.Next) != n-1 {
			t.Fatalf("tick %d: it means to do %d things and shows %v", p.Tick, n, p.Next)
		}
		wrong("whether it has a project", p.Project != nil, s.Inner.Project != nil)
		if j := s.Inner.Project; j != nil {
			projects++
			wrong("its project", []any{p.Project.Title, p.Project.Why, len(p.Project.Steps)}, []any{j.Title, j.Why, len(j.Steps)})
			for i, step := range j.Steps {
				wrong("a step of its project", []any{p.Project.Steps[i].Text, p.Project.Steps[i].Done}, []any{step.Text, step.Done})
			}
		}
		supposed, trusted, can := len(s.Known.Hunches), 0, 0
		for _, r := range s.Known.Rules {
			if r.Right >= 3 && r.Wrong*3 <= r.Right {
				trusted++
			} else {
				supposed++
			}
		}
		wrong("what it supposes", len(p.Supposes), min(60, supposed))
		own := 0
		for _, r := range p.Rules {
			if r.Right != nil {
				own++
			}
		}
		if len(p.Rules) < 60 {
			wrong("its rules", own, trusted)
		}
		for _, k := range s.Known.Skills {
			if k.Worked >= 2 && k.Row < 3 {
				can++
			}
		}
		wrong("what it can make", len(slices.DeleteFunc(slices.Clone(p.Makes), func(m contracts.PanelSkill) bool { return !m.CanDo })), can)
		mattered := 0
		for _, m := range s.Known.Moments {
			if m.Weight >= 500 {
				mattered++
			}
		}
		wrong("what it remembers", len(p.Remembers), min(20, mattered))
		hunches, skills = max(hunches, len(s.Known.Hunches)), max(skills, can)
	})
	t.Logf("%d panels checked, up to %d hunches and %d skills; choices by layer %v; %d times it had just said something, %d times it had a project", checked, hunches, skills, layers, spoke, projects)
	if checked < 700 || hunches < 3 || skills < 3 || len(layers) < 3 || spoke < 100 || projects < 100 {
		t.Error("there was too little in it to check")
	}
	// What it did lately is what it did.
	p, ideas := l.mind.Panel(), l.ideas
	if n := len(p.Lately); n != 12 {
		t.Fatalf("it tells of %d things it did lately", n)
	}
	at := len(ideas) - 1
	if p.Doing != nil {
		at--
	}
	for i, d := range p.Lately {
		if string(d.Why) != ideas[at-i].Why || d.Came == nil {
			t.Errorf("%d things ago it says %q, and it was %q", i, d.Why, ideas[at-i].Why)
		}
	}
}

// What others see of it, its commands and its questions, does not hold the seed
// that its character came from.
func TestItsMarkGivesNothingAway(t *testing.T) {
	for _, seed := range []uint64{3, 0xdeadbeefcafe, 1 << 63} {
		w := &wise{}
		l := newLife(t, mind.Birth{Seed: seed}, true, w.think)
		var names []string
		l.run(t, 1200)
		for _, in := range l.inputs {
			if in.Reply != nil && in.Reply.MindOutcome != nil {
				names = append(names, string(in.Reply.MindOutcome.Outcome.CommandID))
			}
		}
		for _, q := range w.asked {
			names = append(names, q.ID)
		}
		if len(names) < 5 || len(w.asked) == 0 {
			t.Fatalf("%d names", len(names))
		}
		for _, name := range names {
			if strings.Contains(name, fmt.Sprintf("%016x", seed)) || strings.Contains(name, fmt.Sprint(seed)) && seed > 99 {
				t.Errorf("%s holds the seed %d", name, seed)
			}
		}
	}
}

// The sentences read as one would say them.
func TestThePanelsWords(t *testing.T) {
	l := panels(t, 6, 6, func(*life, contracts.MindPanel, []byte) {})
	raw, err := contracts.Encode(l.mind.Panel())
	if err != nil {
		t.Fatal(err)
	}
	all := string(raw)
	for _, odd := range []string{"scenery.", "material.", "block.", "_small", "tried to drink the pond, and it was good", "from the apple.", "the round is", "  ", "%!"} {
		if strings.Contains(all, odd) {
			t.Errorf("it says %q in %s", odd, all)
		}
	}
}
