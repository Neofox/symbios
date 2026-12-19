package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	c "symbios/generated/go/contracts"
)

// The four-season check of W2.1 (the design's "climate check"), as the
// Task 10 and Task 11 rulings settle it. verify-seasons reduces each
// replayed day to a seasonDay; the criteria here judge those series.
//
// A year is the manifest's yearLengthDays and its seasons are quarters:
// spring, summer, autumn and winter. Regions are the four weather quadrants
// in contract order. Years 2 and 3 are judged: year 1 grows out of the
// opening state and is reported only, except for losses, which are gated
// over the whole run. Means and precipitation shares pool years 2 and 3 per
// region; counts of days are judged per winter and per year.

// seasonBeds counts the open beds at one instant per weather region: those
// still dry (no body above them), those holding at least coverDustingMm of
// snow, those over soil, soil beds whose zone is frozen, and soil beds by
// root-zone fill (below 200‰, 200–900‰, above 900‰).
type seasonBeds struct {
	Open, Snow, Soil, Frozen, RootLow, RootMid, RootHigh [4]int
}

// seasonPool is a still pool (kind pool) at 12:00.
type seasonPool struct {
	ID     c.WaterBodyID
	Frozen bool
}

// plantDeath is one natural loss, with the plant as it stood at the soil
// step before (Known is false when it was not there yet). The plant is not
// in the records at the step of its death, so a stage or dormancy that
// changed in that step is not seen: a window of one soil step.
type plantDeath struct {
	Tick    c.Tick
	Owner   c.PlantKey
	Species c.Slug
	Cause   c.Slug
	Known   bool
	Stage   c.GrowthStage
	Dormant bool
	Limit   c.Slug
	Light   int64
}

type waterStocks struct{ SoilML, GroundwaterML, FiniteML, SnowML int64 }

// seasonDay is what the replay of one day measures. Instantaneous samples
// are taken from 00:00 to before the next 00:00, every weather step; what a
// soil step reports (balances, losses, germinations, plant states) belongs
// to the day in which the step ends, from after 00:00 through the next.
type seasonDay struct {
	Day int64
	// Air temperature (°C) per region: the sum of the day's samples, and the
	// largest in the afternoon window [12:00, 18:00).
	Samples, AfternoonSamples int
	AirSum, Afternoon         [4]float64
	// Rain and snow fallen in the day, mm (LabPrecipitationMM deltas).
	RainMM, SnowMM [4]int64
	Morning, Noon  seasonBeds // 06:00 and 12:00
	Pools          []seasonPool
	// Deciduous plants alive at 12:00, and how many of them are bare.
	DeciduousAlive, DeciduousBare int
	// Soil steps checked with CheckFieldBalances, and each failure.
	Steps      int
	Unbalanced []string
	// The most bare plants of a non-deciduous species at one step, the steps
	// with a fruiting fungus, germinations by species, natural losses and
	// each deciduous plant's bare/leafed changes.
	EvergreenBare, FruitingSteps int
	Germinated                   map[c.Slug]int
	Deaths                       []plantDeath
	Flips                        map[c.PlantKey]int
	Stocks                       waterStocks // at the day's end
	// The day's opening checkpoint: open beds under snow, frozen pools and
	// dormant plants; and whether the day replays to its next checkpoint.
	OpenSnow, FrozenPools, Dormant int
	Matched                        bool
	// Why the day's replay missed the next checkpoint, empty when it matched.
	Mismatch string
}

// seasonSpecies sorts the manifest's species: perennials, deciduous ones,
// annuals and the light-independent fungi (annual in mode, judged apart).
type seasonSpecies struct {
	Perennial, Deciduous, Annual, Fungus map[c.Slug]bool
}

func seasonSpeciesOf(m c.WorldManifest) seasonSpecies {
	s := seasonSpecies{map[c.Slug]bool{}, map[c.Slug]bool{}, map[c.Slug]bool{}, map[c.Slug]bool{}}
	for _, sp := range m.Vegetation.Species {
		switch {
		case sp.ReproductiveMode == "perennial":
			s.Perennial[sp.Slug] = true
		case sp.LightIndependent:
			s.Fungus[sp.Slug] = true
		default:
			s.Annual[sp.Slug] = true
		}
		if sp.Deciduous {
			s.Deciduous[sp.Slug] = true
		}
	}
	return s
}

// seasonCheck judges a run's days. refs are its checkpoints; twin, those of
// the -repeat run (nil without one).
type seasonCheck struct {
	days       []seasonDay
	year       int64 // days per year
	dayTicks   int64
	start      int64 // tick 0's time of day, in ticks
	species    seasonSpecies
	refs, twin []c.LabVegetationCheckpointRef
}

// seasonTable is one CSV of seasons-verify; seasonVerdict, one criterion.
type seasonTable struct {
	name   string
	header []string
	rows   [][]string
}

type seasonVerdict struct {
	Name     string   `json:"name"`
	Passed   bool     `json:"passed"`
	Failures []string `json:"failures"`
}

func (v *seasonVerdict) fail(format string, args ...any) {
	v.Failures = append(v.Failures, fmt.Sprintf(format, args...))
}

var judgedYears = []int64{2, 3}

// The rows' years: each judged year, then both pooled.
var seasonSpans = [][]int64{{2}, {3}, {2, 3}}

func spanLabel(years []int64) string {
	if len(years) == 2 {
		return "2-3"
	}
	return strconv.FormatInt(years[0], 10)
}

// regionNames are the weather regions in contract order.
var regionNames = func() (names [4]string) {
	for i, r := range c.WeatherRegionValues {
		names[i] = string(r)
	}
	return names
}()

// short fails v unless the run covers every judged day.
func (k seasonCheck) short(v *seasonVerdict) bool {
	if q := k.year / 4; q < minSeasonDays {
		v.fail("a season of %d days is too short: the check reads day %d of a season", q, minSeasonDays-1)
		return true
	}
	need := judgedYears[len(judgedYears)-1] * k.year
	if int64(len(k.days)) < need {
		v.fail("run ends after day %d; the check needs days 0–%d", len(k.days)-1, need-1)
		return true
	}
	return false
}

// season is quarter q of year y (1-based).
func (k seasonCheck) season(y int64, q int) []seasonDay {
	start := (y-1)*k.year + int64(q)*k.year/4
	return k.days[start : start+k.year/4]
}

func (k seasonCheck) seasons(years []int64, q int) []seasonDay {
	var out []seasonDay
	for _, y := range years {
		out = append(out, k.season(y, q)...)
	}
	return out
}

// seasonDayOf is the day of year y that is day n of season q.
func (k seasonCheck) seasonDayOf(y int64, q int, n int64) seasonDay {
	return k.days[(y-1)*k.year+int64(q)*k.year/4+n]
}

func percent(n, of int64) string {
	if of == 0 {
		return ""
	}
	return strconv.FormatFloat(float64(n)/float64(of), 'f', 3, 64)
}

func verdictCell(gated, pass bool) string {
	if !gated {
		return ""
	}
	return strconv.FormatBool(pass)
}

func celsius(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

// temperature: per region, years 2 and 3 pooled, spring and autumn means
// inside 4–16 °C, summer 22–26 °C and winter −6 to −1 °C, and summer
// afternoons (the 12:00–18:00 maximum) averaging 28–32 °C. Each winter has
// at least 10 days whose mean is below 0 °C. The means of each season's
// first and last three days (the ramp ends) are reported.
func (k seasonCheck) temperature() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "temperature", header: strings.Fields("region years season days meanAirC afternoonMaxC firstAirC lastAirC daysBelowZero gated pass")}
	v := seasonVerdict{Name: "temperature"}
	if k.short(&v) {
		return t, v
	}
	bands := [4][2]float64{{4, 16}, {22, 26}, {4, 16}, {-6, -1}}
	for _, d := range k.days[(judgedYears[0]-1)*k.year : judgedYears[len(judgedYears)-1]*k.year] {
		if d.Samples == 0 || d.AfternoonSamples == 0 {
			v.fail("day %d has no weather samples", d.Day)
			return t, v
		}
	}
	quarter := k.year / 4
	for r, region := range regionNames {
		for _, years := range seasonSpans {
			label := spanLabel(years)
			for q, name := range seasonNames {
				var mean, afternoon, first, last float64
				var nFirst, nLast, below int
				days := k.seasons(years, q)
				for i, d := range days {
					m := d.AirSum[r] / float64(d.Samples)
					mean += m
					afternoon += d.Afternoon[r]
					if n := int64(i) % quarter; n < 3 {
						first, nFirst = first+m, nFirst+1
					} else if n >= quarter-3 {
						last, nLast = last+m, nLast+1
					}
					if m < 0 {
						below++
					}
				}
				n := float64(len(days))
				mean, afternoon = mean/n, afternoon/n
				gated, pass := false, true
				if len(years) == 2 {
					gated = true
					if b := bands[q]; mean < b[0] || mean > b[1] {
						pass = false
						v.fail("%s years %s %s mean %.2f °C outside %g to %g °C", region, label, name, mean, b[0], b[1])
					}
					if q == 1 && (afternoon < 28 || afternoon > 32) {
						pass = false
						v.fail("%s years %s summer afternoon mean %.2f °C outside 28 to 32 °C", region, label, afternoon)
					}
				} else if q == 3 {
					gated = true
					if below < 10 {
						pass = false
						v.fail("%s year %s winter: %d days below 0 °C, need 10", region, label, below)
					}
				}
				t.rows = append(t.rows, []string{region, label, name, strconv.Itoa(len(days)), celsius(mean), celsius(afternoon),
					celsius(first / float64(nFirst)), celsius(last / float64(nLast)), strconv.Itoa(below), strconv.FormatBool(gated), verdictCell(gated, pass)})
			}
		}
	}
	return t, v
}

// precipitation: per region, years 2 and 3 pooled, summer gets at most 12%
// of the year, autumn the most and at least 40%, and snow is at least 80% of
// winter's precipitation. Each year's shares and spring's and winter's are
// reported.
func (k seasonCheck) precipitation() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "precipitation", header: strings.Fields("region years season precipitationMm snowMm share snowShare gated pass")}
	v := seasonVerdict{Name: "precipitation"}
	if k.short(&v) {
		return t, v
	}
	for r, region := range regionNames {
		for _, years := range seasonSpans {
			label, pooled := spanLabel(years), len(years) == 2
			var mm, snow [4]int64
			for q := range 4 {
				for _, d := range k.seasons(years, q) {
					mm[q] += d.RainMM[r] + d.SnowMM[r]
					snow[q] += d.SnowMM[r]
				}
			}
			total := mm[0] + mm[1] + mm[2] + mm[3]
			for q, name := range seasonNames {
				gated, pass := pooled && q != 0, true
				switch {
				case !gated:
				case total == 0:
					pass = false
					v.fail("%s years %s: no precipitation", region, label)
				case q == 1 && 100*mm[1] > 12*total:
					pass = false
					v.fail("%s years %s summer has %.1f%% of the year, need at most 12%%", region, label, 100*float64(mm[1])/float64(total))
				case q == 2 && 100*mm[2] < 40*total:
					pass = false
					v.fail("%s years %s autumn has %.1f%% of the year, need at least 40%%", region, label, 100*float64(mm[2])/float64(total))
				case q == 2 && mm[2] <= max(mm[0], mm[1], mm[3]):
					pass = false
					v.fail("%s years %s autumn has %.1f%% of the year but is not the wettest season (spring %d, summer %d, autumn %d, winter %d mm)", region, label, 100*float64(mm[2])/float64(total), mm[0], mm[1], mm[2], mm[3])
				case q == 3 && (mm[3] == 0 || 100*snow[3] < 80*mm[3]):
					pass = false
					v.fail("%s years %s winter: %d of %d mm as snow, need at least 80%%", region, label, snow[3], mm[3])
				}
				t.rows = append(t.rows, []string{region, label, name, strconv.FormatInt(mm[q], 10), strconv.FormatInt(snow[q], 10),
					percent(mm[q], total), percent(snow[q], mm[q]), strconv.FormatBool(gated), verdictCell(gated, pass)})
			}
			t.rows = append(t.rows, []string{region, label, "year", strconv.FormatInt(total, 10), strconv.FormatInt(snow[0]+snow[1]+snow[2]+snow[3], 10), "", "", "false", ""})
		}
	}
	return t, v
}

// snow: per region and judged year, at 12:00 at least 90% of the open beds
// hold snow on at least 10 winter days, and under 5% do on spring day 7.
func (k seasonCheck) snow() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "snow", header: strings.Fields("region year winterDays coveredDays springDay7 open snowy share pass")}
	v := seasonVerdict{Name: "snow"}
	if k.short(&v) {
		return t, v
	}
	for r, region := range regionNames {
		for _, y := range judgedYears {
			covered := 0
			winter := k.season(y, 3)
			for _, d := range winter {
				if b := d.Noon; b.Open[r] > 0 && 100*b.Snow[r] >= 90*b.Open[r] {
					covered++
				}
			}
			pass := true
			if covered < 10 {
				pass = false
				v.fail("%s year %d winter: %d days with at least 90%% of open beds under snow at 12:00, need 10", region, y, covered)
			}
			d7 := k.seasonDayOf(y, 0, 7)
			open, snowy := d7.Noon.Open[r], d7.Noon.Snow[r]
			if open == 0 || 100*snowy >= 5*open {
				pass = false
				v.fail("%s year %d spring day 7 (day %d): %d of %d open beds under snow at 12:00, need under 5%%", region, y, d7.Day, snowy, open)
			}
			t.rows = append(t.rows, []string{region, strconv.FormatInt(y, 10), strconv.Itoa(len(winter)), strconv.Itoa(covered), strconv.FormatInt(d7.Day, 10),
				strconv.Itoa(open), strconv.Itoa(snowy), percent(int64(snowy), int64(open)), strconv.FormatBool(pass)})
		}
	}
	return t, v
}

// ice: in each judged year, every still pool present at 12:00 on at least 8
// winter days is frozen on at least 8 of them, and every pool present at
// 12:00 on spring day 5 is thawed. Pools are known by body ID, so a
// transient pool counts while it is there. A winter needs a judged pool.
func (k seasonCheck) ice() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "ice", header: strings.Fields("year pool winterDaysPresent winterDaysFrozen judged springDay5 presentOnDay5 frozenOnDay5 pass")}
	v := seasonVerdict{Name: "ice"}
	if k.short(&v) {
		return t, v
	}
	for _, y := range judgedYears {
		present, frozen := map[c.WaterBodyID]int{}, map[c.WaterBodyID]int{}
		for _, d := range k.season(y, 3) {
			for _, p := range d.Pools {
				present[p.ID]++
				if p.Frozen {
					frozen[p.ID]++
				}
			}
		}
		d5 := k.seasonDayOf(y, 0, 5)
		at5 := map[c.WaterBodyID]bool{}
		ids := slices.Collect(maps.Keys(present))
		for _, p := range d5.Pools {
			at5[p.ID] = p.Frozen
			if _, ok := present[p.ID]; !ok {
				ids = append(ids, p.ID)
			}
		}
		slices.Sort(ids)
		judged := 0
		for _, id := range ids {
			isJudged := present[id] >= 8
			pass := true
			if isJudged {
				judged++
				if frozen[id] < 8 {
					pass = false
					v.fail("year %d %s: frozen on %d of %d winter days present at 12:00, need 8", y, id, frozen[id], present[id])
				}
			}
			ice, on5 := at5[id]
			if on5 && ice {
				pass = false
				v.fail("year %d %s frozen at 12:00 on spring day 5 (day %d)", y, id, d5.Day)
			}
			t.rows = append(t.rows, []string{strconv.FormatInt(y, 10), string(id), strconv.Itoa(present[id]), strconv.Itoa(frozen[id]), strconv.FormatBool(isJudged),
				strconv.FormatInt(d5.Day, 10), strconv.FormatBool(on5), strconv.FormatBool(on5 && ice), strconv.FormatBool(pass)})
		}
		if judged == 0 {
			v.fail("year %d: no still pool present on 8 winter days", y)
		}
	}
	return t, v
}

// ground: per region and judged year, at least 80% of the open soil beds'
// zones are frozen at 06:00 on at least 8 winter days, and at most 20% at
// 12:00 on spring day 7.
func (k seasonCheck) ground() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "ground", header: strings.Fields("region year winterDays frozenMornings springDay7 soil frozen share pass")}
	v := seasonVerdict{Name: "ground"}
	if k.short(&v) {
		return t, v
	}
	for r, region := range regionNames {
		for _, y := range judgedYears {
			mornings := 0
			winter := k.season(y, 3)
			for _, d := range winter {
				if b := d.Morning; b.Soil[r] > 0 && 100*b.Frozen[r] >= 80*b.Soil[r] {
					mornings++
				}
			}
			pass := true
			if mornings < 8 {
				pass = false
				v.fail("%s year %d winter: %d mornings with at least 80%% of open soil frozen at 06:00, need 8", region, y, mornings)
			}
			d7 := k.seasonDayOf(y, 0, 7)
			soil, frozen := d7.Noon.Soil[r], d7.Noon.Frozen[r]
			if soil == 0 || 100*frozen > 20*soil {
				pass = false
				v.fail("%s year %d spring day 7 (day %d): %d of %d open soil beds frozen at 12:00, need at most 20%%", region, y, d7.Day, frozen, soil)
			}
			t.rows = append(t.rows, []string{region, strconv.FormatInt(y, 10), strconv.Itoa(len(winter)), strconv.Itoa(mornings), strconv.FormatInt(d7.Day, 10),
				strconv.Itoa(soil), strconv.Itoa(frozen), percent(int64(frozen), int64(soil)), strconv.FormatBool(pass)})
		}
	}
	return t, v
}

// drying: per region, over the summer bed-days of years 2 and 3 pooled, the
// 12:00 root zone of the open soil beds is in 200–900‰ on at least 60% and
// below 200‰ on under 5%. Single years, year 1 included, are reported.
func (k seasonCheck) drying() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "drying", header: strings.Fields("region years bedDays below200 in200to900 above900 inShare belowShare gated pass")}
	v := seasonVerdict{Name: "drying"}
	if k.short(&v) {
		return t, v
	}
	for r, region := range regionNames {
		for _, years := range append([][]int64{{1}}, seasonSpans...) {
			label, gated := spanLabel(years), len(years) == 2
			var low, mid, high int64
			for _, d := range k.seasons(years, 1) {
				low, mid, high = low+int64(d.Noon.RootLow[r]), mid+int64(d.Noon.RootMid[r]), high+int64(d.Noon.RootHigh[r])
			}
			all, pass := low+mid+high, true
			if gated {
				if all == 0 || 100*mid < 60*all {
					pass = false
					v.fail("%s years %s: %.1f%% of summer bed-days in 200–900‰ at 12:00, need 60%%", region, label, 100*float64(mid)/float64(max(1, all)))
				}
				if all == 0 || 100*low >= 5*all {
					pass = false
					v.fail("%s years %s: %.1f%% of summer bed-days below 200‰ at 12:00, need under 5%%", region, label, 100*float64(low)/float64(max(1, all)))
				}
			}
			t.rows = append(t.rows, []string{region, label, strconv.FormatInt(all, 10), strconv.FormatInt(low, 10), strconv.FormatInt(mid, 10),
				strconv.FormatInt(high, 10), percent(mid, all), percent(low, all), strconv.FormatBool(gated), verdictCell(gated, pass)})
		}
	}
	return t, v
}

// water: CheckFieldBalances holds at every soil step of the run, and the
// stocks do not drift. The soil water and groundwater at the end of year 3
// (day 179) are within ±10% of the end of year 2 (day 119). Finite water
// is judged on year means: the mean of year 3's day-end stocks within ±10%
// of year 2's. Pools drain to their lips and refill within a year, so one
// day's stock swings with the last rains; its end-of-year change is
// reported. Snow is judged at the end of summer (days 89 and 149), where it
// must be zero in both years: nothing carried over. The end-of-winter
// snowpack follows that winter's snowfall, which is weather, so it is
// reported.
func (k seasonCheck) water() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "water", header: strings.Fields("measure value reference detail gated pass")}
	v := seasonVerdict{Name: "water"}
	if k.short(&v) {
		return t, v
	}
	steps, unbalanced, bare := 0, 0, 0
	first := ""
	for _, d := range k.days {
		steps += d.Steps
		unbalanced += len(d.Unbalanced)
		if d.Steps == 0 {
			bare++
			v.fail("balance: day %d has no soil step checked", d.Day)
		}
		for _, u := range d.Unbalanced {
			if first == "" {
				first = u
			}
			v.fail("balance: %s", u)
		}
	}
	t.rows = append(t.rows, []string{"balance", strconv.Itoa(steps), "", balanceDetail(unbalanced, bare, first), "true", strconv.FormatBool(unbalanced == 0 && bare == 0 && steps > 0)})
	a, b := k.days[2*k.year-1], k.days[3*k.year-1]
	stock := func(name string, y2, y3 int64, gated bool) {
		change := y3 - y2
		pass := 10*max(change, -change) <= y2
		detail := fmt.Sprintf("days %d and %d", b.Day, a.Day)
		if y2 > 0 {
			detail = fmt.Sprintf("%+.1f%%, %s", 100*float64(change)/float64(y2), detail)
		}
		if gated && !pass {
			v.fail("%s: day %d ends with %d mL, day %d with %d mL (%s), need within ±10%%", name, b.Day, y3, a.Day, y2, detail)
		}
		t.rows = append(t.rows, []string{name, strconv.FormatInt(y3, 10), strconv.FormatInt(y2, 10), detail, strconv.FormatBool(gated), verdictCell(gated, pass)})
	}
	stock("soilMl", a.Stocks.SoilML, b.Stocks.SoilML, true)
	stock("groundwaterMl", a.Stocks.GroundwaterML, b.Stocks.GroundwaterML, true)
	// Finite water: the sums of each year's day-end stocks, compared
	// exactly; the table shows their means.
	var sum [2]int64
	for y := range sum {
		for _, d := range k.days[int64(y+1)*k.year : int64(y+2)*k.year] {
			sum[y] += d.Stocks.FiniteML
		}
	}
	change := sum[1] - sum[0]
	pass := 10*max(change, -change) <= sum[0]
	y2, y3 := k.days[k.year].Day, k.days[2*k.year].Day
	detail := fmt.Sprintf("year means, days %d–%d and %d–%d", y3, b.Day, y2, a.Day)
	if sum[0] > 0 {
		detail = fmt.Sprintf("%+.1f%%, %s", 100*float64(change)/float64(sum[0]), detail)
	}
	if !pass {
		v.fail("finiteMl: year 3's day-end stocks average %d mL, year 2's %d mL (%s), need within ±10%%", sum[1]/k.year, sum[0]/k.year, detail)
	}
	t.rows = append(t.rows, []string{"finiteMl", strconv.FormatInt(sum[1]/k.year, 10), strconv.FormatInt(sum[0]/k.year, 10), detail, "true", verdictCell(true, pass)})
	stock("finiteMlEndOfYear", a.Stocks.FiniteML, b.Stocks.FiniteML, false)
	stock("snowMlEndOfWinter", a.Stocks.SnowML, b.Stocks.SnowML, false)
	// The last day of each judged summer.
	a, b = k.seasonDayOf(2, 1, k.year/4-1), k.seasonDayOf(3, 1, k.year/4-1)
	for _, d := range []seasonDay{a, b} {
		if d.Stocks.SnowML != 0 {
			v.fail("snowMl: %d mL of snow at the end of summer (day %d), need none", d.Stocks.SnowML, d.Day)
		}
	}
	t.rows = append(t.rows, []string{"snowMlEndOfSummer", strconv.FormatInt(b.Stocks.SnowML, 10), strconv.FormatInt(a.Stocks.SnowML, 10),
		fmt.Sprintf("days %d and %d, need 0", b.Day, a.Day), "true", strconv.FormatBool(a.Stocks.SnowML == 0 && b.Stocks.SnowML == 0)})
	return t, v
}

// balanceDetail is the water table's balance row detail.
func balanceDetail(unbalanced, noStep int, first string) string {
	detail := fmt.Sprintf("%d unbalanced %s", unbalanced, first)
	if noStep > 0 {
		detail = fmt.Sprintf("%s, %d days with no soil step", strings.TrimSpace(detail), noStep)
	}
	return detail
}

// The plant measures. Losses are judged over the whole run, leaf state,
// annual return and fungi in the judged years; the rest is reported.
const (
	lossColdFrost  = "perennial cold deaths"
	lossDormant    = "perennials starved while dormant"
	lossWinter     = "plants starved on a winter day"
	lossGrown      = "perennials starved past the sprout stage"
	lossSprouts    = "awake perennial sprouts starved outside winter"
	lossAnnualCold = "annual cold deaths"
	lossFungusCold = "fungus cold deaths"
	lossHeat       = "heat deaths"
)

// plants:
//   - gated over every year: no perennial, at any stage, withers of cold
//     (the kernel's only cold cause is "cold", frost included); no perennial starves
//     while dormant, or past the sprout stage; no plant starves on a winter
//     day; no plant of a non-deciduous species is ever bare;
//   - gated in years 2 and 3: every deciduous plant alive at 12:00 is bare on
//     autumn's last day and leafed on summer day 7; every annual species
//     germinates on spring days 0–14; a fungus reaches fruiting;
//   - reported: awake perennial sprouts starved outside winter (with their
//     limiting factor), annual and fungus cold deaths, heat deaths, losses by
//     species and cause, and the most flips of one deciduous plant.
func (k seasonCheck) plants() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "plants", header: strings.Fields("measure year subject value detail gated pass")}
	v := seasonVerdict{Name: "plants"}
	if k.short(&v) {
		return t, v
	}
	years := judgedYears[len(judgedYears)-1]
	found, causes := k.losses()
	k.lossRows(&t, &v, found, map[string]bool{lossColdFrost: true, lossDormant: true, lossWinter: true, lossGrown: true})
	quarter := k.year / 4
	for y := int64(1); y <= years; y++ {
		gated := y >= judgedYears[0]
		label := strconv.FormatInt(y, 10)
		// Bare on autumn's last day; leafed on summer day 7.
		for _, leaf := range []struct {
			measure string
			day     seasonDay
			bare    bool
		}{
			{"deciduous bare at 12:00 on autumn's last day", k.seasonDayOf(y, 2, quarter-1), true},
			{"deciduous leafed at 12:00 on summer day 7", k.seasonDayOf(y, 1, 7), false},
		} {
			d := leaf.day
			n := d.DeciduousAlive - d.DeciduousBare
			word := "leafed"
			if leaf.bare {
				n, word = d.DeciduousBare, "bare"
			}
			pass := d.DeciduousAlive > 0 && n == d.DeciduousAlive
			if gated && d.DeciduousAlive == 0 {
				v.fail("year %d: no deciduous plant alive at 12:00 on day %d to be %s", y, d.Day, word)
			} else if gated && !pass {
				v.fail("year %d: %d of %d deciduous plants %s at 12:00 on day %d, need all", y, n, d.DeciduousAlive, word, d.Day)
			}
			t.rows = append(t.rows, []string{leaf.measure, label, "deciduous", fmt.Sprintf("%d/%d", n, d.DeciduousAlive), "day " + strconv.FormatInt(d.Day, 10), strconv.FormatBool(gated), verdictCell(gated, pass)})
		}
		var evergreen, fruiting, flips int
		germinated := map[c.Slug]int{}
		perPlant := map[c.PlantKey]int{}
		for _, d := range k.days[(y-1)*k.year : y*k.year] {
			evergreen = max(evergreen, d.EvergreenBare)
			if d.FruitingSteps > 0 {
				fruiting++
			}
			for id, n := range d.Flips {
				perPlant[id] += n
				flips = max(flips, perPlant[id])
			}
			if d.Day%k.year < quarter {
				for sp, n := range d.Germinated {
					germinated[sp] += n
				}
			}
		}
		if evergreen > 0 {
			v.fail("year %d: %d evergreen plants bare at one step", y, evergreen)
		}
		t.rows = append(t.rows, []string{"evergreen plants bare at one step", label, "", strconv.Itoa(evergreen), "", "true", verdictCell(true, evergreen == 0)})
		for _, sp := range slices.Sorted(maps.Keys(k.species.Annual)) {
			n := germinated[sp]
			if gated && n == 0 {
				v.fail("year %d: %s did not germinate on spring days 0–14", y, sp)
			}
			t.rows = append(t.rows, []string{"germinations on spring days 0-14", label, string(sp), strconv.Itoa(n), "", strconv.FormatBool(gated), verdictCell(gated, n > 0)})
		}
		if gated && fruiting == 0 {
			v.fail("year %d: no fungus reached fruiting", y)
		}
		t.rows = append(t.rows, []string{"days with a fruiting fungus", label, "", strconv.Itoa(fruiting), "", strconv.FormatBool(gated), verdictCell(gated, fruiting > 0)})
		t.rows = append(t.rows, []string{"most bare/leafed flips of one deciduous plant", label, "", strconv.Itoa(flips), fmt.Sprintf("%d plants flipped", len(perPlant)), "false", ""})
	}
	causeRows(&t, causes)
	return t, v
}

// lossKey is one loss measure, or one species/cause pair, in one year.
type lossKey struct {
	measure string
	year    int64
}

// losses classes every natural loss of the run by the plant measures, with
// a line of text for each, and counts losses by species and cause, per
// year. A winter day is one of the year's last quarter.
func (k seasonCheck) losses() (found map[lossKey][]string, causes map[lossKey]int) {
	found, causes = map[lossKey][]string{}, map[lossKey]int{}
	for _, d := range k.days {
		year, winter := d.Day/k.year+1, d.Day%k.year >= 3*k.year/4
		for _, x := range d.Deaths {
			perennial, starved := k.species.Perennial[x.Species], x.Cause == "starvation"
			stage := x.Stage
			if !x.Known {
				stage = "new"
			}
			text := fmt.Sprintf("day %.1f %s %s %s dormant %t limit %s light %d", float64(int64(x.Tick)+k.start)/float64(k.dayTicks), x.Species, x.Owner, stage, x.Dormant, x.Limit, x.Light)
			add := func(m string) { found[lossKey{m, year}] = append(found[lossKey{m, year}], text) }
			if perennial && x.Cause == "cold" {
				add(lossColdFrost)
			}
			if perennial && starved && x.Dormant {
				add(lossDormant)
			}
			if starved && winter {
				add(lossWinter)
			}
			grown := x.Known && x.Stage != "sprout" && x.Stage != "seed"
			if perennial && starved && grown {
				add(lossGrown)
			}
			if perennial && starved && !x.Dormant && !grown && !winter {
				add(lossSprouts)
			}
			if x.Cause == "cold" && k.species.Annual[x.Species] {
				add(lossAnnualCold)
			}
			if x.Cause == "cold" && k.species.Fungus[x.Species] {
				add(lossFungusCold)
			}
			if x.Cause == "heat" {
				add(lossHeat)
			}
			causes[lossKey{string(x.Species) + "/" + string(x.Cause), year}]++
		}
	}
	return found, causes
}

// lossRows adds a row per loss measure and year, every year of the run,
// failing v for each gated measure with a loss.
func (k seasonCheck) lossRows(t *seasonTable, v *seasonVerdict, found map[lossKey][]string, gated map[string]bool) {
	for _, m := range []string{lossColdFrost, lossDormant, lossWinter, lossGrown, lossSprouts, lossAnnualCold, lossFungusCold, lossHeat} {
		for y := int64(1); y <= judgedYears[len(judgedYears)-1]; y++ {
			list := found[lossKey{m, y}]
			pass := len(list) == 0
			if gated[m] && !pass {
				v.fail("year %d: %d %s: %s", y, len(list), m, strings.Join(list[:min(5, len(list))], "; "))
			}
			t.rows = append(t.rows, []string{m, strconv.FormatInt(y, 10), "", strconv.Itoa(len(list)), strings.Join(list, "; "), strconv.FormatBool(gated[m]), verdictCell(gated[m], pass)})
		}
	}
}

// causeRows adds the reported losses by year, species and cause.
func causeRows(t *seasonTable, causes map[lossKey]int) {
	for _, kk := range slices.SortedFunc(maps.Keys(causes), func(a, b lossKey) int {
		if a.year != b.year {
			return int(a.year - b.year)
		}
		return strings.Compare(a.measure, b.measure)
	}) {
		t.rows = append(t.rows, []string{"losses", strconv.FormatInt(kk.year, 10), kk.measure, strconv.Itoa(causes[kk]), "", "false", ""})
	}
}

// repeat: every day replays from its checkpoint to the next one's hash and
// cursor, and with -repeat every checkpoint of both runs is the same.
func (k seasonCheck) repeat() (seasonTable, seasonVerdict) {
	t := seasonTable{name: "repeat", header: strings.Fields("tick day hash replayMatched openSnowBeds frozenPools dormantPlants midWinterRestart repeatHash repeatEqual")}
	v := seasonVerdict{Name: "repeat"}
	restart := map[int64]bool{}
	for _, d := range k.restartDays() {
		restart[d] = true
	}
	if k.twin != nil && len(k.twin) != len(k.refs) {
		v.fail("the repeat run has %d checkpoints, this run %d", len(k.twin), len(k.refs))
	}
	for i, ref := range k.refs {
		row := []string{strconv.FormatInt(int64(ref.Tick), 10), strconv.FormatInt((int64(ref.Tick)+k.start)/k.dayTicks, 10), string(ref.Hash), "", "", "", "", "", "", ""}
		if i < len(k.days) {
			d := k.days[i]
			if !d.Matched {
				why := ""
				if d.Mismatch != "" {
					why = ": " + d.Mismatch
				}
				v.fail("day %d does not replay to the checkpoint at tick %d%s", d.Day, k.refs[i+1].Tick, why)
			}
			row[3], row[4], row[5], row[6] = strconv.FormatBool(d.Matched), strconv.Itoa(d.OpenSnow), strconv.Itoa(d.FrozenPools), strconv.Itoa(d.Dormant)
			row[7] = strconv.FormatBool(restart[d.Day])
		}
		if k.twin != nil && i < len(k.twin) {
			o := k.twin[i]
			same := o.Tick == ref.Tick && o.Hash == ref.Hash && o.EventCursor == ref.EventCursor
			if !same {
				v.fail("the repeat run differs at tick %d", ref.Tick)
			}
			row[8], row[9] = string(o.Hash), strconv.FormatBool(same)
		}
		t.rows = append(t.rows, row)
	}
	return t, v
}

// restartDays are the winter days whose opening checkpoint holds snow on
// open land, a frozen pool and a dormant plant, and which replay to their
// next checkpoint: restarts in mid-winter that reproduce the run.
func (k seasonCheck) restartDays() []int64 {
	var out []int64
	for _, d := range k.days {
		if d.Day%k.year >= 3*k.year/4 && d.OpenSnow > 0 && d.FrozenPools > 0 && d.Dormant > 0 && d.Matched {
			out = append(out, d.Day)
		}
	}
	return out
}

// restart: at least one such winter day (its rows are in repeat.csv).
func (k seasonCheck) restart() (seasonTable, seasonVerdict) {
	v := seasonVerdict{Name: "restart"}
	if len(k.restartDays()) == 0 {
		v.fail("no winter day starts from a checkpoint with snow on open land, a frozen pool and a dormant plant and replays to the next")
	}
	return seasonTable{}, v
}

// verdicts runs every criterion in report order.
func (k seasonCheck) verdicts() ([]seasonTable, []seasonVerdict) {
	var tables []seasonTable
	var verdicts []seasonVerdict
	for _, check := range []func() (seasonTable, seasonVerdict){k.temperature, k.precipitation, k.snow, k.ice, k.ground, k.drying, k.water, k.plants, k.repeat, k.restart} {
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
	return tables, verdicts
}
