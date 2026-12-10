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
// spread on the export, its 49 lips, and exactly the 47 exported falls, and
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
	// river_02's 12 lips over the sea, river_03's 10 over river_02 and
	// river_13's 5 over the lake's y27; the lake's 9 and the spring's 13 fall.
	if onWater != 27 {
		t.Fatalf("%d lips sit on the lower body's water, want 27", onWater)
	}
	if kinds[spreads] != 0 || kinds[lip] != 49 || kinds[waitCreature] != 0 || kinds[waitDepth] != 0 || kinds[notFrontier] != len(open)-49 {
		t.Fatalf("over %d air cells: %d spread, %d lips, %d wait for a creature, %d for depth", len(open), kinds[spreads], kinds[lip], kinds[waitCreature], kinds[waitDepth])
	}

	base := blocks.BaseMm(v.Spec())
	falls := 0
	for _, b := range v.Water() {
		slot, _ := x.slotOf(b.ID)
		want := map[contracts.WaterBodyID][2]int{ // lips, falls
			"wb_lake": {9, 8}, "wb_pond": {0, 0}, "wb_river_02": {12, 11}, "wb_river_03": {10, 10},
			"wb_river_13": {5, 5}, "wb_river_16": {13, 13}, "wb_sea": {0, 0},
		}[b.ID]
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
	if falls != 47 {
		t.Fatalf("%d falls, want 47", falls)
	}
}

// TestLipLandsOnTheLowerBody pins one lake lip's trace: from the air cell
// (420, 27, 202) beside the lake's fall cell (419, 27, 202), the trace falls
// to the air cell over wb_river_03's water.
func TestLipLandsOnTheLowerBody(t *testing.T) {
	s := islandState(t)
	x := s.liquids.index
	lake, _ := x.slotOf("wb_lake")
	river, _ := x.slotOf("wb_river_03")
	f := s.classify(Cell{420, 27, 202}, waterSpec(t, s))
	if f.Kind != lip || f.Body != lake || f.Target != river || f.Landing != (Cell{420, 19, 202}) {
		t.Fatalf("%+v", f)
	}
}
