package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func runVegetation(args []string, progress io.Writer) error {
	f := flag.NewFlagSet("vegetation", flag.ContinueOnError)
	f.SetOutput(progress)
	inputsOnly := f.Bool("inputs-only", false, "write inputs and identities without advancing the clock")
	name := f.String("case", "", "experiment")
	arm := f.String("arm", "", "one arm (default all)")
	out := f.String("out", "", "new directory")
	seed := f.Uint64("seed", ^uint64(0), "world seed")
	ticks := f.Int64("ticks", -1, "absolute end tick")
	period := f.Int64("sample-every", 3000, "sample interval")
	if err := f.Parse(args); err != nil {
		return err
	}
	names, duration := vegetationDesign(*name)
	end := duration
	f.Visit(func(v *flag.Flag) {
		if v.Name == "ticks" {
			end = c.Tick(*ticks)
		}
	})
	if f.NArg() != 0 || *out == "" || len(names) == 0 || *seed > 1<<53-1 || *period <= 0 || *period > 1<<53-1 || end < 0 || end > duration {
		return fmt.Errorf("vegetation requires -case NAME -seed N -out NEW_DIR, ticks from 0 to %d and positive sample period", duration)
	}
	if *arm != "" {
		if !slices.Contains(names, *arm) {
			return fmt.Errorf("unknown %s arm %q", *name, *arm)
		}
		names = []string{*arm}
	}
	if err := checkSummaryPath(*out); err != nil {
		return err
	}
	// Preflight all inputs before creating any output. Rebuild one arm at a
	// time on a matrix run so 105 product worlds never stay resident.
	var plans []*vegetationRun
	for _, a := range names {
		run, err := prepareVegetation(*name, a, *seed, end, c.Tick(*period))
		if err != nil {
			return fmt.Errorf("%s/%s: %w", *name, a, err)
		}
		if len(names) > 1 {
			run.data = runtime.WorldData{}
		}
		plans = append(plans, run)
	}
	if err := os.Mkdir(*out, 0755); err != nil {
		return err
	}
	var violations []error
	for _, run := range plans {
		a := run.report.Experiment.Arm
		if *inputsOnly {
			dir := filepath.Join(*out, a)
			if err := os.Mkdir(dir, 0700); err != nil {
				return err
			}
			v := run.report.Vegetation
			raw, err := c.Encode(v.Inputs)
			if err != nil {
				return err
			}
			if err = writeEvidence(filepath.Join(dir, "inputs.json"), raw); err != nil {
				return err
			}
			if _, err = fmt.Fprintf(progress, "%s/%s input=%s run=%s\n", *name, a, v.InputDigest, v.RunDigest); err != nil {
				return err
			}
			continue
		}
		if run.data.Bundle == nil {
			d, _, err := vegetationCase(*name, a, *seed)
			if err != nil {
				return err
			}
			identity, e := vegetationRunDigest(run.report.Vegetation.InputDigest, d.Entities)
			if e != nil {
				return e
			}
			if c.LabDigest(d.Bundle.ID()) != run.report.BundleID || identity != run.in.RunDigest {
				return fmt.Errorf("changed %s bundle", a)
			}
			run.data = d
		}
		run.dir = filepath.Join(*out, a)
		run.progress = progress
		if err := run.record(); err != nil {
			return fmt.Errorf("%s/%s: %w", *name, a, err)
		}
		if v := run.report.FirstViolation; v != nil {
			violations = append(violations, fmt.Errorf("%s at %d: %s %s", a, v.Tick, v.Invariant, v.Detail))
		}
		*run = vegetationRun{}
	}
	return errors.Join(violations...)
}

func vegetationNow() time.Time      { return time.Unix(1800000000, 0) }
func digest(raw []byte) c.LabDigest { return c.LabDigest(fmt.Sprintf("%x", sha256.Sum256(raw))) }

type vegetationRun struct {
	// Supplemental observations in paired ground experiments.
	observe                    func(*world.State, []c.WorldEvent) error
	data                       runtime.WorldData
	in                         runtime.LabInputs
	report                     c.LabReport
	dir                        string
	progress                   io.Writer
	tables                     vegetationTables
	events                     hash.Hash
	cadence, day, offset, last c.Tick
	previous                   world.LabTickReading
	openingFinite              int64
	crowns                     *world.LabCrowns
	counts                     []c.LabRegionPopulation
	totals                     c.LabVegetationBudget
	previousBudget             c.LabVegetationBudget
	priorNutrients             c.LabNutrientBudget
	species                    map[c.Slug]c.SpeciesProfile
	completed                  int
	visits, maxParts           int64
	firstVisits, lastVisits    int64

	// calendar runs keep calendar days (the island case): a day ends at each
	// midnight, and tick 0 falls start ticks into day 0.
	calendar      bool
	start         c.Tick
	maxDayWorkers int // Per-suite-worker cap on nested checkpoint replay. Zero uses GOMAXPROCS.
}

// dailyTick reports whether the per-plant tables hold rows at tick t, a
// sample when sample is set, in a case that keeps them daily
// (detailedCase): the opening, the end and each day's boundary. That is
// each midnight of a calendar run; otherwise each whole day from tick 0 and
// from the offset, and every sample up to the offset.
func (a *vegetationRun) dailyTick(t c.Tick, sample bool) bool {
	if t == 0 || t == a.report.DurationTicks {
		return true
	}
	if a.calendar {
		return (t+a.start)%a.day == 0
	}
	return t%a.day == 0 || t >= a.offset && (t-a.offset)%a.day == 0 || t <= a.offset && sample
}

// detailedCase reports whether a case's per-plant tables hold a row at
// every soil step, not only at its daily ticks.
func detailedCase(name string) bool {
	return !strings.HasPrefix(name, "forest-") && name != "grove" && name != "island"
}

func prepareVegetation(name, arm string, seed uint64, end, period c.Tick) (*vegetationRun, error) {
	d, in, err := vegetationCase(name, arm, seed)
	if err != nil {
		return nil, err
	}
	return prepareVegetationRun(name, arm, d, in, end, period, nil)
}

func prepareVegetationRun(name, arm string, d runtime.WorldData, in runtime.LabInputs, end, period c.Tick, fixed []c.LabComparisonRegion) (*vegetationRun, error) {
	_, duration := vegetationDesign(name)
	r := newTrial(design{name: name}, arm, d, in, end, period, "").report
	r.Experiment.Trace = in.Trace
	r.Passed = false
	a := &vegetationRun{report: r, data: d, in: in, day: c.Tick(r.Clock.DayLengthMillis / r.Clock.StepMillis), species: map[c.Slug]c.SpeciesProfile{}}
	if name == "grove" {
		a.offset = 181
	}
	if a.day != gardenDay || end > duration || end < 0 || period < 1 {
		return nil, fmt.Errorf("invalid vegetation clock or duration")
	}
	if name == "island" {
		start, err := clockStart(d.Manifest.Clock)
		if err != nil {
			return nil, err
		}
		a.calendar, a.start = true, start
	}
	for _, sp := range d.Manifest.Vegetation.Species {
		a.species[sp.Slug] = sp
	}
	inputs := c.LabVegetationInputs{BundleID: r.BundleID, Experiment: r.Experiment, Seed: r.Seed, Clock: r.Clock, DurationTicks: end,
		SampleEveryTicks: int64(period), Commands: r.Commands, Rain: r.Rain, Roster: []c.EntityID{}}
	for _, e := range d.Entities {
		inputs.Roster = append(inputs.Roster, e.ID)
	}
	sched, err := runtime.RunLabWithInputs(d, 0, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		a.cadence = c.Tick((world.SoilSystem{}).Cadence(s))
		if fixed != nil {
			inputs.Regions = fixed
			return nil
		}
		regions, e := vegetationRegions(name, arm, d, s)
		inputs.Regions = regions
		return e
	})
	if err != nil {
		return nil, err
	}
	for _, e := range sched {
		inputs.Schedule = append(inputs.Schedule, c.LabLaw{Name: e.Name, Version: int64(e.Version), Cadence: int64(e.Cadence), Phase: int64(e.Phase)})
	}
	a.report.Schedule = inputs.Schedule
	boundaries := []c.Tick{0, end}
	pin := func(t c.Tick) {
		if t >= 0 && t <= end {
			boundaries = append(boundaries, t)
		}
	}
	for i := int64(0); a.calendar && dayStart(i, a.day, a.start) <= end; i++ {
		pin(dayStart(i, a.day, a.start))
	}
	for t := c.Tick(0); !a.calendar && t <= end; t += a.day {
		pin(t)
		pin(t + a.offset)
	}
	for _, rain := range in.Rain {
		pin(rain.StartTick)
		pin(rain.EndTick)
	}
	for _, cmd := range in.Commands {
		pin(cmd.SubmitTick)
	}
	// Action comparisons include the prescribed completion ticks, even
	// for matched rejection controls with no inventory transaction.
	switch name {
	case "forest-basins":
		if len(in.Commands) > 0 {
			pin(21)
		} // inspect the newly exposed terrain
	case "grove":
		pin(81)
		pin(181)
	case "products":
		for _, t := range []c.Tick{1, 21, 31, 41, 61, 81, 101} {
			pin(t)
		}
	case "geometry":
		for _, cmd := range in.Commands {
			pin(cmd.SubmitTick + 20)
		}
	}
	slices.Sort(boundaries)
	inputs.ComparisonTicks = slices.Compact(boundaries)
	raw, err := c.Encode(inputs)
	if err != nil {
		return nil, err
	}
	inputID := digest(raw)
	// Entity IDs alone do not pin opening inventory, pose or private stock.
	runID, err := vegetationRunDigest(inputID, d.Entities)
	if err != nil {
		return nil, err
	}
	a.in.RunDigest = runID
	a.in.MeasureTransfers = true
	a.report.Vegetation = &c.LabVegetationResult{Inputs: inputs, InputDigest: inputID, RunDigest: runID,
		CheckpointIndex: c.LabCheckpointIndex{InputDigest: inputID, RunDigest: runID, Checkpoints: []c.LabVegetationCheckpointRef{}}}
	return a, nil
}

func vegetationRunDigest(inputID c.LabDigest, entities []c.Entity) (c.LabDigest, error) {
	identity, err := json.Marshal([]any{c.CurrentProtocolVersion, world.CheckpointVersion, inputID, entities}, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	return digest(identity), nil
}

func (a *vegetationRun) record() (err error) {
	return a.recordWith(runtime.RunLabWithInputs)
}

func (a *vegetationRun) recordWith(execute labExecutor) (err error) {
	if err = os.Mkdir(a.dir, 0700); err != nil {
		return err
	}
	r := &a.report
	v := r.Vegetation
	if err = a.tables.open(a.dir); err != nil {
		return errors.Join(err, a.tables.close())
	}
	defer func() { err = errors.Join(err, a.tables.close()) }()
	if err = a.tables.document("inputs.json", v.Inputs); err != nil {
		return err
	}
	if err = a.tables["inputs.json"].out.Flush(); err != nil {
		return err
	}
	a.in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{}
	for _, tick := range v.Inputs.ComparisonTicks {
		a.in.Checkpoints[tick] = &runtime.LabCheckpoint{}
	}
	a.in.OnLineage = func(rows []c.LabLineageEntry) error {
		for _, entry := range rows {
			if err := a.tables.line("lineage.jsonl", entry); err != nil {
				return err
			}
			a.in.Checkpoints[entry.Tick] = &runtime.LabCheckpoint{}
		}
		return nil
	}
	counter := &eventCounter{Hash: sha256.New()}
	a.events = counter
	start := time.Now()
	_, runErr := execute(a.data, r.DurationTicks, vegetationNow, a.in, a.visit)
	r.TicksPerSecond = float64(a.last) / time.Since(start).Seconds()
	if a.progress != nil {
		if _, err := fmt.Fprintf(a.progress, "%s/%s firstVisits=%d lastVisits=%d visits=%d eventBytes=%d maxParts=%d ticksPerSecond=%.2f\n", r.Experiment.CaseID, r.Experiment.Arm, a.firstVisits, a.lastVisits, a.visits, counter.n, a.maxParts, r.TicksPerSecond); err != nil {
			return err
		}
	}
	if runErr != nil {
		a.fail(a.last, nil, "simulation", runErr.Error())
		if r.FinalHash == "" {
			return runErr
		}
	}
	_, duration := vegetationDesign(r.Experiment.CaseID)
	v.Complete = runErr == nil && a.last == duration
	if v.Complete && a.completed != len(r.Commands) {
		a.fail(a.last, nil, "commands", "missing terminal event")
	}
	r.Passed = v.Complete && r.FirstViolation == nil
	v.EventDigest = c.LabDigest(hex.EncodeToString(a.events.Sum(nil)))
	if err = a.tables.document("checkpoints.json", v.CheckpointIndex); err != nil {
		return err
	}
	if err = a.tables.write("events.sha256", []byte(v.EventDigest+"\n")); err != nil {
		return err
	}
	if err = a.tables.close(); err != nil {
		return err
	}
	v.Files = a.tables.digests()
	raw, err := c.Encode(*r)
	if err != nil {
		return errors.Join(runErr, err)
	}
	return errors.Join(runErr, writeEvidence(filepath.Join(a.dir, "report.json"), append(raw, '\n')))
}

func (a *vegetationRun) fail(t c.Tick, pos *c.BlockPos, rule, detail string) {
	if a.report.FirstViolation == nil {
		a.report.FirstViolation = &c.LabViolation{Tick: t, Support: pos, Invariant: rule, Detail: detail}
	}
}

// Validate the exact water and soil identities every tick. The kernel
// checks its plant journal after every system. Rescan physical stocks at
// each ecological interval and every independent action transfer.
func (a *vegetationRun) visit(s *world.State, events []c.WorldEvent) error {
	t := s.Tick
	a.last = t
	if a.observe != nil && (len(events) > 0 || t%a.cadence == 0) {
		if err := a.observe(s, events); err != nil {
			return err
		}
	}
	visits := s.LabPlantVisits()
	if t == a.cadence {
		a.firstVisits = visits
	}
	if t%a.cadence == 0 {
		a.lastVisits = visits
	} else if visits != 0 {
		a.fail(t, nil, "quiet_tick", "unexpected plant visit")
	}
	a.visits += visits
	reading := s.LabTickReading()
	if t == 0 {
		a.openingFinite = reading.FiniteML
	}
	if reading.WaterResidualML != 0 || reading.WaterResidualUL != 0 || reading.NutrientResidual != 0 || reading.FiniteML != a.openingFinite+reading.FiniteNetML || reading.RootWaterML != reading.UptakeML-a.previous.UptakeML || reading.RootNutrients != reading.UptakeNutrients-a.previous.UptakeNutrients {
		a.fail(t, nil, "ledger", fmt.Sprintf("water %d mL + %d uL, nutrients %d, root withdrawals %d/%d", reading.WaterResidualML, reading.WaterResidualUL, reading.NutrientResidual, reading.RootWaterML, reading.RootNutrients))
	}
	if reading.CapacityLimited {
		b := reading.Delay.Bed
		a.fail(t, new(bed(b.X, b.Y, b.Z)), "capacity", "liquid capacity delay")
	}
	a.previous = reading
	if t > 0 && t%1000000 == 0 && a.progress != nil {
		if _, err := fmt.Fprintf(a.progress, "%s/%s tick=%d total=%d\n", a.report.Experiment.CaseID, a.report.Experiment.Arm, t, a.report.DurationTicks); err != nil {
			return err
		}
	}
	action := false
	for _, e := range events {
		if err := digestEvent(a.events, e); err != nil {
			return err
		}
		if b := e.Payload.BlocksChangedEvent; b != nil {
			if b.Plants != nil {
				a.maxParts = max(a.maxParts, b.Plants.Parts)
			}
			if b.Plants != nil || b.Cause == "dig" || b.Cause == "build" {
				a.crowns = nil
			}
			// Flow, plant growth and ice (liquids law 9) are the world's
			// own changes; every other cause is an action's.
			if b.Cause != "flow" && b.Cause != "vegetation" && b.Cause != "ice" {
				action = true
			}
		}
		if e.Payload.ActionStatusChangedEvent != nil || e.Payload.InventoryChangedEvent != nil {
			action = true
			if err := a.tables.line("actions.jsonl", e); err != nil {
				return err
			}
		}
	}
	cp := a.in.Checkpoints[t]
	sample := cp != nil || t%c.Tick(a.report.SampleEveryTicks) == 0 || action
	if !sample && t%a.cadence != 0 {
		return nil
	}
	if err := a.measure(s, events, sample); err != nil {
		return err
	}
	if cp != nil {
		if err := a.checkpoint(s, cp); err != nil {
			return err
		}
		delete(a.in.Checkpoints, t)
	}
	return nil
}

type eventCounter struct {
	hash.Hash
	n int64
}

func (h *eventCounter) Write(raw []byte) (int, error) {
	n, err := h.Hash.Write(raw)
	h.n += int64(n)
	return n, err
}

func digestEvent(h hash.Hash, e c.WorldEvent) error {
	e.WallUnixMillis = 0
	raw, err := c.Encode(e)
	if err != nil {
		return err
	}
	h.Write(raw)
	h.Write([]byte{'\n'})
	return nil
}

func writeEvidence(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Close())
}

func checkpointName(t c.Tick) string { return fmt.Sprintf("checkpoint-%012d.gz", t) }

const checkpointLimit = 256 << 20

func (a *vegetationRun) checkpoint(s *world.State, cp *runtime.LabCheckpoint) error {
	h, err := s.Hash()
	if err != nil {
		return err
	}
	a.report.FinalHash = c.LabDigest(h)
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	raw, err := json.Marshal(cp, json.Deterministic(true))
	if err != nil {
		return err
	}
	if len(raw) > checkpointLimit {
		return fmt.Errorf("oversize checkpoint at tick %d", s.Tick)
	}
	if _, err = gz.Write(raw); err != nil {
		return err
	}
	if err = gz.Close(); err != nil {
		return err
	}
	name := checkpointName(s.Tick)
	if err = writeEvidence(filepath.Join(a.dir, name), out.Bytes()); err != nil {
		return err
	}
	ref := c.LabCheckpointRef{Tick: s.Tick, Hash: c.LabDigest(h), EventCursor: s.DurableCursor(), File: name}
	a.report.Checkpoints = append(a.report.Checkpoints, ref)
	ix := &a.report.Vegetation.CheckpointIndex
	ix.Checkpoints = append(ix.Checkpoints, c.LabVegetationCheckpointRef{Tick: ref.Tick, Hash: ref.Hash, EventCursor: ref.EventCursor, File: name, FileDigest: digest(out.Bytes()), InputDigest: ix.InputDigest, RunDigest: ix.RunDigest})
	return nil
}

// loadCheckpoint takes an entry from the already authenticated local
// index. Never let a client supply a filename or allocate unbounded output.
func (a *vegetationRun) loadCheckpoint(dir string, ref c.LabVegetationCheckpointRef) (*runtime.LabCheckpoint, error) {
	return a.inspectCheckpoint(dir, ref, nil)
}

func (a *vegetationRun) inspectCheckpoint(dir string, ref c.LabVegetationCheckpointRef, inspect func(*world.State) error) (*runtime.LabCheckpoint, error) {
	cp, err := a.readCheckpoint(dir, ref)
	if err != nil {
		return nil, err
	}
	in := a.in
	in.Resume = cp
	in.Checkpoints = nil
	in.OnLineage = nil
	_, err = runtime.RunLabWithInputs(a.data, ref.Tick, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		if err := sameCheckpoint(s, ref); err != nil {
			return err
		}
		if inspect != nil {
			return inspect(s)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cp, nil
}

// sameCheckpoint requires s to be the state ref names: its tick, cursor and
// hash.
func sameCheckpoint(s *world.State, ref c.LabVegetationCheckpointRef) error {
	if s.Tick != ref.Tick || s.DurableCursor() != ref.EventCursor {
		return fmt.Errorf("checkpoint tick or cursor mismatch")
	}
	h, e := s.Hash()
	if e != nil || c.LabDigest(h) != ref.Hash {
		return fmt.Errorf("checkpoint state mismatch")
	}
	return nil
}

// readCheckpoint reads and decodes the file of ref, an entry of this run's
// index, checking its identity and file digest.
func (a *vegetationRun) readCheckpoint(dir string, ref c.LabVegetationCheckpointRef) (*runtime.LabCheckpoint, error) {
	v := a.report.Vegetation
	if ref.InputDigest != v.InputDigest || ref.RunDigest != v.RunDigest || ref.File != checkpointName(ref.Tick) || ref.Tick > a.report.DurationTicks {
		return nil, fmt.Errorf("checkpoint identity mismatch")
	}
	f, err := os.Open(filepath.Join(dir, ref.File))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, checkpointLimit+1))
	if err != nil || len(raw) > checkpointLimit || digest(raw) != ref.FileDigest {
		return nil, fmt.Errorf("checkpoint digest mismatch")
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	decoded, err := io.ReadAll(io.LimitReader(gz, checkpointLimit+1))
	if err != nil || len(decoded) > checkpointLimit {
		return nil, fmt.Errorf("invalid compressed checkpoint")
	}
	var cp runtime.LabCheckpoint
	if err = json.Unmarshal(decoded, &cp, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	return &cp, nil
}
