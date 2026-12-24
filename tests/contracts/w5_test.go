package contracts_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world"
)

func TestW5InstalledManifests(t *testing.T) {
	for _, world := range []string{"island", "fieldlab"} {
		raw, err := os.ReadFile("../../worlds/" + world + "/manifest.json")
		if err != nil {
			t.Fatal(err)
		}
		manifest, err := contracts.Decode[contracts.WorldManifest](raw)
		if err != nil {
			t.Fatal(err)
		}
		if manifest.ProtocolVersion != "10.3.0" {
			t.Errorf("%s protocol = %s, want 10.3.0", world, manifest.ProtocolVersion)
		}
		var gather, clear contracts.ActionTargetKind
		for _, action := range manifest.Actions {
			switch action.Kind {
			case "gather":
				gather = action.Target
			case "clear":
				clear = action.Target
			}
		}
		wantGather := contracts.ActionTargetKindEntityOrScenery
		if world == "island" {
			wantGather = contracts.ActionTargetKindEntitySceneryOrSource
		}
		if gather != wantGather || clear != "scenery" {
			t.Errorf("%s targets: gather %q, clear %q", world, gather, clear)
		}
	}
}

func TestW5Boundary(t *testing.T) {
	type object = map[string]any
	fixture := func(path string) object {
		t.Helper()
		var doc object
		if err := json.Unmarshal(readFixture(t, "valid", path), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	check := func(name string, doc object, want bool) {
		t.Helper()
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := contracts.Validate(name, raw); (err == nil) != want {
			t.Errorf("%s acceptance, want %v, error %v", name, want, err)
		}
	}
	manifest := fixture("WorldManifest/island.json")
	delete(manifest, "geology")
	delete(manifest, "resourceSupplies")
	check("WorldManifest", manifest, true)
	supply := fixture("ResourceSupply/driftwood.json")
	manifest["resourceSupplies"] = slices.Repeat([]object{supply}, 65)
	check("WorldManifest", manifest, false)
	manifest["resourceSupplies"] = []object{supply}
	geo := fixture("GeologyConfig/ridge.json")
	manifest["geology"] = geo
	check("WorldManifest", manifest, true)

	for _, field := range []string{"fixedSurfaces", "outcropSurfaces"} {
		t.Run(field, func(t *testing.T) {
			original := geo[field]
			defer func() { geo[field] = original }()
			delete(geo, field)
			check("WorldManifest", manifest, false)
			for _, invalid := range [][]string{{"rock", "rock"}, {"block.rock"}} {
				geo[field] = invalid
				check("WorldManifest", manifest, false)
			}
			names := make([]string, 65)
			for i := range names {
				names[i] = fmt.Sprintf("rock_%d", i)
			}
			for _, n := range []int{0, 64, 65} {
				geo[field] = names[:n]
				check("WorldManifest", manifest, n <= 64)
			}
		})
	}

	regions := geo["regions"].([]any)
	geo["regions"] = []any{}
	check("WorldManifest", manifest, false)
	geo["regions"] = slices.Repeat(regions, 65)
	check("WorldManifest", manifest, false)
	geo["regions"] = regions
	layer := regions[0].(object)["layers"].([]any)[0].(object)
	layer["maxThickness"] = 1.5
	check("WorldManifest", manifest, false)
	layer["maxThickness"] = 3
	deposit := geo["deposits"].([]any)[0].(object)
	delete(deposit, "hosts")
	check("WorldManifest", manifest, false)

	berry := fixture("ObservedEntity/berry.json")
	product := berry["products"].([]any)
	berry["products"] = slices.Repeat(product, 8)
	check("ObservedEntity", berry, true)
	berry["products"] = slices.Repeat(product, 9)
	check("ObservedEntity", berry, false)
}

// This fixture is valid JSON Schema. Its error depends on other fields.
func TestW5GeologyFixedSurfaceInRegion(t *testing.T) {
	raw, err := os.ReadFile("testdata/GeologyConfig/fixed-surface-in-region.json")
	if err != nil {
		t.Fatal(err)
	}
	g, err := contracts.Decode[contracts.GeologyConfig](raw)
	if err != nil {
		t.Fatal(err)
	}
	m, opening := bt.Island(t)
	m.Geology = &g
	raw, err = os.ReadFile("../../assets/runtime/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := contracts.Decode[contracts.AssetManifest](raw)
	if err != nil {
		t.Fatal(err)
	}
	_, err = world.NewBundle(m, catalog, opening, strings.Repeat("0", 64))
	if err == nil || !strings.Contains(err.Error(), "ridge") || !strings.Contains(err.Error(), "path") {
		t.Fatalf("expected an error naming the region and fixed surface, got %v", err)
	}
}
