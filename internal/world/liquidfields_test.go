package world

import (
	"fmt"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// Every actual flow has one wire-valid event, and every exchange leaves
// both the independent field sum and the per-liquid total balanced.
func fieldWaterStep(t *testing.T, s *State, sys LiquidSystem) *contracts.BlocksChangedEvent {
	t.Helper()
	out := stepWaterWith(t, s, sys)
	var e *contracts.BlocksChangedEvent
	if len(out.Events) > 0 {
		e = flowOf(t, s, out)
		if len(e.Changes)+len(e.Water.Bodies)+len(e.Water.Removed) == 0 {
			t.Fatal("empty flow")
		}
		if err := s.StampBlocks(contracts.EventSeq(s.BlocksRevision()+1), e); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestW3PoolLifecycle(t *testing.T) {
	s := soilWorldIn(t, 0, 0, 0, false, true)
	bed := Cell{1, 1, 1}
	s.weather.Regions[0].HumidityPermille = 1000
	s.admitRain(contracts.WeatherRegionNorthwest, 124)
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	if fieldWaterStep(t, s, LiquidSystem{}) != nil || s.volume.Wet(1, 1, 1) || runoffFilm(t, s, bed) != 31000 {
		t.Fatal("31 L changed the terrain")
	}
	bodiesAt31 := len(s.volume.Water())
	s.admitRain(contracts.WeatherRegionNorthwest, 4)
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	e := fieldWaterStep(t, s, LiquidSystem{})
	bodiesAt32 := len(s.volume.Water())
	if !(bodiesAt31 == 0 && bodiesAt32 == 1) {
		t.Fatalf("bodies at 31 L and 32 L = %d, %d", bodiesAt31, bodiesAt32)
	}
	if e == nil || !s.volume.Wet(1, 1, 1) || runoffFilm(t, s, bed) != 0 {
		t.Fatal("promotion lost contact, retained film or missed the flow")
	}
	requirePool(t, s, "wb_f000001", 32, 1128, map[int]int32{2: 1})
	requireLedger(t, s, 0)
	if got := s.requestBedWater(bed, 1000); got != 1000 {
		t.Fatalf("got %d", got)
	}
	fieldWaterStep(t, s, LiquidSystem{})
	requirePool(t, s, "wb_f000001", 31, 1124, map[int]int32{2: 1})
	if !s.volume.Wet(1, 1, 1) || s.WaterBudget().SoilML != 1000 {
		t.Fatal("reversal below the formation depth lost contact")
	}
	requireLedger(t, s, 0)
	requireRestores(t, s, "reversal")
}

func TestW3LastLitre(t *testing.T) {
	s := soilWorld(t, 0, 3, 1, false)
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	before := mustHash(t, s)
	discard := s.Clone()
	e := flowOf(t, discard, stepWaterWith(t, discard, LiquidSystem{}))
	if discard.StampBlocks(0, e) == nil || before != mustHash(t, s) {
		t.Fatal("refused commit changed source")
	}
	bindTestKernel(t, s, LiquidSystem{}, ActionSystem{})
	r := requireRestores(t, s, "last litre reserved")
	for _, next := range []*State{s, r} {
		e := fieldWaterStep(t, next, LiquidSystem{})
		b := next.WaterBudget()
		if e == nil || len(e.Water.Removed) != 1 || len(next.volume.Water()) != 0 || next.volume.Wet(1, 1, 1) ||
			b.SoilML != 750 || b.OpenEvaporationML != 200 || b.FilmML != 50 || b.FieldOutML != 1000 || len(next.fields.Withdrawals) != 0 {
			t.Fatalf("last litre spent incorrectly: %+v, %+v", b, e)
		}
		requireLedger(t, next, 1)
		requireRestores(t, next, "drained")
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("last litre replay diverged")
	}
}

// 16×16 isolated one-litre pools leave no free slot. A separate dry
// hollow can hold two layers, with an unobstructed approach from above.
func fieldFullTable(t *testing.T, plants ...contracts.Entity) (*State, Cell) {
	t.Helper()
	m, cat := liquidTestInputs(t, 64, 16, 64, bt.Rules(64, 16, 64).Materials)
	template, _ := fieldTestInputs(t)
	m.Climate, m.Soil = template.Climate, template.Soil
	m.Soil.GroundwaterInitialFillPermille = 0
	m.Soil.Profiles[0].InitialFillPermille = 0
	m.Soil.Profiles[0].InfiltrationMmPerHour = 1
	var bodies []contracts.WaterBody
	for i := 0; i < 256; i++ {
		bodies = append(bodies, pool(contracts.WaterBodyID(fmt.Sprintf("wb_p%03d", i)), Cell{i % 16 * 2, 2, i / 16 * 2}, nil, []int32{0, 0, 1}, 1004))
	}
	bed := Cell{40, 1, 40}
	if len(plants) > 0 {
		seedTestPlants(t, &m, plants)
	}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case x == bed.X && z == bed.Z && y == 1:
			return bt.Dirt
		case x == bed.X && z == bed.Z && y > 1:
			return air
		case x < 32 && z < 32 && x%2 == 0 && z%2 == 0 && y == 2:
			return bt.Water
		case y <= 3:
			return bt.Stone
		}
		return air
	}, bodies, plants...)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	return s, bed
}

func TestW3FullTable(t *testing.T) {
	s, bed := fieldFullTable(t)
	p := terrainPatch(t, s, bed)
	p.Beds = []bedBalance{{Bed: bed, FilmML: 160450}}
	s.fields.AdmittedRainML += 160450
	s.seedSurface()
	if fieldWaterStep(t, s, LiquidSystem{}) != nil {
		t.Fatal("full table fabricated a flow")
	}
	tick := s.LabTickReading()
	d := tick.Delay
	if !tick.CapacityLimited || tick.MaxWaitTicks != 0 || d == nil || d.Bed != bed ||
		d.Since != s.Tick || d.Bodies != maxLiquidBodies || d.FilmUL != 160450000 ||
		d.CommittedDepthMM != 0 || d.ProjectedDepthMM != 640 {
		t.Fatalf("first denied writer tick %d: %+v", s.Tick, d)
	}
	pendingBeforeML := s.WaterBudget().PendingML
	if pendingBeforeML != 160450 {
		t.Fatalf("full table holds %d mL", pendingBeforeML)
	}
	feet := Cell{40, 2, 40}
	s.weather.Regions[3].HumidityPermille = 0
	s.weather.Regions[3].TemperatureDeciC = 300
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	fieldWaterStep(t, s, LiquidSystem{})
	b := s.WaterBudget()
	sample, _ := s.FieldAt(bed)
	if sample.PendingML != 160000 || sample.PendingDepthMM != 640 || sample.DepthMM != 0 || sample.ExposureDepthMM() != 640 || sample.WaitTicks != 5 || b.MaxWaitTicks != 5 || !b.CapacityLimited {
		t.Fatalf("pending depth, route and age: %+v, %+v", sample, b)
	}
	lostML := b.InfiltrationML + b.FilmEvaporationML
	if lostML != 450 || b.PendingML != 160000 || s.volume.Wet(40, 1, 40) || !blockNav(t, s).Standable(feet) {
		t.Fatalf("waiting film: %+v", b)
	}
	r := requireRestores(t, s, "deferred promotion")
	for _, next := range []*State{s, r} {
		if n := next.beginSoilPass().reserve(Cell{0, 2, 0}, nil, 1000); n != 1000 {
			t.Fatalf("draining slot: %d", n)
		}
		for range 3 {
			fieldWaterStep(t, next, LiquidSystem{})
		}
		promotedML := next.WaterBudget().FieldInML
		fieldWaterStep(t, next, LiquidSystem{})
		duplicateCredits := next.WaterBudget().FieldInML - promotedML
		if !(pendingBeforeML-lostML == promotedML && duplicateCredits == 0) || blockNav(t, next).Standable(feet) ||
			!next.volume.Wet(40, 1, 40) || len(next.volume.Water()) != 256 || next.WaterBudget().PendingML != 0 {
			t.Fatalf("pending %d, lost %d, promoted %d, duplicate %d, standable %t, wet %t, bodies %d, pending now %d", pendingBeforeML, lostML, promotedML, duplicateCredits, blockNav(t, next).Standable(feet), next.volume.Wet(40, 1, 40), len(next.volume.Water()), next.WaterBudget().PendingML)
		}
		requirePool(t, next, "wb_f000001", 160, 1640, map[int]int32{2: 1, 3: 1})
		requireLedger(t, next, 256)
		if b := next.WaterBudget(); b.MaxWaitTicks != 0 || b.CapacityLimited {
			t.Fatal("cleared hold still affecting access")
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("deferred promotion replay diverged")
	}
}

func TestW3FullTableOvertop(t *testing.T) {
	s, bed := fieldFullTable(t)
	// Open a saddle 500 mm over the floor to a second hollow.
	outlet := Cell{42, 1, 40}
	stampTerrain(t, s,
		cellWrite{C: Cell{41, 3, 40}, M: air},
		cellWrite{C: Cell{42, 3, 40}, M: air}, cellWrite{C: Cell{42, 2, 40}, M: air})
	p := terrainPatch(t, s, bed)
	p.Beds = []bedBalance{{Bed: bed, FilmML: 160000}}
	s.fields.AdmittedRainML += 160000
	s.seedSurface()
	fieldWaterStep(t, s, LiquidSystem{})
	if runoffFilm(t, s, bed) != 125000 || runoffFilm(t, s, outlet) != 35000 || s.WaterBudget().PendingML != 160000 || s.WaterBudget().CapacityLimited {
		t.Fatalf("waiting film did not overflow: %+v", s.WaterBudget())
	}
	r := requireRestores(t, s, "overtopped with no spare body")
	for range 5 {
		staged := s.Clone()
		fieldWaterStep(t, staged, LiquidSystem{})
		if staged.fields.owner != nil {
			t.Fatal("a quiet full-table retry copied the patch directory")
		}
		s = staged
		fieldWaterStep(t, r, LiquidSystem{})
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("blocked restart changed future")
	}
}

// The bed lies in a well (soilWorldIn), so its pool has no lip (liquids
// law 10). The well's four walls rise to the ceiling: each top catches the
// same rain as a film with no downhill edge, which evaporates on its own.
func TestW3PoolDryAndRevive(t *testing.T) {
	s := soilWorldIn(t, 0, 0, 0, false, true)
	k, err := NewKernel(s, []System{RainSystem{}, SoilSystem{}, LiquidSystem{}})
	if err != nil {
		t.Fatal(err)
	}
	// Isolate the kernel's real soil and liquid cadences under
	// constant local heat, dry air and measured rain.
	s.admitRain(contracts.WeatherRegionNorthwest, 129)
	admitted := s.WaterBudget().AdmittedRainML
	var formed contracts.WaterBodyID
	sawFilm := false
	for range 3000 * 2100 {
		out, err := k.Step(s)
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Events) > 0 {
			e := flowOf(t, s, out)
			if err := s.StampBlocks(contracts.EventSeq(s.BlocksRevision()+1), e); err != nil {
				t.Fatal(err)
			}
		}
		if s.Tick%3000 != 0 {
			continue
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		b := s.WaterBudget()
		if b.FiniteML > 0 && formed == "" {
			formed = s.volume.Water()[0].ID
		}
		if film := runoffFilm(t, s, Cell{1, 1, 1}); b.FiniteML == 0 && film > 0 && film < 50 {
			sawFilm = true
		}
		if b.StoredML == 0 {
			break
		}
	}
	b := s.WaterBudget()
	if formed == "" || !sawFilm || b.StoredML != 0 || admitted != 5*32250 || b.OpenEvaporationML+b.FilmEvaporationML != admitted || s.volume.Wet(1, 1, 1) || len(s.volume.Water()) > 0 {
		t.Fatalf("evaporation stopped at tick %d: %+v, formed %q, final film seen %t", s.Tick, b, formed, sawFilm)
	}
	s.admitRain(contracts.WeatherRegionNorthwest, 129)
	for range 3000 {
		out, err := k.Step(s)
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Events) > 0 {
			e := flowOf(t, s, out)
			if err := s.StampBlocks(contracts.EventSeq(s.BlocksRevision()+1), e); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(s.volume.Water()) != 1 || s.volume.Water()[0].ID == formed || !s.volume.Wet(1, 1, 1) || s.WaterBudget().AdmittedRainML != 2*admitted {
		t.Fatal("failed to revive once with fresh identity")
	}
	requireLedger(t, s, 0)
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
}

func TestW3PoolSharedStock(t *testing.T) {
	s := soilWorld(t, 0, 24, 2, false)
	requireSoilStep(t, s.exchangeSoil(300000))
	fieldWaterStep(t, s, LiquidSystem{})
	if b := s.WaterBudget(); b.FiniteML != 0 || b.SoilML != 1000 || b.FieldOutML != 1000 || b.FilmML != 0 || b.OpenEvaporationML != 0 || s.volume.Wet(1, 1, 1) || s.volume.Wet(2, 1, 1) {
		t.Fatalf("two beds spent the last litre twice: %+v", b)
	}
	requireRestores(t, s, "two beds shared the final litre")
}

func floorWater(t *testing.T, liters int64) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if x == 1 && y == 0 && z == 1 {
			return bt.Water
		}
		return air
	}, []contracts.WaterBody{pool("wb_floor", Cell{1, 0, 1}, nil, []int32{1}, 4*liters)})
	s.weather.Regions[0].HumidityPermille = 0
	s.weather.Regions[0].TemperatureDeciC = 300
	return s
}

func TestW3PoolDryFloor(t *testing.T) {
	s := floorWater(t, 1)
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	fieldWaterStep(t, s, LiquidSystem{})
	if b := s.WaterBudget(); len(s.volume.Water()) != 0 || s.at(Cell{1, 0, 1}) != air || b.OpenEvaporationML != 200 || b.FilmML != 800 {
		t.Fatalf("floor layer did not drain into an 800 mL film: %+v", b)
	}
	r := requireRestores(t, s, "floor film")
	for _, next := range []*State{s, r} {
		for hour := int64(1); hour <= 4; hour++ {
			requireSoilStep(t, next.exchangeSoil(millisPerHour))
			if fieldWaterStep(t, next, LiquidSystem{}) != nil {
				t.Fatal("evaporating floor film produced a flow")
			}
			if b := next.WaterBudget(); b.PendingML != 0 || b.FilmML != 800-200*hour || b.FilmEvaporationML != 200*hour || b.StoredML != b.FilmML {
				t.Fatalf("hour %d after drainage: %+v", hour, b)
			}
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("physical floor evaporation diverged after restore")
	}
}

func TestW3PoolFloorRain(t *testing.T) {
	s := floorWater(t, 1)
	pulse := func(next *State) {
		next.admitRain(contracts.WeatherRegionNorthwest, 1)
		fieldWaterStep(t, next, LiquidSystem{})
	}
	pulse(s)
	pulse(s)
	if b := s.WaterBudget(); b.FiniteML != 1000 || b.FilmML != 500 {
		t.Fatalf("two quarter-litre pulses: %+v", b)
	}
	r := requireRestores(t, s, "floor rain")
	for _, next := range []*State{s, r} {
		pulse(next)
		pulse(next)
		if b := next.WaterBudget(); b.FiniteML != 2000 || b.FilmML != 0 || b.FieldInML != 1000 || b.AdmittedRainML != 1000 {
			t.Fatalf("four quarter-litre pulses: %+v", b)
		}
		for range 2 {
			requireSoilStep(t, next.exchangeSoil(millisPerHour))
			fieldWaterStep(t, next, LiquidSystem{})
		}
		if b := next.WaterBudget(); b.FiniteML != 1000 || b.FilmML != 600 || b.OpenEvaporationML != 400 || b.FilmEvaporationML != 0 || b.FieldOutML != 1000 {
			t.Fatalf("floor film and liquid must share a single demand: %+v", b)
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("physical floor rain diverged after restore")
	}
}

func TestW3PoolFloorCover(t *testing.T) {
	s := floorWater(t, 1)
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	fieldWaterStep(t, s, LiquidSystem{})
	stampTerrain(t, s, cellWrite{C: Cell{1, 3, 1}, M: bt.Plank})
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	if b := s.WaterBudget(); b.FilmML != 750 || b.FilmEvaporationML != 50 {
		t.Fatalf("sheltered floor film: %+v", b)
	}
	stampTerrain(t, s, cellWrite{C: Cell{1, 0, 1}, M: bt.Stone}, cellWrite{C: Cell{1, 1, 1}, M: bt.Stone})
	r := requireRestores(t, s, "floor covered by contiguous fill")
	if sample, ok := r.FieldAt(Cell{1, 1, 1}); !ok || sample.FilmML != 750 || r.WaterBudget().FilmML != 750 {
		t.Fatalf("fill must lift the film onto the new support: %+v", sample)
	}
}

func TestW3PoolFloorCarry(t *testing.T) {
	s := floorWater(t, 1)
	// Each nine seconds adds half a millilitre of demand. The same
	// surface must carry that rate through the last cell and restart.
	requireSoilStep(t, s.exchangeSoil(millisPerHour+9000))
	fieldWaterStep(t, s, LiquidSystem{})
	original := mustHash(t, s)
	clone, restored := s.Clone(), requireRestores(t, s, "floor rate")
	for _, next := range []*State{clone, restored} {
		requireSoilStep(t, next.exchangeSoil(9000))
		if b := next.WaterBudget(); b.FilmEvaporationML != 1 || b.FilmML != 799 || b.ResidualML != 0 {
			t.Fatalf("floor evaporation rate lost on transition: %+v", b)
		}
	}
	if original != mustHash(t, s) || mustHash(t, clone) != mustHash(t, restored) {
		t.Fatal("floor film leaked into the source or diverged across restore")
	}
	clone.fields.Floor[0].Base.Y++
	raw, err := clone.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCheckpoint(raw, s.bundle); err == nil {
		t.Fatal("accepted a floor film above the physical floor")
	}
}

func TestW3PoolFairTurn(t *testing.T) {
	for _, limits := range []liquidLimits{{Writes: 1}, {Chunks: 1}} {
		m, cat := liquidTestInputs(t, 32, 16, 16, bt.Rules(32, 16, 16).Materials)
		template, _ := fieldTestInputs(t)
		m.Climate, m.Soil = template.Climate, template.Soil
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if y == 2 && z == 3 {
				switch x {
				case 2:
					return bt.Water
				case 18:
					return air
				}
			}
			if y <= 3 {
				return bt.Stone
			}
			return air
		}, []contracts.WaterBody{pool("wb_river", Cell{2, 2, 3}, nil, []int32{0, 0, 1}, 1400)})
		bed := Cell{18, 1, 3}
		p := terrainPatch(t, s, bed)
		p.Beds = []bedBalance{{Bed: bed, FilmML: 32000}}
		s.fields.AdmittedRainML += 32000
		s.queuePool(bed, 32000)
		stampTerrain(t, s, cellWrite{C: Cell{3, 2, 3}, M: air})
		sys := LiquidSystem{limits: limits}
		fieldWaterStep(t, s, sys)
		if s.at(Cell{3, 2, 3}) != bt.Water || s.at(Cell{18, 2, 3}) != air || s.WaterBudget().PendingML != 32000 {
			t.Fatal("first turn did not respect the shared budget")
		}
		r := requireRestores(t, s, "one denied basin")
		for _, next := range []*State{s, r} {
			stampTerrain(t, next, cellWrite{C: Cell{4, 2, 3}, M: air})
			fieldWaterStep(t, next, sys)
			if next.at(Cell{4, 2, 3}) != air || next.at(Cell{18, 2, 3}) != bt.Water {
				t.Fatalf("new basin starved behind a busy river at %+v", limits)
			}
			fieldWaterStep(t, next, sys)
			if next.at(Cell{4, 2, 3}) != bt.Water || next.WaterBudget().FieldInML != 32000 {
				t.Fatal("existing river lost its next turn")
			}
		}
		if mustHash(t, s) != mustHash(t, r) {
			t.Fatal("restore changed the order of admissions")
		}
	}
}

func TestW3PoolSeedCap(t *testing.T) {
	m, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if x < 8 && z < 8 && y == 2 {
			return bt.Water
		}
		if y <= 2 {
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{pool("wb_flat", Cell{0, 2, 0}, nil, []int32{0, 0, 64}, 1004)})
	withSeeds(t, s, "wb_flat", 64)
	s.beginSoilPass().reserve(Cell{0, 2, 0}, nil, 64000)
	sys := LiquidSystem{limits: liquidLimits{Visits: 1}}
	fieldWaterStep(t, s, sys)
	if len(bodyOf(t, s, "wb_flat").Pending) != 64 || s.WaterBudget().FieldOutML != 64000 || s.at(Cell{0, 2, 0}) != bt.Water {
		t.Fatal("a drain bypassed the seed or visit budget")
	}
	r := requireRestores(t, s, "empty 64-seed pool awaiting a cut")
	for _, next := range []*State{s, r} {
		for range 150 {
			if len(next.volume.Water()) == 0 {
				break
			}
			fieldWaterStep(t, next, sys)
		}
		if len(next.volume.Water()) != 0 || next.WaterBudget().OpenEvaporationML != 64000 {
			t.Fatalf("split starved or duplicated the drain: %+v", next.WaterBudget())
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("seed deferral changed replay")
	}
}

func TestW3PoolSplitPriority(t *testing.T) {
	s, bed := fieldFullTable(t)
	// A permitted authored partition can begin with seeds but no
	// search yet. Its last open slot must survive the first storm.
	w := s.volume.Water()
	w[0] = pool("wb_p000", Cell{0, 2, 0}, []Cell{{0, 2, 0}, {2, 2, 0}}, []int32{0, 0, 2}, 1004)
	w = append(w[:1], w[2:]...)
	m := s.bundle.manifest
	_, cat := fieldTestInputs(t)
	old := s
	s = liquidTestState(t, m, cat, func(x, y, z int) uint16 { return old.volume.At(x, y, z) }, w)
	p := terrainPatch(t, s, bed)
	p.Beds = []bedBalance{{Bed: bed, FilmML: 32000}}
	s.fields.AdmittedRainML += 32000
	s.queuePool(bed, 32000)
	fieldWaterStep(t, s, LiquidSystem{})
	if len(bodyOf(t, s, "wb_p000").Pending) != 0 || len(s.volume.Water()) != 256 || s.WaterBudget().PendingML != 32000 || s.at(Cell{40, 2, 40}) != air {
		t.Fatal("a new pool stole the last split slot")
	}
	s.beginSoilPass().reserve(Cell{0, 2, 0}, nil, 1000)
	for range 2 {
		fieldWaterStep(t, s, LiquidSystem{})
	}
	if s.WaterBudget().FieldInML != 32000 || s.WaterBudget().FieldOutML != 1000 || s.WaterBudget().PendingML != 0 {
		t.Fatal("pool did not follow split")
	}
	requireRestores(t, s, "split followed by basin")
}

func TestW3PoolOtherLiquid(t *testing.T) {
	m, cat := fieldTestInputs(t)
	slug := uint16(len(m.Blocks.Materials))
	m.Blocks.Materials = append(m.Blocks.Materials, slurryMaterial())
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case y == 2 && z == 2 && x == 2:
			return slug
		case y == 2 && z == 2 && x == 3:
			return air
		case y == 1:
			return bt.Dirt
		case y == 2:
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{pool("wb_slurry", Cell{2, 2, 2}, nil, []int32{0, 0, 1}, 1252)})
	bed := Cell{3, 1, 2}
	s.weather.Regions[0].HumidityPermille = 1000
	runoffPulse(t, s, bed, 32000)
	fieldWaterStep(t, s, LiquidSystem{})
	fieldWaterStep(t, s, LiquidSystem{})
	if s.FiniteLiquidLiters("test_slurry") != 63 || s.FiniteLiquidLiters("water") != 32 || s.LiquidLedger("test_slurry") != (liquidLedger{}) || !s.volume.Wet(3, 1, 2) || s.volume.Wet(2, 1, 2) {
		t.Fatal("another material accepted water or changed contact")
	}
	requireRestores(t, s, "neighbouring fluids")
}

func TestW3PoolFractionalRain(t *testing.T) {
	s := soilWorld(t, 0, 0, 1, false)
	for i := 1; i <= 4; i++ {
		s.admitRain(contracts.WeatherRegionNorthwest, 1)
		e := fieldWaterStep(t, s, LiquidSystem{})
		if (i == 4) != (e != nil) || s.WaterBudget().FilmML != int64(i*250%1000) || s.WaterBudget().TransitML != 0 {
			t.Fatalf("pulse %d: %+v", i, s.WaterBudget())
		}
	}
	if b := s.WaterBudget(); b.FiniteML != 2000 || b.FieldInML != 1000 || b.OtherInputsML != 0 {
		t.Fatalf("open rain: %+v", b)
	}
	s.admitRain(contracts.WeatherRegionNorthwest, 4)
	s.requestBedWater(Cell{1, 1, 1}, 1000)
	if fieldWaterStep(t, s, LiquidSystem{}) != nil {
		t.Fatal("a matched exchange fabricated an event")
	}
	if b := s.WaterBudget(); b.FiniteML != 2000 || b.FieldInML != 2000 || b.FieldOutML != 1000 || b.SoilML != 1000 {
		t.Fatalf("matched exchange: %+v", b)
	}
}

func TestW3PoolFixedReceiver(t *testing.T) {
	for _, kind := range []contracts.WaterBodyKind{contracts.WaterBodyKindSpring, contracts.WaterBodyKindSea} {
		s := rainColumns(t, kind)
		bed := Cell{6, 1, 2}
		// Isolate the fixed receiver from both the finite pool's opening
		// spread and the fixed source's normal falls.
		stampTerrain(t, s, cellWrite{C: Cell{1, 2, 2}, M: bt.Stone})
		for _, d := range cardinal {
			stampTerrain(t, s, cellWrite{C: Cell{6 + d.X, 2, 2 + d.Z}, M: bt.Stone})
		}
		s.weather.Regions[0].HumidityPermille = 1000
		runoffPulse(t, s, bed, 387)
		if flow := fieldWaterStep(t, s, LiquidSystem{}); flow != nil {
			t.Fatalf("fixed boundary emitted a flow: %+v, %+v", flow, s.WaterBudget())
		}
		b := s.WaterBudget()
		if b.FilmML != 0 || b.FieldInML != 0 || b.FieldOutML != 0 || kind == contracts.WaterBodyKindSpring && b.SpringOutML != -387 || kind == contracts.WaterBodyKindSea && b.LiquidToSeaML != 387 {
			t.Fatalf("boundary %s: %+v", kind, b)
		}
		requireRestores(t, s, "direct surface export")
	}
}

func TestW3PoolWireLevel(t *testing.T) {
	m, cat := fieldTestInputs(t)
	bed := Cell{2, 1, 2}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if x == 2 && z == 2 && y == 2 {
			return air
		}
		if y <= 3 {
			return bt.Stone
		}
		return air
	}, nil)
	p := terrainPatch(t, s, bed)
	p.Beds = []bedBalance{{Bed: bed, FilmML: 8000000}}
	s.fields.AdmittedRainML += 8000000
	s.queuePool(bed, 8000000)
	fieldWaterStep(t, s, LiquidSystem{})
	requirePool(t, s, "wb_f000001", 7750, 32000, map[int]int32{2: 1})
	fieldWaterStep(t, s, LiquidSystem{})
	if runoffFilm(t, s, bed) != 250000 || s.WaterBudget().PendingML != 250000 {
		t.Fatal("wire-level refusal spent the excess film")
	}
	requireRestores(t, s, "maximum level with excess")
}

func TestW3PoolExportPressure(t *testing.T) {
	// 5,376 physical chunks. A pair of supports on a chunk boundary
	// compete for the last export slot in the layer above them.
	m, cat := liquidTestInputs(t, 256, 256, 336, bt.Rules(256, 256, 336).Materials)
	template, _ := fieldTestInputs(t)
	m.Climate, m.Soil = template.Climate, template.Soil
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if x%16 != 0 || z%16 != 0 {
			return air
		}
		if z == 0 && x < 32 && y == 15 {
			return bt.Stone
		}
		index := x/16 + 16*(z/16+21*(y/16))
		if y%16 == 0 && index < 5121 && index != 336 && index != 337 {
			return bt.Stone
		}
		return air
	}, nil)
	for _, bed := range []Cell{{0, 15, 0}, {16, 15, 0}} {
		p := terrainPatch(t, s, bed)
		p.Beds = []bedBalance{{Bed: bed, FilmML: 32000}}
		s.fields.AdmittedRainML += 32000
		s.queuePool(bed, 32000)
	}
	fieldWaterStep(t, s, LiquidSystem{})
	fieldWaterStep(t, s, LiquidSystem{})
	chunks, err := s.BlockChunks(nil)
	if err != nil || len(chunks) != 5120 || s.WaterBudget().FieldInML != 32000 || s.WaterBudget().PendingML != 32000 {
		t.Fatalf("exported %d chunks, finite %d mL, pending %d mL, err %v", len(chunks), s.WaterBudget().FieldInML, s.WaterBudget().PendingML, err)
	}
	r := requireRestores(t, s, "full chunk export")
	if fieldWaterStep(t, r, LiquidSystem{}) != nil || r.WaterBudget().PendingML != 32000 {
		t.Fatal("restore lost the export limit")
	}
}

func TestW3PoolLocalRemainder(t *testing.T) {
	s := soilWorldIn(t, 0, 0, 0, false, true)
	bed := Cell{1, 1, 1}
	s.weather.Regions[0].HumidityPermille = 1000
	runoffPulse(t, s, bed, 32500)
	for range 3 {
		fieldWaterStep(t, s, LiquidSystem{})
	}
	b := s.WaterBudget()
	if b.PendingML != 0 || b.FilmML != 500 || b.FieldInML != 32000 || b.MaxWaitTicks != 0 {
		t.Fatalf("fractional change still waiting for a slot: %+v", b)
	}
	s.admitRain(contracts.WeatherRegionNorthwest, 2)
	fieldWaterStep(t, s, LiquidSystem{})
	// The well's walls keep their own 500 mL films (soilWorldIn).
	if b := s.WaterBudget(); b.FiniteML != 33000 || runoffFilm(t, s, bed) != 0 || b.FilmML != 4*500 || b.PendingML != 0 {
		t.Fatalf("local film and rain did not combine: %+v", b)
	}
}

func TestW3FullTableContact(t *testing.T) {
	s, _ := fieldFullTable(t)
	bed := Cell{31, 1, 0}
	stampTerrain(t, s, cellWrite{C: Cell{31, 2, 0}, M: air})
	runoffPulse(t, s, bed, 63000)
	fieldWaterStep(t, s, LiquidSystem{})
	if len(s.volume.Water()) != 256 || s.WaterBudget().FieldInML != 63000 || s.WaterBudget().PendingML != 0 || s.at(Cell{31, 2, 0}) != bt.Water {
		t.Fatalf("contact with a full table: %+v", s.WaterBudget())
	}
	requirePool(t, s, "wb_p015", 64, 1128, map[int]int32{2: 2})
	requireRestores(t, s, "contact under the body cap")
}

func TestW3FullTableLevelChange(t *testing.T) {
	// An initially empty body can rise through an ordinary input.
	// With no cell write, the former non-claimant must still wake
	// the offer on its new frontier. Restore cannot change that.
	base, _ := fieldFullTable(t)
	bodies := base.volume.Water()
	w := &bodies[15]
	w.LevelMm, *w.VolumeLiters = 1000, 0
	_, cat := fieldTestInputs(t)
	s := liquidTestState(t, base.bundle.manifest, cat, func(x, y, z int) uint16 {
		if x == 31 && y == 2 && z == 0 {
			return air
		}
		return base.volume.At(x, y, z)
	}, bodies)
	bed := Cell{31, 1, 0}
	p := terrainPatch(t, s, bed)
	p.Beds = []bedBalance{{Bed: bed, FilmML: 63000}}
	s.fields.AdmittedRainML += 63000
	s.queuePool(bed, 63000)
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "rise", Area: ColumnArea{X0: 30, X1: 30}, Material: "water", MmPerStep: 4}}); err != nil {
		t.Fatal(err)
	}
	fieldWaterStep(t, s, LiquidSystem{})
	if err := s.SetLiquidInputs(nil); err != nil {
		t.Fatal(err)
	}
	r := requireRestores(t, s, "changed level at the body cap")
	fieldWaterStep(t, s, LiquidSystem{})
	fieldWaterStep(t, r, LiquidSystem{})
	if mustHash(t, s) != mustHash(t, r) || s.WaterBudget().FieldInML != 63000 {
		t.Fatalf("live credit %d mL differs from restored %d mL", s.WaterBudget().FieldInML, r.WaterBudget().FieldInML)
	}
}

func sharedClaimantBasin(t *testing.T, filmML int64) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	center := Cell{3, 2, 3}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if z == 3 && x >= 2 && x <= 4 && y >= 2 {
			if (Cell{x, y, z}) == center {
				return bt.Water
			}
			return air
		}
		if y <= 4 {
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{pool("wb_head", center, nil, []int32{0, 0, 1}, 1400)})
	for _, x := range []int{2, 4} {
		bed := Cell{x, 1, 3}
		p := terrainPatch(t, s, bed)
		p.Beds = creditFilm(p.Beds, bedBalance{Bed: bed, FilmML: filmML})
		s.fields.AdmittedRainML += filmML
		s.queuePool(bed, filmML)
	}
	return s
}

func TestW3SharedClaimantDepth(t *testing.T) {
	s := sharedClaimantBasin(t, 100000)
	bindTestKernel(t, s, LiquidSystem{}, ActionSystem{})
	for _, state := range []*State{s, requireRestores(t, s, "shared-claimant projection")} {
		r := state.LabTickReading()
		if r.CapacityLimited || state.WaterBudget().PendingML != 200000 {
			t.Fatalf("300 L over three claimant columns should be 400 mm: %+v", r.Delay)
		}
		fieldWaterStep(t, state, LiquidSystem{})
		for x := 2; x <= 4; x++ {
			g := state.LabGroundAt(Cell{x, 1, 3})
			if g.DepthMM != 400 || g.Body != "wb_head" || !blockNav(t, state).Standable(Cell{x, 2, 3}) {
				t.Fatalf("settled 300 L geometry %+v", g)
			}
		}
	}
}

func occupiedClaimantBasin(t *testing.T, filmML int64) *State {
	t.Helper()
	s := sharedClaimantBasin(t, filmML)
	actor := workCreature("ent_000001", 0, 0)
	actor.Transform.Position = s.volume.Spec().Origin
	if err := s.Insert(actor); err != nil {
		t.Fatal(err)
	}
	placeCreature(t, s, actor.ID, Cell{2, 2, 3})
	return s
}

func TestW3OccupiedClaimantDepth(t *testing.T) {
	s := occupiedClaimantBasin(t, 130000)
	occupied, open := Cell{2, 2, 3}, Cell{4, 2, 3}
	bindTestKernel(t, s, LiquidSystem{}, ActionSystem{})
	restored := requireRestores(t, s, "creature in claimant column")
	for _, state := range []*State{s, restored} {
		if state.classify(occupied, waterSpec(t, state)).Kind != waitCreature || !blockNav(t, state).Standable(open) {
			t.Fatal("occupied claimant or initially passable approach missing")
		}
		before := state.LabTickReading()
		if !before.CapacityLimited || before.Delay == nil || before.Delay.Bed != (Cell{3, 1, 3}) || before.Delay.FundedML != 130000 {
			t.Errorf("360 L has only two receiving columns; expected a delay at the open approach, got %+v", before.Delay)
		}
		fieldWaterStep(t, state, LiquidSystem{})
		b := state.WaterBudget()
		if b.FiniteML != 360000 || b.FieldInML != 260000 || b.FilmML != 0 || b.ResidualML != 0 {
			t.Fatalf("both funded films must reach the receiver: %+v", b)
		}
		for _, x := range []int{3, 4} {
			g := state.LabGroundAt(Cell{x, 1, 3})
			if g.DepthMM != 720 || g.Body != "wb_head" || blockNav(t, state).Standable(Cell{x, 2, 3}) {
				t.Fatalf("resolved open column %+v", g)
			}
		}
		g := state.LabGroundAt(Cell{occupied.X, occupied.Y - 1, occupied.Z})
		if g.DepthMM != 0 || waitingOf(state, occupied) != reasonCreature {
			t.Fatalf("occupied column admitted liquid: %+v", g)
		}
	}
	if mustHash(t, s) != mustHash(t, restored) {
		t.Fatal("restored occupied claimant diverged")
	}
}

// An occupied claimant can be the only remaining film donor. Its wet
// neighbour receives the litres and is the site whose passability changes.
func TestW3OccupiedOnlyOffer(t *testing.T) {
	s := occupiedClaimantBasin(t, 50000)
	fieldWaterStep(t, s, LiquidSystem{})
	bed := Cell{2, 1, 3}
	p := terrainPatch(t, s, bed)
	p.Beds = creditFilm(p.Beds, bedBalance{Bed: bed, FilmML: 160000})
	s.fields.AdmittedRainML += 160000
	s.queuePool(bed, 160000)
	for _, state := range []*State{s, requireRestores(t, s, "occupied sole film donor")} {
		before := state.LabTickReading()
		if !before.CapacityLimited || before.Delay == nil || before.Delay.Source != bed || before.Delay.Bed != (Cell{3, 1, 3}) || before.Delay.FundedML != 160000 {
			t.Errorf("occupied film donor must identify its receiving neighbour: %+v", before.Delay)
		}
		fieldWaterStep(t, state, LiquidSystem{})
		if depth := state.LabGroundAt(Cell{3, 1, 3}).DepthMM; depth != 720 || state.LabGroundAt(bed).DepthMM != 0 || blockNav(t, state).Standable(Cell{3, 2, 3}) {
			t.Fatalf("real receiver depth %d", depth)
		}
	}
}

// A ceiling leaves enough room for two water cells at x=3 but no standing
// approach. A funded source there (or in x=2 under the actor) raises the
// whole pool, including the standable column beyond the ceiling at x=4.
func TestW3PoolWaitSearchesReceiver(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source Cell
	}{
		{"occupied claimant", Cell{2, 1, 3}},
		{"ineligible wet donor", Cell{3, 1, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := occupiedClaimantBasin(t, 50000)
			fieldWaterStep(t, s, LiquidSystem{})
			stampTerrain(t, s, cellWrite{C: Cell{3, 4, 3}, M: bt.Stone})
			p := terrainPatch(t, s, tc.source)
			p.Beds = creditFilm(p.Beds, bedBalance{Bed: tc.source, FilmML: 160000})
			s.fields.AdmittedRainML += 160000
			s.queuePool(tc.source, 160000)
			r := requireRestores(t, s, "funded basin under low ceiling")
			for _, state := range []*State{s, r} {
				open := Cell{4, 2, 3}
				nav := blockNav(t, state)
				if nav.Standable(Cell{3, 2, 3}) || !nav.Standable(open) || state.LabGroundAt(Cell{4, 1, 3}).DepthMM != 400 {
					t.Fatal("expected only the far wet approach to be initially passable")
				}
				before := state.LabTickReading()
				if !before.CapacityLimited || before.Delay == nil || before.Delay.Source != tc.source || before.Delay.Bed != (Cell{4, 1, 3}) || before.Delay.FundedML != 160000 || before.Delay.CommittedDepthMM != 400 {
					t.Errorf("receiver-wide access failure missing or mislocalized: %+v", before.Delay)
				}
				fieldWaterStep(t, state, LiquidSystem{})
				b := state.WaterBudget()
				if b.FiniteML != 360000 || b.PendingML != 0 || b.ResidualML != 0 || b.ResidualUL != 0 || state.LabGroundAt(Cell{4, 1, 3}).DepthMM != 720 || blockNav(t, state).Standable(open) {
					t.Fatalf("real writer must block the far approach: %+v", b)
				}
			}
			if mustHash(t, s) != mustHash(t, r) {
				t.Fatal("low-ceiling restore diverged")
			}
		})
	}
}

func TestW3BetweenSampleStocks(t *testing.T) {
	s := soilWorld(t, 0, 0, 0, false)
	s.admitRain(contracts.WeatherRegionNorthwest, 4)
	s.flushRain()
	// Use ordinary owner writes, with a lost credit which is returned one
	// tick later. The sampled endpoints are both balanced.
	key := s.fields.Patches[0].Key
	edit := func() *fieldPatch { i, _ := s.fields.patchIndex(key); return s.fields.editPatch(i) }
	p := edit()
	if len(p.Zones) == 0 || len(p.Beds) == 0 {
		t.Fatal("missing test stocks")
	}
	p.Zones[0].WaterML += 2
	p.GroundML += 2
	s.fields.AdmittedRainML += 4
	_ = s.LabTickReading()
	for _, tc := range []struct {
		name            string
		mutate          func(*fieldPatch, int64)
		water, nutrient int64
	}{
		{"soil", func(p *fieldPatch, n int64) { p.Zones[0].WaterML += n }, -1, 0},
		{"film", func(p *fieldPatch, n int64) { p.Beds[0].FilmML += n }, -1, 0},
		{"groundwater", func(p *fieldPatch, n int64) { p.GroundML += n }, -1, 0},
		{"nutrients", func(p *fieldPatch, n int64) { p.Zones[0].Nutrients += n }, 0, -1},
	} {
		s.Tick++
		tc.mutate(edit(), -1)
		r := s.LabTickReading()
		if r.WaterResidualML != tc.water || r.NutrientResidual != tc.nutrient {
			t.Errorf("%s lost at %d: %+v", tc.name, s.Tick, r)
		}
		s.Tick++
		tc.mutate(edit(), 1)
		r = s.LabTickReading()
		if r.WaterResidualML != 0 || r.NutrientResidual != 0 {
			t.Fatal("restored stocks", r)
		}
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
}

func roundedBasin(t *testing.T, liters int64) (*State, Cell) {
	t.Helper()
	m, cat := liquidTestInputs(t, 16, 16, 16, bt.Rules(1, 1, 1).Materials)
	last := Cell{13, 3, 10}
	body := pool("wb_basin", Cell{1, 2, 1}, nil, []int32{0, 0, 130, 129}, 1625)
	*body.VolumeLiters = liters
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if y >= 2 && x >= 1 && x <= 13 && z >= 1 && z <= 10 {
			if y <= 3 && (Cell{x, y, z}) != last {
				return bt.Water
			}
			return air
		}
		if y <= 4 {
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{body})
	return s, last
}

// Authored bundles need not begin at rest. An already funded, empty
// cell gets the same budgeted step as one funded by a later inflow.
func TestLiquidOpeningSpread(t *testing.T) {
	s, last := roundedBasin(t, 20297)
	scheduledSteps(t, s, LiquidSystem{}, ActionSystem{})() // Install the schedule before the first liquid step.
	r := requireRestores(t, s, "opening spread")
	for _, state := range []*State{s, r} {
		if state.at(last) != air {
			t.Fatal("spread before the first step")
		}
		fieldWaterStep(t, state, LiquidSystem{})
		requirePool(t, state, "wb_basin", 20297, 1625, map[int]int32{2: 130, 3: 130})
		if state.at(last) != bt.Water {
			t.Fatal("funded opening cell stayed dry")
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("opening spread diverged after restore")
	}
}

// A single litre changes the depth with one more cell from 124 to 125 mm.
// The rounded depth over the existing 129 upper cells stays at 125 mm.
func TestLiquidSpreadWithinRoundedLevel(t *testing.T) {
	s, last := roundedBasin(t, 20296)
	feet := Cell{13, 2, 10}
	fieldWaterStep(t, s, LiquidSystem{})
	if waitingOf(s, last) != reasonDepth || !blockNav(t, s).Standable(feet) {
		t.Fatal("expected a shallow, walkable final column")
	}
	err := s.SetLiquidInputs([]LiquidInput{{ID: "in", Area: ColumnArea{X0: 1, X1: 1, Z0: 1, Z1: 1}, Material: "water", MmPerStep: 4}})
	if err != nil {
		t.Fatal(err)
	}
	r := requireRestores(t, s, "rounded depth waiter")
	for _, state := range []*State{s, r} {
		fieldWaterStep(t, state, LiquidSystem{})
		requirePool(t, state, "wb_basin", 20297, 1625, map[int]int32{2: 130, 3: 130})
		if state.at(last) != bt.Water || blockNav(t, state).Standable(feet) {
			t.Fatal("fully funded second cell left a walkable route")
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("depth waiter diverged after restore")
	}
}

// Evaporation or infiltration can return fractional change after the
// route budget is spent. A queued wet bed already has a receiver. Its
// outstanding whole-litre offer belongs to the later settlement pass.
func TestLiquidChangeDuringRouting(t *testing.T) {
	for _, tc := range []struct {
		name string
		bed  Cell
		want int64
	}{
		{"direct", Cell{3, 1, 3}, 1},
		{"unresolved", Cell{2, 1, 3}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := sharedClaimantBasin(t, 0)
			p := terrainPatch(t, s, tc.bed)
			p.Beds = []bedBalance{{Bed: tc.bed, Routing: true, FilmML: 1234}}
			s.fields.Surface.Seeds = []Cell{tc.bed}
			s.queuePool(tc.bed, 1234)
			got := s.returnChange(Cell{tc.bed.X, 2, tc.bed.Z}, 934)
			if got != tc.want || s.filmML(tc.bed) != 2168-1000*tc.want {
				t.Fatalf("change returned %d L, film %d mL", got, s.filmML(tc.bed))
			}
		})
	}
}

// At 240 mm the smaller pool wins the shared edge but could spread
// only 120 mm. Once it falls below 200 mm the other pool can claim it.
func TestLiquidDepthWaitChangesClaimant(t *testing.T) {
	m, cat := fieldTestInputs(t)
	gap := Cell{3, 2, 3}
	left := Cell{2, 2, 3}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if z == 3 && x >= 2 && x <= 7 && y >= 2 {
			if y == 2 && x != 3 {
				return bt.Water
			}
			return air
		}
		if y <= 4 {
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{
		pool("wb_left", left, nil, []int32{0, 0, 1}, 1240),
		pool("wb_right", Cell{4, 2, 3}, nil, []int32{0, 0, 4}, 1200),
	})
	fieldWaterStep(t, s, LiquidSystem{})
	if waitingOf(s, gap) != reasonDepth {
		t.Fatal("missing shared depth waiter")
	}
	s.fields.Withdrawals = []fieldWithdrawal{{Source: left, EvaporateML: 11000}}
	fieldWaterStep(t, s, LiquidSystem{})
	if s.at(gap) != bt.Water || len(s.volume.Water()) != 1 || s.FiniteLiquidLiters("water") != 249 {
		t.Fatalf("two pools should join, got %v", s.volume.Water())
	}
}

// A second cell must be a frontier before the writer tests the depth
// after spreading. On this broad pool, 32 L could fill it to 128 mm,
// but the existing surface still rounds to the upper layer's bottom.
func TestLiquidProjectionAtLayerBoundary(t *testing.T) {
	for _, liters := range []int64{32, 35, 36} {
		t.Run(fmt.Sprintf("%dL", liters), func(t *testing.T) {
			m, cat := liquidTestInputs(t, 32, 16, 16, bt.Rules(32, 16, 16).Materials)
			template, _ := fieldTestInputs(t)
			m.Climate, m.Soil = template.Climate, template.Soil
			s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
				if x >= 1 && x <= 18 && y >= 2 {
					if y == 2 {
						return bt.Water
					}
					return air
				}
				if y <= 4 {
					return bt.Stone
				}
				return air
			}, []contracts.WaterBody{pool("wb_full", Cell{1, 2, 0}, nil, []int32{0, 0, 288}, 1500)})
			bed := Cell{1, 1, 0}
			ml := liters * 1000
			terrainPatch(t, s, bed).Beds = []bedBalance{{Bed: bed, FilmML: ml}}
			s.fields.AdmittedRainML += ml
			s.queuePool(bed, ml)
			before := s.LabTickReading()
			fieldWaterStep(t, s, LiquidSystem{})
			n := s.liquids.index.layers(mustSlot(t, s, "wb_full"))[3]
			if (n > 0) != (liters >= 36) || before.CapacityLimited != (n > 0) {
				t.Fatalf("predicted %+v, writer filled %d upper cells", before.Delay, n)
			}
		})
	}
}

// A merger lowers the named pool's surface from 180 to 166 mm but
// increases its volume enough to fund its far edge (120 to 146 mm).
func TestLiquidDepthWaitAfterMerger(t *testing.T) {
	m, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if z == 3 && x >= 2 && x <= 9 && y >= 2 {
			if y == 2 && x != 2 && x != 5 {
				return bt.Water
			}
			return air
		}
		if y <= 4 {
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{
		pool("wb_f000001", Cell{6, 2, 3}, nil, []int32{0, 0, 4}, 1200),
		pool("wb_named", Cell{3, 2, 3}, nil, []int32{0, 0, 2}, 1180),
	})
	far := Cell{2, 2, 3}
	if waitingOf(s, far) != reasonDepth {
		t.Fatal("missing shallow edge")
	}
	bed := Cell{5, 1, 3}
	terrainPatch(t, s, bed).Beds = []bedBalance{{Bed: bed, FilmML: 1000}}
	s.fields.AdmittedRainML += 1000
	s.queuePool(bed, 1000)
	fieldWaterStep(t, s, LiquidSystem{})
	requirePool(t, s, "wb_named", 291, 1146, map[int]int32{2: 8})
}

func TestLiquidOpeningApproachVacated(t *testing.T) {
	m, cat := liquidTestInputs(t, 16, 16, 16, bt.Rules(1, 1, 1).Materials)
	approach := Cell{3, 2, 3}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if z == 3 && (x == 2 || x == 3) && y >= 2 {
			if y == 2 && x == 2 {
				return bt.Water
			}
			return air
		}
		if y <= 4 {
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{pool("wb_head", Cell{2, 2, 3}, nil, []int32{0, 0, 1}, 1400)}, creatureAt("ent_000001", approach))
	fieldWaterStep(t, s, LiquidSystem{})
	if s.at(approach) != air {
		t.Fatal("spread into occupied cell")
	}
	placeCreature(t, s, "ent_000001", Cell{4, 5, 3})
	fieldWaterStep(t, s, LiquidSystem{})
	requirePool(t, s, "wb_head", 100, 1200, map[int]int32{2: 2})
}
