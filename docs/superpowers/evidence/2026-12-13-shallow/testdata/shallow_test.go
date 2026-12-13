package world

import (
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func TestShallowFlux(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		litres, fill, rate        int64
		roof, shore               bool
		humidity                  int
		absorb, evaporate, change int64
	}{
		{"dry", 25, 0, 20, false, false, 0, 5000, 600, 400},
		{"dry-shore", 25, 0, 20, false, true, 0, 5000, 600, 400},
		{"dry-covered", 25, 0, 20, true, false, 0, 5000, 50, 950},
		{"dry-4mm", 1, 0, 20, false, false, 0, 1000, 0, 0},
		{"dry-4mm-impermeable", 1, 0, 0, false, false, 0, 0, 600, 400},
		{"full-4mm", 1, 1000, 20, false, false, 0, 0, 600, 400},
		{"full", 25, 1000, 20, false, false, 0, 0, 600, 400},
		{"full-shore", 25, 1000, 20, false, true, 0, 0, 600, 400},
		{"full-humid", 25, 1000, 20, false, false, 1000, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat := fieldTestInputs(t)
			m.Soil.GroundwaterInitialFillPermille = 0
			m.Soil.Profiles[0].InitialFillPermille = tc.fill
			m.Soil.Profiles[0].InfiltrationMmPerHour = tc.rate
			m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
			s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
				if z == 1 && x == 1 {
					switch y {
					case 1:
						return bt.Dirt
					case 2:
						return bt.Water
					case 4:
						if tc.roof {
							return bt.Plank
						}
					}
				}
				if z == 1 && x == 2 && y == 1 && tc.shore {
					return bt.Dirt
				}
				return air
			}, []contracts.WaterBody{pool("wb_test", Cell{1, 2, 1}, nil, []int32{0, 0, 1}, 1000+4*tc.litres)})
			s.Tick = 432000
			s.weather.Regions[0].HumidityPermille = tc.humidity
			s.weather.Regions[0].TemperatureDeciC = 300
			s.weather.Regions[0].CloudPermille = 0
			bed := Cell{1, 1, 1}
			terrainPatch(t, s, bed).Zones[0].TempDeciC = 300
			v, _ := s.FieldAt(bed)
			requireSoilStep(t, s.exchangeSoil(millisPerHour))
			stepWaterWith(t, s, LiquidSystem{})
			b := s.WaterBudget()
			t.Logf("depth_mm=%d capacity=%d mL absorbed=%d evapOpen=%d evapSoil=%d remainingPool=%d change=%d residual=%d", v.DepthMM, v.CapacityML, b.InfiltrationML, b.OpenEvaporationML, b.SoilEvaporationML, b.FiniteML, b.FilmML, b.ResidualML)
			if b.InfiltrationML != tc.absorb || b.OpenEvaporationML != tc.evaporate || b.FilmML != tc.change || b.ResidualML != 0 || (!tc.shore && b.SoilEvaporationML != 0) {
				t.Error("unexpected transfer")
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestShallowFluxHead(t *testing.T) {
	for _, tc := range []struct{ soil, reserve, absorb, drain int64 }{
		{500, 250, 5000, 1833},
		{1000, 250, 1833, 2000},
		{1000, 900, 0, 0},
		{1000, 1000, 0, 0},
	} {
		m, cat := fieldTestInputs(t)
		m.Soil.GroundwaterInitialFillPermille = tc.reserve
		m.Soil.Profiles[0].InitialFillPermille = tc.soil
		m.Soil.Profiles[0].InfiltrationMmPerHour = 20
		m.Soil.Profiles[0].DrainageMmPerHour = 8
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if z == 1 && x == 1 {
				switch y {
				case 1:
					return bt.Dirt
				case 2:
					return bt.Water
				}
			}
			return air
		}, []contracts.WaterBody{pool("wb_test", Cell{1, 2, 1}, nil, []int32{0, 0, 1}, 1100)})
		s.weather.Regions[0].HumidityPermille = 1000
		bed := Cell{1, 1, 1}
		startHead := s.headMM(bed) - s.liquids.index.bottom(2)
		for range 12 {
			requireSoilStep(t, s.exchangeSoil(300000))
			fieldWaterStep(t, s, LiquidSystem{})
		}
		b := s.WaterBudget()
		t.Logf("soil=%d reserve=%d head_mm=%d absorbed=%d drained=%d evap=%d seep=%d finite=%d film=%d residual=%d", tc.soil, tc.reserve, startHead, b.InfiltrationML, b.DrainageML, b.OpenEvaporationML, b.SeepageML, b.FiniteML, b.FilmML, b.ResidualML)
		if b.InfiltrationML != tc.absorb || b.DrainageML != tc.drain || b.ResidualML != 0 {
			t.Error("unexpected transfer")
		}
	}
}

// Isolated 1 m² open or enclosed 125 L patch under identical weather.
// Each soil call exchanges one hour, followed by the liquid writer only.
func TestShelfRecession(t *testing.T) {
	for _, open := range []bool{false, true} {
		m, cat := fieldTestInputs(t)
		m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
		cells := map[Cell]uint16{}
		for x := 4; x <= 11; x++ {
			for z := 7; z <= 9; z++ {
				for y := 2; y <= 4; y++ {
					cells[Cell{x, y, z}] = bt.Stone
				}
			}
		}
		for x := 6; x <= 9; x++ {
			cells[Cell{x, 4, 8}] = bt.Water
		}
		if open {
			for y := 2; y <= 4; y++ {
				cells[Cell{10, y, 8}] = air
			}
		}
		start := pool("wb_shelf", Cell{6, 4, 8}, nil, []int32{0, 0, 0, 0, 4}, 2125)
		s := liquidTestState(t, m, cat, liquidFill(cells), []contracts.WaterBody{start})
		for i := range s.weather.Regions {
			s.weather.Regions[i].HumidityPermille = 0
			s.weather.Regions[i].TemperatureDeciC = 300
			s.weather.Regions[i].CloudPermille = 0
		}
		for h := 1; h <= 160; h++ {
			requireSoilStep(t, s.exchangeSoil(millisPerHour))
			fieldWaterStep(t, s, LiquidSystem{})
			b := s.WaterBudget()
			if b.ResidualML != 0 || b.ResidualUL != 0 {
				t.Fatalf("exchange %d, residual %d mL, %d µL", h, b.ResidualML, b.ResidualUL)
			}
			if h == 1 || h == 100 || h == 155 || h == 156 || h == 157 || h == 160 {
				want := max(int64(0), 125000-int64(h)*800)
				if b.FiniteML+b.FilmML != want {
					t.Fatalf("exchange %d kept %d mL, want %d", h, b.FiniteML+b.FilmML, want)
				}
				t.Logf("open=%t hour=%d finite=%d film=%d ev=%d+%d residual=%d", open, h, b.FiniteML, b.FilmML, b.OpenEvaporationML, b.FilmEvaporationML, b.ResidualML)
			}
		}
		requireRestores(t, s, "dry")
	}
}

// A 1 m² shelf on a stone plain. Dig only after opening the identical
// pool. Count all three elevations, including downstream cells.
func TestShelfNotch(t *testing.T) {
	for _, litres := range []int64{125, 375, 475} {
		for _, rim := range []string{"closed", "open", "cut"} {
			m, cat := flatInputs(16)
			cells := map[Cell]uint16{}
			stone := blockBox{min: Cell{5, 2, 7}, max: Cell{10, 4, 9}}
			stone.each(func(c Cell) { cells[c] = bt.Stone })
			for x := 6; x <= 9; x++ {
				cells[Cell{x, 4, 8}] = bt.Water
			}
			start := pool("wb_shelf", Cell{6, 4, 8}, nil, []int32{0, 0, 0, 0, 4}, 2000+litres)
			s := liquidTestState(t, m, cat, liquidFill(cells), []contracts.WaterBody{start})
			if rim != "closed" {
				for y := 4; y >= 2; y-- {
					s.editCell(Cell{10, y, 8}, air)
				}
			}
			if rim == "cut" {
				s.editCell(Cell{9, 3, 8}, air)
			}
			for range 32 {
				stepToWater(t, s)
				requireLedger(t, s, litres)
			}
			noBlocksChanged(t, stepToWater(t, s))
			requireRestores(t, s, "after outlet edit")
			var wet [5]int
			for z := range 16 {
				for x := range 16 {
					for y := 4; y >= 1; y-- {
						if !s.solid(s.at(Cell{x, y, z})) {
							continue
						}
						f, ok := s.FieldAt(Cell{x, y, z})
						if !ok {
							t.Fatal("missing bed", x, y, z)
						}
						if f.ExposureDepthMM() >= 125 {
							wet[y]++
						}
						break
					}
				}
			}
			kept := litersOf(t, s, start.ID)
			t.Logf("litres=%d rim=%s shelf=%d cut=%d plain=%d kept_L=%d downstream_L=%d", litres, rim, wet[3], wet[2], wet[1], kept, litres-kept)
		}
	}
}
