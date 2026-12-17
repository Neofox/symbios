package main

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

// Cleanup pass C: what verify-seasons must refuse, count and say.

func TestSeasonProbeLossNeedsItsOwnerAndSpecies(t *testing.T) {
	p := &seasonProbe{prev: map[c.PlantKey]seasonPlant{"pk_a": {ID: "pk_a", Stage: "young", Dormant: true, Limit: "shade"}}}
	owner, species := c.PlantKey("pk_a"), c.Slug("flora.pine")
	d := &seasonDay{}
	if err := p.recordLoss(d, 3000, c.LabVegetationTransfer{OwnerID: &owner, Species: &species, Cause: "cold"}); err != nil {
		t.Fatal(err)
	}
	if len(d.Deaths) != 1 || !d.Deaths[0].Known || !d.Deaths[0].Dormant || d.Deaths[0].Limit != "shade" {
		t.Fatalf("%+v", d.Deaths)
	}
	for name, v := range map[string]c.LabVegetationTransfer{
		"no owner":   {Species: &species, Cause: "starvation"},
		"no species": {OwnerID: &owner, Cause: "starvation"},
	} {
		d := &seasonDay{}
		if err := p.recordLoss(d, 3000, v); err == nil || !strings.Contains(err.Error(), "owner") || len(d.Deaths) != 0 {
			t.Fatalf("%s: err %v, deaths %+v", name, err, d.Deaths)
		}
	}
}

func TestSeasonCriteriaWaterCountsDaysWithoutASoilStep(t *testing.T) {
	days := goodSeasons()
	days[10].Steps = 0
	table, v := testCheck(days).water()
	if len(v.Failures) == 0 {
		t.Fatal("a day with no soil step passed")
	}
	if r := tableRow(table, "balance"); r == nil || r[5] != "false" || !strings.Contains(r[3], "no soil step") {
		t.Fatalf("balance row %q", r)
	}
	if r := tableRow(mustPass(t, testCheck(goodSeasons()).water), "balance"); r == nil || r[5] != "true" {
		t.Fatalf("balance row %q", r)
	}
}

func mustPass(t *testing.T, check func() (seasonTable, seasonVerdict)) seasonTable {
	t.Helper()
	return passes(t, check)
}

func TestSeasonsRefuseARunLongerThanTheJudgedSpan(t *testing.T) {
	if err := judgedSpanError(180, testYear); err != nil {
		t.Fatal(err)
	}
	if err := judgedSpanError(2, testYear); err != nil {
		t.Fatal("a short run is judged short, not refused:", err)
	}
	if err := judgedSpanError(181, testYear); err == nil || !strings.Contains(err.Error(), "180") {
		t.Fatal(err)
	}
	if err := judgedSpanError(4*testYear, testYear); err == nil {
		t.Fatal("a fourth year went unjudged")
	}
}

func TestSeasonsNeedQuartersOfEightDays(t *testing.T) {
	k := seasonCheck{days: make([]seasonDay, 3*28), year: 28, dayTicks: 432000, species: testSpecies}
	for name, check := range map[string]func() (seasonTable, seasonVerdict){"temperature": k.temperature, "snow": k.snow, "plants": k.plants} {
		_, v := check()
		if len(v.Failures) != 1 || !strings.Contains(v.Failures[0], "season of 7 days") {
			t.Fatalf("%s: %q", name, v.Failures)
		}
	}
	if err := checkSeasonLength(28); err == nil || !strings.Contains(err.Error(), "32") {
		t.Fatal(err)
	}
	if err := checkSeasonLength(32); err != nil {
		t.Fatal(err)
	}
}

func TestSeasonCriteriaRepeatSaysWhyADayDiverged(t *testing.T) {
	days := goodSeasons()
	days[30].Matched = false
	days[30].Mismatch = "checkpoint state mismatch"
	fails(t, testCheck(days).repeat, "day 30", "checkpoint state mismatch")
}

func TestRequireOtherRecordingKeepsItsCauses(t *testing.T) {
	dir := t.TempDir()
	if err := requireOtherRecording(dir, dir); err == nil || !strings.Contains(err.Error(), "same recording") {
		t.Fatal(err)
	}
	err := requireOtherRecording(dir, filepath.Join(dir, "missing"))
	if err == nil || strings.Contains(err.Error(), "same recording") || !os.IsNotExist(err) && !strings.Contains(err.Error(), "no such file") {
		t.Fatalf("a missing recording was reported as %v", err)
	}
	if err := requireOtherRecording(dir, t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

func TestOrderedProgressPrintsDaysInOrder(t *testing.T) {
	var out bytes.Buffer
	p := newOrderedProgress(&out, 4)
	for _, i := range []int{2, 0, 3, 1} {
		if err := p.done(i, "day "+string(rune('0'+i))+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	if got := out.String(); got != "day 0\nday 1\nday 2\nday 3\n" {
		t.Fatalf("%q", got)
	}
}

func TestWriteSeasonsLeavesNothingOnAFailure(t *testing.T) {
	dir := t.TempDir()
	run, err := prepareVegetation("seasons", "single", 20261207, 2*gardenDay, 3000)
	if err != nil {
		t.Fatal(err)
	}
	k := testCheck(goodSeasons())
	out := filepath.Join(dir, "seasons-verify")
	bad := []seasonTable{{name: "ok", header: []string{"a"}, rows: [][]string{{"1"}}}, {name: "no/such/dir", header: []string{"a"}}}
	if err := writeSeasons(out, run, k, bad, nil, ""); err == nil {
		t.Fatal("wrote a table into a missing directory")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("a failed write left %v (%v)", entries, err)
	}
	if err := writeSeasons(out, run, k, bad[:1], nil, filepath.Join(dir, "elsewhere", "run-b")); err != nil {
		t.Fatal(err)
	}
	var summary struct {
		Repeat string `json:"repeat"`
	}
	if err := json.Unmarshal(evidence(t, out, "summary.json"), &summary); err != nil || summary.Repeat != "run-b" {
		t.Fatalf("summary repeat %q (%v): the second recording's path leaked", summary.Repeat, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("%v", entries)
	}
}

func TestSeasonCriteriaPrecipitationTellsTheAutumnRulesApart(t *testing.T) {
	// year sets northwest's rain for each season of every year, all on its first day.
	year := func(spring, summer, autumn, snow int64) []seasonDay {
		days := goodSeasons()
		for i := range days {
			d := &days[i]
			d.RainMM[0], d.SnowMM[0] = 0, 0
			switch n := i % testYear; n {
			case 0:
				d.RainMM[0] = spring
			case 15:
				d.RainMM[0] = summer
			case 30:
				d.RainMM[0] = autumn
			case 45:
				d.SnowMM[0] = snow
			}
		}
		return days
	}
	// Autumn holds exactly 40% and is the wettest: passes.
	passes(t, testCheck(year(80, 10, 100, 60)).precipitation)
	// Autumn is the wettest but holds 39.1%: only the share fails.
	_, v := testCheck(year(80, 10, 100, 66)).precipitation()
	if len(v.Failures) != 1 || !strings.Contains(v.Failures[0], "autumn has 39") || !strings.Contains(v.Failures[0], "at least 40%") || strings.Contains(v.Failures[0], "wettest") {
		t.Fatalf("%q", v.Failures)
	}
	// Autumn holds 44.8% but spring is wetter: only "the wettest" fails.
	_, v = testCheck(year(91, 5, 90, 15)).precipitation()
	if len(v.Failures) != 1 || !strings.Contains(v.Failures[0], "wettest") || strings.Contains(v.Failures[0], "at least 40%") {
		t.Fatalf("%q", v.Failures)
	}
	// A tie with spring is not the wettest.
	_, v = testCheck(year(90, 5, 90, 15)).precipitation()
	if len(v.Failures) != 1 || !strings.Contains(v.Failures[0], "wettest") {
		t.Fatalf("%q", v.Failures)
	}
}

func TestSeasonCriteriaTemperatureBandsFailOneSeasonAtATime(t *testing.T) {
	for _, tc := range []struct {
		season string
		q      int
		air    float64
	}{{"spring", 0, 20}, {"autumn", 2, 2}, {"winter", 3, 0}} {
		t.Run(tc.season, func(t *testing.T) {
			days := goodSeasons()
			for i := range days {
				if i%testYear/15 == tc.q {
					days[i].AirSum[0] = tc.air * 144
					days[i].Afternoon[0] = tc.air + 5
				}
			}
			_, v := testCheck(days).temperature()
			if len(v.Failures) == 0 {
				t.Fatal("passed")
			}
			for _, f := range v.Failures {
				if strings.Contains(f, "northwest") && strings.Contains(f, tc.season+" mean") {
					return
				}
			}
			t.Fatalf("no failure names the %s band: %q", tc.season, v.Failures)
		})
	}
}

func TestSeasonCriteriaNeedSamplesAndPrecipitationAndSoil(t *testing.T) {
	days := goodSeasons()
	days[100].Samples = 0
	fails(t, testCheck(days).temperature, "day 100", "no weather samples")
	days = goodSeasons()
	days[100].AfternoonSamples = 0
	fails(t, testCheck(days).temperature, "day 100", "no weather samples")

	days = goodSeasons()
	for i := range days {
		days[i].RainMM[2], days[i].SnowMM[2] = 0, 0
	}
	fails(t, testCheck(days).precipitation, "southwest", "no precipitation")

	days = goodSeasons()
	for _, y := range []int{2, 3} {
		days[(y-1)*testYear+7].Noon.Soil[0], days[(y-1)*testYear+7].Noon.Frozen[0] = 0, 0
	}
	fails(t, testCheck(days).ground, "northwest", "spring day 7", "0 of 0")
	days = goodSeasons()
	for i := range days {
		days[i].Morning.Soil[1], days[i].Morning.Frozen[1] = 0, 0
	}
	fails(t, testCheck(days).ground, "northeast", "mornings")
}

func TestSeasonCriteriaGerminationWindowEndsOnSpringDay14(t *testing.T) {
	at := func(doy int) []seasonDay {
		days := goodSeasons()
		for i := range days {
			days[i].Germinated = nil
		}
		for _, y := range []int{1, 2} {
			days[y*testYear+doy].Germinated = map[c.Slug]int{"flora.carrot": 1, "flora.wheat": 1, "flora.flax": 1, "flora.herb": 1}
		}
		days[doy].Germinated = days[testYear+doy].Germinated
		return days
	}
	passes(t, testCheck(at(14)).plants)
	fails(t, testCheck(at(15)).plants, "did not germinate on spring days 0–14")
	passes(t, testCheck(at(0)).plants)
}

func TestSeasonCriteriaUngatedPerennialDeathsPass(t *testing.T) {
	die := func(day int64, species, cause c.Slug, stage c.GrowthStage, limit c.Slug) plantDeath {
		return plantDeath{Tick: c.Tick(day*432000 + 3000), Owner: "pk_x", Species: species, Cause: cause, Known: true, Stage: stage, Limit: limit}
	}
	days := goodSeasons()
	for _, d := range []plantDeath{
		die(70, "flora.berry", "starvation", "sprout", "shade"),
		die(80, "flora.pine", "starvation", "sprout", "drought"),
		die(130, "flora.oak", "starvation", "seed", "shade"),
	} {
		day := int64(d.Tick-1) / 432000
		days[day].Deaths = append(days[day].Deaths, d)
	}
	table := passes(t, testCheck(days).plants)
	if r := tableRow(table, "awake perennial sprouts starved outside winter", "2"); r == nil || r[3] != "2" || r[5] != "false" || !strings.Contains(r[4], "drought") {
		t.Fatalf("%q", r)
	}
	if r := tableRow(table, "awake perennial sprouts starved outside winter", "3"); r == nil || r[3] != "1" {
		t.Fatalf("%q", r)
	}
}
