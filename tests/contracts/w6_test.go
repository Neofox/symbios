package contracts_test

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW6Contracts(t *testing.T) {
	type object = map[string]any
	fixture := func(name, file string) object {
		t.Helper()
		raw := readFixture(t, "valid", name+"/"+file+".json")
		v, ok := c.New(name)
		if !ok {
			t.Fatalf("missing binding for %s", name)
		}
		if err := c.DecodeInto(raw, v); err != nil {
			t.Fatal(err)
		}
		again, err := c.Encode(v)
		if err != nil {
			t.Fatal(err)
		}
		var want, got object
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(again, &got); err != nil || !reflect.DeepEqual(want, got) {
			t.Fatalf("%s/%s changed on round trip: %v", name, file, err)
		}
		return got
	}
	check := func(name string, doc object, want bool) {
		t.Helper()
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Validate(name, raw); (err == nil) != want {
			t.Errorf("%s acceptance, want %v, error %v", name, want, err)
		}
	}
	for _, name := range []string{"load", "collect", "draw", "plant", "irrigate"} {
		fixture("ActionCommand", name)
	}
	fixture("Entity", "ready-kiln")
	for _, name := range []string{"inspection", "station-ready", "water-drawn"} {
		fixture("WorldEvent", name)
	}
	water := fixture("LabReport", "rain-pulse")["water"].(object)
	plants := fixture("LabVegetationBudget", "sown")
	for _, tc := range []struct {
		name   string
		doc    object
		fields []string
	}{
		{"LabWaterBudget", water, []string{"openingCarriedMl", "carriedMl", "drawnMl", "consumedMl", "irrigatedMl"}},
		{"LabVegetationBudget", plants, []string{"addedMass", "addedNutrients"}},
	} {
		for _, field := range tc.fields {
			doc := maps.Clone(tc.doc)
			delete(doc, field)
			check(tc.name, doc, false)
			for _, invalid := range []any{-1, 0.5, 1 << 53} {
				doc[field] = invalid
				check(tc.name, doc, false)
			}
		}
	}
	manifest := fixture("WorldManifest", "island")
	if manifest["protocolVersion"] != "10.3.0" {
		t.Fatal(manifest["protocolVersion"])
	}
	manifest["protocolVersion"] = "8.0.0"
	check("WorldManifest", manifest, false)
	manifest["protocolVersion"] = "10.3.0"
	rules := fixture("WorkshopRules", "kiln")
	view := fixture("WorkshopView", "local")
	bound := func(name string, doc object, field string, limit int) {
		t.Helper()
		row := doc[field].([]any)[:1]
		for _, n := range []int{limit, limit + 1} {
			candidate := maps.Clone(doc)
			candidate[field] = slices.Repeat(row, n)
			check(name, candidate, n == limit)
		}
	}
	bound("WorldManifest", manifest, "recipes", 256)
	delete(manifest, "workshop")
	check("WorldManifest", manifest, false)
	for field, limit := range map[string]int{"items": 256, "tools": 16, "stations": 32, "objects": 64} {
		bound("WorkshopRules", rules, field, limit)
		incomplete := maps.Clone(rules)
		delete(incomplete, field)
		check("WorkshopRules", incomplete, false)
	}
	for field, limit := range map[string]int{"recipes": 128, "pickups": 32, "tools": 16, "objects": 64} {
		bound("WorkshopView", view, field, limit)
	}
	offer := maps.Clone(view["recipes"].([]any)[0].(object))
	ids := make([]string, 33)
	for i := range ids {
		ids[i] = fmt.Sprintf("ent_%06d", i+1)
	}
	offer["stationEntityIds"] = ids[:32]
	check("RecipeOffer", offer, true)
	offer["stationEntityIds"] = ids
	check("RecipeOffer", offer, false)
	recipe := fixture("Recipe", "brick-firing")
	for _, field := range []string{"inputs", "outputs"} {
		bound("Recipe", recipe, field, 8)
		empty := maps.Clone(recipe)
		empty[field] = []any{}
		check("Recipe", empty, false)
	}
	recipe["durationMillis"] = 0
	check("Recipe", recipe, false)
	recipe["durationMillis"] = 1
	for _, ms := range []int{0, 1, 43200000, 43200001} {
		recipe["processMillis"] = ms
		check("Recipe", recipe, ms == 1 || ms == 43200000)
	}
	observed := fixture("Observation", "local-conditions")
	observed["workshop"] = view
	drawable := fixture("ObservedWater", "drawable")
	observed["water"] = []object{drawable}
	check("Observation", observed, true)
	blocks := observed["blocks"].(object)
	body := observed["self"].(object)["body"].(object)
	for _, n := range []int{64, 65} {
		body["carryCapacity"] = n
		blocks["placeable"] = slices.Repeat([]string{"block.stone"}, n)
		check("CreatureBody", body, n == 64)
		check("Inventory", object{"capacity": n, "items": []any{}}, n == 64)
		check("ObservedBlocks", blocks, n == 64)
	}
	source := drawable["source"].(object)
	cell := source["cell"]
	entity := object{"targetEntityId": "ent_000002"}
	for kind, targets := range map[string][]object{
		"gather": {entity, {"sceneryId": "scn_000001"}, {"source": source}},
		"drink":  {entity, {"itemType": "material.water"}, {"source": source}},
		"water":  {entity, {"cell": cell}},
	} {
		check("ActionParams", object{"kind": kind}, false)
		for i, target := range targets {
			action := maps.Clone(target)
			action["kind"] = kind
			check("ActionParams", action, true)
			for _, other := range targets[:i] {
				double := maps.Clone(action)
				maps.Copy(double, other)
				check("ActionParams", double, false)
			}
		}
	}
}
