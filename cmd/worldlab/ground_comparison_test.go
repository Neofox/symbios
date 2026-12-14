package main

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW5GroundComparison(t *testing.T) {
	// A partial pilot must exercise all arms and both passes, but cannot
	// report a three-year forest verdict.
	dir := t.TempDir() + "/trial"
	var log bytes.Buffer
	err := runGeology([]string{"-case", "ecology", "-seed", "20261207", "-out", dir, "-ticks", "3000"}, &log)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(log.Bytes(), []byte("repeat=exact")) != 6 || bytes.Count(log.Bytes(), []byte("forest=partial")) != 6 {
		t.Fatalf("incomplete pilot: %s", log.String())
	}
	read := func(arm, file string) []byte {
		raw, err := os.ReadFile(filepath.Join(dir, arm, file))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	// Check primary records against independent, freshly simulated reports.
	var weather, rng string
	for _, arm := range []string{"original", "layered", "peat-control", "peat-dig", "gravel-control", "gravel-dig"} {
		first, err := c.Decode[c.LabReport](read(arm, "report.json"))
		if err != nil {
			t.Fatal(err)
		}
		second, err := c.Decode[c.LabReport](read(arm, "repeat.json"))
		if err != nil {
			t.Fatal(err)
		}
		first.TicksPerSecond, second.TicksPerSecond = 0, 0
		if first.FinalHash == "" || first.Vegetation.EventDigest == "" || !reflect.DeepEqual(first, second) {
			t.Fatalf("different histories for %s", arm)
		}
		rows, err := csv.NewReader(bytes.NewReader(read(arm, "fields.csv"))).ReadAll()
		if err != nil || len(rows) != 3 {
			t.Fatalf("%s: %v", arm, err)
		}
		if weather == "" {
			weather = rows[2][11]
		}
		want := "200000"
		if arm == "peat-dig" {
			want = "45000"
		} else if arm == "gravel-dig" {
			want = "5000"
		}
		if rows[2][11] != weather || rows[1][1] != "50" || rows[2][6] != want || rows[2][8] != "200000" {
			t.Errorf("%s: %v", arm, rows)
		}
	}
	for _, line := range strings.Split(log.String(), "\n") {
		if strings.HasPrefix(line, "verified=") {
			got := strings.Fields(line)[1]
			if rng == "" {
				rng = got
			}
			if got != rng {
				t.Fatal("vegetation random streams differ")
			}
		}
	}
	if len(rng) != 68 {
		t.Fatal("missing opening RNG digest")
	}
	if !bytes.Equal(read("original", "fields.csv"), read("layered", "fields.csv")) {
		t.Fatal("buried layers changed exposed fields")
	}
	if !slices.Contains(strings.Fields(log.String()), "downstreamMoistureSum=499") {
		t.Fatalf("no downstream field reading")
	}

}

// Reject a second change even if it occurred before the first tick. Each
// mutation below changes a real input to the paired experiment.
func TestW5GroundComparisonInputs(t *testing.T) {
	plans, err := groundPlans(20261207, 3000)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkGround(plans, 20261207); err != nil {
		t.Fatal(err)
	}
	r := plans[5]
	f := &r.data.Manifest.Vegetation.Founders[0]
	sp := &r.data.Manifest.Vegetation.Species[0]
	for _, tc := range []struct {
		name   string
		target *int64
	}{
		{"founder", &f.Support.X},
		{"climate", &r.data.Manifest.Climate.YearLengthDays},
		{"cut", &r.in.Commands[0].Command.Action.DigParams.Cell.Z},
		{"drainage", &r.data.Manifest.Soil.Profiles[0].DrainageMmPerHour},
		{"flood threshold", &sp.FloodDepthMm},
		{"mask", &r.report.Vegetation.Inputs.Regions[0].Supports[0].Z},
		{"law", &r.report.Schedule[2].Version},
	} {
		t.Run(tc.name, func(t *testing.T) {
			*tc.target++
			defer func() { *tc.target-- }()
			if checkGround(plans, 20261207) == nil {
				t.Fatal("accepted changed input")
			}
		})
	}
}
