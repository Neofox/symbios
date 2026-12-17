package world

import (
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func growthWorld(t *testing.T, mode c.ReproductiveMode) *State {
	t.Helper()
	return growthWorldWith(t, mode, nil)
}

// growthWorldWith lets edit change the manifest after the test species and
// its seed lot are bound, before the state is built.
func growthWorldWith(t *testing.T, mode c.ReproductiveMode, edit func(*c.WorldManifest)) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Clock.StartTimeOfDay = 0.3
	m.Clock.DayLengthMillis = 43200000
	m.Clock.StepMillis = 1000
	m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
	m.Soil.Profiles[0].Nutrients = 100
	sp := readWorldJSON[c.WorldManifest](t, "../../worlds/fieldlab/manifest.json").Vegetation.Species[0]
	sp.ReproductiveMode = mode
	sp.AllowedSoils = []c.BlockMaterialSlug{"dirt"}
	m.Vegetation.Species = []c.SpeciesProfile{sp}
	m.Vegetation.SeedLots = []c.SeedLot{{Species: sp.Slug, Support: blockPos(2, 1, 2), Count: 1}}
	cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: "flora.carrot", Footprint: c.GridFootprint{Width: 2, Depth: 2}})
	if edit != nil {
		edit(&m)
	}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if y == 1 {
			return bt.Dirt
		}
		return bt.Air
	}, nil)
	for i := range s.weather.Regions {
		r := &s.weather.Regions[i]
		r.HumidityPermille, r.TemperatureDeciC, r.CloudPermille = 1000, 220, 0
	}
	return s
}

func TestW4Growth(t *testing.T) {
	for _, mode := range []c.ReproductiveMode{"annual", "perennial"} {
		t.Run(string(mode), func(t *testing.T) {
			a, b := growthWorld(t, mode), growthWorld(t, mode)
			systems := []System{SoilSystem{}, VegetationSystem{}}
			bind := func(s *State) *Kernel {
				k, err := NewKernel(s, systems)
				if err != nil {
					t.Fatal(err)
				}
				return k
			}
			ka, kb := bind(a), bind(b)
			stages := []string{"seed"}
			b = requireRestores(t, b, "seed")
			kb = bind(b)
			var fruit, death c.Tick
			var parent c.PlantKey
			for range 24 * 144 {
				for range (SoilSystem{}).Cadence(a) {
					oa, err := ka.Step(a)
					if err != nil {
						t.Fatal(err)
					}
					ob, err := kb.Step(b)
					if err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(oa, ob) {
						t.Fatal("event mismatch", a.Tick)
					}
				}
				if err := a.checkPlantBalance(); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(a.plants.changes, b.plants.changes) {
					t.Fatal("demographics diverged", a.Tick)
				}
				if parent == "" && len(a.plants.Records) > 0 {
					parent = a.plants.Records[0].ID
					if len(a.plants.changes) != 1 || a.plants.changes[0].cause != "birth" {
						t.Fatal("birth receipt", a.plants.changes)
					}
				}
				p, alive := a.plant(parent)
				if !alive {
					if death != 0 {
						break
					}
					continue
				}

				if p.Stage == "withered" && death != 0 && (p.WaterUptakeML != 0 || p.NutrientsTaken != 0) {
					t.Fatal("withered uptake")
				}
				if string(p.Stage) == stages[len(stages)-1] {
					continue
				}
				stages = append(stages, string(p.Stage))
				b = requireRestores(t, b, string(p.Stage))
				kb = bind(b)
				if mustHash(t, a) != mustHash(t, b) {
					t.Fatal("diverged", stages)
				}
				if p.Stage == "fruiting" {
					fruit = a.Tick
					if p.quantity("seed.carrot") != 4 || p.Biomass < 24 {
						t.Fatal("crop", p)
					}
				} else if fruit != 0 {
					if int64(a.Tick-fruit)*a.StepMillis != 86400000 || len(p.Products) != 0 {
						t.Fatal("wrong fruit window", p)
					}
					if mode == "perennial" {
						break
					}
					death = a.Tick

					if p.Biomass != 0 || p.NutrientReserve != 0 || len(a.plants.Litter) == 0 {
						t.Fatal("death stock", p)
					}
				}
			}
			if mode == "annual" {
				if _, present := a.plant(parent); !slices.Equal(stages, []string{"seed", "sprout", "young", "mature", "fruiting", "withered"}) || present || a.fields.ReturnedNutrients == 0 {
					t.Fatal(stages, a.plants.Records)
				}
			} else if !slices.Equal(stages, []string{"seed", "sprout", "young", "mature", "fruiting", "mature"}) {
				t.Fatal(stages)
			}
			if mustHash(t, a) != mustHash(t, b) {
				t.Fatal("restart diverged")
			}
		})
	}
}

func TestW4GrowthStress(t *testing.T) {
	s := rootWorld(t, 500, 100, rootID)
	p := &s.plants.Records[0]
	step := func() {
		t.Helper()
		if err := s.allocateRoots(300000); err != nil {
			t.Fatal(err)
		}
		if err := s.vegetationStep(&StepOutput{}); err != nil {
			t.Fatal(err)
		}
		if err := s.checkPlantBalance(); err != nil {
			t.Fatal(err)
		}
	}
	progress := p.ProgressPermille
	s.Tick = c.Tick(s.Clock.DayLengthMillis / s.StepMillis / 2)
	step()
	if p.ProgressPermille != progress || p.ProductionRemainder != 0 {
		t.Fatal("night production")
	}
	s.Tick = 0
	s.admitRain(c.WeatherRegionNorthwest, 125)
	s.flushRain()
	for range 6 {
		step()
	}
	if p.LimitingFactor == "flood" {
		t.Fatal("no flood grace")
	}
	for range 12 {
		step()
	}
	if p.LimitingFactor != "flood" {
		t.Fatal("prolonged flood ignored")
	}
	low := p.ConditionPermille
	s = rootWorld(t, 500, 100, rootID)
	p = &s.plants.Records[0]
	p.ConditionPermille = low
	step()
	if p.ConditionPermille <= low || p.ConditionPermille == 1000 {
		t.Fatal("recovery", low, p.ConditionPermille)
	}
	p.ProgressPermille = 1000
	requireSoilStep(t, s.allocateRoots(300000))
	writeCell(s, Cell{1, 3, 1}, bt.Plank)
	if err := s.vegetationStep(&StepOutput{}); err != nil {
		t.Fatal(err)
	}
	if p.Stage != "sprout" || p.LimitingFactor != "blocked" {
		t.Fatal("blocked stage advanced")
	}
	step()
	if p.Stage != "sprout" || p.LimitingFactor != "shade" {
		t.Fatal("inactive plant lost opening limitation", p.LimitingFactor)
	}
	p.AgeMS = s.bundle.species[p.Species].MaxAgeMs - 1
	step()
	if p.Stage != "withered" {
		t.Fatal("old age ignored")
	}
}

func TestW4GrowthLethalStress(t *testing.T) {
	s := rootWorld(t, 0, 100, rootID)
	p := &s.plants.Records[0]
	p.ConditionPermille = 0
	for i := 1; i <= 288; i++ {
		if err := s.allocateRoots(300000); err != nil {
			t.Fatal(err)
		}
		if err := s.vegetationStep(&StepOutput{}); err != nil {
			t.Fatal(err)
		}
		if (p.Stage == "withered") != (i == 288) {
			t.Fatal(i, p.Stage)
		}
	}
}

// Exactly one dry interval drops ten permille. The two-day death clock
// must start at its end, not at its beginning.
func TestW4GrowthZeroCrossing(t *testing.T) {
	s := rootWorld(t, 0, 100, rootID)
	p := &s.plants.Records[0]
	p.ConditionPermille = 10
	if err := s.allocateRoots(300000); err != nil {
		t.Fatal(err)
	}
	if err := s.vegetationStep(&StepOutput{}); err != nil {
		t.Fatal(err)
	}
	if p.ConditionPermille != 0 || p.StressMS != 0 {
		t.Fatal("premature stress", p.StressMS)
	}
}

func TestW4GrowthNamedRetirement(t *testing.T) {
	s := rootWorld(t, 500, 100, rootID)
	p := &s.plants.Records[0]
	p.AgeMS = s.bundle.species[p.Species].MaxAgeMs - 1
	if err := s.vegetationStep(&StepOutput{}); err != nil {
		t.Fatal(err)
	}
	if got := s.plants.changes; len(got) != 1 || got[0].cause != "age" || got[0].stock.mass == 0 {
		t.Fatal("loss", got)
	}
	s = requireRestores(t, s, "named old age")
	for range 432 {
		if err := s.vegetationStep(&StepOutput{}); err != nil {
			t.Fatal(err)
		}
		if len(s.plants.changes) != 0 {
			t.Fatal("repeated death")
		}
	}
	if s.Entity(rootID) != nil || len(s.plants.Records) != 0 || s.plants.ExportedMass != 0 {
		t.Fatal("retirement", s.plants)
	}
	requireRestores(t, s, "named retirement")
}

func TestW4GrowthFounderAlreadyWithered(t *testing.T) {
	s := rootWorld(t, 500, 100, rootID)
	p := &s.plants.Records[0]
	p.Stage = "withered"
	p.ProgressPermille = 999
	if err := s.vegetationStep(&StepOutput{}); err != nil {
		t.Fatal(err)
	}
	if len(s.plants.Litter) != 1 || s.plants.ExportedMass != 0 {
		t.Fatal("lost opening reserves")
	}
	if err := s.checkPlantBalance(); err != nil {
		t.Fatal(err)
	}
}

// Progress and production retain the same exact half grant, even when
// neither account yields a whole unit. The remaining free reserve then
// supplies the interval between whole nutrient requests.
func TestW4GrowthFractionalGrants(t *testing.T) {
	s := rootWorldWithReserve(t, 500, 1, 0, rootID)
	p := &s.plants.Records[0]
	if err := s.allocateRoots(millisPerHour); err != nil {
		t.Fatal(err)
	}
	if p.NutrientsRequested != 2 || p.NutrientsTaken != 1 || p.WaterUptakeML != 100 {
		t.Fatal(p.RootSample)
	}
	before := p.Biomass
	if err := s.growPlant(p, millisPerHour); err != nil {
		t.Fatal(err)
	}
	if p.Biomass != before || p.ProductionRemainder != s.Clock.DayLengthMillis*500 || p.ProgressPermille != 291 || p.ProgressRemainder != 28800000 {
		t.Fatal(p)
	}
	if err := s.allocateRoots(300000); err != nil {
		t.Fatal(err)
	}
	if p.NutrientsRequested != 0 {
		t.Fatal("unexpected nutrient request")
	}
	if err := s.growPlant(p, 300000); err != nil {
		t.Fatal(err)
	}
	if p.ProductionRemainder != s.Clock.DayLengthMillis*500+24*300000*1000 {
		t.Fatal("penalized zero request")
	}
	if err := s.checkPlantBalance(); err != nil {
		t.Fatal(err)
	}
}
