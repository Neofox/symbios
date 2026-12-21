package world

import (
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// The watchtower ruin (plan 6) stands on the stamped island at anchor
// (148, 44, 114): its walls ring x, z 149–156 × 115–122 and enclose a floor
// of layer 43 in columns x 150–155, z 116–121. The east wall's doorway, x 156,
// z 118–119, layers 44–47, under a lintel, opens onto ground of layer 43 that
// falls to 37 by x 160. Seen column by column, the lintel closes the ring.
var (
	towerFloor   = blockBox{min: Cell{150, 44, 116}, max: Cell{155, 44, 121}}
	towerRing    = blockBox{min: Cell{149, 0, 115}, max: Cell{156, 79, 122}}
	towerDoorway = blockBox{min: Cell{156, 44, 118}, max: Cell{156, 47, 119}}
)

// towerFlooded is the installed island with a pool depthMm deep over every
// open cell of the tower's floor layer, not at rest: its east edge meets the
// doorway's air. With closed, cut stone fills the doorway.
func towerFlooded(t *testing.T, depthMm int64, closed bool) (*State, c.WaterBodyID) {
	t.Helper()
	m, island := bt.Island(t)
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	_, entities := loadIsland(t)
	v, err := blocks.NewVolume(island, m.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	var floor []Cell
	towerFloor.each(func(p Cell) {
		if v.At(p.X, p.Y, p.Z) == air {
			floor = append(floor, p)
		}
	})
	towerDoorway.each(func(p Cell) {
		if v.At(p.X, p.Y, p.Z) != air {
			t.Fatalf("the doorway is not open at %v", p)
		}
	})
	if len(floor) < 30 {
		t.Fatalf("the tower floor has %d open cells", len(floor))
	}
	stone := uint16(slices.IndexFunc(m.Blocks.Materials, func(mat c.BlockMaterial) bool { return mat.Slug == "cut_stone" }))
	fill := func(x, y, z int) uint16 {
		p := Cell{x, y, z}
		switch {
		case slices.Contains(floor, p):
			return bt.Water
		case closed && towerDoorway.contains(p):
			return stone
		}
		return v.At(x, y, z)
	}
	contact := bt.ContactWet(m.Blocks, fill)
	wet := func(x, y, z int) bool { return v.Wet(x, y, z) || contact(x, y, z) }
	counts := make([]int32, towerFloor.min.Y+1)
	counts[towerFloor.min.Y] = int32(len(floor))
	base := blocks.BaseMm(m.Blocks.Volume)
	level := base + int64(towerFloor.min.Y)*500 + depthMm
	liters := blocks.LitersAt(base, counts, level)
	const id c.WaterBodyID = "wb_tower"
	// The anchor is the region's smallest cell: x first, then z, then y.
	body := c.WaterBody{ID: id, Kind: c.WaterBodyKindPool, Anchor: posOf(floor[0]), LevelMm: level, VolumeLiters: &liters, Falls: []c.WaterFall{}}
	w := bt.World(m.Blocks, fill, wet, append(island.Water, body))
	w.WorldID, w.Props, w.Plants, w.ScatterSeed = island.WorldID, island.Props, island.Plants, island.ScatterSeed
	bt.Reseal(&w)
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, entities)
	if err != nil {
		t.Fatal(err)
	}
	return s, id
}

// towerWater counts the water cells on the tower's floor and those east of
// the doorway, outside the ring.
func towerWater(s *State) (floor, east int) {
	v := s.volume
	for z := towerRing.min.Z - 12; z <= towerRing.max.Z+12; z++ {
		for x := towerRing.min.X - 12; x <= towerRing.max.X+12; x++ {
			for y := 30; y <= 60; y++ {
				if v.Category(v.At(x, y, z)) != c.BlockCategoryFluid {
					continue
				}
				if towerFloor.contains(Cell{x, y, z}) {
					floor++
				} else if x > towerRing.max.X {
					east++
				}
			}
		}
	}
	return floor, east
}

// towerLevel is the tower pool's level, or 0 once the body is gone.
func towerLevel(s *State, id c.WaterBodyID) int64 {
	for _, b := range s.volume.Water() {
		if b.ID == id {
			return b.LevelMm
		}
	}
	return 0
}

// TestWatchtowerFloorDrains (plan 6, Task 8 ruling 3) measures the trap
// screen's report of the tower's floor on the stamped island: water standing
// on it leaves through the east doorway under the lintel instead of ponding.
// A 250 mm pool starts on the floor and a liquid input pours on it, 10 mm per
// water step over the floor's columns, for 600 water steps (five minutes,
// about 50 m³). The floor's water never rises above where it started and runs
// out east of the tower. With the doorway filled, the same input ponds: the
// level rises until it overtops the lowest wall.
//
// The injected pool is water at the opening, so it is not a land sheet
// (liquids law 10) and keeps the island's 125 mm spill head: it ends 125 mm
// above the doorway's floor. That depth is this test's own. Rain on the real,
// dry floor is TestWatchtowerFloorRainDrains.
func TestWatchtowerFloorDrains(t *testing.T) {
	const depthMm = 250
	area := ColumnArea{X0: towerFloor.min.X, Z0: towerFloor.min.Z, X1: towerFloor.max.X, Z1: towerFloor.max.Z}
	for _, closed := range []bool{false, true} {
		s, id := towerFlooded(t, depthMm, closed)
		start := towerLevel(s, id)
		if err := s.SetLiquidInputs([]LiquidInput{{ID: "tower_rain", Material: "water", Area: area, MmPerStep: 10}}); err != nil {
			t.Fatal(err)
		}
		peak := start
		for range 600 {
			stepToWater(t, s)
			peak = max(peak, towerLevel(s, id))
		}
		floor, east := towerWater(s)
		in := s.liquids.runs[0].ledger.InputIn
		t.Logf("doorway closed %t: %d L of rain; the floor's level %d mm at the start, %d mm at its highest, %d mm at the end; %d floor cells and %d cells east of the tower hold water",
			closed, in, start, peak, towerLevel(s, id), floor, east)
		if !closed && (peak > start || east == 0) {
			t.Fatalf("the open tower ponds: level %d mm, start %d mm, %d water cells east of it", peak, start, east)
		}
		if closed && peak <= start {
			t.Fatalf("the closed tower drains: level %d mm, start %d mm", peak, start)
		}
	}
}

// towerRainState is the installed island, or with closed the same island with
// cut stone filling the tower's doorway. Either way the floor's cells are air
// at the opening, so rain that gathers there forms land sheets (law 10).
func towerRainState(t *testing.T, closed bool) *State {
	t.Helper()
	if !closed {
		return islandState(t)
	}
	m, island := bt.Island(t)
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	_, entities := loadIsland(t)
	v, err := blocks.NewVolume(island, m.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	stone := uint16(slices.IndexFunc(m.Blocks.Materials, func(mat c.BlockMaterial) bool { return mat.Slug == "cut_stone" }))
	fill := func(x, y, z int) uint16 {
		if towerDoorway.contains(Cell{x, y, z}) {
			return stone
		}
		return v.At(x, y, z)
	}
	contact := bt.ContactWet(m.Blocks, fill)
	wet := func(x, y, z int) bool { return v.Wet(x, y, z) || contact(x, y, z) }
	w := bt.World(m.Blocks, fill, wet, island.Water)
	w.WorldID, w.Props, w.Plants, w.ScatterSeed = island.WorldID, island.Props, island.Plants, island.ScatterSeed
	bt.Reseal(&w)
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, entities)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// towerBeds are the tower floor's beds as the island gate counts them
// (cmd/worldlab newIslandGround): each floor column's highest solid block,
// where it is the column's highest non-air block.
func towerBeds(s *State) []Cell {
	v := s.volume
	_, h, _ := v.Size()
	var out []Cell
	towerFloor.each(func(p Cell) {
		top, solid := -1, -1
		for y := h - 1; y >= 0 && solid < 0; y-- {
			cat := v.Category(v.At(p.X, y, p.Z))
			if cat == c.BlockCategoryAir {
				continue
			}
			if top < 0 {
				top = y
			}
			if cat != c.BlockCategoryFluid {
				solid = y
			}
		}
		if solid >= 0 && solid == top {
			out = append(out, Cell{p.X, solid, p.Z})
		}
	})
	return out
}

// towerExposure is the deepest and the mean standing water over the beds,
// by the kernel's exposure depth (the measure the island gate floods a bed
// by), and the number of beds without a field sample.
func towerExposure(s *State, beds []Cell) (deepest, mean int64, missing int) {
	sum := int64(0)
	for _, b := range beds {
		f, ok := s.FieldAt(b)
		if !ok {
			missing++
			continue
		}
		d := f.ExposureDepthMM()
		deepest, sum = max(deepest, d), sum+d
	}
	return deepest, sum / int64(len(beds)), missing
}

// TestWatchtowerFloorRainDrains (plan 6, Task 8 review) rains on the tower's
// dry floor on the installed island, as the island gate's weather does. The
// gate floods a counted bed at 125 mm of exposure depth
// (cmd/worldlab islandFloodMM), and the tower's floor columns are counted
// beds. Rain is held at the weather law's ceiling, 44 mm an hour, over the
// northwest region for four and a half hours (198 mm), the region held at
// 12 °C because the island opens in winter and the rain would fall as snow.
// Then it stops for an hour. Every half hour each floor bed is read:
//   - open, the floor never stands at 125 mm, during the rain or after it;
//   - with the doorway closed, the same rain stands at 125 mm or more on the
//     floor by the time it stops, so the open floor's result is the doorway's
//     doing and not too little rain.
func TestWatchtowerFloorRainDrains(t *testing.T) {
	const floodMM = 125 // cmd/worldlab islandFloodMM
	const halfHour = 18000
	for _, closed := range []bool{false, true} {
		s := towerRainState(t, closed)
		beds := towerBeds(s)
		if len(beds) != 36 {
			t.Fatalf("closed %t: the floor has %d counted beds, want 36", closed, len(beds))
		}
		step := scheduledSteps(t, s, RainSystem{}, SoilSystem{}, LiquidSystem{})
		holdRain(s, [4]int{44})
		s.weather.Regions[0].TemperatureDeciC = 120
		var deepest int64
		for k := range 11 {
			if k == 9 {
				if closed {
					break
				}
				holdRain(s, [4]int{})
			}
			for range halfHour {
				step()
			}
			d, mean, missing := towerExposure(s, beds)
			deepest = d
			t.Logf("doorway closed %t, tick %d: %d mm of rain so far; floor exposure %d mm deepest, %d mm mean; %d beds without a sample",
				closed, s.Tick, s.fields.RainMM[0], d, mean, missing)
			if missing != 0 {
				t.Fatalf("%d floor beds have no field sample", missing)
			}
			if !closed && d >= floodMM {
				t.Fatalf("the open tower's floor stands %d mm deep at tick %d", d, s.Tick)
			}
		}
		if s.fields.RainMM[0] < floodMM*3/2 {
			t.Fatalf("only %d mm of rain fell", s.fields.RainMM[0])
		}
		if closed && deepest < floodMM {
			t.Fatalf("the closed tower's floor stands only %d mm deep when the rain stops", deepest)
		}
	}
}
