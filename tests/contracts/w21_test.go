package contracts_test

import (
	"encoding/json/v2"
	"maps"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

// TestW21Contracts pins the protocol 10.3.0 surface: climate curves, winter rules, species
// dormancy traits, snow cover and ice.
func TestW21Contracts(t *testing.T) {
	type object = map[string]any
	load := func(kind, name, file string) object {
		t.Helper()
		var doc object
		if err := json.Unmarshal(readFixture(t, kind, name+"/"+file+".json"), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	check := func(name string, doc any, want bool) {
		t.Helper()
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Validate(name, raw); (err == nil) != want {
			t.Errorf("%s acceptance, want %v, error %v", name, want, err)
		}
	}
	with := func(doc object, field string, value any) object {
		out := maps.Clone(doc)
		out[field] = value
		return out
	}
	without := func(doc object, field string) object {
		out := maps.Clone(doc)
		delete(out, field)
		return out
	}

	t.Run("protocol", func(t *testing.T) {
		if c.CurrentProtocolVersion != "10.3.0" {
			t.Fatalf("protocol = %s", c.CurrentProtocolVersion)
		}
		island := load("valid", "WorldManifest", "island")
		if island["protocolVersion"] != "10.3.0" {
			t.Fatal(island["protocolVersion"])
		}
		check("WorldManifest", island, true)
		check("WorldManifest", with(island, "protocolVersion", "9.0.0"), false)
	})

	t.Run("climate and winter", func(t *testing.T) {
		island := load("valid", "WorldManifest", "island")
		climate := island["climate"].(object)
		for _, field := range []string{"temperature", "humidity", "winter"} {
			check("ClimateRules", without(climate, field), false)
		}
		curve := climate["temperature"].(object)
		check("ClimateCurve", curve, true)
		harmonic := func(cycles int) object { return object{"cycles": cycles, "sin": 106, "cos": -106} }
		for _, tc := range []struct {
			name      string
			harmonics []any
			want      bool
		}{
			{"none", []any{}, true},
			{"one", []any{harmonic(1)}, true},
			{"two", []any{harmonic(1), harmonic(2)}, true},
			{"cycles 3", []any{harmonic(3)}, false},
			{"cycles 0", []any{harmonic(0)}, false},
			{"duplicate cycles", []any{harmonic(1), harmonic(1)}, false},
			{"three", []any{harmonic(1), harmonic(2), harmonic(1)}, false},
		} {
			t.Run(tc.name, func(t *testing.T) { check("ClimateCurve", with(curve, "harmonics", tc.harmonics), tc.want) })
		}
		for _, field := range []string{"mean", "seasonal", "daylight", "harmonics"} {
			check("ClimateCurve", without(curve, field), false)
		}
		for _, v := range []int{-1001, 1001} {
			check("ClimateCurve", with(curve, "seasonal", v), false)
			check("ClimateCurve", with(curve, "daylight", v), false)
			check("ClimateHarmonic", object{"cycles": 1, "sin": v, "cos": 0}, false)
			check("ClimateHarmonic", object{"cycles": 1, "sin": 0, "cos": v}, false)
		}
		for _, tc := range []struct {
			mean int
			want bool
		}{{-401, false}, {-400, true}, {500, true}} {
			check("ClimateCurve", with(curve, "mean", tc.mean), tc.want)
		}
		humidity := climate["humidity"].(object)
		for _, tc := range []struct {
			mean int
			want bool
		}{{0, true}, {1000, true}, {1001, false}} {
			check("ClimateCurve", with(humidity, "mean", tc.mean), tc.want)
		}

		winter := climate["winter"].(object)
		check("WinterRules", winter, true)
		for field := range winter {
			check("WinterRules", without(winter, field), false)
		}
		for field, lim := range map[string][2]int{
			"snowAtOrBelowDeciC":      {-400, 100},
			"meltMmPerDegreeDay":      {0, 50},
			"meltMmPerSunDay":         {0, 100},
			"insulationMm":            {0, 1000},
			"coverDustingMm":          {1, 1000},
			"coverDeepMm":             {1, 10000},
			"iceFreezeAtOrBelowDeciC": {-400, 100},
			"iceThawAboveDeciC":       {-400, 100},
			"iceFreezeAfterMs":        {1, 43200000},
			"iceThawAfterMs":          {1, 43200000},
		} {
			check("WinterRules", with(winter, field, lim[0]), true)
			check("WinterRules", with(winter, field, lim[1]), true)
			check("WinterRules", with(winter, field, lim[0]-1), false)
			check("WinterRules", with(winter, field, lim[1]+1), false)
		}
		check("WinterRules", with(winter, "enabled", 1), false)
	})

	t.Run("species traits", func(t *testing.T) {
		island := load("valid", "WorldManifest", "island")
		species := island["vegetation"].(object)["species"].([]any)[0].(object)
		check("SpeciesProfile", species, true)
		for _, field := range []string{"dormancy", "deciduous", "bareShadePermille", "lightIndependent"} {
			check("SpeciesProfile", without(species, field), false)
		}
		dormancy := species["dormancy"].(object)
		check("Dormancy", dormancy, true)
		for field, lim := range map[string][2]int{
			"enterDayLengthPermille": {0, 1000},
			"enterAtOrBelowDeciC":    {-400, 500},
			"wakeAtOrAboveDeciC":     {-400, 500},
			"wakeAfterMs":            {0, 43200000},
			"frostLimitDeciC":        {-400, 500},
			"maintenancePermille":    {0, 1000},
		} {
			check("Dormancy", without(dormancy, field), false)
			check("Dormancy", with(dormancy, field, lim[0]), true)
			check("Dormancy", with(dormancy, field, lim[1]), true)
			check("Dormancy", with(dormancy, field, lim[0]-1), false)
			check("Dormancy", with(dormancy, field, lim[1]+1), false)
		}
		check("SpeciesProfile", with(species, "bareShadePermille", 1001), false)
	})

	t.Run("snow cover", func(t *testing.T) {
		patch := func(x, z, level int) object { return object{"x": x, "z": z, "level": level} }
		for _, level := range []int{0, 1, 2, 3} {
			check("SnowPatch", patch(8, 12, level), level <= 2)
		}
		check("SnowPatch", patch(-4, 0, 1), false)
		check("SnowPatch", object{"x": 0, "z": 0}, false)
		event := load("valid", "WorldEvent", "snow-cover-changed")
		payload := event["payload"].(object)
		check("WorldEvent", event, true)
		many := func(n int) []any {
			out := make([]any, n)
			for i := range out {
				out[i] = patch(4*(i%1000), 4*(i/1000), i%3)
			}
			return out
		}
		for _, tc := range []struct {
			n    int
			want bool
		}{{0, false}, {1, true}, {4096, true}, {4097, false}} {
			check("WorldEvent", with(event, "payload", with(payload, "patches", many(tc.n))), tc.want)
		}

		world := load("valid", "BlockWorld", "tiny")
		check("BlockWorld", world, true)
		for _, tc := range []struct {
			name    string
			patches []any
			want    bool
		}{
			{"level 1 and 2", []any{patch(0, 0, 1), patch(4, 0, 2)}, true},
			{"level 0", []any{patch(0, 0, 0)}, false},
			{"level 3", []any{patch(0, 0, 3)}, false},
			{"empty", []any{}, false},
		} {
			check("BlockWorld", with(world, "snow", tc.patches), tc.want)
		}
		big := make([]any, 16385)
		for i := range big {
			big[i] = patch(4*(i%1000), 4*(i/1000), 1)
		}
		check("BlockWorld", with(world, "snow", big[:16384]), true)
		check("BlockWorld", with(world, "snow", big), false)
	})

	t.Run("ice and frozen water", func(t *testing.T) {
		flow := load("valid", "WorldEvent", "blocks-changed-flow")
		payload := flow["payload"].(object)
		ice := with(with(with(payload, "cause", "ice"), "changes", []any{}), "chunks", []any{})
		check("WorldEvent", with(flow, "payload", ice), true)
		check("WorldEvent", with(flow, "payload", with(payload, "cause", "melt")), false)

		world := load("valid", "BlockWorld", "tiny")
		body := object{"id": "wb_pond", "kind": "pool", "anchor": object{"x": 1, "y": 1, "z": 1}, "levelMm": 100, "volumeLiters": 125, "falls": []any{}}
		check("WaterBody", body, true)
		check("WaterBody", with(body, "frozen", true), true)
		check("WaterBody", with(body, "frozen", false), false)
		check("BlockWorld", with(world, "water", []any{with(body, "frozen", true)}), true)

		observed := load("valid", "ObservedWater", "drawable")
		check("ObservedWater", observed, true)
		check("ObservedWater", with(observed, "frozen", true), true)
		check("ObservedWater", with(observed, "frozen", false), false)

		block := object{"b": object{"x": 1, "y": 1, "z": 1}, "material": "grass"}
		check("ObservedBlock", block, true)
		for _, cover := range []string{"dusting", "deep"} {
			check("ObservedBlock", with(block, "snowCover", cover), true)
		}
		check("ObservedBlock", with(block, "snowCover", "none"), false)

		plants := load("valid", "BlockWorld", "tiny")["plants"].([]any)
		if len(plants) > 0 {
			plant := plants[0].(object)
			check("PublicPlant", with(plant, "bare", true), true)
			check("PublicPlant", with(plant, "bare", false), false)
		}
	})

	t.Run("freezing condition", func(t *testing.T) {
		for _, condition := range []string{"cool_dry", "cool_wet", "warm_dry", "warm_wet", "freezing"} {
			check("SeasonalCondition", condition, true)
		}
		check("SeasonalCondition", "frozen", false)
		if !slices.Contains(c.SeasonalConditionValues, "freezing") {
			t.Error("SeasonalConditionValues has no freezing")
		}
	})

	t.Run("lab snow accounting", func(t *testing.T) {
		water := load("valid", "LabReport", "rain-pulse")["water"].(object)
		check("LabWaterBudget", water, true)
		for _, field := range []string{"admittedSnowMl", "excludedSnowMl", "meltMl", "snowMl"} {
			doc := without(water, field)
			check("LabWaterBudget", doc, false)
			for _, v := range []any{-1, 0.5, 1 << 53} {
				check("LabWaterBudget", with(doc, field, v), false)
			}
		}
		soil := load("valid", "LabFrame", "dry-bank")["probe"].(object)["sample"].(object)["soil"].(object)
		check("LabSoil", soil, true)
		for _, field := range []string{"snowMm", "frozen"} {
			check("LabSoil", without(soil, field), false)
		}
		check("LabSoil", with(soil, "snowMm", -1), false)
		check("LabSoil", with(soil, "snowMm", 0.5), false)
		check("LabSoil", with(soil, "frozen", 1), false)
	})
}
