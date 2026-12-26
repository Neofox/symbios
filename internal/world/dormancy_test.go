package world

import (
	"bytes"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

var dormancyBed = Cell{1, 1, 1}

// dormancyWorld is rootWorld's one 25 L bed at latitude 40° with a 25° tilt
// on a 60-day year, so the day length changes. Its perennial enters
// dormancy once the sun is up for at most 460‰ of the day, with air memory
// at or below 6 °C, wakes after 30 minutes of soil at or above 8 °C on
// lengthening days and tolerates frost down to −30 °C. The bed starts at
// 30 °C and the air memory at 12 °C. Dormancy needs winter, and so the
// patch grid: the volume moves to winterOrigin, carrying the plant.
func dormancyWorld(t *testing.T, fill int64, edit func(*c.SpeciesProfile, *c.PlantFounder)) *State {
	t.Helper()
	s := rootWorldWith(t, fill, 100, 2, func(m *c.WorldManifest) {
		m.Climate.Winter.Enabled = true
		m.Blocks.Volume.Origin = winterOrigin
		m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 40, 25
		sp := &m.Vegetation.Species[0]
		sp.ReproductiveMode = "perennial"
		sp.Dormancy = c.Dormancy{EnterDayLengthPermille: 460, EnterAtOrBelowDeciC: 60, WakeAtOrAboveDeciC: 80, WakeAfterMs: 1_800_000, FrostLimitDeciC: -300}
		if edit != nil {
			edit(sp, &m.Vegetation.Founders[0])
		}
	}, rootID)
	if dormancyStep(s) != 300_000 {
		t.Fatal("expected five-minute vegetation intervals")
	}
	dormancyAir(s, 120)
	return s
}

func dormancyStep(s *State) int64 { return int64((SoilSystem{}).Cadence(s)) * s.StepMillis }

// dormancyDay moves the clock to noon of the given day.
func dormancyDay(s *State, day int64) {
	s.Tick = c.Tick(day * s.Clock.DayLengthMillis / s.StepMillis)
}

func dormancyAir(s *State, deciC int) {
	for i := range s.weather.Regions {
		s.weather.Regions[i].TemperatureMemory = deciC * weatherMemory
	}
}

func dormancySoil(t *testing.T, s *State, deciC int64) {
	t.Helper()
	terrainPatch(t, s, dormancyBed).Zones[0].TempDeciC = deciC
}

// dormancyInterval runs one soil allocation and vegetation pass, as the
// kernel does every 3,000 ticks, then advances the clock to the next one.
// Weather and soil temperature stay where the test put them.
func dormancyInterval(t *testing.T, s *State) StepOutput {
	t.Helper()
	requireSoilStep(t, s.allocateRoots(dormancyStep(s)))
	var out StepOutput
	if err := s.vegetationStep(&out); err != nil {
		t.Fatal(err)
	}
	if err := s.checkPlantBalance(); err != nil {
		t.Fatal(err)
	}
	s.Tick += c.Tick((SoilSystem{}).Cadence(s))
	return out
}

func dormancyDayIntervals(s *State) int { return int(s.Clock.DayLengthMillis / dormancyStep(s)) }

func TestDormancyEntersBeforeFrost(t *testing.T) {
	for _, tc := range []struct {
		name    string
		day     int64
		memory  int
		dormant bool
	}{
		{"short cool day", 36, 40, true},
		{"short warm day", 36, 120, false},
		{"long cool day", 2, 40, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := dormancyWorld(t, 500, nil)
			dormancyDay(s, tc.day)
			dormancyAir(s, tc.memory)
			if sky := s.CelestialAt(s.Tick); (sky.DayLengthPermille <= 460) != (tc.day == 36) {
				t.Fatal("day length", sky.DayLengthPermille)
			}
			// The bed is still at 30 °C: the trigger runs ahead of any frost.
			dormancyInterval(t, s)
			p := &s.plants.Records[0]
			if p.Dormant != tc.dormant || p.WarmMS != 0 || p.Bare {
				t.Fatalf("dormant %t, warmth %d, bare %t; want dormant %t", p.Dormant, p.WarmMS, p.Bare, tc.dormant)
			}
		})
	}
}

func TestReentersOnColdShortDay(t *testing.T) {
	s := dormancyWorld(t, 500, nil)
	dormancyDay(s, 55)
	p := &s.plants.Records[0]
	p.Dormant = true
	// A late-winter thaw on lengthening days wakes it after six warm intervals.
	for i := range 6 {
		if !p.Dormant {
			t.Fatal("woke early", i)
		}
		dormancyInterval(t, s)
	}
	if p.Dormant {
		t.Fatal("the thaw did not wake it")
	}
	if sky := s.CelestialAt(s.Tick); sky.DaysShortening() || sky.DayLengthPermille > 460 {
		t.Fatal("expected short, lengthening days", sky)
	}
	dormancyInterval(t, s)
	if p.Dormant {
		t.Fatal("re-hardened while the air memory was warm")
	}
	dormancyAir(s, 40)
	dormancyInterval(t, s)
	if !p.Dormant || p.WarmMS != 0 {
		t.Fatal("did not re-harden on a cold short day")
	}
}

func TestDormantIgnoresColdAndDrought(t *testing.T) {
	for _, dormant := range []bool{true, false} {
		s := dormancyWorld(t, 0, nil)
		dormancySoil(t, s, -50)
		p := &s.plants.Records[0]
		p.Dormant = dormant
		condition := p.ConditionPermille
		for range dormancyDayIntervals(s) {
			dormancyInterval(t, s)
		}
		if !dormant {
			if p.ConditionPermille >= condition || p.StressMS == 0 {
				t.Fatal("the awake control kept its condition", p.ConditionPermille, p.StressMS)
			}
			continue
		}
		if p.ConditionPermille != condition || p.ConditionRemainder != 0 || p.StressMS != 0 || !p.Dormant ||
			p.WaterRequestedML != 0 || p.NutrientsRequested != 0 || p.LimitingFactor != "none" || s.fields.UptakeML != 0 {
			t.Fatalf("dormant plant responded: %+v, stress %d", p.RootSample, p.StressMS)
		}
	}

	// Held stress neither clears nor builds, even at zero condition.
	s := dormancyWorld(t, 0, nil)
	dormancySoil(t, s, -50)
	p := &s.plants.Records[0]
	p.Dormant, p.ConditionPermille, p.StressMS = true, 0, 3_600_000
	for range 12 {
		dormancyInterval(t, s)
	}
	if p.ConditionPermille != 0 || p.StressMS != 3_600_000 {
		t.Fatal("held stress changed", p.StressMS)
	}
}

func TestDormantFrostLimit(t *testing.T) {
	for _, tc := range []struct {
		soil    int64
		lowered bool
	}{{-300, false}, {-350, true}} {
		s := dormancyWorld(t, 500, nil)
		dormancySoil(t, s, tc.soil)
		p := &s.plants.Records[0]
		p.Dormant = true
		condition := p.ConditionPermille
		for range 12 {
			dormancyInterval(t, s)
		}
		if (p.ConditionPermille < condition) != tc.lowered || !p.Dormant || tc.lowered && p.LimitingFactor != "cold" {
			t.Fatalf("soil %d: condition %d from %d, factor %s", tc.soil, p.ConditionPermille, condition, p.LimitingFactor)
		}
	}
}

func TestWakeNeedsLengtheningDays(t *testing.T) {
	// Warm soil on shortening days, for three days from day 38, keeps it dormant.
	s := dormancyWorld(t, 500, nil)
	dormancyDay(s, 38)
	p := &s.plants.Records[0]
	p.Dormant = true
	for range 3 * dormancyDayIntervals(s) {
		dormancyInterval(t, s)
		if !p.Dormant || p.WarmMS != 0 {
			t.Fatal("woke while the days shorten", s.Tick)
		}
	}

	// From day 2 the days lengthen. The warm run must be unbroken.
	s = dormancyWorld(t, 500, nil)
	dormancyDay(s, 2)
	p = &s.plants.Records[0]
	p.Dormant = true
	dt := dormancyStep(s)
	for range 3 {
		dormancyInterval(t, s)
	}
	dormancySoil(t, s, 50)
	dormancyInterval(t, s)
	if !p.Dormant || p.WarmMS != 0 {
		t.Fatal("a cool interval kept the warm run", p.WarmMS)
	}
	dormancySoil(t, s, 300)
	wake := s.bundle.species[p.Species].Dormancy.WakeAfterMs
	for elapsed := dt; elapsed < wake; elapsed += dt {
		dormancyInterval(t, s)
		if !p.Dormant || p.WarmMS != elapsed {
			t.Fatalf("after %d ms: dormant %t, warmth %d", elapsed, p.Dormant, p.WarmMS)
		}
	}
	dormancyInterval(t, s)
	if p.Dormant || p.WarmMS != 0 {
		t.Fatal("did not wake after wakeAfterMs")
	}
}

func TestDormantMaintenance(t *testing.T) {
	for _, tc := range []struct{ permille, paid int64 }{{0, 0}, {100, 10}, {1000, 100}} {
		s := dormancyWorld(t, 500, func(sp *c.SpeciesProfile, f *c.PlantFounder) {
			sp.MaintenancePerDay, sp.Dormancy.MaintenancePermille = 100, tc.permille
			f.Biomass = 1000
		})
		dormancySoil(t, s, 50) // too cool to wake, far above the frost limit
		p := &s.plants.Records[0]
		p.Dormant = true
		biomass, age, progress := p.Biomass, p.AgeMS, p.ProgressPermille
		for range dormancyDayIntervals(s) {
			dormancyInterval(t, s)
		}
		if paid := biomass - p.Biomass; paid != tc.paid || p.AgeMS != age+s.Clock.DayLengthMillis ||
			p.ProgressPermille != progress || p.ProgressRemainder != 0 || p.ProductionRemainder != 0 {
			t.Fatalf("permille %d: paid %d, want %d; age %d from %d; progress %d", tc.permille, paid, tc.paid, p.AgeMS, age, p.ProgressPermille)
		}
	}

	// The fruiting timer and seed release wait out the winter.
	s := dormancyWorld(t, 500, nil)
	dormancySoil(t, s, 50)
	p := &s.plants.Records[0]
	sp := s.bundle.species[p.Species]
	p.enter(sp, "fruiting")
	p.ProgressPermille, p.Dormant = 999, true
	p.projectEntity(s.Entity(rootID), sp)
	for range dormancyDayIntervals(s) {
		dormancyInterval(t, s)
	}
	if p.Stage != "fruiting" || p.ProgressPermille != 999 || p.ProgressRemainder != 0 || len(s.plants.Lots) != 0 {
		t.Fatalf("fruit advanced while dormant: %s %d", p.Stage, p.ProgressPermille)
	}

	// A winter is part of a tree's life: a dormant plant still dies of age.
	s = dormancyWorld(t, 500, nil)
	dormancySoil(t, s, 50)
	p = &s.plants.Records[0]
	p.Dormant = true
	p.AgeMS = s.bundle.species[p.Species].MaxAgeMs - 1
	dormancyInterval(t, s)
	if p.Stage != "withered" || p.Dormant || p.WarmMS != 0 || p.Bare || len(s.plants.changes) != 1 || s.plants.changes[0].cause != "age" {
		t.Fatalf("stage %s, dormant %t, changes %v", p.Stage, p.Dormant, s.plants.changes)
	}
	requireRestores(t, s, "withered while dormant")
}

// TestWinterTraitsCrossCheck: compileSpecies refuses a frost limit at or
// above the wake threshold, dormancy on an annual, a deciduous species
// without dormancy and bare-crown shade on a species that keeps its leaves.
// dormancyWorld's perennial and its deciduous variant compile; the fieldlab
// bundle sets none of these traits, and the island and the seasons lab set
// them consistently (TestInstalledWinterTraits).
func TestWinterTraitsCrossCheck(t *testing.T) {
	s := dormancyWorld(t, 0, nil)
	for _, tc := range []struct {
		name string
		edit func(*c.SpeciesProfile)
		want string
	}{
		{"dormant perennial", func(*c.SpeciesProfile) {}, ""},
		{"frost limit just below waking", func(sp *c.SpeciesProfile) { sp.Dormancy.FrostLimitDeciC = sp.Dormancy.WakeAtOrAboveDeciC - 1 }, ""},
		{"deciduous with bare shade", func(sp *c.SpeciesProfile) { sp.Deciduous, sp.BareShadePermille = true, 150 }, ""},
		{"frost limit at waking", func(sp *c.SpeciesProfile) { sp.Dormancy.FrostLimitDeciC = sp.Dormancy.WakeAtOrAboveDeciC }, "frost limit"},
		{"dormant annual", func(sp *c.SpeciesProfile) { sp.ReproductiveMode = "annual" }, "perennial"},
		{"deciduous without dormancy", func(sp *c.SpeciesProfile) { sp.Dormancy, sp.Deciduous = c.Dormancy{}, true }, "deciduous"},
		{"bare shade without deciduous", func(sp *c.SpeciesProfile) { sp.BareShadePermille = 150 }, "bare-crown shade"},
	} {
		err := compileSpeciesWith(s, tc.edit)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

// TestInstalledWinterTraits: the fieldlab manifest sets no winter trait, every
// species of the island and the seasons lab passes the checks, and the island
// (seasons since W2.2) carries the seasons lab's winter traits on each species
// they share.
func TestInstalledWinterTraits(t *testing.T) {
	lab := map[c.Slug]c.SpeciesProfile{}
	for _, dir := range []string{"seasonlab", "island", "fieldlab"} {
		m := readWorldJSON[c.WorldManifest](t, "../../worlds/"+dir+"/manifest.json")
		for i := range m.Vegetation.Species {
			sp := &m.Vegetation.Species[i]
			switch dir {
			case "seasonlab":
				lab[sp.Slug] = *sp
			case "island":
				l, ok := lab[sp.Slug]
				// Non-dispersing island perennials share the lab trees' winter
				// cycles. The giant mushroom grows without sunlight.
				switch sp.Slug {
				case "flora.beehive_tree":
					l, ok = lab["flora.oak"]
				case "flora.giant_mushroom", "flora.flower_bank":
					l, ok = lab["flora.pine"]
					l.LightIndependent = sp.Slug == "flora.giant_mushroom"
				}
				if !ok {
					t.Errorf("island: %s is not a seasons lab species", sp.Slug)
				} else if sp.Dormancy != l.Dormancy || sp.Deciduous != l.Deciduous || sp.BareShadePermille != l.BareShadePermille ||
					sp.LightIndependent != l.LightIndependent || sp.ViabilityMs != l.ViabilityMs {
					t.Errorf("island: %s's winter traits differ from the seasons lab's", sp.Slug)
				}
			case "fieldlab":
				if sp.Dormancy != (c.Dormancy{}) || sp.Deciduous || sp.BareShadePermille != 0 {
					t.Errorf("%s: %s has a winter trait", dir, sp.Slug)
				}
			}
			if err := checkWinterTraits(m.Climate.Winter.Enabled, sp); err != nil {
				t.Errorf("%s: %s: %v", dir, sp.Slug, err)
			}
		}
	}
}

// TestDormantFloodClockPauses: a dormant plant's bed lies under 150 mm of
// water, past the species' flood depth, for a whole day. While it sleeps its
// flood clock is paused, not run (vegetation law 4), so on waking under the
// same water it has the species' whole grace before the flood response
// starts, instead of a day already counted against it.
func TestDormantFloodClockPauses(t *testing.T) {
	s := dormancyWorld(t, 500, nil)
	dormancyDay(s, 36)
	dormancyAir(s, 40)
	dormancyInterval(t, s)
	p := &s.plants.Records[0]
	sp := s.bundle.species[p.Species]
	if !p.Dormant || sp.FloodDepthMm >= 150 || sp.FloodGraceMs <= dormancyStep(s) {
		t.Fatalf("dormant %t, flood depth %d mm, grace %d ms", p.Dormant, sp.FloodDepthMm, sp.FloodGraceMs)
	}
	patch := terrainPatch(t, s, dormancyBed)
	patch.Beds = creditFilm(patch.Beds, bedBalance{Bed: dormancyBed, FilmML: 150 * columnMLPerMM})
	s.fields.AdmittedRainML += 150 * columnMLPerMM
	for range dormancyDayIntervals(s) {
		dormancyInterval(t, s)
		if r, _ := s.RootAt(rootID); !p.Dormant || r.SubmergedTicks != 0 {
			t.Fatalf("dormant %t, flood clock %d ticks", p.Dormant, r.SubmergedTicks)
		}
	}
	if f, _ := s.FieldAt(dormancyBed); f.ExposureDepthMM() < sp.FloodDepthMm {
		t.Fatalf("the bed drained to %d mm", f.ExposureDepthMM())
	}
	before := p.ConditionPermille
	p.Dormant = false
	dormancyInterval(t, s)
	r, _ := s.RootAt(rootID)
	if r.SubmergedTicks != c.Tick(dormancyStep(s)/s.StepMillis) || r.LimitingFactor == "flood" || p.ConditionPermille < before {
		t.Fatalf("awake under water: clock %d ticks, %s, condition %d (from %d)", r.SubmergedTicks, r.LimitingFactor, p.ConditionPermille, before)
	}
}

// TestDormantPlantUnsupported: dormancy does not shelter a plant whose ground
// is dug away. With its bed gone it takes the unsupported response, as an
// awake plant does, and its condition falls.
func TestDormantPlantUnsupported(t *testing.T) {
	s := dormancyWorld(t, 500, nil)
	dormancyDay(s, 36)
	dormancyAir(s, 40)
	dormancyInterval(t, s)
	p := &s.plants.Records[0]
	before := p.ConditionPermille
	if !p.Dormant || before == 0 {
		t.Fatalf("dormant %t, condition %d", p.Dormant, before)
	}
	clearCell(t, s, dormancyBed)
	dormancyInterval(t, s)
	if p.LimitingFactor != "unsupported" || p.ConditionPermille >= before {
		t.Fatalf("dug away while dormant: %s, condition %d (from %d)", p.LimitingFactor, p.ConditionPermille, before)
	}
}

func TestDeciduousBareShade(t *testing.T) {
	// The oak is the mature crown over the sprout's bed. Bare, it casts its
	// 150‰ bare-crown shade. A dormant pine keeps its full 540‰.
	for _, tc := range []struct {
		deciduous bool
		light     int64
	}{{true, 552}, {false, 240}} {
		s := canopyWorld(t, 540)
		slug := s.plants.Records[0].Species
		s.bundle = withSpecies(s, slug, func(sp *c.SpeciesProfile) {
			sp.Dormancy = c.Dormancy{EnterDayLengthPermille: 500, EnterAtOrBelowDeciC: 60, WakeAtOrAboveDeciC: 80, WakeAfterMs: 1_800_000, FrostLimitDeciC: -300}
			sp.Deciduous, sp.BareShadePermille = tc.deciduous, 150
		})
		sp := s.bundle.species[slug]
		dormancyAir(s, 40)
		tree := &s.plants.Records[2]
		sky := s.CelestialAt(s.Tick)
		if s.stepDormancy(tree, sp, sky, 300_000); !tree.Dormant || tree.Bare != tc.deciduous {
			t.Fatalf("deciduous %t: dormant %t, bare %t", tc.deciduous, tree.Dormant, tree.Bare)
		}
		if s.stepDormancy(tree, sp, sky, 300_000); !tree.Dormant || tree.Bare != tc.deciduous || tree.WarmMS != 0 {
			t.Fatal("a second change without a wake")
		}
		if got := s.plantLight(dormancyBed, 1, "ent_aaa"); got != tc.light {
			t.Fatalf("deciduous %t: neighbour light %d, want %d", tc.deciduous, got, tc.light)
		}
	}

	// PublicPlant.bare reaches viewers in one plant edit each way.
	s := dormancyWorld(t, 500, func(sp *c.SpeciesProfile, _ *c.PlantFounder) {
		sp.Deciduous, sp.BareShadePermille = true, 150
	})
	dormancySoil(t, s, 50)
	dormancyDay(s, 36)
	dormancyAir(s, 40)
	var q testSeq
	edit := func(out StepOutput, bare bool) {
		t.Helper()
		q.commit(t, s, out) // the stamp validates the edit against the schema
		e := blocksChangedIn(t, out, c.BlockChangeCauseVegetation)
		if e.Plants == nil || len(e.Plants.Upserts) != 1 || len(e.Plants.Removed) != 0 || e.Plants.Parts != 1 {
			t.Fatalf("expected one plant edit, got %+v", e.Plants)
		}
		got := e.Plants.Upserts[0]
		if got.OwnerID != c.PlantKey(rootID) || (got.Bare != nil) != bare || got.Bare != nil && !*got.Bare || !reflect.DeepEqual(got, s.publicPlants()[0]) {
			t.Fatalf("bare %t: %+v", bare, got)
		}
	}
	quiet := func() {
		t.Helper()
		if out := dormancyInterval(t, s); len(out.Events) != 0 {
			t.Fatal("unexpected plant edit", out.Events)
		}
	}
	edit(dormancyInterval(t, s), true)
	quiet()
	dormancyDay(s, 62)
	dormancySoil(t, s, 300)
	for range 5 {
		quiet()
	}
	edit(dormancyInterval(t, s), false)
	quiet()
}

func TestLightIndependentMushroom(t *testing.T) {
	// The mushroom's mature band: light 30–500‰, moisture 450–980‰, 12–32 °C.
	// A plank roof leaves the bed at light 0.
	mushroom := func(independent bool) (*State, *plantRecord, *speciesProfile) {
		s := rootWorld(t, 600, 100, rootID)
		p := &s.plants.Records[0]
		sp := s.bundle.species[p.Species]
		for i := range sp.Stages {
			st := &sp.Stages[i]
			st.MinLightPermille, st.MaxLightPermille = 30, 500
			st.MinMoisturePermille, st.MaxMoisturePermille = 450, 980
			st.MinTemperatureDeciC, st.MaxTemperatureDeciC = 120, 320
		}
		sp.LightIndependent = independent
		dormancySoil(t, s, 150)
		writeCell(s, Cell{1, 4, 1}, bt.Plank)
		requireSoilStep(t, s.allocateRoots(300_000))
		return s, p, sp
	}

	s, p, sp := mushroom(false)
	st := sp.stages[p.Stage]
	f, _ := s.FieldAt(dormancyBed)
	if f.LightPermille != 0 || p.LimitingFactor != "shade" || p.productivity(sp, st) != 0 || suitableBed(st, f, 0, false) {
		t.Fatalf("control: light %d, factor %s", f.LightPermille, p.LimitingFactor)
	}

	s, p, sp = mushroom(true)
	st = sp.stages[p.Stage]
	f, _ = s.FieldAt(dormancyBed)
	if f.LightPermille != 0 || !suitableBed(st, f, 0, true) || p.LimitingFactor != "none" || p.productivity(sp, st) <= 0 || p.WaterUptakeML == 0 {
		t.Fatalf("dark bed: light %d, factor %s, %+v", f.LightPermille, p.LimitingFactor, p.RootSample)
	}
	if rootActivity(150, 0, true) != 1000 || rootActivity(150, 0, false) != 0 {
		t.Fatal("light term")
	}
	// No maximum either: 900‰ is above the band and still suits it.
	p.EffectiveLightPermille = 900
	if !suitableBed(st, f, 900, true) || suitableBed(st, f, 900, false) || p.limit(f, st, true) != "none" || p.limit(f, st, false) != "excess_light" {
		t.Fatal("bright bed")
	}
}

func TestDormancyRestart(t *testing.T) {
	s := dormancyWorld(t, 500, func(sp *c.SpeciesProfile, _ *c.PlantFounder) {
		sp.Deciduous, sp.BareShadePermille = true, 150
	})
	dormancyDay(s, 36)
	dormancyAir(s, 40)
	dormancyInterval(t, s)
	dormancyDay(s, 62)
	for range 3 {
		dormancyInterval(t, s)
	}
	p := &s.plants.Records[0]
	if !p.Dormant || !p.Bare || p.WarmMS != 900_000 {
		t.Fatalf("dormant %t, bare %t, warmth %d", p.Dormant, p.Bare, p.WarmMS)
	}
	population, _, err := s.LabPlantEvidence()
	if err != nil || !bytes.Contains(population, []byte(`"dormant":true`)) || !bytes.Contains(population, []byte(`"warmMs":900000`)) || !bytes.Contains(population, []byte(`"bare":true`)) {
		t.Fatal("dormancy missing from the plant evidence", err)
	}

	r := requireRestores(t, s, "dormant")
	if got := r.plants.Records[0]; !got.Dormant || !got.Bare || got.WarmMS != 900_000 {
		t.Fatalf("restored dormant %t, bare %t, warmth %d", got.Dormant, got.Bare, got.WarmMS)
	}
	// Both copies wake on the same interval.
	for range 3 {
		a, b := dormancyInterval(t, s), dormancyInterval(t, r)
		if !reflect.DeepEqual(a, b) || mustHash(t, s) != mustHash(t, r) {
			t.Fatal("restart diverged", s.Tick)
		}
	}
	if p.Dormant || p.Bare || p.WarmMS != 0 {
		t.Fatal("did not wake")
	}
	population, _, err = s.LabPlantEvidence()
	if err != nil || bytes.Contains(population, []byte(`"dormant"`)) || bytes.Contains(population, []byte(`"warmMs"`)) || bytes.Contains(population, []byte(`"bare"`)) {
		t.Fatal("an awake plant left dormancy in the evidence", err)
	}

	// Only a bundle with a dormant species stores the flag and warmth, two
	// bytes per plant here: the island's section keeps its layout. The
	// bundle without dormancy is a copy, so s, r and the restores below keep
	// their own.
	sp := s.bundle.species[p.Species]
	with, err := encodePlants(s.plants, s)
	if err != nil {
		t.Fatal(err)
	}
	asleep, awake := s.bundle, withSpecies(s, p.Species, func(sp *c.SpeciesProfile) { sp.Dormancy.EnterDayLengthPermille = 0 })
	s.bundle = awake
	without, err := encodePlants(s.plants, s)
	s.bundle = asleep
	if err != nil || len(with)-len(without) != 2*len(s.plants.Records) {
		t.Fatal("dormancy columns", len(with), len(without), err)
	}

	r.plants.detach()
	r.plants.Records[0].Dormant, r.plants.Records[0].Bare, r.plants.Records[0].WarmMS = true, true, 900_000
	wake := sp.Dormancy.WakeAfterMs
	for _, tc := range []struct {
		name   string
		change func(*State, *plantRecord)
	}{
		{"negative warmth", func(_ *State, p *plantRecord) { p.WarmMS = -1 }},
		{"warmth past wake", func(_ *State, p *plantRecord) { p.WarmMS = wake }},
		{"warm while awake", func(_ *State, p *plantRecord) { p.Dormant, p.Bare, p.WarmMS = false, false, 1 }},
		{"leafed while dormant", func(_ *State, p *plantRecord) { p.Bare = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cloned := r.Clone()
			cloned.plants.detach()
			tc.change(cloned, &cloned.plants.Records[0])
			if mustHash(t, cloned) == mustHash(t, r) {
				t.Fatal("dormancy corruption absent from hash")
			}
			if err := cloned.validatePlants(); err == nil {
				t.Fatal("invalid dormancy validated")
			}
			raw, err := cloned.MarshalCheckpoint()
			if err == nil {
				_, err = RestoreCheckpoint(raw, s.bundle)
			}
			if tc.name != "leafed while dormant" && err == nil {
				t.Fatal("invalid dormancy restored")
			}
		})
	}
	// A species without dormancy cannot keep a dormant plant.
	r.bundle = awake
	_, err = r.MarshalCheckpoint()
	r.bundle = asleep
	if err == nil {
		t.Fatal("saved a dormant plant without dormancy")
	}
}

// withSpecies returns a copy of s's bundle whose species slug, in its
// manifest and compiled, is a copy edited by edit, leaving s's bundle
// untouched.
func withSpecies(s *State, slug c.Slug, edit func(*c.SpeciesProfile)) *Bundle {
	b := *s.bundle
	v := &b.manifest.Vegetation
	v.Species = slices.Clone(v.Species)
	i := slices.IndexFunc(v.Species, func(sp c.SpeciesProfile) bool { return sp.Slug == slug })
	edit(&v.Species[i])
	b.species = maps.Clone(b.species)
	sp := *b.species[slug]
	sp.SpeciesProfile = &v.Species[i]
	b.species[slug] = &sp
	return &b
}

// TestDormantFloodClockKeepsItsValue: a flood clock part-run when the plant
// falls dormant is held as it is for the whole sleep, under water or dry:
// neither run on nor reset.
func TestDormantFloodClockKeepsItsValue(t *testing.T) {
	for _, flooded := range []bool{true, false} {
		s := dormancyWorld(t, 500, nil)
		dormancyDay(s, 36)
		dormancyAir(s, 40)
		dormancyInterval(t, s)
		p := &s.plants.Records[0]
		if !p.Dormant {
			t.Fatal("not dormant")
		}
		const seeded = 100_000
		p.SubmergedMS = seeded
		if flooded {
			patch := terrainPatch(t, s, dormancyBed)
			patch.Beds = creditFilm(patch.Beds, bedBalance{Bed: dormancyBed, FilmML: 150 * columnMLPerMM})
			s.fields.AdmittedRainML += 150 * columnMLPerMM
		}
		for range dormancyDayIntervals(s) {
			dormancyInterval(t, s)
			if !p.Dormant || p.SubmergedMS != seeded {
				t.Fatalf("flooded %t: dormant %t, flood clock %d ms, want %d", flooded, p.Dormant, p.SubmergedMS, seeded)
			}
		}
	}
}
