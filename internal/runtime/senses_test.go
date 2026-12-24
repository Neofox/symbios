package runtime

import (
	"os"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

func islandSenses(t *testing.T) (senses, c.WorldManifest) {
	t.Helper()
	raw, err := os.ReadFile("../../worlds/island/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := c.Decode[c.WorldManifest](raw)
	if err != nil {
		t.Fatal(err)
	}
	s, err := newSenses(m)
	if err != nil {
		t.Fatal(err)
	}
	return s, m
}

// The world's half of proof 6: nothing in a mind's view says what is food,
// whatever it holds, sees, could gather or could make.
func TestAMindIsNotToldWhatIsFood(t *testing.T) {
	s, m := islandSenses(t)
	var foods, meals []c.Slug
	for _, item := range m.Workshop.Items {
		if item.Edible || item.Drinkable != nil && *item.Drinkable {
			meals = append(meals, item.ItemType)
		}
		if strings.HasPrefix(string(item.ItemType), foodPrefix) {
			foods = append(foods, item.ItemType)
		}
	}
	if len(foods) != 18 || len(meals) != 19 {
		t.Fatalf("%d foods, %d meals", len(foods), len(meals))
	}
	raw, err := os.ReadFile(digAndBuildObservation)
	if err != nil {
		t.Fatal(err)
	}
	seenBefore, err := c.Decode[c.Observation](raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range foods {
		o := seenBefore
		stack := []c.ItemStack{{ItemType: item, Quantity: 2}}
		product := []c.PlantProduct{{ItemType: item, Fill: c.ResourceFillFull}}
		o.Self.Body.HeldItem = &item
		o.Self.Inventory = &c.Inventory{Capacity: 16, Items: stack}
		o.VisibleEntities = []c.ObservedEntity{{EntityID: "ent_000010", Kind: c.EntityKindFlora, Label: "berry bush", Affordances: []c.ActionKind{"inspect", "eat", "drink", "gather"},
			Holds: stack, Products: product, Resource: &c.ObservedResource{ResourceType: item, Fill: c.ResourceFillFull}}}
		o.Scenery = []c.ObservedScenery{{ID: "scn_000010", Kind: "scenery.herb", Products: product}}
		o.Blocks.Placeable = []c.Slug{item}
		o.Workshop = &c.WorkshopView{Recipes: []c.RecipeOffer{{RecipeID: "recipe.pie", Inputs: stack, Outputs: stack, StationEntityIDs: []c.EntityID{}}},
			Pickups: []c.ReadyPickup{}, Tools: []c.Slug{item}, Objects: []c.Slug{item}}
		o.AvailableActions = []c.AvailableAction{{Kind: "move_to", TargetEntityIDs: []c.EntityID{}}, {Kind: "eat", TargetEntityIDs: []c.EntityID{"ent_000010"}}}
		before, err := c.Encode(o)
		if err != nil {
			t.Fatal(err)
		}
		seen, err := c.Encode(s.see(o))
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(before), `"food.`); n != 11 {
			t.Fatalf("the world names %s in %d places; the test covers 11", item, n)
		}
		if strings.Contains(string(seen), "food.") || !strings.Contains(string(seen), string(s.name(item))) {
			t.Errorf("%s: %s", item, seen)
		}
		if again, _ := c.Encode(o); string(again) != string(before) {
			t.Error("the world's own view changed")
		}
		v := s.see(o)
		if e := v.VisibleEntities[0]; len(e.Affordances) != 2 || e.Affordances[0] != "inspect" || e.Affordances[1] != "gather" {
			t.Errorf("affordances %v", e.Affordances)
		}
		if a := v.AvailableActions; len(a) != 3 || a[0].Kind != "move_to" || a[1].Kind != "eat" || len(a[1].TargetEntityIDs) != 0 || a[2].Kind != "drink" {
			t.Errorf("offers %+v", a)
		}
		for _, e := range []c.WorldEventPayload{
			{InventoryChangedEvent: &c.InventoryChangedEvent{EntityID: "ent_000001", ItemType: item, Delta: 1, QuantityAfter: 1}},
			{InspectedEvent: &c.InspectedEvent{Entity: o.VisibleEntities[0]}},
			{FishedEvent: &c.FishedEvent{BodyID: "wb_pond", ItemType: &item}},
			{AnimalDeedEvent: &c.AnimalDeedEvent{AnimalID: "ent_000200", Deed: c.AnimalDeedAte, ItemType: &item}},
		} {
			told, err := c.Encode(s.hear(c.WorldEvent{Seq: 1, WorldID: "wld_island", SubjectIDs: []c.EntityID{}, Payload: e}))
			if err != nil || strings.Contains(string(told), "food.") || strings.Contains(string(told), `"eat"`) {
				t.Errorf("%s %v", told, err)
			}
		}
	}
	// It could always eat and always drink, so an offer says nothing.
	bare := seenBefore
	bare.AvailableActions = []c.AvailableAction{}
	if a := s.see(bare).AvailableActions; len(a) != 2 {
		t.Errorf("offers %+v", a)
	}
}

// A mind uses the names it was told, and no others work.
func TestAMindsNamesFindTheirItems(t *testing.T) {
	s, m := islandSenses(t)
	for _, item := range m.Workshop.Items {
		told := s.name(item.ItemType)
		for _, a := range []c.ActionParams{
			{EatParams: &c.EatParams{ItemType: &told}}, {DrinkParams: &c.DrinkParams{ItemType: &told}},
			{GatherParams: &c.GatherParams{TargetEntityID: new(c.EntityID("ent_000010")), ItemType: &told}},
			{PutInParams: &c.PutInParams{TargetEntityID: "ent_000010", ItemType: told, Quantity: 1}}, {TakeOutParams: &c.TakeOutParams{TargetEntityID: "ent_000010", ItemType: told, Quantity: 1}},
			{HandleAnimalParams: &c.HandleAnimalParams{TargetEntityID: "ent_000010", How: c.AnimalHandlingFeed, ItemType: &told}},
		} {
			cmd, known := s.mean(c.ActionCommand{Action: a})
			var got *c.Slug
			switch a := cmd.Action; {
			case a.EatParams != nil:
				got = a.EatParams.ItemType
			case a.DrinkParams != nil:
				got = a.DrinkParams.ItemType
			case a.GatherParams != nil:
				got = a.GatherParams.ItemType
			case a.PutInParams != nil:
				got = &a.PutInParams.ItemType
			case a.TakeOutParams != nil:
				got = &a.TakeOutParams.ItemType
			case a.HandleAnimalParams != nil:
				got = a.HandleAnimalParams.ItemType
			}
			if !known || *got != item.ItemType || told != s.name(item.ItemType) {
				t.Errorf("%s was told as %s and came back as %s", item.ItemType, told, *got)
			}
		}
	}
	guess := c.Slug("food.berry")
	if _, known := s.mean(c.ActionCommand{Action: c.ActionParams{EatParams: &c.EatParams{ItemType: &guess}}}); known {
		t.Error("a name no mind was told works")
	}
}

// Nor by what an animal has in its mouth, or what lies there for it.
func TestWhatLiesForAnAnimalIsNoFoodByName(t *testing.T) {
	s, _ := islandSenses(t)
	body := c.AnimalBody{Species: "animal.dog", Mode: c.AnimalModeWalk, Trust: new(c.AnimalTrustStrange), After: &c.AnimalPrey{ItemType: "food.fish"}, Carries: new(c.Slug("food.apple"))}
	seen := s.see(c.Observation{VisibleEntities: []c.ObservedEntity{{EntityID: "ent_find000001", Kind: c.EntityKindAnimal, Label: "dog", Animal: &body}}}).VisibleEntities[0].Animal
	if seen.After.ItemType != "material.fish" || *seen.Carries != "material.apple" || body.After.ItemType != "food.fish" {
		t.Errorf("a mind is told of %s and %s, and the world keeps %s", seen.After.ItemType, *seen.Carries, body.After.ItemType)
	}
}
