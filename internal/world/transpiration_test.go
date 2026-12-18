package world

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

// transpireWorld is rootWorld's single 25 L dirt bed at fill permille under
// a clear noon sky at 22 °C, with edit applied to the manifest.
func transpireWorld(t *testing.T, fill int64, edit func(*contracts.WorldManifest)) *State {
	t.Helper()
	return rootWorldWith(t, fill, 50, 2, edit, rootID)
}

// canopy gives every stage of the test species canopy radius r.
func canopy(r int64) func(*contracts.WorldManifest) {
	return func(m *contracts.WorldManifest) {
		for i := range m.Vegetation.Species[0].Stages {
			m.Vegetation.Species[0].Stages[i].CanopyRadius = r
		}
	}
}

// rootsAndTranspire is the soil step's two root passes over dtMS, without
// infiltration, evaporation or recharge.
func rootsAndTranspire(t *testing.T, s *State, dtMS int64) {
	t.Helper()
	requireSoilStep(t, s.allocateRoots(dtMS))
	requireSoilStep(t, s.transpire())
}

// transpireHour runs both root passes for one hour and checks that the water
// the plant transpired left the world through the budget's transpiration
// flow.
func transpireHour(t *testing.T, s *State) RootSample {
	t.Helper()
	opening := s.WaterBudget()
	rootsAndTranspire(t, s, millisPerHour)
	r := rootReading(t, s)
	b := s.WaterBudget()
	if b.TranspirationML-opening.TranspirationML != r.TranspiredML || b.UptakeML-opening.UptakeML != r.WaterUptakeML ||
		b.SoilML != opening.SoilML-r.WaterUptakeML-r.TranspiredML || b.ResidualML != 0 || b.ResidualUL != 0 {
		t.Fatalf("transpiration did not leave the world: %+v -> %+v, root %+v", opening, b, r)
	}
	return r
}

func TestTranspirationGrowsWithCanopyLightAndWarmth(t *testing.T) {
	base := transpireHour(t, transpireWorld(t, 800, nil))
	if base.TranspiredML == 0 || base.LimitingFactor != "none" {
		t.Fatalf("no transpiration on a moist bed in sun: %+v", base)
	}
	wide := transpireHour(t, transpireWorld(t, 800, canopy(2)))
	dim := transpireWorld(t, 800, nil)
	dim.weather.Regions[0].CloudPermille = 800
	dimmer := transpireHour(t, dim)
	cool := transpireWorld(t, 800, nil)
	cool.weather.Regions[0].TemperatureDeciC = 100
	cooler := transpireHour(t, cool)
	if !(wide.TranspiredML > base.TranspiredML) {
		t.Fatalf("a wider canopy drew %d mL, the base %d", wide.TranspiredML, base.TranspiredML)
	}
	if !(dimmer.EffectiveLightPermille < base.EffectiveLightPermille && dimmer.TranspiredML < base.TranspiredML) {
		t.Fatalf("under cloud: light %d, drew %d mL; in sun: light %d, drew %d mL",
			dimmer.EffectiveLightPermille, dimmer.TranspiredML, base.EffectiveLightPermille, base.TranspiredML)
	}
	if !(cooler.TranspiredML < base.TranspiredML) {
		t.Fatalf("at 10 °C the plant drew %d mL, at 22 °C %d", cooler.TranspiredML, base.TranspiredML)
	}
	// Air at or below 0 °C stops it.
	frost := transpireWorld(t, 800, nil)
	frost.weather.Regions[0].TemperatureDeciC = 0
	if r := transpireHour(t, frost); r.TranspiredML != 0 {
		t.Fatalf("drew %d mL at 0 °C", r.TranspiredML)
	}
}

func TestTranspirationStopsInDormancyAndWhenBare(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*State)
		edit func(*contracts.WorldManifest)
	}{
		{"dormant evergreen", func(s *State) { s.plants.Records[0].Dormant = true }, nil},
		{"bare deciduous", func(s *State) { s.plants.Records[0].Dormant, s.plants.Records[0].Bare = true, true }, nil},
		// A fungus has no leaves to transpire through.
		{"light-independent", func(*State) {}, func(m *contracts.WorldManifest) { m.Vegetation.Species[0].LightIndependent = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := transpireWorld(t, 800, tc.edit)
			tc.set(s)
			if r := transpireHour(t, s); r.TranspiredML != 0 || s.WaterBudget().TranspirationML != 0 {
				t.Fatalf("drew %d mL", r.TranspiredML)
			}
		})
	}
}

func TestTranspirationStopsAtTheDryThreshold(t *testing.T) {
	bed := Cell{1, 1, 1}
	// At the threshold the zone loses nothing to transpiration.
	at := transpireWorld(t, transpirationStopPermille, canopy(4))
	if r := transpireHour(t, at); r.TranspiredML != 0 || r.WaterUptakeML == 0 {
		t.Fatalf("at the threshold: %+v", r)
	}
	// 8‰ above it, 200 mL lie above the threshold. Growth takes its hourly
	// 100 mL first; a wide crown asks for far more than the rest and gets
	// exactly the rest, which leaves the zone on the threshold. From then on
	// growth alone draws the zone down.
	above := transpireWorld(t, transpirationStopPermille+8, canopy(4))
	stop := terrainPatch(t, above, bed).Zones[0].capacityML * transpirationStopPermille
	r := transpireHour(t, above)
	if want := 200 - r.WaterUptakeML; r.TranspiredML != want || r.WaterUptakeML != 100 {
		t.Fatalf("drew %d mL, want the %d mL above the threshold: %+v", r.TranspiredML, want, r)
	}
	if z := terrainPatch(t, above, bed).Zones[0]; z.WaterML*1000+z.WaterRemainderUL != stop {
		t.Fatalf("the zone holds %d mL, not the threshold's %d", z.WaterML, stop/1000)
	}
	for hour := range 3 {
		if r = transpireHour(t, above); r.TranspiredML != 0 || r.WaterUptakeML == 0 {
			t.Fatalf("hour %d below the threshold: %+v", hour, r)
		}
	}
}

func TestTranspirationNeverCausesDrought(t *testing.T) {
	// 350‰ meets the 200‰ growth minimum but lies below the threshold: the
	// growth demand is met and transpiration gets nothing. Above the
	// threshold a wide crown's draw is cut short. Over four whole soil steps,
	// evaporation included, nothing limits the plant: limit reads each
	// step's opening, which the previous step's transpiration left.
	for _, fill := range []int64{350, transpirationStopPermille + 80} {
		s := transpireWorld(t, fill, canopy(4))
		s.weather.Regions[0].HumidityPermille = 500
		var transpired int64
		for hour := range 4 {
			opening := s.WaterBudget().TranspirationML
			requireSoilStep(t, s.exchangeSoil(millisPerHour))
			transpired += s.WaterBudget().TranspirationML - opening
			r := rootReading(t, s)
			if r.WaterUptakeML == 0 || r.WaterUptakeML != r.WaterRequestedML || r.LimitingFactor != "none" {
				t.Fatalf("fill %d‰, hour %d: %+v", fill, hour, r)
			}
		}
		if (fill == 350) != (transpired == 0) {
			t.Fatalf("fill %d‰: transpired %d mL", fill, transpired)
		}
	}
}

// needyWorld is a 480‰ zone shared by a wide crown that draws no growth
// water and a second species that needs 450‰ in every stage, seed
// included, as the mushroom does. With lot set, the second species lies on
// the zone as a seed lot instead of a plant.
func needyWorld(t *testing.T, lot bool) *State {
	t.Helper()
	ids := []contracts.EntityID{"ent_aaa", "ent_bbb"}
	if lot {
		ids = ids[:1]
	}
	s := rootWorldWith(t, 480, 50, 2, func(m *contracts.WorldManifest) {
		wide := &m.Vegetation.Species[0]
		needy := *wide
		needy.Slug, needy.Yields = "flora.needy", slices.Clone(wide.Yields)
		needy.Stages = slices.Clone(wide.Stages)
		for i := range wide.Stages {
			wide.Stages[i].CanopyRadius, wide.Stages[i].WaterMlPerDay = 4, 0
			needy.Stages[i].MinMoisturePermille, needy.Stages[i].WaterMlPerDay = 450, 0
		}
		m.Vegetation.Species = append(m.Vegetation.Species, needy)
		if !lot {
			m.Vegetation.Founders[1].Species = needy.Slug
		}
	}, ids...)
	s.weather.Regions[0].HumidityPermille = 500
	if lot {
		p := s.plants.Records[0]
		s.plants.detach()
		s.plants.Lots = append(s.plants.Lots, seedCohort{Support: p.Support, Species: "flora.needy", Count: 1})
	} else if s.plants.Records[1].Species != "flora.needy" {
		t.Fatalf("founders: %+v", s.plants.Records)
	}
	return s
}

// A wide crown shares its zone with a plant or a seed lot that needs 450‰.
// The crown's transpiration stops at that minimum, not at the 400‰
// threshold, and is drawn after the step's evaporation. So every soil step
// in which the crown drew ends with the zone at or above 450‰, and the next
// step's opening reading, which limit and the lot's gate use, never finds
// the neighbour short because of that draw. Evaporation alone may take the
// zone lower in a later step, as it would without the crown.
func TestTranspirationKeepsEveryRootedPlantsMinimum(t *testing.T) {
	for _, lot := range []bool{false, true} {
		s := needyWorld(t, lot)
		bed := cellOf(s.plants.Records[0].Support)
		if !lot && terrainPatch(t, s, bed).zoneAt(bed) != terrainPatch(t, s, cellOf(s.plants.Records[1].Support)).zoneAt(cellOf(s.plants.Records[1].Support)) {
			t.Fatal("the two plants do not share a zone")
		}
		var drawn int64
		drew := false
		for hour := range 4 {
			opening := s.WaterBudget()
			requireSoilStep(t, s.exchangeSoil(millisPerHour))
			if !lot && drew {
				if r := s.plants.Records[1].RootSample; r.LimitingFactor == "drought" {
					t.Fatalf("hour %d: the neighbour reads drought after the crown drew: %+v", hour, r)
				}
			}
			step := s.WaterBudget().TranspirationML - opening.TranspirationML
			drawn += step
			drew = step > 0
			z := terrainPatch(t, s, bed).zoneAt(bed)
			if fill := (z.WaterML*1000 + z.WaterRemainderUL) / z.capacityML; drew && fill < 450 {
				t.Fatalf("lot %v, hour %d: the crown drew %d mL and left the zone at %d‰", lot, hour, step, fill)
			}
		}
		if drawn == 0 {
			t.Fatalf("lot %v: the crown drew nothing above the minimum", lot)
		}
	}
}

// Roots draw no transpiration water from a frozen zone, even under warm
// air in full sun.
func TestTranspirationStopsOnFrozenGround(t *testing.T) {
	for _, frozen := range []bool{false, true} {
		s := transpireWorld(t, 800, func(m *contracts.WorldManifest) {
			m.Climate.Winter.Enabled = true
			m.Blocks.Volume.Origin = winterOrigin
		})
		if frozen {
			terrainPatch(t, s, Cell{1, 1, 1}).Zones[0].TempDeciC = 0
		}
		if r := transpireHour(t, s); (r.TranspiredML == 0) != frozen {
			t.Fatalf("frozen %v: drew %d mL", frozen, r.TranspiredML)
		}
	}
}

func TestTranspirationLeavesTheWorld(t *testing.T) {
	s := transpireWorld(t, 900, canopy(1))
	opening := s.WaterBudget()
	var transpired, uptake int64
	for range 12 {
		rootsAndTranspire(t, s, 300000)
		r := rootReading(t, s)
		transpired += r.TranspiredML
		uptake += r.WaterUptakeML
	}
	b := s.WaterBudget()
	if transpired == 0 || b.TranspirationML != transpired || b.UptakeML != uptake ||
		b.SoilML != opening.SoilML-transpired-uptake || b.ResidualML != 0 || b.ResidualUL != 0 {
		t.Fatalf("transpired %d mL, took up %d mL: %+v -> %+v", transpired, uptake, opening, b)
	}
}

// A 35-minute interval leaves a fraction of a millilitre pending, which the
// checkpoint carries.
func TestTranspirationDeterminism(t *testing.T) {
	run := func(s *State) {
		for _, dt := range []int64{2100000, millisPerHour, 300000} {
			rootsAndTranspire(t, s, dt)
		}
	}
	a, b := transpireWorld(t, 900, canopy(1)), transpireWorld(t, 900, canopy(1))
	run(a)
	run(b)
	if mustHash(t, a) != mustHash(t, b) || a.WaterBudget().TranspirationML == 0 {
		t.Fatal("identical runs diverged or did not transpire")
	}
	s := transpireWorld(t, 900, canopy(1))
	rootsAndTranspire(t, s, 2100000)
	if s.plants.Records[0].TranspirationRemainder == 0 {
		t.Fatal("no fraction pending")
	}
	r := requireRestores(t, s, "transpiration fraction pending")
	for _, w := range []*State{s, r} {
		for _, dt := range []int64{millisPerHour, 300000} {
			rootsAndTranspire(t, w, dt)
		}
		if err := w.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	if mustHash(t, s) != mustHash(t, r) || mustHash(t, s) != mustHash(t, a) {
		t.Fatal("transpiration diverged across the checkpoint")
	}
}
