package main

import (
	"encoding/csv"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const testYear = 60

var testSpecies = seasonSpecies{
	Perennial: map[c.Slug]bool{"flora.oak": true, "flora.pine": true, "flora.berry": true},
	Deciduous: map[c.Slug]bool{"flora.oak": true},
	Annual:    map[c.Slug]bool{"flora.carrot": true, "flora.wheat": true, "flora.flax": true, "flora.herb": true},
	Fungus:    map[c.Slug]bool{"flora.mushroom": true},
}

// goodSeasons is three 60-day years that meet every criterion. Each season
// is 15 days: spring 10 °C, summer 24 °C with 29 °C afternoons, autumn
// 10 °C and winter −3 °C. Per region and year it gets 30, 15, 90 and 45 mm,
// winter's all snow. Winter lies on every open bed and freezes every zone
// and the pond. Summer root zones are 2% below 200‰ and 90% in band. Ten
// deciduous plants are bare from autumn day 8 through spring day 6, every
// annual germinates on spring day 6, mushrooms fruit in autumn and the
// water stocks hold. Every day replays to its next checkpoint, and winter
// days start with snow, ice and dormant plants.
func goodSeasons() []seasonDay {
	days := make([]seasonDay, 3*testYear)
	for i := range days {
		d := &days[i]
		d.Day = int64(i)
		doy := i % testYear
		q := doy / 15
		winter := q == 3
		air := [4]float64{10, 24, 10, -3}[q]
		d.Samples, d.AfternoonSamples = 144, 36
		for r := range 4 {
			d.AirSum[r] = air * 144
			d.Afternoon[r] = air + 5
			d.RainMM[r] = [4]int64{2, 1, 6, 0}[q]
			if winter {
				d.SnowMM[r] = 3
			}
			d.Morning.Open[r], d.Morning.Soil[r] = 100, 100
			d.Noon.Open[r], d.Noon.Soil[r], d.Noon.RootMid[r] = 100, 100, 100
			if winter {
				d.Morning.Frozen[r], d.Noon.Snow[r], d.Noon.Frozen[r] = 100, 100, 100
			}
			if q == 1 {
				d.Noon.RootLow[r], d.Noon.RootMid[r], d.Noon.RootHigh[r] = 2, 90, 8
			}
		}
		d.Pools = []seasonPool{{ID: "wb_pond", Frozen: winter}}
		d.DeciduousAlive = 10
		if doy >= 38 || doy <= 6 {
			d.DeciduousBare = 10
		}
		d.Steps = 144
		if q == 2 {
			d.FruitingSteps = 5
		}
		if doy == 6 {
			d.Germinated = map[c.Slug]int{"flora.carrot": 2, "flora.wheat": 2, "flora.flax": 2, "flora.herb": 2}
		}
		if doy == 7 || doy == 38 {
			d.Flips = map[c.PlantKey]int{"pk_oak": 1}
		}
		d.Stocks = waterStocks{SoilML: 1_000_000, GroundwaterML: 2_000_000, FiniteML: 3_000_000}
		if winter {
			d.OpenSnow, d.FrozenPools, d.Dormant = 400, 1, 10
			d.Stocks.SnowML = 400_000
		}
		d.Matched = true
	}
	return days
}

func testRefs(n int, hash c.LabDigest) []c.LabVegetationCheckpointRef {
	refs := make([]c.LabVegetationCheckpointRef, n)
	for i := range refs {
		refs[i] = c.LabVegetationCheckpointRef{Tick: c.Tick(i) * 432000, EventCursor: c.EventCursor(i), Hash: hash}
	}
	return refs
}

func testCheck(days []seasonDay) seasonCheck {
	return seasonCheck{days: days, year: testYear, dayTicks: 432000, species: testSpecies, refs: testRefs(len(days)+1, "h")}
}

func passes(t *testing.T, check func() (seasonTable, seasonVerdict)) seasonTable {
	t.Helper()
	table, v := check()
	if len(v.Failures) != 0 {
		t.Fatalf("%s: %q", v.Name, v.Failures)
	}
	if len(table.rows) == 0 && table.name != "" {
		t.Fatalf("%s: no rows", table.name)
	}
	return table
}

// fails requires a failure that mentions every word of want.
func fails(t *testing.T, check func() (seasonTable, seasonVerdict), want ...string) {
	t.Helper()
	_, v := check()
	for _, f := range v.Failures {
		if !slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(f, w) }) {
			return
		}
	}
	t.Fatalf("%s: want a failure naming %q, got %q", v.Name, want, v.Failures)
}

func tableRow(table seasonTable, prefix ...string) []string {
	for _, r := range table.rows {
		if slices.Equal(r[:len(prefix)], prefix) {
			return r
		}
	}
	return nil
}

func TestSeasonCriteriaTemperature(t *testing.T) {
	table := passes(t, testCheck(goodSeasons()).temperature)
	if r := tableRow(table, "northwest", "2-3", "summer"); r == nil || r[4] != "24.00" || r[5] != "29.00" {
		t.Fatal(r)
	}
	edit := func(f func(d *seasonDay, doy int)) []seasonDay {
		days := goodSeasons()
		for i := range days {
			f(&days[i], i%testYear)
		}
		return days
	}
	fails(t, testCheck(edit(func(d *seasonDay, doy int) {
		if doy/15 == 1 {
			d.AirSum[0] = 21 * 144
		}
	})).temperature, "northwest", "summer", "mean")
	fails(t, testCheck(edit(func(d *seasonDay, doy int) {
		if doy/15 == 1 {
			d.Afternoon[2] = 27
		}
	})).temperature, "southwest", "afternoon")
	// Spring's mean in band is enough: its ramp ends are reported only.
	passes(t, testCheck(edit(func(d *seasonDay, doy int) {
		if doy < 3 {
			d.AirSum[1] = 1 * 144
		}
	})).temperature)
	// Six mild days leave year 3's winter mean in band, pooled too, but only
	// nine days below 0 °C.
	fails(t, testCheck(edit(func(d *seasonDay, doy int) {
		if d.Day >= 165 && d.Day < 171 {
			d.AirSum[3] = 1 * 144
		}
	})).temperature, "southeast", "year 3", "below 0")
	fails(t, testCheck(goodSeasons()[:179]).temperature, "run ends")
}

func TestSeasonCriteriaPrecipitation(t *testing.T) {
	table := passes(t, testCheck(goodSeasons()).precipitation)
	if r := tableRow(table, "northeast", "2-3", "autumn"); r == nil || r[3] != "180" || r[5] != "0.500" {
		t.Fatal(r)
	}
	days := goodSeasons()
	for i := 75; i < 90; i++ {
		days[i].RainMM[1] = 3
	}
	fails(t, testCheck(days).precipitation, "northeast", "summer")
	// Year 2 alone has 13% in summer, but years 2 and 3 pooled have 10.8%.
	days = goodSeasons()
	for i := 75; i < 85; i++ {
		days[i].RainMM[1] = 2
	}
	table = passes(t, testCheck(days).precipitation)
	if r := tableRow(table, "northeast", "2", "summer"); r == nil || r[5] != "0.132" || r[8] != "" {
		t.Fatal(r)
	}
	days = goodSeasons()
	for i := range days {
		if i%testYear < 15 {
			days[i].RainMM[2] = 7
		}
	}
	fails(t, testCheck(days).precipitation, "southwest", "autumn")
	days = goodSeasons()
	for i := range days {
		if i%testYear >= 45 {
			days[i].RainMM[3] = 1
		}
	}
	fails(t, testCheck(days).precipitation, "southeast", "snow")
	fails(t, testCheck(goodSeasons()[:150]).precipitation, "run ends")
}

func TestSeasonCriteriaSnow(t *testing.T) {
	passes(t, testCheck(goodSeasons()).snow)
	days := goodSeasons()
	for i := 165; i < 171; i++ {
		days[i].Noon.Snow[1] = 89
	}
	fails(t, testCheck(days).snow, "northeast", "year 3", "winter")
	days = goodSeasons()
	days[127].Noon.Snow[2] = 5
	fails(t, testCheck(days).snow, "southwest", "year 3", "spring day 7")
	days = goodSeasons()
	days[67].Noon.Open[0] = 0
	fails(t, testCheck(days).snow, "northwest", "year 2", "spring day 7")
	fails(t, testCheck(goodSeasons()[:120]).snow, "run ends")
}

func TestSeasonCriteriaIce(t *testing.T) {
	days := goodSeasons()
	// A transient pool on three winter days is not judged.
	for i := 105; i < 108; i++ {
		days[i].Pools = append(days[i].Pools, seasonPool{ID: "wb_f000001"})
	}
	table := passes(t, testCheck(days).ice)
	if r := tableRow(table, "2", "wb_f000001"); r == nil || r[2] != "3" || r[4] != "false" {
		t.Fatal(r)
	}
	if r := tableRow(table, "3", "wb_pond"); r == nil || r[2] != "15" || r[3] != "15" || r[4] != "true" || r[8] != "true" {
		t.Fatal(r)
	}
	for i := 105; i < 115; i++ {
		days[i].Pools = append(days[i].Pools, seasonPool{ID: "wb_f000002", Frozen: i >= 108})
	}
	fails(t, testCheck(days).ice, "year 2", "wb_f000002", "frozen on 7")
	days = goodSeasons()
	days[125].Pools[0].Frozen = true
	fails(t, testCheck(days).ice, "year 3", "wb_pond", "spring day 5")
	days = goodSeasons()
	for i := 165; i < 180; i++ {
		days[i].Pools = nil
	}
	fails(t, testCheck(days).ice, "year 3", "no still pool")
	fails(t, testCheck(goodSeasons()[:170]).ice, "run ends")
}

func TestSeasonCriteriaGround(t *testing.T) {
	passes(t, testCheck(goodSeasons()).ground)
	days := goodSeasons()
	for i := 105; i < 113; i++ {
		days[i].Morning.Frozen[2] = 79
	}
	fails(t, testCheck(days).ground, "southwest", "year 2", "winter")
	days = goodSeasons()
	days[127].Noon.Frozen[3] = 21
	fails(t, testCheck(days).ground, "southeast", "year 3", "spring day 7")
	fails(t, testCheck(goodSeasons()[:100]).ground, "run ends")
}

func TestSeasonCriteriaDrying(t *testing.T) {
	passes(t, testCheck(goodSeasons()).drying)
	days := goodSeasons()
	for i := range days {
		if i >= 60 && i%testYear/15 == 1 {
			days[i].Noon.RootLow[3], days[i].Noon.RootMid[3] = 5, 87
		}
	}
	fails(t, testCheck(days).drying, "southeast", "below 200")
	days = goodSeasons()
	for i := range days {
		if i >= 60 && i%testYear/15 == 1 {
			days[i].Noon.RootMid[0], days[i].Noon.RootHigh[0] = 59, 39
		}
	}
	fails(t, testCheck(days).drying, "northwest", "200–900")
	// Year 2 alone has 6% below 200‰; years 2 and 3 pooled have 4%. Year
	// 1, from the opening state, is reported only.
	days = goodSeasons()
	for i := range days {
		if i%testYear/15 == 1 && i < 120 {
			days[i].Noon.RootLow[1], days[i].Noon.RootMid[1] = 6, 86
		}
		if i < 60 && i%testYear/15 == 1 {
			days[i].Noon.RootLow[1], days[i].Noon.RootMid[1] = 50, 42
		}
	}
	table := passes(t, testCheck(days).drying)
	if r := tableRow(table, "northeast", "2"); r == nil || r[7] != "0.060" || r[8] != "false" {
		t.Fatal(r)
	}
	fails(t, testCheck(goodSeasons()[:140]).drying, "run ends")
}

func TestSeasonCriteriaWater(t *testing.T) {
	passes(t, testCheck(goodSeasons()).water)
	days := goodSeasons()
	days[3].Unbalanced = []string{"tick 1299000: world: field water residual 1 mL, 0 µL"}
	fails(t, testCheck(days).water, "balance", "residual")
	days = goodSeasons()
	days[10].Steps = 0
	fails(t, testCheck(days).water, "balance", "day 10")
	// Ten percent exactly is within ±10%; more is drift.
	days = goodSeasons()
	days[179].Stocks.GroundwaterML = 1_800_000
	passes(t, testCheck(days).water)
	days[179].Stocks.GroundwaterML = 1_799_999
	fails(t, testCheck(days).water, "groundwaterMl", "day 179", "day 119")
	// Finite water is judged on year means: pools drain and refill within
	// a year, so one day's stock swings. Day 179 20% above day 119 passes
	// when year 3's day-end stocks sum to year 2's; that row is reported.
	days = goodSeasons()
	days[179].Stocks.FiniteML, days[178].Stocks.FiniteML = 3_600_000, 2_400_000
	table := passes(t, testCheck(days).water)
	if r := tableRow(table, "finiteMl"); r == nil || r[1] != "3000000" || r[2] != "3000000" || r[4] != "true" || r[5] != "true" {
		t.Fatalf("finite water row %q", r)
	}
	if r := tableRow(table, "finiteMlEndOfYear"); r == nil || r[1] != "3600000" || r[2] != "3000000" || r[4] != "false" || r[5] != "" {
		t.Fatalf("end-of-year finite water row %q", r)
	}
	// Ten percent exactly on the year means is within ±10%; more is drift,
	// even with days 119 and 179 equal.
	days = goodSeasons()
	for d := 120; d < 179; d++ {
		days[d].Stocks.FiniteML = 3_300_000
	}
	days[179].Stocks.FiniteML = 3_000_000
	days[120].Stocks.FiniteML += 300_000
	passes(t, testCheck(days).water)
	days[121].Stocks.FiniteML++
	fails(t, testCheck(days).water, "finiteMl", "year 3", "year 2")
	// Snow left at the end of summer is drift, in either judged year.
	for _, day := range []int{89, 149} {
		days = goodSeasons()
		days[day].Stocks.SnowML = 1
		fails(t, testCheck(days).water, "snowMl", "end of summer", "day "+strconv.Itoa(day))
	}
	// The end-of-winter snowpack follows the winter's snowfall: it is
	// reported, not judged.
	days = goodSeasons()
	days[179].Stocks.SnowML = 520_000
	table = passes(t, testCheck(days).water)
	if r := tableRow(table, "snowMlEndOfWinter"); r == nil || r[1] != "520000" || r[2] != "400000" || r[4] != "false" || r[5] != "" {
		t.Fatalf("end-of-winter snow row %q", r)
	}
	if r := tableRow(table, "snowMlEndOfSummer"); r == nil || r[1] != "0" || r[2] != "0" || r[4] != "true" || r[5] != "true" {
		t.Fatalf("end-of-summer snow row %q", r)
	}
	fails(t, testCheck(goodSeasons()[:179]).water, "run ends")
}

func TestSeasonCriteriaPlants(t *testing.T) {
	death := func(day int64, species c.Slug, cause c.Slug, stage c.GrowthStage, dormant bool) plantDeath {
		return plantDeath{Tick: c.Tick(day*432000 + 3000), Owner: "pk_x", Species: species, Cause: cause, Known: true, Stage: stage, Dormant: dormant, Limit: "shade"}
	}
	add := func(days []seasonDay, d plantDeath) []seasonDay {
		day := int64(d.Tick-1) / 432000
		days[day].Deaths = append(days[day].Deaths, d)
		return days
	}
	// Reported only: an awake perennial sprout starved in spring, annual
	// and mushroom cold deaths, a heat death.
	days := goodSeasons()
	days = add(days, death(70, "flora.berry", "starvation", "sprout", false))
	days = add(days, death(100, "flora.carrot", "cold", "young", false))
	days = add(days, death(160, "flora.mushroom", "cold", "fruiting", false))
	days = add(days, death(80, "flora.pine", "heat", "young", false))
	table := passes(t, testCheck(days).plants)
	if r := tableRow(table, "awake perennial sprouts starved outside winter", "2"); r == nil || r[3] != "1" || !strings.Contains(r[4], "shade") || r[5] != "false" {
		t.Fatal(r)
	}
	if r := tableRow(table, "most bare/leafed flips of one deciduous plant", "3"); r == nil || r[3] != "2" || r[5] != "false" {
		t.Fatal(r)
	}
	for _, tc := range []struct {
		name string
		d    plantDeath
		want string
	}{
		{"cold", death(50, "flora.pine", "cold", "young", true), "perennial cold deaths"},
		{"dormant", death(130, "flora.berry", "starvation", "sprout", true), "while dormant"},
		{"winter", death(50, "flora.carrot", "starvation", "young", false), "winter day"},
		{"grown", death(80, "flora.oak", "starvation", "young", false), "past the sprout stage"},
	} {
		t.Run(tc.name, func(t *testing.T) { fails(t, testCheck(add(goodSeasons(), tc.d)).plants, tc.want) })
	}
	days = goodSeasons()
	days[104].DeciduousBare = 9
	fails(t, testCheck(days).plants, "bare", "year 2", "9 of 10")
	days = goodSeasons()
	days[142].DeciduousBare = 1
	fails(t, testCheck(days).plants, "leafed", "year 3")
	days = goodSeasons()
	days[44+60].DeciduousAlive, days[44+60].DeciduousBare = 0, 0
	fails(t, testCheck(days).plants, "bare", "year 2", "no deciduous")
	days = goodSeasons()
	days[12].EvergreenBare = 1
	fails(t, testCheck(days).plants, "evergreen", "year 1")
	days = goodSeasons()
	delete(days[126].Germinated, "flora.herb")
	fails(t, testCheck(days).plants, "flora.herb", "year 3")
	days = goodSeasons()
	for i := 60; i < 120; i++ {
		days[i].FruitingSteps = 0
	}
	fails(t, testCheck(days).plants, "fruiting", "year 2")
	fails(t, testCheck(goodSeasons()[:179]).plants, "run ends")
}

func TestSeasonCriteriaRepeat(t *testing.T) {
	k := testCheck(goodSeasons())
	k.twin = testRefs(181, "h")
	table := passes(t, k.repeat)
	if r := table.rows[50]; r[0] != "21600000" || r[3] != "true" || r[7] != "true" || r[9] != "true" {
		t.Fatal(r)
	}
	if r := table.rows[180]; r[3] != "" || r[9] != "true" {
		t.Fatal(r)
	}
	passes(t, k.restart)
	if got := k.restartDays(); len(got) != 45 || got[0] != 45 {
		t.Fatal(got)
	}
	days := goodSeasons()
	days[30].Matched = false
	fails(t, testCheck(days).repeat, "day 30")
	k.twin = testRefs(181, "h")
	k.twin[100].Hash = "other"
	fails(t, k.repeat, "tick 43200000")
	k.twin = k.twin[:180]
	fails(t, k.repeat, "180 checkpoints")
	// A winter day starting with snow and ice but no dormant plant is no
	// restart, nor is one whose replay diverged.
	days = goodSeasons()
	for i := range days {
		days[i].Dormant = 0
	}
	days[50].Dormant = 3
	days[50].Matched = false
	fails(t, testCheck(days).restart, "no winter day")
}

// recordSeasons records a two-day seasons run under dir/name/single.
func recordSeasons(t *testing.T, dir, name string) string {
	t.Helper()
	out := filepath.Join(dir, name)
	if err := os.Mkdir(out, 0755); err != nil {
		t.Fatal(err)
	}
	a, err := prepareVegetation("seasons", "single", 20261207, 2*gardenDay, 3000)
	if err != nil {
		t.Fatal(err)
	}
	a.dir = filepath.Join(out, "single")
	if err = a.record(); err != nil {
		t.Fatal(err)
	}
	return out
}

// A two-day run is too short to judge a season, so every criterion but the
// repeat fails, yet both day replays reach their next checkpoints and the
// second run's checkpoints equal the first's. The day replays measure what
// one continuous run measures.
func TestVerifySeasonsShortRun(t *testing.T) {
	dir := t.TempDir()
	a, b := recordSeasons(t, dir, "a"), recordSeasons(t, dir, "b")
	err := verifySeasons(a, b)
	if err == nil || strings.Contains(err.Error(), "repeat:") || !strings.Contains(err.Error(), "restart:") || !strings.Contains(err.Error(), "temperature:") {
		t.Fatal(err)
	}
	out := filepath.Join(a, "single", "seasons-verify")
	for _, name := range []string{"temperature", "precipitation", "snow", "ice", "ground", "drying", "water", "plants", "repeat"} {
		if _, err := os.Stat(filepath.Join(out, name+".csv")); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(filepath.Join(out, "repeat.csv"))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(f).ReadAll()
	f.Close()
	if err != nil || len(rows) != 4 || rows[1][3] != "true" || rows[2][3] != "true" || rows[3][3] != "" {
		t.Fatal(rows, err)
	}
	for _, r := range rows[1:] {
		if r[8] == "" || r[8] != r[2] || r[9] != "true" {
			t.Fatal(r)
		}
	}
	var summary struct {
		Passed   bool `json:"passed"`
		Criteria []struct {
			Name   string `json:"name"`
			Passed bool   `json:"passed"`
		} `json:"criteria"`
	}
	if err := json.Unmarshal(evidence(t, out, "summary.json"), &summary); err != nil || summary.Passed || len(summary.Criteria) != 10 {
		t.Fatal(summary, err)
	}
	for _, cr := range summary.Criteria {
		if cr.Passed != (cr.Name == "repeat") {
			t.Fatal(summary.Criteria)
		}
	}
	if err := verifySeasons(a, ""); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatal("overwrote a verification", err)
	}
	if err := verifySeasons(b, b); err == nil || !strings.Contains(err.Error(), "same recording") {
		t.Fatal("repeated a recording against itself", err)
	}
	if _, err := os.Stat(filepath.Join(b, "single", "seasons-verify")); !os.IsNotExist(err) {
		t.Fatal(err)
	}

	run, refs, err := openSeasonsRun(a)
	if err != nil {
		t.Fatal(err)
	}
	open, err := seasonsOpenLand(run.data)
	if err != nil {
		t.Fatal(err)
	}
	days, err := replaySeasons(run, refs, open, io.Discard)
	if err != nil || len(days) != 2 || !days[0].Matched || !days[1].Matched {
		t.Fatal(err, len(days))
	}
	probe, err := newSeasonProbe(run, open)
	if err != nil {
		t.Fatal(err)
	}
	in := run.in
	in.Checkpoints, in.OnLineage = nil, nil
	end := refs[2].Tick
	if _, err := runtime.RunLabWithInputs(run.data, end, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		if s.Tick%run.cadence != 0 {
			return nil
		}
		return probe.visit(s, s.Tick == 0, s.Tick == end)
	}); err != nil {
		t.Fatal(err)
	}
	whole := probe.days()
	for i := range days {
		days[i].Matched = false
	}
	if !reflect.DeepEqual(days, whole) {
		t.Fatalf("day replays\n%+v\ncontinuous run\n%+v", days, whole)
	}
	if d := days[0]; d.Samples != 144 || d.Steps != 145 || days[1].Steps != 144 || d.Noon.Open[0] == 0 || d.DeciduousAlive == 0 || len(d.Pools) == 0 {
		t.Fatalf("%+v", d)
	}
}

// verify-seasons restores only authenticated checkpoints and requires every
// day's replay to reach the next one.
func TestVerifySeasonsRejectsTamperedCheckpoint(t *testing.T) {
	dir := recordSeasons(t, t.TempDir(), "run")
	path := filepath.Join(dir, "single")
	report := evidence(t, path, "report.json")
	save := func(file string, raw []byte) {
		if err := os.WriteFile(filepath.Join(path, file), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	day1, day2 := checkpointName(gardenDay), checkpointName(2*gardenDay)
	edit := func(f func(ix *c.LabCheckpointIndex)) {
		r, err := c.Decode[c.LabReport](report)
		if err != nil {
			t.Fatal(err)
		}
		f(&r.Vegetation.CheckpointIndex)
		raw, err := c.Encode(r)
		if err != nil {
			t.Fatal(err)
		}
		save("report.json", raw)
	}
	for _, tc := range []struct {
		name, want string
		tamper     func()
	}{
		{"corrupt file", "digest", func() {
			raw := evidence(t, path, day1)
			raw[len(raw)/2] ^= 1
			save(day1, raw)
		}},
		{"another day's checkpoint", "checkpoint", func() {
			raw := evidence(t, path, day2)
			save(day1, raw)
			edit(func(ix *c.LabCheckpointIndex) { ix.Checkpoints[1].FileDigest = digest(raw) })
		}},
		{"end hash", "day 1 does not replay to the checkpoint at tick 864000: checkpoint state mismatch", func() {
			edit(func(ix *c.LabCheckpointIndex) { ix.Checkpoints[2].Hash = ix.Checkpoints[1].Hash })
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer save("report.json", report)
			defer save(day1, evidence(t, path, day1))
			defer os.RemoveAll(filepath.Join(path, "seasons-verify"))
			tc.tamper()
			if err := verifySeasons(dir, ""); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
