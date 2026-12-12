package world

import (
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func TestW4LocalWork(t *testing.T) {
	cost := func(size int) int64 {
		m, cat := fieldTestInputs(t)
		m.Blocks.Volume.Size.X = int64(size)
		m.Blocks.Volume.Size.Z = int64(size)
		sp := readWorldJSON[c.WorldManifest](t, "../../worlds/fieldlab/manifest.json").Vegetation.Species[0]
		sp.AllowedSoils = []c.BlockMaterialSlug{"dirt"}
		m.Vegetation.Species = []c.SpeciesProfile{sp}
		m.Vegetation.SeedLots = []c.SeedLot{{Species: sp.Slug, Support: blockPos(2, 1, 2), Count: 1}}
		cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: "flora.carrot", Footprint: c.GridFootprint{Width: 2, Depth: 2}})
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if y == 1 && x < 8 && z < 8 {
				return bt.Dirt
			}
			return bt.Air
		}, nil)
		k, err := NewKernel(s, []System{SoilSystem{}, VegetationSystem{}})
		if err != nil {
			t.Fatal(err)
		}
		cadence := (SoilSystem{}).Cadence(s)
		var sum int64
		for i := 1; i <= cadence*2; i++ {
			if _, err := k.Step(s); err != nil {
				t.Fatal(err)
			}
			n := s.LabPlantVisits()
			if (i%cadence == 0) != (n > 0) {
				t.Fatalf("unexpected %d visits at tick %d", n, i)
			}
			sum += n
		}
		return sum
	}
	localVisits, expandedVisits := cost(16), cost(32)
	if localVisits != expandedVisits {
		t.Fatal("map-wide growth work")
	}
}
