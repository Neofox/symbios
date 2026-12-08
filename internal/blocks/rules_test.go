package blocks

import (
	"os"
	"strings"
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
	millis := contracts.DurationMillis(1000)
	yields := contracts.Slug("block.dirt")
	for _, tc := range []struct {
		name   string
		want   string // substring that identifies this case's own invariant
		mutate func(r *contracts.BlockRules)
	}{
		{"air not first", "material 0 must be air", func(r *contracts.BlockRules) { r.Materials[0], r.Materials[1] = r.Materials[1], r.Materials[0] }},
		{"air slug on a non-air category", "material 0 must be air", func(r *contracts.BlockRules) { r.Materials[0].Category = contracts.BlockCategoryGround }},
		{"second air category", "only index 0 may", func(r *contracts.BlockRules) { r.Materials[index(*r, "grass")].Category = contracts.BlockCategoryAir }},
		{"duplicate slug", "repeats slug", func(r *contracts.BlockRules) { r.Materials[index(*r, "dirt")].Slug = "grass" }},
		{"two bedrocks", "exactly one bedrock", func(r *contracts.BlockRules) {
			r.Materials[index(*r, "water")].Category = contracts.BlockCategoryBedrock
		}},
		{"no bedrock", "exactly one bedrock", func(r *contracts.BlockRules) {
			r.Materials[index(*r, "bedrock")].Category = contracts.BlockCategoryFluid
		}},
		{"diggable without digMillis", "has no digMillis", func(r *contracts.BlockRules) { r.Materials[index(*r, "dirt")].DigMillis = nil }},
		{"diggable without yields", "has no yields", func(r *contracts.BlockRules) { r.Materials[index(*r, "dirt")].Yields = nil }},
		{"fluid placeable", "cannot be placeable", func(r *contracts.BlockRules) { r.Materials[index(*r, "water")].Placeable = true }},
		{"fluid diggable", "cannot be diggable", func(r *contracts.BlockRules) {
			m := &r.Materials[index(*r, "water")]
			m.Diggable, m.DigMillis, m.Yields = true, &millis, &yields
		}},
		{"size not divisible by chunkSize", "not divisible by chunkSize", func(r *contracts.BlockRules) { r.Volume.Size.X = 500 }},
		{"chunkSize zero", "chunkSize must be positive", func(r *contracts.BlockRules) { r.Volume.ChunkSize = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := islandRules(t)
			tc.mutate(&r)
			err := ValidateRules(r)
			if err == nil {
				t.Fatal("ValidateRules accepted a broken rule set")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}
