// Historical overlay-only check (21 December 2026): the W7 release report
// without its three forest-basins rows matches the 176-run full matrix of that
// day in order, and the suite verdict over those rows exits 0. Run it from the
// root of checkout 49da723 with the command in
// docs/reviews/2026-12-20-world-lab.md (W4 closed on the island). It fails on
// later code: block world plan 6 added the home trip, the matrix's 177th run.

package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestCloseW4Evidence(t *testing.T) {
	b, err := os.ReadFile("../../docs/superpowers/evidence/2026-12-20-w7/full.json")
	if err != nil {
		t.Fatal(err)
	}
	var s c.LabSuite
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	if code := suiteExit(s); code != 1 {
		t.Fatal("original report should exit 1, got", code)
	}
	rows := s.Rows[:0:0]
	dropped := 0
	for _, r := range s.Rows {
		if r.Key.CaseID == "forest-basins" {
			dropped++
			continue
		}
		rows = append(rows, r)
	}
	cat := fullChecks()
	if dropped != 3 || len(rows) != len(cat) {
		t.Fatal(dropped, len(rows), len(cat))
	}
	for i, r := range rows {
		k := cat[i]
		if r.Key != k.key || r.DurationTicks != k.ticks || r.Directory != k.dir || !slices.Equal(r.Checks, k.checks) {
			t.Fatalf("row %d: report %+v %d %s %v, catalog %+v %d %s %v", i, r.Key, r.DurationTicks, r.Directory, r.Checks, k.key, k.ticks, k.dir, k.checks)
		}
	}
	s.Rows = rows
	if code := suiteExit(s); code != 0 {
		t.Fatal("exit", code)
	}
	t.Logf("%d rows match the catalog in order; suite exit 0 (was 1 with the %d basin rows)", len(rows), dropped)
}
