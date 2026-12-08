package blocks

import (
	"os"
	"testing"

	contracts "symbios/generated/go/contracts"
)

func islandRules(t *testing.T) contracts.BlockRules {
	t.Helper()
	data, err := os.ReadFile("../../worlds/island/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := contracts.Decode[contracts.WorldManifest](data)
	if err != nil {
		t.Fatal(err)
	}
	return m.Blocks
}

func TestIslandRulesAreValid(t *testing.T) {
	if err := ValidateRules(islandRules(t)); err != nil {
		t.Fatal(err)
	}
}

func TestRulesRejectEachBrokenInvariant(t *testing.T) {
	index := func(r contracts.BlockRules, slug string) int {
		for i, m := range r.Materials {
			if string(m.Slug) == slug {
				return i
			}
		}
		t.Fatalf("island has no %s material", slug)
		return -1
	}
	for _, tc := range []struct {
		name   string
		mutate func(r *contracts.BlockRules)
	}{
		{"air not first", func(r *contracts.BlockRules) { r.Materials[0], r.Materials[1] = r.Materials[1], r.Materials[0] }},
		{"air slug on a non-air category", func(r *contracts.BlockRules) { r.Materials[0].Category = contracts.BlockCategoryGround }},
		{"second air category", func(r *contracts.BlockRules) { r.Materials[index(*r, "grass")].Category = contracts.BlockCategoryAir }},
		{"duplicate slug", func(r *contracts.BlockRules) { r.Materials[index(*r, "dirt")].Slug = "grass" }},
		{"two bedrocks", func(r *contracts.BlockRules) {
			r.Materials[index(*r, "stone")].Category = contracts.BlockCategoryBedrock
		}},
		{"diggable without digMillis", func(r *contracts.BlockRules) { r.Materials[index(*r, "dirt")].DigMillis = nil }},
		{"diggable without yields", func(r *contracts.BlockRules) { r.Materials[index(*r, "dirt")].Yields = nil }},
		{"fluid placeable", func(r *contracts.BlockRules) { r.Materials[index(*r, "water")].Placeable = true }},
		{"size not divisible by chunkSize", func(r *contracts.BlockRules) { r.Volume.Size.X = 500 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := islandRules(t)
			tc.mutate(&r)
			if err := ValidateRules(r); err == nil {
				t.Fatal("ValidateRules accepted a broken rule set")
			}
		})
	}
}
