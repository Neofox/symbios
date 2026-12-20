package main

import (
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"sync"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// verify-seasons is the independent four-season check (W2.1) of a seasons
// recording, `worldlab vegetation -case seasons -seed S -out DIR`. It reads
// the recording's report and checkpoints only, never its CSVs. It rebuilds
// the case from the installed world, requires the report's identity to
// match it, and replays every recorded day from its checkpoint with the
// kernel, in parallel across days. Each replay must reach the next
// checkpoint's tick, cursor and hash. A replay samples the weather at each
// weather step and the open land, still pools and plants at each soil step
// (the two share a cadence); seasons_criteria.go judges what they measured.
// The CSVs and summary.json go to DIR/single/seasons-verify, inside the arm
// so verify-vegetation still reads DIR.

// verifySeasons checks the seasons recording in dir. With repeat, a second
// recording of the same seed must have the same checkpoints.
func verifySeasons(dir, repeat string) error { return checkSeasons(dir, repeat, io.Discard, 0) }

// runVerifySeasons is `worldlab verify-seasons -out DIR [-repeat DIR2]`.
func runVerifySeasons(args []string, progress io.Writer) error {
	f := flag.NewFlagSet("verify-seasons", flag.ContinueOnError)
	f.SetOutput(progress)
	dir := f.String("out", "", "a seasons recording: the -out DIR of worldlab vegetation -case seasons")
	repeat := f.String("repeat", "", "optional second recording of the same seed")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *dir == "" || f.NArg() != 0 {
		return errors.New("verify-seasons requires -out DIR [-repeat DIR2]")
	}
	return checkSeasons(*dir, *repeat, progress, 0)
}

func checkSeasons(dir, repeat string, progress io.Writer, maxDayWorkers int) error {
	run, refs, err := openSeasonsRun(dir)
	if err != nil {
		return err
	}
	run.maxDayWorkers = maxDayWorkers
	out := filepath.Join(run.dir, "seasons-verify")
	if err := checkSummaryPath(out); err != nil {
		return err
	}
	var twin []c.LabVegetationCheckpointRef
	if repeat != "" {
		if twin, err = repeatCheckpoints(run, repeat, openSeasonsRun); err != nil {
			return err
		}
	}
	open, err := seasonsOpenLand(run.data)
	if err != nil {
		return err
	}
	days, err := replaySeasons(run, refs, open, progress)
	if err != nil {
		return err
	}
	k := seasonCheck{days: days, year: run.data.Manifest.Climate.YearLengthDays, dayTicks: int64(run.day),
		species: seasonSpeciesOf(run.data.Manifest), refs: refs, twin: twin}
	tables, verdicts := k.verdicts()
	if err := writeSeasons(out, run, k, tables, verdicts, repeat); err != nil {
		return err
	}
	var failed []error
	for _, v := range verdicts {
		if v.Passed {
			continue
		}
		listed := v.Failures[:min(3, len(v.Failures))]
		more := ""
		if n := len(v.Failures) - len(listed); n > 0 {
			more = fmt.Sprintf(" (%d more in summary.json)", n)
		}
		failed = append(failed, fmt.Errorf("%s: %s%s", v.Name, strings.Join(listed, "; "), more))
	}
	if _, err := fmt.Fprintf(progress, "verify-seasons: %d days replayed, %d of %d criteria pass, wrote %s\n", len(days), len(verdicts)-len(failed), len(verdicts), out); err != nil {
		return err
	}
	return seasonalJudgment("seasons", verdicts, errors.Join(failed...))
}

// openSeasonsRun rebuilds the seasons case of the recording in dir from its
// report's seed, duration and sample period, and requires the report to be
// that run's (openDailyRun). It returns the rebuilt run and the checkpoint
// index.
func openSeasonsRun(dir string) (*vegetationRun, []c.LabVegetationCheckpointRef, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	if len(entries) != 1 || entries[0].Name() != "single" || !entries[0].IsDir() {
		return nil, nil, fmt.Errorf("%s is not a seasons recording: it must hold the arm single only", dir)
	}
	path := filepath.Join(dir, "single")
	raw, err := os.ReadFile(filepath.Join(path, "report.json"))
	if err != nil {
		return nil, nil, err
	}
	r, err := c.Decode[c.LabReport](raw)
	if err != nil {
		return nil, nil, err
	}
	if r.Experiment.CaseID != "seasons" || r.Experiment.Arm != "single" || r.Vegetation == nil || r.Seed < 0 || r.SampleEveryTicks < 1 {
		return nil, nil, fmt.Errorf("%s is not a seasons recording", dir)
	}
	run, refs, err := openDailyRun(path, r)
	if err != nil {
		return nil, nil, err
	}
	if err := checkSeasonLength(run.data.Manifest.Climate.YearLengthDays); err != nil {
		return nil, nil, err
	}
	if err := judgedSpanError(int64(r.DurationTicks/run.day), run.data.Manifest.Climate.YearLengthDays); err != nil {
		return nil, nil, err
	}
	return run, refs, nil
}

// openDailyRun rebuilds the single arm of report r, recorded in path, and
// requires the report to be that run's: the same inputs, bundle, clock and
// schedule, an end at a midnight and a checkpoint at the opening and at every
// midnight (dayStart). It returns the rebuilt run and the checkpoint index.
func openDailyRun(path string, r c.LabReport) (*vegetationRun, []c.LabVegetationCheckpointRef, error) {
	name := r.Experiment.CaseID
	if r.Vegetation == nil || r.Seed < 0 || r.SampleEveryTicks < 1 {
		return nil, nil, fmt.Errorf("%s is not a recording of the %s case", path, name)
	}
	run, err := prepareVegetation(name, "single", uint64(r.Seed), r.DurationTicks, c.Tick(r.SampleEveryTicks))
	if err != nil {
		return nil, nil, err
	}
	run.dir = path
	want, got := run.report.Vegetation, r.Vegetation
	ix := got.CheckpointIndex
	if got.InputDigest != want.InputDigest || got.RunDigest != want.RunDigest || ix.InputDigest != want.InputDigest || ix.RunDigest != want.RunDigest ||
		r.ProtocolVersion != c.CurrentProtocolVersion || r.BundleID != run.report.BundleID || r.Clock != run.report.Clock || !slices.Equal(r.Schedule, run.report.Schedule) {
		return nil, nil, fmt.Errorf("%s recording identity mismatch: not recorded from the installed world and laws", name)
	}
	start, err := clockStart(run.data.Manifest.Clock)
	if err != nil {
		return nil, nil, err
	}
	refs := ix.Checkpoints
	end := r.DurationTicks + start
	if end < run.day || end%run.day != 0 || len(refs) != int(end/run.day)+1 {
		return nil, nil, fmt.Errorf("a recording of the %s case needs whole days and a checkpoint at every midnight", name)
	}
	for i, ref := range refs {
		if ref.Tick != dayStart(int64(i), run.day, start) || ref.File != checkpointName(ref.Tick) || ref.InputDigest != want.InputDigest || ref.RunDigest != want.RunDigest ||
			i > 0 && ref.EventCursor < refs[i-1].EventCursor {
			return nil, nil, fmt.Errorf("invalid %s checkpoint at tick %d", name, ref.Tick)
		}
	}
	return run, refs, nil
}

// clockStart is tick 0's time of day in ticks, from the clock's
// startTimeOfDay, which must fall on a whole tick.
func clockStart(clock c.ClockRules) (c.Tick, error) {
	ms := clock.StartTimeOfDay * float64(clock.DayLengthMillis)
	if clock.StepMillis <= 0 || clock.StartTimeOfDay < 0 || clock.StartTimeOfDay >= 1 || ms != math.Trunc(ms) || int64(ms)%clock.StepMillis != 0 {
		return 0, fmt.Errorf("the clock's start time of day %g falls between ticks", clock.StartTimeOfDay)
	}
	return c.Tick(int64(ms) / clock.StepMillis), nil
}

// dayStart is the tick at which calendar day i begins: the opening for day
// 0, then each midnight. A clock that starts at start ticks into day 0
// reaches its next midnight at day - start.
func dayStart(i int64, day, start c.Tick) c.Tick {
	if i == 0 {
		return 0
	}
	return c.Tick(i)*day - start
}

// rebuild prepares a fresh copy of a recorded run's world and inputs.
func (a *vegetationRun) rebuild() (*vegetationRun, error) {
	r := a.report
	b, err := prepareVegetation(r.Experiment.CaseID, r.Experiment.Arm, uint64(r.Seed), r.DurationTicks, c.Tick(r.SampleEveryTicks))
	if err != nil {
		return nil, err
	}
	if b.report.Vegetation.RunDigest != r.Vegetation.RunDigest {
		return nil, errors.New("rebuilt run differs")
	}
	b.dir = a.dir
	return b, nil
}

// forEachDay runs work for every i in [0, n) on up to GOMAXPROCS goroutines.
// Each goroutine rebuilds the run's world, so they share no kernel data. It
// returns the error of the earliest failed i.
func forEachDay(run *vegetationRun, n int, work func(a *vegetationRun, i int) error) error {
	errs := make([]error, n)
	jobs := make(chan int)
	var wg sync.WaitGroup
	workers := min(goruntime.GOMAXPROCS(0), n)
	if run.maxDayWorkers > 0 {
		workers = min(workers, run.maxDayWorkers)
	}
	for range workers {
		wg.Go(func() {
			a, err := run.rebuild()
			for i := range jobs {
				if err != nil {
					errs[i] = err
					continue
				}
				errs[i] = work(a, i)
			}
		})
	}
	for i := range n {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// replaySeasons replays day i from refs[i] to refs[i+1] for every recorded
// day and returns what each measured, with whether it matched.
func replaySeasons(run *vegetationRun, refs []c.LabVegetationCheckpointRef, open []world.Cell, progress io.Writer) ([]seasonDay, error) {
	days := make([]seasonDay, len(refs)-1)
	err := replayEachDay(run, refs, "verify-seasons", progress, func(a *vegetationRun) (*seasonProbe, error) {
		p, err := newSeasonProbe(a, open)
		if err != nil {
			return nil, fmt.Errorf("verify-seasons: %w", err)
		}
		return p, nil
	},
		func(i int, probe *seasonProbe, mismatch error) error {
			got := probe.days()
			if len(got) != 1 || got[0].Day != int64(i) {
				return fmt.Errorf("day %d: the replay measured %d days", i, len(got))
			}
			days[i] = got[0]
			days[i].Matched = mismatch == nil
			if mismatch != nil {
				days[i].Mismatch = mismatch.Error()
			}
			return nil
		})
	return days, err
}

// dayProbe measures a run at its soil steps: first marks the state a replay
// starts from, last the state it ends on.
type dayProbe interface {
	visit(s *world.State, first, last bool) error
}

// replayEachDay replays day i from refs[i] to refs[i+1] for every recorded
// day, in parallel, each with a new probe. done takes day i's probe and its
// mismatch: nil when the replay reached refs[i+1]'s tick, cursor and hash.
// Progress lines name the command.
func replayEachDay[P dayProbe](run *vegetationRun, refs []c.LabVegetationCheckpointRef, command string, progress io.Writer,
	newProbe func(*vegetationRun) (P, error), done func(i int, probe P, mismatch error) error) error {
	lines := newOrderedProgress(progress, len(refs)-1)
	return forEachDay(run, len(refs)-1, func(a *vegetationRun, i int) error {
		probe, err := newProbe(a)
		if err != nil {
			return err
		}
		mismatch, err := replaySeasonDay(a, refs[i], refs[i+1], probe)
		if err != nil {
			return fmt.Errorf("day %d: %w", i, err)
		}
		if err := done(i, probe, mismatch); err != nil {
			return err
		}
		return lines.done(i, fmt.Sprintf("%s: day %d replayed, matched %t\n", command, i, mismatch == nil))
	})
}

// replaySeasonDay restores ref, which must be the state it names, replays
// to next's tick and feeds every soil step to probe. It returns nil as its
// mismatch when the replay reaches next's tick, cursor and hash, and why it
// does not otherwise; err is a replay that could not run.
func replaySeasonDay(a *vegetationRun, ref, next c.LabVegetationCheckpointRef, probe dayProbe) (mismatch, err error) {
	cp, err := a.readCheckpoint(a.dir, ref)
	if err != nil {
		return nil, err
	}
	in := a.in
	in.Resume, in.Checkpoints, in.OnLineage = cp, nil, nil
	started := false
	mismatch = fmt.Errorf("the replay did not reach tick %d", next.Tick)
	_, err = runtime.RunLabWithInputs(a.data, next.Tick, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		if !started {
			started = true
			if err := sameCheckpoint(s, ref); err != nil {
				return err
			}
			return probe.visit(s, true, false)
		}
		if s.Tick%a.cadence != 0 {
			return nil
		}
		if err := probe.visit(s, false, s.Tick == next.Tick); err != nil {
			return err
		}
		if s.Tick == next.Tick {
			mismatch = sameCheckpoint(s, next)
		}
		return nil
	})
	return mismatch, err
}

// repeatCheckpoints opens the second recording in dir with open,
// authenticates every checkpoint by restoring it and returns its index.
func repeatCheckpoints(run *vegetationRun, dir string, open func(string) (*vegetationRun, []c.LabVegetationCheckpointRef, error)) ([]c.LabVegetationCheckpointRef, error) {
	twin, refs, err := open(dir)
	if err != nil {
		return nil, fmt.Errorf("repeat: %w", err)
	}
	if twin.report.Vegetation.RunDigest != run.report.Vegetation.RunDigest {
		return nil, errors.New("repeat: the second recording has other inputs (seed, duration or sample period)")
	}
	if err := requireOtherRecording(run.dir, twin.dir); err != nil {
		return nil, err
	}
	twin.maxDayWorkers = run.maxDayWorkers
	if err := forEachDay(twin, len(refs), func(a *vegetationRun, i int) error {
		_, err := a.loadCheckpoint(a.dir, refs[i])
		return err
	}); err != nil {
		return nil, fmt.Errorf("repeat: %w", err)
	}
	return refs, nil
}

// seasonProbe measures a seasons world at its soil steps, in one day's
// replay or a continuous run. Days are calendar days: tick 0 may fall after
// 00:00 (start), so day 0 then begins at the opening. 00:00, 06:00, 12:00
// and 18:00 fall on soil steps.
type seasonProbe struct {
	open       []world.Cell
	dusting    int64
	species    seasonSpecies
	day        c.Tick                     // ticks per day
	start      c.Tick                     // tick 0's time of day
	prev       map[c.PlantKey]seasonPlant // plants at the last soil step
	rain, snow [4]int64                   // cumulative precipitation at the day's 00:00 or the opening
	out        map[int64]*seasonDay
	// onStep, when set, sees each soil step after the probe, with the day it
	// reports into and the plants at the step.
	onStep func(s *world.State, day int64, plants []seasonPlant) error
}

func newSeasonProbe(a *vegetationRun, open []world.Cell) (*seasonProbe, error) {
	m := a.data.Manifest
	start, err := clockStart(m.Clock)
	if err != nil || a.cadence <= 0 || a.day%(4*a.cadence) != 0 || start%a.cadence != 0 || m.Climate.YearLengthDays%4 != 0 {
		return nil, errors.New("the season probe needs a clock that starts on a soil step, quarter days on soil steps and whole seasons")
	}
	if err := checkSeasonLength(m.Climate.YearLengthDays); err != nil {
		return nil, err
	}
	return &seasonProbe{open: open, dusting: m.Climate.Winter.CoverDustingMm, species: seasonSpeciesOf(m), day: a.day, start: start, out: map[int64]*seasonDay{}}, nil
}

func (p *seasonProbe) at(day int64) *seasonDay {
	d := p.out[day]
	if d == nil {
		d = &seasonDay{Day: day}
		p.out[day] = d
	}
	return d
}

// days returns what the probe measured, by day.
func (p *seasonProbe) days() []seasonDay {
	var out []seasonDay
	for _, day := range slices.Sorted(maps.Keys(p.out)) {
		out = append(out, *p.out[day])
	}
	return out
}

// visit observes s at a soil step. first marks the state a run or replay
// starts from, last the state it ends on, whose instant belongs to the next
// day. A soil step reports into the day in which it ends; an instant into
// its own day.
func (p *seasonProbe) visit(s *world.State, first, last bool) error {
	t := s.Tick
	if first {
		plants, _, err := labPlantRecords(s)
		if err != nil {
			return err
		}
		p.remember(plants)
		// A day that begins at the opening, not at 00:00, counts its
		// precipitation from there.
		p.rain, p.snow = s.LabPrecipitationMM()
		if t == 0 {
			p.balance(s, p.at(0))
		}
	} else {
		d := p.at(int64((t - 1 + p.start) / p.day))
		if err := p.step(s, d); err != nil {
			return err
		}
		if (t+p.start)%p.day == 0 {
			p.close(s, d)
		}
	}
	if last {
		return nil
	}
	d := p.at(int64((t + p.start) / p.day))
	tod := (t + p.start) % p.day
	var err error
	switch tod {
	case 0:
		err = p.midnight(s, d)
	case p.day / 4:
		err = p.morning(s, d)
	case p.day / 2:
		err = p.noon(s, d)
	}
	if err != nil {
		return err
	}
	return p.weather(s, d, tod)
}

func (p *seasonProbe) remember(plants []seasonPlant) {
	p.prev = make(map[c.PlantKey]seasonPlant, len(plants))
	for _, pl := range plants {
		p.prev[pl.ID] = pl
	}
}

func (p *seasonProbe) balance(s *world.State, d *seasonDay) {
	d.Steps++
	if err := s.CheckFieldBalances(); err != nil {
		d.Unbalanced = append(d.Unbalanced, fmt.Sprintf("tick %d: %v", s.Tick, err))
	}
}

// step takes what the soil step ending at s.Tick reports: the balances, the
// natural losses (classified by each plant at the step before), the
// germinations, and the plants' bare, leafed and fruiting states.
func (p *seasonProbe) step(s *world.State, d *seasonDay) error {
	p.balance(s, d)
	plants, _, err := labPlantRecords(s)
	if err != nil {
		return err
	}
	var lossErr error
	s.LabPlantLosses(func(v c.LabVegetationTransfer) {
		lossErr = errors.Join(lossErr, p.recordLoss(d, s.Tick, v))
	})
	if lossErr != nil {
		return lossErr
	}
	s.VisitSeedTransfers(func(x world.SeedTransfer) {
		if x.Cause != "germination" {
			return
		}
		if d.Germinated == nil {
			d.Germinated = map[c.Slug]int{}
		}
		d.Germinated[x.Source.Species]++
	})
	evergreen, fruiting := 0, false
	for _, pl := range plants {
		deciduous := p.species.Deciduous[pl.Species]
		if pl.Bare && !deciduous {
			evergreen++
		}
		if pl.Stage == "fruiting" && p.species.Fungus[pl.Species] {
			fruiting = true
		}
		if was, ok := p.prev[pl.ID]; ok && deciduous && pl.Stage != "withered" && was.Stage != "withered" && was.Bare != pl.Bare {
			if d.Flips == nil {
				d.Flips = map[c.PlantKey]int{}
			}
			d.Flips[pl.ID]++
		}
	}
	d.EvergreenBare = max(d.EvergreenBare, evergreen)
	if fruiting {
		d.FruitingSteps++
	}
	p.remember(plants)
	if p.onStep != nil {
		return p.onStep(s, d.Day, plants)
	}
	return nil
}

// recordLoss adds one natural loss to day d. The plant is classified by its
// state at the soil step before: it is gone from the records at the step of
// its death, which the recording does not keep. A plant that changed stage
// or woke from dormancy in the death step itself is therefore judged by the
// state it left (a window of one soil step, five minutes of kernel time). A
// loss without its owner or species cannot be classified, and is an error.
func (p *seasonProbe) recordLoss(d *seasonDay, tick c.Tick, v c.LabVegetationTransfer) error {
	if v.OwnerID == nil || v.Species == nil {
		return fmt.Errorf("tick %d: a %s loss names no owner or species, so the check cannot class it", tick, v.Cause)
	}
	was, known := p.prev[*v.OwnerID]
	d.Deaths = append(d.Deaths, plantDeath{Tick: tick, Owner: *v.OwnerID, Species: *v.Species, Cause: v.Cause,
		Known: known, Stage: was.Stage, Dormant: was.Dormant, Limit: was.Limit, Light: was.Light})
	return nil
}

// midnight starts day d at 00:00: the precipitation baseline, and the snow,
// ice and dormancy a restart from this instant would carry.
func (p *seasonProbe) midnight(s *world.State, d *seasonDay) error {
	p.rain, p.snow = s.LabPrecipitationMM()
	x, err := sampleSeasons(s, p.open, p.dusting)
	if err != nil {
		return err
	}
	d.OpenSnow, d.FrozenPools = x.Snow[4], len(x.FrozenPools)
	for _, pl := range x.Plants {
		if pl.Dormant && pl.Stage != "withered" {
			d.Dormant++
		}
	}
	return nil
}

// close ends day d at the next 00:00: its precipitation and the stocks.
func (p *seasonProbe) close(s *world.State, d *seasonDay) {
	rain, snow := s.LabPrecipitationMM()
	for i := range rain {
		d.RainMM[i], d.SnowMM[i] = rain[i]-p.rain[i], snow[i]-p.snow[i]
	}
	w := s.WaterBudget()
	d.Stocks = waterStocks{SoilML: w.SoilML, GroundwaterML: w.GroundwaterML, FiniteML: w.FiniteML, SnowML: w.SnowML}
}

func (p *seasonProbe) morning(s *world.State, d *seasonDay) error {
	x, err := sampleSeasons(s, p.open, p.dusting)
	d.Morning = bedsOf(x)
	return err
}

// noon takes the open beds, every still pool and the deciduous plants.
func (p *seasonProbe) noon(s *world.State, d *seasonDay) error {
	x, err := sampleSeasons(s, p.open, p.dusting)
	if err != nil {
		return err
	}
	d.Noon = bedsOf(x)
	for _, b := range s.LabWaterBodies() {
		if b.Kind == c.WaterBodyKindPool {
			d.Pools = append(d.Pools, seasonPool{ID: b.ID, Frozen: b.Frozen != nil && *b.Frozen})
		}
	}
	for _, pl := range x.Plants {
		if p.species.Deciduous[pl.Species] && pl.Stage != "withered" {
			d.DeciduousAlive++
			if pl.Bare {
				d.DeciduousBare++
			}
		}
	}
	return nil
}

// weather adds each region's air temperature; it also keeps the largest of
// the afternoon's samples. The afternoon is the half-open window [12:00,
// 18:00): every weather step from 12:00 on, but not the 18:00 instant, which
// belongs to the evening.
func (p *seasonProbe) weather(s *world.State, d *seasonDay, tod c.Tick) error {
	afternoon := tod >= p.day/2 && tod < 3*p.day/4
	first := d.AfternoonSamples == 0
	for i, region := range c.WeatherRegionValues {
		env, ok := s.EnvironmentForRegion(region)
		if !ok {
			return fmt.Errorf("verify-seasons: no weather for %s", region)
		}
		j := slices.IndexFunc(env.Variables, func(v c.EnvironmentValue) bool { return v.Variable == c.EnvironmentVariableAirTemperature })
		if j < 0 {
			return fmt.Errorf("verify-seasons: no air temperature for %s", region)
		}
		air := env.Variables[j].Value
		d.AirSum[i] += air
		if afternoon && (first || air > d.Afternoon[i]) {
			d.Afternoon[i] = air
		}
	}
	d.Samples++
	if afternoon {
		d.AfternoonSamples++
	}
	return nil
}

func bedsOf(x seasonSample) seasonBeds {
	var b seasonBeds
	copy(b.Open[:], x.Open[:4])
	copy(b.Snow[:], x.Snow[:4])
	copy(b.Soil[:], x.Soil[:4])
	copy(b.Frozen[:], x.Frozen[:4])
	copy(b.RootLow[:], x.RootLow[:4])
	copy(b.RootMid[:], x.RootMid[:4])
	copy(b.RootHigh[:], x.RootHigh[:4])
	return b
}

// writeSeasons writes the tables and summary.json into the new directory
// out (writeChecks). The summary names the -repeat recording by its base
// name only.
func writeSeasons(out string, run *vegetationRun, k seasonCheck, tables []seasonTable, verdicts []seasonVerdict, repeat string) error {
	var twin any
	if repeat != "" {
		twin = filepath.Base(repeat)
	}
	return writeChecks(out, tables, map[string]any{
		"case": run.report.Experiment.CaseID, "seed": run.report.Seed, "bundleId": run.report.BundleID, "durationTicks": run.report.DurationTicks,
		"days": len(k.days), "finalHash": k.refs[len(k.refs)-1].Hash, "repeat": twin, "criteria": verdicts,
		"midWinterRestartDays": k.restartDays(), "passed": !slices.ContainsFunc(verdicts, func(v seasonVerdict) bool { return !v.Passed }),
	})
}

// writeChecks writes each table as name.csv and summary into the new
// directory out. It writes a temporary directory beside out and renames it
// into place, so a failure leaves nothing behind.
func writeChecks(out string, tables []seasonTable, summary map[string]any) (err error) {
	tmp, err := os.MkdirTemp(filepath.Dir(out), "."+filepath.Base(out)+"-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(tmp))
		}
	}()
	if err = os.Chmod(tmp, 0755); err != nil {
		return err
	}
	for _, t := range tables {
		f, err := os.OpenFile(filepath.Join(tmp, t.name+".csv"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		w := csv.NewWriter(f)
		if err = w.Write(t.header); err == nil {
			err = w.WriteAll(t.rows)
		}
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	if err = publishSummary(filepath.Join(tmp, "summary.json"), summary); err != nil {
		return err
	}
	return os.Rename(tmp, out)
}

// minSeasonDays is the shortest season the criteria can read: they take
// spring days 5 and 7 and summer day 7 by offset into a season.
const minSeasonDays = 8

// checkSeasonLength refuses a year whose quarters are shorter than
// minSeasonDays: a day offset would read into the next season.
func checkSeasonLength(yearDays int64) error {
	if q := yearDays / 4; q < minSeasonDays {
		return fmt.Errorf("verify-seasons needs seasons of at least %d days (a year of %d days or more): yearLengthDays %d gives %d", minSeasonDays, 4*minSeasonDays, yearDays, q)
	}
	return nil
}

// judgedSpanError refuses a recording longer than the judged span, years 1
// to 3: its later days would be replayed but never judged. A shorter run is
// judged short, so its criteria fail.
func judgedSpanError(durationDays, yearDays int64) error {
	if need := judgedYears[len(judgedYears)-1] * yearDays; durationDays > need {
		return fmt.Errorf("a seasons recording runs %d days; verify-seasons judges %d days (%d years of %d, days 0-%d) and would leave the rest unjudged", durationDays, need, judgedYears[len(judgedYears)-1], yearDays, need-1)
	}
	return nil
}

// requireOtherRecording fails unless second exists and is another recording
// than first, keeping the cause of any Stat failure.
func requireOtherRecording(first, second string) error {
	a, err := os.Stat(first)
	if err != nil {
		return err
	}
	b, err := os.Stat(second)
	if err != nil {
		return err
	}
	if os.SameFile(a, b) {
		return errors.New("repeat: the second recording is the same recording")
	}
	return nil
}

// orderedProgress prints one line per day in day order, as soon as every
// earlier day has reported, whichever goroutine finishes first.
type orderedProgress struct {
	mu    sync.Mutex
	w     io.Writer
	lines []string
	ready []bool
	next  int
}

func newOrderedProgress(w io.Writer, n int) *orderedProgress {
	return &orderedProgress{w: w, lines: make([]string, n), ready: make([]bool, n)}
}

// done reports day i's line and writes every line now due.
func (o *orderedProgress) done(i int, line string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.lines[i], o.ready[i] = line, true
	for o.next < len(o.ready) && o.ready[o.next] {
		if _, err := io.WriteString(o.w, o.lines[o.next]); err != nil {
			return err
		}
		o.next++
	}
	return nil
}
