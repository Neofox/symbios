package world

import "symbios/generated/go/contracts"

const millisPerHour int64 = 3_600_000

// RainSystem integrates precipitation over each water step and admits
// whole millimetres to the regional field budget, as snow where the
// region's air is at or below the winter threshold (law 3, snow.go).
type RainSystem struct{ lab *labRain }

func (RainSystem) Name() string       { return "rain" }
func (RainSystem) Dirty(*State) []int { return nil }
func (RainSystem) Spec() SystemSpec {
	return SystemSpec{Version: 3, After: []string{"weather"},
		Reads:  []Facet{FacetWeather, FacetBlocks, FacetLiquids, FacetFields},
		Writes: []Facet{FacetWeather, FacetFields}}
}
func (RainSystem) Cadence(s *State) int {
	spec, _ := s.bundle.specOf(s.bundle.fields.water)
	return spec.StepTicks
}

func (rain RainSystem) Step(s *State, _ *StepOutput) {
	step := contracts.Tick(rain.Cadence(s))
	if step == 0 || s.Tick < step || s.Tick%step != 0 {
		return
	}
	// [tick-step, tick) crosses at most one weather update. An update at
	// tick contributes zero time at its new rate.
	start := s.Tick - step
	boundary := max(start, s.weather.UpdatedTick)
	var remainders [4]int64
	changed := false
	for i, region := range s.weather.Regions {
		elapsed := rain.lab.integrate(i, start, boundary, region.PreviousRainMmPerHour) +
			rain.lab.integrate(i, boundary, s.Tick, region.rainMmPerHour())
		amount := region.RainRemainder + s.StepMillis*elapsed
		remainders[i] = amount % millisPerHour
		changed = changed || region.RainRemainder != remainders[i]
		if mm := amount / millisPerHour; mm > 0 {
			if s.snowing(region) {
				s.admitSnow(region.ID, mm)
			} else {
				s.admitRain(region.ID, mm)
			}
		}
	}
	if changed {
		w := *s.weather // shared immutable sample; weather alone advances the RNGs
		for i, rest := range remainders {
			w.Regions[i].RainRemainder = rest
		}
		s.weather = &w
	}
}
