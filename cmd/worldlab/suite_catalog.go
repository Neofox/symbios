package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	c "symbios/generated/go/contracts"
)

// Keep native case trees free of the W7 index and of other seeds and repeats.
// A directory names a single execution, a key names its reproducible inputs.
func fullChecks() []suiteCase {
	rows := quickChecks()
	for _, item := range waterChecks() {
		if item.key.CaseID != "irrigation" {
			rows = append(rows, item)
		}
	}
	add := func(name string, seed int64, rep bool) {
		arms, end := vegetationDesign(name)
		dir := fmt.Sprintf("vegetation/%s/%d", name, seed)
		if rep {
			dir += "-repeat"
		}
		for _, arm := range arms {
			check := "verify-vegetation"
			if name == "island" || name == "seasons" {
				check = "verify-" + name
			}
			rows = append(rows, suiteCase{c.LabRunKey{Family: "vegetation", CaseID: name, Arm: arm, Seed: seed}, end, dir + "/" + arm, []string{check}})
		}
	}
	for _, name := range []string{"lineage", "competition", "grove", "geometry", "products"} {
		add(name, 20261208, false)
	}
	// The W4 forest gate runs on the installed island only. Jérôme ruled the
	// basins map unworkable (its closed valleys flooded in the 14 December
	// study), so forest-basins stays a standalone experiment outside the
	// matrix (21 December 2026).
	add("forest-island", 20261208, false)
	add("forest-island", 20261208, true)
	add("forest-island", 20261220, false)
	for _, name := range []string{"seasons", "island"} {
		for _, seed := range []int64{20261207, 20261208, 20261211, 20261219, 20261220} {
			add(name, seed, false)
			if seed == 20261207 {
				add(name, seed, true)
			}
		}
	}
	for _, trip := range []struct {
		name, arm string
		end       c.Tick
	}{
		{"prospect", "single", 6491000}, {"gather", "island", 2000}, {"gather", "nodes", 288020}, {"scarcity", "single", seasonalTicks}, {"crops", "single", 2900},
	} {
		rows = append(rows, suiteCase{c.LabRunKey{Family: "geology", CaseID: trip.name, Arm: trip.arm, Seed: workshopSeed}, trip.end, "geology/" + trip.name + "/" + trip.arm, []string{"trip audit", "repeat", "restore"}})
	}
	rows = append(rows, suiteCase{c.LabRunKey{Family: "workshop", CaseID: "workshop", Arm: "single", Seed: workshopSeed}, 7215708, "workshop", []string{"verify-workshop", "all 14 chains"}})
	// Plan 6 gate 4: the home trip, the second case of the workshop family.
	rows = append(rows, suiteCase{c.LabRunKey{Family: "workshop", CaseID: "home", Arm: "single", Seed: workshopSeed}, homeEnd, "home", []string{"verify-home", "trip audit"}})
	return rows
}

// Only a judgment issued after independent evidence validation can be a
// scientific failure. Malformed evidence, replay or IO failures stay errors.
type judgmentError struct {
	rule  string
	cause error
}

func (e *judgmentError) Error() string { return e.cause.Error() }
func (e *judgmentError) Unwrap() error { return e.cause }
func judgeError(rule string, err error) error {
	if err == nil {
		return nil
	}
	return &judgmentError{rule, err}
}
func applyJudgment(row *c.LabSuiteRow, err error) error {
	var v *judgmentError
	if !errors.As(err, &v) {
		return err
	}
	causes := []error{v.cause}
	if group, ok := v.cause.(interface{ Unwrap() []error }); ok {
		causes = group.Unwrap()
	}
	for _, cause := range causes {
		rule := v.rule
		if sub, ok := cause.(*judgmentError); ok {
			rule = sub.rule
		}
		failed(row, c.LabFailure{Rule: rule, Observed: cause.Error(), Limit: "meet the native " + rule + " criteria", Tick: row.DurationTicks, StartTick: new(c.Tick)})
	}
	return nil
}

// Native daily verifiers include restoration and science in the same
// report. A mismatched checkpoint invalidates any scientific verdict.
func seasonalJudgment(name string, verdicts []seasonVerdict, err error) error {
	for _, v := range verdicts {
		if !v.Passed && v.Name == "repeat" {
			return fmt.Errorf("%s: divergent daily replay: %v", name, v.Failures)
		}
	}
	return judgeError(name, err)
}

func (s *suiteRunner) runBatch(first, total int) error {
	var prior controlTrial
	rows := s.result.Rows
	for i := range rows {
		row := &rows[i]
		dir := s.path(row)
		if _, err := fmt.Fprintf(s.log, "[%d/%d] %s\n", first+i+1, total, row.Directory); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
			return err
		}
		var index c.LabRun
		var err error
		switch row.Key.Family {
		case "weather", "hydrology":
			index, err = s.water(row, &prior)
		default:
			index, err = s.native(row)
		}
		if e := s.finish(row, index, err); e != nil {
			return e
		}
		if row.Error != nil {
			return fmt.Errorf("invalid evidence for %s: %s", row.Directory, *row.Error)
		}
	}
	return nil
}

func (s *suiteRunner) native(row *c.LabSuiteRow) (c.LabRun, error) {
	dir := s.path(row)
	p, err := buildRun(row.Key)
	if err != nil {
		return c.LabRun{}, err
	}
	p.nativeDir = filepath.Join(s.root, "native", row.Directory)
	if err = os.MkdirAll(filepath.Dir(p.nativeDir), 0700); err != nil {
		return c.LabRun{}, err
	}
	p.log = s.log
	index, err := recordRun(p, dir)
	if err != nil {
		return index, err
	}
	switch p.key.Family {
	case "geology":
		repeat := filepath.Join(s.root, "repeat", row.Directory)
		if err = os.MkdirAll(filepath.Dir(repeat), 0700); err == nil {
			err = p.replayGeology(row, dir, repeat)
		}
	case "workshop":
		// Each case has its own verifier: verify-workshop or verify-home.
		err = runTrip(p.key.CaseID, []string{"verify-" + p.key.CaseID, "-out", p.nativeDir}, s.log)
		if err == nil || hasJudgment(err) {
			row.Reproducibility = "passed"
			err = applyJudgment(row, err)
		}
	case "vegetation":
		arms, _ := vegetationDesign(p.key.CaseID)
		if row.Key.Arm != arms[len(arms)-1] {
			// Leave this arm unjudged until the last arm verifies the entire matrix.
			return index, nil
		}
		group := filepath.Dir(p.nativeDir)
		repeat := strings.HasSuffix(group, "-repeat")
		base := strings.TrimSuffix(group, "-repeat")
		name := p.key.CaseID
		if repeat {
			primary := filepath.Join(strings.TrimSuffix(filepath.Dir(dir), "-repeat"), row.Key.Arm)
			_, original, e := loadRun(primary)
			if e != nil {
				return index, e
			}
			if !compareEvidence(original, index, true).Equal || original.EvidenceDigest != index.EvidenceDigest {
				return index, errors.New("repeat trajectory differs")
			}
			row.Reproducibility = "passed"
		}
		if name == "seasons" || name == "island" {
			if p.key.Seed == 20261207 && !repeat {
				return index, nil
			}
			twin := ""
			if repeat {
				twin = group
			}
			if name == "seasons" {
				err = checkSeasons(base, twin, s.log, s.maxDayWorkers)
			} else {
				err = checkIsland(base, twin, s.log, s.maxDayWorkers)
			}
			if err == nil || hasJudgment(err) {
				row.Reproducibility = "passed"
			}
		} else {
			err = verifyExperiment(group, nil)
		}
		for i := range s.result.Rows {
			member := &s.result.Rows[i]
			memberGroup := filepath.Dir(filepath.Join(s.root, "native", member.Directory))
			if memberGroup != group && (!repeat || memberGroup != base) {
				continue
			}
			if repeat && memberGroup == base && member.Judgment != "unjudged" {
				// This group has already had its own independent verdict.
				member.Reproducibility = "passed"
				continue
			}
			if e := applyJudgment(member, err); e != nil {
				return index, e
			}
			if len(member.Failures) == 0 {
				member.Judgment = "passed"
			}
			if repeat && memberGroup == base {
				member.Reproducibility = "passed"
			}
		}
		return index, s.compactNative(row)
	}
	return index, err
}

func (p runPlan) replayGeology(row *c.LabSuiteRow, dir, repeat string) error {
	if err := replayRun(dir, repeat); err != nil {
		return err
	}
	row.Reproducibility = "passed"
	if p.trip != nil {
		return applyJudgment(row, p.trip.judgment)
	}
	return nil
}

func hasJudgment(err error) bool {
	var failure *judgmentError
	return errors.As(err, &failure)
}
