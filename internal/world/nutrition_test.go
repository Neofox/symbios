package world

import (
	"bytes"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

func TestW41Nutrition(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		soil, free, ms, want, taken, rate int64
		limit                             string
	}{
		{"depleted between draws", 0, 0, 300000, 0, 0, 0, "nutrients"},
		{"buffered between draws", 0, 2, 300000, 0, 0, 1000, "none"},
		{"last draw", 2, 0, millisPerHour, 2, 2, 1000, "none"},
		{"no stock", 0, 0, millisPerHour, 2, 0, 0, "nutrients"},
		{"partial", 1, 0, millisPerHour, 2, 1, 500, "nutrients"},
		{"reserve covers shortfall", 1, 1, millisPerHour, 2, 1, 1000, "none"},
		{"room for one", 2, 51, millisPerHour, 1, 1, 1000, "none"},
		{"saturated", 2, 52, millisPerHour, 0, 0, 1000, "none"},
		{"opening surplus", 2, 100, millisPerHour, 0, 0, 1000, "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := rootWorldWithReserve(t, 500, tc.soil, tc.free, rootID)
			requireSoilStep(t, s.allocateRoots(tc.ms))
			p := &s.plants.Records[0]
			sp := s.bundle.species[p.Species]
			if p.NutrientsRequested != tc.want || p.NutrientsTaken != tc.taken || p.NutrientReserve != tc.free+tc.taken || string(p.LimitingFactor) != tc.limit {
				t.Errorf("reading %+v free=%d", p.RootSample, p.NutrientReserve)
			}
			if got := p.productivity(sp, sp.stages[p.Stage]); got != tc.rate {
				t.Errorf("productivity %d, want %d", got, tc.rate)
			}
			if err := s.checkPlantBalance(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestW41Maintenance(t *testing.T) {
	s := rootWorld(t, 500, 0, rootID)
	p := &s.plants.Records[0]
	p.MaintenanceRemainder = s.Clock.DayLengthMillis - 1
	requireSoilStep(t, s.allocateRoots(300000))
	requireSoilStep(t, s.growPlant(p, 300000))
	if p.NutrientReserve != 0 || len(s.plants.Litter) != 1 || s.plants.Litter[0].Nutrients != 2 || s.plants.Litter[0].Support != p.Support || s.fields.ReturnedNutrients != 0 {
		t.Fatalf("reserve %d, litter %+v", p.NutrientReserve, s.plants.Litter)
	}
	requireSoilStep(t, s.allocateRoots(300000))
	before := p.ProgressPermille
	requireSoilStep(t, s.growPlant(p, 300000))
	if p.LimitingFactor != "nutrients" || p.ProgressPermille != before {
		t.Fatalf("continued growth: %+v", p)
	}
	requireSoilStep(t, s.decayLitter(s.bundle.species[p.Species].DecayMs))
	if s.fields.ReturnedNutrients != 2 {
		t.Fatal(s.fields.ReturnedNutrients)
	}
	requireSoilStep(t, s.checkPlantBalance())
}

// With two supports and two soil units the only hungry root can take
// both, independent of which owner used its reserves first.
func TestW41BufferedCompetition(t *testing.T) {
	for hungry := range 2 {
		s := rootWorldWithReserve(t, 500, 1, 52, "ent_aaa", "ent_bbb")
		p := &s.plants.Records[hungry]
		requireSoilStep(t, s.depositLitter(stemPool, p.Support, p.Species, plantStock{nutrients: p.NutrientReserve}))
		p.NutrientReserve = 0
		requireSoilStep(t, s.allocateRoots(millisPerHour))
		full := s.plants.Records[1-hungry]
		if p.NutrientsTaken != 2 || p.CompetingNutrients != 0 || full.NutrientsRequested != 0 || full.CompetingNutrients != 2 || full.WaterUptakeML != p.WaterUptakeML {
			t.Fatalf("hungry %+v, full %+v", p.RootSample, full.RootSample)
		}
		requireSoilStep(t, s.checkPlantBalance())
	}
}

func TestW41FractionalTurnoverRestart(t *testing.T) {
	// The island oak maintains one unit of biomass per day at 4/32
	// nutrients per unit. Save midway through the first nutrient.
	s := islandState(t)
	pay := func(w *State, units int64) {
		t.Helper()
		p, ok := w.plant("ent_000011")
		if !ok || p.Species != "flora.oak" {
			t.Fatal("missing oak")
		}
		sp := w.bundle.species[p.Species]
		requireSoilStep(t, w.turnover(p, sp, sp.stages[p.Stage], units))
		requireSoilStep(t, w.checkPlantBalance())
	}
	oak, _ := s.plant("ent_000011")
	before := oak.NutrientReserve
	products := slices.Clone(oak.Products)
	pay(s, 4)
	if oak.TurnoverRemainder != 16 || oak.NutrientReserve != before {
		t.Fatal("lost fractional cost", oak)
	}
	r := requireRestores(t, s, "fractional turnover")
	pay(s, 4)
	for range 4 {
		pay(r, 1)
	}
	if oak.NutrientReserve != before-1 || oak.TurnoverRemainder != 0 || !slices.Equal(oak.Products, products) || len(s.plants.Litter) != 1 || s.plants.Litter[0].Nutrients != 1 || mustHash(t, s) != mustHash(t, r) {
		t.Fatal("restored, split or prepaid stock diverged")
	}
	requireRestores(t, r, "nutrient released to litter")
}

func TestW41TurnoverCheckpointValidation(t *testing.T) {
	s := rootWorld(t, 500, 0, rootID)
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []string{"", `"turnoverRemainder":-1,`, `"turnoverRemainder":24,`, `"turnoverRemainder":null,`} {
		damaged := bytes.Replace(raw, []byte(`"turnoverRemainder":0,`), []byte(replacement), 1)
		if bytes.Equal(damaged, raw) {
			t.Fatal("missing carry")
		}
		if _, err := RestoreCheckpoint(damaged, s.bundle); err == nil {
			t.Errorf("accepted %q", replacement)
		}
	}
}

func TestW41SaturationAndCarry(t *testing.T) {
	// Identical root time in one hour or twelve five-minute steps must
	// fill only the last available slot. Full roots incur no backlog.
	a := rootWorldWithReserve(t, 500, 50, 51, rootID)
	b := requireRestores(t, a, "near saturation")
	for range 2 {
		requireSoilStep(t, a.allocateRoots(millisPerHour))
		for range 12 {
			requireSoilStep(t, b.allocateRoots(300000))
		}
	}
	for _, s := range []*State{a, b} {
		p := &s.plants.Records[0]
		if s.fields.UptakeNutrients != 1 || p.NutrientReserve != 52 || p.NutrientRemainder != 0 {
			t.Fatal(s.fields.UptakeNutrients, p)
		}
		requireSoilStep(t, s.turnover(p, s.bundle.species[p.Species], s.bundle.species[p.Species].stages[p.Stage], 1))
		requireSoilStep(t, s.allocateRoots(300000))
		if p.NutrientsRequested != 0 || p.NutrientRemainder != 48*1000*300000 {
			t.Fatal("backlogged or lost demand", p)
		}
		requireSoilStep(t, s.checkPlantBalance())
	}
}

func TestW41NoTurnoverFromPrepaidProducts(t *testing.T) {
	s := harvestWorld(t)
	p := &s.plants.Records[0]
	sp := s.bundle.species[p.Species]
	st := sp.stages[p.Stage]
	products := slices.Clone(p.Products)
	free := p.NutrientReserve
	requireSoilStep(t, s.turnover(p, sp, st, 100))
	if free == 0 || len(products) == 0 || !slices.Equal(products, p.Products) || p.NutrientReserve != 0 || len(s.plants.Litter) != 1 || s.plants.Litter[0].Nutrients != free {
		t.Fatal("spent prepaid stock", p)
	}
	zero := *st
	zero.NutrientsPerDay = 0
	if p.nutrientSupply(&zero, 0, 0) != 1000 || p.nutrientSupply(st, 0, 0) != 0 {
		t.Fatal("zero-rate stage or prepaid products influenced nutrition")
	}
	requireSoilStep(t, s.checkPlantBalance())
}

// A neighbour's grant in the same interval can empty a shared zone. A
// stage between integer draws with no free reserve must then see the
// stock left after every grant in the zone, not the opening sample,
// whichever owner sorts first.
func TestW41SharedZoneScarcity(t *testing.T) {
	const a, b = "ent_aaa", "ent_bbb"
	for _, taker := range []contracts.EntityID{a, b} {
		t.Run(string(taker), func(t *testing.T) {
			var hashes []string
			for _, ids := range [][]contracts.EntityID{{a, b}, {b, a}} {
				s := rootWorldWithReserve(t, 500, 1, 0, ids...)
				scale := s.Clock.DayLengthMillis * 1000
				draw := func() {
					for i := range s.plants.Records {
						p := &s.plants.Records[i]
						p.NutrientRemainder = 0
						if p.ID == contracts.PlantKey(taker) {
							p.NutrientRemainder = scale - 1
						}
					}
					requireSoilStep(t, s.allocateRoots(1000))
				}
				draw() // the taker draws one of the two units
				if s.fields.UptakeNutrients != 1 {
					t.Fatal("first draw", s.fields.UptakeNutrients)
				}
				draw() // and the last one
				if got := s.WaterBudget(); got.UptakeNutrients != 2 || got.AvailableNutrients != 0 {
					t.Fatal(got)
				}
				for i := range s.plants.Records {
					p := &s.plants.Records[i]
					if p.ID == contracts.PlantKey(taker) {
						if p.NutrientsTaken != 1 || p.nutrition != 1000 {
							t.Fatalf("taker %+v nutrition %d", p.RootSample, p.nutrition)
						}
						continue
					}
					if p.NutrientsRequested != 0 || p.NutrientReserve != 0 || p.CompetingNutrients != 1 {
						t.Fatalf("idle neighbour %+v reserve %d", p.RootSample, p.NutrientReserve)
					}
					if p.nutrition != 0 || p.LimitingFactor != "nutrients" {
						t.Fatalf("emptied zone still feeds the idle neighbour: nutrition %d, limit %s", p.nutrition, p.LimitingFactor)
					}
				}
				requireSoilStep(t, s.checkPlantBalance())
				hashes = append(hashes, mustHash(t, s))
			}
			if hashes[0] != hashes[1] {
				t.Fatal("insertion order changed the result")
			}
		})
	}
}
