package world

import (
	"encoding/json/v2"
	"math"
	"reflect"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world/ckpttest"
)

func weatherWorld(t *testing.T) *State {
	t.Helper()
	b := *navFloor(t, 16).bundle
	b.manifest.Seed = 20261207
	b.manifest.Clock.DayLengthMillis = 43_200_000
	b.manifest.Clock.StartTimeOfDay = 0.25
	b.manifest.Climate = law1Climate(60, 40, 25)
	s, err := NewState(&b, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWeatherStageAndCheckpointContinuity(t *testing.T) {
	s := weatherWorld(t)
	sys := WeatherSystem{}
	k, err := NewKernel(s, []System{sys})
	if err != nil {
		t.Fatal(err)
	}
	for range sys.Cadence(s) - 1 {
		if _, err := k.Step(s); err != nil {
			t.Fatal(err)
		}
	}
	h := hash(t, s)
	staged := s.Clone()
	if _, err := k.Step(staged); err != nil {
		t.Fatal(err)
	}
	if hash(t, s) != h || s.weather.UpdatedTick != 0 || staged.weather.UpdatedTick != 3000 {
		t.Fatal("staged sample advanced the committed weather")
	}
	cp, err := staged.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := RestoreCheckpoint(cp, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	for range 10 {
		for _, x := range []*State{staged, resumed} {
			for range sys.Cadence(x) {
				if _, err := k.Step(x); err != nil {
					t.Fatal(err)
				}
			}
		}
		if hash(t, staged) != hash(t, resumed) {
			t.Fatal("resume diverged", staged.Tick)
		}
	}
}

func TestWeatherEnvironmentRegions(t *testing.T) {
	s := weatherWorld(t)
	s.Tick = 108000 // local noon
	seen := map[float64]bool{}
	for i, id := range weatherRegions {
		a := s.weatherArea(i)
		if want := ([]ColumnArea{{X0: 0, Z0: 0, X1: 7, Z1: 7}, {X0: 8, Z0: 0, X1: 15, Z1: 7}, {X0: 0, Z0: 8, X1: 7, Z1: 15}, {X0: 8, Z0: 8, X1: 15, Z1: 15}})[i]; a != want {
			t.Fatalf("%s area %+v, want %+v", id, a, want)
		}
		if got := s.weatherRegionAt(a.X0, a.Z0); got != id {
			t.Fatal(id, a, got)
		}
		if got := s.weatherRegionAt(a.X1, a.Z1); got != id {
			t.Fatal(id, a, got)
		}
		e, ok := s.EnvironmentForRegion(id)
		if !ok || *e.Region != id || e.SeasonalCondition == nil || len(e.Variables) != 6 {
			t.Fatal(e)
		}
		if _, err := contracts.Encode(e); err != nil {
			t.Fatal(err)
		}
		sky := s.CelestialAt(s.Tick)
		if e.Daylight >= float64(sky.ClearDaylightPermille)/1000 {
			t.Fatal("no attenuation", e)
		}
		for _, v := range e.Variables {
			want := contracts.Tick(0)
			if v.Variable == contracts.EnvironmentVariableDaylight {
				want = s.Tick
				if v.Value != e.Daylight {
					t.Fatal(e)
				}
			}
			if v.Source != contracts.EnvironmentSourceSimulated || v.Freshness != contracts.FreshnessFresh || v.UpdatedTick != want {
				t.Fatal(v)
			}
			if v.Variable == contracts.EnvironmentVariableAirTemperature {
				seen[v.Value] = true
			}
		}
	}
	if len(seen) != 1 {
		t.Fatalf("the island has more than one weather: %v", seen)
	}
}

func TestWeatherRejectsMalformedCheckpoint(t *testing.T) {
	s := weatherWorld(t)
	b, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func(map[string]any)
	}{
		// Missing and null sections are exercised in TestCheckpointRequiresEnvelope.
		{"off cadence", func(w map[string]any) { w["updatedTick"] = 1 }},
		{"missing tick", func(w map[string]any) { delete(w, "updatedTick") }},
		{"missing region", func(w map[string]any) { w["regions"] = []any{} }},
		{"bad RNG", func(w map[string]any) { checkpointRegion(w)["rng"] = "QQ==" }},
		{"null humidity", func(w map[string]any) { checkpointRegion(w)["humidityPermille"] = nil }},
		{"missing humidity", func(w map[string]any) { delete(checkpointRegion(w), "humidityPermille") }},
		{"humidity outside domain", func(w map[string]any) { checkpointRegion(w)["humidityPermille"] = 1001 }},
		{"duplicate region", func(w map[string]any) { checkpointRegion(w)["id"] = "southeast" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var doc map[string]any
			if err := json.Unmarshal(ckpttest.Read(t, b)["weather"], &doc); err != nil {
				t.Fatal(err)
			}
			tc.edit(doc)
			corrupt := patchCheckpoint(t, b, "weather", doc)
			if _, err = RestoreCheckpoint(corrupt, s.bundle); err == nil {
				t.Fatal("accepted corrupt weather")
			}
		})
	}
}
func checkpointRegion(w map[string]any) map[string]any {
	return w["regions"].([]any)[0].(map[string]any)
}

func TestWeatherSeedVectors(t *testing.T) {
	s := weatherWorld(t)
	var got [][7]int
	var prev [4]int
	firstStorm := false
	for t0 := contracts.Tick(0); t0 <= 99000; t0 += 3000 {
		s.Tick = t0
		if t0 > 0 {
			(WeatherSystem{}).Step(s, &StepOutput{})
		}
		var v [4][7]int
		for i, r := range s.weather.Regions {
			if t0 > 0 && r.PreviousRainMmPerHour != prev[i] {
				t.Fatal("wrong prior rate", t0, r.ID)
			}
			prev[i] = r.rainMmPerHour()
			v[i] = [7]int{r.TemperatureDeciC, r.HumidityPermille, r.CloudPermille, r.WindDeciMPS, r.rainMmPerHour(), r.TemperatureMemory, r.HumidityMemory}
			if !firstStorm && r.rainMmPerHour() >= 6 {
				t.Logf("the first storm at tick %d, %d mm/hour", t0, r.rainMmPerHour())
				firstStorm = true
			}
		}
		// The island has one weather.
		if v[1] != v[0] || v[2] != v[0] || v[3] != v[0] {
			t.Fatalf("tick %d: the quadrants differ: %v", t0, v)
		}
		if t0 <= 6000 {
			got = append(got, v[0])
		}
	}
	if !firstStorm {
		t.Fatal("dry throughout")
	}
	// In each vector: deci-°C, humidity and cloud permille, deci-m/s,
	// mm/hour, temperature and humidity exponential sums.
	want := [][7]int{
		{124, 686, 557, 20, 0, 15872, 87808},
		{125, 683, 518, 22, 0, 15873, 87805},
		{127, 761, 612, 25, 0, 15876, 87881},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("vectors: %#v", got)
	}
}

func TestWeatherIndependentStreams(t *testing.T) {
	a, b := weatherWorld(t), weatherWorld(t)
	a.Rand.Uint64()
	a.weather.Regions[0].RNG.Uint64()
	for _, s := range []*State{a, b} {
		s.Tick = 3000
		(WeatherSystem{}).Step(s, &StepOutput{})
	}
	for i, id := range weatherRegions {
		e, _ := a.EnvironmentForRegion(id)
		other, _ := b.EnvironmentForRegion(id)
		if reflect.DeepEqual(e, other) != (i != 0) {
			t.Fatal("independence of", id, e, other)
		}
	}
	untouched := NewRand(b.Seed)
	if b.Rand.Uint64() != untouched.Uint64() {
		t.Fatal("weather consumed the main stream")
	}
	before := hash(t, b)
	b.weather.Regions[2].RNG.Uint64()
	if hash(t, b) == before {
		t.Fatal("regional RNG omitted from hash")
	}
}

// The island is too small for two weathers (ADR 0032): for a day and a half of
// samples every quadrant has the same one.
func TestOneWeatherEverywhere(t *testing.T) {
	s := weatherWorld(t)
	rained := false
	for range 216 {
		s.Tick += 3000
		(WeatherSystem{}).Step(s, &StepOutput{})
		first, _ := s.EnvironmentForRegion(weatherRegions[0])
		for i, id := range weatherRegions {
			e, _ := s.EnvironmentForRegion(id)
			if !reflect.DeepEqual(e.Variables, first.Variables) || *e.SeasonalCondition != *first.SeasonalCondition {
				t.Fatalf("tick %d: %s has %+v, %s has %+v", s.Tick, id, e.Variables, weatherRegions[0], first.Variables)
			}
			rained = rained || s.weather.Regions[i].rainMmPerHour() > 0
		}
	}
	if !rained {
		t.Fatal("it never rained")
	}
}

func TestWeatherSeasonalResponse(t *testing.T) {
	s := weatherWorld(t)
	sys := WeatherSystem{}
	cadence := contracts.Tick(sys.Cadence(s))
	// Compare four complete island days around each solstice. This unit
	// test advances the isolated law directly at every scheduled sample.
	var temperature, humidity [2]int
	var count [2]int
	for s.Tick = cadence; s.Tick < 50*432000; s.Tick += cadence {
		sys.Step(s, &StepOutput{})
		day := s.Tick / 432000
		var season int
		switch {
		case day >= 13 && day < 17:
			season = 0
		case day >= 43 && day < 47:
			season = 1
		default:
			continue
		}
		for _, r := range s.weather.Regions {
			temperature[season] += r.TemperatureDeciC
			humidity[season] += r.HumidityPermille
			count[season]++
		}
	}
	if temperature[0]/count[0]-temperature[1]/count[1] < 150 || humidity[1]/count[1]-humidity[0]/count[0] < 60 {
		t.Fatalf("summer and winter sums (tenths °C, humidity permille) %v %v over %v samples", temperature, humidity, count)
	}
	r := regionalWeather{TemperatureDeciC: -100, HumidityPermille: 10, TemperatureMemory: 150 * weatherMemory, HumidityMemory: 665 * weatherMemory}
	if r.condition() != contracts.SeasonalConditionWarmWet {
		t.Fatal("classified the instantaneous sample instead of seasonal memory")
	}
	r.TemperatureMemory--
	if r.condition() != contracts.SeasonalConditionCoolWet {
		t.Fatal(r.condition())
	}
	r.HumidityMemory--
	if r.condition() != contracts.SeasonalConditionCoolDry {
		t.Fatal(r.condition())
	}
	r.TemperatureMemory++
	if r.condition() != contracts.SeasonalConditionWarmDry {
		t.Fatal(r.condition())
	}
}

func TestWeatherLightAndRateBounds(t *testing.T) {
	s := weatherWorld(t)
	s.Tick = 108000
	sky := s.CelestialAt(s.Tick)
	clear := float64(sky.ClearDaylightPermille) / 1000
	for _, tc := range []struct {
		cover     int
		transmits float64
	}{{0, 1}, {500, 0.625}, {1000, 0.25}} {
		s.weather.Regions[3].CloudPermille = tc.cover
		got := s.WorldEnvironment().Daylight
		if math.Abs(got-clear*tc.transmits) > 1e-15 {
			t.Fatalf("cloud %d: daylight %v, clear %v", tc.cover, got, clear)
		}
	}
	for _, tc := range []struct{ humidity, cloud, rate int }{{1000, 1000, 44}, {735, 1000, 0}, {1000, 610, 0}, {741, 1000, 1}, {1000, 616, 1}} {
		r := regionalWeather{HumidityPermille: tc.humidity, CloudPermille: tc.cloud}
		if got := r.rainMmPerHour(); got != tc.rate {
			t.Fatalf("humidity %d cloud %d: rate %d, want %d", tc.humidity, tc.cloud, got, tc.rate)
		}
	}
	s.StepMillis = 777
	if n := (WeatherSystem{}).Cadence(s); n != 387 {
		t.Fatalf("cadence %d for 777 ms ticks", n)
	}
}

func TestClimateLaw1Targets(t *testing.T) {
	s := weatherWorld(t)
	cl := s.bundle.manifest.Climate
	for k := range contracts.Tick(60 * 144) { // 144 weather ticks per day, one 60-day year
		sky := s.CelestialAt(k * 3000)
		S, L := sky.SeasonalPermille, sky.ClearDaylightPermille
		wantT, wantH := 130+360*S/1000+75*L/1000, 690-180*S/1000-100*L/1000
		if gotT, gotH := weatherTargets(cl, sky); gotT != wantT || gotH != wantH {
			t.Fatalf("tick %d: got (%d,%d), want (%d,%d)", k*3000, gotT, gotH, wantT, wantH)
		}
	}
}

func TestClimateHarmonicLag(t *testing.T) {
	s := weatherWorld(t)
	curve := contracts.ClimateCurve{Mean: 100, Harmonics: []contracts.ClimateHarmonic{{Cycles: 1, Sin: 106, Cos: -106}}}
	const dayTicks, perDay = 432_000, 144
	best, worst := -1, -1
	hi, lo := math.MinInt, math.MaxInt
	for day := range 60 {
		sum := 0
		for k := range perDay {
			sum += climateTarget(curve, s.CelestialAt(contracts.Tick(day*dayTicks+k*3000)))
		}
		if sum > hi {
			hi, best = sum, day
		}
		if sum < lo {
			lo, worst = sum, day
		}
	}
	if best != 22 && best != 23 || worst != 52 && worst != 53 {
		t.Fatalf("daily mean peaks on day %d and bottoms on day %d, want 22-23 and 52-53", best, worst)
	}
}

func TestFreezingCondition(t *testing.T) {
	r := regionalWeather{TemperatureMemory: -10 * weatherMemory, HumidityMemory: 700 * weatherMemory}
	if got := r.condition(); got != contracts.SeasonalConditionFreezing {
		t.Fatalf("condition %q, want freezing", got)
	}
}
