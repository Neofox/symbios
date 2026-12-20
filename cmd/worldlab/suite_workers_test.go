package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW7WorkerGrouping(t *testing.T) {
	var rows []c.LabSuiteRow
	for _, item := range fullChecks()[len(quickChecks()):] {
		rows = append(rows, c.LabSuiteRow{Key: item.key, Directory: item.dir, DurationTicks: item.ticks})
	}
	seen := make(map[c.LabRunKey]bool)
	next := 0
	for _, b := range suiteBatches(rows) {
		if b.start != next || b.end <= b.start || b.ticks <= 0 {
			t.Fatal("invalid batch", b)
		}
		first := rows[b.start].Key
		first.Arm = ""
		// Every control, arm and repeat of the same seed must run together.
		if seen[first] {
			t.Fatal("split case", first)
		}
		seen[first] = true
		for _, r := range rows[b.start:b.end] {
			k := r.Key
			k.Arm = ""
			if k != first {
				t.Fatal("unrelated cases share a batch", first, r.Key)
			}
		}
		next = b.end
	}
	if next != len(rows) {
		t.Fatal("lost rows", next, len(rows))
	}
}

func TestW7WorkerBounds(t *testing.T) {
	for _, n := range []string{"0", "-1", "9"} {
		if err := runSuite([]string{"-profile", "full", "-workers", n, "-dry-run"}, io.Discard); err == nil {
			t.Fatal("invalid worker count accepted", n)
		}
	}
	var serial, parallel bytes.Buffer
	if err := runSuite([]string{"-profile", "full", "-dry-run"}, &serial); err != nil {
		t.Fatal(err)
	}
	if err := runSuite([]string{"-profile", "full", "-dry-run", "-workers", "6"}, &parallel); err != nil || !bytes.Equal(serial.Bytes(), parallel.Bytes()) {
		t.Fatal("worker count changed the matrix", err)
	}
}

func TestW7WorkerParity(t *testing.T) {
	// Two real, independently verified control/treatment pairs share a
	// progress writer. Aliasing rows or pairing across jobs changes the result.
	execute := func(workers int) []c.LabSuiteRow {
		t.Helper()
		var log bytes.Buffer
		s := suiteRunner{root: t.TempDir(), log: &log}
		s.result.Rows = make([]c.LabSuiteRow, len(quickChecks()))
		for _, item := range fullChecks() {
			if item.key.Family == "hydrology" && (item.key.CaseID == "sites" || item.key.CaseID == "cover") {
				s.result.Rows = append(s.result.Rows, c.LabSuiteRow{Key: item.key, Directory: item.dir, DurationTicks: item.ticks, Judgment: "unjudged"})
			}
		}
		if err := s.full(workers); err != nil {
			t.Fatal(err, log.String())
		}
		rows := s.result.Rows[len(quickChecks()):]
		if len(rows) != 4 {
			t.Fatal(len(rows))
		}
		for _, row := range rows {
			if !row.Complete || row.Reproducibility != "passed" || row.Judgment != "passed" || !strings.Contains(log.String(), row.Directory+" judgment=passed") {
				t.Fatal(row, log.String())
			}
			if _, err := os.Stat(filepath.Join(s.root, row.Directory, "run.json")); err != nil {
				t.Fatal(err)
			}
		}
		return rows
	}
	if !reflect.DeepEqual(execute(1), execute(2)) {
		t.Fatal("worker count changed evidence identity, row order or verdicts")
	}
}

func TestW7WorkerFailure(t *testing.T) {
	s := suiteRunner{root: t.TempDir(), log: io.Discard}
	s.result.Rows = make([]c.LabSuiteRow, len(quickChecks()))
	for _, name := range []string{"bad-1", "bad-2"} {
		s.result.Rows = append(s.result.Rows, c.LabSuiteRow{Key: c.LabRunKey{Family: "vegetation", CaseID: name}, Directory: name})
	}
	if err := s.full(2); err == nil {
		t.Fatal("worker evidence error did not propagate")
	}
	s.result.Rows = s.result.Rows[len(quickChecks()):]
	if suiteExit(s.result) != 2 || (s.result.Rows[0].Error == nil && s.result.Rows[1].Error == nil) {
		t.Fatal("missing evidence error in report", s.result.Rows)
	}
}
