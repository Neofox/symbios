package world

import (
	"bytes"
	"maps"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// winterOrigin puts a field test volume on the patch grid, at −16, 0 blocks,
// as a winter world requires.
var winterOrigin = contracts.Vec3{X: -8}

// winterState is a field test world with winter enabled. Its default
// threshold turns precipitation into snow at or below 0 °C.
func winterState(t *testing.T, fill func(x, y, z int) uint16, bodies []contracts.WaterBody) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Climate.Winter.Enabled = true
	m.Blocks.Volume.Origin = winterOrigin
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

// TestSnowDisabledIsland: the installed island has winter since W2.2; with
// winter and its species' winter traits switched off, as W2.1 installed it,
// precipitation below freezing still falls as rain and nothing freezes.
func TestSnowDisabledIsland(t *testing.T) {
	if !islandState(t).bundle.manifest.Climate.Winter.Enabled {
		t.Fatal("the installed island has no winter")
	}
	cat := readWorldJSON[contracts.AssetManifest](t, "../../assets/runtime/manifest.json")
	m, w := bt.Island(t)
	m.Climate.Winter.Enabled = false
	for i := range m.Vegetation.Species {
		sp := &m.Vegetation.Species[i]
		sp.Dormancy, sp.Deciduous, sp.BareShadePermille = contracts.Dormancy{}, false, 0
	}
	bundle, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	_, entities := loadIsland(t)
	s, err := NewState(bundle, entities)
	if err != nil {
		t.Fatal(err)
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
	if err != nil || h.Version != 20 || !bytes.HasPrefix(raw, []byte("SYMB\x14")) {
		t.Fatalf("expected format 20: %v", err)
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

// meltStep is a frozen dirt step at (2, 2, 2) on stone, under 100 mm of snow
// that insulates its one-bed zone, at night in +1 °C air too humid for film
// to evaporate below.
func meltStep(t *testing.T) (*State, Cell) {
	t.Helper()
	bed := Cell{2, 2, 2}
	m, cat := fieldTestInputs(t)
	m.Climate.Winter.Enabled = true
	m.Blocks.Volume.Origin = winterOrigin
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
	pileSnow(t, s, bed, 25_000)
	terrainPatch(t, s, bed).zoneAt(bed).TempDeciC = -10
	return s, bed
}

// requireMeltRanOff checks that the frozen zone took none of the melt since
// opening and before, and that all of it ran off the bed.
func requireMeltRanOff(t *testing.T, s *State, bed Cell, opening FieldSample, before WaterBudget) {
	t.Helper()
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

// TestMeltRunsOffFrozenGround melts deep snow on a frozen dirt step. The
// soil takes none of it. The water runs down onto the stone below.
func TestMeltRunsOffFrozenGround(t *testing.T) {
	s, bed := meltStep(t)
	opening, _ := s.FieldAt(bed)
	before := s.WaterBudget()
	for range 12 {
		requireSoilStep(t, s.exchangeSoil(300_000))
		runoffFinish(t, s, surfaceVisitLimit)
	}
	requireMeltRanOff(t, s, bed, opening, before)
}

// TestMeltRunsOffThroughTheKernel is TestMeltRunsOffFrozenGround through the
// kernel's soil and liquid steps for an hour: the soil step melts the snow
// into film, and the water steps route it off the frozen bed. The balances
// hold on every water step, and a run restored mid-hour ends identical.
func TestMeltRunsOffThroughTheKernel(t *testing.T) {
	s, bed := meltStep(t)
	opening, _ := s.FieldAt(bed)
	before := s.WaterBudget()
	systems := []System{SoilSystem{}, LiquidSystem{}}
	step := scheduledSteps(t, s, systems...)
	water := contracts.Tick((LiquidSystem{}).Cadence(s))
	end := s.Tick + contracts.Tick(millisPerHour/s.StepMillis)
	var r *State
	var restored func() StepOutput
	for s.Tick < end {
		step()
		if restored != nil {
			restored()
		}
		if s.Tick%water == 0 {
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatalf("tick %d: %v", s.Tick, err)
			}
		}
		if r == nil && s.WaterBudget().MeltML > before.MeltML && s.Tick%water == 1 {
			r = requireRestores(t, s, "melt on its way off the bed")
			restored = scheduledSteps(t, r, systems...)
		}
	}
	if r == nil {
		t.Fatal("nothing melted")
	}
	requireMeltRanOff(t, s, bed, opening, before)
	if r.Tick != s.Tick || mustHash(t, r) != mustHash(t, s) {
		t.Fatalf("restored run diverged at tick %d", s.Tick)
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

// coverState is a flat winter world of 320 × 16 × 256 columns, aligned to the
// patch grid, so 80 × 64 patches: 5,120 in all. Its floor is dirt at y = 1.
func coverState(t *testing.T) *State {
	t.Helper()
	small, _ := fieldTestInputs(t)
	m, cat := liquidTestInputs(t, 320, 16, 256, bt.Rules(16, 16, 16).Materials)
	m.Blocks.Volume.Origin = contracts.Vec3{X: -8, Z: -8} // −16 blocks, a multiple of 4
	m.Climate, m.Soil = small.Climate, small.Soil
	m.Climate.Winter.Enabled = true
	w := bt.World(m.Blocks, coverFill, bt.ContactWet(m.Blocks, coverFill), nil)
	w.WorldID = m.WorldID
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func coverFill(x, y, z int) uint16 {
	switch y {
	case 0:
		return bt.Bedrock
	case 1:
		return bt.Dirt
	}
	return bt.Air
}

// patchCorner is the local block column of a patch's smallest corner.
func patchCorner(s *State, p *fieldPatch) (x, z int) {
	r := s.bundle.fields
	return p.Key.ChunkX*16 + p.Key.Offset%4*4 - r.originX, p.Key.ChunkZ*16 + p.Key.Offset/4*4 - r.originZ
}

// patchesWhere returns the indices of the patches whose corner satisfies in,
// in the (z, x) order of the published list.
func patchesWhere(s *State, in func(x, z int) bool) []int {
	type at struct{ i, x, z int }
	var found []at
	for i, p := range s.fields.Patches {
		if x, z := patchCorner(s, p); in(x, z) {
			found = append(found, at{i, x, z})
		}
	}
	slices.SortFunc(found, func(a, b at) int {
		if a.z != b.z {
			return a.z - b.z
		}
		return a.x - b.x
	})
	out := make([]int, len(found))
	for k, f := range found {
		out[k] = f.i
	}
	return out
}

// restSnow lays mm of snow on every top bed of the listed patches, as if it
// had fallen and been applied.
func restSnow(s *State, patches []int, ml int64) {
	for _, i := range patches {
		p := s.fields.editPatch(i)
		p.Snow = p.Snow[:0]
		for j := range p.terrain {
			if !p.sheltered(j) {
				p.Snow = creditSnow(p.Snow, p.terrain[j].bed, ml)
			}
		}
		s.fields.AdmittedSnowML += ml * int64(len(p.Snow))
		s.fields.setActive(p.Key, true)
	}
}

// coverStep runs one soil step on the next soil tick and returns its events.
func coverStep(t *testing.T, s *State) []contracts.SnowCoverChangedEvent {
	t.Helper()
	step := contracts.Tick((SoilSystem{}).Cadence(s))
	s.Tick = (s.Tick/step + 1) * step
	var out StepOutput
	(SoilSystem{}).Step(s, &out)
	if out.Err != nil {
		t.Fatal(out.Err)
	}
	var events []contracts.SnowCoverChangedEvent
	for _, e := range out.Events {
		ev := e.Payload.SnowCoverChangedEvent
		if ev == nil {
			t.Fatalf("soil emitted %s", e.Payload.Type())
		}
		events = append(events, *ev)
	}
	return events
}

func requireOrdered(t *testing.T, patches []contracts.SnowPatch) {
	t.Helper()
	for i := 1; i < len(patches); i++ {
		a, b := patches[i-1], patches[i]
		if a.Z > b.Z || a.Z == b.Z && a.X >= b.X {
			t.Fatalf("patch %d (%d, %d) does not follow (%d, %d) in z then x order", i, b.X, b.Z, a.X, a.Z)
		}
	}
}

func TestSnowCoverSpec(t *testing.T) {
	if e := (SoilSystem{}).Spec().Emits; !slices.Equal(e, []string{"snow_cover_changed"}) {
		t.Fatalf("soil emits %v", e)
	}
}

// TestSnowCoverEvents lays deep snow over a 256 × 256 column quadrant, which
// flips 4,096 patches into one event. The next identical step emits nothing.
// Melting to bare emits level 0 for the same patches.
func TestSnowCoverEvents(t *testing.T) {
	s := coverState(t)
	holdAir(s, -100)
	quadrant := patchesWhere(s, func(x, z int) bool { return x < 256 && z < 256 })
	if len(quadrant) != 4096 {
		t.Fatalf("%d patches in the quadrant", len(quadrant))
	}
	restSnow(s, quadrant, 5000) // 20 mm on each column: deep
	events := coverStep(t, s)
	if len(events) != 1 || len(events[0].Patches) != 4096 {
		t.Fatalf("%d events, first with %d patches", len(events), len(events[0].Patches))
	}
	requireOrdered(t, events[0].Patches)
	if first, last := events[0].Patches[0], events[0].Patches[4095]; first != (contracts.SnowPatch{X: 0, Z: 0, Level: 2}) || last != (contracts.SnowPatch{X: 252, Z: 252, Level: 2}) {
		t.Fatalf("first %+v, last %+v", first, last)
	}
	if got := s.snowCover(); len(got) != 4096 || got[0].Level != 2 {
		t.Fatalf("published cover has %d patches", len(got))
	}
	if events := coverStep(t, s); len(events) != 0 {
		t.Fatalf("an identical step emitted %d events", len(events))
	}
	requireRestores(t, s, "deep snow")

	// A warm day melts 100 mL a bed away completely, leaving the ground bare.
	restSnow(s, quadrant, 100)
	holdAir(s, 500)
	events = coverStep(t, s)
	if len(events) != 1 || len(events[0].Patches) != 4096 {
		t.Fatalf("melt: %d events", len(events))
	}
	for _, p := range events[0].Patches {
		if p.Level != 0 {
			t.Fatalf("melt left %+v", p)
		}
	}
	if len(s.snowCover()) != 0 {
		t.Fatal("bare ground is still published")
	}
	if events := coverStep(t, s); len(events) != 0 {
		t.Fatalf("a bare step emitted %d events", len(events))
	}
}

// TestSnowCoverChunking changes 4,097 patches at once: two events, the first
// full, in z then x order across both.
func TestSnowCoverChunking(t *testing.T) {
	s := coverState(t)
	holdAir(s, -100)
	all := patchesWhere(s, func(x, z int) bool { return true })
	restSnow(s, all[:4097], 500) // 2 mm: a dusting
	events := coverStep(t, s)
	if len(events) != 2 || len(events[0].Patches) != 4096 || len(events[1].Patches) != 1 {
		t.Fatalf("%d events", len(events))
	}
	last := events[1].Patches[0]
	x, z := patchCorner(s, s.fields.Patches[all[4096]])
	if last != (contracts.SnowPatch{X: int64(x), Z: int64(z), Level: 1}) {
		t.Fatalf("last patch %+v, want (%d, %d)", last, x, z)
	}
	both := slices.Concat(events[0].Patches, events[1].Patches)
	requireOrdered(t, both)
	for _, p := range both {
		if p.Level != 1 {
			t.Fatalf("patch %+v", p)
		}
	}
}

// TestSnowCoverLevels reads the mean over a patch's exposed top beds, with
// snow not yet applied counting as the lazy catch will rest it.
func TestSnowCoverLevels(t *testing.T) {
	s := coverState(t)
	holdAir(s, -100)
	all := patchesWhere(s, func(x, z int) bool { return x == 0 && z == 0 })
	p := s.fields.editPatch(all[0])
	// Half the columns hold 4 mm, half none: a 2 mm mean, a dusting.
	for j := range p.terrain {
		if x, _ := patchColumn(p, j); x%2 == 0 {
			p.Snow = creditSnow(p.Snow, p.terrain[j].bed, 1000)
		}
	}
	if got := s.patchCover(s.fields.Patches[all[0]], s.iceCover()); got != 1 {
		t.Fatalf("half-covered patch has level %d", got)
	}
	for j := range p.terrain {
		p.Snow = creditSnow(p.Snow, p.terrain[j].bed, 5000)
	}
	if got := s.patchCover(s.fields.Patches[all[0]], s.iceCover()); got != 2 {
		t.Fatalf("deep patch has level %d", got)
	}
	clear(p.Snow)
	p.Snow = nil
	// Snow that fell but is not yet applied counts.
	s.admitSnow(contracts.WeatherRegionNorthwest, 3)
	if got := s.patchCover(s.fields.Patches[all[0]], s.iceCover()); got != 1 {
		t.Fatalf("unapplied 3 mm gives level %d", got)
	}
	s.admitSnow(contracts.WeatherRegionNorthwest, 17)
	if got := s.patchCover(s.fields.Patches[all[0]], s.iceCover()); got != 2 {
		t.Fatalf("unapplied 20 mm gives level %d", got)
	}
}

func patchColumn(p *fieldPatch, j int) (x, z int) { return p.terrain[j].bed.X, p.terrain[j].bed.Z }

// TestSnowCoverCheckpoint restores the published level so that the next
// identical step fires nothing, and rejects a level above 2.
func TestSnowCoverCheckpoint(t *testing.T) {
	s := coverState(t)
	holdAir(s, -100)
	some := patchesWhere(s, func(x, z int) bool { return x < 64 && z < 8 })
	restSnow(s, some[:8], 500)
	restSnow(s, some[8:16], 5000)
	if events := coverStep(t, s); len(events) != 1 || len(events[0].Patches) != 16 {
		t.Fatalf("events %+v", events)
	}
	r := requireRestores(t, s, "cover")
	if want := s.snowCover(); !slices.Equal(r.snowCover(), want) || len(want) != 16 {
		t.Fatal("the restored cover differs")
	}
	holdAir(r, -100)
	r.Tick = s.Tick
	if events := coverStep(t, r); len(events) != 0 {
		t.Fatalf("a restored world fired %d events", len(events))
	}
	bad := s.Clone()
	bad.fields.editPatch(some[0]).CoverLevel = 3
	raw, err := bad.MarshalCheckpoint()
	if err == nil {
		_, err = RestoreCheckpoint(raw, bad.bundle)
	}
	if err == nil || !strings.Contains(err.Error(), "cover") {
		t.Fatalf("a level 3 checkpoint gave %v", err)
	}
}

// TestSnowCoverDisabled keeps the island's stream free of snow events.
func TestSnowCoverDisabled(t *testing.T) {
	s := islandState(t)
	holdAir(s, -100)
	if events := coverStep(t, s); len(events) != 0 || len(s.snowCover()) != 0 {
		t.Fatalf("a winterless world published snow: %d events", len(events))
	}
}

// TestBlocksSnowDownload lists snowy patches in the download, absent when
// there are none, and moves the world fingerprint with them.
func TestBlocksSnowDownload(t *testing.T) {
	s := coverState(t)
	holdAir(s, -100)
	bare, err := s.BlockWorld([]int{})
	if err != nil {
		t.Fatal(err)
	}
	if bare.Format != 3 || bare.Snow != nil {
		t.Fatalf("bare download: format %d, snow %v", bare.Format, bare.Snow)
	}
	bareFP := s.BlocksFingerprint()
	patches := patchesWhere(s, func(x, z int) bool { return z < 8 && x < 12 })
	restSnow(s, patches[:3], 500)   // z 0: x 0, 4, 8
	restSnow(s, patches[3:4], 5000) // z 4, x 0
	coverStep(t, s)
	w, err := s.BlockWorld([]int{})
	if err != nil {
		t.Fatal(err)
	}
	want := []contracts.SnowColumn{{X: 0, Z: 0, Level: 1}, {X: 4, Z: 0, Level: 1}, {X: 8, Z: 0, Level: 1}, {X: 0, Z: 4, Level: 2}}
	if !slices.Equal(w.Snow, want) {
		t.Fatalf("snow %v, want %v", w.Snow, want)
	}
	if w.Fingerprint == bareFP || w.Fingerprint != s.BlocksFingerprint() {
		t.Fatal("snow did not move the world fingerprint")
	}
	if _, err := contracts.Encode(w); err != nil {
		t.Fatal(err)
	}
	// Melt it: the member goes away and the fingerprint returns.
	restSnow(s, patches[:4], 10)
	holdAir(s, 500)
	coverStep(t, s)
	melted, err := s.BlockWorld([]int{})
	if err != nil {
		t.Fatal(err)
	}
	if melted.Snow != nil || melted.Fingerprint != bareFP {
		t.Fatalf("melted download: snow %v, fingerprint %s want %s", melted.Snow, melted.Fingerprint, bareFP)
	}
}

// TestObserveSnowCover marks the exposed top blocks of snowy patches, with the
// patch's level, and nothing else.
func TestObserveSnowCover(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Climate.Winter.Enabled = true
	m.Blocks.Volume.Origin = contracts.Vec3{} // where creatureAt stands
	s := liquidTestState(t, m, cat, fieldTestFill, nil, creatureAt("ent_000001", Cell{5, 2, 5}))
	// The patch under the creature is deep, the patch to its east a dusting.
	deep, dusting := Cell{5, 1, 5}, Cell{9, 1, 5}
	terrainPatch(t, s, deep).CoverLevel = 2
	terrainPatch(t, s, dusting).CoverLevel = 1
	obs := mustObserve(t, s, "ent_000001")
	var nDeep, nDusting, nBare int
	for _, b := range obs.Blocks.Nearby {
		c := cellOf(b.B)
		p := s.fieldPatchAt(c.X, c.Z)
		var want *contracts.SnowCover
		top := false
		if p != nil {
			if k, ok := slices.BinarySearchFunc(p.terrain, c, compareSurface); ok {
				top = !p.sheltered(k)
			}
			switch p.CoverLevel {
			case 1:
				want = new(contracts.SnowCover)
				*want = contracts.SnowCoverDusting
			case 2:
				want = new(contracts.SnowCover)
				*want = contracts.SnowCoverDeep
			}
		}
		if !top {
			want = nil
		}
		switch {
		case (b.SnowCover == nil) != (want == nil) || b.SnowCover != nil && *b.SnowCover != *want:
			t.Fatalf("block %v: snow cover %v, want %v", b.B, b.SnowCover, want)
		case b.SnowCover == nil:
			nBare++
		case *b.SnowCover == contracts.SnowCoverDeep:
			nDeep++
		default:
			nDusting++
		}
	}
	if nDeep == 0 || nDusting == 0 || nBare == 0 {
		t.Fatalf("%d deep, %d dusting, %d bare blocks seen", nDeep, nDusting, nBare)
	}
	// With the patch levels cleared, no block carries the cue.
	terrainPatch(t, s, deep).CoverLevel = 0
	terrainPatch(t, s, dusting).CoverLevel = 0
	for _, b := range mustObserve(t, s, "ent_000001").Blocks.Nearby {
		if b.SnowCover != nil {
			t.Fatalf("bare block %v has cover", b.B)
		}
	}
}

// TestFrozenPondShowsSnow: 30 mm of snow fall on the frozen pond (x 4–7) and
// lie on its ice, held in transit until the thaw. The ice's top counts as an
// exposed top, so the four patches over the pond publish deep cover and the
// download lists them. After the thaw the pond takes the snow as water and
// its patches go bare.
func TestFrozenPondShowsSnow(t *testing.T) {
	s := pondState(t, true)
	freezeAll(t, s)
	for _, r := range weatherRegions {
		s.admitSnow(r, 30)
	}
	if held := s.WaterBudget().TransitML; held != 64*30*columnMLPerMM {
		t.Fatalf("the ice holds %d mL", held)
	}
	onPond := func(events []contracts.SnowCoverChangedEvent) map[int64]int64 {
		got := map[int64]int64{}
		for _, e := range events {
			for _, p := range e.Patches {
				if p.X == 4 {
					got[p.Z] = p.Level
				}
			}
		}
		return got
	}
	deep := map[int64]int64{0: 2, 4: 2, 8: 2, 12: 2}
	if got := onPond(coverStep(t, s)); !maps.Equal(got, deep) {
		t.Fatalf("the frozen pond's patches published %v, want %v", got, deep)
	}
	if got := s.snowCover(); !slices.Contains(got, contracts.SnowColumn{X: 4, Z: 8, Level: 2}) {
		t.Fatalf("the download lists %v", got)
	}
	requireIceRestores(t, s, "snow on the ice")
	holdAir(s, 50)
	for range testThawMS/waterStepMS + 1 {
		iceStep(t, s)
	}
	if s.bodyFrozen("wb_pond") || s.WaterBudget().TransitML != 0 {
		t.Fatalf("not thawed and delivered: %+v", s.WaterBudget())
	}
	bare := map[int64]int64{0: 0, 4: 0, 8: 0, 12: 0}
	if got := onPond(coverStep(t, s)); !maps.Equal(got, bare) {
		t.Fatalf("the thawed pond's patches published %v, want %v", got, bare)
	}
}

// TestDugAwayPatchPublishesBare: the patch x 8–11, z 8–11 holds one dirt block
// at (8,0,8) over the open floor, under deep snow. Digging it deletes the
// patch, and the dig publishes the patch at level 0 in the same step, after
// its blocks_changed: a viewer would otherwise keep the deep cover until a
// reload.
func TestDugAwayPatchPublishesBare(t *testing.T) {
	m, cat := iceInputs(t, true)
	in := func(x, z int) bool { return x >= 8 && x <= 11 && z >= 8 && z <= 11 }
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case in(x, z) && x == 8 && z == 8 && y == 0:
			return bt.Dirt
		case in(x, z) || y > 0:
			return bt.Air
		}
		return bt.Bedrock
	}, nil, creatureAt("ent_000001", Cell{7, 1, 8}))
	holdAir(s, -100)
	patch := patchesWhere(s, func(x, z int) bool { return x == 8 && z == 8 })
	restSnow(s, patch, 5000)
	if events := coverStep(t, s); len(events) != 1 || !slices.Contains(events[0].Patches, contracts.SnowPatch{X: 8, Z: 8, Level: 2}) {
		t.Fatalf("cover %+v", events)
	}
	cmd := workCommand(s, "cmd_dig000001", digAction(8, 0, 8))
	o, out := finishWork(t, s, cmd)
	if o.Status != contracts.ActionStatusCompleted {
		t.Fatalf("dig %+v", o)
	}
	var types []string
	var snow *contracts.SnowCoverChangedEvent
	for _, d := range out.Events {
		wireDraft(t, s, d)
		types = append(types, d.Payload.Type())
		if e := d.Payload.SnowCoverChangedEvent; e != nil {
			snow = e
		}
	}
	want := []string{"blocks_changed", "snow_cover_changed", "inventory_changed", "action_status_changed"}
	if !slices.Equal(types, want) || snow == nil || !slices.Equal(snow.Patches, []contracts.SnowPatch{{X: 8, Z: 8, Level: 0}}) {
		t.Fatalf("the dig drafted %v, cover %+v", types, snow)
	}
	if s.fieldPatchAt(8, 8) != nil || slices.ContainsFunc(s.snowCover(), func(c contracts.SnowColumn) bool { return c.X == 8 && c.Z == 8 }) {
		t.Fatal("the dug-away patch is still published")
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	if events := coverStep(t, s); len(events) != 0 {
		t.Fatalf("the next soil step published %+v", events)
	}
	requireRestores(t, s, "a dug-away covered patch")
}
