package blocks

import (
	"testing"

	"symbios/generated/go/contracts"
)

// layers builds dense per-layer counts from layer: count pairs.
func layers(pairs map[int]int32) []int32 {
	top := 0
	for y := range pairs {
		top = max(top, y)
	}
	counts := make([]int32, top+1)
	for y, n := range pairs {
		counts[y] = n
	}
	return counts
}

// The plan 5 pinned values (plan-context "Units and formulas"), on the
// island's base of -8000 mm unless the row says otherwise.
var lake = map[int]int32{25: 896, 26: 2608, 27: 3332}
var dugLake = map[int]int32{25: 896, 26: 2609, 27: 3332}

func TestLevelOfPinnedValues(t *testing.T) {
	for _, tc := range []struct {
		name   string
		base   int64
		counts map[int]int32
		liters int64
		want   int64
	}{
		{"lake at rest", -8000, lake, 750375, 5875},
		{"lake after G2's dig", -8000, dugLake, 750375, 5875},
		{"pond, bank dug (G3)", -8000, map[int]int32{16: 73}, 6750, 370},
		{"pond, bed dug (G3)", -8000, map[int]int32{15: 1, 16: 72}, 6750, 368},
		{"wb_river_13 with a pit (W5)", -8000, map[int]int32{26: 1, 27: 1, 28: 108}, 10125, 6366},
		{"workWorld pool, 1 cell", 0, map[int]int32{2: 1}, 100, 1400},
		{"workWorld pool, 2 cells", 0, map[int]int32{2: 2}, 100, 1200},
		{"workWorld pool, 3 cells", 0, map[int]int32{2: 3}, 100, 1133},
		{"workWorld pool, 4 cells", 0, map[int]int32{2: 4}, 100, 1100},
		{"slurryWorld wb_low, 16 cells", 0, map[int]int32{2: 16}, 1200, 1300},
		{"slurryWorld wb_low, 17 cells", 0, map[int]int32{2: 17}, 1200, 1282},
		{"slurryWorld wb_low, 18 cells", 0, map[int]int32{2: 18}, 1200, 1267},
		{"slurryWorld wb_low, 19 cells", 0, map[int]int32{2: 19}, 1200, 1253},
		{"slurryWorld wb_low, 20 cells", 0, map[int]int32{2: 20}, 1200, 1240},
		// No litres: the lowest layer's bottom.
		{"empty", -8000, map[int]int32{3: 4, 4: 4}, 0, -6500},
		// A full layer gives its top, not the bottom of the next layer with cells.
		{"full layer", 0, map[int]int32{2: 4, 5: 4}, 500, 1500},
		// Overfilled: above the highest layer's top.
		{"overfilled", 0, map[int]int32{2: 1}, 200, 1800},
	} {
		if got := LevelOf(tc.base, layers(tc.counts), tc.liters); got != tc.want {
			t.Errorf("%s: LevelOf = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestLitersAtPinnedValues(t *testing.T) {
	for _, tc := range []struct {
		name   string
		base   int64
		counts map[int]int32
		level  int64
		want   int64
	}{
		{"lake at rest", -8000, lake, 5875, 750375},
		{"lake at 5375", -8000, lake, 5375, 356500},
		{"lake after G2's dig, at 5375", -8000, dugLake, 5375, 356594},
		{"below every layer", 0, map[int]int32{2: 4}, 900, 0},
		{"overfilled", 0, map[int]int32{2: 1}, 1800, 200},
		{"a full lower layer, the rest above", 0, map[int]int32{2: 4, 3: 2}, 1700, 600},
	} {
		if got := LitersAt(tc.base, layers(tc.counts), tc.level); got != tc.want {
			t.Errorf("%s: LitersAt = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestLiquidGeometry(t *testing.T) {
	if LayerMm != 500 || BlockLiters != 125 {
		t.Fatalf("LayerMm %d, BlockLiters %d", LayerMm, BlockLiters)
	}
	for _, tc := range []struct {
		y    float64
		want int64
	}{{-8, -8000}, {-4, -4000}, {0, 0}, {0.0625, 63}, {-0.0005, 0}, {-0.0015, -1}} {
		if got := BaseMm(contracts.BlockVolumeSpec{Origin: contracts.Vec3{Y: tc.y}}); got != tc.want {
			t.Errorf("BaseMm(origin y %v) = %d, want %d", tc.y, got, tc.want)
		}
	}
}
