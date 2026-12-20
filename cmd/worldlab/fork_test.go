package main

import (
	"os"
	"path/filepath"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW7ForkBoundary(t *testing.T) {
	data, in, err := experimentFor("irrigation", "treatment")
	if err != nil {
		t.Fatal(err)
	}
	p := runPlan{data: data, in: in, end: 72000, key: c.LabRunKey{Family: "hydrology", CaseID: "irrigation", Arm: "treatment"}}
	for _, cut := range []c.Tick{0, 1, 20, 21, 23, 25, 72000} {
		child, e := editedPlan(p, cut, forkEdits{})
		if e != nil || len(child.in.Commands) != 1 || len(child.in.Rain) != 4 {
			t.Fatal(cut, e)
		}
		_, e = editedPlan(p, cut, forkEdits{drop: "cmd_trial0000"})
		if (e == nil) != (cut == 0) {
			t.Fatalf("cut %d allowed=%t", cut, e == nil)
		}
	}
	r := c.LabRainInterval{Region: "northwest", StartTick: 23, EndTick: 71999, MmPerHour: 10}
	child, e := editedPlan(p, 23, forkEdits{rain: []c.LabRainInterval{r}})
	if e != nil || len(child.in.Rain) != 5 || child.in.Rain[0].EndTick != 23 || child.in.Rain[4] != r || p.in.Rain[0].EndTick != 72000 {
		t.Fatal(e, child.in.Rain)
	}
	for _, edit := range []forkEdits{{commands: in.Commands}, {drop: "cmd_missing"}, {rain: []c.LabRainInterval{r, r}}, {rain: in.Rain}} {
		if _, e := editedPlan(p, 23, edit); e == nil {
			t.Fatal("accepted invalid suffix")
		}
	}
	if _, e := editedPlan(p, 72001, forkEdits{}); e == nil {
		t.Fatal("past end")
	}
}

func TestW7DropDig(t *testing.T) {
	root := t.TempDir()
	path := func(n string) string { return filepath.Join(root, n) }
	runCLI := func(args ...string) {
		t.Helper()
		if err := run(args, tLogWriter{t}); err != nil {
			t.Fatal(args, err)
		}
	}
	for _, arm := range []string{"control", "treatment"} {
		runCLI("record", "-family", "hydrology", "-case", "irrigation", "-arm", arm, "-out", path(arm))
	}
	runCLI("fork", "-run", path("treatment"), "-at", "0", "-drop-command", "cmd_trial0000", "-out", path("child"))
	runCLI("compare", "-left", path("control"), "-right", path("child"), "-exact", "-out", path("checks"))
	runCLI("compare", "-left", path("control"), "-right", path("treatment"), "-out", path("contrast"))
	report, e := os.ReadFile(filepath.Join(path("contrast"), "comparison.json"))
	if e != nil {
		t.Fatal(e)
	}
	d, e := c.Decode[c.LabComparison](report)
	if e != nil || d.Equal || d.FirstDifference == nil || d.Series == nil {
		t.Fatal(e, d)
	}
	// Replacing a suffix with the same precipitation can split intervals
	// inside a five-tick integration step without changing the inputs.
	_, original, e := loadRun(path("treatment"))
	if e != nil {
		t.Fatal(e)
	}
	var rain []byte
	for _, interval := range original.Rain {
		interval.StartTick = 23
		line, err := c.Encode(interval)
		if err != nil {
			t.Fatal(err)
		}
		rain = append(append(rain, line...), '\n')
	}
	if err := os.WriteFile(path("rain"), rain, 0600); err != nil {
		t.Fatal(err)
	}
	runCLI("fork", "-run", path("treatment"), "-at", "23", "-rain", path("rain"), "-out", path("split"))
	runCLI("compare", "-left", path("treatment"), "-right", path("split"), "-exact", "-out", path("rain-check"))
	runCLI("fork", "-run", path("treatment"), "-at", "0", "-commands", path("control/commands.jsonl"), "-out", path("empty"))
	runCLI("compare", "-left", path("control"), "-right", path("empty"), "-exact", "-out", path("empty-check"))
	runCLI("fork", "-run", path("empty"), "-at", "0", "-commands", path("treatment/commands.jsonl"), "-out", path("restored"))
	runCLI("compare", "-left", path("treatment"), "-right", path("restored"), "-exact", "-out", path("restored-check"))
	runCLI("replay", "-run", path("restored"), "-check", "channel_cut", "-out", path("channel"))
	if e := os.Rename(path("treatment"), path("moved")); e != nil {
		t.Fatal(e)
	}
	runCLI("replay", "-run", path("child"), "-out", path("second"))
}

type tLogWriter struct{ t *testing.T }

func (w tLogWriter) Write(b []byte) (int, error) { w.t.Log(string(b)); return len(b), nil }
