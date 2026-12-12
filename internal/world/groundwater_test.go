package world

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// With the signed test origin these patches are x=1–4, 5–8, 9–12.
// The single strip steps down 0.5 m from A to B. B and C are level.
func groundwaterStrip(t *testing.T, charge int64) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterInitialFillPermille = 0
	m.Soil.Profiles[0].InitialFillPermille = 0
	m.Soil.Profiles[0].DrainageMmPerHour = 12
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if z == 1 && (x >= 1 && x <= 4 && y == 2 || x >= 5 && x <= 12 && y == 1) {
			return bt.Dirt
		}
		return air
	}, nil)
	p := terrainPatch(t, s, Cell{1, 2, 1})
	p.GroundML = charge
	s.fields.OpeningML += charge
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	return s
}

func TestW3Groundwater(t *testing.T) {
	parent := groundwaterStrip(t, 100000)
	before := mustHash(t, parent)
	a, b, c := Cell{4, 2, 1}, Cell{5, 1, 1}, Cell{9, 1, 1}
	s := parent.Clone()
	beforeB, _ := s.FieldAt(b)
	beforeC, _ := s.FieldAt(c)
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	afterA, _ := s.FieldAt(a)
	afterB, _ := s.FieldAt(b)
	afterC, _ := s.FieldAt(c)
	if !(afterB.GroundML > beforeB.GroundML && afterC.GroundML == beforeC.GroundML) {
		t.Fatalf("missing delayed recharge: A/B/C = %d/%d/%d", afterA.GroundML, afterB.GroundML, afterC.GroundML)
	}
	if afterA.GroundML != 99000 || afterB.GroundML != 1000 || s.WaterBudget().GroundwaterExchangeML != 1000 {
		t.Fatal(s.WaterBudget())
	}
	if before != mustHash(t, parent) || parent.BlockSummary() != s.BlockSummary() {
		t.Fatal("groundwater escaped staged state or changed blocks")
	}
	repeat := groundwaterStrip(t, 100000)
	requireSoilStep(t, repeat.exchangeSoil(millisPerHour))
	if mustHash(t, repeat) != mustHash(t, s) {
		t.Fatal("same seed diverged")
	}
	r := requireRestores(t, s, "before B passes water to C")
	for _, w := range []*State{s, r} {
		requireSoilStep(t, w.exchangeSoil(millisPerHour))
		if got, _ := w.FieldAt(c); got.GroundML != 5 {
			t.Fatalf("second step into C: %d mL, want 5", got.GroundML)
		}
		if err := w.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	if mustHash(t, r) != mustHash(t, s) || !slices.Equal(s.fields.Active, r.fields.Active) {
		t.Fatal("delayed transfer differed after restore")
	}
}

func TestW3GroundwaterShares(t *testing.T) {
	for _, inward := range []bool{false, true} {
		m, cat := fieldTestInputs(t)
		m.Soil.GroundwaterInitialFillPermille = 0
		m.Soil.Profiles[0].DrainageMmPerHour = 12
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if z != 1 || x < 4 || x > 9 {
				return air
			}
			high := (x == 4 || x == 9) == inward
			if high && y == 5 || !high && y == 1 {
				return bt.Dirt
			}
			return air
		}, nil)
		// Two outlets compete for 5 mL, then two sources compete for
		// the last 5 mL of receiving capacity. Refusals stay upstream.
		p := s.fields.editPatch(1)
		p.GroundML = 5
		if inward {
			p.GroundML = 199995
			s.fields.editPatch(0).GroundML = 10000
			s.fields.editPatch(2).GroundML = 10000
		} else {
			s.fields.Active = []patchKey{p.Key}
		}
		s.fields.OpeningML = s.WaterBudget().StoredML
		reverse := s.Clone()
		a := s.beginSoilPass().moveGroundwater(millisPerHour, [4]int{0, 1, 2, 3})
		b := reverse.beginSoilPass().moveGroundwater(millisPerHour, [4]int{3, 2, 1, 0})
		if len(a) != 2 || !slices.Equal(a, b) || mustHash(t, s) != mustHash(t, reverse) ||
			min(a[0].ml, a[1].ml) != 2 || max(a[0].ml, a[1].ml) != 3 {
			t.Fatalf("inward %v: grants %+v vs %+v", inward, a, b)
		}
		if inward {
			if left, right := s.fields.Patches[0], s.fields.Patches[2]; left.GroundML+right.GroundML != 19995 {
				t.Fatal("rejected flow lost")
			}
		} else if len(s.fields.Active) != 3 || p.GroundML != 5 || s.fields.Patches[1].GroundML != 0 {
			t.Fatal("receiver asleep, original mutated or donor overdrawn")
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestW3GroundwaterBarrier(t *testing.T) {
	s := groundwaterStrip(t, 100000)
	stampTerrain(t, s, cellWrite{C: Cell{5, 1, 1}, M: bt.Stone})
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	if b := s.WaterBudget(); b.GroundwaterExchangeML != 0 || b.ResidualML != 0 {
		t.Fatalf("crossed sealed edge: %+v", b)
	}
	stampTerrain(t, s, cellWrite{C: Cell{5, 1, 1}, M: bt.Dirt})
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	if b := s.WaterBudget(); b.GroundwaterExchangeML != 1000 || b.ResidualML != 0 {
		t.Fatalf("did not reopen: %+v", b)
	}
}

// A single 0.25 m² bed holds 25 L and its reserve holds 50 L.
func groundColumn(t *testing.T, fill, reserve, drainage int64, body ...contracts.WaterBody) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterInitialFillPermille = reserve
	z := &m.Soil.Profiles[0]
	z.InitialFillPermille, z.DrainageMmPerHour, z.InfiltrationMmPerHour = fill, drainage, 100
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if x == 1 && z == 1 {
			if y == 1 {
				return bt.Dirt
			}
			if y == 2 && len(body) != 0 {
				return bt.Water
			}
		}
		return air
	}, body)
	s.weather.Regions[0].HumidityPermille, s.weather.Regions[0].TemperatureDeciC = 1000, 300
	terrainPatch(t, s, Cell{1, 1, 1}).Zones[0].TempDeciC = 300
	return s
}

func TestW3GroundwaterRecharge(t *testing.T) {
	for _, tc := range []struct{ fill, reserve, rate, drain int64 }{
		{1000, 0, 12, 3000}, {501, 0, 10000, 25}, {500, 0, 10000, 0},
		{1000, 0, 0, 0}, {1000, 1000, 12, 0},
	} {
		s := groundColumn(t, tc.fill, tc.reserve, tc.rate)
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		b := s.WaterBudget()
		if b.DrainageML != tc.drain || b.SoilML != 25*tc.fill-tc.drain || b.ResidualML != 0 {
			t.Errorf("%+v: %+v", tc, b)
		}
	}
	s := groundColumn(t, 1000, 0, 10000)
	p := terrainPatch(t, s, Cell{1, 1, 1})
	p.GroundML, p.GroundRemainderUL = 44000, 500
	s.fields.OpeningML += 44000
	s.fields.OpeningRemainderUL = 500
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	if b := s.WaterBudget(); b.DrainageML != 5999 || b.StoredRemainderUL != 500 || b.ResidualML != 0 {
		t.Fatalf("filled reserved fraction: %+v", b)
	}
}

func TestW3GroundwaterCapillary(t *testing.T) {
	for _, tc := range []struct{ fill, reserve, want int64 }{
		{0, 750, 500}, {499, 750, 25}, {500, 750, 0}, {0, 649, 0}, {0, 650, 500},
	} {
		s := groundColumn(t, tc.fill, tc.reserve, 12)
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		if b := s.WaterBudget(); b.CapillaryRiseML != tc.want || b.GroundwaterML != 50*tc.reserve-tc.want ||
			b.SoilML != 25*tc.fill+tc.want || b.ResidualML != 0 {
			t.Errorf("%+v: %+v", tc, b)
		}
	}
	// Only 250 mL remains free beside a pending finite-pool withdrawal.
	s := groundColumn(t, 0, 750, 12, pool("wb_hold", Cell{1, 2, 1}, nil, []int32{0, 0, 1}, 1100))
	if s.requestBedWater(Cell{1, 1, 1}, 24750) != 24750 {
		t.Fatal("missing pool request")
	}
	s.exchangeGroundwater(millisPerHour)
	if b := s.WaterBudget(); b.CapillaryRiseML != 250 || b.SoilML != 250 || b.FiniteML != 25000 || b.ResidualML != 0 {
		t.Fatalf("capillary rise competed with pool reservation: %+v", b)
	}
	requireRestores(t, s, "held soil capacity after capillary transfer")

	partial := groundColumn(t, 499, 750, 12)
	terrainPatch(t, partial, Cell{1, 1, 1}).Zones[0].WaterRemainderUL = 500
	partial.fields.OpeningRemainderUL = 500
	requireSoilStep(t, partial.exchangeSoil(millisPerHour))
	if b := partial.WaterBudget(); b.CapillaryRiseML != 24 || b.SoilML != 12499 || b.StoredRemainderUL != 500 {
		t.Fatalf("rounded past half capacity: %+v", b)
	}
}

func TestW3GroundwaterSeep(t *testing.T) {
	s := groundColumn(t, 500, 901, 12)
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	// The table started 1 mm above the bed. A 50 mL release
	// reaches the outlet. The film can soak in, never refill for free.
	if b := s.WaterBudget(); b.SeepageML != 50 || b.InfiltrationML != 50 || b.GroundwaterML != 45000 || b.ResidualML != 0 {
		t.Fatalf("finite outlet: %+v", b)
	}
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterInitialFillPermille = 800
	m.Soil.Profiles[0].DrainageMmPerHour = 12
	m.Blocks.Volume.Origin.Y = -3
	s = liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if z == 1 && (x == 1 && y == 2 || (x == 2 || x == 3) && y == 1) {
			return bt.Dirt
		}
		if z == 1 && x == 4 && y == 0 {
			return bt.Stone
		}
		return air
	}, nil)
	low := Cell{2, 1, 1}
	if got := s.headMM(low); got != -1934 {
		t.Fatalf("translated water table = %d mm, want -1934", got)
	}
	s.exchangeGroundwater(millisPerHour)
	if p := terrainPatch(t, s, low); !slices.Equal(p.Beds, []bedBalance{{Bed: low, FilmML: 1000}}) ||
		p.GroundML != 159000 || s.WaterBudget().SeepageML != 1000 {
		t.Fatalf("lowest permeable seep: %+v", p)
	}
	stampTerrain(t, s, cellWrite{C: low, M: bt.Stone})
	r := requireRestores(t, s, "impermeable replacement")
	for _, w := range []*State{s, r} {
		w.exchangeGroundwater(millisPerHour)
		if got, _ := w.FieldAt(Cell{3, 1, 1}); got.FilmML != 1000 {
			t.Fatalf("new outlet: %+v", got)
		}
		if err := w.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("cached and restored heads differ")
	}
}

func TestW3GroundwaterStackedBeds(t *testing.T) {
	for _, tc := range []struct {
		name        string
		seep, coast int64
	}{
		{"open upper bed", 1000, 0},
		{"sea on upper bed", 0, 600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat := fieldTestInputs(t)
			m.Soil.GroundwaterInitialFillPermille = 1000
			m.Soil.Profiles[0].DrainageMmPerHour = 12
			bodies := []contracts.WaterBody{{
				Kind: contracts.WaterBodyKindSpring, ID: "wb_lower", Anchor: posOf(Cell{1, 2, 1}),
				LevelMm: 1250, InflowLitersPerTick: new(int64(1)), Falls: []contracts.WaterFall{},
			}}
			if tc.coast > 0 {
				bodies = append(bodies, contracts.WaterBody{
					Kind: contracts.WaterBodyKindSea, ID: "wb_upper", Anchor: posOf(Cell{1, 5, 1}),
					LevelMm: 2750, Falls: []contracts.WaterFall{},
				})
			}
			s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
				if z == 1 {
					if x == 1 && (y == 1 || y == 4) || x >= 2 && x <= 4 && y == 7 {
						return bt.Dirt
					}
					if x == 1 && (y == 2 || y == 5 && tc.coast > 0) {
						return bt.Water
					}
				}
				return air
			}, bodies)
			// Four columns determine head and capacity. The spring
			// covers the lowest bed, leaving only the upper outlet.
			upper := Cell{1, 4, 1}
			if head := s.headMM(upper); head != 3350 {
				t.Fatalf("head = %d mm, want 3350", head)
			}
			r := requireRestores(t, s, "stacked permeable beds")
			for _, w := range []*State{s, r} {
				w.exchangeGroundwater(millisPerHour)
				v, _ := w.FieldAt(upper)
				b := w.WaterBudget()
				if v.FilmML != tc.seep || b.SeepageML != tc.seep || b.GroundwaterToSeaML != tc.coast ||
					b.SpringOutML != 0 || b.GroundwaterML != 200000-tc.seep-tc.coast {
					t.Fatalf("seep %d, coast %d, upper film %d, remaining %d mL", b.SeepageML, b.GroundwaterToSeaML, v.FilmML, b.GroundwaterML)
				}
				if err := w.CheckFieldBalances(); err != nil {
					t.Fatal(err)
				}
			}
			if mustHash(t, s) != mustHash(t, r) {
				t.Fatal("outlet changed across restore")
			}
		})
	}
}

func TestW3GroundwaterBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name          string
		kind          contracts.WaterBodyKind
		material      uint16
		reserve, loss int64
	}{
		{"closed volume edge", "", bt.Dirt, 750, 0},
		{"coast", contracts.WaterBodyKindSea, bt.Dirt, 750, 250},
		{"negative head", contracts.WaterBodyKindSea, bt.Dirt, 300, 0},
		{"equal head", contracts.WaterBodyKindSea, bt.Dirt, 500, 0},
		{"impermeable bank", contracts.WaterBodyKindSea, bt.Stone, 750, 0},
		{"spring", contracts.WaterBodyKindSpring, bt.Dirt, 750, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat := fieldTestInputs(t)
			m.Soil.Profiles[0].DrainageMmPerHour = 12
			m.Soil.GroundwaterInitialFillPermille = tc.reserve
			var bodies []contracts.WaterBody
			if tc.kind != "" {
				w := contracts.WaterBody{Kind: tc.kind, ID: "wb_fixed", Anchor: posOf(Cell{1, 2, 1}), LevelMm: 1100, Falls: []contracts.WaterFall{}}
				if tc.kind == contracts.WaterBodyKindSpring {
					w.InflowLitersPerTick = new(int64(1))
				}
				bodies = append(bodies, w)
			}
			s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
				if x == 0 && y == 2 && z == 1 {
					return tc.material
				}
				if x == 1 && y == 2 && z == 1 && len(bodies) != 0 {
					return bt.Water
				}
				return air
			}, bodies)
			s.exchangeGroundwater(millisPerHour)
			b := s.WaterBudget()
			if b.GroundwaterToSeaML != tc.loss || b.GroundwaterML != 50*tc.reserve-tc.loss ||
				b.LiquidToSeaML != 0 || b.SpringOutML != 0 || b.ResidualML != 0 {
				t.Fatal(b)
			}
		})
	}
	for _, kind := range []contracts.WaterBodyKind{contracts.WaterBodyKindSea, contracts.WaterBodyKindSpring} {
		w := contracts.WaterBody{Kind: kind, ID: "wb_boundary", Anchor: posOf(Cell{1, 2, 1}), LevelMm: 1100, Falls: []contracts.WaterFall{}}
		if kind == contracts.WaterBodyKindSpring {
			w.InflowLitersPerTick = new(int64(1))
		}
		s := groundColumn(t, 0, 0, 12, w)
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		if b := s.WaterBudget(); b.StoredML != 0 || b.InfiltrationML != 0 || len(s.fields.Withdrawals) != 0 {
			t.Fatalf("recharged from %s: %+v", kind, b)
		}
	}
}

func TestW3GroundwaterWetland(t *testing.T) {
	wet, drain := groundColumn(t, 1000, 1000, 12), groundColumn(t, 1000, 0, 12)
	for _, s := range []*State{wet, drain} {
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		s.weather.Regions[0].HumidityPermille = 0
	}
	for step := range 144 {
		for _, s := range []*State{wet, drain} {
			requireSoilStep(t, s.exchangeSoil(300000))
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		}
		if b := wet.WaterBudget(); b.SoilML != 25000 || b.FilmML <= 0 {
			t.Fatalf("wetland dried at step %d: %+v", step, b)
		}
	}
	a, b := wet.WaterBudget(), drain.WaterBudget()
	if a.FilmEvaporationML != 2400 || a.SeepageML <= 2400 || b.SoilML >= 12500 || b.SoilEvaporationML != 2400 || b.DrainageML == 0 || b.SeepageML != 0 {
		t.Fatalf("equal dry interval: wet %+v, draining %+v", a, b)
	}
}

func TestW3GroundwaterFractions(t *testing.T) {
	// At full conductivity 1,800 ms buys half a millilitre. A roof
	// edit rebuilds the patch but cannot reset the edge's rate credit.
	s := groundwaterStrip(t, 100000)
	s.exchangeGroundwater(1800)
	if s.WaterBudget().GroundwaterExchangeML != 0 {
		t.Fatal("rounded lateral transfer up")
	}
	stampTerrain(t, s, cellWrite{C: Cell{1, 4, 1}, M: bt.Plank})
	r := requireRestores(t, s, "half a millilitre pending at east edge")
	for _, w := range []*State{s, r} {
		w.exchangeGroundwater(1800)
		if b := w.WaterBudget(); b.GroundwaterExchangeML != 1 || b.ResidualML != 0 {
			t.Fatalf("dropped edge fraction: %+v", b)
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("edge carry changed on restart")
	}

	// The two separated beds each accrue half a mL before joining.
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterInitialFillPermille = 0
	m.Soil.Profiles[0].DrainageMmPerHour, m.Soil.Profiles[0].InitialFillPermille = 1, 1000
	s = liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if (x == 1 || x == 3) && y == 1 && z == 1 {
			return bt.Dirt
		}
		return air
	}, nil)
	s.exchangeGroundwater(7200)
	stampTerrain(t, s, cellWrite{C: Cell{2, 1, 1}, M: bt.Dirt})
	r = requireRestores(t, s, "joined drainage credit")
	for _, w := range []*State{s, r} {
		for _, want := range []int64{2, 4} {
			w.exchangeGroundwater(7200)
			if b := w.WaterBudget(); b.DrainageML != want || b.GroundwaterML != want || b.ResidualML != 0 {
				t.Fatalf("drainage carry, want %d mL: %+v", want, b)
			}
		}
	}
	for _, full := range []bool{true, false} {
		s = groundColumn(t, 0, 750, 12)
		if full {
			s = groundColumn(t, 500, 1000, 12)
		}
		s.exchangeGroundwater(300000)
		r = requireRestores(t, s, "release fractions")
		for _, w := range []*State{s, r} {
			for range 11 {
				w.exchangeGroundwater(300000)
			}
			b := w.WaterBudget()
			if full && b.SeepageML != 1000 || !full && b.CapillaryRiseML != 500 || b.ResidualML != 0 {
				t.Fatalf("release after one hour: %+v", b)
			}
		}
		if mustHash(t, s) != mustHash(t, r) {
			t.Fatal("release diverged after restart")
		}
	}
}

func TestW3GroundwaterInvalidCheckpoint(t *testing.T) {
	s := groundwaterStrip(t, 100000)
	for _, rates := range []groundRates{
		{Edge: [4]int64{0, 0, 0, millisPerHour}}, {Seep: -1}, {Rise: millisPerHour}, {Coast: -1},
	} {
		bad := s.Clone()
		bad.fields.editPatch(0).GroundRates = rates
		if mustHash(t, bad) == mustHash(t, s) {
			t.Fatal("groundwater rate missing from hash")
		}
		data, err := bad.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(data, s.bundle); err == nil {
			t.Fatalf("invalid groundwater rates restored: %+v", rates)
		}
	}
}

func TestW3GroundwaterNoReserve(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterCapacityMm = 0
	m.Soil.Profiles[0].InitialFillPermille, m.Soil.Profiles[0].DrainageMmPerHour = 1000, 10000
	s := liquidTestState(t, m, cat, fieldTestFill, nil)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	if b := s.WaterBudget(); b.GroundwaterML != 0 || b.SoilML != b.OpeningML || b.DrainageML != 0 || b.ResidualML != 0 {
		t.Fatal(b)
	}
	requireRestores(t, s, "no reserve")
}
