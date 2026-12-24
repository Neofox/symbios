package mind_test

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/runtime"
)

// withDog is the island with a dog on the meadow by the cottage, as strange or
// as close as trust says.
func withDog(trust int64) func() (runtime.WorldData, error) {
	return sync.OnceValues(func() (runtime.WorldData, error) {
		data, err := installed()
		if err != nil {
			return data, err
		}
		data.Entities = slices.Clone(data.Entities)
		var at contracts.Vec3
		for _, e := range data.Entities {
			if e.ID == "ent_000001" {
				at = e.Transform.Position
			}
		}
		stage := contracts.AnimalTrustStrange
		at.X += 6
		data.Entities = append(data.Entities, contracts.Entity{ID: "ent_000190", Kind: contracts.EntityKindAnimal, AssetID: "animal.dog", Label: new("dog"), Transform: contracts.Transform{Position: at},
			Affordances: []contracts.ActionKind{contracts.ActionKindInspect, contracts.ActionKindHandleAnimal}, Animal: &contracts.AnimalBody{Species: "animal.dog", Mode: contracts.AnimalModeWatch, Trust: &stage}})
		return data, nil
	})
}

// A made-up model wins the dog over: it feeds it and sits still, calls and
// strokes it when it may, plays with it, and gives it a name.
func TestItWinsTheDogOver(t *testing.T) {
	t.Parallel()
	first, last, news := "", mind.Question{}, []string{}
	named := false
	s := script(t, []contracts.ItemStack{stack("food.fish", 30), stack("material.twig", 20)}, func(q mind.Question) mind.Answer {
		last, news = q, append(news, q.Scene.News...)
		dog := mark(q.Scene.Sees, "dog")
		if dog == "" {
			return steps(mind.Wish{Do: mind.DoRest, Count: 2})(q)
		}
		line := q.Scene.Sees[slices.IndexFunc(q.Scene.Sees, func(l string) bool { return strings.HasPrefix(l, dog+" ") })]
		if first == "" {
			first = line
		}
		all := []mind.Wish{{Do: mind.DoFeed, What: dog, Items: []string{"fish"}}, {Do: mind.DoRest, Count: 5}}
		if !strings.Contains(line, "keeps its distance") {
			all = append([]mind.Wish{{Do: mind.DoCall, What: dog}, {Do: mind.DoRest, Count: 1}, {Do: mind.DoStroke, What: dog}, {Do: mind.DoThrow, What: dog}, {Do: mind.DoRest, Count: 1}}, all...)
			if !named {
				named, all = true, append([]mind.Wish{{Do: mind.DoNameThing, What: dog, Items: []string{"Moss"}}}, all...)
			}
		}
		return mind.Answer{Inwards: mind.Inwards{Steps: all}}
	})
	s.l.where = withDog(0)
	s.l.over = func() bool {
		s.l.mind.Inner.Break = 1 << 40
		return strings.Contains(strings.Join(news, " "), "is your friend now")
	}
	s.l.run(t, 280_000)
	all := strings.Join(news, "\n")
	t.Logf("after %.1f hours: %v\nfirst %q\nnow %v", float64(s.l.mind.Tick)/36_000, s.l.came, first, last.Scene.Sees)
	for _, want := range []string{"ate the fish that you threw to it", "does not run from you any more", "came when you called", "liked that you stroked it", "brought it back to you", "From now on it is called Moss", "Moss is your friend now"} {
		if !strings.Contains(all, want) {
			t.Errorf("it never heard %q", want)
		}
	}
	if !strings.Contains(first, "dog (animal)") || !strings.Contains(first, "keeps its distance") {
		t.Errorf("at first it was told %q", first)
	}
	for _, m := range s.l.mind.Known.Moments {
		if m.Verb == "friend" {
			return
		}
	}
	t.Error("it does not remember that")
}

// By itself it does not run after a dog that is shy.
func TestItLeavesAShyDogInPeace(t *testing.T) {
	t.Parallel()
	l := newLife(t, mind.Birth{Seed: 5}, true, nil)
	l.where = withDog(0)
	watched := false
	l.run(t, 18_000)
	for _, d := range l.ideas {
		if d.Kind == "dog" {
			if d.Verb == mind.GoTo || d.Verb == mind.Follow {
				t.Errorf("it does this with the dog: %s, %s", d.Verb, d.Why)
			}
			watched = watched || d.Verb == mind.Watch
		}
	}
	if !watched {
		t.Error("it never looked at the dog")
	}
}

// What cannot be done with an animal it is told in plain words.
func TestWhatOneCannotDoWithAnAnimal(t *testing.T) {
	t.Parallel()
	news := ""
	s := script(t, []contracts.ItemStack{stack("block.sand", 1), stack("material.twig", 2)},
		steps(mind.Wish{Do: mind.DoThrow, What: "dog"}, mind.Wish{Do: mind.DoFeed, What: "dog", Items: []string{"sand"}}, mind.Wish{Do: mind.DoCall, What: "Bello"}, mind.Wish{Do: mind.DoNameThing, What: "dog"}, mind.Wish{Do: mind.DoFeed, What: "dog"}),
		func(q mind.Question) mind.Answer { news += strings.Join(q.Scene.News, "\n") + "\n"; return goOn(q) })
	s.l.where = withDog(0)
	s.l.over = func() bool { return s.n >= 5 }
	s.l.run(t, 9000)
	for _, want := range []string{"it is too shy for that", "it is not food", "you know no such animal", "you did not say what it is to be called", "it has nothing good to eat with it"} {
		if !strings.Contains(news, want) {
			t.Errorf("it was not told %q: %s", want, news)
		}
	}
}

// It throws a shy dog something good to eat, and looks at it from where it is:
// neither frightens it.
func TestItIsGentleWithAShyDog(t *testing.T) {
	t.Parallel()
	news := ""
	s := script(t, []contracts.ItemStack{stack("food.berry", 3)},
		steps(mind.Wish{Do: mind.DoEat, What: "berry"}, mind.Wish{Do: mind.DoLook, What: "dog"}, mind.Wish{Do: mind.DoThrow, What: "dog", Items: []string{"berry"}}),
		func(q mind.Question) mind.Answer { news += strings.Join(q.Scene.News, "\n") + "\n"; return goOn(q) })
	s.l.where = withDog(0)
	s.l.over = func() bool { return s.n >= 3 }
	s.l.run(t, 9000)
	for _, want := range []string{"You did what you wanted: look at the dog", "You did what you wanted: feed the dog with berry"} {
		if !strings.Contains(news, want) {
			t.Errorf("it was not told %q: %s", want, news)
		}
	}
	for _, d := range s.l.ideas {
		if d.Kind == "dog" && d.Verb == mind.Inspect {
			t.Error("it walked up to a shy dog")
		}
	}
}
