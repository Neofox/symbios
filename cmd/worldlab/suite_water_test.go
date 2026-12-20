package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

func TestW7WaterMatrix(t *testing.T) {
	rows := waterChecks()
	cases := []string{}
	for _, r := range rows {
		if !slices.Contains(cases, r.key.CaseID) && r.key.Family == "hydrology" {
			cases = append(cases, r.key.CaseID)
		}
	}
	if !slices.Equal(cases, []string{"pulse", "flood", "wetland", "heat", "materials", "cover", "irrigation", "sites", "building", "seams", "island", "basins"}) ||
		rows[0].ticks != 51840000 || len(rows) != 20 {
		t.Fatal(cases)
	}
	var k weatherCheck
	r := c.LabSuiteRow{DurationTicks: seasonalTicks}
	k.judge(&r)
	if len(r.Failures) == 0 {
		t.Fatal("empty weather passed")
	}
}
func TestW7WaterSampling(t *testing.T) {
	k := c.LabRunKey{Family: "hydrology", CaseID: "irrigation", Arm: "treatment"}
	p, err := buildRun(k)
	if err != nil {
		t.Fatal(err)
	}
	var a *trial
	p.trial = &a
	index, err := recordRun(p, t.TempDir()+"/primary")
	if err != nil {
		t.Fatal(err)
	}
	if err = checkSampling(p, a, index, t.TempDir()+"/repeat"); err != nil {
		t.Fatal(err)
	}
}

func TestW7WaterStormCheckpoint(t *testing.T) {
	p, err := buildRun(waterChecks()[0].key)
	if err != nil {
		t.Fatal(err)
	}
	in, err := freezeRun(&p)
	if err != nil {
		t.Fatal(err)
	}
	a := newPass(p, &in, nil)
	if tick := in.CheckpointTicks[a.restore]; tick != 54000 {
		t.Fatalf("expected storm restart, got %d", tick)
	}
	var k weatherCheck
	_, err = runtime.RunLabWithInputs(p.data, 54250, p.now, p.in, k.observe)
	if err != nil {
		t.Fatal(err)
	}
	if !k.storm {
		t.Fatal("checkpoint must coincide with active rain and credited water")
	}
}

func TestW7WaterMatchedCover(t *testing.T) {
	s := suiteRunner{root: t.TempDir(), log: io.Discard}
	for _, v := range waterChecks() {
		if v.key.CaseID == "cover" {
			s.result.Rows = append(s.result.Rows, c.LabSuiteRow{Key: v.key, Directory: v.dir, DurationTicks: v.ticks, Judgment: "unjudged"})
		}
	}
	var prior controlTrial
	for i := range s.result.Rows {
		r := &s.result.Rows[i]
		if err := os.MkdirAll(filepath.Dir(s.path(r)), 0700); err != nil {
			t.Fatal(err)
		}
		index, err := s.water(r, &prior)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.finish(r, index, nil); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			// Simulate a bad control that only the paired check can see.
			delete(prior.trial.samples[18000].Sites, "deck")
		}
	}
	r := s.result.Rows[0]
	if r.Judgment != "failed" || len(r.Failures) != 1 || r.Failures[0].Rule != "deck" {
		t.Fatal(r)
	}
}

func TestW7WaterRegionalYears(t *testing.T) {
	k := weatherCheck{storm: true}
	for y := range k.seasons {
		k.admitted[y] = true
		for i := range k.seasons[y] {
			k.clouds[y][i], k.rain[y][i] = true, true
			for season := range k.seasons[y][i] {
				k.seasons[y][i][season] = climateWindow{n: 2160, sun: 800, temp: 50}
			}
			k.seasons[y][i][1] = climateWindow{n: 2160, sun: 1200, temp: 100}
		}
	}
	var r c.LabSuiteRow
	k.judge(&r)
	if len(r.Failures) > 0 {
		t.Fatal(r.Failures)
	}
	for _, change := range []func(*weatherCheck){
		func(v *weatherCheck) { v.seasons[1][3][2].n-- },
		func(v *weatherCheck) { v.seasons[1][3][1] = v.seasons[1][3][3] },
		func(v *weatherCheck) { v.clouds[1][3] = false },
		func(v *weatherCheck) { v.rain[1][3] = false },
		func(v *weatherCheck) { v.admitted[1] = false },
	} {
		var x c.LabSuiteRow
		v := k
		change(&v)
		v.judge(&x)
		if len(x.Failures) == 0 || x.Failures[0].Tick != 51840000 {
			t.Fatal(x)
		}
	}
}
