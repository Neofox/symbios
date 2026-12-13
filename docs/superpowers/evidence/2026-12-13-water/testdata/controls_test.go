package world

import (
	"fmt"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// Four cells = 1 m² at y = 2 m, opening depth 475 mm.
// The only outlet is a one-metre drop to an initially dry stone plain.
// No weather, infiltration or evaporation. Count threshold crossings on
// both levels without assuming anything is planted there.
func TestSpillShelf(t *testing.T) {
	for _, pair := range [][2]int64{{125, 375}, {100, 375}, {125, 250}, {125, 125}, {100, 125}, {100, 100}} {
		for _, open := range []bool{false, true} {
			m, cat := flatInputs(16)
			l := m.Blocks.Materials[bt.Water].Liquid
			l.MinDepthMm, l.SpillHeadMm = pair[0], pair[1]
			cells := map[Cell]uint16{}
			for x := 5; x <= 10; x++ {
				for z := 7; z <= 9; z++ {
					if open && x == 10 && z == 8 {
						continue
					}
					for y := 2; y <= 4; y++ {
						cells[Cell{x, y, z}] = bt.Stone
					}
				}
			}
			for x := 6; x <= 9; x++ {
				cells[Cell{x, 4, 8}] = bt.Water
			}
			start := pool("wb_shelf", Cell{6, 4, 8}, nil, []int32{0, 0, 0, 0, 4}, 2475)
			s := liquidTestState(t, m, cat, liquidFill(cells), []c.WaterBody{start})
			for range 32 {
				stepToWater(t, s)
				requireLedger(t, s, 475)
			}
			noBlocksChanged(t, stepToWater(t, s))
			requireRestores(t, s, "settled shelf")
			source := bodyOf(t, s, "wb_shelf")
			kept := int64(475)
			if open {
				kept = pair[1]
			}
			if *source.VolumeLiters != kept || source.LevelMm != 2000+kept {
				t.Fatalf("shelf %+v expected %d L", source, kept)
			}
			wet, exposed := 0, 0
			for x := range 16 {
				for z := range 16 {
					if s.at(Cell{x, 2, z}) == bt.Water {
						wet++
						v, ok := s.FieldAt(Cell{x, 1, z})
						if !ok {
							t.Fatal("missing lower bed")
						}
						if v.ExposureDepthMM() >= 125 {
							exposed++
						}
					}
				}
			}
			t.Logf("min %d head %d open %t shelf %d mm downhill %d L in %d cells (%d at least 125 mm)", pair[0], pair[1], open, kept, 475-kept, wet, exposed)
		}
	}
}

// A change to global water parameters changes pre-existing pools too.
// Measure with the same 600 ticks of liquid-only forcing as the island's
// authored equilibrium check.
func TestSpillOpening(t *testing.T) {
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	_, entities := loadIsland(t)
	for _, pair := range [][2]int64{{125, 375}, {100, 375}, {125, 250}, {125, 125}, {100, 125}, {100, 100}} {
		m, w := bt.Island(t)
		l := m.Blocks.Materials[bt.Water].Liquid
		l.MinDepthMm, l.SpillHeadMm = pair[0], pair[1]
		b, err := NewBundle(m, cat, w, testBundleID)
		if err != nil {
			t.Fatal(err)
		}
		s, err := NewState(b, entities)
		if err != nil {
			t.Fatal(err)
		}
		initial := finiteLiters(s)
		n := 0
		for range 600 {
			out := stepLiquids(t, s)
			n += len(out.Events)
			requireLedger(t, s, initial)
		}
		t.Logf("min %d head %d initial %d L remaining %d L lake %d mm events %d", pair[0], pair[1], initial, finiteLiters(s), bodyOf(t, s, "wb_lake").LevelMm, n)
	}
}

// A full 2 m × 2 m patch meets sea at y=375 mm along its west side.
// Hold root-zone fill and soil parameters fixed. Vary only initial reserve
// or close the boundary. Advance the groundwater operator alone.
func TestAquiferBank(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start int64
		open  bool
	}{
		{"closed", 900, false}, {"open", 900, true}, {"empty", 0, true}, {"full", 1000, true},
	} {
		m, cat := fieldTestInputs(t)
		m.Soil.GroundwaterInitialFillPermille = tc.start
		m.Soil.Profiles[0].InitialFillPermille = 1000
		m.Soil.Profiles[0].DrainageMmPerHour = 8
		var sea []c.WaterBody
		if tc.open {
			sea = []c.WaterBody{{Kind: c.WaterBodyKindSea, ID: "wb_sea", Anchor: posOf(Cell{0, 0, 1}), LevelMm: 375, Falls: []c.WaterFall{}}}
		}
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if y != 0 || z < 1 || z > 4 || x > 4 {
				return air
			}
			if x > 0 {
				return bt.Dirt
			}
			if tc.open {
				return bt.Water
			}
			return air
		}, sea)
		for range 144 {
			s.exchangeGroundwater(300000)
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		}
		b := s.WaterBudget()
		if b.ResidualML != 0 || b.ResidualUL != 0 || b.NutrientResidual != 0 {
			t.Fatal(b)
		}
		t.Logf("%s soil=%d groundwater=%d recharge=%d seep=%d capillary=%d sea=%d head=%d", tc.name, b.SoilML, b.GroundwaterML, b.DrainageML, b.SeepageML, b.CapillaryRiseML, b.GroundwaterToSeaML, s.headMM(Cell{1, 0, 1}))
	}
}

// Upper bound on export through the opening island geometry. Give every
// permeable coastal patch its full head, even if no neighbour can recharge it.
func TestAquiferCoast(t *testing.T) {
	measureCoast(t, islandState(t))
}

func measureCoast(t *testing.T, s *State) {
	x := s.liquids.index
	sea, ok := x.slotOf("wb_sea")
	if !ok {
		t.Fatal("missing sea")
	}
	var coast, open int
	var limit int64
	for _, p := range s.fields.Patches {
		if !bordersSea(x, p, sea) {
			continue
		}
		coast++
		rate := min(1000, p.ground.baseMM+1000-x.levelOf(sea))
		if rate > 0 {
			open++
			limit += rate
		}
	}
	t.Logf("patches=%d coastal=%d possible=%d ceiling=%d mL per hour", len(s.fields.Patches), coast, open, limit)
}

// Hold temperature and light constant over a 12 h island day.
func TestRootDemandControls(t *testing.T) {
	m := readWorldJSON[c.WorldManifest](t, "../../worlds/island/manifest.json")
	day := int64(m.Clock.DayLengthMillis)
	request := func(st *c.StageProfile, light int64) int64 {
		var total, carry int64
		for range day / 300000 {
			total += rootDemand(st.WaterMlPerDay, rootActivity(220, light), 300000, day, &carry)
		}
		return total
	}
	pine := islandBundle(t).species["flora.pine"].stages
	for _, stage := range []c.GrowthStage{"sprout", "young", "mature", "fruiting"} {
		st := pine[stage]
		fmt.Printf("stage=%s height=%d radius=%d shade=%d fullML=%d halfML=%d darkML=%d\n", stage, st.Height, st.CanopyRadius, st.ShadePermille, request(st, 1000), request(st, 150), request(st, 0))
	}
	// A shorter receiver two cells from a crown and no second shade source.
	for _, stage := range []c.GrowthStage{"young", "mature"} {
		s := canopyWorld(t, pine[stage].ShadePermille)
		sp := s.bundle.species[s.plants.Records[0].Species]
		sp.stages["young"].ShadePermille = 0
		sp.stages["mature"].CanopyRadius = pine[stage].CanopyRadius
		s.plants.space = nil
		for _, sky := range []int64{500, 1000} {
			light := s.shadedLight(Cell{1, 1, 1}, 1, "ent_aaa", sky)
			fmt.Printf("neighbour=%s sky=%d light=%d pineRateML=%d\n", stage, sky, light, request(pine["sprout"], light))
		}
	}
	// One or two compact test stems use a pine's rate on 25 L of shared soil capacity.
	for _, count := range []int{1, 2} {
		for _, fill := range []int64{40, 500} {
			s := rootWorld(t, fill, 50, []c.EntityID{"ent_aaa", "ent_bbb"}[:count]...)
			s.bundle.species[s.plants.Records[0].Species].stages["sprout"].WaterMlPerDay = pine["sprout"].WaterMlPerDay
			if err := s.allocateRoots(int64(s.Clock.DayLengthMillis)); err != nil {
				t.Fatal(err)
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
			fmt.Printf("stems=%d fill=%d uptakeML=%d\n", count, fill, s.WaterBudget().UptakeML)
		}
	}
}
