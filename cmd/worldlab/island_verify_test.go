package main

import (
	"encoding/csv"
	"encoding/json/v2"
	"io"
	"maps"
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

// The island gate's criteria on synthetic recordings. goodIsland is three
// 60-day years that meet every criterion: goodSeasons' climate, every
// species alive with seeds at every closing sample, each annual and the
// mushroom germinating on spring day 3 at two supports 40 m apart, every
// species fruiting in summer, one bed of 1,000 flooded at noon each day,
// and steady stocks and pond.

const islandTestCounted = 1000

var islandTestSpecies = slices.Sorted(maps.Keys(func() map[c.Slug]bool {
	all := map[c.Slug]bool{}
	for _, group := range []map[c.Slug]bool{testSpecies.Perennial, testSpecies.Annual, testSpecies.Fungus} {
		maps.Copy(all, group)
	}
	return all
}()))

func goodIslandSample() islandSample {
	x := islandSample{Living: map[c.Slug]int64{}, Seeds: map[c.Slug]int64{}, Adults: map[c.Slug]int64{}, Levels: map[c.WaterBodyID]int64{"wb_pond": 4000}}
	for _, sp := range islandTestSpecies {
		x.Living[sp], x.Seeds[sp] = 10, 5
		if testSpecies.Perennial[sp] {
			x.Adults[sp] = 10
		}
	}
	for r := range 4 {
		x.Ground[r], x.Soil[r], x.Nutrients[r] = 1_000_000_000, 500_000_000, 2_000_000
	}
	return x
}

func goodIslandDays() []islandDay {
	days := make([]islandDay, 3*testYear)
	for i := range days {
		d := &days[i]
		d.Day = int64(i)
		d.Sampled = [4]bool{i > 0, true, true, true}
		d.Floods[2] = []int32{7}
		doy := i % testYear
		if doy == 3 {
			for _, sp := range islandTestSpecies {
				if testSpecies.Annual[sp] || testSpecies.Fungus[sp] {
					d.Germinations = append(d.Germinations,
						islandGermination{Tick: c.Tick(i*432000 + 3000), Species: sp, Support: bed(10, 4, 10)},
						islandGermination{Tick: c.Tick(i*432000 + 6000), Species: sp, Support: bed(10, 4, 90)})
				}
			}
		}
		if doy == 20 {
			d.Fruiting = map[c.Slug]int{}
			for _, sp := range islandTestSpecies {
				d.Fruiting[sp] = 4
			}
		}
		d.End, d.Closed = goodIslandSample(), true
	}
	return days
}

func goodIsland() islandCheck {
	return islandCheck{seasons: goodSeasons(), days: goodIslandDays(), opening: goodIslandSample(), year: testYear, dayTicks: 432000, start: 108000,
		groups: testSpecies, all: islandTestSpecies, bodies: []c.WaterBodyID{"wb_pond"}, beds: make([]world.Cell, islandTestCounted), blockMeters: 0.5,
		refs: testRefs(3*testYear+1, "h")}
}

func TestIslandCriteriaPassOnAGoodRecording(t *testing.T) {
	k := goodIsland()
	for _, check := range []func() (seasonTable, seasonVerdict){k.build, k.climate, k.species, k.spring, k.winter, k.flooding, k.stocks, k.repeat} {
		passes(t, check)
	}
	tables, verdicts, reported := k.verdicts()
	var names []string
	for _, v := range verdicts {
		names = append(names, v.Name)
		if !v.Passed || v.Failures == nil {
			t.Fatal(v)
		}
	}
	if want := []string{"build", "climate", "species", "spring", "winter", "flooding", "stocks", "repeat"}; !slices.Equal(names, want) {
		t.Fatal(names)
	}
	var files []string
	for _, table := range tables {
		files = append(files, table.name)
	}
	if want := []string{"climate", "species", "spring", "winter", "flooding", "stocks", "repeat"}; !slices.Equal(files, want) {
		t.Fatal(files)
	}
	if len(reported) != 4 || reported[0].Name != "snow" || !reported[0].Passed {
		t.Fatal(reported)
	}
}

func TestIslandCriteriaBuild(t *testing.T) {
	k := goodIsland()
	k.traps = trapReport{Columns: [][2]int{{3, 4}, {5, 6}}}
	fails(t, k.build, "2 trapped columns")
	k.traps = trapReport{Pools: []poolTrap{{Body: "wb_pond", OutletY: 5, BankY: 5}}}
	fails(t, k.build, "wb_pond")
	k.traps = trapReport{NoSea: true}
	fails(t, k.build, "no sea")
}

// Temperature and precipitation gate per region; snow, ice, frozen ground
// and summer drying are reported.
func TestIslandCriteriaClimate(t *testing.T) {
	k := goodIsland()
	table := passes(t, k.climate)
	if table.header[0] != "criterion" || table.header[1] != "role" {
		t.Fatal(table.header)
	}
	roles := map[string]string{}
	for _, r := range table.rows {
		roles[r[0]] = r[1]
	}
	if want := map[string]string{"temperature": "gated", "precipitation": "gated", "snow": "reported", "ice": "reported", "ground": "reported", "drying": "reported"}; !maps.Equal(roles, want) {
		t.Fatal(roles)
	}
	k = goodIsland()
	for i := range k.seasons {
		if i%testYear >= 45 {
			for r := range 4 {
				k.seasons[i].AirSum[r] = 1 * 144
			}
		}
	}
	fails(t, k.climate, "temperature", "winter")
	// A winter without snow fails the reported snow check only.
	k = goodIsland()
	for i := range k.seasons {
		k.seasons[i].Noon.Snow = [4]int{}
	}
	passes(t, k.climate)
	_, _, reported := k.verdicts()
	if reported[0].Name != "snow" || reported[0].Passed {
		t.Fatal(reported)
	}
	fails(t, goodIslandShort().climate, "run ends")
}

func goodIslandShort() islandCheck {
	k := goodIsland()
	k.seasons, k.days = k.seasons[:179], k.days[:179]
	return k
}

func TestIslandCriteriaSpecies(t *testing.T) {
	k := goodIsland()
	table := passes(t, k.species)
	if r := tableRow(table, "daily sample", "flora.carrot", "1", "opening"); r == nil || r[4] != "10" || r[5] != "5" || r[8] != "true" {
		t.Fatal(r)
	}
	// A species reaching zero plants and zero seeds on one day.
	k = goodIsland()
	k.days[100].End.Living["flora.carrot"], k.days[100].End.Seeds["flora.carrot"] = 0, 0
	fails(t, k.species, "flora.carrot", "end of day 100")
	k = goodIsland()
	k.opening.Living["flora.herb"], k.opening.Seeds["flora.herb"] = 0, 0
	fails(t, k.species, "flora.herb", "opening")
	// Seeds alone carry a species through a daily sample. The annuals and
	// the mushroom overwinter as seed, so their year ends are reported; a
	// perennial needs a living plant at the end of each year.
	k = goodIsland()
	k.days[100].End.Living["flora.carrot"] = 0
	passes(t, k.species)
	k.days[119].End.Living["flora.carrot"], k.days[179].End.Living["flora.mushroom"] = 0, 0
	table = passes(t, k.species)
	if r := tableRow(table, "living at the end of the year", "flora.carrot", "2"); r == nil || r[4] != "0" || r[8] != "false" || r[9] != "" {
		t.Fatal(r)
	}
	if r := tableRow(table, "living at the end of the year", "flora.oak", "2"); r == nil || r[8] != "true" || r[9] != "true" {
		t.Fatal(r)
	}
	k = goodIsland()
	k.days[59].End.Living["flora.oak"] = 0
	fails(t, k.species, "flora.oak", "no living plant", "end of day 59")
	// A perennial halving its adults holds; losing more than half fails.
	k = goodIsland()
	k.days[179].End.Adults["flora.oak"] = 5
	table = passes(t, k.species)
	if r := tableRow(table, "perennial adults", "flora.oak"); r == nil || r[6] != "5" || r[7] != "10" || r[9] != "true" {
		t.Fatal(r)
	}
	k.days[179].End.Adults["flora.oak"] = 4
	fails(t, k.species, "flora.oak", "4 adults", "10")
	k = goodIsland()
	k.days[57].Closed = false
	fails(t, k.species, "day 57", "closing sample")
	// A perennial with no adults at the end of year 2 is not thriving, even
	// with none at the end of year 3 to halve.
	k = goodIsland()
	k.days[119].End.Adults["flora.oak"], k.days[179].End.Adults["flora.oak"] = 0, 0
	fails(t, k.species, "flora.oak", "no adults", "day 119")
	// No species to judge fails closed.
	k = goodIsland()
	k.all = nil
	fails(t, k.species, "no species")
	k = goodIsland()
	k.groups = seasonSpecies{Annual: testSpecies.Annual, Fungus: testSpecies.Fungus}
	fails(t, k.species, "no perennial")
	fails(t, goodIslandShort().species, "run ends")
}

func TestIslandCriteriaSpring(t *testing.T) {
	k := goodIsland()
	table := passes(t, k.spring)
	if r := tableRow(table, "farthest germinations apart (m)", "flora.wheat", "2"); r == nil || r[3] != "40.0" || r[5] != "true" {
		t.Fatal(r)
	}
	// A single germination place: every germination of the herb in year 2
	// on one support, then 29.5 m apart, then exactly 30 m apart.
	for _, tc := range []struct {
		z    int
		pass bool
	}{{10, false}, {69, false}, {70, true}} {
		k := goodIsland()
		for i, g := range k.days[63].Germinations {
			if g.Species == "flora.herb" && g.Support.Z == 90 {
				k.days[63].Germinations[i].Support.Z = int64(tc.z)
			}
		}
		if tc.pass {
			passes(t, k.spring)
		} else {
			fails(t, k.spring, "year 2", "flora.herb", "apart")
		}
	}
	// No germination on spring days 0-14 of year 3; one on day 15 is late.
	k = goodIsland()
	moved := k.days[123].Germinations
	k.days[123].Germinations = nil
	k.days[135].Germinations = moved
	fails(t, k.spring, "year 3", "flora.mushroom", "did not germinate")
	// Year 1 is reported only.
	k = goodIsland()
	k.days[3].Germinations = nil
	passes(t, k.spring)
	// Every species fruits in years 2 and 3.
	k = goodIsland()
	delete(k.days[80].Fruiting, "flora.pine")
	fails(t, k.spring, "year 2", "flora.pine", "fruiting")
	k = goodIsland()
	k.groups = seasonSpecies{Perennial: testSpecies.Perennial}
	fails(t, k.spring, "no annual or fungus")
	fails(t, goodIslandShort().spring, "run ends")
}

func TestIslandCriteriaWinter(t *testing.T) {
	death := func(day int64, species c.Slug, cause c.Slug, stage c.GrowthStage, dormant bool) plantDeath {
		return plantDeath{Tick: c.Tick(day*432000 + 3000), Owner: "pk_x", Species: species, Cause: cause, Known: true, Stage: stage, Dormant: dormant, Limit: "shade"}
	}
	add := func(k islandCheck, d plantDeath) islandCheck {
		day := int64(d.Tick-1) / 432000
		k.seasons[day].Deaths = append(k.seasons[day].Deaths, d)
		return k
	}
	// Reported only: annual and mushroom cold deaths, heat, a perennial
	// starving awake outside winter.
	k := goodIsland()
	k = add(k, death(100, "flora.carrot", "cold", "young", false))
	k = add(k, death(165, "flora.mushroom", "cold", "fruiting", false))
	k = add(k, death(80, "flora.pine", "heat", "young", false))
	k = add(k, death(70, "flora.oak", "starvation", "young", false))
	table := passes(t, k.winter)
	if r := tableRow(table, lossAnnualCold, "2"); r == nil || r[3] != "1" || r[5] != "false" {
		t.Fatal(r)
	}
	if r := tableRow(table, "losses", "2", "flora.oak/starvation"); r == nil || r[3] != "1" {
		t.Fatal(table.rows)
	}
	for _, tc := range []struct {
		name string
		d    plantDeath
		want []string
	}{
		{"cold", death(130, "flora.pine", "cold", "young", false), []string{"year 3", "perennial cold deaths"}},
		{"dormant", death(130, "flora.berry", "starvation", "sprout", true), []string{"year 3", "while dormant"}},
		{"winter day 45", death(165, "flora.carrot", "starvation", "young", false), []string{"year 3", lossWinter, "day 165"}},
		{"winter day 59 of year 1", death(59, "flora.mushroom", "starvation", "sprout", false), []string{"year 1", lossWinter}},
	} {
		t.Run(tc.name, func(t *testing.T) { fails(t, add(goodIsland(), tc.d).winter, tc.want...) })
	}
}

func TestIslandCriteriaFlooding(t *testing.T) {
	k := goodIsland()
	table := passes(t, k.flooding)
	if r := tableRow(table, "flooded beds", "70", "12:00"); r == nil || r[3] != "1" || r[4] != "1000" || r[7] != "true" {
		t.Fatal(r)
	}
	// 1% of counted ground at a sample holds; 1.1% fails.
	flood := func(k islandCheck, day, q, n int) {
		k.days[day].Floods[q] = nil
		for b := range n {
			k.days[day].Floods[q] = append(k.days[day].Floods[q], int32(b))
		}
	}
	k = goodIsland()
	flood(k, 70, 1, 10)
	passes(t, k.flooding)
	flood(k, 70, 1, 11)
	fails(t, k.flooding, "day 70", "06:00", "11 of 1000")
	// Year 1 is reported only.
	k = goodIsland()
	flood(k, 30, 1, 400)
	passes(t, k.flooding)
	// A bed flooded at every sample for 15 days in a row holds; 16 fails.
	run := func(k islandCheck, from, days int) {
		for d := from; d < from+days; d++ {
			for q := range 4 {
				k.days[d].Floods[q] = append(k.days[d].Floods[q], 42)
				slices.Sort(k.days[d].Floods[q])
			}
		}
	}
	k = goodIsland()
	run(k, 70, 15)
	passes(t, k.flooding)
	k = goodIsland()
	run(k, 70, 16)
	fails(t, k.flooding, "1 counted beds", "more than 15 days", "64 samples")
	// Runs are judged in years 2 and 3 only: a run in year 1 passes, and one
	// that crosses into year 2 counts from day 60.
	k = goodIsland()
	run(k, 20, 20)
	passes(t, k.flooding)
	k = goodIsland()
	run(k, 50, 17)
	passes(t, k.flooding)
	k = goodIsland()
	run(k, 60, 17)
	fails(t, k.flooding, "more than 15 days", "68 samples", "from day 60")
	k = goodIsland()
	k.days[90].Sampled[3] = false
	fails(t, k.flooding, "day 90", "18:00")
	// A counted bed without a field sample at an instant cannot be judged.
	k = goodIsland()
	k.days[3].Unsampled[2] = 2
	fails(t, k.flooding, "day 3", "12:00", "2 counted beds without a field sample")
	k = goodIsland()
	k.beds = nil
	fails(t, k.flooding, "no counted ground")
	fails(t, goodIslandShort().flooding, "run ends")
}

func TestIslandCriteriaStocks(t *testing.T) {
	k := goodIsland()
	table := passes(t, k.stocks)
	if r := tableRow(table, "year-mean groundwater (mL)", "northwest"); r == nil || r[2] != "1000000" || r[3] != "1000000" || r[5] != "true" {
		t.Fatal(r)
	}
	// Groundwater and soil water per region within ±10%, year 3 mean
	// against year 2.
	for _, tc := range []struct {
		name  string
		set   func(x *islandSample)
		pass  bool
		words []string
	}{
		{"groundwater -10%", func(x *islandSample) { x.Ground[1] = 900_000_000 }, true, nil},
		{"groundwater -11%", func(x *islandSample) { x.Ground[1] = 890_000_000 }, false, []string{"groundwater", "northeast"}},
		{"soil water +11%", func(x *islandSample) { x.Soil[3] = 555_000_000 }, false, []string{"soil water", "southeast"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k := goodIsland()
			for i := 120; i < 180; i++ {
				tc.set(&k.days[i].End)
			}
			if tc.pass {
				passes(t, k.stocks)
			} else {
				fails(t, k.stocks, tc.words...)
			}
		})
	}
	// Soil nutrients over counted ground, end of day 179 against day 119.
	k = goodIsland()
	k.days[179].End.Nutrients = [4]int64{2_000_000, 2_000_000, 2_000_000, 1_120_000}
	fails(t, k.stocks, "soil nutrients", "day 179")
	k.days[179].End.Nutrients[3] = 1_200_000
	passes(t, k.stocks)
	// A body's year-mean level within ±50 mm: 50 holds, 51 fails.
	k = goodIsland()
	for i := 120; i < 180; i++ {
		k.days[i].End.Levels["wb_pond"] = 4050
	}
	passes(t, k.stocks)
	for i := 120; i < 180; i++ {
		k.days[i].End.Levels["wb_pond"] = 3949
	}
	fails(t, k.stocks, "wb_pond", "-51 mm")
	k = goodIsland()
	delete(k.days[150].End.Levels, "wb_pond")
	fails(t, k.stocks, "wb_pond", "gone", "day 150")
	// Counted beds without a field sample, at the opening or a day's end,
	// leave the stocks unmeasured.
	k = goodIsland()
	k.days[100].End.Missing = 3
	fails(t, k.stocks, "3 counted beds without a field sample", "end of day 100")
	k = goodIsland()
	k.opening.Missing = 1
	fails(t, k.stocks, "1 counted beds without a field sample", "opening")
	// Only the named bodies are judged; one missing from the opening fails.
	k = goodIsland()
	k.absent = []c.WaterBodyID{"wb_lake"}
	fails(t, k.stocks, "wb_lake", "not in the opening")
	// Nothing to measure fails closed: no named water body, no
	// groundwater in a region, no soil nutrients.
	k = goodIsland()
	k.bodies = nil
	fails(t, k.stocks, "no named water body")
	k = goodIsland()
	for i := range k.days {
		k.days[i].End.Ground[2] = 0
	}
	fails(t, k.stocks, "groundwater", "southwest", "none")
	k = goodIsland()
	k.days[119].End.Nutrients, k.days[179].End.Nutrients = [4]int64{}, [4]int64{}
	fails(t, k.stocks, "soil nutrients", "none")
	fails(t, goodIslandShort().stocks, "run ends")
}

// The repeat table labels each checkpoint with the calendar day it opens.
func TestIslandCriteriaRepeat(t *testing.T) {
	k := goodIsland()
	k.refs = make([]c.LabVegetationCheckpointRef, 3*testYear+1)
	for i := range k.refs {
		k.refs[i] = c.LabVegetationCheckpointRef{Tick: c.Tick(max(0, i*432000-108000)), Hash: "h"}
	}
	k.twin = slices.Clone(k.refs)
	table := passes(t, k.repeat)
	if r := table.rows[1]; r[0] != "324000" || r[1] != "1" || r[9] != "true" {
		t.Fatal(r)
	}
	k.seasons[30].Matched = false
	fails(t, k.repeat, "day 30")
	k = goodIsland()
	k.twin = testRefs(3*testYear+1, "h")
	k.twin[100].Hash = "other"
	fails(t, k.repeat, "differs")
}

// useIslandWorld makes the island case record the seasons lab under a clock
// that opens at 06:00, as the island's does.
func useIslandWorld(t *testing.T) {
	t.Helper()
	old := islandWorld
	islandWorld = func(seed int64) (runtime.WorldData, error) {
		l, err := seasonsLayout()
		if err != nil {
			return runtime.WorldData{}, err
		}
		l.manifest.Seed = seed
		l.manifest.Clock.StartTimeOfDay = 0.25
		return l.build()
	}
	t.Cleanup(func() { islandWorld = old })
}

// recordIsland records the island case to tick end under dir/name/single.
func recordIsland(t *testing.T, dir, name string, end c.Tick) string {
	t.Helper()
	out := filepath.Join(dir, name)
	if err := run([]string{"vegetation", "-case", "island", "-seed", "20261207", "-ticks", strconv.FormatInt(int64(end), 10), "-out", out}, io.Discard); err != nil {
		t.Fatal(err)
	}
	return out
}

func islandReport(t *testing.T, dir string) c.LabReport {
	t.Helper()
	r, err := c.Decode[c.LabReport](evidence(t, filepath.Join(dir, "single"), "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The installed island's 180th midnight closes the island case.
func TestIslandCaseEndsAtTheLastMidnight(t *testing.T) {
	m, _, err := runtime.LoadLabSeed(labPath("worlds/island"))
	if err != nil {
		t.Fatal(err)
	}
	start, err := clockStart(m.Clock)
	if err != nil {
		t.Fatal(err)
	}
	if names, end := vegetationDesign("island"); !slices.Equal(names, []string{"single"}) || end+start != 180*gardenDay {
		t.Fatal(names, end, start)
	}
}

// Two days of the island case on a 06:00 clock: the checkpoints fall at the
// opening and at each midnight, per-plant rows are daily, and the day
// replays measure what one continuous run measures, by calendar day.
func TestIslandDayReplaysMatchAContinuousRun(t *testing.T) {
	useIslandWorld(t)
	end := 2*gardenDay - gardenDay/4
	dir := recordIsland(t, t.TempDir(), "a", end)
	r := islandReport(t, dir)
	run, refs, err := openDailyRun(filepath.Join(dir, "single"), r)
	if err != nil {
		t.Fatal(err)
	}
	if ticks := []c.Tick{refs[0].Tick, refs[1].Tick, refs[2].Tick}; len(refs) != 3 || !slices.Equal(ticks, []c.Tick{0, 324000, end}) {
		t.Fatal(refs)
	}
	f, err := os.Open(filepath.Join(dir, "single", "owners.csv"))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(f).ReadAll()
	f.Close()
	if err != nil || len(rows) < 2 {
		t.Fatal(len(rows), err)
	}
	ticks := map[string]bool{}
	for _, row := range rows[1:] {
		ticks[row[0]] = true
	}
	if want := map[string]bool{"0": true, "324000": true, "756000": true}; !maps.Equal(ticks, want) {
		t.Fatalf("owners rows at %v", slices.Sorted(maps.Keys(ticks)))
	}

	g, err := newIslandGround(run.data)
	if err != nil {
		t.Fatal(err)
	}
	// The lab's spring is not a named body; it has no lake.
	if len(g.beds) == 0 || !slices.Equal(g.bodies, []c.WaterBodyID{"wb_pond", "wb_sea"}) || !slices.Equal(g.absent, []c.WaterBodyID{"wb_lake"}) || !g.traps.clean() {
		t.Fatal(len(g.beds), g.bodies, g.absent, g.traps)
	}
	seasons, days, opening, err := replayIsland(run, refs, g, io.Discard)
	if err != nil || len(seasons) != 2 || len(days) != 2 || opening == nil || !seasons[0].Matched || !seasons[1].Matched {
		t.Fatal(err, len(seasons), len(days), opening)
	}
	probe, err := newIslandProbe(run, g)
	if err != nil {
		t.Fatal(err)
	}
	in := run.in
	in.Checkpoints, in.OnLineage = nil, nil
	if _, err := runtime.RunLabWithInputs(run.data, end, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		if s.Tick%run.cadence != 0 {
			return nil
		}
		return probe.visit(s, s.Tick == 0, s.Tick == end)
	}); err != nil {
		t.Fatal(err)
	}
	for i := range seasons {
		seasons[i].Matched = false
	}
	if whole := probe.season.days(); !reflect.DeepEqual(seasons, whole) {
		t.Fatalf("day replays\n%+v\ncontinuous run\n%+v", seasons, whole)
	}
	if whole := probe.days(); !reflect.DeepEqual(days, whole) {
		t.Fatalf("day replays\n%+v\ncontinuous run\n%+v", days, whole)
	}
	if !reflect.DeepEqual(*opening, *probe.opening) {
		t.Fatal(*opening, *probe.opening)
	}
	// Day 0 runs from 06:00: 108 weather samples, 36 of them in the
	// afternoon, and no 00:00 sample. Day 1 is whole.
	if d := seasons[0]; d.Samples != 108 || d.AfternoonSamples != 36 || d.Steps != 109 || d.Noon.Open[0] == 0 || d.Morning.Open[0] == 0 {
		t.Fatalf("%+v", d)
	}
	if d := seasons[1]; d.Samples != 144 || d.AfternoonSamples != 36 || d.Steps != 144 {
		t.Fatalf("%+v", d)
	}
	if days[0].Sampled != [4]bool{false, true, true, true} || days[1].Sampled != [4]bool{true, true, true, true} || !days[0].Closed || !days[1].Closed {
		t.Fatal(days[0].Sampled, days[1].Sampled)
	}
	x := days[1].End
	if opening.Living["flora.oak"] == 0 || opening.Seeds["flora.carrot"] == 0 || x.Living["flora.pine"] == 0 || x.Adults["flora.birch"] == 0 ||
		x.Levels["wb_pond"] == 0 || x.Ground == [4]int64{} || x.Soil == [4]int64{} || x.Nutrients == [4]int64{} || x.Missing != 0 {
		t.Fatalf("opening %+v\nend of day 1 %+v", *opening, x)
	}
}

// verify-island judges whole recordings only and names what is wrong.
func TestIslandVerifyRefusesAPartialRun(t *testing.T) {
	useIslandWorld(t)
	dir := recordIsland(t, t.TempDir(), "short", gardenDay-gardenDay/4)
	err := run([]string{"verify-island", "-out", dir}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "partial") || !strings.Contains(err.Error(), "324000") || !strings.Contains(err.Error(), "77652000") {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "island-verify")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := run([]string{"verify-island", "-out", recordSeasons(t, t.TempDir(), "s")}, io.Discard); err == nil || !strings.Contains(err.Error(), "not an island recording") {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "notes"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"verify-island", "-out", dir}, io.Discard); err == nil || !strings.Contains(err.Error(), "notes") {
		t.Fatal(err)
	}
	if err := run([]string{"verify-island"}, io.Discard); err == nil || !strings.Contains(err.Error(), "-out DIR") {
		t.Fatal(err)
	}
}

// A verified recording can still be the -repeat of another: its
// island-verify directory sits beside the arm.
func TestIslandRepeatReadsAVerifiedRecording(t *testing.T) {
	useIslandWorld(t)
	root := t.TempDir()
	a, b := recordIsland(t, root, "a", gardenDay-gardenDay/4), recordIsland(t, root, "b", gardenDay-gardenDay/4)
	if err := os.Mkdir(filepath.Join(b, "island-verify"), 0755); err != nil {
		t.Fatal(err)
	}
	open := func(dir string) (*vegetationRun, []c.LabVegetationCheckpointRef, error) {
		if err := checkIslandLayout(dir); err != nil {
			return nil, nil, err
		}
		return openDailyRun(filepath.Join(dir, "single"), islandReport(t, dir))
	}
	run, refs, err := open(a)
	if err != nil {
		t.Fatal(err)
	}
	twin, err := repeatCheckpoints(run, b, open)
	if err != nil || !slices.Equal(twin, refs) {
		t.Fatal(err, twin, refs)
	}
	if _, err := repeatCheckpoints(run, a, open); err == nil || !strings.Contains(err.Error(), "same recording") {
		t.Fatal(err)
	}
}

// judgeIsland writes the seven tables and the summary, which names the
// first failure.
func TestIslandJudgeNamesTheFirstFailure(t *testing.T) {
	useIslandWorld(t)
	dir := t.TempDir()
	r, err := prepareVegetation("island", "single", 20261207, gardenDay-gardenDay/4, 3000)
	if err != nil {
		t.Fatal(err)
	}
	k := goodIsland()
	k.days[100].End.Living["flora.carrot"], k.days[100].End.Seeds["flora.carrot"] = 0, 0
	k.days[70].Floods[1] = make([]int32, 20)
	out := filepath.Join(dir, "island-verify")
	err = judgeIsland(out, r, k, filepath.Join(dir, "elsewhere", "twin"), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "first failure: species: flora.carrot") || !strings.Contains(err.Error(), "flooding:") {
		t.Fatal(err)
	}
	for _, name := range []string{"climate", "species", "spring", "winter", "flooding", "stocks", "repeat"} {
		if _, err := os.Stat(filepath.Join(out, name+".csv")); err != nil {
			t.Fatal(err)
		}
	}
	var summary struct {
		Case         string `json:"case"`
		Passed       bool   `json:"passed"`
		FirstFailure string `json:"firstFailure"`
		Repeat       string `json:"repeat"`
		Counted      int    `json:"countedBeds"`
		Criteria     []struct {
			Name   string `json:"name"`
			Passed bool   `json:"passed"`
		} `json:"criteria"`
		Reported []struct {
			Name string `json:"name"`
		} `json:"reported"`
	}
	if err := json.Unmarshal(evidence(t, out, "summary.json"), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Case != "island" || summary.Passed || !strings.HasPrefix(summary.FirstFailure, "species: flora.carrot") || summary.Repeat != "twin" ||
		summary.Counted != islandTestCounted || len(summary.Criteria) != 8 || len(summary.Reported) != 4 {
		t.Fatalf("%+v", summary)
	}
	if err := judgeIsland(out, r, k, "", io.Discard); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatal("overwrote a verification", err)
	}
}

// A bare `worldlab view` (case island) still serves the installed island's
// layout; -results or -seed views the island vegetation case.
func TestIslandViewDefaultIsTheLayout(t *testing.T) {
	none := ^uint64(0)
	for _, tc := range []struct {
		name, dir string
		seed      uint64
		want      bool
	}{
		{"island", "", none, false},
		{"island", "rec/single", none, true},
		{"island", "", 20261207, true},
		{"seasons", "", none, true},
		{"irrigation", "", none, false},
	} {
		if got := viewsVegetation(tc.name, tc.dir, tc.seed); got != tc.want {
			t.Errorf("%+v: got %t", tc, got)
		}
	}
}

// A counted bed is flooded under 125 mm of standing water, held in a body or
// standing on it as film (a pool offer waiting for a body, sheet water or
// unapplied rain), as the kernel's exposure depth reads it. A bed without a
// field sample is counted apart.
func TestIslandFloodedCountsFilm(t *testing.T) {
	beds := []world.Cell{{X: 1}, {X: 2}, {X: 3}, {X: 4}, {X: 5}, {X: 6}}
	samples := map[world.Cell]world.FieldSample{
		{X: 1}: {DepthMM: 125},
		{X: 2}: {FilmML: 125 * 250},
		{X: 3}: {FilmML: 125*250 - 1},
		{X: 4}: {DepthMM: 100, FilmML: 25 * 250},
		{X: 5}: {DepthMM: 124},
	}
	flooded, missing := islandFlooded(beds, func(b world.Cell) (world.FieldSample, bool) {
		f, ok := samples[b]
		return f, ok
	})
	if !slices.Equal(flooded, []int32{0, 1, 3}) || missing != 1 {
		t.Fatal(flooded, missing)
	}
}

// On a real state: the pulse storm fills the hollow. At tick 33,000 half its
// 64 flooded beds still hold their water as film waiting for a body, and by
// tick 36,000 all 64 stand in the pool.
func TestIslandFloodsARealState(t *testing.T) {
	data, in, err := experimentFor("pulse", "")
	if err != nil {
		t.Fatal(err)
	}
	g, err := newIslandGround(data)
	if err != nil {
		t.Fatal(err)
	}
	got := map[c.Tick][2]int{}
	if _, err := runtime.RunLabWithInputs(data, 36000, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		if s.Tick != 33000 && s.Tick != 36000 {
			return nil
		}
		flooded, missing := g.flooded(s)
		film := 0
		for _, i := range flooded {
			if f, _ := s.FieldAt(g.beds[i]); f.DepthMM < islandFloodMM {
				film++
			}
		}
		if missing != 0 {
			t.Errorf("tick %d: %d beds without a field sample", s.Tick, missing)
		}
		got[s.Tick] = [2]int{len(flooded), film}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got[33000] != [2]int{64, 32} || got[36000] != [2]int{64, 0} {
		t.Fatal(got)
	}
}

// The season probe's refusal names the command that reached it.
func TestIslandProbeErrorNamesVerifyIsland(t *testing.T) {
	useIslandWorld(t)
	a, err := prepareVegetation("island", "single", 20261207, gardenDay-gardenDay/4, 3000)
	if err != nil {
		t.Fatal(err)
	}
	g, err := newIslandGround(a.data)
	if err != nil {
		t.Fatal(err)
	}
	a.data.Manifest.Climate.YearLengthDays = 62
	if _, err := newIslandProbe(a, g); err == nil || !strings.HasPrefix(err.Error(), "verify-island: ") || strings.Contains(err.Error(), "verify-seasons") {
		t.Fatal(err)
	}
}
