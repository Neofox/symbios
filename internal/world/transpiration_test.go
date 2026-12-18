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

// transpireHour allocates roots for one hour and checks that the water the
// plant transpired left the world through the budget's transpiration flow.
func transpireHour(t *testing.T, s *State) RootSample {
	t.Helper()
	opening := s.WaterBudget()
	requireSoilStep(t, s.allocateRoots(millisPerHour))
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
	// 300‰ meets the 200‰ growth minimum but lies below the threshold: the
	// growth demand is met, transpiration gets nothing, no stress follows.
	// Just above the threshold a wide crown's draw is cut short, and still
	// nothing limits the plant.
	for _, fill := range []int64{300, transpirationStopPermille + 8} {
		s := transpireWorld(t, fill, canopy(4))
		r := transpireHour(t, s)
		if r.WaterUptakeML == 0 || r.WaterUptakeML != r.WaterRequestedML || r.LimitingFactor != "none" ||
			(fill == 300) != (r.TranspiredML == 0) {
			t.Fatalf("fill %d‰: %+v", fill, r)
		}
	}
}

// A wide crown shares its zone with a plant that needs 450‰. The crown's
// transpiration stops at that minimum, not at the 400‰ threshold, so the
// neighbour never reads drought. Growth draws nothing here: transpiration
// alone moves the zone.
func TestTranspirationKeepsEveryRootedPlantsMinimum(t *testing.T) {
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
		m.Vegetation.Founders[1].Species = needy.Slug
	}, "ent_aaa", "ent_bbb")
	if s.plants.Records[1].Species != "flora.needy" {
		t.Fatalf("founders: %+v", s.plants.Records)
	}
	bed, _, ok := s.rootBed(&s.plants.Records[1])
	if a, _, _ := s.rootBed(&s.plants.Records[0]); !ok || terrainPatch(t, s, a).zoneAt(a) != terrainPatch(t, s, bed).zoneAt(bed) {
		t.Fatal("the two plants do not share a zone")
	}
	var drawn int64
	for hour := range 4 {
		opening := s.WaterBudget()
		requireSoilStep(t, s.allocateRoots(millisPerHour))
		drawn += s.WaterBudget().TranspirationML - opening.TranspirationML
		if r := s.plants.Records[1].RootSample; r.LimitingFactor == "drought" {
			t.Fatalf("hour %d: the neighbour reads drought: %+v", hour, r)
		}
		z := terrainPatch(t, s, bed).zoneAt(bed)
		if fill := (z.WaterML*1000 + z.WaterRemainderUL) / z.capacityML; fill < 450 {
			t.Fatalf("hour %d: transpiration took the zone to %d‰", hour, fill)
		}
	}
	if drawn == 0 {
		t.Fatal("the crown drew nothing above the minimum")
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
		requireSoilStep(t, s.allocateRoots(300000))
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
			requireSoilStep(t, s.allocateRoots(dt))
		}
	}
	a, b := transpireWorld(t, 900, canopy(1)), transpireWorld(t, 900, canopy(1))
	run(a)
	run(b)
	if mustHash(t, a) != mustHash(t, b) || a.WaterBudget().TranspirationML == 0 {
		t.Fatal("identical runs diverged or did not transpire")
	}
	s := transpireWorld(t, 900, canopy(1))
	requireSoilStep(t, s.allocateRoots(2100000))
	if s.plants.Records[0].TranspirationRemainder == 0 {
		t.Fatal("no fraction pending")
	}
	r := requireRestores(t, s, "transpiration fraction pending")
	for _, w := range []*State{s, r} {
		for _, dt := range []int64{millisPerHour, 300000} {
			requireSoilStep(t, w.allocateRoots(dt))
		}
		if err := w.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	if mustHash(t, s) != mustHash(t, r) || mustHash(t, s) != mustHash(t, a) {
		t.Fatal("transpiration diverged across the checkpoint")
	}
}
