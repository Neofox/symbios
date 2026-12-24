package mind

import (
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

func TestPaintingIdeaCanComeInADeepThought(t *testing.T) {
	m := newborn(t, 3, 20000)
	s := Step{Do: DoPaint, Kind: easel}
	if why := m.bring(&s, Inwards{Work: &Piece{}}, DeepThought); why == "" {
		t.Error("accepted an empty idea")
	}
	if why := m.bring(&s, Inwards{Work: &Piece{Words: "The green hill."}}, DeepThought); why != "" {
		t.Fatal(why)
	}
	m.Inner.Steps = []Step{s}
	if m.sketches() != "" {
		t.Error("drew before the surface was ready")
	}
	m.Inner.Steps[0].Ready = true
	if !strings.Contains(m.sketches(), "The green hill.") {
		t.Error("the idea was lost")
	}
}

func TestPaintingCuriosityDoesNotTeachARecipe(t *testing.T) {
	m := newborn(t, 3, 20000)
	o := contracts.Observation{Tick: m.Tick}
	o.Self.Inventory = &contracts.Inventory{Capacity: 16, Items: []contracts.ItemStack{{ItemType: "material.herb", Quantity: 1}}}
	hints := strings.Join(m.itches(o, nil), " ")
	if !strings.Contains(hints, "colour") || strings.Contains(hints, "mushroom") || strings.Contains(hints, "easel") || strings.Contains(hints, "dye") {
		t.Errorf("with one herb: %q", hints)
	}
	m.Inner.Works = []Opus{{Tick: m.Tick - 1, Text: "painted a picture"}}
	if strings.Contains(strings.Join(m.itches(o, nil), " "), "colour") {
		t.Error("wanted to paint again right away")
	}
}

func TestPaintingRemembersOnlyARecipeItHasUsed(t *testing.T) {
	m := newborn(t, 3, 20000)
	o := contracts.Observation{Tick: m.Tick}
	o.Self.Inventory = &contracts.Inventory{Capacity: 16, Items: []contracts.ItemStack{{ItemType: "material.twig", Quantity: 1}}}
	k := &Skill{Recipe: "recipe.flag", Makes: flag, Needs: []Need{{"material.twig", 2}, {"material.cloth", 1}}}
	m.Known.Skills[k.Recipe] = k
	if idea := m.paintingIdea(o, nil); idea != "" {
		t.Errorf("an untested recipe: %q", idea)
	}
	k.Worked++
	if kind, idea := m.paintingSurface(o); kind != flag || !strings.Contains(idea, "flag") {
		t.Errorf("after making a flag: %s, %q", kind, idea)
	}
	k.Row = 3
	if idea := m.paintingIdea(o, nil); idea != "" {
		t.Errorf("after repeated failures: %q", idea)
	}
}
