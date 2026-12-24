package world

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"hash/fnv"
	"slices"

	"symbios/generated/go/contracts"
)

// Weather law v3. Targets come from the manifest's climate curves; the RNG
// seed string keeps its v1 spelling. A sample holds for five simulated minutes, rounded up to
// a whole tick. The island is small and has one weather: all four quadrants draw
// the same PCG stream, seeded with FNV-1a-64 of weatherStream XOR the manifest
// seed, and so always agree (ADR 0032). They stay apart in the records because the World
// Lab measures by quadrant and can rain on one alone. Region order is z, then x.
// Temperature is in tenths of °C, humidity and cloud in permille, wind in
// tenths of m/s, rain in whole mm/hour. All divisions truncate toward zero.
// The equations below and TestWeatherSeedVectors pin the restart law.
const weatherStream = "weather.v1/southeast"
const weatherIntervalMillis = 300_000
const maxWeatherRainMmPerHour = 44 // (1000-735)/6, at saturated humidity and cloud cover
const weatherMemory = 128          // exponential mean with weight 1/128 per sample (~10.7 simulated hours)

var weatherRegions = [...]contracts.WeatherRegion{
	contracts.WeatherRegionNorthwest, contracts.WeatherRegionNortheast,
	contracts.WeatherRegionSouthwest, contracts.WeatherRegionSoutheast,
}

type weatherState struct {
	UpdatedTick contracts.Tick     `json:"updatedTick"`
	Regions     [4]regionalWeather `json:"regions"`
}

type regionalWeather struct {
	ID                contracts.WeatherRegion `json:"id"`
	TemperatureDeciC  int                     `json:"temperatureDeciC"`
	HumidityPermille  int                     `json:"humidityPermille"`
	CloudPermille     int                     `json:"cloudPermille"`
	WindDeciMPS       int                     `json:"windDeciMps"`
	TemperatureMemory int                     `json:"temperatureMemory"` // scaled by weatherMemory
	HumidityMemory    int                     `json:"humidityMemory"`
	RainRemainder     int64                   `json:"rainRemainder"` // mm·ms/hour left after whole-mm pulses
	// At sample tick T, the elapsed interval ending at T still has this
	// rate. rainMmPerHour() applies from T onward. A water step spans
	// at most 100 s, so it crosses at most one five-minute weather boundary.
	PreviousRainMmPerHour int   `json:"previousRainMmPerHour"`
	RNG                   *Rand `json:"rng"`
}

// climateTarget evaluates mean + seasonal*S/1000 + daylight*L/1000, then for
// each harmonic in order sin*Ys/1000 + cos*Yc/1000. Every term divides
// separately, truncating toward zero. The bundle check limits cycles to 1–2.
func climateTarget(curve contracts.ClimateCurve, sky CelestialSample) int {
	v := int(curve.Mean) + int(curve.Seasonal)*sky.SeasonalPermille/1000 + int(curve.Daylight)*sky.ClearDaylightPermille/1000
	for _, h := range curve.Harmonics {
		y := sky.YearHarmonicPermille[h.Cycles-1]
		v += int(h.Sin)*y[0]/1000 + int(h.Cos)*y[1]/1000
	}
	return v
}

func weatherTargets(cl contracts.ClimateRules, sky CelestialSample) (temperature, humidity int) {
	return climateTarget(cl.Temperature, sky), climateTarget(cl.Humidity, sky)
}

func bounded(value, lo, hi int) int { return min(hi, max(lo, value)) }

func (r *regionalWeather) jitter(radius int) int { return r.RNG.IntN(2*radius+1) - radius }

// Clouds gather around the humidity-dependent target, with a separate gust
// perturbation. Rain needs both humid air and cloud cover: the smaller of
// their excesses limits the rate.
func (r regionalWeather) rainMmPerHour() int {
	return max(0, min(r.HumidityPermille-735, r.CloudPermille-610)) / 6
}

func (r regionalWeather) cloudTarget() int {
	return bounded(2*(r.HumidityPermille-400), 0, 1000)
}

func (s *State) initWeather() {
	sky := s.CelestialAt(0)
	temp, humidity := weatherTargets(s.bundle.manifest.Climate, sky)
	w := &weatherState{}
	for i, id := range weatherRegions {
		h := fnv.New64a()
		h.Write([]byte(weatherStream))
		r := &w.Regions[i]
		r.ID, r.RNG = id, NewRand(s.Seed^h.Sum64())
		r.TemperatureDeciC = bounded(temp+r.jitter(15), -400, 500)
		r.HumidityPermille = bounded(humidity+r.jitter(45), 0, 1000)
		r.CloudPermille = bounded(r.cloudTarget()+r.jitter(80), 0, 1000)
		r.WindDeciMPS = 20 + r.jitter(10)
		r.TemperatureMemory = weatherMemory * r.TemperatureDeciC
		r.HumidityMemory = weatherMemory * r.HumidityPermille
		r.PreviousRainMmPerHour = r.rainMmPerHour()
	}
	s.weather = w
}

// WeatherSystem advances coarse regional weather, even on an empty island.
type WeatherSystem struct{}

func (WeatherSystem) Name() string       { return "weather" }
func (WeatherSystem) Dirty(*State) []int { return nil }
func (WeatherSystem) Spec() SystemSpec {
	return SystemSpec{Version: 3, Reads: []Facet{FacetWeather}, Writes: []Facet{FacetWeather}}
}
func (WeatherSystem) Cadence(s *State) int {
	return int((weatherIntervalMillis + s.StepMillis - 1) / s.StepMillis)
}

func (w WeatherSystem) Step(s *State, _ *StepOutput) {
	cadence := w.Cadence(s)
	if int64(s.Tick)%int64(cadence) != 0 {
		return
	}
	sky := s.CelestialAt(s.Tick)
	temp, humidity := weatherTargets(s.bundle.manifest.Climate, sky)
	next := *s.weather
	next.UpdatedTick = s.Tick
	for i := range next.Regions {
		r := &next.Regions[i]
		r.RNG = r.RNG.clone()
		r.PreviousRainMmPerHour = r.rainMmPerHour()
		r.TemperatureDeciC = bounded(r.TemperatureDeciC+(temp-r.TemperatureDeciC)/8+r.jitter(5), -400, 500)
		r.HumidityPermille = bounded(r.HumidityPermille+(humidity-r.HumidityPermille)/5+r.jitter(100), 0, 1000)
		r.CloudPermille = bounded(r.CloudPermille+(r.cloudTarget()-r.CloudPermille)/3+r.jitter(100), 0, 1000)
		wind := 10 + r.CloudPermille/20 + r.rainMmPerHour()
		r.WindDeciMPS = bounded(r.WindDeciMPS+(wind-r.WindDeciMPS)/4+r.jitter(15), 0, 250)
		r.TemperatureMemory += r.TemperatureDeciC - r.TemperatureMemory/weatherMemory
		r.HumidityMemory += r.HumidityPermille - r.HumidityMemory/weatherMemory
	}
	s.weather = &next
}

func (r regionalWeather) condition() contracts.SeasonalCondition {
	warm := r.TemperatureMemory >= 150*weatherMemory // 15 °C
	wet := r.HumidityMemory >= 665*weatherMemory     // 66.5% relative humidity
	switch {
	case r.TemperatureMemory < 0:
		return contracts.SeasonalConditionFreezing
	case warm && wet:
		return contracts.SeasonalConditionWarmWet
	case warm:
		return contracts.SeasonalConditionWarmDry
	case wet:
		return contracts.SeasonalConditionCoolWet
	default:
		return contracts.SeasonalConditionCoolDry
	}
}

// weatherArea gives inclusive local block columns. A midpoint belongs to
// the east or south half (ADR 0013).
func (s *State) weatherArea(i int) ColumnArea {
	w, _, d := s.volume.Size()
	a := ColumnArea{X1: w/2 - 1, Z1: d/2 - 1}
	if i%2 == 1 {
		a.X0, a.X1 = w/2, w-1
	}
	if i >= 2 {
		a.Z0, a.Z1 = d/2, d-1
	}
	return a
}

func (s *State) weatherRegionAt(x, z int) contracts.WeatherRegion {
	w, _, d := s.volume.Size()
	i := 0
	if x >= w/2 {
		i++
	}
	if z >= d/2 {
		i += 2
	}
	return weatherRegions[i]
}

// transmittedLight retains the weather projection's full precision.
// At full cover 25% of clear-sky daylight reaches exposed ground.
func (r regionalWeather) transmittedLight(sky CelestialSample) int {
	return sky.ClearDaylightPermille * (4000 - 3*r.CloudPermille)
}

// EnvironmentForRegion projects a detached sample at the committed tick.
// Light uses today's sun and the last regional cloud sample. Every other
// measurement retains the tick at which weather last stepped.
func (s *State) EnvironmentForRegion(id contracts.WeatherRegion) (contracts.Environment, bool) {
	i := slices.Index(weatherRegions[:], id)
	if i < 0 {
		return contracts.Environment{}, false
	}
	r := s.weather.Regions[i]
	sky := s.CelestialAt(s.Tick)
	light := float64(r.transmittedLight(sky)) / 4_000_000
	value := func(v contracts.EnvironmentVariable, n float64, unit contracts.SensorUnit, t contracts.Tick) contracts.EnvironmentValue {
		return contracts.EnvironmentValue{Variable: v, Value: n, Unit: unit, Source: contracts.EnvironmentSourceSimulated, Freshness: contracts.FreshnessFresh, UpdatedTick: t}
	}
	t := s.weather.UpdatedTick
	condition := r.condition()
	return contracts.Environment{TimeOfDay: sky.DayFraction, Daylight: light, Region: &id, SeasonalCondition: &condition, Phenomena: s.phenomena(r, sky), Variables: []contracts.EnvironmentValue{
		value(contracts.EnvironmentVariableDaylight, light, contracts.SensorUnitRelative, s.Tick),
		value(contracts.EnvironmentVariableAirTemperature, float64(r.TemperatureDeciC)/10, contracts.SensorUnitCelsius, t),
		value(contracts.EnvironmentVariableHumidity, float64(r.HumidityPermille)/10, contracts.SensorUnitPercent, t),
		value(contracts.EnvironmentVariablePrecipitationRate, float64(r.rainMmPerHour()), contracts.SensorUnitMillimetersPerHour, t),
		value(contracts.EnvironmentVariableCloudCover, float64(r.CloudPermille)/1000, contracts.SensorUnitRelative, t),
		value(contracts.EnvironmentVariableWindSpeed, float64(r.WindDeciMPS)/10, contracts.SensorUnitMetersPerSecond, t),
	}}, true
}

// WorldEnvironment samples the fixed installed spawn quadrant (ADR 0013).
func (s *State) WorldEnvironment() contracts.Environment {
	e, _ := s.EnvironmentForRegion(contracts.WeatherRegionSoutheast)
	return e
}

// All weather checkpoint members are required. Inspect the JSON shape before
// Go decoding would turn absent or null measurements into valid zeroes.
// Unknown names and duplicate names are rejected by the decoder as well.
func decodeWeatherRecord(data []byte, dst any, fieldCount int) error {
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if len(fields) != fieldCount {
		return fmt.Errorf("world: weather record has %d fields, want %d", len(fields), fieldCount)
	}
	for _, v := range fields {
		if v.Kind() == 'n' {
			return fmt.Errorf("world: null weather checkpoint field")
		}
	}
	return json.Unmarshal(data, dst, json.RejectUnknownMembers(true))
}

func (r *regionalWeather) UnmarshalJSON(data []byte) error {
	type wire regionalWeather
	var v wire
	if err := decodeWeatherRecord(data, &v, 10); err != nil {
		return err
	}
	*r = regionalWeather(v)
	if r.RainRemainder < 0 || r.RainRemainder >= millisPerHour || r.RNG == nil || r.TemperatureDeciC < -400 || r.TemperatureDeciC > 500 ||
		r.HumidityPermille < 0 || r.HumidityPermille > 1000 || r.CloudPermille < 0 || r.CloudPermille > 1000 ||
		r.WindDeciMPS < 0 || r.WindDeciMPS > 250 || r.PreviousRainMmPerHour < 0 || r.PreviousRainMmPerHour > maxWeatherRainMmPerHour ||
		r.TemperatureMemory < -400*weatherMemory || r.TemperatureMemory > 500*weatherMemory ||
		r.HumidityMemory < 0 || r.HumidityMemory > 1000*weatherMemory {
		return fmt.Errorf("world: invalid weather sample for region %q", r.ID)
	}
	return nil
}

func (w *weatherState) UnmarshalJSON(data []byte) error {
	type wire weatherState
	var v wire
	if err := decodeWeatherRecord(data, &v, 2); err != nil {
		return err
	}
	for i, id := range weatherRegions {
		if v.Regions[i].ID != id {
			return fmt.Errorf("world: weather region %d is %q, want %q", i, v.Regions[i].ID, id)
		}
	}
	*w = weatherState(v)
	return nil
}

func (s *State) restoreWeather(w *weatherState) error {
	if w == nil {
		return fmt.Errorf("world: checkpoint weather is required")
	}
	cadence := contracts.Tick((WeatherSystem{}).Cadence(s))
	if w.UpdatedTick < 0 || w.UpdatedTick > s.Tick || w.UpdatedTick%cadence != 0 {
		return fmt.Errorf("world: invalid weather sample tick %d at tick %d", w.UpdatedTick, s.Tick)
	}
	for _, e := range s.schedule {
		if e.Name == "weather" && s.Tick-w.UpdatedTick >= cadence {
			return fmt.Errorf("world: scheduled weather sample at tick %d is missing", s.Tick-s.Tick%cadence)
		}
	}
	s.weather = w
	return nil
}
