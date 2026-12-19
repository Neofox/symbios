package main

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// The island's four-season gate (the island redesign's "The gate", items
// 1–9). verify-island reduces each replayed day to a seasonDay, as
// verify-seasons does, and to an islandDay: the end-of-day census of
// species, stocks and water bodies, the flooded counted beds at 00:00,
// 06:00, 12:00 and 18:00, the germinations with their supports and the
// fruiting plants. The criteria here judge those series.
//
// Days are calendar days: the island's clock opens at 06:00, so day 0 runs
// from the opening to the first midnight and each later day from midnight
// to midnight. Years are 60 days and years 2 and 3 are judged, except where
// a criterion says every day.

// islandGermination is one seed that sprouted, on its support.
type islandGermination struct {
	Tick    c.Tick
	Species c.Slug
	Support c.BlockPos
}

// islandSample is one census of the island: at the opening or at the end of
// a day (its closing midnight). Living plants are neither seeds nor
// withered; adults are young, mature or fruiting; seeds are those of the
// seed lots in the ground. Levels are those of the named water bodies (the
// pond, the lake and the sea) still present. Ground, Soil and Nutrients are the groundwater (µL), soil
// water (µL) and soil nutrients under counted ground per weather region
// (islandGround.stocks); Missing counts counted beds with no field sample.
type islandSample struct {
	Living, Seeds, Adults   map[c.Slug]int64
	Levels                  map[c.WaterBodyID]int64
	Ground, Soil, Nutrients [4]int64
	Missing                 int
}

// islandDay is what the replay of one day measures besides its seasonDay.
// Sampled, Floods and Unsampled are per instant (00:00, 06:00, 12:00,
// 18:00): whether the instant was sampled, the indices of the counted beds
// under 125 mm of standing water or more, ascending, and the counted beds
// with no field sample. Fruiting counts each species' soil steps with
// a fruiting plant. End is the census at the day's end, Closed whether it
// was taken.
type islandDay struct {
	Day          int64
	Sampled      [4]bool
	Floods       [4][]int32
	Unsampled    [4]int
	Germinations []islandGermination
	Fruiting     map[c.Slug]int
	End          islandSample
	Closed       bool
}

// islandCheck judges a run's days. seasons are the same days as
// verify-seasons measures them; opening is the census at tick 0; groups
// sorts the species as verify-seasons does; all is every species of the
// manifest; bodies, the named water bodies the opening holds; beds, counted
// ground; traps, the opening's trap report.
type islandCheck struct {
	seasons     []seasonDay
	days        []islandDay
	opening     islandSample
	year        int64
	dayTicks    int64
	start       int64
	groups      seasonSpecies
	all         []c.Slug
	bodies      []c.WaterBodyID // the named bodies of the opening
	absent      []c.WaterBodyID // named bodies the opening lacks
	beds        []world.Cell
	blockMeters float64
	traps       trapReport
	refs, twin  []c.LabVegetationCheckpointRef
}

const (
	islandFloodMM      = 125 // standing water that floods a bed
	islandFloodSamples = 60  // 15 days of four samples
	islandSpringDays   = 15  // germinations on spring days 0–14
	islandPlacesM      = 30  // germinations in two places at least this far apart
	islandLevelMM      = 50  // a body's year-mean level may move this far
)

// islandNamedBodies are the bodies whose level the stocks criterion judges.
// Stream segment bodies merge and dry within a year, so their levels are
// not stocks. Decided by Jérôme, 19 Dec.
var islandNamedBodies = []c.WaterBodyID{"wb_lake", "wb_pond", "wb_sea"}

var islandInstants = [4]string{"00:00", "06:00", "12:00", "18:00"}

func (k islandCheck) seasonCheck() seasonCheck {
	return seasonCheck{days: k.seasons, year: k.year, dayTicks: k.dayTicks, start: k.start, species: k.groups, refs: k.refs, twin: k.twin}
}

// short fails v unless the run covers every day of years 1–3.
func (k islandCheck) short(v *seasonVerdict) bool {
	if k.seasonCheck().short(v) {
		return true
	}
	if need := judgedYears[len(judgedYears)-1] * k.year; int64(len(k.days)) < need {
		v.fail("run ends after day %d; the check needs days 0–%d", len(k.days)-1, need-1)
		return true
	}
	return false
}

// build: the opening world drains to its sea, with no trapped column or pool.
func (k islandCheck) build() (seasonTable, seasonVerdict) {
	v := seasonVerdict{Name: "build"}
	r := k.traps
	if r.NoSea {
		v.fail("the opening world has no sea to drain to")
	}
	if n := len(r.Columns); n > 0 {
		v.fail("%d trapped columns, the first at x=%d z=%d", n, r.Columns[0][0], r.Columns[0][1])
	}
	if n := len(r.Pools); n > 0 {
		var pools []string
		for _, p := range r.Pools {
			pools = append(pools, fmt.Sprintf("%s (outlet y=%d, bank y=%d)", p.Body, p.OutletY, p.BankY))
		}
		v.fail("%d trapped pools: %s", n, strings.Join(pools, ", "))
	}
	return seasonTable{}, v
}

// climate: verify-seasons' temperature and precipitation criteria hold per
// region. Its snow, ice, frozen-ground and summer-drying criteria are
// reported (islandCheck.reported): they were tuned on the seasons lab's
// open meadow and pond. Every row goes to climate.csv under the union of
// the tables' headers.
func (k islandCheck) climate() (seasonTable, seasonVerdict) {
	t, v, _ := k.climateTables()
	return t, v
}

func (k islandCheck) climateTables() (seasonTable, seasonVerdict, []seasonVerdict) {
	v := seasonVerdict{Name: "climate"}
	s := k.seasonCheck()
	t := seasonTable{name: "climate", header: []string{"criterion", "role"}}
	type part struct {
		table seasonTable
		gated bool
	}
	var parts []part
	var reported []seasonVerdict
	for _, check := range []struct {
		run   func() (seasonTable, seasonVerdict)
		gated bool
	}{{s.temperature, true}, {s.precipitation, true}, {s.snow, false}, {s.ice, false}, {s.ground, false}, {s.drying, false}} {
		table, verdict := check.run()
		if check.gated {
			for _, f := range verdict.Failures {
				v.fail("%s: %s", verdict.Name, f)
			}
		} else {
			verdict.Passed = len(verdict.Failures) == 0
			if verdict.Failures == nil {
				verdict.Failures = []string{}
			}
			reported = append(reported, verdict)
		}
		for _, h := range table.header {
			if !slices.Contains(t.header, h) {
				t.header = append(t.header, h)
			}
		}
		parts = append(parts, part{table, check.gated})
	}
	for _, p := range parts {
		role := "reported"
		if p.gated {
			role = "gated"
		}
		for _, r := range p.table.rows {
			row := make([]string, len(t.header))
			row[0], row[1] = p.table.name, role
			for i, h := range p.table.header {
				row[slices.Index(t.header, h)] = r[i]
			}
			t.rows = append(t.rows, row)
		}
	}
	return t, v, reported
}

// species: every species has a living plant or a seed in the ground at the
// opening and at the end of every day; each perennial has a living plant at
// the end of each year (days 59, 119 and 179), where the annuals and the
// mushroom, which overwinter as seed, are reported; and each perennial ends
// year 3 with at least half the adults it ended year 2 with, and ends year 2
// with some. No species, or no perennial, to judge fails.
func (k islandCheck) species() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "species", header: strings.Fields("measure species year sample living seeds adults referenceAdults gated pass")}
	v := seasonVerdict{Name: "species"}
	if k.short(&v) {
		return t, v
	}
	if len(k.all) == 0 {
		v.fail("no species to judge")
		return t, v
	}
	if len(k.groups.Perennial) == 0 {
		v.fail("no perennial species to judge")
	}
	for _, d := range k.days {
		if !d.Closed {
			v.fail("day %d has no closing sample", d.Day)
			return t, v
		}
	}
	type sample struct {
		year  int64
		label string
		x     islandSample
	}
	samples := []sample{{1, "opening", k.opening}}
	for _, d := range k.days {
		samples = append(samples, sample{d.Day/k.year + 1, fmt.Sprintf("end of day %d", d.Day), d.End})
	}
	cell := func(n int64) string { return strconv.FormatInt(n, 10) }
	for _, sp := range k.all {
		first, more := "", 0
		for _, s := range samples {
			pass := s.x.Living[sp]+s.x.Seeds[sp] > 0
			if !pass && first == "" {
				first = s.label
			} else if !pass {
				more++
			}
			t.rows = append(t.rows, []string{"daily sample", string(sp), cell(s.year), s.label, cell(s.x.Living[sp]), cell(s.x.Seeds[sp]), cell(s.x.Adults[sp]), "", "true", strconv.FormatBool(pass)})
		}
		if first != "" {
			v.fail("%s has no living plant and no seed at the %s (and %d more daily samples)", sp, first, more)
		}
	}
	for _, sp := range k.all {
		gated := k.groups.Perennial[sp]
		for y := int64(1); y <= judgedYears[len(judgedYears)-1]; y++ {
			d := k.days[y*k.year-1]
			pass := d.End.Living[sp] > 0
			if gated && !pass {
				v.fail("%s has no living plant at the end of day %d (year %d)", sp, d.Day, y)
			}
			t.rows = append(t.rows, []string{"living at the end of the year", string(sp), cell(y), fmt.Sprintf("end of day %d", d.Day),
				cell(d.End.Living[sp]), cell(d.End.Seeds[sp]), cell(d.End.Adults[sp]), "", strconv.FormatBool(gated), verdictCell(gated, pass)})
		}
	}
	last, ref := k.days[3*k.year-1], k.days[2*k.year-1]
	for _, sp := range slices.Sorted(maps.Keys(k.groups.Perennial)) {
		now, was := last.End.Adults[sp], ref.End.Adults[sp]
		pass := was > 0 && 2*now >= was
		switch {
		case was == 0:
			v.fail("%s has no adults at the end of day %d (young, mature or fruiting), so it is not thriving", sp, ref.Day)
		case !pass:
			v.fail("%s has %d adults at the end of day %d, less than half its %d at the end of day %d", sp, now, last.Day, was, ref.Day)
		}
		t.rows = append(t.rows, []string{"perennial adults", string(sp), "3", fmt.Sprintf("end of day %d", last.Day),
			cell(last.End.Living[sp]), cell(last.End.Seeds[sp]), cell(now), cell(was), "true", strconv.FormatBool(pass)})
	}
	return t, v
}

// spring: in years 2 and 3 every annual and fungus germinates on spring
// days 0–14 in two places at least 30 m apart (horizontally, between
// supports), and every species has a fruiting plant at some soil step.
// Year 1 is reported.
func (k islandCheck) spring() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "spring", header: strings.Fields("measure species year value detail gated pass")}
	v := seasonVerdict{Name: "spring"}
	if k.short(&v) {
		return t, v
	}
	var sprouting []c.Slug
	for _, sp := range k.all {
		if k.groups.Annual[sp] || k.groups.Fungus[sp] {
			sprouting = append(sprouting, sp)
		}
	}
	if len(sprouting) == 0 || len(k.all) == 0 {
		v.fail("no annual or fungus species to judge")
	}
	for y := int64(1); y <= judgedYears[len(judgedYears)-1]; y++ {
		gated, label := y >= judgedYears[0], strconv.FormatInt(y, 10)
		places := map[c.Slug][][2]int64{}
		counts := map[c.Slug]int{}
		fruiting := map[c.Slug]int{}
		for _, d := range k.days[(y-1)*k.year : y*k.year] {
			for sp, n := range d.Fruiting {
				fruiting[sp] += n
			}
			if d.Day%k.year >= islandSpringDays {
				continue
			}
			for _, g := range d.Germinations {
				counts[g.Species]++
				places[g.Species] = append(places[g.Species], [2]int64{g.Support.X, g.Support.Z})
			}
		}
		for _, sp := range sprouting {
			n := counts[sp]
			far, distinct := farthestApart(places[sp])
			metres := far * k.blockMeters
			if gated && n == 0 {
				v.fail("year %d: %s did not germinate on spring days 0–14", y, sp)
			} else if gated && metres < islandPlacesM {
				v.fail("year %d: %s germinated on spring days 0–14 at most %.1f m apart, need two places %d m apart", y, sp, metres, islandPlacesM)
			}
			t.rows = append(t.rows, []string{"germinations on spring days 0-14", string(sp), label, strconv.Itoa(n), "", strconv.FormatBool(gated), verdictCell(gated, n > 0)})
			t.rows = append(t.rows, []string{"farthest germinations apart (m)", string(sp), label, strconv.FormatFloat(metres, 'f', 1, 64),
				fmt.Sprintf("%d places", distinct), strconv.FormatBool(gated), verdictCell(gated, n > 0 && metres >= islandPlacesM)})
		}
		for _, sp := range k.all {
			n := fruiting[sp]
			if gated && n == 0 {
				v.fail("year %d: %s has no fruiting plant", y, sp)
			}
			t.rows = append(t.rows, []string{"soil steps with a fruiting plant", string(sp), label, strconv.Itoa(n), "", strconv.FormatBool(gated), verdictCell(gated, n > 0)})
		}
	}
	return t, v
}

// farthestApart is the largest distance between two of the points, in
// blocks, and how many distinct points there are. The farthest pair lies on
// the convex hull, so only its corners are compared.
func farthestApart(points [][2]int64) (float64, int) {
	ps := slices.Clone(points)
	slices.SortFunc(ps, func(a, b [2]int64) int {
		if a[0] != b[0] {
			return int(a[0] - b[0])
		}
		return int(a[1] - b[1])
	})
	ps = slices.Compact(ps)
	if len(ps) < 2 {
		return 0, len(ps)
	}
	cross := func(o, a, b [2]int64) int64 { return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0]) }
	var hull [][2]int64
	for pass := 0; pass < 2; pass++ {
		base := len(hull)
		for _, p := range ps {
			for len(hull) >= base+2 && cross(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
				hull = hull[:len(hull)-1]
			}
			hull = append(hull, p)
		}
		hull = hull[:len(hull)-1]
		slices.Reverse(ps)
	}
	var best int64
	for i, a := range hull {
		for _, b := range hull[i+1:] {
			dx, dz := a[0]-b[0], a[1]-b[1]
			best = max(best, dx*dx+dz*dz)
		}
	}
	return math.Sqrt(float64(best)), len(ps)
}

// winter: over every year, no perennial dies of cold (frost included), none
// starves while dormant and no plant starves on a winter day (days 45–59 of
// a 60-day year). verify-seasons' other losses (perennials starved past the
// sprout stage or awake outside winter, annual and fungus cold deaths, heat
// deaths) and the losses by species and cause are reported.
func (k islandCheck) winter() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "winter", header: strings.Fields("measure year subject value detail gated pass")}
	v := seasonVerdict{Name: "winter"}
	if k.short(&v) {
		return t, v
	}
	s := k.seasonCheck()
	found, causes := s.losses()
	s.lossRows(&t, &v, found, map[string]bool{lossColdFrost: true, lossDormant: true, lossWinter: true})
	causeRows(&t, causes)
	return t, v
}

// flooding: at 00:00, 06:00, 12:00 and 18:00 of every day of years 2 and 3,
// at most 1% of counted ground stands under 125 mm of water or more, and no
// counted bed stays flooded for more than 15 days in a row (more than 60
// consecutive samples). Year 1, the opening's transient, is reported: a run
// from year 1 counts from day 60 on. Standing water is the kernel's exposure
// depth, body or film (islandFlooded). Every instant after the opening must
// be sampled, with a field sample for every counted bed, and there must be
// counted ground.
func (k islandCheck) flooding() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "flooding", header: strings.Fields("measure day instant flooded counted share gated pass")}
	v := seasonVerdict{Name: "flooding"}
	if k.short(&v) {
		return t, v
	}
	counted := int64(len(k.beds))
	if counted == 0 {
		v.fail("no counted ground to judge")
		return t, v
	}
	judged := func(day int64) bool {
		return day >= (judgedYears[0]-1)*k.year && day < judgedYears[len(judgedYears)-1]*k.year
	}
	type run struct {
		from, length int
		day          int64
		instant      int
	}
	samples := 0
	open := map[int32]run{}
	long := map[int32]run{} // the longest failing run of each bed
	var longest run
	longestBed := int32(-1)
	end := func(b int32, r run) {
		if r.length > longest.length {
			longest, longestBed = r, b
		}
		if r.length > islandFloodSamples && r.length > long[b].length {
			long[b] = r
		}
	}
	for _, d := range k.days {
		for q, name := range islandInstants {
			if !d.Sampled[q] {
				if d.Day > 0 || int64(q)*k.dayTicks/4 >= k.start {
					v.fail("day %d has no %s sample", d.Day, name)
				}
				continue
			}
			if m := d.Unsampled[q]; m > 0 {
				v.fail("day %d %s: %d counted beds without a field sample", d.Day, name, m)
			}
			n := int64(len(d.Floods[q]))
			gated := judged(d.Day)
			pass := 100*n <= counted
			if gated && !pass {
				v.fail("day %d %s: %d of %d counted beds flooded at %d mm or more, more than 1%%", d.Day, name, n, counted, islandFloodMM)
			}
			t.rows = append(t.rows, []string{"flooded beds", strconv.FormatInt(d.Day, 10), name, strconv.FormatInt(n, 10), strconv.FormatInt(counted, 10),
				percent(n, counted), strconv.FormatBool(gated), verdictCell(gated, pass)})
			if !gated {
				continue // runs count judged samples only
			}
			i := samples
			samples++
			next := map[int32]run{}
			for _, b := range d.Floods[q] {
				r, ok := open[b]
				if !ok {
					r = run{from: i, day: d.Day, instant: q}
				}
				r.length = i - r.from + 1
				next[b] = r
			}
			for b, r := range open {
				if _, ok := next[b]; !ok {
					end(b, r)
				}
			}
			open = next
		}
	}
	for b, r := range open {
		end(b, r)
	}
	if len(long) > 0 {
		b := slices.MinFunc(slices.Collect(maps.Keys(long)), func(a, b int32) int {
			if long[a].length != long[b].length {
				return long[b].length - long[a].length
			}
			return int(a - b)
		})
		r := long[b]
		at := fmt.Sprint(b)
		if int(b) < len(k.beds) {
			at = fmt.Sprintf("(%d, %d, %d)", k.beds[b].X, k.beds[b].Y, k.beds[b].Z)
		}
		v.fail("%d counted beds stay flooded for more than 15 days in a row; the longest, bed %s, for %d samples from day %d %s",
			len(long), at, r.length, r.day, islandInstants[r.instant])
	}
	t.rows = append(t.rows, []string{"counted beds flooded more than 15 days in a row in years 2-3", "", "", strconv.Itoa(len(long)), strconv.FormatInt(counted, 10), "", "true", strconv.FormatBool(len(long) == 0)})
	from, at := "", ""
	if longestBed >= 0 {
		from, at = strconv.FormatInt(longest.day, 10), islandInstants[longest.instant]
	}
	t.rows = append(t.rows, []string{"longest flooded run in years 2-3 (samples)", from, at, strconv.Itoa(longest.length), strconv.FormatInt(counted, 10), "", "false", ""})
	return t, v
}

// stocks: per weather region, the year-3 mean of the end-of-day groundwater
// and soil water under counted ground is within ±10% of the year-2 mean;
// the soil nutrients under counted ground at the end of year 3 (day 179) are
// within ±10% of those at the end of year 2 (day 119), per region reported;
// each named body (islandNamedBodies) is in the opening, present at the end
// of every day of years 2 and 3, and its year-3 mean level is within ±50 mm
// of its year-2 mean. A vanished body fails, whether it drained, merged or
// was renamed. A census with a counted bed lacking a field sample, no named
// body, or a year-2 stock of zero fails rather than passing on nothing.
func (k islandCheck) stocks() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "stocks", header: strings.Fields("measure subject reference value change pass")}
	v := seasonVerdict{Name: "stocks"}
	if k.short(&v) {
		return t, v
	}
	year := func(y int64) []islandDay { return k.days[(y-1)*k.year : y*k.year] }
	change := func(was, now int64) string {
		if was == 0 {
			return ""
		}
		return fmt.Sprintf("%+.1f%%", 100*float64(now-was)/float64(was))
	}
	within := func(was, now int64) bool { return 10*abs64(now-was) <= was }
	n := k.year
	missing, first, worst := 0, "", 0
	for i, x := range append([]islandSample{k.opening}, func() (ends []islandSample) {
		for _, d := range k.days {
			ends = append(ends, d.End)
		}
		return ends
	}()...) {
		if x.Missing == 0 {
			continue
		}
		if missing++; first == "" {
			first = "opening"
			if i > 0 {
				first = fmt.Sprintf("end of day %d", k.days[i-1].Day)
			}
			worst = x.Missing
		}
	}
	if missing > 0 {
		v.fail("%d counted beds without a field sample at the %s (%d censuses in all), so the stocks are not measured", worst, first, missing)
	}
	if len(k.bodies) == 0 {
		v.fail("no named water body to judge")
	}
	for _, body := range k.absent {
		v.fail("%s is not in the opening", body)
	}
	for _, stock := range []struct {
		name string
		of   func(x islandSample) [4]int64
	}{
		{"groundwater", func(x islandSample) [4]int64 { return x.Ground }},
		{"soil water", func(x islandSample) [4]int64 { return x.Soil }},
	} {
		for r, region := range regionNames {
			var sum [2]int64
			for i, y := range judgedYears {
				for _, d := range year(y) {
					sum[i] += stock.of(d.End)[r]
				}
			}
			pass := sum[0] > 0 && within(sum[0], sum[1])
			switch {
			case sum[0] == 0:
				v.fail("%s %s: none under counted ground in year 2", stock.name, region)
			case !pass:
				v.fail("%s %s: year 3 mean %d mL is %s from year 2's %d mL, beyond ±10%%", stock.name, region, sum[1]/n/1000, change(sum[0], sum[1]), sum[0]/n/1000)
			}
			t.rows = append(t.rows, []string{"year-mean " + stock.name + " (mL)", region, strconv.FormatInt(sum[0]/n/1000, 10), strconv.FormatInt(sum[1]/n/1000, 10),
				change(sum[0], sum[1]), strconv.FormatBool(pass)})
		}
	}
	ref, last := k.days[2*k.year-1], k.days[3*k.year-1]
	var was, now int64
	for r, region := range regionNames {
		was, now = was+ref.End.Nutrients[r], now+last.End.Nutrients[r]
		t.rows = append(t.rows, []string{"soil nutrients", region, strconv.FormatInt(ref.End.Nutrients[r], 10), strconv.FormatInt(last.End.Nutrients[r], 10),
			change(ref.End.Nutrients[r], last.End.Nutrients[r]), ""})
	}
	pass := was > 0 && within(was, now)
	switch {
	case was == 0:
		v.fail("soil nutrients: none under counted ground at the end of day %d", ref.Day)
	case !pass:
		v.fail("soil nutrients: %d at the end of day %d is %s from %d at the end of day %d, beyond ±10%%", now, last.Day, change(was, now), was, ref.Day)
	}
	t.rows = append(t.rows, []string{"soil nutrients", "island", strconv.FormatInt(was, 10), strconv.FormatInt(now, 10), change(was, now), strconv.FormatBool(pass)})
	for _, body := range k.bodies {
		var sum [2]int64
		gone := int64(-1)
		for i, y := range judgedYears {
			for _, d := range year(y) {
				level, ok := d.End.Levels[body]
				if !ok && gone < 0 {
					gone = d.Day
				}
				sum[i] += level
			}
		}
		pass := gone < 0 && abs64(sum[1]-sum[0]) <= islandLevelMM*n
		mean := func(s int64) string { return strconv.FormatFloat(float64(s)/float64(n), 'f', 1, 64) }
		diff := fmt.Sprintf("%+.0f mm", float64(sum[1]-sum[0])/float64(n))
		switch {
		case gone >= 0:
			v.fail("%s is gone at the end of day %d", body, gone)
			diff = ""
		case !pass:
			v.fail("%s: year 3 mean level %s mm is %s from year 2's %s mm, beyond ±%d mm", body, mean(sum[1]), diff, mean(sum[0]), islandLevelMM)
		}
		t.rows = append(t.rows, []string{"year-mean level (mm)", string(body), mean(sum[0]), mean(sum[1]), diff, strconv.FormatBool(pass)})
	}
	most := 0
	for _, d := range k.days {
		most = max(most, d.End.Missing)
	}
	t.rows = append(t.rows, []string{"most counted beds without a field sample", "island", strconv.Itoa(k.opening.Missing), strconv.Itoa(most), "", strconv.FormatBool(missing == 0)})
	return t, v
}

// repeat: verify-seasons' repeat criterion. Every day replays from its
// checkpoint to the next one's hash and cursor, and with -repeat every
// checkpoint of both runs is the same. Its mid-winter restart days are
// reported.
func (k islandCheck) repeat() (seasonTable, seasonVerdict) { return k.seasonCheck().repeat() }

// verdicts runs every criterion in report order: the gated verdicts with
// their tables, and the reported climate verdicts.
func (k islandCheck) verdicts() ([]seasonTable, []seasonVerdict, []seasonVerdict) {
	var tables []seasonTable
	var verdicts []seasonVerdict
	_, _, reported := k.climateTables()
	for _, check := range []func() (seasonTable, seasonVerdict){k.build, k.climate, k.species, k.spring, k.winter, k.flooding, k.stocks, k.repeat} {
		t, v := check()
		v.Passed = len(v.Failures) == 0
		if v.Failures == nil {
			v.Failures = []string{}
		}
		if t.name != "" {
			tables = append(tables, t)
		}
		verdicts = append(verdicts, v)
	}
	return tables, verdicts, reported
}
