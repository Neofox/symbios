package contracts_test

import (
	"encoding/json/v2"
	"fmt"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

func TestW4Boundary(t *testing.T) {
	type object = map[string]any
	accepts := func(name string, v any) bool {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return contracts.Validate(name, b) == nil
	}
	check := func(name string, v any, want bool) {
		t.Helper()
		if accepts(name, v) != want {
			t.Errorf("%s acceptance, want %v", name, want)
		}
	}
	var manifest object
	if err := json.Unmarshal(readFixture(t, "valid", "WorldManifest/island.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	empty := object{"species": []any{}, "founders": []any{}, "seedLots": []any{}}
	manifest["vegetation"] = empty
	manifest["protocolVersion"] = "10.0.0"
	check("WorldManifest", manifest, true)
	manifest["protocolVersion"] = "8.0.0"
	check("WorldManifest", manifest, false)
	for field := range empty {
		partial := object{"species": []any{}, "founders": []any{}, "seedLots": []any{}}
		delete(partial, field)
		check("VegetationConfig", partial, false)
	}
	bed := object{"x": 1, "y": 2, "z": 3}
	check("LabVegetationProbe", object{"support": bed, "cohorts": []any{}, "litterMass": 0, "litterNutrients": 0}, true)
	check("PlantEdits", object{"part": 0, "parts": 1, "upserts": []any{}, "removed": []string{"ent_abc", "scn_999999", "scn_1000000", "scn_999999999999999"}}, true)
	check("PlantProduct", object{"itemType": "food.berry", "fill": "full", "stock": 1}, false)
	p := object{"ownerId": "ent_abc", "species": "berry", "support": bed, "assetId": "flora.berry", "stage": "young", "condition": "healthy", "width": 1, "depth": 1, "height": 1, "rotation": 0, "products": []any{}}
	check("PublicPlant", p, true)
	upserts := make([]object, 65)
	for i := range upserts {
		upserts[i] = p
	}
	check("PlantEdits", object{"part": 0, "parts": 1, "upserts": upserts, "removed": []any{}}, false)
	for _, name := range []string{"SceneryId", "PlantKey"} {
		check(name, "scn_999999", true)
		check(name, "scn_999999999999999", true)
		check(name, "scn_1000000000000000", false)
		validAlias, validMillion := accepts(name, "scn_01000000"), accepts(name, "scn_1000000")
		if validAlias || !validMillion {
			t.Fatal("scenery ID boundary")
		}
	}
}

func TestW4EditBounds(t *testing.T) {
	e, err := contracts.Decode[contracts.PlantEdits](readFixture(t, "valid", "PlantEdits/mixed.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := blocks.ValidatePlantEdits(e); err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]contracts.PlantKey{{"scn_1000000", "scn_999999"}, {"ent_abc"}, {"scn_000001", "scn_000001"}, {"scn_000001", "ent_def"}} {
		e.Removed = ids
		if blocks.ValidatePlantEdits(e) == nil {
			t.Errorf("accepted %v", ids)
		}
	}
	e.Removed = nil
	for i := range 64 {
		e.Removed = append(e.Removed, contracts.PlantKey(fmt.Sprintf("scn_%06d", i)))
	}
	if blocks.ValidatePlantEdits(e) == nil {
		t.Error("accepted 65 owners")
	}
	e.Upserts = nil
	if err := blocks.ValidatePlantEdits(e); err != nil {
		t.Fatal(err)
	}
	e.Part = 1
	if blocks.ValidatePlantEdits(e) == nil {
		t.Error("accepted part >= parts")
	}
	e.Part = 0
	e.Removed = nil
	if blocks.ValidatePlantEdits(e) == nil {
		t.Error("accepted empty diff")
	}
}
