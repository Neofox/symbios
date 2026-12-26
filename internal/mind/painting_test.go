package mind_test

import (
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// With no surface to start with it can notice the dye, decide to make some,
// then see the easel and take its own idea all the way to a picture.
func TestPaintingFromWhatItCanMake(t *testing.T) {
	t.Parallel()
	s := script(t, []contracts.ItemStack{stack("block.plank", 1), stack("material.twig", 2), stack("material.herb", 1), stack("material.mushroom", 1)},
		goOn,
		func(q mind.Question) mind.Answer {
			if hints := strings.Join(q.Scene.Itches, " "); !strings.Contains(hints, "dye") || strings.Contains(hints, "easel") {
				t.Error("before making the dye it should notice dye alone, with no easel yet")
			}
			return steps(mind.Wish{Do: mind.DoMake, What: "material.dye"})(q)
		}, func(q mind.Question) mind.Answer {
			if hints := strings.Join(q.Scene.Itches, " "); !strings.Contains(hints, "easel") {
				t.Error("after making the dye it did not notice the easel")
			}
			return says(mind.DoPaint, func(in *mind.Inwards) { in.Work = &mind.Piece{Title: "Reflection", Words: "The sky in a puddle."} })(q)
		}, goOn)
	// The hands can craft before the first thought. Withhold recipes
	// until that warm-up turn, then let the island offer them as usual.
	s.l.alters = func(o *contracts.Observation) {
		if s.n == 0 && o.Workshop != nil {
			o.Workshop.Recipes = []contracts.RecipeOffer{}
		}
	}
	var asks []string
	s.draws = func(q mind.Question) mind.Answer {
		asks = append(asks, q.Scene.Ask)
		return mind.Answer{Inwards: mind.Inwards{Work: &mind.Piece{Picture: []string{"cb", "yy"}}}}
	}
	s.l.over = func() bool { return s.l.came["inscribe completed"] > 0 }
	s.l.run(t, 10000)
	var recipes []string
	for _, c := range s.l.commands {
		if p := c.Action.CraftParams; p != nil && (p.RecipeID == "recipe.dye" || p.RecipeID == "recipe.easel") {
			recipes = append(recipes, string(p.RecipeID))
		}
	}
	if !slices.Equal(recipes, []string{"recipe.dye", "recipe.easel"}) || s.l.came["inscribe completed"] != 1 {
		t.Fatalf("recipes %v, actions %v", recipes, s.l.came)
	}
	if len(asks) != 1 || !strings.Contains(asks[0], "The sky in a puddle.") {
		t.Errorf("expected one request for the intended picture, got %d requests", len(asks))
	}
	if len(s.l.events) != 1 || s.l.events[0].Payload.WorkChangedEvent == nil {
		t.Fatalf("events %v", s.l.events)
	}
	if w := s.l.events[0].Payload.WorkChangedEvent.Work; w.Title == nil || *w.Title != "Reflection" || !slices.Equal(w.Picture, []contracts.PaintRow{"cb", "yy"}) {
		t.Errorf("picture %v", w)
	}
	twin := mind.New()
	for _, input := range s.l.inputs {
		if _, err := twin.Take(input); err != nil {
			t.Fatal(err)
		}
	}
	if save(t, twin) != save(t, s.l.mind) {
		t.Error("replaying the painting changed the mind")
	}
}

// A picture without a named surface can go on the flag it has.
func TestPaintingOnTheFlagItCarries(t *testing.T) {
	t.Parallel()
	s := script(t, []contracts.ItemStack{stack("furniture.flag", 1)}, func(q mind.Question) mind.Answer {
		if hints := strings.Join(q.Scene.Itches, " "); !strings.Contains(hints, "flag") || strings.Contains(hints, "easel") {
			t.Errorf("with a flag: %q", hints)
		}
		return says(mind.DoPaint, func(in *mind.Inwards) { in.Work = &mind.Piece{Title: "Wind"} })(q)
	}, goOn)
	var ask string
	s.draws = func(q mind.Question) mind.Answer {
		ask = q.Scene.Ask
		return mind.Answer{Inwards: mind.Inwards{Work: &mind.Piece{Picture: []string{"wwb", "bbw"}}}}
	}
	s.l.over = func() bool { return s.l.came["inscribe completed"] > 0 }
	s.l.run(t, 4000)
	if !strings.Contains(ask, "flag") || s.l.came["inscribe completed"] != 1 {
		t.Errorf("drawing request %q, actions %v", ask, s.l.came)
	}
}

// Naming the flag still means the flag, even beside a blank easel.
func TestPaintingOnTheSurfaceItNames(t *testing.T) {
	t.Parallel()
	s := script(t, []contracts.ItemStack{stack("furniture.easel", 1), stack("furniture.flag", 1)},
		steps(mind.Wish{Do: mind.DoSetDown, What: "furniture.easel"}),
		says(mind.DoPaint, func(in *mind.Inwards) {
			in.Steps[0].What = "flag"
			in.Work = &mind.Piece{Title: "Wind", Picture: []string{"wwb", "bbw"}}
		}), goOn)
	s.l.over = func() bool { return s.l.came["inscribe completed"] > 0 }
	s.l.run(t, 4000)
	if did(s.l, mind.SetDown, "furniture.easel") != 1 || did(s.l, mind.Inscribe, "furniture.flag") != 1 {
		t.Errorf("actions %s", verbs(s.l))
	}
}
