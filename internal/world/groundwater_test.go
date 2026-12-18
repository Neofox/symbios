package world

import (
	"slices"
	"strings"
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
		// Soil law 6: the sea lies on the upper bed, above its top, so it
		// takes no baseflow, and no seep runs under a fixed level. The
		// stacked reserve holds. TestBaseflowToTheSea covers a coast.
		{"sea over upper bed", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat := fieldTestInputs(t)
			m.Soil.GroundwaterInitialFillPermille = 1000
			m.Soil.Profiles[0].DrainageMmPerHour = 12
			bodies := []contracts.WaterBody{{
				Kind: contracts.WaterBodyKindSpring, ID: "wb_lower", Anchor: posOf(Cell{1, 2, 1}),
				LevelMm: 1250, InflowLitersPerTick: new(int64(1)), Falls: []contracts.WaterFall{},
			}}
			if tc.name != "open upper bed" {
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
					if x == 1 && (y == 2 || y == 5 && tc.name != "open upper bed") {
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
		// The 750‰ reserve's head is 1,350 mm: 250 mm over the sea, one face.
		{"coast", contracts.WaterBodyKindSea, bt.Dirt, 750, expectedBaseflow(1350, 1100, 1, millisPerHour)},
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
		{Edge: [4]int64{0, 0, 0, millisPerHour}}, {Seep: -1}, {Rise: millisPerHour}, {Base: -1},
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

// pitBody is a water body in a stone pit beside the bank: x 0 is the west
// pit (patch x=-3–0), x 5 the east one (patch x=5–8).
type pitBody struct {
	id    contracts.WaterBodyID
	kind  contracts.WaterBodyKind
	x     int
	level int64
}

const (
	sheetNone  = iota
	sheetWalls // stone walls that could hold a sheet over the bank, no water
	sheetWater // the walls and a sheet over the bank, joined to the west pit
)

// bankWorld is a bank patch (x=1–4, z=1–rows) of dirt beds at y=1, their
// tops at 1,000 mm, so its base is 100 mm: a reserve at 900‰ puts the head
// at the tops, where no seep starts. Each pit cell (x, 1, z) touches one bank
// bed through a side face: one seepage face per row when its level is below
// 1,000 mm. The dirt sits at half its capacity, so it neither drains nor
// draws. fill is the reserve in permille, capacityMm its depth.
func bankWorld(t *testing.T, rows int, capacityMm, fill int64, sheet int, pits ...pitBody) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterCapacityMm, m.Soil.GroundwaterInitialFillPermille = capacityMm, fill
	m.Soil.Profiles[0].InitialFillPermille, m.Soil.Profiles[0].DrainageMmPerHour = 500, 12
	inPit := func(x, z int) bool {
		return z >= 1 && z <= rows && slices.ContainsFunc(pits, func(p pitBody) bool { return p.x == x })
	}
	var bodies []contracts.WaterBody
	for _, p := range pits {
		w := contracts.WaterBody{Kind: p.kind, ID: p.id, Anchor: posOf(Cell{p.x, 1, 1}), LevelMm: p.level, Falls: []contracts.WaterFall{}}
		switch p.kind {
		case contracts.WaterBodyKindPool:
			counts := []int32{0, int32(rows)}
			if sheet == sheetWater && p.x == 0 {
				counts = append(counts, int32(5*rows))
			}
			w = pool(p.id, Cell{p.x, 1, 1}, nil, counts, p.level)
		case contracts.WaterBodyKindSpring:
			w.InflowLitersPerTick = new(int64(1))
		}
		bodies = append(bodies, w)
	}
	slices.SortFunc(bodies, func(a, b contracts.WaterBody) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		row := z >= 1 && z <= rows
		switch {
		case y == 1 && row && x >= 1 && x <= 4:
			return bt.Dirt
		case inPit(x, z) && y == 1:
			return bt.Water
		case inPit(x, z) && y == 0, inPit(x, 1) && y == 1 && (z == 0 || z == rows+1):
			return bt.Stone
		case y == 1 && row && x == 6 && inPit(5, z):
			return bt.Stone
		case sheet == sheetWater && y == 2 && row && x <= 4:
			return bt.Water
		case sheet != sheetNone && y == 2 && x <= 5 && (z == 0 || z == rows+1 || x == 5 && row):
			return bt.Stone
		}
		return air
	}, bodies)
}

var bankBed = Cell{1, 1, 1}

// expectedBaseflow is the law: baseflowRate mL/h per mm of head above the
// level, per seepage face, the head difference counted up to 1,000 mm.
func expectedBaseflow(head, level, faces, dtMS int64) int64 {
	return baseflowRate * faces * min(1000, max(0, head-level)) * dtMS / millisPerHour
}

func TestBaseflowDrainsIntoAnIncisedChannel(t *testing.T) {
	for _, rows := range []int{1, 2} {
		s := bankWorld(t, rows, 200, 900, sheetNone, pitBody{"wb_channel", contracts.WaterBodyKindPool, 0, 900})
		head, opening := terrainPatch(t, s, bankBed).headMM(), s.WaterBudget()
		if head != 1000 {
			t.Fatalf("rows %d: head %d mm, want 1000", rows, head)
		}
		// Each row is one seepage face: the flow grows with the faces.
		want := expectedBaseflow(head, 900, int64(rows), millisPerHour)
		s.exchangeGroundwater(millisPerHour)
		b := s.WaterBudget()
		if want == 0 || b.GroundwaterToBodyML != want || b.GroundwaterML != opening.GroundwaterML-want || b.TransitML != want ||
			b.GroundwaterToSeaML != 0 || b.SeepageML != 0 || b.ResidualML != 0 {
			t.Fatalf("rows %d: want %d mL to the channel: %+v", rows, want, b)
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		// The liquid writer settles the credit: whole litres join the
		// channel, the change waits as film under its anchor.
		stepWaterWith(t, s, LiquidSystem{})
		a := s.WaterBudget()
		if a.TransitML != 0 || (a.FiniteML-b.FiniteML)+(a.FilmML-b.FilmML) != want || a.FiniteML-b.FiniteML != want/1000*1000 {
			t.Fatalf("rows %d: the channel did not gain %d mL: before %+v, after %+v", rows, want, b, a)
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBaseflowNeverFeedsASheet(t *testing.T) {
	// The sheet joins the pit: its contact with the bank bed's side is real,
	// but its level, 1,060 mm, lies above the bed's 1,000 mm top. The full
	// reserve's head is 1,100 mm. Only the seep, onto a bed under the sheet,
	// moves groundwater.
	sheet := bankWorld(t, 1, 200, 1000, sheetWater, pitBody{"wb_sheet", contracts.WaterBodyKindPool, 0, 1060})
	x := sheet.liquids.index
	if b := x.slotAt(Cell{0, 1, 1}); b == 0 || b != x.slotAt(Cell{1, 2, 1}) {
		t.Fatal("the sheet is not the pit's body")
	}
	if head := terrainPatch(t, sheet, bankBed).headMM(); head <= 1060 {
		t.Fatalf("head %d mm is not above the sheet", head)
	}
	opening := sheet.WaterBudget()
	sheet.exchangeGroundwater(millisPerHour)
	if b := sheet.WaterBudget(); b.GroundwaterToBodyML != 0 || b.TransitML != 0 || b.GroundwaterToSeaML != 0 ||
		b.GroundwaterML != opening.GroundwaterML-b.SeepageML || b.ResidualML != 0 {
		t.Fatalf("baseflow fed a sheet: %+v", b)
	}
	// The same ground with the level lowered below the bed's top drains.
	channel := bankWorld(t, 1, 200, 1000, sheetWalls, pitBody{"wb_sheet", contracts.WaterBodyKindPool, 0, 900})
	head := terrainPatch(t, channel, bankBed).headMM()
	channel.exchangeGroundwater(millisPerHour)
	if b := channel.WaterBudget(); b.GroundwaterToBodyML != expectedBaseflow(head, 900, 1, millisPerHour) || b.GroundwaterToBodyML == 0 {
		t.Fatalf("control: %+v", b)
	}
}

func TestBaseflowStopsAtTheBodyLevel(t *testing.T) {
	// A 1 mm reserve holds 250 mL per column: the full 1,000 mL raise the
	// head 1,000 mm, so its 200 mm above the channel are 200 mL, fewer than
	// one hour's rate. The head stops exactly at the level, below the bed
	// tops, so no seep follows.
	s := bankWorld(t, 1, 1, 1000, sheetNone, pitBody{"wb_channel", contracts.WaterBodyKindPool, 0, 900})
	if head := terrainPatch(t, s, bankBed).headMM(); head != 1100 || expectedBaseflow(head, 900, 1, millisPerHour) <= 200 {
		t.Fatalf("head %d mm, or the rate does not exceed the stock above the level", head)
	}
	for hour := range 3 {
		s.exchangeGroundwater(millisPerHour)
		head := terrainPatch(t, s, bankBed).headMM()
		if b := s.WaterBudget(); head != 900 || b.GroundwaterToBodyML != 200 || b.SeepageML != 0 || b.ResidualML != 0 {
			t.Fatalf("hour %d: head %d mm, %+v", hour, head, b)
		}
	}
	// A full head drains faster than a low one. A head at or below the
	// level drains nothing.
	var drained []int64
	for _, fill := range []int64{1000, 900, 800, 700} {
		s := bankWorld(t, 1, 200, fill, sheetNone, pitBody{"wb_channel", contracts.WaterBodyKindPool, 0, 900})
		head := terrainPatch(t, s, bankBed).headMM()
		s.exchangeGroundwater(millisPerHour)
		b := s.WaterBudget()
		if want := expectedBaseflow(head, 900, 1, millisPerHour); b.GroundwaterToBodyML != want || b.ResidualML != 0 {
			t.Fatalf("fill %d‰, head %d mm: %d mL, want %d", fill, head, b.GroundwaterToBodyML, want)
		}
		drained = append(drained, b.GroundwaterToBodyML)
	}
	if !(drained[0] > drained[1] && drained[1] > 0 && drained[2] == 0 && drained[3] == 0) {
		t.Fatalf("drained %v mL", drained)
	}
}

func TestBaseflowToTheSea(t *testing.T) {
	// The coast is a seepage face like a channel bank: the same head over
	// the same face sends the same water, to the sea instead of a pool.
	sea := bankWorld(t, 1, 200, 900, sheetNone, pitBody{"wb_sea", contracts.WaterBodyKindSea, 0, 900})
	channel := bankWorld(t, 1, 200, 900, sheetNone, pitBody{"wb_channel", contracts.WaterBodyKindPool, 0, 900})
	want := expectedBaseflow(1000, 900, 1, millisPerHour)
	for _, s := range []*State{sea, channel} {
		s.exchangeGroundwater(millisPerHour)
	}
	a, b := sea.WaterBudget(), channel.WaterBudget()
	if want == 0 || a.GroundwaterToSeaML != want || a.GroundwaterToBodyML != 0 || a.TransitML != 0 || a.ResidualML != 0 ||
		b.GroundwaterToBodyML != want || b.GroundwaterToSeaML != 0 || a.GroundwaterML != b.GroundwaterML {
		t.Fatalf("sea %+v, channel %+v", a, b)
	}
	if err := sea.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	// Sea lying on the bank, above its tops, takes nothing, even from a
	// full head above its level.
	flooded := bankWorld(t, 1, 200, 1000, sheetWater, pitBody{"wb_sea", contracts.WaterBodyKindSea, 0, 1060})
	if x := flooded.liquids.index; x.slotAt(Cell{0, 1, 1}) == 0 || x.slotAt(Cell{0, 1, 1}) != x.slotAt(Cell{1, 2, 1}) {
		t.Fatal("the sea does not cover the bank")
	}
	flooded.exchangeGroundwater(millisPerHour)
	if b := flooded.WaterBudget(); b.GroundwaterToSeaML != 0 || b.SeepageML != 0 || b.ResidualML != 0 {
		t.Fatalf("sea over the bank: %+v", b)
	}
}

func TestBaseflowIgnoresSprings(t *testing.T) {
	spring := bankWorld(t, 1, 200, 900, sheetNone, pitBody{"wb_spring", contracts.WaterBodyKindSpring, 0, 900})
	opening := spring.WaterBudget()
	spring.exchangeGroundwater(millisPerHour)
	if b := spring.WaterBudget(); b.GroundwaterML != opening.GroundwaterML || b.GroundwaterToBodyML != 0 || b.GroundwaterToSeaML != 0 ||
		b.SpringOutML != 0 || b.TransitML != 0 || b.ResidualML != 0 {
		t.Fatalf("a spring received baseflow: %+v", b)
	}
	// The same pit as a pool drains.
	pool := bankWorld(t, 1, 200, 900, sheetNone, pitBody{"wb_spring", contracts.WaterBodyKindPool, 0, 900})
	pool.exchangeGroundwater(millisPerHour)
	if b := pool.WaterBudget(); b.GroundwaterToBodyML == 0 {
		t.Fatalf("control: %+v", b)
	}
}

// Eligibility ignores the body's name. A channel that dried or split and
// refilled under a formed ID (wb_f…) drains its bank as its authored self
// did. A frozen channel, whose waterline is ice, does not.
func TestBaseflowFollowsTheOpeningWater(t *testing.T) {
	for _, tc := range []struct {
		name   string
		id     contracts.WaterBodyID
		frozen bool
	}{
		{"authored channel", "wb_channel", false},
		{"refilled under a formed ID", "wb_f000001", false},
		{"frozen channel", "wb_channel", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := bankWorld(t, 1, 200, 900, sheetNone, pitBody{tc.id, contracts.WaterBodyKindPool, 0, 900})
			if tc.frozen {
				s.liquids.Ice = []bodyIce{{Body: tc.id, Frozen: true}}
			}
			head, opening := terrainPatch(t, s, bankBed).headMM(), s.WaterBudget()
			var want int64
			if !tc.frozen {
				want = expectedBaseflow(head, 900, 1, millisPerHour)
			}
			s.exchangeGroundwater(millisPerHour)
			b := s.WaterBudget()
			if (want == 0) != tc.frozen || b.GroundwaterToBodyML != want || b.TransitML != want ||
				b.GroundwaterML != opening.GroundwaterML-want || b.SeepageML != 0 || b.ResidualML != 0 {
				t.Fatalf("want %d mL of baseflow: %+v", want, b)
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// pourOnLand makes cell (5, 1, 1), east of the bank's last bed and dry at
// the opening, a water cell of body id resting on a stone, adding the body
// at level 900 mm if the index lacks it: water the liquid step has since
// put on the ground.
func pourOnLand(t *testing.T, s *State, id contracts.WaterBodyID) {
	t.Helper()
	x, c := s.liquids.index, Cell{5, 1, 1}
	if s.bundle.liquidStart.slotAt(c) != 0 || x.slotAt(c) != 0 {
		t.Fatal("the cell held water at the opening")
	}
	if !s.volume.Set(c.X, c.Y-1, c.Z, bt.Stone) || !s.volume.Set(c.X, c.Y, c.Z, bt.Water) {
		t.Fatal("volume write")
	}
	b, ok := x.slotOf(id)
	if !ok {
		b = x.addBody(id, contracts.WaterBodyKindPool, bt.Water, 900, 1, c)
	}
	x.setSlot(c, b)
}

// Baseflow never feeds water standing on land. A sheet rain poured on the
// ground beside the bank touches the bed's side below its top, as a
// channel does, but it fills a cell that was air over dry ground at the
// opening. A channel that has spilled onto land receives through none of
// its faces, even its channel's own, while it stands there. A channel risen
// inside its banks, or widened into a cell dug out of its wall, is not on
// land.
func TestBaseflowNeverFeedsWaterOnLand(t *testing.T) {
	east := Cell{4, 1, 1}
	sheet := bankWorld(t, 1, 200, 900, sheetNone)
	pourOnLand(t, sheet, "wb_f000001")
	if x := sheet.liquids.index; x.slotAt(Cell{5, 1, 1}) == 0 || x.levelOf(x.slotAt(Cell{5, 1, 1})) >= x.bottom(east.Y+1) {
		t.Fatal("no sheet below the bank's top")
	}
	sheet.exchangeGroundwater(millisPerHour)
	if b := sheet.WaterBudget(); b.GroundwaterToBodyML != 0 || b.TransitML != 0 || b.ResidualML != 0 {
		t.Fatalf("baseflow fed a sheet on land: %+v", b)
	}
	// Control: the same water there at the opening is a channel.
	pit := bankWorld(t, 1, 200, 900, sheetNone, pitBody{"wb_east", contracts.WaterBodyKindPool, 5, 900})
	head := terrainPatch(t, pit, east).headMM()
	pit.exchangeGroundwater(millisPerHour)
	if b := pit.WaterBudget(); b.GroundwaterToBodyML == 0 || b.GroundwaterToBodyML != expectedBaseflow(head, 900, 1, millisPerHour) {
		t.Fatalf("control: %+v", b)
	}

	spilled := bankWorld(t, 1, 200, 900, sheetNone, pitBody{"wb_channel", contracts.WaterBodyKindPool, 0, 900})
	// A layer risen on the channel's own water is not land.
	risen := spilled.Clone()
	x, up := risen.liquids.index, Cell{0, 2, 1}
	if !risen.volume.Set(up.X, up.Y, up.Z, bt.Water) {
		t.Fatal("volume write")
	}
	x.setSlot(up, x.slotAt(Cell{0, 1, 1}))
	if risen.landBodies()[x.slotAt(up)] || spilled.liquids.index.slotAt(up) != 0 {
		t.Fatal("a channel risen inside its banks stands on land, or the clone wrote its parent")
	}
	// A channel widened into a dug cell is still incised: the cell was a
	// solid wall at the opening, not air over dry ground.
	dug := spilled.Clone()
	wall := Cell{0, 1, 0}
	if dug.bundle.start.At(wall.X, wall.Y, wall.Z) == air {
		t.Fatal("no wall beside the channel at the opening")
	}
	if !dug.volume.Set(wall.X, wall.Y-1, wall.Z, bt.Stone) || !dug.volume.Set(wall.X, wall.Y, wall.Z, bt.Water) {
		t.Fatal("volume write")
	}
	dx := dug.liquids.index
	dx.setSlot(wall, dx.slotAt(Cell{0, 1, 1}))
	if dug.landBodies()[dx.slotAt(wall)] {
		t.Fatal("a channel widened into a dug cell stands on land")
	}
	dugHead := terrainPatch(t, dug, bankBed).headMM()
	dug.exchangeGroundwater(millisPerHour)
	if b := dug.WaterBudget(); b.GroundwaterToBodyML != expectedBaseflow(dugHead, 900, 1, millisPerHour) {
		t.Fatalf("the widened channel: %+v", b)
	}
	pourOnLand(t, spilled, "wb_channel")
	if land := spilled.landBodies(); !land[spilled.liquids.index.slotAt(Cell{0, 1, 1})] {
		t.Fatal("the spilled channel does not stand on land")
	}
	spilled.exchangeGroundwater(millisPerHour)
	if b := spilled.WaterBudget(); b.GroundwaterToBodyML != 0 || b.TransitML != 0 || b.ResidualML != 0 {
		t.Fatalf("baseflow fed a channel on land: %+v", b)
	}
}

// Two pools beside one bank, too little water above their levels for both,
// share a fraction of an allowance and a credit the liquid writer has not
// settled at the checkpoint.
func TestBaseflowDeterminism(t *testing.T) {
	west := pitBody{"wb_west", contracts.WaterBodyKindPool, 0, 900}
	east := pitBody{"wb_east", contracts.WaterBodyKindPool, 5, 800}
	bank := func() *State { return bankWorld(t, 1, 1, 900, sheetNone, west, east) }
	// The first water step binds the kernel schedule a checkpoint carries.
	run := func(s *State) {
		stepWaterWith(t, s, LiquidSystem{})
		s.exchangeGroundwater(39600)
		s.exchangeGroundwater(millisPerHour)
		stepWaterWith(t, s, LiquidSystem{})
		s.exchangeGroundwater(millisPerHour)
	}
	a, b, parent := bank(), bank(), bank()
	before := mustHash(t, parent)
	c := parent.Clone()
	for _, s := range []*State{a, b, c} {
		run(s)
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	if mustHash(t, a) != mustHash(t, b) || mustHash(t, a) != mustHash(t, c) || mustHash(t, parent) != before {
		t.Fatal("identical runs diverged, or a clone wrote its parent")
	}
	// Together they take the 200 mL above the east pool's 800 mm. The east
	// pool, first by ID, leaves the head at its level, below the west pool's.
	if b := a.WaterBudget(); b.GroundwaterToBodyML != 200 || terrainPatch(t, a, bankBed).headMM() != 800 {
		t.Fatalf("shares: %+v", b)
	}

	s := bank()
	stepWaterWith(t, s, LiquidSystem{})
	s.exchangeGroundwater(39600)
	// Each pool's share, in body ID order: east first. An hour later the
	// east pool has taken 195 mL and the west 5, the head at the east's level.
	want := []poolCredit{{"wb_east", 8}, {"wb_west", 5}}
	if p := terrainPatch(t, s, bankBed); p.GroundRates.Base == 0 || !slices.Equal(s.fields.PoolRain, want) {
		t.Fatalf("no fraction pending (%d) or credits %+v, want %+v", p.GroundRates.Base, s.fields.PoolRain, want)
	}
	h := s.Clone()
	h.exchangeGroundwater(millisPerHour - 39600)
	if want := []poolCredit{{"wb_east", 195}, {"wb_west", 5}}; !slices.Equal(h.fields.PoolRain, want) {
		t.Fatalf("credits after an hour %+v, want %+v", h.fields.PoolRain, want)
	}
	r := requireRestores(t, s, "mid-allowance baseflow")
	for _, w := range []*State{s, r} {
		w.exchangeGroundwater(millisPerHour)
		stepWaterWith(t, w, LiquidSystem{})
		w.exchangeGroundwater(millisPerHour)
		if err := w.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	if mustHash(t, s) != mustHash(t, r) || mustHash(t, s) != mustHash(t, a) {
		t.Fatal("baseflow diverged across the checkpoint")
	}
}
