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

// Each case breaks one invariant and nothing else, so its error is its own.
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
	// recategorize gives a material a new category and makes it neither
	// diggable, placeable nor wettable, which every category allows.
	recategorize := func(r *contracts.BlockRules, slug string, c contracts.BlockCategory) {
		m := &r.Materials[index(*r, slug)]
		m.Category, m.Diggable, m.Placeable, m.Wettable = c, false, false, false
		m.Liquid = nil
	}
	millis := contracts.DurationMillis(1000)
	yields := contracts.Slug("block.dirt")
	for _, tc := range []struct {
		name   string
		want   string // the full message, without Go's "blocks: " prefix
		mutate func(r *contracts.BlockRules)
	}{
		{"air not first", `material 0 must be air (slug "bedrock", category "bedrock")`, func(r *contracts.BlockRules) { r.Materials[0], r.Materials[1] = r.Materials[1], r.Materials[0] }},
		{"air slug on a non-air category", `material 0 must be air (slug "air", category "ground")`, func(r *contracts.BlockRules) { r.Materials[0].Category = contracts.BlockCategoryGround }},
		{"second air category", `material 3 ("grass") has category air; only index 0 may`, func(r *contracts.BlockRules) { recategorize(r, "grass", contracts.BlockCategoryAir) }},
		{"duplicate slug", `material 9 repeats slug "grass" of material 3`, func(r *contracts.BlockRules) { r.Materials[index(*r, "dirt")].Slug = "grass" }},
		{"two bedrocks", "want exactly one bedrock material, have 2", func(r *contracts.BlockRules) { recategorize(r, "marsh", contracts.BlockCategoryBedrock) }},
		{"no bedrock", "want exactly one bedrock material, have 0", func(r *contracts.BlockRules) { recategorize(r, "bedrock", contracts.BlockCategoryGround) }},
		{"no fluid", "want at least one fluid material, have 0", func(r *contracts.BlockRules) { recategorize(r, "water", contracts.BlockCategoryGround) }},
		{"diggable without digMillis", `diggable material 9 ("dirt") has no digMillis`, func(r *contracts.BlockRules) { r.Materials[index(*r, "dirt")].DigMillis = nil }},
		{"diggable without yields", `diggable material 9 ("dirt") has no yields`, func(r *contracts.BlockRules) { r.Materials[index(*r, "dirt")].Yields = nil }},
		{"fluid placeable", `material 2 ("water") is fluid and cannot be placeable`, func(r *contracts.BlockRules) { r.Materials[index(*r, "water")].Placeable = true }},
		{"fluid diggable", `material 2 ("water") is fluid and cannot be diggable`, func(r *contracts.BlockRules) {
			m := &r.Materials[index(*r, "water")]
			m.Diggable, m.DigMillis, m.Yields = true, &millis, &yields
		}},
		{"air wettable", `material 0 ("air") is air and cannot be wettable`, func(r *contracts.BlockRules) { r.Materials[index(*r, "air")].Wettable = true }},
		{"fluid wettable", `material 2 ("water") is fluid and cannot be wettable`, func(r *contracts.BlockRules) { r.Materials[index(*r, "water")].Wettable = true }},
		{"bedrock wettable", `material 1 ("bedrock") is bedrock and cannot be wettable`, func(r *contracts.BlockRules) { r.Materials[index(*r, "bedrock")].Wettable = true }},
		{"chunkSize zero", "chunkSize is 0, the codec fixes it at 16", func(r *contracts.BlockRules) { r.Volume.ChunkSize = 0 }},
		{"chunkSize 8, which divides the size", "chunkSize is 8, the codec fixes it at 16", func(r *contracts.BlockRules) { r.Volume.ChunkSize = 8 }},
		{"size not divisible by chunkSize", "size 500x80x512 is not divisible by chunkSize 16", func(r *contracts.BlockRules) { r.Volume.Size.X = 500 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := islandRules(t)
			tc.mutate(&r)
			err := ValidateRules(r)
			if err == nil {
				t.Fatal("ValidateRules accepted a broken rule set")
			}
			if err.Error() != "blocks: "+tc.want {
				t.Fatalf("error %q, want %q", err, "blocks: "+tc.want)
			}
		})
	}
}

// The liquid rules of plan 5 (L1, I27, I28): a fluid has liquid, nothing else
// does, the spill head lies in [minDepthMm, 500], and every fluid sits in a
// volume of 0.5 m blocks. Rules may hold more than one fluid. The texts are
// pinned in blocks.test.ts too.
func TestValidateRulesLiquids(t *testing.T) {
	index := func(r contracts.BlockRules, slug string) int {
		for i, m := range r.Materials {
			if string(m.Slug) == slug {
				return i
			}
		}
		t.Fatalf("island has no %s material", slug)
		return -1
	}
	water := func(r *contracts.BlockRules) *contracts.BlockMaterial { return &r.Materials[index(*r, "water")] }
	for _, tc := range []struct {
		name   string
		want   string // the full message without "blocks: ", or "" for accepted
		mutate func(r *contracts.BlockRules)
	}{
		{"a fluid without liquid", `material 2 ("water") is fluid and has no liquid rules`, func(r *contracts.BlockRules) { water(r).Liquid = nil }},
		{"liquid on a ground material", `material 9 ("dirt") is ground and cannot have liquid rules`, func(r *contracts.BlockRules) {
			r.Materials[index(*r, "dirt")].Liquid = blockstestWaterLiquid()
		}},
		{"spillHeadMm below minDepthMm", `material 2 ("water"): liquid spillHeadMm 100 is below its minDepthMm 125`, func(r *contracts.BlockRules) { water(r).Liquid.SpillHeadMm = 100 }},
		{"spillHeadMm above the block edge", `material 2 ("water"): liquid spillHeadMm 501 is above the block edge of 500 mm`, func(r *contracts.BlockRules) {
			water(r).Liquid.SpillHeadMm = 501
		}},
		{"spillHeadMm at the block edge", "", func(r *contracts.BlockRules) { water(r).Liquid.SpillHeadMm = 500 }},
		{"spillHeadMm at minDepthMm", "", func(r *contracts.BlockRules) { water(r).Liquid.SpillHeadMm = 125 }},
		{"a fluid in 0.25 m blocks", `material 2 ("water") is fluid in a volume of blockMeters 0.25; liquids need blockMeters 0.5`, func(r *contracts.BlockRules) {
			r.Volume.BlockMeters = 0.25
		}},
		{"a second fluid", "", func(r *contracts.BlockRules) {
			m := &r.Materials[index(*r, "marsh")]
			m.Category, m.Diggable, m.Placeable, m.Wettable, m.DigMillis, m.Yields = contracts.BlockCategoryFluid, false, false, false, nil, nil
			m.Liquid = &contracts.LiquidRules{MinDepthMm: 250, SpillHeadMm: 250, LipLitersPerTick: 50, StepTicks: 10}
		}},
		{"no fluid at all", "want at least one fluid material, have 0", func(r *contracts.BlockRules) {
			m := water(r)
			m.Category, m.Liquid = contracts.BlockCategoryGround, nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := islandRules(t)
			water(&r).Liquid = blockstestWaterLiquid()
			tc.mutate(&r)
			err := ValidateRules(r)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if err == nil || err.Error() != "blocks: "+tc.want {
				t.Fatalf("error %v, want %q", err, "blocks: "+tc.want)
			}
		})
	}
}

// blockstestWaterLiquid is the island's water entry, spill head 125 since
// W2.2 (blockstest imports this package, so its WaterLiquid cannot be used
// here); TestWaterLiquidMatchesTheIsland keeps the two equal.
func blockstestWaterLiquid() *contracts.LiquidRules {
	return &contracts.LiquidRules{MinDepthMm: 125, SpillHeadMm: 125, LipLitersPerTick: 125, StepTicks: 5, Wets: true}
}

func TestWaterLiquidMatchesTheIsland(t *testing.T) {
	r := islandRules(t)
	for _, m := range r.Materials {
		if m.Slug == "water" {
			if m.Liquid == nil || *m.Liquid != *blockstestWaterLiquid() {
				t.Fatalf("island water liquid %+v", m.Liquid)
			}
			return
		}
	}
	t.Fatal("island has no water")
}

func TestVoxelRatio(t *testing.T) {
	r := islandRules(t)
	r.VoxelMeters = 0.3
	if err := ValidateRules(r); err == nil {
		t.Fatal("fractional voxel ratio accepted")
	}
}
