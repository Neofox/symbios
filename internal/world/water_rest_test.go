package world

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// waterSpec is the island's water liquid.
func waterSpec(t testing.TB, s *State) liquidSpec {
	t.Helper()
	for _, spec := range s.bundle.liquidSpecs {
		if spec.Slug == "water" {
			return spec
		}
	}
	t.Fatal("no water liquid")
	return liquidSpec{}
}

// TestIslandExportIsAtRest is G1's static half: the classifier finds no
// spread on the export, its 132 lips, and exactly the 132 exported falls, and
// every pool's level and every flowing body's spill level are its levelMm
// (survey §11.1).
func TestIslandExportIsAtRest(t *testing.T) {
	s := islandState(t)
	x, v := s.liquids.index, s.volume
	spec := waterSpec(t, s)
	sx, _, sz := v.Size()
	index := func(c Cell) int32 { return int32(c.X + sx*(c.Z+sz*c.Y)) }

	// Every air face-neighbour of every water cell, ascending.
	seen := map[int32]bool{}
	var open []Cell
	for i, ch := range x.chunks {
		if ch == nil {
			continue
		}
		o := chunkOrigin(v, i)
		for k, b := range ch.slots {
			if b == 0 {
				continue
			}
			c := Cell{o.X + k&15, o.Y + k>>8, o.Z + k>>4&15}
			for _, d := range faces {
				n := Cell{c.X + d.X, c.Y + d.Y, c.Z + d.Z}
				if v.Inside(n.X, n.Y, n.Z) && v.At(n.X, n.Y, n.Z) == air && !seen[index(n)] {
					seen[index(n)] = true
					open = append(open, n)
				}
			}
		}
	}
	slices.SortFunc(open, func(a, b Cell) int { return int(index(a) - index(b)) })

	kinds := map[frontierKind]int{}
	lips := map[bodySlot][]int32{}
	onWater := 0 // lips over the lower body's water: the trace has no length
	for _, c := range open {
		f := s.classify(c, spec)
		kinds[f.Kind]++
		if f.Kind == lip {
			lips[f.Body] = append(lips[f.Body], index(c))
			if f.Landing == c {
				onWater++
			}
		}
	}
	// 92 lips sit on the lower body's water, the lake's 6 over wb_river_11
	// among them; the other 40, the spring's 6 into the lake among them, fall.
	if onWater != 92 {
		t.Fatalf("%d lips sit on the lower body's water, want 92", onWater)
	}
	if kinds[spreads] != 0 || kinds[lip] != 132 || kinds[waitCreature] != 0 || kinds[waitDepth] != 0 || kinds[notFrontier] != len(open)-132 {
		t.Fatalf("over %d air cells: %d spread, %d lips, %d wait for a creature, %d for depth", len(open), kinds[spreads], kinds[lip], kinds[waitCreature], kinds[waitDepth])
	}

	base := blocks.BaseMm(v.Spec())
	falls := 0
	for _, b := range v.Water() {
		slot, _ := x.slotOf(b.ID)
		// Every fall has its own lip: each body's lips and falls are equal.
		n := map[contracts.WaterBodyID]int{
			"wb_brook_02": 2, "wb_brook_04": 2, "wb_brook_05": 4, "wb_creek_07": 6, "wb_creek_08": 4,
			"wb_creek_09": 6, "wb_creek_10": 6, "wb_creek_14": 4, "wb_creek_15": 4, "wb_creek_16": 4,
			"wb_inlet_07": 2, "wb_lake": 6, "wb_pond": 4, "wb_rill_a_02": 4, "wb_rill_a_03": 4,
			"wb_rill_a_04": 4, "wb_rill_b_02": 4, "wb_rill_b_03": 4, "wb_rill_b_04": 2, "wb_rill_c_02": 2,
			"wb_rill_c_04": 2, "wb_rill_d_02": 2, "wb_rill_d_03": 2, "wb_rill_w_02": 2, "wb_rill_w_03": 2,
			"wb_rim_16": 2, "wb_rim_18": 2, "wb_rim_19": 2, "wb_river_02": 6, "wb_river_04": 4,
			"wb_river_05": 4, "wb_river_07": 6, "wb_river_08": 4, "wb_river_11": 6, "wb_river_16": 6,
			"wb_sea": 0, "wb_sump_13": 2,
		}[b.ID]
		want := [2]int{n, n} // lips, falls
		// NewState derived the same lips with the classifier.
		if got := x.lips(slot); len(got) != want[0] || !slices.Equal(got, lips[slot]) {
			t.Fatalf("%s: lips %v, the classifier finds %v, want %d", b.ID, got, lips[slot], want[0])
		}
		got := s.fallsOf(slot)
		if len(got) != want[1] || !slices.Equal(got, b.Falls) {
			t.Fatalf("%s: falls %v, exported %v", b.ID, got, b.Falls)
		}
		falls += len(got)
		if b.Kind == contracts.WaterBodyKindPool {
			if level := blocks.LevelOf(base, x.layers(slot), *b.VolumeLiters); level != b.LevelMm {
				t.Fatalf("%s: LevelOf gives %d, exported %d", b.ID, level, b.LevelMm)
			}
		}
		spill, ok := s.spillLevel(slot)
		if ok != (len(b.Falls) > 0) || (ok && spill != b.LevelMm) {
			t.Fatalf("%s: spill level %d (%v), level %d", b.ID, spill, ok, b.LevelMm)
		}
	}
	if falls != 132 || len(v.Water()) != 37 {
		t.Fatalf("%d falls over %d bodies, want 132 over 37", falls, len(v.Water()))
	}
}

// TestLipLandsOnTheLowerBody pins one spring lip's trace: from the air cell
// (262, 31, 116) beside the spring's fall cell (262, 31, 115), the trace
// falls to the air cell over wb_lake's water. The lake's own lips sit on
// wb_river_11's water, so their traces have no length.
func TestLipLandsOnTheLowerBody(t *testing.T) {
	s := islandState(t)
	x := s.liquids.index
	spring, _ := x.slotOf("wb_river_16")
	lake, _ := x.slotOf("wb_lake")
	f := s.classify(Cell{262, 31, 116}, waterSpec(t, s))
	if f.Kind != lip || f.Body != spring || f.Target != lake || f.Landing != (Cell{262, 28, 116}) {
		t.Fatalf("%+v", f)
	}
}
