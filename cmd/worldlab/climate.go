package main

import (
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// The climate table steps the production kernel on a small plot of a world's
// rules and measures each weather region's seasons. Weather is regional and
// never reads the terrain, so the plot is an open sea over stone: it stores
// no water and keeps the run cheap. Days are calendar days of the world's
// clock (a partial first day counts); seasons are quarters of the year,
// day of year / (yearLengthDays / 4): spring, summer, autumn, winter.

var seasonNames = [4]string{"spring", "summer", "autumn", "winter"}

// climateSeason sums one season of one region. Daily values are in °C: a
// day's mean is the mean of its weather samples, its afternoon the largest
// sample from 12:00 to before 18:00. Precipitation is the regional depth
// of LabPrecipitationMM, rain and snow, in whole mm.
type climateSeason struct {
	Days, DaysBelowZero     int
	AirSum, AfternoonSum    float64
	FirstSum, LastSum       float64 // the first and the last three days' means
	FirstDays, LastDays     int
	HumiditySum             float64 // daily mean relative humidity, %
	MinAirC                 float64
	PrecipitationMM, SnowMM int64
}

func (s climateSeason) MeanAirC() float64      { return s.AirSum / float64(max(1, s.Days)) }
func (s climateSeason) AfternoonMaxC() float64 { return s.AfternoonSum / float64(max(1, s.Days)) }
func (s climateSeason) FirstAirC() float64     { return s.FirstSum / float64(max(1, s.FirstDays)) }
func (s climateSeason) LastAirC() float64      { return s.LastSum / float64(max(1, s.LastDays)) }
func (s climateSeason) HumidityPct() float64   { return s.HumiditySum / float64(max(1, s.Days)) }

func (s *climateSeason) add(o climateSeason) {
	if s.Days == 0 || o.MinAirC < s.MinAirC {
		s.MinAirC = o.MinAirC
	}
	s.Days += o.Days
	s.DaysBelowZero += o.DaysBelowZero
	s.AirSum += o.AirSum
	s.AfternoonSum += o.AfternoonSum
	s.FirstSum += o.FirstSum
	s.LastSum += o.LastSum
	s.FirstDays += o.FirstDays
	s.LastDays += o.LastDays
	s.HumiditySum += o.HumiditySum
	s.PrecipitationMM += o.PrecipitationMM
	s.SnowMM += o.SnowMM
}

type climateYear struct{ Seasons [4]climateSeason }

func (y climateYear) PrecipitationMM() int64 {
	var total int64
	for _, s := range y.Seasons {
		total += s.PrecipitationMM
	}
	return total
}

type climateRegion struct {
	Region c.WeatherRegion
	Years  []climateYear
}

// climateDay accumulates one region's samples of one calendar day.
type climateDay struct {
	day                    int64
	samples                int
	air, humidity          float64
	afternoon, low         float64
	afternoonSeen          bool
	rainMM, snowMM         int64
	lastRain, lastSnow     int64
	seenPrecipitationStart bool
}

// climateTable measures years whole years of the world in dir under seed.
func climateTable(dir string, seed int64, years int) ([]climateRegion, error) {
	if years < 1 {
		return nil, errors.New("climate needs at least one year")
	}
	// −8, −2, −8 blocks: on the patch grid for a winter manifest.
	l, err := newPlotFrom(dir, "climate", 16, 16, 16, c.Vec3{X: -4, Y: -1, Z: -4})
	if err != nil {
		return nil, err
	}
	l.manifest.Seed = seed
	l.manifest.Placement.Min = c.BlockPos{X: 1, Y: 1, Z: 1}
	l.manifest.Geology = nil
	l.manifest.Vegetation.SeedLots = []c.SeedLot{}
	for z := range 16 {
		for x := range 16 {
			l.column(x, 1, z, "stone")
		}
	}
	l.water("wb_sea", c.WaterBodyKindSea, 0, 2, 0, 16, 16, 375)
	d, err := l.build()
	if err != nil {
		return nil, err
	}
	clock, cl := d.Manifest.Clock, d.Manifest.Climate
	if cl.YearLengthDays%4 != 0 {
		return nil, fmt.Errorf("climate: a %d-day year has no whole seasons", cl.YearLengthDays)
	}
	offset := int64(math.Round(clock.StartTimeOfDay * float64(clock.DayLengthMillis)))
	dayOf := func(t c.Tick) int64 { return (int64(t)*clock.StepMillis + offset) / clock.DayLengthMillis }
	days := int64(years) * cl.YearLengthDays
	// Run to the first tick of day `days`, which closes the last day.
	end := c.Tick((days*clock.DayLengthMillis - offset + clock.StepMillis - 1) / clock.StepMillis)

	out := make([]climateRegion, len(c.WeatherRegionValues))
	for i, r := range c.WeatherRegionValues {
		out[i] = climateRegion{Region: r, Years: make([]climateYear, years)}
	}
	current := make([]climateDay, len(out))
	for i := range current {
		current[i].day = -1
	}
	seasonDays := cl.YearLengthDays / 4
	finish := func(i int, cd climateDay) {
		if cd.samples == 0 || cd.day >= days {
			return
		}
		y, doy := cd.day/cl.YearLengthDays, cd.day%cl.YearLengthDays
		s := &out[i].Years[y].Seasons[doy/seasonDays]
		mean := cd.air / float64(cd.samples)
		day := climateSeason{Days: 1, AirSum: mean, HumiditySum: cd.humidity / float64(cd.samples), MinAirC: cd.low,
			PrecipitationMM: cd.rainMM + cd.snowMM, SnowMM: cd.snowMM}
		if cd.afternoonSeen {
			day.AfternoonSum = cd.afternoon
		} else {
			day.AfternoonSum = mean
		}
		if mean < 0 {
			day.DaysBelowZero = 1
		}
		if k := doy % seasonDays; k < 3 {
			day.FirstSum, day.FirstDays = mean, 1
		} else if k >= seasonDays-3 {
			day.LastSum, day.LastDays = mean, 1
		}
		s.add(day)
	}
	var cadence c.Tick
	_, err = runtime.RunLab(d, end, func() time.Time { return time.Unix(0, 0) }, func(s *world.State, _ []c.WorldEvent) error {
		if cadence == 0 {
			cadence = c.Tick((world.WeatherSystem{}).Cadence(s))
		}
		if s.Tick%cadence != 0 && s.Tick != end {
			return nil
		}
		day := dayOf(s.Tick)
		sky := s.CelestialAt(s.Tick)
		rain, snow := s.LabPrecipitationMM()
		for i, region := range c.WeatherRegionValues {
			cd := &current[i]
			// Precipitation since the last sample fell on that sample's day.
			if cd.seenPrecipitationStart {
				cd.rainMM += rain[i] - cd.lastRain
				cd.snowMM += snow[i] - cd.lastSnow
			}
			cd.lastRain, cd.lastSnow, cd.seenPrecipitationStart = rain[i], snow[i], true
			if day != cd.day {
				finish(i, *cd)
				*cd = climateDay{day: day, lastRain: rain[i], lastSnow: snow[i], seenPrecipitationStart: true}
			}
			if day >= days {
				continue
			}
			env, ok := s.EnvironmentForRegion(region)
			if !ok {
				return fmt.Errorf("climate: no weather for %s", region)
			}
			var air, humidity float64
			for _, v := range env.Variables {
				switch v.Variable {
				case c.EnvironmentVariableAirTemperature:
					air = v.Value
				case c.EnvironmentVariableHumidity:
					humidity = v.Value
				}
			}
			if cd.samples == 0 || air < cd.low {
				cd.low = air
			}
			cd.samples++
			cd.air += air
			cd.humidity += humidity
			if sky.DayFraction >= 0.5 && sky.DayFraction < 0.75 && (!cd.afternoonSeen || air > cd.afternoon) {
				cd.afternoon, cd.afternoonSeen = air, true
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range current {
		finish(i, current[i])
	}
	return out, nil
}

// runClimate is `worldlab climate -world DIR -seed N -years N -out FILE`.
func runClimate(args []string, progress io.Writer) error {
	f := flag.NewFlagSet("climate", flag.ContinueOnError)
	f.SetOutput(progress)
	dir := f.String("world", "worlds/seasonlab", "world directory whose rules to measure")
	seed := f.Int64("seed", 20261207, "weather seed")
	years := f.Int("years", 3, "whole years to run")
	outPath := f.String("out", "", "new CSV file")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *outPath == "" || *years < 1 || *seed < 0 || *seed > 1<<53-1 {
		return errors.New("climate requires -world DIR -seed N -years N (at least 1) -out NEW_FILE")
	}
	file, err := os.OpenFile(*outPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		return err
	}
	start := time.Now()
	table, err := climateTable(*dir, *seed, *years)
	if err == nil {
		err = writeClimate(file, table)
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, os.Remove(*outPath))
	}
	_, err = fmt.Fprintf(progress, "climate %s seed %d: %d years in %s\n", *dir, *seed, *years, time.Since(start).Round(time.Second))
	return err
}

// writeClimate writes one row per region, year and season, a year row with
// the annual total, and for runs of two or more years the same rows pooled
// over years 2 to the last, labelled "2-N".
func writeClimate(out io.Writer, table []climateRegion) error {
	w := csv.NewWriter(out)
	if err := w.Write([]string{"region", "year", "season", "days", "meanAirC", "firstAirC", "lastAirC", "afternoonMaxC", "minAirC",
		"daysBelowZero", "meanHumidityPct", "precipitationMm", "snowMm", "precipitationShare", "snowShare"}); err != nil {
		return err
	}
	number := func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
	rows := func(region c.WeatherRegion, label string, y climateYear) error {
		total := y.PrecipitationMM()
		for q, s := range y.Seasons {
			share, snow := 0.0, 0.0
			if total > 0 {
				share = float64(s.PrecipitationMM) / float64(total)
			}
			if s.PrecipitationMM > 0 {
				snow = float64(s.SnowMM) / float64(s.PrecipitationMM)
			}
			if err := w.Write([]string{string(region), label, seasonNames[q], strconv.Itoa(s.Days), number(s.MeanAirC()), number(s.FirstAirC()),
				number(s.LastAirC()), number(s.AfternoonMaxC()), number(s.MinAirC), strconv.Itoa(s.DaysBelowZero), number(s.HumidityPct()),
				strconv.FormatInt(s.PrecipitationMM, 10), strconv.FormatInt(s.SnowMM, 10), number(share), number(snow)}); err != nil {
				return err
			}
		}
		var all climateSeason
		for _, s := range y.Seasons {
			all.add(s)
		}
		return w.Write([]string{string(region), label, "year", strconv.Itoa(all.Days), number(all.MeanAirC()), "", "", number(all.AfternoonMaxC()),
			number(all.MinAirC), strconv.Itoa(all.DaysBelowZero), number(all.HumidityPct()), strconv.FormatInt(total, 10),
			strconv.FormatInt(all.SnowMM, 10), "1.00", number(float64(all.SnowMM) / float64(max(1, total)))})
	}
	for _, r := range table {
		for i, y := range r.Years {
			if err := rows(r.Region, strconv.Itoa(i+1), y); err != nil {
				return err
			}
		}
		if n := len(r.Years); n >= 2 {
			var pooled climateYear
			for _, y := range r.Years[1:] {
				for q := range pooled.Seasons {
					pooled.Seasons[q].add(y.Seasons[q])
				}
			}
			if err := rows(r.Region, fmt.Sprintf("2-%d", n), pooled); err != nil {
				return err
			}
		}
	}
	w.Flush()
	return w.Error()
}
