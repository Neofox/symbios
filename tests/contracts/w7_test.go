package contracts_test

import (
	"encoding/json/v2"
	"maps"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW7Contracts(t *testing.T) {
	type object = map[string]any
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
	load := func(name, fixture string) object {
		t.Helper()
		var doc object
		if err := json.Unmarshal(readFixture(t, "valid", name+"/"+fixture+".json"), &doc); err != nil {
			t.Fatal(err)
		}
		check(name, doc, true)
		return doc
	}
	with := func(doc object, field string, value any) object {
		out := maps.Clone(doc)
		out[field] = value
		return out
	}

	if c.CurrentProtocolVersion != "10.1.0" {
		t.Errorf("wire version = %s", c.CurrentProtocolVersion)
	}
	run := load("LabRun", "fork")
	check("LabRun", with(run, "protocolVersion", "9.2.0"), false)
	check("LabRun", with(run, "durationTicks", 90071992547409), true)
	check("LabRun", with(run, "durationTicks", 90071992547410), false)
	check("LabRun", with(run, "commands", nil), false)
	check("LabRun", with(run, "extra", 0), false)
	fork := run["fork"].(object)
	for k := range fork {
		missing := maps.Clone(fork)
		delete(missing, k)
		check("LabRun", with(run, "fork", missing), false)
	}
	check("LabFork", with(fork, "cutTick", -1), false)
	check("LabFork", with(fork, "parentDigest", "unverified"), false)
	check("LabRun", with(run, "fork", nil), false)
	check("LabRun", with(run, "judgment", "passed"), true)
	load("LabSuite", "negative")
	load("LabComparison", "treatment")
	load("LabComparisonPoint", "gap")
	for _, tc := range []struct{ name, file, field string }{
		{"LabHistoryPage", "bank", "samples"}, {"LabLayerPage", "dry", "tiles"},
	} {
		page := load(tc.name, tc.file)
		row := page[tc.field].([]any)[0]
		for _, n := range []int{0, 256, 257} {
			check(tc.name, with(page, tc.field, slices.Repeat([]any{row}, n)), n == 256)
		}
	}
	layer := load("LabRequest", "layer")["layer"].(object)
	check("LabLayerRequest", with(layer, "generation", -1), false)
	check("LabLayerRequest", with(layer, "width", 257), false)
	check("LabLayerRequest", with(layer, "layer", "unknown"), false)
	start := load("LabStart", "plot")
	info := object{"key": run["key"], "runDigest": run["runDigest"], "durationTicks": 1, "sites": []any{}}
	start["capabilities"] = []string{"history", "layers", "comparison"}
	check("LabStart", with(start, "matchedRegions", []string{"trial"}), true)
	check("LabStart", with(start, "matchedRegions", []string{"trial", "trial"}), false)
	check("LabStart", with(start, "runs", []any{info, info}), true)
	check("LabStart", with(start, "runs", []any{info, info, info}), false)
}
