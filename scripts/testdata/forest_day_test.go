package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// Run against the recording's own inputs and checkpoint format. The
// recorder observes every new tick. No report or acceptance flag is issued.
func TestReplayForestDay(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(os.Getenv("SYMBIOS_FOREST_RESULTS"), "single")
	day, err := strconv.Atoi(os.Getenv("SYMBIOS_FOREST_DAY"))
	check(err)
	raw, err := os.ReadFile(filepath.Join(dir, "report.json"))
	check(err)
	report, err := c.Decode[c.LabReport](raw)
	check(err)
	v := report.Vegetation
	if v == nil || report.ProtocolVersion != c.CurrentProtocolVersion || report.Experiment.CaseID != "forest-island" || report.Experiment.Arm != "single" || report.SampleEveryTicks != 3000 || report.FirstViolation != nil {
		t.Fatal("expected a forest-island recording with 3,000-tick samples and no violations")
	}
	refs := v.CheckpointIndex.Checkpoints
	if day < 1 || day >= len(refs) || day > int(report.DurationTicks/gardenDay) {
		t.Fatal("requested day is outside the recording")
	}
	open, want := refs[day-1], refs[day]
	if open.Tick != c.Tick(day-1)*gardenDay || want.Tick != c.Tick(day)*gardenDay || want.File != checkpointName(want.Tick) {
		t.Fatal("missing daily checkpoint")
	}
	a, err := prepareVegetation("forest-island", "single", uint64(report.Seed), report.DurationTicks, 3000)
	check(err)
	inputs, err := c.Encode(v.Inputs)
	check(err)
	if digest(inputs) != a.report.Vegetation.InputDigest || v.InputDigest != a.report.Vegetation.InputDigest || v.RunDigest != a.in.RunDigest {
		t.Fatal("experiment changed")
	}
	a.in.Resume, err = a.loadCheckpoint(dir, open)
	check(err)
	check(checkDigest(dir, want.File, want.FileDigest))
	a.in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{want.Tick: {}}
	a.dir = t.TempDir()
	err = a.tables.open(a.dir)
	defer a.tables.close()
	check(err)
	counter := &eventCounter{Hash: sha256.New()}
	a.events = counter

	// Daily counters belong to the recorder, outside the saved world.
	// Seed them from the selected morning and compare the next 144 samples.
	var samples c.LabDigest
	for _, file := range v.Files {
		if file.File == "samples.jsonl" {
			samples = file.Digest
		}
	}
	check(checkDigest(dir, "samples.jsonl", samples))
	fin, err := os.Open(filepath.Join(dir, "samples.jsonl"))
	check(err)
	defer fin.Close()
	scan := bufio.NewScanner(fin)
	scan.Buffer(nil, 1<<20)
	next := func() []byte {
		t.Helper()
		if !scan.Scan() {
			check(scan.Err())
			t.Fatal("missing sample")
		}
		return scan.Bytes()
	}
	for tick := c.Tick(0); tick < open.Tick; tick += 3000 {
		next()
	}
	sample, err := c.Decode[c.LabVegetationSample](next())
	check(err)
	if sample.Tick != open.Tick || len(sample.Regions) != len(v.Inputs.Regions)+1 {
		t.Fatal("invalid opening sample")
	}
	for _, r := range sample.Regions {
		if len(r.Species) != len(a.species) {
			t.Fatal("incomplete opening counts")
		}
	}
	a.previousBudget, a.priorNutrients, a.totals, a.counts = sample.Budget, sample.Nutrients, sample.Budget, sample.Regions
	var then time.Time
	_, err = runtime.RunLabWithInputs(a.data, want.Tick, vegetationNow, a.in, func(s *world.State, events []c.WorldEvent) error {
		if s.Tick == open.Tick {
			a.previous = s.LabTickReading()
			a.openingFinite = a.previous.FiniteML - a.previous.FiniteNetML
			then = time.Now()
			return nil
		}
		return a.visit(s, events)
	})
	elapsed := time.Since(then)
	check(err)
	check(a.tables.close())
	if a.report.FirstViolation != nil {
		t.Fatalf("violation: %+v", a.report.FirstViolation)
	}
	got := a.report.Vegetation.CheckpointIndex.Checkpoints
	if len(got) != 1 || got[0] != want {
		t.Fatalf("day %d checkpoint differs: %+v", day, got)
	}
	data, err := os.ReadFile(filepath.Join(a.dir, "samples.jsonl"))
	check(err)
	for tick := open.Tick + 3000; tick <= want.Tick; tick += 3000 {
		row, rest, ok := bytes.Cut(data, []byte{'\n'})
		if !ok || !bytes.Equal(row, next()) {
			t.Fatalf("sample mismatch at tick %d", tick)
		}
		data = rest
	}
	if len(data) != 0 {
		t.Fatal("unexpected extra samples")
	}
	t.Logf("day=%d elapsed=%s visits=%d eventBytes=%d eventsSHA256=%x cursor=%d state=%s", day, elapsed, a.visits, counter.n, counter.Sum(nil), want.EventCursor, want.Hash)
}
