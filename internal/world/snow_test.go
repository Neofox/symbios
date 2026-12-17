package world

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// winterState is a field test world with winter enabled. Its default
// threshold turns precipitation into snow at or below 0 °C.
func winterState(t *testing.T, fill func(x, y, z int) uint16, bodies []contracts.WaterBody) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Climate.Winter.Enabled = true
	return liquidTestState(t, m, cat, fill, bodies)
}

// holdPrecipitation sets every region's air and a constant rate, and leaves
// each region exactly one rain step short of a whole millimetre.
func holdPrecipitation(s *State, airDeciC, mmPerHour int) {
	w := *s.weather
	step := int64((RainSystem{}).Cadence(s))
	for i := range w.Regions {
		r := &w.Regions[i]
		r.TemperatureDeciC = airDeciC
		r.HumidityPermille, r.CloudPermille = 735+6*mmPerHour, 1000
		r.PreviousRainMmPerHour = mmPerHour
		r.RainRemainder = millisPerHour - s.StepMillis*step*int64(mmPerHour)
	}
	s.weather = &w
}

func rainStep(t *testing.T, s *State) {
	t.Helper()
	step := scheduledSteps(t, s, RainSystem{})
	for range (RainSystem{}).Cadence(s) {
		step()
	}
}

// snowOn is the snow resting on bed, without any unapplied catch.
func snowOn(s *State, bed Cell) int64 {
	p := s.fieldPatchAt(bed.X, bed.Z)
	if p == nil {
		return 0
	}
	if i, ok := slices.BinarySearchFunc(p.Snow, bed, compareSnow); ok {
		return p.Snow[i].ML
	}
	return 0
}

func filmOn(s *State, bed Cell) int64 {
	p := s.fieldPatchAt(bed.X, bed.Z)
	if p == nil {
		return 0
	}
	if i, ok := slices.BinarySearchFunc(p.Beds, bed, compareBalance); ok {
		return p.Beds[i].FilmML
	}
	return 0
}

func landSnow(s *State) (pending, resting int64) {
	for _, p := range s.fields.Patches {
		pending += s.patchSnow(p, false)
		for _, b := range p.Snow {
			resting += b.ML
		}
	}
	return pending, resting
}

func TestSnowAdmission(t *testing.T) {
	s := winterState(t, fieldTestFill, nil)
	holdPrecipitation(s, -50, 10)
	before := s.WaterBudget()
	rainStep(t, s)
	b := s.WaterBudget()
	// One millimetre over the 64 land columns of each region.
	if s.fields.SnowMM != [4]int64{1, 1, 1, 1} || s.fields.RainMM != [4]int64{} {
		t.Fatalf("snow depth %v, rain depth %v", s.fields.SnowMM, s.fields.RainMM)
	}
	if b.SnowML <= 0 || b.SnowML != 64_000 || b.FilmML != before.FilmML || b.AdmittedRainML != 0 || b.ExcludedSnowML != 0 || b.TransitML != 0 {
		t.Fatalf("snowfall budget: %+v", b)
	}
	pending, resting := landSnow(s)
	if pending != b.AdmittedSnowML || resting != 0 || b.AdmittedSnowML != 64_000 {
		t.Fatalf("land snow %d mL pending, %d resting, admitted %d", pending, resting, b.AdmittedSnowML)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	if r := s.LabTickReading(); r.WaterResidualML != 0 || r.WaterResidualUL != 0 {
		t.Fatalf("lab residual %d mL, %d µL", r.WaterResidualML, r.WaterResidualUL)
	}
	if rain, snow := s.LabPrecipitationMM(); rain != [4]int64{} || snow != [4]int64{1, 1, 1, 1} {
		t.Fatalf("lab precipitation %v, %v", rain, snow)
	}
	deck := Cell{1, 4, 1}
	if s.LabSnowAt(deck.X, deck.Z) != 1 {
		t.Fatal("unapplied snow missing from the lab reading")
	}

	// A flush rests each column's snow on its highest support: the deck,
	// not the dirt below it. It never touches film or the source state.
	h := mustHash(t, s)
	flushed := s.Clone()
	flushed.flushRain()
	if mustHash(t, s) != h {
		t.Fatal("flush changed its source")
	}
	pending, resting = landSnow(flushed)
	if pending != 0 || resting != 64_000 || flushed.WaterBudget() != b {
		t.Fatalf("flushed snow %d pending, %d resting: %+v", pending, resting, flushed.WaterBudget())
	}
	if snowOn(flushed, deck) != 250 || snowOn(flushed, Cell{1, 1, 1}) != 0 || flushed.LabSnowAt(deck.X, deck.Z) != 1 {
		t.Fatal("snow below the deck")
	}
	if filmOn(flushed, Cell{2, 1, 2}) != 0 {
		t.Fatal("snow became film")
	}
	flushed.flushRain()
	if pending, resting := landSnow(flushed); pending != 0 || resting != 64_000 {
		t.Fatal("repeat flush changed snow")
	}
	if err := flushed.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	requireRestores(t, flushed, "resting snow")
}

func TestSnowWarmRegionStaysRain(t *testing.T) {
	for _, tc := range []struct {
		name string
		air  int
		snow bool
	}{
		{"warm", 10, false},
		{"just above the threshold", 1, false},
		{"at the threshold", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := winterState(t, fieldTestFill, nil)
			holdPrecipitation(s, tc.air, 10)
			rainStep(t, s)
			b := s.WaterBudget()
			if tc.snow {
				if s.fields.SnowMM != [4]int64{1, 1, 1, 1} || s.fields.RainMM != [4]int64{} || b.SnowML != 64_000 || b.AdmittedRainML != 0 {
					t.Fatalf("air %d: snow %v, rain %v, %+v", tc.air, s.fields.SnowMM, s.fields.RainMM, b)
				}
			} else if s.fields.SnowMM != [4]int64{} || s.fields.RainMM != [4]int64{1, 1, 1, 1} || b.SnowML != 0 || b.AdmittedSnowML != 0 ||
				b.AdmittedRainML != 64_000 || b.FilmML != 64_000 {
				t.Fatalf("air %d: snow %v, rain %v, %+v", tc.air, s.fields.SnowMM, s.fields.RainMM, b)
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		})
	}
	// Each region chooses its own form.
	s := winterState(t, fieldTestFill, nil)
	holdPrecipitation(s, -50, 10)
	s.weather.Regions[1].TemperatureDeciC = 10
	rainStep(t, s)
	if b := s.WaterBudget(); s.fields.SnowMM != [4]int64{1, 0, 1, 1} || s.fields.RainMM != [4]int64{0, 1, 0, 0} ||
		b.SnowML != 48_000 || b.FilmML != 16_000 || b.AdmittedSnowML != 48_000 || b.AdmittedRainML != 16_000 {
		t.Fatalf("mixed regions: snow %v, rain %v, %+v", s.fields.SnowMM, s.fields.RainMM, b)
	}
}

func TestSnowDisabledIsland(t *testing.T) {
	s := islandState(t)
	if s.bundle.manifest.Climate.Winter.Enabled {
		t.Fatal("the installed island has winter")
	}
	holdPrecipitation(s, -50, 10)
	rainStep(t, s)
	b := s.WaterBudget()
	if s.fields.SnowMM != [4]int64{} || s.fields.RainMM != [4]int64{1, 1, 1, 1} {
		t.Fatalf("frozen island: snow %v, rain %v", s.fields.SnowMM, s.fields.RainMM)
	}
	if b.SnowML != 0 || b.AdmittedSnowML != 0 || b.ExcludedSnowML != 0 || b.MeltML != 0 || b.AdmittedRainML <= 0 || b.ExcludedRainML <= 0 {
		t.Fatalf("frozen island budget: %+v", b)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
}

// A stone shelf over dirt holds two enclosed bodies in the northwest: a
// pool over x 2–3 on z=2 whose x=3 column is under a deck, and a boundary
// body at (6, 2, 6).
func snowBasin(t *testing.T, kind contracts.WaterBodyKind) *State {
	t.Helper()
	boundary := contracts.WaterBody{ID: "wb_fixed", Kind: kind, Anchor: blockPos(6, 2, 6), LevelMm: 1375, Falls: []contracts.WaterFall{}}
	if kind == contracts.WaterBodyKindSpring {
		inflow := int64(40)
		boundary.InflowLitersPerTick = &inflow
	}
	return winterState(t, func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Dirt
		case y == 2 && z == 2 && (x == 2 || x == 3), y == 2 && x == 6 && z == 6:
			return bt.Water
		case y == 2:
			return bt.Stone
		case y == 4 && x == 3 && z == 2:
			return bt.Plank
		}
		return air
	}, []contracts.WaterBody{boundary, pool("wb_pool", Cell{2, 2, 2}, nil, []int32{0, 0, 2}, 1200)})
}

func TestSnowOnPoolAndSea(t *testing.T) {
	for _, kind := range []contracts.WaterBodyKind{contracts.WaterBodyKindSea, contracts.WaterBodyKindSpring} {
		t.Run(string(kind), func(t *testing.T) {
			s := snowBasin(t, kind)
			start := litersOf(t, s, "wb_pool")
			s.admitSnow(contracts.WeatherRegionNorthwest, 4)
			// The exposed pool column takes a litre in transit and the
			// boundary column is excluded. The other 62 columns, the deck
			// among them, hold the land snow.
			b := s.WaterBudget()
			if b.AdmittedSnowML != 63_000 || b.ExcludedSnowML != 1000 || b.TransitML != 1000 || b.SnowML != 62_000 ||
				b.AdmittedRainML != 0 || b.ExcludedRainML != 0 || b.FilmML != 0 {
				t.Fatalf("snow partition: %+v", b)
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
			fieldWaterStep(t, s, LiquidSystem{})
			after := s.WaterBudget()
			if litersOf(t, s, "wb_pool") != start+1 || after.TransitML != 0 || after.FieldInML != 1000 || after.SnowML != 62_000 {
				t.Fatalf("pool %d L (opening %d L): %+v", litersOf(t, s, "wb_pool"), start, after)
			}
			s.flushRain()
			if snowOn(s, Cell{3, 4, 2}) != 1000 || snowOn(s, Cell{1, 2, 2}) != 1000 || snowOn(s, Cell{2, 1, 2}) != 0 || snowOn(s, Cell{6, 1, 6}) != 0 {
				t.Fatal("snow rested under water")
			}
			requireRestores(t, s, "snow on a pool")
		})
	}
}

// Three snowy beds in the northwest: A is dug, B is built on and C, a
// ledge inside a walled basin, is flooded when the basin's pool rises.
func TestSnowSurvivesEdit(t *testing.T) {
	a, b, c := Cell{2, 1, 2}, Cell{5, 1, 2}, Cell{4, 2, 6}
	s := winterState(t, func(x, y, z int) uint16 {
		wall := x >= 1 && x <= 5 && z >= 4 && z <= 7 && (x == 1 || x == 5 || z == 4 || z == 7)
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Dirt
		case (y == 2 || y == 3) && wall:
			return bt.Stone
		case (Cell{x, y, z}) == c:
			return bt.Dirt
		case y == 2 && x >= 2 && x <= 4 && z >= 5 && z <= 6:
			return bt.Water
		}
		return air
	}, []contracts.WaterBody{pool("wb_basin", Cell{2, 2, 5}, nil, []int32{0, 0, 5}, 1400)})
	// 80 L rest on each land bed and 400 L wait in transit for the
	// pool. Another 250 mL per column stays unapplied.
	s.admitSnow(contracts.WeatherRegionNorthwest, 320)
	s.flushRain()
	s.admitSnow(contracts.WeatherRegionNorthwest, 1)
	const each = 80_250
	if snowOn(s, a) != 80_000 || s.LabSnowAt(a.X, a.Z) != 321 || s.LabSnowAt(c.X, c.Z) != 321 {
		t.Fatalf("snow on A: %d resting", snowOn(s, a))
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	if r := s.LabTickReading(); r.WaterResidualML != 0 || r.WaterResidualUL != 0 {
		t.Fatalf("lab residual %d mL, %d µL", r.WaterResidualML, r.WaterResidualUL)
	}
	keep := func(name string, before WaterBudget, melted int64) WaterBudget {
		t.Helper()
		after := s.WaterBudget()
		if after.StoredML != before.StoredML || after.StoredRemainderUL != before.StoredRemainderUL || after.MeltML-before.MeltML != melted ||
			after.SnowML != before.SnowML-melted || after.AdmittedSnowML != before.AdmittedSnowML {
			t.Fatalf("%s: before %+v, after %+v", name, before, after)
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r := s.LabTickReading(); r.WaterResidualML != 0 || r.WaterResidualUL != 0 {
			t.Fatalf("%s: lab residual %d mL, %d µL", name, r.WaterResidualML, r.WaterResidualUL)
		}
		requireRestores(t, s, name)
		return after
	}

	// Dig A. Its snow becomes film on the bedrock below. Its neighbour in
	// the same patch keeps its own snow.
	before := s.WaterBudget()
	stampTerrain(t, s, cellWrite{C: a, M: air})
	before = keep("dig", before, each)
	if snowOn(s, a) != 0 || filmOn(s, Cell{a.X, 0, a.Z}) != each || snowOn(s, Cell{3, 1, 2}) != each || filmOn(s, Cell{3, 1, 2}) != 0 {
		t.Fatalf("dug snow: film below %d, neighbour snow %d", filmOn(s, Cell{a.X, 0, a.Z}), snowOn(s, Cell{3, 1, 2}))
	}

	// Build on B. The snow becomes film on top of the new block, and the
	// new support starts bare.
	above := Cell{b.X, b.Y + 1, b.Z}
	stampTerrain(t, s, cellWrite{C: above, M: bt.Stone})
	before = keep("build", before, each)
	if snowOn(s, b) != 0 || snowOn(s, above) != 0 || filmOn(s, above) != each || snowOn(s, Cell{6, 1, 2}) != each {
		t.Fatalf("covered snow: film on top %d", filmOn(s, above))
	}

	// Flood C. The delivered snow raises the pool into the upper layer,
	// over the ledge. The snow stays on the submerged bed.
	flooded := false
	for range 400 {
		fieldWaterStep(t, s, LiquidSystem{})
		if after := s.WaterBudget(); after.StoredML != before.StoredML || after.SnowML != before.SnowML {
			t.Fatalf("tick %d: rising pool changed storage: %+v", s.Tick, after)
		}
		if top, _ := s.liquids.index.top(c.X, c.Z); top > c.Y {
			flooded = true
			break
		}
	}
	if !flooded {
		t.Fatalf("pool never reached the ledge: %d L", litersOf(t, s, "wb_basin"))
	}
	t.Logf("tick %d: the %d L pool covers the ledge", s.Tick, litersOf(t, s, "wb_basin"))
	keep("flood", before, 0)
	if snowOn(s, c) != each || s.LabSnowAt(c.X, c.Z) != each/columnMLPerMM {
		t.Fatalf("submerged snow %d", snowOn(s, c))
	}
}

func TestSnowCheckpoint(t *testing.T) {
	deck := Cell{1, 4, 1}
	build := func() *State {
		s := winterState(t, fieldTestFill, nil)
		s.admitSnow(contracts.WeatherRegionNorthwest, 2)
		s.admitSnow(contracts.WeatherRegionNortheast, 3)
		// Rest the snow of one patch only, then keep more unapplied.
		i, _ := s.fields.patchIndex(s.bundle.fields.patchKey(deck.X, deck.Z))
		s.flushPatchRain(i)
		s.admitSnow(contracts.WeatherRegionNorthwest, 1)
		s.admitRain(contracts.WeatherRegionSoutheast, 1)
		p := s.fields.editPatch(i)
		j, _ := slices.BinarySearchFunc(p.Snow, deck, compareSnow)
		p.Snow[j].MeltRemainder = 1000*s.Clock.DayLengthMillis - 1 // the largest remainder
		return s
	}
	s := build()
	if snowOn(s, deck) != 500 {
		t.Fatalf("deck snow %d", snowOn(s, deck))
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	h, _, err := decodeEnvelopeForBundle(raw, s.bundle)
	if err != nil || h.Version != 18 || !bytes.HasPrefix(raw, []byte("SYMB\x12")) {
		t.Fatalf("expected format 18: %v", err)
	}
	r := requireRestores(t, s, "mid-snow")
	if r.WaterBudget() != s.WaterBudget() || r.fields.unflushedSnowML != s.fields.unflushedSnowML || r.fields.pendingSnowRegions != s.fields.pendingSnowRegions {
		t.Fatalf("restored budget %+v, want %+v", r.WaterBudget(), s.WaterBudget())
	}
	for _, next := range []*State{s, r} {
		next.admitSnow(contracts.WeatherRegionSouthwest, 2)
		next.flushRain()
		if err := next.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	if mustHash(t, s) != mustHash(t, r) || s.WaterBudget() != r.WaterBudget() {
		t.Fatal("restored snow diverged")
	}

	snowy := func(s *State) *fieldPatch {
		i, _ := s.fields.patchIndex(s.bundle.fields.patchKey(deck.X, deck.Z))
		return s.fields.editPatch(i)
	}
	for _, tc := range []struct {
		name, want string
		change     func(*State)
	}{
		{"negative snow", "invalid field snow 0", func(s *State) { snowy(s).Snow[0].ML = -1 }},
		{"empty snow", "invalid field snow 0", func(s *State) { snowy(s).Snow[0].ML = 0 }},
		{"negative melt remainder", "invalid field snow 0", func(s *State) { snowy(s).Snow[0].MeltRemainder = -1 }},
		{"whole melt remainder", "invalid field snow 0", func(s *State) { snowy(s).Snow[0].MeltRemainder = 1000 * s.Clock.DayLengthMillis }},
		{"duplicate snow bed", "snow index", func(s *State) {
			p := snowy(s)
			p.Snow = append(p.Snow[:1:1], p.Snow[0])
		}},
		{"unsorted snow", "snow index", func(s *State) {
			p := snowy(s)
			p.Snow[0], p.Snow[1] = p.Snow[1], p.Snow[0]
		}},
		{"future snow offset", "snow offset", func(s *State) { snowy(s).AppliedSnowMM[0] = 5 }},
		{"negative snow depth", "snow depth", func(s *State) { s.fields.SnowMM[3] = -1 }},
		{"negative snow counter", "field counters", func(s *State) { s.fields.ExcludedSnowML = -1 }},
		{"negative melt counter", "field counters", func(s *State) { s.fields.MeltML = -1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := build()
			if len(snowy(s).Snow) < 2 {
				t.Fatal("fixture needs two snowy beds in one patch")
			}
			tc.change(s)
			b, err := s.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpoint(b, s.bundle); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

// TestSnowUnderSoilLaw runs rain, soil and liquids together with a
// snowpack in place. The soil exchange flushes the snow onto the beds and
// leaves it as snow, every water step closes, and a restore just before
// the soil step continues identically.
func TestSnowUnderSoilLaw(t *testing.T) {
	systems := []System{RainSystem{}, SoilSystem{}, LiquidSystem{}}
	s := winterState(t, fieldTestFill, nil)
	holdPrecipitation(s, -50, 10)
	step := scheduledSteps(t, s, systems...)
	water := contracts.Tick((RainSystem{}).Cadence(s))
	soil := contracts.Tick((SoilSystem{}).Cadence(s))
	var r *State
	var restored func() StepOutput
	for s.Tick < soil+water {
		step()
		if restored != nil {
			restored()
		}
		if s.Tick%water == 0 {
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatalf("tick %d: %v", s.Tick, err)
			}
		}
		if s.Tick == soil-1 {
			if pending, resting := landSnow(s); pending != 64_000 || resting != 0 {
				t.Fatalf("before the soil step: %d mL pending, %d resting", pending, resting)
			}
			r = requireRestores(t, s, "before the soil step")
			restored = scheduledSteps(t, r, systems...)
		}
	}
	b := s.WaterBudget()
	if b.AdmittedSnowML != 64_000 || b.SnowML != b.AdmittedSnowML-b.MeltML || b.MeltML != 0 || b.AdmittedRainML != 0 {
		t.Fatalf("snow after the soil step: %+v", b)
	}
	if pending, resting := landSnow(s); pending != 0 || resting != 64_000 {
		t.Fatalf("after the soil step: %d mL pending, %d resting", pending, resting)
	}
	if r.Tick != s.Tick || mustHash(t, r) != mustHash(t, s) {
		t.Fatalf("restored run diverged at tick %d", s.Tick)
	}
	if rd := s.LabTickReading(); rd.WaterResidualML != 0 || rd.WaterResidualUL != 0 {
		t.Fatalf("lab residual %d mL, %d µL", rd.WaterResidualML, rd.WaterResidualUL)
	}
}

// holdAir sets every region's air temperature.
func holdAir(s *State, airDeciC int) {
	w := *s.weather
	for i := range w.Regions {
		w.Regions[i].TemperatureDeciC = airDeciC
	}
	s.weather = &w
}

// darkTick is the first soil step of a night, when the sun adds neither
// heat nor melt.
func darkTick(t *testing.T, s *State) contracts.Tick {
	t.Helper()
	step := contracts.Tick((SoilSystem{}).Cadence(s))
	day := contracts.Tick(s.Clock.DayLengthMillis / s.StepMillis)
	for tick := step; tick <= day+step; tick += step {
		if s.CelestialAt(tick).ClearDaylightPermille == 0 {
			return tick
		}
	}
	t.Fatal("no night")
	return 0
}

// snowRecord is the snowpack record of bed.
func snowRecord(t *testing.T, s *State, bed Cell) bedSnow {
	t.Helper()
	p := s.fieldPatchAt(bed.X, bed.Z)
	if p == nil {
		t.Fatalf("no patch at %v", bed)
	}
	i, ok := slices.BinarySearchFunc(p.Snow, bed, compareSnow)
	if !ok {
		t.Fatalf("no snow on %v", bed)
	}
	return p.Snow[i]
}

// pileSnow rests ml of snow on bed as if it had fallen there.
func pileSnow(t *testing.T, s *State, bed Cell, ml int64) {
	t.Helper()
	p := terrainPatch(t, s, bed)
	p.Snow = creditSnow(p.Snow, bed, ml)
	s.fields.AdmittedSnowML += ml
	s.fields.setActive(p.Key, true)
}

// TestMeltDegreeDay melts 4 mm per °C-day at 1 °C in the dark: one mm of
// water on each 250 mL column every quarter day, exactly.
func TestMeltDegreeDay(t *testing.T) {
	s := winterState(t, fieldTestFill, nil)
	if w := s.bundle.manifest.Climate.Winter; s.Clock.DayLengthMillis != 86_400_000 || w.MeltMmPerDegreeDay != 4 {
		t.Fatalf("fixture day %d ms, %d mm per °C-day", s.Clock.DayLengthMillis, w.MeltMmPerDegreeDay)
	}
	s.Tick = darkTick(t, s)
	holdAir(s, 10)
	// 10 mm of snow on each of the 64 northeast columns. The stone
	// support has no soil, so its film stays put between water steps.
	bed := Cell{10, 1, 1}
	s.admitSnow(contracts.WeatherRegionNortheast, 10)
	s.flushRain()
	if got := snowOn(s, bed); got != 2500 {
		t.Fatalf("snow on the stone %d mL", got)
	}
	before := s.WaterBudget()
	const step = 300_000
	for i := range s.Clock.DayLengthMillis / step {
		requireSoilStep(t, s.exchangeSoil(step))
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		switch i {
		case 0:
			// 4,000 µm/day × 250 mL/mm × 300,000 ms over 1,000 × 86,400,000.
			if b := snowRecord(t, s, bed); b.ML != 2497 || b.MeltRemainder != 40_800_000_000 || filmOn(s, bed) != 3 {
				t.Fatalf("first step: %+v, film %d", b, filmOn(s, bed))
			}
		case 143:
			if b := snowRecord(t, s, bed); b.ML != 2000 || b.MeltRemainder != 0 || filmOn(s, bed) != 500 {
				t.Fatalf("half a day: %+v, film %d", b, filmOn(s, bed))
			}
		}
	}
	b := s.WaterBudget()
	if r := snowRecord(t, s, bed); r.ML != 1500 || r.MeltRemainder != 0 || filmOn(s, bed) != 1000 {
		t.Fatalf("one day: %+v, film %d", r, filmOn(s, bed))
	}
	// Soil elsewhere evaporates. The film and snow change only by the melt.
	if b.MeltML-before.MeltML != 64_000 || b.SnowML != before.SnowML-64_000 || b.FilmML != before.FilmML+64_000 ||
		b.FilmEvaporationML != before.FilmEvaporationML {
		t.Fatalf("melt budget: before %+v, after %+v", before, b)
	}
	requireRestores(t, s, "melting snow")
}

// TestMeltDaylight holds a clear noon over 10 mm of snow. At −5 °C the sun
// melts nothing. At +1 °C it adds its term to the degree-day melt. Back
// below zero the melt and its remainder wait unchanged.
func TestMeltDaylight(t *testing.T) {
	s := winterState(t, fieldTestFill, nil)
	step := contracts.Tick((SoilSystem{}).Cadence(s))
	for tick := step; tick <= contracts.Tick(s.Clock.DayLengthMillis/s.StepMillis); tick += step {
		if s.CelestialAt(tick).ClearDaylightPermille > s.CelestialAt(s.Tick).ClearDaylightPermille {
			s.Tick = tick
		}
	}
	w := *s.weather
	for i := range w.Regions {
		w.Regions[i].CloudPermille = 0
	}
	s.weather = &w
	bed := Cell{10, 1, 1} // stone in the northeast
	s.admitSnow(contracts.WeatherRegionNortheast, 10)
	s.flushRain()
	light := s.soilForcing()[1].Light
	if light < 500 {
		t.Fatalf("noon light %d permille", light)
	}
	hour := func(air int) {
		t.Helper()
		holdAir(s, air)
		for range 12 {
			requireSoilStep(t, s.exchangeSoil(300_000))
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		}
	}
	hour(-50)
	if r := snowRecord(t, s, bed); r.ML != 2500 || r.MeltRemainder != 0 || s.WaterBudget().MeltML != 0 {
		t.Fatalf("sun melted snow at −5 °C: %+v, melt %d mL", r, s.WaterBudget().MeltML)
	}
	hour(10)
	// One hour of (4 mm/°C-day × 1 °C + 6 mm/sun-day × light) over 250 mL/mm.
	n := (100*4*10 + 6*light) * columnMLPerMM * millisPerHour
	want, rest := n/(1000*86_400_000), n%(1000*86_400_000)
	r := snowRecord(t, s, bed)
	if r.ML != 2500-want || r.MeltRemainder != rest || want <= 41 { // 41 mL is the degree-day term alone
		t.Fatalf("daylit melt: %+v, want %d mL melted and remainder %d", r, want, rest)
	}
	melted := s.WaterBudget().MeltML
	hour(-50)
	if after := snowRecord(t, s, bed); after != r || s.WaterBudget().MeltML != melted {
		t.Fatalf("frozen melt moved: %+v, was %+v", after, r)
	}
	requireRestores(t, s, "daylit melt")
}

// TestMeltRunsOffFrozenGround melts deep snow on a frozen dirt step. The
// soil takes none of it. The water runs down onto the stone below.
func TestMeltRunsOffFrozenGround(t *testing.T) {
	bed := Cell{2, 2, 2}
	m, cat := fieldTestInputs(t)
	m.Climate.Winter.Enabled = true
	m.Soil.Profiles[0].InfiltrationMmPerHour = 24
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Stone
		case (Cell{x, y, z}) == bed:
			return bt.Dirt
		}
		return air
	}, nil)
	s.Tick = darkTick(t, s)
	holdAir(s, 100)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000 // no film evaporation below
	}
	// 100 mm of snow insulates the one-bed zone, so it stays frozen.
	pileSnow(t, s, bed, 25_000)
	terrainPatch(t, s, bed).zoneAt(bed).TempDeciC = -10
	opening, _ := s.FieldAt(bed)
	before := s.WaterBudget()
	for range 12 {
		requireSoilStep(t, s.exchangeSoil(300_000))
		runoffFinish(t, s, surfaceVisitLimit)
	}
	b := s.WaterBudget()
	v, _ := s.FieldAt(bed)
	if v.WaterML != opening.WaterML || v.WaterRemainderUL != opening.WaterRemainderUL || v.TempDeciC > 0 || b.InfiltrationML != before.InfiltrationML {
		t.Fatalf("frozen zone took melt: %+v, was %+v", v, opening)
	}
	melted := b.MeltML - before.MeltML
	if melted <= 0 || b.RunoffML+b.SurfaceToSeaML-before.RunoffML-before.SurfaceToSeaML < melted || v.FilmML != 0 ||
		snowOn(s, bed) != 25_000-melted || b.StoredML != before.StoredML {
		t.Fatalf("melt of %d mL did not run off: film %d, %+v", melted, v.FilmML, b)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
}

// TestSubmergedSnowJoinsWater rests snow on the bed of a pool. The next
// soil step turns it into water on that bed, and the water joins the pool.
func TestSubmergedSnowJoinsWater(t *testing.T) {
	s := snowBasin(t, contracts.WaterBodyKindSea)
	s.Tick = darkTick(t, s)
	holdAir(s, -100) // no open-water evaporation
	bed := Cell{2, 1, 2}
	pileSnow(t, s, bed, 5000)
	start := litersOf(t, s, "wb_pool")
	before := s.WaterBudget()
	requireSoilStep(t, s.exchangeSoil(300_000))
	b := s.WaterBudget()
	if snowOn(s, bed) != 0 || b.MeltML-before.MeltML != 5000 || b.SnowML != before.SnowML-5000 ||
		b.StoredML != before.StoredML || b.StoredRemainderUL != before.StoredRemainderUL {
		t.Fatalf("submerged snow %d mL: before %+v, after %+v", snowOn(s, bed), before, b)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	requireRestores(t, s, "submerged melt")
	for range 20 {
		fieldWaterStep(t, s, LiquidSystem{})
	}
	b = s.WaterBudget()
	if litersOf(t, s, "wb_pool") != start+5 || filmOn(s, bed) != 0 || b.StoredML != before.StoredML {
		t.Fatalf("pool %d L (opening %d L), film %d: %+v", litersOf(t, s, "wb_pool"), start, filmOn(s, bed), b)
	}
}
