package world

import (
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func soilWorld(t *testing.T, fill, infiltration int64, poolWidth int, roof bool) *State {
	t.Helper()
	return soilWorldIn(t, fill, infiltration, poolWidth, roof, false)
}

// wellWall reports whether (x, z) is one of the four columns beside the bed
// column (bx, bz). With well, a test world fills them with stone from the
// layer above the bed to the volume's ceiling: a pool on the bed then has
// no lip and stands (liquids law 10), and the walls, solid to the ceiling,
// carry no surface for rain.
func wellWall(x, z, bx, bz int) bool {
	dx, dz := x-bx, z-bz
	return dx*dx+dz*dz == 1
}

func soilWorldIn(t *testing.T, fill, infiltration int64, poolWidth int, roof, well bool) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterInitialFillPermille = 0
	m.Soil.Profiles[0].InitialFillPermille = fill
	m.Soil.Profiles[0].InfiltrationMmPerHour = infiltration
	m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
	var bodies []contracts.WaterBody
	if poolWidth > 0 {
		bodies = append(bodies, pool("wb_test", Cell{1, 2, 1}, nil, []int32{0, 0, int32(poolWidth)}, 1000+4/int64(poolWidth)))
	}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if well && y >= 2 && wellWall(x, z, 1, 1) {
			return bt.Stone
		}
		if z != 1 || x < 1 || x > max(1, poolWidth) {
			return air
		}
		if y == 1 {
			return bt.Dirt
		}
		if y == 2 && poolWidth > 0 {
			return bt.Water
		}
		if y == 4 && roof {
			return bt.Plank
		}
		return air
	}, bodies)
	s.weather.Regions[0].HumidityPermille = 0
	s.weather.Regions[0].TemperatureDeciC = 300
	s.weather.Regions[0].CloudPermille = 0
	terrainPatch(t, s, Cell{1, 1, 1}).Zones[0].TempDeciC = 300
	return s
}

func TestW3SoilExchange(t *testing.T) {
	bed := Cell{1, 1, 1}
	for _, tt := range []struct{ rate, absorbed, filmLoss, soilLoss int64 }{
		{0, 0, 200, 0}, {1, 250, 200, 0}, {4, 1000, 0, 200}, {10000, 1000, 0, 200},
	} {
		s := soilWorld(t, 0, tt.rate, 0, false)
		s.admitRain(contracts.WeatherRegionNorthwest, 4)
		before := s.BlockSummary()
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		b := s.WaterBudget()
		if b.InfiltrationML != tt.absorbed || b.SoilML != tt.absorbed-tt.soilLoss ||
			b.FilmEvaporationML != tt.filmLoss || b.SoilEvaporationML != tt.soilLoss ||
			b.FilmML != 1000-tt.absorbed-tt.filmLoss || before != s.BlockSummary() {
			t.Errorf("rate %d mm/h: %+v", tt.rate, b)
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("last litre", func(t *testing.T) {
		s := soilWorld(t, 0, 3, 1, false)
		before := mustHash(t, s)
		staged := s.Clone()
		requireSoilStep(t, staged.exchangeSoil(millisPerHour))
		b := staged.WaterBudget()
		if b.FiniteML != 1000 || b.SoilML != 0 || b.OpenEvaporationML != 0 || b.InfiltrationML != 0 || b.TransitML != 0 || b.ResidualML != 0 {
			t.Fatalf("reservation already credited: %+v", b)
		}
		restored := requireRestores(t, staged, "pending bed and evaporation")
		for _, state := range []*State{staged, restored} {
			requireSoilStep(t, state.exchangeSoil(millisPerHour))
			var absorbedML, evaporatedML int64
			for _, req := range state.fields.Withdrawals {
				absorbedML += req.AbsorbML
				evaporatedML += req.EvaporateML
			}
			if absorbedML+evaporatedML > 1000 || absorbedML != 800 || evaporatedML != 200 || state.requestBedWater(bed, 1) != 0 {
				t.Fatalf("reserved %d to soil, %d to evaporation, want 800 + 200", absorbedML, evaporatedML)
			}
			if err := state.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		}
		if before != mustHash(t, s) || mustHash(t, staged) != mustHash(t, restored) {
			t.Fatal("rejected or restored transfer changed future")
		}
	})
	t.Run("shared capacity and stock", func(t *testing.T) {
		s := soilWorld(t, 990, 24, 2, false) // only 500 mL free in a connected 50 L bed
		if a, b := s.requestBedWater(bed, 400), s.requestBedWater(Cell{2, 1, 1}, 400); a != 400 || b != 100 {
			t.Fatalf("shared capacity granted %d + %d", a, b)
		}
		other := soilWorld(t, 0, 24, 2, false)
		requireSoilStep(t, other.exchangeSoil(300000))
		if q := other.fields.Withdrawals; len(q) != 2 || q[0].Source.X != 1 || q[0].AbsorbML != 500 || q[1].Source.X != 2 || q[1].AbsorbML != 500 ||
			q[0].EvaporateML+q[1].EvaporateML != 0 {
			t.Fatalf("shared stock: %+v", q)
		}
		fixed := rainColumns(t, contracts.WaterBodyKindSea)
		if fixed.requestBedWater(Cell{6, 1, 2}, 1) != 0 {
			t.Fatal("sea credited soil")
		}
	})
	t.Run("dry and sheltered", func(t *testing.T) {
		dry := soilWorld(t, 0, 24, 0, false)
		requireSoilStep(t, dry.exchangeSoil(millisPerHour))
		if b := dry.WaterBudget(); b.StoredML != 0 || b.SoilEvaporationML != 0 || b.FilmEvaporationML != 0 {
			t.Fatal(b)
		}
		for _, tc := range []struct {
			covered       bool
			humidity, air int
			want          int64
		}{
			{false, 0, 300, 600}, {false, 500, 300, 300}, {false, 1000, 300, 0}, {false, 0, 100, 300}, {true, 0, 300, 50},
		} {
			s := soilWorld(t, 0, 0, 0, tc.covered)
			s.Tick = 432000 // noon at latitude zero, no axial tilt
			s.weather.Regions[0].TemperatureDeciC, s.weather.Regions[0].HumidityPermille = tc.air, tc.humidity
			p := terrainPatch(t, s, bed)
			p.Beds = []bedBalance{{Bed: bed, FilmML: 1000}}
			s.fields.OpeningML += 1000
			requireSoilStep(t, s.exchangeSoil(millisPerHour))
			if b := s.WaterBudget(); b.FilmEvaporationML != tc.want || b.ResidualML != 0 {
				t.Errorf("%+v: %+v", tc, b)
			}
		}
	})
}

func TestW3ThermalLag(t *testing.T) {
	bed := Cell{1, 1, 1}
	read := func(s *State) int64 { v, _ := s.FieldAt(bed); return v.TempDeciC }
	var worlds []*State
	for _, tc := range []struct{ fill, want int64 }{{0, 120}, {500, 108}, {1000, 105}} {
		s := soilWorld(t, tc.fill, 0, 0, false)
		terrainPatch(t, s, bed).Zones[0].TempDeciC = 100
		s.weather.Regions[0].HumidityPermille = 1000
		s.weather.Regions[0].TemperatureDeciC = 340
		requireSoilStep(t, s.exchangeSoil(300000))
		if got := read(s); got != tc.want {
			t.Errorf("fill %d warmed to %d, want %d", tc.fill, got, tc.want)
		}
		worlds = append(worlds, s)
	}
	warm, cool := worlds[0], soilWorld(t, 0, 0, 0, false)
	cool.weather.Regions[0].HumidityPermille = 1000
	terrainPatch(t, cool, bed).Zones[0].TempDeciC = 80
	for _, s := range []*State{warm, cool} {
		s.weather.Regions[0].TemperatureDeciC = 100
		requireSoilStep(t, s.exchangeSoil(300000))
	}
	if read(warm) <= read(cool) {
		t.Fatal("identical air erased preheating immediately")
	}
	restored := requireRestores(t, warm, "signed cooling remainder")
	for range 120 {
		for _, s := range []*State{warm, cool, restored} {
			requireSoilStep(t, s.exchangeSoil(300000))
		}
	}
	if read(warm) != 100 || read(cool) != 100 || mustHash(t, warm) != mustHash(t, restored) {
		t.Fatalf("convergence after ten hours: %d, %d", read(warm), read(cool))
	}
}

func TestW3SoilExchangeCadence(t *testing.T) {
	var sys Scheduled = SoilSystem{}
	s := soilWorld(t, 0, 12, 0, false)
	s.admitRain(contracts.WeatherRegionNorthwest, 4)
	s.Tick = 2998
	step := scheduledSteps(t, s, sys)
	step()
	if b := s.WaterBudget(); b.FilmML != 1000 || b.InfiltrationML != 0 {
		t.Fatal("off-cadence", b)
	}
	if out := step(); len(out.Events) != 0 || s.WaterBudget().InfiltrationML != 250 || !slices.Equal(sys.Dirty(s), []int{0}) {
		t.Fatalf("cadence: %+v, %v", s.WaterBudget(), sys.Dirty(s))
	}

}

func TestW3SoilExchangeWake(t *testing.T) {
	bed := Cell{1, 1, 1}
	sleep := soilWorld(t, 0, 12, 0, false)
	awake := soilWorld(t, 0, 12, 0, false)
	for step := range 6 {
		for _, s := range []*State{sleep, awake} {
			switch step {
			case 1:
				s.Tick = 432000 // thermal wake at noon
			case 2:
				stampTerrain(t, s, cellWrite{C: Cell{1, 4, 1}, M: bt.Plank})
			case 3:
				s.admitRain(contracts.WeatherRegionNorthwest, 2)
			case 4:
				stampTerrain(t, s, cellWrite{C: Cell{1, 4, 1}, M: air})
			case 5:
				s.admitRain(contracts.WeatherRegionNorthwest, 1)
			}
			if s == awake {
				for _, p := range s.fields.Patches {
					s.fields.setActive(p.Key, true)
				}
			}
			requireSoilStep(t, s.exchangeSoil(300000))
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		}
		if mustHash(t, sleep) != mustHash(t, awake) {
			t.Fatalf("sleep diverged at step %d", step)
		}
		if step == 0 && len(sleep.fields.Active) != 0 {
			t.Fatal("equilibrium bed stayed awake")
		}
		if step == 1 {
			if sample, _ := sleep.FieldAt(bed); sample.TempDeciC <= 300 {
				t.Fatal("sun did not heat sleeping soil")
			}
		}
		sleep = requireRestores(t, sleep, "soil work")
	}
}

func TestW3SoilExchangeFractions(t *testing.T) {
	s := soilWorld(t, 0, 1, 0, false)
	s.admitRain(contracts.WeatherRegionNorthwest, 4)
	requireSoilStep(t, s.exchangeSoil(300000))
	r := requireRestores(t, s, "film, infiltration and evaporation fractions")
	for range 11 {
		for _, w := range []*State{s, r} {
			requireSoilStep(t, w.exchangeSoil(300000))
		}
	}
	if b := s.WaterBudget(); b.InfiltrationML != 250 || b.FilmEvaporationML != 200 || b.FilmML != 550 || b.ResidualML != 0 || mustHash(t, s) != mustHash(t, r) {
		t.Fatal(b)
	}
	water := soilWorld(t, 0, 0, 1, true)
	for range 12 {
		requireSoilStep(t, water.exchangeSoil(300000))
		water = requireRestores(t, water, "open-water fraction")
	}
	if q := water.fields.Withdrawals; len(q) != 1 || q[0].EvaporateML != 50 {
		t.Fatalf("sheltered pool request: %+v", q)
	}
}

func TestW3SoilExchangeInvalidCheckpoint(t *testing.T) {
	bed := Cell{1, 1, 1}
	s := soilWorld(t, 990, 12, 1, false)
	requireSoilStep(t, s.exchangeSoil(300000))
	requireRestores(t, s, "valid reservations")
	for _, tc := range []struct {
		name   string
		change func(*fieldState, *fieldPatch)
	}{
		{"unbounded heat", func(_ *fieldState, p *fieldPatch) { p.Zones[0].HeatRemainder = heatScale }},
		{"whole evaporation", func(_ *fieldState, p *fieldPatch) { p.Evaporation = []int64{evaporationScale} }},
		{"extra bed", func(_ *fieldState, p *fieldPatch) { p.Evaporation = []int64{1, 2} }},
		{"negative open rate", func(f *fieldState, _ *fieldPatch) { f.OpenRates[0].Remainder = -1 }},
		{"duplicate open owner", func(f *fieldState, _ *fieldPatch) { f.OpenRates = append(f.OpenRates, f.OpenRates[0]) }},
		{"outside column", func(f *fieldState, _ *fieldPatch) { f.OpenRates[0].Base.X = -1 }},
		{"impossible forcing", func(f *fieldState, _ *fieldPatch) { f.LastSoil[0].Light = 1001 }},
		{"negative withdrawal", func(f *fieldState, _ *fieldPatch) { f.Withdrawals[0].AbsorbML = -1 }},
		{"over capacity", func(f *fieldState, _ *fieldPatch) { f.Withdrawals[0].AbsorbML = 251 }},
		{"overdrawn", func(f *fieldState, _ *fieldPatch) { f.Withdrawals[0].EvaporateML = 751 }},
		{"duplicate source", func(f *fieldState, _ *fieldPatch) { f.Withdrawals = append(f.Withdrawals, f.Withdrawals[0]) }},
		{"no source", func(f *fieldState, _ *fieldPatch) { f.Withdrawals[0].Source = bed }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clone := s.Clone()
			tc.change(clone.fields, terrainPatch(t, clone, bed))
			raw, err := clone.MarshalCheckpoint()
			if tc.name == "extra bed" && err != nil && strings.Contains(err.Error(), "evaporation area") {
				// No run can represent an extra bed. Malformed runs are tested separately.
				return
			}
			if tc.name == "outside column" && err != nil && strings.Contains(err.Error(), "cell outside volume") {
				// A cell column has no code for a cell outside the volume.
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpoint(raw, s.bundle); err == nil {
				t.Fatal("accepted invalid exchange")
			}
		})
	}
}

func TestW3SoilExchangeEdit(t *testing.T) {
	bed := Cell{1, 1, 1}
	s := soilWorld(t, 0, 1, 1, false)
	s.weather.Regions[0].TemperatureDeciC = 280
	requireSoilStep(t, s.exchangeSoil(300000))
	before, _ := s.FieldAt(bed)
	p := terrainPatch(t, s, bed)
	rem := p.Zones[0].HeatRemainder
	stampTerrain(t, s, cellWrite{C: Cell{1, 4, 1}, M: bt.Plank})
	after, _ := s.FieldAt(bed)
	if before.TempDeciC != after.TempDeciC || rem >= 0 || terrainPatch(t, s, bed).Zones[0].HeatRemainder != rem {
		t.Errorf("roof changed cooling %d (%d) to %d", before.TempDeciC, rem, after.TempDeciC)
	}
	stampTerrain(t, s, cellWrite{C: bed, M: bt.Stone})
	if q := s.fields.Withdrawals; len(q) != 1 || q[0].AbsorbML != 0 || q[0].EvaporateML != 15 {
		t.Fatalf("lost receiver held water: %+v", q)
	}
	requireRestores(t, s, "cancelled absorption")
}

func TestW3SoilExchangeFlow(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterInitialFillPermille = 0
	m.Soil.Profiles[0].InitialFillPermille = 0
	m.Soil.Profiles[0].InfiltrationMmPerHour = 12
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case y == 1:
			return bt.Dirt
		case y == 2 && z == 5 && x == 4:
			return bt.Water
		case y == 2:
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{pool("wb_test", Cell{4, 2, 5}, nil, []int32{0, 0, 1}, 1400)})
	bed := Cell{5, 1, 5}
	stampTerrain(t, s, cellWrite{C: Cell{5, 2, 5}, M: air})
	requireSoilStep(t, s.exchangeSoil(300000))
	key := s.bundle.fields.patchKey(5, 5)
	if slices.Contains(s.fields.Active, key) {
		t.Fatal("dry neighbour stayed active")
	}
	bindTestKernel(t, s, LiquidSystem{}, ActionSystem{})
	awake := requireRestores(t, s, "before neighbouring flow")
	for _, next := range []*State{s, awake} {
		if next == awake {
			for _, p := range next.fields.Patches {
				next.fields.setActive(p.Key, true)
			}
		}
		e := flowOf(t, next, stepWaterWith(t, next, LiquidSystem{}))
		if err := next.StampBlocks(2, e); err != nil {
			t.Fatal(err)
		}
		requireSoilStep(t, next.exchangeSoil(300000))
		if sample, _ := next.FieldAt(bed); sample.DepthMM == 0 || sample.WaterML != 0 {
			t.Fatal(sample)
		}
		if !slices.ContainsFunc(next.fields.Withdrawals, func(q fieldWithdrawal) bool { return q.Source == (Cell{5, 2, 5}) && q.AbsorbML == 250 }) {
			t.Fatalf("missed flow: %+v", next.fields.Withdrawals)
		}
		if err := next.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	if mustHash(t, s) != mustHash(t, awake) {
		t.Fatal("sleeping bed diverged during adjacent flow")
	}
}

func TestW3SoilExchangeElapsedTime(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Clock.StepMillis, m.Clock.BioStepMillis = 700, 1400
	m.Blocks.Materials[bt.Water].Liquid.StepTicks = 5
	m.Soil.Profiles[0].InfiltrationMmPerHour = 120
	m.Soil.Profiles[0].InitialFillPermille = 0
	build := func() *State {
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if (Cell{x, y, z}) == (Cell{1, 1, 1}) {
				return bt.Dirt
			}
			return air
		}, nil)
		s.admitRain(contracts.WeatherRegionNorthwest, 20)
		return s
	}
	s, reference := build(), build()
	systems := []System{WeatherSystem{}, RainSystem{}, SoilSystem{}}
	k, err := NewKernel(s, systems)
	if err != nil {
		t.Fatal(err)
	}
	if entries := k.Schedule(); entries[2] != (ScheduleEntry{Name: "soil", Version: 6, Cadence: 429}) {
		t.Fatal(entries)
	}
	for range 429 {
		if _, err := k.Step(s); err != nil {
			t.Fatal(err)
		}
		referenceStep(reference, systems)
	}
	// 429 * 700 ms = 300300 ms. 120 mm/h supplies 2502.5 mL.
	if b := s.WaterBudget(); b.InfiltrationML != 2502 || b.ResidualML != 0 || mustHash(t, s) != mustHash(t, reference) {
		t.Fatal(b)
	}
	requireRestores(t, s, "between water steps")
}

// Pending demands follow the liquid cell through a merge. The low
// pool has one litre and the other source is either 100 L or fixed.
func TestW3SoilExchangeMerge(t *testing.T) {
	for _, sea := range []bool{false, true} {
		m, cat := fieldTestInputs(t)
		m.Soil.Profiles[0].CapacityMm = 1000
		m.Soil.Profiles[0].InfiltrationMmPerHour = 3
		target := pool("wb_a", Cell{2, 2, 2}, nil, []int32{0, 0, 1}, 1400)
		if sea {
			target.Kind, target.VolumeLiters = contracts.WaterBodyKindSea, nil
		}
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			switch {
			case y == 1:
				return bt.Dirt
			case y == 2 && z == 2 && (x == 2 || x == 4):
				return bt.Water
			case y == 2:
				return bt.Stone
			}
			return air
		}, []contracts.WaterBody{target, pool("wb_b", Cell{4, 2, 2}, nil, []int32{0, 0, 1}, 1004)})
		s.weather.Regions[0].TemperatureDeciC, s.weather.Regions[0].HumidityPermille = 300, 0
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		if got := s.requestBedWater(Cell{4, 1, 2}, 1000); got != 50 {
			t.Fatalf("last litre had %d free", got)
		}
		stampTerrain(t, s, cellWrite{C: Cell{3, 2, 2}, M: air})
		e := flowOf(t, s, stepWaterWith(t, s, LiquidSystem{}))
		if err := s.StampBlocks(2, e); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_b"}) {
			t.Fatalf("merge: %+v", e.Water)
		}
		r := requireRestores(t, s, "settled merge")
		if len(r.fields.Withdrawals) != 0 {
			t.Fatal("merge duplicated a settled request")
		}
		if sea {
			if b := r.WaterBudget(); b.FieldOutML != 1000 || b.OpenEvaporationML != 200 || b.InfiltrationML != 800 || b.FiniteML != 0 {
				t.Fatalf("reservations at sea merge: %+v", b)
			}
		} else if b := r.WaterBudget(); b.FieldOutML != 2000 || b.OpenEvaporationML != 400 || b.InfiltrationML != 1550 || b.FilmML != 50 || b.FiniteML != 99000 {
			t.Fatalf("settled 1,950 mL at pool merge: %+v", b)
		} else if got := r.requestBedWater(Cell{2, 1, 2}, 101000); got != 99000 {
			t.Fatalf("merged body has %d mL available, want 99,000", got)
		}
		if err := r.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
}

// Two half-millilitre rate credits become one whole mL when the
// separating cell is replaced. Credit once and respect spare capacity.
func TestW3SoilExchangeCarry(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Soil.Profiles[0].InfiltrationMmPerHour = 1
	m.Soil.Profiles[0].InitialFillPermille = 0
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if y == 1 && z == 1 && (x == 1 || x == 3) {
			return bt.Dirt
		}
		return air
	}, nil)
	s.weather.Regions[0].HumidityPermille = 1000
	s.admitRain(contracts.WeatherRegionNorthwest, 1)
	requireSoilStep(t, s.exchangeSoil(7200))
	stampTerrain(t, s, cellWrite{C: Cell{2, 1, 1}, M: bt.Dirt})
	r := requireRestores(t, s, "merged infiltration fractions")
	for _, next := range []*State{s, r} {
		for _, want := range []int64{2, 3} {
			requireSoilStep(t, next.exchangeSoil(7200))
			if b := next.WaterBudget(); b.InfiltrationML != want || b.ResidualML != 0 {
				t.Fatalf("merged rate, want %d mL: %+v", want, b)
			}
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("carry changed at restart")
	}
}

func TestW3ThermalLagLoss(t *testing.T) {
	// Both start saturated, with the same 20 °C air and no direct
	// light. After one hour they retain three quarters of the gap.
	for _, tc := range []struct{ start, temp, loss int64 }{{400, 350, 225}, {0, 50, 75}} {
		s := soilWorld(t, 1000, 0, 0, false)
		s.weather.Regions[0].TemperatureDeciC = 200
		bed := Cell{1, 1, 1}
		terrainPatch(t, s, bed).Zones[0].TempDeciC = tc.start
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		sample, _ := s.FieldAt(bed)
		if b := s.WaterBudget(); sample.TempDeciC != tc.temp || b.SoilEvaporationML != tc.loss || b.ResidualML != 0 {
			t.Fatalf("start %d, soil %d, evaporation %d mL", tc.start, sample.TempDeciC, b.SoilEvaporationML)
		}
	}
}

// A pool on the deck catches rain. It must not remove the independent
// evaporation demand of the lower pool or borrow its rate remainder.
func TestW3SoilExchangeStackedPools(t *testing.T) {
	m, cat := fieldTestInputs(t)
	below, above := Cell{1, 2, 1}, Cell{1, 5, 1}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if x == 1 && z == 1 {
			switch y {
			case 1:
				return bt.Stone
			case 2, 5:
				return bt.Water
			case 4:
				return bt.Plank
			}
		}
		return air
	}, []contracts.WaterBody{
		pool("wb_above", above, nil, []int32{0, 0, 0, 0, 0, 1}, 2504),
		pool("wb_below", below, nil, []int32{0, 0, 1}, 1004),
	})
	s.weather.Regions[0].TemperatureDeciC = 300
	s.weather.Regions[0].HumidityPermille = 0
	s.admitRain(contracts.WeatherRegionNorthwest, 1)
	requireSoilStep(t, s.exchangeSoil(300000))
	r := requireRestores(t, s, "two independent water evaporation remainders")
	for _, state := range []*State{s, r} {
		for range 11 {
			requireSoilStep(t, state.exchangeSoil(300000))
		}
		var upper, lower int64
		for _, w := range state.fields.Withdrawals {
			switch w.Source {
			case above:
				upper += w.EvaporateML
			case below:
				lower += w.EvaporateML
			}
		}
		if upper != 200 || lower != 50 {
			t.Errorf("upper %d mL, lower %d mL, want 200 and 50", upper, lower)
		}
		if !slices.Equal(state.fields.PoolRain, []poolCredit{{"wb_above", 250}}) {
			t.Fatal(state.fields.PoolRain)
		}
		if err := state.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("stacked surfaces diverged after restart")
	}

	// A staged roof over the upper pool should shelter both levels.
	// Rebuild only the touched column and leave the parent exposed.
	staged := s.Clone()
	stampTerrain(t, staged, cellWrite{C: Cell{1, 7, 1}, M: bt.Plank})
	reloaded := requireRestores(t, staged, "new roof over two pools")
	for _, state := range []*State{staged, reloaded, s} {
		requireSoilStep(t, state.exchangeSoil(millisPerHour))
		for _, w := range state.fields.Withdrawals {
			want := int64(100)
			if w.Source == above {
				want = 250
				if state == s {
					want = 400
				}
			}
			if w.EvaporateML != want {
				t.Fatalf("surface %v reserved %d mL after roof, want %d", w.Source, w.EvaporateML, want)
			}
		}
	}
	if mustHash(t, staged) != mustHash(t, reloaded) {
		t.Fatal("roof edit did not match rebuilt water surfaces")
	}
}

func requireSoilStep(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// frostWorld is one dirt bed at (1, 1, 1) with the given soil fill,
// groundwater reserve and rates, held at night so the sun adds neither heat
// nor melt.
func frostWorld(t *testing.T, winter bool, fill, reserve, infiltration, drainage int64) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Climate.Winter.Enabled = winter
	m.Blocks.Volume.Origin = winterOrigin
	m.Soil.GroundwaterInitialFillPermille = reserve
	m.Soil.Profiles[0].InitialFillPermille = fill
	m.Soil.Profiles[0].InfiltrationMmPerHour = infiltration
	m.Soil.Profiles[0].DrainageMmPerHour = drainage
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if (Cell{x, y, z}) == (Cell{1, 1, 1}) {
			return bt.Dirt
		}
		return air
	}, nil)
	s.Tick = darkTick(t, s)
	return s
}

func TestInsulationHoldsZero(t *testing.T) {
	bed := Cell{1, 1, 1}
	for _, tc := range []struct {
		name string
		snow int64
	}{{"bare", 0}, {"30 mm of snow", 7500}} {
		t.Run(tc.name, func(t *testing.T) {
			s := frostWorld(t, true, 500, 0, 0, 0)
			holdAir(s, -100)
			if tc.snow > 0 {
				pileSnow(t, s, bed, tc.snow)
			}
			terrainPatch(t, s, bed).Zones[0].TempDeciC = 100
			for range 48 * 12 {
				requireSoilStep(t, s.exchangeSoil(300_000))
			}
			v, _ := s.FieldAt(bed)
			if tc.snow > 0 && (v.TempDeciC != 0 || snowOn(s, bed) != tc.snow) || tc.snow == 0 && v.TempDeciC >= -50 {
				t.Fatalf("after 48 h under %d mL of snow: %d deciC", snowOn(s, bed), v.TempDeciC)
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestSnowDustingShieldsEvaporation: a bed under at least coverDustingMm of
// snow (2 mm, 500 mL on a 0.25 m² column) has no soil evaporation; one
// millilitre less and it dries as bare ground does. The −1 °C air melts
// nothing, and the zone stays thawed.
func TestSnowDustingShieldsEvaporation(t *testing.T) {
	bed := Cell{1, 1, 1}
	for _, tc := range []struct {
		name       string
		snow       int64
		evaporates bool
	}{
		{"bare", 0, true},
		{"one millilitre short of a dusting", 499, true},
		{"a dusting", 500, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := frostWorld(t, true, 1000, 0, 0, 0)
			holdAir(s, -10)
			for i := range s.weather.Regions {
				s.weather.Regions[i].HumidityPermille = 300
			}
			if tc.snow > 0 {
				pileSnow(t, s, bed, tc.snow)
			}
			terrainPatch(t, s, bed).Zones[0].TempDeciC = 100
			before := s.WaterBudget()
			requireSoilStep(t, s.exchangeSoil(millisPerHour))
			b := s.WaterBudget()
			v, _ := s.FieldAt(bed)
			if evaporated := b.SoilEvaporationML - before.SoilEvaporationML; tc.evaporates != (evaporated > 0) || v.Frozen || snowOn(s, bed) != tc.snow {
				t.Fatalf("soil evaporation %d mL, frozen %t, snow %d mL", evaporated, v.Frozen, snowOn(s, bed))
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFrozenGroundNoRecharge(t *testing.T) {
	bed := Cell{1, 1, 1}
	for _, tc := range []struct {
		name        string
		winter      bool
		temp, air   int64
		rechargeful bool
	}{
		{"frozen", true, -10, -100, false},
		{"thawed", true, 10, 100, true},
		{"winter disabled", false, -10, -100, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := frostWorld(t, tc.winter, 1000, 0, 0, 8)
			holdAir(s, int(tc.air))
			terrainPatch(t, s, bed).Zones[0].TempDeciC = tc.temp
			before := s.WaterBudget()
			requireSoilStep(t, s.exchangeSoil(millisPerHour))
			b := s.WaterBudget()
			if tc.rechargeful != (b.DrainageML > 0) || tc.rechargeful != (b.GroundwaterML > 0) {
				t.Fatalf("drainage %d mL, groundwater %d mL", b.DrainageML, b.GroundwaterML)
			}
			// Only frozen ground holds its water from the air: thawed, or at
			// −1 °C with winter disabled, the zone evaporates.
			if evaporated := b.SoilEvaporationML - before.SoilEvaporationML; tc.rechargeful != (evaporated > 0) {
				t.Fatalf("soil evaporation %d mL", evaporated)
			}
			if v, _ := s.FieldAt(bed); !tc.rechargeful && (v.WaterML != v.CapacityML || b.SoilEvaporationML != before.SoilEvaporationML) {
				t.Fatalf("frozen soil lost water: %+v, %+v", v, b)
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		})
	}
	// A dry zone over a 75 % reserve: groundwater is in reach of the bed.
	for _, tc := range []struct {
		name      string
		winter    bool
		temp, air int64
		rises     bool
	}{
		{"frozen over groundwater", true, -10, -100, false},
		{"thawed over groundwater", true, 10, 100, true},
		{"winter disabled over groundwater", false, -10, -100, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := frostWorld(t, tc.winter, 0, 750, 0, 8)
			holdAir(s, int(tc.air))
			terrainPatch(t, s, bed).Zones[0].TempDeciC = tc.temp
			before := s.WaterBudget()
			requireSoilStep(t, s.exchangeSoil(millisPerHour))
			b := s.WaterBudget()
			if risen := b.CapillaryRiseML - before.CapillaryRiseML; tc.rises != (risen > 0) || !tc.rises && b.SoilML != before.SoilML {
				t.Fatalf("capillary rise %d mL, soil %d mL (was %d)", risen, b.SoilML, before.SoilML)
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestFrozenGroundIrrigation pours a litre on one dirt bed. Frozen soil
// takes in none of it: the litre lands as film on the bed.
func TestFrozenGroundIrrigation(t *testing.T) {
	bed := Cell{1, 1, 1}
	for _, tc := range []struct {
		name    string
		winter  bool
		temp    int64
		absorbs bool
	}{
		{"frozen", true, -10, false},
		{"thawed", true, 10, true},
		{"winter disabled", false, -10, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat := fieldTestInputs(t)
			m.Climate.Winter.Enabled = tc.winter
			m.Blocks.Volume.Origin = contracts.Vec3{} // creatureAt places in local cells
			m.Workshop.Items = append(m.Workshop.Items, contracts.ItemRule{ItemType: waterItem})
			s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
				switch {
				case y == 0:
					return bt.Bedrock
				case (Cell{x, y, z}) == bed:
					return bt.Dirt
				case y == 1:
					return bt.Stone
				}
				return air
			}, nil, creatureAt("ent_000001", Cell{4, 2, 4}, stack(waterItem, 1)))
			terrainPatch(t, s, bed).Zones[0].TempDeciC = tc.temp
			before, _ := s.FieldAt(bed)
			e := s.Entity("ent_000001")
			items, _, why := s.planTransfer(e, []contracts.ItemStack{stack(waterItem, 1)}, nil)
			if why != "" {
				t.Fatal(why)
			}
			if err := s.irrigate(bed, 1000); err != nil {
				t.Fatal(err)
			}
			s.commitInventory(e, items)
			after, _ := s.FieldAt(bed)
			if tc.absorbs && (after.WaterML != before.WaterML+1000 || after.FilmML != 0) ||
				!tc.absorbs && (after.WaterML != before.WaterML || after.FilmML != 1000) {
				t.Fatalf("irrigated: soil %d mL (was %d), film %d mL", after.WaterML, before.WaterML, after.FilmML)
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
			requireRestores(t, s, "irrigated frozen ground")
		})
	}
}

// TestFrozenGroundPoolWithdrawal reserves a pool's water for the thawed
// soil below it, then freezes the soil before the liquid step settles the
// request. The frozen zone takes nothing and the water stays in the pool.
// The reservation itself survives a checkpoint unchanged.
func TestFrozenGroundPoolWithdrawal(t *testing.T) {
	bed := Cell{1, 1, 1}
	for _, tc := range []struct {
		name           string
		winter, freeze bool
		settles        bool
	}{
		{"frozen after its request", true, true, false},
		{"thawed", true, false, true},
		{"winter disabled", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat := fieldTestInputs(t)
			m.Climate.Winter.Enabled = tc.winter
			m.Blocks.Volume.Origin = winterOrigin
			m.Soil.Profiles[0].InitialFillPermille = 0
			m.Soil.Profiles[0].InfiltrationMmPerHour = 24
			s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
				if x == 1 && z == 1 {
					switch y {
					case 1:
						return bt.Dirt
					case 2:
						return bt.Water
					}
				}
				return air
			}, []contracts.WaterBody{pool("wb_hold", Cell{1, 2, 1}, nil, []int32{0, 0, 1}, 1100)})
			s.Tick = darkTick(t, s)
			holdAir(s, 100)
			for i := range s.weather.Regions {
				s.weather.Regions[i].HumidityPermille = 1000 // no open-water evaporation
			}
			terrainPatch(t, s, bed).Zones[0].TempDeciC = 100
			requireSoilStep(t, s.exchangeSoil(300_000))
			// 24 mm/h for five minutes is 500 mL.
			if q := s.fields.Withdrawals; len(q) != 1 || q[0].AbsorbML != 500 || q[0].EvaporateML != 0 {
				t.Fatalf("reservation: %+v", q)
			}
			if tc.freeze {
				terrainPatch(t, s, bed).Zones[0].TempDeciC = -10
			}
			requireRestores(t, s, "absorption reserved before a freeze")
			liters, before := litersOf(t, s, "wb_hold"), s.WaterBudget()
			fieldWaterStep(t, s, LiquidSystem{})
			b := s.WaterBudget()
			settled := b.InfiltrationML - before.InfiltrationML
			if tc.settles && settled != 500 ||
				!tc.settles && (settled != 0 || litersOf(t, s, "wb_hold") != liters || b.SoilML != before.SoilML || b.FieldOutML != before.FieldOutML) {
				t.Fatalf("settled %d mL, pool %d L (was %d): %+v", settled, litersOf(t, s, "wb_hold"), liters, b)
			}
			if len(s.fields.Withdrawals) != 0 || b.StoredML != before.StoredML {
				t.Fatalf("withdrawals %+v, %+v", s.fields.Withdrawals, b)
			}
		})
	}
}

func TestThawResumes(t *testing.T) {
	bed := Cell{1, 1, 1}
	step := func(s *State, temp int64) int64 {
		t.Helper()
		holdAir(s, int(temp))
		terrainPatch(t, s, bed).Zones[0].TempDeciC = temp
		before := s.WaterBudget().InfiltrationML
		requireSoilStep(t, s.exchangeSoil(300_000))
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		return s.WaterBudget().InfiltrationML - before
	}
	s := frostWorld(t, true, 0, 0, 24, 0)
	s.admitRain(contracts.WeatherRegionNorthwest, 8)
	// 24 mm/h for five minutes is 500 mL.
	if got := step(s, 0); got != 0 {
		t.Fatalf("frozen soil took %d mL", got)
	}
	if got := step(s, 1); got != 500 {
		t.Fatalf("thawed soil took %d mL, want 500", got)
	}
	open := frostWorld(t, false, 0, 0, 24, 0)
	open.admitRain(contracts.WeatherRegionNorthwest, 8)
	if got := step(open, 0); got != 500 {
		t.Fatalf("winter disabled: soil at 0 deciC took %d mL, want 500", got)
	}
}

// TestSoilLaw5Determinism drives three days of freezing nights, thawing
// days and snowfall through the soil law with surface routing. Two runs
// agree, and a run restored on the second day continues identically. The
// sun's melt term carries weight: without it the same days melt over 5%
// less (848,512 against 759,936 mL; TestMeltDaylight pins its exact rate).
func TestSoilLaw5Determinism(t *testing.T) {
	run := func(restoreAt int64, sun bool) (*State, bool) {
		m, cat := fieldTestInputs(t)
		m.Climate.Winter.Enabled = true
		if !sun {
			m.Climate.Winter.MeltMmPerSunDay = 0
		}
		m.Blocks.Volume.Origin = winterOrigin
		m.Soil.Profiles[0].InfiltrationMmPerHour = 12
		m.Soil.Profiles[0].DrainageMmPerHour = 4
		s := liquidTestState(t, m, cat, fieldTestFill, nil)
		cadence := contracts.Tick((SoilSystem{}).Cadence(s))
		const step = 300_000
		perDay := s.Clock.DayLengthMillis / step
		frozen := false
		for i := range 3 * perDay {
			// Air swings between −6 °C at midnight and +6 °C at noon.
			k := i % perDay
			air := -60 + 120*min(k, perDay-k)*2/perDay
			if k == 0 {
				s.admitSnow(contracts.WeatherRegionNorthwest, 30)
				s.admitSnow(contracts.WeatherRegionNortheast, 4)
				s.admitSnow(contracts.WeatherRegionSoutheast, 12)
			}
			s.Tick += cadence
			holdAir(s, int(air))
			requireSoilStep(t, s.exchangeSoil(step))
			for range 4 {
				s.routeSurface(surfaceVisitLimit)
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatalf("step %d: %v", i, err)
			}
			for _, p := range s.fields.Patches {
				for _, z := range p.Zones {
					frozen = frozen || z.TempDeciC <= 0
				}
			}
			if i == restoreAt {
				s = requireRestores(t, s, "soil law 5 mid-run")
			}
		}
		return s, frozen
	}
	a, frozen := run(-1, true)
	b, _ := run(-1, true)
	c, _ := run(400, true)
	if mustHash(t, a) != mustHash(t, b) || mustHash(t, a) != mustHash(t, c) || a.WaterBudget() != c.WaterBudget() {
		t.Fatal("soil law 5 diverged")
	}
	if w := a.WaterBudget(); w.MeltML <= 0 || w.SnowML <= 0 || w.InfiltrationML <= 0 || w.DrainageML <= 0 || !frozen {
		t.Fatalf("three days exercised too little: frozen %t, %+v", frozen, w)
	}
	dark, _ := run(-1, false)
	withSun, without := a.WaterBudget(), dark.WaterBudget()
	if 100*(withSun.MeltML-without.MeltML) < 5*without.MeltML || withSun.SnowML >= without.SnowML {
		t.Fatalf("the sun term melted too little: melt %d mL against %d, snow %d mL against %d", withSun.MeltML, without.MeltML, withSun.SnowML, without.SnowML)
	}
}
