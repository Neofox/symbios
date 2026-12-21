package main

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW7FullMatrix(t *testing.T) {
	all := fullChecks()
	seen := map[string]bool{}
	if len(all) != 177 {
		t.Fatal("unexpected number of requested trajectories", len(all))
	}
	counts := map[string]int{}
	seeds := map[string][]int64{}
	for _, k := range all {
		if seen[k.dir] || k.ticks == 0 || k.key.Seed == 20261231 {
			t.Fatal(k)
		}
		seen[k.dir] = true
		if _, err := c.Encode(k.key); err != nil {
			t.Fatal(k.key, err)
		}
		group := string(k.key.Family) + "/" + k.key.CaseID
		counts[group]++
		seeds[group] = append(seeds[group], k.key.Seed)
		if k.key.Family == "vegetation" && k.key.CaseID == "island" && k.ticks != 77652000 {
			t.Fatal(k)
		}
		if k.key.Family == "workshop" && k.key.CaseID == "home" && (k.ticks != homeEnd || k.key.Arm != "single" || k.key.Seed != workshopSeed || !slices.Equal(k.checks, []string{"verify-home", "trip audit"})) {
			t.Fatal(k)
		}
	}
	for _, family := range []string{"vegetation/seasons", "vegetation/island"} {
		if !slices.Equal(seeds[family], []int64{20261207, 20261207, 20261208, 20261211, 20261219, 20261220}) {
			t.Fatal(family, seeds[family])
		}
	}
	if !slices.Equal(seeds["vegetation/forest-island"], []int64{20261208, 20261208, 20261220}) {
		t.Fatal(seeds["vegetation/forest-island"])
	}
	if n := counts["vegetation/forest-basins"]; n != 0 {
		t.Fatal("the basins forest is outside the gate matrix", n)
	}
	for family, n := range map[string]int{
		"vegetation/lineage": 4, "vegetation/competition": 9, "vegetation/grove": 5, "vegetation/geometry": 7, "vegetation/products": 105,
		"geology/gather": 2, "geology/prospect": 1, "geology/crops": 1, "geology/scarcity": 1,
		"workshop/workshop": 1, "workshop/home": 1, "weather/island": 1, "retention/loam": 4, "hydrology/irrigation": 3,
	} {
		if counts[family] != n {
			t.Fatal(family, counts)
		}
	}
	var b bytes.Buffer
	if err := runSuite([]string{"-profile", "full", "-dry-run"}, &b); err != nil || bytes.Count(b.Bytes(), []byte("\n")) != len(all) {
		t.Fatal(err, b.Len())
	}
}

func TestW7Preflight(t *testing.T) {
	var b bytes.Buffer
	if err := runSuite([]string{"-profile", "quick", "-preflight"}, &b); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b.Bytes(), []byte("7 trajectories")) || !bytes.Contains(b.Bytes(), []byte("history")) {
		t.Fatal(b.String())
	}
	v := quickChecks()[0]
	v.ticks--
	if _, err := preflightRun(v); err == nil {
		t.Fatal("duration mismatch passed")
	}
}

func TestW7ForestFailuresAreIndependent(t *testing.T) {
	r := c.LabSuiteRow{DurationTicks: 77760000}
	err := judgeError("forest-island", (&armProof{}).forest())
	if applyJudgment(&r, err) != nil || len(r.Failures) != 2 || r.Failures[0].Rule != "succession" || r.Failures[1].Rule != "establishment" {
		t.Fatal(r)
	}
}

func TestW7VerdictsRejectDivergentRepeat(t *testing.T) {
	bad := []seasonVerdict{{Name: "winter", Failures: []string{"too warm"}}, {Name: "repeat", Failures: []string{"day 7 mismatch"}}}
	err := seasonalJudgment("seasons", bad, errors.New("checks failed"))
	if err == nil || hasJudgment(err) {
		t.Fatal("a divergent replay must be an evidence error", err)
	}
	err = seasonalJudgment("seasons", bad[:1], errors.New("too warm"))
	if !hasJudgment(err) {
		t.Fatal("a failed criterion must remain scientific", err)
	}
	if !hasJudgment((&workshopAudit{}).finish()) {
		t.Fatal("missing chains must fail their criterion")
	}
}

func TestW7VerdictsScarcityAfterReplay(t *testing.T) {
	// Replay just the opening walk and harvest with the installed bundle.
	// Supply the end-of-trial ledger separately to exercise both verdicts.
	p := w7Plan(t, c.LabRunKey{Family: "geology", CaseID: "scarcity", Arm: "single"})
	p.in.Commands, p.end = p.in.Commands[:5], 2000
	p.samples, p.checkpoints = nil, nil
	root := t.TempDir()
	dir := filepath.Join(root, "run")
	index, err := recordRun(p, dir)
	if err != nil {
		t.Fatal(err)
	}
	p.trip.judgment = (&scarcityLedger{harvest: 20, shortages: 1}).verify(true)
	for _, valid := range []bool{false, true} {
		row := c.LabSuiteRow{Key: p.key, DurationTicks: p.end, Checks: []string{"repeat", "restore"}, Judgment: "unjudged", Reproducibility: "untested"}
		repeat := filepath.Join(root, "repeat")
		if !valid {
			repeat = dir // exclusive output must refuse an existing path
		}
		replayErr := p.replayGeology(&row, dir, repeat)
		if err := (&suiteRunner{log: io.Discard}).finish(&row, index, replayErr); err != nil {
			t.Fatal(err)
		}
		exit := suiteExit(c.LabSuite{Rows: []c.LabSuiteRow{row}})
		if !valid {
			if exit != 2 || row.Error == nil || row.Reproducibility != "failed" || row.Judgment != "unjudged" || len(row.Failures) != 0 {
				t.Fatal("failed replay must override a pending verdict", row)
			}
		} else if exit != 1 || row.Error != nil || !row.Complete || row.Reproducibility != "passed" || row.Judgment != "failed" ||
			len(row.Failures) != 1 || row.Failures[0].Rule != "scarcity" || row.Failures[0].Tick != p.end {
			t.Fatal("reproduced failure must keep its evidence", row, replayErr)
		}
	}
}

func TestW7BoundedMatrix(t *testing.T) {
	var b bytes.Buffer
	if err := runSuite([]string{"-profile", "full", "-max-ticks", "4320000", "-dry-run"}, &b); err != nil {
		t.Fatal(err)
	}
	// 144 W7 rows and the home trip (plan 6) fit the bound.
	if bytes.Count(b.Bytes(), []byte("\n")) != 145 || !bytes.Contains(b.Bytes(), []byte("vegetation/geometry/deck")) || !bytes.Contains(b.Bytes(), []byte("workshop/home/single")) || bytes.Contains(b.Bytes(), []byte("vegetation/lineage")) {
		t.Fatal("incomplete bounded matrix")
	}
	for _, args := range [][]string{{"-profile", "full", "-max-ticks", "72000", "-dry-run"}, {"-max-ticks", "144000", "-dry-run"}} {
		if err := runSuite(args, &b); err == nil {
			t.Fatal("accepted ambiguous bound", args)
		}
	}
}

func TestW7RequestedReplayCannotBeSkipped(t *testing.T) {
	s := c.LabSuite{Rows: []c.LabSuiteRow{{Complete: true, Judgment: "passed", Reproducibility: "untested", Checks: []string{"repeat", "restore"}}}}
	if suiteExit(s) != 2 {
		t.Fatal("missing requested replay passed")
	}
	s.Rows[0].Checks = []string{"verify-vegetation"}
	if suiteExit(s) != 0 {
		t.Fatal("unrequested replay became mandatory")
	}
}
