package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
)

// Each case describes one trajectory. Multiple rows may share a native
// verifier. Only the suite owns the verdict, never the recorder.
type suiteCase struct {
	key    c.LabRunKey
	ticks  c.Tick
	dir    string
	checks []string
}

func quickChecks() []suiteCase {
	var cases []suiteCase
	for _, arm := range []string{"control", "treatment", "no-dig"} {
		k := c.LabRunKey{Family: "hydrology", CaseID: "irrigation", Arm: arm, Seed: 20261211}
		checks := []string{"irrigation", "repeat", "restore", "sampling"}
		if arm == "no-dig" {
			k.Arm = "treatment"
			checks = []string{"fork", "control equality", "channel_cut", "repeat", "restore"}
		}
		cases = append(cases, suiteCase{k, 72000, "irrigation/" + arm, checks})
	}
	for _, arm := range []string{"20-control", "20-slow", "40-control", "40-slow"} {
		k := c.LabRunKey{Family: "retention", CaseID: "loam", Arm: arm, Seed: 20261211}
		cases = append(cases, suiteCase{k, 144000, "retention/" + arm, []string{"storage", "release", "balance", "repeat", "restore"}})
	}
	return cases
}

func missedNegative(r c.LabSuiteRow) bool {
	return r.ExpectedFailure != nil && (r.Judgment != "failed" || len(r.Failures) != 1 ||
		!reflect.DeepEqual(r.Failures[0], *r.ExpectedFailure))
}

func suiteExit(s c.LabSuite) int {
	if len(s.Rows) == 0 {
		return 2
	}
	code := 0
	for _, r := range s.Rows {
		requiredReplay := slices.Contains(r.Checks, "repeat") || slices.Contains(r.Checks, "restore")
		if r.Error != nil || !r.Complete || r.Judgment == "unjudged" || requiredReplay && r.Reproducibility == "untested" {
			return 2
		}
		// A completed negative control can replay consistently yet fail to
		// reproduce the specified observation. Replay errors have r.Error.
		if missedNegative(r) {
			code = 1
		} else if r.Reproducibility == "failed" || requiredReplay && r.Reproducibility != "passed" {
			return 2
		} else if r.ExpectedFailure == nil && (r.Judgment != "passed" || len(r.Failures) != 0) {
			code = 1
		}
	}
	return code
}

type suiteRunner struct {
	root          string
	log           io.Writer
	result        c.LabSuite
	maxDayWorkers int
}

func runSuite(args []string, log io.Writer) error {
	f := flag.NewFlagSet("suite", flag.ContinueOnError)
	f.SetOutput(log)
	profile := f.String("profile", "quick", "quick or full")
	workers := f.Int("workers", 1, "concurrent independent groups in the full suite (1 to 8)")
	maxTicks := f.Int64("max-ticks", 0, "full profile only: select whole cases at or below this duration (partial evidence)")
	preflight := f.Bool("preflight", false, "build each opening and estimate history and checkpoint sizes without advancing time")
	dry := f.Bool("dry-run", false, "list the exact matrix without running or writing")
	out := f.String("out", "", "new suite directory")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || !c.LabProfile(*profile).Valid() || !*dry && !*preflight && *out == "" || *dry && *preflight {
		return errors.New("suite requires -profile quick|full and -out DIR or -dry-run or -preflight")
	}
	if *workers < 1 || *workers > 8 || (*workers > 1 && *profile != "full") {
		return errors.New("-workers requires 1 to 8 and multiple workers require -profile full")
	}
	cases := quickChecks()
	if *profile == "full" {
		cases = fullChecks()
	}
	if *maxTicks != 0 {
		if *profile != "full" || *maxTicks < 144000 {
			return errors.New("-max-ticks requires -profile full and at least 144000 ticks for the quick controls")
		}
		// A cap selects complete cases. Never shorten a trajectory or split
		// a multi-arm matrix, including gather's unequal trip lengths.
		omit := map[string]bool{}
		for _, item := range cases {
			if int64(item.ticks) > *maxTicks {
				omit[string(item.key.Family)+"/"+item.key.CaseID] = true
			}
		}
		cases = slices.DeleteFunc(cases, func(item suiteCase) bool {
			return omit[string(item.key.Family)+"/"+item.key.CaseID]
		})
	}
	if *preflight {
		return preflightSuite(cases, log)
	}
	s := suiteRunner{root: *out, log: log, result: c.LabSuite{ProtocolVersion: c.CurrentProtocolVersion, Profile: c.LabProfile(*profile), Partial: *profile == "quick" || *maxTicks != 0}}
	for _, v := range cases {
		if *dry {
			if _, err := fmt.Fprintf(log, "%s/%s/%s seed=%d ticks=%d checks=%s dir=%s\n", v.key.Family, v.key.CaseID, v.key.Arm, v.key.Seed, v.ticks, strings.Join(v.checks, ","), filepath.Join(*out, v.dir)); err != nil {
				return err
			}
		}
		row := c.LabSuiteRow{Key: v.key, DurationTicks: v.ticks, Directory: v.dir, Checks: v.checks, Reproducibility: "untested", Judgment: "unjudged", Failures: []c.LabFailure{}, Replay: fmt.Sprintf("worldlab replay -run \"$SUITE_DIR/%s\" -out NEW_DIR", v.dir)}
		if v.dir == "irrigation/no-dig" {
			row.Replay += " -check channel_cut"
			row.ExpectedFailure = &c.LabFailure{Rule: "channel_cut", Tick: 72000, Observed: "0 completed actions, no flow", Limit: "legal dig must precede downstream flow"}
		}
		s.result.Rows = append(s.result.Rows, row)
	}
	if *dry {
		return nil
	}
	if err := os.Mkdir(*out, 0700); err != nil {
		return err
	}
	for _, name := range []string{"irrigation", "retention", "native", "repeat"} {
		if err := os.Mkdir(filepath.Join(*out, name), 0700); err != nil {
			return err
		}
	}
	runErr := s.quick()
	if runErr == nil && *profile == "full" {
		runErr = s.full(*workers)
	}
	if runErr != nil || suiteExit(s.result) == 2 {
		s.result.Partial = true
	}
	raw, err := c.Encode(s.result)
	if err == nil {
		err = writeEvidence(filepath.Join(*out, "suite.json"), append(raw, '\n'))
	}
	if runErr != nil || err != nil {
		return errors.Join(runErr, err)
	}
	switch suiteExit(s.result) {
	case 2:
		return fmt.Errorf("incomplete or invalid evidence in %s", *out)
	case 1:
		return fmt.Errorf("%w: see %s", errUnmet, *out)
	}
	return nil
}

func (s *suiteRunner) path(r *c.LabSuiteRow) string { return filepath.Join(s.root, r.Directory) }
func (s *suiteRunner) finish(r *c.LabSuiteRow, index c.LabRun, err error) error {
	if index.Complete {
		r.Complete = true
		r.RunDigest = &index.RunDigest
		r.InputDigest = &index.InputDigest
		if r.Key != index.Key || r.DurationTicks != index.DurationTicks {
			err = errors.Join(err, fmt.Errorf("recording differs from requested case: %v at %d", index.Key, index.DurationTicks))
		}
	}
	if err != nil {
		r.Error = new(err.Error())
		r.Reproducibility = "failed"
	} else if r.Judgment == "unjudged" && r.Key.Family != "vegetation" {
		r.Judgment = "passed"
	}
	if r.Reproducibility == "passed" && missedNegative(*r) {
		r.Reproducibility = "failed"
	}
	_, e := fmt.Fprintf(s.log, "%s judgment=%s reproducibility=%s failures=%v error=%v\n", r.Directory, r.Judgment, r.Reproducibility, r.Failures, err)
	return e
}
func failed(r *c.LabSuiteRow, f c.LabFailure) {
	r.Failures = append(r.Failures, f)
	r.Judgment = "failed"
}

func (s *suiteRunner) quick() error {
	var control *trial
	var pulse, final c.LabWaterBudget
	for i := range quickChecks() {
		row := &s.result.Rows[i]
		dir := s.path(row)
		repeat := filepath.Join(s.root, "repeat", filepath.Base(dir))
		var index c.LabRun
		var err error
		switch {
		case row.ExpectedFailure != nil:
			index, err = s.noDig(row, dir, repeat)
		case row.Key.Family == "hydrology":
			var a *trial
			p, e := buildRun(row.Key)
			err = e
			if err == nil {
				p.trial = &a
				index, err = recordRun(p, dir)
			}
			if err == nil {
				a.evaluate()
				if i == 0 {
					control = a
				} else if control != nil {
					compareArms(control, a)
				} else {
					err = errors.New("missing control")
				}
				copyViolation(row, a)
			}
			if err == nil {
				err = checkSampling(p, a, index, filepath.Join(s.root, "native", "sample-"+row.Key.Arm))
			}
			if err == nil {
				err = replayRun(dir, repeat)
			}
		default:
			var p runPlan
			p, err = buildRun(row.Key)
			if err == nil {
				index, err = recordRun(p, dir)
			}
			if err == nil {
				err = replayRun(dir, repeat)
			}
			var wet, dry c.LabWaterBudget
			if err == nil {
				wet, dry, err = measureRelease(dir, row)
			}
			if strings.HasSuffix(row.Key.Arm, "control") {
				pulse, final = wet, dry
			} else if err == nil {
				if wet.AdmittedRainMl != pulse.AdmittedRainMl || wet.AdmittedRainMl == 0 {
					err = errors.New("unmatched precipitation in retention pair")
				} else {
					_, err = fmt.Fprintf(s.log, "%s slow minus control: soil water at pulse %+d mL, after drying %+d mL, total drainage %+d mL\n", row.Key.Arm, wet.SoilMl-pulse.SoilMl, dry.SoilMl-final.SoilMl, dry.DrainageMl-final.DrainageMl)
				}
			}
		}
		if err == nil {
			row.Reproducibility = "passed"
		}
		if e := s.finish(row, index, err); e != nil {
			return e
		}
	}
	return nil
}

func copyViolation(row *c.LabSuiteRow, a *trial) {
	if v := a.report.FirstViolation; v != nil {
		failed(row, c.LabFailure{Rule: v.Invariant, Tick: v.Tick, Observed: v.Detail, Limit: "satisfy native hydrology criterion"})
	}
}

func (s *suiteRunner) noDig(row *c.LabSuiteRow, dir, repeat string) (c.LabRun, error) {
	var index c.LabRun
	if err := forkRun(s.path(&s.result.Rows[1]), 0, forkEdits{drop: "cmd_trial0000"}, dir); err != nil {
		return index, err
	}
	_, index, err := loadRun(dir)
	if err != nil {
		return index, err
	}
	d, err := writeComparison(s.path(&s.result.Rows[0]), dir, filepath.Join(s.root, "control-equivalence"), true)
	if err != nil {
		return index, err
	}
	if !d.Equal {
		return index, errors.New("dropping the dig did not reproduce the control")
	}
	f, err := channelReplay(dir, repeat)
	if f != nil {
		failed(row, *f)
	}
	return index, err
}

func measureRelease(dir string, row *c.LabSuiteRow) (wet, dry c.LabWaterBudget, err error) {
	var checkpoints int
	err = walkHistory(dir, func(h c.LabHistorySample) error {
		switch h.Tick {
		case 72000:
			wet = h.Water
			checkpoints++
		case 144000:
			dry = h.Water
			checkpoints++
		}
		if h.Water.ResidualMl != 0 || h.Nutrients.Residual != 0 {
			return fmt.Errorf("retention balance at %d", h.Tick)
		}
		return nil
	})
	if err == nil && checkpoints != 2 {
		err = errors.New("missing pulse or dry measurement")
	}
	if err == nil && (wet.InfiltrationMl == 0 || dry.DrainageMl <= wet.DrainageMl) {
		failed(row, c.LabFailure{Rule: "storage_release", Observed: fmt.Sprintf("infiltration %d mL, later drainage %d mL", wet.InfiltrationMl, dry.DrainageMl-wet.DrainageMl), Limit: "positive infiltration and dry-period drainage", Tick: 144000})
	}
	return
}
