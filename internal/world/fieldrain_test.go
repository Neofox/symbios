package world

import (
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world/ckpttest"
)

func rainColumns(t *testing.T, kind contracts.WaterBodyKind) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	boundary := contracts.WaterBody{ID: "wb_fixed", Kind: kind, Anchor: blockPos(6, 2, 2), LevelMm: 1375, Falls: []contracts.WaterFall{}}
	if kind == contracts.WaterBodyKindSpring {
		inflow := int64(40)
		boundary.InflowLitersPerTick = &inflow
	}
	return liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if z == 2 {
			switch {
			case y == 1 && (x == 1 || x == 2 || x == 3 || x == 6):
				return bt.Dirt
			case y == 2 && (x == 2 || x == 3 || x == 6):
				return bt.Water
			case y == 4 && x == 3:
				return bt.Plank
			}
		}
		return air
	}, []contracts.WaterBody{boundary, pool("wb_pool", Cell{2, 2, 2}, nil, []int32{0, 0, 2}, 1250)})
}

func TestW3RainPartition(t *testing.T) {
	for _, kind := range []contracts.WaterBodyKind{contracts.WaterBodyKindSea, contracts.WaterBodyKindSpring} {
		t.Run(string(kind), func(t *testing.T) {
			s := rainColumns(t, kind)
			in := LiquidInput{ID: "garden", Material: "water", Area: ColumnArea{X0: 2, X1: 2, Z0: 2, Z1: 2}, MmPerStep: 4}
			if err := s.SetLiquidInputs([]LiquidInput{in}); err != nil {
				t.Fatal(err)
			}
			holdRain(s, [4]int{6})
			s.Tick = 5
			s.weather.Regions[0].RainRemainder = 3_597_000
			before := s.BlockSummary()
			RainSystem{}.Step(s, &StepOutput{})
			bed, deck := Cell{3, 1, 2}, Cell{3, 4, 2}
			under, _ := s.FieldAt(bed)
			b := s.WaterBudget()
			if b.AdmittedRainML != 750 || b.ExcludedRainML != 250 || under.FilmML != 0 {
				t.Fatalf("admitted %d, excluded %d, under deck %d, want 750, 250, 0 mL", b.AdmittedRainML, b.ExcludedRainML, under.FilmML)
			}
			if b.FilmML != 500 || b.TransitML != 250 || b.FiniteML != 125_000 || b.ResidualML != 0 {
				t.Fatalf("unflushed rain: %+v", b)
			}
			if !slices.Equal(s.LiquidInputs(), []LiquidInput{in}) || s.BlockSummary() != before {
				t.Fatalf("changed inputs or blocks: %v", s.LiquidInputs())
			}
			for _, c := range []Cell{{1, 1, 2}, deck} {
				if got, ok := s.FieldAt(c); !ok || got.FilmML != 250 {
					t.Fatalf("land at %v got %+v", c, got)
				}
			}
			h := mustHash(t, s)
			// A liquid settlement may edit detached pool credits in place.
			discarded := s.Clone()
			discarded.fields.detach()
			discarded.fields.PoolRain[0].ML--
			if h != mustHash(t, s) {
				t.Fatal("discarded credit debit changed its source")
			}
			for _, next := range []*State{s.Clone(), requireRestores(t, s, "rain on bridge")} {
				stampTerrain(t, next, cellWrite{C: deck, M: air})
				if below, ok := next.FieldAt(bed); !ok || below.FilmML != 250 || below.DepthMM != 250 || next.WaterBudget() != b {
					t.Fatalf("dig lost or duplicated catch: %+v, %+v", below, next.WaterBudget())
				}
				next.admitRain(contracts.WeatherRegionNorthwest, 1)
				if got := next.WaterBudget(); got.TransitML != 750 || got.FilmML != 750 || got.ExcludedRainML != 500 {
					t.Fatalf("rain after removing bridge: %+v", got)
				}
				if err := next.CheckFieldBalances(); err != nil {
					t.Fatal(err)
				}
			}
			if h != mustHash(t, s) {
				t.Fatal("staged edit changed source")
			}
		})
	}
}

func TestW3RainExternalAndFieldLedger(t *testing.T) {
	m, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case y == 1:
			return bt.Dirt
		case y == 2 && x == 2 && z == 2:
			return bt.Water
		case y == 2:
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{pool("wb_pool", Cell{2, 2, 2}, nil, []int32{0, 0, 1}, 1200)})
	in := LiquidInput{ID: "garden", Material: "water", Area: ColumnArea{X0: 2, X1: 2, Z0: 2, Z1: 2}, MmPerStep: 4}
	if err := s.SetLiquidInputs([]LiquidInput{in}); err != nil {
		t.Fatal(err)
	}
	holdRain(s, [4]int{6})
	s.weather.Regions[0].RainRemainder = 3_597_000
	step := scheduledSteps(t, s, RainSystem{}, LiquidSystem{})
	for range 5 {
		step()
	}
	if b := s.WaterBudget(); b.OtherInputsML != 1000 || b.OpeningFiniteML != 50_000 || b.FiniteML != 51_000 || b.AdmittedRainML != 16_000 || b.TransitML != 0 || b.FilmML != 16_000 || runoffFilm(t, s, Cell{2, 1, 2}) != 250 {
		t.Fatalf("weather counted with external input: %+v", b)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	ledger := &s.liquids.runs[0].ledger
	ledger.FieldIn = 1
	if s.WaterBudget().ResidualML != 0 || s.CheckFieldBalances() == nil {
		t.Fatal("external balance hid bad finite ledger")
	}
	ledger.FieldOut = 1
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	r := requireRestores(t, s, "matched field directions")
	if got := r.WaterBudget(); got.FieldInML != 1000 || got.FieldOutML != 1000 {
		t.Fatalf("field ledger: %+v", got)
	}
}

func TestW3RainFractionsAndPending(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterCapacityMm, m.Soil.GroundwaterInitialFillPermille = 1, 3
	m.Soil.Profiles[0].CapacityMm, m.Soil.Profiles[0].InitialFillPermille = 1, 3
	bed := Cell{1, 1, 1}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if (Cell{x, y, z}) == bed {
			return bt.Dirt
		}
		return air
	}, nil)
	p := terrainPatch(t, s, bed)
	p.Zones[0].InfiltrationRemainder = millisPerHour - 1
	p.Zones[0].DrainageCarryML = 1
	b := s.WaterBudget()
	if b.OpeningML != 1 || b.OpeningRemainderUL != 500 || b.CreditedFractionsML != 1 || b.ResidualML != 0 || b.ResidualUL != 0 {
		t.Fatalf("two credited 750 µL residues: %+v", b)
	}
	s.admitRain(contracts.WeatherRegionNorthwest, 1)
	stampTerrain(t, s, cellWrite{C: bed, M: air})
	s = requireRestores(t, s, "fractional opening fell from last support")
	if got := s.WaterBudget(); got.PendingML != 251 || got.FilmML != 251 || got.ResidualML != 0 || got.ResidualUL != 0 {
		t.Fatalf("unsupported catch: %+v", got)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	s.fields.Pending[0].FilmRemainderUL--
	if s.CheckFieldBalances() == nil {
		t.Fatal("one lost microlitre did not fail balance")
	}
}

// One patch crosses the weather seam at x=8. Its two regions must debit
// separate pulse offsets while sharing a single wake-up and terrain page.
func TestW3RainFlush(t *testing.T) {
	m, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, fieldTestFill, nil)
	left, right := Cell{7, 1, 2}, Cell{8, 1, 2}
	key := s.bundle.fields.patchKey(left.X, left.Z)
	i, _ := s.fields.patchIndex(key)
	s.fields.setActive(key, false)
	s.admitRain(contracts.WeatherRegionNorthwest, 1)
	s.admitRain(contracts.WeatherRegionNortheast, 3)
	check := func(next *State) {
		t.Helper()
		if a, _ := next.FieldAt(left); a.FilmML != 250 {
			t.Fatalf("west of seam: %+v", a)
		}
		if b, _ := next.FieldAt(right); b.FilmML != 750 {
			t.Fatalf("east of seam: %+v", b)
		}
		if b := next.WaterBudget(); b.FilmML != 64_000 || b.AdmittedRainML != 64_000 || b.ResidualML != 0 {
			t.Fatalf("seam catch: %+v", b)
		}
	}
	h := mustHash(t, s)
	check(s)
	if len(s.fields.Patches[i].Beds) != 0 || mustHash(t, s) != h {
		t.Fatal("pulse admission or sampling materialized land rain")
	}
	stage := s.Clone()
	stage.flushPatchRain(i)
	stage.flushPatchRain(i)
	if !slices.Contains(stage.fields.Active, key) {
		t.Fatal("rain left sleeping receiver idle")
	}
	check(stage)
	r := requireRestores(t, stage, "partial rain flush")
	for _, next := range []*State{stage, r} {
		next.flushRain()
		check(next)
		after := mustHash(t, next)
		next.flushRain()
		if next.fields.unflushedML != 0 || mustHash(t, next) != after {
			t.Fatal("repeat flush changed fields")
		}
	}
	if mustHash(t, stage) != mustHash(t, r) || mustHash(t, s) != h {
		t.Fatal("flush leaked or diverged")
	}
}

func TestW3RainCheckpoint(t *testing.T) {
	build := func() *State {
		s := rainColumns(t, contracts.WaterBodyKindSea)
		s.admitRain(contracts.WeatherRegionNorthwest, 1)
		return s
	}
	for _, tc := range []struct {
		name   string
		change func(*State)
	}{
		{"lost pool credit", func(s *State) { s.fields.PoolRain[0].ML-- }},
		{"fixed receiver", func(s *State) { s.fields.PoolRain[0].Body = "wb_fixed" }},
		{"duplicate receiver", func(s *State) { s.fields.PoolRain = []poolCredit{{"wb_pool", 125}, {"wb_pool", 125}} }},
		{"future offset", func(s *State) { s.fields.editPatch(0).AppliedMM[0] = 2 }},
		{"negative depth", func(s *State) { s.fields.RainMM[3] = -1 }},
		{"negative counter", func(s *State) { s.fields.ExcludedRainML = -1 }},
		{"missing field debit", func(s *State) { s.liquids.runs[0].ledger.FieldIn++ }},
		{"negative transfers", func(s *State) { s.liquids.runs[0].ledger.FieldIn = -1; s.liquids.runs[0].ledger.FieldOut = -1 }},
		{"duplicate external input", func(s *State) {
			in := LiquidInput{ID: "weather.northwest", Area: s.weatherArea(0), Material: "water", MmPerStep: 1}
			s.liquids.inputs = []LiquidInput{in, in}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := build()
			tc.change(s)
			b, err := s.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpoint(b, s.bundle); err == nil {
				t.Fatal("accepted invalid rain checkpoint")
			}
		})
	}
	s := build()
	b, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []string{"", `,"fieldOut":null`} {
		parts := ckpttest.Read(t, b)
		bad := strings.Replace(string(parts["liquids"]), `,"fieldOut":0`, replacement, 1)
		parts["liquids"] = []byte(bad)
		if _, err := RestoreCheckpoint(parts.Frame(t), s.bundle); err == nil {
			t.Error("accepted missing or null liquid field counter")
		}
	}
}

func TestW3RainReservations(t *testing.T) {
	s := rainColumns(t, contracts.WaterBodyKindSpring)
	s.admitRain(contracts.WeatherRegionNorthwest, 1)
	before := mustHash(t, s)
	var held fieldReservations
	pool := mustSlot(t, s, "wb_pool")
	if s.reserveLiquidML(&held, mustSlot(t, s, "wb_fixed"), 500) != 0 ||
		s.reserveLiquidML(&held, pool, 124_900) != 124_900 ||
		s.reserveLiquidML(&held, pool, 500) != 100 || s.reserveLiquidML(&held, pool, 1) != 0 {
		t.Fatal("reserved fixed supply, uncommitted rain, or the same water twice")
	}
	if before != mustHash(t, s) {
		t.Fatal("reservation moved source water")
	}
}

// A pre-existing pulse is still waiting when the separating wall is cut.
// Merging re-labels cells outside the write batch, including covered water.
func TestW3RainMerge(t *testing.T) {
	// Zero keeps the finite target. At 1200 mm the sea ties wb_b.
	for _, seaLevel := range []int64{0, 1200, 1201, 1400} {
		m, cat := fieldTestInputs(t)
		target := pool("wb_a", Cell{2, 2, 2}, nil, []int32{0, 0, 1}, 1400)
		if seaLevel != 0 {
			target.LevelMm = seaLevel
			target.Kind, target.VolumeLiters = contracts.WaterBodyKindSea, nil
		}
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			switch {
			case y == 1:
				return bt.Dirt
			case y == 2 && z == 2 && (x == 2 || x == 4 || x == 5):
				return bt.Water
			case y == 2:
				return bt.Stone
			case y == 4 && z == 2 && x == 5:
				return bt.Plank
			}
			return air
		}, []contracts.WaterBody{target, pool("wb_b", Cell{4, 2, 2}, nil, []int32{0, 0, 2}, 1200)})
		s.admitRain(contracts.WeatherRegionNorthwest, 1)
		stampTerrain(t, s, cellWrite{C: Cell{3, 2, 2}, M: air})
		e := flowOf(t, s, stepWaterWith(t, s, LiquidSystem{}))
		if err := s.StampBlocks(2, e); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_b"}) {
			t.Fatalf("merge: %+v", e.Water)
		}
		r := requireRestores(t, s, "rain through merge")
		for _, next := range []*State{s, r} {
			next.admitRain(contracts.WeatherRegionNorthwest, 1)
			// Three 250 mL films run directly to a low sea. With a
			// higher sea they first join 250 mL of open rain at wb_b.
			// The merge then carries the extra litre into the sea.
			b := next.WaterBudget()
			switch {
			case seaLevel == 0:
				if b.TransitML != 750 || b.FilmML != 30_250 || b.ExcludedRainML != 0 || b.FieldInML != 1000 || b.FiniteML != 201000 {
					t.Fatalf("rain at pool merge: %+v", b)
				}
			case seaLevel <= 1200:
				if b.LiquidToSeaML != 100_750 || b.SurfaceToSeaML != 750 || b.TransitML != 0 || b.FilmML != 30_250 || b.ExcludedRainML != 1000 || b.FieldInML != 0 {
					t.Fatalf("direct rain at sea level %d: %+v", seaLevel, b)
				}
			default:
				if b.LiquidToSeaML != 101_000 || b.SurfaceToSeaML != 0 || b.TransitML != 0 || b.FilmML != 30_000 || b.ExcludedRainML != 1000 || b.FieldInML != 1000 {
					t.Fatalf("merged rain at sea level %d: %+v", seaLevel, b)
				}
			}
			if err := next.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		}
		if mustHash(t, s) != mustHash(t, r) {
			t.Fatal("restored exposure diverged")
		}
	}
}

func TestW3RainRejectedWrite(t *testing.T) {
	s := rainColumns(t, contracts.WaterBodyKindSea)
	s.admitRain(contracts.WeatherRegionNorthwest, 1)
	other := s.Clone()
	before := mustHash(t, s)
	if changes := s.applyCells([]cellWrite{{C: Cell{1, 1, 2}, M: ^uint16(0)}}); len(changes) != 0 || mustHash(t, s) != before {
		t.Error("invalid material flushed the deferred rain")
	}
	for _, state := range []*State{s, other} {
		state.admitRain(contracts.WeatherRegionNorthwest, 1)
	}
	if mustHash(t, s) != mustHash(t, other) || s.WaterBudget() != other.WaterBudget() {
		t.Fatal("rejection changed the next rain pulse")
	}
}
