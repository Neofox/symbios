package main

import (
	"bytes"
	"errors"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW7FullMatrix(t *testing.T) {
	all := fullChecks()
	seen := map[string]bool{}
	counts := map[string]int{}
	for _, k := range all {
		if seen[k.dir] || k.ticks == 0 || k.key.Seed == 20261231 {
			t.Fatal(k)
		}
		seen[k.dir] = true
		if _, err := c.Encode(k.key); err != nil {
			t.Fatal(k.key, err)
		}
		counts[string(k.key.Family)+"/"+k.key.CaseID]++
		if k.key.Family == "vegetation" && k.key.CaseID == "island" && k.ticks != 77652000 {
			t.Fatal(k)
		}
	}
	for family, n := range map[string]int{"vegetation/seasons": 6, "vegetation/island": 6, "vegetation/forest-basins": 3, "vegetation/forest-island": 3, "geology/gather": 2, "workshop/workshop": 1, "weather/island": 1, "vegetation/products": 105} {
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
	err := judgeError("forest-basins", (&armProof{}).forest())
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

func TestW7BoundedMatrix(t *testing.T) {
	var b bytes.Buffer
	if err := runSuite([]string{"-profile", "full", "-max-ticks", "4320000", "-dry-run"}, &b); err != nil {
		t.Fatal(err)
	}
	if bytes.Count(b.Bytes(), []byte("\n")) != 144 || !bytes.Contains(b.Bytes(), []byte("vegetation/geometry/deck")) || bytes.Contains(b.Bytes(), []byte("vegetation/lineage")) {
		t.Fatal("incomplete bounded matrix")
	}
	for _, args := range [][]string{{"-profile", "full", "-max-ticks", "72000", "-dry-run"}, {"-max-ticks", "144000", "-dry-run"}} {
		if err := runSuite(args, &b); err == nil {
			t.Fatal("accepted ambiguous bound", args)
		}
	}
}
