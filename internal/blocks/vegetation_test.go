package blocks

import (
	"fmt"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW4PublicDigest(t *testing.T) {
	prop := c.StaticProp{ID: "scn_999999", AssetID: "tree.oak"}
	plant := c.PublicPlant{
		OwnerID: "ent_abc", Species: "berry", Support: c.BlockPos{X: 1, Y: 2, Z: 3},
		AssetID: "flora.berry", Stage: "young", Condition: "healthy", Width: 1, Depth: 1, Height: 1,
		Products: []c.PlantProduct{{ItemType: "food.berry", Fill: "partial"}},
	}
	digest := func(props []c.StaticProp, plants []c.PublicPlant) string {
		return WorldFingerprint([]string{""}, nil, props, plants, nil)
	}
	props := []c.StaticProp{prop}
	plants := []c.PublicPlant{plant}
	original := digest(props, plants)
	for name, mutate := range map[string]func(*c.StaticProp, *c.PublicPlant){
		"gathers": func(p *c.StaticProp, _ *c.PublicPlant) { p.GathersLeft = new(int64) },
		"clear":   func(p *c.StaticProp, _ *c.PublicPlant) { p.Cleared = new(true) },
		"stage":   func(_ *c.StaticProp, p *c.PublicPlant) { p.Stage = "mature" },
		"product": func(_ *c.StaticProp, p *c.PublicPlant) {
			p.Products = []c.PlantProduct{{ItemType: "food.berry", Fill: "full"}}
		},
		"footprint": func(_ *c.StaticProp, p *c.PublicPlant) { p.Depth++ },
		"owner":     func(_ *c.StaticProp, p *c.PublicPlant) { p.OwnerID = "scn_1000000" },
	} {
		p, q := prop, plant
		mutate(&p, &q)
		if digest([]c.StaticProp{p}, []c.PublicPlant{q}) == original {
			t.Errorf("%s did not change %s", name, original)
		}
	}
	if digest(props, nil) == original {
		t.Error("removal did not change fingerprint")
	}
	later, tree := prop, plant
	later.ID = "scn_1000000"
	tree.OwnerID = "scn_999999"
	duplicate, descending := plant, plant
	item := plant.Products[0]
	duplicate.Products = []c.PlantProduct{item, item}
	descending.Products = []c.PlantProduct{{ItemType: "seed.berry", Fill: "full"}, item}
	for _, bad := range []c.BlockWorld{
		{Plants: []c.PublicPlant{duplicate}}, {Plants: []c.PublicPlant{descending}},
		{Props: []c.StaticProp{prop, prop}}, {Props: []c.StaticProp{later, prop}},
		{Plants: []c.PublicPlant{plant, plant}}, {Plants: []c.PublicPlant{tree, plant}},
	} {
		bad.Volume = c.BlockVolumeSpec{ChunkSize: 16, Size: c.BlockExtent{X: 16, Y: 16, Z: 16}}
		if err := VerifyFingerprints(bad); err == nil || !strings.Contains(err.Error(), "out of order") {
			t.Errorf("expected an ordering error, got %v", err)
		}
		func() {
			defer func() {
				if recover() == nil {
					t.Error("hashed unordered records")
				}
			}()
			digest(bad.Props, bad.Plants)
		}()
	}
}

func TestW4PublicDigestPartial(t *testing.T) {
	for _, vector := range loadVectors(t).WorldCases {
		w := decodeWorld(t, vector.World)
		if len(w.Plants) == 0 {
			continue
		}
		v, err := NewVolume(w, rulesWith(t, vector.RulesVolume, vector.ExtraMaterials...))
		if err != nil {
			t.Fatal(err)
		}
		partial := w
		partial.Chunks, err = v.Chunks([]int{0})
		if err != nil || len(partial.Chunks) != 1 || len(w.Chunks) <= 1 {
			t.Fatal("partial download", err)
		}
		if v.PublicFingerprint(partial.Props, partial.Plants, nil) != vector.WorldFingerprint {
			t.Fatal("partial projection differs")
		}
		if v.PublicFingerprint(nil, partial.Plants, nil) == vector.WorldFingerprint || v.PublicFingerprint(partial.Props, nil, nil) == vector.WorldFingerprint {
			t.Fatal("missing projection undetected")
		}
		return
	}
	t.Fatal("missing public projection vector")
}

func TestW4PlantEditPartBoundsAndOrdering(t *testing.T) {
	low := c.PublicPlant{OwnerID: "scn_999999"}
	high := c.PublicPlant{OwnerID: "scn_1000000"}
	full := make([]c.PlantKey, 64)
	for i := range full {
		full[i] = c.PlantKey(fmt.Sprintf("scn_%06d", i+1))
	}
	for _, tc := range []struct {
		name        string
		part, parts int64
		upserts     []c.PublicPlant
		removed     []c.PlantKey
		valid       bool
	}{
		{"first", 0, 1024, []c.PublicPlant{low, high}, nil, true},
		{"last", 1023, 1024, nil, full, true},
		{"past-last", 1024, 1024, nil, full, false},
		{"too-many-parts", 0, 1025, nil, full, false},
		{"negative", -1, 1, nil, full, false},
		{"empty", 0, 1, nil, nil, false},
		{"full-mixed", 0, 1, []c.PublicPlant{high}, full[:63], true},
		{"overfull", 0, 1, []c.PublicPlant{high}, full, false},
		{"overlap", 0, 1, []c.PublicPlant{low, high}, []c.PlantKey{full[0], high.OwnerID}, false},
		{"reversed-upserts", 0, 1, []c.PublicPlant{high, low}, nil, false},
		{"reversed-removals", 0, 1, nil, []c.PlantKey{high.OwnerID, low.OwnerID}, false},
		{"duplicate", 0, 1, nil, []c.PlantKey{low.OwnerID, low.OwnerID}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePlantEdits(c.PlantEdits{Part: tc.part, Parts: tc.parts, Upserts: tc.upserts, Removed: tc.removed})
			if (err == nil) != tc.valid {
				t.Fatalf("valid = %t, error = %v", tc.valid, err)
			}
		})
	}
}
