package world

import (
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
)

const millisPerHour int64 = 3_600_000

// These IDs belong to RainSystem. Caller-supplied inputs have a separate
// allowance of 64 and may coexist with all four regional pulses.
var rainInputIDs = [...]string{"weather.northwest", "weather.northeast", "weather.southwest", "weather.southeast"}

// RainSystem converts the last water step's precipitation into whole
// millimetres over each region. Fields partition each pulse if enabled.
// Legacy bundles continue to drive LiquidSystem's area inputs.
type RainSystem struct{ lab *labRain }

func (RainSystem) Name() string       { return "rain" }
func (RainSystem) Dirty(*State) []int { return nil }
func (RainSystem) Spec() SystemSpec {
	return SystemSpec{Version: 2, After: []string{"weather"},
		Reads:  []Facet{FacetWeather, FacetLiquidInputs, FacetBlocks, FacetLiquids, FacetFields},
		Writes: []Facet{FacetWeather, FacetLiquidInputs, FacetFields}}
}
func (RainSystem) Cadence(s *State) int {
	if s.weather != nil {
		for _, spec := range s.bundle.liquidSpecs {
			if spec.Slug == "water" {
				return spec.StepTicks
			}
		}
	}
	return 0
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
	var pulses []LiquidInput
	changed := false
	for i, region := range s.weather.Regions {
		elapsed := rain.lab.integrate(i, start, boundary, region.PreviousRainMmPerHour) +
			rain.lab.integrate(i, boundary, s.Tick, region.rainMmPerHour())
		amount := region.RainRemainder + s.StepMillis*elapsed
		remainders[i] = amount % millisPerHour
		changed = changed || region.RainRemainder != remainders[i]
		if mm := amount / millisPerHour; mm > 0 {
			if s.fields != nil {
				s.admitRain(region.ID, mm)
			} else {
				pulses = append(pulses, LiquidInput{ID: rainInputIDs[i], Area: s.weatherArea(i), Material: "water", MmPerStep: mm})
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
	s.setRainInputs(pulses)
}

func (s *State) rainInputRegion(id string) int {
	if s.weather == nil {
		return -1
	}
	return slices.Index(rainInputIDs[:], id)
}

func (s *State) isRainInput(in LiquidInput) bool { return s.rainInputRegion(in.ID) >= 0 }

// setRainInputs replaces only rain's portion of the shared input list. At
// most one pulse per region survives until the next water step.
func (s *State) setRainInputs(pulses []LiquidInput) {
	if len(pulses) == 0 && !slices.ContainsFunc(s.liquids.inputs, s.isRainInput) {
		return
	}
	for _, in := range s.liquids.inputs {
		if !s.isRainInput(in) {
			pulses = append(pulses, in)
		}
	}
	s.installLiquidInputs(pulses)
}

// A saved regional pulse must have the only material and area its ID can
// describe, and a depth reachable in a water step at the weather law's cap.
func (s *State) checkRainInput(in LiquidInput, region int) error {
	step := int64((RainSystem{}).Cadence(s))
	maxDepth := (millisPerHour - 1 + step*s.StepMillis*maxWeatherRainMmPerHour) / millisPerHour
	if s.bundle.fields != nil || step == 0 || in.Material != "water" || in.Area != s.weatherArea(region) || in.MmPerStep <= 0 || in.MmPerStep > maxDepth {
		return fmt.Errorf("world: invalid regional rain input %s", in.ID)
	}
	return nil
}
