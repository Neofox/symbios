package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW7Quick(t *testing.T) {
	var log bytes.Buffer
	root := filepath.Join(t.TempDir(), "quick")
	if err := run([]string{"suite", "-profile", "quick", "-dry-run", "-out", root}, &log); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("dry run wrote to disk")
	}
	if err := run([]string{"suite", "-profile", "quick", "-out", root}, &log); err != nil {
		t.Fatal(err, log.String())
	}
	raw, err := os.ReadFile(filepath.Join(root, "suite.json"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := c.Decode[c.LabSuite](raw)
	if err != nil || !result.Partial || len(result.Rows) != 7 || suiteExit(result) != 0 {
		t.Fatal(err, string(raw))
	}
	var negatives int
	for _, r := range result.Rows {
		if !r.Complete || r.InputDigest == nil || r.RunDigest == nil || r.Reproducibility != "passed" {
			t.Fatal(r)
		}
		if r.ExpectedFailure == nil {
			if r.Judgment != "passed" {
				t.Fatal(r)
			}
			continue
		}
		negatives++
		if len(r.Failures) != 1 || r.Failures[0].Observed != "0 completed actions, no flow" || r.Failures[0].Rule != "channel_cut" || r.Failures[0].Tick != 72000 || r.Judgment != "failed" {
			t.Fatal(r)
		}
		err = run([]string{"replay", "-run", filepath.Join(root, r.Directory), "-check", "channel_cut", "-out", filepath.Join(root, "independent")}, &log)
		if !errors.Is(err, errUnmet) {
			t.Fatal(err)
		}
	}
	if negatives != 1 {
		t.Fatal(negatives)
	}
	if err = runSuite([]string{"-profile", "quick", "-out", root}, &log); err == nil {
		t.Fatal("overwrote existing suite")
	}
}
func TestW7Verdicts(t *testing.T) {
	f := c.LabFailure{Rule: "channel_cut", Tick: 72000, Observed: "no flow", Limit: "flow required"}
	a := c.LabSuiteRow{Complete: true, Reproducibility: "passed", Judgment: "failed", Failures: []c.LabFailure{f}, ExpectedFailure: &f}
	s := c.LabSuite{Rows: []c.LabSuiteRow{a}}
	if suiteExit(s) != 0 {
		t.Fatal("lost negative control")
	}
	s.Rows[0].Failures[0].Rule = "different"
	if suiteExit(s) != 1 {
		t.Fatal("accepted another rule")
	}
	s.Rows[0].Judgment = "passed"
	s.Rows[0].Failures = nil
	if suiteExit(s) != 1 {
		t.Fatal("unexpected pass")
	}
	s.Rows = append(s.Rows, c.LabSuiteRow{})
	if suiteExit(s) != 2 {
		t.Fatal("missing evidence did not dominate")
	}
}

func TestW7IncompleteSuite(t *testing.T) {
	closed, err := os.CreateTemp(t.TempDir(), "log")
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	root := filepath.Join(t.TempDir(), "broken")
	if err := runSuite([]string{"-profile", "quick", "-out", root}, closed); err == nil {
		t.Fatal("suite should fail on log error")
	}
	raw, err := os.ReadFile(filepath.Join(root, "suite.json"))
	if err != nil {
		t.Fatal(err)
	}
	report, err := c.Decode[c.LabSuite](raw)
	if err != nil || suiteExit(report) != 2 || !report.Partial || len(report.Rows) != 7 {
		t.Fatal(err, report)
	}
	s := suiteRunner{log: io.Discard}
	row := c.LabSuiteRow{Key: c.LabRunKey{Family: "vegetation"}, Judgment: "unjudged"}
	if err = s.finish(&row, c.LabRun{Key: row.Key, Complete: true}, nil); err != nil || row.Judgment != "unjudged" {
		t.Fatal(err, row)
	}
}

func TestW7VerdictsNegativeReproduction(t *testing.T) {
	want := c.LabFailure{Rule: "channel_cut", Tick: 72000, Observed: "no flow", Limit: "flow required"}
	other := want
	other.Tick++
	for _, failures := range [][]c.LabFailure{nil, {other}, {want, other}} {
		row := c.LabSuiteRow{Complete: true, Checks: []string{"repeat", "restore"}, Judgment: "passed",
			Reproducibility: "passed", ExpectedFailure: &want}
		for _, f := range failures {
			failed(&row, f)
		}
		runner := suiteRunner{log: io.Discard}
		if err := runner.finish(&row, c.LabRun{Complete: true}, nil); err != nil {
			t.Fatal(err)
		}
		if row.Reproducibility != "failed" || suiteExit(c.LabSuite{Rows: []c.LabSuiteRow{row}}) != 1 {
			t.Fatal("mismatched negative control must fail reproduction as a scientific result", row)
		}
		row.Error = new("invalid recording")
		if suiteExit(c.LabSuite{Rows: []c.LabSuiteRow{row}}) != 2 {
			t.Fatal("evidence error must take precedence")
		}
	}
}
